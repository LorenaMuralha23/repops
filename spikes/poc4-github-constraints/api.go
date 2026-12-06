package main

// REST calls, status-code mapping (ADR-0005 item 8), tri-state revalidation
// (ADR-0005 item 4) and the BR-20 state check. Throwaway.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// APIResult is one REST response. Only non-secret fields are kept.
type APIResult struct {
	Method, Path string
	Status       int
	Location     string // redirect target (3xx), path only
	RequestID    string // x-github-request-id
	RateRemain   string // x-ratelimit-remaining
	RateReset    string // x-ratelimit-reset
	RetryAfter   string
	Message      string // GitHub "message" (print via sanitize)
	DocURL       string
	Errors       []string
	Repo         *RepoInfo // parsed when the body is a repository
}

// RepoInfo is the subset of a repository object the spike needs.
type RepoInfo struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	FullName   string `json:"full_name"`
	Private    bool   `json:"private"`
	Visibility string `json:"visibility"`
	Archived   bool   `json:"archived"`
	Fork       bool   `json:"fork"`
	Owner      struct {
		Login string `json:"login"`
	} `json:"owner"`
}

// SentError marks a transport error on a CHANGE request after it may have
// reached GitHub ("sent, no response", BR-20). Go cannot tell reliably
// whether the bytes left the machine, so every non-blocked error counts.
type SentError struct{ Err error }

func (e *SentError) Error() string { return "sent, no response: " + e.Err.Error() }
func (e *SentError) Unwrap() error { return e.Err }

func repoPath(name string) string { return "/repos/" + expectedLogin + "/" + name }

// do sends exactly one request. It never retries and never follows redirects.
func (c *Client) do(ctx context.Context, tok Secret, method, path string, body any) (APIResult, error) {
	res := APIResult{Method: method, Path: path}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return res, fmt.Errorf("encoding request body failed")
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.APIBase+path, rd)
	if err != nil {
		return res, fmt.Errorf("building %s %s failed", method, path)
	}
	req.Header.Set("Authorization", "Bearer "+tok.Reveal())
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// Never include the request in the error (no header can leak).
		var ue interface{ Unwrap() error }
		inner := err
		if errors.As(err, &ue) {
			inner = ue.Unwrap()
		}
		if errors.Is(err, errBlocked) {
			return res, inner
		}
		if method != http.MethodGet {
			return res, &SentError{Err: fmt.Errorf("%s %s: %v", method, path, inner)}
		}
		return res, fmt.Errorf("%s %s: %v", method, path, inner)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	res.Status = resp.StatusCode
	res.RequestID = resp.Header.Get("X-GitHub-Request-Id")
	res.RateRemain = resp.Header.Get("X-RateLimit-Remaining")
	res.RateReset = resp.Header.Get("X-RateLimit-Reset")
	res.RetryAfter = resp.Header.Get("Retry-After")
	if loc := resp.Header.Get("Location"); loc != "" {
		res.Location = loc
	}
	var w struct {
		Message string `json:"message"`
		DocURL  string `json:"documentation_url"`
		URL     string `json:"url"`
		Errors  []struct {
			Message  string `json:"message"`
			Code     string `json:"code"`
			Field    string `json:"field"`
			Resource string `json:"resource"`
		} `json:"errors"`
	}
	if json.Unmarshal(raw, &w) == nil {
		res.Message, res.DocURL = w.Message, w.DocURL
		for _, e := range w.Errors {
			res.Errors = append(res.Errors, strings.TrimSpace(strings.Join([]string{e.Resource, e.Field, e.Code, e.Message}, " ")))
		}
		// GitHub's 3xx bodies carry the target in "url".
		if res.Location == "" && res.Status >= 300 && res.Status < 400 {
			res.Location = w.URL
		}
	}
	if res.Status == http.StatusOK || res.Status == http.StatusCreated {
		var ri RepoInfo
		if json.Unmarshal(raw, &ri) == nil && ri.ID != 0 {
			res.Repo = &ri
		}
	}
	return res, nil
}

func (c *Client) GetRepo(ctx context.Context, tok Secret, name string) (APIResult, error) {
	return c.do(ctx, tok, http.MethodGet, repoPath(name), nil)
}

func (c *Client) GetRepoByID(ctx context.Context, tok Secret, id int64) (APIResult, error) {
	return c.do(ctx, tok, http.MethodGet, "/repositories/"+strconv.FormatInt(id, 10), nil)
}

func (c *Client) PatchRepo(ctx context.Context, tok Secret, name string, field string, value any) (APIResult, error) {
	return c.do(ctx, tok, http.MethodPatch, repoPath(name), map[string]any{field: value})
}

func (c *Client) DeleteRepo(ctx context.Context, tok Secret, name string) (APIResult, error) {
	return c.do(ctx, tok, http.MethodDelete, repoPath(name), nil)
}

func (c *Client) CreateRepo(ctx context.Context, tok Secret, name string) (APIResult, error) {
	return c.do(ctx, tok, http.MethodPost, "/user/repos", map[string]any{
		"name": name, "private": true, "auto_init": false,
		"description": "RepOps PoC-4 throwaway test repository (Issue #8). Safe to delete.",
	})
}

// ---------- status mapping (ADR-0005 item 8) ----------

type Kind string

const (
	KindOK                 Kind = "ok"
	KindRedirected         Kind = "redirected"
	KindCredentialRejected Kind = "credential rejected"
	KindRateLimited        Kind = "rate limited"
	KindForbidden          Kind = "forbidden"
	KindNotFound           Kind = "not found"
	KindUnprocessable      Kind = "unprocessable"
	KindServerError        Kind = "server error"
	KindOther              Kind = "other"
)

// classify maps a response to ADR-0005's typed errors.
func classify(r APIResult) Kind {
	s := r.Status
	switch {
	case s >= 200 && s < 300:
		return KindOK
	case s == 301 || s == 302 || s == 303 || s == 307 || s == 308:
		return KindRedirected
	case s == 401:
		return KindCredentialRejected
	case s == 429:
		return KindRateLimited
	case s == 403 && (r.RateRemain == "0" || r.RetryAfter != "" ||
		strings.Contains(strings.ToLower(r.Message), "rate limit")):
		return KindRateLimited
	case s == 403:
		return KindForbidden
	case s == 404:
		return KindNotFound
	case s == 422:
		return KindUnprocessable
	case s >= 500:
		return KindServerError
	}
	return KindOther
}

// meaning is what the product would do with this result (ADR-0005, BR-17,
// BR-18). write=true for PATCH/DELETE/POST.
func meaning(k Kind, write bool) string {
	switch k {
	case KindOK:
		return "succeeded"
	case KindRedirected:
		if write {
			return `failed "changed since preview" (redirect not followed; request NOT re-sent)`
		}
		return `revalidation mismatch: "changed since preview" (redirect not followed)`
	case KindCredentialRejected:
		return "CredentialRejected: batch would stop (BR-18)"
	case KindRateLimited:
		return "RateLimited: batch would stop (BR-18); reset only reported, never waited on"
	case KindNotFound:
		if write {
			return "failed (not found)"
		}
		return `revalidation mismatch: "changed since preview" (404)`
	case KindServerError:
		return "failed (server error); revalidation would be an error, not a match"
	}
	return "failed with GitHub's sanitized message"
}

// ---------- revalidation (ADR-0005 item 4) ----------

type Reval string

const (
	RevalMatch    Reval = "match"
	RevalMismatch Reval = "mismatch"
	RevalError    Reval = "error"
	RevalStop     Reval = "error, batch stop"
)

// revalidate: only a 200 whose identity fields all match is a match.
// expectID <= 0 means "not checked" (the spike has no preview snapshot).
func revalidate(r APIResult, err error, name string, expectID int64) (Reval, string) {
	if err != nil {
		return RevalError, "revalidation could not be completed: " + err.Error()
	}
	switch classify(r) {
	case KindOK:
	case KindRedirected:
		return RevalMismatch, fmt.Sprintf("changed since preview (HTTP %d redirect, not followed)", r.Status)
	case KindNotFound:
		return RevalMismatch, "changed since preview (HTTP 404)"
	case KindCredentialRejected, KindRateLimited:
		return RevalStop, string(classify(r))
	default:
		return RevalError, fmt.Sprintf("revalidation could not be completed (HTTP %d)", r.Status)
	}
	if r.Status != http.StatusOK || r.Repo == nil {
		return RevalError, "revalidation could not be completed (unparseable body)"
	}
	want := expectedLogin + "/" + name
	switch {
	case !strings.EqualFold(r.Repo.FullName, want):
		return RevalMismatch, fmt.Sprintf("changed since preview (full_name is %q)", sanitize(r.Repo.FullName))
	case !strings.EqualFold(r.Repo.Owner.Login, expectedLogin):
		return RevalMismatch, "changed since preview (owner differs)"
	case expectID > 0 && r.Repo.ID != expectID:
		return RevalMismatch, fmt.Sprintf("changed since preview (id %d, expected %d)", r.Repo.ID, expectID)
	}
	return RevalMatch, ""
}

// ---------- BR-20 state check ----------

type State string

const (
	StateApplied    State = "applied"
	StateNotApplied State = "not applied"
	StateUnknown    State = "unknown"
)

// deleteState: did a DELETE take effect? "applied" needs GET by name 404
// and, when the id is known, GET /repositories/{id} 404 as well. Any 200 or
// redirect means the repository still exists somewhere. Anything else
// (network, 5xx, 401, 403) is unknown: "verify on GitHub".
// Limitation: GitHub also answers 404 when the token lost access; with a
// guarded token of the owner this means deleted.
func deleteState(byName APIResult, nameErr error, byID *APIResult, idErr error) (State, string) {
	if nameErr != nil {
		return StateUnknown, "state check failed: " + nameErr.Error()
	}
	switch classify(byName) {
	case KindOK, KindRedirected:
		return StateNotApplied, fmt.Sprintf("GET by name returned HTTP %d (still exists)", byName.Status)
	case KindNotFound:
	default:
		return StateUnknown, fmt.Sprintf("GET by name returned HTTP %d", byName.Status)
	}
	if byID == nil {
		return StateApplied, "GET by name returned 404 (id not checked)"
	}
	if idErr != nil {
		return StateUnknown, "GET by id failed: " + idErr.Error()
	}
	switch classify(*byID) {
	case KindNotFound:
		return StateApplied, "GET by name and GET /repositories/{id} both returned 404"
	case KindOK, KindRedirected:
		return StateNotApplied, fmt.Sprintf("GET /repositories/{id} returned HTTP %d (exists under another name)", byID.Status)
	}
	return StateUnknown, fmt.Sprintf("GET /repositories/{id} returned HTTP %d", byID.Status)
}

// visibilityState: did a visibility PATCH take effect?
func visibilityState(r APIResult, err error, target string) (State, string) {
	if err != nil {
		return StateUnknown, "state check failed: " + err.Error()
	}
	if r.Status != http.StatusOK || r.Repo == nil {
		return StateUnknown, fmt.Sprintf("state check returned HTTP %d", r.Status)
	}
	if strings.EqualFold(r.Repo.Visibility, target) {
		return StateApplied, "visibility is now " + sanitize(r.Repo.Visibility)
	}
	return StateNotApplied, "visibility is still " + sanitize(r.Repo.Visibility)
}
