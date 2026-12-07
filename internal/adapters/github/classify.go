package github

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

const (
	// maxDetailRunes bounds GitHub text quoted in an error.
	maxDetailRunes = 300
	// maxSeconds bounds every duration GitHub sends (one year); larger
	// values are treated as malformed. It also keeps time.Duration from
	// overflowing.
	maxSeconds = 365 * 24 * 60 * 60
)

// githubText is the part of an error body RepOps may quote: the OAuth
// "error"/"error_description" pair or the REST "message".
type githubText struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
	Message          string `json:"message"`
}

func parseGitHubText(body []byte) githubText {
	var g githubText
	_ = json.Unmarshal(body, &g) // best effort: non-JSON bodies are never quoted
	return g
}

func (g githubText) String() string {
	switch {
	case g.Error != "" && g.ErrorDescription != "":
		return g.Error + ": " + g.ErrorDescription
	case g.Error != "":
		return g.Error
	default:
		return g.Message
	}
}

// classifyCommon handles what every endpoint treats the same way, in this
// order: a redirect (never followed), a rate limit (BR-18; checked before
// any other 403/429 meaning), a server error. It returns nil otherwise.
func classifyCommon(step ports.Step, r response, secrets []string) error {
	switch {
	case r.status >= 300 && r.status <= 399:
		return unexpected(step, r.status, "redirect not followed")
	}
	if rl := rateLimit(step, r); rl != nil {
		return rl
	}
	if r.status >= 500 {
		return quoted(step, r, "", secrets)
	}
	return nil
}

// quoted builds an UnexpectedError whose detail is what the adapter says
// (prefix) followed by GitHub's own text, redacted and sanitized.
func quoted(step ports.Step, r response, prefix string, secrets []string) *ports.UnexpectedError {
	return &ports.UnexpectedError{Step: step, Status: r.status,
		Detail: safeDetail(prefix, parseGitHubText(r.body).String(), secrets)}
}

// rateLimit recognizes GitHub's primary and secondary rate limits
// (ADR-0005 item 4, GitHub REST docs): a 429, or a 403 with
// x-ratelimit-remaining "0", a retry-after header, or a secondary-limit
// message. A 403 without these signals is not a rate limit (PoC-4: such a
// 403 carries x-ratelimit-remaining > 0).
func rateLimit(step ports.Step, r response) *ports.RateLimitError {
	if r.status != 403 && r.status != 429 {
		return nil
	}
	primary := remainingZero(r)
	if r.status == 403 && !primary && retryAfterHeader(r) == "" && !isSecondaryMessage(parseGitHubText(r.body).Message) {
		return nil
	}
	return newRateLimit(step, r, primary)
}

// remainingZero: x-ratelimit-remaining is "0" (meaningful only on a 403 or
// 429, or next to a GraphQL rate-limit error; QA-L15).
func remainingZero(r response) bool {
	return strings.TrimSpace(r.header.Get("X-RateLimit-Remaining")) == "0"
}

func retryAfterHeader(r response) string { return strings.TrimSpace(r.header.Get("Retry-After")) }

// isSecondaryMessage recognizes GitHub's secondary-limit wording ("You have
// exceeded a secondary rate limit", formerly "abuse detection").
func isSecondaryMessage(msg string) bool {
	msg = strings.ToLower(msg)
	return strings.Contains(msg, "secondary rate limit") || strings.Contains(msg, "abuse detection")
}

// newRateLimit builds the error with the reset time (primary only) and the
// retry-after wait, when GitHub sent valid values.
func newRateLimit(step ports.Step, r response, primary bool) *ports.RateLimitError {
	e := &ports.RateLimitError{Step: step, Secondary: !primary}
	if n, err := strconv.ParseInt(retryAfterHeader(r), 10, 64); err == nil && n > 0 && n <= maxSeconds {
		e.RetryAfter = time.Duration(n) * time.Second
	}
	if primary {
		reset := strings.TrimSpace(r.header.Get("X-RateLimit-Reset"))
		if n, err := strconv.ParseInt(reset, 10, 64); err == nil && n > 0 {
			e.ResetAt = time.Unix(n, 0)
		}
	}
	return e
}

// withBodySecrets adds to sent every credential value found in a JSON
// response body, whatever the endpoint, so an error quoting the same body
// never repeats them.
func withBodySecrets(sent []string, body []byte) []string {
	var w struct {
		DeviceCode   string `json:"device_code"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.Unmarshal(body, &w) // best effort
	return append(slices.Clone(sent), w.DeviceCode, w.AccessToken, w.RefreshToken)
}

// tokenPattern matches GitHub token formats, so a token that RepOps did not
// send (e.g. one echoed from elsewhere) is redacted too.
var tokenPattern = regexp.MustCompile(`(gh[opsur]_|github_pat_)[A-Za-z0-9_]+`)

// safeDetail redacts every secret in raw (as sent, base64 or URL-encoded,
// plus anything shaped like a GitHub token), bounds its length and
// sanitizes it (NFR-01, NFR-02, NFR-08).
func safeDetail(prefix, raw string, secrets []string) text.SafeText {
	for _, s := range secrets {
		if s == "" {
			continue
		}
		for _, form := range []string{s, base64.StdEncoding.EncodeToString([]byte(s)),
			base64.RawStdEncoding.EncodeToString([]byte(s)), base64.URLEncoding.EncodeToString([]byte(s)),
			base64.RawURLEncoding.EncodeToString([]byte(s)), url.QueryEscape(s)} {
			raw = strings.ReplaceAll(raw, form, ports.Redacted)
		}
	}
	raw = tokenPattern.ReplaceAllString(raw, ports.Redacted)
	if utf8.RuneCountInString(raw) > maxDetailRunes {
		raw = string([]rune(raw)[:maxDetailRunes]) + "..."
	}
	switch {
	case prefix == "":
		return text.Sanitize(raw)
	case raw == "":
		return text.Sanitize(prefix)
	default:
		return text.Sanitize(prefix + ": " + raw)
	}
}

// seconds converts a JSON number of seconds. ok is false when it is absent,
// not positive or beyond maxSeconds.
func seconds(v *int64) (d time.Duration, ok bool) {
	if v == nil || *v <= 0 || *v > maxSeconds {
		return 0, false
	}
	return time.Duration(*v) * time.Second, true
}

// parseScopes splits an X-OAuth-Scopes value ("repo, delete_repo") into a
// sorted, de-duplicated, non-nil list.
func parseScopes(h string) []string {
	out := []string{}
	for _, p := range strings.Split(h, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
