//go:build unix

package cli

import (
	"syscall"
	"testing"
)

// AC-13 with real SIGINT and SIGTERM on Linux and macOS: in the view, at each
// prompt, a cancel with exit 4 (OQ-1: one rule for every signal before the
// accepted answer); after it, the batch's result. Runs under CI only (AC-26);
// compiled and vetted locally.
func TestVisibilityChildSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for _, st := range visChildSignalStates {
			t.Run(sig.String()+"/"+st.name, func(t *testing.T) {
				c := newVisChild(t, st.scenario)
				c.start()
				driveVisChild(c, st.state)
				if err := c.cmd.Process.Signal(sig); err != nil {
					t.Fatalf("signal: %v", err)
				}
				assertVisChildSignal(t, st.state, c.wait(""))
			})
		}
	}
}
