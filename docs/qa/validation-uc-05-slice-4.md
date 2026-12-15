# QA Validation: UC-05 Slice 4 (Copier foundations)

> **Status:** first pass 2026-12-15 **REJECT**; re-validation after the fixes: **APPROVE**, see section 15. First-pass text follows unchanged. Original verdict line: **Verdict: REJECT** (one blocking finding, QA-S4-1; thirteen non-blocking findings). The blocking finding has a small, already experimentally checked fix.
> **Scope:** uncommitted work on branch `feat/14-slice4-copier-foundations`: `internal/adapters/gitcopy/` (the `gitcopy`, `gitcopy/internal/copier` and `gitcopy/gitcopytest` packages, fixtures under `testdata/stderr`), `internal/core/ports/gitcheck.go` and its test, `internal/testfakes/gitcheck.go` and its test, `internal/importguard_test.go`, and the `.gitattributes` change. Base commit `dd5c151`.
> **Checked against:** [UC-05 plan](../architecture/plans/uc-05-implementation-plan.md) section 10.1 (slice 4 row), sections 3.5, 3.7, 5.1 to 5.5, 5.7, 5.8, 9.3 to 9.6; [UC-05 spec](../specs/uc-05-delete-repositories.md) AC-09 (adapter half), AC-22 (pre-check items), AC-23, AC-25 (pre-check cases); [ADR-0006](../architecture/adr/0006-local-copy-system-git.md); D-065, D-066; [step zero validation](validation-uc-05-step0.md) (QA-Z5-1 to QA-Z5-10); the [plan review](plan-review-uc-05.md) (QA-P5 items).
> **Method:** I changed no file outside `docs/qa/`. All experiments ran in scratch copies of the working tree (outside the repository) with `TEMP` redirected to an empty scratch folder, on loopback servers and throwaway local repositories. No GitHub call, no commit, no board change. Hostile strings in my scratch tests are built from code points, and this record is plain ASCII (scanned, section 11).

Labels: statements are **Validated** where QA ran them and gives the evidence; **Hypothesis**, **Suggestion** or **Open question** otherwise.

## 1. Environment

git 2.54.0.windows.1; Go 1.27.4 windows/amd64; Windows 11; Git for Windows system config present (`credential.helper=manager`, `core.autocrlf=true` and others, which the copier must and does ignore, section 4). No WSL and no Docker: **no Linux or macOS run** (limitation L-1).

## 2. Evidence summary

| Area | Result |
|---|---|
| `go vet ./...` with `GOOS` windows, linux, darwin; `gofmt -l .` | clean (linux and darwin are compile and vet only) |
| `go.mod`, `go.sum` | unchanged (`git status` shows only `.gitattributes` modified plus the new files) |
| `go test -count=1 ./...` on the unmodified tree | **6 full runs, all green**; copier package 67 to 77 s, `internal/cli` 83 to 87 s, `gitcopytest` 20 to 24 s |
| Targeted flakiness runs of `TestRunExternalKill` | **1 failure** ("processes of the tree still running", QA-S4-1) in the 3-iteration run; 0 in 6 further runs of the subtest |
| Temp folders after the test suite | **leak: 6 `repops-git-*` folders (each holding an empty `work`) in 6 full runs** (1, 1, 1, 1, 0, 2); 0 leaks in two runs of the `gitcopy` packages alone. Claim "no temp folder leaks" is **false** (QA-S4-1) |
| `go list -deps ./cmd/repops` has no gitcopy, gitcopytest, httptest, cgi | true, but vacuous today (`cmd/repops` imports none of them until slice 7, QA-S4-12). The detector itself works: with a violating file added, `go list -deps` listed `gitcopy` and `gitcopy/internal/copier` |
| D-6 import guard | **fails when violated** (section 3); the compiler rule also refuses the second case |
| NFR-01 search (section 5) | 0 hits in every place searched, 124 files scanned under `TEMP` after clone, `ls-remote` and 5 failure modes |
| Hostile configuration and environment (section 6) | git config origins show only the command-line scope; 19 hostile variables at once had no effect while the plain-git control was affected |
| Process tree (section 7) | RepOps hard-killed with a real blocked clone: the 4-process git tree was gone in 10.5 ms. Cancel and external-kill paths: tree gone, but isolation-folder leak and a 10 s stall (QA-S4-1, QA-S4-2) |
| Pre-check boundaries (section 8) | 220 accepted and 221 refused for 1, 2, 3 and 4 byte characters; refusals create nothing |
| Mutants (section 9) | 63 meaningful mutants of my own: **51 killed, 12 survived** (3 equivalent or without observable difference, 1 not exercisable on this machine, 8 test gaps in 7 distinct behaviors) |
| Hidden Unicode, personal paths, secrets in the changed files | none (section 11) |

## 3. The D-6 import guard really fails when violated

In a scratch copy I added `cmd/repops/zz_violate.go` importing `.../gitcopy/gitcopytest` and `internal/cli/zz_violate.go` importing `.../gitcopy/internal/copier`, then ran `go build ./cmd/repops` and `go test ./internal -run TestTestSupport`.

- `go build`: `use of internal package .../gitcopy/internal/copier not allowed` (the compiler rule).
- `go test`: `FAIL TestTestSupportIsNeverImportedByProductionCode`, naming **both** files, one violation each. The guard is not satisfied by the compiler alone: the gitcopytest case compiles fine and only the guard catches it.
- `TestGuardRules` pins the allow and refuse table (11 rows, including the sibling folder `gitcopy2`). The walk skips `spikes`, `testdata` and nested modules and requires at least 50 files, so a broken walk fails loudly.

Verdict: **Validated.** Not covered by design: a nested module (skipped) and build-tagged files are parsed regardless of tags (good).

## 4. Isolation environment and configuration (AC-23, plan 5.3)

- **Config origins** (my test): `git config --list --show-origin --show-scope` through the copier's environment, with a hostile `GIT_CONFIG_COUNT`/`KEY`/`VALUE` (`http.extraHeader`) in RepOps' own environment, lists **only** `command line:` entries: `credential.helper=`, `core.askpass=`, `http.followredirects=false`, `core.longpaths=true`, `http.sslbackend=schannel`, and (test options only) `http.sslcainfo` and `http.schannelusesslcainfo`. No `system`, no `global`, no `local`, no hostile value. The machine's own system config (autocrlf, lfs filters, credential manager) is not loaded.
- **Environment builder** (my test `TestQAEnvHostile`, 35 hostile entries: lower and mixed case `git_config_parameters`, `Git_Dir`, an `=C:=...` entry, an entry without `=`, `GIT_ASKPASS`, `SSH_ASKPASS`, `GIT_SSL_CAINFO`, `CURL_CA_BUNDLE`, `SSL_CERT_FILE`, `GIT_PROXY_COMMAND`, `GIT_SSH_COMMAND`, `GIT_EXEC_PATH`, `GIT_TEMPLATE_DIR`, `GIT_CURL_VERBOSE`, `GIT_TRACE`, `EDITOR`, `PAGER`, `GIT_PAGER`, `GIT_EXTERNAL_DIFF`, `GIT_OPTIONAL_LOCKS`, `GIT_CONFIG_*`, `HOME`, `XDG_CONFIG_HOME`, `LC_ALL`, `LANGUAGE`, `GCM_INTERACTIVE`, `GIT_TERMINAL_PROMPT`): every one was dropped or overridden; proxy variables (`https_proxy`, `HTTP_PROXY`, `no_proxy`) were kept as ADR-0006 item 3 says; a non-network environment holds neither the token nor its header; a network environment holds the header in exactly one `GIT_CONFIG_VALUE_n`. One observation (nit, QA-S4-13): on a system where the environment can hold both `Path` and `PATH`, both pass the allowlist and are passed on (a duplicate name).
- **End to end with hostile variables** (my test `TestQAHostileEnvEndToEnd`): 19 variables set at once in the test process (`GIT_SSL_CAINFO` and `SSL_CERT_FILE` and `CURL_CA_BUNDLE` pointing at a file that is not a certificate, `GIT_TRACE`, `GIT_TRACE_CURL`, `GIT_TRACE_PACKET`, `GIT_TRACE2` to files, `GIT_CURL_VERBOSE`, `GIT_PROXY_COMMAND`, `GIT_SSH_COMMAND`, `GIT_SSL_VERSION`, `GIT_SSL_CIPHER_LIST`, `GIT_HTTP_LOW_SPEED_*`, and others). **Control:** plain git with the same environment wrote its trace and exited 128. **Copier:** `ls-remote` exit 0, no trace file written.
- DEV's own battery (`hostile_test.go`) covers the AC-23 list item by item, each with a control that proves the setting is effective on plain git (home, XDG, `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_SYSTEM`, `GIT_CONFIG_PARAMETERS`, local repository config with `insteadOf` and `extraHeader`, trace variables, askpass, templates and hooks, `GIT_EXEC_PATH`, SSL verification, `clone.*` defaults, redirects, `http://` and `file://`). They pass, and mutants Q01 to Q12 (token on every command, no `credential.helper`, no `GIT_CONFIG_NOSYSTEM`, `GIT_CONFIG_PARAMETERS` in the allowlist, unscoped header, no `LC_ALL`, no `GIT_ALLOW_PROTOCOL`, redirects on, no ceiling, no `GCM_INTERACTIVE`, no `GIT_TERMINAL_PROMPT`, no `core.askPass`) were **all killed**.

Verdict: **Validated.**

## 5. NFR-01 token search (AC-23)

My tests, on top of DEV's `TestSentinelNeverLeaks`:

1. **Failure modes** (`TestQAFailureModesNeverLeakToken`): `ls-remote` and a bare `clone` against the server scripted as 401, 403, 404, 500, 301, closed connection. Searched for the token, `x-access-token:<token>`, their standard, raw, URL-safe and raw-URL-safe base64 forms, the query and path escapes, and the `Authorization: Basic` header form (ASCII case-insensitive): standard output, standard error, the destination folder, each isolation folder (before its removal, through the observer), every git argument. **0 hits.** The exit codes and stderr texts were also recorded and are the ones the fixtures hold.
2. **Whole temporary tree** (`TestQATempTreeHasNoToken`, `TEMP` redirected to an empty folder): after a clone, an `ls-remote` and three failure modes, **124 files scanned, 0 hits**.
3. The server's request log keeps header **names** only, never values (`Request.Headers`); so "the token is not in the server log" is true by construction. The oracle that the token was actually used is `AuthValid`. This is a weak oracle for the log clause but adequate for the spec, which asks for the clone to succeed with the required header.
4. `remote.origin.url` of the clone has no user information (DEV's test, passing; mutant Q05 (unscoped header) was killed by the scoped-key test and by the sentinel test).

Verdict: **Validated.**

## 6. Classifier and fixtures (D-066, QA-Z5-2, -6, -7, -10)

- **Fixtures:** 21 files, all LF, ports replaced by `<port>`, temporary path by `%TEMP%`, no user name or machine path, no credential. Two (`untrusted-certificate`) are Windows-1252 (the localized schannel text). `git check-attr` shows `text: unset` for the fixture folder and `auto` for other files, so the bytes are preserved on checkout. **Validated.**
- **Recorded fixtures classify as ADR-0006 7e says** (`TestClassifierOnRecordedFixtures`, git version in the log). `Empty reply from server` is network (D-066 Q-Z1); `schannel:` is the ASCII marker (QA-Z5-6); a quoted URL is stripped before the single-token patterns (QA-Z5-7); `remote:` lines are never matched (mutant Q36 killed); 401 plus 403 is unclassified (Q39 killed); the parent context is evaluated again after the job is empty (QA-Z5-5 suggestion, mutant Q52 killed).
- **My hostile battery** (`TestQAClassifierHostile`, 15 cases; the control characters and look-alikes are built from code points):

| Input shape | Result | Comment |
|---|---|---|
| `remote: fatal: Authentication failed` first on a line | unclassified | as designed |
| the same text with one leading space | 401 | the filter is a prefix test; git never indents `remote:` lines |
| a progress text, U+000D, then `remote: Authentication failed` on the **same** line | 401 | the filter looks at the start of the line only; a server-supplied text after a carriage return is matched (QA-S4-5) |
| `fatal: remote error: Authentication failed` (an ERR packet, server text, no `remote:` prefix) | 401 | server-controlled text can pick the class (QA-S4-5) |
| `warning: ignoring broken ref refs/heads/SSLfoo` (unquoted ref name) | network | the single token `SSL` matches a name outside quotes (QA-S4-5) |
| the same name inside single quotes | unclassified | QA-Z5-7 works |
| fullwidth `SSL` (U+FF33 U+FF33 U+FF2C) | unclassified | good |
| 401 and 403 in one text | unclassified | good |
| `RPC failed; HTTP 500 ...` plus `the remote end hung up unexpectedly` | unclassified | the stricter status-anywhere rule, opinion 7 |
| `RPC failed; curl 56 ...` plus `hung up` (no status) | network | good |
| empty, blank-only, escape-prefixed lines | unclassified, unclassified, network | good |

All misclassifications fail closed (the class only picks the label and the downstream probe, never a deletion). The detail text is redacted and sanitized (control characters become visible escapes and every registered secret is replaced): `TestQAClassifierDetailRedactsAndSanitizes` showed the token replaced by `[REDACTED]` and U+001B and U+0007 replaced by `\x1b` and `\x07`. **Note:** text that is not a registered secret (in my test, the base64 of the bare string `x-access-token:` with no token) stays in the detail, which is correct because only the registered secrets are redacted; git itself never prints the header.
- **Not yet fixtures** (QA-Z5-10, still open): the stall text (`Operation too slow`) and a 401 or 403 on the upload-pack POST (`RPC failed; HTTP 403`). The synthetic pattern tests cover the strings; slice 5 should add recorded fixtures.

## 7. Process runner and process tree (plan 5.4, AC-22 process half)

What I ran, all with real git 2.54 against the loopback TLS server:

| Check | Evidence |
|---|---|
| Suspended start, assignment before resume, `CREATE_NO_WINDOW` | `TestCreationFlags` pins exactly `CREATE_NO_WINDOW | CREATE_SUSPENDED`; mutants Q54 and Q55 killed; failure paths after `Start` (`assign`, `resume`) terminate the process, no request reaches the server, no isolation folder remains, `OnStart` is called only after the assignment (mutant Q58 killed). Mutant Q59 (a failed resume ends the process itself instead of the job) **survived**: it was first counted as killed only because the flaky `TestRunExternalKill` of QA-S4-1 failed in that run, and two reruns gave one failure and one pass |
| Job handle not inheritable; kill-on-close | `TestJobHandleIsNotInheritable`; mutant Q56 (no kill-on-close) killed |
| **RepOps itself killed** (my `TestQAHardKill`: a child test process holds a real blocked clone, the parent terminates it with `TerminateProcess` code 99) | the whole tree of 4 processes (the direct child and its descendants, taken by a process snapshot while the clone was held) was gone **10.5 ms** after the kill; 0 orphans. This is the first real-git evidence of kill-on-close in the product runner |
| Cancel during a blocked clone | tree gone before the runner returns; no credential in the partial clone; with the retry fix the isolation folder is also gone (QA-S4-1) |
| Process orphans after all my runs | `tasklist`: no new `git` process. One `git.exe ls-remote -- https://127.0.0.1:57980/alpha.git` (PID 17432, created 17:43:55, before my session, parent gone, **not in any job**, no children, no connection) was present at the start and is **not mine** (QA-S4-11); I left it alone |
| Own timeout, stall abort, output caps, cap on stderr tail | `TestRunOwnTimeout`, `TestRunOutputCaps`, `TestCommandLimitsAndTimeoutClasses` pass; mutants Q51 (timeout flag) and Q53 (no `WaitDelay`, the test then ran 95 s) killed |
| Unix process group, `Pdeathsig`, `LockOSThread` | **not run** (L-1). Compiles and vets on linux and darwin. Read by eye: `Setpgid`, `kill(-pgid)`, `waitEmpty` by `kill(-pgid, 0)`, the starting goroutine holds its thread until `Wait` returns |

### QA-S4-1 (blocking): the isolation folder is removed while a killed process still holds it, the removal error is ignored, and the runner can return before the processes are gone

Evidence (Validated):

1. **Leak.** After an external kill of git (the `TestRunExternalKill` subtests) and, under load, after a normal cancel, `finish` reports the job empty (`ActiveProcesses == 0`) and calls `iso.remove()`, whose error is discarded (`_ = iso.remove()`). It fails with a Windows sharing violation on `...\work`, so `repops-git-*\work` stays in the temporary location. In an instrumented scratch copy (a print on the removal error), the removal failed in 2 of 2 external-kill subtests with the sharing-violation error. In the unmodified suite, **6 full runs left 6 such folders** (1, 1, 1, 1, 0, 2) and a 3-iteration run of the two tests left 5. The first leaked folder I saw was in my first full run, before I changed anything.
2. **The tests do not see it.** `TestRunExternalKill/context_not_done` asserts `IsoLeft == ""`, but `IsoLeft` is set only when the job did not empty in time. It is empty here because the job did empty; the folder is left by the swallowed removal error. The cancel test asserts `os.Stat` of the observed folders and passed in the runs where the removal won the race. This is exactly the QA-Z5-1 condition (`only work left`) that slice 4 was required to remove and to test, and DEV's claim "no temp folder leaks" does not hold.
3. **The runner can return while a process is still running.** In the 3-iteration run, `TestRunExternalKill/context_not_done` failed once: `processes of the tree still running: [..]` right after the runner returned. This is the AC-22 and AC-28 clause "no git process of that run remains". [Hypothesis] The job's active-process count drops at the start of the termination, before the process object is signaled and its handles are closed, so both the counter and the removal can run slightly early. One failure in about 10 runs; not reproduced on demand.
4. **A tested fix.** In a scratch copy I replaced the single `iso.remove()` by a retry loop (20 ms steps, at most 3 s). In the three cases where the first attempt failed, the removal succeeded after 5.1 ms, 6.6 ms and 23.5 ms; the leftover count after `TestRunExternalKill` and `TestRunCancelEndsTheWholeTree` was **0**. Note that it also needed 5 to 6 ms in the plain cancel case, so the leak is not limited to external kills.

Requested action (DEV): (a) bounded retry of the removal (a few seconds at most), and when it still fails, set `isoLeft` (do not discard the error) and keep the "no retry loop beyond the bound" rule; (b) before reporting "no process remains", also wait for the direct process object and, if feasible, for every pid of the job (`JobObjectBasicProcessIdList` read before `TerminateJobObject`, then wait on each handle, bounded) or accept a bounded wait and document it; (c) make the tests assert the real state: after every runner test in this file, no `repops-git-*` folder exists in the (redirected) temporary location, including the external-kill subtests; (d) remove the "isolation folder left" claim from the DEV summary until it is true.

This is blocking because it contradicts a stated DEV claim and the QA-Z5-1 requirement, the test suite pollutes the user's temporary folder on every run, and one flaky failure sits in the process-tree test that AC-22 and AC-28 depend on.

### QA-S4-2 (non-blocking): 10 s delay when git dies by an outside kill while a helper survives

`cmd.Wait()` does not return until the pipes close. When something kills only the direct git process, the helper keeps the inherited pipes open, so `Wait` returns only after `WaitDelay` (10 s) and only then does `finish` terminate the job. Observed: `TestRunExternalKill/context_not_done` 11.0 to 11.3 s each time, and the "killed by the test during the delay" subtest 11.3 s. Cancellation by RepOps is unaffected (it terminates the job at once). Bounded and fail-closed, but a user who kills a stuck `git.exe` waits 10 s. [Suggestion] Watch the direct process handle (`WaitForSingleObject` on `t.h`) and terminate the job when it signals. Mutant Q53 shows `WaitDelay` is load-bearing.

## 8. Pre-checks (AC-25 pre-check cases, AC-22 pre-check items, plan 3.5, 5.5 steps 1 to 3)

- **Windows path limit, UTF-8 bytes** (`TestQABoundary`, destination built from 1-, 2-, 3- and 4-byte characters, lengths 219, 220, 221, 222, with `goos=windows`): 219 and 220 accepted; 221 and 222 refused as `PreCheckPathTooLong`; **a refused path created nothing** (the destination was not created). Same expression as the CLI check will use (`filepath.Join(dest, name + suffix)`). DEV's boundary test and mine agree. Mutants: limit `>=` (Q14), counting runes (Q15) killed. **Q13 (the constant changed to 221) survived** because the test uses the constant itself as the boundary (QA-S4-3).
- **Names** (`TestQANames`, 25 cases): Windows reserved names with any case and extension, `COM0` to `COM9`, `LPT0`, trailing dot, `.repops-incomplete` in any case and alone, invalid segments (`..`, `.`, empty owner, `/`, backslash, NUL, newline, space, colon, the Kelvin sign U+212A, the long s U+017F), and `com10` and `conx` accepted. All as expected (one expectation of mine was wrong: `r~1` is refused by the segment rule, which is right). Mutants Q16, Q18, Q20 to Q22 killed.
- **Destination** (`TestQADestination`): relative path gives `CopyLocalError` and touches nothing; missing parent gives `CopyLocalError` and creates no level; a file as destination gives `CopyLocalError`; `NUL` gives "not a folder". **Observation (QA-S4-7):** the destination `CON` was **accepted** and a folder named `CON` was created (Windows 11 allows it), and `dot.` and `sp ` (trailing dot, trailing space) were accepted and created as `dot` and `sp`. The adapter relies on the CLI's folder rules (plan 3.5 rule 3, slice 6) for these.
- **Path arithmetic** for drive root `C:\`, UNC share `\\server\share` (with and without a trailing separator) and `C:/x/../y`: the direct-child test holds. The verbatim drive root `\\?\C:\` fails closed as "outside destination" (the CLI refuses the prefix anyway).
- **Entry types:** target and temporary entries as file, plain folder, empty folder, junction (to a folder outside the destination, never touched, never announced) behave as the plan says, `onTempFolder` only after the type of both entries was decided (mutants Q23, Q27, Q28 killed; Q25, `MkdirAll`, killed). **Real symbolic links cannot be created on this machine** (no privilege): `TestDanglingAndFileLinksAreRefused` is skipped (shown only with `-v`), so mutant Q19 (a symlink treated as a file) survived (QA-S4-6).
- **Defense in depth:** mutant Q24 (the direct-child check removed) survived. It is unreachable today because the segment rule runs first (equivalent mutant); keep the check.
- **Order:** with git missing, a pre-check failure is still reported as a pre-check and no git is looked for (`TestCopyPreCheckBeforeGit`). See QA-S4-8 and opinion 2.

## 9. Mutants

Method: my own mutants on a copy of the tree, applied one at a time, run against **DEV's tests only** (my scratch tests removed), `go test -count=1 ./internal/adapters/gitcopy/... ./internal`, four at a time. Mutants of the process runner ran the full set including `TestRunExternalKill`; the others skipped those two slow tests. DEV's own mutant list (18 and 36 mutants, M23) was not available to me.

Counts: 65 mutants were written; 2 were no-ops by construction (Q46, Q63) and are not counted; Q65 (a Unix-only change in `run_unix.go`) cannot run on this machine and is not counted; 4 first failed to build or apply (Q26, Q32, Q38, Q43) and were redone as R26, R32, R38, R43, all killed. **63 meaningful: 51 killed, 12 survived.** Two mutants (Q17 and Q59) first looked killed but were killed only by a timing-sensitive test; I reran them alone and reclassified them as survivors.

Killed (51): Q01 to Q12 (environment and isolation), Q14, Q15, Q16, Q18, Q20 to Q23, Q25, Q27 to Q29, Q31, Q33, Q35 to Q37, Q39 to Q42, Q44, Q45, Q48 to Q56, Q58, Q61, Q62, R26, R32, R38, R43. (Q17 first looked killed, but only by a timing test that failed under load; rerun alone it **survived**, see below.)

Survivors (12):

| ID | Mutation | Class | Comment |
|---|---|---|---|
| Q13 | `windowsPathLimit = 221` | test gap | the boundary test uses the constant as its own expectation; nothing pins the literal 220 (QA-S4-3) |
| Q17 | no ASCII guard in `hasIncompleteSuffix` | equivalent | the segment rule runs first |
| Q19 | a symlink treated as a file | not exercisable here | symlink creation needs a privilege this machine lacks; CI (QA-S4-6) |
| Q24 | no direct-child check | equivalent (defense in depth) | unreachable behind the segment rule |
| Q30 | the git path is cached **before** the version check | test gap | `TestCheckGitFailureIsRetried` changes the version before the second call, so it cannot see a cached failure; a too-old git would be accepted by `Copy`'s own `CheckGit` (QA-S4-3) |
| Q34 | the context check after `resolveGit` removed | test gap | an interrupted check could be reported as "missing" when the lookup fails (QA-S4-3) |
| Q47 and Q57 | the wait for the job to empty skipped (in `finish`, and in `waitEmpty`) | test gap | the QA-Z5-1 mechanism is not pinned; combined with QA-S4-1 it is both unpinned and insufficient |
| Q59 | a failed resume ends the process itself, not the job | no observable difference to the tests | the process is ended either way (git was never resumed); only the flaky external-kill test failed in some runs |
| Q60 | the failure path of `startTree` does not wait for the process or the job | test gap | |
| Q64 | `Copy` maps an interrupted `CheckGit` to unclassified instead of interrupted | test gap | the stub is replaced in slice 5, so carry it there |
| Q66 | `gitcopy.New()` built with non-production options (a test CA and another host) | test gap | the production-constructor test calls `copier.New(copier.Production())`, not `gitcopy.New()` (plan 5.1 guard 2, QA-S4-3) |

## 10. Findings

| ID | Severity | Finding | Requested action |
|---|---|---|---|
| QA-S4-1 | **blocking** | Isolation-folder leak after a kill (6 folders in 6 full runs), swallowed removal error, tests that cannot see it, and one observed flaky "processes still running" in the process-tree test (section 7) | Bounded retry and `isoLeft` on failure; wait for process objects; tests that assert the real folder state; DEV's claim corrected |
| QA-S4-2 | non-blocking | 10 s delay when only the direct git is killed (`WaitDelay`) | Watch the direct process handle and terminate the job |
| QA-S4-3 | non-blocking (test gaps) | Survivors Q13, Q30, Q34, Q47 and Q57, Q60, Q64, Q66 (section 9) | One test each: the literal 220 (also the 221 boundary through a real clone in slice 5); a too-old git stays too old on the second call; a done context beats a lookup error; a runner test that fails when the wait for the job is removed (for example a grandchild that holds `work` for a measurable time); `gitcopy.New()` equals `Production()` (an external test can read the effect through the observer); the `startTree` failure path leaves no process |
| QA-S4-4 | non-blocking | `LowSpeedTime` below one second becomes `http.lowSpeedTime=0` (`int(Seconds())`), which **disables** git's stall abort (observed: `GIT_CONFIG_VALUE_6=0` for 500 ms). Production uses 300 s, tests use whole seconds | Round up, or reject sub-second values in `New` |
| QA-S4-5 | non-blocking (classifier hardening, all fail closed) | A server-supplied text can choose the class: after a carriage return inside a non-`remote:` line, in `fatal: remote error: ...` (ERR packet), and a single token such as `SSL` in an **unquoted** ref name in a warning | Split lines on U+000D as well as U+000A; consider also dropping `fatal: remote error:` lines from the matching (keep them for the detail); consider word-boundary or `SSL ` forms. The effect is the label and the downstream probe only |
| QA-S4-6 | non-blocking (limitation) | Symbolic links cannot be created on this machine, so the symlink entry cases are skipped (shown only with `-v`) and mutant Q19 survives | CI (AC-36) on Linux and macOS must fail on this skip; on Windows give the tests a way to run (developer mode) or say "not verified" in the evidence |
| QA-S4-7 | non-blocking (carry-forward) | The adapter accepts a destination named `CON` (a folder `CON` was created) and trailing-dot or trailing-space destinations on Windows 11 | Slice 6's `parseFolder` must refuse them (plan 3.5 rule 3) with tests that call the folder **before** any creation; consider the same last-segment rule in the adapter as defense in depth |
| QA-S4-8 | non-blocking | `Copy` creates the destination's last level (pre-check step 2) **before** it calls `CheckGit`, so a failing `CheckGit` leaves an empty destination. Plan 5.2 says `Copy` calls the check first | Record the order in the plan (opinion 2). Unreachable in the command flow, because the CLI checks git first |
| QA-S4-9 | non-blocking (flakiness, Hypothesis) | `TestThrottleAndQuietModesSlowTheResponse` compares a throttled clone with a baseline clone (`d1 < d0 + 700 ms`). It failed in 9 of my 65 mutant runs, which ran four test processes at a time, and never in 6 full runs or in 3 runs with 3 competing copier test processes. I did not capture its message | Use an absolute lower bound (the scripted delays add up to a known minimum) instead of a baseline comparison |
| QA-S4-10 | non-blocking | `TestExportedSurface` lists top-level names only. `Server.SetMode` (a method) is not in the plan's list ("the `Server` methods": URL, CAFile, Token, Requests, Close) and no test would notice a new method | Extend the test to methods of the exported types, and settle the list with the owner (opinion 4) |
| QA-S4-11 | non-blocking (observation) | An orphan `git.exe ls-remote` (PID 17432, created 17:43:55 on 2026-12-15, not in a job, no parent) existed before my session. I cannot say whether the product runner made it; no new `git` process remained after about 12 full or package runs, 65 mutant runs and my own batteries | The orchestrator or DEV should check whether it is theirs (a manual `git`, or a killed test run); it can be ended by the owner. If it reappears after a clean suite run, treat it as a finding against the runner |
| QA-S4-12 | non-blocking | `go list -deps ./cmd/repops` is clean only because nothing imports `gitcopy` yet | Slice 7: re-run it after `cmd/repops` imports `gitcopy` and expect `gitcopy` and `copier` (production) but not `gitcopytest`, `httptest`, `cgi` |
| QA-S4-13 | non-blocking (nits) | (a) `CheckGit` holds its mutex for the whole `git --version` run (up to 30 s); a second caller waits without looking at its context. (b) Two environment names that differ only in case (`Path`, `PATH`) both pass the allowlist on Unix. (c) `Copy` pre-check results for a relative destination use `CopyLocalError` (opinion 6) | None required; (a) and (b) are cheap to fix in slice 5 |
| QA-S4-14 | non-blocking (bookkeeping) | `classify.go` (slice 5's row in the plan) is built here, as D-066 asked, and has no production caller until slice 5; the plan's slice 4 and 5 rows still say otherwise | Amend the rows when the plan is next revised (opinion 8) |

## 11. Hidden Unicode, personal data, secrets

- **Changed files** (58 files, 21 of them the fixtures, which were checked separately below): every code point at or above U+0080, every control character other than tab, line feed and carriage return, and every bidirectional or zero-width format character was searched, on the UTF-8 decoding of each non-fixture file. The only non-ASCII code point is **U+00A7 (the section sign) in comments** (18 files). No bidirectional control, no zero-width character, no byte order mark, no control character.
- **Fixtures:** the two Windows-1252 files contain high-bit bytes, all in the localized schannel sentence; no user name, machine path, port, token or `Authorization` text in any of the 21 files.
- **Personal paths and secrets:** a search for the owner's account and machine names, home-folder prefixes, token prefixes (`gho_`, `ghp_`, `github_pat_`) and the words password and secret found only the module path, the test environment names (for example `AWS_SECRET_ACCESS_KEY` as an unrelated variable the environment test expects to be dropped) and code comments. Nothing to remove.
- **This record:** written as plain ASCII; scanned after writing (see the closing line of section 13).

## 12. DEV's open questions: QA opinion

| # | Question | Opinion | Owner decision? |
|---|---|---|---|
| 1 | Interim fail-closed `Copy` and `CheckReferences` stubs until slice 5 | **Accept.** After the pre-checks `Copy` returns `CopyUnclassified` and `CheckReferences` returns `RefsUnclassified`, which the executor never treats as verified, so nothing is deleted; nothing in `cmd/repops` calls them yet, and a test asserts that the reference check never matches. Slice 5 must replace both and turn `TestCopyAfterPreChecksFailsClosedInThisSlice` into the real contract tests; Q64 shows one behavior of the stub that should be pinned then | No |
| 2 | Pre-checks before `CheckGit` in `Copy` | **Accept, and record it.** It matches AC-22 ("a pre-check failure started no git process"), which the plan 5.2 order (check first) would not on a fresh copier. Side effect QA-S4-8: the destination's last level can be created before a git failure; unreachable in the flow because the CLI checks git first. Amend the plan 5.2 sentence | **Yes, low stakes** (a deviation from the approved plan text; acknowledge with the plan amendment) |
| 3 | Server tests in an external package | **Accept.** They live in `package gitcopytest` for the server and `copier_test` for the runner through the `_test.go` bridge `export_test.go`, which is compiled only into test binaries. The import cycle is the reason and the production surface is unchanged | No |
| 4 | Extra exported `gitcopytest.Mode`, `Server.SetMode`, `Request.Headers` | `Mode` is unavoidable (it is the type of `ServerOptions.Modes`) and `Request.Headers` holds names only (I checked: values never kept). `SetMode` is a new **method** beyond the plan's list. All three are test support behind the import guard (QA-S4-10 asks that the surface test cover methods). **Accept** | **Yes**: the QA-A15 amendment text names the exported surface "exactly", so the owner should approve the three additions as an amendment |
| 5 | Where the shared 220 constant lives | In **core**, beside the port (for example `ports`), because the CLI (slice 6) cannot import an adapter and ADR-0002 layering forbids the reverse use; the copier imports it too. Add a test that pins the literal 220 and the 220/221 boundary (Q13) and a shared table test of the reserved-name and segment rules so the CLI and the adapter cannot drift | No (DEV and plan owner, before slice 6) |
| 6 | A relative destination returns `CopyLocalError` | **Accept.** It fails closed before any file system call, and the executor always passes an absolute folder; add one line to plan 5.5 step 2. `CopyUnclassified` would not be better | No |
| 7 | The stricter "status anywhere" classifier rule | **Accept.** With a status line present, `RPC failed` or `hung up` are consequences of the HTTP error, so calling them network would mislabel a 500. It is stricter than the plan text and fails closed. My `RPC failed; HTTP 500` plus `hung up` case gives unclassified, the no-status case gives network | **Yes, acknowledgement only**: ADR-0006 item 7a was amended by D-066; record the rule in the 7a table or the plan 5.8 text at the next amendment |
| 8 | Fixtures and the classifier done in slice 4 | **Accept.** D-066 Q-Z1 asked for the classifier in slice 4 and QA-Z5-6, -7, -10 asked for fixtures and quote handling; it lowers slice 5's risk. Cost: unused production code for one slice (QA-S4-14), and the plan rows should be updated | No |

## 13. Carry-forward

**For DEV, before this slice can be approved:** QA-S4-1 (all four actions).

**Slice 5 (copy, verification, reference check):**
1. Replace the stubs; keep `Copy` and `CheckReferences` fail-closed for every error; map an interrupted `CheckGit` to interrupted (Q64) and pin it.
2. The 221/220 boundary through a **complete clone** at a non-ASCII 220-byte path (QA-Z5-4), and the literal 220 (Q13).
3. Record fixtures for the stall text and for a 403 on the upload-pack POST (QA-Z5-10); harden the classifier lines (QA-S4-5).
4. Re-run AC-18 and AC-19 rows with a copy kind and the "changed between copy and final read gets no DELETE" test (slice 2 carry-forward).
5. In every runner and copier test assert that no `repops-git-*` folder remains (after QA-S4-1) and that the `TempFolder` of a killed clone may hold a partial repository (QA-Z5-2).
6. The no-replace rename, directory-only removal and the target-changed table (plan 5.5 step 7), with the rename-race tests.

**Slice 6 (prompts and preview):** `parseFolder` refusals for `CON`, `NUL`, trailing dot and space, `\\?\` and `\\.\` prefixes and `:` anywhere but index 1, tested **before** anything is created (QA-S4-7); share the 220 constant and the name rules with the adapter (opinion 5); the probe removal; signal precedence over a validation failure.

**Slice 7 (wiring):** re-run `go list -deps ./cmd/repops` (QA-S4-12); one `gitcopy.New()` as both `Deps.Copier` and `Deps.Git`; test `gitcopy.New()` against `Production()` (Q66); check that `delete completely` starts no git process; the AC-15 and AC-30 re-verifications.

**Slice 8 (evidence preparation):** the Unix runtime of the runner (process group, `Pdeathsig`, `LockOSThread`), symlink cases and `-race` in CI (L-1, QA-S4-6); the manual tab-close step (D-066 Q-Z2); keep the owner's real-terminal checks. The orphan observation QA-S4-11 should be checked once on the owner's machine after a clean run.

**Unchanged earlier items:** QA-Z5-3 (the restore line and git's ownership check, a recorded limitation), QA-V96 and QA-V101 (shell coverage), QA-W2-6 (wording of "change not applied", before the first live deletion).

## 14. Limitations of this validation

- **L-1:** no Linux or macOS run. The Unix half of the runner (`Setpgid`, `kill(-pgid)`, `Pdeathsig`, `LockOSThread`) was only compiled and vetted. Mutant Q65 (a change to the group kill) could not be tested.
- Windows symbolic links could not be created on this machine; junctions were tested (QA-S4-6).
- A console Ctrl+C or Ctrl+Break reaching a real git, and closing a terminal tab, were not exercised in this slice (the manual and child-process work is slice 8). `CREATE_NO_WINDOW` is verified by the flag test and by step zero, not by a console event in this slice.
- The no-replace rename, the clone, the verification and `CheckReferences` do not exist yet (slice 5); the AC-23 clone is through the runner on a plain `git clone`.
- The leak in QA-S4-1 and the flaky failure are timing dependent: the leak count varies per run (0 to 2) and the "processes still running" failure was seen once.
- I could not capture the failure message of the throttle test (QA-S4-9) and treat the cause as a hypothesis.
- The unattributed orphan (QA-S4-11) could not be traced.
- DEV's own mutant list and its "M23" were not available.
- Scratch tests, the mutant scripts and their results live outside the repository and are not committed. The command lines and counts above are the record.
- This record was scanned for non-ASCII code points after it was written; none was found (the only non-ASCII code points reported in section 11 belong to the changed files, not to this record).

## 15. Re-validation after DEV's fixes (2026-12-15, second pass)

**Verdict: APPROVE.** QA-S4-1 (blocking) is fixed and verified; no new blocking finding. The sections above are the first pass and are kept as history.

**Scope of the fix reviewed:** `run.go` (`removeWithRetry`, 20 ms steps, 3 s bound; `isoLeft` set when the folder is still there; `finish` waits for the process objects), `run_windows.go` (the job's process ids are remembered before termination and `waitProcesses` waits on each), `run_unix.go` (empty `waitProcesses`), `copier.go` (`LowSpeedTime` rounded up), tests that redirect `TMP`, `TEMP` and `TMPDIR` and fail if a `repops-git-*` folder remains, and the new tests for QA-S4-3 and QA-S4-9.

### 15.1 Evidence

| Check | Result |
|---|---|
| `gofmt -l .`; `go vet ./...` for windows, linux, darwin | clean |
| `go.mod`, `go.sum` | unchanged (`git status`: only `.gitattributes` modified, rest new files) |
| Full `go test -count=1 ./...` with `TEMP` and `TMP` redirected to a short empty folder, 3 runs | 3 of 3 green; **leftover folders after each run: 0**; `git` processes afterwards: 0. Before the fix: 6 leaks in 6 runs |
| `TestRunExternalKill` and `TestRunCancelEndsTheWholeTree`, `-count=10` (20 subtest executions of the external-kill cases plus 10 cancel runs) | all green, 254 s, **0 failures, 0 leftover folders, 0 git processes**. Before the fix: 1 failure in about 10 and 5 leaks in 3 iterations |
| Orphan check | the unattributed `git.exe` (QA-S4-11) is no longer present (someone ended it); no new git process after any run |
| Changed files, hidden Unicode, paths, secrets | 38 non-fixture files: the only non-ASCII code point is U+00A7 in comments (32 occurrences); no control or bidirectional character; the only home-folder-like text is the synthetic `C:\Users\x\Temp` in classifier tests; no token or key shape |

A note on method: with `TEMP` redirected to a deep scratch path the DEV tests fail with "Filename too long" (their own redirected folder is nested under it). That is a limit of my deep path, not a defect; with a short path all runs passed.

### 15.2 Mutants on the fix

Run as before, full set, against DEV's tests only.

| ID | Mutation | Result |
|---|---|---|
| F01 | no retry (deadline already passed) | killed (`TestRemoveRetriesWhileTheFolderIsHeld`) |
| F02 | `isoLeft` never set after a failed removal | killed |
| F03 | `waitProcesses` call removed from `finish` | killed (`TestRunExternalKill`) |
| F06 | `LowSpeedTime` truncated instead of rounded up | killed (`TestLowSpeedTimeIsRoundedUp`) |
| F09 | process ids not remembered before termination | killed (`TestWaitProcessesAwaitsTheSeenProcesses`, `TestTerminateRemembersTheJobsProcesses`) |
| G04 | removal reported as done even when the folder remains | killed (`never released` case) |
| F07 | success judged by the removal error alone, not by the folder being gone | survived: equivalent (a successful `RemoveAll` leaves no folder) |
| G05 | removal attempted even when the job did not empty | survived: benign (the folder is then removed or reported; DEV listed this as N5) |
| F04, F05, F08 | first versions did not build | F04 redone as G04 and F05 as G05; F08 not redone (F03 and F09 cover the same code) |

So 6 of 8 behavior mutants killed, 2 survivors that change nothing observable or are harmless. The QA-S4-3 survivors DEV said it fixed were not re-mutated one by one; their new tests passed on the tree (literal 220, too-old git not cached, done context beats a lookup error, `New()` production settings).

### 15.3 What stays open (all non-blocking)

- QA-S4-2 unchanged: the external-kill cases still take about 11 s each (the `WaitDelay` of 10 s); the ten-iteration run took 254 s.
- The start-failure branch of `run` still removes the isolation folder once with `_ = iso.remove()` (no retry, no `isoLeft`). The same sharing race is possible there in principle; I could not make it happen with the forced `assign` and `resume` failures (0 leftovers). Suggest `removeWithRetry` there too in slice 5.
- QA-S4-5, -6, -7, -8, -10, -12, -13, -14 and the opinions of section 12 are as written in the first pass; opinions 2, 4 and 7 still need the owner's acknowledgement.
- Limitations L-1 and the rest of section 14 apply unchanged: no Unix run (the new `waitProcesses` is empty there), no symlink run on Windows.

### 15.4 Carry-forward additions

Slice 5: use `removeWithRetry` on the start-failure branch; keep the "no `repops-git-*` folder remains" assertion in every runner and copier test; consider terminating the job as soon as the direct process handle signals (QA-S4-2).
