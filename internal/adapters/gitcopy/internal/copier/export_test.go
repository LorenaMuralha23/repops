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
