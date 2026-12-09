//go:build unix

package cli

import (
	"os"
	"os/signal"
	"syscall"
)

// holdSIGPIPE makes a write to a closed standard output or error return EPIPE
// instead of ending the process with SIGPIPE, until the returned function is
// called (UC-06 plan §6.7, D-7). Notify, not Ignore: an ignored signal would be
// inherited by the git child. The channel is never read.
func holdSIGPIPE() (release func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGPIPE)
	return func() { signal.Stop(ch) }
}
