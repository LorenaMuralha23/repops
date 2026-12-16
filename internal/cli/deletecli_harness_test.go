package cli

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

// CLI end-to-end harness for "repops delete" (UC-05 plan §9.1, slice 7). Every
// test enters through the dispatcher (run) with the production command table, in
// which the delete command is rebuilt with the test configuration. Fakes only at
// the ports (or the real copier on the local git server, deletereal_test.go). It
// follows visibilitycli_harness_test.go and reuses its run and result types.

// delSetup adapts one run. The zero value: the listing of fixture F5, a
// credential with "repo" and "delete_repo", the real selection view, a terminal
// whose discard clears the fake input like a real one, a fake copier and git
// check, the real runBatch.
type delSetup struct {
	ctx    context.Context
	snaps  []model.RepoSnapshot
	store  *testfakes.Store
	gw     *testfakes.Gateway
	repos  *testfakes.Repository
	scopes []string // scopes of the guard's GET /user; default "repo", "delete_repo"
	// repoGateway, if set, is Deps.Repositories instead of repos.
	repoGateway ports.RepositoryGateway
	copier      ports.LocalCopier // default: an execfake.Copier
	git         ports.GitCheck    // default: a testfakes.GitCheck

	// fake makes the test-only selection step return these snapshots, all selected,
	// with session (default: the credential of the store).
	fake    bool
	session *auth.Session

	noClear             bool
	noInTerm, noOutTerm bool
	noRepos             bool // Deps.Repositories is nil
	noCopier, noGit     bool
	goos                string

	// batch is the batch seam; nil means the real runBatch.
	batch func(call batchCall) int

	onSelect func()
	prep     func(r *visRun)
}

// startDelete runs "repops delete" through the dispatcher in the background.
func startDelete(t *testing.T, su delSetup) *visRun {
	t.Helper()
	snaps := su.snaps
	if snaps == nil {
		snaps = f5Listed()
	}
	store, gw := su.store, su.gw
	if store == nil || gw == nil {
		scopes := su.scopes
		if scopes == nil {
			scopes = []string{"repo", "delete_repo"}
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
	term.DiscardInput = func() {
		r.log.add("D")
		if !su.noClear {
			r.in.discard()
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
	deps.Copier, deps.Git = su.copier, su.git
	if deps.Copier == nil && !su.noCopier {
		deps.Copier = &execfake.Copier{}
	}
	if deps.Git == nil && !su.noGit {
		deps.Git = &testfakes.GitCheck{}
	}

	cfg := deleteTestConfig{}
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
			input: func(io.Reader) io.Reader { return pr },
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
		if cmds[i].name == "delete" {
			cmds[i] = deleteCommand(deps, cfg)
		}
	}
	go func() {
		defer close(r.done)
		r.code = run(ctx, []string{"delete"}, r.log, r.errw, cmds)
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

// f5Listed is the spec's fixture F5 (§7) as the listing returns it (owner =
// login): alpha (private), beta (public), gamma (private fork), delta (public,
// archived), epsilon (private), with distinct identifiers.
func f5Listed() []model.RepoSnapshot {
	out := f5Items()
	for i := range out {
		out[i].Owner = listLogin
	}
	return out
}

// delRepoState is the REST state of s for the revalidation reads.
func delRepoState(s model.RepoSnapshot) ports.RepoState {
	return stateFor(s, asciiLower(s.Visibility))
}

// scriptDeletes scripts, for each snapshot in order, a matching revalidation read
// (the first and, with a copy, the final one) and an accepted deletion.
func scriptDeletes(rg *testfakes.Repository, withCopy bool, snaps ...model.RepoSnapshot) {
	for _, s := range snaps {
		reads := 1
		if withCopy {
			reads = 2
		}
		for range reads {
			rg.Reads = append(rg.Reads, testfakes.RepoReply{State: delRepoState(s)})
		}
		rg.Deletions = append(rg.Deletions, testfakes.DeletionReply{Deletion: ports.RepositoryDeletion{Status: 204}})
	}
}

// delRequests is the repository gateway log: "GET name", "DELETE name".
func delRequests(rg *testfakes.Repository) []string {
	var out []string
	for _, c := range rg.Calls {
		switch c.Method {
		case testfakes.MethodGetRepository:
			out = append(out, "GET "+c.Name)
		case testfakes.MethodDeleteRepository:
			out = append(out, "DELETE "+c.Name)
		default:
			out = append(out, c.Method)
		}
	}
	return out
}

// gatewayMethods is the log of the GitHub gateway ("GET /user", the listing pages,
// and the upgrade's requests), by method name.
func gatewayMethods(gw *testfakes.Gateway) []string {
	var out []string
	for _, c := range gw.Calls {
		out = append(out, c.Method)
	}
	return out
}

// noRequestAfterTheListing fails if anything but the guard and the listing reached
// the GitHub gateway, if the repository gateway or the copier was touched, or if
// the store was written by the run itself (a completed upgrade is the caller's to
// allow, through allowSaves).
func (r *visRun) noRequestAfterTheListing(cp *execfake.Copier, allowSaves int) {
	r.t.Helper()
	r.assertOnlyGuardAndListing()
	r.noRepositoryRequest()
	if cp != nil && len(cp.Steps) != 0 {
		r.t.Fatalf("the copier ran %d steps", len(cp.Steps))
	}
	if r.store.SaveCalls != allowSaves {
		r.t.Fatalf("%d store writes, want %d", r.store.SaveCalls, allowSaves)
	}
}
