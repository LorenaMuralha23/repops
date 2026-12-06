package main

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func startCustom(t *testing.T, w, h int) (*customModel, func() snapshot, func(...tea.Msg)) {
	m := newCustomModel(Fixtures(nRepos))
	tm := start(t, m, w, h)
	return m, func() snapshot { return probe(t, tm) }, func(ms ...tea.Msg) { send(tm, ms...) }
}

// FR-09: nothing preselected, each toggle changes the count by exactly 1,
// no select-all.
func TestCustom_FR09_NoPreselectionToggleNoSelectAll(t *testing.T) {
	_, snap, send := startCustom(t, 100, 30)
	s := snap()
	requireIDs(t, s.SelectedIDs)
	if !contains(s.View, "Selected: 0 of 200") {
		t.Fatalf("initial counter missing:\n%s", s.View)
	}
	send(keySpace)
	if s = snap(); !contains(s.View, "Selected: 1 of 200") {
		t.Fatalf("after 1 toggle:\n%s", s.View)
	}
	send(keyDown, keySpace)
	if s = snap(); !contains(s.View, "Selected: 2 of 200") {
		t.Fatalf("after 2 toggles:\n%s", s.View)
	}
	send(keySpace) // untoggle second
	if s = snap(); !contains(s.View, "Selected: 1 of 200") {
		t.Fatalf("after untoggle:\n%s", s.View)
	}
	send(keyCtrlA)
	s = snap()
	requireIDs(t, s.SelectedIDs, 1)
}

// FR-10: case-insensitive substring match on the name.
func TestCustom_FR10_SubstringCaseInsensitive(t *testing.T) {
	for _, q := range []string{"calc", "CaLc"} {
		t.Run(q, func(t *testing.T) {
			_, snap, send := startCustom(t, 100, 30)
			for _, c := range q {
				send(tea.KeyPressMsg{Code: c, Text: string(c)})
			}
			v := snap().View
			for _, want := range []string{"Calculator", "my-calc", "CALC-legacy"} {
				if !contains(v, want) {
					t.Errorf("filter %q: %q not shown", q, want)
				}
			}
			for _, hide := range []string{"clock", "api-project"} {
				if contains(v, hide) {
					t.Errorf("filter %q: %q should be hidden", q, hide)
				}
			}
		})
	}
}

// FR-10: filter matches the name only, not the description.
func TestCustom_FR10_NameOnly(t *testing.T) {
	_, snap, send := startCustom(t, 100, 30)
	for _, c := range "time" { // "Shows the time" is clock's description
		send(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	if v := snap().View; contains(v, "clock") || !contains(v, msgNoMatch) {
		t.Fatalf("description must not match:\n%s", v)
	}
}

// FR-10: "zzz" shows the message; selection and counter unchanged.
func TestCustom_FR10_NoMatchMessage(t *testing.T) {
	_, snap, send := startCustom(t, 100, 30)
	send(keySpace)
	for _, c := range "zzz" {
		send(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	send(keySpace, keyDown, keySpace) // must be no-ops with no matches
	s := snap()
	if !contains(s.View, msgNoMatch) || !contains(s.View, "Selected: 1 of 200") {
		t.Fatalf("no-match view wrong:\n%s", s.View)
	}
	requireIDs(t, s.SelectedIDs, 1)
}

// FR-11: selections persist when the filter changes or is cleared.
func TestCustom_FR11_SelectionPersistsAcrossFilter(t *testing.T) {
	_, snap, send := startCustom(t, 100, 30)
	send(keySpace) // Calculator (ID 1)
	for _, c := range "clock" {
		send(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	send(keySpace) // clock (ID 3)
	s := snap()
	if contains(s.View, "Calculator") {
		t.Fatalf("Calculator should be hidden by filter:\n%s", s.View)
	}
	requireIDs(t, s.SelectedIDs, 1, 3)
	send(keyBack, keyBack, keyBack, keyBack, keyBack) // filter emptied by editing
	requireIDs(t, snap().SelectedIDs, 1, 3)
	for _, c := range "zzz" {
		send(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	send(keyCtrlU) // cleared at once
	s = snap()
	requireIDs(t, s.SelectedIDs, 1, 3)
	if !contains(s.View, "Selected: 2 of 200") || !contains(s.View, "[x] Calculator") || !contains(s.View, "[x] clock") {
		t.Fatalf("after clearing filter:\n%s", s.View)
	}
}

// FR-12: the counter is visible in every state, including tiny terminals,
// scrolling to the end of 200 entries, filtering and no-match.
func TestCustom_FR12_CounterAlwaysVisible(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {40, 8}, {200, 60}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			_, snap, send := startCustom(t, size[0], size[1])
			check := func(stage string) {
				v := snap().View
				if !contains(v, "Selected: ") {
					t.Fatalf("%s: counter missing:\n%s", stage, v)
				}
				if got := strings.Count(v, "\n") + 1; got != size[1] {
					t.Fatalf("%s: view has %d lines, terminal has %d", stage, got, size[1])
				}
			}
			check("initial")
			for range nRepos - 1 {
				send(keyDown)
			}
			send(keySpace)
			check("scrolled to end")
			if v := snap().View; !contains(v, "bot-project-199") {
				t.Fatalf("last repository not reachable:\n%s", v)
			}
			send(tea.KeyPressMsg{Code: 'z', Text: "z"}, tea.KeyPressMsg{Code: 'z', Text: "z"})
			check("no match")
		})
	}
}

// FR-13: continuing with nothing selected shows a message and stays.
func TestCustom_FR13_EmptySelectionBlocked(t *testing.T) {
	m := newCustomModel(Fixtures(nRepos))
	tm := start(t, m, 100, 30)
	send(tm, keyEnter)
	s := probe(t, tm)
	if s.Outcome != OutcomePending || !contains(s.View, msgEmptySelection) {
		t.Fatalf("empty Enter must be blocked: outcome=%v\n%s", s.Outcome, s.View)
	}
	send(tm, keySpace)
	if contains(probe(t, tm).View, msgEmptySelection) {
		t.Fatal("message should clear after a selection")
	}
	send(tm, keyEnter)
	fm, _ := finish(t, tm)
	got := fm.(*customModel)
	if got.outcome != OutcomeConfirmed {
		t.Fatalf("outcome = %v, want confirmed", got.outcome)
	}
	requireIDs(t, got.SelectedIDs(), 1)
}

// FR-14: Ctrl+C cancels at any time; Esc clears a filter first, then cancels.
func TestCustom_FR14_Cancel(t *testing.T) {
	t.Run("ctrl+c with selection and filter", func(t *testing.T) {
		m := newCustomModel(Fixtures(nRepos))
		tm := start(t, m, 100, 30)
		send(tm, keySpace, tea.KeyPressMsg{Code: 'c', Text: "c"}, keyCtrlC)
		fm, _ := finish(t, tm)
		if fm.(*customModel).outcome != OutcomeCancelled {
			t.Fatal("ctrl+c did not cancel")
		}
	})
	t.Run("esc clears filter then cancels", func(t *testing.T) {
		m := newCustomModel(Fixtures(nRepos))
		tm := start(t, m, 100, 30)
		send(tm, tea.KeyPressMsg{Code: 'z', Text: "z"}, keyEsc)
		s := probe(t, tm)
		if s.Outcome != OutcomePending || contains(s.View, msgNoMatch) {
			t.Fatalf("first esc should only clear the filter:\n%s", s.View)
		}
		send(tm, keyEsc)
		fm, _ := finish(t, tm)
		if fm.(*customModel).outcome != OutcomeCancelled {
			t.Fatal("second esc did not cancel")
		}
	})
}

// NFR-08: hostile names/descriptions render inert, one line per repository,
// both in the model view and in the raw byte stream sent to the terminal.
func TestCustom_NFR08_HostileTextInert(t *testing.T) {
	m := newCustomModel(Fixtures(nRepos))
	tm := start(t, m, 220, 60)
	s := probe(t, tm)
	requireNoHostileBytes(t, "view", []byte(s.View))
	if got := strings.Count(s.View, "\n") + 1; got != 60 {
		t.Fatalf("view has %d lines, want 60 (an embedded newline would add lines)", got)
	}
	for _, r := range fixedRepos {
		name := string(Sanitize(r.Name))
		if n := linesContaining(s.View, name); n != 1 {
			t.Errorf("repo %q appears on %d lines, want exactly 1", name, n)
		}
	}
	for _, visible := range []string{`evil-osc-title\x1b]0;PWNED-TITLE\x07`, "evil-rlo" + vis(0x202e) + "gpj.exe", `evil-newline\nsecond-line`, `evil-c1\x9b31m`} {
		if !contains(s.View, visible) {
			t.Errorf("visible escape %q not rendered", visible)
		}
	}
	// Filtering on hostile entries keeps them inert too.
	for _, c := range "evil" {
		send(tm, tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	requireNoHostileBytes(t, "filtered view", []byte(probe(t, tm).View))
	send(tm, keyCtrlC)
	_, out := finish(t, tm)
	requireNoHostileBytes(t, "terminal output stream", out)
}

// Pasted filter text with control characters (e.g. a newline) is stripped.
func TestCustom_PasteIsSanitized(t *testing.T) {
	_, snap, send := startCustom(t, 100, 30)
	send(tea.PasteMsg{Content: "ca\r\nl\x07c\xe2\x80\xae"})
	v := snap().View
	if !contains(v, "Filter: calc\n") || !contains(v, "my-calc") {
		t.Fatalf("pasted filter not sanitized:\n%s", v)
	}
}

// NFR-09 sanity: 200 entries, navigating up from the top stays in range.
func TestCustom_NFR09_Scale(t *testing.T) {
	_, snap, send := startCustom(t, 100, 30)
	send(keyUp, keyUp)
	s := snap()
	if !contains(s.View, "> [ ] Calculator") || !contains(s.View, "of 200") {
		t.Fatalf("unexpected top state:\n%s", s.View)
	}
}
