package listing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const (
	login = "octo-user"
	token = "session-access-token"
)

func session() auth.Session {
	return auth.Session{Login: login, Scopes: []string{"repo"}, Access: ports.NewSecret(token)}
}

func repo(id int64, name string) ports.RepoEntry {
	return ports.RepoEntry{ID: id, Name: name, Owner: login, Visibility: "PUBLIC", HasDefaultBranch: true,
		RootEntries: []ports.TreeEntry{}}
}

// pages scripts consecutive pages with the given sizes and distinct IDs; the
// last one announces no further page. Cursors are "c1", "c2", ...
func pages(total int, sizes ...int) []testfakes.ListingReply {
	var out []testfakes.ListingReply
	id := int64(1)
	for i, n := range sizes {
		p := ports.RepoPage{TotalCount: total, Repos: []ports.RepoEntry{}}
		for range n {
			p.Repos = append(p.Repos, repo(id, fmt.Sprintf("r-%04d", id)))
			id++
		}
		if i < len(sizes)-1 {
			p.HasNextPage, p.EndCursor = true, fmt.Sprintf("c%d", i+1)
		}
		out = append(out, testfakes.ListingReply{Page: p})
	}
	return out
}

func run(t *testing.T, gw *testfakes.Gateway) ([]model.RepoSnapshot, error) {
	t.Helper()
	return ListOwned(context.Background(), gw, session())
}

// afters lists the cursor each recorded listing request carried.
func afters(gw *testfakes.Gateway) []string {
	var out []string
	for _, c := range gw.Calls {
		if c.Method == testfakes.MethodListOwned {
			out = append(out, c.After)
		}
	}
	return out
}

func anomaly(t *testing.T, err error, want AnomalyKind) {
	t.Helper()
	var a *AnomalyError
	if !errors.As(err, &a) || a.Kind != want {
		t.Fatalf("error = %v, want AnomalyError %v", err, want)
	}
	if !strings.HasPrefix(err.Error(), "unexpected response from GitHub") {
		t.Fatalf("anomaly text %q does not start with the §4.5 reason", err.Error())
	}
}

func TestListOwnedReadsEveryPage(t *testing.T) { // AC-01, AC-32, AC-09, FR-05, FR-40, S-11 (cursor as given), D-049
	cases := []struct {
		name   string
		total  int
		sizes  []int
		afters []string
	}{
		{"150 over three pages of 50", 150, []int{50, 50, 50}, []string{"", "c1", "c2"}},
		{"50 in one page", 50, []int{50}, []string{""}},
		{"51 over two pages", 51, []int{50, 1}, []string{"", "c1"}},
		{"short non-last pages continue (AC-32)", 150, []int{30, 50, 50, 20}, []string{"", "c1", "c2", "c3"}},
		{"total 150 as 40+40+40+30 (AC-33, QA-V35)", 150, []int{40, 40, 40, 30}, []string{"", "c1", "c2", "c3"}},
		{"empty account (AC-09)", 0, []int{0}, []string{""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gw := &testfakes.Gateway{Listings: pages(tc.total, tc.sizes...)}
			got, err := run(t, gw)
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			for _, n := range tc.sizes {
				want += n
			}
			if len(got) != want || got == nil {
				t.Fatalf("entries = %d (nil %v), want %d", len(got), got == nil, want)
			}
			ids := map[int64]bool{}
			for _, r := range got {
				ids[r.ID] = true
			}
			if len(ids) != want {
				t.Fatalf("distinct entries = %d, want %d", len(ids), want)
			}
			if a := afters(gw); !slices.Equal(a, tc.afters) || len(gw.Calls) != len(tc.afters) {
				t.Fatalf("requests carried cursors %q (calls %d), want %q", a, len(gw.Calls), tc.afters)
			}
			for _, c := range gw.Calls {
				if c.Secret.Reveal() != token {
					t.Fatal("a listing request did not use the session token (P-5, AC-24)")
				}
			}
		})
	}
}

func TestListOwnedLoopBound(t *testing.T) { // AC-33, S-13, D-046; page size 50 (D-049) → bound = total + 50
	t.Run("endless pages stop once more than total+50 entries arrived", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: pages(150, 50, 50, 50, 50, 50, 50, 50, 50)}
		for i := range gw.Listings {
			gw.Listings[i].Page.HasNextPage, gw.Listings[i].Page.EndCursor = true, fmt.Sprintf("c%d", i+1)
		}
		got, err := run(t, gw)
		anomaly(t, err, AnomalyBound)
		if got != nil {
			t.Fatal("entries returned after a failed listing")
		}
		if n := len(gw.Calls); n != 5 { // 250 > 200 after the fifth page
			t.Fatalf("requests = %d, want 5", n)
		}
	})
	t.Run("exactly total+50 entries is accepted", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: pages(150, 50, 50, 50, 50)}
		if got, err := run(t, gw); err != nil || len(got) != 200 {
			t.Fatalf("got %d, %v", len(got), err)
		}
	})
	t.Run("one entry more fails", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: pages(150, 50, 50, 50, 50, 1)}
		_, err := run(t, gw)
		anomaly(t, err, AnomalyBound)
	})
	t.Run("one repository created during listing is tolerated", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: pages(150, 50, 50, 50, 1)}
		if got, err := run(t, gw); err != nil || len(got) != 151 {
			t.Fatalf("got %d, %v", len(got), err)
		}
	})
	t.Run("the bound counts entries before the owner drop", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: pages(0, 50, 1)}
		for i := range gw.Listings[0].Page.Repos {
			gw.Listings[0].Page.Repos[i].Owner = "someone-else"
		}
		_, err := run(t, gw)
		anomaly(t, err, AnomalyBound)
	})
	t.Run("only the first page's total counts", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: pages(60, 50, 10)}
		gw.Listings[1].Page.TotalCount = 0
		if got, err := run(t, gw); err != nil || len(got) != 60 {
			t.Fatalf("got %d, %v", len(got), err)
		}
	})
	t.Run("a negative total is refused", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: pages(-1, 1)}
		_, err := run(t, gw)
		anomaly(t, err, AnomalyInvalidTotal)
	})
}

func TestListOwnedPaginationAnomalies(t *testing.T) { // AC-17, S-4, QA-V33 (null and empty cursors both reach the core as "")
	cases := []struct {
		name     string
		edit     func(r []testfakes.ListingReply)
		want     AnomalyKind
		requests int
	}{
		{"more pages, no cursor", func(r []testfakes.ListingReply) { r[0].Page.EndCursor = "" }, AnomalyNoCursor, 1},
		{"more pages, no cursor on page 2", func(r []testfakes.ListingReply) { r[1].Page.EndCursor = "" }, AnomalyNoCursor, 2},
		{"cursor repeated", func(r []testfakes.ListingReply) { r[1].Page.EndCursor = "c1" }, AnomalyRepeatedCursor, 2},
		{"cursor cycle", func(r []testfakes.ListingReply) { r[2].Page.EndCursor = "c1" }, AnomalyRepeatedCursor, 3},
		{"empty page announcing more", func(r []testfakes.ListingReply) { r[1].Page.Repos = []ports.RepoEntry{} }, AnomalyEmptyPage, 2},
		{"empty first page announcing more", func(r []testfakes.ListingReply) { r[0].Page.Repos = nil }, AnomalyEmptyPage, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			replies := pages(200, 50, 50, 50, 50)
			tc.edit(replies)
			gw := &testfakes.Gateway{Listings: replies}
			got, err := run(t, gw)
			anomaly(t, err, tc.want)
			if got != nil {
				t.Fatal("entries returned after a failed listing")
			}
			if n := len(gw.Calls); n != tc.requests {
				t.Fatalf("requests = %d, want %d (no request after the anomalous page)", n, tc.requests)
			}
		})
	}
}

func TestListOwnedDuplicateID(t *testing.T) { // AC-31, S-12 (fail-closed, not de-duplicated)
	t.Run("across pages", func(t *testing.T) {
		replies := pages(100, 50, 50)
		replies[1].Page.Repos[7].ID = replies[0].Page.Repos[3].ID
		gw := &testfakes.Gateway{Listings: replies}
		got, err := run(t, gw)
		anomaly(t, err, AnomalyDuplicate)
		if got != nil || len(gw.Calls) != 2 {
			t.Fatalf("got %d entries, %d requests", len(got), len(gw.Calls))
		}
	})
	t.Run("within a page", func(t *testing.T) {
		replies := pages(50, 50)
		replies[0].Page.Repos[1].ID = replies[0].Page.Repos[0].ID
		_, err := run(t, &testfakes.Gateway{Listings: replies})
		anomaly(t, err, AnomalyDuplicate)
	})
}

func TestListOwnedFailuresEndTheListing(t *testing.T) { // AC-12, AC-13, AC-14, AC-16, AC-17, FR-40, D-033
	failures := []error{
		&ports.NetworkError{Step: ports.StepListing},
		&ports.NetworkError{Step: ports.StepListing, Timeout: true},
		&ports.RateLimitError{Step: ports.StepListing, ResetAt: time.Unix(1800000000, 0)},
		&ports.RateLimitError{Step: ports.StepListing, Secondary: true},
		ports.ErrRejected,
		&ports.UnexpectedError{Step: ports.StepListing, Status: 502},
		&ports.UnexpectedError{Step: ports.StepListing, Status: 307, Detail: text.Sanitize("redirect not followed")},
		&ports.UnexpectedError{Step: ports.StepListing, Status: 200, Detail: text.Sanitize("malformed response body")},
	}
	for _, page := range []int{1, 2} {
		for _, f := range failures {
			t.Run(fmt.Sprintf("page %d: %v", page, f), func(t *testing.T) {
				replies := pages(150, 50, 50, 50)[:page]
				replies[page-1] = testfakes.ListingReply{Err: f}
				gw := &testfakes.Gateway{Listings: replies}
				got, err := run(t, gw)
				if err != f {
					t.Fatalf("error = %v, want the gateway's error unchanged", err)
				}
				if got != nil {
					t.Fatal("entries from earlier pages were returned")
				}
				if len(gw.Calls) != page || gw.CallCount(testfakes.MethodGetUser) != 0 {
					t.Fatalf("requests = %d, want %d (never re-sent, no probe)", len(gw.Calls), page)
				}
			})
		}
	}
}

func TestListOwnedForbiddenIsProbed(t *testing.T) { // AC-15, D-038(2), ADR-0005 item 4a
	forbidden := &ports.ForbiddenError{Step: ports.StepListing, Detail: text.Sanitize("Resource protected")}
	t.Run("probe finds repo removed", func(t *testing.T) {
		replies := pages(100, 50, 50)
		replies[1] = testfakes.ListingReply{Err: forbidden}
		gw := &testfakes.Gateway{Listings: replies,
			Users: []testfakes.UserReply{{User: ports.User{Login: login, Scopes: []string{"read:org"}}}}}
		got, err := run(t, gw)
		if !errors.Is(err, auth.ErrPermissionRemoved) || got != nil {
			t.Fatalf("error = %v, want ErrPermissionRemoved", err)
		}
		if gw.CallCount(testfakes.MethodGetUser) != 1 || len(gw.Calls) != 3 || gw.Calls[2].Secret.Reveal() != token {
			t.Fatalf("calls = %+v, want exactly one probe with the session token after page 2", gw.Calls)
		}
	})
	t.Run("probe with repo is undetermined", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: []testfakes.ListingReply{{Err: forbidden}},
			Users: []testfakes.UserReply{{User: ports.User{Login: login, Scopes: []string{"repo"}}}}}
		_, err := run(t, gw)
		var a *auth.AccessRestrictedError
		if !errors.As(err, &a) || !a.Undetermined || a.Detail.String() != "Resource protected" {
			t.Fatalf("error = %#v", err)
		}
	})
	t.Run("SSO needs no probe", func(t *testing.T) {
		gw := &testfakes.Gateway{Listings: []testfakes.ListingReply{{Err: &ports.ForbiddenError{Step: ports.StepListing, SSO: true}}}}
		_, err := run(t, gw)
		var a *auth.AccessRestrictedError
		if !errors.As(err, &a) || a.Detail.String() != "single sign-on authorization required" {
			t.Fatalf("error = %v", err)
		}
		if gw.CallCount(testfakes.MethodGetUser) != 0 {
			t.Fatal("a probe was sent for an SSO 403")
		}
	})
}

func TestListOwnedOwnerCheck(t *testing.T) { // AC-06 (S-5 part), AC-08 (S-5 part), AC-35, BR-01
	t.Run("foreign entries are dropped", func(t *testing.T) {
		replies := pages(3, 3)
		replies[0].Page.Repos[1].Owner = "M"
		got, err := run(t, &testfakes.Gateway{Listings: replies})
		if err != nil || len(got) != 2 {
			t.Fatalf("got %d, %v; want 2 entries", len(got), err)
		}
		for _, r := range got {
			if r.Owner != login {
				t.Fatalf("entry owned by %q was kept", r.Owner)
			}
		}
	})
	t.Run("owner compared ASCII case-insensitively", func(t *testing.T) {
		replies := pages(2, 2)
		replies[0].Page.Repos[0].Owner = "OCTO-USER"
		replies[0].Page.Repos[1].Owner = "Octo-User"
		if got, err := run(t, &testfakes.Gateway{Listings: replies}); err != nil || len(got) != 2 {
			t.Fatalf("got %d, %v", len(got), err)
		}
	})
	t.Run("only ASCII letters fold", func(t *testing.T) {
		replies := pages(2, 2)
		replies[0].Page.Repos[0].Owner = "octo-uſer" // U+017F folds to "s" under Unicode rules, not ASCII
		got, err := run(t, &testfakes.Gateway{Listings: replies})
		if err != nil || len(got) != 1 {
			t.Fatalf("got %d, %v; want the non-ASCII look-alike dropped", len(got), err)
		}
	})
	t.Run("renamed login from the guard", func(t *testing.T) {
		replies := pages(1, 1)
		replies[0].Page.Repos[0].Owner = "L2"
		s := session()
		s.Login = "L2"
		if got, err := ListOwned(context.Background(), &testfakes.Gateway{Listings: replies}, s); err != nil || len(got) != 1 {
			t.Fatalf("got %d, %v", len(got), err)
		}
	})
	t.Run("every entry foreign fails, never 'no repositories'", func(t *testing.T) {
		replies := pages(60, 50, 10)
		for p := range replies {
			for i := range replies[p].Page.Repos {
				replies[p].Page.Repos[i].Owner = "M"
			}
		}
		got, err := run(t, &testfakes.Gateway{Listings: replies})
		anomaly(t, err, AnomalyAllForeign)
		if got != nil {
			t.Fatal("entries returned")
		}
	})
}

func TestListOwnedReadme(t *testing.T) { // AC-04, AC-05, FR-06, D-023, S-6, QA-L19
	f := func(name string) ports.TreeEntry { return ports.TreeEntry{Name: name, Kind: ports.EntryFile} }
	cases := []struct {
		name    string
		entries []ports.TreeEntry
		noRef   bool
		want    bool
	}{
		{"README.md", []ports.TreeEntry{f("a.go"), f("README.md")}, false, true},
		{"readme.rst", []ports.TreeEntry{f("readme.rst")}, false, true},
		{"README", []ports.TreeEntry{f("README")}, false, true},
		{"ReAdMe.Md (S-6)", []ports.TreeEntry{f("ReAdMe.Md")}, false, true},
		{"README.md.bak (S-6)", []ports.TreeEntry{f("README.md.bak")}, false, true},
		{"README symlink or executable: a blob (S-6)", []ports.TreeEntry{f("README")}, false, true},
		{"README. (S-6)", []ports.TreeEntry{f("README.")}, false, false},
		{"README submodule (S-6)", []ports.TreeEntry{{Name: "README", Kind: ports.EntrySubmodule}}, false, false},
		{"README directory", []ports.TreeEntry{{Name: "README", Kind: ports.EntryDir}}, false, false},
		{"README of an unknown kind", []ports.TreeEntry{{Name: "README", Kind: ports.EntryOther}}, false, false},
		{"README-old.md", []ports.TreeEntry{f("README-old.md")}, false, false},
		{"READMEX", []ports.TreeEntry{f("READMEX")}, false, false},
		{"docs/README.md is not at the root", []ports.TreeEntry{{Name: "docs", Kind: ports.EntryDir}}, false, false},
		{"Turkish dotted I is not ASCII", []ports.TreeEntry{f("READMİ")}, false, false},
		{"no README", []ports.TreeEntry{f("main.go")}, false, false},
		{"empty root (QA-L19)", []ports.TreeEntry{}, false, false},
		{"empty repository: no default branch", nil, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := repo(1, "x")
			r.RootEntries = tc.entries
			if tc.noRef {
				r.HasDefaultBranch, r.RootEntries = false, nil
			}
			gw := &testfakes.Gateway{Listings: []testfakes.ListingReply{{Page: ports.RepoPage{TotalCount: 1, Repos: []ports.RepoEntry{r}}}}}
			got, err := run(t, gw)
			if err != nil {
				t.Fatal(err)
			}
			if got[0].HasReadme != tc.want {
				t.Fatalf("HasReadme = %v, want %v", got[0].HasReadme, tc.want)
			}
		})
	}
}

func TestListOwnedOrder(t *testing.T) { // AC-07, S-8
	page := ports.RepoPage{TotalCount: 6, Repos: []ports.RepoEntry{
		repo(1, "beta"), repo(2, "Alpha"), repo(3, "gamma"), repo(4, "alpha-2"), repo(5, "b"), repo(6, "B"),
	}}
	got, err := run(t, &testfakes.Gateway{Listings: []testfakes.ListingReply{{Page: page}}})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range got {
		names = append(names, r.Name)
	}
	// "B" and "b" tie case-insensitively (impossible on GitHub): raw name breaks the tie (A-6).
	if want := []string{"Alpha", "alpha-2", "B", "b", "beta", "gamma"}; !slices.Equal(names, want) {
		t.Fatalf("order = %q, want %q", names, want)
	}
}

func TestListOwnedSnapshotFields(t *testing.T) { // AC-02 (data part), §4.1 step 6
	pushed := time.Date(2026, 3, 1, 2, 30, 0, 0, time.UTC)
	r := ports.RepoEntry{ID: 42, Name: "n", Owner: login, Visibility: "PRIVATE", Description: "d\x1b",
		PushedAt: pushed, IsFork: true, IsArchived: true, HasDefaultBranch: true,
		RootEntries: []ports.TreeEntry{{Name: "README.md", Kind: ports.EntryFile}}}
	got, err := run(t, &testfakes.Gateway{Listings: []testfakes.ListingReply{{Page: ports.RepoPage{TotalCount: 1, Repos: []ports.RepoEntry{r}}}}})
	if err != nil {
		t.Fatal(err)
	}
	want := model.RepoSnapshot{ID: 42, Name: "n", Owner: login, Visibility: "PRIVATE", Description: "d\x1b",
		PushedAt: pushed, IsFork: true, IsArchived: true, HasReadme: true}
	if got[0] != want {
		t.Fatalf("snapshot = %+v, want %+v", got[0], want)
	}
}

func TestListOwnedInterrupt(t *testing.T) { // AC-25 (core part), S-10, D-046
	t.Run("between pages: no further request", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		gw := &testfakes.Gateway{Listings: pages(100, 50, 50)}
		gw.OnCall = func(context.Context, string) error { cancel(); return nil } // page 1 is answered, then the user interrupts
		got, err := ListOwned(ctx, gw, session())
		if !errors.Is(err, auth.ErrInterrupted) || got != nil {
			t.Fatalf("got %d, %v; want ErrInterrupted", len(got), err)
		}
		if len(gw.Calls) != 1 {
			t.Fatalf("requests = %d, want 1", len(gw.Calls))
		}
	})
	t.Run("page 2 pending: ends at once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			gw := &testfakes.Gateway{Listings: pages(100, 50, 50)}
			gw.OnCall = func(ctx context.Context, _ string) error {
				if len(gw.Calls) < 2 {
					return nil
				}
				<-ctx.Done() // GitHub never answers page 2
				return ctx.Err()
			}
			var cancelledAt time.Time
			time.AfterFunc(5*time.Second, func() { cancelledAt = time.Now(); cancel() })
			got, err := ListOwned(ctx, gw, session())
			if !errors.Is(err, auth.ErrInterrupted) || got != nil {
				t.Fatalf("got %d, %v; want ErrInterrupted", len(got), err)
			}
			if el := time.Since(cancelledAt); el >= time.Second {
				t.Fatalf("ended %v after the interrupt, want < 1s", el)
			}
			if len(gw.Calls) != 2 {
				t.Fatalf("requests = %d, want 2", len(gw.Calls))
			}
		})
	})
	t.Run("during the 403 probe", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		gw := &testfakes.Gateway{Listings: []testfakes.ListingReply{{Err: &ports.ForbiddenError{Step: ports.StepListing}}}}
		gw.OnCall = func(ctx context.Context, m string) error {
			if m == testfakes.MethodGetUser {
				cancel()
				return ctx.Err()
			}
			return nil
		}
		if _, err := ListOwned(ctx, gw, session()); !errors.Is(err, auth.ErrInterrupted) {
			t.Fatalf("error = %v, want ErrInterrupted", err)
		}
	})
	t.Run("already interrupted: nothing is sent", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		gw := &testfakes.Gateway{Listings: pages(1, 1)}
		if _, err := ListOwned(ctx, gw, session()); !errors.Is(err, auth.ErrInterrupted) || len(gw.Calls) != 0 {
			t.Fatalf("error = %v, requests = %d", err, len(gw.Calls))
		}
	})
}

func TestAnomalyTexts(t *testing.T) {
	for _, k := range []AnomalyKind{AnomalyNoCursor, AnomalyRepeatedCursor, AnomalyEmptyPage, AnomalyDuplicate,
		AnomalyBound, AnomalyInvalidTotal, AnomalyAllForeign} {
		e := (&AnomalyError{Kind: k}).Error()
		if !strings.HasPrefix(e, "unexpected response from GitHub: ") || len(e) < len("unexpected response from GitHub: ")+10 {
			t.Errorf("%v text = %q", k, e)
		}
	}
	if AnomalyKind(99).String() != "AnomalyKind(99)" || AnomalyBound.String() != "AnomalyBound" {
		t.Error("AnomalyKind.String is wrong")
	}
}
