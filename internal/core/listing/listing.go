// Package listing is the UC-02 use case: the complete list of the
// repositories the connected user owns, or an error and no list (FR-05,
// FR-40). UC-03 reuses it as the input to selection (S-1). ADR-0002 item 1
// as amended by D-048.
package listing

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// AnomalyKind names a pagination or content check that failed (spec §4.5,
// §4.1 step 5). Every anomaly is shown as "unexpected response from GitHub".
type AnomalyKind int

const (
	// AnomalyNoCursor: more pages announced without a cursor (S-4; a null
	// and an empty cursor both arrive here, QA-V33).
	AnomalyNoCursor AnomalyKind = iota + 1
	// AnomalyRepeatedCursor: a cursor already received (S-4).
	AnomalyRepeatedCursor
	// AnomalyEmptyPage: an empty page announcing more pages (S-4).
	AnomalyEmptyPage
	// AnomalyDuplicate: the same repository identifier twice (S-12).
	AnomalyDuplicate
	// AnomalyBound: more entries than the reported total plus one page (S-13).
	AnomalyBound
	// AnomalyInvalidTotal: a negative reported total (S-13; the adapter
	// already refuses it as a malformed body).
	AnomalyInvalidTotal
	// AnomalyAllForeign: a non-empty listing whose entries all belong to
	// another owner (S-5).
	AnomalyAllForeign
)

func (k AnomalyKind) String() string {
	switch k {
	case AnomalyNoCursor:
		return "AnomalyNoCursor"
	case AnomalyRepeatedCursor:
		return "AnomalyRepeatedCursor"
	case AnomalyEmptyPage:
		return "AnomalyEmptyPage"
	case AnomalyDuplicate:
		return "AnomalyDuplicate"
	case AnomalyBound:
		return "AnomalyBound"
	case AnomalyInvalidTotal:
		return "AnomalyInvalidTotal"
	case AnomalyAllForeign:
		return "AnomalyAllForeign"
	default:
		return "AnomalyKind(" + strconv.Itoa(int(k)) + ")"
	}
}

// AnomalyError: GitHub's pages are inconsistent, so the listing cannot be
// trusted to be complete (FR-40). It holds no GitHub-provided text.
type AnomalyError struct{ Kind AnomalyKind }

func (e *AnomalyError) Error() string {
	const reason = "unexpected response from GitHub: "
	switch e.Kind {
	case AnomalyNoCursor:
		return reason + "more pages were announced without a page cursor"
	case AnomalyRepeatedCursor:
		return reason + "a page cursor was repeated"
	case AnomalyEmptyPage:
		return reason + "an empty page announced more pages"
	case AnomalyDuplicate:
		return reason + "the same repository was listed twice"
	case AnomalyBound:
		return reason + "more repositories arrived than GitHub reported"
	case AnomalyInvalidTotal:
		return reason + "the reported total is invalid"
	case AnomalyAllForeign:
		return reason + "every listed repository belongs to another account"
	default:
		return reason + "inconsistent listing"
	}
}

// ListOwned reads every page of the owned-repository listing (spec §4.1
// steps 3-7) with the session from auth.Guard; the caller has already run
// the guard and the "repo" check (S-2). Requests are serial and none is
// re-sent (D-033). It returns the complete list, owner-checked and sorted
// by name (S-8), or an error and no entry (FR-40):
//
//   - the gateway's errors unchanged (*ports.NetworkError,
//     *ports.RateLimitError, ports.ErrRejected, *ports.UnexpectedError);
//   - for a *ports.ForbiddenError, the result of auth.ProbeForbidden
//     (*auth.AccessRestrictedError, auth.ErrPermissionRemoved,
//     ports.ErrRejected, *ports.RateLimitError);
//   - *AnomalyError for a failed pagination or owner check;
//   - auth.ErrInterrupted when ctx is done: no request follows (S-10).
//
// An empty account returns an empty, non-nil slice (FR-08).
func ListOwned(ctx context.Context, gw ports.GitHubGateway, s auth.Session) ([]model.RepoSnapshot, error) {
	var (
		received []ports.RepoEntry
		ids      = map[int64]bool{}
		cursors  = map[string]bool{}
		cursor   string
		bound    = -1
	)
	for {
		if ctx.Err() != nil {
			return nil, auth.ErrInterrupted
		}
		page, err := gw.ListOwnedRepositories(ctx, s.Access, cursor)
		if err != nil {
			return nil, pageError(ctx, gw, s, err)
		}
		if bound < 0 {
			// S-13: the first page's total is the only use of the total
			// (D-046); one extra page tolerates repositories created meanwhile.
			if page.TotalCount < 0 {
				return nil, &AnomalyError{Kind: AnomalyInvalidTotal}
			}
			bound = page.TotalCount + ports.ListPageSize
		}
		for _, r := range page.Repos {
			if ids[r.ID] {
				return nil, &AnomalyError{Kind: AnomalyDuplicate} // S-12
			}
			ids[r.ID] = true
		}
		received = append(received, page.Repos...)
		if len(received) > bound {
			return nil, &AnomalyError{Kind: AnomalyBound}
		}
		if !page.HasNextPage {
			break
		}
		// S-4. Termination: every further page brings at least one new entry
		// (empty pages and duplicates fail), so the bound above is reached.
		switch {
		case len(page.Repos) == 0:
			return nil, &AnomalyError{Kind: AnomalyEmptyPage}
		case page.EndCursor == "":
			return nil, &AnomalyError{Kind: AnomalyNoCursor}
		case cursors[page.EndCursor]:
			return nil, &AnomalyError{Kind: AnomalyRepeatedCursor}
		}
		cursors[page.EndCursor] = true
		cursor = page.EndCursor
	}
	return snapshots(received, s.Login)
}

// pageError maps a failed listing request.
func pageError(ctx context.Context, gw ports.GitHubGateway, s auth.Session, err error) error {
	if ctx.Err() != nil {
		return auth.ErrInterrupted
	}
	var forbidden *ports.ForbiddenError
	if errors.As(err, &forbidden) {
		return auth.ProbeForbidden(ctx, gw, s.Access, []string{auth.ScopeRepo}, forbidden)
	}
	return err
}

// snapshots applies the owner check (S-5), the README indicator (S-6) and
// the name order (S-8) to a complete listing.
func snapshots(received []ports.RepoEntry, login string) ([]model.RepoSnapshot, error) {
	out := make([]model.RepoSnapshot, 0, len(received))
	for _, r := range received {
		if !asciiEqualFold(r.Owner, login) {
			continue
		}
		out = append(out, model.RepoSnapshot{ID: r.ID, Name: r.Name, Owner: r.Owner, Visibility: r.Visibility,
			Description: r.Description, PushedAt: r.PushedAt, IsFork: r.IsFork, IsArchived: r.IsArchived,
			HasReadme: hasReadme(r)})
	}
	if len(received) > 0 && len(out) == 0 {
		return nil, &AnomalyError{Kind: AnomalyAllForeign}
	}
	// S-8: case-insensitive name order; ties (impossible on GitHub, where
	// names are unique per owner ignoring case) by raw name, then ID (A-6).
	slices.SortFunc(out, func(a, b model.RepoSnapshot) int {
		return cmp.Or(strings.Compare(asciiLower(a.Name), asciiLower(b.Name)),
			strings.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// hasReadme: the default branch's root holds a file (blob: regular,
// executable or symbolic link) named README or README.<extension>, ASCII
// case-insensitive, with at least one character after the first dot (spec
// §3, D-023, S-6). An empty repository has no README.
func hasReadme(r ports.RepoEntry) bool {
	if !r.HasDefaultBranch {
		return false
	}
	for _, e := range r.RootEntries {
		if e.Kind != ports.EntryFile {
			continue
		}
		name := asciiLower(e.Name)
		if name == "readme" {
			return true
		}
		if ext, ok := strings.CutPrefix(name, "readme."); ok && ext != "" {
			return true
		}
	}
	return false
}

// asciiLower lowercases A-Z only, so no Unicode folding can make a
// look-alike match (S-5, S-6).
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

func asciiEqualFold(a, b string) bool { return len(a) == len(b) && asciiLower(a) == asciiLower(b) }
