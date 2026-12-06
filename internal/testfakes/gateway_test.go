package testfakes

import (
	"context"
	"errors"
	"testing"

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
