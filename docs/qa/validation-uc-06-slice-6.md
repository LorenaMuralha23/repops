# QA Validation: UC-06 Slice 6 (Wiring: signals, notice, SIGPIPE, report, exit status)

> **Status:** QA validation, 2026-12-09. Issue [#12](https://github.com/LorenaMuralha23/repops/issues/12).
> **Under test:** the uncommitted working tree on branch `feat/12-slice6-wiring` (base `826e5f0`). New: `internal/cli/batch.go`, `sigpipe_unix.go`, `sigpipe_other.go`, `batch_test.go`, `batchchild_test.go`, `batchchild_unix_test.go`, `batchchild_windows_test.go`, `cmd/repops/main_test.go`. Changed: `cmd/repops/main.go`, `internal/cli/exit.go` (comment), `restore.go` (one line of text), `report_test.go`, `restore_test.go`, `restoreshell_test.go`, `restoreshell_windows_test.go`, `selectharness_test.go` (3 lines in `TestMain`), and two paragraphs plus the status line of the implementation plan.
> **Checked against:** [UC-06 spec](../specs/uc-06-execution-safety-and-report.md) §4.9, §4.12, §5, §6, AC-12, 15, 17, 22, 23, 24, 30; [implementation plan](../architecture/plans/uc-06-implementation-plan.md) §6.7, §7, §8; D-054..D-058; [ADR-0008](../architecture/adr/0008-exit-status-codes.md); [slice 4](validation-uc-06-slice-4.md) (QA-V92) and [slice 5](validation-uc-06-slice-5.md) (QA-V95, V96, V99, V100, V101) validations.
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`, no C compiler (no `-race`), no WSL, no Docker. Mutations and probes ran in scratch copies outside the repository. No GitHub call, no real git, no real keychain.

## Verdict

**First pass: REJECT** (one blocking finding, QA-V102; small fix; the rest of the slice passed). **After DEV's fix: APPROVE**, see section 12 (re-validation). Sections 1 to 11 are the first pass and are kept as written.

The wiring is correct in everything I could check: one report write to stdout, exit 0/1/3 and never 4, the stopping notice always shown and separate from the D-058 report notice, the crash message on stderr, the render-panic fallback, `Report.Credentials` on every path, `runtime.GOOS` from the real entry point, and the AC-23 child tests running for real on Windows. The blocker is a verified leak of the renewed credential in a progress line (AC-22). It is narrow in practice (a repository name would have to equal a token the attacker cannot know), but AC-22 is mandatory, the report path redacts the same value, and a test comment claims the progress lines are covered. After the fix, the re-validation is small: section 9.

## 1. Commands and results

| Command | Result |
|---|---|
| `gofmt -l .` | empty |
| `go vet ./...` | clean |
| `GOOS=linux go vet ./...`, `GOOS=darwin go vet ./...`, `GOOS=linux GOARCH=arm64 go vet ./cmd/... ./internal/cli/` | clean (compiles and vets `batchchild_unix_test.go`, `sigpipe_unix.go`) |
| `go test -count=1 ./...` | all packages `ok` (`internal/cli` 52 s) |
| `go test -count=1 -v -run 'TestBatchChild\|TestRunBatch\|TestBatchObserver\|TestExitStatus' ./internal/cli/` | all pass; only `TestBatchChild` (the entry point placeholder) skips, as designed; run three more times, all `ok` (flake check) |
| Coverage of `batch.go` (batch tests only) | every function 100%, except `fallbackList` 82.4% (the "build panics too" branch) and `Recorded` 0% (empty body) |
| Files changed | 17 paths in `git status`; no stray file left by the tests; `go.mod`/`go.sum` unchanged; `internal/core` unchanged by this slice |

Hidden text and secrets: I decoded every changed and new file. The only non-ASCII characters are `§` (U+00A7) and `·` (U+00B7) in comments and the plan; no format, control, bidi, zero-width or space-separator code point; no CRLF. No token-shaped string (`ghp_`, `gho_`, `github_pat_`, private key), no local personal path. The test sentinels are not token-shaped (`batch-session-token-0001` and similar).

## 2. Wiring (item 1)

Read from `batch.go`, then confirmed by tests and mutations.

| Requirement | Evidence |
|---|---|
| One report write to stdout | `io.WriteString(stdout, out)` once; `TestRunBatchProcessesTheConfirmedSetInOrder` counts the writes (1). Mutant "report written twice" killed |
| Exit 0/3/1, never 4 | `exitStatus` maps three classes and fails closed on an unknown class (`default` is 1). Mutants killed: partial to 1, failure to 4, failure to 3, unknown class to 0, success to 3; and, on an output failure of stdout, forcing 4 or forcing 1 (both killed) |
| Stopping notice when the interrupt arrives, on stderr, always (S-13), separate from D-058 | `TestRunBatchInterrupt/during the last change` shows the notice on stderr and no `Stopped`/`interrupted` in the report, exit 0. `.../during the second revalidation` shows both and exit 3. Mutants killed: notice dropped, "waiting" always, "waiting" never, `ChangeInFlight` ignored, notice written twice |
| D-058 report notice only when something was cut short, also for an output failure | Not in `batch.go`: it is `cutShort` in `core/exec/execute.go`. Mutant `cutShort := true` is killed by the cli tests (and the exec tests of slice 5). Output failure case: `TestNoStopWhenNothingWasCutShort` (slice 5) plus `TestRunBatchOutputFailure` |
| Crash message on stderr for any `InternalError` | `crashed := report.InternalError`; `TestRunBatchCrash` has four cases (panic in a change, panic in the check, render panic, an internal error without a panic: a refused hand-off). Mutants killed: no message, `crashed` forced false, panic-in-render does not set `InternalError`, does not set `crashed` |
| Render-panic fallback | See section 4 |
| `Report.Credentials` on every path | `report.Credentials = append(..., Session.Access, EarlierAccess)` after `Execute`, so it also covers a refused hand-off, a panic in the check and the early returns. Mutants killed: line removed, session dropped, earlier dropped. Renewed pair: `Execute` already puts it in the report (slice 4) and `TestRunBatchRedactsTheCredentialsOfTheRun` proves it in the report, but see QA-V102 for the progress lines |
| `runtime.GOOS` from the real entry point | `productionDeps` in `cmd/repops/main.go` sets `GOOS: runtime.GOOS`; `TestProductionDepsPassTheRealSystem` asserts it. The link `Deps.GOOS` to `batchConfig.GOOS` belongs to #13/#14 (no caller yet). The link `batchConfig.GOOS` to the renderer is not covered by any test: QA-V103 |
| Atomics and mutex around stderr | By reading. `outputFailed` and `inFlight` are `atomic.Bool`; every write to `o.w` is under `o.mu`; `secrets` is written before `context.AfterFunc` starts the notice goroutine and is read-only afterwards; the notice touches no report data. `noticeDone` is closed by the notice and received by `runBatch`, which is the happens-before for the "notice finished before the report" rule. **No `-race` run was possible (no C compiler)**; `TestBatchObserverFlagsAreShared` hammers the observer, but only a race detector (CI) would prove it. A mutant without the mutex survives locally, as expected |
| Second interrupt changes nothing | `context.AfterFunc` fires once; `signal.NotifyContext` stays subscribed until `stop` (in `main`, after `runBatch`). `TestRunBatchSecondInterruptChangesNothing` cancels three times: one notice, one change request. Real second signal: `TestBatchChildCtrlBreak/two interrupts during a change request`, which passed on Windows (the child lived while the request was in flight and ended with the real outcome). Mutant "notice written twice" killed |
| SIGPIPE | `holdSIGPIPE` uses `signal.Notify`, not `Ignore`, with a channel nobody reads (buffer 1, delivery is non-blocking). It is released by `defer` after the report and the crash message are written. Unix only: compiled and vetted for linux and darwin, **not run** (CI only, AC-25). On Windows there is no SIGPIPE, and a real closed pipe was not exercised; the failing-writer tests cover the logic |

Other behaviors checked: the progress name is sanitized and redacted (mutants killed); a hostile name is one progress line (`TestRunBatchHostileNames`); a panic in the notice writer is contained (mutant "notice without recover" killed); a failed notice write marks the output as failed and the batch stops with "output failed" (test and mutant "failure not remembered" killed).

Residual by design (non-blocking, QA-V106): `<-noticeDone` and the progress writes block if the consumer of stderr stalls (a full pipe that nobody reads), and then the report waits. That is the cost of "the notice never interleaves with the report". An interrupt cannot make it worse than a stalled terminal already is.

## 3. The two spec-silent choices (item 2)

**The stderr line "repops: the report could not be written to standard output."**

- Spec §6 lists what is "Shown" (report, progress lines, stopping notice, the crash message) and AC-24 refers to the message catalogue; this line is in neither. S-14 only says the report is attempted and the exit status follows the outcomes.
- It is a fixed text with no data, so there is no secret or injection risk; it does not change the exit status (verified by mutants); and without it a user whose `| head -0` or full disk lost the report would get no sign at all (the spec itself says an output failure of stdout alone is found only at the report).
- It names no next step (NFR-04 asks for one "when known").
- **Judgment: acceptable to keep, but it is a message the owner has not approved. Put it in the gate (QA-V104).** Not blocking.

**The fallback list when rendering panics**

- It is not spec-silent: the approved plan §6.7 (D-056) prescribes "the existing `crashMessage` and a minimal list (name, outcome, paths), redacted and sanitized like the report, and treats the run as a crash; if that also panics, only `crashMessage`". The code does exactly this.
- Scratch probe (hostile name with ESC and U+202E and a newline plus `[9/9] forged`, the session token inside the name and inside the copy path, an OSC sequence in the path): stdout was `Partial list (the report could not be built):` and one line per repository, with `[REDACTED]` for the token and every control shown as an escape, and one `local copy:` line; stderr held only the progress line and `crashMessage`. Exit 3 for an all-`succeeded` run (a crash is never 0).
- **Judgment: acceptable.** But no test checks its redaction or sanitizing: mutants "fallback without redaction" and "fallback without sanitizing" both survive (QA-V105). It works (probe), it is just not pinned.

## 4. Carried items (item 3)

| Item | Covered by | Fails when broken? |
|---|---|---|
| V92 (a) atomics | `batchObserver` fields, `TestBatchObserverFlagsAreShared` | By reading yes; no `-race` here. Needs the CI race run, if CI has it |
| V92 (b) notice write fails after the rest was marked interrupted | `TestRunBatchOutputFailure/a failed stopping notice...` | Yes for what the plan keeps (output failed wins). The cosmetic case is the same path |
| V92 (c) announced then not executed | `TestRunBatchAnnouncedThenNotExecuted`: the exact stderr text is asserted (two progress lines, then the notice) and the notice names no repository | Yes (the notice and exit mutants are killed here too) |
| V92 (d) second interrupt, SIGPIPE, exit code, "log in again" for three credential reasons | Second interrupt: section 2. Exit code: killed mutants. "log in again": `TestRunBatchCredentialStops` has four cases (unreadable, changed, rejected, not saved) and asserts `  - <reason>: log in again.` and no request and no stderr. SIGPIPE: only the unix child test, not runnable here | Yes, except SIGPIPE (CI only) |
| V92 (e) session and earlier token passed and redacted | Report: yes, three mutants killed. Progress line: the earlier token is covered; the session token alone is not (mutant "observer secrets without session" survives), and the renewed pair is not redacted at all: QA-V102 | **Partly** |
| V95 | `restoreshell_test.go` writes the POSIX line into a script file and has the `\\` cases | Yes in the diff; the shell tests ran in the full run |
| V96 | `restore.go` adds "These commands are for PowerShell or cmd."; `restore_test.go` asserts it; plan 7.1 records the Git Bash and `git.cmd` limitations | Yes (`restore.go` is exercised by the report tests) |
| V99 | `TestReportStopReasonWithoutAnEntryGetsItsNextStep`, `TestRetryTextRounding` (500 ms, 1 s, 1.4 s to 1 s, 1.5 s to 2 s, 90 s, a reset time) | Yes: the two slice 5 survivors are covered. I did not re-run the report mutants |
| V100 | `TestRunBatchCrash`: crash message exactly once on stderr in each of the four cases; a render panic with all `succeeded` gives exit 3 | Yes (mutants killed) |
| V101 | `TestRestoreCommandInCmdWithDelayedExpansionIsChanged` runs `cmd /v:on` and requires the argument to be changed | Passes on Windows, documents the limitation as asked. The file is `_windows_test.go`, so it is not compiled elsewhere |

Mutation summary on `batch.go` (36 mutants plus 4 follow-ups, scratch copy): 30 killed, 2 did not build (not counted), and the survivors are exactly these:

| Survivor | Judgment |
|---|---|
| Observer secrets without the session token | Test gap: the session token is not put in a name that reaches a progress line. Part of QA-V102 |
| Fallback without redaction, fallback without sanitizing | Test gaps, QA-V105 |
| `GOOS` replaced by a constant in the call to the renderer | Test gap, QA-V103: no test sends a deletion with a copy through `runBatch` and looks at the form of the restore text |
| `<-noticeDone` removed | Test gap, QA-V105: ordering of the notice and the report under a slow write is not tested. By reading, the wait is correct and needed |
| `hold SIGPIPE` removed | Not testable on Windows (the Unix child test is CI only) |
| Mutex removed | Not detectable without `-race` |

## 5. AC-23 child processes (item 4)

Run on Windows in this session, not skipped (`-v` shows `PASS`, with durations):

| Test | Result | What it proves |
|---|---|---|
| `TestBatchChildPanic` (1.4 s) | pass | Exit 3, the report on stdout with `Succeeded (1)`, `Unknown (1)`, `Not executed (not started) (1)`, `detail: internal error`; stderr has the progress lines and the crash message once; the session token inside a name is redacted |
| `TestBatchChildKilledDuringACopyHasNoDelete` | pass | The child reached `READY` inside the copy, was killed, the log has `Copy 1` and no `Change`. Honest limit: the copier is scripted and creates no folder, so "no verified copy folder exists" is vacuous here; the real copier half is #14 |
| `TestBatchChildCtrlBreak` (2.3 s) | pass, both sub-tests | Real `CTRL_BREAK_EVENT` to a child in a new process group: interrupt during a revalidation (exit 3, `Stopped: interrupted`, the notice once without "Waiting", no request after) and two Ctrl+Break during a change request in flight (the second changes nothing, the request completes, exit 3, notice once with "Waiting"). The test needs a console and skips ("not verified") without one; this session had one |

Leaks: `checkClean` fails on the random panic value, the session token, `goroutine `, `panic:`, `runtime/debug`, `.go:`, a raw control character in stdout or stderr, anything in the child's working folder, or any file beside `steps.log`; the log itself is scanned. All passed. The SIGINT, SIGTERM and closed-stderr tests (`batchchild_unix_test.go`) compile and vet for linux and darwin; they were **not run** (CI only, AC-25).

## 6. AC-24 review (item 5)

| Check | Result |
|---|---|
| No goroutine in non-test `core/exec` (and all of `internal/core`) | `grep` for `go ` statements finds none. The only goroutine of this slice is the `context.AfterFunc` one in `cli` |
| One `Change` call site | `internal/core/exec/change.go:37` only |
| `Confirmed` built only in `Confirm` | `plan/preview.go:99` is the only non-zero construction; the other two are `Confirmed{}, false` |
| Only `cmd/repops` calls `os.Exit` | `cmd/repops/main.go:26`; elsewhere only comments, and `os.Exit` in test `TestMain` entry points |
| No retry around `Change` | none in `exec` (the `retry` hits are the rate-limit "retry after" data) |
| No new command or option | `cli.Run` unchanged, `runBatch` has no production caller (it waits for #13 and #14); no flag added |
| Slice 4 condition "no caller of the executor" | `runBatch` is the only caller of `exec.Execute` outside tests, and nothing calls `runBatch` yet |

## 7. Real rendering (item 7)

I rendered the report through `runBatch` with fakes in a scratch test (four repositories, deletion with a copy, one changed since the preview, a name with 120 characters plus an ESC sequence and U+202E, an interrupt arriving during the third change), for `windows` and `linux`. The stdout is below in outline; the control characters show as `\x1b` and `\u202e` text, the paths use the double-quoted form with "These commands are for PowerShell or cmd." on Windows and single quotes on Linux, and the order is `Stopped: interrupted`, `Succeeded (2)`, `Failed (1)`, `Not executed (not started) (1)`, `Next steps`, `Restore and re-publish a copy:`, `Totals`. Stderr had the four progress lines, then `repops: stopping: no new repository will be started. Waiting for the change request that was already sent to finish.`

**Not verified:** how it looks in a real terminal. The output reached me through a pipe; I could not open a terminal window and look at line wrapping, the width of the 120-character name (it is not wrapped by RepOps; the terminal wraps it), or fonts. That stays in the owner's manual check of #13/#14, as slice 5 already said. I do not claim any manual AC.

## 8. Findings

### Blocking

**QA-V102 (blocking). A renewed credential is not redacted in the progress line.** `runBatch` builds `obs.secrets` from `cfg.Session.Access` and `cfg.EarlierAccess` before `Execute`. The pair that the pre-execution check renews (the new access token and the new refresh token) is learned inside `Execute` and reaches only `Report.Credentials`, so the report is redacted and the stderr progress line is not. Reproduced in a scratch test (`TestRunBatchRedactsTheCredentialsOfTheRun` setup, with a repository owner `x-<renewed access>-<renewed refresh>`): stderr was `[1/1] x-batch-renewed-token-0004-batch-renewed-refresh-0005/repo-1`; stdout did not hold it. AC-22 requires that no sentinel of the run's credentials appears in any output, and spec §6 requires redaction of "the run's credential values" from any relayed text before display. The existing test's comment says "nothing shown holds any of them, in the report or in the progress lines", and it checks the progress line only for the earlier token; the session token alone in a progress line is not tested either (mutant survives).

Practical risk is low: GitHub would have to give a repository the name of a token that its owner and RepOps have never published. But it is a deterministic miss of a mandatory AC on a value the project redacts everywhere else.

Fix for DEV (not mine to write): let the observer know the run's credentials after the check (for example, a call in `exec.Observer` or a field of the config that `Execute` fills before the first `Starting`, or have `Starting` receive the secrets), under the existing lock or an atomic pointer; then add tests that put (a) the session token alone, (b) the renewed access token and (c) the renewed refresh token in a name that reaches a progress line. Fix the test comment.

### Non-blocking

- **QA-V103.** `batchConfig.GOOS` is never tested through `runBatch`: replacing it by a constant survives. Add one test, a deletion with a copy and `GOOS: "windows"` (the double-quoted form and the "PowerShell or cmd" line) beside `linux` (single quotes). I ran it in the scratch copy and the current code passes it.
- **QA-V104.** The stderr line about standard output is not in the approved message catalogue. Judged acceptable (section 3); the owner should approve it or drop it at the gate. If it stays, consider adding a next step (for example "check where standard output goes"), per NFR-04.
- **QA-V105.** Test gaps: redaction and sanitizing of the fallback list; the ordering of the notice and the report (the `<-noticeDone` wait); the `fallbackList` branch where building panics (82.4%).
- **QA-V106.** A stalled stderr consumer blocks the notice and so the report (section 2). Residual of the design; no change asked, record it.
- **QA-V107.** Plan edits. The status line says "slices 3 to 6 on 2026-12-09 ... slice 6 implemented, awaiting QA": the authorization for slice 6 is DEV's statement, as in earlier slices; D-056 holds the standing per-slice authorization, but the date is not recorded in `docs/decisions.md`. The plan §6.7 notice paragraph and §7.1 limitation paragraph were edited to say what the code does (the notice is always shown; Git Bash and `git.cmd`); both match D-058 and QA-V96, but they change an Approved plan, so the orchestrator should show them at the gate (as with QA-V97 (c)).
- **QA-V108.** Test-only edit of `selectharness_test.go` (`TestMain` runs the batch child when `REPOPS_BATCH_CHILD` is set), the same pattern as the shell helper of slice 5. Acceptable; it only reacts to a test environment variable.

## 9. What DEV must do and what QA will re-run

DEV: fix QA-V102 and its tests; add QA-V103 and the redaction case of QA-V105 (cheap); decide on QA-V104 with the owner.

QA re-run after the fix: `gofmt`, `go vet` (windows, linux, darwin), `go test -count=1 ./...`; the redaction mutants on `batch.go` (session, earlier, renewed access, renewed refresh; progress line and fallback); the `GOOS` mutant; the AC-23 child tests; and a check that the fix did not change the `exec.Observer` contract in a way that breaks slice 4 and 5 tests.

## 10. To re-verify in #13 and #14

1. The call site: `runBatch` is called right after the confirmation is accepted, with `Deps.GOOS` as `batchConfig.GOOS`, the guard's session or the one `auth.UpgradeDelete` returned, and the earlier access token of an upgrade (QA-V92 (e)). Verify that the earlier token is passed, not only the new one.
2. The real `Operation` and `LocalCopier` meet the context contract (QA-V93) and the real copier creates (or does not create) the folder in the killed-during-copy case; the "no verified copy folder exists" half of AC-23 with real git.
3. The `Unix` child tests (SIGINT, SIGTERM, closed stderr) and the race detector run in CI (AC-25); the SIGPIPE behavior was never run.
4. A real closed pipe on Windows (stdout and stderr) with the real binary.
5. The owner's manual look in a real terminal: wrapping of a long name or path, the stopping notice interleaved with progress lines, Ctrl+C in a real terminal, the form of the restore commands pasted in PowerShell, cmd and bash.
6. The report text with the real `copy path` from the copier (absolute path per system, QA-V87 half), and the `local copy:` lines for a deletion that completed.
7. Decline of the confirmation is exit 4 and belongs to #13/#14, not `runBatch` (never 4 after confirmation).
8. QA-V86 and QA-V93 stay carried to #14; QA-V94 (invisible characters in `Sanitize`) stays an open follow-up for the shared `text` package.
9. The owner's gate: the extra stderr line (QA-V104) and the plan edits (QA-V107).

## 11. Limitations

No `-race` (no C compiler): races judged by reading only. No Linux or macOS run (no WSL, no Docker): the unix tests and SIGPIPE are compiled and vetted, not executed. Real terminal rendering not seen. The Ctrl+Break tests depended on this session having a console. No GitHub, keychain or git involvement; all with fakes and sentinels. Scratch copies and logs are in the session scratchpad and not versioned.

## 12. Re-validation after DEV's fix (QA-V102, V103, V105)

**Verdict: APPROVE.** No blocking finding. Two items stay with the owner (QA-V104, QA-V107).

### 12.1 What changed

`exec.Config` gained an optional `OnCredentials func([]ports.Secret)`. `Execute` calls it on the executing goroutine in `prepare`: with the session and earlier tokens before the pre-execution check, and with the full set (including the renewed pair) after it. `batchObserver` keeps its redaction set in an `atomic.Pointer[[]string]` (`setSecrets`), `runBatch` sets it before `Execute` and passes `obs.setSecrets` as `OnCredentials`. New tests: `TestRunBatchRedactsEveryCredentialInProgressLines`, `TestRunBatchGOOSSelectsTheRestoreForm`, `TestFallbackListRedactsAndSanitizes`, `TestRunBatchNoticeIsWrittenBeforeTheReport`.

### 12.2 Commands

| Command | Result |
|---|---|
| `gofmt -l .` | empty |
| `go vet ./...`, `GOOS=linux go vet ./...`, `GOOS=darwin go vet ./...` | clean |
| `go test -count=1 ./...` | all packages `ok` |
| `go test -count=1 -v -run TestBatchChild ./internal/cli/` | `TestBatchChildPanic`, `TestBatchChildKilledDuringACopyHasNoDelete`, `TestBatchChildCtrlBreak` (both sub-tests) pass on Windows, not skipped (the console of this session was available) |
| Hidden characters | The record, re-decoded: only U+00A7 and U+00B7 (category Po), no format, control, bidi or space-separator code point |

### 12.3 Mutations (scratch copy)

| Mutant | Result |
|---|---|
| `OnCredentials` wiring removed from `runBatch` | killed |
| Second `OnCredentials` call removed in `exec` | killed (the renewed tokens appear in the progress lines) |
| Set built from the first secret only | killed |
| `GOOS` replaced by constant `"windows"`, or by `"linux"` | killed |
| `<-noticeDone` removed | killed |
| Fallback list without redaction; without sanitizing | both killed |
| Progress line without redaction | killed |
| Initial `setSecrets` dropping the session token, or the earlier one, or removed | survive: **equivalent**. `Execute` calls `OnCredentials` with the session and earlier tokens before any progress line, and a refused hand-off writes none |
| First `OnCredentials` call removed in `exec` | survives: **equivalent**, the call after the check sets the same values (plus the renewed ones) before the first `Starting`, and a panic in the check writes no progress line |

The two QA-V102 conditions now hold: the session token alone, the earlier token, the stored refresh token and the renewed access and refresh tokens are all redacted in the progress lines (test with five tokens, each in a repository owner; the line is asserted exactly, and no sentinel appears anywhere).

### 12.4 The "synctest deadlock" DEV reported for the `GOOS` mutant

I could not reproduce it for the `GOOS` constant: the mutant fails cleanly (`TestRunBatchGOOSSelectsTheRestoreForm/linux`: the single-quoted `git clone` is missing, and the output printed shows `COPY_PATH` because the Windows rules reject a POSIX path). The deadlock text appears for the **`<-noticeDone` removed** mutant: the test first reports `order [report], want the notice before the report`, and then the bubble panics (`main bubble goroutine has exited but blocked goroutines remain`) because the notice goroutine is still in its one-second sleep. Both are what a broken run should do: the failure message comes first and the panic only follows in the mutant. Not a finding.

### 12.5 Races and deadlocks by reading (no `-race`)

- `setSecrets` runs on the executing goroutine (the same one that calls `Starting`) and stores a freshly built slice through `atomic.Pointer`; the slice is never modified after the store; `Starting` loads it. No lock is taken, so the callback cannot block or deadlock, and it cannot interact with `mu`. The notice goroutine does not read the set. A panic in the callback (none possible: it only reads `Secret`s and stores a pointer) would fall under the existing `recover` of `Execute`.
- The callback receives the executor's `report.Credentials` slice; `setSecrets` copies the revealed values and keeps no reference to it.
- `exec` still starts no goroutine (`grep` finds no `go` statement in non-test `internal/core/exec`); the only addition is a field and a nil-checked call. The `Observer` interface is unchanged (the diff of `execute.go` touches only `Config` and `prepare`, plus the helper `credentialsKnown`). `Execute` has one more optional input; the slice 4 and 5 tests pass unchanged.
- A refused hand-off or an empty set returns before `prepare`: no callback, and no progress line either; `runBatch` sets the session and earlier tokens first anyway.

### 12.6 Findings

- **QA-V102: closed.** Fixed and pinned by tests and mutants (12.3).
- **QA-V103: closed.** `TestRunBatchGOOSSelectsTheRestoreForm` kills both constant-GOOS mutants.
- **QA-V105: closed** for the fallback redaction and sanitizing and for the notice-before-report ordering. The 82.4% coverage of `fallbackList` (the branch where building panics too) stays untested, non-blocking.
- **QA-V109 (non-blocking, wording).** The `<-noticeDone` mutant ends with a bubble deadlock panic after the clear failure message (12.4). It only occurs when the code is broken. If DEV wants a cleaner failure, release the sleeping hook (for example a channel instead of `time.Sleep`) when the test ends. Optional.
- **QA-V110 (non-blocking, wording).** The initial `setSecrets` call in `runBatch` and the first `OnCredentials` call in `exec` are redundant with each other (survivors above). Harmless belt and braces; keep or drop, DEV's choice.
- **QA-V104 and QA-V107 remain owner items**: the extra stderr line "the report could not be written to standard output" (not in the approved message catalogue; acceptable to keep, consider a next step), and the edits to the Approved plan (status line and the two paragraphs in 6.7 and 7.1, and the slice 6 authorization date that is not recorded in `docs/decisions.md`). QA-V106, V108 unchanged.

### 12.7 Limits, unchanged

No `-race` (no C compiler), no Linux or macOS run (the unix child tests and SIGPIPE are compiled and vetted only), no real terminal look, no real closed pipe on Windows. The list for #13 and #14 in section 10 stands; add to it that the call site must pass the earlier token (it now also feeds `OnCredentials` through `Execute`), and that the optional `OnCredentials` is set by `runBatch` and must not be bypassed by a future caller of `exec.Execute`.
