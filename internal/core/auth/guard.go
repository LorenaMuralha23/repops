package auth

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// RefreshThreshold: an access token with less than this left is refreshed
// before use (ADR-0003 item 6, initial value).
const RefreshThreshold = time.Hour

var (
	// ErrNotConnected: there is no stored credential (FR-03, AC-12).
	ErrNotConnected = errors.New("not connected to GitHub")
)

// RefreshSaveError: GitHub rotated the token pair but the new pair could not
// be written. The old access token is already invalid, so the stored
// credential no longer works; the new pair was discarded, never shown
// (ADR-0003 item 6, D-034(4), AC-15). Cause is the store's error.
type RefreshSaveError struct{ Cause error }

func (e *RefreshSaveError) Error() string {
	return "the renewed credential could not be saved: " + e.Cause.Error()
}
func (e *RefreshSaveError) Unwrap() error { return e.Cause }

// Session is a usable connection, returned by Guard after GitHub accepted
// the stored credential (S-2). Access is the token for the repository
// requests that follow; it is a ports.Secret, so formatting a Session never
// shows it. Login is GitHub's raw login: sanitize it before display.
type Session struct {
	Login  string
	Scopes []string
	Access ports.Secret
}

// HasScope reports whether GitHub granted scope to the session's token.
func (s Session) HasScope(scope string) bool { return slices.Contains(s.Scopes, scope) }

// Guard runs before any repository request of UC-02, UC-04 and UC-05 (spec
// §4.4, FR-03): (1) read the entry; (2) refresh if the access token is near
// expiry, writing the new pair before using it; (3) GET /user. Only a nil
// error allows repository requests.
//
// Errors: ErrNotConnected, ports.ErrUnreadable, *ports.UnavailableError,
// ports.ErrAccessRefused (or another store error), ports.ErrRejected (refresh
// rejected or GET /user 401), *RefreshSaveError, *ports.NetworkError,
// *ports.RateLimitError, *AccessRestrictedError, *ports.UnexpectedError, and
// ErrInterrupted. The exit code for ErrInterrupted belongs to the caller
// (spec §12, handed to UC-02/UC-03).
//
// A renamed login is re-keyed with one write; if that write fails the guard
// still continues, because the credential is valid and unchanged (A-1,
// AC-55).
func Guard(ctx context.Context, store ports.CredentialStore, gw ports.GitHubGateway) (Session, error) {
	stored, err := store.Load()
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return Session{}, ErrNotConnected
	case err != nil:
		return Session{}, err
	}
	cred, _, err := refreshIfNearExpiry(ctx, ctx, store, gw, stored)
	if err != nil {
		return Session{}, err
	}
	user, err := gw.GetUser(ctx, cred.Access)
	if err != nil {
		return Session{}, validationError(ctx, err)
	}
	rekey(store, cred, user.Login)
	return Session{Login: user.Login, Scopes: user.Scopes, Access: cred.Access}, nil
}

// refreshIfNearExpiry is step 2 of validation (§4.4), shared by Guard, Connect
// (QA-V22) and PreExecution. It returns the credential to validate and whether
// a refreshed pair was stored.
//
// ctx is the interrupt; request is the context of the refresh request. Guard
// and Connect pass the same one twice. PreExecution passes a request context
// that the interrupt does not cancel (UC-06 D-5), whose deadline is then an
// ordinary refresh failure.
//
//   - No refresh token or no expiry, or more than RefreshThreshold left: no
//     request (AC-47).
//   - Refresh rejected: ports.ErrRejected (AC-14).
//   - Any other refresh failure (network, 5xx, malformed body, redirect, rate
//     limit): continue with the current token; GET /user decides (A-2,
//     AC-16, AC-56).
//   - Rotated: the new pair is written with one write, even if the user
//     interrupts meanwhile (the old access token is already invalid); then a
//     write failure returns *RefreshSaveError (AC-15) and an interrupt
//     returns ErrInterrupted (AC-35).
func refreshIfNearExpiry(ctx, request context.Context, store ports.CredentialStore, gw ports.GitHubGateway,
	stored ports.Credential) (ports.Credential, bool, error) {
	if stored.Refresh.IsEmpty() || stored.AccessExpiresAt.IsZero() ||
		time.Until(stored.AccessExpiresAt) >= RefreshThreshold {
		return stored, false, nil
	}
	tokens, err := gw.RefreshToken(request, stored.Refresh)
	switch {
	case err != nil && errors.Is(request.Err(), context.Canceled):
		// The request was aborted: whether GitHub rotated is unknown, and
		// nothing may follow the interrupt.
		return stored, false, ErrInterrupted
	case errors.Is(err, ports.ErrRejected):
		return stored, false, ports.ErrRejected
	case err != nil:
		return stored, false, nil
	}
	renewed := ports.Credential{Login: stored.Login, Access: tokens.Access, Refresh: tokens.Refresh}
	if tokens.AccessExpiresIn > 0 {
		renewed.AccessExpiresAt = time.Now().Add(tokens.AccessExpiresIn).UTC()
	}
	if err := store.Save(renewed); err != nil {
		return stored, false, &RefreshSaveError{Cause: err}
	}
	if ctx.Err() != nil {
		return renewed, true, ErrInterrupted
	}
	return renewed, true, nil
}

// rekey stores cred under GitHub's current login when the login was renamed
// (S-15). The write carries no new token pair (a refreshed pair was already
// written), so a failure only leaves the stored login field stale and is
// ignored (A-1, AC-55).
func rekey(store ports.CredentialStore, cred ports.Credential, login string) {
	if login == cred.Login {
		return
	}
	cred.Login = login
	_ = store.Save(cred)
}
