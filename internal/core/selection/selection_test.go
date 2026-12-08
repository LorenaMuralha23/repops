package selection

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/model"
)

const owner = "octo-user"

func snap(id int64, name string) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Name: name, Owner: owner, Visibility: "PUBLIC"}
}

// f3 is the spec fixture F3 (beta, Alpha, gamma) in UC-02 S-8 display order,
// as the listing hands it over.
func f3() []model.RepoSnapshot {
	return []model.RepoSnapshot{
		{ID: 301, Name: "Alpha", Owner: owner, Visibility: "PRIVATE", Description: "first \x1b[31mred\x1b[0m",
			PushedAt: time.Date(2026, 2, 28, 10, 0, 0, 0, time.UTC), HasReadme: true},
		{ID: 102, Name: "beta", Owner: owner, Visibility: "PUBLIC", IsFork: true},
		{ID: 203, Name: "gamma", Owner: owner, Visibility: "PUBLIC", Description: "g\u202eamma", IsArchived: true},
	}
}

func mustNew(t *testing.T, entries []model.RepoSnapshot) *Selection {
	t.Helper()
	s, err := New(entries)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

// visibleNames lists the names of the visible entries, in display order.
func visibleNames(s *Selection) []string {
	var out []string
	for _, i := range s.Visible() {
		out = append(out, s.Entry(i).Name)
	}
	return out
}

// selectedNames lists the names of the selected entries, in display order.
func selectedNames(s *Selection) []string {
	var out []string
	for i := range s.entries {
		if s.IsSelected(i) {
			out = append(out, s.Entry(i).Name)
		}
	}
	return out
}

// cursorName is the name under the cursor, or "" when nothing is visible.
func cursorName(s *Selection) string {
	c := s.Cursor()
	if c < 0 {
		return ""
	}
	return s.Entry(s.Visible()[c]).Name
}

// moveTo puts the cursor on the visible entry with the given name.
func moveTo(t *testing.T, s *Selection, name string) {
	t.Helper()
	s.Home()
	for range s.Visible() {
		if cursorName(s) == name {
			return
		}
		s.Move(1)
	}
	t.Fatalf("%q is not visible (visible: %v)", name, visibleNames(s))
}

func toggle(t *testing.T, s *Selection, name string) {
	t.Helper()
	moveTo(t, s, name)
	s.Toggle()
}

// AC-01 (U part): first display state.
func TestNewInitialState(t *testing.T) {
	s := mustNew(t, f3())
	if got := visibleNames(s); !slices.Equal(got, []string{"Alpha", "beta", "gamma"}) {
		t.Fatalf("visible = %v, want listing order Alpha, beta, gamma", got)
	}
	if got, want := s.Counts(), (Counts{Selected: 0, Hidden: 0, Total: 3, Matches: 3}); got != want {
		t.Fatalf("counts = %+v, want %+v", got, want)
	}
	if s.Cursor() != 0 || cursorName(s) != "Alpha" {
		t.Fatalf("cursor = %d (%q), want 0 (Alpha)", s.Cursor(), cursorName(s))
	}
	if s.Filter() != "" {
		t.Fatalf("filter = %q, want empty", s.Filter())
	}
	if got := selectedNames(s); len(got) != 0 {
		t.Fatalf("selected at start: %v", got)
	}
}

func TestNewRefusesDuplicateIDs(t *testing.T) {
	_, err := New([]model.RepoSnapshot{snap(1, "a"), snap(2, "b"), snap(1, "c")})
	if !errors.Is(err, ErrDuplicateID) {
		t.Fatalf("err = %v, want ErrDuplicateID", err)
	}
}

func TestNewCopiesEntries(t *testing.T) {
	in := f3()
	s := mustNew(t, in)
	in[0].Name, in[0].ID = "changed", 999
	if s.Entry(0).Name != "Alpha" || s.Entry(0).ID != 301 {
		t.Fatalf("selection shares the caller's slice: %+v", s.Entry(0))
	}
}

func TestEmptyListing(t *testing.T) { // the view never opens on it (spec §4.7), but the state stays safe
	s := mustNew(t, nil)
	s.Toggle()
	s.Move(1)
	s.Move(-1)
	s.Home()
	s.End()
	s.TypeFilter("x")
	if s.Cursor() != -1 || len(s.Visible()) != 0 || s.Counts() != (Counts{}) {
		t.Fatalf("cursor %d, visible %v, counts %+v", s.Cursor(), s.Visible(), s.Counts())
	}
	if _, ok := s.Continue(); ok {
		t.Fatal("Continue on an empty listing returned a set")
	}
}

// AC-02 (U part): each toggle changes the counter by exactly 1.
func TestToggleSequence(t *testing.T) {
	s := mustNew(t, f3())
	var counts []int
	for _, name := range []string{"Alpha", "beta", "Alpha"} {
		toggle(t, s, name)
		counts = append(counts, s.Counts().Selected)
	}
	if !slices.Equal(counts, []int{1, 2, 1}) {
		t.Fatalf("counter after each toggle = %v, want [1 2 1]", counts)
	}
	if got := selectedNames(s); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("selected = %v, want [beta]", got)
	}
}

// AC-02 (U part, S-3): the cursor stops at the ends; moves and the clear-all
// key never change the selection.
func TestMovesStopAtEndsAndKeepSelection(t *testing.T) {
	s := mustNew(t, f3())
	toggle(t, s, "beta")
	s.Home()

	steps := []struct {
		name string
		op   func()
		want string
	}{
		{"Up on the first entry", func() { s.Move(-1) }, "Alpha"},
		{"Down", func() { s.Move(1) }, "beta"},
		{"Down", func() { s.Move(1) }, "gamma"},
		{"Down on the last entry", func() { s.Move(1) }, "gamma"},
		{"Up", func() { s.Move(-1) }, "beta"},
		{"page up past the start", func() { s.Move(-10) }, "Alpha"},
		{"page down past the end", func() { s.Move(10) }, "gamma"},
		{"huge negative", func() { s.Move(math.MinInt) }, "Alpha"},
		{"huge positive", func() { s.Move(math.MaxInt) }, "gamma"},
		{"Home", s.Home, "Alpha"},
		{"End", s.End, "gamma"},
		{"zero move", func() { s.Move(0) }, "gamma"},
		{"clear-all on an empty filter", s.ClearFilter, "gamma"},
		{"Backspace on an empty filter", s.Backspace, "gamma"},
	}
	for _, st := range steps {
		st.op()
		if got := cursorName(s); got != st.want {
			t.Fatalf("%s: cursor on %q, want %q", st.name, got, st.want)
		}
		if got := selectedNames(s); !slices.Equal(got, []string{"beta"}) {
			t.Fatalf("%s: selected = %v, want [beta]", st.name, got)
		}
	}
}

// AC-02 / BR-02 / FR-11 (U part): over random operation sequences, only
// Toggle changes the selection, and by exactly one entry; no operation
// selects more than one entry.
func TestOnlyToggleChangesSelectionByOne(t *testing.T) {
	var entries []model.RepoSnapshot
	for i, n := range []string{"Calculator", "my-calc", "CALC-legacy", "clock", "alpha", "a-b", "a.b", "a_b"} {
		entries = append(entries, snap(int64(100+i), n))
	}
	rng := rand.New(rand.NewPCG(1, 2))
	inputs := []string{"c", "a", "calc", "-", "zzz", " ", "\x1b", "\r", "\u00e9"}
	for run := range 200 {
		s := mustNew(t, entries)
		for step := range 60 {
			before := selectedNames(s)
			op := rng.IntN(9)
			switch op {
			case 0:
				s.Toggle()
			case 1:
				s.TypeFilter(inputs[rng.IntN(len(inputs))])
			case 2:
				s.Backspace()
			case 3:
				s.ClearFilter()
			case 4:
				s.Move(rng.IntN(7) - 3)
			case 5:
				s.Home()
			case 6:
				s.End()
			case 7:
				s.Continue()
			case 8:
				_ = s.Counts()
			}
			after := selectedNames(s)
			if op != 0 {
				if !slices.Equal(before, after) {
					t.Fatalf("run %d step %d: op %d changed the selection %v -> %v", run, step, op, before, after)
				}
				continue
			}
			if d := len(after) - len(before); d != 1 && d != -1 && len(s.Visible()) > 0 {
				t.Fatalf("run %d step %d: Toggle changed the count by %d", run, step, d)
			}
			if len(s.Visible()) == 0 && !slices.Equal(before, after) {
				t.Fatalf("run %d step %d: Toggle with nothing visible changed the selection", run, step)
			}
			if got := s.Counts().Selected; got != len(after) {
				t.Fatalf("run %d step %d: counter %d, selected entries %d", run, step, got, len(after))
			}
		}
	}
}

// AC-03 (U part): two entries with the same name toggle independently, by ID.
func TestToggleIsByIdentifier(t *testing.T) {
	s := mustNew(t, []model.RepoSnapshot{snap(11, "same"), snap(22, "same")})
	s.Home()
	s.Toggle()
	if c := s.Counts().Selected; c != 1 {
		t.Fatalf("counter = %d, want 1", c)
	}
	if !s.IsSelected(0) || s.IsSelected(1) {
		t.Fatal("toggling the first entry selected the second one")
	}
	set, ok := s.Continue()
	if !ok || set.Len() != 1 || set.Items()[0].ID != 11 {
		t.Fatalf("set = %+v (ok %v), want only ID 11", set.Items(), ok)
	}

	// QA-V45: the second same-name entry, so a lookup that resolves the
	// cursor entry by name (and finds the first match) fails.
	s = mustNew(t, []model.RepoSnapshot{snap(11, "same"), snap(22, "same")})
	s.End()
	s.Toggle()
	if c := s.Counts().Selected; c != 1 {
		t.Fatalf("second entry: counter = %d, want 1", c)
	}
	if s.IsSelected(0) || !s.IsSelected(1) {
		t.Fatal("toggling the second entry selected the first one")
	}
	set, ok = s.Continue()
	if !ok || set.Len() != 1 || set.Items()[0].ID != 22 {
		t.Fatalf("second entry: set = %+v (ok %v), want only ID 22", set.Items(), ok)
	}
}

func calcEntries() []model.RepoSnapshot {
	return []model.RepoSnapshot{
		snap(1, "Calculator"),
		snap(2, "CALC-legacy"),
		snap(3, "clock"),
		{ID: 4, Name: "docs", Owner: owner, Description: "a calc helper"},
		snap(5, "my-calc"),
	}
}

// AC-04 (U part): case-insensitive substring on the name only; the
// selection and the S-8 order are kept; the cursor goes to the first match.
func TestFilterMatchesNameCaseInsensitively(t *testing.T) {
	for _, typed := range []string{"calc", "CALC", "CaLc"} {
		t.Run(typed, func(t *testing.T) {
			s := mustNew(t, calcEntries())
			toggle(t, s, "clock")
			s.TypeFilter(typed)
			if got, want := visibleNames(s), []string{"Calculator", "CALC-legacy", "my-calc"}; !slices.Equal(got, want) {
				t.Fatalf("visible = %v, want %v (description must not match)", got, want)
			}
			if got, want := s.Counts(), (Counts{Selected: 1, Hidden: 1, Total: 5, Matches: 3}); got != want {
				t.Fatalf("counts = %+v, want %+v", got, want)
			}
			if s.Cursor() != 0 || cursorName(s) != "Calculator" {
				t.Fatalf("cursor on %q, want the first match", cursorName(s))
			}
		})
	}
}

func TestMatchingRules(t *testing.T) {
	cases := []struct {
		name, filter string
		want         bool
	}{
		{"Calculator", "", true},
		{"Calculator", "ULAT", true},
		{"my-calc", "-c", true},
		{"a.b", "-", false},
		{"a_b", "-", false},
		{"caf\u00e9", "CAF\u00e9", true},
		{"caf\u00e9", "caf\u00c9", false}, // non-ASCII compares exactly
		{"\u00c9cole", "\u00e9cole", false},
		{"KELVIN", "\u212a", false}, // no Unicode folding (U+212A KELVIN SIGN)
		{"abc", "abcd", false},
	}
	for _, tc := range cases {
		if got := matches(tc.name, tc.filter); got != tc.want {
			t.Errorf("matches(%q, %q) = %v, want %v", tc.name, tc.filter, got, tc.want)
		}
	}
}

// AC-04 (S-3): the cursor moves to the first visible entry after each filter
// edit; an edit that leaves the filter unchanged keeps it.
func TestFilterEditMovesCursorToFirstMatch(t *testing.T) {
	s := mustNew(t, calcEntries())
	s.TypeFilter("c")
	s.End()
	s.TypeFilter("a")
	if cursorName(s) != "Calculator" {
		t.Fatalf("after typing: cursor on %q, want Calculator", cursorName(s))
	}
	s.End()
	s.Backspace()
	if cursorName(s) != "Calculator" {
		t.Fatalf("after Backspace: cursor on %q, want Calculator", cursorName(s))
	}
	s.End()
	s.TypeFilter("\x1b\u202e") // all dropped: not an edit
	if cursorName(s) != "my-calc" {
		t.Fatalf("after dropped input: cursor on %q, want my-calc (unchanged)", cursorName(s))
	}
	s.ClearFilter()
	if cursorName(s) != "Calculator" || len(s.Visible()) != 5 {
		t.Fatalf("after clear: cursor on %q, visible %v", cursorName(s), visibleNames(s))
	}
}

// AC-05 (U part): no match keeps the counter; Toggle does nothing.
func TestNoMatch(t *testing.T) {
	s := mustNew(t, f3())
	toggle(t, s, "Alpha")
	toggle(t, s, "gamma")
	s.TypeFilter("zzz")
	if len(s.Visible()) != 0 || s.Cursor() != -1 {
		t.Fatalf("visible = %v, cursor %d, want none and -1", visibleNames(s), s.Cursor())
	}
	s.Toggle()
	s.Move(1)
	s.End()
	s.Toggle()
	if got, want := s.Counts(), (Counts{Selected: 2, Hidden: 2, Total: 3, Matches: 0}); got != want {
		t.Fatalf("counts = %+v, want %+v", got, want)
	}
	// Continue with only hidden entries selected succeeds (spec §8, FR-11).
	set, ok := s.Continue()
	if !ok || set.Len() != 2 {
		t.Fatalf("continue with hidden selection: ok %v, len %d", ok, set.Len())
	}
}

// AC-06 (U part): clearing the filter, by any key, keeps hidden selections.
// Esc with an active filter is ClearFilter in the view.
func TestClearingFilterKeepsSelection(t *testing.T) {
	clearers := map[string]func(t *testing.T, s *Selection){
		"Backspace until empty": func(t *testing.T, s *Selection) {
			for s.Filter() != "" {
				s.Backspace()
				if c := s.Counts().Selected; c != 2 {
					t.Fatalf("counter %d while deleting", c)
				}
			}
		},
		"clear-all key":       func(_ *testing.T, s *Selection) { s.ClearFilter() },
		"Esc (clears filter)": func(_ *testing.T, s *Selection) { s.ClearFilter() },
	}
	for name, clearFilter := range clearers {
		t.Run(name, func(t *testing.T) {
			s := mustNew(t, f3())
			toggle(t, s, "Alpha")
			s.TypeFilter("gam")
			if got := visibleNames(s); !slices.Equal(got, []string{"gamma"}) {
				t.Fatalf("visible = %v, want [gamma]", got)
			}
			if c := s.Counts(); c.Selected != 1 || c.Hidden != 1 {
				t.Fatalf("counts = %+v, want 1 selected, 1 hidden", c)
			}
			toggle(t, s, "gamma")
			if c := s.Counts().Selected; c != 2 {
				t.Fatalf("counter = %d, want 2", c)
			}
			clearFilter(t, s)
			if s.Filter() != "" || len(s.Visible()) != 3 {
				t.Fatalf("filter %q, visible %v", s.Filter(), visibleNames(s))
			}
			if got := selectedNames(s); !slices.Equal(got, []string{"Alpha", "gamma"}) {
				t.Fatalf("selected = %v, want [Alpha gamma]", got)
			}
			if c := s.Counts(); c.Selected != 2 || c.Hidden != 0 {
				t.Fatalf("counts = %+v", c)
			}
		})
	}
}

// AC-07 (U part, S-5): filter content rules.
func TestFilterInputRules(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"marked paste with a line break", "a b\r", "a b"},
		{"space, CR and ESC", " \r\x1b", " "},
		{"controls and format characters around calc", "\x1b\r\n\tc\u202ea\u200bl\x00c\x7f\u0085\u2028\u2029\ufeff", "calc"},
		{"CSI sequence keeps only its printable bytes", "\x1b[2J", "[2J"},
		{"C1 CSI U+009B", "\u009b2J", "2J"},
		{"typed e acute", "\u00e9", "\u00e9"},
		{"c cedilla and CJK", "\u00e7\u65e5", "\u00e7\u65e5"},
		{"private use U+E000 dropped", "a\ue000b", "ab"},
		{"no-break space U+00A0 dropped", "a\u00a0b", "ab"},
		{"ideographic space U+3000 dropped", "a\u3000b", "ab"},
		{"noncharacter U+FFFF dropped", "a\uffffb", "ab"},
		{"unassigned U+0378 dropped", "a\u0378b", "ab"},
		{"invalid UTF-8 dropped", "a\xff\xfeb\xc3", "ab"},
		{"punctuation kept", "-._", "-._"},
		{"emoji kept", "\U0001F600", "\U0001F600"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := mustNew(t, f3())
			s.TypeFilter(tc.input)
			if s.Filter() != tc.want {
				t.Fatalf("filter = %q, want %q", s.Filter(), tc.want)
			}
		})
	}
}

// AC-07: a paste with controls around calc filters as AC-04.
func TestPastedControlsFilterAsTyped(t *testing.T) {
	s := mustNew(t, calcEntries())
	toggle(t, s, "clock")
	s.TypeFilter("\x1b\r\n\t\u202e\u200bcalc\x1b\r\n\t\u202e\u200b")
	if got, want := visibleNames(s), []string{"Calculator", "CALC-legacy", "my-calc"}; !slices.Equal(got, want) {
		t.Fatalf("visible = %v, want %v", got, want)
	}
	if c := s.Counts().Selected; c != 1 {
		t.Fatalf("counter = %d, want 1", c)
	}
}

// AC-07: 100 code points at most; Backspace removes one code point.
func TestFilterLengthAndBackspace(t *testing.T) {
	s := mustNew(t, f3())
	var typed []rune
	for i := range 101 {
		r := rune('a' + i%26)
		if i%10 == 0 {
			r = '\u00e9'
		}
		typed = append(typed, r)
	}
	for _, r := range typed { // one key at a time
		s.TypeFilter(string(r))
	}
	if s.Filter() != string(typed[:MaxFilterLen]) {
		t.Fatalf("filter = %q, want the first 100 code points", s.Filter())
	}

	s.ClearFilter()
	s.TypeFilter(string(typed) + "more") // one paste
	if s.Filter() != string(typed[:MaxFilterLen]) {
		t.Fatalf("pasted filter = %q, want the first 100 code points", s.Filter())
	}
	s.TypeFilter("x")
	if s.Filter() != string(typed[:MaxFilterLen]) {
		t.Fatal("input after the cap changed the filter")
	}

	s.ClearFilter()
	s.TypeFilter("caf\u00e9")
	s.Backspace()
	if s.Filter() != "caf" {
		t.Fatalf("after Backspace filter = %q, want caf", s.Filter())
	}
	s.ClearFilter()
	s.TypeFilter("a\U0001F600")
	s.Backspace()
	if s.Filter() != "a" {
		t.Fatalf("Backspace after an emoji left %q, want a", s.Filter())
	}
}

// AC-07: the filter "-" shows only a-b.
func TestFilterPunctuation(t *testing.T) {
	s := mustNew(t, []model.RepoSnapshot{snap(1, "a-b"), snap(2, "a.b"), snap(3, "a_b")})
	s.TypeFilter("-")
	if got := visibleNames(s); !slices.Equal(got, []string{"a-b"}) {
		t.Fatalf("visible = %v, want [a-b]", got)
	}
}

// AC-08 (U part, S-6, S-12): counter values with a filter hiding selections.
func TestCountsHidden(t *testing.T) {
	var entries []model.RepoSnapshot
	for i := range 200 {
		entries = append(entries, snap(int64(i+1), "repo-"+string(rune('a'+i%26))+string(rune('a'+i/26))))
	}
	s := mustNew(t, entries)
	s.Home()
	s.Toggle() // repo-aa
	s.Move(1)
	s.Toggle() // repo-ba
	s.End()
	s.Toggle() // entry 200
	if got, want := s.Counts(), (Counts{Selected: 3, Total: 200, Matches: 200}); got != want {
		t.Fatalf("counts = %+v, want %+v", got, want)
	}
	s.TypeFilter("repo-a") // shows repo-a*, hides repo-ba and entry 200
	if got := s.Counts(); got.Selected != 3 || got.Hidden != 2 || got.Matches != 8 || got.Total != 200 {
		t.Fatalf("counts = %+v, want 3 selected, 2 hidden, 8 matches, 200 total", got)
	}
}

// AC-09 (U part, S-2): the set holds the selected entries in display order,
// hidden ones included, with raw values; toggled-off entries are excluded.
func TestContinueBuildsSetInDisplayOrder(t *testing.T) {
	s := mustNew(t, f3())
	toggle(t, s, "gamma")
	toggle(t, s, "Alpha")
	s.TypeFilter("bet")
	set, ok := s.Continue()
	if !ok {
		t.Fatal("Continue with 2 selected returned no set")
	}
	want := []model.RepoSnapshot{f3()[0], f3()[2]} // Alpha then gamma, raw as listed
	if got := set.Items(); !slices.Equal(got, want) || set.Len() != 2 {
		t.Fatalf("set = %+v, want %+v", got, want)
	}

	s = mustNew(t, f3())
	toggle(t, s, "Alpha")
	toggle(t, s, "Alpha")
	toggle(t, s, "beta")
	set, ok = s.Continue()
	if !ok || !slices.Equal(set.Items(), []model.RepoSnapshot{f3()[1]}) {
		t.Fatalf("set = %+v (ok %v), want only beta", set.Items(), ok)
	}
}

// AC-09 (U part): Set copy semantics; the set is a snapshot.
func TestSetIsASnapshot(t *testing.T) {
	s := mustNew(t, f3())
	toggle(t, s, "beta")
	set, _ := s.Continue()
	items := set.Items()
	items[0].Name = "changed"
	if set.Items()[0].Name != "beta" {
		t.Fatal("Items exposes the set's storage")
	}
	toggle(t, s, "gamma") // a later change to the selection does not reach the set
	if set.Len() != 1 {
		t.Fatalf("set length changed to %d", set.Len())
	}
	var zero Set
	if zero.Len() != 0 || len(zero.Items()) != 0 {
		t.Fatal("zero Set is not empty")
	}
}

// AC-11 (U part, FR-13): continuing with 0 selected gives no set and
// changes nothing, with and without a filter; Continue never mutates state.
func TestContinueWithNothingSelected(t *testing.T) {
	for _, filter := range []string{"", "a"} {
		s := mustNew(t, f3())
		s.TypeFilter(filter)
		s.End()
		beforeVisible, beforeCursor := s.Visible(), s.Cursor()
		set, ok := s.Continue()
		if ok || set.Len() != 0 {
			t.Fatalf("filter %q: Continue with 0 selected returned ok %v, len %d", filter, ok, set.Len())
		}
		if s.Filter() != filter || !slices.Equal(s.Visible(), beforeVisible) || s.Cursor() != beforeCursor ||
			s.Counts().Selected != 0 {
			t.Fatalf("filter %q: Continue changed the state", filter)
		}
	}

	s := mustNew(t, f3())
	toggle(t, s, "beta")
	s.TypeFilter("g")
	before := s.Counts()
	s.Continue()
	s.Continue()
	if s.Counts() != before || s.Filter() != "g" || cursorName(s) != "gamma" {
		t.Fatal("Continue with a selection changed the state")
	}
}
