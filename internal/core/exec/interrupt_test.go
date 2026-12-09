package exec_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

var (
	allOperations = []plan.Operation{toPrivate, deletion, withCopy}

	wasInterrupted = want{outcome: status.Failed, reason: exec.ReasonInterrupted}
	notInterrupted = want{outcome: status.NotExecuted, reason: exec.ReasonInterrupted}
	copyAborted    = want{outcome: status.Failed, reason: exec.ReasonCopyFailed, phrase: exec.PhraseInterrupted}
)

// interruptAt cancels the context inside the nth request or step logged as
// name.
func interruptAt(h *harness, name string, nth int, cancel func()) {
	seen := 0
	h.during = func(_ context.Context, method string, id int64) {
		got := method
		if id != 0 {
			got += " " + strconv.FormatInt(id, 10)
		}
		if got == name {
			if seen++; seen == nth {
				cancel()
			}
		}
	}
}

// stoppedAfter checks that nothing at all follows last in the log except the
// bookkeeping of the entries: no request, no copy step and no progress line.
func stoppedAfter(t *testing.T, log []string, last string, nth int) {
	t.Helper()
	at, seen := -1, 0
	for i, line := range log {
		if line == last {
			if seen++; seen == nth {
				at = i
				break
			}
		}
	}
	if at < 0 {
		t.Fatalf("%q (number %d) is not in the log:\n%s", last, nth, strings.Join(log, "\n"))
	}
	for _, line := range log[at+1:] {
		if !strings.HasPrefix(line, "recorded ") && !strings.HasPrefix(line, "in flight ") {
			t.Errorf("after %q: %q", last, line)
		}
	}
}

// remaining checks that every repository from the second one on was not
// started because of the interrupt.
func remaining(t *testing.T, report exec.Report) {
	t.Helper()
	for _, e := range report.Entries[1:] {
		check(t, e, notInterrupted)
		paths(t, e, "", "")
	}
	if report.Stop != (exec.Stop{Reason: exec.ReasonInterrupted}) {
		t.Errorf("stop = %+v", report.Stop)
	}
	if report.InternalError {
		t.Error("an interrupt is not an internal error")
	}
}

// QA-V80 (1), slice 3 validation §9 (1): an interrupt inside a step that
// completes anyway. No later step runs and no change request is sent.
func TestInterruptInsideAStepThatCompletes(t *testing.T) {
	type moment struct {
		op         plan.Operation
		step       string // "" is the in-flight notification
		nth        int
		copyPath   string
		incomplete string
	}
	moments := []moment{
		{op: toPrivate, step: "Read 1", nth: 1},
		{op: toPrivate},
		{op: deletion, step: "Read 1", nth: 1},
		{op: deletion},
		{op: withCopy, step: "Read 1", nth: 1},
		{op: withCopy, step: "Copy 1", nth: 1, copyPath: copyPath(1)},
		{op: withCopy, step: "CheckReferences 1", nth: 1, copyPath: copyPath(1)},
		{op: withCopy, step: "Read 1", nth: 2, copyPath: copyPath(1)},
		{op: withCopy, copyPath: copyPath(1)},
	}
	for _, m := range moments {
		name := m.op.Kind().String() + ", " + m.step + " " + strconv.Itoa(m.nth)
		if m.step == "" {
			name = m.op.Kind().String() + ", change in flight"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, m.op, 3)
				h.completeAnyway()
				last, nth := m.step, m.nth
				if m.step == "" {
					last, nth = "in flight true", 1
					h.inFlightHook = func(v bool) {
						if v {
							cancel()
						}
					}
				} else {
					interruptAt(h, m.step, m.nth, cancel)
				}
				report := h.run(ctx)

				stoppedAfter(t, h.log, last, nth)
				check(t, report.Entries[0], wasInterrupted)
				paths(t, report.Entries[0], m.copyPath, m.incomplete)
				remaining(t, report)
				if report.Class() != status.ClassFailure {
					t.Errorf("class = %v, want failure", report.Class())
				}
				if i := slices.Index(h.log, "in flight true"); i >= 0 && h.log[i+1] != "in flight false" {
					t.Errorf("the in-flight flag was not cleared: %v", h.log)
				}
			})
		})
	}
}

// QA-V85: the copy, the reference check, the reads and the probes before a
// change request get the interrupt itself, so that it can end them.
func TestInterruptReachesEveryStepBeforeTheChange(t *testing.T) {
	for _, tc := range []struct {
		name   string
		step   string
		nth    int
		script func(*harness)
	}{
		{"first read", "Read 1", 1, nil},
		{"copy", "Copy 1", 1, nil},
		{"reference check", "CheckReferences 1", 1, nil},
		{"final read", "Read 1", 2, nil},
		{"probe after a refused read", "probe", 1, func(h *harness) {
			h.fake.Reads[1] = []execfake.ReadReply{{Err: forbidden("no")}}
		}},
		{"probe after a git 403 on the copy", "probe", 1, func(h *harness) {
			h.copier.Copies[1] = []execfake.CopyReply{failedCopy(1, ports.CopyForbidden)}
		}},
		{"read after a git 403 on the copy", "Read 1", 2, func(h *harness) {
			h.copier.Copies[1] = []execfake.CopyReply{failedCopy(1, ports.CopyForbidden)}
			h.gw.Users = append(h.gw.Users, userReply("repo", "delete_repo"))
		}},
		{"probe after a git 403 on the references", "probe", 1, func(h *harness) {
			h.copier.Refs[1] = []ports.RefResult{{Status: ports.RefsForbidden}}
		}},
		{"read after a git 403 on the references", "Read 1", 2, func(h *harness) {
			h.copier.Refs[1] = []ports.RefResult{{Status: ports.RefsForbidden}}
			h.gw.Users = append(h.gw.Users, userReply("repo", "delete_repo"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, withCopy, 1)
				if tc.script != nil {
					tc.script(h)
				}
				done, seen := false, 0
				h.during = func(stepCtx context.Context, method string, id int64) {
					got := method
					if id != 0 {
						got += " " + strconv.FormatInt(id, 10)
					}
					if got != tc.step {
						return
					}
					if seen++; seen != tc.nth {
						return
					}
					cancel()
					done = stepCtx.Err() != nil
				}
				h.run(ctx)
				if !done {
					t.Errorf("%s: its context was not cancelled by the interrupt", tc.name)
				}
				h.counts(1, h.fake.Count(execfake.MethodRead, 1), 0, 0)
			})
		})
	}
}

// QA-V80 (4), slice 3 validation §9 (2, 4), plan A-3: a step the interrupt
// ended is "interrupted", never "revalidation could not be completed" or
// "cause could not be determined".
func TestInterruptAbortsAStep(t *testing.T) {
	gitCopy := func(h *harness) {
		h.copier.Copies[1] = []execfake.CopyReply{failedCopy(1, ports.CopyForbidden)}
		h.gw.Users = append(h.gw.Users, userReply("repo", "delete_repo"))
	}
	gitRefs := func(h *harness) {
		h.copier.Refs[1] = []ports.RefResult{{Status: ports.RefsForbidden}}
		h.gw.Users = append(h.gw.Users, userReply("repo", "delete_repo"))
	}
	for _, tc := range []struct {
		name                 string
		op                   plan.Operation
		step                 string
		nth                  int
		script               func(*harness)
		want                 want
		copyPath, incomplete string
	}{
		{"first read", toPrivate, "Read 1", 1, nil, wasInterrupted, "", ""},
		{"first read of a deletion", deletion, "Read 1", 1, nil, wasInterrupted, "", ""},
		{"revalidation probe", deletion, "probe", 1, func(h *harness) {
			h.fake.Reads[1] = []execfake.ReadReply{{Err: forbidden("no")}}
		}, wasInterrupted, "", ""},
		{"copy", withCopy, "Copy 1", 1, nil, copyAborted, "", tempFolder(1)},
		{"reference check", withCopy, "CheckReferences 1", 1, nil, wasInterrupted, copyPath(1), ""},
		{"final read", withCopy, "Read 1", 2, nil, wasInterrupted, copyPath(1), ""},
		{"GET /user after a git 403 on the copy", withCopy, "probe", 1, gitCopy,
			wasInterrupted, "", tempFolder(1)},
		{"read after a git 403 on the copy", withCopy, "Read 1", 2, gitCopy,
			wasInterrupted, "", tempFolder(1)},
		{"GET /user after a git 403 on the references", withCopy, "probe", 1, gitRefs,
			wasInterrupted, copyPath(1), ""},
		{"read after a git 403 on the references", withCopy, "Read 1", 2, gitRefs,
			wasInterrupted, copyPath(1), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, tc.op, 3)
				if tc.script != nil {
					tc.script(h)
				}
				interruptAt(h, tc.step, tc.nth, cancel)
				report := h.run(ctx)

				stoppedAfter(t, h.log, tc.step, tc.nth)
				check(t, report.Entries[0], tc.want)
				paths(t, report.Entries[0], tc.copyPath, tc.incomplete)
				remaining(t, report)
			})
		})
	}
}

// A response that arrived keeps its row although the interrupt arrived too, and
// a batch stop wins over the interrupt for this repository and the rest
// (S-11, QA-V80 (6), slice 3 validation §9 (4, 5), AC-08, AC-15).
func TestInterruptWithAResponseThatArrived(t *testing.T) {
	limit := &ports.RateLimitError{}
	gitCopy := func(h *harness) { h.copier.Copies[1] = []execfake.CopyReply{failedCopy(1, ports.CopyForbidden)} }
	gitRefs := func(h *harness) { h.copier.Refs[1] = []ports.RefResult{{Status: ports.RefsForbidden}} }
	probeAnswers := func(first func(*harness), reply error, scopes ...string) func(*harness) {
		return func(h *harness) {
			first(h)
			r := userReply(scopes...)
			r.Err = reply
			h.gw.Users = append(h.gw.Users, r)
		}
	}
	rejected := want{outcome: status.Failed, reason: exec.ReasonCredentialRejected}
	limited := want{outcome: status.Failed, reason: exec.ReasonRateLimit}
	removed := want{outcome: status.Failed, reason: exec.ReasonInsufficientPermission,
		phrase: exec.PhrasePermissionRemoved}

	for _, tc := range []struct {
		name   string
		op     plan.Operation
		step   string
		nth    int
		script func(*harness)
		want   want
		stop   exec.Reason // of the rest
	}{
		{"rate limit on the revalidation", toPrivate, "Read 1", 1, func(h *harness) {
			h.fake.Reads[1] = []execfake.ReadReply{{Err: limit}}
		}, limited, exec.ReasonRateLimit},
		{"401 on the final revalidation", withCopy, "Read 1", 2, func(h *harness) {
			h.fake.Reads[1][1] = execfake.ReadReply{Err: ports.ErrRejected}
		}, rejected, exec.ReasonCredentialRejected},
		{"rate limit from the revalidation probe", deletion, "probe", 1,
			probeAnswers(func(h *harness) {
				h.fake.Reads[1] = []execfake.ReadReply{{Err: forbidden("no")}}
			}, limit), limited, exec.ReasonRateLimit},
		{"git 401 on the copy", withCopy, "Copy 1", 1, func(h *harness) {
			h.copier.Copies[1] = []execfake.CopyReply{failedCopy(1, ports.CopyUnauthorized)}
		}, rejected, exec.ReasonCredentialRejected},
		{"git 401 on the references", withCopy, "CheckReferences 1", 1, func(h *harness) {
			h.copier.Refs[1] = []ports.RefResult{{Status: ports.RefsUnauthorized}}
		}, rejected, exec.ReasonCredentialRejected},
		{"global probe after a git 403 on the copy", withCopy, "probe", 1,
			probeAnswers(gitCopy, nil), removed, exec.ReasonInsufficientPermission},
		{"global probe after a git 403 on the references", withCopy, "probe", 1,
			probeAnswers(gitRefs, limit), limited, exec.ReasonRateLimit},
		{"rate limit from the probe after a refused change", deletion, "probe", 1,
			probeAnswers(func(h *harness) {
				h.fake.Changes[1] = []execfake.ChangeReply{{Err: forbidden("no")}}
			}, limit), limited, exec.ReasonRateLimit},
		// Not a stop: the rest are "interrupted".
		{"a difference", toPrivate, "Read 1", 1, func(h *harness) {
			h.fake.Reads[1] = []execfake.ReadReply{{Err: httpError(404, "gone")}}
		}, want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}, exec.ReasonInterrupted},
		{"a skip", toPrivate, "Read 1", 1, func(h *harness) {
			state := matching(h.repos[0])
			state.IsArchived = ports.FlagOf(true)
			h.fake.Reads[1] = []execfake.ReadReply{{State: state}}
		}, want{outcome: status.Skipped, reason: "archived"}, exec.ReasonInterrupted},
		{"a failed copy", withCopy, "Copy 1", 1, func(h *harness) {
			h.copier.Copies[1] = []execfake.CopyReply{failedCopy(1, ports.CopyNetworkError)}
		}, want{outcome: status.Failed, reason: exec.ReasonCopyFailed, phrase: exec.PhraseNetwork,
			text: gitSaid}, exec.ReasonInterrupted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, tc.op, 3)
				h.completeAnyway()
				tc.script(h)
				interruptAt(h, tc.step, tc.nth, cancel)
				report := h.run(ctx)

				stoppedAfter(t, h.log, tc.step, tc.nth)
				check(t, report.Entries[0], tc.want)
				for _, e := range report.Entries[1:] {
					check(t, e, want{outcome: status.NotExecuted, reason: tc.stop})
				}
				if report.Stop.Reason != tc.stop {
					t.Errorf("stop = %+v, want %q", report.Stop, tc.stop)
				}
			})
		})
	}
}

// A 403 on a revalidation that arrived during an interrupt cannot be probed any
// more: "interrupted", and no probe is sent.
func TestInterruptBeforeTheRevalidationProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		h := newHarness(t, deletion, 2)
		h.completeAnyway()
		h.fake.Reads[1] = []execfake.ReadReply{{Err: forbidden("no")}}
		interruptAt(h, "Read 1", 1, cancel)
		report := h.run(ctx)
		check(t, report.Entries[0], wasInterrupted)
		remaining(t, report)
		h.probes(0)
	})
}

// AC-15, QA-V80 (5, 7), slice 3 validation §9 (6): a change request that was
// sent, its probe and its state check complete and give the real outcome.
func TestInterruptAfterTheChangeWasSent(t *testing.T) {
	probe := func(h *harness) {
		h.fake.Changes[2] = []execfake.ChangeReply{{Err: forbidden("no")}}
		h.gw.Users = append(h.gw.Users, userReply("repo", "delete_repo"))
	}
	stateCheck := func(h *harness) {
		h.fake.Changes[2] = []execfake.ChangeReply{{Err: timeout()}}
		h.fake.States[2] = []execfake.StateReply{{Result: exec.StateResult{State: exec.StateApplied, EvidenceID: 2}}}
	}
	refused := want{outcome: status.Failed, reason: exec.ReasonForbidden, text: "no"}
	for _, op := range allOperations {
		for _, tc := range []struct {
			name   string
			step   string
			script func(*harness)
			want   want
		}{
			{"during the change", "Change 2", func(*harness) {}, succeeded},
			{"during the probe", "probe", probe, refused},
			{"during the state check", "CheckState 2", stateCheck, succeeded},
		} {
			t.Run(op.Kind().String()+", "+tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					ctx, cancel := context.WithCancel(context.Background())
					h := newHarness(t, op, 3)
					tc.script(h)
					interruptAt(h, tc.step, 1, func() {
						cancel()
						cancel() // a second interrupt changes nothing
					})
					report := h.run(ctx)

					check(t, report.Entries[0], succeeded)
					check(t, report.Entries[1], tc.want)
					check(t, report.Entries[2], notInterrupted)
					h.counts(2, h.fake.Count(execfake.MethodRead, 2), 1, h.fake.Count(execfake.MethodCheckState, 2))
					h.counts(3, 0, 0, 0)
					h.copied(3, 0, 0)
					if slices.ContainsFunc(h.log, func(s string) bool { return strings.HasPrefix(s, "starting 3") }) {
						t.Error("repository 3 was announced")
					}
					if op == withCopy {
						paths(t, report.Entries[1], copyPath(2), "")
					}
					if report.Class() != status.ClassPartial || report.Stop.Reason != exec.ReasonInterrupted {
						t.Errorf("class %v, stop %+v", report.Class(), report.Stop)
					}
				})
			})
		}
	}
}

// AC-15, QA-V80 (2): between two repositories, and before the first one, with
// steps that would answer anyway: nothing is requested and nothing announced.
func TestInterruptBetweenRepositories(t *testing.T) {
	for _, op := range allOperations {
		t.Run(op.Kind().String()+", after the first", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, op, 3)
				h.completeAnyway()
				h.recorded = func(position int) {
					if position == 1 {
						cancel()
					}
				}
				report := h.run(ctx)
				stoppedAfter(t, h.log, "recorded 1", 1)
				check(t, report.Entries[0], succeeded)
				remaining(t, report)
				if report.Class() != status.ClassPartial {
					t.Errorf("class = %v", report.Class())
				}
			})
		})
		t.Run(op.Kind().String()+", before the execution", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			h := newHarness(t, op, 3)
			h.completeAnyway()
			report := h.run(ctx)
			stoppedAfterNothing(t, h)
			for _, e := range report.Entries {
				check(t, e, notInterrupted)
			}
			if report.Class() != status.ClassFailure || report.InternalError {
				t.Errorf("class %v, internal error %v", report.Class(), report.InternalError)
			}
		})
		t.Run(op.Kind().String()+", during the progress line", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, op, 3)
				h.completeAnyway()
				h.starting = func(position int) error {
					if position == 2 {
						cancel()
					}
					return nil
				}
				report := h.run(ctx)
				stoppedAfter(t, h.log, "starting 2 of 3: Owner/repo-2", 1)
				check(t, report.Entries[0], succeeded)
				remaining(t, report)
			})
		})
	}
}

// stoppedAfterNothing checks that no request, step or progress line happened.
func stoppedAfterNothing(t *testing.T, h *harness) {
	t.Helper()
	for _, line := range h.log {
		if !strings.HasPrefix(line, "recorded ") {
			t.Errorf("something happened: %q", line)
		}
	}
}

// QA-V80 (3), slice 3 validation §9 (3): the spacing wait ends at once.
func TestInterruptDuringTheSpacingWait(t *testing.T) {
	for _, tc := range []struct {
		op       plan.Operation
		armAt    string
		want     want
		copyPath string
	}{
		{toPrivate, "", notInterrupted, ""},
		{deletion, "", notInterrupted, ""},
		{withCopy, "Copy 2", wasInterrupted, copyPath(2)},
	} {
		t.Run(tc.op.Kind().String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const into = 300 * time.Millisecond
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, tc.op, 3)
				h.completeAnyway()
				var armed time.Time
				arm := func() {
					armed = time.Now()
					time.AfterFunc(into, cancel)
				}
				if tc.armAt == "" {
					h.recorded = func(position int) {
						if position == 1 {
							arm()
						}
					}
				} else {
					interruptAt(h, tc.armAt, 1, arm)
				}
				report := h.run(ctx)

				if got := time.Since(armed); got != into {
					t.Errorf("the execution ended %v after the wait began, want %v", got, into)
				}
				check(t, report.Entries[1], tc.want)
				paths(t, report.Entries[1], tc.copyPath, "")
				check(t, report.Entries[2], notInterrupted)
				h.counts(2, h.fake.Count(execfake.MethodRead, 2), 0, 0)
				h.copied(2, h.copier.Count(execfake.MethodCopy, 2), 0)
				if tc.armAt == "" && slices.Contains(h.log, "starting 2 of 3: Owner/repo-2") {
					t.Error("repository 2 was announced")
				}
			})
		})
	}
}

// An interrupt that only cut the last repository short is still what stopped
// the run.
func TestInterruptOnTheLastRepository(t *testing.T) {
	for _, tc := range []struct {
		name string
		op   plan.Operation
		step string
		want want
	}{
		{"revalidation", deletion, "Read 1", wasInterrupted},
		{"copy", withCopy, "Copy 1", copyAborted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, tc.op, 1)
				interruptAt(h, tc.step, 1, cancel)
				report := h.run(ctx)
				check(t, report.Entries[0], tc.want)
				if report.Stop != (exec.Stop{Reason: exec.ReasonInterrupted}) {
					t.Errorf("stop = %+v", report.Stop)
				}
			})
		})
	}
}

// AC-20, D-054: an interrupt that left nothing undone is success.
func TestInterruptThatLeftNothingUndone(t *testing.T) {
	for _, step := range []string{"Change 2", "after the last entry"} {
		t.Run(step, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, deletion, 2)
				if step == "Change 2" {
					interruptAt(h, step, 1, cancel)
				} else {
					h.recorded = func(position int) {
						if position == 2 {
							cancel()
						}
					}
				}
				report := h.run(ctx)
				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], succeeded)
				if report.Class() != status.ClassSuccess || report.Stop != (exec.Stop{}) || report.InternalError {
					t.Errorf("class %v, stop %+v, internal error %v", report.Class(), report.Stop, report.InternalError)
				}
			})
		})
	}
}

// D-058, QA-V89: the notice is for an interrupt or an output failure that cut
// something short. One that arrives while the last repository finishes with its
// real outcome, a success or a failure, leaves Stop empty.
func TestNoStopWhenNothingWasCutShort(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script func(h *harness, cancel func())
		want   want
	}{
		{"interrupt during a change that is refused", func(h *harness, cancel func()) {
			h.fake.Changes[2] = []execfake.ChangeReply{{Err: httpError(404, "Not Found")}}
			interruptAt(h, "Change 2", 1, cancel)
		}, want{outcome: status.Failed, reason: exec.ReasonNotFound}},
		{"interrupt after a refused change was recorded", func(h *harness, cancel func()) {
			h.fake.Changes[2] = []execfake.ChangeReply{{Err: httpError(404, "Not Found")}}
			h.recorded = func(position int) {
				if position == 2 {
					cancel()
				}
			}
		}, want{outcome: status.Failed, reason: exec.ReasonNotFound}},
		{"output failure flagged during the last change", func(h *harness, _ func()) {
			h.during = func(_ context.Context, method string, id int64) {
				if method == execfake.MethodChange && id == 2 {
					h.outputFailed = true
				}
			}
		}, succeeded},
		{"output failure flagged after the last entry", func(h *harness, _ func()) {
			h.recorded = func(position int) { h.outputFailed = position == 2 }
		}, succeeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, deletion, 2)
				tc.script(h, cancel)
				report := h.run(ctx)
				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], tc.want)
				if report.Stop != (exec.Stop{}) {
					t.Errorf("stop = %+v, want none", report.Stop)
				}
			})
		})
	}
}
