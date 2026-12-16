package ports

import "testing"

// QA slice 4 Q13: nothing else pins the literal. The value is measured with git
// for Windows (ADR-0006): 220 bytes work and 221 do not. A change here is a
// decision, not a refactor.
func TestWindowsPathLimitLiteral(t *testing.T) {
	if WindowsPathLimit != 220 {
		t.Fatalf("WindowsPathLimit = %d, want 220", WindowsPathLimit)
	}
}
