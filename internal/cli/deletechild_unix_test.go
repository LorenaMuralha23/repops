//go:build unix

package cli

import (
	"path/filepath"
	"syscall"
	"testing"
)

// AC-28 with real SIGINT and SIGTERM on Linux and macOS. Runs under CI only
// (AC-36); compiled and vetted locally.
func TestDeleteRealChildSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			testDeleteRealChildInterrupt(t, false, func(*delRealChild) {}, func(t *testing.T, c *delRealChild) error {
				return c.cmd.Process.Signal(sig)
			})
		})
	}
}

// AC-13 with real SIGINT and SIGTERM on Linux and macOS (CI only, AC-36).
func TestDeleteFlowChildSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for _, st := range delChildSignalStates {
			t.Run(sig.String()+"/"+st.name, func(t *testing.T) {
				folder := filepath.Join(t.TempDir(), "gh")
				c := newDelFlowChild(t, st.scenario)
				c.start()
				driveDelChild(c, st.state, folder)
				if err := c.cmd.Process.Signal(sig); err != nil {
					t.Fatalf("signal: %v", err)
				}
				assertDelChildSignal(t, c, st.state, folder, c.wait(""))
			})
		}
	}
}
