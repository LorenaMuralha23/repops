# UC-01 Implementation Plan: Connect GitHub Account

- **Status: Approved (D-041), 2026-12-06.** Decisions D-1..D-12 (§9) approved as recommended. Assumptions A-1..A-4 go to PO/QA before slice 4; A-4 must be reconciled with BR-18 (a rate limit has its own reason). Slice 1 implemented (pending review).
- **Issue:** [#9](https://github.com/LorenaMuralha23/repops/issues/9) · **Spec:** [uc-01-connect-github-account.md](../../specs/uc-01-connect-github-account.md) (Approved, D-040)
- **Constraints:** [ADR-0001](../adr/0001-language-and-runtime.md), [ADR-0002](../adr/0002-architecture-style.md), [ADR-0003](../adr/0003-github-authentication.md), [ADR-0004](../adr/0004-credential-storage.md), [ADR-0005](../adr/0005-github-api-access.md), [ADR-0008](../adr/0008-exit-status-codes.md), [ADR-0009](../adr/0009-distribution-and-packaging.md), [test strategy](../test-strategy.md)
- **Author:** DEV · **Date:** 2026-12-06

## 1. Objective and Scope

**Implements** all mandatory UC-01 ACs (AC-01..AC-31, AC-33..AC-50; AC-32b is traceability only and belongs to #14):

- `login` (connect): keychain check, permission text, device flow (`repo`), validation, all-or-nothing store, §4.2 reconnect rules, §4.3 failures.
- **Guard** (§4.4): read, refresh near expiry, `GET /user`, renamed login. Exposed as a Go capability for UC-02/UC-04/UC-05; tested with a fake caller.
- **Permission check and delete upgrade** (§4.5–4.6): capability only, fake caller. No command triggers it in this delivery.
- `logout` (§4.7), offline.
- Cross-cutting: secret redaction, sanitizer (`SafeText`), no-redirect HTTP, crash handler (exit `1`, no stack trace), exit codes `0/1/2/4`.

**Does not implement:** listing, visibility change, deletion, local copy (UC-02..UC-05); pre-execution refresh and batch reports (UC-06, #12); `core/status.Classify` for batches; the exit code for an interrupt during the guard (handed to #10/#11; the guard returns a typed `Interrupted` error and the caller decides); CI, release tooling, GoReleaser (separate authorization, ADR-0009); TUI libraries (ADR-0007, not needed until UC-03); `version`/`status` commands; automatic browser opening (P-4).

## 2. Project Skeleton

**Module path:** `github.com/LorenaMuralha23/repops` — equals the repository URL, so `go install github.com/LorenaMuralha23/repops/cmd/repops@latest` works (ADR-0009 item 4). The case must match exactly everywhere.

**Go version:** `go 1.27.4` in `go.mod`. Justification: ADR-0001 mandates the current stable 1.27.x and pinning; 1.27.4 is the installed and tested toolchain (`go version go1.27.4 windows/amd64`) and was used by PoC-2. A patch-level floor makes `go install` users with an older 1.27.x toolchain download 1.27.4 (`GOTOOLCHAIN=auto`), so the token path builds with the tested `net/http`/`crypto/tls`. A separate `toolchain` line equal to `go` is dropped by `go mod tidy`, so the single directive satisfies ADR-0001's pinning intent. Features relied on: `testing/synctest` (stable since 1.25), `context.WithoutCancel` (1.21), `signal.NotifyContext`.

**Layout** (ADR-0002, only what UC-01 needs; `spikes/*` keep their own `go.mod`, so they are outside the root module and `go test ./...` ignores them):

```
go.mod / go.sum
cmd/repops/main.go               wiring (real adapters, signal context), the only os.Exit
internal/cli/                    dispatcher, help, login/logout commands, message catalogue,
                                 error -> message + exit code mapping, crash handler (Run wrapper)
internal/core/auth/              connect, device-flow polling policy, guard, permission check,
                                 delete upgrade, logout use cases + typed errors
internal/core/ports/             CredentialStore, GitHubGateway (auth subset), Credential, Secret,
                                 User, DeviceCode, TokenSet, typed port errors
internal/core/text/              SafeText + sanitizer (NFR-08)
internal/adapters/github/        net/http auth adapter (device code, poll, refresh, GET /user)
internal/adapters/keychain/      go-keyring adapter (encode/decode, error classification)
internal/testfakes/ (or *_test)  in-memory fake store and fake gateway, shared by core and cli tests
```

Where later UCs plug in: UC-02 adds listing methods to `ports.GitHubGateway` and the adapter, and calls `auth.Guard` before its first request; UC-04/UC-05 call `auth.CheckPermission` / `auth.UpgradeDelete`; `core/model`, `selection`, `plan`, `exec`, `status` and `adapters/gitcopy` are created by their UCs, not now.

**Deviation to approve:** `internal/core/auth` is not in ADR-0002's package list. Connect/guard/upgrade are business rules (they own the ACs and are reused by three UCs), so they belong in `core`, not `cli`. Recommend recording it as a one-line amendment to ADR-0002 item 1.

**Repo-root files:**

- `.gitignore`: add a Go block — `/repops`, `/repops.exe`, `*.test`, `*.out` (coverage). The Java block stays untouched (removing it is not part of this task; owner may decide later).
- `README.md`: one "Status and building from source" section — development status, `go build ./cmd/repops`, `go test ./...`, `go vet ./...`, `repops login` / `repops logout`, Linux prerequisite (Secret Service: GNOME Keyring or KWallet), the single-process limitation (spec §8), the token-validity notice and the revoke link.
- **No Makefile.** The dev machine is Windows without `make`; three `go` commands are documented in the README instead.

## 3. CLI Proposal (P-1) — for owner decision

| Option | Deps added | Pros | Cons |
|---|---|---|---|
| **stdlib `flag` + ~60-line subcommand dispatcher** (recommended) | 0 | No supply-chain cost on the token path (ADR-0009 item 5); full control of exit `2` (`flag.ContinueOnError`) and help; trivial to test | Help text written by hand; no shell completion |
| `spf13/cobra` | 3 (`cobra`, `pflag`, `mousetrap`) | Generated help, completion, nested commands | Own error/usage printing to tame (`SilenceUsage`, `SilenceErrors`); features unused at 2–5 commands |
| `alecthomas/kong` | 1 | Declarative, compact | Struct-tag magic; less learning value for flag handling |
| `urfave/cli/v3` | 1+ | Popular, simple | Same trade-off as cobra with less benefit |

The MVP will have about five commands (login, logout, and the listing/selection entry point and its operations from UC-02..UC-05). Revisit only if a concrete need appears (e.g. completion).

**Commands (proposal):**

| Invocation | Behavior | Exit |
|---|---|---|
| `repops login` | §4.1–4.3 (connect) | `0` / `1` |
| `repops logout` | §4.7 | `0` / `1` |
| `repops help [command]`, `repops -h`, `repops <cmd> -h` | Help on **stdout** | `0` |
| `repops` (no args), unknown command, unknown flag, extra argument | Short error + usage on **stderr** | `2` |

- `login`/`logout` match ADR-0003 item 2 ("`repops login`") and FR-32 wording, and are the convention users know from `gh`/`docker`/`npm`. User-facing messages still say "connected as `L`" (spec copy). Alternative: `connect`/`disconnect`.
- No `status` command: `repops login` when connected already answers "already connected as `L`" (D-039). No `--no-browser` flag (P-4). No flags at all for `login`/`logout`.
- The delete upgrade has **no command**: UC-05 calls the capability.
- Top-level help (draft):

  ```
  RepOps manages your GitHub repositories from the command line.

  Usage:
    repops <command>

  Commands:
    login    Connect RepOps to your GitHub account (stored in the system keychain)
    logout   Remove the stored GitHub credential from this computer
    help     Show help for a command

  Run "repops help <command>" for details.
  ```

  `help login` states the `repo` scope and what it grants (same intent as the FR-04 text) and that the credential is stored only in the OS keychain; `help logout` states that tokens are not revoked on GitHub, with the settings link.

- Streams: progress, code and success messages on stdout; errors on stderr. Both are captured by tests.

## 4. Answers to P-2..P-5

**P-2 — keying and enumeration (AC-37, AC-38, AC-39).** Evidence: source review of `zalando/go-keyring` v0.2.8 (module cache, 2026-12-06). The library exposes `Get/Set/Delete(service, user)` and `DeleteAll(service)`; there is **no list function**. With account = login (ADR-0004 item 1 as written), the guard cannot find the entry without already knowing the login, so a second "index" entry or a file would be needed — two writes per replace, which breaks the one-write rule (AC-50).

Proposal: **one fixed account key**: service `repops`, account `github.com`; the login is a field **inside** the JSON value. Then:

- Read = `Get("repops","github.com")`. "Exactly one entry" is structural; replacing `L` by `M` or re-keying a renamed login is a single `Set` with `-U`/replace semantics (verified: Windows `CredWrite`, macOS `add-generic-password -U`, Linux `CreateItem(..., replace=true)`).
- Logout = `DeleteAll("repops")`, which removes every entry under the service for any account (Windows: target-name prefix `repops:`; Linux: attribute search; macOS: loop on `delete-generic-password -s repops`). This also removes any stale `repops:<login>` entries.
- Windows shows the entry as `repops:github.com`; the logout-failure message names it exactly (AC-27).
- Cost: **amends ADR-0004 item 1** ("account = GitHub login") → owner decision §9 D-6. Spec ACs say "one RepOps entry, for `M`"; with this design that means one entry whose stored login is `M`. QA should confirm this reading.

**P-3 — availability check without residue (S-1, AC-06).** Yes, partially. The check is the read itself: `Get` on the fixed key. `ErrNotFound` = keychain available, no entry; success = §4.2; other errors are classified. A read never creates an entry. Limits (source-verified, not run): on Linux, `Get` connects to D-Bus and searches but unlocks only an **existing** item, and on macOS a locked keychain may only prompt at `Set`; so "keychain missing" is detected before authorization on all OSs, while "locked" may only surface at the write (→ AC-07/AC-40 path, still nothing stored, exit `1`). Windows Credential Manager is always present, so "missing" is only testable with the fake (AC-06) and on Linux CI later (AC-31).

Error classification in the adapter (only Windows behavior validated): `ErrNotFound` → not found; `ErrUnsupportedPlatform`, D-Bus connection/`ServiceUnknown`/`org.freedesktop.secrets` not provided, `/usr/bin/security` missing → `Unavailable(component)`; every other error → `AccessRefused` (locked/denied/cancelled) with no raw detail shown. Unknown errors default to "refused", which still fails closed with exit `1`.

**P-4 — open the browser automatically?** **No** (recommended). The spec only requires showing URL and code. An opener starts a child process per OS (`rundll32`/`open`/`xdg-open`), is untestable here without CI, fails on SSH/headless, and opens the **default** browser — which for AC-32a and D-026 could be signed in to the owner's personal account instead of the machine account. Not opening it keeps "the user chooses the browser session" explicit.

**P-5 — classification of device-flow responses.** GitHub's OAuth endpoints can return errors as HTTP 200 with an `error` field, so classification uses the body first, then the status. Redirects are never followed (`CheckRedirect` → `http.ErrUseLastResponse`), so a 3xx is seen as-is.

| Endpoint | Response | Result | Spec row |
|---|---|---|---|
| Device code | 200 with `device_code`, `user_code`, `verification_uri` under `https://github.com/`, `expires_in`, `interval` | OK | §4.1 |
| Device code | URL not under `https://github.com/`, missing field, malformed JSON, `error` (e.g. `device_flow_disabled`, unknown), 3xx, 4xx, 5xx | `Unexpected(step, sanitized detail)` | §4.3 last row |
| Poll | `authorization_pending` | keep waiting | §4.1 step 3 |
| Poll | `slow_down` | interval += 5 s, cumulative; if the response carries a larger `interval`, use it | AC-05 |
| Poll | `access_denied` | `Denied` | §4.3 |
| Poll | `expired_token`, or local deadline `expires_in` reached (no further poll) | `Expired` | §4.3, AC-03 |
| Poll | `incorrect_device_code`, `device_flow_disabled`, `unsupported_grant_type`, `incorrect_client_credentials`, unknown `error`, 200 without token, malformed, 3xx, 5xx | `Unexpected` | §4.3, AC-44 |
| Poll | transport error / timeout | `Network(poll)`; flow ends, not re-sent | S-7 |
| Refresh | 200 with new pair | rotated | §4.4 |
| Refresh | any `error` in body (e.g. `bad_refresh_token`), 400/401 | `Rejected` | §4.4 row "refresh rejected" |
| Refresh | transport error, timeout, 5xx, malformed, 3xx | `RefreshFailed` → continue with current token; `GET /user` then decides | §4.4 *(assumption A-2)* |
| `GET /user` | 200 with `login` and `X-OAuth-Scopes` | `User{login, scopes}` | |
| `GET /user` | 401 | `Rejected` | |
| `GET /user` | 200 without `X-OAuth-Scopes` or `login`, 3xx, 403, other 4xx, 5xx, malformed | `Unexpected` (5xx: "GitHub server error") | §4.4 last row |
| `GET /user` | transport error / timeout | `Network(validation)` | |

The polling **policy** (interval, `slow_down`, deadline, interrupt) lives in `core/auth`, not in the adapter as in the spike: it is what AC-05/AC-03/AC-33 test, and it must be testable with fake time.

## 5. Dependencies

| Module | Version | License | Kind | Justification |
|---|---|---|---|---|
| `github.com/zalando/go-keyring` | v0.2.8 (latest published, checked with `go list -m -versions`) | MIT | direct | ADR-0004 item 2 (D-028); validated on Windows in PoC-2. Approved for spikes only (D-025 P-4) → **needs product approval** |
| `github.com/danieljoos/wincred` | v1.2.3 | MIT | indirect (Windows) | go-keyring backend; syscalls, no child process |
| `github.com/godbus/dbus/v5` | v5.2.2 | BSD-2-Clause | indirect (Linux) | go-keyring Secret Service backend |
| `golang.org/x/sys` | v0.27.0 | BSD-3-Clause | indirect | wincred |

Everything else is stdlib: `flag`, `net/http`, `encoding/json`, `context`, `os/signal`, `testing`, `testing/synctest`, `net/http/httptest`. **Not added:** Bubble Tea/lipgloss/huh/teatest (UC-03), any GitHub SDK (ADR-0005), any CLI framework (§3), any mocking or assertion library (test strategy).

## 6. Component Design

**Ports (`internal/core/ports`)** — signatures are a sketch:

```go
type CredentialStore interface {
    Load() (Credential, error)  // ErrNotFound | ErrUnreadable | ErrUnavailable{Component} | ErrAccessRefused
    Save(Credential) error      // exactly one keychain write of the full value (AC-50)
    DeleteAll() error           // every entry under the service, any account
}
type GitHubGateway interface {  // auth subset; UC-02+ add their methods here
    RequestDeviceCode(ctx context.Context, scopes []string) (DeviceCode, error)
    PollDeviceToken(ctx context.Context, code DeviceCode) (PollResult, error) // one request
    RefreshToken(ctx context.Context, refresh Secret) (TokenSet, error)
    GetUser(ctx context.Context, access Secret) (User, error)              // login, scopes
}
```

- `Secret`: opaque; `String`, `GoString`, `Format`, `MarshalJSON/Text` print `[REDACTED]`; `Reveal()` is called only in the HTTP adapter (header/form body) and the keychain wire encoder (ADR-0004 item 4). Idea taken from the spike, rewritten.
- `Credential{Login string; Access, Refresh Secret; AccessExpiresAt time.Time}` — zero expiry / empty refresh = never refreshed (ADR-0004 item 1, AC-47). Wire format: JSON `{login, access_token, refresh_token?, access_expires_at?}`. Unreadable = not JSON or no `access_token` (S-4).
- **No Clock port.** ADR-0002 allows exactly three ports. Time comes from `time.Now`/timers; tests run the core inside `testing/synctest` bubbles (fake time, no network in the bubble — core tests use in-memory fakes only). Fallback if synctest proves awkward: unexported `now`/`after` function fields set by in-package tests.

**Adapters**

- `adapters/github`: `http.Client` with `CheckRedirect` → `http.ErrUseLastResponse` (S-16, AC-44); a transport **allowlist** (only `POST github.com/login/device/code`, `POST github.com/login/oauth/access_token`, `GET api.github.com/user`; idea from the spike), base URLs as unexported fields set only by in-package tests; 30 s per-request timeout (ADR-0005 item 7); bodies capped with `io.LimitReader`; secrets only in form bodies and the `Authorization` header; errors never embed URLs with secrets, headers or raw bodies; GitHub text kept raw for the renderer to sanitize. Public client ID embedded as a constant (D-022).
- `adapters/keychain`: service name is a constructor parameter (production `repops`; tests use `repops-test-<nanos>` so they can never touch the real entry); the go-keyring calls go through an unexported 4-function seam so unit tests can count `Set` calls (AC-50) and inject errors.

**Use cases (`internal/core/auth`)**

| Component | Behavior | ACs |
|---|---|---|
| `Connect` | Load (= P-3 check) → §4.2 validation if found → permission text → device flow (`repo`) → poll policy → `GET /user` → `repo` check → interrupt check → one `Save` → result (`Connected`, `AlreadyConnected`, `Reconnected{was}`) | 01–11, 33, 34, 37, 39, 41, 42, 43, 47, 48, 06, 07, 40 |
| `Guard` | Load → refresh if < 1 h left (write pair before use; write on a context detached from the interrupt, then stop) → `GET /user` → re-key on rename → `Session{Login, Scopes, access}` | 12–16, 35, 36, 39, 40, 41, 45, 47 |
| `CheckPermission(session, op)` | visibility: `repo`; delete: `repo` + `delete_repo` → `Pass` / `Insufficient` / `NeedsUpgrade` | 17, 18, 22 |
| `UpgradeDelete` | delete text → device flow (`repo delete_repo`) → same login (S-10) → `delete_repo` granted (S-19) → one `Save` → `Granted` / `Cancelled` | 19–21, 23, 24, 34, 46, 49 |
| `Logout` | Load (decides "not connected"; no network) → `DeleteAll` | 25–28, 38 |

Interrupts: `cmd/repops` creates the context with `signal.NotifyContext(os.Interrupt)` for the whole run (a second Ctrl+C does not kill the process mid-write). Waits `select` on the context; an in-flight poll is aborted by the context, so no request follows the interrupt (AC-33). After the token arrives, the context is checked **before** `Save` (AC-34). go-keyring calls are not context-aware, so a write that started always completes.

**Errors.** `core/auth` returns a closed set of typed errors: `NotConnected`, `Unreadable`, `KeychainUnavailable{Component}`, `KeychainRefused`, `SaveFailed`, `Denied`, `Expired`, `Rejected`, `InsufficientPermission`, `Network{Step}`, `Unexpected{Step, Detail}`, `AccountMismatch{Other}`, `Interrupted`, `Cancelled`. `internal/cli` maps each to one catalogue message (`messages.go`, reviewed for AC-30) and an exit code: `Cancelled` → `4`, usage → `2`, all others → `1`. GitHub-provided strings reach the renderer only as `text.SafeText` (ADR-0002 item 7).

**Crash handler.** `cli.Run(ctx, args, stdout, stderr, deps) int` wraps everything in a deferred `recover` that prints a fixed "internal error" line (never the panic value, never a stack) and returns `1` (ADR-0008, pre-confirmation case). `main` only wires and calls `os.Exit(cli.Run(...))`. No goroutine runs UC-01 logic.

## 7. Test Strategy for This Delivery

- **Unit (core) and CLI tests, offline:** stdlib `testing` only. A fake store (map keyed by service+account, so DeleteAll/enumeration behave like the real keychain), a scripted fake gateway that records every call, URL and body, and `synctest` for time. AC-level tests drive `cli.Run` with fakes and assert output order, exit code and store state; a **fake caller** command (test-only) invokes the guard / permission check / upgrade and records "repository requests".
- **Adapter tests:** `httptest` stub of github.com/api.github.com for the P-5 table, redirect not followed and body not re-sent (request count), allowlist refusal, secrets absent from URLs/query strings. A small **contract suite** (QA-A09) runs the same P-5 scenarios against the fake gateway and the HTTP adapter.
- **Sentinel leak tests (AC-29):** random sentinels for access token, refresh token and device code in every fake/stub response; assert absence (raw and base64) in stdout, stderr, the error text, recorded URLs/queries, and files under a temp `HOME`/`APPDATA`/cwd; plus forced panics (fake gateway panics during connect and during refresh). Child processes: UC-01 starts none itself (no browser opener). The only child is macOS `security` inside go-keyring, where the secret travels on stdin/stdout, not argv/env — **source-verified, runtime check pending macOS CI**.
- **Keychain integration (AC-31):** behind build tag `keychain` (`go test -tags keychain ./internal/adapters/keychain/`), so a plain `go test ./...` never writes to the developer's keychain. Store/read/replace/DeleteAll/not-found on the real Windows Credential Manager with a unique test service, cleaned up afterwards. **Validated locally on Windows only**; macOS/Linux and "missing keychain" on Linux stay **not validated** until CI is authorized (D-025).
- **AC-32a live:** run by the owner, only after explicit approval, with the machine account; procedure in the PR (incognito window signed in as the machine account and verified before entering the code; `repops login`; `cmdkey /list | Select-String repops`; `repops logout`; `cmdkey` again; revoke the app at https://github.com/settings/applications). DEV never runs it.
- **Static checks per slice:** `gofmt -l .` (empty), `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/repops`. `govulncheck` deferred to CI (ADR-0009 item 5) unless the owner wants a local run.

**AC → test traceability** (C = `internal/cli` tests with fakes; A = adapter tests; K = keychain unit; I = keychain integration; R = review; L = live)

| ACs | Level / location | Slice |
|---|---|---|
| 01, 02, 03, 04, 05, 33, 34 (connect), 43 | C (`login_test.go`) | 4 |
| 06, 07, 40 (connect) | C + K (error classification) | 4 (K in 2) |
| 08, 42 | C (network per step, fake) + A (transport errors) | 4 (A in 3) |
| 09 | C (rendering, sanitizer) + A (URL prefix) + `core/text` unit | 3, 4 |
| 10, 11, 37, 39 (connect), 41 (connect), 47 (connect), 48 | C (`login_existing_test.go`) | 4 |
| 44 | A (+ contract suite) | 3 |
| 12, 13, 14, 15, 16, 35, 36, 39 (guard), 40 (guard), 41 (guard), 45, 47 (guard) | C with fake caller (`guard_test.go`) | 5 |
| 17–24, 46, 49, 34 (upgrade) | C with fake caller (`permission_test.go`) | 5 |
| 25 (guard clause in 5), 26, 27, 28, 38 | C (`logout_test.go`) | 2 |
| 29 | C (all flows + panics) + A (URL/query) + R (macOS child process) | 3–5 |
| 30 | R (`messages.go` catalogue) | 5 |
| 50 | K (one `Set` per save/replace) + R | 2 |
| 31 | I (Windows local); macOS/Linux pending CI | 2 |
| 32a | L (owner-run, approval first) | after 5 |
| usage `2`, help `0`, crash → `1` | C (`cli_test.go`) | 1 |

## 8. Delivery Slicing

Each slice compiles, passes `gofmt`/`vet`/tests, and is reviewable alone. Conventional Commits, `Refs #9` (last one `Closes #9`).

| # | Slice | Contents | Deps |
|---|---|---|---|
| 1 | Skeleton + CLI | `go.mod` (no deps), `cmd/repops`, dispatcher, help, usage → `2`, crash handler, `.gitignore`, README stub | none |
| 2 | Credential store + logout | `ports` (store, `Secret`, `Credential`), keychain adapter + classification, fake store, `logout` command, keychain integration test (tag) | go-keyring |
| 3 | GitHub auth adapter | `core/text` sanitizer (moved from slice 1, where nothing used it yet), `GitHubGateway` auth subset, HTTP adapter (no redirects, allowlist, P-5), fake gateway, contract suite | — |
| 4 | Connect | `core/auth.Connect`, polling policy, interrupts, `login` command, §4.1–4.3 messages | — |
| 5 | Guard, refresh, permission check, upgrade | `Guard`, `CheckPermission`, `UpgradeDelete`, fake-caller tests, message catalogue review, README final | — |

**PR strategy (owner decision):** (a) one PR for the whole Issue on `feat/9-connect-github-account`, reviewed commit by commit (matches D-016 as written; large diff), or (b) one PR per slice, sequential, each squash-merged before the next (smaller reviews; needs a branch per slice such as `feat/9-2-credential-store`, a small deviation from "one branch per Issue"). **Recommended: (b).**

## 9. Risks, Trade-offs and Decisions Needed

**Risks and trade-offs**

| Risk | Mitigation |
|---|---|
| Keychain error classification and "locked" detection are only validated on Windows; on Linux/macOS "locked" may surface only at the write | Fail closed: unknown errors → "refused", nothing stored, exit `1`; AC-31 on CI later; documented in §10 of the spec |
| `DeleteAll` on Windows deletes by prefix `repops:`; a foreign entry with that prefix would be removed | Low likelihood; documented in the README |
| macOS `DeleteAll`/`Get` start `/usr/bin/security`; the secret leaves via stdout (Get) and stdin (Set), not argv | Source-verified; runtime check pending macOS CI |
| `synctest` constraints (no real I/O in a bubble) | Only core/cli tests with in-memory fakes use it; fallback seam (§6) |
| Interrupt behavior on a real Windows console is tested only through context cancellation | One manual Ctrl+C check during the AC-32a run, if the owner agrees |
| Two processes refreshing at once invalidate each other's pair | Known limitation (spec §8); README note; no locking |
| `go-keyring` maintenance/supply chain on the token path | Single keychain dependency, pinned in `go.sum`; Dependabot/govulncheck when CI exists |

**Assumptions to confirm (spec gaps; QA/PO)** — none adds a new user-visible message:

- **A-1** If re-keying a renamed login fails in the guard, the guard continues (the credential is valid and unchanged; only the stored login field is stale).
- **A-2** Refresh with 5xx/malformed/3xx is treated like a network failure (continue with the current token); if GitHub did rotate, `GET /user` returns 401 → "credential was rejected".
- **A-3** An interrupt that arrives after `Save` has started: the write completes and the run reports success.
- **A-4** `GET /user` 403 (incl. rate limit) during connect or the guard → "unexpected GitHub response", exit `1`.

**Decisions needed from the owner** (DEV recommendation in bold)

| # | Decision | Recommendation |
|---|---|---|
| D-1 | CLI framework | **stdlib `flag`**, no dependency |
| D-2 | Command names | **`repops login` / `repops logout`**, no `status`/`version` yet |
| D-3 | Product approval of `zalando/go-keyring` v0.2.8 (+ `wincred`, `godbus/dbus/v5`, `x/sys`) | **Approve** |
| D-4 | Module path | **`github.com/LorenaMuralha23/repops`** |
| D-5 | Go floor | **`go 1.27.4`** |
| D-6 | P-2 keying: fixed account `github.com`, login inside the value; amends ADR-0004 item 1 | **Approve and amend ADR-0004** |
| D-7 | P-4: no automatic browser opening | **Approve** |
| D-8 | New package `internal/core/auth` (ADR-0002 item 1 amendment) | **Approve** |
| D-9 | No Clock port; `testing/synctest` for time | **Approve** |
| D-10 | Keychain integration test opt-in by build tag, run locally on Windows with a `repops-test-*` service | **Approve** |
| D-11 | PR strategy | **(b) one PR per slice** |
| D-12 | Assumptions A-1..A-4 | **Route to PO/QA for confirmation before slice 4** |
