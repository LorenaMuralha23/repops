# QA Validation: UC-01 Slice 3 (GitHub Auth Adapter)

> **Status:** QA validation, 2026-12-06. Issue [#9](https://github.com/LorenaMuralha23/repops/issues/9).
> **Under test:** uncommitted working tree on branch `feat/9-slice3-github-auth-adapter` (base `cf714b7`): `internal/core/text/safetext.go`, `internal/core/ports/github.go`, `internal/adapters/github/{client,classify,oauth,user}.go`, `internal/testfakes/{gateway,gateway_contract}.go`, their tests, and `internal/cli/logout_test.go` (QA-V08).
> **Against:** [UC-01 plan](../architecture/plans/uc-01-implementation-plan.md) slice 3, P-5 table, A-1..A-4; [spec](../specs/uc-01-connect-github-account.md) AC-05, AC-08, AC-09/S-17, AC-29/S-16, AC-44; [ADR-0003](../architecture/adr/0003-github-authentication.md), [ADR-0005](../architecture/adr/0005-github-api-access.md) items 3–7 and 4a, [ADR-0008](../architecture/adr/0008-exit-status-codes.md); [D-026, D-028, D-041, D-042](../decisions.md); [slice 2 findings](validation-uc-01-slice-2.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. All probes and mutations ran on a copy of the working tree in the session scratchpad; the repository working tree was not modified (verified with `diff -r` and `git status`). No request reached GitHub: every test uses local `httptest` servers.

## Verdict

**Approved (slice 3).** All checks pass. No dependency was added. The adapter reaches only the three allowlisted endpoints, never follows a redirect, bounds the time and the body size, sends the client ID and no secret, and never puts a secret in a URL, an error or a formatted value. Every GitHub string that is shown goes through `text.Sanitize`. The verification URL check rejects every lookalike I tried. Classification matches the P-5 table and GitHub's device-flow semantics. The contract suite runs the same 26 scenarios plus a cancelled-context case against the fake and against the HTTP adapter. QA-V08 is closed. 47 of the 54 valid mutations I applied are killed. Of the 7 survivors, 2 are equivalent, 3 are redundant encodings, and 2 are test gaps in defense-in-depth code (QA-V14, QA-V16). There are no blocking findings.

DEV's five departures are accepted (section 6). Assumption A-4 must be amended before slice 4, and the spec needs a rate-limit row (QA-V18). That work is for the PO and owner, not the adapter.

## Evidence

### 1. Build, checks, tests

```
$ go version                              -> go1.27.4 windows/amd64
$ go build ./...                          -> ok
$ go vet ./...                            -> ok
$ GOOS=linux  go vet ./...                -> ok
$ GOOS=darwin go vet ./...                -> ok
$ gofmt -l .                              -> (no output)
$ go mod verify                           -> all modules verified
$ git diff --stat main -- go.mod go.sum   -> (no output: unchanged)
$ go list -deps ./... (non-std)           -> only repops packages, zalando/go-keyring, danieljoos/wincred, x/sys/windows (as in slice 2)
$ go test -count=1 ./...
  ?   .../cmd/repops                [no test files]
  ok  .../internal/adapters/github  1.829s
  ok  .../internal/adapters/keychain 0.642s
  ok  .../internal/cli              0.465s
  ok  .../internal/core/auth        0.521s
  ok  .../internal/core/ports       0.580s
  ok  .../internal/core/text        0.526s
  ok  .../internal/testfakes        0.533s
$ go test -count=10 ./internal/adapters/github/ ./internal/testfakes/ ./internal/core/...   -> all ok (adapter 3.770s)
$ go test -cover ...  -> adapters/github 95.8%, core/text 100.0%, core/ports 92.7%, testfakes 79.4%
$ go test -race ...   -> not run: "-race requires cgo" (limitation)
```

### 2. Security review

| Property | Result | Evidence |
|---|---|---|
| Endpoint allowlist | Pass | `allowlistTransport` matches method, scheme, host and path exactly. It refuses any query, fragment, userinfo, opaque or escaped path. `TestAllowlistRefusesEverythingElse` covers 15 refused shapes and confirms that none reaches the base transport. Mutations M01 (query allowed), M02 (host ignored) and M28 (form also put in the query) are killed. |
| No redirects | Pass | `CheckRedirect` returns `http.ErrUseLastResponse`. Every 3xx (301/302/303/307/308) on every endpoint is `UnexpectedError` and sends exactly one request, so the body is not re-sent. The redirect is classified before the rate limit. M03, M03b and M36 are killed. |
| Timeouts | Pass | 30 s overall per request (ADR-0005 item 7), plus the cloned default transport's 10 s TLS handshake timeout. M05 and M42 are killed. |
| Body size limit | Pass (test gap QA-V14) | `io.LimitReader(maxBody+1)` with a 1 MiB limit: exactly 1,048,576 bytes is accepted and 1,048,577 is refused ("response body too large"). My endless-body probe gets "too large" after **4.8 ms**. With the `LimitReader` removed (M04b), the same probe reads ~1 GiB into memory over **4.2 s**. The existing tests do not detect M04b. |
| Client ID only | Pass | `ClientID = "Ov23liLmkeF9Tf2GyYpp"` (D-026). `assertForm` checks the exact form fields and that no `client_secret` is sent. |
| Secrets travel only in the body or the `Authorization` header | Pass | `TestRequestShapes` and `TestSecretsTravelOnlyInBodyOrHeader` cover this. `GetUser` sends `Bearer` only in the header, and the OAuth requests carry none. |
| Secrets never in errors or output | Pass | `TestSecretsNeverLeak` covers 5 calls × 8 hostile responses (echoed raw, base64 and query-escaped, `Authorization: Bearer …`, tokens next to an error, a malformed body, a 307 `Location` containing the secret) with `%v`/`%+v`/`%#v`. My extra probes also pass: a secret JSON-escaped as `SENTINEL…` is decoded before redaction (output `zzz: echo [REDACTED] end`); a secret straddling the 300-rune cut is redacted before truncation; an OSC-8 hyperlink in `error` with the device code in `error_description` gives `x\x1b]8;;https://evil/\x07click: [REDACTED]` in all five verbs. M08, M10, M11, M12, M45, M46 and M47 are killed. |
| Sanitization (C0/C1, bidi, line separators) | Pass | `Sanitize` escapes C0, DEL, C1 (incl. U+0085 NEL and U+009B CSI), every `Cf` rune (U+202E, U+2066, U+200E/F, U+061C, U+180E, U+2060–2064, U+206A–206F, U+00AD, U+FEFF, U+E0001) and `Zl`/`Zp`. It replaces invalid UTF-8 with U+FFFD. An exhaustive test runs U+0000–U+3000 plus tags. `SafeText` has an unexported field, so the type system forces `UserCode`, `VerificationURI` and `Detail` through `Sanitize`. Invisible non-control runes (U+034F, U+3164, U+115F, U+FE0F) pass through unchanged; they have no terminal effect, so this is acceptable under NFR-08. M13–M16 are killed. |
| Verification URL (S-17) | Pass (suggestion QA-V13) | 22 variants tested (table below). |

Verification URL probe (`RequestDeviceCode` with each `verification_uri`):

| Input | Result |
|---|---|
| `https://github.com/login/device` | accepted |
| `https://github.com.evil/login/device`, `https://github.com.evil.example/x` | rejected |
| `https://github.com@evil.example/`, `https://github.com:443@evil.example/`, `https://github.com\@evil.example/`, `https://github.com%2F@evil.example/` | rejected |
| `HTTPS://GITHUB.COM/login/device`, `https://GitHub.com/login/device` | rejected (fails closed; GitHub sends lowercase) |
| leading space, leading TAB, leading U+202E | rejected |
| `https://github.com:443/…`, `http://github.com/…`, `https://github.com` (no slash), `https://api.github.com/…`, `javascript:alert(1)//https://github.com/` | rejected |
| `https://github.com/login/device ` (trailing space) | accepted, shown as is |
| `https://github.com/login/device\nhttps://evil.example/` | accepted, shown on one line as `https://github.com/login/device\nhttps://evil.example/` (escaped) |
| `https://github.com/login/device\x1b[2K\rhttps://evil.example/` | accepted, shown escaped: `…device\x1b[2K\rhttps://evil.example/` |
| `https://github.com//evil.example/`, `https://github.com/\evil.example` | accepted (host is still github.com) |

Every rejection message reads "verification URL is not under https://github.com/" and never quotes the URL. S-17 and AC-09 are met as written. See QA-V13 for an optional hardening.

### 3. Classification vs P-5 and GitHub device-flow semantics

| Endpoint / response | Adapter result | P-5 | Test |
|---|---|---|---|
| Device code 200 complete, URL under prefix | `DeviceCode`, durations > 0 and ≤ 1 year | ok | contract |
| Device code: foreign URL, missing field, zero or absurd duration, malformed, wrong type, `error` (any code), 4xx, 5xx, 3xx | `UnexpectedError` | ok | classify + contract |
| Poll `authorization_pending` (200 or 400) | `PollPending` | ok | |
| Poll `slow_down` | `PollSlowDown` with GitHub's `interval` when it is sane, else 0. The caller adds 5 s (AC-05, slice 4) | ok | |
| Poll `access_denied` / `expired_token` | `ErrDenied` / `ErrExpired` | ok | contract |
| Poll `incorrect_device_code`, `device_flow_disabled`, `unsupported_grant_type`, `incorrect_client_credentials`, unknown, 200 without token, malformed, negative expiry, 3xx, 5xx (also with a pending body), 401 | `UnexpectedError` (5xx: `ServerError()`) | ok | |
| Poll body with both `error` and `access_token` | the `error` wins (token ignored; fails safe) | — | QA probe |
| Refresh 200 pair, or access-only | `TokenSet` | ok | |
| Refresh any `error`, 400, 401 | `ErrRejected` | ok | |
| Refresh 5xx (even with an error body), 3xx, malformed, 200 without token, 404 | `UnexpectedError`. The A-2 policy is the caller's | ok | |
| `GET /user` 200 with `login` and `X-OAuth-Scopes` | `User` with sorted, de-duplicated scopes (empty header gives non-nil empty scopes) | ok | |
| `GET /user` 401 | `ErrRejected` | ok | |
| `GET /user` 403 not a rate limit (SSO, "Resource not accessible"), 404, 204, 3xx, 5xx, malformed, no login, no scopes header | `UnexpectedError` (status kept) | ok | |
| Any endpoint: 429, or 403 with `x-ratelimit-remaining: 0` / `retry-after` / a secondary-limit or abuse message | `RateLimitError` (primary carries `ResetAt`; secondary carries `RetryAfter` when it is integer seconds) | departure 1 (accepted) | classify + contract |
| Transport failure / timeout | `NetworkError{Step, Timeout}`. A failed poll is not re-sent | ok | |
| Context cancelled before or during a request | `ctx.Err()` unwrapped, never `NetworkError`; nothing is sent when already cancelled | ok | |

Rate-limit edge probes: an HTTP-date `Retry-After` gives secondary with no `RetryAfter`. ` 0 ` (with spaces) is primary. A negative reset is primary with no `ResetAt`. 403 with `remaining: 1` and no other signal is `UnexpectedError`. 401 with `remaining: 0` is `ErrRejected`. 307 with `remaining: 0` is a redirect. 503 with `Retry-After` is a server error. All of these are as intended.

### 4. Contract suite (QA-A09)

`testfakes.GatewayContract` defines 26 scenarios plus a cancelled-context case. `TestFakeGatewayContract` runs it against `StageGateway`, and `TestAdapterGatewayContract` runs it against the HTTP adapter on wire-level stubs. The assertions are shared; the stub fails fast on any scenario it does not stage. The fake records calls and refuses unscripted ones (`ErrUnscripted`). Like the adapter, it neither records nor consumes a reply under a cancelled context. **Yes, the same scenarios run against both.** Detail checks are substrings, which is enough for slice 4/5 tests that script the fake. Some P-5 rows are covered only by adapter-level tests and not by the contract: refresh network/3xx/malformed, poll 5xx/unknown code, `GET /user` 3xx/malformed. This is acceptable for "a small contract suite". Adding refresh-network before slice 5 (A-2) would help.

### 5. QA-V08

`TestLogoutRawErrorShowsOnlyTheGenericReason` injects `errors.New("raw keychain failure " + sentinels)` into both `LoadErr` and `DeleteErr`. It asserts exit `1`, the generic reason, the manual-removal hint, and no raw text or sentinel. The slice-2 mutation C1 (print `err.Error()`), re-run here as M41, is now **killed**. **QA-V08 is closed.**

### 6. Mutation testing (scratch copy, 54 valid mutants)

Killed (47): M01 query allowed · M02 host ignored · M03 no `CheckRedirect` · M03b redirect followed · M04 size check off · M05 no timeout · M06 prefix without slash · M07 URL check off · M08 no redaction · M09d all base64 forms removed · M10 no token pattern · M11 body secrets ignored · M12 narrower token pattern · M13 `Cf` not escaped · M14 C1 not escaped · M15 `Zl`/`Zp` not escaped · M16 LF unescaped · M18 primary signal off · M19/M19b secondary message off · M20 rate limit off · M21 5xx not server error · M22 denied→expired · M23 unknown code→pending · M24 400/401 refresh not rejected · M25 missing scopes header accepted · M26 interrupt reported as network · M28 secrets in query · M29 no duration bound · M30 `/user` 401 not rejected · M31 `slow_down` unrecognized · M32 refresh error not rejected · M33 poll error codes ignored · M34 no truncation · M35 device-code `error` ignored · M36 redirect not classified · M37 `slow_down` interval dropped · M38 `retry-after` ignored on 403 · M39 primary/secondary swapped · M40 scopes hard-coded · M41 CLI raw error (QA-V08) · M42 timeout 300 s · M43 user code not required · M45/M46/M47 sent secret not redacted (refresh/user/poll) · M49 token expiry unchecked.

Survived (7):

| Mutant | Assessment |
|---|---|
| M04b `LimitReader` removed | Test gap: the size check still fires, but only after reading everything (QA-V14) |
| M09a/b/c one or two base64 variants removed | Redundant forms: for alphanumeric sentinels, Std/RawStd and URL/RawURL overlap. Removing all forms (M09d) is killed. Acceptable |
| M17 `ToValidUTF8` skipped | Equivalent: `range` over invalid UTF-8 already yields U+FFFD |
| M27 initial `ctx.Err()` check removed | Near-equivalent: `http.Client` does not send with an already-cancelled context (test still sees 0 requests). Defense in depth |
| M48 blocked request reported as `NetworkError` | Test gap: the allowlist refusal is tested at `RoundTrip` level only, not through `Client` (QA-V16). Reachable only by a programming error |

Invalid mutants (build failures from unused imports, or an empty-string `ReplaceAll`) were rewritten and re-run. They are not counted.

## Assessment of DEV departures

1. **Rate limit first on every endpoint; a non-rate-limit 403 on `/user` stays "unexpected".** Accepted. This follows ADR-0005 item 4 and BR-18 ("rate limit" is its own reason) and the PoC-4 observation. Keeping the rate limit typed in the port is strictly more information than A-4 asks for, and the CLI can still decide what to print. Because `UnexpectedError.Status == 403` is preserved, core can apply ADR-0005 item 4a later without changing the adapter.
2. **Refresh-failure policy (A-2) left to core.** Accepted. The adapter returns distinct types (`ErrRejected` vs `NetworkError`/`UnexpectedError`/`RateLimitError`), which is all core needs.
3. **Polling loop and `synctest` deferred to slice 4.** Accepted. This matches the plan (§4 P-5 note and slice 4 contents). AC-05/AC-03/AC-33 remain open for slice 4.
4. **Device-code validation (`expires_in`/`interval` > 0 and ≤ 1 year); 5xx on poll is a server error.** Accepted. This fails closed and matches the P-5 "Poll … 5xx → Unexpected" row and AC-44. A 5xx carrying `authorization_pending` is also a server error, which is the conservative choice.
5. **`User.Login` raw; the CLI sanitizes at render time.** Accepted with a condition: slice 4 must have an AC-09 test with a login fixture containing ESC/CR/LF/U+202E, rendered through `text.Sanitize`. Keeping it raw is right for storage and comparison (S-3, S-15). Optional hardening: GitHub logins are `[A-Za-z0-9-]{1,39}`, so `GetUser` could reject anything else as `UnexpectedError`.

## Opinion on assumptions A-1..A-4

- **A-1 (re-key failure in the guard → continue): agree, with a scope limit.** Under D-041 there is a single entry, so a failed rewrite leaves exactly one entry with a stale login field. Nothing leaks and the token is unchanged. It must apply **only** when the write carries no new token pair. If the same write also stores a rotated pair, the spec row "refresh rotated the pair but the write fails" (stop, exit `1`) takes precedence. The connect-time "already connected as `L2`" path needs the same rule stated explicitly (PO).
- **A-2 (refresh 5xx/malformed/3xx → like a network failure, continue with the current token): agree.** Also treat `RateLimitError` on refresh the same way, because the token is still valid and `GET /user` decides next. Never apply it to `ErrRejected`. Known consequence: a malformed or redirected 200 may hide a real rotation, which leaves a dead refresh token and a later "credential was rejected". Record this next to the spec §8 concurrency limitation.
- **A-3 (interrupt after `Save` started → the write completes, success reported): agree.** This is consistent with D-039 and the §4.4 interrupt row. It is testable with a fake store that cancels the context inside `Save`.
- **A-4 (`GET /user` 403 incl. rate limit → "unexpected", exit 1): disagree as written; amend before slice 4.** BR-18 gives the rate limit its own reason ("rate limit reached", with the reset time when GitHub sends it). ADR-0005 item 4a treats a non-rate-limit 403 on `GET /user` as a **global** refusal ("access restricted by GitHub"), because `/user` is not repository-specific. Proposed reconciliation, needing no adapter change:
  - (a) `RateLimitError` on any UC-01 request (device code, poll, refresh-then-validation, validation): "GitHub rate limit reached during the <step>", plus the reset time or retry-after when present. Nothing is stored, no repository request is made, and the exit code is `1`. For the poll, the flow ends and the S-7 hint "if you already authorized RepOps on GitHub, connect again; no credential was saved" is added. No waiting (D-020).
  - (b) Non-rate-limit 403 on `GET /user`: at **connect**, "unexpected GitHub response (HTTP 403)" with GitHub's sanitized message is acceptable. In the **guard**, use the BR-18/D-037 wording "access restricted by GitHub", exit `1`, no repository request, so UC-02+ inherit the same meaning as ADR-0005 item 4a.
  - Both are product-visible messages, so the PO must add the rows to spec §4.3/§4.4 and the owner must approve them (QA-V18).

## Findings

None are blocking.

| ID | Area | Finding | Recommendation |
|---|---|---|---|
| QA-V13 | Verification URL (S-17) | The check is prefix-only. Strings like `https://github.com/login/device\nhttps://evil.example/` are accepted and shown (escaped, on one line, host still github.com). This meets S-17/AC-09 as written, but the displayed text can contain a second visible URL. | Optional: parse with `net/url` and require scheme `https`, host `github.com`, no userinfo, and no whitespace/control runes in the raw value. Reject anything else as "unexpected". |
| QA-V14 | Body limit test | M04b survives. The limit is real (cut at 4.8 ms vs 1 GiB read in 4.2 s without it), but no test proves the read stops early. | Add a test with an endless streaming body that asserts "too large" well before the client timeout. |
| QA-V15 | Redaction tests | The four base64 variants are mutually redundant for the alphanumeric sentinels (M09a–c survive). | Optional: give one sentinel a length not divisible by 3 and bytes whose base64 contains `+`/`/`, and echo all four variants. |
| QA-V16 | Allowlist through `Client` | M48 survives. A request refused by the allowlist is classified (as `UnexpectedError`) only in code that no test reaches through `Client`. | Add a test that points a `Client` base at a non-allowlisted path or host and asserts `UnexpectedError` with no network I/O. |
| QA-V17 | Proxy | The cloned `DefaultTransport` honors `HTTPS_PROXY`/`NO_PROXY`. TLS is still verified end to end (CONNECT tunnel), and the allowlist still applies to the request URL. | Accept and document in ADR-0005 or the README, or set `Proxy: nil` explicitly. This is an owner/architect call. |
| QA-V18 | Spec gap (A-4, BR-18) | UC-01 spec §4.3/§4.4 have no row for a rate limit or a non-rate-limit 403 on `GET /user`. The adapter now reports both distinctly. | PO adds the rows per the A-4 proposal above; owner approves before slice 4. |
| QA-V19 | Slice 4 carry-overs | Login rendering (departure 5), polling policy/AC-05 with `synctest`, AC-08 hints, rate-limit handling in the poll loop. | Track in slice 4 tests. |

## Limitations

- `-race` not run (cgo disabled on this machine).
- No live GitHub request was made. The response shapes come from the stubs, PoC-2/PoC-4 and GitHub's docs. Real device-flow behavior is covered later by AC-32a (owner-run).
- Linux/macOS: `go vet` only, no test execution (no CI, D-025).
- Rate-limit header semantics follow GitHub's documentation and could not be triggered live without abusing the API.
