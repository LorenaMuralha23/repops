package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// CLI end-to-end harness for "repops select" (UC-03 plan §8.1 "CLI
// end-to-end", slice 4). It enters through the dispatcher (run) with the
// production command table, in which the select command is rebuilt with
// runner test hooks (fixed window size, state probe, program handle), plus
// the fake caller of plan §7.1. Fakes only at the ports; the terminal is
// injected: a pipe as input, a recorder as the view output, both reported
// as terminals unless a test says otherwise. View output, stdout, stderr
// and DiscardInput calls go to one ordered log (plan §8.1). Every run is
// bounded by the watchdog of the program harness.

// streamLog is the ordered recorder of one CLI run.
type streamLog struct {
	mu      sync.Mutex
	entries []streamEntry
}

type streamEntry struct {
	stream string // "view", "stdout", "stderr" or "discard"
	b      []byte
}

func (l *streamLog) add(stream string, p []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, streamEntry{stream: stream, b: bytes.Clone(p)})
}

func (l *streamLog) writer(stream string) io.Writer { return streamWriter{l: l, stream: stream} }

type streamWriter struct {
	l      *streamLog
	stream string
}

func (w streamWriter) Write(p []byte) (int, error) {
	w.l.add(w.stream, p)
	return len(p), nil
}

// text returns everything written to stream.
func (l *streamLog) text(stream string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var b strings.Builder
	for _, e := range l.entries {
		if e.stream == stream {
			b.Write(e.b)
		}
	}
	return b.String()
}

func (l *streamLog) count(stream string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, e := range l.entries {
		if e.stream == stream {
			n++
		}
	}
	return n
}

// countingReader counts reads of the view input (AC-18: no input is read
// without a terminal).
type countingReader struct {
	r     io.Reader
	reads *atomic.Int32
}

func (c countingReader) Read(p []byte) (int, error) {
	c.reads.Add(1)
	return c.r.Read(p)
}

// selectCaller is the fake caller of plan §7.1 (AC-03, AC-09, AC-11, AC-13):
// a test command that calls the shared selection step through the
// dispatcher and records what it receives.
type selectCaller struct {
	calls int
	got   selected
	code  int
	ok    bool
}

const fakeSelectName = "fake-select"

func (f *selectCaller) command(deps Deps, cfg viewTestConfig) command {
	return command{name: fakeSelectName, summary: "test-only fake caller", help: "test-only\n",
		run: func(ctx context.Context, stdout, stderr io.Writer) int {
			r, code, ok := selectRepositories(ctx, deps, cfg, fakeSelectName, stdout, stderr)
			f.calls++
			f.got, f.code, f.ok = r, code, ok
			return code
		}}
}

// selectSetup adapts one CLI run. The zero value: background context,
// 80x24, stdin and stdout reported as terminals, no extra hook.
type selectSetup struct {
	ctx                 context.Context
	w, h                int
	noInTerm, noOutTerm bool
	cfg                 func(*viewTestConfig)
	term                string // TERM for the run; "" means unset (pinTerm)
}

type cliRun struct {
	t        *testing.T
	gw       *testfakes.Gateway
	store    *testfakes.Store
	caller   *selectCaller
	log      *streamLog
	view     *recorder
	in       *io.PipeWriter
	reads    atomic.Int32
	prog     atomic.Pointer[tea.Program]
	started  chan struct{}
	done     chan struct{}
	code     int
	timedOut atomic.Bool
	// callsAtDisplay is len(gw.Calls) when the view was first displayed.
	callsAtDisplay int
}

// startSelect runs args through the dispatcher in the background.
func startSelect(t *testing.T, store *testfakes.Store, gw *testfakes.Gateway, su selectSetup, args ...string) *cliRun {
	t.Helper()
	pinTerm(t, su.term)
	w, h := su.w, su.h
	if w == 0 {
		w, h = 80, 24
	}
	ctx := su.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	r := &cliRun{t: t, gw: gw, store: store, caller: &selectCaller{}, log: &streamLog{}, view: &recorder{},
		started: make(chan struct{}), done: make(chan struct{}), callsAtDisplay: -1}
	pr, pw := io.Pipe()
	r.in = pw
	var startOnce sync.Once
	cfg := viewTestConfig{
		sized: true, width: w, height: h,
		filter: func(m tea.Model, msg tea.Msg) tea.Msg {
			if pm, ok := msg.(probeMsg); ok {
				pm.reply <- stateOf(m.(*selectModel))
				return nil
			}
			return msg
		},
		started: func(p *tea.Program) {
			r.prog.Store(p)
			startOnce.Do(func() { close(r.started) })
		},
	}
	if su.cfg != nil {
		su.cfg(&cfg)
	}
	viewOut := io.MultiWriter(r.view, r.log.writer("view"))
	deps := Deps{
		Store: store, Gateway: gw, GOOS: "windows", Location: utcMinus3,
		Terminal: Terminal{
			In:            countingReader{r: pr, reads: &r.reads},
			Out:           viewOut,
			InIsTerminal:  func() bool { return !su.noInTerm },
			OutIsTerminal: func() bool { return !su.noOutTerm },
			DiscardInput:  func() { r.log.add("discard", nil) },
		},
	}
	cmds := defaultCommands(deps)
	for i := range cmds {
		if cmds[i].name == "select" {
			cmds[i] = selectCommand(deps, cfg)
		}
	}
	cmds = append(cmds, r.caller.command(deps, cfg))
	go func() {
		defer close(r.done)
		r.code = run(ctx, args, r.log.writer("stdout"), r.log.writer("stderr"), cmds)
	}()
	go func() { // watchdog: never cancels the run context
		select {
		case <-r.done:
		case <-time.After(watchdogDeadline):
			r.timedOut.Store(true)
			if p := r.prog.Load(); p != nil {
				p.Kill()
			}
		}
	}()
	t.Cleanup(func() {
		select {
		case <-r.done:
		default:
			if p := r.prog.Load(); p != nil {
				p.Kill()
			}
			<-r.done
		}
		pw.Close()
		pr.Close()
	})
	return r
}

// selectCmd runs "repops select".
func selectCmd(t *testing.T, store *testfakes.Store, gw *testfakes.Gateway, su selectSetup) *cliRun {
	t.Helper()
	return startSelect(t, store, gw, su, "select")
}

// fakeSelect runs the fake caller.
func fakeSelect(t *testing.T, store *testfakes.Store, gw *testfakes.Gateway, su selectSetup) *cliRun {
	t.Helper()
	return startSelect(t, store, gw, su, fakeSelectName)
}

// displayed waits until the view is on screen: the runner started, the
// initial size was applied and the first frame (alternate screen) was
// written. It records the gateway call count at that moment.
func (r *cliRun) displayed() {
	r.t.Helper()
	select {
	case <-r.started:
	case <-r.done:
		r.t.Fatalf("the command ended (exit %d) before the view started; stderr:\n%s", r.code, r.log.text("stderr"))
	case <-time.After(watchdogDeadline):
		r.t.Fatal("the view never started")
	}
	r.eventually("initial window size", func(s viewState) bool { return s.width > 0 })
	deadline := time.Now().Add(watchdogDeadline)
	for !bytes.Contains(r.view.bytes(), []byte(altScreenOn)) {
		if time.Now().After(deadline) {
			r.t.Fatal("the first frame was never written")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// The listing finished before the program was created (happens-before
	// through the started channel); the gateway is not used after it.
	r.callsAtDisplay = len(r.gw.Calls)
}

func (r *cliRun) send(msgs ...tea.Msg) {
	p := r.prog.Load()
	if p == nil {
		r.t.Fatal("send: the view has not started")
	}
	for _, m := range msgs {
		p.Send(m)
	}
}

// write writes raw bytes to the view input in one write.
func (r *cliRun) write(b string) {
	r.t.Helper()
	if _, err := r.in.Write([]byte(b)); err != nil {
		r.t.Fatalf("writing input: %v", err)
	}
}

func (r *cliRun) probe() viewState {
	r.t.Helper()
	reply := make(chan viewState, 1)
	go r.prog.Load().Send(probeMsg{reply: reply})
	select {
	case s := <-reply:
		return s
	case <-r.done:
		r.t.Fatal("probe: the command ended")
	case <-time.After(watchdogDeadline):
		r.t.Fatal("probe timed out")
	}
	return viewState{}
}

func (r *cliRun) eventually(what string, cond func(viewState) bool) viewState {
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

// stillRunning asserts the command has not returned.
func (r *cliRun) stillRunning() {
	r.t.Helper()
	select {
	case <-r.done:
		r.t.Fatalf("the command ended (exit %d), want the view open", r.code)
	default:
	}
}

// selectResult is a finished CLI run.
type selectResult struct {
	code           int
	stdout, stderr string
	view           []byte
	started        bool
	discards       int
}

// wait waits for the command to return, fails the test if the watchdog
// fired, and checks the cross-cutting rules of every run:
//   - AC-22: no sentinel (tokens, cursors, panic values; raw or base64) in
//     stdout, stderr or the view output; no token in a recorded cursor;
//   - NFR-08: no raw control or format rune on stdout or stderr;
//   - AC-19/AC-20: the view stream holds only allowlisted escapes, and
//     nothing is written to stdout or stderr while the view is open (every
//     stdout/stderr write follows the closing DiscardInput);
//   - plan §6.4: DiscardInput is called exactly twice when the runner ran
//     and never otherwise;
//   - AC-15: no request after the view opened.
func (r *cliRun) wait() selectResult {
	r.t.Helper()
	select {
	case <-r.done:
	case <-time.After(2 * watchdogDeadline):
		r.t.Fatal("the command did not return")
	}
	if r.timedOut.Load() {
		r.t.Fatalf("the view did not end within %v (watchdog killed it)", watchdogDeadline)
	}
	res := selectResult{code: r.code, stdout: r.log.text("stdout"), stderr: r.log.text("stderr"),
		view: r.view.bytes(), discards: r.log.count("discard")}
	select {
	case <-r.started:
		res.started = true
	default:
	}
	all := res.stdout + res.stderr + string(res.view)
	for _, s := range append([]string{"SENTINEL", sentinelAccess, sentinelRefresh}, accessSentinels...) {
		for _, form := range []string{s, base64.StdEncoding.EncodeToString([]byte(s))} {
			if strings.Contains(all, form) {
				r.t.Fatalf("output leaks a sentinel (%q form)", form[:min(len(form), 12)])
			}
		}
	}
	for _, c := range r.gw.Calls {
		if strings.Contains(c.After, "gho_") || strings.Contains(c.After, "ghr_") {
			r.t.Fatal("a token travelled in a recorded cursor")
		}
	}
	assertNoRawControl(r.t, res.stdout+res.stderr)
	if len(res.view) > 0 {
		checkStream(r.t, res.view)
	}
	if res.started {
		if res.discards != 2 {
			r.t.Fatalf("DiscardInput calls = %d, want 2 (before and after the view)", res.discards)
		}
		r.log.mu.Lock()
		lastDiscard := -1
		for i, e := range r.log.entries {
			if e.stream == "discard" {
				lastDiscard = i
			}
		}
		for i, e := range r.log.entries {
			if (e.stream == "stdout" || e.stream == "stderr") && i < lastDiscard {
				r.log.mu.Unlock()
				r.t.Fatalf("%s written while the view was open: %q", e.stream, e.b)
			}
		}
		r.log.mu.Unlock()
	} else if res.discards != 0 || len(res.view) != 0 {
		r.t.Fatalf("runner not started, but DiscardInput calls = %d and view bytes = %d", res.discards, len(res.view))
	}
	if r.callsAtDisplay >= 0 && len(r.gw.Calls) != r.callsAtDisplay {
		r.t.Fatalf("requests after the view opened: %d", len(r.gw.Calls)-r.callsAtDisplay)
	}
	for _, c := range r.gw.Calls {
		switch c.Method {
		case testfakes.MethodGetUser, testfakes.MethodListOwned, testfakes.MethodRefreshToken:
		default:
			r.t.Fatalf("unexpected request %s", c.Method)
		}
	}
	return res
}

// repoEntries turns snapshots into the listing entries the fake gateway
// returns (README at the root when HasReadme).
func repoEntries(snaps []model.RepoSnapshot) []ports.RepoEntry {
	out := make([]ports.RepoEntry, len(snaps))
	for i, s := range snaps {
		root := []ports.TreeEntry{}
		if s.HasReadme {
			root = []ports.TreeEntry{{Name: "README.md", Kind: ports.EntryFile}}
		}
		out[i] = ports.RepoEntry{ID: s.ID, Name: s.Name, Owner: s.Owner, Visibility: s.Visibility,
			Description: s.Description, PushedAt: s.PushedAt, IsFork: s.IsFork, IsArchived: s.IsArchived,
			HasDefaultBranch: true, RootEntries: root}
	}
	return out
}

// listedAs returns a connected store and a gateway whose guard answers with
// "repo" and whose listing is one page holding snaps.
func listedAs(snaps []model.RepoSnapshot) (*testfakes.Store, *testfakes.Gateway) {
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = onePage(repoEntries(snaps)...)
	return store, gw
}

// printedNames applies the printed-set layout rule (A-4): the names are the
// stdout lines before the first empty line; the last line is the count.
func printedNames(t *testing.T, stdout string) (names []string, count string) {
	t.Helper()
	return entries(t, stdout)
}
