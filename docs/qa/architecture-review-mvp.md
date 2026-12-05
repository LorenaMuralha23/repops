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
