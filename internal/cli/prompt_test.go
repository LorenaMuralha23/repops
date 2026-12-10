package cli

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// Tests of the line prompter (UC-04 plan §3.3, §9.1): exact line, order of
// the discard and the prompt, the 4,096-byte cap, end of input, read errors,
// panics, interrupts, no second read, the reader goroutine's end, and the
// buffered-reader mutant that must fail AC-12 case 2.

func TestAskReturnsTheLineExactlyAsTyped(t *testing.T) { // S-5
	cases := []struct{ name, in, want string }{
		{"plain", "public\n", "public\n"},
		{"CRLF kept", "3\r\n", "3\r\n"},
		{"spaces kept", "  3  \n", "  3  \n"},
		{"empty line", "\n", "\n"},
		{"no-break space kept", hNBSP + "3" + hNBSP + "\n", hNBSP + "3" + hNBSP + "\n"},
		{"invalid UTF-8 kept", "a\xffb\n", "a\xffb\n"},
		{"only the first line", "one\ntwo\n", "one\n"},
		{"NUL kept", "a\x00b\n", "a\x00b\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newPromptRig(t, true)
			r.in.feed(c.in)
			line, kind := r.p.ask(context.Background(), "prompt: ")
			if kind != answered || line != c.want {
				t.Fatalf("got %q, %v; want %q, answered", line, kind, c.want)
			}
		})
	}
}

func TestAskReadsOneByteAtATimeAndNothingBeyondTheLine(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.feed("ab\ncd\n")
	line, kind := r.p.ask(context.Background(), "p: ")
	reads, consumed, _ := r.in.stats()
	if kind != answered || line != "ab\n" || consumed != 3 || reads != 3 {
		t.Fatalf("line %q, %v, consumed %d bytes in %d reads; want the first line only, byte by byte", line, kind, consumed, reads)
	}
}

func TestAskAcrossSeparateChunks(t *testing.T) {
	r := newPromptRig(t, true)
	ch := r.askAsync(context.Background(), "p: ")
	r.in.waitBlocked(t)
	r.in.feed("pub")
	r.in.feed("lic")
	stillWaiting(t, ch)
	r.in.feed("\n")
	if got := recvAsk(t, ch); got.kind != answered || got.line != "public\n" {
		t.Fatalf("got %+v", got)
	}
}

func TestAskDiscardsBeforeThePromptAndWritesNothingElse(t *testing.T) { // S-6, QA-P4-15
	r := newPromptRig(t, true)
	r.in.feed("x\n")
	r.log.add("W:the preview\n") // what the caller wrote before
	_, _ = r.p.ask(context.Background(), "prompt: ")
	got := r.log.snapshot()
	want := []string{"W:the preview\n", "D", "W:prompt: "}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("order %q, want %q (preview, discard, prompt)", got, want)
	}
}

func TestAskWorksWithoutADiscard(t *testing.T) { // AC-12: a terminal with no discard
	r := newPromptRig(t, false)
	r.in.feed("ok\n")
	if line, kind := r.p.ask(context.Background(), "p: "); kind != answered || line != "ok\n" {
		t.Fatalf("got %q, %v", line, kind)
	}
}

func TestAskWithoutInputFails(t *testing.T) {
	p := newPrompter(Terminal{}, io.Discard)
	if _, kind := p.ask(context.Background(), "p: "); kind != failed {
		t.Fatalf("kind %v, want failed", kind)
	}
}

func TestAskPromptWriteErrorFailsBeforeAnyRead(t *testing.T) {
	r := newPromptRig(t, true)
	r.p.out = failWriter{}
	if _, kind := r.p.ask(context.Background(), "p: "); kind != failed {
		t.Fatalf("kind %v, want failed", kind)
	}
	if reads, _, _ := r.in.stats(); reads != 0 {
		t.Fatalf("%d reads after a failed prompt write", reads)
	}
}

func TestAskEndOfInput(t *testing.T) { // A-1, SI-6
	cases := []struct {
		name, in string
		reads    int
		consumed int
	}{
		{"no input at all", "", 1, 0},
		{"a partial line", "abc", 4, 3},
		{"a partial line of spaces", "   ", 4, 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newPromptRig(t, true)
			r.in.feed(c.in)
			r.in.close()
			line, kind := r.p.ask(context.Background(), "p: ")
			if kind != endOfInput || line != "" {
				t.Fatalf("got %q, %v; want endOfInput and no text", line, kind)
			}
			// No read after the end of input: nothing is drained (a read would block).
			reads, consumed, _ := r.in.stats()
			if reads != c.reads || consumed != c.consumed {
				t.Fatalf("%d reads, %d bytes; want %d, %d", reads, consumed, c.reads, c.consumed)
			}
		})
	}
}

func TestAskReadError(t *testing.T) {
	for _, in := range []string{"", "ab"} {
		r := newPromptRig(t, true)
		r.in.feed(in)
		r.in.readErr = errors.New("boom")
		line, kind := r.p.ask(context.Background(), "p: ")
		if kind != failed || line != "" {
			t.Fatalf("input %q: got %q, %v; want failed and no text", in, line, kind)
		}
	}
}

func TestAskPanicInTheReaderIsFailedAndTheValueIsNeverShown(t *testing.T) { // QA-P4-3
	r := newPromptRig(t, true)
	r.in.panicVal = "SENTINEL-PANIC-VALUE"
	line, kind := r.p.ask(context.Background(), "p: ")
	if kind != failed || line != "" {
		t.Fatalf("got %q, %v; want failed", line, kind)
	}
	if strings.Contains(r.log.text(), "SENTINEL") {
		t.Fatal("the panic value reached the output")
	}
	// The reader finished (its panic was recovered there), so the next prompt
	// may start: the pending guard is released.
	if r.p.pending.Load() {
		t.Fatal("pending stays set after a recovered panic")
	}
}

func TestAskEmptyReadsAreBounded(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.empties = maxEmptyReads - 1
	r.in.feed("ok\n")
	if line, kind := r.p.ask(context.Background(), "p: "); kind != answered || line != "ok\n" {
		t.Fatalf("99 empty reads then data: got %q, %v", line, kind)
	}
	r2 := newPromptRig(t, true)
	r2.in.empties = 100000
	r2.in.feed("ok\n")
	if line, kind := r2.p.ask(context.Background(), "p: "); kind != failed || line != "" {
		t.Fatalf("endless empty reads: got %q, %v; want failed", line, kind)
	}
	if reads, _, _ := r2.in.stats(); reads > maxEmptyReads {
		t.Fatalf("%d reads; the spin must stop at %d", reads, maxEmptyReads)
	}
}

func TestAskContextAlreadyDone(t *testing.T) {
	r := newPromptRig(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	line, kind := r.p.ask(ctx, "p: ")
	if kind != interrupted || line != "" {
		t.Fatalf("got %q, %v", line, kind)
	}
	if got := r.log.snapshot(); len(got) != 0 {
		t.Fatalf("written or discarded with a done context: %q", got)
	}
	if reads, _, _ := r.in.stats(); reads != 0 {
		t.Fatalf("%d reads with a done context", reads)
	}
}

// After interrupted the reader is left blocked and never waited for; a second
// ask must not start a second reader (plan §3.3 invariant), and closing the
// input ends the goroutine (leak check in the cleanup).
func TestAskInterruptLeavesTheReaderAndNeverReadsAgain(t *testing.T) {
	r := newPromptRig(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	ch := r.askAsync(ctx, "p: ")
	r.in.waitBlocked(t)
	cancel()
	if got := recvAsk(t, ch); got.kind != interrupted || got.line != "" {
		t.Fatalf("got %+v, want interrupted", got)
	}
	// The reader is still blocked: ask did not wait for it.
	if _, _, waiting := r.in.stats(); waiting != 1 {
		t.Fatalf("%d reads blocked, want the one left behind", waiting)
	}
	readsBefore, _, _ := r.in.stats()
	discardsBefore := r.log.discards()
	if _, kind := r.p.ask(context.Background(), "again: "); kind != failed {
		t.Fatalf("second ask: %v, want failed (a read is pending)", kind)
	}
	reads, _, _ := r.in.stats()
	if reads != readsBefore || r.log.discards() != discardsBefore || strings.Contains(r.log.text(), "again") {
		t.Fatal("a second ask started a read, a discard or a prompt while a read was pending")
	}
}

// The reader stops between two bytes once the context is done: it takes
// nothing more from the input after the signal (the next program or the
// shell would otherwise lose it).
func TestAskReaderStopsReadingAfterTheContextIsDone(t *testing.T) {
	r := newPromptRig(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	r.in.onRead = func(n int) {
		if n == 1 {
			cancel() // the signal arrives while the first byte is read
		}
	}
	r.in.feed("abc\nrest\n")
	if _, kind := r.p.ask(ctx, "p: "); kind != interrupted {
		t.Fatalf("kind %v, want interrupted", kind)
	}
	deadline := time.Now().Add(5 * time.Second)
	for r.p.pending.Load() { // the goroutine ends on its own: its read returned
		if time.Now().After(deadline) {
			t.Fatal("the reader goroutine did not end")
		}
		time.Sleep(time.Millisecond)
	}
	if reads, consumed, _ := r.in.stats(); reads != 1 || consumed != 1 {
		t.Fatalf("%d reads, %d bytes taken; want only the byte that was being read", reads, consumed)
	}
}

// The same while an over-long line is being thrown away: nothing is taken from
// the input after the signal.
func TestAskDrainStopsReadingAfterTheContextIsDone(t *testing.T) {
	r := newPromptRig(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	first := maxLineBytes + 1 // the first read of the drain
	r.in.onRead = func(n int) {
		if n == first {
			cancel()
		}
	}
	r.in.feed(strings.Repeat("a", maxLineBytes) + "bcd\nrest\n")
	if _, kind := r.p.ask(ctx, "p: "); kind != interrupted && kind != tooLong {
		t.Fatalf("kind %v", kind)
	}
	deadline := time.Now().Add(5 * time.Second)
	for r.p.pending.Load() {
		if time.Now().After(deadline) {
			t.Fatal("the reader goroutine did not end")
		}
		time.Sleep(time.Millisecond)
	}
	if reads, consumed, _ := r.in.stats(); reads != first || consumed != first {
		t.Fatalf("%d reads, %d bytes taken; want %d: nothing after the signal", reads, consumed, first)
	}
}

// seqReader hands out one byte per read and gives the error with the last
// byte, as io.Reader allows; any read after that is a failure.
type seqReader struct {
	t     *testing.T
	data  string
	err   error
	reads int
}

func (s *seqReader) Read(p []byte) (int, error) {
	s.reads++
	if s.reads > len(s.data) {
		s.t.Error("a read after the input ended with an error")
		return 0, s.err
	}
	p[0] = s.data[s.reads-1]
	if s.reads == len(s.data) {
		return 1, s.err
	}
	return 1, nil
}

func TestAskTakesTheErrorThatComesWithTheLastByte(t *testing.T) {
	for _, c := range []struct {
		err  error
		want answerKind
	}{{io.EOF, endOfInput}, {errors.New("boom"), failed}} {
		sr := &seqReader{t: t, data: "ab", err: c.err}
		p := newPrompter(Terminal{In: sr}, io.Discard)
		if line, kind := p.ask(context.Background(), "p: "); kind != c.want || line != "" {
			t.Fatalf("error %v: got %q, %v; want %v", c.err, line, kind, c.want)
		}
		if sr.reads != 2 {
			t.Fatalf("error %v: %d reads, want 2", c.err, sr.reads)
		}
	}
	// A byte that completes the line wins over an error given with it.
	sr := &seqReader{t: t, data: "ab\n", err: io.EOF}
	p := newPrompter(Terminal{In: sr}, io.Discard)
	if line, kind := p.ask(context.Background(), "p: "); kind != answered || line != "ab\n" {
		t.Fatalf("got %q, %v; want the complete line", line, kind)
	}
}

func TestAskInterruptWhileDrainingAnOverLongLine(t *testing.T) {
	r := newPromptRig(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	r.in.feed(strings.Repeat("a", maxLineBytes+10)) // no line ending: the reader drains and blocks
	ch := r.askAsync(ctx, "p: ")
	r.in.waitBlocked(t)
	cancel()
	if got := recvAsk(t, ch); got.kind != interrupted {
		t.Fatalf("got %+v, want interrupted", got)
	}
}

func TestAskIsNeverEnteredWithAReadPendingAfterAnAnswer(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.feed("a\nb\n")
	for _, want := range []string{"a\n", "b\n"} {
		if line, kind := r.p.ask(context.Background(), "p: "); kind != answered || line != want {
			t.Fatalf("got %q, %v; want %q", line, kind, want)
		}
		if r.p.pending.Load() {
			t.Fatal("pending after an answer")
		}
	}
}

// The cap rule (QA-P4-1): a line of at most 4,096 bytes including its line
// ending is answered; a longer one is tooLong, never an answer, and the rest
// of it is read and thrown away through the next line ending.
func TestAskCapBoundary(t *testing.T) {
	line := func(n int) string { return strings.Repeat(" ", n-2) + "3\n" } // n bytes with the ending
	cases := []struct {
		name string
		in   string
		kind answerKind
	}{
		{"4095 bytes", line(4095), answered},
		{"4096 bytes", line(4096), answered},
		{"4097 bytes", line(4097), tooLong},
		{"4098 bytes", line(4098), tooLong},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newPromptRig(t, true)
			r.in.feed(c.in)
			got, kind := r.p.ask(context.Background(), "p: ")
			if kind != c.kind {
				t.Fatalf("kind %v, want %v", kind, c.kind)
			}
			if kind == tooLong && got != "" {
				t.Fatalf("a too long line returned %d bytes of text", len(got))
			}
			if kind == answered && got != c.in {
				t.Fatal("the answered line differs from what was typed")
			}
			if _, consumed, _ := r.in.stats(); consumed != len(c.in) {
				t.Fatalf("consumed %d of %d bytes", consumed, len(c.in))
			}
		})
	}
}

// The truncated prefix 4,095 spaces and "3" must never reach the caller, and
// the remainder "x\n" must not answer the next prompt (counting reader).
func TestAskTooLongDrainsToTheNextLineEnding(t *testing.T) {
	r := newPromptRig(t, true)
	over := strings.Repeat(" ", 4095) + "3" + "x\n"
	r.in.feed(over + "next\n")
	got, kind := r.p.ask(context.Background(), "p: ")
	if kind != tooLong || got != "" {
		t.Fatalf("got %d bytes, %v; want tooLong and no text", len(got), kind)
	}
	if reads, consumed, _ := r.in.stats(); consumed != len(over) || reads != len(over) {
		t.Fatalf("consumed %d bytes in %d reads, want exactly the over-long line (%d)", consumed, reads, len(over))
	}
	if line, kind := r.p.ask(context.Background(), "p: "); kind != answered || line != "next\n" {
		t.Fatalf("the next prompt read %q, %v; want the next line only", line, kind)
	}
}

func TestAskTooLongThenInputEnds(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.feed(strings.Repeat("a", maxLineBytes+5)) // never completed
	r.in.close()
	if got, kind := r.p.ask(context.Background(), "p: "); kind != tooLong || got != "" {
		t.Fatalf("got %d bytes, %v; want tooLong", len(got), kind)
	}
	if _, kind := r.p.ask(context.Background(), "p: "); kind != endOfInput {
		t.Fatalf("the next prompt: %v, want endOfInput", kind)
	}
}

func TestAskReadErrorWhileDraining(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.feed(strings.Repeat("a", maxLineBytes+5))
	r.in.readErr = errors.New("boom")
	if _, kind := r.p.ask(context.Background(), "p: "); kind != failed {
		t.Fatalf("kind %v, want failed", kind)
	}
}

// --- AC-12 -----------------------------------------------------------------

type asker interface {
	ask(ctx context.Context, prompt string) (string, answerKind)
}

// bufioPrompter is the mutant of plan §3.3 / QA-P4-8: the same prompt with a
// buffered reader. shared keeps one reader across prompts (bufio over
// os.Stdin); otherwise each prompt builds its own.
type bufioPrompter struct {
	t      Terminal
	out    io.Writer
	br     *bufio.Reader
	shared bool
}

func (b *bufioPrompter) ask(ctx context.Context, prompt string) (string, answerKind) {
	discard(b.t)
	_, _ = io.WriteString(b.out, prompt)
	br := b.br
	if !b.shared {
		br = bufio.NewReader(b.t.In)
	}
	s, err := br.ReadString('\n')
	if err != nil {
		return "", endOfInput
	}
	return s, answered
}

// ac12Case2 runs AC-12 case 2 against a prompter: a two-line paste
// "public\n3\n" at the target prompt; the target prompt reads "public", the
// second line is still pending when the confirmation prompt is about to be
// displayed, is discarded before the prompt is written, and the confirmation
// waits. It returns what went wrong, "" when the behavior is right.
func ac12Case2(t *testing.T, mk func(Terminal, io.Writer) asker) string {
	t.Helper()
	r := newPromptRig(t, true)
	r.clear = true
	a := mk(r.p.t, r.log)
	ctx := context.Background()
	first := make(chan askRes, 1)
	go func() {
		line, kind := a.ask(ctx, "target: ")
		first <- askRes{line, kind}
	}()
	r.in.waitBlocked(t) // the prompt is displayed; now the paste arrives
	r.in.feed("public\n3\n")
	if got := recvAsk(t, first); got.kind != answered || got.line != "public\n" {
		return "the target prompt read " + got.line
	}
	r.log.add("W:the preview\n")
	mark := len(r.log.snapshot())
	done := make(chan askRes, 1)
	go func() {
		line, kind := a.ask(ctx, "confirm: ")
		done <- askRes{line, kind}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		select {
		case got := <-done:
			return "the confirmation prompt returned " + got.line + " from the second line of the paste"
		default:
		}
		if _, _, waiting := r.in.stats(); waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			return "the confirmation prompt neither waited nor returned"
		}
		time.Sleep(time.Millisecond)
	}
	after := r.log.snapshot()[mark:]
	if len(after) < 2 || after[0] != "D" || after[1] != "W:confirm: " {
		return "the discard did not come right before the confirmation prompt: " + strings.Join(after, "|")
	}
	if d := r.in.dropped(); len(d) != 2 || d[1] != "3\n" {
		return "the discard dropped " + strings.Join(d, "|") + " instead of the second line"
	}
	r.in.feed("3\n")
	select {
	case got := <-done:
		if got.kind != answered || got.line != "3\n" {
			return "the confirmation read " + got.line + " after the discard"
		}
	case <-time.After(5 * time.Second):
		return "the confirmation did not read the line typed after the discard"
	}
	return ""
}

func TestAC12Case2TwoLinePasteIsDiscardedAndTheConfirmationWaits(t *testing.T) {
	problem := ac12Case2(t, func(tt Terminal, out io.Writer) asker { return newPrompter(tt, out) })
	if problem != "" {
		t.Fatal(problem)
	}
}

// The mutants of AC-12 case 2 (QA-P4-8): a buffered reader must fail it, both
// shared across prompts (the second line answers the confirmation) and built
// per prompt (the second line is swallowed beyond the reach of the discard).
func TestAC12Case2FailsForABufferedReader(t *testing.T) {
	for _, shared := range []bool{true, false} {
		name := "per prompt"
		if shared {
			name = "shared"
		}
		t.Run(name, func(t *testing.T) {
			problem := ac12Case2(t, func(tt Terminal, out io.Writer) asker {
				return &bufioPrompter{t: tt, out: out, br: bufio.NewReader(tt.In), shared: shared}
			})
			if problem == "" {
				t.Fatal("the buffered reader passed AC-12 case 2: the test does not detect it")
			}
			t.Log("detected:", problem)
		})
	}
}

// AC-12 case 1: stale input present when a prompt is about to be displayed is
// discarded before the prompt is written, not read as an answer, and the
// prompt waits for the next typed line.
func TestAC12Case1StaleInputIsDiscardedAndThePromptWaits(t *testing.T) {
	r := newPromptRig(t, true)
	r.clear = true
	r.in.feed("3\n")
	ch := r.askAsync(context.Background(), "p: ")
	r.in.waitBlocked(t)
	stillWaiting(t, ch)
	if got := r.log.snapshot(); len(got) != 2 || got[0] != "D" || got[1] != "W:p: " {
		t.Fatalf("order %q, want discard then prompt", got)
	}
	if d := r.in.dropped(); len(d) != 1 || d[0] != "3\n" {
		t.Fatalf("dropped %q, want the stale line", d)
	}
	r.in.feed("public\n")
	if got := recvAsk(t, ch); got.line != "public\n" {
		t.Fatalf("got %+v", got)
	}
}
