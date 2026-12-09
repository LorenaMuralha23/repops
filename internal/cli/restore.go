package cli

import "strings"

// Restore commands (UC-06 §4.12 item 4, plan §7.1, D-056 SP-2). They name one
// verified copy by its path, quoted so that the shell receives the path
// unchanged, or a placeholder when that cannot be guaranteed.

// copyPlaceholder stands for the copy path when no path can be quoted safely.
// It has no angle brackets: they are redirection syntax in every shell.
const copyPlaceholder = "COPY_PATH"

// quoteKind is how a path was written into a command.
type quoteKind int

const (
	// quotePlaceholder: the path could not be quoted safely.
	quotePlaceholder quoteKind = iota
	// quotePOSIX: single quotes (Linux and macOS).
	quotePOSIX
	// quoteWindowsDouble: ASCII double quotes, read the same by PowerShell and cmd.
	quoteWindowsDouble
	// quotePowerShell: PowerShell single quotes; not valid in cmd.
	quotePowerShell
)

// Code points that PowerShell reads as quote characters (its tokenizer treats
// them like the ASCII ones), so they can end a quoted string early.
var (
	powerShellSingleQuotes = "'\u2018\u2019\u201a\u201b"
	powerShellDoubleQuotes = "\"\u201c\u201d\u201e"
)

// quotePath writes path for the shell of goos. clean is the path after
// redaction and sanitizing; a path they would change is never written.
// Anything else gives the placeholder: a relative path (it could be read as an
// option), an ASCII double quote on Windows, and a trailing backslash on
// Windows, which a program would read as an escape for the closing quote.
func quotePath(goos, path, clean string) (string, quoteKind) {
	if path == "" || clean != path || !isAbsolutePath(goos, path) {
		return copyPlaceholder, quotePlaceholder
	}
	if goos != "windows" {
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'", quotePOSIX
	}
	if strings.ContainsRune(path, '"') || strings.HasSuffix(path, `\`) {
		return copyPlaceholder, quotePlaceholder
	}
	// $ and the backtick are special in PowerShell double quotes, % in cmd, and
	// the three smart double quotes end a PowerShell double-quoted string.
	if !strings.ContainsAny(path, "$`%"+powerShellDoubleQuotes) {
		return `"` + path + `"`, quoteWindowsDouble
	}
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range path {
		b.WriteRune(r)
		if strings.ContainsRune(powerShellSingleQuotes, r) {
			b.WriteRune(r) // doubled with itself
		}
	}
	b.WriteByte('\'')
	return b.String(), quotePowerShell
}

// isAbsolutePath is a check on the text alone, so that it does not depend on
// the system running RepOps: a drive path or a UNC path on Windows, a path
// from the root elsewhere.
func isAbsolutePath(goos, p string) bool {
	if goos != "windows" {
		return strings.HasPrefix(p, "/")
	}
	if len(p) >= 3 && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z') && p[1] == ':' &&
		(p[2] == '\\' || p[2] == '/') {
		return true
	}
	return len(p) > 2 && strings.HasPrefix(p, `\\`) && p[2] != '\\' && p[2] != '/'
}

// restoreCommands are the three commands for one copy path, already quoted.
func restoreCommands(quoted string) []string {
	return []string{
		"git clone " + quoted + " NEW_FOLDER",
		"git -C " + quoted + " push NEW_REMOTE_URL --all",
		"git -C " + quoted + " push NEW_REMOTE_URL --tags",
	}
}

// restoreLines is the restore and re-publish text for the verified copy paths
// of a report, in report order. clean redacts and sanitizes; no line is
// returned without verified copies. The first path that can be quoted safely is
// used; the placeholder when none can.
func restoreLines(goos string, copyPaths []string, clean func(string) string) []string {
	if len(copyPaths) == 0 {
		return nil
	}
	quoted, kind := copyPlaceholder, quotePlaceholder
	for _, p := range copyPaths {
		if q, k := quotePath(goos, p, clean(p)); k != quotePlaceholder {
			quoted, kind = q, k
			break
		}
	}
	lines := []string{"Restore and re-publish a copy:"}
	if kind == quotePlaceholder {
		lines = append(lines,
			"  "+copyPlaceholder+" stands for the path of one copy listed above, which could not be written safely here.",
			"  Put the path between quotes for your shell.")
	} else {
		lines = append(lines, "  Any copy path listed above can be used in place of the path in these commands.")
	}
	lines = append(lines,
		"  NEW_FOLDER is the folder to create. NEW_REMOTE_URL is the URL of an empty repository you created.")
	switch kind {
	case quotePowerShell:
		lines = append(lines, "  These commands are for PowerShell only. Do not run them in cmd.")
	case quoteWindowsDouble:
		// QA-V96: in Git Bash the same text can lose a backslash of a UNC path.
		lines = append(lines, "  These commands are for PowerShell or cmd.")
	}
	lines = append(lines, "  To restore a working copy:", "    "+restoreCommands(quoted)[0],
		"  To re-publish every branch and every tag:", "    "+restoreCommands(quoted)[1], "    "+restoreCommands(quoted)[2])
	return lines
}
