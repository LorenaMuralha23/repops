package github

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// listQuery is the owned-repository listing (UC-02 plan §5, ADR-0005 item 2).
// It is a constant (S-15, AC-38): the page size and the cursor travel only as
// GraphQL variables, nothing is ever interpolated, and it is a query, never a
// mutation. ownerAffiliations must be explicit because GitHub's default also
// includes collaborator repositories (FR-07); the other filters (isFork,
// isArchived, privacy, ...) stay unset so every owned repository is returned
// (FR-05). The order is on the immutable creation time (S-11, D-048).
const listQuery = `query ListOwnedRepositories($first: Int!, $after: String) {
  viewer {
    repositories(first: $first, after: $after, ownerAffiliations: [OWNER], orderBy: {field: CREATED_AT, direction: ASC}) {
      totalCount
      pageInfo { hasNextPage endCursor }
      nodes {
        databaseId
        name
        owner { login }
        visibility
        description
        pushedAt
        isFork
        isArchived
        defaultBranchRef { target { ... on Commit { tree { entries { name type } } } } }
      }
    }
  }
}`

// maxCursorBytes bounds GitHub's opaque cursor (plan A-7; M-1 saw 24).
const maxCursorBytes = 1024

// rateLimitedType is the GraphQL error type GitHub uses for a primary rate
// limit (plan A-2; not in GitHub's reference, see the plan's P-3).
const rateLimitedType = "RATE_LIMITED"

type listRequest struct {
	Query     string        `json:"query"`
	Variables listVariables `json:"variables"`
}

type listVariables struct {
	First int     `json:"first"`
	After *string `json:"after"` // null for the first page
}

type graphQLError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// listResponse is a GraphQL response, or a REST-style error body
// ({"message": ...}) as GitHub sends on some 4xx.
type listResponse struct {
	Data    json.RawMessage `json:"data"`
	Errors  []graphQLError  `json:"errors"`
	Message string          `json:"message"`
}

// text is GitHub's own explanation: the REST message, else the GraphQL error
// messages joined.
func (w listResponse) text() string {
	if w.Message != "" {
		return w.Message
	}
	msgs := make([]string, 0, len(w.Errors))
	for _, e := range w.Errors {
		if e.Message != "" {
			msgs = append(msgs, e.Message)
		}
	}
	return strings.Join(msgs, "; ")
}

// ListOwnedRepositories implements ports.GitHubGateway (UC-02 spec §4.5,
// plan §5). Classification, first match wins:
//
//  1. primary rate limit: a GraphQL error typed RATE_LIMITED (any status,
//     A-2), or x-ratelimit-remaining 0 on a 403/429;
//  2. secondary rate limit: any 429; a 403 or 200 with GitHub's
//     secondary-limit message; a 403 with retry-after (A-3);
//  3. 401 → ports.ErrRejected;
//  4. other 403 → *ports.ForbiddenError (the caller probes, item 4a);
//  5. redirect (never followed), 5xx, any other non-200 status (A-4), a body
//     over the listing cap, or a malformed body (incl. A-1, A-7);
//  6. transport failure or timeout → *ports.NetworkError;
//  7. any other GraphQL error entry, even with data → unexpected.
//
// A 200 without an error entry is never a rate limit (QA-L15).
func (c *Client) ListOwnedRepositories(ctx context.Context, access ports.Secret, after string) (ports.RepoPage, error) {
	const step = ports.StepListing
	vars := listVariables{First: ports.ListPageSize}
	if after != "" {
		vars.After = &after
	}
	payload, err := json.Marshal(listRequest{Query: listQuery, Variables: vars})
	if err != nil {
		return ports.RepoPage{}, unexpected(step, 0, "could not build the request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBase+pathGraphQL, bytes.NewReader(payload))
	if err != nil {
		return ports.RepoPage{}, unexpected(step, 0, "could not build the request")
	}
	req.Header.Set("Authorization", "Bearer "+access.Reveal())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	r, err := c.sendCapped(ctx, step, req, c.listingCap)
	if err != nil {
		return ports.RepoPage{}, err
	}

	secrets := withBodySecrets([]string{access.Reveal()}, r.body)
	var w listResponse
	decodeErr := json.Unmarshal(r.body, &w)
	if rl := listingRateLimit(step, r, w); rl != nil {
		return ports.RepoPage{}, rl
	}
	switch {
	case r.status >= 300 && r.status <= 399:
		return ports.RepoPage{}, unexpected(step, r.status, "redirect not followed")
	case r.status == http.StatusUnauthorized:
		return ports.RepoPage{}, ports.ErrRejected
	case r.status == http.StatusForbidden:
		return ports.RepoPage{}, &ports.ForbiddenError{Step: step, SSO: r.header.Get("X-GitHub-SSO") != "",
			Detail: safeDetail("", w.text(), secrets)}
	case r.status != http.StatusOK:
		return ports.RepoPage{}, &ports.UnexpectedError{Step: step, Status: r.status,
			Detail: safeDetail("", w.text(), secrets)}
	case decodeErr != nil:
		return ports.RepoPage{}, unexpected(step, r.status, "malformed response body")
	case len(w.Errors) > 0:
		return ports.RepoPage{}, &ports.UnexpectedError{Step: step, Status: r.status,
			Detail: safeDetail("GitHub reported an error", w.text(), secrets)}
	}
	page, problem := parsePage(w.Data)
	if problem != "" {
		return ports.RepoPage{}, unexpected(step, r.status, "malformed response body: "+problem)
	}
	return page, nil
}

// listingRateLimit is rows 1 and 2 of spec §4.5 for a GraphQL response.
func listingRateLimit(step ports.Step, r response, w listResponse) *ports.RateLimitError {
	typed := false
	secondaryMsg := isSecondaryMessage(w.Message)
	for _, e := range w.Errors {
		typed = typed || e.Type == rateLimitedType
		secondaryMsg = secondaryMsg || isSecondaryMessage(e.Message)
	}
	limitStatus := r.status == http.StatusForbidden || r.status == http.StatusTooManyRequests
	switch {
	case typed || (limitStatus && remainingZero(r)):
		return newRateLimit(step, r, true)
	case r.status == http.StatusTooManyRequests,
		(r.status == http.StatusForbidden || r.status == http.StatusOK) && secondaryMsg,
		r.status == http.StatusForbidden && retryAfterHeader(r) != "":
		return newRateLimit(step, r, false)
	}
	return nil
}

type listData struct {
	Viewer *struct {
		Repositories *struct {
			TotalCount *int64 `json:"totalCount"`
			PageInfo   *struct {
				HasNextPage *bool   `json:"hasNextPage"`
				EndCursor   *string `json:"endCursor"`
			} `json:"pageInfo"`
			Nodes *[]json.RawMessage `json:"nodes"`
		} `json:"repositories"`
	} `json:"viewer"`
}

type repoNode struct {
	DatabaseID *int64  `json:"databaseId"`
	Name       *string `json:"name"`
	Owner      *struct {
		Login *string `json:"login"`
	} `json:"owner"`
	Visibility       *string `json:"visibility"`
	Description      *string `json:"description"`
	PushedAt         *string `json:"pushedAt"`
	IsFork           *bool   `json:"isFork"`
	IsArchived       *bool   `json:"isArchived"`
	DefaultBranchRef *struct {
		Target *struct {
			Tree *struct {
				Entries *[]struct {
					Name *string `json:"name"`
					Type *string `json:"type"`
				} `json:"entries"`
			} `json:"tree"`
		} `json:"target"`
	} `json:"defaultBranchRef"`
}

// nodeKeys must all be present in every node: an absent key is a response
// RepOps did not ask for, never a default value (fail closed).
var nodeKeys = []string{"databaseId", "name", "owner", "visibility", "description", "pushedAt",
	"isFork", "isArchived", "defaultBranchRef"}

// parsePage validates the shape of a listing page. problem names what is
// wrong, in RepOps' words only: no GitHub-provided text, so no root entry
// name or repository name is ever quoted.
func parsePage(data json.RawMessage) (page ports.RepoPage, problem string) {
	var d listData
	if len(data) == 0 || json.Unmarshal(data, &d) != nil {
		return page, "no listing data"
	}
	if d.Viewer == nil || d.Viewer.Repositories == nil {
		return page, "no listing data"
	}
	repos := d.Viewer.Repositories
	switch {
	case repos.TotalCount == nil:
		return page, "missing total count"
	case *repos.TotalCount < 0 || *repos.TotalCount > math.MaxInt32:
		return page, "invalid total count"
	case repos.PageInfo == nil || repos.PageInfo.HasNextPage == nil:
		return page, "missing page information"
	case repos.Nodes == nil:
		return page, "missing repository list"
	case len(*repos.Nodes) > ports.ListPageSize:
		return page, "more than " + strconv.Itoa(ports.ListPageSize) + " repositories in one page"
	}
	page.TotalCount = int(*repos.TotalCount)
	page.HasNextPage = *repos.PageInfo.HasNextPage
	if c := repos.PageInfo.EndCursor; c != nil {
		if len(*c) > maxCursorBytes {
			return ports.RepoPage{}, "cursor longer than " + strconv.Itoa(maxCursorBytes) + " bytes"
		}
		page.EndCursor = *c
	}
	page.Repos = make([]ports.RepoEntry, 0, len(*repos.Nodes))
	for _, raw := range *repos.Nodes {
		entry, problem := parseNode(raw)
		if problem != "" {
			return ports.RepoPage{}, problem
		}
		page.Repos = append(page.Repos, entry)
	}
	return page, ""
}

func parseNode(raw json.RawMessage) (ports.RepoEntry, string) {
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil || keys == nil {
		return ports.RepoEntry{}, "invalid repository entry"
	}
	for _, k := range nodeKeys {
		if _, ok := keys[k]; !ok {
			return ports.RepoEntry{}, "incomplete repository entry"
		}
	}
	var n repoNode
	if json.Unmarshal(raw, &n) != nil {
		return ports.RepoEntry{}, "invalid repository entry"
	}
	if n.DatabaseID == nil || *n.DatabaseID <= 0 || n.Name == nil || *n.Name == "" || n.Owner == nil ||
		n.Owner.Login == nil || *n.Owner.Login == "" || n.Visibility == nil || *n.Visibility == "" ||
		n.IsFork == nil || n.IsArchived == nil {
		return ports.RepoEntry{}, "incomplete repository entry"
	}
	e := ports.RepoEntry{ID: *n.DatabaseID, Name: *n.Name, Owner: *n.Owner.Login, Visibility: *n.Visibility,
		IsFork: *n.IsFork, IsArchived: *n.IsArchived}
	if n.Description != nil {
		e.Description = *n.Description
	}
	if n.PushedAt != nil {
		t, err := time.Parse(time.RFC3339, *n.PushedAt)
		if err != nil {
			return ports.RepoEntry{}, "invalid push date"
		}
		e.PushedAt = t.UTC()
	}
	if n.DefaultBranchRef == nil {
		return e, "" // empty repository: no default branch, README absent (FR-06)
	}
	// A-1 (D-048): a default branch whose root tree GitHub did not return
	// (target not a commit, or no entry list) fails the page; an empty list
	// is a readable, empty root (QA-L19).
	ref := n.DefaultBranchRef
	if ref.Target == nil || ref.Target.Tree == nil || ref.Target.Tree.Entries == nil {
		return ports.RepoEntry{}, "the root tree of a default branch could not be read"
	}
	e.HasDefaultBranch = true
	e.RootEntries = make([]ports.TreeEntry, 0, len(*ref.Target.Tree.Entries))
	for _, te := range *ref.Target.Tree.Entries {
		if te.Name == nil || *te.Name == "" || te.Type == nil {
			return ports.RepoEntry{}, "invalid root tree entry"
		}
		e.RootEntries = append(e.RootEntries, ports.TreeEntry{Name: *te.Name, Kind: entryKind(*te.Type)})
	}
	return e, ""
}

// entryKind maps a git object type (GitHub REST/GraphQL docs: blob, tree,
// commit) to the S-6 kinds. Symbolic links and executables are blobs.
func entryKind(t string) ports.EntryKind {
	switch t {
	case "blob":
		return ports.EntryFile
	case "tree":
		return ports.EntryDir
	case "commit":
		return ports.EntrySubmodule
	default:
		return ports.EntryOther
	}
}
