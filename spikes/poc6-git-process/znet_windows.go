//go:build windows

package main

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var wrongSentinel = "FAKE-WRONG-" + randHex(16)

func (e *env) show(label string, r result) {
	rep("-- %s: exit=%d elapsed=%v timedOut=%v err=%v", label, r.exit, r.elapsed.Round(time.Millisecond), r.timedOut, r.err)
	if len(r.stderr) > 0 {
		for _, l := range strings.Split(strings.TrimRight(string(r.stderr), "\r\n"), "\n") {
			rep("   stderr| %s", l)
		}
	}
}

// z3: schannel with a test CA (plan 5.3, ADR-0006 outcome (d)).
func z3(e *env) {
	rep("\n== Z-3: schannel with http.sslCAInfo (no http.schannelCheckRevoke anywhere) ==")
	for _, c := range []struct {
		label  string
		s      *server
		ca     string
		noUse  bool
		lsRemo bool
	}{
		{"test CA + leaf; sslCAInfo + schannelUseSSLCAInfo=true", e.srv, e.srv.caFile, false, true},
		{"self-signed leaf (httptest certificate) as sslCAInfo; schannelUseSSLCAInfo=true", e.srvSelf, e.srvSelf.caFile, false, false},
		{"test CA + leaf; sslCAInfo WITHOUT schannelUseSSLCAInfo", e.srv, e.srv.caFile, true, false},
		{"test CA + leaf; no sslCAInfo (untrusted)", e.srv, "", false, false},
	} {
		dest := e.newDest("alpha")
		o := e.cloneOpts(e.cmdGit, c.s, "alpha", dest)
		o.caFile, o.noUseCA = c.ca, c.noUse
		r := runGit(o)
		e.show("clone "+c.label, r)
		if c.lsRemo {
			o.args = []string{"ls-remote", "--heads", "--tags", "--", c.s.URL() + "/alpha.git"}
			r = runGit(o)
			e.show("ls-remote "+c.label, r)
		}
	}
}

// z4: bare clone into an existing empty folder; --git-dir use; ownership.
func z4(e *env) {
	rep("\n== Z-4: bare clone into an existing empty folder, --git-dir, ownership check ==")
	dest := e.newDest("alpha")
	rep("destination exists before the clone: %v, entries=%d", exists(dest), entries(dest))
	r := runGit(e.cloneOpts(e.cmdGit, e.srv, "alpha", dest))
	e.show("clone --bare into the existing empty folder", r)
	rep("   destination entries after: %d", entries(dest))
	fer := runGit(gitOpts{git: e.cmdGit, args: []string{"--git-dir=" + dest, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags"}})
	e.show("--git-dir=<copy> for-each-ref", fer)
	lso := e.cloneOpts(e.cmdGit, e.srv, "alpha", "")
	lso.args = []string{"ls-remote", "--heads", "--tags", "--", e.srv.URL() + "/alpha.git"}
	ls := runGit(lso)
	e.show("ls-remote --heads --tags", ls)
	rep("   for-each-ref stdout: %d bytes, CR bytes=%d, lines=%q", len(fer.stdout), bytes.Count(fer.stdout, []byte("\r")), string(fer.stdout))
	rep("   ls-remote stdout:    %d bytes, CR bytes=%d, lines=%q", len(ls.stdout), bytes.Count(ls.stdout, []byte("\r")), string(ls.stdout))
	local, remote := refMap(fer.stdout, " "), refMap(ls.stdout, "\t")
	rep("   reference maps equal (ls-remote ^{} lines skipped): %v (local=%d remote=%d)", mapsEqual(local, remote), len(local), len(remote))
	cfg, _ := os.ReadFile(filepath.Join(dest, "config"))
	url := runGit(gitOpts{git: e.cmdGit, args: []string{"--git-dir=" + dest, "config", "--get", "remote.origin.url"}})
	rep("   remote.origin.url=%s (user information present: %v); config mentions extraheader: %v",
		strings.TrimSpace(string(url.stdout)), strings.Contains(string(url.stdout), "@"),
		strings.Contains(strings.ToLower(string(cfg)), "extraheader"))

	rep("-- ownership (H-6): git's own test knob GIT_TEST_ASSUME_DIFFERENT_OWNER=1 simulates a folder owned by another user")
	knob := []string{"GIT_TEST_ASSUME_DIFFERENT_OWNER=1"}
	feArgs := []string{"for-each-ref", "--format=%(objectname) %(refname)", "refs/heads"}
	e.show("knob + --git-dir=<copy> (explicit, as the copier does)", runGit(gitOpts{git: e.cmdGit, args: append([]string{"--git-dir=" + dest}, feArgs...), extraEnv: knob}))
	e.show("knob + -C <copy> (discovery; control that the knob is effective)", runGit(gitOpts{git: e.cmdGit, args: append([]string{"-C", dest}, feArgs...), extraEnv: knob}))
	e.show("no knob + -C <copy> (control)", runGit(gitOpts{git: e.cmdGit, args: append([]string{"-C", dest}, feArgs...)}))

	full := e.newDest("full")
	_ = os.WriteFile(filepath.Join(full, "keep.txt"), []byte("user data"), 0o600)
	e.show("clone --bare into a NON-empty folder", runGit(e.cloneOpts(e.cmdGit, e.srv, "alpha", full)))
	b, _ := os.ReadFile(filepath.Join(full, "keep.txt"))
	rep("   the user's file is intact: %v; entries=%d", string(b) == "user data", entries(full))
	leaks.dir("z4 dest", filepath.Dir(dest))
}

func refMap(out []byte, sep string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		oid, ref, ok := strings.Cut(l, sep)
		if !ok || strings.HasSuffix(ref, "^{}") {
			continue
		}
		m[ref] = oid
	}
	return m
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// z5: stall with http.lowSpeedLimit=1, http.lowSpeedTime=10.
func z5(e *env) {
	rep("\n== Z-5: stall, http.lowSpeedLimit=1 http.lowSpeedTime=10 ==")
	for _, c := range []struct{ label, op, repo string }{
		{"clone, server stops sending after 4096 bytes of the pack response", "clone", "stall"},
		{"ls-remote, server holds info/refs before any byte", "ls-remote", "stallinfo"},
		{"clone, server holds info/refs before any byte", "clone", "stallinfo"},
	} {
		o := e.cloneOpts(e.cmdGit, e.srv, c.repo, e.newDest(c.repo))
		if c.op == "ls-remote" {
			o.args = []string{"ls-remote", "--heads", "--tags", "--", e.srv.URL() + "/" + c.repo + ".git"}
		}
		o.lowSpeed, o.timeout = 10, 90*time.Second
		e.show(c.label, runGit(o))
	}
}

// z5b: a quiet period before the pack.
func z5b(e *env) {
	rep("\n== Z-5b: quiet period of 25 s before the pack (uploadpack.packObjectsHook sleeps), clone --quiet ==")
	for _, c := range []struct {
		label, repo string
		low         int
	}{
		{"default keepalive (5 s), server flushes each write, lowSpeedTime=10", "quietka", 10},
		{"uploadpack.keepAlive=0 (no keepalive), lowSpeedTime=10", "quietnoka", 10},
		{"default keepalive, server does NOT flush (net/http buffers), lowSpeedTime=10", "quietkanf", 10},
		{"no byte at all before the CGI call (middleware delay), lowSpeedTime=10", "quietnb", 10},
		{"default keepalive (5 s), server flushes, lowSpeedTime=3 (shorter than the keepalive)", "quietka", 3},
	} {
		o := e.cloneOpts(e.cmdGit, e.srv, c.repo, e.newDest(c.repo))
		o.lowSpeed, o.timeout = c.low, 90*time.Second
		e.show(c.label, runGit(o))
	}
	b, err := os.ReadFile(e.srv.hookDump)
	rep("pack hook environment dumps read: err=%v; HTTP_AUTHORIZATION present=%v; HTTP_GIT_PROTOCOL present=%v",
		err, bytes.Contains(b, []byte("HTTP_AUTHORIZATION=")), bytes.Contains(b, []byte("HTTP_GIT_PROTOCOL=")))
	leaks.text("hook env", b)
}

// z6: real stderr for failures, clone and ls-remote.
func z6(e *env) {
	rep("\n== Z-6: real stderr texts (clone into an existing empty folder, and ls-remote) ==")
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := l.Addr().String()
	l.Close()
	scrub.add(closedPort, "127.0.0.1:<closed-port>")
	scrub.add("port "+strings.TrimPrefix(closedPort, "127.0.0.1:"), "port <closed-port>")
	fixDir := os.Getenv("POC6_FIXTURES")
	ver, _ := plainGit(e.cmdGit, "", nil, "--version")
	ver = strings.TrimPrefix(ver, "git version ")
	for _, c := range []struct {
		name, repo string
		base       string
		sentinel   string
		noCA       bool
		cloneOnly  bool
	}{
		{"401-always", "s401", "", "", false, false},
		{"401-wrong-token", "alpha", "", wrongSentinel, false, false},
		{"403-text-plain", "s403", "", "", false, false},
		{"404", "s404", "", "", false, false},
		{"500", "s500", "", "", false, false},
		{"301", "s301", "", "", false, false},
		{"closed-connection-info-refs", "closeinfo", "", "", false, false},
		{"closed-connection-mid-pack", "closemid", "", "", false, true},
		{"closed-port", "alpha", "https://" + closedPort, "", false, false},
		{"untrusted-certificate", "alpha", "", "", true, false},
	} {
		base := e.srv.URL()
		if c.base != "" {
			base = c.base
		}
		for _, op := range []string{"clone", "ls-remote"} {
			if op == "ls-remote" && c.cloneOnly {
				continue
			}
			dest := e.newDest(c.repo)
			o := e.cloneOpts(e.cmdGit, e.srv, c.repo, dest)
			o.scope = base + "/"
			if c.sentinel != "" {
				o.sentinel = c.sentinel
			}
			if c.noCA {
				o.caFile = ""
			}
			url := base + "/" + c.repo + ".git"
			o.args = []string{"clone", "--bare", "--quiet", "--", url, dest}
			if op == "ls-remote" {
				o.args = []string{"ls-remote", "--heads", "--tags", "--", url}
			}
			o.timeout = 60 * time.Second
			r := runGit(o)
			e.show(op+" "+c.name, r)
			if op == "clone" {
				rep("   temporary folder after the failure: exists=%v entries=%d", exists(dest), entries(dest))
			}
			writeFixture(fixDir, fmt.Sprintf("%s-%s-git-%s.txt", op, c.name, ver), r.stderr)
		}
	}
	// Filename too long: plain git with core.longpaths=false over a deep path,
	// at two destination lengths (the shorter one leaves room for git's own files).
	for _, min := range []int{200, 225} {
		deep := filepath.Join(e.base, fmt.Sprintf("deep%d", min))
		for len(deep) < min {
			deep = filepath.Join(deep, "d123456789")
		}
		dest := filepath.Join(deep, "alpha.repops-incomplete")
		_ = os.MkdirAll(dest, 0o700)
		o := e.cloneOpts(e.cmdGit, e.srv, "alpha", dest)
		o.extraCfg = [][2]string{{"core.longpaths", "false"}}
		r := runGit(o)
		e.show(fmt.Sprintf("clone with core.longpaths=false into a %d-character destination", len(dest)), r)
		rep("   temporary folder after the failure: exists=%v entries=%d", exists(dest), entries(dest))
		writeFixture(fixDir, fmt.Sprintf("clone-filename-too-long-%dchars-git-%s.txt", len(dest), ver), r.stderr)
	}
}

// zlong: the production setting core.longpaths=true at the same and longer
// destination lengths (plan 5.5 step 1: temp paths over 220 bytes are refused).
func zlong(e *env) {
	rep("\n== Z-6 extra: core.longpaths=true (production) at several destination lengths ==")
	for _, min := range []int{200, 225, 300} {
		deep := filepath.Join(e.base, fmt.Sprintf("long%d", min))
		for len(deep) < min {
			deep = filepath.Join(deep, "d123456789")
		}
		dest := filepath.Join(deep, "alpha.repops-incomplete")
		_ = os.MkdirAll(dest, 0o700)
		r := runGit(e.cloneOpts(e.cmdGit, e.srv, "alpha", dest))
		e.show(fmt.Sprintf("clone, core.longpaths=true, %d-character destination", len(dest)), r)
		if r.exit == 0 {
			fer := runGit(gitOpts{git: e.cmdGit, args: []string{"--git-dir=" + dest, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags"}})
			e.show("   for-each-ref on it", fer)
			rep("   references listed: %d", len(refMap(fer.stdout, " ")))
		}
	}
}

func writeFixture(dir, name string, stderr []byte) {
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	leaks.text("fixture "+name, stderr)
	text := scrub.do(string(stderr))
	_ = os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
}

// z7: exec.LookPath with a git.exe in the current folder.
func z7(e *env) {
	rep("\n== Z-7: exec.LookPath(\"git\") with a git.exe in the current folder ==")
	dir := filepath.Join(e.base, "lp")
	_ = os.Mkdir(dir, 0o700)
	_ = os.WriteFile(filepath.Join(dir, "git.exe"), nil, 0o600) // an empty file named git.exe
	oldPath := os.Getenv("PATH")
	oldND, hadND := os.LookupEnv("NoDefaultCurrentDirectoryInExePath")
	oldWd, _ := os.Getwd()
	defer func() {
		os.Setenv("PATH", oldPath)
		if hadND {
			os.Setenv("NoDefaultCurrentDirectoryInExePath", oldND)
		} else {
			os.Unsetenv("NoDefaultCurrentDirectoryInExePath")
		}
		_ = os.Chdir(oldWd)
	}()
	_ = os.Chdir(dir)
	sys32 := filepath.Join(os.Getenv("SystemRoot"), "System32")
	cmdDir := filepath.Join(e.gitRoot, "cmd")
	for _, c := range []struct {
		label, path string
		nd          bool
	}{
		{"PATH=System32 only, NoDefaultCurrentDirectoryInExePath unset", sys32, false},
		{"PATH=System32 only, NoDefaultCurrentDirectoryInExePath set", sys32, true},
		{"PATH=System32;<git>\\cmd, unset", sys32 + ";" + cmdDir, false},
		{"PATH=System32;<git>\\cmd, set", sys32 + ";" + cmdDir, true},
	} {
		os.Setenv("PATH", c.path)
		if c.nd {
			os.Setenv("NoDefaultCurrentDirectoryInExePath", "1")
		} else {
			os.Unsetenv("NoDefaultCurrentDirectoryInExePath")
		}
		p, err := exec.LookPath("git")
		shown := p
		if filepath.IsAbs(p) {
			shown = shortImage(p)
		}
		rep("-- %s: result=%q abs=%v ext=%q err=%v ErrDot=%v", c.label, shown, filepath.IsAbs(p), filepath.Ext(p), err, errors.Is(err, exec.ErrDot))
	}
}

// zlen finds the longest destination path a bare clone accepts with
// core.longpaths=true (binary search over exact lengths, ASCII only).
func zlen(e *env) {
	rep("\n== Z-6 extra: longest destination accepted by clone --bare (core.longpaths=true) ==")
	try := func(n int) bool {
		root := filepath.Join(e.base, "len"+randHex(2))
		pad := n - len(root) - len(`\`) - len(`\alpha.repops-incomplete`)
		if pad < 1 {
			return true
		}
		dest := filepath.Join(root, strings.Repeat("p", pad), "alpha.repops-incomplete")
		_ = os.MkdirAll(dest, 0o700)
		r := runGit(e.cloneOpts(e.cmdGit, e.srv, "alpha", dest))
		first, _, _ := strings.Cut(string(r.stderr), "\n")
		rep("   destination length %d: exit=%d %s", len(dest), r.exit, scrub.do(first))
		return r.exit == 0
	}
	lo, hi := 150, 224 // lo assumed to work, hi observed to fail
	if !try(lo) {
		rep("   %d already fails", lo)
		return
	}
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if try(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	rep("   longest accepted destination: %d characters; first refused: %d", lo, hi)
}
