# QA Validation: UC-05 Slice 6 (Prompts and preview)

> **Verdict: APPROVE** (no blocking finding; 9 non-blocking findings, QA-S6-1 to QA-S6-9; deviations 1 to 8 judged in section 9, two of them for the owner to acknowledge).
> **Scope:** uncommitted work on branch `feat/14-slice6-prompts-preview` (base `f810235`): new `internal/cli/{dialog,deleteprompts,deletepreview,folderremove_windows,folderremove_unix,folderremove_other}.go` and the two test files, `internal/core/ports/pathlimit.go` and its test; changed `internal/cli/visibilitypreview.go`, `internal/adapters/gitcopy/internal/copier/paths.go` (one line) and `paths_test.go`.
> **Checked against:** [UC-05 plan](../architecture/plans/uc-05-implementation-plan.md) section 10.1 (slice 6 row) and sections 3.4 to 3.10; [UC-05 spec](../specs/uc-05-delete-repositories.md) AC-06, AC-07 (not the drive-root case, Q-5), AC-08, AC-10, AC-11, AC-12 (content and order), AC-13 (unit), AC-31 (preview and prompts), AC-37 (refusal), sections 4.4 to 4.7; [business rules](../product/business-rules.md) BR-08, BR-10, BR-12; the UC-04 prompt code; [slice 3](validation-uc-05-slice-3.md), [4](validation-uc-05-slice-4.md) and [5](validation-uc-05-slice-5.md) validations; D-064 to D-067.
> **Method:** I changed no file outside `docs/qa/` (this record is the only one; `git status` at the end shows the same modified and untracked files as at the start). My experiments ran in a scratch copy of the working tree outside the repository (`qa6_test.go`, `qa6b_test.go`, mutant scripts) or on the unmodified tree with `TEMP` and `TMP` redirected to `C:\qa6t`. Hostile strings were built from code points and escapes. No GitHub call, no real repository, no network.

Labels: **Validated** where QA ran it and gives the evidence; **Hypothesis**, **Suggestion** or **Open question** otherwise.

## 1. Environment and limitations

Go 1.27.4 windows/amd64; Windows 11 Home (pt-BR); git present. No WSL, no Docker: **no Linux or macOS run** (L-1: those OS are compile and vet only). No privilege for symbolic links; junctions and `icacls` deny rules worked (L-2). Signals are simulated in process (a context armed at a chosen point), as production maps them; I did not run a real Ctrl+Break child (L-3). I did not test the drive-root missing-folder case (Q-5, out of scope) nor any UNC or network path: validating one starts a network lookup, which I did not want (L-4). Real terminal paste was not exercised; the fake terminal models the console discard (L-5). Fixed-width non-ASCII totals: only the 221-byte multibyte refusal came out of my own search (the parity of 2-byte names), so the 220-byte multibyte acceptance rests on DEV's test (L-6).

## 2. Evidence summary

| Area | Result |
|---|---|
| `go vet ./...` with `GOOS` windows, linux, darwin; `gofmt -l internal cmd` | clean (all three; linux and darwin are compile and vet only) |
| `go test -count=1 ./...` on the unmodified tree, `TEMP`/`TMP` = `C:\qa6t` | **2 of 2 green** (copier 299.7 s and 297.8 s; `internal/cli` 81.0 s and 84.0 s). After each run: **0 entries** in `C:\qa6t`. One git process remained, see QA-S6-9: `standin-git.exe` PID 9056, created 2026-12-15 20:27:52, hours before my first run, parent gone, command line under `...\Temp\TestCheckGitVersions...\001\`; it is **not** from my runs (my runs started later and left none) |
| Visibility tests unchanged | `git status` shows no `visibility*_test.go` file modified or added; the only visibility change is `visibilitypreview.go` (one-line wrappers). The visibility tests pass in both full runs and in every mutant run that selected `Visibility` |
| Hidden Unicode, personal paths, secrets in the 13 changed or new files | **none.** The only non-ASCII code point is U+00A7 (62 times, in comments, as in the existing files); no BOM, no CR, no control character; no user name, home path, token pattern or key |
| My own battery (`qa6_test.go`, `qa6b_test.go`) | all invariants hold; 0 defects; 5 observations (section 3 to 8) |
| Mutants of my own | **37 valid, 32 killed by DEV's tests, 5 survived** (section 10); 4 more were invalid (no change or build failure) and are not counted |

## 3. Folder parsing (AC-07, AC-31, S-4, S-5)

About 110 inputs through `parseFolder`, with `goos` windows and linux, `cwd` `C:\work`. Every expectation held. Results, by group:

- **Empty and quotes.** Empty, only white space and two quotes alone are "the path is empty". One pair of ASCII double quotes is removed (also after outer white space); a second pair stays and the inner quote then fails the colon rule or the file system; a single quote character alone is kept (relative name); single quotes are not interpreted. A quoted `C:\a ` (space inside the quotes) is refused as a trailing space; an unquoted one is trimmed first and accepted.
- **White space.** U+00A0, U+2003, U+3000 around the path are trimmed. An inner U+00A0 is accepted (not a control or format character).
- **Control, format, bidi, text.** U+200B, U+FEFF, U+202E, U+2066, U+0085, U+007F, NUL, TAB, ESC and an invalid UTF-8 byte inside the path are refused with the fixed text "the path contains a control or format character, or text that is not valid". U+2028 at the end is white space for `strings.TrimSpace` and is trimmed (accepted, the path is the one shown). The same refusals apply with `goos` linux.
- **Device and UNC.** `\\.\C:\x`, `\\?\C:\x`, `//./C:/x`, `//?/x`, `\\.`, `\\?` and `\\.\\x` are refused as device paths. `\??\C:\x` and `\\??\...` forms with a drive colon are refused by the colon rule. `\\server\share\x` is accepted (a normal UNC path, no network call from `parseFolder`). `\\.foo\share\x`, `\\??\UNC\h\s\x`, `\\server` and `\\server\share` are accepted textually (not device forms); **observation QA-S6-1**: `\\\.\x` and `\\\?\x` (three leading separators) are accepted by the parser and then refused by the file system check as "it could not be checked" (nothing created).
- **Colon.** Refused: `C::x`, `1:\x`, `CC:\x`, `C:\a:b`, `C:\a\b.txt:s`, `...:s:$DATA`, `:`, a non-ASCII letter before the colon, `C:\x\CON:`. Accepted: `C:` and `C:foo` (resolved through the system's drive-relative rule, A-8), `x:` (resolved to `X:\`).
- **Trailing dot or space, dot segments.** Refused: `C:\a.`, `C:\a.\b`, `C:\a \b`, `C:\...`, `C:\. \x`, `C:\a.\..\x` (stricter than needed, safe). Accepted and cleaned: `C:\.\x`, `C:\..\x`, `C:\a\.`, `C:\a\..`, `..\..\..\x` against `C:\work` (gives `C:\x`), `\x` (gives `C:\x`).
- **Reserved names.** Refused in any segment, also in the middle of the path and with `/`: `con`, `CON.txt`, `NUL`, `nul.tar.gz`, `COM1`, `com0`, `LPT9.x`, `lpt0`, `CONIN$`, `conout$.txt`, `CON .txt`, `con\y`, and the six superscript names (`COM` with U+00B9, `com` U+00B2 with an extension, `LPT` U+00B3 with a space and an extension). Accepted: `COM10`, `console`, `COM`, `.con`, `a.con`, `COM` with U+00B4, and the full-width `CON` (U+FF23 U+FF2F U+FF2E, which Windows does not treat as a device).
- **Long and non-ASCII.** A 300-byte segment parses (the length is check 3); `caf` plus U+00E9 and two CJK code points parse unchanged.
- **Other `goos`.** With linux the Windows rules do not apply (`con`, `a.`, `a:b` accepted) and the control-character rule still does.

Verdict: **Validated** (Windows host path functions; on Linux and macOS the host `filepath` rules are not run, L-1). Carry-forward 1 of slice 5 (refusal of reserved and trailing-dot or space names before anything is created) is **met**: all refusals happen in `parseFolder`, which reads and creates nothing.

## 4. Folder validation on the real file system (AC-07, AC-08, SQ-5, SQ-7)

Run on the Windows file system under `C:\qa6t`, directly on `validateFolder` and through `chooseFolder`:

| Case | Result |
|---|---|
| existing empty folder | accepted; folder empty afterwards |
| existing non-empty folder | accepted; its file untouched, probe gone |
| missing folder, parent exists | accepted; the folder does **not** exist afterwards (probe folder removed) |
| missing folder, parent missing | refused, "create the parent folder first" |
| missing folder, parent is a file | refused with the same text (QA-S6-3: the text says the parent does not exist) |
| path names a file | refused, "it is not a folder" |
| junction to a folder | accepted (SQ-5); the target folder is empty afterwards |
| dangling junction | refused, "it is not a folder" |
| read-only attribute on the folder | accepted (the attribute does not stop file creation on a folder; same as the copier) |
| `icacls` deny (write data, add file, write attributes) on an existing folder | refused, "it cannot be written to"; no leftover |
| the same deny on the parent of a missing folder | refused, "it cannot be written to" |
| names with `"`, `*`, `?`, `<`, `>`, `\|` | refused "it could not be checked" (QA-S6-2); nothing created |
| probe file removal failing (injected) | "the check could not be cleaned up: remove <probe path> yourself" naming `.repops-probe-<hex>` |
| probe folder removal failing (injected) | same text naming the folder |

The messages of every refusal I triggered are fixed English: no operating system text (in the refusals I triggered the texts were the constants; my check looked for the English `The system cannot` and `CreateFile` and for no `err.Error()` of an OS error in `chooseFolder`; I did not search for Portuguese text). **QA-S5-8 is resolved for the command's folder messages**: `folderError` carries a constant detail and the OS error is never shown; a Windows OS error is mapped to one of the constants. The report path (slice 7) is open.

Length (AC-08): with the target-OS join, the 220-byte boundary holds at `C:\` (name of 199 bytes), `C:\ab` (196), `\\srv\sh` (193) and `\\srv\sh\x` (191): 220 accepted, 221 refused, no double separator at a root; 2-byte characters give 221 refused; with `goos` linux no check applies; the hostile longest name in the message is sanitized. The check runs before the probe (nothing is created when it fails). Verdict: **Validated** (L-6 for the multibyte 220 side).

## 5. Signal precedence at every prompt (AC-13, D-060 OQ-1, QA-P5-13)

An armed context (never cancelled, `Err` turns to `Canceled` at the chosen point) at each point. Every case gave exit 4, the message "repops delete: cancelled; no repository or folder was changed", and nothing left on disk:

- copy choice: signal arriving with `copy`, with `nocopy`, with a typo and with an empty line (the answer is never used);
- folder prompt: signal with a valid answer; signal during the probe of an existing folder (probe removed); signal during the probe of a missing folder (folder removed); **signal together with a failing probe removal** (exit 4, not 1; QA-S6-4: the leftover path is then not shown);
- git check: signal during a successful check and during a failing one (never "git missing");
- preview: signal during the preview write; signal with the confirmation answer `2` (not accepted); context already done before `previewDelete`.

Verdict: **Validated** in process (L-3).

## 6. Input discard, paste and cap (AC-06, AC-12)

- **Paste.** `copy`, `C:\tmp`, `4` fed as one paste while the copy choice waits: the choice takes `copy` (5 bytes consumed, never more than one byte per read), the rest is discarded before the folder prompt is written (`dropped` = the folder line and `4`), the folder prompt waits (one reader blocked), and a typed folder then completes the dialogue with exit 0. Feeding the paste before the first prompt is dropped by that prompt's own discard, by design.
- **Cap at the confirmation** (preview with 2 repositories): a line of exactly 4,096 bytes with `2` is an answer (exit 0); 4,095 too; 4,097 bytes cancels; a 9,000-byte line then `2` cancels and the reader consumed exactly through the first newline (9,001 of 9,003 bytes; `2\n` stays for the end discard); 5,000 bytes with no newline and then end of input cancels (4).
- **Cap at the copy choice:** a 4,096-byte `copy` line is accepted; a 4,097-byte line shows "type copy or nocopy" and asks again, then `nocopy` is taken. **At the folder prompt** a 5,000-byte line cancels (4, no re-ask).

Verdict: **Validated.**

## 7. Preview and warnings (AC-10, AC-31, BR-03, BR-08, BR-12)

Rendered with hostile data (owner with ESC and BEL, a name with ESC, U+202E, U+200B, CR LF and a sentinel token, visibilities `PRIVATE`, `PUBLIC`, `INTERNAL` plus U+202E plus the sentinel, `Private`, a leading space, and a dotted capital I, a folder with ESC and the sentinel), plus 150 names of 100 characters:

- no raw control character, no format character, no sentinel (replaced by the redaction mark), each repository on **one line**; the hostile name shows as visible escapes (`\x1b`, `\u202e`, `\r\n` as text); the folder is sanitized and redacted;
- order: operation and folder, `Repositories (n):`, the lines, `Local copy:` with four numbered statements (or the one "No local copy will be made." line), then `Forks:` once; the `Forks:` block is absent for beta plus gamma and for a copy-less preview with no private non-fork (DEV tests F5 and the variant);
- BR-12 mark on the private non-fork lines only (also `Private` in other case); not on a private fork, not on public, not on `INTERNAL`; the warning appears exactly once; the visibility is shown as listed, lower-cased in ASCII, so the dotted capital I stays visible as unexpected text and does not mark;
- 150 names of 100 characters are all printed in full, one per line;
- **No `git -C`** anywhere in the output (test and `grep`); item 3 uses `git --git-dir=<copy-path>` twice;
- `previewDelete` with an unset operation, a copy without a folder, a zero-eligible set or a visibility operation writes nothing to standard output and ends with the generic internal-error text, exit 1 (deviation 3).

**Word by word against BR-08** (BR-08 text, then the constants in `warnCopy`):

| BR-08 | Preview | Same? |
|---|---|---|
| a bare clone of the repository's git data (all branches and tags), not a working folder with files | "Each copy is a bare clone of the git data (all branches and tags), not a working folder with files." | yes (adds "Each copy", drops "the repository's") |
| does not include issues, pull requests (or their references), releases, wiki, settings, Git LFS object contents or submodule contents | "A copy does not include issues, pull requests (or their references), releases, wiki, settings, Git LFS object contents or submodule contents, nor other git references such as notes (refs/notes/*) or replacements." | yes; the last clause is spec 4.6 item 2 [S-7] |
| restore: `git clone <copy-path> <folder>` | "To restore a working copy: git clone <copy-path> <folder>." | yes |
| re-publish: `git --git-dir=<copy-path> push <new-remote> --all`, then `... --tags` | "git --git-dir=<copy-path> push <new-remote> --all, then git --git-dir=<copy-path> push <new-remote> --tags" | yes, both with `--git-dir`, **no `-C`** |
| a form that also works when `safe.bareRepository` is `explicit` | "(this form also works when git's safe.bareRepository setting is explicit)" | yes |
| (spec 4.6 item 4, BR-10) | "A repository is deleted only after its copy is verified; if its copy fails, it is not deleted." | yes |

Verdict: **Validated.** Wording note QA-S6-5: `<folder>` in item 3 is not defined (it is the new working folder), while "destination folder" in the next sentence means the folder of the copies; the BR text has the same placeholder, so this is not a defect.

## 8. Refusals and the git check (AC-37, plan 3.6, 3.7)

- `a.REPOPS-Incomplete`, `b.repops-incomplete` and `.repops-incomplete` (three of five selected names) each give one line naming `owner/name` and the suffix, exit 1, no folder prompt, no git call (the fake counted 0); `x.repops-incomplete` followed by U+202E is not refused (it does not end with the suffix); with `nocopy` any such name passes and git is never called.
- Git failure of three kinds (a text with a token and a home path, a deadline error, a wrapped error): the same fixed message "a local copy needs git 2.32 or later; install or update git, or choose nocopy to delete without a copy; nothing was changed.", exit 1, no token, no path, nothing on disk. A nil git is the internal-error text, exit 1.

## 9. DEV deviations and questions, judged

| # | Deviation | QA opinion | Owner decision? |
|---|---|---|---|
| 1 | `checkGit` and `askDeleteOperation` (steps 7 and 8) in slice 6, plan puts AC-09 in slice 7 | **Accept.** Tested (order of failures, paste, signals, `nocopy` never calls git). Slice 7 must still prove "no git process for nocopy" through dispatch (AC-09) | Acknowledge |
| 2 | Constant in `ports` and a one-line copier edit; reserved-name rule duplicated in cli and copier; copier `destNameProblem` lacks the superscript names | **Accept the constant and the edit** (a test pins 220 on both sides and the diff is exactly one line). **Duplication accepted** because cli cannot import the adapter; the two table tests are row for row the same (the cli table adds the superscripts). QA-S6-6: `destNameProblem` also checks only the last destination segment, so a destination such as `C:\x\COM1\y` or a superscript name is stopped only by the command; the command refuses it first, so the copier is defense in depth with a gap | Acknowledge; optionally close the gap in slice 7 or 8 |
| 3 | Zero-eligible, unset operation, copy without folder in `previewDelete`: internal error, exit 1 | **Accept.** Matches spec S-1 (capability-level refusal) and AC-32 ("an unset choice cannot reach the preview"); exit 4 would hide a bug as a user cancel | Acknowledge |
| 4 | Invalid UTF-8 text refused; a quoted single space is a name | **Accept both.** The first keeps "the path shown is the path used" (S-5); the second is a legal name on Linux and macOS and is refused on Windows by the trailing-space rule | PO may note both in spec 4.4 |
| 5 | File layout and signature (folder from the operation) | **Accept.** The folder shown is the one that will be copied to | no |
| 6 | DEV-chosen wording (layout, placeholders, safe.bareRepository note, git message, re-ask text) | **Accept.** Constants, ASCII, present in the tests; S-7 leaves the wording to DEV | no |
| 7 | QA-S5-8 only for the command's folder messages; report path open | **Accept**, validated in section 4; carry to slice 7 | no |
| 8 | QA-S5-10 and Windows rename retries untouched | **Accept**, not in this slice | no |

## 10. Mutants of my own

37 valid mutants of the production files in the scratch copy, tested against DEV's slice 6 tests (names selected by pattern, plus the ports and visibility tests): **32 killed, 5 survived.** Killed: the 220 boundary (`>=`), trailing-space trim of reserved names, colon position (`i <= 2`), post-validation signal check, `git -C` in item 3, BR-12 without the non-fork condition, always-mark, two-pair quote trim, case-sensitive choice, no re-ask on too long, shortest-first longest name, suffix refusal removed, git check without the post-error context check, singular/plural prompt, unsanitized visibility, unredacted folder, confirmation without the post-answer signal check, `/` not a separator, `\\?\` not a device, no UTF-8 check, `\\.` only, no junction acceptance, no probe-removal error, no reserved-name refusal, no trailing-space refusal, controls by `< 0x20` only, no empty check, file-only and directory-only removal replaced by `os.Remove` and `os.RemoveAll` (Windows), limit 220 to 221, one superscript name dropped, archived marker removed.

Survivors:

| # | Mutant | Why it survives |
|---|---|---|
| S1 | `askFolderLine` without its `ctx.Err()` check | Redundant layer: `chooseFolder` checks again after validation, so the exit is still 4; the only change is that a probe is created and removed after a signal. No test asserts "no probe is created when the signal came with the answer" (QA-S6-7) |
| S2 | `previewDelete` without the check after the write | Redundant: `askConfirmation` checks first. Equivalent |
| S3 | probe created without `O_EXCL` | The name has 64 random bits, so a collision cannot be built in a test without an injectable random source. Equivalent in practice |
| S4 | no blank line before `Forks:` | Layout only, not tested (cosmetic) |
| S5 | quote strip guard `len(s) > 0` instead of `> 1` | The line `"` alone would then slice out of range and **panic**; no DEV test has a lone quote. The shipped code is correct and my test passes; add the case (QA-S6-7) |

DEV reports 36 mutants, 35 killed, M14 equivalent; I could not verify that list (I was not given it), and my own list above is independent.

## 11. Findings

All non-blocking.

| # | Severity | Finding | Reproduce | Suggested action |
|---|---|---|---|---|
| QA-S6-1 | nit | Three leading separators (`\\\.\x`, `\\\?\x`) are not device forms for the parser; the file system check refuses them as "it could not be checked". Nothing is created | `parseFolder` then `validateFolder` on those strings (Windows) | Optionally refuse any leading run of 3 or more separators in `windowsPathProblem` |
| QA-S6-2 | nit | A name with a character Windows forbids (`"`, `*`, `?`, `<`, `>`, `\|`) gives the vague "it could not be checked" | `validateFolder(root\a*b)` | Optionally refuse these in `windowsPathProblem` with a clear detail (this also covers a stray trailing quote after a Copy-as-path paste) |
| QA-S6-3 | nit | A missing folder under a parent that is a **file** says the parent "does not exist" | `validateFolder(file\x)` | Say "its parent is not a folder" (the check is already a stat) |
| QA-S6-4 | nit | When a signal arrives and the probe removal then fails, the message is only the cancel text, so the leftover probe path (SQ-7) is not shown | injected failing `removeFile` plus an armed context | Print the leftover line before the cancel line in that case, or accept as a rare edge |
| QA-S6-5 | nit | Item 3 uses `<folder>` without saying it is the new working folder | read `warnCopy[2]` | Optional wording; not a BR-08 mismatch |
| QA-S6-6 | non-blocking | Copier `destNameProblem` checks only the last destination segment and lacks the superscript names (the command stops them first) | compare `internal/adapters/gitcopy/internal/copier/paths.go` with `deleteprompts.go` | Close in slice 7 or 8 or record as accepted defense-in-depth |
| QA-S6-7 | non-blocking | Test gaps: lone `"` input (guards a panic, S5); no probe created when a signal arrives with the folder answer (S1); layout of the `Forks:` block (S4) | the mutants in section 10 | Add three small tests |
| QA-S6-8 | nit | The redaction mark shows as `[redacted]` (lower case) inside a lower-cased visibility, `[REDACTED]` elsewhere | render `INTERNAL` plus the sentinel as the visibility | Cosmetic; redact after lower-casing is not possible, so leave |
| QA-S6-9 | not slice 6 | A `standin-git.exe --version` process (PID 9056, started 2026-12-15 20:27:52, parent gone, from a `TestCheckGitVersions...` temp folder) was running before and after my runs; it is not from this slice and not from my runs | `Get-CimInstance Win32_Process -Filter "ProcessId=9056"` | The owner may stop it; a hung stand-in from an earlier run suggests a test that does not always kill its child (UC-05 slice 3 or 4 area); I did not touch it |

## 12. Carry-forwards for slices 7 and 8

1. Slice 7 wires `askDeleteOperation` and `previewDelete` into a command: prove through dispatch that no request leaves after the listing (AC-10, AC-11, AC-12 clauses), that `nocopy` starts no git process (AC-09) and nothing is created on every cancel (AC-13), and that a crash text never prints the folder.
2. Decide the report path for operating system texts (QA-S5-8): the command's folder messages are fixed English; the report and per-repository details still carry the OS text in the user's language.
3. Pass the production `Deps.GOOS` into `folderEnv.goos`; the test hooks `join`, `removeFile`, `removeDir` stay nil in production.
4. QA-S5-10 (peeled-only remote line accepted as empty) and the Windows rename retries stay open for slice 7 or later.
5. QA-S6-6 (copier destination segments and superscripts) and the three test gaps of QA-S6-7.
6. Linux and macOS: run the folder tests there when CI exists (AC-36); the Windows-only cases (junction, `icacls`) are skipped elsewhere by design, and the Unix probe removal (`unlink`, `rmdir`) is compiled and vetted only.
7. Still open, by plan: the drive-root missing-folder case (Q-5) belongs to the slice that owns it.
