//go:build unix

package cli

import (
	"syscall"
	"testing"
)

// AC-14 real SIGINT and SIGTERM on Linux and macOS (plan §8.3): after the
// first display, either signal cancels the view (exit 4, cancel message, no
// set). Runs under CI only (AC-26); compiled and vetted locally.
func TestSelectChildSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			c := newChild(t, childView, "")
			c.start()
			c.displayed()
			if err := c.cmd.Process.Signal(sig); err != nil {
				t.Fatalf("signal: %v", err)
			}
			assertSignalCancel(t, c.wait(""))
		})
	}
}
