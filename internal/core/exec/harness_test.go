package exec_test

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
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

const accessToken = "exec-access-token"

const destination = "backups"

var (
	toPrivate = plan.ChangeVisibility(plan.Private)
	deletion  = plan.Delete()
	withCopy  = plan.DeleteWithCopy(destination)
)

// copyPath and tempFolder are the paths the fake copier reports.
func copyPath(id int64) string   { return "/backups/repo-" + strconv.FormatInt(id, 10) }
func tempFolder(id int64) string { return copyPath(id) + ".repops-incomplete" }

// verified is a copy that succeeds.
func verified(id int64) execfake.CopyReply {
	return execfake.CopyReply{Announce: tempFolder(id),
		Result: ports.CopyResult{Status: ports.CopyVerified, CopyPath: copyPath(id)}}
}

// repo is an eligible repository for both operations: public, no fork, not
// archived.
func repo(id int64) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Owner: "Owner", Name: "repo-" + strconv.FormatInt(id, 10), Visibility: "PUBLIC"}
}

// matching is the revalidation read that matches the snapshot, in REST casing.
func matching(r model.RepoSnapshot) ports.RepoState {
	return ports.RepoState{ID: r.ID, Owner: r.Owner, Name: r.Name, Visibility: strings.ToLower(r.Visibility),
		IsFork: ports.FlagOf(r.IsFork), IsArchived: ports.FlagOf(r.IsArchived)}
}

// harness is one execution with fakes and one ordered log of everything.
type harness struct {
	t     *testing.T
	op    plan.Operation
	repos []model.RepoSnapshot
	fake  *execfake.Operation
	gw    *testfakes.Gateway
	// copier is always supplied; only a deletion with copy may use it.
	copier *execfake.Copier
	log    []string
	// store holds the credential of the run, not near expiry.
	store *testfakes.Store
	// starting, recorded and inFlightHook, if set, run inside the observer;
	// outputFailed is what OutputFailed answers.
	starting     func(position int) error
	recorded     func(position int)
	inFlightHook func(inFlight bool)
	outputFailed bool
	// token is what the probes must use.
	token string

	// during, if set, runs inside every request, probes included (method
	// "probe", id 0).
	during func(ctx context.Context, method string, id int64)
}

// completeAnyway makes every step finish although the context is done, so that
// only the executor's own checks can stop the repository.
func (h *harness) completeAnyway() { h.fake.IgnoreContext, h.copier.IgnoreContext = true, true }

// newHarness builds a batch of the repositories 1..n whose reads match, whose
// copies are verified, whose references match and whose change requests
// succeed.
func newHarness(t *testing.T, op plan.Operation, n int) *harness {
	h := &harness{t: t, op: op, gw: &testfakes.Gateway{}, fake: &execfake.Operation{Op: op,
		Reads: map[int64][]execfake.ReadReply{}, Changes: map[int64][]execfake.ChangeReply{},
		States: map[int64][]execfake.StateReply{}},
		copier: &execfake.Copier{Copies: map[int64][]execfake.CopyReply{}, Refs: map[int64][]ports.RefResult{}}}
	h.token = accessToken
	h.store = testfakes.NewStore()
	h.store.Put(testfakes.StoreAccount, ports.Credential{Login: "Owner", Access: ports.NewSecret(accessToken)})
	for id := int64(1); id <= int64(n); id++ {
		r := repo(id)
		h.repos = append(h.repos, r)
		h.fake.Reads[id] = []execfake.ReadReply{{State: matching(r)}}
		if op.Kind() == plan.KindDeleteWithCopy {
			h.fake.Reads[id] = append(h.fake.Reads[id], execfake.ReadReply{State: matching(r)})
		}
		h.copier.Copies[id] = []execfake.CopyReply{verified(id)}
		h.copier.Refs[id] = []ports.RefResult{{Status: ports.RefsMatch}}
		h.fake.Changes[id] = []execfake.ChangeReply{{Status: exec.ChangeAccepted}}
	}
	h.fake.OnCall = func(ctx context.Context, method string, id int64) error {
		h.log = append(h.log, fmt.Sprintf("%s %d", method, id))
		if h.during != nil {
			h.during(ctx, method, id)
		}
		if h.fake.IgnoreContext {
			return nil
		}
		return ctx.Err()
	}
	h.copier.OnCall = func(ctx context.Context, method string, id int64) {
		h.log = append(h.log, fmt.Sprintf("%s %d", method, id))
		if h.during != nil {
			h.during(ctx, method, id)
		}
	}
	h.gw.OnCall = func(ctx context.Context, method string) error {
		name := "probe"
		if method != testfakes.MethodGetUser {
			name = method
		}
		h.log = append(h.log, name)
		if h.during != nil {
			h.during(ctx, name, 0)
		}
		if h.fake.IgnoreContext {
			return nil // the answer arrives despite an interrupt
		}
		return ctx.Err()
	}
	return h
}

func (h *harness) Starting(position, total int, r model.RepoSnapshot) error {
	h.log = append(h.log, fmt.Sprintf("starting %d of %d: %s/%s", position, total, r.Owner, r.Name))
	if h.starting != nil {
		return h.starting(position)
	}
	return nil
}
func (h *harness) ChangeInFlight(v bool) {
	h.log = append(h.log, fmt.Sprintf("in flight %v", v))
	if h.inFlightHook != nil {
		h.inFlightHook(v)
	}
}
func (h *harness) OutputFailed() bool { return h.outputFailed }
func (h *harness) Recorded(position int) {
	h.log = append(h.log, fmt.Sprintf("recorded %d", position))
	if h.recorded != nil {
		h.recorded(position)
	}
}

func (h *harness) config() exec.Config {
	return exec.Config{Operation: h.fake, Copier: h.copier, Gateway: h.gw, Store: h.store,
		Session: auth.Session{Login: "Owner", Access: ports.NewSecret(accessToken)}, Observer: h}
}

// confirm goes through the only constructor of the confirmed set.
func (h *harness) confirm() plan.Confirmed {
	h.t.Helper()
	p := plan.NewPreview(h.op, h.repos)
	answer := strconv.Itoa(p.EligibleCount())
	if h.op == toPrivate {
		answer = "y"
	}
	c, ok := p.Confirm(answer)
	if !ok {
		h.t.Fatal("the test preview was not confirmed")
	}
	return c
}

func (h *harness) run(ctx context.Context) exec.Report {
	h.t.Helper()
	return exec.Execute(ctx, h.confirm(), h.config())
}

// userReply is a probe answer with the given scopes.
func userReply(scopes ...string) testfakes.UserReply {
	return testfakes.UserReply{User: ports.User{Login: "Owner", Scopes: scopes}}
}

func safe(s string) text.SafeText { return text.Sanitize(s) }

func httpError(status int, message string) error {
	return &ports.UnexpectedError{Status: status, Detail: safe(message)}
}

func forbidden(message string) error { return &ports.ForbiddenError{Detail: safe(message)} }

func timeout() error { return &ports.NetworkError{Timeout: true} }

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

// counts checks the requests recorded for one repository.
func (h *harness) counts(id int64, reads, changes, states int) {
	h.t.Helper()
	got := [3]int{h.fake.Count(execfake.MethodRead, id), h.fake.Count(execfake.MethodChange, id),
		h.fake.Count(execfake.MethodCheckState, id)}
	if got != [3]int{reads, changes, states} {
		h.t.Errorf("repository %d: reads, changes, state checks = %v, want %v", id, got, [3]int{reads, changes, states})
	}
}

// probes checks the number of GET /user requests; the gateway gets no other.
func (h *harness) probes(n int) {
	h.t.Helper()
	if len(h.gw.Calls) != n || h.gw.CallCount(testfakes.MethodGetUser) != n {
		h.t.Errorf("gateway requests = %d, want %d probe(s)", len(h.gw.Calls), n)
	}
	for _, c := range h.gw.Calls {
		if c.Secret.Reveal() != h.token {
			h.t.Error("a probe did not use the token of the run")
		}
	}
}
