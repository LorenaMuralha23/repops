//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// z2: console Ctrl+Break / Ctrl+C events in a real console versus a git
// started with CREATE_NO_WINDOW (and, as a control, sharing the console).
func z2(e *env) {
	rep("\n== Z-2: console events (child in its own new console; git started by the child) ==")
	for _, c := range []struct{ event, win string }{
		{"break", "nowindow"}, {"ctrlc", "nowindow"}, {"key", "nowindow"},
		{"break", "inherit"}, {"ctrlc", "inherit"}, {"key", "inherit"},
	} {
		rep("-- event=%s git=%s", c.event, c.win)
		lines, _ := e.conChild("newconsole", c.event+" "+c.win, nil)
		for _, l := range lines {
			rep("   child: %s", l)
		}
	}
}

// z2b: closing the console (CTRL_CLOSE_EVENT) three ways: WM_CLOSE to the
// window of a CREATE_NEW_CONSOLE console (here a pseudo console window),
// WM_CLOSE to a classic conhost window (conhost.exe started explicitly), and
// ClosePseudoConsole by the owner of a ConPTY (what a terminal does when a
// tab is closed).
func z2b(e *env) {
	rep("\n== Z-2b: console close (CTRL_CLOSE_EVENT) ==")
	for _, launcher := range []string{"newconsole", "conhost", "conpty"} {
		for _, mode := range []string{"close-act", "close-passive"} {
			rep("-- launcher=%s %s", launcher, mode)
			lines, note := e.conChild(launcher, mode+" nowindow", func(ready string, closeFn func() error, how string) string {
				self, _ := strconv.ParseUint(field(ready, "self="), 10, 32)
				child, _ := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(self))
				defer windows.CloseHandle(child)
				var ms []*member
				for _, s := range strings.Split(strings.TrimSpace(field(ready, "pids=")), ",") {
					pid, err := strconv.ParseUint(s, 10, 32)
					if err != nil {
						continue
					}
					m := &member{PID: uint32(pid)}
					if h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)); err == nil {
						m.h = h
					}
					ms = append(ms, m)
				}
				defer closeTree(ms)
				t0 := time.Now()
				cerr := make(chan error, 1)
				go func() { cerr <- closeFn() }()
				childEnd := "not within 15 s"
				if ev, _ := windows.WaitForSingleObject(child, 15000); ev == windows.WAIT_OBJECT_0 {
					childEnd = fmt.Sprintf("after %v (exit %s)", time.Since(t0).Round(time.Millisecond), exitCode(child))
				}
				dur, live := waitAllDead(ms, t0, 5*time.Second)
				var ce any = "still running"
				select {
				case err := <-cerr:
					ce = err
				case <-time.After(5 * time.Second):
				}
				return fmt.Sprintf("main: %s result=%v; the child (RepOps role) ended %s; git members (%d): last ended %v after the close; still alive=%d",
					how, ce, childEnd, len(ms), dur.Round(time.Millisecond), len(live))
			})
			for _, l := range lines {
				rep("   child: %s", l)
			}
			if note != "" {
				rep("   %s", note)
			}
		}
	}
}

// conChild runs one console child and returns its log. launcher:
// newconsole (CREATE_NEW_CONSOLE), conhost (conhost.exe <child>), conpty (a
// pseudo console owned by this process). onReady, if set, is called with
// the READY line and a function that closes the console.
func (e *env) conChild(launcher, args string, onReady func(ready string, closeFn func() error, how string) string) ([]string, string) {
	out := filepath.Join(e.base, "con-"+randHex(4)+".txt")
	a := append([]string{e.exe, "conchild"}, strings.Fields(args)...)
	a = append(a, out, e.srv.URL(), e.srv.caFile, e.cmdGit)
	env := append(os.Environ(), "POC6_SENTINEL="+e.sentinel)
	var done = make(chan struct{})
	var kill func()
	var hpc windows.Handle
	switch launcher {
	case "conpty", "conhost":
		var proc windows.Handle
		var err error
		if launcher == "conpty" {
			hpc, proc, err = startInConPTY(a, env)
		} else {
			// as Start-Process does: CREATE_NEW_CONSOLE, no redirected standard handles
			conhost := filepath.Join(os.Getenv("SystemRoot"), "System32", "conhost.exe")
			proc, err = startRaw(append([]string{conhost}, a...), env, windows.CREATE_NEW_CONSOLE, nil, false)
		}
		if err != nil {
			return []string{launcher + " start: " + err.Error()}, ""
		}
		procDone := make(chan struct{})
		go func() { _, _ = windows.WaitForSingleObject(proc, windows.INFINITE); close(procDone) }()
		kill = func() { _ = windows.TerminateProcess(proc, 1) }
		if launcher == "conpty" {
			go func() { <-procDone; close(done) }()
		} else {
			// conhost.exe may end before the child; wait on the child's own PID from its log instead
			go func() {
				<-procDone
				for i := 0; i < 700; i++ {
					b, _ := os.ReadFile(out)
					if self := field(string(b), "self="); self != "" {
						pid, _ := strconv.ParseUint(self, 10, 32)
						if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)); err == nil {
							_, _ = windows.WaitForSingleObject(h, 70000)
							windows.CloseHandle(h)
						}
						break
					}
					if strings.Contains(string(b), "CHILD leak scan") {
						break
					}
					time.Sleep(100 * time.Millisecond)
				}
				close(done)
			}()
		}
	default:
		cmd := exec.Command(a[0], a[1:]...)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
		cmd.Env = env
		if err := cmd.Start(); err != nil {
			return []string{"start: " + err.Error()}, ""
		}
		go func() { _ = cmd.Wait(); close(done) }()
		kill = func() { _ = cmd.Process.Kill() }
	}
	note := ""
	if onReady != nil {
		deadline := time.Now().Add(40 * time.Second)
		for note == "" && time.Now().Before(deadline) {
			b, _ := os.ReadFile(out)
			for _, l := range strings.Split(string(b), "\n") {
				_, rest, ok := strings.Cut(l, "] READY ")
				if !ok {
					continue
				}
				if launcher == "conpty" {
					note = onReady(rest, func() error { windows.ClosePseudoConsole(hpc); return nil }, "ClosePseudoConsole")
				} else {
					hwnd, _ := strconv.ParseUint(field(rest, "hwnd="), 10, 64)
					note = onReady(rest, func() error { return postClose(windows.HWND(hwnd)) }, "PostMessage(WM_CLOSE)")
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	select {
	case <-done:
	case <-time.After(70 * time.Second):
		kill()
		<-done
		note += " (launcher process killed by main after 70 s)"
	}
	if launcher == "conpty" && onReady == nil {
		windows.ClosePseudoConsole(hpc)
	}
	time.Sleep(300 * time.Millisecond)
	b, _ := os.ReadFile(out)
	leaks.text("console child log", b)
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n"), note
}

// startInConPTY starts argv attached to a new pseudo console owned by this
// process; output is drained and discarded.
func startInConPTY(argv, env []string) (windows.Handle, windows.Handle, error) {
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return 0, 0, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		return 0, 0, err
	}
	var hpc windows.Handle
	if err := windows.CreatePseudoConsole(windows.Coord{X: 120, Y: 30}, inR, outW, 0, &hpc); err != nil {
		return 0, 0, fmt.Errorf("CreatePseudoConsole: %w", err)
	}
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	go func() {
		buf := make([]byte, 4096)
		var n uint32
		for windows.ReadFile(outR, buf, &n, nil) == nil {
		}
		windows.CloseHandle(outR)
	}()
	al, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, 0, err
	}
	defer al.Delete()
	if err := al.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&hpc)), unsafe.Sizeof(hpc)); err != nil {
		return 0, 0, err
	}
	proc, err := startRaw(argv, env, 0, al, true)
	if err != nil {
		windows.ClosePseudoConsole(hpc)
		return 0, 0, err
	}
	return hpc, proc, nil
}

// startRaw calls CreateProcess directly (Go's exec always redirects the
// standard handles). nullStd sets STARTF_USESTDHANDLES with null handles.
func startRaw(argv, env []string, flags uint32, al *windows.ProcThreadAttributeListContainer, nullStd bool) (windows.Handle, error) {
	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si.StartupInfo))
	if al != nil {
		si.ProcThreadAttributeList = al.List()
		si.Cb = uint32(unsafe.Sizeof(si))
		flags |= windows.EXTENDED_STARTUPINFO_PRESENT
	}
	if nullStd {
		si.Flags = windows.STARTF_USESTDHANDLES
	}
	var block []uint16
	for _, kv := range env {
		block = append(block, windows.StringToUTF16(kv)...)
	}
	block = append(block, 0)
	cl, _ := windows.UTF16PtrFromString(windows.ComposeCommandLine(argv))
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(nil, cl, nil, nil, false, flags|windows.CREATE_UNICODE_ENVIRONMENT,
		&block[0], nil, &si.StartupInfo, &pi); err != nil {
		return 0, fmt.Errorf("CreateProcess: %w", err)
	}
	windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}

// conChildMain: conchild <event> <win> <out> <url> <ca> <git>.
func conChildMain(a []string) {
	event, win, outPath, url, ca, git := a[0], a[1], a[2], a[3], a[4], a[5]
	f, err := os.Create(outPath)
	if err != nil {
		os.Exit(2)
	}
	start := time.Now()
	out := func(format string, x ...any) {
		fmt.Fprintf(f, "[+%5dms] "+format+"\n", append([]any{time.Since(start).Milliseconds()}, x...)...)
		f.Sync()
	}
	go func() {
		time.Sleep(60 * time.Second)
		out("WATCHDOG: exiting after 60 s")
		os.Exit(3)
	}()
	leaks = newLeakChecker(os.Getenv("POC6_SENTINEL"))
	enableCtrlC()
	sig := make(chan os.Signal, 8)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	hwnd := consoleWindow()
	out("host: console window class=%s owner class=%s; self in any job=%s; console processes before git=%d",
		className(hwnd), className(ownerWindow(hwnd)), selfInAnyJob(), len(consoleProcessList()))

	dest, _ := os.MkdirTemp("", "poc6-con-")
	defer os.RemoveAll(dest)
	i, _ := newIso()
	defer os.RemoveAll(i.dir)
	o := gitOpts{git: git, scope: url + "/", sentinel: os.Getenv("POC6_SENTINEL"), caFile: ca,
		args: []string{"clone", "--bare", "--quiet", "--", url + "/block.git", filepath.Join(dest, "x.repops-incomplete")}}
	cmd, _, errb := o.command(i)
	var flags uint32 = windows.CREATE_NO_WINDOW
	if win == "inherit" {
		flags = 0
	}
	p, err := startInJob(cmd, flags, false, failNone)
	if err != nil {
		out("FAIL start: %v", err)
		return
	}
	defer p.close()
	if _, err := waitTree(uint32(cmd.Process.Pid), 15*time.Second); err != nil {
		out("FAIL tree: %v", err)
		return
	}
	time.Sleep(time.Second)
	ms, _ := tree(uint32(cmd.Process.Pid))
	defer closeTree(ms)
	cl := map[uint32]bool{}
	for _, pid := range consoleProcessList() {
		cl[pid] = true
	}
	var pids []string
	for _, m := range ms {
		in, _ := inJob(m.h, p.job)
		out("git tree: pid=%d exe=%s image=%s inJob=%v sharesThisConsole=%v", m.PID, m.Exe, shortImage(m.Image), in, cl[m.PID])
		pids = append(pids, strconv.FormatUint(uint64(m.PID), 10))
	}
	n, wins := visibleWindows(ms)
	out("visible top-level windows owned by the git tree: %d %v", n, wins)

	if strings.HasPrefix(event, "close") {
		out("READY self=%d hwnd=%d pids=%s", os.Getpid(), uintptr(hwnd), strings.Join(pids, ","))
		select {
		case s := <-sig:
			out("signal received: %v (Go maps CTRL_CLOSE_EVENT to SIGTERM)", s)
		case <-time.After(45 * time.Second):
			out("no signal within 45 s")
			_ = windows.TerminateJobObject(p.job, 1)
			return
		}
		if event == "close-passive" {
			out("passive: not acting; waiting to be ended by the system")
			last := -1
			for t := 0; t < 50; t++ {
				live := 0
				for _, m := range ms {
					if alive(m.h) {
						live++
					}
				}
				if live != last {
					out("passive: git members alive=%d", live)
					last = live
				}
				time.Sleep(200 * time.Millisecond)
			}
			select {}
		}
		t0 := time.Now()
		terr := windows.TerminateJobObject(p.job, 1)
		_, ok := p.waitTimeout(5 * time.Second)
		dur, live := waitAllDead(ms, t0, 3*time.Second)
		out("act: TerminateJobObject err=%v; Wait returned=%v; all git members ended after %v; still alive=%d", terr, ok, dur.Round(time.Microsecond), len(live))
		out("CHILD %s", leaks.summary())
		os.Exit(0)
	}

	var serr error
	switch event {
	case "break":
		serr = windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, 0)
		out("GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT, 0) err=%v", serr)
	case "ctrlc":
		serr = windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0)
		out("GenerateConsoleCtrlEvent(CTRL_C_EVENT, 0) err=%v", serr)
	case "key":
		// The console turns the key into a Ctrl+C event only while a read is
		// pending on the input (poc5 Q5b), so start one first.
		if in, err := conin(); err == nil {
			go func() { var b [1]byte; _, _ = in.Read(b[:]) }()
			time.Sleep(500 * time.Millisecond)
		}
		serr = injectCtrlC()
		out("injected a Ctrl+C key event into CONIN$ (processed input) err=%v", serr)
	}
	select {
	case s := <-sig:
		out("this process (RepOps role) got signal: %v", s)
	case <-time.After(3 * time.Second):
		out("this process got NO signal within 3 s")
	}
	time.Sleep(2 * time.Second)
	for _, m := range ms {
		out("2 s later: pid=%d exe=%s alive=%v exit=%s", m.PID, m.Exe, alive(m.h), exitCode(m.h))
	}
	if werr, ended := p.waitTimeout(0); ended {
		out("git ended by itself (not by this process): Wait err=%v exit=%d", werr, cmd.ProcessState.ExitCode())
	} else {
		t0 := time.Now()
		terr := windows.TerminateJobObject(p.job, 1)
		_, ok := p.waitTimeout(5 * time.Second)
		out("git still running; this process ended it: TerminateJobObject err=%v Wait returned=%v after %v", terr, ok, time.Since(t0).Round(time.Microsecond))
	}
	leaks.text("con stderr", errb.Bytes())
	out("git stderr: %q", trimTo(scrub.do(string(errb.Bytes())), 300))
	out("CHILD %s", leaks.summary())
}

func trimTo(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

// conin opens this console's input as a file.
func conin() (*os.File, error) {
	name, _ := windows.UTF16PtrFromString("CONIN$")
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), "CONIN$"), nil
}

type keyRecord struct {
	EventType uint16
	_         uint16
	KeyDown   int32
	Repeat    uint16
	VK        uint16
	Scan      uint16
	Char      uint16
	Ctrl      uint32
}

// injectCtrlC writes a Ctrl+C key press and release into this console's
// input buffer (the poc5 technique).
func injectCtrlC() error {
	name, _ := windows.UTF16PtrFromString("CONIN$")
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	recs := []keyRecord{
		{EventType: 1, KeyDown: 1, Repeat: 1, VK: 'C', Char: 3, Ctrl: 0x0008},
		{EventType: 1, KeyDown: 0, Repeat: 1, VK: 'C', Char: 3, Ctrl: 0x0008},
	}
	var n uint32
	r, _, e := pWriteConsoleInput.Call(uintptr(h), uintptr(unsafe.Pointer(&recs[0])), uintptr(len(recs)), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return e
	}
	return nil
}
