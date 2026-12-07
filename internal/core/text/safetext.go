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
		case isControl(r):
			fmt.Fprintf(&b, `\x%02x`, r)
		case isFormatOrSeparator(r):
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

// IsNeutralized reports whether Sanitize replaces r with a visible escape:
// a C0 or C1 control character (including TAB, LF, CR), DEL, a Unicode
// format control (category Cf) or a line or paragraph separator (UC-02 §3).
// The UC-03 filter uses it to drop these characters instead (UC-03 S-5).
func IsNeutralized(r rune) bool { return isControl(r) || isFormatOrSeparator(r) }

// isControl: a C0 or C1 control character, or DEL.
func isControl(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) }

// isFormatOrSeparator: a Unicode format control (category Cf, e.g. bidi
// overrides and zero-width characters) or a line/paragraph separator.
func isFormatOrSeparator(r rune) bool {
	return unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)
}

// IsBlank reports whether raw (untrusted, not yet sanitized) holds only
// white space and characters Sanitize neutralizes, i.e. nothing a reader
// could take as content (UC-02 S-7: "no description"). Invalid UTF-8 is
// content: Sanitize shows it as U+FFFD.
func IsBlank(raw string) bool {
	if !utf8.ValidString(raw) {
		return false
	}
	for _, r := range raw {
		if !unicode.IsSpace(r) && !isControl(r) && !isFormatOrSeparator(r) {
			return false
		}
	}
	return true
}

// TrimSpace returns t without leading and trailing white space (UC-02 S-7).
// Removing white space keeps every SafeText property.
func (t SafeText) TrimSpace() SafeText { return SafeText{s: strings.TrimSpace(t.s)} }

// String returns the sanitized text.
func (t SafeText) String() string { return t.s }

// IsEmpty reports whether the text is empty.
func (t SafeText) IsEmpty() bool { return t.s == "" }
