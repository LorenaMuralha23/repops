package copier_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
)

// requireGit fails (never skips) when git or its HTTP backend is missing, with
// a message that names what is missing (plan §9.3, A-7).
func requireGit(t testing.TB) string {
	t.Helper()
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git is missing from PATH: %v", err)
	}
	return g
}

// redirectTemp points the temporary location at a folder of this test and, when
// the test ends, fails if a "repops-git-*" isolation folder is still in it
// (QA-S4-1: the real state of the file system, not only the runner's report).
// It must be called before anything else registers a cleanup that still needs
// the folder, so it runs last.
func redirectTemp(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "repops-test-tmp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	t.Setenv("TMPDIR", dir)
	t.Cleanup(func() {
		left, _ := filepath.Glob(filepath.Join(dir, "repops-git-*"))
		for _, l := range left {
			t.Errorf("isolation folder left in the temporary location: %s", filepath.Base(l))
		}
		_ = os.RemoveAll(dir)
	})
	return dir
}

// noProxy keeps loopback traffic away from any proxy (QA-P5-14). The tests
// that use it are not parallel.
func noProxy(t *testing.T) {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(k, "")
	}
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("no_proxy", "127.0.0.1,localhost")
}

// cleanGitEnv is the environment of the test's own plain git (seeding the
// server's repositories and the controls): no inherited GIT_* variable, an
// empty global configuration.
func cleanGitEnv(t testing.TB, extra ...string) []string {
	t.Helper()
	home := t.TempDir()
	global := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(global, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(k), "GIT_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "HOME="+home, "USERPROFILE="+home, "GIT_CONFIG_GLOBAL="+global, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
	return append(env, extra...)
}

// plainGit runs git outside the copier, on the test machine only.
func plainGit(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(requireGit(t), args...)
	cmd.Dir = dir
	cmd.Env = cleanGitEnv(t)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, errb.String())
	}
	return strings.TrimSpace(out.String())
}

// seedAlpha creates <root>/alpha.git with branches main and feature/x, a
// lightweight tag v0 and an annotated tag v1.
func seedAlpha(t testing.TB, root string) {
	t.Helper()
	work := t.TempDir()
	plainGit(t, work, "init", "--quiet", "-b", "main")
	for i, f := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(work, f), []byte("content "+f), 0o600); err != nil {
			t.Fatal(err)
		}
		plainGit(t, work, "add", f)
		plainGit(t, work, "commit", "--quiet", "-m", "commit "+f)
		if i == 0 {
			plainGit(t, work, "tag", "v0")
			plainGit(t, work, "branch", "feature/x")
		}
	}
	plainGit(t, work, "tag", "-a", "v1", "-m", "annotated")
	plainGit(t, root, "clone", "--quiet", "--bare", work, "alpha.git")
}

// seedEmpty creates <root>/epsilon.git, a repository with no reference.
func seedEmpty(t testing.TB, root string) {
	t.Helper()
	plainGit(t, root, "init", "--quiet", "--bare", "epsilon.git")
}

// env is one local server with seeded repositories and a copier pointed at it.
type env struct {
	root string
	srv  *gitcopytest.Server
	c    *gitcopy.Copier
	opts gitcopytest.Options
}

// newEnv starts the server over a fresh root with alpha and epsilon, and builds
// a copier for it. onStart may be nil.
func newEnv(t *testing.T, onStart func(int), cancelDelay time.Duration, modes map[string]gitcopytest.Mode) *env {
	t.Helper()
	requireGit(t)
	redirectTemp(t)
	noProxy(t)
	root := t.TempDir()
	seedAlpha(t, root)
	seedEmpty(t, root)
	srv, err := gitcopytest.NewServer(root, gitcopytest.ServerOptions{Modes: modes})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	o := gitcopytest.Options{ScopeBase: srv.URL() + "/", CAFile: srv.CAFile(), OnStart: onStart,
		CancelDelay: cancelDelay, LowSpeedTime: 120 * time.Second}
	c, err := gitcopytest.New(o)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatalf("CheckGit: %v", err)
	}
	return &env{root: root, srv: srv, c: c, opts: o}
}

// repoURL is the clone URL of a served repository.
func (e *env) repoURL(name string) string { return e.srv.URL() + "/" + name + ".git" }

// run runs git through the copier's runner with the token and the scoped header.
func (e *env) run(ctx context.Context, args ...string) copier.GitOutcome {
	return e.c.RunGit(ctx, copier.GitRun{Args: args, Network: true, Token: e.srv.Token(), Timeout: 2 * time.Minute,
		StdoutCap: 1 << 20})
}

// tokenForms lists every form of the credential that must never appear in a
// file, argument or output: the same forms text.Redact handles (plan §9.4).
func tokenForms(token string) []string {
	var forms []string
	for _, v := range []string{token, "x-access-token:" + token} {
		forms = append(forms, v)
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			forms = append(forms, enc.EncodeToString([]byte(v)))
		}
	}
	forms = append(forms, url.QueryEscape(token), url.PathEscape(token),
		"Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token)))
	return forms
}

// containsForm reports which form of the token appears in data (byte-wise,
// ASCII case-insensitively).
func containsForm(data []byte, token string) (string, bool) {
	low := bytes.ToLower(data)
	for _, f := range tokenForms(token) {
		if bytes.Contains(low, bytes.ToLower([]byte(f))) {
			return f, true
		}
	}
	return "", false
}

// scanDir returns the files under dir that contain a form of the token, and
// the number of files scanned.
func scanDir(t testing.TB, dir, token string) (hits []string, scanned int) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		scanned++
		if f, ok := containsForm(b, token); ok {
			hits = append(hits, p+" ("+f[:min(len(f), 12)]+"...)")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hits, scanned
}

// refMap parses "<oid><sep><ref>" lines of heads and tags, skipping peeled lines.
func refMap(t testing.TB, out string, sep string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		l = strings.TrimSuffix(l, "\r")
		if l == "" {
			continue
		}
		oid, ref, ok := strings.Cut(l, sep)
		if !ok {
			t.Fatalf("bad reference line %q", l)
		}
		if strings.HasSuffix(ref, "^{}") {
			continue
		}
		m[ref] = oid
	}
	return m
}
