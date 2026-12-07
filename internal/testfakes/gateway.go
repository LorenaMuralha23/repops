package testfakes

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// ErrUnscripted is returned by Gateway when a method is called and no reply
// is left in its queue. A test that sees it made an unplanned request.
var ErrUnscripted = errors.New("fake gateway: no scripted reply left")

// Scripted replies, one per call, consumed in order.
type (
	DeviceCodeReply struct {
		Code ports.DeviceCode
		Err  error
	}
	PollReply struct {
		Result ports.PollResult
		Err    error
	}
	TokenReply struct {
		Tokens ports.TokenSet
		Err    error
	}
	UserReply struct {
		User ports.User
		Err  error
	}
	ListingReply struct {
		Page ports.RepoPage
		Err  error
	}
)

// Gateway method names, as recorded in GatewayCall.Method.
const (
	MethodRequestDeviceCode = "RequestDeviceCode"
	MethodPollDeviceToken   = "PollDeviceToken"
	MethodRefreshToken      = "RefreshToken"
	MethodGetUser           = "GetUser"
	MethodListOwned         = "ListOwnedRepositories"
)

// GatewayCall records one request the fake "sent".
type GatewayCall struct {
	Method string
	Scopes []string     // RequestDeviceCode only
	Secret ports.Secret // the device code, refresh token or access token sent
	After  string       // ListOwnedRepositories only: the cursor sent as a variable
	At     time.Time    // time.Now() when sent (fake time inside a synctest bubble)
}

// Gateway is a scripted, in-memory ports.GitHubGateway. Like the HTTP
// adapter, it returns ctx.Err() without "sending" (and without recording) a
// request when the context is already done.
type Gateway struct {
	DeviceCodes []DeviceCodeReply
	Polls       []PollReply
	Refreshes   []TokenReply
	Users       []UserReply
	Listings    []ListingReply

	Calls []GatewayCall

	// OnCall, if set, runs after a request is recorded and before its reply
	// is taken, as if the request were in flight. It may block (for example
	// until ctx is done) or cancel the run's context. A non-nil result is
	// returned instead of the scripted reply, which is then not consumed;
	// return ctx.Err() to model an interrupted request, like the adapter.
	OnCall func(ctx context.Context, method string) error
}

var _ ports.GitHubGateway = (*Gateway)(nil)

// CallCount returns how many requests of the given method were recorded.
func (g *Gateway) CallCount(method string) int {
	n := 0
	for _, c := range g.Calls {
		if c.Method == method {
			n++
		}
	}
	return n
}

func (g *Gateway) RequestDeviceCode(ctx context.Context, scopes []string) (ports.DeviceCode, error) {
	if err := ctx.Err(); err != nil {
		return ports.DeviceCode{}, err
	}
	g.Calls = append(g.Calls, GatewayCall{Method: MethodRequestDeviceCode, Scopes: slices.Clone(scopes), At: time.Now()})
	if err := g.inFlight(ctx, MethodRequestDeviceCode); err != nil {
		return ports.DeviceCode{}, err
	}
	r, ok := pop(&g.DeviceCodes)
	if !ok {
		return ports.DeviceCode{}, ErrUnscripted
	}
	return r.Code, r.Err
}

func (g *Gateway) PollDeviceToken(ctx context.Context, code ports.DeviceCode) (ports.PollResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.PollResult{}, err
	}
	g.Calls = append(g.Calls, GatewayCall{Method: MethodPollDeviceToken, Secret: code.DeviceCode, At: time.Now()})
	if err := g.inFlight(ctx, MethodPollDeviceToken); err != nil {
		return ports.PollResult{}, err
	}
	r, ok := pop(&g.Polls)
	if !ok {
		return ports.PollResult{}, ErrUnscripted
	}
	return r.Result, r.Err
}

func (g *Gateway) RefreshToken(ctx context.Context, refresh ports.Secret) (ports.TokenSet, error) {
	if err := ctx.Err(); err != nil {
		return ports.TokenSet{}, err
	}
	g.Calls = append(g.Calls, GatewayCall{Method: MethodRefreshToken, Secret: refresh, At: time.Now()})
	if err := g.inFlight(ctx, MethodRefreshToken); err != nil {
		return ports.TokenSet{}, err
	}
	r, ok := pop(&g.Refreshes)
	if !ok {
		return ports.TokenSet{}, ErrUnscripted
	}
	return r.Tokens, r.Err
}

func (g *Gateway) GetUser(ctx context.Context, access ports.Secret) (ports.User, error) {
	if err := ctx.Err(); err != nil {
		return ports.User{}, err
	}
	g.Calls = append(g.Calls, GatewayCall{Method: MethodGetUser, Secret: access, At: time.Now()})
	if err := g.inFlight(ctx, MethodGetUser); err != nil {
		return ports.User{}, err
	}
	r, ok := pop(&g.Users)
	if !ok {
		return ports.User{}, ErrUnscripted
	}
	return r.User, r.Err
}

func (g *Gateway) ListOwnedRepositories(ctx context.Context, access ports.Secret, after string) (ports.RepoPage, error) {
	if err := ctx.Err(); err != nil {
		return ports.RepoPage{}, err
	}
	g.Calls = append(g.Calls, GatewayCall{Method: MethodListOwned, Secret: access, After: after, At: time.Now()})
	if err := g.inFlight(ctx, MethodListOwned); err != nil {
		return ports.RepoPage{}, err
	}
	r, ok := pop(&g.Listings)
	if !ok {
		return ports.RepoPage{}, ErrUnscripted
	}
	return r.Page, r.Err
}

func (g *Gateway) inFlight(ctx context.Context, method string) error {
	if g.OnCall == nil {
		return nil
	}
	return g.OnCall(ctx, method)
}

func pop[T any](q *[]T) (T, bool) {
	var zero T
	if len(*q) == 0 {
		return zero, false
	}
	v := (*q)[0]
	*q = (*q)[1:]
	return v, true
}
