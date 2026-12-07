# QA Validation: UC-02 Slice 2 (Core Listing)

> **Status:** QA validation, 2026-12-07. Issue [#10](https://github.com/LorenaMuralha23/repops/issues/10).
> **Under test:** the uncommitted working tree on branch `feat/10-slice2-core-listing` (base `1501881`, where slice 1 is merged).
>
> - New: `internal/core/listing/listing{,_test}.go`, `internal/core/model/repo.go`, `internal/core/auth/probe{,_test}.go` and `internal/core/text/blank_test.go`.
> - Changed code: `ports.ListPageSize = 50`; `auth` (`OpList`, `AccessRestrictedError.Undetermined`); `text` (`IsBlank`, `SafeText.TrimSpace`, and the `isControl` / `isFormatOrSeparator` helpers extracted from `Sanitize`).
> - Changed tests: adapter `listing_test.go` (QA-V29, QA-V33, page size 50).
> - Changed docs: D-049, spec amendment (AC-01/12/32/33), M-2 section, ADR-0005 note, plan updates.
>
> **Checked against:** [UC-02 plan](../architecture/plans/uc-02-implementation-plan.md) §5.1, §6 and §9 slice 2; [spec](../specs/uc-02-list-owned-repositories.md) §3, §4.1, §4.5, S-4, S-5, S-6, S-8, S-10..S-13, AC-01, AC-04..AC-09, AC-12, AC-15, AC-17, AC-25, AC-31..AC-35; [D-038, D-046..D-049](../decisions.md); [ADR-0005](../architecture/adr/0005-github-api-access.md) item 4a; [slice-1 report](validation-uc-02-slice-1.md) (QA-V29, QA-V33).
> **Environment:** Windows 11, go1.27.4 windows/amd64. All mutations and probes ran on a copy of the working tree in the session scratchpad. No repository file other than this report was written. No request reached GitHub: the core is tested with `testfakes.Gateway` and the adapter with `httptest`.

## Verdict

**Approved (slice 2).** Every requested check passes:

- No dependency was added.
- The pagination safety checks are all present, tested and load-bearing. Normal short-page patterns produce no false failures. QA probes ran 40+40+40+30 and 50+50+50+1, and both succeed.
- The S-5, S-6 and S-8 rules match the spec.
- `auth.ProbeForbidden` follows ADR-0005 item 4a and A-5. A redirect or a missing scopes header is "cause could not be determined", never "insufficient permission". An SSO 403 sends no probe.
- An interrupt sends no further request, and a pending page ends at once in `synctest`.
- `Sanitize` is unchanged after the helper extraction.
- QA-V29 and QA-V33 are closed.
- The page-size-50 amendment is consistent with the code and the tests.

I applied 50 valid mutations: 45 killed, 5 survived. One further attempt (L12) did not compile, so I rewrote and re-ran it as L12b. The 5 survivors are equivalent or masked by defense in depth, so none hides a defect (QA-V38, QA-V39). The findings are three Minors (one test gap, two doc fixes) and two Infos. None blocks.

## Evidence

### 1. Build, checks, tests

```
$ go build ./...                 -> ok
$ go vet ./...                   -> ok
$ GOOS=linux  go vet ./...       -> ok
$ GOOS=darwin go vet ./...       -> ok
$ gofmt -l .                     -> (no output)
$ go mod verify                  -> all modules verified
$ git diff --stat HEAD -- go.mod go.sum -> (no output: unchanged)
$ go test -count=1 ./...
  ?   .../cmd/repops                  [no test files]
  ok  .../internal/adapters/github    2.287s
  ok  .../internal/adapters/keychain  0.634s
  ok  .../internal/cli                0.592s
  ok  .../internal/core/auth          0.563s
  ok  .../internal/core/listing       0.547s
  ?   .../internal/core/model         [no test files]
  ok  .../internal/core/ports         0.589s
  ok  .../internal/core/text          0.499s
  ok  .../internal/testfakes          0.542s
$ go test -count=10 ./internal/core/listing/ ./internal/core/auth/ ./internal/adapters/github/ ./internal/core/text/
  ok listing 0.731s · ok auth 0.756s · ok adapters/github 8.599s · ok text 0.454s
$ go test -cover -> core/listing 91.1%, core/auth 88.9%, core/text 100.0%
$ go test -race  -> not run: "-race requires cgo" (limitation)
```

Layering (ADR-0002 item 2), checked with `go list -f '{{.Imports}}'`:

| Package | Imports |
|---|---|
| `core/listing` | `core/auth`, `core/model`, `core/ports` and the standard library |
| `core/model` | `time` |
| `core/auth` | `core/ports`, `core/text` and the standard library |

No `core` package imports an adapter or `cli`.

### 2. Pagination safety (S-4, S-11..S-13, AC-01, AC-17, AC-31..AC-33)

`ListOwned` runs this loop:

1. It checks `ctx` before each page.
2. It sends one request with the previous cursor.
3. On the first page it sets `bound = total + ListPageSize` (50). A negative total fails.
4. It checks for a duplicate `databaseId`, within the page or across pages.
5. It adds the page to `received`, before the S-5 drop, and fails if the count exceeds `bound`.
6. If `hasNextPage` is set, the page must not be empty, the cursor must not be `""`, and the cursor must not appear in the set of all cursors seen so far.

| Requirement | DEV test (all pass) | QA mutation |
|---|---|---|
| 150 = 3×50, 50 in one page, 51 = 50+1, 30+50+50+20, empty account; cursors as recorded; session token on every page | `TestListOwnedReadsEveryPage` | (see below) |
| Bound total+50; exactly 200 accepted, 201 fails; endless full pages stop after 5 requests (250 > 200) | `TestListOwnedLoopBound` | L01 no extra page: killed · L02 `>=`: killed |
| 150 + 1 created during listing (50+50+50+1) succeeds | same | — |
| Bound counted before the S-5 drop | "the bound counts entries before the owner drop" | — |
| Only the first page's total counts | "only the first page's total counts" | L08 recompute per page: killed |
| Negative total fails | "a negative total is refused" | L20: killed |
| Duplicate ID within and across pages fails, without de-duplication | `TestListOwnedDuplicateID` | L03 check removed: killed · L04 per-page only: killed |
| More pages with no cursor (page 1 and page 2) | `TestListOwnedPaginationAnomalies` | L06: killed |
| Repeated cursor, and a cycle (page 3 repeats page 1's cursor) | same | L07 last cursor only: killed |
| Empty page announcing more (first page and later page) | same | L05: killed |
| No request after an anomaly | request count asserted per case | — |
| A failure on page 1 or 2 returns the gateway's error unchanged, no entry, no re-send, no probe | `TestListOwnedFailuresEndTheListing` (8 errors × 2 pages) | L21 partial list on error: killed |

QA probes (temporary test in the scratchpad copy):

```
40+40+40+30, total 150 (AC-33 3rd clause) : n=150 err=<nil> calls=4
50+50+50+1, total 150 (AC-33 2nd clause)  : n=151 err=<nil> calls=4
total 0, one last page of 50              : n=50  err=<nil>
total 0, 50+1                             : unexpected response from GitHub: more repositories arrived than GitHub reported
nil Repos on the last page                : n=0, non-nil slice, err=<nil>
duplicate among foreign entries           : AnomalyDuplicate (checked before S-5)
```

**QA-V33 (adapter side):** `TestListingMissingCursorReachesTheCoreAsEmpty` covers `endCursor: null`, `""` and an absent key. All three give `EndCursor ""` with `HasNextPage` true. The core then fails with `AnomalyNoCursor`. Mutation M30 turns a null cursor into a non-empty value; it was killed.

### 3. S-5 owner check, S-6 README, S-8 order

**S-5 owner check.** The comparison folds ASCII letters only: `asciiEqualFold` requires equal byte length and lowercases A–Z only.

- Upper-case and mixed-case owners are kept.
- `octo-uſer` (U+017F) is dropped.
- A renamed guard login (`L2`) is kept.
- A non-empty listing that is all foreign fails with `AnomalyAllForeign`, never "no repositories".
- QA probe: a trailing space and a Kelvin-sign look-alike are both dropped, which leads to `AnomalyAllForeign`.

| Mutation | Result |
|---|---|
| L10 `strings.EqualFold` | killed |
| L11 exact compare | killed |
| L09 all-foreign check removed | killed |

**S-6 README.** `hasReadme` counts only `EntryFile` (blob: regular, executable, symlink) entries. Names are compared with ASCII lowercase, and the name must be `readme` or `readme.` followed by at least one character. The `TestListOwnedReadme` table covers the AC-04 and AC-05 cases, plus:

- `README.md.bak` is present; `README.` is absent;
- a directory, a submodule or an unknown kind is absent;
- `README-old.md` and `READMEX` are absent;
- a Turkish İ is absent;
- an empty root (QA-L19) is absent;
- no default branch is absent.

| Mutation | Result |
|---|---|
| L12b empty extension accepted | killed |
| L13 any kind accepted | killed |
| L22 case-sensitive name | killed |

**S-8 order.** `TestListOwnedOrder` checks AC-07 (`Alpha`, `alpha-2`, `beta`, `gamma`) and the A-6 raw-name tie-break (`B` before `b`).

| Mutation | Result |
|---|---|
| L14 descending order | killed |
| L15 case-sensitive order | killed |

The snapshot fields are carried unchanged (`TestListOwnedSnapshotFields`).

### 4. `auth.ProbeForbidden` (ADR-0005 item 4a, D-038(2), AC-15, A-5)

| Case | Result | Probes |
|---|---|---|
| SSO header | AccessRestricted "single sign-on authorization required" | 0 |
| Probe 401 | `ErrRejected` | 1 |
| Probe rate limit | the probe's `RateLimitError` | 1 |
| Probe 403 | AccessRestricted with the **probe's** message, not undetermined | 1 |
| Probe 200 without `repo`, or with no scope | `ErrPermissionRemoved` | 1 |
| Probe 200 with `repo` | AccessRestricted with the listing 403's message, **Undetermined** | 1 |
| Probe network error, timeout, 5xx, unparseable, other 4xx | Undetermined | 1 |
| Probe redirect (A-5); probe 200 without `X-OAuth-Scopes` (A-5) | Undetermined, **never** "insufficient permission" | 1 |
| Every required scope is needed (delete: `repo` + `delete_repo`) | `ErrPermissionRemoved` | 1 |
| Interrupt before or during the probe | `ErrInterrupted` | 0 / 1 |

All of these cases are covered by `TestProbeForbidden`, `TestProbeForbiddenRequiresEveryScope` and `TestProbeForbiddenInterrupted`. They also check that the probe uses the session token and is never repeated.

I reviewed the adapter's `GetUser`: an absent `X-OAuth-Scopes` header is an UnexpectedError, while a present but empty header gives empty scopes. So "missing header" and "no scope" are told apart. In the core, `TestListOwnedForbiddenIsProbed` checks that a listing 403 on page 2 gives exactly one probe after page 2, and that an SSO 403 gives no probe.

| Mutation | Result |
|---|---|
| P01 SSO probed | killed |
| P02 403 branch removed | killed |
| P03 probe errors become "insufficient permission" | killed |
| P04 `repo` present but not undetermined | killed |
| P05 no ctx check after the probe | killed |
| P07 first scope only | killed |
| P08 rate limit becomes restricted | killed |
| P09 401 becomes restricted | killed |
| P10 403 shows the listing message | killed |
| L18 listing 403 not probed | killed |
| L19 listing requires `delete_repo` in the probe | killed |
| C01 "; cause could not be determined" text removed | killed |
| PM1 `OpList` needs `delete_repo` | killed (`TestCheckPermissionForListing`; FR-33) |

### 5. Interrupt (S-10, AC-25 core part, D-046)

`TestListOwnedInterrupt` covers four cases:

- Interrupt after page 1 is answered: `ErrInterrupted`, 1 request.
- Page 2 pending forever under `synctest`: `ErrInterrupted`, measured less than 1 s of fake time after the cancel, 2 requests.
- Interrupt during the 403 probe: `ErrInterrupted`.
- Already cancelled: 0 requests.

Mutation L17 removes the ctx check in `pageError`, so `context.Canceled` leaks instead of `ErrInterrupted`. It was killed. Real-time abort of the HTTP request is covered by the slice-1 adapter test (less than 1 s).

### 6. `Sanitize` unchanged after the helper extraction

I compared the diff. `isControl` is the old expression (`r < 0x20 || r == 0x7f || 0x80..0x9f`). `isFormatOrSeparator` is the old expression (Cf, Zl, Zp). The case order in `Sanitize` is the same. All UC-01 tests pass: `text`, adapter, `cli`.

| Mutation | Killed by |
|---|---|
| T01 DEL removed | `TestSanitizeEscapesControlAndFormatCharacters` and `TestIsBlank` |
| T02 C1 controls removed | `TestSanitizeEscapesControlAndFormatCharacters` and `TestIsBlank` |
| T03 Zl removed | `TestSanitizeEscapesControlAndFormatCharacters`, `TestSanitizeOutputHasNoControlEffect` |
| T04 Zp removed | `TestSanitizeEscapesControlAndFormatCharacters`, `TestSanitizeOutputHasNoControlEffect` |
| T05 Cf removed | `TestSanitizeEscapesControlAndFormatCharacters` and `TestIsBlank` |

New `IsBlank` and `TrimSpace`:

- **`IsBlank`** works on the raw text. It is true for the following, as AC-03 requires: spaces, TAB, ESC, U+200B, U+202E, CR/LF, NUL/DEL, U+0085/U+009B, U+2028/U+2029, BOM and the ideographic space. It is false for `\x1b[2J`, an emoji, ZWJ followed by a letter, invalid UTF-8 and `-`.
- **`TrimSpace`** only removes characters, so it keeps every SafeText property. TAB stays escaped (`\t`).

| Mutation | Result |
|---|---|
| T06 `IsBlank` ignores format characters | killed |
| T07 `IsBlank` ignores controls | killed |
| T08 `IsBlank` ignores spaces | killed |
| T09 `TrimSpace` is the identity | killed |
| T10 UTF-8 check removed | survived, equivalent (QA-V39) |

### 7. QA-V29 and QA-V33 closed

- **QA-V29:** two new cases in `TestListingClassification` check that a 500 and a 422 carrying the secondary-limit text are Unexpected. Mutation M05 from slice 1 survived there; it is now **killed** by both cases.
- **QA-V33:** the adapter test is described in §2, and the core cases "more pages, no cursor" (page 1 and page 2) gave `AnomalyNoCursor`.

### 8. Page-size-50 consistency (D-049)

| Item | Spec / doc | Code / test | Consistent |
|---|---|---|---|
| Page size | D-049: 50 | `ports.ListPageSize = 50` (`TestListPageSize`). The adapter sends `first: 50` (`TestListingRequestShape`; mutation M32 hard-codes 100 and was killed) | yes |
| AC-01 | 150 = 3×50, 3 requests; 50 in one page; 51 over two pages | `TestListOwnedReadsEveryPage` | yes |
| AC-12 (A-7) | 51 entries is malformed | adapter "51 nodes (A-7, D-049)"; mutation M31 (51 accepted) killed | yes |
| AC-32 | 30+50+50+20, 4 requests | "short non-last pages continue (AC-32)" | yes |
| AC-33 | bound 200, stops after 5 full pages; 50+50+50+1 succeeds; 40+40+40+30 succeeds with 4 requests | first two clauses tested; third clause **not tested** (QA-V35), QA probe passes | yes (behavior) |
| S-13 bound | total + one page size | `bound = TotalCount + ports.ListPageSize` | yes |
| M-2 | 6 points authorized, about 6 used | 6 requests, 6 points; public third-party data only; no personal path or token (grep) | yes |
| ADR-0005 item 2 | `first: 50` | — | yes, but see QA-V36 (rendering) |
| Plan §5 | — | request body example still `"first": 100` | QA-V37 |

The historical documents keep 100 as history, which is acceptable. These are `spec-review-uc-02.md` QA-L14/A-7 and the MVP proposal §4 measurement.

## Findings

| ID | Severity | Finding | Suggested action |
|---|---|---|---|
| QA-V35 | Minor (test gap) | AC-33's third clause (total 150 served as 40+40+40+30, more pages announced on the first three, success with 4 requests) has no test. The behavior is correct (QA probe: 150 entries, 4 calls). | Add the case to `TestListOwnedReadsEveryPage` or to the slice-3 CLI tests. |
| QA-V36 | Minor (doc) | ADR-0005 item 2: the listing row now has a **third cell** (the D-049 note after the last `|`) in a 2-column table. GitHub-flavored Markdown drops extra cells, so the note is not rendered. | Move the note into the "Call" cell. |
| QA-V37 | Minor (doc) | Plan §5 still shows `"variables": {"first": 100, ...}`. §4 has the D-049 amendment, but §5 does not. | Change it to `ListPageSize` (50) or add "amended by D-049". |
| QA-V38 | Info | Mutations L16 (no core `ctx` check before a page) and P06 (no `ctx` check before the probe) survive. The fake and the adapter both refuse a cancelled `ctx` before sending, so no request leaves and the result is still `ErrInterrupted`. Defense in depth; no defect. | None. |
| QA-V39 | Info | Equivalent mutants. L23: the `HasDefaultBranch` guard (entries are nil anyway). L24: `strings.ToLower` instead of the ASCII lowercase (the equal-length check and the README letters make them equivalent here). T10: the UTF-8 check in `IsBlank` (U+FFFD is not blank). | None. |

## Limitations

- Windows only (D-025). `GOOS=linux` and `GOOS=darwin` were checked with vet only.
- `-race` is unavailable (no cgo).
- No live GitHub call by QA. The M-2 figures are DEV's, and I reviewed them for plausibility and scope only.
- These are out of scope until slice 3: the CLI end to end (messages, stdout and stderr, exit codes, AC-18..AC-24 guard paths through the dispatcher, AC-25 refresh-write case, AC-26 sentinels in the output, AC-36 panic).
