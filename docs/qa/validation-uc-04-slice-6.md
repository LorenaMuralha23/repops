# QA Validation: UC-04 Slice 6 (manual harness, child-process tests, live-run preparation)

> **Status:** QA validation, 2026-12-10. Issue [#13](https://github.com/LorenaMuralha23/repops/issues/13).
> **Under test:** uncommitted working tree on branch `feat/13-slice6-harness` on top of `7de9b19`: new `internal/cli/visibilityharness_test.go`, `visibilitychild_windows_test.go`, `visibilitychild_unix_test.go`, `visibilitychild_other_test.go`, `docs/qa/manual-uc-04-ac-24-ac-25.md`, `docs/qa/live-prep-uc-04-ac-23.md`; changed `internal/cli/selectharness_test.go` (the `TestMain` gates), `visibilitycli_harness_test.go`, `visibility_test.go`, `commands.go` (help text), `README.md`.
> **Checked against:** [UC-04 plan](../architecture/plans/uc-04-implementation-plan.md) §9 (slice 6 row), §9.0.1, §9.1 points 1 and 5, §10.1 to §10.3, §14, §14.1, §18, D-9; [UC-04 spec](../specs/uc-04-change-visibility.md) §7 (live procedure L0 to L3 and L5 to L8, manual steps A and B), AC-13, AC-23, AC-24 (with the D-062 observations and step 9), AC-25 (B1 to B4), AC-26, S-11, OQ-4, OQ-8, H-1 to H-3, §10; [slice 5 validation](validation-uc-04-slice-5.md) carry-forward; [step zero validation](validation-uc-04-step0.md); [decisions](../decisions.md) D-060 to D-062.
> **Environment:** Windows 11, go1.27.4 windows/amd64 (`GOTOOLCHAIN=local`), no C compiler (no `-race`), no WSL, no Docker. New consoles on this machine open as pseudo consoles (ConPTY), as in step zero; no classic conhost window was driven. All extra programs, mutants and console runs ran in scratch folders outside the repository; QA modified nothing in the repository except this file. **No GitHub call, no production binary run against GitHub, no real credential, no keychain, no live step of the live-run document.**

## 1. Verdict

**REJECT**, for one blocking finding that is small to fix: the closed-pipe step B3 of the owner's manual procedure cannot work as written (QA-U6-1). With the `b3.cmd` given there, the harness always refuses to start ("needs an interactive terminal") and the "harness exit code" line never shows the number. I found a replacement and ran it: the expected B3 result appears, with exit `3`.

Everything else holds. The harness cannot reach GitHub or the keychain in any configuration, because the test binary does not link that code at all. I drove the fixture, the stateful fake, the delay and the summary through the real harness in a console window that I started myself, for every scripted step of AC-24 and AC-25 except B4. The child-process tests pass five times in a row and cannot pass silently. QA-U5-1, U5-2, U5-4 and U5-6 are closed. The live-run document matches spec §7 and its operation totals are correct. Section 9 lists eleven non-blocking findings and the answers the owner needs to give.

## 2. Commands and results

| Command | Result |
|---|---|
| `gofmt -l .` | empty |
| `go vet ./...` with `GOOS` windows, linux, darwin; `GOOS=freebsd go vet ./internal/cli` | clean |
| `GOOS=linux` and `GOOS=darwin go test -c ./internal/cli` | both compile (the Unix child file and the `!windows` stub build) |
| `go build ./cmd/repops` | ok |
| `go test -count=1 ./...` | every package `ok` (`internal/cli` about 72 s) |
| `go test -count=5 -v -run 'TestVisibilityChild\|TestVisibilityHarness\|TestHarnessRepository\|TestPauseAfterPreview\|TestProductionCommandsPass\|TestVisibilitySignalSeenOnly\|TestVisibilityZeroEligible' ./internal/cli` | `ok`; 5 of 5 passes for each of the four `TestVisibilityChildCtrlBreak` subtests (a console was present, so nothing was skipped), `TestVisibilityChildClosedStandardError`, `TestVisibilityChildCompletes`, the harness and fake tests; the two entry-point placeholders skip as designed |
| `go.mod`, `go.sum` | unchanged (`git diff --quiet HEAD`) |
| `go list -deps -test ./internal/cli` | no `internal/adapters/github`, no `internal/adapters/keychain`, no `go-keyring`, no `net/http`, no `crypto/tls`. `net` is linked only through `golang.org/x/sys/windows` |
| Strings in the built harness binary | 0 occurrences of `api.github.com`, `zalando`, `CredReadW`/`CredWriteW` |
| `TestMain` in package `cli` | one (`selectharness_test.go:70`), as QA-P4-6 requires |
| `os.Exit` in non-test code (main module) | only `cmd/repops/main.go:26`; in tests only inside that `TestMain` |
| Hidden characters (the 11 changed or new files, code and docs, scanned byte by byte for anything outside printable ASCII) | only U+00A7 and the existing U+2014 in the README; no Cc other than line ends, no Cf, Zl or Zp. The hostile name is built from `hESC`, `hBEL` and `hRLO` constants; the docs describe it in words |
| Secrets and personal paths | none: no token shape, no user folder, no drive path. Both documents use `$env:TEMP` and `%TEMP%`; the only account name is the public machine account `yeahOkLu23` |

## 3. The harness (plan §10.1, D-9)

**It cannot reach GitHub or the keychain.**

- *Structure.* The test binary of `internal/cli` links no GitHub adapter, no keychain adapter, no HTTP or TLS client (section 2). `productionDeps` lives in `cmd/repops` and is not linked. `runVisibilityHarness` builds `Deps` from `listedAs` (the fake store and the fake `GitHubGateway`) and `newHarnessRepository`. No configuration can fall back to a real client, because no real client exists in that binary. This is stronger than a network-blocked run, so I did not run one.
- *Gates.* The gates sit in the single `TestMain`, before `m.Run`, in this order: argv helper, batch child, select child, visibility child, visibility harness, select harness. With `REPOPS_VISIBILITY_HARNESS=1`, the harness runs whatever `-test.run` says. With any other value, or with the variable unset, `-test.run=TestVisibilityHarness` reaches only the skip placeholder (`PASS`). An unknown `REPOPS_VISIBILITY_CHILD` scenario exits `2`. An invalid delay exits `2` before anything else runs. I checked the worst case too: the binary run with no variable and no `-test.run` runs the package tests. Those tests link no network or keychain code either.
- *Files.* No file appeared in the working folder in any of my console runs, with `TEA_DEBUG=true` and `TEA_TRACE=trace.log` set (section 4). `TestVisibilityHarnessRefusesWithoutTerminal` checks the same.

**The fixture matches the manual document.** It has 13 entries: `priv-1`, `priv-2-medium`, `priv-3-a-somewhat-longer-name`, `priv-4`, `priv-5-xy`, `priv-6`, the hostile name (ESC OSC title, BEL, U+202E, ESC `[2J`), a 100-character name, `pub-1` to `pub-3`, a private fork and a private archived repository. The order under the filter `priv` is the one the document's key sequences rely on. In my runs, Down six times from `priv-1` reaches the hostile name and once more the long name. The skip reasons in the document's table match `plan.Skip`: the visibility check comes first, then fork, then archived.

**The stateful fake** answers like the REST API: lower-case visibility, `private` present. `PATCH` changes the state and answers 200 with it. Like the adapter, it returns `ctx.Err()` on a done context and `NotSent` for an invalid target. Its summary sanitizes names. In B1 run 4 and B2, the summary's change count matched the report.

**DEV decision 1 (the delay): accepted.** The delay pauses after the preview write and before the discard, so keys typed in that window are flushed. That is exactly the window AC-24 step 6 needs. I injected three Enters and `3`, Enter during the pause. The prompt then waited, and `2` cancelled with exit `4` and 0 change requests. The re-check `GET` waits on the run context, so a Ctrl+C during it ends it as `failed` "interrupted" (B1 run 3: exit `1`, 0 change requests). The `PATCH` waits on the executor's detached context and finishes (B1 run 4: the "Waiting for the change request that was already sent" notice, 1 change, exit `3`). This is the AC-28 behavior of the real adapter, so the slowed harness stays faithful. Spec §7 B allows a slower fake (P-4). The "keep it at 5s or less" advice is right: the executor gives a change request 30 s, and the allowed maximum is 1 minute.

**DEV decision 2 (the summary on standard error after the command): accepted.** It carries a distinct `[harness]` prefix and comes after RepOps' own output. It is the "harness shows no PATCH" evidence of step 2, and the document says it is lost in B3. (Nit: "1 change requests".)

**DEV decision 3 (the hostile name can be changed in the fake): accepted.** It is the only way B2 can show the hostile name in the report's "Succeeded" list as visible escapes. In production the allowlist would refuse such a name before any connection (AC-19), and GitHub names are ASCII anyway. The manual document should say this, so the owner does not read it as production behavior (QA-U6-7).

## 4. The harness run in a console I started (no human)

I wrote a throwaway driver in a scratch folder (Go standard library only, same technique as the step zero spike). Each scenario starts in a new console window. The driver clears the inherited ignore-Ctrl+C flag and starts the harness with `CONIN$` and `CONOUT$` as standard input and output, so the production terminal check passes on a real console. Standard error goes to a file. The driver then sets the ignore flag for itself only, injects key events with `WriteConsoleInput`, and sends Ctrl+C as `GenerateConsoleCtrlEvent(CTRL_C_EVENT, 0)` to the whole console. That is the path a typed Ctrl+C takes; Ctrl+Break is not used here. At the end it reads the screen buffer back. The harness binary was built as the document says (`go test -c`).

| Scenario (manual step) | Exit | Summary (fake requests) | Observed |
|---|---|---|---|
| A1 + A2: A1 set, `public`, `2` | 4 | 0 reads, 0 changes | the preview lists `octo-user/priv-1`, the hostile name as `priv-hostile-\x1b]0;PWNED\x07\u202eevil\x1b[2J` (visible escapes), the full 100-character name, each "(now private)"; four warnings, the second naming Actions history and logs; the prompt names 3; "cancelled; nothing was changed" |
| A3: Ctrl+C at the confirmation | 4 | 0, 0 | cancel at once, no extra key |
| A4: Ctrl+C at the target prompt | 4 | 0, 0 | same |
| A5 public: `public` CR `3` CR injected as one block | 4 | 0, 0 | the preview shows; the confirmation still waits 1.5 s later; Enter cancels |
| A5 private: `private` CR `y` CR as one block | 4 | 0, 0 | the private preview; the `[y/N]` prompt waits; Enter cancels |
| A6: delay 5s; 3 Enters and `3` CR during the pause | 4 | 0, 0 | preview at 0.96 s, prompt at 5.93 s, the prompt waits, `2` cancels |
| A7: `pub-1`, `pub-2`, `private`, `y` | 0 | 2, 2 | `[1/2]`, `[2/2]` on standard error; "Succeeded (2)", totals |
| A8: `priv-1`, `priv-4`, `private` | 0 | 0, 0 | "Skipped (2)", the zero-eligible line, no prompt |
| A9: Ctrl+Z, Enter at the target prompt; then at the confirmation | 4, 4 | 0, 0 | cancel (end of input) |
| (i) `abc` typed at the confirmation, then Ctrl+C | 4 | 0, 0 | cancel; whether `abc` reaches a shell cannot be seen without a shell (owner's observation) |
| (iii) 5,000 spaces + `public` CR at the target prompt | 4 | 0, 0 | "target must be public or private", the prompt again, waiting; Enter cancels |
| (iii) 5,000 spaces + `3` CR at the confirmation | 4 | 0, 0 | cancel |
| B1 run 1: six, Ctrl+C after `[2/6]` | 3 | 2, 2 | the stopping notice after `[2/6]`; "Stopped: interrupted", Succeeded (2), Not executed (4) "interrupted" |
| B1 run 2: the same, Ctrl+C twice 100 ms apart | 3 | 2, 2 | one stopping notice only |
| B1 run 3: delay 5s, Ctrl+C 1 s into the first re-check | 1 | 0, 0 | `priv-1` Failed "interrupted", Not executed (5), exit 1 (interrupt before any success) |
| B1 run 4: delay 5s, Ctrl+C 7 s after `[1/6]` | 3 | 1, 1 | the notice with "Waiting for the change request that was already sent to finish."; Succeeded (1), Not executed (5) |
| B2: all eight | 0 | 8, 8 | "Succeeded (8)", the hostile name escaped, the 100-character name complete in the report (the preview wraps it at the window edge, RepOps does not cut it), totals |
| B3 as written (`b3.cmd \| (set /p L=)`) | **refused** | not visible | the screen shows only `harness exit code` with no number (QA-U6-1) |
| B3 corrected (swap redirection, see QA-U6-1) | 3 | not visible (in the closed pipe) | "Stopped: output failed", Succeeded (1), Not executed (not started) (5) "output failed", no crash text, `harness exit code 3` |

Limits: injected key events are not a human typing or a terminal paste (the injected block is in the buffer when the line is read, step zero QA-S0-5). The console was ConPTY, not classic conhost. Nothing here replaces the owner's AC-24 or AC-25 run; it shows that the document's expected results are what the harness does.

## 5. Child-process tests (plan §9.1 points 1 and 5, §10.2)

- `TestVisibilityChildCtrlBreak` covers four states with a real `CTRL_BREAK_EVENT` sent to the child's own process group: the view, the target prompt, the confirmation prompt, and after the accepted answer. 20 of 20 passed (`-count=5`). It **cannot pass silently**. A signal that never arrives leaves the child waiting, and the watchdog fails the test. In the batch state the batch would complete with exit `0`, which fails the exit `3` assertion. If clearing the flag fails, the child exits `2`, and the test fails on the exit code. The only non-failure exits are the skips without a console or when `GenerateConsoleCtrlEvent` fails, and both say "not verified" (AC-13 allows this).
- **DEV decision 4 (Windows applies the inherited flag to Ctrl+C only): correct, and the test keeps its value.** `CREATE_NEW_PROCESS_GROUP` disables Ctrl+C in the new group, never Ctrl+Break. My mutant that removes the clearing survives (H12), and that mutant is equivalent for this test. The clearing is defense in depth. It meets D-062 item 5 and plan §9.1 point 5, which allows the group path. What the test proves is the Ctrl+Break path through `SignalContext` into each state's exit code. It does not prove a real Ctrl+C: `CTRL_C_EVENT` cannot target one group, so it would hit the test runner. My console runs above cover Ctrl+C, and the owner's AC-24 run covers it too (QA-U6-9).
- `TestVisibilityChildClosedStandardError`: 5 of 5. The read end is closed after the first line, the next progress write fails, and the report shows "Stopped: output failed" with exit `3` and no crash text. This is the automated half of B3 (OQ-8).
- `TestVisibilityChildCompletes` is the control run for the mechanism: the view reads its private reader, the prompts read the pipe, and the summary appears. Mutant H13 (the view on the prompts' input) is killed.
- Unix: `TestVisibilityChildSignals` (SIGINT and SIGTERM in the four states) compiles and vets for linux and darwin. It runs only under CI (AC-26).

## 6. Slice 5 carry-forward (QA-U5-1, 2, 4, 6)

| Item | Status |
|---|---|
| QA-U5-1: discard at the zero-eligible ending | closed: `TestVisibilityZeroEligible` asserts 2 discards; mutant M29 is now **killed** |
| QA-U5-2: post-answer `ctx` check | closed: `TestVisibilitySignalSeenOnlyAfterTheAnswerCancels`, where `Err()` turns non-nil with the second line and `Done()` never closes; mutant M27 is now **killed** |
| QA-U5-4: production table passes the zero configuration | closed for the pattern it targets: the AST test kills M24a (`visibilityTestConfig{batch: nil}`), M24b (`viewTestConfig{sized: true}`) and M24c (a named variable). Limit: a production command that calls `runVisibility` or `runSelect` directly is outside it (QA-U6-8) |
| QA-U5-6: wording | closed. The help and the README now separate the confirmation ("any other answer, Ctrl+C or end of input cancels") from the target prompt ("a mistyped answer is asked again; an empty answer, Ctrl+C or end of input cancels"), as spec §4.2 and §4.6 say. The README type-ahead sentence is now spec §10's general wording (input after the clear and before the prompt is read is taken as the answer). The text stays honest: offline only, Windows only, manual and live checks pending |

## 7. The owner documents

### 7.1 Manual procedure (`manual-uc-04-ac-24-ac-25.md`)

Complete against spec §7: steps 1 to 9 (step 9 as observation), the three D-062 observations (i) to (iii), and B1 to B4 with B3 reduced by OQ-8. Every key sequence I could script matched what the harness did (section 4). It works for PowerShell and cmd: the quoted `-test.run` for Windows PowerShell 5.1, `$LASTEXITCODE` and `%ERRORLEVEL%`, the delay on and off in both shells. It names Windows Terminal, PowerShell in conhost and cmd in conhost, asks the owner to record the actual host, and offers the optional classic-console repeat. It says what to record, and it contains no personal path or secret.

- **B3 is not executable as written (QA-U6-1, blocking).** Details and the fix are in section 9.
- **B4 (DEV open question 2).** The spec's "re-run `repops list` on the harness" means nothing for an in-memory fake: every run starts from the fixture. DEV replaces it with "no harness process left", which checks a different, still useful property. B4 is an observation, not a pass criterion (spec §10, OQ-8), so I recommend accepting the replacement. The PO should add a note to the spec's B4, since the spec is the PO's to change. Optional improvement: run B4 with standard error sent to a file in the temp folder (`2> b4.txt`). If the process got to the end after the close event, the harness summary shows how many change requests were made, which is the closest equivalent of the spec's check. The cost is that the progress lines are no longer on screen (QA-U6-5).
- Smaller points: QA-U6-6 (Windows Terminal's multi-line paste warning; how to paste in conhost), QA-U6-7 (the hostile name in production), QA-U6-12 (the key presses for step 8).

### 7.2 Live-run preparation (`live-prep-uc-04-ac-23.md`)

- **Status:** "Proposed, not approved, not run. Nothing in this document may be executed until the owner approves this exact operation list", and DEV and QA never run it. Clear.
- **Matches spec §7:** L0, L1, L2 (at least 60 s after L1), L3, L5, L6, L7, L8, with **L4 left out**. Each expected result matches the spec, including the zero-eligible L5 and the wrong-number L6. Machine account `yeahOkLu23` only. The personal account is never named, and its only use is a read-only check that the fixture names do not exist there. Archived and fork fixtures are not used.
- **My own count of GitHub writes:** 5 `PATCH` by RepOps (L1 2, L2 2, L3 1, and none in L5, L6 or L7), 3 fixture creations, 1 authorization grant at L0, 1 revocation at L8, and 0 or 3 optional deletions at L8. This agrees with the document. One addition for completeness: a `login` on an account where RepOps is already authorized still issues a new token pair, which falls under the same "1 grant" line.
- **Safeguards:** browser account check (before the fixtures, before L0 approval, before L1); L1 right after L0 in the same window, with no other RepOps command between; unique fixture names, and if the view shows anything unexpected, Esc and stop; an unauthenticated `GET` after each write step; `repo` only (stop if `delete_repo` is listed); revocation; no secrets in the evidence; a stop rule. All present.
- **Fixture names** `repops-e2e-vis-a`, `-b`, `-c` are unique to their purpose and harmless (empty, no description).
- **Tokens:** none in the document and none requested ("no `GH_TOKEN` or similar is needed").
- **Inaccuracies (non-blocking):** the table has 15 unauthenticated requests (5 checks of 3), and the document says "about 21". `curl.exe` reads a `.curlrc` if one exists, which could add a header; `-q` as the first argument rules that out (QA-U6-3, QA-U6-4).
- **H-2 (DEV open question 3).** DEV is right. With the shipped binary, a 200 that lacks `visibility` triggers a state-check `GET`, and when that `GET` shows the target the outcome is the same `succeeded`. So L1's spec expectation "the real 200 body carried `visibility`" cannot be observed. The options and my recommendation are in section 10. The owner has to decide before approving the list, because AC-23 passes only if "every step's expected result" is observed (QA-U6-2).

## 8. Mutants (scratch copy, `go test -count=1 -run 'TestVisibility|TestHarness|TestPauseAfterPreview|TestProductionCommands' ./internal/cli`)

| Mutant | Result |
|---|---|
| M27: the post-answer `ctx` check in `askConfirmation` removed | **killed** (`TestVisibilitySignalSeenOnlyAfterTheAnswerCancels`) |
| M29: no discard at the zero-eligible ending | **killed** (`TestVisibilityZeroEligible`, 3 subtests) |
| M24a: `visibilityCommand(deps, visibilityTestConfig{batch: nil})` in the production table | **killed** (AST test) |
| M24b: `selectCommand(deps, viewTestConfig{sized: true})` | **killed** (AST test) |
| M24c: the zero configuration passed through a package variable | **killed** (AST test) |
| M24d: `visibilityCommand` passes a hooked configuration to `runVisibility` directly | killed by behavior tests only, not by the AST test (QA-U6-8) |
| H1: the fake re-check ignores the delay | **killed** (`TestHarnessRepositoryDelay`) |
| H2: the fake change request waits on `context.Background()` | **killed** (same) |
| H3: the change request does not update the state | **killed** (`TestHarnessRepositoryIsStateful`, `...Delay`) |
| H4: the summary prints raw names | **killed** (`...IsStateful`, no hidden rune) |
| H5: the pause on every write | **killed** (`TestPauseAfterPreview`) |
| H6: no pause | **killed** (same) |
| H7: the visibility harness gate removed from `TestMain` | **killed** (`TestVisibilityHarnessRefusesWithoutTerminal`, both subtests) |
| H8: the harness uses an always-interactive terminal instead of `OSTerminal()` | **killed** (same, "no terminal") |
| H9: an invalid delay ignored | **killed** (same, "invalid delay") |
| H10: no summary after the harness run | **killed** (same) |
| H11: no `NotSent` for an invalid target in the fake | **killed** (`...IsStateful`) |
| H12: the child does not clear the ignore-Ctrl+C flag | **survived**, equivalent for Ctrl+Break (section 5) |
| H13: the child's view reads the prompts' input instead of its private reader | **killed** (`TestVisibilityChildCtrlBreak` hangs at the prompts, watchdog) |
| H14: the child uses a plain cancel context instead of `SignalContext` | **killed** (`TestVisibilityChildCtrlBreak`: the default handler ends the child) |
| H15: no summary in the child | **killed** (exact standard error assertions) |
| H16: the pause before the preview write instead of after | **killed** (`TestPauseAfterPreview`, failed-write case) |
| H17: the fake re-check waits on `context.Background()` (B1 run 3 would turn into a success) | **killed** (`TestHarnessRepositoryDelay`) |
| H18: the harness uses a plain cancel context instead of `SignalContext` | **survived** (QA-U6-11) |
| H19: the pause uses `context.Background()` (Ctrl+C would not end it) | **survived** (QA-U6-11) |
| H20: the harness passes delay 0 to its fake (B1 runs 3 and 4 would lose their window) | **survived** (QA-U6-11) |
| H21: the fake counts a read on every change | **killed** (`TestVisibilityChildCompletes`, `...IsStateful`) |
| H22: the child's discard is a no-op | **survived**, equivalent: the child's input is a pipe, where the Windows discard does nothing |

**B1 survivor judgment.** H18, H19 and H20 are the process-level wiring of the harness that steps B1 and A6 depend on. No automated test sees them because the harness runs only from `TestMain`, and the only automated run of the harness process is the "no terminal" refusal. Each survivor would change what the owner sees: no Ctrl+C handling at all (H18), a pause that Ctrl+C cannot end (H19), or B1 runs 3 and 4 without their window (H20). The current code is right: my console runs of A6 and B1 runs 1 to 4 behaved as the document expects (section 4). I accept the survivors for a test tool. If DEV wants to close them, the guard to add is a delayed child scenario with Ctrl+Break during the re-check (expect exit `1`, 0 change requests) (QA-U6-11).

## 9. Findings

- **QA-U6-1 (blocking). Manual step B3 cannot work as written.** There are two defects in `b3.cmd` (manual document §2 and §5 B3), both reproduced:
  1. `... 2>&1 >CON` opens `CON` for writing only. RepOps' terminal check needs a console handle that `GetConsoleMode` accepts, and this one is refused, so the harness always stops with "this command needs an interactive terminal" (exit `1`). I captured the message by sending standard error to a file in a diagnostic variant. In the real step the message goes into the pipe, so the owner would see nothing.
  2. `echo harness exit code %ERRORLEVEL%>CON`: cmd expands `%ERRORLEVEL%` first, so the line becomes for example `echo harness exit code 3>CON`, and `3>` is read as a redirection of handle 3. The number disappears. I reproduced this outside the console too: a script after `cmd /c exit 3` printed `harness exit code ` with no digit.

  **Fix (verified, section 4):** in `b3.cmd`, use `.\repops-visibility-harness.exe -test.run=TestVisibilityHarness 3>&1 1>&2 2>&3`, which swaps the handles so standard output is the console's inherited standard-error handle and standard error is the pipe. Then use `>CON echo harness exit code %ERRORLEVEL%`. The step should also call `.\b3.cmd` rather than `b3.cmd`: when `NoDefaultCurrentDirectoryInExePath` is set, cmd does not look in the current folder (it is set in my tool environment, and an ordinary shell normally does not set it). With the fix I got "Stopped: output failed", "Succeeded (1)", "Not executed (not started) (5)", no crash text and `harness exit code 3`. One observation for the document: in my ConPTY window the selection view rendered as raw text inside this pipeline (it rendered normally with the same redirection and no pipe), but the keys still worked. The document should tell the owner that the view may look broken in B3, and that typing the "select the six" keys blind is fine. QA re-verifies the corrected step before approval.
- **QA-U6-2 (owner decision before AC-23; not a DEV defect).** H-2 cannot be observed with the shipped binary (section 7.2), but spec AC-23 L1 lists it as an expected result. Options are in section 10.
- **QA-U6-3 (non-blocking).** In the live-prep document, the request count "about 21" should be 15 (5 checks of 3 requests), still far below 60 per hour.
- **QA-U6-4 (non-blocking).** Use `curl.exe -q -s -o NUL -w "%{http_code}" ...` so that no `.curlrc` can add a header. This makes "sends no token" true by construction.
- **QA-U6-5 (non-blocking).** B4: accept DEV's replacement as an observation. The PO notes it in spec B4. The optional standard-error-to-file variant is in section 7.1.
- **QA-U6-6 (non-blocking).** In the manual document, step 5 and observation (iii): Windows Terminal may ask before pasting several lines (`multiLinePasteWarning`). Say to accept the dialog and record it. Also say how to paste in conhost (right-click or Ctrl+V).
- **QA-U6-7 (non-blocking).** In the manual document's fixture table, add that the real client would refuse the hostile name before any request (AC-19). The fake accepts it only so the report can show it.
- **QA-U6-8 (non-blocking).** `TestProductionCommandsPassTheZeroTestConfiguration` checks only calls of `visibilityCommand` and `selectCommand`. A production command that calls `runVisibility` or `runSelect` directly with a hooked configuration is outside it: my blunt variant M24d is killed only by behavior tests, and an inert hook would survive. Keep "no test configuration in production code" as an AC-22 review rule.
- **QA-U6-9 (non-blocking, recorded).** The Ctrl+Break child proves Ctrl+Break only. Real Ctrl+C rests on the owner's AC-24 run and on my console runs. The flag clearing is defense in depth (H12 is equivalent). A `GenerateConsoleCtrlEvent` failure with a console present is a skip, not a failure. That is acceptable under AC-13's "not verified" rule, but the skip line must be read in the evidence.
- **QA-U6-10 (non-blocking, hygiene).** `selfCommand` removes inherited `REPOPS_SELECT_*` variables but not `REPOPS_VISIBILITY_*`. It is harmless today: explicit values are appended later and win, and the child ignores the delay. Removing both families would make child environments independent of the developer's shell.
- **QA-U6-11 (non-blocking; the B1 survivors).** No automated test checks the harness's own process-level wiring: `SignalContext` in `runVisibilityHarness`, the run context of the pause, and the delay passed to the fake. Those mutants survive (section 8). I judge this acceptable. They are wiring of a test tool, the unit tests of the fake and the pause kill the behavior they depend on, and my console runs B1 runs 1 to 4 and A6 exercised exactly this wiring with the expected results. If DEV wants a guard, a child scenario with a delay and a Ctrl+Break during the re-check (expect exit `1`) would kill them.
- **QA-U6-12 (nit).** In the manual document, step 8 should give the keys (`priv`, Space, Down three times, Space, Enter), as the other steps do.

## 10. For the owner (answers to DEV's open questions, with recommendations)

I received DEV's open questions through the orchestrator's summary, not their full text. Questions 2 and 3 are explicit in the documents. For 1, 4 and 5 I give what the documents and this validation support, and the orchestrator should match them to DEV's wording.

1. **Q1 (the harness design choices, DEV decisions 1 to 4).** Recommendation: accept all four (section 3 and section 5).
2. **Q2 (B4: `repops list` on the harness is impossible).** Recommendation: accept the replacement as an observation, and the PO adds a one-line note to spec B4. Optionally use the standard-error-to-file variant (QA-U6-5).
3. **Q3 (H-2 cannot be decided with the shipped binary).** Options:
   - (a) The PO amends AC-23 L1 to "both `succeeded`, and the independent check shows both public". H-2 stays a Hypothesis, checked only indirectly: a `succeeded` means either the 200 carried the target or the state check showed it.
   - (b) Run L1 with an instrumented, non-shipped build that logs response bodies. This adds a binary that is not the one under test and real writes from test code.
   - (c) The owner sends a manual authenticated `PATCH` with `curl`. This needs a token in the shell, which the rules forbid.
   - (d) An intercepting HTTPS proxy. This means trusting a local CA, a security risk.

   **Recommendation: (a).** (b) to (d) add risk for no safety gain, because the design already treats a 200 without the target as ambiguous and never as success.
4. **Q4.** If it concerns the Unix child tests or `-race`: they wait for CI (AC-26, D-025). Nothing more can be done locally; compile and vet are clean.
5. **Q5 (live-prep).** Approve the operation list only after QA-U6-3 and QA-U6-4 are applied and Q3 is decided. State in the approval whether the fixtures are kept or deleted at L8. I lean to deleting them, so that no `repops-e2e-*` repository lingers on the machine account, but that is the owner's choice.

## 11. Limitations (not validated)

- Real human typing, a real paste, real Ctrl+C from the keyboard, a classic conhost window, Windows Terminal's paste handling, and what a shell receives after the cancel (observations i and ii) remain the owner's AC-24 and AC-25 run.
- The view rendering inside the B3 pipeline was seen in ConPTY only.
- Unix child tests, SIGPIPE and `-race`: CI only (AC-26).
- AC-23: nothing live was run or can be claimed. QA has not confirmed the pre-run checklist, which needs the owner's approval of the exact list first.

## 12. Before #13 can close

1. DEV fixes QA-U6-1 (and, if wanted, QA-U6-3, U6-4, U6-6, U6-7, U6-12). QA re-verifies the B3 commands in a console, then approves slice 6. Commit and PR follow under the D-061 standing authorization; the merge is the owner's.
2. The owner decides Q3 (H-2). The PO writes the AC-23 L1 wording and the B4 note if the owner accepts them.
3. **AC-24 and AC-25 (manual, owner):** the procedure in the three terminals, with evidence on #13.
4. **AC-23 (live, owner):** approval of the exact operation list (with the fixtures and the L8 choice), then QA confirms the pre-run checklist, then the owner runs L0 to L3 and L5 to L8 with the independent checks, with evidence on #13.
5. **AC-26 (CI):** waits for the separate CI authorization (#40). Until then Windows only (D-025): the Unix child tests (`TestVisibilityChildSignals`, closed standard error with EPIPE rather than SIGPIPE), `-race`, and the UC-06 section 10 item 3.
6. **Re-verification list** (spec §7 map, plan §14.1), to be ticked by the live and manual runs:
   - FR-03 and FR-32 (L0, L7);
   - FR-33 (L0 to L2, no `delete_repo`);
   - FR-28 to FR-31 and FR-35 on the success path (L1 to L3);
   - FR-34, H-1 (L1);
   - FR-39 (L5);
   - declined confirmation gives exit `4` (L6, AC-24);
   - the real closed pipe (B3, standard error only);
   - the owner's look at the report (B2);
   - Ctrl+C in a real terminal, type-ahead and paste (AC-24, AC-25).

## 13. Re-check after the DEV fixes (2026-12-10)

Same branch, still uncommitted. No GitHub call, no keychain, no live step; QA changed only this file.

**Verdict: APPROVE.** QA-U6-1 is resolved. No new blocking finding.

| Check | Result |
|---|---|
| QA-U6-1, B3 | `b3.cmd` recreated exactly from the manual document §2 (`... 3>&1 1>&2 2>&3`, then `>CON echo harness exit code %ERRORLEVEL%`) next to a fresh `go test -c` harness, and run as the document says, `.\b3.cmd \| (set /p L=)`, in a console I started (same driver as section 4), twice. Both runs: the view, the prompts and "type 6 to confirm" appeared; the report says "Stopped: output failed", Succeeded (1) `priv-1`, Not executed (not started) (5) with reason "output failed"; no crash or panic text; the console line is `harness exit code 3`; the folder held only the harness and `b3.cmd` afterwards. The raw-rendering warning is in B3 (the view "may be drawn as raw text ... type the keys as written"); in these two runs the view rendered normally, so the warning is a harmless "may". **Resolved** |
| QA-U6-3 | applied: live-prep safeguard 4 now says "uses 15 (5 checks of 3)", consistent with the table |
| QA-U6-4 | applied: `curl.exe -q -s -o NUL ...` in safeguard 4, with the explanation of `-q` (first argument, no `.curlrc`); the F-check row says `curl.exe -q` |
| QA-U6-6 | applied: step 5 says how to paste in Windows Terminal (Ctrl+V or right-click; accept and record the multi-line paste warning) and in conhost (right-click, or Ctrl+V where enabled); observation (iii) refers to it |
| QA-U6-7 | applied: the fixture row says such a name cannot exist on GitHub and that the real client would refuse it before any request (AC-19); the fake accepts it only for the display |
| QA-U6-10 | applied: `selfCommand` now drops inherited `REPOPS_SELECT_` and `REPOPS_VISIBILITY_` variables (`selectharness_test.go:402`) |
| QA-U6-12 | applied: step 8 gives the keys (`priv`, Space, Down three times, Space, Enter, `private`) |
| `gofmt -l .` | empty |
| `go vet ./...` windows, linux, darwin | clean |
| `go test -count=1 ./...` | every package `ok` |
| `go test -count=3` of the visibility and select child and harness tests | all pass 3 of 3, including the four `TestVisibilityChildCtrlBreak` states (console present, none skipped) and `TestVisibilityChildClosedStandardError` |
| `go.mod`, `go.sum` | unchanged |
| Hidden Unicode (12 files: code, both owner documents, this file, README) | non-ASCII only U+00A7 and the README's existing U+2014; no raw U+202E, no other Cf, Zl, Zp, BOM or CR. U+202E is written as text in the documents ("U+202E", `u202e`) |
| Secrets and personal paths | none |

**New finding.** QA-U6-13 (nit, non-blocking): the live-prep table rows 7, 9, 11 and 14 (the L1, L2, L3 and L6 checks) say `curl.exe` without `-q`. Safeguard 4, which they apply, has the full command, so the owner runs the right one. Writing `curl.exe -q` in those rows too would remove the ambiguity.

QA-U6-2 (the H-2 decision before AC-23), U6-5 (the B4 note in the spec), U6-8, U6-9 and U6-11 stay open as recorded; none of them blocks this slice. The checklist of section 12 is unchanged, except that step 1 is now done on the QA side.
