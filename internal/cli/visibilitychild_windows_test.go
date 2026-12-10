package cli

import (
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// clearInheritedCtrlCIgnore restores normal Ctrl+C processing in a child
// process: SetConsoleCtrlHandler(NULL, FALSE) (UC-04 plan §9.1 point 5, D-062,
// QA-S0-7). A process started with CREATE_NEW_PROCESS_GROUP, or from an
// environment that ignores Ctrl+C, inherits a flag that makes it ignore
// Ctrl+C; the step zero spike saw a signal test fail silently because of it.
// Windows applies the flag to Ctrl+C only, not to Ctrl+Break, so the child is
// cleared as a defense: it then handles the console events as a process
// started from a shell does.
func clearInheritedCtrlCIgnore() error {
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler")
	if r, _, err := proc.Call(0, 0); r == 0 {
		return err
	}
	return nil
}

// AC-13 with a real Ctrl+Break on Windows (plan §9.1 point 5): the child runs
// the visibility flow in a new process group, so the parent can send
// CTRL_BREAK_EVENT to it alone, and clears the inherited ignore-Ctrl+C flag
// first (a failure there ends the child with an error, so the test fails, it is
// not skipped). The prompts read a pipe: this proves the signal path, not the
// console read (that is AC-24). Go delivers Ctrl+Break as os.Interrupt, which
// cancels SignalContext's context. Before the accepted answer the result is a
// cancel (exit 4); after it, the batch's (exit 3, never 4). A signal that never
// arrives makes the child hang and the test fail. The event needs a console
// shared by parent and child; without one the test is skipped, which counts as
// not verified (spec AC-13).
func TestVisibilityChildCtrlBreak(t *testing.T) {
	openConsoleInput(t) // skips (not verified) without a console
	for _, st := range visChildSignalStates {
		t.Run(st.name, func(t *testing.T) {
			c := newVisChild(t, st.scenario)
			c.cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
			c.start()
			driveVisChild(c, st.state)
			if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(c.cmd.Process.Pid)); err != nil {
				t.Skipf("AC-13 real Ctrl+Break not verified: GenerateConsoleCtrlEvent failed: %v", err)
			}
			assertVisChildSignal(t, st.state, c.wait(""))
		})
	}
}
