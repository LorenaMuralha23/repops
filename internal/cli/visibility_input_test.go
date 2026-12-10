package cli

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// UC-04 slice 5, part 3: the input rules through dispatch (AC-12, plan §3.3,
// QA-U4 carry-forward). The real selection view runs on its own private reader;
// Terminal.In serves only the prompts (plan §9.1 point 1).

// AC-12 case 2 through dispatch, with the real view: a two-line paste "public\n2\n"
// arriving at the target prompt. The second line is discarded before the
// confirmation prompt is written, and the confirmation waits.
func TestVisibilityTwoLinePasteIsDiscardedAndTheConfirmationWaits(t *testing.T) { // AC-12 case 2, S-6
	r := startVisibility(t, visSetup{snaps: pairF(), batch: func(batchCall) int { return ExitSuccess }})
	r.pick(2)
	r.ask(promptTarget, 1, "public\n1\n")
	r.waitPrompts(confirmPublic1, 1)
	time.Sleep(100 * time.Millisecond) // the confirmation must not be answered by the pasted line
	select {
	case <-r.done:
		t.Fatal("the run ended: the pasted second line answered the confirmation")
	default:
	}
	if n := len(r.batchCalls()); n != 0 {
		t.Fatalf("the batch started with the pasted line (%d calls)", n)
	}
	if got := r.in.dropped(); !slices.Contains(got, "1\n") {
		t.Fatalf("the pasted second line was not discarded: %q", got)
	}
	// The order the plan states: the preview write, the discard, the prompt write.
	log := r.log.snapshot()
	var order []string
	for _, e := range log {
		switch {
		case strings.HasPrefix(e, "W:Make 1 repository public"):
			order = append(order, "preview")
		case e == "W:"+confirmPublic1:
			order = append(order, "prompt")
		case e == "D":
			order = append(order, "D")
		}
	}
	if joined := strings.Join(order, ","); !strings.Contains(joined, "preview,D,prompt") {
		t.Fatalf("order %v", order)
	}
	r.in.feed("1\n") // a line typed after the prompt answers it
	res := r.wait()
	if calls := r.batchCalls(); res.code != ExitSuccess || len(calls) != 1 {
		t.Fatalf("exit %d, %d batch calls", res.code, len(calls))
	}
}

// AC-12 case 1 through dispatch: input already in the buffer when a prompt is
// about to be displayed never answers it; the run waits, and a wrong line cancels.
func TestVisibilityStaleInputNeverAnswersAPrompt(t *testing.T) { // AC-12 case 1
	three := []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, false), vsnap(2, "b", "PRIVATE", false, false),
		vsnap(3, "c", "PRIVATE", false, false)}
	t.Run("at the target prompt", func(t *testing.T) {
		r := startVisibility(t, visSetup{fake: true, snaps: three, batch: noBatch(t),
			onSelect: nil, prep: func(r *visRun) { r.in.feed("public\n") }}) // typed before the prompt
		r.waitPrompts(promptTarget, 1)
		time.Sleep(50 * time.Millisecond)
		select {
		case <-r.done:
			t.Fatal("the stale line answered the target prompt")
		default:
		}
		r.in.feed("neither\n")
		r.waitPrompts(promptTarget, 2)
		r.in.close()
		assertCancelled(t, r, r.wait())
	})
	t.Run("at the confirmation prompt", func(t *testing.T) {
		r := startVisibility(t, visSetup{fake: true, snaps: three, batch: noBatch(t), prep: func(r *visRun) {
			// Typed while the preview is written: after the preview write, before the discard.
			r.log.afterWrite = func(int) {
				if strings.Contains(r.log.text(), warnPublicTitle) && !strings.Contains(r.log.text(), "to confirm") {
					r.in.feed("3\n")
				}
			}
		}})
		r.ask(promptTarget, 1, "public\n")
		r.waitPrompts(confirmPublic3, 1)
		time.Sleep(50 * time.Millisecond)
		select {
		case <-r.done:
			t.Fatal("the stale 3 answered the confirmation")
		default:
		}
		r.in.feed("2\n") // a wrong line typed after the prompt
		assertCancelled(t, r, r.wait())
	})
	t.Run("a terminal without a discard still works", func(t *testing.T) {
		r := startVisibility(t, visSetup{fake: true, snaps: three, noDiscard: true, batch: func(batchCall) int { return ExitSuccess }})
		r.ask(promptTarget, 1, "public\n")
		r.ask(confirmPublic3, 1, "3\n")
		if res := r.wait(); res.code != ExitSuccess || len(r.batchCalls()) != 1 {
			t.Fatalf("exit %d", res.code)
		}
	})
}

// Plan §3.3: after interrupted or failed, ask is never entered again, so no
// second Read starts through the command path; the reader left blocked is not
// waited for (the run returns at once).
func TestVisibilityNoSecondReadAfterInterruptedOrFailed(t *testing.T) { // plan §3.3, QA-U4 carry-forward 3
	three := []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, false), vsnap(2, "b", "PRIVATE", false, false),
		vsnap(3, "c", "PRIVATE", false, false)}
	// settle gives a stray second reader time to show up, and feeds input that it
	// would take.
	settle := func(r *visRun) {
		r.in.feed("x\nx\nx\n")
		time.Sleep(100 * time.Millisecond)
	}
	t.Run("interrupted at the target prompt", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := startVisibility(t, visSetup{ctx: ctx, fake: true, snaps: three, batch: noBatch(t)})
		r.waitPrompts(promptTarget, 1)
		r.in.waitBlocked(t)
		cancel()
		assertCancelled(t, r, r.wait())
		settle(r)
		// One read was started (the one left pending); it took one byte, saw the
		// done context and stopped. No other read began.
		if reads, consumed, _ := r.in.stats(); reads != 1 || consumed != 1 {
			t.Fatalf("%d reads, %d bytes consumed after the interrupt, want 1 and 1", reads, consumed)
		}
	})
	t.Run("interrupted at the confirmation prompt", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := startVisibility(t, visSetup{ctx: ctx, fake: true, snaps: three, batch: noBatch(t)})
		r.ask(promptTarget, 1, "public\n")
		r.waitPrompts(confirmPublic3, 1)
		r.in.waitBlocked(t)
		cancel()
		assertCancelled(t, r, r.wait())
		settle(r)
		if reads, consumed, _ := r.in.stats(); reads != len("public\n")+1 || consumed != len("public\n")+1 {
			t.Fatalf("%d reads, %d consumed", reads, consumed)
		}
	})
	t.Run("a read error at the target prompt", func(t *testing.T) {
		r := startVisibility(t, visSetup{fake: true, snaps: three, batch: noBatch(t),
			prep: func(r *visRun) { r.in.readErr = errors.New("read failed") }})
		res := r.wait()
		assertTerminalFailure(t, r, res)
		settle(r)
		if reads, _, _ := r.in.stats(); reads != 1 {
			t.Fatalf("%d reads, want 1", reads)
		}
	})
	t.Run("a read error at the confirmation prompt", func(t *testing.T) {
		r := startVisibility(t, visSetup{fake: true, snaps: three, batch: noBatch(t), noClear: true,
			prep: func(r *visRun) { r.in.readErr = errors.New("read failed"); r.in.feed("public\n") }})
		res := r.wait()
		assertTerminalFailure(t, r, res)
		settle(r)
		if reads, _, _ := r.in.stats(); reads != len("public\n")+1 {
			t.Fatalf("%d reads, want %d", reads, len("public\n")+1)
		}
	})
	t.Run("a panic in the reader at either prompt", func(t *testing.T) {
		const value = "READER-PANIC-VALUE-0001"
		r := startVisibility(t, visSetup{fake: true, snaps: three, batch: noBatch(t), prep: func(r *visRun) { r.in.panicVal = value }})
		res := r.wait()
		assertTerminalFailure(t, r, res)
		if strings.Contains(res.stdout+res.stderr, value) || strings.Contains(res.stderr, "goroutine") {
			t.Fatalf("the panic value or a trace was shown:\n%s%s", res.stdout, res.stderr)
		}
	})
}

// assertTerminalFailure checks a prompt read failure: exit 1, the short message,
// nothing started, no cancel message.
func assertTerminalFailure(t *testing.T, r *visRun, res visResult) {
	t.Helper()
	want := "repops visibility: " + msgVisibilityTerminalFail + "\nrepops visibility: " + msgSelectTerminalTodo + "\n"
	if res.code != ExitFailure || res.stderr != want {
		t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
	}
	r.noRepositoryRequest()
	if n := len(r.batchCalls()); n != 0 {
		t.Fatalf("runBatch was called %d times", n)
	}
}

// QA-U4-4: a Terminal without input cannot reach the prompts in production (the
// terminal check refuses it first), and if it does, the prompt is not written
// before the failure.
func TestVisibilityNilInputFailsBeforeWritingAPrompt(t *testing.T) {
	r := startVisibility(t, visSetup{fake: true, snaps: pairF(), nilIn: true, batch: noBatch(t)})
	res := r.wait()
	assertTerminalFailure(t, r, res)
	if res.stdout != "" {
		t.Fatalf("stdout %q: a prompt was written without an input to read", res.stdout)
	}
}

// Plan §8: the prompt write, the preview write and the selection step through
// dispatch, with failing or crashing pieces.
func TestVisibilityWriteFailuresAndCrashesBeforeTheConfirmationAreExit1(t *testing.T) {
	deps := func() Deps {
		in := newFakeIn()
		t.Cleanup(in.close)
		return Deps{Repositories: &testfakes.Repository{}, GOOS: "windows",
			Terminal: Terminal{In: in, Out: io.Discard, InIsTerminal: func() bool { return true }, OutIsTerminal: func() bool { return true }}}
	}
	step := func(snaps []model.RepoSnapshot) func(context.Context, Deps, viewTestConfig, string, io.Writer, io.Writer) (selected, int, bool) {
		return func(context.Context, Deps, viewTestConfig, string, io.Writer, io.Writer) (selected, int, bool) {
			return selected{Session: sessionOf("tok"), Set: selectAllOf(t, snaps)}, ExitSuccess, true
		}
	}
	snaps := []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, false)}
	t.Run("the target prompt cannot be written", func(t *testing.T) {
		d := deps()
		var errOut lockedBuf
		cmd := visibilityCommand(d, visibilityTestConfig{selectStep: step(snaps), batch: func(context.Context, io.Writer, io.Writer, plan.Confirmed, batchConfig) int {
			t.Error("runBatch was called")
			return 99
		}})
		code := run(context.Background(), []string{"visibility"}, failWriter{}, &errOut, []command{cmd})
		if code != ExitFailure || !strings.Contains(errOut.String(), msgVisibilityTerminalFail) {
			t.Fatalf("exit %d, stderr %q", code, errOut.String())
		}
	})
	t.Run("a crash in the selection step", func(t *testing.T) {
		const value = "STEP-PANIC-VALUE-0001"
		var out, errOut lockedBuf
		cmd := visibilityCommand(deps(), visibilityTestConfig{selectStep: func(context.Context, Deps, viewTestConfig, string, io.Writer, io.Writer) (selected, int, bool) {
			panic(value)
		}})
		code := run(context.Background(), []string{"visibility"}, &out, &errOut, []command{cmd})
		if code != ExitFailure || errOut.String() != crashMessage+"\n" || out.String() != "" {
			t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
		}
	})
}

// A preview that cannot be written stops the run before the confirmation prompt
// (plan §3.5): exit 1, nothing read after the target, nothing started.
func TestVisibilityPreviewWriteFailureStopsTheRun(t *testing.T) {
	in := newFakeIn()
	t.Cleanup(in.close)
	in.feed("public\n")
	deps := Deps{Repositories: &testfakes.Repository{}, GOOS: "windows",
		Terminal: Terminal{In: in, Out: io.Discard, InIsTerminal: func() bool { return true }, OutIsTerminal: func() bool { return true }}}
	snaps := []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, false)}
	writes := 0
	out := writerFunc(func(p []byte) (int, error) {
		if writes++; writes >= 2 { // the target prompt works, the preview does not
			return 0, errors.New("write failed")
		}
		return len(p), nil
	})
	var errOut lockedBuf
	cmd := visibilityCommand(deps, visibilityTestConfig{
		selectStep: func(context.Context, Deps, viewTestConfig, string, io.Writer, io.Writer) (selected, int, bool) {
			return selected{Session: sessionOf("tok"), Set: selectAllOf(t, snaps)}, ExitSuccess, true
		},
		batch: func(context.Context, io.Writer, io.Writer, plan.Confirmed, batchConfig) int {
			t.Error("runBatch was called")
			return 99
		},
	})
	code := run(context.Background(), []string{"visibility"}, out, &errOut, []command{cmd})
	if code != ExitFailure || !strings.Contains(errOut.String(), msgVisibilityTerminalFail) {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	if _, consumed, _ := in.stats(); consumed != len("public\n") || writes != 2 {
		t.Fatalf("%d bytes read, %d writes", consumed, writes)
	}
}
