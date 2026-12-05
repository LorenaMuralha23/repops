# Proof-of-Concept Plan (MVP)

> **Status:** Proposal, pending owner authorization. No PoC has been started. Issue [#8](https://github.com/LorenaMuralha23/repops/issues/8). Context: [ADRs](adr/), [test strategy](test-strategy.md).
> PoCs are throwaway code. They produce evidence for the ADRs marked *Proposed* and are never merged as production code.

## Which PoCs Are Still Needed (Go Chosen)

| PoC | Needed? | Why | Unblocks |
|---|---|---|---|
| PoC-1 Selection TUI | **Yes** | Chooses between `huh` and a custom Bubble Tea model. Checks Windows terminals | ADR-0007 |
| PoC-2 Auth + keychain | **Yes** | Device flow, scope upgrade, **refresh without a client secret (unverified)**, keychain behavior | ADR-0003 items 6–7, ADR-0004 item 2 |
| PoC-3 Local copy | **Yes** | Confirms the QA-A01 isolation settings and builds the QA-A02 leak-test harness. Windows rename cases | ADR-0006 |
| PoC-4 GitHub constraints | **Yes, before the visibility/delete specs are final** | BR-Q2 (archived) is still open; confirms redirect status codes | BR-13 (PO), ADR-0005 |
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
