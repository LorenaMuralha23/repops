# QA Validation: UC-03 Slice 4 (`repops select` and Hand-off)

> **Status:** QA validation, 2026-12-08. Issue [#11](https://github.com/LorenaMuralha23/repops/issues/11).
> **Under test:** the uncommitted working tree on branch `feat/11-slice4-select-command` (base `eb90b69`). Changed files: `README.md`, `cmd/repops/main.go`, `internal/cli/{cli,commands,selectrun,terminal}.go`, `internal/cli/selectescape_test.go`. New files: `internal/cli/select.go`, `internal/cli/{select,selectcli_harness}_test.go`. Orchestrator edits (`docs/decisions.md` D-053, plan §6.3 label) were only read for sense.
> **Checked against:** [UC-03 plan](../architecture/plans/uc-03-implementation-plan.md) (D-052) §4, §6.1–§6.3, §7.1, §8.2 C/F/R rows of AC-01, 03, 09, 11, 12, 13, 15–19, 22–24, 28, and the §10 slice-4 row; [spec](../specs/uc-03-select-repositories.md) §4.6–§4.12, §6, §7; the D-052 interrupt notes in the [UC-01](../specs/uc-01-connect-github-account.md) and [UC-02](../specs/uc-02-list-owned-repositories.md) specs; ADR-0008 item 2; slice validations [1](validation-uc-03-slice-1.md) (QA-V47), [2](validation-uc-03-slice-2.md) (QA-V51/M29), [3](validation-uc-03-slice-3.md) (QA-V62).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. The QA shell had `TERM=xterm-256color` set (inherited), which matters for QA-V63. No C compiler, so no `-race` run. Mutations and probes ran on a copy of the working tree in the session scratchpad; the copy, a `git archive HEAD` copy and the one binary built were deleted. `git status --short` is the same as at the start. No GitHub call, no live call.

## Verdict

> **Final verdict after the [re-check](#re-check-2026-12-08): Approved.** The text below is the first validation.

**Rejected (changes requested, small, test files only).** The slice-4 production code matches the plan: 22 mutants were applied and the tests killed every one except the two the plan already treats as review-only (§3). One problem blocks approval:

- **QA-V63 (Major, test robustness):** `go test ./internal/cli` **fails when `TERM` is not set**. On Windows, PowerShell, cmd and Windows Terminal do not set `TERM`. `TestViewHostileText` fails on the escape allowlist with `"\x1b[4h"` (IRM, insert mode), 3 of 3 runs. The renderer chooses some sequences from the `TERM` value, and the allowlist covers only what it emits for `TERM=xterm-256color`. The same failure happens on `eb90b69` (`main`), so it dates from slice 2. QA missed it in slices 2 and 3 because the QA shell had `TERM=xterm-256color`. It blocks now for three reasons: slice 4 is where the full suite must pass for the owner, slice 4 edits the same allowlist (deviation 2), and IRM is what the **production** view writes in a default Windows shell.

Everything else passes:

- `go.mod` and `go.sum` are unchanged. `go mod verify` and `go mod tidy -diff` are clean.
- With `TERM=xterm-256color`, these are all clean: `go test -count=1 ./...`, `-count=15` on the slice-4 tests, `go vet` on windows, linux and darwin, `gofmt -l .` and `go build ./...`.
- No Cc (except TAB/LF/CR), Cf, Zl or Zp rune and no U+FFFD in the 12 changed or new files.
- I re-ran the UC-01/UC-02 interrupt test sets myself (D-5) and all pass (§1.3).
- I accept the three DEV deviations (QA-V65..QA-V67). The scroll-optimizer risk is real on Linux/macOS only. I record it for CI (QA-V64).

## Evidence

### 1. Dependencies, build, checks, tests

#### 1.1 Modules

```
$ git diff --quiet -- go.mod go.sum && echo unchanged   -> unchanged
$ go mod verify                                          -> all modules verified
$ go mod tidy -diff                                      -> (no output), exit 0
```

#### 1.2 Static checks and tests (`TERM=xterm-256color`)

```
$ go test -count=1 ./...
  ?   .../cmd/repops                    [no test files]
  ok  .../internal/adapters/github      2.498s
  ok  .../internal/adapters/keychain    0.686s
  ok  .../internal/cli                  4.312s
  ok  .../internal/core/auth            0.597s
  ok  .../internal/core/listing         0.548s
  ?   .../internal/core/model           [no test files]
  ok  .../internal/core/ports           0.650s
  ok  .../internal/core/selection       0.576s
  ok  .../internal/core/text            0.710s
  ok  .../internal/testfakes            0.552s
$ go test -count=15 -run 'TestSelect|TestNewSelection' ./internal/cli  -> ok 10.203s
$ go test -count=1 -v -run 'TestSelect|TestNewSelection|TestTerminal' ./internal/cli
  17 top-level PASS (15 new in select_test.go + 2 slice-3 terminal tests), 46 subtests PASS, 0 FAIL, 0 SKIP
$ GOOS={windows,linux,darwin} go vet ./...   -> exit 0 each
$ gofmt -l .                                 -> (empty)
$ go build ./...                             -> ok
```

#### 1.3 D-5 regression: UC-01/UC-02 interrupt test sets, re-run by QA

```
$ go test -count=1 -v -run 'TestLoginInterrupt|TestListInterrupt|TestGuardInterrupt|TestUpgradeCancelled|TestUpgradeInterrupt|TestSignalContext|TestLogout' ./internal/cli
  PASS TestGuardInterruptBeforeTheRefreshWrite, TestUpgradeCancelled, TestUpgradeInterruptInsideTheWriteIsGranted,
       TestListInterrupt, TestLoginInterruptWhileWaiting, TestLoginInterruptAfterTokenBeforeWrite,
       TestLoginInterruptInsideWriteSucceeds, TestLoginInterruptAfterRefreshSave,
       TestLogout{Connected,RemovesEveryRepOpsEntry,NotConnected,KeychainFailure,RawErrorShowsOnlyTheGenericReason,NeverUsesTheNetwork}
$ go test -count=1 -v -run 'Interrupt|Cancel|TestStoredRejectionAfterInterrupt|TestContextCancellation|TestListingNetworkAndInterrupt' ./internal/core/... ./internal/adapters/github
  PASS auth: TestInterruptWhileWaiting, TestInterruptDuringARequest, TestInterruptAfterTokenBeforeWrite,
             TestInterruptInsideTheWriteStillSucceeds, TestInterruptDuringStoredValidation, TestStoredRejectionAfterInterrupt,
             TestGuardInterruptAroundTheRefreshWrite, TestGuardInterruptDuringARequest, TestUpgradeCancelled,
             TestUpgradeInterruptInsideTheWriteIsGranted, TestProbeForbiddenInterrupted
  PASS listing: TestListOwnedInterrupt
  PASS github: TestContextCancellation, TestListingNetworkAndInterrupt
```

These tests drive the interrupt by cancelling the context, so they do not depend on which signal cancelled it. That is the D-5 claim: every signal takes the same context path. `TestSignalContextCancels` is in `signals_unix_test.go` and does not run on Windows. The Windows SIGTERM subscription is review-only (plan §6.2, QA-S3-17). Mutant M21 below confirms that no Windows test notices its removal.

`cmd/repops/main.go` review: `cli.SignalContext` replaces `signal.NotifyContext(..., os.Interrupt)` for every command. `stop()` runs after `run` returns, so the subscription covers the whole run. `Terminal: cli.OSTerminal()` is added to `Deps`. Building it has no side effect: it only captures `os.Stdin`/`os.Stdout` and closures. The only `os.Exit` in non-test code is still in `main` (ADR-0008 item 2, by grep).

#### 1.4 Binary checks (built into the scratchpad, then deleted)

`HTTP(S)_PROXY` pointed at `127.0.0.1:9` as a guard against any accidental request.

```
$ repops help select                          -> plan §4 help text exactly, exit 0
$ repops help | grep select                   -> "  select   Choose repositories interactively and print their names"
$ repops select -h  </dev/null                -> help on stdout, exit 0
$ repops select x   </dev/null                -> 'repops select: unexpected argument "x"' + usage on stderr, exit 2
$ repops select </dev/null > pipe             -> exit 1, 0 bytes on stdout, stderr:
  repops select: this command needs an interactive terminal: standard input and standard output must both be a terminal. RepOps has no non-interactive mode.
  repops select: Run it in Windows Terminal, PowerShell, cmd or another terminal.
$ echo | repops select > file                 -> exit 1, same two lines, 0 bytes on stdout
$ (sleep 5; echo) | timeout 4 repops select   -> exit 1 (RepOps' code, not timeout's 124): returns without waiting for input
```

The case "stdin is a console, stdout redirected" cannot be produced from this non-console shell. The C test `stdout not a terminal` and the slice-3 Windows predicate tests cover it.

### 2. Control-character scan

A Go scanner over `README.md`, `cmd/repops/main.go`, the 9 changed or new `internal/cli` files, `docs/decisions.md` and the plan found **0** Cc (except TAB/LF/CR), Cf, Zl or Zp runes and 0 U+FFFD. The test fixtures contain `\u202e` etc. only as Go escapes.

### 3. Mutations (scratch copy; each mutant run with `go test -count=1 ./internal/cli`)

| ID | Mutation | Result | Killed by |
|---|---|---|---|
| M01 | Terminal check moved after `requireConnection` | killed | `TestSelectNeedsATerminal` (4 subtests: store `Load` count) |
| M02 | Printed set written line by line instead of buffered | killed | `TestSelectInterruptBoundaries/crash_while_the_set_is_built`, `TestSelectMessageCatalogue` |
| M03 | Terminal-error branch prints `res.err.Error()` | killed | `TestSelectChangesNothing/terminal_read_error` (sentinel in the error text) |
| M04 | Cancel exits `1` | killed | Esc, Ctrl+C, raw `\x03`, signal-after-display and `InterruptMsg` scenarios |
| M05 | No context check before `runView` | killed | AC-28 "after the last page" (runner started) |
| M06 | Cancel returns `ok=true` with the set | killed | `TestSelectEscCancels`, `TestSelectEmptySelectionStays`, AC-15 scenarios |
| M07 | `interactive()` not nil-safe | killed | `TestSelectNeedsATerminal/zero_Terminal_in_Deps` |
| M08 | Only stdin checked | killed | `stdout not a terminal`, `TestTerminalInteractiveNeedsBoth`, AC-15 `not a terminal` |
| M09 | `repo` permission check removed | killed | `TestSelectListingFailures/no_repo_permission` |
| M10 | Cancel message on stdout | killed | AC-13 and AC-15 cancel scenarios |
| M11 | Printed names not sanitized | killed | `TestSelectPrintsHostileNamesEscaped` |
| M12 | `ESC M` entry removed from the allowlist | killed | `TestSelectHandOff/gamma_then_Alpha...` (`"\x1bM"` at offset 443) |
| M13 | Empty account opens the view | killed | `TestSelectEmptyAccount`, AC-15 `empty account` |
| M14 | Identifier printed with each name | killed | `TestSelectPrintsTheSet` (3), AC-28, AC-19, catalogue |
| M15 | Singular count rule broken | killed | `TestSelectPrintsTheSet/one_selected`, `TestSelectMessageCatalogue` |
| M16 | Production table passes a non-zero `viewTestConfig` | **survived** | review-only (plan §8.2 AC-24 is R); see QA-V65 |
| M17 | Listing failure not printed | killed | `TestSelectListingFailures` (500, interrupt), AC-15 |
| M18 | Crash ending hands off the set with exit 0 | killed | AC-15 crash scenarios |
| M19 | Terminal I/O error exits `4` | killed | AC-15 `input EOF`, `terminal read error` |
| M20 | Printing checks the context after rendering | killed | AC-28 `while the set is printed` |
| M21 | `SignalContext` without `SIGTERM` (`os.Interrupt, syscall.SIGINT`) | **survived** on Windows | expected: review-only on Windows (QA-S3-17); `signals_unix_test.go` covers it under CI; see QA-V68 |

After the mutations, `diff -q` against the working tree showed the scratch copy restored. It was then deleted.

### 4. QA probe: `TERM` dependence of the escape allowlist (QA-V63, QA-V64)

`go test -count=1 ./internal/cli` with different `TERM` values, working tree unchanged:

| `TERM` | Result |
|---|---|
| unset (`env -u TERM`; 3 runs) | **FAIL** `TestViewHostileText`: `escape sequence not in the allowlist at 1136: "\x1b[4h"` |
| `""` (empty) | **FAIL**, same |
| `xterm-256color`, `linux`, `screen` | ok |
| `kitty`, `wezterm`, `alacritty` | **FAIL**: `"\x1b[5b"` (REP) in 6+ slice-4 C tests (`select_test.go:110, 143, 171, …`) and in slice-2/3 tests |

The same run on a `git archive HEAD` copy (`eb90b69`, `main`) gives `TERM` unset → FAIL on `"\x1b[4h"`, and `TERM=kitty` → FAIL on `"\x1b[7b"`, `"\x1b[28b"`, `"\x1b[5b"`. So this is **not** a slice-4 regression.

Source: Bubble Tea passes the process environment, `TERM` included, to ultraviolet. Ultraviolet's `xtermCaps(TERM)` (`terminal_renderer.go` L1855–1903) sets the capabilities. With no capabilities (`TERM` unset), `insertCells` (L805–821) uses IRM `ESC[4h` … `ESC[4l` instead of ICH. With `kitty`/`wezterm`/`ghostty`/`tmux`/`alacritty`, REP `ESC[nb` is used (L648–700), and CHT/CBT are possible.

Probe: on a scratch copy I added two allowlist entries, `^\x1b\[4[hl]$` (IRM set/reset) and `^\x1b\[[0-9]*[@bIZ]$` (ICH, REP, CHT, CBT). With them, the suite passes for all 12 values tried: unset, `""`, `xterm-256color`, `kitty`, `wezterm`, `alacritty`, `ghostty`, `tmux`, `screen`, `linux`, `dumb` and `vt100`. All of these sequences are written by the renderer. None can come from data: the sanitizer neutralizes ESC and C1 in names and descriptions, and AC-19 checks that separately.

### 5. Review of the requested properties (AC-24 and the slice-4 items)

| Item | Finding |
|---|---|
| Entries keyed by ID | `selection.selected map[int64]bool` keyed by `RepoSnapshot.ID` (slice 1). AC-03 F test: two `twin` entries, only ID 3 handed off. |
| Single-entry actions, no select-all, filter never touches the set, set read only on continue | Unchanged from slices 1–3. In `select.go`, the `switch res.ending` returns a set only for `endingContinue`. M06 and M18 are killed. |
| Ending decided once; crash decided by the runner's flag | Unchanged slice-3 `classifyRun`. `selectRepositories` only maps the ending to messages and codes. |
| No `huh`, no mouse | Grep: no `huh` import and no mouse mode in non-test code (`selectmodel.go` L212 comment). |
| `WithoutCatchPanics`, `WithoutSignalHandler`, only RepOps' handler | `runView` options unchanged (`selectrun.go`). A crash after `Run` prints only `crashMessage` (default branch). A crash while building the printed set goes to the `cli.run` recovery and prints `crashMessage` with no name (AC-28 C test, M02). |
| Test hooks zero in production, not settable by env/flags/`Deps` | `defaultCommands` passes `viewTestConfig{}` (`commands.go` L73). No other production construction. `onPrintItem` is a new unexported field of the unexported config. Grep: no `Getenv`/`LookupEnv`/flag reaches it. M16 survives, as expected for an R item (QA-V65). |
| Single input path, `os.Stdin` itself to `WithInput` | `OSTerminal()` → `fileTerminal(os.Stdin, os.Stdout)`; `runView` → `programInput` (slice 3, QA-V54 test `selectrun_test.go` L571–593 still passes). The terminal check passes only when stdin is a terminal, so Bubble Tea's `CONIN$` fallback is not reached. |
| Same guard / permission / listing / failure path as `runList` | `selectRepositories` calls `requireConnection`, `checkPermission(s, auth.OpList, …)`, `listing.ListOwned` and `printFailure(…, listFailure(err))`, the same functions and order as `runList` (`list.go` L37–48), with the command name as the only difference. AC-17 C tests check the UC-02 messages with the `repops select:` prefix on every line. |
| AC-18 terminal check before any credential read or request | It is the first statement of `selectRepositories`. C tests assert store `Load` = 0, gateway calls = 0 and input reads = 0. Help and usage work without a terminal. M01 is killed. The binary check is in §1.4. |
| Exit code per ending | continue `0`; Esc/Ctrl+C/signal after display/`InterruptMsg` `4`; not started, terminal I/O error, crash, no terminal, guard/listing failure `1`; empty account `0`. All in `TestSelectChangesNothing` (17 scenarios). M04 and M19 are killed. |
| Printed set buffered (QA-P3-21) | `renderSelected` builds a `strings.Builder` and `runSelect` makes one `WriteString`. M02 is killed. |
| No `Run` error text printed | The `endingError` branch prints catalogue lines only. The read-error scenario puts a sentinel token in the error, and `cliRun.wait` checks for it. M03 is killed. |
| Hand-off (S-2, plan §7.1) | `selected{Session, Set}` carries this run's guard session (checked by AC-09: `Login`, `Access.Reveal()`). The set has raw values in display order (AC-09 checks every field and raw `\t`/U+202E in a description). |
| Deviation 1: extra `cfg viewTestConfig` param | Accepted, QA-V65. |
| Deviation 2: `ESC M` allowlisted | Accepted, QA-V66. Scroll-optimizer risk: QA-V64. |
| Deviation 3: nil-safe `Terminal.interactive()` | Accepted, QA-V67. |

**AC-23 message review (spec §6 intents).** Every slice-4 message is in English and ASCII (the test checks this):

- `msgSelectNeedsTerminal` + `msgSelectWhereToRun`: what happened, that there is no non-interactive mode, and where to run the command. This matches the spec intent.
- `msgSelectCancelled` "Selection cancelled; nothing was changed." matches the intent word for word.
- `msgSelectNotStarted` + `msgRunAgain`: the D-046 boundary, with what to do.
- `msgSelectTerminalFail` + `msgSelectTerminalTodo`: what failed, that nothing was selected or changed, and what to do.
- "1 repository selected" / "N repositories selected" match the S-1 wording.

The lowercase first word of the failure "reason" lines follows the existing UC-01/UC-02 style (`not connected to GitHub`, `unexpected response from GitHub`). The view strings (`selectrender.go`) were reviewed in slice 2 and are unchanged. Help text and README bullet: the help text matches plan §4 exactly. The README bullet is accurate: no flags, needs a terminal, read-only, `repo` permission, Esc/Ctrl+C exit `4`.

### 6. Scope

There are no child-process tests, no AC-25 harness and no `TestMain` gate (slice 5). Nothing outside the §10 slice-4 row was added. The README dependency sentence (orchestrator) matches `go.mod`. The D-053 row and the §6.3 label edit read consistently with the slice-3 report.

### 7. AC coverage (slice-4 parts, `TERM=xterm-256color`)

| AC | Part | Status |
|---|---|---|
| 01 | C: first display, only `GetUser` + one `ListOwned` | covered (`TestSelectFirstDisplay`) |
| 03 | F: same name, only first ID | covered |
| 09 | F: display order, raw fields, toggled-off excluded, once, session, no later request | covered (`TestSelectHandOff`) |
| 11 | F: Enter with 0 stays open, nothing received; latch race (b) | covered |
| 12 | C: stdout layout, no ID, singular, 100-char name unclipped at 80 columns | covered |
| 13 | C + F: Esc cancels, stderr only, exit 4, no set; filter cleared first | covered |
| 15 | C: 17 endings/outcomes, no file in work/temp dirs with `TEA_*`/`UV_DEBUG` set, store saved only on refresh, no request after display | covered |
| 16 | C: "no repositories found", runner not started, 0 view bytes | covered |
| 17 | C: 6 guard/listing failures, UC-02 messages, view never opens | covered |
| 18 | C: stdin/stdout/both not a terminal, zero `Deps.Terminal`, help/usage | covered (+ binary §1.4) |
| 19 | C: printed hostile names escaped | covered; **the V/C stream check depends on `TERM` (QA-V63)** |
| 22 | C: sentinel tokens (raw and base64) absent from every output on every run, cursors clean | covered (`cliRun.wait`) |
| 23 | R | reviewed, §5 |
| 24 | R | reviewed, §5 |
| 28 | C: before the view, before first `View`, during printing, crash while building | covered |

## Findings

| ID | Severity | Finding | Requested action |
|---|---|---|---|
| QA-V63 | **Major** (blocks) | The AC-19/AC-20 escape allowlist (`selectescape_test.go`) depends on the `TERM` of the shell that runs `go test`. With `TERM` unset, which is the default in PowerShell, cmd and Windows Terminal, `TestViewHostileText` fails deterministically on IRM `"\x1b[4h"`. With `kitty`/`wezterm`/`alacritty`, many V and C tests fail on REP `"\x1b[nb"`. This has existed since slice 2 (same failure on `eb90b69`), and QA slices 2–3 missed it (QA shell had `TERM=xterm-256color`). Production in a default Windows shell writes IRM, so the allowlist does not describe the production stream. | DEV, test files only: (a) allowlist the renderer's capability-dependent sequences, at least IRM set/reset (`ESC[4h`/`ESC[4l`), with the same kind of source comment as the `ESC M` entry. Also ICH `@`, REP `b`, CHT `I` and CBT `Z` if DEV keeps the suite independent of `TERM`; the §4 probe shows these two entries are enough on Windows. (b) Make the suite hermetic: run the view/CLI tests with a fixed `TERM` (unset, which is the production default on Windows), and add a check that the suite passes with `TERM` unset and with `TERM=xterm-256color`. Evidence to provide: `go test -count=1 ./...` with `TERM` unset and with `TERM=xterm-256color`. |
| QA-V64 | Minor (risk, not testable here) | Bubble Tea enables ultraviolet's scroll optimizer on every OS except Windows (`cursed_renderer.go` L727, `SetScrollOptim(runtime.GOOS != "windows")`). In the alternate screen it can write DECSTBM `ESC[t;br`, SU `ESC[nS`, SD `ESC[nT`, IL `ESC[nL`, DL `ESC[nM` and repeated RI (`terminal_renderer_hardscroll.go` L77–226). None of these is allowlisted, so AC-19 stream checks are likely to fail on Linux/macOS CI (AC-26) when the list scrolls. There is no safety impact: these are renderer-owned, not data-derived. | Either allowlist them now by source review, with a comment, or record the risk in plan §11 and the AC-26 follow-up. Owner/DEV choice. Not verifiable on Windows. |
| QA-V65 | Info (deviation 1 accepted) | `selectRepositories` has an extra `cfg viewTestConfig` parameter (plan §7.1 signature has none). It is unexported, and its zero value is production behavior. The only production caller passes `viewTestConfig{}`, and tests need it to reach the runner through the dispatcher. Mutant M16 (non-zero config in production) survives: this is review-only, as the plan's AC-24 R row says. | Plan §7.1 should note the parameter (orchestrator/PO). UC-04/UC-05 command builders must follow the same pattern: zero config in `defaultCommands`, kept in the AC-24 review clause of #13/#14. |
| QA-V66 | Info (deviation 2 accepted) | `ESC M` (RI) is written by `moveCursor` (`terminal_renderer.go` L1656–1658) only for a 1-line move up with `fy ≥ 2`, so it never runs at the top margin and never scrolls. The regex is anchored (`^\x1bM$`), and the parser reads `ESC` + 1 byte, so no other ESC-Fe sequence is let through. Data cannot produce it (ESC is neutralized). M12 is killed by `TestSelectHandOff`. | None. |
| QA-V67 | Info (deviation 3 accepted) | `Terminal.interactive()` returns false when either predicate is nil, so `Deps` without a `Terminal` (the zero value) refuses before the guard instead of panicking into `crashMessage`. Tested (`zero Terminal in Deps`). M07 is killed. | None. |
| QA-V68 | Info | Removing `SIGTERM` from `SignalContext` (M21) survives on Windows. This is expected and documented: the Windows check is review-only (QA-S3-17), and `signals_unix_test.go` runs only under CI. Review: `main.go` uses `cli.SignalContext` for all commands, and the subscription lives until `stop()` after `run`. | None now. Unix check under AC-26. |

## Limitations

- Validated on Windows only. Linux/macOS behavior (QA-V64, termios discard, real SIGTERM) waits for CI.
- No `-race` run: there is no C compiler in this environment.
- The "stdin is a console, stdout redirected" binary case cannot be produced from the non-console QA shell. It is covered by the C test and the slice-3 predicate tests.
- AC-14 real signals, AC-21 and the AC-25 harness are slice 5 and were not evaluated.
- QA-V63 also means the slice-2 and slice-3 approvals were given on evidence from one `TERM` value only. The code verdicts of those slices stand, but their "suite passes" evidence holds for `TERM=xterm-256color` only.

## Re-check (2026-12-08)

### Verdict

**Approved.** QA-V63 is closed. QA-V64 is resolved by allowlisting the sequences after source review; behavior on Linux and macOS still waits for CI. QA-V65 is closed by the plan §7.1 note. There is no new blocking finding. Two Info findings were added (QA-V69 and QA-V70).

### What changed

Only test files and the plan changed: `internal/cli/selectescape_test.go`, `viewharness_test.go`, `selectcli_harness_test.go`, `select_test.go`, and plan §7.1 (an "As implemented" note for QA-V65).

- **Allowlist:** seven new entries for IRM set/reset, ICH, REP, CHT/CBT, DECSTBM, SU/SD and IL/DL.
- **`TestAllowlistAddedEntriesAreNarrow`:** a new test with an accept list and a reject list for each new entry and for RI. It also checks that title, clipboard, hyperlink, mouse/focus, LNM/SRM, reply-requesting queries, color, RIS, DCS and `?1049s` are not allowlisted.
- **`pinTerm`:** every view run calls it, through `startViewWith` and `startSelect`. It uses `t.Setenv`, and an empty value means `TERM` is unset.
- **`termMatrix`:** 12 values. `TestViewHostileText` runs at 40 and 80 columns for each value. The new `TestSelectStreamUnderEveryTerm` runs the full `repops select` flow for each value.

### Evidence

**Production code and modules are unchanged.**

- `git diff --stat` for non-test `.go` files shows the same five files with the same line counts as in the first validation (`main.go` 14, `cli.go` 6, `commands.go` 26, `selectrun.go` 4, `terminal.go` 7).
- The untracked `select.go` was last modified at 00:22, before the first report was written at 00:35. All four re-check files are from 00:36–00:37.
- `go.mod`/`go.sum`: `git diff --quiet` succeeds. `go mod verify` prints "all modules verified". `go mod tidy -diff` is clean.

**Tests, run by QA:**

```
$ env -u TERM go test -count=1 ./...            -> ok for every package (internal/cli 20.437s)
$ TERM=xterm-256color go test -count=1 ./...    -> ok for every package (internal/cli 20.414s)
$ TERM={kitty,alacritty,linux,dumb} go test -count=1 ./internal/cli -> ok each (~20.3s)
```

`-v` logs show that the matrix sets `TERM` in each run: the `TERM="kitty"` subtests show REP `"\x1b[28b"` in the seen-sequence list and the `TERM="xterm-256color"` subtests do not. Mutant N5 below shows that the IRM entry is needed under `TERM` unset.

**Static checks:**

- `GOOS={windows,linux,darwin} go vet ./...`: exit 0 each.
- `gofmt -l .`: empty.
- The Cc/Cf/Zl/Zp/U+FFFD scan of the four changed test files and the plan found 0.

**Review of each new entry.** All patterns are anchored, take digits-only parameters, and have no private-marker (`?`, `>`, `=`, `<`) or intermediate bytes. ESC + 1 byte is parsed as two bytes, so `ESC M` cannot absorb a following byte.

| Entry | Pattern | Assessment |
|---|---|---|
| IRM set/reset | `^\x1b\[4[hl]$` | The only mode it can set is insert mode (ANSI mode 4). The pattern cannot match `20h` (LNM), `12h` (SRM), `?4h` (DECSCLM) or `4;20h`. The renderer writes set and reset around the inserted cells in the same frame buffer (`insertCells`). See QA-V70. |
| ICH | `^\x1b\[[0-9]*@$` | Editing of text the renderer wrote. No reply. |
| REP | `^\x1b\[[0-9]*b$` | Repeats the preceding graphic character. That character is already sanitized view text. No reply. |
| CHT, CBT | `^\x1b\[[0-9]*[IZ]$` | Cursor tabulation only. `ESC[I` as *input* is a focus event, but this list applies to the output stream only. |
| DECSTBM | `^\x1b\[([0-9]+(;[0-9]+)?)?r$` | Scroll margins only. At most two numeric parameters; rejects `?1r` (DEC private restore) and `;5r`. |
| SU, SD | `^\x1b\[[0-9]*[ST]$` | Scroll only. Rejects `?2S` (XTSMGRAPHICS, a query with a reply) and the multi-parameter `T` form (XTHIMOUSE). |
| IL, DL | `^\x1b\[[0-9]*[LM]$` | Line editing only. Rejects `ESC[1;2M`. |

None of these sets a mode other than IRM, writes a title, clipboard or hyperlink, or asks the terminal for a reply. The only query entries in the allowlist are the pre-existing ones reviewed in slices 2 and 3 (DECRQM 2026/2027, Kitty flags, DA1).

**Mutants (scratch copy, shell `TERM=xterm-256color`, `go test -count=1 ./internal/cli`; copy restored and deleted):**

| ID | Mutation | Result |
|---|---|---|
| N1 | IRM widened to `^\x1b\[[0-9]*[hl]$` | killed (`TestAllowlistAddedEntriesAreNarrow`) |
| N2 | REP widened to `[0-9;?]*b` | killed (narrow test) |
| N3 | DECSTBM widened to `[0-9;]*r` | killed (narrow test) |
| N4 | SU/SD widened to `[0-9;?>]*[ST]` | killed (narrow test) |
| N5 | IRM entry removed | killed (`TestViewHostileText` under `TERM=""`, plus the narrow test) |
| N8 | REP entry removed | killed (`TestViewHostileText`, `TestSelectStreamUnderEveryTerm`, narrow test) |
| N6 | `pinTerm` made a no-op | **survived** (QA-V69) |
| N7 | `pinTerm` no-op + IRM entry removed | killed **only** by the narrow test's entry lookup; no stream test failed (QA-V69) |
| N9 | `termMatrix` reduced to `xterm-256color` | **survived** (QA-V69) |

### Findings (re-check)

| ID | Severity | Finding | Action |
|---|---|---|---|
| QA-V63 | closed | The suite passes with `TERM` unset, with `TERM=xterm-256color` and with every matrix value tried. The allowlist covers what the renderer writes for these values on Windows. | None. |
| QA-V64 | closed by review | DECSTBM, SU/SD, IL/DL and RI are allowlisted with source references. On Windows the scroll optimizer is off, so these entries cannot be exercised there. Real behavior waits for CI (AC-26). | Linux/macOS CI must run the matrix tests. |
| QA-V65 | closed | Plan §7.1 now documents the `cfg` parameter and the zero-config rule for UC-04/UC-05. | None. |
| QA-V69 | Info | The coverage gained from the matrix rests on `pinTerm` and `termMatrix`, and no test checks that they take effect. N6 and N9 survive, and in N7 only the entry lookup noticed the problem. Today they do take effect: N5 and N8 are killed, and the `-v` logs show REP only under `kitty`. | Optional, not blocking: assert that the `TERM=""` run of `TestViewHostileText` sees IRM, or that the `kitty` run sees REP. Then dropping the pin or shrinking the matrix fails. Otherwise keep both in the AC-24 review list. |
| QA-V70 | Info | With `TERM` unset (the default in PowerShell, cmd and Windows Terminal), the production view writes IRM set and reset inside one frame. The library's restore does not reset IRM. If a frame write were cut between the two (a write error mid-frame), the terminal could stay in insert mode after RepOps exits. This is a narrow, best-effort edge, inside library code, with no data or security effect. Allowlisting IRM does not change production behavior. | Nothing now. AC-25 (manual, PowerShell/cmd) should note any insert-mode effect after the view closes. |
| — | Info | The `internal/cli` test run time went from about 4 s to about 20 s because of the 12-value matrix. | None; the suite still ends well within normal limits. |

### Limitations (re-check)

Windows only, and no `-race` run (no C compiler). The new non-Windows entries (DECSTBM, SU/SD, IL/DL) are reviewed against the source but not observed. Everything else in the first validation's Limitations still applies.
