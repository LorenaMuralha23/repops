package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/selection"
)

// UC-03 slice 2: the selection view through the production runner (V level)
// and the layout (W level). Plan §8.2 rows AC-01, 02, 04-08, 10, 11, 19.

const viewOwner = "octo-user"

func viewSnap(id int64, name string) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Name: name, Owner: viewOwner, Visibility: "PUBLIC"}
}

// viewF3 is fixture F3 in UC-02 S-8 display order, as the listing hands it.
func viewF3() []model.RepoSnapshot {
	return []model.RepoSnapshot{
		{ID: 301, Name: "Alpha", Owner: viewOwner, Visibility: "PRIVATE", Description: "A sample project",
			PushedAt: time.Date(2026, 2, 28, 15, 0, 0, 0, time.UTC), HasReadme: true},
		{ID: 102, Name: "beta", Owner: viewOwner, Visibility: "PUBLIC", IsFork: true},
		{ID: 203, Name: "gamma", Owner: viewOwner, Visibility: "PUBLIC", IsArchived: true},
	}
}

func viewCalc() []model.RepoSnapshot {
	return []model.RepoSnapshot{
		viewSnap(1, "Calculator"),
		viewSnap(2, "CALC-legacy"),
		viewSnap(3, "clock"),
		{ID: 4, Name: "docs", Owner: viewOwner, Visibility: "PUBLIC", Description: "a calc helper"},
		viewSnap(5, "my-calc"),
	}
}

func viewMany(n int) []model.RepoSnapshot {
	out := make([]model.RepoSnapshot, n)
	for i := range out {
		out[i] = viewSnap(int64(1000+i), fmt.Sprintf("repo-%03d", i+1))
	}
	return out
}

// row is one entry row of the rendered view.
type row struct {
	cursor, selected bool
	name             string
	line             string
}

// rows parses the entry rows: "> " or "  ", "[x] " or "[ ] ", then the name.
func rows(view string) []row {
	var out []row
	for _, l := range strings.Split(view, "\n") {
		if len(l) < 7 || (l[:2] != "> " && l[:2] != "  ") || (l[2:6] != "[x] " && l[2:6] != "[ ] ") {
			continue
		}
		name, _, _ := strings.Cut(l[6:], " ")
		out = append(out, row{cursor: l[0] == '>', selected: l[3] == 'x', name: name, line: l})
	}
	return out
}

func rowNames(view string) []string {
	var out []string
	for _, r := range rows(view) {
		out = append(out, r.name)
	}
	return out
}

func counterLine(view string) string {
	first, _, _ := strings.Cut(view, "\n")
	return first
}

// assertFits checks the S-7 size rules: at most h lines, each at most w-1
// columns wide (the D-7 margin, so also <= w).
func assertFits(t *testing.T, s viewState, w, h int) {
	t.Helper()
	lines := strings.Split(s.view, "\n")
	if s.view == "" {
		lines = nil
	}
	if len(lines) > max(h, 0) {
		t.Fatalf("%dx%d: %d lines\n%s", w, h, len(lines), s.view)
	}
	for _, l := range lines {
		if dw := displayWidth(l); dw > max(w-1, 0) {
			t.Fatalf("%dx%d: line is %d columns: %q", w, h, dw, l)
		}
	}
}

func assertState(t *testing.T, s viewState, filter, cursor string, selected ...string) {
	t.Helper()
	if s.filter != filter {
		t.Errorf("filter = %q, want %q", s.filter, filter)
	}
	if s.cursor != cursor {
		t.Errorf("cursor on %q, want %q", s.cursor, cursor)
	}
	if !slices.Equal(s.selected, selected) {
		t.Errorf("selected = %v, want %v", s.selected, selected)
	}
	if t.Failed() {
		t.FailNow()
	}
}

// AC-01 (V part): order, nothing selected, counter 0, cursor on Alpha, key
// help visible, no message.
func TestViewFirstDisplay(t *testing.T) {
	r := startView(t, viewF3(), 120, 24)
	s := r.probe()
	if got := rowNames(s.view); !slices.Equal(got, []string{"Alpha", "beta", "gamma"}) {
		t.Fatalf("rows = %v\n%s", got, s.view)
	}
	rs := rows(s.view)
	if !rs[0].cursor || rs[1].cursor || rs[2].cursor {
		t.Fatalf("cursor not on Alpha only\n%s", s.view)
	}
	for _, x := range rs {
		if x.selected {
			t.Fatalf("%s is selected at start", x.name)
		}
	}
	if c := counterLine(s.view); c != "0 selected of 3" {
		t.Fatalf("counter = %q", c)
	}
	lines := strings.Split(s.view, "\n")
	if lines[1] != "Filter: (type to filter)" || lines[2] != "" {
		t.Fatalf("filter/status lines = %q, %q", lines[1], lines[2])
	}
	if !strings.HasPrefix(lines[len(lines)-1], "space toggle | enter continue") {
		t.Fatalf("key help missing: %q", lines[len(lines)-1])
	}
	// The UC-02 fields, formatted as "repops list" (pushed date in the fixed
	// zone UTC-03:00).
	want := "> [ ] Alpha  private  fork: no  archived: no  README: yes  pushed 2026-02-28  A sample project"
	if rs[0].line != want {
		t.Fatalf("Alpha row =\n%q\nwant\n%q", rs[0].line, want)
	}
	if !strings.Contains(rs[1].line, "public   fork: yes") || !strings.Contains(rs[1].line, "never pushed") ||
		!strings.HasSuffix(rs[1].line, "no description") || !strings.Contains(rs[2].line, "archived: yes") {
		t.Fatalf("field formatting:\n%s", s.view)
	}
	r.send(keyCtrlC)
	r.wait()
}

// AC-02 (V part): toggle sequence by key; Ctrl+A selects nothing; moves stop
// at the ends and keep the count.
func TestViewToggleAndMoves(t *testing.T) {
	r := startView(t, viewF3(), 80, 24)
	r.send(keyCtrlA)
	if s := r.probe(); s.counts.Selected != 0 {
		t.Fatalf("Ctrl+A: counter = %d", s.counts.Selected)
	}
	var counts []int
	for _, step := range [][]tea.Msg{{keySpace}, {keyDown, keySpace}, {keyUp, keySpace}} {
		r.send(step...)
		s := r.probe()
		counts = append(counts, s.counts.Selected)
		if !strings.HasPrefix(counterLine(s.view), fmt.Sprintf("%d selected", s.counts.Selected)) {
			t.Fatalf("counter line %q", counterLine(s.view))
		}
	}
	if !slices.Equal(counts, []int{1, 2, 1}) {
		t.Fatalf("counter = %v, want [1 2 1]", counts)
	}
	s := r.probe()
	assertState(t, s, "", "Alpha", "beta")

	r.send(keyUp) // on the first entry
	assertState(t, r.probe(), "", "Alpha", "beta")
	r.send(keyEnd, keyDown) // on the last entry
	assertState(t, r.probe(), "", "gamma", "beta")
	for _, k := range []tea.Msg{keyPgUp, keyPgDown, keyHome, keyEnd, keyUp, keyDown, keyCtrlU} {
		r.send(k)
		if s := r.probe(); s.counts.Selected != 1 {
			t.Fatalf("%v changed the counter to %d", k, s.counts.Selected)
		}
	}
	r.send(keyCtrlC)
	r.wait()
}

// AC-02 (V part), QA-V46: unbound keys leave selection, filter and cursor
// unchanged, on a fresh view with 1 selected for each key.
func TestViewUnboundKeysDoNothing(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{keyTab, keyF1, keyInsert, keyDelete, keyAltA, keyCtrlB, keyCtrlA,
		{Code: tea.KeyTab, Text: "\t"},                         // a Tab that carries its text
		{Code: 'a', Mod: tea.ModCtrl | tea.ModAlt},             // Ctrl+Alt without text
		{Code: tea.KeyEnter, Mod: tea.ModShift},                // Enter with a modifier (QA-P3-14)
		{Code: tea.KeyEnter, Mod: tea.ModCtrl},                 //
		{Code: tea.KeyEnter, Mod: tea.ModAlt},                  //
		{Code: tea.KeyEscape, Mod: tea.ModShift},               // Esc with a modifier
		{Code: tea.KeyDown, Mod: tea.ModShift},                 // moves need no modifier
		{Code: 'x', Mod: tea.ModAlt | tea.ModShift, Text: "X"}, // Alt+Shift with text
	} {
		t.Run(k.String(), func(t *testing.T) {
			r := startView(t, viewF3(), 80, 24)
			r.send(keyDown, keySpace) // beta selected, cursor on beta
			before := r.probe()
			r.send(k)
			after := r.probe()
			assertState(t, after, before.filter, before.cursor, before.selected...)
			if after.emptyMsg || after.ending != endingPending {
				t.Fatalf("message %v, ending %v", after.emptyMsg, after.ending)
			}
			r.send(keyCtrlC)
			r.wait()
		})
	}
}

// Key lock states the Windows console reports with every key (Caps Lock,
// Num Lock, Scroll Lock) do not turn a bound key into an unbound one.
func TestViewIgnoresLockStates(t *testing.T) {
	r := startView(t, viewF3(), 80, 24)
	r.send(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModNumLock},
		tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCapsLock | tea.ModNumLock, Text: " "},
		tea.KeyPressMsg{Code: 'g', Mod: tea.ModScrollLock, Text: "g"})
	assertState(t, r.probe(), "g", "gamma", "beta")
	r.send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl | tea.ModNumLock})
	if res := r.wait(); res.ending != endingCancel {
		t.Fatalf("ending = %v", res.ending)
	}
}

// AC-04 (V part): name filter, case-insensitive, S-8 order kept, description
// not matched, counter unchanged.
func TestViewFilter(t *testing.T) {
	for _, f := range []string{"calc", "CALC"} {
		t.Run(f, func(t *testing.T) {
			r := startView(t, viewCalc(), 80, 24)
			r.send(keyDown, keyDown, keySpace) // clock
			r.send(typed(f)...)
			s := r.probe()
			if got := rowNames(s.view); !slices.Equal(got, []string{"Calculator", "CALC-legacy", "my-calc"}) {
				t.Fatalf("rows = %v\n%s", got, s.view)
			}
			assertState(t, s, f, "Calculator", "clock")
			if c := counterLine(s.view); c != "1 selected (1 hidden) of 5 | 3 matches" {
				t.Fatalf("counter = %q", c)
			}
			if l := strings.Split(s.view, "\n")[1]; l != "Filter: "+f {
				t.Fatalf("filter line = %q", l)
			}
			r.send(keyEsc, keyEsc)
			r.wait()
		})
	}
}

// AC-05 (V part): no match shows "No repositories match"; Space keeps 2.
func TestViewNoMatch(t *testing.T) {
	r := startView(t, viewF3(), 80, 24)
	r.send(keySpace, keyDown, keySpace)
	r.send(typed("zzz")...)
	r.send(keySpace)
	s := r.probe()
	lines := strings.Split(s.view, "\n")
	if len(rows(s.view)) != 0 || lines[3] != "No repositories match" {
		t.Fatalf("view:\n%s", s.view)
	}
	if c := counterLine(s.view); c != "2 selected (2 hidden) of 3 | 0 matches" {
		t.Fatalf("counter = %q", c)
	}
	assertState(t, s, "zzz", "", "Alpha", "beta")
	r.send(keyCtrlC)
	r.wait()
}

// AC-06 (V part): clearing the filter with Backspace, Ctrl+U or Esc keeps
// the hidden selection; the counter shows 2 throughout.
func TestViewClearingFilterKeepsSelection(t *testing.T) {
	for name, clear := range map[string][]tea.Msg{
		"backspace": {keyBackspace, keyBackspace, keyBackspace},
		"ctrl+u":    {keyCtrlU},
		"esc":       {keyEsc},
	} {
		t.Run(name, func(t *testing.T) {
			r := startView(t, viewF3(), 80, 24)
			r.send(keySpace)
			r.send(typed("gam")...)
			r.send(keySpace)
			if s := r.probe(); s.counts.Selected != 2 || s.counts.Hidden != 1 {
				t.Fatalf("counts = %+v", s.counts)
			}
			for _, k := range clear {
				r.send(k)
				if s := r.probe(); s.counts.Selected != 2 || !strings.HasPrefix(counterLine(s.view), "2 selected") {
					t.Fatalf("counter = %q", counterLine(s.view))
				}
			}
			s := r.probe()
			assertState(t, s, "", "Alpha", "Alpha", "gamma")
			if s.ending != endingPending {
				t.Fatal("clearing the filter ended the view")
			}
			r.send(keyCtrlC)
			r.wait()
		})
	}
}

// AC-07 (V part), S-5: marked pastes only edit the filter, sent as messages.
func TestViewPasteMessage(t *testing.T) {
	t.Run("a b CR", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(tea.PasteMsg{Content: "a b\r"})
		s := r.probe()
		assertState(t, s, "a b", "")
		if s.emptyMsg || s.ending != endingPending {
			t.Fatalf("message %v, ending %v", s.emptyMsg, s.ending)
		}
		r.stillOpen()
		r.send(keyCtrlC)
		r.wait()
	})
	t.Run("space CR ESC", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(keySpace)
		r.send(tea.PasteMsg{Content: " \r\x1b"})
		s := r.probe()
		assertState(t, s, " ", "", "Alpha")
		if s.ending != endingPending {
			t.Fatal("paste ended the view")
		}
		r.send(keyCtrlC)
		r.wait()
	})
	t.Run("controls around calc", func(t *testing.T) {
		r := startView(t, viewCalc(), 80, 24)
		r.send(tea.PasteMsg{Content: "\x1b\r\n\t\u202ec\u200ba\nlc\x1b"})
		s := r.probe()
		if s.filter != "calc" || !slices.Equal(rowNames(s.view), []string{"Calculator", "CALC-legacy", "my-calc"}) {
			t.Fatalf("filter %q, rows %v", s.filter, rowNames(s.view))
		}
		r.send(keyCtrlC)
		r.wait()
	})
}

// AC-07 (V part), S-5, S-10: raw bracketed-paste bytes through the input
// pipe; the paste never toggles, continues or cancels.
func TestViewPasteBytes(t *testing.T) {
	const start, end = "\x1b[200~", "\x1b[201~"
	t.Run("a b CR", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.write(start + "a b\r" + end)
		s := r.eventually("paste applied", func(s viewState) bool { return s.filter != "" })
		assertState(t, s, "a b", "")
		if s.emptyMsg || s.ending != endingPending {
			t.Fatalf("message %v, ending %v", s.emptyMsg, s.ending)
		}
		r.stillOpen()
		r.send(keyCtrlC)
		r.wait()
	})
	t.Run("space CR ESC", func(t *testing.T) {
		r := startView(t, viewF3(), 80, 24)
		r.send(keySpace)
		r.write(start + " \r\x1b" + end)
		s := r.eventually("paste applied", func(s viewState) bool { return s.filter != "" })
		assertState(t, s, " ", "", "Alpha")
		r.stillOpen()
		r.send(keyCtrlC)
		r.wait()
	})
	t.Run("controls around calc", func(t *testing.T) {
		r := startView(t, viewCalc(), 80, 24)
		r.write(start + "\t\u202ecal\u200bc\r\n" + end)
		s := r.eventually("paste applied", func(s viewState) bool { return s.filter != "" })
		if s.filter != "calc" || !slices.Equal(rowNames(s.view), []string{"Calculator", "CALC-legacy", "my-calc"}) {
			t.Fatalf("filter %q, rows %v", s.filter, rowNames(s.view))
		}
		r.stillOpen()
		r.send(keyCtrlC)
		r.wait()
	})
}

// AC-07 (V part), A-3, QA-P3-14: AltGr text goes to the filter; Alt+letter
// does nothing; Shift+Space toggles and never types a space; typed é is
// accepted; 101 typed code points keep 100.
func TestViewTypedInput(t *testing.T) {
	r := startView(t, viewF3(), 80, 24)
	r.send(keyShiftSpace)
	assertState(t, r.probe(), "", "Alpha", "Alpha")
	r.send(keyAltA)
	assertState(t, r.probe(), "", "Alpha", "Alpha")
	r.send(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl | tea.ModAlt, Text: "@"})
	assertState(t, r.probe(), "@", "", "Alpha")
	r.send(keyBackspace, tea.KeyPressMsg{Code: '\u00e9', Text: "\u00e9"})
	assertState(t, r.probe(), "\u00e9", "", "Alpha")
	r.send(keyBackspace)
	r.send(typed(strings.Repeat("x", 99) + "\u00e9y")...)
	s := r.probe()
	if want := strings.Repeat("x", 99) + "\u00e9"; s.filter != want {
		t.Fatalf("filter holds %d code points, want the first 100", len([]rune(s.filter)))
	}
	r.send(keyCtrlC)
	r.wait()
}

// AC-08 (V part): 200 entries, 3 selected; the counter line is rendered at
// every size and state, with total, matches and hidden.
func TestViewCounterAlwaysVisible(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {40, 8}, {200, 60}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			w, h := size[0], size[1]
			r := startView(t, viewMany(200), w, h)
			r.send(keySpace, keyDown, keySpace, keyDown, keySpace)
			check := func(what, want string, compact ...string) viewState {
				t.Helper()
				s := r.probe()
				if len(compact) > 0 && displayWidth(want) > w-1 {
					want = compact[0] // the full form does not fit (plan §5.3)
				}
				if c := counterLine(s.view); c != want {
					t.Fatalf("%s: counter = %q, want %q\n%s", what, c, want, s.view)
				}
				assertFits(t, s, w, h)
				return s
			}
			check("first display", "3 selected of 200")
			r.send(keyEnd)
			s := check("End", "3 selected of 200")
			if rs := rows(s.view); !rs[len(rs)-1].cursor || rs[len(rs)-1].name != "repo-200" {
				t.Fatalf("End: entry 200 not on screen under the cursor\n%s", s.view)
			}
			r.send(keyHome)
			for range 199 {
				r.send(keyDown)
			}
			s = check("repeated Down", "3 selected of 200")
			if s.cursor != "repo-200" || !slices.ContainsFunc(rows(s.view), func(x row) bool { return x.cursor && x.name == "repo-200" }) {
				t.Fatalf("repeated Down: cursor %q\n%s", s.cursor, s.view)
			}
			r.send(keySpace)
			check("toggle entry 200", "4 selected of 200")
			r.send(keySpace)
			r.send(typed("zzz")...)
			check("no match", "3 selected (3 hidden) of 200 | 0 matches", "3 selected | 3 hidden | 0/200")
			r.send(keyCtrlU)
			r.send(typed("repo-00")...)
			check("filter showing all 3 selected", "3 selected (0 hidden) of 200 | 9 matches", "3 selected | 0 hidden | 9/200")
			r.send(keyCtrlU)
			r.send(typed("repo-001")...)
			check("filter hiding 2", "3 selected (2 hidden) of 200 | 1 match", "3 selected | 2 hidden | 1/200")
			r.send(keyCtrlC)
			r.wait()
		})
	}
}

// AC-08 (V part): the counter survives the resize chain 80x24 -> 40x8 ->
// 120x40, and is rendered next to the empty-selection message.
func TestViewResizeAndEmptyMessage(t *testing.T) {
	r := startView(t, viewMany(200), 80, 24)
	r.send(keyEnter)
	s := r.probe()
	lines := strings.Split(s.view, "\n")
	if lines[0] != "0 selected of 200" || lines[2] != "Select at least one repository to continue." {
		t.Fatalf("empty-selection view:\n%s", s.view)
	}
	r.send(keySpace, keyDown, keySpace, keyDown, keySpace, keyDown)
	for _, size := range [][2]int{{80, 24}, {40, 8}, {120, 40}} {
		r.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		s := r.probe()
		if counterLine(s.view) != "3 selected of 200" {
			t.Fatalf("%v: counter %q", size, counterLine(s.view))
		}
		assertFits(t, s, size[0], size[1])
		assertState(t, s, "", "repo-004", "repo-001", "repo-002", "repo-003")
		if !slices.ContainsFunc(rows(s.view), func(x row) bool { return x.cursor && x.name == "repo-004" }) {
			t.Fatalf("%v: cursor entry not on screen\n%s", size, s.view)
		}
	}
	r.send(keyCtrlC)
	r.wait()
}

// widthFixture is the AC-10 fixture (QA-P3-12) plus a name placed so that a
// wide character straddles the clip column of a w-column terminal.
func widthFixture(w int) []model.RepoSnapshot {
	long := strings.Repeat("n", 100)
	// Row: "  [ ] " (6 columns) + name. The line is clipped to w-1 columns,
	// keeping w-1-mark columns of content; the wide character starts one
	// column before that limit and would end one column past it.
	budget := w - 1 - displayWidth(truncationMark)
	straddle := strings.Repeat("a", budget-6-1) + "\u5bbd\u5bbd"
	return []model.RepoSnapshot{
		viewSnap(1, long),
		{ID: 2, Name: "desc-2000", Owner: viewOwner, Visibility: "PUBLIC", Description: strings.Repeat("d", 2000)},
		{ID: 3, Name: "desc-japanese", Owner: viewOwner, Visibility: "PUBLIC", Description: strings.Repeat("\u65e5\u672c\u8a9e", 40)},
		{ID: 4, Name: "desc-emoji", Owner: viewOwner, Visibility: "PUBLIC", Description: "\U0001F600"},
		{ID: 5, Name: "desc-zwj", Owner: viewOwner, Visibility: "PUBLIC", Description: strings.Repeat("\U0001F468\u200d\U0001F469\u200d\U0001F467", 30)},
		{ID: 6, Name: "desc-combining", Owner: viewOwner, Visibility: "PUBLIC", Description: strings.Repeat("e\u0301\u0302o\u0308", 60)},
		{ID: 7, Name: "desc-vs16", Owner: viewOwner, Visibility: "PUBLIC", Description: strings.Repeat("\u263a\ufe0f", 60)},
		viewSnap(8, straddle),
	}
}

// AC-10 (V part): every line fits at 40, 80 and 81 columns and heights 8
// and 24; each entry is one row, with the mark when clipped; a straddling
// wide character is dropped whole; the counter line is present; the
// selection mark is visible on every selected row.
func TestViewLinesFit(t *testing.T) {
	for _, w := range []int{40, 80, 81} {
		for _, h := range []int{8, 24} {
			t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
				entries := widthFixture(w)
				r := startView(t, entries, w, h)
				seen := map[string]bool{}
				for i := range entries {
					r.send(keySpace) // select every entry
					s := r.probe()
					assertFits(t, s, w, h)
					if !strings.HasPrefix(counterLine(s.view), fmt.Sprintf("%d selected of %d", i+1, len(entries))) {
						t.Fatalf("counter %q", counterLine(s.view))
					}
					for _, x := range rows(s.view) {
						e := entryNamed(t, entries, x.name, x.line)
						seen[e.Name] = true
						if strings.Contains(x.line, "\n") {
							t.Fatalf("row spans lines: %q", x.line)
						}
						if x.cursor && !x.selected {
							t.Fatalf("selected row without the [x] mark: %q", x.line)
						}
						// Every fixture row is wider than 81 columns (name
						// column padded to 40, then the fields), so every row
						// is clipped and must show the mark.
						if !strings.HasSuffix(x.line, truncationMark) {
							t.Fatalf("clipped row without the truncation mark: %q", x.line)
						}
						if e.ID == 8 { // the straddling wide character is dropped whole
							if strings.Contains(x.line, "\u5bbd") || !strings.HasSuffix(x.line, "a"+truncationMark) {
								t.Fatalf("straddle row = %q", x.line)
							}
						}
					}
					r.send(keyDown)
				}
				for _, x := range rows(r.probe().view) {
					if !x.selected {
						t.Fatalf("row without the [x] mark after selecting all: %q", x.line)
					}
				}
				if len(seen) != len(entries) {
					t.Fatalf("saw %d of %d entries", len(seen), len(entries))
				}
				r.send(keyCtrlC)
				r.wait()
			})
		}
	}
}

// entryNamed finds the entry a row shows; clipped names are matched by
// prefix (the row name may end with the truncation mark).
func entryNamed(t *testing.T, entries []model.RepoSnapshot, shown, line string) model.RepoSnapshot {
	t.Helper()
	prefix := strings.TrimSuffix(shown, truncationMark)
	for _, e := range entries {
		if e.Name == shown || (prefix != shown && strings.HasPrefix(e.Name, prefix)) {
			return e
		}
	}
	t.Fatalf("row %q matches no entry", line)
	return model.RepoSnapshot{}
}

// AC-10 (V part): at 140 columns the 100-character name is shown in full.
func TestViewLongNameAt140(t *testing.T) {
	long := strings.Repeat("n", 100)
	r := startView(t, []model.RepoSnapshot{viewSnap(1, "short"), viewSnap(2, long)}, 140, 24)
	s := r.probe()
	if !slices.Contains(rowNames(s.view), long) {
		t.Fatalf("100-character name not complete at 140 columns:\n%s", s.view)
	}
	assertFits(t, s, 140, 24)
	r.send(keyCtrlC)
	r.wait()
}

// AC-10 (V part), S-7: starting at 30x6 shows the counter and "terminal too
// small"; resizing through 1x1, 0x0, 39x8 and 40x7 causes no crash and keeps
// selection, filter and cursor entry; 40x8 gives the full layout.
func TestViewTooSmall(t *testing.T) {
	r := startView(t, viewMany(10), 30, 6)
	s := r.probe()
	lines := strings.Split(s.view, "\n")
	if len(lines) != 2 || lines[0] != "0 selected of 10" || !strings.HasPrefix(lines[1], "Terminal too small") {
		t.Fatalf("30x6 view:\n%s", s.view)
	}
	assertFits(t, s, 30, 6)
	// Keys keep working below the minimum size.
	r.send(keyDown, keySpace)
	r.send(typed("repo")...)
	r.send(keyDown)
	for _, size := range [][2]int{{1, 1}, {0, 0}, {39, 8}, {40, 7}} {
		r.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		s := r.probe()
		assertFits(t, s, size[0], size[1])
		assertState(t, s, "repo", "repo-002", "repo-002")
		if size[1] >= 1 && size[0] > 1 && !strings.HasPrefix(counterLine(s.view), "1") {
			t.Fatalf("%v: counter not first: %q", size, counterLine(s.view))
		}
	}
	r.send(tea.WindowSizeMsg{Width: 40, Height: 8})
	s = r.probe()
	assertFits(t, s, 40, 8)
	lines = strings.Split(s.view, "\n")
	if len(lines) != 8 || !strings.HasPrefix(lines[0], "1 selected") || !strings.HasPrefix(lines[1], "Filter: repo") ||
		len(rows(s.view)) != 4 || !strings.HasPrefix(lines[7], "space toggle") {
		t.Fatalf("40x8 view:\n%s", s.view)
	}
	if !slices.ContainsFunc(rows(s.view), func(x row) bool { return x.cursor && x.name == "repo-002" }) {
		t.Fatalf("cursor entry not on screen:\n%s", s.view)
	}
	r.send(keyCtrlC)
	r.wait()
}

// AC-10 (V part), QA-V48, A-12: the filter line fits for a filter starting
// with a combining mark, with U+FFFD, with wide characters, and when long.
func TestViewFilterLineFits(t *testing.T) {
	for _, f := range []string{"\u0301abc", "\ufffdx", strings.Repeat("\u65e5", 30), strings.Repeat("ab", 50)} {
		t.Run(fmt.Sprintf("%q", f), func(t *testing.T) {
			r := startView(t, viewF3(), 40, 8)
			r.send(tea.PasteMsg{Content: f})
			s := r.probe()
			if s.filter != f {
				t.Fatalf("filter = %q", s.filter)
			}
			assertFits(t, s, 40, 8)
			line := strings.Split(s.view, "\n")[1]
			if !strings.HasPrefix(line, "Filter: ") {
				t.Fatalf("filter line = %q", line)
			}
			if displayWidth(f) > 39-len("Filter: ") && !strings.HasPrefix(line, "Filter: "+truncationMark) {
				t.Fatalf("long filter does not show its end: %q", line)
			}
			if strings.HasSuffix(f, "ab") && !strings.HasSuffix(line, "ab") {
				t.Fatalf("long filter lost its last characters: %q", line)
			}
			r.send(keyCtrlC)
			r.wait()
		})
	}
}

// AC-11 (V part), S-8: the empty-selection message appears only after a
// continue attempt (with and without a filter), the view stays open, and
// the message goes once the selected count changes.
func TestViewEmptySelectionMessage(t *testing.T) {
	for _, filter := range []string{"", "a"} {
		t.Run("filter="+filter, func(t *testing.T) {
			r := startView(t, viewF3(), 80, 24)
			r.send(typed(filter)...)
			if s := r.probe(); s.emptyMsg || strings.Contains(s.view, "Select at least one") {
				t.Fatal("message shown before a continue attempt")
			}
			r.send(keyEnter)
			s := r.probe()
			if !s.emptyMsg || strings.Split(s.view, "\n")[2] != "Select at least one repository to continue." {
				t.Fatalf("no message after Enter:\n%s", s.view)
			}
			r.send(keyKpEnter, keyDown, keyUp)
			if s := r.probe(); !s.emptyMsg || s.ending != endingPending {
				t.Fatalf("message %v, ending %v after more keys", s.emptyMsg, s.ending)
			}
			r.stillOpen()
			r.send(keySpace)
			if s := r.probe(); s.emptyMsg || strings.Contains(s.view, "Select at least one") {
				t.Fatal("message still shown after the count changed")
			}
			r.send(keyCtrlC)
			if res := r.wait(); res.ending != endingCancel || res.set.Len() != 0 {
				t.Fatalf("ending %v, set %d", res.ending, res.set.Len())
			}
		})
	}
}

// AC-11 (V part), latch race (b) of plan §6.2: Enter then Esc then Space,
// back to back, still continue with the set as it was at Enter. Keypad
// Enter continues too.
func TestViewContinueIsLatched(t *testing.T) {
	for name, enter := range map[string]tea.KeyPressMsg{"enter": keyEnter, "keypad enter": keyKpEnter} {
		t.Run(name, func(t *testing.T) {
			r := startView(t, viewF3(), 80, 24)
			r.send(keySpace, keyDown, keyDown, keySpace)
			r.send(enter, keyEsc, keySpace, keyUp, keySpace)
			res := r.wait()
			if res.ending != endingContinue || res.err != nil {
				t.Fatalf("ending %v, err %v", res.ending, res.err)
			}
			var ids []int64
			for _, it := range res.set.Items() {
				ids = append(ids, it.ID)
			}
			if !slices.Equal(ids, []int64{301, 203}) {
				t.Fatalf("set IDs = %v, want [301 203] (display order, as at Enter)", ids)
			}
		})
	}
}

// Plan §5.2 (QA-P3-01), deterministic: once the ending is latched, Update
// ignores keys, paste and resize and only returns tea.Quit; Continue runs
// once. Exercised on the model directly so the order cannot depend on when
// the library delivers its QuitMsg.
func TestModelEndingIsLatched(t *testing.T) {
	isQuit := func(cmd tea.Cmd) bool {
		if cmd == nil {
			return false
		}
		_, ok := cmd().(tea.QuitMsg)
		return ok
	}
	newModel := func() *selectModel {
		sel, err := selection.New(viewF3())
		if err != nil {
			t.Fatal(err)
		}
		m := newSelectModel(sel, utcMinus3)
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		return m
	}
	later := []tea.Msg{keyEsc, keySpace, keyDown, keySpace, keyEnter, keyCtrlC,
		tea.PasteMsg{Content: "x"}, tea.WindowSizeMsg{Width: 40, Height: 8}}

	m := newModel()
	m.Update(keySpace)
	if _, cmd := m.Update(keyEnter); !isQuit(cmd) || m.ending != endingContinue {
		t.Fatalf("Enter: ending %v", m.ending)
	}
	set := m.set
	for _, msg := range later {
		if _, cmd := m.Update(msg); !isQuit(cmd) {
			t.Fatalf("%T after continue did not return tea.Quit", msg)
		}
	}
	if m.ending != endingContinue || m.set.Len() != 1 || m.set.Items()[0].ID != set.Items()[0].ID ||
		m.sel.Filter() != "" || m.width != 80 || m.sel.Counts().Selected != 1 {
		t.Fatalf("state changed after the latch: ending %v, set %d, filter %q, width %d",
			m.ending, m.set.Len(), m.sel.Filter(), m.width)
	}

	m = newModel()
	m.Update(keySpace)
	if _, cmd := m.Update(keyEsc); !isQuit(cmd) || m.ending != endingCancel {
		t.Fatalf("Esc: ending %v", m.ending)
	}
	for _, msg := range later {
		m.Update(msg)
	}
	if m.ending != endingCancel || m.set.Len() != 0 {
		t.Fatalf("cancel latch: ending %v, set %d", m.ending, m.set.Len())
	}
}

// PgUp/PgDn move by the entry rows on screen (A-9).
func TestViewPageKeys(t *testing.T) {
	r := startView(t, viewMany(50), 80, 12) // 8 entry rows
	r.send(keyPgDown)
	if s := r.probe(); s.cursor != "repo-009" {
		t.Fatalf("PgDn: cursor %q", s.cursor)
	}
	r.send(keyPgDown, keyPgUp, keyPgUp, keyPgUp)
	if s := r.probe(); s.cursor != "repo-001" {
		t.Fatalf("PgUp: cursor %q", s.cursor)
	}
	r.send(keyCtrlC)
	r.wait()
}

// The minimal runner's classification (plan §6.2 table without the slice-3
// rows): a killed program (what the watchdog does) or another Run error with
// the run context alive is an error with no set, even after a latched
// continue, so a hang can never pass as a cancel or a continue.
func TestViewKillIsAnErrorWithoutSet(t *testing.T) {
	r := startView(t, viewF3(), 80, 24)
	r.send(keySpace)
	r.probe()
	r.p.Kill()
	<-r.done
	if res := r.result; res.ending != endingError || res.set.Len() != 0 || res.err == nil {
		t.Fatalf("ending %v, set %d, err %v", res.ending, res.set.Len(), res.err)
	}
}

func TestClassifyView(t *testing.T) {
	sel, err := selection.New(viewF3())
	if err != nil {
		t.Fatal(err)
	}
	sel.Toggle()
	set, _ := sel.Continue()
	live := context.Background()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	ioErr := errors.New("read failed")
	for _, c := range []struct {
		name    string
		ctx     context.Context
		latched viewEnding
		err     error
		want    viewEnding
	}{
		{"continue", live, endingContinue, nil, endingContinue},
		{"cancel key", live, endingCancel, nil, endingCancel},
		{"foreign QuitMsg", live, endingPending, nil, endingCancel},
		{"interrupt", live, endingPending, tea.ErrInterrupted, endingCancel},
		{"I/O error", live, endingPending, ioErr, endingError},
		{"I/O error after continue", live, endingContinue, ioErr, endingError},
		{"run context cancelled", cancelled, endingPending, tea.ErrProgramKilled, endingCancel},
		{"signal after continue", cancelled, endingContinue, tea.ErrProgramKilled, endingContinue},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := &selectModel{ending: c.latched}
			if c.latched == endingContinue {
				m.set = set
			}
			res := classifyView(c.ctx, m, c.err)
			if res.ending != c.want {
				t.Fatalf("ending = %v, want %v", res.ending, c.want)
			}
			if (res.set.Len() > 0) != (c.want == endingContinue) {
				t.Fatalf("set has %d items for ending %v", res.set.Len(), res.ending)
			}
		})
	}
}

// QA-V50, plan §5.3: the name column is padded to the widest name on
// screen, capped at 40 columns: next to a 100-character name, a short
// row's visibility starts at column 6 + 40 + 2.
func TestViewNameColumnIsCapped(t *testing.T) {
	long := strings.Repeat("n", 100)
	r := startView(t, []model.RepoSnapshot{viewSnap(1, "short"), viewSnap(2, long)}, 140, 24)
	s := r.probe()
	var short string
	for _, x := range rows(s.view) {
		if x.name == "short" {
			short = x.line
		}
	}
	const col = 6 + maxNameColumn + 2
	if maxNameColumn != 40 || len(short) < col+6 || short[col:col+6] != "public" {
		t.Fatalf("short row %q: visibility not at column %d", short, col)
	}
	r.send(keyCtrlC)
	r.wait()
}
