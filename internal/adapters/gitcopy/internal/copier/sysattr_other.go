//go:build unix && !linux

package copier

import "syscall"

// lockThread: only Linux has Pdeathsig. macOS has no equivalent, so a SIGKILL
// of RepOps can leave the group running (spec §10 limitation).
const lockThread = false

func sysProcAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
