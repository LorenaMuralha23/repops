package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const (
	sentinelAccess  = "gho_SENTINELACCESS0123456789abcdef"
	sentinelRefresh = "ghr_SENTINELREFRESH0123456789abcdef"
	revokeLink      = "https://github.com/settings/applications"
)

func sentinelCredential(login string) ports.Credential {
	return ports.Credential{Login: login, Access: ports.NewSecret(sentinelAccess), Refresh: ports.NewSecret(sentinelRefresh)}
}

func execLogout(t *testing.T, store *testfakes.Store, goos string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(context.Background(), []string{"logout"}, &out, &errOut, Deps{Store: store, GOOS: goos})
	stdout, stderr = out.String(), errOut.String()
	assertNoSecret(t, stdout+stderr)
	return code, stdout, stderr
}

// AC-29 (logout part): no secret, raw or base64, in any output.
func assertNoSecret(t *testing.T, output string) {
	t.Helper()
	for _, s := range []string{sentinelAccess, sentinelRefresh} {
		for _, form := range []string{s, base64.StdEncoding.EncodeToString([]byte(s)), "SENTINEL"} {
			if strings.Contains(output, form) {
				t.Fatalf("output leaks a secret:\n%s", output)
			}
		}
	}
}

func assertRevokeNotice(t *testing.T, stdout string) {
	t.Helper()
	for _, want := range []string{"cannot revoke", "stay valid until they expire", `"RepOps" app`, revokeLink} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks the token-validity notice part %q:\n%s", want, stdout)
		}
	}
}

func TestLogoutConnected(t *testing.T) { // AC-25
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, sentinelCredential("L"))
	code, stdout, stderr := execLogout(t, store, "windows")
	if code != ExitSuccess {
		t.Fatalf("exit = %d, want %d; stderr:\n%s", code, ExitSuccess, stderr)
	}
	if stderr != "" {
		t.Fatalf("unexpected stderr: %q", stderr)
	}
	if !strings.Contains(stdout, "Logged out") {
		t.Errorf("stdout does not confirm the logout:\n%s", stdout)
	}
	assertRevokeNotice(t, stdout)
	if n := len(store.Accounts()); n != 0 {
		t.Fatalf("%d entries left, want 0", n)
	}
}

func TestLogoutRemovesEveryRepOpsEntry(t *testing.T) { // AC-38
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, sentinelCredential("L"))
	store.Put("M", sentinelCredential("M"))
	store.Put("L-stale", sentinelCredential("L-stale"))
	if code, _, _ := execLogout(t, store, "windows"); code != ExitSuccess {
		t.Fatalf("exit = %d", code)
	}
	if accounts := store.Accounts(); len(accounts) != 0 {
		t.Fatalf("entries left for %v, want none", accounts)
	}
}

func TestLogoutNotConnected(t *testing.T) { // AC-26
	code, stdout, stderr := execLogout(t, testfakes.NewStore(), "windows")
	if code != ExitSuccess || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q; want 0 and no stderr", code, stderr)
	}
	// Wording pass QA-V09 (spec §6): "no ... was found", not "nothing to remove".
	if !strings.Contains(stdout, "Not connected: no stored GitHub credential was found.") || strings.Contains(stdout, "nothing to remove") {
		t.Errorf("stdout does not say not connected with the §6 wording:\n%s", stdout)
	}
	if strings.Contains(stdout, "Logged out") {
		t.Errorf("stdout claims a logout that did not happen:\n%s", stdout)
	}
	assertRevokeNotice(t, stdout)
}

func TestLogoutKeychainFailure(t *testing.T) { // AC-27
	unavailable := &ports.UnavailableError{Component: "Windows Credential Manager"}
	failures := []struct {
		name               string
		loadErr, deleteErr error
		reason             string
	}{
		{"unavailable", unavailable, nil, "no system keychain is available (Windows Credential Manager)"},
		{"locked or refused", ports.ErrAccessRefused, nil, "refused access (locked or denied)"},
		{"delete fails", nil, ports.ErrDeleteFailed, "could not delete"},
	}
	manual := map[string][]string{
		"windows": {"Credential Manager", `"repops:github.com"`, "cmdkey /delete:repops:github.com"},
		"darwin":  {"Keychain Access", `"repops"`, "security delete-generic-password -s repops"},
		"linux":   {"Seahorse", `service "repops"`, "secret-tool clear service repops"},
	}
	for _, f := range failures {
		for goos, wants := range manual {
			t.Run(f.name+"/"+goos, func(t *testing.T) {
				store := testfakes.NewStore()
				store.Put(testfakes.StoreAccount, sentinelCredential("L"))
				store.LoadErr, store.DeleteErr = f.loadErr, f.deleteErr
				code, stdout, stderr := execLogout(t, store, goos)
				if code != ExitFailure {
					t.Fatalf("exit = %d, want %d", code, ExitFailure)
				}
				if stdout != "" {
					t.Fatalf("unexpected stdout: %q", stdout)
				}
				for _, want := range append([]string{"may still be stored", f.reason, "remove it manually"}, wants...) {
					if !strings.Contains(stderr, want) {
						t.Errorf("stderr lacks %q:\n%s", want, stderr)
					}
				}
			})
		}
	}
}

// QA-V08: an error that is not a port error (which the keychain adapter never
// returns today) must still map to the generic reason, never to its own text.
func TestLogoutRawErrorShowsOnlyTheGenericReason(t *testing.T) { // AC-27, AC-29
	raw := errors.New("raw keychain failure " + sentinelAccess + " " + sentinelRefresh)
	cases := []struct {
		name               string
		loadErr, deleteErr error
	}{
		{"raw error when reading", raw, nil},
		{"raw error when deleting", nil, raw},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := testfakes.NewStore()
			store.Put(testfakes.StoreAccount, sentinelCredential("L"))
			store.LoadErr, store.DeleteErr = tc.loadErr, tc.deleteErr
			code, stdout, stderr := execLogout(t, store, "windows") // asserts no secret in either stream
			if code != ExitFailure || stdout != "" {
				t.Fatalf("exit = %d, stdout = %q; want %d and no stdout", code, stdout, ExitFailure)
			}
			for _, want := range []string{"may still be stored", ports.ErrDeleteFailed.Error(), "remove it manually"} {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, stderr)
				}
			}
			if strings.Contains(stderr, "raw keychain failure") {
				t.Errorf("stderr shows the raw error text:\n%s", stderr)
			}
		})
	}
}

// AC-28 / S-13: logout makes no network request, so it works offline.
func TestLogoutNeverUsesTheNetwork(t *testing.T) {
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, sentinelCredential("L"))
	gw := &testfakes.Gateway{OnCall: func(context.Context, string) error {
		t.Error("logout sent a GitHub request")
		return nil
	}}
	var out, errOut bytes.Buffer
	if code := Run(context.Background(), []string{"logout"}, &out, &errOut, Deps{Store: store, Gateway: gw, GOOS: "linux"}); code != ExitSuccess {
		t.Fatalf("exit = %d", code)
	}
	if len(gw.Calls) != 0 {
		t.Fatalf("requests = %d, want 0", len(gw.Calls))
	}
}
