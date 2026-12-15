package github

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// UC-05 slice 1 (plan §4.2, §4.6; spec §4.11, S-13, S-14): the adapter half of
// AC-18 (status and error typing of the DELETE, the Location never requested)
// and AC-20 (request shape, NotSent, one request, the identifier read).

func deleteRepo(ctx context.Context, c *Client) (ports.RepositoryDeletion, error) {
	return c.DeleteRepository(ctx, tok, "octo-user", "alpha")
}

func TestDeleteRepositoryRequestShape(t *testing.T) { // AC-18, AC-20: no body, no idempotency header
	var te []string
	var cl int64
	s, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
		te, cl = r.TransferEncoding, r.ContentLength
		reply(w, 204, ``)
	})
	d, err := c.DeleteRepository(context.Background(), ports.NewSecret(sentinelPlainAccess), "octo-user", "alpha.repo_1-x")
	if err != nil || d.Status != 204 {
		t.Fatalf("deletion = %+v, %v, want status 204 and no error", d, err)
	}
	r := only(t, s)
	if r.Method != "DELETE" || r.Path != "/repos/octo-user/alpha.repo_1-x" || r.RawQuery != "" || r.Body != "" {
		t.Fatalf("request = %+v", r)
	}
	if cl != 0 || len(te) != 0 || r.Header.Get("Content-Length") != "" || r.Header.Get("Content-Type") != "" {
		t.Fatalf("ContentLength %d, Transfer-Encoding %v, headers %v: want no body at all", cl, te, r.Header)
	}
	if r.Authorization != "Bearer "+sentinelPlainAccess || r.Header.Get("Accept") != "application/vnd.github+json" ||
		r.Header.Get("X-GitHub-Api-Version") != apiVersion || r.Header.Get("User-Agent") != userAgent {
		t.Fatalf("headers = %v", r.Header)
	}
	for _, h := range []string{"Idempotency-Key", "X-Idempotency-Key"} {
		if len(r.Header.Values(h)) != 0 {
			t.Errorf("header %s is set", h)
		}
	}
}

// The request handed to the transport has no replay path: Body is http.NoBody,
// GetBody is nil, the length is 0 and no idempotency header exists, so Go's
// Request.isReplayable is false for this DELETE (QA plan review §4.2).
func TestDeleteRepositoryRequestIsNotReplayable(t *testing.T) { // AC-20
	var got *http.Request
	c := newClient("https://github.com", "https://api.github.com", time.Second)
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		got = r
		return &http.Response{StatusCode: 204, Body: http.NoBody, Header: http.Header{}, Request: r}, nil
	})
	if _, err := c.DeleteRepository(context.Background(), tok, "o", "r"); err != nil {
		t.Fatal(err)
	}
	if got.Method != http.MethodDelete || got.URL.String() != "https://api.github.com/repos/o/r" {
		t.Fatalf("request %s %s", got.Method, got.URL)
	}
	if got.Body != http.NoBody || got.GetBody != nil || got.ContentLength != 0 || len(got.TransferEncoding) != 0 {
		t.Fatalf("Body %v, GetBody set %v, ContentLength %d, TransferEncoding %v", got.Body, got.GetBody != nil,
			got.ContentLength, got.TransferEncoding)
	}
	for _, h := range []string{"Idempotency-Key", "X-Idempotency-Key"} {
		if len(got.Header.Values(h)) != 0 {
			t.Errorf("header %s is set", h)
		}
	}
}

func TestDeleteRepository2xxIsAlwaysAnAnswerNotAnError(t *testing.T) { // S-14: the operation decides
	for _, status := range []int{200, 201, 202, 203, 204, 299} {
		for _, body := range []string{``, `{}`, repoBody("public"), `not json`, `{"message":"x"}`} {
			if status == 204 && body != `` {
				continue // a 204 carries no body
			}
			s, c := newStub(t, fixed(status, body))
			d, err := deleteRepo(context.Background(), c)
			if err != nil || d.Status != status {
				t.Errorf("status %d body %q: %+v, %v", status, body, d, err)
			}
			if n := len(s.requests()); n != 1 {
				t.Errorf("status %d: %d requests", status, n)
			}
		}
	}
}

func TestDeleteRepositoryClassifiesEveryOtherAnswer(t *testing.T) { // AC-18 (adapter half), S-14
	const del = ports.StepRepositoryDelete
	reset := strconv.FormatInt(time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC).Unix(), 10)
	unexpectedWith := func(status int, detail string) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			t.Helper()
			var u *ports.UnexpectedError
			if !errors.As(err, &u) || u.Step != del || u.Status != status || u.Detail.String() != detail {
				t.Fatalf("error = %#v, want *UnexpectedError step %v status %d detail %q", err, del, status, detail)
			}
		}
	}
	forbiddenWith := func(sso bool) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			t.Helper()
			var f *ports.ForbiddenError
			if !errors.As(err, &f) || f.Step != del || f.SSO != sso || f.Detail.String() != "Must have admin rights to Repository." {
				t.Fatalf("error = %#v, want *ForbiddenError SSO %v with GitHub's message", err, sso)
			}
		}
	}
	rateLimited := func(secondary bool) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			t.Helper()
			var r *ports.RateLimitError
			if !errors.As(err, &r) || r.Step != del || r.Secondary != secondary {
				t.Fatalf("error = %#v, want *RateLimitError secondary %v", err, secondary)
			}
		}
	}
	admin := `{"message":"Must have admin rights to Repository.","documentation_url":"https://docs.github.com/rest"}`
	cases := []struct {
		name    string
		handler http.HandlerFunc
		check   func(*testing.T, error)
	}{
		{"401", fixed(401, `{"message":"Bad credentials"}`), func(t *testing.T, err error) {
			if !errors.Is(err, ports.ErrRejected) {
				t.Fatalf("error = %v, want ErrRejected", err)
			}
		}},
		{"403 SSO", fixed(403, admin, "X-RateLimit-Remaining", "4999", "X-GitHub-SSO", "required; url=https://github.com/orgs/x/sso"), forbiddenWith(true)},
		{"403 other", fixed(403, admin, "X-RateLimit-Remaining", "4999"), forbiddenWith(false)},
		{"403 primary rate limit", fixed(403, `{"message":"API rate limit exceeded"}`, "X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset), rateLimited(false)},
		{"403 secondary rate limit", fixed(403, `{"message":"`+secondaryMessage+`"}`, "X-RateLimit-Remaining", "4990"), rateLimited(true)},
		{"429", fixed(429, `{"message":"slow down"}`, "Retry-After", "30"), rateLimited(true)},
		{"404", fixed(404, `{"message":"Not Found"}`), unexpectedWith(404, "Not Found")},
		{"409", fixed(409, `{"message":"Repository is locked."}`), unexpectedWith(409, "Repository is locked.")},
		{"422", fixed(422, `{"message":"Validation Failed","errors":[{"message":"extra"}]}`), unexpectedWith(422, "Validation Failed")},
		{"400", fixed(400, `{"message":"Problems parsing JSON"}`), unexpectedWith(400, "Problems parsing JSON")},
		{"410", fixed(410, `not json`), unexpectedWith(410, "")},
		{"500", fixed(500, `{"message":"Server Error"}`), unexpectedWith(500, "Server Error")},
		{"502 html", fixed(502, `<html>Bad Gateway</html>`, "Content-Type", "text/html"), unexpectedWith(502, "")},
		{"2xx with a body over the cap", fixed(200, `{"x":"`+strings.Repeat("x", maxBody)+`"}`), unexpectedWith(200, "response body too large")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, c := newStub(t, tc.handler)
			d, err := deleteRepo(context.Background(), c)
			tc.check(t, err)
			if d != (ports.RepositoryDeletion{}) {
				t.Fatalf("deletion = %+v alongside an error", d)
			}
			if reqs := s.requests(); len(reqs) != 1 || reqs[0].Method != "DELETE" {
				t.Fatalf("requests = %+v, want exactly one DELETE", reqs)
			}
		})
	}
}

// AC-18: a 3xx is a redirect error, never followed: the Location target gets no
// request and the DELETE is not re-sent.
func TestDeleteRepositoryRedirectIsNeverFollowed(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		var second atomic.Int32
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			second.Add(1)
			reply(w, 204, ``)
		}))
		s, c := newStub(t, fixed(status, `{"message":"moved"}`, "Location", other.URL+"/repos/o/r"))
		_, err := deleteRepo(context.Background(), c)
		var u *ports.UnexpectedError
		if !errors.As(err, &u) || !u.Redirect() || u.Status != status || u.Step != ports.StepRepositoryDelete {
			t.Errorf("%d: error = %v, want a redirect *UnexpectedError", status, err)
		}
		if n := len(s.requests()); n != 1 || second.Load() != 0 {
			t.Errorf("%d: first server saw %d, Location target saw %d, want 1 and 0", status, n, second.Load())
		}
		other.Close()
	}
}

func TestDeleteRepositoryValidatesSegmentsBeforeSending(t *testing.T) { // S-13, AC-20
	for _, seg := range badSegments {
		for _, pos := range []string{"owner", "name"} {
			owner, name := "o", "r"
			if pos == "owner" {
				owner = seg
			} else {
				name = seg
			}
			// Through the stub (allowlist present) and with the transport replaced
			// by a counter (the adapter's own check alone).
			s, c := newStub(t, fixed(204, ``))
			_, err := c.DeleteRepository(context.Background(), tok, owner, name)
			var ne *ports.NetworkError
			if !errors.As(err, &ne) || !ne.NotSent || ne.Step != ports.StepRepositoryDelete {
				t.Errorf("%s %q: error = %v, want a NotSent *NetworkError", pos, seg, err)
			}
			if n := len(s.requests()); n != 0 {
				t.Errorf("%s %q: %d requests were sent", pos, seg, n)
			}
			var sent atomic.Int32
			bare := newClient("https://github.com", "https://api.github.com", time.Second)
			bare.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				sent.Add(1)
				return nil, errors.New("must not be sent")
			})
			_, err = bare.DeleteRepository(context.Background(), tok, owner, name)
			if !errors.As(err, &ne) || !ne.NotSent || sent.Load() != 0 {
				t.Errorf("%s %q (adapter alone): error %v, %d requests", pos, seg, err, sent.Load())
			}
		}
	}
}

func TestDeleteRepositoryNotSentIsDecidedByAConnection(t *testing.T) { // AC-20, H-3
	notSent := func(t *testing.T, err error, want bool) *ports.NetworkError {
		t.Helper()
		var ne *ports.NetworkError
		if !errors.As(err, &ne) || ne.Step != ports.StepRepositoryDelete || ne.NotSent != want {
			t.Fatalf("error = %#v, want a *NetworkError for the deletion with NotSent %v", err, want)
		}
		return ne
	}
	call := func(c *Client) error { _, err := deleteRepo(context.Background(), c); return err }
	t.Run("closed port", func(t *testing.T) {
		s, c := newStub(t, fixed(204, ``))
		s.api.Close()
		notSent(t, call(c), true)
	})
	t.Run("DNS failure from a DialContext override", func(t *testing.T) {
		s, c := newStub(t, fixed(204, ``))
		c.http.Transport.(*allowlistTransport).base.(*http.Transport).DialContext = func(context.Context, string, string) (net.Conn, error) {
			return nil, &net.DNSError{Err: "no such host", Name: "api.invalid", IsNotFound: true}
		}
		notSent(t, call(c), true)
		if len(s.requests()) != 0 {
			t.Fatal("a request reached the stub")
		}
	})
	t.Run("TLS handshake failure (untrusted certificate)", func(t *testing.T) {
		s := newH2Stub(t)
		c := newClient(s.srv.URL, s.srv.URL, 5*time.Second) // the stub's certificate is not trusted
		notSent(t, call(c), true)
		if len(s.requests()) != 0 {
			t.Fatal("a request reached the stub")
		}
	})
	t.Run("blocked by the allowlist", func(t *testing.T) {
		s, c := newStub(t, fixed(204, ``))
		c.apiBase = "https://evil.example"
		notSent(t, call(c), true)
		if len(s.requests()) != 0 {
			t.Fatal("a request reached the stub")
		}
	})
	t.Run("connection dropped after the request", func(t *testing.T) {
		s, c := newStub(t, func(w http.ResponseWriter, _ *http.Request) {
			if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = conn.Close()
			}
		})
		notSent(t, call(c), false)
		if n := len(s.requests()); n != 1 {
			t.Fatalf("requests = %d, want 1", n)
		}
	})
	t.Run("timeout after the connection", func(t *testing.T) {
		release := make(chan struct{})
		s, c := newStub(t, func(http.ResponseWriter, *http.Request) { <-release })
		t.Cleanup(func() { close(release) })
		c.http.Timeout = 150 * time.Millisecond
		if ne := notSent(t, call(c), false); !ne.Timeout {
			t.Fatal("Timeout is false")
		}
		if n := len(s.requests()); n != 1 {
			t.Fatalf("requests = %d, want 1", n)
		}
	})
	t.Run("body cut after the status line", func(t *testing.T) {
		_, c := newStub(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "500")
			w.WriteHeader(200)
			_, _ = w.Write([]byte(`{"id":1`))
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		})
		notSent(t, call(c), false)
	})
}

// TestDeleteRepositoryDropAfterSendIsAmbiguous: the production client against
// the h2-offering stub, the connection dropped after the DELETE was read:
// exactly one HTTP/1 request, NotSent false (AC-20).
func TestDeleteRepositoryDropAfterSendIsAmbiguous(t *testing.T) {
	s := newH2Stub(t)
	s.drop.Store(true)
	_, err := deleteRepo(context.Background(), s.productionClient(t))
	var ne *ports.NetworkError
	if !errors.As(err, &ne) || ne.NotSent || ne.Step != ports.StepRepositoryDelete {
		t.Fatalf("error = %v, want a *NetworkError for the deletion with NotSent false (the request was sent)", err)
	}
	reqs := s.requests()
	if len(reqs) != 1 || reqs[0].protoMajor != 1 || reqs[0].alpn == "h2" {
		t.Fatalf("requests = %+v, want exactly one HTTP/1 request", reqs)
	}
	if n := s.conns.Load(); n != 1 {
		t.Fatalf("connections = %d, want 1", n)
	}
}

// TestGoawayControlAndDelete is the GOAWAY control of QA-U1-1 for the DELETE:
// a default HTTP/2 client replays a bodiless DELETE on GOAWAY (so the check
// below is meaningful), and the production client sends exactly one request,
// over HTTP/1.1, whose failure may have been sent.
func TestGoawayControlAndDelete(t *testing.T) {
	t.Run("control: default transport replays a bodiless DELETE", func(t *testing.T) {
		g := newGoawayServer(t)
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = &tls.Config{RootCAs: x509.NewCertPool()}
		tr.TLSClientConfig.RootCAs.AddCert(g.cert)
		t.Cleanup(tr.CloseIdleConnections)
		req, _ := http.NewRequest(http.MethodDelete, g.url()+"/repos/octo-user/alpha", http.NoBody)
		resp, err := (&http.Client{Transport: tr, Timeout: 500 * time.Millisecond}).Do(req) // replays are bounded by this
		if resp != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			t.Fatal("control: expected an error")
		}
		if n := g.h2.Load(); n < 2 {
			t.Fatalf("control: the default transport sent %d HTTP/2 request(s), want a replay (>= 2); the GOAWAY server does not prove anything", n)
		}
	})
	t.Run("production client sends one HTTP/1.1 DELETE", func(t *testing.T) {
		g := newGoawayServer(t)
		c := newClient(g.url(), g.url(), 5*time.Second)
		tr := c.http.Transport.(*allowlistTransport).base.(*http.Transport)
		tr.TLSClientConfig.RootCAs = x509.NewCertPool()
		tr.TLSClientConfig.RootCAs.AddCert(g.cert)
		_, err := deleteRepo(context.Background(), c)
		var ne *ports.NetworkError
		if !errors.As(err, &ne) || ne.NotSent {
			t.Fatalf("error = %v, want a *NetworkError with NotSent false", err)
		}
		if h2, h1 := g.h2.Load(), g.h1.Load(); h2 != 0 || h1 != 1 {
			t.Fatalf("requests: h2 = %d, http/1.1 = %d, want 0 and 1", h2, h1)
		}
	})
}

func TestNewRepositoryMethodsReturnTheContextError(t *testing.T) { // AC-21 (adapter half), QA-V93
	calls := map[string]func(context.Context, *Client) error{
		"DeleteRepository":  func(ctx context.Context, c *Client) error { _, err := deleteRepo(ctx, c); return err },
		"GetRepositoryByID": func(ctx context.Context, c *Client) error { _, err := c.GetRepositoryByID(ctx, tok, 101); return err },
	}
	for name, call := range calls {
		t.Run(name+"/before", func(t *testing.T) {
			s, c := newStub(t, fixed(200, repoBody("public")))
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := call(ctx, c); err != context.Canceled { //nolint:errorlint // the plan requires the error itself
				t.Fatalf("error = %#v, want context.Canceled itself", err)
			}
			if len(s.requests()) != 0 {
				t.Fatal("a request was sent with a cancelled context")
			}
		})
		t.Run(name+"/during", func(t *testing.T) {
			arrived := make(chan struct{})
			release := make(chan struct{})
			_, c := newStub(t, func(_ http.ResponseWriter, r *http.Request) {
				close(arrived)
				select {
				case <-release:
				case <-r.Context().Done():
				}
			})
			t.Cleanup(func() { close(release) })
			ctx, cancel := context.WithCancel(context.Background())
			go func() { <-arrived; cancel() }()
			start := time.Now()
			if err := call(ctx, c); err != context.Canceled { //nolint:errorlint
				t.Fatalf("error = %#v, want context.Canceled itself", err)
			}
			if d := time.Since(start); d > 2*time.Second {
				t.Fatalf("the cancel took %v, want well under the client timeout", d)
			}
		})
		t.Run(name+"/deadline", func(t *testing.T) {
			release := make(chan struct{})
			_, c := newStub(t, func(http.ResponseWriter, *http.Request) { <-release })
			t.Cleanup(func() { close(release) })
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			if err := call(ctx, c); err != context.DeadlineExceeded { //nolint:errorlint
				t.Fatalf("error = %#v, want context.DeadlineExceeded itself", err)
			}
		})
	}
	t.Run("DeleteRepository/cancel while reading the body", func(t *testing.T) {
		flushed, release := make(chan struct{}), make(chan struct{})
		_, c := newStub(t, stalledBody(flushed, release))
		t.Cleanup(func() { close(release) })
		ctx, cancel := context.WithCancel(context.Background())
		go func() { <-flushed; cancel() }()
		if _, err := deleteRepo(ctx, c); err != context.Canceled { //nolint:errorlint
			t.Fatalf("error = %#v, want context.Canceled itself", err)
		}
	})
}

func TestGetRepositoryByIDRequestShape(t *testing.T) { // AC-20, spec §4.11 read 1
	s, c := newStub(t, fixed(200, repoBody("private")))
	st, err := c.GetRepositoryByID(context.Background(), ports.NewSecret(sentinelPlainAccess), 101)
	if err != nil || st != (ports.RepoState{ID: 101, Owner: "octo-user", Name: "alpha", Visibility: "private",
		Private: ports.FlagTrue, IsFork: ports.FlagFalse, IsArchived: ports.FlagFalse}) {
		t.Fatalf("state = %+v, %v", st, err)
	}
	r := only(t, s)
	if r.Method != "GET" || r.Path != "/repositories/101" || r.URL != "/repositories/101" || r.RawQuery != "" || r.Body != "" {
		t.Fatalf("request = %+v", r)
	}
	if r.Authorization != "Bearer "+sentinelPlainAccess || r.Header.Get("Accept") != "application/vnd.github+json" ||
		r.Header.Get("X-GitHub-Api-Version") != apiVersion || r.Header.Get("User-Agent") != userAgent {
		t.Fatalf("headers = %v", r.Header)
	}
	for _, h := range []string{"Idempotency-Key", "X-Idempotency-Key", "Content-Type"} {
		if r.Header.Get(h) != "" {
			t.Errorf("header %s is set on a GET", h)
		}
	}
	// The largest identifier is sent as its decimal text.
	s, c = newStub(t, fixed(200, repoBody("private")))
	if _, err := c.GetRepositoryByID(context.Background(), tok, math.MaxInt64); err != nil {
		t.Fatal(err)
	}
	if r := only(t, s); r.Path != "/repositories/9223372036854775807" {
		t.Fatalf("path = %q", r.Path)
	}
}

func TestGetRepositoryByIDRefusesANonPositiveIDBeforeSending(t *testing.T) { // AC-20
	for _, id := range []int64{0, -1, -101, math.MinInt64} {
		s, c := newStub(t, fixed(200, repoBody("private")))
		_, err := c.GetRepositoryByID(context.Background(), tok, id)
		var u *ports.UnexpectedError
		if !errors.As(err, &u) || u.Status != 0 || u.Step != ports.StepRepositoryRead {
			t.Errorf("id %d: error = %v, want *UnexpectedError with Status 0", id, err)
		}
		if n := len(s.requests()); n != 0 {
			t.Errorf("id %d: %d requests were sent", id, n)
		}
		var sent atomic.Int32
		bare := newClient("https://github.com", "https://api.github.com", time.Second)
		bare.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			sent.Add(1)
			return nil, errors.New("must not be sent")
		})
		if _, err := bare.GetRepositoryByID(context.Background(), tok, id); !errors.As(err, &u) || u.Status != 0 || sent.Load() != 0 {
			t.Errorf("id %d (adapter alone): error %v, %d requests", id, err, sent.Load())
		}
	}
}

// The identifier read parses and classifies exactly as GetRepository (plan
// §4.2 "same parser"): for every answer, both give the same state and the same
// error text and type.
func TestGetRepositoryByIDAnswersLikeGetRepository(t *testing.T) {
	answers := []struct {
		status  int
		body    string
		headers []string
	}{
		{200, repoBody("public"), nil},
		{200, `{}`, nil},
		{200, `{"id":"101","name":"a"}`, nil},
		{200, `{"id":0,"visibility":"INTERNAL","private":true}`, nil},
		{200, `{"fork":null,"archived":true}`, nil},
		{200, `{"id":`, nil},
		{200, `null`, nil},
		{200, `[]`, nil},
		{200, ``, nil},
		{200, `{"private":"yes"}`, nil},
		{201, repoBody("public"), nil},
		{204, ``, nil},
		{301, `{"message":"Moved Permanently"}`, []string{"Location", "https://example.invalid/repositories/7"}},
		{401, `{"message":"Bad credentials"}`, nil},
		{403, `{"message":"Resource protected"}`, []string{"X-RateLimit-Remaining", "4999", "X-GitHub-SSO", "required; url=x"}},
		{403, `{"message":"Resource protected"}`, []string{"X-RateLimit-Remaining", "4999"}},
		{403, `{"message":"API rate limit exceeded"}`, []string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", "1765447200"}},
		{429, `{"message":"slow"}`, []string{"Retry-After", "5"}},
		{404, `{"message":"Not Found"}`, nil},
		{409, `{"message":"Conflict"}`, nil},
		{500, `{"message":"Server Error"}`, nil},
		{502, `<html>Bad Gateway</html>`, []string{"Content-Type", "text/html"}},
		{200, `{"id":1,"name":"` + strings.Repeat("x", maxBody) + `"}`, nil},
	}
	for _, a := range answers {
		t.Run(fmt.Sprintf("%d %.30s", a.status, a.body), func(t *testing.T) {
			sByName, cByName := newStub(t, fixed(a.status, a.body, a.headers...))
			sByID, cByID := newStub(t, fixed(a.status, a.body, a.headers...))
			wantState, wantErr := cByName.GetRepository(context.Background(), tok, "octo-user", "alpha")
			gotState, gotErr := cByID.GetRepositoryByID(context.Background(), tok, 101)
			if gotState != wantState {
				t.Fatalf("state by id %+v, by name %+v", gotState, wantState)
			}
			if (gotErr == nil) != (wantErr == nil) || (gotErr != nil && (gotErr.Error() != wantErr.Error() ||
				fmt.Sprintf("%T", gotErr) != fmt.Sprintf("%T", wantErr))) {
				t.Fatalf("error by id %#v, by name %#v", gotErr, wantErr)
			}
			if len(sByName.requests()) != 1 || len(sByID.requests()) != 1 {
				t.Fatalf("requests: by name %d, by id %d, want 1 each", len(sByName.requests()), len(sByID.requests()))
			}
		})
	}
	t.Run("network failure", func(t *testing.T) {
		s, c := newStub(t, fixed(200, `{}`))
		s.api.Close()
		_, err := c.GetRepositoryByID(context.Background(), tok, 101)
		var ne *ports.NetworkError
		if !errors.As(err, &ne) || ne.Step != ports.StepRepositoryRead {
			t.Fatalf("error = %v, want a *NetworkError for the repository read", err)
		}
	})
}

func TestGetRepositoryByIDRedirectIsNeverFollowed(t *testing.T) {
	var second atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		second.Add(1)
		reply(w, 200, repoBody("public"))
	}))
	defer other.Close()
	s, c := newStub(t, fixed(301, `{"message":"Moved Permanently"}`, "Location", other.URL+"/repositories/7"))
	_, err := c.GetRepositoryByID(context.Background(), tok, 101)
	var u *ports.UnexpectedError
	if !errors.As(err, &u) || !u.Redirect() || u.Status != 301 {
		t.Fatalf("error = %v, want a redirect *UnexpectedError", err)
	}
	if n := len(s.requests()); n != 1 || second.Load() != 0 {
		t.Fatalf("first server saw %d, Location target saw %d, want 1 and 0", n, second.Load())
	}
}

func TestNewRepositoryCallsAreNotRetriedByStatus(t *testing.T) { // FR-35: one request per call
	for _, status := range []int{500, 502, 503, 429, 422, 409} {
		s, c := newStub(t, fixed(status, `{"message":"x"}`))
		_, _ = deleteRepo(context.Background(), c)
		_, _ = c.GetRepositoryByID(context.Background(), tok, 101)
		if n := len(s.requests()); n != 2 {
			t.Errorf("status %d: %d requests for two calls", status, n)
		}
	}
}

func TestNewRepositoryMethodsNeverLeakSecrets(t *testing.T) { // NFR-01, AC-31 (adapter half)
	calls := map[string]leakCall{
		"delete": {sentinelPlainAccess, func(c *Client) (any, error) {
			return c.DeleteRepository(context.Background(), ports.NewSecret(sentinelPlainAccess), "o", "r")
		}},
		"delete with prefixed token": {sentinelAccess, func(c *Client) (any, error) {
			return c.DeleteRepository(context.Background(), ports.NewSecret(sentinelAccess), "o", "r")
		}},
		"get by id": {sentinelPlainAccess, func(c *Client) (any, error) {
			return c.GetRepositoryByID(context.Background(), ports.NewSecret(sentinelPlainAccess), 101)
		}},
		"get by id with prefixed token": {sentinelAccess, func(c *Client) (any, error) {
			return c.GetRepositoryByID(context.Background(), ports.NewSecret(sentinelAccess), 101)
		}},
	}
	for cname, lc := range calls {
		for rname, resp := range leakResponses(lc.sent) {
			if resp.status == 200 && !(strings.HasPrefix(cname, "get") && rname == "malformed with secrets") {
				continue // a 2xx is an answer, not an error, for the DELETE; a parseable 200 for the read
			}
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
					if r.Body != "" && strings.HasPrefix(cname, "delete") {
						t.Errorf("the DELETE carried a body of %d bytes", len(r.Body))
					}
				}
			})
		}
	}
}
