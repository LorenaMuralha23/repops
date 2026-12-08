# QA Validation: UC-03 Slice 5 (Child Processes and AC-25 Harness)

> **Status:** QA validation, 2026-12-08. Issue [#11](https://github.com/LorenaMuralha23/repops/issues/11).
> **Under test:** the uncommitted working tree on branch `feat/11-slice5-child-process-harness` (base `14fffcd`). New files: `internal/cli/selectharness_test.go`, `internal/cli/selectchild_windows_test.go`, `internal/cli/selectchild_unix_test.go`. Changed: `internal/cli/selectescape_test.go` (QA-V69), plan §9 and the plan status line. Production code, `go.mod` and `go.sum` are unchanged.
> **Checked against:** [UC-03 plan](../architecture/plans/uc-03-implementation-plan.md) (D-052, D-053) §6.2 "How AC-14 drives each path", §7.2, §8.2 rows AC-14/21/25/27, §8.3, §9.1 (amended in slice 5), §9.2, §10 slice-5 row; [spec](../specs/uc-03-select-repositories.md) AC-14, AC-21, AC-25, AC-27, §10; slice validations [2](validation-uc-03-slice-2.md) (QA-V51, QA-V52), [3](validation-uc-03-slice-3.md) (QA-V58, QA-V59), [4](validation-uc-03-slice-4.md) (QA-V68..QA-V70).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`, PowerShell 7.7.0 and Windows PowerShell 5.1. The QA tool shell has a hidden console (so the real Ctrl+Break test **ran**) and `TERM=xterm-256color` by default. No C compiler, so no `-race` run. Mutations ran on a copy of the working tree in the session scratchpad. The copy, every binary QA built and the probe programs were deleted afterwards. `git status --short` and `git diff --stat` are the same as at the start. No GitHub call, no live call, no harness run with keyboard input from a person.

## Verdict

**Approved (slice 5).** The tests do what the plan's §8.3 and §7.2 ask for, and they are falsifiable: 12 of the 14 mutants were killed (§3). The two that survived are the known Windows review-only items (M29 and M21). The test gates cannot be reached from the shipped binary (§2).

Two **Minor procedure defects** must be fixed in the plan before the owner runs the manual and live checks. They do not block the slice merge (same handling as QA-V42 for UC-02):

- **QA-V71** blocks the **AC-25 run**. In a terminal that does not mark pastes, run A of §9.1 ends early.
- **QA-V72** blocks the **AC-27 run**. The §9.2 leak scan would print a leaked token on screen.

I accept the DEV deviations. I recommend a short "As implemented" note in plan §8.3 (QA-V73).

## Evidence

### 1. Modules, static checks, tests

```
$ git diff --quiet -- go.mod go.sum && echo unchanged     -> unchanged
$ go mod verify                                            -> all modules verified
$ go mod tidy -diff                                        -> (no output), exit 0
$ git diff --stat HEAD -- '*.go' ':!*_test.go'             -> (no output): no production .go file changed
$ GOOS={windows,linux,darwin} go vet ./...                 -> exit 0 each
$ GOOS={linux,darwin} go test -c ./internal/cli            -> compiles (selectchild_unix_test.go included)
$ gofmt -l .                                               -> (empty)
$ env -u TERM go test -count=1 ./...                       -> ok for every package (internal/cli 20.914s)
$ TERM=xterm-256color go test -count=1 ./...               -> ok for every package (internal/cli 20.922s)
```

Verbose run of the slice-5 tests and `TestViewHostileText` (`TERM` unset in the shell):

```
--- PASS: TestSelectChildCtrlBreak (0.33s)            <- ran, not skipped (QA shell has a console)
--- PASS: TestViewHostileText (24 subtests, 12 TERM values x 40/80 columns)
--- SKIP: TestSelectHarness / TestSelectChild          <- placeholders reached through m.Run, as designed
--- PASS: TestHarnessFixtureForAC25, TestParseHarnessDelay, TestHarnessDelayHoldsTheLastPage
--- PASS: TestHarnessRefusesWithoutTerminal/{no_terminal,invalid_delay}
--- PASS: TestSelectChildContinues
--- PASS: TestSelectChildCrashShowsOnlyTheShortError/{panic-update,panic-view,panic-command}
```

Repeats on the compiled test binary: 20 runs of `TestSelectChild|TestHarness` passed. 10 runs of `TestSelectChildCtrlBreak -v` gave 10 PASS and no skip.

**Without a console.** I ran the test binary through a small launcher with `DETACHED_PROCESS`, so the process had no console. `TestSelectChildCtrlBreak` was skipped with `no console attached (open CONIN$: ...): not verified in this run`. Every other child and harness test passed and the exit code was 0. The skip is clean, and its message says "not verified", as the spec's AC-14 matrix requires.

**Control/format character scan.** I checked the 3 new test files, `selectescape_test.go` and the plan. All have 0 Cc runes other than TAB/LF/CR, 0 Cf, 0 Zl, 0 Zp and 0 U+FFFD, and all are valid UTF-8.

### 2. Gates, isolation, side effects

| Check | Result |
|---|---|
| Gates live only in `_test.go` | `REPOPS_SELECT_HARNESS`, `REPOPS_SELECT_HARNESS_DELAY`, `REPOPS_SELECT_CHILD` and `REPOPS_SELECT_CHILD_SENTINEL` appear only in `selectharness_test.go`. No non-test `.go` file contains `REPOPS_SELECT` or `harness`. Non-test code makes no `Getenv`/`LookupEnv` call. The only environment access is `os.Environ()` in `scrubEnvironment`, which removes variables. |
| Shipped binary | I built `go build ./cmd/repops` into the scratchpad. A byte search found 0 hits each for `REPOPS_SELECT`, `REPOPS_SELECT_HARNESS`, `harnessEntries`, `runSelectHarness`, `TestMain`, `sample-001` and `SENTINEL-`. `go list -deps ./cmd/repops` does not contain `testfakes`. The binary was deleted. |
| Fakes only | The harness uses `connectedAs` (`testfakes.Store` holding fake values) and `testfakes.Gateway`, which has no transport. There is no keychain, `net` or HTTP use in the new files. The child uses `listedAs` (fakes). |
| No files written | The new files make no `Create`, `WriteFile`, `OpenFile` or `Mkdir` call. The child tests and the harness refusal test run with `TEA_DEBUG=true` and `TEA_TRACE=trace.log` in a fresh `t.TempDir()` and assert that the directory stays empty. QA probes (§4) found 0 files in the working directory in every run. |
| Child environment | `selfCommand` removes every inherited `REPOPS_SELECT_*` variable (case-insensitive), so an outer harness variable cannot reach a child. |
| Ctrl+Break scope | The child gets `CREATE_NEW_PROCESS_GROUP`, and the event targets that group's PID only. The parent test process was not affected in 10+10 runs. |
| Harness without the variable | Prints `PASS`, exit 0, and no view (run by QA). |

### 3. Mutations (scratch copy; `go test -timeout 180s -count=1 -run <scope> ./internal/cli`, `TERM` unset)

| ID | Mutation | Result |
|---|---|---|
| K1 | `SignalContext` without `os.Interrupt` (`os.Kill, syscall.SIGTERM`) | **killed** by `TestSelectChildCtrlBreak` (real Ctrl+Break) |
| K2 | `SignalContext` without `SIGTERM` (`os.Interrupt, syscall.SIGINT`), slice-4 M21 | **survived** on Windows (expected, QA-V68) |
| K3 | `tea.WithoutSignalHandler()` removed, slice-2 M29 | **survived** on Windows (expected, QA-V58) |
| K4 | `tea.WithoutCatchPanics()` removed, slice-2 M28 | killed (`TestSelectChildCrashShowsOnlyTheShortError` update/view, `TestViewCrash`, `TestSelectChangesNothing/crash_in_Update`) |
| K5 | `scrubEnvironment` keeps `TEA_TRACE`/`TEA_DEBUG` in the process | killed (every child test: `trace.log` created) |
| K6 | `runProgram` recovery writes the panic value to stderr | killed (`panic-update`, `panic-view`: sentinel reached the output) |
| K7 | `safeCmd` recovery writes the panic value to stderr | killed (`panic-command`) |
| K8 | Harness uses an injected "is a terminal" `Terminal` instead of `OSTerminal()` | killed (`TestHarnessRefusesWithoutTerminal/no_terminal`) |
| K9 | `pinTerm` made a no-op (QA-V69, was N6) | killed (`TestViewHostileText` kitty/wezterm/alacritty: no REP) |
| K10 | `termMatrix` reduced to `xterm-256color` (QA-V69, was N9) | killed (`TestViewHostileText`: "no run ... exercised REP") |
| K11 | Child gate in `TestMain` removed | killed (all child tests) |
| K12 | Harness gate in `TestMain` removed | killed (`TestHarnessRefusesWithoutTerminal`, both subtests) |
| K13 | `runView` does not call `Terminal.DiscardInput` | killed (`TestSelectFirstDisplay`, `TestSelectHandOff`, ... full suite) |

Two first attempts did not compile because of an unused import or an undefined `fmt` in my mutant. I rewrote them and ran them again; the table shows only the rerun versions. After the run, `diff -rq` between the working tree and the scratch copy was empty, and the copy was deleted.

### 4. QA probes on a real console (supplementary; this does not replace AC-25)

I built the harness exactly as §9.1 does (`go test -c`), in a scratch folder. A probe program started it with real console handles: `CONIN$` as stdin, `CONOUT$` as stdout, stderr captured. It ran in a new process group, with `TERM` unset, `TEA_DEBUG=true`, `TEA_TRACE=trace.log` and a fresh working directory. The probe injected key events with `WriteConsoleInput` and read the screen buffer.

| Scenario | Observed |
|---|---|
| Esc after display | view shown, `0 selected of 212`, console input in raw mode (`ENABLE_PROCESSED_INPUT` off); exit `4`; stderr exactly the cancel line |
| Real Ctrl+Break after display | exit `4`; cancel line |
| Space + Enter after display | exit `0`; stderr empty; `1 repository selected` on screen after the view closed |
| Type-ahead: `REPOPS_SELECT_HARNESS_DELAY=3s`, one Space + Enter injected 0.5 s after start (during the delay), then Esc | 3 of 3 runs: view showed `0 selected of 212` and no empty-selection message; exit `4` (without the discard, Space then Enter would have continued with exit `0`, as in the previous row) |
| Every run | console input mode `0x1f7` before and after (restored); 0 files in the working directory |

I also ran the non-interactive lines of §9.1 in a scratch copy of `repops-ac25`, in PowerShell 7.7 and in Windows PowerShell 5.1. The Bash tool has no console on stdin, so every harness run refused, which is the expected step-9 outcome:

- In both shells: the `cmd /c "... < nul"` line exits `1`. The `> out.txt` line exits `1`, and the `IsNullOrEmpty` check prints `True` (the 5.1 file has 0 bytes). The `| more` line shows the message and does not hang. The `$o = ...` line prints `1` and `True`.
- An invalid delay prints the harness error and exits `2`.
- Step 11 `Get-ChildItem -Name` lists only `out.txt` and `repops-select-harness.exe`.
- The printed Git Bash line, run in Git Bash, shows the message and `exit=1`.
- In 5.1, an unquoted `-test.run=TestSelectHarness` fails with `flag provided but not defined: -test`. This confirms the procedure's "keep the quotes" note.

### 5. Review of §9.1 (the owner's AC-25 script)

| Criterion | Assessment |
|---|---|
| Safe | Everything goes under `$env:TEMP\repops-ac25`. Each run window does `Push-Location` there, so a stray `trace.log` would land in the temp folder. The harness uses fakes only. No repository name of the owner is typed; the fixture names are synthetic. No secrets are involved. The prep window checks for a clean tree before and after. Cleanup recomputes the path, so `Remove-Item -Recurse -Force` cannot hit an empty variable. The cmd window is closed before the folder is deleted. |
| Evidence hygiene | Counts and pass/fail only. Failures are described in words, with no terminal output pasted. OS build and tool versions are not personal data. |
| Copy-pasteable | Yes, verified for the lines that need no keyboard input (§4), including 5.1 quoting, `> (Join-Path ...)`, `cmd /c` with the relative `.\` path after `Push-Location`, and the Git Bash line. |
| Complete for spec AC-25 steps 1-9 | Steps 1, 2, 3 (incl. the S-5 `é` and AltGr cases), 5, 6, 7, 8 and 9 are covered with clear expected results and exit codes. The three terminals and Git Bash are covered. Step 4 has gaps (QA-V71). Additions beyond the spec: step 10 Caps Lock/Num Lock (QA-V52), step 11 no file (AC-15), and an insert-mode check after each close (QA-V70). |
| QA-V70 | Addressed by the per-close `Test-InsertMode` check. The check relies on the terminal processing VT sequences (see QA-V74). |

### 6. Review of §9.2 (AC-27, live)

| Criterion | Assessment |
|---|---|
| Machine account only, owner approval first | Stated in the heading and in the UC-02-style preamble (D-026: browser signed in as the machine account and verified before authorizing). |
| Read-only | Commands used: `login`, `list`, `select`, `logout`. Before/after listing hashes are compared. The `select` command has no write path (slice-4 AC-15). |
| Evidence | Names are compared visually, and no name is typed into the shell (PSReadLine history). No screenshots. Counts and pass/fail only. |
| Slice-5 additions | The commit/clean-tree line is correct. The 5.1 fallback in check 3 is correct: with `2>` on a native command, Windows PowerShell 5.1 can also redirect stdout, and the terminal check then refuses with exit `1`, which is harmless. |
| Leak scan | **Defect (QA-V72):** `Select-String -Path "$d\*.txt" -Pattern 'gh[opsur]_\|github_pat_\|Bearer'` prints every matching **line**. If a token ever leaked into a captured file, the procedure would show it on screen, where it could end up in evidence or a screenshot. The corrected UC-02 procedure uses `-Quiet`. |

### 7. DEV deviations

| Deviation | Judgment |
|---|---|
| Child gated in `TestMain` (like the harness) | Accepted. It is the pattern of plan §7.2 ("the same helper pattern ... is used for the AC-14 and AC-21 child processes"). `-test.paniconexit0` cannot turn exit `0` (`TestSelectChildContinues`) into a panic, and K11 shows the gate is needed. |
| Child goes through the internal `run` with only `select` rebuilt with a `viewTestConfig` | Accepted. Plan §8.3 says the child runs `cli.Run`. The internal `run` is the same dispatcher and crash handler, and `defaultCommands(deps)` is the production table except for the `select` entry, which is needed to inject the AC-21 panic hooks. The hooks stay unexported and test-only (§2). The AC-25 harness covers the unmodified `cli.Run` path (K8, K12, §4). |
| AC-21 also asserts the restore sequences | Accepted; this is stricter than the spec. The spec checks restore *order* in-process (AC-20). The child checks only that the sequences are *present* after a crash in a real process, which adds evidence for QA-V59 (byte stream only, not console modes). |
| Per-OS child files | Accepted. Plan §10 named only `selectharness_test.go`. The split by OS keeps `x/sys/windows` out of Unix builds, and `GOOS=linux/darwin` vet and test compile are clean. |
| §7.2/§8.3 not edited | The plan should get a short note (QA-V73). |
| Insert mode under `TERM=""` not asserted (timing) | Accepted. REP under kitty/wezterm/alacritty is enough to make the pin and the matrix falsifiable (K9, K10). |

## Findings

| ID | Severity | Finding | Requested action |
|---|---|---|---|
| QA-V71 | **Minor** (procedure; blocks the AC-25 run, not the slice) | §9.1 run A does step 4 (pastes) before step 6 (Enter with 0 selected). In a terminal that does **not** mark pastes, which is likely in conhost, the `my calc` paste types `my`, then the space **toggles** the entry under the cursor, then `calc` is typed. Ctrl+U clears only the filter, and the selection stays at 1. Step 6 "Enter with 0 selected" then **continues**: run A ends with exit `0`, and steps 6 and 7 (Esc) are not done in that run. Also, spec AC-25 step 4 asks to record "what happened" for each paste, but the §9.1 evidence list has only "pastes marked: yes/no". | DEV, plan only: in run A, do step 6 **before** step 4, or have the owner check that the counter reads `0 selected of 212` after the pastes and restart run A if it does not. Add "what happened (in words) for each unmarked paste" to the evidence list. While editing: in step 8, say how to reach `long-name-...` (e.g. type `long`, press Space, then Ctrl+U). |
| QA-V72 | **Minor** (procedure; blocks the AC-27 run, not the slice) | §9.2 leak scan `Select-String -Path "$d\*.txt" -Pattern 'gh[opsur]_\|github_pat_\|Bearer'` has no `-Quiet`, so a leaked token would be printed on screen. The line predates slice 5, but the slice-5 review of §9.2 did not catch it. | Add `-Quiet` (expected output `False`), as in the corrected UC-02 procedure. |
| QA-V73 | Info | The plan §8.3/§7.2 text does not describe the child as implemented. Today it says "the child runs `cli.Run`", and the as-built child uses the internal `run` with a rebuilt `select` entry, a `TestMain` gate, per-OS files, and the restore-sequence check in AC-21. | Add an "As implemented (slice 5)" note to §8.3, as was done for QA-V65 in §7.1. |
| QA-V74 | Info | The `Test-InsertMode` check (QA-V70) detects a leftover IRM only when the terminal processes VT sequences for that output. This is expected in Windows Terminal and in PowerShell 7. For Windows PowerShell 5.1 in conhost, I have not verified that IRM affects `Write-Host` output (**Hypothesis**). A negative result there is weak evidence. | None required. The owner may note "insert-mode check meaningful: unknown" for conhost/5.1. |
| QA-V75 | Info | M29 (`WithoutSignalHandler`, K3) and M21 (`SIGTERM`, K2) still survive on Windows, as DEV reported. Removing `os.Interrupt` (K1) is now **killed** by the real Ctrl+Break test. QA-V51 is fully resolved on Windows except M29, which stays review-only until CI runs `TestViewHasNoSignalHandlerOfItsOwn` and `TestSelectChildSignals`. | Unix tests under AC-26 (CI). |
| QA-V69 | closed | K9 (`pinTerm` no-op) and K10 (matrix shrunk) are killed by the new REP assertions. | None. |
| QA-V70 | closed (procedure) | The insert-mode check after every close is in §9.1; see QA-V74 for its limits. | Owner records it during AC-25. |

## Overall UC-03 AC status (after slice 5)

"Validated offline" means QA ran the automated tests on Windows and confirmed by mutation that they are falsifiable (slices 1–5). Nothing has been run on Linux or macOS.

| AC | Status |
|---|---|
| 01–13 | Validated offline (U/V/W/C/F; slices 1–4) |
| 14 | Ctrl+C key and in-process signal paths: validated offline (slice 3–4). **Real Ctrl+Break on Windows: validated** (slice 5, test ran with a console; K1). Real SIGINT/SIGTERM on Linux/macOS: **CI** (AC-26). Console close/logoff/shutdown: limitation (spec §10). |
| 15–20 | Validated offline (slices 2–4); AC-19/20 stream checks Windows-only, Unix renderer behavior waits for CI (QA-V64) |
| 21 | **Validated offline** (slice 5, child process on Windows; K4–K7); Unix child run: CI |
| 22 | Validated offline (slice 4) |
| 23, 24 | Reviewed (slice 4); slice 5 adds no production code. M29 remains review-only on Windows |
| 25 | **Manual, pending the owner** (§9.1, after QA-V71 is fixed). QA's console probe (§4) is supporting evidence only |
| 26 | **CI** (not available; D-025) |
| 27 | **Live, pending owner approval** (§9.2, after QA-V72 is fixed) |
| 28 | Validated offline (slices 3–4) |

Other open items: S-11 discard on Unix (termios) needs CI. QA-V59 console/termios restore after a crash stays a Hypothesis, because the child checks only the byte stream, and QA's console probe checked input-mode restore after normal endings only.

## Limitations

- Windows only. `selectchild_unix_test.go` was compiled and vetted but not run.
- No `-race` run (no C compiler).
- The real-console probe used the QA session's hidden console (conhost). It did not check rendering, Windows Terminal, pastes, dead keys, resize or visual restore. Those remain AC-25 (manual).
- I did not run the harness interactively. The §9.1 lines that need a person (steps 1–8, 10) were reviewed, not executed.
- The scratchpad holds older files and binaries from earlier sessions that this run did not create. I left them in place. Everything this run created was deleted.

## Re-check (2026-12-08)

### Verdict

**Approved.** QA-V71, QA-V72 and QA-V73 are closed. The AC-25 procedure (§9.1) is ready for the owner. The AC-27 procedure (§9.2) is ready to run once the owner approves the live run beforehand (D-026).

### What changed

Only `docs/architecture/plans/uc-03-implementation-plan.md` changed. The `.go` files have the same modification times as in the first validation (01:34–01:42). `git diff --stat` for `selectescape_test.go` is still 22 lines. `git diff --stat HEAD -- '*.go'` lists only that file. No production or test code changed.

### Review of the amended passages

| Finding | Plan change | Assessment |
|---|---|---|
| QA-V71 | §9.1 run A order is now 1, 2, 3, 6, the two paste cases of 4, then 7 (Esc). Step 6 is marked "before the pastes". After the pastes, the owner checks that the counter reads `0 selected of 212`. If it does not, the owner records what happened, ends the run (Ctrl+C, or notes exit `0`) and does step 7 (Esc) in a new run. | Closed. With 0 selected, an unmarked `calc⏎` only shows the empty-selection message. An unmarked `my calc` space is caught by the counter check before step 7, so Esc and Esc can no longer be preceded by a hidden selection. |
| QA-V71 (evidence) | The evidence list adds "for each paste case in a terminal that does not mark pastes: what happened, in words ... without pasting terminal output". | Closed. It matches spec AC-25 step 4 and keeps the no-output hygiene. |
| QA-V71 (step 8) | Type `long`, press Space, press Ctrl+U, move to another entry, press Space, then Enter. | Closed. The filter matches names only, and in the fixture only `long-name-...` contains `long`. The filter does not touch the selection (AC-06). |
| QA-V72 | §9.2: both `Select-String` lines use `-Quiet` (expected `True` for the cancel message and `False` for the token pattern). The reviewed-note explains why. | Closed. With `-Quiet`, a matching line is never printed. This is the same pattern as the corrected UC-02 procedure. |
| QA-V73 | "As implemented (slice 5)" notes in §7.2 (fixture 212 = 4 x 50 + 12, delay range and behavior, invalid value exits `2`, placeholder test, offline harness tests) and §8.3 (`TestMain` gate, internal `run` with only `select` rebuilt, per-OS files, `!` trigger, `TEA_TRACE`, restore sequences in AC-21, control test). | Closed. Each statement matches the code reviewed in the first validation (§2, §3, §7). |

No new finding. QA-V74 (the insert-mode check in conhost/5.1 is a Hypothesis) and QA-V75 (M29/M21 wait for CI) stand as Info.

### Checks

- The Cc (except TAB/LF/CR)/Cf/Zl/Zp/U+FFFD scan found 0 in the plan and 0 in this report. Both files are valid UTF-8.
- No test run was needed, because no code changed.
