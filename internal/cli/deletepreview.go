package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// The preview, the warnings and the confirmation prompt of "repops delete"
// (UC-05 spec §4.5 to §4.7, plan §3.8, §3.9). Functions only: the command that
// calls them arrives with the wiring slice. Everything here goes to standard
// output (the dialogue) except the cancel and error messages (standard error).

// The BR-08 statements, shown numbered with a copy (spec §4.6, S-7). Constant
// text, never built from GitHub data; tests look for each one. The re-publish
// form is "git --git-dir=<copy-path> push", never "git -C" (BR-08 as amended by
// D-064): it also works when git's safe.bareRepository setting is explicit.
var warnCopy = [...]string{
	"Each copy is a bare clone of the git data (all branches and tags), not a working folder with files.",
	"A copy does not include issues, pull requests (or their references), releases, wiki, settings, " +
		"Git LFS object contents or submodule contents, nor other git references such as notes " +
		"(refs/notes/*) or replacements.",
	"To restore a working copy: git clone <copy-path> <folder>. To re-publish it: " +
		"git --git-dir=<copy-path> push <new-remote> --all, then " +
		"git --git-dir=<copy-path> push <new-remote> --tags " +
		"(this form also works when git's safe.bareRepository setting is explicit). " +
		"<copy-path> is the folder of a repository's copy inside the destination folder.",
	"A repository is deleted only after its copy is verified; if its copy fails, it is not deleted.",
}

const (
	// warnCopyTitle is the heading of the numbered BR-08 statements.
	warnCopyTitle = "Local copy:"
	// lineNoCopy is the one line of "delete completely" (S-7).
	lineNoCopy = "No local copy will be made."
	// warnForksTitle and warnForks are the BR-12 warning, shown once when a
	// selected repository is private and not a fork; markForks marks each line it
	// concerns.
	warnForksTitle = "Forks:"
	warnForks      = "GitHub also deletes the forks of a private repository that is not a fork " +
		"(the repositories marked above)."
	markForks = "[its forks are also deleted]"

	// Confirmation prompts (spec §4.7): the permanence statement and the number,
	// built from the count only.
	promptDeleteOne  = "This action is permanent and cannot be undone by RepOps. Type 1 to delete 1 repository: "
	promptDeleteMany = "This action is permanent and cannot be undone by RepOps. Type %d to delete %d repositories: "
)

// deleteConfirmPrompt is the confirmation prompt for n repositories.
func deleteConfirmPrompt(n int) string {
	if n == 1 {
		return promptDeleteOne
	}
	return fmt.Sprintf(promptDeleteMany, n, n)
}

// hasForksWarning reports whether the repository's deletion also deletes
// forks (BR-12): it is private and not a fork. The listed visibility is
// compared in ASCII only.
func hasForksWarning(it plan.Item) bool {
	return asciiLower(it.Repo.Visibility) == "private" && !it.Repo.IsFork
}

// renderDeletePreview builds the whole preview, without the prompt, in memory (a
// crash while building writes nothing, plan §3.8). Order: the operation and, for
// a copy, the absolute destination folder; every repository, in full, one per
// line, with visibility, fork and archived markers; the BR-08 statements or the
// "no local copy" line; the BR-12 warning. Nothing is clipped and nothing is
// skipped: every selected repository is eligible for deletion (BR-13). secrets
// are redacted from every repository text and from the folder.
func renderDeletePreview(pv plan.Preview, secrets []string) string {
	items := pv.Items()
	n := len(items)
	noun := "repositories"
	if n == 1 {
		noun = "repository"
	}
	var b strings.Builder
	if op := pv.Operation(); op.Kind() == plan.KindDeleteWithCopy {
		fmt.Fprintf(&b, "Delete %d %s, after a local copy of each in:\n  %s\n", n, noun, safeName(op.Folder(), secrets))
	} else {
		fmt.Fprintf(&b, "Delete %d %s, without a local copy.\n", n, noun)
	}
	fmt.Fprintf(&b, "\nRepositories (%d):\n", n)
	anyForks := false
	for _, it := range items {
		// The visibility is shown as listed, lower-cased in ASCII, so an
		// unexpected value is visible. Redact first: lower-casing would stop a
		// secret from matching.
		now := text.Sanitize(asciiLower(text.Redact(it.Repo.Visibility, secrets))).String()
		fmt.Fprintf(&b, "  %s  %s", safeName(it.Repo.Owner+"/"+it.Repo.Name, secrets), now)
		if it.Repo.IsFork {
			b.WriteString("  fork")
		}
		if it.Repo.IsArchived {
			b.WriteString("  archived")
		}
		if hasForksWarning(it) {
			anyForks = true
			b.WriteString("  " + markForks)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if pv.Operation().Kind() == plan.KindDeleteWithCopy {
		b.WriteString(warnCopyTitle + "\n")
		for i, s := range warnCopy {
			fmt.Fprintf(&b, "  %d. %s\n", i+1, s)
		}
	} else {
		b.WriteString(lineNoCopy + "\n")
	}
	if anyForks {
		b.WriteString("\n" + warnForksTitle + "\n  " + warnForks + "\n")
	}
	return b.String()
}

// previewDelete shows the preview and asks for the confirmation (steps 9 and 10
// of plan §3.2). The preview is one write, without the prompt; the prompt follows
// after the discard that ask performs. A preview that is not a deletion, a
// deletion with a copy and no folder, or one with nothing to delete is an
// internal error (AC-32): the unset operation never reaches the preview. The
// folder shown is the one of the operation. ok is true only with a confirmed set.
func previewDelete(ctx context.Context, p *prompter, pv plan.Preview, secrets []string,
	stderr io.Writer) (conf plan.Confirmed, code int, ok bool) {
	op := pv.Operation()
	switch {
	case op.Kind() != plan.KindDelete && op.Kind() != plan.KindDeleteWithCopy,
		op.Kind() == plan.KindDeleteWithCopy && op.Folder() == "",
		!pv.HasEligible():
		fmt.Fprintln(stderr, crashMessage)
		return plan.Confirmed{}, ExitFailure, false
	}
	if _, err := io.WriteString(p.out, renderDeletePreview(pv, secrets)); err != nil {
		return plan.Confirmed{}, deleteDialog.terminalFailed(p, stderr), false
	}
	// One rule for everything before an accepted confirmation: a signal that
	// arrived while the preview was written cancels with exit 4.
	if ctx.Err() != nil {
		return plan.Confirmed{}, deleteDialog.cancelled(p, stderr), false
	}
	return deleteDialog.askConfirmation(ctx, p, deleteConfirmPrompt(pv.EligibleCount()), pv, stderr)
}
