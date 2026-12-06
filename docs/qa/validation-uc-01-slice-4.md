# QA Validation: UC-01 Slice 4 (`repops login`, connect)

> **Status:** QA validation, 2026-12-06. Issue [#9](https://github.com/LorenaMuralha23/repops/issues/9).
> **Under test:** uncommitted working tree on branch `feat/9-slice4-login` (base `6d1ec37`). New: `internal/core/auth/connect.go`, `internal/cli/login.go` and their tests. Modified: `internal/cli/{cli,commands}.go`, `internal/adapters/github/oauth.go` (QA-V13), `internal/core/ports/github.go` (doc), `internal/testfakes/{gateway,store}.go`, `cmd/repops/main.go`, README, and adapter/CLI/fake tests. The approved doc changes D-043 and spec AC-51..AC-57 are on the same branch.
> **Against:** [UC-01 spec](../specs/uc-01-connect-github-account.md) §4.1–4.3, §5, §6, and AC-01..AC-11, AC-29, AC-33, AC-34, AC-37, AC-39, AC-40..AC-44, AC-47, AC-48, AC-51, AC-53, AC-55, AC-57; [plan](../architecture/plans/uc-01-implementation-plan.md) slice 4; [D-039, D-041, D-042, D-043](../decisions.md); open findings from [slice 1](validation-uc-01-slice-1.md) (QA-V06) and [slice 3](validation-uc-01-slice-3.md) (QA-V13, V14, V16, V19).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`.
> - `repops login` was **not** run against GitHub. AC-32a needs owner approval.
> - No real `repops` keychain entry was created or deleted. `cmdkey /list` shows no `repops` target.
> - Probes and mutations ran on a scratch copy, which was verified identical to the repo afterwards (`diff -r`).
> - My `GOOS=linux go build ./cmd/repops` left a git-ignored `repops` binary in the repo root. I removed it.

## Verdict

**Approved (slice 4).** There are no blocking findings.

- Every check passes, and no dependency was added.
- **Polling:** matches ADR-0003 item 5 and AC-05, AC-03 and AC-33, with exact fake-clock timing under `synctest`.
- **Order:** the permission notice comes before the code (AC-01). Every GitHub string is shown only as `SafeText`. The strict verification-URL check rejects all 22 lookalike/control variants I tried.
- **Stored-entry paths:** all follow §4.2, including D-043 (rate limit, non-rate-limit 403) and A-1/A-3.
- **Secrets:** no sentinel appears in stdout, stderr, error values or panic output.
- **Mutations:** 46 of 50 are killed. Of the 4 survivors, 2 are equivalent, 1 is near-equivalent and 1 is a minor test gap.
- **Earlier findings:** QA-V06, QA-V13, QA-V14, QA-V16 and QA-V19 are closed. Both slice-3 survivors (M04b, M48) are now killed.
- **Refresh at connect:** deferring the near-expiry refresh to slice 5 is acceptable, with conditions (section 6).
- **AC-32a:** the live procedure is acceptable with the corrections in section 8.

## Evidence

### 1. Build, checks, tests

```
$ go build ./...                         -> ok
$ go vet ./... ; go vet -tags keychain ./...   -> ok / ok
$ GOOS=linux go vet ./... ; GOOS=darwin go vet ./...   -> ok / ok
$ GOOS=linux go build ./cmd/repops       -> ok
$ gofmt -l .                             -> (no output)
$ go mod verify                          -> all modules verified
$ git diff --stat main -- go.mod go.sum  -> (no output: unchanged)
$ go list -deps ./... (third party)      -> danieljoos/wincred, zalando/go-keyring, x/sys/windows (same as slice 2/3)
$ go test -count=1 ./...                 -> all 7 packages ok (cmd/repops has no tests)
$ go test -count=10 ./internal/core/auth/ ./internal/cli/ ./internal/adapters/github/ ./internal/testfakes/   -> all ok
$ go test -cover -> core/auth 81.4% (uncovered: String() helpers, unreachable unknown-poll-status branch), cli 97.9%, adapters/github 96.5%
$ go test -race  -> not run (cgo disabled; limitation)
```

Binary checks (offline only):

```
$ repops help login     -> exit 0 (mentions the repo scope, full access, Ctrl+C, "repops logout" to switch, keychain only)
$ repops login extra    -> exit 2, usage
$ repops login --force  -> exit 2, usage
$ cmdkey /list | grep -i repops   -> no match
```

### 2. Polling policy (`waitForToken`)

| Requirement | Evidence | Result |
|---|---|---|
| No poll before the initial `interval` | `TestPollingRespectsIntervalAndSlowDown`: first poll at exactly 5 s. Mutation C03 (`wait := 0`) is killed | Pass |
| `slow_down`: +5 s cumulative; GitHub's `interval` when larger | Polls at 5, 10, 20, 35, 50, 90 s for the sequence pending → slow_down → slow_down(4 s) → pending → slow_down(40 s) → granted. C04 (not cumulative), C05 (ignores GitHub's interval) and C05b (no +5 s) are all killed | Pass |
| Deadline: no poll at or after `expires_in`, then "expired" | `TestCodeExpiresLocally`: 3 polls (5/10/15 s) for a 17 s lifetime, ending at exactly 17 s. `TestNoPollExactlyAtTheDeadline`: no poll at 15 s for a 15 s lifetime. My probe with `expires_in` 3 s < interval 5 s: 0 polls, "code expired" after 3 s. C06 and C06b are killed | Pass |
| Interrupt ends the wait at once; no request after it | `TestInterruptWhileWaiting` returns at exactly 12 s with 2 polls. My probe after a `slow_down` to 60 s returns at 7 s, the moment of interrupt. In-flight interrupts (device code, poll, `GET /user`) are all `ErrInterrupted` with no later request. C07, C19 and C19b are killed | Pass |
| Interrupt → exit 1, nothing saved (D-039) | CLI: "repops login: Interrupted. Nothing was saved.", exit 1, store empty | Pass |
| Failed poll is not re-sent (S-7, D-033) | `TestPollOutcomesEndTheFlow`: denied, expired, network, rate limit and unexpected each end after one poll. C08 (retry on error) is killed | Pass |

### 3. Order, rendering and the verification URL

- **AC-01 order** (`TestLoginFirstConnect` and my output capture): permission text (full access, list and visibility, deletion asked separately), then URL and code, then "Only enter codes that you started yourself in RepOps.", then the waiting line, then "Connected to GitHub as octo-user." There is no prompt, the only scope is `repo`, and the store holds one entry. C01 (notice after the device-code request), C02 (extra scope), L12 and L13 are killed.
- **Sanitized rendering:** login, previous login, stored login and user code are all rendered via `text.Sanitize`. `TestLoginSanitizesGitHubText` and `assertNoRawControl` run on every CLI test. L01–L03 are killed. A GitHub 403 message with ESC shows as `access restricted by GitHub: SSO\x1b[2J`.
- **Strict URL (QA-V13)**, probed through the adapter:

| Accepted (host stays github.com) | Rejected, without quoting the URL |
|---|---|
| `https://github.com/login/device`; `…/device?x=1`; `…/device#frag`; `https://github.com//evil.example/`; `https://github.com/@evil.example`; `https://github.com/%2e%2e/evil`; `…/devicе` (Cyrillic e) | `github.com.evil`, `github.com.evil.example`; `github.com@evil`, `github.com:443@evil`, `github.com\@evil`, `github.com%2F@evil`; upper/mixed case; leading space, TAB or U+202E; trailing space, NBSP, U+3000; embedded `\n` + second URL; ESC/CR sequence; ZWSP; backslash in path; `%zz`; `:443`; `http://`; no trailing slash; `api.github.com`; invalid UTF-8 (`\xff` → U+FFFD); `javascript:` |

### 4. Stored entry (§4.2), keychain, D-043

| Case | Output / behavior | Requests | Store | Exit |
|---|---|---|---|---|
| Usable for `L` (AC-10, AC-47) | "Already connected to GitHub as L. To connect a different account, run "repops logout" first." | 1 `GET /user` with the stored token | unchanged | 0 |
| Renamed `L`→`L2` (AC-39) | "Already connected … as L2." | 1 | one entry, login `L2`, same token | 0 |
| Renamed, re-key fails (AC-55, A-1) | same message | 1 | unchanged (login `L`) | 0 |
| 401 (AC-11) / other account (AC-37) | "GitHub rejected the stored credential for L. Connecting again." then a full flow; "Now connected to GitHub as M (was L)." | `GET /user`, device code, poll, `GET /user` | one entry, new credential | 0 |
| Lacks `repo` (AC-48) | "…lacks the required "repo" permission. Connecting again." | as above | replaced | 0 |
| Unreadable (AC-41) | "The stored credential is unreadable. Connecting again." | device flow only | replaced | 0 |
| Reconnect after 401, then user denies | "authorization was denied on GitHub. Nothing was saved." | 3 | old entry kept (only a success replaces it) | 1 |
| Network / rate limit / 403 / 5xx on stored validation (AC-42, AC-51, AC-53) | e.g. "access restricted by GitHub: SSO\x1b[2J. Your stored credential was not changed." No S-7 hint | 1, no device-code request | unchanged | 1 |
| Keychain unavailable / refused on read (AC-06, AC-40) | Names the component, plus "never stores credentials in files" / "refused access (locked or denied)" | 0 | — | 1 |
| Write refused / failed / raw error (AC-07, AC-40) | "the credential could not be saved: … Nothing was stored." Raw store text is never shown | 3 | empty | 1 |
| Rate limit at device code / poll / validation (AC-51) | "GitHub rate limit reached during the authorization check; resets at 2027-01-15T08:00:00Z. Nothing was saved." The hint is added for poll/validation only. No time is shown when the fake gives none. Secondary: "retry after 1m0s" | nothing after the limited one | empty | 1 |
| 403 not a rate limit on the new token (AC-53) | "access restricted by GitHub: <sanitized message>. Nothing was saved." | 3 | empty | 1 |
| Interrupt inside `Save` (AC-57, A-3) | "Connected to GitHub as L." | 3 | complete new credential | 0 |
| Interrupt after token, before `Save` (AC-34) | "Interrupted. Nothing was saved." | 3 | empty, `Save` never called | 1 |

Mutations killed here: C09–C18 and C20–C23 (scope checks, reconnect reasons, re-key, 403 mapping, outcome, unreadable, keychain error, stored expiry/refresh, UI reason), plus L07–L11 and L14–L16 (hints, outcome text, exit code, raw errors, component name, restricted detail, "already" message).

### 5. Secrets (AC-29)

- `execLogin` runs on every CLI test. It asserts that no `SENTINEL` (raw or base64) appears in stdout and stderr, for both the new pair and the device code, and for the stored pair. The stored entry holds sentinels in all stored-entry cases.
- `TestLoginPanicShowsNoSecret`: a panic whose value contains the access token prints only the fixed crash line and exits 1.
- `TestConnectErrorTextCarriesNoSecret` checks the error values with `%v`, `%+v` and `%#v`.
- My 8 extra CLI scenarios also passed the sentinel and raw-control assertions.
- No code path writes files, so the "no file" clause of AC-06/AC-29 is structural.
- Logout never calls the gateway (`TestLogoutNeverUsesTheNetwork`, AC-28/S-13).
- Proxy probe, without network: with `HTTPS_PROXY=http://127.0.0.1:1` and `NO_PROXY=api.github.com`, the client sends `github.com` through the proxy and `api.github.com` direct. `InsecureSkipVerify` is false. This matches D-043 and the README.

### 6. DEV boundary call: near-expiry refresh at connect deferred to slice 5

**Acceptable for this slice, with conditions.**

- An expired stored token gets a 401 and goes down the S-3 path: "GitHub rejected the stored credential … Connecting again", then a new device flow. This is safe: nothing is lost, no secret is shown, and exactly one entry remains.
- The message is literally true (GitHub does reject the token). The cost is an unnecessary re-authorization while the refresh token is still valid.
- A token close to expiry but not yet expired is reported as "already connected". That is correct, because the guard will refresh it before use.
- The README states the interim behavior.

Conditions:

1. Slice 5 adds the refresh inside `validateStored`, so connect and the guard share it.
2. Slice 5 adds connect-level tests for three cases: near-expiry → refresh → "already connected" with one write; refresh rejected → reconnect message; refresh 5xx/malformed/3xx/rate limit → continue (AC-56).
3. No release or tag is cut between the slice-4 and slice-5 merges.

### 7. Earlier findings

| ID | Status | Evidence |
|---|---|---|
| QA-V06 (blocking waits honor ctx) | **Closed**, with a residual | Wait and in-flight interrupts are tested with exact timing. Keychain calls are not context-aware by design (A-3/AC-57, tested). A real-console Ctrl+C is still the manual step of AC-32a |
| QA-V13 (strict URL) | **Closed** | Section 3. A01 (host check) and A06 (userinfo check) survive as equivalents, because the prefix already fixes both. They are kept as defense in depth |
| QA-V14 (body limit streaming) | **Closed** | `TestEndlessBodyIsCutEarly`. Slice-3 mutation M04b is now killed |
| QA-V16 (allowlist via `Client`) | **Closed** | `TestClientRequestOutsideAllowlist`. M48 is now killed |
| QA-V19 (slice-4 carry-overs) | **Closed** | Login render, AC-05 under `synctest`, AC-08 hints and the rate limit in the poll loop are all tested |
| QA-V09 (logout wording) | Open, PO decision | Not in scope of this slice |

### 8. AC-32a procedure review

I did not see the DEV's procedure text; it went to the orchestrator, not the Issue or the repo. I reviewed the version in the plan (§7) against the spec's AC-32a, D-026 and QA-S22. It is safe in principle. Before running it, the procedure should include the following:

1. **Fixed binary:** build from the exact reviewed commit into a temp folder, record the commit hash and run that `repops.exe`. Do not use `go run`.
2. **Clean environment:**
   - `cmdkey /list | Select-String repops` must return nothing before starting.
   - `$env:HTTPS_PROXY`, `$env:HTTP_PROXY` and `$env:NO_PROXY` must be empty (no interception during the live run).
3. **Machine account first (D-026):**
   - Use a separate browser profile or private window, signed in as the machine account `yeahOkLu23`.
   - Verify the login (avatar menu or https://github.com/settings/profile) **before** opening the device page.
   - Type the URL by hand; RepOps opens no browser.
   - On the device page, confirm the app is "RepOps" by the owner's account, that the requested scope is `repo` only, and that the code matches the terminal. If anything differs, abort and do not authorize.
4. **Manual Ctrl+C check (QA-V06), before the real authorization:**
   - Run `repops login`, wait for the code, and press Ctrl+C **without** entering the code.
   - Expect "Interrupted. Nothing was saved.", `$LASTEXITCODE` = 1, the prompt back immediately, and no `repops` target in `cmdkey`.
   - The abandoned code simply expires.
5. **Live connect:**
   - Run `repops login`, authorize, and expect "Connected to GitHub as yeahOkLu23." with exit 0.
   - **If any other login is shown, stop.** Run `repops logout`, revoke the app on that account, and report.
   - Then `cmdkey /list | Select-String repops` must show exactly one target, `repops:github.com`.
   - Never use a tool that prints the credential blob.
6. **Optional AC-10 live:** a second `repops login` must say "Already connected…", exit 0, and must not show a new code.
7. **Logout:** `repops logout` exits 0 and prints the revoke notice. `cmdkey` then shows no `repops` target.
8. **Leak grep:**
   - Capture each run's stdout and stderr to a file in a temp folder (`2>&1 | Tee-Object`).
   - Run `Select-String -Pattern 'gh[opsur]_|github_pat_|Bearer'`; it must find nothing.
   - Then delete the files. Do not use `Start-Transcript` in a synced folder.
9. **Revocation (mandatory, not optional):**
   - On the machine account, open https://github.com/settings/applications → Authorized OAuth Apps → RepOps → Revoke, and confirm it disappears.
   - The issued tokens otherwise stay valid for about 8 hours (access) and about 6 months (refresh) after logout.
   - While on that page, note that the granted scope is `repo` only.
10. **Evidence:** commit hash; outputs with nothing secret; exit codes; `cmdkey` before, during and after; the revocation done. Post it on #9.

## Mutation testing (scratch copy, 50 valid mutants)

- **Killed (46):** C01–C12, C13–C23 (with C05b, C06b, C19b), L01–L16, A02–A04, A07.
- **Re-run of slice-3 survivors:** M04b and M48 are killed.

Survived (4):

| Mutant | Assessment |
|---|---|
| A01 host check `true` | Equivalent: the `https://github.com/` prefix already fixes the host |
| A06 userinfo check removed | Equivalent: the prefix makes userinfo impossible |
| C12b `&& ctx.Err() == nil` removed for a stored 401 | Near-equivalent. A stored-validation 401 arriving after an interrupt would print "rejected… Connecting again" and the permission notice before ending as "Interrupted" (the device-code request sees the cancelled context). Nothing is sent or stored. Not tested (QA-V21) |
| A05 `RuneError` check removed | Test gap: JSON decoding turns invalid bytes into U+FFFD, and no test sends them. My probe shows the check works (QA-V21) |

## Findings

None are blocking.

| ID | Area | Finding | Recommendation |
|---|---|---|---|
| QA-V20 | Message wording (PO) | (a) An interrupt during stored-entry validation says "Interrupted. Nothing was saved." The entry is kept, but the message does not say "Your stored credential was not changed" as the other stored-validation failures do. (b) A rate limit or network failure on a poll prints "Nothing was saved." and then the hint "…no credential was saved", which repeats itself. Both are true; this is cosmetic. | PO wording pass during the slice-5 message-catalogue review (AC-30). |
| QA-V21 | Tests | Two survivors: C12b (stored 401 arriving after an interrupt) and A05 (U+FFFD in the verification URL). | Optional: add a fake case (`OnCall` cancels and returns `ErrRejected`) and a URL fixture with `\xff`. |
| QA-V22 | Slice-5 conditions | Refresh at connect (section 6). | Track in slice 5: refresh in `validateStored`, connect-level tests, no release between the merges. |
| QA-V23 | AC-32a | The procedure needs the additions in section 8: pre-checks, proxy variables empty, consent-page check, Ctrl+C step before authorizing, wrong-login stop rule, leak grep, mandatory revocation. | DEV/orchestrator update the procedure; the owner approves before the run. |

## Limitations

- No `-race` (cgo disabled).
- No live GitHub requests. AC-32a is pending owner approval. The real-console Ctrl+C is not tested here.
- Linux/macOS: vet and cross-build only (no CI).
- The DEV's own AC-32a text was not available to me. I reviewed the plan's version plus the spec.
