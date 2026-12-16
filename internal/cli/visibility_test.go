package cli

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	visop "github.com/LorenaMuralha23/repops/internal/core/visibility"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// UC-04 slice 5: "repops visibility" through the dispatcher (plan §9.1, §14).
// Fakes only at the ports; the harness is visibilitycli_harness_test.go. The
// tests that need the real selection view run on the real clock with a private
// view reader; the ones that need the controlled clock use the test-only
// selection step (plan §9.1 points 1 and 2).

// vsnap is a listed repository of the login, as the listing returns it.
func vsnap(id int64, name, vis string, fork, archived bool) model.RepoSnapshot {
	s := snap(id, name, vis, fork, archived)
	s.Owner = listLogin
	return s
}

// ask answers the n-th write of prompt with line, typed after the prompt is on
// screen (so the discard before the prompt cannot remove it).
func (r *visRun) ask(prompt string, n int, line string) {
	r.t.Helper()
	r.waitPrompts(prompt, n)
	r.in.feed(line)
}

const (
	confirmPublic1  = "1 repository will become public; type 1 to confirm: "
	confirmPublic2  = "2 repositories will become public; type 2 to confirm: "
	confirmPublic3  = "3 repositories will become public; type 3 to confirm: "
	confirmPrivate1 = "1 repository will become private; continue? [y/N] "
	confirmPrivate2 = "2 repositories will become private; continue? [y/N] "
	cancelStderr    = cancelLine + "\n"
)

// noBatch is a batch seam for tests in which the batch must never start.
func noBatch(t *testing.T) func(batchCall) int {
	return func(batchCall) int {
		t.Error("runBatch was called")
		return 99
	}
}

// pairF is one private and one public repository, for runs that need a
// different eligible repository for each target.
func pairF() []model.RepoSnapshot {
	return []model.RepoSnapshot{vsnap(1, "aa", "PRIVATE", false, false), vsnap(2, "bb", "PUBLIC", false, false)}
}

// --- help, usage, start (AC-01) ---

func TestVisibilityHelpAndUsage(t *testing.T) { // AC-01, P-1
	run1 := func(args ...string) (int, string, string) {
		var out, errOut lockedBuf
		code := Run(context.Background(), args, &out, &errOut, Deps{})
		return code, out.String(), errOut.String()
	}
	for _, args := range [][]string{{"help", "visibility"}, {"visibility", "-h"}, {"visibility", "--help"}} {
		code, out, errOut := run1(args...)
		if code != ExitSuccess || errOut != "" || !strings.HasPrefix(out, "Usage:\n  repops visibility\n\n") {
			t.Errorf("%v: exit %d, stderr %q, stdout %q", args, code, errOut, out)
		}
	}
	for _, args := range [][]string{{"visibility", "public"}, {"visibility", "-x"}, {"visibility", "--target=public"}} {
		code, out, errOut := run1(args...)
		if code != ExitUsage || out != "" || !strings.Contains(errOut, "repops visibility:") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	// Help and usage never need a terminal or a connection: Deps is empty above.
}

// The top help column is as wide as the longest command name (plan §3.1): every
// summary starts at the same column, and "visibility" is listed.
func TestTopHelpColumnWidthFitsTheLongestName(t *testing.T) {
	var out lockedBuf
	if code := Run(context.Background(), []string{"help"}, &out, io.Discard, Deps{}); code != ExitSuccess {
		t.Fatalf("exit %d", code)
	}
	cmds := defaultCommands(Deps{})
	longest := len("help")
	for _, c := range cmds {
		longest = max(longest, len(c.name))
	}
	if longest != len("visibility") {
		t.Fatalf("longest command name is %d characters, the test assumes visibility", longest)
	}
	_, section, _ := strings.Cut(out.String(), "Commands:\n")
	section, _, _ = strings.Cut(section, "\n\n")
	lines := strings.Split(section, "\n")
	if len(lines) != len(cmds)+1 { // the commands and help
		t.Fatalf("%d command lines, want %d:\n%s", len(lines), len(cmds)+1, out.String())
	}
	for _, line := range lines {
		// "  " + the name padded to the longest name + " " + the summary.
		col := 2 + longest + 1
		if len(line) <= col || line[col-1] != ' ' || line[col] == ' ' || strings.TrimSpace(line[:col]) == "" {
			t.Errorf("the summary is not at column %d: %q", col, line)
		}
	}
	if !slices.ContainsFunc(lines, func(l string) bool { return l == "  visibility Make selected repositories public or private" }) {
		t.Errorf("visibility is not listed as expected:\n%s", out.String())
	}
}

func TestVisibilityGuardFailures(t *testing.T) { // AC-01, FR-03, FR-32
	cases := []struct {
		name  string
		setup func() (*testfakes.Store, *testfakes.Gateway)
		want  []string
	}{
		{"no stored credential", func() (*testfakes.Store, *testfakes.Gateway) {
			return testfakes.NewStore(), &testfakes.Gateway{}
		}, []string{"repops visibility: not connected to GitHub", `Run "repops login" to connect.`}},
		{"rejected at GET /user", func() (*testfakes.Store, *testfakes.Gateway) {
			store := testfakes.NewStore()
			store.Put(testfakes.StoreAccount, sentinelCredential(listLogin))
			return store, &testfakes.Gateway{Users: []testfakes.UserReply{{Err: ports.ErrRejected}}}
		}, []string{"GitHub rejected the stored credential", msgConnectAgain}},
		{"removed by logout just before", func() (*testfakes.Store, *testfakes.Gateway) {
			store, gw := connectedAs(listLogin, "repo")
			if code, _, _ := execLogout(t, store, "windows"); code != ExitSuccess {
				t.Fatalf("logout exit %d", code)
			}
			return store, gw
		}, []string{"not connected to GitHub", `Run "repops login" to connect.`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := tc.setup()
			gw.Listings = onePage(repoEntries(visFixture())...)
			r := startVisibility(t, visSetup{store: store, gw: gw, batch: noBatch(t)})
			res := r.wait()
			if res.code != ExitFailure || res.stdout != "" {
				t.Fatalf("exit %d, stdout %q; stderr:\n%s", res.code, res.stdout, res.stderr)
			}
			mustContain(t, res.stderr, tc.want...)
			if n := gw.CallCount(testfakes.MethodListOwned); n != 0 {
				t.Fatalf("%d listing requests", n)
			}
			r.noRepositoryRequest()
			if reads, _, _ := r.in.stats(); reads != 0 {
				t.Fatalf("%d prompt reads", reads)
			}
			if len(r.view.bytes()) != 0 || r.prog.Load() != nil {
				t.Fatal("the selection view was started")
			}
		})
	}
}

func TestVisibilityNeedsATerminalAndDoesNotReadTheStore(t *testing.T) { // AC-01, UC-03 S-9
	for _, tc := range []struct {
		name         string
		noIn, noOut  bool
		zeroTerminal bool
	}{{"input not a terminal", true, false, false}, {"output not a terminal", false, true, false}, {"neither", true, true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo")
			r := startVisibility(t, visSetup{store: store, gw: gw, noInTerm: tc.noIn, noOutTerm: tc.noOut, batch: noBatch(t)})
			res := r.wait()
			want := "repops visibility: " + msgSelectNeedsTerminal + "\nrepops visibility: " + msgSelectWhereToRun + "\n"
			if res.code != ExitFailure || res.stderr != want || res.stdout != "" {
				t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
			}
			if store.LoadCalls != 0 || len(gw.Calls) != 0 {
				t.Fatalf("store reads %d, requests %d", store.LoadCalls, len(gw.Calls))
			}
			r.noRepositoryRequest()
		})
	}
	// The production table: its selection step is the real one (the zero
	// configuration), which refuses a Terminal without predicates.
	var errOut lockedBuf
	code := Run(context.Background(), []string{"visibility"}, io.Discard, &errOut,
		Deps{Store: testfakes.NewStore(), Gateway: &testfakes.Gateway{}, Repositories: &testfakes.Repository{}})
	if code != ExitFailure || !strings.Contains(errOut.String(), msgSelectNeedsTerminal) {
		t.Fatalf("production table: exit %d, stderr %q", code, errOut.String())
	}
}

func TestVisibilityWithoutRepositoriesIsAProgrammingError(t *testing.T) { // plan §3.2 step 1b
	store, gw := connectedAs(listLogin, "repo")
	r := startVisibility(t, visSetup{store: store, gw: gw, noRepos: true, batch: noBatch(t)})
	res := r.wait()
	if res.code != ExitFailure || res.stdout != "" || res.stderr != crashMessage+"\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
	if store.LoadCalls != 0 || len(gw.Calls) != 0 {
		t.Fatalf("something ran before the check: store reads %d, requests %d", store.LoadCalls, len(gw.Calls))
	}
	// The same through the production table.
	var errOut lockedBuf
	if code := Run(context.Background(), []string{"visibility"}, io.Discard, &errOut, Deps{Store: store, Gateway: gw}); code != ExitFailure ||
		errOut.String() != crashMessage+"\n" {
		t.Fatalf("production table: exit %d, stderr %q", code, errOut.String())
	}
}

// --- permission (AC-02) ---

func TestVisibilityWithRepoOnlyRunsTheWholeFlow(t *testing.T) { // AC-02, FR-33
	r := startVisibility(t, visSetup{snaps: pairF(), batch: func(batchCall) int { return ExitSuccess }})
	r.pick(2)
	r.ask(promptTarget, 1, "public\n")
	r.ask(confirmPublic1, 1, "1\n")
	res := r.wait()
	if res.code != ExitSuccess || len(r.batchCalls()) != 1 {
		t.Fatalf("exit %d, batch calls %d; stderr:\n%s", res.code, len(r.batchCalls()), res.stderr)
	}
	// Only the guard and the listing reached GitHub: no delete-permission
	// request, no scope request, no device flow, no refresh.
	var methods []string
	for _, c := range r.gw.Calls {
		methods = append(methods, c.Method)
	}
	if !slices.Equal(methods, []string{testfakes.MethodGetUser, testfakes.MethodListOwned}) {
		t.Fatalf("requests %v", methods)
	}
	if strings.Contains(strings.ToLower(res.stdout+res.stderr), "delete") {
		t.Fatalf("the delete permission was mentioned:\n%s%s", res.stdout, res.stderr)
	}
	r.noRepositoryRequest()
}

func TestVisibilityWithoutRepoStopsBeforeTheListing(t *testing.T) { // AC-02, FR-33
	store, gw := connectedAs(listLogin, "read:user")
	r := startVisibility(t, visSetup{store: store, gw: gw, batch: noBatch(t)})
	res := r.wait()
	if res.code != ExitFailure || res.stdout != "" {
		t.Fatalf("exit %d, stdout %q", res.code, res.stdout)
	}
	mustContain(t, res.stderr, "repops visibility: "+msgLacksRepo, msgConnectAgain)
	if n := gw.CallCount(testfakes.MethodListOwned); n != 0 || len(r.view.bytes()) != 0 {
		t.Fatalf("listing requests %d, view bytes %d", n, len(r.view.bytes()))
	}
	r.noRepositoryRequest()
}

// --- target (AC-03) ---

func TestVisibilityTargetIsAcceptedInEveryWrittenForm(t *testing.T) { // AC-03, FR-15
	cases := []struct {
		typed   string
		target  plan.Visibility
		confirm string
		answer  string
	}{
		{"public\n", plan.Public, confirmPublic1, "1\n"},
		{"PUBLIC\n", plan.Public, confirmPublic1, "1\n"},
		{" private \n", plan.Private, confirmPrivate1, "y\n"},
		{"Private\n", plan.Private, confirmPrivate1, "y\n"},
	}
	for _, tc := range cases {
		t.Run(strings.TrimSpace(tc.typed), func(t *testing.T) {
			r := startVisibility(t, visSetup{snaps: pairF(), batch: func(batchCall) int { return ExitSuccess }})
			r.pick(2)
			r.ask(promptTarget, 1, tc.typed)
			r.ask(tc.confirm, 1, tc.answer)
			res := r.wait()
			calls := r.batchCalls()
			if res.code != ExitSuccess || len(calls) != 1 || calls[0].conf.Operation() != plan.ChangeVisibility(tc.target) {
				t.Fatalf("exit %d, %d batch calls", res.code, len(calls))
			}
		})
	}
}

func TestVisibilityMistypedTargetAsksAgainAndKeepsTheSelection(t *testing.T) { // AC-03, OQ-2
	r := startVisibility(t, visSetup{snaps: pairF(), batch: func(batchCall) int { return ExitSuccess }})
	r.pick(2)
	r.ask(promptTarget, 1, "publik\n")
	r.ask(promptTarget, 2, "both\n")
	r.ask(promptTarget, 3, "1\n")
	r.ask(promptTarget, 4, "private\n")
	r.ask(confirmPrivate1, 1, "y\n")
	res := r.wait()
	calls := r.batchCalls()
	if res.code != ExitSuccess || len(calls) != 1 {
		t.Fatalf("exit %d, %d batch calls", res.code, len(calls))
	}
	if n := strings.Count(res.stdout, msgTargetInvalid+"\n"); n != 3 {
		t.Fatalf("the re-ask message was shown %d times, want 3", n)
	}
	// The selection was kept: bb (public) is the one eligible repository of the
	// two selected, and the view was shown once, not again at a re-ask.
	items := eligibleItems(calls[0].conf)
	if len(items) != 1 || items[0] != "bb" {
		t.Fatalf("confirmed %v", items)
	}
	if n := strings.Count(string(r.view.bytes()), altScreenOn); n != 1 {
		t.Fatalf("the view was opened %d times", n)
	}
}

func TestVisibilityTargetCancels(t *testing.T) { // AC-03, AC-10, FR-14
	t.Run("empty input", func(t *testing.T) {
		r := startVisibility(t, visSetup{snaps: pairF(), batch: noBatch(t)})
		r.pick(2)
		r.ask(promptTarget, 1, "\n")
		res := r.wait()
		assertCancelled(t, r, res)
	})
	t.Run("only spaces", func(t *testing.T) {
		r := startVisibility(t, visSetup{snaps: pairF(), batch: noBatch(t)})
		r.pick(2)
		r.ask(promptTarget, 1, " \t \n")
		assertCancelled(t, r, r.wait())
	})
	t.Run("end of input", func(t *testing.T) {
		r := startVisibility(t, visSetup{snaps: pairF(), batch: noBatch(t)})
		r.pick(2)
		r.waitPrompts(promptTarget, 1)
		r.in.close()
		assertCancelled(t, r, r.wait())
	})
	t.Run("a partial line then end of input", func(t *testing.T) { // A-1
		r := startVisibility(t, visSetup{snaps: pairF(), batch: noBatch(t)})
		r.pick(2)
		r.ask(promptTarget, 1, "publ")
		r.in.close()
		assertCancelled(t, r, r.wait())
	})
}

// assertCancelled checks the shared rules of a cancel (AC-10): exit 4, the one
// message, no repository request, no store change, no report, no batch.
func assertCancelled(t *testing.T, r *visRun, res visResult) {
	t.Helper()
	if res.code != ExitCancelled || res.stderr != cancelStderr {
		t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
	}
	r.noRepositoryRequest()
	if n := len(r.batchCalls()); n != 0 {
		t.Fatalf("runBatch was called %d times", n)
	}
	if r.store.SaveCalls != 0 || r.store.DeleteAllCalls != 0 {
		t.Fatalf("the store changed: %d saves, %d deletes", r.store.SaveCalls, r.store.DeleteAllCalls)
	}
	for _, s := range []string{"Succeeded", "Totals", "succeeded:"} {
		if strings.Contains(res.stdout, s) {
			t.Fatalf("a report was written:\n%s", res.stdout)
		}
	}
	for _, c := range r.gw.Calls {
		if c.Method != testfakes.MethodGetUser && c.Method != testfakes.MethodListOwned {
			t.Fatalf("request %s after the listing", c.Method)
		}
	}
}

// --- cancel in the view (AC-10, AC-13) ---

func TestVisibilityCancelInTheView(t *testing.T) { // AC-10, AC-13, D-050
	for _, key := range []struct {
		name string
		k    []any
	}{{"Esc", []any{keyEsc}}, {"Ctrl+C key", []any{keyCtrlC}}} {
		t.Run(key.name, func(t *testing.T) {
			r := startVisibility(t, visSetup{snaps: pairF(), batch: noBatch(t)})
			r.displayed()
			r.send(keySpace)
			for _, k := range key.k {
				r.send(k)
			}
			res := r.wait()
			if res.code != ExitCancelled || res.stderr != "repops visibility: "+msgSelectCancelled+"\n" || res.stdout != "" {
				t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
			}
			r.noRepositoryRequest()
			if reads, _, _ := r.in.stats(); reads != 0 {
				t.Fatalf("a prompt was read (%d reads)", reads)
			}
		})
	}
}

func TestVisibilitySignalBeforeTheViewIsExit1(t *testing.T) { // D-046, plan §8
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = onePage(repoEntries(pairF())...)
	gw.OnCall = func(_ context.Context, m string) error {
		if m == testfakes.MethodListOwned {
			cancel()
		}
		return nil
	}
	r := startVisibility(t, visSetup{ctx: ctx, store: store, gw: gw, batch: noBatch(t)})
	res := r.wait()
	if res.code != ExitFailure || !strings.Contains(res.stderr, msgSelectNotStarted) || res.stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
	r.noRepositoryRequest()
}

func TestVisibilitySignalInTheView(t *testing.T) { // AC-13
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := startVisibility(t, visSetup{ctx: ctx, snaps: pairF(), batch: noBatch(t)})
	r.displayed()
	r.send(keySpace)
	cancel()
	res := r.wait()
	if res.code != ExitCancelled || res.stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
	r.noRepositoryRequest()
}

// --- zero eligible (AC-07, FR-39) ---

func TestVisibilityZeroEligible(t *testing.T) { // AC-07, FR-39, BR-21
	cases := []struct {
		name  string
		snaps []model.RepoSnapshot
	}{
		{"all already in the target", []model.RepoSnapshot{vsnap(1, "a", "PUBLIC", false, false), vsnap(2, "b", "PUBLIC", false, false)}},
		{"all forks", []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", true, false), vsnap(2, "b", "PRIVATE", true, false)}},
		{"all archived", []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, true), vsnap(2, "b", "PRIVATE", false, true)}},
		{"a mixture", []model.RepoSnapshot{vsnap(1, "a", "PUBLIC", false, false), vsnap(2, "b", "PRIVATE", true, false),
			vsnap(3, "c", "PRIVATE", false, true)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := startVisibility(t, visSetup{fake: true, snaps: tc.snaps, batch: noBatch(t)})
			r.ask(promptTarget, 1, "public\n")
			res := r.wait()
			if res.code != ExitSuccess || res.stderr != "" {
				t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
			}
			mustContain(t, res.stdout, "Skipped (", msgNothingToChange)
			mustNotContain(t, res.stdout, warnPublicTitle, warnPrivateTitle, "to confirm", "[y/N]", "Will change")
			for _, s := range warnPublic {
				mustNotContain(t, res.stdout, s)
			}
			// One discard before the target prompt and one more at this ending
			// (plan §3.3 A-2, §6.4; QA-U5-1).
			if res.discards != 2 {
				t.Fatalf("%d input discards, want 2", res.discards)
			}
			// The only line read was the target: no prompt follows the preview.
			if _, consumed, _ := r.in.stats(); consumed != len("public\n") {
				t.Fatalf("%d bytes read, want only the target line", consumed)
			}
			r.noRepositoryRequest()
			if len(r.gw.Calls) != 0 || r.store.LoadCalls != 0 || r.store.SaveCalls != 0 {
				t.Fatalf("something ran after the preview: %d requests, %d store reads", len(r.gw.Calls), r.store.LoadCalls)
			}
			mustNotContain(t, res.stdout, "Succeeded", "Totals")
		})
	}
}

// AC-07 with the real guard and listing: the gateway log holds only those.
func TestVisibilityZeroEligibleSendsNothingAfterTheListing(t *testing.T) { // AC-07
	snaps := []model.RepoSnapshot{vsnap(1, "a", "PUBLIC", false, false), vsnap(2, "b", "PUBLIC", false, false)}
	r := startVisibility(t, visSetup{snaps: snaps, batch: noBatch(t)})
	r.pick(2)
	r.ask(promptTarget, 1, "public\n")
	res := r.wait()
	if res.code != ExitSuccess {
		t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
	}
	mustContain(t, res.stdout, msgNothingToChange)
	r.assertOnlyGuardAndListing()
	if r.store.SaveCalls != 0 {
		t.Fatal("the store was written")
	}
	r.noRepositoryRequest()
}

// --- confirmation (AC-08..AC-11 through dispatch) ---

func TestVisibilityWrongConfirmationCancelsAndStartsNothing(t *testing.T) { // AC-08, AC-09, AC-10, AC-11
	// Target public, 5 selected, 3 eligible: the number of eligible must be typed.
	five := []model.RepoSnapshot{
		vsnap(1, "a", "PRIVATE", false, false), vsnap(2, "b", "PRIVATE", false, false), vsnap(3, "c", "PRIVATE", false, false),
		vsnap(4, "d", "PUBLIC", false, false), vsnap(5, "e", "PRIVATE", true, false),
	}
	for _, typed := range []string{"5\n", "2\n", "yes\n", "y\n", "03\n", "+3\n", "3.0\n", "\n", "three\n", "\u0663\n", "3 3\n"} {
		t.Run("public "+strings.TrimSpace(typed), func(t *testing.T) {
			r := startVisibility(t, visSetup{fake: true, snaps: five, batch: noBatch(t)})
			r.ask(promptTarget, 1, "public\n")
			r.ask(confirmPublic3, 1, typed)
			res := r.wait()
			assertCancelled(t, r, res)
			// Not asked again.
			if n := strings.Count(res.stdout, "to confirm"); n != 1 {
				t.Fatalf("the confirmation was asked %d times", n)
			}
		})
	}
	for _, typed := range []string{"\n", "n\n", "no\n", " y\n", "y \n", "yy\n", "2\n", "ok\n", "y\u0435s\n"} {
		t.Run("private "+strings.TrimSpace(typed), func(t *testing.T) {
			two := []model.RepoSnapshot{vsnap(1, "a", "PUBLIC", false, false), vsnap(2, "b", "PUBLIC", false, false)}
			r := startVisibility(t, visSetup{fake: true, snaps: two, batch: noBatch(t)})
			r.ask(promptTarget, 1, "private\n")
			r.ask(confirmPrivate2, 1, typed)
			assertCancelled(t, r, r.wait())
		})
	}
}

func TestVisibilityAcceptedConfirmationsStartTheBatch(t *testing.T) { // AC-08, AC-09
	five := []model.RepoSnapshot{
		vsnap(1, "a", "PRIVATE", false, false), vsnap(2, "b", "PRIVATE", false, false), vsnap(3, "c", "PRIVATE", false, false),
		vsnap(4, "d", "PUBLIC", false, false), vsnap(5, "e", "PRIVATE", true, false),
	}
	for _, typed := range []string{"3\n", " 3 \n", "3\r\n", "\u00a03\u00a0\n"} {
		t.Run("public "+strings.TrimSpace(typed), func(t *testing.T) {
			r := startVisibility(t, visSetup{fake: true, snaps: five, batch: func(batchCall) int { return ExitSuccess }})
			r.ask(promptTarget, 1, "public\n")
			r.ask(confirmPublic3, 1, typed)
			res := r.wait()
			calls := r.batchCalls()
			if res.code != ExitSuccess || len(calls) != 1 || len(eligibleItems(calls[0].conf)) != 3 {
				t.Fatalf("exit %d, %d calls", res.code, len(calls))
			}
		})
	}
	for _, typed := range []string{"y\n", "Y\n", "yes\n", "YES\n", "Yes\n"} {
		t.Run("private "+strings.TrimSpace(typed), func(t *testing.T) {
			two := []model.RepoSnapshot{vsnap(1, "a", "PUBLIC", false, false), vsnap(2, "b", "PUBLIC", false, false)}
			r := startVisibility(t, visSetup{fake: true, snaps: two, batch: func(batchCall) int { return ExitSuccess }})
			r.ask(promptTarget, 1, "private\n")
			r.ask(confirmPrivate2, 1, typed)
			res := r.wait()
			if calls := r.batchCalls(); res.code != ExitSuccess || len(calls) != 1 || len(eligibleItems(calls[0].conf)) != 2 {
				t.Fatalf("exit %d, %d calls", res.code, len(calls))
			}
		})
	}
}

// AC-12 and plan §3.3 through dispatch: over-long lines are never an answer.
func TestVisibilityOverlongLinesAreNeverAnAnswer(t *testing.T) { // QA-P4-1, AC-12
	spaces := strings.Repeat(" ", 4095)
	three := []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, false), vsnap(2, "b", "PRIVATE", false, false),
		vsnap(3, "c", "PRIVATE", false, false)}
	t.Run("4,095 spaces and 3 at the confirmation", func(t *testing.T) {
		r := startVisibility(t, visSetup{fake: true, snaps: three, batch: noBatch(t)})
		r.ask(promptTarget, 1, "public\n")
		r.ask(confirmPublic3, 1, spaces+"3"+"x\n")
		res := r.wait()
		assertCancelled(t, r, res)
		// The whole over-long line was drained: nothing of it is left to answer a later prompt.
		if _, consumed, _ := r.in.stats(); consumed != len("public\n")+len(spaces)+len("3x\n") {
			t.Fatalf("%d bytes consumed", consumed)
		}
	})
	t.Run("4,095 spaces and public at the target", func(t *testing.T) {
		r := startVisibility(t, visSetup{fake: true, snaps: three, batch: func(batchCall) int { return ExitSuccess }})
		r.ask(promptTarget, 1, spaces+"public"+"x\n")
		r.ask(promptTarget, 2, "public\n")
		r.ask(confirmPublic3, 1, "3\n")
		res := r.wait()
		calls := r.batchCalls()
		if res.code != ExitSuccess || len(calls) != 1 || len(eligibleItems(calls[0].conf)) != 3 {
			t.Fatalf("exit %d, %d calls", res.code, len(calls))
		}
		if n := strings.Count(res.stdout, msgTargetInvalid+"\n"); n != 1 {
			t.Fatalf("the re-ask message was shown %d times, want 1", n)
		}
	})
}

// --- the call site (AC-15, S-9) ---

func TestVisibilityBatchCallSite(t *testing.T) { // AC-15, S-9, QA-V92(e)
	session := auth.Session{Login: listLogin, Access: ports.NewSecret(sentinelAccess)}
	snaps := []model.RepoSnapshot{vsnap(1, "a", "PUBLIC", false, false), vsnap(2, "b", "PUBLIC", false, false),
		vsnap(3, "c", "PRIVATE", false, false)}
	store, gw := connectedAs(listLogin, "repo")
	rg := &testfakes.Repository{}
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), ctxKey{}, "run"))
	defer cancel()
	var atCall []string
	r := startVisibility(t, visSetup{ctx: ctx, fake: true, snaps: snaps, session: &session, store: store, gw: gw, repos: rg,
		goos: "freebsd", batch: func(call batchCall) int { return 3 }})
	r.log.afterWrite = nil
	r.ask(promptTarget, 1, "private\n")
	r.ask(confirmPrivate2, 1, "yes\nextra line typed after the answer\n")
	res := r.wait()
	atCall = r.log.snapshot()
	calls := r.batchCalls()
	if len(calls) != 1 {
		t.Fatalf("runBatch was called %d times, want once", len(calls))
	}
	c := calls[0]
	if res.code != 3 {
		t.Fatalf("the exit code is not the batch's: %d", res.code)
	}
	if c.ctx.Value(ctxKey{}) != "run" {
		t.Error("the batch got another context than the run's")
	}
	if c.cfg.Session.Login != session.Login || c.cfg.Session.Access.Reveal() != session.Access.Reveal() {
		t.Errorf("Session = %+v, want the selection step's %+v", c.cfg.Session, session)
	}
	if !c.cfg.EarlierAccess.IsEmpty() {
		t.Error("EarlierAccess is not empty")
	}
	if c.cfg.GOOS != "freebsd" {
		t.Errorf("GOOS = %q, want Deps.GOOS (freebsd)", c.cfg.GOOS)
	}
	if c.cfg.Copier != nil {
		t.Error("a Copier was passed")
	}
	if any(c.cfg.Gateway) != any(gw) || any(c.cfg.Store) != any(store) {
		t.Error("Gateway or Store is not the run's")
	}
	op, ok := c.cfg.Operation.(*visop.Operation)
	if !ok {
		t.Fatalf("Operation is %T, want the real *visibility.Operation", c.cfg.Operation)
	}
	if op.Kind() != c.conf.Operation() || c.conf.Operation() != plan.ChangeVisibility(plan.Private) {
		t.Errorf("Kind %v, confirmed %v", op.Kind(), c.conf.Operation())
	}
	if items := eligibleItems(c.conf); len(items) != 2 || items[0] != "a" || items[1] != "b" {
		t.Errorf("confirmed %v", items)
	}
	r.noRepositoryRequest()
	// The real operation is built on Deps.Repositories: its first request reaches rg.
	rg.Reads = append(rg.Reads, testfakes.RepoReply{State: ports.RepoState{ID: 1}})
	if _, err := op.Read(context.Background(), session.Access, snaps[0]); err != nil || rg.CallCount(testfakes.MethodGetRepository) != 1 {
		t.Errorf("the operation does not use Deps.Repositories: %v", err)
	}
	// Nothing was discarded or written after the accepted answer, and the rest
	// of the typed input is still there for the shell (QA-U4 carry-forward 4).
	if got := r.log.discards(); got != c.discards {
		t.Errorf("DiscardInput ran %d times after the answer", got-c.discards)
	}
	if len(atCall) == 0 || !strings.HasSuffix(atCall[len(atCall)-1], "to confirm: ") && !strings.HasSuffix(atCall[len(atCall)-1], "[y/N] ") {
		t.Errorf("something was written after the confirmation prompt: %q", atCall[len(atCall)-1])
	}
	if _, consumed, _ := r.in.stats(); consumed != len("private\n")+len("yes\n") {
		t.Errorf("%d bytes consumed: a byte beyond the answer was read", consumed)
	}
}

type ctxKey struct{}

// The guard refreshed the token at the start: the session handed to the batch
// holds the new token (AC-15 last sentence). The real guard runs.
func TestVisibilityBatchGetsTheGuardsRefreshedSession(t *testing.T) { // AC-15
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, expiringEntry(listLogin, time.Minute))
	gw := &testfakes.Gateway{Refreshes: []testfakes.TokenReply{refreshReply()}, Users: []testfakes.UserReply{user(listLogin, "repo")}}
	r := startVisibility(t, visSetup{snaps: pairF(), store: store, gw: gw, batch: func(batchCall) int { return ExitSuccess }})
	r.pick(2)
	r.ask(promptTarget, 1, "public\n")
	r.ask(confirmPublic1, 1, "1\n")
	if res := r.wait(); res.code != ExitSuccess {
		t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
	}
	calls := r.batchCalls()
	if len(calls) != 1 || calls[0].cfg.Session.Access.Reveal() != accessRefreshedAccess {
		t.Fatalf("%d calls; the session does not hold the renewed token", len(calls))
	}
	if gw.CallCount(testfakes.MethodRefreshToken) != 1 {
		t.Fatalf("refreshes: %d", gw.CallCount(testfakes.MethodRefreshToken))
	}
	if !calls[0].cfg.EarlierAccess.IsEmpty() {
		t.Error("EarlierAccess is not empty")
	}
}

// --- signals (AC-13) ---

func TestVisibilitySignalAtEveryStateBeforeTheConfirmationIsExit4(t *testing.T) { // AC-13, OQ-1, QA-U4-5
	pairs := []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, false), vsnap(2, "b", "PRIVATE", false, false)}
	allPublic := []model.RepoSnapshot{vsnap(1, "a", "PUBLIC", false, false), vsnap(2, "b", "PUBLIC", false, false)}
	states := []struct {
		name  string
		snaps []model.RepoSnapshot
		// cancelInSelect makes the selection step cancel the context before it
		// returns: the signal lands between the view and the first prompt.
		cancelInSelect bool
		// prep runs before the start (hooks of the fake input and of the log);
		// script drives the run and returns after the signal was sent.
		prep   func(r *visRun, cancel context.CancelFunc)
		script func(r *visRun, cancel context.CancelFunc)
		// notWritten are prompts that must never have been written.
		notWritten []string
	}{
		{name: "between the view and the target prompt", snaps: pairs, cancelInSelect: true,
			script: func(*visRun, context.CancelFunc) {}, notWritten: []string{promptTarget}},
		{name: "at the target prompt", snaps: pairs,
			script:     func(r *visRun, cancel context.CancelFunc) { r.waitPrompts(promptTarget, 1); cancel() },
			notWritten: []string{confirmPublic2}},
		{name: "at a repeated target prompt", snaps: pairs,
			script: func(r *visRun, cancel context.CancelFunc) {
				r.ask(promptTarget, 1, "oops\n")
				r.waitPrompts(promptTarget, 2)
				cancel()
			}, notWritten: []string{confirmPublic2}},
		{name: "during the preview, with repositories to change", snaps: pairs,
			prep: func(r *visRun, cancel context.CancelFunc) {
				r.log.afterWrite = func(int) {
					if strings.Contains(r.log.text(), warnPublicTitle) {
						cancel()
					}
				}
			},
			script:     func(r *visRun, cancel context.CancelFunc) { r.ask(promptTarget, 1, "public\n") },
			notWritten: []string{confirmPublic2}},
		{name: "during the preview, with nothing to change", snaps: allPublic,
			prep: func(r *visRun, cancel context.CancelFunc) {
				r.log.afterWrite = func(int) {
					if strings.Contains(r.log.text(), msgNothingToChange) {
						cancel()
					}
				}
			},
			script: func(r *visRun, cancel context.CancelFunc) { r.ask(promptTarget, 1, "public\n") }},
		{name: "at the confirmation prompt", snaps: pairs,
			script: func(r *visRun, cancel context.CancelFunc) {
				r.ask(promptTarget, 1, "public\n")
				r.waitPrompts(confirmPublic2, 1)
				cancel()
			}},
		{name: "arriving with the confirmation answer", snaps: pairs,
			prep: func(r *visRun, cancel context.CancelFunc) {
				var lines atomic.Int32
				r.in.onNewline = func() {
					if lines.Add(1) == 2 { // the second line is the answer
						cancel()
					}
				}
			},
			script: func(r *visRun, cancel context.CancelFunc) {
				r.ask(promptTarget, 1, "public\n")
				r.ask(confirmPublic2, 1, "2\n")
			}},
		{name: "arriving with the target answer", snaps: pairs,
			prep:       func(r *visRun, cancel context.CancelFunc) { r.in.onNewline = cancel },
			script:     func(r *visRun, cancel context.CancelFunc) { r.ask(promptTarget, 1, "public\n") },
			notWritten: []string{confirmPublic2}},
	}
	for _, st := range states {
		t.Run(st.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			su := visSetup{ctx: ctx, fake: true, snaps: st.snaps, batch: noBatch(t)}
			if st.cancelInSelect {
				su.onSelect = cancel
			}
			if st.prep != nil {
				su.prep = func(r *visRun) { st.prep(r, cancel) }
			}
			r := startVisibility(t, su)
			st.script(r, cancel)
			res := r.wait()
			assertCancelled(t, r, res)
			for _, p := range st.notWritten {
				if strings.Contains(res.stdout, p) {
					t.Fatalf("the prompt %q was written:\n%s", p, res.stdout)
				}
			}
		})
	}
}

// AC-13, plan §3.5 step 3 (QA-U5-2): a signal that arrives with the
// confirmation answer and is visible only through ctx.Err(), while ctx.Done()
// never closes, so ask returns the answered line, still cancels before
// Confirm: exit 4, nothing started. Without the check after the answer the
// batch would start.
func TestVisibilitySignalSeenOnlyAfterTheAnswerCancels(t *testing.T) { // AC-13, OQ-1
	pairs := []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, false), vsnap(2, "b", "PRIVATE", false, false)}
	ctx := newArmedCtx()
	var lines atomic.Int32
	r := startVisibility(t, visSetup{ctx: ctx, fake: true, snaps: pairs, batch: noBatch(t),
		prep: func(r *visRun) {
			r.in.onNewline = func() {
				if lines.Add(1) == 2 { // the second line is the confirmation answer
					ctx.arm()
				}
			}
		}})
	r.ask(promptTarget, 1, "public\n")
	r.ask(confirmPublic2, 1, "2\n")
	res := r.wait()
	assertCancelled(t, r, res)
	if lines.Load() != 2 {
		t.Fatalf("%d lines read, want 2", lines.Load())
	}
}

// QA-U5-4, QA-P3-15: every call of visibilityCommand, deleteCommand and selectCommand in the
// package's non-test files passes the zero test configuration, written as the
// empty composite literal of its type, so the production command table can
// never carry a test hook. The grep of the review becomes a test.
func TestProductionCommandsPassTheZeroTestConfiguration(t *testing.T) {
	want := map[string]string{"visibilityCommand": "visibilityTestConfig", "selectCommand": "viewTestConfig", "deleteCommand": "deleteTestConfig"}
	seen := map[string]int{}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fn, ok := call.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			typ, ok := want[fn.Name]
			if !ok {
				return true
			}
			seen[fn.Name]++
			lit, ok := call.Args[len(call.Args)-1].(*ast.CompositeLit)
			if ok {
				id, isIdent := lit.Type.(*ast.Ident)
				ok = isIdent && id.Name == typ && len(lit.Elts) == 0
			}
			if !ok {
				t.Errorf("%s: %s is not given %s{}", fset.Position(call.Pos()), fn.Name, typ)
			}
			return true
		})
	}
	for fn := range want {
		if seen[fn] == 0 {
			t.Errorf("no call of %s in the non-test files", fn)
		}
	}
}
