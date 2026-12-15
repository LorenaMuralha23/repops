package cli

import (
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Report rendering (UC-06 §4.12, S-12, S-13, plan §7). The renderer turns the
// data of exec.Report into one text, which writeReport sends to the given
// writer in a single write (standard output; RepOps writes it to no file,
// S-14). Every name, message and path is redacted with the credentials of the
// run and then sanitized, whatever the adapters already did (AC-22). Reason,
// detail and retry after are separate labeled lines.

// reportGroups lists the groups in the order of §4.12 item 2.
var reportGroups = []struct {
	outcome status.Outcome
	heading string
}{
	{status.Succeeded, "Succeeded"},
	{status.Skipped, "Skipped"},
	{status.Failed, "Failed"},
	{status.Unknown, "Unknown"},
	{status.NotExecuted, "Not executed (not started)"},
}

// unrecognizedHeading holds an entry whose outcome is none of the five. It is
// shown, never hidden, and never counted as a success.
const unrecognizedHeading = "Unrecognized outcome"

const noReason = "none given"

// nextSteps are the lines of the UC-06 §6 table, in its order. A cause present
// in the report gets its line once.
var nextSteps = []struct {
	causes []exec.Reason
	step   string
}{
	{[]exec.Reason{exec.ReasonCredentialRejected, exec.ReasonCredentialNotSaved,
		exec.ReasonCredentialUnreadable, exec.ReasonCredentialChanged}, "log in again."},
	{[]exec.Reason{exec.ReasonInsufficientPermission}, "log in again and grant the permission."},
	{[]exec.Reason{exec.ReasonRateLimit}, "run again after the retry-after time, when it is known."},
	{[]exec.Reason{exec.ReasonAccessRestricted}, "check the account and the app authorization on GitHub."},
	{[]exec.Reason{exec.ReasonChangedSincePreview}, "run again to get a fresh list and preview."},
	{[]exec.Reason{exec.ReasonRevalidationFailed}, "check the detail, then run again."},
	{[]exec.Reason{exec.ReasonCopyFailed},
		"fix the cause in the detail; remove an incomplete folder yourself (RepOps never reuses or deletes it), checking its content before removing it; run again."},
	{[]exec.Reason{exec.ReasonForbidden, exec.ReasonRefused},
		"read GitHub's message and check the repository on GitHub."},
	{[]exec.Reason{exec.ReasonNetwork}, "check the connection, then run again."},
	{[]exec.Reason{exec.ReasonNotFound}, "check the repository on GitHub."},
	{[]exec.Reason{exec.ReasonNotApplied},
		"check on GitHub before running again: the change may still be applied later; for a deletion, keep the local copy until you have verified the deletion on GitHub."},
	{[]exec.Reason{exec.ReasonInterrupted, exec.ReasonInternalError, exec.ReasonOutputFailed},
		"check the entries, then run again for what is left."},
	{[]exec.Reason{exec.ReasonVerify}, "verify on GitHub before running again."},
}

// renderReport renders r for the system RepOps runs on.
func renderReport(r exec.Report) string { return renderReportFor(runtime.GOOS, r) }

// writeReport writes the rendered report with one Write call.
func writeReport(w io.Writer, r exec.Report) error {
	_, err := io.WriteString(w, renderReport(r))
	return err
}

// renderReportFor renders r with the restore commands for goos.
func renderReportFor(goos string, r exec.Report) string {
	var secrets []string
	for _, s := range r.Credentials {
		secrets = append(secrets, s.Reveal())
	}
	clean := func(s string) string { return text.Sanitize(text.Redact(s, secrets)).String() }

	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	// 1. The notice.
	if r.Stop.Reason != "" {
		line("Stopped: %s", clean(string(r.Stop.Reason)))
		if v := retryText(r.Stop.Retry); v != "" {
			line("  retry after: %s", clean(v))
		}
		line("")
	}

	// 2. The entries, grouped by outcome.
	counts := map[status.Outcome]int{}
	groups := map[status.Outcome][]exec.Entry{}
	var unrecognized []exec.Entry
	var copyPaths []string
	causes := map[exec.Reason]bool{r.Stop.Reason: r.Stop.Reason != ""}
	for _, e := range r.Entries {
		known := false
		for _, g := range reportGroups {
			known = known || g.outcome == e.Outcome
		}
		if known {
			groups[e.Outcome] = append(groups[e.Outcome], e)
			counts[e.Outcome]++
		} else {
			unrecognized = append(unrecognized, e)
		}
		if e.Outcome != status.Succeeded && e.Outcome != status.Skipped {
			causes[e.Reason] = true
		}
		if e.CopyPath != "" {
			copyPaths = append(copyPaths, e.CopyPath)
		}
	}
	entries := func(heading string, list []exec.Entry) {
		if len(list) == 0 {
			return
		}
		line("%s (%d)", heading, len(list))
		for _, e := range list {
			writeEntry(&b, e, clean)
		}
		line("")
	}
	for _, g := range reportGroups {
		entries(g.heading, groups[g.outcome])
	}
	entries(unrecognizedHeading, unrecognized)

	// 3. The next steps, once for each distinct cause.
	var steps []string
	for _, n := range nextSteps {
		for _, c := range n.causes {
			if causes[c] {
				steps = append(steps, fmt.Sprintf("  - %s: %s", c, n.step))
			}
		}
	}
	if len(steps) > 0 {
		line("Next steps")
		for _, s := range steps {
			line("%s", s)
		}
		line("")
	}

	// 4. The restore text, once, only with a verified copy.
	if lines := restoreLines(goos, copyPaths, clean); len(lines) > 0 {
		for _, l := range lines {
			line("%s", l)
		}
		line("")
	}

	// 5. The totals: all five outcomes, zeros included.
	line("Totals")
	line("  succeeded: %d", counts[status.Succeeded])
	line("  skipped: %d", counts[status.Skipped])
	line("  failed: %d", counts[status.Failed])
	line("  unknown: %d", counts[status.Unknown])
	line("  not executed (not started): %d", counts[status.NotExecuted])
	if len(unrecognized) > 0 {
		line("  unrecognized outcome: %d", len(unrecognized))
	}
	return b.String()
}

// writeEntry writes one entry: the full name, then labeled lines.
func writeEntry(b *strings.Builder, e exec.Entry, clean func(string) string) {
	line := func(format string, args ...any) { fmt.Fprintf(b, format+"\n", args...) }
	line("  %s", clean(e.Repo.Owner+"/"+e.Repo.Name))
	if e.Outcome != status.Succeeded {
		reason := clean(string(e.Reason))
		if e.Reason == "" {
			reason = noReason
		}
		line("      reason: %s", reason)
		if d := detailText(e.Detail); d != "" {
			line("      detail: %s", clean(d))
		}
		if e.Reason == exec.ReasonRateLimit || e.Detail.Phrase == exec.Phrase(exec.ReasonRateLimit) {
			if v := retryText(e.Retry); v != "" {
				line("      retry after: %s", clean(v))
			}
		}
	}
	if e.CopyPath != "" {
		line("      local copy: %s", clean(e.CopyPath))
	}
	if e.IncompleteFolder != "" {
		line("      incomplete copy folder: %s (not a copy)", clean(e.IncompleteFolder))
	}
}

// detailText joins the phrase and the text of a detail (UC-06 §4.11, S-8): a
// phrase, a phrase then ": " and text, or the text alone.
func detailText(d exec.Detail) string {
	switch {
	case d.Phrase == "":
		return d.Text.String()
	case d.Text.IsEmpty():
		return string(d.Phrase)
	default:
		return string(d.Phrase) + ": " + d.Text.String()
	}
}

// retryText is the retry-after value: the reset time in UTC (RFC 3339) or the
// wait; empty when GitHub gave neither.
func retryText(r exec.Retry) string {
	switch {
	case !r.At.IsZero():
		return r.At.UTC().Format(time.RFC3339)
	case r.Wait > 0:
		if r.Wait >= time.Second {
			return r.Wait.Round(time.Second).String()
		}
		return r.Wait.String()
	default:
		return ""
	}
}
