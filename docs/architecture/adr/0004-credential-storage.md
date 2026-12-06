# ADR-0004: Credential Storage in the OS Keychain, No Plaintext Fallback

- **Status:** Accepted (D-022), 2026-12-05. Library choice (Decision item 2): **Accepted (D-028)** — `zalando/go-keyring`, validated on Windows in PoC-2. See "PoC-2 Outcome" below. Item 1 (entry key) amended by **D-041** (2026-12-06).
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

NFR-01 and BR-15 forbid writing credentials in plaintext to any file RepOps creates. FR-32 requires logout to remove the stored credential. Platforms: Windows, macOS, Linux (NFR-03).

## Decision

1. Store one entry (service `repops`, account **`github.com`**, a fixed key) holding the GitHub **login**, the access token, plus the refresh token and expiry when present (ADR-0003), as one value written in a single call. It goes into the **OS keychain**: Windows Credential Manager, macOS Keychain, or Linux Secret Service.

   *Amendment (D-041; was "account = GitHub login"):* `go-keyring` cannot list entries, so with the login as the account key RepOps could not find the entry without already knowing the login. With a fixed key, "exactly one RepOps entry" holds by construction; switching accounts or a renamed login is one `Set` (replace); logout uses `DeleteAll("repops")`, which also removes any entry under another account ([UC-01 plan §4 P-2](../plans/uc-01-implementation-plan.md)).
2. *(Accepted — D-028, D-041 v0.2.8)* Library: **`github.com/zalando/go-keyring`** (MIT). Windows uses the WinCred API, Linux uses D-Bus Secret Service, and macOS runs `/usr/bin/security -i` with the command written to **stdin**. Source review of `keyring_darwin.go` (2026-12-05) shows the secret is not in argv (QA-A12a). The GitHub CLI uses the same library.
3. **Fail closed** (D-022). If no keychain is available (for example headless Linux without a Secret Service), `login` fails with a clear message naming the missing component. There is no plaintext, encrypted-file or environment-variable fallback.
4. The stored value never appears in output, logs, errors or local copies (NFR-01). The `CredentialStore` port returns an opaque token type whose `String()`/`Format` print a redacted placeholder.

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| Plaintext config file (what `gh` falls back to) | Violates NFR-01 |
| Encrypted file | The encryption key needs secure storage too; it only moves the problem |
| `99designs/keyring` | More backends (including an encrypted file), but heavier, and its file backend conflicts with fail-closed |

## PoC-2 Outcome (2026-12-05)

Evidence: [PoC-2 results](../poc-plan.md#poc-2-results-phase-b). Spike version: `zalando/go-keyring` v0.2.8 (indirect: `danieljoos/wincred` v1.2.3, `godbus/dbus/v5` v5.2.2, `golang.org/x/sys` v0.27.0).

| Finding | Status |
|---|---|
| Windows Credential Manager store, read, replace and delete. Live entry `LegacyGeneric:target=repops-poc2:yeahOkLu23`, absent after logout | Validated (live and automated test) |
| One JSON entry with both tokens plus metadata is 330 bytes, below the 2,560-byte WinCred limit | Validated (test entry with fake values; real token lengths may differ slightly) |
| No child process on Windows, so the secret is never in argv (QA-A12a) | Source-verified; not observed at runtime |
| Fail closed when the keychain is missing | Validated offline (simulated store failure) |
| macOS (`security -i`) and Linux (Secret Service) | Not tested (D-025: Windows only; later via CI) |

**Recommendation (Recommended, pending owner approval):** accept item 2, with `go-keyring` as the keychain library. On Windows the target name is `<service>:<account>`, so the product entry appears as `repops:github.com` (D-041; originally `repops:<login>`). macOS/Linux behavior stays an open check for CI.

## Consequences

- **Threat model** (QA-A12b): the keychain protects data at rest and from other users. It does **not** protect against malware running as the same user, which can also read the environment of child `git` processes (ADR-0006). This is accepted and documented.
- Windows Credential Manager limits a blob to 2,560 bytes. A JSON entry with two tokens is far below that.
- Linux users without GNOME Keyring or KWallet cannot use RepOps until they install one. This is documented as a prerequisite.

## References

- [zalando/go-keyring](https://github.com/zalando/go-keyring), [keyring_darwin.go](https://github.com/zalando/go-keyring/blob/master/keyring_darwin.go)
- [QA review](../../qa/architecture-review-mvp.md) QA-A12
