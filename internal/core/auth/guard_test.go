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

const (
	oldRefresh       = "ghr_SENTINELOLDREFRESH0123456789"
	refreshedAccess  = "gho_SENTINELREFRESHEDACCESS01234"
	refreshedRefresh = "ghr_SENTINELREFRESHEDREFRESH0123"
)

// expiringIn is a stored credential with refresh data whose access token
// has left before it expires (call inside a synctest bubble).
func expiringIn(login string, left time.Duration) ports.Credential {
	return ports.Credential{Login: login, Access: ports.NewSecret(oldAccess), Refresh: ports.NewSecret(oldRefresh),
		AccessExpiresAt: time.Now().Add(left).UTC()}
}

func refreshed() testfakes.TokenReply {
	return testfakes.TokenReply{Tokens: ports.TokenSet{Access: ports.NewSecret(refreshedAccess),
		Refresh: ports.NewSecret(refreshedRefresh), AccessExpiresIn: 8 * time.Hour}}
}

func userReply(login string, scopes ...string) testfakes.UserReply {
	return testfakes.UserReply{User: ports.User{Login: login, Scopes: scopes}}
}

func TestGuardNoEntry(t *testing.T) { // AC-12, AC-25 (guard after logout)
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		_, err := Guard(context.Background(), store, gw)
		if !errors.Is(err, ErrNotConnected) {
			t.Fatalf("error = %v, want ErrNotConnected", err)
		}
		if len(gw.Calls) != 0 || store.SaveCalls != 0 {
			t.Fatalf("requests %v, saves %d", methods(gw), store.SaveCalls)
		}
	})
}

func TestGuardStoreErrors(t *testing.T) { // AC-40, AC-41, AC-45
	cases := []struct {
		name  string
		setup func(s *testfakes.Store)
		want  error
	}{
		{"no access token", func(s *testfakes.Store) { s.Put(testfakes.StoreAccount, ports.Credential{Login: "L"}) }, ports.ErrUnreadable},
		{"unparseable", func(s *testfakes.Store) { s.LoadErr = ports.ErrUnreadable }, ports.ErrUnreadable},
		{"unavailable", func(s *testfakes.Store) { s.LoadErr = &ports.UnavailableError{Component: "Linux Secret Service"} }, nil},
		{"refused", func(s *testfakes.Store) { s.LoadErr = ports.ErrAccessRefused }, ports.ErrAccessRefused},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				tc.setup(store)
				_, err := Guard(context.Background(), store, gw)
				if tc.want != nil && !errors.Is(err, tc.want) {
					t.Fatalf("error = %v, want %v", err, tc.want)
				}
				var u *ports.UnavailableError
				if tc.want == nil && !errors.As(err, &u) {
					t.Fatalf("error = %v, want UnavailableError", err)
				}
				if len(gw.Calls) != 0 || store.SaveCalls != 0 {
					t.Fatalf("requests %v, saves %d: nothing may happen", methods(gw), store.SaveCalls)
				}
			})
		})
	}
}

func TestGuardValidTokenIsNotRefreshed(t *testing.T) { // AC-47, S-2
	cases := map[string]func() ports.Credential{
		"token only":         func() ports.Credential { return storedFor("L") },
		"exactly 1 h left":   func() ports.Credential { return expiringIn("L", time.Hour) },
		"expiry, no refresh": func() ports.Credential { c := expiringIn("L", time.Minute); c.Refresh = ports.Secret{}; return c },
	}
	for name, cred := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, cred())
				gw.Users = []testfakes.UserReply{userReply("L", "repo")}
				s, err := Guard(context.Background(), store, gw)
				if err != nil {
					t.Fatalf("Guard() error = %v", err)
				}
				if s.Login != "L" || !slices.Equal(s.Scopes, []string{"repo"}) || s.Access.Reveal() != oldAccess {
					t.Fatalf("session %+v (access is the stored one: %v)", s, s.Access.Reveal() == oldAccess)
				}
				if !slices.Equal(methods(gw), []string{testfakes.MethodGetUser}) || gw.Calls[0].Secret.Reveal() != oldAccess {
					t.Fatalf("requests = %v, want one GET /user with the stored token", methods(gw))
				}
				if store.SaveCalls != 0 {
					t.Fatalf("saves = %d", store.SaveCalls)
				}
			})
		})
	}
	t.Run("token only, 401", func(t *testing.T) { // AC-47 -> AC-36
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, storedFor("L"))
			gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
			if _, err := Guard(context.Background(), store, gw); !errors.Is(err, ports.ErrRejected) {
				t.Fatalf("error = %v, want ErrRejected", err)
			}
			if gw.CallCount(testfakes.MethodRefreshToken) != 0 {
				t.Fatal("a refresh was sent for an entry without refresh data")
			}
		})
	})
}

func TestGuardRefreshesNearExpiry(t *testing.T) { // AC-13, S-2, S-9
	for _, left := range []time.Duration{59 * time.Minute, time.Second, -time.Hour} {
		t.Run(left.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringIn("L", left))
				gw.Refreshes = []testfakes.TokenReply{refreshed()}
				gw.Users = []testfakes.UserReply{userReply("L", "repo")}
				storedBeforeUse := false
				gw.OnCall = func(_ context.Context, m string) error {
					if m == testfakes.MethodGetUser {
						c, err := store.Load()
						storedBeforeUse = err == nil && c.Access.Reveal() == refreshedAccess && c.Refresh.Reveal() == refreshedRefresh
					}
					return nil
				}
				start := time.Now()
				s, err := Guard(context.Background(), store, gw)
				if err != nil {
					t.Fatalf("Guard() error = %v", err)
				}
				if want := []string{testfakes.MethodRefreshToken, testfakes.MethodGetUser}; !slices.Equal(methods(gw), want) {
					t.Fatalf("requests = %v, want %v", methods(gw), want)
				}
				if gw.Calls[0].Secret.Reveal() != oldRefresh || gw.Calls[1].Secret.Reveal() != refreshedAccess {
					t.Fatal("refresh did not send the stored refresh token, or GET /user did not use the new access token")
				}
				if !storedBeforeUse {
					t.Fatal("the new pair was not stored before the request that uses it")
				}
				if store.SaveCalls != 1 || s.Access.Reveal() != refreshedAccess {
					t.Fatalf("saves = %d (want 1); session uses the new token: %v", store.SaveCalls, s.Access.Reveal() == refreshedAccess)
				}
				assertStored(t, store, "L", refreshedAccess)
				if c, _ := store.Load(); !c.AccessExpiresAt.Equal(start.Add(8 * time.Hour)) {
					t.Fatalf("stored expiry = %v, want %v", c.AccessExpiresAt, start.Add(8*time.Hour))
				}
			})
		})
	}
}

func TestGuardRefreshWithoutNewExpiry(t *testing.T) { // ADR-0004 item 1: nothing invented
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, expiringIn("L", time.Minute))
		gw.Refreshes = []testfakes.TokenReply{{Tokens: ports.TokenSet{Access: ports.NewSecret(refreshedAccess)}}}
		gw.Users = []testfakes.UserReply{userReply("L", "repo")}
		if _, err := Guard(context.Background(), store, gw); err != nil {
			t.Fatal(err)
		}
		c, _ := store.Load()
		if !c.AccessExpiresAt.IsZero() || !c.Refresh.IsEmpty() {
			t.Fatal("an expiry or refresh token was invented")
		}
	})
}

func TestGuardRefreshRejected(t *testing.T) { // AC-14
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, expiringIn("L", time.Minute))
		gw.Refreshes = []testfakes.TokenReply{{Err: ports.ErrRejected}}
		gw.Users = []testfakes.UserReply{userReply("L", "repo")}
		_, err := Guard(context.Background(), store, gw)
		if !errors.Is(err, ports.ErrRejected) {
			t.Fatalf("error = %v, want ErrRejected", err)
		}
		if !slices.Equal(methods(gw), []string{testfakes.MethodRefreshToken}) || store.SaveCalls != 0 {
			t.Fatalf("requests %v, saves %d", methods(gw), store.SaveCalls)
		}
	})
}

func TestGuardRefreshSaveFails(t *testing.T) { // AC-15, D-034(4)
	for _, cause := range []error{ports.ErrWriteFailed, ports.ErrAccessRefused} {
		t.Run(cause.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringIn("L", time.Minute))
				store.SaveErr = cause
				gw.Refreshes = []testfakes.TokenReply{refreshed()}
				gw.Users = []testfakes.UserReply{userReply("L", "repo")}
				_, err := Guard(context.Background(), store, gw)
				var rs *RefreshSaveError
				if !errors.As(err, &rs) || !errors.Is(err, cause) {
					t.Fatalf("error = %v, want RefreshSaveError wrapping %v", err, cause)
				}
				if gw.CallCount(testfakes.MethodGetUser) != 0 {
					t.Fatal("a request was sent after the failed write")
				}
				for _, verb := range []string{"%v", "%+v", "%#v"} {
					if s := fmt.Sprintf(verb, err); containsSentinel(s) {
						t.Fatalf("%s leaks: %q", verb, s)
					}
				}
			})
		})
	}
}

func TestGuardRefreshFailureContinues(t *testing.T) { // AC-16, AC-56 (A-2)
	failures := []error{
		&ports.NetworkError{Step: ports.StepRefresh, Timeout: true},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 502},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 200, Detail: text.Sanitize("malformed response body")},
		&ports.UnexpectedError{Step: ports.StepRefresh, Status: 307, Detail: text.Sanitize("redirect not followed")},
		&ports.RateLimitError{Step: ports.StepRefresh, ResetAt: time.Unix(1800000000, 0)},
	}
	for _, f := range failures {
		for _, then401 := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/then401=%v", f, then401), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					store, gw := testfakes.NewStore(), &testfakes.Gateway{}
					store.Put(testfakes.StoreAccount, expiringIn("L", 10*time.Minute))
					gw.Refreshes = []testfakes.TokenReply{{Err: f}}
					gw.Users = []testfakes.UserReply{userReply("L", "repo")}
					if then401 {
						gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
					}
					s, err := Guard(context.Background(), store, gw)
					if then401 {
						if !errors.Is(err, ports.ErrRejected) {
							t.Fatalf("error = %v, want ErrRejected (AC-36)", err)
						}
					} else if err != nil || s.Access.Reveal() != oldAccess {
						t.Fatalf("Guard() = %v; want to continue with the current token", err)
					}
					if want := []string{testfakes.MethodRefreshToken, testfakes.MethodGetUser}; !slices.Equal(methods(gw), want) ||
						gw.Calls[1].Secret.Reveal() != oldAccess {
						t.Fatalf("requests = %v, want refresh then GET /user with the current token", methods(gw))
					}
					if store.SaveCalls != 0 {
						t.Fatal("the store was written")
					}
					assertStored(t, store, "L", oldAccess)
				})
			})
		}
	}
}

func TestGuardInterruptAroundTheRefreshWrite(t *testing.T) { // AC-35, A-3
	cases := map[string]func(gw *testfakes.Gateway, store *testfakes.Store, cancel func()){
		"after the response, before the write": func(gw *testfakes.Gateway, _ *testfakes.Store, cancel func()) {
			gw.OnCall = func(_ context.Context, m string) error {
				if m == testfakes.MethodRefreshToken {
					cancel() // the reply still arrives
				}
				return nil
			}
		},
		"inside the write": func(_ *testfakes.Gateway, store *testfakes.Store, cancel func()) { store.OnSave = cancel },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringIn("L", time.Minute))
				gw.Refreshes = []testfakes.TokenReply{refreshed()}
				gw.Users = []testfakes.UserReply{userReply("L", "repo")}
				ctx, cancel := context.WithCancel(context.Background())
				setup(gw, store, cancel)
				_, err := Guard(ctx, store, gw)
				if !errors.Is(err, ErrInterrupted) {
					t.Fatalf("error = %v, want ErrInterrupted", err)
				}
				assertStored(t, store, "L", refreshedAccess)
				if c, _ := store.Load(); c.Refresh.Reveal() != refreshedRefresh {
					t.Fatal("the stored pair is incomplete")
				}
				if gw.CallCount(testfakes.MethodGetUser) != 0 {
					t.Fatal("a request was sent after the interrupt")
				}
			})
		})
	}
}

func TestGuardInterruptDuringARequest(t *testing.T) {
	for _, method := range []string{testfakes.MethodRefreshToken, testfakes.MethodGetUser} {
		t.Run(method, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringIn("L", time.Minute))
				gw.Refreshes = []testfakes.TokenReply{refreshed()}
				gw.Users = []testfakes.UserReply{userReply("L", "repo")}
				ctx, cancel := context.WithCancel(context.Background())
				gw.OnCall = func(ctx context.Context, m string) error {
					if m != method {
						return nil
					}
					cancel()
					return ctx.Err()
				}
				if _, err := Guard(ctx, store, gw); !errors.Is(err, ErrInterrupted) {
					t.Fatalf("error = %v, want ErrInterrupted", err)
				}
				if last := gw.Calls[len(gw.Calls)-1].Method; last != method {
					t.Fatalf("a request (%s) was sent after the interrupt", last)
				}
				if method == testfakes.MethodRefreshToken && store.SaveCalls != 0 {
					t.Fatal("the store was written although no pair arrived")
				}
			})
		})
	}
}

func TestGuardValidationFailures(t *testing.T) { // AC-36, AC-52, AC-54
	forbidden := &ports.UnexpectedError{Step: ports.StepValidation, Status: 403, Detail: text.Sanitize("Resource not accessible")}
	cases := []struct {
		name  string
		err   error
		check func(error) bool
	}{
		{"401", ports.ErrRejected, func(e error) bool { return errors.Is(e, ports.ErrRejected) }},
		{"network", &ports.NetworkError{Step: ports.StepValidation}, func(e error) bool { var n *ports.NetworkError; return errors.As(e, &n) }},
		{"5xx", &ports.UnexpectedError{Step: ports.StepValidation, Status: 503}, func(e error) bool {
			var u *ports.UnexpectedError
			return errors.As(e, &u) && u.ServerError()
		}},
		{"rate limit", &ports.RateLimitError{Step: ports.StepValidation}, func(e error) bool { var r *ports.RateLimitError; return errors.As(e, &r) }},
		{"403", forbidden, func(e error) bool {
			var a *AccessRestrictedError
			return errors.As(e, &a) && a.Detail.String() == "Resource not accessible"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, storedFor("L"))
				gw.Users = []testfakes.UserReply{{Err: tc.err}, userReply("L", "repo")}
				_, err := Guard(context.Background(), store, gw)
				if !tc.check(err) {
					t.Fatalf("error = %v", err)
				}
				if len(gw.Calls) != 1 || store.SaveCalls != 0 {
					t.Fatalf("requests %v, saves %d: one GET /user, no re-send, no write", methods(gw), store.SaveCalls)
				}
			})
		})
	}
}

func TestGuardRenamedLogin(t *testing.T) { // AC-39, AC-55 (A-1)
	for _, saveFails := range []bool{false, true} {
		t.Run(fmt.Sprintf("re-key write fails=%v", saveFails), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, storedFor("L"))
				gw.Users = []testfakes.UserReply{userReply("L2", "repo")}
				if saveFails {
					store.SaveErr = ports.ErrWriteFailed
				}
				s, err := Guard(context.Background(), store, gw)
				if err != nil || s.Login != "L2" || s.Access.Reveal() != oldAccess {
					t.Fatalf("Guard() = %+v, %v; want to proceed as L2", s, err)
				}
				want := "L2"
				if saveFails {
					want = "L"
				}
				assertStored(t, store, want, oldAccess)
				if store.SaveCalls != 1 {
					t.Fatalf("saves = %d, want 1", store.SaveCalls)
				}
			})
		})
	}
	t.Run("refreshed then re-keyed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, expiringIn("L", time.Minute))
			gw.Refreshes = []testfakes.TokenReply{refreshed()}
			gw.Users = []testfakes.UserReply{userReply("L2", "repo")}
			if s, err := Guard(context.Background(), store, gw); err != nil || s.Login != "L2" {
				t.Fatalf("Guard() = %+v, %v", s, err)
			}
			assertStored(t, store, "L2", refreshedAccess)
			if c, _ := store.Load(); c.Refresh.Reveal() != refreshedRefresh || store.SaveCalls != 2 {
				t.Fatalf("saves = %d; refresh token kept: %v", store.SaveCalls, c.Refresh.Reveal() == refreshedRefresh)
			}
		})
	})
	t.Run("write carrying a refreshed pair fails", func(t *testing.T) { // AC-55 last sentence -> AC-15
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, expiringIn("L", time.Minute))
			store.SaveErr = ports.ErrWriteFailed
			gw.Refreshes = []testfakes.TokenReply{refreshed()}
			gw.Users = []testfakes.UserReply{userReply("L2", "repo")}
			_, err := Guard(context.Background(), store, gw)
			var rs *RefreshSaveError
			if !errors.As(err, &rs) || gw.CallCount(testfakes.MethodGetUser) != 0 {
				t.Fatalf("error = %v, requests %v; want RefreshSaveError before GET /user", err, methods(gw))
			}
		})
	})
}

func TestSessionNeverFormatsTheToken(t *testing.T) { // AC-29
	s := Session{Login: "L", Scopes: []string{"repo"}, Access: ports.NewSecret(refreshedAccess)}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if out := fmt.Sprintf(verb, s); containsSentinel(out) {
			t.Errorf("%s leaks: %q", verb, out)
		}
	}
}
