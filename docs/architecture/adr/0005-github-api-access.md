# ADR-0005: GitHub API Access: Plain HTTP, GraphQL Listing, REST Writes, Fail-Closed Revalidation

- **Status:** Proposed, 2026-12-05. Items 4–6 (fail-closed revalidation, no redirects on writes, no retry) are already **required** by D-022 and the approved BR-17 / FR-34 / FR-35. Adopting `net/http` instead of an SDK needs owner approval.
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
