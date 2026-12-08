package cli

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/model"
)

// allowedEscapes is the one reviewable list of every escape sequence the
// renderer may write while the selection view runs (UC-03 plan §8.1,
// QA-P3-17). AC-19 parses the byte stream and fails on any ESC sequence not
// matched here. The view sets no colors, so the only SGR is the reset.
var allowedEscapes = []struct {
	what string
	re   *regexp.Regexp
}{
	{"cursor movement and positioning (CUU CUD CUF CUB CNL CPL CHA CUP HVP VPA HPA HPR VPR)", regexp.MustCompile(`^\x1b\[[0-9;]*[ABCDEFGHfd` + "`" + `ae]$`)},
	{"erase (ED, EL, ECH)", regexp.MustCompile(`^\x1b\[[0-9]*[JKX]$`)},
	{"SGR reset", regexp.MustCompile(`^\x1b\[0?m$`)},
	{"alternate screen (mode 1049) set/reset", regexp.MustCompile(`^\x1b\[\?1049[hl]$`)},
	{"cursor visibility (mode 25) set/reset", regexp.MustCompile(`^\x1b\[\?25[hl]$`)},
	{"bracketed paste (mode 2004) set/reset", regexp.MustCompile(`^\x1b\[\?2004[hl]$`)},
	{"synchronized output (mode 2026) and Unicode core (mode 2027) set/reset", regexp.MustCompile(`^\x1b\[\?202[67][hl]$`)},
	{"DECRQM query for modes 2026 and 2027", regexp.MustCompile(`^\x1b\[\?202[67]\$p$`)},
	{"modifyOtherKeys set/reset", regexp.MustCompile(`^\x1b\[>4(;[0-9]+)?m$`)},
	{"Kitty keyboard push", regexp.MustCompile(`^\x1b\[>[0-9]+u$`)},
	{"Kitty keyboard pop", regexp.MustCompile(`^\x1b\[<[0-9]*u$`)},
	// Not in the plan §8.1 list: the renderer also queries the Kitty keyboard
	// flags on its first frame (cursed_renderer.go L490, RequestKittyKeyboard).
	{"Kitty keyboard flags query", regexp.MustCompile(`^\x1b\[\?u$`)},
	// Not in the plan §8.1 list: the renderer moves the cursor up one line
	// with Reverse Index when that is shorter than CUU (ultraviolet
	// terminal_renderer.go L1656-1658, ansi.ReverseIndex); found by the
	// slice-4 CLI tests (Home after moving down).
	{"cursor up one line (RI, reverse index)", regexp.MustCompile(`^\x1bM$`)},
	// QA-V63: sequences the renderer chooses from the terminal capabilities
	// it derives from TERM (ultraviolet terminal_renderer.go, capability
	// flags: TERM unset or empty selects insert mode; kitty, wezterm and
	// alacritty select REP). All are cursor or editing control of text the
	// renderer itself wrote; none sets a mode other than IRM, writes a
	// title, clipboard or hyperlink, or asks for a reply.
	{"insert mode (IRM, mode 4) set/reset", regexp.MustCompile(`^\x1b\[4[hl]$`)},
	{"insert characters (ICH)", regexp.MustCompile(`^\x1b\[[0-9]*@$`)},
	{"repeat the preceding character (REP)", regexp.MustCompile(`^\x1b\[[0-9]*b$`)},
	{"cursor forward/backward tabulation (CHT, CBT)", regexp.MustCompile(`^\x1b\[[0-9]*[IZ]$`)},
	// QA-V64: the scroll optimizer, which Bubble Tea enables on every OS
	// except Windows (cursed_renderer.go L727), moves screen lines with
	// these (ultraviolet terminal_renderer_hardscroll.go L77-226); repeated
	// RI is the RI entry above, once per ESC M. Not observable on Windows.
	{"scrolling region (DECSTBM)", regexp.MustCompile(`^\x1b\[([0-9]+(;[0-9]+)?)?r$`)},
	{"scroll up/down (SU, SD)", regexp.MustCompile(`^\x1b\[[0-9]*[ST]$`)},
	{"insert/delete lines (IL, DL)", regexp.MustCompile(`^\x1b\[[0-9]*[LM]$`)},
	{"DA1 request (drainQueryReplies)", regexp.MustCompile(`^\x1b\[0?c$`)},
}

func allowedEscape(seq string) bool {
	return slices.ContainsFunc(allowedEscapes, func(a struct {
		what string
		re   *regexp.Regexp
	}) bool {
		return a.re.MatchString(seq)
	})
}

// checkStream fails the test on any escape sequence outside allowedEscapes
// and on any raw control, format or separator character outside an allowed
// sequence (the renderer's own CR and LF excepted). It returns the
// sequences seen.
func checkStream(t *testing.T, b []byte) []string {
	t.Helper()
	seen, err := scanStream(b)
	if err != nil {
		t.Fatal(err)
	}
	return seen
}

func scanStream(b []byte) ([]string, error) {
	var seen []string
	for i := 0; i < len(b); {
		c := b[i]
		if c == 0x1b {
			seq, n := escapeAt(b[i:])
			if strings.HasPrefix(seq, "\x1b]") {
				return seen, fmt.Errorf("OSC sequence in the stream at %d: %q", i, seq)
			}
			if !allowedEscape(seq) {
				return seen, fmt.Errorf("escape sequence not in the allowlist at %d: %q", i, seq)
			}
			if !slices.Contains(seen, seq) {
				seen = append(seen, seq)
			}
			i += n
			continue
		}
		r, size := utf8.DecodeRune(b[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			return seen, fmt.Errorf("invalid UTF-8 byte 0x%02x at %d (e.g. a raw C1 CSI 0x9b)", c, i)
		case r == '\r' || r == '\n':
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			return seen, fmt.Errorf("raw control character %U at %d", r, i)
		case unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp):
			return seen, fmt.Errorf("raw format or separator character %U at %d", r, i)
		}
		i += size
	}
	return seen, nil
}

// escapeAt returns the escape sequence starting at b[0] == ESC: a CSI
// (ESC [ parameters intermediates final), an OSC up to BEL or ST, or ESC and
// one byte.
func escapeAt(b []byte) (string, int) {
	if len(b) < 2 {
		return string(b), len(b)
	}
	switch b[1] {
	case '[':
		for j := 2; j < len(b); j++ {
			if b[j] >= 0x40 && b[j] <= 0x7e {
				return string(b[:j+1]), j + 1
			}
		}
		return string(b), len(b)
	case ']':
		for j := 2; j < len(b); j++ {
			if b[j] == 0x07 || (b[j] == 0x1b && j+1 < len(b) && b[j+1] == '\\') {
				return string(b[:j+1]), j + 1
			}
		}
		return string(b), len(b)
	}
	return string(b[:2]), 2
}

// hostileFixture is the AC-19 set: OSC title, CSI color and clear-screen,
// CR, LF, TAB, DEL, U+0085, U+009B, U+202E, U+200B, U+2028, U+2029 in names
// and descriptions, plus a name whose U+202E escape is cut by the clip at
// 40 columns.
func hostileFixture() []model.RepoSnapshot {
	budget := 40 - 1 - displayWidth(truncationMark)
	cutName := strings.Repeat("a", budget-6-3) + "\u202etail" // the escape starts 3 columns before the limit
	return []model.RepoSnapshot{
		{ID: 1, Name: "osc\x1b]0;PWNED\atitle", Owner: viewOwner, Visibility: "PUBLIC", Description: "\x1b]0;PWNED\a\x1b]8;;https://evil\a"},
		{ID: 2, Name: "csi\x1b[31mred\x1b[2J", Owner: viewOwner, Visibility: "PUBLIC", Description: "\x1b[31;5mblink\x1b[2Jclear\x1b[H"},
		{ID: 3, Name: "cr\roverwrite", Owner: viewOwner, Visibility: "PUBLIC", Description: "line\nbreak\ttab\a\a"},
		{ID: 4, Name: "del\x7fnel\u0085c1\u009b", Owner: viewOwner, Visibility: "PUBLIC", Description: "c1 \u009b31m"},
		{ID: 5, Name: "bidi\u202eevil", Owner: viewOwner, Visibility: "PUBLIC", Description: "zw\u200bsp\u2028ls\u2029ps"},
		{ID: 6, Name: cutName, Owner: viewOwner, Visibility: "PUBLIC", Description: "\u202e"},
		{ID: 7, Name: "invalid\xff\xfe", Owner: viewOwner, Visibility: "\x1b[2J", Description: "\xc2"},
	}
}

// AC-19 (V part), NFR-08: no fixture control byte reaches the stream raw;
// every escape sequence is the view's own (allowlist); each repository is
// one row; the counter is correct; at 40 columns a clip inside a visible
// escape leaves ASCII only and the line fits.
//
// QA-V63: it runs under every TERM of termMatrix, because the renderer
// picks some sequences from TERM.
//
// QA-V69: the TERM pin (pinTerm) and the matrix must take effect, so the
// TERM-dependent allowlist entries are really exercised: REP (chosen only
// for kitty, wezterm and alacritty) must appear under those TERM values,
// and in at least one run. If the pin were dropped or the matrix shrunk,
// this fails. (Insert mode, chosen with TERM unset, depends on frame timing
// and is not asserted.)
func TestViewHostileText(t *testing.T) {
	rep := allowlistEntry(t, "repeat the preceding character (REP)")
	sawREP := false
	for _, term := range termMatrix {
		for _, w := range []int{40, 80} {
			t.Run(fmt.Sprintf("TERM=%q/%d columns", term, w), func(t *testing.T) {
				seen := testViewHostileText(t, term, w)
				hasREP := slices.ContainsFunc(seen, rep.MatchString)
				sawREP = sawREP || hasREP
				if (term == "kitty" || term == "wezterm" || term == "alacritty") && !hasREP {
					t.Fatalf("TERM=%s: no REP in the stream: %q", term, seen)
				}
			})
		}
	}
	if !sawREP {
		t.Fatal("no run of the TERM matrix exercised REP: the TERM pin or the matrix has no effect")
	}
}

func testViewHostileText(t *testing.T, term string, w int) []string {
	entries := hostileFixture()
	// Many plain entries after the hostile ones exercise scrolling.
	entries = append(entries, viewMany(150)...)
	r := startViewWith(t, entries, w, 24, viewSetup{term: term})
	s := r.probe()
	assertFits(t, s, w, 24)
	if got := len(rows(s.view)); got != 24-4 {
		t.Fatalf("%d entry rows on a 24-line view, want 20\n%s", got, s.view)
	}
	for i, x := range rows(s.view)[:7] {
		if strings.ContainsAny(x.line, "\x1b\r\n\t\a\x7f\u0085\u009b\u202e\u200b\u2028\u2029") {
			t.Fatalf("raw control in row %d: %q", i, x.line)
		}
	}
	if w == 40 {
		cut := rows(s.view)[5].line
		if !strings.HasSuffix(cut, "\\u2"+truncationMark) || displayWidth(cut) > 39 {
			t.Fatalf("clip inside the escape: %q (%d columns)", cut, displayWidth(cut))
		}
	}
	if w == 80 {
		want := "> [ ] osc\\x1b]0;PWNED\\x07title"
		if !strings.HasPrefix(rows(s.view)[0].line, want) {
			t.Fatalf("row 1 = %q, want the visible escapes", rows(s.view)[0].line)
		}
	}
	// Toggle the hostile entries, filter, scroll to the end and back,
	// leaving the renderer time to draw a frame after each step so the
	// stream holds its updates, not only the last frame.
	frame := func(msgs ...tea.Msg) {
		r.send(msgs...)
		r.probe()
		time.Sleep(40 * time.Millisecond)
	}
	for range 7 {
		frame(keySpace, keyDown)
	}
	frame(typed("o")...)
	frame(keyCtrlU)
	frame(keyEnd)
	frame(keyPgUp)
	frame(keyUp)
	frame(keyHome)
	frame(keyDown)
	s = r.probe()
	if c := counterLine(s.view); c != fmt.Sprintf("7 selected of %d", len(entries)) {
		t.Fatalf("counter = %q", c)
	}
	r.send(tea.WindowSizeMsg{Width: w + 1, Height: 10})
	r.probe()
	r.send(keyCtrlC)
	if res := r.wait(); res.ending != endingCancel {
		t.Fatalf("ending %v", res.ending)
	}
	seen := checkStream(t, r.out.bytes())
	t.Logf("escape sequences seen: %q", seen)
	if !slices.Contains(seen, "\x1b[?2004h") || !slices.Contains(seen, "\x1b[?1049h") {
		t.Fatalf("bracketed paste or alternate screen not enabled: %q", seen)
	}
	for _, q := range seen {
		if strings.Contains(q, "?1000") || strings.Contains(q, "?1002") || strings.Contains(q, "?1003") ||
			strings.Contains(q, "?1006") || strings.Contains(q, "?1004") {
			t.Fatalf("mouse or focus reporting sequence: %q", q)
		}
	}
	return seen
}

// The stream checker itself catches what it must (it is the AC-19 oracle).
func TestCheckStreamRejects(t *testing.T) {
	for _, bad := range []string{
		"\x1b]0;PWNED\a", "\x1b[31m", "\x1b[?1000h", "a\x07b", "a\x7fb", "\xc2\x9b",
		"\xe2\x80\xae", "\xe2\x80\x8b", "\xe2\x80\xa8", "\xe2\x80\xa9", "\x9b", "\t",
	} {
		if _, err := scanStream([]byte(bad)); err == nil {
			t.Errorf("scanStream accepted %q", bad)
		}
	}
}

// allowlistEntry returns the allowlist entry described as what.
func allowlistEntry(t *testing.T, what string) *regexp.Regexp {
	t.Helper()
	for _, a := range allowedEscapes {
		if a.what == what {
			return a.re
		}
	}
	t.Fatalf("no allowlist entry %q", what)
	return nil
}

// QA-V63, QA-V64: each entry added for the TERM-dependent and scroll
// sequences matches its intended form only, and no allowlist entry lets
// through a sequence that sets another mode, writes a title, clipboard or
// hyperlink, or asks for a reply.
func TestAllowlistAddedEntriesAreNarrow(t *testing.T) {
	for _, c := range []struct {
		what     string
		accept   []string
		rejected []string
	}{
		{"insert mode (IRM, mode 4) set/reset", []string{"\x1b[4h", "\x1b[4l"},
			[]string{"\x1b[4", "\x1b[14h", "\x1b[4;20h", "\x1b[?4h", "\x1b[20h", "\x1b[4m"}},
		{"insert characters (ICH)", []string{"\x1b[@", "\x1b[3@"}, []string{"\x1b[?3@", "\x1b[3;1@", "\x1b[3 @"}},
		{"repeat the preceding character (REP)", []string{"\x1b[b", "\x1b[28b"}, []string{"\x1b[?5b", "\x1b[5;1b", "\x1b[5c"}},
		{"cursor forward/backward tabulation (CHT, CBT)", []string{"\x1b[I", "\x1b[2I", "\x1b[Z", "\x1b[3Z"},
			[]string{"\x1b[?2I", "\x1b[1;2Z", "\x1b[2i"}},
		{"scrolling region (DECSTBM)", []string{"\x1b[r", "\x1b[5r", "\x1b[1;24r"},
			[]string{"\x1b[?1r", "\x1b[1;2;3r", "\x1b[;5r", "\x1b[1;r", "\x1b[1:2r"}},
		{"scroll up/down (SU, SD)", []string{"\x1b[S", "\x1b[2S", "\x1b[T", "\x1b[3T"},
			[]string{"\x1b[?2S", "\x1b[1;2T", "\x1b[>1T", "\x1b[2s"}},
		{"insert/delete lines (IL, DL)", []string{"\x1b[L", "\x1b[4L", "\x1b[M", "\x1b[2M"},
			[]string{"\x1b[?2L", "\x1b[1;2M", "\x1bM2", "\x1b[2m1"}},
		{"cursor up one line (RI, reverse index)", []string{"\x1bM"}, []string{"\x1bMM", "\x1bD", "\x1bE"}},
	} {
		re := allowlistEntry(t, c.what)
		for _, s := range c.accept {
			if !re.MatchString(s) {
				t.Errorf("%s: %q not matched", c.what, s)
			}
		}
		for _, s := range c.rejected {
			if re.MatchString(s) {
				t.Errorf("%s: %q matched", c.what, s)
			}
		}
	}
	for _, s := range []string{
		"\x1b]0;title\x07", "\x1b]52;c;ZGF0YQ==\x07", "\x1b]8;;https://evil\x07", // title, clipboard, hyperlink
		"\x1b[?1000h", "\x1b[?1004h", "\x1b[?1006h", "\x1b[20h", "\x1b[12h", // mouse, focus, LNM, SRM
		"\x1b[6n", "\x1b[5n", "\x1b[>c", "\x1b[=c", "\x1b[18t", "\x1b[14t", "\x1b[?1$p", // replies
		"\x1b[31m", "\x1b[2;1;5m", "\x1bc", "\x1bP+q544e\x1b\\", "\x1b[?1049s", // color, reset, DCS
	} {
		if allowedEscape(s) {
			t.Errorf("%q is allowlisted", s)
		}
	}
}
