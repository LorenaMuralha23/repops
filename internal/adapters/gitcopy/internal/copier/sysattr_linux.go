//go:build linux

package copier

import "syscall"

// lockThread: Pdeathsig follows the creating thread (go.dev/issue/27505), so
// the goroutine that starts git holds its thread until Wait returns (QA-P5-7).
const lockThread = true

func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}
