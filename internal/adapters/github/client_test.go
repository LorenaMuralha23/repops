package github

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

func TestProductionClientConfiguration(t *testing.T) {
	c := New()
	if ClientID != "Ov23liLmkeF9Tf2GyYpp" { // D-026
		t.Fatalf("ClientID = %q", ClientID)
	}
	if c.authBase != "https://github.com" || c.apiBase != "https://api.github.com" {
		t.Fatalf("bases = %q, %q", c.authBase, c.apiBase)
	}
	if c.http.Timeout != 30*time.Second { // ADR-0005 item 7
		t.Fatalf("timeout = %v, want 30s", c.http.Timeout)
	}
	if c.http.CheckRedirect == nil || !errors.Is(c.http.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Fatal("redirects are not refused")
	}
	tr, ok := c.http.Transport.(*allowlistTransport)
	if !ok {
		t.Fatalf("transport is %T, want *allowlistTransport", c.http.Transport)
	}
	want := []string{
		"POST https://github.com/login/device/code",
		"POST https://github.com/login/oauth/access_token",
		"GET https://api.github.com/user",
		"POST https://api.github.com/graphql",
	}
	if c.listingCap != 32<<20 || maxListingBody != 32<<20 || maxBody != 1<<20 { // D-048 (plan D-6)
		t.Fatalf("listing cap = %d (const %d), auth cap = %d", c.listingCap, maxListingBody, maxBody)
	}
	if len(tr.allowed) != len(want) {
		t.Fatalf("allowlist = %v", tr.allowed)
	}
	for i, e := range tr.allowed {
		if got := e.method + " " + e.scheme + "://" + e.host + e.path; got != want[i] {
			t.Errorf("allowlist[%d] = %q, want %q", i, got, want[i])
		}
	}
}

// countingTransport counts requests that got past the allowlist.
type countingTransport struct{ n atomic.Int32 }

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return &http.Response{StatusCode: 200, Body: http.NoBody, Header: http.Header{}, Request: r}, nil
}

func TestAllowlistRefusesEverythingElse(t *testing.T) { // plan §6, S-16
	base := &countingTransport{}
	tr := newAllowlist(base, "https://github.com", "https://api.github.com")
	refused := []struct{ method, url string }{
		{"GET", "https://github.com/login/device/code"},
		{"POST", "https://github.com/login/device/code?client_id=x"},
		{"POST", "https://github.com/login/device/code#frag"},
		{"POST", "http://github.com/login/device/code"},
		{"POST", "https://evil.example/login/device/code"},
		{"POST", "https://user:pw@github.com/login/oauth/access_token"},
		{"POST", "https://api.github.com/login/oauth/access_token"},
		{"POST", "https://github.com/login/oauth/access_token/"},
		{"POST", "https://github.com/login%2Foauth/access_token"},
		{"POST", "https://api.github.com/user"},
		{"PATCH", "https://api.github.com/user"},
		{"GET", "https://api.github.com/user/repos"},
		{"GET", "https://api.github.com/user?access_token=x"},
		{"GET", "https://github.com/user"},
		// Requirement change, not a weakened test: until UC-05 this list had
		// the row DELETE https://api.github.com/repos/o/r. D-064 (spec S-13)
		// allows DELETE on exactly /repos/{owner}/{repo} on the API host; that
		// form is tested as allowed in allowlist_repos_test.go. DELETE stays
		// refused everywhere else:
		{"DELETE", "https://api.github.com/user"},
		{"DELETE", "https://api.github.com/graphql"},
		{"DELETE", "https://github.com/login/device/code"},
		{"DELETE", "https://github.com/login/oauth/access_token"},
		{"DELETE", "https://github.com/repos/o/r"},
		{"DELETE", "https://api.github.com/repos/o"},
		{"DELETE", "https://api.github.com/repos/o/r/x"},
		{"DELETE", "https://api.github.com/repositories/1"},
		{"delete", "https://api.github.com/repos/o/r"},
		{"GET", "https://api.github.com/graphql"},
		{"POST", "https://api.github.com/graphql?query=x"},
		{"POST", "https://api.github.com/graphql/"},
		{"POST", "https://github.com/graphql"},
		{"POST", "http://api.github.com/graphql"},
		{"POST", "https://api.github.com/api/graphql"},
	}
	for _, r := range refused {
		u, err := url.Parse(r.url)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tr.RoundTrip(&http.Request{Method: r.method, URL: u, Header: http.Header{}})
		if !errors.Is(err, errBlocked) {
			t.Errorf("%s %s: error = %v, want errBlocked", r.method, r.url, err)
		}
	}
	if n := base.n.Load(); n != 0 {
		t.Fatalf("%d refused requests reached the network", n)
	}
	allowed := []struct{ method, url string }{
		{"POST", "https://github.com/login/device/code"},
		{"POST", "https://github.com/login/oauth/access_token"},
		{"GET", "https://api.github.com/user"},
		{"POST", "https://api.github.com/graphql"},
	}
	for _, r := range allowed {
		u, _ := url.Parse(r.url)
		if _, err := tr.RoundTrip(&http.Request{Method: r.method, URL: u, Header: http.Header{}}); err != nil {
			t.Errorf("%s %s refused: %v", r.method, r.url, err)
		}
	}
	if n := base.n.Load(); n != 4 {
		t.Fatalf("allowed requests sent = %d, want 4", n)
	}
}

func TestRequestShapes(t *testing.T) { // ADR-0003 items 1-2, D-028, S-16
	ctx := context.Background()
	t.Run("device code", func(t *testing.T) {
		s, c := newStub(t, fixed(200, deviceCodeJSON))
		if _, err := c.RequestDeviceCode(ctx, []string{"repo", "delete_repo"}); err != nil {
			t.Fatal(err)
		}
		r := only(t, s)
		assertForm(t, r, "/login/device/code", url.Values{"client_id": {ClientID}, "scope": {"repo delete_repo"}})
	})
	t.Run("poll", func(t *testing.T) {
		s, c := newStub(t, fixed(200, tokenJSON))
		if _, err := c.PollDeviceToken(ctx, testfakes.ContractDeviceCodeInput()); err != nil {
			t.Fatal(err)
		}
		assertForm(t, only(t, s), "/login/oauth/access_token", url.Values{
			"client_id":   {ClientID},
			"device_code": {testfakes.ContractDeviceCode},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		})
	})
	t.Run("refresh", func(t *testing.T) {
		s, c := newStub(t, fixed(200, tokenJSON))
		if _, err := c.RefreshToken(ctx, ports.NewSecret(testfakes.ContractRefreshToken)); err != nil {
			t.Fatal(err)
		}
		assertForm(t, only(t, s), "/login/oauth/access_token", url.Values{
			"client_id":     {ClientID},
			"grant_type":    {"refresh_token"},
			"refresh_token": {testfakes.ContractRefreshToken},
		})
	})
	t.Run("user", func(t *testing.T) {
		s, c := newStub(t, fixed(200, userJSON, "X-OAuth-Scopes", "repo"))
		if _, err := c.GetUser(ctx, ports.NewSecret(testfakes.ContractAccessToken)); err != nil {
			t.Fatal(err)
		}
		r := only(t, s)
		if r.Method != "GET" || r.Path != "/user" || r.Host != hostOf(s.api.URL) || r.Body != "" || r.RawQuery != "" {
			t.Fatalf("request = %s %s%s body %d bytes", r.Method, r.Host, r.URL, len(r.Body))
		}
		if r.Authorization != "Bearer "+testfakes.ContractAccessToken {
			t.Fatal("Authorization header does not carry the bearer token")
		}
		if r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" ||
			r.Header.Get("User-Agent") == "" {
			t.Fatalf("headers = %v", r.Header)
		}
	})
}

func only(t *testing.T, s *stub) recorded {
	t.Helper()
	reqs := s.requests()
	if len(reqs) != 1 {
		t.Fatalf("requests sent = %d, want 1", len(reqs))
	}
	return reqs[0]
}

func hostOf(base string) string {
	u, _ := url.Parse(base)
	return u.Host
}

func assertForm(t *testing.T, r recorded, path string, want url.Values) {
	t.Helper()
	if r.Method != "POST" || r.Path != path || r.RawQuery != "" {
		t.Fatalf("request = %s %s, want POST %s without a query", r.Method, r.URL, path)
	}
	if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if r.Header.Get("Accept") != "application/json" || r.Authorization != "" {
		t.Fatalf("Accept = %q, Authorization set = %v", r.Header.Get("Accept"), r.Authorization != "")
	}
	got, err := url.ParseQuery(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("form has %d fields, want %d (keys %v)", len(got), len(want), keys(got))
	}
	for k, v := range want {
		if got.Get(k) != v[0] {
			t.Errorf("form field %q differs", k) // values may be secrets: not printed
		}
	}
	if got.Has("client_secret") {
		t.Error("a client secret was sent")
	}
}

func keys(v url.Values) []string {
	var out []string
	for k := range v {
		out = append(out, k)
	}
	return out
}

func TestRedirectsAreNeverFollowed(t *testing.T) { // S-16, AC-44, ADR-0005 item 3
	calls := map[string]func(c *Client) error{
		"device code": func(c *Client) error {
			_, err := c.RequestDeviceCode(context.Background(), []string{"repo"})
			return err
		},
		"poll": func(c *Client) error {
			_, err := c.PollDeviceToken(context.Background(), testfakes.ContractDeviceCodeInput())
			return err
		},
		"refresh": func(c *Client) error {
			_, err := c.RefreshToken(context.Background(), ports.NewSecret(testfakes.ContractRefreshToken))
			return err
		},
		"user": func(c *Client) error {
			_, err := c.GetUser(context.Background(), ports.NewSecret(testfakes.ContractAccessToken))
			return err
		},
	}
	for name, call := range calls {
		for _, status := range []int{301, 302, 303, 307, 308} {
			t.Run(name+"/"+http.StatusText(status), func(t *testing.T) {
				var s *stub
				s, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/elsewhere" {
						reply(w, 200, tokenJSON)
						return
					}
					// Point the redirect at an allowed endpoint, so only the
					// redirect policy (not the allowlist) can stop it.
					target := s.auth.URL + "/login/oauth/access_token"
					if r.URL.Path == "/login/oauth/access_token" {
						target = s.auth.URL + "/login/device/code"
					}
					reply(w, status, `{"message":"Moved"}`, "Location", target)
				})
				err := call(c)
				var u *ports.UnexpectedError
				if !errors.As(err, &u) || u.Status != status || !u.Redirect() {
					t.Fatalf("error = %v, want UnexpectedError with HTTP %d", err, status)
				}
				if n := len(s.requests()); n != 1 {
					t.Fatalf("requests sent = %d, want 1 (redirect followed or body re-sent)", n)
				}
			})
		}
	}
}

func TestNetworkFailures(t *testing.T) { // AC-08 (adapter part), S-7
	t.Run("timeout", func(t *testing.T) {
		release := make(chan struct{})
		s, _ := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		})
		t.Cleanup(func() { close(release) })
		c := newClient(s.auth.URL, s.api.URL, 100*time.Millisecond)
		_, err := c.PollDeviceToken(context.Background(), testfakes.ContractDeviceCodeInput())
		var n *ports.NetworkError
		if !errors.As(err, &n) || n.Step != ports.StepPoll || !n.Timeout {
			t.Fatalf("error = %v, want a poll NetworkError with Timeout", err)
		}
		if got := len(s.requests()); got != 1 {
			t.Fatalf("requests sent = %d, want 1 (a failed poll is not re-sent)", got)
		}
	})
	t.Run("connection refused", func(t *testing.T) {
		s, c := newStub(t, fixed(200, `{}`))
		s.api.Close()
		_, err := c.GetUser(context.Background(), ports.NewSecret("x"))
		var n *ports.NetworkError
		if !errors.As(err, &n) || n.Step != ports.StepValidation || n.Timeout {
			t.Fatalf("error = %v, want a validation NetworkError", err)
		}
	})
}

func TestContextCancellation(t *testing.T) { // AC-33 support: interrupts are not network errors
	t.Run("already cancelled: nothing is sent", func(t *testing.T) {
		s, c := newStub(t, fixed(200, tokenJSON))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := c.PollDeviceToken(ctx, testfakes.ContractDeviceCodeInput()); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
		if n := len(s.requests()); n != 0 {
			t.Fatalf("requests sent = %d, want 0", n)
		}
	})
	t.Run("cancelled in flight", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		s, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			cancel()
			<-r.Context().Done()
		})
		_, err := c.PollDeviceToken(ctx, testfakes.ContractDeviceCodeInput())
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
		var n *ports.NetworkError
		if errors.As(err, &n) {
			t.Fatal("an interrupt was reported as a network error")
		}
		if got := len(s.requests()); got != 1 {
			t.Fatalf("requests sent = %d, want 1", got)
		}
	})
}

func TestOversizedBodyIsUnexpected(t *testing.T) {
	big := `{"login":"` + strings.Repeat("a", maxBody) + `"}`
	_, c := newStub(t, fixed(200, big, "X-OAuth-Scopes", "repo"))
	_, err := c.GetUser(context.Background(), ports.NewSecret("x"))
	var u *ports.UnexpectedError
	if !errors.As(err, &u) || !strings.Contains(u.Detail.String(), "too large") {
		t.Fatalf("error = %v, want UnexpectedError about the size", err)
	}
}

// QA-V14: the body limit stops reading early; an endless body cannot exhaust
// memory or run until the timeout.
func TestEndlessBodyIsCutEarly(t *testing.T) {
	_, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-OAuth-Scopes", "repo")
		w.WriteHeader(200)
		chunk := []byte(strings.Repeat("a", 32*1024))
		for {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			select {
			case <-r.Context().Done():
				return
			default:
			}
		}
	})
	start := time.Now()
	_, err := c.GetUser(context.Background(), ports.NewSecret("x"))
	var u *ports.UnexpectedError
	if !errors.As(err, &u) || !strings.Contains(u.Detail.String(), "too large") {
		t.Fatalf("error = %v, want UnexpectedError about the size", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("took %v: the body was not cut at the limit", elapsed)
	}
}

// QA-V16: a request outside the allowlist, made through Client, fails as an
// unexpected response and never reaches the network.
func TestClientRequestOutsideAllowlist(t *testing.T) {
	s, c := newStub(t, fixed(200, userJSON, "X-OAuth-Scopes", "repo"))
	c.apiBase = s.api.URL + "/elsewhere" // GET /elsewhere/user is not allowlisted
	_, err := c.GetUser(context.Background(), ports.NewSecret("x"))
	var u *ports.UnexpectedError
	if !errors.As(err, &u) || !strings.Contains(u.Detail.String(), "allowlist") {
		t.Fatalf("error = %v, want UnexpectedError naming the allowlist", err)
	}
	var n *ports.NetworkError
	if errors.As(err, &n) {
		t.Fatal("an allowlist refusal was reported as a network error")
	}
	if got := len(s.requests()); got != 0 {
		t.Fatalf("requests reaching the stub = %d, want 0", got)
	}
}
