# QA Validation: UC-03 Slice 3 (Runner and Terminal)

> **Status:** QA validation, 2026-12-07. Issue [#11](https://github.com/LorenaMuralha23/repops/issues/11).
> **Under test:** the uncommitted working tree on branch `feat/11-slice3-runner-terminal` (base `0a6264c`). Changed files: `go.mod`, `internal/cli/{selectmodel,selectrun}.go`, `internal/cli/{viewharness,selectview,width}_test.go`. New files: `internal/cli/{terminal,terminal_windows,terminal_linux,terminal_bsd,terminal_other,signals}.go` and `internal/cli/{selectrun,terminal,terminal_windows,signals_unix}_test.go`.
> **Checked against:** [UC-03 plan](../architecture/plans/uc-03-implementation-plan.md) (D-052) §6.1–§6.4, §8.2 rows AC-13, AC-14 (in-process incl. latch races), AC-18 (unit), AC-20, AC-28 (first-frame part), and the §10 slice-3 row and "`go.mod` across slices" paragraph; [plan review](plan-review-uc-03.md) QA-P3-01, QA-P3-22, QA-P3-23, QA-P3-25; [slice-2 validation](validation-uc-03-slice-2.md) QA-V49..QA-V51; [spec](../specs/uc-03-select-repositories.md) AC-13, AC-14, AC-18, AC-20, AC-28, S-4, S-9..S-11.
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. The test run had a console attached (the two console tests ran, not skipped). Mutations ran on a copy of the working tree in the session scratchpad; after the last mutation `diff -rq` against the working tree showed no difference, and the copy was deleted. QA probe tests ran in a second scratch copy, also deleted. The one binary built (`go build` check) was written to the scratchpad and deleted. `git status --short` is the same as at the start. No GitHub call, no live call.

## Verdict

> **Final verdict after the [re-check](#re-check-2026-12-07): Approved.** The text below is the first validation.

**Rejected (changes requested, small).** The production code follows the plan, and most of the requested properties are pinned by tests that kill the matching mutant (§3). One gap blocks approval:

- **QA-V54 (Major, test gap):** the runner can wrap every input, `os.Stdin` included, and the whole suite still passes (mutant I6). That is the exact regression QA-P3-23 was raised for: the production view would run in cooked mode, and no offline test would notice. The plan §6.2 step 4 requires a unit test for the value **the runner** passes to `WithInput`. The DEV test checks `OSTerminal()` and `programInput`, but nothing ties `runView` to `programInput`. DEV reported this as a deviation; I do not accept it (QA-V60).

Also open, not blocking alone: QA-V55 (Minor, a later `Update` could clear the crash flag without any test failing) and QA-V57 (Minor, the AC-14 V tests use 1 selected where the spec says 3).

Everything else passes:

- `go.mod` differs only by the two allowed lines (`x/term`, `x/sys` moved from indirect to direct, same versions). `go.sum` is unchanged. `go mod verify` and `go mod tidy -diff` are clean.
- Tests (`-count=5` on `internal/cli` too), `go vet` on windows, linux, darwin, and freebsd/netbsd/openbsd/dragonfly/solaris/android for `internal/cli`, `gofmt -l .` and `go build ./cmd/repops` are all clean.
- No Cc rune (other than TAB/LF), Cf, Zl or Zp in the 16 changed and new files.
- QA-V49 and QA-V50 are closed (their slice-2 mutants are killed now). QA-V51: M28 is killed; M29 survives on Windows as DEV said, and I accept DEV's handling of it (QA-V58).
- `Kill` after an escaped panic writes exactly the same restore sequences as a normal ending, so the named fallback is not needed for the byte stream (QA-V59).
- Nothing beyond slice 3 was added (§5).

I applied 41 mutants (§3). 35 were killed. Six survived: I6 (QA-V54), C2b (QA-V55), R3 = M29 (QA-V58), and C4, D2 and L3, which are equivalent or harmless today (QA-V56).

## Evidence

### 1. Dependencies, build, checks, tests

#### 1.1 `go.mod` / `go.sum` (plan §10, "`go.mod` across slices")

`git diff go.mod`: `github.com/charmbracelet/x/term v0.2.2` and `golang.org/x/sys v0.47.0` are removed from the indirect block and added to the direct block. Nothing else changed: no other module and no version change. Direct block: `bubbletea/v2 v2.2.0`, `x/ansi v0.12.0`, `x/term v0.2.2`, `go-keyring v0.2.8`, `x/sys v0.47.0`.

```
$ git diff --quiet go.sum; echo $?   -> 0   (go.sum unchanged; not in git status)
$ go mod verify                      -> all modules verified
$ go mod tidy -diff                  -> (no output), exit 0
```

#### 1.2 Static checks and tests

```
$ go test -count=1 ./...
  ?   .../cmd/repops                    [no test files]
  ok  .../internal/adapters/github      2.415s
  ok  .../internal/adapters/keychain    0.664s
  ok  .../internal/cli                  3.636s
  ok  .../internal/core/auth            0.599s
  ok  .../internal/core/listing         0.546s
  ?   .../internal/core/model           [no test files]
  ok  .../internal/core/ports           0.646s
  ok  .../internal/core/selection       0.547s
  ok  .../internal/core/text            0.680s
  ok  .../internal/testfakes            0.552s
$ go test -count=5 ./internal/cli   -> ok 14.430s (no flake in 5 runs)
$ go test -count=1 -v ./internal/cli -> 131 top-level PASS, 0 FAIL, 0 SKIP
$ go vet ./...                      (GOOS=windows, linux, darwin)  -> exit 0 each
$ GOOS=freebsd go vet ./internal/cli/                              -> exit 0
$ GOOS={netbsd,openbsd,dragonfly,solaris} GOARCH=amd64 go vet ./internal/cli/ -> exit 0 each
$ GOOS=android GOARCH=arm64 go vet ./internal/cli/                 -> no output
$ gofmt -l .                        -> (no output)
$ go build -o <scratchpad>/repops.exe ./cmd/repops -> ok; binary deleted
$ go test -race                     -> not run: requires cgo (as in earlier slices)
```

Slice-3 tests, all PASS in `-v`: `TestViewEscCancels`, `TestViewCtrlCCancels`, `TestViewSignalPaths`, `TestViewInterruptBeforeFirstDisplay`, `TestViewTerminalErrors`, `TestViewCrash`, `TestViewRestoreOrder`, `TestViewEnvironmentScrubbed`, `TestScrubbedEnviron`, `TestClassifyRun`, `TestSafeCmd`, `TestTerminalPredicatesRefuseNonTerminals`, `TestTerminalInteractiveNeedsBoth`, `TestProductionInputIsStdinItself`, `TestProgramInputWrapsOnlyNonTerminals`, `TestEOFIsError`, `TestDiscardInputFlushesConsole`, `TestConsoleInputIsNotWrapped`, and for QA-V49/V50, `TestDisplayWidthPerClusterMax` and `TestViewNameColumnIsCapped`.

- **The Windows console tests ran in this session.** `TestDiscardInputFlushesConsole` and `TestConsoleInputIsNotWrapped` show `--- PASS`, not `SKIP`. So the S-11 Windows discard was verified on a real console input buffer: 2 records were written with `WriteConsoleInputW`, and 0 remained after `discardInput`.
- **`TestProductionInputIsStdinItself` logged** "os.Stdin is not a terminal in this run: the real-predicate case is not exercised". The terminal case was driven by the injected descriptor predicate.
- **`signals_unix_test.go` is `//go:build unix`.** It does not compile on Windows. It is compiled by the linux/darwin vet runs but has not been run (CI).

### 2. Control-character scan

A scratchpad script checked the 16 changed and new files listed above for every rune in category Cc (except TAB and LF), Cf, Zl or Zp. Result: 0 findings. The U+FE0F in `width_test.go` (`☺️`) is category Mn and is intended (QA-V49 fixture).

### 3. Mutations (scratchpad copy; each mutant run with `go test -count=1 ./internal/cli`)

| # | Mutation | Result |
|---|---|---|
| S1 | Ending table: first-display row before the crash row | Killed (`TestClassifyRun/crash_beats_a_signal_before_the_first_display`) |
| S2 | Ending table: latched continue checked before the crash row | Killed (`TestViewCrash/panic_in_a_command_after_continue`, `TestClassifyRun/crash_after_continue`, `TestViewTerminalErrors/writer_failure,_then_enter`) |
| S3 | First-display row removed | Killed (`TestViewInterruptBeforeFirstDisplay` both, `TestClassifyRun`) |
| S4 | Continue checked before the I/O-error row (A-2) | Killed (`TestViewTerminalErrors/writer_failure,_then_enter`, `TestClassifyRun`, `TestClassifyView` "I/O error after continue") |
| S5 | I/O-error row ignores the cancelled run context | Killed (`TestViewSignalPaths` 2 subtests, `TestViewRestoreOrder/run_context_cancelled`, `TestClassifyRun`) |
| S6 | I/O-error row ignores `ErrInterrupted` | Killed (`TestViewSignalPaths/InterruptMsg`, `TestViewRestoreOrder/InterruptMsg`, `TestClassifyView`) |
| C1 | Crash flag cleared by a later successful command (`safeCmd`) | Killed (`TestViewCrash` background command and command after continue, `TestViewRestoreOrder`) |
| C2b | Crash flag cleared by any later non-crash `Update` | **Survived** (QA-V55). A first anchor matched twice and was not applied. It was rerun with a unique anchor. |
| C3 | `safeCmd` does not set the flag (the `crashMsg` handler still does) | Killed (`TestSafeCmd`) |
| C4 | The `crashMsg` handler does not set the flag (`safeCmd` still does) | **Survived**, equivalent (QA-V56) |
| C5 | Neither sets the flag | Killed (`TestViewCrash`, `TestViewRestoreOrder`, `TestSafeCmd`) |
| C6 | Recovery around `Run` does not set the flag | Killed (`TestViewCrash` Update/View, `TestViewRestoreOrder`) |
| D1 | `displayed` set without the run-context check (QA-P3-22) | Killed (`TestViewInterruptBeforeFirstDisplay` both) |
| D2 | `displayed` set without the "ending pending" check | **Survived**, equivalent (QA-V56) |
| D3 | `displayed` never set | Killed (`TestViewSignalPaths`, `TestViewRestoreOrder/run_context_cancelled`) |
| I1 | Wrapping decided on `t.InIsTerminal()`, not on the input value (QA-P3-25) | Killed: `TestViewTerminalErrors` both EOF subtests **fail** after the 5 s watchdog |
| I2 | `programInput` always wraps | Killed (`TestProductionInputIsStdinItself`, `TestProgramInputWrapsOnlyNonTerminals`, `TestConsoleInputIsNotWrapped`) |
| I3 | `programInput` never wraps | Killed (both EOF subtests time out, plus the two unit tests) |
| I4 | `OSTerminal().In` wrapped (`io.MultiReader(os.Stdin)`) | Killed (`TestProductionInputIsStdinItself`) |
| I5 | `eofIsError` keeps `io.EOF` in the chain (`%w: %w`) | Killed (EOF subtests time out, `TestEOFIsError`) |
| I6 | `runView` passes `eofIsError{t.In}` to `WithInput` for every input, `os.Stdin` included | **Survived** (QA-V54) |
| X1 | Discard before the view removed | Killed (`TestViewRestoreOrder`, all 9 endings) |
| X2 | Discard after the view removed | Killed (`TestViewRestoreOrder`) |
| X3 | Discard after the view moved before `Run` (two before, none after) | Killed (`TestViewRestoreOrder`) |
| E1 | `TEA_TRACE` not unset | Killed (`TestViewEnvironmentScrubbed`) |
| E2 | `TEA_DEBUG` not unset | Killed (`TestViewEnvironmentScrubbed`) |
| E3 | `tea.WithEnvironment` removed | Killed (`TestViewEnvironmentScrubbed`) |
| E4 | Scrubbing compares names case-sensitively | Killed (`TestScrubbedEnviron`) |
| E5 | `UV_DEBUG` kept | Killed (`TestViewEnvironmentScrubbed`, `TestScrubbedEnviron`) |
| E6 | Unset moved after `NewProgram` (deferred) | Killed (`TestViewEnvironmentScrubbed`) |
| R1 | No `Kill` after an escaped panic | Killed (`TestViewRestoreOrder/panic_in_Update`: no restore sequences, the stream check panics) |
| R2 | `tea.WithoutCatchPanics()` removed (slice-2 M28) | Killed (`TestViewCrash` Update and View; "Caught panic:" printed) |
| R3 | `tea.WithoutSignalHandler()` removed (slice-2 M29) | **Survived** on Windows, as DEV said (QA-V58) |
| R4 | `tea.WithContext` removed | Killed (`TestViewSignalPaths`, `TestViewInterruptBeforeFirstDisplay`, `TestViewRestoreOrder` time out) |
| L1b | Latch removed. A first anchor matched twice and was not applied. It was rerun. | Killed (`TestViewEscCancels/esc_then_enter`, `TestViewCtrlCCancels` both races incl. raw `\x03\r`, `TestViewContinueIsLatched`) |
| L2 | `crashMsg` handler removed (the model does not quit) | Killed (`TestViewCrash`, `TestViewRestoreOrder` background command time out) |
| L3 | Model's own command not wrapped in `safeCmd` when no hook is set | **Survived**, harmless today (QA-V56) |
| L4 | `onInit` hook not called | Killed (`TestViewInterruptBeforeFirstDisplay/cancelled_during_Init`) |
| V49a | `displayWidth` = wcwidth only (slice-2 M10a) | Killed (`TestDisplayWidthPerClusterMax`): QA-V49 closed |
| V49b | `displayWidth` = grapheme width only (slice-2 M10b) | Killed (`TestDisplayWidthPerClusterMax`): QA-V49 closed |
| V50 | Name column not capped (slice-2 M20) | Killed (`TestViewNameColumnIsCapped`): QA-V50 closed |

The watchdog turned every hanging mutant (I1, I3, I5, R4, L2, L4) into a failure after 5 s. The suite always completed.

### 4. QA probes (temporary tests in a second scratch copy, deleted)

| Probe | Result |
|---|---|
| Restore block (from `ESC[>4m` to the end, cursor movement removed) after Esc, continue, run-context cancel, panic in `Update`, panic in `View`, panic in a background command | Identical in all 6 cases: `ESC[>4m ESC[<1u ESC[?1049l ESC[?25h ESC[?2004l` |
| Panic on the **first** `View` call (during `Run`'s initialization, `runMu` held) | Ending crash, no hang. Output: only the DECRQM queries `ESC[?2026$p ESC[?2027$p`. No mode was enabled, so no reset is owed. |
| Panic inside `Init` | Same as the first `View` |
| Context cancelled in `Init` **and** panic in the first `View` | Crash (crash beats "interrupt before the first display" end to end, not only in `TestClassifyRun`) |
| `panicMsg` sent right after Enter (latched continue) | Crash, no set (fail-safe, A-2) |
| `Init`-cancel run repeated 30 times | `endingNotStarted` every time |

### 5. Review of the requested properties

| Property | How the code holds it | Pinned by |
|---|---|---|
| Ending table, first match wins (plan §6.2 table, A-2) | `classifyRun`: crash flag → cancelled context without `displayed` → `classifyView` (I/O error only with a live context and not `ErrInterrupted` → latched continue → cancel). The order matches the plan table. | S1–S6; `TestClassifyRun` (11 rows) |
| Crash flag cannot be cleared | No `crashed.Store(false)` anywhere (grep). It is set by `safeCmd`, the `crashMsg` handler and the `Run` recovery. | C1, C3, C5, C6 killed; **a later `Update` clearing it is not pinned (C2b, QA-V55)** |
| `displayed` only with a live run context (QA-P3-22) | `viewed` sets it if the ending is pending and `ctx.Err() == nil`. It runs on the `Run` goroutine. | D1, D3; `TestViewInterruptBeforeFirstDisplay` checks that `View` was actually called |
| Production passes `os.Stdin` unwrapped; wrapping decided on the value (QA-P3-23, QA-P3-25) | `programInput(t.In, term.IsTerminal)`: `term.File` type assertion plus the descriptor check. The same rule Bubble Tea uses for raw mode. `OSTerminal().In` is `os.Stdin`. | I1–I5; **not** that `runView` uses `programInput` (I6, QA-V54) |
| Discard before and after (S-11) | `discard(t)` right before `tea.NewProgram` and right after `runProgram` returns, which is after `shutdown`/`Kill` | X1–X3; ordered log: exactly 2 discards, the first and last entries, for all 9 endings |
| Environment scrubbing (QA-P3-04) | `os.Unsetenv` of `TEA_TRACE`/`TEA_DEBUG` before `NewProgram`. The environment passed with `WithEnvironment` drops `TEA_*` and `UV_DEBUG` (case-insensitive). | E1–E6. A trace file is not created with `TEA_TRACE` set (the falsifiable case). `UV_DEBUG` is a regression guard (plan §6.3). |
| Restore sequences after every ending (AC-20) | Library `shutdown` (normal) or `Kill` (escaped panic) | R1; `TestViewRestoreOrder` (continue, Esc, Ctrl+C, context cancel, `InterruptMsg`, foreign `QuitMsg`, panic in Update/View/command): the 5 resets come after the last `ESC[?1049h`, and nothing re-enters the alternate screen. The stream is parsed against the allowlist (no mouse mode). Order relative to stdout/stderr messages is slice 4 (C level). |
| Test hooks inert in production (QA-P3-15) | `viewTestConfig` is unexported and its zero value is the production behavior. Its fields are set only in `_test.go` (grep). No `os.Getenv`/`LookupEnv` in `internal/cli` production files. `runView` has no production caller yet. `Init`/`Update`/`View` check `m.run != nil` and each hook for nil. | Review (AC-24 clause, slice 4 must pass the zero value) |
| `WithoutCatchPanics`, `WithoutSignalHandler`, `WithContext` | Present in `runView` | R2, R4 killed; R3 see QA-V58 |
| `SignalContext` = `os.Interrupt` + `SIGTERM` (D-5) | `signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)` | Review on Windows (QA-S3-17); `TestSignalContextCancels` (Unix, CI). Not wired into `main.go` yet (slice 4). |
| Per-OS discard | Windows `FlushConsoleInputBuffer`; Linux `ioctl(TCFLSH, TCIFLUSH)` by value (`IoctlSetInt`); BSD/darwin `ioctl(TIOCFLUSH, &FREAD)` by pointer (`IoctlSetPointerInt`); no-op elsewhere. The build tags cover every GOOS exactly once (vet above). | Windows: console test ran (§1.2). Linux/BSD: compile only. `FREAD = 1` stays a Hypothesis until CI. |

### 6. Scope

`git status --short` shows only the files listed in the header. `cmd/repops/main.go` still uses `signal.NotifyContext(..., os.Interrupt)`. There is no `select.go`, no command, help or `Deps.Terminal`, no README or docs change, and no production caller of `runView`, `OSTerminal`, `interactive` or `SignalContext` (grep). That matches the plan §10 slice-3 row (wiring is slice 4). No new module.

### 7. AC coverage (slice-3 parts)

| AC | Covered by |
|---|---|
| AC-13 (V) | `TestViewEscCancels` (Esc twice with a filter; Esc then Enter back to back → cancel, no set) |
| AC-14 (in-process) | `TestViewCtrlCCancels` (three states; race (a) as messages and as raw `\x03\r` in one write, 2 selected), `TestViewSignalPaths` (context cancel after display, `InterruptMsg`, foreign `QuitMsg`, signal after continue → set kept), `TestViewTerminalErrors` (reader error, EOF on `io.Pipe` and `os.Pipe`, writer failure then Esc / then Enter → I/O error, no set), `TestViewCrash` (race (c) and the three panic sites), `TestViewContinueIsLatched` (race (b), slice 2). All run under the watchdog. See QA-V57 for the fixture size. |
| AC-18 (unit) | `TestTerminalPredicatesRefuseNonTerminals` (pipe, `NUL`), `TestTerminalInteractiveNeedsBoth` |
| AC-20 | `TestViewRestoreOrder` (V + ordered log), probe §4 |
| AC-28 (first-frame part) | `TestViewInterruptBeforeFirstDisplay` (cancel during `Init` with `View` called; cancel before the runner) |

## Findings

| ID | Severity | Finding | Suggested action |
|---|---|---|---|
| QA-V54 | **Major** (test gap; blocks) | Nothing pins that `runView` passes the `programInput` result to `tea.WithInput`. Mutant I6 (`tea.WithInput(eofIsError{r: t.In})`, which wraps `os.Stdin` too) passes the whole suite. In production this puts the view in cooked mode (echo, line buffering, Ctrl+C as a signal, no library flush). QA-P3-23 rated this Major because pipe-based tests cannot see it, and plan §6.2 step 4 "Check" asks for a unit test of the value **the runner passes to `WithInput`**. `TestProductionInputIsStdinItself` checks `OSTerminal()` and `programInput` only. The code is correct by review today. | Make the runner's input choice observable and test it. Example: a test-only `viewTestConfig` field that receives the value given to `WithInput` (zero in production, QA-P3-15) plus a descriptor-predicate override, then a test that runs `runView` with `OSTerminal()`'s input under a predicate that reports `os.Stdin` as a terminal, asserts pointer identity, and ends the view with `Send`. Another option: `runView` takes the input from a single function covered by the test, with no other path to `WithInput`. The design is DEV's choice. The fix must kill I6. QA re-checks with a diff-only review plus I6. |
| QA-V55 | Minor (test gap) | "The crash flag cannot be cleared" is only partly pinned. A later `Update` that clears it survives (C2b), because in every crash test no message reaches `Update` between `crashMsg` and the `QuitMsg`. In real use, queued keys or a resize can arrive there. The code has no `Store(false)` today. | Add a deterministic model-level test: `Update(crashMsg{})`, then `Update` with a key, a paste and a `WindowSizeMsg`, and assert `run.crashed` is still true and each returns `tea.Quit`. That kills C2b. Can be done with the QA-V54 fix. |
| QA-V56 | Info | Three survivors that are equivalent or harmless today: **C4** (`crashMsg` is produced only by `safeCmd`, which already set the flag, so the handler's `Store(true)` is redundant defense); **D2** (`View` always runs after `Init` and before any `Update`, so the ending is pending on the first `View`); **L3** (the model's only command is `tea.Quit`, which cannot panic). | None needed. If the model ever returns another command, L3 must be pinned (one `Update` returning a panicking model command → crash). |
| QA-V57 | Minor (fixture) | AC-14 says "Given the view open with **3 selected**" for the Ctrl+C states and the signal matrix. `TestViewCtrlCCancels` (empty and active filter) and `TestViewSignalPaths` select 1 entry. The races use 2 (plan). The "no set" assertion is the same, but the fixture does not match the AC text. | Use 3 selected in those V tests, or make sure the slice-4 C tests (which own the message and exit `4`) use 3. |
| QA-V58 | Info (DEV handling of QA-V51 M29 accepted) | R3 (`WithoutSignalHandler` removed) cannot be falsified in-process on Windows: no test can raise a real `os.Interrupt`/`SIGTERM` there (QA-S3-17). `TestViewHasNoSignalHandlerOfItsOwn` (Unix) is sound by review: with the library's handler, SIGINT would produce `InterruptMsg` and `stillOpen` would fail. It compiles for linux/darwin but has not run. Impact if the option were lost on Windows: both handlers would see the same signal and the run context is cancelled anyway, so the ending would still be cancel (after display) or "not started" (before). This is low risk. The option remains in the AC-24 review clause. | Run the Unix test under CI (AC-26). No other action. |
| QA-V59 | Info ("Kill restores fully") | Offline byte stream: after a panic in `Update` or `View` (recovered, `Kill`) and in a background command, the restore block is byte-for-byte the same as after Esc, continue and a context cancel (§4). A panic before the first frame leaves no mode enabled. `TestViewRestoreOrder` pins the five resets for every ending, and R1 shows they come from `Kill`. Console and termios restore: `Kill` runs the same `shutdown` → `restoreTerminalState` as a normal ending (source, `tea.go` L1353–1359, L1441–1460). That cannot be observed over pipes. | The plan §6.3 statement can move from Hypothesis to **Validated (offline, byte stream only)** for the mode-reset part. The console/termios part stays a Hypothesis (same code path by source review; AC-25 checks console modes only for normal endings). The named fallback (QA-P3-18) is not needed on the current evidence. Status changes need the owner's approval. |
| QA-V60 | Info (DEV deviations) | (1) `runView` takes a `Terminal`: matches plan §8.1 (the harness passes a `Terminal`). Accepted. (2) Hooks `onInit`/`onUpdate`/`onView` in unexported `viewTestConfig`: they implement the plan §6.3 hooks (Init delay generalized to a callback; the command hook is `onUpdate`'s return value). They are inert in production by review (§5). Accepted. `onUpdate` runs before the latch, which only matters in tests. (3) `os.Stdin` identity tested at `programInput` level: **not accepted**, see QA-V54. (4) Terminal check not called in production yet: matches the §10 slice-3 row (AC-18 unit part now, C part in slice 4). Accepted. (5) `classifyRun` in front of the unchanged `classifyView`: together they are exactly the plan table (S1–S6). Accepted. (6) Named fallback not implemented: accepted per QA-V59. (7) Darwin/BSD `FREAD = 1` labelled Hypothesis: correct. | None beyond QA-V54. |
| QA-V61 | Info | `scrubEnvironment` removes `TEA_TRACE`/`TEA_DEBUG` from the **process** environment for the rest of the run. That is intended (plan §6.3), and `t.Setenv` restores them in tests. Slice 4 tests that read these variables after `runView` must expect them gone. | None. |

## Limitations

- **Windows only.** Linux/BSD discard, the darwin `FREAD` value, `TestSignalContextCancels` and `TestViewHasNoSignalHandlerOfItsOwn` were compiled but not run (CI, AC-26).
- **`go test -race` not run** (no cgo). The runner's shared state uses `atomic.Bool` (`crashed`, `displayed`). The `views` counter in `TestViewInterruptBeforeFirstDisplay` is read after `<-done`, so it is synchronized by review.
- **Pipes only.** Real raw mode, a real Ctrl+Break and console-mode restore after a crash were not exercised. They belong to AC-25 (manual), slice 5 (child process, AC-14 real Ctrl+Break and AC-21) and QA-V59.
- **Real-predicate identity case not run.** `os.Stdin` was not a terminal in this `go test` run. The real-console identity case ran through `TestConsoleInputIsNotWrapped` (`CONIN$`).
- **Partial ACs.** AC-13, AC-14, AC-18 and AC-28 are only partly covered until slice 4 (C/F parts: messages, exit codes, stdout/stderr order for AC-20) and slice 5 (real signals) pass.

## Re-check (2026-12-07)

> **Scope:** diff-only re-check of the DEV fix for QA-V54, QA-V55 and QA-V57. Changed since the first validation: `internal/cli/{selectrun,selectmodel}.go`, `internal/cli/{viewharness,selectrun}_test.go`. Mutants ran on a fresh scratchpad copy of the working tree. Afterwards `diff -rq` against the working tree showed no difference, and the copy was deleted. No code was modified by QA. No GitHub call, no live call.

### Verdict

**Approved (slice 3).** QA-V54, QA-V55 and QA-V57 are closed. There is no new blocking finding. The Info findings and the limitations above still apply. The QA-V59 status change ("Kill restores fully" → Validated, offline byte stream only) still needs the owner's approval.

### What changed

- **QA-V54.** `runView` now has a single input path: `in := programInput(t.In, isTerminal)`, then `tea.WithInput(in)`.
  - Two new unexported `viewTestConfig` fields: `isTerminal` (replaces `term.IsTerminal` in that decision) and `input` (receives the chosen value and returns the reader the program reads).
  - `TestRunnerPassesStdinItself` runs `runView` with `OSTerminal().In`, with a predicate that reports `os.Stdin`'s descriptor as a terminal. It asserts that the value the runner chose is `os.Stdin` itself, then ends the view with `\x03` through a substituted pipe.
- **QA-V55.** Behavior change: once the crash flag is set, `update` returns `tea.Quit` for every message (`m.ending != endingPending || run.crashed`). `TestModelCrashIsLatched` checks this deterministically: after `crashMsg`, Space, Enter, Esc, a paste and a resize each return `tea.Quit`, the flag stays set, and selection, filter and ending are unchanged.
  - This is fail-safe and consistent with plan §6.3 and A-2: the flag decides the crash, and the model only quits.
  - Behavior with no crash is unchanged (L1c below).
- **QA-V57.** `TestViewCtrlCCancels` (empty filter, active filter) and the signal-path tests now start from 3 selected and assert `Selected == 3` before the ending. The empty-message case keeps 0, as AC-14 says.

### Evidence

```
$ git diff --quiet go.sum; echo $?          -> 0 (unchanged)
$ git diff go.mod                           -> only x/term v0.2.2 and x/sys v0.47.0 moved indirect -> direct (as before)
$ go mod verify                             -> all modules verified
$ go mod tidy -diff                         -> (no output), exit 0
$ gofmt -l .                                -> (no output)
$ go vet ./...  (GOOS=windows, linux, darwin) -> exit 0 each
$ GOOS=freebsd go vet ./internal/cli/       -> exit 0
$ go test -count=1 ./...                    -> all ok (internal/cli 3.573s)
$ go test -count=5 ./internal/cli           -> ok 14.502s
$ go test -count=1 -v ./internal/cli        -> 133 top-level PASS, 0 FAIL, 0 SKIP
                                               (incl. TestRunnerPassesStdinItself, TestModelCrashIsLatched,
                                                TestDiscardInputFlushesConsole, TestConsoleInputIsNotWrapped)
```

**Control-character scan:** 0 Cc (other than TAB/LF), Cf, Zl or Zp runes in the four changed files.

| # | Mutation | Result |
|---|---|---|
| I6 | Runner bypasses `programInput` and wraps every input (`in := eofIsError{t.In}`) | Killed (`TestRunnerPassesStdinItself`) |
| I6b | `input` hook called but its result ignored (the program reads the chosen value) | Killed (`TestRunnerPassesStdinItself` times out after 5 s: the substituted input is never read) |
| I1 | Wrapping decided on `t.InIsTerminal()` (re-run on the new code) | Killed (`TestViewTerminalErrors` both EOF subtests, watchdog) |
| I3 | `programInput` never wraps (re-run) | Killed (EOF subtests, `TestProductionInputIsStdinItself`, `TestProgramInputWrapsOnlyNonTerminals`) |
| H1 | Production predicate default replaced by "always a terminal" | Killed (`TestViewTerminalErrors/input_EOF_on_an_os.Pipe_file`) |
| C2b | Crash flag cleared by a later `Update` | Killed (`TestModelCrashIsLatched`) |
| C2c | Crash flag no longer makes `Update` quit | Killed (`TestModelCrashIsLatched`) |
| L1c | Ending latch removed from the new combined guard | Killed (`TestViewEscCancels`, `TestViewCtrlCCancels` races incl. raw `\x03\r`, `TestViewContinueIsLatched`) |

**The new hooks are inert in production (review).**
- `isTerminal` and `input` are unexported fields of the unexported `viewTestConfig`, and their zero value (nil) is the production behavior: `term.IsTerminal`, and no substitution.
- They are set only in `selectrun_test.go`. No production code assigns them, and there is no `os.Getenv`/`LookupEnv` in `internal/cli` production files (grep).
- `runView` still has no production caller. Slice 4 must pass the zero `viewTestConfig` (AC-24 clause).

### Findings (re-check)

| ID | Severity | Finding | Suggested action |
|---|---|---|---|
| QA-V54 | Closed | I6 and I6b killed | — |
| QA-V55 | Closed | C2b and C2c killed. The behavior change (quit on every message after a crash) is accepted. | — |
| QA-V57 | Closed | 3 selected asserted in the Ctrl+C and signal-path V tests | — |
| QA-V62 | Info | **Inherent limit of an observation hook:** a mutant that behaves correctly only when `cfg.input != nil` (for example, wrapping only when the hook is nil) cannot be caught by any test that sets the hook. The safeguard is the single input path in `runView`, where the hook is applied after `programInput` and nothing else reaches `WithInput`. That is a review item, also in the AC-24 clause. Also by design, `input` can substitute the reader the program reads; it is test-only and nil in production. | Keep "single input path, hook applied last" in the AC-24 review (slice 4). |
