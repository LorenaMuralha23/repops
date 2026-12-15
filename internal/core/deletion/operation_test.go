package deletion_test

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/deletion"
	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// dotI is the capital I with a dot above (U+0130). strings.ToLower turns it into
// "i", so "PUBLIC" and "PRIVATE" spelled with it would pass a Unicode
// case-insensitive comparison; spec S-13 is ASCII only (QA-U3-1). Built from the
// code point so the source holds no such character.
var dotI = string(rune(0x130))

func TestKindIsTheConfirmedDeletion(t *testing.T) {
	for _, op := range []plan.Operation{plan.Delete(), plan.DeleteWithCopy("dest")} {
		if got := deletion.New(&testfakes.Repository{}, op).Kind(); got != op {
			t.Errorf("Kind() = %v, want %v", got, op)
		}
	}
	// Anything else, the unset operation and a visibility change included, gives
	// the unset one: a deletion is never built from an empty or unset choice.
	for name, op := range map[string]plan.Operation{
		"zero":                {},
		"copy without folder": plan.DeleteWithCopy(""),
		"visibility public":   plan.ChangeVisibility(plan.Public),
		"visibility private":  plan.ChangeVisibility(plan.Private),
	} {
		if k := deletion.New(&testfakes.Repository{}, op).Kind(); k != (plan.Operation{}) || k.Kind() != plan.KindUnset {
			t.Errorf("%s: Kind() = %v, want the unset operation", name, k)
		}
	}
}

// Execute refuses an operation that is unset or differs from the confirmed one,
// before any request (UC-06 S-1).
func TestExecuteRefusesAMismatchedOperationWithoutARequest(t *testing.T) {
	for name, op := range map[string]func(*testfakes.Repository) exec.Operation{
		"unset": func(g *testfakes.Repository) exec.Operation { return deletion.New(g, plan.Operation{}) },
		"a visibility change": func(g *testfakes.Repository) exec.Operation {
			return deletion.New(g, plan.ChangeVisibility(plan.Public))
		},
		"a copy for a deletion": func(g *testfakes.Repository) exec.Operation { return deletion.New(g, plan.DeleteWithCopy("dest")) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, snap(1))
			e.ok(snap(1))
			e.op = op(e.rg)
			report := e.run(context.Background())
			if !report.InternalError || len(e.rg.Calls) != 0 || len(e.gw.Calls) != 0 {
				t.Fatalf("internal error %v, repository requests %d, probes %d", report.InternalError, len(e.rg.Calls), len(e.gw.Calls))
			}
			check(t, report.Entries[0], want{outcome: status.NotExecuted, reason: exec.ReasonInternalError})
		})
	}
}

// The gateway's errors reach the executor exactly as they came: the executor
// classifies them, and an interrupt must stay context.Canceled itself.
func TestErrorsAreReturnedUnwrapped(t *testing.T) {
	r := snap(7)
	errs := []error{context.Canceled, context.DeadlineExceeded, ports.ErrRejected, &ports.NetworkError{NotSent: true},
		&ports.UnexpectedError{Status: 422}, &ports.UnexpectedError{Status: 301}, &ports.ForbiddenError{},
		&ports.RateLimitError{}, errors.New("other")}
	for _, sent := range errs {
		g := &testfakes.Repository{
			Reads:     []testfakes.RepoReply{{Err: sent}, {Err: sent}},
			ReadsByID: []testfakes.RepoReply{{Err: sent}},
			Deletions: []testfakes.DeletionReply{{Err: sent}},
		}
		o := deletion.New(g, plan.Delete())
		if _, err := o.Read(context.Background(), ports.NewSecret("t"), r); err != sent { //nolint:errorlint // identity is the point
			t.Errorf("Read: %#v, want the same error %#v", err, sent)
		}
		if _, err := o.Change(context.Background(), ports.NewSecret("t"), r); err != sent { //nolint:errorlint
			t.Errorf("Change: %#v, want the same error %#v", err, sent)
		}
		if _, err := o.CheckState(context.Background(), ports.NewSecret("t"), r); err != sent { //nolint:errorlint
			t.Errorf("CheckState (identifier read): %#v, want the same error %#v", err, sent)
		}
		// The name read after a 404 by identifier returns its error as it came too.
		g = &testfakes.Repository{
			ReadsByID: []testfakes.RepoReply{{Err: httpError(404, "Not Found")}},
			Reads:     []testfakes.RepoReply{{Err: sent}},
		}
		if _, err := deletion.New(g, plan.Delete()).CheckState(context.Background(), ports.NewSecret("t"), r); err != sent { //nolint:errorlint
			t.Errorf("CheckState (name read): %#v, want the same error %#v", err, sent)
		}
	}
	// An error never carries a success.
	g := &testfakes.Repository{
		Reads:     []testfakes.RepoReply{{State: stateOf(r), Err: context.Canceled}},
		Deletions: []testfakes.DeletionReply{{Deletion: ports.RepositoryDeletion{Status: 204}, Err: context.Canceled}},
		ReadsByID: []testfakes.RepoReply{{State: stateOf(r), Err: context.Canceled}},
	}
	o := deletion.New(g, plan.Delete())
	if st, err := o.Change(context.Background(), ports.NewSecret("t"), r); err == nil || st != 0 {
		t.Errorf("Change with an error answered %v, %v", st, err)
	}
	if s, err := o.Read(context.Background(), ports.NewSecret("t"), r); err == nil || s != (ports.RepoState{}) {
		t.Errorf("Read with an error answered %+v, %v", s, err)
	}
	if res, err := o.CheckState(context.Background(), ports.NewSecret("t"), r); err == nil || res != (exec.StateResult{}) {
		t.Errorf("CheckState with an error answered %+v, %v", res, err)
	}
}

func TestReadOfACancelledContextIsContextCanceled(t *testing.T) { // QA-V93
	g := &testfakes.Repository{Reads: []testfakes.RepoReply{{State: stateOf(snap(1))}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := deletion.New(g, plan.Delete()).Read(ctx, ports.NewSecret("t"), snap(1))
	if err != context.Canceled { //nolint:errorlint // never wrapped
		t.Fatalf("error = %#v, want context.Canceled itself", err)
	}
	if len(g.Calls) != 0 {
		t.Fatal("a request was recorded with a cancelled context")
	}
}

// The requests are built from the confirmed snapshot and the token alone.
func TestRequestsCarryTheSnapshotAndTheToken(t *testing.T) {
	r := model.RepoSnapshot{ID: 5, Owner: "Own-er", Name: "na.me_1", Visibility: "PRIVATE"}
	g := &testfakes.Repository{
		Reads:     []testfakes.RepoReply{{}, {}},
		ReadsByID: []testfakes.RepoReply{{Err: httpError(404, "Not Found")}},
		Deletions: []testfakes.DeletionReply{{}},
	}
	o := deletion.New(g, plan.Delete())
	secret := ports.NewSecret("the-token")
	_, _ = o.Read(context.Background(), secret, r)
	_, _ = o.Change(context.Background(), secret, r)
	_, _ = o.CheckState(context.Background(), secret, r)
	wantMethods := []string{testfakes.MethodGetRepository, testfakes.MethodDeleteRepository,
		testfakes.MethodGetRepositoryByID, testfakes.MethodGetRepository}
	if len(g.Calls) != len(wantMethods) {
		t.Fatalf("%d requests, want %d: Read 1, Change 1, CheckState 2", len(g.Calls), len(wantMethods))
	}
	for i, method := range wantMethods {
		c := g.Calls[i]
		wantOwner, wantName, wantID := "Own-er", "na.me_1", int64(0)
		if method == testfakes.MethodGetRepositoryByID {
			wantOwner, wantName, wantID = "", "", 5
		}
		if c.Method != method || c.Owner != wantOwner || c.Name != wantName || c.ID != wantID || c.Secret.Reveal() != "the-token" {
			t.Errorf("request %d = %+v, want %s on %q/%q id %d", i, c, method, wantOwner, wantName, wantID)
		}
	}
}

func TestChangeAcceptsOnlyA204(t *testing.T) { // S-14, AC-18
	r := snap(7)
	for code := range 700 {
		g := &testfakes.Repository{Deletions: []testfakes.DeletionReply{{Deletion: ports.RepositoryDeletion{Status: code}}}}
		got, err := deletion.New(g, plan.Delete()).Change(context.Background(), ports.NewSecret("t"), r)
		if err != nil {
			t.Fatalf("status %d: error %v: a 2xx is an answer, not an error", code, err)
		}
		if code == 204 && got != exec.ChangeAccepted || code != 204 && got != 0 {
			t.Fatalf("status %d answered %v", code, got)
		}
	}
}

// readReply is one scripted read of the state check.
type readReply struct {
	state ports.RepoState
	err   error
}

// byName is a read of the confirmed name.
type byName = readReply

func TestCheckStateIsOptionD(t *testing.T) { // spec §4.11, AC-19 (i)..(xiv)
	r := snap(7)
	rate := &ports.RateLimitError{}
	sso := &ports.ForbiddenError{SSO: true}
	notSent := &ports.NetworkError{NotSent: true}
	named := func(id int64, name string) ports.RepoState {
		s := stateOf(r)
		s.ID, s.Name = id, name
		return s
	}
	notFound := httpError(404, "Not Found")
	timeout := &ports.NetworkError{Step: ports.StepRepositoryRead, Timeout: true}
	applied := exec.StateResult{State: exec.StateApplied, EvidenceID: 7}
	notApplied := exec.StateResult{State: exec.StateNotApplied, EvidenceID: 7}
	none := exec.StateResult{}

	cases := []struct {
		name   string
		first  readReply
		second *byName // nil: the name read must not be made
		want   exec.StateResult
		err    error // the exact error the state check must return, if any
	}{
		{"(i) 404 then 404", readReply{err: notFound}, &byName{err: httpError(404, "")}, applied, nil},
		{"(ii) 404 then 200", readReply{err: notFound}, &byName{state: stateOf(r)}, none, nil},
		{"(ii) 404 then 200 with another id", readReply{err: notFound}, &byName{state: named(8, "repo-7")}, none, nil},
		{"(iii) 404 then 301", readReply{err: notFound}, &byName{err: httpError(301, "Moved")}, none, httpError(301, "Moved")},
		{"(iv) 404 then 500", readReply{err: notFound}, &byName{err: httpError(500, "")}, none, httpError(500, "")},
		{"(v) 404 then 401", readReply{err: notFound}, &byName{err: ports.ErrRejected}, none, ports.ErrRejected},
		{"404 then a timeout", readReply{err: notFound}, &byName{err: timeout}, none, timeout},
		{"404 then an unreadable body", readReply{err: notFound}, &byName{err: httpError(200, "malformed response body")}, none,
			httpError(200, "malformed response body")},
		{"404 then 204", readReply{err: notFound}, &byName{err: httpError(204, "")}, none, httpError(204, "")},
		{"(vi) 200, same id and name", readReply{state: named(7, "repo-7")}, nil, notApplied, nil},
		{"(vii) 200, same id, another name", readReply{state: named(7, "renamed")}, nil, notApplied, nil},
		{"(vii) 200, same id, empty name", readReply{state: named(7, "")}, nil, notApplied, nil},
		{"(viii) 200 with another id", readReply{state: named(8, "repo-7")}, nil, exec.StateResult{EvidenceID: 8}, nil},
		{"(viii) 200 with no id", readReply{state: named(0, "repo-7")}, nil, none, nil},
		{"(ix) an unreadable body", readReply{err: httpError(200, "malformed response body")}, nil, none, httpError(200, "malformed response body")},
		{"a 204 by identifier is never a 404", readReply{err: httpError(204, "")}, nil, none, httpError(204, "")},
		{"a 403 by identifier", readReply{err: httpError(403, "")}, nil, none, httpError(403, "")},
		{"(x) 301", readReply{err: httpError(301, "Moved")}, nil, none, httpError(301, "Moved")},
		{"(xi) 500", readReply{err: httpError(500, "")}, nil, none, httpError(500, "")},
		{"(xii) a timeout", readReply{err: timeout}, nil, none, timeout},
		{"(xii) a deadline", readReply{err: context.DeadlineExceeded}, nil, none, context.DeadlineExceeded},
		{"a network error that was not sent", readReply{err: notSent}, nil, none, notSent},
		{"(xiii) 401", readReply{err: ports.ErrRejected}, nil, none, ports.ErrRejected},
		{"(xiv) a rate limit", readReply{err: rate}, nil, none, rate},
		{"an SSO 403", readReply{err: sso}, nil, none, sso},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := &testfakes.Repository{ReadsByID: []testfakes.RepoReply{{State: c.first.state, Err: c.first.err}}}
			if c.second != nil {
				g.Reads = []testfakes.RepoReply{{State: c.second.state, Err: c.second.err}}
			}
			got, err := deletion.New(g, plan.Delete()).CheckState(context.Background(), ports.NewSecret("t"), r)
			if !sameError(err, c.err) {
				t.Fatalf("error %#v, want %#v", err, c.err)
			}
			if got != c.want {
				t.Fatalf("result %+v, want %+v", got, c.want)
			}
			wantCalls := []string{"GET #7"}
			if c.second != nil {
				wantCalls = append(wantCalls, "GET octo/repo-7")
			}
			e := &env{rg: g}
			if got := e.requests(); !slices.Equal(got, wantCalls) {
				t.Fatalf("requests %v, want %v: the name read only after a 404 by identifier, at most two reads", got, wantCalls)
			}
		})
	}
}

// sameError compares what a gateway error is, not where it is stored.
func sameError(got, want error) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	var ug, uw *ports.UnexpectedError
	if errors.As(got, &ug) && errors.As(want, &uw) {
		return ug.Status == uw.Status
	}
	return errors.Is(got, want) || got == want //nolint:errorlint // pointer identity of the scripted error
}

// A state check for an identifier that cannot be queried is undetermined and
// never "applied" or "not applied": id <= 0 is reachable only by a programming
// error (plan §4.2).
func TestCheckStateWithoutAnIdentifierIsUnknown(t *testing.T) {
	for _, id := range []int64{0, -1} {
		r := snap(7)
		r.ID = id
		g := &testfakes.Repository{ReadsByID: []testfakes.RepoReply{{State: stateOf(r)}}, Reads: []testfakes.RepoReply{{Err: httpError(404, "")}}}
		got, err := deletion.New(g, plan.Delete()).CheckState(context.Background(), ports.NewSecret("t"), r)
		if got.State != 0 {
			t.Errorf("id %d: state %v, want undetermined", id, got.State)
		}
		if err == nil {
			t.Errorf("id %d: no error from the refused identifier read", id)
		}
		if len(g.Calls) != 0 {
			t.Errorf("id %d: %d requests, want none", id, len(g.Calls))
		}
	}
	// A gateway that answers 200 with a zero identifier for a zero identifier
	// still proves nothing.
	g := zeroGateway{}
	r := snap(7)
	r.ID = 0
	got, err := deletion.New(g, plan.Delete()).CheckState(context.Background(), ports.NewSecret("t"), r)
	if err != nil || got.State != 0 {
		t.Errorf("a 200 with no identifier: %+v, %v; want undetermined", got, err)
	}
}

// zeroGateway answers every read by identifier with a 200 that has no usable
// identifier.
type zeroGateway struct{ ports.RepositoryGateway }

func (zeroGateway) GetRepositoryByID(context.Context, ports.Secret, int64) (ports.RepoState, error) {
	return ports.RepoState{}, nil
}

// Read hands the executor the gateway's state, with the visibility emptied when
// it is not a valid one and nothing else changed (S-13). The same table as
// core/visibility's, duplicated (plan A-4).
func TestReadBlanksOnlyAnInvalidVisibility(t *testing.T) {
	r := snap(7)
	cases := []struct {
		name    string
		vis     string
		private ports.Flag
		want    string // the visibility Read returns
	}{
		{"private", "private", ports.FlagTrue, "private"},
		{"public", "public", ports.FlagFalse, "public"},
		{"upper case is kept as read", "PRIVATE", ports.FlagTrue, "PRIVATE"},
		{"mixed case", "Public", ports.FlagFalse, "Public"},
		{"private absent", "private", ports.FlagAbsent, "private"},
		{"public, private absent", "pUbLiC", ports.FlagAbsent, "pUbLiC"},
		{"internal", "internal", ports.FlagTrue, ""},
		{"internal, private absent", "internal", ports.FlagAbsent, ""},
		{"INTERNAL", "INTERNAL", ports.FlagTrue, ""},
		{"empty, private true", "", ports.FlagTrue, ""},
		{"empty, private false", "", ports.FlagFalse, ""},
		{"empty, private absent", "", ports.FlagAbsent, ""},
		{"padded", "private ", ports.FlagTrue, ""},
		{"another letter", "privat\u00e9", ports.FlagTrue, ""},
		{"dotless i", "publ\u0131c", ports.FlagFalse, ""},
		{"private, private says public", "private", ports.FlagFalse, ""},
		{"PRIVATE, private says public", "PRIVATE", ports.FlagFalse, ""},
		{"public, private says private", "public", ports.FlagTrue, ""},
		{"PUBLIC, private says private", "PUBLIC", ports.FlagTrue, ""},
		{"dotted capital I (private)", "PR" + dotI + "VATE", ports.FlagTrue, ""},
		{"dotted capital I (public)", "PUBL" + dotI + "C", ports.FlagFalse, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := stateOf(r)
			state.Visibility, state.Private = c.vis, c.private
			state.IsFork, state.IsArchived = ports.FlagTrue, ports.FlagTrue
			g := &testfakes.Repository{Reads: []testfakes.RepoReply{{State: state}}}
			got, err := deletion.New(g, plan.Delete()).Read(context.Background(), ports.NewSecret("t"), r)
			wantState := state
			wantState.Visibility = c.want
			if err != nil || got != wantState {
				t.Fatalf("state %+v, error %v; want %+v", got, err, wantState)
			}
		})
	}
}

// importAllowed is the allow-list of ADR-0002 item 1 as amended for this package
// (as core/visibility): the four repository packages the package is built on, and
// the standard library without the operating system and the network. Anything
// else, a third-party module or another package of this repository, is refused.
func importAllowed(path string) bool {
	const module = "github.com/LorenaMuralha23/repops/internal/core/"
	switch path {
	case module + "exec", module + "plan", module + "ports", module + "model":
		return true
	}
	first, _, _ := strings.Cut(path, "/")
	if strings.Contains(first, ".") { // a module path, not the standard library
		return false
	}
	return path != "os" && !strings.HasPrefix(path, "os/") && !strings.HasPrefix(path, "net")
}

func TestImportAllowListRefusesWhatItShould(t *testing.T) {
	const module = "github.com/LorenaMuralha23/repops/"
	for path, want := range map[string]bool{
		module + "internal/core/exec": true, module + "internal/core/plan": true, module + "internal/core/ports": true,
		module + "internal/core/model": true, "context": true, "strings": true, "errors": true, "time": true,
		module + "internal/core/auth": false, module + "internal/core/status": false, module + "internal/core/text": false,
		module + "internal/core/listing": false, module + "internal/core/visibility": false, module + "internal/cli": false,
		module + "internal/adapters/github": false, module + "internal/testfakes": false,
		"charm.land/bubbletea/v2": false, "golang.org/x/sys": false,
		"os": false, "os/exec": false, "net": false, "net/http": false,
	} {
		if got := importAllowed(path); got != want {
			t.Errorf("importAllowed(%q) = %v, want %v", path, got, want)
		}
	}
}

// The package starts no goroutine and no timer callback (ADR-0002 item 6) and
// imports only what importAllowed lists (ADR-0002 item 1).
func TestPackageHasNoGoroutinesAndNoForbiddenImports(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	files := 0
	for _, f := range entries {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		files++
		parsed, err := parser.ParseFile(token.NewFileSet(), f.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			if path := strings.Trim(imp.Path.Value, `"`); !importAllowed(path) {
				t.Errorf("%s imports %s, which is not on the allow-list", f.Name(), path)
			}
		}
		full, err := parser.ParseFile(token.NewFileSet(), f.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(full, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GoStmt:
				t.Errorf("%s starts a goroutine", f.Name())
			case *ast.SelectorExpr:
				if n.Sel.Name == "AfterFunc" {
					t.Errorf("%s uses AfterFunc, which runs a callback on its own goroutine", f.Name())
				}
			}
			return true
		})
	}
	if files == 0 {
		t.Fatal("no production file was found")
	}
}
