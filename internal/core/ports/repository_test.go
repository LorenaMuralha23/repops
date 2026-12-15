package ports

import "testing"

func TestFlag(t *testing.T) { // UC-06 plan §4.2: an absent value is never "false"
	var zero RepoState
	for name, f := range map[string]Flag{"zero fork": zero.IsFork, "zero archived": zero.IsArchived, "zero private": zero.Private, "unlisted": Flag(7)} {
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

func TestRepositorySteps(t *testing.T) { // UC-04 plan §4.2; UC-05 plan §4.2 (QA-P5-9)
	if StepRepositoryRead.String() != "repository read" || StepVisibilityChange.String() != "visibility change" ||
		StepRepositoryDelete.String() != "repository deletion" {
		t.Errorf("names: %q, %q, %q", StepRepositoryRead, StepVisibilityChange, StepRepositoryDelete)
	}
	seen := map[Step]bool{}
	for _, s := range []Step{StepDeviceCode, StepPoll, StepRefresh, StepValidation, StepListing, StepRepositoryRead, StepVisibilityChange,
		StepRepositoryDelete} {
		if seen[s] || s <= 0 {
			t.Errorf("step %d is not unique and positive", s)
		}
		seen[s] = true
	}
}
