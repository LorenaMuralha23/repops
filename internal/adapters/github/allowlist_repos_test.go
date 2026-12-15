package github

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
)

// The repository pattern (QA-P4-5) and the identifier pattern (UC-05 plan
// §4.6) are separate fields of the allowlist; the four exact entries and their
// tests (client_test.go) are unchanged.
//
// UC-05 requirement change (D-064, spec S-13, AC-20), not a weakened test:
// until UC-05 these tests asserted that DELETE /repos/o/r is refused. S-13
// allows exactly two new forms, DELETE /repos/{owner}/{repo} and GET
// /repositories/{id}; the positive rows below assert them, and the refused
// rows keep DELETE refused on every other path, method spelling and host, and
// every identifier that is not a positive decimal without a leading zero.

func TestAllowlistKeepsFourExactEntriesAndTwoPatterns(t *testing.T) {
	tr := newAllowlist(&countingTransport{}, "https://github.com", "https://api.github.com")
	if len(tr.allowed) != 4 {
		t.Fatalf("exact entries = %d, want 4", len(tr.allowed))
	}
	if tr.repos != (repoPattern{"https", "api.github.com"}) {
		t.Fatalf("pattern = %+v", tr.repos)
	}
	if tr.ids != (idPattern{"https", "api.github.com"}) {
		t.Fatalf("identifier pattern = %+v", tr.ids)
	}
}

func TestAllowlistAllowsOnlyTheRepositoryAndIdentifierForms(t *testing.T) { // UC-04 AC-19, UC-05 AC-20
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
		// UC-05 S-13: DELETE on exactly /repos/{owner}/{repo}.
		{"DELETE", "https://api.github.com/repos/octo-user/alpha"},
		{"DELETE", "https://api.github.com/repos/A.b_c-9/x.y_z-0"},
		{"DELETE", "https://api.github.com/repos/o/.github"},
		{"DELETE", "https://api.github.com/repos/o/a.repops-incomplete"},
		// UC-05 S-13: GET on exactly /repositories/{id}, id positive decimal.
		{"GET", "https://api.github.com/repositories/1"},
		{"GET", "https://api.github.com/repositories/101"},
		{"GET", "https://api.github.com/repositories/1000000000"},
		{"GET", "https://api.github.com/repositories/9223372036854775807"},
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

func TestAllowlistRefusesEverythingOutsideTheTwoPatterns(t *testing.T) { // UC-04 AC-19, C4; UC-05 AC-20
	base := &countingTransport{}
	tr := newAllowlist(base, "https://github.com", "https://api.github.com")
	refused := []struct{ method, url string }{
		// methods (the former DELETE /repos/o/r row is allowed since D-064 S-13;
		// see the file comment)
		{"delete", "https://api.github.com/repos/o/r"},
		{"Delete", "https://api.github.com/repos/o/r"},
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
		// DELETE on every other path and host
		{"DELETE", "https://api.github.com/repos"},
		{"DELETE", "https://api.github.com/repos/"},
		{"DELETE", "https://api.github.com/repos/o"},
		{"DELETE", "https://api.github.com/repos/o/"},
		{"DELETE", "https://api.github.com/repos/o/r/"},
		{"DELETE", "https://api.github.com/repos/o/r/x"},
		{"DELETE", "https://api.github.com/repos/o/r/git/refs/heads/main"},
		{"DELETE", "https://api.github.com/repos/./r"},
		{"DELETE", "https://api.github.com/repos/o/.."},
		{"DELETE", "https://api.github.com/repos/o/r%2f"},
		{"DELETE", "https://api.github.com/repos/o/a%20b"},
		{"DELETE", "https://api.github.com/repos/o/r?x=1"},
		{"DELETE", "https://api.github.com/repos/o/r#f"},
		{"DELETE", "https://user@api.github.com/repos/o/r"},
		{"DELETE", "https://api.github.com/user"},
		{"DELETE", "https://api.github.com/user/repos/o/r"},
		{"DELETE", "https://api.github.com/graphql"},
		{"DELETE", "https://api.github.com/repositories/1"},
		{"DELETE", "https://api.github.com/Repos/o/r"},
		{"DELETE", "http://api.github.com/repos/o/r"},
		{"DELETE", "https://github.com/repos/o/r"},
		{"DELETE", "https://github.com/login/device/code"},
		{"DELETE", "https://evil.example/repos/o/r"},
		// /repositories/{id}: only GET, only a positive decimal without a sign or
		// a leading zero, nothing after it
		{"PATCH", "https://api.github.com/repositories/1"},
		{"POST", "https://api.github.com/repositories/1"},
		{"PUT", "https://api.github.com/repositories/1"},
		{"HEAD", "https://api.github.com/repositories/1"},
		{"get", "https://api.github.com/repositories/1"},
		{"GET", "https://api.github.com/repositories"},
		{"GET", "https://api.github.com/repositories/"},
		{"GET", "https://api.github.com/repositories/0"},
		{"GET", "https://api.github.com/repositories/00"},
		{"GET", "https://api.github.com/repositories/01"},
		{"GET", "https://api.github.com/repositories/-1"},
		{"GET", "https://api.github.com/repositories/+1"},
		{"GET", "https://api.github.com/repositories/1/2"},
		{"GET", "https://api.github.com/repositories/1/"},
		{"GET", "https://api.github.com/repositories//1"},
		{"GET", "https://api.github.com/repositories/1/collaborators"},
		{"GET", "https://api.github.com/repositories/9223372036854775808"},
		{"GET", "https://api.github.com/repositories/99999999999999999999"},
		{"GET", "https://api.github.com/repositories/18446744073709551615"},
		{"GET", "https://api.github.com/repositories/1a"},
		{"GET", "https://api.github.com/repositories/abc"},
		{"GET", "https://api.github.com/repositories/0x1"},
		{"GET", "https://api.github.com/repositories/1e3"},
		{"GET", "https://api.github.com/repositories/1.0"},
		{"GET", "https://api.github.com/repositories/1%2f2"},
		{"GET", "https://api.github.com/repositories/%31"},
		{"GET", "https://api.github.com/repositories/1%20"},
		{"GET", "https://api.github.com/repositories/%2e%2e"},
		{"GET", "https://api.github.com/repositories/\u0661"},
		{"GET", "https://api.github.com/repositories/\uff11"},
		{"GET", "https://api.github.com/repositories/1?x=1"},
		{"GET", "https://api.github.com/repositories/1?"},
		{"GET", "https://api.github.com/repositories/1#f"},
		{"GET", "https://user@api.github.com/repositories/1"},
		{"GET", "https://api.github.com/Repositories/1"},
		{"GET", "https://api.github.com/repository/1"},
		{"GET", "https://api.github.com/api/repositories/1"},
		{"GET", "http://api.github.com/repositories/1"},
		{"GET", "https://github.com/repositories/1"},
		{"GET", "https://evil.example/repositories/1"},
		{"GET", "https://api.github.com:8443/repositories/1"},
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
		// the same for the identifier form
		{Scheme: "https", Host: "api.github.com", Path: "/repositories/1", RawPath: "/repositories/1"},
		{Scheme: "https", Host: "api.github.com", Path: "/repositories/1", RawPath: "/repositories/%31"},
		{Scheme: "https", Host: "api.github.com", Opaque: "/repositories/1"},
		{Scheme: "https", Host: "api.github.com", Path: "/repositories/1", Opaque: "/repositories/1"},
		{Scheme: "https", Host: "api.github.com", Path: "/repositories/1", ForceQuery: true},
		{Scheme: "https", Host: "api.github.com", Path: "/repositories/1", User: url.User("u")},
		{Scheme: "https", Host: "api.github.com", Path: "/repositories/1\x00"},
		{Scheme: "https", Host: "api.github.com", Path: "/repositories/1\n"},
		{Scheme: "https", Host: "api.github.com", Path: "/repositories/ 1"},
	} {
		for _, m := range []string{"GET", "PATCH", "DELETE"} {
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
