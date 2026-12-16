package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

// UC-05 slice 7: "repops delete" through the dispatcher (plan §9.1, §15). This
// file: help and usage, the guard, the permission and the upgrade before the
// listing (AC-01 to AC-05). The prompts, the preview, the cancels and the call
// site are deleteflow_test.go; the real copier is deletereal_test.go. The tests
// that run the real selection step use the real view on the real clock with a
// private reader and a device-code interval of one millisecond (the upgrade
// would otherwise wait the real five seconds).

// --- help and usage (AC-01) --------------------------------------------------

func TestDeleteHelpAndUsage(t *testing.T) { // AC-01, plan §3.1
	for _, args := range [][]string{{"help", "delete"}, {"delete", "-h"}, {"delete", "--help"}} {
		var out, errOut bytes.Buffer
		if code := Run(context.Background(), args, &out, &errOut, Deps{}); code != ExitSuccess {
			t.Fatalf("%v: exit %d, stderr %q", args, code, errOut.String())
		}
		mustContain(t, out.String(), "Usage:\n  repops delete\n", "copy", "nocopy", "permanent", "delete_repo",
			"deleted only after its copy is verified")
		if errOut.Len() != 0 {
			t.Errorf("%v: stderr %q", args, errOut.String())
		}
	}
	var out bytes.Buffer
	Run(context.Background(), []string{"help"}, &out, io.Discard, Deps{})
	mustContain(t, out.String(), "  delete ", "Delete selected repositories")
	for _, args := range [][]string{{"delete", "extra"}, {"delete", "-x"}, {"delete", "--copy"}} {
		var o, e bytes.Buffer
		if code := Run(context.Background(), args, &o, &e, Deps{}); code != ExitUsage || o.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q", args, code, o.String())
		}
	}
}

// --- start, guard, terminal (AC-01) -----------------------------------------

func TestDeleteGuardFailures(t *testing.T) { // AC-01, FR-03, FR-32
	cases := []struct {
		name  string
		setup func() (*testfakes.Store, *testfakes.Gateway)
		want  []string
	}{
		{"no stored credential", func() (*testfakes.Store, *testfakes.Gateway) {
			return testfakes.NewStore(), &testfakes.Gateway{}
		}, []string{"repops delete: not connected to GitHub", `Run "repops login" to connect.`}},
		{"rejected at GET /user", func() (*testfakes.Store, *testfakes.Gateway) {
			store := testfakes.NewStore()
			store.Put(testfakes.StoreAccount, sentinelCredential(listLogin))
			return store, &testfakes.Gateway{Users: []testfakes.UserReply{{Err: ports.ErrRejected}}}
		}, []string{"GitHub rejected the stored credential", msgConnectAgain}},
		{"removed by logout just before", func() (*testfakes.Store, *testfakes.Gateway) {
			store, gw := connectedAs(listLogin, "repo", "delete_repo")
			if code, _, _ := execLogout(t, store, "windows"); code != ExitSuccess {
				t.Fatalf("logout exit %d", code)
			}
			return store, gw
		}, []string{"not connected to GitHub", `Run "repops login" to connect.`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := tc.setup()
			cp, git := &execfake.Copier{}, &testfakes.GitCheck{}
			r := startDelete(t, delSetup{store: store, gw: gw, copier: cp, git: git, batch: noBatch(t)})
			res := r.wait()
			if res.code != ExitFailure || res.stdout != "" {
				t.Fatalf("exit %d, stdout %q; stderr:\n%s", res.code, res.stdout, res.stderr)
			}
			mustContain(t, res.stderr, tc.want...)
			if n := gw.CallCount(testfakes.MethodListOwned) + gw.CallCount(testfakes.MethodRequestDeviceCode); n != 0 {
				t.Fatalf("%d listing or upgrade requests", n)
			}
			r.noRepositoryRequest()
			if reads, _, _ := r.in.stats(); reads != 0 || len(cp.Steps) != 0 || git.Calls() != 0 {
				t.Fatalf("%d prompt reads, %d copier steps, %d git checks", reads, len(cp.Steps), git.Calls())
			}
			if len(r.view.bytes()) != 0 || r.prog.Load() != nil {
				t.Fatal("the selection view was started")
			}
		})
	}
}

func TestDeleteNeedsATerminalAndDoesNotReadTheStore(t *testing.T) { // AC-01, UC-03 S-9
	for _, tc := range []struct {
		name        string
		noIn, noOut bool
	}{{"input not a terminal", true, false}, {"output not a terminal", false, true}, {"neither", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo", "delete_repo")
			r := startDelete(t, delSetup{store: store, gw: gw, noInTerm: tc.noIn, noOutTerm: tc.noOut, batch: noBatch(t)})
			res := r.wait()
			want := "repops delete: " + msgSelectNeedsTerminal + "\nrepops delete: " + msgSelectWhereToRun + "\n"
			if res.code != ExitFailure || res.stderr != want || res.stdout != "" {
				t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
			}
			if store.LoadCalls != 0 || len(gw.Calls) != 0 {
				t.Fatalf("store reads %d, requests %d", store.LoadCalls, len(gw.Calls))
			}
		})
	}
	// The production table: its selection step is the real one, which refuses a
	// Terminal without predicates.
	var errOut lockedBuf
	code := Run(context.Background(), []string{"delete"}, io.Discard, &errOut, Deps{Store: testfakes.NewStore(),
		Gateway: &testfakes.Gateway{}, Repositories: &testfakes.Repository{}, Copier: &execfake.Copier{}, Git: &testfakes.GitCheck{}})
	if code != ExitFailure || !strings.Contains(errOut.String(), msgSelectNeedsTerminal) {
		t.Fatalf("production table: exit %d, stderr %q", code, errOut.String())
	}
}

func TestDeleteWithoutItsDependenciesIsAProgrammingError(t *testing.T) { // plan §3.2 step 1b
	for _, tc := range []struct {
		name string
		su   delSetup
	}{{"no repositories", delSetup{noRepos: true}}, {"no copier", delSetup{noCopier: true}}, {"no git check", delSetup{noGit: true}}} {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo", "delete_repo")
			tc.su.store, tc.su.gw, tc.su.batch = store, gw, noBatch(t)
			res := startDelete(t, tc.su).wait()
			if res.code != ExitFailure || res.stdout != "" || res.stderr != crashMessage+"\n" {
				t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
			}
			if store.LoadCalls != 0 || len(gw.Calls) != 0 {
				t.Fatalf("something ran before the check: store reads %d, requests %d", store.LoadCalls, len(gw.Calls))
			}
		})
	}
	// The production table with a Deps that lacks the copier and the git check.
	store, gw := connectedAs(listLogin, "repo", "delete_repo")
	var errOut lockedBuf
	if code := Run(context.Background(), []string{"delete"}, io.Discard, &errOut, Deps{Store: store, Gateway: gw,
		Repositories: &testfakes.Repository{}}); code != ExitFailure || errOut.String() != crashMessage+"\n" {
		t.Fatalf("production table: exit %d, stderr %q", code, errOut.String())
	}
}

// --- permission (AC-02) ------------------------------------------------------

func TestDeleteWithBothPermissionsHasNoUpgrade(t *testing.T) { // AC-02, FR-33
	r := startDelete(t, delSetup{batch: noBatch(t)})
	r.pick(2)
	r.waitPrompts(promptCopyChoice, 1)
	r.in.feed("\n") // cancel
	res := r.wait()
	if res.code != ExitCancelled {
		t.Fatalf("exit %d; stderr:\n%s", res.code, res.stderr)
	}
	if strings.Contains(res.stdout, "delete_repo") || r.gw.CallCount(testfakes.MethodRequestDeviceCode) != 0 {
		t.Fatalf("a delete-permission text or request appeared:\n%s", res.stdout)
	}
	if r.store.SaveCalls != 0 {
		t.Fatal("the store was written")
	}
}

func TestDeleteWithoutRepoStopsBeforeEverything(t *testing.T) { // AC-02, FR-33
	for _, scopes := range [][]string{{"delete_repo"}, {"read:org"}, {}} {
		r := startDelete(t, delSetup{scopes: scopes, batch: noBatch(t)})
		res := r.wait()
		if res.code != ExitFailure || res.stdout != "" {
			t.Fatalf("%v: exit %d, stdout %q", scopes, res.code, res.stdout)
		}
		mustContain(t, res.stderr, "insufficient permission", `"repo"`, `Run "repops login" to connect again.`)
		if n := r.gw.CallCount(testfakes.MethodRequestDeviceCode) + r.gw.CallCount(testfakes.MethodListOwned); n != 0 {
			t.Fatalf("%v: an upgrade or a listing started", scopes)
		}
		r.noRepositoryRequest()
		if len(r.view.bytes()) != 0 {
			t.Fatal("the view was started")
		}
	}
}

// --- the upgrade before the listing (AC-03 to AC-05) -------------------------

// upgradeRig is a store and a gateway for a credential with "repo" only whose
// upgrade is approved as login with scopes, with a one-millisecond poll interval.
func upgradeRig(login string, scopes ...string) (*testfakes.Store, *testfakes.Gateway) {
	store, gw := connectedAs(listLogin, "repo")
	approve(gw, login, scopes...)
	gw.DeviceCodes[0].Code.Interval = time.Millisecond
	gw.Listings = onePage(repoEntries(f5Listed())...)
	return store, gw
}

func TestDeleteUpgradesBeforeTheListingAndHandsOffBothTokens(t *testing.T) { // AC-03, AC-17
	store, gw := upgradeRig(listLogin, "delete_repo", "repo")
	cp := &execfake.Copier{}
	r := startDelete(t, delSetup{store: store, gw: gw, copier: cp, goos: "freebsd", batch: func(batchCall) int { return ExitSuccess }})
	r.pick(2)
	r.ask(promptCopyChoice, 1, "nocopy\n")
	r.ask(deleteConfirmPrompt(2), 1, "2\n")
	res := r.wait()
	if res.code != ExitSuccess {
		t.Fatalf("exit %d; stderr:\n%s", res.code, res.stderr)
	}
	// FR-04 text before the code, then the code, the notice, and only then the dialogue.
	mustContainInOrder(t, res.stdout, `"delete_repo" permission`, "stays granted until you", "revoke", revokeLink,
		verifyURL, userCode, "Delete permission granted for "+listLogin+".", "does not revoke the previous token",
		promptCopyChoice, deleteConfirmPrompt(2))
	// The gateway log: the device flow and its validation come before the first listing page.
	want := []string{testfakes.MethodGetUser, testfakes.MethodRequestDeviceCode, testfakes.MethodPollDeviceToken,
		testfakes.MethodGetUser, testfakes.MethodListOwned}
	if got := gatewayMethods(gw); !slices.Equal(got, want) {
		t.Fatalf("gateway log\n got %v\nwant %v", got, want)
	}
	if scopes := gw.Calls[1].Scopes; !slices.Equal(scopes, []string{"repo", "delete_repo"}) {
		t.Fatalf("the device code asked for %v", scopes)
	}
	if got := gw.Calls[4].Secret.Reveal(); got != loginNewAccess {
		t.Error("the listing did not use the new token")
	}
	assertEntry(t, store, listLogin, loginNewAccess)
	// runBatch gets the upgraded session and the replaced access token.
	calls := r.batchCalls()
	if len(calls) != 1 {
		t.Fatalf("runBatch was called %d times", len(calls))
	}
	c := calls[0].cfg
	if c.Session.Access.Reveal() != loginNewAccess || c.EarlierAccess.Reveal() != sentinelAccess ||
		c.Session.Access.Reveal() == c.EarlierAccess.Reveal() {
		t.Errorf("Session %q, EarlierAccess %q", c.Session.Access, c.EarlierAccess)
	}
	if c.GOOS != "freebsd" || c.Copier != nil {
		t.Errorf("GOOS %q, Copier %v", c.GOOS, c.Copier)
	}
	r.noRepositoryRequest()
	if len(cp.Steps) != 0 {
		t.Fatal("the copier ran")
	}
}

// AC-17 last sentence: the earlier token, raw and encoded, appears in no output of
// a run that redacts it. The real batch runs after an upgrade; the repository
// read fails with a GitHub message that quotes the earlier token three ways.
func TestDeleteRedactsTheEarlierTokenInTheReport(t *testing.T) { // AC-17, AC-31, NFR-02
	store, gw := upgradeRig(listLogin, "delete_repo", "repo")
	// A stored token that the generic token pattern of text.Redact does not know, so
	// only the run's own secrets (the earlier access token among them) can redact it.
	const earlier = "EARLIER-PLAIN-TOKEN-0123456789"
	store.Put(testfakes.StoreAccount, ports.Credential{Login: listLogin, Access: ports.NewSecret(earlier), Refresh: ports.NewSecret(sentinelRefresh)})
	rg := &testfakes.Repository{}
	quoted := "boom " + earlier + " " + text.Redacted + " " + base64Of(earlier) + " " + base64Of("x-access-token:"+earlier)
	rg.Reads = []testfakes.RepoReply{{Err: &ports.UnexpectedError{Status: 422, Step: ports.StepRepositoryRead, Detail: text.Sanitize(quoted)}}}
	// The repository's own name quotes the earlier token: the preview, the progress
	// line and the report must all redact it, not only the report.
	name := "tok-" + earlier
	snaps := []model.RepoSnapshot{{ID: 1, Owner: listLogin, Name: name, Visibility: "PRIVATE"}}
	gw.Listings = onePage(repoEntries(snaps)...)
	r := startDelete(t, delSetup{store: store, gw: gw, repos: rg, snaps: snaps})
	r.pick(1)
	r.ask(promptCopyChoice, 1, "nocopy\n")
	r.ask(deleteConfirmPrompt(1), 1, "1\n")
	res := r.wait()
	for _, form := range []string{earlier, base64Of(earlier), base64Of("x-access-token:" + earlier)} {
		if strings.Contains(res.stdout+res.stderr, form) {
			t.Fatalf("the earlier token appears in the output (%.12s...):\n%s\n%s", form, res.stdout, res.stderr)
		}
	}
	if res.code != ExitFailure {
		t.Fatalf("exit %d; stdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	mustContain(t, res.stdout, text.Redacted)
	if got := delRequests(rg); !slices.Equal(got, []string{"GET " + name}) {
		t.Fatalf("requests %v", got)
	}
	if !strings.Contains(res.stdout, "octo-user/tok-"+text.Redacted) || !strings.Contains(res.stderr, "[1/1] octo-user/tok-"+text.Redacted) {
		t.Fatalf("the name was not redacted in the preview, the progress line and the report:\n%s\n%s", res.stdout, res.stderr)
	}
}

func TestDeleteUpgradeCancelsWithExit4AndStartsNoListing(t *testing.T) { // AC-04, D-039, D-044
	cases := []struct {
		name  string
		setup func(gw *testfakes.Gateway, cancel func())
		want  string
	}{
		{"denied", func(gw *testfakes.Gateway, _ func()) { gw.Polls[0] = testfakes.PollReply{Err: ports.ErrDenied} },
			"authorization was denied on GitHub."},
		{"expired", func(gw *testfakes.Gateway, _ func()) { gw.Polls[0] = testfakes.PollReply{Err: ports.ErrExpired} },
			"the code expired"},
		{"abandoned", func(gw *testfakes.Gateway, _ func()) {
			gw.DeviceCodes[0].Code.ExpiresIn = 20 * time.Millisecond
			gw.DeviceCodes[0].Code.Interval = 40 * time.Millisecond
		}, "the code expired"},
		{"interrupted while waiting", func(gw *testfakes.Gateway, cancel func()) {
			gw.DeviceCodes[0].Code.Interval, gw.DeviceCodes[0].Code.ExpiresIn = time.Hour, 2*time.Hour
			gw.OnCall = func(_ context.Context, m string) error {
				if m == testfakes.MethodRequestDeviceCode {
					cancel()
				}
				return nil
			}
		}, "Interrupted."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := upgradeRig(listLogin, "delete_repo", "repo")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			tc.setup(gw, cancel)
			r := startDelete(t, delSetup{ctx: ctx, store: store, gw: gw, batch: noBatch(t)})
			res := r.wait()
			if res.code != ExitCancelled {
				t.Fatalf("exit %d, want 4; stderr:\n%s", res.code, res.stderr)
			}
			mustContain(t, res.stderr, tc.want, msgDeletionNotStarted)
			if gw.CallCount(testfakes.MethodListOwned) != 0 {
				t.Fatal("a listing request was made")
			}
			r.noRepositoryRequest()
			if store.SaveCalls != 0 {
				t.Fatal("the store was written")
			}
			assertEntry(t, store, listLogin, sentinelAccess)
			if strings.Contains(res.stdout, promptCopyChoice) || len(r.view.bytes()) != 0 {
				t.Fatal("the dialogue or the view started")
			}
		})
	}
}

func TestDeleteUpgradeFailuresAreExit1AndKeepTheEntry(t *testing.T) { // AC-04, UC-01 §4.6
	cases := []struct {
		name   string
		login  string
		scopes []string
		script func(store *testfakes.Store, gw *testfakes.Gateway)
		want   string
	}{
		{"other account", "M", []string{"delete_repo", "repo"}, nil, "is not the connected account (" + listLogin + ")"},
		{"delete_repo not granted", listLogin, []string{"repo"}, nil, `did not grant the "delete_repo" permission`},
		{"repo not granted", listLogin, []string{"delete_repo"}, nil, `did not grant the "repo" permission`},
		{"rejected new token", listLogin, []string{"delete_repo", "repo"}, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[1] = testfakes.UserReply{Err: ports.ErrRejected}
		}, "GitHub rejected the new credential."},
		{"keychain write fails", listLogin, []string{"delete_repo", "repo"}, func(s *testfakes.Store, _ *testfakes.Gateway) {
			s.SaveErr = errors.New("raw keychain failure " + loginNewAccess)
		}, "could not be saved"},
		{"network at validation", listLogin, []string{"delete_repo", "repo"}, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[1] = testfakes.UserReply{Err: &ports.NetworkError{Step: ports.StepValidation}}
		}, "network error during the credential validation"},
		{"rate limit at validation", listLogin, []string{"delete_repo", "repo"}, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[1] = testfakes.UserReply{Err: &ports.RateLimitError{Step: ports.StepValidation}}
		}, "rate limit reached"},
		{"403 at validation", listLogin, []string{"delete_repo", "repo"}, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[1] = testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 403, Detail: text.Sanitize("SAML enforced")}}
		}, "access restricted by GitHub: SAML enforced"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := upgradeRig(tc.login, tc.scopes...)
			if tc.script != nil {
				tc.script(store, gw)
			}
			r := startDelete(t, delSetup{store: store, gw: gw, batch: noBatch(t)})
			res := r.wait()
			if res.code != ExitFailure {
				t.Fatalf("exit %d, want 1; stderr:\n%s", res.code, res.stderr)
			}
			mustContain(t, res.stderr, tc.want, msgDeletionNotStarted)
			if strings.Contains(res.stderr, "raw keychain failure") {
				t.Fatal("the raw store error was shown")
			}
			if gw.CallCount(testfakes.MethodListOwned) != 0 {
				t.Fatal("a listing request was made")
			}
			r.noRepositoryRequest()
			assertEntry(t, store, listLogin, sentinelAccess)
		})
	}
}

func TestDeleteInterruptAfterTheUpgradeWriteCancelsBeforeTheListing(t *testing.T) { // AC-05, S-3, D-043
	store, gw := upgradeRig(listLogin, "delete_repo", "repo")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store.OnSave = cancel
	r := startDelete(t, delSetup{ctx: ctx, store: store, gw: gw, batch: noBatch(t)})
	res := r.wait()
	if res.code != ExitCancelled {
		t.Fatalf("exit %d, want 4; stderr:\n%s", res.code, res.stderr)
	}
	if want := "repops delete: " + msgUpgradeInterrupted + "\n"; res.stderr != want {
		t.Fatalf("stderr %q, want %q", res.stderr, want)
	}
	mustContain(t, res.stderr, "granted and stored", "no repository or folder was changed", revokeLink)
	mustContain(t, res.stdout, "Delete permission granted for "+listLogin+".")
	assertEntry(t, store, listLogin, loginNewAccess) // the credential is complete
	if gw.CallCount(testfakes.MethodListOwned) != 0 {
		t.Fatal("a listing request was made")
	}
	r.noRepositoryRequest()
}

func TestDeleteInterruptDuringTheListingAfterTheUpgradeIsExit1(t *testing.T) { // AC-05, D-046
	store, gw := upgradeRig(listLogin, "delete_repo", "repo")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gw.OnCall = func(c context.Context, m string) error {
		if m == testfakes.MethodListOwned {
			cancel()
			return c.Err()
		}
		return nil
	}
	r := startDelete(t, delSetup{ctx: ctx, store: store, gw: gw, batch: noBatch(t)})
	res := r.wait()
	if res.code != ExitFailure {
		t.Fatalf("exit %d, want 1 (D-046); stderr:\n%s", res.code, res.stderr)
	}
	assertEntry(t, store, listLogin, loginNewAccess)
	r.noRepositoryRequest()
}

// base64Of is the standard base64 of s.
func base64Of(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
