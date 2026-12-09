package exec_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

// secondRevalidation runs a batch of 3 whose second revalidation is scripted,
// and checks that no change request follows it and that 1 and 3 are processed.
func secondRevalidation(t *testing.T, op plan.Operation, alter func(*model.RepoSnapshot),
	reply func(r model.RepoSnapshot) execfake.ReadReply, w want) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, op, 3)
		if alter != nil {
			alter(&h.repos[1])
		}
		h.fake.Reads[2] = []execfake.ReadReply{reply(h.repos[1])}
		report := h.run(context.Background())
		check(t, report.Entries[0], succeeded)
		check(t, report.Entries[1], w)
		check(t, report.Entries[2], succeeded)
		h.counts(2, 1, 0, 0)
		h.counts(3, 1, 1, 0)
	})
}

func read(edit func(*ports.RepoState)) func(model.RepoSnapshot) execfake.ReadReply {
	return func(r model.RepoSnapshot) execfake.ReadReply {
		s := matching(r)
		edit(&s)
		return execfake.ReadReply{State: s}
	}
}

func readError(err error) func(model.RepoSnapshot) execfake.ReadReply {
	return func(model.RepoSnapshot) execfake.ReadReply { return execfake.ReadReply{Err: err} }
}

// UC-06 AC-03, BR-17: anything that moved or differs is "changed since preview".
func TestRevalidationChangedSincePreview(t *testing.T) {
	changed := want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}
	for _, tc := range []struct {
		name  string
		op    plan.Operation
		reply func(model.RepoSnapshot) execfake.ReadReply
	}{
		{"renamed (301)", deletion, readError(httpError(301, "Moved Permanently"))},
		{"redirect 307", deletion, readError(httpError(307, ""))},
		{"gone (404)", deletion, readError(httpError(404, "Not Found"))},
		{"recreated: new identifier", deletion, read(func(s *ports.RepoState) { s.ID = 99 })},
		{"transferred", deletion, read(func(s *ports.RepoState) { s.Owner = "Other" })},
		{"owner casing", deletion, read(func(s *ports.RepoState) { s.Owner = "owner" })},
		{"name differs", toPrivate, read(func(s *ports.RepoState) { s.Name = "Repo-2" })},
		{"visibility changed (deletion)", deletion, read(func(s *ports.RepoState) { s.Visibility = "private" })},
		{"fork status changed (deletion)", deletion, read(func(s *ports.RepoState) { s.IsFork = ports.FlagTrue })},
		{"another visibility (visibility change)", toPrivate,
			read(func(s *ports.RepoState) { s.Visibility = "internal" })},
	} {
		t.Run(tc.name, func(t *testing.T) { secondRevalidation(t, tc.op, nil, tc.reply, changed) })
	}
}

// A push, description or archived change does not block a deletion (plan §6.4).
func TestRevalidationIgnoresArchivedForDeletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, deletion, 1)
		s := matching(h.repos[0])
		s.IsArchived = ports.FlagTrue
		h.fake.Reads[1] = []execfake.ReadReply{{State: s}}
		check(t, h.run(context.Background()).Entries[0], succeeded)
	})
}

// UC-06 AC-04, BR-13, S-4.
func TestRevalidationSkips(t *testing.T) {
	skip := func(r string) want { return want{outcome: status.Skipped, reason: exec.Reason(r)} }
	for _, tc := range []struct {
		name string
		edit func(*ports.RepoState)
		w    want
	}{
		{"already in the target", func(s *ports.RepoState) { s.Visibility = "private" }, skip("already private")},
		{"fork", func(s *ports.RepoState) { s.IsFork = ports.FlagTrue }, skip("fork: visibility cannot be changed")},
		{"archived", func(s *ports.RepoState) { s.IsArchived = ports.FlagTrue }, skip("archived")},
		{"fork and archived", func(s *ports.RepoState) { s.IsFork, s.IsArchived = ports.FlagTrue, ports.FlagTrue },
			skip("fork: visibility cannot be changed")},
		{"target and archived", func(s *ports.RepoState) { s.Visibility, s.IsArchived = "private", ports.FlagTrue },
			skip("already private")},
		{"renamed and archived", func(s *ports.RepoState) { s.Name, s.IsArchived = "new", ports.FlagTrue },
			want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}},
	} {
		t.Run(tc.name, func(t *testing.T) { secondRevalidation(t, toPrivate, nil, read(tc.edit), tc.w) })
	}
}

func TestRevalidationSkipOnlyExitsSuccess(t *testing.T) { // AC-04 exit status
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, toPrivate, 1)
		s := matching(h.repos[0])
		s.IsArchived = ports.FlagTrue
		h.fake.Reads[1] = []execfake.ReadReply{{State: s}}
		if got := h.run(context.Background()).Class(); got != status.ClassSuccess {
			t.Errorf("class = %v, want success", got)
		}
		h.counts(1, 1, 0, 0)
	})
}

// UC-06 AC-05, QA-V76: only a complete, matching read proceeds. An absent value
// is never read as "no", and BR-13 is not applied to an incomplete response.
func TestRevalidationCouldNotBeCompleted(t *testing.T) {
	revalidation := func(phrase exec.Phrase, text string) want {
		return want{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: phrase, text: text}
	}
	unexpected := revalidation(exec.PhraseUnexpected, "")
	network := revalidation(exec.PhraseNetwork, "")
	for _, tc := range []struct {
		name  string
		reply func(model.RepoSnapshot) execfake.ReadReply
		w     want
	}{
		{"matching state together with an error", func(r model.RepoSnapshot) execfake.ReadReply {
			return execfake.ReadReply{State: matching(r), Err: &ports.NetworkError{}}
		}, network},
		{"network error", readError(&ports.NetworkError{}), network},
		{"timeout", readError(timeout()), network},
		{"deadline", readError(context.DeadlineExceeded), network},
		{"500", readError(httpError(500, "boom")), revalidation(exec.PhraseUnexpected, "boom")},
		{"unreadable body", readError(httpError(200, "")), unexpected},
		{"other 4xx", readError(httpError(451, "legal")), revalidation(exec.PhraseUnexpected, "legal")},
		{"unknown error", readError(errors.New("something else")), unexpected},
		{"empty result", func(model.RepoSnapshot) execfake.ReadReply { return execfake.ReadReply{} }, unexpected},
		{"no identifier", read(func(s *ports.RepoState) { s.ID = 0 }), unexpected},
		{"no owner", read(func(s *ports.RepoState) { s.Owner = "" }), unexpected},
		{"no name", read(func(s *ports.RepoState) { s.Name = "" }), unexpected},
		{"no visibility", read(func(s *ports.RepoState) { s.Visibility = "" }), unexpected},
		{"fork absent", read(func(s *ports.RepoState) { s.IsFork = ports.FlagAbsent }), unexpected},
		{"fork unknown value", read(func(s *ports.RepoState) { s.IsFork = 7 }), unexpected},
		{"archived absent", read(func(s *ports.RepoState) { s.IsArchived = ports.FlagAbsent }), unexpected},
		{"already in the target but fork absent",
			read(func(s *ports.RepoState) { s.Visibility, s.IsFork = "private", ports.FlagAbsent }), unexpected},
		{"fork but archived absent",
			read(func(s *ports.RepoState) { s.IsFork, s.IsArchived = ports.FlagTrue, ports.FlagAbsent }), unexpected},
	} {
		for _, op := range []plan.Operation{toPrivate, deletion} {
			t.Run(tc.name+", "+op.Kind().String(), func(t *testing.T) { secondRevalidation(t, op, nil, tc.reply, tc.w) })
		}
	}
}

// UC-06 AC-27, ADR-0005 item 4a: a 403 on the revalidation of repository 2 of 3.
func TestRevalidationForbidden(t *testing.T) {
	reset := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	perRepo := func(phrase exec.Phrase) want {
		return want{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: phrase}
	}
	stop := func(reason exec.Reason, phrase exec.Phrase, text string) want {
		return want{outcome: status.Failed, reason: reason, phrase: phrase, text: text}
	}
	withScopes := userReply("repo", "delete_repo")
	for _, tc := range []struct {
		name  string
		op    plan.Operation
		err   error
		probe []testfakes.UserReply
		w     want
		stops bool
	}{
		{"repository-specific", deletion, forbidden("no"), []testfakes.UserReply{withScopes},
			perRepo(exec.PhraseForbidden), false},
		{"untyped 403 is probed too", deletion, httpError(403, "no"), []testfakes.UserReply{withScopes},
			perRepo(exec.PhraseForbidden), false},
		{"visibility needs repo only", toPrivate, forbidden("no"), []testfakes.UserReply{userReply("repo")},
			perRepo(exec.PhraseForbidden), false},
		{"probe timeout", deletion, forbidden("no"), []testfakes.UserReply{{Err: timeout()}},
			perRepo(exec.PhraseForbiddenUndetermined), false},
		{"probe 401", deletion, forbidden("no"), []testfakes.UserReply{{Err: ports.ErrRejected}},
			stop(exec.ReasonCredentialRejected, "", ""), true},
		{"probe rate limit", deletion, forbidden("no"),
			[]testfakes.UserReply{{Err: &ports.RateLimitError{ResetAt: reset}}}, stop(exec.ReasonRateLimit, "", ""), true},
		{"probe 403", deletion, forbidden("no"), []testfakes.UserReply{{Err: httpError(403, "suspended")}},
			stop(exec.ReasonAccessRestricted, "", "suspended"), true},
		{"probe without delete_repo", deletion, forbidden("no"), []testfakes.UserReply{userReply("repo")},
			stop(exec.ReasonInsufficientPermission, exec.PhrasePermissionRemoved, ""), true},
		{"probe without repo", toPrivate, forbidden("no"), []testfakes.UserReply{userReply()},
			stop(exec.ReasonInsufficientPermission, exec.PhrasePermissionRemoved, ""), true},
		{"SSO: no probe", deletion, &ports.ForbiddenError{SSO: true, Detail: safe("sso")}, nil,
			stop(exec.ReasonAccessRestricted, exec.PhraseSSO, ""), true},
		{"untyped 401: no probe", deletion, httpError(401, "x"), nil,
			stop(exec.ReasonCredentialRejected, "", ""), true},
		{"untyped 429: no probe", deletion, httpError(429, "x"), nil, stop(exec.ReasonRateLimit, "", ""), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, tc.op, 3)
				h.fake.Reads[2] = []execfake.ReadReply{{Err: tc.err}}
				h.gw.Users = tc.probe
				report := h.run(context.Background())
				check(t, report.Entries[1], tc.w)
				h.counts(2, 1, 0, 0)
				h.probes(len(tc.probe))
				if tc.stops {
					check(t, report.Entries[2], want{outcome: status.NotExecuted, reason: tc.w.reason})
					h.counts(3, 0, 0, 0)
				} else {
					check(t, report.Entries[2], succeeded)
				}
			})
		})
	}
}

// QA-V91 (3): a read is "interrupted" only when the interrupt is set. A
// cancellation error that nobody asked for is a failed revalidation.
func TestStrayCancellationIsNotAnInterrupt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, deletion, 2)
		h.fake.Reads[1] = []execfake.ReadReply{{Err: context.Canceled}}
		report := h.run(context.Background())
		check(t, report.Entries[0], want{outcome: status.Failed, reason: exec.ReasonRevalidationFailed,
			phrase: exec.PhraseUnexpected})
		check(t, report.Entries[1], succeeded)
		if report.Stop != (exec.Stop{}) {
			t.Errorf("stop = %+v", report.Stop)
		}
		h.counts(1, 1, 0, 0)
	})
}
