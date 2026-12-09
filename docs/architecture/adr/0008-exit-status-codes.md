# ADR-0008: Exit Status Codes and Crash Handling

- **Status:** Accepted (D-023), 2026-12-05. Crash handler (item 3) amended by D-024 (2026-12-05), D-034(2) and D-035 (2026-12-06). Item 1 amended by D-054 (2026-12-08). Items 2 and 3 amended by D-056 (2026-12-08)
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

NFR-05 (amended by D-023) defines five mutually exclusive classes. NFR-04 forbids errors shown only as stack traces. A Go panic exits with code 2 by default, which would be indistinguishable from "usage error" (QA-A07b).

## Decision

1. Codes:

   | Code | Class (NFR-05 order) |
   |---|---|
   | `2` | Usage error: invalid invocation, detected before anything else starts |
   | `4` | Cancelled before any repository was processed |
   | `1` | Failure: could not start, or no `succeeded` and at least one `failed` / `not executed` / `unknown` |
   | `3` | Partial failure: at least one `succeeded` and at least one `failed` / `not executed` / `unknown` |
   | `0` | Success: every outcome `succeeded` or `skipped`, including nothing to do and an empty account |

   Interruption or crash during execution is classified by outcomes (`1` or `3`), never cancelled (D-024). Exception (amended by D-054): an interruption that left nothing undone (during or after the last repository, every outcome `succeeded` or `skipped`) is `0`; this does not apply to a crash.
2. `core/status.Classify(outcomes, internalError)` is a pure function (signature amended by D-056; was `Classify(phase, outcomes)`). `cmd/repops` is the only place that calls `os.Exit`.
3. **Crash handler** (QA-A07; amended by D-024, QA-A20(2); BR-14, BR-19, NFR-05). `main` defers a `recover()` that:
   - prints a short English error, without a stack trace;
   - prints the partial report built so far: finished repositories keep their outcomes, the repository **in progress** is `unknown` ("verify on GitHub"), and every repository not yet started is `not executed` with reason "internal error" (D-034(2), BR-19, FR-29);
   - exits with `Classify` on those outcomes: `3` if at least one `succeeded`, otherwise `1`.

   **Boundary (D-035, QA-A28):** the report phase starts when the **confirmation is accepted**. From then on, the report is always shown for a failure the application handles, **even if no repository was processed**. For example, a crash, or the D-034(4) "credential could not be saved" stop, after confirmation and before the first repository. In that case every confirmed repository is `not executed` with the reason ("internal error", "credential could not be saved", ...), and the exit code is `1`. Before confirmation there is no confirmed set and so no report: a crash exits **`1`** with the short error only. The report keeps **execution failures** (`failed`, `unknown`: a repository was started) visibly separate from **operations not started** (`not executed`), both per repository and in the totals (FR-29, FR-30).

   No goroutine runs batch logic (ADR-0002), so `recover` in `main` covers it. The signal goroutine only sets a flag.

   *Amendment (D-056; not implemented yet):* for a batch, the `recover` that builds the partial report is in `exec.Execute`, which holds the report data, not in `main`; "panics recovered in `main`" in item 4 includes it. The signal goroutine may also write the stopping notice (`context.AfterFunc` in `cli`): it has its own `recover` and touches no report data ([UC-06 plan](../plans/uc-06-implementation-plan.md) §6.7).
4. **Scope of the guarantee (D-035, BR-19, TQ-3).** The report is guaranteed only for errors the application can handle: returned errors, panics recovered in `main`, and the interrupt signal (BR-19). Abrupt termination gives RepOps no chance to run: a forced kill, power loss, an OS crash, or a closed terminal (BR-19: "no report can be shown"). The remaining safety guarantees still hold in those cases (never delete without a verified copy; leftover temp folder visibly incomplete, ADR-0006).
5. QA-A07a (usage error as a fifth value) was resolved by the owner in D-023 (NFR-05 now has five classes).

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| `130` for cancelled (SIGINT convention) | Cancellation is mostly a declined confirmation, not a signal |
| Crash → `2` (Go default) | Collides with usage error |

## Consequences

- One test per class, plus all-failed, all-skipped, interruption after the first success, and a forced panic in the executor before and after the first success → codes `1` and `3`, partial report printed, repository in progress `unknown`, the rest `not executed` "internal error" (NFR-05 verification, D-024, D-034(2)).
- A forced panic **before confirmation** (during listing or selection) → exit `1`, short error, no stack trace, no report (QA-A23).
- A forced panic **after confirmation and before the first repository** (e.g. during the pre-execution refresh) → exit `1`, report shown, every confirmed repository `not executed` "internal error", shown as not started, not as failed (QA-A28, D-035). Same for the handled "credential could not be saved" stop (D-034(4)).

## References

- [requirements.md NFR-04, NFR-05](../../product/requirements.md) · [QA review](../../qa/architecture-review-mvp.md) QA-A07
