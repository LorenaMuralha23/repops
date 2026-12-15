package cli

import (
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// cp builds a string from code points, so that the source holds no raw
// hostile character.
func cp(runes ...rune) string { return string(runes) }

var (
	psSingle = []rune{0x27, 0x2018, 0x2019, 0x201a, 0x201b}
	psDouble = []rune{0x201c, 0x201d, 0x201e}
)

// identity is a clean function for paths with nothing to change.
func identity(s string) string { return s }

// sanitizing is the clean function of the renderer without credentials.
func sanitizing(s string) string { return text.Sanitize(text.Redact(s, nil)).String() }

// UC-06 plan section 7.1: the form of every case.
func TestQuotePath(t *testing.T) {
	for _, tc := range []struct {
		name, goos, path string
		want             string
		kind             quoteKind
	}{
		{"posix plain", "linux", "/backups/repo", "'/backups/repo'", quotePOSIX},
		{"posix space", "darwin", "/my backups/a b", "'/my backups/a b'", quotePOSIX},
		{"posix quote", "linux", "/a'b", `'/a'\''b'`, quotePOSIX},
		{"posix two quotes", "linux", "/a''b", `'/a'\'''\''b'`, quotePOSIX},
		{"posix metacharacters", "linux", "/a$b`c;d&e|f(g)h", "'/a$b`c;d&e|f(g)h'", quotePOSIX},
		{"posix dash name", "linux", "/backups/-rf", "'/backups/-rf'", quotePOSIX},
		{"posix relative", "linux", "backups/repo", copyPlaceholder, quotePlaceholder},
		{"posix option", "linux", "-rf", copyPlaceholder, quotePlaceholder},
		{"posix empty", "linux", "", copyPlaceholder, quotePlaceholder},
		{"windows plain", "windows", `C:\backups\repo`, `"C:\backups\repo"`, quoteWindowsDouble},
		{"windows space", "windows", `C:\my backups\a b`, `"C:\my backups\a b"`, quoteWindowsDouble},
		{"windows slash drive", "windows", `C:/backups/repo`, `"C:/backups/repo"`, quoteWindowsDouble},
		{"windows unc", "windows", `\\server\share\a b`, `"\\server\share\a b"`, quoteWindowsDouble},
		{"windows metacharacters", "windows", `C:\a&b;c(d)^e!f`, `"C:\a&b;c(d)^e!f"`, quoteWindowsDouble},
		{"windows smart single quote", "windows", `C:\a` + cp(0x2019) + `b`, `"C:\a` + cp(0x2019) + `b"`, quoteWindowsDouble},
		{"windows dollar", "windows", `C:\a$b`, `'C:\a$b'`, quotePowerShell},
		{"windows backtick", "windows", "C:\\a`b", "'C:\\a`b'", quotePowerShell},
		{"windows percent", "windows", `C:\a%PATH%b`, `'C:\a%PATH%b'`, quotePowerShell},
		{"windows ascii single quote alone", "windows", `C:\a'b`, `"C:\a'b"`, quoteWindowsDouble},
		{"windows ascii single quote with dollar", "windows", `C:\a$'b`, `'C:\a$''b'`, quotePowerShell},
		{"windows U+2018 alone", "windows", `C:\a` + cp(0x2018) + `b`, `"C:\a` + cp(0x2018) + `b"`, quoteWindowsDouble},
		{"windows U+2018", "windows", `C:\a$` + cp(0x2018) + `b`, `'C:\a$` + cp(0x2018, 0x2018) + `b'`, quotePowerShell},
		{"windows U+2019", "windows", `C:\a$` + cp(0x2019) + `b`, `'C:\a$` + cp(0x2019, 0x2019) + `b'`, quotePowerShell},
		{"windows U+201A", "windows", `C:\a$` + cp(0x201a) + `b`, `'C:\a$` + cp(0x201a, 0x201a) + `b'`, quotePowerShell},
		{"windows U+201B", "windows", `C:\a$` + cp(0x201b) + `b`, `'C:\a$` + cp(0x201b, 0x201b) + `b'`, quotePowerShell},
		{"windows U+201C", "windows", `C:\a` + cp(0x201c) + `b`, `'C:\a` + cp(0x201c) + `b'`, quotePowerShell},
		{"windows U+201D", "windows", `C:\a` + cp(0x201d) + `b`, `'C:\a` + cp(0x201d) + `b'`, quotePowerShell},
		{"windows U+201E", "windows", `C:\a` + cp(0x201e) + `b`, `'C:\a` + cp(0x201e) + `b'`, quotePowerShell},
		{"windows U+201F is not a quote", "windows", `C:\a` + cp(0x201f) + `b`, `"C:\a` + cp(0x201f) + `b"`, quoteWindowsDouble},
		{"windows ascii double quote", "windows", `C:\a"b`, copyPlaceholder, quotePlaceholder},
		{"windows ascii double quote with dollar", "windows", `C:\a"$b`, copyPlaceholder, quotePlaceholder},
		{"windows trailing backslash", "windows", `C:\backups\`, copyPlaceholder, quotePlaceholder},
		{"windows trailing backslash, powershell form", "windows", `C:\a$b\`, copyPlaceholder, quotePlaceholder},
		{"windows relative", "windows", `backups\repo`, copyPlaceholder, quotePlaceholder},
		{"windows rooted without drive", "windows", `\backups\repo`, copyPlaceholder, quotePlaceholder},
		{"windows posix path", "windows", `/backups/repo`, copyPlaceholder, quotePlaceholder},
		{"windows option", "windows", `-rf`, copyPlaceholder, quotePlaceholder},
		{"windows empty unc", "windows", `\\`, copyPlaceholder, quotePlaceholder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, kind := quotePath(tc.goos, tc.path, tc.path)
			if got != tc.want || kind != tc.kind {
				t.Errorf("quotePath = %q (kind %d); want %q (kind %d)", got, kind, tc.want, tc.kind)
			}
		})
	}
}

// A path that redaction or sanitizing would change is never written: the shell
// would get something other than the path.
func TestQuotePathRefusesAChangedPath(t *testing.T) {
	secret := "sentinel-token-value"
	redacting := func(s string) string { return text.Sanitize(text.Redact(s, []string{secret})).String() }
	for _, tc := range []struct{ name, goos, path string }{
		{"newline", "linux", "/a\nb"},
		{"escape", "linux", "/a\x1b[31mb"},
		{"nul", "linux", "/a\x00b"},
		{"tab", "linux", "/a\tb"},
		{"bidi override", "linux", "/a" + cp(0x202e) + "b"},
		{"line separator", "linux", "/a" + cp(0x2028) + "b"},
		{"invalid utf-8", "linux", "/a\xffb"},
		{"secret", "linux", "/backups/" + secret},
		{"token shape", "linux", "/backups/ghp_abcdefghijklmnop"},
		{"windows newline", "windows", "C:\\a\nb"},
		{"windows secret", "windows", `C:\backups\` + secret},
		{"windows bidi", "windows", `C:\a` + cp(0x202e) + `b`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, kind := quotePath(tc.goos, tc.path, redacting(tc.path)); got != copyPlaceholder || kind != quotePlaceholder {
				t.Errorf("quotePath = %q (kind %d); want the placeholder", got, kind)
			}
		})
	}
	// The same path with nothing to change is written.
	if _, kind := quotePath("linux", "/backups/plain", redacting("/backups/plain")); kind != quotePOSIX {
		t.Error("a plain path was refused")
	}
}

// D-9: the --git-dir argument is one token; the quote kind is decided on the
// path and the token is wrapped afterwards (QA-P5-4: never through the
// absolute-path check of the whole argument).
func TestQuoteGitDir(t *testing.T) {
	for _, tc := range []struct {
		name, goos, path string
		want             string
		kind             quoteKind
	}{
		{"posix plain", "linux", "/backups/repo", "'--git-dir=/backups/repo'", quotePOSIX},
		{"posix space", "linux", "/my backups/a b", "'--git-dir=/my backups/a b'", quotePOSIX},
		{"posix quote", "linux", "/a'b", `'--git-dir=/a'\''b'`, quotePOSIX},
		{"windows plain", "windows", `C:\backups\repo`, `"--git-dir=C:\backups\repo"`, quoteWindowsDouble},
		{"windows space", "windows", `C:\my backups\a b`, `"--git-dir=C:\my backups\a b"`, quoteWindowsDouble},
		{"windows unc", "windows", `\\server\share\a b`, `"--git-dir=\\server\share\a b"`, quoteWindowsDouble},
		{"windows dollar", "windows", `C:\a$b`, `'--git-dir=C:\a$b'`, quotePowerShell},
		{"windows percent", "windows", `C:\a%b`, `'--git-dir=C:\a%b'`, quotePowerShell},
		{"windows dollar and single quote", "windows", `C:\a$'b`, `'--git-dir=C:\a$''b'`, quotePowerShell},
		{"windows U+2019 with dollar", "windows", `C:\a$` + cp(0x2019) + `b`, `'--git-dir=C:\a$` + cp(0x2019, 0x2019) + `b'`, quotePowerShell},
		{"windows U+201C", "windows", `C:\a` + cp(0x201c) + `b`, `'--git-dir=C:\a` + cp(0x201c) + `b'`, quotePowerShell},
		{"windows ascii double quote", "windows", `C:\a"b`, "--git-dir=" + copyPlaceholder, quotePlaceholder},
		{"windows trailing backslash", "windows", `C:\backups\`, "--git-dir=" + copyPlaceholder, quotePlaceholder},
		{"posix relative", "linux", "backups/repo", "--git-dir=" + copyPlaceholder, quotePlaceholder},
		{"posix empty", "linux", "", "--git-dir=" + copyPlaceholder, quotePlaceholder},
		{"windows option", "windows", "-rf", "--git-dir=" + copyPlaceholder, quotePlaceholder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, kind := quoteGitDir(tc.goos, tc.path, tc.path)
			if got != tc.want || kind != tc.kind {
				t.Errorf("quoteGitDir = %q (kind %d); want %q (kind %d)", got, kind, tc.want, tc.kind)
			}
			// The same decision as for the bare path.
			if _, pk := quotePath(tc.goos, tc.path, tc.path); pk != kind {
				t.Errorf("kind %d differs from the path's kind %d", kind, pk)
			}
		})
	}
	// A path that redaction would change is never written, in any form.
	if got, kind := quoteGitDir("linux", "/a\nb", "/a b"); got != "--git-dir="+copyPlaceholder || kind != quotePlaceholder {
		t.Errorf("changed path: %q (kind %d)", got, kind)
	}
}

func TestIsAbsolutePath(t *testing.T) {
	for _, tc := range []struct {
		goos, path string
		want       bool
	}{
		{"linux", "/", true}, {"linux", "/a", true}, {"linux", "a", false}, {"linux", "", false},
		{"linux", "-a", false}, {"linux", `C:\a`, false},
		{"windows", `C:\a`, true}, {"windows", `c:/a`, true}, {"windows", `C:`, false}, {"windows", `C:a`, false},
		{"windows", `1:\a`, false}, {"windows", `\\s\h`, true}, {"windows", `\\`, false}, {"windows", `\\\a`, false},
		{"windows", `\a`, false}, {"windows", "/a", false}, {"windows", `a\b`, false},
	} {
		if got := isAbsolutePath(tc.goos, tc.path); got != tc.want {
			t.Errorf("isAbsolutePath(%s, %q) = %v", tc.goos, tc.path, got)
		}
	}
}

func TestRestoreLines(t *testing.T) {
	t.Run("no copy, no text", func(t *testing.T) {
		if got := restoreLines("linux", nil, identity); got != nil {
			t.Errorf("lines = %q", got)
		}
	})
	t.Run("the first path that can be quoted", func(t *testing.T) {
		lines := strings.Join(restoreLines("linux", []string{"relative/path", "/backups/a b", "/backups/other"}, identity), "\n")
		for _, want := range []string{
			"git clone '/backups/a b' NEW_FOLDER",
			"git '--git-dir=/backups/a b' push NEW_REMOTE_URL --all",
			"git '--git-dir=/backups/a b' push NEW_REMOTE_URL --tags",
			"Any copy path listed above can be used in place of the path in these commands.",
		} {
			if !strings.Contains(lines, want) {
				t.Errorf("missing %q in:\n%s", want, lines)
			}
		}
		if strings.Contains(lines, "other") || strings.Contains(lines, copyPlaceholder) || strings.Contains(lines, "PowerShell") {
			t.Errorf("unexpected text in:\n%s", lines)
		}
	})
	t.Run("placeholder when none can be quoted", func(t *testing.T) {
		lines := strings.Join(restoreLines("windows", []string{`C:\a"b`, `rel`}, sanitizing), "\n")
		for _, want := range []string{
			"git clone COPY_PATH NEW_FOLDER",
			"git --git-dir=COPY_PATH push NEW_REMOTE_URL --all",
			"git --git-dir=COPY_PATH push NEW_REMOTE_URL --tags",
			"COPY_PATH stands for the path of one copy listed above",
		} {
			if !strings.Contains(lines, want) {
				t.Errorf("missing %q in:\n%s", want, lines)
			}
		}
		if strings.ContainsAny(lines, "<>") {
			t.Errorf("a placeholder with angle brackets (redirection syntax):\n%s", lines)
		}
	})
	t.Run("powershell note only for the powershell form", func(t *testing.T) {
		ps := strings.Join(restoreLines("windows", []string{`C:\a$b`}, identity), "\n")
		if !strings.Contains(ps, "for PowerShell only. Do not run them in cmd.") {
			t.Errorf("no PowerShell note:\n%s", ps)
		}
		dq := strings.Join(restoreLines("windows", []string{`C:\a b`}, identity), "\n")
		if strings.Contains(dq, "PowerShell only") || !strings.Contains(dq, "These commands are for PowerShell or cmd.") ||
			!strings.Contains(dq, `git clone "C:\a b" NEW_FOLDER`) {
			t.Errorf("double-quoted form:\n%s", dq)
		}
	})
	t.Run("a later path is used when the first is unsafe", func(t *testing.T) {
		lines := strings.Join(restoreLines("windows", []string{`C:\a"b`, `C:\good`}, sanitizing), "\n")
		if !strings.Contains(lines, `git clone "C:\good" NEW_FOLDER`) {
			t.Errorf("lines:\n%s", lines)
		}
	})
}
