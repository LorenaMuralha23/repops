package testfakes

import (
	"context"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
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
	DeletionReply struct {
		Deletion ports.RepositoryDeletion
		Err      error
	}
)

// Repository method names, as recorded in RepositoryCall.Method.
const (
	MethodGetRepository     = "GetRepository"
	MethodSetVisibility     = "SetVisibility"
	MethodDeleteRepository  = "DeleteRepository"
	MethodGetRepositoryByID = "GetRepositoryByID"
)

// RepositoryCall records one request the fake "sent".
type RepositoryCall struct {
	Method     string
	Secret     ports.Secret
	Owner      string
	Name       string
	Visibility string    // SetVisibility only: the argument as received
	ID         int64     // GetRepositoryByID only: the identifier as received
	At         time.Time // time.Now() when sent (fake time inside a synctest bubble)
}

// Repository is a scripted, in-memory ports.RepositoryGateway. Like the HTTP
// adapter, it returns ctx.Err() without "sending" (and without recording) a
// request when the context is already done, and SetVisibility refuses a
// visibility other than "public" or "private" with a NotSent *NetworkError
// before recording anything. GetRepositoryByID refuses an identifier that is
// not positive with a Status 0 *UnexpectedError before recording anything, as
// the adapter does. It does not validate owner and name: that is the adapter's
// own rule, tested against the adapter.
//
// Each method consumes its own reply list: Reads (GetRepository), ReadsByID
// (GetRepositoryByID), Changes (SetVisibility), Deletions (DeleteRepository).
type Repository struct {
	Reads     []RepoReply
	ReadsByID []RepoReply
	Changes   []VisibilityReply
	Deletions []DeletionReply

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

func (g *Repository) DeleteRepository(ctx context.Context, access ports.Secret, owner, name string) (ports.RepositoryDeletion, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepositoryDeletion{}, err
	}
	g.Calls = append(g.Calls, RepositoryCall{Method: MethodDeleteRepository, Secret: access, Owner: owner, Name: name, At: time.Now()})
	if err := g.inFlight(ctx, MethodDeleteRepository); err != nil {
		return ports.RepositoryDeletion{}, err
	}
	r, ok := pop(&g.Deletions)
	if !ok {
		return ports.RepositoryDeletion{}, ErrUnscripted
	}
	return r.Deletion, r.Err
}

func (g *Repository) GetRepositoryByID(ctx context.Context, access ports.Secret, id int64) (ports.RepoState, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepoState{}, err
	}
	if id <= 0 {
		return ports.RepoState{}, &ports.UnexpectedError{Step: ports.StepRepositoryRead, Detail: text.Sanitize(blockedDetail)}
	}
	g.Calls = append(g.Calls, RepositoryCall{Method: MethodGetRepositoryByID, Secret: access, ID: id, At: time.Now()})
	if err := g.inFlight(ctx, MethodGetRepositoryByID); err != nil {
		return ports.RepoState{}, err
	}
	r, ok := pop(&g.ReadsByID)
	if !ok {
		return ports.RepoState{}, ErrUnscripted
	}
	return r.State, r.Err
}

// blockedDetail is the detail the adapter gives a request it refuses before
// sending (its errBlocked text).
const blockedDetail = "request blocked by the RepOps network allowlist"

func (g *Repository) inFlight(ctx context.Context, method string) error {
	if g.OnCall == nil {
		return nil
	}
	return g.OnCall(ctx, method)
}
