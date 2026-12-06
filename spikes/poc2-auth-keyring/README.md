# PoC-2: Auth + Keychain (throwaway spike)

> **Throwaway, non-production code.** This folder exists only to produce evidence for
> [ADR-0003](../../docs/architecture/adr/0003-github-authentication.md) (items 6–7) and
> [ADR-0004](../../docs/architecture/adr/0004-credential-storage.md) (item 2), Issue
> [#8](https://github.com/LorenaMuralha23/repops/issues/8), D-025, D-026. It is not part of the RepOps
> application. Do not import it, extend it, or copy it into production code without a new review.

## What it does

A small CLI that runs the GitHub OAuth **device flow** with the RepOps OAuth App (public client ID
`Ov23liLmkeF9Tf2GyYpp`, **no client secret**) and stores the result in the OS keyring with
`github.com/zalando/go-keyring`, under the spike-only service name `repops-poc2` (account `yeahOkLu23`).

| Command | Behavior |
|---|---|
| `login` | Device flow with scope `repo`. Prints the verification URL and user code, polls respecting `interval`, `slow_down`, `expired_token`, `access_denied` and the code lifetime. Runs the account guard, then stores the credential. Denied/expired → exit 1, nothing stored |
| `whoami` | Guard, then login and the granted scopes from `X-OAuth-Scopes` |
| `upgrade` | Guard on the stored token, device flow with `repo delete_repo`, guard on the new token, replaces the stored token, shows scopes before/after, then checks with `GET /user` whether the **previous** token still works (QA-A10). Denied/expired → exit 4 (cancelled), previous token kept |
| `refresh` | Refresh-token grant **without a client secret** (`client_id`, `grant_type=refresh_token`, `refresh_token`). Prints the exact HTTP status, the response field **names**, and `error`/`error_description` if any. On success the rotated pair is stored first, then guarded |
| `expiry` | Whether the token response had `expires_in`, `refresh_token`, `refresh_token_expires_in` (presence only, never values) |
| `leakcheck <path>...` | Counts occurrences of the stored tokens, and of any GitHub-token-shaped string, in files/folders. Prints counts and file names only (PoC-2 exit criterion) |
| `logout` | Deletes the keyring entry and prints `https://github.com/settings/applications` with the notice that the token is not revoked on GitHub (FR-32) |

## Safety properties (and where they are tested)

- **Account guard (D-026, QA-A22):** right after every device flow, and before anything else in every
  command that uses a stored token, `GET /user` must return login `yeahOkLu23` (case-insensitive, as
  GitHub logins are). Otherwise the token is dropped from memory, the spike keyring entry is deleted, an
  error with the revocation link is printed, and the command exits 1. In `login`/`upgrade` the guard
  runs **before** storing, so a wrong-account token is never written. In `refresh` the rotated pair is
  stored first (ADR-0003 item 6; a refresh token is bound to the same grant) and guarded right after.
- **Network allowlist** in the HTTP transport: only `POST github.com/login/device/code`,
  `POST github.com/login/oauth/access_token` and `GET api.github.com/*`. Any other verb or host is refused
  before a connection is made. Redirects are never followed. There is no flag or environment variable to
  change the hosts.
- **No secret in output:** tokens, refresh tokens and the device code are held in a `Secret` type whose
  every formatting path prints `[REDACTED]`. Server text (user code, logins, error descriptions) is
  sanitized for the terminal. Raw response bodies are never printed. Tests assert on captured
  stdout/stderr that no secret, no 8-character fragment of a secret and no token-shaped string appears.
  The program never reads or prints environment variables.
- **Fail closed:** if the keyring write fails, `login` exits 1 and nothing is stored; there is no
  plaintext fallback.
- **Windows keyring backend:** `go-keyring` v0.2.8 uses the WinCred API through `danieljoos/wincred`
  (syscalls), so no child process ever receives the token (QA-A12a, source-verified in
  `keyring_windows.go`).

## Offline tests (phase A)

```powershell
cd C:\Workspace\repops\spikes\poc2-auth-keyring
$env:GOTOOLCHAIN = "local"
& "C:\Program Files\Go\bin\go.exe" test -count=1 ./...
& "C:\Program Files\Go\bin\go.exe" vet ./...
```

The tests use an `httptest` fake of `github.com` and `api.github.com`, an in-memory store and a fake
clock. `keyring_windows_test.go` uses the real Windows Credential Manager with a unique test-only service
name (`repops-poc2-test-<nanoseconds>`) and fake values, and deletes the entry afterwards.

## Real GitHub run (phase B, owner only)

Run by the owner, with the machine account `yeahOkLu23` only. Read-only API calls only. Steps:

1. Open a **private/incognito browser window**, sign in to github.com as `yeahOkLu23` there, and keep
   it for every authorization below. Never approve from a window signed in to another account.
2. In PowerShell:

   ```powershell
   cd C:\Workspace\repops\spikes\poc2-auth-keyring
   $env:GOTOOLCHAIN = "local"
   $dir = "$env:TEMP\repops-poc2"; New-Item -ItemType Directory -Force $dir | Out-Null
   & "C:\Program Files\Go\bin\go.exe" build -o "$dir\poc2.exe" .
   $log = "$dir\phase-b-output.txt"
   # If the login code does not appear within a few seconds, run that command as & "$dir\poc2.exe" login (without the log).
   function Invoke-Poc2 { & "$dir\poc2.exe" @args 2>&1 | Tee-Object -FilePath $log -Append; "exit: $LASTEXITCODE" | Tee-Object -FilePath $log -Append }
   ```

3. Run, in order (each command prints what to do; for device-flow commands open the URL in the
   incognito window, enter the code, **confirm the page shows `yeahOkLu23`** and the scopes, then
   approve or cancel as indicated):

   | # | Command | In the browser | Expected |
   |---|---|---|---|
   | 1 | `Invoke-Poc2 login` | **Cancel** (deny) | `Login failed: authorization was denied`, exit 1 |
   | 2 | `Invoke-Poc2 login` | Approve (`repo`) | `Logged in as yeahOkLu23`, scopes `[repo]`, exit 0 |
   | 3 | `Invoke-Poc2 whoami` | — | login + scopes |
   | 4 | `Invoke-Poc2 expiry` | — | presence of `expires_in` / `refresh_token` |
   | 5 | `Invoke-Poc2 refresh` | — | `Refresh WITHOUT client secret: SUCCEEDED` or `FAILED` with the HTTP status |
   | 6 | `Invoke-Poc2 whoami` | — | still `yeahOkLu23` |
   | 7 | `Invoke-Poc2 upgrade` | **Cancel** (deny) | `Upgrade cancelled`, exit 4 |
   | 8 | `Invoke-Poc2 upgrade` | Approve (`repo`, `delete_repo`) | scopes `[delete_repo, repo]`, previous-token check result |
   | 9 | `Invoke-Poc2 whoami` | — | `delete_repo granted: yes` |
   | 10 | `cmdkey /list \| Select-String repops-poc2` | — | one entry `repops-poc2:yeahOkLu23` (no secret shown) |
   | 11 | `Invoke-Poc2 leakcheck $log $dir C:\Workspace\repops\spikes\poc2-auth-keyring` | — | `matches: 0`, exit 0 |
   | 12 | `Invoke-Poc2 logout` | — | deleted + revocation link |
   | 13 | `Invoke-Poc2 whoami` | — | `Not logged in`, exit 1 |
   | 14 | `cmdkey /list \| Select-String repops-poc2` | — | no output |

4. Paste back the content of `$log` (`Get-Content $log`) and the output of steps 10 and 14. The program
   never prints tokens, and step 11 verifies that the log does not contain them.
5. Afterwards (recommended), in the incognito window as `yeahOkLu23`, open
   <https://github.com/settings/applications> and revoke "RepOps" so that no token from this run stays valid.
