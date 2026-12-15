//go:build unix

package copier_test

import (
	"syscall"
	"testing"
	"time"
)

// descendantsOf returns pid only: the process group is the unit on Unix and the
// tests here are validated on Windows (UC-05 plan §10.1).
func descendantsOf(t testing.TB, pid int) []int { return []int{pid} }

func running(pid int) bool { return syscall.Kill(pid, 0) == nil }

// killWithCode ends the process by itself; the exit code of a killed process is -1.
func killWithCode(t testing.TB, pid int) (wantExit int) {
	t.Helper()
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	return -1
}

func waitGone(pids []int, d time.Duration) []int {
	deadline := time.Now().Add(d)
	for {
		var alive []int
		for _, p := range pids {
			if running(p) {
				alive = append(alive, p)
			}
		}
		if len(alive) == 0 || time.Now().After(deadline) {
			return alive
		}
		time.Sleep(10 * time.Millisecond)
	}
}
