package cli

import (
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// processStamp is the creation time of a process, so that a process id that the
// system has reused for another process is not mistaken for the one that was
// started (AC-28: "no git process of the run remains"). 0 when it cannot be read.
func processStamp(pid int) uint64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0
	}
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime)
}

// processAlive reports whether the process pid, created at stamp, still runs.
func processAlive(pid int, stamp uint64) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	if stamp != 0 && processStamp(pid) != stamp {
		return false // the id belongs to another process now
	}
	var code uint32
	return windows.GetExitCodeProcess(h, &code) == nil && code == 259 // STILL_ACTIVE
}

// killProcess ends the process pid, created at stamp, if it still runs (cleanup).
func killProcess(pid int, stamp uint64) {
	if !processAlive(pid, stamp) {
		return
	}
	if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid)); err == nil {
		_ = windows.TerminateProcess(h, 1)
		_ = windows.CloseHandle(h)
	}
}

// newProcessGroupAttr starts a child in its own process group, so the parent can
// send CTRL_BREAK_EVENT to it alone.
func newProcessGroupAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

// skipWithoutConsole skips (not verified) when the run has no console.
func skipWithoutConsole(t *testing.T) { openConsoleInput(t) }
