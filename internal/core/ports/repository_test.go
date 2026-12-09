package ports

import "testing"

func TestFlag(t *testing.T) { // UC-06 plan §4.2: an absent value is never "false"
	var zero RepoState
	for name, f := range map[string]Flag{"zero fork": zero.IsFork, "zero archived": zero.IsArchived, "unlisted": Flag(7)} {
		if _, present := f.Value(); present {
			t.Errorf("%s: present, want absent", name)
		}
	}
	for _, v := range []bool{false, true} {
		got, present := FlagOf(v).Value()
		if !present || got != v {
			t.Errorf("FlagOf(%v).Value() = %v, %v", v, got, present)
		}
	}
	if FlagOf(false) == FlagAbsent || FlagAbsent.String() != "FlagAbsent" || Flag(7).String() != "Flag(7)" {
		t.Error("Flag values or names are wrong")
	}
}
