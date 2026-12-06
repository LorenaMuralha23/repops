# MVP Architecture Proposal

> **Status: Approved direction (D-022/D-023), 2026-12-05.** The owner chose among the options below. Binding decisions are recorded in the [ADRs](adr/) and in [decisions.md](../decisions.md). This document keeps the analysis and evidence. Where the two disagree, the ADRs win. Author: DEV, Issue [#8](https://github.com/LorenaMuralha23/repops/issues/8).
> Inputs: [requirements.md](../product/requirements.md), [business-rules.md](../product/business-rules.md), [mvp.md](../product/mvp.md) (amended by D-022/D-023), [decisions.md](../decisions.md), [QA architecture review](../qa/architecture-review-mvp.md).
> Evidence: official docs (linked) and read-only checks run on 2026-12-05 (`gh api` GETs and GraphQL queries against the RepOps repository and public organizations). No write call was made to any repository.
> Follow-ups: [ADRs](adr/) · [test strategy](test-strategy.md) · [PoC plan](poc-plan.md).

Labels used: **Verified** (checked in official docs or by a read-only call), **Approved decision** (D-022/D-023), **Suggestion** (DEV proposal, not decided), **Open question** (needs a PoC or the owner).

## 0. Owner decisions (D-022, D-023)

| Item | Chosen | ADR |
|---|---|---|
| OD-1 Language | **Go**. Java 25 was considered and not chosen | [0001](adr/0001-language-and-runtime.md) |
| Architecture style | Lightweight ports-and-adapters, single module | [0002](adr/0002-architecture-style.md) |
| OD-2/OD-3 Auth | OAuth App + device flow, classic scopes: `repo` at login, `delete_repo` on first delete | [0003](adr/0003-github-authentication.md) |
| OD-4 No keyring | Fail with a clear message; no plaintext fallback | [0004](adr/0004-credential-storage.md) |
| OD-5 Local copy | Bare clone via system `git` (D-032; was bare mirror) | [0006](adr/0006-local-copy-system-git.md) |
| OD-6 Partial folder | Temporary folder, renamed after verification | [0006](adr/0006-local-copy-system-git.md) |
| OD-7 Forks | Skipped on visibility change (BR-13) | Product (D-023) |
| OD-8 README | Root-level `README*`, case-insensitive (FR-06) | Product (D-023) |
| OD-9 Secret scan | None in the MVP (BR-07 stays) | Product (D-023) |
| OD-10 E2E | **Dedicated machine account only** (QA-A04), never the owner's personal account | [test strategy](test-strategy.md) |
| OD-11 Binaries | Unsigned, with checksums and free build attestations | [0009](adr/0009-distribution-and-packaging.md) |
| OD-12 Exit codes | 0 success, 1 failure, 2 usage error, 3 partial failure, 4 cancelled (NFR-05) | [0008](adr/0008-exit-status-codes.md) |

## 1. Key technical drivers

| # | Driver | From | Why it shapes the architecture |
|---|---|---|---|
| T1 | Interactive multi-select list with name filter, a counter, persistent selection, ≥150 entries | FR-09..FR-14, NFR-09 | Needs a raw-mode terminal UI. This is the main ecosystem risk |
| T2 | Windows, macOS and Linux | NFR-03 | Terminal handling, keychain, file names (`CON`, `aux`), signals and packaging differ per OS |
| T3 | Secure OS credential storage, no plaintext | NFR-01, BR-15, FR-32 | Needs native keychain access on 3 OSes and a policy for machines without one |
| T4 | GitHub auth, least privilege, delete permission only on first use | FR-01..FR-04, FR-33 | Limits the token type (see TQ-2) |
| T5 | Local copy with all branches and tags, ref verification, no token in `.git/config` | FR-24..FR-26, BR-10, NFR-01 | Choice between system `git` and a library |
| T6 | Executed set = confirmed set, revalidation by stable ID | BR-17, FR-34 | Needs an immutable confirmed set and a per-repository revalidation step |
| T7 | No automatic retry; ambiguous results checked once | FR-35, BR-20 | Rules out HTTP clients or SDKs that retry, or follow redirects on writes, by default |
| T8 | Batch-stopping failures (credential rejected, rate limit) | BR-18, FR-36, NFR-06 | Needs typed errors from the GitHub adapter and a batch state machine |
| T9 | Interruption: no new repository starts, no delete without a verified copy | BR-19, FR-37, TQ-3 | Needs cooperative cancellation and step ordering that stays safe if the process is killed |
| T10 | Outcomes, totals and exit status classes | BR-14, FR-29, FR-30, NFR-05 | Pure functions in the core; easy to test exhaustively |
| T11 | Sanitize untrusted text (C0/C1, ESC, bidi) | NFR-08 | One sanitizer applied at every display boundary |
| T12 | Pagination (≥150), listing all-or-nothing | FR-05, FR-40 | Listing loads every page before showing anything |
| T13 | Zero cost, no data sent anywhere but GitHub | NFR-07, NFR-10, D-007 | Rules out telemetry exporters and paid signing or hosting |

## 2. Technology evaluation

### 2.1 Language and runtime: Java 25 vs Go

Both are free and open source, and the owner knows both. Scores: 3 = strong fit, 2 = workable with known effort, 1 = significant risk.

| Driver | Java 25 | Go (current stable) |
|---|---|---|
| T1 Multi-select TUI with filter | **1–2.** No off-the-shelf widget covers FR-09..FR-14 together (§2.3). Likely a custom widget (~300–500 LOC) on JLine | **2–3.** Bubble Tea and bubbles (MIT) are mature. `huh` MultiSelect has `Filterable`, `Limit`, `Height` and `Validate`. Exact FR-10 semantics (substring, not fuzzy) and the counter may still need a small custom model |
| T2 Cross-OS distribution | **2.** Either users install a JDK 25, or we ship a `jlink` runtime per OS (~40–60 MB) or a GraalVM native image per OS. Native images are built per OS on a CI matrix; Windows needs Visual Studio + MSVC ([GraalVM Windows](https://www.graalvm.org/latest/getting-started/windows/)) | **3.** One static binary per OS/arch, cross-compiled from any machine (`GOOS`/`GOARCH`) |
| T3 Keychain | **1–2.** `java-keyring` (BSD, JNA, one 1.0.x release, maintenance unclear), or hand-written FFM bindings to WinCred, macOS Security and libsecret (educational, but real effort and risk) | **3.** `zalando/go-keyring` (MIT). Backends: Windows Credential Manager, macOS `/usr/bin/security`, Linux Secret Service. The GitHub CLI uses it |
| T5 System `git` | 3 (`ProcessBuilder`) | 3 (`os/exec`) |
| T6–T11 Core logic | 3. Records, sealed interfaces and pattern matching fit outcomes and exit classes well | 3. Plain structs and table-driven tests |
| HTTP control (no retry, no redirect on writes) | 3. `java.net.http.HttpClient` does not follow redirects by default (`Redirect.NEVER`) | 3. `net/http` **follows 307 on DELETE/PATCH by default**, so `CheckRedirect` must be set (a known pitfall; testable) |
| Startup | 2. About 0.3–0.6 s on the JVM; fine for an interactive tool | 3 |
| Increment 2 (AI) | 3. Spring AI (multi-provider, Ollama), official MCP Java SDK | 2–3. Official OpenAI and Anthropic Go SDKs, Ollama client, official MCP Go SDK; no Spring AI equivalent |
| Owner learning | Modern Java (records, sealed types, FFM, jlink/GraalVM), close to the owner's Java backend work. Spring itself is barely used by an MVP CLI | Go CLI and release engineering. The owner already knows Go, so there is less new language learning |
| Portfolio | Distinctive (a Java CLI with a polished TUI), but more of the effort goes into packaging, not product | Idiomatic: most mainstream GitHub CLIs, `gh` included, are Go |
| Local toolchain today | Installed (JDK 25.0.5). Maven needed (wrapper) | Go **not installed** (free install needed) |

**Approved decision (D-022): Go.** It lowers risk on the three hardest drivers (T1, T2, T3). Java 25 was viable (Picocli + JLine 4 + `jlink`) but was **considered and not chosen**. The Java columns below are kept as a record of the evaluation.

### 2.2 Component choices per ecosystem

| Concern | Java 25 (considered, not chosen) | Go (chosen) | Notes |
|---|---|---|---|
| CLI framework | **Picocli** (Apache-2.0, mature, no transitive deps, GraalVM codegen, exit-code mapping) | **stdlib `flag`** plus a small subcommand switch; Cobra (Apache-2.0) only if commands grow | The MVP has ~4 subcommands and no bulk flags (NFR-11) |
| TUI | JLine 4 (BSD-3) custom widget (§2.3) | Bubble Tea custom model, or `huh` MultiSelect if PoC-1 shows it meets FR-10..FR-13 | — |
| Keychain | `java-keyring` (after PoC) or FFM bindings | `zalando/go-keyring` | No plaintext fallback (OD-4) |
| GitHub API | `java.net.http` + Jackson (Apache-2.0) | `net/http` + `encoding/json` | Plain HTTP client chosen in §2.4 |
| Local copy | System `git` via process | System `git` via process | §2.5 |
| Tests | JUnit 5, AssertJ, WireMock (all Apache-2.0/EPL-2.0) | stdlib `testing`, `httptest` | Fakes over mocking libraries for ports |
| Build | Maven + Maven Wrapper (`mvnw`, no global install) | Go toolchain | Gradle adds no benefit here |
| Packaging | `jlink` image per OS via JReleaser (Apache-2.0) on a CI matrix; native image later | GoReleaser OSS (MIT) | §5.2 |

All listed tools are free and open source; none needs billing.

### 2.3 Interactive TUI options

Go is chosen. The final Go library choice is pending PoC-1 ([ADR-0007](adr/0007-interactive-selection-ui.md)).

| Option | Ecosystem | License / maturity | Fit for FR-09..FR-14 | Verdict |
|---|---|---|---|---|
| JLine 4 low-level (raw terminal, `Display`, key bindings) + custom widget | Java | BSD-3, very mature (Maven, Groovy). JLine 4 needs Java 11+; FFM terminal provider on JDK 22+, so no JNI/JNA ([jline3](https://github.com/jline/jline3)) | Full control over filter, persistent selection, counter, no-match message, empty-selection block | Best Java option (Java not chosen) |
| `jline-prompt` `CheckboxBuilder` | Java | BSD-3. Checkbox with pagination. Type-ahead filter exists only as a separate search prompt ([docs](https://jline.org/docs/modules/prompt)) | Filter combined with checkbox not documented, so FR-10/FR-11 are not met out of the box | Reject (unless a PoC proves otherwise) |
| `jline-console-ui` | Java | Deprecated by JLine | — | Reject |
| Spring Shell 4 `MultiItemSelector` | Java | Apache-2.0, stable 4.0.x. Items implement `Matchable` (filtering) and render through templates ([docs](https://docs.spring.io/spring-shell/reference/components/ui/multiselect.html)) | Plausible, but counter, no-match message and selection persistence are undocumented. Pulls in Spring Boot | Reject for MVP (weight vs benefit) |
| TamboUI | Java | Announced Feb 2026, 0.x. The authors say "APIs are still unstable" ([announcement](https://melix.github.io/blog/2026/02/17-announcing-tamboui.html)). GraalVM-compatible, picocli adapter | Good primitives, young | Reject as a foundation now; revisit later |
| Lanterna | Java | LGPL-3.0, windowing toolkit | Heavier, older model | Reject |
| Bubble Tea + bubbles/list | Go | MIT, very mature. The list filter is fuzzy by default; a custom filter function is supported | Full control | Candidate (PoC-1) |
| `huh` MultiSelect | Go | MIT, v2 at `charm.land/huh/v2`. Methods include `Filterable`, `Limit`, `Height`, `Validate` ([pkg](https://pkg.go.dev/github.com/charmbracelet/huh#MultiSelect)) | Probably close. Exact semantics need PoC-1 | Candidate (PoC-1) |

### 2.4 GitHub API client: library vs plain HTTP

| Option | Pros | Cons | Verdict |
|---|---|---|---|
| Plain HTTP client + JSON | Full control of redirects (T6), no retries (T7), rate-limit headers (T8), timeouts (BR-20), message sanitizing. Only ~7 calls are needed | We write a few DTOs | **Recommended** |
| `org.kohsuke:github-api` (Java, MIT) | Mature, typed | Its rate-limit and abuse handlers wait and retry by default (would need disabling for FR-35). No GraphQL. Reflection-heavy | Reject |
| `google/go-github` (Go, BSD-3) | Mature, typed errors, no auto-retry | GraphQL needs a second library. `net/http` redirect handling still applies | Acceptable alternative if Go |

**API usage (Verified):**

| Purpose | Call | Notes |
|---|---|---|
| Who am I, granted scopes | `GET /user` | `X-OAuth-Scopes` response header lists granted scopes ([scopes](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps)). `public_repos` + `owned_private_repos` give the FR-05 count |
| Listing | GraphQL `viewer.repositories(ownerAffiliations: OWNER, first: 100, after:)` with `databaseId`, `nameWithOwner`, `visibility`, `isFork`, `isArchived`, `pushedAt`, `description` and the README check | **Measured: 1 rate-limit point per 100-repository page**, README check included (see README cost in §4) |
| Revalidation | `GET /repos/{owner}/{repo}`, **without following redirects** | A 301 means a rename or transfer, so "changed since preview" |
| Visibility change | `PATCH /repos/{owner}/{repo}` `{"visibility": ...}` | Fine-grained permission: Administration write ([permissions](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens)) |
| Delete | `DELETE /repos/{owner}/{repo}` | Requires admin access; classic/OAuth tokens need `delete_repo` ([repos API](https://docs.github.com/en/rest/repos/repos?apiVersion=2022-11-28#delete-a-repository)) |
| Remote refs (BR-10, BR-17) | `git ls-remote --heads --tags` | Same auth path as the copy |

Pacing: requests are serial. Wait at least 1 s between mutating requests ([best practices](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)). Secondary limits: 80 content-generating requests/min and 500/h ([rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)). Since a rate limit stops the batch (D-020), pacing matters for usability: 150 deletions take at least about 2.5 min.

### 2.5 Local copy: system `git` vs JGit

| Option | Pros | Cons | Verdict |
|---|---|---|---|
| System `git` (≥ 2.32) | Reference implementation, fast, handles any repository. Auth is injected through `GIT_CONFIG_COUNT`/`GIT_CONFIG_KEY_n`/`GIT_CONFIG_VALUE_n` env vars (a URL-scoped `http.extraHeader`), so the token is neither on the command line nor in `.git/config` | Prerequisite on the user's machine. Process handling and stderr parsing | **Chosen (D-022)** |
| JGit (EDL-1.0) | No external prerequisite | Large dependency, slower on big repositories, native-image friction, separate LFS module, Java only | Reject |

**Approved decision (D-022/D-023, amended by D-032):** bare clone (`--bare`, was bare mirror) into a temporary folder, verified, then renamed. The isolated child-process environment (QA-A01), the minimum version 2.32 and the folder rules (QA-A13) are in [ADR-0006](adr/0006-local-copy-system-git.md).

### 2.6 Other candidates

| Candidate | Verdict | Reason |
|---|---|---|
| Spring Boot (non-web) | **Excluded (D-022)** | Java was not chosen. Even on the Java path, DI for ~20 classes was not justified |
| GraalVM Native Image | **Not applicable** (Go chosen; excluded by D-022) | It would only have mattered on the Java path |
| SQLite / any persistence | **Reject** | No approved requirement persists data. Operation history is out of scope; the token lives in the OS keychain. No cache is needed |
| OpenTelemetry | **Reject** | There is no collector, and exporting telemetry would break NFR-10 (data goes only to GitHub) |
| MCP, Spring AI | **Not in MVP** | NFR-07 / BR-16: the MVP has no AI. Evaluate in increment 2 |
| GitHub Actions CI | **Later** | Free for public repositories (standard runners). Set up once code exists (D-016). A Windows/macOS/Linux matrix covers NFR-03 |

## 3. Architecture

### 3.1 Alternatives

| | A. Simple layered | B. Lightweight ports-and-adapters | C. Full hexagonal / clean |
|---|---|---|---|
| Shape | `cli → service → concrete GitHub/git/keychain clients` | Pure `core` (rules, batch engine) depends on 3 small interfaces; adapters implement them; `cli` drives `core` | Use-case classes per operation, DTO mapping per layer, multiple modules |
| D-010 (rules independent of CLI) | Partly. Services stay free of CLI code, but concrete clients leak into rules | Yes | Yes |
| Testability of BR-17..BR-20 | Through HTTP stubs only (slower, indirect) | Core tested with in-memory fakes; adapters tested separately | Same as B |
| Speculative abstraction | None | **Low.** Each interface has two real implementations now (production + test fake) | High: layers with no current need |
| Effort | Lowest | Low | High |

**Approved decision (D-022): B** ([ADR-0002](adr/0002-architecture-style.md)). Single deployable, single build module, package boundaries only. There are exactly three ports, each justified by a test double used today:

| Port | Production adapter | Test double | Reason |
|---|---|---|---|
| `GitHubGateway` | REST/GraphQL HTTP client | In-memory fake with scripted state changes and failures | FR-34/36/38 scenarios |
| `LocalCopier` | System `git` | Fake with forced failures and a ref mismatch | FR-25/26, BR-10 |
| `CredentialStore` | OS keychain | In-memory map | FR-32, NFR-01 |

The TUI is **not** a port: `cli` calls `core`, never the reverse. Console I/O stays in `cli`.

### 3.2 Package sketch (language-neutral)

```
repops/
  app/          main, wiring of adapters, signal handler -> CancellationToken
  cli/          subcommands, selection TUI, preview/confirmation prompts, report rendering, exit code mapping
  core/
    model/      RepoSnapshot(id, fullName, ownerLogin, visibility, isFork, isArchived, pushedAt, hasReadme)
    selection/  Selection (toggle, filter view; filter never mutates the selection), validation
    plan/       Operation (ChangeVisibility(target) | Delete(copyMode, folder)), Eligibility, Preview, Confirmation parsing (BR-04)
    exec/       ConfirmedSet, BatchExecutor, Revalidator, Outcome, StopReason, BatchReport
    status/     ExitStatus classifier (NFR-05)
    text/       Sanitizer (NFR-08), reserved file-name rules (FR-26)
    ports/      GitHubGateway, LocalCopier, CredentialStore + typed errors
  adapters/
    github/     HTTP client (no retry; no redirect following on writes or revalidation), GraphQL listing, error mapping
    gitcopy/    git process runner (isolated env, URL-scoped auth header, bare clone, ref verification, temp folder + rename)
    keychain/   OS credential store
```

Go layout: `cmd/repops` + `internal/...` (see ADR-0002).

### 3.3 How the key rules map onto it

| Rule | Mapping |
|---|---|
| BR-17 confirmed-set binding | `ConfirmedSet` is immutable. It can only be built from a `Preview` plus a successful `Confirmation` (the factory takes both). It holds `RepoSnapshot`s keyed by stable `id`. `BatchExecutor` iterates only over it; nothing re-resolves names. `Revalidator` runs before each copy, before each delete and before each visibility change. It compares `id`, `full_name` (a redirect counts as a mismatch), ownership, eligibility, fork and visibility, and for delete-with-copy the remote refs against the copy. The result is **tri-state** (`match`/`mismatch`/`error`), and only `match` proceeds (QA-A03, [ADR-0005](adr/0005-github-api-access.md)) |
| BR-14 outcomes | Sealed type / tagged struct: `Succeeded(copyPath?)`, `Skipped(reason)`, `Failed(reason, copyPath?)`, `NotExecuted(reason, resetAt?)`, `Unknown(hint)`. Exactly one per selected repository (enforced by the report builder) |
| BR-18 batch stop | Gateway returns typed `CredentialRejected` / `RateLimited(resetAt)`. The executor records `Failed` for the current repository, then marks the rest `NotExecuted` with the same reason |
| BR-19 interruption | The signal handler sets `CancellationToken`. The executor checks it before each step; a running `git` process is terminated and its copy is `Failed` (incomplete) |
| BR-20 ambiguity | Gateway distinguishes "sent, no response" (timeout/IO after send) from "not sent". The executor then does one read-only state check: `Succeeded` / `Failed` / `Unknown` |
| FR-35 no retry | No retry code path exists. The adapter test asserts exactly one change request per repository |
| NFR-05 exit status | `ExitStatus.classify(phase, outcomes)` is a pure function. **Approved (D-023):** `0` success, `1` failure, `2` usage error, `3` partial failure, `4` cancelled. A top-level crash handler shows the partial report and classifies panics by the outcomes reached, `1` or `3` (QA-A07, D-024, [ADR-0008](adr/0008-exit-status-codes.md)) |
| NFR-08 | `core/text` produces a `SafeText` type, which is the only text type the `cli` renderers accept. It covers repository metadata, GitHub messages and `git` stderr (QA-A08) |

### 3.4 CLI organization (Suggestion, for the per-feature specs)

`repops login` · `repops logout` · `repops visibility` · `repops delete`. The last two each run list → select → (target/copy choice) → preview → confirm → execute → report. There are no flags that skip selection or confirmation (NFR-11).

## 4. Answers to the open technical questions

| ID | Answer | Evidence | Product change? |
|---|---|---|---|
| **TQ-1** Bind writes to the stable ID? | **No, not with documented APIs.** REST update and delete are addressed by `owner/repo` only. GraphQL has **no delete mutation**, and `UpdateRepositoryInput` has **no visibility field** (verified by schema introspection). `GET /repositories/{id}` works (verified), but writes by ID are undocumented, so we will not rely on them. Conditional requests (`If-Match`) are not supported for unsafe methods. Mitigation: revalidate immediately before the write, never follow redirects on writes (a 307 on PATCH/DELETE means "changed since preview", and the request is not re-sent), and compare `id` + `full_name`. The residual window is milliseconds and needs a concurrent actor | [repos API](https://docs.github.com/en/rest/repos/repos?apiVersion=2022-11-28), [best practices (conditional requests)](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api) | No. The residual window is already accepted (QA-01) |
| **TQ-2** Delete permission only on first use; detect permissions? | **Feasible only with classic OAuth scopes**, via an **OAuth App + device flow** (the CLI embeds only the public client ID; "the `client_secret` is not needed for the device flow"). Connect with `repo`. On the first deletion, run the device flow again with `repo delete_repo`. Detect via `X-OAuth-Scopes` before the preview; users can edit scopes after the flow, so check every time. **Not feasible with fine-grained PATs or GitHub Apps:** both visibility change and delete require *Administration: write*, so they cannot be split. Caveat: `repo` is broad ("full access to public and private repositories"); no narrower classic scope allows private listing and visibility change | [device flow](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#device-flow), [scopes](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps), [fine-grained permissions](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens) | No. OAuth App + device flow approved (D-022). Token expiry and refresh: see ADR-0003 |
| **TQ-3** Terminal closed mid-batch? | **The safety guarantees hold; the report does not.** Unix sends SIGHUP on loss of the controlling terminal. Windows sends `CTRL_CLOSE_EVENT` and kills the process after 5 s. Both are handled like an interrupt. The step ordering guarantees "never delete without a verified copy" and "at most one in-flight request" even under a hard kill. What cannot be guaranteed is displaying the report (the terminal is gone) and labeling a partial folder in a report. Mitigation: clone into a temporary folder and rename only after verification, so a leftover temporary folder is visibly incomplete | [Windows HandlerRoutine](https://learn.microsoft.com/en-us/windows/console/handlerroutine), [Go os/signal](https://pkg.go.dev/os/signal) | Approved (D-023, BR-19). The leftover folder gets a visible name, `<repo>.repops-incomplete` (QA-A13, ADR-0006) |
| **TQ-4** Git LFS at zero cost, no extra setup? | **Not without extra setup.** `git-lfs` is free and bundled with Git for Windows, but a separate install on macOS and most Linux distributions. LFS downloads count against the owner's bandwidth (10 GiB/month free). Without a payment method or with a $0 budget, LFS is blocked when over quota, not charged, so cost stays zero but copies could fail. A bare clone downloads no LFS objects (pointers stay in history) | [Git LFS billing](https://docs.github.com/en/billing/concepts/product-billing/git-lfs) | No. Keep BR-08 (LFS contents excluded) for the MVP |
| **BR-Q1** Secret scan before make-public? | **No secret scan in the MVP** (D-023; QA agrees). GitHub's free secret scanning covers public repositories only, so there is no free pre-publication scan for user-owned private repositories. A local scan needs a full clone per repository plus a scanner (e.g. gitleaks, MIT, an external binary). It has false negatives that create false confidence, and it grows scope. BR-07 already warns. GitHub scans the full history for free once the repository is public (late, but useful) | [About secret scanning](https://docs.github.com/en/code-security/secret-scanning/introduction/about-secret-scanning) | No (keeps BR-07) |
| **BR-Q2** Archived repos / forks | **Forks:** "You cannot change the visibility of a fork by itself". Recommend detecting `isFork` in advance and skipping with reason "fork: visibility cannot be changed". Forks can be deleted. **Archived:** the docs do not say whether visibility can change or deletion works while archived. Until PoC-4 checks it on a throwaway repository, keep the safe default (attempt, report the sanitized GitHub error). Also: making a repository private on GitHub Free **unpublishes GitHub Pages** (custom-domain takeover risk); suggest adding this to the BR-06 warning | [fork visibility](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/working-with-forks/about-permissions-and-visibility-of-forks), [setting visibility](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/setting-repository-visibility), [archiving](https://docs.github.com/en/repositories/archiving-a-github-repository/archiving-repositories) | Approved (D-023): fork skip (BR-13, FR-17) and Pages warning (BR-06). Archived: still open (PoC-4) |
| **README indicator cost** (FR-06) | **No significant cost.** The README check fits in the GraphQL listing query (`object(expression: "HEAD:")` root-tree entries, or aliased `HEAD:README.md`-style lookups). Measured: **cost 1 point** per 100-repository page with the check included (~25–50 KB per page). The REST alternative would cost one extra request per repository. Definition needed: "README file at the root of the default branch, case-insensitive `README*`" (GitHub also renders READMEs from `.github/` and `docs/`; these could be added at the same cost) | Read-only GraphQL queries on public organizations, 2026-12-05; [GraphQL rate limits](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api) | Approved (D-023): included, root-level `README*` (FR-06) |

Additional finding: **logout cannot revoke the token on GitHub.** Revoking an app token needs the app's `client_secret`, which a public CLI cannot hold ([OAuth app API](https://docs.github.com/en/rest/apps/oauth-applications?apiVersion=2022-11-28#delete-an-app-token)). FR-32 is still met (local removal). Logout should point the user to GitHub's authorized-apps settings page to revoke the token.

Additional finding (2026-12-05, after the proposal): **newly registered OAuth Apps default to expiring user tokens** (8 h access token, 6-month rotating refresh token). GitHub's OAuth App registration page says that from 2027-01-05, new apps will only support expiring tokens ([creating an OAuth app](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app), [changelog 2026-08-14](https://github.blog/changelog/2026-08-14-multiple-redirect-uris-and-token-refresh-for-oauth-apps)). For GitHub Apps, a refresh does not need the client secret when the token came from the device flow ([refreshing tokens](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens)). Whether this also holds for OAuth Apps is to be verified in PoC-2. Handled in [ADR-0003](adr/0003-github-authentication.md).

## 5. Test strategy and distribution

- Test strategy: [test-strategy.md](test-strategy.md). It includes QA-A02 (authenticated local HTTP git server), QA-A04 (machine account only) and QA-A09 (contract suite).
- Distribution: [ADR-0009](adr/0009-distribution-and-packaging.md). Unsigned Go binaries per OS/arch, checksums, free build attestations. Prerequisites: `git` ≥ 2.32; on Linux, a Secret Service provider.

## 6. ADRs and proofs of concept

| ADR | Status |
|---|---|
| [0001 Language and runtime: Go](adr/0001-language-and-runtime.md) | Accepted (D-022) |
| [0002 Architecture style](adr/0002-architecture-style.md) | Accepted (D-022) |
| [0003 GitHub authentication](adr/0003-github-authentication.md) | Accepted (D-022); token-refresh details Proposed (PoC-2) |
| [0004 Credential storage](adr/0004-credential-storage.md) | Accepted (D-022); library choice Proposed (PoC-2) |
| [0005 GitHub API access](adr/0005-github-api-access.md) | Proposed (fail-closed and no-redirect parts are required by D-022 / BR-17) |
| [0006 Local copy via system git](adr/0006-local-copy-system-git.md) | Accepted (D-022, D-023); isolation settings confirmed by PoC-3 |
| [0007 Interactive selection UI](adr/0007-interactive-selection-ui.md) | Proposed (PoC-1) |
| [0008 Exit status codes](adr/0008-exit-status-codes.md) | Accepted (D-023) |
| [0009 Distribution and packaging](adr/0009-distribution-and-packaging.md) | Accepted (D-022); tooling Proposed |

PoCs, prerequisites and owner actions: [poc-plan.md](poc-plan.md). The Java-only PoC-5 (GraalVM) was dropped.

## 7. Remaining risks

| ID | Risk | Mitigation |
|---|---|---|
| R-1 | `git` ≥ 2.32 prerequisite | Version check at start, with a clear error (ADR-0006) |
| R-2 | A secondary rate limit on a large batch stops it (D-020) | Serial requests, at least 1 s between writes (ADR-0005) |
| R-3 | Linux keychain variance (GNOME, KWallet, none) | Fail closed with a clear message (ADR-0004); CI with a D-Bus session |
| R-4 | Archived-repository behavior is undocumented | PoC-4 on the machine account; attempt and report until then (BR-13) |
| R-5 | Logout cannot revoke the token on GitHub | Revocation link and notice (FR-32, D-023) |
| R-6 | OAuth App refresh semantics for device-flow tokens are unverified | PoC-2; fallback in ADR-0003 |
