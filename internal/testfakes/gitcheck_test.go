package testfakes

import (
	"context"
	"errors"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

func TestGitCheckRecordsCalls(t *testing.T) {
	g := &GitCheck{}
	if g.Calls() != 0 {
		t.Fatal("a new fake has calls")
	}
	if err := g.CheckGit(context.Background()); err != nil || g.Calls() != 1 {
		t.Fatalf("err %v calls %d", err, g.Calls())
	}
	g.Err = &ports.GitTooOldError{Found: "2.31"}
	var old *ports.GitTooOldError
	if err := g.CheckGit(context.Background()); !errors.As(err, &old) || g.Calls() != 2 {
		t.Fatalf("err %v calls %d", err, g.Calls())
	}
}

func TestGitCheckReturnsContextErrorUnwrapped(t *testing.T) {
	g := &GitCheck{Err: ports.ErrGitMissing}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := g.CheckGit(ctx); err != context.Canceled {
		t.Fatalf("err = %v", err)
	}
	if g.Calls() != 1 {
		t.Fatalf("a done context still records the call: %d", g.Calls())
	}
}
