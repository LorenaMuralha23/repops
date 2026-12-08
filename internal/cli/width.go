package cli

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// truncationMark ends (or, for the filter, starts) a clipped line (UC-03
// plan §5.4, P-5). It is U+2026, the only non-ASCII character RepOps adds to
// the view (plan §5.3); GitHub names are ASCII, so it cannot be part of one.
const truncationMark = "\u2026"

// displayWidth is RepOps' documented width function (UC-03 P-5, plan §5.4):
// the sum over the grapheme clusters of s of the larger of the cluster's
// grapheme width and its wcwidth width, both from x/ansi. Bubble Tea's
// renderer measures with wcwidth by default and with grapheme widths when
// the terminal reports Unicode core mode 2027; taking the larger of the two
// per cluster keeps a line within the terminal width under either method.
// s is plain text (no escape sequence), as every view line is.
func displayWidth(s string) int {
	w := 0
	for s != "" {
		cluster, gw := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		if cluster == "" { // defensive: never loop without progress
			break
		}
		w += max(gw, ansi.StringWidthWc(cluster))
		s = s[len(cluster):]
	}
	return w
}

// clusters splits s into grapheme clusters with their display widths.
func clusters(s string) (parts []string, widths []int) {
	for s != "" {
		cluster, _ := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		if cluster == "" {
			break
		}
		parts = append(parts, cluster)
		widths = append(widths, displayWidth(cluster))
		s = s[len(cluster):]
	}
	return parts, widths
}

// clip returns v if it fits in w columns. Otherwise it keeps whole grapheme
// clusters from the start while they fit in w minus the mark's width and
// appends truncationMark: a cluster that would cross the limit is dropped
// whole, so a wide character is never split. w <= 0, or w narrower than the
// mark, gives "". v holds no escape sequence (viewText), so nothing can be
// cut into a raw control character (AC-19).
func clip(v viewText, w int) string {
	if w <= 0 {
		return ""
	}
	if displayWidth(v.s) <= w {
		return v.s
	}
	budget := w - displayWidth(truncationMark)
	if budget < 0 {
		return ""
	}
	parts, widths := clusters(v.s)
	var b strings.Builder
	used := 0
	for i, p := range parts {
		if used+widths[i] > budget {
			break
		}
		b.WriteString(p)
		used += widths[i]
	}
	return b.String() + truncationMark
}

// clipLeft is clip from the other end: it keeps the end of v and puts the
// mark first, so the last typed characters of a long filter stay visible
// (plan A-12).
func clipLeft(v viewText, w int) string {
	if w <= 0 {
		return ""
	}
	if displayWidth(v.s) <= w {
		return v.s
	}
	budget := w - displayWidth(truncationMark)
	if budget < 0 {
		return ""
	}
	parts, widths := clusters(v.s)
	used, start := 0, len(parts)
	for i := len(parts) - 1; i >= 0; i-- {
		if used+widths[i] > budget {
			break
		}
		used += widths[i]
		start = i
	}
	return truncationMark + strings.Join(parts[start:], "")
}
