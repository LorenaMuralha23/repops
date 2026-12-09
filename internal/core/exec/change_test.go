package exec_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

const archived = "Repository was archived so is read-only."
const inProgress = "Failed to update visibility. A previous visibility change is still in progress."

// secondChange is one scripted answer to the change request of repository 2 of
// 3, with what must follow it.
type secondChange struct {
	name   string
	op     plan.Operation
	reply  execfake.ChangeReply
	state  []execfake.StateReply
	probe  []testfakes.UserReply
	w      want
	stop   exec.Reason // empty: repository 3 is processed
	checks int         // state checks
}

// run checks one case: exactly one change request, only the stated follow-up
// reads, the entry, and whether the batch goes on (AC-07).
func (c secondChange) run(t *testing.T) {
	t.Run(c.name+", "+c.op.Kind().String(), func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := newHarness(t, c.op, 3)
			h.fake.Changes[2] = []execfake.ChangeReply{c.reply}
			h.fake.States[2] = c.state
			h.gw.Users = c.probe
			report := h.run(context.Background())

			check(t, report.Entries[0], succeeded)
			check(t, report.Entries[1], c.w)
			h.counts(2, 1, 1, c.checks)
			h.probes(len(c.probe))
			if c.stop != "" {
				check(t, report.Entries[2], want{outcome: status.NotExecuted, reason: c.stop})
				h.counts(3, 0, 0, 0)
			} else {
				check(t, report.Entries[2], succeeded)
				h.counts(3, 1, 1, 0)
			}
			if report.Stop.Reason != c.stop {
				t.Errorf("stop = %q, want %q", report.Stop.Reason, c.stop)
			}
		})
	})
}

func fails(reason exec.Reason, phrase exec.Phrase, text string) want {
	return want{outcome: status.Failed, reason: reason, phrase: phrase, text: text}
}

func unknown(phrase exec.Phrase) want {
	return want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: phrase}
}

func answer(err error) execfake.ChangeReply { return execfake.ChangeReply{Err: err} }

// UC-06 AC-07, AC-10, AC-13 (S-5, S-6): the responses that are not ambiguous,
// and the ambiguous ones, each with one change request and no more.
func TestChangeResponses(t *testing.T) {
	cannotTell := []execfake.StateReply{{Err: &ports.NetworkError{}}}
	for _, op := range []plan.Operation{toPrivate, deletion} {
		cases := []secondChange{
			{name: "401", reply: answer(ports.ErrRejected),
				w: fails(exec.ReasonCredentialRejected, "", ""), stop: exec.ReasonCredentialRejected},
			{name: "untyped 401", reply: answer(httpError(401, "x")),
				w: fails(exec.ReasonCredentialRejected, "", ""), stop: exec.ReasonCredentialRejected},
			{name: "rate limit", reply: answer(&ports.RateLimitError{Secondary: true}),
				w: fails(exec.ReasonRateLimit, "", ""), stop: exec.ReasonRateLimit},
			{name: "untyped 429", reply: answer(httpError(429, "x")),
				w: fails(exec.ReasonRateLimit, "", ""), stop: exec.ReasonRateLimit},
			{name: "redirect 307", reply: answer(httpError(307, "Moved")), w: fails(exec.ReasonChangedSincePreview, "", "")},
			{name: "redirect 301", reply: answer(httpError(301, "Moved")), w: fails(exec.ReasonChangedSincePreview, "", "")},
			{name: "SSO", reply: answer(&ports.ForbiddenError{SSO: true, Detail: safe("sso")}),
				w: fails(exec.ReasonAccessRestricted, exec.PhraseSSO, ""), stop: exec.ReasonAccessRestricted},
			{name: "untyped 403", reply: answer(httpError(403, "no")),
				probe: []testfakes.UserReply{userReply("repo", "delete_repo")}, w: fails(exec.ReasonForbidden, "", "no")},
			{name: "404", reply: answer(httpError(404, "Not Found")), w: fails(exec.ReasonNotFound, "", "")},
			{name: "409", reply: answer(httpError(409, "conflict")), w: fails(exec.ReasonRefused, "", "conflict")},
			{name: "422 other", reply: answer(httpError(422, "invalid")), w: fails(exec.ReasonRefused, "", "invalid")},
			// The whole 4xx range is a refusal, not an ambiguous result (QA-V81).
			{name: "451", reply: answer(httpError(451, "legal")), w: fails(exec.ReasonRefused, "", "legal")},
			{name: "499", reply: answer(httpError(499, "last")), w: fails(exec.ReasonRefused, "", "last")},
			{name: "not sent for certain", reply: answer(&ports.NetworkError{NotSent: true}),
				w: fails(exec.ReasonNetwork, "", "")},
			{name: "network error", reply: answer(&ports.NetworkError{}), state: cannotTell,
				w: unknown(exec.PhraseNetwork), checks: 1},
			{name: "timeout", reply: answer(timeout()), state: cannotTell, w: unknown(exec.PhraseNetwork), checks: 1},
			{name: "500", reply: answer(httpError(500, "boom")), state: cannotTell,
				w: unknown(exec.PhraseUnexpected), checks: 1},
			{name: "unreadable", reply: answer(httpError(200, "malformed")), state: cannotTell,
				w: unknown(exec.PhraseUnexpected), checks: 1},
			{name: "undeclared status", reply: answer(httpError(202, "")), state: cannotTell,
				w: unknown(exec.PhraseUnexpected), checks: 1},
			{name: "no status", reply: answer(httpError(0, "")), state: cannotTell,
				w: unknown(exec.PhraseUnexpected), checks: 1},
			{name: "unknown error", reply: answer(errors.New("something else")), state: cannotTell,
				w: unknown(exec.PhraseUnexpected), checks: 1},
			{name: "no error and no answer", reply: execfake.ChangeReply{}, state: cannotTell,
				w: unknown(exec.PhraseUnexpected), checks: 1},
			{name: "unknown answer", reply: execfake.ChangeReply{Status: 2}, state: cannotTell,
				w: unknown(exec.PhraseUnexpected), checks: 1},
			{name: "success together with an error", reply: execfake.ChangeReply{Status: exec.ChangeAccepted,
				Err: &ports.NetworkError{}}, state: cannotTell, w: unknown(exec.PhraseNetwork), checks: 1},
		}
		for _, c := range cases {
			c.op = op
			c.run(t)
		}
	}
}

// UC-06 AC-09, AC-10, QA-A29: the two messages that count, only for a
// visibility change.
func TestChangeRecognizedMessages(t *testing.T) {
	repositoryOK := []testfakes.UserReply{userReply("repo", "delete_repo")}
	for _, c := range []secondChange{
		{name: "archived", op: toPrivate, reply: answer(forbidden(archived)), w: fails(exec.ReasonRefused, "", archived)},
		{name: "archived, untyped 403", op: toPrivate, reply: answer(httpError(403, archived)),
			w: fails(exec.ReasonRefused, "", archived)},
		{name: "another 403 text", op: toPrivate, reply: answer(forbidden("Repository is archived.")),
			probe: repositoryOK, w: fails(exec.ReasonForbidden, "", "Repository is archived.")},
		{name: "archived text on a deletion", op: deletion, reply: answer(forbidden(archived)),
			probe: repositoryOK, w: fails(exec.ReasonForbidden, "", archived)},
		{name: "still in progress", op: toPrivate, reply: answer(httpError(422, inProgress)),
			w: fails(exec.ReasonRefused, exec.PhraseTryAgainLater, inProgress)},
		{name: "in-progress text on a deletion", op: deletion, reply: answer(httpError(422, inProgress)),
			w: fails(exec.ReasonRefused, "", inProgress)},
		{name: "in-progress text with another status", op: toPrivate, reply: answer(httpError(409, inProgress)),
			w: fails(exec.ReasonRefused, "", inProgress)},
	} {
		c.run(t)
	}
}

// UC-06 AC-08, D-038(1)(2): the probe after a 403 on the change request.
func TestChangeForbiddenProbe(t *testing.T) {
	stop := func(c secondChange, reason exec.Reason, phrase exec.Phrase, text string) secondChange {
		c.w, c.stop = fails(reason, phrase, text), reason
		return c
	}
	probe := func(name string, op plan.Operation, reply testfakes.UserReply) secondChange {
		return secondChange{name: name, op: op, reply: answer(forbidden("no")), probe: []testfakes.UserReply{reply}}
	}
	repository := probe("repository-specific", deletion, userReply("repo", "delete_repo"))
	repository.w = fails(exec.ReasonForbidden, "", "no")
	visibility := probe("repository-specific", toPrivate, userReply("repo"))
	visibility.w = fails(exec.ReasonForbidden, "", "no")
	undetermined := probe("probe timeout", deletion, testfakes.UserReply{Err: timeout()})
	undetermined.w = fails(exec.ReasonForbidden, exec.PhraseCauseUndetermined, "no")

	for _, c := range []secondChange{
		repository, visibility, undetermined,
		stop(probe("probe 401", deletion, testfakes.UserReply{Err: ports.ErrRejected}),
			exec.ReasonCredentialRejected, "", ""),
		stop(probe("probe rate limit", deletion, testfakes.UserReply{Err: &ports.RateLimitError{}}),
			exec.ReasonRateLimit, "", ""),
		stop(probe("probe 403", deletion, testfakes.UserReply{Err: httpError(403, "suspended")}),
			exec.ReasonAccessRestricted, "", "suspended"),
		stop(probe("without delete_repo", deletion, userReply("repo")),
			exec.ReasonInsufficientPermission, exec.PhrasePermissionRemoved, ""),
		stop(probe("without repo", toPrivate, userReply("read:org")),
			exec.ReasonInsufficientPermission, exec.PhrasePermissionRemoved, ""),
	} {
		c.run(t)
	}
}

// UC-06 AC-13, S-7: only positive evidence about the confirmed identifier
// changes the outcome of an ambiguous request.
func TestStateCheck(t *testing.T) {
	found := func(state exec.State, id int64) []execfake.StateReply {
		return []execfake.StateReply{{Result: exec.StateResult{State: state, EvidenceID: id}}}
	}
	failedCheck := func(err error) []execfake.StateReply { return []execfake.StateReply{{Err: err}} }
	for _, op := range []plan.Operation{toPrivate, deletion} {
		notApplied := fails(exec.ReasonNotApplied, exec.PhraseNetwork, "")
		if op == toPrivate {
			notApplied = unknown(exec.PhraseNetwork) // the old visibility may still be changing (D-032)
		}
		cannotTell := unknown(exec.PhraseNetwork)
		for _, c := range []secondChange{
			{name: "applied", state: found(exec.StateApplied, 2), w: succeeded},
			{name: "not applied", state: found(exec.StateNotApplied, 2), w: notApplied},
			{name: "applied, other identifier", state: found(exec.StateApplied, 3), w: cannotTell},
			{name: "applied, no identifier", state: found(exec.StateApplied, 0), w: cannotTell},
			{name: "not applied, other identifier", state: found(exec.StateNotApplied, 3), w: cannotTell},
			{name: "no state", state: found(0, 2), w: cannotTell},
			{name: "unknown state", state: found(7, 2), w: cannotTell},
			{name: "applied with an error", state: []execfake.StateReply{{
				Result: exec.StateResult{State: exec.StateApplied, EvidenceID: 2}, Err: timeout()}}, w: cannotTell},
			{name: "network error", state: failedCheck(&ports.NetworkError{}), w: cannotTell},
			{name: "500", state: failedCheck(httpError(500, "x")), w: cannotTell},
			{name: "404 by name", state: failedCheck(httpError(404, "Not Found")), w: cannotTell},
			{name: "redirect", state: failedCheck(httpError(301, "")), w: cannotTell},
			{name: "unreadable", state: failedCheck(httpError(200, "")), w: cannotTell},
			{name: "unknown error", state: failedCheck(errors.New("x")), w: cannotTell},
		} {
			c.op, c.reply, c.checks = op, answer(timeout()), 1
			c.run(t)
		}
	}
}

// UC-06 AC-14, D-054 OQ-3: a batch-stopping answer to the state check leaves
// the repository unknown, with the cause as detail, and stops the batch.
func TestStateCheckStops(t *testing.T) {
	repositoryOK := userReply("repo", "delete_repo")
	for _, tc := range []struct {
		name  string
		err   error
		probe []testfakes.UserReply
		stop  exec.Reason
	}{
		{"rate limit", &ports.RateLimitError{}, nil, exec.ReasonRateLimit},
		{"untyped 429", httpError(429, ""), nil, exec.ReasonRateLimit},
		{"401", ports.ErrRejected, nil, exec.ReasonCredentialRejected},
		{"untyped 401", httpError(401, ""), nil, exec.ReasonCredentialRejected},
		{"SSO", &ports.ForbiddenError{SSO: true}, nil, exec.ReasonAccessRestricted},
		{"global 403", forbidden("no"), []testfakes.UserReply{{Err: httpError(403, "suspended")}},
			exec.ReasonAccessRestricted},
		{"permission removed", httpError(403, "no"), []testfakes.UserReply{userReply("repo")},
			exec.ReasonInsufficientPermission},
		// Not global: stays unknown and the batch goes on (A-1).
		{"repository-specific 403", forbidden("no"), []testfakes.UserReply{repositoryOK}, ""},
		{"undetermined 403", forbidden("no"), []testfakes.UserReply{{Err: timeout()}}, ""},
	} {
		phrase := exec.Phrase(tc.stop)
		if tc.stop == "" {
			phrase = exec.PhraseUnexpected
		}
		secondChange{name: tc.name, op: deletion, reply: answer(httpError(502, "")),
			state: []execfake.StateReply{{Err: tc.err}}, probe: tc.probe, checks: 1,
			w: unknown(phrase), stop: tc.stop}.run(t)
	}
}

func TestStateCheckRateLimitRetry(t *testing.T) { // S-8: "retry after" follows the detail
	synctest.Test(t, func(t *testing.T) {
		reset := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
		h := newHarness(t, deletion, 2)
		h.fake.Changes[1] = []execfake.ChangeReply{answer(timeout())}
		h.fake.States[1] = []execfake.StateReply{{Err: &ports.RateLimitError{ResetAt: reset}}}
		report := h.run(context.Background())
		retry := exec.Retry{At: reset}
		if report.Entries[0].Retry != retry || report.Entries[1].Retry != retry || report.Stop.Retry != retry {
			t.Errorf("retry: %+v, %+v, stop %+v", report.Entries[0].Retry, report.Entries[1].Retry, report.Stop.Retry)
		}
		if report.Class() != status.ClassFailure {
			t.Errorf("class = %v, want failure", report.Class())
		}
	})
}
