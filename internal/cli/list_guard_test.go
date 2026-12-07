package cli

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// End-to-end re-verification of FR-03, FR-32 and FR-33 through "repops
// list" (D-040, spec AC-18..AC-25), plus the crash path (AC-36). Every test
// enters through cli.Run with fakes only at the ports.

func assertNoListingRequest(t *testing.T, gw *testfakes.Gateway) {
	t.Helper()
	if n := gw.CallCount(testfakes.MethodListOwned); n != 0 {
		t.Fatalf("listing requests = %d, want 0 (guard first, FR-03)", n)
	}
}

func (r listRun) assertGuardFailure(t *testing.T, want ...string) {
	t.Helper()
	if r.code != ExitFailure || r.stdout != "" {
		t.Fatalf("exit = %d, stdout = %q; stderr:\n%s", r.code, r.stdout, r.stderr)
	}
	mustContain(t, r.stderr, want...)
}

func TestListGuardNoUsableCredential(t *testing.T) { // AC-18, FR-03
	cases := []struct {
		name  string
		setup func(s *testfakes.Store)
		want  []string
	}{
		{"no stored credential", func(*testfakes.Store) {},
			[]string{"repops list: not connected to GitHub", `Run "repops login" to connect.`}},
		{"unreadable entry", func(s *testfakes.Store) { s.LoadErr = ports.ErrUnreadable },
			[]string{"repops list: the stored credential is unreadable.", msgConnectAgain}},
		{"keychain unavailable", func(s *testfakes.Store) { s.LoadErr = &ports.UnavailableError{Component: "Linux Secret Service"} },
			[]string{"repops list: no system keychain is available (Linux Secret Service).", "never stores credentials in files"}},
		{"keychain refused", func(s *testfakes.Store) { s.LoadErr = ports.ErrAccessRefused },
			[]string{"refused access (locked or denied)", "Unlock it"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			tc.setup(store)
			r := list(t, store, gw)
			r.assertGuardFailure(t, tc.want...)
			if len(gw.Calls) != 0 {
				t.Fatalf("GitHub requests = %d, want 0", len(gw.Calls))
			}
		})
	}
}

func TestListGuardCredentialRejected(t *testing.T) { // AC-19, FR-03
	t.Run("refresh rejected", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, expiringEntry(listLogin, time.Minute))
			gw.Refreshes = []testfakes.TokenReply{{Err: ports.ErrRejected}}
			r := list(t, store, gw)
			r.assertGuardFailure(t, "GitHub rejected the stored credential", msgConnectAgain)
			assertNoListingRequest(t, gw)
		})
	})
	t.Run("GET /user 401", func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{Users: []testfakes.UserReply{{Err: ports.ErrRejected}}}
		store.Put(testfakes.StoreAccount, sentinelCredential(listLogin))
		r := list(t, store, gw)
		r.assertGuardFailure(t, "GitHub rejected the stored credential", msgConnectAgain)
		assertNoListingRequest(t, gw)
	})
}

func TestListGuardGitHubFailures(t *testing.T) { // AC-20, D-043, BR-18
	reset := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		err  error
		want []string
	}{
		{"rate limit", &ports.RateLimitError{Step: ports.StepValidation, ResetAt: reset},
			[]string{"rate limit reached", "resets at 2027-01-15T08:00:00Z", msgAfterReset}},
		{"403 not a rate limit", &ports.UnexpectedError{Step: ports.StepValidation, Status: 403,
			Detail: text.Sanitize("blocked\x1b[2J " + ports.Redacted)},
			[]string{`access restricted by GitHub: blocked\x1b[2J`, msgCheckAccess}},
		{"network error", &ports.NetworkError{Step: ports.StepValidation}, []string{"network error", msgCheckNetwork}},
		{"5xx", &ports.UnexpectedError{Step: ports.StepValidation, Status: 502}, []string{"(HTTP 502)", msgRunAgain}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{Users: []testfakes.UserReply{{Err: tc.err}}}
			store.Put(testfakes.StoreAccount, sentinelCredential(listLogin))
			r := list(t, store, gw)
			r.assertGuardFailure(t, tc.want...)
			assertNoListingRequest(t, gw)
			if n := gw.CallCount(testfakes.MethodGetUser); n != 1 {
				t.Fatalf("GET /user requests = %d, want 1 (never re-sent)", n)
			}
		})
	}
}

func TestListAfterLogout(t *testing.T) { // AC-21, FR-32, FR-03
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = listPages(2, 2)
	r := list(t, store, gw)
	r.assertSuccess(t)
	if code, _, _ := execLogout(t, store, "windows"); code != ExitSuccess {
		t.Fatalf("logout exit = %d", code)
	}
	second := &testfakes.Gateway{}
	r = list(t, store, second)
	r.assertGuardFailure(t, "not connected to GitHub", `Run "repops login" to connect.`)
	if len(second.Calls) != 0 {
		t.Fatalf("requests after logout = %d, want 0", len(second.Calls))
	}
}

func TestListRepoOnlyNeedsNoDeletePermission(t *testing.T) { // AC-22, FR-33
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = listPages(150, 50, 50, 50)
	r := list(t, store, gw)
	r.assertSuccess(t)
	if lines, _ := entries(t, r.stdout); len(lines) != 150 {
		t.Fatalf("entries = %d", len(lines))
	}
	if gw.CallCount(testfakes.MethodRequestDeviceCode) != 0 || gw.CallCount(testfakes.MethodPollDeviceToken) != 0 {
		t.Fatal("a device flow was started")
	}
	if strings.Contains(strings.ToLower(r.stdout+r.stderr), "delete") {
		t.Fatalf("delete-permission text shown:\n%s%s", r.stdout, r.stderr)
	}
}

func TestListLacksRepo(t *testing.T) { // AC-23, S-2
	for _, scopes := range [][]string{nil, {"gist", "read:user"}, {"delete_repo"}} {
		store, gw := connectedAs(listLogin, scopes...)
		r := list(t, store, gw)
		r.assertGuardFailure(t, "repops list: insufficient permission", `"repo" permission`, msgConnectAgain)
		assertNoListingRequest(t, gw)
	}
}

func TestListUsesTheRefreshedToken(t *testing.T) { // AC-24, ADR-0003 item 6, UC-01 AC-13
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, expiringEntry(listLogin, 20*time.Minute))
		gw.Refreshes = []testfakes.TokenReply{refreshReply()}
		gw.Users = []testfakes.UserReply{user(listLogin, "repo")}
		gw.Listings = listPages(60, 50, 10)
		stored := 0
		gw.OnCall = func(_ context.Context, m string) error {
			if m == testfakes.MethodListOwned {
				if c, err := store.Load(); err == nil && c.Access.Reveal() == accessRefreshedAccess &&
					c.Refresh.Reveal() == accessRefreshedRefresh {
					stored++
				}
			}
			return nil
		}
		r := list(t, store, gw)
		r.assertSuccess(t)
		if stored != 2 {
			t.Fatalf("new pair stored before %d of 2 listing requests", stored)
		}
		for _, c := range gw.Calls {
			if c.Method == testfakes.MethodListOwned && c.Secret.Reveal() != accessRefreshedAccess {
				t.Fatal("a listing request did not use the refreshed token")
			}
		}
		if strings.Contains(strings.ToLower(r.stdout), "renew") || strings.Contains(strings.ToLower(r.stdout), "refresh") {
			t.Fatalf("refresh-related output:\n%s", r.stdout)
		}
	})
}

func TestListInterrupt(t *testing.T) { // AC-25, D-046, S-10, UC-01 AC-35
	t.Run("during the guard's GET /user", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, _ := connectedAs(listLogin, "repo")
			gw := &testfakes.Gateway{}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			gw.OnCall = func(ctx context.Context, m string) error {
				cancel()
				return ctx.Err()
			}
			r := execList(t, ctx, store, gw, time.UTC)
			r.assertGuardFailure(t, "repops list: Interrupted")
			if len(gw.Calls) != 1 {
				t.Fatalf("requests = %d, want 1 (none after the interrupt)", len(gw.Calls))
			}
		})
	})
	t.Run("between a refresh response and its write", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, expiringEntry(listLogin, time.Minute))
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			gw.Users = []testfakes.UserReply{user(listLogin, "repo")}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			gw.OnCall = func(_ context.Context, m string) error {
				if m == testfakes.MethodRefreshToken {
					cancel() // the response is still returned, so the write must complete
				}
				return nil
			}
			r := execList(t, ctx, store, gw, time.UTC)
			r.assertGuardFailure(t, "repops list: Interrupted")
			assertNoListingRequest(t, gw)
			if n := len(gw.Calls); n != 1 {
				t.Fatalf("requests = %d, want 1 (nothing after the interrupt)", n)
			}
			c, err := store.Load()
			if err != nil || c.Access.Reveal() != accessRefreshedAccess || c.Refresh.Reveal() != accessRefreshedRefresh {
				t.Fatalf("the store does not hold the complete new pair (err %v)", err)
			}
		})
	})
	t.Run("while page 2 is pending", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo")
			gw.Listings = listPages(150, 50, 50, 50)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var cancelledAt time.Time
			pages := 0
			gw.OnCall = func(ctx context.Context, m string) error {
				if m != testfakes.MethodListOwned {
					return nil
				}
				if pages++; pages < 2 {
					return nil
				}
				go func() {
					time.Sleep(3 * time.Second)
					cancelledAt = time.Now()
					cancel()
				}()
				<-ctx.Done() // never answers page 2 (the real timeout is 30 s)
				return ctx.Err()
			}
			r := execList(t, ctx, store, gw, time.UTC)
			ended := time.Now()
			r.assertListFailure(t, "repops list: Interrupted before the listing was complete.")
			if d := ended.Sub(cancelledAt); d >= time.Second {
				t.Fatalf("ended %v after the interrupt, want < 1s", d)
			}
			if n := gw.CallCount(testfakes.MethodListOwned); n != 2 || len(gw.Calls) != 3 {
				t.Fatalf("listing requests = %d, total = %d; want 2 and 3 (none after the interrupt)", n, len(gw.Calls))
			}
			if strings.Contains(r.stderr, "repo-0001") || strings.Contains(r.stderr, "network error") {
				t.Fatalf("stderr:\n%s", r.stderr)
			}
		})
	})
}

// panicListing panics on the second listing page with secrets in the panic
// value (AC-36).
type panicListing struct {
	testfakes.Gateway
	pages int
}

func (p *panicListing) ListOwnedRepositories(ctx context.Context, access ports.Secret, after string) (ports.RepoPage, error) {
	if p.pages++; p.pages == 2 {
		panic("boom " + sentinelAccess + " " + listCursorPrefix + after)
	}
	return p.Gateway.ListOwnedRepositories(ctx, access, after)
}

func TestListPanicDuringListing(t *testing.T) { // AC-36, NFR-04, NFR-05, ADR-0008, NFR-01
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, sentinelCredential(listLogin))
	gw := &panicListing{}
	gw.Users = []testfakes.UserReply{user(listLogin, "repo")}
	gw.Listings = listPages(150, 50, 50, 50)
	r := list(t, store, gw) // asserts no sentinel in any output
	if r.code != ExitFailure || r.stdout != "" {
		t.Fatalf("exit = %d, stdout = %q", r.code, r.stdout)
	}
	if strings.TrimSpace(r.stderr) != crashMessage {
		t.Fatalf("stderr = %q, want only the crash message", r.stderr)
	}
	if strings.Contains(r.stderr, "goroutine") || strings.Contains(r.stderr, "repo-0001") {
		t.Fatal("stack trace or entry shown")
	}
}

func TestListRequestsCarryTheTokenOnlyAsTheSecret(t *testing.T) { // AC-26 (fake side), AC-27
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = listPages(51, 50, 1)
	r := list(t, store, gw)
	r.assertSuccess(t)
	for _, c := range gw.Calls {
		if strings.Contains(c.After, "gho_") || strings.Contains(c.After, sentinelAccess) {
			t.Fatal("the token travelled in a variable")
		}
		if c.Secret.Reveal() != sentinelAccess {
			t.Fatalf("%s did not carry the access token", c.Method)
		}
	}
}
