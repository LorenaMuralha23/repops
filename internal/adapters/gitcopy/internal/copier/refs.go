package copier

import (
	"bytes"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// errRefList is the one error of the strict grammar: any line that is not
// exactly what git prints makes the whole list unusable (plan §5.5 step 6,
// QA-P5-2). A malformed list is never skipped and never a match.
var errRefList = errors.New("unexpected reference list")

// refList is a parsed reference list: reference name to object ID.
type refList struct {
	refs    map[string]string
	hashLen int // 40 (SHA-1) or 64 (SHA-256); 0 for an empty list
}

// parseRefList reads a complete list of "<oid><sep><refname>" lines.
//
//   - Lines are split on LF; one final LF is the terminator; a single CR as the
//     last byte of a line is removed; nothing else is trimmed.
//   - <oid> is 40 or 64 lower-case hex characters, the same length on every line.
//   - <refname> starts with refs/heads/ or refs/tags/ and holds no space, TAB,
//     control character or NUL.
//   - skipPeeled (the ls-remote side only): a line whose refname ends with ^{}
//     is skipped after it passed the format check. On the other side such a
//     name is malformed.
//   - An empty line, any other line, a duplicate refname (peeled or not) and
//     mixed hash lengths are errors.
func parseRefList(out []byte, sep byte, skipPeeled bool) (refList, error) {
	l := refList{refs: map[string]string{}}
	if len(out) == 0 {
		return l, nil
	}
	out = bytes.TrimSuffix(out, []byte{'\n'})
	peeled := map[string]bool{}
	for _, line := range bytes.Split(out, []byte{'\n'}) {
		line = bytes.TrimSuffix(line, []byte{'\r'})
		i := bytes.IndexByte(line, sep)
		if i != 40 && i != 64 {
			return refList{}, errRefList
		}
		if l.hashLen != 0 && l.hashLen != i {
			return refList{}, errRefList
		}
		oid, name := string(line[:i]), string(line[i+1:])
		for k := 0; k < len(oid); k++ {
			c := oid[k]
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return refList{}, errRefList
			}
		}
		if !validRefName(name) {
			return refList{}, errRefList
		}
		l.hashLen = i
		if strings.HasSuffix(name, "^{}") {
			if !skipPeeled || peeled[name] {
				return refList{}, errRefList
			}
			peeled[name] = true
			continue
		}
		if _, dup := l.refs[name]; dup {
			return refList{}, errRefList
		}
		l.refs[name] = oid
	}
	return l, nil
}

// validRefName: a branch or tag name with no space, TAB, control character or NUL.
func validRefName(name string) bool {
	rest, ok := strings.CutPrefix(name, "refs/heads/")
	if !ok {
		rest, ok = strings.CutPrefix(name, "refs/tags/")
	}
	if !ok || rest == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		if c := name[i]; c <= ' ' || c == 0x7f {
			return false
		}
	}
	return true
}

// maxSummaryNames bounds the names a mismatch summary lists (plan §5.5 step 6).
const maxSummaryNames = 5

// diffRefs compares two lists as bytes, name to object ID, in both directions.
// It returns the empty text when they are equal. The names come from the
// server and the copy: the summary is redacted and sanitized.
func diffRefs(remote, local refList, secrets []string) (text.SafeText, bool) {
	var missing, extra, moved []string
	for n, oid := range remote.refs {
		lo, ok := local.refs[n]
		switch {
		case !ok:
			missing = append(missing, n)
		case lo != oid:
			moved = append(moved, n)
		}
	}
	for n := range local.refs {
		if _, ok := remote.refs[n]; !ok {
			extra = append(extra, n)
		}
	}
	if len(missing)+len(extra)+len(moved) == 0 {
		return text.SafeText{}, true
	}
	sort.Strings(missing)
	sort.Strings(extra)
	sort.Strings(moved)
	var parts []string
	room := maxSummaryNames
	add := func(label string, names []string) {
		if len(names) == 0 || room <= 0 {
			return
		}
		n := min(len(names), room)
		room -= n
		parts = append(parts, label+": "+strings.Join(names[:n], ", "))
	}
	add("missing locally", missing)
	add("not on the remote", extra)
	add("different object", moved)
	if total := len(missing) + len(extra) + len(moved); total > maxSummaryNames {
		parts = append(parts, "and "+strconv.Itoa(total-maxSummaryNames)+" more")
	}
	return text.Sanitize(text.Redact(strings.Join(parts, "; "), secrets)), false
}

// sameHashLength: both lists use the same hash length (an empty list has none).
func sameHashLength(a, b refList) bool {
	return a.hashLen == 0 || b.hashLen == 0 || a.hashLen == b.hashLen
}
