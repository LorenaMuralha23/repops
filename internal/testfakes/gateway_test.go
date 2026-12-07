package testfakes

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

func TestFakeGatewayContract(t *testing.T) { // QA-A09
	GatewayContract(t, func(t *testing.T, sc GatewayScenario) ports.GitHubGateway {
		return StageGateway(sc)
	})
}

func TestFakeGatewayRecordsCallsAndRunsOutOfReplies(t *testing.T) {
	g := &Gateway{Users: []UserReply{{User: ports.User{Login: "L"}}}}
	ctx := context.Background()
	if _, err := g.RequestDeviceCode(ctx, []string{"repo"}); !errors.Is(err, ErrUnscripted) {
		t.Fatalf("unscripted call error = %v, want ErrUnscripted", err)
	}
	if u, err := g.GetUser(ctx, ports.NewSecret("tok")); err != nil || u.Login != "L" {
		t.Fatalf("GetUser = %+v, %v", u, err)
	}
	if _, err := g.GetUser(ctx, ports.NewSecret("tok")); !errors.Is(err, ErrUnscripted) {
		t.Fatalf("second GetUser error = %v, want ErrUnscripted", err)
	}
	if g.CallCount(MethodGetUser) != 2 || g.CallCount(MethodRequestDeviceCode) != 1 {
		t.Fatalf("calls = %+v", g.Calls)
	}
	if got := g.Calls[0].Scopes; len(got) != 1 || got[0] != "repo" {
		t.Fatalf("recorded scopes = %v", got)
	}
}

func TestFakeGatewayCancelledContextRecordsNothing(t *testing.T) { // AC-33 support
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := StageGateway(ScPollGranted)
	if _, err := g.PollDeviceToken(ctx, ContractDeviceCodeInput()); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
	if len(g.Calls) != 0 || len(g.Polls) != 1 {
		t.Fatalf("a cancelled call was recorded or consumed a reply: calls %d, replies left %d", len(g.Calls), len(g.Polls))
	}
}

func TestFakeGatewayOnCallHook(t *testing.T) {
	sentinel := errors.New("in flight")
	g := StageGateway(ScUserOK)
	g.OnCall = func(_ context.Context, m string) error {
		if m != MethodGetUser {
			t.Errorf("hook saw %s", m)
		}
		return sentinel
	}
	if _, err := g.GetUser(context.Background(), ports.NewSecret("t")); !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want the hook's error", err)
	}
	if len(g.Calls) != 1 || len(g.Users) != 1 || g.Calls[0].At.IsZero() {
		t.Fatalf("calls %d (time set: %v), replies left %d: the request is recorded, the reply kept",
			len(g.Calls), len(g.Calls) == 1 && !g.Calls[0].At.IsZero(), len(g.Users))
	}
	g.OnCall = nil
	if u, err := g.GetUser(context.Background(), ports.NewSecret("t")); err != nil || u.Login != ContractLogin {
		t.Fatalf("GetUser = %+v, %v", u, err)
	}
}

func TestFakeStoreOnSaveHook(t *testing.T) {
	s := NewStore()
	ran := false
	s.OnSave = func() { ran = true }
	if err := s.Save(ports.Credential{Login: "L", Access: ports.NewSecret("a")}); err != nil || !ran {
		t.Fatalf("Save err %v, hook ran %v", err, ran)
	}
	s.SaveErr = ports.ErrWriteFailed
	ran = false
	if err := s.Save(ports.Credential{Login: "M", Access: ports.NewSecret("b")}); !errors.Is(err, ports.ErrWriteFailed) || !ran {
		t.Fatalf("Save err %v, hook ran %v", err, ran)
	}
	if c, _ := s.Load(); c.Login != "L" {
		t.Fatal("a failed save changed the entry")
	}
}

func TestFakeGatewayRecordsListingCursor(t *testing.T) { // AC-01 support: the cursor is recorded per request
	g := &Gateway{Listings: []ListingReply{{Page: ContractRepoPage()}, {Page: ports.RepoPage{Repos: []ports.RepoEntry{}}}}}
	ctx := context.Background()
	p, err := g.ListOwnedRepositories(ctx, ports.NewSecret("tok"), "")
	if err != nil || !EqualRepoPage(p, ContractRepoPage()) {
		t.Fatalf("first page = %+v, %v", p, err)
	}
	if _, err := g.ListOwnedRepositories(ctx, ports.NewSecret("tok"), p.EndCursor); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ListOwnedRepositories(ctx, ports.NewSecret("tok"), "x"); !errors.Is(err, ErrUnscripted) {
		t.Fatalf("third call error = %v, want ErrUnscripted", err)
	}
	if g.CallCount(MethodListOwned) != 3 || g.Calls[0].After != "" || g.Calls[1].After != ContractCursor ||
		g.Calls[1].Secret.Reveal() != "tok" {
		t.Fatalf("calls = %+v", g.Calls)
	}
}

func TestEqualRepoPageTellsNilRootFromEmptyRoot(t *testing.T) { // QA-L19 support
	a := ContractRepoPage()
	b := ContractRepoPage()
	b.Repos[2].RootEntries = nil
	if EqualRepoPage(a, b) {
		t.Fatal("an empty root equals a missing root")
	}
	b = ContractRepoPage()
	b.Repos[0].PushedAt = b.Repos[0].PushedAt.In(time.FixedZone("x", 3600))
	if !EqualRepoPage(a, b) {
		t.Fatal("the same instant in another zone differs")
	}
}
