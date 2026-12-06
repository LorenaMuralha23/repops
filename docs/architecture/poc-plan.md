# Proof-of-Concept Plan (MVP)

> **Status:** Prerequisites answered in D-025. PoC-1 executed on Windows ([results](#poc-1-results)); PoC-2 executed on Windows, offline and against real GitHub with the machine account ([phase A](#poc-2-status-phase-a), [phase B results](#poc-2-results-phase-b)); ADR outcomes accepted (D-028); PoC-3 executed on Windows, locally and against real GitHub with the machine account ([phase A](#poc-3-status-phase-a), [phase B results](#poc-3-results-phase-b)); ADR-0006 updates accepted (D-029, D-030) except item (e); PoC-4 executed on Windows, offline and against real GitHub with the machine account ([phase A](#poc-4-status-phase-a), [phase B results](#poc-4-results-phase-b)); its ADR-0005/ADR-0006 recommendations and the BR-Q2 answer are accepted (D-032, D-033). **All planned PoCs are executed.** Issue [#8](https://github.com/LorenaMuralha23/repops/issues/8). Context: [ADRs](adr/), [test strategy](test-strategy.md).
> PoCs are throwaway code. They produce evidence for the ADRs marked *Proposed* and are never merged as production code.

## Which PoCs Are Still Needed (Go Chosen)

| PoC | Needed? | Why | Unblocks |
|---|---|---|---|
| PoC-1 Selection TUI | **Yes** | Chooses between `huh` and a custom Bubble Tea model. Checks Windows terminals | ADR-0007 |
| PoC-2 Auth + keychain | **Yes** | Device flow, scope upgrade, **refresh without a client secret (unverified)**, keychain behavior | ADR-0003 items 6–7, ADR-0004 item 2 |
| PoC-3 Local copy | **Yes** | Confirms the QA-A01 isolation settings and builds the QA-A02 leak-test harness. Windows rename cases | ADR-0006 |
| PoC-4 GitHub constraints | **Yes, before the visibility/delete specs are final** (executed 2026-12-06) | BR-Q2 (archived) is still open; confirms redirect status codes | BR-13 (PO), ADR-0005 |
| ~~PoC-5 GraalVM~~ | **Dropped** | Java not chosen (ADR-0001) | — |

**Recommended order:** P-1 → **PoC-1** (needs no GitHub account, so it can start while the owner does P-2/P-3) → **PoC-2** → **PoC-3** → **PoC-4**. Total effort is about 3.5 days.

## Prerequisites Needing Owner Action

| ID | Action | Details | Needed by |
|---|---|---|---|
| P-1 | **Install Go** | Go **1.27.4** (latest stable on 2026-12-05), free, BSD-3-Clause. Official source: <https://go.dev/dl/>, Windows installer `go1.27.4.windows-amd64.msi` (or `winget install GoLang.Go`). Verify with `go version`. DEV does not install software | All |
| P-2 | **Create the machine account** (QA-A04, D-022) | See [machine account](#p-2-machine-account) | PoC-2, PoC-3 (part b), PoC-4, E2E |
| P-3 | **Register the OAuth App** | See [OAuth App registration](#p-3-oauth-app-registration). **Register before 2027-01-05** to keep the ADR-0003 fallback option | PoC-2, PoC-3 (part b), PoC-4 |
| P-4 | **Approve PoC dependencies** | PoC-1: `bubbletea`, `lipgloss`, `huh`, `teatest` (all MIT, Charm). PoC-2: `zalando/go-keyring` (MIT; brings `godbus/dbus` BSD-2 and `danieljoos/wincred` MIT). PoC-3/PoC-4: none (stdlib + system `git`) | PoC-1, PoC-2 |
| P-5 | **Where PoC code lives** | DEV recommends a local folder **outside** the repository, so nothing needs committing. Findings go to Issue #8 and the ADRs. Alternative: a `poc/<n>-<slug>` branch that is never merged (needs commit/push approval) | All |
| P-6 | **Authorize the write operations of PoC-4** | Machine account only. Exact list in [PoC-4](#poc-4-github-constraints). Also the creation of one private test repository for PoC-3 part b | PoC-3 (b), PoC-4 |
| P-7 | **Test platforms** | Is a Mac available? Linux can be tested via WSL (free, but an install the owner must approve). Without a Mac, macOS checks move to CI runners later (scripted only) | PoC-1, PoC-2 |

### P-2: Machine Account

- **GitHub's terms allow it** ([Terms of Service, B.3 Account Requirements](https://docs.github.com/en/site-policy/github-terms/github-terms-of-service)):
  - "One person or legal entity may maintain no more than one free Account (if you choose to control a machine account as well, that's fine, but it can only be used for running a machine)."
  - "A machine account is used exclusively for performing automated tasks."
  - "You may maintain no more than one free machine account in addition to your free Personal Account."
  - The owner is "ultimately responsible for the machine's actions".
- Steps for the owner:
  1. Sign up on github.com with a **separate email address** that the owner controls, and a clearly named login (e.g. `repops-e2e-<something>`). Use the **Free** plan and add no payment method.
  2. Enable two-factor authentication with a free authenticator app if GitHub asks for it.
  3. Use a **separate browser profile** for this account, so a device code is never authorized by the personal account by mistake. The E2E harness also checks the login (test strategy).
  4. Do **not** add the machine account as a collaborator on any personal repository, and do not give it access to them.
  5. Tell DEV only the login name. Never share passwords or tokens.

### P-3: OAuth App Registration

Done by the owner on the **personal** account (it is the production app; the machine account will authorize it like any user). Path: profile picture → **Settings** → **Developer settings** → **OAuth Apps** → **New OAuth App** ([docs](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app)).

| Field | Value |
|---|---|
| Application name | `RepOps` |
| Homepage URL | `https://github.com/LorenaMuralha23/repops` |
| Application description | Optional, e.g. "Interactive CLI for bulk cleanup of your own GitHub repositories" |
| Authorization callback URL | `https://github.com/LorenaMuralha23/repops` (the form asks for one; the device flow does not use it) |
| Enable Device Flow | **Checked** |
| Expire user access tokens | **Leave enabled** (default, more secure; ADR-0003 item 6) |

After registering, **do not generate a client secret**; RepOps does not need one. Share only the **Client ID**, which is public and will be in the source code.

## PoC-1: Selection TUI

- **Goal:** pick the library for ADR-0007.
- **Scope:** a standalone Go program with 200 fake repositories, including hostile names and descriptions (ANSI/OSC escapes, `\r\n`, U+202E). Try `huh` MultiSelect first. If any criterion fails, build a custom Bubble Tea model. No GitHub access.
- **Exit criteria:**
  - FR-09: 0 selected initially, each toggle ±1, no select-all.
  - FR-10: case-insensitive **substring** match ("calc" shows `Calculator` and `my-calc`, hides `clock`); "zzz" shows "no repositories match" with the counter unchanged.
  - FR-11: selections persist across filter changes.
  - FR-12: the counter is always visible.
  - FR-13: continuing with 0 selected is blocked with a message.
  - FR-14: cancel works and restores the terminal.
  - Hostile strings render inert.
  - Works in Windows Terminal and PowerShell/conhost, plus a Linux terminal and macOS if available (P-7).
- **Effort:** 1 day. **Prerequisites:** P-1, P-4, P-5.

### PoC-1 Results

- **Date / platform:** 2026-12-05, Windows 11, Go 1.27.4 (`GOTOOLCHAIN=local`). Code: [`spikes/poc1-selection-ui/`](../../spikes/poc1-selection-ui/) (throwaway).
- **Versions:** `charm.land/bubbletea/v2` v2.2.0, `charm.land/lipgloss/v2` v2.1.1, `charm.land/huh/v2` v2.0.3, `github.com/charmbracelet/x/exp/teatest/v2` v2.0.0-20261204065325-e2f5afe308ce (experimental module, pseudo-version only). `go mod verify`: all modules verified. Transitive modules: 40 in `go list -m all`, all pulled in by the four approved modules.
- **Method:** both variants run as real `tea.Program`s under `teatest`, driven by key messages; state and rendered view inspected between keystrokes; the raw byte stream sent to the (virtual) terminal is checked for hostile sequences. 200 synthetic repositories, 15 fixed entries (11 hostile).
- **Command:** `go test -count=1 -v ./...` → `ok` (28 top-level tests, all passing, about 5 s; 3 consecutive runs, no flakes). `go vet ./...` clean, `gofmt -l .` empty.

**Status: Validated (automated, Windows, virtual terminal only).** The real-terminal checks are still open; see below.

| Criterion | Custom Bubble Tea model | `huh` MultiSelect v2.0.3 |
|---|---|---|
| FR-09 nothing preselected, toggle ±1 | Pass | Pass |
| FR-09 no select-all | Pass (no binding) | **Gap by default:** Ctrl+A selects all 200. Workaround: `Limit(len)` (the keymap cannot disable it; huh re-enables it on every update) |
| FR-10 substring, case-insensitive, name only | Pass | Pass (`strings.Contains` + `ToLower` on the option label) |
| FR-10 "no repositories match" | Pass | **Fails:** empty list, no message. There is no public hook to add one (filter value not exposed) |
| FR-11 selection persists across filter changes | Pass (incl. clearing with Backspace, Ctrl+U, Esc) | Pass |
| FR-12 counter always visible | Pass (80×24, 40×8, 200×60, scrolled to entry 200, no-match) | Pass with workarounds: it must go in the description (huh replaces the title with the filter input) and needs a static initial value (a `DescriptionFunc` bound to an empty slice is never evaluated: the empty slice hashes to 0) |
| FR-13 empty selection blocked with a message | Pass (message only when continuing) | Blocks, but **deviates:** `Validate` runs on focus and on every toggle, so the error shows on the first frame, before any continue attempt, and hides the key help |
| FR-14 cancel | Pass (Ctrl+C; Esc when the filter is empty) | Pass (Ctrl+C only) |
| NFR-08 hostile text inert, one entry per repo | Pass (view and terminal byte stream) | Pass, **provided** labels are sanitized before building options |
| NFR-09 ≥150 entries | Pass (200) | Pass (200) |

Other findings:

- `huh` matches toggles by the option's **display label**: two repositories with the same label toggle together (test `TestHuh_Gap_DuplicateKeysToggleTogether`). Labels would have to be unique (e.g. `owner/name`).
- In `huh`, Space while the filter is focused is typed into the filter (the list empties); the user must press Enter/Esc before toggling. In the custom model, toggling works while filtering.
- Pasted filter text with CR/LF/ESC/bidi characters is stripped in the custom model (`TestCustom_PasteIsSanitized`).
- `teatest` v2 is an experimental `x/exp` module with no tagged releases. It is fine for tests, but pin it, and it may change.
- Without a TTY (stdin redirected), the binary enters raw/alt-screen mode and waits (smoke run killed by `timeout` after 5 s, exit 124). That does not matter for the MVP (NFR-11, interactive only), but the production CLI should detect a missing TTY and fail clearly.

**Recommendation (Suggestion, pending owner approval):** use the **custom Bubble Tea model** + Lip Gloss. `huh` fails FR-10 (no message), and FR-09/FR-12/FR-13 only hold with workarounds or with deviations. Keep `huh` out of the dependency list unless it is later needed for other prompts. Details in [ADR-0007](adr/0007-interactive-selection-ui.md).

**Needs manual check by the owner (not verified by DEV):** real-terminal rendering, terminal restore and key handling in Windows Terminal, PowerShell/conhost and cmd. Steps are in Issue #8 (DEV completion comment) and are summarized here:

1. Windows Terminal (PowerShell tab): `cd C:\Workspace\repops\spikes\poc1-selection-ui; $env:GOTOOLCHAIN="local"; go run . -ui custom`
2. conhost PowerShell: press Win+R, run `conhost.exe powershell`, then the same commands.
3. conhost cmd: Win+R → `conhost.exe cmd`, then `cd /d C:\Workspace\repops\spikes\poc1-selection-ui` and `set GOTOOLCHAIN=local` and `go run . -ui custom`.
4. In each terminal, check:
   - Hostile entries appear as visible escapes, for example `evil-osc-title\x1b]0;PWNED-TITLE\x07`.
   - The window/tab title does **not** change to `PWNED-TITLE`, the screen is not cleared, there is no red or blinking text, no clickable link and no beep.
   - `evil-rlo\u202egpj.exe` reads left to right.
   - Each repository is on one line.
   - `Selected: 0 of 200` is shown at start and stays visible while scrolling (hold Down) and while resizing the window.
   - Typing `calc` shows exactly `Calculator`, `my-calc` and `CALC-legacy`. Typing `zzz` shows `No repositories match` and leaves the counter unchanged.
   - Enter with 0 selected shows the message.
5. Restore: press Ctrl+C mid-filter. The prompt returns, `Cancelled. Nothing was selected or changed.` is printed, the cursor is visible, typed text echoes, there are no leftover colors and the previous scrollback is back. Repeat with Esc (twice when a filter is active). Then select 2 entries and press Enter: the 2 names are printed, sanitized.
6. Optional: `go run . -ui huh` to see the `huh` gaps for yourself.

**Owner manual check result (2026-12-05):** run with `-ui custom` in **PowerShell and cmd** on Windows. All checklist items passed: hostile entries shown escaped; no title change, flicker, colors or bell; one line per repository; counter visible while scrolling and resizing; `calc` filter exact; `zzz` shows the no-match message with the counter unchanged; Enter with 0 selected shows the message; Ctrl+C restores the terminal with the cancel message; selecting 2 items prints both names. Windows Terminal was not reported separately.

## PoC-2: Auth + Keychain

- **Goal:** confirm ADR-0003 and ADR-0004 against real GitHub.
- **Scope:**
  - Device flow with the RepOps OAuth App, authorized by the **machine account**.
  - Login with `repo`, then upgrade to `repo delete_repo`.
  - Read `X-OAuth-Scopes` from `GET /user`.
  - Refresh an expiring token **without a client secret**.
  - Check whether the old `repo` token still works after the upgrade (`GET /user` only).
  - Keychain store/read/delete on Windows (and macOS if available).
  - Denial and expiry paths.
  - **Read-only API calls only** (`GET /user`).
- **Exit criteria:**
  - The token never appears in stdout/stderr, logs or any file the PoC creates. Checked by searching for a hash of the value, without displaying it.
  - The token is never on any process command line, keychain helpers included (QA-A12a). Windows: no child process. macOS: `security -i` with stdin (source-verified; runtime check if a Mac is available).
  - Scope detection works before and after the upgrade.
  - Refresh outcome recorded: works without a secret → ADR-0003 items 6–7 become Accepted; needs a secret → the fallback goes to the owner.
  - Old-token validity recorded (QA-A10).
  - Denial at login → failure; denial during the upgrade → cancelled (QA-A11).
  - Missing keychain (simulated) → clear error, nothing written.
- **Effort:** 1 day. **Prerequisites:** P-1, P-2, P-3, P-4, P-5.

### PoC-2 status (phase A)

- **Implemented, tested offline only (2026-12-05).** Spike in [`spikes/poc2-auth-keyring/`](../../spikes/poc2-auth-keyring/README.md) (throwaway). Subcommands `login`, `whoami`, `upgrade`, `refresh`, `expiry`, `leakcheck`, `logout`. Dependency: `zalando/go-keyring` v0.2.8 (indirect: `danieljoos/wincred` v1.2.3, `godbus/dbus/v5` v5.2.2, `golang.org/x/sys` v0.27.0).
- Account guard (D-026, QA-A22): `GET /user` must return `yeahOkLu23` right after each device flow and before any other step of every token-using command; otherwise the token is discarded (memory and keyring) and the command exits 1. Network allowlist in the transport: only the two `github.com/login/*` POST endpoints and `GET api.github.com`; redirects not followed; no client secret.
- Evidence: `go test -count=1 ./...` → `ok` (27 tests, 15 subtests, 0 failures) and `go vet ./...` clean, with Go 1.27.4 on Windows. Covered against an `httptest` fake: pending, `slow_down` (with and without `interval`), `expired_token`, `access_denied`, local timeout, guard rejection (wrong login → keyring entry deleted, nothing saved), scope parsing, refresh success and failure (HTTP 200/400/401 error bodies), upgrade denial → exit 4 with the previous token kept, keyring unavailable → fail closed, sanitized server text, no secret, secret fragment or token-shaped string in captured stdout/stderr. Real Windows Credential Manager round trip with a test-only service name, cleaned up (encoded entry 330 bytes, below the 2,560-byte limit).
- Source-verified: on Windows, `go-keyring` uses WinCred syscalls with no child process (QA-A12a).
- **Not yet verified (phase B, owner run against real GitHub):** whether refresh works without a client secret (ADR-0003 items 6–7), whether real tokens carry `expires_in`/`refresh_token`, real `X-OAuth-Scopes` before and after the upgrade, old-token validity after the upgrade (QA-A10), and the denial paths on github.com. ADR statuses are unchanged until then. Steps are in the spike README.

### PoC-2 results (phase B)

Run by the owner on 2026-12-05, on Windows, with the spike binary, the RepOps OAuth App (no client secret) and the machine account `yeahOkLu23` only (D-026). Source: the owner's output log and notes, relayed in Issue #8. Read-only API calls only (`GET /user`).

**Observed live**

| Step | Result |
|---|---|
| `login` (approved) | `Login: yeahOkLu23 (account guard passed)`, `Granted scopes (X-OAuth-Scopes): [repo]`, `delete_repo granted: no`, exit 0. Before it, one attempt was abandoned (Ctrl+C, code left to expire). That attempt stored nothing |
| `expiry` | `token_type: bearer`, `Granted scope in token response: repo`, `expires_in: present`, `refresh_token: present`, `refresh_token_expires_in: present`. Lifetime values are deliberately not printed |
| `refresh` | Grant with `client_id` only, **no client secret** → `HTTP status: 200`, fields `[access_token, expires_in, refresh_token, refresh_token_expires_in, scope, token_type]`, `SUCCEEDED`, account guard passed, new refresh token differs from the previous one, **previous access token: `GET /user` 401** |
| `whoami` | `yeahOkLu23`, `[repo]` |
| `upgrade` (approved) | Before `[repo]`; requested `repo delete_repo`; after `[delete_repo, repo]`, guard passed; the new token response also has `expires_in`/`refresh_token`/`refresh_token_expires_in`; **previous `repo` token: `GET /user` 200, scopes `[repo]`** (still valid, discarded locally) |
| `whoami` | `[delete_repo, repo]`, `delete_repo granted: yes` |
| `cmdkey /list` while logged in | `LegacyGeneric:target=repops-poc2:yeahOkLu23` (no secret shown) |
| `leakcheck` (log, build folder, spike folder) | `scanned 15 file(s); stored-token or token-shaped matches: 0` |
| `logout` | Keyring entry deleted, revocation link and "not revoked" notice shown, exit 0 |
| `whoami` after logout | `Not logged in: no stored credential. Run "login" first.`, exit 1 |
| `cmdkey /list` after logout | No entry |

**Exit-criteria verdicts**

| Criterion | Verdict |
|---|---|
| Token never in stdout/stderr, logs or files the PoC creates | **Met (live):** `leakcheck` found 0 matches for the stored tokens and for any GitHub-token-shaped string. Earlier tokens are covered only by the token-shape pattern, because they were no longer stored |
| Token never on a process command line (QA-A12a) | **Met on Windows, source-verified:** WinCred syscalls, no child process. Not observed at runtime. macOS not tested (D-025) |
| Scope detection before and after the upgrade | **Met (live)** |
| Refresh outcome recorded | **Met (live): refresh works without a client secret.** It rotates both tokens and invalidates the previous access token |
| Old-token validity recorded (QA-A10) | **Met (live):** the pre-upgrade `repo` token stays valid after the upgrade. By GitHub's documented 8 h lifetime it lasts until it expires (inferred; the lifetime was not printed) |
| Denial at login → failure; denial during the upgrade → cancelled (QA-A11) | **Not tested live. Covered by offline tests only.** The owner found no cancel option on GitHub's device authorization page after entering the code. Abandoning a code (Ctrl+C, code expiry) is the realistic live path, and it stored nothing |
| Missing keychain (simulated) → clear error, nothing written | **Met (offline, simulated)**, as the criterion specifies |
| Keychain store/read/delete on Windows | **Met (live):** entry present while logged in, absent after logout |

Not covered: macOS/Linux (later, via CI); the exact `expires_in` / `refresh_token_expires_in` values; parallel refreshes from two processes. ADR outcomes are proposed in [ADR-0003](adr/0003-github-authentication.md#poc-2-outcome-2026-12-05) and [ADR-0004](adr/0004-credential-storage.md#poc-2-outcome-2026-12-05), pending owner approval.

## PoC-3: Local Copy

- **Goal:** confirm the ADR-0006 settings and build the QA-A02 harness.
- **Scope:**
  - (a) Mirror clone through the isolated environment against a local `git http-backend` server (Go `net/http/cgi`) that requires a fake token.
  - (b) One read-only mirror clone of a **private repository on the machine account**, to confirm the URL-scoped `extraHeader` against github.com.
  - (c) One public repository, to measure the size effect of `refs/pull/*` with `--mirror` vs `--bare`.
  - Ref comparison including annotated tags.
  - Temp-folder/rename cases and `CON` on Windows.
  - Kill mid-clone.
- **Exit criteria:**
  - **QA-A01:** the environment contains exactly the ADR-0006 settings; a hostile global `insteadOf` is ignored; no trace variables; proxy variables kept; `git` < 2.32 gives a clear error.
  - **QA-A02:** the clone succeeds only with the token; the sentinel is in no file under the copy or temp folder; it is not in argv or the output; redirects are not followed.
  - **QA-A13:** every row of the ADR-0006 folder table behaves as specified on Windows.
  - The ref comparison matches `ls-remote` for heads and tags, with peeled tags and `HEAD` excluded.
  - Pull-ref size measurement recorded.
- **Effort:** 1 day. **Prerequisites:** P-1, P-5; for part (b) also P-2, P-3 and P-6 (one private repository created on the machine account).

### PoC-3 status (phase A)

- **Implemented, tested locally only (2026-12-05).** Spike in [`spikes/poc3-local-copy/`](../../spikes/poc3-local-copy/README.md) (throwaway; stdlib + system `git` 2.54.0.windows.1; module dependency only `zalando/go-keyring` v0.2.8 to reuse the PoC-2 login). There were no calls to github.com. Tests use a Go TLS server in front of `git http-backend` that requires a random fake token (QA-A15: `GIT_ALLOW_PROTOCOL=https` unchanged, test CA via an in-package-only option).
- Evidence: `go test -count=1 ./...` → `ok` (29 tests, 16 subtests, 0 failures, 0 skips) and `go vet ./...` clean, on Windows with Go 1.27.4. Mutation checks were caught: removing the HOME/global override, removing `http.followRedirects=false`, and inheriting the working directory each made the matching test fail.
- **QA-A01 (part a):** confirmed. Hostile global (`HOME`), XDG and system (`GIT_CONFIG_SYSTEM`) configs with `url.insteadOf`, an unscoped `http.extraHeader`, a credential helper and `core.askPass` are ignored. Each case has a control run proving the hostile setup works without isolation. Inherited `GIT_TRACE*`, `GIT_CONFIG_PARAMETERS`, `GIT_DIR`, `GIT_SSL_NO_VERIFY` and askpass variables are dropped; proxy variables are kept. Other checks:
  - redirects are not followed;
  - `http://` and `file://` are refused before any request;
  - the header scope is enforced per host;
  - no token → typed `CredentialRejected` within seconds (asserted under 30 s), with no prompt and no Git Credential Manager;
  - versions below 2.32 get a clear error.
- **QA-A02 (part a):** confirmed with Bearer and Basic header forms. The clone succeeds only with the token, and every request is authorized. The token (raw and Basic-encoded) appears in no file of the copy, in no git argv and in no CLI output. The token is present only in a `GIT_CONFIG_VALUE_n` entry of the child environment, and the isolated HOME is removed afterwards.
- **Copy flow (BR-10, ADR-0006 items 4 and 6, QA-A13):**
  - an empty repository and a repository with 3 branches and 2 tags are both copied and verified;
  - peeled tags, `HEAD` and `refs/pull/*` are excluded, and `--mirror` does copy `refs/pull/*`;
  - a new commit pushed between clone and verification causes a mismatch: no final folder, and a visible `<repo>.repops-incomplete` is kept. The next attempt fails without touching it;
  - folder cases (all on Windows): non-empty target or a file → fail with no git run; empty target → used; a target appearing before the rename → fail;
  - reserved names (`CON`, `nul.txt`, `COM1`, ...) and names with `:`, `*`, a trailing dot and similar → fail before cloning;
  - mid-transfer abort (used as a stand-in for disk full), interruption (process tree killed; the incomplete folder is not locked afterwards) and a write-denied destination (ACL) → fail, with no final folder;
  - restoring a working copy with plain `git clone <copy>` works (BR-08).
- **New findings (Suggestions for ADR-0006, pending owner review):**
  1. **The working directory must not be inherited.** When git starts inside a repository, it loads that repository's *local* config (`insteadOf`, `extraHeader`), and `GIT_CONFIG_NOSYSTEM`/`GIT_CONFIG_GLOBAL` do not cover it. Fix applied in the spike: run git from an empty folder with `GIT_CEILING_DIRECTORIES`. Proven with a control test.
  2. **Windows path limit:** with Git for Windows 2.54, the https remote helper fails with `'$GIT_DIR' too big` when the repository path exceeds **220 characters** (220 OK, 221 fails), even with `core.longpaths=true`. Between about 205 and 220 characters, `core.longpaths=true` is required. The spike checks the length before cloning and fails clearly (FR-26 "unusable folder"). The limit may change with other git versions.
  3. **TLS backend:** `GIT_CONFIG_NOSYSTEM` also drops Git for Windows' system `http.sslBackend=schannel` (Windows certificate store), so git falls back to OpenSSL with its bundled CAs. Users behind a TLS-intercepting proxy may then fail. schannel works when set explicitly, including in tests via `http.schannelUseSSLCAInfo`. Open question for the owner: set `http.sslBackend=schannel` explicitly on Windows?
  4. On this Windows 11 machine, `os.Mkdir("CON")` **succeeds**, so FR-26 must be enforced by RepOps' own name check, not by relying on the OS to fail.
  5. With git 2.54 (curl), even an unscoped header was not forwarded to a redirect target on a different port. `http.followRedirects=false` remains the guarantee.
- **QA-A22:** the account guard (`yeahOkLu23`) runs before any git process in `seed`, `copy`, `verify` and `advance`. On a wrong account the token is deleted and no git command runs (tested).
- **Not yet done:** part (b) live clone and push on the machine account, and part (c) pull-ref size on a public repository. Both wait for owner approval of the phase-B write list (Issue #8). Disk-full is not simulated directly.

### PoC-3 results (phase B)

Run by the owner on 2026-12-05 on Windows (git 2.54.0.windows.1), with the spike binary built into `%TEMP%\repops-poc3\`, the machine account `yeahOkLu23` and the operations approved in D-029. Source: the owner's output log, relayed in Issue #8. Local copies were written to `%TEMP%\repops-poc3\copies-basic\`.

**Observed live**

| Step | Result |
|---|---|
| `gitcheck` (twice) | `git version 2.54.0.windows.1` OK. Effective config shows **only** command-scope entries (`credential.helper=`, `http.followredirects=false`, `core.askpass=`, `core.longpaths=true`); no global, system or local entries, although this machine's system config sets `http.sslBackend=schannel` and `credential.helper=manager` |
| `login`, `whoami` | Account guard passed (`yeahOkLu23`), scopes `[repo]` |
| `seed` and `copy` with **Bearer** (3 runs) | `FAILED: credential rejected`, `fatal: could not read Username for 'https://github.com': terminal prompts disabled`, BR-18 note, exit 1. **github.com does not accept `Authorization: Bearer` for git over HTTPS.** No prompt and no Git Credential Manager appeared |
| `seed -auth basic` (W2) | Guard passed; pushed 3 branches and 2 tags, no force push, exit 0 |
| `copy -auth basic` | `Copy OK`, `Verified refs: 5 (branches 3, tags 2; peeled tags, HEAD and other namespaces excluded)`: `feature-a 0cfe012dc949`, `feature-b 84e466eb47c8`, `main e45d03016471`, `v0.1 0e8794c02053`, `v1.0 2582ba820923` (annotated). Restore hint printed |
| `verify -auth basic` | `MATCH`, 5 refs |
| `advance -auth basic` (W3) | One fast-forward commit pushed to `feature-a` |
| `verify -auth basic` again | `MISMATCH: ... different commit: refs/heads/feature-a` (BR-17: would not delete), exit 1 |
| `sizecheck octocat/Spoon-Knife` | **Not completed:** only the `Remote (anonymous, read-only)` line, then interrupted (Ctrl+C). No measurement |
| `leakcheck` (log + build folder with copies) | `scanned 25 file(s); ... matches: 0` |
| `logout` | Keyring entry deleted, revocation link shown |
| CLI ergonomics | Two usage errors (exit 2) caused by the position of `-auth basic`. No effect on GitHub. The spike now accepts `-auth` anywhere and defaults to Basic |

The test repository `yeahOkLu23/repops-e2e-poc3-k7m2q9` is kept for PoC-4 (D-029).

**Exit-criteria verdicts**

| Criterion | Verdict |
|---|---|
| QA-A01: only the ADR-0006 settings; global/system config ignored | **Met live** for the effective config on a machine with a real system config (schannel, GCM), and no prompt on a rejected credential. Hostile `insteadOf`/header/helper, local repository config, trace variables, proxies kept and the version check: **offline only** (phase A) |
| QA-A02: clone succeeds only with the token | **Met live** with HTTP Basic on a private repository. Also **live:** Bearer is rejected, so the header form matters (see ADR-0006 update) |
| QA-A02: token in no file, not in argv, not in output; redirects not followed | **Files and output: met live** (`leakcheck` 0 over the log and the copies). **argv and redirects: offline only** |
| Part (b): URL-scoped `extraHeader` against github.com | **Met live** with `http.https://github.com/.extraHeader` in Basic form |
| Ref comparison equals `ls-remote` heads/tags; peeled tags and `HEAD` excluded | **Met live** (5 refs incl. an annotated tag; `MATCH`, then `MISMATCH` after a new commit, BR-17) |
| QA-A13: ADR-0006 folder table on Windows | **Offline only** (phase A, all cases) |
| Pull-ref size measurement (part c) | **Not done.** `sizecheck` was interrupted; the `--mirror` vs `--bare` question stays open |
| QA-A22: account guard before every token command | **Met live** (guard passed before each `seed`, `copy`, `verify`, `advance`) and tested offline for the failure case |

Not covered: macOS/Linux; real disk-full. D-029 (explicit schannel) is a product decision and was not exercised in phase B: the spike did not set `http.sslBackend`, so git used its built-in default (not verified which). Proposed ADR updates are in [ADR-0006](adr/0006-local-copy-system-git.md#poc-3-outcome-2026-12-05).

## PoC-4: GitHub Constraints

- **Goal:** answer BR-Q2 (archived) and confirm the redirect status codes used by ADR-0005.
- **Runs only on the machine account**, with the token from PoC-2 (`repo delete_repo`). The harness checks the login before each write (test strategy guard).
- **Write operations to authorize (P-6), all on the machine account:**
  1. Create 3 test repositories (`poc4-archived`, `poc4-rename`, `poc4-plain`).
  2. Archive `poc4-archived`; `PATCH` its visibility (both directions); `DELETE` it.
  3. Fork `octocat/Spoon-Knife` (GitHub's practice repository) into the machine account; `PATCH` the fork's visibility (expected refusal, record the status code and message); `DELETE` the fork.
  4. Rename `poc4-rename`. `GET` the old name (expect 301), then `PATCH` and `DELETE` the old name **without following redirects** (expect 307, record it).
  5. Delete all remaining test repositories.
- **Exit criteria:** status codes and sanitized messages for each step are recorded in Issue #8. The BR-Q2 answer goes to the PO. ADR-0005's redirect mapping is confirmed or corrected. No repository remains on the machine account.
- **Effort:** 0.5 day. **Prerequisites:** P-1, P-2, P-3, P-6, and PoC-2 done.

### PoC-4 status (phase A)

- **Implemented, tested offline only (2026-12-05).** Spike in [`spikes/poc4-github-constraints/`](../../spikes/poc4-github-constraints/README.md) (throwaway; stdlib + system `git` for the sizecheck; module dependency only `zalando/go-keyring` v0.2.8 to reuse the PoC-2 login, keyring service `repops-poc2`). There were no calls to github.com. Tests use two `httptest` servers (OAuth and REST) as a fake GitHub.
- Evidence: `go test -count=1 ./...` → `ok` (27 tests, 22 subtests, 0 failures, 0 skips) and `go vet ./...` clean, on Windows with Go 1.27.4. Mutation checks caught: following redirects, an always-open token gate, the transport repository allowlist turned off, and skipping the revalidation GET. One mutation survived: not clearing earlier approvals when the guard fails. That clearing is a second layer only; the command still stops, and a test covers that.
- **Covered offline:**
  - **Account guard (D-026, QA-A22):** `GET /user` must return `yeahOkLu23` before any other call, for every command. A wrong account → token deleted, only `GET /user` sent. The transport also refuses any API call other than `GET /user` with a token that has not passed the guard in this process.
  - **Write allowlist in code:** owner `yeahOkLu23` only; names `repops-e2e-poc3-k7m2q9` or `repops-e2e-poc4-<suffix>`; create and rename targets `repops-e2e-poc4-*` only. Checked before the token is loaded and again in the transport, including the JSON body: one field per PATCH; created repositories must be private and empty.
  - **Redirects:** never followed. A 301 on revalidation → mismatch, no write sent. A 307 on PATCH/DELETE → "changed since preview", not re-sent. This holds even when the redirect points to another host.
  - **Status mapping (ADR-0005 item 8)** and tri-state revalidation, including 403 with `x-ratelimit-remaining: 0` or `retry-after` → rate limited (reported, not waited on).
  - **Delete:** refused locally without `delete_repo`. 204 → follow-up GET by name and by id. Ambiguous timeout → one BR-20 state check: `succeeded` or `unknown`. DELETE is sent once.
  - **Output:** server text sanitized; no token or token-shaped string in any output.
  - **Sizecheck:** per-step timeout and Ctrl+C kill the git process tree and remove the temporary copies. This fixes the PoC-3 run, which had to be stopped by hand.
- **Assumptions in the fake, to be confirmed live:** 301 for GET and 307 for PATCH/DELETE on an old name; 403 "Repository was archived so is read-only." for a visibility change on an archived repository.
- **Phase B** (BR-Q2, TQ-1 redirect codes, deletion follow-up, ADR-0006 (e)) was approved in D-031 and run on 2026-12-06. Results are below. The plan used the kept PoC-3 repository plus one new **empty** repository. The original plan's three repositories and fork of `octocat/Spoon-Knife` were dropped: fork handling was already decided in D-023.

### PoC-4 results (phase B)

Run on 2026-12-06 on Windows (git 2.54.0.windows.1). The orchestrator ran the spike binary, built into `%TEMP%\repops-poc4\`, with the operations approved in D-031. The owner authorized both device flows as `yeahOkLu23` (D-026). Source: the output log `%TEMP%\repops-poc4\poc4-phaseB.log`, relayed in Issue #8. Every token command passed the account guard first. R1 = `yeahOkLu23/repops-e2e-poc3-k7m2q9` (id 1485307520, private, never made public). R2 = `yeahOkLu23/repops-e2e-poc4-arc5v1` (id 1485336549, empty).

**Deviations from the approved plan**

| Deviation | Effect |
|---|---|
| R2 already existed: the owner had created it in the web UI (**public**, empty, no description, 2026-12-06T03:07:23Z) and confirmed this. W1 (`create`) was skipped | The non-archived visibility steps ran as private (200) → public (**422**, see below) → private (skipped by BR-13: already private), then archive |
| W5 (archived, private → public) was refused, so W6 was skipped and the approved contingency ran on R2: unarchive (200), wait 15 s, public (200), wait 15 s, archive (200), private → refused | Both directions on an archived repository were tested. R2 was public, and empty, until its deletion |
| No other deviation. R1 was never public. The `create` command and the empty-repository archive case (D-031 stop condition) were not exercised: R2 had no commits and archiving it worked | — |

**Observed live**

| Step | Request | Result |
|---|---|---|
| R0 | `GET` R1, `GET` R2 | R1 200 (private, not archived, not a fork); R2 200 (public, not archived) |
| W2' | `PATCH` R2 `{"visibility":"private"}` | **200**, visibility private in the response |
| W3' | `PATCH` R2 `{"visibility":"public"}` about 2 s later | **422** `"Failed to update visibility. A previous visibility change is still in progress."` |
| W4 | `PATCH` R2 `{"archived":true}` | **200**, archived true |
| W5 | `PATCH` archived R2 `{"visibility":"public"}` | **403** `"Repository was archived so is read-only."` (`x-ratelimit-remaining` 4980, so not a rate limit) |
| Contingency | unarchive / public / archive on R2 (15 s apart) | 200 / 200 / 200 |
| Contingency | `PATCH` archived R2 `{"visibility":"private"}` | **403** `"Repository was archived so is read-only."` |
| `upgrade` | device flow `repo delete_repo` | `[delete_repo, repo]`, guard passed |
| W7 | `DELETE` archived R2 (after revalidation `match`) | **204**; then `GET` by name **404** and `GET /repositories/1485336549` **404** → `applied` |
| W8 | `PATCH` R1 `{"name":"repops-e2e-poc4-k7m2q9"}` | **200**, same id |
| R1a | `GET` old name; `GET /repositories/1485307520` | **301**, `Location: https://api.github.com/repositories/1485307520`, message `"Moved Permanently"`; by id **200** with the new `full_name` |
| R1b | `GET` new name | 200 |
| W9 | `PATCH` old name `{"visibility":"private"}` without revalidation | **307**, same `Location`, not re-sent |
| W10 | `delete` old name with revalidation | Revalidation `GET` **301** → `mismatch` → `Write request NOT sent (fail-closed, BR-17)` |
| W11 | `DELETE` old name without revalidation | **307**, not re-sent. **R1 was not deleted** (W12's revalidation found it at the new name) |
| W12 | `DELETE` new name with `-id` check | **204**; then 404 / 404 → `applied` |
| S1 | `sizecheck octocat/Spoon-Knife` (anonymous) | Advertised heads 3, tags 0, **pull 65000**. `--bare` **30.7 KiB** in 0.8 s; `--mirror` **1.96 GiB** in 3 min 11 s (ratio about 66,842) |
| S2 | `sizecheck spf13/cobra` (anonymous) | Heads 8, tags 29, pull 1683. `--bare` **2.23 MiB** (all 8 heads and 29 tags present); `--mirror` **14.21 MiB** (ratio 6.37) |
| C1–C3 | `state` on both R1 names and R2, with `-id` | All **404 / 404** → `applied` |
| `leakcheck` | log + build folder | `scanned 5 file(s); ... matches: 0` |
| `logout` | keyring | Entry deleted, revocation link shown. The machine account's repository list then showed only its profile repository |

**Exit-criteria verdicts**

| Criterion | Verdict |
|---|---|
| Status codes and sanitized messages recorded in Issue #8 for each step | **Met** (table above; `[DEV]` comment on #8) |
| BR-Q2 answer goes to the PO | **Answered (live):** an archived repository's visibility **cannot** be changed in either direction (403 `"Repository was archived so is read-only."`), and an archived repository **can** be deleted (204). The draft answer and recommendation for the PO are in Issue #8. Product docs are unchanged |
| ADR-0005 redirect mapping confirmed or corrected | **Confirmed (live):** 301 on GET and 307 on PATCH/DELETE, `Location` = `/repositories/{id}`. Go with `http.ErrUseLastResponse` returned the 3xx without following it, and nothing changed on GitHub. See [ADR-0005 PoC-4 outcome](adr/0005-github-api-access.md#poc-4-outcome-2026-12-06) |
| Delete follow-up and BR-20 state check | **Met (live):** after a 204, GET by name and by id both return 404 (`applied`). A renamed repository answers 301 by name and 200 by id (`not applied`). "Unknown" (network/5xx) is offline only |
| `--mirror` vs `--bare` measured (ADR-0006 (e)) | **Met (live).** Recommendation in [ADR-0006](adr/0006-local-copy-system-git.md#poc-4-measurement-2026-12-06), accepted (D-032): `--bare` |
| No repository remains on the machine account | **Met:** C1–C3 404 for every name and id, and the owner observed the account's repository list. GitHub keeps deleted repositories restorable by the account owner for a limited time |
| Account guard before every token command (QA-A22) | **Met live** (every command). The failure case is tested offline only |
| Token never in output or files | **Met live** (`leakcheck` 0) |

**New finding:** a second visibility change on the same repository about 2 s after a successful one returned **422** "a previous visibility change is still in progress". After a 15 s wait the change succeeded. The exact window was not measured. Consequences are in ADR-0005's PoC-4 outcome.

Not covered: macOS/Linux; writes addressed by `/repositories/{id}` (not attempted, still undocumented); the BR-20 "unknown" path against real GitHub; the length of the 422 window.

## QA Minor Items: Where Each Is Handled

| QA item | Handled in | Status |
|---|---|---|
| QA-A05 typed git auth error | ADR-0006 item 7, test strategy | Addressed |
| QA-A06 in-flight request not cancelled | ADR-0002 item 6, test strategy | Addressed |
| QA-A07 exit code / crash handler | ADR-0008 (usage class resolved by D-023) | Addressed |
| QA-A08 `SafeText`, path containment | ADR-0002 item 7, ADR-0006 item 6 | Addressed |
| QA-A09 contract suite | ADR-0005, test strategy | Addressed |
| QA-A10 token replacement, logout link, FR-04 wording | ADR-0003 items 3, 8, 9; old-token check in PoC-2 | Addressed. **FR-04 wording deferred to the PO** (product text) |
| QA-A11 device-flow outcomes, phishing note | ADR-0003 item 5 | Addressed |
| QA-A12 macOS argv, threat model | ADR-0004 (source-verified), PoC-2 exit criteria | Addressed; runtime check on macOS depends on P-7 |
| QA-A13 visible temp name, empty target, stale temp | ADR-0006 item 6, PoC-3 | Addressed |
| QA-A14 supply chain | ADR-0009 item 5 | Addressed as Proposed; **deferred** to CI setup (no code yet, D-016) |
| QA-A15 TLS leak-test server, test-only scope option | [Test strategy](test-strategy.md#mandatory-security-tests-d-022), PoC-3 phase A | Addressed: PoC-3 used `httptest.NewTLSServer` with `GIT_ALLOW_PROTOCOL=https` unchanged, unexported scope/CA options, and a production-constructor scope test |
| QA-A16 non-rate-limit 403 / other 4xx on revalidation | ADR-0005 item 4, test strategy | Addressed: single reason "revalidation could not be completed", cause as sanitized detail (amended BR-17/FR-34) |
| QA-A17 refresh after confirmation | ADR-0003 item 6, test strategy | Addressed (consistent with D-028); rotated pair not stored → all `not executed` "credential could not be saved", exit `1` (D-034(4)) |
| QA-A20(2) crash exit code | ADR-0008 item 3, test strategy | Addressed per D-024 |
| QA-A22 login guard in every PoC | PoC-2, PoC-3, PoC-4 (D-026) | **Satisfied:** PoC-2, PoC-3 and PoC-4 each ran the `GET /user` account guard (`yeahOkLu23`) right after the device flow and before any other token use, discarding the token on a mismatch; met live in each phase B and tested offline for the failure case (see each PoC's status/results). PoC-1 uses no token |
| QA-A23 crash before any repository | ADR-0008 Consequences, test strategy | Addressed |
| QA-A24 Windows path limit placement and tests | ADR-0006 item 6 and path-limit rationale (D-034(1)), test strategy | Addressed; product placement decided by D-034(1) |
| QA-A25 logout/upgrade token notice | ADR-0003 items 3 and 8 (D-028) | Addressed |
| QA-A26 path-limit unit | ADR-0006 path-limit rationale (UTF-8 bytes, conservative policy), test strategy | Addressed (D-035) |
| QA-A27 locale in the git environment | ADR-0006 item 3 table, test strategy | Addressed (D-035) |
| QA-A28 report boundary and guarantee scope | ADR-0008 items 3–4, test strategy | Addressed (D-035) |
