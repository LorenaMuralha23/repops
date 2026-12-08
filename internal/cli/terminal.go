package cli

import (
	"io"
	"os"

	"github.com/charmbracelet/x/term"
)

// Terminal is the selection view's terminal (UC-03 plan §6.1, P-2). It is a
// plain dependency, not a port (ADR-0002): production uses OSTerminal; tests
// inject pipes and predicates.
type Terminal struct {
	In            io.Reader // the view's input; os.Stdin in production
	Out           io.Writer // the view's output; os.Stdout in production
	InIsTerminal  func() bool
	OutIsTerminal func() bool
	// DiscardInput drops input typed but not yet read (S-11). Best effort:
	// errors are ignored, there is nothing useful to report.
	DiscardInput func()
}

// OSTerminal is the production terminal: os.Stdin and os.Stdout themselves
// (never wrapped, QA-P3-23), checked with x/term, the same function the UI
// library uses to decide raw mode.
func OSTerminal() Terminal { return fileTerminal(os.Stdin, os.Stdout) }

// fileTerminal is a Terminal over two files with the production predicates
// and discard.
func fileTerminal(in, out *os.File) Terminal {
	return Terminal{
		In:            in,
		Out:           out,
		InIsTerminal:  func() bool { return term.IsTerminal(in.Fd()) },
		OutIsTerminal: func() bool { return term.IsTerminal(out.Fd()) },
		DiscardInput:  func() { discardInput(in) },
	}
}

// interactive is the S-9 check: both the input and the output are
// terminals. Standard error is not checked (A-11). A Terminal without
// predicates (the zero value) is not interactive.
func (t Terminal) interactive() bool {
	return t.InIsTerminal != nil && t.OutIsTerminal != nil && t.InIsTerminal() && t.OutIsTerminal()
}
