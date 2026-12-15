// Package deletion is the repository deletion as an exec.Operation (UC-05 plan
// §4, spec §4.11): the three observations the executor asks for, built on
// ports.RepositoryGateway. The executor owns every classification table; this
// package only reports what it observed.
//
// It sends at most one request per method call (CheckState at most two, neither
// a retry), never retries, starts no goroutine and passes the context it is
// given straight to the gateway: an interrupt that ends a request comes back as
// the context's own error.
package deletion

import (
	"context"
	"errors"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

const (
	// statusNoContent is the one status that counts as success for the delete
	// request (S-14).
	statusNoContent = 204
	// statusNotFound is the answer of a read for a repository that is not there.
	statusNotFound = 404
)

// Operation deletes repositories, with or without a local copy. The copy itself
// is the executor's step; this operation only observes the repository and sends
// the delete request.
type Operation struct {
	repos ports.RepositoryGateway
	op    plan.Operation
}

var _ exec.Operation = (*Operation)(nil)

// New returns the deletion operation op, which must be plan.Delete() or
// plan.DeleteWithCopy(folder). Any other operation, including the unset one,
// gives an operation whose Kind is the unset one, which exec.Execute refuses
// before any request: a deletion is never built from an empty or unset choice.
func New(repos ports.RepositoryGateway, op plan.Operation) *Operation {
	if k := op.Kind(); k != plan.KindDelete && k != plan.KindDeleteWithCopy {
		op = plan.Operation{}
	}
	return &Operation{repos: repos, op: op}
}

// Kind is the deletion this operation was built for; unset if it was built from
// anything else.
func (o *Operation) Kind() plan.Operation { return o.op }

// Read is the revalidation read (spec §4.11, S-13): the repository by its
// confirmed owner and name. The gateway's error is returned as it came, so an
// interrupt is context.Canceled itself. A state whose visibility is not exactly
// "public" or "private" (ASCII case-insensitive), or whose "private" field is
// present and disagrees with it, comes back with an empty Visibility, which the
// executor treats as incomplete and fails closed: nothing is copied or deleted.
// The fork flag and the archived flag are returned as read; the executor
// compares the first and, for a deletion, not the second.
func (o *Operation) Read(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (ports.RepoState, error) {
	state, err := o.repos.GetRepository(ctx, access, r.Owner, r.Name)
	if err != nil {
		return ports.RepoState{}, err
	}
	if !validVisibility(state) {
		state.Visibility = ""
	}
	return state, nil
}

// Change sends the one delete request. ChangeAccepted is the answer only for
// HTTP 204 (S-14). Any other 2xx is no answer, which the executor sends to the
// state check. Errors are returned as the gateway gave them.
func (o *Operation) Change(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (exec.ChangeStatus, error) {
	deleted, err := o.repos.DeleteRepository(ctx, access, r.Owner, r.Name)
	if err != nil {
		return 0, err
	}
	if deleted.Status == statusNoContent {
		return exec.ChangeAccepted, nil
	}
	return 0, nil
}

// CheckState is the state check after an ambiguous delete request, option (d)
// of OQ-4 (spec §4.11): at most two reads, neither a retry.
//
// Read 1 is by the confirmed identifier. Its 404 goes on to read 2; any other
// error is returned as it came (the executor stops the batch for 401, a rate
// limit and SSO, probes another 403, and keeps everything else "unknown"). A 200
// with the confirmed identifier, whatever its name, is "not applied" and read 2
// is not made; a 200 with any other identifier is evidence about another
// repository and is reported with that identifier, so the executor ignores it.
//
// Read 2 is by the confirmed owner and name. Its 404 after read 1's 404 is
// "applied". Its 200, which the executor reads as "cannot be determined", and
// any error leave the repository undetermined or stop the batch.
func (o *Operation) CheckState(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (exec.StateResult, error) {
	byID, err := o.repos.GetRepositoryByID(ctx, access, r.ID)
	switch {
	case err == nil:
		if r.ID > 0 && byID.ID == r.ID {
			return exec.StateResult{State: exec.StateNotApplied, EvidenceID: r.ID}, nil
		}
		return exec.StateResult{EvidenceID: byID.ID}, nil
	case !isNotFound(err):
		return exec.StateResult{}, err
	}

	if _, err := o.repos.GetRepository(ctx, access, r.Owner, r.Name); err != nil {
		if isNotFound(err) {
			return exec.StateResult{State: exec.StateApplied, EvidenceID: r.ID}, nil
		}
		return exec.StateResult{}, err
	}
	// The name still answers although the identifier does not: undetermined.
	return exec.StateResult{}, nil
}

// isNotFound reports a 404 from a read: the one status that says the
// repository is not there. A redirect, a 5xx and every other answer are not.
func isNotFound(err error) bool {
	var unexpected *ports.UnexpectedError
	return errors.As(err, &unexpected) && unexpected.Status == statusNotFound
}

// validVisibility is the one visibility rule (S-13, UC-04 S-7): the state's
// visibility is "public" or "private" in any ASCII casing and, when the
// "private" field is present, agrees with it. A missing visibility is never
// derived from "private". The rule is the one of core/visibility, duplicated
// here with its own test table (plan A-4).
func validVisibility(s ports.RepoState) bool {
	var isPrivate bool
	switch asciiLower(s.Visibility) {
	case "public":
	case "private":
		isPrivate = true
	default:
		return false
	}
	if private, present := s.Private.Value(); present && private != isPrivate {
		return false
	}
	return true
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
