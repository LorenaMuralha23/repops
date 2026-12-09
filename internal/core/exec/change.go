package exec

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
)

// GitHub's messages that change a classification, for a visibility change only
// (ADR-0005 item 4a row 3 and item 5, PoC-4). Another text falls through to the
// general row, which is still per repository and still safe.
const (
	archivedMessage = "Repository was archived so is read-only."
	inProgressPart  = "previous visibility change is still in progress"
)

// detached is the context of a request that must complete: the change request,
// and the probe and state check that follow it (S-10, ADR-0002 item 6). An
// interrupt does not cancel it; its own deadline does.
func (b *batch) detached() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(b.ctx), completionTimeout)
}

// change sends the change request, once, and classifies the response (UC-06
// §4.6, first match wins). This is the only call of Operation.Change; nothing
// here or above returns to it (FR-35).
func (b *batch) change(r model.RepoSnapshot) verdict {
	ctx, cancel := b.detached()
	defer cancel()
	answer, err := b.cfg.Operation.Change(ctx, b.cfg.Access, r)
	b.lastChange = time.Now()

	if err == nil {
		if answer == ChangeAccepted {
			return verdict{outcome: status.Succeeded}
		}
		return b.checkState(r, PhraseUnexpected)
	}
	err = normalize(err)
	if c, ok := directStop(err); ok {
		return c.stopped()
	}
	var (
		forbidden  *ports.ForbiddenError
		unexpected *ports.UnexpectedError
		network    *ports.NetworkError
	)
	switch {
	case errors.As(err, &forbidden):
		return b.changeForbidden(forbidden)
	case errors.As(err, &unexpected):
		switch {
		case unexpected.Redirect():
			return failed(ReasonChangedSincePreview, Detail{})
		case unexpected.Status == 422 && b.op.Kind() == plan.KindChangeVisibility &&
			strings.Contains(unexpected.Detail.String(), inProgressPart):
			return failed(ReasonRefused, Detail{Phrase: PhraseTryAgainLater, Text: unexpected.Detail})
		case unexpected.Status == 404:
			return failed(ReasonNotFound, Detail{})
		case unexpected.Status >= 400 && unexpected.Status <= 499:
			return failed(ReasonRefused, Detail{Text: unexpected.Detail})
		}
		return b.checkState(r, PhraseUnexpected)
	case errors.As(err, &network):
		if network.NotSent {
			return failed(ReasonNetwork, Detail{})
		}
		return b.checkState(r, PhraseNetwork)
	case errors.Is(err, context.DeadlineExceeded):
		return b.checkState(r, PhraseNetwork)
	default:
		return b.checkState(r, PhraseUnexpected)
	}
}

// changeForbidden classifies a 403 on the change request that is neither a rate
// limit nor an SSO restriction. The change was refused, so no state check.
func (b *batch) changeForbidden(forbidden *ports.ForbiddenError) verdict {
	if b.op.Kind() == plan.KindChangeVisibility && forbidden.Detail.String() == archivedMessage {
		return failed(ReasonRefused, Detail{Text: forbidden.Detail}) // QA-A29: no probe
	}
	ctx, cancel := b.detached()
	defer cancel()
	c, reach := b.probe(ctx)
	switch reach {
	case auth.ReachGlobal:
		return c.stopped()
	case auth.ReachRepository:
		return failed(ReasonForbidden, Detail{Text: forbidden.Detail})
	default:
		return failed(ReasonForbidden, Detail{Phrase: PhraseCauseUndetermined, Text: forbidden.Detail})
	}
}

// checkState reads the actual state once after an ambiguous change request
// (UC-06 §4.10, BR-20). original names the failure of the change request.
func (b *batch) checkState(r model.RepoSnapshot, original Phrase) verdict {
	unknown := verdict{outcome: status.Unknown, reason: ReasonVerify, detail: Detail{Phrase: original}}

	ctx, cancel := b.detached()
	defer cancel()
	result, err := b.cfg.Operation.CheckState(ctx, b.cfg.Access, r)
	if err != nil {
		return b.stateCheckFailure(normalize(err), unknown)
	}
	if result.EvidenceID != r.ID {
		return unknown
	}
	switch result.State {
	case StateApplied:
		return verdict{outcome: status.Succeeded}
	case StateNotApplied:
		// A visibility change may still be in progress (D-032): only a
		// deletion is known not to be applied.
		if b.op.Kind() != plan.KindChangeVisibility {
			return failed(ReasonNotApplied, Detail{Phrase: original})
		}
	}
	return unknown
}

// stateCheckFailure keeps the repository "unknown"; a batch-stopping response
// becomes its detail and stops the batch (D-054 OQ-3).
func (b *batch) stateCheckFailure(err error, unknown verdict) verdict {
	c, stops := directStop(err)
	var forbidden *ports.ForbiddenError
	if !stops && errors.As(err, &forbidden) {
		ctx, cancel := b.detached()
		defer cancel()
		var reach auth.Reach
		c, reach = b.probe(ctx)
		stops = reach == auth.ReachGlobal
	}
	if !stops {
		return unknown
	}
	unknown.detail = Detail{Phrase: Phrase(c.reason)}
	unknown.retry = c.retry
	unknown.stop = Stop{Reason: c.reason, Retry: c.retry}
	return unknown
}
