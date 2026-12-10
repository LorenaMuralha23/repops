package cli

import (
	"context"
	"io"
	"sync/atomic"
)

// The line prompter of UC-04 (spec §4.2, §4.6; plan §3.3, D-5). The prompts
// are plain line prompts read after the selection view has closed and the
// terminal is back in normal mode. They are not Bubble Tea states.

// maxLineBytes is the longest line the prompter accepts, line ending
// included (plan §3.3, QA-P4-1). A line that is not complete within this many
// bytes is never an answer.
const maxLineBytes = 4096

// maxEmptyReads bounds a run of reads that return neither data nor an error
// (io.Reader allows it, discourages it), so a broken reader cannot spin.
const maxEmptyReads = 100

// answerKind is how a prompt ended.
type answerKind int

const (
	// answered: one complete line, returned exactly as typed.
	answered answerKind = iota
	// tooLong: more than maxLineBytes without a line ending. The text read is
	// never returned; the rest of the line was read and thrown away.
	tooLong
	// endOfInput: the input ended before a line ending (also after a partial
	// line, A-1).
	endOfInput
	// interrupted: the run context was done (a signal, OQ-1).
	interrupted
	// failed: a write or read error, a panic in the reader, or a prompt that
	// was asked while a read was still pending.
	failed
)

func (k answerKind) String() string {
	switch k {
	case answered:
		return "answered"
	case tooLong:
		return "tooLong"
	case endOfInput:
		return "endOfInput"
	case interrupted:
		return "interrupted"
	case failed:
		return "failed"
	default:
		return "answerKind(?)"
	}
}

// lineResult is what the reader goroutine hands over.
type lineResult struct {
	line string
	kind answerKind
}

// prompter asks one line at a time on the run's terminal. Use newPrompter:
// the zero value has no state and is not usable.
type prompter struct {
	t   Terminal
	out io.Writer // the run's standard output: prompts and the preview
	// pending is true from the start of a reader goroutine until it has
	// finished its read. ask is never entered with a read pending (plan §3.3
	// invariant); a call that would break it fails instead of starting a
	// second reader that could take the next line from the first.
	pending *atomic.Bool
}

func newPrompter(t Terminal, out io.Writer) *prompter {
	return &prompter{t: t, out: out, pending: new(atomic.Bool)}
}

// ask writes prompt and reads one line from t.In, in this order (plan §3.3):
//
//  1. a done context: interrupted, nothing written, nothing read;
//  2. the terminal's input discard (S-6: right before the prompt is written);
//  3. the prompt, to out (a write error: failed);
//  4. one-byte reads, never buffered, in a goroutine with its own recover.
//
// The line is returned exactly as typed, with its line ending (S-5). The
// reader goroutine cannot be cancelled: after interrupted or failed the
// caller must end the command and never ask again (the guard above refuses a
// second read while one is pending). The goroutine is never waited for.
func (p *prompter) ask(ctx context.Context, prompt string) (string, answerKind) {
	if ctx.Err() != nil {
		return "", interrupted
	}
	if p.t.In == nil || p.pending.Load() {
		return "", failed
	}
	discard(p.t)
	if _, err := io.WriteString(p.out, prompt); err != nil {
		return "", failed
	}
	res := make(chan lineResult, 1) // buffered: the goroutine never blocks on a caller that left
	p.pending.Store(true)
	go p.read(ctx, p.t.In, res)
	select {
	case r := <-res:
		return r.line, r.kind
	case <-ctx.Done():
		return "", interrupted
	}
}

// read runs on its own goroutine. cli.run recovers only on its own goroutine,
// so a panic here would end the process with a Go trace (ADR-0008 item 3): it
// is recovered here, the value is discarded (never printed) and the result is
// failed.
func (p *prompter) read(ctx context.Context, in io.Reader, res chan<- lineResult) {
	var out lineResult
	defer func() {
		if recover() != nil {
			out = lineResult{kind: failed}
		}
		p.pending.Store(false)
		res <- out
	}()
	out = readLine(ctx, in)
}

// readByte reads exactly one byte. A byte and an error can arrive together;
// both are returned. A run of maxEmptyReads reads with neither is an error.
func readByte(in io.Reader) (byte, bool, error) {
	var one [1]byte
	for range maxEmptyReads {
		n, err := in.Read(one[:])
		if n > 0 {
			return one[0], true, err
		}
		if err != nil {
			return 0, false, err
		}
	}
	return 0, false, io.ErrNoProgress
}

// readLine reads up to and including the first '\n' with one-byte reads, so
// nothing beyond the line is ever taken from in (a buffered reader would take
// the rest of a two-line paste where DiscardInput cannot reach it, AC-12).
func readLine(ctx context.Context, in io.Reader) lineResult {
	line := make([]byte, 0, 64)
	for {
		if ctx.Err() != nil {
			return lineResult{kind: interrupted}
		}
		b, got, err := readByte(in)
		if got {
			line = append(line, b)
			if b == '\n' {
				return lineResult{line: string(line), kind: answered}
			}
			if len(line) >= maxLineBytes {
				return drainLine(ctx, in)
			}
		}
		if err != nil {
			if err == io.EOF {
				return lineResult{kind: endOfInput}
			}
			return lineResult{kind: failed}
		}
	}
}

// drainLine reads and discards bytes through the next '\n' after an
// over-long line, without keeping any of them (QA-S0-1: the console's input
// flush does not remove the remainder of a line the console already
// completed). It is bounded by ctx. The result is tooLong whatever was
// discarded; an input that ends while draining ends the next prompt instead.
func drainLine(ctx context.Context, in io.Reader) lineResult {
	for {
		if ctx.Err() != nil {
			return lineResult{kind: interrupted}
		}
		b, got, err := readByte(in)
		if got && b == '\n' {
			return lineResult{kind: tooLong}
		}
		if err != nil {
			if err == io.EOF {
				return lineResult{kind: tooLong}
			}
			return lineResult{kind: failed}
		}
	}
}
