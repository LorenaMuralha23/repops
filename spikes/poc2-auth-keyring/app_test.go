package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLogin_PendingSlowDownThenSuccess(t *testing.T) {
	h := newHarness(t)
	tok := h.token(expectedLogin, "repo")
	rt := h.refreshTok()
	h.fake.polls = []pollStep{
		{errCode: "authorization_pending"},
		{errCode: "slow_down", interval: 10},
		{errCode: "authorization_pending"},
		{token: tok, refresh: rt, expires: true},
	}
	if code := h.run("login"); code != exitOK {
		t.Fatalf("exit %d, stderr: %s", code, h.err.String())
	}
	want := []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second}
	if !reflect.DeepEqual(h.clk.waits, want) {
		t.Errorf("waits = %v, want %v", h.clk.waits, want)
	}
	if h.store.c == nil || h.store.c.Access.Reveal() != tok || h.store.c.Refresh.Reveal() != rt {
		t.Fatalf("credential not stored as expected")
	}
	if !h.store.c.HasExpiresIn || !h.store.c.HasRefreshToken {
		t.Errorf("expiry metadata not stored")
	}
	out := h.out.String()
	for _, s := range []string{"Code:  ABCD-1234", "https://github.com/login/device", "Logged in as " + expectedLogin,
		"Granted scopes (X-OAuth-Scopes): [repo]", "delete_repo granted: no", "Only enter codes that you started yourself",
		"expires_in present, refresh_token present", "polling every 10s"} {
		if !strings.Contains(out, s) {
			t.Errorf("stdout missing %q\n%s", s, out)
		}
	}
	h.assertNoSecrets(t)
	// Every auth request carried the client ID and no client secret (checked in the fake).
	if n := h.fake.countRequests(pathDeviceCode); n != 1 {
		t.Errorf("device code requests = %d", n)
	}
	for _, r := range h.fake.requests {
		if r.path == pathDeviceCode && r.form["scope"][0] != "repo" {
			t.Errorf("login requested scope %q", r.form["scope"][0])
		}
	}
}

func TestLogin_SlowDownWithoutIntervalAddsFiveSeconds(t *testing.T) {
	h := newHarness(t)
	tok := h.token(expectedLogin, "repo")
	h.fake.polls = []pollStep{{errCode: "slow_down"}, {token: tok}}
	if code := h.run("login"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	want := []time.Duration{5 * time.Second, 10 * time.Second}
	if !reflect.DeepEqual(h.clk.waits, want) {
		t.Errorf("waits = %v, want %v", h.clk.waits, want)
	}
	if !strings.Contains(h.out.String(), "expires_in absent, refresh_token absent") {
		t.Errorf("non-expiring token flags not shown: %s", h.out.String())
	}
	h.assertNoSecrets(t)
}

func TestLogin_FailuresStoreNothing(t *testing.T) {
	cases := []struct {
		name, step, want string
	}{
		{"denied", "access_denied", "authorization was denied"},
		{"expired", "expired_token", "device code expired"},
		{"other error", "device_flow_disabled", "device flow failed: device_flow_disabled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.fake.polls = []pollStep{{errCode: "authorization_pending"}, {errCode: tc.step}}
			if code := h.run("login"); code != exitFailure {
				t.Fatalf("exit %d, want %d", code, exitFailure)
			}
			if h.store.c != nil || h.store.saves != 0 {
				t.Errorf("something was stored")
			}
			if !strings.Contains(h.err.String(), tc.want) || !strings.Contains(h.err.String(), "Nothing was stored") {
				t.Errorf("stderr = %q", h.err.String())
			}
			if n := h.fake.countRequests(pathUser); n != 0 {
				t.Errorf("GET /user called %d times after failed flow", n)
			}
			h.assertNoSecrets(t)
		})
	}
}

func TestLogin_LocalTimeoutWhenAlwaysPending(t *testing.T) {
	h := newHarness(t)
	h.fake.deviceExpiresIn = 30
	h.fake.polls = []pollStep{{errCode: "authorization_pending"}}
	if code := h.run("login"); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "timed out") {
		t.Errorf("stderr = %q", h.err.String())
	}
	// 30 s life, 5 s interval: polls at 5,10,15,20 then stop before reaching 30.
	if got := h.fake.countRequests(pathAccessToken); got < 4 || got > 6 {
		t.Errorf("token polls = %d", got)
	}
	if h.store.c != nil {
		t.Error("stored after timeout")
	}
}

func TestLogin_GuardRejectsWrongAccount(t *testing.T) {
	h := newHarness(t)
	prev := h.token(expectedLogin, "repo")
	h.storeCred(prev, "")
	wrong := h.token("owner-personal", "repo")
	h.fake.polls = []pollStep{{token: wrong}}
	if code := h.run("login"); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if h.store.c != nil {
		t.Errorf("keyring entry not deleted after guard failure")
	}
	if h.store.saves != 0 {
		t.Errorf("wrong-account token was written to the store")
	}
	e := h.err.String()
	for _, s := range []string{"ACCOUNT GUARD FAILED", `"owner-personal"`, `not "` + expectedLogin + `"`, revocationURL, "discarded from memory"} {
		if !strings.Contains(e, s) {
			t.Errorf("stderr missing %q: %s", s, e)
		}
	}
	h.assertNoSecrets(t)
}

func TestLogin_KeyringUnavailableFailsClosed(t *testing.T) {
	h := newHarness(t)
	h.store.failSave = true
	tok := h.token(expectedLogin, "repo")
	h.fake.polls = []pollStep{{token: tok}}
	if code := h.run("login"); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	e := h.err.String()
	if !strings.Contains(e, "could not store the credential in the OS keyring") || !strings.Contains(e, "org.freedesktop.secrets") ||
		!strings.Contains(e, "no plaintext fallback") {
		t.Errorf("stderr = %q", e)
	}
	if h.store.c != nil {
		t.Error("credential stored")
	}
	h.assertNoSecrets(t)
}

func TestLogin_ServerTextIsSanitized(t *testing.T) {
	h := newHarness(t)
	h.fake.userCode = "AB\x1b]0;PWNED\x07CD\u202e"
	h.fake.polls = []pollStep{{errCode: "access_denied"}}
	h.run("login")
	out := h.out.String()
	if strings.ContainsAny(out, "\x1b\x07\u202e") {
		t.Errorf("raw control characters printed: %q", out)
	}
	if !strings.Contains(out, `AB\x1b]0;PWNED\x07CD\u202e`) {
		t.Errorf("escaped user code not shown: %q", out)
	}
}

func TestWhoami(t *testing.T) {
	t.Run("shows login and scopes", func(t *testing.T) {
		h := newHarness(t)
		h.storeCred(h.token(expectedLogin, "repo, delete_repo"), "")
		if code := h.run("whoami"); code != exitOK {
			t.Fatalf("exit %d: %s", code, h.err.String())
		}
		out := h.out.String()
		for _, s := range []string{"Login: " + expectedLogin, "[delete_repo, repo]", "delete_repo granted: yes"} {
			if !strings.Contains(out, s) {
				t.Errorf("stdout missing %q: %s", s, out)
			}
		}
		h.assertNoSecrets(t)
	})
	t.Run("case-insensitive login match", func(t *testing.T) {
		h := newHarness(t)
		h.storeCred(h.token(strings.ToLower(expectedLogin), "repo"), "")
		if code := h.run("whoami"); code != exitOK {
			t.Fatalf("exit %d", code)
		}
	})
	t.Run("wrong account deletes stored token", func(t *testing.T) {
		h := newHarness(t)
		h.storeCred(h.token("someone-else", "repo"), "")
		if code := h.run("whoami"); code != exitFailure {
			t.Fatalf("exit %d", code)
		}
		if h.store.c != nil {
			t.Error("stored token not deleted")
		}
		if strings.Contains(h.out.String(), "Login:") {
			t.Error("whoami continued after guard failure")
		}
		h.assertNoSecrets(t)
	})
	t.Run("not logged in", func(t *testing.T) {
		h := newHarness(t)
		if code := h.run("whoami"); code != exitFailure {
			t.Fatalf("exit %d", code)
		}
		if !strings.Contains(h.err.String(), `Run "login" first`) {
			t.Errorf("stderr = %q", h.err.String())
		}
		if n := len(h.fake.requests); n != 0 {
			t.Errorf("%d requests made without a credential", n)
		}
	})
	t.Run("rejected token", func(t *testing.T) {
		h := newHarness(t)
		h.storeCred(randTok("gho_"), "")
		h.secrets = append(h.secrets, h.store.c.Access.Reveal())
		if code := h.run("whoami"); code != exitFailure {
			t.Fatalf("exit %d", code)
		}
		if !strings.Contains(h.err.String(), "rejected by GitHub (GET /user 401)") {
			t.Errorf("stderr = %q", h.err.String())
		}
		h.assertNoSecrets(t)
	})
}

func TestParseScopes(t *testing.T) {
	cases := map[string][]string{
		"":                           {},
		"repo":                       {"repo"},
		"repo, delete_repo":          {"delete_repo", "repo"},
		" repo ,delete_repo , ,repo": {"delete_repo", "repo"},
		"delete_repo,repo,read:org":  {"delete_repo", "read:org", "repo"},
	}
	for in, want := range cases {
		if got := ParseScopes(in); !reflect.DeepEqual(got, want) {
			t.Errorf("ParseScopes(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestWhoami_ScopesHeaderAbsent(t *testing.T) {
	h := newHarness(t)
	// A server that returns no X-OAuth-Scopes header.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"login": expectedLogin})
	}))
	defer srv.Close()
	gh, _ := NewClient(h.fake.auth.URL, srv.URL, clientID)
	h.app.GH = gh
	h.storeCred(randTok("gho_"), "")
	if code := h.run("whoami"); code != exitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.out.String(), "header not present") {
		t.Errorf("stdout = %q", h.out.String())
	}
}

func TestRefresh_SuccessWithoutClientSecret(t *testing.T) {
	h := newHarness(t)
	oldAT := h.token(expectedLogin, "repo")
	oldRT := h.refreshTok()
	h.storeCred(oldAT, oldRT)
	h.fake.refreshNewAT = h.token(expectedLogin, "repo")
	h.fake.refreshNewRT = h.refreshTok()
	if code := h.run("refresh"); code != exitOK {
		t.Fatalf("exit %d: %s %s", code, h.out.String(), h.err.String())
	}
	if h.store.c.Access.Reveal() != h.fake.refreshNewAT || h.store.c.Refresh.Reveal() != h.fake.refreshNewRT {
		t.Error("rotated pair not stored")
	}
	out := h.out.String()
	for _, s := range []string{"NO client_secret", "HTTP status: 200", "SUCCEEDED", "New refresh_token differs from the previous one: yes",
		"Previous access token check: GET /user returned HTTP 200",
		"Response fields present: [access_token, expires_in, refresh_token, refresh_token_expires_in, scope, token_type]"} {
		if !strings.Contains(out, s) {
			t.Errorf("stdout missing %q:\n%s", s, out)
		}
	}
	var sawRefresh bool
	for _, r := range h.fake.requests {
		if r.path == pathAccessToken && r.form["grant_type"][0] == grantRefreshToken {
			sawRefresh = true
			if _, ok := r.form["client_secret"]; ok {
				t.Error("client_secret sent")
			}
			if r.form["refresh_token"][0] != oldRT {
				t.Error("wrong refresh token sent")
			}
		}
	}
	if !sawRefresh {
		t.Error("no refresh request made")
	}
	h.assertNoSecrets(t)
}

func TestRefresh_FailureRecordsExactHTTPResult(t *testing.T) {
	cases := []struct {
		name   string
		status int
		code   string
	}{
		{"200 with error body", 200, "incorrect_client_credentials"},
		{"401", 401, "unauthorized_client"},
		{"400 bad refresh token", 400, "bad_refresh_token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			at, rt := h.token(expectedLogin, "repo"), h.refreshTok()
			h.storeCred(at, rt)
			h.fake.refreshStatus, h.fake.refreshError = tc.status, tc.code
			if code := h.run("refresh"); code != exitFailure {
				t.Fatalf("exit %d", code)
			}
			out := h.out.String()
			for _, s := range []string{fmt.Sprintf("HTTP status: %d", tc.status), "error: " + tc.code,
				"error_description: The client_id and/or client_secret passed are incorrect.",
				"Response fields present: [error, error_description, error_uri]", "FAILED", "not changed"} {
				if !strings.Contains(out, s) {
					t.Errorf("stdout missing %q:\n%s", s, out)
				}
			}
			if h.store.c.Access.Reveal() != at || h.store.c.Refresh.Reveal() != rt || h.store.saves != 0 {
				t.Error("stored credential changed after failed refresh")
			}
			h.assertNoSecrets(t)
		})
	}
}

func TestRefresh_WithExpiredAccessTokenStillAttempts(t *testing.T) {
	h := newHarness(t)
	expiredAT := randTok("gho_") // unknown to the fake → 401
	h.secrets = append(h.secrets, expiredAT)
	rt := h.refreshTok()
	h.storeCred(expiredAT, rt)
	h.fake.refreshNewAT = h.token(expectedLogin, "repo")
	h.fake.refreshNewRT = h.refreshTok()
	if code := h.run("refresh"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if !strings.Contains(h.out.String(), "Previous access token check: GET /user returned HTTP 401") {
		t.Errorf("stdout = %s", h.out.String())
	}
	h.assertNoSecrets(t)
}

func TestRefresh_NewTokenWrongAccountIsDeleted(t *testing.T) {
	h := newHarness(t)
	h.storeCred(h.token(expectedLogin, "repo"), h.refreshTok())
	h.fake.refreshNewAT = h.token("intruder", "repo")
	h.fake.refreshNewRT = h.refreshTok()
	if code := h.run("refresh"); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if h.store.c != nil {
		t.Error("wrong-account token left in store")
	}
	h.assertNoSecrets(t)
}

func TestRefresh_NoRefreshToken(t *testing.T) {
	h := newHarness(t)
	h.storeCred(h.token(expectedLogin, "repo"), "")
	if code := h.run("refresh"); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.out.String(), "had no refresh_token") {
		t.Errorf("stdout = %s", h.out.String())
	}
	if h.fake.countRequests(pathAccessToken) != 0 {
		t.Error("refresh request sent without a refresh token")
	}
}

func TestUpgrade_ReplacesTokenAndChecksOldToken(t *testing.T) {
	for _, oldValid := range []bool{true, false} {
		t.Run(fmt.Sprintf("old token valid=%v", oldValid), func(t *testing.T) {
			h := newHarness(t)
			old := h.token(expectedLogin, "repo")
			h.storeCred(old, "")
			newTok := h.token(expectedLogin, "delete_repo, repo")
			h.fake.polls = []pollStep{{errCode: "authorization_pending"}, {token: newTok}}
			if !oldValid {
				// Invalidate the old token after the pre-flight guard (during
				// polling), to cover the case where GitHub rejects it afterwards.
				orig := h.app.Clock.Sleep
				h.app.Clock.Sleep = func(ctx context.Context, d time.Duration) error {
					h.fake.mu.Lock()
					delete(h.fake.tokens, old)
					h.fake.mu.Unlock()
					return orig(ctx, d)
				}
			}
			if code := h.run("upgrade"); code != exitOK {
				t.Fatalf("exit %d: %s", code, h.err.String())
			}
			if h.store.c.Access.Reveal() != newTok {
				t.Error("new token did not replace the stored one")
			}
			out := h.out.String()
			for _, s := range []string{"Before upgrade: Granted scopes (X-OAuth-Scopes): [repo]",
				"After upgrade: Granted scopes (X-OAuth-Scopes): [delete_repo, repo]", "delete_repo granted: yes"} {
				if !strings.Contains(out, s) {
					t.Errorf("stdout missing %q:\n%s", s, out)
				}
			}
			want := "Previous token check: GET /user returned HTTP 200 (still valid"
			if !oldValid {
				want = "Previous token check: GET /user returned HTTP 401 (no longer accepted)"
			}
			if !strings.Contains(out, want) {
				t.Errorf("stdout missing %q:\n%s", want, out)
			}
			for _, r := range h.fake.requests {
				if r.path == pathDeviceCode && r.form["scope"][0] != scopeUpgrade {
					t.Errorf("upgrade requested scope %q", r.form["scope"][0])
				}
			}
			h.assertNoSecrets(t)
		})
	}
}

func TestUpgrade_DeniedOrExpiredIsCancelled(t *testing.T) {
	for _, step := range []string{"access_denied", "expired_token"} {
		t.Run(step, func(t *testing.T) {
			h := newHarness(t)
			old := h.token(expectedLogin, "repo")
			h.storeCred(old, "")
			h.fake.polls = []pollStep{{errCode: step}}
			if code := h.run("upgrade"); code != exitCancelled {
				t.Fatalf("exit %d, want %d", code, exitCancelled)
			}
			if h.store.c == nil || h.store.c.Access.Reveal() != old || h.store.saves != 0 {
				t.Error("previous token not kept unchanged")
			}
			if !strings.Contains(h.err.String(), "Upgrade cancelled") {
				t.Errorf("stderr = %q", h.err.String())
			}
			h.assertNoSecrets(t)
		})
	}
}

func TestUpgrade_GuardRejectsNewTokenFromWrongAccount(t *testing.T) {
	h := newHarness(t)
	h.storeCred(h.token(expectedLogin, "repo"), "")
	h.fake.polls = []pollStep{{token: h.token("owner-personal", "repo, delete_repo")}}
	if code := h.run("upgrade"); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if h.store.c != nil || h.store.saves != 0 {
		t.Error("keyring not cleared / wrong token saved")
	}
	if strings.Contains(h.out.String(), "Previous token check") {
		t.Error("continued after guard failure")
	}
	h.assertNoSecrets(t)
}

func TestUpgrade_GuardRejectsStoredWrongAccountBeforeFlow(t *testing.T) {
	h := newHarness(t)
	h.storeCred(h.token("owner-personal", "repo"), "")
	if code := h.run("upgrade"); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if h.fake.countRequests(pathDeviceCode) != 0 {
		t.Error("device flow started despite guard failure")
	}
	if h.store.c != nil {
		t.Error("stored token not deleted")
	}
}

func TestExpiry_PresenceOnly(t *testing.T) {
	h := newHarness(t)
	h.storeCred(h.token(expectedLogin, "repo"), h.refreshTok())
	if code := h.run("expiry"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	out := h.out.String()
	for _, s := range []string{"expires_in: present", "refresh_token: present", "refresh_token_expires_in: present", "token_type: bearer"} {
		if !strings.Contains(out, s) {
			t.Errorf("stdout missing %q:\n%s", s, out)
		}
	}
	for _, v := range []string{"28800", "15897600"} {
		if strings.Contains(out, v) {
			t.Errorf("expiry value %s printed", v)
		}
	}
	h.assertNoSecrets(t)
}

func TestLogout(t *testing.T) {
	h := newHarness(t)
	h.storeCred(h.token(expectedLogin, "repo"), h.refreshTok())
	if code := h.run("logout"); code != exitOK {
		t.Fatalf("exit %d", code)
	}
	if h.store.c != nil {
		t.Error("credential not deleted")
	}
	out := h.out.String()
	if !strings.Contains(out, revocationURL) || !strings.Contains(out, "NOT revoked on GitHub") {
		t.Errorf("stdout = %s", out)
	}
	if len(h.fake.requests) != 0 {
		t.Error("logout made network requests")
	}
	h.out.Reset()
	if code := h.run("logout"); code != exitOK || !strings.Contains(h.out.String(), "nothing to delete") {
		t.Errorf("second logout: exit %d, %s", code, h.out.String())
	}
	if code := h.run("whoami"); code != exitFailure {
		t.Errorf("whoami after logout exit %d", code)
	}
	h.assertNoSecrets(t)
}

func TestLeakcheck(t *testing.T) {
	h := newHarness(t)
	at, rt := h.token(expectedLogin, "repo"), h.refreshTok()
	h.storeCred(at, rt)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "clean.txt"), []byte("Logged in as yeahOkLu23\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := h.run("leakcheck", dir); code != exitOK {
		t.Fatalf("clean dir: exit %d: %s %s", code, h.out.String(), h.err.String())
	}
	if !strings.Contains(h.out.String(), "matches: 0") {
		t.Errorf("stdout = %s", h.out.String())
	}
	// A leaked token (UTF-8) and a UTF-16LE transcript containing the refresh token.
	_ = os.WriteFile(filepath.Join(dir, "leak.txt"), []byte("oops "+at+"\n"), 0o600)
	u16 := []byte{0xff, 0xfe}
	for _, r := range "x " + rt + "\n" {
		u16 = append(u16, byte(r), 0)
	}
	_ = os.WriteFile(filepath.Join(dir, "transcript.txt"), u16, 0o600)
	h.out.Reset()
	if code := h.run("leakcheck", dir); code != exitFailure {
		t.Fatalf("leaky dir: exit %d", code)
	}
	out := h.out.String()
	if !strings.Contains(out, "leak.txt contains 1") || !strings.Contains(out, "transcript.txt contains 1") || !strings.Contains(out, "matches: 2") {
		t.Errorf("stdout = %s", out)
	}
	h.assertNoSecrets(t)
}

func TestNetworkAllowlist(t *testing.T) {
	h := newHarness(t)
	c := h.app.GH.HTTP
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("request reached a non-allowlisted host")
	}))
	defer other.Close()
	blocked := []struct{ method, url string }{
		{"PATCH", h.fake.api.URL + "/repos/x/y"},
		{"DELETE", h.fake.api.URL + "/repos/x/y"},
		{"POST", h.fake.api.URL + "/user/repos"},
		{"PUT", h.fake.api.URL + "/user"},
		{"GET", h.fake.auth.URL + pathAccessToken},
		{"POST", h.fake.auth.URL + "/login/oauth/authorize"},
		{"GET", other.URL + "/user"},
		{"POST", other.URL + pathAccessToken},
	}
	for _, b := range blocked {
		req, _ := http.NewRequest(b.method, b.url, strings.NewReader("x"))
		_, err := c.Do(req)
		if err == nil || !errors.Is(err, errBlocked) {
			t.Errorf("%s %s not blocked (err=%v)", b.method, b.url, err)
		}
	}
	if n := len(h.fake.requests); n != 0 {
		t.Errorf("%d blocked requests reached the fake", n)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	h := newHarness(t)
	hit := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer target.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/user", http.StatusFound)
	}))
	defer api.Close()
	gh, _ := NewClient(h.fake.auth.URL, api.URL, clientID)
	u, err := gh.GetUser(context.Background(), NewSecret(randTok("gho_")))
	if err != nil {
		t.Fatal(err)
	}
	if u.Status != http.StatusFound || hit {
		t.Errorf("redirect followed: status %d, target hit %v", u.Status, hit)
	}
}

func TestSecretNeverFormats(t *testing.T) {
	v := randTok("gho_")
	s := NewSecret(v)
	tr := TokenResult{Access: s, Refresh: s}
	c := Credential{Access: s, Refresh: s}
	j, _ := json.Marshal(tr)
	outs := []string{
		fmt.Sprint(s), fmt.Sprintf("%v %s %q %x %+v %#v %d", s, s, s, s, s, s, s),
		fmt.Sprintf("%v %+v %#v", tr, tr, tr), fmt.Sprintf("%+v %#v", c, &c), string(j),
		(&DeviceError{Code: "x"}).Error(),
	}
	for _, o := range outs {
		if strings.Contains(o, v) || strings.Contains(o, v[4:12]) {
			t.Errorf("secret value leaked through formatting")
		}
	}
	if s.Reveal() != v {
		t.Error("Reveal broken")
	}
}

func TestUsage(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{{}, {"nope"}, {"whoami", "extra"}, {"leakcheck"}} {
		if code := h.run(args...); code != exitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if len(h.fake.requests) != 0 {
		t.Error("usage errors made requests")
	}
}
