package ports

import (
	"errors"
	"strings"
	"testing"
)

func TestGitCheckErrors(t *testing.T) {
	e := &GitTooOldError{Found: "2.31"}
	if !strings.Contains(e.Error(), "2.31") || !strings.Contains(e.Error(), "2.32") {
		t.Errorf("message = %q", e.Error())
	}
	if MinGitMajor != 2 || MinGitMinor != 32 {
		t.Errorf("minimum = %d.%d (ADR-0006 item 1: 2.32)", MinGitMajor, MinGitMinor)
	}
	if errors.Is(ErrGitMissing, error(e)) {
		t.Error("the sentinel and the typed error must stay distinct")
	}
}
