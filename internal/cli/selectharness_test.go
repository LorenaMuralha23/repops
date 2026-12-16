package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// UC-03 slice 5 (plan §7.2, §8.3, §9.1): the AC-25 manual harness and the
// child-process tests (AC-14 real signals, AC-21).
//
// Both run as this package's compiled test binary, gated in TestMain before
// m.Run by an environment variable. Nothing here is part of the shipped
// binary: the gates, the fakes and the hooks exist only in _test.go files,
// and the production command has no option that reaches them (QA-P3-15).

// Environment variables of the test binary only (never read by repops).
const (
	// harnessEnv = "1" runs the AC-25 harness (plan §7.2) instead of the
	// tests. Run the compiled test binary directly, never through go test.
	harnessEnv = "REPOPS_SELECT_HARNESS"
	// harnessDelayEnv optionally delays the last listing page (a Go
	// duration such as "5s"), for the type-ahead step of AC-25.
	harnessDelayEnv = "REPOPS_SELECT_HARNESS_DELAY"
	// childEnv names the scenario of a child process (plan §8.3).
	childEnv = "REPOPS_SELECT_CHILD"
	// childSentinelEnv is the panic value of the AC-21 scenarios; the
	// parent checks it never surfaces.
	childSentinelEnv = "REPOPS_SELECT_CHILD_SENTINEL"
)

// maxHarnessDelay bounds REPOPS_SELECT_HARNESS_DELAY.
const maxHarnessDelay = time.Minute

// harnessTestName is the -test.run value documented for the owner (plan
// §9.1); childTestName the one the parent passes to a child. Both tests are
// placeholders when reached through m.Run: the gates in TestMain run first.
const (
	harnessTestName = "TestSelectHarness"
	childTestName   = "TestSelectChild"
)

// TestMain gates the harness and the child processes before m.Run (plan
// §7.2, QA-P3-11). Outside a running test os.Exit(0) is allowed, so exit 0
// (continue, empty account) is reported as it is, and the testing framework
// prints nothing after the view. Without the variables the tests run as
// usual. It is the package's only TestMain: the UC-06 batch child and the
// UC-04 visibility harness and child (visibilityharness_test.go) are gated
// here too.
func TestMain(m *testing.M) {
	if os.Getenv(argvHelperEnv) == "1" {
		os.Exit(runArgvHelper())
	}
	// UC-05 slice 8: the stand-in git of the self-job tests (recognized by the
	// executable's name, the copier's environment is an allowlist), the stand-in
	// parent, the delete child and the delete harness.
	if isStandinGit() {
		os.Exit(runStandinGit())
	}
	if spec, ok := os.LookupEnv(procjobParentEnv); ok {
		os.Exit(runProcjobParent(spec))
	}
	if scenario, ok := os.LookupEnv(delChildEnv); ok {
		os.Exit(runDeleteChild(scenario))
	}
	if os.Getenv(delHarnessEnv) == "1" {
		os.Exit(runDeleteHarness())
	}
	if scenario, ok := os.LookupEnv(batchChildEnv); ok {
		os.Exit(runBatchChild(scenario))
	}
	if scenario, ok := os.LookupEnv(childEnv); ok {
		os.Exit(runSelectChild(scenario, os.Getenv(childSentinelEnv)))
	}
	if scenario, ok := os.LookupEnv(visChildEnv); ok {
		os.Exit(runVisibilityChild(scenario))
	}
	if os.Getenv(visHarnessEnv) == "1" {
		os.Exit(runVisibilityHarness())
	}
	if os.Getenv(harnessEnv) == "1" {
		os.Exit(runSelectHarness())
	}
	os.Exit(m.Run())
}

// TestSelectHarness is the documented -test.run value of the AC-25 harness.
// With REPOPS_SELECT_HARNESS=1 TestMain runs the harness before any test;
// reached here, the variable is unset.
func TestSelectHarness(t *testing.T) {
	t.Skip("AC-25 harness entry point: runs only from TestMain with " + harnessEnv + "=1 (plan §9.1)")
}

// TestSelectChild is the -test.run value a parent passes to a child
// process. The child runs from TestMain when REPOPS_SELECT_CHILD is set.
func TestSelectChild(t *testing.T) {
	t.Skip("child-process entry point: runs only from TestMain with " + childEnv + " set (plan §8.3)")
}

// --- AC-25 harness (plan §7.2) ---

// runSelectHarness runs the production "repops select" (dispatcher,
// terminal check, guard, listing, view, runner, signal wiring) with the
// production terminal (OSTerminal: real check, real discard), a fake
// credential store and a fake gateway with no transport (no network, no
// keychain). It writes no file; RepOps' own debug-variable scrubbing
// applies as in production. It returns RepOps' exit code.
func runSelectHarness() int {
	delay, err := parseHarnessDelay(os.Getenv(harnessDelayEnv))
	if err != nil {
		fmt.Fprintf(os.Stderr, "repops select harness: %s: %v\n", harnessDelayEnv, err)
		return ExitUsage
	}
	store, gw := harnessFakes(delay)
	// As cmd/repops: the signal context lives until the command returned.
	ctx, stop := SignalContext(context.Background())
	code := Run(ctx, []string{"select"}, os.Stdout, os.Stderr, Deps{
		Store: store, Gateway: gw, GOOS: runtime.GOOS, Terminal: OSTerminal(),
	})
	stop()
	return code
}

// parseHarnessDelay reads REPOPS_SELECT_HARNESS_DELAY: empty means no
// delay; otherwise a Go duration between 0 and maxHarnessDelay.
func parseHarnessDelay(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, errors.New(`not a duration (use for example "5s")`)
	}
	if d < 0 || d > maxHarnessDelay {
		return 0, fmt.Errorf("must be between 0s and %v", maxHarnessDelay)
	}
	return d, nil
}

// harnessFakes returns the harness's fake store (a valid credential of
// fake values) and gateway: the guard answers with the "repo" permission,
// and the listing returns harnessEntries over pages of ports.ListPageSize.
// With delay > 0 the request of the last page waits that long (or until
// the run context is cancelled, like a real request).
func harnessFakes(delay time.Duration) (*testfakes.Store, *testfakes.Gateway) {
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = harnessPages(harnessEntries())
	if delay > 0 {
		last, n := len(gw.Listings), 0
		gw.OnCall = func(ctx context.Context, method string) error {
			if method != testfakes.MethodListOwned {
				return nil
			}
			if n++; n != last {
				return nil
			}
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				return nil
			}
		}
	}
	return store, gw
}

// harnessTotal is the number of repositories the harness lists (plan §7.2:
// at least 200, over 50-entry pages).
const harnessTotal = 212

// harnessLongName is the 100-character name of the harness fixture.
var harnessLongName = "long-name-" + strings.Repeat("x", 90)

// harnessEntries is the AC-25 fixture (plan §7.2): the AC-19 hostile set,
// a Japanese description, a single-emoji description, a ZWJ sequence,
// combining marks, a 100-character name, Calculator, my-calc, CALC-legacy,
// clock (and docs, whose description, not name, holds "calc"), one fork,
// one archived, with and without README, filled to harnessTotal with
// "sample-NNN". Every name is synthetic. Typing "calc" in the view must
// leave exactly Calculator, CALC-legacy and my-calc; "zzz" matches nothing.
func harnessEntries() []ports.RepoEntry {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, time.UTC) }
	snaps := hostileFixture() // IDs 1..7
	snaps = append(snaps,
		model.RepoSnapshot{ID: 20, Name: harnessLongName, Visibility: "PUBLIC", Description: "a 100-character name",
			PushedAt: day(3, 1), HasReadme: true},
		model.RepoSnapshot{ID: 21, Name: "desc-japanese", Visibility: "PUBLIC",
			Description: "\u65e5\u672c\u8a9e\u306e\u8aac\u660e" + strings.Repeat("\u65e5\u672c\u8a9e", 30), PushedAt: day(3, 2)},
		model.RepoSnapshot{ID: 22, Name: "desc-emoji", Visibility: "PUBLIC", Description: "\U0001F600", PushedAt: day(3, 3)},
		model.RepoSnapshot{ID: 23, Name: "desc-zwj", Visibility: "PUBLIC",
			Description: "\U0001F468\u200d\U0001F469\u200d\U0001F467 family", PushedAt: day(3, 4)},
		model.RepoSnapshot{ID: 24, Name: "desc-combining", Visibility: "PUBLIC",
			Description: "cafe\u0301 re\u0301sume\u0301 na\u0131\u0308ve", PushedAt: day(3, 5)},
		model.RepoSnapshot{ID: 25, Name: "desc-2000", Visibility: "PUBLIC", Description: strings.Repeat("long ", 400)},
		model.RepoSnapshot{ID: 30, Name: "Calculator", Visibility: "PRIVATE", Description: "A sample calculator",
			PushedAt: day(2, 28), HasReadme: true},
		model.RepoSnapshot{ID: 31, Name: "CALC-legacy", Visibility: "PUBLIC", Description: "Old version",
			IsArchived: true, PushedAt: day(1, 15)},
		model.RepoSnapshot{ID: 32, Name: "clock", Visibility: "PUBLIC", Description: "A clock", PushedAt: day(4, 1),
			HasReadme: true},
		model.RepoSnapshot{ID: 33, Name: "docs", Visibility: "PUBLIC", Description: "a calc helper", PushedAt: day(4, 2)},
		model.RepoSnapshot{ID: 34, Name: "my-calc", Visibility: "PUBLIC", Description: "Fork of a calculator",
			IsFork: true, PushedAt: day(4, 3)},
	)
	for i := 1; len(snaps) < harnessTotal; i++ {
		s := model.RepoSnapshot{ID: int64(1000 + i), Name: fmt.Sprintf("sample-%03d", i), Visibility: "PUBLIC",
			Description: fmt.Sprintf("Sample repository %d", i), HasReadme: i%2 == 0}
		if i%3 == 0 {
			s.Visibility = "PRIVATE"
		}
		if i%5 != 0 { // every fifth was never pushed
			s.PushedAt = day(time.Month(1+i%12), 1+i%28)
		}
		snaps = append(snaps, s)
	}
	for i := range snaps {
		snaps[i].Owner = listLogin
	}
	return repoEntries(snaps)
}

// harnessPages splits entries into listing pages of ports.ListPageSize;
// every page but the last announces a next page with a fresh cursor.
func harnessPages(entries []ports.RepoEntry) []testfakes.ListingReply {
	var out []testfakes.ListingReply
	for i := 0; i < len(entries); i += ports.ListPageSize {
		end := min(i+ports.ListPageSize, len(entries))
		p := ports.RepoPage{TotalCount: len(entries), Repos: entries[i:end]}
		if end < len(entries) {
			p.HasNextPage, p.EndCursor = true, fmt.Sprintf("harness-page-%d", len(out)+1)
		}
		out = append(out, testfakes.ListingReply{Page: p})
	}
	return out
}

// The harness fixture holds what plan §7.2 promises, and the owner's AC-25
// steps 1-3 hold on it offline: run through the CLI end-to-end harness
// (production command, injected terminal), the counter shows the total,
// "calc" leaves exactly Calculator, CALC-legacy and my-calc, "zzz" leaves
// none, every frame passes the AC-19 stream checks, and Ctrl+C cancels.
func TestHarnessFixtureForAC25(t *testing.T) {
	entries := harnessEntries()
	pages := harnessPages(entries)
	if len(entries) < 200 || len(entries) != harnessTotal {
		t.Fatalf("%d entries, want %d (at least 200)", len(entries), harnessTotal)
	}
	if len(pages) < 4 {
		t.Fatalf("%d pages, want at least 4", len(pages))
	}
	for i, p := range pages {
		if len(p.Page.Repos) > ports.ListPageSize || p.Page.HasNextPage != (i < len(pages)-1) {
			t.Fatalf("page %d: %d entries, next %v", i+1, len(p.Page.Repos), p.Page.HasNextPage)
		}
	}
	var forks, archived, readme, noReadme, hostile int
	for _, e := range entries {
		if e.IsFork {
			forks++
		}
		if e.IsArchived {
			archived++
		}
		if len(e.RootEntries) > 0 {
			readme++
		} else {
			noReadme++
		}
		if e.ID >= 1 && e.ID <= 7 {
			hostile++
		}
		if strings.Contains(strings.ToLower(e.Name), "zzz") {
			t.Fatalf("%q matches zzz", e.Name)
		}
	}
	if forks != 1 || archived != 1 || readme == 0 || noReadme == 0 || hostile != 7 {
		t.Fatalf("forks %d, archived %d, README %d/%d, hostile %d", forks, archived, readme, noReadme, hostile)
	}
	if len(harnessLongName) != 100 {
		t.Fatalf("long name has %d characters", len(harnessLongName))
	}

	store, gw := harnessFakes(0)
	r := selectCmd(t, store, gw, selectSetup{})
	r.displayed()
	s := r.probe()
	if c := counterLine(s.view); c != fmt.Sprintf("0 selected of %d", harnessTotal) {
		t.Fatalf("counter = %q", c)
	}
	r.send(typed("calc")...)
	s = r.eventually("calc filter", func(s viewState) bool { return s.filter == "calc" })
	if got := s.visible; !slices.Equal(got, []string{"CALC-legacy", "Calculator", "my-calc"}) {
		t.Fatalf("calc matches %q", got)
	}
	r.send(keyCtrlU)
	r.send(typed("zzz")...)
	s = r.eventually("zzz filter", func(s viewState) bool { return s.filter == "zzz" })
	if len(s.visible) != 0 || !strings.Contains(s.view, "No repositories match") {
		t.Fatalf("zzz shows %q\n%s", s.visible, s.view)
	}
	r.send(keyCtrlC)
	res := r.wait()
	if res.code != ExitCancelled || res.stderr != msgCancelLine {
		t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
	}
	if n := gw.CallCount(testfakes.MethodListOwned); n != len(pages) {
		t.Fatalf("%d listing requests, want %d", n, len(pages))
	}
}

func TestParseHarnessDelay(t *testing.T) {
	for _, c := range []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"", 0, true}, {"0s", 0, true}, {"5s", 5 * time.Second, true}, {"1m", time.Minute, true},
		{"-1s", 0, false}, {"61s", 0, false}, {"5", 0, false}, {"abc", 0, false},
	} {
		got, err := parseHarnessDelay(c.in)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("parseHarnessDelay(%q) = %v, %v", c.in, got, err)
		}
	}
}

// AC-25 step 5 support: the delay holds the last listing page only, and an
// interrupt during it ends the request like a real one.
func TestHarnessDelayHoldsTheLastPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const delay = 5 * time.Second
		// listAll requests every page; the last one with ctx. It returns
		// the time the last request took and its error.
		listAll := func(ctx context.Context) (time.Duration, error) {
			_, gw := harnessFakes(delay)
			pages, cursor := len(gw.Listings), ""
			for i := 1; i < pages; i++ {
				start := time.Now()
				p, err := gw.ListOwnedRepositories(context.Background(), ports.NewSecret("x"), cursor)
				if err != nil || time.Since(start) != 0 {
					t.Fatalf("page %d: err %v after %v", i, err, time.Since(start))
				}
				cursor = p.EndCursor
			}
			start := time.Now()
			_, err := gw.ListOwnedRepositories(ctx, ports.NewSecret("x"), cursor)
			return time.Since(start), err
		}
		if took, err := listAll(context.Background()); err != nil || took != delay {
			t.Fatalf("last page: err %v after %v, want %v", err, took, delay)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		time.AfterFunc(time.Second, cancel)
		if took, err := listAll(ctx); !errors.Is(err, context.Canceled) || took != time.Second {
			t.Fatalf("interrupted last page: err %v after %v", err, took)
		}
	})
}

// --- Processes running this test binary ---

// lockedBuffer is a bytes.Buffer safe for one writer (os/exec's copy
// goroutine) and one reader (the test).
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// selfCommand prepares this test binary as a child process: -test.run set
// to run, working directory dir, the parent's environment without any
// REPOPS_SELECT_, REPOPS_VISIBILITY_, REPOPS_DELETE_ or REPOPS_PROCJOB_ variable, plus env.
func selfCommand(t *testing.T, run, dir string, env ...string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("test binary path: %v", err)
	}
	cmd := exec.Command(exe, "-test.run=^"+run+"$")
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if up := strings.ToUpper(kv); !strings.HasPrefix(up, "REPOPS_SELECT_") && !strings.HasPrefix(up, "REPOPS_VISIBILITY_") &&
			!strings.HasPrefix(up, "REPOPS_DELETE_") && !strings.HasPrefix(up, "REPOPS_PROCJOB_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	return cmd
}

// exitCode returns the exit code of a finished command.
func exitCode(t *testing.T, err error) int {
	t.Helper()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.ExitCode()
	default:
		t.Fatalf("running the child: %v", err)
		return -1
	}
}

// assertEmptyDir fails if dir holds any file (AC-15, AC-21: no file
// created in the working directory).
func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	if names := dirNames(t, dir); len(names) != 0 {
		t.Fatalf("files created in the working directory: %d", len(names))
	}
}

// AC-25 step 9 and AC-18, through the real harness process: run as the
// procedure runs it, but with stdin from the null device and stdout and
// stderr as pipes (the production terminal check, not an injected one),
// the harness refuses with the S-9 message, exit 1, prints nothing on
// stdout and creates no file. This also checks the TestMain gate: no test
// runs, and the testing framework prints nothing. An invalid delay is a
// harness usage error (exit 2) before anything else.
func TestHarnessRefusesWithoutTerminal(t *testing.T) {
	for _, c := range []struct {
		name, delay string
		code        int
		stderr      string
	}{
		{"no terminal", "5s", ExitFailure, "repops select: " + msgSelectNeedsTerminal + "\nrepops select: " +
			msgSelectWhereToRun + "\n"},
		{"invalid delay", "soon", ExitUsage, "repops select harness: " + harnessDelayEnv +
			": not a duration (use for example \"5s\")\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			cmd := selfCommand(t, harnessTestName, dir, harnessEnv+"=1", harnessDelayEnv+"="+c.delay,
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

// --- Child processes (plan §8.3: AC-14 real signals, AC-21) ---

// Child scenarios. "view" opens the view and waits; the others panic,
// with the sentinel as the value, once the parent types childTrigger.
const (
	childView         = "view"
	childPanicUpdate  = "panic-update"
	childPanicView    = "panic-view"
	childPanicCommand = "panic-command"
	childTrigger      = "!"
)

// runSelectChild is a child process (plan §8.3): "repops select" through
// the dispatcher with the production command table, SignalContext as in
// cmd/repops, fakes at the ports, the terminal check injected as true over
// the pipes the parent gave (QA-S3-19), a fixed 80x24 size, and the
// scenario's runner hooks. It returns RepOps' exit code.
func runSelectChild(scenario, sentinel string) int {
	cfg := viewTestConfig{sized: true, width: 80, height: 24}
	triggered := func(msg tea.Msg) bool {
		k, ok := msg.(tea.KeyPressMsg)
		return ok && k.Text == childTrigger
	}
	var viewPanics atomic.Bool
	switch scenario {
	case childView:
	case childPanicUpdate:
		cfg.onUpdate = func(msg tea.Msg) tea.Cmd {
			if triggered(msg) {
				panic(sentinel)
			}
			return nil
		}
	case childPanicView:
		cfg.onUpdate = func(msg tea.Msg) tea.Cmd {
			if triggered(msg) {
				viewPanics.Store(true)
			}
			return nil
		}
		cfg.onView = func() {
			if viewPanics.Load() {
				panic(sentinel)
			}
		}
	case childPanicCommand:
		cfg.onUpdate = func(msg tea.Msg) tea.Cmd {
			if triggered(msg) {
				return func() tea.Msg { panic(sentinel) }
			}
			return nil
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown child scenario %q\n", scenario)
		return ExitUsage
	}
	store, gw := listedAs(viewCalc())
	yes := func() bool { return true }
	deps := Deps{Store: store, Gateway: gw, GOOS: runtime.GOOS, Location: utcMinus3,
		Terminal: Terminal{In: os.Stdin, Out: os.Stdout, InIsTerminal: yes, OutIsTerminal: yes,
			DiscardInput: func() { discardInput(os.Stdin) }}}
	cmds := defaultCommands(deps)
	for i := range cmds {
		if cmds[i].name == "select" {
			cmds[i] = selectCommand(deps, cfg)
		}
	}
	ctx, stop := SignalContext(context.Background())
	code := run(ctx, []string{"select"}, os.Stdout, os.Stderr, cmds)
	stop()
	return code
}

// childRun is a running child process.
type childRun struct {
	t              *testing.T
	cmd            *exec.Cmd
	dir            string
	in             io.Writer
	stdout, stderr lockedBuffer
	done           chan struct{}
	err            error
}

// newChild prepares a child for scenario in a fresh working directory, with
// TEA_DEBUG and TEA_TRACE set (AC-15, AC-21: the library's debug outputs
// must stay off). The caller may adjust cmd before start.
func newChild(t *testing.T, scenario, sentinel string) *childRun {
	t.Helper()
	dir := t.TempDir()
	c := &childRun{t: t, dir: dir, done: make(chan struct{})}
	c.cmd = selfCommand(t, childTestName, dir, childEnv+"="+scenario, childSentinelEnv+"="+sentinel,
		"TEA_DEBUG=true", "TEA_TRACE=trace.log")
	c.cmd.Stdout, c.cmd.Stderr = &c.stdout, &c.stderr
	return c
}

// start starts the child. Its stdin is a pipe the parent keeps open (an
// input EOF would end the view as an I/O error).
func (c *childRun) start() {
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

// displayed waits until the child's stdout holds the first frame: the
// alternate screen and the counter line (plan §8.3).
func (c *childRun) displayed() {
	c.t.Helper()
	deadline := time.Now().Add(4 * watchdogDeadline)
	for {
		out := c.stdout.String()
		if strings.Contains(out, altScreenOn) && strings.Contains(out, " selected of ") {
			return
		}
		select {
		case <-c.done:
			c.t.Fatalf("the child ended (%v) before the view was displayed; stderr %q", c.err, c.stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			c.t.Fatal("the child never displayed the view")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// write sends raw bytes to the child's stdin.
func (c *childRun) write(s string) {
	c.t.Helper()
	if _, err := c.in.Write([]byte(s)); err != nil {
		c.t.Fatalf("writing to the child: %v", err)
	}
}

// childResult is a finished child.
type childResult struct {
	code           int
	stdout, stderr string
}

// wait waits for the child (a hang fails: the child is killed) and checks
// the rules of every child: no file in its working directory (TEA_TRACE,
// TEA_DEBUG), no sentinel and no panic or stack text in its output.
func (c *childRun) wait(sentinel string) childResult {
	c.t.Helper()
	select {
	case <-c.done:
	case <-time.After(4 * watchdogDeadline):
		_ = c.cmd.Process.Kill()
		<-c.done
		c.t.Fatal("the child did not end (hang); killed")
	}
	res := childResult{code: exitCode(c.t, c.err), stdout: c.stdout.String(), stderr: c.stderr.String()}
	all := res.stdout + res.stderr
	if sentinel != "" && strings.Contains(all, sentinel) {
		c.t.Fatal("the panic value reached the output")
	}
	for _, s := range []string{"goroutine ", "panic:", "Caught panic", "runtime/debug", ".go:", sentinelAccess, sentinelRefresh} {
		if strings.Contains(all, s) {
			c.t.Fatalf("output holds %q", s)
		}
	}
	assertNoRawControl(c.t, res.stderr)
	assertEmptyDir(c.t, c.dir)
	return res
}

// printedSet reports whether stdout holds a printed set (S-1).
func printedSet(stdout string) bool {
	return strings.Contains(stdout, "repository selected") || strings.Contains(stdout, "repositories selected")
}

// randomSentinel returns a fresh panic value for one child.
func randomSentinel(t *testing.T) string {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random sentinel: %v", err)
	}
	return "SENTINEL-" + hex.EncodeToString(b)
}

// Control for the child-process mechanism (every OS, no console needed):
// the child displays the view over pipes, Space and Enter arrive as raw
// bytes, the terminal is restored, and the printed set follows. If this
// fails, a skip or failure of the signal tests says nothing about signals.
func TestSelectChildContinues(t *testing.T) {
	c := newChild(t, childView, "")
	c.start()
	c.displayed()
	c.write(" \r")
	res := c.wait("")
	if res.code != ExitSuccess || res.stderr != "" {
		t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
	}
	_, after, ok := strings.Cut(res.stdout, altScreenOff)
	if !ok || !strings.HasSuffix(after, "CALC-legacy\n\n1 repository selected\n") {
		t.Fatalf("no restore before the printed set, or wrong set: %q", after)
	}
}

// AC-21 (P level, plan §8.3): a panic in Update, in View and in a
// background command of a real process, with TEA_DEBUG=true and TEA_TRACE
// set, in a fresh working directory: only crashMessage on stderr, exit 1,
// no printed set, no sentinel, no panic or stack text, no new file, and the
// terminal restore sequences written after the panic.
func TestSelectChildCrashShowsOnlyTheShortError(t *testing.T) {
	for _, scenario := range []string{childPanicUpdate, childPanicView, childPanicCommand} {
		t.Run(scenario, func(t *testing.T) {
			sentinel := randomSentinel(t)
			c := newChild(t, scenario, sentinel)
			c.start()
			c.displayed()
			c.write(childTrigger)
			res := c.wait(sentinel)
			if res.code != ExitFailure || res.stderr != crashMessage+"\n" {
				t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
			}
			if printedSet(res.stdout) {
				t.Fatal("a set was printed after a crash")
			}
			for _, seq := range restoreSequences {
				if !strings.Contains(res.stdout, seq) {
					t.Fatalf("restore sequence %q missing after the crash", seq)
				}
			}
		})
	}
}

// assertSignalCancel checks the AC-14 outcome of a real signal after the
// first display: the cancel message, exit 4, no printed set, and the
// terminal restored.
func assertSignalCancel(t *testing.T, res childResult) {
	t.Helper()
	if res.code != ExitCancelled || res.stderr != msgCancelLine {
		t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
	}
	if printedSet(res.stdout) {
		t.Fatal("a set was printed after a signal")
	}
	if !strings.Contains(res.stdout, altScreenOff) {
		t.Fatal("the alternate screen was not left")
	}
}
