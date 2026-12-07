package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// Capability-level tests (D-040, QA-S01): a fake caller command stands in
// for the UC-02 listing, the UC-04 visibility change and the UC-05
// deletion. It runs the guard, then (for visibility/deletion) the
// pre-preview check and, when needed, the delete-permission upgrade, and
// only then records one "repository request" with the token it would use.

const (
	accessRefreshedAccess  = "gho_SENTINELGUARDREFRESHED012345"
	accessRefreshedRefresh = "ghr_SENTINELGUARDREFRESHED012345"
	opList                 = auth.Operation(0) // guard only (UC-02 listing)
)

var accessSentinels = []string{accessRefreshedAccess, accessRefreshedRefresh}

// repoRequest is what the fake caller "sent" after the capabilities passed.
type repoRequest struct {
	command string
	token   string // revealed only for comparison; never printed
}

type fakeCaller struct {
	requests []repoRequest
}

func (f *fakeCaller) command(deps Deps, name string, op auth.Operation) command {
	return command{name: name, summary: "test-only fake caller", help: "test-only\n",
		run: func(ctx context.Context, stdout, stderr io.Writer) int {
			s, err := requireConnection(ctx, deps, name, stderr)
			if err != nil {
				// The interrupt exit code belongs to UC-02/UC-03 (spec §12);
				// tests do not assert it.
				return ExitFailure
			}
			if op != opList {
				p, ok := checkPermission(s, op, name, stderr)
				if !ok {
					return ExitFailure
				}
				if p == auth.PermissionNeedsUpgrade {
					granted, code, ok := requestDeletePermission(ctx, deps, s, name, stdout, stderr)
					if !ok {
						return code
					}
					s = granted
				}
			}
			f.requests = append(f.requests, repoRequest{command: name, token: s.Access.Reveal()})
			return ExitSuccess
		}}
}

type callerRun struct {
	code           int
	stdout, stderr string
	requests       []repoRequest
}

// execCaller runs the fake caller for op through cli.run, so the crash
// handler applies (AC-29). Call it inside a synctest bubble.
func execCaller(t *testing.T, ctx context.Context, store *testfakes.Store, gw ports.GitHubGateway, op auth.Operation) callerRun {
	t.Helper()
	deps := Deps{Store: store, Gateway: gw, GOOS: "windows"}
	f := &fakeCaller{}
	name := map[auth.Operation]string{opList: "fake-list", auth.OpVisibility: "fake-visibility", auth.OpDelete: "fake-delete"}[op]
	var out, errOut bytes.Buffer
	code := run(ctx, []string{name}, &out, &errOut, append(defaultCommands(deps), f.command(deps, name, op)))
	r := callerRun{code: code, stdout: out.String(), stderr: errOut.String(), requests: f.requests}
	assertNoLoginSecret(t, r.stdout+r.stderr)
	for _, s := range accessSentinels {
		if strings.Contains(r.stdout+r.stderr, s) {
			t.Fatalf("output leaks a secret:\n%s", r.stdout+r.stderr)
		}
	}
	assertNoRawControl(t, r.stdout+r.stderr)
	return r
}

func expiringEntry(login string, left time.Duration) ports.Credential {
	c := sentinelCredential(login)
	c.AccessExpiresAt = time.Now().Add(left).UTC()
	return c
}

func refreshReply() testfakes.TokenReply {
	return testfakes.TokenReply{Tokens: ports.TokenSet{Access: ports.NewSecret(accessRefreshedAccess),
		Refresh: ports.NewSecret(accessRefreshedRefresh), AccessExpiresIn: 8 * time.Hour}}
}

func user(login string, scopes ...string) testfakes.UserReply {
	return testfakes.UserReply{User: ports.User{Login: login, Scopes: scopes}}
}

func (r callerRun) assertNoRepoRequest(t *testing.T) {
	t.Helper()
	if len(r.requests) != 0 {
		t.Fatalf("a repository request was sent: %d", len(r.requests))
	}
}

func (r callerRun) assertProceeded(t *testing.T, token string) {
	t.Helper()
	if r.code != ExitSuccess || len(r.requests) != 1 {
		t.Fatalf("exit = %d, requests = %d; stderr:\n%s", r.code, len(r.requests), r.stderr)
	}
	if r.requests[0].token != token {
		t.Fatal("the repository request did not use the expected token")
	}
}

func assertEntry(t *testing.T, store *testfakes.Store, login, access string) {
	t.Helper()
	if accounts := store.Accounts(); len(accounts) != 1 {
		t.Fatalf("entries = %v, want exactly one", accounts)
	}
	c, err := store.Load()
	if err != nil || c.Login != login || c.Access.Reveal() != access {
		t.Fatalf("stored login %q, err %v (access matches: %v); want %q", c.Login, err, c.Access.Reveal() == access, login)
	}
}

// --- Guard ---

func TestGuardNotConnected(t *testing.T) { // AC-12
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		r := execCaller(t, context.Background(), store, gw, opList)
		if r.code != ExitFailure || r.stdout != "" {
			t.Fatalf("exit = %d, stdout = %q", r.code, r.stdout)
		}
		mustContain(t, r.stderr, "repops fake-list: not connected to GitHub", `Run "repops login" to connect.`)
		r.assertNoRepoRequest(t)
		if len(gw.Calls) != 0 {
			t.Fatalf("gateway requests = %d", len(gw.Calls))
		}
	})
}

func TestGuardAfterLogout(t *testing.T) { // AC-25 (guard clause)
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, sentinelCredential("L"))
		if code, _, _ := execLogout(t, store, "windows"); code != ExitSuccess {
			t.Fatalf("logout exit = %d", code)
		}
		r := execCaller(t, context.Background(), store, gw, opList)
		if r.code != ExitFailure {
			t.Fatalf("exit = %d", r.code)
		}
		mustContain(t, r.stderr, "not connected to GitHub")
		r.assertNoRepoRequest(t)
	})
}

func TestGuardKeychainProblems(t *testing.T) { // AC-40, AC-41, AC-45
	cases := []struct {
		name  string
		setup func(s *testfakes.Store)
		want  []string
	}{
		{"unparseable", func(s *testfakes.Store) { s.LoadErr = ports.ErrUnreadable },
			[]string{"the stored credential is unreadable.", `Run "repops login" to connect again.`}},
		{"no access token", func(s *testfakes.Store) { s.Put(testfakes.StoreAccount, ports.Credential{Login: "L"}) },
			[]string{"the stored credential is unreadable.", `Run "repops login" to connect again.`}},
		{"unavailable", func(s *testfakes.Store) { s.LoadErr = &ports.UnavailableError{Component: "Linux Secret Service"} },
			[]string{"no system keychain is available (Linux Secret Service).", "never stores credentials in files"}},
		{"refused", func(s *testfakes.Store) { s.LoadErr = ports.ErrAccessRefused },
			[]string{"refused access (locked or denied)", "Unlock it"}},
		{"other read error", func(s *testfakes.Store) { s.LoadErr = errors.New("raw failure " + sentinelAccess) },
			[]string{"the system keychain could not be read.", "Run the command again."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				tc.setup(store)
				r := execCaller(t, context.Background(), store, gw, opList)
				if r.code != ExitFailure {
					t.Fatalf("exit = %d", r.code)
				}
				mustContain(t, r.stderr, tc.want...)
				r.assertNoRepoRequest(t)
				if len(gw.Calls) != 0 {
					t.Fatal("a GitHub request was sent")
				}
			})
		})
	}
}

func TestGuardRefreshIsSilentAndStoredFirst(t *testing.T) { // AC-13, S-9
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, expiringEntry("L", 20*time.Minute))
		gw.Refreshes = []testfakes.TokenReply{refreshReply()}
		gw.Users = []testfakes.UserReply{user("L", "repo")}
		r := execCaller(t, context.Background(), store, gw, opList)
		r.assertProceeded(t, accessRefreshedAccess)
		if r.stdout != "" || r.stderr != "" {
			t.Fatalf("a refresh must be silent; stdout %q, stderr %q", r.stdout, r.stderr)
		}
		assertEntry(t, store, "L", accessRefreshedAccess)
	})
}

func TestGuardFailures(t *testing.T) { // AC-14, AC-15, AC-36, AC-52, AC-54, AC-56 (401)
	reset := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)
	evil := "Resource protected\x1b[2J\r\n\U0000202E " + ports.Redacted // the adapter redacts echoed tokens
	cases := []struct {
		name   string
		entry  func() ports.Credential
		script func(store *testfakes.Store, gw *testfakes.Gateway)
		want   []string
		absent []string
	}{
		{"refresh rejected", func() ports.Credential { return expiringEntry("L", time.Minute) }, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Refreshes = []testfakes.TokenReply{{Err: ports.ErrRejected}}
		}, []string{"GitHub rejected the stored credential", `Run "repops login" to connect again.`}, nil},
		{"refresh saved fails", func() ports.Credential { return expiringEntry("L", time.Minute) }, func(s *testfakes.Store, gw *testfakes.Gateway) {
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			s.SaveErr = errors.New("raw keychain failure " + accessRefreshedAccess)
		}, []string{"renewed credential could not be saved: the system keychain reported an error", "The previously stored credential is no longer valid.",
			`Run "repops login" to connect again.`}, []string{"raw keychain failure"}},
		{"refresh save refused", func() ports.Credential { return expiringEntry("L", time.Minute) }, func(s *testfakes.Store, gw *testfakes.Gateway) { // QA-V24
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			s.SaveErr = ports.ErrAccessRefused
		}, []string{"renewed credential could not be saved: the system keychain refused access (locked or denied)", "The previously stored credential is no longer valid.",
			`Run "repops login" to connect again.`}, []string{"Unlock it and run the command again."}},
		{"refresh save unavailable", func() ports.Credential { return expiringEntry("L", time.Minute) }, func(s *testfakes.Store, gw *testfakes.Gateway) { // QA-V24
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			s.SaveErr = &ports.UnavailableError{Component: "Linux Secret Service"}
		}, []string{"renewed credential could not be saved: no system keychain is available (Linux Secret Service)", "The previously stored credential is no longer valid.",
			`Run "repops login" to connect again.`}, []string{"never stores credentials in files"}},
		{"401", func() ports.Credential { return sentinelCredential("L") }, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
		}, []string{"GitHub rejected the stored credential", `Run "repops login" to connect again.`}, nil},
		{"refresh 5xx then 401", func() ports.Credential { return expiringEntry("L", time.Minute) }, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Refreshes = []testfakes.TokenReply{{Err: &ports.UnexpectedError{Step: ports.StepRefresh, Status: 502}}}
			gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
		}, []string{"GitHub rejected the stored credential"}, nil},
		{"network", func() ports.Credential { return sentinelCredential("L") }, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{Err: &ports.NetworkError{Step: ports.StepValidation}}}
		}, []string{"network error during the credential validation.", "Check your network connection"}, nil},
		{"5xx", func() ports.Credential { return sentinelCredential("L") }, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 503}}}
		}, []string{"GitHub server error during the credential validation (HTTP 503)."}, nil},
		{"rate limit with reset", func() ports.Credential { return sentinelCredential("L") }, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{Err: &ports.RateLimitError{Step: ports.StepValidation, ResetAt: reset}}}
		}, []string{"rate limit reached", "resets at 2027-01-15T08:00:00Z", "after the limit resets"}, nil},
		{"rate limit without reset", func() ports.Credential { return sentinelCredential("L") }, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{Err: &ports.RateLimitError{Step: ports.StepValidation}}}
		}, []string{"rate limit reached"}, []string{"resets at", "retry after"}},
		{"403", func() ports.Credential { return sentinelCredential("L") }, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 403, Detail: text.Sanitize(evil)}}}
		}, []string{"access restricted by GitHub: " + text.Sanitize(evil).String(), "single sign-on"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, tc.entry())
				tc.script(store, gw)
				if len(gw.Users) == 0 {
					gw.Users = []testfakes.UserReply{user("L", "repo")}
				}
				gw.Users = append(gw.Users, user("L", "repo")) // a re-send would succeed; it must not happen
				r := execCaller(t, context.Background(), store, gw, opList)
				if r.code != ExitFailure || r.stdout != "" {
					t.Fatalf("exit = %d, stdout %q", r.code, r.stdout)
				}
				mustContain(t, r.stderr, tc.want...)
				for _, a := range tc.absent {
					if strings.Contains(r.stderr, a) {
						t.Fatalf("%q must not appear:\n%s", a, r.stderr)
					}
				}
				r.assertNoRepoRequest(t)
				if n := gw.CallCount(testfakes.MethodGetUser); n > 1 {
					t.Fatalf("GET /user sent %d times: no re-send", n)
				}
			})
		})
	}
}

func TestGuardRefreshFailureContinues(t *testing.T) { // AC-16, AC-56
	for _, f := range []error{
		&ports.NetworkError{Step: ports.StepRefresh},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 500},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 200, Detail: text.Sanitize("malformed response body")},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 307},
		&ports.RateLimitError{Step: ports.StepRefresh, Secondary: true, RetryAfter: time.Minute},
	} {
		t.Run(f.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringEntry("L", 30*time.Minute))
				gw.Refreshes = []testfakes.TokenReply{{Err: f}}
				gw.Users = []testfakes.UserReply{user("L", "repo")}
				r := execCaller(t, context.Background(), store, gw, opList)
				r.assertProceeded(t, sentinelAccess)
				if r.stdout != "" || r.stderr != "" || store.SaveCalls != 0 {
					t.Fatalf("stdout %q, stderr %q, saves %d", r.stdout, r.stderr, store.SaveCalls)
				}
			})
		})
	}
}

func TestGuardInterruptBeforeTheRefreshWrite(t *testing.T) { // AC-35
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, expiringEntry("L", time.Minute))
		gw.Refreshes = []testfakes.TokenReply{refreshReply()}
		gw.Users = []testfakes.UserReply{user("L", "repo")}
		ctx, cancel := context.WithCancel(context.Background())
		gw.OnCall = func(_ context.Context, m string) error {
			if m == testfakes.MethodRefreshToken {
				cancel()
			}
			return nil
		}
		r := execCaller(t, ctx, store, gw, opList) // exit code not asserted (spec §12)
		r.assertNoRepoRequest(t)
		mustContain(t, r.stderr, "Interrupted before any repository was read or changed.")
		assertEntry(t, store, "L", accessRefreshedAccess)
		if c, _ := store.Load(); c.Refresh.Reveal() != accessRefreshedRefresh {
			t.Fatal("the stored pair is incomplete")
		}
	})
}

func TestGuardRenamedLogin(t *testing.T) { // AC-39, AC-55
	for _, saveFails := range []bool{false, true} {
		t.Run(fmt.Sprintf("re-key fails=%v", saveFails), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, sentinelCredential("L"))
				gw.Users = []testfakes.UserReply{user("L2", "repo")}
				if saveFails {
					store.SaveErr = ports.ErrWriteFailed
				}
				r := execCaller(t, context.Background(), store, gw, opList)
				r.assertProceeded(t, sentinelAccess)
				want := "L2"
				if saveFails {
					want = "L"
				}
				assertEntry(t, store, want, sentinelAccess)
			})
		})
	}
	t.Run("failing write carries a refreshed pair", func(t *testing.T) { // AC-55 -> AC-15
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, expiringEntry("L", time.Minute))
			store.SaveErr = ports.ErrWriteFailed
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			gw.Users = []testfakes.UserReply{user("L2", "repo")}
			r := execCaller(t, context.Background(), store, gw, opList)
			if r.code != ExitFailure {
				t.Fatalf("exit = %d", r.code)
			}
			mustContain(t, r.stderr, "renewed credential could not be saved")
			r.assertNoRepoRequest(t)
		})
	})
}

func TestGuardTokenOnlyEntry(t *testing.T) { // AC-47
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, ports.Credential{Login: "L", Access: ports.NewSecret(sentinelAccess)})
		gw.Users = []testfakes.UserReply{user("L", "repo")}
		r := execCaller(t, context.Background(), store, gw, opList)
		r.assertProceeded(t, sentinelAccess)
		if gw.CallCount(testfakes.MethodRefreshToken) != 0 {
			t.Fatal("a refresh was sent")
		}
	})
}

// panicRefresh panics with a secret in the panic value during the refresh.
type panicRefresh struct{ testfakes.Gateway }

func (p *panicRefresh) RefreshToken(context.Context, ports.Secret) (ports.TokenSet, error) {
	panic("boom " + accessRefreshedAccess + " " + sentinelRefresh)
}

func TestGuardPanicDuringRefreshShowsNoSecret(t *testing.T) { // AC-29 (forced panic during refresh)
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &panicRefresh{}
		store.Put(testfakes.StoreAccount, expiringEntry("L", time.Minute))
		r := execCaller(t, context.Background(), store, gw, opList) // asserts no sentinel
		if r.code != ExitFailure || !strings.Contains(r.stderr, crashMessage) {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		r.assertNoRepoRequest(t)
		assertEntry(t, store, "L", sentinelAccess)
	})
}

// --- Permission check (§4.5) ---

func TestPermissionCheckPasses(t *testing.T) { // AC-17, AC-22
	cases := []struct {
		name   string
		op     auth.Operation
		scopes []string
	}{
		{"visibility with repo", auth.OpVisibility, []string{"repo"}},
		{"deletion with repo and delete_repo", auth.OpDelete, []string{"delete_repo", "repo"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, sentinelCredential("L"))
				gw.Users = []testfakes.UserReply{user("L", tc.scopes...)}
				r := execCaller(t, context.Background(), store, gw, tc.op)
				r.assertProceeded(t, sentinelAccess)
				if strings.Contains(r.stdout, "delete_repo") || gw.CallCount(testfakes.MethodRequestDeviceCode) != 0 {
					t.Fatalf("a delete-permission request or text appeared:\n%s", r.stdout)
				}
			})
		})
	}
}

func TestPermissionCheckLacksRepo(t *testing.T) { // AC-18, S-18
	for _, op := range []auth.Operation{auth.OpVisibility, auth.OpDelete} {
		t.Run(op.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, sentinelCredential("L"))
				gw.Users = []testfakes.UserReply{user("L", "delete_repo", "read:org")}
				r := execCaller(t, context.Background(), store, gw, op)
				if r.code != ExitFailure {
					t.Fatalf("exit = %d", r.code)
				}
				mustContain(t, r.stderr, "insufficient permission", `"repo"`, `Run "repops login" to connect again.`)
				r.assertNoRepoRequest(t)
				if gw.CallCount(testfakes.MethodRequestDeviceCode) != 0 {
					t.Fatal("an upgrade started")
				}
			})
		})
	}
}

// --- Delete-permission upgrade (§4.6) ---

// upgradeScript: an entry for L with "repo" only (validated by the guard),
// and an upgrade device flow approved as login with scopes.
func upgradeScript(login string, scopes ...string) (*testfakes.Store, *testfakes.Gateway) {
	store, gw := testfakes.NewStore(), &testfakes.Gateway{}
	store.Put(testfakes.StoreAccount, sentinelCredential("L"))
	gw.Users = []testfakes.UserReply{user("L", "repo")}
	approve(gw, login, scopes...)
	return store, gw
}

func TestUpgradeGranted(t *testing.T) { // AC-19, AC-20
	synctest.Test(t, func(t *testing.T) {
		store, gw := upgradeScript("L", "delete_repo", "repo")
		r := execCaller(t, context.Background(), store, gw, auth.OpDelete)
		r.assertProceeded(t, loginNewAccess)
		mustContainInOrder(t, r.stdout,
			`"delete_repo" permission`, "stays granted until you", "revoke", revokeLink,
			verifyURL, "signed in to GitHub as L", userCode, "Only enter codes that you started yourself in RepOps.",
			"Delete permission granted for L.", "does not revoke the previous token", "stay valid until they expire", revokeLink)
		if scopes := gw.Calls[1].Scopes; gw.Calls[1].Method != testfakes.MethodRequestDeviceCode || !slices.Equal(scopes, []string{"repo", "delete_repo"}) {
			t.Fatalf("upgrade request %s scopes %v, want repo delete_repo", gw.Calls[1].Method, scopes)
		}
		assertEntry(t, store, "L", loginNewAccess)
		if r.stderr != "" {
			t.Fatalf("stderr = %q", r.stderr)
		}
	})
}

func TestUpgradeCancelled(t *testing.T) { // AC-21, AC-34 (upgrade)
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
			gw.DeviceCodes[0].Code.ExpiresIn = 8 * time.Second
			gw.Polls[0] = testfakes.PollReply{Result: ports.PollResult{Status: ports.PollPending}}
		}, "the code expired"},
		{"interrupted while waiting", func(gw *testfakes.Gateway, cancel func()) {
			gw.Polls = slices.Insert(gw.Polls, 0, testfakes.PollReply{Result: ports.PollResult{Status: ports.PollPending}})
			time.AfterFunc(7*time.Second, cancel)
		}, "Interrupted."},
		{"interrupted before the write", func(gw *testfakes.Gateway, cancel func()) {
			gets := 0
			gw.OnCall = func(_ context.Context, m string) error {
				if m == testfakes.MethodGetUser {
					if gets++; gets == 2 { // the upgrade's validation, not the guard's
						cancel()
					}
				}
				return nil
			}
		}, "Interrupted."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := upgradeScript("L", "delete_repo", "repo")
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				tc.setup(gw, cancel)
				r := execCaller(t, ctx, store, gw, auth.OpDelete)
				if r.code != ExitCancelled {
					t.Fatalf("exit = %d, want %d; stderr:\n%s", r.code, ExitCancelled, r.stderr)
				}
				mustContain(t, r.stderr, tc.want, "The deletion was not started and your stored credential was not changed.")
				r.assertNoRepoRequest(t)
				if store.SaveCalls != 0 {
					t.Fatal("the store was written")
				}
				assertEntry(t, store, "L", sentinelAccess)
			})
		})
	}
}

func TestUpgradeFailures(t *testing.T) { // AC-23, AC-24, AC-46, AC-49, AC-59, AC-62, AC-63
	evil := "SAML\x1b[31m enforced\r\n\U0000202E " + ports.Redacted
	cases := []struct {
		name   string
		login  string
		scopes []string
		script func(store *testfakes.Store, gw *testfakes.Gateway)
		want   []string
	}{
		{"other account", "M", []string{"delete_repo", "repo"}, nil, []string{
			"the GitHub account that authorized RepOps (M) is not the connected account (L).",
			"Account M has now authorized RepOps with permission to delete repositories.",
			"sign in to GitHub as M", revokeLink, "authorize as L"}},
		{"delete_repo not granted", "L", []string{"repo"}, nil, []string{"insufficient permission", `did not grant the "delete_repo" permission`}},
		{"repo not granted", "L", []string{"delete_repo"}, nil, []string{"insufficient permission", `did not grant the "repo" permission`}}, // AC-62, QA-V25 (ii)
		{"save fails", "L", []string{"delete_repo", "repo"}, func(s *testfakes.Store, _ *testfakes.Gateway) {
			s.SaveErr = errors.New("raw keychain failure " + loginNewAccess)
		}, []string{"could not be saved: the system keychain reported an error"}},
		{"network at device code", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.DeviceCodes[0] = testfakes.DeviceCodeReply{Err: &ports.NetworkError{Step: ports.StepDeviceCode}}
		}, []string{"network error during the device code request"}},
		{"network at poll", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Polls[0] = testfakes.PollReply{Err: &ports.NetworkError{Step: ports.StepPoll}}
		}, []string{"network error during the authorization check"}},
		{"network at validation", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[1] = testfakes.UserReply{Err: &ports.NetworkError{Step: ports.StepValidation}}
		}, []string{"network error during the credential validation"}},
		{"403 at validation", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[1] = testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 403, Detail: text.Sanitize(evil)}}
		}, []string{"access restricted by GitHub: " + text.Sanitize(evil).String()}},
		{"new token rejected", "L", nil, func /* AC-63 */ (_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[1] = testfakes.UserReply{Err: ports.ErrRejected}
		}, []string{"GitHub rejected the new credential."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				scopes := tc.scopes
				if scopes == nil {
					scopes = []string{"delete_repo", "repo"}
				}
				store, gw := upgradeScript(tc.login, scopes...)
				if tc.script != nil {
					tc.script(store, gw)
				}
				r := execCaller(t, context.Background(), store, gw, auth.OpDelete)
				if r.code != ExitFailure {
					t.Fatalf("exit = %d, want %d; stderr:\n%s", r.code, ExitFailure, r.stderr)
				}
				mustContain(t, r.stderr, append(tc.want, "The deletion was not started")...)
				if strings.Contains(r.stderr, "raw keychain failure") {
					t.Fatal("raw store error shown")
				}
				r.assertNoRepoRequest(t)
				assertEntry(t, store, "L", sentinelAccess)
			})
		})
	}
}

func TestUpgradeWordingMatchesGrantedScopes(t *testing.T) { // QA-V25 (i), (ii)
	t.Run("other account without delete_repo", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, gw := upgradeScript("M", "repo")
			r := execCaller(t, context.Background(), store, gw, auth.OpDelete)
			if r.code != ExitFailure {
				t.Fatalf("exit = %d", r.code)
			}
			mustContain(t, r.stderr, "is not the connected account (L)", "Account M has now authorized RepOps on GitHub.", "sign in to GitHub as M", revokeLink)
			if strings.Contains(r.stderr, "permission to delete") {
				t.Fatalf("claims M granted delete permission although GitHub did not report it:\n%s", r.stderr)
			}
			assertEntry(t, store, "L", sentinelAccess)
		})
	})
	t.Run("repo missing does not blame delete_repo", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, gw := upgradeScript("L", "delete_repo")
			r := execCaller(t, context.Background(), store, gw, auth.OpDelete)
			if strings.Contains(r.stderr, `did not grant the "delete_repo"`) {
				t.Fatalf("wrong scope named:\n%s", r.stderr)
			}
		})
	})
}

func TestUpgradeSanitizesTheConnectedLogin(t *testing.T) { // QA-V27 (L07, L09)
	evil := "L\x1b[2J\U0000202E"
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, sentinelCredential(evil))
		gw.Users = []testfakes.UserReply{user(evil, "repo")}
		approve(gw, evil, "delete_repo", "repo")
		r := execCaller(t, context.Background(), store, gw, auth.OpDelete) // asserts no raw control
		safe := text.Sanitize(evil).String()
		mustContainInOrder(t, r.stdout, "signed in to GitHub as "+safe+",", "Delete permission granted for "+safe+".")
	})
}

func TestUpgradeRateLimit(t *testing.T) { // AC-58
	reset := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)
	for _, withReset := range []bool{true, false} {
		rl := func(step ports.Step) *ports.RateLimitError {
			if withReset {
				return &ports.RateLimitError{Step: step, ResetAt: reset}
			}
			return &ports.RateLimitError{Step: step}
		}
		cases := []struct {
			name   string
			script func(gw *testfakes.Gateway)
			last   string
		}{
			{"device code", func(gw *testfakes.Gateway) {
				gw.DeviceCodes[0] = testfakes.DeviceCodeReply{Err: rl(ports.StepDeviceCode)}
			}, testfakes.MethodRequestDeviceCode},
			{"poll", func(gw *testfakes.Gateway) { gw.Polls[0] = testfakes.PollReply{Err: rl(ports.StepPoll)} }, testfakes.MethodPollDeviceToken},
			{"validation", func(gw *testfakes.Gateway) { gw.Users[1] = testfakes.UserReply{Err: rl(ports.StepValidation)} }, testfakes.MethodGetUser},
		}
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/reset=%v", tc.name, withReset), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					store, gw := upgradeScript("L", "delete_repo", "repo")
					tc.script(gw)
					r := execCaller(t, context.Background(), store, gw, auth.OpDelete)
					if r.code != ExitFailure {
						t.Fatalf("exit = %d, want %d (not a cancellation)", r.code, ExitFailure)
					}
					mustContain(t, r.stderr, "rate limit reached", "The deletion was not started")
					if strings.Contains(r.stderr, "2027-01-15T08:00:00Z") != withReset {
						t.Fatalf("reset time shown wrongly (want shown: %v):\n%s", withReset, r.stderr)
					}
					if last := gw.Calls[len(gw.Calls)-1].Method; last != tc.last {
						t.Fatalf("last request %s, want %s: nothing may follow the rate-limited one", last, tc.last)
					}
					r.assertNoRepoRequest(t)
					assertEntry(t, store, "L", sentinelAccess)
				})
			})
		}
	}
}

func TestUpgradeInterruptInsideTheWriteIsGranted(t *testing.T) { // AC-57 (upgrade)
	synctest.Test(t, func(t *testing.T) {
		store, gw := upgradeScript("L", "delete_repo", "repo")
		ctx, cancel := context.WithCancel(context.Background())
		store.OnSave = cancel
		r := execCaller(t, ctx, store, gw, auth.OpDelete)
		mustContain(t, r.stdout, "Delete permission granted for L.")
		assertEntry(t, store, "L", loginNewAccess)
	})
}

func TestUpgradeSanitizesLogins(t *testing.T) { // NFR-08, S-17
	evil := "M\x1b[2J\U0000202E"
	synctest.Test(t, func(t *testing.T) {
		store, gw := upgradeScript(evil, "delete_repo", "repo")
		r := execCaller(t, context.Background(), store, gw, auth.OpDelete) // asserts no raw control
		mustContain(t, r.stderr, "("+text.Sanitize(evil).String()+")")
	})
}
