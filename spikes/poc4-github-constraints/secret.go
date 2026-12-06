// Copied from spikes/poc2-auth-keyring (PoC-2) for self-containment. Throwaway.
package main

import (
	"fmt"
	"io"
	"strings"
	"unicode"
)

// redacted is what every formatting path prints instead of a secret value.
const redacted = "[REDACTED]"

// Secret holds a credential (access token, refresh token, device code).
// Every formatting path (fmt verbs, String, GoString, JSON) prints a redacted
// placeholder. The raw value is only reachable through Reveal, which is called
// in exactly three places: the Authorization header, the token-endpoint form
// body and the keyring wire format.
//
// Limitation: Go strings are immutable, so "deleting from memory" means
// dropping every reference; the bytes cannot be reliably zeroed.
type Secret struct{ v string }

func NewSecret(s string) Secret { return Secret{v: s} }

func (s Secret) Reveal() string { return s.v }
func (s Secret) Empty() bool    { return s.v == "" }

func (Secret) String() string               { return redacted }
func (Secret) GoString() string             { return redacted }
func (Secret) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, redacted) }
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
func (Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// sanitize makes server-provided text safe to print on a terminal: control
// characters (C0, C1, DEL), bidi controls and zero-width characters are
// replaced, and the length is capped. Spike-level stand-in for ADR-0002 SafeText.
func sanitize(s string) string {
	const maxLen = 300
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= maxLen {
			b.WriteString("...")
			break
		}
		switch {
		case r == unicode.ReplacementChar:
			b.WriteRune('?')
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			fmt.Fprintf(&b, "\\x%02x", r)
		case (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) ||
			(r >= 0x2066 && r <= 0x2069) || r == 0xfeff:
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
		n++
	}
	return b.String()
}
