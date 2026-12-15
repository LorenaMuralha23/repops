//go:build windows

package copier

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// QA-Z5-5: git must be started in its own hidden console and suspended, so the
// console events of the user's console never reach it and it joins its job
// before it runs.
func TestCreationFlags(t *testing.T) {
	if creationFlags&windows.CREATE_NO_WINDOW == 0 || creationFlags&windows.CREATE_SUSPENDED == 0 {
		t.Fatalf("creation flags = %#x", creationFlags)
	}
	if creationFlags&^uint32(windows.CREATE_NO_WINDOW|windows.CREATE_SUSPENDED) != 0 {
		t.Fatalf("unexpected extra creation flags: %#x", creationFlags)
	}
}

func TestJobHandleIsNotInheritable(t *testing.T) {
	job, err := newJob()
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(job)
	var flags uint32
	r, _, e := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetHandleInformation").Call(uintptr(job), uintptr(unsafe.Pointer(&flags)))
	if r == 0 {
		t.Fatal(e)
	}
	if flags&windows.HANDLE_FLAG_INHERIT != 0 {
		t.Fatal("the job handle is inheritable")
	}
}

// Step zero Z-1 (kill-on-close): when RepOps itself ends, the system closes the
// job handle and ends every process of the job. Closing the handle here is the
// same event.
func TestClosingTheJobEndsItsProcesses(t *testing.T) {
	path := MakeStandin(t, t.TempDir(), "standin-git", map[string]string{"sleep": "60"})
	cmd := exec.Command(path)
	tree, err := startTree(cmd, startHooks{})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
		t.Fatal("the process ended by itself")
	case <-time.After(500 * time.Millisecond):
	}
	if n, err := tree.activeProcesses(); err != nil || n < 1 {
		t.Fatalf("active processes = %d, %v", n, err)
	}
	tree.close() // the job handle closes, as when RepOps is killed
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the process survived the closing of its job")
	}
}

// QA-S4-1: a folder that a process still holds (a Windows sharing violation) is
// removed once the holder lets go, within the bound; when it never does, the
// removal reports that the folder is left.
func TestRemoveRetriesWhileTheFolderIsHeld(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hold    time.Duration
		removed bool
	}{{"released", 300 * time.Millisecond, true}, {"never released", removeRetryBound + time.Second, false}} {
		t.Run(tc.name, func(t *testing.T) {
			iso := &isolation{dir: filepath.Join(t.TempDir(), "repops-git-held")}
			if err := os.MkdirAll(iso.dir, 0o700); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(iso.dir, "held")) // open without share-delete
			if err != nil {
				t.Fatal(err)
			}
			go func() {
				time.Sleep(tc.hold)
				f.Close()
			}()
			defer f.Close()
			start := time.Now()
			got := removeWithRetry(iso)
			if got != tc.removed {
				t.Fatalf("removeWithRetry = %v after %s, want %v", got, time.Since(start), tc.removed)
			}
			_, statErr := os.Stat(iso.dir)
			if (statErr != nil) != tc.removed {
				t.Fatalf("folder state does not match the report: %v", statErr)
			}
			if tc.removed && time.Since(start) < 250*time.Millisecond {
				t.Fatal("removed while it was still held")
			}
		})
	}
}

// QA-S4-1: the process objects of the job's processes are awaited, not only the
// job's active count.
func TestWaitProcessesAwaitsTheSeenProcesses(t *testing.T) {
	path := MakeStandin(t, t.TempDir(), "standin-git", map[string]string{"sleep": "2"})
	cmd := exec.Command(path)
	tree, err := startTree(cmd, startHooks{})
	if err != nil {
		t.Fatal(err)
	}
	defer tree.close()
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	tree.collectPIDs()
	if !tree.seen[uint32(tree.pid)] {
		t.Fatalf("the direct process is not in the list: %v", tree.seen)
	}
	start := time.Now()
	tree.waitProcesses(10 * time.Second)
	if d := time.Since(start); d < 1*time.Second || d > 9*time.Second {
		t.Fatalf("waited %s for a process that runs about 2 s", d)
	}
	if running(tree.pid) {
		t.Fatal("the process is still running")
	}
	<-done
}

func running(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, 0)
	return ev == uint32(windows.WAIT_TIMEOUT)
}

// terminate remembers the job's processes before ending them, so finish can
// await their process objects afterwards.
func TestTerminateRemembersTheJobsProcesses(t *testing.T) {
	path := MakeStandin(t, t.TempDir(), "standin-git", map[string]string{"sleep": "30"})
	cmd := exec.Command(path)
	tree, err := startTree(cmd, startHooks{})
	if err != nil {
		t.Fatal(err)
	}
	defer tree.close()
	tree.terminate()
	_ = cmd.Wait()
	if !tree.seen[uint32(tree.pid)] {
		t.Fatalf("seen = %v, want the direct process", tree.seen)
	}
}
