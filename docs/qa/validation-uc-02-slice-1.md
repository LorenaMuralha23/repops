# QA Validation: UC-02 Slice 1 (GraphQL Listing Adapter)

> **Status:** QA validation, 2026-12-07. Issue [#10](https://github.com/LorenaMuralha23/repops/issues/10).
> **Under test:** the uncommitted working tree on branch `feat/10-list-repositories` (base `e5010a2`). New files: `internal/core/ports/listing{,_test}.go`, `internal/adapters/github/listing{,_test}.go` and `docs/architecture/plans/uc-02-m1-results.md`. Changed files: `internal/adapters/github/{client,classify}.go`, `internal/core/ports/github.go`, `internal/testfakes/{gateway,gateway_contract}.go`, and the tests `client_test.go`, `contract_test.go`, `leak_test.go` and `gateway_test.go`.
> **Checked against:** [UC-02 plan](../architecture/plans/uc-02-implementation-plan.md) §4, §5, §9 slice 1 and A-1..A-7; [spec](../specs/uc-02-list-owned-repositories.md) §3, §4.5 rows 1–7, S-3, S-4, S-11..S-15, AC-12/13/17/31..34/38; [D-038, D-047, D-048](../decisions.md); [ADR-0005](../architecture/adr/0005-github-api-access.md); [UC-02 spec review](spec-review-uc-02.md) QA-L15, QA-L19, QA-L20; the adapter conventions in the [UC-01 slice-3 report](validation-uc-01-slice-3.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64. All mutations and probes ran on a copy of the working tree in the session scratchpad. The repository was not modified: `diff -r -q --exclude=.git` against the copy shows no difference, and `git status` is unchanged. No request reached GitHub, because every test uses local `httptest` servers.

## Verdict

**Approved (slice 1).** Every requested check passes:

- No dependency was added.
- The query is constant, is a read-only `query` operation, and has the required `ownerAffiliations: [OWNER]` and `orderBy: {field: CREATED_AT, direction: ASC}`. The cursor and the page size travel only as variables. A cursor-injection probe confirms this.
- The classification matches spec §4.5 rows 1–7 and A-1..A-5 and A-7. QA-L15 holds: a 200 without errors is never a rate limit. A-2 is implemented as written, without the refinement.
- QA-L19 (unreadable vs empty root) and QA-L20 (a) (listing body cap with an injected cap; auth endpoints keep 1 MiB) are covered by tests.
- The allowlist adds exactly `POST https://api.github.com/graphql`. Redirects are not followed.
- Sentinel leak tests cover the listing.
- The `classify.go` refactor is behavior-preserving: all UC-01 tests pass, and 8 of 8 mutations on the shared helpers are killed.
- The contract suite runs all 17 listing scenarios, plus the cancelled-context case, against both the fake and the adapter.

I applied 37 valid mutations (29 on the listing adapter and 8 on the shared `classify.go` helpers) and 36 were killed. Two further attempts did not compile, so I rewrote and re-ran them. The 1 survivor is a test gap with no behavior defect (QA-V29, Minor). I have no blocking finding.

The M-1 page-size timing risk is a decision for the owner. My opinion is in §8.

## Evidence

### 1. Build, checks, tests

```
$ go version                    -> go1.27.4 windows/amd64
$ go build ./...                -> ok
$ go vet ./...                  -> ok
$ GOOS=linux  go vet ./...      -> ok
$ GOOS=darwin go vet ./...      -> ok
$ gofmt -l .                    -> (no output)
$ go mod verify                 -> all modules verified
$ git diff --stat HEAD -- go.mod go.sum -> (no output: unchanged)
$ go list -deps ./... (non-std) -> repops packages, zalando/go-keyring, danieljoos/wincred, x/sys/windows (unchanged)
$ go test -count=1 ./...
  ?   .../cmd/repops                  [no test files]
  ok  .../internal/adapters/github    2.277s
  ok  .../internal/adapters/keychain  0.656s
  ok  .../internal/cli                0.600s
  ok  .../internal/core/auth          0.564s
  ok  .../internal/core/ports         0.604s
  ok  .../internal/core/text          0.520s
  ok  .../internal/testfakes          0.526s
$ go test -count=10 ./internal/adapters/github/ ./internal/testfakes/ ./internal/core/ports/
  ok  .../internal/adapters/github 8.636s · ok .../testfakes 0.408s · ok .../core/ports 0.545s
$ go test -cover -> adapters/github 97.4%, core/ports 94.4%, testfakes 81.0%
$ go test -race  -> not run: "-race requires cgo" (limitation, as in UC-01)
```

### 2. Query (S-15, AC-34, AC-38)

I reviewed `listQuery` in `listing.go`:

- It is a single `const` that starts with `query ListOwnedRepositories($first: Int!, $after: String)`.
- It contains no `mutation` or `subscription`.
- It has `ownerAffiliations: [OWNER]` and `orderBy: {field: CREATED_AT, direction: ASC}`.
- It sets no `isFork`, `isArchived`, `privacy` or `visibility` filter (FR-05) and no `affiliations`.

The request body is built with `json.Marshal` from a struct as `{"query": listQuery, "variables": {"first": 100, "after": null|cursor}}`. `TestListingRequestShape` asserts on both pages that:

- the request is `POST /graphql` with no query string;
- the token appears only in `Authorization`;
- the query text is byte-identical to the constant;
- the variables are exactly `first` and `after`;
- the cursor is not in the URL.

QA probe (temporary test, not committed): a cursor that contains `"},"query":"mutation {...}"`, a raw LF and U+2028. The result was `keys=2 queryConst=true after==evil:true mutationInQuery=false`, so the cursor cannot leave its variable.

These mutations were killed:

| Mutation | Killed by |
|---|---|
| `[OWNER, COLLABORATOR]` | `TestListQueryIsConstantReadOnlyAndOrdered` |
| `DESC` | `TestListQueryIsConstantReadOnlyAndOrdered` |
| `mutation` keyword | `TestListQueryIsConstantReadOnlyAndOrdered` |
| cursor appended to the query text | `TestListingRequestShape` |

### 3. Classification (§4.5, S-3, S-4, A-2..A-5, A-7)

`listingRateLimit` runs first. It applies:

- **Row 1:** a `RATE_LIMITED` type at any status, or `remaining: 0` only on 403/429.
- **Row 2:** any 429, a 403 or 200 with the secondary or abuse-detection message, or a 403 with `retry-after`.

Next come these checks:

| Response | Result |
|---|---|
| 3xx | "redirect not followed" |
| 401 | `ErrRejected` |
| 403 | `ForbiddenError{SSO}` |
| any other non-200 status | Unexpected (A-4) |
| decode error | malformed |
| any GraphQL error entry | row 7 |

After those checks, `parsePage` validates the shape. These cases have tests:

| Requirement | Test case (all pass) |
|---|---|
| QA-L15: 200 + data + no error + `remaining: 0` is a success | "200 data, no error, remaining 0 is not a rate limit (AC-13 negative)" |
| A-2 as written: an untyped 200 error with `remaining: 0` is **unexpected**, not a rate limit | "200 untyped error with remaining 0 stays unexpected (A-2 as written, no refinement)" |
| `RATE_LIMITED` at 200 (with and without headers) and at 403 with remaining > 0 | three cases, primary |
| 403 with only `retry-after` is secondary (A-3) | "403 only retry-after (A-3)" and contract `ScListRetryAfterOnly403` |
| Bare 429 is secondary | "bare 429 (AC-13)" and contract |
| Row 1 before row 2, and rate limit before SSO | "403 remaining 0 with a secondary message is primary", "403 with SSO and remaining 0 is a rate limit, not SSO" |
| 400/404/422/201 are unexpected (A-4) | four cases |
| 500/502 HTML/504 are unexpected | three cases |
| Data plus an error entry is row 7, with GitHub's message | "200 data plus an error entry (AC-17)" |
| 101 nodes, and a 1,025-byte cursor, are malformed; 100 nodes and a 1,024-byte cursor are accepted (A-7) | `TestListingMalformedPages`, `TestListingAcceptsBoundaryPages` |
| Missing, negative, string, fractional and out-of-range total is malformed (S-13) | five cases |
| Every node key absent, and null or empty required fields, are malformed (fail closed) | key loop and field cases |
| Every request is sent exactly once | every case asserts `requests == 1` |

QA probes (temporary test) on cases not in DEV's tests:

```
500 with secondary message          -> Unexpected(500)            (correct: row 2 is 403/200 only)
422 with secondary message          -> Unexpected(422)            (correct)
302 with RATE_LIMITED error         -> RateLimit(primary)         (row 1 "any status" precedes row 5; see QA-V32)
200 errors: [] + data               -> OK
200 "errors":"boom"                 -> Unexpected: malformed
200 RATE_LIMITED + valid data       -> RateLimit(primary)         (row 1 before row 7)
200 + 50 long error messages        -> Unexpected, detail bounded (346 bytes)
403 non-JSON body                   -> Forbidden (empty detail)
204 / 200 empty body / trailing junk-> Unexpected
description is a number             -> Unexpected: invalid repository entry
fractional-second pushedAt          -> OK
hasNextPage true + null cursor      -> OK, EndCursor "" (core S-4 check, slice 2; see QA-V33)
"DATA" upper-case key               -> OK (see QA-V31)
```

Mutations:

| Mutation | Result |
|---|---|
| M01 `remaining: 0` counted on any status | killed (AC-13 negative) |
| M02 `RATE_LIMITED` ignored | killed |
| M03 A-3 `retry-after` clause removed | killed |
| M04 429 not secondary | killed |
| M05 secondary message on any status | **survived** (QA-V29) |
| M08 101 nodes accepted | killed |
| M09 cursor bound `>=` | killed |
| M10 cursor bound removed | killed |
| M17 Forbidden checked before the rate limit | killed |
| M18 every 4xx treated as Forbidden | killed |
| M19 decode error checked before the rate limit (bare 429 with empty body) | killed |
| M22 row 7 ignored when data is present | killed |
| M24 SSO header ignored | killed |
| M25 negative total accepted | killed |
| M26 node-key presence check removed | killed |
| M27 `commit` mapped as a file | killed |
| M28 an unknown type mapped as a file | killed |

### 4. A-1 / QA-L19

- **Unreadable root:** `target: null`, `target: {}` (not a commit), `tree: null`, `entries: null` and `entries` absent all give "malformed response body: the root tree of a default branch could not be read". The error never quotes the repository name or `README`.
- **Empty root:** `entries: []` gives `HasDefaultBranch: true` with a non-nil empty `RootEntries`, which is readable and lets README be absent. Tests: `TestListingAcceptsBoundaryPages`, and the contract repository `empty-root`. `EqualRepoPage` tells a nil root from an empty one (`TestEqualRepoPageTellsNilRootFromEmptyRoot`).
- **Empty repository:** `defaultBranchRef: null` gives `HasDefaultBranch: false` with nil entries.

Mutations:

| Mutation | Result |
|---|---|
| M11 unreadable root returned as "no branch" | killed |
| M12 empty root treated as unreadable | killed |

### 5. Allowlist, body cap, redirects

- **Allowlist:** `TestProductionClientConfiguration` checks that the allowlist is exactly the four endpoints and that `listingCap == maxListingBody == 32 MiB` with `maxBody == 1 MiB`. `TestAllowlistRefusesEverythingElse` refuses all of these:
  - `GET /graphql`
  - `POST /graphql?query=x`
  - `/graphql/`
  - `github.com/graphql`
  - `http://`
  - `/api/graphql`
- **Mutation M16** adds `GET /graphql` to the allowlist. It was killed.
- **Body cap:**
  - Only `ListOwnedRepositories` calls `sendCapped(..., c.listingCap)`. All UC-01 calls go through `send`, which uses `maxBody`.
  - `TestListingBodyCap` covers QA-L20 (a). A body over an injected 4 KiB cap gives an UnexpectedError ("too large") with no data. A body of about 1.5 MB is accepted.
  - `TestOversizedBodyIsUnexpected` (UC-01, `GetUser`) still refuses anything over 1 MiB.
  - **Mutation M06** makes the auth endpoints use the listing cap. It was killed by `TestOversizedBodyIsUnexpected`.
  - **Mutation M07** makes the listing use the 1 MiB cap. It was killed.
- **Redirects:** `TestListingRedirectIsNotFollowed` sends 301/302/307/308 with an **allowlisted** `Location`. Exactly 1 request is sent each time. **Mutation M15** follows redirects. It was killed.

### 6. Secrets

`TestSecretsNeverLeak` now includes `list` (unprefixed token) and `list with prefixed token`. Each runs against every leak response, including the two new ones: a GraphQL error at 200 and GraphQL `errors[]` at 422. Each run checks:

- `%v`, `%+v` and `%#v` of the error and of the result;
- the request URL and query (raw, base64 and URL-encoded forms);
- that the error has no control characters.

`TestListingRequestShape` asserts that the sentinel is not in the body or the URL. Two mutations confirm that the redaction is load-bearing:

| Mutation | Killed by |
|---|---|
| M20 no redaction on the 403 detail | `list/forbidden`, `list with prefixed token/forbidden` |
| M21 no redaction on the row 7 detail | `list*/graphql error` |

**Leak-fixture change:** the hand-off mentions a DEV change to a leak-test fixture (an echo of a device-code sentinel). **No such change exists in the working tree.** `git diff HEAD -- internal/adapters/github/leak_test.go` is purely additive:

- two new responses: `graphql error` and `graphql 4xx errors`;
- two new calls: `list` and `list with prefixed token`.

The existing fixtures are unchanged since `400c030`. These include:

- `oauth error`, which echoes the sent secret;
- `error beside credentials` and `malformed with secrets`, which carry the device, access and refresh sentinels.

Nothing was weakened. If DEV reported a fixture change, it was reverted or misdescribed, so the orchestrator should reconcile DEV's report (QA-V30, Info).

### 7. UC-01 unchanged after the `classify.go` refactor

I reviewed the diff. `rateLimit` now uses `remainingZero`, `retryAfterHeader`, `isSecondaryMessage` and `newRateLimit`. The predicate is the same as before (status 403/429; a 403 needs `remaining: 0`, `retry-after` or a secondary message). The lower-casing and the abuse-detection text are kept, and the retry and reset parsing is identical.

All UC-01 tests pass unchanged: the cli, core/auth, adapter UC-01 tests and the 26 UC-01 contract scenarios. Mutations on the shared helpers:

| Mutation | Killed by |
|---|---|
| K1 "abuse detection" text removed | `TestUserClassification` (and listing) |
| K2 UC-01 `retry-after` ignored | `TestUserClassification/403_with_retry-after_only` |
| K3 UC-01 secondary message ignored | `TestPollClassification`, `TestUserClassification` |
| K4 status guard removed | `TestDeviceCodeClassification` |
| K5 primary and secondary swapped | `TestDeviceCodeClassification` |
| K6 RetryAfter dropped | UC-01 tests and contract |
| K7 any `remaining` value counted | `TestPollClassification` |
| K8 reset time dropped | UC-01 tests and contract |

### 8. Contract suite

```
$ go test -count=1 -v -run Contract ./internal/adapters/github/ ./internal/testfakes/
  TestAdapterGatewayContract/list:_*  17 PASS
  TestFakeGatewayContract/list:_*     17 PASS
```

The scenarios are:

- OK page with more pages announced;
- empty last page;
- 401;
- 403 with `remaining: 0`;
- 200 `RATE_LIMITED`;
- 200 secondary and 403 secondary;
- bare 429;
- 403 with only `retry-after`;
- 403 not a rate limit, and 403 with SSO;
- 307;
- 502;
- malformed body;
- data with a GraphQL error;
- unreadable root;
- network failure.

The cancelled-context case now includes `callList`. The fake records the cursor per call (`TestFakeGatewayRecordsListingCursor`).

### 9. M-1 results file and page size

**File review.** `docs/architecture/plans/uc-02-m1-results.md` is acceptable:

- It contains no personal path, token or credential (`grep` for `Users\`, `AppData` and token patterns finds nothing).
- It names only public third-party data (a public user's public repositories, and `DefinitelyTyped`).
- It states that the raw responses stayed in the scratchpad.

Scope against the D-048 authorization:

- 6 GraphQL requests (5 cost 1, plus one 502) and 1 REST GET of a public tree. That REST GET is plan §8.2 step 2, which D-048 approved with the plan.
- It used no `viewer` query, made no write, and touched no owner repository.

Conclusions:

- **32 MiB cap unchanged:** reasonable. A body large enough to matter times out at GitHub first.
- **A-1 unchanged:** reasonable, with offline-only evidence for the failure path, as stated.
- **Cursor margin:** 24 characters against the 1,024-byte bound.
- **Order:** `createdAt` is monotonic across the page boundary. QA-L20 (b) is satisfied.

The keyset-cursor observation is correctly labeled as undocumented and not relied on. `testfakes.ContractCursor` is the real page-1 cursor of that public listing. It encodes only a public repository id and is not a secret (Info).

**Page-size timing risk: QA opinion.** One page of 100 ordinary repositories with root entries took 8.7 s and then 5.2 s client-side. Without entries the same page took 1.9 s, which is mostly `gh` start-up and network. That leaves roughly 3–7 s of server time, against GitHub's 10 s limit, which answers 502/504.

By FR-40, any such 502 fails the whole listing with no list. An intermittent failure for an ordinary account with more than about 50 repositories would therefore be a real usability defect, not a cosmetic one. The cost of a smaller page is low:

- each page still costs 1 point;
- requests stay serial;
- total wall time stays about the same;
- the S-13 bound already derives from `ports.ListPageSize`.

QA therefore **supports lowering the page size before slice 3** (for example to 50), with two conditions:

1. One small extra read-only measurement under the existing M-1 scope, to confirm that time scales with page size. For example, `first: 50` and `first: 100` with the full field set, 3 runs each, about 6 points. Two samples are too few to size the margin.
2. A PO amendment of the numbers in AC-01, AC-32 and AC-33 and of the A-7 wording. Today these assume 100 (for example "101 entries", "150 + 100 = 250"). `TestListPageSize` and the A-7 boundary tests change with the constant.

Keeping 100 is also defensible if the owner accepts the risk as a documented limitation. **The decision belongs to the owner.**

## Findings

| ID | Severity | Finding | Suggested action |
|---|---|---|---|
| QA-V29 | Minor (test gap) | Mutation M05 survives. No test asserts that a status **other than 403/200** that carries the secondary-limit text (for example 500 or 422) is **not** a rate limit. The behavior is correct (QA probe: `Unexpected(500)`, `Unexpected(422)`), so this is not a defect. | Add one case to `TestListingClassification` (for example a 500 with the secondary message gives Unexpected). Can be done in slice 2 or 3. |
| QA-V30 | Info | The leak-fixture change named in the hand-off is not in the working tree. `leak_test.go` changes are additions only, and no existing fixture was weakened. | Orchestrator reconciles DEV's report. |
| QA-V31 | Info | `encoding/json` matches keys case-insensitively, so `"DATA"` or `"Errors"` would be accepted. Every value is still validated, and GitHub sends lower-case keys. There is no safety impact. | None. |
| QA-V32 | Info | A 3xx that carries a `RATE_LIMITED` error is classified as a rate limit, not a redirect. This follows the spec literally: row 1 is "any status" and precedes row 5. The outcome is the same either way: no list, exit `1`, no retry. | None. |
| QA-V33 | Info (slice 2) | The adapter returns `hasNextPage: true` with a null or empty cursor as `EndCursor ""`. The S-4 "no cursor" check is the core's job. | Slice 2 must cover AC-17 "more pages, no cursor" with both a null and an empty cursor. |
| QA-V34 | Owner decision | M-1 page-size timing risk (§9). | QA supports lowering to 50 before slice 3, after one small extra measurement and a PO amendment of AC-01/32/33 and A-7. |

## Limitations

- Windows only (D-025). `GOOS=linux` and `GOOS=darwin` were checked with vet only.
- `-race` is unavailable (no cgo).
- No live GitHub call by QA. The M-1 figures are DEV's, and I reviewed them for plausibility only.
- A-2 `RATE_LIMITED` is undocumented by GitHub. Only offline evidence exists.
- The CLI paths are out of scope for slice 1 (slice 3): messages, the "no list" output, exit codes and AC-25/26 end to end.
