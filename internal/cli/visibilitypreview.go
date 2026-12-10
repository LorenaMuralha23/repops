package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// The preview, the warnings and the prompts of "repops visibility" (UC-04
// spec §4.2 to §4.7, plan §3.4, §3.5, §6). Functions only: the command that
// calls them arrives with the wiring slice. Everything here goes to standard
// output (the dialogue) except the cancel and error messages (standard error).

// visibilityName is the command name in messages.
const visibilityName = "visibility"

// Messages of the dialogue and of the endings before a confirmation.
const (
	// promptTarget is the target prompt (spec §4.2).
	promptTarget = "Make the selected repositories public or private? Type public or private: "
	// msgTargetInvalid is the re-ask message. It is part of the dialogue and
	// goes to standard output (SI-3).
	msgTargetInvalid = "target must be public or private"
	// msgNothingToChange is the one line of the zero-eligible end (FR-39, S-4).
	msgNothingToChange = "no selected repository can be changed; nothing was changed"
	// msgVisibilityCancelled goes to standard error with the command prefix.
	msgVisibilityCancelled = "cancelled; nothing was changed"
	// msgVisibilityTerminalFail is a prompt read or write failure, or a
	// preview write failure (exit 1); msgSelectTerminalTodo is its next step.
	msgVisibilityTerminalFail = "the terminal could not be read or written; nothing was changed."
)

// warnPublic holds the make-public statements (BR-07 as amended by D-060,
// spec §4.5). Each is shown numbered. Constant text, never built from GitHub
// data; tests look for each one.
var warnPublic = [...]string{
	"All current files and the entire commit history of each repository become publicly visible.",
	"This includes secrets or personal data committed in the past, and the repository's GitHub Actions " +
		"history and logs, which can also hold secrets.",
	"RepOps does not check for secrets or personal data.",
	"The exposure cannot be undone: making a repository private again does not remove forks, clones or " +
		"caches made while it was public.",
}

// warnPrivate holds the make-private statements (BR-06, D-023, spec §4.5).
var warnPrivate = [...]string{
	"Stars and watchers are lost, and forks are detached from the repository.",
	"On GitHub Free, making a repository private unpublishes its GitHub Pages site.",
	"A custom domain left pointing at that site can be taken over by someone else.",
}

const (
	warnPublicTitle  = "Warnings for making repositories public:"
	warnPrivateTitle = "Warnings for making repositories private:"
)

// Confirmation prompts (plan §6.3). Built from the eligible count only.
const (
	promptPublicOne   = "1 repository will become public; type 1 to confirm: "
	promptPublicMany  = "%d repositories will become public; type %d to confirm: "
	promptPrivateOne  = "1 repository will become private; continue? [y/N] "
	promptPrivateMany = "%d repositories will become private; continue? [y/N] "
)

// confirmPrompt is the confirmation prompt of pv. Public asks for the number
// of eligible repositories, private for y or yes (BR-04).
func confirmPrompt(pv plan.Preview) string {
	n := pv.EligibleCount()
	switch pv.Operation().Target() {
	case plan.Public:
		if n == 1 {
			return promptPublicOne
		}
		return fmt.Sprintf(promptPublicMany, n, n)
	default:
		if n == 1 {
			return promptPrivateOne
		}
		return fmt.Sprintf(promptPrivateMany, n)
	}
}

// safeName is text from GitHub made safe to print: redacted with the run's
// secrets and the token shape, then sanitized (NFR-01, NFR-08).
func safeName(raw string, secrets []string) string {
	return text.Sanitize(text.Redact(raw, secrets)).String()
}

// asciiLower lower-cases ASCII letters only; Unicode folding would also turn
// look-alikes into the words that are compared.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// renderPreview builds the whole preview, without the prompt, in memory (a
// crash while building writes nothing, plan §3.5). Order (S-3): eligible,
// then skipped, then the warnings of the chosen target, so the warning is the
// text closest to the prompt. Nothing is clipped. With nothing eligible there
// is no warning and one closing line (FR-39). secrets are redacted from every
// repository text.
func renderPreview(pv plan.Preview, secrets []string) string {
	var eligible, skipped []plan.Item
	for _, it := range pv.Items() {
		if it.Eligible() {
			eligible = append(eligible, it)
		} else {
			skipped = append(skipped, it)
		}
	}
	var b strings.Builder
	if len(eligible) > 0 {
		noun := "repositories"
		if len(eligible) == 1 {
			noun = "repository"
		}
		fmt.Fprintf(&b, "Make %d %s %s.\n\nWill change (%d):\n", len(eligible), noun, pv.Operation().Target(), len(eligible))
		for _, it := range eligible {
			// The current visibility is shown as listed, lower-cased in ASCII, so an
			// unexpected value is visible (OQ-5). Redact first: lower-casing would
			// stop a secret from matching.
			now := text.Sanitize(asciiLower(text.Redact(it.Repo.Visibility, secrets))).String()
			fmt.Fprintf(&b, "  %s  (now %s)\n", safeName(it.Repo.Owner+"/"+it.Repo.Name, secrets), now)
		}
	}
	if len(skipped) > 0 {
		if len(eligible) > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "Skipped (%d):\n", len(skipped))
		for _, it := range skipped {
			fmt.Fprintf(&b, "  %s  %s\n", safeName(it.Repo.Owner+"/"+it.Repo.Name, secrets), it.Skip)
		}
	}
	b.WriteString("\n")
	if len(eligible) == 0 {
		b.WriteString(msgNothingToChange + "\n")
		return b.String()
	}
	switch pv.Operation().Target() {
	case plan.Public:
		writeWarnings(&b, warnPublicTitle, warnPublic[:])
	case plan.Private:
		writeWarnings(&b, warnPrivateTitle, warnPrivate[:])
	}
	return b.String()
}

func writeWarnings(b *strings.Builder, title string, statements []string) {
	b.WriteString(title + "\n")
	for i, s := range statements {
		fmt.Fprintf(b, "  %d. %s\n", i+1, s)
	}
}

// cancelled prints the cancel message and returns ExitCancelled. Every
// ending that does not start the batch discards pending input once more, so
// the rest of a paste is not left for the shell (plan §3.3, A-2).
func cancelled(p *prompter, stderr io.Writer) int {
	discard(p.t)
	printFailure(stderr, visibilityName, []string{msgVisibilityCancelled})
	return ExitCancelled
}

// terminalFailed is a read or write failure before the confirmation: short
// catalogue text, never the error, exit 1.
func terminalFailed(p *prompter, stderr io.Writer) int {
	discard(p.t)
	printFailure(stderr, visibilityName, []string{msgVisibilityTerminalFail, msgSelectTerminalTodo})
	return ExitFailure
}

// parseTarget reads a typed target: public or private, ASCII case-insensitive,
// surrounding white space (strings.TrimSpace) and the line ending ignored.
// empty is true when nothing is left after that.
func parseTarget(line string) (target plan.Visibility, empty bool) {
	s := asciiLower(strings.TrimSpace(line))
	switch s {
	case "":
		return 0, true
	case "public":
		return plan.Public, false
	case "private":
		return plan.Private, false
	}
	return 0, false
}

// askTarget is the target prompt (spec §4.2, plan §3.4). A mistyped target
// (any other non-empty input, and a line that is too long) shows
// msgTargetInvalid on standard output and asks again, with a discard before
// each prompt; the selection is the caller's and is kept. Empty input, end of
// input and a signal cancel (exit 4); a read or write failure is exit 1. ok is
// true only with a valid target; otherwise code is the exit status and the
// message is already printed.
func askTarget(ctx context.Context, p *prompter, stderr io.Writer) (target plan.Visibility, code int, ok bool) {
	for {
		line, kind := p.ask(ctx, promptTarget)
		switch kind {
		case answered:
			// A signal that arrived with the answer is a cancel (OQ-1).
			if ctx.Err() != nil {
				return 0, cancelled(p, stderr), false
			}
			t, empty := parseTarget(line)
			if empty {
				return 0, cancelled(p, stderr), false
			}
			if t == plan.Public || t == plan.Private {
				return t, ExitSuccess, true
			}
		case tooLong:
			// Invalid input like any other, shown below.
		case endOfInput, interrupted:
			return 0, cancelled(p, stderr), false
		default: // failed
			return 0, terminalFailed(p, stderr), false
		}
		if _, err := io.WriteString(p.out, msgTargetInvalid+"\n"); err != nil {
			return 0, terminalFailed(p, stderr), false
		}
	}
}

// askConfirmation is the confirmation prompt (spec §4.6, plan §3.5). The line
// given to Preview.Confirm is exactly what was typed. Anything but an accepted
// answer cancels (exit 4) and is never asked again: a wrong or empty answer,
// end of input, a line that is too long, a signal, including one that arrived
// with the answer, before Confirm. A read or write failure is exit 1. When ok
// is true nothing else is done here: the caller starts the batch at once.
func askConfirmation(ctx context.Context, p *prompter, pv plan.Preview, stderr io.Writer) (conf plan.Confirmed, code int, ok bool) {
	if ctx.Err() != nil {
		return plan.Confirmed{}, cancelled(p, stderr), false
	}
	line, kind := p.ask(ctx, confirmPrompt(pv))
	switch kind {
	case answered:
	case failed:
		return plan.Confirmed{}, terminalFailed(p, stderr), false
	default: // tooLong, endOfInput, interrupted
		return plan.Confirmed{}, cancelled(p, stderr), false
	}
	if ctx.Err() != nil {
		return plan.Confirmed{}, cancelled(p, stderr), false
	}
	conf, accepted := pv.Confirm(line)
	if !accepted {
		return plan.Confirmed{}, cancelled(p, stderr), false
	}
	return conf, ExitSuccess, true
}

// previewChange shows the preview and asks for the confirmation (steps 8 and
// 9 of spec §4.1). The preview is one write, without the prompt; the prompt
// follows after the discard that ask performs. With nothing eligible the
// preview ends with its one line, no prompt is asked and the result is exit 0
// (FR-39, BR-21). A preview that is not a visibility change with a valid
// target is an internal error (AC-22). ok is true only with a confirmed set.
func previewChange(ctx context.Context, p *prompter, pv plan.Preview, secrets []string,
	stderr io.Writer) (conf plan.Confirmed, code int, ok bool) {
	if pv.Operation().Kind() != plan.KindChangeVisibility {
		fmt.Fprintln(stderr, crashMessage)
		return plan.Confirmed{}, ExitFailure, false
	}
	if _, err := io.WriteString(p.out, renderPreview(pv, secrets)); err != nil {
		return plan.Confirmed{}, terminalFailed(p, stderr), false
	}
	// One rule for everything before an accepted confirmation (plan §8, QA-U4-5):
	// a signal that arrived while the preview was written cancels with exit 4,
	// also when nothing is eligible and there is no prompt to cancel.
	if ctx.Err() != nil {
		return plan.Confirmed{}, cancelled(p, stderr), false
	}
	if !pv.HasEligible() {
		discard(p.t)
		return plan.Confirmed{}, ExitSuccess, false
	}
	return askConfirmation(ctx, p, pv, stderr)
}
