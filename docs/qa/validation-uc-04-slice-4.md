# QA validation: UC-04 slice 4 (prompts and preview), Issue #13

Reviewer: QA, 2026-12-09. Scope: uncommitted work on branch `feat/13-slice4-prompts-preview`: `internal/cli/{prompt.go,visibilitypreview.go,prompt_test.go,promptfake_test.go,visibilitypreview_test.go}` and the test/comment follow-ups in `internal/core/visibility/{operation_test.go,scenarios_test.go}` and `internal/adapters/github/{visibility_stub_test.go,repository_test.go}`. Nothing was committed, pushed or edited outside this file; all mutants ran in scratch copies. Status labels follow CLAUDE.md.

**Verdict: APPROVE.** No blocking finding. Nine non-blocking findings (QA-U4-1 to QA-U4-9), two questions that are the owner's to confirm (section 7) and a carry-forward list (section 8). This is offline, unit-level evidence; the real console is not exercised by this slice (limitations, section 9).

## 1. Build and test evidence

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...` (windows), `GOOS=linux go vet ./...`, `GOOS=darwin go vet ./...` | clean |
| `gofmt -l .` | no output |
| `go test -count=1 ./...` (Go 1.27.4, windows/amd64) | all packages ok; `internal/cli` 49 s, `adapters/github` 15 s, `core/visibility` 0.7 s |
| `go test -count=5 -run 'Ask\|AC12\|Preview\|Confirm\|Panic\|Signal\|Warning\|Target\|Import\|Visibility' ./internal/cli ./internal/core/visibility` | ok (7.6 s), no flake |
| `go test -count=1 ./internal/adapters/github` three times | ok, 15.0 to 15.1 s each |
| `go test -count=1 -parallel 1 -run TestVisibility ./internal/adapters/github` | ok, 61 s (the same figure as slice 3; the serial time is the 1 s spacing and the timeout rows) |
| `go.mod`, `go.sum` | unchanged (`git status`) |
| Hidden Unicode in the nine files | none: the only non-ASCII character is U+00A7 (the section sign) in comments; no BOM, no CRLF; hostile characters in tests are built from code points (`string(rune(0x202e))` and so on) |
| Secrets, personal paths | none; the sentinels in tests are fake (`gho_SENTINEL...`, `SENTINELPLAINACCESS...`); the module path is the only name-like match |
| `os.Exit` in non-test code outside `spikes/` | only `cmd/repops/main.go:26` |
| `-race` | not available (`CGO_ENABLED=0`, no C compiler). Replaced by reading (section 2) |

## 2. The reader (`prompt.go`), verified independently

Read for data races: `pending` is an `atomic.Bool`; the result travels on a buffered channel of 1 sent exactly once from the deferred function; `line` and `out` are local to the goroutine; `t.In` is only read there. No shared mutable state without synchronization found. Test-side shared state (`fakeIn`) is under a mutex; the fields tests set directly (`readErr`, `panicVal`, `clear`, `onNewline`) are set before the asking goroutine starts.

| Requirement | Verified by | Result |
|---|---|---|
| One-byte reads, nothing beyond the line | read; `TestAskReadsOneByteAtATimeAndNothingBeyondTheLine` (3 reads, 3 bytes for `ab\ncd\n`); mutants M01..M03 | holds |
| Own goroutine with its own `recover`; value discarded; `failed`, exit 1, no trace | read; `TestPanicInTheReaderAtBothPrompts` (no `goroutine`, `panic`, `.go:`, sentinel in stdout or stderr); mutant M06 (no recover: killed) | holds |
| Cap: 4,096 bytes including the line ending answered, 4,097 `tooLong` | boundary tests at 4,095..4,098; mutants M01 (cap 4,097), M02 (`>`): killed | holds |
| Drain to the next `\n`, nothing returned; EOF during drain gives `tooLong` and the next prompt gets `endOfInput` | counting reader (`consumed == len(over)`, then `next\n` answered); mutants M03 (no drain), M04 (EOF in drain as `endOfInput`), M22: killed | holds |
| `(0,nil)` bounded at 100 | tests with 99 empties then data, and 100,000 empties | holds, but the constant itself is not pinned (QA-U4-3) |
| ctx race | `ask` selects on the result and `ctx.Done()`; both callers re-check `ctx.Err()` after `answered`, so a result that wins the race against a done context is still a cancel; mutants M12, M13, M14, M17, V05, V06: killed | holds |
| Pending guard | `TestAskInterruptLeavesTheReaderAndNeverReadsAgain` (second ask: `failed`, no read, no discard, no prompt); mutants M07, M08, M09: killed | holds |
| `DiscardInput` before each prompt; and after the preview, before the prompt | order tests `preview, D, prompt`; mutants M10, M11 killed | holds |
| Reader stops taking bytes after the signal (in the line and in the drain) | `onRead` cancels at read 1 and at read 4,097; exact read counts | holds; mutants M13, M14 killed |
| Goroutine leak | cleanup closes the input and fails if a `(*prompter).read(` frame remains after 5 s; mutant M20 (unbuffered result channel, which would block a goroutine whose caller left) killed | effective |
| AC-12 case 2 (two-line paste) | `ac12Case2` with a clearing discard; the shared and the per-prompt `bufio` mutants both fail it | holds |

My own attempts to break it (scratch test, results observed):

| Attempt | Result |
|---|---|
| 4,095 spaces + `3` + `junk` + Enter at the confirmation, through an `io.Pipe` written in two chunks | cancel, exit 4 |
| The same at the target prompt followed by `private` | re-ask, then `private` accepted (junk never answers) |
| `3\x00\n`, `3\x1a\n` | cancel (NUL and SUB are not white space) |
| `3\r` then end of input (lone CR) | `endOfInput`, cancel; a lone CR never ends a line |
| `3\r\r\n`, `\r3\n`, `3\n\n` | accepted (TrimSpace removes the CRs; the second `\n` of `3\n\n` is left in the input after the accepted answer, which is by design: the batch starts) |
| 4,094 tabs + `3\n` (4,096 bytes) | accepted (Confirm decides, as the plan says) |
| Two-line paste into a terminal with no discard | the second line answers the next prompt; expected and documented as best effort (AC-12: "the run still works") |
| Zero eligible with an already cancelled context | exit 0 (QA-U4-5) |
| White space around `3`: U+0085, U+00A0, U+1680, U+2000..U+200A, U+2028, U+2029, U+202F, U+205F, U+3000, VT, FF | accepted (the `strings.TrimSpace` set; QA-U4-6) |
| U+200B and U+FEFF around `3` | cancel (not White_Space) |

The line passed to `Confirm` is the exact typed line, including `\r\n`: mutants V09 (trimmed line) and V10 (computed count): killed. NBSP: accepted at the number and at the target, as S-5 and D-060 approved (`as Confirm does`); a NBSP-only target line is empty and cancels.

## 3. The preview (`visibilitypreview.go`)

- One write without the prompt, then discard, then the prompt: `TestPreviewIsOneWriteThenDiscardThenThePrompt`; mutant V45 (prompt inside the preview write): killed.
- Eligible, then skipped, then the warnings of the chosen target only; reasons from `plan.SkipReason`; F4 tables for both targets and the FR-17 fixture match AC-06 (read against the spec text). Mutants V14 (warning with zero eligible), V27 (the other target's warnings), V47 (reason dropped), V51 (wrong eligible count), V21 (prompt counts the selected): killed.
- FR-39: no warning, one closing line, no prompt, no read, exit 0, best-effort discard; V12 and V13 killed.
- Names: `Redact` then `Sanitize`; hostile name with ESC, CR, LF, U+202E, U+200B, U+2028, U+2029, BEL, NEL stays on one line, escapes visible; token shape, session access token, plain and base64 forms redacted; the listed visibility is redacted before it is lower-cased (V19 killed). V15, V16, V17, V18, V49: killed.
- 150 repositories and a 100-character name printed in full; singular and plural (`Make 1 repository`, prompts) covered; V20 killed.
- Warning catalogue: 4 and 3 statements; statement 2 names the Actions history and logs (D-060). Constants only, not built from GitHub data.

## 4. `askTarget` and `askConfirmation`

Covered and mutant-checked: public/private in any ASCII case, padded, CRLF (V02, V39 killed); typos, `1`, look-alikes (U+0130, U+0131, Cyrillic a, ZWSP) re-ask once on stdout between a discard and the prompt (V11, V24 killed); `tooLong` at the target re-asks (V04 killed) and at the confirmation cancels; empty, white-space-only, EOF and a partial line then EOF cancel with exit 4 (V03 killed); signal while waiting, before the prompt and with a valid answer cancel with 4 (V05, V06 killed); read failure and prompt-write failure exit 1 with the catalogue text and no error text (V08 killed); the re-ask message write failure ends with exit 1 instead of looping. Cancel prints `repops visibility: cancelled; nothing was changed` on stderr, exit 4, after a discard (V22 killed). A wrong, empty, too-long or EOF answer is asked once and never again.

## 5. Slice 3 follow-ups: real and effective

| Item | Verification |
|---|---|
| U3-1 (U+0130 rows) | Mutant: `visibilityOf` using `strings.ToLower`. Result: 8 subtests fail in `core/visibility` (`TestChangeAcceptsOnlyAProvenSuccess`, `TestCheckStateIsEvidenceByIdentifierAndVisibility`, `TestReadBlanksOnlyAnInvalidVisibility`, `TestRevalidationEnforcesPublicOrPrivate`) and 2 on the stub (`TestVisibilityRevalidationRuleOnTheStub`). Killed. The test strings are built from `string(rune(0x130))`. |
| U3-3 (stub timeouts) | `stubTimeout` gives 1 s only to rows whose name contains `timeout` (three rows) and 5 s to the rest of the three tables. Adapter package 15 s, three runs, no flake. Weakness: the selection is by name (QA-U4-7). |
| U3-4 (PATCH-level stops) | `TestVisibilityChangeStopsOnTheStub`: 401, 429 with `Retry-After`, 403 secondary, 403 primary, 403 SSO, 403 then a global-401 probe; asserts failed with the stop cause, repository 2 not executed, exactly one `PATCH`, no state check, probe count. Passes. |
| U3-5 (import allow-list) | `importAllowed` plus its own table test. I added a file importing, in turn, `os`, `core/text`, `net/http`, `testfakes` and `os/signal`: each makes the test fail; a `go` statement and `time.AfterFunc` also fail it. Effective. |
| U3-6 and QA-U2-9 (comments) | `inBubble` heading, unused `s` parameter of `threeOnStub`, and the `TestBlockedRequestsMapPerMethod` comment are fixed in the diff. |

## 6. Mutants on `prompt.go` and `visibilitypreview.go`

66 effective mutants were run against the new tests (`go test -run 'Ask|AC12|Preview|Confirm|Panic|Signal|Warning|Target'`, one at a time, restored after each; a first batch was discarded because of a harness error of mine and the whole set was re-run from a clean copy). Killed: 57. Survived: 9. Two further mutants (V28 and V43) never applied because my patterns did not match; they are not counted (for V28, `TestWarningCatalogue` asserts the joined Actions phrase).

| Survivor | Judgment |
|---|---|
| M05 `maxEmptyReads` 100 to 1000 | Real gap, non-blocking: the tests use the constant on both sides (QA-U4-3). |
| M24 `p.t.In == nil` check removed | Outcome unchanged (the nil read panics in the goroutine and is recovered as `failed`); only the prompt is written first. Near-equivalent. |
| V07 `ctx.Err()` at the top of `askConfirmation` | Equivalent: `ask` begins with the same check. |
| V23 `terminalFailed` without its discard | Real gap, non-blocking (QA-U4-2). |
| V26 `Skipped (N+1)` | Real gap, non-blocking (QA-U4-1): the count in the header is not asserted. |
| V50 owner not sanitized on a skipped line | Real gap, non-blocking (QA-U4-1): only the eligible line is tested with a hostile owner. The production code is correct (one `safeName` call covers both). |
| V31 `'Z'` boundary of `asciiLower` | Equivalent in effect for `public` and `private` (no Z); only the display of an unexpected value would differ. |
| V32 noun `<= 1` inside `len(eligible) > 0` | Equivalent. |
| V33 | Bad mutant (an unreachable case after lower-casing): equivalent. |

On "V22 equivalent" in the DEV report: I could not map the DEV numbering to mine, so I did not evaluate that label. My `cancelled` without discard (named V22 in my set) was killed. The equivalents I accept are V07, V31, V32, V33 and, as near-equivalent, M24.

## 7. Judgments and what needs the owner

1. **A white-space-only target line** (for example a space and Enter) cancels with exit 4, because after "white space ignored" nothing is left, the same as an empty line. AC-03 lists "empty input" as a cancel and says nothing explicit about a blank line. I judge this consistent with S-2 (the spec's own wording) and the safe side (nothing is at risk and a retry costs one selection). No change required. If the owner prefers re-asking for a blank line, it is a one-line change; this is a Suggestion for the owner to confirm, not a defect.
2. **NBSP and other Unicode white space at the target** is accepted (`strings.TrimSpace`, plan section 3.4). Harmless: the target is then shown in the preview and confirmed separately. Consistent with the approved reading of S-5. No owner action.
3. **Copy.** The messages and prompts match the spec catalogue intents; the terminal-failure text says "read or written" and the todo line "Run the command again in an interactive terminal." as a second line (the intent table has one sentence). The four public and three private warning statements are DEV copy by the spec's own rule ("final copy by DEV"); they carry the D-060 Actions-logs clause. The owner will read them in the AC-24 run (step 1 and step 7); nothing else needs the owner now.

## 8. Findings

All non-blocking.

- **QA-U4-1.** Two preview assertions are missing: the `Skipped (N)` header count (mutant V26) and a hostile owner on a skipped line (V50). Suggest one row each in `TestPreviewIsSafeText` and `TestPreviewEligibilityTablesOfF4`.
- **QA-U4-2.** The discard at the exit-1 endings (`terminalFailed`) is not asserted (V23), although plan section 3.3 and A-2 say every ending that does not start the batch discards once more. Add a discard-count assertion to the read-failure and panic tests.
- **QA-U4-3.** `maxEmptyReads` is used on both sides of its test, so changing 100 to another value passes (M05). The plan states 100: assert the literal.
- **QA-U4-4.** `ask` writes the prompt before the nil-`In` failure surfaces as a recovered panic (M24 survives). Harmless today (`Terminal.In` is checked earlier by the guard in the command); note for slice 5 that a nil `In` should not be reachable.
- **QA-U4-5.** With nothing eligible, `previewChange` returns exit 0 even if the context is already done (observed). Plan section 8 says a signal "during the preview" is 4. For a run that has nothing left to cancel, 0 is defensible; slice 5 should decide and test it through dispatch.
- **QA-U4-6.** Informational: the accepted white space around the number is the whole `strings.TrimSpace` set (NEL, U+2028, U+2029, U+1680, U+2000..U+200A, U+202F, U+205F, U+3000, VT, FF), wider than the NBSP example in AC-08. It is what `Confirm` does and what D-060 approved ("as `Confirm` does"). No change.
- **QA-U4-7.** `stubTimeout` selects the 1 s timeout by `strings.Contains(name, "timeout")`: a renamed timeout row would silently get 5 s and wait longer, and a non-timeout row renamed with the word would turn flaky. Prefer an explicit field. About ten other stub cases still use 2 s; they did not flake in 3 runs.
- **QA-U4-8.** `TestAskDrainStopsReadingAfterTheContextIsDone` accepts either `interrupted` or `tooLong`; the read-count assertion is the real check and is exact, so this is cosmetic.
- **QA-U4-9.** `-race` could not be run (no C compiler); data-race freedom rests on reading plus the mutex and atomic use described in section 2. CI (D-025) should run it on Linux when it exists.

## 9. Limitations (not validated)

- The reader was not run against a real console or tty: slice 4 tests use a fake input. The ConPTY spike (step zero) supports the design on one machine with injected events; I did not re-run it for this review. Legacy conhost and other terminals: not tested.
- A real paste, a real Ctrl+C at a prompt and Ctrl+Z are not verified here (AC-12 with a real terminal, AC-13 real signal, AC-24).
- No command wiring exists yet: `Deps.Repositories`, `runBatch` and the exit path through dispatch are slice 5.
- Offline only; no GitHub call.

## 10. Carry-forward

For slice 5 (wiring):
1. Decide and test QA-U4-5 (done context at zero eligible) and QA-U4-4 (nil `In`).
2. Run AC-03, AC-12, AC-13 through dispatch with the real selection view on its own private reader (`viewTestConfig.input`, plan 9.1 point 1) and `Terminal.In` serving only the prompts; `4,095 spaces + "3" + "x\n"` and `4,095 spaces + "public" + "x\n"` through dispatch (plan 3.3).
3. Prove no second `Read` after `interrupted` or `failed` through the command path (plan 3.3, last sentence of "Interrupt").
4. After `Confirm` accepts, nothing discards the rest of the input: confirm that is intended (an extra line typed after the answer stays for the shell).
5. ADR-0005 item 3 label (QA-U3-2) and the README line.

For slice 6 and the owner's manual runs (AC-12 with a real terminal, AC-24 steps 1..9):
1. Paste `public` and `3` as one block at the target prompt, then `private` and `y`: the confirmation must still wait (step 5); record whether the terminal marked the paste.
2. Half-typed line at the moment of a discard: `DiscardInput` does not remove text already typed into a pending cooked read (spike Q4); record what the shell receives after a cancel (QA-S0-1).
3. Ctrl+Z then Enter: record the `\r\n` that survives the flush (step 9, observation, per terminal); Ctrl+Z without Enter.
4. Ctrl+C typed at the target and at the confirmation prompt: the command must return without another keystroke, exit 4, terminal usable (steps 3 and 4). The child test must clear the inherited ignore-Ctrl+C flag (plan 9.1 point 5).
5. Type-ahead: Enter pressed repeatedly while the preview is written (step 6).
6. Read the warning copy in the real terminal (steps 1 and 7); this is where the owner judges the DEV wording.
7. A 150-repository preview in the real scrollback (steps 1 and AC-04 manual aspect).
