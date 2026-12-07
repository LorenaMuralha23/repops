# QA Validation: UC-01 Slice 2 (Credential Store + Logout)

> **Status:** QA validation, 2026-12-06. Issue [#9](https://github.com/LorenaMuralha23/repops/issues/9).
> **Under test:** uncommitted working tree on branch `feat/9-slice2-credential-store` (base `228569e`): `go.mod`/`go.sum`, `cmd/repops/main.go`, `internal/core/ports/{credential,secret}.go`, `internal/adapters/keychain/keychain.go`, `internal/core/auth/logout.go`, `internal/cli/{cli,commands,logout}.go`, `internal/testfakes/store.go`, their tests, README.
> **Against:** [UC-01 plan](../architecture/plans/uc-01-implementation-plan.md) slice 2; [spec](../specs/uc-01-connect-github-account.md) AC-25..AC-28, AC-38, AC-29 (logout/store parts), AC-50, S-4 (as corrected by QA-S17), S-6, S-12..S-14; [D-041](../decisions.md); [ADR-0004](../architecture/adr/0004-credential-storage.md); [slice 1 findings](validation-uc-01-slice-1.md) QA-V01..QA-V04.
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. Binary built into the session scratchpad. No real `repops` entry was created or deleted. The only real-keychain writes were the opt-in tests' own `repops-test-<ns>` entries, which the tests removed.

## Verdict

**Approved (slice 2).** All checks pass. Real-keychain tests pass on Windows, and no `repops*` credential exists before or after. Dependencies match D-041, and nothing else is compiled in. `Secret` redacts on every path I tried. Logout meets AC-25..AC-28, AC-38 and S-12..S-14. The adapter classifies "unreadable" exactly as corrected S-4 requires. QA-V01..QA-V03 are closed, and their slice-1 mutations are now killed. QA-V04's decision is acceptable. 19 of the 20 mutations I applied are killed. The one survivor is a defense-in-depth gap (QA-V08). There are no blocking findings.

## Evidence

### 1. Build, checks, tests

```
$ go build ./...                         -> exit=0
$ go vet ./...                           -> exit=0
$ go vet -tags keychain ./...            -> exit=0
$ gofmt -l .                             -> exit=0 (no output)
$ go test -count=1 ./...                 -> exit=0
  ?   .../cmd/repops                       [no test files]
  ok  .../internal/adapters/keychain       0.807s
  ok  .../internal/cli                     0.622s
  ok  .../internal/core/auth               0.646s
  ok  .../internal/core/ports              0.766s
  ok  .../internal/testfakes               0.562s
$ GOOS=linux  go build ./cmd/repops && go vet ./...   -> ok / ok
$ GOOS=darwin go build ./cmd/repops && go vet ./...   -> ok / ok
```

Real Windows keychain, opt-in:

```
$ go test -tags keychain -count=1 -v ./internal/adapters/keychain/
--- PASS: TestRealKeychainContract (0.05s)            (4 subtests: empty→NotFound, save/load, replace incl. other login
                                                        and no refresh data, DeleteAll + idempotent)
--- PASS: TestRealKeychainDeleteAllRemovesEveryAccount (0.03s)
--- PASS: TestRealKeychainUnreadableValue (0.01s)
--- PASS: TestRealKeychainWindowsTargetAndManualRemoval (0.05s)   (target "<service>:github.com"; cmdkey /delete works)
... all unit tests PASS
ok  github.com/LorenaMuralha23/repops/internal/adapters/keychain  0.832s
```

`cmdkey /list` (PowerShell, filtered on "repops"; other targets not recorded): **before**, 50 lines and 0 lines mentioning `repops`; **after** the integration tests and the binary runs, 50 lines and 0 lines mentioning `repops`. The tests use `repops-test-<nanoseconds>` services, refuse to run on `repops`, and verify their own cleanup. go-keyring v0.2.8 `DeleteAll` on Windows deletes by the prefix `<service>:` (source: `keyring_windows.go`, `credName(service, "")`), so `repops-test-*:` and the spike's `repops-poc2:` targets can never match `repops:`.

### 2. Dependencies

```
$ go mod verify                  -> all modules verified
$ go mod tidy -diff              -> exit=0 (go.mod/go.sum already tidy)
go.mod require: github.com/zalando/go-keyring v0.2.8;
  indirect: danieljoos/wincred v1.2.3, godbus/dbus/v5 v5.2.2, golang.org/x/sys v0.27.0     (= D-041)
$ go list -deps ./cmd/repops (modules)    -> repops, wincred v1.2.3, go-keyring v0.2.8, x/sys v0.27.0
$ go list -deps -test ./... (modules)     -> repops, wincred, go-keyring, x/sys
$ go mod why -m github.com/stretchr/testify gopkg.in/yaml.v3
  -> ... github.com/danieljoos/wincred -> github.com/danieljoos/wincred.test -> github.com/stretchr/testify/assert (-> .../assert/yaml -> gopkg.in/yaml.v3)
```

**Test-only checksums in `go.sum`** (testify v1.11.1, go-spew v1.1.1, go-difflib v1.0.0, objx v0.5.2, yaml.v3 v3.0.1): **acceptable.**

- They come only from wincred's own tests. `go mod why` shows the `wincred.test` path.
- They are in no RepOps package's import graph, test or production. They are neither compiled into the binary nor linked into RepOps tests.
- `go.sum` holds hashes, not code. `go mod tidy` records them so that the `all` pattern, including tests of dependencies, verifies. Removing them would make `go mod tidy -diff` fail and `go test all` refuse to run.
- They add no supply-chain exposure to the shipped binary. Their only effect is that they would be checksum-verified if someone ran dependency tests.
- `godbus/dbus/v5` is not linked into the Windows binary. It is required by the Linux/macOS builds, which I checked by cross-build.

### 3. Secrets

Code review: `ports.Secret` has an unexported field. It implements `String`, `GoString`, `Format` (all verbs), `MarshalJSON` and `MarshalText`, all returning `[REDACTED]`. `Credential` keeps its secrets in exported fields, as the code comment requires. The adapter drops the JSON error, because its text could quote the value. `classify` never returns the raw keychain error: unknown errors fall back to the operation's port error. `wire`, the only cleartext struct, is used only inside `Save`/`Load`.

Tests assert sentinels, and base64 forms in the CLI test, are absent from:

- the verbs `%v %+v %#v %s %q %x %X %d %10s %-10v` on `Secret`, `Credential` and `*Credential`;
- `Sprint`/`Sprintln`/`Errorf`;
- JSON/Text;
- unreadable-entry errors, including values that contain the sentinel;
- classification errors whose raw text holds the sentinel;
- `%+v` of the store;
- every logout output path.

Mutations on a scratchpad copy of the module (not the repository):

| Mutation | Result |
|---|---|
| S1 `Secret.Format` writes the value | Killed (`TestSecretNeverFormatsItsValue`, `TestCredentialNeverFormatsSecrets`) |
| S2 `GoString` returns the value | Killed |
| S3 `MarshalJSON` returns the value | Killed |
| S4 `MarshalText` returns the value | Killed |
| K1 `classify` returns the raw error | Killed (`TestErrorClassification`, `TestSecretsNeverInErrorsOrFormatting`) |
| K2 `Load` wraps the JSON error and value into the error | Killed (`TestLoadUnreadable`) |
| C1 CLI logout prints `err.Error()` instead of `keychainReason(err)` | **Survived** → QA-V08 |

### 4. Logout with the built binary (`<scratchpad>/bin/repops.exe`, no RepOps entry present)

```
### repops logout
exit=0
-- stdout:
Not connected: there is no stored GitHub credential, so there is nothing to remove.
RepOps cannot revoke tokens on GitHub. Tokens already issued stay valid until they expire or until you revoke the "RepOps" app at https://github.com/settings/applications.
-- stderr: (empty)

### repops logout -h     -> exit=0, stdout "Usage:\n  repops logout\n\nRemove the stored GitHub credential from this computer. Works offline. ... https://github.com/settings/applications", stderr empty
### repops help -h       -> exit=0, top-level help on stdout
### repops logout extra  -> exit=2, stderr 'repops logout: unexpected argument "extra"' + usage
### repops login         -> exit=1, stderr "not implemented yet ... nothing was done."
```

This run read the `repops` service and ran `DeleteAll("repops")` on an empty set. `cmdkey` confirms that nothing was created or removed.

**No network (AC-28, structural for this slice).** `auth.Logout` takes only `ports.CredentialStore`, and `cli.Deps` holds no network client. `go list -deps ./cmd/repops` shows no `net/http` or `crypto/tls`. The only `net` package is imported by `golang.org/x/sys/windows`, which uses it for types; it creates no client. A behavioral AC-28 test is due when the gateway joins `Deps` (slice 3). DEV noted this in `logout_test.go`.

**Failure paths (fake store, `TestLogoutKeychainFailure`, `TestLogoutKeychainFailures`).** Three failures are tested on windows, darwin and linux: unavailable, locked/refused, and delete failed. Each exits `1` with empty stdout. Stderr contains "may still be stored", the specific reason, "remove it manually", the OS tool (Credential Manager / Keychain Access / Seahorse), the entry (`"repops:github.com"` / `"repops"` / `service "repops"`) and a command (`cmdkey /delete:repops:github.com` / `security delete-generic-password -s repops` / `secret-tool clear service repops`). If the read fails, `DeleteAll` is never called; that is asserted. The Windows manual command is proven against the real keychain by `TestRealKeychainWindowsTargetAndManualRemoval`.

Mutations: A1 (skip the sweep when not found), A2 (delete despite an unavailable read), A3 (unreadable counted as not connected), C2 (revoke notice dropped when not connected) and C3 (failure exits `0`) are all **killed**.

### 5. Single-entry design and S-4

| Check | Result |
|---|---|
| Fixed key `repops` / `github.com`, login inside the value (D-041, ADR-0004 item 1) | Pass: `Service`/`Account` constants pinned by `TestProductionKeyIsFixed`; `wire.login` in the value |
| One write per save (AC-50) | Pass: `TestSaveIsOneWriteOfTheCompleteValue` (exactly one `Set` at the fixed account); mutation K4 (extra write) killed |
| Logout = `DeleteAll(service)`, removes every account (AC-38) | Pass: fake (`TestLogoutRemovesEveryEntryForAnyLogin`, CLI `TestLogoutRemovesEveryRepOpsEntry`), memory backend (`TestDeleteAllUsesTheServiceOnly`, other service kept), real keychain (`TestRealKeychainDeleteAllRemovesEveryAccount`) |
| Unreadable = unparseable **or** missing/empty access token only (S-4 corrected, QA-S17) | Pass: 8 unreadable cases; "access token only (no refresh, no expiry, no login)" is readable; mutation K3 (pre-QA-S17 rule: missing refresh = unreadable) killed by the contract and the edge-case test |
| `DeleteAll` with nothing to delete is not an error | Pass; mutation K5 killed |
| Windows `ERROR_ACCESS_DENIED` → refused, 1312 → unavailable | Pass; mutation K6 killed. Linux/macOS classifications come from source review only (as documented) |

### 6. Slice-1 findings

| ID | Status | Evidence |
|---|---|---|
| QA-V01 `escape()` untested | Closed | `TestFlagErrorEscapesControlCharacters`; slice-1 mutation M5 now **killed** |
| QA-V02 `<cmd> -h` content | Closed | `TestCommandHelpFlagEqualsHelpCommand` (byte-equal to `help <cmd>`); M3 now **killed** |
| QA-V03 C1/bidi/exit code | Closed | Fixture `\x1b \r \u009b \u202e`, exit `2`, escaped forms asserted; M4 (quote raw) **killed** |
| QA-V04 `help -h` | Accepted | `help -h`/`--help`/`-help` → top-level help, exit `0`, consistent with `repops -h`; `help -x` stays usage `2`; pinned by `TestHelpHelpFlagShowsTopLevelHelp` (mutation M7 killed) |
| QA-V07 ADR-0004 item 2 "Proposed" | Mostly closed | Item 2 no longer says "Proposed"; the "Recommendation (…, pending owner approval)" line in the PoC-2 section still does (QA-V11) |

## Findings

All non-blocking.

| ID | Item | Finding | Suggested resolution |
|---|---|---|---|
| QA-V08 | `internal/cli/logout.go` `keychainReason` | Mutation C1 (print `err.Error()` raw) survives. The CLI tests inject only port errors, whose text equals the message anyway. Today the adapter guarantees that only port errors arrive, so nothing leaks. But this second line of defence, which maps any unknown error to the generic "could not delete" text, is untested. | Add a CLI case with `DeleteErr`/`LoadErr = errors.New("raw " + sentinel)`. Assert exit `1`, the generic reason, and no sentinel. |
| QA-V09 | Logout "not connected" with stale entries | When the fixed entry is absent but stale `repops:*` entries exist, logout removes them (AC-38, correct) and still prints "there is nothing to remove". That is slightly untrue. It is reachable only with entries from outside the D-041 key, so it is low impact. | Either print "Logged out" when the sweep removed something (needs a count from `DeleteAll`), or soften the text to "no stored GitHub credential was found". This is a PO wording call. |
| QA-V10 | Logout reads the secret | `auth.Logout` calls `Load`, which fetches and decodes the tokens, only to choose the message. On macOS a read may trigger a keychain access prompt, and the secret is held in memory needlessly. The behavior is correct; this is an observation for macOS CI (AC-31). | Optional: an existence-only check, if go-keyring allows it, or accept and record it. |
| QA-V11 | ADR-0004 PoC-2 section | "Recommendation (Recommended, pending owner approval)" contradicts D-028/D-041 acceptance (residue of QA-V07). Docs only. | Change it to "accepted (D-028)". |
| QA-V12 | Classification outside Windows | Linux/macOS mappings (locked, no bus, `security` missing) come from source and are unit-tested with synthetic errors only. This is as documented (D-025, plan §9), so it is a limitation rather than a defect. | Cover in AC-31 once CI exists. |

## Limitations

- Windows only, at runtime. Linux/macOS were cross-compiled and vetted, not run.
- `logout` was exercised with the real binary only in the "not connected" state. Running "connected" with the binary would require creating a real `repops` entry, which was out of bounds. The connected and failure paths are covered by fake-store tests, and the store mechanics by the real-keychain tests under `repops-test-*`.
- AC-28 is structural until slice 3.
- `govulncheck` was not run; it is not installed, and it is planned with CI.
