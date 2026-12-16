# QA Validation: UC-05 Slice 5 (Copy, verification, reference check)

> **Verdict: APPROVE** (no blocking finding; ten non-blocking findings, QA-S5-1 to QA-S5-10; four deviations and questions need only an acknowledgement, one is an optional owner choice, section 9).
> **Scope:** uncommitted work on branch `feat/14-slice5-copy-verification`, base commit `87ca356`: `internal/adapters/gitcopy/internal/copier/` (`copy.go`, `refs.go`, `rename_{windows,linux,darwin,other}.go`, changes to `classify.go`, `paths.go`, `run.go`, `copier.go`, the new and changed tests), `internal/adapters/gitcopy/gitcopytest/server.go` and its test, two stderr fixtures under `testdata/stderr`. The `docs/decisions.md` D-067 row is the orchestrator's and was not reviewed.
> **Checked against:** [UC-05 plan](../architecture/plans/uc-05-implementation-plan.md) section 10.1 (slice 5 row), 5.5 (Copy, steps 4 to 7, QA-P5-1), 5.6, 5.7, 5.8, 9.8 (QA-P5-2); [UC-05 spec](../specs/uc-05-delete-repositories.md) AC-22, AC-24, AC-25, AC-26 (partial), AC-27, AC-37 (copier part), BR-10; [ADR-0006](../architecture/adr/0006-local-copy-system-git.md); D-065, D-066; [step zero validation](validation-uc-05-step0.md); [slice 4 validation](validation-uc-05-slice-4.md) section 13 (carry-forwards).
> **Method:** I changed no file outside `docs/qa/` (checked with `git status` at the end: the same modified and untracked files as at the start, plus this record). Every experiment ran in a scratch copy of the working tree (`C:\rq\work`, outside the repository) or on the unmodified tree with `TEMP` redirected to a short folder, on loopback servers and throwaway local repositories. No GitHub call, no commit, no board change. Hostile strings in my tests are built from code points; this record is plain ASCII (scanned, section 11).

Labels: statements are **Validated** where QA ran them and gives the evidence; **Hypothesis**, **Suggestion** or **Open question** otherwise.

## 1. Environment

git 2.54.0.windows.1; Go 1.27.4 windows/amd64; Windows 11 Home (pt-BR locale: OS error texts are Portuguese). No WSL, no Docker: **no Linux or macOS run** (L-1). Symbolic links cannot be created on this machine (no privilege): every symlink case skipped (L-2). Junctions work.

## 2. Evidence summary

| Area | Result |
|---|---|
| `go vet ./...` with `GOOS` windows, linux, darwin; `gofmt -l .` | clean (linux and darwin are compile and vet only) |
| `go.mod`, `go.sum` | unchanged |
| `go test -count=1 ./...` on the unmodified tree, `TEMP`/`TMP` redirected to `C:\rq\t1`, `t2`, `t3` | **3 of 3 green.** After each run: **0 entries** in the redirected folder (no `repops-git-*`, no `repops-test-tmp-*`), **0 git processes**. Copier package 270.0 s, 260.9 s, 262.4 s (slice 4: 67 to 77 s, QA-S5-9); `internal/cli` 82 s; `gitcopytest` 21 to 23 s |
| Hidden Unicode, personal paths, secrets in the 25 changed files (excluding `docs/decisions.md`) | none (section 11) |
| My own tests (scratch copy, `qa5_test.go`): verification mutations, after-copy changes, cancel at every point, external kill, parser oracle, cap boundary, stand-in odd shapes, hostile local config, last-moment targets, temp race | all pass after two corrections of my own tests (section 4, 5, 6, 7) |
| Mutants of my own on the key logic | **30 designed; 26 killed by DEV's suite, 3 survived DEV's suite as test gaps or a redundant layer (M11, M23, M30), 1 more survived DEV's suite and was killed by a new QA test (M28).** Section 8 |
| Strict reference lists, real `Copy` and `CheckReferences` | Validated (section 5) |
| No-replace rename and last-moment target changes, real file system | Validated on Windows (section 4); Linux and macOS code only compiled (L-1) |
| Interrupted rule | Validated for every step and external kill; context after the rename returns verified (section 6) |
| Hostile repository contents | Validated (section 7) |
| NFR-01 token search | 0 hits (section 3) |

## 3. NFR-01 token search

In addition to DEV's `TestSentinelNeverLeaks` and the scans inside the copy tests, my `qaScan` searched, after every scenario of sections 4 to 7 (11 verification mutations, 3 after-copy changes), for the token in all its standard, raw, URL-safe and basic-auth forms (the repository's `containsForm` helper) in: the destination, the whole redirected `TEMP`, the server root, and the `Text` of every result. **0 hits.** Two cases are worth naming:

- A remote branch whose name contains the token (`refs/heads/t-<token>`): the mismatch text is `missing locally: refs/heads/t-[REDACTED]`.
- A remote branch whose name contains U+202E: the mismatch text shows the escaped form (`x\u202ey`), no bidi character survives.

Verdict: **Validated.**

## 4. No-replace rename and last-moment changes of the target (QA-P5-1, AC-25)

DEV's `TestRenameRace` (file, junction, non-empty directory refused with the clone held by the server; empty directory used), `TestEmptyTargetRemovalIsDirectoryOnly`, `TestNoReplaceRenameRefusesWhatAppearsAtTheLastMoment` (file, empty directory) and the unit tests `TestRenameNoReplace` and `TestRemoveEmptyDirIsDirectoryOnly` passed in all 3 full runs, and the Windows mutants M01 (replace flag), M12, M13, M27 were killed by them. My own checks on the real file system, hook points before the removal and before the rename:

| Target at the last moment | Result (Windows) |
|---|---|
| regular file created at `before-rename` | local error `target changed during the copy`, temp folder reported and present, the file's bytes unchanged |
| non-empty directory created at `before-rename` | same text, content kept |
| non-empty directory created at `before-remove` (after the emptiness check) | local error `target folder could not be removed: ...` (the directory-only removal refused), temp reported, content kept |
| junction created at `before-rename` | same "target changed" text, outside folder and its file untouched |
| symbolic link | **not run** (L-2) |
| empty directory replaced by a junction after the check, before the removal | **observation, QA-S5-4:** the result is verified; `RemoveDirectory` removed the junction itself (never its content; the outside folder was intact) and the clone was renamed in |

Verdict: **Validated** for what a file, a non-empty directory and a junction at the target can do on Windows. The Linux and macOS rename functions are compiled and vetted only.

## 5. Strict reference lists (QA-P5-2, BR-10, AC-27)

- **Grammar:** my oracle test (`TestQAParserOracle`) compared `parseRefList` with an independent regular-expression implementation on **200,000 random inputs** built from fragments (valid and upper-case or short hashes, TAB, space, CR, LF, `HEAD`, `^{}`, NUL, DEL, a non-ASCII letter, `refs/`, `..`): **0 disagreements.** DEV's table (about 50 lines) also passes.
- **Real git, mismatch after the clone (before verification):** new remote branch, tag deleted on the remote, tag moved on the remote, `main` moved on the remote, branch removed from the copy, tag added to the copy, branch moved in the copy: **all `CopyMismatch`**, with the names in the summary, no `target`, temp reported. Never verified.
- **Fail closed when the copy is broken:** `HEAD` deleted, and `refs` plus `packed-refs` deleted, in the clone before verification: `for-each-ref` fails (exit 128) and the result is the unclassified status with the path in the detail, not verified, not a match.
- **After the copy:** with a new commit, a deleted tag or a moved tag pushed after the verification, `CopyVerified` stands (by design) and `CheckReferences` returns `RefsDiffer` with the changed name; two consecutive checks leave the copy folder unchanged. Paths refused by `CheckReferences` with no match: trailing separator, `x/../alpha`, another name, relative, the temp name.
- **Cap boundary** (`SetRefCap`, stand-in): output exactly at the cap verifies; one byte over is "reference list too large" (failure). With a real-git `many` repository (3,000 tags) and a lowered cap, DEV's test proves a ref missing beyond the cap is a failure; mutant M09 (over-cap ignored) was killed by it and by my boundary test.
- **Odd stand-in shapes:** a peeled-only remote line with an empty local list verifies (QA-S5-10, real git never prints it); no trailing newline verifies; a bare CR in the middle of a line, a NUL, and a trailing blank line are all "unexpected reference list"; UTF-8 and non-UTF-8 names verify when equal.
- DEV's `TestStrictReferenceLists` (25 cases through `Copy` and `CheckReferences`: malformed, duplicate, mixed hash lengths, lists of different lengths, upper-case, `HEAD`, peeled on the local side, exit codes with equal-looking output) passes and killed M14, M15, M16, M22, M25, M26.

Verdict: **Validated.** Copy never reaches the rename unless both lists exit 0, parse strictly and are equal.

## 6. The interrupted rule (plan 5.7, AC-22)

My `TestQACancelAtEveryPoint`, cancelling the context at each hook:

| Context done at | Result |
|---|---|
| before the call | `CopyInterrupted`, no announcement, nothing created |
| `before-verify` (after the clone) | `CopyInterrupted`, temp folder reported, no target, no git left |
| `after-verify` | `CopyInterrupted`, temp reported, no rename (DEV's `TestContextDoneBeforeTheRenameIsInterrupted`, mutant M10 killed) |
| `before-remove`, `before-rename` (after the context check of step 7) | `CopyVerified` with the target present and four references: the check is made once, before the target is looked at (plan 5.5 step 7). Consistent with SQ-8; not a defect |
| `after-rename` | `CopyVerified` (DEV's `TestVerifiedSurvivesAContextDoneAfterTheRename`; M19, which returns interrupted after the rename, was killed) |

External kill (parent context not done), `os.Process.Kill` of the Nth git process 150 ms after its start: clone: status 10 (unclassified), `ls-remote`: status 10, never interrupted, never verified, nothing at the target. The `for-each-ref` kill missed (the process had already ended; the copy verified with four correct references), so that exact case is covered only by DEV's `TestCopyExternalKill` (it killed M08). Cancel during the clone, `ls-remote` and `for-each-ref` and during `CheckGit` inside `Copy` are DEV tests that pass and kill M07 and M24.

Verdict: **Validated.**

## 7. Hostile repository contents (AC-24)

DEV's `TestHostileRepositoryContent` (a `.gitmodules` pointing at a second server path, `.gitattributes` routing to `filter=lfs` and a custom filter, an LFS pointer, symlink entries, a gitlink, a `.git/hooks` entry) passed 3 of 3. I read the test: the **control clone with plain git runs the filters and the hook on this machine** (the test fails if a marker is missing), and the copier run produces no marker, no request to the second path or any LFS path, a bare copy with no working tree, and `CheckReferences` matches.

My additional check, `TestQAHostileLocalConfigInCopy`: after the copy, I appended to the copy's own `config` an `[include]` of a file with `core.fsmonitor`, `core.hooksPath`, `core.pager`, `core.editor`, `core.sshCommand`, an `alias` for `for-each-ref`, a credential helper, a `uploadpack.packObjectsHook`, plus a `url.insteadOf` for the server. `CheckReferences` returned a match and **no marker was created**. Honest limit: plain git's `for-each-ref` does not run those settings either, so this case has no meaningful control; it shows only that nothing in the copy's config altered the check.

Verdict: **Validated.**

## 8. Mutants (my own, on the key logic)

Scratch copy, one mutant at a time, the DEV test files plus my own, `go test -count=1 -run` the copy, rename, strict, interrupted and contract tests. Four of my first patterns did not compile (M05, M06, M11, M13) and were rewritten and rerun.

| Mutant | Result |
|---|---|
| M01 Windows `MoveFileEx` with the replace flag | killed (DEV: no-replace tests) |
| M02 mismatch not stopping the copy | killed (DEV `TestCopyMismatchWhenTheRemoteMovesBeforeVerification`) |
| M03 `CheckReferences` returning match on a difference | killed (DEV `TestStrictReferenceLists`) |
| M04 extras ignored in the diff; M05 moved ignored; M06 missing ignored | killed (DEV) |
| M07 context done not first in the rule | killed (DEV) |
| M08 exit code ignored | killed (DEV `TestCopyExternalKill`) |
| M09 over-cap ignored | killed (DEV real-git cap test) |
| M10 no context check before the rename | killed (DEV) |
| **M11 no re-look at the target before the rename** | **survived DEV's suite.** In effect equivalent: the no-replace rename refuses the same entries and the fallback text is the same. A redundant layer, not a test gap that hides a defect |
| M12 non-empty directory proceeds to the removal | killed (DEV `TestRenameRace`) |
| M13 directory removal replaced by `RemoveAll` | killed (DEV) |
| M14 duplicates allowed; M15 mixed hash lengths allowed; M22 peeled skipped on the local side; M25 duplicate peeled allowed; M26 upper-case hex allowed | killed (DEV grammar table) |
| M16 same hash length not required | killed (DEV) |
| M17 `ls-remote` without tags; M18 `for-each-ref` only heads | killed (DEV contract test) |
| M19 interrupted after the rename | killed (DEV) |
| M20 verified result keeps the temp folder | killed (DEV contract test) |
| M21 `ls-remote` timeout not a network error | killed (DEV) |
| **M23 `CheckReferences` accepts a link as the copy** | **survived.** QA-S5-1 |
| M24 comparison failure treated as verified | killed (DEV) |
| M27 rename failure ignored | killed (DEV) |
| **M28 `os.Mkdir` failure of the temp folder ignored** | **survived DEV's suite** (DEV called it unkillable); **killed by my `TestQATempAppearsAfterPrecheck`**, which creates the temp folder inside the announcement callback. QA-S5-2 |
| M29 equal when only the copy has extra references | killed (DEV) |
| **M30 reference names lower-cased on both sides** | **survived.** QA-S5-3. (It also failed my own tests, but only through the upper-case token in a name) |

## 9. DEV's deviations and questions

| # | Item | QA judgement | Owner decision? |
|---|---|---|---|
| 1 | 3,000 tags and a 100 KiB cap instead of 20,000 and 1 MiB (local `http-backend` answered 400 at 20,000) | **Accept.** The over-the-cap shape is identical and the test kills the truncation mutant. Limitation: a 20,000-tag clone is not exercised anywhere; the cause of the 400 was not determined [Hypothesis: a request-size limit of the local CGI server]. Carry to the slice 8 manual real-GitHub run | No (amend the plan text) |
| 2 | Cap and timeouts as per-Copier unexported fields | **Accept.** Better than package variables: no shared mutable state, safe for parallel tests | No |
| 3 | Test-only hook points, nil in production | **Accept.** `SetHook`, `SetRefCap`, `SetGit` exist only in `export_test.go` (my search of non-test files finds none), so the shipped binary cannot set them. The seam is also what let me kill M28 | No |
| 4 | Destination-name refusal in the adapter (QA-S4-7) | **Accept.** It was my slice 4 suggestion; unit tests pass | No |
| 5 | Detail strings; `for-each-ref` failures use the remote classifier | **Accept.** Fail closed either way. Nit: a local failure could be labelled "network" if its stderr contains an `SSL` token; observed text for a damaged copy was the unclassified status | No |
| 6 | macOS has no `os.Rename` fallback (fail closed) | **Accept; recommend keeping it** (Q2). The plan's fallback was conditional on the symbol being absent, and it is present (`darwin` vet is clean). Fail closed with the temp folder reported never replaces anything. Not run on macOS (L-1) | No (plan amendment) |
| 7 | Temp folder mode `0o777` under the umask | **Suggestion** (QA-S5-7): on Unix a clone of a private repository under umask 022 is readable by other local users, the same as plain `git clone`. The spec, plan and ADR are silent on permissions | **Optional owner choice**: keep git parity or use `0o700` |
| Q1 | accept deviation 1 | Yes (above) | No |
| Q2 | macOS fallback or fail closed | Fail closed | No |
| Q3 | AC-18/19 copy-kind re-run and "changed between copy and final read gets no DELETE" | A real-copier plus real-executor test needs the CLI wiring, so **slice 7**, as an explicit row in the slice 7 plan, not a separate pass. The adapter half is done here (`CheckReferences` differ after a push, section 5) | No (plan row) |
| Q4 | Amend plan slice 4 and 5 rows and the 5.2 order wording | Yes; the classifier and its fixtures were done in slice 4 and the order wording is stale. Documentation only | No (orchestrator or PO) |

## 10. Findings

All non-blocking. No blocking finding.

| ID | Type | Finding | Suggested action |
|---|---|---|---|
| QA-S5-1 | test gap | `TestCheckReferencesValidatesTheCopyPath` tries a link only inside `if err := os.Symlink(...); err == nil`, so on this machine, and silently on any machine where the link cannot be made, the link case does not run, and there is no junction case. My mutant M23 (link accepted as the copy) survives | Use `requireSymlinks` (fatal on Unix, as in `rename_test.go`) and add a Windows junction case with `makeJunction` |
| QA-S5-2 | test gap | M28 (Mkdir failure of the temp folder ignored) is killable through the announcement callback; no test creates the temp folder there | Adopt a test like `TestQATempAppearsAfterPrecheck`: callback creates the folder with a file, expect local error, no `TempFolder`, no git started, the file kept |
| QA-S5-3 | test gap | Reference names are compared as bytes, but no test pins that two names differing only in case differ (M30) | Add a row to `TestStrictReferenceLists` (`refs/heads/Main` against `refs/heads/main`: differ) |
| QA-S5-4 | observation, risk | Windows: an empty target swapped for a junction between the re-check and the directory-only removal is removed (the junction, never its content) and replaced by the copy. Same-user race, microsecond window; the plan table says a link is never removed | Add one sentence to plan 5.5 step 7 and AC-25 notes as accepted risk; no code change |
| QA-S5-5 | observation | The Linux fallback risk is narrower than the code comment says: Go 1.27's `os.Rename` itself refuses an existing directory target (`file_unix.go`, EEXIST), so only the window inside `os.Rename` remains. Not run on Linux | Reword the comment in `rename_linux.go` and plan 5.5 when convenient |
| QA-S5-6 | observation | A rename on Windows can fail when another process (antivirus, indexer) holds a file of the fresh clone [Hypothesis, not reproduced in 3 full runs and dozens of extra copies in my own tests]. It fails closed (local error, temp folder reported) with no retry | Slice 8 manual run: watch for it; consider one short retry only if it appears |
| QA-S5-7 | suggestion | Temp folder permissions, deviation 7 | Owner choice |
| QA-S5-8 | nit | Local failure details contain the operating system's own message in the user's language (Portuguese here, for example for a non-empty target); the rest of the text is English | Decide whether the CLI should show the OS text or a fixed English one (slice 6 or 7) |
| QA-S5-9 | cost | The copier package takes 260 to 270 s (slice 4: 67 to 77 s), the full suite about 5 minutes, because every real-git case starts a server and many hold a clone | Mark long cases for parallel subtests or a `-short` split before CI (slice 8) |
| QA-S5-10 | nit | A remote list holding only `refs/tags/x^{}` (no base line) is accepted as empty. Real git never prints this | Optionally treat a peeled line without its base as malformed |

## 11. Hidden Unicode, personal paths, secrets

I scanned the bytes of the 25 changed and untracked files (not `docs/decisions.md`) and this record. The only non-ASCII code point in the changed source is U+00A7 (section sign) in comments, as in earlier slices; no bidi, zero-width or control character other than CR and LF; the two new stderr fixtures are plain ASCII (they read as valid UTF-8 with no byte above 127). No personal path, user name, email or token pattern; the Windows paths in `classify_test.go` use a placeholder `x` user. This record: scanned with the same script after writing.

## 12. Carry-forward

- **Slice 6:** `parseFolder` must refuse reserved and trailing-dot or trailing-space destination names before calling the copier (the adapter now refuses them too, QA-S4-7); decide QA-S5-8; keep the entry-pre-check order of plan 5.5.
- **Slice 7:** wire `gitcopy.New(Production())` (the D-6 import guard becomes non-vacuous); add the real-copier plus real-executor test of AC-18 and AC-19 with a copy kind and "repository changed between copy and final read: no DELETE" (Q3); the executor must keep redacting and sanitizing copier text again; no request after the listing.
- **Slice 8 and CI:** Linux and macOS runs of the rename functions (`renameat2` with and without support, the `EINVAL` fallback, `RENAME_EXCL`), the symlink cases (L-2), the full-disk fixture (AC-26 stays partial until CI, SQ-1), real GitHub stderr fixtures on other git versions, a clone of a repository with many thousands of tags, the manual run with real antivirus, the test-time cost (QA-S5-9).
- **Test gaps to close with slice 5 follow-up or slice 6:** QA-S5-1, QA-S5-2, QA-S5-3.
- **Slice 4 carry-forwards:** items 1 to 3 of section 13 are done (stubs replaced; interrupted `CheckGit` pinned by `TestInterruptDuringCopysGitCheckIsInterrupted`; the 220-byte boundary through a complete clone with non-ASCII passes; both fixtures recorded; classifier hardened for QA-S4-5; `removeWithRetry` on the start-failure branch is in `run.go`; no `repops-git-*` folder remained in any of the runs). Item 4 moves to slice 7 (Q3).

## 13. Limitations

- L-1: no Linux or macOS run. `renameat2`, its fallback and `RenamexNp` are vetted and compiled only; the process-group paths were not run.
- L-2: no symbolic link could be created; every symlink case skipped. Junction cases ran.
- L-3: the over-the-cap case uses 3,000 tags, not 20,000 (deviation 1); a very large real clone is unproven.
- L-4: the external kill of the third process (`for-each-ref`) in my run finished before the kill; that case rests on DEV's `TestCopyExternalKill`.
- L-5: the real GitHub service, authenticated, and a real antivirus were not involved; everything ran on loopback with a local server and real git.
- L-6: mutant counts are mine, on one machine; four of my first patterns did not compile and were rewritten, so the table in section 8 lists the rewritten forms.
