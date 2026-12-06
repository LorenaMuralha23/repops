package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testRepo = "repops-e2e-poc3-abc123"

func repoRel() string { return expectedLogin + "/" + testRepo + ".git" }

// QA-A22: every token-using command runs the guard before any git process;
// a wrong account deletes the stored token and nothing reaches git.
func TestCLI_GuardRunsBeforeGit(t *testing.T) {
	for _, args := range [][]string{
		{"seed", testRepo}, {"advance", testRepo}, {"copy", testRepo, "DEST"}, {"verify", testRepo, "DEST"},
	} {
		t.Run(args[0], func(t *testing.T) {
			h := newCLI(t, "owner-personal")
			for i, a := range args {
				if a == "DEST" {
					args[i] = t.TempDir()
				}
			}
			before := len(h.g.requests())
			if code := h.run(args...); code != exitFailure {
				t.Fatalf("exit %d", code)
			}
			if h.gitRuns != 0 || len(h.g.requests()) != before {
				t.Errorf("git ran (%d) or the git server was contacted after a guard failure", h.gitRuns)
			}
			if h.store.c != nil {
				t.Error("stored token not deleted")
			}
			if !strings.Contains(h.err.String(), "ACCOUNT GUARD FAILED") || !strings.Contains(h.err.String(), "No git command was run") {
				t.Errorf("stderr = %s", h.err.String())
			}
			h.assertNoSecrets(t)
		})
	}
}

func TestCLI_RefusesOtherRepoNamesWithoutNetwork(t *testing.T) {
	h := newCLI(t, expectedLogin)
	for _, name := range []string{"repops", "repops-e2e-poc3-", "repops-e2e-poc3-ABC", "other/repops-e2e-poc3-abc", "repops-e2e-poc3-abc/../x"} {
		if code := h.run("copy", name, t.TempDir()); code != exitUsage {
			t.Errorf("%q: exit %d", name, code)
		}
	}
	if h.api.calls != 0 || h.gitRuns != 0 {
		t.Errorf("network used: api %d, git %d", h.api.calls, h.gitRuns)
	}
}

func TestCLI_NotLoggedIn(t *testing.T) {
	h := newCLI(t, expectedLogin)
	h.store.c = nil
	if code := h.run("copy", testRepo, t.TempDir()); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if h.gitRuns != 0 || !strings.Contains(h.err.String(), `Run "login" first`) {
		t.Errorf("git runs %d, stderr %s", h.gitRuns, h.err.String())
	}
}

// Full phase-B flow, locally: seed → copy → verify → advance → verify (mismatch) → leakcheck.
func TestCLI_SeedCopyVerifyAdvance(t *testing.T) {
	h := newCLI(t, expectedLogin)
	c := h.g.copier(t, h.g.token, "bearer")
	newBareRepo(t, c, h.g.root, repoRel())

	if code := h.run("seed", testRepo); code != exitOK {
		t.Fatalf("seed exit %d: %s", code, h.err.String())
	}
	if code := h.run("seed", testRepo); code != exitFailure || !strings.Contains(h.err.String(), "refusing to seed") {
		t.Errorf("second seed: exit %d, %s", code, h.err.String())
	}
	dest := t.TempDir()
	h.out.Reset()
	if code := h.run("copy", testRepo, dest); code != exitOK {
		t.Fatalf("copy exit %d: %s", code, h.err.String())
	}
	out := h.out.String()
	for _, s := range []string{"Account guard passed (" + expectedLogin + ")", "git version", "Copy OK:",
		"Verified refs: 5 (branches 3, tags 2;", "refs/tags/v1.0", "git clone \""} {
		if !strings.Contains(out, s) {
			t.Errorf("copy output missing %q:\n%s", s, out)
		}
	}
	copyPath := filepath.Join(dest, testRepo)
	h.out.Reset()
	if code := h.run("verify", testRepo, copyPath); code != exitOK || !strings.Contains(h.out.String(), "MATCH") {
		t.Errorf("verify: exit %d %s", code, h.out.String())
	}
	if code := h.run("advance", testRepo); code != exitOK {
		t.Fatalf("advance exit %d: %s", code, h.err.String())
	}
	h.out.Reset()
	if code := h.run("verify", testRepo, copyPath); code != exitFailure ||
		!strings.Contains(h.out.String(), "MISMATCH") || !strings.Contains(h.out.String(), "different commit: refs/heads/feature-a") {
		t.Errorf("verify after advance: exit %d %s", code, h.out.String())
	}
	// Bearer and Basic both work for copy.
	h.out.Reset()
	if code := h.run("copy", "-auth", "basic", testRepo, t.TempDir()); code != exitOK {
		t.Errorf("copy -auth basic: exit %d %s", code, h.err.String())
	}
	// leakcheck over the copy: 0; over a planted file: > 0.
	h.out.Reset()
	if code := h.run("leakcheck", copyPath); code != exitOK || !strings.Contains(h.out.String(), "matches: 0") {
		t.Errorf("leakcheck copy: exit %d %s", code, h.out.String())
	}
	planted := filepath.Join(t.TempDir(), "planted.txt")
	_ = os.WriteFile(planted, []byte("Authorization: "+secretForms(h.g.token)[1]), 0o600)
	h.out.Reset()
	if code := h.run("leakcheck", planted); code != exitFailure || !strings.Contains(h.out.String(), "planted.txt contains 1") {
		t.Errorf("leakcheck planted: exit %d %s", code, h.out.String())
	}
	h.assertNoSecrets(t)
}

func TestCLI_CredentialRejectedMessage(t *testing.T) {
	h := newCLI(t, expectedLogin)
	c := h.g.copier(t, h.g.token, "bearer")
	newBareRepo(t, c, h.g.root, repoRel())
	h.g.token = randTok("gho_") // server now expects a different token
	if code := h.run("copy", testRepo, t.TempDir()); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "credential rejected") || !strings.Contains(h.err.String(), "BR-18") {
		t.Errorf("stderr = %s", h.err.String())
	}
	h.assertNoSecrets(t)
}

func TestCLI_Gitcheck(t *testing.T) {
	h := newCLI(t, expectedLogin)
	if code := h.run("gitcheck"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	out := h.out.String()
	if !strings.Contains(out, "(minimum 2.32): OK") || !strings.Contains(out, "http.followredirects=false") {
		t.Errorf("output:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "global") || strings.HasPrefix(l, "system") {
			t.Errorf("non-command config visible: %s", l)
		}
	}
	if strings.Contains(strings.ToLower(out), "extraheader") {
		t.Error("gitcheck shows an auth header")
	}
}

func TestCLI_Sizecheck(t *testing.T) {
	h := newCLI(t, expectedLogin)
	h.g.reqAuth = false
	seededRepo(t, h.g, "octo/spoon.git")
	h.api.calls = 0
	seedReqs := len(h.g.requests())
	if code := h.run("sizecheck", "octo/spoon"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	out := h.out.String()
	if !strings.Contains(out, "--mirror") || !strings.Contains(out, "pull 1") || !strings.Contains(out, "--bare") || !strings.Contains(out, "pull 0") {
		t.Errorf("output:\n%s", out)
	}
	if h.api.calls != 0 {
		t.Error("sizecheck called the API (it is anonymous)")
	}
	for _, r := range h.g.requests()[seedReqs:] {
		if r.authPresent {
			t.Error("sizecheck sent an Authorization header")
		}
	}
}

func TestCLI_Usage(t *testing.T) {
	h := newCLI(t, expectedLogin)
	for _, a := range [][]string{{}, {"copy", testRepo}, {"nope"}, {"copy", "-auth", "digest", testRepo, "x"}, {"leakcheck"}} {
		if code := h.run(a...); code != exitUsage {
			t.Errorf("%v: exit %d", a, code)
		}
	}
}

// Phase B: github.com rejects Bearer for git over HTTPS, so Basic is the default.
func TestDefaultAuthIsBasic(t *testing.T) {
	tok := NewSecret(randTok("gho_"))
	for _, scheme := range []string{"", "basic", "anything-else"} {
		if h := authHeader(tok, scheme); !strings.HasPrefix(h, "Authorization: Basic ") {
			t.Errorf("scheme %q does not produce Basic", scheme)
		}
	}
	if h := authHeader(tok, "bearer"); !strings.HasPrefix(h, "Authorization: Bearer ") {
		t.Error("explicit bearer (negative test) not available")
	}
	h := newCLI(t, expectedLogin)
	var headers []string
	h.app.tune = func(c *Copier) {
		c.scopeBase = h.g.URL() + "/"
		c.caFile = h.g.caFile
		for _, kv := range c.configs(true) {
			if strings.HasSuffix(kv.key, ".extraHeader") {
				headers = append(headers, strings.SplitN(kv.value, " ", 3)[1])
			}
		}
	}
	newBareRepo(t, h.g.copier(t, h.g.token, "basic"), h.g.root, repoRel())
	if code := h.run("seed", testRepo); code != exitOK {
		t.Fatalf("seed exit %d: %s", code, h.err.String())
	}
	if len(headers) == 0 || headers[0] != "Basic" {
		t.Errorf("default CLI header form = %v, want Basic", headers)
	}
	if !strings.Contains(h.out.String(), "Auth header form: basic") {
		t.Errorf("output: %s", h.out.String())
	}
}

// Phase B ergonomics: -auth is accepted in any position after the command.
func TestAuthFlagPosition(t *testing.T) {
	h := newCLI(t, expectedLogin)
	newBareRepo(t, h.g.copier(t, h.g.token, "basic"), h.g.root, repoRel())
	if code := h.run("seed", testRepo, "-auth", "basic"); code != exitOK {
		t.Fatalf("trailing -auth: exit %d: %s", code, h.err.String())
	}
	dest := t.TempDir()
	if code := h.run("copy", testRepo, "-auth", "bearer", dest); code != exitOK || !strings.Contains(h.out.String(), "Auth header form: bearer") {
		t.Errorf("middle -auth bearer: exit %d", code)
	}
	for _, a := range [][]string{{"copy", testRepo, dest, "-auth"}, {"copy", testRepo, dest, "-auth", "digest"}} {
		if code := h.run(a...); code != exitUsage {
			t.Errorf("%v: exit %d", a, code)
		}
	}
}

// Mirrors the live phase-B result: a server that only accepts Basic (as
// github.com did) rejects Bearer as CredentialRejected, without a prompt.
func TestBearerRejectedByBasicOnlyServer(t *testing.T) {
	h := newCLI(t, expectedLogin)
	h.g.basicOnly = true
	newBareRepo(t, h.g.copier(t, h.g.token, "basic"), h.g.root, repoRel())
	if code := h.run("seed", testRepo, "-auth", "bearer"); code != exitFailure {
		t.Fatalf("bearer seed: exit %d", code)
	}
	if e := h.err.String(); !strings.Contains(e, "credential rejected") || !strings.Contains(e, "terminal prompts disabled") {
		t.Errorf("stderr = %s", e)
	}
	h.err.Reset()
	if code := h.run("seed", testRepo); code != exitOK {
		t.Fatalf("default (basic) seed: exit %d: %s", code, h.err.String())
	}
	h.assertNoSecrets(t)
}
