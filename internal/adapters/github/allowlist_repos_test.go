package github

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
)

// The repository pattern is a separate field of the allowlist (QA-P4-5); the
// four exact entries and their tests (client_test.go) are unchanged.

func TestAllowlistKeepsFourExactEntriesAndAPattern(t *testing.T) {
	tr := newAllowlist(&countingTransport{}, "https://github.com", "https://api.github.com")
	if len(tr.allowed) != 4 {
		t.Fatalf("exact entries = %d, want 4", len(tr.allowed))
	}
	if tr.repos != (repoPattern{"https", "api.github.com"}) {
		t.Fatalf("pattern = %+v", tr.repos)
	}
}

func TestAllowlistAllowsOnlyGetAndPatchOnARepository(t *testing.T) { // AC-19
	base := &countingTransport{}
	tr := newAllowlist(base, "https://github.com", "https://api.github.com")
	allowed := []struct{ method, url string }{
		{"GET", "https://api.github.com/repos/octo-user/alpha"},
		{"PATCH", "https://api.github.com/repos/octo-user/alpha"},
		{"GET", "https://api.github.com/repos/A.b_c-9/x.y_z-0"},
		{"PATCH", "https://api.github.com/repos/o/.github"},
		{"PATCH", "https://api.github.com/repos/o/..."},
		{"PATCH", "https://api.github.com/repos/o/a..b"},
		{"GET", "https://api.github.com/repos/o/-"},
	}
	for _, r := range allowed {
		u, _ := url.Parse(r.url)
		if _, err := tr.RoundTrip(&http.Request{Method: r.method, URL: u, Header: http.Header{}}); err != nil {
			t.Errorf("%s %s refused: %v", r.method, r.url, err)
		}
	}
	if n := int(base.n.Load()); n != len(allowed) {
		t.Fatalf("sent = %d, want %d", n, len(allowed))
	}
}

func TestAllowlistRefusesEverythingOutsideTheRepositoryPattern(t *testing.T) { // AC-19, C4
	base := &countingTransport{}
	tr := newAllowlist(base, "https://github.com", "https://api.github.com")
	refused := []struct{ method, url string }{
		// methods
		{"DELETE", "https://api.github.com/repos/o/r"},
		{"PUT", "https://api.github.com/repos/o/r"},
		{"POST", "https://api.github.com/repos/o/r"},
		{"HEAD", "https://api.github.com/repos/o/r"},
		{"OPTIONS", "https://api.github.com/repos/o/r"},
		{"", "https://api.github.com/repos/o/r"},
		{"get", "https://api.github.com/repos/o/r"},
		{"patch", "https://api.github.com/repos/o/r"},
		// path shape
		{"GET", "https://api.github.com/repos"},
		{"GET", "https://api.github.com/repos/"},
		{"GET", "https://api.github.com/repos/o"},
		{"GET", "https://api.github.com/repos/o/"},
		{"GET", "https://api.github.com/repos//r"},
		{"GET", "https://api.github.com/repos/o//r"},
		{"GET", "https://api.github.com/repos/o/r/"},
		{"GET", "https://api.github.com/repos/o/r/contents"},
		{"GET", "https://api.github.com/repos/o/r/branches/main"},
		{"PATCH", "https://api.github.com/repos/o/r/x"},
		{"GET", "https://api.github.com/Repos/o/r"},
		{"GET", "https://api.github.com//repos/o/r"},
		{"GET", "https://api.github.com/api/repos/o/r"},
		{"GET", "https://api.github.com/user/repos/o/r"},
		// dot segments, invalid characters
		{"GET", "https://api.github.com/repos/./r"},
		{"GET", "https://api.github.com/repos/../r"},
		{"GET", "https://api.github.com/repos/o/."},
		{"GET", "https://api.github.com/repos/o/.."},
		{"GET", "https://api.github.com/repos/o/r%2f"},
		{"GET", "https://api.github.com/repos/o%2fx/r"},
		{"GET", "https://api.github.com/repos/o%2Fx/r"},
		{"PATCH", "https://api.github.com/repos/o/a%2e%2e"},
		{"PATCH", "https://api.github.com/repos/o/a%20b"},
		{"GET", "https://api.github.com/repos/o/a b"},
		{"GET", "https://api.github.com/repos/o/a%00b"},
		{"GET", "https://api.github.com/repos/o/a%0ab"},
		{"GET", "https://api.github.com/repos/o/a:b"},
		{"GET", "https://api.github.com/repos/o/a@b"},
		{"GET", "https://api.github.com/repos/o/%C3%A9"},
		{"GET", "https://api.github.com/repos/o/\u00e9"},
		{"GET", "https://api.github.com/repos/o/a\\b"},
		// query, fragment, user info, empty query marker
		{"GET", "https://api.github.com/repos/o/r?"},
		{"GET", "https://api.github.com/repos/o/r?x=1"},
		{"PATCH", "https://api.github.com/repos/o/r?access_token=x"},
		{"GET", "https://api.github.com/repos/o/r#f"},
		{"GET", "https://user@api.github.com/repos/o/r"},
		{"GET", "https://user:pw@api.github.com/repos/o/r"},
		// scheme and host
		{"GET", "http://api.github.com/repos/o/r"},
		{"GET", "https://github.com/repos/o/r"},
		{"PATCH", "https://github.com/repos/o/r"},
		{"GET", "https://evil.example/repos/o/r"},
		{"GET", "https://api.github.com.evil.example/repos/o/r"},
		{"GET", "https://api.github.com:8443/repos/o/r"},
		{"GET", "https://API.github.com/repos/o/r"},
	}
	for _, r := range refused {
		u, err := url.Parse(r.url)
		if err != nil {
			t.Logf("%q does not parse (%v); still refused by construction", r.url, err)
			continue
		}
		_, err = tr.RoundTrip(&http.Request{Method: r.method, URL: u, Header: http.Header{}})
		if !errors.Is(err, errBlocked) {
			t.Errorf("%s %s: error = %v, want errBlocked", r.method, r.url, err)
		}
	}
	// URLs built by hand, as a buggy caller could: control characters in the
	// path, a raw path that differs, an opaque URL, a forced query.
	for _, u := range []*url.URL{
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/a\x00b"},
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/a\nb"},
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/a\tb"},
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/a/b", RawPath: "/repos/o/a%2Fb"},
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/r", RawPath: "/repos/o/r"},
		{Scheme: "https", Host: "api.github.com", Opaque: "/repos/o/r"},
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/r", Opaque: "/repos/o/r"}, // QA-U2-4: a valid Path beside an Opaque
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/r", Opaque: "//evil.example/x"},
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/r", ForceQuery: true},
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/" + "\u202e"},
		{Scheme: "https", Host: "api.github.com", Path: "/repos/o/r", User: url.User("u")},
	} {
		for _, m := range []string{"GET", "PATCH"} {
			if _, err := tr.RoundTrip(&http.Request{Method: m, URL: u, Header: http.Header{}}); !errors.Is(err, errBlocked) {
				t.Errorf("%s %#v: error = %v, want errBlocked", m, u, err)
			}
		}
	}
	if n := base.n.Load(); n != 0 {
		t.Fatalf("%d refused requests reached the network", n)
	}
}

// A blocked request that carries a body closes it (no leak, no read).
func TestAllowlistClosesTheBodyOfABlockedRequest(t *testing.T) {
	tr := newAllowlist(&countingTransport{}, "https://github.com", "https://api.github.com")
	u, _ := url.Parse("https://api.github.com/repos/o/r/x")
	body := &closeSpy{}
	if _, err := tr.RoundTrip(&http.Request{Method: "PATCH", URL: u, Header: http.Header{}, Body: body}); !errors.Is(err, errBlocked) {
		t.Fatal(err)
	}
	if !body.closed {
		t.Fatal("the body was not closed")
	}
}

type closeSpy struct{ closed bool }

func (c *closeSpy) Read([]byte) (int, error) { return 0, errors.New("must not be read") }
func (c *closeSpy) Close() error             { c.closed = true; return nil }
