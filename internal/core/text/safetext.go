// Package text holds SafeText, the only form in which untrusted text (from
// GitHub, git or the file system) may reach a renderer (ADR-0002 item 7,
// NFR-08).
package text

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SafeText is text that went through Sanitize. It holds no C0/C1 control
// character (including ESC, CR, LF, TAB, DEL), no Unicode format control
// (category Cf, which includes the bidi overrides and isolates such as
// U+202E) and no line or paragraph separator, so it has no terminal effect
// and always stays on one line.
//
// The field is unexported, so code outside this package can only build a
// SafeText through Sanitize; the zero value is the empty text.
type SafeText struct{ s string }

// Sanitize converts untrusted text into SafeText. Every rune listed on
// SafeText is replaced by a visible escape (for example \x1b, \n or a
// backslash-u escape with four hex digits for U+202E), and invalid UTF-8
// becomes U+FFFD, so the user can still see that something was there.
func Sanitize(raw string) SafeText {
	if !utf8.ValidString(raw) {
		raw = strings.ToValidUTF8(raw, string(utf8.RuneError))
	}
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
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
			if r > 0xffff {
				fmt.Fprintf(&b, `\U%08x`, r)
			} else {
				fmt.Fprintf(&b, "\\"+"u%04x", r)
			}
		default:
			b.WriteRune(r)
		}
	}
	return SafeText{s: b.String()}
}

// String returns the sanitized text.
func (t SafeText) String() string { return t.s }

// IsEmpty reports whether the text is empty.
func (t SafeText) IsEmpty() bool { return t.s == "" }
