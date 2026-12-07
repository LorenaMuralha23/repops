# ADR-0007: Interactive Selection UI Library

- **Status:** Accepted (D-027), 2026-12-05; **amended by D-052**, 2026-12-07 (no Lip Gloss, no `teatest`, panic recovery by RepOps; see "Amendments (D-052)"). Custom Bubble Tea model chosen; `huh` is not used in the product. PoC-1 executed and the owner's real-terminal checks passed in PowerShell and cmd ([results](../poc-plan.md#poc-1-results)).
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

Use **Bubble Tea** (`github.com/charmbracelet/bubbletea`, MIT; module path per its current major version) with a **small custom model** for the selection list, ~~plus Lip Gloss for styling~~ (*amended by D-052:* no Lip Gloss; plain-text view). If PoC-1 shows that **`huh` MultiSelect** (`charm.land/huh/v2`, MIT) meets every FR-09..FR-14 criterion exactly (substring rather than fuzzy matching, counter, no-match message), use `huh` instead, because it means less code. Confirmation prompts (BR-04 typed count, `y`/`yes`) are plain line input, not a TUI widget.

Every repository-derived string is rendered from `SafeText` (ADR-0002, NFR-08). ~~Bubble Tea's panic recovery restores the terminal before the crash handler runs (ADR-0008).~~ *Amended by D-052:* Bubble Tea's panic catcher is **disabled** (`tea.WithoutCatchPanics()`), because it prints the panic value and stack trace to the real stderr and, with `TEA_DEBUG`, writes a log file (UC-03 §4.11). RepOps recovers panics in `Update`/`View` itself, restores the terminal through the library's `Kill` (with a named fallback that writes the reset sequences and restores the saved console state), and then prints only its short crash message (ADR-0008). Commands are wrapped so a panic becomes a crash message; `TEA_DEBUG`/`TEA_TRACE` are unset and `TEA_*`/`UV_DEBUG` removed from the environment passed to the library ([UC-03 plan](../plans/uc-03-implementation-plan.md) §6.3, D-6).

## PoC-1 Outcome and DEV Recommendation

**Recommendation (Suggestion, pending owner approval):** the **custom Bubble Tea model** (`charm.land/bubbletea/v2`, v2.2.0 in the PoC) with **Lip Gloss** (`charm.land/lipgloss/v2`, v2.1.1). Do **not** adopt `huh` for the selection list. The condition above for choosing `huh` ("meets every FR-09..FR-14 criterion exactly") was not met:

- **FR-10:** no "no repositories match" message, and no public hook to add one. This is a hard fail.
- **FR-09:** Ctrl+A select-all is on by default. It can only be disabled indirectly with `Limit(len)`.
- **FR-12:** the counter works only as a description with a static initial value, because `DescriptionFunc` is not evaluated while the bound slice is empty.
- **FR-13:** the validation error shows on the first frame, before any continue attempt, and hides the key help.
- **Toggling:** toggles are matched by display label, so duplicate labels toggle together. Space cannot toggle while filtering.

The custom model met every automated criterion. It is about 240 lines of spike code. It needed no `bubbles` components (filter input and scrolling are hand-written), so the direct dependencies would be `bubbletea` + `lipgloss` only. `teatest` (`github.com/charmbracelet/x/exp/teatest/v2`, experimental, pseudo-version) worked well as a test-only dependency; keep it pinned.

**Evidence status:**

- **Validated** by automated tests on Windows (virtual terminal, 28 tests passing).
- **Not yet verified:** rendering, key handling and terminal restore in real Windows Terminal, PowerShell/conhost and cmd. These are owner manual checks (P-7: Windows only). Linux/macOS move to CI later.

**Carry-over for the production design:**

- Sanitize at the model boundary. Strip control characters from typed and pasted filter input.
- Clip each line to the terminal width so the header/counter never scrolls away.
- Select by stable ID, never by label.
- Detect a missing TTY and fail clearly (NFR-11).

## Amendments (D-052)

Approved with the [UC-03 implementation plan](../plans/uc-03-implementation-plan.md) (plan decisions D-2, D-3, D-6), 2026-12-07:

- **No Lip Gloss (plan D-2).** The selection view is plain text with no styles: selection is shown by a text mark (`[x]`/`[ ]`), the cursor by `>`. RepOps' own copy in the view is **ASCII only**; the truncation mark `…` is the only non-ASCII character RepOps adds to a line. The only direct UI dependencies are `charm.land/bubbletea/v2` and, for display width and the terminal check, `github.com/charmbracelet/x/ansi` and `github.com/charmbracelet/x/term`.
- **No `teatest` (plan D-3).** TUI tests use an in-repo program harness that runs the **production runner** (program options, panic recovery, ending classification, input discard) with pipe input, recorded output and a fixed window size. `teatest` cannot do this because it builds its own program. No golden files ([test strategy](../test-strategy.md) "TUI" row).
- **Panic recovery by RepOps (plan D-6).** See the amended sentence under "Decision" above.

The "PoC-1 Outcome and DEV Recommendation" section above records the evidence at the time (including the Lip Gloss and `teatest` recommendations) and is kept unchanged.

## Alternatives Considered

| Option | Why not chosen (yet) |
|---|---|
| `bubbles/list` | Its built-in filter is fuzzy and hides selection state; it would need overriding anyway |
| `huh` MultiSelect (v2.0.3) | PoC-1: fails FR-10 (no no-match message); FR-09/FR-12/FR-13 need workarounds or deviate (see above) |
| Line-based prompts without raw mode | Cannot meet the filter-while-selecting UX |
| Java options (JLine, TamboUI, Spring Shell) | Java not chosen (ADR-0001) |

## Consequences

- One UI dependency family (Charm). It is MIT-licensed and widely used.
- TUI behavior is tested by driving the model with key messages ~~(and `teatest` for golden output)~~ through the production runner in an in-repo program harness (*amended by D-052*), with no real terminal ([test strategy](../test-strategy.md)).

## References

- [Bubble Tea](https://github.com/charmbracelet/bubbletea) · [huh](https://github.com/charmbracelet/huh) · [huh MultiSelect API](https://pkg.go.dev/github.com/charmbracelet/huh#MultiSelect)
- [PoC plan, PoC-1](../poc-plan.md#poc-1-selection-tui) · [PoC-1 results](../poc-plan.md#poc-1-results) · spike code: [`spikes/poc1-selection-ui/`](../../../spikes/poc1-selection-ui/)
