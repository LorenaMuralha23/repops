# ADR-0005: GitHub API Access: Plain HTTP, GraphQL Listing, REST Writes, Fail-Closed Revalidation

- **Status:** Accepted (D-033), 2026-12-06. Standard `net/http` client, no SDK. Redirect mapping and recommendations (a)–(d) accepted (D-032) after PoC-4; items 4–6 required by D-022 and BR-17 / FR-34 / FR-35. Items 3 and 4 amended by D-056 (2026-12-08): HTTP/1.1 transport; revalidation detail for other 4xx; item 2 by D-065 (2026-12-10): the delete and the state-check read.
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

RepOps needs about 7 GitHub calls. It must never retry a change request (FR-35) and must stop on a 401 or a rate limit (BR-18). It must treat a rename or transfer as "changed since preview" (FR-34) and must fail closed when a check errors (BR-17, QA-A03). TQ-1 showed that writes can only be addressed by `owner/name`.

## Decision

1. **Plain `net/http` + `encoding/json`** in `internal/adapters/github`. No GitHub SDK, no retry middleware.
2. **Calls:**

   | Purpose | Call |
   |---|---|
   | Identity, scopes, owned counts | `GET /user` (`X-OAuth-Scopes`, `public_repos`, `owned_private_repos`) |
   | Listing (all pages before display, FR-40) | GraphQL `viewer.repositories(ownerAffiliations: OWNER, first: 50)` with `databaseId`, `nameWithOwner`, `visibility`, `isFork`, `isArchived`, `pushedAt`, `description`, and the root tree entries for the README check (FR-06). Measured cost: 1 point per page *(Page size 50 per D-049, amending the original 100 after the M-1/M-2 timing measurements.)* |
   | Revalidation | `GET /repos/{owner}/{repo}` |
   | 403 scope probe (item 4a for API 403s; ADR-0006 item 7c for git 403s; D-036/D-037; DEV design) | `GET /user` (status, `X-OAuth-Scopes`). For a git 403, the revalidation call follows. Read-only, never retried |
   | Visibility change | `PATCH /repos/{owner}/{repo}` |
   | Delete | `DELETE /repos/{owner}/{repo}` |
| State check after an ambiguous delete (UC-05, D-065 D-11) | `GET /repositories/{id}` for the confirmed identifier, then, only after a 404, `GET /repos/{owner}/{repo}` |

   *Amendment (D-065, UC-05 plan D-11; **Implemented** in UC-05 slices 1 and 2, QA-validated on Windows; the live check is UC-05 AC-33, not run):* the network allowlist allows `DELETE` on `/repos/{owner}/{repo}` (no body, no `Idempotency-Key`, never retried, redirects never followed; a `DELETE` anywhere else stays refused) and `GET` on `/repositories/{id}` (a positive decimal identifier). The second is used **only to read**: after an ambiguous `DELETE` (a timeout, a dropped connection, a 5xx), `succeeded` needs the read by identifier and then the documented read by name to **both** answer 404; a 200 by the confirmed identifier is "change not applied". `GET /repositories/{id}` is **not documented** by GitHub (PoC-4 observed it; see item 5 below and the PoC-4 outcome), and the alternatives table still refuses `PATCH` and `DELETE` on it. Item 6 applies to the `DELETE`: at least 1 s between change requests.

3. **Redirects.** The client's `CheckRedirect` returns `http.ErrUseLastResponse`, so **no request follows a redirect**. A 301 on revalidation, or a 307 on PATCH/DELETE, maps to "changed since preview", and the request is **not** re-sent.

   *Amendment (D-056; **Implemented** in UC-04 slice 1, [PR #55](https://github.com/LorenaMuralha23/repops/pull/55), and validated by QA offline in [validation-uc-04-slice-1](../../qa/validation-uc-04-slice-1.md): the production constructor against a local TLS stub, on Windows only; the live check is AC-23 of UC-04, still pending, and nothing here is promoted beyond that evidence):* disabling redirects is not enough to keep a request from being re-sent. Go's HTTP/2 client re-sends on `REFUSED_STREAM` or `GOAWAY`, including `DELETE` and `PATCH`, and its HTTP/1.1 client can re-send on a reused connection. Change requests therefore use HTTP/1.1 only, without connection reuse: `Protocols` with HTTP/1 only, `ForceAttemptHTTP2 = false`, an empty `TLSNextProto` map, `TLSClientConfig.NextProtos = ["http/1.1"]` and `DisableKeepAlives = true`; no `Idempotency-Key` or `X-Idempotency-Key` header; still behind the network allowlist and the no-redirect rule. In #13 these settings apply to the **whole** client, so one transport serves every request. A test uses the production constructor against a TLS stub that offers `h2`, adding only the test root certificate: HTTP/1.1 is negotiated and exactly one request arrives when the connection is dropped ([UC-06 plan](../plans/uc-06-implementation-plan.md) §4.3, §6.3, D-10).
4. **Tri-state revalidation** (QA-A03). The `Revalidator` returns:

   | Result | When | Executor action |
   |---|---|---|
   | `match` | 200 and `id`, `full_name`, owner, eligibility, fork and visibility all equal the snapshot (plus refs for delete-with-copy, ADR-0006) | Proceed |
   | `mismatch` | 200 with any difference, 301, or 404 | `failed` "changed since preview" (or `skipped` per BR-13, e.g. `archived: true` for a visibility change, D-032) |
   | `error` | Network error, timeout, 5xx, unparseable body | `failed` "revalidation could not be completed" (FR-31), with the cause as sanitized detail (BR-17, FR-34) |
   | 403 → **item 4a** | 403 that is **not** a rate limit (QA-A16; D-036/D-037) | Classified by item 4a: global → BR-18 stop; repository-specific or ambiguous → `failed` "revalidation could not be completed", detail "remote authorization refused (HTTP 403)" (plus "; cause could not be determined" when ambiguous) |
   | `error` | Any other 4xx not listed in this table (QA-A16) | `failed` "revalidation could not be completed", with detail "unexpected response from GitHub: <GitHub's sanitized message>" (amended by D-056). Single reason per the amended BR-17 / FR-34 (QA-A19) |
   | `error` → batch stop | 401, or 403/429 rate limit | BR-18 (`CredentialRejected` / `RateLimited(resetAt)`) |

   The executor matches on the result **exhaustively**. Any unknown value is treated as `error`, never as `match`. The 403 rate-limit test uses GitHub's signals (`x-ratelimit-remaining: 0` or a secondary-limit message / `retry-after`); PoC-4 showed a non-rate-limit 403 carries `x-ratelimit-remaining` > 0.

   **4a. Any non-rate-limit 403, API or git: global or repository-specific?** (BR-18 as amended by D-036/D-037; same probe as ADR-0006 item 7c; DEV design). BR-18 stops the batch on a global restriction, or when a required permission is gone, *wherever the failure is seen*. So the same classification runs for a 403 on the revalidation GET, on a PATCH/DELETE response, and from git. It is applied in this order, first match wins:

   | # | Check | Result |
   |---|---|---|
   | 1 | Rate-limit signals (item 4) | BR-18 "rate limit reached". No probe |
   | 2 | 403 response carries an `X-GitHub-SSO` header | Global: BR-18 "access restricted by GitHub", detail "single sign-on authorization required". No probe |
   | 3 | **PATCH** 403 with GitHub's archived message (`Repository was archived so is read-only.`, PoC-4) | Repository-specific, no probe. This only happens if the repository was archived between revalidation and the write, since archived repositories are skipped up front (D-032, BR-13). `failed` with GitHub's sanitized message (FR-31 "other"; matches BR-13 and the FR-17 race fixture). Batch continues. Not `skipped`: the change request was sent and refused, and BR-13 skips only at preview or revalidation |
   | 4 | Otherwise, **probe** `GET /user` (read-only, one request, never retried; not a retry under BR-11) | 401 → BR-18 "credential rejected". Rate limit → BR-18 "rate limit reached". 403 not rate limit → global, BR-18 "access restricted by GitHub". 200 without a scope the operation needs (`repo`; plus `delete_repo` for a deletion) → global, BR-18 "insufficient permission", detail "a required permission was removed". 200 with the scopes → **repository-specific** (row 5). Network error, timeout, 5xx or unparseable → **ambiguous** (row 5) |
   | 5 | Repository-specific or ambiguous | That repository only, batch continues. Revalidation GET → `failed` "revalidation could not be completed", detail "remote authorization refused (HTTP 403)". PATCH/DELETE → `failed` "remote authorization refused (HTTP 403)" (FR-31), with GitHub's sanitized message as detail. "Insufficient permission" is used **only** for the BR-18 batch stop (row 4). Ambiguous adds "; cause could not be determined". A global cause that was missed is re-checked at the next repository's revalidation, because a 403 there runs this same classification, and a 401 or rate limit there stops the batch directly |

   **Never probed:** 422 "previous visibility change is still in progress" (item 5: `failed`, GitHub's message plus "try again later"; a 422 is not a 403), 401, 404, 3xx, and rate-limit 403/429. The write itself is never re-sent (FR-35). A 403 on a write means the change was refused, so BR-20 does not apply.
5. **No retry** (FR-35). Exactly one change request per repository. BR-20 adds one read-only state check after an ambiguous error ("sent, no response"), which is not a retry. Per D-032 (BR-20, FR-38): for a **visibility change**, a state check that still shows the old visibility is `unknown` ("verify on GitHub"), not `failed`; for a delete, "not applied" stays `failed`.
   - **422 on a visibility change** "previous visibility change is still in progress" (D-032, FR-19, BR-11): `Other(msg)` → `failed` with GitHub's sanitized message plus a "try again later" hint. Never retried.
6. **Rate limits.** Requests are serial, with at least 1 s between change requests. `retry-after` / `x-ratelimit-reset` are only reported (D-020), never waited on.
7. **Timeouts.** Each request has its own timeout (initial value 30 s, tuned in implementation). Change requests use a context detached from cancellation (ADR-0002).
8. **Errors** are typed (`CredentialRejected`, `RateLimited`, `NotFound`, `Forbidden`, `Redirected`, `Network`, `SentNoResponse`, `Other(msg)`; plus `AccessRestricted` and `PermissionRemoved` from the item 4a probe, both BR-18 batch stops, D-037). `Forbidden` (a repository-specific or ambiguous 403 after the probe) is per repository: "remote authorization refused (HTTP 403)" on a write, "revalidation could not be completed" on revalidation. `PermissionRemoved` alone maps to "insufficient permission". GitHub messages are wrapped as raw text and sanitized by the renderer into `SafeText` (NFR-08). Authorization headers are never included in errors (NFR-02).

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
| (b) | Map 422 "previous visibility change is still in progress" to `Other(msg)` → `failed`, with GitHub's sanitized message and a hint to try again later. **Never retry automatically** (FR-35). This needs no new error type. The renderer may detect the message to add the hint. *Now Decision item 5* | The MVP sends at most one visibility change per repository per batch, so this only happens when a change on the same repository was made seconds earlier (a previous run, or another client) |
| (c) | After an ambiguous visibility change (BR-20), a state check that shows the old visibility may be a change still in progress. Report it as `unknown` ("verify on GitHub"), not `failed`, unless the state check is clearly conclusive. *Resolved by D-032 (3): old visibility → `unknown`; BR-20 and FR-38 amended by the PO; now Decision item 5* | GitHub applies visibility changes asynchronously (inferred from the 422). Not observed directly |
| (d) | Archived repositories: depends on the BR-Q2 decision (PO). Either attempt and report the 403 as `Forbidden` → `failed` (current BR-13 wording), or skip them up front using `isArchived` (listing) and `archived` (revalidation GET). DEV recommends skipping up front. *Resolved by D-032 (4): skipped up front, reason "archived" (BR-13); see Decision item 4* | Both are implementable with the existing calls |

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
