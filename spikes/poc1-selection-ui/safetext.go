package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SafeText is a string that has been sanitized for terminal display (NFR-08).
// It is a spike-level stand-in for the SafeText type in ADR-0002: it contains
// no C0/C1 control characters (ESC, CR, LF, ...), no DEL, and no Unicode
// format/bidi controls (category Cf, e.g. U+202E) or line/paragraph separators.
// Every such rune is replaced by a visible escape (\x1b, \n, backslash-u-202e), so the
// text renders inert and always occupies a single line.
type SafeText string

// Sanitize converts untrusted text into SafeText.
func Sanitize(s string) SafeText {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\xef\xbf\xbd") // U+FFFD
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			fmt.Fprintf(&b, `\x%02x`, r)
		case unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return SafeText(b.String())
}

// stripControls removes (rather than escapes) control and format characters.
// Used for user-typed or pasted filter input, where a visible escape would be
// confusing and a control character can never be part of a repository name.
func stripControls(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) ||
			unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}
