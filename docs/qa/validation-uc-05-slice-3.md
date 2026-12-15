# QA Validation: UC-05 Slice 3 (UC-06 changes of D-064)

> **Status:** Validated by QA, 2026-12-15. **Verdict: APPROVE** (no blocking finding; six non-blocking findings and one wording opinion).
> **Scope:** uncommitted work on branch `feat/14-slice3-uc06`: `internal/cli/restore.go`, `report.go`, `restore_test.go`, `report_test.go`, `restoreshell_test.go`, `restoreshell_windows_test.go`, new `restoregit_test.go`. Base commit `4a49001`.
> **Checked against:** [UC-05 plan](../architecture/plans/uc-05-implementation-plan.md) §7, §10 slice 3, D-9, QA-P5-4; [UC-06 spec](../specs/uc-06-execution-safety-and-report.md) §4.12 item 4 and §6 (amended by D-064); [BR-08](../product/business-rules.md) (amended); [UC-05 spec](../specs/uc-05-delete-repositories.md) AC-15, D-066 limitation; earlier QA records [UC-06 slice 5](validation-uc-06-slice-5.md), [slice 6](validation-uc-06-slice-6.md), [UC-05 slice 2](validation-uc-05-slice-2.md), [step zero](validation-uc-05-step0.md).
> **Method:** I changed no file outside `docs/qa/`. All experiments ran in scratch copies of the working tree (outside the repository) and on throwaway local bare repositories. No GitHub call, nothing live, no commit, no board change.

Labels: statements below are **Validated** where QA ran them and gives the evidence; **Open question** or **Suggestion** otherwise.

## 1. Environment

git 2.54.0.windows.1; Go 1.27.4 windows/amd64; PowerShell 7.7.1 (`pwsh`); Windows PowerShell 5.1.26100; `cmd.exe`; Git's `sh` (MSYS). No WSL, so **no Linux or macOS run** (limitation, finding QA-W3-2).

## 2. Evidence summary

| Area | Result |
|---|---|
| `git --git-dir=<copy>` as one token in every shell form (my own battery, section 3) | 192 shell runs, 0 mismatches, 0 canary executions, 0 stderr |
| Real git under `safe.bareRepository=explicit` (section 4) | `-C` fails with git's "cannot use bare repository" message; `--git-dir` pushes all branches and all tags (lightweight and annotated) |
| Wording of the two next steps (section 5) | Exact match with UC-06 §6; only in the right reports; old wording gone |
| Golden comparison of all outcome classes, HEAD against working tree (section 6) | Only the restore lines and the two next-step lines differ; 21,192 lines compared |
| Mutants (section 8) | 22 mutants on production code and 3 on the test environment; 24 killed, 1 survived (pre-existing gap, QA-W3-3); plus one extra test-side mutant that survived (QA-W3-1) |
| `go vet` windows, linux, darwin; `gofmt -l`; `go test -count=1 ./...` | clean; all packages `ok`; `internal/cli` 73.96 s and 72.19 s on two runs |
| `go.mod`, `go.sum` | unchanged |

## 3. The `--git-dir=<path>` token in real shells (QA's own battery)

I wrote a separate test (not DEV's lists) in a scratch copy. For each path it builds the three lines with the product code (`restoreCommands` over `quotePath` and `quoteGitDir`, with the product cleaning function `text.Sanitize(text.Redact(...))`), runs them in a fresh empty working folder, with a native `git.exe` that prints every argument it receives in base64, and compares the three invocations argument by argument: `clone <path> NEW_FOLDER`, `--git-dir=<path> push NEW_REMOTE_URL --all`, `--git-dir=<path> push NEW_REMOTE_URL --tags`. Where the product gives the placeholder, the expected argument is `--git-dir=COPY_PATH`. Pass criteria per run: exit 0, empty stderr, empty working folder (a canary such as `New-Item CANARY3`, `type nul > CANARY2` or `touch CANARY3` would create a file), and every output line is helper output.

Runs: pwsh 59 paths (12 placeholder, 36 double-quoted, 11 PowerShell single-quoted), Windows PowerShell 5.1 the same 59, cmd 36 (double-quoted form only, `/d /v:off`), Git's `sh` 38 POSIX paths (33 quoted, 5 placeholder). The shell scripts are files (UTF-8 with a byte order mark and CRLF for PowerShell), as QA-V95 requires.

Path classes covered (control and format characters are written as escapes here and in the code):

- spaces (also leading and trailing, two in a row), a tab, a newline, a carriage return, `\u0000` (NUL);
- `'`, `''`, `"`, backtick, `$x`, `$(...)`, `%x%`, `100%`, `!x!`, `^`, `&`, `;`, `|`, `(`, `)`, `,`, `=`, `@`, `#`, `{}`, `[]`, `~`, `:` in a name, `..` and `.` segments, forward slashes;
- injection payloads inside a path in each quote context: `'; New-Item CANARY4; '`, `$'`, `%'`, `& type nul > CANARY2 &`, and the same with `\u2018`, `\u2019`, `\u201b`, `\u201c`, `\u201d`, `\u201e`, plus `\u201f` and `\u2018` alone;
- `\u202e` (bidi override), `\u200b` (zero width), `\ufeff`, `\u2066`;
- a trailing backslash, two trailing backslashes, UNC `\\srv\sh\unc path`, `\\srv\sh\unc$x`, `\\srv\sh\`, `\\srv\sh`, `\\srv\sh\a\\b`;
- a path of about 290 characters (Windows) and about 330 (POSIX);
- non-ASCII (`\u00e9`, `\u4e2d`, `\U0001f600`, `\u2026`);
- a leading dash in a name (`-rf`), a path containing `=` (`a=b`), a path containing `--git-dir=` (`C:\b\--git-dir=C:\evil`, `/b/--git-dir=/evil`), and a first segment starting with `--` (`C:\--x`, `/--x`).

Result: every argument equals `--git-dir=<exact path>` byte for byte, or `--git-dir=COPY_PATH` where the product refuses the path (double quote on Windows, trailing backslash, any path that redaction or sanitizing changes: tab, newline, CR, NUL, bidi, zero width, byte order mark). No canary file appeared, in any shell. The quote kind is decided on the path alone (the unit test and `commandLines` both assert that the path and the `--git-dir` token get the same kind, and my run shows the same classes as DEV's).

Negative controls for my battery (so that it is not vacuous): forcing the double-quoted form for gitDir on a `$` path fails 36 PowerShell paths (`$x` expanded); removing the `'` doubling for the POSIX token fails `/b/sq'x` with the argument split visible in the output.

Not covered, and stated: Git Bash used for the Windows forms (QA-V96, recorded earlier); cmd with delayed expansion on (QA-V101, test exists); an interactive `!` history expansion; real Linux or macOS `sh`; `git.cmd` shims.

## 4. Real git under `safe.bareRepository=explicit`

Throwaway local bare repositories only, in a scratch folder; the setting set the way DEV sets it: `GIT_CONFIG_COUNT=1`, `GIT_CONFIG_KEY_0=safe.bareRepository`, `GIT_CONFIG_VALUE_0=explicit`, `GIT_CONFIG_NOSYSTEM=1`, global config disabled.

| Step | Observed |
|---|---|
| `git config --get safe.bareRepository` | `explicit` (the setting reaches git) |
| `git -C <copy with a space> push <remote> --all` | `fatal: cannot use bare repository '<copy>' (safe.bareRepository is 'explicit')`, exit 128 |
| `git '--git-dir=<copy>' push <remote> --all` and `--tags`, run from a script by Git's `sh` | exit 0; remote holds `refs/heads/feature/x`, `refs/heads/main`, `refs/tags/v0`, `refs/tags/v1` (the last is annotated) |
| `git clone <copy> <folder>` (restore line, unchanged) | works under the setting |
| Same `git -C` against `pwsh`, Windows PowerShell and `cmd` with the variables in the environment | `pwsh` and PowerShell 5.1: the same fatal message; all three shells report `explicit` from `git config --get` |

DEV's tests (run unchanged in the repository): `TestRepublishControlUnderExplicit` PASS (the `-C` control fails with the message, the failed control pushed nothing, then both `--git-dir` lines push every branch and tag), `TestRepublishInPowerShellUnderExplicit` PASS for pwsh and powershell with six folder names each (space, `'`, `$`, `%`, backtick, non-ASCII), `TestRepublishInCmdUnderExplicit` PASS for three, `TestRepublishInShUnderExplicit` SKIP (see QA-W3-2).

**The claim that the setting reaches git and the tests fail otherwise:** partly validated. Mutants T1 (key typo), T2 (setting not appended) and T3 (value `implicit`) in `gitEnv` all fail `TestRepublishControlUnderExplicit` and `TestRepublishInPowerShellUnderExplicit`, because `requireExplicit` asks git directly and the control must fail. But `requireExplicit` and the control run **in the test process**, not inside the shell. Replacing `cmd.Env = gitEnv(true)` by `gitEnv(false)` in the PowerShell and cmd tests (mutant T4) still passes both, because `--git-dir` works with or without the setting. So the tests do not prove that the shell passed the setting on to its git. In practice it does (my check above shows all three shells see it), so this is a test-strength gap, not a defect (QA-W3-1).

**D-066 and the ownership check.** The restore line `git clone <copy> <folder>` is byte for byte unchanged (diff of `restoreCommands`: only elements 1 and 2 changed). With `GIT_TEST_ASSUME_DIFFERENT_OWNER=1`, `git clone <copy> <folder>` is refused with git's `safe.directory` advice, as step zero recorded (QA-Z5-3), and the `--git-dir` push is refused only by the remote side in my local setup (the switch reaches both ends), not on the copy side. The limitation is therefore not new and not widened by this slice; it stays as D-066 words it. Validated, with the limit that the other-owner case is simulated, not a real foreign owner.

## 5. The two next-step wordings

| Reason | Text in `report.go` | Spec UC-06 §6 |
|---|---|---|
| local copy failed | `fix the cause in the detail; remove an incomplete folder yourself (RepOps never reuses or deletes it), checking its content before removing it; run again.` | identical (the spec's "(amended by D-064)" is an annotation, not report text) |
| change not applied | `check on GitHub before running again: the change may still be applied later; for a deletion, keep the local copy until you have verified the deletion on GitHub.` | identical |

`TestReportAmendedNextSteps` pins both strings; mutants R19, R20 are killed. In my golden dump (section 6) the deletion sentence appears in 27 blocks, all of them reports with the reason "change not applied", and the "checking its content" sentence in 27 blocks, all with "local copy failed"; no other reason carries either sentence. A search of all Go sources finds no remaining occurrence of the old text outside the amended strings, and no `git -C` outside the negative assertion in `report_test.go`.

## 6. Golden outputs, all outcome classes

A scratch test renders `renderReportFor` for every combination of: both goos (linux, windows), the five outcomes (succeeded, skipped, failed, not executed, unknown), 22 reasons (empty, every `exec.Reason`, a skip text, an unrecognized text), and 3 to 4 copy paths per goos (none, a path with a space, a relative path, one with `'` or `$`, one with `"`, a UNC path), plus one report per goos with every combination at once. I ran it on `HEAD` (exported with `git archive`) and on a clean copy of the working tree and diffed (21,192 lines each; 992 report blocks). The only differing lines, by count:

- 330 + 330 lines: `git -C COPY_PATH push ...` became `git --git-dir=COPY_PATH push ...` (placeholder case);
- 111 + 111 (POSIX) and 111 + 111 (Windows double-quoted) and 110 + 110 + 110 + 110 (PowerShell single and POSIX with `'`): `-C <path>` became `<quoted --git-dir=path>`, same quote kind as before;
- 29 lines each for the two amended next steps.

Nothing else moved: success, skipped, not executed, unknown, batch-stop and credential lines, totals, layout, the notes "These commands are for PowerShell only", "...for PowerShell or cmd", the `COPY_PATH` explanation. (An earlier dump taken while one of my mutants was in the scratch copy was discarded; the numbers above are from a fresh copy taken after the mutation runs.)

## 7. DEV's open questions

1. **Placeholder note (quote the whole argument).** The note says "Put the path between quotes for your shell." I tested the substitution a user would make in every shell with a native argument printer: `--git-dir="C:\my b\x"`, `--git-dir='C:\my b\x'` and `"--git-dir=C:\my b\x"` all reach git as the single argument `--git-dir=C:\my b\x` in pwsh, Windows PowerShell 5.1 and cmd (the single-quoted form also with `$` and `'` in the path in PowerShell); `'--git-dir=/a b/x'` in sh. Only the unquoted path with a space splits, which is what the note warns about. **Judgement:** keep the note as it is; both ways of quoting work, and "the path between quotes" is the shorter instruction. Optional, not requested: none.
2. **POSIX real-git test skipped on Windows.** Judged in QA-W3-2: the skip text starts with "not verified", so it is not a silent pass; but it shows only with `go test -v`.
3. **DEV's equivalent mutant M7.** I did not receive M7's text (it is not in the repository, the task or the plan), so I cannot judge that mutant itself. What I can judge: the mutants that move only where the `--git-dir=` prefix sits relative to the quote (R1 POSIX, R2 Windows double, R3 PowerShell single, for example `--git-dir='path'` instead of `'--git-dir=path'`) survive every real-shell and real-git test, so they are behavior-equivalent in all shells tested, and they are correctly killed by the exact-string tests (`TestQuoteGitDir`, `TestRestoreLines`, `TestReportRestoreText`). I accept "equivalent in behavior, pinned by the documented form (plan §7 item 1)". DEV should send me M7 if it is of another kind.
4. **QA-W2-6 wording (opinion for the owner, suggestion only).** The amended text "check on GitHub before running again: the change may still be applied later; for a deletion, keep the local copy until you have verified the deletion on GitHub" fixes the unsafe case (a deletion still in progress at GitHub: the user keeps the copy). It does not cover QA-W2-6 (b): a 200 by the confirmed identifier can be stale after a real deletion, so the reason "change not applied" can be wrong and the repository may already be gone. The reason text itself belongs to the closed catalogue and I would not touch it. If the owner wants the next step to stop implying that the repository still exists, one small change would do it: "check on GitHub before running again: the repository may be deleted later or may already be deleted; for a deletion, keep the local copy until you have verified the deletion on GitHub." I recommend approving the current wording as it stands (it is safe and matches the spec the owner approved in D-064) and treating the longer wording as optional, to be decided before the first live deletion together with the QA-W2-6 acceptance.

## 8. Mutants

Run on a scratch copy; each mutant ran the report and quote unit tests first and, when they passed, the shell and real-git tests.

| # | Mutant | Result |
|---|---|---|
| R1 | POSIX: prefix written outside the single quotes | killed by `TestQuoteGitDir`, `TestRestoreLines`; **survives the real-shell tests** (equivalent in behavior, section 7.3) |
| R2 | Windows double: prefix outside the double quotes | killed (`TestQuoteGitDir`, `TestReportRestoreText`); survives shells (equivalent) |
| R3 | PowerShell single: prefix before the opening quote | killed (`TestQuoteGitDir`); survives shells (equivalent) |
| R4 | first placeholder drops the prefix | killed (`TestQuoteGitDir`) |
| R5 | Windows `"` and trailing-backslash placeholder drops the prefix | killed (`TestQuoteGitDir`) |
| R6 | `--tags` line keeps `-C` | killed |
| R7 | `--all` line keeps `-C` | killed |
| R8 | token built from the first path, not the chosen one | killed (`TestRestoreLines`) |
| R9 | prefix `--git-dir ` without `=` | killed |
| R10 | initial placeholder without prefix | killed |
| R11 | `quoteGitDir` ignores the cleaned path | killed (`TestQuoteGitDir` last case) |
| R12 | absolute check on prefix plus path (the QA-P5-4 error) | killed |
| R13 | `'` not doubled when a prefix is set (PowerShell) | killed by `TestQuoteGitDir` and by `TestRestoreCommandsInPowerShell` alone |
| R14 | `'` not escaped when a prefix is set (POSIX) | killed by `TestQuoteGitDir` and by `TestRestoreCommandsInPOSIXShell` alone |
| R15 | `break` removed in `restoreLines` | killed (`TestRestoreLines`, `TestReportLayout`) |
| R16 | smart double quotes not routed to PowerShell single quotes for gitDir | killed by `TestQuoteGitDir` and by `TestRestoreCommandsInPowerShell` alone |
| R17 | `$` not routed to PowerShell single quotes for gitDir | killed by `TestQuoteGitDir`, `TestRestoreCommandsInPowerShell` and `TestRepublishInPowerShellUnderExplicit` |
| R18 | `\u2019` removed from the PowerShell single-quote set | killed (`TestQuotePath`, `TestQuoteGitDir`) |
| R19 | next step "local copy failed" loses "checking its content" | killed |
| R20 | next step "change not applied" loses the deletion sentence | killed |
| R21 | another next step ("verify on GitHub") gets extra text | killed (`TestReportLayout`) |
| R22 | next step "network error" altered | **survived**: no test pins that line (QA-W3-3, pre-existing) |
| T1, T2, T3 | `gitEnv`: key typo, setting not appended, value `implicit` | killed (control test and PowerShell test) |
| T4 | PowerShell and cmd tests run with `gitEnv(false)` | **survived** (QA-W3-1) |

R13, R14, R16 and R17 matter: the real-shell tests, not only the string tests, would catch an injection or a wrong argument in the new token.

## 9. Findings

| ID | Severity | Finding | Requested action |
|---|---|---|---|
| QA-W3-1 | non-blocking | The real-git shell tests do not prove that the shell passed `safe.bareRepository=explicit` to its git (mutant T4 survives). `requireExplicit` and the `-C` control run in the test process. The setting does propagate (I checked pwsh, PowerShell 5.1, cmd), so the new form is validated, but the slice 3 claim "the shell runs under the setting" is not enforced by the test | In the PowerShell, cmd and sh tests, add one line in the same shell before the push lines that must fail under the setting (the `git -C <copy> push <remote> --all` control, run through the shell) or that prints `git config --get safe.bareRepository`; assert it. Optional for this slice, recommended before slice 8 |
| QA-W3-2 | non-blocking (limitation) | `TestRepublishInShUnderExplicit` is skipped on Windows ("not verified: ..."); no run on Linux or macOS exists. The skip is explicit, not a pass, but `go test` without `-v` does not show it. My own run through Git's `sh` with an MSYS-style path (`/c/...`, a folder with a space) did push all branches and tags, and a folder with `'` failed in the MSYS layer before git (an MSYS argument conversion quirk, not RepOps). So the POSIX form is validated in real git only through Git's `sh` on Windows, not on a real POSIX system | Keep the skip. Slice 8 (CI): run this test on Linux and macOS runners and fail the job if it skips there. Record "not verified on a POSIX system" until then |
| QA-W3-3 | non-blocking (pre-existing) | Most next-step lines of the UC-06 §6 catalogue are not pinned by any test (mutant R22 on "network error" survives). My before and after dump shows nothing else changed in this slice, so this is not a regression | Optional: one table test of the whole §6 catalogue (reason, line) in `report_test.go` |
| QA-W3-4 | non-blocking (observation) | `quoteGitDir` and `quotePath` rely on the `clean` argument to refuse control and format characters; fed an uncleaned newline, the quoter alone writes it inside the quotes (`"--git-dir=C:\b\new<LF>line"`). Production always passes the sanitized text (`renderReportFor`), and my battery shows tab, newline, NUL and bidi give the placeholder. Same design as before the slice | None; keep `clean` mandatory at every future call site (slice 6 preview, slice 7 wiring) |
| QA-W3-5 | non-blocking (test hygiene) | `restoregit_test.go` builds fixtures with `os.MkdirTemp` and `RemoveAll` on cleanup. I found no leftover folders after two full runs, so cleanup works today on Windows; a read-only object file would leave one behind silently | None required; note for the CI slice |
| QA-W3-6 | non-blocking (cost) | The slice adds about 15 s (PowerShell, two shells times six names, one process each) and 3 s (cmd) to `internal/cli`, now 72 to 74 s per run (two runs, both green, no flaky failure in 2 full runs and 6 targeted runs) | Watch the CI budget in slice 8; no change now |

No blocking finding.

## 10. Carry-forward for slices 4 to 8

1. **Slice 6 (preview):** the preview's BR-08 item 3 (plan §3.8) must say `git --git-dir=<copy path> push <new remote> --all`, then the same with `--tags`, matching BR-08 as amended; the constants `warnCopy[...]` must not contain `git -C`. The preview text is not the report text; compare both against BR-08 word by word.
2. **Slice 7 (wiring and AC-15 live-shaped run):** the copy path that reaches `restoreLines` must be the absolute, verified path (`Entry.CopyPath`). A relative path gives the placeholder by design. AC-15 must run the two re-publish lines against the real copier's output, with and without `safe.bareRepository=explicit`, and in `copy` mode with a destination folder containing a space and a non-ASCII name. Keep `clean` mandatory (QA-W3-4).
3. **Slice 7 and the live run:** at the live deletion of a machine-account fixture, restore once with the printed lines into a repository the owner creates empty, and record it. The ownership check stays a recorded limitation (D-066).
4. **Slice 8 (CI):** Linux and macOS runners for the POSIX shell and real-git tests, failing on skip there (QA-W3-2); keep the `internal/cli` timeout above 120 s; decide whether the real-shell tests need `pwsh` on the runners (they skip as "not verified" when a shell is absent, which a CI job should treat as a failure for the shells it promises).
5. **QA-W3-1** before the CI slice, so that the in-shell setting is enforced.
6. **Owner decisions still open:** the QA-W2-6 wording of "change not applied" (section 7.4), before the first live deletion.
7. **Unchanged earlier carry-forward** (slice 2): slices 4 and 5 re-run the AC-18 and AC-19 rows with a copy kind, and test that a repository changed between the copy and the final read gets no DELETE.

## 11. Limitations of this validation

- No Linux or macOS run; the POSIX form is validated in Git's `sh` on Windows only.
- Git Bash for the Windows forms, interactive history expansion, cmd with delayed expansion, and `git.cmd` shims are not covered (known, QA-V96 and QA-V101).
- A path with NUL or a newline can never be on a command line; those cases are validated as "placeholder only".
- The foreign-owner case is simulated with `GIT_TEST_ASSUME_DIFFERENT_OWNER`; no real foreign-owner folder was used.
- DEV's mutant M7 was not available to me.
- One scratch dump taken while a mutant was active was discarded and redone on a clean copy.
- Scratch tests and mutant scripts are not committed; they live outside the repository. The command lines and results above are the record.
