# UC-02 Implementation Plan: List Owned Repositories

- **Status: Approved (D-048), 2026-12-07.** Decisions D-1..D-11 (§10) approved as recommended; assumptions A-1..A-7 confirmed by PO/QA (A-2 implemented as written, without the optional refinement). QA-L19 and QA-L20 carried as test requirements. Slice 1 implemented (pending review); M-1 results in [uc-02-m1-results.md](uc-02-m1-results.md).
- **Issue:** [#10](https://github.com/LorenaMuralha23/repops/issues/10) · **Spec:** [uc-02-list-owned-repositories.md](../../specs/uc-02-list-owned-repositories.md) (Approved, D-047; S-1..S-15 approved, S-11 conditional on P-2)
- **Constraints:** [ADR-0002](../adr/0002-architecture-style.md), [ADR-0005](../adr/0005-github-api-access.md) (items 2, 3, 4, 4a, 6, 7, 8), [ADR-0008](../adr/0008-exit-status-codes.md), D-023, D-033, D-038(2), D-040, D-041, D-043, D-046, D-047; UC-01 code (delivered in #9)
- **Author:** DEV · **Date:** 2026-12-07
- **Evidence base:** GitHub's official docs (linked in §4 and §12), read on 2026-12-07; source review of the RepOps code on `feat/10-list-repositories` (at `e5010a2`) and of the Go 1.27.4 standard library. **No live GitHub call was made** for this plan. Statements marked *Hypothesis* are not documented by GitHub and are not relied on for safety.

## 1. Objective and Scope

**Implements** all 38 UC-02 ACs (AC-01..AC-38). AC-30 is live: it is prepared here (§8) but run only after the owner approves the run.

- `repops list` (P-1): guard → `repo` check (S-2) → all pages of the owned-repository GraphQL query → pagination checks (S-11..S-13) → owner check (S-5) → README indicator (S-6) → sorted, sanitized, one-line entries + total (S-7..S-9), or "no repositories found", or an error and no list (FR-40).
- Listing failure classification (§4.5, S-3, S-4), including the ADR-0005 item 4a `GET /user` probe for a non-rate-limit 403.
- End-to-end re-verification of FR-03, FR-32, FR-33 through the CLI dispatcher (D-040, AC-18..AC-24).
- Interrupt during guard or listing → exit `1` (D-046), request aborted at once (S-10).

**Does not implement:** selection, filter, cancel (UC-03, #11); visibility change, deletion, revalidation (UC-04..UC-06); machine-readable output (out of MVP, D-019); progress indicator (spec §10); any write request; any new dependency; CI.

## 2. Packages and Files

All stdlib. **No new dependency.** Reuse is listed per file; nothing in UC-01 is duplicated.

```
internal/core/model/repo.go          NEW  RepoSnapshot (ADR-0002 item 1): ID, Name, Owner, Visibility,
                                          Description, PushedAt, IsFork, IsArchived, HasReadme (raw strings)
internal/core/ports/github.go        EDIT GitHubGateway gains ListOwnedRepositories; RepoPage, RepoEntry,
                                          TreeEntry/EntryKind, ForbiddenError, StepListing
internal/core/listing/listing.go     NEW  ListOwned use case: page loop, pagination checks, S-5 drop, sort
internal/core/listing/readme.go      NEW  hasReadme(entries) per spec §3 + S-6
internal/core/listing/errors.go      NEW  AnomalyError (pagination / duplicate / bound / all dropped)
internal/core/auth/probe.go          NEW  ProbeForbidden: ADR-0005 item 4a row 4 (reused later by UC-04..UC-06)
internal/core/auth/permission.go     EDIT Operation gains OpList (needs "repo", S-2)
internal/core/auth/connect.go        EDIT AccessRestrictedError gains Undetermined bool; ErrPermissionRemoved
internal/core/text/safetext.go       EDIT IsBlank(raw) (S-7 raw emptiness test), SafeText.TrimSpace()
internal/adapters/github/graphql.go  NEW  POST /graphql transport helper, GraphQL error body parsing
internal/adapters/github/listing.go  NEW  constant query, variables, DTO → ports.RepoPage, classification
internal/adapters/github/client.go   EDIT allowlist + POST api.github.com/graphql; listing body cap
internal/adapters/github/classify.go EDIT rate-limit helper extended for GraphQL error entries (rows 1–2)
internal/testfakes/gateway.go        EDIT scripted ListOwnedRepositories (records access token + cursor)
internal/testfakes/gateway_contract.go EDIT listing contract scenarios (QA-A09)
internal/cli/list.go                 NEW  runList, failure → message mapping, interrupt handling
internal/cli/list_render.go          NEW  entry line, layout rule, total, time zone formatting
internal/cli/commands.go             EDIT "list" command + help text
internal/cli/cli.go                  EDIT Deps.Location (*time.Location; nil → time.Local)
cmd/repops/main.go                   EDIT none expected (nil Location → time.Local); comment only
README.md                            EDIT one line: "repops list"
```

**Deviation to approve (D-4):** `internal/core/listing` is not in ADR-0002's package list. Listing is a business rule (completeness, pagination safety, BR-01 defense, README definition) reused by UC-03, so it belongs in `core`, not `cli` or `adapters`. Same treatment as `core/auth` in D-041: a one-line amendment to ADR-0002 item 1. `core/model` is already in ADR-0002; `RepoSnapshot` gains `Description` (FR-06) and keeps `Name` + `Owner` instead of `fullName` (S-5 needs the owner login on its own).

**Layering.** `cli/list.go` → `auth.Guard` (via the existing `requireConnection`) → `checkPermission(s, auth.OpList)` → `listing.ListOwned(ctx, gw, session)` → render. `core/listing` imports `ports`, `model`, `auth` (probe, session); never an adapter or `cli` (ADR-0002 item 2).

## 3. CLI Proposal (P-1) — for owner decision

| Option | Pros | Cons |
|---|---|---|
| **`repops list`** (recommended) | Flat verb, consistent with `login`/`logout` (D-041); the existing dispatcher handles it with no change; short | Generic word; if RepOps ever lists other things (e.g. orgs, out of scope by BR-01) it would need a rename |
| `repops repos` | Names the object | Noun among verbs; unclear whether it lists or manages |
| `repops repo list` | `gh`-style nesting | Needs a nested dispatcher for one subcommand; more help surface; no current need (D-010) |

**Invocation and exits**

| Invocation | Behavior | Exit |
|---|---|---|
| `repops list` | Spec §4 | `0` list shown or "no repositories found"; `1` every failure, interrupt, crash |
| `repops list -h`, `repops help list` | Help on stdout | `0` |
| `repops list <anything>`, `repops list --unknown` | Short error + `list` usage on stderr (existing dispatcher) | `2` |

No flags in UC-02 (no filter, D-018; no JSON, D-019).

**Streams.** Entries, the blank line, the total and "no repositories found" go to **stdout**. Guard and listing failures go to **stderr** with the `repops list:` prefix (same as UC-01's `printFailure`). On failure **nothing** is written to stdout.

**Layout rule (AC-10, NFR-08).** One entry = one line of stdout. Output on success:

```
<entry line 1>
...
<entry line N>
<empty line>
N repositories
```

Rule for tests: *the entries are the stdout lines before the first empty line; the last line is the total.* Every GitHub string is `text.SafeText`, which by construction has no CR, LF, U+0085, U+2028, U+2029 or other control/format rune, so no GitHub data can add a line. Terminal wrapping is not a line in the stream.

**Entry line.** Fields in fixed order, aligned in columns with stdlib `text/tabwriter` (safe: sanitized text holds no raw TAB), description last because its width varies:

```
Alpha    private  fork: no   archived: no   README: yes  pushed 2026-02-28  A sample project
alpha-2  public   fork: yes  archived: yes  README: no   never pushed       no description
```

- Name: sanitized, never truncated. Visibility: `PUBLIC` → `public`, `PRIVATE` → `private`, any other value → GitHub's value, sanitized (spec §4.2).
- `fork:`, `archived:`, `README:` always with `yes`/`no` (S-7).
- `pushed YYYY-MM-DD` in the local zone, or `never pushed` (S-7).
- Description: `no description` if `text.IsBlank(raw)`; otherwise `text.Sanitize(raw).TrimSpace()`, never truncated (S-7).
- Total: `1 repository` / `N repositories` (S-9). Empty account: only `no repositories found` (no blank line, no total).
- Alignment counts runes; wide (CJK) characters may misalign columns. Cosmetic only; the layout rule does not depend on alignment.

**Help text (draft).**

```
Usage:
  repops list

List every repository you own on GitHub: public and private, forks and
archived ones included. Repositories of organizations, and repositories
where you are only a collaborator, are not listed.

RepOps reads every page from GitHub before showing anything. If any page
cannot be read, it shows an error and no list, because the list would be
incomplete. Nothing is changed on GitHub.

Each repository is one line: name, visibility, fork, archived, README at
the root of the default branch, date of the last push (in your local time
zone) and description. The total follows after an empty line.

Needs a connection with the "repo" permission (run "repops login").
```

Top-level summary: `list     List the repositories you own on GitHub`.

## 4. GitHub Answers (P-2..P-6)

### P-2 — Stable order, owner filter, README source

**Order (decides S-11).** GitHub documents `orderBy: RepositoryOrder {field: RepositoryOrderField!, direction: OrderDirection!}` on `User.repositories`, with `RepositoryOrderField` = `CREATED_AT`, `NAME`, `PUSHED_AT`, `STARGAZERS`, `UPDATED_AT` ([Repositories reference](https://docs.github.com/en/graphql/reference/repos), [Users reference](https://docs.github.com/en/graphql/reference/users)). `createdAt` is `DateTime!`, "the date and time when the object was created", so it is an **immutable key**. **Answer: yes — `orderBy: {field: CREATED_AT, direction: ASC}` exists. S-11 can be applied as written; AC-34 becomes mandatory.**

Residual points, **not documented by GitHub** (stated so the owner can accept them knowingly):

- **Tie-break.** `createdAt` has one-second resolution; GitHub does not document how equal timestamps are ordered. *Hypothesis:* GitHub's cursors are keyset cursors that include the row id (their opaque format suggests it), which would make the order total. RepOps does not rely on this.
- **Cursor semantics.** GitHub documents cursors as opaque. If a cursor were an offset, a repository **deleted** during listing could shift the next page by one, so one repository could be missed. A duplicate caused by such a shift is caught (S-12, fail-closed); a miss is not detectable (the spec already treats deletions during listing as a snapshot limitation, §8/§10).
- **Default order without `orderBy`:** not documented, which is one more reason to send it explicitly.

Recommendation (D-3): apply S-11 with `CREATED_AT ASC`; the PO records the two residual points as a Known limitation (both need a concurrent create/delete in the same second or during the listing; the listing is a snapshot anyway, BR-17 revalidates later).

**Owned repositories only (FR-07).** `User.repositories` is "a list of repositories that the user owns"; its `ownerAffiliations` argument defaults to `[OWNER, COLLABORATOR]`, so it **must** be set explicitly to `[OWNER]` ("OWNER will include only repositories that the organization or user being viewed owns"). `isFork`, `isArchived`, `isLocked`, `privacy`, `visibility` are filters "if non-null"; **all are left unset**, so forks, archived, public and private repositories are all returned (FR-05). `affiliations` (the *viewer's* affiliation) is also left unset: for `viewer` it is redundant with `ownerAffiliations: [OWNER]`, and S-5 drops any foreign owner anyway. Source: [Users reference](https://docs.github.com/en/graphql/reference/users).

**README source (S-6).** The root tree of the default branch, through `defaultBranchRef { target { ... on Commit { tree { entries { name type } } } } }`. `defaultBranchRef` is `null` for an empty repository → README absent (FR-06). `TreeEntry.type` is `blob` / `tree` / `commit` ([Git reference](https://docs.github.com/en/graphql/reference/git); REST [trees](https://docs.github.com/en/rest/git/trees?apiVersion=2022-11-28) documents the same modes: `100644` file, `100755` executable, `120000` symlink — all `blob`; `040000` `tree`; `160000` submodule `commit`). So S-6's "file" = `type == "blob"`; `mode` is not needed. Alternative `object(expression: "HEAD:")` returns the same tree; `defaultBranchRef` is preferred because it names the default branch explicitly instead of relying on rev-parse semantics of `HEAD`.

**Large roots.** `Tree.entries` is a plain list (no arguments, no pagination, no documented truncation) ([Git reference](https://docs.github.com/en/graphql/reference/git)). GitHub's [repository limits](https://docs.github.com/en/repositories/creating-and-managing-repositories/repository-limits) recommend at most **3,000 entries per directory** (not a hard cap). REST trees truncate only for `recursive` requests (100,000 entries / 7 MB). Whether GraphQL returns *all* entries of a very large root is **not documented** → measurement M-1 (§8.2). Consequences handled by design: GitHub's 10 s processing limit returns 502/504 → row 5 "unexpected response"; a resource-limit error with partial data → row 7; a body over the listing cap → "unexpected response". No fallback, never re-sent (spec §10, S-4).

**Page size and cost.** `first` must be 1–100; cost = (requests per connection, assuming `first` is reached) / 100, minimum 1 ([GraphQL limits](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api)). `Tree.entries` is a list, not a connection, so it adds no points: **1 point per page of 100**, matching the 2026-12-05 measurement ([proposal §4](../mvp-architecture-proposal.md)). Page size **100** (the ACs assume it: AC-01, AC-33). 5,000 points/hour → about 500,000 repositories per hour; rate limit is not a practical constraint.

**Amended by D-049 (2026-12-07):** the page size is **50**, not 100. M-1 timed a 100-repository page with root entries at 5.2–8.7 s against GitHub's 10 s limit (QA-V34); M-2 timed 50-repository pages at 3.3–4.5 s against 7.8 s for 100 in the same run ([M-2](uc-02-m1-results.md#m-2-page-size-50-d-049)). Cost stays 1 point per page (⌈N/50⌉ points per listing). Consequences: `ports.ListPageSize = 50`; the S-13 bound is total + 50; A-7's "more nodes than `first`" means more than 50; the PO amends AC-01, AC-32, AC-33 and A-7's AC-12 example (101 → 51 entries).

**Body size.** The current adapter refuses bodies over 1 MiB. A page of 100 repositories whose roots have ~3,000 entries each is roughly 100 × 3,000 × ~40 bytes ≈ 12 MB. Proposal (D-6): a separate cap of **32 MiB** for listing responses only (auth endpoints keep 1 MiB); over the cap → "unexpected response from GitHub", detail "response body too large". Only `name` and `type` are requested per entry to keep pages small.

**Description length (AC-03).** GitHub's docs do not state a maximum. A secondary source reports **350 characters** in the web form ([slategit](https://slategit.com/blog/github-repo-description-character-limit-what-fits)); the API may accept other lengths. Since nothing is truncated, the renderer does not depend on the value. Proposal (D-9): AC-03 tests 350 characters **and** a 2,000-character description; names use GitHub's 100-character maximum as the spec says.

### P-3 — Rate-limit signals for §4.5 rows 1–2

Source: [GraphQL rate limits](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api), [REST rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api).

| Signal | Documented behavior | Used for |
|---|---|---|
| `x-ratelimit-remaining`, `x-ratelimit-reset` (UTC epoch s), `x-ratelimit-limit`, `x-ratelimit-used`, `x-ratelimit-resource: graphql` | Sent on responses | Row 1 (only `remaining` and `reset` read) |
| Primary limit exceeded | GraphQL: status **still 200**, "an error message", `x-ratelimit-remaining: 0`. Error `type` **not documented** in GitHub's reference ([github/docs#11071](https://github.com/github/docs/issues/11071) reports `"type": "RATE_LIMITED"`) | Row 1: GraphQL error entry with `type == "RATE_LIMITED"` at any status (A-2) |
| Secondary limit | Status **200 or 403**, error message saying a secondary limit was exceeded, optional `retry-after` (s) | Row 2: message contains "secondary rate limit" (or GitHub's older "abuse detection"), in the top-level `message` or any `errors[].message`; existing helper `rateLimit` already matches both texts |
| 429 | Rate limit (REST docs) | Row 2: any 429 |
| Timeout | 502/504, "We couldn't respond to your request in time" | Row 5 |
| Resource limits | "terminate the request and return partial results" + an error | Row 7 |

Precedence implemented exactly as spec §4.5: a 2xx **without** an error entry is never a rate limit, whatever `x-ratelimit-remaining` says (AC-13 negative case). `x-ratelimit-remaining: 0` counts only on 403/429 (QA-L15), as the existing `classify.go` helper already does. Reset/retry values are only reported (D-020).

### P-4 — Local time zone

On Unix, Go's `time.Local` honors `TZ`; on Windows it does **not** (`src/time/zoneinfo_windows.go` `initLocal` reads the Windows time-zone API only; verified in the Go 1.27.4 source). So tests cannot rely on `TZ`. Proposal (D-8): `cli.Deps.Location *time.Location`; `nil` means `time.Local` (production), tests pass `time.FixedZone("UTC-3", -3*3600)` and `time.UTC` (AC-02). Not a port (ADR-0002 item 2 allows three); it is a plain value like `Deps.GOOS`.

### P-5 — Session reuse

The listing uses `auth.Session` from the guard: `Access` for every page, `Login` for S-5, `Scopes` for S-2. No second `GET /user` except the item 4a probe. If the guard refreshed, `Session.Access` is already the new token (AC-24).

### P-6 — Timeout and interrupt

Per-request timeout stays **30 s** (`http.Client.Timeout`, ADR-0005 item 7); GitHub's own 10 s processing limit answers 502/504 earlier. Every listing request runs on the run's signal context, so Ctrl+C aborts the in-flight request immediately (`net/http` closes the connection) and the adapter returns `ctx.Err()`; `ListOwned` checks `ctx.Err()` before each page, so nothing is sent after the interrupt (S-10). The refresh-write case is already handled by the guard (AC-35 of UC-01).

## 5. GraphQL Query and Adapter (S-15, ADR-0005)

**Request:** `POST https://api.github.com/graphql`, headers `Authorization: Bearer <token>` (only place the token appears), `Content-Type: application/json`, `User-Agent: repops`. Body: `{"query": listQuery, "variables": {"first": 50, "after": null | "<cursor>"}}`, built with `encoding/json` from a struct, never by string concatenation.

```go
// listQuery is constant (S-15, AC-38): no value is ever interpolated into it.
const listQuery = `query ListOwnedRepositories($first: Int!, $after: String) {
  viewer {
    repositories(first: $first, after: $after, ownerAffiliations: [OWNER],
                 orderBy: {field: CREATED_AT, direction: ASC}) {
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
```

`ownerAffiliations` and `orderBy` are enum literals of the constant text (they never vary); the runtime values (`first`, cursor) are variables only. Only a `query` operation is ever sent; a unit test asserts the constant starts with `query `, contains no `mutation`/`subscription`, and is byte-identical across pages (AC-34, AC-38).

**Port (sketch):**

```go
// ListOwnedRepositories sends one listing request: the page after cursor
// ("" for the first page). One request, never retried, no redirect.
ListOwnedRepositories(ctx context.Context, access Secret, after string) (RepoPage, error)

type RepoPage struct {
    TotalCount  int     // validated: present, numeric, >= 0
    HasNextPage bool
    EndCursor   string  // untrusted, never displayed; only sent back as a variable
    Repos       []RepoEntry
}
type RepoEntry struct {
    ID                   int64     // databaseId; required
    Name, Owner          string    // raw; required, non-empty
    Visibility           string    // raw enum value
    Description          string    // raw; "" when null
    PushedAt             time.Time // zero when null
    IsFork, IsArchived   bool
    HasDefaultBranch     bool
    RootEntries          []TreeEntry
}
type TreeEntry struct { Name string; Kind EntryKind } // EntryFile (blob), EntryDir (tree), EntrySubmodule (commit), EntryOther
type ForbiddenError struct { SSO bool; Detail text.SafeText } // non-rate-limit 403 (row 4); SSO = X-GitHub-SSO present
```

**Shape validation in the adapter (→ `*ports.UnexpectedError`, "malformed response body"):** not JSON; no `data.viewer.repositories`; `totalCount` missing, non-numeric or negative (S-13, AC-12); `pageInfo` missing; more than `first` nodes (A-7); a node that is `null` or lacks `databaseId`/`name`/`owner.login`; a cursor longer than 1,024 bytes; `defaultBranchRef` present but no readable tree (A-1). Root entry names are never put in an error text.

**Classification (first match wins; spec §4.5 rows ↔ code):**

| Spec row | Condition on the listing response | Adapter result | Core / CLI |
|---|---|---|---|
| 1 | 403/429 with `x-ratelimit-remaining: 0`; or any status with a GraphQL error `type == "RATE_LIMITED"` (A-2) | `*ports.RateLimitError{Step: StepListing, ResetAt}` | "rate limit reached" + reset (UTC RFC 3339) |
| 2 | Any 429; or 403/200 whose `message`/`errors[].message` contains the secondary-limit text; or 403 with `retry-after` (A-3) | `*ports.RateLimitError{Secondary: true, RetryAfter}` | "rate limit reached" + wait |
| 3 | 401 | `ports.ErrRejected` | "credential was rejected" + connect again |
| 4 | 403, none of the above | `*ports.ForbiddenError{SSO, Detail}` | `ListOwned` → `auth.ProbeForbidden` (§5.1) |
| 5 | 3xx (never followed), 5xx (incl. 502/504), malformed body (above), any other status (A-4), body over cap | `*ports.UnexpectedError{Step: StepListing}` | "unexpected response from GitHub" + sanitized detail |
| 6 | Transport failure or timeout | `*ports.NetworkError{Step: StepListing}` | "network error" |
| 7 | 200 with any other GraphQL error entry, even with data | `*ports.UnexpectedError`, detail = GitHub's messages (redacted via `safeDetail`, bounded to 300 runes, sanitized) | "unexpected response from GitHub" + message |
| — | interrupted | `ctx.Err()` unwrapped | `ListOwned` returns `auth.ErrInterrupted` → exit `1` (D-046) |

Reused unchanged: `send` (one request, body cap, transport errors), `classifyCommon` ordering (redirect → rate limit → 5xx), `rateLimit` (extended to also inspect GraphQL `errors[]` and top-level `message`), `safeDetail` (secret redaction + sanitization), `CheckRedirect` → `ErrUseLastResponse`, allowlist (adds exactly `POST api.github.com/graphql`, no query string).

### 5.1 Item 4a probe for a listing 403 (D-038(2))

`auth.ProbeForbidden(ctx, gw, access, required []string, forbidden *ports.ForbiddenError) error`, in `core/auth` because it is a permission rule reused by UC-04..UC-06:

| Step | Result |
|---|---|
| `forbidden.SSO` | `&AccessRestrictedError{Detail: "single sign-on authorization required"}`; **no probe** |
| Probe `GetUser` (existing method; one request, never retried) → `ErrRejected` | `ports.ErrRejected` |
| → `*RateLimitError` | returned as is |
| → `*UnexpectedError` with status 403 | `&AccessRestrictedError{Detail: probe's message}` (same mapping as existing `validationError`) |
| → 200 lacking a `required` scope (`repo`) | `ErrPermissionRemoved` ("insufficient permission", detail "a required permission was removed") |
| → 200 with `repo`; or network, timeout, 5xx, malformed, redirect, missing scopes header (A-5) | `&AccessRestrictedError{Detail: listing 403's message, Undetermined: true}` → "; cause could not be determined" |
| interrupt during the probe | `ErrInterrupted` |

## 6. Core Listing Use Case (`core/listing`)

```go
// ListOwned returns the complete, sorted, owner-checked list, or an error and no list.
func ListOwned(ctx context.Context, gw ports.GitHubGateway, s auth.Session) ([]model.RepoSnapshot, error)
```

Loop (serial, one request at a time, D-033):

1. `ctx.Err()` → `auth.ErrInterrupted` (checked before every page).
2. `page, err := gw.ListOwnedRepositories(ctx, s.Access, cursor)`; on `*ports.ForbiddenError` → `auth.ProbeForbidden`; any other error → returned as is (`ctx` done → `ErrInterrupted`). Nothing is retried.
3. First page: `total = page.TotalCount`, `bound = total + PageSize` (S-13; total used for nothing else, D-046).
4. Duplicate `ID` (within or across pages) → `AnomalyError{Duplicate}` (S-12).
5. `received += len(page.Repos)`; `received > bound` → `AnomalyError{Bound}` (S-13; counted before the S-5 drop).
6. `page.HasNextPage`: empty page → `AnomalyError{EmptyPage}`; `EndCursor == ""` → `AnomalyError{NoCursor}`; cursor already seen on any earlier page → `AnomalyError{RepeatedCursor}` (S-4; a set, so cycles are caught too). Else continue with the new cursor.
7. `!HasNextPage` → complete. A short non-last page is accepted (AC-32).

After completion: drop entries whose `Owner` differs from `s.Login` under ASCII case folding (S-5); if `received > 0` and all are dropped → `AnomalyError{AllForeign}`. Compute `HasReadme` (S-6). Sort by ASCII-case-folded name ascending; tie-break raw name, then ID (A-6; ties cannot happen on GitHub, where names are unique per owner case-insensitively). Return. The root entries are discarded after the README check (never displayed).

`hasReadme(entries)`: true iff some entry has `Kind == EntryFile` and its name, ASCII-lowercased, is `readme` or starts with `readme.` and has at least one character after that first dot. `README.md.bak` → present; `README.` → absent; `README-old.md` → absent; dirs/submodules → absent; `HasDefaultBranch == false` → absent (AC-04, AC-05).

Errors returned by `ListOwned` (closed set; `cli` maps them exhaustively, unknown → "unexpected response"): `auth.ErrInterrupted`, `ports.ErrRejected`, `*ports.RateLimitError`, `*ports.NetworkError`, `*ports.UnexpectedError`, `*auth.AccessRestrictedError`, `auth.ErrPermissionRemoved`, `*listing.AnomalyError`.

## 7. CLI Integration, Guard and Messages (S-2, D-040)

```
runList(ctx, deps, stdout, stderr):
  s, err := requireConnection(ctx, deps, "list", stderr)   // existing; prints guard message
  if err != nil → ExitFailure                               // incl. ErrInterrupted (D-046)
  if _, ok := checkPermission(s, auth.OpList, "list", stderr); !ok → ExitFailure   // S-2, existing msgLacksRepo
  repos, err := listing.ListOwned(ctx, deps.Gateway, s)
  if err != nil → printFailure(listFailure(err)); ExitFailure
  render(stdout, repos, location) → ExitSuccess
```

- **Guard** (AC-18..AC-21, AC-24): unchanged UC-01 code; no listing request can happen before it returns a session. `delete_repo` is never checked for listing, so no upgrade text and no device flow (AC-22).
- **Interrupt:** guard → existing `msgGuardInterrupted`; listing → "Interrupted; no repository was read completely, so no list is shown." Both exit `1` (D-046).
- **Crash:** the existing `run` recover prints `crashMessage`, exit `1`; since nothing is printed before the listing completes, no entry can leak on a panic (AC-36).
- **Listing failure messages** (catalogue in `list.go`, reviewed for AC-28). Each failure prints: line 1 = reason (+ sanitized detail), line 2 = "No list is shown because it would be incomplete.", line 3 = what to do:

| Error | Line 1 (intent) | Line 3 |
|---|---|---|
| `RateLimitError` | "rate limit reached on GitHub; resets at <RFC 3339 UTC>" / "; retry after <n>s" / no time | "Try again after the limit resets." |
| `ErrRejected` | "GitHub rejected the stored credential." | `msgConnectAgain` |
| `AccessRestrictedError` | "access restricted by GitHub: <detail>" (+ "; cause could not be determined") | `msgCheckAccess` |
| `ErrPermissionRemoved` | "insufficient permission: a required permission was removed." | `msgConnectAgain` |
| `UnexpectedError`, `AnomalyError` | "unexpected response from GitHub: <detail>" | "Try again later." |
| `NetworkError` | "network error while listing repositories" (+ " (timed out)") | `msgCheckNetwork` |

## 8. Test Strategy

Stdlib `testing` only; `testing/synctest` for time (D-041). Fakes at the ports only.

- **Core unit** (`core/listing`, `core/auth/probe`, `core/text`): page loop, every pagination check, bound arithmetic, S-5, README matching table, sort, probe table, `IsBlank`/`TrimSpace`.
- **Adapter** (`adapters/github`, `httptest` stub): request shape (method, path, no query string, token only in `Authorization`, body JSON with variables, constant query, identical `orderBy`/`ownerAffiliations` on every page), each classification row incl. 200 + `RATE_LIMITED`, 200/403 secondary, bare 429, SSO header, 307 with a `Location` the stub would count, 500/502/504, malformed shapes, body cap, network error, timeout; never answers + cancel → returns in < 1 s real time.
- **Contract suite** (QA-A09): listing scenarios staged on both the fake and the stub, checking the same typed result.
- **CLI end-to-end** (`cli/list_test.go`, `cli/list_guard_test.go`): `cli.Run(ctx, []string{"list"}, ...)` with the fake store and gateway — the D-040 requirement that tests enter through the dispatcher.
- **Sentinels** (AC-26): random access/refresh tokens and a cursor sentinel; assert absence in stdout, stderr, errors, recorded URLs and temp files; token only in the recorded `Authorization`.
- **Static per slice:** `gofmt -l .` (empty), `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/repops`.

### 8.1 AC → test traceability

C = CLI end-to-end with fakes; U = core unit; A = adapter (stub); K = contract suite; R = review; L = live.

| ACs | Level / location | Slice |
|---|---|---|
| 01, 32 | U (`listing_test.go`, page size 50 per D-049: 50, 51, 150 = 3×50, 30+50+50+20) + C (entry count, call count, cursor recorded) | 2, 3 |
| 02 | C (fixed `Location` UTC−03:00 / UTC) + render unit | 3 |
| 03, 37 | C + U (`text.IsBlank`, `TrimSpace`; 350 and 2,000-char description, 100-char name) | 2, 3 |
| 04, 05 | U (`readme_test.go` table) + A (blob/tree/commit mapping, `defaultBranchRef: null`) + C (one case each end-to-end) | 1–3 |
| 06 | A (query has `ownerAffiliations: [OWNER]` on every request) + U/C (S-5 drop, total excludes it) | 1–3 |
| 07, 08, 09 | U (sort) + C (output order, total, empty account, exit `0`) | 2, 3 |
| 10 | C (layout rule count = fixture count; no raw control rune in stdout) + U (`safetext_test.go`) | 3 |
| 11 | C (fake records only `GetUser`/`RefreshToken`/`ListOwnedRepositories`; store unchanged unless refreshed) + R (port has no write method) | 3 |
| 12 | A (500/502/504/malformed/total missing/negative/non-numeric/timeout) + C (page 1 and page 2 failures, no page-1 name in output, no request after the failure) | 1, 3 |
| 13 | A (row 1/2 classification incl. 200 `RATE_LIMITED`, bare 429, negative 200 with `remaining: 0`) + C (messages, exit) | 1, 3 |
| 14, 16 | A (401; 307 not followed, no request to `Location`) + C | 1, 3 |
| 15 | A (SSO header, sanitized message) + U (`probe_test.go`, every probe outcome, exactly one probe) + C | 1–3 |
| 17 | A (data + error entry) + U (no cursor, repeated cursor, empty page announcing more) + C | 1–3 |
| 31, 33, 35 | U + C | 2, 3 |
| 34, 38 | A (byte-identical constant query, variables only, no `mutation`) + R | 1 |
| 18–24 | C (`list_guard_test.go`, through the dispatcher; zero listing requests on every guard failure; logout then list; `repo` only → no device code; refresh → new token on every page) | 3 |
| 25 | C (synctest: interrupt during `GetUser`, between refresh and write, page 2 pending → no further request, exit `1`, ends < 1 s of fake time after the cancel) + A (real-time abort) | 1, 3 |
| 26 | C (all flows + panic) + A (URL/query/header) | 1, 3 |
| 27 | A (allowlist: only the four endpoints) + C | 1, 3 |
| 28 | R (`list.go` catalogue) | 3 |
| 29 | Windows locally (D-025); macOS/Linux pending CI | all |
| 36 | C (fake panics on page 2) | 3 |
| 30 | L (§8.2), owner-run or owner-approved, after slice 3 | after 3 |

### 8.2 Live procedures (prepared, not run)

**M-1 — large-root measurement (P-2, QA-L04), before slice 1 is merged; read-only; needs owner approval.** Run with `gh api graphql` (development credentials, read-only queries on **public** repositories only; no RepOps token involved), about 5 points in total:

1. `repository(owner, name) { object(expression: "HEAD:<dir>") { ... on Tree { entries { name type } } } }` on a public directory with several thousand entries (candidate: `DefinitelyTyped/DefinitelyTyped`, `HEAD:types`), plus `rateLimit { cost remaining }`.
2. Record: number of entries returned vs. the REST non-recursive tree count of the same SHA (`GET /repos/.../git/trees/<sha>`), response size, wall time, cost.
3. Same query with 10 aliases of that tree in one request (worst-case page approximation): size, time, whether a 502/504 or resource-limit error appears.

Outcome feeds D-6 (cap value) and the spec §10 limitation text. *Result:* M-1 led to D-049 (page size 50), confirmed by M-2 ([results](uc-02-m1-results.md)).

**AC-30 — read-only live check (machine account; owner approval before the run, D-046).**

> **Superseded (QA-V42, 2026-12-07):** the procedure below has defects (outputs written inside the repository, substring README check, no leak scan, possible reuse of another account's connection, informal comparison). Use the **corrected procedure in [`docs/qa/validation-uc-02-slice-3.md`](../../qa/validation-uc-02-slice-3.md)** (temporary folder outside the repository, forced logout/login with `repo` only, exact name comparison, field-based README check, `gh[opsur]_`/`github_pat_`/`Bearer` leak scan, evidence recorded as counts and pass/fail only).

Preconditions (owner): browser signed in **as the machine account** (verified, D-026); the account's Repositories tab shows its private repositories too (or it has none) — otherwise stop and tell the PO; two fixture repositories exist, one with a root README and one without (if missing, creating them is a separate write step with its own approval); the owner notes every repository **name** on the tab and the count.

Steps (PowerShell, repository root):

```powershell
go build ./cmd/repops
.\repops.exe login                         # only if not connected; authorize as the machine account, "repo" only
.\repops.exe list > list.txt 2> list-err.txt; $LASTEXITCODE        # expect 0
Get-Content list.txt | Where-Object { $_ -ne '' } | Select-Object -SkipLast 1 |
  ForEach-Object { ($_ -split '\s+')[0] } | Sort-Object               # names, compared with the noted set
Get-Content list.txt -Tail 1                                         # "N repositories" = noted count
Select-String -Path list.txt -Pattern '<fixture-with-readme>|<fixture-without-readme>'   # README: yes / no
.\repops.exe logout
.\repops.exe list; $LASTEXITCODE                                     # "not connected" + how to connect; expect 1
```

Then revoke the RepOps app on the machine account at https://github.com/settings/applications. No repository is changed. `list.txt` holds only repository names and descriptions of the machine account; it is deleted after the comparison and never committed.

## 9. Delivery Slicing

Each slice compiles, passes the static checks and tests, and is reviewable alone. Conventional Commits, `Refs #10` (last one `Closes #10`). One PR per slice in sequence, like D-041 (branch per slice, e.g. `feat/10-1-listing-adapter`).

| # | Slice | Contents | Approx. size |
|---|---|---|---|
| 1 | Listing adapter | `ports` listing types + method; `adapters/github` query, request, shape validation, classification rows 1–7, allowlist, body cap; fake gateway method; contract scenarios | ~400 prod + ~700 test lines |
| 2 | Listing core | `core/model`, `core/listing` (loop, S-11..S-13 checks, S-5, README, sort), `auth.ProbeForbidden`, `OpList`, `ErrPermissionRemoved`, `AccessRestrictedError.Undetermined`, `text.IsBlank`/`TrimSpace` | ~300 + ~600 |
| 3 | `repops list` | `cli/list.go`, renderer, help, `Deps.Location`, message catalogue, end-to-end ACs incl. AC-18..AC-25/26/36, README line | ~250 + ~900 |

M-1 before slice 1 merges; AC-30 after slice 3, each only with owner approval.

**Slice 1 as implemented (2026-12-07):** the GraphQL helper planned as `graphql.go` lives in `listing.go` (one request type only); the port types are in `internal/core/ports/listing.go`; `classify.go` was refactored into shared rate-limit helpers with UC-01 behavior unchanged. **M-1** ([results](uc-02-m1-results.md)) leaves D-6's 32 MiB cap and A-1 unchanged, but found that a page of 100 ordinary repositories with root entries took 5.2–8.7 s against GitHub's 10 s limit: the page size (fixed at 100 by AC-01/AC-33) is raised to the owner before slice 3.

**Slice 2 as implemented (2026-12-07, D-049):** `ports.ListPageSize` = 50 (adapter tests adjusted: `first: 50`, 51 nodes malformed). `internal/core/model` (`RepoSnapshot`), `internal/core/listing` (`ListOwned`, `AnomalyError` with kinds NoCursor, RepeatedCursor, EmptyPage, Duplicate, Bound, InvalidTotal, AllForeign; README matching; ASCII owner check; S-8 order), `auth.ProbeForbidden` + `ErrPermissionRemoved` + `AccessRestrictedError.Undetermined`, `auth.OpList`, `text.IsBlank` and `SafeText.TrimSpace`. QA-V29 (non-403/200 status with secondary-limit text is not a rate limit) and QA-V33 (null, empty and absent cursor → `""` → core `AnomalyNoCursor`) covered. The repeated-cursor check uses every cursor seen (cycles fail too).

**Slice 3 as implemented (2026-12-07):** `repops list` in `internal/cli/list.go`; the renderer planned as `list_render.go` lives in the same file (one small renderer, no other caller). `cli.Deps.Location` (nil → `time.Local`); `cmd/repops/main.go` unchanged. Message catalogue as §7, with two wording details: the reason line for any `*ports.UnexpectedError` (5xx included) reads "unexpected response from GitHub during the repository listing (HTTP n): detail", and the what-to-do line after a rejected credential or a removed permission is `Run "repops login" to connect again, then try again.` An unknown error is shown as "unexpected response from GitHub" without its text. Listing interrupt: "Interrupted before the listing was complete." End-to-end tests in `cli/list_test.go` and `cli/list_guard_test.go`; QA-V35 (AC-33 40+40+40+30) added to the core and CLI tests. AC-30 prepared (§8.2), not run.

## 10. Risks, Assumptions and Decisions

**Risks and trade-offs**

| Risk | Mitigation |
|---|---|
| GraphQL rate-limit error `type` is not in GitHub's reference | Match `RATE_LIMITED` plus the documented secondary text; a miss only changes the reason to "unexpected response" (still no list, exit `1`, never a retry) |
| Very large roots: incomplete `entries`, body size, GitHub 10 s timeout | M-1 measurement; 32 MiB listing cap; fail closed (no list), never re-sent; spec §10 limitation |
| `CREATED_AT` tie-break and cursor semantics undocumented | S-12 catches duplicates; misses need a concurrent delete during listing (snapshot limitation); recorded as Known limitation (D-3) |
| `databaseId` is nullable in the schema | Missing → malformed body (fail closed) |
| Cursor is untrusted | Variable only, length-capped, never displayed or logged |
| Column alignment with wide characters | Cosmetic; layout rule is line-based |
| Validated on Windows only | D-025; AC-29 on CI later |

**Assumptions to confirm (PO/QA)** — none adds a new user-visible message intent:

- **A-1** `defaultBranchRef` present but no readable root tree (target not a commit, or `entries` null) → "unexpected response from GitHub" (fail closed), not "README absent". The spec defines absent only for an empty repository.
- **A-2** A GraphQL error entry is a primary rate limit when its `type` is `RATE_LIMITED` (undocumented, observed by others).
- **A-3** A 403 carrying `retry-after` without other signals is a secondary rate limit (ADR-0005 item 4 lists `retry-after`; same helper as UC-01).
- **A-4** Statuses not listed in §4.5 (400, 404, 422, other 4xx) → row 5 "unexpected response from GitHub".
- **A-5** Probe answered with a redirect or a 200 without `X-OAuth-Scopes` → the "cause could not be determined" row.
- **A-6** Sort tie-break (cannot happen on GitHub): raw name, then ID.
- **A-7** A page with more nodes than `first`, or a cursor over 1,024 bytes → malformed body.

**Decisions needed from the owner** (DEV recommendation in bold)

| # | Decision | Recommendation |
|---|---|---|
| D-1 | Command name (P-1) | **`repops list`**, no flags, no arguments |
| D-2 | Output layout and streams (P-1) | **One line per entry, labeled yes/no fields, tabwriter columns, empty line + total; list on stdout, errors on stderr** |
| D-3 | S-11 outcome (P-2) | **S-11 applies with `orderBy: {field: CREATED_AT, direction: ASC}` (AC-34 mandatory); PO records the undocumented tie-break/cursor points as a Known limitation** |
| D-4 | New package `internal/core/listing` (ADR-0002 item 1 amendment) | **Approve** |
| D-5 | Port shape: one page per call, root entries returned to core; item 4a probe as `auth.ProbeForbidden` | **Approve** |
| D-6 | Page size 100 (fixed by ACs); listing body cap 32 MiB (auth keeps 1 MiB) | **Approve; revisit the cap after M-1** — *superseded in part by D-049: page size 50; the 32 MiB cap stays* |
| D-7 | M-1 read-only measurement with `gh api graphql` on public repositories (~5 points), by DEV | **Authorize** before slice 1 is merged |
| D-8 | Time zone: `cli.Deps.Location`, default `time.Local`; no `TZ` reliance | **Approve** |
| D-9 | AC-03 "maximum description length": official docs silent; test 350 and 2,000 characters | **Approve; PO/QA confirm the AC reading** |
| D-10 | Delivery: 3 slices, one PR each, in sequence (as D-041) | **Approve** |
| D-11 | Assumptions A-1..A-7 | **Route to PO/QA for confirmation before slice 1** |

## 11. What the Owner Is Not Asked

No new dependency, no CI, no billing, no write to any repository, no change to business rules or ACs. The ADR-0005 item 2 field list changes only cosmetically (`name` + `owner.login` instead of `nameWithOwner`; `defaultBranchRef` tree path named); no ADR decision changes.

## 12. References

- GitHub GraphQL: [Users (`User.repositories` arguments)](https://docs.github.com/en/graphql/reference/users) · [Repositories (`RepositoryOrderField`, `Repository` fields)](https://docs.github.com/en/graphql/reference/repos) · [Git (`Tree`, `TreeEntry`)](https://docs.github.com/en/graphql/reference/git) · [Rate limits and query limits](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api)
- GitHub REST: [Rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api) · [Git trees (modes, truncation)](https://docs.github.com/en/rest/git/trees?apiVersion=2022-11-28) · [Repository limits (directory width)](https://docs.github.com/en/repositories/creating-and-managing-repositories/repository-limits)
- Not official: [github/docs#11071 (`RATE_LIMITED` type)](https://github.com/github/docs/issues/11071) · [description length 350](https://slategit.com/blog/github-repo-description-character-limit-what-fits)
- RepOps: [UC-01 plan](uc-01-implementation-plan.md) (format and reused components) · [proposal §4 README cost](../mvp-architecture-proposal.md)
