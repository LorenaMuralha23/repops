# PoC-3: Local Copy via Isolated System git (throwaway spike)

> **Throwaway, non-production code.** This folder exists only to produce evidence for
> [ADR-0006](../../docs/architecture/adr/0006-local-copy-system-git.md) (Issue
> [#8](https://github.com/LorenaMuralha23/repops/issues/8), QA-A01, QA-A02, QA-A05, QA-A13, QA-A15, QA-A22).
> It is not part of the RepOps application. Do not import it, extend it, or copy it into production code
> without a new review.

Stdlib + system `git` (>= 2.32) + `git http-backend` (tests only). The only module dependency is
`zalando/go-keyring` (approved, D-025/D-028), needed to reuse the PoC-2 login (keyring service `repops-poc2`).
`secret.go`, `github.go` and `store.go` are copied from `spikes/poc2-auth-keyring`; `auth.go` adapts its guard,
login, logout and leakcheck.

## What it does

`Copier.Copy` makes a **bare mirror** into `<dest>/<repo>.repops-incomplete` and verifies **branches and tags**
(name → object ID) against `git ls-remote`. Peeled `^{}` lines, `HEAD` and other namespaces such as
`refs/pull/*` are excluded on both sides. Only then does it rename the folder to `<dest>/<repo>` (ADR-0006
items 2, 4, 6). Every git process runs with an **isolated environment** (`gitenv.go`):

| Setting | How |
|---|---|
| Inherited variables | Allowlist only (PATH, SystemRoot, TEMP, USERPROFILE, ..., proxy variables). Everything else is dropped, including all `GIT_*` (e.g. `GIT_CONFIG_PARAMETERS`, `GIT_DIR`, `GIT_SSL_*`), `GIT_TRACE*`, `GIT_CURL_VERBOSE` and `*_ASKPASS` |
| Config files | `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=<empty temp file>`, `HOME`/`XDG_CONFIG_HOME` = an empty temp folder |
| Working directory | **Never inherited**: git runs from the empty temp folder with `GIT_CEILING_DIRECTORIES` set, so the local config of a repository the user happens to be in is not loaded (found in PoC-3) |
| Settings via `GIT_CONFIG_COUNT` | `credential.helper=` (empty), `http.followRedirects=false`, `core.askPass=` (empty), `core.longpaths=true` (Windows), `http.https://github.com/.extraHeader=Authorization: Basic <base64("x-access-token:" + token)>` (token only for network commands; Basic is the default because github.com rejected Bearer for git in phase B) |
| Protocol / prompts | `GIT_ALLOW_PROTOCOL=https`, `GIT_TERMINAL_PROMPT=0`, `GCM_INTERACTIVE=never`, empty stdin |
| Cancellation | The whole process tree is killed (`taskkill /T` on Windows) |

The token is never in argv, in a URL or in `.git/config`; it exists only in one `GIT_CONFIG_VALUE_n` of the child
environment (accepted in ADR-0006/ADR-0004). The header scope base is an unexported field: only in-package
tests can point it at a local server (QA-A15).

## Offline/local tests (phase A)

```powershell
cd C:\Workspace\repops\spikes\poc3-local-copy
$env:GOTOOLCHAIN = "local"
& "C:\Program Files\Go\bin\go.exe" test -count=1 ./...
& "C:\Program Files\Go\bin\go.exe" vet ./...
```

The tests start a Go **TLS** server (`httptest.NewTLSServer`) in front of `git http-backend` (`net/http/cgi`).
It requires the Basic `x-access-token:<random sentinel>` form (or Bearer, unless `basicOnly` is set to mimic github.com) and returns 401
otherwise. The server certificate is trusted through the test-only `http.sslCAInfo`, so
`GIT_ALLOW_PROTOCOL=https` stays unchanged. No call goes to github.com. Each hostile-configuration test first runs
a **control** (plain git with the same hostile setup) to prove the setup is effective, then the isolated run.

## Phase B (real GitHub, machine account only) — run by the owner on 2026-12-05 (approved in D-029)

Operations, all on `yeahOkLu23` only:

| # | Who | Operation | Target | Kind |
|---|---|---|---|---|
| W1 | Owner, GitHub web UI | Create **private, empty** repository (no README/licence/.gitignore) | `yeahOkLu23/repops-e2e-poc3-<suffix>` | Write (web UI, no API) |
| W2 | `poc3 seed` | `git push` of 3 branches (`main`, `feature-a`, `feature-b`) and 2 tags (`v0.1`, `v1.0` annotated); 4 small commits; no force. Refuses if the repo already has any ref | `https://github.com/yeahOkLu23/repops-e2e-poc3-<suffix>.git` | git write |
| W3 | `poc3 advance` | `git push` of 1 fast-forward commit to `feature-a`, no force | same URL | git write |
| — | `poc3 login` | Device flow, scope `repo` only (no `delete_repo`) | `github.com/login/*` | auth |
| — | all token commands | Account guard `GET https://api.github.com/user` before any git process | API | read |
| — | `copy`, `verify` | `git ls-remote`, `git clone --mirror` | same URL | read |
| — | `sizecheck` (optional) | Anonymous `git clone --mirror` and `--bare` of a public repo, deleted afterwards | `https://github.com/octocat/Spoon-Knife.git` | read |

There were no REST API write calls, no deletion, no force push and no changes outside that repository. Results are in
[poc-plan.md](../../docs/architecture/poc-plan.md#poc-3-results-phase-b). Key outcome: **github.com rejected the Bearer
header for git over HTTPS** (`could not read Username ... terminal prompts disabled`) and **accepted HTTP Basic**
(`x-access-token:<token>`). Basic is now the default; `-auth bearer` remains only as a documented negative test.
`-auth` may appear anywhere after the command (two position-related usage errors were seen in phase B).
