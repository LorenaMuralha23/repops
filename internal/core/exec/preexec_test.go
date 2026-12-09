package exec_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

const (
	refreshToken   = "ghr_SENTINELRUNREFRESH0123456789"
	renewedAccess  = "gho_SENTINELRUNRENEWED0123456789"
	renewedRefresh = "ghr_SENTINELRUNRENEWEDREFRESH012"
	earlierAccess  = "gho_SENTINELRUNEARLIER0123456789"
)

// expiring makes the stored access token of the run near expiry (call inside a
// synctest bubble).
func (h *harness) expiring() {
	h.store.Put(testfakes.StoreAccount, ports.Credential{Login: "Owner", Access: ports.NewSecret(accessToken),
		Refresh: ports.NewSecret(refreshToken), AccessExpiresAt: time.Now().Add(time.Minute)})
}

func renewedPair() testfakes.TokenReply {
	return testfakes.TokenReply{Tokens: ports.TokenSet{Access: ports.NewSecret(renewedAccess),
		Refresh: ports.NewSecret(renewedRefresh), AccessExpiresIn: 8 * time.Hour}}
}

func revealed(secrets []ports.Secret) []string {
	out := []string{}
	for _, s := range secrets {
		out = append(out, s.Reveal())
	}
	return out
}

// requestTokens are the tokens of every repository request and copier step.
func (h *harness) requestTokens() []string {
	var out []string
	for _, s := range h.fake.Steps {
		out = append(out, s.Access.Reveal())
	}
	for _, s := range h.copier.Steps {
		out = append(out, s.Access.Reveal())
	}
	return out
}

// UC-06 §4.2, AC-12: each row that processes nothing.
func TestPreExecutionStops(t *testing.T) {
	otherToken := func(h *harness) {
		h.store.Put(testfakes.StoreAccount, ports.Credential{Login: "Owner", Access: ports.NewSecret(renewedAccess)})
	}
	for _, tc := range []struct {
		name      string
		script    func(h *harness, cancel func())
		reason    exec.Reason
		refreshes int
	}{
		{"unreadable entry", func(h *harness, _ func()) { h.store.LoadErr = ports.ErrAccessRefused },
			exec.ReasonCredentialUnreadable, 0},
		{"entry removed", func(h *harness, _ func()) { _ = h.store.DeleteAll() },
			exec.ReasonCredentialUnreadable, 0},
		{"another token, not near expiry", func(h *harness, _ func()) { otherToken(h) },
			exec.ReasonCredentialChanged, 0},
		{"another token, near expiry", func(h *harness, _ func()) {
			h.store.Put(testfakes.StoreAccount, ports.Credential{Login: "Owner", Access: ports.NewSecret(renewedAccess),
				Refresh: ports.NewSecret(refreshToken), AccessExpiresAt: time.Now()})
		}, exec.ReasonCredentialChanged, 0},
		{"refresh rejected", func(h *harness, _ func()) {
			h.expiring()
			h.gw.Refreshes = []testfakes.TokenReply{{Err: ports.ErrRejected}}
		}, exec.ReasonCredentialRejected, 1},
		{"refresh rejected, with an interrupt", func(h *harness, cancel func()) {
			h.expiring()
			h.gw.Refreshes = []testfakes.TokenReply{{Err: ports.ErrRejected}}
			h.during = func(context.Context, string, int64) { cancel() }
			h.completeAnyway()
		}, exec.ReasonCredentialRejected, 1},
		{"save failure", func(h *harness, _ func()) {
			h.expiring()
			h.gw.Refreshes = []testfakes.TokenReply{renewedPair()}
			h.store.SaveErr = ports.ErrWriteFailed
		}, exec.ReasonCredentialNotSaved, 1},
		{"save failure, interrupted during the write", func(h *harness, cancel func()) {
			h.expiring()
			h.gw.Refreshes = []testfakes.TokenReply{renewedPair()}
			h.store.SaveErr = ports.ErrWriteFailed
			h.store.OnSave = cancel
		}, exec.ReasonCredentialNotSaved, 1},
		{"interrupted before the refresh", func(h *harness, cancel func()) {
			h.expiring()
			cancel()
		}, exec.ReasonInterrupted, 0},
		{"interrupted, another token", func(h *harness, cancel func()) {
			otherToken(h)
			cancel()
		}, exec.ReasonCredentialChanged, 0},
		{"interrupted after the refresh was saved", func(h *harness, cancel func()) {
			h.expiring()
			h.gw.Refreshes = []testfakes.TokenReply{renewedPair()}
			h.store.OnSave = cancel
		}, exec.ReasonInterrupted, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, withCopy, 3)
				tc.script(h, cancel)
				report := h.run(ctx)

				for _, e := range report.Entries {
					check(t, e, want{outcome: status.NotExecuted, reason: tc.reason})
				}
				if len(h.fake.Steps) != 0 || len(h.copier.Steps) != 0 || h.gw.CallCount(testfakes.MethodGetUser) != 0 {
					t.Errorf("a repository request was made: %v", h.log)
				}
				if slices.ContainsFunc(h.log, func(s string) bool { return strings.HasPrefix(s, "starting ") }) {
					t.Error("a repository was announced")
				}
				if got := h.gw.CallCount(testfakes.MethodRefreshToken); got != tc.refreshes {
					t.Errorf("%d refreshes, want %d", got, tc.refreshes)
				}
				if report.Stop.Reason != tc.reason || report.Class() != status.ClassFailure || report.InternalError {
					t.Errorf("stop %+v, class %v, internal error %v", report.Stop, report.Class(), report.InternalError)
				}
				s := fmt.Sprintf("%v %+v %#v", report, report, report)
				if strings.Contains(s, "SENTINEL") || strings.Contains(s, accessToken) {
					t.Errorf("a credential shows in the report: %s", s)
				}
			})
		})
	}
}

// A skipped repository keeps its outcome when nothing is processed.
func TestPreExecutionStopKeepsSkipped(t *testing.T) {
	h := newHarness(t, toPrivate, 1)
	fork := repo(9)
	fork.IsFork = true
	h.repos = append(h.repos, fork)
	h.store.LoadErr = ports.ErrUnreadable
	report := h.run(context.Background())
	check(t, report.Entries[0], want{outcome: status.NotExecuted, reason: exec.ReasonCredentialUnreadable})
	check(t, report.Entries[1], want{outcome: status.Skipped, reason: "fork: visibility cannot be changed"})
}

// UC-06 AC-12, ADR-0003 item 6: one refresh before the first revalidation, the
// new pair stored before use, and its token used by every request afterwards.
func TestPreExecutionRefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, withCopy, 2)
		h.expiring()
		h.token = renewedAccess
		h.gw.Refreshes = []testfakes.TokenReply{renewedPair()}
		h.copier.Refs[1] = []ports.RefResult{{Status: ports.RefsForbidden}} // a probe
		h.gw.Users = []testfakes.UserReply{userReply("repo", "delete_repo")}
		h.fake.Changes[2] = []execfake.ChangeReply{{Err: timeout()}}
		h.fake.States[2] = []execfake.StateReply{{Result: exec.StateResult{State: exec.StateApplied, EvidenceID: 2}}}
		saved := ""
		h.store.OnSave = func() { saved = strings.Join(h.log, ",") }
		report := h.run(context.Background())

		if h.log[0] != testfakes.MethodRefreshToken || saved != testfakes.MethodRefreshToken {
			t.Errorf("the refresh and its write do not come first: %q, %v", saved, h.log)
		}
		if h.gw.CallCount(testfakes.MethodRefreshToken) != 1 || h.store.SaveCalls != 1 {
			t.Errorf("refreshes %d, saves %d", h.gw.CallCount(testfakes.MethodRefreshToken), h.store.SaveCalls)
		}
		if len(h.gw.Calls) != 2 || h.gw.Calls[1].Secret.Reveal() != renewedAccess {
			t.Error("the probe did not use the renewed token")
		}
		for _, token := range h.requestTokens() {
			if token != renewedAccess {
				t.Fatal("a request did not use the renewed token")
			}
		}
		check(t, report.Entries[1], succeeded)
		wanted := []string{accessToken, accessToken, refreshToken, renewedAccess, renewedRefresh}
		if got := revealed(report.Credentials); !slices.Equal(got, wanted) {
			t.Errorf("%d credentials to redact, want %d in order", len(got), len(wanted))
		}
	})
}

// AC-12, D-043: any other refresh failure keeps the current token. Its deadline
// is such a failure, not an interrupt.
func TestPreExecutionRefreshFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply error
		hang  bool
	}{
		{name: "network", reply: timeout()},
		{name: "rate limit", reply: &ports.RateLimitError{}},
		{name: "server error", reply: httpError(500, "no")},
		{name: "deadline", hang: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, deletion, 2)
				h.expiring()
				h.gw.Refreshes = []testfakes.TokenReply{{Err: tc.reply}}
				if tc.hang {
					h.gw.OnCall = func(ctx context.Context, _ string) error { <-ctx.Done(); return ctx.Err() }
				}
				report := h.run(context.Background())
				for _, e := range report.Entries {
					check(t, e, succeeded)
				}
				for _, token := range h.requestTokens() {
					if token != accessToken {
						t.Fatal("a request did not use the current token")
					}
				}
				if h.store.SaveCalls != 0 {
					t.Error("the store was written")
				}
			})
		})
	}
}

// D-056 D-5: an interrupt does not cancel a refresh in flight; the new pair is
// saved, then nothing is processed.
func TestPreExecutionInterruptDuringTheRefresh(t *testing.T) {
	for _, hang := range []bool{false, true} {
		t.Run(fmt.Sprintf("the refresh times out: %v", hang), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				h := newHarness(t, deletion, 2)
				h.expiring()
				h.gw.Refreshes = []testfakes.TokenReply{renewedPair()}
				start := time.Now()
				h.gw.OnCall = func(reqCtx context.Context, _ string) error {
					cancel()
					if err := reqCtx.Err(); err != nil {
						t.Errorf("the interrupt cancelled the refresh: %v", err)
						return err
					}
					if d, ok := reqCtx.Deadline(); !ok || time.Until(d) != 30*time.Second {
						t.Errorf("deadline %v away (set: %v), want 30s", time.Until(d), ok)
					}
					if hang {
						<-reqCtx.Done()
						return reqCtx.Err()
					}
					return nil
				}
				report := h.run(ctx)

				for _, e := range report.Entries {
					check(t, e, notInterrupted)
				}
				wantStored, wantSpent := renewedAccess, time.Duration(0)
				if hang {
					wantStored, wantSpent = accessToken, 30*time.Second
				}
				if spent := time.Since(start); spent != wantSpent {
					t.Errorf("took %v, want %v", spent, wantSpent)
				}
				stored, err := h.store.Load()
				if err != nil {
					t.Fatal(err)
				}
				if stored.Access.Reveal() != wantStored {
					t.Error("the stored token is not the expected one")
				}
				if len(h.fake.Steps) != 0 || report.Class() != status.ClassFailure {
					t.Errorf("requests %d, class %v", len(h.fake.Steps), report.Class())
				}
			})
		})
	}
}

// AC-12 [S-3]: the token of a delete-permission upgrade of this run is the one
// the run is using; the replaced one is only redacted.
func TestPreExecutionUpgradedSession(t *testing.T) {
	h := newHarness(t, deletion, 1)
	cfg := h.config()
	cfg.EarlierAccess = ports.NewSecret(earlierAccess)
	report := exec.Execute(context.Background(), h.confirm(), cfg)
	check(t, report.Entries[0], succeeded)
	if got := revealed(report.Credentials); !slices.Equal(got, []string{accessToken, earlierAccess, accessToken}) {
		t.Errorf("%d credentials to redact", len(got))
	}
	for _, token := range h.requestTokens() {
		if token != accessToken {
			t.Fatal("a request did not use the session token")
		}
	}
}

// A refused hand-off reads no credential (plan §3).
func TestPreExecutionNotRunForARefusal(t *testing.T) {
	h := newHarness(t, deletion, 1)
	report := exec.Execute(context.Background(), plan.Confirmed{}, h.config())
	if h.store.LoadCalls != 0 || !report.InternalError {
		t.Errorf("loads %d, internal error %v", h.store.LoadCalls, report.InternalError)
	}
}
