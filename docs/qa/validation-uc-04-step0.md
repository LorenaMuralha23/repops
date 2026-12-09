# QA validation: UC-04 step zero, Windows console spike (Issue #13)

Reviewer: QA, 2026-12-09. Scope: uncommitted `spikes/poc5-windows-console/` and plan section 9.0.1 on branch `feat/13-step0-console-spike`. Status labels follow CLAUDE.md. Nothing was committed, pushed or edited outside this file.

**Verdict: APPROVE, with conditions.** The spike is sound and the recorded results reproduce. Step zero is a valid record for the claims it makes on ConPTY with injected input. It must not be read as having validated the full D-5 design, because my own extra scenarios (QA-S0-1) show that `FlushConsoleInputBuffer` does not remove the unread remainder of an already-completed line. This contradicts a sentence in plan section 3.3 and must be recorded before slice 4. Findings below; blocking means "fix the plan text or record before slice 4 starts", not "redo the spike".

## Environment and method

Go 1.27.4 windows/amd64 (`GOTOOLCHAIN=local`), Windows 11 build 26300. Spike built from the working tree into a scratch folder outside the repository (no binary in the repository). Run in own child consoles (each scenario `CREATE_NEW_CONSOLE`), twice for the Ctrl+C variants (with and without `POC5_CTRLC=enablectrlc`) and once fully with it. Host observed in the output: `PseudoConsoleWindow` (ConPTY), input mode `0x1F7`. Classic conhost: not exercised by me either.

## 1. Do the scenarios answer the five questions? Yes, on ConPTY with injected events

My run matched section 9.0.1 line for line:

| Q | My observation | Matches record |
|---|---|---|
| 1 | 18 events injected; first line `"public\r\n"`, 5 events left, 0 after flush, next line `"x\r\n"`; control without flush returned `"3\r\n"` | yes |
| 2 | Ctrl+Z,Enter: `n=0 EOF`, then `\r`, `\n`, then blocked. `a b ^Z Enter`: `a`,`b`,EOF,`\r`,`\n`, blocked. Ctrl+Z alone: blocked 2 s | yes |
| 3 | `(0, nil)` count 0 in all scenarios | yes (see QA-S0-5 on Q3 labels) |
| 4 | Flush with a read pending returned at once; read stayed pending; `ab` typed into a pending read was not flushed (`a`, then `bz\r\n`) | yes |
| 5 | With the re-enable flag: signal context fired, pending read stayed blocked, returned `k` after a line was injected. Without the flag: context did not fire (reproduced). Injected `0x03` key event: no signal, delivered as data byte `0x03` | yes |
| 6 | `bufio` over the same block: first line only, 0 buffered, 5 events left; with flush none left | yes |

The key-code fix (`vkFor`: letters map to upper-case VK, others 0, so `p` is no longer `VK_F1`) and the `SetConsoleCtrlHandler(NULL, FALSE)` re-enable are present and work as described. The claim "run three times" could not be verified by me (I ran the set once, plus a second run for Q5); it is not contradicted.

## 2. Fidelity of the injection and labelling of claims

- Injected `WriteConsoleInput` events with VK, no scan code and no pre-composed paste are not human typing and not a terminal paste (a real paste in Windows Terminal arrives through the ConPTY input pipe as characters, possibly bracketed). Section 9.0.1 says this under Limitations. Correct.
- The block of 18 events is delivered before the read; a real fast paste has the same queue shape, but the ordering relative to the read is not proven identical. Not stated explicitly; see QA-S0-7.
- Ctrl+C: `GenerateConsoleCtrlEvent` proves what the Go signal machinery does on a console control event with a pending read; it does not prove the keyboard path (ConPTY translating a real Ctrl+C). The record says so. Correct.
- The header of 9.0.1 is "[Evidence, observed; the proposals are Suggestions]". Accurate for the table; but the sentence "this machine delegates new consoles to the Windows Terminal stack (ConPTY)" is an inference from window classes (Hypothesis-level, strong). Minor, QA-S0-7.
- The Q2 row says "Matches the plan" for Ctrl+Z, but the plan's parenthetical "the rest of that line stays in the runtime's own buffer" was not tested and is probably wrong (QA-S0-1).

## 3. Effect on D-5 and A-2

1. **Pending read survives discard and Ctrl+C**: confirmed and correctly stated. The reader goroutine must never be waited for; the command returns and the process exits.
2. **DiscardInput does not clear a half-typed line**: confirmed (Q4b). Correctly stated as a consequence for AC-24 step 5 only. It also affects AC-12 only if a read is pending when `DiscardInput` runs, which the design avoids: `ask` calls it before starting a read and the previous read has completed. So the half-typed case arises only on the cancel path (process then exits). Proposal: AC-24 step 5 stays valid for complete queued lines; the half-typed case is an observation.
3. **`bufio` did not over-read on this console**: confirmed. Cause (my reading of Go's `readConsole`, Evidence from source): `os.Stdin.Read` with a 1-byte buffer calls `ReadConsole` for 1 character, and `bufio` calls it with 4,096; in cooked mode conhost returns at most one line per call in both cases. This is consistent with QA-P4-8, which already marked it Hypothesis; the spike turns it into **observed on ConPTY with injected input only**. Restating: see proposals.
4. **A-2**: holds, the flush does not block with a read pending.

## Findings

### QA-S0-1 (blocking before slice 4): FlushConsoleInputBuffer does not discard the unread remainder of a completed line

QA extra scenarios, not in the DEV spike (scratch copy, not committed), same console type:
- q7: inject `abcdef`, Enter; read one byte (`a`); `FlushConsoleInputBuffer`; inject `Z`, Enter; read a line. Result: `"bcdef\r\n"`. The flush did not remove `bcdef\r\n`; the injected `Z` line was still queued.
- q8: inject Ctrl+Z, Enter; first read `n=0 EOF`; flush; inject `Y`, Enter; read a line. Result: `"\r\n"` (the remainder after Ctrl+Z survived the flush).

Consequences [Evidence, observed on ConPTY, injected input]: (a) section 3.3 sentence "the rest of the line is left in the OS buffer and removed by the `DiscardInput` of the next step" (tooLong) is **false** on this console: after a `tooLong` result the remainder of the over-long line would answer the next prompt; (b) "the rest of that line stays in the runtime's own buffer" (Q2) is inaccurate: the remainder is held by the console's line-input state (Go asks `ReadConsole` for 1 character when the buffer is 1 byte), not by the Go runtime, and is not reachable by the flush; (c) after Ctrl+Z, Enter the `\r\n` stays and may be seen by whatever reads the console next (AC-24 step 5, not verified). Where the unread text lands after exit (shell) is **not verified**; needs the human run.
Proposal for the plan (Suggestion): on `tooLong`, the reader keeps reading and discarding bytes up to the next `\n` (bounded by ctx; no allocation) before returning, so no remainder is left; keep returning `tooLong` and never the text as an answer. Add a slice 4 test with a counting reader for this. After `endOfInput`, nothing can be drained safely (a read would block); record it as an observation for AC-24 step 5 and A9. Reword the two sentences above accordingly.

### QA-S0-2 (blocking before slice 4, wording): section 3.3 point 2 claim for the discard

Step 2 of `ask` says `DiscardInput` "must not block when a read is pending". Confirmed. But also add: it does not complete or cancel the pending read and does not remove text typed into it; the design relies on `ask` never being entered with a read pending (the reader goroutine is started only after the previous one returned). Proposal: add this invariant and a test (second `ask` after `interrupted` is not expected to occur; the command returns).

### QA-S0-3 (non-blocking): restate the bufio rationale (answer to Q-A)

Yes, restate. Proposed wording (Suggestion): "[Observed on ConPTY with injected input, Windows build 26300] `bufio.Reader` did not over-read: `ReadConsole` serves one line per call in cooked mode. The one-byte reader is kept because it is stateless across prompts and correct for any source that delivers several lines in one read (pipes, the fake terminal of AC-12 case 2); the `bufio` mutant test is a unit-level guard, not a console behavior. Not tested: legacy conhost, a real paste."

### QA-S0-4 (non-blocking): AC-24 additions (answer to Q-B)

Yes, add as observations, not pass criteria: (a) the half-typed line at the moment of Ctrl+C (type `ab`, press Ctrl+C, check the shell prompt does not receive `ab`); (b) after Ctrl+Z then Enter at a prompt, whether the shell receives a stray empty line; (c) a paste longer than 4,096 bytes at a prompt if the owner is willing (tooLong, QA-S0-1). This needs a spec text change, which is for PO and the owner; QA proposes only.

### QA-S0-5 (non-blocking): spike log labels in Q3

In scenario q3 the input loop stops at EOF or `\n` without draining, so leftovers shift to the next input (e.g. the line labelled `"ab\x1a\r"` returns `\r`, `\n` left from the previous input, and `a`,`b`,EOF appear under the next label `"\r"`). Counting `(0, nil)` is still valid (14 reads, 0 zero reads), but the per-input labels are misleading. Proposal: note in the record or fix in the spike; no result changes. Q3's "varied input" is also small; the claim "bounded-retry rule stays as a safeguard, never exercised" is fair.

### QA-S0-6 (non-blocking): classic conhost (Q-C) and who runs the manual items

- Classic conhost: not required before slice 4 for the design decision, since ConPTY is what a default Windows 11 install uses and the section's own risk register routes the rest to AC-24, which the spec already lists as Windows Terminal, PowerShell/conhost and cmd. But the finding in QA-S0-1 is conhost-state-dependent, so the owner should run AC-24 steps 3 to 6 on a classic console window (for example PowerShell launched from `conhost.exe` explicitly) at least once before the feature is accepted. Owner decision: require it for AC-24 (QA recommends yes) or accept ConPTY only as a limitation.
- Owner (human, real keyboard and paste): Ctrl+C at a prompt in the real terminals and that the command returns without another key; multi-line paste into the first prompt; Ctrl+Z+Enter and Ctrl+Z alone; the three additions of QA-S0-4; the classic conhost run. DEV can prepare the harness (plan section 10.1); QA reviews the recorded evidence. DEV cannot run these.

### QA-S0-7 (non-blocking): small labelling items in section 9.0.1

- Say that the ConPTY identification is inferred from window classes and process counts (observed), not from a documented setting.
- Say that the injected block is written before the read starts, so the ordering with a real paste's arrival is not reproduced.
- State that Q5 depended on the environment: without the re-enable flag the signal was not delivered; this affects only the spike launcher, but the Ctrl+Break child of slice 6 must clear the same inherited flag or take the group-based path (or the test is a false negative). That is a useful carry-over to section 9.1 and AC-13.
- "The full set was run three times": acceptable as DEV-reported; QA reproduced one full run plus Q5 twice.

## 5. Spike hygiene

| Check | Result |
|---|---|
| Separate `go.mod`, no dependencies (`module repops.local/spikes/poc5-windows-console`, `go 1.27.4`, no `go.sum`) | pass |
| `.gitignore` with `*.exe` (verified with `git check-ignore`) | pass |
| Stray binary in the repository | none (`ls`, `git ls-files --others --exclude-standard` list only 6 source files) |
| `go vet ./...` in the spike | pass |
| `gofmt -l .` in the spike | no output |
| Non-ASCII characters in spike and in the 19-line plan diff | none |
| Secrets, tokens, local personal paths | none; the README only links the public Issue |
| Main module `go.mod`/`go.sum` unchanged | pass (`git status` shows only the plan modified and the spike folder new) |
| `go test -count=1 ./...` of the main module | all packages ok (the spike is a separate module and not part of `./...`) |
| Plan diff limited to section 9.0.1 | yes, 19 added lines, nothing removed; the approved text is unchanged |
| Network, GitHub, credentials, repositories | none used by the spike (read in code) |

Minor: the spike has a hard 30 s watchdog and a 40 s parent kill, so a hung scenario cannot leave processes behind; the `main.go` creates a temp dir and removes it. Good. Not a production code and is declared throwaway.

## Recommended plan wording (Suggestions, not applied)

1. Section 3.3 tooLong sentence: replace "The rest of the line is left in the OS buffer and removed by the `DiscardInput` of the next step" with "[Observed, ConPTY] The console flush does not remove the remainder of a line already completed by the console; so on `tooLong` the reader drains bytes up to the next `\n` and discards them before returning (still `tooLong`, never an answer)." Add the slice 4 test.
2. Section 3.3 spike paragraph, question 2: replace "the rest of that line stays in the runtime's own buffer" with "the remainder of that line stays in the console's line input and is not removed by the flush [Observed]; harmless only because the command returns".
3. Add after step 2 of `ask`: the invariant and the pending-read note (QA-S0-2).
4. Restate the `bufio` rationale (QA-S0-3).
5. 9.0.1: add "Not verified" for the real shell after Ctrl+C and Ctrl+Z, list QA-S0-4 additions as observations in AC-24 subject to spec approval, and mark the ConPTY inference.
6. Section 9.1 / AC-13: carry over the Ctrl+C flag finding (QA-S0-7).

## Limits of this validation

One machine, one OS build, ConPTY only, injected input only, no human typing or paste, no classic conhost, no PowerShell/cmd/Windows Terminal distinction, no shell-after-exit behavior. All of these remain with the owner (AC-24).

## Agent summary

- Agent: QA. Task: validate step zero of UC-04 (Issue #13). Verdict: APPROVE with conditions (no blocking defect in the spike; two plan-wording items to settle before slice 4: QA-S0-1, QA-S0-2).
- Files written: `docs/qa/validation-uc-04-step0.md` only. No commit, push, board or Issue change.
- Evidence: full spike run reproduced; own extra scenarios q7 and q8 (scratch, not kept in the repository); `go vet`, `gofmt`, `go test -count=1 ./...` pass.
- Needs the owner: Q-C decision (classic conhost run for AC-24, recommended), who runs the human items (owner), spec wording for the QA-S0-4 additions (PO).
