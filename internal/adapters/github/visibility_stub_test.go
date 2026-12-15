package github

// Slice 3 of UC-04 (the visibility Operation) against the real adapter: the real
// exec.Execute, the real visibility.Operation and the production constructor
// (newClient, which New calls) pointed at a local TLS stub that offers h2 and
// http/1.1. These tests run on the real clock, so the 1 s spacing between change
// requests counts in their duration: batches are small and the subtests run in
// parallel.

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/visibility"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const (
	vArchived   = "Repository was archived so is read-only."
	vInProgress = "Failed to update visibility. A previous visibility change is still in progress."
)

// vReq is one request as the TLS stub saw it.
type vReq struct {
	method, path, body string
	at                 time.Time
	protoMajor         int
	contentLength      int64
	transferEncoding   []string
	header             http.Header
}

// respond writes a response; it is one queued answer of the stub.
type respond func(w http.ResponseWriter, r *http.Request)

func answer(status int, body string, headers ...string) respond {
	return func(w http.ResponseWriter, _ *http.Request) { reply(w, status, body, headers...) }
}

// vStub is a TLS server for api.github.com that answers from queues, one per
// "METHOD /path", and records every request.
type vStub struct {
	srv    *httptest.Server
	mu     sync.Mutex
	seen   []vReq
	routes map[string][]respond
}

func newVStub(t *testing.T) *vStub {
	t.Helper()
	s := &vStub{routes: map[string][]respond{}}
	s.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.seen = append(s.seen, vReq{method: r.Method, path: r.URL.Path, body: string(body), at: time.Now(),
			protoMajor: r.ProtoMajor, contentLength: r.ContentLength, transferEncoding: r.TransferEncoding, header: r.Header.Clone()})
		key := r.Method + " " + r.URL.Path
		var next respond
		if q := s.routes[key]; len(q) > 0 {
			next, s.routes[key] = q[0], q[1:]
		}
		s.mu.Unlock()
		if next == nil {
			reply(w, 599, `{"message":"unscripted request"}`)
			return
		}
		next(w, r)
	}))
	s.srv.EnableHTTP2 = true // offered, so a client that could use it would
	s.srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.srv.StartTLS()
	t.Cleanup(s.srv.Close)
	return s
}

// on queues answers for one method and path; each request takes the next.
func (s *vStub) on(method, path string, answers ...respond) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[method+" "+path] = append(s.routes[method+" "+path], answers...)
}

// client is the production constructor, with only the stub's certificate trusted.
func (s *vStub) client(t *testing.T, timeout time.Duration) *Client {
	t.Helper()
	c := newClient(s.srv.URL, s.srv.URL, timeout)
	tr := c.http.Transport.(*allowlistTransport).base.(*http.Transport)
	if tr.TLSClientConfig.RootCAs == nil {
		tr.TLSClientConfig.RootCAs = x509.NewCertPool()
	}
	tr.TLSClientConfig.RootCAs.AddCert(s.srv.Certificate())
	return c
}

func (s *vStub) requests() []vReq {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]vReq(nil), s.seen...)
}

// log is "GET /repos/octo/repo-1" per request.
func (s *vStub) log() []string {
	var out []string
	for _, r := range s.requests() {
		out = append(out, r.method+" "+r.path)
	}
	return out
}

func (s *vStub) count(method, path string) int {
	n := 0
	for _, r := range s.requests() {
		if r.method == method && r.path == path {
			n++
		}
	}
	return n
}

func (s *vStub) countMethod(method string) int {
	n := 0
	for _, r := range s.requests() {
		if r.method == method {
			n++
		}
	}
	return n
}

func repoPath(id int64) string { return "/repos/octo/repo-" + strconv.FormatInt(id, 10) }

// wire is a repository body as GitHub sends it, with a consistent "private".
func wire(id int64, vis string) string {
	return fmt.Sprintf(`{"id":%d,"name":"repo-%d","owner":{"login":"octo"},"private":%t,"visibility":%q,"fork":false,"archived":false}`,
		id, id, strings.EqualFold(vis, "private"), vis)
}

func vSnap(id int64, vis string) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Owner: "octo", Name: "repo-" + strconv.FormatInt(id, 10), Visibility: vis}
}

type vObserver struct{}

func (vObserver) Starting(int, int, model.RepoSnapshot) error { return nil }
func (vObserver) ChangeInFlight(bool)                         {}
func (vObserver) OutputFailed() bool                          { return false }
func (vObserver) Recorded(int)                                {}

const vToken = "visibility-stub-access-token"

// execute confirms the repositories for the target and runs the real executor
// with the operation. gw serves the probes.
func execute(t *testing.T, ctx context.Context, op exec.Operation, gw ports.GitHubGateway, target plan.Visibility,
	repos ...model.RepoSnapshot) exec.Report {
	t.Helper()
	p := plan.NewPreview(plan.ChangeVisibility(target), repos)
	answerText := "y"
	if target == plan.Public {
		answerText = strconv.Itoa(p.EligibleCount())
	}
	confirmed, ok := p.Confirm(answerText)
	if !ok {
		t.Fatal("the test preview was not confirmed")
	}
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, ports.Credential{Login: "octo", Access: ports.NewSecret(vToken)})
	return exec.Execute(ctx, confirmed, exec.Config{Operation: op, Gateway: gw, Store: store,
		Session:  auth.Session{Login: "octo", Access: ports.NewSecret(vToken)},
		Observer: vObserver{}})
}

type vWant struct {
	outcome status.Outcome
	reason  exec.Reason
	phrase  exec.Phrase
	text    string
}

func vCheck(t *testing.T, e exec.Entry, w vWant) {
	t.Helper()
	got := vWant{e.Outcome, e.Reason, e.Detail.Phrase, e.Detail.Text.String()}
	if got != w {
		t.Errorf("repository %d: %v %q %q %q; want %v %q %q %q", e.Repo.ID,
			got.outcome, got.reason, got.phrase, got.text, w.outcome, w.reason, w.phrase, w.text)
	}
}

var vSucceeded = vWant{outcome: status.Succeeded}

// vUser answers the probe: GET /user with the scopes.
func vUser(scopes string) respond { return answer(200, userJSON, "X-OAuth-Scopes", scopes) }

// assertPatches checks every change request the stub saw: HTTP/1.1, exactly one
// field, an explicit length, no chunking, no idempotency header.
func assertPatches(t *testing.T, s *vStub, target string) {
	t.Helper()
	body := `{"visibility":"` + target + `"}`
	for _, r := range s.requests() {
		if r.method != http.MethodPatch {
			continue
		}
		if r.body != body || r.contentLength != int64(len(body)) || len(r.transferEncoding) != 0 ||
			r.header.Get("Content-Type") != "application/json" || r.protoMajor != 1 ||
			r.header.Get("Idempotency-Key") != "" || r.header.Get("X-Idempotency-Key") != "" {
			t.Errorf("PATCH %s: body %q, length %d, encoding %v, headers %v, HTTP/%d", r.path, r.body, r.contentLength,
				r.transferEncoding, r.header, r.protoMajor)
		}
	}
}

// A batch of three on the stub, repository 2 under test: repositories 1 and 3
// succeed through the real adapter, so the 1 s spacing counts.
func threeOnStub(t *testing.T, c *Client, target plan.Visibility, op exec.Operation) exec.Report {
	t.Helper()
	vis := "PRIVATE"
	if target == plan.Private {
		vis = "PUBLIC"
	}
	return execute(t, context.Background(), op, c, target, vSnap(1, vis), vSnap(2, vis), vSnap(3, vis))
}

// scriptNeighbours scripts repositories 1 and 3 as plain successes (target
// public) and the revalidation of repository 2.
func scriptNeighbours(s *vStub) {
	for _, id := range []int64{1, 2, 3} {
		s.on("GET", repoPath(id), answer(200, wire(id, "private")))
	}
	for _, id := range []int64{1, 3} {
		s.on("PATCH", repoPath(id), answer(200, wire(id, "public")))
	}
}

// stubTimeout is the client timeout of a stub case (QA-U3-3): the cases that
// wait for a timeout need a short one; every other case gets a long one, so a
// slow TLS handshake on a loaded machine cannot turn a success into "unknown".
func stubTimeout(caseName string) time.Duration {
	if strings.Contains(caseName, "timeout") {
		return time.Second
	}
	return 5 * time.Second
}

// dotI is the capital I with a dot above (U+0130): Unicode lower-casing turns it
// into "i", so "PUBLIC" spelled with it would equal "public" under
// strings.ToLower. S-7 compares ASCII only (QA-U3-1). Built from the code point.
var dotI = string(rune(0x130))

// block holds a request until the client gives up or the test ends.
func block(release <-chan struct{}) respond {
	return func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}
}

// AC-16 (stub): the seven change-request cases on repository 2 of 3.
func TestVisibilityChangeCasesOnTheStub(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	unknown := func(p exec.Phrase) vWant { return vWant{status.Unknown, exec.ReasonVerify, p, ""} }
	cases := []struct {
		name  string
		patch respond
		check respond // the state check; nil when none follows
		want  vWant
	}{
		{"200 with the id and the target", answer(200, wire(2, "public")), nil, vSucceeded},
		{"200 with another id, applied", answer(200, wire(99, "public")), answer(200, wire(2, "public")), vSucceeded},
		{"200 with the old visibility, still old", answer(200, wire(2, "private")), answer(200, wire(2, "private")), unknown(exec.PhraseUnexpected)},
		{"200 with an unreadable body, applied", answer(200, "this is not json"), answer(200, wire(2, "public")), vSucceeded},
		{"204, still old", answer(204, ""), answer(200, wire(2, "private")), unknown(exec.PhraseUnexpected)},
		{"500, 404 at the check", answer(500, `{"message":"boom"}`), answer(404, `{"message":"Not Found"}`), unknown(exec.PhraseUnexpected)},
		{"timeout after a connection, applied", block(release), answer(200, wire(2, "public")), vSucceeded},
		{"timeout after a connection, still old", block(release), answer(200, wire(2, "private")), unknown(exec.PhraseNetwork)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, stubTimeout(c.name))
			scriptNeighbours(s)
			s.on("PATCH", repoPath(2), c.patch)
			if c.check != nil {
				s.on("GET", repoPath(2), c.check)
			}
			report := threeOnStub(t, cl, plan.Public, visibility.New(cl, plan.Public))
			vCheck(t, report.Entries[0], vSucceeded)
			vCheck(t, report.Entries[1], c.want)
			vCheck(t, report.Entries[2], vSucceeded)
			if n := s.count("PATCH", repoPath(2)); n != 1 {
				t.Errorf("%d change requests for repository 2, want exactly 1", n)
			}
			wantGets := 1
			if c.check != nil {
				wantGets = 2
			}
			if n := s.count("GET", repoPath(2)); n != wantGets {
				t.Errorf("%d reads of repository 2, want %d (the revalidation, and one state check if the change was ambiguous)", n, wantGets)
			}
			if n := s.count("GET", "/user"); n != 0 {
				t.Errorf("%d probes, want none", n)
			}
			assertPatches(t, s, "public")
		})
	}
}

// AC-16 (stub): what the state check can return, after a change request that
// proved nothing.
func TestVisibilityStateCheckResultsOnTheStub(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	other := "/second"
	unknown := vWant{status.Unknown, exec.ReasonVerify, exec.PhraseUnexpected, ""}
	cases := []struct {
		name  string
		check respond
	}{
		{"another id", answer(200, wire(99, "public"))},
		{"404", answer(404, `{"message":"Not Found"}`)},
		{"a redirect", answer(301, `{"message":"Moved"}`, "Location", other)},
		{"an unreadable body", answer(200, `{"id":`)},
		{"5xx", answer(503, `{"message":"down"}`)},
		{"a timeout", block(release)},
		{"an unknown visibility value", answer(200, wire(2, "internal"))},
		{"private contradicting visibility", answer(200, `{"id":2,"name":"repo-2","owner":{"login":"octo"},"private":true,"visibility":"public","fork":false,"archived":false}`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, stubTimeout(c.name))
			scriptNeighbours(s)
			s.on("PATCH", repoPath(2), answer(200, wire(99, "public"))) // proves nothing: another id
			s.on("GET", repoPath(2), c.check)
			report := threeOnStub(t, cl, plan.Public, visibility.New(cl, plan.Public))
			vCheck(t, report.Entries[0], vSucceeded)
			vCheck(t, report.Entries[1], unknown)
			vCheck(t, report.Entries[2], vSucceeded)
			if s.count("PATCH", repoPath(2)) != 1 || s.count("GET", repoPath(2)) != 2 {
				t.Errorf("requests for repository 2 = %v, want one change request and two reads", s.log())
			}
			if s.count("GET", other) != 0 {
				t.Error("a redirect was followed")
			}
		})
	}
}

// AC-16 (stub): a stop response to the state check keeps the repository unknown
// and stops the batch; a 403 that is not an SSO restriction is followed by one
// read-only probe.
func TestVisibilityStateCheckStopsOnTheStub(t *testing.T) {
	cases := []struct {
		name   string
		check  respond
		probe  respond
		stop   exec.Reason
		probes int
	}{
		{"401", answer(401, `{"message":"Bad credentials"}`), nil, exec.ReasonCredentialRejected, 0},
		{"rate limit", answer(429, `{"message":"slow down"}`, "Retry-After", "60"), nil, exec.ReasonRateLimit, 0},
		{"SSO 403", answer(403, `{"message":"SSO"}`, "X-GitHub-SSO", "required; url=https://example.invalid/sso"), nil, exec.ReasonAccessRestricted, 0},
		{"global 403", answer(403, `{"message":"no"}`), answer(401, `{"message":"Bad credentials"}`), exec.ReasonCredentialRejected, 1},
		{"403 the probe does not confirm", answer(403, `{"message":"no"}`), vUser("repo"), "", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, stubTimeout(c.name))
			s.on("GET", repoPath(1), answer(200, wire(1, "private")))
			s.on("PATCH", repoPath(1), answer(500, `{"message":"boom"}`))
			s.on("GET", repoPath(1), c.check)
			if c.probe != nil {
				s.on("GET", "/user", c.probe)
			}
			if c.stop == "" {
				s.on("GET", repoPath(2), answer(200, wire(2, "private")))
				s.on("PATCH", repoPath(2), answer(200, wire(2, "public")))
			}
			report := execute(t, context.Background(), visibility.New(cl, plan.Public), cl, plan.Public,
				vSnap(1, "PRIVATE"), vSnap(2, "PRIVATE"))
			if n := s.count("GET", "/user"); n != c.probes {
				t.Errorf("%d probes, want %d", n, c.probes)
			}
			if c.stop == "" {
				vCheck(t, report.Entries[0], vWant{status.Unknown, exec.ReasonVerify, exec.PhraseUnexpected, ""})
				vCheck(t, report.Entries[1], vSucceeded)
				return
			}
			vCheck(t, report.Entries[0], vWant{status.Unknown, exec.ReasonVerify, exec.Phrase(c.stop), ""})
			if report.Stop.Reason != c.stop || report.Entries[1].Outcome != status.NotExecuted {
				t.Errorf("stop %q, second repository %v; want %q and not executed", report.Stop.Reason, report.Entries[1].Outcome, c.stop)
			}
		})
	}
}

// AC-18 (stub): a redirect is never followed or re-sent; at the revalidation it
// is "changed since preview", and so is a redirect to the change request.
func TestVisibilityRedirectsOnTheStub(t *testing.T) {
	t.Run("GET 301", func(t *testing.T) {
		t.Parallel()
		s := newVStub(t)
		cl := s.client(t, 2*time.Second)
		s.on("GET", repoPath(1), answer(301, `{"message":"Moved Permanently"}`, "Location", "/second"))
		report := execute(t, context.Background(), visibility.New(cl, plan.Public), cl, plan.Public, vSnap(1, "PRIVATE"))
		vCheck(t, report.Entries[0], vWant{outcome: status.Failed, reason: exec.ReasonChangedSincePreview})
		if got := s.log(); len(got) != 1 {
			t.Errorf("requests = %v, want the one GET (the second path receives nothing, no change request)", got)
		}
	})
	t.Run("PATCH 307", func(t *testing.T) {
		t.Parallel()
		s := newVStub(t)
		cl := s.client(t, 2*time.Second)
		s.on("GET", repoPath(1), answer(200, wire(1, "private")))
		s.on("PATCH", repoPath(1), answer(307, `{"message":"Temporary Redirect"}`, "Location", "/second"))
		report := execute(t, context.Background(), visibility.New(cl, plan.Public), cl, plan.Public, vSnap(1, "PRIVATE"))
		vCheck(t, report.Entries[0], vWant{outcome: status.Failed, reason: exec.ReasonChangedSincePreview})
		if got := s.log(); len(got) != 2 || s.count("PATCH", repoPath(1)) != 1 || s.count("PATCH", "/second") != 0 || s.count("GET", "/second") != 0 {
			t.Errorf("requests = %v, want one GET, one PATCH and nothing at the second path", got)
		}
	})
}

// split is a RepositoryGateway that reads from one gateway and writes through
// another, so a change request can be made to fail on its own: a repository
// read by a gateway that checks nothing still has to be refused by the real
// adapter on the change request (AC-19, AC-18).
type split struct{ read, write ports.RepositoryGateway }

func (s split) GetRepository(ctx context.Context, a ports.Secret, owner, name string) (ports.RepoState, error) {
	return s.read.GetRepository(ctx, a, owner, name)
}

func (s split) SetVisibility(ctx context.Context, a ports.Secret, owner, name, vis string) (ports.VisibilityChange, error) {
	return s.write.SetVisibility(ctx, a, owner, name, vis)
}

// GetRepositoryByID reads like GetRepository and DeleteRepository writes like
// SetVisibility (UC-05 plan §4.2, QA-P5-9); the visibility tests call neither.
func (s split) GetRepositoryByID(ctx context.Context, a ports.Secret, id int64) (ports.RepoState, error) {
	return s.read.GetRepositoryByID(ctx, a, id)
}

func (s split) DeleteRepository(ctx context.Context, a ports.Secret, owner, name string) (ports.RepositoryDeletion, error) {
	return s.write.DeleteRepository(ctx, a, owner, name)
}

// matchingRead is a fake gateway whose revalidation matches the snapshot.
func matchingRead(r model.RepoSnapshot) *testfakes.Repository {
	return &testfakes.Repository{Reads: []testfakes.RepoReply{{State: ports.RepoState{ID: r.ID, Owner: r.Owner, Name: r.Name,
		Visibility: strings.ToLower(r.Visibility), IsFork: ports.FlagFalse, IsArchived: ports.FlagFalse,
		Private: ports.FlagOf(strings.EqualFold(r.Visibility, "private"))}}}}
}

// AC-18, AC-19 (stub, NotSent matrix): a change request that certainly never
// left the machine is failed "network error", never unknown, and gets no state
// check; one that may have been sent is checked.
func TestVisibilityNotSentMatrix(t *testing.T) {
	notSent := vWant{outcome: status.Failed, reason: exec.ReasonNetwork}
	r := vSnap(1, "PRIVATE")
	type tc struct {
		name   string
		repo   model.RepoSnapshot
		client func(t *testing.T, s *vStub) *Client
	}
	cases := []tc{
		{"closed port", r, func(t *testing.T, s *vStub) *Client {
			c := s.client(t, 2*time.Second)
			s.srv.Close()
			return c
		}},
		{"DNS failure from a DialContext override", r, func(t *testing.T, s *vStub) *Client {
			c := s.client(t, 2*time.Second)
			c.http.Transport.(*allowlistTransport).base.(*http.Transport).DialContext = func(context.Context, string, string) (net.Conn, error) {
				return nil, &net.DNSError{Err: "no such host", Name: "api.invalid", IsNotFound: true}
			}
			return c
		}},
		{"TLS handshake failure (untrusted certificate)", r, func(t *testing.T, s *vStub) *Client {
			return newClient(s.srv.URL, s.srv.URL, 2*time.Second)
		}},
		{"blocked by the allowlist (valid names)", r, func(t *testing.T, s *vStub) *Client {
			c := s.client(t, 2*time.Second)
			c.apiBase = "https://not-the-api-host.invalid"
			return c
		}},
		{"a name that is not one path segment", model.RepoSnapshot{ID: 1, Owner: "octo", Name: "a/b", Visibility: "PRIVATE"},
			func(t *testing.T, s *vStub) *Client { return s.client(t, 2*time.Second) }},
		{"a name with %2f", model.RepoSnapshot{ID: 1, Owner: "octo", Name: "a%2fb", Visibility: "PRIVATE"},
			func(t *testing.T, s *vStub) *Client { return s.client(t, 2*time.Second) }},
		{"an owner with a space", model.RepoSnapshot{ID: 1, Owner: "oc to", Name: "r", Visibility: "PRIVATE"},
			func(t *testing.T, s *vStub) *Client { return s.client(t, 2*time.Second) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := c.client(t, s)
			read := matchingRead(c.repo)
			gw := &testfakes.Gateway{}
			report := execute(t, context.Background(), visibility.New(split{read: read, write: cl}, plan.Public), gw, plan.Public, c.repo)
			vCheck(t, report.Entries[0], notSent)
			if n := read.CallCount(testfakes.MethodGetRepository); n != 1 {
				t.Errorf("%d reads, want 1: a change that was never sent gets no state check", n)
			}
			if n := len(s.requests()); n != 0 {
				t.Errorf("%d requests reached the stub", n)
			}
			if len(gw.Calls) != 0 {
				t.Errorf("%d probes, want none", len(gw.Calls))
			}
			if report.Class() != status.ClassFailure {
				t.Errorf("class %v, want failure", report.Class())
			}
		})
	}
	t.Run("connection dropped after the request is ambiguous", func(t *testing.T) {
		t.Parallel()
		s := newVStub(t)
		cl := s.client(t, 2*time.Second)
		s.on("GET", repoPath(1), answer(200, wire(1, "private")), answer(200, wire(1, "private")))
		s.on("PATCH", repoPath(1), func(w http.ResponseWriter, _ *http.Request) {
			if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = conn.Close()
			}
		})
		report := execute(t, context.Background(), visibility.New(cl, plan.Public), cl, plan.Public, r)
		vCheck(t, report.Entries[0], vWant{status.Unknown, exec.ReasonVerify, exec.PhraseNetwork, ""})
		if s.count("PATCH", repoPath(1)) != 1 || s.count("GET", repoPath(1)) != 2 {
			t.Errorf("requests = %v, want one GET, one PATCH (not re-sent) and one state-check GET", s.log())
		}
	})
}

// AC-19 (stub): at the revalidation a name the allowlist or the adapter refuses
// is failed "revalidation could not be completed", with no connection and no
// change request, and the other repositories are processed.
func TestVisibilityReadBlockedNames(t *testing.T) {
	hostile := []string{"a/b", "..", ".", "a%2fb", "a%2Fb", "a b", "a\x00b", "a\nb", "a?x=1", "a#f", "\u00e9", "a\u202eb", ""}
	s := newVStub(t)
	cl := s.client(t, 2*time.Second)
	s.on("GET", repoPath(1), answer(200, wire(1, "private")))
	s.on("PATCH", repoPath(1), answer(200, wire(1, "public")))
	repos := []model.RepoSnapshot{vSnap(1, "PRIVATE")}
	for i, name := range hostile {
		repos = append(repos, model.RepoSnapshot{ID: int64(10 + i), Owner: "octo", Name: name, Visibility: "PRIVATE"})
	}
	repos = append(repos, model.RepoSnapshot{ID: 99, Owner: "bad owner", Name: "r", Visibility: "PRIVATE"})
	report := execute(t, context.Background(), visibility.New(cl, plan.Public), cl, plan.Public, repos...)
	vCheck(t, report.Entries[0], vSucceeded)
	for _, e := range report.Entries[1:] {
		vCheck(t, e, vWant{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: exec.PhraseUnexpected,
			text: "request blocked by the RepOps network allowlist"})
	}
	if got := s.log(); len(got) != 2 {
		t.Errorf("requests = %v, want only the valid repository's GET and PATCH", got)
	}
}

// AC-27 (stub): the same rule through the real adapter's parsing.
func TestVisibilityRevalidationRuleOnTheStub(t *testing.T) {
	body := func(vis string, private string) string {
		p := ""
		if private != "" {
			p = `"private":` + private + `,`
		}
		v := ""
		if vis != "-" {
			v = `"visibility":` + strconv.Quote(vis) + `,`
		}
		return `{"id":1,"name":"repo-1","owner":{"login":"octo"},` + p + v + `"fork":false,"archived":false}`
	}
	cases := []struct {
		name   string
		target plan.Visibility
		body   string
		pass   bool
	}{
		{"internal", plan.Public, body("internal", "true"), false},
		{"empty visibility", plan.Public, body("", "true"), false},
		{"visibility absent", plan.Public, body("-", "true"), false},
		{"INTERNAL", plan.Public, body("INTERNAL", "true"), false},
		{"private, private false", plan.Public, body("private", "false"), false},
		{"public, private true", plan.Private, body("public", "true"), false},
		// QA-U3-1: capital dotted I folds to "i" under strings.ToLower; S-7 is ASCII only.
		{"PUBLIC with a dotted capital I", plan.Private, body("PUBL"+dotI+"C", "false"), false},
		{"PRIVATE with a dotted capital I", plan.Public, body("PR"+dotI+"VATE", "true"), false},
		{"PRIVATE", plan.Public, body("PRIVATE", "true"), true},
		{"Private, no private field", plan.Public, body("Private", ""), true},
		{"PUBLIC", plan.Private, body("PUBLIC", "false"), true},
		{"Public", plan.Private, body("Public", "false"), true},
		{"public", plan.Private, body("public", "false"), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, 2*time.Second)
			listed := "PRIVATE"
			if c.target == plan.Private {
				listed = "PUBLIC"
			}
			s.on("GET", repoPath(1), answer(200, c.body))
			s.on("PATCH", repoPath(1), answer(200, wire(1, c.target.String())))
			s.on("GET", repoPath(2), answer(200, wire(2, strings.ToLower(listed))))
			s.on("PATCH", repoPath(2), answer(200, wire(2, c.target.String())))
			report := execute(t, context.Background(), visibility.New(cl, c.target), cl, c.target, vSnap(1, listed), vSnap(2, listed))
			vCheck(t, report.Entries[1], vSucceeded)
			if c.pass {
				vCheck(t, report.Entries[0], vSucceeded)
				return
			}
			vCheck(t, report.Entries[0], vWant{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: exec.PhraseUnexpected})
			if n := s.count("PATCH", repoPath(1)); n != 0 {
				t.Errorf("%d change requests for the repository that failed revalidation", n)
			}
		})
	}
}

// AC-20.2 and AC-18 (stub): responses to the change request that need no state
// check, through the real adapter's classification and the executor's rows.
func TestVisibilityRefusedChangesOnTheStub(t *testing.T) {
	cases := []struct {
		name   string
		patch  respond
		user   respond
		want   vWant
		probes int
	}{
		{"403 archived", answer(403, `{"message":"`+vArchived+`"}`), nil, vWant{status.Failed, exec.ReasonRefused, "", vArchived}, 0},
		{"403 archived with errors[]", answer(403, `{"message":"`+vArchived+`","errors":[{"message":"extra"}]}`), nil,
			vWant{status.Failed, exec.ReasonRefused, "", vArchived}, 0},
		{"403 with a probe that finds nothing wrong", answer(403, `{"message":"Must have admin rights"}`), vUser("repo"),
			vWant{status.Failed, exec.ReasonForbidden, "", "Must have admin rights"}, 1},
		{"404", answer(404, `{"message":"Not Found"}`), nil, vWant{outcome: status.Failed, reason: exec.ReasonNotFound}, 0},
		{"422 in progress (message)", answer(422, `{"message":"`+vInProgress+`"}`), nil,
			vWant{status.Failed, exec.ReasonRefused, exec.PhraseTryAgainLater, vInProgress}, 0},
		{"422 in progress (errors[])", answer(422, `{"message":"Validation Failed","errors":[{"message":"A previous visibility change is still in progress."}]}`), nil,
			vWant{status.Failed, exec.ReasonRefused, exec.PhraseTryAgainLater, "Validation Failed; A previous visibility change is still in progress."}, 0},
		{"422 other", answer(422, `{"message":"Validation Failed"}`), nil,
			vWant{status.Failed, exec.ReasonRefused, "", "Validation Failed"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, 2*time.Second)
			scriptNeighbours(s)
			s.on("PATCH", repoPath(2), c.patch)
			if c.user != nil {
				s.on("GET", "/user", c.user)
			}
			report := threeOnStub(t, cl, plan.Public, visibility.New(cl, plan.Public))
			vCheck(t, report.Entries[0], vSucceeded)
			vCheck(t, report.Entries[1], c.want)
			vCheck(t, report.Entries[2], vSucceeded)
			if s.count("PATCH", repoPath(2)) != 1 || s.count("GET", repoPath(2)) != 1 {
				t.Errorf("requests = %v, want one change request and no state check for repository 2", s.log())
			}
			if n := s.count("GET", "/user"); n != c.probes {
				t.Errorf("%d probes, want %d", n, c.probes)
			}
			assertPatches(t, s, "public")
		})
	}
}

// AC-20.5 and AC-16 (stub, QA-U3-4): a stop response to the change request
// itself, through the real adapter's mapping of the status and the headers: the
// repository is failed with the stop cause, the next one is not executed, one
// change request was sent, and a 403 that is not SSO is followed by one probe.
func TestVisibilityChangeStopsOnTheStub(t *testing.T) {
	cases := []struct {
		name   string
		patch  respond
		probe  respond
		stop   exec.Reason
		probes int
	}{
		{"401", answer(401, `{"message":"Bad credentials"}`), nil, exec.ReasonCredentialRejected, 0},
		{"429 with Retry-After", answer(429, `{"message":"slow down"}`, "Retry-After", "60"), nil, exec.ReasonRateLimit, 0},
		{"403 secondary rate limit", answer(403, `{"message":"You have exceeded a secondary rate limit."}`, "Retry-After", "30"), nil,
			exec.ReasonRateLimit, 0},
		{"403 primary rate limit", answer(403, `{"message":"API rate limit exceeded"}`, "X-RateLimit-Remaining", "0",
			"X-RateLimit-Reset", "4102444800"), nil, exec.ReasonRateLimit, 0},
		{"403 SSO", answer(403, `{"message":"SSO"}`, "X-GitHub-SSO", "required; url=https://example.invalid/sso"), nil,
			exec.ReasonAccessRestricted, 0},
		{"403 then a global probe", answer(403, `{"message":"no"}`), answer(401, `{"message":"Bad credentials"}`),
			exec.ReasonCredentialRejected, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, stubTimeout(c.name))
			s.on("GET", repoPath(1), answer(200, wire(1, "private")))
			s.on("PATCH", repoPath(1), c.patch)
			if c.probe != nil {
				s.on("GET", "/user", c.probe)
			}
			report := execute(t, context.Background(), visibility.New(cl, plan.Public), cl, plan.Public,
				vSnap(1, "PRIVATE"), vSnap(2, "PRIVATE"))
			if e := report.Entries[0]; e.Outcome != status.Failed || e.Reason != c.stop {
				t.Errorf("repository 1: %v %q, want failed %q", e.Outcome, e.Reason, c.stop)
			}
			if e := report.Entries[1]; e.Outcome != status.NotExecuted || e.Reason != c.stop {
				t.Errorf("repository 2: %v %q, want not executed %q", e.Outcome, e.Reason, c.stop)
			}
			if report.Stop.Reason != c.stop {
				t.Errorf("stop %q, want %q", report.Stop.Reason, c.stop)
			}
			if n := s.count("PATCH", repoPath(1)); n != 1 {
				t.Errorf("%d change requests, want 1 (never re-sent)", n)
			}
			if s.count("GET", repoPath(1)) != 1 || s.count("GET", repoPath(2)) != 0 || s.count("PATCH", repoPath(2)) != 0 {
				t.Errorf("requests = %v, want nothing for repository 2 and no state check", s.log())
			}
			if n := s.count("GET", "/user"); n != c.probes {
				t.Errorf("%d probes, want %d", n, c.probes)
			}
		})
	}
}

// The spacing counts in real time: at least 1 s between a change request and the
// next revalidation, in both directions.
func TestVisibilitySpacingOnTheRealClock(t *testing.T) {
	for _, target := range []plan.Visibility{plan.Public, plan.Private} {
		t.Run(target.String(), func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, 2*time.Second)
			from, to := "private", "public"
			listed := "PRIVATE"
			if target == plan.Private {
				from, to, listed = "public", "private", "PUBLIC"
			}
			var repos []model.RepoSnapshot
			for id := int64(1); id <= 3; id++ {
				repos = append(repos, vSnap(id, listed))
				s.on("GET", repoPath(id), answer(200, wire(id, from)))
				s.on("PATCH", repoPath(id), answer(200, wire(id, to)))
			}
			start := time.Now()
			report := execute(t, context.Background(), visibility.New(cl, target), cl, target, repos...)
			for _, e := range report.Entries {
				vCheck(t, e, vSucceeded)
			}
			if d := time.Since(start); d < 2*time.Second {
				t.Errorf("a batch of 3 took %v, want at least 2s of spacing", d)
			}
			seen := s.requests()
			if len(seen) != 6 {
				t.Fatalf("requests = %v", s.log())
			}
			for i := 2; i < 6; i += 2 {
				if gap := seen[i].at.Sub(seen[i-1].at); gap < time.Second {
					t.Errorf("revalidation %d reached the stub %v after the previous change request, want at least 1s", i/2+1, gap)
				}
			}
			assertPatches(t, s, to)
		})
	}
}

// ctxSpy sits between the operation and the real adapter and shows the context
// each request got.
type ctxSpy struct {
	ports.RepositoryGateway
	onCall func(method string, ctx context.Context)
}

func (g ctxSpy) GetRepository(ctx context.Context, a ports.Secret, owner, name string) (ports.RepoState, error) {
	g.onCall("GET", ctx)
	return g.RepositoryGateway.GetRepository(ctx, a, owner, name)
}

func (g ctxSpy) SetVisibility(ctx context.Context, a ports.Secret, owner, name, vis string) (ports.VisibilityChange, error) {
	g.onCall("PATCH", ctx)
	return g.RepositoryGateway.SetVisibility(ctx, a, owner, name, vis)
}

// probeSpy shows the context the probe got.
type probeSpy struct {
	ports.GitHubGateway
	onCall func(ctx context.Context)
}

func (g probeSpy) GetUser(ctx context.Context, a ports.Secret) (ports.User, error) {
	g.onCall(ctx)
	return g.GitHubGateway.GetUser(ctx, a)
}

// AC-28 (stub), first half: an interrupt during the revalidation GET.
func TestVisibilityInterruptDuringTheRevalidationRead(t *testing.T) {
	s := newVStub(t)
	cl := s.client(t, 10*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.on("GET", repoPath(1), func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done() // answered only if the client keeps waiting: it must not
	})

	start := time.Now()
	report := execute(t, ctx, visibility.New(cl, plan.Public), cl, plan.Public, vSnap(1, "PRIVATE"), vSnap(2, "PRIVATE"))
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("the interrupt took %v to end the read, want well under the 10s client timeout", d)
	}
	vCheck(t, report.Entries[0], vWant{outcome: status.Failed, reason: exec.ReasonInterrupted})
	if e := report.Entries[1]; e.Outcome != status.NotExecuted || e.Reason != exec.ReasonInterrupted {
		t.Errorf("second repository %v %q, want not executed, interrupted", e.Outcome, e.Reason)
	}
	if n := s.countMethod("PATCH"); n != 0 {
		t.Errorf("%d change requests after an interrupt during the read", n)
	}

	// The operation's own error is the context's, never wrapped as a network error.
	ctx2, cancel2 := context.WithCancel(context.Background())
	s.on("GET", repoPath(1), func(_ http.ResponseWriter, r *http.Request) {
		cancel2()
		<-r.Context().Done()
	})
	start = time.Now()
	_, err := visibility.New(cl, plan.Public).Read(ctx2, ports.NewSecret(vToken), vSnap(1, "PRIVATE"))
	if err != context.Canceled { //nolint:errorlint // never wrapped
		t.Errorf("Read returned %#v, want context.Canceled itself", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("Read took %v after the cancel", d)
	}
}

// AC-28 (stub), second half: the change request, the state check and the probe
// run on a detached context with its own deadline of about 30 s. The interrupt
// arrives while each is in flight; each still gets its answer, is not re-sent,
// and the batch ends as an interrupted one.
func TestVisibilityInterruptDuringCompletionRequests(t *testing.T) {
	// slow answers after a pause, long enough for a cancelled client to give up
	// (the stub sees the connection drop) and checks that it did not.
	slow := func(t *testing.T, cancel context.CancelFunc, w respond) respond {
		return func(rw http.ResponseWriter, r *http.Request) {
			cancel()
			time.Sleep(300 * time.Millisecond)
			if err := r.Context().Err(); err != nil {
				t.Errorf("the client dropped the connection after the interrupt: %v", err)
			}
			w(rw, r)
		}
	}
	deadlineOK := func(t *testing.T, what string, ctx context.Context) {
		t.Helper()
		d, ok := ctx.Deadline()
		if !ok || time.Until(d) < 29*time.Second || time.Until(d) > 30*time.Second {
			t.Errorf("%s: deadline %v away (set: %v), want its own 30s", what, time.Until(d), ok)
		}
		if err := ctx.Err(); err != nil {
			t.Errorf("%s: context is done: %v", what, err)
		}
	}
	cases := []struct {
		name   string
		script func(t *testing.T, s *vStub, cancel context.CancelFunc)
		want   vWant
		probes int
	}{
		{"change request", func(t *testing.T, s *vStub, cancel context.CancelFunc) {
			s.on("GET", repoPath(1), answer(200, wire(1, "private")))
			s.on("PATCH", repoPath(1), slow(t, cancel, answer(200, wire(1, "public"))))
		}, vSucceeded, 0},
		{"state check", func(t *testing.T, s *vStub, cancel context.CancelFunc) {
			s.on("GET", repoPath(1), answer(200, wire(1, "private")), slow(t, cancel, answer(200, wire(1, "public"))))
			s.on("PATCH", repoPath(1), answer(500, `{"message":"boom"}`))
		}, vSucceeded, 0},
		{"probe", func(t *testing.T, s *vStub, cancel context.CancelFunc) {
			s.on("GET", repoPath(1), answer(200, wire(1, "private")))
			s.on("PATCH", repoPath(1), answer(403, `{"message":"nope"}`))
			s.on("GET", "/user", slow(t, cancel, vUser("repo")))
		}, vWant{status.Failed, exec.ReasonForbidden, "", "nope"}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, 10*time.Second)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c.script(t, s, cancel)
			var gets atomicCounter
			spy := ctxSpy{RepositoryGateway: cl, onCall: func(method string, reqCtx context.Context) {
				switch {
				case method == "PATCH":
					deadlineOK(t, "change request", reqCtx)
				case gets.next() >= 2:
					deadlineOK(t, "state check", reqCtx)
				}
			}}
			gw := probeSpy{GitHubGateway: cl, onCall: func(reqCtx context.Context) { deadlineOK(t, "probe", reqCtx) }}
			report := execute(t, ctx, visibility.New(spy, plan.Public), gw, plan.Public, vSnap(1, "PRIVATE"), vSnap(2, "PRIVATE"))
			vCheck(t, report.Entries[0], c.want)
			if e := report.Entries[1]; e.Outcome != status.NotExecuted || e.Reason != exec.ReasonInterrupted {
				t.Errorf("second repository %v %q, want not executed, interrupted", e.Outcome, e.Reason)
			}
			if report.Stop.Reason != exec.ReasonInterrupted {
				t.Errorf("stop %q, want interrupted", report.Stop.Reason)
			}
			if s.count("PATCH", repoPath(1)) != 1 || s.count("GET", "/user") != c.probes {
				t.Errorf("requests = %v, want one change request (never re-sent) and %d probe(s)", s.log(), c.probes)
			}
			if errors.Is(ctx.Err(), context.Canceled) == false {
				t.Error("the interrupt never happened")
			}
		})
	}
}

// atomicCounter counts calls across goroutines.
type atomicCounter struct {
	mu sync.Mutex
	n  int
}

func (c *atomicCounter) next() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	return c.n
}
