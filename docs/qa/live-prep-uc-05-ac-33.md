# UC-05 AC-33: Live Run Preparation (Proposed Operation List)

- **Status: Proposed, not approved, not run.** Prepared by DEV in UC-05 slice 8 ([plan](../architecture/plans/uc-05-implementation-plan.md) §11.2, [spec](../specs/uc-05-delete-repositories.md) §7 "Live procedure (AC-33)"). **Nothing in this document may be executed until the owner approves this exact operation list** (spec AC-33, D-026, D-060 OQ-4, D-064 OQ-7) and QA has confirmed the pre-run checklist (section 3). The approval of the spec (D-064) does not replace this approval.
- **Spec:** steps Pre and D0 to D7 are the spec's and are not repeated in full; section 4 lists what each one asks of GitHub. This document adds the build, the independent checks, the NFR-01 search, the restore of one copy into an empty repository, and the live observations of the real `DELETE` (section 6). Where it adds a write, the write is in the table of section 4 and needs the owner's approval like any other.
- **Who runs it:** the owner, typing every command (OQ-4). DEV and QA never run it and never claim it.
- **Account:** the machine account `yeahOkLu23` only. The owner's personal account and its repositories are never named or touched.
- **Evidence:** on [#14](https://github.com/LorenaMuralha23/repops/issues/14), as in section 7; never a token, device code or personal path.
- **This run deletes repositories.** Deletion is irreversible. The four fixtures hold nothing of value; nothing else may be selected at any preview.
- **Not part of this run:** the D-036 safeguard 2 (`git ls-remote` with an invalid token against github.com). It needs its own approval of its exact command line (D-037, P-10) and is prepared separately (plan §11.3; `internal/adapters/gitcopy/internal/copier/safeguard2_test.go`, not run).

## 1. Fixtures

Created by the owner in the browser **signed in as `yeahOkLu23`**, each holding nothing of value, non-archived:

| Name (proposed; placeholders until approved) | Created as |
|---|---|
| `repops-e2e-del-a` | private, initialized with a README, plus a branch `feature-x` and a tag `v0.1` created through the web UI (the owner chooses and states in the approval how the tag is made; a release, if one is made for it, is not copied and goes with the repository) |
| `repops-e2e-del-b` | public, initialized with a README |
| `repops-e2e-del-c` | private, initialized with a README |
| `repops-e2e-del-d` | private, initialized with a README |
| `repops-e2e-del-restore` | private, **empty** (no README, no license, no `.gitignore`): the target of the one restore of section 5.4; created only if the owner approves that part; deleted by the owner afterwards |

Local folders (outside the repository, in the temporary location): `F1` = a path that does **not** exist yet; `F2` = an existing folder containing a non-empty subfolder named `repops-e2e-del-d` (it holds a file). Both are created with the commands of section 5.

The names are unique to the machine account. Before approving, the owner confirms, signed in to the **personal** account in another browser profile, that no repository with these names exists there (so a run that somehow used the personal account could not find them).

## 2. Safeguards

1. **Browser check of the account** before creating the fixtures, before D0's device-code approval and before D1 (avatar menu): the signed-in account is `yeahOkLu23`. Device codes are approved in that browser only.
2. **Connection check.** The delete command does not print the connected account, so D0 must show "Connected to GitHub as yeahOkLu23." and the later steps follow with no `login` or `logout` in between (except D6).
3. **Abort rule at every preview** (D2 to D5, and the restore): before typing anything, the owner checks that the preview lists **exactly** the expected full names (`yeahOkLu23/repops-e2e-del-...`, as written in that step) and nothing else, with the expected copy choice and folder. If it does not, the owner types a wrong answer (for example `0`), which cancels with exit `4`, and **stops the procedure**; the step is recorded as failed. The selection view lists the machine account's repositories: only the fixtures are ever selected.
4. **Independent state checks** after every write step, not RepOps itself:
   ```powershell
   foreach ($n in "repops-e2e-del-b") {
     "$n " + (curl.exe -q -s -o NUL -w "%{http_code}" "https://api.github.com/repos/yeahOkLu23/$n")
   }
   ```
   `200` means the public fixture exists, `404` gone (or private). `curl.exe` sends no token: there is no `-H Authorization`, and `-q` (which must be the first argument) stops it from reading a `.curlrc` that could add a header. For the private fixtures the check is the machine account's repositories page in the browser. Unauthenticated requests are limited to 60 per hour; this procedure uses 2 or 3.
5. **Permission.** At D0 `repops login` asks for `repo` only. The authorization page must not list "delete repositories" (`delete_repo`) at D0; it must at D2 (the upgrade). If the D0 page lists it, do not approve; stop.
6. **D7 revoke** at the end (GitHub keeps issued tokens valid until revoked, FR-32); the earlier `repo`-only token of D0 is revoked with it.
7. **No secrets in evidence.** No token, device code, keychain value or screenshot with other windows; no path that names the owner's user folder (use `$env:TEMP`).
8. **Stop rule.** Any unexpected result (another account, an unexpected repository in the list, an exit code other than the expected one, a fixture in the wrong state) stops the run; the owner reports it on #14 and nothing else runs until the orchestrator and the owner decide. Never retry a step that deleted something.
9. **Only the shipped binary.** The harness variables (`REPOPS_DELETE_HARNESS...`) are never set in the window of the live run.

## 3. Pre-run checklist (for QA to confirm before the run)

- [ ] The exact list of section 4 is approved by the owner, with the fixture names, with or without the restore part (section 5.4) as the owner states.
- [ ] The commit to test is merged on `main` and recorded; the binary is built from it as in section 5.1.
- [ ] The browser used for GitHub is signed in as `yeahOkLu23` (checked by the owner) before any authorization.
- [ ] The fixture names exist only on the machine account (section 1).
- [ ] D0 revokes the RepOps authorization on the machine account first, so the upgrade triggers (AC-32b).
- [ ] No `login` or `logout` between D0 and D5.
- [ ] The owner's personal repositories appear in no step.
- [ ] No token is pasted anywhere; no `GH_TOKEN` or similar is needed (RepOps does not read it).
- [ ] The inventory (names only) is taken before D0 and after D7.
- [ ] The git of the machine (`git --version`) is 2.32 or later.

## 4. Exact GitHub operation list (for approval)

"Write" is anything that changes state on GitHub. Requests RepOps sends are listed per command; the progress line, report and exit code are what the owner records. For every repository that gets a copy, the order is: revalidation `GET`, `git clone` (smart HTTP), reference listing for the verification (`git ls-remote`), the one-second spacing, reference check (`git ls-remote`), final revalidation `GET`, `DELETE`. A token refresh (`POST github.com/login/oauth/access_token`) happens only if the access token has less than one hour left (not expected right after D0 or D2).

| # | Step | Who and how | GitHub operations | Writes |
|---|---|---|---|---|
| 1 | Fixtures | owner, browser as `yeahOkLu23` | create `repops-e2e-del-a` (private, README), a branch `feature-x` and a tag `v0.1` on it; `-b` (public, README); `-c` and `-d` (private, README) | 4 creations, 1 branch, 1 tag (and the release, if the owner makes the tag with one) |
| 2 | Pre | owner | inventory before (names of the machine account's repositories, browser); `F1` does not exist; `F2/repops-e2e-del-d` holds a file | 0 |
| 3 | D0 | owner: browser at https://github.com/settings/applications, revoke the RepOps authorization; then `repops logout`, then `repops login` as `yeahOkLu23` with `repo` only | revoke (1 write). `logout`: none on GitHub. `login`: `POST github.com/login/device/code`, `POST github.com/login/oauth/access_token` (polling), `GET /user`. Expected "Connected to GitHub as yeahOkLu23." | 2 (one revoke, one authorization grant) |
| 4 | D1 | owner: `repops delete`; at the device code press Ctrl+C without entering it | `GET /user` (guard); `POST github.com/login/device/code` for `repo delete_repo`; nothing approved. Expected: the delete-permission text (including "stays granted until revoked") before the code; cancelled, exit `4`; no selection shown | 0 (a device code that is never approved grants nothing) |
| 5 | D2 | owner: `repops delete`; approve the code in the machine-account browser; select `del-a`; `copy`; folder `F1`; at the preview type `2` | `GET /user`; device code, polling, `GET /user` (validation of the new token); `POST /graphql` (listing, read-only, one page or more). Expected: token-validity notice with the settings link; the selection view; the preview shows exactly `yeahOkLu23/repops-e2e-del-a`, `F1` as an absolute path, the BR-08 and BR-12 warnings; cancelled, exit `4`; `del-a` still exists; `F1` does not exist (AC-32b approval then decline) | 1 (the permission grant) |
| 6 | D3 | owner: `repops delete`; select `del-a` and `del-b`; `copy`; folder `F1`; type `2` | `GET /user`; listing. For `del-a` then `del-b`: `GET /repos/yeahOkLu23/<name>`, git clone over HTTPS from `github.com/yeahOkLu23/<name>.git` (`GET info/refs?service=git-upload-pack`, `POST git-upload-pack`), `git ls-remote` twice (`GET info/refs`), `GET /repos/yeahOkLu23/<name>`, `DELETE /repos/yeahOkLu23/<name>`. Expected: **no** upgrade text; the preview lists exactly the two names; both `succeeded`, exit `0`; the report shows two copy paths and the restore commands | 2 (`DELETE`) |
| 7 | D3 checks | owner | independent checks (section 5.2); NFR-01 search (section 5.3); `git clone` of the copy (section 5.2); the restore of section 5.4 if approved | 0 here; the restore: see row 8 |
| 8 | Restore (optional, owner's decision in the approval) | owner: create the empty `repops-e2e-del-restore` in the browser; run the printed re-publish lines with the owner's own git, authenticated as `yeahOkLu23` | create 1 repository (empty); `git push --all` and `git push --tags` to it by the owner's git (not RepOps); afterwards the owner deletes it in the browser | 1 creation, 2 pushes, 1 deletion (all by the owner) |
| 9 | D4 | owner: `repops delete`; select `del-d`; `copy`; folder `F2`; type `1` | `GET /user`; listing; `GET /repos/yeahOkLu23/repops-e2e-del-d` (revalidation); then RepOps' own pre-check fails: no git process, no clone, no `DELETE`. Expected: the preview lists exactly `yeahOkLu23/repops-e2e-del-d`; `failed` "local copy failed", detail "local file system error: target folder is not empty"; exit `1`; `del-d` still exists; `F2/repops-e2e-del-d` unchanged | 0 |
| 10 | D5 | owner: `repops delete`; select `del-c` and `del-d`; `nocopy`; type `2` | `GET /user`; listing; for each: `GET /repos/...`, `DELETE /repos/...`. Expected: the preview lists exactly the two names and says no local copy will be made; both `succeeded`, exit `0`; no folder created; both gone (browser) | 2 (`DELETE`) |
| 11 | D6 | owner: `repops logout`, then `repops delete` | none on GitHub (`logout` is local; the command fails before any request). Expected: FR-03 text, exit `1` | 0 |
| 12 | D7 | owner, by hand, not RepOps: revoke the RepOps authorization at https://github.com/settings/applications; delete `F1`, `F2` and the working clones locally; the inventory after, compared with the one before | revoke (1 write) | 1 |

Totals: **4 repository deletions by RepOps** (`del-a`, `del-b` in D3, `del-c`, `del-d` in D5), 1 `repo`-only authorization grant (D0), 1 delete-permission grant (D2), 2 revocations and the fixture creations by the owner, and optionally, for the restore, 1 more creation, 2 pushes and 1 deletion by the owner. RepOps sends no request at D1, D4 (apart from the revalidation) and D6 other than those listed. No other repository, account or setting is touched.

**Pass criteria (spec AC-33):** every step's expected result observed; the GitHub state seen independently matches the report; the copies match (the branches and the tag written down before D3 are in `git clone F1/repops-e2e-del-a`); no credential found in any copy; every preview listed exactly the expected fixtures by full name; and the inventory of the machine account's repositories after D7 equals the inventory before D0 minus the four fixtures.

## 5. Build, checks and session (PowerShell)

### 5.1 Build (before D0)

```powershell
$env:GOTOOLCHAIN = "local"
git switch main; git pull --ff-only                 # the approved commit
git status --short                                   # expected: no output
git rev-parse HEAD                                   # record
go version; git --version; [Environment]::OSVersion.Version   # record
$l = Join-Path $env:TEMP "repops-uc05-live"          # outside the repository
New-Item -ItemType Directory -Force $l | Out-Null
$b = Join-Path $l "repops.exe"
go build -o $b ./cmd/repops                          # the shipped binary, no build tags
$LASTEXITCODE                                        # expected: 0
Push-Location $l
Get-ChildItem Env: | Where-Object Name -like "REPOPS_*"      # expected: no output (never set for the live run)
$F1 = Join-Path $l "F1"                              # must not exist
$F2 = Join-Path $l "F2"
New-Item -ItemType Directory -Force (Join-Path $F2 "repops-e2e-del-d") | Out-Null
Set-Content -Path (Join-Path $F2 "repops-e2e-del-d\keep.txt") -Value "keep"
Test-Path $F1                                        # expected: False
```

Run each RepOps command as `& $b <command>; $LASTEXITCODE` in this window (for example `& $b delete; $LASTEXITCODE`). In the selection view: type a fixture name to filter, Space to select, Enter to continue. At the copy choice type `copy` or `nocopy`; the folder prompt takes the path of `$F1` or `$F2` (the absolute path is fine). At the end: `Pop-Location`, then `Remove-Item -Recurse -Force $l`.

### 5.2 Independent checks (not RepOps)

- The machine account's repositories page in the browser signed in as `yeahOkLu23` (exists or not), before and after each write step.
- For the public fixture: before D3 `curl.exe -q -s -o NUL -w "%{http_code}" https://api.github.com/repos/yeahOkLu23/repops-e2e-del-b` gives `200`; after D3 `404`.
- The owner's own git on `F1` after D3: `git clone "$F1\repops-e2e-del-a" "$l\work"`, then `git -C "$l\work" branch -r` and `git -C "$l\work" tag`. The branches and the tag written down before D3 must be there (`origin/main`, `origin/feature-x`, `v0.1`). `Get-ChildItem $F1` shows `repops-e2e-del-a` and `repops-e2e-del-b` and **no** `.repops-incomplete` folder.
- The remote URL of each copy: `git --git-dir="$F1\repops-e2e-del-a" config --get remote.origin.url` shows `https://github.com/yeahOkLu23/repops-e2e-del-a.git` with no user information.

### 5.3 NFR-01 search (D3, read-only)

```powershell
Get-ChildItem -Recurse -File -Force $F1 |
  Select-String -SimpleMatch -Pattern 'gho_','ghu_','ghr_','x-access-token','eC1hY2Nlc3MtdG9rZW46','authorization','extraheader' -List
```

`Select-String` is case-insensitive by default. Expected: **no output**. `eC1hY2Nlc3MtdG9rZW46` is the base64 of `x-access-token:`. A match is a failure of NFR-01: stop, do not paste the match anywhere, report only the file name and which pattern matched.

### 5.4 Restore once into an empty repository (optional, decided in the approval; spec §4.9 limitation, D-066)

Purpose: prove, once, that the restore and re-publish lines **printed by the report** work on a real copy of a real repository. After D3, from the report:

1. Run the printed `git clone "<copy path>" NEW_FOLDER` line with `NEW_FOLDER` = `$l\restored`. Expected: a working copy with the same branches and tag. If git says "detected dubious ownership", record it (D-066: a known limitation, not a failure of this step) and do not change `safe.directory` on RepOps' behalf; the owner may add the folder to git's `safe.directory` himself.
2. In the browser as `yeahOkLu23`, create the empty private repository `repops-e2e-del-restore`. Run the two printed re-publish lines with `NEW_REMOTE_URL` = `https://yeahOkLu23@github.com/yeahOkLu23/repops-e2e-del-restore.git` (the user name in the URL makes the owner's own credential helper ask for **that** account, not a cached personal one; the owner checks the account in the prompt, and enters nothing for any other account). These are the owner's own git and credentials, never RepOps' token; nothing is pasted.
3. In the browser, the empty repository now shows the branches and the tag. Record it. The owner then deletes `repops-e2e-del-restore` in the browser.

If the owner does not approve this part, record "not run".

### 5.5 What the run decides

- **H-1** (the repository is gone right after the `204`, so the state check is not needed and the final revalidation and `DELETE` agree): decided by D3 and D5 (`succeeded` and gone in the browser).
- That the real revalidation and the real reference check match what GitHub serves (a verified copy is accepted, not "changed since preview"): D3.
- The real upgrade (AC-32b): D0 to D3.
- NFR-01 over real copies: section 5.3.
- The real classifier on the one pre-check detail: D4.

## 6. Live observations of the real `DELETE` (not pass criteria)

The shipped binary has no request log, and no instrumented build, proxy or `GODEBUG` request dump is used (as for H-2 in UC-04: no instrumented build, no authenticated `curl`, no proxy). So, with the shipped binary:

- **Method and path of the real `DELETE`**, and that it has **no body** (AC-14): **not directly observable.** They are proved offline by the stub tests of the real adapter and operation (slices 1 and 2) and by the allowlist; record "not observed live". What the owner can see is that the repository is gone and that the report says `succeeded`.
- **One `DELETE` per repository and at least one second between two** (AC-14, the real adapter with the real copier, QA-S7-2): the owner records, for D3 and D5, the **times** that GitHub shows for the two repository deletions in the machine account's security log (https://github.com/settings/security-log, the event for a deleted repository, for example `repo.destroy`; the full timestamp if the page shows it on hover; the event name is GitHub's and not verified here) and the number of events per repository (expected: one each). If the page shows minutes only, record "not observable". Expected: the two deletions of D3 are at least one second apart (the copy of the second repository takes real time in between). This is a lower bound seen from outside, not a measurement of RepOps' own pacing.
- The report of each run, as printed (names, outcomes, copy paths with the temporary folder name shortened to `<F1>`).

## 7. What to record (on #14)

| Field | Value |
|---|---|
| Approval reference (the owner's message approving this list, and whether the restore part is included) | |
| Date, commit hash, Go version, git version, OS build, terminal | |
| Pre: inventory before (names), fixtures present, `F1` absent, `F2` content | |
| D0: "Connected as" line (account name only); the authorization page did not list `delete_repo` (yes/no) | |
| D1: the delete-permission text shown before the code (yes/no), exit code, no selection shown (yes/no) | |
| D2: token-validity notice (yes/no), the preview's names and folder (abort rule), exit code, `del-a` exists, `F1` absent | |
| D3: no upgrade text (yes/no), the preview's names, the report's entries and exit code, the independent checks (browser, `200` then `404`, the clone's branches and tag), the NFR-01 search result, the remote URLs, the security-log times | |
| D3 restore (if approved): clone result, push result, what the empty repository shows; "dubious ownership" (yes/no) | |
| D4: the preview's name, `failed` detail text, exit code, `del-d` exists, `F2` unchanged | |
| D5: the preview's names, the line "no local copy", the report's entries, exit code, both gone, no folder created, the security-log times | |
| D6: message summary, exit code | |
| D7: authorization revoked (yes/no); local folders removed; inventory after; the difference with the inventory before (expected: the four fixtures only) | |
| Section 6 observations: which were observable | |
| Pass or fail per step; anything unexpected | |

## 8. What this run cannot decide

- Failures (401, rate limit, 403, timeouts), interrupts during a real copy, archived and fork fixtures, and the full-disk and path-length cases are **not** provoked live; they are covered offline with real git and the stub, and by the manual harness (AC-35) (spec §7 "Not done live").
- The undocumented endpoint `GET /repositories/{id}` is used only after an ambiguous deletion, which this run does not provoke; it stays an offline-tested Hypothesis about GitHub's behavior (ADR-0005).
- Linux and macOS.
