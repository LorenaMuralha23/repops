package ports

import (
	"context"
	"errors"
	"fmt"
)

// GitCheck reports whether the system git can be used for a local copy
// (ADR-0006 item 1: git 2.32 or later). It is a separate one-method interface
// from LocalCopier on purpose (UC-05 plan D-3): the UC-06 port does not change,
// and the command layer never runs git itself. The copier adapter implements
// both, and one value serves both dependencies.
type GitCheck interface {
	// CheckGit resolves git and checks its version once per run. It returns
	// ErrGitMissing when no usable git is found, *GitTooOldError when the
	// version is below the minimum, and ctx.Err() unwrapped when the context
	// was done while it ran (the caller checks the context before it maps any
	// other error, so an interrupt is never reported as "git missing"). Any
	// other error means git could not be run. The result of an interrupted
	// check is not remembered.
	CheckGit(ctx context.Context) error
}

// ErrGitMissing means no usable git was found (not on the search path, not an
// absolute path, or not an executable of the expected kind), or that
// "git --version" could not be run.
var ErrGitMissing = errors.New("git is missing or cannot be run")

// MinGitMajor and MinGitMinor are the minimum git version (ADR-0006 item 1).
const (
	MinGitMajor = 2
	MinGitMinor = 32
)

// GitTooOldError means git runs but is older than the minimum.
type GitTooOldError struct {
	// Found is the version as parsed from "git --version", for example "2.31".
	Found string
}

func (e *GitTooOldError) Error() string {
	return fmt.Sprintf("git %s is older than the minimum %d.%d", e.Found, MinGitMajor, MinGitMinor)
}
