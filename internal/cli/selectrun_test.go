package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/selection"
)

// UC-03 slice 3: the completed runner (plan §6.2-§6.4, §10). Plan §8.2 rows
// AC-13 (V), AC-14 (in-process, latch races), AC-20, AC-28 (first-frame
// part). Every run goes through the harness watchdog.

// Restore sequences the renderer writes when the view closes (plan §6.3,
// AC-20): modifyOtherKeys reset, Kitty keyboard pop, alternate screen off,
// cursor on, bracketed paste off.
var restoreSequences = []string{"\x1b[>4m", "\x1b[<1u", "\x1b[?1049l", "\x1b[?25h", "\x1b[?2004l"}

const (
	altScreenOn  = "\x1b[?1049h"
	altScreenOff = "\x1b[?1049l"
)

// panicMsg makes the onUpdate hook panic; panicCmdMsg makes it return a
// panicking command.
type (
	panicMsg    struct{}
	panicCmdMsg struct{}
)

// sentinel is the panic value of every test panic; it must never surface.
const sentinel = "SENTINEL-c4f1e2"

// crashHooks installs the test panics: Update on panicMsg, a background
// command on panicCmdMsg, View once viewPanic is set, and a command returned
// with Enter when enterPanics is set (latch race (c)).
func crashHooks(viewPanic, enterPanics *atomic.Bool) func(*viewTestConfig) {
	return func(c *viewTestConfig) {
		c.onUpdate = func(msg tea.Msg) tea.Cmd {
			switch msg := msg.(type) {
			case panicMsg:
				panic(sentinel)
			case panicCmdMsg:
				return func() tea.Msg { panic(sentinel) }
			case tea.KeyPressMsg:
				if enterPanics != nil && enterPanics.Load() && msg.Code == tea.KeyEnter {
					return func() tea.Msg { panic(sentinel) }
				}
			}
			return nil
		}
		c.onView = func() {
			if viewPanic != nil && viewPanic.Load() {
				panic(sentinel)
			}
		}
	}
}

// waitOutput waits until the view output contains s (the renderer flushes
// on its own ticker).
func (r *viewRun) waitOutput(s string) {
	r.t.Helper()
	deadline := time.Now().Add(watchdogDeadline)
	for !bytes.Contains(r.out.bytes(), []byte(s)) {
		if time.Now().After(deadline) {
			r.t.Fatalf("output never contained %q", s)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func assertNoSet(t *testing.T, res viewResult, want viewEnding) {
	t.Helper()
	if res.ending != want {
		t.Fatalf("ending %v, want %v (err %v)", res.ending, want, res.err)
	}
	if res.set.Len() != 0 {
		t.Fatalf("ending %v handed off %d items, want none", res.ending, res.set.Len())
	}
}

// AC-13 (V part): Esc clears an active filter first and cancels when the
// filter is empty; Esc then Enter back to back is a cancel (latch).
func TestViewEscCancels(t *testing.T) {
	t.Run("esc twice with a filter", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(keySpace)
		r.send(typed("a")...)
		r.send(keyEsc)
		if s := r.probe(); s.filter != "" || s.ending != endingPending {
			t.Fatalf("first Esc: filter %q, ending %v", s.filter, s.ending)
		}
		r.send(keyEsc)
		assertNoSet(t, r.wait(), endingCancel)
	})
	t.Run("esc then enter back to back", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(keySpace)
		r.send(keyEsc, keyEnter)
		assertNoSet(t, r.wait(), endingCancel)
	})
}

// selectAll3 selects the three fixture entries (AC-14: "3 selected").
var selectAll3 = []tea.Msg{keySpace, keyDown, keySpace, keyDown, keySpace}

// AC-14 (in-process): Ctrl+C cancels in the three states, and the latch
// race (a) of plan §6.2: Ctrl+C then Enter with 2 selected, as messages
// back to back and as raw bytes in one pipe write.
func TestViewCtrlCCancels(t *testing.T) {
	for name, before := range map[string][]tea.Msg{
		"empty filter":            selectAll3,
		"active filter":           append(slices.Clone(selectAll3), typed("a")...),
		"after the empty message": {keyEnter},
	} {
		t.Run(name, func(t *testing.T) {
			r := startView(t, viewF3(), 80, 24)
			r.send(before...)
			s := r.probe()
			if name == "after the empty message" {
				if !s.emptyMsg {
					t.Fatal("the empty-selection message is not shown")
				}
			} else if s.counts.Selected != 3 {
				t.Fatalf("%d selected, want 3 (AC-14)", s.counts.Selected)
			}
			r.send(keyCtrlC)
			assertNoSet(t, r.wait(), endingCancel)
		})
	}
	t.Run("ctrl+c then enter back to back", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(keySpace, keyDown, keySpace)
		r.send(keyCtrlC, keyEnter)
		assertNoSet(t, r.wait(), endingCancel)
	})
	t.Run("raw ctrl+c and enter in one write", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(keySpace, keyDown, keySpace)
		if s := r.probe(); s.counts.Selected != 2 {
			t.Fatalf("%d selected, want 2", s.counts.Selected)
		}
		r.write("\x03\r")
		assertNoSet(t, r.wait(), endingCancel)
	})
}

// AC-14 (in-process signal paths, plan §6.2): every signal cancels the run
// context the runner received, which is exactly what SignalContext does;
// after the first display that is a cancel. The library's own paths
// (InterruptMsg, a QuitMsg the model did not send) are cancels too.
func TestViewSignalPaths(t *testing.T) {
	t.Run("run context cancelled after the first display", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := startViewCtx(t, ctx, viewF3(), 80, 24)
		r.send(selectAll3...)
		if s := r.probe(); s.counts.Selected != 3 {
			t.Fatalf("%d selected, want 3 (AC-14)", s.counts.Selected)
		}
		cancel()
		assertNoSet(t, r.wait(), endingCancel)
	})
	for name, msg := range map[string]tea.Msg{"InterruptMsg": tea.InterruptMsg{}, "foreign QuitMsg": tea.QuitMsg{}} {
		t.Run(name, func(t *testing.T) {
			r := startView(t, viewF3(), 80, 24)
			r.send(selectAll3...)
			if s := r.probe(); s.counts.Selected != 3 {
				t.Fatalf("%d selected, want 3 (AC-14)", s.counts.Selected)
			}
			r.send(msg)
			assertNoSet(t, r.wait(), endingCancel)
		})
	}
	// S-4 "after continue": a signal that arrives after the model latched
	// continue, before Run returns, still yields the set.
	t.Run("signal after continue", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := startViewWith(t, viewF3(), 80, 24, viewSetup{ctx: ctx, cfg: func(c *viewTestConfig) {
			next := c.filter
			c.filter = func(m tea.Model, msg tea.Msg) tea.Msg {
				if _, ok := msg.(tea.QuitMsg); ok && m.(*selectModel).ending == endingContinue {
					cancel()
				}
				return next(m, msg)
			}
		}})
		r.send(keySpace, keyEnter)
		res := r.wait()
		if ctx.Err() == nil {
			t.Fatal("the run context was not cancelled")
		}
		if res.ending != endingContinue || res.set.Len() != 1 || res.set.Items()[0].ID != 301 {
			t.Fatalf("ending %v, set %d, want continue with Alpha", res.ending, res.set.Len())
		}
	})
}

// AC-28 (first-frame part), A-1, A-13, QA-P3-22: a cancellation of the run
// context before the first View call made with the context alive is an
// interrupt before the view started, not a cancel. The library calls View
// right after Init even when the context was cancelled during Init.
func TestViewInterruptBeforeFirstDisplay(t *testing.T) {
	t.Run("cancelled during Init", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		views := 0
		r := startViewWith(t, viewF3(), 80, 24, viewSetup{ctx: ctx, noSizeWait: true, cfg: func(c *viewTestConfig) {
			c.onInit = cancel // the signal arrives while Init runs
			c.onView = func() { views++ }
		}})
		assertNoSet(t, r.wait(), endingNotStarted)
		if views == 0 {
			t.Fatal("View was never called: the case under test did not happen")
		}
	})
	t.Run("cancelled before the runner started", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		r := startViewWith(t, viewF3(), 80, 24, viewSetup{ctx: ctx, noSizeWait: true})
		assertNoSet(t, r.wait(), endingNotStarted)
	})
}

// failingWriter fails every write (a terminal output error).
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// AC-14 (in-process): a reader error, input EOF and a writer failure end
// as a terminal I/O error with no set, never as a cancel or a continue. The
// EOF cases inject InIsTerminal = true (as the harness always does): the
// wrapper is decided on the input value, not on that predicate (QA-P3-25),
// otherwise these runs would hang until the watchdog fails them.
func TestViewTerminalErrors(t *testing.T) {
	t.Run("reader error", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(keySpace)
		r.probe()
		r.in.(*io.PipeWriter).CloseWithError(errors.New("read failed"))
		res := r.wait()
		assertNoSet(t, res, endingError)
		if res.err == nil {
			t.Fatal("no error reported")
		}
	})
	t.Run("input EOF on an io.Pipe", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(keySpace)
		r.probe()
		r.in.Close()
		res := r.wait()
		assertNoSet(t, res, endingError)
		if !errors.Is(res.err, errInputClosed) {
			t.Fatalf("err %v, want errInputClosed", res.err)
		}
	})
	t.Run("input EOF on an os.Pipe file", func(t *testing.T) {
		pr, pw, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		r := startViewWith(t, viewF3(), 80, 24, viewSetup{in: pr, inW: pw})
		r.send(keySpace)
		r.probe()
		pw.Close()
		res := r.wait()
		assertNoSet(t, res, endingError)
		if !errors.Is(res.err, errInputClosed) {
			t.Fatalf("err %v, want errInputClosed", res.err)
		}
	})
	for name, end := range map[string][]tea.Msg{
		"writer failure, then esc":   {keyEsc},
		"writer failure, then enter": {keySpace, keyEnter},
	} {
		t.Run(name, func(t *testing.T) {
			r := startViewWith(t, viewF3(), 80, 24, viewSetup{out: func(*recorder) io.Writer { return failingWriter{} }})
			r.probe()
			time.Sleep(50 * time.Millisecond) // a few frames fail to be written
			r.send(end...)
			res := r.wait()
			assertNoSet(t, res, endingError)
			if res.err == nil {
				t.Fatal("no error reported")
			}
		})
	}
}

// AC-14 latch race (c), AC-21 (in-process part), plan §6.3: a panic in
// Update, in View or in a background command, also after a latched
// continue, ends as a crash with no set; the panic value is not reported.
// With TEA_DEBUG=true in the environment no file appears in the working
// directory (the library's catcher is disabled).
func TestViewCrash(t *testing.T) {
	for _, c := range []struct {
		name string
		act  func(r *viewRun, viewPanic, enterPanics *atomic.Bool)
	}{
		{"panic in Update", func(r *viewRun, _, _ *atomic.Bool) { r.send(keySpace, panicMsg{}) }},
		{"panic in View", func(r *viewRun, viewPanic, _ *atomic.Bool) {
			viewPanic.Store(true)
			r.send(keySpace)
		}},
		{"panic in a background command", func(r *viewRun, _, _ *atomic.Bool) { r.send(keySpace, panicCmdMsg{}) }},
		{"panic in a command after continue", func(r *viewRun, _, enterPanics *atomic.Bool) {
			enterPanics.Store(true)
			r.send(keySpace, keyEnter)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("TEA_DEBUG", "true")
			var viewPanic, enterPanics atomic.Bool
			r := startViewWith(t, viewF3(), 80, 24, viewSetup{cfg: crashHooks(&viewPanic, &enterPanics)})
			r.waitOutput(altScreenOn)
			c.act(r, &viewPanic, &enterPanics)
			res := r.wait()
			assertNoSet(t, res, endingCrash)
			if res.err != nil {
				t.Fatalf("a crash reports no error value, got %v", res.err)
			}
			if bytes.Contains(r.out.bytes(), []byte(sentinel)) {
				t.Fatal("the panic value reached the view output")
			}
			if files, _ := os.ReadDir(dir); len(files) != 0 {
				t.Fatalf("%d files created in the working directory", len(files))
			}
		})
	}
}

// orderedLog records the view output and the DiscardInput calls in one
// order (plan §8.1, "ordered recorder").
type orderedLog struct {
	mu      sync.Mutex
	entries []logEntry
}

type logEntry struct {
	discard bool
	b       []byte
}

func (l *orderedLog) discard() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, logEntry{discard: true})
}

func (l *orderedLog) writer(rec *recorder) io.Writer { return logWriter{l: l, rec: rec} }

type logWriter struct {
	l   *orderedLog
	rec *recorder
}

func (w logWriter) Write(p []byte) (int, error) {
	w.l.mu.Lock()
	w.l.entries = append(w.l.entries, logEntry{b: bytes.Clone(p)})
	w.l.mu.Unlock()
	return w.rec.Write(p)
}

func (l *orderedLog) snapshot() []logEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.entries)
}

// AC-20, S-10, S-11: for every ending, the input is discarded before the
// program starts and again only after the terminal was restored; the
// alternate screen, cursor, bracketed paste, modifyOtherKeys and Kitty
// keyboard resets are written after the last frame; nothing outside the
// escape allowlist (no mouse mode) is ever written.
func TestViewRestoreOrder(t *testing.T) {
	for _, c := range []struct {
		name string
		want viewEnding
		act  func(r *viewRun, cancel context.CancelFunc, viewPanic *atomic.Bool)
	}{
		{"continue", endingContinue, func(r *viewRun, _ context.CancelFunc, _ *atomic.Bool) { r.send(keySpace, keyEnter) }},
		{"esc", endingCancel, func(r *viewRun, _ context.CancelFunc, _ *atomic.Bool) { r.send(keyEsc) }},
		{"ctrl+c", endingCancel, func(r *viewRun, _ context.CancelFunc, _ *atomic.Bool) { r.send(keyCtrlC) }},
		{"run context cancelled", endingCancel, func(_ *viewRun, cancel context.CancelFunc, _ *atomic.Bool) { cancel() }},
		{"InterruptMsg", endingCancel, func(r *viewRun, _ context.CancelFunc, _ *atomic.Bool) { r.send(tea.InterruptMsg{}) }},
		{"foreign QuitMsg", endingCancel, func(r *viewRun, _ context.CancelFunc, _ *atomic.Bool) { r.send(tea.QuitMsg{}) }},
		{"panic in Update", endingCrash, func(r *viewRun, _ context.CancelFunc, _ *atomic.Bool) { r.send(panicMsg{}) }},
		{"panic in View", endingCrash, func(r *viewRun, _ context.CancelFunc, viewPanic *atomic.Bool) {
			viewPanic.Store(true)
			r.send(keySpace)
		}},
		{"panic in a background command", endingCrash, func(r *viewRun, _ context.CancelFunc, _ *atomic.Bool) { r.send(panicCmdMsg{}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			log := &orderedLog{}
			var viewPanic atomic.Bool
			r := startViewWith(t, viewF3(), 80, 24, viewSetup{
				ctx: ctx, out: log.writer, discard: log.discard, cfg: crashHooks(&viewPanic, nil),
			})
			r.waitOutput(altScreenOn)
			c.act(r, cancel, &viewPanic)
			if res := r.wait(); res.ending != c.want {
				t.Fatalf("ending %v, want %v", res.ending, c.want)
			}
			entries := log.snapshot()
			discards := 0
			for _, e := range entries {
				if e.discard {
					discards++
				}
			}
			if discards != 2 || !entries[0].discard || !entries[len(entries)-1].discard {
				t.Fatalf("DiscardInput calls: %d, first %v, last %v; want exactly one before and one after the view",
					discards, entries[0].discard, entries[len(entries)-1].discard)
			}
			out := r.out.bytes()
			checkStream(t, out)
			lastOn := bytes.LastIndex(out, []byte(altScreenOn))
			for _, seq := range restoreSequences {
				if i := bytes.LastIndex(out, []byte(seq)); i < lastOn {
					t.Errorf("restore sequence %q missing after the last frame", seq)
				}
			}
			// The restore is the end of the output: nothing but cursor
			// positioning follows the alternate-screen reset.
			tail := out[bytes.LastIndex(out, []byte(altScreenOff)):]
			if strings.Contains(strings.TrimPrefix(string(tail), altScreenOff), altScreenOn) {
				t.Fatal("the alternate screen was entered again after the restore")
			}
		})
	}
}

// Plan §6.3 (QA-P3-04), AC-15 (runner part): TEA_TRACE and TEA_DEBUG are
// removed from the process before the program is created, so no trace file
// is written; the environment handed to the program has no TEA_ key and no
// UV_DEBUG. t.Setenv restores the original values.
func TestViewEnvironmentScrubbed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TEA_TRACE", filepath.Join(dir, "trace.log"))
	t.Setenv("TEA_DEBUG", "true")
	t.Setenv("UV_DEBUG", filepath.Join(dir, "uv.log"))
	t.Setenv("TEA_OTHER", "1")
	var env atomic.Pointer[[]string]
	r := startViewWith(t, viewF3(), 80, 24, viewSetup{cfg: func(c *viewTestConfig) {
		next := c.filter
		c.filter = func(m tea.Model, msg tea.Msg) tea.Msg {
			if e, ok := msg.(tea.EnvMsg); ok {
				s := []string(e)
				env.Store(&s)
			}
			return next(m, msg)
		}
	}})
	r.eventually("environment delivered", func(viewState) bool { return env.Load() != nil })
	r.send(keySpace)
	r.probe()
	r.send(keyEsc)
	r.wait()
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("%d files created (TEA_TRACE or UV_DEBUG)", len(files))
	}
	for _, k := range []string{"TEA_TRACE", "TEA_DEBUG"} {
		if _, ok := os.LookupEnv(k); ok {
			t.Errorf("%s is still set in the process", k)
		}
	}
	for _, kv := range *env.Load() {
		k, _, _ := strings.Cut(kv, "=")
		if u := strings.ToUpper(k); strings.HasPrefix(u, "TEA_") || u == "UV_DEBUG" {
			t.Errorf("%s handed to the program", k)
		}
	}
}

func TestScrubbedEnviron(t *testing.T) {
	in := []string{"TEA_TRACE=a", "tea_debug=b", "Tea_Other=c", "UV_DEBUG=d", "uv_debug=e",
		"PATH=p", "=C:=C:\\x", "TEAPOT=1", "UV_DEBUGGER=1", "MY_TEA_X=1"}
	want := []string{"PATH=p", "=C:=C:\\x", "TEAPOT=1", "UV_DEBUGGER=1", "MY_TEA_X=1"}
	if got := scrubbedEnviron(in); !slices.Equal(got, want) {
		t.Fatalf("scrubbedEnviron = %q, want %q", got, want)
	}
}

// Plan §6.2 ending table, first match wins (A-2).
func TestClassifyRun(t *testing.T) {
	sel, err := selection.New(viewF3())
	if err != nil {
		t.Fatal(err)
	}
	sel.Toggle()
	set, _ := sel.Continue()
	live := context.Background()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	ioErr := errors.New("read failed")
	for _, c := range []struct {
		name               string
		ctx                context.Context
		crashed, displayed bool
		latched            viewEnding
		err                error
		want               viewEnding
	}{
		{"crash after continue", live, true, true, endingContinue, errViewCrashed, endingCrash},
		{"crash beats a signal before the first display", cancelled, true, false, endingPending, nil, endingCrash},
		{"crash without a Run error (command panic)", live, true, true, endingPending, nil, endingCrash},
		{"signal before the first display", cancelled, false, false, endingPending, tea.ErrProgramKilled, endingNotStarted},
		{"signal after the first display", cancelled, false, true, endingPending, tea.ErrProgramKilled, endingCancel},
		{"signal after continue", cancelled, false, true, endingContinue, tea.ErrProgramKilled, endingContinue},
		{"I/O error", live, false, true, endingPending, ioErr, endingError},
		{"I/O error after continue", live, false, true, endingContinue, ioErr, endingError},
		{"I/O error before the first display", live, false, false, endingPending, ioErr, endingError},
		{"continue", live, false, true, endingContinue, nil, endingContinue},
		{"cancel", live, false, true, endingCancel, nil, endingCancel},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := &runState{ctx: c.ctx}
			st.crashed.Store(c.crashed)
			st.displayed.Store(c.displayed)
			m := &selectModel{ending: c.latched}
			if c.latched == endingContinue {
				m.set = set
			}
			res := classifyRun(c.ctx, st, m, c.err)
			if res.ending != c.want {
				t.Fatalf("ending = %v, want %v", res.ending, c.want)
			}
			if (res.set.Len() > 0) != (c.want == endingContinue) {
				t.Fatalf("set has %d items for ending %v", res.set.Len(), res.ending)
			}
		})
	}
}

// Plan §6.3: safeCmd passes results through, turns a panic into the crash
// flag and a crashMsg without the value, and leaves nil as nil.
func TestSafeCmd(t *testing.T) {
	st := &runState{ctx: context.Background()}
	if st.safeCmd(nil) != nil {
		t.Fatal("safeCmd(nil) is not nil")
	}
	if msg := st.safeCmd(tea.Quit)(); msg != (tea.QuitMsg{}) || st.crashed.Load() {
		t.Fatalf("tea.Quit through safeCmd = %#v, crashed %v", msg, st.crashed.Load())
	}
	msg := st.safeCmd(func() tea.Msg { panic(sentinel) })()
	if msg != (crashMsg{}) || !st.crashed.Load() {
		t.Fatalf("panicking command = %#v, crashed %v", msg, st.crashed.Load())
	}
}

// QA-V54, QA-P3-23, plan §6.2 step 4: the value the runner passes to
// tea.WithInput for OSTerminal's input, when that input is a terminal, is
// os.Stdin itself. The descriptor predicate reports os.Stdin as a terminal
// (under "go test" it is not one); the input hook records the runner's
// choice and substitutes a pipe so the test never reads the real stdin. The
// view is then ended through that pipe, so a runner that ignored the hook's
// result would not end and the watchdog would fail the test.
func TestRunnerPassesStdinItself(t *testing.T) {
	pr, pw := io.Pipe()
	var chosen io.Reader
	r := startViewWith(t, viewF3(), 80, 24, viewSetup{
		in: OSTerminal().In, inW: pw, keepIn: true,
		cfg: func(c *viewTestConfig) {
			c.isTerminal = func(fd uintptr) bool { return fd == os.Stdin.Fd() }
			c.input = func(in io.Reader) io.Reader {
				chosen = in
				return pr
			}
		},
	})
	t.Cleanup(func() { pr.Close() })
	if chosen != io.Reader(os.Stdin) {
		t.Fatalf("the runner passed %T to tea.WithInput, want os.Stdin itself", chosen)
	}
	go func() { _, _ = pw.Write([]byte("\x03")) }()
	if res := r.wait(); res.ending != endingCancel {
		t.Fatalf("ending %v, want cancel through the substituted input", res.ending)
	}
}

// QA-V55: once the crash flag is set, it stays set, and every later
// message (key, paste, resize) only quits again.
func TestModelCrashIsLatched(t *testing.T) {
	sel, err := selection.New(viewF3())
	if err != nil {
		t.Fatal(err)
	}
	m := newSelectModel(sel, utcMinus3)
	m.run = &runState{ctx: context.Background()}
	isQuit := func(cmd tea.Cmd) bool {
		if cmd == nil {
			return false
		}
		_, ok := cmd().(tea.QuitMsg)
		return ok
	}
	if _, cmd := m.Update(crashMsg{}); !isQuit(cmd) || !m.run.crashed.Load() {
		t.Fatal("crashMsg did not set the flag and quit")
	}
	for _, msg := range []tea.Msg{keySpace, keyEnter, keyEsc, tea.PasteMsg{Content: "x"}, tea.WindowSizeMsg{Width: 40, Height: 8}} {
		if _, cmd := m.Update(msg); !isQuit(cmd) {
			t.Fatalf("%T after the crash did not return tea.Quit", msg)
		}
		if !m.run.crashed.Load() {
			t.Fatalf("%T after the crash cleared the crash flag", msg)
		}
	}
	if m.ending != endingPending || m.sel.Counts().Selected != 0 || m.sel.Filter() != "" {
		t.Fatalf("state changed after the crash: ending %v, selected %d, filter %q",
			m.ending, m.sel.Counts().Selected, m.sel.Filter())
	}
}
