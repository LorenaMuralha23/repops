package github

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// repoBody is a repository body on the wire for the fixture repository.
func repoBody(visibility string) string {
	return `{"id":101,"node_id":"R_1","name":"alpha","full_name":"octo-user/alpha","owner":{"login":"octo-user","id":1},` +
		`"private":` + strconv.FormatBool(visibility == "private") + `,"visibility":"` + visibility + `",` +
		`"fork":false,"archived":false,"default_branch":"main"}`
}

const (
	archivedBody   = `{"message":"` + testfakes.ContractArchivedMessage + `","documentation_url":"https://docs.github.com/rest"}`
	inProgressMsg  = `{"message":"Failed to update visibility. ` + testfakes.ContractInProgressMessage + `","documentation_url":"https://docs.github.com/rest"}`
	inProgressErrs = `{"message":"Validation Failed","errors":[{"resource":"Repository","code":"custom","message":"` +
		testfakes.ContractInProgressMessage + `"}],"documentation_url":"https://docs.github.com/rest"}`
	notFoundBody = `{"message":"` + testfakes.ContractNotFoundMessage + `","documentation_url":"https://docs.github.com/rest"}`
	refusedBody  = `{"message":"` + testfakes.ContractDeleteRefusedMessage + `","documentation_url":"https://docs.github.com/rest"}`
)

// repoStageHandler is the GitHub behavior of each repository contract
// scenario on the wire (shapes follow PoC-4 and GitHub's REST reference).
func repoStageHandler(sc testfakes.RepositoryScenario) http.HandlerFunc {
	retry := strconv.Itoa(int(testfakes.ContractRetryAfter.Seconds()))
	reset := strconv.FormatInt(testfakes.ContractRateLimitReset.Unix(), 10)
	sso := "required; url=https://github.com/orgs/x/sso?authorization_request=abc"
	switch sc {
	case testfakes.ScRepoOK, testfakes.ScByIDOK:
		return fixed(200, repoBody("private"))
	case testfakes.ScRepoAbsentFields:
		return fixed(200, `{}`)
	case testfakes.ScRepoRejected, testfakes.ScChangeRejected, testfakes.ScDeleteRejected, testfakes.ScByIDRejected:
		return fixed(401, `{"message":"Bad credentials","documentation_url":"https://docs.github.com/rest"}`)
	case testfakes.ScRepoPrimaryLimit, testfakes.ScChangePrimary, testfakes.ScDeletePrimary, testfakes.ScByIDPrimary:
		return fixed(403, `{"message":"API rate limit exceeded for user ID 1."}`, "X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset)
	case testfakes.ScRepoSecondary, testfakes.ScChangeSecondary, testfakes.ScDeleteSecondary:
		return fixed(403, `{"message":"`+secondaryMessage+`"}`, "X-RateLimit-Remaining", "4990", "Retry-After", retry)
	case testfakes.ScRepoForbidden, testfakes.ScDeleteForbidden:
		return fixed(403, `{"message":"`+testfakes.ContractForbiddenMessage+`"}`, "X-RateLimit-Remaining", "4999")
	case testfakes.ScRepoForbiddenSSO, testfakes.ScChangeForbidden, testfakes.ScDeleteSSO, testfakes.ScByIDForbiddenSSO:
		return fixed(403, `{"message":"`+testfakes.ContractForbiddenMessage+`"}`, "X-RateLimit-Remaining", "4999", "X-GitHub-SSO", sso)
	case testfakes.ScRepoNotFound, testfakes.ScChangeNotFound, testfakes.ScDeleteNotFound, testfakes.ScByIDNotFound:
		return fixed(404, notFoundBody)
	case testfakes.ScRepoRedirect, testfakes.ScByIDRedirect:
		return fixed(301, `{"message":"Moved Permanently"}`, "Location", "https://example.invalid/repositories/101")
	case testfakes.ScRepoServerError:
		return fixed(502, `<html>Bad Gateway</html>`, "Content-Type", "text/html")
	case testfakes.ScRepoMalformed, testfakes.ScByIDMalformed:
		return fixed(200, `{"id":`)
	case testfakes.ScChangeOK:
		return fixed(200, repoBody("public"))
	case testfakes.ScChangeNoContent:
		return fixed(204, ``)
	case testfakes.ScChangeUnreadable:
		return fixed(200, `{"id":101,"visibi`)
	case testfakes.ScChangeArchived:
		return fixed(403, archivedBody, "X-RateLimit-Remaining", "4999")
	case testfakes.ScChangeInProgress:
		return fixed(422, inProgressMsg)
	case testfakes.ScChangeInProgressE:
		return fixed(422, inProgressErrs)
	case testfakes.ScChangeRedirect, testfakes.ScDeleteRedirect:
		return fixed(307, `{"message":"Temporary Redirect"}`, "Location", "https://example.invalid/repositories/101")
	case testfakes.ScChangeServerError, testfakes.ScDeleteServerError, testfakes.ScByIDServerError:
		return fixed(500, `{"message":"Server Error"}`)
	case testfakes.ScChangeBadValue, testfakes.ScByIDNotPositive:
		return fixed(200, repoBody("public")) // must never be reached
	case testfakes.ScDeleteNoContent:
		return fixed(204, ``)
	case testfakes.ScDeleteOK:
		return fixed(200, repoBody("private"))
	case testfakes.ScDeleteAccepted:
		return fixed(202, `{}`)
	case testfakes.ScDeleteConflict:
		return fixed(409, refusedBody)
	case testfakes.ScDeleteInvalid:
		return fixed(422, refusedBody)
	case testfakes.ScDeleteDropped:
		return func(w http.ResponseWriter, _ *http.Request) { // the request arrived; no answer
			if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = conn.Close()
			}
		}
	}
	return nil // network scenarios are staged by closing the servers
}

func stageRepositoryAdapter(t *testing.T, sc testfakes.RepositoryScenario) ports.RepositoryGateway {
	switch sc {
	case testfakes.ScRepoNetwork, testfakes.ScChangeNetwork, testfakes.ScDeleteNetwork, testfakes.ScByIDNetwork:
		s, c := newStub(t, fixed(200, `{}`))
		s.auth.Close()
		s.api.Close() // connection refused: no connection is ever obtained
		return c
	}
	h := repoStageHandler(sc)
	if h == nil {
		t.Fatalf("scenario %q is not staged for the HTTP adapter", sc)
	}
	_, c := newStub(t, h)
	return c
}

func TestAdapterRepositoryContract(t *testing.T) { // QA-A09, UC-04 plan §4.2, §9 slice 2
	testfakes.RepositoryContract(t, stageRepositoryAdapter)
}

func TestAdapterStagesEveryRepositoryScenario(t *testing.T) {
	for _, sc := range testfakes.RepositoryScenarios() {
		switch sc {
		case testfakes.ScRepoNetwork, testfakes.ScChangeNetwork, testfakes.ScDeleteNetwork, testfakes.ScByIDNetwork:
			continue
		}
		if repoStageHandler(sc) == nil {
			t.Errorf("scenario %q has no handler", sc)
		}
	}
}
