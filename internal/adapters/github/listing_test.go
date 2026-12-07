package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// node is one repository node as GitHub sends it; set overrides fields by
// key with raw JSON, and an empty value removes the key.
func node(id int, set map[string]string) string {
	fields := []struct{ k, v string }{
		{"databaseId", strconv.Itoa(id)},
		{"name", fmt.Sprintf(`"repo-%d"`, id)},
		{"owner", `{"login":"octo-user"}`},
		{"visibility", `"PUBLIC"`},
		{"description", `"a repository"`},
		{"pushedAt", `"2026-03-01T02:30:00Z"`},
		{"isFork", "false"},
		{"isArchived", "false"},
		{"defaultBranchRef", `{"target":{"tree":{"entries":[{"name":"README.md","type":"blob"}]}}}`},
	}
	var parts []string
	for _, f := range fields {
		v, ok := set[f.k]
		if !ok {
			v = f.v
		}
		if v != "" {
			parts = append(parts, `"`+f.k+`":`+v)
		}
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// page is a listing response; total, pageInfo and nodes are raw JSON (an
// empty total or pageInfo removes the key).
func page(total, pageInfo string, nodes ...string) string {
	var parts []string
	if total != "" {
		parts = append(parts, `"totalCount":`+total)
	}
	if pageInfo != "" {
		parts = append(parts, `"pageInfo":`+pageInfo)
	}
	parts = append(parts, `"nodes":[`+strings.Join(nodes, ",")+`]`)
	return `{"data":{"viewer":{"repositories":{` + strings.Join(parts, ",") + `}}}}`
}

const lastPage = `{"hasNextPage":false,"endCursor":null}`

func nodes(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = node(i+1, nil)
	}
	return out
}

func list(c *Client, after string) (ports.RepoPage, error) {
	return c.ListOwnedRepositories(context.Background(), ports.NewSecret("tok"), after)
}

func TestListQueryIsConstantReadOnlyAndOrdered(t *testing.T) { // AC-34, AC-38, AC-06 (request part), S-11, S-15, FR-07
	q := listQuery
	if !strings.HasPrefix(q, "query ListOwnedRepositories(") {
		t.Fatalf("the listing is not a named query operation: %.40q", q)
	}
	lower := strings.ToLower(q)
	for _, banned := range []string{"mutation", "subscription", "%", "isfork:", "isarchived:", "islocked:",
		"privacy:", "visibility:", " affiliations:"} {
		if strings.Contains(lower, banned) {
			t.Errorf("query contains %q", banned)
		}
	}
	for _, want := range []string{"$first: Int!", "$after: String", "first: $first, after: $after",
		"ownerAffiliations: [OWNER]", "orderBy: {field: CREATED_AT, direction: ASC}",
		"totalCount", "pageInfo { hasNextPage endCursor }", "databaseId", "owner { login }",
		"defaultBranchRef { target { ... on Commit { tree { entries { name type } } } } }"} {
		if strings.Count(q, want) != 1 {
			t.Errorf("query has %d copies of %q, want 1", strings.Count(q, want), want)
		}
	}
}

func TestListingRequestShape(t *testing.T) { // AC-01 (cursor as a variable), AC-26, AC-27, AC-34, S-15
	pages := []string{contractPageJSON, emptyLastPageJSON}
	s, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, pages[0])
		pages = pages[1:]
	})
	access := ports.NewSecret(sentinelAccess)
	p1, err := c.ListOwnedRepositories(context.Background(), access, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListOwnedRepositories(context.Background(), access, p1.EndCursor); err != nil {
		t.Fatal(err)
	}
	reqs := s.requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(reqs))
	}
	wantAfter := []any{nil, testfakes.ContractCursor}
	for i, r := range reqs {
		if r.Method != http.MethodPost || r.Path != "/graphql" || r.RawQuery != "" || r.Host != strings.TrimPrefix(s.api.URL, "http://") {
			t.Errorf("request %d: %s %s%s?%s", i, r.Method, r.Host, r.Path, r.RawQuery)
		}
		if r.Authorization != "Bearer "+sentinelAccess {
			t.Errorf("request %d: the token is not in the Authorization header", i)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("request %d: Content-Type %q", i, ct)
		}
		var body struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
			t.Fatalf("request %d body is not JSON: %v", i, err)
		}
		if body.Query != listQuery {
			t.Errorf("request %d: the query text differs from the constant", i)
		}
		if len(body.Variables) != 2 || body.Variables["first"] != float64(50) || body.Variables["after"] != wantAfter[i] {
			t.Errorf("request %d variables = %v, want first 50, after %v", i, body.Variables, wantAfter[i])
		}
		assertNoSentinel(t, "request body", r.Body)
		assertNoSentinel(t, "request URL", r.URL)
		if strings.Contains(r.URL, testfakes.ContractCursor) {
			t.Errorf("request %d: the cursor travels in the URL", i)
		}
	}
}

func TestListingParsesValues(t *testing.T) { // AC-02, AC-03 (adapter part), S-6 support
	body := page("2", lastPage,
		node(7, map[string]string{"visibility": `"INTERNAL"`, "description": `"x\u001b[2J\n"`,
			"pushedAt": `"2026-03-01T01:30:00+02:00"`, "isFork": "true", "isArchived": "true"}),
		node(8, map[string]string{"description": "null", "pushedAt": "null", "defaultBranchRef": "null"}))
	_, c := newStub(t, fixed(200, body))
	p, err := list(c, "")
	if err != nil {
		t.Fatal(err)
	}
	a, b := p.Repos[0], p.Repos[1]
	if a.Visibility != "INTERNAL" || a.Description != "x\x1b[2J\n" || !a.IsFork || !a.IsArchived ||
		!a.PushedAt.Equal(time.Date(2026, 2, 28, 23, 30, 0, 0, time.UTC)) || a.PushedAt.Location() != time.UTC {
		t.Errorf("first entry = %+v (raw text is kept; sanitizing is the renderer's job)", a)
	}
	if b.Description != "" || !b.PushedAt.IsZero() || b.HasDefaultBranch || b.RootEntries != nil {
		t.Errorf("second entry = %+v", b)
	}
	if p.TotalCount != 2 || p.HasNextPage || p.EndCursor != "" {
		t.Errorf("page = %+v", p)
	}
}

func TestListingClassification(t *testing.T) { // AC-12..AC-17 (adapter part); spec §4.5 rows 1-7; A-2..A-5
	ok := page("1", lastPage, node(1, nil))
	reset := strconv.FormatInt(testfakes.ContractRateLimitReset.Unix(), 10)
	primary := func(resetAt time.Time) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			var r *ports.RateLimitError
			if !errors.As(err, &r) || r.Secondary || !r.ResetAt.Equal(resetAt) || r.Step != ports.StepListing {
				t.Fatalf("error = %#v, want primary rate limit, reset %v", err, resetAt)
			}
		}
	}
	secondary := func(retry time.Duration) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			var r *ports.RateLimitError
			if !errors.As(err, &r) || !r.Secondary || r.RetryAfter != retry {
				t.Fatalf("error = %#v, want secondary rate limit, retry %v", err, retry)
			}
		}
	}
	unexp := func(status int, detail string) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			var u *ports.UnexpectedError
			if !errors.As(err, &u) || u.Status != status || u.Step != ports.StepListing ||
				!strings.Contains(u.Detail.String(), detail) {
				t.Fatalf("error = %v, want UnexpectedError %d with %q", err, status, detail)
			}
		}
	}
	forbidden := func(sso bool, detail string) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			var f *ports.ForbiddenError
			if !errors.As(err, &f) || f.SSO != sso || !strings.Contains(f.Detail.String(), detail) {
				t.Fatalf("error = %v, want ForbiddenError SSO=%v with %q", err, sso, detail)
			}
			var r *ports.RateLimitError
			if errors.As(err, &r) {
				t.Fatal("a 403 without rate-limit signals was a rate limit")
			}
		}
	}
	success := func(t *testing.T, err error) {
		if err != nil {
			t.Fatalf("error = %v, want a page", err)
		}
	}
	cases := []struct {
		name    string
		status  int
		body    string
		headers []string
		check   func(*testing.T, error)
	}{
		{"200 data, no error, remaining 0 is not a rate limit (AC-13 negative)", 200, ok,
			[]string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset}, success},
		{"200 RATE_LIMITED with remaining 0 and reset (A-2)", 200,
			`{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`,
			[]string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset}, primary(testfakes.ContractRateLimitReset)},
		{"200 RATE_LIMITED without headers (A-2)", 200, `{"data":null,"errors":[{"type":"RATE_LIMITED","message":"x"}]}`,
			nil, primary(time.Time{})},
		{"403 RATE_LIMITED with remaining > 0 (A-2, any status)", 403, `{"errors":[{"type":"RATE_LIMITED","message":"x"}]}`,
			[]string{"X-RateLimit-Remaining", "12"}, primary(time.Time{})},
		{"200 untyped error with remaining 0 stays unexpected (A-2 as written, no refinement)", 200,
			`{"data":null,"errors":[{"message":"API rate limit exceeded"}]}`,
			[]string{"X-RateLimit-Remaining", "0"}, unexp(200, "API rate limit exceeded")},
		{"403 remaining 0 without reset (AC-13)", 403, `{"message":"API rate limit exceeded"}`,
			[]string{"X-RateLimit-Remaining", "0"}, primary(time.Time{})},
		{"403 remaining 0 with a secondary message is primary (row 1 first)", 403, `{"message":"` + secondaryMessage + `"}`,
			[]string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset}, primary(testfakes.ContractRateLimitReset)},
		{"429 remaining 0 is primary", 429, `{}`, []string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset},
			primary(testfakes.ContractRateLimitReset)},
		{"403 with SSO and remaining 0 is a rate limit, not SSO", 403, `{"message":"x"}`,
			[]string{"X-RateLimit-Remaining", "0", "X-GitHub-SSO", "required"}, primary(time.Time{})},
		{"200 secondary message without retry-after", 200, `{"errors":[{"message":"` + secondaryMessage + `"}]}`,
			nil, secondary(0)},
		{"200 legacy abuse-detection message", 200, `{"message":"You have triggered an abuse detection mechanism."}`,
			[]string{"Retry-After", "30"}, secondary(30 * time.Second)},
		{"403 secondary message in an errors entry", 403, `{"errors":[{"message":"` + secondaryMessage + `"}]}`,
			[]string{"X-RateLimit-Remaining", "4000"}, secondary(0)},
		{"403 only retry-after (A-3)", 403, `{}`, []string{"Retry-After", "60"}, secondary(60 * time.Second)},
		{"bare 429 (AC-13)", 429, ``, nil, secondary(0)},
		{"401 (AC-14)", 401, `{"message":"Bad credentials"}`, nil, func(t *testing.T, err error) {
			if !errors.Is(err, ports.ErrRejected) {
				t.Fatalf("error = %v, want ErrRejected", err)
			}
		}},
		{"403 not a rate limit (AC-15)", 403, `{"message":"Resource not accessible"}`,
			[]string{"X-RateLimit-Remaining", "4999"}, forbidden(false, "Resource not accessible")},
		{"403 with X-GitHub-SSO (AC-15)", 403, `{"message":"SAML\u001b[31m enforcement"}`,
			[]string{"X-GitHub-SSO", "required; url=https://github.com/orgs/o/sso"}, forbidden(true, `SAML\x1b[31m enforcement`)},
		{"403 with a GraphQL error body", 403, `{"errors":[{"type":"FORBIDDEN","message":"not allowed"}]}`,
			nil, forbidden(false, "not allowed")},
		{"400 (A-4)", 400, `{"message":"Problems parsing JSON"}`, nil, unexp(400, "Problems parsing JSON")},
		{"404 (A-4)", 404, `{"message":"Not Found"}`, nil, unexp(404, "Not Found")},
		{"422 (A-4)", 422, `{"errors":[{"message":"invalid"}]}`, nil, unexp(422, "invalid")},
		{"201 (A-4)", 201, ok, nil, unexp(201, "")},
		{"500 with secondary-limit text is not a rate limit (QA-V29)", 500, `{"message":"` + secondaryMessage + `"}`,
			[]string{"Retry-After", "60"}, unexp(500, "secondary rate limit")},
		{"422 with secondary-limit text is not a rate limit (QA-V29)", 422, `{"errors":[{"message":"` + secondaryMessage + `"}]}`,
			nil, unexp(422, "secondary rate limit")},
		{"500 (AC-12)", 500, `{"message":"Server Error"}`, nil, unexp(500, "Server Error")},
		{"502 HTML (AC-12)", 502, `<html>Bad Gateway</html>`, []string{"Content-Type", "text/html"}, unexp(502, "")},
		{"504 timeout message (AC-12)", 504, `{"message":"We couldn't respond to your request in time"}`, nil,
			unexp(504, "respond to your request in time")},
		{"200 data plus an error entry (AC-17)", 200,
			strings.TrimSuffix(ok, "}") + `,"errors":[{"type":"MAX_NODE_LIMIT_EXCEEDED","message":"resource limits exceeded"}]}`,
			nil, unexp(200, "GitHub reported an error: resource limits exceeded")},
		{"200 error with data null (row 7)", 200, `{"data":null,"errors":[{"message":"boom"}]}`, nil, unexp(200, "boom")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, c := newStub(t, fixed(tc.status, tc.body, tc.headers...))
			p, err := list(c, "")
			tc.check(t, err)
			if err != nil && (p.Repos != nil || p.TotalCount != 0) {
				t.Fatalf("a failed page returned data: %+v", p)
			}
			if err != nil {
				assertNoControl(t, err.Error())
			}
			if n := len(s.requests()); n != 1 {
				t.Fatalf("requests = %d, want exactly 1 (never re-sent)", n)
			}
		})
	}
}

func TestListingRedirectIsNotFollowed(t *testing.T) { // AC-16, ADR-0005 item 3
	for _, status := range []int{301, 302, 307, 308} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			var s *stub
			s, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
				// The Location is an allowlisted endpoint, so only the
				// redirect policy can stop the second request.
				reply(w, status, `{"message":"Moved"}`, "Location", s.api.URL+"/graphql")
			})
			_, err := list(c, "")
			var u *ports.UnexpectedError
			if !errors.As(err, &u) || u.Status != status || !strings.Contains(u.Detail.String(), "redirect not followed") {
				t.Fatalf("error = %v", err)
			}
			if n := len(s.requests()); n != 1 {
				t.Fatalf("requests = %d, want 1", n)
			}
		})
	}
}

func TestListingMalformedPages(t *testing.T) { // AC-12 (malformed, S-13 total, A-1, A-4, A-7), QA-L19
	long := strings.Repeat("c", 1025)
	cases := []struct{ name, body, detail string }{
		{"not JSON", `<html>`, "malformed"},
		{"empty object", `{}`, "no listing data"},
		{"data null", `{"data":null}`, "no listing data"},
		{"viewer null", `{"data":{"viewer":null}}`, "no listing data"},
		{"repositories null", `{"data":{"viewer":{"repositories":null}}}`, "no listing data"},
		{"data not an object", `{"data":[1]}`, "no listing data"},
		{"total missing (S-13)", page("", lastPage, node(1, nil)), "missing total count"},
		{"total negative (S-13)", page("-1", lastPage, node(1, nil)), "invalid total count"},
		{"total a string (S-13)", page(`"150"`, lastPage, node(1, nil)), "malformed"},
		{"total not an integer (S-13)", page("1.5", lastPage, node(1, nil)), "malformed"},
		{"total out of range", page("3000000000", lastPage, node(1, nil)), "invalid total count"},
		{"pageInfo missing", page("1", "", node(1, nil)), "missing page information"},
		{"hasNextPage missing", page("1", `{"endCursor":"x"}`, node(1, nil)), "missing page information"},
		{"nodes null", `{"data":{"viewer":{"repositories":{"totalCount":1,"pageInfo":` + lastPage + `,"nodes":null}}}}`, "missing repository list"},
		{"51 nodes (A-7, D-049)", page("51", lastPage, nodes(51)...), "more than 50 repositories"},
		{"cursor of 1,025 bytes (A-7)", page("1", `{"hasNextPage":true,"endCursor":"`+long+`"}`, node(1, nil)), "cursor longer than 1024 bytes"},
		{"null node", page("1", lastPage, "null"), "invalid repository entry"},
		{"node not an object", page("1", lastPage, "5"), "invalid repository entry"},
		{"databaseId zero", page("1", lastPage, node(1, map[string]string{"databaseId": "0"})), "incomplete repository entry"},
		{"databaseId null", page("1", lastPage, node(1, map[string]string{"databaseId": "null"})), "incomplete repository entry"},
		{"databaseId a string", page("1", lastPage, node(1, map[string]string{"databaseId": `"7"`})), "invalid repository entry"},
		{"empty name", page("1", lastPage, node(1, map[string]string{"name": `""`})), "incomplete repository entry"},
		{"owner null", page("1", lastPage, node(1, map[string]string{"owner": "null"})), "incomplete repository entry"},
		{"owner without login", page("1", lastPage, node(1, map[string]string{"owner": "{}"})), "incomplete repository entry"},
		{"visibility null", page("1", lastPage, node(1, map[string]string{"visibility": "null"})), "incomplete repository entry"},
		{"isFork null", page("1", lastPage, node(1, map[string]string{"isFork": "null"})), "incomplete repository entry"},
		{"invalid push date", page("1", lastPage, node(1, map[string]string{"pushedAt": `"yesterday"`})), "invalid push date"},
		{"root: target null (A-1)", page("1", lastPage, node(1, map[string]string{"defaultBranchRef": `{"target":null}`})), "root tree of a default branch could not be read"},
		{"root: target not a commit (A-1, QA-L19)", page("1", lastPage, node(1, map[string]string{"defaultBranchRef": `{"target":{}}`})), "root tree of a default branch could not be read"},
		{"root: tree null (A-1)", page("1", lastPage, node(1, map[string]string{"defaultBranchRef": `{"target":{"tree":null}}`})), "root tree of a default branch could not be read"},
		{"root: entries null (A-1, QA-L19)", page("1", lastPage, node(1, map[string]string{"defaultBranchRef": `{"target":{"tree":{"entries":null}}}`})), "root tree of a default branch could not be read"},
		{"root: entries missing (A-1)", page("1", lastPage, node(1, map[string]string{"defaultBranchRef": `{"target":{"tree":{}}}`})), "root tree of a default branch could not be read"},
		{"root entry without a name", page("1", lastPage, node(1, map[string]string{"defaultBranchRef": `{"target":{"tree":{"entries":[{"type":"blob"}]}}}`})), "invalid root tree entry"},
		{"root entry without a type", page("1", lastPage, node(1, map[string]string{"defaultBranchRef": `{"target":{"tree":{"entries":[{"name":"README"}]}}}`})), "invalid root tree entry"},
	}
	for _, k := range nodeKeys {
		cases = append(cases, struct{ name, body, detail string }{"key " + k + " absent",
			page("1", lastPage, node(1, map[string]string{k: ""})), "incomplete repository entry"})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, c := newStub(t, fixed(200, tc.body))
			p, err := list(c, "")
			var u *ports.UnexpectedError
			if !errors.As(err, &u) || u.Status != 200 || !strings.Contains(u.Detail.String(), "malformed response body") ||
				!strings.Contains(u.Detail.String(), tc.detail) {
				t.Fatalf("error = %v, want malformed body with %q", err, tc.detail)
			}
			if p.Repos != nil || p.TotalCount != 0 || p.EndCursor != "" {
				t.Fatalf("a malformed page returned data: %+v", p)
			}
			if strings.Contains(err.Error(), "repo-1") || strings.Contains(err.Error(), "README") {
				t.Fatalf("the error quotes GitHub data: %v", err)
			}
		})
	}
}

func TestListingAcceptsBoundaryPages(t *testing.T) { // A-7 bounds are exclusive; QA-L19 empty root is readable
	cursor := strings.Repeat("c", 1024)
	_, c := newStub(t, fixed(200, page("50", `{"hasNextPage":true,"endCursor":"`+cursor+`"}`, nodes(50)...)))
	p, err := list(c, "")
	if err != nil || len(p.Repos) != 50 || p.EndCursor != cursor || !p.HasNextPage {
		t.Fatalf("50 entries and a 1,024-byte cursor: %d entries, err %v", len(p.Repos), err)
	}
	_, c = newStub(t, fixed(200, page("1", lastPage, node(1, map[string]string{"defaultBranchRef": `{"target":{"tree":{"entries":[]}}}`}))))
	p, err = list(c, "")
	if err != nil {
		t.Fatal(err)
	}
	if r := p.Repos[0]; !r.HasDefaultBranch || r.RootEntries == nil || len(r.RootEntries) != 0 {
		t.Fatalf("empty root = %+v, want a readable empty root", r)
	}
}

func TestListingBodyCap(t *testing.T) { // QA-L20 (a), D-048 (plan D-6)
	t.Run("over the listing cap is unexpected", func(t *testing.T) {
		body := page("1", lastPage, node(1, map[string]string{"description": `"` + strings.Repeat("d", 8192) + `"`}))
		_, c := newStub(t, fixed(200, body))
		c.listingCap = 4096
		p, err := list(c, "")
		var u *ports.UnexpectedError
		if !errors.As(err, &u) || u.Step != ports.StepListing || !strings.Contains(u.Detail.String(), "too large") {
			t.Fatalf("error = %v, want UnexpectedError about the size", err)
		}
		if p.Repos != nil {
			t.Fatal("an oversized page returned data")
		}
	})
	t.Run("a page above the 1 MiB auth cap is accepted", func(t *testing.T) {
		entries := make([]string, 40000) // ~1.5 MB, like four DefinitelyTyped-sized roots (M-1)
		for i := range entries {
			entries[i] = fmt.Sprintf(`{"name":"file-%05d.ts","type":"blob"}`, i)
		}
		body := page("1", lastPage, node(1, map[string]string{
			"defaultBranchRef": `{"target":{"tree":{"entries":[` + strings.Join(entries, ",") + `]}}}`}))
		if len(body) <= maxBody {
			t.Fatalf("fixture is only %d bytes", len(body))
		}
		_, c := newStub(t, fixed(200, body))
		p, err := list(c, "")
		if err != nil || len(p.Repos[0].RootEntries) != 40000 {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestListingNetworkAndInterrupt(t *testing.T) { // AC-12 (network, timeout), AC-25 (adapter part), S-10
	t.Run("connection refused", func(t *testing.T) {
		s, c := newStub(t, fixed(200, `{}`))
		s.api.Close()
		_, err := list(c, "")
		var n *ports.NetworkError
		if !errors.As(err, &n) || n.Step != ports.StepListing || n.Timeout {
			t.Fatalf("error = %v, want NetworkError for the listing", err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		s, _ := newStub(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		c := newClient(s.auth.URL, s.api.URL, 200*time.Millisecond)
		_, err := list(c, "")
		var n *ports.NetworkError
		if !errors.As(err, &n) || !n.Timeout {
			t.Fatalf("error = %v, want a NetworkError with Timeout", err)
		}
	})
	t.Run("already cancelled: nothing is sent", func(t *testing.T) {
		s, c := newStub(t, fixed(200, contractPageJSON))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := c.ListOwnedRepositories(ctx, ports.NewSecret("t"), ""); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v", err)
		}
		if n := len(s.requests()); n != 0 {
			t.Fatalf("requests = %d", n)
		}
	})
	t.Run("interrupt aborts the request at once", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		_, c := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done() // never answers
		})
		timer := time.AfterFunc(100*time.Millisecond, cancel)
		defer timer.Stop()
		start := time.Now()
		_, err := c.ListOwnedRepositories(ctx, ports.NewSecret("t"), "")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
		var n *ports.NetworkError
		if errors.As(err, &n) {
			t.Fatal("an interrupt was reported as a network error")
		}
		if el := time.Since(start); el > time.Second {
			t.Fatalf("took %v after the interrupt, want < 1s (S-10)", el)
		}
	})
}

// QA-V33: "more pages, no cursor" reaches the core as EndCursor "" whether
// GitHub sends null, an empty string or no endCursor at all; the core's S-4
// check then fails the listing (core/listing tests).
func TestListingMissingCursorReachesTheCoreAsEmpty(t *testing.T) {
	for _, info := range []string{`{"hasNextPage":true,"endCursor":null}`, `{"hasNextPage":true,"endCursor":""}`,
		`{"hasNextPage":true}`} {
		t.Run(info, func(t *testing.T) {
			_, c := newStub(t, fixed(200, page("2", info, node(1, nil))))
			p, err := list(c, "")
			if err != nil || !p.HasNextPage || p.EndCursor != "" || len(p.Repos) != 1 {
				t.Fatalf("page = %+v, err %v", p, err)
			}
		})
	}
}
