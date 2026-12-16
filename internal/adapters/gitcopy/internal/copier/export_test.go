package copier

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// This file is compiled only into the test binary. The server-backed tests are
// in package copier_test, because gitcopytest imports this package and an
// in-package test could not import it back (import cycle). They reach the
// runner through this bridge, with exported fields.

// GitRun describes one git invocation of the runner.
type GitRun struct {
	Args      []string
	Network   bool
	Token     string
	Timeout   time.Duration
	StdoutCap int64
}

// GitOutcome is how one git process ended.
type GitOutcome struct {
	Stdout, Stderr []byte
	StdoutOver     bool
	ExitCode       int
	TimedOut       bool
	CtxDone        bool
	Started        bool
	LaunchErr      error
	IsoLeft        string
}

// Observed is what a test sees of one run before its isolation folder is removed.
type Observed struct {
	Args    []string
	Env     []string
	IsoDir  string
	WorkDir string
	Network bool
}

// RunGit runs the resolved git (CheckGit must have succeeded) through the runner.
func (c *Copier) RunGit(ctx context.Context, g GitRun) GitOutcome {
	res := c.run(ctx, runSpec{git: c.git, args: g.Args, network: g.Network, token: g.Token,
		timeout: g.Timeout, stdoutCap: g.StdoutCap})
	return GitOutcome{Stdout: res.stdout, Stderr: res.stderr, StdoutOver: res.stdoutOver, ExitCode: res.exitCode,
		TimedOut: res.timedOut, CtxDone: res.ctxDone, Started: res.started, LaunchErr: res.launchErr, IsoLeft: res.isoLeft}
}

// Observe sets the observer called after each run, before the isolation
// folder is removed.
func (c *Copier) Observe(f func(Observed)) {
	c.observer = func(i runInfo) { f(Observed(i)) }
}

// SetGOOS replaces the operating system the copier decides by.
func (c *Copier) SetGOOS(goos string) { c.goos = goos }

// SetLookPath replaces the lookup of git.
func (c *Copier) SetLookPath(f func(string) (string, error)) { c.lookPath = f }

// SetForceFail forces a failure stage of the process start (Windows: "assign", "resume").
func (c *Copier) SetForceFail(stage string) { c.forceFail = stage }

// Env builds the environment of one git process from the given inherited
// environment, with a fresh isolation folder that the caller must remove.
func (c *Copier) Env(inherited []string, network bool, token string) (env []string, isoDir string, err error) {
	i, err := newIsolation()
	if err != nil {
		return nil, "", err
	}
	return c.gitEnv(inherited, i, network, token), i.dir, nil
}

// MakeStandin copies the test binary to dir/name (with ".exe" on Windows) and
// writes the given files next to it. When that copy runs, TestMain behaves as
// the program the name stands for (see main_test.go). The copy is how a test
// provides a git that prints scripted output, an askpass program or a helper
// that records that it ran, without any script interpreter. It returns the
// absolute path of the copy.
func MakeStandin(tb testing.TB, dir, name string, files map[string]string) string {
	tb.Helper()
	self, err := os.Executable()
	if err != nil {
		tb.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dst := filepath.Join(dir, name)
	// A hard link costs nothing, where a copy of the whole test binary is scanned
	// again by the system on every start (suite cost, UC-05 slice 8). The file name
	// is what makes the program a stand-in, and the link has its own name. Where
	// links are not possible, the binary is copied.
	if err := os.Link(self, dst); err == nil {
		for n, content := range files {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(content), 0o600); err != nil {
				tb.Fatal(err)
			}
		}
		return dst
	}
	in, err := os.Open(self)
	if err != nil {
		tb.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		tb.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		tb.Fatal(err)
	}
	if err := out.Close(); err != nil {
		tb.Fatal(err)
	}
	for n, content := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(content), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	return dst
}

// SetVersionTimeout replaces the 30 s timeout of "git --version".
func (c *Copier) SetVersionTimeout(d time.Duration) { c.versionTimeout = d }

// SetHook sets the seam Copy calls at the named points: "before-verify" and
// "after-verify" (the path is the temporary folder), "before-remove", "before-rename" and
// "after-rename" (the path is the target).
func (c *Copier) SetHook(f func(point, path string)) { c.hook = f }

// SetRefCap replaces the 64 MiB cap of a reference list (plan §9.8: a list over
// the real cap is impractical on disk).
func (c *Copier) SetRefCap(n int64) { c.refCap = n }

// SetGit sets the resolved git path directly (a stand-in) and marks the check
// done, so Copy and CheckReferences start exactly that program.
func (c *Copier) SetGit(path string) {
	c.mu.Lock()
	c.git = path
	c.mu.Unlock()
}

// RenameNoReplace and RemoveEmptyDir expose the per-OS functions of plan §5.5
// step 7 to the external tests.
func RenameNoReplace(from, to string) error { return renameNoReplace(from, to) }
func RemoveEmptyDir(path string) error      { return removeEmptyDir(path) }

// ParseRefList exposes the strict grammar; it returns the references, the hash
// length and whether the list was accepted.
func ParseRefList(out []byte, sep byte, skipPeeled bool) (map[string]string, int, bool) {
	l, err := parseRefList(out, sep, skipPeeled)
	return l.refs, l.hashLen, err == nil
}

// SetListTimeouts replaces the overall limits of ls-remote and for-each-ref.
func (c *Copier) SetListTimeouts(ls, fe time.Duration) { c.lsTimeout, c.feTimeout = ls, fe }
