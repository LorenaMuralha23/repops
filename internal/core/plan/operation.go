// Package plan holds what a bulk operation will do before it does it: the
// operation, the BR-13 eligibility, the preview, the confirmation answer
// (BR-04) and the confirmed set (ADR-0002 items 1 and 3). It prompts for
// nothing, reads no input and makes no request.
package plan

import "strconv"

// Kind is what an operation does. The zero value is unset and never means a
// deletion (UC-06 S-1).
type Kind int

const (
	// KindUnset: no operation was stated.
	KindUnset Kind = iota
	// KindChangeVisibility: change visibility to Operation.Target.
	KindChangeVisibility
	// KindDelete: delete completely.
	KindDelete
	// KindDeleteWithCopy: delete after a verified local copy in
	// Operation.Folder.
	KindDeleteWithCopy
)

func (k Kind) String() string {
	switch k {
	case KindUnset:
		return "unset"
	case KindChangeVisibility:
		return "change visibility"
	case KindDelete:
		return "delete"
	case KindDeleteWithCopy:
		return "delete with local copy"
	default:
		return "Kind(" + strconv.Itoa(int(k)) + ")"
	}
}

// Visibility is the target of a visibility change. The zero value is no
// target.
type Visibility int

const (
	Public Visibility = iota + 1
	Private
)

// String gives GitHub's lower-case word, or "Visibility(n)".
func (v Visibility) String() string {
	switch v {
	case Public:
		return "public"
	case Private:
		return "private"
	default:
		return "Visibility(" + strconv.Itoa(int(v)) + ")"
	}
}

// Operation is the one operation of a batch, with its target visibility or
// destination folder. It is immutable and comparable: two operations are equal
// only if kind, target and folder all are. The zero value is unset.
type Operation struct {
	kind   Kind
	target Visibility
	folder string
}

// ChangeVisibility is the visibility change to target. Any other value than
// Public and Private gives the unset operation.
func ChangeVisibility(target Visibility) Operation {
	if target != Public && target != Private {
		return Operation{}
	}
	return Operation{kind: KindChangeVisibility, target: target}
}

// Delete is the deletion without a local copy.
func Delete() Operation { return Operation{kind: KindDelete} }

// DeleteWithCopy is the deletion after a verified local copy in folder. An
// empty folder gives the unset operation, never a deletion without copy. The
// folder is validated by the caller (BR-09), not here.
func DeleteWithCopy(folder string) Operation {
	if folder == "" {
		return Operation{}
	}
	return Operation{kind: KindDeleteWithCopy, folder: folder}
}

// Kind returns what the operation does.
func (o Operation) Kind() Kind { return o.kind }

// Target returns the target visibility; zero unless the kind is
// KindChangeVisibility.
func (o Operation) Target() Visibility { return o.target }

// Folder returns the destination folder, raw; "" unless the kind is
// KindDeleteWithCopy.
func (o Operation) Folder() string { return o.folder }
