package main

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestCountRefs(t *testing.T) {
	lsRemote := "a1\tHEAD\na2\trefs/heads/main\na3\trefs/heads/dev\na4\trefs/tags/v1\na5\trefs/tags/v1^{}\n" +
		"a6\trefs/pull/1/head\na7\trefs/pull/1/merge\na8\trefs/pull/2/head\na9\trefs/notes/x\r\n"
	got := countRefs(lsRemote)
	if got != (refCounts{Heads: 2, Tags: 1, Pull: 3, Other: 1}) {
		t.Fatalf("ls-remote: %+v", got)
	}
	if got := countRefs("refs/heads/main\nrefs/tags/v1\nrefs/pull/9/head\n"); got != (refCounts{1, 1, 1, 0}) {
		t.Fatalf("for-each-ref: %+v", got)
	}
}

func TestSizecheck_InvalidName(t *testing.T) {
	h := newHarness(t)
	for _, r := range []string{"noslash", "a/b/c", "-x/y", "a/..", "https://github.com/a/b"} {
		if code := h.run("sizecheck", r); code != exitUsage {
			t.Errorf("%s: exit %d", r, code)
		}
	}
}

// A server that never answers: each step must stop at its timeout, kill the
// git process tree and remove the temp copies (the PoC-3 sizecheck had to be
// interrupted by hand).
func TestSizecheck_TimeoutKillsGit(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	block := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(block); srv.Close() })
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)
	h.app.Git, h.app.BaseEnv = git, os.Environ()
	h.app.remoteBase, h.app.caFile = srv.URL+"/", ca
	before, _ := filepath.Glob(filepath.Join(os.TempDir(), "repops-poc4-size-*"))
	start := time.Now()
	code := h.run("sizecheck", "octocat/Spoon-Knife", "-timeout", "2s")
	if code != exitFailure {
		t.Fatalf("exit %d\n%s", code, h.dump())
	}
	if el := time.Since(start); el > 30*time.Second {
		t.Fatalf("took %s", el)
	}
	h.mustContain("Step: git ls-remote", "TIMED OUT after", "temporary copies removed")
	after, _ := filepath.Glob(filepath.Join(os.TempDir(), "repops-poc4-size-*"))
	if len(after) > len(before) {
		t.Fatalf("temp folder left behind: %v", after)
	}
}

func TestSizecheck_InterruptReturnsCancelled(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	block := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(block); srv.Close() })
	ca := filepath.Join(t.TempDir(), "ca.pem")
	_ = os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600)
	h := newHarness(t)
	h.app.Git, h.app.BaseEnv = git, os.Environ()
	h.app.remoteBase, h.app.caFile = srv.URL+"/", ca
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	h.out.Reset()
	h.err.Reset()
	code := h.app.Run(ctx, []string{"sizecheck", "octocat/Spoon-Knife"})
	if code != exitCancelled {
		t.Fatalf("exit %d\n%s", code, h.output())
	}
	h.mustContain("INTERRUPTED after")
}
