package status

import "testing"

func TestClassify(t *testing.T) { // UC-06 §5, AC-20
	const (
		s  = Succeeded
		sk = Skipped
		f  = Failed
		ne = NotExecuted
		u  = Unknown
	)
	var zero Outcome
	future := Outcome(99)
	cases := []struct {
		name     string
		outcomes []Outcome
		crash    bool
		want     Class
	}{
		{"nothing to do", nil, false, ClassSuccess},
		{"all succeeded", []Outcome{s, s}, false, ClassSuccess},
		{"all skipped", []Outcome{sk, sk}, false, ClassSuccess},
		{"succeeded plus skipped", []Outcome{s, sk}, false, ClassSuccess},
		{"succeeded plus unknown", []Outcome{s, u}, false, ClassPartial},
		{"succeeded plus failed", []Outcome{f, s}, false, ClassPartial},
		{"succeeded plus not executed", []Outcome{s, ne}, false, ClassPartial},
		{"skipped plus failed", []Outcome{sk, f}, false, ClassFailure},
		{"only unknown", []Outcome{u}, false, ClassFailure},
		{"only not executed", []Outcome{ne, ne}, false, ClassFailure},
		{"only failed", []Outcome{f}, false, ClassFailure},
		{"zero value alone", []Outcome{zero}, false, ClassFailure},
		{"zero value after a success", []Outcome{s, zero}, false, ClassPartial},
		{"unlisted value alone", []Outcome{future}, false, ClassFailure},
		{"unlisted value after a success", []Outcome{s, future}, false, ClassPartial},
		{"negative value", []Outcome{Outcome(-1)}, false, ClassFailure},
		{"crash, all succeeded", []Outcome{s, s}, true, ClassPartial},
		{"crash, all skipped", []Outcome{sk, sk}, true, ClassFailure},
		{"crash, no outcome", nil, true, ClassFailure},
		{"crash, succeeded plus not executed", []Outcome{s, ne}, true, ClassPartial},
		{"crash, not executed", []Outcome{ne}, true, ClassFailure},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.outcomes, tc.crash); got != tc.want {
				t.Errorf("Classify(%v, %v) = %v, want %v", tc.outcomes, tc.crash, got, tc.want)
			}
		})
	}
}

func TestOutcomeNames(t *testing.T) { // BR-14
	want := map[Outcome]string{
		Succeeded: "succeeded", Skipped: "skipped", Failed: "failed",
		NotExecuted: "not executed", Unknown: "unknown",
		0: "Outcome(0)", 99: "Outcome(99)",
	}
	for o, name := range want {
		if got := o.String(); got != name {
			t.Errorf("Outcome %d = %q, want %q", int(o), got, name)
		}
	}
	for c, name := range map[Class]string{
		ClassSuccess: "success", ClassFailure: "failure", ClassPartial: "partial failure", 0: "Class(0)",
	} {
		if got := c.String(); got != name {
			t.Errorf("Class %d = %q, want %q", int(c), got, name)
		}
	}
}
