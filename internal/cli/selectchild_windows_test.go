package cli

import (
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// AC-14 real Ctrl+Break on Windows (plan §6.2 "How AC-14 drives each path",
// §8.3): the child runs in a new process group, so the parent can send
// CTRL_BREAK_EVENT to it alone. Ctrl+Break is always a signal (raw mode
// does not turn it into a key); Go delivers it as os.Interrupt, which
// cancels SignalContext's context: after the first display that is a
// cancel (exit 4, cancel message, no set). The event needs a console
// shared by parent and child; without one the test is skipped, which
// counts as not verified (spec AC-14).
func TestSelectChildCtrlBreak(t *testing.T) {
	openConsoleInput(t) // skips (not verified) without a console
	c := newChild(t, childView, "")
	c.cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	c.start()
	c.displayed()
	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(c.cmd.Process.Pid)); err != nil {
		t.Skipf("AC-14 real Ctrl+Break not verified: GenerateConsoleCtrlEvent failed: %v", err)
	}
	assertSignalCancel(t, c.wait(""))
}
