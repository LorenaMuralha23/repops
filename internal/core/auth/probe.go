package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// ErrPermissionRemoved: the ADR-0005 item 4a probe found that the credential
// no longer has a permission the operation needs (BR-18 "insufficient
// permission", detail "a required permission was removed").
var ErrPermissionRemoved = errors.New("insufficient permission: a required permission was removed")

// ssoDetail is the item 4a row 2 detail.
const ssoDetail = "single sign-on authorization required"

// ProbeForbidden classifies a 403 that is not a rate limit (ADR-0005 item 4a,
// D-038(2); UC-02 spec §4.5). required are the scopes the operation needs
// (listing: "repo").
//
//   - An X-GitHub-SSO header: *AccessRestrictedError with the SSO detail; no
//     probe (row 2).
//   - Otherwise exactly one read-only GET /user, never retried and not a
//     retry under BR-11 (row 4): 401 → ports.ErrRejected; rate limit → the
//     probe's *ports.RateLimitError; 403 → *AccessRestrictedError with the
//     probe's message; 200 lacking a required scope → ErrPermissionRemoved.
//   - 200 with every required scope, or a probe that fails any other way
//     (network, timeout, 5xx, malformed, redirect, missing scopes header;
//     plan A-5): *AccessRestrictedError with the original 403's message and
//     Undetermined set. A viewer-level listing has no repository-specific
//     case, so item 4a row 5 maps here.
//   - An interrupt: ErrInterrupted.
func ProbeForbidden(ctx context.Context, gw ports.GitHubGateway, access ports.Secret, required []string,
	forbidden *ports.ForbiddenError) error {
	if forbidden.SSO {
		return &AccessRestrictedError{Detail: text.Sanitize(ssoDetail)}
	}
	reach, err := ProbeAccess(ctx, gw, access, required)
	switch {
	case ctx.Err() != nil:
		// A listing stops at an interrupt, whatever the probe answered.
		return ErrInterrupted
	case reach == ReachGlobal:
		return err
	default:
		return &AccessRestrictedError{Detail: forbidden.Detail, Undetermined: true}
	}
}

// Reach is how far a 403 goes, as the ADR-0005 item 4a probe found. The zero
// value is no result.
type Reach int

const (
	// ReachGlobal: the credential or account is affected (BR-18).
	ReachGlobal Reach = iota + 1
	// ReachRepository: the credential works and has every required scope.
	ReachRepository
	// ReachUndetermined: the probe could not tell.
	ReachUndetermined
)

func (r Reach) String() string {
	switch r {
	case ReachGlobal:
		return "ReachGlobal"
	case ReachRepository:
		return "ReachRepository"
	case ReachUndetermined:
		return "ReachUndetermined"
	default:
		return "Reach(" + strconv.Itoa(int(r)) + ")"
	}
}

// ProbeAccess sends the one read-only GET /user that classifies a 403
// (ADR-0005 item 4a rows 4 and 5). required are the scopes the operation needs.
//
//   - ReachGlobal, with its cause: ports.ErrRejected, *ports.RateLimitError,
//     *AccessRestrictedError (a 403) or ErrPermissionRemoved.
//   - ReachRepository or ReachUndetermined, with a nil error.
//   - No Reach and ErrInterrupted: ctx was cancelled and no answer arrived.
//
// An answer that classifies (401, rate limit, 403, a missing scope, a granted
// probe) is used even if ctx was cancelled meanwhile, so an interrupt never
// hides a batch stop. Any other failure (network, 5xx, 404, redirect) while ctx
// is cancelled is reported as interrupted, because it cannot be told from an
// aborted request; it is safe, as no request follows (QA-V90). A deadline is a
// failed probe, not an interrupt.
func ProbeAccess(ctx context.Context, gw ports.GitHubGateway, access ports.Secret,
	required []string) (Reach, error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return 0, ErrInterrupted
	}
	user, err := gw.GetUser(ctx, access)
	var (
		rateLimit  *ports.RateLimitError
		forbidden  *ports.ForbiddenError
		unexpected *ports.UnexpectedError
	)
	switch {
	case errors.Is(err, ports.ErrRejected):
		return ReachGlobal, ports.ErrRejected
	case errors.As(err, &rateLimit):
		return ReachGlobal, rateLimit
	case errors.As(err, &forbidden):
		return ReachGlobal, &AccessRestrictedError{Detail: forbidden.Detail}
	case errors.As(err, &unexpected) && unexpected.Status == 403:
		return ReachGlobal, &AccessRestrictedError{Detail: unexpected.Detail}
	// An untyped 401 or 429 means the same as the typed error (fail closed).
	case errors.As(err, &unexpected) && unexpected.Status == 401:
		return ReachGlobal, ports.ErrRejected
	case errors.As(err, &unexpected) && unexpected.Status == 429:
		return ReachGlobal, &ports.RateLimitError{Step: unexpected.Step, Secondary: true}
	case err != nil && errors.Is(ctx.Err(), context.Canceled):
		return 0, ErrInterrupted
	case err != nil:
		return ReachUndetermined, nil
	}
	for _, scope := range required {
		if !slices.Contains(user.Scopes, scope) {
			return ReachGlobal, ErrPermissionRemoved
		}
	}
	return ReachRepository, nil
}
