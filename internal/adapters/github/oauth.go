package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

const (
	grantDeviceCode   = "urn:ietf:params:oauth:grant-type:device_code"
	grantRefreshToken = "refresh_token"
)

// postForm sends one form POST to an OAuth endpoint. Secrets go only in the
// form body (S-16).
func (c *Client) postForm(ctx context.Context, step ports.Step, path string, form url.Values) (response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.authBase+path, strings.NewReader(form.Encode()))
	if err != nil {
		return response{}, unexpected(step, 0, "could not build the request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	return c.send(ctx, step, req)
}

// RequestDeviceCode implements ports.GitHubGateway (plan P-5 "Device code").
func (c *Client) RequestDeviceCode(ctx context.Context, scopes []string) (ports.DeviceCode, error) {
	const step = ports.StepDeviceCode
	r, err := c.postForm(ctx, step, pathDeviceCode,
		url.Values{"client_id": {ClientID}, "scope": {strings.Join(scopes, " ")}})
	if err != nil {
		return ports.DeviceCode{}, err
	}
	var w struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       *int64 `json:"expires_in"`
		Interval        *int64 `json:"interval"`
		githubText
	}
	decodeErr := json.Unmarshal(r.body, &w)
	secrets := withBodySecrets(nil, r.body)
	if err := classifyCommon(step, r, secrets); err != nil {
		return ports.DeviceCode{}, err
	}
	switch {
	case decodeErr == nil && w.Error != "":
		// e.g. device_flow_disabled, or any unknown code.
		return ports.DeviceCode{}, quoted(step, r, "", secrets)
	case r.status != http.StatusOK:
		return ports.DeviceCode{}, quoted(step, r, "", secrets)
	case decodeErr != nil:
		return ports.DeviceCode{}, unexpected(step, r.status, "malformed response body")
	}
	expiresIn, okExpiry := seconds(w.ExpiresIn)
	interval, okInterval := seconds(w.Interval)
	if w.DeviceCode == "" || w.UserCode == "" || w.VerificationURI == "" || !okExpiry || !okInterval {
		return ports.DeviceCode{}, unexpected(step, r.status, "incomplete device code response")
	}
	if !validVerificationURL(w.VerificationURI) {
		// S-17: the URL is neither returned nor quoted.
		return ports.DeviceCode{}, unexpected(step, r.status, "verification URL is not under "+verificationPrefix)
	}
	return ports.DeviceCode{
		DeviceCode:      ports.NewSecret(w.DeviceCode),
		UserCode:        text.Sanitize(w.UserCode),
		VerificationURI: text.Sanitize(w.VerificationURI),
		ExpiresIn:       expiresIn,
		Interval:        interval,
	}, nil
}

// validVerificationURL accepts only an https URL on host github.com (S-17,
// QA-V13): the raw value must start with verificationPrefix, contain no
// space, control, format (bidi) rune or backslash, and parse with
// net/url to scheme https, host exactly github.com, no user info.
func validVerificationURL(raw string) bool {
	if !strings.HasPrefix(raw, verificationPrefix) {
		return false
	}
	for _, r := range raw {
		if r == utf8.RuneError || r == 0x5c || unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host == "github.com" && u.User == nil && u.Opaque == ""
}

// tokenWire is a token-endpoint response: a token pair or an OAuth error.
type tokenWire struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    *int64 `json:"expires_in"`
	Interval     *int64 `json:"interval"` // slow_down only
	githubText
}

func decodeToken(body []byte) (tokenWire, error) {
	var w tokenWire
	err := json.Unmarshal(body, &w)
	return w, err
}

// tokenSet validates a successful token response.
func (w tokenWire) tokenSet(step ports.Step, status int) (ports.TokenSet, error) {
	if w.AccessToken == "" {
		return ports.TokenSet{}, unexpected(step, status, "response has no access token and no error")
	}
	ts := ports.TokenSet{Access: ports.NewSecret(w.AccessToken), Refresh: ports.NewSecret(w.RefreshToken)}
	if w.ExpiresIn != nil {
		d, ok := seconds(w.ExpiresIn)
		if !ok {
			return ports.TokenSet{}, unexpected(step, status, "malformed token expiry")
		}
		ts.AccessExpiresIn = d
	}
	return ts, nil
}

// PollDeviceToken implements ports.GitHubGateway (plan P-5 "Poll"). GitHub
// sends device-flow outcomes as an "error" field, usually with HTTP 200, so
// the body decides once redirects, rate limits and 5xx are ruled out.
func (c *Client) PollDeviceToken(ctx context.Context, code ports.DeviceCode) (ports.PollResult, error) {
	const step = ports.StepPoll
	r, err := c.postForm(ctx, step, pathAccessToken, url.Values{
		"client_id":   {ClientID},
		"device_code": {code.DeviceCode.Reveal()},
		"grant_type":  {grantDeviceCode},
	})
	if err != nil {
		return ports.PollResult{}, err
	}
	w, decodeErr := decodeToken(r.body)
	secrets := withBodySecrets([]string{code.DeviceCode.Reveal()}, r.body)
	if err := classifyCommon(step, r, secrets); err != nil {
		return ports.PollResult{}, err
	}
	if decodeErr == nil && w.Error != "" && r.status < 500 {
		switch w.Error {
		case "authorization_pending":
			return ports.PollResult{Status: ports.PollPending}, nil
		case "slow_down":
			// The caller adds 5 s itself (AC-05); GitHub's value, if sane, is
			// passed on so the caller can honor a larger one.
			interval, _ := seconds(w.Interval)
			return ports.PollResult{Status: ports.PollSlowDown, Interval: interval}, nil
		case "access_denied":
			return ports.PollResult{}, ports.ErrDenied
		case "expired_token":
			return ports.PollResult{}, ports.ErrExpired
		default:
			return ports.PollResult{}, quoted(step, r, "", secrets)
		}
	}
	switch {
	case r.status != http.StatusOK:
		return ports.PollResult{}, quoted(step, r, "", secrets)
	case decodeErr != nil:
		return ports.PollResult{}, unexpected(step, r.status, "malformed response body")
	}
	ts, err := w.tokenSet(step, r.status)
	if err != nil {
		return ports.PollResult{}, err
	}
	return ports.PollResult{Status: ports.PollGranted, Tokens: ts}, nil
}

// RefreshToken implements ports.GitHubGateway (plan P-5 "Refresh"). Any
// OAuth error, or a 400/401, is a rejection. Network failures, 5xx,
// redirects and malformed bodies come back as such; whether to continue
// with the current token (assumption A-2) is the caller's decision.
func (c *Client) RefreshToken(ctx context.Context, refresh ports.Secret) (ports.TokenSet, error) {
	const step = ports.StepRefresh
	r, err := c.postForm(ctx, step, pathAccessToken, url.Values{
		"client_id":     {ClientID},
		"grant_type":    {grantRefreshToken},
		"refresh_token": {refresh.Reveal()},
	})
	if err != nil {
		return ports.TokenSet{}, err
	}
	w, decodeErr := decodeToken(r.body)
	secrets := withBodySecrets([]string{refresh.Reveal()}, r.body)
	if err := classifyCommon(step, r, secrets); err != nil {
		return ports.TokenSet{}, err
	}
	switch {
	case decodeErr == nil && w.Error != "":
		return ports.TokenSet{}, ports.ErrRejected
	case r.status == http.StatusBadRequest || r.status == http.StatusUnauthorized:
		return ports.TokenSet{}, ports.ErrRejected
	case r.status != http.StatusOK:
		return ports.TokenSet{}, quoted(step, r, "", secrets)
	case decodeErr != nil:
		return ports.TokenSet{}, unexpected(step, r.status, "malformed response body")
	}
	return w.tokenSet(step, r.status)
}
