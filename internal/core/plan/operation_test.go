package plan

import "testing"

func TestOperationConstructors(t *testing.T) { // UC-06 §4.1, S-1
	var unset Operation
	if unset.Kind() != KindUnset || unset.Target() != 0 || unset.Folder() != "" {
		t.Fatalf("zero value = %+v, want unset", unset)
	}
	cases := []struct {
		name   string
		op     Operation
		kind   Kind
		target Visibility
		folder string
	}{
		{"to public", ChangeVisibility(Public), KindChangeVisibility, Public, ""},
		{"to private", ChangeVisibility(Private), KindChangeVisibility, Private, ""},
		{"delete", Delete(), KindDelete, 0, ""},
		{"delete with copy", DeleteWithCopy("dir"), KindDeleteWithCopy, 0, "dir"},
		{"no target", ChangeVisibility(0), KindUnset, 0, ""},
		{"unknown target", ChangeVisibility(Visibility(3)), KindUnset, 0, ""},
		{"copy without a folder", DeleteWithCopy(""), KindUnset, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.op.Kind() != tc.kind || tc.op.Target() != tc.target || tc.op.Folder() != tc.folder {
				t.Errorf("got (%v, %v, %q), want (%v, %v, %q)", tc.op.Kind(), tc.op.Target(), tc.op.Folder(),
					tc.kind, tc.target, tc.folder)
			}
		})
	}
}

// The execution refuses an operation that differs from the confirmed one,
// "including target and folder" (plan §3), by comparing the values.
func TestOperationEquality(t *testing.T) {
	ops := []Operation{{}, ChangeVisibility(Public), ChangeVisibility(Private), Delete(),
		DeleteWithCopy("a"), DeleteWithCopy("b")}
	for i, a := range ops {
		for j, b := range ops {
			if (a == b) != (i == j) {
				t.Errorf("operation %d == operation %d is %v", i, j, a == b)
			}
		}
	}
}
