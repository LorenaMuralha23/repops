# QA Validation: UC-01 Slice 5 (guard, refresh, permission check, delete upgrade)

> **Status:** QA validation, 2026-12-06. Issue [#9](https://github.com/LorenaMuralha23/repops/issues/9).
> **Under test:** uncommitted working tree on branch `feat/9-slice5-guard-refresh-upgrade` (base `97cdfc7`). New: `internal/core/auth/{guard,permission}.go`, `internal/cli/access.go` and their tests. Modified: `internal/core/auth/connect.go`, `internal/cli/{login,logout}.go`, their tests, `internal/adapters/github/classify_test.go` (QA-V21), README. Approved docs on the same branch: D-044, spec amendment AC-58/AC-59 and the §6 wording pass.
> **Against:** [UC-01 spec](../specs/uc-01-connect-github-account.md) §4.4–§4.6, §5, §6, §7; [plan](../architecture/plans/uc-01-implementation-plan.md) slice 5 and the AC table; [D-028, D-034(4), D-039, D-040..D-044](../decisions.md); ADR-0003 item 6; open findings QA-V09, QA-V20, QA-V21, QA-V22.
> **Environment:** Windows 11, go1.27.4 windows/amd64.
> - No GitHub request was made. No real `repops` keychain entry was read, created or deleted (`cmdkey /list` shows no `repops` target before and after).
> - Mutations and probes ran on a scratch copy outside the repository. The repository was not modified apart from this file.

## Verdict

**Rejected (slice 5).** One finding blocks the slice, and the fix is small.

- **QA-V24 (blocking):** the guard shows the wrong message when the refreshed pair cannot be saved because the keychain refused access or is unavailable. AC-15 fails for those causes (section 2).
- Everything else passes:
  - Build, vet, gofmt, tests and `go mod verify` all pass. No dependency was added.
  - The refresh order is correct: refresh only when near expiry, write before use, then `GET /user`.
  - A-1, A-2, A-3, D-043 and D-044 are all handled.
  - The upgrade checks the account, both scopes and the exit codes.
  - No secret appears in any output, including a panic during refresh.
  - QA-V09, QA-V20, QA-V21 and QA-V22 are closed.
- **Mutations:** 53 valid mutants. 47 are killed. Of the 6 survivors, 1 is equivalent and 5 are test gaps; I checked the code behind each gap by probe, and it is correct.
- **After the QA-V24 fix**, I expect to approve on re-validation. UC-01 can then be considered complete, with the limitations in section 9 documented.

## Evidence

### 1. Build, checks, tests

```
$ go build ./...                                   -> ok
$ go vet ./... ; go vet -tags keychain ./...       -> ok / ok
$ GOOS=linux go vet ./... ; GOOS=darwin go vet ./...   -> ok / ok
$ GOOS=linux go build ./... ; GOOS=darwin go build ./...  -> ok
$ gofmt -l .                                       -> (no output)
$ go mod verify                                    -> all modules verified
$ git diff main -- go.mod go.sum | wc -l           -> 0 (unchanged)
$ go list -deps ./... (third party)                -> danieljoos/wincred, zalando/go-keyring, golang.org/x/sys/windows (same as slices 2-4)
$ go test -count=1 ./...                           -> all 7 packages ok
$ go test -count=10 ./internal/core/auth/ ./internal/cli/   -> ok / ok
$ go test -cover                                   -> core/auth 87.0%, cli 97.4%
$ go test -race                                    -> not run (cgo disabled; limitation)
```

`internal/adapters/keychain`, `internal/core/ports` and `internal/testfakes` are unchanged from `main`.

### 2. Guard (§4.4)

| Requirement | Evidence | Result |
|---|---|---|
| Refresh only when less than 1 h is left; no refresh without a refresh token or expiry (AC-47) | `TestGuardValidTokenIsNotRefreshed` (token only, exactly 1 h, expiry without refresh token, token only + 401), `TestGuardRefreshesNearExpiry` (59 m, 1 s, already expired), `TestGuardTokenOnlyEntry`. G01 (`>=`→`>`), G02 (2 h), G03 and G04 are killed | Pass |
| The new pair is stored before use; `GET /user` uses the new token (AC-13, S-2, S-9) | `TestGuardRefreshIsSilentAndStoredFirst`: the fake caller's request carries the refreshed token, the store holds it, and the output is empty. G05 (no save), G11 (`GET /user` with the old token), G14 (session with the old token) and G17 (old refresh token kept) are killed | Pass |
| Refresh rejected → "rejected", connect again (AC-14) | `TestGuardFailures/refresh_rejected`; G09 is killed | Pass |
| Refresh rotated but the write failed → no request, "could not be saved", connect again, new pair never shown (AC-15, D-034(4)) | Core: `TestGuardRefreshSaveFails` (write failure and refused access; no `GET /user`; `%v`/`%+v`/`%#v` carry no sentinel). CLI: `TestGuardFailures/refresh_saved_fails` covers **only a generic write error**. My probe with the cause `ErrAccessRefused` prints `the system keychain refused access (locked or denied). Unlock it and run the command again.`. With `UnavailableError` it prints the "no system keychain" message. Neither says the credential could not be saved or asks to connect again (**QA-V24**) | **Fail (partial)** |
| A-2: a refresh that fails without a rejection (network, 5xx, malformed body, 307, rate limit) → continue with the current token; `GET /user` decides (AC-16, AC-56) | `TestGuardRefreshFailureContinues` (core: each case with `GET /user` 200 and 401; CLI: no output, no save, request with the current token). G10 is killed. Probe: an already-expired token with a refresh network failure → `GET /user` 401 → "GitHub rejected the stored credential … connect again", exit 1. That matches the A-2 row's "`GET /user` decides" | Pass |
| `GET /user` before any repository request; 401/network/5xx/rate limit/403 (AC-36, AC-52, AC-54) | `TestGuardFailures` (401, network, 5xx, rate limit with and without a reset time, 403 with ANSI/CR/LF/U+202E): no repository request, at most 1 `GET /user` (a scripted second success is never used), exit 1. G12 is killed | Pass |
| Renamed login: continue as `L2`, one entry; a failed re-key is ignored unless it carries a refreshed pair (A-1, S-15, AC-39, AC-55) | `TestGuardRenamedLogin` (core and CLI, including "refreshed then re-keyed" and "write carrying a refreshed pair fails" → AC-15). G13 and G18 are killed | Pass |
| An interrupt after the refresh response: the write completes, no repository request (AC-35, A-3) | `TestGuardInterruptBeforeTheRefreshWrite` (CLI: the store holds the complete new pair; "Interrupted before any repository was read or changed."); core `TestGuardInterruptAroundTheRefreshWrite` (before the write and inside the write). G08 is killed. G07 survives as equivalent (see the mutation section) | Pass |
| Keychain read problems and no entry (AC-12, AC-40, AC-41, AC-45, AC-25 guard clause) | `TestGuardNotConnected` (no gateway call at all), `TestGuardAfterLogout`, `TestGuardKeychainProblems` (5 cases, no GitHub request; raw store text not shown) | Pass |

### 3. QA-V22: refresh at connect

**Closed.** `validateStored` now calls the same `refreshIfNearExpiry` as the guard, and the re-key is shared (`rekey`).

- **Core tests:**
  - `TestConnectRefreshesNearExpiry`
  - `TestConnectRefreshRejectedReconnects`
  - `TestConnectRefreshFailureContinues`: network, 500, malformed body, 307 and rate limit.
  - `TestConnectRefreshSaveFails`
  - `TestConnectFailureAfterRenewalSaysSo`
- **CLI tests:** `TestLoginRefreshesAStoredEntry`, five cases.
- **Mutations:** C01 (no refresh at connect), C02, C03b, C04, C05 and C06 are killed.
- **Message:** in `loginFailure`, the `RefreshSaveError` case comes **before** the unavailable and refused cases. So `login` prints the right message for refused access; the CLI test uses `ErrAccessRefused`.
- **Gap:** C07 survives. No test covers a login interrupted right after the refreshed pair was saved. My probe shows the right output: `Interrupted. Your stored credential was renewed and is otherwise unchanged.`, exit 1, no `GET /user`, and the new pair stored.

### 4. Permission check (§4.5) and upgrade (§4.6)

| Requirement | Evidence | Result |
|---|---|---|
| Visibility needs `repo`; deletion needs `repo` + `delete_repo` (S-18); without `repo`, both stop with "insufficient permission" (AC-17, AC-18, AC-22) | `TestCheckPermission` (8 rows), `TestPermissionCheckPasses`, `TestPermissionCheckLacksRepo` (scopes `delete_repo read:org` → stop, no device-code request). P01, P02 and L06b are killed | Pass |
| Notice before the code, scopes `repo delete_repo`, code warning, token-validity notice, one entry, "granted" (AC-19, AC-20) | `TestUpgradeGranted` (core: UI order and 1 save; CLI: output order up to the settings link). P03, P04 and L12b are killed. Probe: the stored entry holds the new refresh token and an expiry of receive time + 8 h | Pass |
| Account mismatch (S-10, AC-23) | `TestUpgradeFailures/other_account`: the mismatch, the "M has now authorized…" notice, "sign in to GitHub as M", the link, "authorize as L"; previous entry unchanged. P05 is killed | Pass |
| Approved, but no `delete_repo` (S-19, AC-49); also no `repo` | `delete_repo not granted` and core `repo not granted`. P06 and P07 are killed | Pass |
| Store failure (S-11, AC-24) | `save fails`: raw store text not shown; previous entry unchanged; exit 1. P09 is killed | Pass |
| Denied, abandoned, expired, interrupted while waiting, during the device-code request or before the write → exit 4, nothing stored (D-039, AC-21, AC-34) | `TestUpgradeCancelled` (core 6 cases, CLI 5 cases; `SaveCalls == 0`). P08, P10, P13, L04 and L05 are killed | Pass |
| Network failure at each step (AC-46) | Network at device code, poll and validation → exit 1, entry unchanged | Pass |
| Rate limit at device code, poll and validation, with and without a reset time → exit 1, no request after the limited one, entry kept (D-044, AC-58) | `TestUpgradeRateLimit` (6 runs; the last recorded call is the rate-limited one; the reset time is shown only when provided). P11 (everything treated as "cancelled") is killed | Pass |
| Non-rate-limit 403 at validation → "access restricted by GitHub", sanitized (D-044, AC-59) | `403 at validation` with ANSI/CR/LF/U+202E. P12 is killed. The **sentinel** in the 403 body is redacted by the adapter (`classify.go` redaction, covered since slice 3 for AC-53); the CLI fixture carries the redacted form. This split is adequate | Pass |
| An interrupt inside the write → "granted" (A-3, AC-57) | `TestUpgradeInterruptInsideTheWriteIsGranted` (core and CLI) | Pass |

### 5. Capability-level verification (D-040)

**Adequate.** The fake caller in `access_test.go` stands in for UC-02, UC-04 and UC-05:

- It runs through the real dispatcher (`cli.run`), so the crash handler applies.
- It calls `requireConnection` → `checkPermission` → `requestDeletePermission`.
- It records one "repository request" with the token it would use only after every check passes. "No repository request" is asserted on that record.
- `GitHubGateway` has no repository methods yet, so the gateway call log shows that nothing else was sent (for example, no gateway call at all when there is no entry).

The interrupt exit code is not asserted, which follows spec §12. End-to-end re-verification stays with #10, #13 and #14.

### 6. Secrets (AC-29, NFR-08)

- `execCaller` checks every guard, permission and upgrade run against all sentinels (old pair, refreshed pair, new upgrade pair, device code). It also asserts that no raw control character appears.
- **Forced panic during refresh:**
  - Guard: `TestGuardPanicDuringRefreshShowsNoSecret`. The panic value contains the refreshed and stored tokens. The output is only the crash message, exit 1, and the entry is unchanged.
  - `login`: my probe gives the same result.
- Raw store errors that contain a token are never printed. They are mapped to fixed reasons (`keychainWriteReason`).
- `Session` never formats its token (`TestSessionNeverFormatsTheToken`).
- GitHub logins are shown only as `text.Sanitize(...)`, including the connected login in the upgrade prompt and the success line. My probe with a login containing ESC and U+202E shows escaped text only; mutants L07 and L09 (sanitizing removed) survive because no test uses such a connected login.

### 7. AC-30 message catalogue (review)

The catalogue covers `login.go`, `logout.go` and `access.go`, plus the port and auth error texts.

- Every message is in English.
- Every failure states what failed, and each failure line set ends with what to do. The exceptions are the user's own interrupts, which need no action.
- No message is a stack trace: the crash handler prints a fixed line.

| Intent (§6) | Message | Assessment |
|---|---|---|
| QA-V20 (a): interrupt while validating a stored entry | `Interrupted. Your stored credential was not changed.` (`renewed and is otherwise unchanged` after a refresh) | Closed |
| QA-V20 (b): S-7 hint stated once | `withHint` replaces the outcome with the hint when the user may have authorized | Closed |
| QA-V09: logout when not connected | `Not connected: no stored GitHub credential was found.` | Closed |
| Delete text and "stays granted until revoked" | `msgDeletePermission` | Clear |
| Account mismatch + revoke notice for `M` | `msgMismatch`, `msgMismatchRevoke`, `msgMismatchRetry` | Clear |
| Token-validity notice after the upgrade | `msgUpgradeNotice` | Clear |
| Guard: rejected, network, rate limit, restricted, unreadable, no keychain, refused | `guardFailure` | Clear. The refresh-save case is wrong for two causes (QA-V24) |

Wording notes (not blocking; see QA-V25):

- (i) When the account doesn't match, RepOps says `M` "has now authorized RepOps with permission to delete repositories", even if GitHub did not report `delete_repo` for `M`. The statement is then too strong, but it errs on the safe side.
- (ii) When the upgrade is approved with `delete_repo` but **without** `repo`, the message says `GitHub did not grant the "delete_repo" permission`, which is inaccurate.
- (iii) If the upgrade's poll or validation fails, the user may already have granted `delete_repo` on GitHub. Nothing tells them it stays granted there. The spec does not require this.

Both (i) and (ii) are improbable: OAuth app scopes are granted all or nothing.

### 8. DEV's three points the spec does not define

| Point | DEV behavior | QA recommendation |
|---|---|---|
| (a) `login`: the refresh rotated the pair but the store failed | exit 1. Message: "GitHub renewed the stored credential, but the renewed credential could not be saved: <reason>. The stored credential no longer works." + `Run "repops login" to try again.` | **Accept.** It matches the guard row and D-034(4), and the message is true: the old pair is invalid after rotation (D-028). Running a new device flow in the same run would show the permission notice right after a keychain failure, and would probably fail at the same write. The next `repops login` recovers: the dead refresh token is rejected, so the S-3 reconnect runs (`TestConnectRefreshRejectedReconnects`). This is user-visible behavior, so the PO should add a §4.2 row with owner approval. |
| (b) Validation fails after a successful refresh | "Your stored credential was renewed and is otherwise unchanged." | **Accept.** It follows the QA-V20 principle (do not claim "not changed" after a write) and it is true. The PO should add it to the §6 intents in the same amendment. |
| (c) Upgrade: 401 on the new token → exit 1; the new token must have both `repo` and `delete_repo` | `GitHub rejected the new credential. The deletion was not started …`, exit 1; missing `repo` → `ErrDeleteNotGranted` | **Accept both.** A 401 is a failure, not a user cancellation (§5: "upgrade failures other than cancelled" → 1). Requiring `repo` follows S-18. It also avoids replacing a working `repo` credential with one that would break listing and visibility. Fix the message for the missing-`repo` case (QA-V25 ii). Record this in §4.6 in the same amendment. |

### 9. UC-01 completeness (AC-01..AC-31, AC-33..AC-59)

Every mandatory AC is referenced by at least one test, except AC-30 (review) and AC-31 (CI).

| AC | Level required | State |
|---|---|---|
| AC-15 | offline | **Not met for refused/unavailable causes at CLI level (QA-V24).** Met after the fix |
| AC-29 | offline + child process | Offline part met (slices 3–5, including both forced panics). The macOS child-process part (`/usr/bin/security` inside go-keyring) is source-verified only (ADR-0004, plan §7); a runtime check needs macOS CI. **Limitation** |
| AC-30 | review | Done in section 7. Pass, with the QA-V25 wording notes |
| AC-31 | CI | Windows validated in slice 2 (keychain adapter unchanged since). macOS/Linux "not validated" until CI exists (D-025). **Limitation**, as the spec allows |
| AC-32a | live | Done (`live-ac-32a-uc-01.md`). Excluded from this question |
| AC-32b | live | Moved to #14. Excluded |
| All others | offline / fake caller | Met at their specified level |

**Answer:** DEV's statement is correct, with one addition: AC-15 has to be fixed. After QA-V24 is fixed and re-validated, #9 can be considered complete at the levels D-040 defines. Three limitations stay documented: AC-31 on macOS/Linux, the macOS child-process part of AC-29, and the cross-Issue re-verifications in #10, #13 and #14 (including AC-32b).

Two documentation items remain:

- **Spec §8:** user docs should say that RepOps assumes a single process (two processes refreshing at once can invalidate each other's pair). The README does not say so yet (QA-V26).
- **README:** the refresh paragraph says RepOps "asks you to connect again" when the renewed pair cannot be saved. That is true only after the QA-V24 fix.

## Mutation testing (scratch copy, 53 valid mutants)

Mutants ran against `./internal/core/auth/` and `./internal/cli/` tests.

- **Killed (47):**
  - Guard: G01–G06, G08–G14, G16–G18
  - Permission and upgrade: P01–P13
  - Connect: C01, C02, C03b, C04–C06
  - CLI: L01–L06b, L08, L10, L11, L12b, L13, L14

Survived (6):

| Mutant | Assessment |
|---|---|
| G07: no `ErrInterrupted` after a refreshed pair was saved under an interrupt | Equivalent in practice: the next `GET /user` sees the cancelled context and maps to `ErrInterrupted` (fake and real HTTP client both honor ctx) |
| P14: upgrade stores no expiry | Test gap: no test asserts the upgraded entry's expiry. My probe shows the code is correct (receive time + 8 h) |
| P15: upgrade stores no refresh token | Test gap. My probe shows the code is correct |
| C07: `renewed` dropped when the refresh path returns an error (interrupt after the save) | Test gap. My probe shows the correct "renewed" message |
| L07: the connected login is not sanitized in the upgrade prompt | Test gap. My probe shows the code sanitizes it |
| L09: the login is not sanitized in "Delete permission granted for …" | Test gap. My probe shows the code sanitizes it |

Earlier slice-4 survivors (QA-V21):

- **C12b:** now covered by `TestStoredRejectionAfterInterrupt`.
- **A05:** now covered by the `\xff` and U+FFFD URL fixtures in `classify_test.go`.

## Findings

| ID | Severity | Area | Finding | Recommendation |
|---|---|---|---|---|
| QA-V24 | **Blocking** | Guard message (AC-15, D-034(4)) | In `guardFailure` (`internal/cli/access.go`), the `*ports.UnavailableError` and `ports.ErrAccessRefused` cases come before the `*auth.RefreshSaveError` case. `RefreshSaveError` unwraps to its cause, so when the refreshed pair cannot be saved because the keychain refused access or is unavailable, the guard prints `the system keychain refused access (locked or denied). Unlock it and run the command again.` (or the "no system keychain" message). It does not say that the renewed credential could not be saved, that the stored credential no longer works, or that the user must connect again. Exit 1, no repository request and no secret, so it is safe; the next run gets "rejected; connect again". `loginFailure` already has the right order. The CLI test covers only a generic write error. Reproduce: fake caller with `expiringEntry("L", time.Minute)`, `store.SaveErr = ports.ErrAccessRefused`, one refresh reply | Move the `refreshSave` case above the unavailable and refused cases in `guardFailure`. Add CLI cases for `ErrAccessRefused` and `UnavailableError` to `TestGuardFailures/refresh_saved_fails` |
| QA-V25 | Low | Wording (AC-30) | Section 7 notes (i) and (ii); optionally (iii) | (ii): give the missing-`repo` case its own message. (i) and (iii): PO wording call |
| QA-V26 | Low | Docs (spec §8) | The README does not state the single-process assumption | Add one sentence to the README |
| QA-V27 | Low | Tests | Survivors P14, P15, C07, L07, L09 | Optional: assert the refresh token and expiry of the upgraded entry; a login interrupted after the refresh save; a connected login with control characters in the upgrade |
| QA-V28 | Process (PO) | Spec | DEV points (a), (b) and (c) are behavior the spec does not define | PO amendment (§4.2 row, §6 intent, §4.6 rows) with owner approval; QA supports all three as implemented |

Earlier findings:

| ID | Status |
|---|---|
| QA-V09 | **Closed** (logout wording; spec §6 wording pass) |
| QA-V20 | **Closed** (sections 3 and 7) |
| QA-V21 | **Closed** (C12b and A05 covered) |
| QA-V22 | **Closed** (section 3); no release was cut between the slices |

## Limitations

- No `-race` run, because cgo is disabled.
- No live GitHub requests. AC-32b belongs to #14.
- The keychain integration test was not re-run: the adapter is unchanged since slice 2, and I did not create entries on the real keychain.
- Linux/macOS: vet and cross-build only, because there is no CI (AC-31). The macOS child-process part of AC-29 is source-verified only.
- The interrupt exit code of the guard is not asserted, which follows spec §12 (handed to UC-02/UC-03).

## Re-validation (2026-12-06)

> **Under test:** the same branch, still uncommitted, after DEV's fixes for QA-V24..QA-V27. The scratch copy was rebuilt from the current working tree. No GitHub request was made. No real `repops` keychain entry was touched: `cmdkey /list` shows no `repops` target.

### Updated verdict

**Approved (slice 5).** QA-V24 is fixed and verified. QA-V25 (i)/(ii), QA-V26 and QA-V27 are closed. There are no regressions. QA-V28 (spec amendment for DEV points a/b/c) is still open, waiting for the owner; the behavior is unchanged.

### Checks

```
$ go build ./... ; go vet ./... ; go vet -tags keychain ./...          -> ok
$ GOOS=linux / GOOS=darwin: go vet ./... and go build ./...            -> ok
$ gofmt -l .                                                           -> (no output)
$ go mod verify                                                        -> all modules verified
$ git diff main -- go.mod go.sum | wc -l                               -> 0
$ go test -count=1 ./...                                               -> all 7 packages ok
$ go test -count=10 ./internal/core/auth/ ./internal/cli/              -> ok / ok
$ go test -cover                                                       -> core/auth 87.1%, cli 98.0%
```

### QA-V24: closed

`guardFailure` now handles `*auth.RefreshSaveError` before the unreadable, unavailable and refused cases. DEV added two CLI cases to `TestGuardFailures`: "refresh save refused" and "refresh save unavailable".

My probe used the fake caller with an entry expiring in 1 minute and one refresh reply. For each cause, it sent no `GET /user` and no repository request, and exited with 1. The stderr output:

```
SaveErr = ports.ErrAccessRefused:
repops fake-list: GitHub renewed the stored credential, but the renewed credential could not be saved: the system keychain refused access (locked or denied). The stored credential no longer works.
repops fake-list: Run "repops login" to connect again.

SaveErr = &ports.UnavailableError{Component: "Linux Secret Service"}:
repops fake-list: GitHub renewed the stored credential, but the renewed credential could not be saved: no system keychain is available (Linux Secret Service). The stored credential no longer works.
repops fake-list: Run "repops login" to connect again.
```

AC-15 is now met for every write-failure cause. The README's refresh paragraph is now accurate. A new mutant L15 restores the old case order, and the tests kill it.

### QA-V25, QA-V26, QA-V27

| ID | Status | Evidence |
|---|---|---|
| QA-V25 (i) | **Closed** | `AccountMismatchError.OtherGrantedDelete` records whether GitHub reported `delete_repo` for `M`. Probe with `M` granted `repo` only: "Account M has now authorized RepOps on GitHub. To revoke that, …". With `delete_repo` the message still says "…with permission to delete repositories". Tests: `TestUpgradeWordingMatchesGrantedScopes` and core "other account without delete_repo". Mutants P17 and P18 (flag forced true or false) are killed |
| QA-V25 (ii) | **Closed** | A missing `repo` now returns `ErrInsufficientPermission`. Probe output: `insufficient permission: GitHub did not grant the "repo" permission. The deletion was not started and your stored credential was not changed.`. Mutants P06r, P07r and P19 are killed |
| QA-V25 (iii) | **Accepted as not done** | DEV's reason holds: when the poll or validation fails, RepOps cannot observe whether the user granted access on GitHub. The spec does not require the hint. No action |
| QA-V26 | **Closed** | README "Known limitation" paragraph: a single process is assumed; two processes renewing at once can invalidate each other's tokens, leading to "rejected" and `repops login`. It also states that issued tokens stay valid until they expire or the app is revoked. Matches spec §8 |
| QA-V27 | **Closed** | P14 and P15: `TestUpgradeGranted` (core) asserts the refresh token and expiry of the upgraded entry. C07: `TestLoginInterruptAfterRefreshSave`. L07 and L09: `TestUpgradeSanitizesTheConnectedLogin`. All five former survivors are killed |

### Mutation re-run (scratch copy)

- I re-ran the full earlier set plus 8 new mutants.
- Results: 57 valid mutants, 56 killed.
- **Not applicable (2):** P06 and P07 no longer match, because the code was restructured. P06r and P07r replace them, and both are killed.
- **Survivor (1):** G07 only. It is equivalent, as assessed earlier: the next `GET /user` sees the cancelled context.
- All earlier probes still pass: upgraded pair complete, login interrupt after the refresh save, sanitized connected login, expired token with a refresh network failure, panic during the `login` refresh with no secret, and interrupt plus mismatch.

### Is #9 complete?

**Yes, at capability level (D-040), with these limitations documented:**

1. **AC-31 on macOS/Linux:** not validated until CI exists. Validated on Windows (D-025).
2. **AC-29, macOS child process:** source-verified only. The runtime check needs macOS CI.
3. **End-to-end re-verification of FR-03, FR-32 and FR-33:** this belongs to #10, #13 and #14. AC-32b (the live upgrade) is in #14.

Every other mandatory AC (AC-01..AC-30, AC-33..AC-59) is met at its specified level. AC-32a was done live earlier. AC-30 was reviewed in section 7, and its wording notes are now closed.

**Open process item:** QA-V28. The PO should amend the spec for DEV points (a), (b) and (c), with the owner's approval. QA supports the implemented behavior, so this does not block the slice.

### Re-validation limitations

The limitations listed earlier still apply: no `-race`, no live GitHub, keychain integration not re-run (adapter unchanged), and Linux/macOS checked only with vet and cross-build.

## Re-check (D-045), 2026-12-07

> **Under test:** uncommitted changes on top of `5e11127` on branch `feat/9-slice5-guard-refresh-upgrade`: `internal/core/auth/connect.go`, `internal/cli/{login,access}.go` and their tests, `permission_test.go` labels, D-045 in `docs/decisions.md`, and spec AC-60..AC-63. The scratch copy was rebuilt from the working tree. No GitHub request was made, and no real `repops` keychain entry was touched (`cmdkey /list`: no `repops` target).

### Verdict

**Approved.** AC-60..AC-63 and D-045 are met, including the owner's wording intent. There are no regressions and no new findings. QA-V28 is closed by D-045.

### Checks

```
$ go build ./... ; go vet ./... ; go vet -tags keychain ./...          -> ok
$ GOOS=linux / GOOS=darwin: go vet ./... and go build ./...            -> ok
$ gofmt -l .                                                           -> (no output)
$ go mod verify ; git diff main -- go.mod go.sum | wc -l               -> all modules verified ; 0
$ go test -count=1 ./...                                               -> all 7 packages ok
$ go test -count=10 ./internal/core/auth/ ./internal/cli/              -> ok / ok
```

### AC-60..AC-63 against D-045

| AC / D-045 item | Evidence (tests + my probe outputs) | Result |
|---|---|---|
| **AC-60**, D-045 (a): `login`, refresh rotated the pair but the write failed | Tested in `TestLoginRefreshesAStoredEntry/renewed_pair_not_saved`: "…could not be saved: the system keychain refused access…", "The previously stored credential is no longer valid.", `Run "repops login" to authenticate again.`, no device-code request, exit 1, sentinel checks through `execLogin`. Guard probe (generic write error) uses the same phrase: "GitHub renewed the stored credential, but the renewed credential could not be saved: the system keychain reported an error. The previously stored credential is no longer valid." + `Run "repops login" to connect again.`. Mutants D09 (old "try again" line) and D10 (old guard phrase) are killed | Pass |
| **AC-61**, D-045 (b), 401 branch | `TestConnectRenewedThenRejectedReconnects` and `TestLoginValidationFailsAfterRenewal/401`. Probe stdout: "RepOps renewed and saved the stored credential for L, but GitHub then rejected it. Connecting again." → permission notice → code → "Connected to GitHub as L.", exit 0, one entry with the new credential. Mutants D01, D02, D04b and D12 (renewed reason dropped, wrong message, no reconnect) are killed. D03 is also killed: it reports "renewed" when no renewal happened | Pass |
| **AC-61**, could not be confirmed (network, 5xx, malformed body) | `TestLoginValidationFailsAfterRenewal` (3 cases: no device-code request, renewed pair stored, "not changed" absent). Probe (503): "RepOps renewed and saved the stored credential, but the later validation failed: GitHub server error during the credential validation (HTTP 503); its validity could not be confirmed." + "Your stored credential was renewed and is otherwise unchanged." + `Run "repops login" to try again.`, exit 1. Mutants D05, D06 (unexpected errors excluded), D07 (applied without a renewal), D08 ("not changed") and D11 (rewords "could not be confirmed" as "rejected") are killed | Pass |
| AC-61 boundary: rate limit / non-rate-limit 403 after a renewal | Kept under D-043, as the spec row lists only network, 5xx and unexpected responses. Probe: "GitHub rate limit reached during the credential validation; resets at … Your stored credential was renewed and is otherwise unchanged." and "access restricted by GitHub: SSO. Your stored credential was renewed and is otherwise unchanged." Both say the renewal happened and name the validation step; neither says "not changed" or "rejected" | Pass (consistent with the spec) |
| No renewal, validation 503 (regression) | Probe: "GitHub server error during the credential validation (HTTP 503). Your stored credential was not changed." That is correct, because nothing was written | Pass |
| **AC-62**, D-045 (c): new token with `delete_repo` but without `repo` | CLI `TestUpgradeFailures/repo_not_granted` and core `TestUpgradeRefused/repo_not_granted`: "insufficient permission: GitHub did not grant the "repo" permission. The deletion was not started…", exit 1, previous entry kept, no repository request (verified in the re-validation; mutants P06r and P19 killed) | Pass |
| **AC-63**, D-045 (c): 401 on the new token | `TestUpgradeFailures/new_token_rejected`: "GitHub rejected the new credential. The deletion was not started…", exit 1 (not 4), previous entry kept. Mutant L13 (exit 4) was killed earlier | Pass |
| D-045 (c): human confirmation before deletion kept | Spec §4.6 note. It belongs to UC-05 (#14); the capability only reports "granted". Nothing to test in UC-01 | N/A here (#14) |

### "Rejected" vs "could not be confirmed"

I reviewed every message in `login.go` and `access.go`, plus the port texts:

- **"Rejected" messages** (`msgStoredRejected`, `msgRenewedRejected`, `msgGuardRejected`, the upgrade's "rejected the new credential", `ports.ErrRejected`) are printed only for `ports.ErrRejected`, which means a 401 or a rejected refresh.
- **"Could not be confirmed"** (`msgRenewedUnconfirmed`) is printed only for `*ports.NetworkError` and `*ports.UnexpectedError` after a stored renewal.
- In the guard, a network or 5xx error on `GET /user` after a refresh prints the network or server error, not "rejected".

No message conflates the two. Mutant D11 confirms that the tests would catch a conflation.

### Mutations (D-045 branches, scratch copy)

12 valid mutants, 12 killed: D01–D03, D04b, D05–D12. D04 did not apply (regex) and was replaced by D04b.

### #9 status

UC-01 remains **complete at capability level (D-040)**, with the documented limitations:

- AC-31 on macOS/Linux (CI);
- the macOS child-process part of AC-29;
- end-to-end re-verification in #10, #13 and #14, including AC-32b.

The added mandatory ACs AC-60..AC-63 are met at their specified level (offline / fake caller).

### Limitations

Unchanged: no `-race` (cgo disabled), no live GitHub, keychain integration not re-run (adapter unchanged), and Linux/macOS checked with vet and cross-build only.
