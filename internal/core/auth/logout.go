// Package auth holds the UC-01 use cases: connect, the guard, the permission
// check, the delete-permission upgrade and logout (ADR-0002 item 1, D-041).
package auth

import (
	"errors"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// LogoutResult says what logout found.
type LogoutResult int

const (
	// LoggedOut: a RepOps entry existed (readable or not) and was removed.
	LoggedOut LogoutResult = iota + 1
	// NotConnected: there was no RepOps entry (S-12).
	NotConnected
)

func (r LogoutResult) String() string {
	switch r {
	case LoggedOut:
		return "LoggedOut"
	case NotConnected:
		return "NotConnected"
	default:
		return "LogoutResult(?)"
	}
}

// Logout removes every RepOps entry, for any login (FR-32, AC-38). It takes
// only the credential store: it makes no network request and works offline
// (S-13). RepOps cannot revoke tokens on GitHub (D-028); the caller shows that
// notice.
//
// If the keychain cannot be read (unavailable, locked or refused) nothing is
// attempted and the port error is returned; if the removal fails, its error is
// returned. In both cases the credential may still be stored (S-14).
func Logout(store ports.CredentialStore) (LogoutResult, error) {
	result := LoggedOut
	switch _, err := store.Load(); {
	case err == nil, errors.Is(err, ports.ErrUnreadable):
		// An entry exists.
	case errors.Is(err, ports.ErrNotFound):
		result = NotConnected
	default:
		return 0, err
	}
	// Always sweep the whole service: stale entries under other accounts are
	// removed even when the fixed entry is absent.
	if err := store.DeleteAll(); err != nil {
		return 0, err
	}
	return result, nil
}
