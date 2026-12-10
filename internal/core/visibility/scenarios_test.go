package visibility_test

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const (
	archivedMessage = "Repository was archived so is read-only."
	inProgressText  = "Failed to update visibility. A previous visibility change is still in progress."
)

// inBubble runs f in a synctest bubble, so the 1 s spacing costs no real time.
func inBubble(t *testing.T, f func(t *testing.T)) {
	t.Helper()
	synctest.Test(t, f)
}

// opposite is the listing visibility that makes a repository eligible.
func opposite(target plan.Visibility) string {
	if target == plan.Public {
		return "PRIVATE"
	}
	return "PUBLIC"
}

func targets() []plan.Visibility { return []plan.Visibility{plan.Public, plan.Private} }

// The successful path, both directions: per repository a revalidation read and
// exactly one change request with the target, and at least 1 s between the
// return of a change request and the next revalidation (AC-14 at operation
// level, AC-16 first case).
func TestSuccessIsOneReadAndOneChangeWithTheSpacing(t *testing.T) {
	for _, target := range targets() {
		t.Run(target.String(), func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b, c := snap(1, opposite(target)), snap(2, opposite(target)), snap(3, opposite(target))
				e := newEnv(t, target, a, b, c)
				e.ok(a)
				e.ok(b)
				e.ok(c)
				report := e.run(context.Background())
				for _, entry := range report.Entries {
					check(t, entry, succeeded)
				}
				w := target.String()
				wantLog := []string{"GET octo/repo-1", "PATCH octo/repo-1 " + w, "GET octo/repo-2", "PATCH octo/repo-2 " + w,
					"GET octo/repo-3", "PATCH octo/repo-3 " + w}
				if got := e.requests(); !slices.Equal(got, wantLog) {
					t.Fatalf("requests = %v, want %v", got, wantLog)
				}
				for i := 2; i < len(e.rg.Calls); i += 2 {
					if gap := e.rg.Calls[i].At.Sub(e.rg.Calls[i-1].At); gap < time.Second {
						t.Errorf("revalidation %d came %v after the previous change request, want at least 1s", i/2+1, gap)
					}
				}
				if len(e.gw.Calls) != 0 {
					t.Errorf("%d probes on the success path", len(e.gw.Calls))
				}
			})
		})
	}
}

// AC-27: only "public" and "private" in any ASCII casing, consistent with the
// "private" field, pass the revalidation; the rest fails closed with no change
// request, and the others go on.
func TestRevalidationEnforcesPublicOrPrivate(t *testing.T) {
	type tc struct {
		name    string
		target  plan.Visibility
		read    string
		private ports.Flag
		pass    bool
	}
	pub, priv, none := ports.FlagFalse, ports.FlagTrue, ports.FlagAbsent
	cases := []tc{
		{"internal", plan.Public, "internal", priv, false},
		{"internal, private absent", plan.Public, "internal", none, false},
		{"INTERNAL", plan.Public, "INTERNAL", priv, false},
		{"empty visibility, private true", plan.Public, "", priv, false},
		{"empty visibility, private false", plan.Public, "", pub, false},
		{"empty visibility, private absent", plan.Public, "", none, false},
		{"padded", plan.Public, "private ", priv, false},
		{"other letter", plan.Public, "privat\u00e9", priv, false},
		{"other private word", plan.Private, "publ\u0131c", pub, false},
		// QA-U3-1: Unicode lower-casing turns the dotted capital I into "i"; the rule is ASCII only.
		{"PUBLIC with a dotted capital I", plan.Private, "PUBL" + dotI + "C", pub, false},
		{"PRIVATE with a dotted capital I", plan.Public, "PR" + dotI + "VATE", priv, false},
		{"private, private says public", plan.Public, "private", pub, false},
		{"PRIVATE, private says public", plan.Public, "PRIVATE", pub, false},
		{"public, private says private", plan.Private, "public", priv, false},
		{"PUBLIC, private says private", plan.Private, "PUBLIC", priv, false},
		{"private", plan.Public, "private", priv, true},
		{"PRIVATE", plan.Public, "PRIVATE", priv, true},
		{"Private, private absent", plan.Public, "Private", none, true},
		{"public", plan.Private, "public", pub, true},
		{"PUBLIC", plan.Private, "PUBLIC", pub, true},
		{"Public", plan.Private, "Public", pub, true},
		{"pUbLiC, private absent", plan.Private, "pUbLiC", none, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b, d := snap(1, opposite(c.target)), snap(2, opposite(c.target)), snap(3, opposite(c.target))
				e := newEnv(t, c.target, a, b, d)
				e.ok(a)
				st := stateOf(b, c.read)
				st.Private = c.private
				e.read(st)
				if c.pass {
					e.change(e.accepted(b))
				}
				e.ok(d)
				report := e.run(context.Background())
				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[2], succeeded)
				if c.pass {
					check(t, report.Entries[1], succeeded)
					return
				}
				check(t, report.Entries[1], want{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: exec.PhraseUnexpected})
				for _, r := range e.requests() {
					if r == "PATCH octo/repo-2 "+c.target.String() {
						t.Fatal("a change request was sent for the repository that failed revalidation")
					}
				}
				if e.count(testfakes.MethodSetVisibility) != 2 {
					t.Errorf("%d change requests, want 2 (the other repositories)", e.count(testfakes.MethodSetVisibility))
				}
			})
		})
	}
}

// AC-16: every answer that is not a proven 200 is ambiguous; one change request
// is recorded, one state check follows, and the repository is succeeded only if
// the state check proves the confirmed identifier and the target visibility.
func TestAmbiguousChangesAreDecidedByTheStateCheck(t *testing.T) {
	const target = plan.Public
	changes := []struct {
		name   string
		script func(e *env, r model.RepoSnapshot)
		phrase exec.Phrase
	}{
		{"200 with another id", func(e *env, r model.RepoSnapshot) {
			s := e.after(r)
			s.ID = 99
			e.change(ports.VisibilityChange{Status: 200, State: s})
		}, exec.PhraseUnexpected},
		{"200 with the old visibility", func(e *env, r model.RepoSnapshot) {
			e.change(ports.VisibilityChange{Status: 200, State: e.before(r)})
		}, exec.PhraseUnexpected},
		{"200 with an unreadable body", func(e *env, _ model.RepoSnapshot) {
			e.change(ports.VisibilityChange{Status: 200})
		}, exec.PhraseUnexpected},
		{"200 whose private contradicts visibility", func(e *env, r model.RepoSnapshot) {
			s := e.after(r)
			s.Private = ports.FlagTrue
			e.change(ports.VisibilityChange{Status: 200, State: s})
		}, exec.PhraseUnexpected},
		{"201", func(e *env, r model.RepoSnapshot) { e.change(ports.VisibilityChange{Status: 201, State: e.after(r)}) }, exec.PhraseUnexpected},
		{"202", func(e *env, r model.RepoSnapshot) { e.change(ports.VisibilityChange{Status: 202, State: e.after(r)}) }, exec.PhraseUnexpected},
		{"204", func(e *env, _ model.RepoSnapshot) { e.change(ports.VisibilityChange{Status: 204}) }, exec.PhraseUnexpected},
		{"500", func(e *env, _ model.RepoSnapshot) { e.changeErr(httpError(500, "Server Error")) }, exec.PhraseUnexpected},
		{"timeout after a connection", func(e *env, _ model.RepoSnapshot) { e.changeErr(timeout()) }, exec.PhraseNetwork},
		{"connection dropped after the request", func(e *env, _ model.RepoSnapshot) {
			e.changeErr(&ports.NetworkError{Step: ports.StepVisibilityChange})
		}, exec.PhraseNetwork},
	}
	checks := []struct {
		name    string
		script  func(e *env, r model.RepoSnapshot)
		applied bool
	}{
		{"applied", func(e *env, r model.RepoSnapshot) { e.read(e.after(r)) }, true},
		{"old visibility", func(e *env, r model.RepoSnapshot) { e.read(e.before(r)) }, false},
		{"another id", func(e *env, r model.RepoSnapshot) {
			s := e.after(r)
			s.ID = 99
			e.read(s)
		}, false},
		{"404", func(e *env, _ model.RepoSnapshot) { e.readErr(httpError(404, "Not Found")) }, false},
		{"a redirect", func(e *env, _ model.RepoSnapshot) { e.readErr(httpError(301, "")) }, false},
		{"unreadable body", func(e *env, _ model.RepoSnapshot) { e.readErr(httpError(200, "malformed response body")) }, false},
		{"5xx", func(e *env, _ model.RepoSnapshot) { e.readErr(httpError(503, "Unavailable")) }, false},
		{"timeout", func(e *env, _ model.RepoSnapshot) { e.readErr(&ports.NetworkError{Timeout: true}) }, false},
		{"unknown visibility value", func(e *env, r model.RepoSnapshot) { e.read(stateOf(r, "internal")) }, false},
		{"private contradicts visibility", func(e *env, r model.RepoSnapshot) {
			s := e.after(r)
			s.Private = ports.FlagTrue
			e.read(s)
		}, false},
		{"empty state", func(e *env, _ model.RepoSnapshot) { e.read(ports.RepoState{}) }, false},
	}
	for _, ch := range changes {
		for _, ck := range checks {
			t.Run(ch.name+"/"+ck.name, func(t *testing.T) {
				inBubble(t, func(t *testing.T) {
					a, b, d := snap(1, "PRIVATE"), snap(2, "PRIVATE"), snap(3, "PRIVATE")
					e := newEnv(t, target, a, b, d)
					e.ok(a)
					e.read(e.before(b))
					ch.script(e, b)
					ck.script(e, b)
					e.ok(d)
					report := e.run(context.Background())
					check(t, report.Entries[0], succeeded)
					check(t, report.Entries[2], succeeded)
					if ck.applied {
						check(t, report.Entries[1], succeeded)
					} else {
						check(t, report.Entries[1], want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: ch.phrase})
					}
					wantLog := []string{"GET octo/repo-1", "PATCH octo/repo-1 public", "GET octo/repo-2", "PATCH octo/repo-2 public",
						"GET octo/repo-2", "GET octo/repo-3", "PATCH octo/repo-3 public"}
					if got := e.requests(); !slices.Equal(got, wantLog) {
						t.Fatalf("requests = %v, want %v", got, wantLog)
					}
					if len(e.gw.Calls) != 0 {
						t.Errorf("%d probes, want none", len(e.gw.Calls))
					}
				})
			})
		}
	}
}

// AC-16 and AC-20.5: a state check that is itself answered with a stop cause
// keeps the repository unknown and stops the batch; a 403 that is not an SSO
// restriction is followed by one read-only probe.
func TestStateCheckStopResponses(t *testing.T) {
	reset := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		err    error
		users  []testfakes.UserReply
		stop   exec.Reason
		probes int
	}{
		{"401", ports.ErrRejected, nil, exec.ReasonCredentialRejected, 0},
		{"rate limit", &ports.RateLimitError{ResetAt: reset}, nil, exec.ReasonRateLimit, 0},
		{"SSO 403", &ports.ForbiddenError{SSO: true}, nil, exec.ReasonAccessRestricted, 0},
		{"403, probe rejected", forbidden("no"), []testfakes.UserReply{{Err: ports.ErrRejected}}, exec.ReasonCredentialRejected, 1},
		{"403, a required scope removed", forbidden("no"), []testfakes.UserReply{userReply("public_repo")}, exec.ReasonInsufficientPermission, 1},
		{"403, the probe finds nothing wrong", forbidden("no"), []testfakes.UserReply{userReply("repo")}, "", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b, d := snap(1, "PRIVATE"), snap(2, "PRIVATE"), snap(3, "PRIVATE")
				e := newEnv(t, plan.Public, a, b, d)
				e.ok(a)
				e.read(e.before(b))
				e.changeErr(timeout())
				e.readErr(c.err)
				e.gw.Users = c.users
				if c.stop == "" {
					e.ok(d)
				}
				report := e.run(context.Background())
				check(t, report.Entries[0], succeeded)
				if len(e.gw.Calls) != c.probes {
					t.Errorf("%d probes, want %d", len(e.gw.Calls), c.probes)
				}
				if c.stop == "" {
					check(t, report.Entries[1], want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: exec.PhraseNetwork})
					check(t, report.Entries[2], succeeded)
					if report.Stop.Reason != "" {
						t.Errorf("the batch stopped: %q", report.Stop.Reason)
					}
					return
				}
				check(t, report.Entries[1], want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: exec.Phrase(c.stop)})
				if report.Stop.Reason != c.stop || report.Entries[2].Outcome != status.NotExecuted || report.Entries[2].Reason != c.stop {
					t.Errorf("stop %q, third repository %v %q; want the stop %q and not executed", report.Stop.Reason,
						report.Entries[2].Outcome, report.Entries[2].Reason, c.stop)
				}
				if e.count(testfakes.MethodSetVisibility) != 2 {
					t.Errorf("%d change requests, want 2", e.count(testfakes.MethodSetVisibility))
				}
			})
		})
	}
}

// AC-18 (classification), AC-19 (Change), AC-20.2: the responses to the change
// request that need no state check. A change that certainly never left the
// machine is failed "network error", never unknown, and gets no state check.
func TestRefusedChangeRequests(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		users  []testfakes.UserReply
		want   want
		probes int
	}{
		{"not sent", &ports.NetworkError{Step: ports.StepVisibilityChange, NotSent: true},
			nil, want{outcome: status.Failed, reason: exec.ReasonNetwork}, 0},
		{"not sent, timeout flag", &ports.NetworkError{Step: ports.StepVisibilityChange, NotSent: true, Timeout: true},
			nil, want{outcome: status.Failed, reason: exec.ReasonNetwork}, 0},
		{"403 archived", forbidden(archivedMessage), nil,
			want{outcome: status.Failed, reason: exec.ReasonRefused, text: archivedMessage}, 0},
		{"403 with a probe that finds nothing wrong", forbidden("Must have admin rights to Repository."),
			[]testfakes.UserReply{userReply("repo")},
			want{outcome: status.Failed, reason: exec.ReasonForbidden, text: "Must have admin rights to Repository."}, 1},
		{"404", httpError(404, "Not Found"), nil, want{outcome: status.Failed, reason: exec.ReasonNotFound}, 0},
		{"422 in progress", httpError(422, inProgressText), nil,
			want{outcome: status.Failed, reason: exec.ReasonRefused, phrase: exec.PhraseTryAgainLater, text: inProgressText}, 0},
		{"422 in progress in errors[]", httpError(422, "Validation Failed; A previous visibility change is still in progress."), nil,
			want{outcome: status.Failed, reason: exec.ReasonRefused, phrase: exec.PhraseTryAgainLater,
				text: "Validation Failed; A previous visibility change is still in progress."}, 0},
		{"422 other", httpError(422, "Validation Failed"), nil,
			want{outcome: status.Failed, reason: exec.ReasonRefused, text: "Validation Failed"}, 0},
		{"another 4xx", httpError(409, "Conflict"), nil,
			want{outcome: status.Failed, reason: exec.ReasonRefused, text: "Conflict"}, 0},
		{"a redirect", httpError(307, ""), nil, want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}, 0},
		{"a redirect, 301", httpError(301, ""), nil, want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b, d := snap(1, "PRIVATE"), snap(2, "PRIVATE"), snap(3, "PRIVATE")
				e := newEnv(t, plan.Public, a, b, d)
				e.ok(a)
				e.read(e.before(b))
				e.changeErr(c.err)
				e.ok(d)
				e.gw.Users = c.users
				report := e.run(context.Background())
				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], c.want)
				check(t, report.Entries[2], succeeded)
				wantLog := []string{"GET octo/repo-1", "PATCH octo/repo-1 public", "GET octo/repo-2", "PATCH octo/repo-2 public",
					"GET octo/repo-3", "PATCH octo/repo-3 public"}
				if got := e.requests(); !slices.Equal(got, wantLog) {
					t.Fatalf("requests = %v, want %v (one change request, no state check)", got, wantLog)
				}
				if len(e.gw.Calls) != c.probes {
					t.Errorf("%d probes, want %d", len(e.gw.Calls), c.probes)
				}
				if report.Class() != status.ClassPartial {
					t.Errorf("class %v, want partial failure", report.Class())
				}
			})
		})
	}
}

// AC-20.1: one refused change is that repository's failure only (exit class
// partial); all refused is a failure; the report has one entry per selected
// repository, five eligible plus one skipped at the preview.
func TestFivePlusOneSkipped(t *testing.T) {
	build := func(t *testing.T) (*env, []model.RepoSnapshot) {
		var repos []model.RepoSnapshot
		for id := int64(1); id <= 5; id++ {
			repos = append(repos, snap(id, "PRIVATE"))
		}
		repos = append(repos, snap(6, "PUBLIC")) // already in the target: skipped at the preview
		return newEnv(t, plan.Public, repos...), repos
	}
	t.Run("one refused", func(t *testing.T) {
		inBubble(t, func(t *testing.T) {
			e, repos := build(t)
			for i, r := range repos[:5] {
				if i == 2 {
					e.read(e.before(r))
					e.changeErr(httpError(422, "Validation Failed"))
					continue
				}
				e.ok(r)
			}
			report := e.run(context.Background())
			if len(report.Entries) != 6 {
				t.Fatalf("%d entries, want 6", len(report.Entries))
			}
			for i, entry := range report.Entries[:5] {
				if i == 2 {
					check(t, entry, want{outcome: status.Failed, reason: exec.ReasonRefused, text: "Validation Failed"})
				} else {
					check(t, entry, succeeded)
				}
			}
			check(t, report.Entries[5], want{outcome: status.Skipped, reason: "already public"})
			if report.Class() != status.ClassPartial {
				t.Errorf("class %v, want partial failure", report.Class())
			}
			if e.count(testfakes.MethodSetVisibility) != 5 || e.count(testfakes.MethodGetRepository) != 5 {
				t.Errorf("%d reads and %d change requests, want 5 and 5 (none for the skipped one)",
					e.count(testfakes.MethodGetRepository), e.count(testfakes.MethodSetVisibility))
			}
		})
	})
	t.Run("all refused", func(t *testing.T) {
		inBubble(t, func(t *testing.T) {
			e, repos := build(t)
			for _, r := range repos[:5] {
				e.read(e.before(r))
				e.changeErr(httpError(422, "Validation Failed"))
			}
			report := e.run(context.Background())
			for _, entry := range report.Entries[:5] {
				check(t, entry, want{outcome: status.Failed, reason: exec.ReasonRefused, text: "Validation Failed"})
			}
			if report.Class() != status.ClassFailure {
				t.Errorf("class %v, want failure", report.Class())
			}
			if e.count(testfakes.MethodSetVisibility) != 5 {
				t.Errorf("%d change requests, want 5 (one each, never re-sent)", e.count(testfakes.MethodSetVisibility))
			}
		})
	})
}

// AC-20.3: a repository that changed since the preview is failed or skipped at
// the revalidation, with no change request, and the others are processed.
func TestRevalidationFindsWhatChangedSincePreview(t *testing.T) {
	changed := want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}
	cases := []struct {
		name string
		read func(e *env, r model.RepoSnapshot)
		want want
	}{
		{"renamed (301)", func(e *env, _ model.RepoSnapshot) { e.readErr(httpError(301, "")) }, changed},
		{"redirected (307)", func(e *env, _ model.RepoSnapshot) { e.readErr(httpError(307, "")) }, changed},
		{"gone (404)", func(e *env, _ model.RepoSnapshot) { e.readErr(httpError(404, "Not Found")) }, changed},
		{"recreated (new id)", func(e *env, r model.RepoSnapshot) {
			s := e.before(r)
			s.ID = 99
			e.read(s)
		}, changed},
		{"transferred (another owner)", func(e *env, r model.RepoSnapshot) {
			s := e.before(r)
			s.Owner = "someone-else"
			e.read(s)
		}, changed},
		{"renamed (another name)", func(e *env, r model.RepoSnapshot) {
			s := e.before(r)
			s.Name = "renamed"
			e.read(s)
		}, changed},
		{"already in the target", func(e *env, r model.RepoSnapshot) { e.read(e.after(r)) },
			want{outcome: status.Skipped, reason: "already public"}},
		{"now a fork", func(e *env, r model.RepoSnapshot) {
			s := e.before(r)
			s.IsFork = ports.FlagTrue
			e.read(s)
		}, want{outcome: status.Skipped, reason: "fork: visibility cannot be changed"}},
		{"now archived", func(e *env, r model.RepoSnapshot) {
			s := e.before(r)
			s.IsArchived = ports.FlagTrue
			e.read(s)
		}, want{outcome: status.Skipped, reason: "archived"}},
		{"a failure that is not a response", func(e *env, _ model.RepoSnapshot) { e.readErr(&ports.NetworkError{Timeout: true}) },
			want{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: exec.PhraseNetwork}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b, d := snap(1, "PRIVATE"), snap(2, "PRIVATE"), snap(3, "PRIVATE")
				e := newEnv(t, plan.Public, a, b, d)
				e.ok(a)
				c.read(e, b)
				e.ok(d)
				report := e.run(context.Background())
				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], c.want)
				check(t, report.Entries[2], succeeded)
				if e.count(testfakes.MethodSetVisibility) != 2 {
					t.Errorf("%d change requests, want 2 (none for the changed repository)", e.count(testfakes.MethodSetVisibility))
				}
			})
		})
	}
}

// AC-20.5: a response that stops the batch on repository 3 of 5.
func TestBatchStopsOnRepositoryThree(t *testing.T) {
	reset := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		err   error
		users []testfakes.UserReply
		stop  exec.Reason
	}{
		{"401", ports.ErrRejected, nil, exec.ReasonCredentialRejected},
		{"rate limit with a reset time", &ports.RateLimitError{ResetAt: reset}, nil, exec.ReasonRateLimit},
		{"global 403", forbidden("no"), []testfakes.UserReply{{Err: ports.ErrRejected}}, exec.ReasonCredentialRejected},
		{"SSO 403", &ports.ForbiddenError{SSO: true}, nil, exec.ReasonAccessRestricted},
		{"permission removed", forbidden("no"), []testfakes.UserReply{userReply("public_repo")}, exec.ReasonInsufficientPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				var repos []model.RepoSnapshot
				for id := int64(1); id <= 5; id++ {
					repos = append(repos, snap(id, "PRIVATE"))
				}
				repos = append(repos, snap(6, "PUBLIC"))
				e := newEnv(t, plan.Public, repos...)
				e.ok(repos[0])
				e.ok(repos[1])
				e.read(e.before(repos[2]))
				e.changeErr(c.err)
				e.gw.Users = c.users
				report := e.run(context.Background())
				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], succeeded)
				if e3 := report.Entries[2]; e3.Outcome != status.Failed || e3.Reason != c.stop {
					t.Errorf("repository 3: %v %q, want failed %q", e3.Outcome, e3.Reason, c.stop)
				}
				for _, i := range []int{3, 4} {
					if en := report.Entries[i]; en.Outcome != status.NotExecuted || en.Reason != c.stop {
						t.Errorf("repository %d: %v %q, want not executed %q", i+1, en.Outcome, en.Reason, c.stop)
					}
				}
				check(t, report.Entries[5], want{outcome: status.Skipped, reason: "already public"})
				if report.Stop.Reason != c.stop {
					t.Errorf("stop %q, want %q", report.Stop.Reason, c.stop)
				}
				if c.stop == exec.ReasonRateLimit && !report.Entries[3].Retry.At.Equal(reset) {
					t.Errorf("retry-after %v, want %v", report.Entries[3].Retry.At, reset)
				}
				if report.Class() != status.ClassPartial {
					t.Errorf("class %v, want partial failure", report.Class())
				}
				if e.count(testfakes.MethodSetVisibility) != 3 || e.count(testfakes.MethodGetRepository) != 3 {
					t.Errorf("%d reads and %d change requests, want 3 and 3: nothing after the stop",
						e.count(testfakes.MethodGetRepository), e.count(testfakes.MethodSetVisibility))
				}
			})
		})
	}
}

// AC-20.7: a panic after the confirmation gives the partial report, and the
// repository in progress is unknown (its change request may have been sent).
func TestPanicGivesThePartialReport(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		a, b, d := snap(1, "PRIVATE"), snap(2, "PRIVATE"), snap(3, "PRIVATE")
		e := newEnv(t, plan.Public, a, b, d)
		e.ok(a)
		e.ok(b)
		e.ok(d)
		e.rg.OnCall = func(_ context.Context, method string) error {
			if method == testfakes.MethodSetVisibility && e.count(testfakes.MethodSetVisibility) == 2 {
				panic("injected")
			}
			return nil
		}
		report := e.run(context.Background())
		if !report.InternalError {
			t.Fatal("no internal error")
		}
		check(t, report.Entries[0], succeeded)
		check(t, report.Entries[1], want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: exec.PhraseInternalError})
		check(t, report.Entries[2], want{outcome: status.NotExecuted, reason: exec.ReasonInternalError})
		if report.Class() == status.ClassSuccess {
			t.Error("a crash is never a success")
		}
	})
}

// AC-28, first half: an interrupt during the revalidation read ends it with the
// context's own error; the repository is failed "interrupted", no change request
// is sent for it, and the rest of the batch does not start.
func TestInterruptDuringTheRevalidationRead(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		a, b := snap(1, "PRIVATE"), snap(2, "PRIVATE")
		e := newEnv(t, plan.Public, a, b)
		e.read(e.before(a))
		var failure error
		ctx, cancel := context.WithCancel(context.Background())
		e.rg.OnCall = func(reqCtx context.Context, _ string) error {
			cancel()
			failure = reqCtx.Err()
			return failure
		}
		report := e.run(ctx)
		if failure != context.Canceled { //nolint:errorlint // never wrapped
			t.Fatalf("the read failed with %#v, want context.Canceled itself", failure)
		}
		check(t, report.Entries[0], want{outcome: status.Failed, reason: exec.ReasonInterrupted})
		if en := report.Entries[1]; en.Outcome != status.NotExecuted || en.Reason != exec.ReasonInterrupted {
			t.Errorf("second repository %v %q, want not executed, interrupted", en.Outcome, en.Reason)
		}
		if e.count(testfakes.MethodSetVisibility) != 0 || report.Stop.Reason != exec.ReasonInterrupted {
			t.Errorf("%d change requests, stop %q", e.count(testfakes.MethodSetVisibility), report.Stop.Reason)
		}
	})
}

// AC-28, second half: the change request, the state check and the probe run on
// a detached context with its own deadline of about 30 s: not done after the
// interrupt, finished, never re-sent, and the repository gets its real outcome;
// the batch then ends as an interrupted one.
func TestInterruptDuringCompletionRequests(t *testing.T) {
	cases := []struct {
		name   string
		script func(e *env, r model.RepoSnapshot)
		cancel string // "PATCH", "state check" or "probe"
		want   want
		probes int
	}{
		{"change request", func(e *env, r model.RepoSnapshot) { e.read(e.before(r)); e.change(e.accepted(r)) }, "PATCH", succeeded, 0},
		{"state check", func(e *env, r model.RepoSnapshot) {
			e.read(e.before(r))
			e.changeErr(timeout())
			e.read(e.after(r))
		}, "state check", succeeded, 0},
		{"probe after a refused change", func(e *env, r model.RepoSnapshot) {
			e.read(e.before(r))
			e.changeErr(forbidden("no"))
			e.gw.Users = []testfakes.UserReply{userReply("repo")}
		}, "probe", want{outcome: status.Failed, reason: exec.ReasonForbidden, text: "no"}, 1},
		{"probe after the state check", func(e *env, r model.RepoSnapshot) {
			e.read(e.before(r))
			e.changeErr(timeout())
			e.readErr(forbidden("no"))
			e.gw.Users = []testfakes.UserReply{userReply("repo")}
		}, "probe", want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: exec.PhraseNetwork}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b := snap(1, "PRIVATE"), snap(2, "PRIVATE")
				e := newEnv(t, plan.Public, a, b)
				c.script(e, a)
				ctx, cancel := context.WithCancel(context.Background())
				var seen []string
				detached := func(reqCtx context.Context, what string) {
					seen = append(seen, what)
					if what == c.cancel {
						cancel()
					}
					if err := reqCtx.Err(); err != nil {
						t.Errorf("%s: context is done: %v", what, err)
					}
					if d, ok := reqCtx.Deadline(); !ok || time.Until(d) != 30*time.Second {
						t.Errorf("%s: deadline %v away (set: %v), want its own 30s", what, time.Until(d), ok)
					}
					time.Sleep(time.Second) // so a deadline shared with the interrupt would show
					if err := reqCtx.Err(); err != nil {
						t.Errorf("%s: context ended while the request was in flight: %v", what, err)
					}
				}
				e.rg.OnCall = func(reqCtx context.Context, method string) error {
					switch {
					case method == testfakes.MethodSetVisibility:
						detached(reqCtx, "PATCH")
					case e.count(testfakes.MethodGetRepository) >= 2:
						detached(reqCtx, "state check")
					}
					return nil
				}
				e.gw.OnCall = func(reqCtx context.Context, _ string) error {
					detached(reqCtx, "probe")
					return nil
				}
				report := e.run(ctx)
				check(t, report.Entries[0], c.want)
				if en := report.Entries[1]; en.Outcome != status.NotExecuted || en.Reason != exec.ReasonInterrupted {
					t.Errorf("second repository %v %q, want not executed, interrupted", en.Outcome, en.Reason)
				}
				if !slices.Contains(seen, c.cancel) {
					t.Fatalf("the %s was never reached: %v", c.cancel, seen)
				}
				if e.count(testfakes.MethodSetVisibility) != 1 || len(e.gw.Calls) != c.probes {
					t.Errorf("%d change requests and %d probes, want 1 and %d (never re-sent)",
						e.count(testfakes.MethodSetVisibility), len(e.gw.Calls), c.probes)
				}
				if report.Stop.Reason != exec.ReasonInterrupted {
					t.Errorf("stop %q, want interrupted", report.Stop.Reason)
				}
			})
		})
	}
}

// The deadline of the detached context is a failure of that request, which is
// ambiguous: checked once, never re-sent.
func TestChangeDeadlineGivesOneStateCheck(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		a := snap(1, "PRIVATE")
		e := newEnv(t, plan.Public, a)
		e.read(e.before(a))
		e.read(e.before(a))
		e.rg.OnCall = func(ctx context.Context, method string) error {
			if method != testfakes.MethodSetVisibility {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}
		report := e.run(context.Background())
		check(t, report.Entries[0], want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: exec.PhraseNetwork})
		if e.count(testfakes.MethodSetVisibility) != 1 || e.count(testfakes.MethodGetRepository) != 2 {
			t.Errorf("%d change requests and %d reads, want 1 and 2", e.count(testfakes.MethodSetVisibility),
				e.count(testfakes.MethodGetRepository))
		}
	})
}
