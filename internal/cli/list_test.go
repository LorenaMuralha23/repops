package cli

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// End-to-end tests of "repops list" (UC-02): every test enters through the
// CLI dispatcher (cli.Run) with fakes only at the ports (D-040, spec §1).

const (
	listLogin = "octo-user"
	// listCursor is a sentinel cursor: it must never be displayed (spec §9).
	listCursorPrefix = "SENTINELCURSOR-"
	msgNoListWanted  = "No list is shown because it would be incomplete."
)

// utcMinus3 is the fixed local zone of AC-02 (P-4: injected, not TZ).
var utcMinus3 = time.FixedZone("UTC-03:00", -3*3600)

func listRepo(id int64, name string) ports.RepoEntry {
	return ports.RepoEntry{ID: id, Name: name, Owner: listLogin, Visibility: "PUBLIC",
		Description: "repository " + name, PushedAt: time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC),
		HasDefaultBranch: true, RootEntries: []ports.TreeEntry{}}
}

// listPages scripts consecutive pages with the given sizes, distinct IDs and
// names "repo-0001", ...; the last page announces no further page. Cursors
// are sentinels.
func listPages(total int, sizes ...int) []testfakes.ListingReply {
	var out []testfakes.ListingReply
	id := int64(1)
	for i, n := range sizes {
		p := ports.RepoPage{TotalCount: total, Repos: []ports.RepoEntry{}}
		for range n {
			p.Repos = append(p.Repos, listRepo(id, fmt.Sprintf("repo-%04d", id)))
			id++
		}
		if i < len(sizes)-1 {
			p.HasNextPage, p.EndCursor = true, fmt.Sprintf("%s%d", listCursorPrefix, i+1)
		}
		out = append(out, testfakes.ListingReply{Page: p})
	}
	return out
}

// onePage scripts a single, last page holding repos.
func onePage(repos ...ports.RepoEntry) []testfakes.ListingReply {
	return []testfakes.ListingReply{{Page: ports.RepoPage{TotalCount: len(repos), Repos: repos}}}
}

// connectedAs returns a store holding a sentinel credential for login and a
// gateway whose guard GET /user answers login with scopes.
func connectedAs(login string, scopes ...string) (*testfakes.Store, *testfakes.Gateway) {
	store := testfakes.NewStore()
	store.Put(testfakes.StoreAccount, sentinelCredential(login))
	return store, &testfakes.Gateway{Users: []testfakes.UserReply{user(login, scopes...)}}
}

type listRun struct {
	code           int
	stdout, stderr string
}

// execList runs "repops list" through cli.Run (the dispatcher and its crash
// handler). It checks the cross-cutting rules of every run: no secret or
// cursor sentinel and no raw control rune in any output (AC-26, NFR-08).
func execList(t *testing.T, ctx context.Context, store *testfakes.Store, gw ports.GitHubGateway, loc *time.Location) listRun {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(ctx, []string{"list"}, &out, &errOut, Deps{Store: store, Gateway: gw, GOOS: "windows", Location: loc})
	r := listRun{code: code, stdout: out.String(), stderr: errOut.String()}
	all := r.stdout + r.stderr
	assertNoLoginSecret(t, all) // any "SENTINEL": tokens and cursors
	for _, s := range accessSentinels {
		if strings.Contains(all, s) {
			t.Fatalf("output leaks a secret:\n%s", all)
		}
	}
	assertNoRawControl(t, all)
	return r
}

func list(t *testing.T, store *testfakes.Store, gw ports.GitHubGateway) listRun {
	t.Helper()
	return execList(t, context.Background(), store, gw, time.UTC)
}

// entries applies the documented layout rule (P-1, AC-10): the entries are
// the stdout lines before the first empty line; the last line is the total.
func entries(t *testing.T, stdout string) (lines []string, total string) {
	t.Helper()
	if !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("stdout does not end with a line break: %q", stdout)
	}
	all := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	i := slices.Index(all, "")
	if i < 0 || i != len(all)-2 {
		t.Fatalf("stdout does not follow the layout rule (entries, empty line, total):\n%s", stdout)
	}
	return all[:i], all[len(all)-1]
}

// names returns the first column of each entry.
func names(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.Fields(l)[0]
	}
	return out
}

func (r listRun) assertSuccess(t *testing.T) {
	t.Helper()
	if r.code != ExitSuccess || r.stderr != "" {
		t.Fatalf("exit = %d, stderr:\n%s", r.code, r.stderr)
	}
}

// assertListFailure: exit 1, nothing on stdout, every stderr line prefixed,
// the reason and the "no list" line present (FR-40, S-3).
func (r listRun) assertListFailure(t *testing.T, want ...string) {
	t.Helper()
	if r.code != ExitFailure {
		t.Fatalf("exit = %d, want %d; stderr:\n%s", r.code, ExitFailure, r.stderr)
	}
	if r.stdout != "" {
		t.Fatalf("stdout must be empty on failure, got:\n%s", r.stdout)
	}
	for _, line := range strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n") {
		if !strings.HasPrefix(line, "repops list: ") {
			t.Errorf("stderr line without the command prefix: %q", line)
		}
	}
	mustContain(t, r.stderr, append([]string{msgNoListWanted}, want...)...)
}

// --- Successful listing ---

func TestListShowsEveryPage(t *testing.T) { // AC-01, AC-08, AC-32, AC-33 (QA-V35), AC-34 (cursor as variable), D-049
	cases := []struct {
		name  string
		total int
		sizes []int
	}{
		{"150 over three pages of 50", 150, []int{50, 50, 50}},
		{"50 in one page", 50, []int{50}},
		{"51 over two pages", 51, []int{50, 1}},
		{"short non-last pages (AC-32)", 150, []int{30, 50, 50, 20}},
		{"total 150 as 40+40+40+30 (AC-33, QA-V35)", 150, []int{40, 40, 40, 30}},
		{"one repository created during listing (AC-33)", 150, []int{50, 50, 50, 1}},
		{"one repository (AC-08)", 1, []int{1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo")
			gw.Listings = listPages(tc.total, tc.sizes...)
			r := list(t, store, gw)
			r.assertSuccess(t)
			want := 0
			for _, n := range tc.sizes {
				want += n
			}
			lines, total := entries(t, r.stdout)
			if len(lines) != want {
				t.Fatalf("entries = %d, want %d", len(lines), want)
			}
			got := names(lines)
			for i := range want {
				if got[i] != fmt.Sprintf("repo-%04d", i+1) {
					t.Fatalf("entry %d is %q", i, got[i])
				}
			}
			wantTotal := fmt.Sprintf("%d repositories", want)
			if want == 1 {
				wantTotal = "1 repository"
			}
			if total != wantTotal {
				t.Fatalf("total line = %q, want %q", total, wantTotal)
			}
			// One request per page; each after the first carries the
			// previous page's cursor (AC-01).
			var cursors []string
			for _, c := range gw.Calls {
				if c.Method == testfakes.MethodListOwned {
					cursors = append(cursors, c.After)
				}
			}
			if len(cursors) != len(tc.sizes) {
				t.Fatalf("listing requests = %d, want %d", len(cursors), len(tc.sizes))
			}
			for i, c := range cursors {
				want := ""
				if i > 0 {
					want = fmt.Sprintf("%s%d", listCursorPrefix, i)
				}
				if c != want {
					t.Fatalf("request %d carried cursor %q, want %q", i+1, c, want)
				}
			}
		})
	}
}

func TestListEntryFields(t *testing.T) { // AC-02, FR-06, S-7, P-4
	fixture := ports.RepoEntry{ID: 987654, Name: "sample-app", Owner: listLogin, Visibility: "PRIVATE",
		Description: "A sample project", PushedAt: time.Date(2026, 3, 1, 2, 30, 0, 0, time.UTC),
		IsFork: true, HasDefaultBranch: true, RootEntries: []ports.TreeEntry{{Name: "README.md", Kind: ports.EntryFile}}}
	cases := []struct {
		loc  *time.Location
		date string
	}{
		{utcMinus3, "pushed 2026-02-28"},
		{time.UTC, "pushed 2026-03-01"},
	}
	for _, tc := range cases {
		t.Run(tc.loc.String(), func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo")
			gw.Listings = onePage(fixture)
			r := execList(t, context.Background(), store, gw, tc.loc)
			r.assertSuccess(t)
			lines, total := entries(t, r.stdout)
			if len(lines) != 1 || total != "1 repository" {
				t.Fatalf("stdout:\n%s", r.stdout)
			}
			mustContainInOrder(t, lines[0], "sample-app", "private", "fork: yes", "archived: no", "README: yes",
				tc.date, "A sample project")
			if strings.Contains(r.stdout, "987654") {
				t.Fatal("the repository identifier must not be displayed (§4.1 step 6)")
			}
		})
	}
}

func TestListLayoutIsAligned(t *testing.T) { // D-048 layout: aligned columns, description last
	store, gw := connectedAs(listLogin, "repo")
	a := listRepo(1, "Alpha")
	a.Visibility, a.Description = "PRIVATE", "A sample project"
	b := listRepo(2, "alpha-2")
	b.IsFork, b.IsArchived, b.HasDefaultBranch, b.RootEntries, b.PushedAt, b.Description = true, true, false, nil, time.Time{}, ""
	gw.Listings = onePage(b, a)
	r := list(t, store, gw)
	r.assertSuccess(t)
	want := "Alpha    private  fork: no   archived: no   README: no  pushed 2026-05-10  A sample project\n" +
		"alpha-2  public   fork: yes  archived: yes  README: no  never pushed       no description\n" +
		"\n2 repositories\n"
	if r.stdout != want {
		t.Fatalf("stdout:\n%s\nwant:\n%s", r.stdout, want)
	}
}

func TestListDescriptionsAndStates(t *testing.T) { // AC-03, S-7, D-9
	long350, long2000, name100 := strings.Repeat("d", 349)+"E", strings.Repeat("x", 1999)+"Z", strings.Repeat("n", 100)
	cases := []struct {
		name string
		edit func(r *ports.RepoEntry)
		want []string
	}{
		{"empty description", func(r *ports.RepoEntry) { r.Description = "" }, []string{"no description"}},
		{"blank raw description", func(r *ports.RepoEntry) { r.Description = " \t\x1b\u200b\u202e " }, []string{"no description"}},
		{"trimmed description", func(r *ports.RepoEntry) { r.Description = "  text  " }, []string{"pushed 2026-05-10  text"}},
		{"never pushed", func(r *ports.RepoEntry) { r.PushedAt = time.Time{} }, []string{"never pushed"}},
		{"both states explicit (no)", func(r *ports.RepoEntry) {}, []string{"fork: no", "archived: no", "README: no"}},
		{"both states explicit (yes)", func(r *ports.RepoEntry) {
			r.IsFork, r.IsArchived, r.RootEntries = true, true, []ports.TreeEntry{{Name: "README", Kind: ports.EntryFile}}
		}, []string{"fork: yes", "archived: yes", "README: yes"}},
		{"350-character description in full", func(r *ports.RepoEntry) { r.Description = long350 }, []string{long350}},
		{"2,000-character description in full", func(r *ports.RepoEntry) { r.Description = long2000 }, []string{long2000}},
		{"100-character name in full", func(r *ports.RepoEntry) { r.Name = name100 }, []string{name100 + " "}},
		{"other visibility shown as reported", func(r *ports.RepoEntry) { r.Visibility = "INTERNAL" }, []string{"INTERNAL"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo")
			r0 := listRepo(1, "subject")
			tc.edit(&r0)
			gw.Listings = onePage(r0)
			r := list(t, store, gw)
			r.assertSuccess(t)
			lines, _ := entries(t, r.stdout)
			if len(lines) != 1 {
				t.Fatalf("entries = %d", len(lines))
			}
			mustContain(t, lines[0], tc.want...)
			if strings.HasSuffix(lines[0], " ") {
				t.Fatalf("entry has trailing white space: %q", lines[0])
			}
		})
	}
}

func TestListReadmeEndToEnd(t *testing.T) { // AC-04, AC-05 (one case each end to end; full table in core)
	file := func(n string) []ports.TreeEntry { return []ports.TreeEntry{{Name: n, Kind: ports.EntryFile}} }
	withReadme, withoutReadme, empty := listRepo(1, "has-readme"), listRepo(2, "no-readme"), listRepo(3, "empty-repo")
	withReadme.RootEntries = file("ReAdMe.Md")
	withoutReadme.RootEntries = append(file("README-old.md"), ports.TreeEntry{Name: "README", Kind: ports.EntryDir})
	empty.HasDefaultBranch, empty.RootEntries = false, nil
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = onePage(withReadme, withoutReadme, empty)
	r := list(t, store, gw)
	r.assertSuccess(t)
	lines, _ := entries(t, r.stdout)
	want := map[string]string{"empty-repo": "README: no", "has-readme": "README: yes", "no-readme": "README: no"}
	for _, l := range lines {
		mustContain(t, l, want[strings.Fields(l)[0]])
	}
	if strings.Contains(r.stdout, "README-old") || strings.Contains(r.stdout, "ReAdMe.Md") {
		t.Fatal("root entry names must never be displayed (§6)")
	}
}

func TestListOrderOwnerAndTotal(t *testing.T) { // AC-06 (S-5), AC-07, AC-08 (S-5), AC-35 (case, renamed login)
	t.Run("order is case-insensitive by name (AC-07)", func(t *testing.T) {
		store, gw := connectedAs(listLogin, "repo")
		gw.Listings = onePage(listRepo(1, "beta"), listRepo(2, "Alpha"), listRepo(3, "gamma"), listRepo(4, "alpha-2"))
		r := list(t, store, gw)
		r.assertSuccess(t)
		lines, total := entries(t, r.stdout)
		if got := names(lines); !slices.Equal(got, []string{"Alpha", "alpha-2", "beta", "gamma"}) || total != "4 repositories" {
			t.Fatalf("order %q, total %q", got, total)
		}
	})
	t.Run("foreign owner dropped, total excludes it (AC-06, AC-08)", func(t *testing.T) {
		store, gw := connectedAs(listLogin, "repo")
		foreign := listRepo(2, "not-mine")
		foreign.Owner = "M"
		gw.Listings = onePage(listRepo(1, "mine-1"), foreign, listRepo(3, "mine-2"))
		r := list(t, store, gw)
		r.assertSuccess(t)
		lines, total := entries(t, r.stdout)
		if got := names(lines); !slices.Equal(got, []string{"mine-1", "mine-2"}) || total != "2 repositories" {
			t.Fatalf("entries %q, total %q", got, total)
		}
	})
	t.Run("owner differs only in case (AC-35)", func(t *testing.T) {
		store, gw := connectedAs("L", "repo")
		r1 := listRepo(1, "x")
		r1.Owner = "l"
		gw.Listings = onePage(r1)
		r := list(t, store, gw)
		r.assertSuccess(t)
		if lines, _ := entries(t, r.stdout); len(lines) != 1 {
			t.Fatalf("stdout:\n%s", r.stdout)
		}
	})
	t.Run("renamed login (AC-35)", func(t *testing.T) {
		store := testfakes.NewStore()
		store.Put(testfakes.StoreAccount, sentinelCredential("L"))
		gw := &testfakes.Gateway{Users: []testfakes.UserReply{user("L2", "repo")}}
		r1 := listRepo(1, "x")
		r1.Owner = "L2"
		gw.Listings = onePage(r1)
		r := list(t, store, gw)
		r.assertSuccess(t)
		if lines, _ := entries(t, r.stdout); len(lines) != 1 {
			t.Fatalf("stdout:\n%s", r.stdout)
		}
	})
	t.Run("every entry foreign fails (AC-35)", func(t *testing.T) {
		store, gw := connectedAs(listLogin, "repo")
		a, b := listRepo(1, "a"), listRepo(2, "b")
		a.Owner, b.Owner = "M", "M"
		gw.Listings = onePage(a, b)
		r := list(t, store, gw)
		r.assertListFailure(t, "unexpected response from GitHub")
		if strings.Contains(r.stderr, "no repositories found") {
			t.Fatal("all-foreign must not read as an empty account")
		}
	})
}

func TestListEmptyAccount(t *testing.T) { // AC-09, FR-08
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = listPages(0, 0)
	r := list(t, store, gw)
	r.assertSuccess(t)
	if r.stdout != "no repositories found\n" {
		t.Fatalf("stdout = %q", r.stdout)
	}
}

func TestListHostileText(t *testing.T) { // AC-10, NFR-08, S-14
	hostile := []string{"\x1b[31m", "\x1b]0;title\x07", "\n", "\r", "\t", "\x7f", "\u0085", "\u009b", "\u202e",
		"\u200b", "\u200d", "\u2028", "\u2029"}
	var repos []ports.RepoEntry
	for i, h := range hostile {
		r := listRepo(int64(i+1), fmt.Sprintf("n%02d%sx", i, h))
		r.Description = "d" + h + "e" + h
		repos = append(repos, r)
	}
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = onePage(repos...)
	r := list(t, store, gw) // asserts no raw control or format rune in the output
	r.assertSuccess(t)
	lines, total := entries(t, r.stdout)
	if len(lines) != len(hostile) || total != fmt.Sprintf("%d repositories", len(hostile)) {
		t.Fatalf("entries by the layout rule = %d, want %d:\n%s", len(lines), len(hostile), r.stdout)
	}
	for _, h := range hostile {
		// A raw LF from the data would add a line, which the entry count
		// above already rules out; stdout's own line breaks are LF.
		if h != "\n" && strings.Contains(r.stdout, h) {
			t.Fatalf("raw %q reached stdout", h)
		}
	}
	mustContain(t, r.stdout, `\x1b[31m`, `\n`, `\r`, `\t`, `\x7f`, `\x85`, `\x9b`, `\u202e`, `\u200b`, `\u200d`,
		`\u2028`, `\u2029`)
}

func TestListUnicodeText(t *testing.T) { // AC-37, NFR-08
	descs := map[string]string{
		"japanese": "リポジトリの説明",
		"arabic":   "وصف المستودع",
		"emoji":    "fun \U0001F600 project",
	}
	store, gw := connectedAs(listLogin, "repo")
	var repos []ports.RepoEntry
	id := int64(1)
	for name, d := range descs {
		r := listRepo(id, name)
		r.Description = d
		repos = append(repos, r)
		id++
	}
	zwj := listRepo(id, "zwj")
	zwj.Description = "family \U0001F468\u200d\U0001F469\u200d\U0001F467"
	gw.Listings = onePage(append(repos, zwj)...)
	r := list(t, store, gw)
	r.assertSuccess(t)
	for _, d := range descs {
		mustContain(t, r.stdout, d)
	}
	mustContain(t, r.stdout, "family \U0001F468\\u200d\U0001F469\\u200d\U0001F467")
}

func TestListSendsNoWriteRequest(t *testing.T) { // AC-11, AC-27 (fake side)
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = listPages(51, 50, 1)
	r := list(t, store, gw)
	r.assertSuccess(t)
	for _, c := range gw.Calls {
		if c.Method != testfakes.MethodGetUser && c.Method != testfakes.MethodListOwned {
			t.Fatalf("unexpected request %s", c.Method)
		}
	}
	if store.SaveCalls != 0 || store.DeleteAllCalls != 0 {
		t.Fatalf("store changed without a refresh: saves %d, deletes %d", store.SaveCalls, store.DeleteAllCalls)
	}
	for _, c := range gw.Calls {
		if c.Secret.Reveal() != sentinelAccess {
			t.Fatal("a request did not use the stored access token")
		}
	}
}

// --- Listing fails partway (FR-40) ---

func TestListFailuresShowNoList(t *testing.T) { // AC-12, AC-13, AC-14, AC-16, AC-17, D-033, S-3
	reset := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)
	evil := "boom\x1b[2J " + ports.Redacted
	cases := []struct {
		name string
		err  error
		want []string
	}{
		{"network error", &ports.NetworkError{Step: ports.StepListing},
			[]string{"network error during the repository listing.", msgCheckNetwork}},
		{"timeout", &ports.NetworkError{Step: ports.StepListing, Timeout: true},
			[]string{"network error during the repository listing (timed out).", msgCheckNetwork}},
		{"500", &ports.UnexpectedError{Step: ports.StepListing, Status: 500},
			[]string{"unexpected response from GitHub during the repository listing (HTTP 500).", "Try again later."}},
		{"502", &ports.UnexpectedError{Step: ports.StepListing, Status: 502}, []string{"unexpected response from GitHub", "(HTTP 502)"}},
		{"504", &ports.UnexpectedError{Step: ports.StepListing, Status: 504}, []string{"unexpected response from GitHub", "(HTTP 504)"}},
		{"malformed body", &ports.UnexpectedError{Step: ports.StepListing, Status: 200, Detail: text.Sanitize("malformed response body")},
			[]string{"unexpected response from GitHub during the repository listing (HTTP 200): malformed response body."}},
		{"400", &ports.UnexpectedError{Step: ports.StepListing, Status: 400}, []string{"unexpected response from GitHub", "(HTTP 400)"}},
		{"404", &ports.UnexpectedError{Step: ports.StepListing, Status: 404}, []string{"unexpected response from GitHub", "(HTTP 404)"}},
		{"422", &ports.UnexpectedError{Step: ports.StepListing, Status: 422}, []string{"unexpected response from GitHub", "(HTTP 422)"}},
		{"redirect not followed (AC-16)", &ports.UnexpectedError{Step: ports.StepListing, Status: 307},
			[]string{"unexpected response from GitHub", "(HTTP 307)"}},
		{"GraphQL error with data (AC-17)", &ports.UnexpectedError{Step: ports.StepListing, Status: 200, Detail: text.Sanitize(evil)},
			[]string{"unexpected response from GitHub", `boom\x1b[2J`}},
		{"401 (AC-14)", ports.ErrRejected, []string{"GitHub rejected the stored credential", msgListConnect}},
		{"primary rate limit with reset (AC-13)", &ports.RateLimitError{Step: ports.StepListing, ResetAt: reset},
			[]string{"rate limit reached", "resets at 2027-01-15T08:00:00Z", msgAfterReset}},
		{"primary rate limit without reset (AC-13)", &ports.RateLimitError{Step: ports.StepListing},
			[]string{"rate limit reached during the repository listing.", msgAfterReset}},
		{"secondary rate limit with wait (AC-13)", &ports.RateLimitError{Step: ports.StepListing, Secondary: true, RetryAfter: 90 * time.Second},
			[]string{"rate limit reached", "retry after 1m30s", msgAfterReset}},
	}
	for _, tc := range cases {
		for _, failing := range []int{1, 2} {
			t.Run(fmt.Sprintf("%s on page %d", tc.name, failing), func(t *testing.T) {
				store, gw := connectedAs(listLogin, "repo")
				gw.Listings = listPages(150, 50, 50, 50)
				gw.Listings[failing-1] = testfakes.ListingReply{Err: tc.err}
				r := list(t, store, gw)
				r.assertListFailure(t, tc.want...)
				if strings.Contains(r.stderr, "repo-0001") {
					t.Fatal("a page-1 repository name was shown")
				}
				if n := gw.CallCount(testfakes.MethodListOwned); n != failing {
					t.Fatalf("listing requests = %d, want %d (nothing after the failed one)", n, failing)
				}
				if tc.name != "401 (AC-14)" && strings.Contains(r.stderr, "rate limit") != strings.Contains(tc.name, "rate limit") {
					t.Fatalf("wrong reason:\n%s", r.stderr)
				}
			})
		}
	}
}

func TestListAnomaliesShowNoList(t *testing.T) { // AC-17 (pagination), AC-31, AC-33, S-4, S-12, S-13
	cases := []struct {
		name     string
		script   func() []testfakes.ListingReply
		requests int
	}{
		{"more pages without a cursor", func() []testfakes.ListingReply {
			p := listPages(150, 50, 50, 50)
			p[1].Page.EndCursor = ""
			return p
		}, 2},
		{"repeated cursor", func() []testfakes.ListingReply {
			p := listPages(150, 50, 50, 50)
			p[1].Page.EndCursor = p[0].Page.EndCursor
			return p
		}, 2},
		{"empty page announcing more", func() []testfakes.ListingReply {
			p := listPages(150, 50, 0, 50)
			p[1].Page.HasNextPage, p[1].Page.EndCursor = true, listCursorPrefix+"x"
			return p
		}, 2},
		{"duplicate identifier (AC-31)", func() []testfakes.ListingReply {
			p := listPages(100, 50, 50)
			p[1].Page.Repos[0].ID = p[0].Page.Repos[0].ID
			return p
		}, 2},
		{"endless pages past total+50 (AC-33)", func() []testfakes.ListingReply {
			p := listPages(150, 50, 50, 50, 50, 50, 50, 50)
			for i := range p {
				p[i].Page.HasNextPage, p[i].Page.EndCursor = true, fmt.Sprintf("%s%d", listCursorPrefix, i+1)
			}
			return p
		}, 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo")
			gw.Listings = tc.script()
			r := list(t, store, gw)
			r.assertListFailure(t, "unexpected response from GitHub: ", "Try again later.")
			if n := gw.CallCount(testfakes.MethodListOwned); n != tc.requests {
				t.Fatalf("listing requests = %d, want %d (no loop)", n, tc.requests)
			}
			if strings.Contains(r.stderr, "repo-0001") {
				t.Fatal("a repository name was shown")
			}
		})
	}
}

func TestListForbiddenIsProbed(t *testing.T) { // AC-15, D-038(2), ADR-0005 item 4a, BR-11
	reset := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)
	detail := text.Sanitize("Resource not accessible\x1b[2J " + ports.Redacted)
	forbidden := func(sso bool) error { return &ports.ForbiddenError{Step: ports.StepListing, SSO: sso, Detail: detail} }
	cases := []struct {
		name   string
		sso    bool
		probe  *testfakes.UserReply // nil: no probe expected
		want   []string
		absent []string
	}{
		{"SSO header, no probe", true, nil,
			[]string{"access restricted by GitHub: single sign-on authorization required.", msgCheckAccess}, []string{"cause could not be determined"}},
		{"probe 401", false, &testfakes.UserReply{Err: ports.ErrRejected},
			[]string{"GitHub rejected the stored credential", msgListConnect}, nil},
		{"probe rate limit", false, &testfakes.UserReply{Err: &ports.RateLimitError{Step: ports.StepValidation, ResetAt: reset}},
			[]string{"rate limit reached", "2027-01-15T08:00:00Z", msgAfterReset}, nil},
		{"probe 403", false, &testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 403,
			Detail: text.Sanitize("probe says no")}}, []string{"access restricted by GitHub: probe says no.", msgCheckAccess},
			[]string{"cause could not be determined"}},
		{"probe 200 without repo", false, &testfakes.UserReply{User: ports.User{Login: listLogin, Scopes: []string{"gist"}}},
			[]string{"insufficient permission: a required permission was removed.", msgListConnect}, nil},
		{"probe 200 with repo", false, &testfakes.UserReply{User: ports.User{Login: listLogin, Scopes: []string{"repo"}}},
			[]string{`access restricted by GitHub: Resource not accessible\x1b[2J`, "; cause could not be determined.", msgCheckAccess}, nil},
		{"probe network error", false, &testfakes.UserReply{Err: &ports.NetworkError{Step: ports.StepValidation}},
			[]string{"access restricted by GitHub", "; cause could not be determined."}, []string{"network error"}},
		{"probe 5xx", false, &testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 503}},
			[]string{"access restricted by GitHub", "; cause could not be determined."}, nil},
		{"probe unparseable", false, &testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 200,
			Detail: text.Sanitize("malformed response body")}}, []string{"; cause could not be determined."}, nil},
		{"probe redirect (A-5)", false, &testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 302}},
			[]string{"; cause could not be determined."}, nil},
		{"probe 200 without the scopes header (A-5)", false, &testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation,
			Status: 200, Detail: text.Sanitize("missing X-OAuth-Scopes")}}, []string{"; cause could not be determined."},
			[]string{"insufficient permission"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, gw := connectedAs(listLogin, "repo")
			gw.Listings = listPages(150, 50, 50, 50)
			gw.Listings[1] = testfakes.ListingReply{Err: forbidden(tc.sso)}
			if tc.probe != nil {
				gw.Users = append(gw.Users, *tc.probe)
			}
			r := list(t, store, gw)
			r.assertListFailure(t, tc.want...)
			for _, a := range tc.absent {
				if strings.Contains(r.stderr, a) {
					t.Errorf("stderr contains %q:\n%s", a, r.stderr)
				}
			}
			wantUsers := 1 // the guard
			if tc.probe != nil {
				wantUsers = 2 // exactly one probe, never repeated
			}
			if n := gw.CallCount(testfakes.MethodGetUser); n != wantUsers {
				t.Fatalf("GET /user requests = %d, want %d", n, wantUsers)
			}
			if n := gw.CallCount(testfakes.MethodListOwned); n != 2 {
				t.Fatalf("listing requests = %d, want 2", n)
			}
			if strings.Contains(r.stderr, "repo-0001") {
				t.Fatal("a page-1 repository name was shown")
			}
		})
	}
}

func TestListNegativeRateLimitCaseSucceeds(t *testing.T) { // AC-13 negative case: a 2xx without error is never a rate limit
	// The adapter decides this (slice 1); end to end, a normal page that
	// spent the last point is just a page.
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = listPages(51, 50, 1)
	r := list(t, store, gw)
	r.assertSuccess(t)
	if lines, _ := entries(t, r.stdout); len(lines) != 51 {
		t.Fatalf("entries = %d", len(lines))
	}
}

// --- Help and usage ---

func TestListHelpAndUsage(t *testing.T) { // P-1, D-048: no flags, no arguments; usage errors exit 2
	for _, args := range [][]string{{"list", "-h"}, {"list", "--help"}, {"help", "list"}} {
		code, stdout, stderr := runCLI(t, defaultCommands(testDeps()), args...)
		if code != ExitSuccess || stderr != "" {
			t.Fatalf("%q: exit %d, stderr %q", args, code, stderr)
		}
		mustContain(t, stdout, "repops list", "every repository you own", `"repo"`, "incomplete", "local time")
	}
	_, top, _ := runCLI(t, defaultCommands(testDeps()), "help")
	mustContain(t, top, "list ", "List the repositories you own on GitHub")
	for _, args := range [][]string{{"list", "extra"}, {"list", "--json"}, {"list", "-filter", "x"}} {
		code, stdout, stderr := runCLI(t, defaultCommands(testDeps()), args...)
		if code != ExitUsage || stdout != "" {
			t.Fatalf("%q: exit %d, stdout %q", args, code, stdout)
		}
		mustContain(t, stderr, "repops list: ", "Usage:\n  repops list")
	}
}

func TestListMessageCatalogue(t *testing.T) { // AC-28 (review aid): English, what failed and what to do
	for _, err := range []error{
		&ports.NetworkError{Step: ports.StepListing},
		&ports.RateLimitError{Step: ports.StepListing},
		&ports.UnexpectedError{Step: ports.StepListing, Status: 500},
		ports.ErrRejected,
		errUnknownForTest,
	} {
		lines := listFailure(err)
		if len(lines) != 3 || lines[1] != msgNoListWanted {
			t.Fatalf("%v: lines %q", err, lines)
		}
		if !strings.Contains(lines[2], "again") {
			t.Fatalf("%v: what to do %q does not say to try again", err, lines[2])
		}
	}
	got := listFailure(errUnknownForTest)
	if strings.Contains(strings.Join(got, " "), errUnknownForTest.Error()) {
		t.Fatal("an unknown error's text must not be shown")
	}
	if got[0] != "unexpected response from GitHub during the repository listing." { // plan §6: unknown → unexpected
		t.Fatalf("unknown error reason = %q", got[0])
	}
}

var errUnknownForTest = errorString("raw internal detail " + sentinelAccess)
