package github

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// tokenJSON is a successful token-endpoint body with the contract pair.
var tokenJSON = fmt.Sprintf(`{"access_token":%q,"token_type":"bearer","scope":"repo","expires_in":%d,`+
	`"refresh_token":%q,"refresh_token_expires_in":15897600}`,
	testfakes.ContractAccessToken, int(testfakes.ContractAccessExpiresIn.Seconds()), testfakes.ContractRefreshToken)

var deviceCodeJSON = fmt.Sprintf(`{"device_code":%q,"user_code":%q,"verification_uri":%q,"expires_in":%d,"interval":%d}`,
	testfakes.ContractDeviceCode, testfakes.ContractUserCode, testfakes.ContractVerificationURI,
	int(testfakes.ContractDeviceExpiresIn.Seconds()), int(testfakes.ContractInterval.Seconds()))

const userJSON = `{"login":"octo-user","id":1,"type":"User","public_repos":2}`

// contractPageJSON is testfakes.ContractRepoPage on the wire (GraphQL shape
// observed in M-1).
var contractPageJSON = `{"data":{"viewer":{"repositories":{"totalCount":150,` +
	`"pageInfo":{"hasNextPage":true,"endCursor":"` + testfakes.ContractCursor + `"},"nodes":[` +
	`{"databaseId":101,"name":"alpha","owner":{"login":"octo-user"},"visibility":"PRIVATE",` +
	`"description":"First repository","pushedAt":"2026-03-01T02:30:00Z","isFork":false,"isArchived":false,` +
	`"defaultBranchRef":{"target":{"tree":{"entries":[{"name":"README.md","type":"blob"},{"name":"docs","type":"tree"},` +
	`{"name":"vendor-lib","type":"commit"},{"name":"link","type":"blob"},{"name":"odd","type":"weird"}]}}}},` +
	`{"databaseId":102,"name":"empty-repo","owner":{"login":"octo-user"},"visibility":"PUBLIC","description":null,` +
	`"pushedAt":null,"isFork":true,"isArchived":true,"defaultBranchRef":null},` +
	`{"databaseId":103,"name":"empty-root","owner":{"login":"octo-user"},"visibility":"PUBLIC","description":"",` +
	`"pushedAt":"2026-01-02T03:04:05Z","isFork":false,"isArchived":false,"defaultBranchRef":{"target":{"tree":{"entries":[]}}}}` +
	`]}}}}`

const emptyLastPageJSON = `{"data":{"viewer":{"repositories":{"totalCount":0,` +
	`"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[]}}}}`

const secondaryMessage = "You have exceeded a secondary rate limit. Please wait a few minutes before you try again."

// stageHandler is the GitHub behavior of each contract scenario, as seen on
// the wire. The shapes follow PoC-2/PoC-4 observations and GitHub's docs.
func stageHandler(sc testfakes.GatewayScenario) http.HandlerFunc {
	retry := strconv.Itoa(int(testfakes.ContractRetryAfter.Seconds()))
	reset := strconv.FormatInt(testfakes.ContractRateLimitReset.Unix(), 10)
	switch sc {
	case testfakes.ScDeviceCodeOK:
		return fixed(200, deviceCodeJSON)
	case testfakes.ScDeviceCodeForeignURL:
		return fixed(200, `{"device_code":"dc","user_code":"WDJB-MJHT","verification_uri":"https://github.com.evil.example/login/device","expires_in":900,"interval":5}`)
	case testfakes.ScDeviceFlowDisabled:
		return fixed(200, `{"error":"device_flow_disabled","error_description":"Device Flow must be explicitly enabled for this App"}`)
	case testfakes.ScDeviceCodeServerError:
		return fixed(502, `<html>Bad Gateway</html>`, "Content-Type", "text/html")
	case testfakes.ScPollPending:
		return fixed(200, `{"error":"authorization_pending","error_description":"The authorization request is still pending."}`)
	case testfakes.ScPollSlowDown:
		return fixed(200, `{"error":"slow_down","error_description":"Too many requests have been made in the same timeframe.","interval":10}`)
	case testfakes.ScPollGranted, testfakes.ScRefreshOK:
		return fixed(200, tokenJSON)
	case testfakes.ScPollDenied:
		return fixed(200, `{"error":"access_denied","error_description":"The authorization request was denied."}`)
	case testfakes.ScPollExpired:
		return fixed(200, `{"error":"expired_token","error_description":"The device code has expired."}`)
	case testfakes.ScPollIncorrectDeviceCode:
		return fixed(200, `{"error":"incorrect_device_code","error_description":"The device_code provided is not valid."}`)
	case testfakes.ScPollRedirect:
		return fixed(307, `{"message":"Temporary Redirect"}`, "Location", "https://example.invalid/login/oauth/access_token")
	case testfakes.ScPollMalformed:
		return fixed(200, `{"access_token":`)
	case testfakes.ScPollRateLimited:
		return fixed(429, `{"message":"Too Many Requests"}`, "Retry-After", retry)
	case testfakes.ScRefreshRejected:
		return fixed(200, `{"error":"bad_refresh_token","error_description":"The refresh token passed is incorrect or expired."}`)
	case testfakes.ScRefreshServerError:
		return fixed(500, `{"message":"Server Error"}`)
	case testfakes.ScUserOK:
		return fixed(200, userJSON, "X-OAuth-Scopes", testfakes.ContractScopesHeader)
	case testfakes.ScUserRejected:
		return fixed(401, `{"message":"Bad credentials","documentation_url":"https://docs.github.com/rest","status":"401"}`)
	case testfakes.ScUserPrimaryRateLimit:
		return fixed(403, `{"message":"API rate limit exceeded for user ID 1."}`,
			"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset)
	case testfakes.ScUserSecondaryRateLimit:
		return fixed(403, `{"message":"You have exceeded a secondary rate limit. Please wait a few minutes before you try again."}`,
			"X-RateLimit-Remaining", "4999", "X-RateLimit-Reset", reset, "Retry-After", retry)
	case testfakes.ScUserForbidden:
		return fixed(403, `{"message":"Resource not accessible by integration"}`,
			"X-RateLimit-Remaining", "4999", "X-RateLimit-Reset", reset)
	case testfakes.ScUserNoScopesHeader:
		return fixed(200, userJSON)
	case testfakes.ScUserServerError:
		return fixed(503, `{"message":"Service Unavailable"}`)
	case testfakes.ScListOK:
		return fixed(200, contractPageJSON, "X-RateLimit-Remaining", "4999", "X-RateLimit-Reset", reset)
	case testfakes.ScListLastEmpty:
		return fixed(200, emptyLastPageJSON, "X-RateLimit-Remaining", "4998")
	case testfakes.ScListRejected:
		return fixed(401, `{"message":"Bad credentials","documentation_url":"https://docs.github.com/graphql"}`)
	case testfakes.ScListPrimaryRateLimit:
		return fixed(403, `{"message":"API rate limit exceeded for user ID 1."}`,
			"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset)
	case testfakes.ScListTypedRateLimit:
		return fixed(200, `{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded for user ID 1."}]}`,
			"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset)
	case testfakes.ScListSecondary200:
		return fixed(200, `{"errors":[{"message":"`+secondaryMessage+`"}]}`,
			"X-RateLimit-Remaining", "4990", "X-RateLimit-Reset", reset, "Retry-After", retry)
	case testfakes.ScListSecondary403:
		return fixed(403, `{"message":"`+secondaryMessage+`"}`,
			"X-RateLimit-Remaining", "4990", "X-RateLimit-Reset", reset, "Retry-After", retry)
	case testfakes.ScListBare429:
		return fixed(429, `{"message":"Too Many Requests"}`)
	case testfakes.ScListRetryAfterOnly403:
		return fixed(403, `{"message":"Forbidden"}`, "X-RateLimit-Remaining", "4990", "Retry-After", retry)
	case testfakes.ScListForbidden:
		return fixed(403, `{"message":"`+testfakes.ContractForbiddenMessage+`"}`,
			"X-RateLimit-Remaining", "4999", "X-RateLimit-Reset", reset)
	case testfakes.ScListForbiddenSSO:
		return fixed(403, `{"message":"`+testfakes.ContractForbiddenMessage+`"}`,
			"X-RateLimit-Remaining", "4999", "X-GitHub-SSO", "required; url=https://github.com/orgs/x/sso?authorization_request=abc")
	case testfakes.ScListRedirect:
		return fixed(307, `{"message":"Temporary Redirect"}`, "Location", "https://example.invalid/graphql")
	case testfakes.ScListServerError:
		return fixed(502, `<html>Bad Gateway</html>`, "Content-Type", "text/html")
	case testfakes.ScListMalformed:
		return fixed(200, `{"data":`)
	case testfakes.ScListGraphQLError:
		return fixed(200, strings.TrimSuffix(contractPageJSON, "}")+
			`,"errors":[{"type":"SOMETHING","path":["viewer"],"message":"`+testfakes.ContractGraphQLErrorMessage+`"}]}`)
	case testfakes.ScListUnreadableRoot:
		return fixed(200, strings.Replace(contractPageJSON, `{"target":{"tree":{"entries":[]}}}`, `{"target":{}}`, 1))
	}
	return nil // network scenarios are staged by closing the servers
}

func stageAdapter(t *testing.T, sc testfakes.GatewayScenario) ports.GitHubGateway {
	switch sc {
	case testfakes.ScDeviceCodeNetwork, testfakes.ScPollNetwork, testfakes.ScUserNetwork, testfakes.ScListNetwork:
		s, c := newStub(t, fixed(200, `{}`))
		s.auth.Close()
		s.api.Close() // connection refused
		return c
	}
	h := stageHandler(sc)
	if h == nil {
		t.Fatalf("scenario %q is not staged for the HTTP adapter", sc)
	}
	_, c := newStub(t, h)
	return c
}

func TestAdapterGatewayContract(t *testing.T) { // QA-A09, plan P-5
	testfakes.GatewayContract(t, stageAdapter)
}
