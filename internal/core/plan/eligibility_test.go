package plan

import "testing"

func TestSkip(t *testing.T) { // BR-13 and its precedence, AC-04 (preview and revalidation rule)
	toPublic, toPrivate := ChangeVisibility(Public), ChangeVisibility(Private)
	cases := []struct {
		name           string
		op             Operation
		visibility     string
		fork, archived bool
		want           SkipReason
		text           string
	}{
		{"eligible to private", toPrivate, "PUBLIC", false, false, NotSkipped, ""},
		{"eligible to public", toPublic, "PRIVATE", false, false, NotSkipped, ""},
		{"already public, listing casing", toPublic, "PUBLIC", false, false, SkipAlreadyPublic, "already public"},
		{"already private, read casing", toPrivate, "private", false, false, SkipAlreadyPrivate, "already private"},
		{"fork", toPrivate, "PUBLIC", true, false, SkipFork, "fork: visibility cannot be changed"},
		{"archived", toPublic, "PRIVATE", false, true, SkipArchived, "archived"},
		{"fork and archived", toPrivate, "PUBLIC", true, true, SkipFork, "fork: visibility cannot be changed"},
		{"in target and fork", toPublic, "public", true, false, SkipAlreadyPublic, "already public"},
		{"in target and archived", toPrivate, "PRIVATE", false, true, SkipAlreadyPrivate, "already private"},
		{"all three", toPrivate, "PRIVATE", true, true, SkipAlreadyPrivate, "already private"},
		{"delete: fork and archived", Delete(), "PUBLIC", true, true, NotSkipped, ""},
		{"delete with copy: fork and archived", DeleteWithCopy("d"), "PRIVATE", true, true, NotSkipped, ""},
		{"unset operation", Operation{}, "PUBLIC", true, true, NotSkipped, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Skip(tc.op, tc.visibility, tc.fork, tc.archived)
			if got != tc.want || got.String() != tc.text {
				t.Errorf("Skip = %d %q, want %d %q", int(got), got, int(tc.want), tc.text)
			}
		})
	}
}
