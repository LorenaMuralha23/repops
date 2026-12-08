package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// discardInput drops terminal input received but not read yet (S-11, plan
// §6.4): tcflush(fd, TCIFLUSH). It fails harmlessly when f is not a
// terminal. Behavior verified only under CI or a manual check (spec §10).
func discardInput(f *os.File) {
	_ = unix.IoctlSetInt(int(f.Fd()), unix.TCFLSH, unix.TCIFLUSH)
}
