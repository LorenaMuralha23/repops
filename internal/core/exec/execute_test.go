package exec_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

// UC-06 AC-01, BR-17: the confirmed set and nothing else, in display order,
// one revalidation then one change request each.
func TestExecuteProcessesTheConfirmedSet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, toPrivate, 3)
		skipped := repo(9)
		skipped.IsFork = true
		h.repos = slices.Insert(h.repos, 1, skipped)

		confirmed := h.confirm()
		// Changing the caller's slice after the confirmation changes nothing.
		h.repos[0] = repo(7)
		report := exec.Execute(context.Background(), confirmed, h.config())

		wantLog := []string{
			"starting 1 of 3: Owner/repo-1", "Read 1", "in flight true", "Change 1", "in flight false", "recorded 1",
			"starting 2 of 3: Owner/repo-2", "Read 2", "in flight true", "Change 2", "in flight false", "recorded 2",
			"starting 3 of 3: Owner/repo-3", "Read 3", "in flight true", "Change 3", "in flight false", "recorded 3",
		}
		if !slices.Equal(h.log, wantLog) {
			t.Errorf("log:\n%s\nwant:\n%s", strings.Join(h.log, "\n"), strings.Join(wantLog, "\n"))
		}
		var ids []int64
		for _, e := range report.Entries {
			ids = append(ids, e.Repo.ID)
		}
		if !slices.Equal(ids, []int64{1, 9, 2, 3}) {
			t.Fatalf("entries = %v, want one per selected repository in display order", ids)
		}
		check(t, report.Entries[0], succeeded)
		check(t, report.Entries[1], want{outcome: status.Skipped, reason: "fork: visibility cannot be changed"})
		check(t, report.Entries[2], succeeded)
		check(t, report.Entries[3], succeeded)
		if report.Class() != status.ClassSuccess || report.InternalError || report.Stop != (exec.Stop{}) {
			t.Errorf("class %v, internal error %v, stop %+v", report.Class(), report.InternalError, report.Stop)
		}
		for _, s := range h.fake.Steps {
			// Every call carries the confirmed snapshot and the run's token.
			if s.Repo != repo(s.Repo.ID) || s.Access.Reveal() != accessToken {
				t.Errorf("%s %d: snapshot or token is not the confirmed one", s.Method, s.Repo.ID)
			}
		}
		h.probes(0)
	})
}

// UC-06 AC-02, BR-11: a refusal affects only its repository.
func TestExecuteIndependentRepositories(t *testing.T) {
	for _, tc := range []struct {
		name    string
		refused []int64
		class   status.Class
	}{
		{"one refused", []int64{2}, status.ClassPartial},
		{"all refused", []int64{1, 2, 3}, status.ClassFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, deletion, 3)
				for _, id := range tc.refused {
					h.fake.Changes[id] = []execfake.ChangeReply{{Err: httpError(409, "no")}}
				}
				report := h.run(context.Background())
				for _, e := range report.Entries {
					if slices.Contains(tc.refused, e.Repo.ID) {
						check(t, e, want{outcome: status.Failed, reason: exec.ReasonRefused, text: "no"})
					} else {
						check(t, e, succeeded)
					}
					h.counts(e.Repo.ID, 1, 1, 0)
				}
				if report.Class() != tc.class {
					t.Errorf("class = %v, want %v", report.Class(), tc.class)
				}
			})
		})
	}
}

// UC-06 AC-11, BR-18: a batch stop on repository 3 of 5, plus one skipped.
func TestExecuteBatchStops(t *testing.T) {
	reset := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	retry := exec.Retry{At: reset, Wait: time.Minute}
	limit := &ports.RateLimitError{ResetAt: reset, RetryAfter: time.Minute}
	for _, tc := range []struct {
		name   string
		script func(*harness)
		reason exec.Reason
		phrase exec.Phrase
		retry  exec.Retry
	}{
		{"401 on the change", func(h *harness) {
			h.fake.Changes[3] = []execfake.ChangeReply{{Err: ports.ErrRejected}}
		}, exec.ReasonCredentialRejected, "", exec.Retry{}},
		{"401 on the revalidation", func(h *harness) {
			h.fake.Reads[3] = []execfake.ReadReply{{Err: ports.ErrRejected}}
		}, exec.ReasonCredentialRejected, "", exec.Retry{}},
		{"rate limit on the revalidation", func(h *harness) {
			h.fake.Reads[3] = []execfake.ReadReply{{Err: limit}}
		}, exec.ReasonRateLimit, "", retry},
		{"rate limit on the change", func(h *harness) {
			h.fake.Changes[3] = []execfake.ChangeReply{{Err: limit}}
		}, exec.ReasonRateLimit, "", retry},
		{"global 403", func(h *harness) {
			h.fake.Changes[3] = []execfake.ChangeReply{{Err: forbidden("no")}}
			h.gw.Users = append(h.gw.Users, userReply())
		}, exec.ReasonInsufficientPermission, exec.PhrasePermissionRemoved, exec.Retry{}},
		{"SSO on the revalidation", func(h *harness) {
			h.fake.Reads[3] = []execfake.ReadReply{{Err: &ports.ForbiddenError{SSO: true, Detail: safe("sso")}}}
		}, exec.ReasonAccessRestricted, exec.PhraseSSO, exec.Retry{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, toPrivate, 5)
				skipped := repo(9)
				skipped.IsArchived = true
				h.repos = append(h.repos, skipped)
				tc.script(h)
				report := h.run(context.Background())

				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], succeeded)
				check(t, report.Entries[2], want{outcome: status.Failed, reason: tc.reason, phrase: tc.phrase})
				for _, i := range []int{3, 4} {
					check(t, report.Entries[i], want{outcome: status.NotExecuted, reason: tc.reason})
				}
				check(t, report.Entries[5], want{outcome: status.Skipped, reason: "archived"})
				for _, i := range []int{2, 3, 4} {
					if report.Entries[i].Retry != tc.retry {
						t.Errorf("entry %d retry = %+v, want %+v", i, report.Entries[i].Retry, tc.retry)
					}
				}
				h.counts(4, 0, 0, 0)
				h.counts(5, 0, 0, 0)
				if slices.ContainsFunc(h.log, func(s string) bool { return strings.HasPrefix(s, "starting 4") }) {
					t.Error("repository 4 was announced after the stop")
				}
				if report.Stop != (exec.Stop{Reason: tc.reason, Retry: tc.retry}) {
					t.Errorf("stop = %+v", report.Stop)
				}
				if report.Class() != status.ClassPartial {
					t.Errorf("class = %v, want partial", report.Class())
				}
			})
		})
	}
}

// UC-06 AC-21, S-1; QA-V75: a hand-off that cannot be trusted is refused before
// any request.
func TestExecuteRefusals(t *testing.T) {
	items := func(repos ...model.RepoSnapshot) []plan.Item {
		out := []plan.Item{}
		for _, r := range repos {
			out = append(out, plan.Item{Repo: r})
		}
		return out
	}
	two := items(repo(1), repo(2))
	noID, negative := repo(2), repo(2)
	noID.ID, negative.ID = 0, -1
	skippedDuplicate := append(items(repo(1)), plan.Item{Repo: repo(1), Skip: plan.SkipFork})

	for _, tc := range []struct {
		name      string
		confirmed plan.Operation
		implement plan.Operation // what the exec.Operation says it does
		items     []plan.Item
		alter     func(*exec.Config)
	}{
		{"unset operation", plan.Operation{}, plan.Operation{}, two, nil},
		{"empty set", deletion, deletion, nil, nil},
		{"nothing eligible", toPrivate, toPrivate, []plan.Item{{Repo: repo(1), Skip: plan.SkipFork}}, nil},
		{"duplicate identifier", deletion, deletion, items(repo(1), repo(2), repo(1)), nil},
		{"duplicate with a skipped one", toPrivate, toPrivate, skippedDuplicate, nil},
		{"missing identifier", deletion, deletion, items(repo(1), noID), nil},
		{"negative identifier", deletion, deletion, items(repo(1), negative), nil},
		{"zero item", deletion, deletion, append(items(repo(1)), plan.Item{}), nil},
		{"another operation", toPrivate, deletion, two, nil},
		{"another target only", toPrivate, plan.ChangeVisibility(plan.Public), two, nil},
		{"deletion implementing delete with copy", deletion, withCopy, two, nil},
		{"delete with copy without a copier", withCopy, withCopy, two, func(c *exec.Config) { c.Copier = nil }},
		{"delete with copy implemented as delete", withCopy, deletion, two, nil},
		{"another folder only", withCopy, plan.DeleteWithCopy("other"), two, nil},
		{"no operation implementation", deletion, deletion, two, func(c *exec.Config) { c.Operation = nil }},
		{"no gateway", deletion, deletion, two, func(c *exec.Config) { c.Gateway = nil }},
		{"no observer", deletion, deletion, two, func(c *exec.Config) { c.Observer = nil }},
		{"no credential store", deletion, deletion, two, func(c *exec.Config) { c.Store = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.implement, 2)
			cfg := h.config()
			if tc.alter != nil {
				tc.alter(&cfg)
			}
			report := exec.RunHandoff(context.Background(), tc.confirmed, tc.items, cfg)

			if len(h.log) != 0 || len(h.fake.Steps) != 0 || len(h.copier.Steps) != 0 || len(h.gw.Calls) != 0 ||
				h.store.LoadCalls != 0 {
				t.Errorf("a refused execution did something: %v", h.log)
			}
			if !report.InternalError || report.Class() != status.ClassFailure {
				t.Errorf("internal error %v, class %v", report.InternalError, report.Class())
			}
			if len(report.Entries) != len(tc.items) {
				t.Fatalf("%d entries for %d items", len(report.Entries), len(tc.items))
			}
			for i, e := range report.Entries {
				if tc.items[i].Eligible() {
					check(t, e, want{outcome: status.NotExecuted, reason: exec.ReasonInternalError})
				} else {
					check(t, e, want{outcome: status.Skipped, reason: exec.Reason(tc.items[i].Skip.String())})
				}
			}
		})
	}
}

func TestExecuteRefusesTheZeroConfirmedSet(t *testing.T) { // AC-21
	h := newHarness(t, plan.Operation{}, 0)
	report := exec.Execute(context.Background(), plan.Confirmed{}, h.config())
	if !report.InternalError || report.Class() != status.ClassFailure || len(report.Entries) != 0 || len(h.log) != 0 {
		t.Errorf("report = %+v, log = %v", report, h.log)
	}
}

// ADR-0005 item 6, plan §5: at least 1 s from the return of a change request to
// the next one, waited before the revalidation; and nothing between a positive
// revalidation and the change request (S-16).
func TestExecuteSpacing(t *testing.T) {
	for _, op := range []plan.Operation{toPrivate, deletion} {
		t.Run(op.Kind().String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const readTime, changeTime = 200 * time.Millisecond, 3 * time.Second
				h := newHarness(t, op, 3)
				var readDone, changeStart, changeDone = map[int64]time.Time{}, map[int64]time.Time{}, map[int64]time.Time{}
				h.during = func(_ context.Context, method string, id int64) {
					switch method {
					case execfake.MethodRead:
						time.Sleep(readTime)
						readDone[id] = time.Now()
					case execfake.MethodChange:
						changeStart[id] = time.Now()
						time.Sleep(changeTime)
						changeDone[id] = time.Now()
					}
				}
				start := time.Now()
				h.run(context.Background())

				if got := h.fake.Steps[0].At.Sub(start); got != 0 {
					t.Errorf("the first repository waited %v", got)
				}
				for id := int64(1); id <= 3; id++ {
					if gap := changeStart[id].Sub(readDone[id]); gap != 0 {
						t.Errorf("repository %d: %v between the revalidation and the change", id, gap)
					}
				}
				for id := int64(2); id <= 3; id++ {
					read := h.fake.Steps[2*(id-1)]
					if read.Method != execfake.MethodRead || read.Repo.ID != id {
						t.Fatalf("unexpected step %s %d", read.Method, read.Repo.ID)
					}
					if gap := read.At.Sub(changeDone[id-1]); gap != time.Second {
						t.Errorf("repository %d: revalidation started %v after the previous change returned, want 1s", id, gap)
					}
				}
			})
		})
	}
}

// S-10, ADR-0002 item 6: a change request, and the probe and state check that
// follow it, are not cancelled by an interrupt and have a deadline.
func TestExecuteCompletionRequestsAreDetached(t *testing.T) {
	for _, tc := range []struct {
		name     string
		script   func(*harness)
		requests []string // the requests that must survive the interrupt
		want     want
	}{
		{"change", func(*harness) {}, []string{"Change"}, succeeded},
		{"probe after a refused change", func(h *harness) {
			h.fake.Changes[1] = []execfake.ChangeReply{{Err: forbidden("no")}}
			h.gw.Users = append(h.gw.Users, userReply("repo", "delete_repo"))
		}, []string{"Change", "probe"}, want{outcome: status.Failed, reason: exec.ReasonForbidden, text: "no"}},
		{"state check and its probe", func(h *harness) {
			h.fake.Changes[1] = []execfake.ChangeReply{{Err: timeout()}}
			h.fake.States[1] = []execfake.StateReply{{Err: forbidden("no")}}
			h.gw.Users = append(h.gw.Users, userReply("repo", "delete_repo"))
		}, []string{"Change", "CheckState", "probe"},
			want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: exec.PhraseNetwork}},
	} {
		for interruptAt := range tc.requests {
			t.Run(tc.name+", interrupted during "+tc.requests[interruptAt], func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					ctx, cancel := context.WithCancel(context.Background())
					h := newHarness(t, deletion, 1)
					tc.script(h)
					var seen []string
					h.during = func(reqCtx context.Context, method string, _ int64) {
						if method == execfake.MethodRead {
							return
						}
						seen = append(seen, method)
						if method == tc.requests[interruptAt] {
							cancel()
						}
						if err := reqCtx.Err(); err != nil {
							t.Errorf("%s: context is done: %v", method, err)
						}
						if d, ok := reqCtx.Deadline(); !ok || time.Until(d) != 30*time.Second {
							t.Errorf("%s: deadline %v away (set: %v), want its own 30s", method, time.Until(d), ok)
						}
						time.Sleep(time.Second) // so a shared deadline would show
					}
					report := h.run(ctx)
					if !slices.Equal(seen, tc.requests) {
						t.Errorf("requests = %v, want %v", seen, tc.requests)
					}
					check(t, report.Entries[0], tc.want)
				})
			})
		}
	}
}

// The deadline of a detached request is a failure of that request, which makes
// the change ambiguous and checked once, never re-sent.
func TestExecuteChangeDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, deletion, 1)
		h.fake.States[1] = []execfake.StateReply{{Result: exec.StateResult{State: exec.StateNotApplied, EvidenceID: 1}}}
		h.fake.OnCall = func(ctx context.Context, method string, _ int64) error {
			if method != execfake.MethodChange {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}
		report := h.run(context.Background())
		check(t, report.Entries[0],
			want{outcome: status.Failed, reason: exec.ReasonNotApplied, phrase: exec.PhraseNetwork})
		h.counts(1, 1, 1, 1)
	})
}
