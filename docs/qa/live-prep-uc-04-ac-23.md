# UC-04 AC-23: Live Run Preparation (Proposed Operation List)

- **Status: Approved by the owner and run on 2026-12-10 (all steps passed; L8: authorization revoked and fixtures deleted). Evidence on [#13](https://github.com/LorenaMuralha23/repops/issues/13).** The text below is the procedure as approved; it is kept for reference and must not be re-run without a new approval.
- **Original status: Proposed, not approved, not run.** Prepared by DEV in UC-04 slice 6 ([plan](../architecture/plans/uc-04-implementation-plan.md) §10.3). **Nothing in this document may be executed until the owner approves this exact operation list** (spec AC-23, D-026, D-060 OQ-4) and QA has confirmed the pre-run checklist (QA-S4-3). The approval of the procedure (D-060) does not replace this approval.
- **Spec:** [UC-04](../specs/uc-04-change-visibility.md) §7 "Live procedure (AC-23)": steps L0 to L3 and L5 to L8. **L4 is left out** (D-060).
- **Who runs it:** the owner, typing every command (OQ-4). DEV and QA never run it and never claim it.
- **Account:** the machine account `yeahOkLu23` only. The owner's personal account and its repositories are never named or touched.
- **Evidence:** on [#13](https://github.com/LorenaMuralha23/repops/issues/13), as in section 6; never a token, device code or personal path.

## 1. Fixtures

Three repositories, created by the owner in the browser **signed in as `yeahOkLu23`**, each empty (no README, no license, no `.gitignore`), no description, non-fork, non-archived, holding nothing of value:

| Name (proposed; placeholders until approved) | Created as |
|---|---|
| `repops-e2e-vis-a` | private |
| `repops-e2e-vis-b` | private |
| `repops-e2e-vis-c` | public |

The names are chosen to be unique to the machine account. Before approving, the owner confirms, signed in to the **personal** account in another browser profile, that no repository with these names exists there (so a run that somehow used the personal account could not find them). Archived and fork fixtures are not used live (spec §7).

## 2. Safeguards

1. **Browser check of the account.** Before creating the fixtures, before L0's device-code approval and before L1, the owner checks in the browser (avatar menu) that the signed-in account is `yeahOkLu23`. The device-code page must be approved in that browser only.
2. **L1 right after L0.** `repops visibility` does not print the connected account, so L0 must show "Connected to GitHub as yeahOkLu23." and L1 must follow immediately: no `logout`, `login` or other RepOps command in between, in the same window.
3. **Unique fixture names** (section 1): the selection view of L1 must list the three fixtures and otherwise only repositories the owner knows to belong to the machine account (for example earlier test fixtures), nothing of the personal account. If it shows anything else, press Esc (cancel, exit `4`) and stop. Only the fixtures are ever selected.
4. **Independent state check** after every write step: an unauthenticated, read-only request, never RepOps itself:
   ```powershell
   foreach ($n in "repops-e2e-vis-a", "repops-e2e-vis-b", "repops-e2e-vis-c") {
     "$n " + (curl.exe -q -s -o NUL -w "%{http_code}" "https://api.github.com/repos/yeahOkLu23/$n")
   }
   ```
   `200` means public, `404` means private (or absent). `curl.exe` sends no token here: there is no `-H Authorization`, and `-q` (which must be the first argument) stops it from reading a `.curlrc` that could add a header. Unauthenticated requests are limited to 60 per hour; this procedure uses 15 (5 checks of 3). Optionally, the machine account's repositories page in the browser.
5. **Permission.** `repops login` asks for `repo` only; the authorization page must not list "delete repositories" (`delete_repo`). If it does, do not approve; stop.
6. **L8 revoke.** At the end the owner revokes the RepOps authorization on the machine account (GitHub keeps issued tokens valid until revoked, FR-32).
7. **No secrets in evidence.** No token, device code, keychain value or screenshot with other windows; no path that names the owner's user folder (use `$env:TEMP`).
8. **Stop rule.** Any unexpected result (another account, an unexpected repository in the list, an exit code other than the expected one, a fixture in the wrong state) stops the run; the owner reports it on #13 and nothing else runs until the orchestrator and the owner decide.

## 3. Pre-run checklist (for QA to confirm before the run)

- [ ] The exact list of section 4 is approved by the owner, with the fixture names.
- [ ] The commit to test is merged on `main` and recorded; the binary is built from it as in section 5.
- [ ] The browser used for GitHub is signed in as `yeahOkLu23` (checked by the owner).
- [ ] The fixture names exist only on the machine account (section 1).
- [ ] L1 follows L0 with no `logout` or `login` in between.
- [ ] No step names a repository of the owner's personal account.
- [ ] No token is pasted anywhere; no `GH_TOKEN` or similar is needed (RepOps does not read it).

## 4. Exact GitHub operation list (for approval)

"Write" is anything that changes state on GitHub. Requests RepOps sends are listed per command; the progress line, report and exit code are what the owner records.

| # | Step | Who and how | GitHub operations | Writes |
|---|---|---|---|---|
| 1 | F1 | owner, browser as `yeahOkLu23` | create repository `repops-e2e-vis-a`, private, empty | 1 |
| 2 | F2 | owner, browser | create `repops-e2e-vis-b`, private, empty | 1 |
| 3 | F3 | owner, browser | create `repops-e2e-vis-c`, public, empty | 1 |
| 4 | F-check | owner, `curl.exe -q` (safeguard 4) | 3 unauthenticated `GET /repos/yeahOkLu23/<name>`; expected `404`, `404`, `200` | 0 |
| 5 | L0 | owner: `repops logout`, then `repops login`, approving the device code as `yeahOkLu23` with `repo` only | `logout`: none on GitHub (local credential removed). `login`: `POST github.com/login/device/code`, `POST github.com/login/oauth/access_token` (polling), `GET /user`. Expected: "Connected to GitHub as yeahOkLu23."; no delete permission asked (FR-33) | 1 (the OAuth authorization of the RepOps app on the machine account) |
| 6 | L1 | owner: `repops visibility`; select `repops-e2e-vis-a` and `-b`; `public`; type `2` | `GET /user` (guard), `POST /graphql` (listing, read-only query, one page), then for a and b in order: `GET /repos/yeahOkLu23/<name>`, `PATCH /repos/yeahOkLu23/<name>` with `{"visibility":"public"}`. A state-check `GET` follows a `PATCH` only if its answer does not prove the change. A token refresh (`POST /login/oauth/access_token`) happens only if the token has less than 1 h left (not expected right after L0). Expected (spec AC-23 L1, clarified by D-063): both `succeeded`, exit `0`, and the independent unauthenticated check (row 7) shows both public | 2 (`PATCH`) |
| 7 | L1 check | owner, `curl.exe -q` | 3 `GET`; expected `200`, `200`, `200` | 0 |
| 8 | L2 | owner, at least 60 s after L1: `repops visibility`; select a and b; `private`; `y` | as L1 with `{"visibility":"private"}` | 2 (`PATCH`) |
| 9 | L2 check | owner, `curl.exe -q` | expected `404`, `404`, `200` | 0 |
| 10 | L3 | owner: `repops visibility`; select a, b and c; `private`; `y` | `GET /user`, listing; preview skips a and b "already private"; `GET` and `PATCH {"visibility":"private"}` for c only | 1 (`PATCH` c) |
| 11 | L3 check | owner, `curl.exe -q` | expected `404`, `404`, `404` | 0 |
| 12 | L5 | owner: `repops visibility`; select a and b; `private` | `GET /user`, listing only; zero eligible: no prompt, no `PATCH`, no report, exit `0` | 0 |
| 13 | L6 | owner: `repops visibility`; select a; `public`; type `5` (wrong) | `GET /user`, listing only; cancelled, exit `4` | 0 |
| 14 | L6 check | owner, `curl.exe -q` | expected `404`, `404`, `404` (a unchanged) | 0 |
| 15 | L7 | owner: `repops logout`, then `repops visibility` | none on GitHub; the second command fails before any request: "not connected", how to connect, exit `1` (FR-03, FR-32) | 0 |
| 16 | L8 | owner, browser as `yeahOkLu23`: Settings, Applications, Authorized OAuth Apps, revoke RepOps (https://github.com/settings/applications) | revoke the authorization | 1 |
| 17 | L8 (owner's choice, to be stated in the approval) | owner, browser | keep the three fixtures, or delete each one (repository Settings, Delete) | 0 or 3 |

Totals: 5 visibility changes by RepOps (2 + 2 + 1), 3 repository creations, 1 authorization grant and 1 revocation by the owner, and optionally 3 deletions by the owner in the browser. RepOps never asks for `delete_repo` and deletes nothing. No other repository, account or setting is touched.

## 5. Build and session (PowerShell, before L0)

```powershell
$env:GOTOOLCHAIN = "local"
git switch main; git pull --ff-only                  # the approved commit
git status --short                                   # expected: no output
git rev-parse HEAD                                   # record
go version; [Environment]::OSVersion.Version         # record
$l = Join-Path $env:TEMP "repops-uc04-live"          # outside the repository
New-Item -ItemType Directory -Force $l | Out-Null
$b = Join-Path $l "repops.exe"
go build -o $b ./cmd/repops                          # the shipped binary, no build tags
$LASTEXITCODE                                        # expected: 0
Push-Location $l
Remove-Item Env:REPOPS_VISIBILITY_HARNESS -ErrorAction SilentlyContinue   # never set for the live run
```

Run each RepOps command as `& $b <command>; $LASTEXITCODE` in this window (for example `& $b visibility; $LASTEXITCODE`). In the selection view: type a fixture name to filter, Space to select, Enter to continue. At the end: `Pop-Location`, `Remove-Item -Recurse -Force $l`.

## 6. What to record (on #13)

| Field | Value |
|---|---|
| Approval reference (the owner's message approving this list) | |
| Date, commit hash, Go version, OS build, terminal | |
| F-check: three HTTP codes | |
| L0: "Connected as" line (account name only), delete permission not asked (yes/no) | |
| L1, L2, L3: the preview's eligible and skipped lines (fixture names only), each report's entries, exit code, the HTTP codes of the check after it | |
| L5: no prompt (yes/no), exit code | |
| L6: exit code, HTTP codes after it | |
| L7: message summary, exit code | |
| L8: authorization revoked (yes/no); fixtures kept or deleted | |
| Pass or fail per step; anything unexpected | |

Pass criteria (spec AC-23): every step's expected result observed; the visibility seen by the independent check matches each report; nothing outside the three fixtures changed.

## 7. What the run can and cannot decide

- **H-1** (listing and re-check agree on identifier, owner and visibility): decided by L1 to L3. If they did not agree, the repositories would end `failed` "changed since preview" or "revalidation could not be completed" instead of `succeeded`.
- **H-2** (the 200 answer to the `PATCH` carries the new `visibility`): **not directly observable with the shipped binary.** A 200 that does not prove the change leads to one state-check `GET`, and a matching state check also gives `succeeded`; the report shows the same entry either way. Decided by D-063: L1 expects only "both `succeeded`, and the independent unauthenticated check shows both public"; H-2 stays a Hypothesis, with no instrumented build, no authenticated `curl` and no proxy.
- L4 (the 422 "in progress" window) is left out (D-060); that path is covered offline only.
- Failures (rate limit, 401, timeout, SSO) are not provoked live; they are covered offline (spec §10).
