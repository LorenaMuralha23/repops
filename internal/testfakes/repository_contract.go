package testfakes

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Fixture values of the repository contract (UC-04 plan §4.2). The repository
// is private; the visibility change asks for "public".
const (
	ContractRepoID    int64 = 101
	ContractRepoOwner       = ContractLogin
	ContractRepoName        = "alpha"

	// ContractArchivedMessage is GitHub's 403 on an archived repository (PoC-4).
	ContractArchivedMessage = "Repository was archived so is read-only."
	// ContractInProgressMessage is GitHub's 422 on an overlapping visibility
	// change (PoC-4); it may arrive in message or in errors[].message.
	ContractInProgressMessage = "A previous visibility change is still in progress."
	// ContractNotFoundMessage is GitHub's 404 text.
	ContractNotFoundMessage = "Not Found"
	// ContractDeleteRefusedMessage is the message of the 409 and 422 answers
	// to the DELETE in the contract. It is fixture text, not a recorded GitHub
	// message: the contract checks only that GitHub's message is the detail.
	ContractDeleteRefusedMessage = "Repository deletion refused by the contract fixture."
)

// ContractRepoState is the state of the fixture repository as a read returns
// it, for the given visibility ("public" or "private").
func ContractRepoState(visibility string) ports.RepoState {
	return ports.RepoState{
		ID: ContractRepoID, Owner: ContractRepoOwner, Name: ContractRepoName, Visibility: visibility,
		Private: ports.FlagOf(visibility == "private"), IsFork: ports.FlagFalse, IsArchived: ports.FlagFalse,
	}
}

// RepositoryScenario names one situation GitHub can produce for a repository
// read, visibility change, deletion or identifier read. Each implementation stages it its own way.
type RepositoryScenario string

// Repository contract scenarios.
const (
	ScRepoOK            RepositoryScenario = "repo get: ok"
	ScRepoAbsentFields  RepositoryScenario = "repo get: 200 with every field absent"
	ScRepoRejected      RepositoryScenario = "repo get: 401"
	ScRepoPrimaryLimit  RepositoryScenario = "repo get: 403 x-ratelimit-remaining 0"
	ScRepoSecondary     RepositoryScenario = "repo get: 403 secondary rate limit message"
	ScRepoForbidden     RepositoryScenario = "repo get: 403 not a rate limit"
	ScRepoForbiddenSSO  RepositoryScenario = "repo get: 403 with X-GitHub-SSO"
	ScRepoNotFound      RepositoryScenario = "repo get: 404"
	ScRepoRedirect      RepositoryScenario = "repo get: 301 redirect"
	ScRepoServerError   RepositoryScenario = "repo get: 502"
	ScRepoMalformed     RepositoryScenario = "repo get: malformed body"
	ScRepoNetwork       RepositoryScenario = "repo get: network failure"
	ScChangeOK          RepositoryScenario = "visibility: 200 with the new state"
	ScChangeNoContent   RepositoryScenario = "visibility: 204"
	ScChangeUnreadable  RepositoryScenario = "visibility: 200 with an unreadable body"
	ScChangeRejected    RepositoryScenario = "visibility: 401"
	ScChangePrimary     RepositoryScenario = "visibility: 403 x-ratelimit-remaining 0"
	ScChangeSecondary   RepositoryScenario = "visibility: 403 secondary rate limit message"
	ScChangeArchived    RepositoryScenario = "visibility: 403 archived"
	ScChangeForbidden   RepositoryScenario = "visibility: 403 with X-GitHub-SSO"
	ScChangeNotFound    RepositoryScenario = "visibility: 404"
	ScChangeInProgress  RepositoryScenario = "visibility: 422 in message"
	ScChangeInProgressE RepositoryScenario = "visibility: 422 in errors[].message"
	ScChangeRedirect    RepositoryScenario = "visibility: 307 redirect"
	ScChangeServerError RepositoryScenario = "visibility: 500"
	ScChangeNetwork     RepositoryScenario = "visibility: network failure before a connection"
	ScChangeBadValue    RepositoryScenario = "visibility: argument other than public or private"

	// UC-05 (plan §4.2): the DELETE and the identifier read.
	ScDeleteNoContent   RepositoryScenario = "delete: 204"
	ScDeleteOK          RepositoryScenario = "delete: 200 with a body"
	ScDeleteAccepted    RepositoryScenario = "delete: 202"
	ScDeleteRejected    RepositoryScenario = "delete: 401"
	ScDeletePrimary     RepositoryScenario = "delete: 403 x-ratelimit-remaining 0"
	ScDeleteSecondary   RepositoryScenario = "delete: 403 secondary rate limit message"
	ScDeleteForbidden   RepositoryScenario = "delete: 403 not a rate limit"
	ScDeleteSSO         RepositoryScenario = "delete: 403 with X-GitHub-SSO"
	ScDeleteNotFound    RepositoryScenario = "delete: 404"
	ScDeleteConflict    RepositoryScenario = "delete: 409"
	ScDeleteInvalid     RepositoryScenario = "delete: 422"
	ScDeleteRedirect    RepositoryScenario = "delete: 307 redirect"
	ScDeleteServerError RepositoryScenario = "delete: 500"
	ScDeleteNetwork     RepositoryScenario = "delete: network failure before a connection"
	ScDeleteDropped     RepositoryScenario = "delete: connection dropped after the request"
	ScByIDOK            RepositoryScenario = "get by id: ok"
	ScByIDRejected      RepositoryScenario = "get by id: 401"
	ScByIDPrimary       RepositoryScenario = "get by id: 403 x-ratelimit-remaining 0"
	ScByIDForbiddenSSO  RepositoryScenario = "get by id: 403 with X-GitHub-SSO"
	ScByIDNotFound      RepositoryScenario = "get by id: 404"
	ScByIDRedirect      RepositoryScenario = "get by id: 301 redirect"
	ScByIDServerError   RepositoryScenario = "get by id: 500"
	ScByIDMalformed     RepositoryScenario = "get by id: malformed body"
	ScByIDNetwork       RepositoryScenario = "get by id: network failure"
	ScByIDNotPositive   RepositoryScenario = "get by id: identifier 0"
)

type repoMethod int

const (
	callGetRepository repoMethod = iota
	callSetVisibility
	callDeleteRepository
	callGetRepositoryByID
)

type repoCase struct {
	sc     RepositoryScenario
	method repoMethod
	check  func(t *testing.T, got any, err error)
}

func repoCases() []repoCase {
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
	network := func(step ports.Step, notSent bool) func(*testing.T, any, error) {
		return func(t *testing.T, _ any, err error) {
			t.Helper()
			var n *ports.NetworkError
			if !errors.As(err, &n) || n.Step != step || n.NotSent != notSent {
				t.Fatalf("error = %v, want *NetworkError for %v (NotSent %v)", err, step, notSent)
			}
		}
	}
	rejected := func(t *testing.T, _ any, err error) {
		t.Helper()
		if !errors.Is(err, ports.ErrRejected) {
			t.Fatalf("error = %v, want ErrRejected", err)
		}
	}
	rateLimit := func(step ports.Step, secondary bool, reset time.Time) func(*testing.T, any, error) {
		return func(t *testing.T, _ any, err error) {
			t.Helper()
			var r *ports.RateLimitError
			if !errors.As(err, &r) {
				t.Fatalf("error = %v, want *RateLimitError", err)
			}
			if r.Step != step || r.Secondary != secondary || !r.ResetAt.Equal(reset) {
				t.Fatalf("RateLimitError = %+v, want step %v secondary %v reset %v", *r, step, secondary, reset)
			}
		}
	}
	forbidden := func(step ports.Step, sso bool, detail string) func(*testing.T, any, error) {
		return func(t *testing.T, _ any, err error) {
			t.Helper()
			var f *ports.ForbiddenError
			if !errors.As(err, &f) {
				t.Fatalf("error = %v, want *ForbiddenError", err)
			}
			if f.Step != step || f.SSO != sso || f.Detail.String() != detail {
				t.Fatalf("ForbiddenError = %+v, want SSO %v and detail %q exactly", *f, sso, detail)
			}
		}
	}
	state := func(want ports.RepoState) func(*testing.T, any, error) {
		return func(t *testing.T, got any, err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if s := got.(ports.RepoState); s != want {
				t.Fatalf("state = %+v\nwant   %+v", s, want)
			}
		}
	}
	change := func(status int, want ports.RepoState) func(*testing.T, any, error) {
		return func(t *testing.T, got any, err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if c := got.(ports.VisibilityChange); c.Status != status || c.State != want {
				t.Fatalf("change = %+v, want status %d state %+v", c, status, want)
			}
		}
	}
	deletion := func(status int) func(*testing.T, any, error) {
		return func(t *testing.T, got any, err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if d := got.(ports.RepositoryDeletion); d.Status != status {
				t.Fatalf("deletion = %+v, want status %d", d, status)
			}
		}
	}
	const get, set, del = ports.StepRepositoryRead, ports.StepVisibilityChange, ports.StepRepositoryDelete
	reset := ContractRateLimitReset
	return []repoCase{
		{ScRepoOK, callGetRepository, state(ContractRepoState("private"))},
		{ScRepoAbsentFields, callGetRepository, state(ports.RepoState{})},
		{ScRepoRejected, callGetRepository, rejected},
		{ScRepoPrimaryLimit, callGetRepository, rateLimit(get, false, reset)},
		{ScRepoSecondary, callGetRepository, rateLimit(get, true, time.Time{})},
		{ScRepoForbidden, callGetRepository, forbidden(get, false, ContractForbiddenMessage)},
		{ScRepoForbiddenSSO, callGetRepository, forbidden(get, true, ContractForbiddenMessage)},
		{ScRepoNotFound, callGetRepository, unexpected(get, 404, ContractNotFoundMessage)},
		{ScRepoRedirect, callGetRepository, unexpected(get, 301, "redirect")},
		{ScRepoServerError, callGetRepository, unexpected(get, 502, "")},
		{ScRepoMalformed, callGetRepository, unexpected(get, 200, "malformed")},
		{ScRepoNetwork, callGetRepository, network(get, false)},
		{ScChangeOK, callSetVisibility, change(200, ContractRepoState("public"))},
		{ScChangeNoContent, callSetVisibility, change(204, ports.RepoState{})},
		{ScChangeUnreadable, callSetVisibility, change(200, ports.RepoState{})},
		{ScChangeRejected, callSetVisibility, rejected},
		{ScChangePrimary, callSetVisibility, rateLimit(set, false, reset)},
		{ScChangeSecondary, callSetVisibility, rateLimit(set, true, time.Time{})},
		{ScChangeArchived, callSetVisibility, forbidden(set, false, ContractArchivedMessage)},
		{ScChangeForbidden, callSetVisibility, forbidden(set, true, ContractForbiddenMessage)},
		{ScChangeNotFound, callSetVisibility, unexpected(set, 404, ContractNotFoundMessage)},
		{ScChangeInProgress, callSetVisibility, unexpected(set, 422, ContractInProgressMessage)},
		{ScChangeInProgressE, callSetVisibility, unexpected(set, 422, ContractInProgressMessage)},
		{ScChangeRedirect, callSetVisibility, unexpected(set, 307, "redirect")},
		{ScChangeServerError, callSetVisibility, unexpected(set, 500, "")},
		{ScChangeNetwork, callSetVisibility, network(set, true)},
		{ScChangeBadValue, callSetVisibility, network(set, true)},
		{ScDeleteNoContent, callDeleteRepository, deletion(204)},
		{ScDeleteOK, callDeleteRepository, deletion(200)},
		{ScDeleteAccepted, callDeleteRepository, deletion(202)},
		{ScDeleteRejected, callDeleteRepository, rejected},
		{ScDeletePrimary, callDeleteRepository, rateLimit(del, false, reset)},
		{ScDeleteSecondary, callDeleteRepository, rateLimit(del, true, time.Time{})},
		{ScDeleteForbidden, callDeleteRepository, forbidden(del, false, ContractForbiddenMessage)},
		{ScDeleteSSO, callDeleteRepository, forbidden(del, true, ContractForbiddenMessage)},
		{ScDeleteNotFound, callDeleteRepository, unexpected(del, 404, ContractNotFoundMessage)},
		{ScDeleteConflict, callDeleteRepository, unexpected(del, 409, ContractDeleteRefusedMessage)},
		{ScDeleteInvalid, callDeleteRepository, unexpected(del, 422, ContractDeleteRefusedMessage)},
		{ScDeleteRedirect, callDeleteRepository, unexpected(del, 307, "redirect")},
		{ScDeleteServerError, callDeleteRepository, unexpected(del, 500, "")},
		{ScDeleteNetwork, callDeleteRepository, network(del, true)},
		{ScDeleteDropped, callDeleteRepository, network(del, false)},
		{ScByIDOK, callGetRepositoryByID, state(ContractRepoState("private"))},
		{ScByIDRejected, callGetRepositoryByID, rejected},
		{ScByIDPrimary, callGetRepositoryByID, rateLimit(get, false, reset)},
		{ScByIDForbiddenSSO, callGetRepositoryByID, forbidden(get, true, ContractForbiddenMessage)},
		{ScByIDNotFound, callGetRepositoryByID, unexpected(get, 404, ContractNotFoundMessage)},
		{ScByIDRedirect, callGetRepositoryByID, unexpected(get, 301, "redirect")},
		{ScByIDServerError, callGetRepositoryByID, unexpected(get, 500, "")},
		{ScByIDMalformed, callGetRepositoryByID, unexpected(get, 200, "malformed")},
		{ScByIDNetwork, callGetRepositoryByID, network(get, false)},
		{ScByIDNotPositive, callGetRepositoryByID, unexpected(get, 0, "blocked")},
	}
}

// RepositoryScenarios lists every repository contract scenario, so an
// implementation's staging can be checked for completeness.
func RepositoryScenarios() []RepositoryScenario {
	var out []RepositoryScenario
	for _, c := range repoCases() {
		out = append(out, c.sc)
	}
	return out
}

// RepositoryContract runs every scenario against the gateway that stage
// returns for it, then checks that a cancelled context makes every method
// return context.Canceled. Implementations must classify identically.
func RepositoryContract(t *testing.T, stage func(t *testing.T, sc RepositoryScenario) ports.RepositoryGateway) {
	t.Helper()
	for _, c := range repoCases() {
		t.Run(string(c.sc), func(t *testing.T) {
			got, err := invokeRepo(context.Background(), stage(t, c.sc), c.method, c.sc)
			c.check(t, got, err)
		})
	}
	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		for m, sc := range map[repoMethod]RepositoryScenario{callGetRepository: ScRepoOK, callSetVisibility: ScChangeOK,
			callDeleteRepository: ScDeleteNoContent, callGetRepositoryByID: ScByIDOK} {
			if _, err := invokeRepo(ctx, stage(t, sc), m, sc); !errors.Is(err, context.Canceled) {
				t.Errorf("method %d with a cancelled context: error = %v, want context.Canceled", m, err)
			}
		}
	})
}

func invokeRepo(ctx context.Context, gw ports.RepositoryGateway, m repoMethod, sc RepositoryScenario) (any, error) {
	access := ports.NewSecret(ContractAccessToken)
	switch m {
	case callGetRepository:
		return gw.GetRepository(ctx, access, ContractRepoOwner, ContractRepoName)
	case callDeleteRepository:
		return gw.DeleteRepository(ctx, access, ContractRepoOwner, ContractRepoName)
	case callGetRepositoryByID:
		id := ContractRepoID
		if sc == ScByIDNotPositive {
			id = 0
		}
		return gw.GetRepositoryByID(ctx, access, id)
	}
	visibility := "public"
	if sc == ScChangeBadValue {
		visibility = "internal"
	}
	return gw.SetVisibility(ctx, access, ContractRepoOwner, ContractRepoName, visibility)
}

// StageRepository scripts the fake Repository for a contract scenario, with
// the typed results the HTTP adapter produces for the same GitHub behavior.
func StageRepository(sc RepositoryScenario) *Repository {
	g := &Repository{}
	unexpected := func(step ports.Step, status int, detail string) error {
		return &ports.UnexpectedError{Step: step, Status: status, Detail: text.Sanitize(detail)}
	}
	get := func(err error) { g.Reads = []RepoReply{{Err: err}} }
	set := func(err error) { g.Changes = []VisibilityReply{{Err: err}} }
	del := func(err error) { g.Deletions = []DeletionReply{{Err: err}} }
	byID := func(err error) { g.ReadsByID = []RepoReply{{Err: err}} }
	const rd, vc, dl = ports.StepRepositoryRead, ports.StepVisibilityChange, ports.StepRepositoryDelete
	switch sc {
	case ScRepoOK:
		g.Reads = []RepoReply{{State: ContractRepoState("private")}}
	case ScRepoAbsentFields:
		g.Reads = []RepoReply{{}}
	case ScRepoRejected:
		get(ports.ErrRejected)
	case ScRepoPrimaryLimit:
		get(&ports.RateLimitError{Step: rd, ResetAt: ContractRateLimitReset})
	case ScRepoSecondary:
		get(&ports.RateLimitError{Step: rd, Secondary: true})
	case ScRepoForbidden:
		get(&ports.ForbiddenError{Step: rd, Detail: text.Sanitize(ContractForbiddenMessage)})
	case ScRepoForbiddenSSO:
		get(&ports.ForbiddenError{Step: rd, SSO: true, Detail: text.Sanitize(ContractForbiddenMessage)})
	case ScRepoNotFound:
		get(unexpected(rd, 404, ContractNotFoundMessage))
	case ScRepoRedirect:
		get(unexpected(rd, 301, "redirect not followed"))
	case ScRepoServerError:
		get(unexpected(rd, 502, ""))
	case ScRepoMalformed:
		get(unexpected(rd, 200, "malformed response body"))
	case ScRepoNetwork:
		get(&ports.NetworkError{Step: rd})
	case ScChangeOK:
		g.Changes = []VisibilityReply{{Change: ports.VisibilityChange{Status: 200, State: ContractRepoState("public")}}}
	case ScChangeNoContent:
		g.Changes = []VisibilityReply{{Change: ports.VisibilityChange{Status: 204}}}
	case ScChangeUnreadable:
		g.Changes = []VisibilityReply{{Change: ports.VisibilityChange{Status: 200}}}
	case ScChangeRejected:
		set(ports.ErrRejected)
	case ScChangePrimary:
		set(&ports.RateLimitError{Step: vc, ResetAt: ContractRateLimitReset})
	case ScChangeSecondary:
		set(&ports.RateLimitError{Step: vc, Secondary: true})
	case ScChangeArchived:
		set(&ports.ForbiddenError{Step: vc, Detail: text.Sanitize(ContractArchivedMessage)})
	case ScChangeForbidden:
		set(&ports.ForbiddenError{Step: vc, SSO: true, Detail: text.Sanitize(ContractForbiddenMessage)})
	case ScChangeNotFound:
		set(unexpected(vc, 404, ContractNotFoundMessage))
	case ScChangeInProgress:
		set(unexpected(vc, 422, "Failed to update visibility. "+ContractInProgressMessage))
	case ScChangeInProgressE:
		set(unexpected(vc, 422, "Validation Failed; "+ContractInProgressMessage))
	case ScChangeRedirect:
		set(unexpected(vc, 307, "redirect not followed"))
	case ScChangeServerError:
		set(unexpected(vc, 500, ""))
	case ScChangeNetwork:
		set(&ports.NetworkError{Step: vc, NotSent: true})
	case ScChangeBadValue:
		// No reply scripted: the fake refuses the argument before any request.
	case ScDeleteNoContent:
		g.Deletions = []DeletionReply{{Deletion: ports.RepositoryDeletion{Status: 204}}}
	case ScDeleteOK:
		g.Deletions = []DeletionReply{{Deletion: ports.RepositoryDeletion{Status: 200}}}
	case ScDeleteAccepted:
		g.Deletions = []DeletionReply{{Deletion: ports.RepositoryDeletion{Status: 202}}}
	case ScDeleteRejected:
		del(ports.ErrRejected)
	case ScDeletePrimary:
		del(&ports.RateLimitError{Step: dl, ResetAt: ContractRateLimitReset})
	case ScDeleteSecondary:
		del(&ports.RateLimitError{Step: dl, Secondary: true})
	case ScDeleteForbidden:
		del(&ports.ForbiddenError{Step: dl, Detail: text.Sanitize(ContractForbiddenMessage)})
	case ScDeleteSSO:
		del(&ports.ForbiddenError{Step: dl, SSO: true, Detail: text.Sanitize(ContractForbiddenMessage)})
	case ScDeleteNotFound:
		del(unexpected(dl, 404, ContractNotFoundMessage))
	case ScDeleteConflict:
		del(unexpected(dl, 409, ContractDeleteRefusedMessage))
	case ScDeleteInvalid:
		del(unexpected(dl, 422, ContractDeleteRefusedMessage))
	case ScDeleteRedirect:
		del(unexpected(dl, 307, "redirect not followed"))
	case ScDeleteServerError:
		del(unexpected(dl, 500, ""))
	case ScDeleteNetwork:
		del(&ports.NetworkError{Step: dl, NotSent: true})
	case ScDeleteDropped:
		del(&ports.NetworkError{Step: dl})
	case ScByIDOK:
		g.ReadsByID = []RepoReply{{State: ContractRepoState("private")}}
	case ScByIDRejected:
		byID(ports.ErrRejected)
	case ScByIDPrimary:
		byID(&ports.RateLimitError{Step: rd, ResetAt: ContractRateLimitReset})
	case ScByIDForbiddenSSO:
		byID(&ports.ForbiddenError{Step: rd, SSO: true, Detail: text.Sanitize(ContractForbiddenMessage)})
	case ScByIDNotFound:
		byID(unexpected(rd, 404, ContractNotFoundMessage))
	case ScByIDRedirect:
		byID(unexpected(rd, 301, "redirect not followed"))
	case ScByIDServerError:
		byID(unexpected(rd, 500, ""))
	case ScByIDMalformed:
		byID(unexpected(rd, 200, "malformed response body"))
	case ScByIDNetwork:
		byID(&ports.NetworkError{Step: rd})
	case ScByIDNotPositive:
		// No reply scripted: the fake refuses the identifier before any request.
	default:
		panic("testfakes: unstaged repository scenario " + string(sc))
	}
	return g
}
