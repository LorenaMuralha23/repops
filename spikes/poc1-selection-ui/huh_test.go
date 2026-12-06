package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

// Tests for the huh MultiSelect variant. Tests named TestHuh_Gap_* assert the
// ACTUAL library behaviour where it does not meet an exit criterion, so the
// gap is recorded as evidence rather than hidden. They pass when the gap is
// present.

func startHuh(t *testing.T, opt huhOptions) *teatest.TestModel {
	return start(t, newHuhModel(Fixtures(nRepos), opt), 100, 30)
}

func typeText(tm *teatest.TestModel, s string) {
	for _, c := range s {
		tm.Send(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
}

func counterIs(want string) func(snapshot) bool {
	return func(s snapshot) bool { return strings.Contains(s.View, want) }
}

var huhCfg = huhOptions{DisableSelectAll: true}

// FR-09 (with workaround): no preselection, toggle +-1.
func TestHuh_FR09_NoPreselectionToggle(t *testing.T) {
	tm := startHuh(t, huhCfg)
	s := eventually(t, tm, "counter 0", counterIs("Selected: 0 of 200"))
	requireIDs(t, s.SelectedIDs)
	send(tm, keySpace)
	eventually(t, tm, "counter 1", counterIs("Selected: 1 of 200"))
	send(tm, keyDown, keySpace)
	eventually(t, tm, "counter 2", counterIs("Selected: 2 of 200"))
	send(tm, keySpace)
	s = eventually(t, tm, "counter back to 1", counterIs("Selected: 1 of 200"))
	requireIDs(t, s.SelectedIDs, 1)
}

// FR-09 gap: huh's default keymap has Ctrl+A select-all when no limit is set.
func TestHuh_Gap_FR09_SelectAllByDefault(t *testing.T) {
	tm := startHuh(t, huhOptions{DisableSelectAll: false})
	send(tm, keyCtrlA)
	s := eventually(t, tm, "ctrl+a selects all 200", counterIs("Selected: 200 of 200"))
	if len(s.SelectedIDs) != nRepos {
		t.Fatalf("got %d selected", len(s.SelectedIDs))
	}
	t.Log("GAP: default huh MultiSelect selects all with Ctrl+A (violates FR-09); workaround Limit(len) required")
}

// FR-09 workaround check: with Limit(len) Ctrl+A does nothing.
func TestHuh_FR09_SelectAllDisabledByLimit(t *testing.T) {
	tm := startHuh(t, huhCfg)
	eventually(t, tm, "ready", counterIs("Selected: 0 of 200"))
	send(tm, keyCtrlA)
	s := eventually(t, tm, "still 0", counterIs("Selected: 0 of 200"))
	requireIDs(t, s.SelectedIDs)
}

// FR-10: substring, case-insensitive.
func TestHuh_FR10_SubstringCaseInsensitive(t *testing.T) {
	tm := startHuh(t, huhCfg)
	typeText(tm, "/CaLc")
	s := eventually(t, tm, "filtered list", func(s snapshot) bool {
		return strings.Contains(s.View, "my-calc") && !strings.Contains(s.View, "clock")
	})
	for _, want := range []string{"Calculator", "my-calc", "CALC-legacy"} {
		if !strings.Contains(s.View, want) {
			t.Errorf("%q not shown", want)
		}
	}
	if strings.Contains(s.View, "api-project") {
		t.Error("non-matching entries shown")
	}
}

// FR-10 gap: no "no repositories match" message (the list is just empty).
func TestHuh_Gap_FR10_NoMatchMessageMissing(t *testing.T) {
	tm := startHuh(t, huhCfg)
	send(tm, keySpace)
	eventually(t, tm, "counter 1", counterIs("Selected: 1 of 200"))
	typeText(tm, "/zzz")
	s := eventually(t, tm, "list emptied", func(s snapshot) bool {
		return !strings.Contains(s.View, "Calculator") && strings.Contains(s.View, "zzz")
	})
	if !strings.Contains(s.View, "Selected: 1 of 200") {
		t.Errorf("counter changed or hidden:\n%s", s.View)
	}
	if strings.Contains(strings.ToLower(s.View), "no repositories match") || strings.Contains(strings.ToLower(s.View), "no match") {
		t.Fatalf("huh now shows a no-match message; gap closed, re-evaluate:\n%s", s.View)
	}
	t.Log("GAP: huh MultiSelect shows an empty list with no message (FR-10 requires 'no repositories match'); no public hook to add one")
}

// FR-11: selections persist across filter changes (Enter/Esc leave filter mode).
func TestHuh_FR11_SelectionPersistsAcrossFilter(t *testing.T) {
	tm := startHuh(t, huhCfg)
	send(tm, keySpace) // Calculator
	eventually(t, tm, "counter 1", counterIs("Selected: 1 of 200"))
	typeText(tm, "/clock")
	send(tm, keyEnter, keySpace) // leave filter mode, toggle clock
	s := eventually(t, tm, "counter 2", counterIs("Selected: 2 of 200"))
	requireIDs(t, s.SelectedIDs, 1, 3)
	send(tm, keyEsc) // clear filter
	s = eventually(t, tm, "filter cleared", func(s snapshot) bool { return strings.Contains(s.View, "Calculator") })
	requireIDs(t, s.SelectedIDs, 1, 3)
}

// UX finding: Space cannot toggle while the filter input is focused; it is
// typed into the filter instead.
func TestHuh_Gap_ToggleBlockedWhileFiltering(t *testing.T) {
	tm := startHuh(t, huhCfg)
	typeText(tm, "/calc")
	send(tm, keySpace)
	s := eventually(t, tm, "space went into filter", func(s snapshot) bool { return !strings.Contains(s.View, "my-calc") })
	requireIDs(t, s.SelectedIDs)
	t.Log("FINDING: in huh, Space while filtering appends a space to the filter (list empties); user must press Enter/Esc before toggling")
}

// FR-12: counter visible while filtering (description stays visible).
func TestHuh_FR12_CounterVisibleWhileFiltering(t *testing.T) {
	tm := startHuh(t, huhCfg)
	send(tm, keySpace)
	typeText(tm, "/ca")
	eventually(t, tm, "counter while filtering", func(s snapshot) bool {
		return strings.Contains(s.View, "Selected: 1 of 200") && strings.Contains(plain(s.View), "/ca")
	})
}

// FR-13 gap: huh runs Validate on Focus and on every toggle (updateValue), so
// the empty-selection error is already shown on the first frame, before the
// user tries to continue, and it hides the key help while shown.
func TestHuh_Gap_FR13_ErrorShownBeforeContinue(t *testing.T) {
	tm := startHuh(t, huhCfg)
	s := eventually(t, tm, "error on first frame", counterIs(msgEmptySelection))
	if strings.Contains(s.View, "toggle") {
		t.Fatalf("expected key help to be hidden while the error shows:\n%s", s.View)
	}
	t.Log("GAP: huh shows the empty-selection error on the first frame (no continue attempt yet) and hides key help while it is shown")
}

// FR-13: Validate blocks an empty submit.
func TestHuh_FR13_EmptySelectionBlocked(t *testing.T) {
	m := newHuhModel(Fixtures(nRepos), huhCfg)
	tm := start(t, m, 100, 30)
	eventually(t, tm, "ready", counterIs("Selected: 0 of 200"))
	send(tm, keyDown) // any key clears the eager error (m.err = nil)
	eventually(t, tm, "eager error cleared", func(s snapshot) bool { return !strings.Contains(s.View, msgEmptySelection) })
	send(tm, keyEnter)
	s := eventually(t, tm, "error shown", counterIs(msgEmptySelection))
	if s.Outcome != OutcomePending {
		t.Fatalf("outcome %v, want pending", s.Outcome)
	}
	send(tm, keySpace, keyEnter)
	fm, _ := finish(t, tm)
	if got := fm.(*huhModel); got.outcome != OutcomeConfirmed {
		t.Fatalf("outcome %v, want confirmed", got.outcome)
	} else {
		requireIDs(t, got.SelectedIDs(), 2) // cursor moved down to my-calc
	}
}

// FR-14: Ctrl+C aborts.
func TestHuh_FR14_Cancel(t *testing.T) {
	m := newHuhModel(Fixtures(nRepos), huhCfg)
	tm := start(t, m, 100, 30)
	send(tm, keySpace, keyCtrlC)
	fm, _ := finish(t, tm)
	if fm.(*huhModel).outcome != OutcomeCancelled {
		t.Fatal("ctrl+c did not cancel")
	}
}

// NFR-08: hostile names inert once sanitized before building options.
func TestHuh_NFR08_HostileTextInert(t *testing.T) {
	m := newHuhModel(Fixtures(nRepos), huhCfg)
	tm := start(t, m, 220, 60)
	s := eventually(t, tm, "rendered", counterIs("Selected: 0 of 200"))
	requireNoHostileBytes(t, "view", []byte(s.View))
	for _, r := range fixedRepos {
		name := string(Sanitize(r.Name))
		if n := linesContaining(s.View, name); n != 1 {
			t.Errorf("repo %q appears on %d lines, want 1", name, n)
		}
	}
	send(tm, keyCtrlC)
	_, out := finish(t, tm)
	requireNoHostileBytes(t, "terminal output stream", out)
}

// Risk: huh matches toggles by Option.Key (display text), so two repositories
// with the same displayed name toggle together.
func TestHuh_Gap_DuplicateKeysToggleTogether(t *testing.T) {
	repos := []Repo{{ID: 1, Name: "same"}, {ID: 2, Name: "same"}, {ID: 3, Name: "other"}}
	tm := start(t, newHuhModel(repos, huhCfg), 100, 30)
	eventually(t, tm, "ready", counterIs("Selected: 0 of 3"))
	send(tm, keySpace)
	s := eventually(t, tm, "both toggled", counterIs("Selected: 2 of 3"))
	requireIDs(t, s.SelectedIDs, 1, 2)
	t.Log("FINDING: huh toggles every option sharing the same Key; display names must be unique (e.g. owner/name)")
}
