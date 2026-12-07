package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"unicode"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Sentinels for the three secrets (AC-29). The device code, the refresh
// token and the plain access token have no GitHub prefix, so only the
// adapter's explicit redaction of known values can hide them; the prefixed
// access token also exercises the token-pattern redaction.
const (
	sentinelDevice      = "SENTINELDEVICE6f1c9a0b2d"
	sentinelAccess      = "gho_SENTINELACCESS0123456789abcdef"
	sentinelPlainAccess = "SENTINELPLAINACCESS44aa77"
	sentinelRefresh     = "SENTINELREFRESH0123456789abcdef"
)

var sentinels = []string{sentinelDevice, sentinelAccess, sentinelPlainAccess, sentinelRefresh}

// assertNoSentinel fails if s contains any sentinel, raw or encoded.
func assertNoSentinel(t *testing.T, label, s string) {
	t.Helper()
	if strings.Contains(s, "SENTINEL") {
		t.Errorf("%s leaks a secret: %q", label, s)
		return
	}
	for _, v := range sentinels {
		for _, form := range []string{base64.StdEncoding.EncodeToString([]byte(v)),
			base64.RawURLEncoding.EncodeToString([]byte(v))} {
			if strings.Contains(s, form) {
				t.Errorf("%s leaks an encoded secret: %q", label, s)
			}
		}
	}
}

// echo builds an error text that repeats the given secrets in several
// forms, plus terminal control sequences (AC-09).
func echo(secrets ...string) string {
	var b strings.Builder
	b.WriteString("bad\x1b[2J\r\nfake prompt\U0000202E ")
	for _, v := range secrets {
		b.WriteString(v + " " + base64.StdEncoding.EncodeToString([]byte(v)) + " " +
			base64.RawURLEncoding.EncodeToString([]byte(v)) + " " + url.QueryEscape(v) + " ")
		b.WriteString("Authorization: Bearer " + v + " ")
	}
	return b.String()
}

func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

type leakCall struct {
	sent string // the secret this call sends ("" for none)
	call func(c *Client) (any, error)
}

// leakResponses are GitHub responses that echo what a call sent (the only
// secrets GitHub can know of), plus bodies that carry credentials next to
// an error.
func leakResponses(sent string) map[string]struct {
	status int
	body   string
} {
	var known []string
	if sent != "" {
		known = append(known, sent)
	}
	desc := jsonString(echo(known...))
	withBody := jsonString(echo(append(known, sentinelDevice, sentinelAccess, sentinelRefresh)...))
	code := ""
	if sent != "" {
		code = sent
	}
	return map[string]struct {
		status int
		body   string
	}{
		"oauth error": {200, `{"error":"zzz` + code + `","error_description":` + desc + `}`},
		"error beside credentials": {200, `{"error":"zzz","error_description":` + withBody + `,"device_code":"` +
			sentinelDevice + `","access_token":"` + sentinelAccess + `","refresh_token":"` + sentinelRefresh + `"}`},
		"api message":            {404, `{"message":` + desc + `}`},
		"server error":           {500, `{"message":` + desc + `}`},
		"forbidden":              {403, `{"message":` + desc + `}`},
		"redirect":               {307, `{"message":` + desc + `}`},
		"rate limit":             {429, `{"message":` + desc + `}`},
		"malformed with secrets": {200, `{"access_token":"` + sentinelAccess + `", "x":` + withBody},
		"graphql error":          {200, `{"data":null,"errors":[{"type":"X","message":` + desc + `}]}`},
		"graphql 4xx errors":     {422, `{"errors":[{"message":` + desc + `}]}`},
	}
}

func TestSecretsNeverLeak(t *testing.T) { // AC-29, AC-09, S-16
	calls := map[string]leakCall{
		"device code": {"", func(c *Client) (any, error) {
			return c.RequestDeviceCode(context.Background(), []string{"repo"})
		}},
		"poll": {sentinelDevice, func(c *Client) (any, error) {
			return c.PollDeviceToken(context.Background(), ports.DeviceCode{DeviceCode: ports.NewSecret(sentinelDevice)})
		}},
		"refresh": {sentinelRefresh, func(c *Client) (any, error) {
			return c.RefreshToken(context.Background(), ports.NewSecret(sentinelRefresh))
		}},
		"user": {sentinelPlainAccess, func(c *Client) (any, error) {
			return c.GetUser(context.Background(), ports.NewSecret(sentinelPlainAccess))
		}},
		"user with prefixed token": {sentinelAccess, func(c *Client) (any, error) {
			return c.GetUser(context.Background(), ports.NewSecret(sentinelAccess))
		}},
		"list": {sentinelPlainAccess, func(c *Client) (any, error) { // UC-02 AC-26
			return c.ListOwnedRepositories(context.Background(), ports.NewSecret(sentinelPlainAccess), "")
		}},
		"list with prefixed token": {sentinelAccess, func(c *Client) (any, error) {
			return c.ListOwnedRepositories(context.Background(), ports.NewSecret(sentinelAccess), "")
		}},
	}
	for cname, lc := range calls {
		for rname, resp := range leakResponses(lc.sent) {
			t.Run(cname+"/"+rname, func(t *testing.T) {
				headers := []string{"X-Echo", lc.sent + " " + sentinelAccess}
				if resp.status == 307 {
					headers = append(headers, "Location", "https://evil.example/?token="+url.QueryEscape(lc.sent))
				}
				s, c := newStub(t, fixed(resp.status, resp.body, headers...))
				got, err := lc.call(c)
				if err == nil {
					t.Fatal("expected an error")
				}
				for _, verb := range []string{"%v", "%+v", "%#v"} {
					assertNoSentinel(t, "error "+verb, fmt.Sprintf(verb, err))
					assertNoSentinel(t, "result "+verb, fmt.Sprintf(verb, got))
				}
				assertNoControl(t, err.Error())
				for _, r := range s.requests() {
					assertNoSentinel(t, "request URL", r.URL)
					assertNoSentinel(t, "request query", r.RawQuery)
				}
			})
		}
	}
}

func TestSecretsTravelOnlyInBodyOrHeader(t *testing.T) { // S-16, positive control for the leak test
	s, c := newStub(t, fixed(200, `{"error":"authorization_pending"}`))
	if _, err := c.PollDeviceToken(context.Background(), ports.DeviceCode{DeviceCode: ports.NewSecret(sentinelDevice)}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshToken(context.Background(), ports.NewSecret(sentinelRefresh)); err == nil {
		t.Fatal("refresh with a pending body should be rejected")
	}
	s.handler = fixed(200, userJSON, "X-OAuth-Scopes", "repo")
	if _, err := c.GetUser(context.Background(), ports.NewSecret(sentinelAccess)); err != nil {
		t.Fatal(err)
	}
	reqs := s.requests()
	if len(reqs) != 3 {
		t.Fatalf("requests = %d", len(reqs))
	}
	if !strings.Contains(reqs[0].Body, sentinelDevice) || !strings.Contains(reqs[1].Body, sentinelRefresh) ||
		reqs[2].Authorization != "Bearer "+sentinelAccess {
		t.Fatal("a secret did not travel in the request body or the Authorization header")
	}
	for _, r := range reqs {
		assertNoSentinel(t, "URL", r.URL)
	}
}

func TestGitHubTextIsSanitized(t *testing.T) { // AC-09, S-17, NFR-08
	evil := "AB\x1b[31mCD\r\n\U0000202E\x07"
	t.Run("user code and verification URL", func(t *testing.T) {
		body := `{"device_code":"dc","user_code":` + jsonString(evil) +
			`,"verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`
		_, c := newStub(t, fixed(200, body))
		dc, err := c.RequestDeviceCode(context.Background(), []string{"repo"})
		if err != nil {
			t.Fatal(err)
		}
		assertNoControl(t, dc.UserCode.String())
		assertNoControl(t, dc.VerificationURI.String())
		if dc.UserCode != text.Sanitize(evil) || !strings.HasPrefix(dc.VerificationURI.String(), "https://github.com/") {
			t.Fatalf("user code %q, URL %q", dc.UserCode, dc.VerificationURI)
		}
	})
	t.Run("foreign verification URL is never returned", func(t *testing.T) {
		body := `{"device_code":"dc","user_code":"AB","verification_uri":"https://evil.example/device","expires_in":900,"interval":5}`
		_, c := newStub(t, fixed(200, body))
		dc, err := c.RequestDeviceCode(context.Background(), []string{"repo"})
		if err == nil || !dc.VerificationURI.IsEmpty() || strings.Contains(err.Error(), "evil.example") {
			t.Fatalf("URL %q, err %v: the foreign URL must not be returned or quoted", dc.VerificationURI, err)
		}
	})
	t.Run("error description", func(t *testing.T) {
		_, c := newStub(t, fixed(200, `{"error":"zz\u001b[2J","error_description":`+jsonString(evil)+`}`))
		_, err := c.PollDeviceToken(context.Background(), ports.DeviceCode{DeviceCode: ports.NewSecret("d")})
		if err == nil {
			t.Fatal("expected an error")
		}
		assertNoControl(t, err.Error())
		if !strings.Contains(err.Error(), `\x1b[31m`) {
			t.Fatalf("error %q does not show the escaped text", err)
		}
	})
	t.Run("long detail is truncated", func(t *testing.T) {
		_, c := newStub(t, fixed(404, `{"message":"`+strings.Repeat("x", 5000)+`"}`))
		_, err := c.GetUser(context.Background(), ports.NewSecret("t"))
		if err == nil || len(err.Error()) > 600 {
			t.Fatalf("error length %d, want <= 600", len(err.Error()))
		}
	})
}

func assertNoControl(t *testing.T, s string) {
	t.Helper()
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			t.Fatalf("text has U+%04X: %q", r, s)
		}
	}
}
