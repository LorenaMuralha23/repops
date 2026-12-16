package main

import (
	"runtime"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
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

// UC-04 SI-1 (AC-20 wiring half, plan §15): the one line of cmd/repops that
// joins the command to the adapter. Gateway and Repositories must be the same
// non-nil client, so the visibility change and the guard's probes use one
// transport and one allowlist. Two clients would still compile.
func TestProductionDepsUseOneClientForBothGitHubInterfaces(t *testing.T) {
	d := productionDeps(testfakes.NewStore())
	if d.Gateway == nil || d.Repositories == nil {
		t.Fatal("Gateway or Repositories is nil")
	}
	if any(d.Gateway) != any(d.Repositories) {
		t.Fatalf("Gateway (%T) and Repositories (%T) are not the same client", d.Gateway, d.Repositories)
	}
}

// UC-05 plan §5.1, §16: one production copier serves Copier and Git, as one GitHub
// client serves Gateway and Repositories. It is gitcopy.New() (the production
// constructor: github.com scope, no test CA), never a test copier.
func TestProductionDepsUseOneProductionCopierForCopyAndGit(t *testing.T) {
	d := productionDeps(testfakes.NewStore())
	if d.Copier == nil || d.Git == nil {
		t.Fatal("Copier or Git is nil")
	}
	if any(d.Copier) != any(d.Git) {
		t.Fatalf("Copier (%T) and Git (%T) are not the same value", d.Copier, d.Git)
	}
	if _, ok := d.Copier.(*gitcopy.Copier); !ok {
		t.Fatalf("Copier is %T, want *gitcopy.Copier", d.Copier)
	}
}
