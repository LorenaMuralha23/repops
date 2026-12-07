// Package selection is the UC-03 selection state: the listed repositories,
// the entries the user toggled on (by stable identifier), the name filter,
// the visible entries and the cursor, and the selected set it hands off
// (spec §4.9, S-2). The filter never changes the selection (FR-11, BR-02).
// It imports no terminal library (ADR-0002 items 1 and 2); the view lives in
// internal/cli.
package selection

import (
	"errors"
	"fmt"

	"github.com/LorenaMuralha23/repops/internal/core/model"
)

// ErrDuplicateID: two entries carry the same repository identifier. The
// listing already refuses such a list (UC-02 S-12); the selection refuses it
// too, because it identifies entries by ID only (ADR-0007).
var ErrDuplicateID = errors.New("selection: duplicate repository identifier")

// Selection is the state of one selection view. Every method acts on at most
// one entry; there is no select-all (FR-09, BR-02). It is not safe for
// concurrent use.
type Selection struct {
	entries  []model.RepoSnapshot // as listed, in display order (UC-02 S-8)
	selected map[int64]bool       // keyed by RepoSnapshot.ID; only true values are stored
	filter   string               // raw filter text, already free of dropped runes (S-5)
	visible  []int                // indexes into entries whose name matches filter, display order
	cursor   int                  // position in visible; meaningless when visible is empty
}

// Counts are the numbers the counter line shows (S-6, S-12).
type Counts struct {
	Selected int // selected entries, including those hidden by the filter
	Hidden   int // selected entries not visible under the filter
	Total    int // all entries
	Matches  int // visible entries
}

// New builds the selection over the listing, in the given (UC-02 S-8) order:
// nothing selected, empty filter, every entry visible, cursor on the first
// entry (spec §4.2). Entries are keyed by RepoSnapshot.ID; duplicate IDs are
// an error. The entries are copied.
func New(entries []model.RepoSnapshot) (*Selection, error) {
	seen := make(map[int64]bool, len(entries))
	for _, e := range entries {
		if seen[e.ID] {
			return nil, fmt.Errorf("%w: %d", ErrDuplicateID, e.ID)
		}
		seen[e.ID] = true
	}
	s := &Selection{
		entries:  append([]model.RepoSnapshot(nil), entries...),
		selected: make(map[int64]bool),
	}
	s.refilter()
	return s, nil
}

// Toggle selects or unselects the entry under the cursor, by ID. It does
// nothing when no entry is visible.
func (s *Selection) Toggle() {
	i, ok := s.cursorEntry()
	if !ok {
		return
	}
	id := s.entries[i].ID
	if s.selected[id] {
		delete(s.selected, id)
	} else {
		s.selected[id] = true
	}
}

// TypeFilter appends typed or pasted text to the filter by the S-5 rules:
// neutralized, non-printable and invalid characters are dropped, and the
// filter holds at most MaxFilterLen code points. When the filter changes,
// the visible entries are recomputed and the cursor moves to the first one
// (S-3). The selection is never changed.
func (s *Selection) TypeFilter(input string) {
	s.setFilter(appendFilter(s.filter, input))
}

// Backspace removes the filter's last code point.
func (s *Selection) Backspace() { s.setFilter(dropLastRune(s.filter)) }

// ClearFilter empties the filter.
func (s *Selection) ClearFilter() { s.setFilter("") }

// Move moves the cursor by delta visible entries (negative: up), stopping at
// the first and last visible entry (no wrap-around, S-3).
func (s *Selection) Move(delta int) {
	if len(s.visible) == 0 {
		return
	}
	// Compared before adding, so no delta can overflow.
	last := len(s.visible) - 1
	switch {
	case delta <= -s.cursor:
		s.cursor = 0
	case delta >= last-s.cursor:
		s.cursor = last
	default:
		s.cursor += delta
	}
}

// Home moves the cursor to the first visible entry.
func (s *Selection) Home() { s.cursor = 0 }

// End moves the cursor to the last visible entry.
func (s *Selection) End() {
	if len(s.visible) > 0 {
		s.cursor = len(s.visible) - 1
	}
}

// Counts returns the counter values (S-6, S-12).
func (s *Selection) Counts() Counts {
	c := Counts{Selected: len(s.selected), Total: len(s.entries), Matches: len(s.visible)}
	visibleSelected := 0
	for _, i := range s.visible {
		if s.selected[s.entries[i].ID] {
			visibleSelected++
		}
	}
	c.Hidden = c.Selected - visibleSelected
	return c
}

// Visible returns the indexes (into the listed entries) of the visible
// entries, in display order. The slice is a copy.
func (s *Selection) Visible() []int { return append([]int(nil), s.visible...) }

// Cursor returns the cursor's position in Visible, or -1 when no entry is
// visible.
func (s *Selection) Cursor() int {
	if len(s.visible) == 0 {
		return -1
	}
	return s.cursor
}

// Entry returns the listed entry at index i (an index from Visible), as raw
// GitHub text: sanitize before display (NFR-08).
func (s *Selection) Entry(i int) model.RepoSnapshot { return s.entries[i] }

// IsSelected reports whether the listed entry at index i is selected.
func (s *Selection) IsSelected(i int) bool { return s.selected[s.entries[i].ID] }

// Filter returns the filter text. It holds no neutralized character, but is
// displayed sanitized (spec §4.4).
func (s *Selection) Filter() string { return s.filter }

// Continue returns the selected set and true when at least one entry is
// selected, and false otherwise (FR-13: the view stays open). It never
// changes the state.
func (s *Selection) Continue() (Set, bool) {
	if len(s.selected) == 0 {
		return Set{}, false
	}
	items := make([]model.RepoSnapshot, 0, len(s.selected))
	for _, e := range s.entries { // display order, hidden entries included (FR-11)
		if s.selected[e.ID] {
			items = append(items, e)
		}
	}
	return Set{items: items}, true
}

func (s *Selection) cursorEntry() (int, bool) {
	if len(s.visible) == 0 {
		return 0, false
	}
	return s.visible[s.cursor], true
}

// setFilter applies a filter edit; an edit that leaves the text unchanged
// (all input dropped, cap reached, nothing to remove) keeps the cursor.
func (s *Selection) setFilter(f string) {
	if f == s.filter {
		return
	}
	s.filter = f
	s.refilter()
}

// refilter recomputes the visible entries and puts the cursor on the first.
func (s *Selection) refilter() {
	s.visible = s.visible[:0]
	for i, e := range s.entries {
		if matches(e.Name, s.filter) {
			s.visible = append(s.visible, i)
		}
	}
	s.cursor = 0
}

// Set is the selected set UC-03 hands off (spec §4.9, S-2): at least one
// item, unique IDs, in display order, hidden-but-selected entries included,
// every value raw as listed. Its field is unexported: only Continue builds a
// non-empty Set (like ConfirmedSet, ADR-0002 item 3). The zero value is
// empty and is never handed off.
type Set struct{ items []model.RepoSnapshot }

// Items returns a copy of the items, in display order.
func (s Set) Items() []model.RepoSnapshot { return append([]model.RepoSnapshot(nil), s.items...) }

// Len returns the number of items.
func (s Set) Len() int { return len(s.items) }
