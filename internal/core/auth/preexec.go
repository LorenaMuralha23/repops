package auth

import (
	"context"
	"errors"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// refreshTimeout bounds the one refresh an interrupt does not cancel
// (ADR-0005 item 7, D-056 D-5).
const refreshTimeout = 30 * time.Second

// ErrCredentialChanged: the stored access token is not the one this run is
// using, after another login or renewal (UC-06 §4.2, S-3).
var ErrCredentialChanged = errors.New("the stored credential changed")

// CredentialReadError: the stored credential could not be read before an
// execution, an entry removed meanwhile included. Cause is the store's error.
type CredentialReadError struct{ Cause error }

func (e *CredentialReadError) Error() string {
	return "the stored credential could not be read: " + e.Cause.Error()
}
func (e *CredentialReadError) Unwrap() error { return e.Cause }

// PreExecution is the credential check between the confirmation and the first
// repository (UC-06 §4.2). s is the session the run is using: the guard's, or
// the one of the delete-permission upgrade. earlier is the access token that an
// upgrade replaced, or empty; it is only added to the redaction set.
//
// The stored entry is read once, near expiry or not. First match wins:
//
//   - the read fails: *CredentialReadError;
//   - the stored access token is not s.Access: ErrCredentialChanged;
//   - near expiry, one refresh. It is not sent after an interrupt, and one
//     already sent is not cancelled by it (D-5). A pair that cannot be saved
//     is *RefreshSaveError, a rejection ports.ErrRejected, and any other
//     failure, its timeout included, keeps the current token;
//   - ctx is done: ErrInterrupted.
//
// Only a nil error allows repository requests, with the returned session.
//
// credentials are the credential values of the run, for redaction only, and are
// returned with every result. A new pair that could not be saved is not among
// them: it is discarded.
func PreExecution(ctx context.Context, store ports.CredentialStore, gw ports.GitHubGateway,
	s Session, earlier ports.Secret) (session Session, credentials []ports.Secret, err error) {
	add := func(secrets ...ports.Secret) {
		for _, secret := range secrets {
			if !secret.IsEmpty() {
				credentials = append(credentials, secret)
			}
		}
	}
	add(s.Access, earlier)

	stored, err := store.Load()
	if err != nil {
		return Session{}, credentials, &CredentialReadError{Cause: err}
	}
	add(stored.Access, stored.Refresh)
	if stored.Access.Reveal() != s.Access.Reveal() {
		return Session{}, credentials, ErrCredentialChanged
	}
	if ctx.Err() == nil {
		request, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
		defer cancel()
		cred, renewed, err := refreshIfNearExpiry(ctx, request, store, gw, stored)
		if renewed {
			add(cred.Access, cred.Refresh)
		}
		if err != nil {
			return Session{}, credentials, err
		}
		s.Access = cred.Access
	}
	// Only now: every reason above wins over an interrupt (S-11).
	if ctx.Err() != nil {
		return Session{}, credentials, ErrInterrupted
	}
	return s, credentials, nil
}
