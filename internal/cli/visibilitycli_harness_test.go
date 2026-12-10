package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/selection"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// CLI end-to-end harness for "repops visibility" (UC-04 plan §9.1, slice 5).
// Every test enters through the dispatcher (run) with the production command
// table, in which the visibility command is rebuilt with the test
// configuration. Fakes only at the ports. Two modes:
//
//   - the real selection view, on its own private reader (viewTestConfig.input,
//     plan §9.1 point 1), while Terminal.In serves only the prompts: used by the
//     tests that need the real view, on the real clock;
//   - the test-only selection step (plan §9.1 point 2): a fake caller that
//     returns a selected value, so a test can use a controlled clock.
//
// The prompts' input is a fakeIn (promptfake_test.go); stdout goes to an
// orderLog together with every DiscardInput call, so the recorder sees the
// order the plan states (preview write, discard, prompt write).

// lockedBuf is a writer whose content can be read while the run is going.
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// batchCall is one call of the batch seam.
type batchCall struct {
	ctx       context.Context
	conf      plan.Confirmed
	cfg       batchConfig
	discards  int // DiscardInput calls so far
	readsSeen int // reads of Terminal.In so far
}

// visSetup adapts one run. The zero value: the listing of fixture F4, a
// connected credential with "repo" only, the real selection view, a terminal
// whose discard clears the fake input like a real one, the real runBatch.
type visSetup struct {
	ctx    context.Context
	snaps  []model.RepoSnapshot
	store  *testfakes.Store
	gw     *testfakes.Gateway
	repos  *testfakes.Repository
	scopes []string // scopes of the guard's GET /user; default "repo"
	// repoGateway, if set, is Deps.Repositories instead of repos (the harness's
	// stateful fake, slice 6).
	repoGateway ports.RepositoryGateway

	// fake makes the test-only selection step return these snapshots, all selected,
	// with step's session (default: the credential of the store).
	fake    bool
	session *auth.Session

	noClear             bool // DiscardInput only logs
	noDiscard           bool // a Terminal without DiscardInput
	nilIn               bool // Terminal.In is nil
	noInTerm, noOutTerm bool
	noRepos             bool // Deps.Repositories is nil
	goos                string

	// batch is the batch seam; nil means the real runBatch. The seam returns the
	// code it is given.
	batch     func(call batchCall) int
	batchCode int

	// viewIn wraps the view's private reader (nil: the pipe the test writes to).
	viewIn func(io.Reader) io.Reader

	// onSelect runs inside the test-only selection step, before it returns.
	onSelect func()
	// prep runs after the run is built and before it starts: a test sets the
	// hooks of the fake input and of the output log there.
	prep func(r *visRun)
}

type visRun struct {
	t     *testing.T
	store *testfakes.Store
	gw    *testfakes.Gateway
	repos *testfakes.Repository
	in    *fakeIn
	log   *orderLog // stdout, and "D" for every DiscardInput
	errw  *lockedBuf
	view  *recorder

	viewPipe *io.PipeWriter
	prog     atomic.Pointer[tea.Program]
	started  chan struct{}
	done     chan struct{}
	code     int
	timedOut atomic.Bool

	mu    sync.Mutex
	calls []batchCall
}

// visFixture is the listing of fixture F4 (spec §7) as the listing returns it
// (owner = login), alphabetical.
func visFixture() []model.RepoSnapshot {
	f := fixtureF4()
	for i := range f {
		f[i].Owner = listLogin
	}
	return f
}

// startVisibility runs "repops visibility" through the dispatcher in the
// background. The cleanup ends a run that a failed test left open and fails the
// test if a prompt reader goroutine does not end.
func startVisibility(t *testing.T, su visSetup) *visRun {
	t.Helper()
	snaps := su.snaps
	if snaps == nil {
		snaps = visFixture()
	}
	store, gw := su.store, su.gw
	if store == nil || gw == nil {
		scopes := su.scopes
		if scopes == nil {
			scopes = []string{"repo"}
		}
		defStore, defGw := connectedAs(listLogin, scopes...)
		if store == nil {
			store = defStore
		}
		if gw == nil {
			gw = defGw
		}
	}
	if gw.Listings == nil {
		gw.Listings = onePage(repoEntries(snaps)...)
	}
	repos := su.repos
	if repos == nil {
		repos = &testfakes.Repository{}
	}
	ctx := su.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	r := &visRun{t: t, store: store, gw: gw, repos: repos, in: newFakeIn(), log: &orderLog{}, errw: &lockedBuf{},
		view: &recorder{}, started: make(chan struct{}), done: make(chan struct{})}

	term := Terminal{
		In:            r.in,
		Out:           r.view,
		InIsTerminal:  func() bool { return !su.noInTerm },
		OutIsTerminal: func() bool { return !su.noOutTerm },
	}
	if su.nilIn {
		term.In = nil
	}
	if !su.noDiscard {
		term.DiscardInput = func() {
			r.log.add("D")
			if !su.noClear {
				r.in.discard()
			}
		}
	}
	goos := su.goos
	if goos == "" {
		goos = "windows"
	}
	deps := Deps{Store: store, Gateway: gw, Repositories: repos, GOOS: goos, Location: utcMinus3, Terminal: term}
	if su.repoGateway != nil {
		deps.Repositories = su.repoGateway
	}
	if su.noRepos {
		deps.Repositories = nil
	}

	cfg := visibilityTestConfig{}
	if su.fake {
		cfg.selectStep = func(_ context.Context, d Deps, _ viewTestConfig, _ string, _, _ io.Writer) (selected, int, bool) {
			if su.onSelect != nil {
				su.onSelect()
			}
			s := auth.Session{Login: listLogin, Access: ports.NewSecret(sentinelAccess)}
			if su.session != nil {
				s = *su.session
			}
			return selected{Session: s, Set: selectAllOf(t, snaps)}, ExitSuccess, true
		}
	} else {
		pinTerm(t, "")
		pr, pw := io.Pipe()
		r.viewPipe = pw
		t.Cleanup(func() { pw.Close(); pr.Close() })
		var startOnce sync.Once
		cfg.view = viewTestConfig{
			sized: true, width: 80, height: 24,
			filter: func(m tea.Model, msg tea.Msg) tea.Msg {
				if pm, ok := msg.(probeMsg); ok {
					pm.reply <- stateOf(m.(*selectModel))
					return nil
				}
				return msg
			},
			started: func(p *tea.Program) {
				r.prog.Store(p)
				startOnce.Do(func() { close(r.started) })
			},
			// The view reads this private reader, never Terminal.In (plan §9.1 point 1).
			input: func(io.Reader) io.Reader {
				if su.viewIn != nil {
					return su.viewIn(pr)
				}
				return pr
			},
		}
	}
	if su.batch != nil {
		cfg.batch = func(bctx context.Context, _, _ io.Writer, c plan.Confirmed, bc batchConfig) int {
			reads, _, _ := r.in.stats()
			call := batchCall{ctx: bctx, conf: c, cfg: bc, discards: r.log.discards(), readsSeen: reads}
			r.mu.Lock()
			r.calls = append(r.calls, call)
			r.mu.Unlock()
			return su.batch(call)
		}
	}

	if su.prep != nil {
		su.prep(r)
	}
	cmds := defaultCommands(deps)
	for i := range cmds {
		if cmds[i].name == "visibility" {
			cmds[i] = visibilityCommand(deps, cfg)
		}
	}
	go func() {
		defer close(r.done)
		r.code = run(ctx, []string{"visibility"}, r.log, r.errw, cmds)
	}()
	go func() { // watchdog: never cancels the run context
		select {
		case <-r.done:
		case <-time.After(3 * watchdogDeadline):
			r.timedOut.Store(true)
			if p := r.prog.Load(); p != nil {
				p.Kill()
			}
			r.in.close()
		}
	}()
	t.Cleanup(func() {
		select {
		case <-r.done:
		default:
			if p := r.prog.Load(); p != nil {
				p.Kill()
			}
			r.in.close()
			select {
			case <-r.done:
			case <-time.After(5 * time.Second):
			}
		}
		r.in.close()
		waitNoReaderGoroutine(t)
	})
	return r
}

// selectAllOf is the set the selection step hands off when every listed
// repository is selected, in display order.
func selectAllOf(t *testing.T, snaps []model.RepoSnapshot) selection.Set {
	t.Helper()
	sel, err := selection.New(snaps)
	if err != nil {
		t.Fatalf("selection: %v", err)
	}
	for range snaps {
		sel.Toggle()
		sel.Move(1)
	}
	set, ok := sel.Continue()
	if !ok {
		t.Fatal("nothing selected")
	}
	return set
}

// displayed waits until the real view is on screen.
func (r *visRun) displayed() {
	r.t.Helper()
	select {
	case <-r.started:
	case <-r.done:
		r.t.Fatalf("the command ended (exit %d) before the view started; stderr:\n%s", r.code, r.errw)
	case <-time.After(watchdogDeadline):
		r.t.Fatal("the view never started")
	}
	deadline := time.Now().Add(watchdogDeadline)
	for !bytes.Contains(r.view.bytes(), []byte(altScreenOn)) {
		if time.Now().After(deadline) {
			r.t.Fatal("the first frame was never written")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// send sends keys to the real view.
func (r *visRun) send(msgs ...tea.Msg) {
	r.t.Helper()
	p := r.prog.Load()
	if p == nil {
		r.t.Fatal("send: the view has not started")
	}
	for _, m := range msgs {
		p.Send(m)
	}
}

// waitOut waits until standard output holds s (polling; works on the real
// clock and inside a synctest bubble).
func (r *visRun) waitOut(s string) {
	r.t.Helper()
	deadline := time.Now().Add(3 * watchdogDeadline)
	for !strings.Contains(r.log.text(), s) {
		select {
		case <-r.done:
			if strings.Contains(r.log.text(), s) {
				return
			}
			r.t.Fatalf("the command ended (exit %d) before %q was written; stdout:\n%s\nstderr:\n%s", r.code, s, r.log.text(), r.errw)
		default:
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("%q was never written; stdout:\n%s", s, r.log.text())
		}
		time.Sleep(time.Millisecond)
	}
}

// waitPrompt waits for the n-th write of a prompt text (the prompts repeat on
// a re-ask).
func (r *visRun) waitPrompts(prompt string, n int) {
	r.t.Helper()
	deadline := time.Now().Add(3 * watchdogDeadline)
	for strings.Count(r.log.text(), prompt) < n {
		if time.Now().After(deadline) {
			r.t.Fatalf("the prompt %q was written %d times, want %d", prompt, strings.Count(r.log.text(), prompt), n)
		}
		select {
		case <-r.done:
			if strings.Count(r.log.text(), prompt) >= n {
				return
			}
			r.t.Fatalf("the command ended (exit %d) before the prompt was written %d times; stdout:\n%s", r.code, n, r.log.text())
		default:
		}
		time.Sleep(time.Millisecond)
	}
}

// pick drives the real view: Space on the first n entries (display order),
// then Enter.
func (r *visRun) pick(n int) {
	r.t.Helper()
	r.displayed()
	for i := 0; i < n; i++ {
		r.send(keySpace, keyDown)
	}
	r.send(keyEnter)
}

// visResult is a finished run.
type visResult struct {
	code           int
	stdout, stderr string
	discards       int
}

// wait waits for the command and checks the rules of every run: no sentinel
// credential (raw or encoded) and no raw control, format or separator rune in
// standard output or standard error, and the view stream (the real view's own
// output, a separate stream) is not mixed into them.
func (r *visRun) wait() visResult {
	r.t.Helper()
	select {
	case <-r.done:
	case <-time.After(4 * watchdogDeadline):
		r.t.Fatal("the command did not return")
	}
	if r.timedOut.Load() {
		r.t.Fatal("the command did not end within the watchdog deadline")
	}
	res := visResult{code: r.code, stdout: r.log.text(), stderr: r.errw.String(), discards: r.log.discards()}
	all := res.stdout + res.stderr
	for _, s := range append([]string{"SENTINEL", sentinelAccess, sentinelRefresh}, accessSentinels...) {
		for _, form := range []string{s, base64.StdEncoding.EncodeToString([]byte(s))} {
			if strings.Contains(all, form) {
				r.t.Fatalf("output leaks a sentinel (%q form)", form[:min(len(form), 12)])
			}
		}
	}
	assertNoRawControl(r.t, all)
	assertNoHidden(r.t, "stdout", res.stdout)
	assertNoHidden(r.t, "stderr", res.stderr)
	return res
}

// guardCalls is the gateway log of the guard and the listing: GET /user, then
// the listing pages.
func (r *visRun) assertOnlyGuardAndListing() {
	r.t.Helper()
	for _, c := range r.gw.Calls {
		switch c.Method {
		case testfakes.MethodGetUser, testfakes.MethodListOwned:
		default:
			r.t.Fatalf("unexpected gateway request %s", c.Method)
		}
	}
}

// noRepositoryRequest fails if the repository gateway was called at all.
func (r *visRun) noRepositoryRequest() {
	r.t.Helper()
	if n := len(r.repos.Calls); n != 0 {
		r.t.Fatalf("%d repository requests, want none", n)
	}
}

// batchCalls is the recorded batch seam calls.
func (r *visRun) batchCalls() []batchCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]batchCall(nil), r.calls...)
}

// scriptOK scripts, for each snapshot in order, a revalidation read that matches
// the listing and an accepted change to target.
func scriptOK(rg *testfakes.Repository, target plan.Visibility, snaps ...model.RepoSnapshot) {
	for _, s := range snaps {
		cur := strings.ToLower(s.Visibility)
		rg.Reads = append(rg.Reads, testfakes.RepoReply{State: stateFor(s, cur)})
		rg.Changes = append(rg.Changes, testfakes.VisibilityReply{Change: ports.VisibilityChange{
			Status: 200, State: stateFor(s, target.String())}})
	}
}

// stateFor is the REST state of s with visibility vis and a consistent "private".
func stateFor(s model.RepoSnapshot, vis string) ports.RepoState {
	return ports.RepoState{ID: s.ID, Owner: s.Owner, Name: s.Name, Visibility: vis,
		IsFork: ports.FlagOf(s.IsFork), IsArchived: ports.FlagOf(s.IsArchived), Private: ports.FlagOf(vis == "private")}
}

// eligibleItems are the names of the confirmed repositories that will change
// (the confirmed set also holds the skipped ones, with their reason).
func eligibleItems(c plan.Confirmed) []string {
	var out []string
	for _, it := range c.Items() {
		if it.Eligible() {
			out = append(out, it.Repo.Name)
		}
	}
	return out
}
