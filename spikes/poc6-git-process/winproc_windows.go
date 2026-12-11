//go:build windows

package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")

	pIsProcessInJob        = kernel32.NewProc("IsProcessInJob")
	pSetConsoleCtrlHandler = kernel32.NewProc("SetConsoleCtrlHandler")
	pGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	pGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	pGetHandleInformation  = kernel32.NewProc("GetHandleInformation")
	pWriteConsoleInput     = kernel32.NewProc("WriteConsoleInputW")
	pPostMessage           = user32.NewProc("PostMessageW")
	pGetWindow             = user32.NewProc("GetWindow")
)

// failMode forces a failure path of startInJob (Z-1e).
type failMode int

const (
	failNone   failMode = iota
	failAssign          // the job handle is closed before the assignment
	failResume          // no thread is found to resume
	failLeak            // like failResume, but the process is NOT terminated (control only)
)

// jobProc is a process started suspended, assigned to a kill-on-close job,
// then resumed. The job handle is not inheritable unless inheritJob is set.
type jobProc struct {
	cmd     *exec.Cmd
	h       windows.Handle // our own handle to the direct child (SYNCHRONIZE, TERMINATE, SET_QUOTA, QUERY)
	job     windows.Handle
	started time.Time
	waitErr chan error
}

func newJob(inheritable bool) (windows.Handle, error) {
	var sa *windows.SecurityAttributes
	if inheritable {
		sa = &windows.SecurityAttributes{InheritHandle: 1}
		sa.Length = uint32(unsafe.Sizeof(*sa))
	}
	job, err := windows.CreateJobObject(sa, nil)
	if err != nil {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}
	return job, nil
}

// handleInherit reports the HANDLE_FLAG_INHERIT bit of h.
func handleInherit(h windows.Handle) (bool, error) {
	var flags uint32
	r, _, e := pGetHandleInformation.Call(uintptr(h), uintptr(unsafe.Pointer(&flags)))
	if r == 0 {
		return false, e
	}
	return flags&windows.HANDLE_FLAG_INHERIT != 0, nil
}

// startInJob starts cmd with CREATE_SUSPENDED|extraFlags, assigns it to a new
// kill-on-close job, then resumes its thread(s) found by a thread snapshot.
// On any failure after Start it terminates the process (the job, or the
// process if it is not in the job yet) and waits for it.
func startInJob(cmd *exec.Cmd, extraFlags uint32, inheritJob bool, fm failMode) (*jobProc, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | extraFlags}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}
	pid := uint32(cmd.Process.Pid)
	p := &jobProc{cmd: cmd, started: time.Now(), waitErr: make(chan error, 1)}
	kill := func(stage string, cause error) error {
		if p.job != 0 && stage != "assign" {
			_ = windows.TerminateJobObject(p.job, 1)
		} else if p.h != 0 {
			_ = windows.TerminateProcess(p.h, 1)
		} else {
			_ = cmd.Process.Kill()
		}
		werr := cmd.Wait()
		if p.h != 0 {
			windows.CloseHandle(p.h)
		}
		if p.job != 0 {
			windows.CloseHandle(p.job)
		}
		return fmt.Errorf("%s failed (%v); process terminated, Wait=%v", stage, cause, werr)
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_SET_QUOTA|
		windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return nil, kill("OpenProcess", err)
	}
	p.h = h
	job, err := newJob(inheritJob)
	if err != nil {
		return nil, kill("job creation", err)
	}
	p.job = job
	if fm == failAssign {
		windows.CloseHandle(p.job)
		p.job = 0
		job = 0
	}
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return nil, kill("assign", err)
	}
	owner := pid
	if fm == failResume || fm == failLeak {
		owner = 0xFFFFFFFF // no thread matches: simulates a resume failure
	}
	n, err := resumeThreads(owner)
	if err == nil && n == 0 {
		err = errors.New("no thread resumed")
	}
	if err != nil {
		if fm == failLeak {
			return p, fmt.Errorf("resume failed (%v); process left suspended (control)", err)
		}
		return nil, kill("resume", err)
	}
	go func() { p.waitErr <- cmd.Wait() }()
	return p, nil
}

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
		windows.CloseHandle(th)
		if rerr != nil {
			return n, rerr
		}
		n++
	}
	return n, nil
}

func (p *jobProc) close() {
	if p.h != 0 {
		windows.CloseHandle(p.h)
	}
	if p.job != 0 {
		windows.CloseHandle(p.job)
	}
}

// waitTimeout waits for the process to end.
func (p *jobProc) waitTimeout(d time.Duration) (error, bool) {
	select {
	case err := <-p.waitErr:
		return err, true
	case <-time.After(d):
		return nil, false
	}
}

func inJob(h, job windows.Handle) (bool, error) {
	var b int32
	r, _, e := pIsProcessInJob.Call(uintptr(h), uintptr(job), uintptr(unsafe.Pointer(&b)))
	if r == 0 {
		return false, e
	}
	return b != 0, nil
}

// selfInAnyJob reports whether this process is in any job.
func selfInAnyJob() string {
	b, err := inJob(windows.CurrentProcess(), 0)
	if err != nil {
		return "error: " + err.Error()
	}
	return fmt.Sprint(b)
}

// member is one process of a tree.
type member struct {
	PID, PPID uint32
	Exe       string // snapshot image name
	Image     string // full path (scrubbed when printed)
	h         windows.Handle
}

func snapshotProcs() (map[uint32]windows.ProcessEntry32, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	out := map[uint32]windows.ProcessEntry32{}
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		out[pe.ProcessID] = pe
	}
	return out, nil
}

// tree returns root and its descendants, with an open SYNCHRONIZE handle each.
func tree(root uint32) ([]*member, error) {
	procs, err := snapshotProcs()
	if err != nil {
		return nil, err
	}
	var out []*member
	queue := []uint32{root}
	seen := map[uint32]bool{}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		pe, ok := procs[pid]
		if !ok {
			continue
		}
		m := &member{PID: pid, PPID: pe.ParentProcessID, Exe: windows.UTF16ToString(pe.ExeFile[:])}
		if h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
			m.h = h
			buf := make([]uint16, 1024)
			n := uint32(len(buf))
			if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
				m.Image = windows.UTF16ToString(buf[:n])
			}
		}
		out = append(out, m)
		var kids []uint32
		for cpid, c := range procs {
			if c.ParentProcessID == pid && cpid != pid {
				kids = append(kids, cpid)
			}
		}
		sort.Slice(kids, func(i, j int) bool { return kids[i] < kids[j] })
		queue = append(queue, kids...)
	}
	return out, nil
}

func closeTree(ms []*member) {
	for _, m := range ms {
		if m.h != 0 {
			windows.CloseHandle(m.h)
		}
	}
}

func hasExe(ms []*member, exe string) bool {
	for _, m := range ms {
		if strings.EqualFold(m.Exe, exe) {
			return true
		}
	}
	return false
}

// waitTree waits until git-remote-https.exe is in the tree of root.
func waitTree(root uint32, d time.Duration) ([]*member, error) {
	deadline := time.Now().Add(d)
	for {
		ms, err := tree(root)
		if err == nil && hasExe(ms, "git-remote-https.exe") {
			return ms, nil
		}
		closeTree(ms)
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("git-remote-https.exe did not appear within %v", d)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func alive(h windows.Handle) bool {
	if h == 0 {
		return false
	}
	ev, err := windows.WaitForSingleObject(h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

func exitCode(h windows.Handle) string {
	var c uint32
	if err := windows.GetExitCodeProcess(h, &c); err != nil {
		return "?"
	}
	return fmt.Sprintf("0x%X", c)
}

// describeTree prints each member with its job membership.
func describeTree(ms []*member, jobs map[string]windows.Handle) string {
	var b strings.Builder
	for _, m := range ms {
		fmt.Fprintf(&b, "    pid=%d ppid=%d exe=%s image=%s", m.PID, m.PPID, m.Exe, shortImage(m.Image))
		names := make([]string, 0, len(jobs))
		for n := range jobs {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			in, err := inJob(m.h, jobs[n])
			if err != nil {
				fmt.Fprintf(&b, " in%s=err(%v)", n, err)
			} else {
				fmt.Fprintf(&b, " in%s=%v", n, in)
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// shortImage keeps the last three path elements (enough to tell cmd\git.exe
// from mingw64\bin\git.exe) without printing a personal path.
func shortImage(p string) string {
	if p == "" {
		return "(unknown)"
	}
	parts := strings.Split(filepath.ToSlash(p), "/")
	if len(parts) > 3 {
		parts = parts[len(parts)-3:]
	}
	return ".../" + strings.Join(parts, "/")
}

// waitAllDead waits up to d for every member to end; it returns the time
// when the last one ended and the members still alive.
func waitAllDead(ms []*member, start time.Time, d time.Duration) (time.Duration, []*member) {
	deadline := time.Now().Add(d)
	for {
		var live []*member
		for _, m := range ms {
			if alive(m.h) {
				live = append(live, m)
			}
		}
		if len(live) == 0 || time.Now().After(deadline) {
			return time.Since(start), live
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// visibleWindows counts visible top-level windows owned by the given PIDs.
func visibleWindows(ms []*member) (int, []string) {
	pids := map[uint32]bool{}
	for _, m := range ms {
		pids[m.PID] = true
	}
	var found []string
	cb := syscall.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(hwnd, &pid)
		if pids[pid] && windows.IsWindowVisible(hwnd) {
			found = append(found, fmt.Sprintf("pid=%d class=%s", pid, className(hwnd)))
		}
		return 1
	})
	_ = windows.EnumWindows(cb, nil)
	return len(found), found
}

func className(hwnd windows.HWND) string {
	if hwnd == 0 {
		return "(none)"
	}
	buf := make([]uint16, 256)
	n, _ := windows.GetClassName(hwnd, &buf[0], int32(len(buf)))
	return windows.UTF16ToString(buf[:n])
}

func consoleWindow() windows.HWND {
	h, _, _ := pGetConsoleWindow.Call()
	return windows.HWND(h)
}

func ownerWindow(hwnd windows.HWND) windows.HWND {
	o, _, _ := pGetWindow.Call(uintptr(hwnd), 4) // GW_OWNER
	return windows.HWND(o)
}

func consoleProcessList() []uint32 {
	ids := make([]uint32, 64)
	n, _, _ := pGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	if int(n) > len(ids) {
		n = uintptr(len(ids))
	}
	return ids[:n]
}

// enableCtrlC clears an inherited "ignore Ctrl+C" flag.
func enableCtrlC() { pSetConsoleCtrlHandler.Call(0, 0) }

func postClose(hwnd windows.HWND) error {
	const wmClose = 0x0010
	r, _, e := pPostMessage.Call(uintptr(hwnd), wmClose, 0, 0)
	if r == 0 {
		return e
	}
	return nil
}

func windowsVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d build %d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}
