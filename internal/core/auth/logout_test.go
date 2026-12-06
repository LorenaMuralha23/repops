package auth

import (
	"errors"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

func credentialFor(login string) ports.Credential {
	return ports.Credential{Login: login, Access: ports.NewSecret("gho_SENTINEL_" + login)}
}

func TestLogoutConnectedRemovesTheEntry(t *testing.T) { // AC-25
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, credentialFor("L"))
	got, err := Logout(store)
	if err != nil || got != LoggedOut {
		t.Fatalf("Logout() = %v, %v; want LoggedOut, nil", got, err)
	}
	if n := len(store.Accounts()); n != 0 {
		t.Fatalf("%d entries left, want 0", n)
	}
	if _, err := store.Load(); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Load() after logout = %v, want ErrNotFound", err)
	}
}

func TestLogoutRemovesEveryEntryForAnyLogin(t *testing.T) { // AC-38
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, credentialFor("L"))
	store.Put("M", credentialFor("M"))
	store.Put("L-renamed-before", credentialFor("L-renamed-before"))
	if got, err := Logout(store); err != nil || got != LoggedOut {
		t.Fatalf("Logout() = %v, %v", got, err)
	}
	if accounts := store.Accounts(); len(accounts) != 0 {
		t.Fatalf("entries left for %v, want none", accounts)
	}
}

func TestLogoutUnreadableEntryCountsAsConnected(t *testing.T) { // S-4: the entry exists
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, ports.Credential{Login: "L"}) // no access token
	if got, err := Logout(store); err != nil || got != LoggedOut {
		t.Fatalf("Logout() = %v, %v; want LoggedOut, nil", got, err)
	}
	if n := len(store.Accounts()); n != 0 {
		t.Fatalf("%d entries left, want 0", n)
	}
}

func TestLogoutNotConnected(t *testing.T) { // AC-26
	store := testfakes.NewStore()
	got, err := Logout(store)
	if err != nil || got != NotConnected {
		t.Fatalf("Logout() = %v, %v; want NotConnected, nil", got, err)
	}
}

func TestLogoutNotConnectedStillSweepsStaleEntries(t *testing.T) { // AC-38, any login
	store := testfakes.NewStore()
	store.Put("old-login", credentialFor("old-login"))
	got, err := Logout(store)
	if err != nil || got != NotConnected {
		t.Fatalf("Logout() = %v, %v; want NotConnected, nil", got, err)
	}
	if n := len(store.Accounts()); n != 0 {
		t.Fatalf("%d stale entries left, want 0", n)
	}
}

func TestLogoutKeychainFailures(t *testing.T) { // AC-27
	unavailable := &ports.UnavailableError{Component: "Windows Credential Manager"}
	cases := []struct {
		name               string
		loadErr, deleteErr error
		want               error
		wantDeleteCalls    int
	}{
		{"keychain unavailable when reading", unavailable, nil, unavailable, 0},
		{"keychain locked or refused when reading", ports.ErrAccessRefused, nil, ports.ErrAccessRefused, 0},
		{"delete fails", nil, ports.ErrDeleteFailed, ports.ErrDeleteFailed, 1},
		{"delete refused", nil, ports.ErrAccessRefused, ports.ErrAccessRefused, 1},
		{"delete unavailable", nil, unavailable, unavailable, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := testfakes.NewStore()
			store.Put(testfakes.StoreAccount, credentialFor("L"))
			store.LoadErr, store.DeleteErr = tc.loadErr, tc.deleteErr
			_, err := Logout(store)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Logout() error = %v, want %v", err, tc.want)
			}
			if store.DeleteAllCalls != tc.wantDeleteCalls {
				t.Fatalf("DeleteAll calls = %d, want %d", store.DeleteAllCalls, tc.wantDeleteCalls)
			}
		})
	}
}

func TestLogoutNeverWrites(t *testing.T) {
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, credentialFor("L"))
	if _, err := Logout(store); err != nil {
		t.Fatal(err)
	}
	if store.SaveCalls != 0 {
		t.Fatalf("Save calls = %d, want 0", store.SaveCalls)
	}
}
