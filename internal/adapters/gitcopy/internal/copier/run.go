package copier

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// Output and time limits (plan §5.4, D-5).
const (
	stderrCap        = 1 << 20  // standard error keeps its last 1 MiB
	smallStdoutCap   = 1 << 20  // clone and --version standard output
	refListCap       = 64 << 20 // reference lists: over it is a failure, never a truncation
	waitDelay        = 10 * time.Second
	emptyJobTimeout  = 10 * time.Second // bound of the wait for the job or group to empty
	removeRetryStep  = 20 * time.Millisecond
	removeRetryBound = 3 * time.Second // bound of the retry of the folder removal

)

// gitCommand is the kind of a git invocation. It decides the time limit of the
// run and the class of a timeout of RepOps' own, which is never "interrupted"
// (plan §5.4, D-5). Every class fails closed.
type gitCommand int

const (
	cmdVersion gitCommand = iota
	cmdLsRemote
	cmdForEachRef
	cmdClone
)

// timeout is the overall limit; zero means none (a clone has only git's own
// low-speed abort, S-11 item 8).
func (g gitCommand) timeout() time.Duration {
	switch g {
	case cmdVersion:
		return 30 * time.Second
	case cmdLsRemote:
		return 120 * time.Second
	case cmdForEachRef:
		return 60 * time.Second
	}
	return 0
}

// timeoutClass is the class of a run that RepOps' own timer ended: an ls-remote
// timeout is a network error; a for-each-ref timeout is unclassified; a
// "git --version" timeout means git could not be run (the caller maps it to
// ErrGitMissing at the check and to unclassified at copy time).
func (g gitCommand) timeoutClass() failClass {
	if g == cmdLsRemote {
		return classNetwork
	}
	return classUnclassified
}

// runSpec is one git invocation.
type runSpec struct {
	git       string   // absolute path of the git to start
	args      []string // arguments after the program name
	network   bool     // clone and ls-remote: the scoped header and the stall settings
	token     string   // used only when network is true
	timeout   time.Duration
	stdoutCap int64 // bytes of standard output kept; more sets stdoutOver
}

// runInfo is what an in-package test observer sees of one run, before its
// isolation folder is removed (plan §9.4).
type runInfo struct {
	Args    []string
	Env     []string
	IsoDir  string
	WorkDir string
	Network bool
}

// runResult is how one git process ended.
type runResult struct {
	stdout     []byte
	stdoutOver bool // more than stdoutCap bytes were written
	stderr     []byte
	exitCode   int // -1 when the process did not end normally
	waitErr    error
	// timedOut: RepOps' own timer ended the process. It is never "interrupted".
	timedOut bool
	// ctxDone: the PARENT context was done when the process had ended and the
	// job was empty (plan §5.7, QA-Z5-5). Whatever ended the process.
	ctxDone bool
	// started: the process ran. False when it never started or the setup failed.
	started bool
	// launchErr: the isolation, the start, the job, the assignment, the resume
	// or a pipe failed. The process, if it started, was terminated.
	launchErr error
	// isoLeft is set when the job did not empty in time, so the isolation
	// folder was left in place (no retry loop, QA-Z5-1).
	isoLeft string
}

// capWriter keeps the first max bytes and counts that more were written.
type capWriter struct {
	mu   sync.Mutex
	max  int64
	buf  []byte
	over bool
}

func (w *capWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := w.max - int64(len(w.buf)); room > 0 {
		if int64(len(p)) > room {
			w.buf = append(w.buf, p[:room]...)
			w.over = true
		} else {
			w.buf = append(w.buf, p...)
		}
	} else if len(p) > 0 {
		w.over = true
	}
	return len(p), nil
}

// tailWriter keeps the last max bytes.
type tailWriter struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	if len(w.buf) > 2*w.max {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-w.max:]...)
	}
	return len(p), nil
}

func (w *tailWriter) bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > w.max {
		return append([]byte(nil), w.buf[len(w.buf)-w.max:]...)
	}
	return append([]byte(nil), w.buf...)
}

// run starts one git process in its own isolation folder and process tree,
// waits for it, and reports how it ended. It never starts git when the
// context is already done.
//
// The runner selects on the parent context and on its own timer, so it knows
// which one ended the process (plan §5.4); exec.CommandContext is not used.
func (c *Copier) run(ctx context.Context, s runSpec) runResult {
	var res runResult
	res.exitCode = -1
	if ctx.Err() != nil {
		res.ctxDone = true
		return res
	}
	iso, err := newIsolation()
	if err != nil {
		res.launchErr = err
		return res
	}
	cmd := exec.Command(s.git, s.args...)
	cmd.Dir = iso.work()
	cmd.Env = c.gitEnv(os.Environ(), iso, s.network, s.token)
	cmd.Stdin = nil
	stdout := &capWriter{max: s.stdoutCap}
	stderr := &tailWriter{max: stderrCap}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.WaitDelay = waitDelay

	type startResult struct {
		tree *procTree
		err  error
	}
	startedCh := make(chan startResult, 1)
	doneCh := make(chan error, 1)
	go func() {
		// On Linux Pdeathsig follows the creating thread, so the thread that
		// starts git must stay alive until Wait returns (QA-P5-7, go.dev/issue/27505).
		if lockThread {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
		}
		t, err := startTree(cmd, startHooks{onStart: c.opts.OnStart, fail: c.forceFail})
		startedCh <- startResult{t, err}
		if err != nil {
			return
		}
		doneCh <- cmd.Wait()
	}()
	sr := <-startedCh
	if sr.err != nil {
		// startTree terminated the process, waited for it and for its job to
		// empty (bounded), and closed its handles, if it had started.
		res.launchErr = sr.err
		res.ctxDone = ctx.Err() != nil
		c.observe(cmd, iso, s)
		// The same bounded retry as after a normal run (QA-S4-1, slice 4 carry-forward).
		if !removeWithRetry(iso) {
			res.isoLeft = iso.dir
		}
		return res
	}
	res.started = true
	t := sr.tree

	var timer, delayed <-chan time.Time
	if s.timeout > 0 {
		tm := time.NewTimer(s.timeout)
		defer tm.Stop()
		timer = tm.C
	}
	done := ctx.Done()
	for ended := false; !ended; {
		select {
		case res.waitErr = <-doneCh:
			ended = true
		case <-done:
			done = nil
			if d := c.opts.CancelDelay; d > 0 {
				dt := time.NewTimer(d)
				defer dt.Stop()
				delayed = dt.C
			} else {
				t.terminate()
			}
		case <-delayed:
			delayed = nil
			t.terminate()
		case <-timer:
			timer = nil
			res.timedOut = true
			t.terminate()
		}
	}
	c.finish(&res, t, iso, cmd, s, ctx, stdout, stderr)
	return res
}

// finish collects the result after the process ended: it waits until the job
// or group has no active process (QA-Z5-1), evaluates the parent context once
// more (QA-Z5-5), lets the test observer look, and removes the isolation
// folder only if the job emptied.
func (c *Copier) finish(res *runResult, t *procTree, iso *isolation, cmd *exec.Cmd, s runSpec, ctx context.Context,
	stdout *capWriter, stderr *tailWriter) {
	// The direct process ended. Whatever is left of its tree (a helper after an
	// external kill of git) is ended too, then the job is awaited.
	t.terminate()
	emptied := t.waitEmpty(emptyJobTimeout)
	t.waitProcesses(emptyJobTimeout)
	res.ctxDone = ctx.Err() != nil
	stdout.mu.Lock()
	res.stdout, res.stdoutOver = append([]byte(nil), stdout.buf...), stdout.over
	stdout.mu.Unlock()
	res.stderr = stderr.bytes()
	if cmd.ProcessState != nil {
		res.exitCode = cmd.ProcessState.ExitCode()
	}
	c.observe(cmd, iso, s)
	t.close()
	if !emptied || !removeWithRetry(iso) {
		res.isoLeft = iso.dir
	}
}

// removeWithRetry removes the isolation folder, retrying in short steps for a
// bounded time: a process that was just killed can still hold its working
// folder for a few milliseconds (Windows sharing violation, QA-S4-1). It
// reports whether the folder is gone; the error is never discarded silently.
func removeWithRetry(iso *isolation) bool {
	deadline := time.Now().Add(removeRetryBound)
	for {
		err := iso.remove()
		if _, serr := os.Stat(iso.dir); err == nil && serr != nil {
			return true
		}
		if time.Now().After(deadline) {
			_, serr := os.Stat(iso.dir)
			return serr != nil
		}
		time.Sleep(removeRetryStep)
	}
}

func (c *Copier) observe(cmd *exec.Cmd, iso *isolation, s runSpec) {
	if c.observer == nil {
		return
	}
	c.observer(runInfo{Args: append([]string(nil), cmd.Args...), Env: append([]string(nil), cmd.Env...),
		IsoDir: iso.dir, WorkDir: cmd.Dir, Network: s.network})
}
