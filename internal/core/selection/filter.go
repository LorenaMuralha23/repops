package selection

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// MaxFilterLen is the filter's limit in code points: GitHub's maximum
// repository name length (UC-03 S-5).
const MaxFilterLen = 100

// acceptFilterRune reports whether r may enter the filter (UC-03 S-5): it is
// dropped when Sanitize would escape it (text.IsNeutralized) or when it is
// not printable. unicode.IsPrint accepts the ASCII space and rejects
// unassigned code points, private use (e.g. U+E000), non-ASCII spaces (e.g.
// U+00A0, U+3000) and noncharacters.
func acceptFilterRune(r rune) bool {
	return !text.IsNeutralized(r) && unicode.IsPrint(r)
}

// appendFilter returns filter with the accepted runes of input appended,
// stopping at MaxFilterLen code points; extra input is ignored. Invalid UTF-8
// bytes are dropped.
func appendFilter(filter, input string) string {
	n := utf8.RuneCountInString(filter)
	var b strings.Builder
	b.WriteString(filter)
	for i := 0; i < len(input) && n < MaxFilterLen; {
		r, size := utf8.DecodeRuneInString(input[i:])
		i += size
		if r == utf8.RuneError && size == 1 {
			continue // invalid input byte
		}
		if !acceptFilterRune(r) {
			continue
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// dropLastRune removes the filter's last code point (Backspace, UC-03 S-5).
func dropLastRune(filter string) string {
	if filter == "" {
		return ""
	}
	_, size := utf8.DecodeLastRuneInString(filter)
	return filter[:len(filter)-size]
}

// matches reports whether name contains filter as a substring, ignoring
// ASCII case only (A-Z equals a-z); any other character compares exactly
// (UC-03 S-5). It runs on the raw name as listed. The empty filter matches
// every name.
func matches(name, filter string) bool {
	return strings.Contains(asciiLower(name), asciiLower(filter))
}

// asciiLower maps A-Z to a-z and leaves every other byte unchanged, so
// non-ASCII text (and invalid UTF-8) is never altered.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}
