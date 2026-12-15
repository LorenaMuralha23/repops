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

func TestFakeRepositoryDeletionAndIdentifierRead(t *testing.T) { // UC-05 plan §4.2
	g := &Repository{
		Deletions: []DeletionReply{{Deletion: ports.RepositoryDeletion{Status: 204}}},
		ReadsByID: []RepoReply{{State: ContractRepoState("private")}},
	}
	ctx := context.Background()
	tok := ports.NewSecret("tok")
	if d, err := g.DeleteRepository(ctx, tok, "o", "r"); err != nil || d.Status != 204 {
		t.Fatalf("DeleteRepository = %+v, %v", d, err)
	}
	if s, err := g.GetRepositoryByID(ctx, tok, ContractRepoID); err != nil || s.ID != ContractRepoID {
		t.Fatalf("GetRepositoryByID = %+v, %v", s, err)
	}
	if _, err := g.DeleteRepository(ctx, tok, "o", "r"); !errors.Is(err, ErrUnscripted) {
		t.Fatalf("second deletion error = %v, want ErrUnscripted", err)
	}
	if _, err := g.GetRepositoryByID(ctx, tok, 7); !errors.Is(err, ErrUnscripted) {
		t.Fatalf("second read error = %v, want ErrUnscripted", err)
	}
	if g.CallCount(MethodDeleteRepository) != 2 || g.CallCount(MethodGetRepositoryByID) != 2 ||
		g.CallCount(MethodGetRepository) != 0 || g.CallCount(MethodSetVisibility) != 0 {
		t.Fatalf("calls = %+v", g.Calls)
	}
	if c := g.Calls[0]; c.Method != MethodDeleteRepository || c.Owner != "o" || c.Name != "r" || c.Secret.Reveal() != "tok" || c.At.IsZero() {
		t.Fatalf("recorded deletion = %+v", c)
	}
	if c := g.Calls[1]; c.Method != MethodGetRepositoryByID || c.ID != ContractRepoID || c.Owner != "" || c.At.IsZero() {
		t.Fatalf("recorded identifier read = %+v", c)
	}
	if c := g.Calls[3]; c.ID != 7 {
		t.Fatalf("recorded identifier = %d, want 7", c.ID)
	}
}

func TestFakeRepositoryNewMethodsRecordNothingWhenRefused(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := &Repository{
		Deletions: []DeletionReply{{Deletion: ports.RepositoryDeletion{Status: 204}}},
		ReadsByID: []RepoReply{{State: ContractRepoState("private")}},
	}
	if _, err := g.DeleteRepository(ctx, ports.NewSecret("t"), "o", "r"); !errors.Is(err, context.Canceled) {
		t.Fatalf("deletion error = %v", err)
	}
	if _, err := g.GetRepositoryByID(ctx, ports.NewSecret("t"), 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("read error = %v", err)
	}
	for _, id := range []int64{0, -1} {
		var u *ports.UnexpectedError
		if _, err := g.GetRepositoryByID(context.Background(), ports.NewSecret("t"), id); !errors.As(err, &u) || u.Status != 0 ||
			u.Step != ports.StepRepositoryRead {
			t.Fatalf("id %d: error = %v, want *UnexpectedError with Status 0", id, err)
		}
	}
	if len(g.Calls) != 0 || len(g.Deletions) != 1 || len(g.ReadsByID) != 1 {
		t.Fatalf("calls %d, replies left %d/%d: nothing may be recorded or consumed", len(g.Calls), len(g.Deletions), len(g.ReadsByID))
	}
}

func TestFakeRepositoryOnCallHookSeesTheNewMethods(t *testing.T) {
	var seen []string
	g := StageRepository(ScDeleteNoContent)
	g.ReadsByID = []RepoReply{{State: ContractRepoState("private")}}
	g.OnCall = func(_ context.Context, m string) error { seen = append(seen, m); return context.Canceled }
	if _, err := g.DeleteRepository(context.Background(), ports.NewSecret("t"), "o", "r"); !errors.Is(err, context.Canceled) {
		t.Fatalf("deletion error = %v, want the hook's error", err)
	}
	if _, err := g.GetRepositoryByID(context.Background(), ports.NewSecret("t"), 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("read error = %v, want the hook's error", err)
	}
	if len(seen) != 2 || seen[0] != MethodDeleteRepository || seen[1] != MethodGetRepositoryByID {
		t.Fatalf("hook saw %v", seen)
	}
	if len(g.Calls) != 2 || len(g.Deletions) != 1 || len(g.ReadsByID) != 1 {
		t.Fatalf("calls %d, replies left %d/%d: the requests are recorded, the replies kept", len(g.Calls), len(g.Deletions), len(g.ReadsByID))
	}
}
