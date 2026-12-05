# ADR-0008: Exit Status Codes and Crash Handling

- **Status:** Accepted (D-023), 2026-12-05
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

   Interruption during execution is classified by outcomes (`1` or `3`).
2. `core/status.Classify(phase, outcomes)` is a pure function. `cmd/repops` is the only place that calls `os.Exit`.
3. **Crash handler** (QA-A07). `main` defers a `recover()` that:
   - prints a short English error, without a stack trace;
   - prints the report built so far, marking unfinished repositories `unknown` if a request was in flight and `not executed` otherwise;
   - exits **`1`**.

   No goroutine runs batch logic (ADR-0002), so `recover` in `main` covers it. The signal goroutine only sets a flag.
4. QA-A07a (usage error as a fifth value) was resolved by the owner in D-023 (NFR-05 now has five classes).

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| `130` for cancelled (SIGINT convention) | Cancellation is mostly a declined confirmation, not a signal |
| Crash → `2` (Go default) | Collides with usage error |

## Consequences

- One test per class, plus all-failed, all-skipped, interruption after the first success, and a forced panic in the executor → code `1` with the report printed.

## References

- [requirements.md NFR-04, NFR-05](../../product/requirements.md) · [QA review](../../qa/architecture-review-mvp.md) QA-A07
