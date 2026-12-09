package exec_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

const panicValue = "panic-value-that-must-not-appear"

var (
	crashedInProgress = want{outcome: status.Unknown, reason: exec.ReasonVerify, phrase: exec.PhraseInternalError}
	crashedNotStarted = want{outcome: status.NotExecuted, reason: exec.ReasonInternalError}
)

// panicAt panics inside the nth request or step logged as name.
func panicAt(h *harness, name string, nth int) {
	interruptAt(h, name, nth, func() { panic(panicValue) })
}

// noPanicValue checks that nothing of the panic is kept in the report.
func noPanicValue(t *testing.T, report exec.Report) {
	t.Helper()
	if s := fmt.Sprintf("%+v", report); strings.Contains(s, panicValue) {
		t.Errorf("the panic value is in the report: %s", s)
	}
}

// UC-06 AC-17: a panic during repository 2 of 4, in every step.
func TestCrashDuringARepository(t *testing.T) {
	refusedChange := func(h *harness) {
		h.fake.Changes[2] = []execfake.ChangeReply{{Err: forbidden("no")}}
	}
	ambiguous := func(h *harness) {
		h.fake.Changes[2] = []execfake.ChangeReply{{Err: timeout()}}
		h.fake.States[2] = []execfake.StateReply{{Err: forbidden("no")}}
	}
	gitCopy := func(h *harness) {
		h.copier.Copies[2] = []execfake.CopyReply{failedCopy(2, ports.CopyForbidden)}
		h.gw.Users = append(h.gw.Users, userReply("repo", "delete_repo"))
	}
	for _, tc := range []struct {
		name                 string
		op                   plan.Operation
		step                 string // "" is the in-flight notification
		nth                  int
		script               func(*harness)
		copyPath, incomplete string
	}{
		{"revalidation", toPrivate, "Read 2", 1, nil, "", ""},
		{"change", toPrivate, "Change 2", 1, nil, "", ""},
		{"change of a deletion", deletion, "Change 2", 1, nil, "", ""},
		{"in-flight notification", deletion, "", 1, nil, "", ""},
		{"probe after a refused change", deletion, "probe", 1, refusedChange, "", ""},
		{"state check", deletion, "CheckState 2", 1, ambiguous, "", ""},
		{"probe after the state check", deletion, "probe", 1, ambiguous, "", ""},
		{"copy", withCopy, "Copy 2", 1, nil, "", tempFolder(2)},
		{"probe after a git 403", withCopy, "probe", 1, gitCopy, "", tempFolder(2)},
		{"read after a git 403", withCopy, "Read 2", 2, gitCopy, "", tempFolder(2)},
		{"reference check", withCopy, "CheckReferences 2", 1, nil, copyPath(2), ""},
		{"final revalidation", withCopy, "Read 2", 2, nil, copyPath(2), ""},
		{"change after a copy", withCopy, "Change 2", 1, nil, copyPath(2), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, tc.op, 4)
				if tc.script != nil {
					tc.script(h)
				}
				if tc.step == "" {
					flags := 0
					h.inFlightHook = func(v bool) {
						if v {
							if flags++; flags == 2 {
								panic(panicValue)
							}
						}
					}
				} else {
					panicAt(h, tc.step, tc.nth)
				}
				report := h.run(context.Background())

				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], crashedInProgress)
				paths(t, report.Entries[1], tc.copyPath, tc.incomplete)
				check(t, report.Entries[2], crashedNotStarted)
				check(t, report.Entries[3], crashedNotStarted)
				if !report.InternalError || report.Class() != status.ClassPartial {
					t.Errorf("internal error %v, class %v", report.InternalError, report.Class())
				}
				h.counts(3, 0, 0, 0)
				if slices.Contains(h.log, "starting 3 of 4: Owner/repo-3") {
					t.Error("repository 3 was announced after the crash")
				}
				noPanicValue(t, report)
			})
		})
	}
}

// Without an earlier success the class is failure; the entry of the repository
// in progress is "unknown" all the same.
func TestCrashOnTheFirstRepository(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, deletion, 2)
		panicAt(h, "Change 1", 1)
		report := h.run(context.Background())
		check(t, report.Entries[0], crashedInProgress)
		check(t, report.Entries[1], crashedNotStarted)
		if report.Class() != status.ClassFailure {
			t.Errorf("class = %v", report.Class())
		}
	})
}

// A runtime error is a panic like any other.
func TestCrashFromARuntimeError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, deletion, 2)
		h.during = func(context.Context, string, int64) {
			var missing map[string]int
			missing["x"] = 1
		}
		report := h.run(context.Background())
		check(t, report.Entries[0], crashedInProgress)
		check(t, report.Entries[1], crashedNotStarted)
		if !report.InternalError {
			t.Error("not an internal error")
		}
	})
}

type panicStore struct{ ports.CredentialStore }

func (panicStore) Load() (ports.Credential, error) { panic(panicValue) }

type panicKind struct{ exec.Operation }

func (panicKind) Kind() plan.Operation { panic(panicValue) }

// AC-17: a panic after the confirmation and before the first repository is
// started.
func TestCrashBeforeTheFirstRepository(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script func(*harness, *exec.Config)
		// credentials: the panic is inside or after the credential check, so the
		// run's token is already known for redaction (QA-V91 (2)).
		credentials bool
	}{
		{"the hand-off check", func(h *harness, c *exec.Config) { c.Operation = panicKind{h.fake} }, false},
		{"reading the credential", func(h *harness, c *exec.Config) { c.Store = panicStore{h.store} }, true},
		{"the refresh", func(h *harness, _ *exec.Config) {
			h.expiring()
			h.during = func(context.Context, string, int64) { panic(panicValue) }
		}, true},
		{"saving the renewed credential", func(h *harness, _ *exec.Config) {
			h.expiring()
			h.gw.Refreshes = []testfakes.TokenReply{renewedPair()}
			h.store.OnSave = func() { panic(panicValue) }
		}, true},
		{"the progress line", func(h *harness, _ *exec.Config) {
			h.starting = func(int) error { panic(panicValue) }
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, deletion, 3)
				cfg := h.config()
				tc.script(h, &cfg)
				report := exec.Execute(context.Background(), h.confirm(), cfg)

				if len(report.Entries) != 3 {
					t.Fatalf("%d entries", len(report.Entries))
				}
				for _, e := range report.Entries {
					check(t, e, crashedNotStarted)
				}
				if !report.InternalError || report.Class() != status.ClassFailure {
					t.Errorf("internal error %v, class %v", report.InternalError, report.Class())
				}
				if len(h.fake.Steps) != 0 || len(h.copier.Steps) != 0 {
					t.Errorf("a repository request was made: %v", h.log)
				}
				noPanicValue(t, report)
				known := false
				for _, s := range report.Credentials {
					known = known || s.Reveal() == accessToken
				}
				if known != tc.credentials {
					t.Errorf("the run's token is in Report.Credentials = %v, want %v", known, tc.credentials)
				}
			})
		})
	}
}

// waitPanics is a context whose Done panics once armed. Only a wait calls it.
type waitPanics struct {
	context.Context
	armed *bool
}

func (c waitPanics) Done() <-chan struct{} {
	if *c.armed {
		panic(panicValue)
	}
	return c.Context.Done()
}

// AC-17, plan §6.7: a panic in the spacing wait leaves the repository not
// started.
func TestCrashInTheSpacingWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		armed := false
		h := newHarness(t, deletion, 3)
		h.recorded = func(int) { armed = true }
		report := h.run(waitPanics{context.Background(), &armed})

		check(t, report.Entries[0], succeeded)
		check(t, report.Entries[1], crashedNotStarted)
		check(t, report.Entries[2], crashedNotStarted)
		if slices.Contains(h.log, "starting 2 of 3: Owner/repo-2") || !report.InternalError {
			t.Errorf("internal error %v, log %v", report.InternalError, h.log)
		}
	})
}

// AC-17, AC-20, plan §6.7: a recorded entry never changes, and a crash is never
// success, even when every repository was done.
func TestCrashAfterAnEntryIsRecorded(t *testing.T) {
	archived := func(h *harness) {
		for _, r := range h.repos {
			state := matching(r)
			state.IsArchived = ports.FlagOf(true)
			h.fake.Reads[r.ID] = []execfake.ReadReply{{State: state}}
		}
	}
	skipped := want{outcome: status.Skipped, reason: "archived"}
	for _, tc := range []struct {
		name         string
		at           int
		clearingFlag bool // panic when the in-flight flag is cleared
		script       func(*harness)
		want         [2]want
		class        status.Class
	}{
		{name: "after the first entry", at: 1,
			want: [2]want{succeeded, crashedNotStarted}, class: status.ClassPartial},
		{name: "after the last, all succeeded", at: 2,
			want: [2]want{succeeded, succeeded}, class: status.ClassPartial},
		{name: "after the last, all skipped", at: 2, script: archived,
			want: [2]want{skipped, skipped}, class: status.ClassFailure},
		{name: "clearing the in-flight flag", at: 2, clearingFlag: true,
			want: [2]want{succeeded, succeeded}, class: status.ClassPartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, toPrivate, 2)
				if tc.script != nil {
					tc.script(h)
				}
				if tc.clearingFlag {
					cleared := 0
					h.inFlightHook = func(v bool) {
						if !v {
							if cleared++; cleared == tc.at {
								panic(panicValue)
							}
						}
					}
				} else {
					h.recorded = func(position int) {
						if position == tc.at {
							panic(panicValue)
						}
					}
				}
				report := h.run(context.Background())
				check(t, report.Entries[0], tc.want[0])
				check(t, report.Entries[1], tc.want[1])
				if !report.InternalError || report.Class() != tc.class {
					t.Errorf("internal error %v, class %v, want %v", report.InternalError, report.Class(), tc.class)
				}
				noPanicValue(t, report)
			})
		})
	}
}

// A crash after a batch stop keeps the stop and the stopped entry; an interrupt
// together with a crash is a crash.
func TestCrashAfterAStopOrAnInterrupt(t *testing.T) {
	t.Run("batch stop", func(t *testing.T) {
		h := newHarness(t, deletion, 3)
		h.fake.Changes[1] = []execfake.ChangeReply{{Err: ports.ErrRejected}}
		h.recorded = func(position int) {
			if position == 1 {
				panic(panicValue)
			}
		}
		report := h.run(context.Background())
		check(t, report.Entries[0], want{outcome: status.Failed, reason: exec.ReasonCredentialRejected})
		check(t, report.Entries[1], crashedNotStarted)
		if report.Stop.Reason != exec.ReasonCredentialRejected || !report.InternalError {
			t.Errorf("stop %+v, internal error %v", report.Stop, report.InternalError)
		}
	})
	t.Run("interrupt", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		h := newHarness(t, deletion, 1)
		interruptAt(h, "Change 1", 1, func() { cancel(); panic(panicValue) })
		report := h.run(ctx)
		check(t, report.Entries[0], crashedInProgress)
		if report.Class() != status.ClassFailure || !report.InternalError {
			t.Errorf("class %v, internal error %v", report.Class(), report.InternalError)
		}
	})
}
