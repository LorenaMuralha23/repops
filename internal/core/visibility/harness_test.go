package visibility_test

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/core/visibility"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const accessToken = "visibility-access-token"

// snap is a listed repository with the given listing visibility ("PRIVATE").
func snap(id int64, vis string) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Owner: "octo", Name: "repo-" + strconv.FormatInt(id, 10), Visibility: vis}
}

// stateOf is a repository as the REST API shows it, with a consistent "private".
func stateOf(r model.RepoSnapshot, vis string) ports.RepoState {
	return ports.RepoState{ID: r.ID, Owner: r.Owner, Name: r.Name, Visibility: vis,
		IsFork: ports.FlagFalse, IsArchived: ports.FlagFalse, Private: ports.FlagOf(strings.EqualFold(vis, "private"))}
}

func safe(s string) text.SafeText { return text.Sanitize(s) }

func httpError(code int, message string) error {
	return &ports.UnexpectedError{Status: code, Detail: safe(message)}
}

func forbidden(message string) error { return &ports.ForbiddenError{Detail: safe(message)} }

func timeout() error { return &ports.NetworkError{Step: ports.StepVisibilityChange, Timeout: true} }

func userReply(scopes ...string) testfakes.UserReply {
	return testfakes.UserReply{User: ports.User{Login: "octo", Scopes: scopes}}
}

// quiet is an exec.Observer that records nothing.
type quiet struct{}

func (quiet) Starting(int, int, model.RepoSnapshot) error { return nil }
func (quiet) ChangeInFlight(bool)                         {}
func (quiet) OutputFailed() bool                          { return false }
func (quiet) Recorded(int)                                {}

// env is one execution of the real visibility operation over the scripted
// repository gateway, through the real exec.Execute.
type env struct {
	t      *testing.T
	target plan.Visibility
	repos  []model.RepoSnapshot
	rg     *testfakes.Repository
	gw     *testfakes.Gateway
	store  *testfakes.Store
	op     exec.Operation
}

func newEnv(t *testing.T, target plan.Visibility, repos ...model.RepoSnapshot) *env {
	t.Helper()
	e := &env{t: t, target: target, repos: repos, rg: &testfakes.Repository{}, gw: &testfakes.Gateway{},
		store: testfakes.NewStore()}
	e.store.Put(testfakes.StoreAccount, ports.Credential{Login: "octo", Access: ports.NewSecret(accessToken)})
	e.op = visibility.New(e.rg, target)
	return e
}

// Scripts, appended in the order the executor will call them: per repository,
// the revalidation read, the change request, and a state check if one follows.
func (e *env) read(s ports.RepoState) { e.rg.Reads = append(e.rg.Reads, testfakes.RepoReply{State: s}) }
func (e *env) readErr(err error)      { e.rg.Reads = append(e.rg.Reads, testfakes.RepoReply{Err: err}) }
func (e *env) change(c ports.VisibilityChange) {
	e.rg.Changes = append(e.rg.Changes, testfakes.VisibilityReply{Change: c})
}
func (e *env) changeErr(err error) {
	e.rg.Changes = append(e.rg.Changes, testfakes.VisibilityReply{Err: err})
}

// before is the revalidation read that matches the listed repository.
func (e *env) before(r model.RepoSnapshot) ports.RepoState {
	return stateOf(r, strings.ToLower(r.Visibility))
}

// after is the repository once the change is in effect.
func (e *env) after(r model.RepoSnapshot) ports.RepoState { return stateOf(r, e.target.String()) }

// accepted is the 200 that proves the change.
func (e *env) accepted(r model.RepoSnapshot) ports.VisibilityChange {
	return ports.VisibilityChange{Status: 200, State: e.after(r)}
}

// ok scripts a repository whose read matches and whose change succeeds.
func (e *env) ok(r model.RepoSnapshot) {
	e.read(e.before(r))
	e.change(e.accepted(r))
}

func (e *env) confirm() plan.Confirmed {
	e.t.Helper()
	p := plan.NewPreview(plan.ChangeVisibility(e.target), e.repos)
	answer := "y"
	if e.target == plan.Public {
		answer = strconv.Itoa(p.EligibleCount())
	}
	c, ok := p.Confirm(answer)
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
	return exec.Execute(ctx, e.confirm(), cfg)
}

// requests is the log of the repository gateway: "GET octo/repo-1" and
// "PATCH octo/repo-1 public".
func (e *env) requests() []string {
	var out []string
	for _, c := range e.rg.Calls {
		switch c.Method {
		case testfakes.MethodGetRepository:
			out = append(out, fmt.Sprintf("GET %s/%s", c.Owner, c.Name))
		case testfakes.MethodSetVisibility:
			out = append(out, fmt.Sprintf("PATCH %s/%s %s", c.Owner, c.Name, c.Visibility))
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
