//go:build !windows

package cli

import (
	"syscall"
	"testing"
)

// processStamp has no use off Windows: kill(pid, 0) is the check (CI only, D-025).
func processStamp(int) uint64 { return 0 }

// processAlive reports whether the process pid still exists.
func processAlive(pid int, _ uint64) bool { return syscall.Kill(pid, 0) == nil }

// killProcess ends the process pid if it still exists (cleanup).
func killProcess(pid int, stamp uint64) {
	if processAlive(pid, stamp) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

// newProcessGroupAttr: no attribute is needed for a signal sent to the child's pid.
func newProcessGroupAttr() *syscall.SysProcAttr { return nil }

// skipWithoutConsole: signals need no console.
func skipWithoutConsole(*testing.T) {}
