package ports

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// GitHubGateway is the GitHub port (ADR-0002 item 2): the authentication
// subset used by UC-01 (ADR-0003) and the UC-02 listing. The single-repository
// read and the visibility change are the second interface of the same port,
// RepositoryGateway (UC-04 plan §4.2).
//
// Every method sends at most one request and never retries or follows a
// redirect (S-16, ADR-0005 items 3 and 5); the adapter's transport also never
// re-sends a request on its own (HTTP/1.1 only, no connection reuse). If ctx
// is already done, or is cancelled while the request is in flight, the method
// returns ctx.Err() unwrapped, so callers can tell an interrupt from a network
// failure.
//
// Errors besides ctx.Err(): ErrDenied, ErrExpired, ErrRejected,
// *NetworkError, *RateLimitError, *UnexpectedError and (listing only)
// *ForbiddenError. None of them carries
// a secret, a request URL, a header or a raw response body.
type GitHubGateway interface {
	// RequestDeviceCode starts the device flow for the given scopes.
	RequestDeviceCode(ctx context.Context, scopes []string) (DeviceCode, error)
	// PollDeviceToken sends one token poll for code. The polling policy
	// (interval, slow_down, deadline, interrupt) belongs to the caller.
	PollDeviceToken(ctx context.Context, code DeviceCode) (PollResult, error)
	// RefreshToken exchanges a refresh token for a new, rotated pair.
	RefreshToken(ctx context.Context, refresh Secret) (TokenSet, error)
	// GetUser validates an access token with GET /user and returns the login
	// and the granted scopes.
	GetUser(ctx context.Context, access Secret) (User, error)
	// ListOwnedRepositories sends one request of the owned-repository
	// listing (UC-02): the page after cursor, or the first page when after
	// is "". Repositories are owner-affiliated only and ordered by creation
	// time ascending (FR-07, S-11). Besides the errors above it returns
	// *ForbiddenError for a 403 that is not a rate limit.
	ListOwnedRepositories(ctx context.Context, access Secret, after string) (RepoPage, error)
}

// DeviceCode is a started device flow. The user code and the verification
// URL are not secrets and must be shown (spec §6); they come sanitized, and
// the URL is an https URL on host github.com that starts with
// "https://github.com/" and holds no space or control rune (S-17, QA-V13).
type DeviceCode struct {
	DeviceCode      Secret
	UserCode        text.SafeText
	VerificationURI text.SafeText
	ExpiresIn       time.Duration // lifetime of the device code; always > 0
	Interval        time.Duration // minimum wait between polls; always > 0
}

// PollStatus is the non-error outcome of one token poll.
type PollStatus int

const (
	// PollPending: authorization_pending, keep waiting.
	PollPending PollStatus = iota + 1
	// PollSlowDown: slow_down; the caller must poll less often (AC-05).
	PollSlowDown
	// PollGranted: the user authorized; PollResult.Tokens holds the pair.
	PollGranted
)

func (s PollStatus) String() string {
	switch s {
	case PollPending:
		return "PollPending"
	case PollSlowDown:
		return "PollSlowDown"
	case PollGranted:
		return "PollGranted"
	default:
		return "PollStatus(" + strconv.Itoa(int(s)) + ")"
	}
}

// PollResult is the outcome of one token poll.
type PollResult struct {
	Status PollStatus
	// Interval is GitHub's new minimum interval sent with slow_down, or 0
	// when the response gave none. Set only for PollSlowDown.
	Interval time.Duration
	// Tokens is set only for PollGranted.
	Tokens TokenSet
}

// TokenSet is an issued or refreshed token pair.
type TokenSet struct {
	Access  Secret
	Refresh Secret // empty when GitHub issued no refresh token
	// AccessExpiresIn is the access token lifetime, or 0 when GitHub said it
	// does not expire.
	AccessExpiresIn time.Duration
}

// User is the result of GET /user.
type User struct {
	// Login is GitHub's raw login, kept raw because it is stored and
	// compared; sanitize it before display (NFR-08, S-17).
	Login string
	// Scopes are the granted OAuth scopes from X-OAuth-Scopes, sorted and
	// de-duplicated; empty when the token has none.
	Scopes []string
}

// Gateway errors without detail.
var (
	// ErrDenied: the user denied (or GitHub reported access_denied).
	ErrDenied = errors.New("authorization was denied on GitHub")
	// ErrExpired: the device code expired before authorization.
	ErrExpired = errors.New("the device code expired before authorization")
	// ErrRejected: GitHub rejected the credential (GET /user 401, or a
	// refused refresh token).
	ErrRejected = errors.New("GitHub rejected the credential")
)

// Step names the request that failed, for the messages that name it (S-7).
type Step int

const (
	StepDeviceCode Step = iota + 1
	StepPoll
	StepRefresh
	StepValidation
	StepListing
	StepRepositoryRead
	StepVisibilityChange
	StepRepositoryDelete
)

func (s Step) String() string {
	switch s {
	case StepDeviceCode:
		return "device code request"
	case StepPoll:
		return "authorization check"
	case StepRefresh:
		return "credential refresh"
	case StepValidation:
		return "credential validation"
	case StepListing:
		return "repository listing"
	case StepRepositoryRead:
		return "repository read"
	case StepVisibilityChange:
		return "visibility change"
	case StepRepositoryDelete:
		return "repository deletion"
	default:
		return "GitHub request"
	}
}

// NetworkError: the request could not be completed (connection failure,
// TLS failure, timeout, or the response could not be read).
type NetworkError struct {
	Step    Step
	Timeout bool
	// NotSent is true only when it is certain that no byte of a change request
	// left the machine (UC-06 §4.6, S-6). false, the default, means it may
	// have been sent, so the result of a change request is ambiguous.
	NotSent bool
}

func (e *NetworkError) Error() string {
	if e.Timeout {
		return "network error during the " + e.Step.String() + " (timed out)"
	}
	return "network error during the " + e.Step.String()
}

// RateLimitError: GitHub's primary or secondary rate limit was reached
// (BR-18, NFR-06, ADR-0005 item 4). The reset values are only reported,
// never waited on (D-020).
type RateLimitError struct {
	Step      Step
	Secondary bool
	// ResetAt is from x-ratelimit-reset; zero when absent.
	ResetAt time.Time
	// RetryAfter is from retry-after; zero when absent.
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	kind := "rate limit"
	if e.Secondary {
		kind = "secondary rate limit"
	}
	msg := "GitHub " + kind + " reached during the " + e.Step.String()
	switch {
	case !e.ResetAt.IsZero():
		msg += "; resets at " + e.ResetAt.UTC().Format(time.RFC3339)
	case e.RetryAfter > 0:
		msg += "; retry after " + e.RetryAfter.String()
	}
	return msg
}

// UnexpectedError: GitHub answered with something RepOps does not accept:
// a server error, a redirect, an unknown or unsupported error code, a
// malformed or incomplete body, a verification URL outside github.com, or
// an unexpected status (spec §4.3 last row, AC-44).
type UnexpectedError struct {
	Step Step
	// Status is the HTTP status code, or 0 when no response was involved.
	Status int
	// Detail says what was wrong. It is sanitized and holds no secret; it may
	// quote GitHub's error code and description.
	Detail text.SafeText
}

// ServerError reports a 5xx response.
func (e *UnexpectedError) ServerError() bool { return e.Status >= 500 && e.Status <= 599 }

// Redirect reports a 3xx response, which is never followed.
func (e *UnexpectedError) Redirect() bool { return e.Status >= 300 && e.Status <= 399 }

func (e *UnexpectedError) Error() string {
	msg := "unexpected GitHub response during the " + e.Step.String()
	if e.ServerError() {
		msg = "GitHub server error during the " + e.Step.String()
	}
	if e.Status != 0 {
		msg += fmt.Sprintf(" (HTTP %d)", e.Status)
	}
	if !e.Detail.IsEmpty() {
		msg += ": " + e.Detail.String()
	}
	return msg
}
