package github

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// recorded is one request as the stub received it. Tests read it to prove
// where secrets travel (body, header) and where they never do (URL, query).
type recorded struct {
	Method, Host, Path, URL, RawQuery string
	Authorization                     string
	Body                              string
	Header                            http.Header
}

// stub fakes github.com (OAuth endpoints) and api.github.com on two local
// servers, so the adapter's host allowlist is exercised as in production.
type stub struct {
	auth, api *httptest.Server

	mu      sync.Mutex
	reqs    []recorded
	handler http.HandlerFunc
}

// newStub starts both servers and returns a client pointed at them. The
// handler sees every request; it can tell the endpoints apart by path.
func newStub(t *testing.T, handler http.HandlerFunc) (*stub, *Client) {
	t.Helper()
	s := &stub{handler: handler}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.reqs = append(s.reqs, recorded{
			Method: r.Method, Host: r.Host, Path: r.URL.Path, URL: r.URL.String(), RawQuery: r.URL.RawQuery,
			Authorization: r.Header.Get("Authorization"), Body: string(body), Header: r.Header.Clone(),
		})
		s.mu.Unlock()
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		s.handler(w, r)
	})
	s.auth = httptest.NewServer(h)
	s.api = httptest.NewServer(h)
	t.Cleanup(s.auth.Close)
	t.Cleanup(s.api.Close)
	return s, newClient(s.auth.URL, s.api.URL, 5*time.Second)
}

func (s *stub) requests() []recorded {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recorded(nil), s.reqs...)
}

// reply writes a response with optional headers (pairs of name, value).
func reply(w http.ResponseWriter, status int, body string, headers ...string) {
	for i := 0; i+1 < len(headers); i += 2 {
		w.Header().Set(headers[i], headers[i+1])
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// fixed answers every request with the same response.
func fixed(status int, body string, headers ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { reply(w, status, body, headers...) }
}
