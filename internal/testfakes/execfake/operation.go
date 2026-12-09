// Package execfake is the scripted test operation of UC-06 (spec §1). It is
// apart from testfakes because it imports core/exec, which imports core/auth,
// whose tests import testfakes.
package execfake

import (
	"context"
	"errors"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// ErrUnscripted is returned when a call has no reply left. A test that sees its
// effect made an unplanned request.
var ErrUnscripted = errors.New("fake operation: no scripted reply left")

// Method names, as recorded in Step.Method.
const (
	MethodRead       = "Read"
	MethodChange     = "Change"
	MethodCheckState = "CheckState"
)

// Scripted replies, one per call.
type (
	ReadReply struct {
		State ports.RepoState
		Err   error
	}
	ChangeReply struct {
		Status exec.ChangeStatus
		Err    error
	}
	StateReply struct {
		Result exec.StateResult
		Err    error
	}
)

// Step is one request the fake "sent".
type Step struct {
	Method string
	Repo   model.RepoSnapshot // the snapshot the executor passed
	Access ports.Secret
	At     time.Time // time.Now() when sent (fake time inside a synctest bubble)
}

// Operation is a scripted, in-memory exec.Operation. Like an adapter, it
// returns ctx.Err() without recording a request when the context is already
// done. Replies are queued per repository identifier.
type Operation struct {
	Op      plan.Operation
	Reads   map[int64][]ReadReply
	Changes map[int64][]ChangeReply
	States  map[int64][]StateReply

	Steps []Step

	// IgnoreContext models a request that is sent and answered although the
	// context is done, so that a check the executor misses shows.
	IgnoreContext bool

	// OnCall, if set, runs after a request is recorded and before its reply is
	// taken, as if the request were in flight. A non-nil result is returned
	// instead of the scripted reply.
	OnCall func(ctx context.Context, method string, id int64) error
}

var _ exec.Operation = (*Operation)(nil)

// Count returns how many requests of method were recorded for the repository.
func (o *Operation) Count(method string, id int64) int {
	n := 0
	for _, s := range o.Steps {
		if s.Method == method && s.Repo.ID == id {
			n++
		}
	}
	return n
}

func (o *Operation) Kind() plan.Operation { return o.Op }

func (o *Operation) Read(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (ports.RepoState, error) {
	if err := o.send(ctx, MethodRead, access, r); err != nil {
		return ports.RepoState{}, err
	}
	reply, ok := pop(o.Reads, r.ID)
	if !ok {
		return ports.RepoState{}, ErrUnscripted
	}
	return reply.State, reply.Err
}

func (o *Operation) Change(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (exec.ChangeStatus, error) {
	if err := o.send(ctx, MethodChange, access, r); err != nil {
		return 0, err
	}
	reply, ok := pop(o.Changes, r.ID)
	if !ok {
		return 0, ErrUnscripted
	}
	return reply.Status, reply.Err
}

func (o *Operation) CheckState(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (exec.StateResult, error) {
	if err := o.send(ctx, MethodCheckState, access, r); err != nil {
		return exec.StateResult{}, err
	}
	reply, ok := pop(o.States, r.ID)
	if !ok {
		return exec.StateResult{}, ErrUnscripted
	}
	return reply.Result, reply.Err
}

// send records one request and runs OnCall.
func (o *Operation) send(ctx context.Context, method string, access ports.Secret, r model.RepoSnapshot) error {
	if err := ctx.Err(); err != nil && !o.IgnoreContext {
		return err
	}
	o.Steps = append(o.Steps, Step{Method: method, Repo: r, Access: access, At: time.Now()})
	if o.OnCall == nil {
		return nil
	}
	return o.OnCall(ctx, method, r.ID)
}

func pop[T any](queues map[int64][]T, id int64) (T, bool) {
	var zero T
	q := queues[id]
	if len(q) == 0 {
		return zero, false
	}
	queues[id] = q[1:]
	return q[0], true
}
