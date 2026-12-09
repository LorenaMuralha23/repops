package ports

import (
	"fmt"
	"io"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Redacted is printed instead of a secret value by every formatting path. It
// is the same mark text.Redact writes.
const Redacted = text.Redacted

// Secret holds a credential value (access token, refresh token, device code).
// Every formatting path (fmt verbs, String, GoString, JSON, text) prints
// Redacted (ADR-0004 item 4, NFR-01). The raw value is reachable only through
// Reveal, which may be called only where the value must leave RepOps: the
// keychain wire format and, from slice 3 on, the HTTP request header or form
// body.
//
// Keep Secret in exported struct fields: fmt cannot call methods on values in
// unexported fields, so it would print them raw.
//
// Limitation: Go strings are immutable, so "discarding" a secret means
// dropping every reference; its bytes cannot be reliably zeroed.
type Secret struct{ v string }

// NewSecret wraps a credential value.
func NewSecret(value string) Secret { return Secret{v: value} }

// Reveal returns the raw value. Never pass it to output, logs or errors.
func (s Secret) Reveal() string { return s.v }

// IsEmpty reports whether the secret holds no value.
func (s Secret) IsEmpty() bool { return s.v == "" }

func (Secret) String() string               { return Redacted }
func (Secret) GoString() string             { return Redacted }
func (Secret) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, Redacted) }
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + Redacted + `"`), nil }
func (Secret) MarshalText() ([]byte, error) { return []byte(Redacted), nil }
