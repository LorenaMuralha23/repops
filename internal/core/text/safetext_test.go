package text

import (
	"fmt"
	"strings"
	"testing"
	"unicode"
)

// uesc builds the visible escape the sanitizer emits for a format rune
// (backslash, "u", four hex digits).
func uesc(hex string) string { return "\\" + "u" + hex }

func TestSanitizeEscapesControlAndFormatCharacters(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"plain ASCII is unchanged", "WDJB-MJHT", "WDJB-MJHT"},
		{"non-ASCII letters are unchanged", "Ol\U000000E1, \U00004E16\U0000754C \U00002014 ok", "Ol\U000000E1, \U00004E16\U0000754C \U00002014 ok"},
		{"empty", "", ""},
		{"ANSI CSI clear screen", "a\x1b[2Jb", `a\x1b[2Jb`},
		{"OSC hyperlink with BEL", "\x1b]8;;https://evil.example\x07x", `\x1b]8;;https://evil.example\x07x`},
		{"CR and LF", "line1\r\nline2", `line1\r\nline2`},
		{"tab", "a\tb", `a\tb`},
		{"NUL and DEL", "a\x00b\x7fc", `a\x00b\x7fc`},
		{"C1 control CSI U+009B", "a\U0000009B2Jb", `a\x9b2Jb`},
		{"bidi override U+202E", "abc\U0000202Etxt.exe", "abc" + uesc("202e") + "txt.exe"},
		{"bidi isolate U+2066", "x\U00002066y", "x" + uesc("2066") + "y"},
		{"zero width joiner U+200D (format)", "a\U0000200Db", "a" + uesc("200d") + "b"},
		{"BOM U+FEFF (format)", "\U0000FEFFhi", uesc("feff") + "hi"},
		{"line separator U+2028", "a\U00002028b", "a" + uesc("2028") + "b"},
		{"paragraph separator U+2029", "a\U00002029b", "a" + uesc("2029") + "b"},
		{"invalid UTF-8 becomes U+FFFD", "a\xffb", "a\U0000FFFDb"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sanitize(tc.in).String(); got != tc.want {
				t.Fatalf("Sanitize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// NFR-08 / AC-09: whatever the input, the output holds no rune with a
// terminal or layout effect and stays on one line.
func TestSanitizeOutputHasNoControlEffect(t *testing.T) {
	var all strings.Builder
	for r := rune(0); r <= 0x3000; r++ {
		all.WriteRune(r)
	}
	// Tag characters and interlinear annotation controls (format, Cf).
	all.WriteString("\U000E0001\U000E007F\U0000FFF9\U0000FFFB")
	out := Sanitize(all.String()).String()
	for _, r := range out {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) ||
			unicode.Is(unicode.Zp, r) {
			t.Fatalf("output still contains U+%04X", r)
		}
	}
	if strings.ContainsAny(out, "\r\n\x1b") {
		t.Fatal("output contains CR, LF or ESC")
	}
}

func TestSafeTextFormatsAsItsSanitizedValue(t *testing.T) {
	s := Sanitize("x\x1b[31my")
	for _, verb := range []string{"%v", "%s"} {
		if got := fmt.Sprintf(verb, s); got != `x\x1b[31my` {
			t.Errorf("%s = %q", verb, got)
		}
	}
	var zero SafeText
	if zero.String() != "" || !zero.IsEmpty() || Sanitize("a").IsEmpty() {
		t.Fatal("zero value or IsEmpty is wrong")
	}
}

// UC-03 S-5: IsNeutralized is exactly the set of runes Sanitize escapes, so
// the filter drops what the view would otherwise show as an escape.
func TestIsNeutralizedMatchesSanitize(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if r >= 0xd800 && r <= 0xdfff { // surrogates are not valid runes in a Go string
			continue
		}
		escaped := Sanitize(string(r)).String() != string(r)
		if got := IsNeutralized(r); got != escaped {
			t.Fatalf("IsNeutralized(U+%04X) = %v, but Sanitize escapes it: %v", r, got, escaped)
		}
	}
	for _, r := range []rune{'\t', '\n', '\r', 0x1b, 0x7f, 0x9b, 0x200b, 0x202e, 0x2066, 0xfeff, 0x2028, 0x2029} {
		if !IsNeutralized(r) {
			t.Errorf("IsNeutralized(U+%04X) = false, want true", r)
		}
	}
	for _, r := range []rune{' ', 'a', '-', 0xe9, 0x65e5, 0x1f600, 0xa0, 0xe000, 0xfffd} {
		if IsNeutralized(r) {
			t.Errorf("IsNeutralized(U+%04X) = true, want false", r)
		}
	}
}
