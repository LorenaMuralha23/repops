# QA Review: UC-03 Select Repositories Interactively with Name Filter (spec)

> **Status:** QA review of a Draft spec, 2026-12-07. Issue [#11](https://github.com/LorenaMuralha23/repops/issues/11).
> **Reviewed:** [uc-03-select-repositories.md](../specs/uc-03-select-repositories.md) (revision 1, uncommitted on branch `docs/11-spec-select-repositories`; AC-01..AC-26, S-1..S-10, OQ-1..OQ-4, P-1..P-6), against [specs/README.md](../specs/README.md), [UC-02 spec](../specs/uc-02-list-owned-repositories.md) (§3, §4.1–§4.7, §12), [requirements.md](../product/requirements.md) (FR-08..FR-14, FR-40, NFR-03..NFR-05, NFR-08, NFR-09, NFR-11), [business-rules.md](../product/business-rules.md) (BR-02, BR-04, BR-17), [decisions.md](../decisions.md) (D-017..D-019, D-024, D-027, D-035, D-039, D-046..D-049), [ADR-0007](../architecture/adr/0007-interactive-selection-ui.md), [ADR-0008](../architecture/adr/0008-exit-status-codes.md), [PoC-1 results](../architecture/poc-plan.md#poc-1-results), Issue #11 (body and PO comment).
> **Code read (read only, feasibility):** `internal/core/model/repo.go`, `internal/cli/cli.go`, `internal/cli/list.go`, `internal/cli/exit.go`, `cmd/repops/main.go`, `internal/core/text/safetext.go`; the PoC-1 spike (`spikes/poc1-selection-ui/`); and the Bubble Tea module PoC-1 pinned, `charm.land/bubbletea/v2@v2.2.0` (`tea.go`), plus `github.com/charmbracelet/ultraviolet` (`cancelreader_windows.go`) from the local module cache.
> **Scope:** document review only. No test or build was run. Every finding is a QA suggestion; the PO revises the spec and the owner decides.

## Verdict

**Changes requested before owner approval.** No Blocker. Four Majors (QA-S3-01..QA-S3-04) should be resolved in the spec first; the Minors can be resolved in the same revision.

What is good: the scope is tight and the boundary with UC-04/05/06 is clean (the selected set is explicitly **not** the BR-17 confirmed set; FR-13 "no preview" and FR-14 "no folder" are verified at capability level and handed to #13/#14 by name); the UC-02 listing and all its failure paths are reused, not redefined; selection is keyed by stable identifier and AC-03 proves it with duplicate labels (the exact `huh` defect PoC-1 found); hidden-but-selected entries are part of the set (FR-11) and tested (AC-06, AC-09); the hostile-text AC (AC-19) inspects the raw byte stream; the TTY check runs before any credential access (S-9); the interrupt exit code left open by D-046 is raised explicitly (OQ-3).

**Feasibility checked against code:**
- `model.RepoSnapshot` already carries `ID` (databaseId), `Owner`, `Name` and every UC-02 field as **raw** text; S-2 needs no new listing data.
- `cli.run` recovers panics and prints only `crashMessage` (never the panic value). `cmd/repops/main.go` cancels the run context on `os.Interrupt` for the whole run.
- Bubble Tea v2.2.0 (`tea.go`, signal handler ~L704–745): it subscribes to **SIGINT and SIGTERM**; SIGINT becomes `InterruptMsg` (`Run` returns `ErrInterrupted`), **SIGTERM becomes `QuitMsg` (a normal quit, no error)**. Its comment confirms that in raw mode Ctrl+C arrives as a **keystroke**, not a signal.
- Bubble Tea v2.2.0 default panic recovery (`recoverFromPanic` L1465–1486, `recoverFromGoPanicWithStack` L1497–1517): prints `Caught panic:` + **the panic value** + **the full stack trace** directly to `os.Stderr` (not to an injected writer), and with `TEA_DEBUG=true` **creates a file** `bubbletea-panic-<unix>.log` in the current directory with both. It can be disabled (`WithoutCatchPanics`).
- On Windows the input reader flushes the console input buffer when it starts (`ultraviolet/cancelreader_windows.go` L47–48, `FlushConsoleInputBuffer`): keys typed during the listing are discarded. Unix behavior not checked.
- The spike exits `130` on cancel (`spikes/poc1-selection-ui/main.go` L53), so PoC-1's manual checks did not validate any production exit code.

## Major

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-S3-01 | §4.11, AC-21, AC-15, AC-22 (crash in the view) | The chosen UI library's **default** panic handler prints the panic value and a full stack trace to the process's real stderr, and creates a log file in the working directory when `TEA_DEBUG` is set (source above). That conflicts with NFR-04 (as implemented in UC-01/UC-02: short error only), NFR-01/BR-15 (a panic value can embed a secret; UC-01 S-16 "secrets never in panic/crash output") and AC-15 ("RepOps created no file"). AC-21 as worded ("no stack trace is the **only** output") would **pass** with the library's stack trace printed next to RepOps' short error. Because the library writes to `os.Stderr` directly, an offline test that captures the CLI's `stderr` writer would not see it either. | In §4.11: on a crash in the view RepOps shows only its short error: **no panic value, no stack trace, no file created**, whatever the environment (`TEA_DEBUG` included). Rewrite AC-21: forced panic (with a sentinel in the panic value) separately in the update step, in the render step and in a background command; observe the **process's** stdout/stderr (subprocess test, or review clause in AC-24 that the library's panic catcher is replaced by RepOps' handler), and the working directory, with `TEA_DEBUG=true` set: terminal restored first, only the short error, no sentinel, no stack, no new file, exit `1`. Mechanism stays DEV's (P-6 or a new P). |
| QA-S3-02 | §4.6, §4.10, §5, S-4, AC-14, AC-20, P-3 (endings other than continue) | "An interrupt signal" is undefined. Bubble Tea reacts to SIGINT (→ interrupted) **and SIGTERM (→ normal quit, no error)**; the RepOps context is also cancelled by `os.Interrupt` (main.go); on Windows Go maps Ctrl+Break to `os.Interrupt` and console close/logoff/shutdown to SIGTERM. A normal quit returns the final model with the current selection in it: an implementation that reads the selection after `Run` returns without checking *how* it ended could **hand off a set the user never confirmed with continue**. The spec does not say that only continue produces a set, nor what SIGTERM or an input/render error during the view mean. | Add one rule to §4.6: **only the continue action with ≥1 selected produces a hand-off; every other ending produces no set** (Esc, Ctrl+C key, SIGINT, Ctrl+Break, SIGTERM/console close, context cancellation, an input or render error, a crash). Define each ending's exit: Ctrl+C key, SIGINT, Ctrl+Break → `4` (OQ-3); SIGTERM / console close → owner's call, QA suggests the same as interrupt (`4`, terminal restored, cancel message) because nothing changed, with "closed terminal" still outside the guarantee (D-035); input/render error → `1`, short error. Extend AC-14: SIGTERM (or the library's quit path) and context cancellation each end with **no set received by the fake caller** and the defined code; extend AC-20 accordingly. |
| QA-S3-03 | §4.4 [S-5] paste, §8 "filter containing a space", §9, AC-07 | "A paste is processed **as typed text** after that drop" contradicts the key map (Space toggles, Enter continues) and §8 ("a pasted space is kept in the filter"). The guarantee that pasted CR/LF/ESC are dropped holds only when the terminal marks the paste (bracketed paste). Where it does not (paste not bracketed by the terminal, or the mode not honored), pasted text arrives as individual keys: a pasted space **toggles** the entry under the cursor, a pasted line break **continues**, a pasted ESC clears/cancels. PoC-1 tested paste only through an injected paste message, and its manual checklist had no paste step. This is not a raw-output risk (nothing is echoed raw), but it is a selection the user did not make (BR-02 "explicit selection") and a spec guarantee that cannot be verified as written. | State: a **marked** paste goes entirely into the filter (control/bidi/format characters dropped, spaces kept, capped at 100) and **never** toggles, continues or cancels. Add to §10: where the terminal does not mark pastes, pasted text is indistinguishable from typing (limitation). Extend AC-07: a marked paste of `"a b\r"` with 0 selected → filter `a b`, counter 0, view still open, no empty-selection message. Add to AC-25 (manual): paste `calc` + newline and a text with a space in each terminal; record whether the paste was marked and what happened. |
| QA-S3-04 | §4.5 [S-7] "exactly one screen row", FR-12, AC-08, AC-10, AC-19, P-5 | Clipping is what keeps the counter on screen, and it must be by **display width**, not characters. Real descriptions commonly contain CJK text and emoji (2 columns each), combining marks (0 columns) and East-Asian ambiguous-width characters (1 or 2 columns depending on the terminal); visible escapes also lengthen text (`\u202e` = 6 columns). The virtual terminal used offline does not wrap, so a row one column too wide passes every offline AC and wraps in a real terminal, pushing the counter or the filter line off screen (exactly FR-12's failure). AC-10 only uses an ASCII 100-character name and a 2,000-character description. | Extend AC-10 (and AC-19 for escapes): descriptions with CJK, emoji, an emoji ZWJ sequence (escape), combining marks and a wide character straddling the clip column, at 40, 80 and 81 columns: every rendered line's display width ≤ terminal width (measured with the width function DEV documents in P-5) and the number of rendered lines ≤ terminal height. Add to the AC-25 harness data at least one CJK and one emoji description. Add to §10: ambiguous-width characters may still misalign in some terminals (cosmetic; the line budget assumes the documented width function). |

## Minor

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-S3-05 | AC-25, OQ-4, specs README | AC-25 has **two levels** (manual (a) and live (b)), while the README says each AC has exactly one. "Manual" is not a level yet. "On the production build ... with offline fake data (harness per P-4)" is ambiguous: the harness is not the shipped binary. Windows Terminal is listed but PoC-1 says it "was not reported separately", so it has never been checked. Missing manual steps: paste (QA-S3-03), keys typed while the listing runs (QA-S3-07), resize below the minimum, typing on the owner's ABNT2 layout (accented letters and dead keys produce no control character and no action), Git Bash/mintty and `> out.txt` (QA-S3-06). | Split: AC-25 **manual** (harness, offline data) and a new AC **live** (machine account, read-only, owner approval before the run). If OQ-4 is approved, the README "manual" row should require recorded evidence (date, commit, terminal and version, each step's observed result, exit code), done by the owner, never claimed by DEV/QA. Say that (a) runs the production selection step with a fake gateway, and (b) is the only check on the shipped binary. Add the listed steps, and Windows Terminal explicitly. |
| QA-S3-06 | §4.8 [S-9], AC-18, §10, P-2 | (a) Mintty (Git Bash default) usually presents pipes to native programs, so RepOps will likely refuse to run there. That is acceptable (fails clearly, never hangs), but the message should say what to do (NFR-04): e.g. "run it in Windows Terminal, PowerShell or cmd". (b) The order "usage check, then TTY check" (§4.1 steps 1–2) implies `repops help <cmd>` and invalid invocations still work without a terminal; not tested. (c) The **detection of the missing terminal** is itself an accepted ADR-0007 carry-over ("Detect a missing TTY and fail clearly (NFR-11)"), so NFR-11 should not depend entirely on S-9: if S-9 were rejected, NFR-11 would have no AC. | (a) Message intent adds what to do; AC-25 records the Git Bash/mintty behavior (works, or the clear message with exit `1`; never hangs, never leaves the terminal in raw mode); `> out.txt` and `| more` checked too. (b) AC-18: with input not a terminal, `help` for the entry point exits `0` and an invalid invocation exits `2`. (c) Label the detection [AD ADR-0007] and keep only placement/stream/exit code as [S-9]. |
| QA-S3-07 | §4.2 / §4.3 (keys typed before the view) | Keys pressed while the listing runs (impatient Space/Enter) could be read by the view once it starts and toggle or continue before the user saw anything (FR-09 "nothing pre-selected" in spirit, BR-02). On Windows the library discards pending console input at start (source above); Unix is unverified. | Add: input typed before the view is displayed is discarded. Manual check in AC-25: hold Space and press Enter during the listing; the view starts with 0 selected and no message. If the flush cannot be guaranteed on Unix, record it in §10. |
| QA-S3-08 | §4.5 [S-7] minimum size, AC-10 | Degenerate sizes are a classic source of panics (negative widths in clipping and scrolling math). "The counter stays visible" cannot hold at 1×1. Starting the view already below the minimum is not tested. | State: below 40×8 the counter is shown first, clipped if needed (best effort). Add to AC-10: start at 30×6; resize through 1×1, 0×0 (if the terminal reports it), 39×8, 40×7, then 40×8: no panic, state kept, at 40×8 the full guarantee holds. |
| QA-S3-09 | §4.3 / §4.4 [S-3], [S-5] key and input details | Unspecified, and each changes a testable result: (a) keys not in the map (Tab, F-keys, Insert, Delete, Alt+letter, Ctrl+letter other than bound ones); (b) cursor at the first/last entry: wrap or stop; (c) "100 characters" unit and what Backspace removes (code point vs byte); (d) "printable" for typed non-ASCII (é, ç via dead keys, IME text): accepted into the filter (matches nothing) or dropped. | (a) Unbound keys do nothing: no toggle, no filter change. (b) Cursor stops at the ends (no wrap). (c) Code points; Backspace removes one code point. (d) Accepted if printable and not in the neutralized set. Add each to AC-02 / AC-07. |
| QA-S3-10 | §4.6, §4.12 [S-1], §6, AC-12, AC-13, AC-20 | Output streams are not stated: the printed set, the cancel message and the view itself (stdout or stderr). The AC-20 ordering ("restore before any message") and AC-12/AC-13 assertions depend on it. Nothing says other output (e.g. a warning) must not be written while the view is open, which would corrupt the screen. | Follow UC-02 (D-048): printed set on stdout; cancel and error messages on stderr; the view on the terminal (stdout, required to be a terminal by S-9). Add: nothing else writes to stdout/stderr while the view is open. |
| QA-S3-11 | §4.10 [S-10], AC-20 | The restore list is open-ended ("or equivalent"). The library enables more modes than listed (bracketed paste is enabled by default in v2.2.0's renderer; keyboard enhancements and mouse/focus reporting can be enabled); a mode left on after exit garbles the user's shell. Windows console input/output modes are not visible in the byte stream. | Reword: every terminal mode the view enabled is disabled on exit (alternate screen, hidden cursor, bracketed paste, any keyboard, mouse or focus reporting) and the console/terminal input mode is restored. State that the view uses **no mouse input** (simplicity). AC-20 checks the emitted sequences offline; console modes are covered by AC-25 (input echoes, arrow keys and paste work normally in the shell afterwards). |
| QA-S3-12 | §4.12 [S-1], §10, hand-off to #13/#14 | With S-7 clipping, a long name can be clipped in the view (at 80 columns a name close to 100 characters is). Two names with a long common prefix could look identical. The spec does not say the S-1 printed set shows full names, nor that the UC-04/05 preview never clips names, which is the real safety gate before an irreversible delete. A truncation mark such as `…` can also appear in descriptions (GitHub data), so a description ending in `…` looks clipped. | S-1: printed names are full, never clipped. Add to "Handed to other specs": the UC-04/UC-05 preview shows full, unclipped names. P-5: the truncation mark is chosen so that it is not mistaken for data in the name column (names are ASCII, so a non-ASCII mark is unambiguous there); descriptions accepted as a limitation. |
| QA-S3-13 | §4.6, §5, S-4 (interrupt boundaries) | The interrupt rule changes at the view's edges: D-046 (`1`) before, S-4 (`4`) during. Not stated: an interrupt after the listing completes but before the view is displayed, and one after continue (S-1 printing, or the hand-off to UC-04/05). | State the boundaries: before the view is displayed → D-046 (`1`); from display until the view closes → S-4; after a continue → the next step's rule (S-1: printing completes, exit `0`). One offline case each if cheap. |
| QA-S3-14 | AC wording | (a) AC-08 "3 selected ... after the empty-selection message" is impossible (the message needs 0 selected). (b) AC-02 "every key of the key map pressed once": Enter, Esc and Ctrl+C end the view or show a message; say each runs in a fresh view and what each must show. (c) AC-13 cites BR-04, which is the confirmation rule; nothing in AC-13 verifies it (keep BR-04 in §2 as FR-14's source). (d) AC-14 "an interrupt signal delivered to the process": say how offline (through the same path production uses: the library's interrupt message, the context cancellation, or a real signal to a subprocess). (e) AC-17 omits "missing `repo`" and a rate limit from §4.7 row 1–2; either add them or add a review clause to AC-24 that the selection flow calls the same guard and listing functions as `repops list`. (f) S-8 "gone after the next toggle": a toggle with nothing visible does nothing; better "gone when the selected count changes". | Fix the wording as listed. |
| QA-S3-15 | §4.5 [S-6] counter (suggestion) | Continue includes entries hidden by the filter (FR-11). A user who filters to `calc`, sees one selected row and continues may not expect hidden selections to go too. The counter's total count includes them, but not visibly as "hidden". The preview (UC-04/05) is the backstop, so this is not a safety defect. | Optional, for the owner: the counter also shows how many selected entries are hidden by the filter (e.g. `3 selected (2 hidden) of 150 · showing 1 match`). Add to AC-08 if adopted. |

## Notes (no change required)

- **Scope (review item 3):** correct. UC-03 hands off the *selected set* (stable IDs + values as listed, display order, hidden-but-selected included); the BR-17 confirmed set is born at the UC-04/05 preview; revalidation is UC-06. FR-13 split is right: UC-03 owns "message, stay in selection, no hand-off"; "no preview" is end-to-end in #13/#14. FR-14 split is right: UC-03 owns cancel in the selection step with capability-level "nothing changed / no folder"; cancel at the preview and confirmation (BR-04) and "no local folder" end-to-end belong to #13/#14. Suggest #13/#14 also state whether a "back to selection" exists from the preview (not required by any FR).
- **S-2 raw values:** the hand-off carries GitHub's raw text (as `RepoSnapshot` does); consumers must sanitize before display. Worth one sentence in §4.9.
- **Hostile text (NFR-08):** AC-19 is strong (byte stream, own sequences only, one row each). Repository names are ASCII on GitHub, so descriptions are the realistic vector; name fixtures remain good defense in depth.
- **Secrets:** AC-22 is adequate once QA-S3-01 covers the library's panic output. The identifier is not a secret and is correctly not displayed.
- **Edge cases already covered well:** ≥150 entries with End and repeated Down (AC-08), "no repositories match" with hidden selections (AC-05, §8), selection persisting through three ways of clearing (AC-06), empty account never switching the terminal mode (AC-16), listing failures and interrupt during listing (AC-17).

## Coverage Summary

| ID | ACs | Comment |
|---|---|---|
| FR-09 | AC-01, AC-02, AC-03, AC-24, AC-25 | Covered |
| FR-10 | AC-04, AC-05, AC-07 | Covered; matches the FR-10 Verification fixture (`calc`, `zzz`) |
| FR-11 | AC-04, AC-06, AC-09 | Covered |
| FR-12 | AC-08, AC-10, AC-25 | Covered; display-width gap QA-S3-04 |
| FR-13 | AC-11 | Capability level; "no preview" end-to-end in #13/#14 |
| FR-14 | AC-13, AC-14, AC-15 | Capability level; endings gap QA-S3-02 |
| BR-02 | AC-02, AC-06, AC-24 | Covered; paste/type-ahead gaps QA-S3-03, QA-S3-07 |
| NFR-11 | AC-18 | Depends on S-9 only; see QA-S3-06(c) |
| NFR-08 | AC-07, AC-19, AC-25 | Covered |
| NFR-09 | AC-08 | 200 entries |
| NFR-05 | AC-12..AC-14, AC-16..AC-18, AC-21 | One case per class present (`3` n/a) |
| NFR-04 / NFR-01 (crash) | AC-21, AC-22 | Gap QA-S3-01 |

## QA Opinion on Suggestions (for §11)

| ID | QA opinion |
|---|---|
| S-1 | **Supports.** It lets the owner check the production view in real terminals now, read-only, and keeps FR-09..FR-14 observable end-to-end through the CLI. Add: printed names never clipped, on stdout (QA-S3-10, QA-S3-12). |
| S-2 | **Supports.** Identifier-based, display order, hidden-but-selected included, snapshot, no re-listing: what BR-17 needs. Add the "only continue produces a set" rule (QA-S3-02) and a note that values are raw (Notes). |
| S-3 | **Supports** (validated in PoC-1), with the QA-S3-09 details (unbound keys, no wrap) and the paste rule (QA-S3-03). Esc-twice-cancels can lose a long selection, but nothing changes, so acceptable. |
| S-4 | **Supports `4`** (see OQ-3), with every ending defined and "no set" on all of them (QA-S3-02) and the boundaries of QA-S3-13. |
| S-5 | **Supports**: ASCII case-insensitive is right for ASCII-only names; dropping (not escaping) control characters from the filter is right because the filter is user input, not data to show. Needs the paste rewording (QA-S3-03) and the units of QA-S3-09. |
| S-6 | **Supports.** Total and match count make FR-12 and FR-11 understandable. Optional hidden-selected count (QA-S3-15). |
| S-7 | **Supports, with conditions.** Clipping does not contradict UC-02's "never truncated": that rule (UC-02 §4.2, S-7) governs the printed list, and the UC-02 §12 hand-off is about the *fields and order*, not truncation; the selection view's one-row rule comes from the accepted ADR-0007 carry-over ("clip each line ... so the header/counter never scrolls away"), which FR-12 needs. Wrapping would break both FR-12 and the "one entry" count. Conditions: clipping by display width (QA-S3-04); full names wherever the user commits to an action (S-1 print, UC-04/05 preview; QA-S3-12); text selection mark (already in S-7). |
| S-8 | **Supports** (PoC-1 showed `huh`'s first-frame error is confusing). Reword to "when the selected count changes" (QA-S3-14f). |
| S-9 | **Supports**: exit `1` (environment, NFR-05 "could not start"), not `2` (the invocation is valid); before the guard so no credential or network access. Add the "what to do" hint and the help/usage cases (QA-S3-06). |
| S-10 | **Supports**, with "every mode enabled is disabled" and no mouse input (QA-S3-11). |

## QA Opinion on Open Questions

| ID | QA opinion |
|---|---|
| OQ-1 | **(a)**, the standalone entry point. Option (b) postpones every real-terminal check of the production view to #13, where the first real run would sit inside a flow that can change repositories. (a) is read-only and the only extra code is printing names. |
| OQ-2 | **Keep it** (QA preference, owner's call). It stays the only way to re-check the selection view in a real terminal (manual regression, new terminals, later macOS/Linux) without entering a flow that can change visibility or delete. Cost: one command and its help text. If removed, the AC-25 manual checks must move into #13/#14 flows that stop before confirmation. |
| OQ-3 | **`4` (cancelled)** for the Ctrl+C key and SIGINT/Ctrl+Break during the view. (1) NFR-05 class 2 names "selection cancelled" explicitly, and nothing has been processed. (2) In raw mode Ctrl+C is a keystroke, the same deliberate "leave" as Esc (confirmed by the library source); giving Esc and Ctrl+C different codes in the same view would be arbitrary and hard to explain. (3) D-039/D-046 chose `1` for interrupting a **pending network step** (an operation that failed to complete, "like a denied login"), and D-039 kept `4` for a **user-decision prompt** (the delete-permission request); the selection view is a user-decision step, so `4` follows the D-039 split. (4) D-046 delegated this case to UC-03, so no decision is overridden. (5) ADR-0008 rejected `130`. Consequence to record for #13/#14: Ctrl+C at their preview/confirmation prompt (line input, a real SIGINT) should be decided consistently (QA would expect `4`, "confirmation declined"). |
| OQ-4 | **Approve the "manual" level**, defined as: owner check in a real terminal, steps in the spec or Issue, evidence recorded on the Issue (date, commit, terminal and version, per-step result, exit code), Windows only until other platforms are available; never claimed as done by DEV or QA. Split AC-25 so each AC has one level (QA-S3-05). |

## Agent summary

- Agent: QA
- Issue: #11
- Objective: Pre-approval review of the UC-03 spec draft (revision 1)
- Result: Changes requested; 0 Blocker, 4 Major (QA-S3-01..04), 11 Minor (QA-S3-05..15); opinions on S-1..S-10 and OQ-1..OQ-4
- Files changed: `docs/qa/spec-review-uc-03.md` (new)
- Evidence: document review; Bubble Tea v2.2.0 and ultraviolet source read from the local module cache (line references above); no tests run
- Limitations: real-terminal behavior (bracketed paste in conhost, mintty detection, Unix type-ahead) not verified; source reading only
- Blockers: none
- Recommended next action: PO revises the spec (revision 2) for QA-S3-01..15; QA re-review; then owner decides S-1..S-10 and OQ-1..OQ-4

## Re-review (revision 2)

> **Date:** 2026-12-07. **Reviewed:** [uc-03-select-repositories.md](../specs/uc-03-select-repositories.md) revision 2 (uncommitted; AC-01..AC-28, S-1..S-12, P-1..P-7), the uncommitted [specs/README.md](../specs/README.md) change (the "manual" level, one level per AC, evidence rules) and the D-050 entry in [decisions.md](../decisions.md) (uncommitted). Additional source read: Go standard library in the local toolchain, `os/exec_windows.go` (`Process.signal`, L55–77) and `runtime/os_windows.go` (`ctrlHandler`, L1047–1068). Document review only; nothing was run.

### Verdict

**Almost ready, but not yet.** One new Major (QA-S3-16) needs one sentence in the hand-off and in §10; the five Minors (QA-S3-17..QA-S3-21) are small wording changes. After a revision 3 limited to these items, QA only needs to check that diff before owner approval; no full re-review is needed. All 15 findings from revision 1 are resolved. D-050 is applied correctly.

### 1. Status of QA-S3-01..QA-S3-15

| ID | Status | Where |
|---|---|---|
| QA-S3-01 | Resolved | §4.11 (no panic value, no stack trace, no file, `TEA_DEBUG` included), AC-21 (child process, sentinel, three panic sites), AC-24 review clause, P-7. Testability note in QA-S3-19 |
| QA-S3-02 | Resolved | §4.6 "only continue produces a set" and the endings table, §5, AC-14, AC-24 review clause, P-3. Tie issue in QA-S3-21(a); console-close wording in QA-S3-18 |
| QA-S3-03 | Resolved by a different choice, **accepted with a condition** (§3 below and QA-S3-16) | §3 definitions, §4.4, §10, AC-07, AC-25 step 4 |
| QA-S3-04 | Resolved | §3 "display width", §4.5, AC-10 (CJK, emoji, ZWJ, combining marks, a wide character on the clip column, 40/80/81 columns, line count ≤ height), §10. Oracle remark in QA-S3-20 |
| QA-S3-05 | Resolved | AC-25 (manual) / AC-27 (live); README "manual" level with evidence rules; Windows Terminal listed; harness vs shipped binary stated |
| QA-S3-06 | Resolved | §4.8 (mintty, what to do), §4.1 step 1, AC-18; detection labeled [AD ADR-0007], placement/stream/exit code [S-9] |
| QA-S3-07 | Resolved | S-11, §4.1 step 6, AC-25 step 5, §10 (Unix unverified) |
| QA-S3-08 | Resolved | §4.5, AC-10 (starts at 30×6; 1×1, 0×0, 39×8, 40×7, 40×8) |
| QA-S3-09 | Resolved | §4.3, §4.4, AC-02, AC-07 |
| QA-S3-10 | Resolved | §4.10 streams and "nothing else writes", AC-12, AC-13, AC-20 |
| QA-S3-11 | Resolved | §4.10, S-10, AC-20 (no mouse enable sequence), AC-25 step 7 |
| QA-S3-12 | Resolved | §4.12, AC-12 (100-character name in full at 80 columns), §8, §12 hand-off (preview shows full names), P-5 |
| QA-S3-13 | Resolved | §4.6 "Interrupt boundaries", AC-28 |
| QA-S3-14 | Resolved | (a) AC-08; (b) AC-02; (c) BR-04 removed from the ACs and kept in §2 as FR-14's source; (d) AC-14; (e) AC-17 and AC-24; (f) S-8 |
| QA-S3-15 | Resolved | S-12 (optional), AC-08 |

### 2. D-050

Applied correctly:
- OQ-1: the command exists [AD D-050] (§1, §4.12). Its output details stay [S-1].
- OQ-2: the command is kept (§1, §4.12).
- OQ-3: the Ctrl+C **key** exits `4` [AD D-050] (§4.3, §4.6, §5, AC-14). External signals are kept as [S-4], which is a conservative reading of "Ctrl+C during selection". Ctrl+C at confirmation is handed to #13/#14.
- OQ-4: the "manual" level is in the README with evidence rules and "an AC has exactly one level". AC-25 is manual, AC-27 is live, and neither mixes levels.

The README wording is consistent with this spec and with UC-01/UC-02. No earlier AC is invalidated, because no other spec used a mixed level. The only gaps are [S] markings inside AC-25 and AC-27 (QA-S3-21).

### 3. The PO's QA-S3-03 choice (unmarked paste)

**Accepted.** QA agrees that a timing heuristic would be unreliable and would make fast typing flaky, and that inside the selection view an unmarked paste can only toggle or continue, which changes nothing.

**Condition (QA-S3-16):** the stated rationale, "the preview and confirmation stand between", holds only if the **same** paste cannot also answer the confirmation. As specified, it can.

### 4. New findings

#### Major

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-S3-16 | §4.4 unmarked paste, §10, §12 hand-off to #13/#14 | An unmarked paste arrives as keystrokes. Its line break **continues**, and the view closes. Everything after that line break is still queued as terminal input, and the next reader is the UC-04/UC-05 confirmation prompt (plain line input, ADR-0007). A pasted text such as `calc⏎3⏎` or `…⏎y⏎` could therefore answer the BR-04 typed-count or `y`/`yes` confirmation, which must be a deliberate act, without the user ever reading the preview. That is unlikely, but deletion is irreversible, and the §4.4 rationale for accepting the limitation relies on exactly that gate. The UI library flushes pending input only when its reader **starts** (QA-S3-07), not when the view closes, so nothing in the current design discards the rest. | Deterministic fix, no heuristic: (a) add to "Handed to other specs": the UC-04/UC-05 confirmation prompt **discards any input received before the prompt is displayed** (the same mechanism as S-11), with a manual step in those specs (paste `calc⏎3⏎` into the selection in a terminal that does not mark pastes; the prompt still waits). (b) Optionally, in UC-03: input still pending when the view closes is discarded. (c) Correct the §4.4/§10 rationale to rely on (a). |

#### Minor

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-S3-17 | AC-14 real-signal clause, Windows | The phrase "where the OS allows it" leaves the pass condition undefined. On Windows, Go's `os.Process.Signal` supports only `Kill`: any other signal returns `EWINDOWS` (`os/exec_windows.go` L75–77). So a test cannot send SIGINT, SIGTERM or a console-close event to a child process. Ctrl+Break can only be sent with `GenerateConsoleCtrlEvent` to a child started in a new process group **that shares a console**, which `go test` runners without a console do not have. | State the matrix. **Offline, in-process, all OSes:** every path through the library's messages and context cancellation (already in AC-14). **Real child process:** Ctrl+Break on Windows when a console is present; otherwise the test is skipped with the reason recorded and the skip counts as "not verified". SIGINT and SIGTERM on Linux/macOS under AC-26 (CI). **Console close:** not automatable; it is a limitation (see QA-S3-18), or an observation-only step in AC-25. |
| QA-S3-18 | §4.6 row "SIGTERM; console close/logoff/shutdown", §5 | Go maps console close, logoff and shutdown to SIGTERM, and its handler blocks while Windows ends the process after its timeout (`runtime/os_windows.go` L1053–1066). The exit code after a console close is therefore decided by Windows, not RepOps. §5 nevertheless lists "console close/logoff/shutdown" under `4` without qualification, while §4.6 says "best effort" and §10 says the exit code is "undefined". | In §5, keep SIGTERM under `4` and qualify console close/logoff/shutdown as "best effort; the exit code may be set by the OS" (consistent with §10 and D-035). |
| QA-S3-19 | AC-21 and the AC-14 child process vs S-9 | A child process started by a test has pipes for stdin/stdout, so the S-9 check would refuse to open the view and the panic or signal would never be reached. The child must be a **test helper** (the test binary re-executing itself) with the terminal check injected and fakes at the ports. Also, AC-21 requires "the terminal-restore sequences come first" in the child's real output. Whether the library emits those sequences to a non-terminal output is not established, so that clause may be unobservable there. | State in AC-21/AC-14 (or P-7) that the child is a test helper with the injected terminal check (P-2) and fakes, not the shipped binary. Check the restore order in-process (AC-20, which can include a panic case). In the child, keep only output content, no file, and exit code. |
| QA-S3-20 | AC-10 oracle | AC-10 measures widths "with the P-5 function", the same function the implementation uses to clip. If that function is wrong (e.g. it counts an emoji as 1 column), the AC passes and the real terminal still wraps. | Add a fixed-value check of the width function itself: e.g. `日本語` = 6, `😀` = 2, `e` + U+0301 = 1, `\u202e` escape = 6, ASCII = length. Keep AC-25 step 1 (no wrap in real terminals) as the end-to-end check. |
| QA-S3-21 | [S] ties (question 5) | Most ties are correct, but: (a) the safety rule "only continue with ≥1 selected produces a set" is tied to **[S-2]** (§4.6 label, §11 "AC-14 'no set' clauses"). If the owner rejected S-2's contract details, the rule protecting BR-02/FR-14 would go with it. (b) §4.5 first bullet: "at sizes of 40×8 and above" sits in an [AR FR-12] statement, but the 40×8 threshold is S-7. (c) The one-row/clip rule is the same ADR-0007 carry-over as the TTY detection, which revision 2 labels [AD ADR-0007]; for consistency, label it [AD ADR-0007] and keep the details (width rules, mark, 40×8, below-minimum behavior) as S-7. (d) Unmarked [S] parts: AC-13 streams (S-10); AC-24 "no mouse input" (S-10); AC-25 step 1 "rows do not wrap" (S-7), step 2 "below 40×8" (S-7), step 3 "`é` accepted" (S-5), step 4 expected result (S-5, S-10), step 7 "paste works in the shell" (S-10); AC-27 "prints them" (S-1). (e) §11's "QA opinion" column says "Applied" before this re-review; acceptable now that this re-review confirms it, apart from the items listed here. | (a) Label the rule [AR BR-02, FR-14] (with [AD ADR-0007] for "by identifier") and remove the AC-14 "no set" clauses from S-2's AC list, so they stay mandatory. (b) Mark "[S-7] 40×8". (c) Split the labels as described. (d) Add the inline [S-n] marks. Nothing else that depends on an [S] is presented as approved. |

### 5. Updated opinions

- S-1..S-11: QA opinions as in revision 1, with all conditions applied. S-2 additionally needs QA-S3-21(a). S-5 needs QA-S3-16 (in the hand-off).
- S-12: optional. QA has no objection either way.
- No open questions remain for the owner other than approving S-1..S-12.

### Agent summary (re-review)

- Agent: QA
- Issue: #11
- Objective: Re-review the UC-03 spec revision 2 and the README "manual" level (D-050)
- Result: QA-S3-01..15 resolved; D-050 applied correctly; PO's QA-S3-03 choice accepted with a condition. New: 1 Major (QA-S3-16), 5 Minor (QA-S3-17..21). Not yet ready; a small revision 3, then a diff-only QA check
- Files changed: `docs/qa/spec-review-uc-03.md` (this section appended)
- Evidence: document review; Go standard library source (`os/exec_windows.go`, `runtime/os_windows.go`) read from the local toolchain
- Limitations: nothing executed; real-terminal paste behavior unverified
- Blockers: none
- Recommended next action: PO applies QA-S3-16..21 (revision 3); QA checks the diff; owner approves S-1..S-12

## Diff check (revision 3)

> **Date:** 2026-12-07. **Checked:** [uc-03-select-repositories.md](../specs/uc-03-select-repositories.md) revision 3, only the passages for QA-S3-16..QA-S3-21 (the file is untracked, so this was a targeted read, not a `git diff`). Plus a scan of the spec, the README and this file for raw control, format and separator characters (categories Cc, Cf, Zl, Zp). Nothing was executed.

### Verdict

**Ready for owner approval** once one character in AC-10 is fixed (QA-S3-22). That is a mechanical fix; QA only needs to re-run the character scan afterwards, not review again.

### Status

| ID | Status | Where |
|---|---|---|
| QA-S3-16 | Resolved | §12 states the hand-off requirement for #13/#14: the confirmation prompt discards input received before it is displayed, with a manual paste step. §4.1 step 6 and S-11 discard input still pending when the view closes. The §4.4 and §10 rationale now depends on these explicitly. AC-25 step 4 adds the observable `calc⏎3⏎` check (`3` is not run at the shell afterwards). |
| QA-S3-17 | Resolved | AC-14 has a signal matrix: every path in-process on every OS; Ctrl+Break for real on Windows when a console is present, otherwise skipped and counted as "not verified"; SIGINT and SIGTERM for real under CI; console close is a limitation. |
| QA-S3-18 | Resolved | The §4.6 row, §5 and §10 now say "best effort; the exit code may be set by the OS". |
| QA-S3-19 | Resolved | AC-14 and AC-21 run a test-helper child with the terminal check injected and fakes at the ports, asserting only output and exit code. AC-20 checks the restore order in-process, including a panic case. |
| QA-S3-20 | Resolved, except for QA-S3-22 | AC-10 has a fixed-value width oracle (`abc` = 3, `日本語` = 6, U+1F600 = 2, `e` + U+0301 = 1, escape of U+202E = 6). |
| QA-S3-21 | Resolved | §4.6 relabeled [AR BR-02, FR-14] + [AD ADR-0007], and removed from S-2's ACs. "[S-7] at sizes of 40×8" marked. One-row rule labeled [AD ADR-0007], with the details kept as S-7. Inline [S] marks added in AC-13, AC-24, AC-25 steps 1–4 and 7, and AC-27. The §11 AC lists match. |

Nothing new is broken. The §4.6 table, §5, §10, §11 and §12 are consistent with each other.

### New finding

| ID | Severity | Item | Problem | Resolution |
|---|---|---|---|---|
| QA-S3-22 | Minor | AC-10, width oracle | The text "6 for a `…`-style escape" contains a **raw U+202E** (RIGHT-TO-LEFT OVERRIDE, bytes `e2 80 ae`) at line 239. It reverses how the rest of the line displays in editors and on GitHub, and leaves the oracle's escape form ambiguous: the very hostile-text effect NFR-08 guards against, now inside a versioned document. QA's own review file contained the same raw character twice (it was the likely source). QA has replaced it in this file with the literal text `\u202e`. | Replace the character with the literal six-character text `\u202e` (backslash, `u`, `202e`), which is the form `text.Sanitize` produces. Then the clause "adjusted to the sanitizer's documented escape form" can go. |

Note: the #13/#14 confirmation-flush rule is a hand-off requirement. The specs for #13/#14 must carry it with their own label, and the owner approves it there.

### Agent summary (diff check)

- Agent: QA
- Issue: #11
- Objective: Diff-only check of UC-03 revision 3 (QA-S3-16..21)
- Result: all resolved; one new Minor (QA-S3-22, raw U+202E in AC-10); ready for owner approval after that one-character fix
- Files changed: `docs/qa/spec-review-uc-03.md` (this section; also two raw U+202E characters in earlier sections replaced with the literal text `\u202e`)
- Evidence: targeted reading of the revision 3 passages; Python scan for Cc/Cf/Zl/Zp characters (the spec had 1 at line 239; the README had none)
- Limitations: no diff available (untracked file); nothing was executed
- Blockers: none
- Recommended next action: the PO replaces the character; the orchestrator re-runs the scan; owner approval of S-1..S-12
