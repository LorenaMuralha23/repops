// Package ports defines the interfaces between the RepOps core and the outside
// world (ADR-0002 item 2) and the data types and typed errors they exchange.
package ports

import (
	"errors"
	"time"
)

// Credential is the stored GitHub credential (ADR-0004 item 1, D-041). Refresh
// and AccessExpiresAt are optional: an entry without them is valid and is
// never refreshed.
type Credential struct {
	Login           string // GitHub login; raw text, sanitize before display
	Access          Secret
	Refresh         Secret
	AccessExpiresAt time.Time // zero when GitHub gave no expiry
}

// CredentialStore keeps the single RepOps credential in the OS keychain.
type CredentialStore interface {
	// Load returns the stored credential, or ErrNotFound, ErrUnreadable,
	// *UnavailableError or ErrAccessRefused.
	Load() (Credential, error)
	// Save replaces the stored credential with one write of the complete value
	// (AC-50). Errors: *UnavailableError, ErrAccessRefused, ErrWriteFailed.
	Save(Credential) error
	// DeleteAll removes every entry under the RepOps service, for any account
	// (FR-32, AC-38). Removing nothing is not an error. Errors:
	// *UnavailableError, ErrAccessRefused, ErrDeleteFailed.
	DeleteAll() error
}

// Credential store errors. None of them carries a stored value or the
// keychain's raw error text.
var (
	ErrNotFound      = errors.New("no stored credential")
	ErrUnreadable    = errors.New("the stored credential is unreadable")
	ErrAccessRefused = errors.New("the system keychain refused access (locked or denied)")
	ErrWriteFailed   = errors.New("the credential could not be saved")
	ErrDeleteFailed  = errors.New("the system keychain could not delete the credential")
)

// UnavailableError reports that no usable OS keychain exists (ADR-0004 item 3).
type UnavailableError struct {
	Component string // the missing component, e.g. "Windows Credential Manager"
}

func (e *UnavailableError) Error() string {
	return "no system keychain is available (" + e.Component + ")"
}
