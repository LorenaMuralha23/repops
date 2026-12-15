package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// UC-04 slice 6 (plan §10.1, §10.2, §9.1 points 1 and 5): the manual harness
// of AC-24 and AC-25 and the child processes of AC-13 and AC-25 step B3.
//
// Both run as this package's compiled test binary, gated by environment
// variables in the package's only TestMain (selectharness_test.go) before
// m.Run. This file has no TestMain. Nothing here is part of the shipped
// binary: the gates, the fakes and the hooks exist only in _test.go files, and
// the production command has no option that reaches them (D-9, QA-P3-15).

// Environment variables of the test binary only (never read by repops).
const (
	// visHarnessEnv = "1" runs the AC-24/AC-25 harness instead of the tests.
	// Run the compiled test binary directly, never through go test.
	visHarnessEnv = "REPOPS_VISIBILITY_HARNESS"
	// visHarnessDelayEnv optionally slows the harness down (a Go duration from
	// 0s to 1m): a pause after the preview is written and before the
	// confirmation prompt (AC-24 step 6, type-ahead), and the same wait inside
	// every fake re-check and change request (wider windows for Ctrl+C, AC-25
	// step B1).
	visHarnessDelayEnv = "REPOPS_VISIBILITY_HARNESS_DELAY"
	// visChildEnv names the scenario of a child process (AC-13, AC-25 B3).
	visChildEnv = "REPOPS_VISIBILITY_CHILD"
)

// The -test.run values: the documented one of the harness, and the one a
// parent passes to a child. Both tests are placeholders when reached through
// m.Run: the gates in TestMain run first.
const (
	visHarnessTestName = "TestVisibilityHarness"
	visChildTestName   = "TestVisibilityChild"
)

// TestVisibilityHarness is the documented -test.run value of the harness.
func TestVisibilityHarness(t *testing.T) {
	t.Skip("AC-24/AC-25 harness entry point: runs only from TestMain with " + visHarnessEnv + "=1 (plan §10.1)")
}

// TestVisibilityChild is the -test.run value a parent passes to a child.
func TestVisibilityChild(t *testing.T) {
	t.Skip("child-process entry point: runs only from TestMain with " + visChildEnv + " set (plan §10.2)")
}

// --- the harness (plan §10.1) ---

// runVisibilityHarness runs the production "repops visibility" (dispatcher,
// terminal check, guard, permission, listing, view, prompts, preview,
// confirmation, runBatch with the real visibility operation, signal wiring)
// with the production terminal (OSTerminal: real check, real discard), a fake
// credential store, the fake GitHubGateway and a stateful fake
// RepositoryGateway. No network, no keychain, no file written. After the
// command returned it writes one summary of the fake requests on standard
// error, so the owner can see that nothing was changed. It returns RepOps'
// exit code.
func runVisibilityHarness() int {
	delay, err := parseHarnessDelay(os.Getenv(visHarnessDelayEnv))
	if err != nil {
		fmt.Fprintf(os.Stderr, "repops visibility harness: %s: %v\n", visHarnessDelayEnv, err)
		return ExitUsage
	}
	snaps := visHarnessSnapshots()
	store, gw := listedAs(snaps)
	repos := newHarnessRepository(snaps, delay)
	// As cmd/repops: the signal context lives until the command returned.
	ctx, stop := SignalContext(context.Background())
	out := &pauseAfterPreview{w: os.Stdout, ctx: ctx, delay: delay}
	code := Run(ctx, []string{"visibility"}, out, os.Stderr, Deps{
		Store: store, Gateway: gw, Repositories: repos, GOOS: runtime.GOOS, Terminal: OSTerminal(),
	})
	stop()
	repos.summary(os.Stderr)
	return code
}

// visHarnessLongName is the 100-character name of the fixture.
var visHarnessLongName = "priv-long-" + strings.Repeat("x", 90)

// visHarnessHostileName holds a title-setting OSC, a bell, a right-to-left
// override and a clear-screen CSI, built from code points so the source holds
// no raw hostile character. The preview, the prompts and the report must show
// it as visible escapes.
var visHarnessHostileName = "priv-hostile-" + hESC + "]0;PWNED" + hBEL + hRLO + "evil" + hESC + "[2J"

// visHarnessSnapshots is the fixture of spec §7 "Manual steps A" and "B":
// eight private repositories (names of different lengths, one of 100
// characters, one hostile), three public ones, one private fork and one private
// archived repository. Every name is synthetic. Sorted by name (as the view
// shows them), the filter "priv" leaves the eight private ones with priv-1 to
// priv-6 first, and "pub" the three public ones.
func visHarnessSnapshots() []model.RepoSnapshot {
	s := func(id int64, name, vis string, fork, archived bool, desc string) model.RepoSnapshot {
		return model.RepoSnapshot{ID: id, Owner: listLogin, Name: name, Visibility: vis, IsFork: fork,
			IsArchived: archived, Description: desc}
	}
	return []model.RepoSnapshot{
		s(101, "priv-1", "PRIVATE", false, false, "private, short name"),
		s(102, "priv-2-medium", "PRIVATE", false, false, "private"),
		s(103, "priv-3-a-somewhat-longer-name", "PRIVATE", false, false, "private"),
		s(104, "priv-4", "PRIVATE", false, false, "private"),
		s(105, "priv-5-xy", "PRIVATE", false, false, "private"),
		s(106, "priv-6", "PRIVATE", false, false, "private"),
		s(107, visHarnessHostileName, "PRIVATE", false, false, "hostile name: shown as visible escapes"),
		s(108, visHarnessLongName, "PRIVATE", false, false, "a 100-character name"),
		s(111, "pub-1", "PUBLIC", false, false, "public"),
		s(112, "pub-2", "PUBLIC", false, false, "public"),
		s(113, "pub-3", "PUBLIC", false, false, "public"),
		s(121, "forked-copy", "PRIVATE", true, false, "a fork: always skipped"),
		s(122, "old-archived", "PRIVATE", false, true, "archived: always skipped"),
	}
}

// pauseAfterPreview is the harness's standard output. After the one write of
// a preview that has repositories to change it waits delay (or until the run
// context is done), before the discard and the confirmation prompt: the window
// of AC-24 step 6 in which typed input must be discarded. Every other write
// passes through unchanged.
type pauseAfterPreview struct {
	w     io.Writer
	ctx   context.Context
	delay time.Duration
}

// previewMarker is in the preview write only when something will change.
const previewMarker = "\nWill change ("

func (p *pauseAfterPreview) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	if err == nil && p.delay > 0 && bytes.Contains(b, []byte(previewMarker)) {
		_ = waitFor(p.ctx, p.delay)
	}
	return n, err
}

// waitFor waits d, or less if ctx ends first (then it returns ctx.Err()).
func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// harnessRepository is the harness's stateful ports.RepositoryGateway (plan
// §10.1): a map of the fixture by owner and name. GetRepository returns the
// current state as the REST API would (lower-case visibility, "private"
// present); SetVisibility changes it and answers 200 with the new state. Like
// the adapter, both return ctx.Err() when the context is done, and an unknown
// visibility is a NotSent network error before anything changes. With a delay,
// every request waits that long first, ended early by its context like a real
// request: a re-check runs on the run context (an interrupt ends it, AC-25 B1
// "before any success"), a change request on the executor's detached context
// (an interrupt does not cut it short: the request in flight finishes).
type harnessRepository struct {
	delay time.Duration

	mu      sync.Mutex
	repos   map[string]ports.RepoState
	reads   int
	changes []string // "owner/name: visibility", sanitized
	// deletions counts DeleteRepository calls that reached the fake. The
	// visibility command never makes one, so the tests assert it stays zero
	// (QA-W1-1): a wrong call would otherwise look like an ordinary network
	// failure.
	deletions int
}

var _ ports.RepositoryGateway = (*harnessRepository)(nil)

func newHarnessRepository(snaps []model.RepoSnapshot, delay time.Duration) *harnessRepository {
	h := &harnessRepository{delay: delay, repos: map[string]ports.RepoState{}}
	for _, s := range snaps {
		vis := asciiLower(s.Visibility)
		h.repos[s.Owner+"/"+s.Name] = ports.RepoState{ID: s.ID, Owner: s.Owner, Name: s.Name, Visibility: vis,
			IsFork: ports.FlagOf(s.IsFork), IsArchived: ports.FlagOf(s.IsArchived), Private: ports.FlagOf(vis == "private")}
	}
	return h
}

func (h *harnessRepository) GetRepository(ctx context.Context, _ ports.Secret, owner, name string) (ports.RepoState, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepoState{}, err
	}
	if h.delay > 0 {
		if err := waitFor(ctx, h.delay); err != nil {
			return ports.RepoState{}, err
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reads++
	st, ok := h.repos[owner+"/"+name]
	if !ok {
		return ports.RepoState{}, &ports.UnexpectedError{Step: ports.StepRepositoryRead, Status: 404}
	}
	return st, nil
}

func (h *harnessRepository) SetVisibility(ctx context.Context, _ ports.Secret, owner, name, visibility string) (ports.VisibilityChange, error) {
	if err := ctx.Err(); err != nil {
		return ports.VisibilityChange{}, err
	}
	if visibility != "public" && visibility != "private" {
		return ports.VisibilityChange{}, &ports.NetworkError{Step: ports.StepVisibilityChange, NotSent: true}
	}
	if h.delay > 0 {
		if err := waitFor(ctx, h.delay); err != nil {
			return ports.VisibilityChange{}, err
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	key := owner + "/" + name
	st, ok := h.repos[key]
	if !ok {
		return ports.VisibilityChange{}, &ports.UnexpectedError{Step: ports.StepVisibilityChange, Status: 404}
	}
	st.Visibility, st.Private = visibility, ports.FlagOf(visibility == "private")
	h.repos[key] = st
	h.changes = append(h.changes, text.Sanitize(key).String()+": "+visibility)
	return ports.VisibilityChange{Status: 200, State: st}, nil
}

// GetRepositoryByID and DeleteRepository exist because the port has them
// (UC-05 plan §4.2, QA-P5-9); the visibility command never calls either. The
// identifier read answers from the same map; the deletion is refused as not
// sent and changes nothing, so this harness can never delete.
func (h *harnessRepository) GetRepositoryByID(ctx context.Context, _ ports.Secret, id int64) (ports.RepoState, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepoState{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reads++
	for _, st := range h.repos {
		if id > 0 && st.ID == id {
			return st, nil
		}
	}
	return ports.RepoState{}, &ports.UnexpectedError{Step: ports.StepRepositoryRead, Status: 404}
}

func (h *harnessRepository) DeleteRepository(ctx context.Context, _ ports.Secret, _, _ string) (ports.RepositoryDeletion, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepositoryDeletion{}, err
	}
	h.mu.Lock()
	h.deletions++
	h.mu.Unlock()
	return ports.RepositoryDeletion{}, &ports.NetworkError{Step: ports.StepRepositoryDelete, NotSent: true}
}

// summary writes what the fake GitHub received, after the command returned. A
// write error is ignored (standard error may be a closed pipe, AC-25 B3).
func (h *harnessRepository) summary(w io.Writer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "[harness] fake GitHub: %d repository reads, %d change requests; nothing left this computer\n",
		h.reads, len(h.changes))
	for _, c := range h.changes {
		b.WriteString("[harness] changed " + c + "\n")
	}
	_, _ = io.WriteString(w, b.String())
}

// harnessSummaryLine is the first summary line for the given counts.
func harnessSummaryLine(reads, changes int) string {
	return fmt.Sprintf("[harness] fake GitHub: %d repository reads, %d change requests; nothing left this computer\n",
		reads, changes)
}

// --- child processes (plan §9.1 points 1 and 5, §10.2) ---

// Child scenarios. In both the prompts read the child's standard input, a pipe
// the parent writes to, and the view reads its own private reader (plan §9.1
// point 1), never the prompts' input.
const (
	// visChildView: the view gets no key; it stays on screen.
	visChildView = "view"
	// visChildFlow: the view gets Space, Down, Space, Down, Space, Enter (all
	// three repositories of visChildSnapshots selected), then the prompts wait
	// for the parent.
	visChildFlow = "flow"
)

// visChildSnapshots are three private repositories.
func visChildSnapshots() []model.RepoSnapshot {
	return []model.RepoSnapshot{
		{ID: 201, Owner: listLogin, Name: "c-1", Visibility: "PRIVATE"},
		{ID: 202, Owner: listLogin, Name: "c-2", Visibility: "PRIVATE"},
		{ID: 203, Owner: listLogin, Name: "c-3", Visibility: "PRIVATE"},
	}
}

// visChildConfirm is the confirmation prompt of the flow with target public.
const visChildConfirm = "3 repositories will become public; type 3 to confirm: "

// runVisibilityChild is a child process: "repops visibility" through the
// dispatcher with the production command table (the visibility command rebuilt
// with the view's private reader), SignalContext as in cmd/repops, the harness
// fakes, the terminal check injected as true over the parent's pipes, a fixed
// 80x24 size and the real runBatch. On Windows it first clears the
// ignore-Ctrl+C flag a new process group inherits (plan §9.1 point 5); a
// failure there is reported, never ignored. It returns RepOps' exit code; the
// harness summary follows on standard error.
func runVisibilityChild(scenario string) int {
	if err := clearInheritedCtrlCIgnore(); err != nil {
		fmt.Fprintf(os.Stderr, "child: the ignore-Ctrl+C flag could not be cleared: %v\n", err)
		return ExitUsage
	}
	var keys string
	switch scenario {
	case visChildView:
	case visChildFlow:
		down := hESC + "[B"
		keys = " " + down + " " + down + " \r"
	default:
		fmt.Fprintf(os.Stderr, "unknown child scenario %q\n", scenario)
		return ExitUsage
	}
	// The view's private reader. It is never closed: an end of input would end
	// the view as an I/O error.
	pr, pw := io.Pipe()
	if keys != "" {
		go func() { _, _ = io.WriteString(pw, keys) }()
	}
	cfg := visibilityTestConfig{view: viewTestConfig{sized: true, width: 80, height: 24,
		input: func(io.Reader) io.Reader { return pr }}}

	snaps := visChildSnapshots()
	store, gw := listedAs(snaps)
	repos := newHarnessRepository(snaps, 0)
	yes := func() bool { return true }
	deps := Deps{Store: store, Gateway: gw, Repositories: repos, GOOS: runtime.GOOS, Location: utcMinus3,
		Terminal: Terminal{In: os.Stdin, Out: os.Stdout, InIsTerminal: yes, OutIsTerminal: yes,
			DiscardInput: func() { discardInput(os.Stdin) }}}
	cmds := defaultCommands(deps)
	for i := range cmds {
		if cmds[i].name == "visibility" {
			cmds[i] = visibilityCommand(deps, cfg)
		}
	}
	ctx, stop := SignalContext(context.Background())
	code := run(ctx, []string{"visibility"}, os.Stdout, os.Stderr, cmds)
	stop()
	repos.summary(os.Stderr)
	return code
}

// newVisChild prepares a visibility child in a fresh working directory, with
// TEA_DEBUG and TEA_TRACE set (the library's debug outputs must stay off).
// The caller may adjust cmd before start.
func newVisChild(t *testing.T, scenario string) *childRun {
	t.Helper()
	dir := t.TempDir()
	c := &childRun{t: t, dir: dir, done: make(chan struct{})}
	c.cmd = selfCommand(t, visChildTestName, dir, visChildEnv+"="+scenario, "TEA_DEBUG=true", "TEA_TRACE=trace.log")
	c.cmd.Stdout, c.cmd.Stderr = &c.stdout, &c.stderr
	return c
}

// waitChild polls until cond holds on the child's output, or fails when the
// child ends first or time runs out.
func waitChild(c *childRun, what string, cond func() bool) {
	c.t.Helper()
	deadline := time.Now().Add(4 * watchdogDeadline)
	for !cond() {
		select {
		case <-c.done:
			if cond() {
				return
			}
			c.t.Fatalf("the child ended (%v) before %s; stdout %q; stderr %q", c.err, what, c.stdout.String(), c.stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("the child never reached %s; stdout %q", what, c.stdout.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitChildOut waits until the child's standard output holds s n times.
func waitChildOut(c *childRun, s string, n int) {
	c.t.Helper()
	waitChild(c, fmt.Sprintf("%q written %d times", s, n), func() bool { return strings.Count(c.stdout.String(), s) >= n })
}

// The state a parent drives a flow child to before it acts.
type visChildState int

const (
	atView visChildState = iota
	atTarget
	atConfirmation
	inBatch // after the progress line of repository 2
)

// driveVisChild drives a started flow child to st (atView: a view child).
func driveVisChild(c *childRun, st visChildState) {
	c.t.Helper()
	if st == atView {
		c.displayed()
		return
	}
	waitChildOut(c, promptTarget, 1)
	if st == atTarget {
		return
	}
	c.write("public\n")
	waitChildOut(c, visChildConfirm, 1)
	if st == atConfirmation {
		return
	}
	c.write("3\n")
	waitChild(c, "the progress line of repository 2", func() bool {
		return strings.Contains(c.stderr.String(), "[2/3] ")
	})
}

// assertVisChildSignal checks the outcome of a real signal at st (AC-13, OQ-1):
// before the accepted answer, a cancel with exit 4, the cancel message, no
// report and no fake request; after it, the batch's result (exit 3, never 4).
func assertVisChildSignal(t *testing.T, st visChildState, res childResult) {
	t.Helper()
	switch st {
	case atView:
		want := "repops visibility: " + msgSelectCancelled + "\n" + harnessSummaryLine(0, 0)
		if res.code != ExitCancelled || res.stderr != want {
			t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
		}
		if strings.Contains(res.stdout, promptTarget) {
			t.Fatal("the target prompt was written after a signal in the view")
		}
	case atTarget, atConfirmation:
		if res.code != ExitCancelled || res.stderr != cancelStderr+harnessSummaryLine(0, 0) {
			t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
		}
		if st == atTarget && strings.Contains(res.stdout, "Will change (") {
			t.Fatal("a preview was written after a signal at the target prompt")
		}
	case inBatch:
		if res.code != ExitPartial {
			t.Fatalf("exit %d, want 3 (never 4 after the accepted answer); stderr %q", res.code, res.stderr)
		}
		// Repository 2 was already in progress or done when the signal came;
		// repository 3 is never started and never changed.
		mustContain(t, res.stdout, "Stopped: interrupted", "Not executed (not started) (1)"+lf+"  "+listLogin+"/c-3"+lf)
		if strings.Contains(res.stderr, "[3/3]") || strings.Contains(res.stderr, "/c-3: public") {
			t.Fatalf("repository 3 was started after the signal; stderr %q", res.stderr)
		}
		if strings.Count(res.stderr, stoppingNotice) != 1 {
			t.Fatalf("stderr %q", res.stderr)
		}
		return
	}
	mustNotContain(t, res.stdout, "Succeeded", "Totals")
}

// lf is a line feed, for expected texts that span lines.
const lf = string(rune(0x0a))

// visChildSignalStates are the states of AC-13 a real signal is sent in.
var visChildSignalStates = []struct {
	name     string
	scenario string
	state    visChildState
}{
	{"in the view", visChildView, atView},
	{"at the target prompt", visChildFlow, atTarget},
	{"at the confirmation prompt", visChildFlow, atConfirmation},
	{"after the accepted answer, during the batch", visChildFlow, inBatch},
}

// Control for the child-process mechanism (every OS, no console needed): the
// view takes its keys from its private reader, the prompts take the parent's
// lines, the real runBatch changes the three fake repositories and the report
// follows. If this fails, a failure of the signal or closed-pipe tests says
// nothing about them.
func TestVisibilityChildCompletes(t *testing.T) {
	c := newVisChild(t, visChildFlow)
	c.start()
	driveVisChild(c, atConfirmation)
	c.write("3\n")
	res := c.wait("")
	if res.code != ExitSuccess {
		t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
	}
	wantErr := "[1/3] " + listLogin + "/c-1\n[2/3] " + listLogin + "/c-2\n[3/3] " + listLogin + "/c-3\n" +
		harnessSummaryLine(3, 3)
	for _, n := range []string{"c-1", "c-2", "c-3"} {
		wantErr += "[harness] changed " + listLogin + "/" + n + ": public\n"
	}
	if res.stderr != wantErr {
		t.Fatalf("stderr %q, want %q", res.stderr, wantErr)
	}
	mustContain(t, res.stdout, altScreenOff, promptTarget, "Will change (3):", visChildConfirm, "Succeeded (3)")
	if strings.Index(res.stdout, altScreenOff) > strings.Index(res.stdout, promptTarget) {
		t.Fatal("the target prompt was written before the view was left")
	}
}

// AC-25 step B3 as reduced by OQ-8 (plan §10.2): standard error is a real
// pipe whose read end the parent closes after the first progress line. The
// next progress write fails; the batch stops with "output failed", the report
// reaches standard output, the exit status follows the outcomes (one
// succeeded, two not executed: 3), and no crash text appears. On Linux and
// macOS the same test checks that the closed pipe gives EPIPE, not SIGPIPE
// (CI only, D-025).
func TestVisibilityChildClosedStandardError(t *testing.T) {
	c := newVisChild(t, visChildFlow)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	c.cmd.Stderr = pw
	c.start()
	pw.Close() // the child holds the only write end
	// Read the first line of standard error, then close the read end, on the
	// same goroutine, so no read is pending when it closes.
	first := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(pr).ReadString('\n')
		pr.Close()
		first <- line
	}()
	driveVisChild(c, atConfirmation)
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
}

// The harness refuses without a terminal, through the real harness process
// run as the procedure runs it but with standard input from the null device
// and pipes for the output: the production terminal check refuses with the
// S-9 message, exit 1, nothing on standard output, the harness summary shows
// no request, and no file is created. This also checks the TestMain gate: no
// test runs. An invalid delay is a harness usage error (exit 2).
func TestVisibilityHarnessRefusesWithoutTerminal(t *testing.T) {
	for _, c := range []struct {
		name, delay string
		code        int
		stderr      string
	}{
		{"no terminal", "5s", ExitFailure, "repops visibility: " + msgSelectNeedsTerminal + "\nrepops visibility: " +
			msgSelectWhereToRun + "\n" + harnessSummaryLine(0, 0)},
		{"invalid delay", "soon", ExitUsage, "repops visibility harness: " + visHarnessDelayEnv +
			": not a duration (use for example \"5s\")\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			cmd := selfCommand(t, visHarnessTestName, dir, visHarnessEnv+"=1", visHarnessDelayEnv+"="+c.delay,
				"TEA_DEBUG=true", "TEA_TRACE=trace.log")
			var stdout, stderr lockedBuffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr // stdin: the null device
			done := make(chan error, 1)
			if err := cmd.Start(); err != nil {
				t.Fatalf("start: %v", err)
			}
			go func() { done <- cmd.Wait() }()
			var err error
			select {
			case err = <-done:
			case <-time.After(4 * watchdogDeadline):
				_ = cmd.Process.Kill()
				<-done
				t.Fatal("the harness did not return (hang)")
			}
			if code := exitCode(t, err); code != c.code {
				t.Fatalf("exit %d, want %d; stderr %q", code, c.code, stderr.String())
			}
			if stdout.String() != "" || stderr.String() != c.stderr {
				t.Fatalf("stdout %q, stderr %q", stdout.String(), stderr.String())
			}
			assertEmptyDir(t, dir)
		})
	}
}

// --- offline checks of the harness pieces ---

// The fixture holds what spec §7 "Manual steps A" and "B" and plan §10.1
// promise: at least 5 private and 3 public repositories, names of different
// lengths, one of 100 characters, one hostile, at least 6 that can be made
// public, plus a fork and an archived one (skip reasons), unique names and
// identifiers, all of the listing's owner.
func TestVisibilityHarnessFixture(t *testing.T) {
	snaps := visHarnessSnapshots()
	var private, public, eligiblePublic int
	names, ids, lengths := map[string]bool{}, map[int64]bool{}, map[int]bool{}
	for _, s := range snaps {
		if names[strings.ToLower(s.Name)] || ids[s.ID] || s.Owner != listLogin {
			t.Fatalf("duplicate or foreign entry %q", s.Name)
		}
		names[strings.ToLower(s.Name)], ids[s.ID], lengths[len(s.Name)] = true, true, true
		switch s.Visibility {
		case "PRIVATE":
			private++
			if !s.IsFork && !s.IsArchived {
				eligiblePublic++
			}
		case "PUBLIC":
			public++
		}
	}
	if private < 5 || public < 3 || eligiblePublic < 6 || len(lengths) < 5 {
		t.Fatalf("%d private, %d public, %d can be made public, %d name lengths", private, public, eligiblePublic, len(lengths))
	}
	if len(visHarnessLongName) != 100 || !names[visHarnessLongName] {
		t.Fatalf("long name: %d characters", len(visHarnessLongName))
	}
	for _, r := range []string{hESC, hBEL, hRLO} {
		if !strings.Contains(visHarnessHostileName, r) {
			t.Fatalf("the hostile name lacks U+%04X", []rune(r)[0])
		}
	}
	if safe := text.Sanitize(visHarnessHostileName).String(); strings.ContainsAny(safe, hESC+hBEL+hRLO) {
		t.Fatalf("the hostile name is not neutralized by Sanitize: %q", safe)
	}
	// Under the filter "priv" the view lists the eight private repositories,
	// priv-1 to priv-6 first (the owner's steps rely on this order).
	sorted := slices.Clone(snaps)
	slices.SortFunc(sorted, func(a, b model.RepoSnapshot) int {
		return strings.Compare(asciiLower(a.Name), asciiLower(b.Name))
	})
	var priv []string
	for _, s := range sorted {
		if strings.Contains(asciiLower(s.Name), "priv") {
			priv = append(priv, s.Name)
		}
	}
	want := []string{"priv-1", "priv-2-medium", "priv-3-a-somewhat-longer-name", "priv-4", "priv-5-xy", "priv-6"}
	if len(priv) != 8 || !slices.Equal(priv[:6], want) {
		t.Fatalf("filter priv: %q", priv)
	}
}

func TestHarnessRepositoryIsStateful(t *testing.T) {
	snaps := visHarnessSnapshots()
	h := newHarnessRepository(snaps, 0)
	ctx, tok := context.Background(), ports.NewSecret("x")
	st, err := h.GetRepository(ctx, tok, listLogin, "priv-1")
	want := ports.RepoState{ID: 101, Owner: listLogin, Name: "priv-1", Visibility: "private",
		IsFork: ports.FlagFalse, IsArchived: ports.FlagFalse, Private: ports.FlagTrue}
	if err != nil || st != want {
		t.Fatalf("GET = %+v, %v", st, err)
	}
	ch, err := h.SetVisibility(ctx, tok, listLogin, "priv-1", "public")
	want.Visibility, want.Private = "public", ports.FlagFalse
	if err != nil || ch.Status != 200 || ch.State != want {
		t.Fatalf("PATCH = %+v, %v", ch, err)
	}
	if st, _ := h.GetRepository(ctx, tok, listLogin, "priv-1"); st != want {
		t.Fatalf("GET after the change = %+v", st)
	}
	if _, err := h.GetRepository(ctx, tok, listLogin, "missing"); !isStatus(err, 404) {
		t.Fatalf("unknown repository: %v", err)
	}
	var ne *ports.NetworkError
	if _, err := h.SetVisibility(ctx, tok, listLogin, "priv-2-medium", "internal"); !errors.As(err, &ne) || !ne.NotSent {
		t.Fatalf("invalid visibility: %v", err)
	}
	if _, err := h.SetVisibility(ctx, tok, listLogin, "missing", "public"); !isStatus(err, 404) {
		t.Fatalf("unknown repository: %v", err)
	}
	done, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := h.GetRepository(done, tok, listLogin, "priv-1"); err != context.Canceled {
		t.Fatalf("done context: %v", err)
	}
	if _, err := h.SetVisibility(done, tok, listLogin, "priv-4", "public"); err != context.Canceled {
		t.Fatalf("done context: %v", err)
	}
	var b strings.Builder
	h.summary(&b)
	if b.String() != harnessSummaryLine(3, 1)+"[harness] changed "+listLogin+"/priv-1: public\n" {
		t.Fatalf("summary %q", b.String())
	}
	// The deletion is refused as not sent and is counted, so a wrong call shows.
	if _, err := h.DeleteRepository(ctx, tok, listLogin, "priv-1"); !errors.As(err, &ne) || !ne.NotSent || h.deletions != 1 {
		t.Fatalf("deletion: %v, counted %d", err, h.deletions)
	}
	if _, err := h.DeleteRepository(done, tok, listLogin, "priv-1"); err != context.Canceled || h.deletions != 1 {
		t.Fatalf("deletion with a done context: %v, counted %d", err, h.deletions)
	}
	if st, _ := h.GetRepository(ctx, tok, listLogin, "priv-1"); st.Name != "priv-1" {
		t.Fatal("a refused deletion changed the fixture")
	}
	// A hostile name is sanitized in the summary.
	h.SetVisibility(ctx, tok, listLogin, visHarnessHostileName, "public")
	b.Reset()
	h.summary(&b)
	assertNoHidden(t, "summary", b.String())
	if !strings.Contains(b.String(), text.Sanitize(listLogin+"/"+visHarnessHostileName).String()) {
		t.Fatalf("summary %q", b.String())
	}
}

// isStatus reports whether err is an *UnexpectedError with that status.
func isStatus(err error, status int) bool {
	var ue *ports.UnexpectedError
	return errors.As(err, &ue) && ue.Status == status
}

// The delay of the change request waits exactly the delay, and a done context
// ends it like a real request, with nothing changed.
func TestHarnessRepositoryDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const delay = 5 * time.Second
		h := newHarnessRepository(visHarnessSnapshots(), delay)
		tok := ports.NewSecret("x")
		start := time.Now()
		if _, err := h.SetVisibility(context.Background(), tok, listLogin, "priv-1", "public"); err != nil ||
			time.Since(start) != delay {
			t.Fatalf("err %v after %v", err, time.Since(start))
		}
		start = time.Now()
		if st, err := h.GetRepository(context.Background(), tok, listLogin, "priv-1"); err != nil ||
			st.Visibility != "public" || time.Since(start) != delay {
			t.Fatalf("read: %q, err %v after %v", st.Visibility, err, time.Since(start))
		}
		for _, method := range []string{"read", "change"} {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(time.Second, cancel)
			start = time.Now()
			if method == "read" {
				_, err := h.GetRepository(ctx, tok, listLogin, "priv-2-medium")
				if err != context.Canceled || time.Since(start) != time.Second {
					t.Fatalf("interrupted read: err %v after %v", err, time.Since(start))
				}
				continue
			}
			_, err := h.SetVisibility(ctx, tok, listLogin, "priv-2-medium", "public")
			if err != context.Canceled || time.Since(start) != time.Second {
				t.Fatalf("interrupted change: err %v after %v", err, time.Since(start))
			}
		}
		if st := h.repos[listLogin+"/priv-2-medium"]; st.Visibility != "private" || h.reads != 1 || len(h.changes) != 1 {
			t.Fatalf("after the interrupts: %q, %d reads, %d changes", st.Visibility, h.reads, len(h.changes))
		}
	})
}

// AC-24 step 6 support: the pause follows the preview write that has
// repositories to change, and no other write; a done context ends it.
func TestPauseAfterPreview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const delay = 5 * time.Second
		pv := renderPreview(previewOf(plan.Public, snap(1, "a", "PRIVATE", false, false)), nil)
		zero := renderPreview(previewOf(plan.Public, snap(1, "a", "PUBLIC", false, false)), nil)
		for _, c := range []struct {
			name  string
			delay time.Duration
			write string
			want  time.Duration
		}{
			{"preview", delay, pv, delay},
			{"preview without delay", 0, pv, 0},
			{"zero eligible preview", delay, zero, 0},
			{"prompt", delay, promptTarget, 0},
			{"report", delay, "Succeeded (1)\n", 0},
		} {
			var out bytes.Buffer
			p := &pauseAfterPreview{w: &out, ctx: context.Background(), delay: c.delay}
			start := time.Now()
			n, err := p.Write([]byte(c.write))
			if err != nil || n != len(c.write) || out.String() != c.write || time.Since(start) != c.want {
				t.Errorf("%s: n %d, err %v, waited %v, want %v", c.name, n, err, time.Since(start), c.want)
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(time.Second, cancel)
		p := &pauseAfterPreview{w: io.Discard, ctx: ctx, delay: delay}
		start := time.Now()
		if _, err := p.Write([]byte(pv)); err != nil || time.Since(start) != time.Second {
			t.Fatalf("interrupted pause: err %v after %v", err, time.Since(start))
		}
		// A write error is returned and nothing waits.
		p = &pauseAfterPreview{w: failWriter{}, ctx: context.Background(), delay: delay}
		start = time.Now()
		if _, err := p.Write([]byte(pv)); err == nil || time.Since(start) != 0 {
			t.Fatalf("failed write: err %v after %v", err, time.Since(start))
		}
	})
}

// Rehearsal of the owner's sequences on the harness fixture, offline (fake
// selection step, controlled clock, the harness's stateful repository fake and
// the real runBatch): what AC-24 steps 1, 7, 8 and AC-25 steps B1 and B2 expect
// to see holds before the owner runs them in a real terminal.
func TestVisibilityHarnessRehearsal(t *testing.T) {
	byName := map[string]model.RepoSnapshot{}
	for _, s := range visHarnessSnapshots() {
		byName[s.Name] = s
	}
	pick := func(names ...string) []model.RepoSnapshot {
		var out []model.RepoSnapshot
		for _, n := range names {
			out = append(out, byName[n])
		}
		return out
	}
	hostileShown := text.Sanitize(listLogin + "/" + visHarnessHostileName).String()
	for _, c := range []struct {
		name    string
		snaps   []model.RepoSnapshot
		target  plan.Visibility
		changed int
		shown   []string
	}{
		{"A1 three private to public, hostile and long names", pick("priv-1", visHarnessHostileName, visHarnessLongName),
			plan.Public, 3, append([]string{hostileShown, listLogin + "/" + visHarnessLongName, confirmPublic3}, warnPublic[:]...)},
		{"A7 public to private", pick("pub-1", "pub-2"), plan.Private, 2, append([]string{confirmPrivate2}, warnPrivate[:]...)},
		{"B1 six eligible and two skipped", pick("priv-1", "priv-2-medium", "priv-3-a-somewhat-longer-name", "priv-4",
			"priv-5-xy", "priv-6", "forked-copy", "old-archived"), plan.Public, 6,
			[]string{"6 repositories will become public; type 6 to confirm: ", "Skipped (2):", "fork: visibility cannot be changed",
				"archived", "Succeeded (6)"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarnessRepository(visHarnessSnapshots(), 0)
				store, _ := connectedAs(listLogin, "repo")
				_, res := runConfirmed(t, visSetup{snaps: c.snaps, repoGateway: h, store: store, gw: &testfakes.Gateway{}}, c.target)
				if res.code != ExitSuccess {
					t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
				}
				mustContain(t, res.stdout, c.shown...)
				mustContain(t, res.stdout, "Succeeded ("+strconv.Itoa(c.changed)+")")
				var b strings.Builder
				h.summary(&b)
				if !strings.HasPrefix(b.String(), harnessSummaryLine(c.changed, c.changed)) {
					t.Fatalf("summary %q", b.String())
				}
			})
		})
	}
	t.Run("A8 only already-private repositories, target private", func(t *testing.T) {
		h := newHarnessRepository(visHarnessSnapshots(), 0)
		r := startVisibility(t, visSetup{fake: true, snaps: pick("priv-1", "priv-4"), repoGateway: h, batch: noBatch(t)})
		r.ask(promptTarget, 1, "private\n")
		res := r.wait()
		if res.code != ExitSuccess {
			t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
		}
		mustContain(t, res.stdout, "Skipped (2):", "already private", msgNothingToChange)
		var b strings.Builder
		h.summary(&b)
		if b.String() != harnessSummaryLine(0, 0) || h.deletions != 0 {
			t.Fatalf("summary %q, deletion calls %d", b.String(), h.deletions)
		}
	})
}
