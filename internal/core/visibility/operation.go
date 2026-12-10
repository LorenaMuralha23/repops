// Package visibility is the visibility change as an exec.Operation (UC-04
// plan §4, spec §4.10): the three observations the executor asks for, built on
// ports.RepositoryGateway. The executor owns every classification table; this
// package only reports what it observed.
//
// It sends at most one request per method call, never retries, starts no
// goroutine and passes the context it is given straight to the gateway: an
// interrupt that ends a request comes back as the context's own error.
package visibility

import (
	"context"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// statusOK is the one status that counts as success for the change request.
const statusOK = 200

// Operation changes the visibility of repositories to one target.
type Operation struct {
	repos  ports.RepositoryGateway
	target plan.Visibility
}

var _ exec.Operation = (*Operation)(nil)

// New returns the operation that changes visibility to target. A target other
// than plan.Public and plan.Private gives an operation whose Kind is the unset
// one, which exec.Execute refuses before any request.
func New(repos ports.RepositoryGateway, target plan.Visibility) *Operation {
	return &Operation{repos: repos, target: target}
}

// Kind is the visibility change to the target; unset if the target is invalid.
func (o *Operation) Kind() plan.Operation { return plan.ChangeVisibility(o.target) }

// Read is the revalidation read (spec §4.10, S-7). The gateway's error is
// returned as it came, so an interrupt is context.Canceled itself. A state
// whose visibility is not exactly "public" or "private" (ASCII
// case-insensitive), or whose "private" field is present and disagrees with it,
// comes back with an empty Visibility, which the executor treats as incomplete
// and fails closed: no change request follows.
func (o *Operation) Read(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (ports.RepoState, error) {
	state, err := o.repos.GetRepository(ctx, access, r.Owner, r.Name)
	if err != nil {
		return ports.RepoState{}, err
	}
	if visibilityOf(state) == 0 {
		state.Visibility = ""
	}
	return state, nil
}

// Change sends the one change request. ChangeAccepted is the answer only for a
// 200 whose body states the confirmed identifier and the target visibility,
// consistently with a present "private" field (S-8, SI-5). Any other answer
// without an error (another 2xx, a different identifier, the old visibility,
// an unreadable or contradictory body) is no answer, which the executor sends
// to the state check. Errors are returned as the gateway gave them.
func (o *Operation) Change(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (exec.ChangeStatus, error) {
	change, err := o.repos.SetVisibility(ctx, access, r.Owner, r.Name, o.target.String())
	if err != nil {
		return 0, err
	}
	if change.Status == statusOK && change.State.ID == r.ID && visibilityOf(change.State) == o.target {
		return exec.ChangeAccepted, nil
	}
	return 0, nil
}

// CheckState is the one read-only state check after an ambiguous change
// request (S-8). EvidenceID is the identifier the response carried; the state
// is applied for the target visibility, not applied for the other valid one,
// and undetermined for anything else. The executor decides what that means
// for the repository, and a not-applied visibility change is never "failed".
func (o *Operation) CheckState(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (exec.StateResult, error) {
	state, err := o.repos.GetRepository(ctx, access, r.Owner, r.Name)
	if err != nil {
		return exec.StateResult{}, err
	}
	result := exec.StateResult{EvidenceID: state.ID}
	switch v := visibilityOf(state); v {
	case 0:
	case o.target:
		result.State = exec.StateApplied
	default:
		result.State = exec.StateNotApplied
	}
	return result, nil
}

// visibilityOf is the one visibility rule (S-7, P-7): the state's visibility if
// it is "public" or "private" in any ASCII casing and, when the "private" field
// is present, agrees with it; otherwise 0. A missing visibility is never
// derived from "private".
func visibilityOf(s ports.RepoState) plan.Visibility {
	var v plan.Visibility
	switch asciiLower(s.Visibility) {
	case "public":
		v = plan.Public
	case "private":
		v = plan.Private
	default:
		return 0
	}
	if private, present := s.Private.Value(); present && private != (v == plan.Private) {
		return 0
	}
	return v
}

// asciiLower lower-cases only ASCII letters, so no other character can fold
// into a valid word.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}
