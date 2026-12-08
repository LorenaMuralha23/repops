package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// AC-10 (W part): the P-5 width function returns fixed values, independent
// of its implementation (plan §5.4, QA-S3-20). None of them is East Asian
// Ambiguous, so RUNEWIDTH_EASTASIAN cannot change them (QA-P3-19).
func TestDisplayWidthOracle(t *testing.T) {
	escape := text.Sanitize("\u202e").String() // the sanitizer's visible escape form
	if escape != "\\u202e" {
		t.Fatalf("Sanitize(U+202E) = %q, want the 6-character ASCII escape", escape)
	}
	for _, c := range []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"\u65e5\u672c\u8a9e", 6}, // Japanese, 3 wide characters
		{"\U0001F600", 2},         // one emoji
		{"e\u0301", 1},            // e + combining acute accent
		{escape, 6},
	} {
		if got := displayWidth(c.in); got != c.want {
			t.Errorf("displayWidth(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// AC-10 (W part): clipping by display width keeps whole clusters, never
// splits a wide character, and adds the mark; the mark's width is taken
// from displayWidth, not assumed (QA-P3-19).
func TestClip(t *testing.T) {
	mw := displayWidth(truncationMark)
	wide := "\u65e5" // 2 columns
	for _, c := range []struct {
		name string
		in   string
		w    int
		want string
	}{
		{"fits", "abc", 3, "abc"},
		{"zero width", "abc", 0, ""},
		{"negative width", "abc", -1, ""},
		{"empty", "", 5, ""},
		{"clipped", "abcdef", 4, "abcdef"[:4-mw] + truncationMark},
		{"wide not split", "ab" + wide + "cd", 2 + mw + 1, "ab" + truncationMark},
		{"wide kept when it fits", "ab" + wide + "cd", 4 + mw, "ab" + wide + truncationMark},
		{"combining kept whole", "xe\u0301yz", 2 + mw, "xe\u0301" + truncationMark},
		{"escape cut leaves ASCII", "ab\\u202e", 5 + mw, "ab\\u2" + truncationMark},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := clip(viewText{s: c.in}, c.w)
			if got != c.want {
				t.Fatalf("clip(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
			}
			if c.w > 0 && displayWidth(got) > c.w {
				t.Fatalf("clip(%q, %d) is %d columns wide", c.in, c.w, displayWidth(got))
			}
		})
	}
	if got := clip(viewText{s: "abc"}, mw-1); mw > 1 && got != "" {
		t.Fatalf("clip narrower than the mark = %q, want empty", got)
	}
}

// A-12: a long filter shows its end, with the mark first.
func TestClipLeft(t *testing.T) {
	mw := displayWidth(truncationMark)
	if got := clipLeft(viewText{s: "abc"}, 3); got != "abc" {
		t.Fatalf("fits: %q", got)
	}
	if got, want := clipLeft(viewText{s: "abcdef"}, 2+mw), truncationMark+"ef"; got != want {
		t.Fatalf("clipLeft = %q, want %q", got, want)
	}
	if got, want := clipLeft(viewText{s: "ab\u65e5"}, 1+mw), truncationMark; got != want {
		t.Fatalf("wide not split: clipLeft = %q, want %q", got, want)
	}
	if got := clipLeft(viewText{s: "abc"}, 0); got != "" {
		t.Fatalf("zero width: %q", got)
	}
}

// viewSources are the files whose string literals reach the view.
var viewSources = []string{"selectrender.go", "selectmodel.go", "width.go", "viewtext.go", "selectrun.go"}

// QA-P3-03, D-7, D-8: every string RepOps adds to the view is ASCII, except
// the truncation mark (and the line separator), so the one-column margin covers every
// ambiguous-width character RepOps adds. Checked over every string literal
// of the view's source files, so a new constant cannot be missed.
func TestViewCopyIsASCII(t *testing.T) {
	fset := token.NewFileSet()
	n := 0
	for _, name := range viewSources {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			v, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatalf("%s: %v", fset.Position(lit.Pos()), err)
			}
			n++
			if v == truncationMark || v == lineBreak {
				return true
			}
			for _, r := range v {
				if r < 0x20 || r > 0x7e {
					t.Errorf("%s: non-ASCII or control character %U in %q", fset.Position(lit.Pos()), r, v)
				}
			}
			return true
		})
	}
	if n < 20 {
		t.Fatalf("only %d string literals found; the check is not looking at the view copy", n)
	}
	if strings.ContainsFunc(truncationMark, func(r rune) bool { return r < 0x80 }) || truncationMark != "\u2026" {
		t.Fatalf("truncation mark = %q, want U+2026 only", truncationMark)
	}
}

// QA-P3-20: layout input is viewText; safe sanitizes, so raw GitHub text
// cannot reach clip unsanitized.
func TestViewTextIsSanitized(t *testing.T) {
	v := safe("a\x1b]0;x\a\u202eb")
	if strings.ContainsAny(v.s, "\x1b\a\u202e") {
		t.Fatalf("safe left a raw control: %q", v.s)
	}
	if got := padRight(fromConst("ab"), 4).s; got != "ab  " {
		t.Fatalf("padRight = %q", got)
	}
	if got := padRight(fromConst("abcdef"), 4).s; got != "abcdef" {
		t.Fatalf("padRight must never cut: %q", got)
	}
	if got := join(number(3), fromConst(viewSelected)).s; got != "3 selected" {
		t.Fatalf("join = %q", got)
	}
}

// QA-V49, plan §5.4, D-7: per cluster, displayWidth is the larger of the
// grapheme width and the wcwidth width. Fixed values for clusters where the
// two methods differ in opposite directions: U+263A U+FE0F (emoji
// presentation: grapheme 2, wcwidth 1) and U+1F44D U+1F3FD (skin-tone
// modifier: grapheme 2, wcwidth 4). Either method alone gives a wrong value.
func TestDisplayWidthPerClusterMax(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{
		{"☺️", 2},
		{"\U0001F44D\U0001F3FD", 4},
		{"a☺️b\U0001F44D\U0001F3FDc", 9},
	} {
		if got := displayWidth(c.in); got != c.want {
			t.Errorf("displayWidth(%+q) = %d, want %d", c.in, got, c.want)
		}
	}
}
