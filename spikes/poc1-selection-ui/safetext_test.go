package main

import (
	"fmt"
	"strings"
	"testing"
)

// vis returns the visible escape Sanitize emits for a format/bidi rune,
// i.e. a backslash, 'u' and four hex digits.
func vis(cp rune) string { return fmt.Sprintf("%cu%04x", '\\', cp) }

func TestSanitize(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain-name", "plain-name"},
		{"Café ñ 日本", "Café ñ 日本"},
		{"a\x1b[31mb", `a\x1b[31mb`},
		{"t\x1b]0;x\x07", `t\x1b]0;x\x07`},
		{"l1\r\nl2", `l1\r\nl2`},
		{"tab\there", `tab\there`},
		{"del\x7f", `del\x7f`},
		{"c1\u009b31m", `c1\x9b31m`},
		{"rlo\xe2\x80\xaeexe", "rlo" + vis(0x202e) + "exe"},
		{"iso\xe2\x81\xa6x\xe2\x81\xa9", "iso" + vis(0x2066) + "x" + vis(0x2069)},
		{"zw\xe2\x80\x8b", "zw" + vis(0x200b)},
		{"bom\xef\xbb\xbf", "bom" + vis(0xfeff)},
		{"ls\xe2\x80\xa8ps\xe2\x80\xa9", "ls" + vis(0x2028) + "ps" + vis(0x2029)},
		{"bad\xff", "bad\xef\xbf\xbd"}, // U+FFFD replacement character
	}
	for _, c := range cases {
		if got := string(Sanitize(c.in)); got != c.want {
			t.Errorf("Sanitize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSanitizeAllFixturesSingleLineAndInert(t *testing.T) {
	for _, r := range Fixtures(nRepos) {
		for _, s := range []string{string(Sanitize(r.Name)), string(Sanitize(r.Description))} {
			for _, ch := range s {
				if ch < 0x20 || ch == 0x7f || (ch >= 0x80 && ch <= 0x9f) || ch == 0x202e {
					t.Fatalf("repo %d: control rune %U left in %q", r.ID, ch, s)
				}
			}
			if strings.ContainsAny(s, "\r\n") {
				t.Fatalf("repo %d: newline left", r.ID)
			}
		}
	}
}

func TestFixtures(t *testing.T) {
	repos := Fixtures(nRepos)
	if len(repos) != 200 {
		t.Fatalf("got %d fixtures", len(repos))
	}
	seen := map[string]bool{}
	for i, r := range repos {
		if r.ID != i+1 {
			t.Fatalf("ID %d at %d", r.ID, i)
		}
		if seen[string(Sanitize(r.Name))] {
			t.Fatalf("duplicate sanitized name %q", r.Name)
		}
		seen[string(Sanitize(r.Name))] = true
	}
}

func TestStripControls(t *testing.T) {
	if got := stripControls("ca\nl\x1b[2Jc\xe2\x80\xae\xff"); got != "cal[2Jc" {
		t.Fatalf("got %q", got)
	}
}
