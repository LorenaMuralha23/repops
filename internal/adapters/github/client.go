// Package github is the GitHub adapter (ADR-0005): a plain net/http client,
// no SDK. It implements ports.GitHubGateway: the UC-01 authentication subset
// (ADR-0003: device flow, token refresh, GET /user) and the UC-02 GraphQL
// listing of owned repositories; and ports.RepositoryGateway: the UC-04 read
// and visibility change of one repository, and the UC-05 deletion and
// identifier read.
//
// Safety properties (S-16, S-17, AC-29, AC-44; UC-02 S-15, AC-27; UC-05 S-13):
//   - only four exact endpoints, GET/PATCH/DELETE /repos/{owner}/{repo} and
//     GET /repositories/{id} can be reached (allowlistTransport);
//   - redirects are never followed, and the transport never re-sends a request
//     (HTTP/1.1 only, no connection reuse; see newTransport);
//   - secrets travel only in form bodies and the Authorization header, never
//     in a URL or query string;
//   - errors never embed a URL, a header or a raw body, and every
//     GitHub-provided text is redacted and sanitized (text.SafeText).
package github

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// ClientID is the public client ID of the "RepOps" OAuth App (D-026). The
// device flow needs no client secret; none exists, is sent or is stored.
const ClientID = "Ov23liLmkeF9Tf2GyYpp"

const (
	authBase = "https://github.com"
	apiBase  = "https://api.github.com"

	pathDeviceCode  = "/login/device/code"
	pathAccessToken = "/login/oauth/access_token"
	pathUser        = "/user"
	pathGraphQL     = "/graphql"
	pathRepos       = "/repos/"
	// pathRepositories is the identifier read of the UC-05 state check
	// (spec §4.11, OQ-4 option (d)); GET only.
	pathRepositories = "/repositories/"

	// verificationPrefix: the only accepted verification URLs (S-17).
	verificationPrefix = "https://github.com/"

	requestTimeout = 30 * time.Second // ADR-0005 item 7
	maxBody        = 1 << 20          // responses larger than this are refused
	// maxListingBody is the cap for listing pages only (UC-02 plan D-6,
	// D-048): a page carries the root tree of up to ports.ListPageSize repositories, and one
	// large root alone is ~350 KB (M-1).
	maxListingBody = 32 << 20
	userAgent      = "repops"
	apiVersion     = "2022-11-28"
)

// Client is the HTTP implementation of ports.GitHubGateway and
// ports.RepositoryGateway: one GitHub port, two interfaces, one adapter
// (ADR-0002 item 2).
type Client struct {
	http       *http.Client
	authBase   string // set only by in-package tests
	apiBase    string
	listingCap int // maxListingBody; lowered only by in-package tests (QA-L20)
}

var (
	_ ports.GitHubGateway     = (*Client)(nil)
	_ ports.RepositoryGateway = (*Client)(nil)
)

// New returns the production client for github.com.
func New() *Client { return newClient(authBase, apiBase, requestTimeout) }

// newClient builds a client for the given bases; tests point them at local
// stub servers. Each request has its own overall timeout.
func newClient(auth, api string, timeout time.Duration) *Client {
	base := newTransport()
	return &Client{
		authBase:   auth,
		apiBase:    api,
		listingCap: maxListingBody,
		http: &http.Client{
			Transport: newAllowlist(base, auth, api),
			Timeout:   timeout,
			// Never follow a redirect: the 3xx is returned as is, so no
			// request (and no body or Authorization header) is re-sent.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// errBlocked is returned by the transport for any request outside the
// allowlist. It means a programming error, never a GitHub response.
var errBlocked = errors.New("request blocked by the RepOps network allowlist")

type endpoint struct{ method, scheme, host, path string }

// repoPattern is an allowed endpoint family that has a variable part: GET,
// PATCH (UC-04 plan §5) and DELETE (UC-05 spec S-13, plan §4.6)
// /repos/{owner}/{repo} on the API host. It is kept apart from the exact
// entries so `allowed` stays at four.
type repoPattern struct{ scheme, host string }

// matches reports whether the method and URL are GET, PATCH or DELETE on
// exactly /repos/{owner}/{repo}, each segment a valid path segment.
func (p repoPattern) matches(method string, u *url.URL) bool {
	if (method != http.MethodGet && method != http.MethodPatch && method != http.MethodDelete) ||
		u.Scheme != p.scheme || u.Host != p.host {
		return false
	}
	rest, ok := strings.CutPrefix(u.Path, pathRepos)
	if !ok {
		return false
	}
	owner, name, ok := strings.Cut(rest, "/")
	return ok && validSegment(owner) && validSegment(name)
}

// idPattern is the other variable family: GET /repositories/{id} on the API
// host, the identifier read of the UC-05 state check (spec S-13, plan §4.6).
type idPattern struct{ scheme, host string }

// maxIDDigits is the number of decimal digits of the largest int64.
const maxIDDigits = 19

// matches reports whether the method and URL are GET on exactly
// /repositories/{id}, where id is 1 to 19 ASCII digits without a leading zero
// that parse as a positive int64. A sign, a leading zero, a slash, an escape
// or anything else is refused.
func (p idPattern) matches(method string, u *url.URL) bool {
	if method != http.MethodGet || u.Scheme != p.scheme || u.Host != p.host {
		return false
	}
	id, ok := strings.CutPrefix(u.Path, pathRepositories)
	if !ok || id == "" || len(id) > maxIDDigits || id[0] == '0' {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && n > 0
}

// validSegment: one path segment of ASCII letters, digits, '.', '-' and '_',
// not empty, not "." and not ".." (spec §4.10). Anything else, including '/',
// '%', '?', '#', a space or a control character, is refused.
func validSegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// allowlistTransport lets through exactly the three UC-01 endpoints and the
// GraphQL endpoint (UC-02), plus GET, PATCH (UC-04) and DELETE (UC-05) on
// /repos/{owner}/{repo} and GET on /repositories/{id} (UC-05), with no query
// string, fragment or user info. Everything else fails before any connection
// is made.
type allowlistTransport struct {
	base    http.RoundTripper
	allowed []endpoint
	repos   repoPattern
	ids     idPattern
}

func newAllowlist(base http.RoundTripper, auth, api string) *allowlistTransport {
	a, errA := url.Parse(auth)
	p, errP := url.Parse(api)
	if errA != nil || errP != nil || a.Host == "" || p.Host == "" {
		panic("github: invalid base URL") // constants or test servers only
	}
	return &allowlistTransport{base: base, allowed: []endpoint{
		{http.MethodPost, a.Scheme, a.Host, pathDeviceCode},
		{http.MethodPost, a.Scheme, a.Host, pathAccessToken},
		{http.MethodGet, p.Scheme, p.Host, pathUser},
		{http.MethodPost, p.Scheme, p.Host, pathGraphQL},
	}, repos: repoPattern{p.Scheme, p.Host}, ids: idPattern{p.Scheme, p.Host}}
}

func (t *allowlistTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	u := r.URL
	ok := u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.Opaque == "" &&
		u.RawPath == "" && (slices.Contains(t.allowed, endpoint{r.Method, u.Scheme, u.Host, u.Path}) ||
		t.repos.matches(r.Method, u) || t.ids.matches(r.Method, u))
	if !ok {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, errBlocked
	}
	return t.base.RoundTrip(r)
}

// response is a fully read HTTP response.
type response struct {
	status int
	header http.Header
	body   []byte
}

// send performs one request and reads the body. Interrupts come back as
// ctx.Err(); other transport failures as *ports.NetworkError without detail
// (a transport error text quotes the URL and is of no use to the user).
func (c *Client) send(ctx context.Context, step ports.Step, req *http.Request) (response, error) {
	return c.sendCapped(ctx, step, req, maxBody)
}

// sendCapped is send with a body limit of limit bytes; a larger body is an
// UnexpectedError ("response body too large"), read no further than limit+1.
func (c *Client) sendCapped(ctx context.Context, step ports.Step, req *http.Request, limit int) (response, error) {
	if err := ctx.Err(); err != nil {
		return response{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return response{}, transportError(ctx, step, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return response{}, transportError(ctx, step, err)
	}
	if len(body) > limit {
		return response{}, unexpected(step, resp.StatusCode, "response body too large")
	}
	return response{status: resp.StatusCode, header: resp.Header, body: body}, nil
}

func transportError(ctx context.Context, step ports.Step, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, errBlocked) {
		return unexpected(step, 0, errBlocked.Error())
	}
	var ne net.Error
	return &ports.NetworkError{Step: step, Timeout: errors.As(err, &ne) && ne.Timeout()}
}

// unexpected builds an UnexpectedError from adapter-written text only.
func unexpected(step ports.Step, status int, detail string) *ports.UnexpectedError {
	return &ports.UnexpectedError{Step: step, Status: status, Detail: text.Sanitize(detail)}
}
