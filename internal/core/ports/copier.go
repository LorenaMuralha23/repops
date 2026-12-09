package ports

import (
	"context"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// LocalCopier is the local copy port (ADR-0002 item 2, ADR-0006). Its adapter
// arrives with the deletion command (#14).
//
// Both methods only report what they observed; they never probe the API, retry
// or delete a repository. The executor decides what every result means, and
// treats any value it does not know, the zero value included, as a failure.
type LocalCopier interface {
	// Copy clones the repository into folder, verifies the clone and renames it
	// to its final name. onTempFolder is called just before the temporary folder
	// is created, and for a leftover folder that already exists.
	Copy(ctx context.Context, access Secret, r model.RepoSnapshot, folder string,
		onTempFolder func(path string)) CopyResult
	// CheckReferences compares the remote branch and tag references with the
	// verified copy at copyPath (BR-17).
	CheckReferences(ctx context.Context, access Secret, r model.RepoSnapshot, copyPath string) RefResult
}

// CopyStatus is how a copy ended. The zero value is unknown, never success.
type CopyStatus int

const (
	// CopyVerified: cloned, verified and renamed. The only positive value.
	CopyVerified CopyStatus = iota + 1
	// CopyInterrupted: git was terminated by RepOps.
	CopyInterrupted
	// CopyUnauthorized: git got HTTP 401.
	CopyUnauthorized
	// CopyForbidden: git got HTTP 403.
	CopyForbidden
	// CopyNotFound: git reported "repository not found".
	CopyNotFound
	// CopyPreCheck: one of RepOps' own checks failed; see CopyResult.PreCheck.
	CopyPreCheck
	// CopyLocalError: local file system error, a failed rename included.
	CopyLocalError
	// CopyNetworkError: network error.
	CopyNetworkError
	// CopyMismatch: the clone does not match the remote.
	CopyMismatch
	// CopyUnclassified: any other git failure.
	CopyUnclassified
)

// PreCheck is which of RepOps' own checks failed (ADR-0006 item 6). The zero
// value is none.
type PreCheck int

const (
	// PreCheckPathTooLong: the temporary copy path is over the Windows limit.
	PreCheckPathTooLong PreCheck = iota + 1
	// PreCheckInvalidName: the repository name is not a valid folder name.
	PreCheckInvalidName
	// PreCheckTargetNotEmpty: the target folder exists and is not empty.
	PreCheckTargetNotEmpty
	// PreCheckTempExists: the temporary folder already exists.
	PreCheckTempExists
	// PreCheckOutsideDestination: the resolved path is not a direct child of
	// the destination folder.
	PreCheckOutsideDestination
)

// CopyResult is the result of a copy. The paths are raw: redact and sanitize
// them before display.
type CopyResult struct {
	Status CopyStatus
	// PreCheck is set only with CopyPreCheck.
	PreCheck PreCheck
	// Text is what git or the file system said, redacted and sanitized.
	Text text.SafeText
	// CopyPath is the absolute path of the verified copy; set only with
	// CopyVerified.
	CopyPath string
	// TempFolder is the temporary folder that remains on disk, if any. It is
	// not a copy.
	TempFolder string
}

// RefStatus is how a reference check ended. The zero value is unknown, never a
// match.
type RefStatus int

const (
	// RefsMatch: the remote references equal those of the copy. The only
	// positive value.
	RefsMatch RefStatus = iota + 1
	// RefsDiffer: the references differ.
	RefsDiffer
	// RefsInterrupted: git was terminated by RepOps.
	RefsInterrupted
	// RefsUnauthorized: git got HTTP 401.
	RefsUnauthorized
	// RefsForbidden: git got HTTP 403.
	RefsForbidden
	// RefsNotFound: git reported "repository not found".
	RefsNotFound
	// RefsLocalError: local file system error.
	RefsLocalError
	// RefsNetworkError: network error.
	RefsNetworkError
	// RefsUnclassified: any other git failure.
	RefsUnclassified
)

// RefResult is the result of a reference check.
type RefResult struct {
	Status RefStatus
	// Text is what git or the file system said, redacted and sanitized.
	Text text.SafeText
}
