package cli

import (
	"strconv"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// viewText is text that may be laid out in the selection view (UC-03 plan
// §5.4, QA-P3-20). Its field is unexported, so a raw GitHub string cannot
// reach the layout or clip without passing through text.Sanitize: a viewText
// is built only from a text.SafeText (fromSafe, safe), from a viewConst (a
// constant of this package), from a number, or by joining and padding other
// viewText values. It therefore never holds a control, format or separator
// character, and clipping it can never cut an escape sequence.
type viewText struct{ s string }

// viewConst is RepOps' own copy for the view. Untyped string constants
// convert to it implicitly; a string variable does not, so raw text needs an
// explicit conversion that a review can see (AC-24).
type viewConst string

// fromSafe lays out sanitized text.
func fromSafe(t text.SafeText) viewText { return viewText{s: t.String()} }

// safe sanitizes s and lays it out. Sanitize is idempotent, so it may also
// wrap the output of the "repops list" formatting helpers, which already
// return sanitized text.
func safe(s string) viewText { return fromSafe(text.Sanitize(s)) }

// fromConst lays out RepOps' own copy.
func fromConst(c viewConst) viewText { return viewText{s: string(c)} }

// number lays out an integer.
func number(n int) viewText { return viewText{s: strconv.Itoa(n)} }

// join concatenates view texts.
func join(parts ...viewText) viewText {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.s)
	}
	return viewText{s: b.String()}
}

// padRight appends spaces until v is w columns wide (displayWidth); text
// already as wide or wider is returned unchanged (never cut here).
func padRight(v viewText, w int) viewText {
	if n := w - displayWidth(v.s); n > 0 {
		return viewText{s: v.s + strings.Repeat(" ", n)}
	}
	return v
}
