//go:build keychain

// Real OS keychain tests (AC-31, D-041). Opt-in only:
//
//	go test -tags keychain ./internal/adapters/keychain/
//
// They use a unique "repops-test-<nanoseconds>" service and fake values, never
// the real "repops" entry, and remove everything they create.
package keychain

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// realStore returns a store on the real keychain under a fresh test service
// and removes every entry of that service when the test ends.
func realStore(t *testing.T) (*Store, string) {
	t.Helper()
	service := fmt.Sprintf("repops-test-%d", time.Now().UnixNano())
	if service == Service || !strings.HasPrefix(service, "repops-test-") {
		t.Fatalf("refusing to run against service %q", service)
	}
	s, err := New(service)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := keyring.DeleteAll(service); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			t.Errorf("cleanup of %s failed: %v", service, err)
		}
		if _, err := keyring.Get(service, Account); !errors.Is(err, keyring.ErrNotFound) {
			t.Errorf("cleanup of %s left an entry behind (err=%v)", service, err)
		}
	})
	return s, service
}

func TestRealKeychainContract(t *testing.T) {
	testfakes.StoreContract(t, func(t *testing.T) ports.CredentialStore {
		s, _ := realStore(t)
		return s
	})
}

func TestRealKeychainDeleteAllRemovesEveryAccount(t *testing.T) { // AC-38 on the real keychain
	s, service := realStore(t)
	if err := s.Save(ports.Credential{Login: "L", Access: ports.NewSecret("gho_fake_integration")}); err != nil {
		t.Fatal(err)
	}
	if err := keyring.Set(service, "stale-login", `{"access_token":"gho_fake_stale"}`); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAll(); err != nil {
		t.Fatalf("DeleteAll() error = %v", err)
	}
	for _, account := range []string{Account, "stale-login"} {
		if _, err := keyring.Get(service, account); !errors.Is(err, keyring.ErrNotFound) {
			t.Errorf("entry for account %q still present (err=%v)", account, err)
		}
	}
}

func TestRealKeychainUnreadableValue(t *testing.T) { // S-4 on the real keychain
	s, service := realStore(t)
	if err := keyring.Set(service, Account, "not json"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); !errors.Is(err, ports.ErrUnreadable) {
		t.Fatalf("Load() error = %v, want ErrUnreadable", err)
	}
}
