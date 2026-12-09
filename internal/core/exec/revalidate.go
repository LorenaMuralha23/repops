package exec

import (
	"context"
	"errors"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
)

// verdict is the result of one started repository, and the batch stop it
// causes, if any.
type verdict struct {
	outcome status.Outcome
	reason  Reason
	detail  Detail
	retry   Retry
	stop    Stop
}

func failed(reason Reason, detail Detail) verdict {
	return verdict{outcome: status.Failed, reason: reason, detail: detail}
}

// interrupted is the verdict of a started repository that an interrupt cut
// short before its change request, with no copy running (D-054 OQ-4).
func interrupted() verdict { return failed(ReasonInterrupted, Detail{}) }

// aborted reports that a read before the change request was ended by the
// interrupt: it then returns ctx.Err(). A response that did arrive keeps its
// own row, so a batch stop is never hidden.
func (b *batch) aborted(err error) bool {
	return errors.Is(err, context.Canceled) && b.interrupted()
}

// cause is a batch-stopping failure (BR-18).
type cause struct {
	reason Reason
	detail Detail
	retry  Retry
}

// stopped is the verdict of the repository whose request got the response.
func (c cause) stopped() verdict {
	return verdict{outcome: status.Failed, reason: c.reason, detail: c.detail, retry: c.retry,
		stop: Stop{Reason: c.reason, Retry: c.retry}}
}

// normalize gives an untyped 401, 403 or 429 the meaning of its typed error,
// so that it can never pass as an ordinary refusal (plan §4.3, fail closed).
func normalize(err error) error {
	var u *ports.UnexpectedError
	if !errors.As(err, &u) {
		return err
	}
	switch u.Status {
	case 401:
		return ports.ErrRejected
	case 403:
		return &ports.ForbiddenError{Step: u.Step, Detail: u.Detail}
	case 429:
		return &ports.RateLimitError{Step: u.Step, Secondary: true}
	default:
		return err
	}
}

// directStop recognizes the responses that stop the batch on their own, with
// no probe: a rejected credential, a rate limit and an SSO restriction.
func directStop(err error) (cause, bool) {
	var (
		rateLimit *ports.RateLimitError
		forbidden *ports.ForbiddenError
	)
	switch {
	case errors.Is(err, ports.ErrRejected):
		return cause{reason: ReasonCredentialRejected}, true
	case errors.As(err, &rateLimit):
		return cause{reason: ReasonRateLimit,
			retry: Retry{At: rateLimit.ResetAt, Wait: rateLimit.RetryAfter}}, true
	case errors.As(err, &forbidden) && forbidden.SSO:
		return cause{reason: ReasonAccessRestricted, detail: Detail{Phrase: PhraseSSO}}, true
	default:
		return cause{}, false
	}
}

// probe runs the one read-only check after any other 403 (ADR-0005 item 4a).
// The cause is meaningful only with auth.ReachGlobal. No Reach (zero) means the
// interrupt aborted the probe, which a detached context never does. Any other
// result than global and repository-specific is undetermined.
func (b *batch) probe(ctx context.Context) (cause, auth.Reach) {
	reach, err := auth.ProbeAccess(ctx, b.cfg.Gateway, b.access, b.scopes())
	switch reach {
	case auth.ReachRepository:
		return cause{}, auth.ReachRepository
	case auth.ReachGlobal:
	case 0:
		if errors.Is(err, auth.ErrInterrupted) && b.interrupted() {
			return cause{}, 0
		}
		return cause{}, auth.ReachUndetermined
	default:
		return cause{}, auth.ReachUndetermined
	}
	if c, ok := directStop(err); ok {
		return c, auth.ReachGlobal
	}
	if errors.Is(err, auth.ErrPermissionRemoved) {
		return cause{reason: ReasonInsufficientPermission,
			detail: Detail{Phrase: PhrasePermissionRemoved}}, auth.ReachGlobal
	}
	// A global result stops the batch even if its error is not recognized.
	c := cause{reason: ReasonAccessRestricted}
	var restricted *auth.AccessRestrictedError
	if errors.As(err, &restricted) {
		c.detail.Text = restricted.Detail
	}
	return c, auth.ReachGlobal
}

// revalidate reads the repository and compares it with the confirmed snapshot
// (UC-06 §4.4, first match wins). proceed is true only when everything
// matches; otherwise the verdict is final.
func (b *batch) revalidate(r model.RepoSnapshot) (v verdict, proceed bool) {
	state, err := b.cfg.Operation.Read(b.ctx, b.access, r)
	if err != nil {
		return b.readFailure(normalize(err)), false
	}
	c := b.compare(r, state)
	switch c.result {
	case stateMatches:
		return verdict{}, true
	case stateIncomplete:
		return failed(ReasonRevalidationFailed, Detail{Phrase: PhraseUnexpected}), false
	case stateSkipped:
		return verdict{outcome: status.Skipped, reason: Reason(c.skip.String())}, false
	default:
		return failed(ReasonChangedSincePreview, Detail{}), false
	}
}

// comparison is how a read relates to the confirmed snapshot. The zero result
// is not a match.
type comparison struct {
	result stateResult
	skip   plan.SkipReason // with stateSkipped
}

type stateResult int

const (
	stateIncomplete stateResult = iota
	stateChanged
	stateSkipped
	stateMatches
)

func (b *batch) compare(r model.RepoSnapshot, state ports.RepoState) comparison {
	// Completeness comes first: an absent value must never be read as
	// "not a fork" or "not archived".
	isFork, forkPresent := state.IsFork.Value()
	isArchived, archivedPresent := state.IsArchived.Value()
	if state.ID <= 0 || state.Owner == "" || state.Name == "" || state.Visibility == "" ||
		!forkPresent || !archivedPresent {
		return comparison{result: stateIncomplete}
	}
	// Identity before the BR-13 skip (S-4).
	if state.ID != r.ID || state.Owner != r.Owner || state.Name != r.Name {
		return comparison{result: stateChanged}
	}
	if skip := plan.Skip(b.op, state.Visibility, isFork, isArchived); skip != plan.NotSkipped {
		return comparison{result: stateSkipped, skip: skip}
	}
	if !strings.EqualFold(state.Visibility, r.Visibility) || isFork != r.IsFork ||
		(b.op.Kind() == plan.KindChangeVisibility && isArchived != r.IsArchived) {
		return comparison{result: stateChanged}
	}
	return comparison{result: stateMatches}
}

// readFailure classifies a revalidation that returned an error (UC-06 §4.4
// rows 1 to 8). err is normalized.
func (b *batch) readFailure(err error) verdict {
	if c, ok := directStop(err); ok {
		return c.stopped()
	}
	var (
		forbidden  *ports.ForbiddenError
		unexpected *ports.UnexpectedError
		network    *ports.NetworkError
	)
	switch {
	case b.aborted(err):
		return interrupted()
	case errors.As(err, &forbidden):
		c, reach := b.probe(b.ctx)
		switch reach {
		case 0:
			return interrupted()
		case auth.ReachGlobal:
			return c.stopped()
		case auth.ReachRepository:
			return failed(ReasonRevalidationFailed, Detail{Phrase: PhraseForbidden})
		default:
			return failed(ReasonRevalidationFailed, Detail{Phrase: PhraseForbiddenUndetermined})
		}
	case errors.As(err, &unexpected):
		if unexpected.Redirect() || unexpected.Status == 404 {
			return failed(ReasonChangedSincePreview, Detail{})
		}
		return failed(ReasonRevalidationFailed, Detail{Phrase: PhraseUnexpected, Text: unexpected.Detail})
	case errors.As(err, &network), errors.Is(err, context.DeadlineExceeded):
		return failed(ReasonRevalidationFailed, Detail{Phrase: PhraseNetwork})
	default:
		return failed(ReasonRevalidationFailed, Detail{Phrase: PhraseUnexpected})
	}
}
