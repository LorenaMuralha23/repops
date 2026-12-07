package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const (
	newAccess  = "gho_SENTINELNEWACCESS0123456789"
	newRefresh = "ghr_SENTINELNEWREFRESH0123456789"
	oldAccess  = "gho_SENTINELOLDACCESS0123456789"
	deviceCode = "SENTINELDEVICECODE0123"
	interval   = 5 * time.Second
	codeLife   = 900 * time.Second
)

// events records what Connect asked the UI to show, in order.
type events struct{ log []string }

func (e *events) Reconnecting(r ReconnectReason, stored string) {
	e.log = append(e.log, fmt.Sprintf("reconnecting:%v:%s", r, stored))
}
func (e *events) PermissionNotice() { e.log = append(e.log, "permission") }
func (e *events) ShowDeviceCode(c ports.DeviceCode) {
	e.log = append(e.log, "code:"+c.UserCode.String()+" "+c.VerificationURI.String())
}

func scriptedCode() ports.DeviceCode {
	return ports.DeviceCode{
		DeviceCode:      ports.NewSecret(deviceCode),
		UserCode:        text.Sanitize("WDJB-MJHT"),
		VerificationURI: text.Sanitize("https://github.com/login/device"),
		ExpiresIn:       codeLife,
		Interval:        interval,
	}
}

func newTokens() ports.TokenSet {
	return ports.TokenSet{Access: ports.NewSecret(newAccess), Refresh: ports.NewSecret(newRefresh), AccessExpiresIn: 8 * time.Hour}
}

// grantFlow scripts a device flow that GitHub approves on the first poll,
// with GET /user answering login and scopes.
func grantFlow(g *testfakes.Gateway, login string, scopes ...string) {
	g.DeviceCodes = append(g.DeviceCodes, testfakes.DeviceCodeReply{Code: scriptedCode()})
	g.Polls = append(g.Polls, testfakes.PollReply{Result: ports.PollResult{Status: ports.PollGranted, Tokens: newTokens()}})
	g.Users = append(g.Users, testfakes.UserReply{User: ports.User{Login: login, Scopes: scopes}})
}

func storedFor(login string) ports.Credential {
	return ports.Credential{Login: login, Access: ports.NewSecret(oldAccess)}
}

func methods(g *testfakes.Gateway) []string {
	var out []string
	for _, c := range g.Calls {
		out = append(out, c.Method)
	}
	return out
}

func assertStored(t *testing.T, store *testfakes.Store, login, access string) {
	t.Helper()
	if accounts := store.Accounts(); len(accounts) != 1 || accounts[0] != testfakes.StoreAccount {
		t.Fatalf("store accounts = %v, want exactly one RepOps entry", accounts)
	}
	c, err := store.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if c.Login != login || c.Access.Reveal() != access {
		t.Fatalf("stored login %q (access matches: %v), want %q", c.Login, c.Access.Reveal() == access, login)
	}
}

func assertEmpty(t *testing.T, store *testfakes.Store) {
	t.Helper()
	if accounts := store.Accounts(); len(accounts) != 0 {
		t.Fatalf("store holds %v, want nothing stored", accounts)
	}
}

func assertStage(t *testing.T, err error, stage Stage) {
	t.Helper()
	var ce *ConnectError
	if !errors.As(err, &ce) || ce.Stage != stage {
		t.Fatalf("error = %v, want a ConnectError at stage %v", err, stage)
	}
}

func TestConnectFirstTime(t *testing.T) { // AC-01, S-1
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
		grantFlow(gw, "L", "repo")
		start := time.Now()
		res, err := Connect(context.Background(), store, gw, ui)
		if err != nil {
			t.Fatalf("Connect() error = %v", err)
		}
		if res != (ConnectResult{Outcome: Connected, Login: "L"}) {
			t.Fatalf("result = %+v", res)
		}
		if want := []string{"permission", "code:WDJB-MJHT https://github.com/login/device"}; !slices.Equal(ui.log, want) {
			t.Fatalf("UI events = %v, want %v", ui.log, want)
		}
		if want := []string{testfakes.MethodRequestDeviceCode, testfakes.MethodPollDeviceToken, testfakes.MethodGetUser}; !slices.Equal(methods(gw), want) {
			t.Fatalf("requests = %v, want %v", methods(gw), want)
		}
		if scopes := gw.Calls[0].Scopes; !slices.Equal(scopes, []string{"repo"}) {
			t.Fatalf("device flow scopes = %v, want [repo]", scopes)
		}
		if gw.Calls[2].Secret.Reveal() != newAccess {
			t.Fatal("GET /user did not validate the new access token")
		}
		if store.LoadCalls != 1 || store.SaveCalls != 1 {
			t.Fatalf("Load/Save calls = %d/%d, want 1/1", store.LoadCalls, store.SaveCalls)
		}
		assertStored(t, store, "L", newAccess)
		c, _ := store.Load()
		if c.Refresh.Reveal() != newRefresh || !c.AccessExpiresAt.Equal(start.Add(interval+8*time.Hour)) {
			t.Fatalf("stored expiry %v, want %v (refresh stored: %v)", c.AccessExpiresAt, start.Add(interval+8*time.Hour), c.Refresh.Reveal() == newRefresh)
		}
	})
}

func TestConnectStoresNoExpiryWhenGitHubGivesNone(t *testing.T) { // ADR-0004 item 1
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		grantFlow(gw, "L", "repo")
		gw.Polls[0].Result.Tokens = ports.TokenSet{Access: ports.NewSecret(newAccess)}
		if _, err := Connect(context.Background(), store, gw, &events{}); err != nil {
			t.Fatal(err)
		}
		c, _ := store.Load()
		if !c.AccessExpiresAt.IsZero() || !c.Refresh.IsEmpty() {
			t.Fatal("an expiry or refresh token was invented")
		}
	})
}

func TestPollingRespectsIntervalAndSlowDown(t *testing.T) { // AC-05
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		grantFlow(gw, "L", "repo")
		gw.Polls = append([]testfakes.PollReply{
			{Result: ports.PollResult{Status: ports.PollPending}},
			{Result: ports.PollResult{Status: ports.PollSlowDown}},                            // +5 s -> 10 s
			{Result: ports.PollResult{Status: ports.PollSlowDown, Interval: 4 * time.Second}}, // smaller: +5 s -> 15 s
			{Result: ports.PollResult{Status: ports.PollPending}},
			{Result: ports.PollResult{Status: ports.PollSlowDown, Interval: 40 * time.Second}}, // larger: 40 s
		}, gw.Polls...)
		start := time.Now()
		if _, err := Connect(context.Background(), store, gw, &events{}); err != nil {
			t.Fatal(err)
		}
		var got []time.Duration
		for _, c := range gw.Calls {
			if c.Method == testfakes.MethodPollDeviceToken {
				got = append(got, c.At.Sub(start))
			}
		}
		want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 35 * time.Second, 50 * time.Second, 90 * time.Second}
		if !slices.Equal(got, want) {
			t.Fatalf("polls sent at %v, want %v", got, want)
		}
		assertStored(t, store, "L", newAccess)
	})
}

func TestCodeExpiresLocally(t *testing.T) { // AC-03 (fake clock)
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		code := scriptedCode()
		code.ExpiresIn = 17 * time.Second
		gw.DeviceCodes = []testfakes.DeviceCodeReply{{Code: code}}
		for range 10 {
			gw.Polls = append(gw.Polls, testfakes.PollReply{Result: ports.PollResult{Status: ports.PollPending}})
		}
		start := time.Now()
		_, err := Connect(context.Background(), store, gw, &events{})
		if !errors.Is(err, ports.ErrExpired) {
			t.Fatalf("error = %v, want ErrExpired", err)
		}
		assertStage(t, err, StagePoll)
		if n := gw.CallCount(testfakes.MethodPollDeviceToken); n != 3 {
			t.Fatalf("polls = %d, want 3 (at 5, 10, 15 s; none at or after the deadline)", n)
		}
		if elapsed := time.Since(start); elapsed != 17*time.Second {
			t.Fatalf("gave up after %v, want exactly the code lifetime", elapsed)
		}
		assertEmpty(t, store)
	})
}

func TestPollOutcomesEndTheFlow(t *testing.T) { // AC-02, AC-03, AC-08, AC-44, AC-51 (poll); S-7
	rl := &ports.RateLimitError{Step: ports.StepPoll, Secondary: true, RetryAfter: time.Minute}
	cases := []struct {
		name string
		err  error
	}{
		{"denied", ports.ErrDenied},
		{"expired_token", ports.ErrExpired},
		{"network", &ports.NetworkError{Step: ports.StepPoll}},
		{"rate limit", rl},
		{"unexpected", &ports.UnexpectedError{Step: ports.StepPoll, Status: 200, Detail: text.Sanitize("incorrect_device_code")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				grantFlow(gw, "L", "repo")
				gw.Polls = append([]testfakes.PollReply{{Err: tc.err}}, gw.Polls...)
				_, err := Connect(context.Background(), store, gw, &events{})
				if !errors.Is(err, tc.err) {
					t.Fatalf("error = %v, want %v", err, tc.err)
				}
				assertStage(t, err, StagePoll)
				if got := methods(gw); !slices.Equal(got, []string{testfakes.MethodRequestDeviceCode, testfakes.MethodPollDeviceToken}) {
					t.Fatalf("requests = %v: nothing may follow the failed poll (no re-send)", got)
				}
				assertEmpty(t, store)
			})
		})
	}
}

func TestDeviceCodeRequestFailures(t *testing.T) { // AC-08, AC-44, AC-51 (device code)
	for _, e := range []error{
		&ports.NetworkError{Step: ports.StepDeviceCode},
		&ports.RateLimitError{Step: ports.StepDeviceCode, ResetAt: time.Unix(1800000000, 0)},
		&ports.UnexpectedError{Step: ports.StepDeviceCode, Status: 200, Detail: text.Sanitize("device_flow_disabled")},
	} {
		t.Run(fmt.Sprintf("%T", e), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
				gw.DeviceCodes = []testfakes.DeviceCodeReply{{Err: e}}
				_, err := Connect(context.Background(), store, gw, ui)
				if !errors.Is(err, e) {
					t.Fatalf("error = %v", err)
				}
				assertStage(t, err, StageDeviceCode)
				if len(gw.Calls) != 1 || !slices.Equal(ui.log, []string{"permission"}) {
					t.Fatalf("requests %v, UI %v", methods(gw), ui.log)
				}
				assertEmpty(t, store)
			})
		})
	}
}

func TestNewTokenValidationFailures(t *testing.T) { // AC-04, AC-08, AC-43, AC-51, AC-53
	forbidden := &ports.UnexpectedError{Step: ports.StepValidation, Status: 403, Detail: text.Sanitize("Resource protected by SAML")}
	cases := []struct {
		name  string
		reply testfakes.UserReply
		check func(t *testing.T, err error)
	}{
		{"401", testfakes.UserReply{Err: ports.ErrRejected}, func(t *testing.T, err error) {
			if !errors.Is(err, ports.ErrRejected) {
				t.Fatalf("error = %v", err)
			}
		}},
		{"no repo scope", testfakes.UserReply{User: ports.User{Login: "L", Scopes: []string{"read:org"}}}, func(t *testing.T, err error) {
			if !errors.Is(err, ErrInsufficientPermission) {
				t.Fatalf("error = %v", err)
			}
		}},
		{"network", testfakes.UserReply{Err: &ports.NetworkError{Step: ports.StepValidation}}, func(t *testing.T, err error) {
			var n *ports.NetworkError
			if !errors.As(err, &n) {
				t.Fatalf("error = %v", err)
			}
		}},
		{"rate limit", testfakes.UserReply{Err: &ports.RateLimitError{Step: ports.StepValidation}}, func(t *testing.T, err error) {
			var r *ports.RateLimitError
			if !errors.As(err, &r) {
				t.Fatalf("error = %v", err)
			}
		}},
		{"403 not a rate limit", testfakes.UserReply{Err: forbidden}, func(t *testing.T, err error) {
			var a *AccessRestrictedError
			if !errors.As(err, &a) || a.Detail.String() != "Resource protected by SAML" {
				t.Fatalf("error = %v, want AccessRestrictedError with GitHub's message", err)
			}
		}},
		{"5xx", testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 503}}, func(t *testing.T, err error) {
			var u *ports.UnexpectedError
			if !errors.As(err, &u) || u.Status != 503 {
				t.Fatalf("error = %v", err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				grantFlow(gw, "L", "repo")
				gw.Users = []testfakes.UserReply{tc.reply}
				_, err := Connect(context.Background(), store, gw, &events{})
				tc.check(t, err)
				assertStage(t, err, StageValidation)
				if store.SaveCalls != 0 || len(gw.Calls) != 3 {
					t.Fatalf("Save calls %d, requests %v", store.SaveCalls, methods(gw))
				}
				assertEmpty(t, store)
			})
		})
	}
}

func TestInterruptWhileWaiting(t *testing.T) { // AC-33, QA-V06
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		gw.DeviceCodes = []testfakes.DeviceCodeReply{{Code: scriptedCode()}}
		for range 100 {
			gw.Polls = append(gw.Polls, testfakes.PollReply{Result: ports.PollResult{Status: ports.PollPending}})
		}
		ctx, cancel := context.WithCancel(context.Background())
		start := time.Now()
		time.AfterFunc(12*time.Second, cancel) // between the 2nd poll (10 s) and the 3rd (15 s)
		_, err := Connect(ctx, store, gw, &events{})
		if !errors.Is(err, ErrInterrupted) {
			t.Fatalf("error = %v, want ErrInterrupted", err)
		}
		if elapsed := time.Since(start); elapsed != 12*time.Second {
			t.Fatalf("returned after %v, want right at the interrupt (12s)", elapsed)
		}
		if n := gw.CallCount(testfakes.MethodPollDeviceToken); n != 2 {
			t.Fatalf("polls = %d, want 2: none after the interrupt", n)
		}
		assertEmpty(t, store)
	})
}

func TestInterruptDuringARequest(t *testing.T) { // AC-33: in-flight requests honor ctx
	for _, method := range []string{testfakes.MethodRequestDeviceCode, testfakes.MethodPollDeviceToken, testfakes.MethodGetUser} {
		t.Run(method, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				grantFlow(gw, "L", "repo")
				ctx, cancel := context.WithCancel(context.Background())
				gw.OnCall = func(ctx context.Context, m string) error {
					if m != method {
						return nil
					}
					time.AfterFunc(time.Second, cancel)
					<-ctx.Done()
					return ctx.Err()
				}
				_, err := Connect(ctx, store, gw, &events{})
				if !errors.Is(err, ErrInterrupted) {
					t.Fatalf("error = %v, want ErrInterrupted", err)
				}
				if last := gw.Calls[len(gw.Calls)-1].Method; last != method {
					t.Fatalf("a request (%s) was sent after the interrupt", last)
				}
				assertEmpty(t, store)
			})
		})
	}
}

func TestInterruptAfterTokenBeforeWrite(t *testing.T) { // AC-34
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		grantFlow(gw, "L", "repo")
		ctx, cancel := context.WithCancel(context.Background())
		gw.OnCall = func(_ context.Context, m string) error {
			if m == testfakes.MethodGetUser {
				cancel() // the reply still arrives; the interrupt is seen before the write
			}
			return nil
		}
		_, err := Connect(ctx, store, gw, &events{})
		if !errors.Is(err, ErrInterrupted) {
			t.Fatalf("error = %v, want ErrInterrupted", err)
		}
		assertStage(t, err, StageSave)
		if store.SaveCalls != 0 {
			t.Fatal("the write started after the interrupt")
		}
		assertEmpty(t, store)
	})
}

func TestInterruptInsideTheWriteStillSucceeds(t *testing.T) { // AC-57, A-3
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		grantFlow(gw, "L", "repo")
		ctx, cancel := context.WithCancel(context.Background())
		store.OnSave = cancel
		res, err := Connect(ctx, store, gw, &events{})
		if err != nil || res.Outcome != Connected || res.Login != "L" {
			t.Fatalf("Connect() = %+v, %v; want Connected as L", res, err)
		}
		assertStored(t, store, "L", newAccess)
	})
}

func TestSaveFailure(t *testing.T) { // AC-07, AC-40 (write path)
	for _, cause := range []error{ports.ErrWriteFailed, ports.ErrAccessRefused, &ports.UnavailableError{Component: "macOS Keychain"}} {
		t.Run(cause.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				grantFlow(gw, "L", "repo")
				store.SaveErr = cause
				_, err := Connect(context.Background(), store, gw, &events{})
				var se *SaveError
				if !errors.As(err, &se) || !errors.Is(err, cause) {
					t.Fatalf("error = %v, want SaveError wrapping %v", err, cause)
				}
				assertStage(t, err, StageSave)
				assertEmpty(t, store)
			})
		})
	}
}

func TestKeychainUnusableBeforeAnyRequest(t *testing.T) { // AC-06, AC-40, S-1
	for _, cause := range []error{&ports.UnavailableError{Component: "Linux Secret Service"}, ports.ErrAccessRefused} {
		t.Run(cause.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
				grantFlow(gw, "L", "repo")
				store.LoadErr = cause
				_, err := Connect(context.Background(), store, gw, ui)
				if !errors.Is(err, cause) {
					t.Fatalf("error = %v, want %v", err, cause)
				}
				assertStage(t, err, StageKeychain)
				if len(gw.Calls) != 0 || len(ui.log) != 0 || store.SaveCalls != 0 {
					t.Fatalf("requests %v, UI %v, saves %d: nothing may happen", methods(gw), ui.log, store.SaveCalls)
				}
			})
		})
	}
}

func TestAlreadyConnected(t *testing.T) { // AC-10, AC-47, D-039
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
		store.Put(testfakes.StoreAccount, storedFor("L")) // token only: no refresh data
		gw.Users = []testfakes.UserReply{{User: ports.User{Login: "L", Scopes: []string{"delete_repo", "repo"}}}}
		res, err := Connect(context.Background(), store, gw, ui)
		if err != nil || res != (ConnectResult{Outcome: AlreadyConnected, Login: "L"}) {
			t.Fatalf("Connect() = %+v, %v", res, err)
		}
		if !slices.Equal(methods(gw), []string{testfakes.MethodGetUser}) || gw.Calls[0].Secret.Reveal() != oldAccess {
			t.Fatalf("requests = %v, want one GET /user with the stored token", methods(gw))
		}
		if store.SaveCalls != 0 || len(ui.log) != 0 {
			t.Fatalf("saves %d, UI %v: nothing may change", store.SaveCalls, ui.log)
		}
		assertStored(t, store, "L", oldAccess)
	})
}

func TestRenamedLogin(t *testing.T) { // AC-39, AC-55 (A-1)
	for _, saveFails := range []bool{false, true} {
		t.Run(fmt.Sprintf("re-key write fails=%v", saveFails), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, storedFor("L"))
				gw.Users = []testfakes.UserReply{{User: ports.User{Login: "L2", Scopes: []string{"repo"}}}}
				if saveFails {
					store.SaveErr = ports.ErrWriteFailed
				}
				res, err := Connect(context.Background(), store, gw, &events{})
				if err != nil || res != (ConnectResult{Outcome: AlreadyConnected, Login: "L2"}) {
					t.Fatalf("Connect() = %+v, %v; want already connected as L2", res, err)
				}
				if store.SaveCalls != 1 || len(gw.Calls) != 1 {
					t.Fatalf("saves %d, requests %v", store.SaveCalls, methods(gw))
				}
				want := "L2"
				if saveFails {
					want = "L" // only the stored login field stays stale
				}
				assertStored(t, store, want, oldAccess)
			})
		})
	}
}

func TestReconnect(t *testing.T) { // AC-11, AC-37, AC-48, AC-41, S-3, S-4
	cases := []struct {
		name        string
		stored      ports.Credential
		validation  []testfakes.UserReply
		newLogin    string
		wantReason  ReconnectReason
		wantResult  ConnectResult
		wantStoredL string
	}{
		{"rejected, same account", storedFor("L"), []testfakes.UserReply{{Err: ports.ErrRejected}}, "L",
			StoredRejected, ConnectResult{Outcome: Connected, Login: "L"}, "L"},
		{"rejected, other account", storedFor("L"), []testfakes.UserReply{{Err: ports.ErrRejected}}, "M",
			StoredRejected, ConnectResult{Outcome: Reconnected, Login: "M", PreviousLogin: "L"}, "L"},
		{"lacks repo", storedFor("L"), []testfakes.UserReply{{User: ports.User{Login: "L", Scopes: []string{}}}}, "L",
			StoredLacksRepo, ConnectResult{Outcome: Connected, Login: "L"}, "L"},
		{"unreadable", ports.Credential{Login: "L"}, nil, "M",
			StoredUnreadable, ConnectResult{Outcome: Connected, Login: "M"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
				store.Put(testfakes.StoreAccount, tc.stored)
				gw.Users = tc.validation
				grantFlow(gw, tc.newLogin, "repo")
				res, err := Connect(context.Background(), store, gw, ui)
				if err != nil || res != tc.wantResult {
					t.Fatalf("Connect() = %+v, %v; want %+v", res, err, tc.wantResult)
				}
				wantUI := []string{fmt.Sprintf("reconnecting:%v:%s", tc.wantReason, tc.wantStoredL), "permission",
					"code:WDJB-MJHT https://github.com/login/device"}
				if !slices.Equal(ui.log, wantUI) {
					t.Fatalf("UI = %v, want %v", ui.log, wantUI)
				}
				assertStored(t, store, tc.newLogin, newAccess)
				if store.SaveCalls != 1 {
					t.Fatalf("saves = %d, want 1", store.SaveCalls)
				}
			})
		})
	}
}

func TestStoredValidationFailuresKeepTheEntry(t *testing.T) { // AC-42, AC-51, AC-53 (existing entry)
	forbidden := &ports.UnexpectedError{Step: ports.StepValidation, Status: 403, Detail: text.Sanitize("SSO")}
	for _, e := range []error{
		&ports.NetworkError{Step: ports.StepValidation},
		&ports.RateLimitError{Step: ports.StepValidation, ResetAt: time.Unix(1800000000, 0)},
		forbidden,
		&ports.UnexpectedError{Step: ports.StepValidation, Status: 502},
	} {
		t.Run(e.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
				store.Put(testfakes.StoreAccount, storedFor("L"))
				gw.Users = []testfakes.UserReply{{Err: e}}
				grantFlow(gw, "L", "repo")
				_, err := Connect(context.Background(), store, gw, ui)
				assertStage(t, err, StageStoredValidation)
				if e == error(forbidden) {
					var a *AccessRestrictedError
					if !errors.As(err, &a) {
						t.Fatalf("error = %v, want AccessRestrictedError", err)
					}
				} else if !errors.Is(err, e) {
					t.Fatalf("error = %v, want %v", err, e)
				}
				if len(gw.Calls) != 1 || len(ui.log) != 0 || store.SaveCalls != 0 {
					t.Fatalf("requests %v, UI %v, saves %d: no authorization may start", methods(gw), ui.log, store.SaveCalls)
				}
				assertStored(t, store, "L", oldAccess)
			})
		})
	}
}

func TestInterruptDuringStoredValidation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, storedFor("L"))
		gw.Users = []testfakes.UserReply{{User: ports.User{Login: "L", Scopes: []string{"repo"}}}}
		ctx, cancel := context.WithCancel(context.Background())
		gw.OnCall = func(ctx context.Context, _ string) error { cancel(); return ctx.Err() }
		_, err := Connect(ctx, store, gw, &events{})
		if !errors.Is(err, ErrInterrupted) {
			t.Fatalf("error = %v, want ErrInterrupted", err)
		}
		assertStored(t, store, "L", oldAccess)
	})
}

func TestConnectErrorTextCarriesNoSecret(t *testing.T) { // AC-29 (core part)
	errs := []error{
		&ConnectError{Stage: StagePoll, Err: ErrInterrupted},
		&ConnectError{Stage: StageSave, Err: &SaveError{Cause: ports.ErrWriteFailed}},
		&ConnectError{Stage: StageValidation, Err: &AccessRestrictedError{Detail: text.Sanitize("x\x1b[2J")}},
	}
	for _, e := range errs {
		for _, verb := range []string{"%v", "%+v", "%#v"} {
			s := fmt.Sprintf(verb, e)
			if containsSentinel(s) {
				t.Errorf("%s leaks: %q", verb, s)
			}
		}
	}
	if (&AccessRestrictedError{Detail: text.Sanitize("x\x1b")}).Error() != `access restricted by GitHub: x\x1b` {
		t.Error("AccessRestrictedError text is wrong")
	}
}

func containsSentinel(s string) bool {
	for _, v := range []string{newAccess, newRefresh, oldAccess, deviceCode, "SENTINEL"} {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}

func TestNoPollExactlyAtTheDeadline(t *testing.T) { // AC-03 boundary
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		code := scriptedCode()
		code.ExpiresIn = 15 * time.Second // a poll would fall exactly on the deadline
		gw.DeviceCodes = []testfakes.DeviceCodeReply{{Code: code}}
		for range 10 {
			gw.Polls = append(gw.Polls, testfakes.PollReply{Result: ports.PollResult{Status: ports.PollPending}})
		}
		if _, err := Connect(context.Background(), store, gw, &events{}); !errors.Is(err, ports.ErrExpired) {
			t.Fatalf("error = %v, want ErrExpired", err)
		}
		if n := gw.CallCount(testfakes.MethodPollDeviceToken); n != 2 {
			t.Fatalf("polls = %d, want 2 (5 s and 10 s; none at the 15 s deadline)", n)
		}
	})
}

// QA-V22: connect validates a stored entry with the guard's refresh.
func TestConnectRefreshesNearExpiry(t *testing.T) { // AC-13 (connect), AC-10
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
		store.Put(testfakes.StoreAccount, expiringIn("L", 30*time.Minute))
		gw.Refreshes = []testfakes.TokenReply{refreshed()}
		gw.Users = []testfakes.UserReply{userReply("L", "repo")}
		res, err := Connect(context.Background(), store, gw, ui)
		if err != nil || res != (ConnectResult{Outcome: AlreadyConnected, Login: "L"}) {
			t.Fatalf("Connect() = %+v, %v; want already connected", res, err)
		}
		if want := []string{testfakes.MethodRefreshToken, testfakes.MethodGetUser}; !slices.Equal(methods(gw), want) ||
			gw.Calls[1].Secret.Reveal() != refreshedAccess {
			t.Fatalf("requests = %v, want refresh then GET /user with the new token", methods(gw))
		}
		if store.SaveCalls != 1 || len(ui.log) != 0 {
			t.Fatalf("saves %d (want 1), UI %v", store.SaveCalls, ui.log)
		}
		assertStored(t, store, "L", refreshedAccess)
	})
}

func TestConnectRefreshRejectedReconnects(t *testing.T) { // AC-11 via a rejected refresh (§4.2)
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
		store.Put(testfakes.StoreAccount, expiringIn("L", 30*time.Minute))
		gw.Refreshes = []testfakes.TokenReply{{Err: ports.ErrRejected}}
		grantFlow(gw, "L", "repo")
		res, err := Connect(context.Background(), store, gw, ui)
		if err != nil || res != (ConnectResult{Outcome: Connected, Login: "L"}) {
			t.Fatalf("Connect() = %+v, %v", res, err)
		}
		if ui.log[0] != fmt.Sprintf("reconnecting:%v:L", StoredRejected) {
			t.Fatalf("UI = %v, want the rejected-credential notice first", ui.log)
		}
		want := []string{testfakes.MethodRefreshToken, testfakes.MethodRequestDeviceCode, testfakes.MethodPollDeviceToken, testfakes.MethodGetUser}
		if !slices.Equal(methods(gw), want) {
			t.Fatalf("requests = %v, want %v (no GET /user with the old token)", methods(gw), want)
		}
		assertStored(t, store, "L", newAccess)
	})
}

func TestConnectRenewedThenRejectedReconnects(t *testing.T) { // AC-61 (401 branch)
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
		store.Put(testfakes.StoreAccount, expiringIn("L", 30*time.Minute))
		gw.Refreshes = []testfakes.TokenReply{refreshed()}
		gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
		grantFlow(gw, "L", "repo")
		res, err := Connect(context.Background(), store, gw, ui)
		if err != nil || res != (ConnectResult{Outcome: Connected, Login: "L"}) {
			t.Fatalf("Connect() = %+v, %v", res, err)
		}
		if ui.log[0] != fmt.Sprintf("reconnecting:%v:L", StoredRenewedRejected) {
			t.Fatalf("UI = %v, want the renewed-then-rejected notice", ui.log)
		}
		assertStored(t, store, "L", newAccess)
	})
}

func TestConnectRefreshFailureContinues(t *testing.T) { // AC-56 (connect), A-2
	for _, f := range []error{
		&ports.NetworkError{Step: ports.StepRefresh},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 500},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 200, Detail: text.Sanitize("malformed response body")},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 307},
		&ports.RateLimitError{Step: ports.StepRefresh},
	} {
		t.Run(f.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringIn("L", 30*time.Minute))
				gw.Refreshes = []testfakes.TokenReply{{Err: f}}
				gw.Users = []testfakes.UserReply{userReply("L", "repo")}
				res, err := Connect(context.Background(), store, gw, &events{})
				if err != nil || res.Outcome != AlreadyConnected {
					t.Fatalf("Connect() = %+v, %v", res, err)
				}
				if gw.Calls[1].Secret.Reveal() != oldAccess || store.SaveCalls != 0 {
					t.Fatal("GET /user did not use the current token, or the store was written")
				}
				assertStored(t, store, "L", oldAccess)
			})
		})
	}
}

func TestConnectRefreshSaveFails(t *testing.T) { // AC-15 at connect (ADR-0003 item 6)
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
		store.Put(testfakes.StoreAccount, expiringIn("L", 30*time.Minute))
		store.SaveErr = ports.ErrWriteFailed
		gw.Refreshes = []testfakes.TokenReply{refreshed()}
		grantFlow(gw, "L", "repo")
		_, err := Connect(context.Background(), store, gw, ui)
		var rs *RefreshSaveError
		if !errors.As(err, &rs) {
			t.Fatalf("error = %v, want RefreshSaveError", err)
		}
		assertStage(t, err, StageStoredValidation)
		if len(gw.Calls) != 1 || len(ui.log) != 0 {
			t.Fatalf("requests %v, UI %v: nothing may follow the failed write", methods(gw), ui.log)
		}
	})
}

func TestConnectFailureAfterRenewalSaysSo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, expiringIn("L", 30*time.Minute))
		gw.Refreshes = []testfakes.TokenReply{refreshed()}
		gw.Users = []testfakes.UserReply{{Err: &ports.NetworkError{Step: ports.StepValidation}}}
		_, err := Connect(context.Background(), store, gw, &events{})
		var ce *ConnectError
		if !errors.As(err, &ce) || ce.Stage != StageStoredValidation || !ce.StoredRenewed {
			t.Fatalf("error = %#v, want a stored-validation failure that reports the renewal", err)
		}
		assertStored(t, store, "L", refreshedAccess)
	})
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, storedFor("L"))
		gw.Users = []testfakes.UserReply{{Err: &ports.NetworkError{Step: ports.StepValidation}}}
		_, err := Connect(context.Background(), store, gw, &events{})
		var ce *ConnectError
		if !errors.As(err, &ce) || ce.StoredRenewed {
			t.Fatalf("error = %#v, want StoredRenewed=false without a refresh", err)
		}
	})
}

func TestStoredRejectionAfterInterrupt(t *testing.T) { // QA-V21 (C12b)
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := testfakes.NewStore(), &testfakes.Gateway{}, &events{}
		store.Put(testfakes.StoreAccount, storedFor("L"))
		grantFlow(gw, "L", "repo")
		ctx, cancel := context.WithCancel(context.Background())
		gw.OnCall = func(_ context.Context, m string) error {
			if m == testfakes.MethodGetUser {
				cancel()
				return ports.ErrRejected // the 401 arrives after the interrupt
			}
			return nil
		}
		_, err := Connect(ctx, store, gw, ui)
		if !errors.Is(err, ErrInterrupted) {
			t.Fatalf("error = %v, want ErrInterrupted", err)
		}
		if len(ui.log) != 0 || len(gw.Calls) != 1 {
			t.Fatalf("UI %v, requests %v: no reconnect may start after the interrupt", ui.log, methods(gw))
		}
		assertStored(t, store, "L", oldAccess)
	})
}
