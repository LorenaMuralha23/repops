# MVP Test Strategy

> **Status:** Accepted direction (D-022) for the machine-account rule and the mandatory QA-A01..QA-A03 checks. The rest is a Suggestion that will be refined per feature spec. Issue [#8](https://github.com/LorenaMuralha23/repops/issues/8). Architecture: [ADRs](adr/). QA input: [architecture review](../qa/architecture-review-mvp.md).

## Principles

- No test ever writes to a real repository other than on the **dedicated machine account** (QA-A04, D-022).
- Go stdlib `testing` + `net/http/httptest` only, with no mocking library. Fakes implement the three ports (ADR-0002).
- Tests assert observable behavior from the requirement's Verification column. Coverage is not a target.
- CI (once code exists) runs unit and integration tests on Windows, macOS and Linux runners (free for public repositories).

## Levels

| Level | Scope | GitHub / git replaced by | Real writes |
|---|---|---|---|
| Unit (`core`) | Selection/filter (FR-09..FR-14), eligibility incl. fork skip (BR-13), preview (BR-03), confirmation parsing (BR-04), BR-17 revalidation cases, BR-18/19/20/21, outcomes and totals, exit classes (ADR-0008), sanitizer, reserved names, path containment | In-memory fakes of the 3 ports with scripted state changes | None |
| Contract (QA-A09) | One shared scenario suite run against **both** the `GitHubGateway` fake and the HTTP adapter on the stub server: 200/301/307/401/403-rate-limit/404/429/5xx/timeout map to the same typed results; also 403 not rate limit and other 4xx on revalidation (QA-A16), and 422 "previous visibility change is still in progress" on PATCH (D-032) | Fake / `httptest` stub | None |
| Integration (github adapter) | Pagination ≥150 across pages, page-2 failure (FR-40), `X-OAuth-Scopes`, `retry-after` and `x-ratelimit-reset` reporting, no redirect following, exactly one change request per repository (FR-35), timeout after send → `SentNoResponse` | `httptest` stub with JSON fixtures shaped like real responses | None |
| Integration (git adapter, refs) | Bare clone (`--bare`, D-032; no `refs/pull/*` in the copy), ref comparison (peeled tags, symbolic `HEAD` excluded), mismatch after a new commit, empty repository, temp folder/rename cases (ADR-0006 table), kill mid-clone | Real `git` against local `file://` repositories in temp folders | None |
| Integration (git adapter, auth and leak), **QA-A02** | See below | Authenticated local smart-HTTP server | None |
| Integration (keychain) | Store / read / delete / missing keychain → clear error | Real OS keychain on CI (Linux with a D-Bus session + gnome-keyring) | None |
| TUI | Key messages → selection, counter, filter, no-match, empty-selection block, cancel. Structural assertions on the rendered view and the raw output byte stream through an in-repo program harness that runs the **production runner** (pipe input, recorded output, fixed window size); no `teatest`, no golden files (amended by D-052, [UC-03 plan](plans/uc-03-implementation-plan.md) D-3) | Model driven through the production runner, no terminal | None |
| E2E (manual, gated) | Full flows per OS | Real GitHub, **machine account only** | Machine account only |

## Mandatory Security Tests (D-022)

**QA-A01: git isolation** (ADR-0006). The adapter test asserts the child environment:

- contains `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL` pointing to an empty file, the URL-scoped `extraHeader`, `http.followRedirects=false`, an empty `credential.helper`, `GIT_ALLOW_PROTOCOL=https` and `GIT_TERMINAL_PROMPT=0`;
- has no `GIT_TRACE*` / `GIT_CURL_VERBOSE`;
- keeps the proxy variables.

A behavior test sets a hostile global config (`url.<x>.insteadOf` pointing to the stub on another port) through a fake `HOME`, and asserts the clone ignores it. A minimum-version test checks that a fake `git --version` below 2.32 gives a clear error.

**QA-A02: authenticated leak test.** A **TLS** test server (`httptest.NewTLSServer`, QA-A15) runs `git http-backend` through Go's `net/http/cgi`, behind middleware that requires the fake token in the production header form (`Authorization: Basic base64("x-access-token:" + token)`, D-030) and returns 401 otherwise. The fake token is a random sentinel. Assertions:

1. The clone **succeeds**, which proves the token was used.
2. The sentinel appears in **no file** under the copy or the temp folder (byte search for the raw and base64 forms, including `.git/config`/`config`, `packed-refs`, logs).
3. The sentinel is not in the `git` process argv. The test captures the `exec.Cmd` args.
4. The sentinel is not in RepOps' stdout/stderr or report.
5. A redirect response from the server is **not** followed with the header.

Because `extraHeader` is scoped to `https://github.com/`, the test injects the scope base URL (the local server's URL) through an adapter option that only tests can set. This keeps the scoping logic exercised. `file://` tests remain for ref logic only.

**Keeping the test close to production (QA-A15):**

- `GIT_ALLOW_PROTOCOL=https` is **not** relaxed. The server's certificate is trusted through a test-only CA setting passed in RepOps' own `GIT_CONFIG_*` block (`http.sslCAInfo`, plus `http.schannelUseSSLCAInfo=true` on Windows with schannel, D-029). `GIT_SSL_CAINFO` is not used: the inherited-environment allowlist (D-030) drops it.
- The scope base and the CA settings are **unexported** fields of the git adapter, set only by in-package tests. There is no flag, environment variable or exported setter, so production wiring cannot reach them.
- A test asserts that the **production constructor** scopes the header to `http.https://github.com/.extraHeader` and that no unscoped `http.extraHeader` is present.
- A plain-HTTP server is used only to prove that `http://` (and `file://`) are refused before any request.
- *Amended (UC-05, D-6):* The git adapter's scope base, test CA and test hooks are the fields `ScopeBase`, `CAFile`, `OnStart`, `CancelDelay` and `LowSpeedTime` of the exported `Options` struct of `internal/adapters/gitcopy/internal/copier`, which only packages under `internal/adapters/gitcopy/` can import (Go's internal-package rule). The production package `internal/adapters/gitcopy` exports only `New()`, which uses `copier.Production()` (scope `https://github.com/`, no CA, no hooks, `LowSpeedTime` 300 s), and a type alias of the copier. The test-support package `internal/adapters/gitcopy/gitcopytest` exports `Options` (the same five fields), `New`, which refuses an empty scope base or CA, and the local test server (`Server`, `ServerOptions`, `NewServer`, `Request`). It is imported only by `_test.go` files: an import-guard test parses the imports of every non-test Go file of the module and fails otherwise, a production-constructor test checks the production values, and `go list -deps ./cmd/repops` is recorded in each slice's evidence. No flag, environment variable or setter reachable from the shipped binary's code changes these values. (Amended by D-065.)

*PoC-3 phase A implemented all four points* ([poc-plan.md](poc-plan.md#poc-3-status-phase-a), `spikes/poc3-local-copy/`: `httptest.NewTLSServer`, unexported `scopeBase`/`caFile`, `NewGitHubCopier` scope assertion, `TestOnlyHTTPSAllowed`).

**QA-A03: fail-closed revalidation.** One core test per `error` kind, each asserting no change request and the reason:

| Error kind | Expected |
|---|---|
| Network error | `failed` "revalidation could not be completed" |
| 5xx | same |
| Malformed body | same |
| 403 not rate limit (QA-A16) | after the ADR-0005 item 4a probe: repository-specific → same, with "remote authorization refused (HTTP 403)" as detail; global → BR-18 stop |
| Other 4xx (QA-A16) | same, with GitHub's sanitized message as detail |
| `ls-remote` failure | same |
| `ls-remote` 403 (D-034(5), D-036) | repository-specific after the ADR-0006 7c probe: same, with "remote authorization refused (HTTP 403)" as detail; batch continues. Global: BR-18-like stop (D-036 rows) |
| `ls-remote` 401 (D-034(5)) | BR-18 stop |
| 401 | BR-18 stop |
| Rate limit | BR-18 stop |

There is one adapter test per kind as well. A further test asserts that an unknown revalidation result is treated as `error`. Each `failed` case asserts the single reason plus the cause as detail (amended BR-17 / FR-34, QA-A19).

## Other QA Minors Covered by Tests

| QA item | Test |
|---|---|
| QA-A05, D-034(5), D-036 | Smart-HTTP server returns 401 to `git` mid-batch → `CredentialRejected`, batch stops (BR-18). 403 cases: see the D-036 rows below |
| D-036 401/403 split (ADR-0006 items 7a–7b) | Adapter tests on Windows, macOS and Linux CI, for `ls-remote` and `clone --bare`, with 401, 403 and 404 on both the first request and the later `git-upload-pack` POST: 401 → `CredentialRejected`, 403 → `RemoteForbidden`, 404 → `RemoteNotFound` in every case. A 403 body containing "Permission denied" (as a `remote:` line) is never `LocalFileSystem`. Each test **records `git --version`** in its output, and the suite reruns on every minimum or CI git version change (safeguard 3) |
| D-036 safeguard 1: translated locale (Linux CI) | git build with translations installed, parent environment `LANG=de_DE.UTF-8` (or another shipped translation). Control: without `LC_ALL=C` the 401/403 messages are translated (proves the test is real). With the production environment the patterns match and the classes are as above |
| D-036 safeguard 2: live 401 check (**manual, needs owner approval before it runs**) | Machine account only, read-only: `git ls-remote` against a machine-account repository with a deliberately invalid token, through the production isolation. Expect the 401 pattern. Record the git version and the sanitized stderr in Issue #8. No write, no valid token in the command |
| D-036 repository-specific 403 (ADR-0006 item 7c) | git 403 on clone; probe stub: `GET /user` 200 with the required scopes, revalidation `match` → that repository `failed` "local copy failed", detail "remote authorization refused (HTTP 403)", not deleted, next repository processed. Same on the pre-delete `ls-remote` → "revalidation could not be completed", same detail. Probe revalidation `mismatch` → "changed since preview". Exactly two probe requests, no change request |
| D-036 global 403 (ADR-0006 item 7c) | git 403 plus probe `GET /user` → (a) 401 → batch stops "credential rejected"; (b) 403 rate limit → stops "rate limit reached"; (c) 403 not rate limit → stops "access restricted by GitHub"; (d) 200 without `delete_repo` during a deletion → stops "insufficient permission"; (e) revalidation 403 with `X-GitHub-SSO` → stops "access restricted by GitHub". In each case: the repository is `failed` with that reason, the remaining ones are `not executed` with the same reason, nothing deleted (BR-18 shape). Reasons approved by D-037 |
| D-037 API-path global 403 (ADR-0005 item 4a) | **Visibility-only batch, no git**, 4 repositories. PATCH on repository 2 returns 403 (not rate limit) and the probe `GET /user` returns 403 → repository 2 `failed` "access restricted by GitHub", 3–4 `not executed` with the same reason, repository 1 keeps `succeeded`, exit `3`. Same with the 403 on the **revalidation GET** of repository 2. Same with an `X-GitHub-SSO` header on the 403 → same stop, no probe request sent. Exactly one PATCH per processed repository, none re-sent |
| D-037 API-path scope removal (ADR-0005 item 4a) | Visibility-only batch: PATCH 403, `GET /user` 200 with `X-OAuth-Scopes` lacking `repo` → BR-18 stop "insufficient permission", detail "a required permission was removed". Deletion batch: DELETE 403, `GET /user` 200 with `repo` but without `delete_repo` → same stop. Remaining repositories `not executed` "insufficient permission" |
| D-037 API-path repository-specific and ambiguous 403 (ADR-0005 item 4a) | PATCH 403 (and DELETE 403), `GET /user` 200 with the scopes → that repository `failed` "remote authorization refused (HTTP 403)" with GitHub's sanitized message, batch continues. The reason is never "insufficient permission", which is only for the BR-18 stop (FR-31). Revalidation GET 403, same probe → `failed` "revalidation could not be completed", detail "remote authorization refused (HTTP 403)". Probe times out or returns 5xx → same per-repository outcome plus "; cause could not be determined", batch continues |
| ADR-0005 item 4a exclusions | PATCH 403 "Repository was archived so is read-only." (archived after revalidation) → `failed` with GitHub's message, **no** probe request, batch continues, not `skipped`. 422 "previous visibility change is still in progress" → `failed` + "try again later", **no** probe request. 403 with `x-ratelimit-remaining: 0` → BR-18 "rate limit reached", **no** probe request. Each asserts the exact request count at the stub |
| D-036 ambiguous probe / unclassified failure (ADR-0006 items 7a, 7c, 7d) | (a) git 403, then `GET /user` times out or 5xx → that repository `failed`, detail "remote authorization refused (HTTP 403); cause could not be determined", batch continues. (b) git stderr matching no pattern, empty stderr, both 401 and 403 patterns, unexpected exit code → `failed` "local copy failed" (copy) or "revalidation could not be completed" (pre-delete), detail "unclassified git failure: …", never deleted, never `succeeded`. (c) Three repositories in a row unclassified → the batch continues to the 4th (no counter-based stop), and a 401 on the 4th's API revalidation stops it (BR-18) |
| D-036 distinct report reasons | One batch with a repository-specific 403, a disk-full (`No space left on device`, stubbed), a path-too-long pre-check, a network error and an unclassified failure: all five are `failed` "local copy failed", each with its own detail ("remote authorization refused …", "local file system error …", the pre-check name, "network error …", "unclassified git failure …"). Remote and local failures are never shown with the same detail. All details are sanitized (NFR-08) and contain no token |
| QA-A06 | Interrupt while a DELETE is pending at the stub → the request completes (not aborted), no further repository starts; if the stub times out → BR-20 path |
| QA-A07, QA-A20(2) | Forced panic in the executor before and after the first success → exit `1` and `3`, partial report printed, repository in progress `unknown`, the rest `not executed` "internal error", no stack trace (D-024, D-034(2), ADR-0008) |
| QA-A23, QA-A28 | Forced panic **before confirmation** (listing or selection) → exit `1`, short error, no stack trace, no report. Forced panic **after confirmation, before the first repository** (e.g. during the pre-execution refresh) → exit `1`, report shown, all confirmed `not executed` "internal error", listed as not started, separate from failures (D-035, ADR-0008 item 3). Abrupt termination (kill, closed terminal) is out of the report guarantee; only the BR-19 safety checks apply (no deletion without a verified copy, leftover temp folder incomplete) |
| QA-A08 | Every renderer receives fixtures with ESC/OSC sequences, `\r\n`, U+202E: no payload byte reaches the output. The `SafeText` type prevents raw strings at compile time. Path-containment tests for `..`-like names |
| QA-A11 | Device-flow stub: `access_denied`/`expired_token` at login → exit 1; during the delete upgrade → exit 4, no changes; `slow_down` raises the polling interval |
| QA-A13 | Temp-folder table from ADR-0006, run on Windows CI too |
| D-034(1), QA-A24 (Windows CI) | **Path-limit boundary:** temp path at the limit → clone succeeds; limit + 1 with RepOps' pre-check bypassed → git fails (guards the constant; rerun on every git version change). **Preventive check:** longest selected name puts the temp path at limit + 1 → folder refused before confirmation, exit `1`, no `git` process; at exactly the limit → accepted (FR-21). **Per-repository check:** a repository whose temp path is over the limit at copy time → `failed` "local copy failed", no `git` process for it, not deleted, the other repositories processed (FR-26). **Failure during the copy:** fixture with a long branch name (nested, 150+ characters) and a long tag name, at the limit; if the clone succeeds, the copy is verified; a path-length failure inside the copy (forced, e.g. by a stubbed git failure, because a real one was not reproduced with git 2.54) → `failed` "local copy failed", leftover temp folder reported incomplete, batch continues (FR-26 three-repository fixture). **Non-ASCII boundary (QA-A26, D-035):** a destination with 2-, 3- and 4-byte UTF-8 characters whose temp path is exactly 220 UTF-8 bytes → accepted; 221 UTF-8 bytes (fewer than 220 UTF-16 units) → refused before any `git` process. The limit is a conservative RepOps policy, so this asserts RepOps' rule, not Windows' limit. An informational run records whether git itself accepts the over-limit non-ASCII path, as input for a possible later relaxation |
| QA-A27 | The child environment contains `LC_ALL=C` and an empty `LANGUAGE`. Ref-comparison fixture with a non-ASCII branch and tag name, run under that environment → the copy verifies (BR-10 unaffected) |
| D-034(4) | Refresh succeeds at the stub but the keychain write fails → no change request sent, all confirmed `not executed` "credential could not be saved", re-login message, exit `1`, the new pair never appears in output or logs (FR-36) |
| QA-A17 | Access token near expiry at confirmation → one refresh before the first copy or change, new pair stored before use, no repository touched by the refresh; refresh request fails → batch continues with the current token (ADR-0003 item 6) |
| D-032 | Visibility change: 422 "still in progress" → `failed`, GitHub's message plus "try again later", exactly one PATCH (FR-19); timeout then state check showing the old visibility → `unknown` "verify on GitHub" (FR-38); archived repository → `skipped` "archived" in preview and at revalidation, still deletable (BR-13) |

## E2E on the Machine Account (QA-A04)

- Runs only on the dedicated machine account ([PoC plan prerequisites](poc-plan.md#prerequisites-needing-owner-action)). It is **never** run on the owner's personal account.
- **Technical guard:** the E2E harness reads the expected login from a local, uncommitted setting. Before any write, it calls `GET /user` and **aborts** if the login differs. This catches authorizing the device code in a browser that is logged into the personal account.
- Test repositories are created and deleted on the machine account by the harness. Each run needs the owner's approval while the project rules require it.
- The machine account's token is revoked or rotated after test campaigns. It is never stored in the repository or CI secrets without separate approval.
