# ADR-0004: Credential Storage in the OS Keychain, No Plaintext Fallback

- **Status:** Accepted (D-022), 2026-12-05. **Library choice (Decision item 2): Proposed**, pending dependency approval and PoC-2.
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

NFR-01 and BR-15 forbid writing credentials in plaintext to any file RepOps creates. FR-32 requires logout to remove the stored credential. Platforms: Windows, macOS, Linux (NFR-03).

## Decision

1. Store one entry (service `repops`, account = GitHub login) holding the access token, plus the refresh token and expiry when present (ADR-0003). It goes into the **OS keychain**: Windows Credential Manager, macOS Keychain, or Linux Secret Service.
2. *(Proposed)* Library: **`github.com/zalando/go-keyring`** (MIT). Windows uses the WinCred API, Linux uses D-Bus Secret Service, and macOS runs `/usr/bin/security -i` with the command written to **stdin**. Source review of `keyring_darwin.go` (2026-12-05) shows the secret is not in argv (QA-A12a). The GitHub CLI uses the same library.
3. **Fail closed** (D-022). If no keychain is available (for example headless Linux without a Secret Service), `login` fails with a clear message naming the missing component. There is no plaintext, encrypted-file or environment-variable fallback.
4. The stored value never appears in output, logs, errors or local copies (NFR-01). The `CredentialStore` port returns an opaque token type whose `String()`/`Format` print a redacted placeholder.

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| Plaintext config file (what `gh` falls back to) | Violates NFR-01 |
| Encrypted file | The encryption key needs secure storage too; it only moves the problem |
| `99designs/keyring` | More backends (including an encrypted file), but heavier, and its file backend conflicts with fail-closed |

## Consequences

- **Threat model** (QA-A12b): the keychain protects data at rest and from other users. It does **not** protect against malware running as the same user, which can also read the environment of child `git` processes (ADR-0006). This is accepted and documented.
- Windows Credential Manager limits a blob to 2,560 bytes. A JSON entry with two tokens is far below that.
- Linux users without GNOME Keyring or KWallet cannot use RepOps until they install one. This is documented as a prerequisite.

## References

- [zalando/go-keyring](https://github.com/zalando/go-keyring), [keyring_darwin.go](https://github.com/zalando/go-keyring/blob/master/keyring_darwin.go)
- [QA review](../../qa/architecture-review-mvp.md) QA-A12
