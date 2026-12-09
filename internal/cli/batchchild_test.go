package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

// UC-06 AC-23 (plan §6.7, §8): the test binary re-executes itself, gated in
// TestMain by an environment variable, and runs runBatch with the production
// signal context, the test operation and the real standard streams, logging each
// request to a file outside its working folder. Nothing here is in the shipped
// binary.

// Environment variables of the test binary only (never read by repops).
const (
	batchChildEnv         = "REPOPS_BATCH_CHILD"
	batchChildLogEnv      = "REPOPS_BATCH_LOG"
	batchChildSentinelEnv = "REPOPS_BATCH_SENTINEL"
	// batchChildTestName is a placeholder reached only through m.Run, where the
	// gate in TestMain has already run.
	batchChildTestName = "TestBatchChild"
)

// Scenarios of the child.
const (
	// childBatchPanic: a panic in the change request of repository 2 of 3.
	childBatchPanic = "panic"
	// childBatchInterrupt: repository 2 blocks in its revalidation until the
	// run context is cancelled.
	childBatchInterrupt = "interrupt"
	// childBatchInFlight: the change request of repository 2 blocks until the
	// parent writes a byte (or closes) to standard input: a request in flight.
	childBatchInFlight = "inflight"
	// childBatchKillCopy: a deletion with copy, blocked inside the copy of
	// repository 1 until the parent kills the process.
	childBatchKillCopy = "killcopy"
)

func TestBatchChild(t *testing.T) {
	t.Skip("child-process entry point: runs only from TestMain with " + batchChildEnv + " set")
}

// runBatchChild is the child: it returns the exit code of runBatch.
func runBatchChild(scenario string) int {
	logPath, sentinel := os.Getenv(batchChildLogEnv), os.Getenv(batchChildSentinelEnv)
	var logMu sync.Mutex
	logf := func(format string, args ...any) {
		logMu.Lock()
		defer logMu.Unlock()
		f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		fmt.Fprintf(f, format+"\n", args...)
		f.Close()
	}

	op := plan.ChangeVisibility(plan.Private)
	if scenario == childBatchKillCopy {
		op = plan.DeleteWithCopy("backups")
	}
	fake := &execfake.Operation{Op: op, Reads: map[int64][]execfake.ReadReply{},
		Changes: map[int64][]execfake.ChangeReply{}, States: map[int64][]execfake.StateReply{}}
	copier := &execfake.Copier{Copies: map[int64][]execfake.CopyReply{}, Refs: map[int64][]ports.RefResult{}}
	var repos []model.RepoSnapshot
	for id := int64(1); id <= 3; id++ {
		r := batchRepo(id)
		if id == 1 {
			r.Owner = "o-" + sentinelAccess // the token is in a name: it must be redacted
		}
		repos = append(repos, r)
		fake.Reads[id] = []execfake.ReadReply{{State: batchState(r)}, {State: batchState(r)}}
		fake.Changes[id] = []execfake.ChangeReply{{Status: exec.ChangeAccepted}}
		copier.Copies[id] = []execfake.CopyReply{{Result: ports.CopyResult{Status: ports.CopyVerified,
			CopyPath: "/backups/repo"}}}
		copier.Refs[id] = []ports.RefResult{{Status: ports.RefsMatch}}
	}

	release := make(chan struct{})
	go func() {
		_, _ = os.Stdin.Read(make([]byte, 1)) // a byte or the end of input
		close(release)
	}()

	fake.OnCall = func(ctx context.Context, method string, id int64) error {
		logf("%s %d", method, id)
		switch {
		case scenario == childBatchPanic && method == execfake.MethodChange && id == 2:
			panic(sentinel)
		case scenario == childBatchInterrupt && method == execfake.MethodRead && id == 2:
			logf("READY")
			<-ctx.Done()
			return ctx.Err()
		case scenario == childBatchInFlight && method == execfake.MethodChange && id == 2:
			logf("READY")
			<-release
		}
		return nil
	}
	copier.OnCall = func(_ context.Context, method string, id int64) {
		logf("%s %d", method, id)
		if scenario == childBatchKillCopy && method == execfake.MethodCopy && id == 1 {
			logf("READY")
			time.Sleep(time.Hour)
		}
	}

	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, ports.Credential{Login: "owner", Access: ports.NewSecret(sentinelAccess)})
	p := plan.NewPreview(op, repos)
	answer := "3"
	if op == plan.ChangeVisibility(plan.Private) {
		answer = "y"
	}
	confirmed, ok := p.Confirm(answer)
	if !ok {
		fmt.Fprintln(os.Stderr, "child: the preview was not confirmed")
		return ExitUsage
	}
	ctx, stop := SignalContext(context.Background())
	code := runBatch(ctx, os.Stdout, os.Stderr, confirmed, batchConfig{
		Operation: fake, Copier: copier, Gateway: &testfakes.Gateway{}, Store: store,
		Session: auth.Session{Login: "owner", Access: ports.NewSecret(sentinelAccess)}, GOOS: runtime.GOOS,
	})
	stop()
	return code
}

// batchChild is a running child process.
type batchChild struct {
	t              *testing.T
	cmd            *osexec.Cmd
	dir, logDir    string
	sentinel       string
	in             io.WriteCloser
	stdout, stderr lockedBuffer
	done           chan struct{}
	err            error
}

func newBatchChild(t *testing.T, scenario string) *batchChild {
	t.Helper()
	c := &batchChild{t: t, dir: t.TempDir(), logDir: t.TempDir(), sentinel: randomSentinel(t), done: make(chan struct{})}
	c.cmd = selfCommand(t, batchChildTestName, c.dir, batchChildEnv+"="+scenario,
		batchChildLogEnv+"="+c.logPath(), batchChildSentinelEnv+"="+c.sentinel)
	c.cmd.Stdout, c.cmd.Stderr = &c.stdout, &c.stderr
	return c
}

func (c *batchChild) logPath() string { return filepath.Join(c.logDir, "steps.log") }

// start starts the child; its standard input is a pipe the parent keeps open.
func (c *batchChild) start() {
	c.t.Helper()
	in, err := c.cmd.StdinPipe()
	if err != nil {
		c.t.Fatalf("stdin pipe: %v", err)
	}
	c.in = in
	if err := c.cmd.Start(); err != nil {
		c.t.Fatalf("start: %v", err)
	}
	go func() {
		c.err = c.cmd.Wait()
		close(c.done)
	}()
	c.t.Cleanup(func() {
		select {
		case <-c.done:
		default:
			_ = c.cmd.Process.Kill()
			<-c.done
		}
	})
}

// log is what the child's operation recorded.
func (c *batchChild) log() string {
	b, _ := os.ReadFile(c.logPath())
	return string(b)
}

// until polls until cond holds, or fails when the child ends or time runs out.
func (c *batchChild) until(what string, cond func() bool) {
	c.t.Helper()
	deadline := time.Now().Add(4 * watchdogDeadline)
	for !cond() {
		select {
		case <-c.done:
			c.t.Fatalf("the child ended (%v) before %s; stderr %q", c.err, what, c.stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("the child never reached %s; log %q", what, c.log())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (c *batchChild) ready() {
	c.t.Helper()
	c.until("the blocking step", func() bool { return strings.Contains(c.log(), "READY") })
}

// release lets a blocked change request go on.
func (c *batchChild) release() {
	c.t.Helper()
	if _, err := c.in.Write([]byte{'x'}); err != nil {
		c.t.Fatalf("writing to the child: %v", err)
	}
}

// wait waits for the end of the child and checks what every child must satisfy:
// no panic value, no token, no stack text, nothing in its working folder or in
// the log folder beyond the log, and no sentinel in any file.
func (c *batchChild) wait() childResult {
	c.t.Helper()
	select {
	case <-c.done:
	case <-time.After(4 * watchdogDeadline):
		_ = c.cmd.Process.Kill()
		<-c.done
		c.t.Fatal("the child did not end (hang); killed")
	}
	res := childResult{code: exitCode(c.t, c.err), stdout: c.stdout.String(), stderr: c.stderr.String()}
	c.checkClean(res)
	return res
}

func (c *batchChild) checkClean(res childResult) {
	c.t.Helper()
	all := res.stdout + res.stderr + c.log()
	for _, s := range []string{c.sentinel, sentinelAccess, "goroutine ", "panic:", "runtime/debug", ".go:"} {
		if strings.Contains(all, s) {
			c.t.Errorf("the output or the log holds %q", s)
		}
	}
	assertNoRawControl(c.t, res.stdout+res.stderr)
	assertEmptyDir(c.t, c.dir)
	for _, name := range dirNames(c.t, c.logDir) {
		if name != "steps.log" {
			c.t.Errorf("unexpected file %q in the log folder", name)
		}
	}
}

// AC-23, forced panic: the report reaches standard output, only the short
// message reaches standard error, the exit status is 3 (one success), and the
// panic value shows nowhere.
func TestBatchChildPanic(t *testing.T) {
	c := newBatchChild(t, childBatchPanic)
	c.start()
	res := c.wait()
	if res.code != ExitPartial {
		t.Fatalf("exit %d, want 3; stderr %q", res.code, res.stderr)
	}
	mustContain(t, res.stdout, "Succeeded (1)", "Unknown (1)", "Not executed (not started) (1)",
		"detail: internal error", "o-"+"[REDACTED]/repo-1")
	if strings.Count(res.stderr, crashMessage) != 1 || !strings.HasPrefix(res.stderr, "[1/3] ") {
		t.Errorf("stderr %q", res.stderr)
	}
	if log := c.log(); !strings.Contains(log, "Change 2") || strings.Contains(log, "Change 3") {
		t.Errorf("log %q", log)
	}
}

// AC-23: the child is killed during a copy. Nothing runs after a kill, so the
// safety is the order of the steps: no change request (delete) was recorded, and
// the scripted copier created no folder.
func TestBatchChildKilledDuringACopyHasNoDelete(t *testing.T) {
	c := newBatchChild(t, childBatchKillCopy)
	c.start()
	c.ready()
	if err := c.cmd.Process.Kill(); err != nil {
		t.Fatalf("kill: %v", err)
	}
	<-c.done
	if log := c.log(); !strings.Contains(log, "Copy 1") || strings.Contains(log, "Change") {
		t.Errorf("log %q: a delete request after the kill, or no copy", log)
	}
	c.checkClean(childResult{stdout: c.stdout.String(), stderr: c.stderr.String()})
}

// testBatchChildInterrupt runs the signal scenarios of AC-23 and S-10: an
// interrupt during a revalidation, and two interrupts while a change request is
// in flight. prepare adjusts the command before it starts; send sends one
// interrupt.
func testBatchChildInterrupt(t *testing.T, prepare func(*batchChild), send func(*testing.T, *batchChild)) {
	t.Run("during a revalidation", func(t *testing.T) {
		c := newBatchChild(t, childBatchInterrupt)
		prepare(c)
		c.start()
		c.ready()
		send(t, c)
		res := c.wait()
		if res.code != ExitPartial {
			t.Fatalf("exit %d, want 3; stderr %q", res.code, res.stderr)
		}
		mustContain(t, res.stdout, "Stopped: interrupted", "Succeeded (1)", "Failed (1)", "Not executed (not started) (1)")
		if strings.Count(res.stderr, stoppingNotice) != 1 || strings.Contains(res.stderr, "Waiting") {
			t.Errorf("stderr %q", res.stderr)
		}
		if log := c.log(); strings.Contains(log, "Change 2") || strings.Contains(log, "Read 3") {
			t.Errorf("requests after the interrupt: %q", log)
		}
	})
	t.Run("two interrupts during a change request", func(t *testing.T) {
		c := newBatchChild(t, childBatchInFlight)
		prepare(c)
		c.start()
		c.ready()
		send(t, c)
		c.until("the stopping notice", func() bool { return strings.Contains(c.stderr.String(), "Waiting") })
		send(t, c) // the second one changes nothing
		time.Sleep(200 * time.Millisecond)
		select {
		case <-c.done:
			c.t.Fatal("the second interrupt ended the child while its request was in flight")
		default:
		}
		c.release()
		res := c.wait()
		if res.code != ExitPartial {
			t.Fatalf("exit %d, want 3; stderr %q", res.code, res.stderr)
		}
		// The request in flight finished: repository 2 has its real outcome.
		mustContain(t, res.stdout, "Stopped: interrupted", "Succeeded (2)", "Not executed (not started) (1)")
		if strings.Count(res.stderr, "stopping") != 1 || strings.Count(res.stderr, waitingNotice) != 1 {
			t.Errorf("stderr %q", res.stderr)
		}
		log := c.log()
		if strings.Count(log, "Change 2") != 1 || strings.Contains(log, "Read 3") {
			t.Errorf("log %q", log)
		}
	})
}
