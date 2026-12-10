package visibility_test

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/visibility"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// dotI is the capital I with a dot above (U+0130). strings.ToLower turns it
// into "i", so "PUBLIC" and "PRIVATE" spelled with it would pass a Unicode
// case-insensitive comparison; spec S-7 is ASCII only (QA-U3-1). Built from the
// code point so the source holds no such character.
var dotI = string(rune(0x130))

func TestKindIsTheVisibilityChangeToTheTarget(t *testing.T) {
	for _, target := range []plan.Visibility{plan.Public, plan.Private} {
		if got := visibility.New(&testfakes.Repository{}, target).Kind(); got != plan.ChangeVisibility(target) {
			t.Errorf("Kind() for %v = %v", target, got)
		}
	}
	for _, bad := range []plan.Visibility{0, 3, -1} {
		if k := visibility.New(&testfakes.Repository{}, bad).Kind().Kind(); k != plan.KindUnset {
			t.Errorf("Kind() for the invalid target %v is %v, want unset", bad, k)
		}
	}
}

// Execute refuses an operation that is unset or differs from the confirmed
// one, before any request (UC-06 S-1).
func TestExecuteRefusesAMismatchedOperationWithoutARequest(t *testing.T) {
	for name, op := range map[string]func(*testfakes.Repository) exec.Operation{
		"unset target":     func(g *testfakes.Repository) exec.Operation { return visibility.New(g, 0) },
		"the other target": func(g *testfakes.Repository) exec.Operation { return visibility.New(g, plan.Private) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, plan.Public, snap(1, "PRIVATE"))
			e.ok(snap(1, "PRIVATE"))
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
// classifies them, and an interrupt must stay context.Canceled itself (AC-28).
func TestErrorsAreReturnedUnwrapped(t *testing.T) {
	r := snap(7, "PRIVATE")
	errs := []error{context.Canceled, context.DeadlineExceeded, ports.ErrRejected, &ports.NetworkError{NotSent: true},
		&ports.UnexpectedError{Status: 422}, &ports.ForbiddenError{}, &ports.RateLimitError{}, errors.New("other")}
	for _, sent := range errs {
		g := &testfakes.Repository{
			Reads:   []testfakes.RepoReply{{Err: sent}, {Err: sent}},
			Changes: []testfakes.VisibilityReply{{Err: sent}},
		}
		o := visibility.New(g, plan.Public)
		if _, err := o.Read(context.Background(), ports.NewSecret("t"), r); err != sent { //nolint:errorlint // identity is the point
			t.Errorf("Read: %#v, want the same error %#v", err, sent)
		}
		if _, err := o.Change(context.Background(), ports.NewSecret("t"), r); err != sent { //nolint:errorlint
			t.Errorf("Change: %#v, want the same error %#v", err, sent)
		}
		if _, err := o.CheckState(context.Background(), ports.NewSecret("t"), r); err != sent { //nolint:errorlint
			t.Errorf("CheckState: %#v, want the same error %#v", err, sent)
		}
	}
	// An error never carries a success: Change answers nothing, Read nothing.
	g := &testfakes.Repository{
		Reads:   []testfakes.RepoReply{{State: stateOf(r, "public"), Err: context.Canceled}},
		Changes: []testfakes.VisibilityReply{{Change: ports.VisibilityChange{Status: 200, State: stateOf(r, "public")}, Err: context.Canceled}},
	}
	o := visibility.New(g, plan.Public)
	if st, err := o.Change(context.Background(), ports.NewSecret("t"), r); err == nil || st != 0 {
		t.Errorf("Change with an error answered %v, %v", st, err)
	}
	if s, err := o.Read(context.Background(), ports.NewSecret("t"), r); err == nil || s != (ports.RepoState{}) {
		t.Errorf("Read with an error answered %+v, %v", s, err)
	}
}

func TestReadOfACancelledContextIsContextCanceled(t *testing.T) { // AC-28
	g := &testfakes.Repository{Reads: []testfakes.RepoReply{{State: stateOf(snap(1, "PRIVATE"), "private")}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := visibility.New(g, plan.Public).Read(ctx, ports.NewSecret("t"), snap(1, "PRIVATE"))
	if err != context.Canceled { //nolint:errorlint // never wrapped
		t.Fatalf("error = %#v, want context.Canceled itself", err)
	}
	if len(g.Calls) != 0 {
		t.Fatal("a request was recorded with a cancelled context")
	}
}

// The requests are built from the confirmed snapshot and the target alone.
func TestRequestsCarryTheSnapshotTheTokenAndTheTarget(t *testing.T) {
	r := model.RepoSnapshot{ID: 5, Owner: "Own-er", Name: "na.me_1", Visibility: "PRIVATE"}
	for _, target := range []plan.Visibility{plan.Public, plan.Private} {
		g := &testfakes.Repository{
			Reads:   []testfakes.RepoReply{{}, {}},
			Changes: []testfakes.VisibilityReply{{}},
		}
		o := visibility.New(g, target)
		secret := ports.NewSecret("the-token")
		_, _ = o.Read(context.Background(), secret, r)
		_, _ = o.Change(context.Background(), secret, r)
		_, _ = o.CheckState(context.Background(), secret, r)
		if len(g.Calls) != 3 {
			t.Fatalf("%d requests, want 3 (one per method)", len(g.Calls))
		}
		for i, method := range []string{testfakes.MethodGetRepository, testfakes.MethodSetVisibility, testfakes.MethodGetRepository} {
			c := g.Calls[i]
			wantVis := ""
			if method == testfakes.MethodSetVisibility {
				wantVis = target.String()
			}
			if c.Method != method || c.Owner != "Own-er" || c.Name != "na.me_1" || c.Secret.Reveal() != "the-token" || c.Visibility != wantVis {
				t.Errorf("request %d = %+v, want %s on Own-er/na.me_1 with %q", i, c, method, wantVis)
			}
		}
	}
}

func TestChangeAcceptsOnlyAProvenSuccess(t *testing.T) { // S-8, SI-5, AC-16
	r := snap(7, "PRIVATE")
	change := func(status int, id int64, vis string, private ports.Flag) ports.VisibilityChange {
		s := stateOf(r, vis)
		s.ID, s.Private = id, private
		return ports.VisibilityChange{Status: status, State: s}
	}
	type tc struct {
		name   string
		target plan.Visibility
		c      ports.VisibilityChange
		accept bool
	}
	cases := []tc{
		{"200, id, target, private agrees", plan.Public, change(200, 7, "public", ports.FlagFalse), true},
		{"200, id, target, private absent", plan.Public, change(200, 7, "public", ports.FlagAbsent), true},
		{"200, upper case", plan.Public, change(200, 7, "PUBLIC", ports.FlagAbsent), true},
		{"200, mixed case", plan.Public, change(200, 7, "Public", ports.FlagFalse), true},
		{"private target, private agrees", plan.Private, change(200, 7, "private", ports.FlagTrue), true},
		{"private target, private absent", plan.Private, change(200, 7, "private", ports.FlagAbsent), true},
		{"201", plan.Public, change(201, 7, "public", ports.FlagFalse), false},
		{"202", plan.Public, change(202, 7, "public", ports.FlagFalse), false},
		{"204", plan.Public, change(204, 7, "public", ports.FlagFalse), false},
		{"299", plan.Public, change(299, 7, "public", ports.FlagFalse), false},
		{"status 0", plan.Public, change(0, 7, "public", ports.FlagFalse), false},
		{"status 300", plan.Public, change(300, 7, "public", ports.FlagFalse), false},
		{"another id", plan.Public, change(200, 8, "public", ports.FlagFalse), false},
		{"no id", plan.Public, change(200, 0, "public", ports.FlagFalse), false},
		{"old visibility", plan.Public, change(200, 7, "private", ports.FlagTrue), false},
		{"old visibility, private absent", plan.Public, change(200, 7, "private", ports.FlagAbsent), false},
		{"empty visibility", plan.Public, change(200, 7, "", ports.FlagFalse), false},
		{"internal", plan.Public, change(200, 7, "internal", ports.FlagFalse), false},
		{"target but private contradicts", plan.Public, change(200, 7, "public", ports.FlagTrue), false},
		{"upper target but private contradicts", plan.Public, change(200, 7, "PUBLIC", ports.FlagTrue), false},
		{"private target but private contradicts", plan.Private, change(200, 7, "private", ports.FlagFalse), false},
		{"private target, old visibility", plan.Private, change(200, 7, "public", ports.FlagFalse), false},
		{"target spelled with a dotted capital I", plan.Public, change(200, 7, "PUBL"+dotI+"C", ports.FlagFalse), false},
		{"private target spelled with a dotted capital I", plan.Private, change(200, 7, "PR"+dotI+"VATE", ports.FlagTrue), false},
		{"unreadable body (zero state)", plan.Public, ports.VisibilityChange{Status: 200}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := &testfakes.Repository{Changes: []testfakes.VisibilityReply{{Change: c.c}}}
			got, err := visibility.New(g, c.target).Change(context.Background(), ports.NewSecret("t"), r)
			if err != nil {
				t.Fatalf("error %v: a 2xx is an answer, not an error", err)
			}
			if c.accept && got != exec.ChangeAccepted || !c.accept && got != 0 {
				t.Fatalf("answer %v, accepted %v, want accepted %v", got, got == exec.ChangeAccepted, c.accept)
			}
		})
	}
}

func TestCheckStateIsEvidenceByIdentifierAndVisibility(t *testing.T) { // S-8
	r := snap(7, "PRIVATE")
	st := func(id int64, vis string, private ports.Flag) ports.RepoState {
		s := stateOf(r, vis)
		s.ID, s.Private = id, private
		return s
	}
	cases := []struct {
		name   string
		target plan.Visibility
		state  ports.RepoState
		want   exec.StateResult
	}{
		{"applied", plan.Public, st(7, "public", ports.FlagFalse), exec.StateResult{State: exec.StateApplied, EvidenceID: 7}},
		{"applied, upper case, private absent", plan.Public, st(7, "PUBLIC", ports.FlagAbsent), exec.StateResult{State: exec.StateApplied, EvidenceID: 7}},
		{"applied private", plan.Private, st(7, "private", ports.FlagTrue), exec.StateResult{State: exec.StateApplied, EvidenceID: 7}},
		{"not applied", plan.Public, st(7, "private", ports.FlagTrue), exec.StateResult{State: exec.StateNotApplied, EvidenceID: 7}},
		{"not applied private", plan.Private, st(7, "public", ports.FlagFalse), exec.StateResult{State: exec.StateNotApplied, EvidenceID: 7}},
		{"another id keeps its own identifier", plan.Public, st(8, "public", ports.FlagFalse), exec.StateResult{State: exec.StateApplied, EvidenceID: 8}},
		{"unknown value", plan.Public, st(7, "internal", ports.FlagFalse), exec.StateResult{EvidenceID: 7}},
		{"empty value", plan.Public, st(7, "", ports.FlagFalse), exec.StateResult{EvidenceID: 7}},
		{"contradiction (target)", plan.Public, st(7, "public", ports.FlagTrue), exec.StateResult{EvidenceID: 7}},
		{"contradiction (other)", plan.Public, st(7, "private", ports.FlagFalse), exec.StateResult{EvidenceID: 7}},
		{"target spelled with a dotted capital I", plan.Public, st(7, "PUBL"+dotI+"C", ports.FlagFalse), exec.StateResult{EvidenceID: 7}},
		{"other value spelled with a dotted capital I", plan.Public, st(7, "PR"+dotI+"VATE", ports.FlagTrue), exec.StateResult{EvidenceID: 7}},
		{"no visibility, private says public", plan.Public, st(7, "", ports.FlagFalse), exec.StateResult{EvidenceID: 7}},
		{"zero state", plan.Public, ports.RepoState{}, exec.StateResult{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := &testfakes.Repository{Reads: []testfakes.RepoReply{{State: c.state}}}
			got, err := visibility.New(g, c.target).CheckState(context.Background(), ports.NewSecret("t"), r)
			if err != nil || got != c.want {
				t.Fatalf("result %+v, %v; want %+v", got, err, c.want)
			}
			if len(g.Calls) != 1 {
				t.Fatalf("%d requests, want exactly one read", len(g.Calls))
			}
		})
	}
}

// importAllowed is the allow-list of ADR-0002 item 1 as amended for this package
// (QA-U3-5): the four repository packages the package is built on, and the
// standard library without the operating system and the network. Anything else,
// a third-party module or another package of this repository, is refused.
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
		module + "internal/core/model": true, "context": true, "strings": true, "time": true,
		module + "internal/core/auth": false, module + "internal/core/status": false, module + "internal/core/text": false,
		module + "internal/core/listing": false, module + "internal/cli": false, module + "internal/adapters/github": false,
		module + "internal/testfakes": false, "charm.land/bubbletea/v2": false, "golang.org/x/sys": false,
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

// Read hands the executor the gateway's state, with the visibility emptied when
// it is not a valid one and nothing else changed (spec §4.10, S-7).
func TestReadBlanksOnlyAnInvalidVisibility(t *testing.T) {
	r := snap(7, "PRIVATE")
	good := stateOf(r, "private")
	cases := []struct {
		name  string
		state ports.RepoState
		want  string
	}{
		{"valid", good, "private"},
		{"valid, upper case is kept as read", func() ports.RepoState { s := good; s.Visibility = "PRIVATE"; return s }(), "PRIVATE"},
		{"internal", func() ports.RepoState { s := good; s.Visibility = "internal"; return s }(), ""},
		{"disagreeing private", func() ports.RepoState { s := good; s.Private = ports.FlagFalse; return s }(), ""},
		{"dotted capital I (private)", func() ports.RepoState { s := good; s.Visibility = "PR" + dotI + "VATE"; return s }(), ""},
		{"dotted capital I (public)", func() ports.RepoState {
			s := good
			s.Visibility, s.Private = "PUBL"+dotI+"C", ports.FlagFalse
			return s
		}(), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := &testfakes.Repository{Reads: []testfakes.RepoReply{{State: c.state}}}
			got, err := visibility.New(g, plan.Public).Read(context.Background(), ports.NewSecret("t"), r)
			wantState := c.state
			wantState.Visibility = c.want
			if err != nil || got != wantState {
				t.Fatalf("state %+v, error %v; want %+v", got, err, wantState)
			}
		})
	}
}
