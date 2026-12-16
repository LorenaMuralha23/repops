package github

// Slice 2 of UC-05 (the deletion Operation) against the real adapter: the real
// exec.Execute, the real deletion.Operation and the production constructor
// (newClient, which New calls) pointed at a local TLS stub that offers h2 and
// http/1.1, as visibility_stub_test.go does for UC-04. These tests run on the
// real clock, so the 1 s spacing between delete requests counts in their
// duration: batches are small and the subtests run in parallel. Repository 2 of 3
// is the one under test (AC-18, AC-19).

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/deletion"
	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

const dToken = "deletion-stub-access-token"

// dSnap is a listed private repository.
func dSnap(id int64) model.RepoSnapshot { return vSnap(id, "PRIVATE") }

// dCopies runs the AC-18 and AC-19 matrices with the delete-with-copy kind (UC-05
// slice 2 carry-forward): a verified copy and a matching reference check come
// first, so every repository that runs to its deletion is read twice. The two
// With-a-copy tests set it and restore it when they and their parallel subtests
// are done; no other test runs meanwhile (the parent is not parallel).
var dCopies bool

// dKind is the deletion of the current mode.
func dKind() plan.Operation {
	if dCopies {
		return plan.DeleteWithCopy("/backups")
	}
	return plan.Delete()
}

// dPerRepo is the number of revalidation reads of a repository that runs to its deletion.
func dPerRepo() int {
	if dCopies {
		return 2
	}
	return 1
}

// dReads scripts the revalidation reads of a repository.
func dReads(s *vStub, id int64, a respond) {
	for range dPerRepo() {
		s.on("GET", repoPath(id), a)
	}
}

// withCopies runs f in the copy mode; call it from a test that is not parallel.
func withCopies(t *testing.T, f func(t *testing.T)) {
	dCopies = true
	t.Cleanup(func() { dCopies = false })
	f(t)
}

// dExecute confirms the repositories for a deletion and runs the real executor
// with the operation. gw serves the probes.
func dExecute(t *testing.T, ctx context.Context, op exec.Operation, gw ports.GitHubGateway, repos ...model.RepoSnapshot) exec.Report {
	t.Helper()
	kind := plan.Delete()
	if o, ok := op.(*deletion.Operation); ok {
		kind = o.Kind()
	}
	var cp ports.LocalCopier
	if kind.Kind() == plan.KindDeleteWithCopy {
		fc := &execfake.Copier{Copies: map[int64][]execfake.CopyReply{}, Refs: map[int64][]ports.RefResult{}}
		for _, r := range repos {
			fc.Copies[r.ID] = []execfake.CopyReply{{Result: ports.CopyResult{Status: ports.CopyVerified, CopyPath: "/backups/" + r.Name}}}
			fc.Refs[r.ID] = []ports.RefResult{{Status: ports.RefsMatch}}
		}
		cp = fc
	}
	p := plan.NewPreview(kind, repos)
	confirmed, ok := p.Confirm(strconv.Itoa(p.EligibleCount()))
	if !ok {
		t.Fatal("the test preview was not confirmed")
	}
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, ports.Credential{Login: "octo", Access: ports.NewSecret(dToken)})
	return exec.Execute(ctx, confirmed, exec.Config{Operation: op, Gateway: gw, Store: store, Copier: cp,
		Session:  auth.Session{Login: "octo", Access: ports.NewSecret(dToken)},
		Observer: vObserver{}})
}

func idPath(id int64) string { return "/repositories/" + strconv.FormatInt(id, 10) }

// dNeighbours scripts repositories 1 and 3 as plain successes and the
// revalidation of repository 2.
func dNeighbours(s *vStub) {
	for _, id := range []int64{1, 2, 3} {
		dReads(s, id, answer(200, wire(id, "private")))
	}
	for _, id := range []int64{1, 3} {
		s.on("DELETE", repoPath(id), answer(204, ""))
	}
}

// dThree runs the three-repository batch with the real operation.
func dThree(t *testing.T, cl *Client) exec.Report {
	t.Helper()
	return dExecute(t, context.Background(), deletion.New(cl, dKind()), cl, dSnap(1), dSnap(2), dSnap(3))
}

// assertDeletes checks every delete request the stub saw: HTTP/1.1, no body, an
// explicit zero length, no chunking, no idempotency header, the token in the
// Authorization header only.
func assertDeletes(t *testing.T, s *vStub) {
	t.Helper()
	for _, r := range s.requests() {
		if r.method != http.MethodDelete {
			continue
		}
		if r.body != "" || r.contentLength != 0 || len(r.transferEncoding) != 0 || r.protoMajor != 1 ||
			r.header.Get("Idempotency-Key") != "" || r.header.Get("X-Idempotency-Key") != "" ||
			r.header.Get("Content-Type") != "" || r.header.Get("Authorization") != "Bearer "+dToken {
			t.Errorf("DELETE %s: body %q, length %d, encoding %v, HTTP/%d, headers %v", r.path, r.body, r.contentLength,
				r.transferEncoding, r.protoMajor, r.header)
		}
	}
}

// assertNoRequestsOutside checks that every request went to one of the paths.
func assertPathsOnly(t *testing.T, s *vStub, allowed ...string) {
	t.Helper()
	for _, r := range s.requests() {
		ok := false
		for _, p := range allowed {
			ok = ok || r.path == p
		}
		if !ok {
			t.Errorf("a request reached %s %s, which no case expects", r.method, r.path)
		}
	}
}

// renamedWire is the repository 2 body of a repository that was renamed.
func renamedWire() string {
	return `{"id":2,"name":"renamed","owner":{"login":"octo"},"private":true,"visibility":"private","fork":false,"archived":false}`
}

// AC-18 (stub): the answers to the delete request on repository 2 of 3.
func TestDeletionRequestAnswersOnTheStub(t *testing.T) { runDeletionRequestAnswersOnTheStub(t) }

// TestDeletionRequestAnswersOnTheStubWithACopy runs the same rows with the delete-with-copy kind.
func TestDeletionRequestAnswersOnTheStubWithACopy(t *testing.T) {
	withCopies(t, runDeletionRequestAnswersOnTheStub)
}

func runDeletionRequestAnswersOnTheStub(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	big := strings.Repeat("x", maxBody+1)
	refusedBy := func(text string) vWant { return vWant{status.Failed, exec.ReasonRefused, "", text} }
	unknown := func(p exec.Phrase) vWant { return vWant{status.Unknown, exec.ReasonVerify, p, ""} }
	notApplied := vWant{status.Failed, exec.ReasonNotApplied, exec.PhraseUnexpected, ""}
	cases := []struct {
		name   string
		del    respond
		check  respond // the read by identifier, when a state check follows
		user   respond
		want   vWant
		probes int
	}{
		{"204", answer(204, ""), nil, nil, vSucceeded, 0},
		{"200, still there", answer(200, `{"message":"ok"}`), answer(200, wire(2, "private")), nil, notApplied, 0},
		{"202, still there", answer(202, ""), answer(200, wire(2, "private")), nil, notApplied, 0},
		{"500, still there", answer(500, `{"message":"boom"}`), answer(200, wire(2, "private")), nil, notApplied, 0},
		{"an unreadable response (over the cap), still there", answer(200, big), answer(200, wire(2, "private")), nil, notApplied, 0},
		{"200, renamed meanwhile", answer(200, ""), answer(200, renamedWire()), nil, notApplied, 0},
		{"a timeout after a connection, still there", block(release), answer(200, wire(2, "private")), nil,
			vWant{status.Failed, exec.ReasonNotApplied, exec.PhraseNetwork, ""}, 0},
		{"500, undetermined", answer(500, `{"message":"boom"}`), answer(500, `{"message":"down"}`), nil, unknown(exec.PhraseUnexpected), 0},
		{"307, never followed", answer(307, `{"message":"Temporary Redirect"}`, "Location", "/second"), nil, nil,
			vWant{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}, 0},
		{"404", answer(404, `{"message":"Not Found"}`), nil, nil, vWant{outcome: status.Failed, reason: exec.ReasonNotFound}, 0},
		{"409", answer(409, `{"message":"Conflict"}`), nil, nil, refusedBy("Conflict"), 0},
		{"422", answer(422, `{"message":"Validation Failed","errors":[{"message":"extra"}]}`), nil, nil, refusedBy("Validation Failed"), 0},
		{"403 with a probe that finds both scopes", answer(403, `{"message":"Must have admin rights"}`), nil, vUser("repo, delete_repo"),
			vWant{status.Failed, exec.ReasonForbidden, "", "Must have admin rights"}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, stubTimeout(c.name))
			dNeighbours(s)
			s.on("DELETE", repoPath(2), c.del)
			if c.check != nil {
				s.on("GET", idPath(2), c.check)
			}
			if c.user != nil {
				s.on("GET", "/user", c.user)
			}
			report := dThree(t, cl)
			vCheck(t, report.Entries[0], vSucceeded)
			vCheck(t, report.Entries[1], c.want)
			vCheck(t, report.Entries[2], vSucceeded)
			if n := s.count("DELETE", repoPath(2)); n != 1 {
				t.Errorf("%d delete requests for repository 2, want exactly 1", n)
			}
			wantChecks := 0
			if c.check != nil {
				wantChecks = 1
			}
			if n := s.count("GET", idPath(2)); n != wantChecks {
				t.Errorf("%d reads by identifier, want %d", n, wantChecks)
			}
			if n := s.count("GET", repoPath(2)); n != dPerRepo() {
				t.Errorf("%d reads by name, want only the %d revalidation(s)", n, dPerRepo())
			}
			if n := s.count("GET", "/user"); n != c.probes {
				t.Errorf("%d probes, want %d", n, c.probes)
			}
			if n := s.count("GET", "/second") + s.count("DELETE", "/second"); n != 0 {
				t.Error("a redirect was followed")
			}
			assertDeletes(t, s)
		})
	}
}

// AC-18 (stub): the answers that stop the batch, through the adapter's mapping of
// status and headers, and the probe results of a 403.
func TestDeletionStopsOnTheStub(t *testing.T) { runDeletionStopsOnTheStub(t) }

// TestDeletionStopsOnTheStubWithACopy runs the same rows with the delete-with-copy kind.
func TestDeletionStopsOnTheStubWithACopy(t *testing.T) { withCopies(t, runDeletionStopsOnTheStub) }

func runDeletionStopsOnTheStub(t *testing.T) {
	cases := []struct {
		name   string
		del    respond
		user   respond
		stop   exec.Reason
		detail exec.Phrase
		probes int
	}{
		{"401", answer(401, `{"message":"Bad credentials"}`), nil, exec.ReasonCredentialRejected, "", 0},
		{"429 with Retry-After", answer(429, `{"message":"slow down"}`, "Retry-After", "60"), nil, exec.ReasonRateLimit, "", 0},
		{"403 secondary rate limit", answer(403, `{"message":"You have exceeded a secondary rate limit."}`, "Retry-After", "30"), nil,
			exec.ReasonRateLimit, "", 0},
		{"403 SSO", answer(403, `{"message":"SSO"}`, "X-GitHub-SSO", "required; url=https://example.invalid/sso"), nil,
			exec.ReasonAccessRestricted, exec.PhraseSSO, 0},
		{"403, probe finds no delete_repo", answer(403, `{"message":"no"}`), vUser("repo"),
			exec.ReasonInsufficientPermission, exec.PhrasePermissionRemoved, 1},
		{"403, probe rejected", answer(403, `{"message":"no"}`), answer(401, `{"message":"Bad credentials"}`),
			exec.ReasonCredentialRejected, "", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, 5*time.Second)
			dReads(s, 1, answer(200, wire(1, "private")))
			s.on("DELETE", repoPath(1), c.del)
			if c.user != nil {
				s.on("GET", "/user", c.user)
			}
			report := dExecute(t, context.Background(), deletion.New(cl, dKind()), cl, dSnap(1), dSnap(2))
			if e := report.Entries[0]; e.Outcome != status.Failed || e.Reason != c.stop || e.Detail.Phrase != c.detail {
				t.Errorf("repository 1: %v %q %q, want failed %q %q", e.Outcome, e.Reason, e.Detail.Phrase, c.stop, c.detail)
			}
			if e := report.Entries[1]; e.Outcome != status.NotExecuted || e.Reason != c.stop {
				t.Errorf("repository 2: %v %q, want not executed %q", e.Outcome, e.Reason, c.stop)
			}
			if report.Stop.Reason != c.stop {
				t.Errorf("stop %q, want %q", report.Stop.Reason, c.stop)
			}
			if s.count("DELETE", repoPath(1)) != 1 || s.count("GET", repoPath(1)) != dPerRepo() || s.count("GET", idPath(1)) != 0 ||
				len(s.requests()) != 1+dPerRepo()+c.probes {
				t.Errorf("requests = %v, want %d read(s), one delete (never re-sent), no state check, %d probe(s)", s.log(), dPerRepo(), c.probes)
			}
			if n := s.count("GET", "/user"); n != c.probes {
				t.Errorf("%d probes, want %d", n, c.probes)
			}
			assertDeletes(t, s)
		})
	}
}

// AC-19 (stub): the fourteen reads of option (d) after an ambiguous delete
// request (a 202 here), on repository 2 of 3.
func TestDeletionStateCheckOptionDOnTheStub(t *testing.T) { runDeletionStateCheckOptionDOnTheStub(t) }

// TestDeletionStateCheckOptionDOnTheStubWithACopy runs the same rows with the delete-with-copy kind.
func TestDeletionStateCheckOptionDOnTheStubWithACopy(t *testing.T) {
	withCopies(t, runDeletionStateCheckOptionDOnTheStub)
}

func runDeletionStateCheckOptionDOnTheStub(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	gone := answer(404, `{"message":"Not Found"}`)
	unknown := vWant{status.Unknown, exec.ReasonVerify, exec.PhraseUnexpected, ""}
	notApplied := vWant{status.Failed, exec.ReasonNotApplied, exec.PhraseUnexpected, ""}
	stopped := func(reason exec.Reason) vWant {
		return vWant{status.Unknown, exec.ReasonVerify, exec.Phrase(reason), ""}
	}
	cases := []struct {
		name   string
		first  respond // GET /repositories/2
		second respond // GET /repos/octo/repo-2 after the revalidation; nil: not made
		want   vWant
		stop   exec.Reason
	}{
		{"(i) 404, 404", gone, gone, vSucceeded, ""},
		{"(ii) 404, 200", gone, answer(200, wire(2, "private")), unknown, ""},
		{"(iii) 404, 301", gone, answer(301, `{"message":"Moved Permanently"}`, "Location", "/second"), unknown, ""},
		{"(iv) 404, 500", gone, answer(500, `{"message":"boom"}`), unknown, ""},
		{"(v) 404, 401", gone, answer(401, `{"message":"Bad credentials"}`), stopped(exec.ReasonCredentialRejected), exec.ReasonCredentialRejected},
		{"(vi) 200, same id and name", answer(200, wire(2, "private")), nil, notApplied, ""},
		{"(vii) 200, same id, another name", answer(200, renamedWire()), nil, notApplied, ""},
		{"(viii) 200, another id", answer(200, wire(99, "private")), nil, unknown, ""},
		{"(viii) 200, no id", answer(200, `{"name":"repo-2","owner":{"login":"octo"},"private":true,"visibility":"private","fork":false,"archived":false}`), nil, unknown, ""},
		{"(ix) an unreadable body", answer(200, `{"id":`), nil, unknown, ""},
		{"(x) 301", answer(301, `{"message":"Moved Permanently"}`, "Location", "/second"), nil, unknown, ""},
		{"(xi) 500", answer(500, `{"message":"boom"}`), nil, unknown, ""},
		{"(xii) a timeout", block(release), nil, unknown, ""},
		{"(xiii) 401", answer(401, `{"message":"Bad credentials"}`), nil, stopped(exec.ReasonCredentialRejected), exec.ReasonCredentialRejected},
		{"(xiv) a rate limit", answer(429, `{"message":"slow down"}`, "Retry-After", "60"), nil, stopped(exec.ReasonRateLimit), exec.ReasonRateLimit},
		{"a 204 by identifier is never a 404", answer(204, ""), nil, unknown, ""},
		{"SSO by identifier", answer(403, `{"message":"SSO"}`, "X-GitHub-SSO", "required; url=https://example.invalid/sso"), nil,
			stopped(exec.ReasonAccessRestricted), exec.ReasonAccessRestricted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, stubTimeout(c.name))
			dNeighbours(s)
			s.on("DELETE", repoPath(2), answer(202, ""))
			s.on("GET", idPath(2), c.first)
			if c.second != nil {
				s.on("GET", repoPath(2), c.second)
			}
			report := dThree(t, cl)
			vCheck(t, report.Entries[0], vSucceeded)
			vCheck(t, report.Entries[1], c.want)
			if c.stop == "" {
				vCheck(t, report.Entries[2], vSucceeded)
			} else if report.Stop.Reason != c.stop || report.Entries[2].Outcome != status.NotExecuted {
				t.Errorf("stop %q, repository 3 %v; want %q and not executed", report.Stop.Reason, report.Entries[2].Outcome, c.stop)
			}
			if n := s.count("DELETE", repoPath(2)); n != 1 {
				t.Errorf("%d delete requests, want exactly 1", n)
			}
			if n := s.count("GET", idPath(2)); n != 1 {
				t.Errorf("%d reads by identifier, want 1", n)
			}
			wantName := dPerRepo() // the revalidations
			if c.second != nil {
				wantName++
			}
			if n := s.count("GET", repoPath(2)); n != wantName {
				t.Errorf("%d reads by name, want %d (the name read only after a 404 by identifier)", n, wantName)
			}
			if n := s.count("GET", "/second") + s.count("DELETE", "/second"); n != 0 {
				t.Error("a redirect was followed")
			}
			if n := s.count("GET", "/user"); n != 0 {
				t.Errorf("%d probes", n)
			}
			assertDeletes(t, s)
		})
	}
}

// AC-19 (stub): a 403 to a state-check read is probed once; a global result stops
// the batch, anything else leaves the repository unknown.
func TestDeletionStateCheckForbiddenOnTheStub(t *testing.T) {
	gone := answer(404, `{"message":"Not Found"}`)
	forbidden := answer(403, `{"message":"no"}`)
	cases := []struct {
		name   string
		first  respond
		second respond
		probe  respond
		stop   exec.Reason
	}{
		{"identifier read, global", forbidden, nil, answer(401, `{"message":"Bad credentials"}`), exec.ReasonCredentialRejected},
		{"identifier read, permission removed", forbidden, nil, vUser("repo"), exec.ReasonInsufficientPermission},
		{"identifier read, repository-specific", forbidden, nil, vUser("repo, delete_repo"), ""},
		{"name read, global", gone, forbidden, answer(401, `{"message":"Bad credentials"}`), exec.ReasonCredentialRejected},
		{"name read, repository-specific", gone, forbidden, vUser("repo, delete_repo"), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, 5*time.Second)
			s.on("GET", repoPath(1), answer(200, wire(1, "private")))
			s.on("DELETE", repoPath(1), answer(500, `{"message":"boom"}`))
			s.on("GET", idPath(1), c.first)
			if c.second != nil {
				s.on("GET", repoPath(1), c.second)
			}
			s.on("GET", "/user", c.probe)
			if c.stop == "" {
				s.on("GET", repoPath(2), answer(200, wire(2, "private")))
				s.on("DELETE", repoPath(2), answer(204, ""))
			}
			report := dExecute(t, context.Background(), deletion.New(cl, plan.Delete()), cl, dSnap(1), dSnap(2))
			if n := s.count("GET", "/user"); n != 1 {
				t.Errorf("%d probes, want 1", n)
			}
			if c.stop == "" {
				vCheck(t, report.Entries[0], vWant{status.Unknown, exec.ReasonVerify, exec.PhraseUnexpected, ""})
				vCheck(t, report.Entries[1], vSucceeded)
			} else {
				vCheck(t, report.Entries[0], vWant{status.Unknown, exec.ReasonVerify, exec.Phrase(c.stop), ""})
				if report.Stop.Reason != c.stop || report.Entries[1].Outcome != status.NotExecuted {
					t.Errorf("stop %q, second repository %v", report.Stop.Reason, report.Entries[1].Outcome)
				}
			}
			if n := s.count("DELETE", repoPath(1)); n != 1 {
				t.Errorf("%d delete requests for repository 1, want 1", n)
			}
		})
	}
}

// AC-18 and AC-19 (stub, NotSent matrix): a delete request that certainly never
// left the machine is failed "network error", never unknown, and gets no state
// check; one that may have been sent is checked.
func TestDeletionNotSentMatrixOnTheStub(t *testing.T) {
	notSent := vWant{outcome: status.Failed, reason: exec.ReasonNetwork}
	good := dSnap(1)
	type tc struct {
		name   string
		repo   model.RepoSnapshot
		client func(t *testing.T, s *vStub) *Client
	}
	named := func(owner, name string) model.RepoSnapshot {
		return model.RepoSnapshot{ID: 1, Owner: owner, Name: name, Visibility: "PRIVATE"}
	}
	plainClient := func(t *testing.T, s *vStub) *Client { return s.client(t, 2*time.Second) }
	cases := []tc{
		{"closed port", good, func(t *testing.T, s *vStub) *Client {
			c := s.client(t, 2*time.Second)
			s.srv.Close()
			return c
		}},
		{"DNS failure from a DialContext override", good, func(t *testing.T, s *vStub) *Client {
			c := s.client(t, 2*time.Second)
			c.http.Transport.(*allowlistTransport).base.(*http.Transport).DialContext = func(context.Context, string, string) (net.Conn, error) {
				return nil, &net.DNSError{Err: "no such host", Name: "api.invalid", IsNotFound: true}
			}
			return c
		}},
		{"TLS handshake failure (untrusted certificate)", good, func(t *testing.T, s *vStub) *Client {
			return newClient(s.srv.URL, s.srv.URL, 2*time.Second)
		}},
		{"blocked by the allowlist (valid names)", good, func(t *testing.T, s *vStub) *Client {
			c := s.client(t, 2*time.Second)
			c.apiBase = "https://not-the-api-host.invalid"
			return c
		}},
		{"a name that is not one path segment", named("octo", "a/b"), plainClient},
		{"a name with %2f", named("octo", "a%2fb"), plainClient},
		{"a name that is dot-dot", named("octo", ".."), plainClient},
		{"an owner with a space", named("oc to", "r"), plainClient},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := c.client(t, s)
			read := matchingRead(c.repo)
			gw := &testfakes.Gateway{}
			report := dExecute(t, context.Background(), deletion.New(split{read: read, write: cl}, plan.Delete()), gw, c.repo)
			vCheck(t, report.Entries[0], notSent)
			if n := read.CallCount(testfakes.MethodGetRepository); n != 1 {
				t.Errorf("%d reads, want 1: a delete that was never sent gets no state check", n)
			}
			if n := read.CallCount(testfakes.MethodGetRepositoryByID); n != 0 {
				t.Errorf("%d reads by identifier, want none", n)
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
		s.on("GET", repoPath(1), answer(200, wire(1, "private")))
		s.on("DELETE", repoPath(1), func(w http.ResponseWriter, _ *http.Request) {
			if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = conn.Close()
			}
		})
		s.on("GET", idPath(1), answer(200, wire(1, "private")))
		report := dExecute(t, context.Background(), deletion.New(cl, plan.Delete()), cl, good)
		vCheck(t, report.Entries[0], vWant{status.Failed, exec.ReasonNotApplied, exec.PhraseNetwork, ""})
		if s.count("DELETE", repoPath(1)) != 1 || s.count("GET", idPath(1)) != 1 {
			t.Errorf("requests = %v, want one DELETE (not re-sent) and one state-check read", s.log())
		}
	})
}

// AC-21 (stub): at the revalidation, a name the adapter refuses is failed
// "revalidation could not be completed", with no connection and no delete
// request, and the other repositories are processed.
func TestDeletionReadBlockedNamesOnTheStub(t *testing.T) {
	hostile := []string{"a/b", "..", ".", "a%2fb", "a%2Fb", "a b", "a\x00b", "a\nb", "a?x=1", "a#f", "\u00e9", "a\u202eb", ""}
	s := newVStub(t)
	cl := s.client(t, 2*time.Second)
	s.on("GET", repoPath(1), answer(200, wire(1, "private")))
	s.on("DELETE", repoPath(1), answer(204, ""))
	repos := []model.RepoSnapshot{dSnap(1)}
	for i, name := range hostile {
		repos = append(repos, model.RepoSnapshot{ID: int64(10 + i), Owner: "octo", Name: name, Visibility: "PRIVATE"})
	}
	repos = append(repos, model.RepoSnapshot{ID: 99, Owner: "bad owner", Name: "r", Visibility: "PRIVATE"})
	report := dExecute(t, context.Background(), deletion.New(cl, plan.Delete()), cl, repos...)
	vCheck(t, report.Entries[0], vSucceeded)
	for _, e := range report.Entries[1:] {
		vCheck(t, e, vWant{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: exec.PhraseUnexpected,
			text: "request blocked by the RepOps network allowlist"})
	}
	if got := s.log(); len(got) != 2 {
		t.Errorf("requests = %v, want only the valid repository's GET and DELETE", got)
	}
}

// AC-21 (stub): the revalidation rules through the real adapter's parsing.
func TestDeletionRevalidationOnTheStub(t *testing.T) {
	body := func(extra string) string {
		return `{"id":1,"name":"repo-1","owner":{"login":"octo"},` + extra + `}`
	}
	changed := vWant{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}
	incomplete := vWant{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: exec.PhraseUnexpected}
	cases := []struct {
		name string
		body string
		want vWant
		del  bool
	}{
		{"matches", body(`"private":true,"visibility":"private","fork":false,"archived":false`), vSucceeded, true},
		{"archived changed to true", body(`"private":true,"visibility":"private","fork":false,"archived":true`), vSucceeded, true},
		{"visibility in capitals", body(`"private":true,"visibility":"PRIVATE","fork":false,"archived":false`), vSucceeded, true},
		{"another identifier", `{"id":9,"name":"repo-1","owner":{"login":"octo"},"private":true,"visibility":"private","fork":false,"archived":false}`, changed, false},
		{"another name", `{"id":1,"name":"other","owner":{"login":"octo"},"private":true,"visibility":"private","fork":false,"archived":false}`, changed, false},
		{"a fork now", body(`"private":true,"visibility":"private","fork":true,"archived":false`), changed, false},
		{"public now", body(`"private":false,"visibility":"public","fork":false,"archived":false`), changed, false},
		{"missing fork", body(`"private":true,"visibility":"private","archived":false`), incomplete, false},
		{"missing archived", body(`"private":true,"visibility":"private","fork":false`), incomplete, false},
		{"internal", body(`"private":true,"visibility":"internal","fork":false,"archived":false`), incomplete, false},
		{"visibility and private disagree", body(`"private":false,"visibility":"private","fork":false,"archived":false`), incomplete, false},
		{"visibility with a dotted capital I", body(`"private":true,"visibility":"PR` + dotI + `VATE","fork":false,"archived":false`), incomplete, false},
		{"visibility absent", body(`"private":true,"fork":false,"archived":false`), incomplete, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, 2*time.Second)
			s.on("GET", repoPath(1), answer(200, c.body))
			if c.del {
				s.on("DELETE", repoPath(1), answer(204, ""))
			}
			s.on("GET", repoPath(2), answer(200, wire(2, "private")))
			s.on("DELETE", repoPath(2), answer(204, ""))
			report := dExecute(t, context.Background(), deletion.New(cl, plan.Delete()), cl, dSnap(1), dSnap(2))
			vCheck(t, report.Entries[0], c.want)
			vCheck(t, report.Entries[1], vSucceeded)
			if n := s.count("DELETE", repoPath(1)); n != btoi(c.del) {
				t.Errorf("%d delete requests for repository 1, want %d", n, btoi(c.del))
			}
		})
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// AC-18 and AC-21 (stub): a redirect is never followed or re-sent; at the
// revalidation it is "changed since preview", and so is a redirect to the delete
// request.
func TestDeletionRedirectsOnTheStub(t *testing.T) {
	t.Run("GET 301", func(t *testing.T) {
		t.Parallel()
		s := newVStub(t)
		cl := s.client(t, 2*time.Second)
		s.on("GET", repoPath(1), answer(301, `{"message":"Moved Permanently"}`, "Location", "/second"))
		report := dExecute(t, context.Background(), deletion.New(cl, plan.Delete()), cl, dSnap(1))
		vCheck(t, report.Entries[0], vWant{outcome: status.Failed, reason: exec.ReasonChangedSincePreview})
		if got := s.log(); len(got) != 1 {
			t.Errorf("requests = %v, want the one GET (the second path receives nothing, no delete request)", got)
		}
	})
	t.Run("DELETE 307", func(t *testing.T) {
		t.Parallel()
		s := newVStub(t)
		cl := s.client(t, 2*time.Second)
		s.on("GET", repoPath(1), answer(200, wire(1, "private")))
		s.on("DELETE", repoPath(1), answer(307, `{"message":"Temporary Redirect"}`, "Location", "/second"))
		report := dExecute(t, context.Background(), deletion.New(cl, plan.Delete()), cl, dSnap(1))
		vCheck(t, report.Entries[0], vWant{outcome: status.Failed, reason: exec.ReasonChangedSincePreview})
		if got := s.log(); len(got) != 2 || s.count("DELETE", repoPath(1)) != 1 || s.count("DELETE", "/second") != 0 || s.count("GET", "/second") != 0 {
			t.Errorf("requests = %v, want one GET, one DELETE and nothing at the second path", got)
		}
	})
}

// AC-14 and AC-21 (stub): the spacing counts in real time: at least 1 s between a
// delete request and the next revalidation.
func TestDeletionSpacingOnTheRealClock(t *testing.T) {
	s := newVStub(t)
	cl := s.client(t, 2*time.Second)
	var repos []model.RepoSnapshot
	for id := int64(1); id <= 3; id++ {
		repos = append(repos, dSnap(id))
		s.on("GET", repoPath(id), answer(200, wire(id, "private")))
		s.on("DELETE", repoPath(id), answer(204, ""))
	}
	start := time.Now()
	report := dExecute(t, context.Background(), deletion.New(cl, plan.Delete()), cl, repos...)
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
			t.Errorf("revalidation %d reached the stub %v after the previous delete request, want at least 1s", i/2+1, gap)
		}
	}
	assertDeletes(t, s)
}

// delSpy sits between the operation and the real adapter and shows the context
// each request got.
type delSpy struct {
	ports.RepositoryGateway
	onCall func(method string, ctx context.Context)
}

func (g delSpy) GetRepository(ctx context.Context, a ports.Secret, owner, name string) (ports.RepoState, error) {
	g.onCall("GET", ctx)
	return g.RepositoryGateway.GetRepository(ctx, a, owner, name)
}

func (g delSpy) GetRepositoryByID(ctx context.Context, a ports.Secret, id int64) (ports.RepoState, error) {
	g.onCall("GET by id", ctx)
	return g.RepositoryGateway.GetRepositoryByID(ctx, a, id)
}

func (g delSpy) DeleteRepository(ctx context.Context, a ports.Secret, owner, name string) (ports.RepositoryDeletion, error) {
	g.onCall("DELETE", ctx)
	return g.RepositoryGateway.DeleteRepository(ctx, a, owner, name)
}

// AC-21 (stub), first half: an interrupt during the revalidation GET.
func TestDeletionInterruptDuringTheRevalidationRead(t *testing.T) {
	s := newVStub(t)
	cl := s.client(t, 10*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.on("GET", repoPath(1), func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done() // answered only if the client keeps waiting: it must not
	})
	start := time.Now()
	report := dExecute(t, ctx, deletion.New(cl, plan.Delete()), cl, dSnap(1), dSnap(2))
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("the interrupt took %v to end the read, want well under the 10s client timeout", d)
	}
	vCheck(t, report.Entries[0], vWant{outcome: status.Failed, reason: exec.ReasonInterrupted})
	if e := report.Entries[1]; e.Outcome != status.NotExecuted || e.Reason != exec.ReasonInterrupted {
		t.Errorf("second repository %v %q, want not executed, interrupted", e.Outcome, e.Reason)
	}
	if n := s.countMethod("DELETE"); n != 0 {
		t.Errorf("%d delete requests after an interrupt during the read", n)
	}

	// The operation's own error is the context's, never wrapped as a network error.
	ctx2, cancel2 := context.WithCancel(context.Background())
	s.on("GET", repoPath(1), func(_ http.ResponseWriter, r *http.Request) {
		cancel2()
		<-r.Context().Done()
	})
	start = time.Now()
	_, err := deletion.New(cl, plan.Delete()).Read(ctx2, ports.NewSecret(dToken), dSnap(1))
	if err != context.Canceled { //nolint:errorlint // never wrapped
		t.Errorf("Read returned %#v, want context.Canceled itself", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("Read took %v after the cancel", d)
	}
}

// AC-21 (stub), second half: the delete request, both state-check reads and the
// probe run on a detached context with its own deadline of about 30 s. The
// interrupt arrives while each is in flight; each still gets its answer, is not
// re-sent, and the batch ends as an interrupted one.
func TestDeletionInterruptDuringCompletionRequests(t *testing.T) {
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
	gone := answer(404, `{"message":"Not Found"}`)
	cases := []struct {
		name   string
		script func(t *testing.T, s *vStub, cancel context.CancelFunc)
		want   vWant
		probes int
		byID   int
	}{
		{"delete request", func(t *testing.T, s *vStub, cancel context.CancelFunc) {
			s.on("GET", repoPath(1), answer(200, wire(1, "private")))
			s.on("DELETE", repoPath(1), slow(t, cancel, answer(204, "")))
		}, vSucceeded, 0, 0},
		{"state check, read by identifier", func(t *testing.T, s *vStub, cancel context.CancelFunc) {
			s.on("GET", repoPath(1), answer(200, wire(1, "private")), gone)
			s.on("DELETE", repoPath(1), answer(500, `{"message":"boom"}`))
			s.on("GET", idPath(1), slow(t, cancel, gone))
		}, vSucceeded, 0, 1},
		{"state check, read by name", func(t *testing.T, s *vStub, cancel context.CancelFunc) {
			s.on("GET", repoPath(1), answer(200, wire(1, "private")), slow(t, cancel, gone))
			s.on("DELETE", repoPath(1), answer(500, `{"message":"boom"}`))
			s.on("GET", idPath(1), gone)
		}, vSucceeded, 0, 1},
		{"probe", func(t *testing.T, s *vStub, cancel context.CancelFunc) {
			s.on("GET", repoPath(1), answer(200, wire(1, "private")))
			s.on("DELETE", repoPath(1), answer(403, `{"message":"nope"}`))
			s.on("GET", "/user", slow(t, cancel, vUser("repo, delete_repo")))
		}, vWant{status.Failed, exec.ReasonForbidden, "", "nope"}, 1, 0},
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
			spy := delSpy{RepositoryGateway: cl, onCall: func(method string, reqCtx context.Context) {
				switch {
				case method == "DELETE":
					deadlineOK(t, "delete request", reqCtx)
				case method == "GET by id":
					deadlineOK(t, "state check (identifier)", reqCtx)
				case gets.next() >= 2:
					deadlineOK(t, "state check (name)", reqCtx)
				}
			}}
			gw := probeSpy{GitHubGateway: cl, onCall: func(reqCtx context.Context) { deadlineOK(t, "probe", reqCtx) }}
			report := dExecute(t, ctx, deletion.New(spy, plan.Delete()), gw, dSnap(1), dSnap(2))
			vCheck(t, report.Entries[0], c.want)
			if e := report.Entries[1]; e.Outcome != status.NotExecuted || e.Reason != exec.ReasonInterrupted {
				t.Errorf("second repository %v %q, want not executed, interrupted", e.Outcome, e.Reason)
			}
			if report.Stop.Reason != exec.ReasonInterrupted {
				t.Errorf("stop %q, want interrupted", report.Stop.Reason)
			}
			if s.count("DELETE", repoPath(1)) != 1 || s.count("GET", "/user") != c.probes || s.count("GET", idPath(1)) != c.byID {
				t.Errorf("requests = %v, want one delete (never re-sent), %d probe(s) and %d read(s) by identifier", s.log(), c.probes, c.byID)
			}
			if ctx.Err() == nil {
				t.Error("the interrupt never happened")
			}
		})
	}
}

// AC-21 and NFR-01 (no secrets): the token travels only in the Authorization
// header, never in a path, query or body, and a GitHub message that echoes it
// reaches the report redacted.
func TestDeletionNeverLeaksTheToken(t *testing.T) {
	echo := `{"message":"bad token ` + dToken + ` for the repository"}`
	cases := []struct {
		name string
		del  respond
		want exec.Reason
	}{
		{"409 echoing the token", answer(409, echo), exec.ReasonRefused},
		{"422 echoing the token", answer(422, echo), exec.ReasonRefused},
		{"404 echoing the token", answer(404, echo), exec.ReasonNotFound},
		{"307 echoing the token in Location", answer(307, echo, "Location", "/second?token="+dToken), exec.ReasonChangedSincePreview},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newVStub(t)
			cl := s.client(t, 2*time.Second)
			s.on("GET", repoPath(1), answer(200, wire(1, "private")))
			s.on("DELETE", repoPath(1), c.del)
			report := dExecute(t, context.Background(), deletion.New(cl, plan.Delete()), cl, dSnap(1))
			if report.Entries[0].Reason != c.want {
				t.Errorf("reason %q, want %q", report.Entries[0].Reason, c.want)
			}
			shown := fmt.Sprintf("%v|%+v|%#v|%s", report, report, report, report.Entries[0].Detail.Text.String())
			assertNoSentinel(t, c.name, shown)
			for _, r := range s.requests() {
				assertNoSentinel(t, c.name+" path", r.path)
				if r.body != "" {
					t.Errorf("%s %s carried a body", r.method, r.path)
				}
				for name, values := range r.header {
					if name != "Authorization" {
						assertNoSentinel(t, c.name+" header "+name, strings.Join(values, ","))
					}
				}
			}
			if n := s.count("GET", "/second"); n != 0 {
				t.Error("a redirect was followed")
			}
		})
	}
}

// Only the paths the operation is allowed to use are ever requested, whatever the
// scenario: repository, the identifier read and the probe.
func TestDeletionRequestsStayOnTheAllowedPaths(t *testing.T) {
	s := newVStub(t)
	cl := s.client(t, 2*time.Second)
	dNeighbours(s)
	s.on("DELETE", repoPath(2), answer(202, ""))
	s.on("GET", idPath(2), answer(404, `{"message":"Not Found"}`))
	s.on("GET", repoPath(2), answer(404, `{"message":"Not Found"}`))
	report := dThree(t, cl)
	vCheck(t, report.Entries[1], vSucceeded)
	allowed := []string{idPath(2)}
	for _, id := range []int64{1, 2, 3} {
		allowed = append(allowed, repoPath(id))
	}
	assertPathsOnly(t, s, allowed...)
	if got := s.count("GET", idPath(2)); got != 1 {
		t.Errorf("%d reads by identifier, want 1", got)
	}
}
