# QA Review: MVP Architecture Proposal

> **Status:** QA review of a Proposal, 2026-12-05. Issue [#8](https://github.com/LorenaMuralha23/repops/issues/8).
> **Reviewed:** [mvp-architecture-proposal.md](../architecture/mvp-architecture-proposal.md), against the approved [requirements.md](../product/requirements.md), [business-rules.md](../product/business-rules.md) and [decisions.md](../decisions.md) (D-017..D-021).
> **Scope:** this is a document review. No code or PoC exists, and nothing was executed. Where I cite a GitHub or `git` behavior that the proposal does not cite, it is marked "to verify in a PoC". Every finding is a QA suggestion; DEV, the PO and the owner decide.

## Verdict

**Approved with changes.** The architecture can verify the approved behavior:

- The core is pure and sits behind three ports, each with an in-memory fake. That makes BR-17..BR-21, outcomes and exit classes unit-testable.
- The HTTP-stub and local-git integration levels cover pagination, 401/403/429, 301/307 and timeouts after a request was sent.
- The plain HTTP client gives explicit control over retries and redirects.

There is no Blocker. Majors QA-A01..QA-A04 must be reflected in the ADRs (ADR-003, ADR-005, ADR-006) and in the test strategy before implementation starts. The items in "Product behavior changes" must go to the owner and then the PO (D-021). They must not be settled in an ADR.

## Major

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-A01 | §2.5, ADR-006 (`git` child process) | The token is injected as `http.extraHeader`, but the child `git` process inherits the user's system and global config. A `url.<base>.insteadOf` rule, a proxy, an `includeIf` or a credential-related setting can send the request, with the header, to a host other than github.com. An unscoped `extraHeader` is sent to every host that process contacts, including redirect targets (to verify in PoC-3). User-set `GIT_TRACE*`/`GIT_CURL_VERBOSE` variables can also print request details. | Build the `git` environment explicitly. Scope the header to `http.https://github.com/.extraHeader`. Set `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL` pointing to an empty file (needs `git` ≥ 2.32, so raise the R-1 minimum from 2.31), `GIT_ALLOW_PROTOCOL=https`, `http.followRedirects=false`, `GIT_TERMINAL_PROMPT=0`, an empty `credential.helper`, and clear `GIT_TRACE*`/`GIT_CURL_VERBOSE`. Keep proxy environment variables so users behind a proxy can still work. Build clone URLs only from the revalidated `full_name`. Add these settings to the PoC-3 exit criteria. |
| QA-A02 | §5.1 integration (`git` adapter), NFR-01 / QA-06 | The leak tests use `file://` remotes, which never use the HTTP auth path. "No credential in `.git/config`" would pass even if the token were leaked, so the NFR-01 local-copy verification is hollow. | Add an integration test against a local smart-HTTP `git` server (for example `git http-backend` behind the test HTTP server) that requires a fake token. Assert that the clone succeeds (proving the token was used), that the fake token appears in no file under the copy or the temp folder, and that it is not on the `git` command line. Keep `file://` tests for the ref logic. |
| QA-A03 | §3.3 BR-17 mapping, `Revalidator`, `ls-remote` | The proposal describes what is compared, but not what happens when the check itself fails (network error, 5xx, `ls-remote` error, rate limit during revalidation). An implementation that reads "no mismatch found" as "OK" could delete without a valid check. | Make revalidation tri-state: `match` / `mismatch` / `error`. Only `match` proceeds. `error` gives `failed` with the specific reason (or triggers BR-18 for a 401 or a rate limit). Add one core test and one adapter test per error type. Also define the ref comparison exactly: peeled tag lines (`^{}`) and symbolic `HEAD` are handled consistently between `ls-remote` and the bare copy. |
| QA-A04 | OD-10, PoC-4 (real writes) | E2E and PoC-4 run write and delete operations through a token with `repo delete_repo` on the **owner's real account**, which holds about 65 real repositories. A `repops-e2e-*` prefix is a naming convention, not a technical guard. E2E exists precisely to find selection or revalidation bugs, and such a bug could then hit a real repository. | **Owner decision.** QA recommends a separate free GitHub account used only for testing, with an OAuth authorization for that account alone. E2E and PoC-4 then cannot reach real repositories. If the owner keeps their own account: approve each run, list the exact repository names before the run, use a separate OAuth App registration for testing, and revoke the test token afterwards. |

## Minor

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-A05 | BR-18, `LocalCopier` typed errors | A `git` authentication failure (token revoked mid-batch) would surface as "local copy failed", and the batch would continue. BR-18 requires a stop. | `LocalCopier` returns a typed `CredentialRejected` that is mapped like the gateway's. Add a test with the local smart-HTTP server (QA-A02) returning 401. |
| QA-A06 | BR-19 / BR-20, `CancellationToken` | The proposal does not say whether an interrupt aborts an HTTP change request that is already in flight. Aborting it after it was sent creates an avoidable `unknown` outcome. | Do not cancel an in-flight change request. Let it finish within its timeout, then stop. If it was aborted anyway, apply BR-20. Add a test: interrupt while the DELETE is pending. |
| QA-A07 | §3.3 exit codes, OD-12, NFR-04/05 | (a) Code `2` "usage error" is a fifth value, but NFR-05 defines four exclusive classes; "could not start" is class failure. (b) A Go panic exits with code 2 and an uncaught Java exception exits with 1. Either way, a crash shows a stack trace (against NFR-04) and could be mistaken for another class. A crash mid-batch would also print no report. | Map usage errors to class failure, or have the owner and PO accept a documented sub-code. Add a top-level crash handler that prints a clear error and the report so far and returns the failure code. Test this with a forced panic or exception in the executor. |
| QA-A08 | NFR-08, `Sanitizer` | Sanitizing "in every renderer" relies on discipline, and one missed boundary (TUI list rows, filter echo, folder paths, GitHub messages) breaks NFR-08. Separately, the local copy path is built from a repository name. | Use a type that renderers must take (e.g. `SafeText`), so a raw string cannot be printed by mistake, and add a test that walks every renderer. For local copies, check that the resolved target path (and the temp folder) is a direct child of the destination folder, as defense in depth. GitHub's name rules already limit the characters. |
| QA-A09 | §5.1 fakes | The in-memory `GitHubGateway` fake can drift from the real adapter's behavior (for example how 301/307/404 map to typed errors). Core tests would then pass against behavior production does not have. | Write a shared contract suite of scenarios that runs against both the fake and the HTTP adapter on the stub server. |
| QA-A10 | TQ-2, OD-2, FR-32/FR-33 | OAuth App tokens do not expire on a schedule. After the first deletion, the stored token keeps `delete_repo` indefinitely. The earlier `repo`-only token likely stays valid server-side after the upgrade (to verify in PoC-2). Logout cannot revoke anything server-side. | In ADR-003: replace the stored token after the upgrade; logout shows the direct link to the authorized-applications settings page; FR-04 text states the breadth of `repo` and that `delete_repo` persists until the user revokes it. Session-only delete tokens would contradict FR-33's "only the first time", so they are not proposed. |
| QA-A11 | Device flow (OD-2) | The case where the user denies the request, the code expires or the flow times out has no defined mapping. Device-code phishing using the public client ID is an inherent risk of the flow. | Denial or expiry during the delete upgrade gives cancelled (FR-33, NFR-05 class 1), with no changes; denial at login gives failure. Respect `interval`/`slow_down` (polling is not a change request, so FR-35 does not apply). Docs: only enter codes you started yourself. The public client ID is acceptable: the device flow is designed for public clients and has no secret. |
| QA-A12 | OD-4, keychain | QA agrees with failing closed. Two items still need verification: (a) the macOS backend of `zalando/go-keyring` calls `/usr/bin/security`, and whether the secret goes through argv or stdin must be checked, since argv is visible to other processes; (b) env-injected `git` config is readable by same-user processes (for example `/proc/<pid>/environ`), which is acceptable but should be stated. | Add (a) to the PoC-2 exit criteria ("token not on any process command line, including keychain helpers"). Document in ADR-004 that the keychain protects data at rest, not against malware running as the same user. |
| QA-A13 | OD-6, temp folder | `.<repo>.repops-partial` is hidden on macOS and Linux, so a leftover partial copy, possibly large, goes unnoticed. Renaming onto an existing empty folder (FR-26) fails on Windows. A stale temp folder left by an earlier crash has no defined handling. | Use a visible name (e.g. `<repo>.repops-incomplete`). Define: an empty target folder is removed and the temp folder renamed into place; an existing temp folder makes that repository fail and is never reused or deleted. Test these on Windows. |
| QA-A14 | OD-11, supply chain | Unsigned binaries are acceptable under D-007, but checksums published in the same release only detect corruption, not tampering. | Use free mechanisms: build only in CI from tags; GitHub artifact attestations (free for public repositories, verified with `gh attestation verify`); pinned dependencies (`go.sum` or Maven checksums); Actions pinned by SHA; minimal workflow permissions; Dependabot plus `govulncheck` or OWASP Dependency-Check. Keep dependencies on the token path (keychain, HTTP) to a minimum. |

## Product Behavior Changes (Route to Owner, Then PO)

The proposal routes most of these correctly (§7, last line). QA lists all of them so none is settled in an ADR:

| Item | Approved behavior today | Proposed change | QA opinion |
|---|---|---|---|
| OD-7 forks | BR-13/FR-17 have only the skip reason "already <visibility>". BR-Q2 says "DEV, then owner" | Detect forks in advance and skip them with "fork: visibility cannot be changed" | Agree, because the outcome is deterministic. PO updates BR-13/FR-17 and adds test cases (mixed selection; all forks gives BR-21). Archived repositories: keep "attempt and report" until PoC-4. |
| OD-8 README indicator | FR-06: "README-present indicator", included because the D-019 cost condition is met | Defined as root-level `README*` on the default branch | PO wording needed. Also define the empty-repository case (no `HEAD`, so "no README"). Measured cost is accepted. |
| BR-06 Pages | BR-06 lists example consequences | Add "GitHub Pages is unpublished on GitHub Free" | Agree. This is a warning-text change for the PO. |
| TQ-3 / OD-6 | BR-19: results reported, partial folder reported as incomplete | When the terminal is closed, no report can be shown and only a leftover folder signals the incomplete copy | Accept the limitation. PO adds the exception to BR-19; QA-A13 covers the folder name. |
| OD-5 bare copy | FR-24: `<folder>/<repo-name>` contains all branches and tags | The copy is a bare repository | It meets FR-24 and BR-08, but it is not what users expect from "a copy". Owner decision. If bare, the report and preview say so and show how to get a working copy. |
| Exit code 2 | NFR-05: four classes | A fifth value | See QA-A07. |
| Logout message | FR-32: local removal | Add a link to revoke the token on GitHub | Agree. Message wording for the PO. |

## Go vs Java (Testability and Security Only)

- Redirect safety: Go's `net/http` follows 307 on DELETE/PATCH by default, so it needs `CheckRedirect` and a test. Java's `HttpClient` defaults to `NEVER`. With the adapter tests in §5.1, both are safe.
- Credential storage: Java's keychain path (`java-keyring`, maintenance unclear, or hand-written FFM) carries more security risk than `zalando/go-keyring`. The latter still needs QA-A12(a) verified.
- Crash behavior: Go panics and uncaught Java exceptions both need the top-level handler from QA-A07.
- TUI testing: `teatest` (Go) and the JLine virtual terminal (Java) are equivalent for scripted key sequences.

Neither option is worse on testability or security once these items are handled.

## BR-Q1 Opinion (Secret Scan Before Make-Public)

**QA agrees: no secret scan in the MVP. Keep BR-07 as the control.** Reasons:

1. A scanner has false negatives, and a "clean" result would weaken the BR-07 message that RepOps does not check.
2. A full history scan needs a clone and an external binary per repository, which is new scope and a new dependency.
3. The typed-count confirmation (D-019) already slows the decision down.
4. GitHub scans public repositories for free after publication. That is late, but it helps.

Optional, for the PO: BR-07 could mention that the user can scan before publishing with a free tool of their choice. Revisit as a separate feature after increment 2.

## Re-check (round 2)

> 2026-12-05. Re-checked against [D-022/D-023](../decisions.md), the amended product docs (`git diff docs/product`), ADR-0001..ADR-0009, [test-strategy.md](../architecture/test-strategy.md) and [poc-plan.md](../architecture/poc-plan.md). This is still a document review: no code or PoC exists, and nothing was executed.

### Majors

| ID | Status | Evidence |
|---|---|---|
| QA-A01 | Resolved (PoC-3 must confirm) | ADR-0006 items 1 and 3: `git` ≥ 2.32, `GIT_CONFIG_NOSYSTEM`/`GIT_CONFIG_GLOBAL`, header scoped to `https://github.com/`, `http.followRedirects=false`, `GIT_ALLOW_PROTOCOL=https`, empty `credential.helper`, trace variables cleared, proxy variables kept, URL built from the revalidated `full_name`. The test strategy adds a hostile `insteadOf` behavior test and a version test. |
| QA-A02 | Resolved, with QA-A15 | The test strategy runs an authenticated `git http-backend` with a sentinel token, and checks five things: the clone succeeds, no file contains the sentinel, argv does not, the output does not, and redirects are not followed. These are also the PoC-3 exit criteria. |
| QA-A03 | Resolved, with QA-A16 and QA-A19 | BR-17 and FR-34 are fail-closed. ADR-0005 item 4 has an exhaustive tri-state where an unknown result counts as `error`. ADR-0006 item 5 covers the pre-delete ref check. Each error kind has its own core and adapter test. |
| QA-A04 | Resolved | D-022 limits E2E to the machine account. The test strategy has a technical guard: `GET /user` checks the login before any write. PoC-4 runs only on the machine account, against an explicit list of operations (P-6) that ends with cleanup. |

### Minors QA-A05..QA-A14

All are handled in ADRs or tests (poc-plan.md table), and I checked each against its ADR. Two are deferred, and both deferrals are acceptable:

- QA-A14 (supply chain) waits for CI setup, since there is no code yet.
- The FR-04 wording from QA-A10 is with the PO. FR-04 is unchanged in the diff, so it must be updated before the auth feature spec.

The QA-A12(a) runtime check on macOS depends on P-7. Until then the evidence is a source review, which is acceptable.

### Product consistency

- **`--mirror` vs FR-24/BR-10:** no conflict. FR-24, BR-10 and ADR-0006 item 4 all limit verification to heads and tags. Extra `refs/pull/*` refs do not make "refs match the remote" fail. D-022 ("all refs") and BR-08 ("all branches and tags") are consistent, because the second is a subset of the first. A later switch to `--bare` is correctly routed to the owner. See QA-A18 for one usability side effect.
- **D-023:** fork skip, the Pages warning, the README definition, the terminal-close limitation, temp folder plus rename, exit codes, the logout link and no secret scan are each reflected consistently in BR-06/07/08/10/13/19, FR-06/17/24/26/29/32/37 and NFR-05, and match ADR-0003/0006/0008.
- **NFR-05:** the precedence is now complete and exclusive (usage error → cancelled → failure → partial → success). See QA-A20 for the wording and the crash case.

### New findings

| ID | Severity | Item | Problem | Suggested resolution |
|---|---|---|---|---|
| QA-A15 | Minor | Test strategy QA-A02 | Two gaps. (1) The leak test overrides the header scope through a test-only adapter option, and nothing prevents production wiring from reaching that option. (2) A plain-HTTP local server would need the `GIT_ALLOW_PROTOCOL=https` restriction to be relaxed, so the test would no longer exercise the production environment. | Use a TLS test server (`httptest.NewTLSServer`) with `GIT_SSL_CAINFO` pointing to its certificate, and keep `GIT_ALLOW_PROTOCOL=https` unchanged. Make the scope option unexported or test-only, with no environment variable or flag. Add a test that the production constructor scopes the header to `https://github.com/`. |
| QA-A16 | Minor | ADR-0005 item 4 | The revalidation table has no row for 403 that is not a rate limit (insufficient permission) or for other 4xx responses. The "unknown → error" rule keeps this fail-closed, but the reason would be generic, while FR-31 has the reason "insufficient permission". | Add a row: 403 (not rate limit) → `error`, reason "insufficient permission"; other 4xx → `error`. Add both to the contract suite. |
| QA-A17 | Minor | ADR-0003 item 6 (Proposed) | The token is refreshed only before listing, when it has less than 1 h left. Selection plus a long delete-with-copy batch can outlast that, and then a 401 stops the batch under BR-18. That is safe, but the user cannot avoid it. | Also check the expiry once **after confirmation and before the first change**, and refresh there if needed. A refresh changes no repository and does not touch the confirmed set. Resolve this together with PoC-2. |
| QA-A18 | Minor | ADR-0006 item 2, BR-08/FR-29 restore text | A `--mirror` copy has `remote.origin.mirror=true` and contains `refs/pull/*`. If a user later re-publishes from the copy with `git push`/`git push --mirror`, GitHub rejects the hidden pull refs, and mirror semantics can be surprising. | The restore instructions (BR-08, FR-29) give `git clone <copy-path>` for a working copy. If re-publishing is documented, push only branches and tags (`git push <new-remote> --all` and `--tags`). Documentation only. |
| QA-A19 | Minor | BR-17 / FR-34 vs FR-31, ADR-0005 | For a revalidation error, BR-17 and FR-34 say "`failed` with the specific reason", while FR-31, ADR-0005 and the test strategy use one reason: "revalidation could not be completed". A test cannot tell which one is expected. | The PO aligns BR-17 and FR-34: reason "revalidation could not be completed", with the cause (network, server, git) as sanitized detail. 401 and rate limit still go to BR-18. |
| QA-A20 | Minor | NFR-05 wording, ADR-0008 item 3 | (1) "classified by the resulting outcomes (class 3 or 4)" is correct by class number, but it reads like exit codes 3/4, and code 4 means cancelled. (2) The crash handler always exits `1`, while NFR-05 would classify crash outcomes with at least one `succeeded` as partial failure (`3`). | (1) The PO writes "failure (code 1) or partial failure (code 3)". (2) The crash handler calls `Classify` on the outcomes it has built, or the PO adds "a crash is always failure (code 1)" to NFR-05. The owner or PO picks one; QA prefers `Classify`. |
| QA-A21 | Minor | FR-06 README definition | Some edge cases are not stated: `README-old.md` or `README.md.bak`, a directory named `README`, and an empty repository (no default branch). | State it: present when a root **file** has the name `README` or `README.<extension>`, case-insensitive. Otherwise absent, including in an empty repository. Add the three fixtures. |
| QA-A22 | Minor | PoC-2, PoC-3(b) | The login guard is required for E2E and PoC-4 only. If PoC-2 or PoC-3(b) is authorized from the personal account by mistake, a `repo delete_repo` token for that account is created. The PoC calls are read-only, but the token still exists. | Apply the same `GET /user` login check right after each device flow in every PoC. On a mismatch, discard the token and tell the owner to revoke it. |

### Updated verdict

**Approved.** QA-A01..QA-A04 are resolved in the ADRs, the test strategy and the PoC plan, and D-023 is applied consistently. No ADR silently changes approved product behavior: the switch from `--mirror` to `--bare` and the token-expiry fallback are both routed to the owner. QA-A15..QA-A22 are Minor. Close them in the PoCs (QA-A15, QA-A17, QA-A22), in the ADRs (QA-A16, QA-A20(2)) and in the PO text (QA-A18, QA-A19, QA-A20(1), QA-A21, FR-04) before the corresponding feature specs are approved.

## Re-check (round 3)

> 2026-12-06. Re-checked against [D-024, D-028, D-030, D-032 and D-033](../decisions.md), the uncommitted PO amendments (`git diff docs/product`: requirements.md, business-rules.md, mvp.md) and the DEV alignment (`git diff docs/architecture`: ADR-0003, 0005, 0006, 0008, test-strategy.md, poc-plan.md, mvp-architecture-proposal.md) on branch `docs/8-post-poc-amendments`. Document review only: nothing was executed. PoC evidence is taken as relayed in poc-plan.md and Issue #8.

### 1. Amendments vs decisions

| Topic | Product docs | Architecture | Result |
|---|---|---|---|
| Exit codes on crash (D-024) | NFR-05: interruption or crash classified by outcomes, `1` if none succeeded, `3` otherwise, never cancelled; partial report; in-progress repo `unknown`. BR-14 and BR-19 amended | ADR-0008 items 1 and 3: `Classify` on the outcomes, crash before any repository is processed → `1`. Proposal §3.3 and test strategy (QA-A07/QA-A20(2)) aligned | Consistent. QA-A20(1) wording fixed. See QA-A23 (a test is missing) |
| Revalidation error reason (QA-A19) | BR-17 and FR-34: single reason "revalidation could not be completed", cause as sanitized detail; 401 and rate limit go to BR-18/FR-36 | ADR-0005 item 4 (incl. new 403-not-rate-limit and other-4xx row), test strategy QA-A03 table | Consistent |
| `unknown` after ambiguous visibility change (D-032 (3)) | BR-20 exception, FR-38 verification | ADR-0005 item 5 (delete keeps "not applied → failed"), test strategy D-032 row | Consistent |
| 422 "still in progress" (D-032 (2)) | BR-11, FR-19 (exactly one request), FR-31 (other + hint) | ADR-0005 item 5, contract suite, test strategy D-032 row | Consistent |
| Archived skip (D-032 (4)) | BR-13 (c), FR-17 (4-repo fixture, still archived afterwards), BR-Q2 closed, mvp.md risks | ADR-0005 mismatch row (`archived: true` → skipped at revalidation), test strategy D-032 row | Consistent. Reason precedence for combined cases is open (PO-3) |
| `--bare` (D-032 (1)) | FR-24 (no pull-request references), BR-08 (bare clone, restore `git clone <copy-path> <folder>`, re-publish `push --all` then `--tags`), BR-10, FR-29 | ADR-0006 title, context, item 2 and outcome item 5; proposal; test strategy | Consistent. No "mirror" wording left in product docs; remaining mentions in ADR-0006/proposal are historical and labelled |
| Token notices (D-028) | FR-04 (full-access and stays-granted statements, notice and link on upgrade), FR-32 (link and validity notice), FR-33 (refers to FR-04), FR-02/FR-33 (abandoned or expired code = denial) | ADR-0003 items 6–7 and recommendation; test strategy QA-A11 (`expired_token` → `1` at login, `4` during upgrade) | Consistent with D-028. ADR-0003 item 8 not updated, see QA-A25 |
| Windows path limit (D-030 (c)) | FR-26 new case, BR-10 adds "copy path too long" to copy failures | ADR-0006 outcome (c) | Matches D-030, but the product placement is ambiguous (PO-1) and there is no test entry. See QA-A24 |
| ADR-0005 accepted (D-033) | n/a | ADR-0005 status | Consistent |

No silent product-behavior change found: every changed behavior traces to D-024/D-028/D-030/D-032 or to a QA finding (QA-A19, QA-A20(1), QA-A21). The two behaviors not covered by a decision (DEV-1, DEV-2) are flagged as open in ADR-0003 item 6 and in Issue #8, not written in as fact.

### 2. Status of QA-A15..QA-A22

| ID | Status | Evidence |
|---|---|---|
| QA-A15 | Resolved | Test strategy "Keeping the test close to production": TLS server, `GIT_ALLOW_PROTOCOL=https` not relaxed, unexported scope/CA fields, production-constructor scope test; CA passed through RepOps' own `GIT_CONFIG_*` because the D-030 allowlist drops `GIT_SSL_CAINFO` (better than my suggestion) |
| QA-A16 | Resolved | ADR-0005 item 4 new row, contract suite, QA-A03 table. The detail is "insufficient permission", and the reason is the single one from QA-A19. That is an acceptable change from my suggestion |
| QA-A17 | Resolved; one case open | ADR-0003 item 6 pre-execution check, test strategy row. What happens when the rotated pair cannot be stored is open as DEV-1 |
| QA-A18 | Resolved | BR-08 and FR-29 restore and re-publish text; `--bare` removes the mirror config and `refs/pull/*` |
| QA-A19 | Resolved | BR-17, FR-34 |
| QA-A20 | Resolved | (1) NFR-05 wording; (2) D-024, ADR-0008 item 3 |
| QA-A21 | Resolved | FR-06 definition and fixtures (`README-old.md`, `README/` directory, empty repository) |
| QA-A22 | Satisfied as documented | poc-plan.md: guard after each device flow and before every token command in PoC-2 (l. 149, 162–166), PoC-3 (l. 232, 269) and PoC-4 (l. 291, 349); failure case tested offline. Limitation: QA did not re-run the PoCs, so this rests on the relayed logs |

### 3. New findings

| ID | Severity | Item | Problem | Suggested resolution |
|---|---|---|---|---|
| QA-A23 | Minor | ADR-0008 item 3 / Consequences, test strategy QA-A07 row | ADR-0008 adds a testable rule (a crash before any repository is processed exits `1`), but neither the Consequences nor the test strategy list a test for it. Only crashes in the executor are covered. Also, a blank line is missing before "## References" (cosmetic) | Add one test: forced panic during listing or selection → exit `1`, no stack trace, no partial report (nothing to report). Fix the blank line |
| QA-A24 | Minor (blocks the delete-with-copy spec until PO-1 is decided) | FR-26 vs BR-09/BR-10, test strategy | FR-26 says the too-long path is "treated as an unusable folder" (BR-09 meaning: whole batch refused before the preview), and also "repository not deleted" (per repository). BR-10 lists it as a per-repository "local copy failed". A test cannot tell which outcome and exit code to expect. The case is also missing from the ADR-0006 item 6 temp-folder table and from the test strategy | After PO-1, write one outcome into FR-26 and BR-10. Add boundary tests (220 OK, 221 refused before any `git` process starts) to the ADR-0006 table, run on Windows CI |
| QA-A25 | Minor | ADR-0003 item 8 (and item 3) | The logout text is still "the token is not revoked on GitHub". It predates D-028/FR-32 ("already-issued tokens stay valid until they expire or the app is revoked", with the link). Product docs are authoritative, so this is drift, not a conflict | DEV aligns item 8 (and the upgrade notice in item 3) with FR-32/FR-04, or adds a pointer to them |

No Blocker or Major.

### 4. Recommendations on the open points (the owner decides)

- **PO-1 (FR-26 path check timing).** Do both. The main check runs when the folder is validated, before the preview is confirmed: compute the longest temporary path for the confirmed names, and if it is over the limit, refuse the folder (BR-09, exit `1`, nothing copied). Keep a per-repository check at copy time as a fail-closed safety net ("local copy failed", not deleted). The names are known at preview time, the user can pick a shorter folder before anything irreversible happens, and this matches BR-09 "validated before confirmation".
- **PO-2 (crash → remaining `not executed`).** Agree. No request was sent for those repositories, so `not executed` is accurate and fits BR-14 and D-024. Give them a reason (e.g. "internal error") so FR-29's reason-for-every-non-succeeded rule holds, and define it in the feature spec.
- **PO-3 (reason precedence).** One reason per repository, in BR-13 order: "already <visibility>", then "fork: visibility cannot be changed", then "archived". If the repository already has the target visibility, the other reasons do not matter. "Fork" is permanent, so it explains more than "archived". The order is deterministic and easy to test with combined fixtures (fork + archived, fork + already, all three).
- **DEV-1 (refresh succeeded, store failed).** Agree with DEV: no repository processed, all confirmed `not executed` with a clear reason (e.g. "credential could not be saved: log in again"), exit `1`. Additionally: drop the new pair from memory without printing it (NFR-01), and remove or flag the stale stored entry on a best-effort basis so the next run fails cleanly per FR-03. Continuing with an in-memory token would leave the stored credential unusable after the batch, and it adds a path that cannot be tested well.
- **DEV-2 (git 401/403 on pre-delete `ls-remote`).** Align by cause, not by tool. Git 401 or an authentication failure → `CredentialRejected` (BR-18), the same as API 401. Git 403 → "revalidation could not be completed" with the sanitized git message, the same as API non-rate-limit 403. Reason: a 403 does not mean the credential is "invalid, expired or revoked" (BR-18), so the stop reason would mislead the user, and safety is the same either way (fail-closed, not deleted). If DEV cannot reliably tell 401 from 403 in git stderr, stopping the batch is the safer fallback. In that case the owner should accept it explicitly, and FR-36/ADR-0006 item 7 should say so. ADR-0006 item 7 and the test strategy (QA-A05 row, QA-A03 table) need a matching update.

### Verdict (round 3)

**Approved for closing the architecture phase, with conditions.** All five decisions are applied consistently in the product docs and the ADRs. QA-A15..QA-A21 are resolved, and QA-A22 is satisfied as documented. No silent behavior change and no new untestable statement was found, except the FR-26 ambiguity (QA-A24), which is tied to PO-1. QA-A23..QA-A25 are Minor. PO-1..PO-3, DEV-1 and DEV-2 must be decided by the owner, and QA-A24 must be closed, before the delete-with-copy and execution feature specs are approved. QA-A23 and QA-A25 can be fixed during spec work.

## Re-check (round 4)

> 2026-12-06. Re-checked against [D-034](../decisions.md) (including the owner's reservation on item 1), the PO's D-034 amendments in `docs/product/` (FR-17, FR-21, FR-26, FR-29, FR-31, FR-34, FR-36, NFR-05, BR-09, BR-10, BR-13, BR-17, BR-18, BR-19, mvp.md) and the DEV's changes in `docs/architecture/` (ADR-0003, 0005, 0006, 0008, test-strategy.md, poc-plan.md, proposal). Everything is uncommitted on `docs/8-post-poc-amendments` (`git diff`). Document review only: nothing was executed. The DEV's 2026-12-06 git experiments are scratchpad-only and are taken as reported in ADR-0006.

### 1. D-034 applied, and QA-A23..QA-A25

| Item | Product docs | Architecture | Result |
|---|---|---|---|
| D-034(1) path check, with the owner's reservation | BR-09 and FR-21: preventive check before confirmation using the longest selected name, exit `1`, accepted at exactly the limit, "preventive, not a guarantee". BR-10 and FR-26: second check per repository at copy time; a failure during the copy affects only that repository (`failed` "local copy failed", not deleted, the others processed); FR-26 three-repository fixture with exit `3`/`1` | ADR-0006 item 6 has three new rows. A new section, "Windows Path Limit: Rationale", says what is bounded (`$GIT_DIR` of the temp folder), how it was measured (PoC-3 220/221; the 2026-12-06 `--bare` re-check), why it can differ (version, build, non-ASCII), how it is revalidated (boundary test on Windows CI, rerun on any git version change) and why the check is not a guarantee (refs, locks and packs inside the copy). The cause of the 220 value is labelled Hypothesis | Applied. The reservation is respected: "not a guarantee" and "never stops the others" are in BR-09/BR-10/FR-26 and in ADR-0006, and the rationale is documented. See QA-A26 |
| D-034(2) crash → `not executed` "internal error" | BR-19, FR-29 (crash during repository 2 of 4 fixture), FR-31 | ADR-0008 item 3 and Consequences, test strategy | Applied |
| D-034(3) one skip reason, precedence | BR-13, FR-17 (combined fixtures checked: private fork → "already private"; public archived fork → "fork"; private archived fork → "already private") | — (no ADR impact) | Applied, and the fixtures are correct |
| D-034(4) renewed credential not saved | BR-18 "Before execution" paragraph, FR-36 fixture, FR-31 reason "credential could not be saved", NFR-05 class 3 | ADR-0003 item 6, test strategy D-034(4) row (no change request; the new pair never appears in output) | Applied. The discard-from-memory part is in BR-18 ("not kept or shown") and ADR-0003 |
| D-034(5) git errors by cause | BR-17, BR-18, FR-34 (git 403 on pre-delete check → per repository), FR-36 (git 401 fixture) | ADR-0006 item 7 (classification table, stderr patterns, evidence and limits, fallback); test strategy QA-A03 table and the 401/403 split row | Applied. The split is openly labelled "pending owner acceptance", and the fallback is written as D-034(5) requires |
| QA-A23 | — | ADR-0008 Consequences, test strategy QA-A23 row, blank line fixed | **Closed** (see QA-A28 for one boundary) |
| QA-A24 | FR-21, FR-26, BR-09, BR-10 now give one outcome per phase | ADR-0006 item 6 rows, test strategy D-034(1) row (boundary, preventive, per-repository, during-copy, non-ASCII) | **Closed** (see QA-A26 for the unit) |
| QA-A25 | — | ADR-0003 items 3 and 8 now carry the D-028 notice and point to FR-04/FR-32 | **Closed** |

No silent behavior change: every changed behavior traces to D-034 and is labelled "Amended by D-034". The one DEV reading beyond D-034's wording (git 403 during the copy, point (b) below) is labelled in ADR-0006 item 7 as a DEV reading.

### 2. New findings

| ID | Severity | Item | Problem | Suggested resolution |
|---|---|---|---|---|
| QA-A26 | Minor | ADR-0006 path-limit rationale, FR-21/FR-26 boundary | The **unit** of the 220 limit is open: the spike counts UTF-16 code units, and git may count UTF-8 bytes. FR-21 requires "at exactly the limit, accepted", which cannot be tested for a non-ASCII destination until the unit is fixed. Also, ADR-0006 PoC-3 outcome row (c) still says "fails as FR-26 'unusable folder'". It is marked "check placement per D-034(1)", but the wording conflicts with the new per-repository outcome | DEV fixes the unit before implementing the copy: count **UTF-8 bytes of the absolute temp path** (the more conservative count) until the non-ASCII measurement says otherwise, and state it in ADR-0006. Reword row (c) to point to item 6 |
| QA-A27 | Minor | ADR-0006 items 3 and 7 | `LC_ALL=C` and an empty `LANGUAGE` are introduced in item 7's prose. They are missing from item 3, the mandatory environment table (D-022, D-030 allowlist), which is what implementers and reviewers check | Add both rows to the item 3 table, labelled as the DEV proposal pending (a). Add a ref-comparison fixture with a non-ASCII branch or tag name, run with `LC_ALL=C`, to show that the change does not affect BR-10 verification |
| QA-A28 | Minor | ADR-0008 item 3 vs NFR-05 | "Outside execution (before any repository is processed) → `1`, no partial report" leaves a gap. A crash **after confirmation but before the first repository** (e.g. during the pre-execution refresh) can be read as "outside execution" (no report) or as "during execution" (report with all `not executed` "internal error"). The exit code is `1` either way. Only the report differs | DEV states the boundary: from the moment the confirmation is accepted, the partial report is shown (all `not executed` "internal error" if none started). Add one test case at that boundary |

No Blocker or Major. None of the three changes product behavior. All three must be closed before the delete-with-copy implementation (QA-A26, QA-A27) and the execution spec (QA-A28). They do not block closing the architecture phase.

### 3. Recommendations on the DEV points (the owner decides)

**(a) git 401 vs 403 split based on stderr text.** **Guard adequate; recommend accepting it, with three additions.** Why the risk is acceptable: a wrong classification can never cause a deletion. Unrecognized output or both patterns → per-repository fail-closed. A 401 that is missed is caught at the next repository's API revalidation, which returns 401 → BR-18 stop. The worst cases are a misleading reason or one extra per-repository failure. Additions:
1. Make the locale test real. The Windows build printed English even under `pt_BR`, so that test proves nothing about translations. On Linux CI, install a git build with translations and run with a translated locale (e.g. `LANG=de_DE.UTF-8`) to show that `LC_ALL=C` keeps the patterns.
2. Before implementation, and with owner approval, run one read-only live check against github.com on the machine account: `ls-remote` with an invalid token, to confirm the 401 pattern. A 403 cannot easily be produced live, so local evidence is accepted for it.
3. The pattern tests pin and record the git version they ran with. A change in the minimum version, or in the CI runner's version, triggers a rerun, as the DEV proposes.

**`LC_ALL=C` in the git child: acceptable.** git treats ref names and paths as bytes, so the locale only changes messages and quoting in messages. RepOps output is English (D-010/CLAUDE.md). Condition: QA-A27 (put it in the item 3 table, and add a non-ASCII ref fixture).

**(b) git 403 during the copy → "local copy failed", per repository, batch continues.** **Consistent; recommend accepting it, with an explicit owner acknowledgement.**
- BR-10: "any other result" of the copy is a copy failure with reason "local copy failed", and the repository is not deleted.
- BR-18 and FR-36: only a rejected credential (git 401) and rate limits stop the batch, so a 403 must not.
- BR-17 and FR-34: they cover the revalidation checks. The API revalidation just before the copy has already passed, so a 403 in the clone is a copy error, not a revalidation error.
- D-034(5): its literal text ("git 403 → revalidation could not be completed") only fits the pre-delete check. The spirit (classify by cause, per repository, batch continues) is kept.

No product text change is needed. To avoid a later reading that this deviates from D-034(5), the owner should acknowledge the mapping (e.g. as a note on D-034 or in the Issue).

Side note (not a finding): in ADR-0006 item 7, a git 404 on the pre-delete check is "revalidation could not be completed", while an API 404 is "changed since preview". Both fail closed. A git 404 can also mean missing access, so the more cautious reason is acceptable.

### Verdict (round 4)

**Approved: the architecture phase can be closed.** D-034 (1)–(5) is applied consistently in the product docs and the ADRs, and the owner's reservation on item 1 is reflected in both. QA-A23, QA-A24 and QA-A25 are closed. QA-A15..QA-A22 stay as recorded in round 3. QA-A26..QA-A28 are Minor and go to the DEV before the delete-with-copy implementation and the execution spec. Points (a) and (b) need the owner's acceptance; QA recommends accepting both with the additions above. Approval of the phase itself is the owner's.

## Re-check (round 5)

> 2026-12-06. Final consistency pass before the owner's review and the PR. Checked against [D-035, D-036 and D-037](../decisions.md), the current product rows (BR-09/10/11/13/14/17/18/19, FR-17/19/21/26/28/29/30/31/34/35/36/38, NFR-05) and the current ADR-0005 (items 2, 4, 4a, 5, 8), ADR-0006 (items 3, 6, 7a–7e, the path-limit rationale and outcome row (c)), ADR-0008 (items 3–4, Consequences) and test-strategy.md. Everything is uncommitted on `docs/8-post-poc-amendments`. Document review only: nothing was executed.

### 1. QA-A26..QA-A28 per D-035

| ID | Evidence | Status |
|---|---|---|
| QA-A26 | BR-09 ("here and in BR-10") and FR-21 count UTF-8 bytes and call it a "conservative RepOps policy that does not exactly represent the Windows Unicode path limit", which is the owner's reservation. FR-21 has a byte-boundary and a non-ASCII fixture. ADR-0006 item 6 and the rationale ("Unit: UTF-8 bytes of the absolute temp path") explain why the count is conservative: for every character, UTF-8 bytes ≥ UTF-16 code units, which is correct. Outcome row (c) now says "placement superseded by D-034(1)". The test strategy has the 2/3/4-byte boundary | **Closed** |
| QA-A27 | ADR-0006 item 3 table: `LC_ALL=C`, empty `LANGUAGE` (Accepted, D-035). Test strategy: a QA-A27 row with a non-ASCII ref fixture, and safeguard 1 with a control run that proves the translated-locale test is real | **Closed** |
| QA-A28 | BR-19, FR-29, FR-30, NFR-05 and ADR-0008 item 3 all say: the report phase starts when the confirmation is accepted; the report is shown even if no repository was processed; before confirmation there is a short error and no report; execution failures are kept separate from `not executed` (per repository and in the totals). ADR-0008 item 4 and BR-19 limit the guarantee to failures RepOps can handle, not abrupt termination, which is the owner's reservation. Tests: ADR-0008 Consequences and the test-strategy QA-A23/QA-A28 row | **Closed** |

### 2. D-036 / D-037 on the git and API paths

| Aspect | Product | ADR | Result |
|---|---|---|---|
| 401/403 split with three safeguards (D-036(a)) | BR-17, FR-36 (git 401 = credential rejected) | ADR-0006 7a/7b/7e (patterns; `remote:` lines never matched); test strategy: safeguards 1–3, the live check marked "needs owner approval" (D-037) | Consistent |
| Classifier does not assume 401/403; conservative unknown (D-036(a)) | BR-10, BR-17, FR-34: never deleted, never `succeeded`, "unclassified git failure: …" | ADR-0006 7a `Unclassified` row (both patterns, no stderr, crash, unexpected exit) | Consistent |
| Repository-specific 403 → per repository, specific detail kept; remote never merged with local (D-036(b), D-037(1)) | BR-10, BR-17, FR-26 four-repository detail fixture, FR-34 | ADR-0006 7a/7c; ADR-0005 4a row 5 | Consistent (detail format, see QA-A30) |
| Global 403 → "access restricted by GitHub"; scope removed → "insufficient permission" (D-037(2)(3)) | BR-18, FR-28, FR-31, FR-36 (fixtures for both) | ADR-0006 7c, ADR-0005 4a rows 2 and 4, item 8 types | Consistent. The API path is covered too; see QA-A31 |
| Probes are not retries (D-037(4)) | BR-11, FR-35 (403 fixtures: read-only checks only) | ADR-0005 items 2 and 4a, ADR-0006 7c; request counts asserted in the test strategy | Consistent; the API-path probe goes beyond D-037(4)'s wording (QA-A31) |
| No stop on repeated unclassified failures (D-037(5)) | BR-11, FR-36 fixture (1–3 unclassified, 4–5 processed) | ADR-0006 7d; test strategy (c) | Consistent |
| One outcome and one reason per repository (BR-14) | Every path ends in exactly one `failed`/`not executed` reason with an optional detail; the stopping repository gets the stop reason, and the rest get `not executed` with the same reason | ADR-0005 4a "first match wins"; ADR-0006 7a "first match wins" | Consistent, except the archived race (QA-A29) |
| Skip precedence | BR-13, FR-17 unchanged from round 4; at revalidation through the ADR-0005 `mismatch` row | — | Consistent |
| Stop reasons | Four in BR-18, FR-28, FR-31 and FR-36 (credential rejected, rate limit reached, access restricted by GitHub, insufficient permission), plus "credential could not be saved" before execution | Same in ADR-0003 item 6, ADR-0005 4a, ADR-0006 7c | Consistent |

No contradiction found between the BR/FR rows and ADR-0005/0006/0008 beyond QA-A29. Every new behavior is labelled D-035/D-036/D-037.

### 3. New findings

| ID | Severity | Item | Problem | Suggested resolution |
|---|---|---|---|---|
| QA-A29 | Minor | BR-18 and FR-31 vs BR-13, FR-17, ADR-0005 4a row 3 | BR-18 and FR-31 say that a change request refused with 403 "for that repository only" is `failed` "remote authorization refused (HTTP 403)". The archived race (a PATCH 403 "Repository was archived so is read-only.") is also a repository-specific 403, but BR-13, FR-17 and ADR-0005 4a row 3 report it as "other" with GitHub's message, with no probe. Two product rules give different reasons for the same response. The ADR's ordering resolves it, but the product text does not say which rule wins | PO adds "except an archived refusal (BR-13)" to the BR-18 sentence and to the FR-31 entry. Optionally state that if GitHub's archived text changes, the response falls through to the probe and is reported as "remote authorization refused (HTTP 403)" with GitHub's message (still per repository, safe) |
| QA-A30 | Minor | BR-10, BR-17, FR-26 vs ADR-0006 7a/7c, test strategy | Two gaps make exact-string tests ambiguous. (1) Format: product lists the detail as "remote authorization refused (HTTP 403)", while ADR-0006 7c writes "remote authorization refused (HTTP 403): <sanitized git and GitHub message>". The RepOps pre-check detail ("detail names the check") has no product string at all, yet the test strategy's "distinct report reasons" fixture expects it. (2) Two levels: "remote authorization refused (HTTP 403)" is an outcome **reason** for change requests (BR-18, FR-31) and a **detail** under "local copy failed" / "revalidation could not be completed". "network error" is likewise both a reason and a detail prefix. The meaning is the same in both places, so this is acceptable, but only if the report shows the reason and the detail as separate fields | PO (or the execution feature spec) states that each entry shows the reason and an optional detail as separate fields, and that a listed detail may be followed by ": <sanitized message>". It also names the pre-check details (e.g. "local file system error: path too long", "local file system error: invalid folder name"), or confirms that they reuse "local file system error: …". Tests then assert reason and detail separately |
| QA-A31 | Minor (owner confirmation) | ADR-0005 4a, BR-11, FR-35 vs D-037(4) | D-037(4) approves read-only probes "after a **git** 403". ADR-0005 4a, BR-11 and FR-35 extend the same probe, and the resulting batch stops, to **every non-rate-limit API 403** (revalidation GET, PATCH, DELETE). The stop reasons themselves are approved generically (D-037(2)(3)), and the extension follows D-036(b)'s principle ("wherever the failure is seen"). Still, it changes what a revalidation 403 does: in round 3 it failed one repository, and now it can stop the batch. That is a product-visible change that no decision row names. It is labelled as DEV design, so it is not silent | The owner confirms the API-path probe together with the pending wording choice (one line in D-037 or a new row). No text change needed if confirmed |

No Blocker or Major. No untestable statement found: each new rule has a fixture in FR-17/FR-21/FR-26/FR-29/FR-34/FR-35/FR-36 or a test-strategy row with request counts.

### 4. Opinion on the pending wording choice

**QA agrees:** a repository-specific 403 on a change request → `failed` "remote authorization refused (HTTP 403)" with GitHub's sanitized message as detail, and "insufficient permission" reserved for the BR-18 stop. Reasons:

1. Each reason string keeps a single meaning. "Insufficient permission" would otherwise mean "the batch stopped, reconnect or re-grant" in one place and "this one repository was refused" in another, which is the kind of overlap QA-A19 removed.
2. It matches the git path, which uses the same text as a detail for the same cause, and the API revalidation path.
3. It is testable as written: FR-31 already asserts "never shows 'insufficient permission'" for the repository-specific case.

Conditions: QA-A29 (archived exception) and QA-A30 (reason/detail fields). The text is technical, but GitHub's message in the detail gives the user the actual cause.

### Final verdict (round 5)

**Approved: the architecture phase can be closed**, subject to the owner's review. D-035, D-036 and D-037 are applied consistently in the product docs and the ADRs, on both the git and the API paths. QA-A26, QA-A27 and QA-A28 are closed, with the owner's reservations reflected. QA-A29 and QA-A30 are Minor text fixes for the PO; they can go into this PR, or must be fixed before the execution feature spec is approved. QA-A31 needs only the owner's confirmation, which can be given together with the pending wording choice. QA has no objection to opening the PR once the owner confirms.
