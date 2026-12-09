package cli

import (
	"os/exec"
	"syscall"
	"testing"
)

// cmdCommand runs line as typed in cmd: /s strips the outer quotes and the rest
// is parsed by cmd itself; /d skips AutoRun, /v:off turns delayed expansion off.
func cmdCommand(line string) *exec.Cmd {
	c := exec.Command("cmd.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /s /c "` + line + `"`}
	return c
}

// QA-V101: the recorded limitation of plan 7.1. With delayed expansion turned
// on (cmd /v:on, or the registry setting), cmd expands "!name!" even inside
// double quotes, so the path reaches git changed. RepOps cannot see that
// setting; the test documents the behavior so that a change in cmd shows.
func TestRestoreCommandInCmdWithDelayedExpansionIsChanged(t *testing.T) {
	env := newShellEnv(t)
	path := `C:\backups\x!PATH!y`
	quoted, kind := quotePath("windows", path, sanitizing(path))
	if kind != quoteWindowsDouble {
		t.Fatalf("kind %d, want the double-quoted form", kind)
	}
	c := exec.Command("cmd.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:on /s /c "` + commandLines(quoted)[0] + `"`}
	c.Dir, c.Env = env.work, env.env
	out, err := c.Output()
	if err != nil {
		t.Fatalf("cmd failed: %v", err)
	}
	got := received(string(out))
	if len(got) != 3 || got[1] == path {
		t.Fatalf("git received %q: with delayed expansion on, the path was expected to be changed", got)
	}
}
