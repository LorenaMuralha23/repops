package testfakes

import (
	"context"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// Scripted replies of Repository, one per call, consumed in order.
type (
	RepoReply struct {
		State ports.RepoState
		Err   error
	}
	VisibilityReply struct {
		Change ports.VisibilityChange
		Err    error
	}
)

// Repository method names, as recorded in RepositoryCall.Method.
const (
	MethodGetRepository = "GetRepository"
	MethodSetVisibility = "SetVisibility"
)

// RepositoryCall records one request the fake "sent".
type RepositoryCall struct {
	Method     string
	Secret     ports.Secret
	Owner      string
	Name       string
	Visibility string    // SetVisibility only: the argument as received
	At         time.Time // time.Now() when sent (fake time inside a synctest bubble)
}

// Repository is a scripted, in-memory ports.RepositoryGateway. Like the HTTP
// adapter, it returns ctx.Err() without "sending" (and without recording) a
// request when the context is already done, and SetVisibility refuses a
// visibility other than "public" or "private" with a NotSent *NetworkError
// before recording anything. It does not validate owner and name: that is the
// adapter's own rule, tested against the adapter.
type Repository struct {
	Reads   []RepoReply
	Changes []VisibilityReply

	Calls []RepositoryCall

	// OnCall, if set, runs after a request is recorded and before its reply is
	// taken, as if the request were in flight (see Gateway.OnCall). A non-nil
	// result is returned instead of the scripted reply, which is then not
	// consumed; return ctx.Err() to model an interrupted request.
	OnCall func(ctx context.Context, method string) error
}

var _ ports.RepositoryGateway = (*Repository)(nil)

// CallCount returns how many requests of the given method were recorded.
func (g *Repository) CallCount(method string) int {
	n := 0
	for _, c := range g.Calls {
		if c.Method == method {
			n++
		}
	}
	return n
}

func (g *Repository) GetRepository(ctx context.Context, access ports.Secret, owner, name string) (ports.RepoState, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepoState{}, err
	}
	g.Calls = append(g.Calls, RepositoryCall{Method: MethodGetRepository, Secret: access, Owner: owner, Name: name, At: time.Now()})
	if err := g.inFlight(ctx, MethodGetRepository); err != nil {
		return ports.RepoState{}, err
	}
	r, ok := pop(&g.Reads)
	if !ok {
		return ports.RepoState{}, ErrUnscripted
	}
	return r.State, r.Err
}

func (g *Repository) SetVisibility(ctx context.Context, access ports.Secret, owner, name, visibility string) (ports.VisibilityChange, error) {
	if err := ctx.Err(); err != nil {
		return ports.VisibilityChange{}, err
	}
	if visibility != "public" && visibility != "private" {
		return ports.VisibilityChange{}, &ports.NetworkError{Step: ports.StepVisibilityChange, NotSent: true}
	}
	g.Calls = append(g.Calls, RepositoryCall{Method: MethodSetVisibility, Secret: access, Owner: owner, Name: name,
		Visibility: visibility, At: time.Now()})
	if err := g.inFlight(ctx, MethodSetVisibility); err != nil {
		return ports.VisibilityChange{}, err
	}
	r, ok := pop(&g.Changes)
	if !ok {
		return ports.VisibilityChange{}, ErrUnscripted
	}
	return r.Change, r.Err
}

func (g *Repository) inFlight(ctx context.Context, method string) error {
	if g.OnCall == nil {
		return nil
	}
	return g.OnCall(ctx, method)
}
