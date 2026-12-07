# QA Validation: UC-02 Slice 3 (`repops list`) and UC-02 Completeness

> **Status:** QA validation, 2026-12-07. Issue [#10](https://github.com/LorenaMuralha23/repops/issues/10).
> **Under test:** the uncommitted working tree on branch `feat/10-slice3-list-command` (base `e156790`, where slices 1 and 2 are merged).
>
> - New: `internal/cli/list.go`, `internal/cli/list_test.go`, `internal/cli/list_guard_test.go`.
> - Changed code: `internal/cli/commands.go` (`list` command and help), `internal/cli/cli.go` (`Deps.Location`), `internal/cli/access.go` (comment only).
> - Changed tests: `internal/cli/cli_test.go` (help cases), `internal/core/listing/listing_test.go` (QA-V35 case).
> - Changed docs: `README.md`, plan §9 "Slice 3 as implemented".
>
> **Checked against:** [UC-02 spec](../specs/uc-02-list-owned-repositories.md) §4–§7 and every AC (as amended by D-048/D-049); [plan](../architecture/plans/uc-02-implementation-plan.md) §3, §7, §8 (incl. §8.2 AC-30), §9; [D-040, D-046..D-049](../decisions.md); [slice-1](validation-uc-02-slice-1.md) and [slice-2](validation-uc-02-slice-2.md) reports; `requirements.md` verification column of FR-03, FR-05..FR-08, FR-32, FR-33, FR-40, NFR-08, NFR-09.
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. Mutations and probes ran on a copy of the working tree in the session scratchpad. The binary was built in the scratchpad and run only for `help`, `help list` and usage errors (no command that touches the keychain or GitHub). No request reached GitHub. The only repository file written is this report.

## Verdict

**Approved (slice 3).** Every requested check passes:

- Build, vet (windows/linux/darwin), gofmt, `go test -count=1 ./...`, `-count=10` on `cli` and `core/listing`, and `go mod verify` all pass. No dependency was added, and no binary is left in the repository.
- The output follows the D-048 layout: aligned columns, every S-7 field, the date in the injected zone, "never pushed", "no description" (raw-blank rule), an empty line, then "1 repository" or "N repositories". An empty account prints only "no repositories found". Entries go to stdout, failures to stderr, and stdout stays empty on every failure.
- The failure catalogue matches spec §4.5/§6 and S-3. Every listing failure prints three lines: the reason, "No list is shown because it would be incomplete.", and what to do. Every failure exits 1, including an interrupt (D-046).
- AC-18..AC-25 (the D-040 end-to-end re-verification of FR-03, FR-32 and FR-33), AC-36, AC-37, AC-10 and QA-V35 are covered through `cli.Run` with fakes only at the ports.
- Sentinel checks run on stdout and stderr of every list test (`execList`), including the panic path.

I applied 26 mutations to `list.go`: 24 killed, 2 survived. Neither survivor hides a defect today (QA-V40, QA-V41). The **AC-30 live procedure (plan §8.2) needs corrections before it is run** (QA-V42). It is not run in this slice, so this does not block slice 3, but it blocks AC-30.

**UC-02 completeness.** Every mandatory AC is covered at its level except AC-30 (live, pending owner approval) and AC-29 on macOS/Linux (CI, D-025). This matches what DEV reported. After AC-30 passes with the corrected procedure, #10 can be presented to the owner as complete, with AC-29 macOS/Linux carried as the existing project-wide CI follow-up (as in #9).

## Evidence

### 1. Build, checks, tests

```
$ go version                                   -> go1.27.4 windows/amd64
$ go build ./...                               -> ok
$ go vet ./...                                 -> ok
$ GOOS=linux  go build ./... && go vet ./...   -> ok
$ GOOS=darwin go build ./... && go vet ./...   -> ok
$ gofmt -l .                                   -> (no output)
$ go mod verify                                -> all modules verified
$ git diff --stat main -- go.mod go.sum        -> (no output: unchanged)
$ go test -count=1 ./...
ok  internal/adapters/github   ok  internal/adapters/keychain   ok  internal/cli
ok  internal/core/auth         ok  internal/core/listing        ok  internal/core/ports
ok  internal/core/text         ok  internal/testfakes
$ go test -count=10 ./internal/cli/ ./internal/core/listing/   -> ok, ok
$ go test -count=1 -v -run TestList ./internal/cli/            -> 26 top-level tests PASS
$ go test -v -run TestListOwnedReadsEveryPage ./internal/core/listing/
--- PASS: TestListOwnedReadsEveryPage/total_150_as_40+40+40+30_(AC-33,_QA-V35)
$ git status --short   -> only the 10 files listed above; no *.exe, no list output files
```

`cmd/repops/main.go` is unchanged. It passes no `Location`, so `time.Local` applies (FR-06, P-4).

### 2. Output (binary in the scratchpad)

- `repops help list` → exit 0, help on stdout. It says what is listed and what is not, that there is no list on a page failure, the fields, the order, the total after an empty line, and that `repo` is needed.
- `repops help` → the command table includes `list     List the repositories you own on GitHub`.
- `repops list extra` → exit 2, stdout empty, stderr `repops list: unexpected argument "extra"` plus usage. `repops list --json` → exit 2, stdout empty.

Rendering through `cli.Run` with fakes:

- `TestListLayoutIsAligned` checks the exact bytes:
  ```
  Alpha    private  fork: no   archived: no   README: no  pushed 2026-05-10  A sample project
  alpha-2  public   fork: yes  archived: yes  README: no  never pushed       no description

  2 repositories
  ```
- QA probe, single repository with inner spaces and a TAB in the description: `"solo  public  fork: no  archived: no  README: no  pushed 2026-05-10  two  spaces\\tand tab   inside\n\n1 repository\n"`. Inner whitespace is kept, the TAB is escaped and the singular form is used.
- AC-02: `2026-03-01T02:30:00Z` shows `pushed 2026-02-28` in UTC−03:00 and `pushed 2026-03-01` in UTC. AC-03: null/empty/raw-blank (`" \t\x1b\u200b\u202e "`) → `no description`; `"  text  "` → `text`; 350 and 2,000-character descriptions and a 100-character name are shown in full; no trailing space. Empty account (AC-09): stdout is exactly `no repositories found\n`, exit 0.
- Hostile visibility (QA probe; the value is not an enum check, see QA-V40): `INTER\x1b[31mNAL\u202e\n` is shown as the visible escape `INTER\x1b[31mNAL\u202e\n`, with 1 entry by the layout rule.

### 3. Failure catalogue (QA probe through `cli.Run`; page 2 fails after page 1 succeeded)

Every run: exit 1, stdout `""`, no page-1 name, and each stderr line is prefixed `repops list: `. Line 2 is always `No list is shown because it would be incomplete.`

| Cause | Line 1 | Line 3 |
|---|---|---|
| Primary rate limit, reset given in UTC−03:00 | `GitHub rate limit reached during the repository listing; resets at 2027-01-15T08:00:00Z.` (converted to UTC, RFC 3339) | `Run the command again after the limit resets.` |
| Secondary, retry-after 60 s | `GitHub secondary rate limit reached during the repository listing; retry after 1m0s.` | same |
| Rate limit, no time | `GitHub rate limit reached during the repository listing.` | same |
| 401 / probe 401 | `GitHub rejected the stored credential: it may have expired, or the RepOps app may have been revoked.` | `Run "repops login" to connect again, then try again.` |
| 403 + SSO (no probe) | `access restricted by GitHub: single sign-on authorization required.` | `Check your access on GitHub (...), then run the command again.` |
| 403, probe 200 with `repo` / probe network error | `access restricted by GitHub: Resource not accessible; cause could not be determined.` | same |
| 403, probe 200 without `repo` | `insufficient permission: a required permission was removed.` | `Run "repops login" to connect again, then try again.` |
| 403, probe rate limit | `GitHub rate limit reached during the credential validation; resets at 2027-01-15T08:00:00Z.` (QA-V43) | `Run the command again after the limit resets.` |
| Network / timeout | `network error during the repository listing.` / `... (timed out).` | `Check your network connection and run the command again.` |
| 502 / malformed | `unexpected response from GitHub during the repository listing (HTTP 502).` / `... (HTTP 200): malformed response body.` | `Try again later.` |
| Pagination anomaly | `unexpected response from GitHub: <anomaly>.` | `Try again later.` |
| Unknown wrapped error containing `SENTINEL` | `unexpected response from GitHub during the repository listing.` (text not shown) | `Try again later.` |
| Interrupt during the listing | `Interrupted before the listing was complete.` | `Run the command again.` |

Guard-side failures keep UC-01's messages, unchanged. Two examples: missing `repo` gives `insufficient permission: the stored credential lacks the "repo" permission, ...` and `Run "repops login" to connect again.`, with no listing request; no credential gives `not connected to GitHub: no stored GitHub credential was found.` and `Run "repops login" to connect.`

**DEV departures (plan §9).** Each one is acceptable:

1. The `UnexpectedError` reason adds the step and HTTP status ("... during the repository listing (HTTP n): detail"). It keeps the spec intent "unexpected response from GitHub" and adds useful, non-secret context.
2. The what-to-do line after a rejected credential or a removed permission reads `Run "repops login" to connect again, then try again.`. This satisfies "how to connect again" and "try again later" (S-3).
3. An unknown error shows no text. This is safer than the plan (no unvetted error text reaches the terminal).
4. The interrupt wording differs from plan §7. It is acceptable and accurate.

There is also an undeclared but harmless difference: the rate-limit line 3 reuses UC-01's `msgAfterReset` instead of the plan's "Try again after the limit resets.". AC-28 (review): every message is English, states what failed and what to do, and none is only a stack trace. **Pass.**

### 4. End to end through the dispatcher (`list_guard_test.go`, `list_test.go`)

All tests call `cli.Run(ctx, []string{"list"}, ...)` with `testfakes.Store` and `testfakes.Gateway`.

| AC | Test | What is asserted |
|---|---|---|
| AC-18 | `TestListGuardNoUsableCredential` | no credential / unreadable / no keychain / refused: **zero** GitHub requests, UC-01 message, exit 1 |
| AC-19 | `TestListGuardCredentialRejected` | refresh rejected (synctest) and `GET /user` 401: no listing request, "rejected" + connect again |
| AC-20 | `TestListGuardGitHubFailures` | rate limit (UTC reset), 403 (sanitized, `\x1b` escaped), network, 502: no listing request, exactly one `GET /user` |
| AC-21 | `TestListAfterLogout` | list ok → real `runLogout` on the same store → list: "not connected", **zero** requests, exit 1 |
| AC-22 | `TestListRepoOnlyNeedsNoDeletePermission` | `repo` only: 150 entries, no device-code/poll call, no "delete" in the output, exit 0 |
| AC-23 | `TestListLacksRepo` | no scopes / `gist,read:user` / `delete_repo` only: "insufficient permission", `"repo" permission`, no listing request |
| AC-24 | `TestListUsesTheRefreshedToken` | new pair stored before both listing requests; every listing request uses the new token; no refresh text |
| AC-25 | `TestListInterrupt` | during `GET /user` (1 request total); between refresh and write (store holds the complete new pair, no listing request); page 2 pending → ends < 1 s (fake time) after the cancel, no further request, exit 1 |
| AC-36 | `TestListPanicDuringListing` | panic on page 2 with the token and cursor in the panic value: stderr is exactly the crash message, stdout empty, exit 1, no sentinel |
| AC-37 | `TestListUnicodeText` | Japanese, Arabic and U+1F600 unchanged; ZWJ shown as `\u200d` |
| AC-10 | `TestListHostileText` | 13 hostile runes (incl. CSI, OSC, LF, CR, U+0085, U+009B, U+2028/9): entries by the layout rule = 13, no raw rune, visible escapes present |
| QA-V35 | core + CLI | 40+40+40+30 → 150 entries, 4 requests (**closed**) |

Also covered end to end: AC-01/AC-32/AC-33 page patterns with cursor variables; AC-06/07/08/35; AC-11 (only `GetUser`/`ListOwned`, store unchanged); AC-12..AC-17 and AC-31/AC-33 failures on page 1 and page 2, with no request after the failed one; every AC-15 probe outcome with exactly one probe; and the AC-13 negative case.

**D-040 re-verification on #10:**

- FR-03 (guard first): AC-18, AC-19, AC-20 and AC-23 show zero listing requests.
- FR-32 (list after logout fails as FR-03): AC-21.
- FR-33 (listing works without `delete_repo`, with no upgrade): AC-22.

All three are **satisfied end to end offline**. AC-30 adds the live confirmation of FR-32 (logout → list) and FR-33 (`repo`-only connection).

### 5. Secrets

`execList`, used by every list test, asserts on stdout+stderr that:

- no `SENTINEL` substring appears (all token and cursor sentinels contain it);
- none of the `accessSentinels` appear;
- no base64 of the login sentinels appears;
- no raw control or Cf rune appears.

The panic test puts the access token and the cursor in the panic value, and neither is printed. `TestListRequestsCarryTheTokenOnlyAsTheSecret` checks that the token travels only as the request secret, never in the cursor variable. The unknown-error probe confirmed that an unvetted error text with a sentinel is not printed. `list` creates no file and writes no log.

### 6. Mutations on `list.go` (scratchpad copy; each mutant run with `go test ./internal/cli/`)

Killed (24):

- M02–M05, M25: wrong what-to-do line for the restricted, network, rate-limit, permission-removed and rejected cases.
- M06–M11: a `listFailure` case removed (anomaly, interrupt, permission removed, restricted, rate limit, rejected).
- M12: HTTP status dropped.
- M13: column padding changed.
- M14/M15: no empty line before the total.
- M16: "no list" line removed.
- M17: private shown as public.
- M18/M19: README, fork and archived swapped.
- M20: zone ignored.
- M22: `repo` check skipped.
- M23: no trim.
- M24: blank test run on the sanitized text.
- M26: unexpected-error detail dropped.

Survived (2):

- **M01**: an unsanitized visibility value (`return v`). See QA-V40.
- **M21**: default `time.Local` replaced by UTC. See QA-V41.

### 7. AC-30 procedure review (plan §8.2)

The safety intent is sound. The procedure is read-only, runs on the machine account, needs owner approval, never extracts a token, revokes the app afterwards, and creates fixtures only in a separate approved write step. The name extraction is **correct** for the actual output format:

- `Where-Object { $_ -ne '' }` drops the single empty line, and `Select-Object -SkipLast 1` drops the total. This holds for one repository (`1 repository`) and for N repositories.
- `($_ -split '\s+')[0]` is the name. Lines have no leading space, and GitHub names cannot contain whitespace. Descriptions are the last column, and sanitized text cannot add a line, so spaces or escapes in descriptions do not affect it.
- For an empty account, the only line `no repositories found` is skipped by `SkipLast`, so the set is empty and `-Tail 1` shows the message.

The defects (QA-V42) are listed below:

1. **Output files are written in the repository root, and `*.txt` is not git-ignored.** `list.txt` holds the machine account's private repository names and descriptions, and an accidental `git add .` would publish them. `.exe` is ignored, but the build also lands in the root.
2. **The README check is a regex substring match** (`Select-String -Pattern '<a>|<b>'`). A fixture name can match a longer name or a description, `.` is a regex metacharacter, and the result must be read by eye.
3. **No leak scan.** DEV's hand-off mentions a "leak grep", but plan §8.2 contains none. UC-01's live run used `gh[opsur]_`, `github_pat_` and `Bearer`. A `gho_`-only pattern would miss `ghu_`/`ghr_`, which are the GitHub App user and refresh tokens this app gets. Matches must not be printed (`-Quiet`).
4. **Account and permission precondition not enforced.** "`login` only if not connected" can reuse a stored connection of another account, for example a development connection of the owner's personal account, whose private repository names would then be listed. The steps also do not check `repo`-only. Start with `logout`, then a fresh `login` approved in a browser verified as the machine account (D-026). The app should be unauthorized beforehand, as it was revoked after UC-01 AC-32a.
5. **Comparison is informal.** The noted names should be saved to a file and compared with `Compare-Object -CaseSensitive`. Also check that stderr is empty and that the output has the layout (empty line, then total).
6. **Fixture without README.** It should be a non-empty repository (a default branch with a non-README file) so the root-tree path is exercised. An empty repository only exercises the no-default-branch shortcut. The README-present fixture should be a root `README.md` file.
7. (Info) In Windows PowerShell 5.1, `>` re-encodes native output, so non-ASCII descriptions can show as mojibake in the file. Names are ASCII and unaffected. PowerShell 7.4+ preserves bytes.

**Proposed corrected procedure** (PowerShell 7, repository root; nothing is written inside the repository):

```powershell
# Preconditions (owner): browser signed in as the machine account and verified (D-026);
# the RepOps app is NOT listed at https://github.com/settings/applications on that account;
# the Repositories tab (Type: All, no search) viewed as the machine account shows private
# repositories too (or there are none) - otherwise stop and tell the PO; the two fixtures
# exist (with root README.md; non-empty without any README) - creating them is a separate
# owner-approved write step, done in the browser as the machine account.
# The owner writes the noted names, one per line, to $w\expected.txt.

$w = Join-Path $env:TEMP ("repops-ac30-" + [guid]::NewGuid())
New-Item -ItemType Directory $w | Out-Null
go build -o "$w\repops.exe" ./cmd/repops

& "$w\repops.exe" logout                       # start clean (offline; fine if nothing stored)
& "$w\repops.exe" login                        # approve in the verified machine-account browser;
                                               # the page must request "repo" only; output must name the machine account
& "$w\repops.exe" list > "$w\list.txt" 2> "$w\list-err.txt"; $code = $LASTEXITCODE
$code                                          # expect 0 (if not 0, stop; read list-err.txt)
(Get-Item "$w\list-err.txt").Length            # expect 0

$all     = @(Get-Content "$w\list.txt")
$entries = @($all | Where-Object { $_ -ne '' } | Select-Object -SkipLast 1)
$all[-2] -eq ''                                # expect True (layout: empty line before the total)
$all[-1]                                       # expect "<count> repositories" (or "1 repository")
$names = $entries | ForEach-Object { ($_ -split '\s+')[0] }
$names.Count                                   # expect = noted count
Compare-Object -CaseSensitive (Get-Content "$w\expected.txt") $names   # expect no output

foreach ($n in '<fixture-with-readme>', '<fixture-without-readme>') {
  $f = ($entries | Where-Object { ($_ -split '\s+')[0] -ceq $n }) -split '\s+'
  "$n -> $($f[6]) $($f[7])"                    # expect "README: yes" then "README: no"
}

Select-String -Path "$w\list.txt","$w\list-err.txt" -CaseSensitive -Quiet `
  -Pattern 'gh[opsur]_','github_pat_','Bearer'  # expect False (never print matches)

& "$w\repops.exe" logout
& "$w\repops.exe" list > "$w\after.txt" 2>&1; $LASTEXITCODE   # expect 1
Get-Content "$w\after.txt"                     # expect "not connected to GitHub ..." + Run "repops login" to connect.

Remove-Item -Recurse -Force $w                 # list data never kept, never committed
# Then, as the machine account in the browser: revoke the RepOps app at
# https://github.com/settings/applications and confirm it is no longer listed.
```

Record the evidence as counts and pass/fail only: exit codes, count, Compare-Object empty, README yes/no, leak scan False, post-logout message. Do not record repository names.

### 8. UC-02 completeness (spec §7)

| AC | Level | Where | Status |
|---|---|---|---|
| 01, 02, 03, 06, 07, 08, 09, 10, 11, 31, 32, 33, 35, 37 | U + C | core/listing, cli | covered |
| 04, 05 | U (full table) + A + C (one case each) | slices 1–3 | covered |
| 12, 13, 14, 15, 16, 17 | A + U + C | slices 1–3 | covered |
| 18, 19, 20, 21, 22, 23, 24, 25 | C (dispatcher) | `list_guard_test.go` | covered |
| 26 | A + C | slices 1, 3 | covered |
| 27, 34, 38 | A + R | slice 1 | covered |
| 28 | R | this report §3 | pass |
| 36 | C | `TestListPanicDuringListing` | covered |
| **29** | CI | — | Windows only; macOS/Linux pending CI (D-025) |
| **30** | L | — | **not run**; fix the procedure (QA-V42), then run with owner approval |

No other mandatory AC is uncovered. FR-05's "count equals the API count" at ≥150 and FR-07 are verified offline only, as approved in D-046 and recorded in spec §10.

## Findings

| ID | Severity | Finding | Suggested action |
|---|---|---|---|
| QA-V35 | — | Closed: the 40+40+40+30 case was added to the core and CLI tests and passes. | None. |
| QA-V40 | Minor (test gap) | Mutant M01 (`visibility()` returns the raw value for non-PUBLIC/PRIVATE) survives. No test uses a hostile visibility value, and the adapter does not restrict it to an enum. The current code is correct (QA probe: escapes shown, 1 entry). | Add a hostile visibility value to `TestListHostileText` or `TestListDescriptionsAndStates`. |
| QA-V41 | Info | Mutant M21 (`nil` Location → UTC instead of `time.Local`) survives. The production default is verified by review only (`main.go` passes no Location). | Optional: a unit test that `runList` with `Location: nil` renders in `time.Local` (set `time.Local` to a fixed zone inside the test). |
| QA-V42 | Major (procedure; blocks AC-30 only) | The plan §8.2 AC-30 steps write `list.txt` into the repository (not git-ignored); check README by regex substring; have no leak scan; and do not force a fresh machine-account, `repo`-only connection. See §7 items 1–6. | Replace plan §8.2's AC-30 steps with the corrected procedure in §7 before asking the owner to run it. |
| QA-V43 | Info | A rate limit on the item 4a probe is reported as "... during the credential validation", though the user ran `list`. It is accurate (the probe is `GET /user`) and satisfies "rate limit reached" with the UTC reset. | None, or word the step as "the access check" in a later UC. |
| QA-V44 | Info | `runList` ignores the error of the single `io.WriteString` to stdout, so a closed pipe still exits 0. No partial list is possible from RepOps's side, and no spec AC covers it. | None for UC-02; revisit if machine-readable output is ever added. |

## Limitations

- Windows only (D-025). `GOOS=linux` and `GOOS=darwin` were checked with build and vet only. `-race` is unavailable (no cgo).
- No live GitHub call and no real-keychain run by QA. AC-30 is not run, and the corrected procedure is unexecuted.
- AC-13's 200-with-GraphQL-rate-limit, the A-3/A-4/A-7 and A-1 cases, and the invalid-total cases are classified in the adapter and core (slices 1–2, validated there). At the CLI they are exercised through their typed errors.
- Wide-character (CJK) column misalignment is cosmetic and documented in the README. It was not measured.
