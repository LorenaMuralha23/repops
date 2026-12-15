package cli

import (
	"encoding/base64"
	"errors"
	"go/parser"
	"go/token"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

func entryOf(id int64, o status.Outcome, reason exec.Reason) exec.Entry {
	return exec.Entry{Repo: model.RepoSnapshot{ID: id, Owner: "owner", Name: "repo-" + strconv.FormatInt(id, 10)},
		Outcome: o, Reason: reason}
}

// linesOf splits a report into lines; the report ends with a line feed.
func linesOf(t *testing.T, out string) []string {
	t.Helper()
	if !strings.HasSuffix(out, "\n") {
		t.Error("the report does not end with a line feed")
	}
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

func indexOf(lines []string, want string) int {
	for i, l := range lines {
		if l == want {
			return i
		}
	}
	return -1
}

func count(lines []string, want string) int {
	n := 0
	for _, l := range lines {
		if l == want {
			n++
		}
	}
	return n
}

// block returns the lines of the entry of name: those after its name line up to
// the next line with a shorter indent.
func block(lines []string, name string) []string {
	at := indexOf(lines, "  "+name)
	if at < 0 {
		return nil
	}
	var b []string
	for _, l := range lines[at+1:] {
		if !strings.HasPrefix(l, "      ") {
			break
		}
		b = append(b, l)
	}
	return b
}

var resetAt = time.Date(2026, 12, 9, 13, 30, 0, 0, time.FixedZone("UTC-3", -3*3600))

// A report with all five outcomes, a rate-limit stop with a reset time and a
// copy.
func fullReport() exec.Report {
	succeeded1 := entryOf(1, status.Succeeded, "")
	succeeded1.CopyPath = "/backups/repo-1"
	succeeded2 := entryOf(2, status.Succeeded, "")
	skipped := entryOf(3, status.Skipped, "already private")
	failedCopy := entryOf(4, status.Failed, exec.ReasonCopyFailed)
	failedCopy.Detail = exec.Detail{Phrase: exec.PhraseLocal, Text: text.Sanitize("permission denied")}
	failedCopy.IncompleteFolder = "/backups/repo-4.repops-incomplete"
	// A stray value: the field belongs to a rate limit only.
	failedCopy.Retry = exec.Retry{At: resetAt}
	deleteFailed := entryOf(5, status.Failed, exec.ReasonRateLimit)
	deleteFailed.CopyPath = "/backups/repo-5"
	deleteFailed.Retry = exec.Retry{At: resetAt}
	unknown := entryOf(6, status.Unknown, exec.ReasonVerify)
	unknown.Detail = exec.Detail{Phrase: exec.Phrase(exec.ReasonRateLimit)}
	unknown.Retry = exec.Retry{At: resetAt}
	notRun1 := entryOf(7, status.NotExecuted, exec.ReasonRateLimit)
	notRun1.Retry = exec.Retry{At: resetAt}
	notRun2 := entryOf(8, status.NotExecuted, exec.ReasonRateLimit)
	notRun2.Retry = exec.Retry{At: resetAt}
	return exec.Report{
		Entries: []exec.Entry{succeeded1, succeeded2, skipped, failedCopy, deleteFailed, unknown, notRun1, notRun2},
		Stop:    exec.Stop{Reason: exec.ReasonRateLimit, Retry: exec.Retry{At: resetAt}},
	}
}

// UC-06 AC-18: one entry per repository, grouping, order, totals with zeros,
// the notice and the next steps.
func TestReportLayout(t *testing.T) {
	out := renderReportFor("linux", fullReport())
	lines := linesOf(t, out)

	t.Run("notice first, with the reset time in UTC", func(t *testing.T) {
		if lines[0] != "Stopped: rate limit reached" || lines[1] != "  retry after: 2026-12-09T16:30:00Z" {
			t.Errorf("first lines: %q", lines[:2])
		}
	})
	t.Run("groups in order, restore before totals", func(t *testing.T) {
		order := []string{"Succeeded (2)", "Skipped (1)", "Failed (2)", "Unknown (1)", "Not executed (not started) (2)",
			"Next steps", "Restore and re-publish a copy:", "Totals"}
		last := -1
		for _, h := range order {
			at := indexOf(lines, h)
			if at <= last {
				t.Errorf("%q at line %d, after line %d", h, at, last)
			}
			last = at
		}
	})
	t.Run("one entry per repository", func(t *testing.T) {
		for id := 1; id <= 8; id++ {
			if n := count(lines, "  owner/repo-"+strconv.Itoa(id)); n != 1 {
				t.Errorf("repository %d: %d entries", id, n)
			}
		}
	})
	t.Run("reason and detail are separate lines", func(t *testing.T) {
		got := block(lines, "owner/repo-4")
		want := []string{"      reason: local copy failed", "      detail: local file system error: permission denied",
			"      incomplete copy folder: /backups/repo-4.repops-incomplete (not a copy)"}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("entry 4:\n%q\nwant\n%q", got, want)
		}
		for _, l := range got {
			if strings.Contains(l, "local copy failed") && strings.Contains(l, "local file system error") {
				t.Errorf("reason and detail are joined: %q", l)
			}
		}
	})
	t.Run("retry after only for a rate limit", func(t *testing.T) {
		for id, want := range map[int]bool{1: false, 2: false, 3: false, 4: false, 5: true, 6: true, 7: true, 8: true} {
			got := strings.Contains(strings.Join(block(lines, "owner/repo-"+strconv.Itoa(id)), "\n"),
				"      retry after: 2026-12-09T16:30:00Z")
			if got != want {
				t.Errorf("repository %d: retry after shown = %v", id, got)
			}
		}
		if got := block(lines, "owner/repo-6"); strings.Join(got, "|") !=
			"      reason: verify on GitHub|      detail: rate limit reached|      retry after: 2026-12-09T16:30:00Z" {
			t.Errorf("entry 6: %q", got)
		}
	})
	t.Run("copy paths", func(t *testing.T) {
		if got := block(lines, "owner/repo-1"); strings.Join(got, "|") != "      local copy: /backups/repo-1" {
			t.Errorf("entry 1: %q", got)
		}
		if got := block(lines, "owner/repo-5"); !strings.Contains(strings.Join(got, "|"), "      local copy: /backups/repo-5") {
			t.Errorf("entry 5: %q", got)
		}
		// An incomplete folder is never shown as a copy and never in the commands.
		if strings.Contains(out, "local copy: /backups/repo-4") || strings.Contains(out, "'/backups/repo-4") {
			t.Error("the incomplete folder is shown as a copy")
		}
	})
	t.Run("skipped shows its reason", func(t *testing.T) {
		if got := block(lines, "owner/repo-3"); strings.Join(got, "|") != "      reason: already private" {
			t.Errorf("entry 3: %q", got)
		}
	})
	t.Run("totals", func(t *testing.T) {
		at := indexOf(lines, "Totals")
		got := strings.Join(lines[at+1:], "|")
		want := "  succeeded: 2|  skipped: 1|  failed: 2|  unknown: 1|  not executed (not started): 2"
		if got != want {
			t.Errorf("totals %q, want %q", got, want)
		}
	})
	t.Run("one next step per cause", func(t *testing.T) {
		at, end := indexOf(lines, "Next steps"), indexOf(lines, "Restore and re-publish a copy:")
		got := lines[at+1 : end-1]
		want := []string{
			"  - rate limit reached: run again after the retry-after time, when it is known.",
			"  - local copy failed: fix the cause in the detail; remove an incomplete folder yourself (RepOps never reuses or deletes it), checking its content before removing it; run again.",
			"  - verify on GitHub: verify on GitHub before running again.",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("next steps:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("restore text once, from the first copy", func(t *testing.T) {
		if n := strings.Count(out, "git clone "); n != 1 {
			t.Errorf("%d clone commands", n)
		}
		if !strings.Contains(out, "git clone '/backups/repo-1' NEW_FOLDER\n") {
			t.Errorf("no command for the first copy:\n%s", out)
		}
	})
}

// UC-06 section 4.12: empty groups are omitted and totals still show zeros.
func TestReportZerosAndEmptyGroups(t *testing.T) {
	out := renderReportFor("linux", exec.Report{Entries: []exec.Entry{entryOf(1, status.Succeeded, "")}})
	lines := linesOf(t, out)
	for _, h := range []string{"Skipped", "Failed", "Unknown", "Not executed", "Next steps", "Restore", "Stopped"} {
		if strings.Contains(out, h) {
			t.Errorf("the report mentions %q:\n%s", h, out)
		}
	}
	at := indexOf(lines, "Totals")
	got := strings.Join(lines[at+1:], "|")
	if got != "  succeeded: 1|  skipped: 0|  failed: 0|  unknown: 0|  not executed (not started): 0" {
		t.Errorf("totals %q", got)
	}
	// No repository was processed: the report is still shown (D-035).
	empty := renderReportFor("linux", exec.Report{})
	if !strings.Contains(empty, "Totals\n  succeeded: 0\n") {
		t.Errorf("empty report:\n%s", empty)
	}
}

// D-058: the notice is shown when the report has a stop, and only then.
func TestReportNotice(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop exec.Stop
		want string
	}{
		{"none", exec.Stop{}, ""},
		{"interrupted", exec.Stop{Reason: exec.ReasonInterrupted}, "Stopped: interrupted"},
		{"output failed", exec.Stop{Reason: exec.ReasonOutputFailed}, "Stopped: output failed"},
		{"credential rejected", exec.Stop{Reason: exec.ReasonCredentialRejected}, "Stopped: credential rejected"},
		{"rate limit with a wait", exec.Stop{Reason: exec.ReasonRateLimit, Retry: exec.Retry{Wait: 90 * time.Second}},
			"Stopped: rate limit reached\n  retry after: 1m30s"},
		{"rate limit with neither", exec.Stop{Reason: exec.ReasonRateLimit}, "Stopped: rate limit reached"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := renderReportFor("linux", exec.Report{Entries: []exec.Entry{entryOf(1, status.Succeeded, "")}, Stop: tc.stop})
			if tc.want == "" {
				if strings.Contains(out, "Stopped") {
					t.Errorf("a notice without a stop:\n%s", out)
				}
				return
			}
			if !strings.HasPrefix(out, tc.want+"\n") {
				t.Errorf("report starts %q, want %q", out[:min(len(out), len(tc.want)+1)], tc.want)
			}
			if tc.stop.Retry == (exec.Retry{}) && strings.Contains(out, "retry after") {
				t.Error("retry after without a value")
			}
		})
	}
}

// Every cause of UC-06 section 6 has its next step, once, and a repeated cause
// does not repeat it.
func TestReportNextSteps(t *testing.T) {
	reasons := []exec.Reason{exec.ReasonCredentialRejected, exec.ReasonCredentialNotSaved, exec.ReasonCredentialUnreadable,
		exec.ReasonCredentialChanged, exec.ReasonInsufficientPermission, exec.ReasonRateLimit, exec.ReasonAccessRestricted,
		exec.ReasonChangedSincePreview, exec.ReasonRevalidationFailed, exec.ReasonCopyFailed, exec.ReasonForbidden,
		exec.ReasonRefused, exec.ReasonNetwork, exec.ReasonNotFound, exec.ReasonNotApplied, exec.ReasonInterrupted,
		exec.ReasonInternalError, exec.ReasonOutputFailed, exec.ReasonVerify}
	var r exec.Report
	for i, reason := range reasons {
		o := status.Failed
		if i%2 == 1 {
			o = status.NotExecuted
		}
		r.Entries = append(r.Entries, entryOf(int64(i+1), o, reason), entryOf(int64(i+100), o, reason))
	}
	lines := linesOf(t, renderReportFor("linux", r))
	for _, reason := range reasons {
		n := 0
		for _, l := range lines {
			if strings.HasPrefix(l, "  - "+string(reason)+": ") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%q: %d next steps", reason, n)
		}
	}
	// The credential causes say to log in again.
	for _, l := range lines {
		for _, c := range reasons[:4] {
			if strings.HasPrefix(l, "  - "+string(c)+": ") && !strings.Contains(l, "log in again") {
				t.Errorf("no log-in step: %q", l)
			}
		}
	}
	// A skipped repository and a success need no next step.
	quiet := renderReportFor("linux", exec.Report{Entries: []exec.Entry{
		entryOf(1, status.Succeeded, ""), entryOf(2, status.Skipped, "archived")}})
	if strings.Contains(quiet, "Next steps") {
		t.Error("next steps for a clean report")
	}
}

// An outcome that is none of the five is shown, not hidden, and never counted
// as a success; a missing reason is shown too.
func TestReportUnrecognizedOutcome(t *testing.T) {
	zero := entryOf(1, 0, "")
	odd := entryOf(2, status.Outcome(99), "x")
	noReason := entryOf(3, status.Failed, "")
	lines := linesOf(t, renderReportFor("linux", exec.Report{Entries: []exec.Entry{zero, odd, noReason}}))
	if indexOf(lines, "Unrecognized outcome (2)") < 0 || count(lines, "  owner/repo-1") != 1 || count(lines, "  owner/repo-2") != 1 {
		t.Errorf("lines: %q", lines)
	}
	if got := block(lines, "owner/repo-3"); strings.Join(got, "|") != "      reason: none given" {
		t.Errorf("entry 3: %q", got)
	}
	at := indexOf(lines, "Totals")
	if got := strings.Join(lines[at+1:], "|"); !strings.Contains(got, "succeeded: 0") || !strings.Contains(got, "unrecognized outcome: 2") ||
		!strings.Contains(got, "failed: 1") {
		t.Errorf("totals %q", got)
	}
}

// UC-06 section 6 as amended by D-064: the two next-step wordings, exactly.
func TestReportAmendedNextSteps(t *testing.T) {
	for _, tc := range []struct {
		reason exec.Reason
		want   string
	}{
		{exec.ReasonNotApplied, "  - change not applied: check on GitHub before running again: the change may still be applied later; " +
			"for a deletion, keep the local copy until you have verified the deletion on GitHub."},
		{exec.ReasonCopyFailed, "  - local copy failed: fix the cause in the detail; remove an incomplete folder yourself " +
			"(RepOps never reuses or deletes it), checking its content before removing it; run again."},
	} {
		lines := linesOf(t, renderReportFor("linux", exec.Report{Entries: []exec.Entry{entryOf(1, status.Failed, tc.reason)}}))
		if indexOf(lines, tc.want) < 0 {
			t.Errorf("%s: no line %q in:\n%s", tc.reason, tc.want, strings.Join(lines, "\n"))
		}
	}
}

// UC-06 AC-19: an incomplete folder is never a copy; no verified copy, no
// restore text; a destination with a space is quoted.
func TestReportRestoreText(t *testing.T) {
	onlyIncomplete := entryOf(1, status.Failed, exec.ReasonCopyFailed)
	onlyIncomplete.IncompleteFolder = "/backups/a.repops-incomplete"
	out := renderReportFor("linux", exec.Report{Entries: []exec.Entry{onlyIncomplete}})
	if strings.Contains(out, "git ") || strings.Contains(out, "Restore") {
		t.Errorf("restore text without a verified copy:\n%s", out)
	}
	withSpace := entryOf(1, status.Failed, exec.ReasonNotApplied)
	withSpace.CopyPath = "/my backups/repo 1"
	out = renderReportFor("linux", exec.Report{Entries: []exec.Entry{withSpace}})
	if !strings.Contains(out, "git clone '/my backups/repo 1' NEW_FOLDER") {
		t.Errorf("space not quoted:\n%s", out)
	}
	win := entryOf(1, status.Failed, exec.ReasonNotApplied)
	win.CopyPath = `C:\my backups\repo 1`
	out = renderReportFor("windows", exec.Report{Entries: []exec.Entry{win}})
	if !strings.Contains(out, `git clone "C:\my backups\repo 1" NEW_FOLDER`) {
		t.Errorf("windows:\n%s", out)
	}
	if !strings.Contains(out, `git "--git-dir=C:\my backups\repo 1" push NEW_REMOTE_URL --all`) ||
		!strings.Contains(out, `git "--git-dir=C:\my backups\repo 1" push NEW_REMOTE_URL --tags`) || strings.Contains(out, "git -C") {
		t.Errorf("windows re-publish lines:\n%s", out)
	}
	// A relative path is never written as a path.
	rel := entryOf(1, status.Failed, exec.ReasonNotApplied)
	rel.CopyPath = "backups/repo"
	out = renderReportFor("linux", exec.Report{Entries: []exec.Entry{rel}})
	if !strings.Contains(out, "git clone COPY_PATH NEW_FOLDER") || strings.Contains(out, "'backups/repo'") {
		t.Errorf("relative path:\n%s", out)
	}
}

// credential values of a run and their forms, as an attacker or a careless
// message could carry them.
const (
	reportAccess  = "sentinel-access-1234567890"
	reportRefresh = "sentinel-refresh-abcdefghij"
)

func forms(secret string) []string {
	var all []string
	for _, p := range []string{"", "x-access-token:"} {
		v := p + secret
		all = append(all, v, base64.StdEncoding.EncodeToString([]byte(v)), base64.RawStdEncoding.EncodeToString([]byte(v)),
			base64.URLEncoding.EncodeToString([]byte(v)), base64.RawURLEncoding.EncodeToString([]byte(v)))
	}
	return append(all, url.QueryEscape(secret+" &+/"))
}

// hasHostile reports a control, format or separator character other than line
// feed in the report.
func hasHostile(s string) (rune, bool) {
	for _, r := range s {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)) {
			return r, true
		}
	}
	return 0, false
}

// UC-06 AC-22: hostile text and credentials in every untrusted field.
func TestReportHostileText(t *testing.T) {
	esc, rlo, lf := cp(0x1b), cp(0x202e), "\n"
	hostile := func(kind string) string {
		return "x" + esc + "[31m" + lf + "  evil/inject" + lf + "      reason: forged" + "\r" + rlo + "end " + kind
	}
	creds := []ports.Secret{ports.NewSecret(reportAccess), ports.NewSecret(reportRefresh), {}}
	leaks := append(forms(reportAccess), forms(reportRefresh)...)
	withLeaks := func(kind string) string {
		return kind + " " + strings.Join(leaks, " ") + " " + hostile(kind)
	}

	e1 := exec.Entry{Repo: model.RepoSnapshot{ID: 1, Owner: withLeaks("owner"), Name: withLeaks("name")},
		Outcome: status.Failed, Reason: exec.Reason(withLeaks("reason")),
		Detail:   exec.Detail{Phrase: exec.Phrase(withLeaks("phrase")), Text: text.Sanitize(withLeaks("detail"))},
		CopyPath: "/backups/" + reportAccess + "/" + hostile("copy"), IncompleteFolder: "/backups/" + reportRefresh + hostile("incomplete")}
	e2 := exec.Entry{Repo: model.RepoSnapshot{ID: 2, Owner: "owner", Name: "ok"}, Outcome: status.Succeeded,
		CopyPath: "/backups/ok " + reportRefresh}
	e3 := exec.Entry{Repo: model.RepoSnapshot{ID: 3, Owner: "owner", Name: "n3"}, Outcome: status.NotExecuted,
		Reason: exec.ReasonRateLimit, Retry: exec.Retry{At: resetAt}}
	r := exec.Report{Entries: []exec.Entry{e1, e2, e3}, Credentials: creds,
		Stop: exec.Stop{Reason: exec.Reason(withLeaks("stop")), Retry: exec.Retry{At: resetAt}}}

	for _, goos := range []string{"linux", "windows"} {
		out := renderReportFor(goos, r)
		for _, leak := range leaks {
			if strings.Contains(out, leak) {
				t.Errorf("%s: the report holds %q", goos, leak)
			}
		}
		for _, secret := range []string{reportAccess, reportRefresh} {
			if strings.Contains(out, secret) {
				t.Errorf("%s: the report holds a raw credential", goos)
			}
		}
		if r, bad := hasHostile(out); bad {
			t.Errorf("%s: raw character U+%04X in the report", goos, r)
		}
		lines := linesOf(t, out)
		// The hostile text stays inside its own line.
		if indexOf(lines, "  evil/inject") >= 0 || indexOf(lines, "      reason: forged") >= 0 {
			t.Errorf("%s: a forged line:\n%s", goos, out)
		}
		for _, l := range lines {
			if strings.HasPrefix(l, "      reason: forged") || strings.HasPrefix(l, "evil/") {
				t.Errorf("%s: forged line %q", goos, l)
			}
		}
		// One reason line for each entry that is not a success, and one name line
		// for each entry: the hostile one stays one entry.
		reasons, names := 0, 0
		for _, l := range lines {
			if strings.HasPrefix(l, "      reason: ") {
				reasons++
			}
			if strings.HasPrefix(l, "  owner") || strings.HasPrefix(l, "  owner/") {
				names++
			}
		}
		if reasons != 2 {
			t.Errorf("%s: %d reason lines, want 2", goos, reasons)
		}
		if names != 3 {
			t.Errorf("%s: %d entry lines, want 3", goos, names)
		}
		// The hostile paths are never used as a command path.
		if strings.Contains(out, "git clone '/backups/") && strings.Contains(out, reportAccess) {
			t.Errorf("%s: a changed path was written into a command", goos)
		}
		if !strings.Contains(out, "[REDACTED]") {
			t.Errorf("%s: nothing was redacted", goos)
		}
	}
}

// The credentials of Report.Credentials are the ones redacted: nothing else
// holds them. A secret known only there, in a shape that no token pattern
// matches, must disappear; without it the text stays as it is.
func TestReportRedactsWithTheCredentialsOfTheRun(t *testing.T) {
	entry := entryOf(1, status.Failed, exec.ReasonRefused)
	entry.Detail = exec.Detail{Text: text.Sanitize("denied for " + reportAccess)}
	with := renderReportFor("linux", exec.Report{Entries: []exec.Entry{entry}, Credentials: []ports.Secret{ports.NewSecret(reportAccess)}})
	if strings.Contains(with, reportAccess) || !strings.Contains(with, "      detail: denied for [REDACTED]\n") {
		t.Errorf("not redacted:\n%s", with)
	}
	without := renderReportFor("linux", exec.Report{Entries: []exec.Entry{entry}})
	if !strings.Contains(without, reportAccess) {
		t.Error("the test does not show that the credentials are what redacts")
	}
	// A GitHub token shape is redacted even when it is not a credential of the run.
	entry.Detail = exec.Detail{Text: text.Sanitize("echo ghp_ABCDEFGHIJ1234567890")}
	if out := renderReportFor("linux", exec.Report{Entries: []exec.Entry{entry}}); strings.Contains(out, "ghp_ABCDEFGHIJ") {
		t.Errorf("token shape:\n%s", out)
	}
}

type countingWriter struct {
	writes int
	buf    strings.Builder
	err    error
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.err != nil {
		return 0, w.err
	}
	return w.buf.Write(p)
}

// S-14: the report goes to the writer (standard output) in one write; a failure
// is returned.
func TestWriteReport(t *testing.T) {
	r := fullReport()
	w := &countingWriter{}
	if err := writeReport(w, r); err != nil || w.writes != 1 || w.buf.String() != renderReport(r) {
		t.Errorf("writes %d, error %v", w.writes, err)
	}
	failing := &countingWriter{err: errors.New("closed")}
	if err := writeReport(failing, r); err == nil {
		t.Error("a failed write was not reported")
	}
}

// S-14: RepOps writes the report to no file. The rendering files import neither
// "os" nor a file-writing package.
func TestReportCodeWritesNoFile(t *testing.T) {
	for _, name := range []string{"report.go", "restore.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			switch path := strings.Trim(imp.Path.Value, `"`); path {
			case "os", "io/ioutil", "path/filepath", "net", "net/http", "log", "os/exec":
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
}

// QA-V99: a stop reason that no entry carries still gets its next step, and the
// wait is written rounded to the second, or as it is under one second.
func TestReportStopReasonWithoutAnEntryGetsItsNextStep(t *testing.T) {
	out := renderReportFor("linux", exec.Report{
		Entries: []exec.Entry{entryOf(1, status.Succeeded, "")},
		Stop:    exec.Stop{Reason: exec.ReasonRateLimit},
	})
	if !strings.Contains(out, "  - rate limit reached: run again after the retry-after time") {
		t.Errorf("no next step for the stop reason:\n%s", out)
	}
}

func TestRetryTextRounding(t *testing.T) {
	for _, tc := range []struct {
		in   exec.Retry
		want string
	}{
		{exec.Retry{}, ""},
		{exec.Retry{Wait: 500 * time.Millisecond}, "500ms"},
		{exec.Retry{Wait: time.Second}, "1s"},
		{exec.Retry{Wait: 1400 * time.Millisecond}, "1s"},
		{exec.Retry{Wait: 1500 * time.Millisecond}, "2s"},
		{exec.Retry{Wait: 90 * time.Second}, "1m30s"},
		{exec.Retry{At: resetAt, Wait: time.Hour}, resetAt.UTC().Format(time.RFC3339)},
	} {
		if got := retryText(tc.in); got != tc.want {
			t.Errorf("retryText(%+v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
