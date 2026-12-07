package testfakes

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Fixture values shared by every implementation staged for the gateway
// contract. They stand in for secrets but are not sentinels: leak tests use
// their own values.
const (
	ContractDeviceCode       = "contract-device-code-3584d83530557fdd"
	ContractAccessToken      = "gho_contract_access_token"
	ContractRefreshToken     = "ghr_contract_refresh_token"
	ContractUserCode         = "WDJB-MJHT"
	ContractVerificationURI  = "https://github.com/login/device"
	ContractLogin            = "octo-user"
	ContractDeviceExpiresIn  = 900 * time.Second
	ContractInterval         = 5 * time.Second
	ContractSlowDownInterval = 10 * time.Second
	ContractAccessExpiresIn  = 8 * time.Hour
	ContractRetryAfter       = 60 * time.Second
	// ContractScopesHeader is the X-OAuth-Scopes value of the user scenarios;
	// the gateway returns it sorted: [delete_repo repo].
	ContractScopesHeader = "repo, delete_repo"
)

// ContractRateLimitReset is the x-ratelimit-reset of the primary rate-limit
// scenario (Unix seconds 1800000000).
var ContractRateLimitReset = time.Unix(1800000000, 0)

// GatewayScenario names one situation GitHub can produce. Each
// implementation stages it its own way (a scripted fake, an HTTP stub); the
// contract then calls the gateway and checks the typed result (QA-A09).
type GatewayScenario string

// Contract scenarios (plan P-5 table).
const (
	ScDeviceCodeOK            GatewayScenario = "device code: ok"
	ScDeviceCodeForeignURL    GatewayScenario = "device code: verification URL outside github.com"
	ScDeviceFlowDisabled      GatewayScenario = "device code: device_flow_disabled"
	ScDeviceCodeServerError   GatewayScenario = "device code: 5xx"
	ScDeviceCodeNetwork       GatewayScenario = "device code: network failure"
	ScPollPending             GatewayScenario = "poll: authorization_pending"
	ScPollSlowDown            GatewayScenario = "poll: slow_down with interval"
	ScPollGranted             GatewayScenario = "poll: granted"
	ScPollDenied              GatewayScenario = "poll: access_denied"
	ScPollExpired             GatewayScenario = "poll: expired_token"
	ScPollIncorrectDeviceCode GatewayScenario = "poll: incorrect_device_code"
	ScPollRedirect            GatewayScenario = "poll: 307 redirect"
	ScPollMalformed           GatewayScenario = "poll: malformed body"
	ScPollRateLimited         GatewayScenario = "poll: 429 rate limit"
	ScPollNetwork             GatewayScenario = "poll: network failure"
	ScRefreshOK               GatewayScenario = "refresh: ok"
	ScRefreshRejected         GatewayScenario = "refresh: bad_refresh_token"
	ScRefreshServerError      GatewayScenario = "refresh: 5xx"
	ScUserOK                  GatewayScenario = "user: ok"
	ScUserRejected            GatewayScenario = "user: 401"
	ScUserPrimaryRateLimit    GatewayScenario = "user: 403 primary rate limit"
	ScUserSecondaryRateLimit  GatewayScenario = "user: 403 secondary rate limit"
	ScUserForbidden           GatewayScenario = "user: 403 not a rate limit"
	ScUserNoScopesHeader      GatewayScenario = "user: 200 without X-OAuth-Scopes"
	ScUserServerError         GatewayScenario = "user: 5xx"
	ScUserNetwork             GatewayScenario = "user: network failure"

	// Listing scenarios (UC-02 spec §4.5; plan §5).
	ScListOK                GatewayScenario = "list: page with more pages announced"
	ScListLastEmpty         GatewayScenario = "list: empty last page"
	ScListRejected          GatewayScenario = "list: 401"
	ScListPrimaryRateLimit  GatewayScenario = "list: 403 x-ratelimit-remaining 0"
	ScListTypedRateLimit    GatewayScenario = "list: 200 RATE_LIMITED error"
	ScListSecondary200      GatewayScenario = "list: 200 secondary rate limit message"
	ScListSecondary403      GatewayScenario = "list: 403 secondary rate limit message"
	ScListBare429           GatewayScenario = "list: bare 429"
	ScListRetryAfterOnly403 GatewayScenario = "list: 403 with only retry-after"
	ScListForbidden         GatewayScenario = "list: 403 not a rate limit"
	ScListForbiddenSSO      GatewayScenario = "list: 403 with X-GitHub-SSO"
	ScListRedirect          GatewayScenario = "list: 307 redirect"
	ScListServerError       GatewayScenario = "list: 502"
	ScListMalformed         GatewayScenario = "list: malformed body"
	ScListGraphQLError      GatewayScenario = "list: data with a GraphQL error"
	ScListUnreadableRoot    GatewayScenario = "list: unreadable root tree"
	ScListNetwork           GatewayScenario = "list: network failure"
)

// ContractCursor is the endCursor of ScListOK (GitHub's observed format,
// M-1): it must come back unchanged.
const ContractCursor = "Y3Vyc29yOnYyOpHOAO1iHA=="

// ContractForbiddenMessage is GitHub's message on the listing 403s.
const ContractForbiddenMessage = "Resource protected by organization SAML enforcement"

// ContractGraphQLErrorMessage is the error entry of ScListGraphQLError.
const ContractGraphQLErrorMessage = "Something went wrong while executing your query."

// ContractRepoPage is the page of ScListOK: a repository with every kind of
// root entry, an empty repository (no default branch, null description and
// push date, fork, archived) and a repository whose default branch has an
// empty root (QA-L19).
func ContractRepoPage() ports.RepoPage {
	return ports.RepoPage{
		TotalCount:  150,
		HasNextPage: true,
		EndCursor:   ContractCursor,
		Repos: []ports.RepoEntry{
			{ID: 101, Name: "alpha", Owner: ContractLogin, Visibility: "PRIVATE", Description: "First repository",
				PushedAt: time.Date(2026, 3, 1, 2, 30, 0, 0, time.UTC), HasDefaultBranch: true,
				RootEntries: []ports.TreeEntry{
					{Name: "README.md", Kind: ports.EntryFile}, {Name: "docs", Kind: ports.EntryDir},
					{Name: "vendor-lib", Kind: ports.EntrySubmodule}, {Name: "link", Kind: ports.EntryFile},
					{Name: "odd", Kind: ports.EntryOther},
				}},
			{ID: 102, Name: "empty-repo", Owner: ContractLogin, Visibility: "PUBLIC", IsFork: true, IsArchived: true},
			{ID: 103, Name: "empty-root", Owner: ContractLogin, Visibility: "PUBLIC",
				PushedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), HasDefaultBranch: true,
				RootEntries: []ports.TreeEntry{}},
		},
	}
}

// EqualRepoPage reports whether two pages are equal, comparing times with
// Equal and telling a nil root (no default branch) from an empty one.
func EqualRepoPage(a, b ports.RepoPage) bool {
	if a.TotalCount != b.TotalCount || a.HasNextPage != b.HasNextPage || a.EndCursor != b.EndCursor ||
		len(a.Repos) != len(b.Repos) || (a.Repos == nil) != (b.Repos == nil) {
		return false
	}
	for i := range a.Repos {
		x, y := a.Repos[i], b.Repos[i]
		if x.ID != y.ID || x.Name != y.Name || x.Owner != y.Owner || x.Visibility != y.Visibility ||
			x.Description != y.Description || !x.PushedAt.Equal(y.PushedAt) || x.IsFork != y.IsFork ||
			x.IsArchived != y.IsArchived || x.HasDefaultBranch != y.HasDefaultBranch ||
			(x.RootEntries == nil) != (y.RootEntries == nil) || !slices.Equal(x.RootEntries, y.RootEntries) {
			return false
		}
	}
	return true
}

type gatewayMethod int

const (
	callDeviceCode gatewayMethod = iota
	callPoll
	callRefresh
	callUser
	callList
)

type contractCase struct {
	sc     GatewayScenario
	method gatewayMethod
	check  func(t *testing.T, got any, err error)
}

// ContractDeviceCodeInput is the DeviceCode the contract polls with.
func ContractDeviceCodeInput() ports.DeviceCode {
	return ports.DeviceCode{
		DeviceCode:      ports.NewSecret(ContractDeviceCode),
		UserCode:        text.Sanitize(ContractUserCode),
		VerificationURI: text.Sanitize(ContractVerificationURI),
		ExpiresIn:       ContractDeviceExpiresIn,
		Interval:        ContractInterval,
	}
}

func contractCases() []contractCase {
	unexpected := func(step ports.Step, status int, detail string) func(*testing.T, any, error) {
		return func(t *testing.T, _ any, err error) {
			t.Helper()
			var u *ports.UnexpectedError
			if !errors.As(err, &u) {
				t.Fatalf("error = %v, want *UnexpectedError", err)
			}
			if u.Step != step || u.Status != status {
				t.Fatalf("UnexpectedError step/status = %v/%d, want %v/%d", u.Step, u.Status, step, status)
			}
			if !strings.Contains(u.Detail.String(), detail) {
				t.Fatalf("detail %q lacks %q", u.Detail, detail)
			}
		}
	}
	network := func(step ports.Step) func(*testing.T, any, error) {
		return func(t *testing.T, _ any, err error) {
			t.Helper()
			var n *ports.NetworkError
			if !errors.As(err, &n) || n.Step != step {
				t.Fatalf("error = %v, want *NetworkError for %v", err, step)
			}
		}
	}
	is := func(want error) func(*testing.T, any, error) {
		return func(t *testing.T, _ any, err error) {
			t.Helper()
			if !errors.Is(err, want) {
				t.Fatalf("error = %v, want %v", err, want)
			}
		}
	}
	rateLimit := func(step ports.Step, secondary bool, reset time.Time, retry time.Duration) func(*testing.T, any, error) {
		return func(t *testing.T, _ any, err error) {
			t.Helper()
			var r *ports.RateLimitError
			if !errors.As(err, &r) {
				t.Fatalf("error = %v, want *RateLimitError", err)
			}
			if r.Step != step || r.Secondary != secondary || !r.ResetAt.Equal(reset) || r.RetryAfter != retry {
				t.Fatalf("RateLimitError = %+v, want step %v secondary %v reset %v retry %v",
					*r, step, secondary, reset, retry)
			}
		}
	}
	forbidden := func(sso bool, detail string) func(*testing.T, any, error) {
		return func(t *testing.T, _ any, err error) {
			t.Helper()
			var f *ports.ForbiddenError
			if !errors.As(err, &f) {
				t.Fatalf("error = %v, want *ForbiddenError", err)
			}
			if f.Step != ports.StepListing || f.SSO != sso || !strings.Contains(f.Detail.String(), detail) {
				t.Fatalf("ForbiddenError = %+v, want SSO %v and detail containing %q", *f, sso, detail)
			}
		}
	}
	page := func(want ports.RepoPage) func(*testing.T, any, error) {
		return func(t *testing.T, got any, err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if p := got.(ports.RepoPage); !EqualRepoPage(p, want) {
				t.Fatalf("page = %+v\nwant   %+v", p, want)
			}
		}
	}
	poll := func(status ports.PollStatus, interval time.Duration) func(*testing.T, any, error) {
		return func(t *testing.T, got any, err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			r := got.(ports.PollResult)
			if r.Status != status || r.Interval != interval {
				t.Fatalf("PollResult status/interval = %v/%v, want %v/%v", r.Status, r.Interval, status, interval)
			}
		}
	}
	tokens := func(t *testing.T, ts ports.TokenSet) {
		t.Helper()
		if ts.Access.Reveal() != ContractAccessToken || ts.Refresh.Reveal() != ContractRefreshToken ||
			ts.AccessExpiresIn != ContractAccessExpiresIn {
			t.Fatalf("token set differs from the fixture (expires in %v)", ts.AccessExpiresIn)
		}
	}
	return []contractCase{
		{ScDeviceCodeOK, callDeviceCode, func(t *testing.T, got any, err error) {
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			dc := got.(ports.DeviceCode)
			if dc.DeviceCode.Reveal() != ContractDeviceCode || dc.UserCode.String() != ContractUserCode ||
				dc.VerificationURI.String() != ContractVerificationURI ||
				dc.ExpiresIn != ContractDeviceExpiresIn || dc.Interval != ContractInterval {
				t.Fatalf("device code differs from the fixture: %+v", dc)
			}
		}},
		{ScDeviceCodeForeignURL, callDeviceCode, unexpected(ports.StepDeviceCode, 200, "verification URL")},
		{ScDeviceFlowDisabled, callDeviceCode, unexpected(ports.StepDeviceCode, 200, "device_flow_disabled")},
		{ScDeviceCodeServerError, callDeviceCode, unexpected(ports.StepDeviceCode, 502, "")},
		{ScDeviceCodeNetwork, callDeviceCode, network(ports.StepDeviceCode)},
		{ScPollPending, callPoll, poll(ports.PollPending, 0)},
		{ScPollSlowDown, callPoll, poll(ports.PollSlowDown, ContractSlowDownInterval)},
		{ScPollGranted, callPoll, func(t *testing.T, got any, err error) {
			poll(ports.PollGranted, 0)(t, got, err)
			tokens(t, got.(ports.PollResult).Tokens)
		}},
		{ScPollDenied, callPoll, is(ports.ErrDenied)},
		{ScPollExpired, callPoll, is(ports.ErrExpired)},
		{ScPollIncorrectDeviceCode, callPoll, unexpected(ports.StepPoll, 200, "incorrect_device_code")},
		{ScPollRedirect, callPoll, unexpected(ports.StepPoll, 307, "redirect")},
		{ScPollMalformed, callPoll, unexpected(ports.StepPoll, 200, "malformed")},
		{ScPollRateLimited, callPoll, rateLimit(ports.StepPoll, true, time.Time{}, ContractRetryAfter)},
		{ScPollNetwork, callPoll, network(ports.StepPoll)},
		{ScRefreshOK, callRefresh, func(t *testing.T, got any, err error) {
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			tokens(t, got.(ports.TokenSet))
		}},
		{ScRefreshRejected, callRefresh, is(ports.ErrRejected)},
		{ScRefreshServerError, callRefresh, unexpected(ports.StepRefresh, 500, "")},
		{ScUserOK, callUser, func(t *testing.T, got any, err error) {
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			u := got.(ports.User)
			if u.Login != ContractLogin || !slices.Equal(u.Scopes, []string{"delete_repo", "repo"}) {
				t.Fatalf("user = %+v, want %s [delete_repo repo]", u, ContractLogin)
			}
		}},
		{ScUserRejected, callUser, is(ports.ErrRejected)},
		{ScUserPrimaryRateLimit, callUser, rateLimit(ports.StepValidation, false, ContractRateLimitReset, 0)},
		{ScUserSecondaryRateLimit, callUser, rateLimit(ports.StepValidation, true, time.Time{}, ContractRetryAfter)},
		{ScUserForbidden, callUser, unexpected(ports.StepValidation, 403, "")},
		{ScUserNoScopesHeader, callUser, unexpected(ports.StepValidation, 200, "X-OAuth-Scopes")},
		{ScUserServerError, callUser, unexpected(ports.StepValidation, 503, "")},
		{ScUserNetwork, callUser, network(ports.StepValidation)},
		{ScListOK, callList, page(ContractRepoPage())},
		{ScListLastEmpty, callList, page(ports.RepoPage{Repos: []ports.RepoEntry{}})},
		{ScListRejected, callList, is(ports.ErrRejected)},
		{ScListPrimaryRateLimit, callList, rateLimit(ports.StepListing, false, ContractRateLimitReset, 0)},
		{ScListTypedRateLimit, callList, rateLimit(ports.StepListing, false, ContractRateLimitReset, 0)},
		{ScListSecondary200, callList, rateLimit(ports.StepListing, true, time.Time{}, ContractRetryAfter)},
		{ScListSecondary403, callList, rateLimit(ports.StepListing, true, time.Time{}, ContractRetryAfter)},
		{ScListBare429, callList, rateLimit(ports.StepListing, true, time.Time{}, 0)},
		{ScListRetryAfterOnly403, callList, rateLimit(ports.StepListing, true, time.Time{}, ContractRetryAfter)},
		{ScListForbidden, callList, forbidden(false, ContractForbiddenMessage)},
		{ScListForbiddenSSO, callList, forbidden(true, ContractForbiddenMessage)},
		{ScListRedirect, callList, unexpected(ports.StepListing, 307, "redirect")},
		{ScListServerError, callList, unexpected(ports.StepListing, 502, "")},
		{ScListMalformed, callList, unexpected(ports.StepListing, 200, "malformed")},
		{ScListGraphQLError, callList, unexpected(ports.StepListing, 200, ContractGraphQLErrorMessage)},
		{ScListUnreadableRoot, callList, unexpected(ports.StepListing, 200, "root tree")},
		{ScListNetwork, callList, network(ports.StepListing)},
	}
}

// GatewayScenarios lists every contract scenario, so an implementation's
// staging can be checked for completeness.
func GatewayScenarios() []GatewayScenario {
	var out []GatewayScenario
	for _, c := range contractCases() {
		out = append(out, c.sc)
	}
	return out
}

// GatewayContract runs every scenario against the gateway that stage
// returns for it, then checks that a cancelled context makes every method
// return context.Canceled. Implementations must classify identically.
func GatewayContract(t *testing.T, stage func(t *testing.T, sc GatewayScenario) ports.GitHubGateway) {
	t.Helper()
	for _, c := range contractCases() {
		t.Run(string(c.sc), func(t *testing.T) {
			got, err := invoke(context.Background(), stage(t, c.sc), c.method)
			c.check(t, got, err)
		})
	}
	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		for m, sc := range map[gatewayMethod]GatewayScenario{
			callDeviceCode: ScDeviceCodeOK, callPoll: ScPollGranted, callRefresh: ScRefreshOK, callUser: ScUserOK,
			callList: ScListOK,
		} {
			if _, err := invoke(ctx, stage(t, sc), m); !errors.Is(err, context.Canceled) {
				t.Errorf("method %d with a cancelled context: error = %v, want context.Canceled", m, err)
			}
		}
	})
}

func invoke(ctx context.Context, gw ports.GitHubGateway, m gatewayMethod) (any, error) {
	switch m {
	case callDeviceCode:
		return gw.RequestDeviceCode(ctx, []string{"repo"})
	case callPoll:
		return gw.PollDeviceToken(ctx, ContractDeviceCodeInput())
	case callRefresh:
		return gw.RefreshToken(ctx, ports.NewSecret(ContractRefreshToken))
	case callList:
		return gw.ListOwnedRepositories(ctx, ports.NewSecret(ContractAccessToken), "")
	default:
		return gw.GetUser(ctx, ports.NewSecret(ContractAccessToken))
	}
}

// StageGateway scripts the fake Gateway for a contract scenario, with the
// typed results the HTTP adapter produces for the same GitHub behavior.
func StageGateway(sc GatewayScenario) *Gateway {
	g := &Gateway{}
	unexpected := func(step ports.Step, status int, detail string) error {
		return &ports.UnexpectedError{Step: step, Status: status, Detail: text.Sanitize(detail)}
	}
	contractTokens := ports.TokenSet{
		Access:          ports.NewSecret(ContractAccessToken),
		Refresh:         ports.NewSecret(ContractRefreshToken),
		AccessExpiresIn: ContractAccessExpiresIn,
	}
	switch sc {
	case ScDeviceCodeOK:
		g.DeviceCodes = []DeviceCodeReply{{Code: ContractDeviceCodeInput()}}
	case ScDeviceCodeForeignURL:
		g.DeviceCodes = []DeviceCodeReply{{Err: unexpected(ports.StepDeviceCode, 200, "verification URL is not under https://github.com/")}}
	case ScDeviceFlowDisabled:
		g.DeviceCodes = []DeviceCodeReply{{Err: unexpected(ports.StepDeviceCode, 200, "device_flow_disabled")}}
	case ScDeviceCodeServerError:
		g.DeviceCodes = []DeviceCodeReply{{Err: unexpected(ports.StepDeviceCode, 502, "")}}
	case ScDeviceCodeNetwork:
		g.DeviceCodes = []DeviceCodeReply{{Err: &ports.NetworkError{Step: ports.StepDeviceCode}}}
	case ScPollPending:
		g.Polls = []PollReply{{Result: ports.PollResult{Status: ports.PollPending}}}
	case ScPollSlowDown:
		g.Polls = []PollReply{{Result: ports.PollResult{Status: ports.PollSlowDown, Interval: ContractSlowDownInterval}}}
	case ScPollGranted:
		g.Polls = []PollReply{{Result: ports.PollResult{Status: ports.PollGranted, Tokens: contractTokens}}}
	case ScPollDenied:
		g.Polls = []PollReply{{Err: ports.ErrDenied}}
	case ScPollExpired:
		g.Polls = []PollReply{{Err: ports.ErrExpired}}
	case ScPollIncorrectDeviceCode:
		g.Polls = []PollReply{{Err: unexpected(ports.StepPoll, 200, "incorrect_device_code")}}
	case ScPollRedirect:
		g.Polls = []PollReply{{Err: unexpected(ports.StepPoll, 307, "redirect not followed")}}
	case ScPollMalformed:
		g.Polls = []PollReply{{Err: unexpected(ports.StepPoll, 200, "malformed response body")}}
	case ScPollRateLimited:
		g.Polls = []PollReply{{Err: &ports.RateLimitError{Step: ports.StepPoll, Secondary: true, RetryAfter: ContractRetryAfter}}}
	case ScPollNetwork:
		g.Polls = []PollReply{{Err: &ports.NetworkError{Step: ports.StepPoll}}}
	case ScRefreshOK:
		g.Refreshes = []TokenReply{{Tokens: contractTokens}}
	case ScRefreshRejected:
		g.Refreshes = []TokenReply{{Err: ports.ErrRejected}}
	case ScRefreshServerError:
		g.Refreshes = []TokenReply{{Err: unexpected(ports.StepRefresh, 500, "")}}
	case ScUserOK:
		g.Users = []UserReply{{User: ports.User{Login: ContractLogin, Scopes: []string{"delete_repo", "repo"}}}}
	case ScUserRejected:
		g.Users = []UserReply{{Err: ports.ErrRejected}}
	case ScUserPrimaryRateLimit:
		g.Users = []UserReply{{Err: &ports.RateLimitError{Step: ports.StepValidation, ResetAt: ContractRateLimitReset}}}
	case ScUserSecondaryRateLimit:
		g.Users = []UserReply{{Err: &ports.RateLimitError{Step: ports.StepValidation, Secondary: true, RetryAfter: ContractRetryAfter}}}
	case ScUserForbidden:
		g.Users = []UserReply{{Err: unexpected(ports.StepValidation, 403, "")}}
	case ScUserNoScopesHeader:
		g.Users = []UserReply{{Err: unexpected(ports.StepValidation, 200, "missing X-OAuth-Scopes")}}
	case ScUserServerError:
		g.Users = []UserReply{{Err: unexpected(ports.StepValidation, 503, "")}}
	case ScUserNetwork:
		g.Users = []UserReply{{Err: &ports.NetworkError{Step: ports.StepValidation}}}
	case ScListOK:
		g.Listings = []ListingReply{{Page: ContractRepoPage()}}
	case ScListLastEmpty:
		g.Listings = []ListingReply{{Page: ports.RepoPage{Repos: []ports.RepoEntry{}}}}
	case ScListRejected:
		g.Listings = []ListingReply{{Err: ports.ErrRejected}}
	case ScListPrimaryRateLimit, ScListTypedRateLimit:
		g.Listings = []ListingReply{{Err: &ports.RateLimitError{Step: ports.StepListing, ResetAt: ContractRateLimitReset}}}
	case ScListSecondary200, ScListSecondary403, ScListRetryAfterOnly403:
		g.Listings = []ListingReply{{Err: &ports.RateLimitError{Step: ports.StepListing, Secondary: true, RetryAfter: ContractRetryAfter}}}
	case ScListBare429:
		g.Listings = []ListingReply{{Err: &ports.RateLimitError{Step: ports.StepListing, Secondary: true}}}
	case ScListForbidden:
		g.Listings = []ListingReply{{Err: &ports.ForbiddenError{Step: ports.StepListing, Detail: text.Sanitize(ContractForbiddenMessage)}}}
	case ScListForbiddenSSO:
		g.Listings = []ListingReply{{Err: &ports.ForbiddenError{Step: ports.StepListing, SSO: true, Detail: text.Sanitize(ContractForbiddenMessage)}}}
	case ScListRedirect:
		g.Listings = []ListingReply{{Err: unexpected(ports.StepListing, 307, "redirect not followed")}}
	case ScListServerError:
		g.Listings = []ListingReply{{Err: unexpected(ports.StepListing, 502, "")}}
	case ScListMalformed:
		g.Listings = []ListingReply{{Err: unexpected(ports.StepListing, 200, "malformed response body")}}
	case ScListGraphQLError:
		g.Listings = []ListingReply{{Err: unexpected(ports.StepListing, 200, "GitHub reported an error: "+ContractGraphQLErrorMessage)}}
	case ScListUnreadableRoot:
		g.Listings = []ListingReply{{Err: unexpected(ports.StepListing, 200, "malformed response body: the root tree of a default branch could not be read")}}
	case ScListNetwork:
		g.Listings = []ListingReply{{Err: &ports.NetworkError{Step: ports.StepListing}}}
	default:
		panic("testfakes: unstaged gateway scenario " + string(sc))
	}
	return g
}
