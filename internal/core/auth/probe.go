package auth

import (
	"context"
	"errors"
	"slices"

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
	if ctx.Err() != nil {
		return ErrInterrupted
	}
	user, err := gw.GetUser(ctx, access)
	var (
		rateLimit  *ports.RateLimitError
		unexpected *ports.UnexpectedError
	)
	switch {
	case ctx.Err() != nil:
		return ErrInterrupted
	case errors.Is(err, ports.ErrRejected):
		return ports.ErrRejected
	case errors.As(err, &rateLimit):
		return rateLimit
	case errors.As(err, &unexpected) && unexpected.Status == 403:
		return &AccessRestrictedError{Detail: unexpected.Detail}
	case err != nil:
		return &AccessRestrictedError{Detail: forbidden.Detail, Undetermined: true}
	}
	for _, scope := range required {
		if !slices.Contains(user.Scopes, scope) {
			return ErrPermissionRemoved
		}
	}
	return &AccessRestrictedError{Detail: forbidden.Detail, Undetermined: true}
}
