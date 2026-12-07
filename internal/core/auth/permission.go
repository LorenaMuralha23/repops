package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// ScopeDeleteRepo is the extra scope deletion needs (ADR-0003 item 3).
const ScopeDeleteRepo = "delete_repo"

// Operation is what a caller is about to preview (FR-33).
type Operation int

const (
	OpVisibility Operation = iota + 1 // UC-04: needs "repo"
	OpDelete                          // UC-05: needs "repo" and "delete_repo" (S-18)
	OpList                            // UC-02: needs "repo" (S-2); never "delete_repo" (FR-33)
)

func (o Operation) String() string {
	switch o {
	case OpVisibility:
		return "OpVisibility"
	case OpDelete:
		return "OpDelete"
	case OpList:
		return "OpList"
	default:
		return "Operation(" + strconv.Itoa(int(o)) + ")"
	}
}

// Permission is the result of CheckPermission when the caller may go on.
type Permission int

const (
	// PermissionGranted: every scope the operation needs is granted.
	PermissionGranted Permission = iota + 1
	// PermissionNeedsUpgrade: deletion with "repo" only; the caller runs
	// UpgradeDelete before the preview (§4.6).
	PermissionNeedsUpgrade
)

func (p Permission) String() string {
	switch p {
	case PermissionGranted:
		return "PermissionGranted"
	case PermissionNeedsUpgrade:
		return "PermissionNeedsUpgrade"
	default:
		return "Permission(" + strconv.Itoa(int(p)) + ")"
	}
}

// ErrDeleteNotGranted: the upgrade was approved by the connected account,
// but GitHub still does not report "delete_repo" (S-19, AC-49).
var ErrDeleteNotGranted = errors.New(`insufficient permission: the "delete_repo" permission was not granted`)

// CheckPermission is the check before a preview (spec §4.5). It reads the
// scopes the guard got from GET /user (S-2), so it sends no request. A
// session without "repo" returns ErrInsufficientPermission for both
// operations (AC-18, S-18).
func CheckPermission(s Session, op Operation) (Permission, error) {
	if !s.HasScope(ScopeRepo) {
		return 0, ErrInsufficientPermission
	}
	if op == OpDelete && !s.HasScope(ScopeDeleteRepo) {
		return PermissionNeedsUpgrade, nil
	}
	return PermissionGranted, nil
}

// UpgradeUI shows the progress of UpgradeDelete, in this order.
type UpgradeUI interface {
	// DeletePermissionNotice: why deletion needs "delete_repo" and that it
	// stays granted until revoked (FR-04); always before the device-code
	// request (AC-19).
	DeletePermissionNotice()
	// ShowDeviceCode: the verification URL, the user code and the warning,
	// as at connect. connectedLogin is the raw login that must authorize.
	ShowDeviceCode(code ports.DeviceCode, connectedLogin string)
}

// CancelledError: the user denied, abandoned or let the code expire, or
// interrupted before the write (spec §4.6, exit 4, D-039). Cause is
// ports.ErrDenied, ports.ErrExpired or ErrInterrupted.
type CancelledError struct{ Cause error }

func (e *CancelledError) Error() string {
	return "the delete permission request was cancelled: " + e.Cause.Error()
}
func (e *CancelledError) Unwrap() error { return e.Cause }

// AccountMismatchError: the upgrade was authorized by Other, not by the
// connected account (S-10). Other has now authorized RepOps with delete
// permission on GitHub. Logins are raw: sanitize them before display.
type AccountMismatchError struct {
	Connected, Other string
	// OtherGrantedDelete: GitHub reported "delete_repo" for Other's token, so
	// Other has authorized RepOps with delete permission (QA-V25 i).
	OtherGrantedDelete bool
}

func (e *AccountMismatchError) Error() string {
	return "the authorizing GitHub account does not match the connected account"
}

// UpgradeDelete is the delete-permission upgrade (spec §4.6, FR-33, FR-04):
// the notice, a device flow for "repo delete_repo", the checks that the
// authorizing login is s.Login (S-10) and that both scopes are granted
// (S-19), then one write that replaces the stored credential. It returns
// the new session on success ("granted"); the caller then continues to the
// preview.
//
// On any error nothing is stored, the previous entry is kept and a received
// token is discarded, never shown. Errors: *CancelledError (exit 4);
// *AccountMismatchError; ErrInsufficientPermission ("repo" missing);
// ErrDeleteNotGranted; *SaveError (S-11);
// *ports.NetworkError; *ports.RateLimitError and *AccessRestrictedError
// (D-044); ports.ErrRejected and *ports.UnexpectedError. Requests are never
// re-sent (D-033). An interrupt after the write started does not stop it:
// the result is "granted" (A-3, AC-57).
func UpgradeDelete(ctx context.Context, store ports.CredentialStore, gw ports.GitHubGateway,
	s Session, ui UpgradeUI) (Session, error) {
	ui.DeletePermissionNotice()
	code, err := gw.RequestDeviceCode(ctx, []string{ScopeRepo, ScopeDeleteRepo})
	if err != nil {
		return Session{}, cancelled(ctx, err)
	}
	ui.ShowDeviceCode(code, s.Login)

	tokens, err := waitForToken(ctx, gw, code)
	if err != nil {
		return Session{}, cancelled(ctx, err)
	}
	receivedAt := time.Now()

	user, err := gw.GetUser(ctx, tokens.Access)
	if err != nil {
		return Session{}, cancelled(ctx, validationError(ctx, err))
	}
	if user.Login != s.Login {
		return Session{}, &AccountMismatchError{Connected: s.Login, Other: user.Login,
			OtherGrantedDelete: slices.Contains(user.Scopes, ScopeDeleteRepo)}
	}
	// Both scopes are required (S-18): replacing a working "repo" credential
	// with one that lacks it would break listing and visibility.
	if !slices.Contains(user.Scopes, ScopeRepo) {
		return Session{}, ErrInsufficientPermission
	}
	if !slices.Contains(user.Scopes, ScopeDeleteRepo) {
		return Session{}, ErrDeleteNotGranted
	}
	// Last point where an interrupt cancels the upgrade (AC-34).
	if ctx.Err() != nil {
		return Session{}, &CancelledError{Cause: ErrInterrupted}
	}
	cred := ports.Credential{Login: user.Login, Access: tokens.Access, Refresh: tokens.Refresh}
	if tokens.AccessExpiresIn > 0 {
		cred.AccessExpiresAt = receivedAt.Add(tokens.AccessExpiresIn).UTC()
	}
	if err := store.Save(cred); err != nil {
		return Session{}, &SaveError{Cause: err}
	}
	return Session{Login: user.Login, Scopes: user.Scopes, Access: tokens.Access}, nil
}

// cancelled maps the outcomes that mean "the user did not complete the
// request" to *CancelledError (spec §4.6 first row): an interrupt, a denial
// and an expired code. Everything else is a failure (exit 1).
func cancelled(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil || errors.Is(err, ErrInterrupted):
		return &CancelledError{Cause: ErrInterrupted}
	case errors.Is(err, ports.ErrDenied), errors.Is(err, ports.ErrExpired):
		return &CancelledError{Cause: err}
	default:
		return err
	}
}
