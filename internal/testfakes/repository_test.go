package testfakes

import (
	"context"
	"errors"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

func TestFakeRepositoryContract(t *testing.T) { // QA-A09
	RepositoryContract(t, func(t *testing.T, sc RepositoryScenario) ports.RepositoryGateway {
		return StageRepository(sc)
	})
}

func TestFakeRepositoryRecordsCallsAndRunsOutOfReplies(t *testing.T) {
	g := &Repository{Reads: []RepoReply{{State: ContractRepoState("private")}}}
	ctx := context.Background()
	tok := ports.NewSecret("tok")
	if s, err := g.GetRepository(ctx, tok, "o", "r"); err != nil || s.ID != ContractRepoID {
		t.Fatalf("GetRepository = %+v, %v", s, err)
	}
	if _, err := g.GetRepository(ctx, tok, "o", "r"); !errors.Is(err, ErrUnscripted) {
		t.Fatalf("second read error = %v, want ErrUnscripted", err)
	}
	if _, err := g.SetVisibility(ctx, tok, "o", "r", "public"); !errors.Is(err, ErrUnscripted) {
		t.Fatalf("unscripted change error = %v, want ErrUnscripted", err)
	}
	if g.CallCount(MethodGetRepository) != 2 || g.CallCount(MethodSetVisibility) != 1 {
		t.Fatalf("calls = %+v", g.Calls)
	}
	if c := g.Calls[2]; c.Owner != "o" || c.Name != "r" || c.Visibility != "public" || c.Secret.Reveal() != "tok" || c.At.IsZero() {
		t.Fatalf("recorded call = %+v", c)
	}
}

func TestFakeRepositoryCancelledContextAndBadValueRecordNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := StageRepository(ScChangeOK)
	if _, err := g.SetVisibility(ctx, ports.NewSecret("t"), "o", "r", "public"); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
	var ne *ports.NetworkError
	if _, err := g.SetVisibility(context.Background(), ports.NewSecret("t"), "o", "r", "Public"); !errors.As(err, &ne) || !ne.NotSent {
		t.Fatalf("bad value error = %v, want NotSent", err)
	}
	if len(g.Calls) != 0 || len(g.Changes) != 1 {
		t.Fatalf("calls %d, replies left %d: nothing may be recorded or consumed", len(g.Calls), len(g.Changes))
	}
}

func TestFakeRepositoryOnCallHook(t *testing.T) {
	sentinel := errors.New("in flight")
	g := StageRepository(ScRepoOK)
	g.OnCall = func(_ context.Context, m string) error {
		if m != MethodGetRepository {
			t.Errorf("hook saw %s", m)
		}
		return sentinel
	}
	if _, err := g.GetRepository(context.Background(), ports.NewSecret("t"), "o", "r"); !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want the hook's error", err)
	}
	if len(g.Calls) != 1 || len(g.Reads) != 1 {
		t.Fatalf("calls %d, replies left %d: the request is recorded, the reply kept", len(g.Calls), len(g.Reads))
	}
}

func TestRepositoryScenariosAreAllStaged(t *testing.T) {
	for _, sc := range RepositoryScenarios() {
		StageRepository(sc) // panics on an unstaged scenario
	}
}
