package github

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// want describes an expected classification. Exactly one field is set.
type want struct {
	unexpected int // HTTP status of the expected *UnexpectedError (-1 for "any")
	detail     string
	is         error
	rateLimit  *ports.RateLimitError
}

func checkErr(t *testing.T, err error, w want) {
	t.Helper()
	switch {
	case w.is != nil:
		if !errors.Is(err, w.is) {
			t.Fatalf("error = %v, want %v", err, w.is)
		}
	case w.rateLimit != nil:
		var r *ports.RateLimitError
		if !errors.As(err, &r) {
			t.Fatalf("error = %v, want *RateLimitError", err)
		}
		if r.Secondary != w.rateLimit.Secondary || !r.ResetAt.Equal(w.rateLimit.ResetAt) || r.RetryAfter != w.rateLimit.RetryAfter {
			t.Fatalf("RateLimitError = %+v, want %+v", *r, *w.rateLimit)
		}
	default:
		var u *ports.UnexpectedError
		if !errors.As(err, &u) {
			t.Fatalf("error = %v, want *UnexpectedError", err)
		}
		if w.unexpected != -1 && u.Status != w.unexpected {
			t.Fatalf("status = %d, want %d", u.Status, w.unexpected)
		}
		if !strings.Contains(u.Detail.String(), w.detail) {
			t.Fatalf("detail %q lacks %q", u.Detail, w.detail)
		}
	}
}

func TestDeviceCodeClassification(t *testing.T) { // P-5 rows "Device code", AC-09 URL clause
	ok := `"device_code":"dc","user_code":"AB-CD","expires_in":900,"interval":5`
	cases := []struct {
		name   string
		status int
		body   string
		want   want
	}{
		{"URL with another scheme", 200, `{` + ok + `,"verification_uri":"http://github.com/login/device"}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL on a look-alike host", 200, `{` + ok + `,"verification_uri":"https://github.com.evil.example/x"}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL with userinfo trick", 200, `{` + ok + `,"verification_uri":"https://github.com@evil.example/"}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL without path slash", 200, `{` + ok + `,"verification_uri":"https://github.com"}`, want{unexpected: 200, detail: "verification URL"}},
		// QA-V13: strict parse, not only a prefix.
		{"URL with an embedded newline", 200, `{` + ok + `,"verification_uri":` + jsonString("https://github.com/login/device\nhttps://evil.example/") + `}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL with ESC", 200, `{` + ok + `,"verification_uri":` + jsonString("https://github.com/login/device\x1b[2K") + `}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL with a trailing space", 200, `{` + ok + `,"verification_uri":"https://github.com/login/device "}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL with an inner space", 200, `{` + ok + `,"verification_uri":"https://github.com/login/device https://evil.example/"}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL with a backslash", 200, `{` + ok + `,"verification_uri":` + jsonString("https://github.com/\\evil.example") + `}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL with bidi override", 200, `{` + ok + `,"verification_uri":` + jsonString("https://github.com/login/\U0000202Edevice") + `}`, want{unexpected: 200, detail: "verification URL"}},
		// QA-V21 (A05): JSON decoding turns an invalid byte into U+FFFD.
		{"URL with an invalid UTF-8 byte", 200, `{` + ok + `,"verification_uri":"https://github.com/login/dev` + "\xff" + `ice"}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL with an escaped U+FFFD", 200, `{` + ok + `,"verification_uri":"https://github.com/login/dev�ice"}`, want{unexpected: 200, detail: "verification URL"}},
		{"URL with a percent-encoded host trick", 200, `{` + ok + `,"verification_uri":"https://github.com/%zz"}`, want{unexpected: 200, detail: "verification URL"}},
		{"missing user code", 200, `{"device_code":"dc","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`, want{unexpected: 200, detail: "incomplete"}},
		{"missing interval", 200, `{"device_code":"dc","user_code":"AB","verification_uri":"https://github.com/login/device","expires_in":900}`, want{unexpected: 200, detail: "incomplete"}},
		{"zero expiry", 200, `{"device_code":"dc","user_code":"AB","verification_uri":"https://github.com/login/device","expires_in":0,"interval":5}`, want{unexpected: 200, detail: "incomplete"}},
		{"absurd interval", 200, `{"device_code":"dc","user_code":"AB","verification_uri":"https://github.com/login/device","expires_in":900,"interval":99999999999}`, want{unexpected: 200, detail: "incomplete"}},
		{"malformed JSON", 200, `not json`, want{unexpected: 200, detail: "malformed"}},
		{"wrong field type", 200, `{"device_code":1}`, want{unexpected: 200, detail: "malformed"}},
		{"unknown error code", 200, `{"error":"brand_new_error","error_description":"something"}`, want{unexpected: 200, detail: "brand_new_error: something"}},
		{"error with 400", 400, `{"error":"unsupported_grant_type"}`, want{unexpected: 400, detail: "unsupported_grant_type"}},
		{"404 without body", 404, ``, want{unexpected: 404}},
		{"500", 500, `{}`, want{unexpected: 500}},
		{"429 rate limit", 429, `{}`, want{rateLimit: &ports.RateLimitError{Secondary: true}}},
		{"403 primary rate limit", 403, `{}`, want{rateLimit: &ports.RateLimitError{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := fixed(tc.status, tc.body)
			if tc.name == "403 primary rate limit" {
				h = fixed(tc.status, tc.body, "X-RateLimit-Remaining", "0")
			}
			_, c := newStub(t, h)
			_, err := c.RequestDeviceCode(context.Background(), []string{"repo"})
			checkErr(t, err, tc.want)
		})
	}
}

func TestPollClassification(t *testing.T) { // P-5 rows "Poll", AC-44
	cases := []struct {
		name    string
		status  int
		body    string
		headers []string
		want    want
		result  *ports.PollResult
	}{
		{"device_flow_disabled", 200, `{"error":"device_flow_disabled"}`, nil, want{unexpected: 200, detail: "device_flow_disabled"}, nil},
		{"unsupported_grant_type", 200, `{"error":"unsupported_grant_type"}`, nil, want{unexpected: 200, detail: "unsupported_grant_type"}, nil},
		{"incorrect_client_credentials", 200, `{"error":"incorrect_client_credentials"}`, nil, want{unexpected: 200, detail: "incorrect_client_credentials"}, nil},
		{"unknown error code", 200, `{"error":"zzz"}`, nil, want{unexpected: 200, detail: "zzz"}, nil},
		{"200 without token or error", 200, `{"token_type":"bearer"}`, nil, want{unexpected: 200, detail: "no access token"}, nil},
		{"negative expiry", 200, `{"access_token":"a","expires_in":-1}`, nil, want{unexpected: 200, detail: "malformed"}, nil},
		{"5xx with a pending body", 502, `{"error":"authorization_pending"}`, nil, want{unexpected: 502}, nil},
		{"pending sent with 400", 400, `{"error":"authorization_pending"}`, nil, want{}, &ports.PollResult{Status: ports.PollPending}},
		{"slow_down without interval", 200, `{"error":"slow_down"}`, nil, want{}, &ports.PollResult{Status: ports.PollSlowDown}},
		{"slow_down with absurd interval", 200, `{"error":"slow_down","interval":99999999999}`, nil, want{}, &ports.PollResult{Status: ports.PollSlowDown}},
		{"granted without expiry", 200, `{"access_token":"a","token_type":"bearer"}`, nil, want{}, &ports.PollResult{Status: ports.PollGranted}},
		{"403 secondary rate limit by message", 403, `{"message":"You have exceeded a secondary rate limit."}`, []string{"X-RateLimit-Remaining", "10"}, want{rateLimit: &ports.RateLimitError{Secondary: true}}, nil},
		{"403 not a rate limit", 403, `{"message":"Forbidden"}`, []string{"X-RateLimit-Remaining", "10"}, want{unexpected: 403, detail: "Forbidden"}, nil},
		{"401 without body", 401, ``, nil, want{unexpected: 401}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, c := newStub(t, fixed(tc.status, tc.body, tc.headers...))
			got, err := c.PollDeviceToken(context.Background(), testfakes.ContractDeviceCodeInput())
			if tc.result != nil {
				if err != nil {
					t.Fatalf("error = %v", err)
				}
				if got.Status != tc.result.Status || got.Interval != tc.result.Interval || got.Tokens.AccessExpiresIn != 0 {
					t.Fatalf("result = %+v, want %+v", got, *tc.result)
				}
				return
			}
			checkErr(t, err, tc.want)
		})
	}
}

func TestRefreshClassification(t *testing.T) { // P-5 rows "Refresh"; A-2 policy is the caller's
	cases := []struct {
		name   string
		status int
		body   string
		want   want
	}{
		{"any error code is a rejection", 200, `{"error":"unauthorized_client"}`, want{is: ports.ErrRejected}},
		{"error with 400", 400, `{"error":"bad_refresh_token"}`, want{is: ports.ErrRejected}},
		{"400 without body", 400, ``, want{is: ports.ErrRejected}},
		{"401 without body", 401, `<html>`, want{is: ports.ErrRejected}},
		{"redirect", 302, ``, want{unexpected: 302, detail: "redirect"}},
		{"malformed 200", 200, `{`, want{unexpected: 200, detail: "malformed"}},
		{"200 without token", 200, `{}`, want{unexpected: 200, detail: "no access token"}},
		{"404", 404, `{}`, want{unexpected: 404}},
		{"429", 429, `{}`, want{rateLimit: &ports.RateLimitError{Secondary: true}}},
		{"5xx with an error body is a server error, not a rejection", 503, `{"error":"bad_refresh_token"}`, want{unexpected: 503}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, c := newStub(t, fixed(tc.status, tc.body))
			_, err := c.RefreshToken(context.Background(), ports.NewSecret("r"))
			checkErr(t, err, tc.want)
		})
	}
	t.Run("rotation without a new refresh token", func(t *testing.T) {
		_, c := newStub(t, fixed(200, `{"access_token":"a2","expires_in":28800}`))
		ts, err := c.RefreshToken(context.Background(), ports.NewSecret("r"))
		if err != nil || ts.Access.Reveal() != "a2" || !ts.Refresh.IsEmpty() || ts.AccessExpiresIn != 8*time.Hour {
			t.Fatalf("TokenSet expiry %v, refresh empty %v, err %v", ts.AccessExpiresIn, ts.Refresh.IsEmpty(), err)
		}
	})
}

func TestUserClassification(t *testing.T) { // P-5 rows "GET /user", BR-18 rate limits
	reset := time.Unix(1800000123, 0)
	cases := []struct {
		name    string
		status  int
		body    string
		headers []string
		want    want
	}{
		{"429 primary", 429, `{}`, []string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", "1800000123"}, want{rateLimit: &ports.RateLimitError{ResetAt: reset}}},
		{"403 with retry-after only", 403, `{"message":"x"}`, []string{"Retry-After", "30"}, want{rateLimit: &ports.RateLimitError{Secondary: true, RetryAfter: 30 * time.Second}}},
		{"403 abuse detection message", 403, `{"message":"You have triggered an abuse detection mechanism."}`, nil, want{rateLimit: &ports.RateLimitError{Secondary: true}}},
		{"403 primary with unparsable reset", 403, `{}`, []string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", "soon"}, want{rateLimit: &ports.RateLimitError{}}},
		{"403 SSO, not a rate limit", 403, `{"message":"Resource protected by organization SAML enforcement."}`, []string{"X-GitHub-SSO", "required; url=https://github.com/x", "X-RateLimit-Remaining", "4999"}, want{unexpected: 403, detail: "SAML"}},
		{"404", 404, `{"message":"Not Found"}`, nil, want{unexpected: 404, detail: "Not Found"}},
		{"200 without login", 200, `{"id":1}`, []string{"X-OAuth-Scopes", "repo"}, want{unexpected: 200, detail: "login"}},
		{"200 malformed", 200, `[`, []string{"X-OAuth-Scopes", "repo"}, want{unexpected: 200, detail: "malformed"}},
		{"204", 204, ``, nil, want{unexpected: 204}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, c := newStub(t, fixed(tc.status, tc.body, tc.headers...))
			_, err := c.GetUser(context.Background(), ports.NewSecret("tok"))
			checkErr(t, err, tc.want)
		})
	}
	t.Run("empty scopes header means no scopes", func(t *testing.T) {
		_, c := newStub(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header()["X-Oauth-Scopes"] = []string{""}
			reply(w, 200, userJSON)
		})
		u, err := c.GetUser(context.Background(), ports.NewSecret("tok"))
		if err != nil || u.Scopes == nil || len(u.Scopes) != 0 {
			t.Fatalf("user = %+v, err = %v; want empty, non-nil scopes", u, err)
		}
	})
	t.Run("scopes are trimmed, de-duplicated and sorted", func(t *testing.T) {
		_, c := newStub(t, fixed(200, userJSON, "X-OAuth-Scopes", " repo ,delete_repo,repo,, read:org"))
		u, err := c.GetUser(context.Background(), ports.NewSecret("tok"))
		if err != nil || strings.Join(u.Scopes, " ") != "delete_repo read:org repo" {
			t.Fatalf("scopes = %v, err = %v", u.Scopes, err)
		}
	})
}

func TestDetailRedactsUnknownGitHubTokens(t *testing.T) { // defense in depth for AC-29
	raw := "echo ghu_unknownTOKEN123 and gho_x and github_pat_11ABC_def and ghs_s and ghr_r and ghp_p end"
	got := safeDetail("", raw, nil).String()
	for _, leaked := range []string{"ghu_unknownTOKEN123", "gho_x", "github_pat_11ABC_def", "ghs_s", "ghr_r", "ghp_p"} {
		if strings.Contains(got, leaked) {
			t.Errorf("detail %q still contains %q", got, leaked)
		}
	}
	if !strings.HasPrefix(got, "echo "+ports.Redacted) || !strings.HasSuffix(got, " end") {
		t.Errorf("detail = %q", got)
	}
}

func TestVerificationURLAccepted(t *testing.T) { // QA-V13: what GitHub really sends still passes
	for _, u := range []string{"https://github.com/login/device", "https://github.com/login/device?x=1"} {
		body := `{"device_code":"dc","user_code":"AB","verification_uri":"` + u + `","expires_in":900,"interval":5}`
		_, c := newStub(t, fixed(200, body))
		dc, err := c.RequestDeviceCode(context.Background(), []string{"repo"})
		if err != nil || dc.VerificationURI.String() != u {
			t.Errorf("%s: URL %q, err %v", u, dc.VerificationURI, err)
		}
	}
}
