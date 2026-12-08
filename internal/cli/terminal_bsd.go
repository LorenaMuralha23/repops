//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// fread is FREAD from <sys/fcntl.h>: TIOCFLUSH with it flushes the input
// queue only. x/sys/unix does not define it. Hypothesis until CI: its value
// is 1 on these systems (plan §6.4).
const fread = 0x1

// discardInput drops terminal input received but not read yet (S-11, plan
// §6.4): ioctl(fd, TIOCFLUSH, &FREAD). It fails harmlessly when f is not a
// terminal. Behavior verified only under CI or a manual check (spec §10).
func discardInput(f *os.File) {
	_ = unix.IoctlSetPointerInt(int(f.Fd()), unix.TIOCFLUSH, fread)
}
