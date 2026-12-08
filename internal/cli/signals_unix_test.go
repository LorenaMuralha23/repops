//go:build unix

package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"
)

// D-5, plan §6.2 step 1: SignalContext is cancelled by SIGINT and by
// SIGTERM. Unix only: Go cannot send these signals to a process on Windows,
// where the subscription is checked by review (QA-S3-17). Runs under CI.
func TestSignalContextCancels(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			ctx, stop := SignalContext(context.Background())
			defer stop()
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(watchdogDeadline):
				t.Fatalf("%v did not cancel the context", sig)
			}
		})
	}
}

// Plan §6.2 step 2, QA-V51: the runner disables the UI library's own signal
// handler, so the run context is the only signal path. A SIGINT that does
// not cancel the run context leaves the view open; with the library's
// handler it would end the view (tea.InterruptMsg). A test-owned
// subscription keeps the process alive. Unix only (CI).
func TestViewHasNoSignalHandlerOfItsOwn(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT)
	defer signal.Stop(sigs)
	r := startView(t, viewF3(), 80, 24)
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sigs:
	case <-time.After(watchdogDeadline):
		t.Fatal("SIGINT was not delivered")
	}
	time.Sleep(200 * time.Millisecond) // time for a library handler to act
	r.stillOpen()
	r.probe()
	r.send(keyCtrlC)
	if res := r.wait(); res.ending != endingCancel {
		t.Fatalf("ending %v, want cancel", res.ending)
	}
}
