# QA Validation: UC-06 Slice 5 (Report Rendering and Restore Commands)

> **Status:** QA validation, 2026-12-09. Issue [#12](https://github.com/LorenaMuralha23/repops/issues/12).
> **Under test:** the uncommitted working tree on branch `feat/12-slice5-report` (base `6b83b4e`). New: `internal/cli/report.go`, `restore.go`, `report_test.go`, `restore_test.go`, `restoreshell_test.go`, `restoreshell_windows_test.go`, `restoreshell_other_test.go`. Changed: `internal/core/exec/report.go` (comment only), `auth/probe.go` (comment only) and `probe_test.go`, `exec/{crash,interrupt,output,revalidate}_test.go`, `cli/selectharness_test.go` (argv helper entry in `TestMain`), `docs/decisions.md` (D-058), the UC-06 spec and plan.
> **Checked against:** [UC-06 spec](../specs/uc-06-execution-safety-and-report.md) §4.9, §4.11, §4.12, §5, §6, AC-18, AC-19, AC-22, S-12..S-14 and the D-058 clarification; [implementation plan](../architecture/plans/uc-06-implementation-plan.md) §7, §7.1; [plan review](plan-review-uc-06.md) QA-P6-02; slice [2](validation-uc-06-slice-2.md), [3](validation-uc-06-slice-3.md) and [4](validation-uc-06-slice-4.md) validations (QA-V87, V89..V93).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`, PowerShell 7.7.0, Windows PowerShell 5.1.26100, cmd.exe, Git for Windows `sh` (GNU bash 5.3.9, cygwin build). Mutations and extra shell cases ran on scratch copies outside the repository. No GitHub call, no real git, no interactive command.

## Verdict

**Approve.** No blocking finding. Eight non-blocking findings (section 14) and the points for the owner in sections 11 and 14 (QA-V94, QA-V97, wording).

What the approval covers: the renderer and the restore-command builder as pure functions, tested with fixtures and in four real shells. What it does not: the program still has no caller of either (section 8), the stopping notice, the exit code and the short crash message are slice 6, and the real `git` and real copy paths are #14.

Nothing found renders a non-success as a success, shows a credential, lets an untrusted string forge a line or carry a control, bidi or format character, or runs an attacker-chosen command through a restore command. All of that was tried, not only read (sections 4 to 6).

## 1. Scope

| Check | Result |
|---|---|
| New dependency, `go.mod`, `go.sum` | None. `git diff --stat go.mod go.sum` is empty; `go mod verify` passes; `go mod tidy -diff` is empty |
| Wiring | None. No non-test file calls `renderReport`, `writeReport` or `restoreLines`. `go list -deps ./cmd/repops` now **lists** `core/exec` and `core/plan` (the report types are imported by `cli/report.go`; it did not before). `go tool nm` on the built binary shows only `exec.init`, `exec.inittask` and one package variable: no `Execute`, no `renderReport`, no `quotePath`. See QA-V98 |
| Contact with GitHub, network, files | `report.go` and `restore.go` import only `fmt`, `io`, `runtime`, `strings`, `time` and internal packages (a test pins that no `os`, `net`, `log`, `os/exec` import is added). The shell tests run only in `t.TempDir()` and check that the working folder stays empty |
| Production code changed outside the slice | `exec/report.go` and `auth/probe.go`: comments only (verified with a diff that drops comment lines: empty). No behavior change |
| Spec, plan and decision edits | D-058 and three spec lines, one plan sentence (section 9) |
| Hygiene | The 18 changed and new files scanned: no control, bidi or format character, no CR, no BOM; the only non-ASCII is the section sign in comments (and an em dash in an old `decisions.md` row). No local path, e-mail, token or key (the only token-shaped strings are the sentinels `ghp_ABCDEFGHIJ...` and `sentinel-...` in tests) |

## 2. Build and tests

```
$ gofmt -l internal cmd                                       -> (empty)
$ go vet ./...   (GOOS=windows, linux, darwin)                -> exit 0 each
$ go build ./... ; go test -count=1 ./...                     -> every package "ok" (cli 44 s)
$ go test ./internal/cli -run 'TestReport|TestQuote|TestRestore|TestWriteReport|TestIsAbs|TestShellHarness' -count=3 -> ok (84 s)
$ go test -cover ./internal/cli                               -> 98.2%
$ git diff --check                                            -> exit 0
```

Coverage of the new code: every function 100% except `retryText` 83.3% (the "under one second" branch is not tested, QA-V99). The shell tests ran, not skipped: `TestRestoreCommandsInPOSIXShell` (6.5 s), `...InPowerShell` (9.9 s, both `pwsh` and `powershell` subtests), `...InCmd` (5.4 s), `TestShellHarnessCatchesBrokenQuoting` (0.7 s); no `SKIP` line in the verbose output.

## 3. Report rendering against the spec

Rendered with a fixture of all five outcomes, a rate-limit stop and two copies (scratch test, not committed). Excerpt:

```
Stopped: rate limit reached
  retry after: 2026-12-09T16:30:00Z

Succeeded (2)
  owner/repo-1
      local copy: /backups/repo-1
  owner/repo-2
Skipped (1) ... Failed (2) ... Unknown (1) ... Not executed (not started) (2)
Next steps
  - rate limit reached: run again after the retry-after time, when it is known.
  ...
Restore and re-publish a copy: ...
Totals
  succeeded: 2   skipped: 1   failed: 2   unknown: 1   not executed (not started): 2
```

| Spec point | Result |
|---|---|
| §4.12 order: notice, groups (succeeded, skipped, failed, unknown, not executed), next steps, restore text, totals | Match (code order and `TestReportLayout`) |
| Empty groups omitted; totals show all five with zeros | Match; an empty report still prints `Totals` with zeros (D-035) |
| Reason, detail and retry after as separate labeled lines; no joined line | Match. `detailText` gives phrase, `phrase: text` or text alone (S-8). A mutant that joined reason and detail was killed by 7 tests |
| Retry after: only for "rate limit reached" as reason or as detail phrase; UTC RFC 3339 or the wait; omitted when neither | Match. Mutants "always" and "reason only" killed |
| `owner/name` in full, no identifier, one line per repository | Match |
| Local copy path and incomplete folder; the incomplete folder is labeled "(not a copy)" and is never used in a command | Match (mutant that added it to the copy list killed) |
| Not executed under a heading that says "not started"; not counted as failed | Match: heading `Not executed (not started)`; both count mutants killed |
| Next step once per distinct cause, §6 table order | Match for all 19 reasons (`TestReportNextSteps`); a skipped or succeeded entry adds none |
| Restore text once, only with a verified copy, before the totals | Match |
| Succeeded entry shows no reason; every other entry shows a reason (`none given` when empty) | Match; a mutant that showed the reason on a success was killed |
| An outcome that is none of the five (zero value, `Outcome(99)`) | Shown in its own group `Unrecognized outcome (n)` with its reason, counted on a sixth totals line, never in `succeeded`. `status.Classify` also treats it as undone. Mutants "counted as success", "hidden", "not counted" killed |

## 4. Hostile text and credentials (AC-22)

`TestReportHostileText` puts an ESC sequence, LF, CR, U+202E, a forged `evil/inject` line, a forged `reason:` line and every form of two sentinel credentials (raw, four base64 variants, with and without `x-access-token:`, URL-encoded) into owner, name, reason, phrase, detail text, copy path, incomplete folder and the stop reason, for `linux` and `windows`. It passes, and my mutations show each field is covered: dropping the redaction, the sanitizing, or the cleaning of the name, reason, detail, copy path, incomplete folder or stop reason is killed in every case.

My own rendering with a hostile entry (owner ending in U+202E, a name with ESC `[2J` and a newline plus a forged entry line, a detail with an OSC title sequence, U+2066 and a sentinel, a path with `$` and U+2019 followed by `; calc`) gave:

```
  o\u202e/n\x1b[2J\n  forged/entry
      reason: refused by GitHub
      detail: msg [REDACTED] \x1b]0;title\x07 \u2066
      local copy: C:\b\a$b’; calc
```

One name line, one reason line, the sentinel redacted, all controls visible as escapes. The U+2019 in the path is a real character in the "local copy" line, which is correct for a path shown to be read (no terminal effect).

Redaction uses `Report.Credentials` (`Reveal()` of each secret) through `text.Redact`, then `Sanitize`. `TestReportRedactsWithTheCredentialsOfTheRun` shows that without the credentials a non-pattern sentinel stays in the text, so the test does prove that the field is what redacts; a token-shaped string is redacted even when it is not a credential of the run.

Limits, inherited and not slice 5 regressions:

- **QA-V94.** `text.Sanitize` (the UC-02 §3 set, which UC-06 §6 names) neutralizes controls, Cf and Zl/Zp. It does **not** neutralize invisible characters outside Cf: U+3164 and U+115F (Hangul fillers), U+2800 (Braille blank), U+FE0F and U+180B (variation selectors), U+034F, U+FF9F, and the Zs spaces U+00A0, U+2003, U+3000 (checked by running `Sanitize` on each). They cannot forge a line or move the cursor; they allow look-alike names or a blank-looking path or message. GitHub restricts repository names; messages and paths are the exposed fields. A path with one of them is still written exactly in a restore command (the shell receives it unchanged), so the commands stay correct.
- Redaction runs before sanitizing, so a credential split by an invisible character in an untrusted string would not match. Nothing in RepOps produces such a string; no change requested.
- The token-shaped pattern also redacts a legitimate path component such as `ghp_notes`; the restore command then falls back to the placeholder. Fail-safe.

## 5. Restore commands: real shells

### 5.1 The code's decision

`quotePath` gives, for the system RepOps runs on:

| Case | Result |
|---|---|
| Not absolute, empty, changed by redaction or sanitizing | `COPY_PATH` |
| Linux, macOS | POSIX single quotes, each `'` as `'\''` |
| Windows, ASCII `"` or trailing `\` | `COPY_PATH` |
| Windows, no `$`, backtick, `%`, U+201C, U+201D, U+201E | ASCII double quotes (PowerShell and cmd) |
| Windows, otherwise | PowerShell single quotes, each of U+0027, U+2018, U+2019, U+201A, U+201B doubled with itself; a line says "for PowerShell only. Do not run them in cmd." |

### 5.2 The set of PowerShell quote characters, measured

DEV and the plan name seven code points. I checked all of the BMP in both PowerShells by parsing `'a<c>b'` and `"a<c>b"` with `[Parser]::ParseInput` and testing whether the string stays one token:

```
PS 7.7.0     single-quote-terminating: U+2018 U+2019 U+201A U+201B   double-quote-terminating: U+201C U+201D U+201E
PS 5.1.26100 single-quote-terminating: U+2018 U+2019 U+201A U+201B   double-quote-terminating: U+201C U+201D U+201E
```

Exactly the code's sets, in both. (Characters outside the BMP are surrogate pairs and are not quotes to the tokenizer.) U+201F, U+2032, U+FF07, U+FF02, U+00AB and U+00BB are not quote characters and need no special form.

### 5.3 DEV's tests

The shell tests write every command into a script (PowerShell, with a BOM so 5.1 reads UTF-8) or a command line (cmd, `/d /v:off /s /c`; sh), with `git` replaced by a copy of the test binary that prints each argument in base64, and require the argument to equal the path byte for byte and nothing else to run or be created. They passed three times in a row. A deliberately broken quoting is caught by `TestShellHarnessCatchesBrokenQuoting`.

### 5.4 My own cases

I added `qa_extra_test.go` to a scratch copy and ran it in the same harness in PowerShell 7, Windows PowerShell 5.1, cmd and Git `sh`. All passed (`ok`).

| Shell | Cases |
|---|---|
| PowerShell 7 and 5.1 and cmd, double-quoted form (31 base paths plus the five single-quote characters each in two attack shapes) | `a b & whoami`, `O'Brien`, `a'b'c`, `!bang`, `^caret^`, `&calc`, leading `-` in the name, `--upload-pack=evil`, two and four consecutive backslashes, `\\?\C:\...` and `\\.\C:\...`, `#`, `{}`, `@`, `,`, `=`, `;`, `~`, `*?`, `[a]`, `\|<>`, `()`, trailing space, `c:/x/lower slash`, a UNC path with two spaces, non-ASCII, U+FF07, U+2032, U+FF02, U+201F, U+00AB/U+00BB, U+2013; each of U+0027, U+2018, U+2019, U+201A, U+201B followed by ` ; whoami ; <same>#` and by ` & whoami & <same>` |
| PowerShell 7 and 5.1, single-quoted form (20) | `$(whoami)`, `${env:PATH}`, `$env:PATH`, `a$b'; whoami; '`, ``a`$b``, a lone backtick, `%PATH%`, `%a%&whoami`, `a%` plus U+2019 plus `; whoami;`, `\\srv\share$\x`, `$` plus each of U+201C, U+201D, U+201E with the same payload, `$` plus U+2018 doubled, `$$$`, `$'`, `$''`, `$` plus U+201B three times, two backslashes plus `$` |
| `sh`, run from a script file (17) | `a'b`, `a'\''b`, `'; whoami; '`, a trailing backslash, `a\'; whoami; '`, `!bang`, `$(whoami)`, a backtick command, `--upload-pack=x`, `a b\`, non-ASCII plus U+2019, `/`, `//x`, `a\\b`, `*`, `~`, U+00A0 |
| Placeholder (14, no shell) | `C:\x\a b\`, `C:\x\a"b`, `a"; whoami; "`, `C:\`, `C:\x\"`, `rel\path`, `\x\y`, `C:`, `C:x`, a newline, an ESC sequence, U+202E, `a$b\`, `\\server\share\` |

Every argument received equalled the path and nothing else ran, in every shell. The three-times run of DEV's suite plus mine is the evidence; nothing was skipped.

Findings from this work:

- **The trailing-backslash placeholder is necessary, not over-cautious.** `argv.exe "C:\a b\" NEW_FOLDER`: PowerShell 5.1 passes one argument `C:\a b" NEW_FOLDER` (the closing quote is read as escaped); PowerShell 7 passes two. The same would apply in a program using the C runtime parser from cmd. So the placeholder is right.
- **QA-V95.** `TestRestoreCommandsInPOSIXShell` runs `sh -c <line>`. On Windows, Git's `sh` receives the command line through the MSYS parser, which collapses a double backslash: `'/x/a\\b'` reaches git as `/x/a\b`. In my first run this was a false failure; from a script file the same line gives `\\` exactly (I verified both with an argument printer). So the harness cannot test a path with two consecutive backslashes on Windows; the code is right.
- **QA-V96.** The double-quoted Windows form is described to nobody as PowerShell or cmd only. In Git Bash on Windows (the `sh` that is also installed with Git for Windows), `"\\server\share\x"` reaches git as `\server\share\x` (verified), and in an interactive bash `!` inside double quotes is a history expansion. Neither is command injection (the user chooses the destination folder; GitHub repository names cannot hold these characters) but the path would be wrong. Also unverified: a `git.cmd` shim (plan 7.1 already requires a native `git.exe` for the tests; real Git for Windows installs `git.exe`).
- cmd with delayed expansion on still expands `!` inside quotes: already a recorded limitation (plan 7.1, test comment). I did not retest it.

### 5.5 The decision to use ASCII double quotes for a path with only `'`

**Accepted.** The alternative for the `'` case is the PowerShell single-quoted form, which cmd cannot read, and which would then force the "PowerShell only" line on every path with an apostrophe (common in user folders, for example `O'Brien`). Double quotes carry a path with `'` unchanged in PowerShell 7, 5.1 and cmd (`C:\x\O'Brien\repo`, `a'b'c`, `a' & whoami & '`, `a' ; whoami ; '`: all passed). The exclusions (`$`, backtick, `%`, three smart double quotes, ASCII `"`) are exactly what each shell would otherwise act on, measured in 5.2. The five-single-quote doubling in the other form is correct in both PowerShells. The split is also what the approved plan 7.1 prescribes (D-056), so it is not a deviation.

## 6. Placeholder cases

The placeholder is `COPY_PATH`, with no angle brackets (a test asserts none: they are redirection syntax). It is shown for a relative path, an empty path, a path that sanitizing or redaction would change, an ASCII `"` or trailing `\` on Windows. The text then says what it stands for and to put the path between quotes. With no verified copy there is no restore text at all (`TestReportRestoreText`, mutant "restore text without copies" killed). An incomplete folder is never a candidate. When the first copy path cannot be quoted and a later one can, the later one is used (tested).

One thing worth knowing, not wrong: the paths listed in "local copy:" lines are the redacted and sanitized text, while a command uses the raw path only when redaction and sanitizing change nothing. So the user can never copy from a command a path that differs from the real one.

## 7. Output: one write, never a file

`writeReport` is `io.WriteString(w, renderReport(r))`: one `Write` call on the writer (a test counts it) and the error is returned. Nothing in the two files opens a file. The `os`, `net`, `log`, `os/exec` imports are asserted absent. Mutant "two writes" killed.

## 8. D-058 and the spec edits

| Text | Says | Verdict |
|---|---|---|
| `docs/decisions.md` D-058 | The interrupt notice only when it cut something short (a repository not started because of it, or a started one ended "interrupted"); the same for an output failure that arrives then; exit status unchanged; owner's words "Não mostrar (recomendação do QA)" | Matches the owner's answer for the interrupt. See QA-V97 for two small points |
| Spec header line, §4.9 bullet, §4.12 item 1, S-13 row | Marked "Clarified by D-058", say the same, and say the exit status does not depend on it | Match the decision. The §4.9 bullet adds "or with the copy detail 'interrupted'", which D-058 does not list (it is the same thing: an interrupted copy is `failed` "local copy failed" with detail "interrupted") |
| `exec.Report.Stop` comment | States the rule and that the exit status does not depend on it | Matches D-058; closes the comment part of QA-V89 |
| Tests (QA-V89) | `TestNoStopWhenNothingWasCutShort`: four cases (interrupt during a refused last change, after it was recorded, output failure during and after the last change) all leave `Stop` empty | Pins both halves of D-058 |
| Plan §6.5 sentence on `ProbeAccess` | Reworded to what the code does ("any other failure while the interrupt is set is interrupted") and marked "wording corrected by QA-V90" | Behavior unchanged (verified: only comments differ in `probe.go`); but it edits an Approved plan. See QA-V97 |

## 9. DEV's carried items

| Item | Status |
|---|---|
| QA-V87 (really absolute paths per system in restore tests) | **Done in the tests**: `C:\...`, `D:/...` and UNC for Windows, `/...` for POSIX; relative paths give the placeholder. The real-copier half stays with #14 |
| QA-V89 (comment, test, owner question) | **Closed** (section 8) |
| QA-V90 (probe sentence, comment, test) | **Closed**: comment and plan sentence aligned, test added for network, 5xx, 404 under an interrupt |
| QA-V91 (2), (3), (4) | **Closed**: `Report.Credentials` after a panic in the check, a stray `context.Canceled` is not an interrupt, no spacing wait after a stop. (1) (the unreachable `default` branch of `prepare`) was not added; it is unreachable through the public API, as slice 4 said |
| QA-V92 (slice 6), QA-V93 (#14), QA-V86 (#14) | Unchanged, carried |

## 10. The six deviations and ambiguities

The task named six deviations or ambiguities by DEV, but their list was not in the material given to QA. I judged every departure from the plan or the spec text that I found in the code, and I list them here so the orchestrator can match them:

| # | Departure | Judgment |
|---|---|---|
| 1 | Trailing backslash on Windows gives the placeholder (not in plan 7.1) | **Justified**; reproduced in PowerShell 5.1 (section 5.4). Add to plan 7.1 text when convenient |
| 2 | Group `Unrecognized outcome` and a sixth totals line, shown only when present | **Good**: the spec has five outcomes only, and hiding or counting such an entry would be the one real danger (a wrong outcome shown as success). Mutants killed. No owner decision |
| 3 | `none given` for a non-success entry without a reason | **Acceptable**: it makes the defect visible and never reads as a reason from the closed list |
| 4 | `Stop` notice rendered as `Stopped: <reason>` plus `  retry after:`; the notice names the reason only | **Acceptable** (spec fixes none of the wording) |
| 5 | The restore commands use the first path that can be quoted, from any entry that has a `CopyPath`, including a `failed` or `unknown` one | **Correct**: spec §4.12 item 4 and §8 say a copy path is reported whatever happened afterwards |
| 6 | The argv helper entry in `selectharness_test.go` `TestMain` (a test file of an earlier slice, a 3-line addition) | **Acceptable**: it is test-only and needed to make the test binary act as `git`; it is only active with `REPOPS_TEST_ARGV_HELPER=1`, which only the shell tests set for their children |

## 11. Headings and labels (wording)

The spec fixes the order, not the words (§6 says "not final copy"). Current choices: `Succeeded (n)`, `Skipped (n)`, `Failed (n)`, `Unknown (n)`, `Not executed (not started) (n)`, `Next steps`, `Restore and re-publish a copy:`, `Totals`, lines `reason:`, `detail:`, `retry after:`, `local copy:`, `incomplete copy folder: ... (not a copy)`, `Stopped: ...`.

**Acceptable as they are.** Small points the owner may want to pick, none blocking: (a) `Not executed (not started) (2)` has two parenthesized parts; (b) the "unknown" next step reads `verify on GitHub: verify on GitHub before running again.` (the cause and the step repeat the same words); (c) the credential steps say "log in again" without naming the command (`repops login`); (d) `Stopped: interrupted` is terse. A wording pass can wait until #13/#14 show the report in a real preview-and-run flow.

## 12. What slice 6 must test

1. **The wiring writes the report once, to standard output**, and the same writer failing is `Observer.OutputFailed` (AC-30); a test that the report is attempted when it fails and that the exit status follows the outcomes.
2. **The short internal-error message on a crash goes to standard error.** The report body does not mention `Report.InternalError`: a crash after the last repository with all `succeeded` renders as an all-success report (exit 3 or 1 from the class). The message is the only sign (QA-V100).
3. **D-058 end to end**: a real interrupt during the last change (no notice in the report, exit as per §5), and one that cuts a repository short (notice, exit `3` or `1`). The stopping notice on standard error is separate and always shown.
4. **`Report.Credentials` is filled from the pre-execution check on every path**, including a panic inside the check (QA-V91 (2) is tested at executor level); AC-22 with the real child process, including the file search for sentinels.
5. **`renderReport` uses `runtime.GOOS`**: a test that the production entry point passes the real system, and the Windows/Unix paths from the real destination folder (an absolute path from the copier, QA-V87 half for #14).
6. **QA-V92 (a) to (d)** (atomics for the observer flags, a notice that does not claim a repository started, SIGPIPE, the second interrupt, the "log in again" text), and AC-23.
7. **A real-terminal look at the report** (colors are not used; line width and wrapping of a long path or message) in the manual check of #13/#14.

## 13. Mutations (scratch copy, outside the repository)

Report rendering (`report.go`): 31 valid mutants, 27 killed, 4 survived (two equivalent, two test gaps):

| Survivor | Judgment |
|---|---|
| `retry after` of the notice not sanitized | Equivalent: the text is built from a time or a duration, not from untrusted data |
| Skipped entries' reasons counted as next-step causes | Equivalent: a skipped entry never carries a reason of the closed list |
| `Stop.Reason` not added to the next-step causes | **Test gap** (QA-V99): in every fixture an entry carries the same reason. In production a stop always comes with an entry that has it, so no user-visible effect today |
| Wait threshold for rounding (`r.Wait >= time.Second` changed) | **Test gap** (QA-V99): only 90 s is tested; the sub-second branch (83.3% coverage) and the rounding of 1.4 s are not |

Killed, among others: no redaction; no sanitizing; each field uncleaned (name, reason, detail, copy path, incomplete folder, stop reason); unrecognized counted as success, hidden or not counted; not executed counted as failed or failed including not executed; groups swapped; heading without "not started"; reason and detail joined; skipped reason hidden; retry after on every entry or on reason only; incomplete folder offered as a copy; no `none given`; reason shown on a success; two writes; zero totals dropped; local time instead of UTC; credentials not revealed; restore text without the first-copy rule.

Restore commands (`restore.go`): 23 valid mutants, **all 23 killed** (one more, a malformed pattern, did not build and is not counted). Killed: the changed-path check removed; the absolute-path check removed; the trailing-backslash check removed; the ASCII double quote check removed; `%`, `$`, backtick each dropped from the double-quote exclusions; each of U+201C, U+201D, U+201E dropped from the smart double quotes; each of U+2018, U+2019, U+201A, U+201B and the ASCII apostrophe dropped from the single-quote set; no doubling; doubling with an ASCII quote instead of itself; POSIX quotes not escaped; the PowerShell-only line removed; "first path" instead of "first path that can be quoted"; always the first path; the placeholder with angle brackets; restore text without copies. The tests that kill the smart-quote mutants are the real-shell ones (the table tests alone would not catch a wrong set), which is the point of QA-P6-02.

## 14. Previous findings and new findings

| ID | Status |
|---|---|
| QA-V87 | **Closed for the tests of this slice**; the copier half stays with #14 |
| QA-V89, QA-V90 | **Closed** |
| QA-V91 | **Closed** except the unreachable branch (1) |
| QA-V86, V92, V93 | Carried (V92 to slice 6, V86 and V93 to #14) |

New findings, all **non-blocking**:

| ID | Finding | Recommendation |
|---|---|---|
| QA-V94 | `Sanitize` leaves invisible characters outside Cf (Hangul fillers, Braille blank, variation selectors, U+034F) and Zs spaces (inherited from UC-02, the set UC-06 §6 names). Visual look-alikes only; no line forgery, no terminal effect; restore commands stay exact | Not in this slice. Open a follow-up for the shared `text` package (affects `list`, `select` and the report together), owner to decide |
| QA-V95 | The POSIX shell test uses `sh -c` on Windows, where MSYS collapses `\\` before the shell sees it, so a path with two backslashes cannot be tested that way (it passes from a script file, verified) | Run the line from a script file in the POSIX shell test and add a `\\` case |
| QA-V96 | The double-quoted Windows form is not stated as "PowerShell or cmd". In Git Bash on Windows a UNC path loses a backslash inside double quotes, and `!` can be expanded in an interactive session; a `git.cmd` shim is unverified | Add "for PowerShell or cmd" to the text of the double-quoted form, as the `$`/`%` form already says "PowerShell only"; record Git Bash and `git.cmd` as limitations in the plan 7.1 |
| QA-V97 | (a) D-058 names an output failure as covered by the same answer, but the owner's quoted words answer the interrupt question only; QA's slice 4 text said the output failure "follows the same answer". (b) The spec §4.9 line adds the copy-detail case. (c) The Approved plan §6.5 sentence was edited (QA-V90) without an owner decision. All three say what the code does and none changes behavior | The orchestrator should confirm with the owner that (a) was part of the question shown, and record (c) at the gate. No code change |
| QA-V98 | `cmd/repops` now has `core/exec` and `core/plan` in its dependency graph (the report types). The linker drops them (only `exec.init` remains), but the slice 4 condition "no caller of the executor" is now checked by `nm`, not by `go list` | Slice 6 expectation; update the condition's check in the next validation |
| QA-V99 | Two test gaps in the report: a `Stop.Reason` without an entry that carries it still gets its next step; the wait rounding and the sub-second wait are not tested | Add both cases when slice 6 touches the file |
| QA-V100 | The report does not say that the run crashed (`Report.InternalError` is not rendered); a crash after the last repository with all `succeeded` shows an all-success report | Slice 6: short error on standard error (spec §6), tested; no change in the renderer needed |
| QA-V101 | Test comment and code claim "cmd with delayed expansion would still expand `!`" as a limitation without a test that records it | Optional: one scratch-style test that documents it |

## 15. Hygiene

See section 1. The scratch copies, scripts and logs are under the session scratchpad and are not versioned.

## 16. Limitations

- Windows only; Linux and macOS were vetted, not run. The POSIX form was run in Git's `sh` (a cygwin build), not in `dash`, `zsh` or macOS `sh`. The Windows forms were run in PowerShell 7.7.0, Windows PowerShell 5.1 and cmd.exe only.
- Real `git` was never run; the helper prints arguments. A `git.cmd` shim or a PowerShell with `PSNativeCommandArgumentPassing` set to another mode was not tried.
- Interactive typing or pasting into a shell was not simulated; scripts and `cmd /c` were used (equivalent for parsing, not for history expansion).
- Rendered output was read in a text buffer, not in a real terminal; no wide-character, wrapping or color check.
- "Equivalent" mutants were judged by reading.
- The six DEV deviations were not listed in the request; section 10 lists those I found.
- No commit, push, PR, board change or GitHub comment was made. The `[QA]` evidence is not yet on #12, and `docs/project-status.md` still reads as before slice 5.
