package cli

import (
	"os/exec"
	"syscall"
)

// cmdCommand runs line as typed in cmd: /s strips the outer quotes and the rest
// is parsed by cmd itself; /d skips AutoRun, /v:off turns delayed expansion off.
func cmdCommand(line string) *exec.Cmd {
	c := exec.Command("cmd.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /s /c "` + line + `"`}
	return c
}
