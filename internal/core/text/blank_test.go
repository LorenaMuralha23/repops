package text

import (
	"strings"
	"testing"
)

func TestIsBlank(t *testing.T) { // UC-02 S-7: the "no description" test runs on the raw text
	blank := []string{"", " ", "   ", "\t", " \t\x1b \U0000200B\U0000202E ", "\r\n", "\x00\x7f\U00000085\U0000009B",
		"\U00002028\U00002029", "\U0000FEFF", "　"}
	for _, s := range blank {
		if !IsBlank(s) {
			t.Errorf("IsBlank(%q) = false, want true", s)
		}
	}
	notBlank := []string{"x", "  text  ", "\x1b[2J", "\U0001F600", "\U0000200Da", "\xff", "-", " x"}
	for _, s := range notBlank {
		if IsBlank(s) {
			t.Errorf("IsBlank(%q) = true, want false", s)
		}
	}
}

func TestTrimSpace(t *testing.T) { // UC-02 S-7: the sanitized description is trimmed
	cases := []struct{ in, want string }{
		{"  text  ", "text"},
		{"　text ", "text"},
		{"\ttext", `\ttext`}, // TAB is neutralized (escaped) before trimming, so it stays visible
		{"a  b", "a  b"},
		{"   ", ""},
		{" \x1b[2J ", `\x1b[2J`},
	}
	for _, tc := range cases {
		got := Sanitize(tc.in).TrimSpace()
		if got.String() != tc.want {
			t.Errorf("Sanitize(%q).TrimSpace() = %q, want %q", tc.in, got, tc.want)
		}
		if strings.ContainsAny(got.String(), "\x1b\t\r\n") {
			t.Errorf("trimmed text %q holds a control character", got)
		}
	}
}
