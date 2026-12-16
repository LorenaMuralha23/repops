package cli

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// UC-05 AC-28 and AC-29 (plan §9.7): child processes running the delete command's
// batch with the real delete operation, the real copier and a local TLS git
// server that holds the clone of repository 2 of 3 (deleteharness_test.go,
// runDeleteRealCopyChild). The parent interrupts or kills the child during that
// clone and checks what is left on disk, in the deletion log and among the
// processes. Nothing here is in the shipped binary.

// delRealChild is a running real-copier child process.
type delRealChild struct {
	t              *testing.T
	cmd            *osexec.Cmd
	cwd, work, tmp string // the child's working folder (stays empty), logs and destination parent, its temporary location
	steps, dels    string // the steps log and the deletion log
	dest           string // the destination folder of the copies (does not exist yet; its path holds a space)
	token          string // the fake credential the server requires: must appear nowhere
	in             io.WriteCloser
	stdout, stderr lockedBuffer
	done           chan struct{}
	err            error
	gitPIDs        []delGitProc
}

// delGitProc is a git process the copier started, as the child logged it.
type delGitProc struct {
	pid   int
	stamp uint64
}

// newDelRealChild prepares a real-copier child. selfJob makes it call
// KillChildrenOnExit first, as main does (D-069 (1)). The caller may adjust cmd
// before start.
func newDelRealChild(t *testing.T, selfJob bool) *delRealChild {
	t.Helper()
	c := &delRealChild{t: t, cwd: t.TempDir(), work: t.TempDir(), tmp: t.TempDir(),
		token: "FAKE-SENTINEL-" + randomHex(t, 12), done: make(chan struct{})}
	c.steps = filepath.Join(c.work, "steps.log")
	c.dels = filepath.Join(c.work, "deletions.log")
	c.dest = filepath.Join(c.work, "copies dir")
	sj := "0"
	if selfJob {
		sj = "1"
	}
	c.cmd = selfCommand(t, delChildTestName, c.cwd, delChildEnv+"="+delChildRealCopy, delChildStepsEnv+"="+c.steps,
		delChildDeletionsEnv+"="+c.dels, delChildDestEnv+"="+c.dest, delChildTokenEnv+"="+c.token, delChildSelfJobEnv+"="+sj,
		"TMP="+c.tmp, "TEMP="+c.tmp, "TMPDIR="+c.tmp)
	c.cmd.Stdout, c.cmd.Stderr = &c.stdout, &c.stderr
	return c
}

// start starts the child; its standard input is a pipe the parent keeps open.
func (c *delRealChild) start() {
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
		// A git process of the run that is still there is ended (AC-29 cleanup).
		for _, g := range c.readGitPIDs() {
			killProcess(g.pid, g.stamp)
		}
	})
}

func (c *delRealChild) stepsLog() string {
	b, _ := os.ReadFile(c.steps)
	return string(b)
}

func (c *delRealChild) deletions() string {
	b, _ := os.ReadFile(c.dels)
	return string(b)
}

// readGitPIDs returns the git processes the child logged so far.
func (c *delRealChild) readGitPIDs() []delGitProc {
	var out []delGitProc
	sc := bufio.NewScanner(strings.NewReader(c.stepsLog()))
	for sc.Scan() {
		var pid int
		var stamp uint64
		if n, _ := fmt.Sscanf(sc.Text(), "GIT %d %d", &pid, &stamp); n == 2 {
			out = append(out, delGitProc{pid, stamp})
		}
	}
	return out
}

// ready waits until the server holds the clone of repository 2.
func (c *delRealChild) ready() {
	c.t.Helper()
	deadline := time.Now().Add(8 * watchdogDeadline)
	for !strings.Contains(c.stepsLog(), "READY") {
		select {
		case <-c.done:
			c.t.Fatalf("the child ended (%v) before the clone of repository 2; stderr %q; log %q", c.err, c.stderr.String(), c.stepsLog())
		default:
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("the child never reached the clone of repository 2; stderr %q; log %q", c.stderr.String(), c.stepsLog())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// release lets the held clone go on.
func (c *delRealChild) release() {
	c.t.Helper()
	if _, err := c.in.Write([]byte{'x'}); err != nil {
		c.t.Fatalf("writing to the child: %v", err)
	}
}

// wait waits for the end of the child (a hang fails and kills it) and checks what
// every child must satisfy.
func (c *delRealChild) wait() childResult {
	c.t.Helper()
	select {
	case <-c.done:
	case <-time.After(8 * watchdogDeadline):
		_ = c.cmd.Process.Kill()
		<-c.done
		c.t.Fatal("the child did not end (hang); killed")
	}
	res := childResult{code: exitCode(c.t, c.err), stdout: c.stdout.String(), stderr: c.stderr.String()}
	c.checkClean(res)
	return res
}

// checkClean: no credential, panic or stack text anywhere (output, logs, every
// file of the copies and of the child's temporary location), no raw control
// character, nothing in the child's working folder.
func (c *delRealChild) checkClean(res childResult) {
	c.t.Helper()
	forms := []string{c.token, base64.StdEncoding.EncodeToString([]byte(c.token)),
		base64.StdEncoding.EncodeToString([]byte("x-access-token:" + c.token))}
	for _, s := range append(forms, "goroutine ", "panic:", "runtime/debug", ".go:", sentinelAccess) {
		for what, body := range map[string]string{"stdout": res.stdout, "stderr": res.stderr, "steps log": c.stepsLog(), "deletion log": c.deletions()} {
			if strings.Contains(body, s) {
				c.t.Errorf("the %s holds %q", what, s)
			}
		}
	}
	for _, root := range []string{c.dest, c.tmp} {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			if b, err := os.ReadFile(p); err == nil {
				for _, f := range forms {
					if strings.Contains(string(b), f) {
						c.t.Errorf("%s holds the credential (%.12s...)", p, f)
					}
				}
			}
			return nil
		})
	}
	assertNoRawControl(c.t, res.stdout+res.stderr)
	assertEmptyDir(c.t, c.cwd)
}

// names lists the entries of dir by name (empty if it does not exist).
func (c *delRealChild) names(dir string) []string {
	es, _ := os.ReadDir(dir)
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// Control for the child mechanism (every OS, no console needed): the server holds
// the clone of repository 2 until the parent releases it, then the real batch
// copies, verifies, checks the references and deletes all three, in order, and
// the deletion log holds the three. If this fails, a failure of the interrupt and
// kill tests below says nothing about them.
func TestDeleteRealChildCompletes(t *testing.T) {
	c := newDelRealChild(t, false)
	c.start()
	c.ready()
	c.release()
	res := c.wait()
	if res.code != ExitSuccess {
		t.Fatalf("exit %d; stdout:\n%s\nstderr:\n%s\nsteps:\n%s", res.code, res.stdout, res.stderr, c.stepsLog())
	}
	mustContain(t, res.stdout, "Succeeded (3)")
	if got := c.names(c.dest); !slices.Equal(got, []string{"c-1", "c-2", "c-3"}) {
		t.Fatalf("destination %v", got)
	}
	if got := deletionNames(c.deletions()); !slices.Equal(got, []string{listLogin + "/c-1", listLogin + "/c-2", listLogin + "/c-3"}) {
		t.Fatalf("deletion log %v", got)
	}
	if len(c.readGitPIDs()) == 0 {
		t.Fatal("no git process was logged: OnStart did not reach the log")
	}
	for _, g := range c.readGitPIDs() {
		if processAlive(g.pid, g.stamp) {
			t.Errorf("git process %d is still running after a complete run", g.pid)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(c.tmp, "repops-git-*")); len(left) != 0 {
		t.Errorf("isolation folders left in the child's temporary location: %v", left)
	}
}

// deletionNames is the repository of each line of a deletion log.
func deletionNames(log string) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(log), "\n") {
		if _, rest, ok := strings.Cut(l, " DELETE "); ok {
			out = append(out, rest)
		}
	}
	return out
}

// delRealSend sends one interrupt to the child. It reports an error when the OS
// could not deliver it (Windows: no console).
type delRealSend func(t *testing.T, c *delRealChild) error

// testDeleteRealChildInterrupt is AC-28: an interrupt during the clone of
// repository 2 of 3, with the real copier. selfJob repeats it with the process
// job of D-069 (1) in place. prepare adjusts the command before it starts; send
// sends one interrupt. A first interrupt that cannot be sent skips (not verified,
// spec AC-28).
func testDeleteRealChildInterrupt(t *testing.T, selfJob bool, prepare func(*delRealChild), send delRealSend) {
	c := newDelRealChild(t, selfJob)
	prepare(c)
	c.start()
	c.ready()
	pids := c.readGitPIDs()
	if len(pids) == 0 {
		t.Fatal("no git process was started before the clone of repository 2")
	}
	if err := send(t, c); err != nil {
		t.Skipf("AC-28 real interrupt not verified: %v", err)
	}
	// The second one follows at once, while RepOps is still ending git: it changes
	// nothing. (A second event that arrives after the process has stopped listening
	// takes the system default and ends it with STATUS_CONTROL_C_EXIT; that is the
	// same in production and changes nothing on disk.)
	_ = send(t, c)
	res := c.wait()

	// UC-06 section 5: repository 1 succeeded, repository 2 failed, so exit 3.
	if res.code != ExitPartial {
		t.Fatalf("exit %d, want 3; stdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	mustContain(t, res.stdout, "Stopped: interrupted", "Succeeded (1)", "Failed (1)", "Not executed (not started) (1)",
		listLogin+"/c-1", listLogin+"/c-2", listLogin+"/c-3", "local copy failed", "interrupted")
	if strings.Count(res.stderr, stoppingNotice) != 1 {
		t.Errorf("the stopping notice appears %d times; stderr %q", strings.Count(res.stderr, stoppingNotice), res.stderr)
	}
	// Disk: repository 1 was copied and its copy kept; repository 2 has only its
	// incomplete folder, and repository 3 was never started.
	if got := c.names(c.dest); !slices.Equal(got, []string{"c-1", "c-2.repops-incomplete"}) {
		t.Errorf("destination %v, want c-1 and c-2.repops-incomplete only", got)
	}
	mustContain(t, res.stdout, filepath.Join(c.dest, "c-2.repops-incomplete"))
	// Only repository 1 was deleted; nothing of 2 or 3.
	if got := deletionNames(c.deletions()); !slices.Equal(got, []string{listLogin + "/c-1"}) {
		t.Errorf("deletion log %v, want only c-1", got)
	}
	// Whichever process ended git first (QA-S5-3, QA-S5-6): none of the run remains.
	for _, g := range c.readGitPIDs() {
		if processAlive(g.pid, g.stamp) {
			t.Errorf("git process %d of the run is still running after the interrupt", g.pid)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(c.tmp, "repops-git-*")); len(left) != 0 {
		t.Errorf("isolation folders left in the child's temporary location: %v", left)
	}
	// Observation, not a pass criterion (H-4, P-5): who ended git is not known
	// from here; the copy path of the run is "interrupted" whichever it was.
	t.Logf("AC-28 observation: %d git processes were started, none remains; self job %v; exit %d", len(c.readGitPIDs()), selfJob, res.code)
}

// AC-29: the parent kills the child during the clone of repository 2. Nothing runs
// after a kill, so the safety is the order of the steps: the deletion log has no
// repository 2 or 3, and `<dest>/c-2` does not exist. An incomplete folder may
// remain. Observation, not a pass criterion (QA-S5-10): whether a git process of
// the killed run is still running afterwards and for how long; the cleanup ends it.
func TestDeleteRealChildKilledDuringTheCopy(t *testing.T) {
	for _, selfJob := range []bool{false, true} {
		t.Run("self job "+strconv.FormatBool(selfJob), func(t *testing.T) {
			c := newDelRealChild(t, selfJob)
			c.start()
			c.ready()
			if len(c.readGitPIDs()) == 0 {
				t.Fatal("no git process was started before the clone of repository 2")
			}
			killedAt := time.Now()
			if err := c.cmd.Process.Kill(); err != nil {
				t.Fatalf("kill: %v", err)
			}
			<-c.done
			if got := deletionNames(c.deletions()); !slices.Equal(got, []string{listLogin + "/c-1"}) {
				t.Errorf("deletion log %v: a repository other than the first was deleted", got)
			}
			got := c.names(c.dest)
			if slices.Contains(got, "c-2") || slices.Contains(got, "c-3") || slices.Contains(got, "c-3.repops-incomplete") {
				t.Errorf("destination %v: a copy of repository 2 or 3 exists", got)
			}
			c.checkClean(childResult{stdout: c.stdout.String(), stderr: c.stderr.String()})
			// The observation: poll up to 5 s for each git process of the run.
			for _, g := range c.readGitPIDs() {
				lived := time.Duration(0)
				for processAlive(g.pid, g.stamp) && time.Since(killedAt) < 5*time.Second {
					time.Sleep(20 * time.Millisecond)
					lived = time.Since(killedAt)
				}
				t.Logf("AC-29 observation (self job %v): git process %d %s after the kill of the child (%v)", selfJob, g.pid,
					map[bool]string{true: "STILL RUNNING", false: "was gone"}[processAlive(g.pid, g.stamp)], lived.Round(time.Millisecond))
			}
			t.Logf("destination after the kill: %v", got)
		})
	}
}
