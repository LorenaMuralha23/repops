package deletion_test

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// inBubble runs f in a synctest bubble, so the 1 s spacing costs no real time.
func inBubble(t *testing.T, f func(t *testing.T)) {
	t.Helper()
	synctest.Test(t, f)
}

var (
	unexpected  = want{status.Unknown, exec.ReasonVerify, exec.PhraseUnexpected, ""}
	networkWait = want{status.Unknown, exec.ReasonVerify, exec.PhraseNetwork, ""}
)

// The successful path (AC-14, core part): per repository a revalidation read and
// exactly one delete request, no state check, and at least 1 s between the
// return of a delete request and the next revalidation.
func TestSuccessIsOneReadAndOneDeleteWithTheSpacing(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		a, b, c := snap(1), snap(2), snap(3)
		e := newEnv(t, a, b, c)
		e.ok(a)
		e.ok(b)
		e.ok(c)
		report := e.run(context.Background())
		for _, entry := range report.Entries {
			check(t, entry, succeeded)
		}
		wantLog := []string{"GET octo/repo-1", "DELETE octo/repo-1", "GET octo/repo-2", "DELETE octo/repo-2",
			"GET octo/repo-3", "DELETE octo/repo-3"}
		if got := e.requests(); !slices.Equal(got, wantLog) {
			t.Fatalf("requests = %v, want %v", got, wantLog)
		}
		for i := 2; i < len(e.rg.Calls); i += 2 {
			if gap := e.rg.Calls[i].At.Sub(e.rg.Calls[i-1].At); gap < time.Second {
				t.Errorf("revalidation %d came %v after the previous delete request, want at least 1s", i/2+1, gap)
			}
		}
		if len(e.gw.Calls) != 0 || report.Stop.Reason != "" {
			t.Errorf("%d probes, stop %q on the success path", len(e.gw.Calls), report.Stop.Reason)
		}
		if report.Class() != status.ClassSuccess {
			t.Errorf("class %v, want success", report.Class())
		}
	})
}

// S-13: only "public" and "private" in any ASCII casing, consistent with the
// "private" field, pass the revalidation; the rest fails closed with no delete
// request, and the others go on.
func TestRevalidationEnforcesPublicOrPrivate(t *testing.T) {
	type tc struct {
		name    string
		read    string
		private ports.Flag
		pass    bool
	}
	pub, priv, none := ports.FlagFalse, ports.FlagTrue, ports.FlagAbsent
	cases := []tc{
		{"internal", "internal", priv, false},
		{"internal, private absent", "internal", none, false},
		{"empty visibility, private true", "", priv, false},
		{"empty visibility, private false", "", pub, false},
		{"empty visibility, private absent", "", none, false},
		{"PUBLIC with a dotted capital I", "PUBL" + dotI + "C", pub, false},
		{"PRIVATE with a dotted capital I", "PR" + dotI + "VATE", priv, false},
		{"private, private says public", "private", pub, false},
		{"PRIVATE, private says public", "PRIVATE", pub, false},
		{"public, private says private", "public", priv, false},
		{"private", "private", priv, true},
		{"PRIVATE", "PRIVATE", priv, true},
		{"Private, private absent", "Private", none, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b, d := snap(1), snap(2), snap(3)
				e := newEnv(t, a, b, d)
				e.ok(a)
				st := stateOf(b)
				st.Visibility, st.Private = c.read, c.private
				e.read(st)
				if c.pass {
					e.del(204)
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
					if r == "DELETE octo/repo-2" {
						t.Fatal("a delete request was sent for the repository that failed revalidation")
					}
				}
				if e.count(testfakes.MethodDeleteRepository) != 2 {
					t.Errorf("%d delete requests, want 2 (the other repositories)", e.count(testfakes.MethodDeleteRepository))
				}
			})
		})
	}
}

// AC-21: what the revalidation read can show, and what the deletion does with it.
func TestRevalidationFindsWhatChangedSincePreview(t *testing.T) {
	changed := want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}
	incomplete := want{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: exec.PhraseUnexpected}
	cases := []struct {
		name   string
		listed func(r *model.RepoSnapshot)
		mutate func(s *ports.RepoState)
		want   want
		sent   bool // a delete request follows
	}{
		{"another identifier", nil, func(s *ports.RepoState) { s.ID = 999 }, changed, false},
		{"another name", nil, func(s *ports.RepoState) { s.Name = "renamed" }, changed, false},
		{"another owner", nil, func(s *ports.RepoState) { s.Owner = "someone-else" }, changed, false},
		{"fork flag changed to true", nil, func(s *ports.RepoState) { s.IsFork = ports.FlagTrue }, changed, false},
		{"fork flag changed to false", func(r *model.RepoSnapshot) { r.IsFork = true }, nil, changed, false},
		{"visibility changed", nil, func(s *ports.RepoState) { s.Visibility, s.Private = "public", ports.FlagFalse }, changed, false},
		{"missing fork", nil, func(s *ports.RepoState) { s.IsFork = ports.FlagAbsent }, incomplete, false},
		{"missing archived", nil, func(s *ports.RepoState) { s.IsArchived = ports.FlagAbsent }, incomplete, false},
		{"visibility internal", nil, func(s *ports.RepoState) { s.Visibility = "internal" }, incomplete, false},
		{"visibility and private disagree", nil, func(s *ports.RepoState) { s.Private = ports.FlagFalse }, incomplete, false},
		{"no identifier", nil, func(s *ports.RepoState) { s.ID = 0 }, incomplete, false},
		{"no owner", nil, func(s *ports.RepoState) { s.Owner = "" }, incomplete, false},
		{"no name", nil, func(s *ports.RepoState) { s.Name = "" }, incomplete, false},
		// Archived is not compared for a deletion (PoC-4: a DELETE on an archived
		// repository is a 204): the change proceeds either way.
		{"archived changed from false to true", nil, func(s *ports.RepoState) { s.IsArchived = ports.FlagTrue }, succeeded, true},
		{"archived changed from true to false", func(r *model.RepoSnapshot) { r.IsArchived = true }, nil, succeeded, true},
		{"archived and a fork, unchanged", func(r *model.RepoSnapshot) { r.IsArchived, r.IsFork = true, true },
			func(s *ports.RepoState) { s.IsArchived, s.IsFork = ports.FlagTrue, ports.FlagTrue }, succeeded, true},
		{"visibility in another casing", nil, func(s *ports.RepoState) { s.Visibility = "Private" }, succeeded, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b, d := snap(1), snap(2), snap(3)
				if c.listed != nil {
					c.listed(&b)
				}
				e := newEnv(t, a, b, d)
				e.ok(a)
				st := stateOf(snap(2)) // as GitHub shows it, not as it was listed
				if c.mutate != nil {
					c.mutate(&st)
				}
				e.read(st)
				if c.sent {
					e.del(204)
				}
				e.ok(d)
				report := e.run(context.Background())
				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], c.want)
				check(t, report.Entries[2], succeeded)
				wantDeletes := 2
				if c.sent {
					wantDeletes = 3
				}
				if got := e.count(testfakes.MethodDeleteRepository); got != wantDeletes {
					t.Errorf("%d delete requests, want %d", got, wantDeletes)
				}
				if e.count(testfakes.MethodGetRepositoryByID) != 0 || len(e.gw.Calls) != 0 {
					t.Error("a revalidation result caused a state check or a probe")
				}
			})
		})
	}
}

// Every way the revalidation read can fail closes the gate: no delete request.
func TestNoDeleteWhenTheReadFails(t *testing.T) {
	reset := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		err   error
		users []testfakes.UserReply
	}{
		{"401", ports.ErrRejected, nil},
		{"rate limit", &ports.RateLimitError{ResetAt: reset}, nil},
		{"SSO", &ports.ForbiddenError{SSO: true}, nil},
		{"403 probed as global", forbidden("no"), []testfakes.UserReply{{Err: ports.ErrRejected}}},
		{"403 probed as repository-specific", forbidden("no"), []testfakes.UserReply{userReply("repo", "delete_repo")}},
		{"404", httpError(404, "Not Found"), nil},
		{"301", httpError(301, "Moved"), nil},
		{"500", httpError(500, ""), nil},
		{"a timeout", &ports.NetworkError{Step: ports.StepRepositoryRead, Timeout: true}, nil},
		{"a deadline", context.DeadlineExceeded, nil},
		{"an unknown error", context.Canceled, nil}, // not interrupted: the run context is live
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a := snap(1)
				e := newEnv(t, a)
				e.readErr(c.err)
				e.gw.Users = c.users
				report := e.run(context.Background())
				if report.Entries[0].Outcome == status.Succeeded {
					t.Fatalf("a failed read gave a success: %+v", report.Entries[0])
				}
				if n := e.count(testfakes.MethodDeleteRepository); n != 0 {
					t.Fatalf("%d delete requests after a failed read", n)
				}
				if n := e.count(testfakes.MethodGetRepositoryByID); n != 0 {
					t.Fatalf("%d state-check reads after a failed read", n)
				}
			})
		})
	}
}

// AC-18 (classification, fakes): the answers to the delete request and what the
// executor makes of each. Repository 2 of 3; repositories 1 and 3 succeed unless
// the batch stops.
func TestDeleteRequestAnswers(t *testing.T) { testDeleteRequestAnswers(t, false) }

// TestDeleteRequestAnswersWithACopy runs the same rows with the delete-with-copy kind (UC-05 slice 2
// carry-forward): a verified copy and a matching reference check come first,
// and the revalidation is read twice.
func TestDeleteRequestAnswersWithACopy(t *testing.T) { testDeleteRequestAnswers(t, true) }

func testDeleteRequestAnswers(t *testing.T, withCopy bool) {
	notSent := &ports.NetworkError{Step: ports.StepRepositoryDelete, NotSent: true}
	dropped := &ports.NetworkError{Step: ports.StepRepositoryDelete}
	timedOut := &ports.NetworkError{Step: ports.StepRepositoryDelete, Timeout: true}
	cases := []struct {
		name   string
		del    testfakes.DeletionReply
		check  *testfakes.RepoReply // the identifier read when a state check follows
		want   want
		probes []testfakes.UserReply
		stop   exec.Reason
	}{
		{"204", testfakes.DeletionReply{Deletion: ports.RepositoryDeletion{Status: 204}}, nil, succeeded, nil, ""},
		{"200 and still there", testfakes.DeletionReply{Deletion: ports.RepositoryDeletion{Status: 200}},
			&testfakes.RepoReply{State: stateOf(snap(2))}, want{status.Failed, exec.ReasonNotApplied, exec.PhraseUnexpected, ""}, nil, ""},
		{"202 and still there", testfakes.DeletionReply{Deletion: ports.RepositoryDeletion{Status: 202}},
			&testfakes.RepoReply{State: stateOf(snap(2))}, want{status.Failed, exec.ReasonNotApplied, exec.PhraseUnexpected, ""}, nil, ""},
		{"500", testfakes.DeletionReply{Err: httpError(500, "boom")}, &testfakes.RepoReply{Err: httpError(500, "")}, unexpected, nil, ""},
		{"an unreadable response", testfakes.DeletionReply{Err: httpError(200, "response body too large")},
			&testfakes.RepoReply{Err: httpError(500, "")}, unexpected, nil, ""},
		{"a timeout after a connection", testfakes.DeletionReply{Err: timedOut}, &testfakes.RepoReply{Err: httpError(500, "")}, networkWait, nil, ""},
		{"a dropped connection", testfakes.DeletionReply{Err: dropped}, &testfakes.RepoReply{Err: httpError(500, "")}, networkWait, nil, ""},
		{"the request deadline", testfakes.DeletionReply{Err: context.DeadlineExceeded}, &testfakes.RepoReply{Err: httpError(500, "")}, networkWait, nil, ""},
		{"never sent", testfakes.DeletionReply{Err: notSent}, nil, want{outcome: status.Failed, reason: exec.ReasonNetwork}, nil, ""},
		{"307", testfakes.DeletionReply{Err: httpError(307, "Temporary Redirect")}, nil, want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}, nil, ""},
		{"404", testfakes.DeletionReply{Err: httpError(404, "Not Found")}, nil, want{outcome: status.Failed, reason: exec.ReasonNotFound}, nil, ""},
		{"409", testfakes.DeletionReply{Err: httpError(409, "Conflict")}, nil, want{status.Failed, exec.ReasonRefused, "", "Conflict"}, nil, ""},
		{"422", testfakes.DeletionReply{Err: httpError(422, "Validation Failed")}, nil, want{status.Failed, exec.ReasonRefused, "", "Validation Failed"}, nil, ""},
		{"an untyped 401 is a rejection", testfakes.DeletionReply{Err: httpError(401, "Bad credentials")}, nil, want{}, nil, exec.ReasonCredentialRejected},
		{"401", testfakes.DeletionReply{Err: ports.ErrRejected}, nil, want{}, nil, exec.ReasonCredentialRejected},
		{"rate limit", testfakes.DeletionReply{Err: &ports.RateLimitError{}}, nil, want{}, nil, exec.ReasonRateLimit},
		{"SSO", testfakes.DeletionReply{Err: &ports.ForbiddenError{SSO: true}}, nil, want{}, nil, exec.ReasonAccessRestricted},
		{"403, probe finds both scopes", testfakes.DeletionReply{Err: forbidden("Must have admin rights")}, nil,
			want{status.Failed, exec.ReasonForbidden, "", "Must have admin rights"},
			[]testfakes.UserReply{userReply("repo", "delete_repo")}, ""},
		{"403, probe finds no delete_repo", testfakes.DeletionReply{Err: forbidden("Must have admin rights")}, nil, want{},
			[]testfakes.UserReply{userReply("repo")}, exec.ReasonInsufficientPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b, d := snap(1), snap(2), snap(3)
				e := newEnv(t, a, b, d)
				e.ok(a)
				e.read(stateOf(b))
				e.rg.Deletions = append(e.rg.Deletions, c.del)
				if c.check != nil {
					e.rg.ReadsByID = append(e.rg.ReadsByID, *c.check)
				}
				e.gw.Users = c.probes
				if c.stop == "" {
					e.ok(d)
				}
				report := e.run(context.Background())
				e.copiedOnce(1)
				check(t, report.Entries[0], succeeded)
				if c.stop == "" {
					check(t, report.Entries[1], c.want)
					check(t, report.Entries[2], succeeded)
				} else {
					if en := report.Entries[1]; en.Outcome != status.Failed || en.Reason != c.stop {
						t.Errorf("repository 2: %v %q, want failed %q", en.Outcome, en.Reason, c.stop)
					}
					if en := report.Entries[2]; en.Outcome != status.NotExecuted || en.Reason != c.stop {
						t.Errorf("repository 3: %v %q, want not executed %q", en.Outcome, en.Reason, c.stop)
					}
					if report.Stop.Reason != c.stop {
						t.Errorf("stop %q, want %q", report.Stop.Reason, c.stop)
					}
				}
				// Exactly one delete request for repository 2, whatever the answer, and a
				// state check only when the answer was ambiguous.
				var deletes2 int
				for _, call := range e.rg.Calls {
					if call.Method == testfakes.MethodDeleteRepository && call.Name == "repo-2" {
						deletes2++
					}
				}
				if deletes2 != 1 {
					t.Errorf("%d delete requests for repository 2, want exactly 1", deletes2)
				}
				wantChecks := 0
				if c.check != nil {
					wantChecks = 1
				}
				if got := e.count(testfakes.MethodGetRepositoryByID); got != wantChecks {
					t.Errorf("%d state-check reads, want %d", got, wantChecks)
				}
				if got := e.count(testfakes.MethodGetRepository); got != e.perRepo()*(3-btoi(c.stop != "")) {
					t.Errorf("%d name reads, want only the revalidations", got)
				}
				if len(e.gw.Calls) != len(c.probes) {
					t.Errorf("%d probes, want %d", len(e.gw.Calls), len(c.probes))
				}
			})
		})
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// AC-19 (fakes): the fourteen reads of option (d) after an ambiguous delete
// request, on repository 2 of 3.
func TestAmbiguousDeletesAreDecidedByTheStateCheck(t *testing.T) {
	testAmbiguousDeletesAreDecidedByTheStateCheck(t, false)
}

// TestAmbiguousDeletesAreDecidedByTheStateCheckWithACopy runs the same rows with the delete-with-copy kind (UC-05 slice 2
// carry-forward): a verified copy and a matching reference check come first,
// and the revalidation is read twice.
func TestAmbiguousDeletesAreDecidedByTheStateCheckWithACopy(t *testing.T) {
	testAmbiguousDeletesAreDecidedByTheStateCheck(t, true)
}

func testAmbiguousDeletesAreDecidedByTheStateCheck(t *testing.T, withCopy bool) {
	r := snap(2)
	reset := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	notFound := httpError(404, "Not Found")
	named := func(id int64, name string) *testfakes.RepoReply {
		s := stateOf(r)
		s.ID, s.Name = id, name
		return &testfakes.RepoReply{State: s}
	}
	failedNotApplied := want{status.Failed, exec.ReasonNotApplied, exec.PhraseUnexpected, ""}
	cases := []struct {
		name   string
		first  testfakes.RepoReply
		second *testfakes.RepoReply // nil: no name read
		want   want
		stop   exec.Reason
	}{
		{"(i) 404, 404", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{Err: notFound}, succeeded, ""},
		{"(ii) 404, 200", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{State: stateOf(r)}, unexpected, ""},
		{"(iii) 404, 301", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{Err: httpError(301, "Moved")}, unexpected, ""},
		{"(iv) 404, 500", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{Err: httpError(500, "")}, unexpected, ""},
		{"(v) 404, 401", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{Err: ports.ErrRejected}, unexpected, exec.ReasonCredentialRejected},
		{"404, rate limit", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{Err: &ports.RateLimitError{ResetAt: reset}}, unexpected, exec.ReasonRateLimit},
		{"404, SSO", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{Err: &ports.ForbiddenError{SSO: true}}, unexpected, exec.ReasonAccessRestricted},
		{"(vi) 200, same id and name", *named(2, "repo-2"), nil, failedNotApplied, ""},
		{"(vii) 200, same id, another name", *named(2, "renamed"), nil, failedNotApplied, ""},
		{"(viii) 200, another id", *named(99, "repo-2"), nil, unexpected, ""},
		{"(viii) 200, no id", *named(0, "repo-2"), nil, unexpected, ""},
		{"(ix) an unreadable body", testfakes.RepoReply{Err: httpError(200, "malformed response body")}, nil, unexpected, ""},
		{"a 204 by identifier", testfakes.RepoReply{Err: httpError(204, "")}, nil, unexpected, ""},
		{"(x) 301", testfakes.RepoReply{Err: httpError(301, "Moved")}, nil, unexpected, ""},
		{"(xi) 500", testfakes.RepoReply{Err: httpError(500, "")}, nil, unexpected, ""},
		{"(xii) a timeout", testfakes.RepoReply{Err: &ports.NetworkError{Step: ports.StepRepositoryRead, Timeout: true}}, nil, unexpected, ""},
		{"(xii) a deadline", testfakes.RepoReply{Err: context.DeadlineExceeded}, nil, unexpected, ""},
		{"a read that was not sent", testfakes.RepoReply{Err: &ports.NetworkError{NotSent: true}}, nil, unexpected, ""},
		{"(xiii) 401", testfakes.RepoReply{Err: ports.ErrRejected}, nil, unexpected, exec.ReasonCredentialRejected},
		{"an untyped 401", testfakes.RepoReply{Err: httpError(401, "Bad credentials")}, nil, unexpected, exec.ReasonCredentialRejected},
		{"(xiv) a rate limit", testfakes.RepoReply{Err: &ports.RateLimitError{ResetAt: reset}}, nil, unexpected, exec.ReasonRateLimit},
		{"SSO", testfakes.RepoReply{Err: &ports.ForbiddenError{SSO: true}}, nil, unexpected, exec.ReasonAccessRestricted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, d := snap(1), snap(3)
				e := newEnvKind(t, withCopy, a, r, d)
				e.ok(a)
				e.read(stateOf(r))
				e.del(200) // the ambiguous answer
				e.rg.ReadsByID = append(e.rg.ReadsByID, c.first)
				if c.second != nil {
					e.rg.Reads = append(e.rg.Reads, *c.second)
				}
				if c.stop == "" {
					e.ok(d)
				}
				report := e.run(context.Background())
				e.copiedOnce(1)
				check(t, report.Entries[0], succeeded)
				second := report.Entries[1]
				if c.stop == "" {
					check(t, second, c.want)
					check(t, report.Entries[2], succeeded)
				} else {
					// The state check's stop cause is the detail; the repository stays unknown.
					check(t, second, want{status.Unknown, exec.ReasonVerify, exec.Phrase(c.stop), ""})
					if en := report.Entries[2]; en.Outcome != status.NotExecuted || en.Reason != c.stop {
						t.Errorf("repository 3: %v %q, want not executed %q", en.Outcome, en.Reason, c.stop)
					}
					if report.Stop.Reason != c.stop {
						t.Errorf("stop %q, want %q", report.Stop.Reason, c.stop)
					}
					if c.stop == exec.ReasonRateLimit && !second.Retry.At.Equal(reset) {
						t.Errorf("retry-after %v, want %v", second.Retry.At, reset)
					}
				}
				var deletes, byID, byName int
				for _, call := range e.rg.Calls {
					switch {
					case call.Method == testfakes.MethodDeleteRepository && call.Name == "repo-2":
						deletes++
					case call.Method == testfakes.MethodGetRepositoryByID:
						byID++
						if call.ID != 2 {
							t.Errorf("the identifier read asked for %d, want the confirmed 2", call.ID)
						}
					case call.Method == testfakes.MethodGetRepository && call.Name == "repo-2":
						byName++
					}
				}
				wantByName := e.perRepo() // the revalidations
				if c.second != nil {
					wantByName++
				}
				if deletes != 1 || byID != 1 || byName != wantByName {
					t.Errorf("%d deletes, %d reads by identifier, %d reads by name; want 1, 1, %d (the name read only after a 404 by identifier)",
						deletes, byID, byName, wantByName)
				}
				if len(e.gw.Calls) != 0 {
					t.Errorf("%d probes", len(e.gw.Calls))
				}
			})
		})
	}
}

// AC-19: a 403 to either state-check read is probed once; a global result stops
// the batch, anything else leaves the repository unknown.
func TestStateCheckForbiddenIsProbed(t *testing.T) { testStateCheckForbiddenIsProbed(t, false) }

// TestStateCheckForbiddenIsProbedWithACopy runs the same rows with the delete-with-copy kind (UC-05 slice 2
// carry-forward): a verified copy and a matching reference check come first,
// and the revalidation is read twice.
func TestStateCheckForbiddenIsProbedWithACopy(t *testing.T) { testStateCheckForbiddenIsProbed(t, true) }

func testStateCheckForbiddenIsProbed(t *testing.T, withCopy bool) {
	notFound := httpError(404, "Not Found")
	cases := []struct {
		name   string
		first  testfakes.RepoReply
		second *testfakes.RepoReply
		users  []testfakes.UserReply
		stop   exec.Reason
	}{
		{"identifier read, global", testfakes.RepoReply{Err: forbidden("no")}, nil, []testfakes.UserReply{{Err: ports.ErrRejected}}, exec.ReasonCredentialRejected},
		{"identifier read, permission removed", testfakes.RepoReply{Err: forbidden("no")}, nil, []testfakes.UserReply{userReply("repo")}, exec.ReasonInsufficientPermission},
		{"identifier read, repository-specific", testfakes.RepoReply{Err: forbidden("no")}, nil, []testfakes.UserReply{userReply("repo", "delete_repo")}, ""},
		{"name read, global", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{Err: forbidden("no")}, []testfakes.UserReply{{Err: ports.ErrRejected}}, exec.ReasonCredentialRejected},
		{"name read, repository-specific", testfakes.RepoReply{Err: notFound}, &testfakes.RepoReply{Err: forbidden("no")}, []testfakes.UserReply{userReply("repo", "delete_repo")}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b := snap(1), snap(2)
				e := newEnvKind(t, withCopy, a, b)
				e.read(stateOf(a))
				e.del(202)
				e.rg.ReadsByID = append(e.rg.ReadsByID, c.first)
				if c.second != nil {
					e.rg.Reads = append(e.rg.Reads, *c.second)
				}
				e.gw.Users = c.users
				if c.stop == "" {
					e.ok(b)
				}
				report := e.run(context.Background())
				e.copiedOnce(1)
				if c.stop == "" {
					check(t, report.Entries[0], unexpected)
					check(t, report.Entries[1], succeeded)
				} else {
					check(t, report.Entries[0], want{status.Unknown, exec.ReasonVerify, exec.Phrase(c.stop), ""})
					if report.Stop.Reason != c.stop || report.Entries[1].Outcome != status.NotExecuted {
						t.Errorf("stop %q, second repository %v", report.Stop.Reason, report.Entries[1].Outcome)
					}
				}
				if len(e.gw.Calls) != 1 {
					t.Errorf("%d probes, want exactly one", len(e.gw.Calls))
				}
				if e.count(testfakes.MethodDeleteRepository) != btoi(c.stop == "")+1 {
					t.Errorf("%d delete requests, never re-sent", e.count(testfakes.MethodDeleteRepository))
				}
			})
		})
	}
}

// A stop response to the delete request on repository 3 of 5: nothing after it.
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
		{"permission removed", forbidden("no"), []testfakes.UserReply{userReply("repo")}, exec.ReasonInsufficientPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				var repos []model.RepoSnapshot
				for id := int64(1); id <= 5; id++ {
					repos = append(repos, snap(id))
				}
				e := newEnv(t, repos...)
				e.ok(repos[0])
				e.ok(repos[1])
				e.read(stateOf(repos[2]))
				e.delErr(c.err)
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
				if report.Stop.Reason != c.stop {
					t.Errorf("stop %q, want %q", report.Stop.Reason, c.stop)
				}
				if c.stop == exec.ReasonRateLimit && !report.Entries[3].Retry.At.Equal(reset) {
					t.Errorf("retry-after %v, want %v", report.Entries[3].Retry.At, reset)
				}
				if report.Class() != status.ClassPartial {
					t.Errorf("class %v, want partial failure", report.Class())
				}
				if e.count(testfakes.MethodDeleteRepository) != 3 || e.count(testfakes.MethodGetRepository) != 3 ||
					e.count(testfakes.MethodGetRepositoryByID) != 0 {
					t.Errorf("requests %v, want 3 reads and 3 deletes: nothing after the stop", e.requests())
				}
			})
		})
	}
}

// A panic after the confirmation gives the partial report, and the repository in
// progress is unknown (its delete request may have been sent).
func TestPanicGivesThePartialReport(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		a, b, d := snap(1), snap(2), snap(3)
		e := newEnv(t, a, b, d)
		e.ok(a)
		e.ok(b)
		e.ok(d)
		e.rg.OnCall = func(_ context.Context, method string) error {
			if method == testfakes.MethodDeleteRepository && e.count(testfakes.MethodDeleteRepository) == 2 {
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

// QA-V93, AC-21: an interrupt during the revalidation read ends it with the
// context's own error; the repository is failed "interrupted", no delete request
// is sent for it, and the rest of the batch does not start.
func TestInterruptDuringTheRevalidationRead(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		a, b := snap(1), snap(2)
		e := newEnv(t, a, b)
		e.read(stateOf(a))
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
		if e.count(testfakes.MethodDeleteRepository) != 0 || report.Stop.Reason != exec.ReasonInterrupted {
			t.Errorf("%d delete requests, stop %q", e.count(testfakes.MethodDeleteRepository), report.Stop.Reason)
		}
	})
}

// AC-21, second half: the delete request, both state-check reads and the probe
// run on a detached context with its own deadline of 30 s: not done after the
// interrupt, finished, never re-sent, and the repository gets its real outcome;
// the batch then ends as an interrupted one.
func TestInterruptDuringCompletionRequests(t *testing.T) {
	notFound := httpError(404, "Not Found")
	cases := []struct {
		name   string
		script func(e *env, r model.RepoSnapshot)
		cancel string // "DELETE", "state check 1", "state check 2" or "probe"
		want   want
		probes int
		checks int // reads by identifier
	}{
		{"delete request", func(e *env, r model.RepoSnapshot) { e.ok(r) }, "DELETE", succeeded, 0, 0},
		{"state check, read by identifier", func(e *env, r model.RepoSnapshot) {
			e.read(stateOf(r))
			e.delErr(&ports.NetworkError{Step: ports.StepRepositoryDelete})
			e.byIDErr(notFound)
			e.readErr(notFound)
		}, "state check 1", succeeded, 0, 1},
		{"state check, read by name", func(e *env, r model.RepoSnapshot) {
			e.read(stateOf(r))
			e.delErr(&ports.NetworkError{Step: ports.StepRepositoryDelete})
			e.byIDErr(notFound)
			e.readErr(notFound)
		}, "state check 2", succeeded, 0, 1},
		{"probe after a refused delete", func(e *env, r model.RepoSnapshot) {
			e.read(stateOf(r))
			e.delErr(forbidden("no"))
			e.gw.Users = []testfakes.UserReply{userReply("repo", "delete_repo")}
		}, "probe", want{outcome: status.Failed, reason: exec.ReasonForbidden, text: "no"}, 1, 0},
		{"probe after the state check", func(e *env, r model.RepoSnapshot) {
			e.read(stateOf(r))
			e.delErr(&ports.NetworkError{Step: ports.StepRepositoryDelete})
			e.byIDErr(forbidden("no"))
			e.gw.Users = []testfakes.UserReply{userReply("repo", "delete_repo")}
		}, "probe", networkWait, 1, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				a, b := snap(1), snap(2)
				e := newEnv(t, a, b)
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
					// One deadline of 30 s for both state-check reads (plan A-3): the
					// second read sees what the first one left of it (it slept 1 s).
					wantLeft := 30 * time.Second
					if what == "state check 2" {
						wantLeft -= time.Second
					}
					if d, ok := reqCtx.Deadline(); !ok || time.Until(d) != wantLeft {
						t.Errorf("%s: deadline %v away (set: %v), want %v", what, time.Until(d), ok, wantLeft)
					}
					time.Sleep(time.Second) // so a deadline shared with the interrupt would show
					if err := reqCtx.Err(); err != nil {
						t.Errorf("%s: context ended while the request was in flight: %v", what, err)
					}
				}
				e.rg.OnCall = func(reqCtx context.Context, method string) error {
					switch {
					case method == testfakes.MethodDeleteRepository:
						detached(reqCtx, "DELETE")
					case method == testfakes.MethodGetRepositoryByID:
						detached(reqCtx, "state check 1")
					case e.count(testfakes.MethodGetRepository) >= 2:
						detached(reqCtx, "state check 2")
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
				if e.count(testfakes.MethodDeleteRepository) != 1 || len(e.gw.Calls) != c.probes ||
					e.count(testfakes.MethodGetRepositoryByID) != c.checks {
					t.Errorf("%d delete requests, %d probes and %d identifier reads, want 1, %d and %d (never re-sent)",
						e.count(testfakes.MethodDeleteRepository), len(e.gw.Calls), e.count(testfakes.MethodGetRepositoryByID), c.probes, c.checks)
				}
				if report.Stop.Reason != exec.ReasonInterrupted {
					t.Errorf("stop %q, want interrupted", report.Stop.Reason)
				}
			})
		})
	}
}

// The deadline of the detached context is a failure of that request, which is
// ambiguous: checked once (two reads at most), never re-sent. Here the delete
// request outlives its deadline, and both reads answer 404: succeeded.
func TestDeleteDeadlineGivesOneStateCheck(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		a := snap(1)
		e := newEnv(t, a)
		e.read(stateOf(a))
		e.byIDErr(httpError(404, "Not Found"))
		e.readErr(httpError(404, "Not Found"))
		e.rg.OnCall = func(ctx context.Context, method string) error {
			if method != testfakes.MethodDeleteRepository {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}
		report := e.run(context.Background())
		check(t, report.Entries[0], succeeded)
		if e.count(testfakes.MethodDeleteRepository) != 1 || e.count(testfakes.MethodGetRepositoryByID) != 1 ||
			e.count(testfakes.MethodGetRepository) != 2 {
			t.Errorf("requests %v, want 1 delete, 1 read by identifier and 2 reads by name (revalidation and state check)", e.requests())
		}
	})
}

// The 1 s spacing is the executor's: a state check or a refusal does not shorten
// it, and a skipped repository of the batch is not touched.
func TestSpacingAfterAnAmbiguousDelete(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		a, b := snap(1), snap(2)
		e := newEnv(t, a, b)
		e.read(stateOf(a))
		e.del(200)
		e.byID(stateOf(a)) // still there: not applied
		e.ok(b)
		report := e.run(context.Background())
		check(t, report.Entries[0], want{status.Failed, exec.ReasonNotApplied, exec.PhraseUnexpected, ""})
		check(t, report.Entries[1], succeeded)
		var lastDelete time.Time
		for _, c := range e.rg.Calls {
			if c.Method == testfakes.MethodDeleteRepository && c.Name == "repo-1" {
				lastDelete = c.At
			}
			if c.Method == testfakes.MethodGetRepository && c.Name == "repo-2" && c.At.Sub(lastDelete) < time.Second {
				t.Errorf("the second revalidation came %v after the first delete request, want at least 1s", c.At.Sub(lastDelete))
			}
		}
	})
}
