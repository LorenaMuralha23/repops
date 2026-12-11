//go:build windows

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// z1: TerminateJobObject mid-clone for both git entry points (Z-1, Z-1c),
// then kill-on-close by killing a helper parent (Z-1, Z-1d).
func z1(e *env) {
	rep("\n== Z-1 / Z-1c: TerminateJobObject mid-clone (git blocked by the server inside upload-pack) ==")
	for _, g := range []struct{ name, path string }{{"mingw64\\bin\\git.exe", e.mingwGit}, {"cmd\\git.exe launcher", e.cmdGit}} {
		rep("-- entry point: %s", g.name)
		e.drainStarted()
		dest := e.newDest("alpha")
		i, _ := newIso()
		o := e.cloneOpts(g.path, e.srv, "block", dest)
		cmd, _, errb := o.command(i)
		p, err := startInJob(cmd, windows.CREATE_NO_WINDOW, false, failNone)
		if err != nil {
			rep("   start: %v", err)
			os.RemoveAll(i.dir)
			continue
		}
		select {
		case <-e.srv.started:
			rep("   server: upload-pack POST arrived and is held (mid-clone)")
		case <-time.After(20 * time.Second):
			rep("   server: no upload-pack POST within 20 s")
		}
		time.Sleep(300 * time.Millisecond)
		ms, err := waitTree(uint32(cmd.Process.Pid), 5*time.Second)
		if err != nil {
			rep("   tree: %v", err)
		}
		rep("   process tree (direct child first):\n%s", strings.TrimRight(describeTree(ms, map[string]windows.Handle{"Job": p.job}), "\n"))
		t0 := time.Now()
		terr := windows.TerminateJobObject(p.job, 1)
		werr, ok := p.waitTimeout(10 * time.Second)
		tWait := time.Since(t0)
		dur, live := waitAllDead(ms, t0, 5*time.Second)
		rep("   TerminateJobObject err=%v; cmd.Wait returned=%v after %v (err=%v); every tree member ended after %v; still alive=%d",
			terr, ok, tWait.Round(time.Microsecond), werr, dur.Round(time.Microsecond), len(live))
		var codes []string
		for _, m := range ms {
			codes = append(codes, fmt.Sprintf("%s=%s", m.Exe, exitCode(m.h)))
		}
		rep("   exit codes: %s; git stderr bytes=%d", strings.Join(codes, " "), len(errb.Bytes()))
		leaks.text("z1 stderr", errb.Bytes())
		leaks.dir("z1 dest", filepath.Dir(dest))
		closeTree(ms)
		p.close()
		leaks.dir("iso", i.dir)
		os.RemoveAll(i.dir)
	}
	rep("\n== Z-1 / Z-1d: kill-on-close when the parent is killed (helper parent killed by TerminateProcess) ==")
	e.killParent("plain", false)
	rep("\n== Z-1d control: the same with an INHERITABLE job handle ==")
	e.killParent("inherit", false)
}

// z1b: the helper itself runs inside an outer job without breakaway.
func z1b(e *env) {
	rep("\n== Z-1b: nested job (the helper runs in an outer kill-on-close job without JOB_OBJECT_LIMIT_BREAKAWAY_OK) ==")
	e.killParent("terminate", true)
	e.killParent("plain", true)
}

func (e *env) killParent(mode string, outer bool) {
	e.drainStarted()
	report := filepath.Join(e.base, "helper-"+randHex(4)+".txt")
	cmd := exec.Command(e.exe, "helper", mode, e.cmdGit, e.srv.URL(), e.srv.caFile, report)
	cmd.Env = append(os.Environ(), "POC6_SENTINEL="+e.sentinel)
	var outerJob, hp windows.Handle
	var waitCh <-chan error
	if outer {
		p, err := startInJob(cmd, windows.CREATE_NO_WINDOW, false, failNone)
		if err != nil {
			rep("   outer start: %v", err)
			return
		}
		defer p.close()
		outerJob, hp, waitCh = p.job, p.h, p.waitErr
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		if err := cmd.Start(); err != nil {
			rep("   helper start: %v", err)
			return
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
		if err != nil {
			rep("   OpenProcess helper: %v", err)
			return
		}
		defer windows.CloseHandle(h)
		hp = h
		ch := make(chan error, 1)
		go func() { ch <- cmd.Wait() }()
		waitCh = ch
	}
	lines := waitReport(report, 40*time.Second)
	var ms []*member
	for _, l := range lines {
		rep("   helper: %s", l)
		var pid uint32
		if _, err := fmt.Sscanf(l, "MEMBER pid=%d", &pid); err == nil {
			m := &member{PID: pid, Exe: field(l, "exe=")}
			if h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
				m.h = h
			}
			ms = append(ms, m)
		}
	}
	defer closeTree(ms)
	if outer && mode != "terminate" { // in terminate mode the helper has already ended them
		for _, m := range ms {
			in, err := inJob(m.h, outerJob)
			rep("   main: pid=%d exe=%s alive=%v inOuterJob=%v err=%v", m.PID, m.Exe, alive(m.h), in, err)
		}
	}
	if mode == "terminate" {
		select {
		case <-waitCh:
		case <-time.After(20 * time.Second):
		}
		return
	}
	if len(ms) == 0 {
		rep("   no git members reported; skipping the kill")
		_ = windows.TerminateProcess(hp, 1)
		return
	}
	t0 := time.Now()
	kerr := windows.TerminateProcess(hp, 1)
	dur, live := waitAllDead(ms, t0, 10*time.Second)
	rep("   main: TerminateProcess(helper) err=%v; every git member ended after %v; still alive=%d", kerr, dur.Round(time.Microsecond), len(live))
	for _, m := range live {
		rep("   SURVIVOR pid=%d exe=%s", m.PID, m.Exe)
	}
	select {
	case <-waitCh:
	case <-time.After(10 * time.Second):
	}
	if outer {
		_ = windows.TerminateJobObject(outerJob, 1)
	}
}

func field(l, key string) string {
	_, v, ok := strings.Cut(l, key)
	if !ok {
		return ""
	}
	v, _, _ = strings.Cut(v, " ")
	return v
}

// waitReport waits until the report file has a READY or DONE line (or a
// FAIL line) and returns its lines.
func waitReport(path string, d time.Duration) []string {
	deadline := time.Now().Add(d)
	for {
		b, _ := os.ReadFile(path)
		leaks.text("helper report", b)
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		for _, l := range lines {
			if l == "READY" || l == "DONE" || strings.HasPrefix(l, "FAIL") {
				return lines
			}
		}
		if time.Now().After(deadline) {
			return append(lines, "(timeout waiting for the helper)")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// helperMain: helper <mode> <git> <url> <cafile> <report>. It starts a
// blocked bare clone in its own job, reports the tree, then either waits to
// be killed (plain, inherit) or terminates the job itself (terminate).
func helperMain(a []string) {
	mode, git, url, ca, report := a[0], a[1], a[2], a[3], a[4]
	f, err := os.Create(report)
	if err != nil {
		os.Exit(2)
	}
	w := bufio.NewWriter(f)
	out := func(format string, x ...any) {
		fmt.Fprintf(w, format+"\n", x...)
		w.Flush()
		f.Sync()
	}
	leaks = newLeakChecker(os.Getenv("POC6_SENTINEL"))
	out("SELF_IN_ANY_JOB=%s", selfInAnyJob())
	dest, _ := os.MkdirTemp("", "poc6-helper-")
	defer os.RemoveAll(dest)
	i, _ := newIso()
	defer os.RemoveAll(i.dir)
	o := gitOpts{git: git, scope: url + "/", sentinel: os.Getenv("POC6_SENTINEL"), caFile: ca,
		args: []string{"clone", "--bare", "--quiet", "--", url + "/block.git", filepath.Join(dest, "x.repops-incomplete")}}
	cmd, _, errb := o.command(i)
	p, err := startInJob(cmd, windows.CREATE_NO_WINDOW, mode == "inherit", failNone)
	if err != nil {
		out("FAIL start/assign/resume: %v", err)
		return
	}
	inh, herr := handleInherit(p.job)
	out("ASSIGN=ok (nested assignment succeeded when SELF_IN_ANY_JOB=true)")
	out("JOB_HANDLE_INHERIT_FLAG=%v err=%v", inh, herr)
	ms, err := waitTree(uint32(cmd.Process.Pid), 15*time.Second)
	if err != nil {
		out("FAIL tree: %v", err)
		return
	}
	time.Sleep(time.Second)
	closeTree(ms)
	ms, _ = tree(uint32(cmd.Process.Pid))
	for _, m := range ms {
		in, _ := inJob(m.h, p.job)
		out("MEMBER pid=%d exe=%s image=%s inHelperJob=%v", m.PID, m.Exe, shortImage(m.Image), in)
	}
	if mode != "terminate" {
		out("READY")
		time.Sleep(120 * time.Second) // killed by the main process
		return
	}
	t0 := time.Now()
	terr := windows.TerminateJobObject(p.job, 1)
	werr, ok := p.waitTimeout(10 * time.Second)
	dur, live := waitAllDead(ms, t0, 5*time.Second)
	out("TERMINATED err=%v waitReturned=%v after=%v waitErr=%v allEndedAfter=%v stillAlive=%d", terr, ok,
		time.Since(t0).Round(time.Microsecond), werr, dur.Round(time.Microsecond), len(live))
	leaks.text("helper stderr", errb.Bytes())
	leaks.dir("helper dest", dest)
	out("HELPER %s", leaks.summary())
	out("DONE")
}

// z1e: forced failures after Start leave no process behind.
func z1e(e *env) {
	rep("\n== Z-1e: forced failure after Start (assignment, resume), and the leak control ==")
	for _, c := range []struct {
		name string
		fm   failMode
	}{{"assignment fails (job handle closed first)", failAssign}, {"resume fails (no thread found)", failResume}, {"CONTROL: resume fails and the runner does NOT terminate", failLeak}} {
		before := len(e.srv.requests())
		dest := e.newDest("alpha")
		i, _ := newIso()
		o := e.cloneOpts(e.cmdGit, e.srv, "alpha", dest)
		cmd, _, _ := o.command(i)
		t0 := time.Now()
		p, err := startInJob(cmd, windows.CREATE_NO_WINDOW, false, c.fm)
		rep("-- %s: startInJob err=%v (after %v)", c.name, err, time.Since(t0).Round(time.Microsecond))
		if c.fm == failLeak && p != nil {
			time.Sleep(time.Second)
			ms, _ := tree(uint32(cmd.Process.Pid))
			rep("   1 s later: direct child alive=%v; tree size=%d (a suspended process stays behind)", alive(p.h), len(ms))
			closeTree(ms)
			_ = windows.TerminateJobObject(p.job, 1)
			_ = cmd.Wait()
			rep("   cleanup: TerminateJobObject, exit code %d", cmd.ProcessState.ExitCode())
			p.close()
		} else if cmd.ProcessState != nil {
			rep("   process ended: exited=%v exit code=%d", cmd.ProcessState.Exited(), cmd.ProcessState.ExitCode())
		} else {
			rep("   process state unknown")
		}
		time.Sleep(500 * time.Millisecond)
		rep("   server requests caused by this git: %d; dest entries: %d", len(e.srv.requests())-before, entries(dest))
		os.RemoveAll(i.dir)
	}
}

func entries(dir string) int {
	d, err := os.ReadDir(dir)
	if err != nil {
		return -1
	}
	return len(d)
}
