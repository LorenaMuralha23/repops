// Package testfakes holds in-memory fakes of the RepOps ports and the shared
// contract scenarios that keep them honest (QA-A09). It is imported only by
// tests; production code must never import it.
package testfakes

import (
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// StoreAccount is the fixed account the RepOps entry uses (D-041).
const StoreAccount = "github.com"

// Store is an in-memory CredentialStore. Like the OS keychain, it can hold
// entries under several accounts of one service, so DeleteAll can be checked
// against stale entries (AC-38). Load and Save use StoreAccount only.
type Store struct {
	entries map[string]ports.Credential // by account

	// Injected failures; nil means the operation behaves normally.
	LoadErr   error
	SaveErr   error
	DeleteErr error

	// OnSave, if set, runs inside Save after the call started and before the
	// value is stored (or SaveErr returned), e.g. to cancel the run's context
	// mid-write (AC-57).
	OnSave func()

	LoadCalls, SaveCalls, DeleteAllCalls int
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{entries: map[string]ports.Credential{}} }

// Put seeds an entry under any account, bypassing Save and its counters.
func (s *Store) Put(account string, c ports.Credential) { s.entries[account] = c }

// Accounts returns the accounts that currently hold an entry, sorted.
func (s *Store) Accounts() []string {
	out := make([]string, 0, len(s.entries))
	for a := range s.entries {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

func (s *Store) Load() (ports.Credential, error) {
	s.LoadCalls++
	if s.LoadErr != nil {
		return ports.Credential{}, s.LoadErr
	}
	c, ok := s.entries[StoreAccount]
	if !ok {
		return ports.Credential{}, ports.ErrNotFound
	}
	if c.Access.IsEmpty() {
		return ports.Credential{}, ports.ErrUnreadable
	}
	return c, nil
}

func (s *Store) Save(c ports.Credential) error {
	s.SaveCalls++
	if s.OnSave != nil {
		s.OnSave()
	}
	if s.SaveErr != nil {
		return s.SaveErr
	}
	s.entries[StoreAccount] = c
	return nil
}

func (s *Store) DeleteAll() error {
	s.DeleteAllCalls++
	if s.DeleteErr != nil {
		return s.DeleteErr
	}
	clear(s.entries)
	return nil
}

// StoreContract runs the behavior every CredentialStore must share, against a
// fresh, empty store from newStore. It writes only fake values.
func StoreContract(t *testing.T, newStore func(t *testing.T) ports.CredentialStore) {
	t.Helper()
	first := ports.Credential{
		Login:           "contract-user",
		Access:          ports.NewSecret("gho_contract_access_1"),
		Refresh:         ports.NewSecret("ghr_contract_refresh_1"),
		AccessExpiresAt: time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC),
	}
	second := ports.Credential{Login: "contract-user-2", Access: ports.NewSecret("gho_contract_access_2")}

	t.Run("load from empty store is ErrNotFound", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Load(); !errors.Is(err, ports.ErrNotFound) {
			t.Fatalf("Load() error = %v, want ErrNotFound", err)
		}
	})
	t.Run("save then load returns the same credential", func(t *testing.T) {
		s := newStore(t)
		if err := s.Save(first); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
		got, err := s.Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		assertSameCredential(t, got, first)
	})
	t.Run("save replaces, also for another login and without refresh data", func(t *testing.T) {
		s := newStore(t)
		if err := s.Save(first); err != nil {
			t.Fatal(err)
		}
		if err := s.Save(second); err != nil {
			t.Fatal(err)
		}
		got, err := s.Load()
		if err != nil {
			t.Fatal(err)
		}
		assertSameCredential(t, got, second)
	})
	t.Run("delete all removes the entry and is idempotent", func(t *testing.T) {
		s := newStore(t)
		if err := s.Save(first); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteAll(); err != nil {
			t.Fatalf("DeleteAll() error = %v", err)
		}
		if _, err := s.Load(); !errors.Is(err, ports.ErrNotFound) {
			t.Fatalf("Load() after DeleteAll error = %v, want ErrNotFound", err)
		}
		if err := s.DeleteAll(); err != nil {
			t.Fatalf("second DeleteAll() error = %v", err)
		}
	})
}

func assertSameCredential(t *testing.T, got, want ports.Credential) {
	t.Helper()
	if got.Login != want.Login || got.Access.Reveal() != want.Access.Reveal() ||
		got.Refresh.Reveal() != want.Refresh.Reveal() || !got.AccessExpiresAt.Equal(want.AccessExpiresAt) {
		// Never print the values: they stand in for secrets.
		t.Fatalf("credential differs from the one saved (login %q, want %q)", got.Login, want.Login)
	}
}
