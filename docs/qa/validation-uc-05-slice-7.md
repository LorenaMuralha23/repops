# QA Validation: UC-05 Slice 7 (Command wiring, `repops delete`)

> **Verdict: APPROVE** (no blocking finding; 9 non-blocking findings, QA-S7-1 to QA-S7-9; the six DEV open items are judged in section 9, three of them need an owner decision).
> **Scope:** uncommitted work on branch `feat/14-slice7-command-wiring` (base `5cd8b90`): new `internal/cli/delete.go` and the five `delete*_test.go` files; changed `internal/cli/{cli,commands,select}.go`, `cmd/repops/main.go` and `main_test.go`, `README.md`, `internal/cli/visibility_test.go`, `internal/adapters/github/deletion_stub_test.go`, `internal/core/deletion/{harness,scenarios}_test.go`. The `docs/decisions.md` D-068 row is the orchestrator's and was ignored.
> **Checked against:** [UC-05 plan](../architecture/plans/uc-05-implementation-plan.md) section 10.1 (slice 7 row), section 3 (steps, upgrade, S-3), section 6 (`runBatch` call site), section 15 (AC rows); [UC-05 spec](../specs/uc-05-delete-repositories.md) AC-01 to AC-05, AC-07 (dispatch), AC-09, AC-10 to AC-17, AC-30 (partial), AC-31, AC-32 (review list), AC-37, BR-08, BR-10, BR-12; the UC-04 command as template; the carry-forwards of [slice 2](validation-uc-05-slice-2.md), [3](validation-uc-05-slice-3.md), [4](validation-uc-05-slice-4.md), [5](validation-uc-05-slice-5.md) and [6](validation-uc-05-slice-6.md).
> **Method:** I changed no file outside `docs/qa/` (this record is the only one; `git status` at the end shows the same modified and untracked files as at the start, and `go.mod` and `go.sum` are unchanged). My experiments ran on the unmodified tree (the two full suite runs, `go list`, `go vet`, the built binary) or in a scratch copy of the working tree outside the repository (my tests, the mutants, the orphan experiment). Hostile strings were built from code points and escapes. No GitHub call, no real repository, no network beyond loopback (the local TLS git server of `gitcopytest`).

Labels: **Validated** where QA ran it and gives the evidence; **Hypothesis**, **Suggestion** or **Open question** otherwise.

## 1. Environment and limitations

Go 1.27.4 windows/amd64; Windows 11 Home (pt-BR); git 2.54.0.windows.1; PowerShell 7, Windows PowerShell 5.1 and cmd present. No WSL, no Docker: **no Linux or macOS run** (L-1: those OS are compile and vet only). No pseudo-terminal: the **built binary was run only for help, usage errors and the non-terminal refusal** (L-2); every interactive path was driven through DEV's CLI test rig (the dispatcher with the production command table, the real selection view on a fake terminal) and my additions to it. The GitHub side is always a fake repository gateway: the real adapter's `DELETE` with the CLI in front of it (no body, headers, one request per second) is not exercised end to end (L-3, finding QA-S7-2). Signals are simulated in process (a context cancelled at a chosen point), as production maps them; I did not send a real Ctrl+Break to a child (L-4, slice 8 child tests). The drive-root case of AC-07 ran inside DEV's suite (it creates and removes `C:\repops-test-<hex>`, Q-5 of D-065); I did not repeat it separately. Reading an orphan process's environment block was not done (L-5, section 7).

## 2. Evidence summary

| Area | Result |
|---|---|
| `gofmt -l internal cmd` | clean |
| `go vet ./...` with `GOOS` windows, linux, darwin | clean on all three (linux and darwin are compile and vet only) |
| `go.mod`, `go.sum` | unchanged (`git diff --quiet` returns 0) |
| `go test -count=1 ./...`, `TEMP` and `TMP` = `C:\qa7t` | **2 of 2 green.** Run 1: copier 290.8 s, `internal/cli` 166.2 s, github 42.1 s. Run 2: copier 265.9 s, `internal/cli` 141.7 s, github 40.7 s; wall time 270 s. After run 2: **0 entries** in `C:\qa7t`; **no git, standin-git, go or test process** running; no `repops-git-*` or `repops-test-*` folder anywhere. (The `internal/cli` package was 81 to 84 s in slice 6, so slice 7 roughly doubled it.) |
| `go list -deps ./cmd/repops` | contains `internal/adapters/gitcopy` and `.../gitcopy/internal/copier` (production) and **no** `gitcopytest`, `net/http/httptest`, `net/http/cgi`, `testfakes`. The guard is now non-vacuous (QA-S4-12 resolved). Same result with `-test`. In the **built binary** (`go tool nm`): 77 symbols of `gitcopy/internal/copier`, 0 of `gitcopytest`, `net/http/httptest`, `net/http/cgi`, `testfakes`, `execfake` |
| Hidden Unicode, personal paths, secrets in the 16 changed or new files | **none.** The only non-ASCII code points in added lines are U+00A7 (comments, as in the existing files); the README additions and the other existing non-ASCII (U+2014, U+2192) were already in the base. No BOM, no CR. No user name, home path, token-shaped string or key |
| AC-32 review greps (production code) | `exec.Execute(` has one caller (`internal/cli/batch.go:70`); `os.Exit` only in `cmd/repops/main.go:27` (and `spikes/`); `RemoveAll` only in the copier's isolation folder (`env.go`) and the test server, none added by this slice; no `safe.directory` anywhere in production code; slice 7 adds no `os/exec`, `net/http` or `RemoveAll` line |
| My own battery (section 3 to 7) | **0 defects**; 1 test-gap finding (mutant survivor), 3 observations |
| Mutants of my own on the new production code | **31 valid, 30 killed by DEV's tests, 1 survived** (section 10); 6 more were invalid (build failure) and are not counted |
| Orphan experiment (DEV open item 1) | **reproduced**: 10 orphans in 260 random kills; 0 in 220 with the parent inside a kill-on-close job (section 7) |

## 3. Upgrade before the listing, S-3, earlier token (AC-01 to AC-05, AC-17, OQ-1)

Read from the code: `selectRepositoriesFor` runs `requestDeletePermission` when `checkPermission` returns `PermissionNeedsUpgrade`, before `listing.ListOwned`; `earlier, s = s.Access, granted`; then `ctx.Err() != nil` gives the S-3 text and exit 4 with no listing. `runDelete` builds `secrets` from both tokens, passes `r.Session` (the upgraded one) and `r.EarlierAccess` to the batch, and `Deps.GOOS` as `GOOS`. Only `OpDelete` can return `PermissionNeedsUpgrade`, so `list`, `select` and `visibility` are unchanged (their tests pass in both full runs; `visibility_test.go` changes only by one table entry that adds `deleteCommand` to the zero-configuration guard).

Behavior, shown by DEV's tests in the two green runs and by my mutants (section 10): the gateway log is `GET /user`, device code, poll, `GET /user`, first listing page (upgrade complete before any listing request); the device code asks for `repo delete_repo`; the listing uses the new token; every upgrade failure (other account, scope missing, rejected, keychain write failure, network, rate limit, 403) is exit 1 with the previous entry kept and no listing; denied, expired, abandoned and interrupted while waiting are exit 4 with no listing; an interrupt inside the store write leaves the complete new credential, prints the S-3 text and gives exit 4; an interrupt in the listing after an upgrade is exit 1 (D-046). Each of these branches is pinned: the mutants "no upgrade", "no earlier token", "listing with the old token", "no S-3 check", "S-3 exit 1" and "S-3 with the wrong text" were all killed.

My addition: `TestQA7EarlierTokenInCopierPathsAndText` (upgrade, fake copier whose raw `CopyPath` and `TempFolder` contain the earlier token and ESC, and whose text contains the token raw and in base64): stdout and stderr contain neither the token, nor its base64, nor a raw ESC; the report shows `[REDACTED]` and the visible escape `\x1b`, and, because the path is unsafe, the restore block uses the `COPY_PATH` placeholder (QA-W3-4 behavior, `clean` is mandatory and in use). **Validated.**

## 4. Dispatch, cancels and signals (AC-06 to AC-13)

DEV's tests (green twice) cover every cancel with "no request after the listing, no copy, nothing on disk, store unchanged, no report, exit 4" (12 prompt cases, 10 signal stages including "arriving with the answer" and "during the git check, which also fails", the signal seen only after the answer, a terminal read error is 1), the preview of F5 with and without a copy, the confirmation and input rules through dispatch (paste, 4,096-byte cap), the folder cases and the refusal cases through dispatch, the folder rules following `Deps.GOOS`, the incomplete suffix (AC-37) through dispatch, the crash text never naming the folder, and the call site (context value, session, `GOOS`, gateway, store, the real `*deletion.Operation`, the copier only with a copy, nothing discarded or written after the accepted answer, 5 bytes more left in the input). I confirmed the strength of these by mutants (section 10: `GOOS` fixed, `folderEnv` goos fixed, preview built for the wrong kind, operation built for the wrong kind, `ok` checks removed at each of the three steps, the batch context replaced, `Deps.Repositories` check removed, the wrong operation name passed to the selection step: all killed).

AC-09 through dispatch: `nocopy` starts no git process and never calls `CheckGit`; `copy` runs exactly `git --version` once in an isolation folder that is gone afterwards; missing or old git ends with exit 1 before the preview. Real-copier counter in `TestDeleteGitProcessesThroughDispatch`. **Validated.**

## 5. Real copier plus real executor: no DELETE when the repository changed

DEV's rig (real `gitcopy` copier, real `deletion.Operation`, real `exec.Execute` through the real `runBatch`, local TLS git server, fake repository gateway) has 6 final-read variants and 4 first-read variants, two mid-copy pushes (AC-27), the 5-repository batch with one refused deletion (AC-30 1, 2, 5), the stops at repository 3 of 5 (AC-30 6), the panic in copy and in reference check (AC-30 8), and the failing copy and incomplete-folder cases. All green twice.

My own cases on the same rig (`TestQA7*`, scratch copy):

| Case | Result |
|---|---|
| Final read after a verified copy: private flag changed, identifier 0, fork absent, fork true, empty visibility, HTTP 404, 500, 401, network error, rate limit, 403 (11 variants) | **no DELETE in any**; exit 1; one `GET` before and one after the copy |
| Final read says **archived** | **DELETE is sent, exit 0**: correct, not a defect: the spec says "a repository archived after the preview: still deleted (archived is not compared for deletion)" (spec section 8, Edge Cases) |
| Hostile names reaching the real copier through dispatch (`..`, `.`, `a/b`, `a\b`, `CON`, `x:y`, `alpha.`, `alpha ` with a trailing space, empty, NUL inside, `..\..\x`, `C:\evil`, `\\srv\sh\x`; 13 names) | exit 1, **no DELETE**, exactly one request (the first read), nothing created outside the destination folder, no request to the git server for `..`; the 14th name (`alpha.repops-incomplete`) is refused at the dialogue (AC-37), exit 1, no folder prompt. The fake repository gateway accepts these names, so this exercises the copier's and the command's refusals, not the adapter's own path-segment check (which has its own tests) |
| Signal at the 1st, 2nd and 3rd request the git server receives (clone, verification, reference check) | exit 1 with `Stopped: interrupted`, **no DELETE**, no `repops-git-*` folder left (the rig fails the test if one is), no git process left; at the 1st and 2nd the report shows `incomplete copy folder: ...alpha.repops-incomplete (not a copy)`; at the 3rd it shows the verified copy path with `reason: interrupted` and the restore block |

**Validated:** the Slice-5 Q3 carry-forward ("a repository changed between copy and final read gets NO DELETE" with the real copier and the real executor) and the AC-18 and AC-19 re-run with a copy kind (the `harness_test.go` change adds `withCopy` runs of the three row tables with a verified copy, a matching reference check and two reads per repository, and asserts exactly one copy and one reference check per repository).

## 6. AC-15 on the real copier's output, in three real shells

DEV's test does the whole run with the real copier into a folder with a space and two non-ASCII characters (U+00E9, U+4E2D), then runs the printed lines in the shells present, with and without `safe.bareRepository=explicit` (and a control: the old `-C` form fails). I repeated it independently: I ran a copy of two repositories (one with branches `main`, `feature/x` and tags `v0`, annotated `v1`; one empty) into `C:\qa7t\dump dir <U+00E9><U+4E2D>\sub`, saved the report, and ran its printed lines myself in **pwsh 7, Windows PowerShell 5.1 and cmd**, each with `GIT_CONFIG_COUNT=1`, `safe.bareRepository=explicit` and without it, against a fresh bare remote.

Result in all six combinations: exit 0; the remote holds `refs/heads/feature/x`, `refs/heads/main`, `refs/tags/v0`, `refs/tags/v1`; the cloned working copy has `origin/main`, `origin/feature/x`, `v0` and `v1`. Control with the explicit setting: `git -C "<copy>" push ...` fails with `fatal: cannot use bare repository ... (safe.bareRepository is 'explicit')`, so the setting was in effect and the printed `--git-dir` form is the one that works. The printed lines use `git clone "<abs path>"` and `git "--git-dir=<abs path>" push NEW_REMOTE_URL --all` and `--tags`; the paths are the absolute `CopyPath` values; the restore text appears once. **Validated** (the carry-forward of slice 3 item 2). The live restore at a real deletion stays a slice 8 step (carry-forward 4).

## 7. DEV open item 1: orphaned suspended child on Windows (reproduced, assessed)

**What the code does.** `run_windows.go` `startTree` starts git with `CREATE_SUSPENDED | CREATE_NO_WINDOW`, then opens a handle, creates a kill-on-close job, assigns the process to it and resumes the thread. Between `cmd.Start()` and `AssignProcessToJobObject` the child is in no job. A hard kill of RepOps there leaves the child suspended and orphaned (the job handle and everything else die with the parent, but the child was never in the job).

**Reproduction (Validated).** In a scratch copy I added a test that starts a stand-in child (`PING.EXE -n 300`, never `git`) through the unmodified production `startTree` with `QA_FAKE_TOKEN=<fake>` in its environment, then `terminate`, `Wait` and `close`, in a tight loop. A PowerShell script starts that test binary, waits a random 100 to 1,500 ms, kills it with `Stop-Process -Force` (TerminateProcess, the effect of "End task" or a power loss), waits 400 ms and counts `PING.EXE` processes whose parent is the dead one.

| Variant | Kills | Orphans | Rate |
|---|---|---|---|
| Production as is | 40 + 80 + 140 = 260 | 1 + 2 + 7 = **10** | 3.8% |
| Parent first assigns **itself** to a kill-on-close job (one call, `newJob` plus `AssignProcessToJobObject(job, CurrentProcess)`), then the same loop | 80 + 140 = 220 | **0** | 0% |

Each of the 10 orphans had a thread in `Suspended` wait state (checked before I stopped it). I stopped all of them; none remained.

**Severity (Suggestion, QA assessment).**

- The orphan **never runs**: no network, no disk write, no git code. It is a suspended process, not a running git.
- Token exposure: the token is only in the environment block of the process (`GIT_CONFIG_VALUE_n`, only for the clone and the reference check, not for `git --version`). Whether the orphan's block really holds it, I did not read (L-5); by `CreateProcess` semantics I expect so (Hypothesis). It is readable only by the same user (or an administrator), who can already read the credential store and RepOps' own memory under the ADR-0004 threat model (Hypothesis, not re-read for this task). The token expires in about 8 hours, and the orphan lasts until the user stops it or reboots.
- Residual cost: a leftover suspended process; possibly a handle on the isolation folder (not checked), which would then remain.
- Probability in real use: my loop starts and kills children continuously, so 3.8% is an upper bound of the fraction of kills that land in the window. A real run spends microseconds per git start out of seconds of work, and only a **hard kill** of RepOps (not Ctrl+C, Ctrl+Break, console close or SIGTERM-like events, which RepOps handles) can hit it.
- Does the job's `KILL_ON_JOB_CLOSE` cover it? **No**, by construction: the child is not in the job yet. It does cover everything after the assignment (the existing slice 4 tests and my runs show no orphan from that phase).

**Options.**

1. Record as a known limitation (README limitation paragraph already mentions leftover git processes on a kill) and the spec/ADR-0006 note; no code change. Residual risk low.
2. Put the RepOps process into a kill-on-close job at start (Windows only; ignore errors; children are created inside the parent's job automatically, and the per-git job nests on Windows 8 and later). My experiment: 0 of 220. Roughly ten lines in `cmd/repops` or the copier package, but it changes the process model for all commands (the whole tree dies with RepOps), needs a test, and I did not test it under Windows Terminal, under a CI job or on an older Windows. **Suggestion**, owner decision.
3. Create the child directly inside the job with `PROC_THREAD_ATTRIBUTE_JOB_LIST`. Go 1.27.4's `syscall.SysProcAttr` has no such field (I read its definition: `CreationFlags`, `Token`, `ParentProcess`, `AdditionalInheritedHandles` and a few others), so this needs a hand-written `CreateProcess` and rewriting the slice 4 start path: the largest change.

**Recommendation:** **not blocking** slice 7 (the code is slice 4's, already validated with this window documented only implicitly; slice 7 adds no new exposure beyond more git starts). I recommend option 1 now (accept and document: owner decision) and option 2 as a small follow-up issue before the live run if the owner wants the residual closed. This is QA-S7-1.

## 8. AC-32 review list and import guard

Production code, run by grep and `go list` (section 2): one `exec.Execute` caller; one `os.Exit`; `RemoveAll` only for the isolation folder owned by the copier; no `safe.directory`; `deleteCommand` is registered with the zero configuration (`TestProductionCommandsPassTheZeroTestConfiguration` now includes `deleteCommand`; my mutants "command renamed" and "command removed" were killed by `TestDeleteHelpAndUsage`); `main.go` passes **one** `gitcopy.New()` value as both `Copier` and `Git` (mutants "two values", "no Copier" and "no Git" were killed by `TestProductionDepsUseOneProductionCopierForCopyAndGit`); the copier is the real one only for a copy kind (mutant "always passed" killed by the call-site test, "never passed" killed too). The folder hooks (`join`, `removeFile`, `removeDir`) stay nil in production: `runDelete` builds `folderEnv{goos: deps.GOOS}` and nothing else. `gitcopy.New()` against `Production()` is pinned by slice 4's `TestNewHasProductionSettings`.

## 9. DEV open items and deviations, judged

| # | Item | QA opinion | Owner decision? |
|---|---|---|---|
| 1 | Orphaned suspended git (section 7) | **Reproduced; not blocking.** Recommend record as limitation now; optional follow-up with the self-job (option 2) | **Yes**: accept as limitation or schedule the follow-up (QA-S7-1) |
| 2 | QA-S5-8: operating system text in the report | Behavior **validated**: the copier's text is sanitized and redacted again by the executor (my test: token, base64 and ESC removed; `detail: local file system error: <sanitized text>`). The spec template literally allows `<sanitized text>`; the open point is only that on a pt-BR Windows the OS text is in Portuguese. README documents it. I did not see a real OS error text through the copier in my runs | **Yes**, minor: accept and keep the README limitation, or ask PO to add to spec section 4.9 "the operating system's own text, sanitized" (QA-S7-4) |
| 3 | AC-14 bodiless `DELETE` and the 1 s spacing with the real copier | Covered separately: the bodiless real-adapter `DELETE` in the slice 1 and 2 stub tests (the stub test file is edited here and green), the spacing through dispatch with a fake clock (`TestDeleteEndToEndWithoutACopy`: at least 1 s between deletions and before the second revalidation). **Not covered end to end**: real adapter behind the CLI; spacing with the real copier (real git time would break a fake clock). **Accept**, record as limitation; the slice 8 manual harness with the deletion log and the live run must show both (QA-S7-2) | No (acknowledge) |
| 4 | `previewDelete` signature without `abs` (folder from the operation) | **Accept.** The folder shown is `op.Folder()`, the one the executor copies to and `exec.Execute` checks again; a mutant that built the preview for the wrong kind was killed | No |
| 5 | ADR and test-strategy amendment lines (D-11) not written | D-065 **approved D-11 as recommended** ("Documents amended after approval"), so the content needs no new owner approval. By grep: ADR-0006 has no "no-replace" text yet; the ADR-0002, ADR-0005 and test-strategy edits are partly or fully present (ADR-0005 mentions the identifier read). DEV owns the plan's file list, so **DEV writes the amendment lines** in the slice 8 documentation commit or before the PR; PO reviews; QA checks them (slice 1 carry-forward 7: README and the allowlist wording; the README text matches the allowlist code, ADR-0005 I only grepped) | No new approval needed; owner to say when |
| 6 | Suite cost about 4.5 min | Confirmed: 270 s wall, the copier package 266 to 291 s (slice 4) and `internal/cli` 142 to 166 s (slice 7 added about 60 to 80 s). **Accept** for now; CI (#40) can run packages in parallel; no test was found sleeping without a reason in the new files (real-git rig cases take 1 to 3 s each) | No (acknowledge; revisit at CI) |

## 10. Mutants of my own (new production code)

Method: one mutation at a time in a scratch copy of `delete.go`, `select.go`, `commands.go` or `main.go`, `go build`, then the slice 7 and regression tests (`TestDelete*`, `TestSelect*`, `TestProduction*`, `TestVisibility*` of `internal/cli`, or `cmd/repops`) with `-failfast`. **31 valid, 30 killed, 1 survived;** 6 invalid (do not compile: unused variable after the mutation, so they are not evidence). A first attempt ran two copies of my script at once in the same scratch tree; I discarded those results and re-ran everything from mutant 3 with one instance (mutants 1 and 2 were produced earlier by a single instance).

Killed (by): no `Copier` nil check, no `Git` nil check (`TestDeleteWithoutItsDependenciesIsAProgrammingError`); earlier token left out of the secrets (`TestDeleteRedactsTheEarlierTokenInTheReport`); copier passed even without a copy (`TestDeleteUpgradesBeforeTheListingAndHandsOffBothTokens`) and never passed (`TestDeleteBatchCallSite`); `GOOS` fixed to linux, `EarlierAccess` empty in the batch config, session without its token (upgrade test); `folderEnv` goos fixed (`TestDeleteUnusableFoldersEndTheCommandBeforeThePreview`); preview or operation built as plain delete (`TestDeletePreviewOfF5ThroughDispatchSendsNothing`); no secrets to the preview and a nil `Store` (`TestDeleteRedactsTheEarlierTokenInTheReport`); upgrade never run, upgrade under a false condition, earlier token dropped, no S-3 check, S-3 with exit 1, S-3 with the wrong text, `EarlierAccess` not returned (`TestDeleteUpgradesBeforeTheListing...`, `TestDeleteInterruptAfterTheUpgradeWriteCancelsBeforeTheListing`); command removed and renamed (`TestDeleteHelpAndUsage`); `main.go` with two copier values, no `Copier`, no `Git`; `copier = nil` for a copy (`TestDeleteBatchCallSite`); `ok` check removed after the selection, after the dialogue, after the preview (`TestDeleteGuardFailures`, `TestDeleteWithBothPermissionsHasNoUpgrade`, `TestDeleteEveryCancelSendsNothingAndCreatesNothing`); batch context replaced by `context.Background()`; `Deps.Repositories` nil check removed; selection step called with another operation (`TestDeleteGuardFailures`).

**Survivor S1:** `askDeleteOperation(..., deps.Git, nil, stderr)` instead of `secrets`. No dispatch test puts a token inside a refusal text of the dialogue (the incomplete-suffix line or the folder-unusable line). My test `TestQA7TokensInDialogueRefusals` (an upgraded run, a selected repository named `tok-<earlier token>.repops-incomplete`, answer `copy`) passes on the shipped code (the line shows `tok-[REDACTED].repops-incomplete`) and **fails on the mutant** (the earlier token is printed in clear in `repops delete: ...cannot be copied...`). The shipped code is correct; the gap is in DEV's tests (QA-S7-3). A second test of mine (the current token inside a typed folder) passes on both, because the generic token pattern also catches that shape.

## 11. Findings

All non-blocking.

| # | Severity | Finding | Reproduce | Suggested action |
|---|---|---|---|---|
| QA-S7-1 | non-blocking (owner decision) | On Windows a hard kill of RepOps between process creation and job assignment leaves a suspended git (with the token in its environment) orphaned: 10 of 260 random kills in a tight loop, 0 of 220 with a parent self-job | section 7 (`startTree` through a stand-in, `Stop-Process -Force`) | Accept and document, or follow-up with a self-job (about ten lines plus a test) before the live run; do not rewrite the start path |
| QA-S7-2 | non-blocking (limitation) | The real GitHub adapter behind the CLI is never run: `DELETE` without a body and the 1 s spacing with the real copier are proved only separately | AC-14 is covered by `TestDeleteEndToEndWithoutACopy` (fake clock, fake gateway) and the adapter stub tests | The slice 8 manual harness with the deletion log and the live run must record the real request (method, path, no body) and the timestamps |
| QA-S7-3 | non-blocking (test gap) | Mutant S1: tokens in the dialogue's refusal texts (incomplete suffix, folder unusable) are not tested through dispatch with an upgraded run | section 10, my `TestQA7TokensInDialogueRefusals` | DEV adds one test: a name `x<earlier token>.repops-incomplete` with `copy` (and optionally the current token) |
| QA-S7-4 | non-blocking (spec wording) | Operating system text in the report's copy detail is in the user's language; README documents it, spec section 4.9 gives examples with constant texts only | open item 2 | Owner: accept the limitation or ask PO for one clause in the spec |
| QA-S7-5 | non-blocking | QA-S6-6 stays open: the copier's `destNameProblem` checks only the last destination segment and lacks the superscript device names; the command stops them first. The slice 7 diff does not touch `paths.go` | compare `internal/adapters/gitcopy/internal/copier/paths.go` with `deleteprompts.go` | Close in slice 8 or record as accepted defense in depth |
| QA-S7-6 | observation | After an upgrade, an Esc or Ctrl+C **in the selection view** prints the ordinary cancel text; it does not say that the delete permission was stored (S-3 requires that text only for an interrupt right after the write). The FR-04 text shown before the code already says it stays granted until revoked. From code reading, not run | `select.go`: `endingCancel` prints `msgSelectCancelled` | Optional: reuse the S-3 text when `earlier` is set |
| QA-S7-7 | observation | `EarlierAccess` redacts the replaced **access** token only (plan section 3.3); the replaced refresh token is covered only by the generic token pattern of `text.Redact` | `delete.go` secrets list | Accept (the pattern catches the GitHub token shapes) |
| QA-S7-8 | nit | `TestDeleteCrashTextNeverNamesTheFolder`, first subtest: the condition `Contains(stdout+stderr, X) && Contains(stderr, X)` is true exactly when stderr contains X (the stdout half is redundant). It is correct, only less clear | read the test | Optional simplification |
| QA-S7-9 | non-blocking (process) | The `docs/qa` record for slice 6 listed a stray `standin-git.exe` from an earlier run (QA-S6-9). In this task none existed at any check; the orphan class of section 7 is a plausible cause of that kind of leftover but I could not prove it | section 2 and 7 | If one reappears, record its parent and start time before killing it |

## 12. Carry-forwards for slice 8

1. **Child tests AC-28 and AC-29** (real Ctrl+Break reaching a test-helper child; the copy in the real console): run on Windows with the real console events; section 5 covers only in-process cancellation at three points of the copy.
2. **Manual harness with the deletion log** (AC-34 and AC-35): record the real request (method, path, no body, one per second), the report with real copy paths, and the drive-root step if the owner prefers it manual.
3. **Live preparation** (AC-33): the exact operation list approved first (D-060 OQ-4, D-064 OQ-7); a machine-account fixture; **restore once with the printed lines** into an empty repository the owner creates and record it; the ownership check stays a recorded limitation (D-066).
4. **Safeguard-2 helper** (as planned for the live run).
5. D-11 amendment lines (ADR-0002, ADR-0005, ADR-0006 no-replace and reference-list text, test-strategy) by DEV; QA checks them.
6. Owner decisions: QA-S7-1 (orphan), QA-S7-4 (OS text), D-11 timing.
7. DEV adds the QA-S7-3 test; QA-S7-5 closed or accepted.
8. Linux and macOS: the folder, copier and report tests are compiled and vetted only (AC-36 waits for CI, #40).
9. `.repops-incomplete` folders and a git process may remain after a hard kill: README says so; keep it in the live checklist.

## 13. Acceptance criteria covered by this slice

| AC | Status |
|---|---|
| AC-01 (command, no flags, terminal, guard, no store read before the terminal check) | **Validated** (built binary: help, usage exit 2, non-terminal exit 1 with the two-line text; DEV tests) |
| AC-02, AC-03, AC-04, AC-05 (permission, upgrade before the listing, failures, S-3) | **Validated** (green twice, seven mutants killed, section 3) |
| AC-06, AC-07, AC-08 (dialogue, folder, 220 rule) through dispatch | **Validated** offline on Windows; drive-root case ran in DEV's suite (Q-5) |
| AC-09 (no git for `nocopy`; one `git --version` for `copy`) | **Validated** with the real copier counter |
| AC-10, AC-11, AC-12, AC-13 (preview, confirmation, input rules, cancels and signals; nothing sent after the listing, nothing created) | **Validated** in process (L-4 for real signals) |
| AC-14 (one DELETE per repository, 1 s spacing, no body) | **Partial**: dispatch with a fake clock; real adapter and real copier timing not end to end (QA-S7-2) |
| AC-15 (restore lines on the real copier's output, space and non-ASCII folder, explicit and plain, three shells) | **Validated** (section 6, independent run) |
| AC-16, AC-17 (failed copy never deleted; call site and tokens) | **Validated**; S1 test gap QA-S7-3 |
| AC-30 (partial: 1, 2, 4, 5, 6, 8), AC-27 (push during and after the copy) | **Validated** with the real copier; the rest is slice 8 |
| AC-31 (hostile text, tokens redacted in preview, progress and report; no folder in the crash text) | **Validated** |
| AC-32 (review list) | **Validated** (section 8) |
| AC-37 (incomplete suffix: refusal for `copy`, allowed for `nocopy`, copier part) | **Validated** |
