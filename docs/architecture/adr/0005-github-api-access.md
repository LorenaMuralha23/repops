# ADR-0005: GitHub API Access: Plain HTTP, GraphQL Listing, REST Writes, Fail-Closed Revalidation

- **Status:** Proposed, 2026-12-05. Items 4–6 (fail-closed revalidation, no redirects on writes, no retry) are already **required** by D-022 and the approved BR-17 / FR-34 / FR-35. Adopting `net/http` instead of an SDK needs owner approval. **PoC-4 done (2026-12-06):** redirect mapping (item 3) and fail-closed revalidation (item 4) confirmed live; new recommendations pending owner approval, see the [PoC-4 outcome](#poc-4-outcome-2026-12-06).
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

RepOps needs about 7 GitHub calls. It must never retry a change request (FR-35) and must stop on a 401 or a rate limit (BR-18). It must treat a rename or transfer as "changed since preview" (FR-34) and must fail closed when a check errors (BR-17, QA-A03). TQ-1 showed that writes can only be addressed by `owner/name`.

## Decision

1. **Plain `net/http` + `encoding/json`** in `internal/adapters/github`. No GitHub SDK, no retry middleware.
2. **Calls:**

   | Purpose | Call |
   |---|---|
   | Identity, scopes, owned counts | `GET /user` (`X-OAuth-Scopes`, `public_repos`, `owned_private_repos`) |
   | Listing (all pages before display, FR-40) | GraphQL `viewer.repositories(ownerAffiliations: OWNER, first: 100)` with `databaseId`, `nameWithOwner`, `visibility`, `isFork`, `isArchived`, `pushedAt`, `description`, and the root tree entries for the README check (FR-06). Measured cost: 1 point per page |
   | Revalidation | `GET /repos/{owner}/{repo}` |
   | Visibility change | `PATCH /repos/{owner}/{repo}` |
   | Delete | `DELETE /repos/{owner}/{repo}` |

3. **Redirects.** The client's `CheckRedirect` returns `http.ErrUseLastResponse`, so **no request follows a redirect**. A 301 on revalidation, or a 307 on PATCH/DELETE, maps to "changed since preview", and the request is **not** re-sent.
4. **Tri-state revalidation** (QA-A03). The `Revalidator` returns:

   | Result | When | Executor action |
   |---|---|---|
   | `match` | 200 and `id`, `full_name`, owner, eligibility, fork and visibility all equal the snapshot (plus refs for delete-with-copy, ADR-0006) | Proceed |
   | `mismatch` | 200 with any difference, 301, or 404 | `failed` "changed since preview" (or `skipped` per BR-13) |
   | `error` | Network error, timeout, 5xx, unparseable body | `failed` "revalidation could not be completed" (FR-31) |
   | `error` → batch stop | 401, or 403/429 rate limit | BR-18 (`CredentialRejected` / `RateLimited(resetAt)`) |

   The executor matches on the result **exhaustively**. Any unknown value is treated as `error`, never as `match`.
5. **No retry** (FR-35). Exactly one change request per repository. BR-20 adds one read-only state check after an ambiguous error ("sent, no response"), which is not a retry.
6. **Rate limits.** Requests are serial, with at least 1 s between change requests. `retry-after` / `x-ratelimit-reset` are only reported (D-020), never waited on.
7. **Timeouts.** Each request has its own timeout (initial value 30 s, tuned in implementation). Change requests use a context detached from cancellation (ADR-0002).
8. **Errors** are typed (`CredentialRejected`, `RateLimited`, `NotFound`, `Forbidden`, `Redirected`, `Network`, `SentNoResponse`, `Other(msg)`). GitHub messages are wrapped as raw text and sanitized by the renderer into `SafeText` (NFR-08). Authorization headers are never included in errors (NFR-02).

## PoC-4 Outcome (2026-12-06)

Evidence: [PoC-4 phase A](../poc-plan.md#poc-4-status-phase-a) (offline fake) and [phase B](../poc-plan.md#poc-4-results-phase-b) (github.com, machine account, D-031). Spike: `spikes/poc4-github-constraints/` (plain `net/http`, `CheckRedirect` → `http.ErrUseLastResponse`).

**Confirmed (Validated, live):**

| Item | Observation |
|---|---|
| 3 Redirects | After a rename, `GET /repos/{old}` → **301**; `PATCH /repos/{old}` and `DELETE /repos/{old}` → **307**. All three carry `Location: https://api.github.com/repositories/{id}` and the message `"Moved Permanently"`. The Go client returned the 3xx to the caller without a second request. The 307 writes were not applied: the repository was unchanged and still existed under the new name |
| 4 Revalidation | The 301 on the revalidation GET mapped to `mismatch` ("changed since preview"), and the DELETE was not sent (fail-closed). `GET /repositories/{id}` still resolves after a rename (200 with the new `full_name`) |
| 5 / BR-20 | `DELETE` → **204**. Afterwards `GET /repos/{name}` and `GET /repositories/{id}` both → **404**, so the state check can classify "deleted". A renamed repository (301 by name, 200 by id) classifies as "not applied". The "unknown" path (network/5xx) is offline only |
| 8 Errors | `403` with `x-ratelimit-remaining` > 0 and the message `"Repository was archived so is read-only."` is `Forbidden`, not `RateLimited`. Rate-limit headers are present on every response |
| BR-Q2 | An archived repository: `PATCH {"visibility": ...}` → **403** `"Repository was archived so is read-only."` in **both** directions; `DELETE` → **204** |

**New finding (Validated, live):** a second `PATCH {"visibility": ...}` on the same repository about 2 s after a successful one returned **422** `"Failed to update visibility. A previous visibility change is still in progress."`. The change succeeded after a 15 s wait. The exact window was not measured.

**Accepted (D-032), 2026-12-06** — recommendations (a)–(d) below; (d) resolved as "skip archived repositories up front":

| # | Recommendation | Why |
|---|---|---|
| (a) | Keep items 3–5 as written. No change: the observed codes match the design | Confirmed live |
| (b) | Map 422 "previous visibility change is still in progress" to `Other(msg)` → `failed`, with GitHub's sanitized message and a hint to try again later. **Never retry automatically** (FR-35). This needs no new error type. The renderer may detect the message to add the hint | The MVP sends at most one visibility change per repository per batch, so this only happens when a change on the same repository was made seconds earlier (a previous run, or another client) |
| (c) | After an ambiguous visibility change (BR-20), a state check that shows the old visibility may be a change still in progress. Report it as `unknown` ("verify on GitHub"), not `failed`, unless the state check is clearly conclusive. **Open question** for the owner/PO, because it touches BR-20's "not applied → failed" rule | GitHub applies visibility changes asynchronously (inferred from the 422). Not observed directly |
| (d) | Archived repositories: depends on the BR-Q2 decision (PO). Either attempt and report the 403 as `Forbidden` → `failed` (current BR-13 wording), or skip them up front using `isArchived` (listing) and `archived` (revalidation GET). DEV recommends skipping up front | Both are implementable with the existing calls |

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| `google/go-github` + `githubv4` | Two dependencies for ~7 calls. Redirect handling still has to be configured on the underlying client. Less direct control over error mapping |
| REST-only listing | The README indicator would cost one request per repository |
| `PATCH/DELETE /repositories/{id}` (would close the TQ-1 window) | Undocumented, so not relied on |

## Consequences

- A small amount of DTO code. Full control over the safety-critical behavior.
- A residual race window of milliseconds remains between revalidation and the write (TQ-1, accepted in BR-17).
- Contract suite: the same scenarios run against the in-memory fake and against this adapter on the stub server (QA-A09, [test strategy](../test-strategy.md)).

## References

- [Repos REST API](https://docs.github.com/en/rest/repos/repos?apiVersion=2022-11-28) · [Best practices (serial, 1 s between writes, redirects, conditional requests)](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api) · [Rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api) · [GraphQL rate limits](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api)
- [Proposal §2.4 and §4](../mvp-architecture-proposal.md), [QA review](../../qa/architecture-review-mvp.md) QA-A03, QA-A09
