//go:build unix

package copier

import (
	"os/exec"
	"syscall"
	"time"
)

// startHooks are the callbacks and test seams of startTree.
type startHooks struct {
	onStart func(pid int)
	// fail is accepted for symmetry with Windows; nothing can fail after Start here.
	fail string
}

// procTree is a git process and its own process group.
type procTree struct {
	pid int // also the process group id (Setpgid)
}

// startTree starts cmd in its own process group (plan §5.4). On Linux the
// direct child also gets Pdeathsig SIGKILL; the caller keeps the starting
// thread locked until Wait returns.
func startTree(cmd *exec.Cmd, hooks startHooks) (*procTree, error) {
	cmd.SysProcAttr = sysProcAttr()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	t := &procTree{pid: cmd.Process.Pid}
	if hooks.onStart != nil {
		hooks.onStart(t.pid)
	}
	return t, nil
}

// terminate kills the whole group.
func (t *procTree) terminate() { _ = syscall.Kill(-t.pid, syscall.SIGKILL) }

// waitEmpty waits until the group has no process, at most d. A group that only
// holds processes not yet reaped counts as not empty until they are.
func (t *procTree) waitEmpty(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if err := syscall.Kill(-t.pid, 0); err == syscall.ESRCH {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// waitProcesses: the group check of waitEmpty is all there is on Unix.
func (t *procTree) waitProcesses(d time.Duration) {}

func (t *procTree) close() {}
