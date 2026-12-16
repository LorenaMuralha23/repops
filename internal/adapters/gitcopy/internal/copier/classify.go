package copier

import (
	"regexp"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// failClass is the cause class of a git failure by its standard error
// (ADR-0006 item 7a, D-036). The exit code carries no cause: git exits 128 in
// all of these cases.
type failClass int

const (
	classUnclassified failClass = iota // the zero value: anything else fails closed
	classUnauthorized                  // HTTP 401
	classForbidden                     // HTTP 403
	classNotFound                      // repository not found
	classLocal                         // local file system
	classNetwork                       // network
)

// classification is a class and the redacted, sanitized last lines of stderr.
type classification struct {
	class  failClass
	detail text.SafeText
}

// The pattern table is versioned with the git it was recorded against (D-036
// safeguard 3): the pattern tests record "git --version" in their logs.
var (
	patterns401 = []string{"could not read Username for", "terminal prompts disabled",
		"Authentication failed", "returned error: 401"}
	patterns403 = []string{"returned error: 403", "RPC failed; HTTP 403"}

	notFoundPattern = regexp.MustCompile(`repository '[^']*' not found`)

	// A status in the text means the HTTP layer answered: "RPC failed" and
	// "hung up" are network only without one.
	statusPattern = regexp.MustCompile(`HTTP [0-9]{3}|returned error: [0-9]{3}`)

	// Network patterns are matched on the line with its single-quoted parts
	// removed (QA-Z5-7), so a repository named "ssl-notes" in a quoted URL
	// never reads as a network error. "schannel:" is the ASCII marker of the
	// localized Windows text (step zero Z-3, QA-Z5-6); "Empty reply from
	// server" is D-066 (git 2.54.0.windows.1, step zero Z-6).
	networkPatterns = []string{"Could not resolve host", "Failed to connect", "Connection timed out",
		"Operation timed out", "Operation too slow", "Empty reply from server",
		"schannel:", "early EOF"}
	// "SSL" counts only as git or curl print it ("SSL certificate problem",
	// "SSL_ERROR_SYSCALL", "OpenSSL SSL_read", "error:...:SSL routines"), not as
	// a bare word that a reference name in a warning could be (QA-S4-5).
	sslPattern      = regexp.MustCompile(`\bSSL[ _:]`)
	networkNoStatus = []string{"RPC failed", "the remote end hung up unexpectedly"}

	quotedPart = regexp.MustCompile(`'[^']*'`)
)

// classify decides the class by the lines of stderr. Lines that start with
// "remote:" are server-supplied text: they are kept only for the detail, never
// matched. paths are the temporary and destination folders for the local
// patterns that need a path. secrets are redacted from the detail.
func classify(stderr []byte, paths []string, goos string, secrets []string) classification {
	lines, nonEmpty := splitStderr(stderr)
	return classification{class: classOf(lines, paths, goos), detail: detailOf(nonEmpty, secrets)}
}

// serverText reports whether a segment starts text that the server supplied:
// the sideband "remote:" lines and the ERR packet "fatal: remote error: ...".
func serverText(seg string) bool {
	return strings.HasPrefix(seg, "remote:") || strings.HasPrefix(seg, "fatal: remote error:")
}

// splitStderr splits standard error into the lines that may be matched and all
// non-empty segments (for the detail). A CR ends a segment as well as an LF
// (QA-S4-5), and a line that starts as server text is server text up to its
// LF, so a CR inside it cannot start a segment that reads as git's own.
func splitStderr(stderr []byte) (lines, nonEmpty []string) {
	for _, phys := range strings.Split(string(stderr), "\n") {
		segs := strings.Split(phys, "\r")
		server := serverText(segs[0])
		for _, s := range segs {
			if strings.TrimSpace(s) == "" {
				continue
			}
			nonEmpty = append(nonEmpty, s)
			if !server && !serverText(s) {
				lines = append(lines, s)
			}
		}
	}
	return lines, nonEmpty
}

func classOf(lines, paths []string, goos string) failClass {
	has := func(pats []string) bool {
		for _, l := range lines {
			for _, p := range pats {
				if strings.Contains(l, p) {
					return true
				}
			}
		}
		return false
	}
	is401, is403 := has(patterns401), has(patterns403)
	switch {
	case is401 && is403:
		return classUnclassified // ambiguous
	case is401:
		return classUnauthorized
	case is403:
		return classForbidden
	}
	for _, l := range lines {
		if notFoundPattern.MatchString(l) {
			return classNotFound
		}
	}
	if localMatch(lines, paths, goos) {
		return classLocal
	}
	anyStatus := false
	for _, l := range lines {
		if statusPattern.MatchString(quotedPart.ReplaceAllString(l, "")) {
			anyStatus = true
		}
	}
	for _, l := range lines {
		bare := quotedPart.ReplaceAllString(l, "")
		if sslPattern.MatchString(bare) {
			return classNetwork
		}
		for _, p := range networkPatterns {
			if strings.Contains(bare, p) {
				return classNetwork
			}
		}
		if !anyStatus {
			for _, p := range networkNoStatus {
				if strings.Contains(bare, p) {
					return classNetwork
				}
			}
		}
	}
	return classUnclassified
}

// localMatch: the file system patterns. "Permission denied", "unable to
// create" and "could not create" count only with a path under paths, compared
// after normalizing both sides to forward slashes and, on Windows, ASCII
// case-folding (git prints Windows paths as C:/..., QA-P5-16).
func localMatch(lines, paths []string, goos string) bool {
	norm := func(s string) string {
		s = strings.ReplaceAll(s, `\`, "/")
		if goos == "windows" {
			s = asciiLower(s)
		}
		return s
	}
	var normPaths []string
	for _, p := range paths {
		if p != "" {
			normPaths = append(normPaths, norm(p))
		}
	}
	for _, l := range lines {
		if strings.Contains(l, "No space left on device") || strings.Contains(l, "Filename too long") ||
			strings.Contains(l, "'$GIT_DIR' too big") {
			return true
		}
		if strings.Contains(l, "Permission denied") || strings.Contains(l, "unable to create") ||
			strings.Contains(l, "could not create") {
			nl := norm(l)
			for _, p := range normPaths {
				if strings.Contains(nl, p) {
					return true
				}
			}
		}
	}
	return false
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// detailOf is the last three non-empty stderr lines, redacted with every form
// of the access token and sanitized before the text leaves the adapter.
func detailOf(nonEmpty []string, secrets []string) text.SafeText {
	if len(nonEmpty) > 3 {
		nonEmpty = nonEmpty[len(nonEmpty)-3:]
	}
	return text.Sanitize(text.Redact(strings.Join(nonEmpty, "; "), secrets))
}
