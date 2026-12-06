package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	poc4A = "repops-e2e-poc4-aaa111"
	poc4B = "repops-e2e-poc4-bbb222"
)

// ---------- account guard (D-026, QA-A22) ----------

func TestGuard_WrongAccountStopsBeforeAnyRepoCall(t *testing.T) {
	cmds := [][]string{
		{"state", poc3Repo}, {"create", poc4A}, {"archive", poc3Repo}, {"unarchive", poc3Repo},
		{"visibility", poc3Repo, "public"}, {"rename", poc3Repo, poc4A}, {"delete", poc3Repo},
		{"delete", poc3Repo, "-no-revalidate"}, {"visibility", poc3Repo, "public", "-no-revalidate"},
	}
	for _, c := range cmds {
		t.Run(strings.Join(c, " "), func(t *testing.T) {
			h := newHarness(t)
			h.f.addRepo(poc3Repo, true)
			h.login("someone-else", "repo, delete_repo")
			if code := h.run(c...); code != exitFailure {
				t.Fatalf("exit %d, want 1\n%s", code, h.dump())
			}
			if got := h.f.requests(); len(got) != 1 || got[0] != "GET /user" {
				t.Fatalf("only GET /user may be sent, got %v", got)
			}
			if h.store.cred != nil {
				t.Fatal("the token of the wrong account must be deleted from the store")
			}
			h.mustContain("ACCOUNT GUARD FAILED", "No repository request was sent")
		})
	}
}

func TestGuard_RejectedTokenStops(t *testing.T) {
	h := newHarness(t)
	h.f.addRepo(poc3Repo, true)
	h.store.cred = &Credential{Access: NewSecret(randTok("gho_"))} // unknown to the fake: 401
	h.f.issued = append(h.f.issued, h.store.cred.Access.Reveal())
	if code := h.run("archive", poc3Repo); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if n := len(h.f.requests()); n != 1 {
		t.Fatalf("want only GET /user, got %v", h.f.requests())
	}
}

func TestTransport_TokenGate(t *testing.T) {
	h := newHarness(t)
	h.f.addRepo(poc3Repo, true)
	tok := NewSecret(h.f.token(expectedLogin, "repo"))
	ctx := context.Background()
	if _, err := h.app.GH.GetRepo(ctx, tok, poc3Repo); !errors.Is(err, errBlocked) {
		t.Fatalf("unguarded token must be blocked, got %v", err)
	}
	if n := len(h.f.requests()); n != 0 {
		t.Fatalf("no request may reach the server, got %v", h.f.requests())
	}
	h.app.GH.approve(tok)
	if r, err := h.app.GH.GetRepo(ctx, tok, poc3Repo); err != nil || r.Status != 200 {
		t.Fatalf("approved token: %v %d", err, r.Status)
	}
	other := NewSecret(h.f.token(expectedLogin, "repo"))
	if _, err := h.app.GH.DeleteRepo(ctx, other, poc3Repo); !errors.Is(err, errBlocked) {
		t.Fatalf("a different (unapproved) token must be blocked, got %v", err)
	}
	h.app.GH.revoke()
	if _, err := h.app.GH.GetRepo(ctx, tok, poc3Repo); !errors.Is(err, errBlocked) {
		t.Fatalf("after revoke the token must be blocked, got %v", err)
	}
}

// ---------- repository and endpoint allowlist ----------

func TestAllowlist_CommandLayerRefusesBeforeLoadingToken(t *testing.T) {
	bad := [][]string{
		{"state", "repops"}, {"state", "repops-e2e-poc3-other1"}, {"delete", "repops-e2e-poc5-abc"},
		{"delete", "REPOPS-E2E-POC4-ABC"}, {"archive", "repops-e2e-poc4-ab"}, {"visibility", "../x", "public"},
		{"create", poc3Repo}, {"create", "my-project"}, {"rename", poc3Repo, "repops"},
		{"rename", "something", poc4A}, {"rename", poc4A, poc4A}, {"visibility", poc3Repo, "internal"},
		{"delete", "repops-e2e-poc4-abc/../x"},
	}
	for _, c := range bad {
		t.Run(strings.Join(c, " "), func(t *testing.T) {
			h := newHarness(t)
			h.login(expectedLogin, "repo, delete_repo")
			if code := h.run(c...); code != exitUsage {
				t.Fatalf("exit %d, want 2\n%s", code, h.dump())
			}
			if h.store.loads != 0 || len(h.f.requests()) != 0 {
				t.Fatalf("token loaded (%d) or requests sent (%v)", h.store.loads, h.f.requests())
			}
		})
	}
}

func TestAllowlist_EndpointRules(t *testing.T) {
	p := func(s string) *url.URL { u, _ := url.Parse("https://api.github.com" + s); return u }
	ok := []struct {
		m, path, body string
	}{
		{"GET", "/repos/yeahOkLu23/" + poc3Repo, ""},
		{"GET", "/repos/yeahOkLu23/" + poc4A, ""},
		{"GET", "/repositories/123456", ""},
		{"PATCH", "/repos/yeahOkLu23/" + poc3Repo, `{"archived":true}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc3Repo, `{"visibility":"public"}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{"name":"` + poc4B + `"}`},
		{"DELETE", "/repos/yeahOkLu23/" + poc4A, ""},
		{"POST", "/user/repos", `{"name":"` + poc4A + `","private":true,"auto_init":false,"description":"x"}`},
	}
	for _, c := range ok {
		if err := checkAPIRequest(c.m, p(c.path), []byte(c.body)); err != nil {
			t.Errorf("%s %s %s: unexpected refusal: %v", c.m, c.path, c.body, err)
		}
	}
	bad := []struct {
		m, path, body string
	}{
		{"GET", "/repos/octocat/Hello-World", ""},
		{"GET", "/repos/yeahokLu23/" + poc3Repo, ""}, // owner must match exactly
		{"GET", "/repos/yeahOkLu23/other", ""},
		{"GET", "/repos/yeahOkLu23/" + poc4A + "/branches", ""},
		{"GET", "/repos/yeahOkLu23/" + poc4A + "?per_page=1", ""},
		{"GET", "/repos/yeahOkLu23/repops-e2e-poc4-aaa%31", ""},
		{"GET", "/repositories/abc", ""},
		{"GET", "/user/repos", ""},
		{"DELETE", "/user", ""},
		{"PUT", "/repos/yeahOkLu23/" + poc4A, ""},
		{"POST", "/repos/yeahOkLu23/" + poc4A + "/forks", ""},
		{"DELETE", "/repos/yeahOkLu23/" + poc4A, `{"x":1}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{"name":"evil"}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{"name":"` + poc3Repo + `"}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{"visibility":"internal"}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{"visibility":"public","archived":false}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{"description":"x"}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{"archived":"yes"}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{}`},
		{"PATCH", "/repos/yeahOkLu23/" + poc4A, `{"archived":true}{"name":"x"}`},
		{"POST", "/user/repos", `{"name":"` + poc4A + `","private":false}`},
		{"POST", "/user/repos", `{"name":"` + poc4A + `"}`},
		{"POST", "/user/repos", `{"name":"` + poc4A + `","private":true,"auto_init":true}`},
		{"POST", "/user/repos", `{"name":"` + poc3Repo + `","private":true}`},
		{"POST", "/user/repos", `{"name":"` + poc4A + `","private":true,"homepage":"x"}`},
		{"POST", "/orgs/x/repos", `{"name":"` + poc4A + `","private":true}`},
		{"POST", "/graphql", `{}`},
	}
	for _, c := range bad {
		if err := checkAPIRequest(c.m, p(c.path), []byte(c.body)); err == nil {
			t.Errorf("%s %s %s: must be refused", c.m, c.path, c.body)
		}
	}
}

func TestAllowlist_TransportBlocksBeforeConnecting(t *testing.T) {
	h := newHarness(t)
	tok := NewSecret(h.f.token(expectedLogin, "repo, delete_repo"))
	h.app.GH.approve(tok)
	ctx := context.Background()
	// Endpoint not allowed even with an approved token.
	if _, err := h.app.GH.do(ctx, tok, http.MethodDelete, "/repos/octocat/Spoon-Knife", nil); !errors.Is(err, errBlocked) {
		t.Fatalf("got %v", err)
	}
	if _, err := h.app.GH.do(ctx, tok, http.MethodPatch, repoPath(poc4A), map[string]any{"name": "evil"}); !errors.Is(err, errBlocked) {
		t.Fatalf("got %v", err)
	}
	// Other hosts and OAuth paths.
	for _, u := range []string{"https://example.com/x", h.f.auth.URL + "/login/device", h.f.auth.URL + pathDeviceCode + "?x=1"} {
		req, _ := http.NewRequest(http.MethodPost, u, nil)
		if _, err := h.app.GH.HTTP.Do(req); !errors.Is(err, errBlocked) {
			t.Fatalf("%s: got %v", u, err)
		}
	}
	if n := len(h.f.requests()); n != 0 {
		t.Fatalf("nothing may reach the fake, got %v", h.f.requests())
	}
}

// ---------- rename, redirects (TQ-1, BR-17, ADR-0005 item 3) ----------

func TestRename_OldNameRedirectsAreNotFollowed(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo, delete_repo")
	if code := h.run("create", poc4A); code != exitOK {
		t.Fatalf("create: %d\n%s", code, h.dump())
	}
	id := h.f.repos[poc4A].id
	if code := h.run("rename", poc4A, poc4B); code != exitOK {
		t.Fatalf("rename: %d\n%s", code, h.dump())
	}
	h.mustContain("Renamed.", "id "+strconv.FormatInt(id, 10))

	// GET old name: 301, revalidation mismatch, redirect not followed.
	before := len(h.f.requests())
	if code := h.run("state", poc4A, "-id", strconv.FormatInt(id, 10)); code != exitOK {
		t.Fatalf("state old: %d\n%s", code, h.dump())
	}
	h.mustContain("HTTP status: 301", "Revalidation (ADR-0005 item 4): mismatch", "/repositories/"+strconv.FormatInt(id, 10),
		"HTTP status: 200", "BR-20 delete-state classification: not applied")
	reqs := h.f.requests()[before:]
	if fmt.Sprint(reqs) != fmt.Sprintf("[GET /user GET /repos/%s/%s GET /repositories/%d]", expectedLogin, poc4A, id) {
		t.Fatalf("unexpected requests %v", reqs)
	}

	// PATCH to the old name without revalidation: 307, not re-sent.
	before = len(h.f.requests())
	if code := h.run("visibility", poc4A, "private", "-no-revalidate"); code != exitFailure {
		t.Fatalf("visibility old: %d\n%s", code, h.dump())
	}
	h.mustContain("HTTP status: 307", "changed since preview", "NOT re-sent")
	if got := h.f.requests()[before:]; fmt.Sprint(got) != "[GET /user PATCH /repos/"+expectedLogin+"/"+poc4A+"]" {
		t.Fatalf("redirect must not be followed: %v", got)
	}

	// DELETE to the old name without revalidation: 307, repository kept.
	before = len(h.f.requests())
	if code := h.run("delete", poc4A, "-no-revalidate"); code != exitFailure {
		t.Fatalf("delete old: %d\n%s", code, h.dump())
	}
	h.mustContain("HTTP status: 307", "NOT re-sent")
	if got := h.f.requests()[before:]; fmt.Sprint(got) != "[GET /user DELETE /repos/"+expectedLogin+"/"+poc4A+"]" {
		t.Fatalf("redirect must not be followed: %v", got)
	}
	if h.f.repos[poc4B] == nil {
		t.Fatal("the renamed repository must still exist")
	}

	// With revalidation (product path): the 301 stops the write; no DELETE.
	before = len(h.f.requests())
	if code := h.run("delete", poc4A); code != exitFailure {
		t.Fatalf("delete old with revalidation: %d", code)
	}
	h.mustContain("Revalidation result: mismatch", "Write request NOT sent")
	if h.f.count("DELETE") != 1 {
		t.Fatalf("the revalidated delete must not send DELETE: %v", h.f.requests()[before:])
	}
}

func TestRedirect_ToOtherHostIsNotFollowedAndCarriesNoAuth(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo")
	h.f.addRepo(poc4A, true)
	h.f.oldNames[poc4B] = h.f.repos[poc4A].id
	// Point the redirect at a different host (the auth server) to prove no
	// second request is made even when the Location is elsewhere.
	h.f.api.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == repoPath(poc4B) {
			h.f.mu.Lock()
			h.f.reqs = append(h.f.reqs, r.Method+" "+r.URL.Path)
			h.f.mu.Unlock()
			http.Redirect(w, r, h.f.auth.URL+"/steal", http.StatusTemporaryRedirect)
			return
		}
		h.f.serveAPI(w, r)
	})
	if code := h.run("archive", poc4B, "-no-revalidate"); code != exitFailure {
		t.Fatalf("exit %d\n%s", code, h.dump())
	}
	if h.f.count("AUTH") != 0 {
		t.Fatalf("redirect was followed: %v", h.f.requests())
	}
	h.mustContain("HTTP status: 307", "/steal")
}

// ---------- archived (BR-Q2, BR-13) ----------

func TestArchived_VisibilityRefusalReportedThenDelete(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo, delete_repo")
	r := h.f.addRepo(poc3Repo, true)
	if code := h.run("archive", poc3Repo); code != exitOK || !r.archived {
		t.Fatalf("archive: %d\n%s", code, h.dump())
	}
	h.mustContain(`WRITE: PATCH /repos/yeahOkLu23/`+poc3Repo+` {"archived": true}`, "archived true")
	if code := h.run("archive", poc3Repo); code != exitOK || h.f.count("PATCH") != 1 {
		t.Fatalf("second archive must not send a PATCH: %d %v", code, h.f.requests())
	}
	// Assumed GitHub behavior in the fake: 403 read-only. Phase B confirms.
	if code := h.run("visibility", poc3Repo, "public"); code != exitFailure {
		t.Fatalf("visibility: %d\n%s", code, h.dump())
	}
	h.mustContain("BR-07", "ARCHIVED", "HTTP status: 403", "Mapped to: forbidden",
		`GitHub message: "Repository was archived so is read-only."`, "documentation_url:")
	if !r.private {
		t.Fatal("repository must remain private")
	}
	if code := h.run("delete", poc3Repo); code != exitOK {
		t.Fatalf("delete archived: %d\n%s", code, h.dump())
	}
	h.mustContain("HTTP status: 204", "GET by name: HTTP 404", "GET by id: HTTP 404", "Deleted-state classification: applied")
}

func TestVisibility_SkipsAndWarnings(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo")
	r := h.f.addRepo(poc4A, true)
	if code := h.run("visibility", poc4A, "private"); code != exitOK {
		t.Fatalf("%d", code)
	}
	h.mustContain("BR-06", "Pages", "Skipped (BR-13): already private", "Request NOT sent")
	if h.f.count("PATCH") != 0 {
		t.Fatal("no PATCH for an already-private repository")
	}
	if code := h.run("visibility", poc4A, "public"); code != exitOK || r.private {
		t.Fatalf("%d\n%s", code, h.dump())
	}
	h.mustContain("BR-07", "HTTP status: 200", "visibility public")
	r.fork = true
	if code := h.run("visibility", poc4A, "private"); code != exitOK || h.f.count("PATCH") != 1 {
		t.Fatalf("fork must be skipped: %d %v", code, h.f.requests())
	}
	h.mustContain("fork: visibility cannot be changed")
}

// ---------- delete and BR-20 ----------

func TestDelete_RequiresDeleteRepoScope(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo")
	h.f.addRepo(poc4A, true)
	if code := h.run("delete", poc4A); code != exitFailure {
		t.Fatalf("%d", code)
	}
	h.mustContain("lacks the delete_repo scope")
	if h.f.count("DELETE") != 0 || h.f.count("GET /repos") != 0 {
		t.Fatalf("nothing but the guard may be sent: %v", h.f.requests())
	}
}

func TestDelete_AmbiguousResolvedByStateCheck(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo, delete_repo")
	h.f.addRepo(poc4A, true)
	h.f.hangOnDelete = 1500 * time.Millisecond
	h.app.GH.HTTP.Timeout = 300 * time.Millisecond
	if code := h.run("delete", poc4A); code != exitOK {
		t.Fatalf("%d\n%s", code, h.dump())
	}
	h.mustContain("SENT, NO RESPONSE", "BR-20 state check", "BR-20 outcome: succeeded")
	if h.f.count("DELETE") != 1 {
		t.Fatal("DELETE must be sent exactly once (no retry, FR-35)")
	}
}

func TestDelete_AmbiguousAndStateUnknown(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo, delete_repo")
	h.f.addRepo(poc4A, true)
	h.f.hangOnDelete = 1500 * time.Millisecond
	h.f.failGetsAfter = true
	h.app.GH.HTTP.Timeout = 300 * time.Millisecond
	if code := h.run("delete", poc4A); code != exitFailure {
		t.Fatalf("%d\n%s", code, h.dump())
	}
	h.mustContain("BR-20 outcome: unknown, verify on GitHub")
	if h.f.count("DELETE") != 1 {
		t.Fatal("DELETE must be sent exactly once")
	}
}

func TestDeleteState_Classification(t *testing.T) {
	r := func(s int) APIResult { return APIResult{Status: s} }
	ptr := func(a APIResult) *APIResult { return &a }
	cases := []struct {
		name string
		by   APIResult
		nerr error
		byID *APIResult
		ierr error
		want State
	}{
		{"404 and id 404", r(404), nil, ptr(r(404)), nil, StateApplied},
		{"404, id unchecked", r(404), nil, nil, nil, StateApplied},
		{"200 still there", r(200), nil, nil, nil, StateNotApplied},
		{"301 renamed", r(301), nil, nil, nil, StateNotApplied},
		{"404 but id 200", r(404), nil, ptr(r(200)), nil, StateNotApplied},
		{"network", APIResult{}, errors.New("timeout"), nil, nil, StateUnknown},
		{"500", r(500), nil, nil, nil, StateUnknown},
		{"401", r(401), nil, nil, nil, StateUnknown},
		{"403", r(403), nil, nil, nil, StateUnknown},
		{"404 and id 502", r(404), nil, ptr(r(502)), nil, StateUnknown},
		{"404 and id error", r(404), nil, ptr(APIResult{}), errors.New("x"), StateUnknown},
	}
	for _, c := range cases {
		if got, _ := deleteState(c.by, c.nerr, c.byID, c.ierr); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

// ---------- status mapping (ADR-0005 item 8) and revalidation ----------

func TestClassify(t *testing.T) {
	cases := []struct {
		r    APIResult
		want Kind
	}{
		{APIResult{Status: 200}, KindOK}, {APIResult{Status: 201}, KindOK}, {APIResult{Status: 204}, KindOK},
		{APIResult{Status: 301}, KindRedirected}, {APIResult{Status: 302}, KindRedirected},
		{APIResult{Status: 307}, KindRedirected}, {APIResult{Status: 308}, KindRedirected},
		{APIResult{Status: 401}, KindCredentialRejected},
		{APIResult{Status: 403, RateRemain: "0"}, KindRateLimited},
		{APIResult{Status: 403, RetryAfter: "60"}, KindRateLimited},
		{APIResult{Status: 403, Message: "You have exceeded a secondary rate limit"}, KindRateLimited},
		{APIResult{Status: 429}, KindRateLimited},
		{APIResult{Status: 403, RateRemain: "4999", Message: "Repository was archived so is read-only."}, KindForbidden},
		{APIResult{Status: 404}, KindNotFound}, {APIResult{Status: 422}, KindUnprocessable},
		{APIResult{Status: 500}, KindServerError}, {APIResult{Status: 502}, KindServerError},
		{APIResult{Status: 409}, KindOther}, {APIResult{Status: 304}, KindOther},
	}
	for _, c := range cases {
		if got := classify(c.r); got != c.want {
			t.Errorf("%+v: got %s, want %s", c.r, got, c.want)
		}
	}
}

func TestRevalidate_FailClosed(t *testing.T) {
	ok := &RepoInfo{ID: 7, FullName: expectedLogin + "/" + poc4A}
	ok.Owner.Login = expectedLogin
	other := &RepoInfo{ID: 7, FullName: expectedLogin + "/" + poc4B}
	other.Owner.Login = expectedLogin
	cases := []struct {
		r    APIResult
		err  error
		id   int64
		want Reval
	}{
		{APIResult{Status: 200, Repo: ok}, nil, 0, RevalMatch},
		{APIResult{Status: 200, Repo: ok}, nil, 7, RevalMatch},
		{APIResult{Status: 200, Repo: ok}, nil, 8, RevalMismatch},
		{APIResult{Status: 200, Repo: other}, nil, 0, RevalMismatch},
		{APIResult{Status: 200}, nil, 0, RevalError},
		{APIResult{Status: 301}, nil, 0, RevalMismatch},
		{APIResult{Status: 404}, nil, 0, RevalMismatch},
		{APIResult{Status: 401}, nil, 0, RevalStop},
		{APIResult{Status: 429}, nil, 0, RevalStop},
		{APIResult{Status: 500}, nil, 0, RevalError},
		{APIResult{Status: 403}, nil, 0, RevalError},
		{APIResult{}, errors.New("timeout"), 0, RevalError},
	}
	for i, c := range cases {
		if got, _ := revalidate(c.r, c.err, poc4A, c.id); got != c.want {
			t.Errorf("case %d: got %s, want %s", i, got, c.want)
		}
	}
}

func TestRateLimit_ReportedNotWaited(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo")
	h.f.addRepo(poc4A, true)
	h.f.rateLimitRepos = true
	start := time.Now()
	if code := h.run("archive", poc4A); code != exitFailure {
		t.Fatalf("%d", code)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("must not wait for the reset")
	}
	h.mustContain("Mapped to: rate limited", "x-ratelimit-reset: 1900000000", "never waited on", "Revalidation result: error, batch stop", "Write request NOT sent")
	if h.f.count("PATCH") != 0 {
		t.Fatal("no PATCH after a rate-limited revalidation")
	}
}

func TestServerTextIsSanitized(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo")
	r := h.f.addRepo(poc4A, true)
	r.archived = true
	h.f.archivedMessage = "read-only\x1b[2J" + string(rune(0x202e)) + "gnp.exe\r\nFAKE"
	h.run("visibility", poc4A, "public")
	o := h.output()
	if strings.ContainsAny(o, "\x1b\r"+string(rune(0x202e))) {
		t.Fatalf("control characters leaked: %q", o)
	}
	h.mustContain(`\x1b[2J`, `\u202e`)
}

// ---------- create, login ----------

func TestCreate_PrivateEmptyAndPrecheck(t *testing.T) {
	h := newHarness(t)
	h.login(expectedLogin, "repo")
	if code := h.run("create", poc4A); code != exitOK {
		t.Fatalf("%d\n%s", code, h.dump())
	}
	r := h.f.repos[poc4A]
	if r == nil || !r.private {
		t.Fatal("repository must be created private")
	}
	h.mustContain("HTTP status: 201", "Created yeahOkLu23/"+poc4A)
	if code := h.run("create", poc4A); code != exitFailure || h.f.count("POST") != 1 {
		t.Fatalf("existing name must be refused before POST: %d %v", code, h.f.requests())
	}
}

func TestLogin_GuardApprovesAndStores(t *testing.T) {
	h := newHarness(t)
	if code := h.run("login"); code != exitOK {
		t.Fatalf("%d\n%s", code, h.dump())
	}
	h.mustContain("Logged in as yeahOkLu23", "[repo]")
	if h.store.cred == nil {
		t.Fatal("credential not stored")
	}
	h.f.addRepo(poc4A, true)
	if code := h.run("upgrade"); code != exitOK {
		t.Fatalf("%d\n%s", code, h.dump())
	}
	h.mustContain("After upgrade: Granted scopes (X-OAuth-Scopes): [delete_repo, repo]")
	if code := h.run("delete", poc4A); code != exitOK {
		t.Fatalf("delete after upgrade: %d\n%s", code, h.dump())
	}
}

func TestLogin_WrongAccountStoresNothing(t *testing.T) {
	h := newHarness(t)
	h.f.deviceLogin = "other-personal-account"
	if code := h.run("login"); code != exitFailure {
		t.Fatalf("%d", code)
	}
	if h.store.cred != nil {
		t.Fatal("nothing may be stored")
	}
	h.mustContain("ACCOUNT GUARD FAILED", "Nothing was stored")
}

func TestSecretNeverFormats(t *testing.T) {
	s := NewSecret(randTok("gho_"))
	for _, out := range []string{fmt.Sprint(s), fmt.Sprintf("%v %s %q %+v %#v", s, s, s, s, s), s.String()} {
		if strings.Contains(out, s.Reveal()) {
			t.Fatal("secret formatted")
		}
	}
}

func TestUsage(t *testing.T) {
	h := newHarness(t)
	for _, a := range [][]string{{}, {"nope"}, {"state"}, {"delete", poc4A, "-id"}, {"delete", poc4A, "-id", "x"},
		{"delete", poc4A, "-force"}, {"sizecheck", "a/b", "-timeout", "-1s"}, {"rename", poc4A}} {
		if code := h.run(a...); code != exitUsage {
			t.Errorf("%v: exit %d", a, code)
		}
	}
	if len(h.f.requests()) != 0 {
		t.Fatal("usage errors must not send requests")
	}
}
