package cli

import (
	"context"
	"io"

	"github.com/LorenaMuralha23/repops/internal/core/plan"
)

// The endings every confirmation dialog shares (UC-05 plan §3.10, D-7): the
// cancel, the terminal failure and the typed confirmation. "repops visibility"
// and "repops delete" differ only in the command name, the two messages and the
// prompt text, so the logic is written once.

// dialog is the text that names a command in the shared endings.
type dialog struct {
	// name is the command name in messages ("visibility", "delete").
	name string
	// cancelMsg is the cancel message (standard error, exit 4).
	cancelMsg string
	// terminalFailMsg is the prompt read or write failure message (exit 1); its
	// next step is msgSelectTerminalTodo.
	terminalFailMsg string
}

// cancelled prints the cancel message and returns ExitCancelled. Every ending
// that does not start the batch discards pending input once more, so the rest of
// a paste is not left for the shell (UC-04 plan §3.3, A-2).
func (d dialog) cancelled(p *prompter, stderr io.Writer) int {
	discard(p.t)
	printFailure(stderr, d.name, []string{d.cancelMsg})
	return ExitCancelled
}

// terminalFailed is a read or write failure before the confirmation: short
// catalogue text, never the error, exit 1.
func (d dialog) terminalFailed(p *prompter, stderr io.Writer) int {
	discard(p.t)
	printFailure(stderr, d.name, []string{d.terminalFailMsg, msgSelectTerminalTodo})
	return ExitFailure
}

// askConfirmation writes prompt and reads the typed confirmation. The line given
// to Preview.Confirm is exactly what was typed. Anything but an accepted answer
// cancels (exit 4) and is never asked again: a wrong or empty answer, end of
// input, a line that is too long, a signal, including one that arrived with the
// answer, before Confirm. A read or write failure is exit 1. When ok is true
// nothing else is done here: the caller starts the batch at once.
func (d dialog) askConfirmation(ctx context.Context, p *prompter, prompt string, pv plan.Preview,
	stderr io.Writer) (conf plan.Confirmed, code int, ok bool) {
	if ctx.Err() != nil {
		return plan.Confirmed{}, d.cancelled(p, stderr), false
	}
	line, kind := p.ask(ctx, prompt)
	switch kind {
	case answered:
	case failed:
		return plan.Confirmed{}, d.terminalFailed(p, stderr), false
	default: // tooLong, endOfInput, interrupted
		return plan.Confirmed{}, d.cancelled(p, stderr), false
	}
	if ctx.Err() != nil {
		return plan.Confirmed{}, d.cancelled(p, stderr), false
	}
	conf, accepted := pv.Confirm(line)
	if !accepted {
		return plan.Confirmed{}, d.cancelled(p, stderr), false
	}
	return conf, ExitSuccess, true
}
