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
| Contract (QA-A09) | One shared scenario suite run against **both** the `GitHubGateway` fake and the HTTP adapter on the stub server: 200/301/307/401/403-rate-limit/404/429/5xx/timeout map to the same typed results | Fake / `httptest` stub | None |
| Integration (github adapter) | Pagination ≥150 across pages, page-2 failure (FR-40), `X-OAuth-Scopes`, `retry-after` and `x-ratelimit-reset` reporting, no redirect following, exactly one change request per repository (FR-35), timeout after send → `SentNoResponse` | `httptest` stub with JSON fixtures shaped like real responses | None |
| Integration (git adapter, refs) | Mirror clone, ref comparison (peeled tags, symbolic `HEAD` excluded), mismatch after a new commit, empty repository, temp folder/rename cases (ADR-0006 table), kill mid-clone | Real `git` against local `file://` repositories in temp folders | None |
| Integration (git adapter, auth and leak), **QA-A02** | See below | Authenticated local smart-HTTP server | None |
| Integration (keychain) | Store / read / delete / missing keychain → clear error | Real OS keychain on CI (Linux with a D-Bus session + gnome-keyring) | None |
| TUI | Key messages → selection, counter, filter, no-match, empty-selection block, cancel. Golden output with `teatest` | Model driven directly, no terminal | None |
| E2E (manual, gated) | Full flows per OS | Real GitHub, **machine account only** | Machine account only |

## Mandatory Security Tests (D-022)

**QA-A01: git isolation** (ADR-0006). The adapter test asserts the child environment:

- contains `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL` pointing to an empty file, the URL-scoped `extraHeader`, `http.followRedirects=false`, an empty `credential.helper`, `GIT_ALLOW_PROTOCOL=https` and `GIT_TERMINAL_PROMPT=0`;
- has no `GIT_TRACE*` / `GIT_CURL_VERBOSE`;
- keeps the proxy variables.

A behavior test sets a hostile global config (`url.<x>.insteadOf` pointing to the stub on another port) through a fake `HOME`, and asserts the clone ignores it. A minimum-version test checks that a fake `git --version` below 2.32 gives a clear error.

**QA-A02: authenticated leak test.** A test HTTP server runs `git http-backend` through Go's `net/http/cgi`, behind middleware that requires `Authorization: Bearer <fake-token>` and returns 401 otherwise. The fake token is a random sentinel. Assertions:

1. The clone **succeeds**, which proves the token was used.
2. The sentinel appears in **no file** under the copy or the temp folder (byte search, including `.git/config`/`config`, `packed-refs`, logs).
3. The sentinel is not in the `git` process argv. The test captures the `exec.Cmd` args.
4. The sentinel is not in RepOps' stdout/stderr or report.
5. A redirect response from the server is **not** followed with the header.

Because `extraHeader` is scoped to `https://github.com/`, the test injects the scope base URL (the local server's URL) through an adapter option that only tests can set. This keeps the scoping logic exercised. `file://` tests remain for ref logic only.

**QA-A03: fail-closed revalidation.** One core test per `error` kind, each asserting no change request and the reason:

| Error kind | Expected |
|---|---|
| Network error | `failed` "revalidation could not be completed" |
| 5xx | same |
| Malformed body | same |
| `ls-remote` failure | same |
| 401 | BR-18 stop |
| Rate limit | BR-18 stop |

There is one adapter test per kind as well. A further test asserts that an unknown revalidation result is treated as `error`.

## Other QA Minors Covered by Tests

| QA item | Test |
|---|---|
| QA-A05 | Smart-HTTP server returns 401 to `git` mid-batch → `CredentialRejected`, batch stops (BR-18) |
| QA-A06 | Interrupt while a DELETE is pending at the stub → the request completes (not aborted), no further repository starts; if the stub times out → BR-20 path |
| QA-A07 | Forced panic in the executor → exit `1`, report printed, no stack trace |
| QA-A08 | Every renderer receives fixtures with ESC/OSC sequences, `\r\n`, U+202E: no payload byte reaches the output. The `SafeText` type prevents raw strings at compile time. Path-containment tests for `..`-like names |
| QA-A11 | Device-flow stub: `access_denied`/`expired_token` at login → exit 1; during the delete upgrade → exit 4, no changes; `slow_down` raises the polling interval |
| QA-A13 | Temp-folder table from ADR-0006, run on Windows CI too |

## E2E on the Machine Account (QA-A04)

- Runs only on the dedicated machine account ([PoC plan prerequisites](poc-plan.md#prerequisites-needing-owner-action)). It is **never** run on the owner's personal account.
- **Technical guard:** the E2E harness reads the expected login from a local, uncommitted setting. Before any write, it calls `GET /user` and **aborts** if the login differs. This catches authorizing the device code in a browser that is logged into the personal account.
- Test repositories are created and deleted on the machine account by the harness. Each run needs the owner's approval while the project rules require it.
- The machine account's token is revoked or rotated after test campaigns. It is never stored in the repository or CI secrets without separate approval.
