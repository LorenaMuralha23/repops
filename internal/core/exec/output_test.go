package exec_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

var (
	errWrite     = errors.New("write failed")
	outputFailed = want{outcome: status.NotExecuted, reason: exec.ReasonOutputFailed}
)

// UC-06 AC-30, S-14: the repository in progress finishes, no further one
// starts.
func TestOutputFailure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		script    func(*harness)
		announced int // progress lines
	}{
		{"the progress line before 3 fails", func(h *harness) {
			h.starting = func(position int) error {
				if position == 3 {
					return errWrite
				}
				return nil
			}
		}, 3},
		{"a failure is flagged during 2", func(h *harness) {
			h.during = func(_ context.Context, method string, id int64) {
				if method == execfake.MethodRead && id == 2 {
					h.outputFailed = true
				}
			}
		}, 2},
		{"a failure is flagged while 3 is announced", func(h *harness) {
			h.starting = func(position int) error {
				h.outputFailed = position == 3
				return nil
			}
		}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, toPrivate, 4)
				tc.script(h)
				report := h.run(context.Background())

				check(t, report.Entries[0], succeeded)
				check(t, report.Entries[1], succeeded)
				check(t, report.Entries[2], outputFailed)
				check(t, report.Entries[3], outputFailed)
				h.counts(3, 0, 0, 0)
				h.counts(4, 0, 0, 0)
				got := 0
				for _, line := range h.log {
					if strings.HasPrefix(line, "starting ") {
						got++
					}
				}
				if got != tc.announced {
					t.Errorf("%d progress lines, want %d: %v", got, tc.announced, h.log)
				}
				if !slices.Contains(h.log, "recorded 4") {
					t.Error("an entry was not reported as recorded")
				}
				if report.Stop != (exec.Stop{Reason: exec.ReasonOutputFailed}) ||
					report.Class() != status.ClassPartial || report.InternalError {
					t.Errorf("stop %+v, class %v, internal error %v", report.Stop, report.Class(), report.InternalError)
				}
			})
		})
	}
}

// S-11, S-14: a batch stop wins over an output failure, which wins over an
// interrupt.
func TestStopPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name                string
		interrupt, rateStop bool
		failLine            bool
		want                exec.Reason
	}{
		{name: "output failure and interrupt", interrupt: true, want: exec.ReasonOutputFailed},
		{name: "failed progress line and interrupt", interrupt: true, failLine: true, want: exec.ReasonOutputFailed},
		{name: "batch stop and output failure", rateStop: true, want: exec.ReasonRateLimit},
		{name: "all three", rateStop: true, interrupt: true, want: exec.ReasonRateLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, deletion, 3)
				if tc.rateStop {
					h.fake.Changes[1] = []execfake.ChangeReply{{Err: &ports.RateLimitError{}}}
				}
				if tc.failLine {
					h.starting = func(position int) error {
						if position == 2 {
							cancel()
							return errWrite
						}
						return nil
					}
				} else {
					h.during = func(_ context.Context, method string, _ int64) {
						if method != execfake.MethodChange {
							return
						}
						h.outputFailed = true
						if tc.interrupt {
							cancel()
						}
					}
				}
				report := h.run(ctx)
				for _, e := range report.Entries[1:] {
					check(t, e, want{outcome: status.NotExecuted, reason: tc.want})
				}
				if report.Stop.Reason != tc.want {
					t.Errorf("stop = %+v, want %q", report.Stop, tc.want)
				}
				h.counts(2, 0, 0, 0)
			})
		})
	}
}

// QA-V91 (4): after a batch stop or an output failure the spacing wait is
// skipped: nothing more starts, so nothing waits for 1 s.
func TestNoSpacingWaitAfterAStop(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script func(*harness)
		want   exec.Reason
	}{
		{"batch stop", func(h *harness) {
			h.fake.Changes[1] = []execfake.ChangeReply{{Err: &ports.RateLimitError{}}}
		}, exec.ReasonRateLimit},
		{"output failure", func(h *harness) {
			h.during = func(_ context.Context, method string, _ int64) {
				h.outputFailed = h.outputFailed || method == execfake.MethodChange
			}
		}, exec.ReasonOutputFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, deletion, 3)
				tc.script(h)
				start := time.Now()
				report := h.run(context.Background())
				if elapsed := time.Since(start); elapsed != 0 {
					t.Errorf("the run waited for %v after the stop", elapsed)
				}
				check(t, report.Entries[1], want{outcome: status.NotExecuted, reason: tc.want})
				check(t, report.Entries[2], want{outcome: status.NotExecuted, reason: tc.want})
			})
		})
	}
}
