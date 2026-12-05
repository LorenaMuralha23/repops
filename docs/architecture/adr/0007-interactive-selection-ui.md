# ADR-0007: Interactive Selection UI Library

- **Status:** Proposed, 2026-12-05. Pending PoC-1 and approval of the dependency.
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

FR-09..FR-14 call for:

- a multi-select list of ≥150 repositories;
- case-insensitive **substring** filtering;
- selections that persist across filter changes;
- an always-visible counter;
- a "no repositories match" message;
- no continuing with an empty selection;
- cancellation.

It must work in Windows Terminal, PowerShell/conhost, macOS Terminal and common Linux terminals.

## Decision (Proposed)

Use **Bubble Tea** (`github.com/charmbracelet/bubbletea`, MIT; module path per its current major version) with a **small custom model** for the selection list, plus Lip Gloss for styling. If PoC-1 shows that **`huh` MultiSelect** (`charm.land/huh/v2`, MIT) meets every FR-09..FR-14 criterion exactly (substring rather than fuzzy matching, counter, no-match message), use `huh` instead, because it means less code. Confirmation prompts (BR-04 typed count, `y`/`yes`) are plain line input, not a TUI widget.

Every repository-derived string is rendered from `SafeText` (ADR-0002, NFR-08). Bubble Tea's panic recovery restores the terminal before the crash handler runs (ADR-0008).

## Alternatives Considered

| Option | Why not chosen (yet) |
|---|---|
| `bubbles/list` | Its built-in filter is fuzzy and hides selection state; it would need overriding anyway |
| Line-based prompts without raw mode | Cannot meet the filter-while-selecting UX |
| Java options (JLine, TamboUI, Spring Shell) | Java not chosen (ADR-0001) |

## Consequences

- One UI dependency family (Charm). It is MIT-licensed and widely used.
- TUI behavior is tested by driving the model with key messages (and `teatest` for golden output), with no real terminal ([test strategy](../test-strategy.md)).

## References

- [Bubble Tea](https://github.com/charmbracelet/bubbletea) · [huh](https://github.com/charmbracelet/huh) · [huh MultiSelect API](https://pkg.go.dev/github.com/charmbracelet/huh#MultiSelect)
- [PoC plan, PoC-1](../poc-plan.md#poc-1-selection-tui)
