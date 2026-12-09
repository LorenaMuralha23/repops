package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// ScopeRepo is the only scope requested at connect (ADR-0003 item 2).
const ScopeRepo = "repo"

// slowDownStep is added to the polling interval on every slow_down
// (ADR-0003 item 5, AC-05).
const slowDownStep = 5 * time.Second

// ConnectOutcome is how a successful connect ended (spec §5: all exit 0).
type ConnectOutcome int

const (
	// Connected: a new credential was stored (first connect, or a reconnect
	// that kept the same account or replaced an unreadable entry).
	Connected ConnectOutcome = iota + 1
	// Reconnected: the stored credential of PreviousLogin was unusable and
	// the user authorized another account (S-3).
	Reconnected
	// AlreadyConnected: the stored credential is usable; nothing started
	// (D-039).
	AlreadyConnected
)

func (o ConnectOutcome) String() string {
	switch o {
	case Connected:
		return "Connected"
	case Reconnected:
		return "Reconnected"
	case AlreadyConnected:
		return "AlreadyConnected"
	default:
		return "ConnectOutcome(" + strconv.Itoa(int(o)) + ")"
	}
}

// ConnectResult is the result of a successful Connect. Logins are GitHub's
// raw text: sanitize them before display (NFR-08).
type ConnectResult struct {
	Outcome       ConnectOutcome
	Login         string
	PreviousLogin string // Reconnected only
}

// ReconnectReason says why a stored credential is being replaced (§4.2).
type ReconnectReason int

const (
	StoredRejected   ReconnectReason = iota + 1 // GET /user 401 (S-3)
	StoredLacksRepo                             // usable but without "repo" (S-3)
	StoredUnreadable                            // unparseable or no access token (S-4)
	// StoredRenewedRejected: the refresh succeeded and the new pair was
	// stored, then GET /user answered 401 (D-045, AC-61).
	StoredRenewedRejected
)

func (r ReconnectReason) String() string {
	switch r {
	case StoredRejected:
		return "StoredRejected"
	case StoredLacksRepo:
		return "StoredLacksRepo"
	case StoredUnreadable:
		return "StoredUnreadable"
	case StoredRenewedRejected:
		return "StoredRenewedRejected"
	default:
		return "ReconnectReason(" + strconv.Itoa(int(r)) + ")"
	}
}

// ConnectUI shows the progress of Connect. Connect calls it in this order:
// Reconnecting (only when an entry is replaced), PermissionNotice (always
// before the device-code request, FR-04/AC-01), ShowDeviceCode.
type ConnectUI interface {
	// Reconnecting: the stored credential is unusable for reason; storedLogin
	// is its raw login ("" when unreadable).
	Reconnecting(reason ReconnectReason, storedLogin string)
	// PermissionNotice: the connect permission text (FR-04, D-039).
	PermissionNotice()
	// ShowDeviceCode: the verification URL, the user code and the warning.
	ShowDeviceCode(code ports.DeviceCode)
}

// Stage is the step of Connect that failed.
type Stage int

const (
	StageKeychain         Stage = iota + 1 // reading the stored entry (S-1)
	StageStoredValidation                  // validating the stored credential (§4.2)
	StageDeviceCode                        // requesting the device code
	StagePoll                              // waiting for authorization
	StageValidation                        // validating the new credential
	StageSave                              // storing the new credential
)

func (s Stage) String() string {
	switch s {
	case StageKeychain:
		return "keychain"
	case StageStoredValidation:
		return "stored credential validation"
	case StageDeviceCode:
		return "device code request"
	case StagePoll:
		return "authorization wait"
	case StageValidation:
		return "new credential validation"
	case StageSave:
		return "credential save"
	default:
		return "Stage(" + strconv.Itoa(int(s)) + ")"
	}
}

// MayHaveAuthorized reports whether the user may already have authorized
// RepOps on GitHub when this stage failed (the S-7 hint).
func (s Stage) MayHaveAuthorized() bool { return s == StagePoll || s == StageValidation }

// ConnectError is every error Connect returns: the stage plus the cause.
// The cause is one of: ErrInterrupted, ErrInsufficientPermission,
// *AccessRestrictedError, *SaveError, *RefreshSaveError, or a port error (ports.ErrDenied,
// ports.ErrExpired, ports.ErrRejected, *ports.NetworkError,
// *ports.RateLimitError, *ports.UnexpectedError, *ports.UnavailableError,
// ports.ErrAccessRefused, or another credential-store error). No cause
// carries a secret.
type ConnectError struct {
	Stage Stage
	Err   error
	// StoredRenewed: during stored validation, a refreshed pair was written
	// before the failure, so the entry was renewed (same account, new
	// tokens) rather than left unchanged.
	StoredRenewed bool
}

func (e *ConnectError) Error() string { return e.Err.Error() }
func (e *ConnectError) Unwrap() error { return e.Err }

var (
	// ErrInterrupted: the user interrupted before the write started; nothing
	// was stored (D-039, AC-33, AC-34).
	ErrInterrupted = errors.New("interrupted")
	// ErrInsufficientPermission: GitHub did not grant "repo" (S-5).
	ErrInsufficientPermission = errors.New(`insufficient permission: the "repo" permission was not granted`)
)

// AccessRestrictedError: GET /user answered 403 without rate-limit signals.
// GET /user is not repository-specific, so the refusal is global
// (BR-18, D-037, ADR-0005 item 4a; D-043).
type AccessRestrictedError struct {
	Detail text.SafeText // GitHub's sanitized message; may be empty
	// Undetermined: the ADR-0005 item 4a probe could not tell a global cause
	// from another one (UC-02 §4.5: "; cause could not be determined").
	Undetermined bool
}

func (e *AccessRestrictedError) Error() string {
	msg := "access restricted by GitHub"
	if !e.Detail.IsEmpty() {
		msg += ": " + e.Detail.String()
	}
	if e.Undetermined {
		msg += "; cause could not be determined"
	}
	return msg
}

// SaveError: the new credential could not be written; nothing was stored and
// the credential was discarded (AC-07). Cause is the store's error.
type SaveError struct{ Cause error }

func (e *SaveError) Error() string { return "the credential could not be saved: " + e.Cause.Error() }
func (e *SaveError) Unwrap() error { return e.Cause }

// Connect runs UC-01 connect (spec §4.1-4.3). It reads the keychain before
// any network request (S-1); with a stored entry it validates it first and
// stops if it is usable (D-039); otherwise it shows the permission notice,
// runs the device flow for "repo", validates the new token with GET /user,
// and stores it with one write.
//
// An interrupt (ctx cancelled) before the write starts returns
// ErrInterrupted and stores nothing; once the write has started it
// completes and Connect reports success (A-3, D-043). Requests are never
// re-sent: a failed poll ends the flow (S-7, D-033).
//
// Validating a stored entry includes the guard's near-expiry refresh
// (QA-V22): a rejected refresh replaces the entry (S-3); a refresh whose
// new pair cannot be written ends Connect with *RefreshSaveError, because
// the stored credential no longer works (ADR-0003 item 6).
func Connect(ctx context.Context, store ports.CredentialStore, gw ports.GitHubGateway, ui ConnectUI) (ConnectResult, error) {
	fail := func(stage Stage, err error) (ConnectResult, error) {
		return ConnectResult{}, &ConnectError{Stage: stage, Err: err}
	}

	previous := ""
	switch stored, err := store.Load(); {
	case err == nil:
		res, reason, renewed, err := validateStored(ctx, store, gw, stored)
		if err != nil {
			return ConnectResult{}, &ConnectError{Stage: StageStoredValidation, Err: err, StoredRenewed: renewed}
		}
		if reason == 0 {
			return res, nil
		}
		previous = stored.Login
		ui.Reconnecting(reason, stored.Login)
	case errors.Is(err, ports.ErrUnreadable):
		ui.Reconnecting(StoredUnreadable, "")
	case errors.Is(err, ports.ErrNotFound):
	default:
		return fail(StageKeychain, err)
	}

	ui.PermissionNotice()
	code, err := gw.RequestDeviceCode(ctx, []string{ScopeRepo})
	if err != nil {
		return fail(StageDeviceCode, interrupted(ctx, err))
	}
	ui.ShowDeviceCode(code)

	tokens, err := waitForToken(ctx, gw, code)
	if err != nil {
		return fail(StagePoll, err)
	}
	receivedAt := time.Now()

	user, err := gw.GetUser(ctx, tokens.Access)
	if err != nil {
		return fail(StageValidation, validationError(ctx, err))
	}
	if !slices.Contains(user.Scopes, ScopeRepo) {
		return fail(StageValidation, ErrInsufficientPermission)
	}
	// Last point where an interrupt cancels the connect (AC-34). The tokens
	// are dropped with this frame and never shown.
	if ctx.Err() != nil {
		return fail(StageSave, ErrInterrupted)
	}
	cred := ports.Credential{Login: user.Login, Access: tokens.Access, Refresh: tokens.Refresh}
	if tokens.AccessExpiresIn > 0 {
		cred.AccessExpiresAt = receivedAt.Add(tokens.AccessExpiresIn).UTC()
	}
	// The store API takes no context: a write that started always completes
	// (A-3), and its result alone decides the outcome.
	if err := store.Save(cred); err != nil {
		return fail(StageSave, &SaveError{Cause: err})
	}
	if previous != "" && previous != user.Login {
		return ConnectResult{Outcome: Reconnected, Login: user.Login, PreviousLogin: previous}, nil
	}
	return ConnectResult{Outcome: Connected, Login: user.Login}, nil
}

// validateStored runs validation on a stored credential (§4.2 = §4.4 steps
// 1-3): the same near-expiry refresh as the guard (QA-V22), then GET /user.
// It returns either an AlreadyConnected result, a reason to replace the
// entry, or an error that ends Connect. renewed reports whether a refreshed
// pair was stored, so a later failure does not claim the entry is unchanged.
func validateStored(ctx context.Context, store ports.CredentialStore, gw ports.GitHubGateway,
	stored ports.Credential) (res ConnectResult, reason ReconnectReason, renewed bool, err error) {
	cred, renewed, err := refreshIfNearExpiry(ctx, ctx, store, gw, stored)
	switch {
	case errors.Is(err, ports.ErrRejected):
		return ConnectResult{}, StoredRejected, false, nil
	case err != nil:
		return ConnectResult{}, 0, renewed, err
	}
	user, err := gw.GetUser(ctx, cred.Access)
	switch {
	case errors.Is(err, ports.ErrRejected) && ctx.Err() == nil:
		if renewed {
			return ConnectResult{}, StoredRenewedRejected, true, nil
		}
		return ConnectResult{}, StoredRejected, false, nil
	case err != nil:
		return ConnectResult{}, 0, renewed, validationError(ctx, err)
	case !slices.Contains(user.Scopes, ScopeRepo):
		return ConnectResult{}, StoredLacksRepo, renewed, nil
	}
	rekey(store, cred, user.Login)
	return ConnectResult{Outcome: AlreadyConnected, Login: user.Login}, 0, renewed, nil
}

// validationError maps a GET /user failure: an interrupt, a non-rate-limit
// 403 (D-043), or the port error as is.
func validationError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ErrInterrupted
	}
	var u *ports.UnexpectedError
	if errors.As(err, &u) && u.Status == 403 {
		return &AccessRestrictedError{Detail: u.Detail}
	}
	return err
}

// interrupted turns any failure seen after the user interrupted into
// ErrInterrupted, so an aborted request is never reported as a network
// error.
func interrupted(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ErrInterrupted
	}
	return err
}

// waitForToken is the polling policy (ADR-0003 item 5, AC-03, AC-05,
// AC-33): no poll before the initial interval; slow_down adds 5 s
// cumulatively, or uses GitHub's interval when larger; no poll at or after
// the code lifetime; an interrupt ends the wait at once; any failed poll
// ends the flow (S-7).
func waitForToken(ctx context.Context, gw ports.GitHubGateway, code ports.DeviceCode) (ports.TokenSet, error) {
	wait := code.Interval
	deadline := time.Now().Add(code.ExpiresIn)
	for {
		next := time.Now().Add(wait)
		expires := !next.Before(deadline)
		if expires {
			next = deadline
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ports.TokenSet{}, ErrInterrupted
		case <-timer.C:
		}
		if expires {
			return ports.TokenSet{}, ports.ErrExpired
		}
		res, err := gw.PollDeviceToken(ctx, code)
		if err != nil {
			return ports.TokenSet{}, interrupted(ctx, err)
		}
		switch res.Status {
		case ports.PollPending:
		case ports.PollSlowDown:
			wait = max(wait+slowDownStep, res.Interval)
		case ports.PollGranted:
			return res.Tokens, nil
		default:
			return ports.TokenSet{}, &ports.UnexpectedError{Step: ports.StepPoll,
				Detail: text.Sanitize("unknown poll status")}
		}
	}
}
