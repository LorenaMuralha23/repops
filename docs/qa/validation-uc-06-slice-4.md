# QA Validation: UC-06 Slice 4 (Pre-execution Check, Interrupt, Crash, Output Failure)

> **Status:** QA validation, 2026-12-09. Issue [#12](https://github.com/LorenaMuralha23/repops/issues/12).
> **Under test:** the uncommitted working tree on branch `feat/12-slice4-interrupt-crash` (base `161ecda`). New: `internal/core/auth/preexec.go`, `preexec_test.go`, `internal/core/exec/crash_test.go`, `interrupt_test.go`, `output_test.go`, `preexec_test.go`. Changed: `auth/guard.go`, `auth/connect.go`, `exec/execute.go`, `revalidate.go`, `change.go`, `copy.go`, `operation.go`, `report.go`, their tests and harness, `testfakes/execfake/{copier,operation}.go`, and one status line of the implementation plan.
> **Checked against:** [UC-06 spec](../specs/uc-06-execution-safety-and-report.md) (D-054, D-056) §4.2, §4.9, §4.12 item 1, §5, AC-08, 12, 15, 16, 17, 20, 30; [implementation plan](../architecture/plans/uc-06-implementation-plan.md) §5, §6.5, §6.7, slice 4; [plan review](plan-review-uc-06.md); [slice 2](validation-uc-06-slice-2.md) and [slice 3](validation-uc-06-slice-3.md) validations (QA-V80, V84, V85, V88); [ADR-0004](../architecture/adr/0004-credential-storage.md); [ADR-0008](../architecture/adr/0008-exit-status-codes.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. Mutations, probes and randomized runs ran on scratch copies outside the repository. No GitHub call, no real git, no real keychain, no interactive command.

## Verdict

**Approve.** No blocking finding. Five non-blocking findings (section 12) and three readings judged (section 11). One point is worth showing to the owner, at the slice 5 gate and not before it (section 11, reading 1).

Nothing found sends a change request after an interrupt, reports success after a panic, loses an in-flight result, or processes a repository with a rejected, changed, unreadable or unsaveable credential.

Conditions of the approval, as in the earlier slices:

- The approval covers the executor and the credential check **with fakes**. The stopping notice, the "further interrupts are ignored" rule, the output-flag wiring, SIGPIPE, the exit code, the child-process tests (AC-23) and the report rendering are slices 5 and 6. The program still links no caller: `go list -deps ./cmd/repops` lists neither `core/exec`, `core/plan` nor `execfake`, and the only importer of `core/exec` outside `core/exec` itself is the test fake `execfake`.
- No production caller of `exec.Execute` may be added before slice 6 (QA-V92 lists what the caller must do). QA-V80 and QA-V84 are closed at executor level by this slice; this condition replaces them.
- The real adapters (`Operation`, `LocalCopier`) must meet the context contract of QA-V93 (#13, #14).

## 1. Scope

| Check | Result |
|---|---|
| New dependency | None. `go.mod` and `go.sum` unchanged; `go mod verify` passes; `go mod tidy -diff` is empty |
| Caller of the executor outside tests | None (see above). `grep` for imports of `core/exec` in non-test files finds only `testfakes/execfake/operation.go` |
| Later-slice work | None found: no `cli` file changed, no rendering, no signal wiring, no goroutine in `core/exec` or `core/auth/preexec.go` |
| Other production changes | `guard.go` and `connect.go`: `refreshIfNearExpiry` takes the interrupt and the request context (section 7). `change.go`, `copy.go`, `revalidate.go`: the token comes from the pre-execution check |
| Existing tests | `auth` tests of UC-01 are untouched and pass. In `exec`, the changes to existing tests are additions (`Store` in the refusal table, a `LoadCalls` assertion, the probe token comparison with the run's token) |
| Files changed outside the allowed set | The implementation plan status line (slice 4 authorized "2026-12-09"). That authorization is DEV's statement; it is not recorded in `docs/decisions.md` (D-056 holds the standing authorization per slice). Not verifiable by QA |

## 2. Build and tests

```
$ gofmt -l .                                               -> (empty)
$ go vet ./...   (GOOS=windows, linux, darwin)             -> exit 0 each
$ go test -count=1 -timeout 5m ./...                       -> exit 0, every package with tests "ok"
$ go test -count=30 -shuffle=on ./internal/core/exec ./internal/core/auth -> ok, ok
$ go build ./cmd/repops                                    -> exit 0
$ go test -cover ./internal/core/{exec,auth}               -> exec 97.1%, auth 87.8%
$ git diff --check                                         -> exit 0
$ go mod verify -> all modules verified; go mod tidy -diff -> empty
```

659 `=== RUN` lines in `exec` and `auth` (subtests included). Below 100% in the new code: `exec.prepare` 90.9% and `exec.probe` 93.8% (both are the branches of QA-V91), `auth.PreExecution` 95.7%, `CredentialReadError.Error` 0%.

## 3. Pre-execution credential check (spec §4.2, AC-12)

Order read from `auth.PreExecution` and `exec.prepare`; each row has a test in `preexec_test.go` (exec and auth) and every row also holds under my randomized runs (section 8).

| Spec row | Result in code | Evidence | Verdict |
|---|---|---|---|
| Entry read once, near expiry or not | One `Load()` | `LoadCalls == 1`, `GetUser` never called | Met |
| Unreadable or removed entry | all `not executed` "credential could not be read", exit class failure | table test, plus mutant "unreadable not mapped" killed | Met |
| Stored token is not the session's | "stored credential changed", before any refresh, also near expiry and also with an interrupt | tests and mutant killed | Met |
| Not near expiry | requests start with the session token | test | Met |
| Refresh saved | new pair written before use, its token used by every read, copy step, probe, change and state check | `TestPreExecutionRefresh`; mutants "session token used, not renewed", "renewed token not returned" killed | Met |
| Save fails | "credential could not be saved", new pair absent from `Report.Credentials`, wins over an interrupt, no repository request | test (also interrupt during the write); mutant "interrupt wins over save failure" killed | Met |
| Refresh rejected | "credential rejected", wins over an interrupt | test; mutant "rejected ignored" killed | Met |
| Refresh fails otherwise (network, rate limit, 500, deadline) | continues with the current token; the deadline is a refresh failure, not "interrupted" | `TestPreExecutionRefreshFailure` (four cases) | Met |
| Interrupt before the refresh | no refresh is sent; all `not executed` "interrupted" | test; mutant "refresh sent after interrupt" killed | Met |
| Interrupt during the refresh (D-5) | the request context is detached with a 30 s deadline; the pair is saved; nothing is processed; with a hang, 30 s of fake time and the old token kept | `TestPreExecutionInterruptDuringTheRefresh`; mutants "refresh cancellable", "refresh without deadline", "refresh timeout 60s" killed | Met |
| Interrupt after the save | `ErrInterrupted` with the renewed token known and redacted | test | Met |
| Reasons win over an interrupt (S-11) | the interrupt is checked last | tests | Met |
| Upgraded session (S-3) | the session token is the stored one; the replaced token is only redacted | `TestPreExecutionUpgradedSession` | Met |
| Refused hand-off reads no credential | `Load` not called | `TestPreExecutionNotRunForARefusal`, refusal table | Met |

**Nothing is processed after a failed check.** `prepare` sets `report.Stop.Reason`; the first loop iteration then finds the batch halted before the spacing wait, the progress line and any request. The batch never refreshes again. A skipped repository keeps its outcome (`TestPreExecutionStopKeepsSkipped`).

**Redaction set.** `Report.Credentials` holds the session token, the earlier token, the stored access and refresh tokens and the renewed pair, in that order (asserted). The set is returned with every result, and is set early so that a panic inside the check still leaves the session and earlier tokens. Formatting a `Report` with `%v`, `%+v` and `%#v` shows no sentinel (tested; `ports.Secret` redacts itself).

## 4. Interrupt (spec §4.9, AC-15, AC-16, S-10, S-11, S-17)

| Moment | Observed | Spec | Verdict |
|---|---|---|---|
| Before the pre-execution check | all `not executed` "interrupted", exit class failure, no request | §4.9 last bullet | Met |
| Between two repositories, with steps that would answer anyway | rest `not executed` "interrupted"; no request, no progress line | AC-15 | Met |
| Spacing wait of a visibility change or deletion without copy | ends at once (300 ms of fake time into a 1 s wait); `not executed`; the repository is not announced | S-17 | Met |
| During the progress line | `not executed` (the extra check after the line); the repository was announced | S-17 | Met, see section 10 |
| First revalidation, with a read that answers a match anyway | `failed` "interrupted"; no copy, no change | AC-16, OQ-4 | Met |
| Copy aborted | `failed` "local copy failed", "interrupted", incomplete folder, no copy path | §4.5 row 1 | Met |
| Copy that finishes anyway | `failed` "interrupted" by the executor's own check, copy path kept | OQ-4 | Met |
| Spacing wait between copy and references | ends at once, `failed` "interrupted", copy path | §4.9 | Met |
| Reference check, final read | `failed` "interrupted", copy path | AC-16 | Met |
| Change in flight (`ChangeInFlight(true)` then an interrupt) | no request sent, `failed` "interrupted", flag cleared | plan §5 | Met |
| During the change, the 403 probe after it, the state check | detached context (not done, 30 s deadline); real outcome; the change is sent once; a second cancel changes nothing; rest `not executed` "interrupted" | S-10, AC-15 | Met |
| API 403 on a revalidation, interrupted before the probe | `failed` "interrupted", no probe sent (SSO 403 still stops the batch) | OQ-4 | Met, reading 2 |
| git 403 on a copy or reference check, interrupted | `failed` "interrupted" with the incomplete folder or copy path; a global answer that arrived wins | plan A-3 | Met |
| Interrupt with 401, rate limit, global 403 or removed scope (read, copy, references, probes) | the stop reason wins for this repository and the rest (8 stop cases, plus 3 cases where the real row is kept and the rest are "interrupted") | S-11, AC-08 | Met |
| Interrupt with a difference, a skip or a failed copy | the real row; rest "interrupted" | S-10 | Met |
| Interrupt that left nothing undone (during the last change; after the last entry) | exit class success, no stop recorded | OQ-6, AC-20 | Met |
| Interrupt cutting only the last repository short | `Report.Stop` is "interrupted" | S-13 | Met, reading 1 |

The scenarios of `interrupt_test.go` run inside `synctest`, so every wait is deterministic. They use fakes that **complete anyway** (`IgnoreContext`), so only the executor's own checks can stop the repository.

## 5. Crash (spec §4.9, AC-17, ADR-0008 item 3)

| Panic point | Result | Verdict |
|---|---|---|
| Revalidation, change, change of a deletion, in-flight notification, 403 probe after a refused change, state check, probe after the state check | repository in progress `unknown` "verify on GitHub" with detail "internal error"; 1 keeps its outcome; 3 and 4 `not executed` "internal error"; no progress line for 3; class partial | Met |
| Copy, probe and read after a git 403 | the same, with the incomplete folder | Met |
| Reference check, final read, change after a copy | the same, with the copy path | Met |
| First repository, without an earlier success | class failure | Met |
| Runtime error (nil map write) | the same as a panic | Met |
| Hand-off check, `Load`, refresh, save, progress line (all before the first repository) | every confirmed repository `not executed` "internal error", no repository request, class failure | Met |
| Spacing wait (a panic in `Done()`) | the repository is not started | Met |
| After an entry is recorded (`Recorded`, clearing the in-flight flag) | the entry never changes; the batch is never exit class success, also with all `succeeded` (partial) or all `skipped` (failure) | Met |
| After a batch stop; with an interrupt | the stop and the stopped entry are kept; crash wins over the interrupt rows | Met |

The panic value never appears in the report (`%+v`, checked in every case). `started` is cleared with no call between recording the entry and clearing the index, so a recorded entry cannot be turned into `unknown`.

## 6. Output failure (spec §4.9 [S-14], AC-30)

A failed progress line, and the flag `OutputFailed()` raised during repository 2 or while 3 is announced: 2 finishes with its real outcome, no request and no progress line for 3, 3 and 4 are `not executed` "output failed", class follows the outcomes. Precedence tested for four combinations: batch stop over output failure over interrupt, including a failed progress line together with an interrupt. Mutants "Starting error ignored", "OutputFailed not read" and "interrupt over output" were killed.

## 7. Existing login, list, select, logout

The refresh helper changed from `refreshIfNearExpiry(ctx, ...)` to `refreshIfNearExpiry(ctx, request, ...)`. Guard and Connect pass `ctx` twice. The only textual difference is in the "aborted" test: `ctx.Err() != nil` became `errors.Is(request.Err(), context.Canceled)`. For a context that is only cancelled, never given a deadline, this is the same. Every production context of these commands comes from `cli.SignalContext`, which is cancel-only; the only `context.With*` call in non-test code of `internal/core` is the new one in `preexec.go`.

**Differential test.** The same test (`qa_diff_test.go`, QA's, in a scratch copy) ran `Guard` and `Connect` against the base commit (`git archive HEAD`) and against the working tree: 2016 scenarios (2 functions x 2 expiries x 6 refresh answers incl. a hanging refresh x 7 cancel points incl. before, during and after the refresh, during the save, during `GET /user` x save failing or not x 6 `GET /user` answers). Output per scenario: result and error type, session token, calls in order, stored value afterwards.

```
$ cmp diff-base.txt diff-diffwt.txt   -> IDENTICAL (2016 lines each)
```

The existing `auth`, `cli`, `listing`, `selection`, `adapters/*` tests also pass unchanged. `list`, `select` and `logout` call neither the changed function nor `PreExecution`. Not run: the real binary against the real keychain (not a destructive risk, but it touches the user's real credential; the differential test and the unchanged `cli` tests were judged sufficient).

## 8. Randomized interrupt and crash batches

QA wrote its own fakes and its own oracle (not DEV's harness): `Operation`, `LocalCopier`, gateway, store and observer, each with an event counter; a random event gets a cancel, a panic or an output failure; fakes honor or ignore the context at random; random sleeps in `synctest`; a timer interrupt at a random time (so waits are hit); random stored-credential states (not near expiry, near expiry; unreadable, other token; refresh ok, rejected, network; save failing); random read, copy, reference, probe, change and state results including unknown statuses. Batches of 4 repositories, each of the three operations.

Invariants checked on every batch:

- no change request after the interrupt flag, none after a batch stop; its context not done and with the 30 s deadline; at most one per repository; at least 1 s apart; only after the exact step trace (`readok` and, for deletion with copy, `readok,verified,refsok,readok`);
- no read, copy, reference check, refresh, progress line after the interrupt, an output failure or a stop (except the read after a git 403 that has an answered probe, which the adapter would refuse);
- zero repository requests with a rejected, changed, unreadable or unsaveable credential; the token of every request equals the stored or renewed one;
- `succeeded` only with an accepted change or a positive state check on the right identifier; an accepted change is never reported as anything else (except `unknown` in a crash); a repository that got its change is never `not executed`, `skipped` or "interrupted";
- `not executed` entries were never touched; "internal error" only with a panic; "interrupted" only with an interrupt; every non-succeeded entry has a reason;
- a panic gives `InternalError`, never class success, never the panic value; the repository in progress is `unknown`; the copy path and incomplete folder are never lost;
- class success if and only if every entry is `succeeded` or `skipped` and no panic.

```
seeds 1 (40000 batches), 2 to 6 (60000 each): 340000 batches, 0 violations
sample (seed 1, 40000): 3710 crashed, 9808 interrupted, 48501 change requests, 89473 not executed,
  panics at load/save/refresh/probe/read/copy/refs/starting/inflight/change/state/recorded all hit,
  bad credentials: changed 2913, rejected 2818, unreadable 2958, unsaveable 1150
```

The oracle is independent but weak on reasons; run alone against the 73 mutants of section 9 it kills 27. DEV's targeted tests kill what it does not (and conversely).

## 9. Falsifiability

QA's mutations, one at a time on a scratch copy, run against `core/exec`, `core/auth` and `core/listing`. 73 mutants: **64 killed by DEV's tests, 9 survived** (6 first did not compile; adjusted and killed).

Killed, among others: every interrupt check of `process` and the loop (each removed on its own), the order of the in-flight flag and the last check, the spacing wait ignoring the interrupt, `recover` removed or without `InternalError`, `started` set early or never cleared, a crash dropping the paths, each of the four credential reasons not mapped, the token comparison, the refresh sent after an interrupt, the refresh context cancellable or without a deadline or with another timeout, the final interrupt check, the interrupt winning over a save failure, the renewed token not used, the renewed pair, the stored refresh token and the earlier token not redacted, the guard's two contexts, a read never aborted, any error under interrupt counted as aborted, the revalidation probe and git probe branches, **QA-V85: the signal context removed from the first and final read, the revalidation probe, the copy, the reference check, the git probe and the repository read after it (six mutants)**, **QA-V88: four variants of the announced-folder rule**, the change, its probe and the state check and its probe on the interrupt context or with no deadline.

Survivors (judged by reading; none is a safety gap):

| Mutant | Judgment |
|---|---|
| `trailing stop overrides batch stop` | Equivalent: a repository cut short by an interrupt is always followed by a halted one, which has already set the stop |
| `nil store accepted` | Equivalent in outcome: the nil store panics, the recover gives the same entries and `InternalError` |
| `guard: post-save check on request` | Equivalent: `PreExecution` checks the interrupt again at the end |
| `guard: aborted refresh not interrupted` | Equivalent in observable behavior: `GET /user` then reports the interrupt (also true of the base code; confirmed by the differential test only for the real code) |
| `probe zero reach without interrupt is aborted` | Unreachable: reach 0 needs a cancelled context, which only the interrupt produces |
| `no halted before spacing` | Test gap, harmless: up to 1 s of waiting after a batch stop or output failure (QA-V91) |
| `unknown pre-exec error proceeds` | Test gap in a fail-closed branch that cannot be reached today (QA-V91) |
| `no early credentials` | Test gap (QA-V91) |
| `aborted ignores interrupt state` | Test gap (QA-V91) |

## 10. DEV's deviations

| Deviation | Judgment | Owner decision |
|---|---|---|
| `Config` takes `Session`, `Store`, `EarlierAccess` instead of `Access` | Accepted. Plan §3 and §6.5 say the caller passes the session and the pre-upgrade token, and spec §4.1 hands over "the guard session and credential access". The executor must hold the store to read the entry; `Gateway` already existed | No |
| `Report.Credentials` | Accepted. Plan §6.5 says the check returns the run's credential values for redaction. It is part of the report data so that slice 5 can redact. The slice 5 renderer must use it and nothing else may read it; formatting is safe (`Secret`) | No |
| `PreExecution(ctx, store, gw, session, earlier)` returning `(Session, []Secret, error)`, with `*CredentialReadError` and `ErrCredentialChanged` | Accepted. Plan §6.5 describes both extra input and extra outputs; the two errors are the two §4.2 rows the plan names without a type | No |
| Extra interrupt and output check after the progress line | Accepted and needed. Without it an interrupt during the line would reach the first read, and S-17 ("started" begins with the first revalidation) would be violated: the repository would be `failed`, not `not executed`. Cost: a repository can be announced and then reported `not executed` | No |
| Fake changes (`IgnoreContext`; announce before the step; the interrupted copy returns the announced folder; the gateway honors `IgnoreContext`) | Accepted. They make the fakes more adversarial, as the plan asks (§8, "fakes honor the context") plus the opposite mode that exposes a missing check. No assertion was weakened. One difference: an interrupted copy now consumes its scripted reply | No |
| QA-V88 fixed in the executor (keep the announced folder when the result is unknown) | Accepted as the alternative named in QA-V88. Residual in section 12 | No |

## 11. The three readings

### Reading 1: `Report.Stop` is "interrupted" only if the interrupt cut something short

Implemented as: the stop is set when a repository was not started because of the interrupt, or when a started repository ended `failed` "interrupted" or with copy detail "interrupted" and the interrupt is still set at the end.

**Does the approved text decide it?** Only partly.

- OQ-6 decides the **exit status** of an interrupt that left nothing undone (0), and §5 decides the exit status of every other interrupt by the outcomes. The class of the run is therefore the same under any reading: `Report.Class()` does not read `Stop`.
- S-13 and §4.12 item 1 say: "After a batch stop, interrupt or output failure, one notice saying what stopped the batch". The sentence does not say whether an interrupt that stopped nothing (it arrived during or after the last repository, which finished with its real outcome, a success or a real failure) gets a notice. "What stopped the batch" favors DEV: nothing stopped. The word "interrupt" in the list favors the literal reading: any interrupt.
- §4.9 already requires a separate stopping notice on standard error when the interrupt arrives (S-10). The user has been told at the moment.
- No AC asserts either. AC-15 and AC-20 only assert outcomes and exit codes.

So the text does **not** decide it explicitly. It does not affect safety, outcomes or exit status, only whether one line appears in the report. The code comment on `Report.Stop` ("an interrupt that left nothing undone is not recorded") is also too narrow: an interrupt with a real failure on the last repository is not recorded either (part of QA-V89).

**Recommendation.** Keep DEV's reading, and do not hold the slice for it. It is the more natural meaning of "what stopped the batch", and a notice "interrupted" above a report that ended with exit `0` would be confusing. Ask the owner for one line at the slice 5 gate (report layout, where the notice is rendered), so that the spec says it: "the notice is shown only when the interrupt stopped a repository from starting or cut one short". Until then the reading stays a Suggestion. If the owner wants the literal reading, `Report` needs one more field (an "interrupt seen" flag); no other code changes.

The same question exists for an output failure that arrives during the last repository: `Stop` is empty, no notice. It follows the same answer.

### Reading 2: API 403 on a revalidation plus an interrupt becomes `failed` "interrupted"

Accepted, no owner decision. `readFailure` first lets the answers that need no probe win (401, rate limit, SSO). For another 403 it calls the probe on the signal context; `ProbeAccess` returns "no result, interrupted" without sending, and the repository is `failed` "interrupted". S-10 allows aborting any read made before a change request, the probe is such a read, and OQ-4 covers an interrupt during a revalidation. A global cause is not hidden from the user in any way that matters: nothing runs after the interrupt, and the rest are `not executed` "interrupted" (the batch-stop wording is only lost when the probe would have found a global cause). The plan states the same for git 403 (A-3). Cost: the report says "interrupted" and not "remote authorization refused (HTTP 403)". The probe after a **change** 403 is detached and always completes (tested).

### Reading 3: a read is aborted only on `context.Canceled`; `ProbeAccess` treats any unclassified error under cancel as interrupted

Both are fail-closed, and neither can lead to a change request. They are not consistent with each other, and the plan text describes the read rule only:

- Reads: an error is "aborted" only if `errors.Is(err, context.Canceled)` and the interrupt is set. The GitHub adapter returns `ctx.Err()` itself when the context is done (`transportError` in `client.go`), so a real interrupted request is `context.Canceled`. A deadline gives `DeadlineExceeded`, which stays "revalidation could not be completed", as plan §6.5 requires. An interrupted read whose adapter wraps the error as a network error would be reported "revalidation could not be completed" instead of "interrupted": safe, and then the batch halts anyway.
- Probe: QA ran it (scratch test) with a gateway that answers while the context is cancelled:

```
answer 500                 -> no reach, error interrupted
answer network error       -> no reach, error interrupted
answer 404                 -> no reach, error interrupted
answer 401 / ErrRejected   -> ReachGlobal, rejected
```

An answer that arrived (500, 404) is thus reported as "interrupted", contrary to the sentence in plan §6.5 ("an answer that arrived is classified even if an interrupt arrived meanwhile; interrupted only for an aborted request") and to the comment on `ProbeAccess`. A read with the same answer keeps its own row. Effect: only the label of a repository already failing with no request sent. See QA-V90. No owner decision.

## 12. Previous findings and new findings

| ID | Status |
|---|---|
| QA-V80 | **Closed at executor level.** Tests for all seven items exist and mutants are killed. The wiring half (second interrupt ignored, notice) is slice 6 |
| QA-V84 | **Closed at executor level** (section 4 covers the slice 3 table of section 9) |
| QA-V85 | **Closed.** Test `TestInterruptReachesEveryStepBeforeTheChange`; the six mutants are killed |
| QA-V88 | **Partly closed.** The executor now keeps the announced folder when a result is unknown or "verified" without a path. Residual: a **known** failure (`CopyInterrupted`, network, local, ...) that returns no `TempFolder` replaces the announced folder with nothing, so a folder left on disk is not reported. That is the real copier's contract, for #14 |
| QA-V86, V87 | Unchanged, carried to #14 |

### Blocking

None.

### Non-blocking

| ID | Finding | Suggested action |
|---|---|---|
| QA-V89 | `Report.Stop` semantics (reading 1): its comment says only "an interrupt that left nothing undone is not recorded"; the same holds for an interrupt that arrived with a real failure on the last repository, and for an output failure that arrived then. No test or AC pins either | Fix the comment; add a test for both cases; ask the owner at the slice 5 gate (section 11) |
| QA-V90 | `ProbeAccess` reports "interrupted" for an answer that arrived but is not classified (500, 404, network) when the context is cancelled, unlike a read and unlike plan §6.5 and its own comment. Safe | Either answer "undetermined" for an answer that arrived, or correct the plan sentence and the comment; add the test |
| QA-V91 | Fail-closed code without a test (mutants survive): (1) the `default` branch of `prepare` (an unknown error of the check gives "internal error" and `InternalError`); (2) `Report.Credentials` after a panic inside the check; (3) `aborted` needing the interrupt to be set (a stray `Canceled` must not read "interrupted"); (4) no spacing wait after a batch stop or output failure | Add the four tests; (1) needs an in-package hook because the branch cannot be reached through the public API today. Optional: replace (1) by a test that `PreExecution` returns only the five listed errors |
| QA-V92 | Slice 6 hand-off. (a) `Observer.OutputFailed` is read by the executor goroutine and written by the `AfterFunc` goroutine, and `ChangeInFlight` is written by the executor and read by the notice: both need atomics or a lock. (b) If the notice write fails just after the executor has already marked the rest "interrupted", they stay "interrupted" (cosmetic). (c) A repository can be announced and then be `not executed` after an interrupt during its progress line; the notice must not claim it started. (d) The second interrupt, SIGPIPE, the exit code, the "log in again" text for the three credential reasons, and AC-23 (child process, crash and interrupt, no delete after a kill) are not testable yet. (e) The caller must pass the session and the earlier token of this run (`Config.Session`, `Config.EarlierAccess`) and redact with `Report.Credentials` | Slice 6 tests |
| QA-V93 | Contract the real adapters must meet (#13, #14): an interrupted read, copy, reference check or probe returns `ctx.Err()` itself (`context.Canceled`), never wrapped as a network error; an interrupted copy returns the temporary folder (QA-V88 residual); a change request, its probe and state check run on the context the executor gives them, which has a 30 s deadline and ignores the interrupt | Contract tests in #13 and #14 |

## 13. Hygiene

The 21 changed and new files were scanned. No control, format or unusual space character other than tab and line feed; no CR or BOM. The only non-ASCII characters are the section sign (all files) and the middle dot (the plan header). No local path, no e-mail address, no private key. The only token-shaped strings are the `gho_SENTINEL...` and `ghr_SENTINEL...` test fixtures, which are not credentials.

## 14. Limitations

- Windows only; Linux and macOS were vetted, not run (D-025).
- No `-race` run: this machine has no C compiler (`cgo` is required). `core/exec` and `core/auth/preexec.go` start no goroutine, so the risk is in the slice 6 observer (QA-V92 (a)).
- Everything is verified against fakes. No real HTTP, git, keychain or terminal was used; real interrupt delivery (Ctrl+C, Ctrl+Break, SIGTERM, console close) is slice 6 and #13/#14.
- "Equivalent" and "unreachable" mutants (section 9) were judged by reading, not proven.
- The three readings are judged against the approved text; the owner has not seen them.
- Slice 4 authorization (plan header) not verifiable (section 1).
- No commit, push, PR, board change or comment was made, as instructed. The `[QA]` evidence is not yet on #12, and `docs/project-status.md` still lists QA-V80, V84, V85 and V88 as carried.

## 15. Evidence

Scratch material (outside the repository, not versioned): the differential test, the randomized test with its oracle, and the mutation scripts, under the session scratchpad. Commands are in section 2. The randomized test is run as `QA_N=60000 QA_SEED=<n> go test -run QARandom ./internal/core/exec` in a scratch copy of the tree.
