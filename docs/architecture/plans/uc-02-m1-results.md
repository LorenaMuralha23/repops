# UC-02 M-1 Results: Large Roots, Page Cost, Cursors and Order

- **Status:** Validated (live, read-only), 2026-12-07. Authorized by D-048.
- **Issue:** [#10](https://github.com/LorenaMuralha23/repops/issues/10) · **Plan:** [uc-02-implementation-plan.md](uc-02-implementation-plan.md) §4 P-2, §8.2 · QA: QA-L04, QA-L20 ([spec review](../../qa/spec-review-uc-02.md))
- **How:** `gh api graphql` (GitHub CLI, development credentials) from the owner's Windows machine, **read-only queries on public third-party data only** (`user(login: "sindresorhus")` public repositories, `DefinitelyTyped/DefinitelyTyped`). No `viewer` query, no write, no owner or machine-account repository touched, no token printed. 6 GraphQL requests (5 answered with cost 1 each, one 502) and 1 REST GET. Times are wall-clock on the client and include `gh` start-up and network (a trivial query took ~1.9 s), so GitHub's server time is lower.

## Results

| # | Query | Result |
|---|---|---|
| 1 | `user.repositories(first: 100, ownerAffiliations: [OWNER], privacy: PUBLIC, orderBy: {CREATED_AT, ASC})`, fields `databaseId name createdAt`, page 1 | 200, cost 1, `totalCount` 1149, 100 nodes, `hasNextPage` true, 8,311 bytes, 1.9 s |
| 2 | Same, page 2 (`after` = page 1 cursor, as a variable) | 200, cost 1, 100 nodes, 8,425 bytes, 1.9 s |
| 3 | Page 1 with the **plan's full field set** (owner, visibility, description, pushedAt, isFork, isArchived, `defaultBranchRef … tree { entries { name type } }`) | 200, cost 1, no error, **68,493 bytes**, **8.7 s**; repeated once: 68,422 bytes, **5.2 s**. Root entries per repository: max 20, mean 10.9; types seen `blob` 955, `tree` 132 |
| 4 | `repository(DefinitelyTyped/DefinitelyTyped) { object(expression: "HEAD:types") { ... on Tree { entries { name type } } } }` | 200, cost 1, no error, **8,541 entries**, **344,322 bytes** (~40 bytes per entry), 7.2 s |
| 5 | REST `GET /repos/DefinitelyTyped/DefinitelyTyped/git/trees/<same oid>` (non-recursive) | 8,541 entries, `truncated: false` → GraphQL returned the **complete** entry list |
| 6 | Query 4 with **10 aliases** of the same tree in one request (~85,000 entries, ~3.4 MB expected) | **HTTP 502** (nginx "Bad Gateway" HTML body) after 11.1 s — GitHub's processing timeout ([docs](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api): 502/504 after 10 s) |

**Cursors and order (QA-L20 b).**

- Cursor length: **24 characters** on both pages (limit in A-7: 1,024 bytes → large margin).
- `createdAt` is non-decreasing within each page and **across the page boundary** (page 1 last `2013-12-31T21:39:13Z` ≤ page 2 first `2013-12-31T23:05:53Z`); no `databaseId` appears twice; no two adjacent repositories share a `createdAt` in this sample.
- *Observation, not documented by GitHub:* the cursor decodes to `cursor:v2:` + a MessagePack array holding only the **last node's `databaseId`** (page 1: 15557148, page 2: 18444852). It is a keyset cursor (resume after this id), not an offset, so a deletion during listing would not shift the next page. GitHub documents cursors as opaque, so RepOps does not rely on this; the D-048 limitation text stays as it is.

## Consequences

| Topic | Finding | Effect |
|---|---|---|
| D-6 body cap (32 MiB) | A root of 8,541 entries is ~344 KB. A request with ~85,000 entries already times out at GitHub (502) before reaching ~3.4 MB. A page that would exceed 32 MiB cannot be produced within GitHub's 10 s limit | **No change.** 32 MiB is far above any body GitHub can deliver in time; it only guards against a hostile or broken response. The 1 MiB auth cap would have been too small for one large root plus 99 normal ones (QA-L20 a is covered by an offline test with an injected small cap) |
| A-1 (unreadable root fails the listing) | Every repository with a default branch returned a full `tree.entries` list (101 trees seen). No unreadable root observed. Entry lists are complete (query 5) | **No change.** A-1 stays as approved; still offline-only evidence for the failure path |
| Large roots (spec §10, S-4) | A page whose repositories together hold tens of thousands of root entries fails with 502 (query 6) | Confirms the documented limitation: such an account gets "unexpected response from GitHub" on every run; never re-sent, no fallback |
| **Page size 100 (D-6)** | A page of 100 ordinary repositories (≤ 20 root entries each) took **5.2–8.7 s** client-side, with GitHub's limit at 10 s server-side. Without tree entries the same page took 1.9 s | **New risk, for the owner.** The README indicator makes each page close to GitHub's timeout; an account with 100+ repositories and moderately large roots may see intermittent 502 → "unexpected response", no list. Page size 100 is fixed by AC-01/AC-33; it is a single constant (`ports.ListPageSize`). DEV recommends keeping 100 for slice 1 and deciding, before slice 3, whether to lower it (e.g. 50) with a PO amendment of AC-01/AC-33. Two samples only; not a statistically sound measurement |
| A-7 cursor bound | 24-character cursors | No change |
| Cost | Every page cost 1 point, with or without tree entries | Confirms ADR-0005 item 2 |

Raw responses were kept only in the session scratchpad (not in the repository) and contain public data only.

## M-2: Page Size 50 (D-049)

- **Status:** Validated (live, read-only), 2026-12-07. Authorized by D-049 (QA-V34).
- **How:** same method and target as M-1: `gh api graphql` with development credentials, `user(login: "sindresorhus")` public repositories only, the plan's full field set including `defaultBranchRef … tree { entries { name type } }`, `ownerAffiliations: [OWNER]`, `orderBy: {CREATED_AT, ASC}`; page size and cursor as variables. 6 GraphQL requests, 6 points. No write, no owner or machine-account repository, no token printed. Wall-clock times on the client include ~1.9 s of `gh` start-up and network (M-1 query 1).

| # | Page | Root entries (sum / max) | Bytes | Time | Cost |
|---|---|---|---|---|---|
| 1 | 50, repositories 1–50 | 553 / 20 | 35,189 | 3.8 s | 1 |
| 2 | 50, repositories 51–100 | 534 / 16 | 33,409 | 3.3 s | 1 |
| 3 | 50, repositories 101–150 | 570 / 15 | 34,761 | 3.9 s | 1 |
| 4 | 50, repositories 1–50 again | 553 / 20 | 35,189 | 4.5 s | 1 |
| 5 | 50, repositories 51–100 again | 534 / 16 | 33,409 | 3.7 s | 1 |
| 6 | **100**, repositories 151–250 (same run, for comparison) | 1,184 / 21 | 71,102 | **7.8 s** | 1 |

No response carried an error; every cursor was 24 characters.

**Result.** Pages of 50 took **3.3–4.5 s** (mean 3.8 s, five samples) against **7.8 s** for a page of 100 in the same run, and against M-1's 8.7 s / 5.2 s. Subtracting the ~1.9 s client overhead, a 50-page needs roughly 1.4–2.6 s at GitHub, against ~6 s for 100: the time scales about linearly with the page size, and 50 leaves a clear margin under GitHub's 10 s limit. The cost stays 1 point per page (an account with N repositories needs ⌈N/50⌉ points). **D-049 confirmed: page size 50.** Roots much larger than these (M-1 query 6) can still exceed the limit; that remains the spec §10 limitation.
