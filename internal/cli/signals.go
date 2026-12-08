package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// SignalContext returns a context cancelled by os.Interrupt (Ctrl+C outside
// raw mode, Ctrl+Break on Windows) and SIGTERM (kill on Linux and macOS; a
// console close, logoff or shutdown on Windows) (UC-03 plan §6.2, D-5).
// Every signal therefore takes one path, the run context; the subscription
// stays active until stop is called, so a second signal never takes the
// runtime's default path while the terminal is being restored.
func SignalContext(parent context.Context) (ctx context.Context, stop context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
}
