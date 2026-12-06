// Adapted from spikes/poc3-local-copy/github.go (itself copied from PoC-2).
// PoC-4 change: the transport allowlist now covers the exact REST calls of
// PoC-4 and refuses any API call whose token has not passed the account guard.
// Throwaway.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultAuthBase = "https://github.com"
	defaultAPIBase  = "https://api.github.com"

	// clientID is the public client ID of the "RepOps" OAuth App (D-026).
	// There is no client secret; none is ever sent or stored.
	clientID = "Ov23liLmkeF9Tf2GyYpp"

	// expectedLogin is the only account allowed to authorize the spike (D-026).
	expectedLogin = "yeahOkLu23"

	scopeLogin   = "repo"
	scopeUpgrade = "repo delete_repo"

	pathDeviceCode  = "/login/device/code"
	pathAccessToken = "/login/oauth/access_token"
	pathUser        = "/user"

	grantDeviceCode   = "urn:ietf:params:oauth:grant-type:device_code"
	grantRefreshToken = "refresh_token"

	userAgent = "repops-poc4-spike"
)

// Client talks to the GitHub OAuth endpoints and the REST API.
type Client struct {
	AuthBase string
	APIBase  string
	ClientID string
	HTTP     *http.Client
	gate     *tokenGate
}

// NewClient builds a client whose transport enforces the spike's network
// allowlist (policy.go) and which NEVER follows redirects: a redirect is
// returned to the caller as the response (ADR-0005 item 3, BR-17).
func NewClient(authBase, apiBase, id string) (*Client, error) {
	au, err := url.Parse(authBase)
	if err != nil || au.Host == "" {
		return nil, fmt.Errorf("invalid auth base URL")
	}
	ap, err := url.Parse(apiBase)
	if err != nil || ap.Host == "" {
		return nil, fmt.Errorf("invalid API base URL")
	}
	gate := &tokenGate{}
	base := http.DefaultTransport.(*http.Transport).Clone()
	tr := &allowlistTransport{
		base:       base,
		authScheme: au.Scheme, authHost: au.Host,
		apiScheme: ap.Scheme, apiHost: ap.Host,
		gate: gate,
	}
	return &Client{
		AuthBase: strings.TrimRight(authBase, "/"),
		APIBase:  strings.TrimRight(apiBase, "/"),
		ClientID: id,
		gate:     gate,
		HTTP: &http.Client{
			Transport: tr,
			Timeout:   30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// approve records (as a SHA-256 digest, never the value) that tok passed the
// account guard. Only approved tokens may call anything other than GET /user.
func (c *Client) approve(tok Secret) { c.gate.approve(tok) }

// revoke forgets every approval (used when the guard fails).
func (c *Client) revoke() { c.gate.reset() }

type tokenGate struct {
	mu       sync.Mutex
	approved map[[32]byte]bool
}

func (g *tokenGate) approve(tok Secret) {
	if tok.Empty() {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.approved == nil {
		g.approved = map[[32]byte]bool{}
	}
	g.approved[sha256.Sum256([]byte(tok.Reveal()))] = true
}

func (g *tokenGate) reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.approved = nil
}

func (g *tokenGate) allowed(authHeader string) bool {
	tok, ok := strings.CutPrefix(authHeader, "Bearer ")
	if !ok || tok == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.approved[sha256.Sum256([]byte(tok))]
}

// allowlistTransport permits exactly:
//   - POST <auth>/login/device/code and POST <auth>/login/oauth/access_token
//   - GET  <api>/user (the account guard itself)
//   - the PoC-4 REST calls in checkAPIRequest (policy.go), and only with a
//     token that already passed the account guard
//
// Everything else is refused before a connection is made.
type allowlistTransport struct {
	base                 http.RoundTripper
	authScheme, authHost string
	apiScheme, apiHost   string
	gate                 *tokenGate
}

var errBlocked = errors.New("blocked by spike network allowlist")

func (t *allowlistTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := t.check(r); err != nil {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, err
	}
	return t.base.RoundTrip(r)
}

func (t *allowlistTransport) check(r *http.Request) error {
	u := r.URL
	block := func(why string) error {
		return fmt.Errorf("%w: %s %s://%s%s (%s)", errBlocked, r.Method, u.Scheme, u.Host, sanitize(u.EscapedPath()), why)
	}
	if u.Scheme == t.authScheme && u.Host == t.authHost {
		if r.Method == http.MethodPost && u.RawQuery == "" && (u.Path == pathDeviceCode || u.Path == pathAccessToken) {
			return nil
		}
		return block("not an allowed OAuth endpoint")
	}
	if u.Scheme != t.apiScheme || u.Host != t.apiHost {
		return block("host not allowed")
	}
	if r.Method == http.MethodGet && u.Path == pathUser && u.RawQuery == "" {
		return nil
	}
	if !t.gate.allowed(r.Header.Get("Authorization")) {
		return block("token has not passed the account guard")
	}
	var body []byte
	if r.Body != nil && r.Body != http.NoBody {
		if r.GetBody == nil {
			return block("request body cannot be inspected")
		}
		rc, err := r.GetBody()
		if err != nil {
			return block("request body cannot be inspected")
		}
		body, err = io.ReadAll(io.LimitReader(rc, 64<<10))
		_ = rc.Close()
		if err != nil {
			return block("request body cannot be inspected")
		}
	}
	if err := checkAPIRequest(r.Method, u, body); err != nil {
		return block(err.Error())
	}
	return nil
}

// DeviceCode is the response of POST /login/device/code.
type DeviceCode struct {
	DeviceCode      Secret
	UserCode        string
	VerificationURI string
	ExpiresIn       int
	Interval        int
}

func (c *Client) RequestDeviceCode(ctx context.Context, scope string) (DeviceCode, error) {
	form := url.Values{"client_id": {c.ClientID}, "scope": {scope}}
	status, body, err := c.postForm(ctx, pathDeviceCode, form)
	if err != nil {
		return DeviceCode{}, err
	}
	var w struct {
		DeviceCode       string `json:"device_code"`
		UserCode         string `json:"user_code"`
		VerificationURI  string `json:"verification_uri"`
		ExpiresIn        int    `json:"expires_in"`
		Interval         int    `json:"interval"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &w); err != nil {
		return DeviceCode{}, fmt.Errorf("device code request: HTTP %d, response is not JSON", status)
	}
	if w.Error != "" || status != http.StatusOK || w.DeviceCode == "" {
		return DeviceCode{}, fmt.Errorf("device code request: HTTP %d, error=%q description=%q",
			status, sanitize(w.Error), sanitize(w.ErrorDescription))
	}
	return DeviceCode{
		DeviceCode:      NewSecret(w.DeviceCode),
		UserCode:        w.UserCode,
		VerificationURI: w.VerificationURI,
		ExpiresIn:       w.ExpiresIn,
		Interval:        w.Interval,
	}, nil
}

// TokenResult is a parsed token-endpoint response. Secrets are wrapped;
// everything else is safe to print (after sanitize for server text).
type TokenResult struct {
	HTTPStatus          int
	Access              Secret
	Refresh             Secret
	TokenType           string
	Scope               string
	HasExpiresIn        bool
	HasRefreshToken     bool
	HasRefreshExpiresIn bool
	ExpiresIn           int64
	RefreshExpiresIn    int64
	Error               string
	ErrorDescription    string
	Interval            int
	Keys                []string // JSON field names present in the response (names only)
}

func (c *Client) postToken(ctx context.Context, form url.Values) (TokenResult, error) {
	status, body, err := c.postForm(ctx, pathAccessToken, form)
	if err != nil {
		return TokenResult{}, err
	}
	res := TokenResult{HTTPStatus: status}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		// Do not echo the body: it might contain a token.
		return res, fmt.Errorf("token endpoint: HTTP %d, response is not a JSON object", status)
	}
	for k := range raw {
		res.Keys = append(res.Keys, sanitize(k))
	}
	sort.Strings(res.Keys)
	var w struct {
		AccessToken           string `json:"access_token"`
		TokenType             string `json:"token_type"`
		Scope                 string `json:"scope"`
		ExpiresIn             *int64 `json:"expires_in"`
		RefreshToken          string `json:"refresh_token"`
		RefreshTokenExpiresIn *int64 `json:"refresh_token_expires_in"`
		Error                 string `json:"error"`
		ErrorDescription      string `json:"error_description"`
		Interval              int    `json:"interval"`
	}
	if err := json.Unmarshal(body, &w); err != nil {
		return res, fmt.Errorf("token endpoint: HTTP %d, unexpected field types", status)
	}
	res.Access = NewSecret(w.AccessToken)
	res.Refresh = NewSecret(w.RefreshToken)
	res.TokenType = w.TokenType
	res.Scope = w.Scope
	res.HasRefreshToken = w.RefreshToken != ""
	if w.ExpiresIn != nil {
		res.HasExpiresIn, res.ExpiresIn = true, *w.ExpiresIn
	}
	if w.RefreshTokenExpiresIn != nil {
		res.HasRefreshExpiresIn, res.RefreshExpiresIn = true, *w.RefreshTokenExpiresIn
	}
	res.Error = w.Error
	res.ErrorDescription = w.ErrorDescription
	res.Interval = w.Interval
	return res, nil
}

// DeviceError is a terminal device-flow outcome (denied, expired, timed out).
type DeviceError struct {
	Code        string
	Description string
}

func (e *DeviceError) Error() string {
	switch e.Code {
	case "access_denied":
		return "authorization was denied on GitHub"
	case "expired_token":
		return "the device code expired before authorization"
	case "local_timeout":
		return "timed out waiting for authorization"
	}
	return "device flow failed: " + sanitize(e.Code)
}

// Clock lets tests replace waiting with a fake clock.
type Clock struct {
	Now   func() time.Time
	Sleep func(context.Context, time.Duration) error
}

func realClock() Clock {
	return Clock{
		Now: time.Now,
		Sleep: func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		},
	}
}

// PollToken polls the token endpoint per the device-flow rules: wait
// `interval` between polls, adopt the new interval on slow_down (or add 5 s
// when none is given), stop on access_denied / expired_token, and stop locally
// once the device code's expires_in has elapsed.
func (c *Client) PollToken(ctx context.Context, dc DeviceCode, clk Clock, progress io.Writer) (TokenResult, error) {
	interval := time.Duration(dc.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	life := time.Duration(dc.ExpiresIn) * time.Second
	if life <= 0 {
		life = 15 * time.Minute
	}
	deadline := clk.Now().Add(life)
	form := url.Values{
		"client_id":   {c.ClientID},
		"device_code": {dc.DeviceCode.Reveal()},
		"grant_type":  {grantDeviceCode},
	}
	for i := 0; i < 2000; i++ {
		if !clk.Now().Add(interval).Before(deadline) {
			return TokenResult{}, &DeviceError{Code: "local_timeout"}
		}
		if err := clk.Sleep(ctx, interval); err != nil {
			return TokenResult{}, err
		}
		res, err := c.postToken(ctx, form)
		if err != nil {
			return TokenResult{}, err
		}
		switch res.Error {
		case "":
			if res.Access.Empty() {
				return TokenResult{}, fmt.Errorf("token endpoint: HTTP %d, no access_token and no error", res.HTTPStatus)
			}
			return res, nil
		case "authorization_pending":
			continue
		case "slow_down":
			if res.Interval > 0 {
				interval = time.Duration(res.Interval) * time.Second
			} else {
				interval += 5 * time.Second
			}
			fmt.Fprintf(progress, "GitHub asked to slow down; polling every %s now.\n", interval)
		case "access_denied", "expired_token":
			return TokenResult{}, &DeviceError{Code: res.Error, Description: res.ErrorDescription}
		default:
			return TokenResult{}, &DeviceError{Code: res.Error, Description: res.ErrorDescription}
		}
	}
	return TokenResult{}, &DeviceError{Code: "local_timeout"}
}

// RefreshToken tries the refresh-token grant WITHOUT a client secret.
func (c *Client) RefreshToken(ctx context.Context, rt Secret) (TokenResult, error) {
	form := url.Values{
		"client_id":     {c.ClientID},
		"grant_type":    {grantRefreshToken},
		"refresh_token": {rt.Reveal()},
	}
	return c.postToken(ctx, form)
}

// UserResult is the outcome of GET /user.
type UserResult struct {
	Status              int
	Login               string
	Scopes              []string
	ScopesHeaderPresent bool
	Message             string
}

func (c *Client) GetUser(ctx context.Context, tok Secret) (UserResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.APIBase+pathUser, nil)
	if err != nil {
		return UserResult{}, fmt.Errorf("building GET /user request failed")
	}
	req.Header.Set("Authorization", "Bearer "+tok.Reveal())
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return UserResult{}, fmt.Errorf("GET /user: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	res := UserResult{Status: resp.StatusCode}
	if h, ok := resp.Header[http.CanonicalHeaderKey("X-OAuth-Scopes")]; ok {
		res.ScopesHeaderPresent = true
		res.Scopes = ParseScopes(strings.Join(h, ","))
	}
	var w struct {
		Login   string `json:"login"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &w)
	res.Login = w.Login
	res.Message = w.Message
	return res, nil
}

// ParseScopes splits an X-OAuth-Scopes header ("repo, delete_repo") into a
// sorted, de-duplicated list.
func ParseScopes(h string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range strings.Split(h, ",") {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func hasScope(scopes []string, want string) bool {
	for _, s := range scopes {
		if s == want {
			return true
		}
	}
	return false
}

func (c *Client) postForm(ctx context.Context, path string, form url.Values) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.AuthBase+path, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, fmt.Errorf("building POST %s request failed", path)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("POST %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, body, nil
}
