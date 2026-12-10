package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
)

// Test pieces of the UC-04 prompts (plan §9.1 points 1 and 4): a closable
// fake terminal input with counting, an ordered log of the writes and the
// discards, and the checks every prompt test shares. Hostile characters are
// built from code points, never written into the source.

// fakeIn is the fake Terminal.In. Read blocks while it has nothing to give and
// is not closed, like a terminal; close ends every pending read with io.EOF
// (the cleanup of every test that leaves a read pending).
type fakeIn struct {
	mu        sync.Mutex
	cond      *sync.Cond
	buf       []byte
	closed    bool
	readErr   error  // returned once the buffer is empty
	panicVal  string // Read panics with it when not empty
	empties   int    // (0, nil) reads to give first
	reads     int    // Read calls
	consumed  int    // bytes handed out
	waiting   int    // Reads blocked now
	discarded []string
	// onNewline runs inside Read when the bytes handed out hold a line ending.
	onNewline func()
	// onRead runs inside Read, with the number of the call, before it answers.
	onRead func(n int)
}

func newFakeIn() *fakeIn {
	f := &fakeIn{}
	f.cond = sync.NewCond(&f.mu)
	return f
}

func (f *fakeIn) Read(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	if f.onRead != nil {
		f.onRead(f.reads)
	}
	if f.panicVal != "" {
		panic(f.panicVal)
	}
	if f.empties > 0 {
		f.empties--
		return 0, nil
	}
	for len(f.buf) == 0 && !f.closed && f.readErr == nil {
		f.waiting++
		f.cond.Wait()
		f.waiting--
	}
	if len(f.buf) > 0 {
		n := copy(p, f.buf)
		f.buf = f.buf[n:]
		f.consumed += n
		if f.onNewline != nil && bytes.IndexByte(p[:n], '\n') >= 0 {
			f.onNewline()
		}
		return n, nil
	}
	if f.readErr != nil {
		return 0, f.readErr
	}
	return 0, io.EOF
}

// feed makes s available as typed input, in one piece (a paste).
func (f *fakeIn) feed(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.buf = append(f.buf, s...)
	f.cond.Broadcast()
}

// close ends the input: pending and later reads return io.EOF once the buffer
// is empty.
func (f *fakeIn) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	f.cond.Broadcast()
}

// discard drops the buffered input and remembers what was dropped.
func (f *fakeIn) discard() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discarded = append(f.discarded, string(f.buf))
	f.buf = nil
}

func (f *fakeIn) stats() (reads, consumed, waiting int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads, f.consumed, f.waiting
}

func (f *fakeIn) dropped() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.discarded...)
}

// waitBlocked waits until a read is blocked waiting for input.
func (f *fakeIn) waitBlocked(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, _, w := f.stats(); w > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no read became pending")
		}
		time.Sleep(time.Millisecond)
	}
}

// orderLog records, in order, what the run wrote to standard output
// ("W:<text>", one entry per Write) and every input discard ("D").
type orderLog struct {
	mu      sync.Mutex
	entries []string
	// afterWrite runs after each Write (a test cancels the context there).
	afterWrite func(n int)
}

func (l *orderLog) add(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, s)
}

func (l *orderLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	l.entries = append(l.entries, "W:"+string(p))
	n := len(l.entries)
	hook := l.afterWrite
	l.mu.Unlock()
	if hook != nil {
		hook(n)
	}
	return len(p), nil
}

func (l *orderLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.entries...)
}

// text is everything written to standard output.
func (l *orderLog) text() string {
	var b strings.Builder
	for _, e := range l.snapshot() {
		if strings.HasPrefix(e, "W:") {
			b.WriteString(e[2:])
		}
	}
	return b.String()
}

func (l *orderLog) discards() int {
	n := 0
	for _, e := range l.snapshot() {
		if e == "D" {
			n++
		}
	}
	return n
}

// failWriter fails every write.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// promptRig is a prompter over the fake input, with the ordered log.
type promptRig struct {
	t      *testing.T
	in     *fakeIn
	log    *orderLog
	p      *prompter
	stderr *bytes.Buffer
	// clear makes DiscardInput drop the buffered input, as a real terminal
	// does. By default the discard is only logged, so a test can feed input
	// before the prompt; the tests of AC-12 set it before they ask.
	clear bool
}

// newPromptRig builds the rig. With discardInput false the terminal has no
// DiscardInput. The cleanup closes the input and fails the test if a reader
// goroutine does not end (plan §9.1 point 4).
func newPromptRig(t *testing.T, discardInput bool) *promptRig {
	t.Helper()
	r := &promptRig{t: t, in: newFakeIn(), log: &orderLog{}, stderr: &bytes.Buffer{}}
	term := Terminal{In: r.in, Out: io.Discard, InIsTerminal: func() bool { return true }, OutIsTerminal: func() bool { return true }}
	if discardInput {
		term.DiscardInput = func() {
			r.log.add("D")
			if r.clear {
				r.in.discard()
			}
		}
	}
	r.p = newPrompter(term, r.log)
	t.Cleanup(func() {
		r.in.close()
		waitNoReaderGoroutine(t)
	})
	return r
}

// waitNoReaderGoroutine fails the test if a prompter reader goroutine is
// still alive after a short wait (the leak check, as leak_test.go does for
// the adapter). No test of this package that uses prompts runs in parallel.
func waitNoReaderGoroutine(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if !bytes.Contains(buf[:n], []byte("(*prompter).read(")) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("a prompt reader goroutine did not end after the input was closed:\n%s", buf[:n])
		}
		time.Sleep(time.Millisecond)
	}
}

type askRes struct {
	line string
	kind answerKind
}

// askAsync runs one ask on its own goroutine.
func (r *promptRig) askAsync(ctx context.Context, prompt string) <-chan askRes {
	ch := make(chan askRes, 1)
	go func() {
		line, kind := r.p.ask(ctx, prompt)
		ch <- askRes{line, kind}
	}()
	return ch
}

func recvAsk(t *testing.T, ch <-chan askRes) askRes {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("the prompt did not return")
	}
	return askRes{}
}

// stillWaiting fails if the prompt already returned.
func stillWaiting(t *testing.T, ch <-chan askRes) {
	t.Helper()
	select {
	case r := <-ch:
		t.Fatalf("the prompt returned %q, %v; it should still wait for input", r.line, r.kind)
	default:
	}
}

// armedCtx is a context whose Done channel never closes and whose Err turns
// to Canceled when armed: it models "a signal arrived with the answer" with
// no race between the answer and the cancel.
type armedCtx struct {
	context.Context
	armed atomic.Bool
}

func newArmedCtx() *armedCtx { return &armedCtx{Context: context.Background()} }

func (c *armedCtx) Err() error {
	if c.armed.Load() {
		return context.Canceled
	}
	return nil
}

func (c *armedCtx) arm() { c.armed.Store(true) }

// hostile code points, built so the source holds no raw hostile character.
var (
	hRLO  = string(rune(0x202e)) // right-to-left override (Cf)
	hZWSP = string(rune(0x200b)) // zero width space (Cf)
	hLS   = string(rune(0x2028)) // line separator (Zl)
	hPS   = string(rune(0x2029)) // paragraph separator (Zp)
	hNBSP = string(rune(0x00a0)) // no-break space (accepted as white space)
	hESC  = string(rune(0x1b))
	hBEL  = string(rune(0x07))
	hNEL  = string(rune(0x85))  // C1 control
	hDot  = string(rune(0x130)) // capital I with dot above: folds to "i" under Unicode lower-casing
)

// assertNoHidden fails if s holds a control character other than LF, a
// format character or a line or paragraph separator.
func assertNoHidden(t *testing.T, label, s string) {
	t.Helper()
	for _, r := range s {
		if r == '\n' {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			t.Fatalf("%s has U+%04X:\n%q", label, r, s)
		}
	}
}

// snap builds a listed repository of owner "owner". vis is GitHub's listed
// value ("PUBLIC", "PRIVATE").
func snap(id int64, name, vis string, fork, archived bool) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Owner: "owner", Name: name, Visibility: vis, IsFork: fork, IsArchived: archived}
}

// fixtureF4 is the spec's fixture F4 (§7).
func fixtureF4() []model.RepoSnapshot {
	return []model.RepoSnapshot{
		snap(1, "alpha", "PRIVATE", false, false),
		snap(2, "beta", "PRIVATE", false, false),
		snap(3, "gamma", "PUBLIC", false, false),
		snap(4, "delta", "PUBLIC", true, false),
		snap(5, "epsilon", "PUBLIC", false, true),
		snap(6, "zeta", "PRIVATE", true, true),
		snap(7, "eta", "PRIVATE", true, false),
	}
}

func previewOf(target plan.Visibility, snaps ...model.RepoSnapshot) plan.Preview {
	return plan.NewPreview(plan.ChangeVisibility(target), snaps)
}

// privateRepos returns n private non-fork repositories named r001, r002, ...
func privateRepos(n int) []model.RepoSnapshot {
	out := make([]model.RepoSnapshot, n)
	for i := range out {
		out[i] = snap(int64(i+1), fmt.Sprintf("r%03d", i+1), "PRIVATE", false, false)
	}
	return out
}
