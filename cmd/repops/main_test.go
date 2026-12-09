package main

import (
	"runtime"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// The production entry point passes the real system to the commands (UC-06
// QA slice 5 item 5): the batch report picks the form of its restore commands
// from it.
func TestProductionDepsPassTheRealSystem(t *testing.T) {
	d := productionDeps(testfakes.NewStore())
	if d.GOOS != runtime.GOOS {
		t.Errorf("GOOS = %q, want %q", d.GOOS, runtime.GOOS)
	}
	if d.Store == nil || d.Gateway == nil {
		t.Error("the production adapters are not wired")
	}
}
