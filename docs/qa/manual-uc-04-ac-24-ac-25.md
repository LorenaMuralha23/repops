# UC-04 AC-24 and AC-25: Manual Procedure with the Visibility Harness

- **Status: Run by the owner on 2026-12-10 in Windows Terminal, PowerShell 5.1 in classic conhost and cmd in classic conhost: steps 1 to 8 and B1/B2 passed in all three, step 9 and the D-062 observations recorded, B3 not verified (allowed), B4 observed. Evidence on [#13](https://github.com/LorenaMuralha23/repops/issues/13).**
- **Original status: Prepared, not run.** Written by DEV in UC-04 slice 6 ([plan](../architecture/plans/uc-04-implementation-plan.md) §10.1, §10.2). The owner runs it; DEV and QA never claim AC-24 or AC-25 as done. Evidence goes on [#13](https://github.com/LorenaMuralha23/repops/issues/13) as described in "What to record".
- **Spec:** [UC-04](../specs/uc-04-change-visibility.md) §7 "Manual steps A" (AC-24, steps 1 to 9, with the three observation items approved by D-062) and "Manual steps B" (AC-25, steps B1 to B4; B3 reduced to standard error by OQ-8). The steps below follow the spec's numbering; where this document adds key presses or commands, the spec's expected results are unchanged.
- **No GitHub, no keychain.** The harness never contacts GitHub, never reads or writes the system keychain and writes no file. Do **not** run the real `repops visibility` for these steps: in a real terminal it reads your repositories from GitHub and changes them if you confirm.
- Windows only (D-025). The Unix variants wait for CI.

## 1. What the harness is

The package `internal/cli` test binary, built with `go test -c`. With `REPOPS_VISIBILITY_HARNESS=1`, the package's `TestMain` runs the **production** `repops visibility` before any test: the dispatcher, the terminal check on the real standard input and output, the guard, the permission check, the listing, the selection view, the target prompt, the preview, the confirmation prompt, the input discard, `runBatch` with the real visibility operation and executor, and the signal handling. Only the outside world is fake:

- a fake credential store holding a fake credential;
- a fake GitHub gateway that answers the guard (permission `repo`) and returns the fixture below as the listing;
- a fake repository gateway that keeps the fixture in memory: a re-check returns the current state, a change request changes it and answers like GitHub. Nothing is kept after the process ends.

The exit code is RepOps' exit code. After the command has returned, the harness prints one summary on standard error, for example:

```
[harness] fake GitHub: 3 repository reads, 3 change requests; nothing left this computer
[harness] changed octo-user/priv-1: public
```

"0 change requests" is how you see that nothing was changed (spec step 2: "the harness shows no PATCH"). The summary is harness output, not RepOps output.

Without `REPOPS_VISIBILITY_HARNESS=1` the binary runs the package tests instead; do not run it that way for these steps.

### Fixture (fake data, owner `octo-user`)

The view sorts by name. With the filter `priv` it shows the eight private repositories in this order; with `pub`, the three public ones.

| Name | Listed as | Notes |
|---|---|---|
| `priv-1` | private | |
| `priv-2-medium` | private | |
| `priv-3-a-somewhat-longer-name` | private | |
| `priv-4` | private | |
| `priv-5-xy` | private | |
| `priv-6` | private | |
| `priv-hostile-...` | private | the name holds a title-setting sequence, a bell, a right-to-left override (U+202E) and a clear-screen sequence; RepOps must show them as visible escape text (a backslash followed by `x1b`, `x07`, `u202e`). Such a name cannot exist on GitHub, and the real client would refuse it before any request (AC-19); the fake accepts its change only so that the preview and the report can show it |
| `priv-long-xxx...` | private | exactly 100 characters |
| `pub-1`, `pub-2`, `pub-3` | public | |
| `forked-copy` | private, fork | always skipped ("fork: visibility cannot be changed" for public, "already private" for private) |
| `old-archived` | private, archived | skipped "archived" for public |

### Delay

`REPOPS_VISIBILITY_HARNESS_DELAY` (a Go duration from `0s` to `1m`, for example `5s`; unset means none) slows the harness down in three places: a pause after the preview is written and before the confirmation prompt appears (step 6), and the same wait inside every fake re-check and every fake change request (step B1). A Ctrl+C ends a pause or a re-check at once; a change request already sent always finishes, as on GitHub. An invalid value prints a harness error and exits `2`. Keep it at `5s` or less: the executor gives a change request 30 seconds.

## 2. Preparation (once, PowerShell, repository root, at the commit being checked)

```powershell
$env:GOTOOLCHAIN = "local"
git status --short                                   # expected: no output (clean tree)
git rev-parse --short HEAD                           # record the commit
go version                                           # record
[Environment]::OSVersion.Version                     # record the OS build
$t = Join-Path $env:TEMP "repops-uc04-manual"
New-Item -ItemType Directory -Force $t | Out-Null
$h = Join-Path $t "repops-visibility-harness.exe"
go test -c -o $h ./internal/cli                      # the test binary; not the shipped binary
$LASTEXITCODE                                        # expected: 0
Set-Content -Encoding ascii -Path (Join-Path $t "b3.cmd") -Value @(
  '@echo off',
  '.\repops-visibility-harness.exe -test.run=TestVisibilityHarness 3>&1 1>&2 2>&3',
  '>CON echo harness exit code %ERRORLEVEL%')        # used by step B3 only
```

## 3. Session setup (in every window that runs the harness)

PowerShell:

```powershell
$t = Join-Path $env:TEMP "repops-uc04-manual"; $h = Join-Path $t "repops-visibility-harness.exe"
Push-Location $t                                     # any stray file would land in the temp folder
$env:REPOPS_VISIBILITY_HARNESS = "1"
$env:TEA_DEBUG = "true"; $env:TEA_TRACE = "trace.log"   # RepOps must ignore both: no file may appear
$PSVersionTable.PSVersion                            # record
```

Run the harness with `& $h "-test.run=TestVisibilityHarness"; $LASTEXITCODE`. Keep the quotes: Windows PowerShell 5.1 splits an unquoted `-test.run=...` at the dot.

cmd:

```bat
cd /d "%TEMP%\repops-uc04-manual"
set REPOPS_VISIBILITY_HARNESS=1
set TEA_DEBUG=true
set TEA_TRACE=trace.log
ver
```

In cmd, run the harness with `.\repops-visibility-harness.exe -test.run=TestVisibilityHarness` and then `echo %ERRORLEVEL%`.

Delay on and off: PowerShell `$env:REPOPS_VISIBILITY_HARNESS_DELAY = "5s"` and `Remove-Item Env:REPOPS_VISIBILITY_HARNESS_DELAY`; cmd `set REPOPS_VISIBILITY_HARNESS_DELAY=5s` and `set REPOPS_VISIBILITY_HARNESS_DELAY=`.

**Terminals** (spec: Windows Terminal, PowerShell/conhost, cmd):

- Windows Terminal with PowerShell (record the version from About);
- PowerShell in conhost: from any shell, `conhost.exe powershell`;
- cmd in conhost: `conhost.exe cmd`.

Record which window host each one really was (on some machines new consoles open in Windows Terminal; the step zero spike saw that, [validation-uc-04-step0.md](validation-uc-04-step0.md)). Optionally, at the owner's choice, repeat steps 3 to 6 on a classic console as well (AC-24).

**After every run**, before the next one: the shell prompt is back, the cursor is visible, typed text echoes, there are no leftover colors, the window title did not change, and no stray command ran (for example a `3` or `y` that the shell tried to execute). At the end of the session, `Get-ChildItem $t` (cmd: `dir`) shows only `repops-visibility-harness.exe` and `b3.cmd`.

**Keys in the selection view** (UC-03): type to filter, Up/Down to move, Space to select or unselect, Enter to continue, Ctrl+U to clear the filter, Esc or Ctrl+C to cancel.

## 4. Manual steps A (AC-24): prompts, paste, Ctrl+C

Do steps 1 to 9 in each of the three terminals. "Select the A1 set" means: start the harness, type `priv`, press Space (selects `priv-1`), press Down six times and Space (selects `priv-hostile-...`), press Down and Space (selects `priv-long-...`), then Enter.

1. Select the A1 set, then at "Make the selected repositories public or private? Type public or private:" type `public` and Enter. Expected:
   - "Make 3 repositories public." and "Will change (3):" listing `octo-user/priv-1`, the hostile name and the full 100-character name, each followed by "(now private)", one per line (the long one may wrap at the window edge, but it is complete);
   - the hostile name appears as visible escape text: no title change, no screen clear, no color, no bell, and the text after the right-to-left override still reads left to right;
   - "Warnings for making repositories public:" with four numbered statements, the second one naming the GitHub Actions history and logs;
   - the prompt "3 repositories will become public; type 3 to confirm: " is the last line.
2. Type `2` and Enter. Expected: "repops visibility: cancelled; nothing was changed", exit `4`, the summary shows `0 change requests`; the after-run checks hold.
3. Select the A1 set again, type `public`, and at the confirmation prompt press **Ctrl+C**. Expected: the same cancel message at once (no extra key needed), exit `4`, `0 change requests`, terminal usable.
4. Select the A1 set again and press **Ctrl+C** at the target prompt. Expected: the same.
5. Paste test. How to paste: in Windows Terminal, Ctrl+V or right-click; it may ask before pasting several lines (its multi-line paste warning): accept the dialog and record that it appeared. In conhost, right-click (or Ctrl+V where enabled). Prepare the clipboard **in a second window** (not the one that runs the harness): `Set-Clipboard -Value ("public" + [char]13 + [char]10 + "3" + [char]13 + [char]10)`. Select the A1 set, then paste at the target prompt. Expected: the target prompt takes `public`, the preview appears, and the confirmation prompt **still waits**: the `3` was discarded. Press Enter (an empty answer): cancelled, exit `4`, `0 change requests`, and no `3` is echoed or run by the shell afterwards. Record whether the terminal marked the paste and what happened.
   Repeat with the private direction: clipboard `Set-Clipboard -Value ("private" + [char]13 + [char]10 + "y" + [char]13 + [char]10)`; start the harness, type `pub`, select `pub-1` and `pub-2` (Space, Down, Space), Enter, paste at the target prompt. Expected: the private preview, the prompt "2 repositories will become private; continue? [y/N] " still waiting; Enter cancels with exit `4` and `0 change requests`; no `y` reaches the shell.
6. Type-ahead. Set the delay to `5s`. Select the A1 set and type `public`. The preview appears and the prompt only follows about 5 seconds later. During those seconds press Enter several times, then type `3` and Enter. Expected: when the prompt appears it **waits** (none of those keys answered it, and no blank answer was counted). Type `2` and Enter to cancel: exit `4`, `0 change requests`. Remove the delay. Record the result.
7. Start the harness, type `pub`, select `pub-1` and `pub-2`, Enter, type `private`. Expected: "Make 2 repositories private.", "Warnings for making repositories private:" with three statements (stars and watchers and forks; GitHub Pages unpublished on GitHub Free; a custom domain can be taken over) before the prompt "2 repositories will become private; continue? [y/N] ". Type `y` and Enter. Expected: one progress line per repository on standard error (`[1/2] ...`, `[2/2] ...`), then the report with "Succeeded (2)" and the totals, exit `0`, and the summary shows `2 change requests`.
8. Start the harness, type `priv`, press Space (selects `priv-1`), press Down three times and Space (selects `priv-4`), Enter, type `private`. Expected: "Skipped (2):" with "already private" for both, the line "no selected repository can be changed; nothing was changed", **no** prompt, exit `0`, `0 change requests`.
9. (Clarification SI-4; observation, not a pass criterion.) Select the A1 set and at the target prompt press **Ctrl+Z, then Enter**. Expected: cancelled, exit `4`, terminal usable. Then again to the confirmation prompt (type `public` first) and press Ctrl+Z, then Enter: the same. Record per terminal.

**Observations recorded in the same session, per terminal (D-062; not pass criteria):**

- (i) **Half-typed line after Ctrl+C.** At the confirmation prompt type `abc` without Enter and press Ctrl+C. Record whether `abc` (or anything) appears at the next shell prompt or is run.
- (ii) **Stray line after Ctrl+Z, Enter.** In step 9, record whether the shell receives an extra empty line (an additional shell prompt line) after the cancel.
- (iii) **Paste of more than 4,096 bytes** (paste as in step 5; accept and record any paste warning). Prepare in the second window `Set-Clipboard -Value ((" " * 5000) + "public" + [char]13 + [char]10)`. Select the A1 set and paste it at the target prompt. Expected: not taken as an answer: "target must be public or private" and the target prompt again, waiting (nothing of the paste is left for it). Press Enter: cancelled, exit `4`. Then prepare `Set-Clipboard -Value ((" " * 5000) + "3" + [char]13 + [char]10)`, select the A1 set, type `public`, and paste it at the confirmation prompt. Expected: cancelled, exit `4`, `0 change requests`, and nothing of the paste reaches the shell. Record what the terminal did with a line that long (some consoles limit the length of a typed line).

## 5. Manual steps B (AC-25): interrupt, report look, closed pipe

Do B1 and B2 in each of the three terminals, B3 in cmd only, B4 once. "Select the six" means: start the harness, type `priv`, press Space, then Down and Space five times (selects `priv-1` to `priv-6`), Enter, type `public`, and at "6 repositories will become public; type 6 to confirm: " type `6` and Enter.

- **B1. Interrupt.**
  - Run 1, no delay. Select the six. When the second progress line (`[2/6] ...`) appears, press Ctrl+C. Expected: "repops: stopping: no new repository will be started." on standard error, between the progress lines (record how it reads); the repository in flight finishes; the report has "Stopped: interrupted", the finished repositories under "Succeeded", the rest under "Not executed (not started)" with reason "interrupted"; exit `3`; the summary's change requests equal the number of succeeded entries. Terminal usable.
  - Run 2, no delay. The same, but press Ctrl+C **twice quickly**. Expected: the same result; the second Ctrl+C changes nothing (one stopping notice).
  - With the delay on (runs 3 and 4), the confirmation prompt appears about 5 seconds after the preview, and each repository then takes about 11 seconds (5 for the re-check, 5 for the change request, 1 of spacing).
  - Run 3, delay `5s`. Select the six. While `[1/6] octo-user/priv-1` is shown and nothing else has happened yet (the first re-check takes 5 seconds), press Ctrl+C. Expected: an interrupt before any success: `priv-1` "Failed" with "interrupted", the other five "Not executed (not started)", "Stopped: interrupted", exit `1`, `0 change requests`.
  - Run 4, delay `5s` (optional). Select the six and press Ctrl+C about 7 seconds after confirming, while the first change request is waiting. Expected: the notice says it is waiting for the change request that was already sent; that request finishes (`priv-1` succeeded), the rest are not executed, exit `3`, `1 change requests`. Remove the delay afterwards.
- **B2. Report look.** Start the harness, type `priv`, select all eight (Space, then Down and Space seven times), Enter, `public`, `8`. Expected after about 8 seconds: "Succeeded (8)" listing every name, the 100-character name complete (wrapped by the window, not cut by RepOps), the hostile name as visible escape text, the totals, no raw control effect, exit `0`, `8 change requests`. Record the grouping, headings and totals as seen in each terminal.
- **B3. Closed standard error (cmd only; reduced by OQ-8).** In the cmd window after the session setup, run `.\b3.cmd | (set /p L=)` (keep the `.\` prefix). Inside `b3.cmd` the redirection `3>&1 1>&2 2>&3` swaps the handles: the harness's standard output becomes the console (the inherited standard-error handle, which passes the terminal check) and its standard error becomes the pipe. The right side reads one line and exits, which closes the pipe. Select the six. Inside this pipeline the selection view may be drawn as raw text (QA saw this in a ConPTY window) while the keys still work: type the "select the six" keys as written even if the view looks broken; the prompts and the report are plain text. Expected: the first progress line is not shown (the right side read it); the batch stops at the next progress line; the report on the console says "Stopped: output failed", with "Succeeded (1)" and "Not executed (not started) (5)"; no crash or panic text; then "harness exit code 3". The harness summary is not shown (it goes to the closed pipe). If the harness refuses with "this command needs an interactive terminal", or the syntax cannot be made to work, record "not verified" (the spec allows it). The same scenario runs automatically on every `go test` as `TestVisibilityChildClosedStandardError`, which does not replace this step.
- **B4. Close the window during execution (observation, not a pass criterion).** Open a new PowerShell window, do the session setup, set the delay to `5s`, select the six and, after the first progress line, close the window with its close button. In another window run `Get-Process repops-visibility-harness -ErrorAction SilentlyContinue` (expected: no output, no process left). Nothing guarantees a report (UC-06 §4.9). The spec's re-run of `repops list` on the harness does not apply: the harness keeps its fake state in memory only, so a new run always starts from the fixture (see the open question in the slice 6 report).

## 6. What to record

Per terminal (Windows Terminal, PowerShell/conhost, cmd/conhost), on #13, by the owner or by the orchestrator quoting the owner:

| Field | Value |
|---|---|
| Date, commit (`git rev-parse --short HEAD`), Go version, OS build | |
| Terminal, host actually used, version; shell and version | |
| Pastes marked by the terminal (yes/no) | |
| Steps 1 to 8: pass or fail, exit code, the summary's change-request count | |
| Step 9 and observations (i), (ii), (iii): what happened (not pass criteria) | |
| B1 runs 1 to 3 (and 4 if run): pass or fail, exit code, how the notice read | |
| B2: pass or fail; how the report looked | |
| B3 (cmd): pass, fail or not verified; the "harness exit code" line | |
| B4: observation | |
| Files in the temp folder at the end (expected: the harness and `b3.cmd` only) | |

Record results as pass or fail, exit codes and short observations only. The fixture is fake, so no real repository name, token or path appears; do not paste screenshots that show other windows or personal folders.

Cleanup: `Pop-Location`, then `Remove-Item -Recurse -Force (Join-Path $env:TEMP "repops-uc04-manual")`, and close the windows (the environment variables live only in them).

## 7. Limitations

- The harness proves the production flow with fake ports in a real terminal; it does not contact GitHub, so it says nothing about AC-23.
- Only Windows terminals; macOS and Linux wait for CI (D-025).
- B4's "re-run list" check is not possible with an in-memory harness (open question for the owner).
- Pastes and key presses are a person's actions; results can differ between terminal versions. The automated tests of slice 6 (`TestVisibilityChildCtrlBreak`, `TestVisibilityChildClosedStandardError`) read the prompts from a pipe and prove the signal and pipe paths, not the console read.
