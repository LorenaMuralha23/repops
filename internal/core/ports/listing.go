package ports

import (
	"strconv"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// ListPageSize is the number of repositories requested per listing page
// (D-049: 50 keeps a page well under GitHub's 10 s GraphQL limit, M-2). The
// S-13 loop bound in the core uses the same value.
const ListPageSize = 50

// RepoPage is one page of the owned-repository listing (UC-02 §4.1), as
// GitHub reported it. The adapter has validated its shape; the pagination
// checks (S-4, S-12, S-13) belong to the caller.
type RepoPage struct {
	// TotalCount is the total GitHub reports for the whole listing; always
	// >= 0. Used only as the S-13 safety bound (D-046).
	TotalCount int
	// HasNextPage: GitHub announces another page.
	HasNextPage bool
	// EndCursor is GitHub's opaque cursor (untrusted, at most 1,024 bytes,
	// plan A-7). It is only sent back as a GraphQL variable (S-15), never
	// displayed or logged. "" when GitHub sent none.
	EndCursor string
	// Repos holds at most ListPageSize entries (plan A-7).
	Repos []RepoEntry
}

// RepoEntry is one repository of a listing page. Every string is GitHub's
// raw text: sanitize it before display (NFR-08).
type RepoEntry struct {
	ID          int64  // databaseId: GitHub's stable identifier; always > 0
	Name        string // never empty
	Owner       string // owner login; never empty
	Visibility  string // GitHub's enum value, e.g. "PUBLIC", "PRIVATE"
	Description string // "" when GitHub reports none
	PushedAt    time.Time
	IsFork      bool
	IsArchived  bool
	// HasDefaultBranch is false for an empty repository; RootEntries is
	// then nil. When true, RootEntries is the complete root tree of the
	// default branch (possibly empty, QA-L19); a root GitHub could not
	// return fails the page instead (plan A-1).
	HasDefaultBranch bool
	RootEntries      []TreeEntry
}

// EntryKind is the kind of a root tree entry (spec §3, S-6).
type EntryKind int

const (
	// EntryFile: a blob, i.e. a regular file, an executable or a symbolic
	// link (git modes 100644, 100755, 120000).
	EntryFile EntryKind = iota + 1
	// EntryDir: a tree (mode 040000).
	EntryDir
	// EntrySubmodule: a commit (mode 160000).
	EntrySubmodule
	// EntryOther: any type GitHub may add later; never a file.
	EntryOther
)

func (k EntryKind) String() string {
	switch k {
	case EntryFile:
		return "EntryFile"
	case EntryDir:
		return "EntryDir"
	case EntrySubmodule:
		return "EntrySubmodule"
	case EntryOther:
		return "EntryOther"
	default:
		return "EntryKind(" + strconv.Itoa(int(k)) + ")"
	}
}

// TreeEntry is one root entry. Name is raw and is compared, never shown.
type TreeEntry struct {
	Name string
	Kind EntryKind
}

// ForbiddenError: a 403 that is not a rate limit (UC-02 spec §4.5 row 4; also
// returned by RepositoryGateway). The caller classifies it with the ADR-0005
// item 4a probe; SSO means the response carried an X-GitHub-SSO header, which
// needs no probe.
type ForbiddenError struct {
	Step Step
	SSO  bool
	// Detail is GitHub's message, redacted and sanitized; may be empty.
	Detail text.SafeText
}

func (e *ForbiddenError) Error() string {
	msg := "GitHub refused the " + e.Step.String() + " (HTTP 403)"
	if e.SSO {
		msg += "; single sign-on authorization required"
	}
	if !e.Detail.IsEmpty() {
		msg += ": " + e.Detail.String()
	}
	return msg
}
