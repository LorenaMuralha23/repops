# ADR-0002: Architecture Style: Lightweight Ports-and-Adapters, Single Module

- **Status:** Accepted (D-022), 2026-12-05. Item 1 amended by D-041 (2026-12-06): package `internal/core/auth`; and by D-048 (2026-12-07): package `internal/core/listing`; and by D-056 (2026-12-08): `ConfirmedSet` is in `internal/core/plan`; and `Outcome` is in `internal/core/status` (D-057); and by D-061 (2026-12-09): package `internal/core/visibility`, and the `RepositoryGateway` interface (item 2); and by D-065 (2026-12-10): packages `internal/core/deletion` and `internal/adapters/gitcopy` with its sub-packages, and the delete methods of `RepositoryGateway` and `GitCheck` (items 1 and 2)
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

Business rules must not depend on the CLI, and abstractions for features that do not exist yet are not allowed (D-010). BR-17..BR-21, the outcomes (BR-14) and the exit classes (NFR-05) need fast, exhaustive tests.

## Decision

1. **One Go module, one binary.** Package boundaries only:

   ```
   cmd/repops/            main: wiring, signal handling, crash handler (ADR-0008)
   internal/cli/          subcommands, selection TUI, prompts, report rendering, exit-code mapping
   internal/core/model/   RepoSnapshot (id, fullName, owner, visibility, isFork, isArchived, pushedAt, hasReadme)
   internal/core/selection/  selection + filter view (the filter never mutates the selection)
   internal/core/plan/    operation, eligibility (BR-13 incl. forks), preview, confirmation parsing (BR-04), ConfirmedSet
   internal/core/exec/    BatchExecutor, Revalidator, Outcome, StopReason, report
   internal/core/status/  exit-status classifier (NFR-05)
   internal/core/text/    SafeText + sanitizer (NFR-08), reserved file names (FR-26)
   internal/core/auth/    connect, guard, permission check, delete upgrade, logout (UC-01; D-041)
   internal/core/listing/ owned-repository listing: pagination checks, owner check, README indicator, order (UC-02; D-048)
   internal/core/visibility/ visibility change as an exec.Operation (UC-04; D-061)
   internal/core/deletion/ deletion as an exec.Operation (UC-05; D-065)
   internal/core/ports/   GitHubGateway, LocalCopier, CredentialStore + typed errors
   internal/adapters/github/   HTTP adapter (ADR-0005)
   internal/adapters/gitcopy/  system git adapter (ADR-0006); sub-packages internal/copier and gitcopytest (UC-05; D-065)
   internal/adapters/keychain/ OS keychain adapter (ADR-0004)
   ```

   *Amendment (D-041):* `internal/core/auth` holds the UC-01 use cases. They are business rules reused by UC-02, UC-04 and UC-05 (guard, permission check, upgrade), so they live in `core`, not in `cli` ([UC-01 plan](../plans/uc-01-implementation-plan.md)).

   *Amendment (D-048):* `internal/core/listing` holds the UC-02 listing use case (completeness, pagination safety, BR-01 owner check, README indicator, order). It is a business rule reused by UC-03 as the input to selection, so it lives in `core` ([UC-02 plan](../plans/uc-02-implementation-plan.md)).

   *Amendment (D-056):* `ConfirmedSet` is in `internal/core/plan`, not in `internal/core/exec`, next to the confirmation that creates it, so that the typed answer (BR-04) is its only way in ([UC-06 plan](../plans/uc-06-implementation-plan.md) §3).

   *Amendment (D-057):* `Outcome` is in `internal/core/status`, not in `internal/core/exec`, as the approved plan places it, next to the exit-status classifier that reads it ([UC-06 plan](../plans/uc-06-implementation-plan.md) §2).

   *Amendment (D-061):* `internal/core/visibility` holds the visibility change as an `exec.Operation` (read, change request, state check) on top of `ports.RepositoryGateway`. It imports `exec`, `plan`, `ports` and `model`, never an adapter or `cli`; `exec` does not import it. It stays out of `core/exec` so that package keeps owning every classification table while one operation's request knowledge lives apart ([UC-04 plan](../plans/uc-04-implementation-plan.md) §4.1, D-3, D-8).

   *Amendment (D-065, UC-05 plan D-11; **Implemented** in UC-05 slices 1, 2, 4 and 5, QA-validated on Windows):* `internal/core/deletion` holds the deletion as an `exec.Operation`: the read by the confirmed identifier, the one `DELETE`, and the state check of OQ-4 option (d). It imports `exec`, `plan`, `ports` and `model`, never an adapter or `cli`, and `exec` does not import it (the same rule as `core/visibility`). `internal/adapters/gitcopy` has two sub-packages: `internal/copier` (the implementation; Go's internal-package rule lets only packages below `internal/adapters/gitcopy/` import it) and `gitcopytest` (test support: the constructor with non-production options and the local TLS git server; imported only by `_test.go` files, which an import-guard test enforces). `cmd/repops` imports only `gitcopy` and calls `gitcopy.New()` ([UC-05 plan](../plans/uc-05-implementation-plan.md) §5.1, D-6, D-8).
2. **Exactly three ports.** Each has a production adapter and a test fake that are both used today. `core` imports no adapter, no `cli` and no terminal library.

   *Amendment (D-061):* One GitHub port, two interfaces, one adapter: `GitHubGateway` (authentication and listing) and `RepositoryGateway` (single-repository read and visibility change), both implemented by `adapters/github.Client`; the port count is still three kinds of outside world (GitHub, local git, credential store). The split is interface segregation: the guard, listing, permission and probe code see no write method ([UC-04 plan](../plans/uc-04-implementation-plan.md) §4.2, D-2, D-8).

   *Amendment (D-065, UC-05 plan D-11; **Implemented**, QA-validated on Windows):* `RepositoryGateway` also has `DeleteRepository` (one `DELETE`, no body, never retried or followed) and `GetRepositoryByID` (the read for the state check after an ambiguous deletion), both implemented by `adapters/github.Client`. The local copy port keeps its two methods; a separate one-method interface `ports.GitCheck` (`CheckGit`) reports whether the system git can be used, so the `LocalCopier` port did not change (UC-06). One value of the copier adapter serves both `Deps.Copier` and `Deps.Git`, as one GitHub client serves `Gateway` and `Repositories`; the port count is still three kinds of outside world ([UC-05 plan](../plans/uc-05-implementation-plan.md) §4.2, D-2, D-3).
3. **`ConfirmedSet`** is immutable. It can only be built from a `Preview` plus a successful `Confirmation`, and it holds snapshots keyed by stable ID. The executor never re-resolves names (BR-17).
4. **Revalidation is tri-state** (`match` / `mismatch` / `error`); only `match` proceeds (QA-A03; details in ADR-0005 and ADR-0006).
5. **Serial execution.** No goroutines in the batch executor. Concurrency is not needed (GitHub asks for serial requests), and serial execution keeps the crash handler effective (ADR-0008).
6. **Cancellation** (QA-A06). Signals set a cancellation flag that the executor checks before each step. A change request already sent is **not** cancelled: it runs on a context detached from the signal (`context.WithoutCancel` plus its own timeout), so it finishes or times out, and then the batch stops. A running `git` copy *is* terminated, because no remote state changes during a copy.

   *Amendment (D-069 (1), 2026-12-16; **Implemented** in UC-05 slice 8, validated by QA offline on Windows only):* on Windows, `cmd/repops` starts by assigning the RepOps process to a kill-on-close job object (`cli.KillChildrenOnExit`, best effort), so that a git process RepOps started is ended by the system when RepOps ends, however it ends, a hard kill included ([ADR-0006](0006-local-copy-system-git.md) item 8).
7. **`SafeText`** (QA-A08). Renderers in `cli` take `text.SafeText`, never `string`, for any value that comes from GitHub, `git` or the file system. `SafeText` can only be built through the sanitizer.

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| Simple layered (`cli → service → concrete clients`) | Rules would be tested only through HTTP stubs, and concrete clients would leak into the rules |
| Full hexagonal/clean (use-case classes, DTO layers, several modules) | Speculative layers with no current need (D-010) |

## Consequences

- Core rules are unit-tested with in-memory fakes. A shared contract suite keeps the fakes honest (QA-A09, [test strategy](../test-strategy.md)).
- New interfaces need a concrete second implementation to be justified.
- The TUI is not a port. Replacing it later means changing `cli` only.

## References

- [Proposal §3](../mvp-architecture-proposal.md#3-architecture), [QA review](../../qa/architecture-review-mvp.md) (QA-A03, QA-A06, QA-A08, QA-A09)
- [GitHub REST best practices (serial requests)](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)
