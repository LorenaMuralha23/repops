package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// visibilityBodies is the only source of a PATCH body: the argument selects an
// entry, its text is never copied into the body (spec §4.10, AC-16, AC-22).
var visibilityBodies = map[string]string{
	"public":  `{"visibility":"public"}`,
	"private": `{"visibility":"private"}`,
}

// maxErrorMessages bounds the errors[].message values added to a 4xx detail of
// the visibility PATCH (QA-P4-12).
const maxErrorMessages = 3

const repositoryAccept = "application/vnd.github+json"

// repositoryWire is the part of GET /repos/{owner}/{repo} (and of the PATCH
// 200) that RepOps reads. Every field is optional on the wire; absence stays
// visible (UC-06 plan §4.2).
type repositoryWire struct {
	ID    json.RawMessage `json:"id"`
	Name  *string         `json:"name"`
	Owner *struct {
		Login *string `json:"login"`
	} `json:"owner"`
	Visibility *string `json:"visibility"`
	Private    *bool   `json:"private"`
	Fork       *bool   `json:"fork"`
	Archived   *bool   `json:"archived"`
}

// parseRepository decodes a repository body. ok is false when the body is not
// a JSON object of the expected types.
func parseRepository(body []byte) (ports.RepoState, bool) {
	var w *repositoryWire
	if json.Unmarshal(body, &w) != nil || w == nil {
		return ports.RepoState{}, false
	}
	var s ports.RepoState
	// The identifier is valid only as a positive JSON integer; anything else
	// (absent, a string, a fraction, zero, negative, too large) is 0.
	if id, err := strconv.ParseInt(string(bytes.TrimSpace(w.ID)), 10, 64); err == nil && id > 0 {
		s.ID = id
	}
	if w.Name != nil {
		s.Name = *w.Name
	}
	if w.Owner != nil && w.Owner.Login != nil {
		s.Owner = *w.Owner.Login
	}
	if w.Visibility != nil {
		s.Visibility = *w.Visibility
	}
	if w.Private != nil {
		s.Private = ports.FlagOf(*w.Private)
	}
	if w.Fork != nil {
		s.IsFork = ports.FlagOf(*w.Fork)
	}
	if w.Archived != nil {
		s.IsArchived = ports.FlagOf(*w.Archived)
	}
	return s, true
}

// repositoryRequest builds a request for /repos/{owner}/{name}. The segments
// must already be valid, so no escaping is needed and none is done.
func (c *Client) repositoryRequest(ctx context.Context, method string, access ports.Secret, owner, name string, body io.Reader) (*http.Request, error) {
	return c.apiRequest(ctx, method, access, pathRepos+owner+"/"+name, body)
}

// apiRequest builds a request for path on the API host with the repository
// headers. path is built by the adapter from validated parts only.
func (c *Client) apiRequest(ctx context.Context, method string, access ports.Secret, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.apiBase+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+access.Reveal())
	req.Header.Set("Accept", repositoryAccept)
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", userAgent)
	return req, nil
}

// GetRepository implements ports.RepositoryGateway (UC-04 plan §4.2, §4.3).
// 200 is a RepoState with absent values left zero; 401 is a rejection; a rate
// limit is a *ports.RateLimitError; any other 403 is a *ports.ForbiddenError;
// a redirect (never followed), 404, any other status, a body over the cap or a
// malformed body is a *ports.UnexpectedError. A name that is not a single path
// segment is an UnexpectedError with Status 0, as a blocked request.
func (c *Client) GetRepository(ctx context.Context, access ports.Secret, owner, name string) (ports.RepoState, error) {
	const step = ports.StepRepositoryRead
	if err := ctx.Err(); err != nil {
		return ports.RepoState{}, err
	}
	if !validSegment(owner) || !validSegment(name) {
		return ports.RepoState{}, unexpected(step, 0, errBlocked.Error())
	}
	req, err := c.repositoryRequest(ctx, http.MethodGet, access, owner, name, nil)
	if err != nil {
		return ports.RepoState{}, unexpected(step, 0, "could not build the request")
	}
	return c.readRepository(ctx, access, req)
}

// GetRepositoryByID implements ports.RepositoryGateway: GET /repositories/{id}
// (UC-05 plan §4.2, §4.5). The response is classified and parsed exactly as in
// GetRepository. An id that is not positive is an UnexpectedError with Status
// 0, as a blocked request, and nothing is sent.
func (c *Client) GetRepositoryByID(ctx context.Context, access ports.Secret, id int64) (ports.RepoState, error) {
	const step = ports.StepRepositoryRead
	if err := ctx.Err(); err != nil {
		return ports.RepoState{}, err
	}
	if id <= 0 {
		return ports.RepoState{}, unexpected(step, 0, errBlocked.Error())
	}
	req, err := c.apiRequest(ctx, http.MethodGet, access, pathRepositories+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return ports.RepoState{}, unexpected(step, 0, "could not build the request")
	}
	return c.readRepository(ctx, access, req)
}

// readRepository sends a repository read and classifies its answer: 200 is a
// RepoState, 401 a rejection, a rate limit a *ports.RateLimitError, any other
// 403 a *ports.ForbiddenError, everything else a *ports.UnexpectedError.
func (c *Client) readRepository(ctx context.Context, access ports.Secret, req *http.Request) (ports.RepoState, error) {
	const step = ports.StepRepositoryRead
	r, err := c.send(ctx, step, req)
	if err != nil {
		return ports.RepoState{}, err
	}
	secrets := withBodySecrets([]string{access.Reveal()}, r.body)
	if err := classifyCommon(step, r, secrets); err != nil {
		return ports.RepoState{}, err
	}
	switch r.status {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ports.RepoState{}, ports.ErrRejected
	case http.StatusForbidden:
		return ports.RepoState{}, forbidden(step, r, secrets)
	default:
		return ports.RepoState{}, quoted(step, r, "", secrets)
	}
	state, ok := parseRepository(r.body)
	if !ok {
		return ports.RepoState{}, unexpected(step, r.status, "malformed response body")
	}
	return state, nil
}

func forbidden(step ports.Step, r response, secrets []string) *ports.ForbiddenError {
	return &ports.ForbiddenError{Step: step, SSO: r.header.Get("X-GitHub-SSO") != "",
		Detail: safeDetail("", parseGitHubText(r.body).Message, secrets)}
}

// SetVisibility implements ports.RepositoryGateway: one PATCH with exactly
// {"visibility":"public"} or {"visibility":"private"} (UC-04 plan §4.2, §4.5).
//
// Before any request, an argument that is not one of the two visibilities, or
// an owner or name that is not a single path segment, is a *ports.NetworkError
// with NotSent true. The body is not rewindable (GetBody nil) and its length is
// set explicitly, so nothing can replay it and it is never chunked. No
// idempotency header is sent.
//
// A transport failure is a *ports.NetworkError whose NotSent is true only when
// no connection was handed to the request (httptrace GotConn never fired:
// DNS, dial, proxy and TLS failures) or the allowlist blocked it; after a
// connection was obtained NotSent is false and the outcome is ambiguous.
// A 2xx is a VisibilityChange with a nil error, whatever its body. Other
// responses are classified as in GetRepository; the detail of any other 4xx
// is GitHub's message plus its first three errors[].message values.
func (c *Client) SetVisibility(ctx context.Context, access ports.Secret, owner, name, visibility string) (ports.VisibilityChange, error) {
	const step = ports.StepVisibilityChange
	if err := ctx.Err(); err != nil {
		return ports.VisibilityChange{}, err
	}
	body, ok := visibilityBodies[visibility]
	if !ok || !validSegment(owner) || !validSegment(name) {
		return ports.VisibilityChange{}, &ports.NetworkError{Step: step, NotSent: true}
	}
	var gotConn atomic.Bool
	traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { gotConn.Store(true) },
	})
	// NopCloser hides the *bytes.Reader, so NewRequest sets no GetBody and the
	// ContentLength it would leave at 0 (chunked) is set below.
	payload := []byte(body)
	req, err := c.repositoryRequest(traced, http.MethodPatch, access, owner, name, io.NopCloser(bytes.NewReader(payload)))
	if err != nil {
		return ports.VisibilityChange{}, &ports.NetworkError{Step: step, NotSent: true}
	}
	req.ContentLength = int64(len(payload))
	req.Header.Set("Content-Type", "application/json")

	r, err := c.sendChange(ctx, step, req, &gotConn)
	if err != nil {
		return ports.VisibilityChange{}, err
	}
	secrets := withBodySecrets([]string{access.Reveal()}, r.body)
	if err := classifyCommon(step, r, secrets); err != nil {
		return ports.VisibilityChange{}, err
	}
	switch {
	case r.status >= 200 && r.status <= 299:
		state, _ := parseRepository(r.body) // unreadable: the zero state, for the caller to treat as ambiguous
		return ports.VisibilityChange{Status: r.status, State: state}, nil
	case r.status == http.StatusUnauthorized:
		return ports.VisibilityChange{}, ports.ErrRejected
	case r.status == http.StatusForbidden:
		return ports.VisibilityChange{}, forbidden(step, r, secrets)
	case r.status >= 400 && r.status <= 499:
		return ports.VisibilityChange{}, &ports.UnexpectedError{Step: step, Status: r.status,
			Detail: safeDetail("", changeDetail(r.body), secrets)}
	default:
		return ports.VisibilityChange{}, quoted(step, r, "", secrets)
	}
}

// DeleteRepository implements ports.RepositoryGateway: one DELETE
// /repos/{owner}/{name} (UC-05 spec §4.11, S-13, S-14; plan §4.2).
//
// Before any request, an owner or name that is not a single path segment is a
// *ports.NetworkError with NotSent true. The request has no body (http.NoBody,
// ContentLength 0, GetBody nil) and no idempotency header, so Go's transport
// never treats it as replayable.
//
// A transport failure is typed as in SetVisibility: NotSent is true only when
// no connection was handed to the request (httptrace GotConn never fired) or
// the allowlist blocked it; after a connection was obtained the outcome is
// ambiguous. Any 2xx is a RepositoryDeletion with a nil error, whatever its
// body; whether it proves the deletion is the caller's decision (S-14: only
// 204). A redirect (never followed), a rate limit, 401 and any other 403 are
// classified as in GetRepository; 404, 409, 422, any other 4xx and a 5xx are a
// *ports.UnexpectedError whose detail is GitHub's message.
func (c *Client) DeleteRepository(ctx context.Context, access ports.Secret, owner, name string) (ports.RepositoryDeletion, error) {
	const step = ports.StepRepositoryDelete
	if err := ctx.Err(); err != nil {
		return ports.RepositoryDeletion{}, err
	}
	if !validSegment(owner) || !validSegment(name) {
		return ports.RepositoryDeletion{}, &ports.NetworkError{Step: step, NotSent: true}
	}
	var gotConn atomic.Bool
	traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { gotConn.Store(true) },
	})
	req, err := c.repositoryRequest(traced, http.MethodDelete, access, owner, name, http.NoBody)
	if err != nil {
		return ports.RepositoryDeletion{}, &ports.NetworkError{Step: step, NotSent: true}
	}
	r, err := c.sendChange(ctx, step, req, &gotConn)
	if err != nil {
		return ports.RepositoryDeletion{}, err
	}
	secrets := withBodySecrets([]string{access.Reveal()}, r.body)
	if err := classifyCommon(step, r, secrets); err != nil {
		return ports.RepositoryDeletion{}, err
	}
	switch {
	case r.status >= 200 && r.status <= 299:
		return ports.RepositoryDeletion{Status: r.status}, nil
	case r.status == http.StatusUnauthorized:
		return ports.RepositoryDeletion{}, ports.ErrRejected
	case r.status == http.StatusForbidden:
		return ports.RepositoryDeletion{}, forbidden(step, r, secrets)
	default:
		return ports.RepositoryDeletion{}, quoted(step, r, "", secrets)
	}
}

// changeDetail is GitHub's message followed by the messages of the first
// maxErrorMessages errors[] entries that have one, joined with "; ". The 422
// recognition then holds whether the text sits in message or in errors[]
// (QA-P4-12).
func changeDetail(body []byte) string {
	var w struct {
		Message string          `json:"message"`
		Errors  json.RawMessage `json:"errors"`
	}
	_ = json.Unmarshal(body, &w) // best effort, as parseGitHubText
	parts := []string{}
	if w.Message != "" {
		parts = append(parts, w.Message)
	}
	var errs []struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(w.Errors, &errs) == nil {
		n := 0
		for _, e := range errs {
			if n == maxErrorMessages {
				break
			}
			if e.Message != "" {
				parts = append(parts, e.Message)
				n++
			}
		}
	}
	return strings.Join(parts, "; ")
}

// sendChange performs the one change request. It differs from sendCapped only
// in how a failure is typed: NotSent is true when the request never got a
// connection (or was blocked), and a body read failure, which can only follow
// a response, is never NotSent.
func (c *Client) sendChange(ctx context.Context, step ports.Step, req *http.Request, gotConn *atomic.Bool) (response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return response{}, ctxErr
		}
		var ne net.Error
		return response{}, &ports.NetworkError{
			Step:    step,
			Timeout: errors.As(err, &ne) && ne.Timeout(),
			NotSent: errors.Is(err, errBlocked) || !gotConn.Load(),
		}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return response{}, ctxErr
		}
		var ne net.Error
		return response{}, &ports.NetworkError{Step: step, Timeout: errors.As(err, &ne) && ne.Timeout()}
	}
	if len(body) > maxBody {
		return response{}, unexpected(step, resp.StatusCode, "response body too large")
	}
	return response{status: resp.StatusCode, header: resp.Header, body: body}, nil
}
