# QA validation: UC-05 step zero, Windows git process spike (Issue #14)

Reviewer: QA, 2026-12-10. Scope: the uncommitted `spikes/poc6-git-process/` and plan section 10.0.1 (revision 3) of [uc-05-implementation-plan.md](../architecture/plans/uc-05-implementation-plan.md) on branch `feat/14-step0-git-spike`. Checked against plan sections 5.3 to 5.8 and 10.0, the [QA plan review](plan-review-uc-05.md) (QA-P5-5, E1..E6), [ADR-0006](../architecture/adr/0006-local-copy-system-git.md), `spikes/poc3-local-copy` and `spikes/poc5-windows-console`. Status labels follow CLAUDE.md. Nothing was committed, pushed or edited outside this file. The board and the Issue were not touched.

**Verdict: APPROVE.** The spike does what the plan asked for. I rebuilt it from the working tree and ran it in full, and every recorded result came out the same, with timings in the same range. The fixtures are real: my run produced the same 21 files byte for byte, apart from the connect time in milliseconds and a random folder number. No fake credential appears anywhere. D-4 (a) holds with real git, so D-4 does not go back to the owner.

None of the findings below blocks step zero. Two of them (QA-Z5-1 and QA-Z5-2) are required inputs for slice 4: QA will check them when it validates slice 4. Two topics need the owner or the PO: QA-Z5-3 (the restore line and git's ownership check) and Q-Z1/Q-Z2.

## Environment and method

- Go 1.27.4 windows/amd64 (`GOTOOLCHAIN=local`, `GOPROXY=off`), Windows 11 build 26300 with Portuguese (Brazil) display language, `git version 2.54.0.windows.1`, `golang.org/x/sys` v0.47.0 from the module cache.
- Like the DEV's run, mine started from a Git Bash session: not in a job, no console window of its own, `NoDefaultCurrentDirectoryInExePath` set.
- The source files, `go.mod` and `go.sum` were copied to a scratch folder outside the repository and built there; that path has no spaces. The full program ran once with all scenarios. `POC6_FIXTURES` pointed at a scratch folder, so the committed fixtures were not overwritten.
- Extra experiments of my own, all in the scratch folder:
  - E-Q1: git's ownership check on the D-064 restore and re-publish commands.
  - E-Q2: the 220-byte limit with non-ASCII destination paths.
  - E-Q3: the fake-credential search.
  - E-Q4: a review of the `%TEMP%` leftovers.
- Traffic went only to `127.0.0.1`, and E-Q2 used a closed port. No GitHub call, no keychain, fake sentinels only. The spike opened console windows on the desktop, as its README says.

## 1. Re-run against the record (plan 10.0.1)

| # | My observation (QA run) | Matches the record |
|---|---|---|
| Z-1 / Z-1c | Both entry points: every member of the tree was in the job mid-clone (direct child, `libexec\git-core\git.exe`, `git-remote-https.exe`, hidden `conhost.exe`; with `cmd\git.exe`, five processes including `mingw64\bin\git.exe`). `TerminateJobObject`: `Wait` returned after 4.6 ms (mingw64 entry point) and 3.2 ms (`cmd\git.exe`), exit status 1. Every member ended after 9.7 ms and 8.3 ms. 0 alive | yes. One detail: `Wait` returns before the whole tree has ended (QA-Z5-1) |
| Z-1 kill-on-close | Helper parent killed by `TerminateProcess`: all five git processes ended after 10.7 ms; 0 alive | yes |
| Z-1b | Helper in an outer kill-on-close job without breakaway (`SELF_IN_ANY_JOB=true`). Nested assignment OK, every git process in both jobs. Inner `TerminateJobObject`: all ended after 8.8 ms. Helper killed: all ended after 11.0 ms | yes. Not observed (as recorded): a job made by a real CI runner or terminal |
| Z-1d | `HANDLE_FLAG_INHERIT`=0. The inheritable-handle control gave the same result (10.9 ms). I checked the reason in the Go 1.27.4 source: `syscall/exec_windows.go` always builds a `PROC_THREAD_ATTRIBUTE_HANDLE_LIST` | yes |
| Z-1e | Forced assignment failure: process terminated, exit 1 after 8.9 ms. Forced resume failure: exit 1 after 52.7 ms. Both gave 0 server requests and an empty destination. Control without cleanup: the suspended process was alive 1 s later, as a tree of one process. **The cleanup on the failure path is required** | yes |
| Z-2 | `CREATE_NO_WINDOW`: after `CTRL_BREAK_EVENT` and `CTRL_C_EVENT` the child got `interrupt` within about 1 ms. All five git processes were alive 2 s later, ended by the child in about 3 ms. 0 visible windows. Shared-console control: Ctrl+Break ended git with `0xC000013A`. Ctrl+C: the launcher and mingw64 git exited `0x80` (128), the helper `0x82`, and stderr was `fatal: expected flush after ref listing`. An injected key gave no signal | yes (see QA-Z5-5 and QA-Z5-9) |
| Z-2b | Classic conhost `WM_CLOSE` and `ClosePseudoConsole`: `SIGTERM` arrived about 50 to 100 ms after READY. Acting child: git ended after 8.4 to 8.8 ms; the child exited 0, 16 to 17 ms after the close. Passive child: ended by the system after 5.004 to 5.009 s (`0xC000013A`); the job ended git within 10 ms after that. `WM_CLOSE` to a `CREATE_NEW_CONSOLE` `PseudoConsoleWindow`: no signal in 45 s. The unexplained early interrupt did not occur in my run | yes |
| Z-3 | CA and leaf with `http.sslCAInfo` and `http.schannelUseSSLCAInfo=true`: clone and `ls-remote` exit 0. Self-signed leaf as the CA file: exit 0. Without `schannelUseSSLCAInfo`, and with no CA: exit 128, `schannel: SEC_E_UNTRUSTED_ROOT (0x80090325) - <localized text>`. The localized text is in Windows-1252, for example the byte 0xE7 for U+00E7 | yes |
| Z-4 | Bare clone into an existing empty folder: exit 0, 8 entries. `--git-dir for-each-ref` equals `ls-remote` (4 references, the `^{}` line skipped). A non-empty folder is refused and the user's file stays intact. With `GIT_TEST_ASSUME_DIFFERENT_OWNER=1`: `--git-dir` exits 0, while `-C` fails with "detected dubious ownership"; without the switch, `-C` exits 0 | yes. Also E-Q1 and QA-Z5-3 |
| Z-5 | Mid-pack stall: exit 128 after 16.4 s, `RPC failed; curl 28 Operation too slow ...`, `early EOF`. `info/refs` held before any byte: 10.2 s for both `ls-remote` and clone, `Operation too slow` | yes |
| Z-5b | Keepalive with flushing: exit 0 after 25.5 s, both with `lowSpeedTime=10` and with `lowSpeedTime=3`. `keepAlive=0`, keepalives not flushed, and no byte before the response: abort after about 16.4 s (`curl 28`). The hook environment has no `HTTP_AUTHORIZATION` | yes |
| Z-6 | All 21 fixture texts reproduced. Every failed clone left its temporary folder existing and empty. 0 CR bytes in `ls-remote` and `for-each-ref` output | yes. Wording limit in QA-Z5-2 |
| 220/221 | Binary search: 220 accepted, 221 refused (`'$GIT_DIR' too big`). 224 characters: refused. 257 and 334 characters: `Filename too long`, exit 128 | yes. Non-ASCII in E-Q2 |
| Z-7 | `ErrDot` without `NoDefaultCurrentDirectoryInExePath`, also when `<git>\cmd` is on `PATH`; "not found" with it set and `PATH` set to `System32` only; the absolute `cmd\git.exe` with it set and `cmd` on `PATH` | yes. Refused in both bare-folder cases |
| Sentinel | `leak scan: 0 hits over 441 files and 707 texts (22 forms)`, 108 server requests logged | yes, same counts |

The record says "each scenario was also run on its own at least once". I cannot verify that. My evidence is one full run.

## 2. Own experiments

**E-Q1: ownership and the D-064 commands.** A bare copy made in the scratch folder, with `GIT_TEST_ASSUME_DIFFERENT_OWNER=1`, git 2.54:
- `git --git-dir=<copy> for-each-ref`: exit 0.
- `git -C <copy> for-each-ref`: "detected dubious ownership".
- `git --git-dir=<copy> push <local bare remote> --all`, with the remote's `receive-pack` run without the switch: exit 0, and the branch arrived. It also passed with `-c safe.bareRepository=explicit` and `--tags`. When the switch also reached `receive-pack`, the push failed on the **remote** side ("dubious ownership in repository at '.../remote1.git'"). So the copy side is not checked.
- **`git clone <copy> <folder>`, the D-064 restore line: exit 128, "detected dubious ownership in repository at '<copy>'".** Without the switch: exit 0.

**E-Q2: the 220 limit with non-ASCII paths.** I ran `clone --bare` with `core.longpaths=true` to the closed port `127.0.0.1:1`. The helper either aborts with `'$GIT_DIR' too big` before any connection, or reaches the network and fails with `Failed to connect`. This tests git's path check only, not a complete clone.

| Filler character | UTF-8 bytes / UTF-16 units of the temporary path | Result |
|---|---|---|
| ASCII `q` | 220 / 220 | accepted (Failed to connect) |
| ASCII `q` | 221 / 221 | `'$GIT_DIR' too big` |
| U+00E9 (2 bytes) | 219 / 179 and 220 / 179 | accepted |
| U+00E9 | 221 / 180 and 222 / 180 | refused |
| U+20AC (3 bytes) | 220 / 166 | accepted |
| U+20AC | 221 / 167 | refused |
| U+1F600 (4 bytes) | 220 / 180 | accepted |
| U+1F600 | 221 / 181, 222 / 182, 223 / 181 | refused |

So git 2.54's check counts **UTF-8 bytes**. The D-035 rule (`len(temp) > 220` in UTF-8 bytes) is therefore **exact** at git's own check, not only conservative. ADR-0006 left this open: "if its check counts bytes, this rule is exact".

**E-Q3: fake-credential search.** The spike does not print its random sentinel. My search therefore used every encoded form that is fixed for any sentinel:
- the texts `FAKE-SENTINEL` and `FAKE-WRONG`;
- the fixed base64 prefixes of the value and of `x-access-token:<value>`: `RkFLRS1TRU5USU5F`, `RkFLRS1XUk9O`, `eC1hY2Nlc3MtdG9rZW46RkFLRS1...`, and the bare `eC1hY2Nlc3MtdG9rZW46`;
- `x-access-token`, `authorization: basic` and `extraheader`, without regard to case;
- `FAKE-` encoded as UTF-16LE.

Where I searched:
- every non-Go file of the spike folder (README, fixtures, results);
- my run's output and my 21 fixtures;
- all `poc6-*` leftovers in `%TEMP%`;
- every file under 5 MB modified that day in `%TEMP%`, up to three levels deep.

The only hits are expected ones:
- the README's description `FAKE-SENTINEL-<hex>`;
- the line `config mentions extraheader: false` in both run logs.

Go source hits are code constants only. There were no UTF-16LE hits. Result: **no sentinel value in any encoded form**.

**E-Q4: leftovers.** My run left 16 `poc6-*` folders in `%TEMP%`, all from processes that were killed or ended by the system, or that called `os.Exit`. I removed them afterwards. Contents:
- **Isolation folders:** an empty `global` file and empty `home`, `home\xdg` and `work` folders.
- **Destinations of killed clones:** a partial bare repository: `config`, `HEAD`, `description`, `hooks\*.sample`, `info`, `objects` and `refs`. Its `remote.origin.url` has no user information.
- **Two isolation folders with only `work` left** (QA-Z5-1).
- None held a credential form (E-Q3).

There is also a folder from 2026-12-05, `repops-gitenv-*`, left by PoC-3. It holds one empty file and has sat in `%TEMP%` for five days. I left it in place; it belongs to the owner's machine state, not to this run.

## 3. Findings

### QA-Z5-1 (non-blocking for step zero; required in slice 4): `Wait` returns before the whole job has ended

The record gives both numbers but does not draw the conclusion. After `TerminateJobObject`:
- `Wait` returned after 3.2 to 4.6 ms;
- the last member ended after 8.3 to 9.7 ms (QA run; the DEV's run is similar).

In the spike, the paths that remove the isolation folder right after `Wait` left a partly removed folder with only `work` inside. This happened twice in my run: the console-child paths that call `TerminateJobObject` and return without `waitAllDead`. The paths that wait for every member (`z1`) left nothing.

[Hypothesis] The cause is a job member that is still ending and still has `work` as its current directory, so the removal of `work` fails.

Consequences for slice 4:
- **Isolation folders:** plan 5.3 removes the folder "after the process ends". It would leave `repops-git-*\work` folders behind after an interruption, even though RepOps did not crash.
- **AC-28:** the assertion "no git process of the run remains", if made at the moment `Copy` returns, can be flaky.

Suggestion for plan 5.4: after a termination (and after any `Wait`), wait until the job has **no active process** before removing the isolation folder and before returning. Check this with `QueryInformationJobObject(JobObjectBasicAccountingInformation).ActiveProcesses == 0`, bounded by `WaitDelay`. If the job does not empty in time, the result stays classified as it was and the folder is left in place, with no retry loop. Then close the job handle. A test should assert that no `repops-git-*` folder remains after an interrupted copy.

### QA-Z5-2 (non-blocking; wording before slice 4): "a failed clone leaves the temporary folder empty" is true only for git's own failure exits

Section 10.0.1 item 6 says: "A failed clone leaves the temporary folder empty, so a reported `TempFolder` exists and is empty". That holds for the Z-6 cases, where git itself exits 128. A clone that is **killed** leaves a partial bare repository in the folder (E-Q4). This covers RepOps' interruption, its own timeout, an external kill and a console close. The spec already plans for this: QA-S5-29 adds "check its content before removing it". But the sentence must not reach slice 4 as a rule, for example as a test asserting that every reported `TempFolder` is empty. Suggested wording: "after git's own failure exit the folder is empty; after a kill it can hold a partial repository (no credential)".

### QA-Z5-3 (non-blocking for step zero; for the PO and the owner): the restore line is subject to git's ownership check; the verification and re-publish lines are not

E-Q1 confirms the record for `--git-dir` and adds one result: the D-064 restore line `git clone <copy> <folder>` fails with "detected dubious ownership" when git considers the copy owned by another user. This comes from git's local-clone hardening; the verification and the `--git-dir` re-publish lines are not affected.

So H-6 (spec section 10) no longer applies to verification (observed with the simulation switch), but it now applies to the **restore** line. Examples:
- a copy on a network or other drive whose owner git cannot match;
- a copy created by an elevated run [Hypothesis, not tested].

Nothing is deleted wrongly: the copy is complete, and the re-publish lines work. But the user's restore command can fail. This needs a spec or report wording decision (PO, owner): either a known limitation in spec section 10 with the `safe.directory` hint for the user, or no change. Never `safe.directory` set by RepOps. It does not change slice 4.

### QA-Z5-4 (non-blocking; answers Q-Z3): the 220 limit counts UTF-8 bytes

E-Q2 shows that 220 UTF-8 bytes are accepted and 221 are refused, for 2-, 3- and 4-byte characters, whatever the UTF-16 count. The constant and the D-035 unit are exact for git 2.54 at the `$GIT_DIR` check. Recommendation for Q-Z3: **yes**, add one non-ASCII boundary case (for example U+00E9) to the existing boundary test in slice 4 or 5. It is cheap and catches a future git change of unit. Run it on Windows now and in CI later (AC-36). The ADR-0006 sentence on non-ASCII paths can then be updated with the owner's approval. E-Q2 tested the path check only, not a complete clone at a non-ASCII 220-byte path; the boundary test should do the complete clone.

### QA-Z5-5 (non-blocking): Ctrl+C with a shared console gives exit 128 with an ordinary-looking message

The control shows that a console Ctrl+C reaching git gives exit 128 and `fatal: expected flush after ref listing`. In the middle of a pack this would plausibly be `early EOF` [Hypothesis]. That is an ordinary failure text.

Consequences:
- **Classifier:** the text alone would read as unclassified, or as network for `early EOF`. Both fail closed, so nothing is deleted.
- **Interrupted rule (plan 5.7):** it only gives "interrupted" if the parent context is already done when `Wait` returns. Git died within milliseconds of the event, and RepOps' own signal arrived within about 1 ms, so the order is a race. The likely result is "failed (unclassified or network)" instead of "interrupted". That is safe, but it is the wrong label.

In production this cannot happen while `CREATE_NO_WINDOW` is set, because git then has its own console (Z-2: `sharesThisConsole=false`). Slice 4 should therefore:
- keep a unit test that the creation flags contain `CREATE_NO_WINDOW|CREATE_SUSPENDED`;
- [Suggestion] evaluate the parent context once more after `Wait` and after the job is empty (QA-Z5-1), before classifying. This narrows the race without adding a timer.

No change to the approved interrupted rule is needed.

### QA-Z5-6 (non-blocking): localized schannel text (Z-3), and what it means for the classifier, logs and evidence

- **Classifier.** Match on the ASCII marker. The record's conclusion is right, and the fixtures show the form `schannel: SEC_E_...`.
- **Report.** `text.Sanitize` turns invalid UTF-8 into U+FFFD [Implemented, `internal/core/text/safetext.go`]. The user sees replacement characters in the detail, which is acceptable, and redaction is unaffected because the token is ASCII. [Hypothesis, not tested] In multi-byte ANSI code pages such as Shift-JIS, trail bytes can fall in the ASCII range. That only garbles the detail, because the marker comes before the localized part.
- **Fixtures (slice 4, plan 9.6).** Keep them byte-exact: compare bytes, and give the `testdata` files a `-text` attribute in `.gitattributes`, because the repository has `* text=auto eol=lf`. The current files are LF only, so nothing changes today.
- **Evidence files.** `results/full-run-2026-12-10.txt` mixes encodings:
  - the schannel lines are Windows-1252;
  - the Go-produced localized lines are UTF-8 (`Identificador inv\u00e1lido`, and two unscrubbed `cgi: copy error ... wsasend` lines with ephemeral ports, harmless).

  The README mentions only the schannel lines; one sentence there would make this clear. QA records in `docs/qa/` stay UTF-8 and quote such text with `\u` escapes or as a description.

### QA-Z5-7 (non-blocking; slice 4 classifier): single-token patterns can match the quoted URL

Each real failure line has the form `unable to access '<url>': <reason>` or `repository '<url>' not found`. The URL holds the owner and repository names. The patterns `SSL` and `schannel` (plan 5.8, ADR-0006 7a) are single tokens, so they can match a name. Example: a 500 for a repository named `ssl-notes` would read as network instead of unclassified.

The impact is the detail label only. Both classes fail closed with the same action, and 401, 403 and 404 are decided first. Multi-word patterns cannot match a name, because names have no spaces.

[Suggestion] Remove the single-quoted URL before matching, or anchor the patterns (`schannel:`, `SSL certificate`, `SSL connect error`), and add a fixture-based test with such a name.

### QA-Z5-8 (non-blocking; labelling): the timing extrapolation for production

Item 3 says: "about 307 s in production". Only `lowSpeedTime=10` was measured (16.4 s mid-transfer; 10.2 s before any byte). The +6.5 s offset may not be constant, so "about lowSpeedTime + 7 s" for 300 s is a **Hypothesis** and should be labelled as one. Z-5b with `lowSpeedTime=3` survived 5-second keepalives, so curl's check is not a strict "no byte for N seconds".

**Is `lowSpeedTime=300` sound? Yes.** A real stall costs about 5 minutes per repository and fails closed. Keepalives every 5 s are far inside the window. The remaining risk is the documented quiet-period limitation (GitHub's keepalive behavior is unknown). [Suggestion, not tested; for DEV to assess in slice 4, no change requested now] With `--progress`, the server sends progress lines while it enumerates objects. That may reduce the quiet-period risk on real servers, but it changes what standard error holds and therefore how the detail lines are selected. The spike's hook cannot show this, because the hook blocks `pack-objects` itself. The test-timing suggestion (wait N + 15 s) is reasonable.

### QA-Z5-9 (non-blocking; spike artifact): a reporting race in the Z-2 shared-console controls

In my run, both shared-console cases (`break` and `ctrlc`) printed "git still running; this process ended it: TerminateJobObject ... after 0s / 506\u00b5s", while every member was already dead with the exit codes listed above. The DEV's run printed "git ended by itself".

The cause: `p.waitTimeout(0)` races with the goroutine that delivers `cmd.Wait()`. The record's conclusions still hold, because they rest on the members' exit codes and the captured stderr. No spike change is needed. Slice 4 must not use a zero-timeout `select` to decide who ended a process; plan 5.7 already records that.

### QA-Z5-10 (non-blocking; slice 4 fixtures): texts observed but not stored as fixtures, and cases not covered

Z-6 covers every case that plan 10.0 lists. For slice 4 (plan 9.6), these could be added:
- **Observed in Z-5 and Z-5b, but only in the log:** the stall texts (`RPC failed; curl 28 Operation too slow`; `fatal: unable to access ...: Operation too slow`).
- **Not recorded:** a 401 or 403 on the upload-pack `POST` (`RPC failed; HTTP 403`, ADR-0006 7e), and a text with both 401 and 403 patterns.

None of this is needed for step zero.

## 4. Spike hygiene

| Check | Result |
|---|---|
| Own module | `repops.local/spikes/poc6-git-process`, `go 1.27.4`, requires only `golang.org/x/sys v0.47.0`. That is the main module's version, and the `go.sum` lines are identical. `go mod verify`: all modules verified |
| Main module untouched | `git diff --quiet go.mod go.sum`: unchanged. `git status`: only the plan and the new spike folder |
| Binaries | none in the folder. The `.gitignore` ignores `*.exe`, and so does the root `.gitignore` |
| Format and vet | `gofmt -l .` in the spike: empty. `go vet ./...`: OK on Windows and with `GOOS=linux` (`other.go` stub) |
| Main module | `go test -count=1 ./...`: all packages ok. `go vet ./...`: OK. `gofmt -l .` outside `spikes/`: empty. The spike is not part of `./...` (own `go.mod`) |
| Personal data | no user name or personal path in any file. Paths are scrubbed to `%TEMP%` and `%USERPROFILE%`, and image paths shortened to three elements. The only identifier is the repository URL in the README |
| Non-UTF-8 files | the two `untrusted-certificate` fixtures (Windows-1252), and the results file (mixed, QA-Z5-6). Documented in the README |
| Destructive behavior | everything is under `os.MkdirTemp`. No removal outside the spike's own temporary folders. The z7 `git.exe` is an empty file in its own temporary folder |

**Leftover `repops-git-*` folders after a kill: is that a risk?** They are a low risk: clutter, no secret.
- The token lives only in the git process environment (plan 5.3). It is never written to the isolation folder, and E-Q3 and the DEV's scan both found nothing.
- The five-day-old PoC-3 leftover shows the expected content: one empty file.
- The real caveat is QA-Z5-1: without waiting for the job to empty, these folders also appear without a crash.
- A partial `.repops-incomplete` folder in the destination after a kill is the case spec section 10 already describes.
- Recommendation: no automatic removal of old `%TEMP%` folders by name pattern; a pattern-based removal would itself be a risk.

## 5. Labelling of section 10.0.1, and approved decisions

- The diff of the plan adds only the revision 3 header line, the author line and section 10.0.1. No approved decision, requirement or other section is changed.
- The proposals are marked [Suggestion], and Q-Z1..Q-Z4 are open questions.
- What was not observed is listed explicitly and honestly: Linux and macOS, GitHub, a person's key press or tab close, a real CI job, real foreign ownership, non-ASCII paths, `ENOSPC`.
- The simulated ownership result is labelled as simulated.
- The unexplained early interrupt is reported rather than hidden.
- Small items:
  - QA-Z5-2 (an over-general sentence).
  - QA-Z5-8 (an extrapolation without a label).
  - The heading uses "[Evidence, observed]", although the plan's legend defines [Evidence] as "read, not run". "Observed" makes the meaning clear enough; optionally use the CLAUDE.md term "Validated" after this QA record, if the owner agrees.

## 6. DEV's open questions: QA recommendation

- **Q-Z1 ("Empty reply from server"):** **add it to the network patterns in slice 4.** It is a connection closed before any response. Today it is unclassified, and both classes fail closed with the same per-repository action; only the detail changes. It changes the ADR-0006 7a table, so it needs the owner's approval (D-036 safeguard 3: record the git version in the pattern test).
- **Q-Z2 (close by a person):** `ClosePseudoConsole` and a classic conhost `WM_CLOSE` give a real `CTRL_CLOSE_EVENT`. That is enough for the automated part. **Recommend** one manual step in the slice 8 procedure, run by the owner: close the Windows Terminal tab during a copy, then check that no git process remains and what is left in the destination. It is cheap, and the spike shows that a `WM_CLOSE` to a pseudo-console window does nothing, so how the terminal closes a tab matters.
- **Q-Z3 (non-ASCII boundary):** **yes**, see QA-Z5-4. The unit is now observed: UTF-8 bytes.
- **Q-Z4 (`ErrDot` message):** it is safe as it is. A hint is optional. If the PO wants one: "a git.exe in the current folder is never used; run RepOps from another folder or install git". The message must never suggest running that file. Low priority; spec text for the PO.

## 7. Can slice 4 proceed on this basis?

**Yes**, after the owner's go-ahead for slice 4 (D-065).
- D-4 (a) is confirmed with real git: suspended start, job before resume, kill-on-close, nested jobs, no inheritance, cleanup on failure.
- D-5 values are unchanged.
- The copier design of plan 5.3 to 5.5 needs no redesign.

Slice 4 must include QA-Z5-1 (wait for an empty job) and avoid the over-general reading of QA-Z5-2. QA-Z5-5, -6, -7 and -10 are slice 4 test and classifier suggestions that QA will look for.

## Limits of this validation

- One full run, on one machine, from a Git Bash session that is not in a job. No real CI or terminal job, no classic `cmd.exe` session started by a person, no key press by a person, no Windows Terminal tab closed by a person.
- Ownership was simulated with git's own switch. A real foreign owner, network and FAT drives, and an elevated run were not tested.
- E-Q2 tested git's path check, not a complete clone at a non-ASCII 220-byte path.
- No Linux or macOS. No GitHub server behavior (keepalives, empty reference lists).
- None of this validates UC-05 behavior. It validates the plan's assumptions for slice 4.

## Agent summary

- Agent: QA
- Issue: #14 (UC-05), step zero
- Objective: independently validate the git process spike and plan section 10.0.1.
- Result: **APPROVE**. Every recorded result reproduced, and the fixtures are real and identical. No credential in any form. Ten non-blocking findings (QA-Z5-1..QA-Z5-10); QA-Z5-1 and QA-Z5-2 are required inputs for slice 4.
- Files changed: `docs/qa/validation-uc-05-step0.md` (new). No commit, push, board or Issue change.
- Evidence: full spike rebuild and run; E-Q1 (ownership of the restore and re-publish lines), E-Q2 (non-ASCII 220-byte boundary), E-Q3 (credential search), E-Q4 (leftovers); spike `gofmt`, `go vet` (Windows and Linux) and `go mod verify`; main module `go test -count=1 ./...`, `go vet ./...` and `gofmt`, all passing.
- Limitations: see "Limits of this validation".
- Blockers: none.
- Recommended next action: the owner decides Q-Z1 (ADR-0006 7a table) and Q-Z2 (a manual tab-close step in slice 8). The PO and owner decide on QA-Z5-3 (restore line and ownership). DEV corrects the two wording items (QA-Z5-2, QA-Z5-8) when committing; optional, not a condition of this approval. Then the owner's go-ahead for slice 4.
