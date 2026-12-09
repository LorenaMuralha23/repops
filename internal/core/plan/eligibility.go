package plan

import (
	"strconv"
	"strings"
)

// SkipReason is why BR-13 skips a repository. The zero value, NotSkipped,
// means the repository is eligible.
type SkipReason int

const (
	NotSkipped SkipReason = iota
	SkipAlreadyPublic
	SkipAlreadyPrivate
	SkipFork
	SkipArchived
)

// String gives the reason text of UC-06 §4.11; "" for NotSkipped.
func (r SkipReason) String() string {
	switch r {
	case NotSkipped:
		return ""
	case SkipAlreadyPublic:
		return "already public"
	case SkipAlreadyPrivate:
		return "already private"
	case SkipFork:
		return "fork: visibility cannot be changed"
	case SkipArchived:
		return "archived"
	default:
		return "SkipReason(" + strconv.Itoa(int(r)) + ")"
	}
}

// Skip applies BR-13 to the values of one repository, from the listing or from
// a revalidation read. Only a visibility change skips: forks and archived
// repositories can still be deleted. Exactly one reason is given, with the
// precedence already in the target, then fork, then archived. visibility is
// GitHub's value in either casing.
func Skip(op Operation, visibility string, isFork, isArchived bool) SkipReason {
	if op.Kind() != KindChangeVisibility {
		return NotSkipped
	}
	switch {
	case strings.EqualFold(visibility, op.Target().String()):
		if op.Target() == Public {
			return SkipAlreadyPublic
		}
		return SkipAlreadyPrivate
	case isFork:
		return SkipFork
	case isArchived:
		return SkipArchived
	default:
		return NotSkipped
	}
}
