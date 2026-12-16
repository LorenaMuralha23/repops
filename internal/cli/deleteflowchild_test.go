package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// UC-05 AC-13 with real signals in a child process (plan §9.7, slice 8): the
// delete command through the dispatcher in a child (deleteharness_test.go,
// runDeleteFlowChild). The view reads its own private reader, the prompts read the
// parent's pipe, so this proves the signal path, not the console read (AC-34
// covers that by hand). Before the accepted answer every signal is a cancel (exit
// 4); after it, the batch's result (exit 3, never 4).

// delFlowChild is a running flow child with its deletion log.
type delFlowChild struct {
	*childRun
	logDir string
}

// newDelFlowChild prepares a flow child in a fresh working directory, with
// TEA_DEBUG and TEA_TRACE set (the library's debug outputs must stay off). The
// caller may adjust cmd before start.
func newDelFlowChild(t *testing.T, scenario string) *delFlowChild {
	t.Helper()
	dir, logDir := t.TempDir(), t.TempDir()
	c := &childRun{t: t, dir: dir, done: make(chan struct{})}
	c.cmd = selfCommand(t, delChildTestName, dir, delChildEnv+"="+scenario,
		delChildDeletionsEnv+"="+filepath.Join(logDir, "deletions.log"), "TEA_DEBUG=true", "TEA_TRACE=trace.log")
	c.cmd.Stdout, c.cmd.Stderr = &c.stdout, &c.stderr
	return &delFlowChild{childRun: c, logDir: logDir}
}

func (c *delFlowChild) deletions() []string {
	b, _ := os.ReadFile(filepath.Join(c.logDir, "deletions.log"))
	return deletionNames(string(b))
}

// The state a parent drives a flow child to before it acts.
type delChildState int

const (
	delAtView delChildState = iota
	delAtCopyChoice
	delAtFolder
	delAtConfirmation
	delInBatch // after the progress line of repository 2
)

const delChildConfirm = "This action is permanent and cannot be undone by RepOps. Type 3 to delete 3 repositories: "

// driveDelChild drives a started flow child to st (delAtView: a view child). The
// copy folder is a missing folder under folder; "nocopy" is used for the batch.
func driveDelChild(c *delFlowChild, st delChildState, folder string) {
	c.t.Helper()
	if st == delAtView {
		c.displayed()
		return
	}
	waitChildOut(c.childRun, promptCopyChoice, 1)
	if st == delAtCopyChoice {
		return
	}
	if st == delInBatch {
		c.write("nocopy\n")
		waitChildOut(c.childRun, delChildConfirm, 1)
		c.write("3\n")
		waitChild(c.childRun, "the progress line of repository 2", func() bool {
			return strings.Contains(c.stderr.String(), "[2/3] ")
		})
		return
	}
	c.write("copy\n")
	waitChildOut(c.childRun, promptFolder, 1)
	if st == delAtFolder {
		return
	}
	c.write(folder + "\n")
	waitChildOut(c.childRun, delChildConfirm, 1)
}

// assertDelChildSignal checks the outcome of a real signal at st (AC-13, OQ-1).
func assertDelChildSignal(t *testing.T, c *delFlowChild, st delChildState, folder string, res childResult) {
	t.Helper()
	summary := delHarnessSummaryLine(0, 0) + "\n"
	switch st {
	case delAtView:
		want := "repops delete: " + msgSelectCancelled + "\n" + summary
		if res.code != ExitCancelled || res.stderr != want {
			t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
		}
		if strings.Contains(res.stdout, promptCopyChoice) {
			t.Fatal("the copy choice was written after a signal in the view")
		}
	case delAtCopyChoice, delAtFolder, delAtConfirmation:
		if res.code != ExitCancelled || res.stderr != deleteCancelLine+"\n"+summary {
			t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
		}
		if st != delAtConfirmation && strings.Contains(res.stdout, "Repositories (") {
			t.Fatal("a preview was written after a signal before the confirmation")
		}
		if len(c.deletions()) != 0 {
			t.Fatalf("deletions %v after a cancel", c.deletions())
		}
		if names := dirNames(t, filepath.Dir(folder)); slices.Contains(names, filepath.Base(folder)) {
			t.Fatalf("the folder %q was created by a cancelled run", folder)
		}
	case delInBatch:
		if res.code != ExitPartial {
			t.Fatalf("exit %d, want 3 (never 4 after the accepted answer); stderr %q", res.code, res.stderr)
		}
		mustContain(t, res.stdout, "Stopped: interrupted", "Not executed (not started)")
		if strings.Contains(res.stderr, "[3/3]") {
			t.Fatalf("repository 3 was started after the signal; stderr %q", res.stderr)
		}
		if strings.Count(res.stderr, stoppingNotice) != 1 {
			t.Fatalf("stderr %q", res.stderr)
		}
		if d := c.deletions(); slices.Contains(d, listLogin+"/c-3") || len(d) > 2 {
			t.Fatalf("deletions %v after the interrupt", d)
		}
		return
	}
	mustNotContain(t, res.stdout, "Succeeded", "Totals")
}

// delChildSignalStates are the states of AC-13 a real signal is sent in.
var delChildSignalStates = []struct {
	name     string
	scenario string
	state    delChildState
}{
	{"in the view", delChildView, delAtView},
	{"at the copy choice", delChildFlow, delAtCopyChoice},
	{"at the folder prompt", delChildFlow, delAtFolder},
	{"at the confirmation prompt", delChildFlow, delAtConfirmation},
	{"after the accepted answer, during the batch", delChildFlow, delInBatch},
}

// Control for the child mechanism (every OS, no console needed): the view takes
// its keys from its private reader, the prompts take the parent's lines, the real
// batch deletes the three fake repositories and the report follows. If this
// fails, a failure of the signal tests says nothing about them.
func TestDeleteFlowChildCompletes(t *testing.T) {
	c := newDelFlowChild(t, delChildFlow)
	c.start()
	driveDelChild(c, delInBatch, "")
	res := c.wait("")
	_ = res
	// The control for the batch state ends by itself (the signal tests interrupt it):
	// the three deletions follow the one-second spacing.
	if res.code != ExitSuccess {
		t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
	}
	mustContain(t, res.stdout, altScreenOff, promptCopyChoice, "Delete 3 repositories, without a local copy.", delChildConfirm, "Succeeded (3)")
	if strings.Index(res.stdout, altScreenOff) > strings.Index(res.stdout, promptCopyChoice) {
		t.Fatal("the copy choice was written before the view was left")
	}
	want := []string{listLogin + "/c-1", listLogin + "/c-2", listLogin + "/c-3"}
	if got := c.deletions(); !slices.Equal(got, want) {
		t.Fatalf("deletion log %v", got)
	}
	wantErr := "[1/3] " + listLogin + "/c-1\n[2/3] " + listLogin + "/c-2\n[3/3] " + listLogin + "/c-3\n" + delHarnessSummaryLine(3, 3) + "\n"
	for _, n := range []string{"c-1", "c-2", "c-3"} {
		wantErr += "[harness] deleted " + listLogin + "/" + n + "\n"
	}
	if res.stderr != wantErr {
		t.Fatalf("stderr %q, want %q", res.stderr, wantErr)
	}
}

// AC-35 step B3 as reduced by OQ-8 (the attempt of slice 8): standard error is a
// real pipe whose read end the parent closes after the first progress line. The
// next progress write fails; the batch stops with "output failed", the report
// reaches standard output, the exit status follows the outcomes (one succeeded, two
// not executed: 3), and no crash text appears. On Linux and macOS the same test
// checks that the closed pipe gives EPIPE, not SIGPIPE (CI only, D-025). It runs
// on every OS; on Windows the owner's manual step B3 stays, as it needs a console
// in a real pipeline.
func TestDeleteFlowChildClosedStandardError(t *testing.T) {
	c := newDelFlowChild(t, delChildFlow)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	c.cmd.Stderr = pw
	c.start()
	pw.Close() // the child holds the only write end
	// Read the first line of standard error, then close the read end, on the same
	// goroutine, so no read is pending when it closes.
	first := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(pr).ReadString('\n')
		pr.Close()
		first <- line
	}()
	waitChildOut(c.childRun, promptCopyChoice, 1)
	c.write("nocopy\n")
	waitChildOut(c.childRun, delChildConfirm, 1)
	c.write("3\n")
	select {
	case line := <-first:
		if line != "[1/3] "+listLogin+"/c-1\n" {
			t.Fatalf("first standard error line %q", line)
		}
	case <-time.After(4 * watchdogDeadline):
		t.Fatal("no progress line on standard error")
	}
	res := c.wait("")
	if res.code != ExitPartial {
		t.Fatalf("exit %d, want 3; stdout %q", res.code, res.stdout)
	}
	mustContain(t, res.stdout, "Stopped: output failed", "Succeeded (1)", "Not executed (not started) (2)")
	mustNotContain(t, res.stdout, crashMessage)
	if got := c.deletions(); !slices.Equal(got, []string{listLogin + "/c-1"}) {
		t.Fatalf("deletion log %v: only the first repository may have been deleted", got)
	}
}
