//go:build windows

package copier

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// lockThread: only Linux needs the creating thread to stay (Pdeathsig).
const lockThread = false

// creationFlags: CREATE_NO_WINDOW gives git its own hidden console, so the
// console Ctrl+C, Ctrl+Break and close events of the user's console do not
// reach it (H-4, step zero Z-2); CREATE_SUSPENDED lets the runner assign the
// process to its job before it runs, so every helper starts inside the job
// (D-4, step zero Z-1).
const creationFlags = windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED

// startHooks are the callbacks and test seams of startTree.
type startHooks struct {
	onStart func(pid int)
	// fail forces a failure stage in tests: "assign" or "resume" (Z-1e).
	fail string
}

// procTree is a git process and the job object that holds its whole tree.
type procTree struct {
	pid int
	h   windows.Handle // our handle to the direct child
	job windows.Handle
	// seen are the PIDs of the job read just before it was terminated, so the
	// process objects can be awaited (the active count drops before they are
	// signaled, QA-S4-1).
	seen map[uint32]bool
}

// jobBasicAccounting is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION, which
// golang.org/x/sys/windows does not define.
type jobBasicAccounting struct {
	TotalUserTime, TotalKernelTime                 int64
	ThisPeriodTotalUserTime, ThisPeriodTotalKernel int64
	TotalPageFaultCount, TotalProcesses            uint32
	ActiveProcesses, TotalTerminatedProcesses      uint32
}

// newJob creates a job with kill-on-close. The handle is NOT inheritable.
func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}
	return job, nil
}

// startTree starts cmd suspended, assigns it to a new kill-on-close job, calls
// onStart, then resumes its thread (plan §5.4). On any failure after Start it
// terminates the process (the job, or the process itself when it is not yet in
// one), waits for it and for the job to empty, closes the handles, and returns
// the error with a nil tree: the process never ran, or was ended.
func startTree(cmd *exec.Cmd, hooks startHooks) (*procTree, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: creationFlags}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}
	t := &procTree{pid: cmd.Process.Pid}
	fail := func(stage string, cause error) (*procTree, error) {
		if t.job != 0 && stage != "assign" {
			_ = windows.TerminateJobObject(t.job, 1)
		} else if t.h != 0 {
			_ = windows.TerminateProcess(t.h, 1)
		} else {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		if t.job != 0 {
			t.waitEmpty(emptyJobTimeout)
		}
		t.close()
		return nil, fmt.Errorf("%s: %w", stage, cause)
	}
	// Go does not expose its own process handle: take one by the PID, which
	// cannot be reused while os.Process keeps its handle open until Wait.
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_SET_QUOTA|
		windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(t.pid))
	if err != nil {
		return fail("OpenProcess", err)
	}
	t.h = h
	job, err := newJob()
	if err != nil {
		return fail("job creation", err)
	}
	t.job = job
	if hooks.fail == "assign" {
		_ = windows.CloseHandle(t.job) // forces "invalid handle" at the assignment
		job = 0
	}
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		if hooks.fail == "assign" {
			t.job = 0
		}
		return fail("assign", err)
	}
	if hooks.onStart != nil {
		hooks.onStart(t.pid)
	}
	owner := uint32(t.pid)
	if hooks.fail == "resume" {
		owner = 0xFFFFFFFF // no thread matches
	}
	if n, err := resumeThreads(owner); err != nil || n == 0 {
		if err == nil {
			err = errors.New("no thread resumed")
		}
		return fail("resume", err)
	}
	return t, nil
}

// resumeThreads resumes every thread of the process pid (os.StartProcess
// closes the primary thread handle, so it is found by a thread snapshot).
func resumeThreads(pid uint32) (int, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(snap)
	var te windows.ThreadEntry32
	te.Size = uint32(unsafe.Sizeof(te))
	n := 0
	for err = windows.Thread32First(snap, &te); err == nil; err = windows.Thread32Next(snap, &te) {
		if te.OwnerProcessID != pid {
			continue
		}
		th, oerr := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, te.ThreadID)
		if oerr != nil {
			return n, oerr
		}
		_, rerr := windows.ResumeThread(th)
		_ = windows.CloseHandle(th)
		if rerr != nil {
			return n, rerr
		}
		n++
	}
	return n, nil
}

// terminate ends every process of the job.
func (t *procTree) terminate() {
	if t.job != 0 {
		t.collectPIDs()
		_ = windows.TerminateJobObject(t.job, 1)
	}
}

// jobPIDList is JOBOBJECT_BASIC_PROCESS_ID_LIST with room for 64 processes.
type jobPIDList struct {
	NumberOfAssignedProcesses uint32
	NumberOfProcessIdsInList  uint32
	ProcessIdList             [64]uintptr
}

// collectPIDs remembers the processes that are in the job now.
func (t *procTree) collectPIDs() {
	var l jobPIDList
	err := windows.QueryInformationJobObject(t.job, 3, // JobObjectBasicProcessIdList
		uintptr(unsafe.Pointer(&l)), uint32(unsafe.Sizeof(l)), nil)
	if err != nil && l.NumberOfProcessIdsInList == 0 {
		return
	}
	if t.seen == nil {
		t.seen = map[uint32]bool{}
	}
	for i := uint32(0); i < l.NumberOfProcessIdsInList && i < uint32(len(l.ProcessIdList)); i++ {
		t.seen[uint32(l.ProcessIdList[i])] = true
	}
}

// waitProcesses waits, at most d, until the process objects of every process
// seen in the job are signaled, so none is still running or holding a folder.
func (t *procTree) waitProcesses(d time.Duration) {
	deadline := time.Now().Add(d)
	for pid := range t.seen {
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
		if err != nil {
			continue // already gone
		}
		ms := time.Until(deadline).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		_, _ = windows.WaitForSingleObject(h, uint32(ms))
		_ = windows.CloseHandle(h)
	}
}

// activeProcesses returns the number of processes still in the job.
func (t *procTree) activeProcesses() (uint32, error) {
	var info jobBasicAccounting
	err := windows.QueryInformationJobObject(t.job, windows.JobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil)
	return info.ActiveProcesses, err
}

// waitEmpty waits until the job has no active process, at most d. Wait returns
// before the whole tree has ended (QA-Z5-1): a member can still hold a
// directory of the isolation folder.
func (t *procTree) waitEmpty(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		n, err := t.activeProcesses()
		if err == nil && n == 0 {
			return true
		}
		if err != nil || time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// close releases the handles. Closing the job kills any process still in it.
func (t *procTree) close() {
	if t.h != 0 {
		_ = windows.CloseHandle(t.h)
		t.h = 0
	}
	if t.job != 0 {
		_ = windows.CloseHandle(t.job)
		t.job = 0
	}
}
