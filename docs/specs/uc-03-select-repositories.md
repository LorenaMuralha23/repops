# UC-03: Select Repositories Interactively with Name Filter

- **Status: Approved (D-051), 2026-12-07** — all suggestions S-1..S-12 approved, including the optional S-12 (revision 3; QA findings QA-S3-01..QA-S3-22 addressed; OQ-1..OQ-4 decided in D-050)
- **Amended by D-052, 2026-12-07** (still Approved): implementation plan outcomes ([plan](../architecture/plans/uc-03-implementation-plan.md), [QA plan review](../qa/plan-review-uc-03.md)): plan A-7 recorded as a §10 limitation qualifying §4.11; plan A-8 defines "shipped binary" in AC-27; §2 housekeeping note after plan D-2 (no Lip Gloss). No business rule or other AC changed. Every amended passage is marked "amended by D-052"
- **Issue:** [#11](https://github.com/LorenaMuralha23/repops/issues/11)
- **Date:** 2026-12-07
- Structure, labels and AC levels: [docs/specs/README.md](README.md)
- QA review: [spec-review-uc-03.md](../qa/spec-review-uc-03.md)
- Depends on: UC-01 ([spec](uc-01-connect-github-account.md), delivered in #9): guard; UC-02 ([spec](uc-02-list-owned-repositories.md), delivered in #10): complete listing, fields (UC-02 S-7), order (UC-02 S-8), stable identifier (UC-02 §4.1 step 6)
- Feeds: UC-04 visibility ([#13](https://github.com/LorenaMuralha23/repops/issues/13)), UC-05 deletion ([#14](https://github.com/LorenaMuralha23/repops/issues/14)), UC-06 execution and report ([#12](https://github.com/LorenaMuralha23/repops/issues/12))

## 1. Purpose and Scope

The user picks one or more of their own repositories from the complete UC-02 listing, in an interactive terminal view, with a name filter, an always-visible counter and nothing pre-selected (B2-3, D-018). UC-03 changes nothing on GitHub. Its product is the **selected set** (§3), handed to the bulk operations. [AD D-050] UC-03 also ships its own read-only command that runs the selection and prints the selected repositories; the command stays after UC-04/UC-05 exist.

**In scope**

| Item | Source | Label |
|---|---|---|
| Interactive multi-selection, toggle per entry, nothing pre-selected, no "select all" | FR-09, BR-02 | [AR]; key map and input details [S-3] |
| Name filter: case-insensitive substring on the repository name; "no repositories match" | FR-10, D-018 | [AR], [AD D-018]; filter and paste details [S-5] |
| Selection kept across filter changes; the filter never selects or deselects | FR-11, BR-02 | [AR] |
| Selected count always visible | FR-12 | [AR]; counter content [S-6], [S-12]; layout, display width and sizes [S-7] |
| Continuing with 0 selected: message, stay in selection | FR-13, BR-02 | [AR]; message timing [S-8] |
| Every way to leave the selection view, with its exit code; only continue produces a set | FR-14, NFR-05, BR-02 | [AR]; Ctrl+C key [AD D-050]; signals and other endings [S-4] |
| Interactive terminal required; clear failure without one | NFR-11, D-019 | [AR], [AD D-019, ADR-0007]; placement, stream and exit code [S-9] |
| Terminal resize, ≥150 entries, hostile text, terminal restore, type-ahead | FR-12, NFR-09, NFR-08, ADR-0007 | [AR], [AD D-027]; restore details [S-10]; type-ahead [S-11] |
| Listing input and its failure paths, reused unchanged from UC-02 | FR-03, FR-08, FR-40, D-046 | [AR], [AD D-046, D-047] |
| What UC-03 hands off (selected set with stable identifiers, for BR-17) | BR-17, ADR-0005 item 2 | [AR], [AD]; contract details [S-2] |
| Own command that prints the selected set; kept after UC-04/UC-05 | OQ-1, OQ-2 | [AD D-050]; output details [S-1] |

**Out of scope**

| Item | Goes to |
|---|---|
| "Select all" (or select all visible / all matches) | Not in the MVP (BR-02, FR-09) |
| Non-interactive or scripted selection (arguments, files, stdin lists, machine-readable output) | Out of MVP (NFR-11, D-019) |
| Mouse input in the selection view | Not planned (simplicity, [S-10]) |
| Preview, eligibility, skipped reasons, confirmation (typed count / yes), Ctrl+C at confirmation | UC-04 (#13), UC-05 (#14) (BR-03, BR-04, BR-13, BR-21; D-050) |
| Confirmed set, revalidation, execution, report | UC-04/UC-05 previews; UC-06 (#12) (BR-17, FR-29) |
| Filtering on anything but the name | Not planned (D-018 names only the name filter) |
| Listing behavior itself (guard, completeness, fields, order, failures) | UC-02 spec (approved, D-047/D-048/D-049); reused, not redefined |
| Command name and syntax, key-help wording, visual layout, colors | DEV (P-1, P-5) |

**Verification levels.** Behavior of the selection view is verified **offline** by driving the selection model with key, paste and resize messages and inspecting state, rendered view and the raw byte stream sent to a virtual terminal (teatest-style, as in PoC-1; [test strategy](../architecture/test-strategy.md) "TUI" row; [ADR-0007](../architecture/adr/0007-interactive-selection-ui.md)). The virtual terminal does not wrap lines, so one-row-per-entry is verified by **display-width assertions** on every rendered line (AC-10). The flow around the view (terminal check, guard, listing, endings, hand-off, exit codes) is verified offline through the CLI dispatch with fakes at the ports; crash and signal endings are also observed on a **real child process** (AC-14, AC-21). Real-terminal rendering, key handling, paste, console modes and restore are checked by the owner at the **manual** level [AD D-050] (AC-25, offline data) and once on the shipped binary at the **live** level (AC-27). FR-13 "no preview" and FR-14 "no repository changed, no local folder created" are verified at **capability level** here and re-verified end-to-end in #13/#14 (§12).

## 2. Traceability

| Kind | IDs |
|---|---|
| Use case | UC-03 ([mvp.md](../product/mvp.md)), D-017, D-018 |
| Requirements | FR-09, FR-10, FR-11, FR-12, FR-13, FR-14 ([requirements.md](../product/requirements.md)); reused through UC-02: FR-03, FR-05, FR-06, FR-08, FR-40 |
| NFRs | NFR-01, NFR-02, NFR-03, NFR-04, NFR-05, NFR-08, NFR-09, NFR-10, NFR-11, NFR-12 |
| Business rules | BR-02; BR-04 (source of FR-14 only; confirmation is UC-04/UC-05); BR-15; BR-17 (stable identifier carried to the confirmed set) ([business-rules.md](../product/business-rules.md)) |
| Decisions | D-017, D-018, D-019, D-024 and D-035 (crash and report boundary; abrupt termination outside the guarantee), D-025, D-026, D-027 (ADR-0007), D-039 and D-046 (interrupt precedents), D-047, D-048, D-049, **D-050** (OQ-1..OQ-4 of this spec), D-052 (implementation plan amendments) |
| Architecture (constraints) | [ADR-0007](../architecture/adr/0007-interactive-selection-ui.md) (custom Bubble Tea + Lip Gloss model; sanitize at the model boundary; strip control characters from filter input; clip lines so the counter never scrolls away; select by stable ID; detect a missing TTY and fail clearly). Housekeeping note, amended by D-052 (plan D-2): the model is a custom Bubble Tea model **without Lip Gloss**; the view is plain text and RepOps' own copy in it is ASCII-only; the ADR-0007 constraints above are unchanged; [ADR-0008](../architecture/adr/0008-exit-status-codes.md); [PoC-1 results](../architecture/poc-plan.md#poc-1-results) |
| Spec dependency | [UC-02](uc-02-list-owned-repositories.md) §3, §4.1–§4.7, §12; [UC-01](uc-01-connect-github-account.md) S-16 (secrets never in crash output) |
| QA | [UC-03 spec review](../qa/spec-review-uc-03.md): QA-S3-01..QA-S3-15 |

## 3. Definitions

- **Selection view**: the interactive terminal view in which the user moves, filters and toggles entries. It is **open** from its first display until it closes.
- **Entry**: one owned repository from the listing, with its stable repository identifier (UC-02 §4.1 step 6) and the UC-02 fields.
- **Filter**: the text the user has typed or pasted for FR-10. **Active** when non-empty.
- **Visible entries**: the entries whose name matches the active filter (all entries when the filter is empty), in UC-02 S-8 order.
- **Selected set**: the entries toggled on, **whether visible or hidden by the filter** [AR FR-11], identified by stable identifiers, never by name or label [AD ADR-0007]. It is what UC-03 hands off (§4.9). It is **not** the confirmed set of BR-17, which is defined later at the preview (UC-04/UC-05).
- **Continue**: the user's action to finish selecting. **Cancel**: the user's action to leave without a selected set.
- **Marked paste**: a paste the terminal delivers as one bracketed block (bracketed paste mode), which RepOps can tell apart from typed keys. **Unmarked paste**: a paste the terminal delivers as individual keystrokes.
- **Display width**: the number of terminal columns a text occupies, as computed by the width function DEV documents (P-5): wide characters (CJK, most emoji) count 2, combining marks 0, visible escapes their full escaped length.

## 4. Behavior

### 4.1 Order of steps

1. Help for the command → shown, exit `0`; invalid invocation → usage error, exit `2` [AR NFR-05]. Both work without a terminal (CLI level, P-1).
2. [AD ADR-0007], [S-9] Interactive-terminal check (§4.8), **before** the guard: no credential read, no network request when it fails.
3. [AR FR-03], [AD UC-02 §4.1, §4.3] Guard and permission check exactly as UC-02.
4. [AR FR-05, FR-40], [AD UC-02 §4.1, §4.5] Complete listing exactly as UC-02. Nothing is shown until it is complete.
5. Empty account or listing failure → §4.7; the view never opens.
6. Selection view (§4.2–§4.6). [S-11] Input typed before the view is first displayed (e.g. Space or Enter pressed during the listing) is discarded, and input still pending when the view closes (e.g. the rest of an unmarked paste after its line break) is discarded too.
7. Continue with ≥1 selected → hand-off (§4.9). Every other ending → §4.6.

### 4.2 First display

- [AR FR-09] Every entry is shown unselected. Counter shows 0 selected [S-6].
- [AD D-047 (UC-02 S-8)] Entries in case-insensitive ascending name order, as UC-02 shows them.
- [AD D-047 (UC-02 S-7)] Each entry shows the UC-02 fields (name, visibility, description or "no description", last push date or "never pushed", fork, archived, README, both states explicit), within the one-row rule of §4.5 [S-7].
- The cursor is on the first entry. Filter empty. [S-3] A one-line key help is visible (wording by DEV).

### 4.3 Moving, toggling and other keys

- [S-3] Key map (validated in PoC-1): Up/Down move one entry; PgUp/PgDn move one screen; Home/End go to the first/last visible entry; **Space** toggles the entry under the cursor, also while a filter is active; typed printable characters edit the filter (§4.4); Backspace deletes the last filter character; a clear-all key (e.g. Ctrl+U) empties the filter; **Enter** continues; **Esc** clears an active filter, or cancels when the filter is empty; **Ctrl+C** cancels at any point [AD D-050].
- [S-3] The cursor **stops** at the first and last visible entry (no wrap-around).
- [S-3] Keys not in the map (e.g. Tab, function keys, Insert, Delete, Alt+letter, Ctrl+letter other than the bound ones, including Ctrl+A) do nothing: no toggle, no filter change, no cursor move.
- [AR FR-09] Each toggle changes the counter by exactly 1. Toggling acts on one entry, identified by stable identifier [AD ADR-0007]: two entries with the same displayed text toggle independently.
- [AR FR-09, BR-02] No key or action selects or deselects more than one entry. There is no select-all binding.
- Toggling when no entry is visible does nothing; the counter is unchanged.
- The view scrolls so the cursor entry is always on screen (NFR-09: ≥150 entries).
- [S-10] The view uses no mouse input.

### 4.4 Filtering and paste

- [AR FR-10], [AD D-018] The filter matches the repository **name** only, as a case-insensitive substring. [S-5] ASCII case-insensitive on the name as received (GitHub repository names are ASCII; any other character compares exactly).
- Every filter edit recomputes the visible entries immediately; [S-3] the cursor moves to the first visible entry.
- [AR FR-10] No visible entry → the view shows "no repositories match" in place of the entries; the counter stays visible and unchanged.
- [AR FR-11, BR-02] Typing, pasting, editing and clearing never select or deselect. Hidden entries keep their state.
- [S-5] Filter content rules:
  - Typed characters: accepted when printable and not in the UC-02 §3 neutralized set; this includes non-ASCII letters (e.g. `é`, `ç` from dead keys or an input method), which simply match nothing. Neutralized characters are **dropped** (not escaped).
  - Length: at most 100 **code points** (GitHub's maximum name length); further input is ignored. Backspace removes one code point.
  - The filter text is displayed sanitized.
- [S-5] **Marked paste**: the whole pasted block goes into the filter (neutralized characters dropped, spaces kept, cap applied). A marked paste **never** toggles, continues or cancels, whatever it contains (spaces, line breaks, ESC). [S-10] The view enables bracketed paste mode while open.
- **Unmarked paste** (terminal does not mark pastes): RepOps cannot tell it from typing, so each pasted character acts as the key it is (a space toggles, a line break continues). Accepted as a limitation (§10) because: no reliable rule separates fast typing from an unmarked paste; the selection view changes nothing; in the standalone command a wrong continue only prints names; in UC-04/UC-05 the preview and the typed or yes/no confirmation (BR-03, BR-04) stand between any selection and a change, **provided** the rest of the same paste cannot answer that confirmation. That is guaranteed by the hand-off requirement to #13/#14 (§12): the confirmation prompt discards any input received before it is displayed. [S-11] Input still pending when the view closes is also discarded. The owner records, per terminal, whether pastes are marked (AC-25).

### 4.5 Counter, layout, resize and long lists

- [AR FR-12] The selected count is visible in every state of the view, [S-7] at sizes of 40×8 and above: first display, scrolled to the last of ≥150 entries, while filtering, with "no repositories match", after the empty-selection message, after a resize.
- [S-6] The counter line shows the selected count **including entries hidden by the filter**, the total number of entries and, while a filter is active, the number of matches. [S-12] (optional, approved in D-051; QA-S3-15) It also shows how many selected entries are hidden by the filter. Example, not final copy: `3 selected (2 hidden) of 150 · showing 1 match`.
- [AD ADR-0007] ("clip each line to the terminal width so the header/counter never scrolls away") Each entry occupies **exactly one screen row**. [S-7] Every rendered line has a display width ≤ the terminal width and the view has no more lines than the terminal height. A longer entry is clipped **by display width** with a visible truncation mark; a wide character that would straddle the clip column is not split (it is dropped from the row); a visible escape is never cut so that a raw control character appears. The name is shown first, so it is the last part to be clipped. This one-row rule is the ADR-0007 carry-over that keeps the counter on screen; UC-02's "never truncated" rule (UC-02 S-7) applies to the printed list only. The selection state is shown by a text mark, not by color alone.
- [S-7] From 40 columns × 8 rows upward: counter line, filter line, at least one entry row and the key help are visible. Below that size (including starting the view below it), the view shows the counter first, clipped if needed (best effort), and a "terminal too small" message instead of the entries; keys keep working and the state is kept. No size, including 1×1 or 0×0, causes a crash.
- [AR FR-11, FR-12], [S-7] On resize, the view re-renders to the new size; selected set, filter text and cursor entry are unchanged.

### 4.6 Endings

[AR BR-02, FR-14], [AD ADR-0007] (selection by identifier) **Only continue with ≥1 selected produces a selected set. Every other ending produces no set**, whatever the state of the view at that moment; an implementation never reads the selection after the view ends unless the ending was that continue.

| Ending (while the view is open) | Set handed off | What the user sees | Exit | Label |
|---|---|---|---|---|
| Continue with ≥1 selected | Yes (§4.9) | View closes, terminal restored; standalone command prints the set | `0` (standalone); next step decides otherwise | [AD D-050], [S-1], [S-2] |
| Continue with 0 selected | No; the view **stays open** | Message (intent: "select at least one repository"). [S-8] Appears only after a continue attempt; gone when the selected count changes | — | [AR FR-13] |
| Esc with an empty filter | No | Restored; "selection cancelled; nothing was changed" | `4` | [AR FR-14, NFR-05] |
| Ctrl+C key (any state, including after the empty-selection message) | No | As Esc | `4` | [AD D-050] |
| SIGINT delivered from outside; Ctrl+Break (Windows) | No | As Esc | `4` | [S-4] |
| SIGTERM | No | As Esc | `4` | [S-4] |
| Windows console close, logoff or shutdown event | No | As Esc, best effort (the window may already be gone) | `4` best effort; Windows ends the process after its timeout and may set the exit code itself | [S-4]; closed terminal outside the guarantee [AD D-035] |
| Terminal hang-up (SIGHUP, terminal gone) | No | Nothing guaranteed | Not guaranteed | [AD D-035] abrupt termination |
| Terminal input or output error (read or write fails) | No | Restored when possible; short error | `1` | [AR NFR-05, NFR-04] (failure before confirmation) |
| Crash | No | §4.11 | `1` | [AR NFR-05], [AD D-024, D-035] |

[AR FR-14] After any ending without a set, nothing changed on GitHub and RepOps created no file or folder (capability level here; end-to-end in #13/#14).

**Interrupt boundaries** [S-4]: an interrupt (Ctrl+C or signal) **before the view is first displayed**, including after the listing completed, follows D-046 (exit `1`, no view) [AD D-046]. From the first display until the view closes, the table above applies. **After continue**, the next step's rule applies; for the standalone command, printing the set completes and the exit is `0`.

### 4.7 Listing outcomes before the selection view (reused from UC-02)

| Situation | Behavior | Exit | Label |
|---|---|---|---|
| Any guard failure (incl. rate limit and "access restricted"), missing `repo` | UC-02 §4.3 messages; no listing request; **view never opens** | `1` | [AR FR-03], [AD D-043, D-047 (UC-02 S-2)] |
| Listing fails partway, any cause, any pagination check | UC-02 §4.5 messages; no entry shown; **view never opens** | `1` | [AR FR-40], [AD D-047, D-048] |
| Interrupt during guard or listing, or before the first display | UC-02 §4.6; view never opens | `1` | [AD D-046] |
| Crash during guard or listing | UC-02 §4.7 | `1` | [AR NFR-05], [AD D-024, ADR-0008] |
| Complete listing, zero entries | "no repositories found"; **view never opens** (terminal never switched to interactive mode) | `0` | [AR FR-08, NFR-05] |
| Complete listing, ≥1 entry | Selection view (§4.2) | §4.6 | [AR FR-09] |

The selection command calls the same guard and listing code as `repops list` (AC-24).

### 4.8 No interactive terminal

[AR NFR-11], [AD ADR-0007] ("detect a missing TTY and fail clearly"). [S-9] If standard input or standard output is not an interactive terminal (redirected, piped, run without a console, or presented as pipes by a terminal emulator such as Git Bash/mintty), RepOps does not read the credential, contact GitHub or open the view. It writes a message to standard error (intent: "this command needs an interactive terminal; RepOps has no non-interactive mode; run it in Windows Terminal, PowerShell, cmd or another terminal") and exits `1`, never waiting for input and never leaving the terminal in raw mode. Exit `1`, not `2`: the invocation is valid; the environment is not (NFR-05 "could not start"). Help and usage errors still work (§4.1 step 1).

### 4.9 Hand-off (what UC-03 produces)

[AR BR-17], [AD ADR-0005 item 2, UC-02 §4.1 step 6], [S-2] On continue with ≥1 selected, and only then (§4.6), UC-03 hands the next step the **selected set**:

- one item per selected entry, no duplicates, at least one item;
- each item carries GitHub's **stable repository identifier**, the owner login, the name, and the UC-02 field values **as listed**, as GitHub's **raw** text (consumers sanitize before display, NFR-08);
- in display order (UC-02 S-8), not toggle order;
- entries hidden by the active filter included; entries toggled on then off excluded;
- the guard session of this run stays available to the next step (P-6); UC-03 does not re-run the guard or re-list.

UC-03 never re-resolves the set by name and never adds to it. The set is a snapshot; BR-17 revalidates each repository immediately before acting.

### 4.10 Terminal restore and output discipline

[AD D-027, ADR-0007], [S-10]:

- While the view is open, **nothing else** writes to standard output or standard error (no warnings, no logs to the terminal).
- When the view closes (any handled ending of §4.6, including a recovered crash), **every terminal mode the view enabled is disabled** (alternate screen, hidden cursor, bracketed paste, any keyboard-enhancement, mouse or focus reporting) and the terminal or console input and output modes are restored, **before** any further output. Result: cursor visible, typed input echoed, arrow keys and paste work normally in the shell, no leftover colors, and the content shown before the view is back (the view does not remain in the scrollback).
- Streams: the view is drawn on the terminal (standard output, required to be a terminal by S-9); the printed set [S-1] goes to standard output; cancel and error messages go to standard error (as `repops list`, D-048).
- Abrupt termination (forced kill, hang-up, closed window) is outside this guarantee [AD D-035].

### 4.11 Unexpected internal error during selection

[AR NFR-05, NFR-04, NFR-01, BR-15], [AD D-024, D-035, ADR-0008, UC-01 S-16] A crash in the selection view (update, render, or any background work of the view) is a failure before confirmation:

- terminal restored first (§4.10);
- RepOps shows **only** its short error: **no panic value, no stack trace, no file created** (in the working directory or elsewhere), whatever the environment, including debug variables of the UI library (e.g. `TEA_DEBUG`). The UI library's own panic output is suppressed and RepOps' handler is the only one (mechanism by DEV, P-7);
- no set handed off or printed, no report; exit `1`.

[AD D-052] Qualification (amended by D-052, plan A-7): this guarantee covers RepOps code and the view's update, render and background work run by RepOps; a panic inside the UI library's own goroutines is outside RepOps' handler (§10).

### 4.12 Standalone command

[AD D-050] UC-03 ships its own command (name and syntax per DEV, P-1): guard → listing → selection view. It is read-only and is kept after UC-04/UC-05 exist. [S-1] On continue with ≥1 selected, after the terminal is restored, it prints to standard output the selected names, **full and never clipped**, sanitized, one per line in display order, then the count (intent: "1 repository selected" / "N repositories selected"); identifiers are not printed; exit `0`. All other endings follow §4.6. UC-04/UC-05 call **the same** selection step and receive the set (§4.9) instead of printing it.

## 5. Exit Status

Per NFR-05 / ADR-0008:

| Code | Cases in this UC |
|---|---|
| `0` success | Help (§4.1); standalone command, continue with ≥1 selected [AD D-050], [S-1]; empty account (FR-08) |
| `1` failure | Not an interactive terminal [S-9]; every guard and listing failure (§4.7); interrupt before the view is displayed [AD D-046]; terminal input/output error during the view; crash (§4.11) |
| `2` usage error | Invalid invocation (CLI level, P-1) |
| `3` partial failure | Not applicable |
| `4` cancelled | Esc [AR NFR-05]; Ctrl+C key [AD D-050]; SIGINT, Ctrl+Break, SIGTERM while the view is open [S-4]; Windows console close/logoff/shutdown while the view is open: **best effort**, the exit code may be set by the OS [S-4], [AD D-035] |

When UC-04/UC-05 call the selection step, continue does not end the run; those flows decide the exit status. Cancel during their selection step is still `4`.

## 6. Messages

**Shown**: entries (§4.2, §4.5); counter [S-6], [S-12]; filter text (sanitized); "no repositories match" [AR FR-10]; empty-selection message [AR FR-13]; "terminal too small" [S-7]; key help [S-3]; cancel message [AR FR-14]; no-terminal message with what to do [S-9]; [S-1] printed set and count; UC-02 messages for every listing outcome (§4.7), unchanged.

**Never shown, logged or written to a file RepOps creates** [AR NFR-01, NFR-02, BR-15]: tokens, authorization headers, the keychain value, panic values, stack traces (§4.11). The stable identifier is not displayed (not a secret).

**Sanitization** [AR NFR-08], [AD D-047 (UC-02 S-14)]: every GitHub-provided string in the view and in the printed set is sanitized with the UC-02 §3 neutralized set (visible escapes), at the model boundary, before layout and clipping [AD ADR-0007]. The filter drops those characters instead [S-5].

All messages in English [AR NFR-12]; each error states what failed and, when known, what to do [AR NFR-04].

**Message intents** (not final copy): counter (selected, total, matches, [S-12] hidden); "no repositories match"; "select at least one repository"; "terminal too small"; "selection cancelled; nothing was changed"; "needs an interactive terminal; no non-interactive mode; run it in Windows Terminal, PowerShell, cmd or another terminal"; [S-1] "N repositories selected" / "1 repository selected"; short internal-error message (as UC-02 §4.7).

## 7. Acceptance Criteria

Offline ACs use: the UC-02 fakes (gateway, credential store, fixed time zone, sentinel secrets); for the view, the selection model driven by key, marked-paste and resize messages, with state, rendered view and the raw byte stream to a virtual terminal inspected (PoC-1 method); an injectable terminal check (P-2); a display-width function (P-5); and a **fake caller** that invokes the selection step and records what it receives (selected set, or "no set" with the ending). "Runs the selection" means through the CLI dispatch with the standalone command (P-1) or through the fake caller where stated. ACs on an [S-n] apply only if the owner approves it; partial dependencies are marked inline. Fixture `F3`: owned repositories `beta`, `Alpha`, `gamma` with distinct identifiers. AC-01..AC-26 keep their revision-1 numbers; AC-27 and AC-28 were added in revision 2.

**Start, keys and toggling**

- **AC-01** (FR-09, FR-12; offline) Given listing `F3`, when the selection view starts, then it shows `Alpha`, `beta`, `gamma` in that order, none selected, the counter shows 0, and the cursor is on `Alpha`. The gateway recorded no write request.
- **AC-02** (FR-09, BR-02; offline) Given `F3` in the view, when the user toggles `Alpha`, then `beta`, then `Alpha` again, then the counter reads 1, 2, 1 and only `beta` is selected. Given 0 selected, Ctrl+A leaves the counter at 0. [S-3] Given a fresh view with 1 selected for each case: Tab, F1, Insert, Delete, Alt+a and Ctrl+B each leave selection, filter and cursor unchanged; Up on the first entry and Down on the last leave the cursor where it is; Up/Down, PgUp/PgDn, Home/End and the clear-all key leave the counter unchanged. Enter, Esc and Ctrl+C are covered by AC-11, AC-12, AC-13 and AC-14.
- **AC-03** (FR-09, ADR-0007; offline, fake caller) Given two entries with the **same name** and distinct identifiers (fake data), when the user toggles the first and continues, then the counter is 1 and the fake caller receives only the first identifier.

**Filter and paste**

- **AC-04** (FR-10, D-018; offline) Given entries `Calculator`, `my-calc`, `CALC-legacy`, `clock` and 1 selected (`clock`), when the user types `calc`, then exactly `Calculator`, `CALC-legacy`, `my-calc` are visible (S-8 order) and the counter still shows 1. Typing `CALC` instead gives the same entries. An entry whose **description** contains `calc` but whose name does not is not visible.
- **AC-05** (FR-10, FR-12; offline) Given 2 selected, when the user types `zzz`, then the view shows "no repositories match", no entry, and the counter still shows 2. Pressing the toggle key then leaves the counter at 2.
- **AC-06** (FR-11, BR-02; offline) Given `F3`, when the user selects `Alpha`, types `gam` (hiding `Alpha`), selects `gamma`, and then clears the filter, separately with Backspace until empty, with the clear-all key [S-3] and with Esc, then in each run `Alpha` and `gamma` are selected and the counter shows 2 throughout.
- **AC-07** [S-5] (FR-10, BR-02, NFR-08; offline) Given 0 selected, when the user makes a **marked paste** of `"a b\r"`, then the filter is `a b`, the counter is 0, the view is still open and no empty-selection message is shown. Given 1 selected, a marked paste of `" \r\x1b"` leaves the counter at 1, the view open and the filter ` ` (one space). A marked paste containing ESC, CR, LF, TAB, U+202E and U+200B around `calc` gives the filter `calc` and filters as AC-04. Given 101 typed code points including `é`, the filter holds the first 100 code points; given the filter `café`, Backspace leaves `caf`. A typed `é` is accepted into the filter. Given names `a-b`, `a.b`, `a_b`, filter `-` shows only `a-b`.

**Counter, layout, resize, long lists**

- **AC-08** (FR-12, NFR-09; offline) Given 200 entries and 3 selected, then the counter line is rendered and shows 3 at sizes 80×24, 40×8 and 200×60; after moving to entry 200 with End and with repeated Down; with "no repositories match"; and after resizing 80×24 → 40×8 → 120×40. Toggling entry 200 makes it 4. Given 0 selected and a continue attempt, the counter is rendered next to the empty-selection message. [S-6] The line also shows the total 200 and, with a filter active, the number of matches. [S-12] With 3 selected and a filter hiding 2 of them, it shows 2 hidden.
- **AC-09** (BR-17, FR-11; offline, fake caller) [S-2] Given `F3`, when the user selects `gamma` and `Alpha` (in that order), types `bet` and continues, then the fake caller receives exactly two items, `Alpha` then `gamma`, each with its fixture identifier, owner login, name and the UC-02 field values of the fixture as raw text; `beta` is not included. Given instead `Alpha` toggled on then off and `beta` on, the caller receives only `beta`. The set is received once; no request is sent after the view opened.
- **AC-10** [S-7] (FR-12, NFR-08, ADR-0007; offline) **Width oracle**: the P-5 width function returns these fixed values, independent of its implementation: `abc` = 3, `日本語` = 6, `😀` (U+1F600) = 2, `e` + U+0301 (combining acute) = 1, the visible escape of U+202E = the escape's ASCII length (6 for a `\u202e`-style escape; adjusted to the sanitizer's documented escape form). Display width is then measured with that function on every rendered line. Given entries with a 100-character name, a 2,000-character description, and descriptions in Japanese (CJK), with single emoji, with an emoji ZWJ sequence (escaped), with combining marks, and with a wide character placed so that it straddles the clip column, at 40, 80 and 81 columns and heights 8 and 24: every rendered line's display width ≤ the terminal width, the number of rendered lines ≤ the terminal height, each entry is one row with the truncation mark when clipped, and the counter line is present. At 140 columns the 100-character name is visible in full. Given the view **starts** at 30×6, it shows the counter and "terminal too small"; resizing through 1×1, 0×0, 39×8 and 40×7 causes no crash and keeps selection, filter and cursor entry; at 40×8 the full guarantee of §4.5 holds. The selection mark is a visible character on every selected row.

**Endings**

- **AC-11** (FR-13, BR-02; offline) Given 0 selected, with and without an active filter, when the user continues, then the empty-selection message is shown, the view is still open, the fake caller has received nothing, no set is printed, and RepOps has not exited. [S-8] The message is absent on first display and gone once the selected count changes.
- **AC-12** [S-1] (D-050, FR-09, NFR-05, NFR-08; offline) Given `F3` through the CLI dispatch, when the user selects `gamma` and `Alpha` and continues, then after the view closes standard output lists `Alpha` and `gamma` (one per line, S-8 order) and "2 repositories selected"; no identifier is printed; exit `0`. With 1 selected it says "1 repository selected". Given an 80-column terminal and a selected 100-character name, the printed name is complete, without a truncation mark.
- **AC-13** (FR-14, NFR-05; offline) Given 2 selected and an empty filter, when the user presses Esc, then the view closes, the output says the selection was cancelled and nothing changed ([S-10] on standard error, with nothing printed on standard output), the fake caller receives "no set", exit `4`. Given an active filter, the first Esc clears the filter (view open, counter unchanged) [S-3] and the second Esc cancels as above.
- **AC-14** (FR-14, NFR-05, BR-02, D-050; offline) Given the view open with 3 selected, separately with an empty filter, an active filter, and (with 0 selected) right after the empty-selection message, when the user presses the Ctrl+C key, then each run ends as AC-13: no set, cancel message, exit `4`. [S-4] Given the view open with 3 selected, each signal ending delivers **no set** to the fake caller, prints nothing on standard output, and exits `4`, verified per this matrix:

  | Path | How it is driven | Where | If not possible |
  |---|---|---|---|
  | SIGINT, Ctrl+Break, SIGTERM, console close (as the program receives them) | In-process: the UI library's interrupt and quit messages and the run-context cancellation, exactly as production maps each signal (P-3) | Offline, every OS | — |
  | Ctrl+Break, real | `GenerateConsoleCtrlEvent` to a **test helper** child (below) started in a new process group sharing a console | Windows, when the test run has a console | Test skipped with the reason recorded; the skip counts as **not verified** |
  | SIGINT and SIGTERM, real | Signal sent to the test helper child | Linux/macOS, under AC-26 (CI) | Not verified until CI exists |
  | Console close, logoff, shutdown, real | Not automatable (Go cannot send these to a child) | — | Limitation (§10); exit code best effort (§5) |

  The child is a **test helper** (the test binary re-executing itself) with the terminal check injected as "is a terminal" (P-2) and fakes at the ports, not the shipped binary; in the child only output content and exit code are asserted (restore order is AC-20). Given the terminal reader or writer fails while the view is open, then no set, a short error, exit `1`.
- **AC-15** (FR-14; offline, capability level) Given any UC-03 run that ends by any §4.6 ending or any §4.7 outcome, then the gateway recorded no visibility-change or delete request and no request after the view opened, RepOps created no file or folder (working directory and temporary directory compared before and after), and the credential store changed only if the guard refreshed the credential.
- **AC-28** [S-4] (D-046, NFR-05; offline) Given the listing has completed and the view has not been displayed yet, when an interrupt arrives, then the view never opens, no set, exit `1`. Given the standalone command after continue, when an interrupt arrives while the set is printed, then the full set is printed and the exit is `0`.

**Listing outcomes and environment**

- **AC-16** (FR-08, NFR-05; offline) Given a complete listing with zero entries, when the user runs the selection, then the output says "no repositories found", the view never opens (the fake terminal records no switch to interactive mode), exit `0`.
- **AC-17** (FR-03, FR-40, D-043, D-046; offline) Given, separately, no stored credential; a credential rejected at `GET /user`; a rate limit at `GET /user`; granted permissions without `repo`; page 2 of the listing failing with a 500; and an interrupt while page 2 is pending, when the user runs the selection, then each run shows the UC-02 message for that case, no entry is shown, the view never opens, exit `1`.
- **AC-18** (NFR-11, NFR-05, ADR-0007; offline) Given standard input not a terminal, and separately standard output not a terminal, when the user runs the selection, then RepOps exits without waiting for input and the view never opens. [S-9] Standard error says an interactive terminal is needed and where to run it, the credential store was not read, the gateway recorded no request, exit `1`. With standard input not a terminal, help for the command exits `0` and an invalid invocation exits `2`.

**Hostile text, restore, crash**

- **AC-19** (NFR-08; offline) Given names and descriptions containing OSC title sequences (`ESC ] 0 ; … BEL`), CSI color and clear-screen sequences, `\r`, `\n`, TAB, DEL, U+0085, U+009B, U+202E, U+200B, U+2028 and U+2029, when the view renders (and, [S-1], when the set is printed), then none of those characters from fixture data appears raw in the byte stream (each is a visible escape), the only escape sequences in the stream are the view's own, each repository occupies one row, and the counter value is correct. [S-7] At 40 columns, with clipping falling inside a visible escape, no raw control character appears and the line's display width ≤ 40.
- **AC-20** [S-10] (ADR-0007, FR-14; offline) Given the view open, when it ends by continue, Esc, Ctrl+C key, each in-process [S-4] signal path of AC-14, and a forced panic in the update step (recovered by RepOps' handler, §4.11), then in each case the byte stream contains, **before** any message or printed set, the sequences that disable every mode the view enabled (alternate screen, hidden cursor, bracketed paste, and any keyboard, mouse or focus reporting it enabled), and the stream never contains a mouse-reporting enable sequence. Between the first display and the close, nothing other than the view is written to standard output or standard error. (Console input/output modes are checked in AC-25.)
- **AC-21** (NFR-05, NFR-04, NFR-01, BR-15, ADR-0008, D-024, D-035; offline, child process) Given a forced panic whose value contains a sentinel, separately in the view's update step, in its render step and in a background command of the view, with `TEA_DEBUG=true` set in the environment and a fresh working directory, when RepOps runs as a **child process**, a test helper as in AC-14 (terminal check injected, fakes at the ports, not the shipped binary), with its real standard output and standard error captured, and ends, then: the only error text is RepOps' short error; the sentinel, the text of a panic value, `goroutine`, a stack frame and the UI library's panic banner appear nowhere in standard output or standard error; no file (e.g. `bubbletea-panic-*.log`) is created in the working directory; no set is printed or handed off; no report; exit `1`. (The restore-before-output order for a panic is checked in-process, AC-20.)

**Cross-cutting**

- **AC-22** (NFR-01, NFR-02, BR-15, NFR-10; offline) Given sentinel tokens, when every flow above runs, then no sentinel appears in any output, log, file or recorded URL, and every recorded request goes to GitHub's API only.
- **AC-23** (NFR-12, NFR-04; review) Given the message catalogue for this UC, then every message is English and states what happened and, when known, what to do.
- **AC-24** (FR-09, BR-02, ADR-0007, FR-03, FR-40; review) Given the selection code, then entries are keyed by stable identifier; no action changes more than one entry's state; no select-all binding exists; filter edits never touch the selected set; the selection is read only on the continue-with-≥1 path; the view uses the ADR-0007 model (no `huh`), [S-10] with no mouse input; the UI library's panic catcher is disabled and RepOps' handler is the only one; and the command calls the same guard and listing functions as `repops list`.
- **AC-26** (NFR-03; CI) Given CI runners on Windows, macOS and Linux, the offline ACs pass on each. *Until CI exists (separate owner authorization), Windows only (D-025).*

**Real terminals**

- **AC-25** (FR-09..FR-14, NFR-08, NFR-11, ADR-0007, D-050; **manual**) The owner runs the **production selection step** with a fake gateway and offline fixture data (harness per P-4; no GitHub access), in Windows Terminal, PowerShell/conhost and cmd (Windows only, D-025), and records the evidence the README requires. Fixture: ≥200 entries including hostile entries (as AC-19), at least one Japanese and one emoji description, and `Calculator`, `my-calc`, `CALC-legacy`, `clock`. Steps and expected results:
  1. Hostile entries appear as visible escapes; no title change, screen clear, colors, links or bell from data; U+202E reads left to right; each repository on one row; [S-7] CJK and emoji rows do not wrap.
  2. Counter visible at start, while holding Down to the last entry, and while resizing the window; [S-7] including below 40×8 ("terminal too small") and back.
  3. `calc` shows exactly the three matches; `zzz` shows "no repositories match" with the counter unchanged; typing `é` with the ABNT2 layout (dead key) triggers no toggle, continue or cancel; [S-5] it is entered in the filter.
  4. Paste `calc` followed by a line break, and separately a text with a space: record whether the terminal marked the paste and what happened. [S-5], [S-10] Expected for a marked paste: all text in the filter, no toggle, no continue. [S-11] In a terminal that does **not** mark pastes, with the standalone command, paste `calc⏎3⏎`: record what happened; expected: the view continues, and `3` is **not** run or echoed at the shell prompt afterwards (pending input discarded at close).
  5. Type-ahead [S-11]: hold Space and press Enter while the listing runs (harness delay): the view starts with 0 selected and no message.
  6. Enter with 0 selected shows the message and stays.
  7. Esc (twice when a filter is active) and, separately, the Ctrl+C key: prompt back, cursor visible, typed input echoes, [S-10] arrow keys and paste work normally in the shell, no leftover colors, previous scrollback back, cancel message, exit `4` (`$LASTEXITCODE` / `%ERRORLEVEL%`).
  8. [S-1] Select 2 and continue: both full names printed, exit `0`.
  9. [S-9] Redirected input (`< nul`), output to a file (`> out.txt`) and piped output (`| more`): the clear message on standard error, exit `1`, no hang, terminal not left in raw mode. Git Bash/mintty: record whether the view works or the clear message appears; never a hang.
- **AC-27** (D-050, FR-09, FR-14; **live**, machine account only, read-only, owner approval before the run, D-026) On the **shipped binary**, connected as the machine account: the view shows the same names as `repops list`; selecting 2 and continuing [S-1] prints them, exit `0`; a second run cancelled with Ctrl+C exits `4`. Nothing is changed on GitHub. This is the only check on the shipped binary against real GitHub. [AD D-052] (amended by D-052, plan A-8) Until a release pipeline exists, the "shipped binary" is a build of `./cmd/repops` at the checked commit, with `GOTOOLCHAIN=local` and no build tags.

## 8. Edge Cases

- One repository only: the view opens; selecting it and continuing hands off a set of 1.
- The user toggles every entry one by one: allowed (no limit); the counter equals the total.
- Continue while "no repositories match" is shown and ≥1 hidden entry is selected: continue succeeds with the hidden entries (FR-11); [S-12] the counter shows them as hidden.
- Two entries with the same displayed text (impossible for one owner's names, but possible after sanitization or clipping): toggled independently by identifier (AC-03).
- Two long names with a common prefix may look identical in a clipped row; the printed set [S-1] and the UC-04/UC-05 preview show full names (§12).
- A repository renamed, deleted, created or changed on GitHub while the view is open: not reflected; BR-17 revalidates later.
- A long time in the view: the access token may near expiry; the bulk operations' pre-execution refresh handles it (D-034(4), UC-06). UC-03 sends no request after the view opens.
- Terminal without color support or with colors disabled: selection state still visible (text mark, [S-7]).
- A pasted filter with a space: kept; matches nothing (GitHub names contain no spaces).

## 9. Security Notes

- [AR NFR-08], [AD ADR-0007] Repository text is sanitized at the model boundary before layout and clipping; data is never interpreted as keys or terminal commands.
- [S-5] Filter input drops neutralized characters, so no typed or pasted sequence reaches the terminal raw through the filter echo; a marked paste never triggers an action.
- [AD ADR-0007], [AR BR-17] Selection by stable identifier; no re-resolution by name. Only continue with ≥1 selected produces a set (§4.6).
- [AR NFR-01, BR-15] No panic value, stack trace or crash file from RepOps or its UI library (§4.11, AC-21).
- UC-03 sends no request after the listing; it changes nothing on GitHub and creates no file.
- [S-9] Without a terminal, RepOps stops before reading the credential or contacting GitHub.

## 10. Known Limitations

- The selected set is a snapshot of the listing; changes on GitHub during selection are caught only by BR-17 revalidation later.
- [S-5] **Unmarked paste**: where the terminal does not mark pastes (or the mode is not honored), pasted text is indistinguishable from typing: a pasted space toggles and a pasted line break continues. Nothing is changed by the selection. The UC-04/UC-05 preview and confirmation are the gate **only because** the rest of a paste can never answer the confirmation: the confirmation prompt discards any input received before it is displayed (hand-off requirement to #13/#14, §12; QA-S3-16), and [S-11] UC-03 also discards input pending when the view closes. Without that hand-off requirement, a paste such as `calc⏎3⏎` or `…⏎y⏎` could answer a BR-04 confirmation unseen. Which Windows terminals mark pastes is recorded in AC-25.
- [S-11] Discarding type-ahead is confirmed by reading the UI library's Windows input code only (QA review); macOS/Linux behavior is unverified until CI or a manual check there.
- [S-7] The view clips long rows; full text is available through `repops list`. A description that itself ends with the truncation mark character looks clipped (names are ASCII, so the mark is unambiguous in the name column, P-5). East-Asian ambiguous-width characters may still misalign in some terminals (cosmetic; the line budget follows the documented width function).
- [AD D-025] Validated on Windows only until CI exists; real-terminal checks (AC-25) cover Windows terminals only. Git Bash/mintty is likely refused as "not a terminal" (clear message, exit `1`). Observed in the AC-25 run (2026-12-08): the owner reported that the selection view opened from Git Bash; only that was recorded ([#11](https://github.com/LorenaMuralha23/repops/issues/11)).
- [AD D-035] A forced kill, terminal hang-up or closed window may leave the terminal unrestored and the exit code undefined; RepOps cannot act in that case. After a Windows console close, logoff or shutdown, Windows ends the process after its timeout, so exit `4` is best effort (§5).
- [S-4] Signal endings are verified with real signals only partly: real Ctrl+Break on Windows only when the test run has a console (otherwise skipped, "not verified"); real SIGINT/SIGTERM on Linux/macOS only once CI exists; console close, logoff and shutdown are never sent by a test (AC-14 matrix).
- [AD D-052] (amended by D-052, plan A-7; owner-approved) A panic inside the UI library's own goroutines (not RepOps code, e.g. its renderer ticker or input reader) is outside RepOps' handler; Go prints it and exits `2`. This qualifies the §4.11 guarantee ("whatever the environment"). These goroutines only process RepOps' sanitized view text and terminal input.
- Screen readers and accessibility of the interactive view are not addressed in the MVP.
- No progress indicator during the listing (UC-02 §10).

## 11. Suggestions for Approval

"ACs" lists the ACs (or AC parts) each Suggestion makes mandatory. QA opinions from the [UC-03 spec review](../qa/spec-review-uc-03.md); revision 2 applies every condition QA set. D-050 decided OQ-1..OQ-4; S-1 and S-4 now cover only what D-050 left open.

| ID | Suggestion | ACs | QA opinion |
|---|---|---|---|
| S-1 | Output of the D-050 command: on continue, selected names on stdout, full and never clipped, sanitized, display order, then "N repositories selected"; no identifiers; exit `0` | AC-12; AC-19, AC-25 step 8, AC-27 and AC-28 printed-set clauses | **Supports**, with full names on stdout (QA-S3-10, QA-S3-12). Applied |
| S-2 | Hand-off contract: ≥1 item, no duplicates, stable identifier + owner + name + UC-02 values as raw text; display order; hidden-but-selected included; guard session kept; no re-listing. (The rule "only continue with ≥1 selected produces a set" is [AR BR-02, FR-14], not part of S-2) | AC-09 | **Supports**, with the raw-values note; the "only continue" rule moved to [AR] (QA-S3-21(a)). Applied |
| S-3 | Key map from PoC-1 (Up/Down, PgUp/PgDn, Home/End, Space, Backspace, clear-all key, Enter, Esc clears filter or cancels); cursor stops at the ends; unbound keys do nothing; cursor to first match after each filter edit; one-line key help | AC-02 key clauses, AC-06 clear-all key, AC-13 Esc-clears-first | **Supports** (validated in PoC-1), with unbound keys and no wrap (QA-S3-09). Applied |
| S-4 | Signals while the view is open (SIGINT, Ctrl+Break, SIGTERM; Windows console close/logoff/shutdown best effort) are a cancel: no set, exit `4`; interrupt before the first display follows D-046 (`1`); after continue, printing completes (`0`). Ctrl+C key itself is D-050 | AC-14 signal matrix, AC-20 signal clauses, AC-28 | **Supports `4`**, with every ending defined, "no set" on all of them (QA-S3-02) and the boundaries (QA-S3-13). Applied |
| S-5 | Filter: ASCII case-insensitive on the raw name; typed printable non-neutralized characters accepted (incl. non-ASCII); neutralized characters dropped; 100 code points, Backspace removes one; **marked paste goes entirely into the filter and never toggles, continues or cancels**; unmarked paste is a documented limitation | AC-07; AC-25 steps 3–4 (S-5 parts) | **Supports**, with the paste rule (QA-S3-03) and units (QA-S3-09). PO's choice (unmarked paste as a limitation, no heuristic) **accepted with the condition** QA-S3-16: the #13/#14 confirmation prompt discards input received before it is shown (§12). Applied |
| S-6 | Counter shows selected (incl. hidden), total, and matches while filtering | AC-08 total/matches clause | **Supports** |
| S-7 | Details of the one-row rule (the rule itself is [AD ADR-0007]): clipping by **display width** (wide characters not split, escapes not cut), name first; text selection mark; guarantee from 40×8; below, counter first (best effort) + "terminal too small", state kept, no crash at any size; resize keeps state | AC-10 (incl. fixed-value width oracle); AC-19 clipping clause; AC-25 steps 1–2 (S-7 parts) | **Supports, with conditions**: display-width clipping (QA-S3-04) with a fixed-value oracle (QA-S3-20), full names where the user commits (S-1, UC-04/05 preview; QA-S3-12), text mark, degenerate sizes (QA-S3-08). Applied |
| S-8 | Empty-selection message only after a continue attempt; gone when the selected count changes | AC-11 timing clause | **Supports**, reworded per QA-S3-14(f). Applied |
| S-9 | Terminal check (stdin **and** stdout) before the guard: message on stderr with where to run it, no credential read, no request, exit `1` (not `2`); help and usage errors still work. Detection itself is the ADR-0007 carry-over | AC-18 S-9 clauses; AC-25 step 9 | **Supports**, with the "what to do" hint and help/usage cases (QA-S3-06). Applied |
| S-10 | On every handled ending, every mode the view enabled is disabled and console modes restored before any output; bracketed paste enabled while open; no mouse input; nothing else writes while the view is open; streams as `repops list` | AC-20; AC-13 and AC-24 S-10 clauses; AC-25 steps 4 and 7 (S-10 parts) | **Supports**, with "every mode enabled is disabled" and no mouse (QA-S3-11), and stream rules (QA-S3-10). Applied |
| S-11 | Input typed before the view is first displayed is discarded (no toggle or continue from type-ahead), and input still pending when the view closes is discarded | AC-25 step 5; AC-25 step 4 (unmarked `calc⏎3⏎` clause) | **Supports** (QA-S3-07; pending-input-at-close is QA-S3-16(b)); Unix unverified (§10) |
| S-12 | Counter also shows how many selected entries are hidden by the filter (optional) | AC-08 hidden clause | **Optional**, for the owner (QA-S3-15); not a safety defect, the preview is the backstop. Approved by the owner (D-051) |

## 12. Open Points

**Open questions for the owner**

None. [AD D-051] The owner approved S-1..S-12 (§11), including the optional S-12.

**Owner decisions recorded (D-050)**

- OQ-1 → [AD D-050] UC-03 ships its own read-only command that runs the selection and prints the selected repositories (§4.12).
- OQ-2 → [AD D-050] The command is kept after UC-04/UC-05 exist.
- OQ-3 → [AD D-050] The Ctrl+C key during selection exits `4`, like Esc; D-039/D-046's `1` stays for interrupting a pending network step; #13/#14 decide Ctrl+C at confirmation consistently.
- OQ-4 → [AD D-050] The **manual** AC level is added to [README](README.md) with evidence rules; AC-25 is split into AC-25 (manual) and AC-27 (live).

**PO choices on QA findings** (for QA re-review)

- QA-S3-03: unmarked paste is **not** blocked by a heuristic (e.g. key-burst timing): no reliable rule separates it from fast typing, a heuristic would make typing flaky, and the selection changes nothing (the preview and confirmation are the gate). It is a documented limitation (§10) with a manual record per terminal (AC-25 step 4). QA accepted it with the condition QA-S3-16, applied as a hand-off requirement to #13/#14 (below) plus [S-11] discarding pending input at view close.
- QA-S3-15: adopted as optional S-12 for the owner.
- QA-S3-14(e): both options applied (AC-17 extended and an AC-24 review clause).

**Technical points for DEV** (not decided here)

- P-1: command name and syntax (D-050 fixes that the command exists); key-help wording; visual layout within §4.5.
- P-2: interactive-terminal detection on Windows (console handles, Windows Terminal, conhost), macOS/Linux and Git Bash/mintty, and how tests inject it.
- P-3: how Ctrl+C, SIGINT, Ctrl+Break, SIGTERM and console close reach the program while the view is open (key event vs signal; the UI library maps SIGTERM to a normal quit), so each ends as §4.6 with no set; how AC-14 drives each path.
- P-4: an offline harness (fake gateway, hostile fixture data, optional listing delay for type-ahead) for AC-25, running the production selection step without adding a user-facing option to the shipped product.
- P-5: the display-width function and its library; truncation mark (non-ASCII, unambiguous in the ASCII name column); clipping that keeps escapes intact and wide characters unsplit.
- P-6: how the guard session and the selected set are passed to UC-04/UC-05 (ports, types); `teatest` pinning (ADR-0007).
- P-7: suppressing the UI library's panic catcher and output (incl. `TEA_DEBUG` file) so RepOps' handler is the only one; how AC-21 runs the child process.

**Handed to other specs**

- UC-04 (#13), UC-05 (#14), **requirement (QA-S3-16)**: the confirmation prompt **discards any input received before it is displayed** (same mechanism as S-11), so the remainder of a paste or type-ahead can never answer a BR-04 confirmation. Their specs include a manual step: in a terminal that does not mark pastes, paste `calc⏎3⏎` (and `…⏎y⏎`) into the selection; the confirmation prompt still waits for input.
- UC-04 (#13), UC-05 (#14): build the preview from the selected set (§4.9); the preview shows **full, unclipped names**; re-verify FR-13 "no preview with an empty selection" and FR-14 "cancel before confirmation: no repository changed, no local folder created" end-to-end; cancel during their selection step exits `4`; decide Ctrl+C at the preview/confirmation prompt consistently (D-050; QA expects `4`); state whether "back to selection" exists from the preview.
- UC-06 (#12): the confirmed set (BR-17) derives from the preview of this selected set; identifiers carried from UC-02 through UC-03.
