package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// UC-04 slice 5, part 2: the run after the confirmation through the real
// runBatch, the real executor and the real visibility operation over a fake
// repository gateway (AC-14, AC-20 first layer, AC-21, AC-27 preview side), and
// the input rules through dispatch (AC-12, QA-U4 carry-forward). Tests that need
// the controlled clock use the test-only selection step inside a synctest bubble.

// answerFor is what confirms a preview: the number of eligible repositories for
// public, "y" for private.
func answerFor(target plan.Visibility, pv plan.Preview) string {
	if target == plan.Private {
		return "y\n"
	}
	return strconv.Itoa(pv.EligibleCount()) + "\n"
}

// eligibleOf lists the repositories the preview of target would change.
func eligibleOf(target plan.Visibility, snaps []model.RepoSnapshot) []model.RepoSnapshot {
	var out []model.RepoSnapshot
	for _, it := range plan.NewPreview(plan.ChangeVisibility(target), snaps).Items() {
		if it.Eligible() {
			out = append(out, it.Repo)
		}
	}
	return out
}

// confirmPromptFor is the confirmation prompt the run shows for target.
func confirmPromptFor(target plan.Visibility, snaps []model.RepoSnapshot) string {
	return confirmPrompt(plan.NewPreview(plan.ChangeVisibility(target), snaps))
}

// requestLog is the repository gateway log: "GET name", "PATCH name target".
func requestLog(rg *testfakes.Repository) []string {
	var out []string
	for _, c := range rg.Calls {
		if c.Method == testfakes.MethodGetRepository {
			out = append(out, "GET "+c.Name)
		} else {
			out = append(out, "PATCH "+c.Name+" "+c.Visibility)
		}
	}
	return out
}

// runConfirmed drives a whole run on the fake selection step: target, then the
// right confirmation. Call it inside the test's bubble when there is one.
func runConfirmed(t *testing.T, su visSetup, target plan.Visibility) (*visRun, visResult) {
	t.Helper()
	su.fake = true
	r := startVisibility(t, su)
	pv := plan.NewPreview(plan.ChangeVisibility(target), su.snaps)
	r.ask(promptTarget, 1, target.String()+"\n")
	r.ask(confirmPrompt(pv), 1, answerFor(target, pv))
	return r, r.wait()
}

// AC-14: end to end through the dispatch with the real operation, a fake
// repository gateway and a controlled clock.
func TestVisibilityEndToEnd(t *testing.T) { // AC-14, FR-15..FR-19, FR-29, BR-17
	cases := []struct {
		name   string
		target plan.Visibility
		snaps  []model.RepoSnapshot
	}{
		{"public, alpha and beta", plan.Public, []model.RepoSnapshot{vsnap(1, "alpha", "PRIVATE", false, false),
			vsnap(2, "beta", "PRIVATE", false, false)}},
		{"private, gamma", plan.Private, []model.RepoSnapshot{vsnap(3, "gamma", "PUBLIC", false, false)}},
		{"private, F4 fully selected (mixed)", plan.Private, visFixture()},
		{"public, F4 fully selected (mixed)", plan.Public, visFixture()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				eligible := eligibleOf(tc.target, tc.snaps)
				rg := &testfakes.Repository{}
				scriptOK(rg, tc.target, eligible...)
				gw := &testfakes.Gateway{}
				store, _ := connectedAs(listLogin, "repo")
				r, res := runConfirmed(t, visSetup{snaps: tc.snaps, repos: rg, store: store, gw: gw}, tc.target)
				if res.code != ExitSuccess {
					t.Fatalf("exit %d; stderr:\n%s\nstdout:\n%s", res.code, res.stderr, res.stdout)
				}
				var want []string
				for _, e := range eligible {
					want = append(want, "GET "+e.Name, "PATCH "+e.Name+" "+tc.target.String())
				}
				if got := requestLog(rg); !slices.Equal(got, want) {
					t.Fatalf("requests\n got %v\nwant %v", got, want)
				}
				// At least 1 s between a change request and the next revalidation.
				for i := 2; i < len(rg.Calls); i += 2 {
					if gap := rg.Calls[i].At.Sub(rg.Calls[i-1].At); gap < time.Second {
						t.Errorf("repository %d: %v between the change request and the next revalidation", i/2, gap)
					}
				}
				// One progress line before each repository, on standard error.
				var progress strings.Builder
				for i, e := range eligible {
					progress.WriteString("[" + strconv.Itoa(i+1) + "/" + strconv.Itoa(len(eligible)) + "] " + listLogin + "/" + e.Name + "\n")
				}
				if res.stderr != progress.String() {
					t.Errorf("stderr %q, want %q", res.stderr, progress.String())
				}
				// The report: one entry per eligible repository and the totals; every
				// skipped repository keeps the reason of its preview.
				mustContain(t, res.stdout, "Succeeded ("+strconv.Itoa(len(eligible))+")", "  succeeded: "+strconv.Itoa(len(eligible)),
					"  failed: 0", "  unknown: 0")
				for _, it := range plan.NewPreview(plan.ChangeVisibility(tc.target), tc.snaps).Items() {
					if !it.Eligible() {
						mustContain(t, res.stdout, "      reason: "+it.Skip.String())
					}
				}
				if len(gw.Calls) != 0 {
					t.Errorf("gateway requests besides the repository gateway: %d", len(gw.Calls))
				}
				if n := len(r.batchCalls()); n != 0 {
					t.Errorf("the seam was used")
				}
			})
		})
	}
}

// The report and the exit status after the confirmation (AC-20 second half,
// UC-06 §5): exit 3 for a mixture, 1 for none, never 4.
func TestVisibilityExitStatusAfterTheConfirmation(t *testing.T) { // AC-20, FR-28, FR-30, FR-31, FR-35, FR-36
	// Five eligible private repositories and one public one, skipped at the preview.
	snaps := []model.RepoSnapshot{vsnap(1, "r1", "PRIVATE", false, false), vsnap(2, "r2", "PRIVATE", false, false),
		vsnap(3, "r3", "PRIVATE", false, false), vsnap(4, "r4", "PRIVATE", false, false), vsnap(5, "r5", "PRIVATE", false, false),
		vsnap(6, "s6", "PUBLIC", false, false)}
	elig := eligibleOf(plan.Public, snaps)
	refused := func(status int, msg string) error {
		return &ports.UnexpectedError{Status: status, Detail: text.Sanitize(msg)}
	}
	// script builds the gateway: ok everywhere, with changes[i] replacing the
	// scripted change of repository i+1.
	script := func(changes map[int]testfakes.VisibilityReply, reads int) *testfakes.Repository {
		rg := &testfakes.Repository{}
		for i, s := range elig[:reads] {
			rg.Reads = append(rg.Reads, testfakes.RepoReply{State: stateFor(s, "private")})
			if c, ok := changes[i+1]; ok {
				rg.Changes = append(rg.Changes, c)
			} else {
				rg.Changes = append(rg.Changes, testfakes.VisibilityReply{Change: ports.VisibilityChange{Status: 200, State: stateFor(s, "public")}})
			}
		}
		return rg
	}
	patches := func(rg *testfakes.Repository) int { return rg.CallCount(testfakes.MethodSetVisibility) }
	entryLines := func(out string) int { // one entry per selected repository, in the report sections
		_, report, _ := strings.Cut(out, "to confirm: ")
		n := 0
		for _, l := range strings.Split(report, "\n") {
			if strings.HasPrefix(l, "  "+listLogin+"/") {
				n++
			}
		}
		return n
	}

	t.Run("one refused: partial, exit 3, one entry per repository", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rg := script(map[int]testfakes.VisibilityReply{3: {Err: &ports.ForbiddenError{Detail: text.Sanitize("Resource not accessible")}}}, 5)
			gw := &testfakes.Gateway{Users: []testfakes.UserReply{user(listLogin, "repo")}} // the probe
			_, res := runConfirmed(t, visSetup{snaps: snaps, repos: rg, gw: gw}, plan.Public)
			if res.code != ExitPartial {
				t.Fatalf("exit %d, want 3; stdout:\n%s", res.code, res.stdout)
			}
			mustContain(t, res.stdout, "  succeeded: 4", "  failed: 1", "  skipped: 1", "remote authorization refused (HTTP 403)")
			if patches(rg) != 5 || gw.CallCount(testfakes.MethodGetUser) != 1 {
				t.Errorf("%d change requests, %d probes", patches(rg), gw.CallCount(testfakes.MethodGetUser))
			}
			if n := entryLines(res.stdout); n != 6 {
				t.Errorf("%d report entries, want 6 (one per selected repository):\n%s", n, res.stdout)
			}
		})
	})
	t.Run("all refused: exit 1", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ch := map[int]testfakes.VisibilityReply{}
			for i := 1; i <= 5; i++ {
				ch[i] = testfakes.VisibilityReply{Err: refused(404, "Not Found")}
			}
			rg := script(ch, 5)
			_, res := runConfirmed(t, visSetup{snaps: snaps, repos: rg}, plan.Public)
			if res.code != ExitFailure {
				t.Fatalf("exit %d, want 1; stdout:\n%s", res.code, res.stdout)
			}
			mustContain(t, res.stdout, "  succeeded: 0", "  failed: 5", "  skipped: 1", "repository not found")
			if patches(rg) != 5 {
				t.Errorf("%d change requests, want one per repository", patches(rg))
			}
		})
	})
	t.Run("archived message and 404, 422 in progress: one change request each", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rg := script(map[int]testfakes.VisibilityReply{
				2: {Err: &ports.ForbiddenError{Detail: text.Sanitize("Repository was archived so is read-only.")}},
				3: {Err: refused(404, "Not Found")},
				4: {Err: refused(422, "Failed to update visibility. A previous visibility change is still in progress.")},
			}, 5)
			_, res := runConfirmed(t, visSetup{snaps: snaps, repos: rg}, plan.Public)
			if res.code != ExitPartial {
				t.Fatalf("exit %d, want 3", res.code)
			}
			mustContain(t, res.stdout, "refused by GitHub", "Repository was archived so is read-only.", "repository not found",
				"try again later", "  succeeded: 2", "  failed: 3")
			if patches(rg) != 5 {
				t.Errorf("%d change requests, want 5", patches(rg))
			}
		})
	})
	t.Run("a 401 on repository 3 stops the batch: exit 3", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rg := script(map[int]testfakes.VisibilityReply{3: {Err: ports.ErrRejected}}, 3)
			_, res := runConfirmed(t, visSetup{snaps: snaps, repos: rg}, plan.Public)
			if res.code != ExitPartial {
				t.Fatalf("exit %d, want 3; stdout:\n%s", res.code, res.stdout)
			}
			mustContain(t, res.stdout, "  succeeded: 2", "  failed: 1", "  skipped: 1", "not executed")
			if patches(rg) != 3 {
				t.Errorf("%d change requests, want 3 (4 and 5 not started)", patches(rg))
			}
		})
	})
	t.Run("a credential renewed before execution that cannot be saved: nothing starts, exit 1", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store := testfakes.NewStore()
			store.Put(testfakes.StoreAccount, expiringEntry(listLogin, time.Minute))
			store.SaveErr = errors.New("disk full " + accessRefreshedAccess)
			gw := &testfakes.Gateway{Refreshes: []testfakes.TokenReply{refreshReply()}}
			rg := script(nil, 5)
			_, res := runConfirmed(t, visSetup{snaps: snaps, repos: rg, store: store, gw: gw}, plan.Public)
			if res.code != ExitFailure {
				t.Fatalf("exit %d, want 1; stdout:\n%s", res.code, res.stdout)
			}
			mustContain(t, res.stdout, "credential could not be saved", "  succeeded: 0", "  skipped: 1")
			if len(rg.Calls) != 0 {
				t.Errorf("%d repository requests after a credential that could not be saved", len(rg.Calls))
			}
			if strings.Contains(res.stdout+res.stderr, accessRefreshedAccess) || strings.Contains(res.stdout+res.stderr, accessRefreshedRefresh) {
				t.Error("a renewed token was shown")
			}
		})
	})
	t.Run("a panic after the confirmation gives the partial report", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			const panicValue = "PANIC-VALUE-VISIBILITY-0001"
			rg := script(nil, 5)
			n := 0
			rg.OnCall = func(context.Context, string) error {
				if n++; n == 3 { // the revalidation of repository 2
					panic(panicValue)
				}
				return nil
			}
			_, res := runConfirmed(t, visSetup{snaps: snaps, repos: rg}, plan.Public)
			if res.code != ExitPartial && res.code != ExitFailure {
				t.Fatalf("exit %d", res.code)
			}
			if strings.Contains(res.stdout+res.stderr, panicValue) || strings.Contains(res.stderr, "goroutine") {
				t.Fatalf("the panic value or a trace was shown:\n%s%s", res.stdout, res.stderr)
			}
			mustContain(t, res.stderr, crashMessage)
			mustContain(t, res.stdout, "  succeeded: 1")
		})
	})
}

// A signal after the accepted answer belongs to UC-06 (AC-13 last sentence): the
// run is stopped by the batch, the result is the batch's, never 4.
func TestVisibilitySignalAfterTheAcceptedAnswerBelongsToTheBatch(t *testing.T) { // AC-13, UC-06 AC-14
	synctest.Test(t, func(t *testing.T) {
		snaps := []model.RepoSnapshot{vsnap(1, "a", "PRIVATE", false, false), vsnap(2, "b", "PRIVATE", false, false)}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		rg := &testfakes.Repository{}
		scriptOK(rg, plan.Public, snaps...)
		rg.OnCall = func(ctx context.Context, m string) error {
			cancel() // the first request of the batch: the signal arrives after the confirmation
			return ctx.Err()
		}
		_, res := runConfirmed(t, visSetup{ctx: ctx, snaps: snaps, repos: rg}, plan.Public)
		if res.code == ExitCancelled {
			t.Fatal("exit 4 after the confirmation was accepted")
		}
		mustContain(t, res.stderr, "stopping")
		mustContain(t, res.stdout, "interrupted")
		if rg.CallCount(testfakes.MethodSetVisibility) != 0 {
			t.Error("a change request was sent after an interrupt in the revalidation")
		}
	})
}

// OQ-5, AC-27 (preview side): a listed visibility that is neither public nor
// private is shown, the repository is eligible, and it fails closed at the
// revalidation: no change request.
func TestVisibilityInternalListedRowIsShownAndFailsAtTheRevalidation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		snaps := []model.RepoSnapshot{vsnap(1, "int", "INTERNAL", false, false), vsnap(2, "pri", "PRIVATE", false, false)}
		rg := &testfakes.Repository{}
		// GitHub still says "internal" at the revalidation (the first repository);
		// the second matches.
		rg.Reads = append(rg.Reads, testfakes.RepoReply{State: ports.RepoState{ID: 1, Owner: listLogin, Name: "int", Visibility: "internal",
			IsFork: ports.FlagFalse, IsArchived: ports.FlagFalse}})
		scriptOK(rg, plan.Public, snaps[1])
		_, res := runConfirmed(t, visSetup{snaps: snaps, repos: rg}, plan.Public)
		mustContain(t, res.stdout, "Will change (2):", "  "+listLogin+"/int  (now internal)", "  "+listLogin+"/pri  (now private)")
		if res.code != ExitPartial {
			t.Fatalf("exit %d, want 3; stdout:\n%s", res.code, res.stdout)
		}
		mustContain(t, res.stdout, "revalidation could not be completed", "  succeeded: 1", "  failed: 1")
		if got := requestLog(rg); !slices.Equal(got, []string{"GET int", "GET pri", "PATCH pri public"}) {
			t.Fatalf("requests %v: no change request may follow the failed revalidation", got)
		}
	})
}

// --- AC-21 ---

func TestVisibilityHostileTextAndSecretsNeverReachTheOutput(t *testing.T) { // AC-21, NFR-01, NFR-08
	const (
		sessionToken = "plainvis-session-token-0001" // not token-shaped: only redaction by value hides it
		shaped       = "gho_SENTINELOTHERTOKEN0123456789abcd"
	)
	hostile := "\x1b[2J" + "\x1b]0;owned" + hBEL + "line1\r\nline2" + hRLO + hZWSP + hLS + hPS + hNEL
	nameOf := func(mark string) string { return mark + "-" + hostile }
	snaps := []model.RepoSnapshot{
		{ID: 1, Owner: "own-" + hostile, Name: nameOf("mk1") + sessionToken, Visibility: "PRIVATE"},
		{ID: 2, Owner: listLogin, Name: nameOf("mk2") + shaped + base64.StdEncoding.EncodeToString([]byte(sessionToken)), Visibility: "PRIVATE"},
	}
	dir := t.TempDir()
	t.Chdir(dir)
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, ports.Credential{Login: listLogin, Access: ports.NewSecret(sessionToken)})
	session := sessionOf(sessionToken)
	rg := &testfakes.Repository{}
	scriptOK(rg, plan.Public, snaps[0])
	rg.Reads = append(rg.Reads, testfakes.RepoReply{State: stateFor(snaps[1], "private")})
	rg.Changes = append(rg.Changes, testfakes.VisibilityReply{Err: &ports.UnexpectedError{Status: 422,
		Detail: text.Sanitize("Failed to update visibility. A previous visibility change is still in progress. " + hostile + sessionToken + shaped)}})
	r, res := runConfirmed(t, visSetup{snaps: snaps, repos: rg, store: store, session: &session}, plan.Public)
	if res.code != ExitPartial {
		t.Fatalf("exit %d; stdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	all := res.stdout + res.stderr
	for _, s := range []string{sessionToken, shaped, base64.StdEncoding.EncodeToString([]byte(sessionToken))} {
		if strings.Contains(all, s) {
			t.Fatalf("the output holds a credential value (%q...)", s[:8])
		}
	}
	// The preview is everything before the confirmation prompt; each repository
	// is one line there and one progress line on standard error.
	preview, _, _ := strings.Cut(res.stdout, "type 2 to confirm: ")
	for _, mark := range []string{"mk1", "mk2"} {
		if n := countLinesWith(preview, mark); n != 1 {
			t.Errorf("%s: %d preview lines, want 1:\n%s", mark, n, preview)
		}
		if n := countLinesWith(res.stderr, mark); n != 1 {
			t.Errorf("%s: %d progress lines, want 1:\n%s", mark, n, res.stderr)
		}
	}
	mustContain(t, preview, "[REDACTED]")
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("a file was created: %v %v", entries, err)
	}
	_ = r
}

func countLinesWith(s, sub string) int {
	n := 0
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			n++
		}
	}
	return n
}

// sessionOf is a guard session holding the given access token.
func sessionOf(token string) auth.Session {
	return auth.Session{Login: listLogin, Scopes: []string{"repo"}, Access: ports.NewSecret(token)}
}
