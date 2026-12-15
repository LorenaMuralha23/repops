//go:build windows

package copier_test

import (
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// descendantsOf returns pid and its descendants, by a process snapshot.
func descendantsOf(t testing.TB, pid int) []int {
	t.Helper()
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snap)
	parent := map[uint32]uint32{}
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		parent[pe.ProcessID] = pe.ParentProcessID
	}
	out := []int{pid}
	for i := 0; i < len(out); i++ {
		for child, par := range parent {
			if int(par) == out[i] && int(child) != out[i] {
				seen := false
				for _, o := range out {
					if o == int(child) {
						seen = true
					}
				}
				if !seen {
					out = append(out, int(child))
				}
			}
		}
	}
	return out
}

// running reports whether the process pid is still running (a PID may be
// reused, so callers check promptly).
func running(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, err := windows.WaitForSingleObject(h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

// killWithCode ends the process by itself with a recognizable exit code, so a
// test can tell its own kill from RepOps' (which uses exit code 1).
func killWithCode(t testing.TB, pid int) (wantExit int) {
	t.Helper()
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		t.Fatalf("OpenProcess: %v", err)
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 77); err != nil {
		t.Fatalf("TerminateProcess: %v", err)
	}
	return 77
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
