//go:build windows

// Command poc6-git-process is a throwaway spike for step zero of the UC-05
// implementation plan (Issue #14, plan section 10.0). It answers Z-1..Z-7 with
// real git against a loopback TLS git http-backend. No GitHub call, no network
// beyond 127.0.0.1, no keychain, no real repository; the only credential is a
// random fake sentinel that must never appear in any file, log or error text.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var (
	leaks *leakChecker
	scrub = newScrubber()
)

func rep(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	leaks.text("report", []byte(s))
	fmt.Println(scrub.do(s))
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// env holds the shared state of one spike run.
type env struct {
	base             string // temporary root of this run
	exe              string // this binary
	git              string // git as resolved by exec.LookPath in this process
	gitRoot          string // Git for Windows installation root
	cmdGit, mingwGit string
	sentinel         string
	srv, srvSelf     *server
}

func main() {
	if os.Getenv("POC6_HOOK_SLEEP") != "" && len(os.Args) > 1 && os.Args[1] == "git" {
		packHook()
		return
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "helper":
			helperMain(os.Args[2:])
			return
		case "conchild":
			conChildMain(os.Args[2:])
			return
		}
	}
	only := map[string]bool{}
	for _, a := range os.Args[1:] {
		only[a] = true
	}
	run := func(name string) bool { return len(only) == 0 || only[name] }

	e, err := setup()
	if err != nil {
		fmt.Println("setup:", scrub.do(err.Error()))
		os.Exit(1)
	}
	defer func() {
		e.srv.Close()
		e.srvSelf.Close()
		leaks.dir("base", e.base)
		for i, l := range append(e.srv.requests(), e.srvSelf.requests()...) {
			leaks.text(fmt.Sprintf("serverlog[%d]", i), []byte(l))
		}
		os.RemoveAll(e.base)
		rep("\n== Sentinel ==\n%s", leaks.summary())
		rep("server requests logged: %d (method, path, query, authPresent, authOK only)", len(e.srv.requests())+len(e.srvSelf.requests()))
	}()

	for _, z := range []struct {
		name string
		f    func(*env)
	}{
		{"z1", z1}, {"z1b", z1b}, {"z1e", z1e}, {"z2", z2}, {"z2b", z2b}, {"z3", z3}, {"z4", z4},
		{"z5", z5}, {"z5b", z5b}, {"z6", z6}, {"zlong", zlong}, {"zlen", zlen}, {"z7", z7},
	} {
		if run(z.name) {
			z.f(e)
		}
	}
}

func setup() (*env, error) {
	e := &env{sentinel: "FAKE-SENTINEL-" + randHex(16)}
	leaks = newLeakChecker(e.sentinel, wrongSentinel)
	var err error
	if e.base, err = os.MkdirTemp("", "poc6-"); err != nil {
		return nil, err
	}
	if e.exe, err = os.Executable(); err != nil {
		return nil, err
	}
	if e.git, err = exec.LookPath("git"); err != nil {
		return nil, err
	}
	execPath, err := plainGit(e.git, "", nil, "--exec-path")
	if err != nil {
		return nil, err
	}
	// <root>/mingw64/libexec/git-core
	e.gitRoot = filepath.Dir(filepath.Dir(filepath.Dir(filepath.FromSlash(execPath))))
	e.cmdGit = filepath.Join(e.gitRoot, "cmd", "git.exe")
	e.mingwGit = filepath.Join(e.gitRoot, "mingw64", "bin", "git.exe")
	ver, err := plainGit(e.git, "", nil, "--version")
	if err != nil {
		return nil, err
	}
	rep("== Environment ==")
	rep("go=%s %s/%s windows=%s", runtime.Version(), runtime.GOOS, runtime.GOARCH, windowsVersion())
	rep("git --version: %s", ver)
	rep("git resolved by this process's PATH: %s; launcher %s exists=%v; mingw64 git exists=%v",
		shortImage(e.git), shortImage(e.cmdGit), exists(e.cmdGit), exists(e.mingwGit))
	rep("this process in a job: %s", selfInAnyJob())
	rep("NoDefaultCurrentDirectoryInExePath set: %v", envSet("NoDefaultCurrentDirectoryInExePath"))
	rep("console window of this process: class=%s", className(consoleWindow()))

	root := filepath.Join(e.base, "srv")
	caDir := filepath.Join(e.base, "ca")
	for _, d := range []string{root, caDir} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(filepath.Join(root, "empty-global"), nil, 0o600); err != nil {
		return nil, err
	}
	if err := seedAlpha(e.git, filepath.Join(root, "alpha.git")); err != nil {
		return nil, err
	}
	cfg := serverConfig{root: root, git: e.mingwGit, sentinel: e.sentinel, caDir: caDir, hookExe: e.exe}
	if e.srv, err = newServer(cfg); err != nil {
		return nil, err
	}
	cfg.selfSigned = true
	if e.srvSelf, err = newServer(cfg); err != nil {
		return nil, err
	}
	for _, s := range []*server{e.srv, e.srvSelf} {
		port := strings.TrimPrefix(s.URL(), "https://127.0.0.1:")
		scrub.add("127.0.0.1:"+port, "127.0.0.1:<port>")
	}
	return e, nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func envSet(k string) bool { _, ok := os.LookupEnv(k); return ok }

// seedAlpha creates a bare repository with branches main and feature/x, a
// lightweight tag v0 and an annotated tag v1, and a 512 KiB random blob so a
// pack is larger than the stall threshold.
func seedAlpha(git, dir string) error {
	steps := [][]string{{"init", "--quiet", "--bare", dir}}
	for _, s := range steps {
		if _, err := plainGit(git, "", nil, s...); err != nil {
			return err
		}
	}
	gd := "--git-dir=" + dir
	big := make([]byte, 512<<10)
	_, _ = rand.Read(big)
	b1, err := plainGit(git, "", big, gd, "hash-object", "-w", "--stdin")
	if err != nil {
		return err
	}
	b2, err := plainGit(git, "", []byte("poc6\n"), gd, "hash-object", "-w", "--stdin")
	if err != nil {
		return err
	}
	t1, err := plainGit(git, "", []byte("100644 blob "+b1+"\tdata.bin\n"), gd, "mktree")
	if err != nil {
		return err
	}
	t2, err := plainGit(git, "", []byte("100644 blob "+b1+"\tdata.bin\n100644 blob "+b2+"\tREADME\n"), gd, "mktree")
	if err != nil {
		return err
	}
	c1, err := plainGit(git, "", nil, gd, "commit-tree", t1, "-m", "c1")
	if err != nil {
		return err
	}
	c2, err := plainGit(git, "", nil, gd, "commit-tree", t2, "-p", c1, "-m", "c2")
	if err != nil {
		return err
	}
	for _, a := range [][]string{
		{gd, "update-ref", "refs/heads/main", c1},
		{gd, "update-ref", "refs/heads/feature/x", c2},
		{gd, "update-ref", "refs/tags/v0", c1},
		{gd, "tag", "-a", "v1", "-m", "v1", c2},
		{gd, "symbolic-ref", "HEAD", "refs/heads/main"},
	} {
		if _, err := plainGit(git, "", nil, a...); err != nil {
			return err
		}
	}
	return nil
}

// cloneOpts builds a bare clone of repo into dest against s.
func (e *env) cloneOpts(git string, s *server, repo, dest string) gitOpts {
	return gitOpts{git: git, scope: s.URL() + "/", sentinel: e.sentinel, caFile: s.caFile,
		args: []string{"clone", "--bare", "--quiet", "--", s.URL() + "/" + repo + ".git", dest}}
}

// newDest returns a fresh existing empty folder for a clone.
func (e *env) newDest(name string) string {
	d := filepath.Join(e.base, "dest-"+randHex(4), name+".repops-incomplete")
	_ = os.MkdirAll(d, 0o700)
	return d
}

func (e *env) drainStarted() {
	for {
		select {
		case <-e.srv.started:
		default:
			return
		}
	}
}

// packHook replaces git pack-objects for the quiet-period modes (Z-5b): it
// records its environment for the leak scan, sleeps, then runs pack-objects.
func packHook() {
	if dump := os.Getenv("POC6_HOOK_DUMP"); dump != "" {
		f, err := os.OpenFile(dump, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprintln(f, strings.Join(os.Environ(), "\n"))
			f.Close()
		}
	}
	var secs int
	fmt.Sscan(os.Getenv("POC6_HOOK_SLEEP"), &secs)
	time.Sleep(time.Duration(secs) * time.Second)
	cmd := exec.Command(os.Getenv("POC6_HOOK_GIT"), os.Args[2:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if x, ok := err.(*exec.ExitError); ok {
			os.Exit(x.ExitCode())
		}
		os.Exit(128)
	}
}
