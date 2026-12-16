# QA Validation: UC-05 Slice 8 "Evidence Preparation" ([#14](https://github.com/LorenaMuralha23/repops/issues/14))

- **Role:** QA, independent validation of the uncommitted work on branch `feat/14-slice8-evidence-prep` (base `54cede0`, 30 changed or new files; working tree as found, nothing committed).
- **Date:** 2026-12-16. Windows 11 (10.0.26300), Go 1.27.4 (`GOTOOLCHAIN=local`), git 2.54.0.windows.1, no `go.mod` or `go.sum` change.
- **Inputs:** [plan](../architecture/plans/uc-05-implementation-plan.md) (slice 8 row, section 9.7, sections 11.1 to 11.4, D-11), [spec](../specs/uc-05-delete-repositories.md) (AC-13, AC-28, AC-29, AC-33 to AC-35, section 7, section 10), [slice 7 record](validation-uc-05-slice-7.md) section 12, D-064 to D-069, the UC-04 manual and live preparation documents as templates.
- **Boundaries kept:** no live GitHub, no personal repositories, no commit, no board or GitHub post, no production edit. Mutants ran on a copy of the tree outside the repository. This file is the only file written in the repository.
- **Knowledge status:** every result below is **Validated** only for what is stated; AC-33, AC-34 and AC-35 stay **not validated** (their procedures are prepared, none was run).

## 1. Verdict

**APPROVE** for slice 8 as an offline evidence-preparation slice, with 5 non-blocking findings (section 9), 6 owner decisions (section 10) and carry-forwards (section 11).

What this verdict covers: the D-069 (1) self-job (QA-S7-1) works and is harmless on Windows; the child tests (AC-28, AC-29, AC-13 real Ctrl+Break, AC-35 B3 closed pipe) pass repeatedly; the harness is unreachable from the shipped binary; the two procedure documents match the real binary where checkable; the safeguard-2 helper cannot reach the network without two gates and its command line is exactly one read-only `ls-remote`; the D-11 text matches the implementation; the copier and its tests are green.

What it does not cover: AC-33 (live), AC-34 and AC-35 (manual, in real terminals), AC-36 (CI, Linux and macOS), the self-job failure path (not inducible, section 3.5), and the harness run in a real console by a person (section 5.3).

## 2. Evidence summary

| Item | Result |
|---|---|
| Full suite `go test -count=1 ./...`, TEMP and TMP redirected to a short folder | green twice: run 1 `copier` 213.0 s, `cli` 197.3 s; run 2 `copier` 205.5 s, `cli` 192.2 s (both ran while I ran other CPU work, so the times are upper bounds) |
| After each suite | temporary folder holds only the output file; 0 `git`, stand-in or `qsleep` processes |
| `gofmt -l .` | no output |
| `go vet ./...` for windows, linux, darwin | clean (3 of 3) |
| Orphan stress, DEV's test `TestKillChildrenOnExitLeavesNoOrphanWhenTheParentIsKilled` | 7 runs x 200 kills = 1,400 kills, 1,400 parents joined the job, 0 stand-in git left |
| Control `TestWithoutKillChildrenOnExitARandomKillLeavesOrphans` | passed in every run (it fails if no orphan appears); 2 orphans within 20 kills seen in the logged runs |
| Orphan stress, my own program (section 3.2), 750 kills | no self-job 250 kills: **150** suspended orphans; self-job 250 kills: **0**; self-job inside an outer job 250 kills: **0** |
| Shipped binary joins a job (section 3.3) | `repops.exe` in a job 30 of 30 starts (two command shapes); baseline `git.exe` 0 of 30 |
| Child tests, 7 runs each (suite x2, `-count=5`, `-count=2 -v`) | `TestDeleteRealChildCtrlBreak` (without and with the job) pass, not skipped; `TestDeleteFlowChildCtrlBreak` 5 of 5 states pass; `TestDeleteRealChildKilledDuringTheCopy` (job false and true) pass; `TestDeleteFlowChildClosedStandardError`, `...Completes`, `TestDeleteRealChildCompletes` pass |
| Harness checks offline (section 5) | 15 tests and subtests of `TestDeleteHarness...` pass; my own runs of the built harness binary: 8 variable and refusal cases as documented |
| Mutants of my own (section 7) | 12 run, 11 killed, 1 survived (QA-S8-1) |
| Hidden characters in the 30 changed or new files | none: the only non-ASCII in the 14 new files is U+00A7 (the project's section sign, 27 occurrences); added lines of changed files hold only U+00A7 and one en dash on a pre-existing header; no ESC, no CR, no bidirectional or zero-width character |
| Personal paths and secrets in the changed files | none; the only account name is the machine account already named in the approved spec; no token-shaped string |

## 3. The self-job (D-069 (1), QA-S7-1)

### 3.1 Code review

`KillChildrenOnExit` (`internal/cli/procjob_windows.go`): creates a non-inheritable job, sets `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, assigns the current process, and never closes the handle. Every error path closes the job handle and returns the error; `cmd/repops/main.go` discards it (`_ = cli.KillChildrenOnExit()`). So it **fails open**: RepOps runs without the protection, which is the documented limitation. Off Windows it is an empty function. `TestMainStartsWithKillChildrenOnExit` reads the first statement of `main` through the AST.

### 3.2 Reproduction with my own program (not DEV's code)

A separate Go program (outside the repository) re-types the same job code, and a parent that starts a sleeping child suspended, assigns it to its own kill-on-close job and resumes it, in a tight loop, as the copier's `startTree` does. A controller kills the parent 0 to 60 ms into the loop, 250 times per mode, then counts the surviving sleepers after 3 s.

| Mode | Kills | Parents that joined | Orphans left |
|---|---|---|---|
| no self-job (control) | 250 | 0 | 150 |
| self-job | 250 | 250 | 0 |
| outer job (no breakaway, active-process limit), then self-job | 250 | 250 | 0 |

The control rate is higher than production's (10 in 260) because my loop widens the window between creation and assignment; the point is the contrast. In all runs the controller (the parent of the killed process) stayed alive.

### 3.3 The shipped binary

I built `./cmd/repops` (no tags) and started it 30 times per shape from a probe that polls `IsProcessInJob` on the child: `repops delete` (exits at once without a terminal) and `repops --version` (usage error): **30 of 30 in a job**, against **0 of 30** for `git.exe --version` started the same way. This is direct evidence that the shipped `main` really runs the call, not only the AST test.

### 3.4 Console behavior, terminal, parent shell, copier job

- Ctrl+Break: `TestDeleteRealChildCtrlBreak` sends a real `CTRL_BREAK_EVENT` (`GenerateConsoleCtrlEvent`) to a child in its own process group, once without and once with the self-job. Both pass in all 7 runs (not skipped): the job changes nothing about console events. A second Ctrl+Break after `stop()` ending the process with `0xC000013A` is the same as production (owner decision 6).
- The job holds only RepOps and its descendants. The Bash tool's shell, the PowerShell that ran the probe and my controller were never members and were never killed by 750 kills of the stress runs and 60 probe starts.
- Copier's own job: the copier assigns git to its per-process job inside the self-job (nested; Windows 8 and later). `TestKillChildrenOnExitNestsInsideAnOuterJob` (15 git checks inside an outer job plus the self-job, all succeed, parent exits 0, no stand-in left) and my `join,outer` mode (children assigned to nested jobs, 0 orphans) confirm it. `TestDeleteRealChildKilledDuringTheCopy` passes with the self-job true and false: with the job, a kill during a real clone leaves no `DELETE` for repository 2 or 3, the incomplete folder present and 0 git left.
- Normal exit: `TestKillChildrenOnExitIsHarmlessForANormalRun` passes.

### 3.5 What I could not do

- The assignment-failure path: I found no portable way to make `AssignProcessToJobObject` fail for a self-job on Windows 8 and later (nesting is always allowed). The fail-open behavior is established by reading the code only. It is best effort by design (owner decision 5).
- Windows 7 and older (no nested jobs) are not a target.
- Design constraint, not a defect: with the self-job, any process RepOps starts in the future (for example a browser opener) is also ended when RepOps ends. Today only the copier's git starts anything (`os/exec` is imported by the copier and the keychain's error handling only).

## 4. Child tests and AC coverage

| AC | Evidence | Status |
|---|---|---|
| AC-28 (real Ctrl+Break during a real clone) | `TestDeleteRealChildCtrlBreak` x7, both variants | **Validated** on Windows with a console (skips without one; I had one) |
| AC-29 (kill during a real clone) | `TestDeleteRealChildKilledDuringTheCopy` x7, both variants: no `DELETE` after the kill, `.repops-incomplete` present, 0 git left | **Validated** on Windows |
| AC-13 (real Ctrl+Break at the view, three prompts and after the accepted answer) | `TestDeleteFlowChildCtrlBreak` 5 states x7: cancel exit 4 before, exit 3 during the batch | **Validated** on Windows |
| AC-35 B3 attempt (closed standard error) | `TestDeleteFlowChildClosedStandardError` x7: exit 3, `Succeeded (1)`, `Not executed (not started) (2)`, only the first repository in the log, no crash text | **Validated** as an automated stand-in; the cmd pipeline step stays manual |
| AC-14 (one `DELETE`, no body, 1 s) | not in this slice; real adapter and real copier timing not end to end (QA-S7-2) | **Partial**; live observability limits in section 6.2 |
| AC-33, AC-34, AC-35 | procedures prepared, never run | **Not validated** |
| AC-36 | CI | **Not validated** (waits for CI, #40) |

## 5. The delete harness

### 5.1 Reachability from the shipped binary

- `go list -deps ./cmd/repops`: no `testing`, `testfakes`, `gitcopytest` or harness package. `go tool nm` on the built binary: no `DELETE_HARNESS`, `runDeleteHarness`, `isStandinGit`, `runProcjob`, `PROCJOB`, `SAFEGUARD2` or `testing.` symbol; a byte search finds none of the variable names in the binary. The harness, the stand-in git and the parent live only in `_test.go` files, gated in `TestMain` by environment variables that `selfCommand` strips from child environments (`REPOPS_DELETE_`, `REPOPS_PROCJOB_`).

### 5.2 Runs of the built harness (`go test -c`), offline, no terminal

| Setting | Observed |
|---|---|
| gate only, no log variable | `REPOPS_DELETE_HARNESS_LOG: set it to the path...`, exit 2 |
| log set, fake copy, no terminal | RepOps' own "needs an interactive terminal" text, summary `0 repository reads, 0 deletions; nothing left this computer`, `deletion log: <path>`, exit 1; no log file created |
| log set, `real`, no terminal | `[harness] throwaway repositories in <folder> (removed when the command ends)` first, then the refusal, summary `0 deletions`, `local git server: 0 requests, loopback only`, exit 1; the throwaway folder was gone afterwards |
| `COPY=bogus` | `use fake or real`, exit 2 |
| `DELAY=2m`, `-1s`, `5x` | `must be between 0s and 1m0s` (twice) and `not a duration`, exit 2 |
| relative log path | accepted (documented as a path; absolute is what the procedure uses) |

These match section 1 of the manual document word for word (variables, errors, summary lines, exit codes).

### 5.3 Deletion log semantics

From the code and the tests: a `DELETE` appends `<UTC time with milliseconds> DELETE <owner/name>` with `O_APPEND`, `Sync`s, and only then removes the repository in memory and answers 204; if the line cannot be written the call returns a not-sent network error and the repository stays. `TestDeleteHarnessRepositoryIsStatefulAndLogsEachDeletion` and `...NeverDeletesWithoutALogLine` pass; mutant M6 (ignore the write failure) is killed. The rehearsals `TestDeleteHarnessRehearsalOfStepsA` (A1 to A3, A7) and `...OfStepsBWithTheRealCopier` pass (real copier, local TLS git server, loopback). The harness itself was not driven in a real console: that is the owner's manual step, and no person-in-a-terminal result is claimed here. One edge: if the file write succeeds and `Sync` fails, a line exists for a deletion that was refused; this errs on the side of the log showing more, not less, and is acceptable.

### 5.4 The real adapter is not behind the harness

The harness uses a fake repository gateway (as the plan section 11.1 describes). The slice 7 carry-forward "record the real request (method, path, no body, one per second)" is therefore **not** satisfied by the harness; it stays with the offline stub tests of slices 1 and 2 and the live observations of section 6.2. The manual document says so in its limitations (finding QA-S8-3).

## 6. The procedure documents

### 6.1 `docs/qa/manual-uc-05-ac-34-ac-35.md`

Checked against the code and the built harness:

- Fixture and key counts: the sorted list is `del-1`, `del-2-medium`, `del-3-a-somewhat-longer-name`, `del-4`, `del-5-xy`, `del-6`, `del-fork`, `del-hostile-...`, `del-long-...`, `del-old-archived`. "Down six times" from `del-2-medium` lands on the hostile name; "Down four times" from the top lands on `del-5-xy`; in `real` mode "Down five times" from `del-3` lands on the long name. Correct.
- Texts quoted by the document exist verbatim in the code: the copy-choice and folder prompts, "type copy or nocopy", "Delete N repositories, after a local copy of each in:", "Repositories (N):", "Local copy:", "Forks:", `[its forks are also deleted]`, "No local copy will be made.", the confirmation prompt, "cancelled; no repository or folder was changed", "repops: stopping: no new repository will be started.", "incomplete copy folder", "Stopped: output failed", "Not executed (not started)", and the `[harness] ...` summary lines.
- Variables, error cases, exit codes and the throwaway-folder message: verified by my runs (section 5.2).
- Nothing in it claims AC-34 or AC-35 done: status line "Prepared, not run"; section 7 and 8 say the offline checks are not evidence for the ACs. No secret, personal path or personal repository name; the only owner is the fake `octo-user`. It warns not to run the real `repops delete` for these steps.
- Commands I could not run for lack of a person at a console and of a second window: A1 to A8 key sequences, the clipboard preparation, B3's `b3.cmd | (set /p L=)` pipeline syntax, B4 and B5 window and tab closing. They are **not verified** by me; the document itself marks B3 "not verified" as allowed when the syntax does not work.
- Minor: the A7 rehearsal test is named for four deletions while the manual step has two; no effect.

### 6.2 `docs/qa/live-prep-uc-05-ac-33.md`

- Status "Proposed, not approved, not run" in the first lines and again in section 3's first checkbox; nothing may run before the owner approves the exact list.
- Operation list (section 4, 12 rows): complete against the spec's Pre, D0 to D7 plus the fixtures, the optional restore and the revoke; writes per row and the totals (4 deletions by RepOps, 1 `repo`-only grant, 1 delete-permission grant, 2 revocations, fixture creations, optional restore of 1 creation, 2 pushes, 1 deletion by the owner) are consistent with each other. Read-only requests are listed as such.
- Personal repositories: never selected, never touched. The fixtures are machine-account repositories with `repops-e2e-del-` names; the abort rule (section 2 item 3) says: a preview that does not list exactly the expected full names is answered with a wrong count (exit 4) and the procedure stops; stop rule item 8 forbids retrying a step that deleted anything; the harness variables are never set in the live window; `curl.exe -q -s` sends no token. One step browses the personal account (read-only) to confirm that the fixture names do not exist there (owner decision 3).
- Restore step: the printed lines exist verbatim in `restore.go` (`git clone <quoted copy> NEW_FOLDER`, `push NEW_REMOTE_URL --all`, `--tags`); the user name in the URL steers the owner's own credential helper to the machine account; these writes are the owner's git, not RepOps.
- Observability (section 6): the document says the real `DELETE`'s method, path and bodilessness are **not observable** with the shipped binary and records "not observed live"; spacing is a lower bound from GitHub's security log. Honest and accurate.
- NFR-01 search (section 5.3): it reads plain files of the bare copies (config, refs, hooks) only; git's packed objects are compressed, so a token inside a blob is not searched. This is the spec's own method; a limitation to remember, not a defect (finding QA-S8-5).
- Reproduced details: "Connected to GitHub as `%s`." exists as written; `-q` first for curl is correct; the build commands match the repository layout.

### 6.3 Safeguard-2 helper (D-036, D-037)

- Gates: `TestGitSafeguard2` skips unless `REPOPS_GIT_SAFEGUARD2=1`, and with the gate but without `REPOPS_GIT_SAFEGUARD2_REPO=<owner>/<name>` it fails before any request (`strings.Cut`). It is in `_test.go` files, so the shipped binary cannot contain it (section 5.1). The default and CI runs skip it (seen in both suites).
- What it executes, exactly: `git ls-remote --heads --tags -- https://github.com/<owner>/<name>.git` through the production isolation (allowlisted environment, `credential.helper` empty, `GIT_TERMINAL_PROMPT=0`, config passed through `GIT_CONFIG_*` variables, the token only in the one config value). The skip message prints this line for the owner's approval. It prints only the classifier class and the git version.
- Token: `gho_` plus 36 characters from `crypto/rand` (62-symbol alphabet), generated in memory, never read from anywhere, never written; `RunSafeguard2` also redacts it. Mutants on the prefix, the length, a dropped `--` and an extra argument are all killed (M9a to M9d).
- Not run by me (needs the owner's approval of the command line, D-037, and github.com). Offline stand-in tests (`TestSafeguard2...`) pass.
- Observation: the gate accepts any `<owner>/<name>`; "machine account only" is a rule in the text, not enforced by the code (finding QA-S8-4).

## 7. Mutants of my own (on a copy of the tree)

| # | Mutant | Result |
|---|---|---|
| M1 | self-job without `KILL_ON_JOB_CLOSE` | killed (`TestKillChildrenOnExitLeavesNoOrphan...`) |
| M2 | another statement before the call in `main` | killed (`TestMainStartsWithKillChildrenOnExit`) |
| M3 | call removed from `main` | killed (same test) |
| M4 | job handle closed by a `defer` (the process would end itself) | killed (two tests) |
| M5 | `destNameProblem` checks only the last segment | killed (`TestReservedNameTableOfTheCommand`, `TestWindowsDestinationChecksEverySegment`) |
| M6 | superscript table emptied | killed (`TestWindowsDestinationChecksEverySegment`) |
| M7 | superscript three removed from the table | **survived** (QA-S8-1) |
| M8 | harness ignores a failed log write | killed (`...NeverDeletesWithoutALogLine`) |
| M9a to M9d | token prefix, token length, `--` dropped, extra argument | killed (4 of 4) |

Count: 12 run, 11 killed, 1 survived.

## 8. D-11 and documentation text

- ADR-0002 (amendments for `core/deletion`, `gitcopy` sub-packages, `RepositoryGateway` delete methods, `GitCheck`, and the D-069 (1) line), ADR-0005 (allowlist row and amendment), ADR-0006 (items 1 to 8 amendments and the D-069 (1) bullet): checked against the code and my runs; the statements match the implemented behavior (pre-checks before `CheckGit`, empty folder clone, stall settings, strict lists, no-replace rename, interrupted rule, `CREATE_SUSPENDED` plus per-process job, nested self-job, best effort). Status labels (Implemented, awaiting QA validation for D-069 (1); QA-validated on Windows for the earlier ones) are accurate; the test-strategy QA-A15 is already in place. README and spec section 10 carry the same labeled limitation.
- "10 of 260 random kills" is quoted correctly from the slice 7 record.
- One inaccuracy of wording (QA-S8-2): README, spec section 10 [S-11] and the comment of `procjob_other.go` say that on Linux a SIGKILL of RepOps leaves its git children, while ADR-0006 item 8 and the code (`Pdeathsig: SIGKILL` in `sysattr_linux.go`) end the direct git child; only its helper processes (`git-remote-https`) in the group can remain. I cannot run Linux here (D-025), so I report the wording, not a measurement.
- `copier.destNameProblem` now checks every segment after the volume and the superscript COM and LPT names (closes QA-S6-6 and QA-S7-5 in the adapter): tests killed the segment and table mutants, with the exception of M7.
- QA-S7-3 (redaction of the earlier token in the dialogue refusals, mutant S1): `TestDeleteDialogueRefusalsRedactTheEarlierToken` covers the token and its two base64 forms in both refusal paths; passes.

## 9. Findings

| ID | Severity | Blocking | Finding | Reproduction | Suggested action |
|---|---|---|---|---|---|
| QA-S8-1 | low | no | Test gap: the copier's superscript reserved-name test iterates the production variable `superscriptDigits`, so dropping one of the three entries (mutant M7) goes unnoticed. The `cli` test lists the three code points independently; the copier's does not. | In a copy of the tree, remove the third element of `superscriptDigits` in `paths.go`; `go test ./internal/adapters/gitcopy/internal/copier -run 'Dest\|Reserved\|Path\|Segment'` passes | List the three code points (U+00B9, U+00B2, U+00B3) in the test, built with `rune`, and loop over them |
| QA-S8-2 | low | no | Wording: README, spec section 10 [S-11] and `procjob_other.go` say a SIGKILL of RepOps on Linux leaves git, but `Pdeathsig` ends the direct child on Linux (ADR-0006 item 8) | read `sysattr_linux.go` and the three texts | Say "on macOS, and on Linux the helper processes of git" or confirm on Linux in CI (#40) |
| QA-S8-3 | low | no | The harness has no real HTTP adapter, so the slice 7 carry-forward "record the real request" is not met by AC-34 or AC-35 evidence | read plan 11.1 and `deleteharness_test.go` | Keep as is (matches the plan); the evidence stays offline stub tests plus the live observation limits |
| QA-S8-4 | low | no | The safeguard-2 gate does not check that the repository belongs to the machine account | read `TestGitSafeguard2` | The owner checks the exact `<owner>/<name>` when approving the command line; optional: DEV rejects an owner other than the approved one |
| QA-S8-5 | info | no | The NFR-01 search of the live document reads plain files only; compressed git objects are not searched | read live-prep section 5.3 | Accept (spec's method) or add a `git grep`-style check on a clone in the live procedure |

No blocking finding.

## 10. Owner decisions to mark

1. **`KillChildrenOnExit` lives in `internal/cli`, not in `cmd/repops`** (deviation from the plan section 2 file list). Reasonable: `main` cannot be run in a test and `internal/cli` already holds the OS-specific process helpers; the AST test pins the call. Recommend accept.
2. **`QuietBeforePack` instead of the plan's throttle** for `REPOPS_DELETE_HARNESS_DELAY`. Observed result matches the documented behavior (each clone waits). Recommend accept.
3. **AC-33 operation list**: the optional restore step (owner-side writes: 1 creation, 2 pushes, 1 deletion), the `v0.1` tag fixture (and a possible release), and the read-only check of the personal account for name clashes. Decide include or not, and whether the personal-account check is allowed. Recommend: include the restore, make the tag without a release, and replace the personal-account check by choosing names that are unlikely to exist (or accept it as a read-only look).
4. **Safeguard-2 exact command line** (separate approval, D-037): `git ls-remote --heads --tags -- https://github.com/<owner>/<name>.git` with a fresh `gho_` plus 36 random characters; owner and name of a machine-account fixture to be named in the approval.
5. **Self-job is best effort** (fails open, window remains when it cannot be set up). Recommend accept as documented.
6. **A second Ctrl+Break after `stop()` ends the process with `0xC000013A`**, as in production. Recommend accept.
7. **AC-14 live observability** (method, path and no body not observable with the shipped binary; spacing only from the security log): accept as recorded in the live document.

## 11. Carry-forwards

1. Owner runs AC-34 and AC-35 (the manual document), per terminal; evidence on #14.
2. Owner approves the AC-33 list; QA confirms the pre-run checklist (live-prep section 3) before the run; live run on the machine account only.
3. AC-36 on Linux and macOS in CI (#40); QA-S8-2 can be settled there.
4. Close QA-S8-1 and QA-S8-2 when convenient (non-blocking); mark the D-069 (1) "awaiting QA validation" labels in README, spec section 10 and ADR-0002/0006 as **Validated** after the owner accepts this record.
5. A future feature that starts a long-lived process (a browser opener, for example) must consider the self-job, which ends it with RepOps.
6. Safeguard-2 stays unrun until D-037 approval.
7. Windows Terminal tab close (B5, Q-Z2) is owner-run only.

## 12. Limitations of this validation

- I had one console and no second person-driven window: nothing of AC-34 or AC-35 was run as a person at a terminal, and the clipboard, paste and Ctrl+Z steps were not exercised.
- The self-job failure path and Windows versions before 8 were not tested.
- The orphan stress measures a stand-in git and a sleeper child, with the real copier start path in DEV's test and my re-typed start path in mine; it is statistical (0 of 1,400 plus 0 of 500 with the job), not a proof.
- Suite times include contention from my other processes.
- My scratch folders and programs outside the repository (`C:\qt1`, `C:\qt2`, `C:\qt3`, `C:\qs`, `C:\qh`, `C:\qm`) hold only test output, a build of the shipped binary, my stress and probe programs, the built harness and the mutant copy; I could not remove them (the removal of `C:\qm` was blocked by the environment's safety check), so the owner may delete them.
- No Linux, macOS or live GitHub evidence of any kind.
