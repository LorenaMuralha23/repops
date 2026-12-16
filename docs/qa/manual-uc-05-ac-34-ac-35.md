# UC-05 AC-34 and AC-35: Manual Procedure with the Delete Harness

- **Status: Prepared, not run.** Written by DEV in UC-05 slice 8 ([plan](../architecture/plans/uc-05-implementation-plan.md) §11.1, [spec](../specs/uc-05-delete-repositories.md) §7 "Manual steps A" and "Manual steps B"). The owner runs it; DEV and QA never claim AC-34 or AC-35 as done. Evidence goes on [#14](https://github.com/LorenaMuralha23/repops/issues/14) as described in "What to record". Nothing in this document has been run on a real terminal by DEV: the harness code and its offline checks are tested (section 8), the owner's steps are not.
- **Spec:** steps A1 to A8 (AC-34) and B1 to B5 (AC-35, with B5 added by D-066). Where this document adds key presses or commands, the spec's expected results are unchanged. The numbering below is the spec's.
- **No GitHub, no keychain, loopback only.** The harness never contacts GitHub and never reads or writes the system keychain. With `COPY=real` it starts a local TLS git server on `127.0.0.1` with throwaway repositories in a temporary folder and runs the real copier against it; nothing leaves the computer. Do **not** run the real `repops delete` for these steps: in a real terminal it reads your repositories from GitHub and **deletes them** if you confirm.
- Windows only (D-025). The Unix variants wait for CI.
- Nothing in this procedure changes the permissions of any folder.

## 1. What the harness is

The `internal/cli` test binary, built with `go test -c`. With `REPOPS_DELETE_HARNESS=1`, the package's `TestMain` runs the **production** `repops delete` before any test: the dispatcher, the terminal check on the real standard input and output, the guard, the permission check (the fake credential has `repo` and `delete_repo`, so there is no upgrade), the listing, the selection view, the copy choice, the folder prompt and its checks, the git check, the preview, the confirmation prompt, the input discard, `runBatch` with the real delete operation and the real executor, and the signal handling. Only the outside world is fake:

- a fake credential store holding a fake credential (in `real` mode, the fake token that the local git server requires);
- a fake GitHub gateway that answers the guard and returns the fixture below as the listing;
- a fake repository gateway that keeps the fixture in memory: a re-check returns the current state, a deletion removes the repository and answers `204`. **Every deletion is first appended to the deletion log**, a file you name, as one line `<UTC time> DELETE <owner/name>`, and flushed to disk before the fake answers. The log is how steps B1 and B4 are checked after the window is gone, and the time column shows the spacing between deletions. A deletion whose line cannot be written is refused, so a deletion is never unlogged;
- the copier: `fake` (the default; it creates nothing and answers "verified" with the path a real copy would have) or `real` (the real copier and a local TLS git server).

After the command has returned, the harness prints a summary on standard error, for example:

```
[harness] fake GitHub: 4 repository reads, 4 deletions; nothing left this computer
[harness] deleted octo-user/del-1
...
[harness] deletion log: C:\...\deletions.log
[harness] local git server: 31 requests, loopback only          (real mode only)
```

"0 deletions" is how you see that nothing was deleted. In `real` mode the harness also prints, before RepOps' first output, `[harness] throwaway repositories in <folder> (removed when the command ends)`. The summary is harness output, not RepOps output. The exit code is RepOps' exit code.

Without `REPOPS_DELETE_HARNESS=1` the binary runs the package tests instead; do not run it that way for these steps.

### Variables

| Variable | Meaning |
|---|---|
| `REPOPS_DELETE_HARNESS=1` | run the harness instead of the tests |
| `REPOPS_DELETE_HARNESS_LOG` | **required**: the path of the deletion log (a file in the temporary folder; it is appended to, so remove it between runs) |
| `REPOPS_DELETE_HARNESS_COPY` | `fake` (default) or `real` |
| `REPOPS_DELETE_HARNESS_DELAY` | a Go duration from `0s` to `1m`, for example `5s`; unset means none |

An invalid value prints a harness error naming the variable and exits `2`.

**Delay**: it slows the harness down in two places: a pause after the preview is written and before the confirmation prompt (step A6, type-ahead), and, for every repository, a wait inside the copy. In `real` mode the local server holds the pack of each clone for that long (so each clone takes about that time, and `git` sits in the middle of a real clone: the window of steps B1, B4 and B5); in `fake` mode the fake copy waits. A Ctrl+C ends a pause or a wait at once. Keep it at `10s` or less for the steps below; the executor does not limit a clone, git's own stall limit is raised above the delay by the harness.

### Fixture (fake data, owner `octo-user`)

The view sorts by name. With the filter `del` it lists the repositories below in this order (in `real` mode the hostile one is not there).

| Name | Listed as | With the real copier | Notes |
|---|---|---|---|
| `del-1` | private | branches `main`, `feature/x`; tags `v0`, annotated `v1` | |
| `del-2-medium` | private | one commit | the repository whose clone steps B1, B4 and B5 interrupt |
| `del-3-a-somewhat-longer-name` | private | one commit | |
| `del-4` | private | **no commits** (an empty bare copy) | |
| `del-5-xy` | public | one commit | |
| `del-6` | public | one commit | |
| `del-fork` | private, fork | one commit | no forks warning mark for it |
| `del-hostile-...` | private | (fake mode only) | the name holds a title-setting sequence, a bell, a right-to-left override (U+202E) and a clear-screen sequence; RepOps must show them as visible escape text (a backslash followed by `x1b`, `x07`, `u202e`). Such a name cannot exist on GitHub nor as a folder |
| `del-long-xxx...` | private | one commit | exactly 100 characters |
| `del-old-archived` | public, archived | one commit | |

Private repositories that are not forks (`del-1` to `del-4`, the hostile one and the long one) get the forks warning mark in the preview; the fork and the public ones do not.

## 2. Preparation (once, PowerShell, repository root, at the commit being checked)

```powershell
$env:GOTOOLCHAIN = "local"
git status --short                                   # expected: no output (clean tree)
git rev-parse --short HEAD                           # record the commit
go version                                           # record
git --version                                        # record (real mode runs the real copier)
[Environment]::OSVersion.Version                     # record the OS build
$t = Join-Path $env:TEMP "repops-uc05-manual"
New-Item -ItemType Directory -Force $t | Out-Null
$h = Join-Path $t "repops-delete-harness.exe"
go test -c -o $h ./internal/cli                      # the test binary; not the shipped binary
$LASTEXITCODE                                        # expected: 0
Set-Content -Encoding ascii -Path (Join-Path $t "b3.cmd") -Value @(
  '@echo off',
  '.\repops-delete-harness.exe -test.run=TestDeleteHarness 3>&1 1>&2 2>&3',
  '>CON echo harness exit code %ERRORLEVEL%')        # used by step B3 only
```

## 3. Session setup (in every window that runs the harness)

PowerShell:

```powershell
$t = Join-Path $env:TEMP "repops-uc05-manual"; $h = Join-Path $t "repops-delete-harness.exe"
Push-Location $t                                     # any stray file would land in the temp folder
$env:REPOPS_DELETE_HARNESS = "1"
$env:REPOPS_DELETE_HARNESS_LOG = Join-Path $t "deletions.log"
Remove-Item $env:REPOPS_DELETE_HARNESS_LOG -ErrorAction SilentlyContinue   # before every run
$env:TEA_DEBUG = "true"; $env:TEA_TRACE = "trace.log"   # RepOps must ignore both: no trace file may appear
$PSVersionTable.PSVersion                            # record
```

Run the harness with `& $h "-test.run=TestDeleteHarness"; $LASTEXITCODE`. Keep the quotes: Windows PowerShell 5.1 splits an unquoted `-test.run=...` at the dot.

cmd:

```bat
cd /d "%TEMP%\repops-uc05-manual"
set REPOPS_DELETE_HARNESS=1
set REPOPS_DELETE_HARNESS_LOG=%TEMP%\repops-uc05-manual\deletions.log
del "%REPOPS_DELETE_HARNESS_LOG%" 2>nul
set TEA_DEBUG=true
set TEA_TRACE=trace.log
ver
```

In cmd, run the harness with `.\repops-delete-harness.exe -test.run=TestDeleteHarness` and then `echo %ERRORLEVEL%`.

Mode and delay on and off: PowerShell `$env:REPOPS_DELETE_HARNESS_COPY = "real"`, `$env:REPOPS_DELETE_HARNESS_DELAY = "5s"`, and `Remove-Item Env:REPOPS_DELETE_HARNESS_COPY, Env:REPOPS_DELETE_HARNESS_DELAY`; cmd `set REPOPS_DELETE_HARNESS_COPY=real`, `set REPOPS_DELETE_HARNESS_DELAY=5s`, and `set REPOPS_DELETE_HARNESS_COPY=` / `set REPOPS_DELETE_HARNESS_DELAY=`.

**Terminals** (spec: Windows Terminal, PowerShell/conhost, cmd):

- Windows Terminal with PowerShell (record the version from About);
- PowerShell in conhost: from any shell, `conhost.exe powershell`;
- cmd in conhost: `conhost.exe cmd`.

Record which window host each one really was (on some machines new consoles open in Windows Terminal; the step zero spike saw that). The spec asks for the three terminals; record per terminal whether it marked pastes.

**After every run**, before the next one: the shell prompt is back, the cursor is visible, typed text echoes, there are no leftover colors, the window title did not change, and no stray command ran (for example a `3` or `4` that the shell tried to execute). At the end of the session, `Get-ChildItem $t` (cmd: `dir`) shows only `repops-delete-harness.exe`, `b3.cmd`, the deletion log, and the copy folders you made in steps B (section 5). No `trace.log`.

**Keys in the selection view** (UC-03): type to filter, Up/Down to move, Space to select or unselect, Enter to continue, Ctrl+U to clear the filter, Esc or Ctrl+C to cancel.

## 4. Manual steps A (AC-34): prompts, paste, Ctrl+C (`COPY=fake`, the default)

Do steps 1 to 8 in each of the three terminals. "Select the A set" means: start the harness, type `del`, press Space (selects `del-1`), Down and Space (selects `del-2-medium`), Down six times and Space (selects the hostile one), Down and Space (selects the 100-character one), then Enter. These are four private non-forks, so the forks warning marks all four.

1. Select the A set. At "Keep a local copy before deleting? Type copy to keep a local copy, or nocopy to delete without a copy: " type a wrong word (`yes`) and Enter: a short message ("type copy or nocopy") and the same prompt again, the selection kept. Then type `copy`: the folder prompt "Destination folder for the local copies: " appears (not before).
2. Type the relative folder `gh-copies` and Enter. Expected: "Delete 4 repositories, after a local copy of each in:" and the **absolute** path of `gh-copies` (under the temp folder); "Repositories (4):" listing all four names in full, one per line, each with its visibility and the mark `[its forks are also deleted]`; the long name complete (it may wrap at the window edge); the hostile name as visible escape text (no title change, no screen clear, no color, no bell, the text after the right-to-left override still reads left to right); "Local copy:" with four numbered statements; "Forks:" with the warning; and the last line the prompt "This action is permanent and cannot be undone by RepOps. Type 4 to delete 4 repositories: ".
3. Type `3` and Enter. Expected: "repops delete: cancelled; no repository or folder was changed", exit `4`, the summary shows `0 deletions`, and the folder `gh-copies` was **not** created (`Test-Path .\gh-copies` gives `False`); the after-run checks hold.
4. Repeat to the confirmation prompt and press **Ctrl+C**; then repeat to the **copy choice** and press Ctrl+C; then to the **folder prompt** and press Ctrl+C. Each: the same cancel text at once (no extra key needed), exit `4`, `0 deletions`, terminal usable, no folder created.
5. Paste test. How to paste: in Windows Terminal, Ctrl+V or right-click; it may ask before pasting several lines (its multi-line paste warning): accept the dialog and record that it appeared. In conhost, right-click (or Ctrl+V where enabled). Prepare the clipboard **in a second window** (not the one that runs the harness): `Set-Clipboard -Value ("copy" + [char]13 + [char]10 + "gh-pasted" + [char]13 + [char]10 + "4" + [char]13 + [char]10)`. Select the A set and paste at the copy choice. Expected: the copy choice takes `copy`, the folder prompt **still waits** (the folder line and the `4` were discarded and did not answer it). Press Enter (an empty answer): cancelled, exit `4`, `0 deletions`, no folder `gh-pasted`, and nothing of the paste is echoed or run by the shell afterwards. Record whether the terminal marked the paste and what it did.
6. Type-ahead. Set the delay to `5s`. Select the A set, type `copy`, `gh-copies` and Enter. The preview appears and the confirmation prompt only follows about 5 seconds later. During those seconds press Enter several times, then type `4` and Enter. Expected: when the prompt appears it **waits** (none of those keys answered it, and no blank answer was counted). Type `3` and Enter to cancel: exit `4`, `0 deletions`. Remove the delay. Record the result.
7. "Delete completely" path. Start the harness, type `del`, select `del-5-xy` and `del-6` (Space, Down, Space... positions 5 and 6 of the list: Down four times from the top, Space, Down, Space), Enter, type `nocopy`. Expected: **no folder prompt**; the preview says "Delete 2 repositories, without a local copy." and "No local copy will be made.", the forks warning is **absent** (both are public); the prompt names 2. Type `2`: one progress line per repository on standard error (`[1/2] ...`, `[2/2] ...`), then the report with "Succeeded (2)" and the totals, no copy path and no restore commands, exit `0`, and the summary shows `2 deletions`. Then `Get-Content $env:REPOPS_DELETE_HARNESS_LOG`: two `DELETE` lines at least one second apart (delete the log before the next run).
8. End of input. At the copy choice, at the folder prompt and at the confirmation prompt, press **Ctrl+Z, then Enter**. Expected: cancelled, exit `4`, terminal usable (observation per terminal, not a pass criterion). Then a paste over 4,096 bytes at the confirmation prompt: prepare in the second window `Set-Clipboard -Value ((" " * 5000) + "4" + [char]13 + [char]10)`; reach the confirmation prompt (select the A set, `copy`, `gh-copies`) and paste. Expected: never taken as an answer: cancelled, exit `4`, `0 deletions`, and nothing of the paste reaches the shell. Record what the terminal did with a line that long.

**Optional step A9 (a missing folder directly under a drive root; spec AC-07, QA-S5-13).** Select the A set, `copy`, folder `C:\repops-uc05-root-check` (a folder that does not exist directly under the system drive root). Expected, if your account may create a folder there: the preview shows `C:\repops-uc05-root-check`; type `3`: cancelled, exit `4`, and `Test-Path C:\repops-uc05-root-check` gives `False` (the check created it and removed it again). If your account may not create it, RepOps says the folder cannot be written (exit `1`) and the step is "not verified". Never leave the folder behind; if it exists, remove it yourself.

## 5. Manual steps B (AC-35): real copy, interrupt, report, closed pipe, closed window (`COPY=real`)

Setup for each run in this section: `$env:REPOPS_DELETE_HARNESS_COPY = "real"` and `$env:REPOPS_DELETE_HARNESS_DELAY = "5s"` (remove the delay for B2 and B3), remove the deletion log, and use the destination folder `$t\copies dir` (its path **has a space**; it does not exist yet, so the first copy creates it; remove it between runs with `Remove-Item -Recurse -Force "$t\copies dir"`). The `real` listing has no hostile name. "Select the four" means: type `del`, press Space (selects `del-1`), then Down and Space three times (selects `del-2-medium`, `del-3-...` and `del-4`), Enter, type `copy`, give the folder, and at "Type 4 to delete 4 repositories: " type `4` and Enter. Each repository's clone takes about 5 seconds with the delay, so a run takes about 20 seconds.

**The Windows path limit.** The folder plus the longest selected name plus `.repops-incomplete` must stay within 220 bytes; `$t\copies dir` does. Do not choose a long folder in these steps.

- **B1. Interrupt a real copy.**
  - Run 1. Select the four. When the second progress line (`[2/4] octo-user/del-2-medium`) appears, wait about a second and press **Ctrl+C**. Expected: "repops: stopping: no new repository will be started." on standard error; `git` ends (whichever process ends it: RepOps terminates it, git's own console is separate); the report has "Stopped: interrupted", `del-1` under "Succeeded" with its copy path, `del-2-medium` under "Failed" with reason "local copy failed", detail "interrupted" and an "incomplete copy folder" line, `del-3-...` and `del-4` under "Not executed (not started)" with reason "interrupted"; exit `3`; the terminal is usable. On disk: `Get-ChildItem "$t\copies dir"` shows `del-1` and `del-2-medium.repops-incomplete` and **not** `del-2-medium`. `Get-Content $env:REPOPS_DELETE_HARNESS_LOG` has **one** line, `del-1`. The summary says `1 deletions`.
  - Run 2. The same with **Ctrl+Break** instead of Ctrl+C (remove the log and the copy folder first). Expected: the same.
  - Run 3. The same, but press Ctrl+C **twice quickly**. Expected: the same result; the second Ctrl+C changes nothing (one stopping notice).
  - Observation (not a pass criterion): after each run, `Get-Process git, git-remote-https -ErrorAction SilentlyContinue` shows no process of the run (expected: no output); record it.
- **B2. A run that finishes normally.** Remove the delay. Select the four except that you replace `del-4` by the 100-character one: type `del`, Space on `del-1`, Down Space on `del-2-medium`, Down Space on `del-3-...`, then Down five times (to `del-long-...`) and Space; Enter, `copy`, the folder, `4`. Expected: `Succeeded (4)`, every name complete (the long name wrapped by the window, not cut by RepOps), the four copy paths absolute and complete (long paths wrapped by the terminal, not clipped), the totals, no raw control character, exit `0`, the summary `4 deletions` and `4 ...` log lines at least one second apart (the time column; this includes the real copy time between them), and the restore and re-publish commands once, quoted for the shell. Then, from the report, paste the printed `git clone ... NEW_FOLDER` line into **PowerShell** (replace `NEW_FOLDER` by `"$t\restored"`) and, when the double-quoted form is shown, into **cmd**, and (observation) into **Git Bash**. Expected: the clone succeeds; `git -C "$t\restored" branch -r` shows `origin/main` and `origin/feature/x`, and `git -C "$t\restored" tag` shows `v0` and `v1` (the first copy in the report is `del-1`). Record any "detected dubious ownership" message (D-066: a known limitation when the folder's owner is another user; not expected here).
- **B3. Closed standard-error pipe (cmd only; reduced by OQ-8).** In the cmd window after the session setup (with `COPY=real` and no delay), run `.\b3.cmd | (set /p L=)` (keep the `.\` prefix). Inside `b3.cmd` the redirection `3>&1 1>&2 2>&3` swaps the handles: the harness's standard output becomes the console and its standard error becomes the pipe; the right side reads one line and exits, which closes the pipe. Select the four. Inside this pipeline the selection view may be drawn as raw text while the keys still work: type the "select the four" keys as written even if the view looks broken. Expected: the first progress line is not shown (the right side read it); the batch stops at the next progress line; the report on the console says "Stopped: output failed", with "Succeeded (1)" and "Not executed (not started) (3)"; no crash or panic text; then "harness exit code 3". If the harness refuses with "this command needs an interactive terminal", or the syntax cannot be made to work, record "not verified" (the spec allows it). The same scenario runs automatically on every `go test` as `TestDeleteFlowChildClosedStandardError` (three repositories, the pipe closed by the parent; exit `3`, `Succeeded (1)`, `Not executed (not started) (2)`, no crash text, only the first repository in the deletion log), which does not replace this step: the pipe there is not a console pipeline.
- **B4. Close the window during a real copy.** Open a new PowerShell window, do the session setup (`COPY=real`, delay `10s`), select the four and, after the second progress line (`[2/4] ...`), close the window with its close button. In another window: `Get-Content` the deletion log (expected: **one** line, `del-1`, none for `del-2-medium` or later); `Get-ChildItem "$t\copies dir"` (expected: no `del-2-medium` folder; `del-2-medium.repops-incomplete` may remain); then `Get-Process git, git-remote-https, repops-delete-harness -ErrorAction SilentlyContinue` and record **whether a git process of that run is still running after the window closed and for how long** (look again after 10 s and after 60 s). The log is the pass criterion; the processes are an observation (QA-S5-10). Afterwards remove the leftover throwaway folder the harness printed (`repops-delete-harness-*` in `$env:TEMP`).
- **B5. Close a Windows Terminal tab during a real copy (D-066, Q-Z2).** In **Windows Terminal**, in a tab (with at least one other tab open), do the session setup (`COPY=real`, delay `10s`), select the four and, after the second progress line, close the **tab** (not the window). In another window record: whether a git process of that run remains (`Get-Process git, git-remote-https`), what is left in the destination (`del-2-medium` must **not** exist; `del-2-medium.repops-incomplete` may), and the deletion log (no entry for `del-2-medium` or later). Run by the owner: the step zero spike produced the close event automatically but not by a person closing a tab. Afterwards remove the leftover throwaway folder.

## 6. What to record

Per terminal (Windows Terminal, PowerShell/conhost, cmd/conhost), on #14, by the owner or by the orchestrator quoting the owner:

| Field | Value |
|---|---|
| Date, commit (`git rev-parse --short HEAD`), Go version, `git --version`, OS build | |
| Terminal, host actually used, version; shell and version | |
| Pastes marked by the terminal (yes/no) | |
| A1 to A8 (A9 if run): pass or fail, exit code, the summary's deletion count | |
| A8 observations (Ctrl+Z, 4,096-byte paste): what happened (not pass criteria) | |
| B1 runs 1 to 3: pass or fail, exit code, how the notice read, disk, the deletion log, processes seen | |
| B2: pass or fail; how the report looked; the restore line in PowerShell, cmd, Git Bash; the log timestamps | |
| B3 (cmd): pass, fail or not verified; the "harness exit code" line | |
| B4: the deletion log, the disk, processes after the window closed and for how long | |
| B5 (Windows Terminal tab): the same fields | |
| Files in the temp folder at the end (expected: the harness, `b3.cmd`, the log, nothing else) | |

Record results as pass or fail, exit codes and short observations only. The fixture is fake, so no real repository name, token or path appears; do not paste screenshots that show other windows or personal folders. The deletion log has times and fake names only and may be quoted.

Cleanup: `Pop-Location`, then `Remove-Item -Recurse -Force (Join-Path $env:TEMP "repops-uc05-manual")`, remove any `repops-delete-harness-*` folder left in `$env:TEMP` by a killed or closed run, and close the windows (the environment variables live only in them).

## 7. Limitations

- The harness proves the production flow with fake GitHub ports and the real copier on a local server, in a real terminal; it does not contact GitHub, so it says nothing about AC-33. In particular, the real GitHub adapter is not behind it: the bodiless `DELETE` is proved by the offline stub tests, and the one-second spacing with the real copier is visible here only as the log's time column.
- Only Windows terminals; macOS and Linux wait for CI (D-025).
- The harness keeps its fake GitHub state in memory only: a new run always starts from the fixture.
- A kill or a closed window leaves the throwaway repositories folder (`repops-delete-harness-*` in the temporary folder) and, in B1, an incomplete copy folder; remove them yourself.
- Pastes and key presses are a person's actions; results can differ between terminal versions. The automated child tests (`TestDeleteFlowChildCtrlBreak`, `TestDeleteRealChildCtrlBreak`) read the prompts from a pipe and prove the signal path, not the console read.

## 8. What was checked offline before this procedure (DEV, slice 8)

Not evidence for AC-34 or AC-35. The fixture (`TestDeleteHarnessFixture`), the stateful gateway and its deletion log (`TestDeleteHarnessRepository...`), the fake copier, the pause, the refusals of the real harness process without a terminal (both modes; no file or folder left), and a rehearsal of steps A1 to A3 and A7 and of steps B with the harness's own local server and the real copier (`TestDeleteHarnessRehearsal...`) run in the package tests on every run.
