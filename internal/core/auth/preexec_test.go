package auth

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const earlierToken = "gho_SENTINELEARLIERACCESS0123456"

// UC-06 §4.2: the errors of the pre-execution check, and the session and the
// redaction set it returns.
func TestPreExecution(t *testing.T) {
	session := Session{Login: "L", Scopes: []string{ScopeRepo}, Access: ports.NewSecret(oldAccess)}
	for _, tc := range []struct {
		name        string
		left        time.Duration
		setup       func(*testfakes.Store, *testfakes.Gateway)
		check       func(t *testing.T, err error)
		access      string // "" means no session
		credentials []string
	}{
		{name: "not near expiry", left: RefreshThreshold, access: oldAccess,
			credentials: []string{oldAccess, earlierToken, oldAccess, oldRefresh}},
		{name: "refreshed", left: RefreshThreshold - time.Second,
			setup: func(_ *testfakes.Store, gw *testfakes.Gateway) {
				gw.Refreshes = []testfakes.TokenReply{refreshed()}
			}, access: refreshedAccess,
			credentials: []string{oldAccess, earlierToken, oldAccess, oldRefresh, refreshedAccess, refreshedRefresh}},
		{name: "unreadable", left: time.Minute,
			setup: func(s *testfakes.Store, _ *testfakes.Gateway) { s.LoadErr = ports.ErrUnreadable },
			check: func(t *testing.T, err error) {
				var read *CredentialReadError
				if !errors.As(err, &read) || !errors.Is(err, ports.ErrUnreadable) {
					t.Errorf("error = %v", err)
				}
			},
			credentials: []string{oldAccess, earlierToken}},
		{name: "save failure drops the new pair", left: time.Minute,
			setup: func(s *testfakes.Store, gw *testfakes.Gateway) {
				gw.Refreshes = []testfakes.TokenReply{refreshed()}
				s.SaveErr = ports.ErrWriteFailed
			},
			check: func(t *testing.T, err error) {
				var save *RefreshSaveError
				if !errors.As(err, &save) {
					t.Errorf("error = %v", err)
				}
			},
			credentials: []string{oldAccess, earlierToken, oldAccess, oldRefresh}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringIn("L", tc.left))
				if tc.setup != nil {
					tc.setup(store, gw)
				}
				got, credentials, err := PreExecution(context.Background(), store, gw, session,
					ports.NewSecret(earlierToken))

				if tc.check != nil {
					tc.check(t, err)
				} else if err != nil {
					t.Fatalf("error = %v", err)
				}
				if got.Access.Reveal() != tc.access {
					t.Error("not the expected session token")
				}
				if tc.access != "" && (got.Login != "L" || !got.HasScope(ScopeRepo)) {
					t.Errorf("the session lost its login or scopes: %+v", got)
				}
				var values []string
				for _, c := range credentials {
					values = append(values, c.Reveal())
				}
				if !slices.Equal(values, tc.credentials) {
					t.Errorf("%d credentials, want %d in order", len(values), len(tc.credentials))
				}
				if store.LoadCalls != 1 || gw.CallCount(testfakes.MethodGetUser) != 0 {
					t.Errorf("loads %d, GET /user %d", store.LoadCalls, gw.CallCount(testfakes.MethodGetUser))
				}
			})
		})
	}
}

// UC-06 §4.2, S-11: an interrupt is the answer only when no row above it
// applies, and no refresh is sent after it.
func TestPreExecutionInterrupted(t *testing.T) {
	for _, left := range []time.Duration{time.Minute, RefreshThreshold} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, expiringIn("L", left))
			got, _, err := PreExecution(ctx, store, gw, Session{Access: ports.NewSecret(oldAccess)}, ports.Secret{})
			if !errors.Is(err, ErrInterrupted) || !got.Access.IsEmpty() || len(gw.Calls) != 0 {
				t.Errorf("%v left: error %v, requests %d", left, err, len(gw.Calls))
			}
		})
	}
}
