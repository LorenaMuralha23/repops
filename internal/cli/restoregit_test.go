package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Real-git run of the re-publish lines (UC-06 §4.12 item 4, D-064 OQ-9 (a),
// plan §7, AC-15 shell part). The lines run in a real shell against a throwaway
// bare remote. safe.bareRepository=explicit reaches git through the environment
// variables GIT_CONFIG_COUNT, GIT_CONFIG_KEY_0 and GIT_CONFIG_VALUE_0 of the
// shell process, and each test first asks git for the effective value, so a
// setting that did not arrive fails the test instead of passing silently. The
// control run shows that the old "-C" form fails under the same setting.

const explicitEnvNote = "safe.bareRepository=explicit through GIT_CONFIG_COUNT/KEY_0/VALUE_0"

// gitEnv is the environment of a real-git run: no user or system git
// configuration, the explicit setting when explicit is true.
func gitEnv(explicit bool) []string {
	env := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_TERMINAL_PROMPT=0", "MSYS_NO_PATHCONV=1", "MSYS2_ARG_CONV_EXCL=*")
	if explicit {
		env = append(env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.bareRepository", "GIT_CONFIG_VALUE_0=explicit")
	}
	return env
}

func runGitReal(t *testing.T, env []string, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, env
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, errb.String())
	}
	return strings.TrimSpace(out.String())
}

// neutralTemp is a temporary folder whose path has no character the shells
// treat specially (the test name that t.TempDir embeds can have them).
func neutralTemp(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "repops-gitdir-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// gitFixture is a bare copy in a folder called name, with a branch and a tag,
// and an empty bare remote.
func gitFixture(t *testing.T, name string) (copyPath, remote string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("not verified: git is not installed")
	}
	env := gitEnv(false)
	base := neutralTemp(t)
	copyPath = filepath.Join(base, name, "copy.git")
	work := filepath.Join(base, "work")
	remote = filepath.Join(base, "remote.git")
	for _, d := range []string{work, remote, filepath.Dir(copyPath)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runGitReal(t, env, work, "init", "-q", "-b", "main")
	runGitReal(t, env, work, "-c", "user.name=t", "-c", "user.email=t@example.invalid",
		"commit", "-q", "--allow-empty", "-m", "one")
	runGitReal(t, env, work, "branch", "feature/x")
	runGitReal(t, env, work, "tag", "v0")
	runGitReal(t, env, base, "init", "-q", "--bare", remote)
	runGitReal(t, env, base, "clone", "-q", "--bare", work, copyPath)
	return copyPath, remote
}

// requireExplicit fails unless git itself reports the setting.
func requireExplicit(t *testing.T) {
	t.Helper()
	got := runGitReal(t, gitEnv(true), "", "config", "--get", "safe.bareRepository")
	if got != "explicit" {
		t.Fatalf("%s did not reach git: effective value %q", explicitEnvNote, got)
	}
}

// remoteRefs lists the references of the remote, sorted by git.
func remoteRefs(t *testing.T, remote string) string {
	return runGitReal(t, gitEnv(false), "", "--git-dir="+remote, "for-each-ref", "--format=%(refname)")
}

const wantRemoteRefs = "refs/heads/feature/x\nrefs/heads/main\nrefs/tags/v0"

// The control: under the setting the old form fails and the new one works.
func TestRepublishControlUnderExplicit(t *testing.T) {
	copyPath, remote := gitFixture(t, "with space")
	requireExplicit(t)
	old := exec.Command("git", "-C", copyPath, "push", remote, "--all")
	old.Env = gitEnv(true)
	out, err := old.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "safe.bareRepository") {
		t.Fatalf("the -C control did not fail on safe.bareRepository: err %v\n%s", err, out)
	}
	if got := remoteRefs(t, remote); got != "" {
		t.Fatalf("the failed control pushed: %q", got)
	}
	runGitReal(t, gitEnv(true), "", "--git-dir="+copyPath, "push", "-q", remote, "--all")
	runGitReal(t, gitEnv(true), "", "--git-dir="+copyPath, "push", "-q", remote, "--tags")
	if got := remoteRefs(t, remote); got != wantRemoteRefs {
		t.Fatalf("remote references %q, want %q", got, wantRemoteRefs)
	}
}

// pushLines are the two re-publish lines for the path, with the remote written
// as a double-quoted path. ok is false when the remote cannot be.
func pushLines(t *testing.T, goos, copyPath, remote string) []string {
	t.Helper()
	rq, rk := quotePath(goos, remote, remote)
	if rk != quoteWindowsDouble && rk != quotePOSIX {
		t.Skip("not verified: the throwaway remote path cannot be written in the double-quoted form")
	}
	lines, _ := commandLines(t, goos, copyPath)
	return []string{
		strings.Replace(lines[1], "NEW_REMOTE_URL", rq, 1),
		strings.Replace(lines[2], "NEW_REMOTE_URL", rq, 1),
	}
}

// windowsCopyNames are folder names that give each Windows quote form.
var windowsCopyNames = []string{"with space", "a'b c", "a$b c", "a%b c", "a`b c", "caf\u00e9 \u4e2d"}

func TestRepublishInPowerShellUnderExplicit(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("not verified: the Windows forms are run on Windows only")
	}
	for _, program := range []string{"pwsh", "powershell"} {
		path, err := exec.LookPath(program)
		if err != nil {
			t.Run(program, func(t *testing.T) { t.Skip("not verified: " + program + " is not installed") })
			continue
		}
		for _, name := range windowsCopyNames {
			t.Run(fmt.Sprintf("%s/%q", program, name), func(t *testing.T) {
				copyPath, remote := gitFixture(t, name)
				requireExplicit(t)
				var script []string
				for _, l := range pushLines(t, "windows", copyPath, remote) {
					script = append(script, l, "if ($LASTEXITCODE -ne 0) { exit 1 }")
				}
				file := filepath.Join(neutralTemp(t), "push.ps1")
				body := append([]byte{0xef, 0xbb, 0xbf}, []byte(strings.Join(script, "\r\n")+"\r\n")...)
				if err := os.WriteFile(file, body, 0o644); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(path, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file)
				cmd.Env = gitEnv(true)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("shell failed: %v\n%s", err, out)
				}
				if got := remoteRefs(t, remote); got != wantRemoteRefs {
					t.Errorf("remote references %q, want %q", got, wantRemoteRefs)
				}
			})
		}
	}
}

func TestRepublishInCmdUnderExplicit(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("not verified: cmd exists on Windows only")
	}
	// The double-quoted form only: the others are PowerShell only.
	for _, name := range []string{"with space", "a'b c", "caf\u00e9 \u4e2d"} {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			copyPath, remote := gitFixture(t, name)
			requireExplicit(t)
			for _, l := range pushLines(t, "windows", copyPath, remote) {
				cmd := cmdCommand(l)
				cmd.Env = gitEnv(true)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("cmd failed on %s: %v\n%s", l, err, out)
				}
			}
			if got := remoteRefs(t, remote); got != wantRemoteRefs {
				t.Errorf("remote references %q, want %q", got, wantRemoteRefs)
			}
		})
	}
}

func TestRepublishInShUnderExplicit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not verified: Git's sh on Windows needs MSYS paths, which the POSIX form (a path from the root) does not describe")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("not verified: sh is not installed")
	}
	for _, name := range []string{"with space", "a'b c", "a$b c", "a`b c", "caf\u00e9 \u4e2d"} {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			copyPath, remote := gitFixture(t, name)
			requireExplicit(t)
			script := "set -e\n" + strings.Join(pushLines(t, "linux", copyPath, remote), "\n") + "\n"
			file := filepath.Join(neutralTemp(t), "push.sh")
			if err := os.WriteFile(file, []byte(script), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(sh, file)
			cmd.Env = gitEnv(true)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("sh failed: %v\n%s", err, out)
			}
			if got := remoteRefs(t, remote); got != wantRemoteRefs {
				t.Errorf("remote references %q, want %q", got, wantRemoteRefs)
			}
		})
	}
}
