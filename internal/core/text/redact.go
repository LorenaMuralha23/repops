package text

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strings"
)

// Redacted is written in place of a credential value.
const Redacted = "[REDACTED]"

// gitUser precedes the token in the HTTP Basic header RepOps gives to git
// (ADR-0006, PoC-3 outcome (a), D-030).
const gitUser = "x-access-token:"

// tokenPattern matches GitHub token formats, so a token that RepOps did not
// send (e.g. one echoed from elsewhere) is redacted too.
var tokenPattern = regexp.MustCompile(`(gh[opsur]_|github_pat_)[A-Za-z0-9_]+`)

// base64Encodings lists each padded encoding before its unpadded form, so the
// padding is replaced with the value.
var base64Encodings = []*base64.Encoding{
	base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
}

// Redact replaces every credential of secrets in raw (as is, base64,
// URL-encoded or in the git header form) and anything shaped like a GitHub
// token (NFR-01, NFR-02). Empty secrets are ignored. The result is still
// untrusted text: Sanitize it before display, and redact before truncating.
func Redact(raw string, secrets []string) string {
	for _, s := range secrets {
		if s == "" {
			continue
		}
		// The header form goes first: it ends with the base64 of s alone.
		var forms []string
		for _, enc := range base64Encodings {
			forms = append(forms, enc.EncodeToString([]byte(gitUser+s)))
		}
		forms = append(forms, s)
		for _, enc := range base64Encodings {
			forms = append(forms, enc.EncodeToString([]byte(s)))
		}
		forms = append(forms, url.QueryEscape(s))
		for _, form := range forms {
			raw = strings.ReplaceAll(raw, form, Redacted)
		}
	}
	return tokenPattern.ReplaceAllString(raw, Redacted)
}
