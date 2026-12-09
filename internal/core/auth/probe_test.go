package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const probeToken = "probe-access-token"

func listing403(sso bool) *ports.ForbiddenError {
	return &ports.ForbiddenError{Step: ports.StepListing, SSO: sso, Detail: text.Sanitize("Resource protected")}
}

func TestProbeForbidden(t *testing.T) { // UC-02 AC-15, ADR-0005 item 4a, D-038(2), BR-11; plan A-5
	restricted := func(detail string, undetermined bool) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			t.Helper()
			var a *AccessRestrictedError
			if !errors.As(err, &a) || a.Detail.String() != detail || a.Undetermined != undetermined {
				t.Fatalf("error = %#v, want AccessRestrictedError{%q, Undetermined: %v}", err, detail, undetermined)
			}
		}
	}
	is := func(want error) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			t.Helper()
			if !errors.Is(err, want) {
				t.Fatalf("error = %v, want %v", err, want)
			}
		}
	}
	unexpected := func(status int, detail string) error {
		return &ports.UnexpectedError{Step: ports.StepValidation, Status: status, Detail: text.Sanitize(detail)}
	}
	cases := []struct {
		name  string
		sso   bool
		reply *testfakes.UserReply // nil: no probe expected
		check func(*testing.T, error)
	}{
		{"SSO header: no probe", true, nil, restricted("single sign-on authorization required", false)},
		{"probe 401", false, &testfakes.UserReply{Err: ports.ErrRejected}, is(ports.ErrRejected)},
		{"probe rate limit", false, &testfakes.UserReply{Err: &ports.RateLimitError{Step: ports.StepValidation}},
			func(t *testing.T, err error) {
				var r *ports.RateLimitError
				if !errors.As(err, &r) {
					t.Fatalf("error = %v, want the probe's RateLimitError", err)
				}
			}},
		{"probe 403", false, &testfakes.UserReply{Err: unexpected(403, "Account suspended")}, restricted("Account suspended", false)},
		{"probe 200 without repo", false, &testfakes.UserReply{User: ports.User{Login: "L", Scopes: []string{"read:org"}}},
			is(ErrPermissionRemoved)},
		{"probe 200 with no scope at all", false, &testfakes.UserReply{User: ports.User{Login: "L", Scopes: []string{}}},
			is(ErrPermissionRemoved)},
		{"probe 200 with repo: undetermined", false, &testfakes.UserReply{User: ports.User{Login: "L", Scopes: []string{"repo"}}},
			restricted("Resource protected", true)},
		{"probe network error", false, &testfakes.UserReply{Err: &ports.NetworkError{Step: ports.StepValidation}},
			restricted("Resource protected", true)},
		{"probe timeout", false, &testfakes.UserReply{Err: &ports.NetworkError{Step: ports.StepValidation, Timeout: true}},
			restricted("Resource protected", true)},
		{"probe 5xx", false, &testfakes.UserReply{Err: unexpected(503, "")}, restricted("Resource protected", true)},
		{"probe unparseable", false, &testfakes.UserReply{Err: unexpected(200, "malformed response body")},
			restricted("Resource protected", true)},
		{"probe redirect (A-5)", false, &testfakes.UserReply{Err: unexpected(307, "redirect not followed")},
			restricted("Resource protected", true)},
		{"probe 200 without X-OAuth-Scopes (A-5)", false,
			&testfakes.UserReply{Err: unexpected(200, "missing X-OAuth-Scopes header")}, restricted("Resource protected", true)},
		{"probe other 4xx", false, &testfakes.UserReply{Err: unexpected(404, "Not Found")}, restricted("Resource protected", true)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gw := &testfakes.Gateway{}
			if tc.reply != nil {
				gw.Users = []testfakes.UserReply{*tc.reply}
			}
			err := ProbeForbidden(context.Background(), gw, ports.NewSecret(probeToken), []string{ScopeRepo}, listing403(tc.sso))
			tc.check(t, err)
			want := 1
			if tc.reply == nil {
				want = 0
			}
			if n := gw.CallCount(testfakes.MethodGetUser); n != want || len(gw.Calls) != want {
				t.Fatalf("requests = %d (GET /user %d), want exactly %d probe(s), never repeated", len(gw.Calls), n, want)
			}
			if want == 1 && gw.Calls[0].Secret.Reveal() != probeToken {
				t.Fatal("the probe did not use the session token")
			}
		})
	}
}

func TestProbeForbiddenRequiresEveryScope(t *testing.T) { // ADR-0005 item 4a row 4: delete needs repo + delete_repo
	gw := &testfakes.Gateway{Users: []testfakes.UserReply{{User: ports.User{Login: "L", Scopes: []string{"repo"}}}}}
	err := ProbeForbidden(context.Background(), gw, ports.NewSecret("t"), []string{ScopeRepo, ScopeDeleteRepo}, listing403(false))
	if !errors.Is(err, ErrPermissionRemoved) {
		t.Fatalf("error = %v, want ErrPermissionRemoved", err)
	}
}

func TestProbeForbiddenInterrupted(t *testing.T) { // UC-02 AC-25: an interrupt during the probe is an interrupt
	t.Run("already cancelled: no probe", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		gw := &testfakes.Gateway{Users: []testfakes.UserReply{{User: ports.User{Login: "L", Scopes: []string{"repo"}}}}}
		if err := ProbeForbidden(ctx, gw, ports.NewSecret("t"), []string{ScopeRepo}, listing403(false)); !errors.Is(err, ErrInterrupted) {
			t.Fatalf("error = %v, want ErrInterrupted", err)
		}
		if len(gw.Calls) != 0 {
			t.Fatal("a probe was sent after the interrupt")
		}
	})
	t.Run("in flight", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		gw := &testfakes.Gateway{OnCall: func(ctx context.Context, _ string) error { cancel(); return ctx.Err() }}
		if err := ProbeForbidden(ctx, gw, ports.NewSecret("t"), []string{ScopeRepo}, listing403(false)); !errors.Is(err, ErrInterrupted) {
			t.Fatalf("error = %v, want ErrInterrupted", err)
		}
	})
}

func TestProbeErrorTexts(t *testing.T) { // UC-02 spec §4.5 message intents
	und := &AccessRestrictedError{Detail: text.Sanitize("Resource protected"), Undetermined: true}
	if got := und.Error(); got != "access restricted by GitHub: Resource protected; cause could not be determined" {
		t.Errorf("undetermined text = %q", got)
	}
	if got := (&AccessRestrictedError{Undetermined: true}).Error(); got != "access restricted by GitHub; cause could not be determined" {
		t.Errorf("undetermined without detail = %q", got)
	}
	if got := ErrPermissionRemoved.Error(); !strings.Contains(got, "insufficient permission") ||
		!strings.Contains(got, "a required permission was removed") {
		t.Errorf("ErrPermissionRemoved = %q", got)
	}
	if errors.Is(ErrPermissionRemoved, ErrInsufficientPermission) {
		t.Error("ErrPermissionRemoved must stay distinct from the connect-time ErrInsufficientPermission")
	}
}

// UC-06 plan §6.5, ADR-0005 item 4a: the three results of the probe.
func TestProbeAccess(t *testing.T) {
	unexpected := func(status int) error {
		return &ports.UnexpectedError{Step: ports.StepValidation, Status: status, Detail: text.Sanitize("m")}
	}
	rateLimit := &ports.RateLimitError{Step: ports.StepValidation}
	isRateLimit := func(err error) bool { var r *ports.RateLimitError; return errors.As(err, &r) }
	isRestricted := func(err error) bool { var a *AccessRestrictedError; return errors.As(err, &a) && !a.Undetermined }
	isRejected := func(err error) bool { return errors.Is(err, ports.ErrRejected) }
	none := func(err error) bool { return err == nil }
	granted := testfakes.UserReply{User: ports.User{Login: "L", Scopes: []string{"repo", "delete_repo"}}}
	for _, tc := range []struct {
		name  string
		reply testfakes.UserReply
		reach Reach
		ok    func(error) bool
	}{
		{"every scope", granted, ReachRepository, none},
		{"a scope missing", testfakes.UserReply{User: ports.User{Scopes: []string{"repo"}}}, ReachGlobal,
			func(err error) bool { return errors.Is(err, ErrPermissionRemoved) }},
		{"401", testfakes.UserReply{Err: ports.ErrRejected}, ReachGlobal, isRejected},
		{"untyped 401", testfakes.UserReply{Err: unexpected(401)}, ReachGlobal, isRejected},
		{"rate limit", testfakes.UserReply{Err: rateLimit}, ReachGlobal, isRateLimit},
		{"untyped 429", testfakes.UserReply{Err: unexpected(429)}, ReachGlobal, isRateLimit},
		{"403", testfakes.UserReply{Err: unexpected(403)}, ReachGlobal, isRestricted},
		{"typed 403", testfakes.UserReply{Err: &ports.ForbiddenError{}}, ReachGlobal, isRestricted},
		{"network error", testfakes.UserReply{Err: &ports.NetworkError{}}, ReachUndetermined, none},
		{"deadline", testfakes.UserReply{Err: context.DeadlineExceeded}, ReachUndetermined, none},
		{"5xx", testfakes.UserReply{Err: unexpected(502)}, ReachUndetermined, none},
		{"redirect", testfakes.UserReply{Err: unexpected(307)}, ReachUndetermined, none},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gw := &testfakes.Gateway{Users: []testfakes.UserReply{tc.reply}}
			reach, err := ProbeAccess(context.Background(), gw, ports.NewSecret("t"), []string{ScopeRepo, ScopeDeleteRepo})
			if reach != tc.reach || !tc.ok(err) {
				t.Errorf("reach %v, error %v; want %v", reach, err, tc.reach)
			}
			if gw.CallCount(testfakes.MethodGetUser) != 1 || len(gw.Calls) != 1 {
				t.Errorf("requests = %d, want one probe", len(gw.Calls))
			}
		})
	}
}

// QA-P6-06: an answer that arrived keeps its class despite an interrupt; only
// an aborted probe is "interrupted".
func TestProbeAccessInterrupt(t *testing.T) {
	t.Run("answer arrived", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		gw := &testfakes.Gateway{Users: []testfakes.UserReply{{Err: &ports.RateLimitError{}}},
			OnCall: func(context.Context, string) error { cancel(); return nil }}
		reach, err := ProbeAccess(ctx, gw, ports.NewSecret("t"), []string{ScopeRepo})
		var limit *ports.RateLimitError
		if reach != ReachGlobal || !errors.As(err, &limit) {
			t.Errorf("reach %v, error %v; want the rate limit", reach, err)
		}
	})
	t.Run("aborted", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		gw := &testfakes.Gateway{OnCall: func(ctx context.Context, _ string) error { cancel(); return ctx.Err() }}
		if reach, err := ProbeAccess(ctx, gw, ports.NewSecret("t"), nil); reach != 0 || !errors.Is(err, ErrInterrupted) {
			t.Errorf("reach %v, error %v; want ErrInterrupted", reach, err)
		}
	})
	// QA-V90: a failure that does not classify, under an interrupt, reads as
	// interrupted, whatever the error is.
	t.Run("unclassified failure under an interrupt", func(t *testing.T) {
		for name, e := range map[string]error{
			"network": &ports.NetworkError{},
			"5xx":     &ports.UnexpectedError{Status: 502},
			"404":     &ports.UnexpectedError{Status: 404},
		} {
			ctx, cancel := context.WithCancel(context.Background())
			gw := &testfakes.Gateway{Users: []testfakes.UserReply{{Err: e}},
				OnCall: func(context.Context, string) error { cancel(); return nil }}
			if reach, err := ProbeAccess(ctx, gw, ports.NewSecret("t"), nil); reach != 0 || !errors.Is(err, ErrInterrupted) {
				t.Errorf("%s: reach %v, error %v; want ErrInterrupted", name, reach, err)
			}
		}
	})
	t.Run("already cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		gw := &testfakes.Gateway{}
		reach, err := ProbeAccess(ctx, gw, ports.NewSecret("t"), nil)
		if reach != 0 || !errors.Is(err, ErrInterrupted) || len(gw.Calls) != 0 {
			t.Errorf("reach %v, error %v, requests %d", reach, err, len(gw.Calls))
		}
	})
}

// QA-V82, UC-06 plan section 6.5: an expired deadline is a failed probe, never
// an interrupt.
func TestProbeAccessDeadline(t *testing.T) {
	t.Run("already expired", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		reach, err := ProbeAccess(ctx, &testfakes.Gateway{}, ports.NewSecret("t"), nil)
		if reach != ReachUndetermined || err != nil {
			t.Errorf("reach %v, error %v; want undetermined", reach, err)
		}
	})
	t.Run("expires in flight", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			gw := &testfakes.Gateway{OnCall: func(ctx context.Context, _ string) error { <-ctx.Done(); return ctx.Err() }}
			reach, err := ProbeAccess(ctx, gw, ports.NewSecret("t"), nil)
			if reach != ReachUndetermined || err != nil {
				t.Errorf("reach %v, error %v; want undetermined", reach, err)
			}
		})
	})
}
