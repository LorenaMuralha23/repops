package cli

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// AC-28 with a real Ctrl+Break on Windows: the child runs in a new process group,
// so the parent can send CTRL_BREAK_EVENT to it alone, and it has cleared the
// inherited ignore-Ctrl+C flag (a failure there ends the child, so the test fails).
// The event needs a console shared by parent and child; without one the test is
// skipped, which counts as not verified (spec AC-28). git runs with its own hidden
// console (CREATE_NO_WINDOW), so the event reaches RepOps only: RepOps ends git.
// Run twice: as the child is, and with the process job of D-069 (1) in place, to
// show that the job changes nothing of the console behavior.
func TestDeleteRealChildCtrlBreak(t *testing.T) {
	skipWithoutConsole(t)
	for _, selfJob := range []bool{false, true} {
		name := "without the process job"
		if selfJob {
			name = "with the process job"
		}
		t.Run(name, func(t *testing.T) {
			testDeleteRealChildInterrupt(t, selfJob, func(c *delRealChild) {
				c.cmd.SysProcAttr = newProcessGroupAttr()
			}, func(t *testing.T, c *delRealChild) error {
				return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(c.cmd.Process.Pid))
			})
		})
	}
}

// AC-13 with a real Ctrl+Break on Windows: the delete command in a child in a new
// process group (and the ignore-Ctrl+C flag cleared). In the view and at each
// prompt a cancel with exit 4; after the accepted answer the batch's result, exit
// 3, never 4. Without a console the test is skipped: not verified (spec AC-13).
func TestDeleteFlowChildCtrlBreak(t *testing.T) {
	skipWithoutConsole(t)
	for _, st := range delChildSignalStates {
		t.Run(st.name, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "gh")
			c := newDelFlowChild(t, st.scenario)
			c.cmd.SysProcAttr = newProcessGroupAttr()
			c.start()
			driveDelChild(c, st.state, folder)
			if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(c.cmd.Process.Pid)); err != nil {
				t.Skipf("AC-13 real Ctrl+Break not verified: GenerateConsoleCtrlEvent failed: %v", err)
			}
			assertDelChildSignal(t, c, st.state, folder, c.wait(""))
		})
	}
}
