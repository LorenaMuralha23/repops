package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/selection"
)

// In-repo program harness (UC-03 plan §8.1, D-3). It runs the production
// runner runView with a pipe as input, a recorder as output and a fixed
// window size, and can write raw bytes, send messages, probe the model state
// between messages and wait for the ending. Every run is bounded by a
// watchdog (plan §6.2): when the runner has not returned by the deadline,
// the watchdog goroutine records the timeout and kills the program; the
// test goroutine reports the failure once runView has returned. The
// watchdog never cancels the run context, which would look like a signal.

// watchdogDeadline bounds every view run.
const watchdogDeadline = 5 * time.Second

// Keys as the terminal reader reports them.
var (
	keySpace      = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	keyShiftSpace = tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModShift, Text: " "}
	keyEnter      = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyKpEnter    = tea.KeyPressMsg{Code: tea.KeyKpEnter}
	keyEsc        = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyUp         = tea.KeyPressMsg{Code: tea.KeyUp}
	keyDown       = tea.KeyPressMsg{Code: tea.KeyDown}
	keyPgUp       = tea.KeyPressMsg{Code: tea.KeyPgUp}
	keyPgDown     = tea.KeyPressMsg{Code: tea.KeyPgDown}
	keyHome       = tea.KeyPressMsg{Code: tea.KeyHome}
	keyEnd        = tea.KeyPressMsg{Code: tea.KeyEnd}
	keyBackspace  = tea.KeyPressMsg{Code: tea.KeyBackspace}
	keyCtrlC      = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	keyCtrlU      = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	keyCtrlA      = tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}
	keyCtrlB      = tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl}
	keyTab        = tea.KeyPressMsg{Code: tea.KeyTab}
	keyF1         = tea.KeyPressMsg{Code: tea.KeyF1}
	keyInsert     = tea.KeyPressMsg{Code: tea.KeyInsert}
	keyDelete     = tea.KeyPressMsg{Code: tea.KeyDelete}
	keyAltA       = tea.KeyPressMsg{Code: 'a', Mod: tea.ModAlt}
)

// typed returns the key presses for typing s (one rune each).
func typed(s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return out
}

// viewState is the model state observed between two messages.
type viewState struct {
	view     string   // the rendered content (model View)
	visible  []string // raw names of the visible entries, display order
	selected []string // raw names of the selected entries, display order
	cursor   string   // raw name under the cursor, "" when nothing is visible
	filter   string
	counts   selection.Counts
	emptyMsg bool
	ending   viewEnding
	width    int
	height   int
}

func stateOf(m *selectModel) viewState {
	s := viewState{
		view: m.render(), filter: m.sel.Filter(), counts: m.sel.Counts(),
		emptyMsg: m.emptyMsg, ending: m.ending, width: m.width, height: m.height,
	}
	vis := m.sel.Visible()
	for _, i := range vis {
		s.visible = append(s.visible, m.sel.Entry(i).Name)
	}
	if c := m.sel.Cursor(); c >= 0 {
		s.cursor = m.sel.Entry(vis[c]).Name
	}
	for i := 0; i < m.sel.Counts().Total; i++ {
		if m.sel.IsSelected(i) {
			s.selected = append(s.selected, m.sel.Entry(i).Name)
		}
	}
	return s
}

// probeMsg asks the harness filter for the model state; it is consumed by
// the filter and never reaches Update.
type probeMsg struct{ reply chan viewState }

// recorder is a concurrency-safe output buffer (the virtual terminal).
type recorder struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (r *recorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.Write(p)
}

func (r *recorder) bytes() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return bytes.Clone(r.buf.Bytes())
}

type viewRun struct {
	t        *testing.T
	p        *tea.Program
	in       io.WriteCloser
	out      *recorder
	done     chan struct{}
	result   viewResult
	timedOut atomic.Bool
}

// startView runs runView over entries in a w x h virtual terminal.
func startView(t *testing.T, entries []model.RepoSnapshot, w, h int) *viewRun {
	t.Helper()
	return startViewCtx(t, context.Background(), entries, w, h)
}

func startViewCtx(t *testing.T, ctx context.Context, entries []model.RepoSnapshot, w, h int) *viewRun {
	t.Helper()
	return startViewWith(t, entries, w, h, viewSetup{ctx: ctx})
}

// viewSetup adapts one harness run (slice 3). The zero value is the
// slice-2 harness: background context, io.Pipe input, recorder output,
// no-op discard, and a wait for the initial window size.
type viewSetup struct {
	ctx context.Context
	// in replaces the io.Pipe input; write and r.in then use inW.
	in  io.Reader
	inW io.WriteCloser
	// out wraps the recorder (the ordered log, a failing writer).
	out func(*recorder) io.Writer
	// discard is the terminal's DiscardInput.
	discard func()
	// cfg adds test hooks to the runner config.
	cfg func(*viewTestConfig)
	// keepIn leaves in open at cleanup (os.Stdin).
	keepIn bool
	// noSizeWait skips the wait for the initial size (the view may end
	// before it is displayed).
	noSizeWait bool
	// term is the TERM the run sees; "" means unset (pinTerm).
	term string
}

// pinTerm makes a view run independent of the shell (QA-V63): the renderer
// picks some sequences from TERM, so every run sets it explicitly. ""
// means unset, the default of PowerShell, cmd and Windows Terminal.
// t.Setenv restores the original value after the test.
func pinTerm(t *testing.T, term string) {
	t.Helper()
	t.Setenv("TERM", term)
	if term == "" {
		os.Unsetenv("TERM")
	}
}

// termMatrix is the TERM values the stream checks run under (QA-V63).
var termMatrix = []string{"", "xterm-256color", "xterm", "kitty", "wezterm", "alacritty",
	"linux", "screen", "tmux-256color", "vt100", "dumb", "rxvt-unicode"}

func startViewWith(t *testing.T, entries []model.RepoSnapshot, w, h int, su viewSetup) *viewRun {
	t.Helper()
	pinTerm(t, su.term)
	sel, err := selection.New(entries)
	if err != nil {
		t.Fatalf("selection.New: %v", err)
	}
	ctx := su.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	var in io.Reader
	var inW io.WriteCloser
	if su.in != nil {
		in, inW = su.in, su.inW
	} else {
		pr, pw := io.Pipe()
		in, inW = pr, pw
	}
	r := &viewRun{t: t, in: inW, out: &recorder{}, done: make(chan struct{})}
	var out io.Writer = r.out
	if su.out != nil {
		out = su.out(r.out)
	}
	discard := su.discard
	if discard == nil {
		discard = func() {}
	}
	started := make(chan *tea.Program, 1)
	cfg := viewTestConfig{
		sized: true, width: w, height: h,
		filter: func(m tea.Model, msg tea.Msg) tea.Msg {
			if pm, ok := msg.(probeMsg); ok {
				pm.reply <- stateOf(m.(*selectModel))
				return nil
			}
			return msg
		},
		started: func(p *tea.Program) { started <- p },
	}
	if su.cfg != nil {
		su.cfg(&cfg)
	}
	vt := Terminal{
		In: in, Out: out,
		InIsTerminal:  func() bool { return true },
		OutIsTerminal: func() bool { return true },
		DiscardInput:  discard,
	}
	go func() {
		defer close(r.done)
		r.result = runView(ctx, vt, sel, utcMinus3, cfg)
	}()
	r.p = <-started
	go func() { // watchdog
		select {
		case <-r.done:
		case <-time.After(watchdogDeadline):
			r.timedOut.Store(true)
			r.p.Kill()
		}
	}()
	t.Cleanup(func() {
		select {
		case <-r.done:
		default:
			r.p.Kill()
			<-r.done
		}
		inW.Close()
		if c, ok := in.(io.Closer); ok && !su.keepIn {
			c.Close()
		}
	})
	if !su.noSizeWait {
		// The library delivers the initial size from a goroutine; tests start
		// from a sized view.
		r.eventually("initial window size", func(s viewState) bool { return s.width == w && s.height == h })
	}
	return r
}

// send delivers messages in order through the program's event loop.
func (r *viewRun) send(msgs ...tea.Msg) {
	for _, m := range msgs {
		r.p.Send(m)
	}
}

// write writes raw bytes to the view's input in one write.
func (r *viewRun) write(b string) {
	r.t.Helper()
	if _, err := r.in.Write([]byte(b)); err != nil {
		r.t.Fatalf("writing input: %v", err)
	}
}

// probe returns the state after every message sent before it was processed.
func (r *viewRun) probe() viewState {
	r.t.Helper()
	reply := make(chan viewState, 1)
	go r.p.Send(probeMsg{reply: reply})
	select {
	case s := <-reply:
		return s
	case <-r.done:
		r.t.Fatal("probe: the view ended")
	case <-time.After(watchdogDeadline):
		r.t.Fatal("probe timed out")
	}
	return viewState{}
}

// eventually re-probes until cond holds (raw input is parsed asynchronously).
func (r *viewRun) eventually(what string, cond func(viewState) bool) viewState {
	r.t.Helper()
	deadline := time.Now().Add(watchdogDeadline)
	for {
		s := r.probe()
		if cond(s) {
			return s
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("never: %s\n--- view ---\n%s", what, s.view)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// wait waits for runView to return and fails the test if the watchdog fired.
func (r *viewRun) wait() viewResult {
	r.t.Helper()
	<-r.done
	if r.timedOut.Load() {
		r.t.Fatalf("the view did not end within %v (watchdog killed it)", watchdogDeadline)
	}
	return r.result
}

// stillOpen asserts the view has not ended.
func (r *viewRun) stillOpen() {
	r.t.Helper()
	select {
	case <-r.done:
		r.t.Fatalf("the view ended (%v), want it open", r.result.ending)
	default:
	}
}
