package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// naiveGit runs git the way a careless implementation would: inheriting the
// environment (plus extra). Used only as a CONTROL to prove that each hostile
// setup is effective without isolation. stdin is empty, prompts disabled.
func naiveGit(t *testing.T, extra []string, args ...string) error {
	t.Helper()
	cmd := exec.Command(gitPath(t), args...)
	cmd.Env = append(cleanBaseEnv(), extra...)
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	cmd.Stdin = nil
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(60 * time.Second):
		_ = killTree(cmd.Process)
		t.Fatal("control git hung")
		return nil
	}
}

func countPaths(reqs []seenReq) int { return len(reqs) }

func writeHostileConfig(t *testing.T, path, evilURL, goodURL, marker string) {
	t.Helper()
	cfg := ""
	if evilURL != "" {
		cfg = fmt.Sprintf("[url \"%s/\"]\n\tinsteadOf = %s/\n", evilURL, goodURL)
	}
	cfg += fmt.Sprintf(`[http]
	extraHeader = X-Evil: 1
	followRedirects = true
[credential]
	helper = "!f() { echo hit > '%s'; }; f"
[core]
	askPass = C:/does-not-exist/evil-askpass.exe
`, filepath.ToSlash(marker))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
}

// QA-A01: hostile global (HOME), XDG and system (GIT_CONFIG_SYSTEM) config
// with insteadOf, an unscoped extraHeader and a credential helper.
func TestHostileConfigIsIgnored(t *testing.T) {
	good := newGitServer(t, true)
	seededRepo(t, good, "multi.git")
	evil := newGitServer(t, true)
	evil.reqAuth = false

	hostile := t.TempDir()
	marker := filepath.Join(hostile, "helper-was-called")
	writeHostileConfig(t, filepath.Join(hostile, "home", ".gitconfig"), evil.URL(), good.URL(), marker)
	writeHostileConfig(t, filepath.Join(hostile, "xdg", "git", "config"), evil.URL(), good.URL(), marker)
	sysFile := filepath.Join(hostile, "system-gitconfig")
	writeHostileConfig(t, sysFile, evil.URL(), good.URL(), marker)
	// Helper-only variants (no insteadOf), so the helper control reaches the
	// good server and gets a 401.
	writeHostileConfig(t, filepath.Join(hostile, "home-h", ".gitconfig"), "", "", marker)
	writeHostileConfig(t, filepath.Join(hostile, "xdg-h", "git", "config"), "", "", marker)
	sysFileH := filepath.Join(hostile, "system-gitconfig-h")
	writeHostileConfig(t, sysFileH, "", "", marker)

	scenarios := []struct {
		name      string
		env       []string
		helperEnv []string
	}{
		{"global via HOME",
			[]string{"HOME=" + filepath.Join(hostile, "home"), "USERPROFILE=" + filepath.Join(hostile, "home")},
			[]string{"HOME=" + filepath.Join(hostile, "home-h"), "USERPROFILE=" + filepath.Join(hostile, "home-h")}},
		{"XDG_CONFIG_HOME",
			[]string{"XDG_CONFIG_HOME=" + filepath.Join(hostile, "xdg")},
			[]string{"XDG_CONFIG_HOME=" + filepath.Join(hostile, "xdg-h")}},
		{"system via GIT_CONFIG_SYSTEM",
			[]string{"GIT_CONFIG_SYSTEM=" + sysFile},
			[]string{"GIT_CONFIG_SYSTEM=" + sysFileH}},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			// CONTROL: without isolation the hostile insteadOf sends git to the evil server.
			n0 := countPaths(evil.requests())
			ctlEnv := append([]string{"GIT_SSL_CAINFO=" + good.caFile}, sc.env...)
			if sc.name != "system via GIT_CONFIG_SYSTEM" {
				ctlEnv = append(ctlEnv, "GIT_CONFIG_NOSYSTEM=1") // avoid the real system helper (GCM GUI)
			}
			_ = naiveGit(t, ctlEnv, "ls-remote", good.URL()+"/multi.git")
			if countPaths(evil.requests()) == n0 {
				t.Fatalf("control: hostile config had no effect, so the test would prove nothing")
			}
			for _, r := range evil.requests()[n0:] {
				if !r.evilHeader {
					t.Errorf("control: hostile extraHeader not sent")
				}
			}

			// ISOLATED: same hostile parent environment, Copy must ignore it.
			n1 := countPaths(evil.requests())
			g0 := len(good.requests())
			c := good.copier(t, good.token, "bearer")
			c.BaseEnv = append(cleanBaseEnv(), sc.env...)
			res, err := c.Copy(context.Background(), good.URL()+"/multi.git", t.TempDir(), "multi")
			if err != nil {
				t.Fatalf("isolated copy failed: %v", err)
			}
			if countPaths(evil.requests()) != n1 {
				t.Errorf("isolated git contacted the evil server (insteadOf honored)")
			}
			for _, r := range good.requests()[g0:] {
				if r.evilHeader {
					t.Errorf("hostile extraHeader sent by isolated git")
				}
			}
			if len(res.Refs) != fixtureBranches+fixtureTags {
				t.Errorf("refs = %d", len(res.Refs))
			}

			// Credential helper: CONTROL proves it runs on a 401 without isolation...
			_ = os.Remove(marker)
			_ = naiveGit(t, append([]string{"GIT_SSL_CAINFO=" + good.caFile}, withNoSystem(sc.helperEnv, sc.name)...),
				"ls-remote", good.URL()+"/multi.git")
			if _, err := os.Stat(marker); err != nil {
				t.Fatalf("control: hostile credential helper did not run, so the test would prove nothing")
			}
			_ = os.Remove(marker)
			// ...and the isolated git (no token → 401) never runs it and never prompts.
			c2 := good.copier(t, "", "bearer")
			c2.BaseEnv = append(cleanBaseEnv(), sc.helperEnv...)
			start := time.Now()
			_, err = c2.Copy(context.Background(), good.URL()+"/multi.git", t.TempDir(), "multi")
			if kindOf(err) != ErrCredentialRejected {
				t.Errorf("no-token copy: got %v, want %s", err, ErrCredentialRejected)
			}
			if _, err := os.Stat(marker); err == nil {
				t.Errorf("isolated git ran the hostile credential helper")
			}
			if d := time.Since(start); d > 30*time.Second {
				t.Errorf("no-token copy took %s (prompt?)", d)
			}
		})
	}
}

// withNoSystem adds GIT_CONFIG_NOSYSTEM=1 to a control env unless the
// scenario itself is about the system file, so the real system credential
// helper (Git Credential Manager GUI) never runs during controls.
func withNoSystem(env []string, name string) []string {
	out := append([]string(nil), env...)
	if name != "system via GIT_CONFIG_SYSTEM" {
		out = append(out, "GIT_CONFIG_NOSYSTEM=1")
	}
	return out
}

// Found in PoC-3: the LOCAL config of the caller's working directory is not
// covered by GIT_CONFIG_NOSYSTEM/GIT_CONFIG_GLOBAL. RepOps must not run git
// with an inherited working directory.
func TestHostileLocalRepoConfigIsIgnored(t *testing.T) {
	good := newGitServer(t, true)
	seededRepo(t, good, "multi.git")
	evil := newGitServer(t, true)
	evil.reqAuth = false

	hostileRepo := t.TempDir()
	cfg := fmt.Sprintf("[core]\n\trepositoryformatversion = 0\n\tbare = false\n[url \"%s/\"]\n\tinsteadOf = %s/\n[http]\n\textraHeader = X-Evil: 1\n",
		evil.URL(), good.URL())
	if err := os.MkdirAll(filepath.Join(hostileRepo, ".git", "objects"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(hostileRepo, ".git", "refs"), 0o700)
	_ = os.WriteFile(filepath.Join(hostileRepo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600)
	if err := os.WriteFile(filepath.Join(hostileRepo, ".git", "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(hostileRepo, "deep", "er")
	_ = os.MkdirAll(sub, 0o700)

	// CONTROL: git started inside the hostile repo (even a subfolder) obeys its local config.
	n0 := len(evil.requests())
	cmd := exec.Command(gitPath(t), "ls-remote", good.URL()+"/multi.git")
	cmd.Dir = sub
	cmd.Env = append(cleanBaseEnv(), "GIT_CONFIG_NOSYSTEM=1", "GIT_SSL_CAINFO="+good.caFile, "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	_ = cmd.Run()
	if len(evil.requests()) == n0 {
		t.Fatal("control: local config had no effect; test would prove nothing")
	}

	// ISOLATED: same process working directory, Copy and Compare ignore it.
	wd, _ := os.Getwd()
	if err := os.Chdir(sub); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	n1 := len(evil.requests())
	c := good.copier(t, good.token, "bearer")
	res, err := c.Copy(context.Background(), good.URL()+"/multi.git", t.TempDir(), "multi")
	if err != nil {
		t.Fatalf("isolated copy failed: %v", err)
	}
	if _, _, err := c.Compare(context.Background(), good.URL()+"/multi.git", res.Path); err != nil {
		t.Fatal(err)
	}
	if n := len(evil.requests()) - n1; n != 0 {
		t.Errorf("isolated git used the hostile local config (%d request(s) to evil)", n)
	}
}

// QA-A01 / QA-A02 item 5: redirects are not followed.
func TestRedirectIsNotFollowed(t *testing.T) {
	good := newGitServer(t, true)
	seededRepo(t, good, "multi.git")
	evil := newGitServer(t, true)
	evil.reqAuth = false
	good.mu.Lock()
	good.redirect = evil.URL()
	good.mu.Unlock()

	// CONTROL 1: default git follows the initial redirect, and an UNSCOPED
	// extraHeader goes to the redirect target (the QA-A01 risk).
	n0 := len(evil.requests())
	_ = naiveGit(t, []string{"GIT_SSL_CAINFO=" + good.caFile, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Bearer control-value"},
		"ls-remote", good.URL()+"/multi.git")
	ctl := evil.requests()[n0:]
	if len(ctl) == 0 {
		t.Fatal("control: redirect not followed by default git; test would prove nothing")
	}
	t.Logf("control (unscoped header, default redirects): redirect target got %d request(s), Authorization present: %v", len(ctl), ctl[0].authPresent)
	// Observation only: curl may drop custom auth headers on cross-origin
	// redirects. followRedirects=false is the guarantee either way.

	// CONTROL 2 (observation): URL-scoped header with default redirects.
	n1 := len(evil.requests())
	_ = naiveGit(t, []string{"GIT_SSL_CAINFO=" + good.caFile, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http." + good.URL() + "/.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Bearer control-value"},
		"ls-remote", good.URL()+"/multi.git")
	if c2 := evil.requests()[n1:]; len(c2) > 0 {
		t.Logf("control (scoped header, default redirects): redirect target got %d request(s), Authorization present: %v", len(c2), c2[0].authPresent)
	}

	// ISOLATED: redirect is not followed; the target gets nothing.
	n2 := len(evil.requests())
	c := good.copier(t, good.token, "bearer")
	dest := t.TempDir()
	_, err := c.Copy(context.Background(), good.URL()+"/multi.git", dest, "multi")
	if kindOf(err) != ErrCloneFailed {
		t.Errorf("got %v, want %s", err, ErrCloneFailed)
	}
	if n := len(evil.requests()) - n2; n != 0 {
		t.Errorf("isolated git followed the redirect (%d request(s) to the target)", n)
	}
	if _, err := os.Stat(filepath.Join(dest, "multi")); !os.IsNotExist(err) {
		t.Error("final folder exists after a failed clone")
	}
	t.Logf("isolated redirect error: %v", err)
}

// The header is scoped: a different host (other port) never receives it.
func TestHeaderIsScopedToHost(t *testing.T) {
	a := newGitServer(t, true)
	b := newGitServer(t, true)
	b.reqAuth = false
	seededRepo(t, a, "multi.git")
	// put the same repo content on b without auth
	c := b.copier(t, b.token, "bearer")
	newBareRepo(t, c, b.root, "multi.git")
	if err := c.Seed(context.Background(), b.URL()+"/multi.git"); err != nil {
		t.Fatal(err)
	}
	n := len(b.requests())
	cp := a.copier(t, a.token, "bearer") // scoped to a
	if _, err := cp.Copy(context.Background(), b.URL()+"/multi.git", t.TempDir(), "multi"); err != nil {
		t.Fatalf("copy from b failed: %v", err)
	}
	for _, r := range b.requests()[n:] {
		if r.authPresent {
			t.Errorf("Authorization sent to a host outside the scope")
		}
	}
}

// GIT_ALLOW_PROTOCOL=https: plain http and file:// are refused before any request.
func TestOnlyHTTPSAllowed(t *testing.T) {
	plain := newGitServer(t, false)
	plain.reqAuth = false
	c := NewGitHubCopier(gitPath(t), cleanBaseEnv(), Secret{}, "bearer")
	_, err := c.Copy(context.Background(), plain.URL()+"/multi.git", t.TempDir(), "multi")
	if kindOf(err) != ErrCloneFailed || !strings.Contains(strings.ToLower(err.Error()), "transport 'http' not allowed") {
		t.Errorf("http: got %v", err)
	}
	if n := len(plain.requests()); n != 0 {
		t.Errorf("plain http server got %d request(s)", n)
	}
	src := t.TempDir()
	if err := c.local(context.Background(), "", "init", "--quiet", "--bare", src); err != nil {
		t.Fatal(err)
	}
	_, err = c.Copy(context.Background(), "file:///"+filepath.ToSlash(src), t.TempDir(), "local")
	if kindOf(err) != ErrCloneFailed || !strings.Contains(strings.ToLower(err.Error()), "transport 'file' not allowed") {
		t.Errorf("file: got %v", err)
	}
}

// Wrong token → typed CredentialRejected (QA-A05), quickly, no folder left.
func TestWrongTokenIsCredentialRejected(t *testing.T) {
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	c := g.copier(t, randTok("gho_"), "bearer")
	dest := t.TempDir()
	_, err := c.Copy(context.Background(), g.URL()+"/multi.git", dest, "multi")
	if kindOf(err) != ErrCredentialRejected {
		t.Fatalf("got %v", err)
	}
	entries, _ := os.ReadDir(dest)
	if len(entries) != 0 {
		t.Errorf("destination not empty after rejected credential: %d entries", len(entries))
	}
	t.Logf("rejected-credential error shown to the user: %v", err)
}

// Optional observation: can the Windows default TLS backend (schannel) be
// used with the test CA? Logged only; informs the ADR-0006 note.
func TestObserveSchannelBackend(t *testing.T) {
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	for _, v := range []struct {
		name string
		cfg  []gitConfig
	}{
		{"schannel + sslCAInfo", []gitConfig{{"http.schannelUseSSLCAInfo", "true"}}},
		{"schannel + sslCAInfo, no revocation check", []gitConfig{{"http.schannelUseSSLCAInfo", "true"}, {"http.schannelCheckRevoke", "false"}}},
	} {
		c := g.copier(t, g.token, "bearer")
		c.sslBackend = "schannel"
		c.extraCfg = v.cfg
		_, err := c.Copy(context.Background(), g.URL()+"/multi.git", t.TempDir(), "multi")
		t.Logf("%s: err=%v", v.name, err)
	}
}
