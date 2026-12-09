//go:build unix

package cli

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// AC-23 and S-10 with real SIGINT and SIGTERM (Linux and macOS): the report
// reaches standard output, the exit status follows section 5, and a second
// signal changes nothing. Runs under CI only (AC-25); compiled and vetted
// locally.
func TestBatchChildSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			testBatchChildInterrupt(t, func(*batchChild) {}, func(t *testing.T, c *batchChild) {
				if err := c.cmd.Process.Signal(sig); err != nil {
					t.Fatalf("signal: %v", err)
				}
			})
		})
	}
}

// AC-30, plan §6.7 (D-7): the parent closes the read end of the child's standard
// error in the middle of the batch. The write to the closed pipe fails with
// EPIPE instead of killing the child with SIGPIPE: the report reaches standard
// output and the exit status follows the outcomes. Runs under CI only.
func TestBatchChildClosedStandardError(t *testing.T) {
	c := newBatchChild(t, childBatchInFlight)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	c.cmd.Stderr = pw
	c.start()
	pw.Close() // the child holds the only write end
	c.ready()
	pr.Close() // nobody reads standard error any more
	c.release()
	select {
	case <-c.done:
	case <-time.After(4 * watchdogDeadline):
		t.Fatal("the child did not end")
	}
	if ws, ok := c.cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		t.Fatalf("the child was killed by %v", ws.Signal())
	}
	if code := c.cmd.ProcessState.ExitCode(); code != ExitPartial {
		t.Fatalf("exit %d, want 3", code)
	}
	out := c.stdout.String()
	if !strings.Contains(out, "Stopped: output failed") || !strings.Contains(out, "Succeeded (2)") ||
		!strings.Contains(out, "Not executed (not started) (1)") {
		t.Errorf("report:\n%s", out)
	}
	c.checkClean(childResult{stdout: out})
}
