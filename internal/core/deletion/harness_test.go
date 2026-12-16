package deletion_test

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/deletion"
	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

const accessToken = "deletion-access-token"

// snap is a listed repository, private and not a fork.
func snap(id int64) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Owner: "octo", Name: "repo-" + strconv.FormatInt(id, 10), Visibility: "PRIVATE"}
}

// stateOf is the repository as the REST API shows it, with a consistent "private".
func stateOf(r model.RepoSnapshot) ports.RepoState {
	vis := strings.ToLower(r.Visibility)
	return ports.RepoState{ID: r.ID, Owner: r.Owner, Name: r.Name, Visibility: vis,
		IsFork: ports.FlagOf(r.IsFork), IsArchived: ports.FlagOf(r.IsArchived), Private: ports.FlagOf(vis == "private")}
}

func safe(s string) text.SafeText { return text.Sanitize(s) }

func httpError(code int, message string) error {
	return &ports.UnexpectedError{Status: code, Detail: safe(message)}
}

func forbidden(message string) error { return &ports.ForbiddenError{Detail: safe(message)} }

func userReply(scopes ...string) testfakes.UserReply {
	return testfakes.UserReply{User: ports.User{Login: "octo", Scopes: scopes}}
}

// quiet is an exec.Observer that records nothing.
type quiet struct{}

func (quiet) Starting(int, int, model.RepoSnapshot) error { return nil }
func (quiet) ChangeInFlight(bool)                         {}
func (quiet) OutputFailed() bool                          { return false }
func (quiet) Recorded(int)                                {}

// env is one execution of the real deletion operation over the scripted
// repository gateway, through the real exec.Execute.
type env struct {
	t     *testing.T
	repos []model.RepoSnapshot
	rg    *testfakes.Repository
	gw    *testfakes.Gateway
	store *testfakes.Store
	op    exec.Operation
	// withCopy runs the same scripts with the delete-with-copy kind (UC-05 slice 2
	// carry-forward, AC-18 and AC-19 with a copy): every repository gets a
	// verified copy and a matching reference check, and every read script is
	// given twice (the first and the final revalidation).
	withCopy bool
	cp       *execfake.Copier
}

// copyFolder is the destination of the copy kind.
const copyFolder = "/backups"

func newEnv(t *testing.T, repos ...model.RepoSnapshot) *env { return newEnvKind(t, false, repos...) }

// newEnvKind is newEnv for the delete kind (withCopy false) or the delete-with-copy kind.
func newEnvKind(t *testing.T, withCopy bool, repos ...model.RepoSnapshot) *env {
	t.Helper()
	e := &env{t: t, repos: repos, rg: &testfakes.Repository{}, gw: &testfakes.Gateway{}, store: testfakes.NewStore(), withCopy: withCopy}
	e.store.Put(testfakes.StoreAccount, ports.Credential{Login: "octo", Access: ports.NewSecret(accessToken)})
	e.op = deletion.New(e.rg, plan.Delete())
	if withCopy {
		e.op = deletion.New(e.rg, plan.DeleteWithCopy(copyFolder))
		e.cp = &execfake.Copier{Copies: map[int64][]execfake.CopyReply{}, Refs: map[int64][]ports.RefResult{}}
		for _, r := range repos {
			e.cp.Copies[r.ID] = []execfake.CopyReply{{Result: ports.CopyResult{Status: ports.CopyVerified, CopyPath: copyFolder + "/" + r.Name}}}
			e.cp.Refs[r.ID] = []ports.RefResult{{Status: ports.RefsMatch}}
		}
	}
	return e
}

// confirmed is the operation the preview is built for: the kind of the run, whatever
// operation a test then hands to the executor.
func (e *env) confirmed() plan.Operation {
	if e.withCopy {
		return plan.DeleteWithCopy(copyFolder)
	}
	return plan.Delete()
}

// copiedOnce fails the test unless, in the copy kind, repository id was copied and
// its references checked exactly once (and in the delete kind, never).
func (e *env) copiedOnce(id int64) {
	e.t.Helper()
	want := 0
	if e.withCopy {
		want = 1
	}
	if e.cp == nil {
		if want != 0 {
			e.t.Fatal("no copier in the copy kind")
		}
		return
	}
	if c, r := e.cp.Count(execfake.MethodCopy, id), e.cp.Count(execfake.MethodCheckReferences, id); c != want || r != want {
		e.t.Errorf("repository %d: %d copies and %d reference checks, want %d each", id, c, r, want)
	}
}

// perRepo is the number of revalidation reads of a repository that runs to its deletion.
func (e *env) perRepo() int {
	if e.withCopy {
		return 2
	}
	return 1
}

// Scripts, appended in the order the executor will call them.
func (e *env) read(s ports.RepoState) {
	for range e.perRepo() {
		e.rg.Reads = append(e.rg.Reads, testfakes.RepoReply{State: s})
	}
}
func (e *env) readErr(err error) { e.rg.Reads = append(e.rg.Reads, testfakes.RepoReply{Err: err}) }
func (e *env) byID(s ports.RepoState) {
	e.rg.ReadsByID = append(e.rg.ReadsByID, testfakes.RepoReply{State: s})
}
func (e *env) byIDErr(err error) {
	e.rg.ReadsByID = append(e.rg.ReadsByID, testfakes.RepoReply{Err: err})
}
func (e *env) del(status int) {
	e.rg.Deletions = append(e.rg.Deletions, testfakes.DeletionReply{Deletion: ports.RepositoryDeletion{Status: status}})
}
func (e *env) delErr(err error) {
	e.rg.Deletions = append(e.rg.Deletions, testfakes.DeletionReply{Err: err})
}

// ok scripts a repository whose read matches and whose deletion is a 204.
func (e *env) ok(r model.RepoSnapshot) {
	e.read(stateOf(r))
	e.del(204)
}

func (e *env) confirm() plan.Confirmed {
	e.t.Helper()
	p := plan.NewPreview(e.confirmed(), e.repos)
	c, ok := p.Confirm(strconv.Itoa(p.EligibleCount()))
	if !ok {
		e.t.Fatal("the test preview was not confirmed")
	}
	return c
}

func (e *env) run(ctx context.Context) exec.Report {
	e.t.Helper()
	cfg := exec.Config{Operation: e.op, Gateway: e.gw, Store: e.store,
		Session:  auth.Session{Login: "octo", Access: ports.NewSecret(accessToken)},
		Observer: quiet{}}
	if e.cp != nil {
		cfg.Copier = e.cp
	}
	return exec.Execute(ctx, e.confirm(), cfg)
}

// requests is the log of the repository gateway: "GET octo/repo-1",
// "DELETE octo/repo-1" and "GET #1" for a read by identifier.
func (e *env) requests() []string {
	var out []string
	for _, c := range e.rg.Calls {
		switch c.Method {
		case testfakes.MethodGetRepository:
			out = append(out, fmt.Sprintf("GET %s/%s", c.Owner, c.Name))
		case testfakes.MethodGetRepositoryByID:
			out = append(out, fmt.Sprintf("GET #%d", c.ID))
		case testfakes.MethodDeleteRepository:
			out = append(out, fmt.Sprintf("DELETE %s/%s", c.Owner, c.Name))
		case testfakes.MethodSetVisibility:
			out = append(out, "PATCH")
		}
	}
	return out
}

func (e *env) count(method string) int { return e.rg.CallCount(method) }

// want is the expected entry of one repository.
type want struct {
	outcome status.Outcome
	reason  exec.Reason
	phrase  exec.Phrase
	text    string
}

var succeeded = want{outcome: status.Succeeded}

func check(t *testing.T, e exec.Entry, w want) {
	t.Helper()
	got := want{outcome: e.Outcome, reason: e.Reason, phrase: e.Detail.Phrase, text: e.Detail.Text.String()}
	if got != w {
		t.Errorf("repository %d: outcome %v, reason %q, phrase %q, text %q; want %v, %q, %q, %q",
			e.Repo.ID, got.outcome, got.reason, got.phrase, got.text, w.outcome, w.reason, w.phrase, w.text)
	}
}
