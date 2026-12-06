# ADR-0006: Local Copy via System `git`: Isolated Bare Mirror, Verify, Then Rename

- **Status:** Accepted (D-022, D-023), 2026-12-05. The exact isolation settings (Decision item 3) are mandatory (D-022, QA-A01) and will be **confirmed by PoC-3** before implementation. **PoC-3 done (2026-12-05):** Windows TLS backend accepted (D-029); other changes from the [PoC-3 outcome](#poc-3-outcome-2026-12-05): items (a)–(c) Accepted (D-030); (d) Accepted (D-029); (e) open, measured in PoC-4.
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

FR-24, BR-10 and BR-08 require a bare mirror with all branches and tags, verified against the remote, then renamed from a temporary folder (D-023). NFR-01 forbids the token in any local file. BR-17 requires the refs to be re-checked before deletion. BR-18 requires a stop on a rejected credential. The child `git` process inherits the user's global and system configuration, which could redirect the authenticated request to another host (QA-A01).

## Decision

1. Use the user's **system `git`, minimum 2.32** (needed for `GIT_CONFIG_GLOBAL`). Check the version once per run, before any copy, with a clear error.
2. **Copy:** `git clone --mirror https://github.com/<full_name>.git <tmp>`. The URL is built **only from the revalidated `full_name`** (never from user input). `--mirror` copies all refs, including GitHub's read-only `refs/pull/*`. Verification scope stays heads and tags (BR-10). If PoC-3 shows that pull refs inflate copies significantly, DEV will propose `--bare` (heads + tags only, still FR-24-compliant) to the owner.
3. **Isolated environment** (QA-A01). The child process gets an explicitly built environment:

   | Setting | Purpose |
   |---|---|
   | `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=<empty temp file>` | Ignore user/system `insteadOf`, `includeIf`, helpers, hooks paths |
   | `GIT_CONFIG_COUNT`/`KEY_n`/`VALUE_n`: `http.https://github.com/.extraHeader=Authorization: Bearer <token>` | Token scoped to `https://github.com/` only. Not in argv or `.git/config`. **PoC-3: github.com rejects Bearer for git; Basic form recommended, see outcome (a)** |
   | `http.followRedirects=false` | No authenticated request to a redirect target |
   | `credential.helper=` (empty) | No helper reads or stores the token |
   | `GIT_ALLOW_PROTOCOL=https` | No other transport |
   | `GIT_TERMINAL_PROMPT=0`, `GIT_ASKPASS`/`SSH_ASKPASS` unset | Never prompt |
   | `GIT_TRACE*`, `GIT_CURL_VERBOSE`, `GIT_TRACE_CURL` unset | No request dumps |
   | `HTTP(S)_PROXY`, `NO_PROXY` kept | Users behind a proxy keep working |
   | Windows only: `http.sslBackend=schannel` (**Accepted, D-029**) | Keeps the Windows certificate store, which `GIT_CONFIG_NOSYSTEM` would otherwise drop together with Git for Windows' system setting |

4. **Verification.** Run `git ls-remote --heads --tags` (same environment) and `git for-each-ref refs/heads refs/tags` in the copy. Compare **name → object ID** for unpeeled refs only. `^{}` peeled lines and symbolic `HEAD` are excluded on both sides (QA-A03). Empty repository: the clone succeeds and the remote has no refs.
5. **Pre-delete ref check** (BR-17). The same `ls-remote` comparison, tri-state like ADR-0005. Errors fail closed: `failed`, not deleted.
6. **Temporary folder and rename** (D-023, QA-A13):

   | Case | Behavior |
   |---|---|
   | Temp name | `<folder>/<repo-name>.repops-incomplete` (visible, not hidden) |
   | Temp folder already exists (earlier crash) | That repository **fails** ("local copy failed"). The folder is never reused or deleted |
   | Target missing | Rename temp → target |
   | Target exists and empty | Remove the empty target, then rename (rename onto a folder fails on Windows) |
   | Target exists, not empty | Fail, no overwrite (FR-26) |
   | Invalid name on this OS (`CON`, `aux`, `nul`, ...) | Fail before cloning (FR-26) |

   **Path containment** (QA-A08): the resolved temp and target paths must be direct children of the destination folder, otherwise fail.
7. **Typed errors** (QA-A05). Exit status and stderr are classified. An authentication failure (HTTP 401/403 auth from `git`) returns `CredentialRejected`, which the executor handles per BR-18 (stop), not as "local copy failed". Other failures return `CopyFailed(incomplete path)`. `git` stderr is wrapped as raw text and sanitized for display.
8. **Interruption.** On cancellation the `git` process is killed. The leftover temp folder is reported as incomplete (BR-19).

## PoC-3 Outcome (2026-12-05)

Evidence: [PoC-3 phase A](../poc-plan.md#poc-3-status-phase-a) (local TLS `git http-backend`, fake token) and [phase B](../poc-plan.md#poc-3-results-phase-b) (github.com, machine account, git 2.54.0.windows.1). Spike: `spikes/poc3-local-copy/`.

**Confirmed** (Validated unless noted):
- Item 3 isolation: live, the effective config held only RepOps' command-line settings, and a rejected credential produced no prompt and no Git Credential Manager. Hostile global/XDG/system config, trace/askpass/`GIT_CONFIG_PARAMETERS` variables, redirects, non-HTTPS transports and header scope: offline only.
- Item 4 verification: live, 5 refs including an annotated tag matched, and a new commit produced a mismatch (item 5 / BR-17 behavior).
- NFR-01: live `leakcheck` found no token in the copies or the log. argv: offline only.
- Item 6 folder table, item 7 typed `CredentialRejected`, item 8 process-tree kill: offline only, on Windows.

**Proposed changes:**

| # | Change | Status |
|---|---|---|
| (a) | **Auth header form:** use `http.https://github.com/.extraHeader=Authorization: Basic <base64("x-access-token:" + token)>`. github.com **rejected** `Authorization: Bearer <token>` for git over HTTPS (`could not read Username ... terminal prompts disabled`, 3 runs) and **accepted** the Basic form (push and mirror clone of a private repository). Leak checks must also search for the base64 form | **Accepted (D-030)** |
| (b) | **Working directory:** never run git with an inherited working directory. Run it from an empty RepOps temp folder with `GIT_CEILING_DIRECTORIES` set to that folder's parent, and address local copies with `--git-dir`. Reason: git started inside a repository loads that repository's *local* config (`url.insteadOf`, `http.extraHeader`), which `GIT_CONFIG_NOSYSTEM`/`GIT_CONFIG_GLOBAL` do not cover. A control test proved the gap and the fix. Also build the child environment from an **allowlist** of inherited variables (drops every `GIT_*`) rather than unsetting a list | **Accepted (D-030)** |
| (c) | **Windows path limit:** with Git for Windows 2.54 the https remote helper fails (`'$GIT_DIR' too big`) when the repository path exceeds **220 characters** (220 OK, 221 fails), even with `core.longpaths=true`. Set `core.longpaths=true` (needed between about 205 and 220 characters) and check the temp-folder path length **before cloning**. Above the limit the copy fails as FR-26 "unusable folder" and the repository is not deleted. The limit is version-specific: keep it as a constant with a test, and re-measure when the minimum git version changes | **Accepted (D-030)** |
| (d) | **Windows TLS backend:** `http.sslBackend=schannel` set explicitly (see item 3 table). Tests use `http.schannelUseSSLCAInfo=true` with a test CA (verified in phase A) | **Accepted (D-029)**; not yet exercised against github.com |
| (e) | **`--mirror` vs `--bare`:** the size impact of `refs/pull/*` was **not measured** (the phase-B `sizecheck` was interrupted). Keep `--mirror` per item 2 and D-022. Open item: measure before the delete-with-copy spec is final | Open question |

Other observations: on this Windows 11 machine `os.Mkdir("CON")` succeeds, so FR-26 relies on RepOps' own name check. curl did not forward even an unscoped header to a cross-port redirect target, but `http.followRedirects=false` remains the guarantee. Git stderr shown to users should keep the end of long lines, where the reason appears with long paths.

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| go-git (pure Go) | No external prerequisite, but slower on large repositories, with partial protocol/feature coverage and its own auth path to secure. System `git` is the reference implementation |
| Token in the clone URL | Ends up in `.git/config` (QA-06) |
| Unscoped `http.extraHeader` or `-c` on the command line | Sent to any host / visible in the process list |
| Custom credential helper (RepOps re-invoked by `git`) | Avoids the token in the environment, but more moving parts. Reconsider if PoC-3 finds an issue with env injection |

## Consequences

- Prerequisite: `git` ≥ 2.32 on the user's machine.
- The token is in the child's environment for the duration of the clone, readable by same-user processes. This is accepted (ADR-0004 threat model).
- LFS objects are not downloaded and no LFS quota is used (BR-08, TQ-4).
- The leak test needs an authenticated local smart-HTTP server (QA-A02, [test strategy](../test-strategy.md)).

## References

- [git-config ENVIRONMENT (GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM, GIT_CONFIG_COUNT)](https://git-scm.com/docs/git-config#ENVIRONMENT) · [git (GIT_ALLOW_PROTOCOL, trace variables)](https://git-scm.com/docs/git) · [git-clone](https://git-scm.com/docs/git-clone) · [git-ls-remote](https://git-scm.com/docs/git-ls-remote)
- [QA review](../../qa/architecture-review-mvp.md) QA-A01, QA-A02, QA-A03, QA-A05, QA-A08, QA-A13
