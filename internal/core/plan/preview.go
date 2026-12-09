package plan

import (
	"slices"
	"strconv"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/model"
)

// Item is one selected repository: eligible, or skipped with its BR-13 reason.
type Item struct {
	// Repo is the snapshot as listed; its strings are raw GitHub text.
	Repo model.RepoSnapshot
	Skip SkipReason
}

// Eligible reports whether the operation would act on the repository.
func (i Item) Eligible() bool { return i.Skip == NotSkipped }

// Preview is the operation and every selected repository, in display order,
// partitioned by BR-13. It is immutable.
type Preview struct {
	op    Operation
	items []Item
}

// NewPreview builds the preview of op over the selected repositories, which
// are copied. Identifiers are not checked here: the execution refuses a
// duplicate or missing one (UC-06 S-1).
func NewPreview(op Operation, selected []model.RepoSnapshot) Preview {
	items := make([]Item, len(selected))
	for i, r := range selected {
		items[i] = Item{Repo: r, Skip: Skip(op, r.Visibility, r.IsFork, r.IsArchived)}
	}
	return Preview{op: op, items: items}
}

// Operation returns the previewed operation.
func (p Preview) Operation() Operation { return p.op }

// Items returns a copy of the items, in display order.
func (p Preview) Items() []Item { return slices.Clone(p.items) }

// EligibleCount returns the number of eligible repositories.
func (p Preview) EligibleCount() int {
	n := 0
	for _, i := range p.items {
		if i.Eligible() {
			n++
		}
	}
	return n
}

// HasEligible reports whether there is anything to confirm. When false the
// caller asks for no confirmation and runs nothing (FR-39, BR-21).
func (p Preview) HasEligible() bool { return p.EligibleCount() > 0 }

// Confirmed is the operation and the confirmed set: every selected repository
// in display order, each eligible or skipped (ADR-0002 item 3, BR-17). It is
// immutable, and Preview.Confirm is its only constructor. The zero value holds
// an unset operation and no repository, and is never executed.
type Confirmed struct {
	op    Operation
	items []Item
}

// Confirm checks the line the user typed against BR-04 and, if it is accepted,
// returns the confirmed set. answer must be what the user typed, never a value
// computed by the caller; one trailing line ending (LF or CRLF) is removed.
//
// A deletion or a change to public needs the number of eligible repositories
// in decimal digits, surrounding white space ignored. A change to private
// needs "y" or "yes" in any ASCII casing and nothing else. Everything else,
// an unset operation and a preview with nothing eligible give false.
func (p Preview) Confirm(answer string) (Confirmed, bool) {
	eligible := p.EligibleCount()
	if eligible == 0 {
		return Confirmed{}, false
	}
	if line, ok := strings.CutSuffix(answer, "\n"); ok {
		answer = strings.TrimSuffix(line, "\r")
	}
	// Each accepting case is listed: an operation this function does not know
	// is refused.
	var accepted bool
	switch {
	case p.op.Kind() == KindDelete, p.op.Kind() == KindDeleteWithCopy,
		p.op.Kind() == KindChangeVisibility && p.op.Target() == Public:
		// Compared as text, so "+3", "03" and "3.0" are not the number.
		accepted = strings.TrimSpace(answer) == strconv.Itoa(eligible)
	case p.op.Kind() == KindChangeVisibility && p.op.Target() == Private:
		accepted = isYes(answer)
	}
	if !accepted {
		return Confirmed{}, false
	}
	return Confirmed{op: p.op, items: slices.Clone(p.items)}, true
}

// isYes matches "y" and "yes" ignoring ASCII case only: Unicode case folding
// would also accept look-alikes such as the long s (U+017F) in place of "s".
func isYes(s string) bool {
	s = strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
	return s == "y" || s == "yes"
}

// Operation returns the confirmed operation.
func (c Confirmed) Operation() Operation { return c.op }

// Items returns a copy of the items, in display order.
func (c Confirmed) Items() []Item { return slices.Clone(c.items) }
