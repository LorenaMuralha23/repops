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
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/deletion"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// UC-05 slice 8 (plan §9.7, §11.1): the manual harness of AC-34 and AC-35 and
// the child processes of AC-13, AC-28 and AC-29.
//
// Both run as this package's compiled test binary, gated by environment variables
// in the package's only TestMain (selectharness_test.go) before m.Run. This file
// has no TestMain. Nothing here is part of the shipped binary: the gates, the
// fakes, the local git server and the hooks exist only in _test.go files, and the
// production command has no option that reaches them (D-6, QA-P3-15).

// Environment variables of the test binary only (never read by repops).
const (
	// delHarnessEnv = "1" runs the AC-34/AC-35 harness instead of the tests. Run
	// the compiled test binary directly, never through go test.
	delHarnessEnv = "REPOPS_DELETE_HARNESS"
	// delHarnessLogEnv is the path of the deletion log: required. Each deletion the
	// fake GitHub accepts is appended as one line "<UTC time> DELETE <owner/name>"
	// and synced to disk before the fake answers, so the log can be read after the
	// window is gone (steps B1 and B4).
	delHarnessLogEnv = "REPOPS_DELETE_HARNESS_LOG"
	// delHarnessCopyEnv is "fake" (the default; a scripted copier that creates
	// nothing: steps A) or "real" (the real copier against a local TLS git server
	// with throwaway repositories: steps B).
	delHarnessCopyEnv = "REPOPS_DELETE_HARNESS_COPY"
	// delHarnessDelayEnv optionally slows the harness down (a Go duration from 0s
	// to 1m): a pause after the preview is written and before the confirmation
	// prompt (AC-34 step 6, type-ahead), and, per repository, a wait inside the
	// copy: with the real copier the server holds the pack of each clone for that
	// long; with the fake one the fake copy waits.
	delHarnessDelayEnv = "REPOPS_DELETE_HARNESS_DELAY"

	// delChildEnv names the scenario of a child process (AC-13, AC-28, AC-29).
	delChildEnv = "REPOPS_DELETE_CHILD"
	// The paths and switches the parent gives a real-copier child.
	delChildStepsEnv     = "REPOPS_DELETE_CHILD_STEPS"     // steps log: READY, GIT <pid> <stamp>
	delChildDeletionsEnv = "REPOPS_DELETE_CHILD_DELETIONS" // deletion log
	delChildDestEnv      = "REPOPS_DELETE_CHILD_DEST"      // destination folder of the copies
	delChildSelfJobEnv   = "REPOPS_DELETE_CHILD_SELFJOB"   // "1": the child calls KillChildrenOnExit first
	delChildTokenEnv     = "REPOPS_DELETE_CHILD_TOKEN"     // the fake credential the server requires (a random sentinel)
)

// The -test.run values: the documented one of the harness, and the one a parent
// passes to a child. Both tests are placeholders when reached through m.Run: the
// gates in TestMain run first.
const (
	delHarnessTestName = "TestDeleteHarness"
	delChildTestName   = "TestDeleteChild"
)

// TestDeleteHarness is the documented -test.run value of the harness.
func TestDeleteHarness(t *testing.T) {
	t.Skip("AC-34/AC-35 harness entry point: runs only from TestMain with " + delHarnessEnv + "=1 (plan §11.1)")
}

// TestDeleteChild is the -test.run value a parent passes to a child.
func TestDeleteChild(t *testing.T) {
	t.Skip("child-process entry point: runs only from TestMain with " + delChildEnv + " set (plan §9.7)")
}

// --- the fixture ---

// delHarnessLongName is the 100-character name of the fixture.
var delHarnessLongName = "del-long-" + strings.Repeat("x", 91)

// delHarnessHostileName holds a title-setting OSC, a bell, a right-to-left
// override and a clear-screen CSI, built from code points so the source holds no
// raw hostile character. Every screen must show it as visible escapes. Such a name
// cannot exist on GitHub nor as a folder: only the fake copier accepts it.
var delHarnessHostileName = "del-hostile-" + hESC + "]0;PWNED" + hBEL + hRLO + "evil" + hESC + "[2J"

// delHarnessSnapshots is the fixture of spec §7 "Manual steps A" and "B": at
// least six repositories, one of 100 characters, one with hostile text (not with
// the real copier: it could not be a folder), a private fork, a public archived
// repository and several private non-forks. Every name is synthetic. Sorted by
// name (as the view shows them) the filter "del" keeps them all, del-1 to del-6
// first, which the manual steps rely on.
func delHarnessSnapshots(realCopy bool) []model.RepoSnapshot {
	s := func(id int64, name, vis string, fork, archived bool, desc string) model.RepoSnapshot {
		return model.RepoSnapshot{ID: id, Owner: listLogin, Name: name, Visibility: vis, IsFork: fork,
			IsArchived: archived, Description: desc}
	}
	out := []model.RepoSnapshot{
		s(101, "del-1", "PRIVATE", false, false, "private, short name"),
		s(102, "del-2-medium", "PRIVATE", false, false, "private"),
		s(103, "del-3-a-somewhat-longer-name", "PRIVATE", false, false, "private"),
		s(104, "del-4", "PRIVATE", false, false, "private, no commits with the real copier"),
		s(105, "del-5-xy", "PUBLIC", false, false, "public"),
		s(106, "del-6", "PUBLIC", false, false, "public"),
		s(108, delHarnessLongName, "PRIVATE", false, false, "a 100-character name"),
		s(111, "del-fork", "PRIVATE", true, false, "a private fork: no BR-12 mark"),
		s(112, "del-old-archived", "PUBLIC", false, true, "public, archived"),
	}
	if !realCopy {
		out = append(out, s(107, delHarnessHostileName, "PRIVATE", false, false, "hostile name: shown as visible escapes"))
	}
	return out
}

// --- the stateful fake repository gateway with the deletion log ---

// delHarnessRepository is the harness's ports.RepositoryGateway (plan §11.1): a
// map of the fixture by owner and name. A read returns the current state as the
// REST API would (lower-case visibility, "private" present); a deletion removes
// the entry and answers 204, and before it answers it appends
// "<UTC time> DELETE <owner/name>" to the deletion log and syncs it to disk, so
// the log survives a kill and a closed window (AC-29, AC-35 B1, B4). A log that
// cannot be written refuses the deletion as not sent: a deletion is never
// unlogged. Like the adapter, every method returns ctx.Err() when the context is
// done.
type delHarnessRepository struct {
	logPath string

	mu      sync.Mutex
	repos   map[string]ports.RepoState
	reads   int
	deleted []string // "owner/name", sanitized
}

var _ ports.RepositoryGateway = (*delHarnessRepository)(nil)

func newDelHarnessRepository(snaps []model.RepoSnapshot, logPath string) *delHarnessRepository {
	h := &delHarnessRepository{logPath: logPath, repos: map[string]ports.RepoState{}}
	for _, s := range snaps {
		vis := asciiLower(s.Visibility)
		h.repos[s.Owner+"/"+s.Name] = ports.RepoState{ID: s.ID, Owner: s.Owner, Name: s.Name, Visibility: vis,
			IsFork: ports.FlagOf(s.IsFork), IsArchived: ports.FlagOf(s.IsArchived), Private: ports.FlagOf(vis == "private")}
	}
	return h
}

func (h *delHarnessRepository) GetRepository(ctx context.Context, _ ports.Secret, owner, name string) (ports.RepoState, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepoState{}, err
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

func (h *delHarnessRepository) GetRepositoryByID(ctx context.Context, _ ports.Secret, id int64) (ports.RepoState, error) {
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

// SetVisibility exists because the port has it; the delete command never calls it.
// It is refused as not sent and changes nothing.
func (h *delHarnessRepository) SetVisibility(ctx context.Context, _ ports.Secret, _, _, _ string) (ports.VisibilityChange, error) {
	if err := ctx.Err(); err != nil {
		return ports.VisibilityChange{}, err
	}
	return ports.VisibilityChange{}, &ports.NetworkError{Step: ports.StepVisibilityChange, NotSent: true}
}

func (h *delHarnessRepository) DeleteRepository(ctx context.Context, _ ports.Secret, owner, name string) (ports.RepositoryDeletion, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepositoryDeletion{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	key := owner + "/" + name
	if _, ok := h.repos[key]; !ok {
		return ports.RepositoryDeletion{}, &ports.UnexpectedError{Step: ports.StepRepositoryDelete, Status: 404}
	}
	shown := text.Sanitize(key).String()
	line := time.Now().UTC().Format("2006-01-02T15:04:05.000Z") + " DELETE " + shown + "\n"
	if err := appendSynced(h.logPath, line); err != nil {
		return ports.RepositoryDeletion{}, &ports.NetworkError{Step: ports.StepRepositoryDelete, NotSent: true}
	}
	delete(h.repos, key)
	h.deleted = append(h.deleted, shown)
	return ports.RepositoryDeletion{Status: 204}, nil
}

// appendSynced appends s to the file and syncs it to disk.
func appendSynced(path, s string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(s); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// summaryLines is what the fake GitHub received, one line each, for the harness
// summary after the command returned.
func (h *delHarnessRepository) summaryLines() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []string{delHarnessSummaryLine(h.reads, len(h.deleted))}
	for _, d := range h.deleted {
		out = append(out, "[harness] deleted "+d)
	}
	return out
}

// delHarnessSummaryLine is the first summary line for the given counts.
func delHarnessSummaryLine(reads, deletions int) string {
	return fmt.Sprintf("[harness] fake GitHub: %d repository reads, %d deletions; nothing left this computer", reads, deletions)
}

// --- the fake copier of steps A ---

// delHarnessCopier is the copier of "fake" mode: it creates nothing and answers
// "verified" with the path a real copy would have, after the delay (ended early
// by the context, like a real copy, as an interrupted copy).
type delHarnessCopier struct {
	delay time.Duration
}

var _ ports.LocalCopier = delHarnessCopier{}

func (c delHarnessCopier) Copy(ctx context.Context, _ ports.Secret, r model.RepoSnapshot, folder string, _ func(string)) ports.CopyResult {
	if c.delay > 0 {
		if waitFor(ctx, c.delay) != nil {
			return ports.CopyResult{Status: ports.CopyInterrupted}
		}
	}
	if ctx.Err() != nil {
		return ports.CopyResult{Status: ports.CopyInterrupted}
	}
	return ports.CopyResult{Status: ports.CopyVerified, CopyPath: filepath.Join(folder, r.Name)}
}

func (c delHarnessCopier) CheckReferences(ctx context.Context, _ ports.Secret, _ model.RepoSnapshot, _ string) ports.RefResult {
	if ctx.Err() != nil {
		return ports.RefResult{Status: ports.RefsInterrupted}
	}
	return ports.RefResult{Status: ports.RefsMatch}
}

// --- throwaway repositories for the real copier (no *testing.T) ---

// harnessGit runs plain git with the clean environment of the tests (realEnv).
func harnessGit(dir string, args ...string) error {
	cmd := osexec.Command("git", append([]string{"-c", "core.longpaths=true"}, args...)...)
	cmd.Dir = dir
	cmd.Env = realEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %v: %s", args[0], err, out)
	}
	return nil
}

// seedHarnessRepo creates <root>/<owner>/<name>.git: kind "full" has branches
// main and feature/x, a lightweight tag v0 and an annotated tag v1; "plain" one
// commit on main; "empty" no reference.
func seedHarnessRepo(root, owner, name, kind string) error {
	bare := filepath.Join(root, owner, name+".git")
	if err := os.MkdirAll(filepath.Dir(bare), 0o755); err != nil {
		return err
	}
	if kind == "empty" {
		return harnessGit(root, "init", "-q", "--bare", bare)
	}
	work, err := os.MkdirTemp("", "repops-harness-work-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	steps := [][]string{{"init", "-q", "-b", "main"}}
	commit := func(file string) error {
		if err := os.WriteFile(filepath.Join(work, file), []byte("content of "+file+" in "+name), 0o600); err != nil {
			return err
		}
		return errors.Join(harnessGit(work, "add", file), harnessGit(work, "commit", "-q", "-m", "add "+file))
	}
	if err := harnessGit(work, steps[0]...); err != nil {
		return err
	}
	if err := commit("a.txt"); err != nil {
		return err
	}
	if kind == "full" {
		for _, a := range [][]string{{"tag", "v0"}, {"branch", "feature/x"}} {
			if err := harnessGit(work, a...); err != nil {
				return err
			}
		}
		if err := commit("b.txt"); err != nil {
			return err
		}
		if err := harnessGit(work, "tag", "-a", "v1", "-m", "annotated"); err != nil {
			return err
		}
	}
	return harnessGit(root, "clone", "-q", "--bare", work, bare)
}

// noProxyEnv sets the process environment so that loopback traffic never goes to
// a proxy (plan §5.3, QA-P5-14): the eight proxy variables empty, NO_PROXY set.
func noProxyEnv() {
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		os.Setenv(k, "")
	}
	os.Setenv("NO_PROXY", "127.0.0.1,localhost")
	os.Setenv("no_proxy", "127.0.0.1,localhost")
}

// --- the harness (plan §11.1) ---

// delPauseAfterPreview is the harness's standard output. After the one write of
// a preview it waits delay (or until the run context is done), before the discard
// and the confirmation prompt: the window of AC-34 step 6 in which typed input
// must be discarded. Every other write passes through unchanged.
type delPauseAfterPreview struct {
	w     io.Writer
	ctx   context.Context
	delay time.Duration
}

// deletePreviewMarker is in the one write of every delete preview.
const deletePreviewMarker = "\nRepositories ("

func (p *delPauseAfterPreview) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	if err == nil && p.delay > 0 && bytes.Contains(b, []byte(deletePreviewMarker)) {
		_ = waitFor(p.ctx, p.delay)
	}
	return n, err
}

// runDeleteHarness runs the production "repops delete" (dispatcher, terminal check,
// guard, permission, upgrade check, listing, view, copy choice, folder prompt and
// validation, git check, preview, confirmation, runBatch with the real delete
// operation and the real executor, signal wiring) with the production terminal
// (OSTerminal: real check, real discard), a fake credential store holding a
// credential with "repo" and "delete_repo", the fake GitHub gateway and the
// stateful repository gateway with the deletion log. The copier is the fake one or
// the real one against a local TLS git server on the loopback. No GitHub, no
// keychain, no file outside the deletion log and (real mode) the throwaway
// repositories in a temporary folder removed at the end. After the command
// returned it writes a summary on standard error. It returns RepOps' exit code.
func runDeleteHarness() int {
	usage := func(format string, a ...any) int {
		fmt.Fprintf(os.Stderr, "repops delete harness: "+format+"\n", a...)
		return ExitUsage
	}
	delay, err := parseHarnessDelay(os.Getenv(delHarnessDelayEnv))
	if err != nil {
		return usage("%s: %v", delHarnessDelayEnv, err)
	}
	mode := os.Getenv(delHarnessCopyEnv)
	if mode == "" {
		mode = "fake"
	}
	if mode != "fake" && mode != "real" {
		return usage("%s: use fake or real", delHarnessCopyEnv)
	}
	logPath := os.Getenv(delHarnessLogEnv)
	if logPath == "" {
		return usage("%s: set it to the path of the deletion log (a file in a temporary folder)", delHarnessLogEnv)
	}
	if fi, err := os.Stat(logPath); err == nil && fi.IsDir() {
		return usage("%s: %q is a folder", delHarnessLogEnv, logPath)
	}

	useReal := mode == "real"
	snaps := delHarnessSnapshots(useReal)
	store, gw := connectedAs(listLogin, "repo", "delete_repo")
	gw.Listings = onePage(repoEntries(snaps)...)
	repos := newDelHarnessRepository(snaps, logPath)

	deps := Deps{Store: store, Gateway: gw, Repositories: repos, GOOS: runtime.GOOS, Terminal: OSTerminal()}
	var srv *gitcopytest.Server
	var root string
	if useReal {
		noProxyEnv()
		var code int
		srv, root, code = startHarnessServer(snaps, delay)
		if code != 0 {
			return code
		}
		defer os.RemoveAll(root)
		defer srv.Close()
		// The credential is the one the server requires, so a clone only works if the
		// executor handed the copier the run's token.
		store.Put(testfakes.StoreAccount, ports.Credential{Login: listLogin, Access: ports.NewSecret(srv.Token())})
		c, err := gitcopytest.New(gitcopytest.Options{ScopeBase: srv.URL() + "/", CAFile: srv.CAFile(),
			LowSpeedTime: delay + 2*time.Minute})
		if err != nil {
			return usage("%v", err)
		}
		deps.Copier, deps.Git = c, c
		fmt.Fprintf(os.Stderr, "[harness] throwaway repositories in %s (removed when the command ends)\n", root)
	} else {
		deps.Copier, deps.Git = delHarnessCopier{delay: delay}, &testfakes.GitCheck{}
	}

	// As cmd/repops: the signal context lives until the command returned.
	ctx, stop := SignalContext(context.Background())
	out := &delPauseAfterPreview{w: os.Stdout, ctx: ctx, delay: delay}
	code := Run(ctx, []string{"delete"}, out, os.Stderr, deps)
	stop()

	var b strings.Builder
	for _, l := range repos.summaryLines() {
		b.WriteString(l + "\n")
	}
	b.WriteString("[harness] deletion log: " + logPath + "\n")
	if srv != nil {
		b.WriteString(fmt.Sprintf("[harness] local git server: %d requests, loopback only\n", len(srv.Requests())))
	}
	_, _ = io.WriteString(os.Stderr, b.String()) // a closed pipe is allowed (AC-35 B3)
	return code
}

// startHarnessServer seeds the throwaway repositories of snaps in a new temporary
// folder and starts the local TLS git server over it. A delay holds the pack of
// every clone for that long. It returns a usage error code on failure.
func startHarnessServer(snaps []model.RepoSnapshot, delay time.Duration) (*gitcopytest.Server, string, int) {
	fail := func(err error) (*gitcopytest.Server, string, int) {
		fmt.Fprintf(os.Stderr, "repops delete harness: %v\n", err)
		return nil, "", ExitUsage
	}
	root, err := os.MkdirTemp("", "repops-delete-harness-")
	if err != nil {
		return fail(err)
	}
	modes := map[string]gitcopytest.Mode{}
	for _, s := range snaps {
		kind := "plain"
		switch s.Name {
		case "del-1":
			kind = "full"
		case "del-4":
			kind = "empty"
		}
		if err := seedHarnessRepo(root, s.Owner, s.Name, kind); err != nil {
			_ = os.RemoveAll(root)
			return fail(err)
		}
		if delay > 0 {
			modes[s.Name] = gitcopytest.Mode{QuietBeforePack: delay}
		}
	}
	srv, err := gitcopytest.NewServer(root, gitcopytest.ServerOptions{Modes: modes})
	if err != nil {
		_ = os.RemoveAll(root)
		return fail(err)
	}
	return srv, root, 0
}

// --- child processes (plan §9.7) ---

// Child scenarios of the delete command's flow (AC-13): the prompts read the
// child's standard input, a pipe the parent writes to, and the view reads its own
// private reader (plan §9.1 point 1), never the prompts' input.
const (
	// delChildView: the view gets no key; it stays on screen.
	delChildView = "view"
	// delChildFlow: the view gets Space, Down, Space, Down, Space, Enter (all three
	// repositories of delChildSnapshots selected), then the prompts wait for the parent.
	delChildFlow = "flow"
	// delChildRealCopy: no prompt; runBatch with the real delete operation and the
	// real copier against a local git server which holds the clone of repository 2
	// of 3 until the parent writes a byte to standard input (or kills or interrupts
	// the child) (AC-28, AC-29).
	delChildRealCopy = "realcopy"
)

// delChildSnapshots are three private repositories.
func delChildSnapshots() []model.RepoSnapshot {
	return []model.RepoSnapshot{
		{ID: 301, Owner: listLogin, Name: "c-1", Visibility: "PRIVATE"},
		{ID: 302, Owner: listLogin, Name: "c-2", Visibility: "PRIVATE"},
		{ID: 303, Owner: listLogin, Name: "c-3", Visibility: "PRIVATE"},
	}
}

// runDeleteChild is a child process. It returns RepOps' exit code.
func runDeleteChild(scenario string) int {
	if err := clearInheritedCtrlCIgnore(); err != nil {
		fmt.Fprintf(os.Stderr, "child: the ignore-Ctrl+C flag could not be cleared: %v\n", err)
		return ExitUsage
	}
	if os.Getenv(delChildSelfJobEnv) == "1" {
		if err := KillChildrenOnExit(); err != nil {
			fmt.Fprintf(os.Stderr, "child: KillChildrenOnExit: %v\n", err)
			return ExitUsage
		}
	}
	switch scenario {
	case delChildView, delChildFlow:
		return runDeleteFlowChild(scenario)
	case delChildRealCopy:
		return runDeleteRealCopyChild()
	}
	fmt.Fprintf(os.Stderr, "unknown child scenario %q\n", scenario)
	return ExitUsage
}

// runDeleteFlowChild runs "repops delete" through the dispatcher with the
// production command table (the delete command rebuilt with the view's private
// reader), SignalContext as in cmd/repops, the harness fakes, the terminal check
// injected as true over the parent's pipes, a fixed 80x24 size and the real
// runBatch with the real delete operation. The harness summary follows on
// standard error.
func runDeleteFlowChild(scenario string) int {
	var keys string
	if scenario == delChildFlow {
		down := hESC + "[B"
		keys = " " + down + " " + down + " \r"
	}
	// The view's private reader. It is never closed: an end of input would end the
	// view as an I/O error.
	pr, pw := io.Pipe()
	if keys != "" {
		go func() { _, _ = io.WriteString(pw, keys) }()
	}
	cfg := deleteTestConfig{view: viewTestConfig{sized: true, width: 80, height: 24,
		input: func(io.Reader) io.Reader { return pr }}}

	snaps := delChildSnapshots()
	store, gw := connectedAs(listLogin, "repo", "delete_repo")
	gw.Listings = onePage(repoEntries(snaps)...)
	repos := newDelHarnessRepository(snaps, os.Getenv(delChildDeletionsEnv))
	yes := func() bool { return true }
	deps := Deps{Store: store, Gateway: gw, Repositories: repos, GOOS: runtime.GOOS, Location: utcMinus3,
		Copier: delHarnessCopier{}, Git: &testfakes.GitCheck{},
		Terminal: Terminal{In: os.Stdin, Out: os.Stdout, InIsTerminal: yes, OutIsTerminal: yes,
			DiscardInput: func() { discardInput(os.Stdin) }}}
	cmds := defaultCommands(deps)
	for i := range cmds {
		if cmds[i].name == "delete" {
			cmds[i] = deleteCommand(deps, cfg)
		}
	}
	ctx, stop := SignalContext(context.Background())
	code := run(ctx, []string{"delete"}, os.Stdout, os.Stderr, cmds)
	stop()
	for _, l := range repos.summaryLines() {
		fmt.Fprintln(os.Stderr, l)
	}
	return code
}

// runDeleteRealCopyChild is the child of AC-28 and AC-29. It writes to the steps
// log (fsync'ed per line): "GIT <pid> <stamp>" for every git process the copier
// started, and "READY" when the server holds the pack request of repository 2.
func runDeleteRealCopyChild() int {
	stepsPath, dest := os.Getenv(delChildStepsEnv), os.Getenv(delChildDestEnv)
	var logMu sync.Mutex
	logf := func(format string, args ...any) {
		logMu.Lock()
		defer logMu.Unlock()
		_ = appendSynced(stepsPath, fmt.Sprintf(format+"\n", args...))
	}
	fail := func(err error) int {
		fmt.Fprintf(os.Stderr, "child: %v\n", err)
		return ExitUsage
	}
	noProxyEnv()

	snaps := delChildSnapshots()
	root, err := os.MkdirTemp("", "repops-delchild-root-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(root)
	for _, s := range snaps {
		if err := seedHarnessRepo(root, s.Owner, s.Name, "plain"); err != nil {
			return fail(err)
		}
	}
	release := make(chan struct{})
	go func() {
		_, _ = os.Stdin.Read(make([]byte, 1)) // a byte or the end of input
		close(release)
	}()
	srv, err := gitcopytest.NewServer(root, gitcopytest.ServerOptions{Token: os.Getenv(delChildTokenEnv), Modes: map[string]gitcopytest.Mode{
		"c-2": {Block: release, OnBlocked: func() { logf("READY") }},
	}})
	if err != nil {
		return fail(err)
	}
	defer srv.Close()
	// The parent scans everything for this token: the server must really use it.
	if srv.Token() != os.Getenv(delChildTokenEnv) || srv.Token() == "" {
		return fail(errors.New("the server does not use the credential the parent gave"))
	}
	copier, err := gitcopytest.New(gitcopytest.Options{ScopeBase: srv.URL() + "/", CAFile: srv.CAFile(),
		OnStart: func(pid int) { logf("GIT %d %d", pid, processStamp(pid)) }, LowSpeedTime: 2 * time.Minute})
	if err != nil {
		return fail(err)
	}

	repos := newDelHarnessRepository(snaps, os.Getenv(delChildDeletionsEnv))
	op := plan.DeleteWithCopy(dest)
	conf, ok := plan.NewPreview(op, snaps).Confirm("3")
	if !ok {
		return fail(errors.New("the preview was not confirmed"))
	}
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, ports.Credential{Login: listLogin, Access: ports.NewSecret(srv.Token())})
	ctx, stop := SignalContext(context.Background())
	code := runBatch(ctx, os.Stdout, os.Stderr, conf, batchConfig{
		Operation: deletion.New(repos, op), Copier: copier, Gateway: &testfakes.Gateway{}, Store: store,
		Session: auth.Session{Login: listLogin, Access: ports.NewSecret(srv.Token())}, GOOS: runtime.GOOS,
	})
	stop()
	return code
}

// randomHex is n random bytes in hex.
func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
