# QA Review: UC-03 Implementation Plan (Select Repositories)

> **Status:** QA review of a Draft plan, 2026-12-07. Issue [#11](https://github.com/LorenaMuralha23/repops/issues/11).
> **Reviewed:** [uc-03-implementation-plan.md](../architecture/plans/uc-03-implementation-plan.md) (Draft, untracked on branch `docs/11-plan-select-repositories`; D-1..D-13, A-1..A-12, 5 slices). Checked against: the [UC-03 spec](../specs/uc-03-select-repositories.md) (Approved, D-051; AC-01..AC-28, S-1..S-12), [spec review](spec-review-uc-03.md), [specs README](../specs/README.md) (AC levels, manual), [ADR-0002](../architecture/adr/0002-architecture-style.md), [ADR-0007](../architecture/adr/0007-interactive-selection-ui.md), [ADR-0008](../architecture/adr/0008-exit-status-codes.md), [ADR-0009](../architecture/adr/0009-distribution-and-packaging.md) item 5, [test strategy](../architecture/test-strategy.md), [decisions](../decisions.md) (D-025..D-027, D-035, D-041, D-042, D-046, D-048, D-050, D-051), the UC-01 and UC-02 specs (interrupt rows), and the current code (`cmd/repops/main.go`, `internal/core/text/safetext.go`, `internal/cli` interrupt messages).
> **Source read (read only, local module cache and toolchain):** `charm.land/bubbletea/v2@v2.2.0` (`tea.go`, `tty.go`, `options.go`, `cursed_renderer.go`, `go.mod`); `github.com/charmbracelet/ultraviolet@v0.0.0-20261008173134-6b8d4baf91b4` (`terminal_screen.go`, `terminal_reader.go`, `cancelreader_windows.go`); `github.com/charmbracelet/x/ansi@v0.12.0` (`width.go`, `method.go`); the `LICENSE` file of every module in plan §3.1–§3.2; Go 1.27.4 `os/proc.go` and `testing/testing.go`.
> **Also run:** a Python scan of the plan for characters in categories Cc (other than LF and TAB), Cf, Zl and Zp.
> **Scope:** document review. No build, no test, no GitHub call, no change to the plan or code.

## Verdict

**Changes requested (small revision) before owner approval.** There is no Blocker. One Major (QA-P3-01) needs a design rule and a test in the plan. The Minors are corrections and clarifications. After the revision, QA only needs to check the diff, not repeat the full review.

What is good:
- All 28 ACs are traced to a level, a harness and a slice (§8.2). AC-25 is manual, AC-27 is live, and neither is claimed by DEV or QA.
- The ending table (§6.2) never reads the selection unless the ending was continue. The SIGTERM → `QuitMsg` trap (QA-S3-02) is avoided because Bubble Tea's signal handler is disabled and every signal goes through one path, the run context.
- `WithoutCatchPanics` combined with RepOps' own recovery and `safeCmd` is the right P-7 mechanism. The plan's line references are accurate: every recovery site checks `disableCatchPanics` (`tea.go` L790, L977, L1003, L1151), and `TEA_DEBUG` is read only inside `recoverFromPanic`.
- `TEA_TRACE` was found and handled. It is read by `os.LookupEnv` in `NewProgram` (`tea.go` L688), and Run opens the file (L1095–1100). `os.Unsetenv` before `NewProgram` is the control that actually works (see QA-P3-04).
- The input-discard design (§6.4) does not depend on library internals. The Windows flush at reader creation is confirmed (`cancelreader_windows.go` L47–48).
- The width function takes the per-cluster maximum of grapheme and wcwidth widths. When the two disagree it over-estimates, which is the safe direction, and the fixed-value oracle is independent of the implementation.
- The dependency evidence is good: versions come from the proxy, a `go mod verify` was done, and the existing suite passes in a scratch copy with `x/sys` v0.47.0. QA's own check of the licenses matches §3.1–§3.2: every module is MIT, except `golang.org/x/sys` and `golang.org/x/sync`, which are BSD-3-Clause. The versions match Bubble Tea v2.2.0's `go.mod`.

## Findings

### Major

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-P3-01 | §5.2 key map, §6.2 ending table, AC-11/13/14/24 | **The ending is not latched.** In the plan, Enter sets ending = continue and Esc or Ctrl+C sets ending = cancel. Each then returns `tea.Quit`. But `tea.Quit` is a command: it runs on a goroutine and delivers `QuitMsg` through `p.Send` (`tea.go` L767–805 and L609–612). Key messages that are already queued in `p.msgs` reach `Update` **before** that `QuitMsg`. Unmarked pastes, type-ahead and key repeat all queue keys this way. Two orderings follow. **Ctrl+C/Esc then Enter** (≥1 selected): the later Enter overwrites cancel with continue, so the runner hands off a set after the user cancelled. That breaks §4.6 "only continue … produces a set" in spirit and BR-02. **Enter then Esc**: continue becomes cancel. That fails safe but is wrong. The same race applies to `crashMsg` versus a later key. Nothing in §5.2, §6.2 or §8.2 states or tests "first ending wins". | Add a rule to §5.2/§6.2: **once an ending is set, `Update` ignores every further message** (keys, paste, resize, `crashMsg` excepted, see below). Only the first ending counts. Keep the "RepOps recovered a panic" condition as a **runner-level flag**, set by `safeCmd` and the `Run` recovery and independent of the model's ending, so that a crash after continue still yields no set (A-2). Tests at V level: (a) Ctrl+C then Enter with 2 selected, sent back to back before the `QuitMsg`, also as raw bytes `\x03\r` through the pipe → cancel, no set, exit `4`; (b) Enter then Esc, then Space → continue with the set as it was at Enter; (c) Enter then a panicking command → crash, no set. Add "the ending is set once" to the AC-24 review clause. |

### Minor

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-P3-02 | §5.4, lines 242–243 | The plan contains **two raw U+202E characters** (RIGHT-TO-LEFT OVERRIDE, bytes `e2 80 ae`), at line 242 column 149 and line 243 column 94, where the text means the sanitizer's escape. This repeats QA-S3-22. The characters reverse how the lines display in editors and on GitHub, and they make the oracle value ambiguous inside a document that is to be approved and versioned. | Replace each one with the literal six-character escape that `text.Sanitize` produces: a backslash followed by `u202e` (`safetext.go` L47). Re-run the Cc/Cf/Zl/Zp scan before commit. |
| QA-P3-03 | §5.3 layout and copy, §5.4 right margin (D-7, D-8) | The one-column margin covers **one** ambiguous-width character per line. RepOps' own draft copy uses more: `·` (U+00B7) appears once or twice in the counter and four times in the key help, and `×` (U+00D7) appears in "40×8". Both are East Asian **Ambiguous** width, like `…`. In a terminal set to "ambiguous = wide", a key-help line clipped to `width − 1` can be up to 4 columns too long. It then wraps, and the wrap pushes the counter off screen, which is exactly the FR-12 failure that S-7 guards against. | Use ASCII only in RepOps' own copy (`|` or `-` as separators, `40x8`), so that `…` is the only non-ASCII character RepOps adds to a line. Add a W-level test: every constant string in the view is ASCII, except the truncation mark. |
| QA-P3-04 | §6.3 environment scrubbing, A-6, AC-15 | The `UV_DEBUG` rationale is inaccurate for these versions. `UV_DEBUG` is read only in ultraviolet's `NewTerminalScreen` (`terminal_screen.go` L70–71). Bubble Tea v2.2.0 never calls `NewTerminalScreen`: it uses `NewTerminalRenderer`, `NewScreenBuffer`, `NewCancelReader` and `NewTerminalReader`. So the AC-15 `UV_DEBUG` case cannot fail today. It is harmless defense in depth, but it is not evidence. Likewise, `tea.WithEnvironment` does not control `TEA_TRACE`, because `NewProgram` reads that variable with `os.LookupEnv`. | Keep the scrubbing. Correct the text: `TEA_TRACE` is controlled by `os.Unsetenv` before `NewProgram` (tested: the file is absent); `TEA_DEBUG` is unreachable once catching is disabled (Unsetenv is defensive); `UV_DEBUG` is not reachable through Bubble Tea v2.2.0 and is scrubbed for future upgrades. Mark the AC-15 `UV_DEBUG` case "regression guard, not falsifiable on v2.2.0". |
| QA-P3-05 | §6.2 "terminal I/O error", AC-14 last clause, §8.1 | The library behaves differently from what the plan assumes. (a) **Input EOF is swallowed.** `StreamEvents` treats `io.EOF` as a normal end and returns nil (`terminal_reader.go` L152–154), and `readLoop` then just stops (`tty.go` L103–112). The view stays open with no input and does not end until a signal arrives. (b) **Write errors do not end the view.** They are only kept (`keepWriteErr`, `tea.go` L1418–1429) and returned when `Run` ends gracefully. So "reader/writer failure → exit 1" is true only for a reader *error*, or for a writer failure followed by a user ending. An in-process test that closes the pipe with a plain `Close` would hang. | State the behavior per case. Reader error (`CloseWithError`) → I/O error, exit `1`. Writer failure → the test ends the view with Esc or Enter → exit `1`, no set. Input EOF: either wrap `Terminal.In` so that EOF becomes an error (a few lines; gives exit `1` as §4.6 intends), or record "EOF on a terminal: view waits until a key or signal" as a plan-level limitation. Give every V/C test a timeout so that a hang fails the test instead of blocking the suite. |
| QA-P3-06 | §5.1 filter rules vs S-5 | S-5 says typed characters are accepted "when **printable** and not in the neutralized set". The plan keeps everything that is not neutralized and not `RuneError`. That includes non-printable runes: unassigned code points, private use, non-ASCII spaces such as U+00A0 and U+3000, and noncharacters. These have no terminal effect, but their width is undefined, and the rule as written deviates from the approved text. | Drop a rune when `IsNeutralized(r) \|\| !unicode.IsPrint(r)` (`IsPrint` accepts the ASCII space, which pastes need). Add U+E000 and U+00A0 to the AC-07 unit table. Also pass the displayed filter through `Sanitize` (§4.4 "displayed sanitized"). It is a no-op today, but it keeps the boundary explicit. |
| QA-P3-07 | §6.2 "Effect on other commands", D-5 | The rationale is not accurate. The UC-01 and UC-02 specs do not mention SIGTERM at all. Their interrupt rows say "the user interrupts". D-035 concerns report generation and abrupt termination during execution (QA-A28), not login/logout/list. So D-5 is a **behavior change to delivered features** (#9, #10). On Linux/macOS, `kill <pid>` and a Windows console close now give "Interrupted …" and exit `1` instead of the OS default. QA thinks the change is an improvement, because a keychain write in progress now completes (UC-01 AC-57 semantics) instead of being cut. But it should be recorded as such. On Windows, `SignalContext`'s SIGTERM subscription can only be checked by review, because Go cannot send SIGTERM to a process there (QA-S3-17). | Correct the rationale. Record the change in the D-5 decision text. Ask the PO for a one-line note in UC-01 §4.3/§4.4 and UC-02 §4.6 that "interrupt" includes SIGTERM and a Windows console close (best effort). Re-run the full UC-01/UC-02 interrupt tests in slice 4 (regression) and list them in the slice-4 evidence. Real SIGTERM on Linux/macOS goes under AC-26 (CI). |
| QA-P3-08 | §11 D-2/D-3, §12 | The amendment list is incomplete. The [test strategy](../architecture/test-strategy.md) "TUI" row says "Golden output with `teatest`". D-3 changes that, but the row is not in the plan's file list. Spec §2 (traceability) still says "custom Bubble Tea + Lip Gloss model". | Add the test-strategy TUI row to the amendments, after D-3. Ask the PO for a housekeeping note in spec §2 after D-2 (not an AC change). |
| QA-P3-09 | §10 slices 2–3, §8.1 | Slice 2 delivers `viewharness_test.go`, which "runs the **production runner**", but the runner (`selectrun.go`) arrives in slice 3. Slice 2 cannot run AC-19 byte-stream checks through the production runner. Also, `x/term` and `x/sys` are imported only from slice 3, so `go mod tidy` in slice 2 marks them `// indirect`, and `go.mod` changes again in slice 3. | Choose one: (a) move a minimal `runView` (program options, no signals or crash handling yet) into slice 2 and say slice 3 extends it; or (b) state that slice 2's V tests drive the model with a test-local program and are re-run through the production runner in slice 3. Accept or avoid the second `go.mod` change, and say which. |
| QA-P3-10 | §9.2 AC-27 live procedure | (a) The spec asks that "the view shows **the same names** as `repops list`". The plan checks only that the counter total matches. (b) "each printed name is found in `list1.txt` (`Select-String -SimpleMatch`)" means typing the machine account's repository names into PowerShell. PSReadLine keeps them in a persistent history file outside the temporary folder. (c) The `select` runs' stderr is not captured, so the token scan covers only the `list` output. (d) `GOTOOLCHAIN=local` is not set for `go build`. | (a) The owner scrolls the view (or uses End) and compares the names visually with `list1.txt`. Record pass/fail only. (b) Compare visually; no names typed or pasted into the shell. (c) Add `2> "$d\select1-err.txt"` and `2> "$d\select2-err.txt"` (allowed by A-11), include them in the token scan, and check that the cancel message is present. (d) Set `$env:GOTOOLCHAIN = "local"`. State that screenshots of the view are not posted (evidence is counts and pass/fail only, QA-V42). |
| QA-P3-11 | §9.1 AC-25 harness | (a) Step 9 writes `out.txt` in the repository root, where it could be committed by accident. (b) The harness depends on being run **directly**. `go test` passes `-test.paniconexit0`, and with that flag `os.Exit(0)` panics with "unexpected call to os.Exit(0) during test" (`os/proc.go` L63–67). So `go test -run TestSelectHarness` would turn the continue and empty-account exits into a panic and exit `2`. (c) A-3 (AltGr) has no manual step. | (a) Write to `$env:TEMP`. (b) State "run the compiled test binary only, never through `go test`". Optionally, move the gate into `TestMain`, where `os.Exit(0)` is allowed. (c) In AC-25 step 3, add an AltGr character on ABNT2 (for example AltGr+Q → `/`): it goes into the filter, with no action. |
| QA-P3-12 | §8.2 AC-10 row | The V row lists sizes but not the **fixture content** AC-10 requires: 100-character name, 2,000-character description, Japanese, single emoji, ZWJ sequence, combining marks, a wide character that straddles the clip column. It also omits the clause "the selection mark is a visible character on every selected row". | List the fixture and the selection-mark assertion in the AC-10 row. The straddling case needs a fixture placed per tested width. |
| QA-P3-13 | §6.2 step 4, AC-28, spec §4.6 boundaries | The runner checks `runCtx.Err()` before `runView`. A signal that arrives **after that check and before the first frame** makes `Run` return `ErrProgramKilled`, and the plan classifies that as cancel (`4`). The spec says an interrupt before the view is first displayed exits `1`. The window is milliseconds long and nothing changes on GitHub, but the result differs from the approved boundary. | Either let the runner record "first frame rendered" (for example, the model notes its first `View` call or first `WindowSizeMsg`) and classify a cancellation before it as `1`, or have the PO accept "from the moment RepOps starts the view" as the boundary (an extension of A-1). QA prefers the first option if it is cheap. |

### Notes

| ID | Item | Note |
|---|---|---|
| QA-P3-14 | §5.2 key map | With the rule "printable text with Shift → filter", Shift+Space types a space into the filter. Names have no spaces, so every entry is hidden. That is harmless but surprising. Bind Shift+Space explicitly to toggle, or to nothing. Enter with modifiers (Shift/Ctrl+Enter, keypad Enter under Kitty) should also be stated: continue or nothing. |
| QA-P3-15 | §6.3, §8.1 test hooks | The runner gets test-only inputs: a fixed window size and a panicking command hook. They must be unexported, zero in production, and not settable through environment or flags. Add this to the AC-24 review clause. |
| QA-P3-16 | §3.3 supply chain | Integrity is covered: `go.sum` plus the public checksum database also pin the untagged ultraviolet pseudo-version. The remaining gap is vulnerability scanning (`govulncheck` is not installed; no CI). For the owner: optionally authorize **one local `govulncheck ./...` run** before slice 2 is merged. The tool is free, from the Go team, and queries the public vulnerability database with module paths and versions only. Otherwise, record the limitation explicitly in slice 2's evidence. In both cases, the slice-2 `go.sum` diff must contain only the modules in §3.2 plus Bubble Tea's test graph; any other module returns to the owner. |
| QA-P3-17 | AC-19 allowlist | The test must define the allowed escape sequences explicitly and in one place, so they can be reviewed. That list includes the DECRQM queries for modes 2026/2027 that Bubble Tea sends when `shouldQuerySynchronizedOutput` is true (`tea.go` L1242–1247, L1056). |
| QA-P3-18 | §6.3 `Kill` after an escaped panic (Hypothesis) | The source supports the hypothesis: `Run`'s deferred `p.cancel()` runs, and `runMu` is unlocked once initialization is done or through the deferred unlock. If AC-20/AC-21 show incomplete restore, the plan should already name a fallback, so the gap does not surface during slice 3: the runner writes the reset sequences itself and restores the saved console state with `x/term`. Otherwise, the issue returns to the owner. |
| QA-P3-19 | §5.4 width | `x/ansi` reads `RUNEWIDTH_EASTASIAN` once, at package init (`method.go` L20–25). The process environment can change ambiguous widths to 2. That only over-estimates, which is safe, but a test that asserts `…` = 1 depends on the environment. Keep the fixed oracle free of ambiguous characters (it is today), and make the clip tests tolerant or set the variable explicitly. |
| QA-P3-20 | §5.4 `clip(s string, …)` | Sanitization at the model boundary is enforced by convention only, because `clip` takes a `string`. If cheap, give the render path a type that can be built only from `text.SafeText` or RepOps constants. That makes the AC-24 review mechanical. |
| QA-P3-21 | After continue | A crash while the set is being **printed**, after the view has closed, is caught by the existing `cli.run` recovery (`crashMessage`, exit `1`), but some names may already be printed. The spec is silent. A one-line test is enough to fix the behavior. |

## AC → Test Mapping Check

| AC | QA check |
|---|---|
| 01–07, 09, 11 | Falsifiable at U/V/F level. AC-07 includes raw bracketed-paste bytes through the real input parser, which is good. Add the QA-P3-01 race cases (AC-11/13/14) and the QA-P3-06 runes (AC-07). |
| 08 | Covered. |
| 10 | Covered, once the fixture is listed (QA-P3-12) and the copy is ASCII-only (QA-P3-03). |
| 12, 13, 16, 17, 18, 22, 28 | C level through the dispatcher with fakes. AC-28 has the QA-P3-13 boundary. |
| 14 | In-process paths OK. Reader/writer clauses need QA-P3-05. Windows Ctrl+Break: the evidence must show the test as **run** (`-v` output), not skipped. A skip is recorded as "not verified". |
| 15 | Covered. The `UV_DEBUG` case is a regression guard only (QA-P3-04). |
| 19 | Covered. The allowlist must be explicit (QA-P3-17). |
| 20 | Covered. PoC-1 showed the renderer emits its mode sequences to a non-terminal writer, so the in-process byte stream can observe them. |
| 21 | Child process in slice 5. Sound. The exits are `1`, so `-test.paniconexit0` does not matter there. |
| 23, 24 | Review. Add "ending set once" (QA-P3-01) and the test-hook inertness (QA-P3-15) to AC-24. |
| 25 (manual) | Sound and safe: fake store, fake gateway, no network, no keychain; test binary, not shipped. Needs QA-P3-11. |
| 26 (CI) | Windows only until CI exists (D-025). |
| 27 (live) | Machine account only, read-only, owner approval before the run, counts and pass/fail evidence. Needs QA-P3-10. |

## Opinion on Owner Decisions

| # | QA opinion |
|---|---|
| D-1 | **Supports.** Versions pinned, licenses verified by QA (MIT / BSD-3-Clause), modules match Bubble Tea v2.2.0's `go.mod`, added in slice 2 only. Conditions: the slice-2 `go.sum` contains only the listed modules plus Bubble Tea's test graph; the keychain integration test is re-run with `x/sys` v0.47.0 and recorded; vulnerability scanning per QA-P3-16 (a one-time local run, or an explicit limitation). The untagged ultraviolet pseudo-version is acceptable, because Bubble Tea's release pins it and the checksum database guarantees integrity. Upgrades re-run AC-14/20/21 and the S-11 order tests. |
| D-2 | **Supports.** No requirement needs styling. Text marks satisfy S-7, and "no leftover colors" holds trivially. One module and a console query path fewer. Needs the ADR-0007 amendment and the ASCII-only copy (QA-P3-03). |
| D-3 | **Supports.** teatest cannot drive the production runner, and AC-14/20/21 need the runner. The in-repo harness meets the spec's "teatest-style" method. Needs the ADR-0007 **and test-strategy** amendments (QA-P3-08) and timeouts (QA-P3-05). |
| D-4 | **Supports** `repops select`, no flags; streams as `repops list` (D-048); printed-set layout as A-4. |
| D-5 | **Supports the shared `SignalContext`** (one mechanism; a keychain write in progress now completes on SIGTERM or console close instead of being cut). The rationale must be corrected and the change recorded as a behavior change to #9/#10 (QA-P3-07). The alternative (SIGTERM only inside `select`) is acceptable but adds a second signal path, with no safety gain. |
| D-6 | **Supports**, with the corrected scrubbing rationale (QA-P3-04), the runner-level crash flag (QA-P3-01) and a named fallback if `Kill` does not fully restore (QA-P3-18). The ADR-0007 sentence on Bubble Tea's panic recovery must be amended, as the plan says. |
| D-7 | **Supports** max(grapheme, wcwidth), `…`, and clipping to `width − 1`, **conditional on** ASCII-only RepOps copy (QA-P3-03). Without that condition, the margin does not cover the key-help line. |
| D-8 | **Supports as a draft**. Replace `·` and `×` (QA-P3-03). Final wording under AC-23. |
| D-9 | **Supports.** `x/term.IsTerminal` is the same predicate Bubble Tea uses, and `Deps.Terminal` injection solves QA-S3-19. Discard per OS as in §6.4. Unix behavior unverified until CI (spec §10). Consider the EOF wrapper (QA-P3-05). |
| D-10 | **Supports.** `Set` is immutable and built only by `Continue`; raw values; session passed; nothing re-listed. With QA-P3-01, `Continue` must run at most once per view. |
| D-11 | **Supports.** The harness lives in a `_test.go` file, so it is absent from the shipped binary, and it is env-gated. Needs QA-P3-11 (direct execution only, temp output). |
| D-12 | **Supports** 5 slices, one PR each, and extending D-042 to #11 (after QA approval of each slice; merges stay with the owner). Fix the slice 2/3 ordering (QA-P3-09). State that D-042's "new dependency returns to the owner" clause is satisfied by D-1 **only for the exact §3 module list**. |
| D-13 | **Route A-7 and A-8 to the PO** (spec wording). A-13 (new, QA-P3-13 boundary) goes to the PO if DEV does not implement the first-frame flag. The other assumptions are plan details QA accepts (below). Before slice 1: A-3, A-4, A-9, A-10, A-12. Before slice 3: A-1, A-2, A-7. |

## Opinion on Assumptions

| # | QA opinion | Needs PO/spec change? |
|---|---|---|
| A-1 | Agrees. Spec §4.6 already says "an interrupt (Ctrl+C or signal) before the view is first displayed → D-046 (`1`)". | No. Watch the QA-P3-13 window. |
| A-2 | Agrees: crash > I/O error > continue > cancel. A signal after continue completes printing (spec boundary). An I/O or crash after continue → no set, which is fail-safe and consistent with §4.6/§4.11. Requires the latch and the runner-level crash flag (QA-P3-01). | No (plan detail consistent with the spec). PO informed. |
| A-3 | Agrees. AltGr text goes only into the filter, never to an action. Add a V test (`Mod: Ctrl|Alt`, `Text: "@"` → filter `@`; `Mod: Alt`, `Code: 'a'` → nothing) and the AC-25 step (QA-P3-11). | No. |
| A-4 | Agrees. Same layout rule as `repops list` (D-048); fits S-1. | No (owner approves through D-4). |
| A-5 | Agrees. A falsifiable proxy for "no switch to interactive mode". | No. |
| A-6 | Agrees that `TEA_TRACE` is within §4.11/AC-15 ("no file … whatever the environment"). `UV_DEBUG` is defense in depth only (QA-P3-04). | No. |
| A-7 | Agrees that it cannot be avoided with catching disabled. But it qualifies an approved guarantee (§4.11 "whatever the environment"). | **Yes**: the PO adds it to spec §10 (owner approves). Wording: "a panic inside the UI library's own goroutines (not RepOps code) is outside RepOps' handler; Go prints it and exits `2`". |
| A-8 | Agrees. | **Yes**: the PO confirms the meaning of "shipped binary" in AC-27 until a release pipeline exists (build of `./cmd/repops` at the checked commit, `GOTOOLCHAIN=local`, no build tags). |
| A-9 | Agrees. | No. |
| A-10 | Agrees. Hidden and matches are trivially 0/total without a filter; S-6 and S-12 are satisfied. | No. |
| A-11 | Agrees. S-9 names stdin and stdout only. It also lets AC-27 capture stderr (QA-P3-10). | No. |
| A-12 | Agrees. The filter line is clipped like every other line (QA-P3-03 margin). | No. |

## Items Needing the PO

1. A-7: add the library-goroutine panic residual to spec §10 (owner approves).
2. A-8: confirm what "shipped binary" means in AC-27.
3. QA-P3-07 (D-5): a one-line note in UC-01 and UC-02 that "interrupt" includes SIGTERM and a Windows console close, after the owner decides D-5.
4. QA-P3-08: a spec §2 housekeeping note after D-2 (Lip Gloss no longer part of the model).
5. QA-P3-13: only if DEV does not implement the first-frame flag. Accept "from the moment RepOps starts the view" as the 1/4 boundary.

## Agent summary

- Agent: QA
- Issue: #11
- Objective: Pre-approval review of the UC-03 implementation plan (Draft)
- Result: Changes requested (small revision, then a diff-only QA check). 0 Blocker, 1 Major (QA-P3-01, ending not latched), 12 Minor (QA-P3-02..13), 8 Notes (QA-P3-14..21). QA supports D-1..D-12 (D-1, D-5, D-7 with conditions). A-7 and A-8 go to the PO; the other assumptions are accepted as plan details.
- Files changed: `docs/qa/plan-review-uc-03.md` (new)
- Evidence: document review. Bubble Tea v2.2.0, ultraviolet and `x/ansi` source read from the local module cache (line references above); module licenses read from `LICENSE` files; Go 1.27.4 `os/proc.go` and `testing/testing.go` read; Python scan found 2 raw U+202E characters in the plan (lines 242, 243)
- Limitations: nothing built or executed. Real-terminal behavior, Unix discard and the `Kill`-after-panic restore are unverified (source reading only). No vulnerability scan.
- Blockers: none
- Recommended next action: DEV revises the plan for QA-P3-01..13 (and Notes as chosen); QA checks the diff; the PO handles A-7, A-8 and the D-5 note; the owner decides D-1..D-13

## Diff check (revision 2)

> **Date:** 2026-12-07. **Checked:** [uc-03-implementation-plan.md](../architecture/plans/uc-03-implementation-plan.md) revision 2 (untracked, so this was a targeted read of the changed passages, not a `git diff`), against QA-P3-01..QA-P3-21. **Additional source read:** Bubble Tea v2.2.0 `tty_windows.go` L17–18, `tty_unix.go` L17–18 and `tea.go` L1250–1267; ultraviolet `cancelreader_windows.go` L28–39. **Scan:** Cc (except LF and TAB), Cf, Zl and Zp in the plan and in this file, run after this section was written: 0 hits in both. Nothing was built or executed.

### Verdict

**Not yet ready. One more small revision is needed, then another diff check.** QA-P3-01..QA-P3-21 are resolved, except where QA-P3-05 is replaced by QA-P3-23. Revision 2 introduces one new Major (QA-P3-23). The cause is QA's own suggestion in QA-P3-05: wrapping `Terminal.In` in production disables raw mode. Revision 2 also introduces one Minor (QA-P3-22) and one Note (QA-P3-24). All three are small, local fixes.

### Status of QA-P3-01..QA-P3-21

| ID | Status | Where |
|---|---|---|
| QA-P3-01 | Resolved | §5.2: the ending is latched, set once, and `Update` ignores every later message. §6.2/§6.3: a runner-level crash flag decides crashes. §6.2 race tests (a)–(c), including raw `\x03\r`. AC-11/13/14/24 rows. |
| QA-P3-02 | Resolved | The scan finds 0 hits. §5.4 writes the escape as literal ASCII and states a scan before commit. |
| QA-P3-03 | Resolved | §5.3: ASCII-only copy (`|`, `40x8`), and a W test that every constant view string is ASCII except `…`. D-7 is conditional on it. |
| QA-P3-04 | Resolved | §6.3 has the corrected rationale. AC-15 marks `UV_DEBUG` as a regression guard. |
| QA-P3-05 | Resolved for writer failure and the test watchdog. **Input EOF is replaced by QA-P3-23.** | §6.2 step 4 and the AC-14 matrix. |
| QA-P3-06 | Resolved | §5.1: the `!unicode.IsPrint` drop, U+E000 and U+00A0 in the AC-07 table, and the displayed filter passed through `Sanitize`. |
| QA-P3-07 | Resolved | §6.2 rationale corrected. D-5 records the change to #9/#10. PO notes listed in §2 and §12. Regression tests in slice 4. Windows checked by review only. |
| QA-P3-08 | Resolved | Test-strategy row added to §2 and D-3. Spec §2 note goes to the PO. |
| QA-P3-09 | Resolved | Slice 2 has a minimal `runView` (option a). The second `go.mod` change is limited to moving two lines, and QA checks it in slice 3. |
| QA-P3-10 | Resolved | §9.2: visual comparison with Notepad, no names typed into the shell, stderr of `select` captured and scanned, `GOTOOLCHAIN=local`, no screenshots. |
| QA-P3-11 | Resolved | §7.2: the gate is in `TestMain` before `m.Run`, and the binary is run directly only. §9.1: all output goes to `$env:TEMP\repops-ac25`. AltGr added to step 3. |
| QA-P3-12 | Resolved | The AC-10 row lists the fixture and the selection-mark assertion. |
| QA-P3-13 | Resolved in design. **The test as described does not work: see QA-P3-22.** | §6.2 step 3, A-13, AC-28. |
| QA-P3-14 | Resolved | Shift+Space toggles. Enter with a modifier does nothing. Keypad Enter continues. |
| QA-P3-15 | Resolved | §6.3 and the AC-24 row. |
| QA-P3-16 | Resolved | §3.3, D-1 conditions and D-14. |
| QA-P3-17 | Resolved | §8.1: explicit allowlist table. |
| QA-P3-18 | Resolved | §6.3 names a fallback, and the issue returns to the owner if the fallback also falls short. |
| QA-P3-19 | Resolved | §5.4: the clip tests derive the mark's width from `displayWidth("…")`. |
| QA-P3-20 | Resolved | `viewText` in §5.4 and §2. |
| QA-P3-21 | Resolved | §7.1: the printed set is built in memory and written in one write. A C test covers a crash while it is built. |

### New findings

| ID | Severity | Item | Problem | Suggested resolution |
|---|---|---|---|---|
| QA-P3-23 | **Major** | §6.2 step 4 (input EOF wrapper), §2 `selectrun.go`, D-9 | Revision 2 wraps `Terminal.In` in a reader that turns `io.EOF` into an error, in production too. Bubble Tea and ultraviolet detect the terminal from the **input value itself**. Raw mode is set only if `p.input` is a `term.File` whose descriptor is a terminal (`tty_windows.go` L17–18, `tty_unix.go` L17–18). The Windows console reader, and with it the `FlushConsoleInputBuffer` at start, is used only if the input is a file whose descriptor equals `os.Stdin`'s (`cancelreader_windows.go` L34–39). Otherwise both fall back to plain reads. With the wrapper, the production view would run in **cooked mode**: input echoed and line-buffered, arrow keys and Space not delivered until Enter, Ctrl+C a signal instead of a key, and no start-of-view flush from the library. No offline test can catch this, because all V/C tests use pipes; only AC-25 would. The wrapper came from QA's own suggestion in QA-P3-05, which overlooked this dependency. | Pass `os.Stdin` **unwrapped** in production. Apply the EOF wrapper only when `Terminal.In` is not a terminal file, which in practice means the tests. On a raw-mode terminal, EOF is not a normal event: Ctrl+D and Ctrl+Z arrive as bytes, and a hang-up is outside the guarantee (D-035). Record "input EOF on a real terminal: not handled; view waits for a key or signal" as a plan-level limitation. Add a unit/review check that the `WithInput` value `OSTerminal()` produces is `os.Stdin` itself, and add the item to the AC-24 review. |
| QA-P3-22 | Minor | §6.2 step 3 first-frame flag, AC-28 "cancelled inside `runView` before the first `View` call", §6.2 test row "test hook delays `Init`" | Bubble Tea calls `View` right after `Init` **unconditionally** (`tea.go` L1251 `model.Init()`, then L1266–1267 `p.render(model)`), even if the context was cancelled during `Init`. As defined ("set the first time `View` is called while the ending is pending"), the flag is therefore set even when the run context is already cancelled. The planned test (delay `Init`, cancel, expect exit `1`) would then get `4`. | Set `displayed` only if the run context is **not yet cancelled** at that `View` call (check `runCtx.Err()` in `View`; it runs on the `Run` goroutine). The `Init`-delay test then works as written. |
| QA-P3-24 | Note | §6.2 watchdog | "calls `t.Fatal` and then `Kill`s the program": `t.Fatal` stops the calling goroutine, so a `Kill` after it never runs. Also, `t.Fatal` must be called from the test goroutine. | Order: the watchdog goroutine calls `Kill`; the test goroutine then reports the failure with `t.Fatal`/`t.Errorf` once the runner returns. |

### Opinion on D-14

**Supports, with conditions:**
- install a **pinned** `govulncheck` version (not `@latest`) outside the repository's `go.mod`, and record the version;
- run it on the slice-2 branch;
- record the result as a summary (counts and IDs) in the slice-2 evidence;
- any vulnerability reported in **called** code returns to the owner before merge.

The tool is free, comes from the Go team, and sends only module paths and versions to the public vulnerability database (no personal data). It fits the zero-budget rule.

### Opinion on A-13

**Accepted as a plan detail, conditional on QA-P3-22.** "First displayed" = the first `View` call made while the run context is not cancelled. This is a faithful reading of spec §4.6. The remaining difference is at most one frame interval (about 16 ms), the exit-code distinction between `1` and `4` carries no safety effect, and no set is produced either way. No PO change is needed. The PO can be informed.

### Items for the PO (final list)

1. A-7: add the library-goroutine panic residual to spec §10 (the owner approves it; wording in the plan's A-7).
2. A-8: confirm "shipped binary" in AC-27 (build of `./cmd/repops` at the checked commit, `GOTOOLCHAIN=local`, no build tags).
3. D-5: a one-line note in UC-01 §4.3/§4.4 and UC-02 §4.6 that "interrupt" includes SIGTERM and a Windows console close (best effort), after the owner decides D-5.
4. D-2: a housekeeping note in UC-03 spec §2 (custom Bubble Tea model without Lip Gloss), after the owner decides D-2.

A-13 does not need the PO.

### Agent summary (diff check)

- Agent: QA
- Issue: #11
- Objective: Diff check of the UC-03 implementation plan revision 2 against QA-P3-01..21; decide on A-13; opinion on D-14
- Result: QA-P3-01..21 resolved, except QA-P3-05's EOF part, which is replaced by QA-P3-23. New: 1 Major (QA-P3-23, the EOF wrapper would disable raw mode in production), 1 Minor (QA-P3-22, the first-frame flag must check the run context), 1 Note (QA-P3-24, watchdog order). A-13 accepted with QA-P3-22. D-14 supported with a pinned tool version. Not yet ready: one small revision, then a diff check.
- Files changed: `docs/qa/plan-review-uc-03.md` (this section appended)
- Evidence: targeted reading of the revision 2 passages; Bubble Tea `tty_windows.go`/`tty_unix.go` L17–18, `tea.go` L1250–1267 and ultraviolet `cancelreader_windows.go` L28–39 read from the module cache; Cc/Cf/Zl/Zp scan: 0 hits in the plan and in this file
- Limitations: no `git diff` (the file is untracked); nothing executed
- Blockers: none
- Recommended next action: DEV fixes QA-P3-22..24 (production input unwrapped, wrapper only for non-terminal input, flag checks the run context, watchdog order); QA checks that diff; then the owner decides D-1..D-14 and the PO handles the 4 items above

## Diff check (revision 3)

> **Date:** 2026-12-07. **Checked:** [uc-03-implementation-plan.md](../architecture/plans/uc-03-implementation-plan.md) revision 3, only the passages for QA-P3-22, QA-P3-23, QA-P3-24 and the D-14 conditions (§2 `selectrun.go`, §6.2 steps 3–4 and the watchdog paragraph, the AC-14/AC-24 rows, the slice-3 row, risks, A-13, D-9, D-13, D-14), plus a check that these changes break nothing elsewhere. The file is untracked, so this was a targeted read, not a `git diff`. **Scan:** Cc (except LF and TAB), Cf, Zl and Zp in the plan and in this file, run after this section was written. Nothing was built or executed.

### Verdict

**Ready for the owner's decision** on D-1..D-14. No Blocker or Major remains. The two items below are Notes: they need no further revision before approval and can be fixed during slice 3.

### Status

| ID | Status | Where |
|---|---|---|
| QA-P3-22 | Resolved | §6.2 step 3: `displayed` is set only if `runCtx.Err()` is nil when `View` runs, with the reason (`tea.go` L1251, L1266–1267). A-13 is updated. The `Init`-delay test (AC-28) now yields exit `1` as intended. |
| QA-P3-23 | Resolved | §6.2 step 4: production passes `os.Stdin` unwrapped, with the reasons (raw mode, Windows console reader and flush). The EOF wrapper applies only to non-terminal input. EOF on a real terminal is a recorded limitation, also in the risks table. A unit test checks pointer identity of the `WithInput` value. The AC-24 review clause includes it, and AC-25 confirms raw mode. The slice-3 row and D-9 match. Slice 2's minimal runner has no wrapper, so slice 2 cannot regress this. |
| QA-P3-24 | Resolved | §6.2 watchdog paragraph: the watchdog goroutine calls `Kill`, and the test goroutine reports with `t.Fatal` after the runner returns. The watchdog still never cancels the run context. |
| D-14 conditions | Applied | Pinned version installed outside `go.mod`; version recorded; run on the slice-2 branch after the dependencies are added; summary (counts, IDs) in the evidence; vulnerabilities in called code go back to the owner before merge. |

Nothing else changed in a way that conflicts with the earlier resolutions. The ending table, A-2 precedence, latch rules and slice plan are consistent with the new passages.

### Notes (no revision required before approval)

| ID | Severity | Item | Note |
|---|---|---|---|
| QA-P3-25 | Note | §6.2 step 4, "when `Terminal.In` is not a terminal file" | The tests inject `InIsTerminal` = true while `In` is a pipe. The decision to wrap must therefore be made **on the `In` value itself** (a type assertion to a file plus `x/term.IsTerminal` on its descriptor), never on the injected `InIsTerminal`. If the injected predicate were used, the tests would not wrap and the input-EOF test would hang. The watchdog would turn that hang into a failure, so the mistake would be caught. DEV should state the rule in slice 3. QA will check it there. |
| QA-P3-26 | Note | §11 risks row "Signal between the first `View` call …" | The wording still reads "A-13 defines 'first displayed' as the first `View` call". It omits "with the run context not cancelled" (A-13 and §6.2 step 3 are correct). This is cosmetic; align it when the plan is next edited. |

### Final items for the PO (unchanged)

1. A-7: add the library-goroutine panic residual to spec §10 (owner approves).
2. A-8: confirm "shipped binary" in AC-27 (build of `./cmd/repops` at the checked commit, `GOTOOLCHAIN=local`, no build tags).
3. D-5: a one-line note in UC-01 §4.3/§4.4 and UC-02 §4.6 that "interrupt" includes SIGTERM and a Windows console close (best effort), after the owner decides D-5.
4. D-2: a housekeeping note in UC-03 spec §2 (custom Bubble Tea model without Lip Gloss), after the owner decides D-2.

### Agent summary (diff check, revision 3)

- Agent: QA
- Issue: #11
- Objective: Diff check of the UC-03 implementation plan revision 3 (QA-P3-22..24, D-14 conditions)
- Result: all resolved; no new Blocker, Major or Minor; 2 Notes (QA-P3-25 decide the wrapping on the `In` value, not on the injected predicate; QA-P3-26 one stale risk-row wording). Ready for the owner's decision on D-1..D-14
- Files changed: `docs/qa/plan-review-uc-03.md` (this section appended)
- Evidence: targeted reading of the revision-3 passages; Cc/Cf/Zl/Zp scan of the plan and this file after writing (result reported to the orchestrator)
- Limitations: no `git diff` (the file is untracked); nothing executed. Raw mode in real terminals is confirmed only by AC-25 (manual)
- Blockers: none
- Recommended next action: the owner decides D-1..D-14; the PO handles the 4 items above; DEV applies QA-P3-25/26 when convenient (QA checks QA-P3-25 in slice 3)
