package cli

import (
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// AC-23 and S-10 with real Ctrl+Break on Windows: the child runs in a new
// process group, so the parent can send CTRL_BREAK_EVENT to it alone. The event
// needs a console shared by parent and child; without one the test is skipped,
// which counts as not verified (spec AC-23).
func TestBatchChildCtrlBreak(t *testing.T) {
	openConsoleInput(t) // skips (not verified) without a console
	testBatchChildInterrupt(t, func(c *batchChild) {
		c.cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	}, func(t *testing.T, c *batchChild) {
		if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(c.cmd.Process.Pid)); err != nil {
			t.Skipf("AC-23 real Ctrl+Break not verified: GenerateConsoleCtrlEvent failed: %v", err)
		}
	})
}
