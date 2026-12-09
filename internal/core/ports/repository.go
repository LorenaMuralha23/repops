package ports

import "strconv"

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
