// Package exec runs a confirmed bulk operation (UC-06, ADR-0002 items 3 to 6):
// one repository at a time, each revalidated immediately before exactly one
// change request, with the outcome of every spec table decided here. The
// operations only report what they observed.
//
// A deletion with copy also needs a verified copy and matching references from
// the ports.LocalCopier before its change request.
//
// Execute also runs the pre-execution credential check and applies the
// interrupt, output-failure and crash rows. It starts no goroutine.
package exec

import (
	"context"
	"strconv"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// Operation is what one bulk operation does to a single repository. Every
// method gets the confirmed snapshot and the access token of the run, sends at
// most one request and never retries or follows a redirect.
//
// Errors are the typed errors of the ports package (UC-06 plan §4.3), and
// ctx.Err() when the context ends the request. A *ports.ForbiddenError carries
// GitHub's message alone in Detail (the archived recognition compares it
// exactly). An *ports.UnexpectedError carries GitHub's message in Detail; for
// the visibility change request's 4xx it is followed by up to three of the
// errors[] messages.
type Operation interface {
	// Kind is the operation implemented, with its target or folder. It must
	// equal the confirmed one.
	Kind() plan.Operation
	// Read observes the repository for a revalidation. A value the response
	// did not carry stays zero.
	Read(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (ports.RepoState, error)
	// Change sends the one change request. Only a nil error with
	// ChangeAccepted means success (S-5).
	Change(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (ChangeStatus, error)
	// CheckState is the read-only state check after an ambiguous change
	// request. StateApplied and StateNotApplied need positive evidence about
	// the confirmed identifier; a result by name alone is neither (S-7).
	CheckState(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (StateResult, error)
}

// ChangeStatus is the answer to a change request that came without an error.
// The zero value is no answer and never success.
type ChangeStatus int

// ChangeAccepted: the response the operation declares as success.
const ChangeAccepted ChangeStatus = 1

func (s ChangeStatus) String() string {
	if s == ChangeAccepted {
		return "ChangeAccepted"
	}
	return "ChangeStatus(" + strconv.Itoa(int(s)) + ")"
}

// State is what a state check found. The zero value is "cannot be determined".
type State int

const (
	// StateApplied: the change is in effect.
	StateApplied State = iota + 1
	// StateNotApplied: the change is not in effect.
	StateNotApplied
)

func (s State) String() string {
	switch s {
	case StateApplied:
		return "StateApplied"
	case StateNotApplied:
		return "StateNotApplied"
	default:
		return "State(" + strconv.Itoa(int(s)) + ")"
	}
}

// StateResult is the result of a state check.
type StateResult struct {
	State State
	// EvidenceID is the stable identifier the evidence is about. The result is
	// used only when it equals the confirmed one.
	EvidenceID int64
}

// Observer follows an execution. It is called on the executing goroutine and
// must not block.
type Observer interface {
	// Starting is called before the repository at position (1-based) of the
	// total confirmed ones is started (S-15). An error means the line could
	// not be written: that repository and the rest are not started (S-14).
	Starting(position, total int, r model.RepoSnapshot) error
	// ChangeInFlight is true from just before the change request until the
	// entry of its repository is recorded. An interrupt seen right after the
	// true call means no request is sent. After a crash there is no false call.
	ChangeInFlight(inFlight bool)
	// OutputFailed reports that writing output failed, the stopping notice
	// included. No further repository then starts (S-14).
	OutputFailed() bool
	// Recorded is called after the entry of the confirmed repository at
	// position is recorded.
	Recorded(position int)
}
