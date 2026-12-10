# QA Validation: UC-04 Slice 5 (command wiring, `repops visibility`)

> **Status:** QA validation, 2026-12-10. Issue [#13](https://github.com/LorenaMuralha23/repops/issues/13).
> **Under test:** uncommitted working tree on branch `feat/13-slice5-command`: new `internal/cli/visibility.go` and the tests `visibility_test.go`, `visibility_input_test.go`, `visibility_run_test.go`, `visibilitycli_harness_test.go`; changed `cmd/repops/main.go` and `main_test.go`, `internal/cli/{cli.go,commands.go,select.go,select_test.go,visibilitypreview.go}`, `README.md`, ADR-0005 item 3.
> **Checked against:** [UC-04 plan](../architecture/plans/uc-04-implementation-plan.md) §3, §7, §8, §9 (slice 5 row), §9.1, §14, §14.1, §18, D-1, D-2, D-6, D-8, SI-1, SI-7; [UC-04 spec](../specs/uc-04-change-visibility.md) S-1, S-9, §4.1, AC-01, 02, 03, 07 to 15, 20, 21, 22 and the manual AC-24 and AC-25; [slice 4](validation-uc-04-slice-4.md) and [slice 3](validation-uc-04-slice-3.md) carry-forward lists; [UC-06 slice 6](validation-uc-06-slice-6.md) section 10; ADR-0005, 0007, 0008.
> **Environment:** Windows 11, go1.27.4 windows/amd64, no C compiler (no `-race`), no WSL, no Docker, no real console driven by QA. All extra tests, mutants and stress runs ran in scratch copies of the module outside the repository; the repository was not modified by QA. No GitHub call, no real credential, no keychain: only fakes and a locally built binary used for help and usage text.

## 1. Verdict

**APPROVE.** No blocking finding. Eight non-blocking findings (QA-U5-1 to QA-U5-8), three points for the owner (section 9) and a carry-forward list (section 10).

The flow order, the `runBatch` call site, the exit codes and the signal rules match the plan and the spec, and I confirmed them with my own end-to-end scenarios through the dispatcher, not only the DEV tests. The gaps found are places where a required check can be removed without any test failing; each is small and has a concrete suggested test.

## 2. Commands and results

| Command | Result |
|---|---|
| `gofmt -l .` | empty |
| `go vet ./...` with `GOOS` windows, linux, darwin | clean (three runs) |
| `go test -count=1 ./...` | every package `ok` (`internal/cli` about 53 s) |
| `go test -count=5 -run 'TestVisibility\|TestTopHelp\|TestSelectHelp\|TestProductionDeps' ./internal/cli ./cmd/repops` | `ok` both |
| `go.mod`, `go.sum` | unchanged (`git diff` empty); no new module in `go list -deps ./cmd/repops` |
| `exec.Execute` callers in non-test code | one: `internal/cli/batch.go:70` (inside `runBatch`) |
| `Preview.Confirm` callers in non-test code | one: `askConfirmation`, `visibilitypreview.go:254`, reached once per run |
| `os.Exit` in non-test code | only `cmd/repops/main.go:26` (the other two matches are comments) |
| Test-only configuration | `visibilityTestConfig{}` appears in production code only in `commands.go:74`; no `Getenv` in `internal/cli` or `cmd` reaches it |
| Hidden characters | the 14 changed or new files re-decoded: no code point of category Cf, Cc (other than line ends), Zl or Zp; the only non-ASCII are U+00A7, U+00B7, U+2013, U+2014, U+2192 (ADR, README, comments). Hostile test strings are built from `rune` constants (`hRLO`, `hZWSP`, `hLS`, `hPS`, `hNEL`), never typed raw |
| Secrets and personal paths | none in the changed files; only the existing `gho_SENTINEL...` test sentinels; the module path contains the owner's public GitHub handle, as before |
| Built binary, offline only | `repops help` shows `visibility` in a table whose name column is 10 wide (aligned); `repops help visibility` and `repops visibility -h` exit 0; `repops visibility extra` exit 2 with the usage; `echo | repops visibility` exit 1 with the "needs an interactive terminal" message and no network use (terminal check precedes the guard) |

## 3. Item 1: flow order, call site, wiring

Read in code and then proved with tests.

| Check | Evidence |
|---|---|
| Order: repositories nil, terminal, guard, permission, listing, view, target, preview, confirmation, `runBatch` | `visibility.go` lines 44 to 91; `selectRepositoriesFor` keeps the order of `selectRepositories`, whose wrapper passes `auth.OpList` (UC-03 tests all pass unchanged, except the help line in section 6) |
| `deps.Repositories == nil` is exit 1, before the terminal check, guard or any request | `TestVisibilityWithoutRepositoriesIsAProgrammingError`; mutant M01 killed |
| `Confirm` once, only from `askConfirmation`; `runBatch` immediately after | read; no `ctx` check and no discard between `Confirm` and `batch(...)`; see QA-U5-3 for the one mutant that no test can see |
| No GitHub request between the end of the listing and the accepted confirmation | My test `QA_NoRequestBetweenListingAndConfirmation`: real view on its own private reader; after the view was on screen I recorded gateway calls (`GET /user`, one listing page), store loads and saves and repository calls; I then picked 2, typed `public`, waited for the confirmation prompt: the four counters were unchanged. After typing `2`, the real `runBatch` sent `GET r001, PATCH r001, GET r002, PATCH r002` and no other gateway call |
| Long stay before confirmation (S-9) | My test `QA_LongStayBeforeConfirmationRefreshes` (controlled clock): credential 1 h 5 s from expiry, 10 s at the confirmation prompt: zero gateway calls while waiting; after `2`, one refresh at the start of execution (UC-06 §4.2), all four repository requests use the renewed access token, neither renewed token appears in stdout or stderr |
| `EarlierAccess` empty, `Copier` nil, `GOOS` real, session = the guard's | `TestVisibilityBatchCallSite` (GOOS `freebsd`, non-default), `TestVisibilityBatchGetsTheGuardsRefreshedSession` (real guard refresh; session holds the renewed token). Mutants M05 (zero session), M06 (`EarlierAccess` set), M07 (`GOOS` literal) killed |
| `OnCredentials` | set inside `runBatch` (`batch.go:75`), unchanged by this slice; the real `runBatch` runs in `TestVisibilityEndToEnd`, `TestVisibilityExitStatusAfterTheConfirmation` ("a credential renewed ... cannot be saved") and my refresh test; no renewed token is shown |
| Redaction secrets of the preview (Q-2) | `[]string{r.Session.Access.Reveal()}`: the session's access token only. The refresh token is not known to the preview, so it is covered by the token shape only (`gh[opsur]_` and `github_pat_`, `core/text/redact.go`). Judgment: acceptable. A refresh token would have to appear in a repository name or description, which needs someone who already knows it; a non-shaped value of the session token is redacted by value (`TestVisibilityHostileTextAndSecretsNeverReachTheOutput`, mutant M09 killed). Q-2 stays an accepted, documented residual risk |
| Production wiring: one client as `Gateway` and `Repositories` | `main.go` `c := github.New()` passed twice; `TestProductionDepsUseOneClientForBothGitHubInterfaces` compares the two interface values; mutants M21 (`Repositories` nil) and M22 (a second `github.New()`) killed |

## 4. Item 2: exit codes and signals

| Scenario (through `run`, real selection view where the view is involved) | Result |
|---|---|
| Esc, Ctrl+C key in the view | exit 4, `cancelled`, no prompt read, no repository request (DEV test, and my re-run of the same path) |
| Signal before the view appears | exit 1 (D-046), per plan §8 |
| Signal in the view, at the target prompt, at a repeated target prompt, between the view and the first prompt, during the preview (eligible and zero eligible), at the confirmation prompt, arriving with the target answer, arriving with the confirmation answer | exit 4, one cancel message, nothing started (`TestVisibilitySignalAtEveryStateBeforeTheConfirmationIsExit4`, eight states) |
| Signal after the accepted answer | the batch's result, never 4 (`TestVisibilitySignalAfterTheAcceptedAnswerBelongsToTheBatch`; my interrupt-in-flight run below) |
| Declined confirmation | exit 4, no re-prompt, no report (`TestVisibilityWrongConfirmationCancelsAndStartsNothing`, 11 public and 9 private wrong answers) |
| Zero eligible without a signal | exit 0, no confirmation prompt, no `runBatch`, no report, no repository request, no store read or write; the only line read from the input is the target (`TestVisibilityZeroEligible`, four variants; `TestVisibilityZeroEligibleSendsNothingAfterTheListing` with the real view and the gateway log) |

**DEV decision 1 (a signal during the preview with zero eligible gives 4).** My reading: right, and it needs no owner decision, only a note. Plan §8 lists "any signal at the target prompt, during the preview, at the confirmation prompt, or between the view and a prompt" as `4`, "one rule for everything before the confirmation is accepted". Spec §5 row "Signal at a prompt or the preview" is `4`, and OQ-1 was approved by D-060 as "recommended for all signals". AC-13 says "a signal ends the run in each state ... exit 4". Plan §6.4 and spec AC-07 say zero eligible is exit 0, but they describe the run with no signal; neither says that a signal arriving during that preview is 0. The two rules collide only in a window of the length of one write, and the safe, uniform reading (the signal wins, nothing was changed either way) is the one the plan states. The user sees the preview with "nothing was changed" followed by the cancel line; that is slightly redundant, not wrong. Mutant M25 (the new check removed) is killed by the zero-eligible row of the signal test; M28 (zero eligible returns 4) is killed by `TestVisibilityZeroEligible`. QA-U4-5 is closed by this decision and its tests. I suggest the owner is told in the PR text so the choice is visible; it is not a gate.

## 5. Item 3: my own scenarios through the dispatcher

Run in a scratch copy with the DEV harness (`startVisibility`), the real selection view on its own private reader (`viewTestConfig.input`) and `Terminal.In` serving only the prompts, unless marked "fake step". Every run also applied the harness rules of `wait()`: no sentinel credential (raw or base64) and no raw control, format or separator rune in stdout or stderr.

| Scenario | Result |
|---|---|
| 150 private repositories, all selected in the real view, `PUBLIC` at the target, `150` | pass; 150 `(now private)` lines in the preview, prompt names 150, 150 confirmed items |
| 4,095 spaces + `3` + `x` at the confirmation (4,098 bytes), real view | cancel 4, nothing started |
| 4,095 spaces + `3` + newline (4,097 bytes) at the confirmation | cancel 4 (over the cap, never an answer) |
| 4,094 spaces + `3` + newline (exactly 4,096 bytes) at the confirmation | answered and accepted; the batch starts (plan §3.3: not produced by the cap rule) |
| 4,095 spaces + `public` + `x` at the target, then `private`, then `y` (public repositories) | invalid target message once, asked again, selection kept, batch starts with the private operation |
| 4,089 spaces + `public` + newline at the target (4,096 bytes) | answered |
| 4,090 spaces + `public` + newline (4,097 bytes), then end of input | message, asked again, then cancel 4 |
| `public` and `3` pasted as one block at the target (real view) | the `3` is discarded, the confirmation waits (also in `TestVisibilityTwoLinePasteIsDiscardedAndTheConfirmationWaits`, with the order preview write, discard, prompt write) |
| `private` and `y` pasted as one block at the target | the `y` does not answer the confirmation; end of input then cancels 4 |
| `public\n3\n` typed while the view is open (stale), then a wrong target | stale lines never answer; the wrong line re-asks; end of input cancels 4 |
| End of input at the target, at the confirmation, after a partial line `publ` | exit 4 each time |
| A terminal without a discard, `public\n3\n` pasted at the target | the pasted `3` answers the confirmation and the batch starts (exit 0, one batch call). This is the documented window of a terminal that cannot discard (spec §10, README); the production terminal always sets `DiscardInput` |
| Hostile descriptions and a token-shaped value in a description, real view, two repositories | no raw control or format rune, no sentinel in any output (the `wait()` rules) |
| INTERNAL listed row, real operation | row shown as `(now internal)`, eligible, `failed` "revalidation could not be completed" at the re-check, no `PATCH` for it (DEV test; I read it, did not duplicate it) |
| Batch of 4 (all eligible), one change returns a network error after the request may have been sent, state check undetermined | `unknown` entry "verify on GitHub", the others `succeeded`, exit 3, exactly four `PATCH` (one each) |
| Batch of 4, rate limit on the second change | stop, `Stopped: rate limit reached`, 1 succeeded, 1 failed, 2 `not executed`, exit 3, two `PATCH` |
| Batch of 4, interrupt while the second `PATCH` is in flight | the second finishes (`succeeded`), the last two `not executed` "interrupted", `Stopped: interrupted`, exit 3, never 4 |
| Fixture F4 fully selected, target public, all ok | one `GET` and one `PATCH` per eligible repository (`alpha`, `beta`), none for `gamma`, `delta`, `epsilon`, `zeta`, `eta`; exit 0 (also `TestVisibilityEndToEnd`, four cases, 1 s spacing asserted on the controlled clock) |
| DEV: one refused 403, all refused 404, archived 403 plus 404 plus 422 (one change each), a 401 stop, a credential renewed but not saved, a panic in the batch | exits 3, 1, 3, 3, 1, 3 or 1 as UC-06 §5 says; one `PATCH` per eligible repository; a stack trace or panic value never shown |

The earlier carry-forward points are covered: AC-03, AC-12 and AC-13 through dispatch with the view on its own reader (DEV and mine), the 4,095-space cases (DEV with the fake selection step, mine with the real view, QA-U5-5), no second `Read` after `interrupted` or `failed` (`TestVisibilityNoSecondReadAfterInterruptedOrFailed`: exactly one read left pending at each prompt, bytes fed afterwards are not consumed), nothing discards after an accepted answer (`TestVisibilityBatchCallSite`: discard count unchanged, bytes consumed exactly `private\n` plus `yes\n`, the extra typed line untouched), Repositories nil gives 1, QA-U4-4 (nil input fails before the prompt is written: `TestVisibilityNilInputFailsBeforeWritingAPrompt`).

## 6. Item 4: DEV decisions 2 to 7 and the flake

DEV's decision numbers were not given to me, so I judged each change in the diff on its own.

| Change | Judgment |
|---|---|
| `TestSelectHelp` expectation `select   Choose` to `select     Choose` (decision 2) | Right. The only difference is the name column, now as wide as `visibility` (plan §3.1). The test still asserts the name and its summary. The plan said no existing test asserts those lines; that was wrong (QA-U5-7), and the edit is the minimum that follows from the approved width rule. Mutant M20 (width ignores the commands) is killed; M19 (`width := 8`) is equivalent while the longest name is at least 8 |
| Help width computed from the commands (`cli.go`) | Correct; `TestTopHelpColumnWidthFitsTheLongestName` and my run of the binary show an aligned table |
| `selectRepositories` becomes a one-line wrapper over `selectRepositoriesFor(... auth.OpList ...)` | Behavior of `repops select` unchanged (all UC-03 tests pass, including the stress runs below). Mutants M02, M17 and M18 (visibility using `OpList`, the wrapper using `OpVisibility`, the permission check ignoring the operation) all survive: they are equivalent in behavior, because `repo` is the only requirement of both operations (spec S-9). No test can tell them apart; the requirement table in `core/auth` is the only place that distinguishes them |
| `previewChange` ctx check after the preview write (decision 1) | Section 4 |
| New `Deps.Repositories` field | Used only by `visibility`; nil is exit 1 before anything else |
| README and ADR-0005 edits | Section 7 |
| `main.go` one client twice | Section 3 |

**The unreproduced flake of `TestSelectChangesNothing`.** I could not reproduce it. Runs: the test alone, `-count=60` with `-cpu 1,2,8`, in four simultaneous processes on the new code and four on a pristine `HEAD` export (720 passes each, all pass); the whole `internal/cli` package twice in 6 simultaneous processes on the new code and 3 on `HEAD` (all pass but one, below); then 8 simultaneous whole-package runs (`-count=2`) on `HEAD` and on the new code (16 processes, all pass). **One different failure** appeared once: `TestHarnessFixtureForAC25` (a UC-03 manual-harness fixture test) failed with "escape sequence not in the allowlist ... `\x1b[P`" in 1 of 6 simultaneous whole-package runs of the new code, and not in 11 whole-package runs of `HEAD`; the same test then passed 2,700 isolated runs on each side (`-count=150`, `-cpu 1,2,8`, 6 processes each). Both tests belong to the UC-03 view harness (a Bubble Tea program on a test pipe, timing and escape output), neither involves the visibility code, and the new production code does not touch the view (the `select.go` change is the wrapper). My judgment: load-dependent timing flakiness of the UC-03 view tests, most likely pre-existing, but the samples are small and I cannot prove it is not made likelier by the larger package (the new tests lengthen the run and add parallel work). Not attributable to this slice with the evidence I have; recorded as QA-U5-8.

## 7. Item 5: README and ADR-0005

**README.** Accurate against the code and the help text: no flags; same complete listing and view as `select`; the target prompt, the preview with skipped reasons and warnings; the public confirmation by number and the private one by `y` or `yes`; exit `4` on any other answer, Ctrl+C or end of input; zero eligible says so, asks nothing, exit 0; re-check of each repository, one at a time about one per second, one stderr progress line each, report on stdout, exit 0, 3 or 1; needs a terminal and `repo`; never asks for `delete_repo`; public is not reversible. The limitations paragraph is honest: validated offline only (fakes and a local TLS stub), Windows only, no change made to a real repository, the live run and the manual terminal checks pending, the type-ahead window, the `internal` row failing at the re-check, and `unknown` meaning "verify on GitHub". The status labels do not over-promise: "(not yet used on real GitHub repositories)", "#12 is built and checked offline" (project status says verified at capability level, and there is still no live evidence), and "#13 is wired into `repops visibility`; its live run and the manual terminal checks are still pending". The network paragraph matches the allowlist (`GET` and `PATCH` on `/repos/{owner}/{repo}` only), HTTP/1.1, no connection reuse. Two wording nits, QA-U5-6.

**ADR-0005 item 3.** The new label states only things that are true: slice 1 delivered the transport in PR #55 (merged on `main`, commit `d049ae8`), QA validated it offline in [validation-uc-04-slice-1](validation-uc-04-slice-1.md) (approve), the evidence is a production constructor against a local TLS stub on Windows, and the live check (AC-23) is pending; "nothing here is promoted beyond that evidence". The amendment body is unchanged. It uses the word Implemented in bold and "validated by QA offline" in lowercase; whether the merge of PR #55 counts as the owner's approval of the label Implemented is the owner's to confirm (section 9, point 2). QA-U3-2 is closed.

## 8. Item 6: mutants

Applied one at a time in a scratch copy; the targeted run was the visibility, select, help and production-deps tests (the first pass also contained my own extra tests, so every "killed" row that I attribute to the DEV suite was re-run without them).

| Mutant | Result |
|---|---|
| M01 drop the `Repositories == nil` guard | killed (DEV) |
| M02, M17, M18 permission operation swapped or ignored | survived, equivalent (section 6) |
| M03 `Gateway` nil, M04 `Store` nil, M05 zero session | killed (DEV, `TestVisibilityEndToEnd`) |
| M06 `EarlierAccess` set, M07 `GOOS` literal | killed (DEV, call site test) |
| M08b target ignored, always private | killed (DEV) |
| M09 preview secrets empty | killed (DEV, AC-21 test) |
| M10 batch runs although the preview was not ok | killed (DEV) |
| M11 discard added before the batch | killed (DEV, call site test) |
| M12 `ctx` check added between `Confirm` and `runBatch` | **survived** (QA-U5-3) |
| M13 prompts written to standard error | killed by timeout (tests hang waiting for the prompt) |
| M14 batch gets another context | killed (DEV) |
| M15 selection result `ok` ignored | killed (DEV) |
| M16 preview built from no items | killed (DEV) |
| M19 width fixed at 8 | survived, equivalent |
| M20 width ignores the commands | killed (DEV) |
| M21 `Repositories` nil in `main`, M22 two clients | killed (DEV, `cmd/repops`) |
| M23 command name misspelled | killed (DEV) |
| M24 production table passes a non-zero view configuration | **survived** (QA-U5-4) |
| M25 `ctx` check after the preview removed | killed (DEV, the zero-eligible signal row) |
| M26 initial `ctx` check of `askConfirmation` removed | survived, equivalent: `ask` step 1 already returns `interrupted` for a done context |
| M27 post-answer `ctx` check of `askConfirmation` removed | **survived** (QA-U5-2); not equivalent |
| M28 zero eligible returns 4 | killed (DEV) |
| M29 no discard at the zero-eligible ending | **survived** (QA-U5-1) |
| M08 (first form) and a first form of M24 | did not compile; replaced by M08b and the M24 above |

**The equivalent pair.** I do not have DEV's numbering, so I cannot say which two are DEV's M42 and M42b. The pair that is equivalent in my set is M26 together with the redundancy it shows: the entry check in `askConfirmation` duplicates step 1 of `ask`. M27 looks like its twin but is not equivalent: `ask` returns the answered line when the read goroutine delivered it first, and `select` may pick that branch even though the context is already done (the read goroutine sees the `\n` after the cancel), so the check after the answer is the one that cancels with 4 in that race. A deterministic test kills M27 (QA-U5-2). If DEV's pair is this one, the first half is equivalent and the second is a test gap.

## 9. For the owner

1. **Decision 1 (signal at zero eligible is 4).** Read as the plan's one rule (section 4); no change to the spec is needed. Please note it in the PR so the owner sees it. Alternative if you disagree: exit 0 for that window, which would need the plan §8 sentence and one test row changed.
2. **ADR-0005 label.** Confirm that you accept "Implemented" and "validated by QA offline" for the slice 1 transport on the strength of the merged PR #55 and the QA report, or tell DEV to soften it.
3. **Unreproduced flakiness of two UC-03 view tests under heavy load (QA-U5-8).** Not caused by this slice as far as I can show. Your call whether to open a separate Issue for the harness (timing in `TestSelectChangesNothing` and `TestHarnessFixtureForAC25`); I would not hold this slice for it.

## 10. Findings

All non-blocking. Suggested tests are for DEV; QA does not edit tests.

- **QA-U5-1. The discard at the zero-eligible ending is not asserted (M29).** Plan §3.3 and A-2 say every ending that does not start the batch discards once more; §6.4 repeats it for zero eligible. Removing it passes every test. Suggest in `TestVisibilityZeroEligible` an assertion of two discards (the one before the target prompt and the one at the end); my scratch test `discards == 2` passes on the current code and fails on M29.
- **QA-U5-2. The check after an answered line in `askConfirmation` is not tested deterministically (M27).** Spec AC-13 and plan §3.5 step 3 require a signal that arrives with the answer to cancel with 4 before `Confirm`. The DEV test cancels inside `Read`, which makes `ask` return `interrupted` through `ctx.Done()`, never the answered branch, so removing the check changes nothing. Suggest one test with a context whose `Err()` turns non-nil from the second newline on while its `Done()` channel stays nil (my scratch `lateCtx`): with the check it exits 4, without it `runBatch` is called (killed M27: "runBatch was called").
- **QA-U5-3. "No `ctx` check and no code between `Confirm` and `runBatch`" is enforced only by reading (M12).** Adding such a check survives all tests. A test would have to count `Err()` calls and fire at the next one, which is brittle (the count depends on the code before it), so I do not suggest it. Keep it as an AC-22 review item; the current code has none.
- **QA-U5-4. Nothing asserts that the production command table passes the zero test configuration (M24).** The plan (§3.1) and QA-P3-15 rely on `defaultCommands` passing `visibilityTestConfig{}`. I verified it by grep (`commands.go:74`, no other non-test reference, no environment variable). The same gap exists for `repops select` since UC-03, so this is a pattern, not a regression. Suggest, if cheap, a reflection check that the command built by `defaultCommands` ignores a test hook, or keep the grep as a review rule.
- **QA-U5-5. The 4,095-space tests through dispatch use the fake selection step, not the real view.** The plan's carry-forward asked for them through dispatch; the prompts' behavior does not depend on the view, and my versions with the real view and its private reader pass, so the risk is nil. Optional: one row with the real view.
- **QA-U5-6. Wording nits (README and `help visibility`).** (a) Both say "Any other answer, Ctrl+C or end of input cancels", placed after the confirmation rules; a reader may take it to include a mistyped target, which asks again (only an empty answer, Ctrl+C and end of input cancel at the target). One clause fixes it. (b) The README type-ahead sentence says text typed after the preview "may answer a prompt in a terminal that cannot discard it"; spec §10 states the window more generally (input arriving after the discard and before the user reads the prompt, with any terminal). Suggest quoting the spec sentence. Neither changes behavior.
- **QA-U5-7. Plan §3.1 said no existing test asserts the top-help lines; `TestSelectHelp` did.** DEV found and changed it correctly (section 6). A one-line note in the plan when the spec and plan are next edited (by the PO, not in this slice) would keep the plan truthful.
- **QA-U5-8. Load-dependent flakiness in two UC-03 view tests, not reproduced in isolation.** Section 6 has the numbers. Suggested: leave as is for this slice; if it repeats, run the failing tests with `-count` under load on `main` first.

## 11. Limitations (not validated)

- Offline only. Nothing in this report says a change reached or would reach real GitHub; AC-23 (live) is untouched.
- Windows only; no Linux or macOS run (vet only for those). No `-race` (no C compiler): data-race freedom of the new code is judged by reading (the only shared state in the new code is the prompter's pending flag, already atomic, and test-side mutex use).
- No real console: ConPTY behavior (Ctrl+C at a cooked read, Ctrl+Z, pastes, legacy conhost) is the slice 6 and manual scope, AC-12 and AC-24; the one-byte reader and the discard were exercised with a fake input only.
- The scratch tests I wrote are not delivered and are not in the repository; the findings above describe them well enough to rewrite. The first mutant pass also included them, which is why section 8 was repeated for the rows credited to DEV.
- I did not identify DEV's mutant numbering (M42, M42b) or its decisions 3 to 7 by number.
- `TestSelectChangesNothing` was never seen failing by me; the flake judgment rests on the runs listed in section 6.

## 12. Carry-forward

For slice 6 (evidence preparation) and the live run:

1. Close QA-U5-1, QA-U5-2 and, if wanted, QA-U5-4 and QA-U5-6 together with slice 6 (they are tests and wording, no behavior change); re-run the mutants M27 and M29.
2. The manual harness for AC-24 and AC-25 (plan §10.1): production flow, fake gateway whose changes return at once, fixture with at least 5 private and 3 public repositories, one 100-character name, one hostile name, a slower fake if the owner wants a visible window for Ctrl+C. Without it the owner cannot run AC-24 or AC-25 without contacting GitHub.
3. The Ctrl+Break child (AC-13): clear the inherited ignore-Ctrl+C flag (plan §9.1 point 5) or the test can be a false negative; read the prompts from a pipe, so it proves the signal path, not the console read.
4. The closed standard error pipe (AC-25 B3, reduced by OQ-8 to standard error through the harness).
5. AC-23 (live) only after the owner approves the exact operation list (spec §7 L0 to L8, machine account, `repo` only); QA's offline "no write" statements in this report do not carry over.
6. Still open from earlier reports: Unix child tests and `-race` wait for CI (D-025); QA-V94 (#50).

### Checklist for the owner after the merge (no GitHub contact)

Run each in a terminal where `go` is installed; record the exit code with `echo %ERRORLEVEL%` (cmd) or `$LASTEXITCODE` (PowerShell).

1. `go build -o repops.exe ./cmd/repops` then `repops.exe help`: `visibility` is listed and the names and summaries are aligned. Expected exit 0.
2. `repops.exe help visibility` and `repops.exe visibility -h`: same help text, in English, saying public is irreversible, that it never asks for the delete permission and what Ctrl+C does. Exit 0. Read the wording once as the owner (the warning texts are shown only in the preview, step 4 below).
3. `repops.exe visibility extra`: the "unexpected argument" message and the usage, exit 2.
4. `repops.exe visibility < NUL` (cmd) or `'' | .\repops.exe visibility` (PowerShell): "needs an interactive terminal" and the todo line, exit 1. This path checks the terminal before reading the keychain or contacting GitHub.
5. `go test -count=1 ./...` and, for the new tests, `go test -count=3 -run 'TestVisibility' ./internal/cli`: all `ok`.
6. **Do not run `repops.exe visibility` itself in a normal terminal yet.** In a real terminal it reads your repositories from GitHub (a read-only request) and, if you confirm, changes them. Everything else on the AC-24 list (the preview, the warning texts and `public`/`private` prompts read in the real terminal, Ctrl+C at each prompt, the two-line paste, type-ahead, Ctrl+Z then Enter, the 150-repository scrollback) and the whole of AC-25 (stopping notice, the report look, the closed pipe) need the slice 6 harness with the fake gateway. Wait for it. AC-23 (live) is a separate approval.
