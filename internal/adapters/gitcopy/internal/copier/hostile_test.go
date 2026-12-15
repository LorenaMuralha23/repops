package copier_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
)

// Hostile configuration (AC-23, plan §9.5). Each setting runs twice: a CONTROL
// with plain git and the same setup, which proves the setting is effective on
// this machine, then the copier, which must ignore it. The hostile variables
// are set with t.Setenv (process-wide), so none of these tests is parallel.

// decoy is a plain HTTP server that stands for "another host": the target of a
// hostile insteadOf. It records requests and whether the hostile header came.
type decoy struct {
	srv  *httptest.Server
	mu   sync.Mutex
	n    int
	evil bool
}

func newDecoy(t *testing.T) *decoy {
	t.Helper()
	d := &decoy{}
	d.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		d.n++
		if r.Header.Get("X-Evil") != "" {
			d.evil = true
		}
		d.mu.Unlock()
		http.NotFound(w, r)
	}))
	t.Cleanup(d.srv.Close)
	return d
}

func (d *decoy) count() int { d.mu.Lock(); defer d.mu.Unlock(); return d.n }
func (d *decoy) sawEvil() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.evil
}

// controlGit runs plain git, inheriting the (hostile) environment of the test
// process, with only the options that let it reach the local TLS server.
func (e *env) controlGit(t *testing.T, dir string, noAuth bool, extraEnv []string, args ...string) (int, string) {
	t.Helper()
	pre := []string{"-c", "http.sslCAInfo=" + e.opts.CAFile}
	if runtime.GOOS == "windows" {
		pre = append(pre, "-c", "http.sslBackend=schannel", "-c", "http.schannelUseSSLCAInfo=true")
	}
	if !noAuth {
		pre = append(pre, "-c", "http."+e.opts.ScopeBase+".extraHeader=Authorization: Basic "+
			base64.StdEncoding.EncodeToString([]byte("x-access-token:"+e.srv.Token())))
	}
	cmd := exec.Command(requireGit(t), append(pre, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		code := 0
		if err != nil {
			code = -1
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			}
		}
		return code, out.String()
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("control git hung")
		return 0, ""
	}
}

var noPrompt = []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never"}

func slash(p string) string { return filepath.ToSlash(p) }

// hostileConfig is a global or system configuration that redirects the real
// server to the decoy and adds an unscoped header.
func hostileConfig(decoyURL, realURL string) string {
	return fmt.Sprintf("[url \"%s/\"]\n\tinsteadOf = %s/\n[http]\n\textraHeader = X-Evil: 1\n\tfollowRedirects = true\n", decoyURL, realURL)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// requireClean: the copier succeeded against the real server, the decoy saw
// nothing new, and no request carried the hostile header.
func (e *env) requireClean(t *testing.T, d *decoy, before int) {
	t.Helper()
	out := e.run(context.Background(), "ls-remote", "--heads", "--tags", "--", e.repoURL("alpha"))
	if out.ExitCode != 0 || len(refMap(t, string(out.Stdout), "\t")) < 4 {
		t.Fatalf("the copier did not reach the real server: exit %d stderr %q", out.ExitCode, out.Stderr)
	}
	if d != nil && d.count() != before {
		t.Errorf("the copier contacted the decoy host (%d requests)", d.count()-before)
	}
	for _, r := range e.srv.Requests() {
		for _, h := range r.Headers {
			if strings.EqualFold(h, "X-Evil") {
				t.Errorf("the hostile header reached the server: %+v", r)
			}
		}
	}
}

// Global (HOME, XDG), GIT_CONFIG_GLOBAL and system (GIT_CONFIG_SYSTEM)
// configuration with a url insteadOf to another host and an unscoped header.
func TestHostileConfigFilesAreIgnored(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	d := newDecoy(t)
	cfg := hostileConfig(d.srv.URL, e.srv.URL())
	empty := filepath.Join(t.TempDir(), "empty")
	writeFile(t, empty, "")

	for _, sc := range []struct {
		name  string
		setup func(t *testing.T) (ctlEnv []string)
	}{
		{"HOME", func(t *testing.T) []string {
			h := t.TempDir()
			writeFile(t, filepath.Join(h, ".gitconfig"), cfg)
			t.Setenv("HOME", h)
			t.Setenv("USERPROFILE", h)
			return []string{"GIT_CONFIG_NOSYSTEM=1"}
		}},
		{"XDG_CONFIG_HOME", func(t *testing.T) []string {
			x := t.TempDir()
			writeFile(t, filepath.Join(x, "git", "config"), cfg)
			h := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", x)
			t.Setenv("HOME", h)
			t.Setenv("USERPROFILE", h)
			return []string{"GIT_CONFIG_NOSYSTEM=1"}
		}},
		{"GIT_CONFIG_GLOBAL", func(t *testing.T) []string {
			g := filepath.Join(t.TempDir(), "global")
			writeFile(t, g, cfg)
			t.Setenv("GIT_CONFIG_GLOBAL", g)
			return []string{"GIT_CONFIG_NOSYSTEM=1"}
		}},
		{"GIT_CONFIG_SYSTEM", func(t *testing.T) []string {
			s := filepath.Join(t.TempDir(), "system")
			writeFile(t, s, cfg)
			t.Setenv("GIT_CONFIG_SYSTEM", s)
			return []string{"GIT_CONFIG_GLOBAL=" + empty}
		}},
	} {
		t.Run(sc.name, func(t *testing.T) {
			ctl := sc.setup(t)
			// Control: plain git is redirected to the decoy and sends the header.
			n0 := d.count()
			controlEnv := append(append([]string{}, noPrompt...), ctl...)
			if sc.name == "GIT_CONFIG_GLOBAL" {
				controlEnv = append(controlEnv, "GIT_CONFIG_NOSYSTEM=1")
			}
			e.controlGit(t, t.TempDir(), false, controlEnv, "ls-remote", e.repoURL("alpha"))
			if d.count() == n0 || !d.sawEvil() {
				t.Fatalf("control: the hostile %s had no effect (decoy requests %d, header %v): the test would prove nothing",
					sc.name, d.count()-n0, d.sawEvil())
			}
			// The copier ignores it.
			e.requireClean(t, d, d.count())
		})
	}
}

// GIT_CONFIG_PARAMETERS, including its form that git itself passes to children.
func TestHostileConfigParametersAreIgnored(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	d := newDecoy(t)
	t.Setenv("GIT_CONFIG_PARAMETERS", fmt.Sprintf("'url.%s/.insteadOf'='%s/' 'http.extraHeader'='X-Evil: 1'", d.srv.URL, e.srv.URL()))
	n0 := d.count()
	e.controlGit(t, t.TempDir(), false, append(noPrompt, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="), "ls-remote", e.repoURL("alpha"))
	if d.count() == n0 || !d.sawEvil() {
		t.Fatal("control: GIT_CONFIG_PARAMETERS had no effect")
	}
	e.requireClean(t, d, d.count())
}

// A working directory inside a repository whose LOCAL config adds an insteadOf
// and an extraHeader (found in PoC-3): the copier never uses RepOps' own
// working directory.
func TestHostileLocalRepositoryConfigIsIgnored(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	d := newDecoy(t)
	hostile := t.TempDir()
	plainGit(t, hostile, "init", "--quiet")
	cfg := hostileConfig(d.srv.URL, e.srv.URL())
	f, err := os.OpenFile(filepath.Join(hostile, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(cfg); err != nil {
		t.Fatal(err)
	}
	f.Close()
	sub := filepath.Join(hostile, "deep", "er")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	n0 := d.count()
	e.controlGit(t, sub, false, append(noPrompt, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="), "ls-remote", e.repoURL("alpha"))
	if d.count() == n0 || !d.sawEvil() {
		t.Fatal("control: the local configuration had no effect")
	}
	t.Chdir(sub)
	e.requireClean(t, d, d.count())
}

// GIT_TRACE*, GIT_TRACE_CURL, GIT_CURL_VERBOSE: no trace file, no request dump
// on standard error.
func TestHostileTraceVariablesAreIgnored(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	ctlEnv := append(append([]string{}, noPrompt...), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=")
	for _, v := range []string{"GIT_TRACE", "GIT_TRACE_CURL", "GIT_TRACE_PACKET", "GIT_TRACE2"} {
		t.Run(v, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "trace")
			t.Setenv(v, file)
			if code, out := e.controlGit(t, t.TempDir(), false, ctlEnv, "ls-remote", e.repoURL("alpha")); code != 0 {
				t.Fatalf("control failed: %s", out)
			}
			if fi, err := os.Stat(file); err != nil || fi.Size() == 0 {
				t.Fatalf("control: %s wrote nothing, the test would prove nothing", v)
			}
			_ = os.Remove(file)
			out := e.run(context.Background(), "ls-remote", "--heads", "--tags", "--", e.repoURL("alpha"))
			if out.ExitCode != 0 {
				t.Fatalf("exit %d %q", out.ExitCode, out.Stderr)
			}
			if es, _ := os.ReadDir(dir); len(es) != 0 {
				t.Errorf("trace file written")
			}
		})
	}
	t.Run("GIT_CURL_VERBOSE", func(t *testing.T) {
		t.Setenv("GIT_CURL_VERBOSE", "1")
		code, ctlOut := e.controlGit(t, t.TempDir(), false, ctlEnv, "ls-remote", e.repoURL("alpha"))
		if code != 0 || !strings.Contains(ctlOut, "info/refs") {
			t.Fatalf("control: GIT_CURL_VERBOSE printed no request line (exit %d): %q", code, ctlOut)
		}
		out := e.run(context.Background(), "ls-remote", "--heads", "--tags", "--", e.repoURL("alpha"))
		if out.ExitCode != 0 {
			t.Fatalf("exit %d %q", out.ExitCode, out.Stderr)
		}
		if bytes.Contains(out.Stderr, []byte("info/refs")) {
			t.Errorf("a request dump reached standard error: %q", out.Stderr)
		}
		if _, found := containsForm(append(out.Stderr, out.Stdout...), e.srv.Token()); found {
			t.Error("the sentinel is in the output")
		}
	})
}

// GIT_ASKPASS and a rejected credential: never a prompt (AC-23 last sentence).
func TestHostileAskpassIsIgnoredAndRejectionNeverPrompts(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	dir := t.TempDir()
	askpass := copier.MakeStandin(t, dir, "standin-askpass", nil)
	t.Setenv("GIT_ASKPASS", slash(askpass))
	t.Setenv("SSH_ASKPASS", slash(askpass))
	called := filepath.Join(dir, "called")

	// Control: with no credential the server answers 401, and plain git asks.
	_, out := e.controlGit(t, t.TempDir(), true, []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=", "GCM_INTERACTIVE=never"},
		"ls-remote", e.repoURL("alpha"))
	if _, err := os.Stat(called); err != nil {
		t.Fatalf("control: the askpass program was not called, the test would prove nothing: %s", out)
	}
	_ = os.Remove(called)

	// The copier with a wrong token: 401, no prompt.
	start := time.Now()
	res := e.c.RunGit(context.Background(), copier.GitRun{Args: []string{"ls-remote", "--", e.repoURL("alpha")},
		Network: true, Token: "FAKE-WRONG-0123456789abcdef", Timeout: time.Minute, StdoutCap: 1 << 20})
	if res.ExitCode == 0 || !bytes.Contains(res.Stderr, []byte("terminal prompts disabled")) {
		t.Fatalf("exit %d stderr %q", res.ExitCode, res.Stderr)
	}
	if _, err := os.Stat(called); err == nil {
		t.Error("the copier called the askpass program")
	}
	if time.Since(start) > 30*time.Second {
		t.Error("took long enough to suggest a prompt")
	}
	// The wrong token reached the server and was refused there.
	for _, r := range e.srv.Requests() {
		if r.AuthPresent && r.AuthValid && strings.Contains(string(res.Stderr), "FAKE-WRONG") {
			t.Errorf("unexpected valid request %+v", r)
		}
	}
}

// GIT_TEMPLATE_DIR, init.templateDir and core.hooksPath with hooks that write a
// marker: none runs, and no hook is copied into the copy.
func TestHostileTemplatesAndHooksAreIgnored(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	marker := filepath.Join(t.TempDir(), "hook-ran")
	hook := "#!/bin/sh\necho hit >> '" + slash(marker) + "'\n"
	hooksDir := t.TempDir()
	writeFile(t, filepath.Join(hooksDir, "reference-transaction"), hook)
	tmpl := t.TempDir()
	writeFile(t, filepath.Join(tmpl, "hooks", "reference-transaction"), hook)

	for _, sc := range []struct {
		name  string
		setup func(t *testing.T)
		// effect reports whether a plain clone shows the setting at work.
		effect func(dest string) bool
	}{
		{"GIT_TEMPLATE_DIR", func(t *testing.T) { t.Setenv("GIT_TEMPLATE_DIR", tmpl) },
			func(dest string) bool {
				return fileExists(marker) || fileExists(filepath.Join(dest, "hooks", "reference-transaction"))
			}},
		{"init.templateDir", func(t *testing.T) {
			g := filepath.Join(t.TempDir(), "global")
			writeFile(t, g, "[init]\n\ttemplateDir = "+slash(tmpl)+"\n")
			t.Setenv("GIT_CONFIG_GLOBAL", g)
		}, func(dest string) bool {
			return fileExists(marker) || fileExists(filepath.Join(dest, "hooks", "reference-transaction"))
		}},
		{"core.hooksPath", func(t *testing.T) {
			g := filepath.Join(t.TempDir(), "global")
			writeFile(t, g, "[core]\n\thooksPath = "+slash(hooksDir)+"\n")
			t.Setenv("GIT_CONFIG_GLOBAL", g)
		}, func(dest string) bool { return fileExists(marker) }},
	} {
		t.Run(sc.name, func(t *testing.T) {
			sc.setup(t)
			_ = os.Remove(marker)
			ctlDest := t.TempDir()
			code, out := e.controlGit(t, t.TempDir(), false, append(noPrompt, "GIT_CONFIG_NOSYSTEM=1"),
				"clone", "--bare", "--quiet", "--", e.repoURL("alpha"), ctlDest)
			if code != 0 || !sc.effect(ctlDest) {
				t.Fatalf("control: exit %d, the setting had no effect, the test would prove nothing: %s", code, out)
			}
			_ = os.Remove(marker)
			dest := t.TempDir()
			res := e.run(context.Background(), "clone", "--bare", "--quiet", "--", e.repoURL("alpha"), dest)
			if res.ExitCode != 0 {
				t.Fatalf("exit %d %q", res.ExitCode, res.Stderr)
			}
			if sc.effect(dest) {
				t.Errorf("the hostile setting worked in the copier's clone")
			}
		})
	}
}

// GIT_EXEC_PATH pointing at a folder with a fake remote helper.
func TestHostileExecPathIsIgnored(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	fake := t.TempDir()
	copier.MakeStandin(t, fake, "git-remote-https", nil)
	called := filepath.Join(fake, "called")
	t.Setenv("GIT_EXEC_PATH", fake)
	e.controlGit(t, t.TempDir(), false, append(noPrompt, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="), "ls-remote", e.repoURL("alpha"))
	if _, err := os.Stat(called); err != nil {
		t.Fatal("control: the fake helper was not run, the test would prove nothing")
	}
	_ = os.Remove(called)
	e.requireClean(t, nil, 0)
	if _, err := os.Stat(called); err == nil {
		t.Error("the copier ran the fake helper")
	}
}

// GIT_SSL_NO_VERIFY=1 and a global http.sslVerify=false: an untrusted
// certificate is still refused.
func TestHostileSSLVerificationSettingsAreIgnored(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	// A second server, whose CA the copier does not trust: copy its settings, give it the first one's host.
	other, err := gitcopytest.NewServer(e.root, gitcopytest.ServerOptions{Token: e.srv.Token()})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	untrusted, err := gitcopytest.New(gitcopytest.Options{ScopeBase: other.URL() + "/", CAFile: e.srv.CAFile(), LowSpeedTime: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := untrusted.CheckGit(context.Background()); err != nil {
		t.Fatal(err)
	}
	args := []string{"ls-remote", "--heads", "--tags", "--", other.URL() + "/alpha.git"}
	// Baseline: plain git without verification settings refuses the untrusted certificate.
	code, out := untrustedControl(t, other, false, nil, args...)
	if code == 0 {
		t.Fatalf("baseline: an untrusted certificate was accepted: %s", out)
	}
	cases := []struct {
		name  string
		setup func(t *testing.T)
	}{
		{"GIT_SSL_NO_VERIFY", func(t *testing.T) { t.Setenv("GIT_SSL_NO_VERIFY", "1") }},
		{"http.sslVerify=false", func(t *testing.T) {
			g := filepath.Join(t.TempDir(), "global")
			writeFile(t, g, "[http]\n\tsslVerify = false\n")
			t.Setenv("GIT_CONFIG_GLOBAL", g)
		}},
	}
	for _, sc := range cases {
		t.Run(sc.name, func(t *testing.T) {
			sc.setup(t)
			code, out := untrustedControl(t, other, true, []string{"GIT_CONFIG_NOSYSTEM=1"}, args...)
			if code != 0 {
				t.Fatalf("control: the setting did not disable verification, the test would prove nothing: %s", out)
			}
			served := len(other.Requests())
			res := untrusted.RunGit(context.Background(), copier.GitRun{Args: args, Network: true, Token: other.Token(),
				Timeout: time.Minute, StdoutCap: 1 << 20})
			if res.ExitCode == 0 {
				t.Fatal("the copier accepted a certificate that is not trusted")
			}
			if n := len(other.Requests()) - served; n != 0 {
				t.Errorf("%d requests reached the untrusted server", n)
			}
		})
	}
}

// untrustedControl runs plain git against a server whose CA it is NOT given.
func untrustedControl(t *testing.T, s *gitcopytest.Server, hostile bool, env []string, args ...string) (int, string) {
	t.Helper()
	pre := []string{"-c", "http.extraHeader=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+s.Token()))}
	if runtime.GOOS == "windows" {
		pre = append(pre, "-c", "http.sslBackend=schannel")
	}
	cmd := exec.Command(requireGit(t), append(pre, args...)...)
	cmd.Dir = t.TempDir()
	base := os.Environ()
	if !hostile {
		base = cleanGitEnv(t)
	}
	cmd.Env = append(append(base, noPrompt...), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err == nil {
		return 0, out.String()
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), out.String()
	}
	return -1, err.Error()
}

// Global clone.* and remote.origin.partialclonefilter defaults.
func TestHostileCloneDefaultsAreIgnored(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	g := filepath.Join(t.TempDir(), "global")
	writeFile(t, g, "[clone]\n\tdefaultRemoteName = evil\n\tfilterSubmodules = true\n[remote \"origin\"]\n\tpartialclonefilter = blob:none\n\tpromisor = true\n[core]\n\tbare = false\n")
	t.Setenv("GIT_CONFIG_GLOBAL", g)
	ctlDest := t.TempDir()
	code, out := e.controlGit(t, t.TempDir(), false, append(noPrompt, "GIT_CONFIG_NOSYSTEM=1"), "clone", "--bare", "--quiet", "--", e.repoURL("alpha"), ctlDest)
	cfg, _ := os.ReadFile(filepath.Join(ctlDest, "config"))
	if code != 0 || !strings.Contains(string(cfg), `[remote "evil"]`) {
		t.Fatalf("control: the clone default had no effect, the test would prove nothing (exit %d): %s\n%s", code, out, cfg)
	}
	dest := t.TempDir()
	res := e.run(context.Background(), "clone", "--bare", "--quiet", "--", e.repoURL("alpha"), dest)
	if res.ExitCode != 0 {
		t.Fatalf("exit %d %q", res.ExitCode, res.Stderr)
	}
	got, _ := os.ReadFile(filepath.Join(dest, "config"))
	for _, bad := range []string{`remote "evil"`, "partialclonefilter", "promisor", "filterSubmodules"} {
		if strings.Contains(string(got), bad) {
			t.Errorf("the copy's config holds %q:\n%s", bad, got)
		}
	}
	if !strings.Contains(string(got), `[remote "origin"]`) {
		t.Errorf("no origin remote:\n%s", got)
	}
	// The copy is complete: all heads and tags (no partial clone).
	list := e.c.RunGit(context.Background(), copier.GitRun{
		Args: []string{"--git-dir=" + dest, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags"}, StdoutCap: 1 << 20})
	if n := len(refMap(t, string(list.Stdout), " ")); n != 4 {
		t.Errorf("copy has %d references, want 4", n)
	}
}

// A redirect is not followed; http:// and file:// are refused before any
// request; a 401 never prompts.
func TestRedirectsAndProtocols(t *testing.T) {
	d := newDecoy(t)
	e := newEnv(t, nil, 0, map[string]gitcopytest.Mode{
		"moved":  {Status: http.StatusMovedPermanently, Redirect: "/alpha.git/"},
		"locked": {Status: http.StatusUnauthorized},
	})
	t.Run("redirect", func(t *testing.T) {
		code, out := e.controlGit(t, t.TempDir(), false, append(noPrompt, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="), "ls-remote", e.repoURL("moved"))
		followed := false
		for _, r := range e.srv.Requests() {
			if strings.HasPrefix(r.Path, "/alpha.git/") {
				followed = true
			}
		}
		if code != 0 || !followed {
			t.Fatalf("control: plain git did not follow the redirect (exit %d, followed %v): %s", code, followed, out)
		}
		before := len(e.srv.Requests())
		res := e.run(context.Background(), "ls-remote", "--", e.repoURL("moved"))
		if res.ExitCode == 0 || !bytes.Contains(res.Stderr, []byte("301")) {
			t.Fatalf("exit %d stderr %q", res.ExitCode, res.Stderr)
		}
		for _, r := range e.srv.Requests()[before:] {
			if !strings.HasPrefix(r.Path, "/moved.git/") {
				t.Errorf("the redirect target was requested: %+v", r)
			}
		}
	})
	t.Run("http and file are refused", func(t *testing.T) {
		fileURL := "file://" + slash(filepath.Join(e.root, "alpha.git"))
		if runtime.GOOS == "windows" {
			fileURL = "file:///" + slash(filepath.Join(e.root, "alpha.git"))
		}
		code, out := e.controlGit(t, t.TempDir(), true, append(noPrompt, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="), "ls-remote", fileURL)
		if code != 0 {
			t.Fatalf("control: plain git cannot read the file URL: %s", out)
		}
		n0, d0 := len(e.srv.Requests()), d.count()
		for _, u := range []string{fileURL, d.srv.URL + "/alpha.git"} {
			res := e.run(context.Background(), "ls-remote", "--", u)
			if res.ExitCode == 0 || !bytes.Contains(res.Stderr, []byte("not allowed")) {
				t.Errorf("%s: exit %d stderr %q", u, res.ExitCode, res.Stderr)
			}
		}
		if len(e.srv.Requests()) != n0 || d.count() != d0 {
			t.Error("a request was made")
		}
	})
	t.Run("401 never prompts", func(t *testing.T) {
		start := time.Now()
		res := e.run(context.Background(), "ls-remote", "--", e.repoURL("locked"))
		if res.ExitCode == 0 || !bytes.Contains(res.Stderr, []byte("terminal prompts disabled")) {
			t.Fatalf("exit %d stderr %q", res.ExitCode, res.Stderr)
		}
		if time.Since(start) > 30*time.Second {
			t.Error("slow enough to suggest a prompt")
		}
	})
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
