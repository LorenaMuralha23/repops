package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

func TestCheckPermission(t *testing.T) { // AC-17, AC-18, AC-22, S-18
	cases := []struct {
		scopes []string
		op     Operation
		want   Permission
		err    error
	}{
		{[]string{"repo"}, OpVisibility, PermissionGranted, nil},
		{[]string{"delete_repo", "repo"}, OpVisibility, PermissionGranted, nil},
		{[]string{"read:org"}, OpVisibility, 0, ErrInsufficientPermission},
		{nil, OpVisibility, 0, ErrInsufficientPermission},
		{[]string{"repo"}, OpDelete, PermissionNeedsUpgrade, nil},
		{[]string{"delete_repo", "repo"}, OpDelete, PermissionGranted, nil},
		{[]string{"delete_repo"}, OpDelete, 0, ErrInsufficientPermission},
		{nil, OpDelete, 0, ErrInsufficientPermission},
	}
	for _, tc := range cases {
		got, err := CheckPermission(Session{Login: "L", Scopes: tc.scopes}, tc.op)
		if got != tc.want || !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
			t.Errorf("CheckPermission(%v, %v) = %v, %v; want %v, %v", tc.scopes, tc.op, got, err, tc.want, tc.err)
		}
	}
	if OpDelete.String() != "OpDelete" || Permission(9).String() != "Permission(9)" {
		t.Error("String methods are wrong")
	}
}

// upgradeEvents records what UpgradeDelete asked the UI to show, in order.
type upgradeEvents struct{ log []string }

func (e *upgradeEvents) DeletePermissionNotice() { e.log = append(e.log, "delete-notice") }
func (e *upgradeEvents) ShowDeviceCode(c ports.DeviceCode, login string) {
	e.log = append(e.log, "code:"+c.UserCode.String()+" as "+login)
}

func connectedSession() Session {
	return Session{Login: "L", Scopes: []string{"repo"}, Access: ports.NewSecret(oldAccess)}
}

// upgradeFixture: an entry for L with "repo" only, and an upgrade flow
// approved by login with scopes.
func upgradeFixture(login string, scopes ...string) (*testfakes.Store, *testfakes.Gateway, *upgradeEvents) {
	store, gw := testfakes.NewStore(), &testfakes.Gateway{}
	store.Put(testfakes.StoreAccount, storedFor("L"))
	grantFlow(gw, login, scopes...)
	return store, gw, &upgradeEvents{}
}

func assertUnchanged(t *testing.T, store *testfakes.Store) {
	t.Helper()
	assertStored(t, store, "L", oldAccess)
}

func TestUpgradeGranted(t *testing.T) { // AC-19, AC-20
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := upgradeFixture("L", "delete_repo", "repo")
		start := time.Now()
		s, err := UpgradeDelete(context.Background(), store, gw, connectedSession(), ui)
		if err != nil {
			t.Fatalf("UpgradeDelete() error = %v", err)
		}
		// QA-V27 (P14, P15): the full new credential is stored, expiry from
		// the time the token was received (first poll at +interval).
		if c, _ := store.Load(); c.Refresh.Reveal() != newRefresh || !c.AccessExpiresAt.Equal(start.Add(interval+8*time.Hour)) {
			t.Fatalf("stored expiry %v, want %v (refresh token stored: %v)", c.AccessExpiresAt, start.Add(interval+8*time.Hour), c.Refresh.Reveal() == newRefresh)
		}
		if want := []string{"delete-notice", "code:WDJB-MJHT as L"}; !slices.Equal(ui.log, want) {
			t.Fatalf("UI = %v, want %v", ui.log, want)
		}
		if scopes := gw.Calls[0].Scopes; !slices.Equal(scopes, []string{"repo", "delete_repo"}) {
			t.Fatalf("device flow scopes = %v, want [repo delete_repo]", scopes)
		}
		if s.Login != "L" || !s.HasScope("delete_repo") || s.Access.Reveal() != newAccess {
			t.Fatalf("session = %+v", s)
		}
		if p, err := CheckPermission(s, OpDelete); err != nil || p != PermissionGranted {
			t.Fatalf("CheckPermission after upgrade = %v, %v", p, err)
		}
		if store.SaveCalls != 1 {
			t.Fatalf("saves = %d", store.SaveCalls)
		}
		assertStored(t, store, "L", newAccess)
	})
}

func TestUpgradeCancelled(t *testing.T) { // AC-21, AC-34 (upgrade)
	cases := []struct {
		name  string
		setup func(gw *testfakes.Gateway, cancel func())
		cause error
	}{
		{"denied", func(gw *testfakes.Gateway, _ func()) { gw.Polls[0] = testfakes.PollReply{Err: ports.ErrDenied} }, ports.ErrDenied},
		{"expired on GitHub", func(gw *testfakes.Gateway, _ func()) { gw.Polls[0] = testfakes.PollReply{Err: ports.ErrExpired} }, ports.ErrExpired},
		{"abandoned (local expiry)", func(gw *testfakes.Gateway, _ func()) {
			gw.DeviceCodes[0].Code.ExpiresIn = 12 * time.Second
			gw.Polls = []testfakes.PollReply{{Result: ports.PollResult{Status: ports.PollPending}}, {Result: ports.PollResult{Status: ports.PollPending}}}
		}, ports.ErrExpired},
		{"interrupted while waiting", func(gw *testfakes.Gateway, cancel func()) {
			gw.Polls = slices.Insert(gw.Polls, 0, testfakes.PollReply{Result: ports.PollResult{Status: ports.PollPending}})
			time.AfterFunc(7*time.Second, cancel)
		}, ErrInterrupted},
		{"interrupted during the device-code request", func(gw *testfakes.Gateway, cancel func()) {
			gw.OnCall = func(ctx context.Context, m string) error { cancel(); return ctx.Err() }
		}, ErrInterrupted},
		{"interrupted after the token, before the write", func(gw *testfakes.Gateway, cancel func()) {
			gw.OnCall = func(_ context.Context, m string) error {
				if m == testfakes.MethodGetUser {
					cancel()
				}
				return nil
			}
		}, ErrInterrupted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw, ui := upgradeFixture("L", "delete_repo", "repo")
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				tc.setup(gw, cancel)
				_, err := UpgradeDelete(ctx, store, gw, connectedSession(), ui)
				var ce *CancelledError
				if !errors.As(err, &ce) || !errors.Is(err, tc.cause) {
					t.Fatalf("error = %v, want CancelledError(%v)", err, tc.cause)
				}
				if store.SaveCalls != 0 {
					t.Fatal("the store was written")
				}
				assertUnchanged(t, store)
				if s := fmt.Sprintf("%+v", err); containsSentinel(s) {
					t.Fatalf("error leaks: %q", s)
				}
			})
		})
	}
}

func TestUpgradeRefused(t *testing.T) { // AC-23, AC-24, AC-46, AC-49, AC-58, AC-59, AC-62, AC-63
	forbidden := &ports.UnexpectedError{Step: ports.StepValidation, Status: 403, Detail: text.Sanitize("SAML enforcement")}
	reset := time.Unix(1800000000, 0)
	cases := []struct {
		name     string
		login    string
		scopes   []string
		setup    func(store *testfakes.Store, gw *testfakes.Gateway)
		lastCall string
		check    func(error) bool
	}{
		{"other account", "M", []string{"delete_repo", "repo"}, nil, testfakes.MethodGetUser, func(e error) bool {
			var m *AccountMismatchError
			return errors.As(e, &m) && m.Other == "M" && m.Connected == "L" && m.OtherGrantedDelete
		}},
		{"delete_repo not granted", "L", []string{"repo"}, nil, testfakes.MethodGetUser,
			func(e error) bool { return errors.Is(e, ErrDeleteNotGranted) }},
		{"repo not granted", "L", []string{"delete_repo"}, nil, testfakes.MethodGetUser, // QA-V25 (ii)
			func(e error) bool {
				return errors.Is(e, ErrInsufficientPermission) && !errors.Is(e, ErrDeleteNotGranted)
			}},
		{"other account without delete_repo", "M", []string{"repo"}, nil, testfakes.MethodGetUser, func(e error) bool { // QA-V25 (i)
			var m *AccountMismatchError
			return errors.As(e, &m) && m.Other == "M" && !m.OtherGrantedDelete
		}},
		{"save fails", "L", []string{"delete_repo", "repo"}, func(s *testfakes.Store, _ *testfakes.Gateway) { s.SaveErr = ports.ErrWriteFailed },
			testfakes.MethodGetUser, func(e error) bool { var se *SaveError; return errors.As(e, &se) && errors.Is(e, ports.ErrWriteFailed) }},
		{"network at device code", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.DeviceCodes[0] = testfakes.DeviceCodeReply{Err: &ports.NetworkError{Step: ports.StepDeviceCode}}
		}, testfakes.MethodRequestDeviceCode, isNetwork},
		{"network at poll", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Polls[0] = testfakes.PollReply{Err: &ports.NetworkError{Step: ports.StepPoll}}
		}, testfakes.MethodPollDeviceToken, isNetwork},
		{"network at validation", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[0] = testfakes.UserReply{Err: &ports.NetworkError{Step: ports.StepValidation}}
		}, testfakes.MethodGetUser, isNetwork},
		{"rate limit at device code", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.DeviceCodes[0] = testfakes.DeviceCodeReply{Err: &ports.RateLimitError{Step: ports.StepDeviceCode, ResetAt: reset}}
		}, testfakes.MethodRequestDeviceCode, isRateLimit},
		{"rate limit at poll", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Polls[0] = testfakes.PollReply{Err: &ports.RateLimitError{Step: ports.StepPoll, Secondary: true}}
		}, testfakes.MethodPollDeviceToken, isRateLimit},
		{"rate limit at validation", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[0] = testfakes.UserReply{Err: &ports.RateLimitError{Step: ports.StepValidation}}
		}, testfakes.MethodGetUser, isRateLimit},
		{"403 at validation", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[0] = testfakes.UserReply{Err: forbidden}
		}, testfakes.MethodGetUser, func(e error) bool {
			var a *AccessRestrictedError
			return errors.As(e, &a) && a.Detail.String() == "SAML enforcement"
		}},
		{"401 at validation", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users[0] = testfakes.UserReply{Err: ports.ErrRejected}
		}, testfakes.MethodGetUser, func(e error) bool { return errors.Is(e, ports.ErrRejected) }},
		{"server error at device code", "L", nil, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.DeviceCodes[0] = testfakes.DeviceCodeReply{Err: &ports.UnexpectedError{Step: ports.StepDeviceCode, Status: 502}}
		}, testfakes.MethodRequestDeviceCode, func(e error) bool { var u *ports.UnexpectedError; return errors.As(e, &u) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				scopes := tc.scopes
				if scopes == nil {
					scopes = []string{"delete_repo", "repo"}
				}
				store, gw, ui := upgradeFixture(tc.login, scopes...)
				if tc.setup != nil {
					tc.setup(store, gw)
				}
				_, err := UpgradeDelete(context.Background(), store, gw, connectedSession(), ui)
				if !tc.check(err) {
					t.Fatalf("error = %v", err)
				}
				var ce *CancelledError
				if errors.As(err, &ce) {
					t.Fatalf("error = %v: a failure is not a cancellation (exit 1, not 4)", err)
				}
				if last := gw.Calls[len(gw.Calls)-1].Method; last != tc.lastCall {
					t.Fatalf("last request %s, want %s: nothing may follow it", last, tc.lastCall)
				}
				assertUnchanged(t, store)
				if s := fmt.Sprintf("%+v", err); containsSentinel(s) {
					t.Fatalf("error leaks: %q", s)
				}
			})
		})
	}
}

func isNetwork(e error) bool   { var n *ports.NetworkError; return errors.As(e, &n) }
func isRateLimit(e error) bool { var r *ports.RateLimitError; return errors.As(e, &r) }

func TestUpgradeInterruptInsideTheWriteIsGranted(t *testing.T) { // AC-57 (upgrade), A-3
	synctest.Test(t, func(t *testing.T) {
		store, gw, ui := upgradeFixture("L", "delete_repo", "repo")
		ctx, cancel := context.WithCancel(context.Background())
		store.OnSave = cancel
		s, err := UpgradeDelete(ctx, store, gw, connectedSession(), ui)
		if err != nil || !s.HasScope("delete_repo") {
			t.Fatalf("UpgradeDelete() = %+v, %v; want granted", s, err)
		}
		assertStored(t, store, "L", newAccess)
	})
}

func TestUpgradeErrorTexts(t *testing.T) {
	if got := (&CancelledError{Cause: ports.ErrDenied}).Error(); got != "the delete permission request was cancelled: "+ports.ErrDenied.Error() {
		t.Errorf("CancelledError text = %q", got)
	}
	if got := (&AccountMismatchError{Connected: "L", Other: "M"}).Error(); containsSentinel(got) || got == "" {
		t.Errorf("AccountMismatchError text = %q", got)
	}
}

func TestCheckPermissionForListing(t *testing.T) { // UC-02 S-2, AC-22, AC-23
	if p, err := CheckPermission(Session{Login: "L", Scopes: []string{"repo"}}, OpList); err != nil || p != PermissionGranted {
		t.Fatalf("repo only: %v, %v; want granted (no delete permission needed, FR-33)", p, err)
	}
	if _, err := CheckPermission(Session{Login: "L", Scopes: []string{"read:org"}}, OpList); !errors.Is(err, ErrInsufficientPermission) {
		t.Fatalf("without repo: %v, want ErrInsufficientPermission", err)
	}
	if OpList.String() != "OpList" {
		t.Errorf("OpList.String() = %q", OpList.String())
	}
}
