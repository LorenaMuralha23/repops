package ports

import (
	"context"
	"strconv"
)

// RepositoryGateway is the single-repository half of the GitHub port (UC-04
// plan §4.2, ADR-0002 item 2 as amended): one GitHub port, two interfaces, one
// adapter. It is separate from GitHubGateway so the guard, listing, permission
// and probe code never see a write method (interface segregation).
//
// Like GitHubGateway, every method sends at most one request and never retries
// or follows a redirect. If ctx is already done, or is cancelled while the
// request is in flight, the method returns ctx.Err() unwrapped.
//
// Errors besides ctx.Err(): ErrRejected (401), *RateLimitError,
// *ForbiddenError (any other 403, with GitHub's message in Detail),
// *UnexpectedError (redirects, 404, 409, 422, other 4xx, 5xx, a body over the
// cap, a malformed GET body) and *NetworkError. None carries a secret, a request URL,
// a header or a raw response body.
//
// The Detail of a *ForbiddenError is GitHub's message alone, on purpose: the
// executor compares it exactly with the archived-repository message. The
// Detail of a 4xx *UnexpectedError of SetVisibility is the message followed by
// up to three errors[].message values, so the "still in progress" text is found
// wherever GitHub puts it (UC-04 plan §4.2, QA-U2-5).
type RepositoryGateway interface {
	// GetRepository reads one repository with GET /repos/{owner}/{name}. A value
	// the response did not carry stays zero in the RepoState. An owner or name
	// that is not a single path segment is *UnexpectedError with Status 0 and no
	// request.
	GetRepository(ctx context.Context, access Secret, owner, name string) (RepoState, error)
	// SetVisibility sends PATCH /repos/{owner}/{name} with the body
	// {"visibility":"public"} or {"visibility":"private"} and nothing else;
	// any other visibility, and any owner or name that is not a single path
	// segment, is *NetworkError{NotSent: true} before any request. A 2xx is
	// returned as VisibilityChange with a nil error, whatever its body; the
	// caller decides whether it proves the change.
	SetVisibility(ctx context.Context, access Secret, owner, name, visibility string) (VisibilityChange, error)
	// DeleteRepository sends DELETE /repos/{owner}/{name} with no body and no
	// idempotency header (UC-05 spec §4.11, S-13). An owner or name that is not
	// a single path segment is *NetworkError{NotSent: true} before any request.
	// Any 2xx is returned as RepositoryDeletion with a nil error, whatever its
	// body; the caller decides whether it proves the deletion (S-14: only 204
	// does). A transport failure is a *NetworkError whose NotSent is true only
	// when no connection was obtained or the request was blocked, as for
	// SetVisibility. Errors use Step StepRepositoryDelete.
	DeleteRepository(ctx context.Context, access Secret, owner, name string) (RepositoryDeletion, error)
	// GetRepositoryByID reads one repository with GET /repositories/{id}, the
	// identifier read of the UC-05 state check (spec §4.11, OQ-4 option (d)).
	// The response is parsed and classified exactly as in GetRepository, with
	// Step StepRepositoryRead. An id that is not positive is *UnexpectedError
	// with Status 0 and no request.
	GetRepositoryByID(ctx context.Context, access Secret, id int64) (RepoState, error)
}

// RepositoryDeletion is a 2xx answer to the repository DELETE. Its body is
// not interpreted.
type RepositoryDeletion struct {
	// Status is the HTTP status, 200..299.
	Status int
}

// VisibilityChange is a 2xx answer to the visibility PATCH.
type VisibilityChange struct {
	// Status is the HTTP status, 200..299.
	Status int
	// State is what the body carried; the zero RepoState when the body was
	// empty or unreadable.
	State RepoState
}

// RepoState is one repository as a read observed it, to be compared with the
// confirmed snapshot (BR-17, UC-06 §4.4). Every string is GitHub's raw text:
// sanitize it before display (NFR-08).
//
// Nothing here is assumed: a value the response did not carry stays zero, and
// the zero value of every field means "absent", so an incomplete response is
// never read as a match.
type RepoState struct {
	ID         int64  // GitHub's stable identifier; valid only when > 0
	Owner      string // owner login
	Name       string
	Visibility string // GitHub's value, e.g. "public", "private"
	IsFork     Flag
	IsArchived Flag
	Private    Flag // the "private" field; absent unless a response carried it
}

// Flag is a boolean that can be absent. The zero value is FlagAbsent.
type Flag int

const (
	FlagAbsent Flag = iota
	FlagFalse
	FlagTrue
)

// FlagOf is the Flag of a value that was present.
func FlagOf(v bool) Flag {
	if v {
		return FlagTrue
	}
	return FlagFalse
}

// Value returns the boolean and whether there is one. Any value other than
// FlagFalse and FlagTrue is absent.
func (f Flag) Value() (value, present bool) {
	switch f {
	case FlagFalse:
		return false, true
	case FlagTrue:
		return true, true
	default:
		return false, false
	}
}

func (f Flag) String() string {
	switch f {
	case FlagAbsent:
		return "FlagAbsent"
	case FlagFalse:
		return "FlagFalse"
	case FlagTrue:
		return "FlagTrue"
	default:
		return "Flag(" + strconv.Itoa(int(f)) + ")"
	}
}
