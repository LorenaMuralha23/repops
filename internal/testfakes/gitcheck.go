package testfakes

import (
	"context"
	"sync"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// GitCheck is a scripted ports.GitCheck that starts no process and records
// every call (UC-05 AC-09: "delete completely" must never call it).
type GitCheck struct {
	// Err is returned by every call that is not interrupted.
	Err error

	mu    sync.Mutex
	calls int
}

var _ ports.GitCheck = (*GitCheck)(nil)

// CheckGit records the call. Like the adapter, it returns ctx.Err() unwrapped
// when the context is already done, after recording the call.
func (g *GitCheck) CheckGit(ctx context.Context) error {
	g.mu.Lock()
	g.calls++
	g.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return g.Err
}

// Calls returns how many times CheckGit was called.
func (g *GitCheck) Calls() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}
