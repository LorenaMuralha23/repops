package copier

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

func lookPathGit(file string) (string, error) { return exec.LookPath(file) }

var versionPattern = regexp.MustCompile(`^git version (\d+)\.(\d+)`)

// resolveGit finds git and refuses what is not an absolute path (plan §5.2).
// Any lookup error is "missing", including exec.ErrDot (a git in the working
// folder, QA-P5-5, step zero Z-7). On Windows the file must be an .exe,
// compared ASCII case-insensitively (LookPath can return ".EXE", QA-P5-16).
func (c *Copier) resolveGit() (string, error) {
	p, err := c.lookPath("git")
	if err != nil {
		return "", fmt.Errorf("%w: %v", ports.ErrGitMissing, err)
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("%w: not an absolute path", ports.ErrGitMissing)
	}
	if c.goos == "windows" && !strings.EqualFold(filepath.Ext(p), ".exe") {
		return "", fmt.Errorf("%w: not an .exe", ports.ErrGitMissing)
	}
	return p, nil
}

// parseGitVersion returns the major and minor numbers of "git --version".
func parseGitVersion(out string) (major, minor int, ok bool) {
	m := versionPattern.FindStringSubmatch(out)
	if m == nil {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(m[1])
	minor, err2 := strconv.Atoi(m[2])
	return major, minor, err1 == nil && err2 == nil
}

// CheckGit resolves git and checks its version once per Copier (plan §5.2,
// ADR-0006 item 1). A success is cached; a failure is retried at the next call,
// and an interrupted check is neither reported as a failure of git nor cached.
// It runs "git --version" with the full isolation, from an empty working folder
// in the temporary location, with a 30 s timeout. The resolved absolute path
// is the only git the copier ever starts.
func (c *Copier) CheckGit(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.git != "" {
		return nil
	}
	path, err := c.resolveGit()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	res := c.run(ctx, runSpec{git: path, args: []string{"--version"}, timeout: c.versionTimeout,
		stdoutCap: smallStdoutCap})
	if res.ctxDone {
		return ctx.Err()
	}
	switch {
	case res.launchErr != nil:
		return fmt.Errorf("%w: %v", ports.ErrGitMissing, res.launchErr)
	case res.timedOut:
		return fmt.Errorf("%w: git --version timed out", ports.ErrGitMissing)
	case res.exitCode != 0 || res.stdoutOver:
		return fmt.Errorf("%w: git --version failed", ports.ErrGitMissing)
	}
	major, minor, ok := parseGitVersion(string(res.stdout))
	if !ok {
		return fmt.Errorf("%w: unexpected git --version output", ports.ErrGitMissing)
	}
	if major < ports.MinGitMajor || (major == ports.MinGitMajor && minor < ports.MinGitMinor) {
		return &ports.GitTooOldError{Found: fmt.Sprintf("%d.%d", major, minor)}
	}
	c.git = path
	return nil
}
