# QA Plan Review: UC-05 Delete Repositories in Bulk, with an Optional Local Copy

- **Plan:** [uc-05-implementation-plan.md](../architecture/plans/uc-05-implementation-plan.md), Draft revision 1, 2026-12-10 (uncommitted on branch `docs/14-uc-05-plan`)
- **Spec:** [uc-05-delete-repositories.md](../specs/uc-05-delete-repositories.md), Approved (D-064), revision 2; [QA spec review](spec-review-uc-05.md)
- **Issue:** [#14](https://github.com/LorenaMuralha23/repops/issues/14)
- **Review date:** 2026-12-10
- **Type:** documentation review of a plan for the irreversible operation. No UC-05 code exists, so no UC-05 behavior is validated. Plan claims were checked against the code on `main` (`25c1bdc`) by reading it, against the Go standard library source, the Microsoft documentation and the git documentation shipped with Git for Windows 2.54, and with throwaway local experiments in the session scratchpad (section 8): loopback and local file system only, no GitHub call, no keychain. No repository file other than this review was written; no commit, push or board change.

## 1. Verdict

**REJECT. Return to DEV for plan text fixes (three blocking findings); then re-review.** No redesign is needed.

What holds, and was checked: the UC-06 copy gate is reused unchanged and the plan routes every result of the delete operation through the existing `exec` tables. The OQ-4 option (d) `CheckState` sketch produces exactly the spec 4.11 table with the delivered `exec.checkState` and `exec.stateCheckFailure` (section 4.2). The request side is safe: 204 is the only success; the DELETE is not replayable by Go's transport without an idempotency header, and the client already disables keep-alives and HTTP/2. The allowlist grows by exactly two forms. The upgrade-before-listing edit matches `auth.UpgradeDelete`, which checks the interrupt last before `store.Save`. The D-4 (a) Windows sequence (suspended start, job with kill-on-close, resume through the thread snapshot) works on this machine in a QA experiment. Both D-9 quoting forms work in real shells. The traceability covers AC-01..AC-37 and the slice 6 re-verification list.

The three blocking points:

- **QA-P5-1:** the final rename can destroy a user's file on Windows. Go's `os.Rename` replaces an existing non-directory target. The plan's step 7 does not say what happens when the target changed during the clone. This was verified.
- **QA-P5-2:** the verification capture and parser, as described, can fail open. Output buffers keep "only the last lines", and the PoC-3 parser drops malformed lines. Either one can turn a missing reference into a match, which would violate BR-10.
- **QA-P5-3:** D-6 (a) cannot be built as written. A separate package cannot set unexported fields. So the owner would be approving a QA-A15 deviation whose exported surface is not described.

## 2. Blocking findings

### QA-P5-1: the rename can overwrite a user's file on Windows (plan 5.5 step 7, 5.7, 17; spec 4.9 table, 9 "never overwrites", S-10)

Step 7 says: "re-`Lstat(target)`: an empty directory -> `os.Remove(target)` ... then `os.Rename(temp, target)`". Go's own documentation (`os/file.go`) says: "If newpath already exists and is not a directory, Rename replaces it." On Windows the implementation is `MoveFileEx` with `MOVEFILE_REPLACE_EXISTING`. QA experiment (section 8, E4), Go 1.27.4, Windows 11: `os.Rename(<dir x.repops-incomplete>, <existing regular file x>)` returned **nil**. The user's file was gone and `x` was now the copy directory. On Linux and macOS, `rename(2)` of a directory onto a file fails (`ENOTDIR`). Go's Unix `os.Rename` also refuses an existing directory. So the hole is Windows-specific.

The window is the whole clone, which can take minutes. A file named like the repository can appear in the destination in that time: the user, a sync tool, or another program. The copy then "verifies", the repository is deleted, and a file RepOps did not create has been destroyed. That contradicts S-10 and spec section 9 ("RepOps never overwrites", "never deletes ... anything it did not create"). It is not BR-10 (the repository data is safe), but it is data loss caused by this command.

A second, smaller gap: `os.Remove` is not a directory-only removal. On both Windows and Unix it tries to delete a file first, then a directory. A non-recursive removal "that fails if not empty" should use a directory-only primitive.

**Required (plan text):**

1. Step 7 must re-check the target with an explicit branch table:
   - missing: rename;
   - a plain empty directory (not a link or reparse point): remove it with a directory-only call, then rename;
   - anything else (file, link, junction, non-empty directory, or an entry that changed): `CopyLocalError` with `TempFolder`, no rename, nothing removed.
2. The rename itself must be **no-replace**:
   - Windows: `windows.MoveFileEx(from, to, 0)`, which has no `MOVEFILE_REPLACE_EXISTING`. In E4 it refused an existing file and kept its content, and it moved the folder when the target was missing.
   - Linux: `unix.Renameat2(..., RENAME_NOREPLACE)` where supported, else `os.Rename`, which together with the kernel refuses every non-empty case. A racing empty directory or symbolic link is out of the ADR-0004 threat model; say so.
   - macOS: `renamex_np` with `RENAME_EXCL`, or `os.Rename` with the same note.
3. Use directory-only removal: `windows.RemoveDirectory`, and `unix.Rmdir` / `syscall.Rmdir`. The same applies to the OQ-2 missing-folder probe (plan 3.5 check 4).
4. Add a real-git test (AC-25 family): a file, a link and a non-empty directory each appear at the target while the clone is held (test server "block until released"). Expected: `failed` "local copy failed" with the local detail; the temporary folder is reported; the file's bytes are unchanged; no DELETE.
5. Name this in risk table 17 and in the AC-32 review list ("the rename never replaces an existing entry").

### QA-P5-2: the verification comparison can fail open (plan 5.4 "buffers capped at 1 MiB each (only the last lines are kept)", 5.5 step 6 "the PoC-3 parseRefs/diffRefs", 5.6)

BR-10 rests on comparing `ls-remote --heads --tags` with `for-each-ref` (ADR-0006 item 4). Two parts of the plan, read literally, let a missing reference go unseen:

1. **Truncated capture.** Plan 5.4 caps standard output and standard error at 1 MiB each and keeps "only the last lines". If that applies to the standard output of `ls-remote` and `for-each-ref`, a repository with many references (about 15,000 or more refs at about 70 bytes per line) is compared on two truncated lists. A reference missing from the copy in the dropped part is not seen, and both lists can compare equal. The result is "verified", then deletion.
2. **Lenient parsing.** The PoC-3 `parseRefs` (`spikes/poc3-local-copy/copier.go`) `continue`s on any line it cannot split, trims space, keeps only `refs/heads/` and `refs/tags/` prefixes, and lets a duplicate overwrite. A garbled or unexpected `ls-remote` line for a reference the copy lacks is then simply absent from both sides.

**Required (plan text):**

- The standard output of the verification and reference-check commands is read **completely**. If a hard cap is kept for memory, exceeding it is a failure (`CopyUnclassified` / `RefsUnclassified`, never verified), not a truncation. The 1 MiB "last lines" rule applies to standard error (the detail) only.
- Strict grammar. Every non-empty line must match the exact format:
  - `ls-remote`: `<oid>\t<refname>`;
  - `for-each-ref`: `<oid> <refname>` from the RepOps format string;
  - `<oid>` is 40 lowercase hex characters, or 64 for SHA-256, and both sides use the same length;
  - `<refname>` starts with `refs/heads/` or `refs/tags/`.

  Peeled `^{}` lines are excluded only on the `ls-remote` side. Any other line, a duplicate reference, or a mixed hash length is a failure, not something to skip.
- Exit status 0 of both commands is required before comparing (implied by 5.7, but say it here).
- Tests: a repository whose reference list is larger than any cap, with one missing reference past it (must fail closed); a scripted malformed `ls-remote` line (must fail closed); a duplicate reference (must fail closed).
- Do not cite `parseRefs`/`diffRefs` "as is". Cite them as the starting point, with these changes.

### QA-P5-3: D-6 (a) cannot be built as written, and the QA-A15 amendment does not describe what becomes exported (plan 5.1, 13 D-6, 14 SQ-3, 16)

D-6 (a) proposes `internal/adapters/gitcopy/gitcopytest`, "a non-test package exporting `NewForLocalServer(scopeBase, caFile)`", while "the scope base and CA stay unexported". A different package cannot set unexported fields of `gitcopy.Copier`. Some exported symbol must exist, and the plan does not say where. The possible places are:

- an exported constructor or option type in `gitcopy` itself: a production package, linked into `cmd/repops`;
- an `internal` sub-package (for example `gitcopy/internal/copier`) whose exported constructor only packages under `gitcopy/` can import, so `cmd/repops` cannot import it directly;
- `//go:linkname`, which Go 1.23+ restricts and which should not be used.

The surface will also be larger than two values. The `cli` child and harness tests need:

- the pid observer (`onStart`) for the AC-28 "no git process remains" check and the AC-29 survivor observation;
- a short stall time for throttled scenarios (QA-P5-6);
- possibly `delayCancel`.

QA-A15 says "There is no flag, environment variable or exported setter". The owner is asked to amend it, so the amendment must name exactly what is exported, from which package, and what guards it.

**Required (plan text):**

1. Choose and describe the mechanism. QA suggests the `internal` sub-package layout:
   - `gitcopy/internal/<x>` holds the implementation with an exported options struct;
   - `gitcopy.New()` stays the only production constructor;
   - `gitcopytest.New(opts)` wraps the internal package.
2. List every field that `gitcopytest` exposes.
3. Guards:
   - (i) a test that parses the imports of every non-`_test.go` file in the module (`go/parser`, as `report_test.go` and `visibility_test.go` already do) and fails if any of them imports `gitcopytest` or `gitcopy/internal/...` outside `gitcopy/`. This needs no `go` tool at test time, unlike `go list -deps ./cmd/repops`. Keep `go list -deps` as a review command in the slice evidence.
   - (ii) the existing production-constructor test (header scoped to `https://github.com/`, no CA, no unscoped header).
4. Rewrite the D-6 row and SQ-3 so the owner approves this exact text. Option (b), the build tag, stays the stricter alternative and should be shown with its cost.

## 3. Non-blocking findings

### QA-P5-4: D-9 cannot pass the whole token through `quotePath` (plan 7 item 1)

`quotePath(goos, path, clean)` returns the placeholder when `!isAbsolutePath(goos, path)`. `isAbsolutePath` needs a drive letter, a UNC prefix, or a leading `/`. `--git-dir=C:\a b` has none of these, so passing the whole token gives `--git-dir=COPY_PATH` for every path. Write it as: the quoting decision is made on the path, exactly as today (absolute, clean, the Windows `"` and trailing-backslash rules, the `$`, backtick, `%` and smart-quote routing), and the emitted token is the chosen quote around `--git-dir=` plus the path. The prefix adds only `-` and `=`, which no shell treats specially inside quotes. QA check (section 8, E5): for a bare copy at a path with a space, `git -c safe.bareRepository=explicit "--git-dir=<path>" push <remote> --all` works in PowerShell 7, Windows PowerShell 5.1 and cmd. Form (b), `--git-dir="<path>"`, also worked in PowerShell 5.1 and 7 for that simple path. The old `-C` form fails with "cannot use bare repository". D-9 (a) remains the better choice because the existing per-shell analysis then covers one whole argument. The real-shell tests decide for hostile paths.

### QA-P5-5: what step zero must prove; additions to Z-1..Z-7 (plan 10.0)

QA observations from this review (section 8; not a substitute for step zero, which must use git itself):

- **Z-1 mechanism.** It works for `cmd.exe /c ping` (a child plus a grandchild):
  - started with `CREATE_SUSPENDED|CREATE_NO_WINDOW`, the process had no children before the resume;
  - one thread was resumed through `TH32CS_SNAPTHREAD` / `OpenThread` / `ResumeThread`;
  - `TerminateJobObject` ended the whole tree, and `Wait` returned in about 3 ms;
  - killing the parent with `TerminateProcess` ended the whole tree (kill-on-close).

  Every API used is in `golang.org/x/sys` v0.47.0. Go's `syscall.StartProcess` does close the thread handle (`defer CloseHandle(Handle(pi.Thread))`), so the snapshot is needed, as the plan says. With `CREATE_NO_WINDOW` the started process got an extra child process (consistent with a hidden console host), which is also inside the job.
- **Z-3.** Already observed: schannel with `http.sslCAInfo` and `http.schannelUseSSLCAInfo=true` cloned from the loopback test server without `http.schannelCheckRevoke=false` (PoC-3 `TestObserveSchannelBackend`, re-run today with git 2.54: `err=<nil>` for both variants).
- **Z-7.** The result depends on the environment. With `NoDefaultCurrentDirectoryInExePath` unset, `exec.LookPath("git")` with only a `git.exe` in the working folder returns `("git.exe", ErrDot)`. With it set (it was set in this session's shell), it returns "executable file not found". Both are refused by the plan's rule. Z-7 must record both cases, and its expected value is "refused (ErrDot or not found)", not "ErrDot".

Add to step zero:

- **Z-1b:** the same while RepOps itself already runs inside a job that does not allow breakaway (a nested job, Windows 8 or later; CI runners and some terminals do this).
- **Z-1c:** the real Git for Windows chain when `PATH` resolves `cmd\git.exe` (a launcher that starts `mingw64\bin\git.exe`, which starts `git-remote-https`).
- **Z-1d:** the job handle is not inheritable, and no git child holds it, so kill-on-close still fires.
- **Z-1e:** the failure path. If `AssignProcessToJobObject` or the resume fails, the suspended process is terminated and the copy is unclassified (never verified).
- **Z-2b:** closing the console window (`CTRL_CLOSE_EVENT`). RepOps gets SIGTERM, has at most 5 s, and git is ended by RepOps or by the job.
- **Z-5b:** a quiet period before the pack, with the server's keepalives (see QA-P5-6).
- **Z-4:** also record whether the ownership check runs with `--git-dir` (H-6), if the spike can observe it.

Also state who validates step zero. UC-04 had a QA validation of its step zero (`validation-uc-04-step0.md`); QA recommends the same here, before slice 4.

### QA-P5-6: D-5 gaps (plan 5.4, 5.7, 9)

1. **Unspecified class.** The class of a kill caused by RepOps' own timeout (`ls-remote` 120 s, `for-each-ref` 60 s, `--version` 30 s) is not specified. 5.7 says it is "never interrupted" and that a kill "RepOps did not request" is unclassified, but this kill was requested. Spec 4.10 item 8 says a stall "fails as network error". State the rule:
   - `ls-remote` timeout: network error;
   - `for-each-ref` timeout: unclassified (or local);
   - `--version` timeout: "git could not be run".

   All of them fail closed.
2. **No test seam for the stall.** The stall tests need a short `http.lowSpeedTime`. The unexported fields listed in 5.1 include a clock (`now`), which cannot drive curl's timer. Add the stall time as an unexported field (and, under D-6, in the test package's options).
3. **Quiet period.** When standard error is not a terminal, git asks for no progress. During server-side pack preparation, only the server's keepalive packets flow. The git documentation, `uploadpack.keepAlive`: "if --quiet was used for the fetch, pack-objects will output nothing at all until the pack data begins ... The default is 5 seconds". Whether GitHub's servers send keepalives over smart HTTP is not known. With `lowSpeedLimit=1`, a long quiet period could abort the clone of a very large repository. That is fail-closed (not deleted) but could make such a repository never copyable. Record it as a Hypothesis and a limitation, and observe it in Z-5b against `git http-backend` (which uses the default 5 s).

### QA-P5-7: Linux `Pdeathsig` is tied to the creating thread (plan 5.4)

Go's `syscall/exec_linux.go`: "the signal is sent on thread termination, which may happen before process termination" (go.dev/issue/27505). If the OS thread that started git exits while RepOps lives, git gets SIGKILL with the context not done, which gives unclassified, so the repository is not deleted (safe). Either start git from a goroutine that holds `runtime.LockOSThread` until `Wait` returns, or state the accepted risk. macOS has no equivalent, so it remains the spec section 10 limitation.

### QA-P5-8: entry checks of step 3 (plan 5.5 step 3; spec 4.9 table)

1. **A temporary entry that is a regular file.** The spec row "Target or temporary entry exists and is a file ... file: 'target folder is not empty'" gives the detail "target folder is not empty". The plan gives `PreCheckTempExists` and announces it through `onTempFolder` as an incomplete folder. Follow the spec, or raise it as an SQ.
2. **Order.** Say that the link/junction test comes before `onTempFolder`. The executor clears the announced folder anyway because `CopyPreCheck` is a known result, but the copier contract should not rely on that.
3. **Allowlist the entry types.** QA observed with Go 1.27.4 on Windows that a junction is `ModeIrregular`, not `ModeSymlink`, with `IsDir()` false and `Stat` resolving it to a directory. `GODEBUG=winsymlink=0` brings back the older classification. Write the rule as an allowlist: continue only for `Mode().Type() == 0` (regular file, then treated as "not empty") or a plain directory (`ModeDir` with no other type bit). Everything else is "path outside the destination folder". This is robust to `GODEBUG` and to future reparse-point kinds such as cloud placeholders.

### QA-P5-9: D-2 compile impact and file list (plan 2, 4.2, 10.1 slice 1)

- Adding two methods to `ports.RepositoryGateway` breaks the compile of two implementers that do not embed the interface: `split` in `internal/adapters/github/visibility_stub_test.go` and `harnessRepository` in `internal/cli/visibilityharness_test.go` (`ctxSpy` embeds it and is fine). Slice 1 must edit both; list them as mechanical edits in UC-04 test files.
- The plan states: "[Evidence] `Step.String()` has a default and no test enumerates the values". That is inaccurate: `TestRepositorySteps` in `internal/core/ports/repository_test.go` enumerates them and checks that they are unique and positive. The addition still passes, but extend the test with `StepRepositoryDelete`, and correct the evidence.
- The file list also omits `restore_test.go`, `restoreshell_test.go` and `report_test.go` (named in 7 item 3).

### QA-P5-10: Windows reserved-name rule (plan 3.5 rule 3, 5.5 step 1; SQ-6)

Microsoft's "Naming Files, Paths, and Namespaces" lists `COM\u00b9`, `COM\u00b2`, `COM\u00b3`, `LPT\u00b9`, `LPT\u00b2`, `LPT\u00b3` and says Windows "treats them as valid parts of COM# and LPT# device names, making them reserved in every directory". SQ-6 is factually right. Go's own rule (`internal/filepathlite`, `isReservedName`) also:

- ignores trailing spaces of the base before the dot (`CON .txt` is reserved);
- treats `CONIN$` and `CONOUT$` as console devices.

The plan's rule ("part before the first `.`") accepts `CON .txt`. Align with Go's rule. The safety impact is low, because such a destination fails the write probe. Repository names cannot contain spaces, `$` or superscripts, so the copier rule is unaffected.

### QA-P5-11: the preventive path-length formula disagrees with the copier at a root (plan 3.5 check 3, 5.5 step 1)

The preventive check is `len(abs + "\" + longest + ".repops-incomplete")`; the copier uses `filepath.Join(dest, name + suffix)`. For a drive root, `filepath.Clean` keeps `C:\`, so the preventive string has a double separator and is one byte longer. The same happens with a UNC share root. Use `filepath.Join` in both places, so that AC-08's 220/221 boundary also holds at a root, and add that case to AC-08.

### QA-P5-12: isolation working folder (plan 5.3)

The working folder is the `os.MkdirTemp` folder that also holds the empty global config file and the `HOME` folder. Spec 4.10 item 11 requires "an empty RepOps temporary folder". Use an empty sub-folder as the working folder. Also reword "`GIT_CEILING_DIRECTORIES` = the parent of that folder, which is also the working directory": as written it is ambiguous whether the parent is the working directory.

### QA-P5-13: precedence of a signal before the confirmation (plan 3.5, 3.7)

- **Validation.** A signal that arrives during folder validation must cancel with `4` even when a check then fails (spec 4.7, AC-13). Check `ctx.Err()` before reporting a validation failure, not only after validation succeeds.
- **Git check.** An interrupt kills `git --version`; `CheckGit` must not report that as `ErrGitMissing` (exit `1`). Check the context first, and do not cache an interrupted result.

### QA-P5-14: test server details (plan 9.3, 9.5)

- **Authorization header.** Go's `net/http/cgi` copies request headers into the CGI environment, so the sentinel's header reaches the server-side `git-http-backend` processes as `HTTP_AUTHORIZATION`. Have the middleware remove `Authorization` after checking it, so that no server-side process or file carries the sentinel.
- **403 body.** git shows a server error body as `remote:` lines only for a `text/plain` body. Set that content type for the scripted 403.
- **Mutation hook.** Count only `GET .../info/refs?service=git-upload-pack`, and make the push on the server's disk, not through the server, so the push does not shift the count. With protocol v2 the references are sent by `POST ... ls-refs`, but every command still starts with one `info/refs` GET, so the counting point is valid.
- **Proxies.** The production copier reads `os.Environ()`; the PoC-3 copier had an injectable base environment. State how the tests remove `HTTP(S)_PROXY`, `ALL_PROXY` and their lowercase forms for loopback traffic (`t.Setenv` to empty and a `NO_PROXY` that covers `127.0.0.1`, or an unexported base-environment field), and keep the unit test that production keeps them.
- **Feasibility.** Confirmed: PoC-3's TLS `git http-backend` through `net/http/cgi` passes today with git 2.54 on this machine (section 8, E1). No new dependency is needed.

### QA-P5-15: AC mapping corrections (plan 15)

- **AC-10, AC-11 (and the AC-12 parts that say "no request after the listing").** Slice 6 has no command, so "the gateway recorded no request after the listing" can only be asserted through dispatch in slice 7. Map those clauses to slice 7.
- **AC-07, drive-root case.** The case "a missing folder directly under a drive root on Windows" needs a write in a real drive root, such as `C:\<unique name>`, created and removed. `subst` does not reproduce the root's access rules. Say how it is produced, that it cleans up, and that the owner accepts a test writing to `C:\`; or mark it as a manual step.
- **AC-15.** Say how `safe.bareRepository=explicit` reaches the git run by the real shell (for example `GIT_CONFIG_COUNT` in that shell's environment, or a `GIT_CONFIG_GLOBAL` file), and run the control (the old `-C` form fails) once, so the setting is shown to be in effect.
- **AC-26.** It stays partial until CI (SQ-1); the evidence must say so.

### QA-P5-16: small correctness notes

- **Classifier paths.** git prints Windows paths with forward slashes (`C:/Users/...`, see E5). The local patterns that require "a path under `temp` or `dest`" must compare after normalizing separators and case.
- **The `.exe` check.** Compare the extension case-insensitively; `LookPath` can return `.EXE`.
- **Copier failure paths.** Every failure after `Start` (job assignment, resume, a pipe error) must end the process tree and give a non-verified result. Say it once in 5.4.

### QA-P5-17: residual risk for the owner (spec level; Hypothesis, not a plan defect)

"Both empty is a match" (H-5). If GitHub ever served an empty reference list for a repository that has content, the clone and `ls-remote` would both be empty, the copy would verify, and the repository would be deleted. The reference check would very likely see the same empty list. Today nothing cross-checks emptiness. The GraphQL `Repository.isEmpty` field could do it, but that is a UC-02 listing change, outside this plan. QA records it for the owner to decide whether it is worth a future spec item; it does not block the plan.

### QA-P5-18: labels and hidden Unicode (plan header, 4.2, 5.2)

- **Evidence labels.** Two are inaccurate or incomplete: the `Step` enumeration (QA-P5-9) and `ErrDot` (QA-P5-5, which depends on the environment). Otherwise the [Evidence] statements were confirmed (section 4.2).
- **Hidden Unicode.** The plan is LF, has no BOM, and contains no control or format character. Its non-ASCII characters are all printable and intentional:
  - U+00A7 SECTION SIGN (167 times);
  - U+2192 RIGHTWARDS ARROW (20);
  - U+00B7 MIDDLE DOT (4);
  - U+00B9, U+00B2, U+00B3 SUPERSCRIPT ONE, TWO, THREE (4, 3, 4) on lines 125 and 516 only. These are the SQ-6 names `COM\u00b9` etc., written as Microsoft writes them.

### QA-P5-19: authorization scope of step zero (plan 10.0, 13 D-10, D-12)

D-10's standing authorization covers "each slice". Say whether it also covers committing the step zero spike (`spikes/poc6-git-process/`, its own `go.mod`/`go.sum`) and the revision-2 plan record. Otherwise both need a separate owner decision.

## 4. Coverage check

### 4.1 ACs and verification levels

Every AC-01..AC-37 is mapped to a slice and a level that can prove it, with the corrections of QA-P5-15. Specific points:

- **FR-37:** interrupt during a real copy is AC-28 (child process, real Ctrl+Break, Windows with a console) and AC-35 B1. Kill during a real copy is AC-29 and AC-35 B4. Both are slice 8 or the owner.
- **AC-26:** the full-disk fixture waits for CI (SQ-1).
- **AC-33:** prepared in 11.2 with the Pre inventory, the abort rule, D0..D3 for AC-32b, and a read-only NFR-01 search. QA ran that search on a clean bare clone made with git 2.54: zero matches (no false positive from the sample hooks).
- **D-036 safeguard 2:** kept separate (11.3).

Re-verification items 1..9 of UC-06 slice 6 are mapped in plan 15.1. Items 3 and 4 depend on CI and the owner, as the spec says.

### 4.2 Plan statements checked against the code (all confirmed unless stated)

- `exec.scopes()` asks for `repo` and `delete_repo` for a deletion. `exec.change` maps:
  - 404 to "repository not found";
  - other 4xx to "refused by GitHub";
  - `Redirect()` to "changed since preview";
  - `NotSent` to "network error" with no state check;
  - a nil error that is not `ChangeAccepted` to the state check.

  `checkState` gives "change not applied" only for a non-visibility operation. `compare` ignores the archived flag for a deletion. `copyRepository` maps `CopyInterrupted` to "interrupted" and keeps an announced folder unless the result is known. `accepted` refuses a delete-with-copy without a copier and a `Kind()` mismatch.
- **Option (d) through the existing code:**
  - read 1 401, rate limit or SSO: `directStop`, unknown, batch stop;
  - other 403: `stateCheckFailure` probe; global stops, else unknown;
  - 3xx, 5xx, timeout or malformed body: unknown;
  - 200 with the confirmed `id`: `StateNotApplied` with `EvidenceID` = the confirmed id, so "change not applied";
  - 200 with another `id` or none: `EvidenceID` differs, so unknown;
  - 404 then read 2 404: `StateApplied`, `succeeded`;
  - read 2 200: zero result, unknown;
  - read 2 301 or 500: unknown;
  - read 2 401: stop.

  This matches AC-19 (i)..(xiv). The operation must test read 1's 404 on the raw adapter error (`*ports.UnexpectedError` with Status 404; the adapter's `quoted` path), which it does.
- **Transport.** Go's `Request.isReplayable` treats DELETE as replayable only with an `Idempotency-Key` or `X-Idempotency-Key` header, which the plan forbids. Keep-alives are disabled, so the retry-on-reused-connection path never applies. `CheckRedirect` returns `ErrUseLastResponse`.
- **The three existing DELETE-refusal rows:**
  - `client_test.go` `TestAllowlistRefusesEverythingElse`;
  - `allowlist_repos_test.go` `TestAllowlistRefusesEverythingOutsideTheRepositoryPattern`;
  - `transport_patch_test.go` `TestProductionClientRefusesWritesElsewhereBeforeAnyConnection`.

  Replacing them is a **requirement change** by the approved S-13, not a weakened test, provided each is replaced by refused rows for DELETE on every other path and host and on `/repositories/{id}`, plus positive rows for the valid form. Also add a lower-case `delete` method row, as `get` and `patch` exist today, and `/repositories/` identifier rows (`0`, `-1`, `01`, `+1`, `1/2`, `9223372036854775808`, a trailing `/`). `allowed` stays at four entries.
- **Upgrade.** `selectRepositoriesFor` discards the `Permission` today; `UpgradeDelete` checks `ctx.Err()` immediately before `store.Save` and returns `Session{Login, Scopes, Access}`. `PreExecution` compares the stored access token with the session's, so the upgraded session passes.
- **Next steps.** `ReasonNotApplied` occurs only for a deletion, so the amended next step needs no kind check. The `restoreCommands` and `nextSteps` texts are as the plan says.

## 5. Opinions on D-1..D-12, SQ-1..SQ-9, Q-1..Q-4, A-1..A-11

| Item | QA opinion |
|---|---|
| D-1 | Support (a) |
| D-2 | Support (a), with QA-P5-9 (two test implementers gain methods) |
| D-3 | Support (a): the UC-06 port is unchanged and `cli` never runs git |
| D-4 | Support (a), subject to step zero with the QA-P5-5 additions. The core sequence works in a QA experiment (E2). Unix: add the `Pdeathsig` note (QA-P5-7) |
| D-5 | Support (a), with QA-P5-6 (timeout class, test seam, quiet-period limitation). The values are the owner's |
| D-6 | Not approvable as written (QA-P5-3). QA prefers (a) rewritten as the `internal` sub-package layout with a parser-based import guard; (b) is the stricter fallback. Needs the owner |
| D-7 | Support (a); the unchanged visibility tests are the evidence |
| D-8 | Support (a). Note for the owner: in a delete command the word `delete` means "no copy"; the preview's "No local copy will be made" line and the typed count mitigate this. (b) `nocopy` is slightly less ambiguous |
| D-9 | Support (a), with QA-P5-4 on how the quoting is applied |
| D-10 | (a) is acceptable; the owner's choice. Clarify step zero (QA-P5-19) |
| D-11 | Approve, plus: ADR-0006 item 6 "the rename never replaces an existing entry" (QA-P5-1); the QA-A15 amendment text with the exact exported surface (QA-P5-3) |
| D-12 | Support (a); step zero is worth its cost |
| SQ-1 | Accept. The spec already allows "a size-limited volume or CI temporary file system", so no spec text change is needed; the owner acknowledges that AC-26 stays partial until CI. Optional: a one-time manual Windows recording on removable media, since the Windows message path may differ |
| SQ-2 | Accept as a clarification. The PO adds "and the stall settings of P-5" to spec 4.10 item 10. The test-only CA settings are covered by QA-A15 and are never in production |
| SQ-3 | Needs the owner, after QA-P5-3 is fixed |
| SQ-4 | Accept: the literal reading of "the context is done when the git process ends"; conservative |
| SQ-5 | Accept "allowed" (the user's explicit choice; containment is checked lexically below it). Needs the owner (spec silent) |
| SQ-6 | Accept and recommend: confirmed by Microsoft's page. Extend with Go's rule (QA-P5-10). Needs the owner (a new refusal) |
| SQ-7 | Accept the proposed message; needs the owner and the PO |
| SQ-8 | Accept the reading (review plus test); the PO rewords AC-22's last sentence |
| SQ-9 | Accept: no conflict. Option (d)'s "applied" includes the 404 by identifier, and `EvidenceID` is the identifier queried |
| Q-1 | Approve D-1..D-12 after revision 2 resolves QA-P5-1..QA-P5-3 |
| Q-2 | As per the SQ rows above |
| Q-3 | Yes; loopback only; QA validates its record before slice 4 |
| Q-4 | Confirm: it stays out of AC-33 (D-037 requires its own command shown first) |
| A-1 | Agree (conservative) |
| A-2 | Agree |
| A-3 | Agree; a read 2 that times out is unknown, which is safe |
| A-4 | Agree |
| A-5 | Agree; the stop rule if a slice needs a behavior edit is right |
| A-6 | Agree |
| A-7 | Agree (fail, not skip); check that the macOS CI image has `git-http-backend` when CI exists |
| A-8 | Agree; also see QA-P5-11 (roots) and QA-P5-16 (`.exe` case) |
| A-9 | Agree; it closes the race at creation. QA-P5-1 closes the one at the rename |
| A-10 | Agree |
| A-11 | Agree |

## 6. What needs the owner

1. D-6 and the QA-A15 amendment text, once rewritten (QA-P5-3).
2. D-1..D-5 and D-7..D-12 (section 5), including the D-5 values and the D-8 word choice.
3. SQ-2, SQ-5, SQ-6 (with the QA-P5-10 extension), SQ-7 and SQ-8 as spec clarifications for the PO; SQ-1 acknowledgement.
4. Q-3, the step zero go-ahead, and whether D-10 covers committing it (QA-P5-19).
5. Q-4 confirmation.
6. Whether a test may create and remove a folder in a real drive root for AC-07 (QA-P5-15).
7. Whether QA-P5-17 (no emptiness cross-check) should become a future spec item.

## 7. What QA will check on each slice, after the plan is approved

- **Slice 1:** the before and after allowlist rows (requirement change, not weakening); the stub tests for HTTP/1.1, one DELETE on a dropped connection, `NotSent`, no body, no idempotency header; the mechanical edits to UC-04 test fakes.
- **Slice 2:** the AC-19 fourteen cases through the real `exec.Execute`; exactly one DELETE per case.
- **Slice 3:** real-shell argv for every UC-06 plan 7.1 code point with `--git-dir=`; the `-C` control fails under `safe.bareRepository=explicit`.
- **Step zero:** the record against Z-1..Z-7 and the QA-P5-5 additions, before slice 4.
- **Slices 4 and 5:** the no-replace rename test (QA-P5-1); the large-reference-list and malformed-line tests (QA-P5-2); NFR-01 sentinel scans; hostile settings with their controls; process-tree checks after cancel; the interrupted rule with external kills.
- **Slice 6:** visibility output unchanged; prompt-rule tests including the `bufio` mutant.
- **Slice 7:** dispatch-level "no request after the listing"; AC-17 seam; AC-15 restore and re-publish in a real shell; the import-guard test; the regression run.
- **Slice 8:** the child tests on Windows; the harness and procedure documents for AC-34, AC-35 and AC-33.

## 8. Evidence and limitations

Throwaway experiments in the session scratchpad (outside the repository), Windows 11, Go 1.27.4, git 2.54.0.windows.1, `golang.org/x/sys` v0.47.0 from the local module cache (`GOPROXY=off`). No GitHub request.

- **E1, PoC-3 offline tests re-run:** `GOPROXY=off GOTOOLCHAIN=local go test -count=1 -v -run 'TestAuthenticatedLeakTest|TestCopy_MultiBranchAndTags|TestCopy_EmptyRepository|TestObserveSchannelBackend|TestRedirectIsNotFollowed|TestOnlyHTTPSAllowed|TestCopy_InterruptedMidClone|TestHostileConfigIsIgnored' .` in `spikes/poc3-local-copy`: `ok ... 21.566s`, all PASS. Schannel lines: `schannel + sslCAInfo: err=<nil>` and `... no revocation check: err=<nil>`.
- **E2, job object:**
  - `terminate` mode: `suspended: children before resume = []`, `resumed 1 thread(s), err=<nil>`, two children after the resume, `TerminateJobObject: <nil>`, `Wait returned after 2.8329ms`, both grandchildren `alive after terminate: false`.
  - `killparent` mode: helper killed by `TerminateProcess`; all three processes of its job `alive after helper killed: false`.
- **E3, LookPath and junction:**
  - With `PATH=C:\Windows\System32`, `git.exe` in the working folder and `NoDefaultCurrentDirectoryInExePath` unset: `LookPath(git) = "git.exe", err=exec: "git": cannot run executable found relative to current directory, ErrDot=true`. With it set: `executable file not found in %PATH%`.
  - Junction made by `mklink /J`: `Lstat` mode `?rw-rw-rw-`, `IsDir=false Symlink=false Irregular=true`; `Stat IsDir=true`. `os.Remove(junction)` removed the junction; the target remained.
- **E4, rename:**
  - `os.Rename(dir, existing file)`: `err=<nil>; target IsDir=true; HEAD inside=true` (the file was replaced).
  - `windows.MoveFileEx(dir, file, 0)`: error "cannot create a file when that file already exists" (localized text), user file content intact.
  - `MoveFileEx(dir, missing, 0)`: `err=<nil>; moved=true`.
  - Go's `os.Rename` onto a junction, a non-empty directory or an empty directory: "access denied" on Windows.
  - `os.Remove(non-empty dir)`: "the folder is not empty".
- **E5, D-9:** bare clone at a path with a space; `"--git-dir=<path>"` with `-c safe.bareRepository=explicit` pushed `refs/heads/feature/x` and `refs/heads/main` in PowerShell 7 (plus `refs/tags/v0` with `--tags`), Windows PowerShell 5.1 and cmd. Form (b) worked in PowerShell 5.1 and 7. The `-C` form: `fatal: cannot use bare repository ... (safe.bareRepository is 'explicit')`.
- **E6, live NFR-01 search:** the exact PowerShell command of plan 11.2 item 3 on a clean bare clone: `matches: 0` over 22 files.
- **Documentation read:**
  - Microsoft: "Naming Files, Paths, and Namespaces", "Process Creation Flags", `JOBOBJECT_BASIC_LIMIT_INFORMATION`.
  - Go source: `os/file.go` Rename doc; `syscall/exec_windows.go` thread handle; `syscall/exec_linux.go` `Pdeathsig`; `os/exec/lp_windows.go` `ErrDot`.
  - git documentation shipped with Git for Windows 2.54: `uploadpack.keepAlive`, `http.lowSpeedLimit` / `http.lowSpeedTime`.

**Limitations:**

- E2 used `cmd`/`ping`, not git and `git-remote-https`. Console events (Z-2) and the `CREATE_NO_WINDOW` console behavior were not tested with a real console event.
- Nothing was run on Linux or macOS.
- The ownership check with `--git-dir` (H-6) was not tested (it needs another user's folder).
- GitHub's server behavior (keepalives, empty advertisements) is unknown.
- None of this validates UC-05 behavior; it only tests plan assumptions.

## 9. Re-check of revision 2 (2026-12-10)

**Verdict: APPROVE for owner review.**

All three blocking findings are resolved in the plan text, and QA-P5-4..QA-P5-19 are adopted (plan 18.1). BR-10 still cannot be violated by the planned design:

- the UC-06 gate is unchanged;
- 204 is the only success;
- option (d) is unchanged;
- the copier reports verified only after exit 0 of both listing commands, a complete and strictly parsed comparison, and a no-replace rename that is the last failable step;
- every unexpected result fails closed.

New findings QA-P5-20..QA-P5-23 are non-blocking text points, which DEV may fix in the next revision or in the slices. The plan was not edited by QA; no commit, push or board change.

### 9.1 Blocking findings

- **QA-P5-1: resolved.**
  - Plan 5.5 step 7 adds the re-check table, with three outcomes:
    - missing: rename;
    - a plain empty directory: directory-only removal, then rename;
    - anything else: local error with `TempFolder`, no rename, nothing removed.
  - The no-replace rename is specified per OS: Windows `MoveFileEx(temp, target, 0)` (QA E4), Linux `Renameat2(..., RENAME_NOREPLACE)`, macOS `RenamexNp(..., RENAME_EXCL)`, and `os.Rename` only as a Unix fallback.
  - Directory-only removal is used for the empty target and the missing-folder probe; the probe file is removed with a file-only call (plan 3.5 check 4).
  - The rename-race test is in plan 9.8, with a file, a link or junction, a non-empty directory and an empty-directory control, plus a per-OS unit test of the rename function.
  - A-12 states the Unix-fallback residual (only an empty directory or a link from a concurrent same-user process); it is honest and within the ADR-0004 threat model. Go's own `os.Rename` also refuses an existing directory before calling `rename(2)`, so the residual is a race only.
  - Checked: `unix.Renameat2` and `RENAME_NOREPLACE` (linux), `unix.RenamexNp` and `RENAME_EXCL` (darwin), `windows.MoveFileEx` and `windows.RemoveDirectory` all exist in `golang.org/x/sys` v0.47.0 and compile for windows, linux and darwin (section 9.5, E7).
- **QA-P5-2: resolved.**
  - Plan 5.4 and 5.5 step 6: exit 0 of both commands before any comparison; standard output read completely up to 64 MiB, and over the cap is a failure ("reference list too large"), never a truncation.
  - The strict grammar: TAB or single space as fixed by the command; lower-case hex of 40 or 64 characters, one length for both lists; `refs/heads/` or `refs/tags/` only; no whitespace or control characters in the refname; `^{}` skipped on the `ls-remote` side only after the format check; `HEAD` treated as malformed. Duplicates, unknown lines and mixed lengths are failures, never skipped.
  - The same rules apply to `CheckReferences` (plan 5.6).
  - Tests in plan 9.8: real git over a lowered cap; a stand-in executable (the test binary re-executed) for the malformed, duplicate, mixed-length and non-zero-exit cases, through both `Copy` and `CheckReferences`; a line-by-line table test.
  - The stand-in replaces the resolved git path only inside the copier package's in-package tests, which is acceptable.
- **QA-P5-3: resolved.**
  - Plan 5.1 uses Go's internal-package rule:
    - `gitcopy/internal/copier` holds `Options` with five fields, `Production`, `New` and `Copier`;
    - `gitcopy` exports only `New()` and the type alias `Copier`;
    - `gitcopytest` exports `Options`, a `New` that refuses an empty scope or CA, and the test server.
  - The exported surface is named exactly, and the SQ-3 amendment text names the same surface.
  - Guards: a `go/parser` import guard that needs no `go` tool; the production-constructor test; `go list -deps` in the evidence.
  - QA built a minimal replica of the layout (E7): it compiles for windows, linux and darwin; a `cli`-style test reaches the copier through `gitcopytest`; a package outside `gitcopy/` that imports `gitcopy/internal/copier` is refused by the compiler ("use of internal package ... not allowed"); `go list -deps` of the command lists only `gitcopy` and `gitcopy/internal/copier`. The layout is buildable and close to minimal (QA-P5-21 for one simplification).

### 9.2 QA-P5-4..QA-P5-19

All are addressed where plan 18.1 says, and all were checked in the text:

- the `--git-dir` token is quoted on the path's decision, not passed to `quotePath`;
- Z-1b..Z-1e, Z-2b, Z-5b and Z-7 in both environments, with QA validation of step zero before slice 4;
- the timeout classes, the `LowSpeedTime` option and the quiet-period limitation;
- `LockOSThread` with `Pdeathsig`;
- the entry-type allowlist, with the type decided before `onTempFolder` and a temporary file reported as "target folder is not empty";
- the `split`, `harnessRepository` and `TestRepositorySteps` edits;
- the Go-aligned reserved names;
- `filepath.Join` in both 220-byte checks;
- the `I/work` empty working folder with `GIT_CEILING_DIRECTORIES=I`;
- the signal precedence;
- the server header strip, `text/plain` 403 and `info/refs` counting;
- proxies;
- the AC mapping split between slices 6 and 7;
- Q-5 for the drive root;
- the AC-15 control run;
- AC-26 partial;
- path normalization, the `.exe` case and failure paths after `Start`;
- Q-6 and Q-7.

QA's experiments are labeled [Evidence, QA E-n] and are not presented as UC-05 validation.

### 9.3 Labels and hidden Unicode

Labels are honest, with one exception (QA-P5-20). Revision 2 is LF, has no BOM and has no control or format character. Its non-ASCII characters are:

- U+00A7 SECTION SIGN (260);
- U+2192 RIGHTWARDS ARROW (19);
- U+00B7 MIDDLE DOT (4);
- U+00B9, U+00B2, U+00B3 SUPERSCRIPT ONE, TWO, THREE (2 each), on line 611 only: the SQ-6 names, intentional and printable. Plan 3.5 rule 3 now refers to them as `U+00B9` etc. in plain text.

### 9.4 New findings (non-blocking)

- **QA-P5-20 (label).** Plan 5.5 step 7 keeps "[Hypothesis: present in `golang.org/x/sys/unix` for darwin, checked in slice 5]". It is present in v0.47.0 (`syscall_darwin.go` `RenamexNp`, `RENAME_EXCL = 0x4`) and compiles (E7). It can become [Evidence, QA E7], and the "if absent" branch can be dropped for darwin.
- **QA-P5-21 (minimality and the production-constructor test).**
  - `gitcopytest.Options` repeats the five fields; `type Options = copier.Options` would expose nothing more (the type is already exported in the internal package) and avoids drift. This is optional.
  - Plan 5.1 guard 2 ("through a test-only Options copy, in the copier package's own tests") cannot call `gitcopy.New()` from an in-package `copier` test (import cycle). Write it as a `gitcopy` package test that compares `gitcopy.New()` with `copier.New(copier.Production())` (for example `reflect.DeepEqual` on fresh values), plus the `copier` test of `Production()`'s values.
- **QA-P5-22 (rename-race test on Windows).** Creating a symbolic link on Windows needs Developer Mode or elevation. The junction case needs neither. The test should run the junction case always, and either run the symbolic-link case or log it as "not verified (no symlink privilege)", never silently pass it.
- **QA-P5-23 (lowered-cap fixture).** 20,000 lightweight tags give about 57 bytes per line, so about 1.14 MB, only just above the lowered 1 MiB cap. The test should assert the precondition (the real `ls-remote` output exceeds the cap) so that a shorter tag name cannot quietly turn the case into an ordinary comparison.

### 9.5 Evidence of this re-check

- **E7 (scratchpad, `GOPROXY=off`).** A replica module with `gitcopy/internal/copier` (`Options`, `Production`, `New`, `Copier`, and per-OS `noReplace`/`rmdir` using the functions named above), `gitcopy` (alias plus `New`), `gitcopytest` (`New` refusing an empty scope or CA), a command and a `cli` test. Results:
  - `go build` for windows, `GOOS=linux` and `GOOS=darwin`: ok;
  - `go test ./cli/`: ok;
  - a package outside `gitcopy/` importing the internal package: `use of internal package exp5/gitcopy/internal/copier not allowed`;
  - `go list -deps ./cmd/app` lists `exp5/gitcopy/internal/copier`, `exp5/gitcopy` and `exp5/cmd/app` only.
- **Source check.** `grep` in the module cache of `golang.org/x/sys` v0.47.0: `Renameat2` in `zsyscall_linux.go`; `RENAME_NOREPLACE = 0x1` in `zerrors_linux.go`; `func RenamexNp` in `syscall_darwin.go`; `RENAME_EXCL = 0x4` in `zerrors_darwin_amd64.go`.
- **Limitations.** As in section 8. The replica only shows the package layout and the API names compile; it does not exercise git, the rename behavior on Linux or macOS, or the parser.

### 9.6 Final opinions

| Item | Opinion |
|---|---|
| D-1 | Support (a) |
| D-2 | Support (a) |
| D-3 | Support (a) |
| D-4 | Support (a), subject to step zero and its QA validation |
| D-5 | Support (a); the values are the owner's |
| D-6 | Support (a) as rewritten (buildable, E7); (b) remains the stricter fallback |
| D-7 | Support (a) |
| D-8 | Support (a); (b) `nocopy` is slightly less ambiguous; owner's preference |
| D-9 | Support (a) |
| D-10 | (a), owner's choice; QA agrees that it covers step zero after QA validation (Q-7) |
| D-11 | Approve, including the ADR-0006 items 4 and 6 lines and the SQ-3 text |
| D-12 | Support (a) |
| SQ-1 | Acknowledge (AC-26 partial until CI) |
| SQ-2 | Accept |
| SQ-3 | Approve the amendment text as written (QA-P5-21 is optional) |
| SQ-4 | Accept |
| SQ-5 | Accept; owner |
| SQ-6 | Recommend (Microsoft and Go rules); owner |
| SQ-7 | Accept |
| SQ-8 | Accept |
| SQ-9 | Accept, no change |
| SQ-10 | Support: it makes the QA-P5-1/P5-2 tests mandatory in the spec |
| Q-1 | Approve D-1..D-12 |
| Q-2 | Approve the SQ list as above |
| Q-3 | Yes, loopback only, QA validates before slice 4 |
| Q-4 | Confirm |
| Q-5 | QA is fine with one uniquely named `C:\` folder, exclusive creation and directory-only removal in cleanup; otherwise a manual step; owner decides |
| Q-6 | QA suggests recording it as a future spec item (low cost, closes a fail-open path that depends on GitHub's behavior); owner decides |
| Q-7 | Yes |

**What needs the owner:**

1. Q-1 (D-1..D-12).
2. Q-2, including the SQ-3 amendment text and SQ-10.
3. Q-3 (go-ahead for step zero).
4. Q-4.
5. Q-5.
6. Q-6.
7. Q-7.
