// Package status holds the per-repository outcomes (BR-14) and the exit-status
// classifier (NFR-05, ADR-0008 items 1 and 2). The codes themselves belong to
// internal/cli.
package status

import "strconv"

// Outcome is the final result of one repository (BR-14). The zero value is no
// outcome: like any value not listed here, it never counts as success.
type Outcome int

const (
	// Succeeded: the change is confirmed.
	Succeeded Outcome = iota + 1
	// Skipped: not eligible (BR-13).
	Skipped
	// Failed: started and not done.
	Failed
	// NotExecuted: the batch ended before the repository started.
	NotExecuted
	// Unknown: the result could not be confirmed; verify on GitHub.
	Unknown
)

func (o Outcome) String() string {
	switch o {
	case Succeeded:
		return "succeeded"
	case Skipped:
		return "skipped"
	case Failed:
		return "failed"
	case NotExecuted:
		return "not executed"
	case Unknown:
		return "unknown"
	default:
		return "Outcome(" + strconv.Itoa(int(o)) + ")"
	}
}

// Class is the exit class of a run (NFR-05). The zero value is no class.
type Class int

const (
	// ClassSuccess: every outcome succeeded or was skipped, or nothing to do.
	ClassSuccess Class = iota + 1
	// ClassFailure: nothing succeeded and something was left undone.
	ClassFailure
	// ClassPartial: something succeeded and something was left undone.
	ClassPartial
)

func (c Class) String() string {
	switch c {
	case ClassSuccess:
		return "success"
	case ClassFailure:
		return "failure"
	case ClassPartial:
		return "partial failure"
	default:
		return "Class(" + strconv.Itoa(int(c)) + ")"
	}
}

// Classify gives the exit class of the outcomes of a run. internalError is a
// crash or a refused execution: the class is then never ClassSuccess, whatever
// the outcomes (UC-06 §5). An interrupt needs no input of its own: it is
// classified by what it left undone (D-054).
//
// Only Succeeded and Skipped are done; every other value, including the zero
// value and values this version does not know, is undone.
func Classify(outcomes []Outcome, internalError bool) Class {
	succeeded, undone := false, internalError
	for _, o := range outcomes {
		switch o {
		case Succeeded:
			succeeded = true
		case Skipped:
		default:
			undone = true
		}
	}
	switch {
	case !undone:
		return ClassSuccess
	case succeeded:
		return ClassPartial
	default:
		return ClassFailure
	}
}
