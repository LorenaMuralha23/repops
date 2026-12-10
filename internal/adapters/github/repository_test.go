package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

var tok = ports.NewSecret("tok")

func TestGetRepositoryRequestShape(t *testing.T) { // AC-16, AC-19, AC-22
	s, c := newStub(t, fixed(200, repoBody("private")))
	st, err := c.GetRepository(context.Background(), ports.NewSecret(sentinelPlainAccess), "octo-user", "alpha.repo_1-x")
	if err != nil {
		t.Fatal(err)
	}
	if st.ID != 101 || st.Owner != "octo-user" || st.Name != "alpha" || st.Visibility != "private" ||
		st.Private != ports.FlagTrue || st.IsFork != ports.FlagFalse || st.IsArchived != ports.FlagFalse {
		t.Fatalf("state = %+v", st)
	}
	r := only(t, s)
	if r.Method != "GET" || r.Path != "/repos/octo-user/alpha.repo_1-x" || r.RawQuery != "" || r.Body != "" {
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
}

func TestSetVisibilityRequestShape(t *testing.T) { // AC-16, AC-22: one field, explicit length, no chunking
	for _, target := range []string{"public", "private"} {
		t.Run(target, func(t *testing.T) {
			var te []string
			var cl int64
			s, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
				te, cl = r.TransferEncoding, r.ContentLength
				reply(w, 200, repoBody(target))
			})
			ch, err := c.SetVisibility(context.Background(), ports.NewSecret(sentinelPlainAccess), "octo-user", "alpha", target)
			if err != nil {
				t.Fatal(err)
			}
			if ch.Status != 200 || ch.State.Visibility != target || ch.State.ID != 101 {
				t.Fatalf("change = %+v", ch)
			}
			r := only(t, s)
			if r.Method != "PATCH" || r.Path != "/repos/octo-user/alpha" || r.RawQuery != "" {
				t.Fatalf("request = %+v", r)
			}
			want := `{"visibility":"` + target + `"}`
			if r.Body != want || cl != int64(len(want)) || len(te) != 0 || r.Header.Get("Content-Length") != strconv.Itoa(len(want)) {
				t.Fatalf("body %q, Content-Length %d, Transfer-Encoding %v, want %q with an explicit length", r.Body, cl, te, want)
			}
			var fields map[string]any
			if err := json.Unmarshal([]byte(r.Body), &fields); err != nil || len(fields) != 1 || fields["visibility"] != target {
				t.Fatalf("body fields = %v, %v, want exactly visibility", fields, err)
			}
			if r.Header.Get("Content-Type") != "application/json" || r.Authorization != "Bearer "+sentinelPlainAccess ||
				r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("X-GitHub-Api-Version") != apiVersion {
				t.Fatalf("headers = %v", r.Header)
			}
			for _, h := range []string{"Idempotency-Key", "X-Idempotency-Key"} {
				if r.Header.Get(h) != "" {
					t.Errorf("header %s is set", h)
				}
			}
		})
	}
}

func TestSetVisibilityRefusesAnyOtherValueBeforeSending(t *testing.T) { // AC-16, AC-22
	for _, v := range []string{"", "Public", "PRIVATE", "internal", " public", "public ", "public\"}", `public","archived":true`,
		"public\n", "all", "true", "\x00"} {
		s, c := newStub(t, fixed(200, repoBody("public")))
		_, err := c.SetVisibility(context.Background(), tok, "o", "r", v)
		var ne *ports.NetworkError
		if !errors.As(err, &ne) || !ne.NotSent || ne.Step != ports.StepVisibilityChange {
			t.Errorf("%q: error = %v, want a NotSent *NetworkError", v, err)
		}
		if n := len(s.requests()); n != 0 {
			t.Errorf("%q: %d requests were sent", v, n)
		}
	}
}

var badSegments = []string{"", ".", "..", "a/b", "a%2fb", "a%2Fb", "a b", "a?x=1", "a#f", "a\x00b", "a\nb", "a\tb", "\u00e9", "a\\b",
	"a:b", "a@b", "a;b", "a\u202eb", "../x", "o/../r", "a\r"}

func TestRepositoryMethodsValidateSegmentsBeforeSending(t *testing.T) { // AC-19
	for _, seg := range badSegments {
		for _, pos := range []string{"owner", "name"} {
			owner, name := "o", "r"
			if pos == "owner" {
				owner = seg
			} else {
				name = seg
			}
			s, c := newStub(t, fixed(200, repoBody("public")))
			_, err := c.GetRepository(context.Background(), tok, owner, name)
			var u *ports.UnexpectedError
			if !errors.As(err, &u) || u.Status != 0 || u.Step != ports.StepRepositoryRead {
				t.Errorf("GET %s %q: error = %v, want *UnexpectedError with Status 0", pos, seg, err)
			}
			_, err = c.SetVisibility(context.Background(), tok, owner, name, "public")
			var ne *ports.NetworkError
			if !errors.As(err, &ne) || !ne.NotSent {
				t.Errorf("PATCH %s %q: error = %v, want a NotSent *NetworkError", pos, seg, err)
			}
			if n := len(s.requests()); n != 0 {
				t.Errorf("%s %q: %d requests were sent", pos, seg, n)
			}
		}
	}
}

// TestAdapterChecksSegmentsOnItsOwn bypasses the allowlist (the transport is
// replaced by one that counts), so the adapter's own check is tested alone and
// not through the allowlist's second line.
func TestAdapterChecksSegmentsOnItsOwn(t *testing.T) { // AC-19
	for _, seg := range badSegments {
		for _, pos := range []string{"owner", "name"} {
			owner, name := "o", "r"
			if pos == "owner" {
				owner = seg
			} else {
				name = seg
			}
			var sent atomic.Int32
			c := newClient("https://github.com", "https://api.github.com", time.Second)
			c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				sent.Add(1)
				return nil, errors.New("must not be sent")
			})
			_, errGet := c.GetRepository(context.Background(), tok, owner, name)
			_, errSet := c.SetVisibility(context.Background(), tok, owner, name, "public")
			var u *ports.UnexpectedError
			var ne *ports.NetworkError
			if !errors.As(errGet, &u) || u.Status != 0 || !errors.As(errSet, &ne) || !ne.NotSent {
				t.Errorf("%s %q: GET error %v, PATCH error %v", pos, seg, errGet, errSet)
			}
			if n := sent.Load(); n != 0 {
				t.Errorf("%s %q: %d requests reached the transport", pos, seg, n)
			}
		}
	}
	// And the visibility check, alone.
	var sent atomic.Int32
	c := newClient("https://github.com", "https://api.github.com", time.Second)
	c.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		sent.Add(1)
		return nil, errors.New("must not be sent")
	})
	for _, v := range []string{"", "internal", "Public", "public\"}"} {
		if _, err := c.SetVisibility(context.Background(), tok, "o", "r", v); err == nil || sent.Load() != 0 {
			t.Errorf("%q: error %v, %d requests", v, err, sent.Load())
		}
	}
}

// TestBlockedRequestsMapPerMethod covers the plan's errBlocked row: when the
// allowlist itself blocks the PATCH (here the API base was pointed at another
// host), the error is a NotSent NetworkError, not UnexpectedError{Status 0}.
func TestBlockedRequestsMapPerMethod(t *testing.T) { // QA-P4-11, AC-18, AC-19
	s, c := newStub(t, fixed(200, repoBody("public")))
	c.apiBase = "https://evil.example"
	_, err := c.SetVisibility(context.Background(), tok, "o", "r", "public")
	var ne *ports.NetworkError
	if !errors.As(err, &ne) || !ne.NotSent {
		t.Fatalf("PATCH error = %v, want a NotSent *NetworkError", err)
	}
	_, err = c.GetRepository(context.Background(), tok, "o", "r")
	var u *ports.UnexpectedError
	if !errors.As(err, &u) || u.Status != 0 {
		t.Fatalf("GET error = %v, want *UnexpectedError with Status 0", err)
	}
	if n := len(s.requests()); n != 0 {
		t.Fatalf("%d requests reached the stub", n)
	}
}

func TestNotSentIsDecidedByAConnection(t *testing.T) { // QA-P4-11, AC-18, H-3
	patch := func(c *Client) error {
		_, err := c.SetVisibility(context.Background(), tok, "o", "r", "public")
		return err
	}
	notSent := func(t *testing.T, err error, want bool) *ports.NetworkError {
		t.Helper()
		var ne *ports.NetworkError
		if !errors.As(err, &ne) || ne.Step != ports.StepVisibilityChange || ne.NotSent != want {
			t.Fatalf("error = %v, want a *NetworkError with NotSent %v", err, want)
		}
		return ne
	}
	t.Run("closed port", func(t *testing.T) {
		s, c := newStub(t, fixed(200, `{}`))
		s.api.Close()
		notSent(t, patch(c), true)
	})
	t.Run("DNS failure from a DialContext override", func(t *testing.T) {
		s, c := newStub(t, fixed(200, `{}`))
		c.http.Transport.(*allowlistTransport).base.(*http.Transport).DialContext = func(context.Context, string, string) (net.Conn, error) {
			return nil, &net.DNSError{Err: "no such host", Name: "api.invalid", IsNotFound: true}
		}
		notSent(t, patch(c), true)
		if len(s.requests()) != 0 {
			t.Fatal("a request reached the stub")
		}
	})
	t.Run("TLS handshake failure (untrusted certificate)", func(t *testing.T) {
		s := newH2Stub(t)
		c := newClient(s.srv.URL, s.srv.URL, 5*time.Second) // the stub's certificate is not trusted
		notSent(t, patch(c), true)
		if len(s.requests()) != 0 {
			t.Fatal("a request reached the stub")
		}
	})
	t.Run("connection dropped after the request", func(t *testing.T) {
		s, c := newStub(t, func(w http.ResponseWriter, _ *http.Request) {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
		})
		notSent(t, patch(c), false)
		if n := len(s.requests()); n != 1 {
			t.Fatalf("requests = %d, want 1", n)
		}
	})
	t.Run("timeout after the connection", func(t *testing.T) {
		release := make(chan struct{})
		s, c := newStub(t, func(http.ResponseWriter, *http.Request) { <-release })
		t.Cleanup(func() { close(release) })
		c.http.Timeout = 150 * time.Millisecond
		ne := notSent(t, patch(c), false)
		if !ne.Timeout {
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
		notSent(t, patch(c), false)
	})
}

func TestRepositoryMethodsReturnTheContextError(t *testing.T) { // AC-28 (adapter half)
	calls := map[string]func(context.Context, *Client) error{
		"GetRepository": func(ctx context.Context, c *Client) error { _, err := c.GetRepository(ctx, tok, "o", "r"); return err },
		"SetVisibility": func(ctx context.Context, c *Client) error {
			_, err := c.SetVisibility(ctx, tok, "o", "r", "private")
			return err
		},
	}
	for name, call := range calls {
		t.Run(name+"/before", func(t *testing.T) {
			s, c := newStub(t, fixed(200, repoBody("public")))
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := call(ctx, c); !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want context.Canceled", err)
			}
			if len(s.requests()) != 0 {
				t.Fatal("a request was sent with a cancelled context")
			}
		})
		t.Run(name+"/during", func(t *testing.T) {
			arrived := make(chan struct{})
			release := make(chan struct{})
			_, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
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
			err := call(ctx, c)
			if err != context.Canceled { //nolint:errorlint // the plan requires the error itself, unwrapped
				t.Fatalf("error = %#v, want context.Canceled itself", err)
			}
			if d := time.Since(start); d > 2*time.Second { // QA-U2-1: promptly, not by way of the 5 s client timeout
				t.Fatalf("the cancel took %v to end the request, want well under the client timeout", d)
			}
		})
	}
	t.Run("deadline during the PATCH is unwrapped too", func(t *testing.T) {
		release := make(chan struct{})
		_, c := newStub(t, func(http.ResponseWriter, *http.Request) { <-release })
		t.Cleanup(func() { close(release) })
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		start := time.Now()
		if err := calls["SetVisibility"](ctx, c); err != context.DeadlineExceeded { //nolint:errorlint
			t.Fatalf("error = %#v, want context.DeadlineExceeded itself", err)
		}
		if d := time.Since(start); d > 2*time.Second { // QA-U2-1
			t.Fatalf("the deadline took %v to end the request, want well under the client timeout", d)
		}
	})
}

func TestGetRepositoryParsesWhatIsPresent(t *testing.T) { // UC-06 plan §4.2, AC-27
	cases := []struct {
		name, body string
		want       ports.RepoState
	}{
		{"id as a string", `{"id":"101","name":"a"}`, ports.RepoState{Name: "a"}},
		{"id fractional", `{"id":101.5}`, ports.RepoState{}},
		{"id exponent", `{"id":1e2}`, ports.RepoState{}},
		{"id zero", `{"id":0}`, ports.RepoState{}},
		{"id negative", `{"id":-4}`, ports.RepoState{}},
		{"id too large", `{"id":99999999999999999999}`, ports.RepoState{}},
		{"id null", `{"id":null,"visibility":"public"}`, ports.RepoState{Visibility: "public"}},
		{"raw casing kept", `{"id":7,"owner":{"login":"Octo"},"name":"Alpha","visibility":"INTERNAL"}`,
			ports.RepoState{ID: 7, Owner: "Octo", Name: "Alpha", Visibility: "INTERNAL"}},
		{"private disagrees but is passed through", `{"id":7,"visibility":"public","private":true}`,
			ports.RepoState{ID: 7, Visibility: "public", Private: ports.FlagTrue}},
		{"flags present", `{"fork":true,"archived":false,"private":false}`,
			ports.RepoState{IsFork: ports.FlagTrue, IsArchived: ports.FlagFalse, Private: ports.FlagFalse}},
		{"flag null stays absent", `{"fork":null,"archived":null,"private":null}`, ports.RepoState{}},
		{"owner null", `{"id":3,"owner":null}`, ports.RepoState{ID: 3}},
		{"unknown fields ignored", `{"id":3,"permissions":{"admin":true},"x":[1,2]}`, ports.RepoState{ID: 3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, c := newStub(t, fixed(200, tc.body))
			got, err := c.GetRepository(context.Background(), tok, "o", "r")
			if err != nil || got != tc.want {
				t.Fatalf("state = %+v, %v\nwant    %+v", got, err, tc.want)
			}
		})
	}
	for _, body := range []string{`null`, `[]`, `"x"`, `7`, ``, `{"id":`, `{"private":"yes"}`, `{"fork":1}`, `{"name":5}`, `{"owner":"x"}`} {
		_, c := newStub(t, fixed(200, body))
		_, err := c.GetRepository(context.Background(), tok, "o", "r")
		var u *ports.UnexpectedError
		if !errors.As(err, &u) || u.Status != 200 || !strings.Contains(u.Detail.String(), "malformed") {
			t.Errorf("body %q: error = %v, want a malformed-body *UnexpectedError", body, err)
		}
	}
}

func TestSetVisibility2xxIsAlwaysAnAnswerNotAnError(t *testing.T) { // plan §4.4: the operation decides
	for _, status := range []int{200, 201, 202, 203, 204, 299} {
		for _, body := range []string{repoBody("public"), `{}`, ``, `not json`, `{"private":"x"}`} {
			_, c := newStub(t, fixed(status, body))
			ch, err := c.SetVisibility(context.Background(), tok, "o", "r", "public")
			if err != nil || ch.Status != status {
				t.Errorf("status %d body %q: %+v, %v", status, body, ch, err)
			}
		}
	}
}

func TestSetVisibilityUnreadableOrOddBodiesGiveTheZeroState(t *testing.T) {
	for _, body := range []string{``, `{"id":`, `null`, `[]`, `{"private":"yes"}`} {
		_, c := newStub(t, fixed(200, body))
		ch, err := c.SetVisibility(context.Background(), tok, "o", "r", "public")
		if err != nil || ch.Status != 200 || ch.State != (ports.RepoState{}) {
			t.Errorf("body %q: %+v, %v, want status 200 and the zero state", body, ch, err)
		}
	}
	// A body whose private field contradicts visibility is passed on as read.
	_, c := newStub(t, fixed(200, `{"id":101,"visibility":"public","private":true}`))
	ch, err := c.SetVisibility(context.Background(), tok, "o", "r", "public")
	if err != nil || ch.State.Visibility != "public" || ch.State.Private != ports.FlagTrue {
		t.Fatalf("change = %+v, %v", ch, err)
	}
}

func TestVisibilityChange4xxDetailUsesMessageAndTheFirstThreeErrors(t *testing.T) { // QA-P4-12
	body := `{"message":"Validation Failed","errors":[{"message":"one"},{"code":"x"},{"message":"two"},{"message":"three"},` +
		`{"message":"four"},{"message":"five"}]}`
	_, c := newStub(t, fixed(422, body))
	_, err := c.SetVisibility(context.Background(), tok, "o", "r", "public")
	var u *ports.UnexpectedError
	if !errors.As(err, &u) || u.Status != 422 {
		t.Fatalf("error = %v", err)
	}
	if got := u.Detail.String(); got != "Validation Failed; one; two; three" {
		t.Fatalf("detail = %q, want the message and the first three errors[].message values", got)
	}
	for _, shape := range []string{`{"errors":"oops"}`, `{"errors":[1,2]}`, `{"errors":null,"message":"m"}`, `{"errors":{"message":"x"}}`, `[]`, `no json`} {
		_, c := newStub(t, fixed(422, shape))
		if _, err := c.SetVisibility(context.Background(), tok, "o", "r", "public"); !errors.As(err, &u) || u.Status != 422 {
			t.Errorf("shape %q: error = %v, want *UnexpectedError 422", shape, err)
		}
	}
	// A 403 keeps GitHub's message alone, so the archived text matches exactly.
	_, c = newStub(t, fixed(403, `{"message":"`+"Repository was archived so is read-only."+`","errors":[{"message":"extra"}]}`))
	_, err = c.SetVisibility(context.Background(), tok, "o", "r", "public")
	var f *ports.ForbiddenError
	if !errors.As(err, &f) || f.Detail.String() != "Repository was archived so is read-only." {
		t.Fatalf("403 error = %v", err)
	}
}

func TestRepositoryErrorsAreRedactedAndSanitized(t *testing.T) { // AC-21 (adapter half), NFR-01, NFR-08
	evil := "x\x1b[2J" + sentinelPlainAccess + " " + sentinelRefresh
	_, c := newStub(t, fixed(422, `{"message":`+jsonString(evil)+`,"errors":[{"message":`+jsonString(evil)+`}],"refresh_token":"`+sentinelRefresh+`"}`))
	_, err := c.SetVisibility(context.Background(), ports.NewSecret(sentinelPlainAccess), "o", "r", "public")
	if err == nil {
		t.Fatal("expected an error")
	}
	assertNoSentinel(t, "error", err.Error())
	assertNoControl(t, err.Error())
}

func TestRedirectsAreNeverFollowedOrReSent(t *testing.T) { // AC-18 (adapter half)
	for _, status := range []int{301, 302, 307, 308} {
		for _, name := range []string{"GetRepository", "SetVisibility"} {
			var second atomic.Int32
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				second.Add(1)
				reply(w, 200, repoBody("public"))
			}))
			s, c := newStub(t, fixed(status, `{"message":"moved"}`, "Location", other.URL+"/repos/o/r"))
			var err error
			if name == "GetRepository" {
				_, err = c.GetRepository(context.Background(), tok, "o", "r")
			} else {
				_, err = c.SetVisibility(context.Background(), tok, "o", "r", "public")
			}
			var u *ports.UnexpectedError
			if !errors.As(err, &u) || !u.Redirect() || u.Status != status {
				t.Errorf("%s %d: error = %v, want a redirect *UnexpectedError", name, status, err)
			}
			if n := len(s.requests()); n != 1 || second.Load() != 0 {
				t.Errorf("%s %d: first server saw %d, second saw %d, want 1 and 0", name, status, n, second.Load())
			}
			other.Close()
		}
	}
}

func TestRepositoryBodyOverTheCapIsUnexpected(t *testing.T) {
	big := `{"id":1,"name":"` + strings.Repeat("x", maxBody) + `"}`
	_, c := newStub(t, fixed(200, big))
	_, err := c.GetRepository(context.Background(), tok, "o", "r")
	var u *ports.UnexpectedError
	if !errors.As(err, &u) || u.Status != 200 || !strings.Contains(u.Detail.String(), "too large") {
		t.Fatalf("GET error = %v", err)
	}
	_, err = c.SetVisibility(context.Background(), tok, "o", "r", "public")
	if !errors.As(err, &u) || u.Status != 200 || !strings.Contains(u.Detail.String(), "too large") {
		t.Fatalf("PATCH error = %v", err)
	}
}

func TestRepositoryCallsOnTheProductionTransportAreNotRetriedByStatus(t *testing.T) { // FR-35: one request per call
	for _, status := range []int{500, 502, 503, 429, 422} {
		s, c := newStub(t, fixed(status, `{"message":"x"}`))
		_, _ = c.SetVisibility(context.Background(), tok, "o", "r", "public")
		_, _ = c.GetRepository(context.Background(), tok, "o", "r")
		if n := len(s.requests()); n != 2 {
			t.Errorf("status %d: %d requests for two calls", status, n)
		}
	}
}

func TestRepositorySecretsNeverLeak(t *testing.T) { // AC-21 (adapter half), AC-29, S-16
	calls := map[string]leakCall{
		"get": {sentinelPlainAccess, func(c *Client) (any, error) {
			return c.GetRepository(context.Background(), ports.NewSecret(sentinelPlainAccess), "o", "r")
		}},
		"get with prefixed token": {sentinelAccess, func(c *Client) (any, error) {
			return c.GetRepository(context.Background(), ports.NewSecret(sentinelAccess), "o", "r")
		}},
		"patch": {sentinelPlainAccess, func(c *Client) (any, error) {
			return c.SetVisibility(context.Background(), ports.NewSecret(sentinelPlainAccess), "o", "r", "public")
		}},
		"patch with prefixed token": {sentinelAccess, func(c *Client) (any, error) {
			return c.SetVisibility(context.Background(), ports.NewSecret(sentinelAccess), "o", "r", "private")
		}},
	}
	for cname, lc := range calls {
		for rname, resp := range leakResponses(lc.sent) {
			if resp.status == 200 && !(strings.HasPrefix(cname, "get") && rname == "malformed with secrets") {
				continue // a 200 is an answer, not an error, for these two methods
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
				}
			})
		}
	}
}

// stalledBody answers 200 with the start of a body that never completes, then
// waits until the client goes away or the test ends.
func stalledBody(flushed chan<- struct{}, release <-chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "500")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"id":1`))
		w.(http.Flusher).Flush()
		close(flushed)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}
}

// QA-U2-2: a failure while the response body of the PATCH is being read, after
// a connection was obtained and the headers arrived.
func TestSetVisibilityBodyReadFailures(t *testing.T) {
	patch := func(ctx context.Context, c *Client) error {
		_, err := c.SetVisibility(ctx, tok, "o", "r", "public")
		return err
	}
	t.Run("cancel is the context's own error", func(t *testing.T) {
		flushed, release := make(chan struct{}), make(chan struct{})
		_, c := newStub(t, stalledBody(flushed, release))
		t.Cleanup(func() { close(release) })
		ctx, cancel := context.WithCancel(context.Background())
		go func() { <-flushed; cancel() }()
		start := time.Now()
		if err := patch(ctx, c); err != context.Canceled { //nolint:errorlint // never wrapped
			t.Fatalf("error = %#v, want context.Canceled itself", err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("took %v, want well under the client timeout", d)
		}
	})
	t.Run("deadline is the context's own error", func(t *testing.T) {
		flushed, release := make(chan struct{}), make(chan struct{})
		_, c := newStub(t, stalledBody(flushed, release))
		t.Cleanup(func() { close(release) })
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		if err := patch(ctx, c); err != context.DeadlineExceeded { //nolint:errorlint // never wrapped
			t.Fatalf("error = %#v, want context.DeadlineExceeded itself", err)
		}
	})
	t.Run("a stall past the client timeout is a timeout that may have been sent", func(t *testing.T) {
		flushed, release := make(chan struct{}), make(chan struct{})
		_, c := newStub(t, stalledBody(flushed, release))
		t.Cleanup(func() { close(release) })
		c.http.Timeout = 300 * time.Millisecond
		err := patch(context.Background(), c)
		var ne *ports.NetworkError
		if !errors.As(err, &ne) || !ne.Timeout || ne.NotSent || ne.Step != ports.StepVisibilityChange {
			t.Fatalf("error = %#v, want a *NetworkError with Timeout true and NotSent false", err)
		}
	})
}

// QA-U2-3: only a 200 is a repository read.
func TestGetRepositoryAnswersOtherThan200AreUnexpected(t *testing.T) {
	for _, status := range []int{201, 202, 204, 299} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			body := repoBody("public")
			if status == 204 {
				body = ""
			}
			_, c := newStub(t, fixed(status, body))
			st, err := c.GetRepository(context.Background(), tok, "o", "r")
			var u *ports.UnexpectedError
			if !errors.As(err, &u) || u.Status != status || st != (ports.RepoState{}) {
				t.Fatalf("state %+v, error %#v; want the zero state and an *UnexpectedError with status %d", st, err, status)
			}
		})
	}
}
