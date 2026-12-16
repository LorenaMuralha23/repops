# ADR-0006: Local Copy via System `git`: Isolated Bare Clone, Verify, Then Rename

- **Status:** Accepted (D-022, D-023), 2026-12-05. The exact isolation settings (Decision item 3) are mandatory (D-022, QA-A01) and will be **confirmed by PoC-3** before implementation. **PoC-3 done (2026-12-05):** Windows TLS backend accepted (D-029); other changes from the [PoC-3 outcome](#poc-3-outcome-2026-12-05): items (a)–(c) Accepted (D-030); (d) Accepted (D-029); (e) measured in PoC-4 (2026-12-06): `--bare` instead of `--mirror` **Accepted (D-032)**, see the [PoC-4 measurement](#poc-4-measurement-2026-12-06). Title and item 2 updated accordingly (was "bare mirror"). **D-034 (2026-12-06):** item 6 path-length checks, item 7 classification by cause (401/403 split **Accepted, D-036**, with 403 scope probe and conservative unclassified outcome), and the [path-limit rationale](#windows-path-limit-rationale-d-0341). **D-035:** path limit counted in UTF-8 bytes (conservative policy); `LC_ALL=C` and empty `LANGUAGE` added to item 3.
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

FR-24, BR-10 and BR-08 require a bare clone with all branches and tags (amended from "bare mirror" by D-032), verified against the remote, then renamed from a temporary folder (D-023). NFR-01 forbids the token in any local file. BR-17 requires the refs to be re-checked before deletion. BR-18 requires a stop on a rejected credential. The child `git` process inherits the user's global and system configuration, which could redirect the authenticated request to another host (QA-A01).

## Decision

1. Use the user's **system `git`, minimum 2.32** (needed for `GIT_CONFIG_GLOBAL`). Check the version once per run, before any copy, with a clear error.
2. **Copy** (D-032): `git clone --bare https://github.com/<full_name>.git <tmp>`. The URL is built **only from the revalidated `full_name`** (never from user input). A bare clone fetches `refs/heads/*` and `refs/tags/*` only, no `refs/pull/*`. Verification scope stays heads and tags (BR-10). Restore: `git clone <copy> <folder>`; re-publish: `push --all` then `push --tags` (BR-08, FR-29). *Originally `--mirror`; replaced after the PoC-4 size measurement below.*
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
   | `LC_ALL=C`, `LANGUAGE` set empty (**Accepted, D-035**, QA-A27) | Keeps git's error messages untranslated and stable, so the stderr classification of 401 vs 403 in item 7 works under any user locale. Ref names and paths are bytes to git, so ref verification (item 4) is unaffected |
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
   | Windows, **preventive check** at folder validation (D-034(1), BR-09, FR-21) | Before confirmation: the temp path `<folder>/<longest selected name>.repops-incomplete` must be within the limit, counted in UTF-8 bytes (D-035; [path limit](#windows-path-limit-rationale-d-0341)). Over the limit → folder refused as unusable, nothing copied or deleted, exit `1`. At exactly the limit → accepted. **Not a guarantee** (see below) |
   | Windows, **per-repository check** at copy time (D-034(1), BR-10, FR-26) | Just before each clone, that repository's temp path is checked again. Over the limit → copy refused before any `git` process starts: `failed` "local copy failed", not deleted, the batch continues (BR-11) |
   | Windows, path-length failure **during** the copy (e.g. git's own paths inside the copy) | Treated like any other copy error: `failed` "local copy failed", not deleted, leftover temp folder reported as incomplete, the batch continues (BR-10, BR-11) |

   **Path containment** (QA-A08): the resolved temp and target paths must be direct children of the destination folder, otherwise fail.
7. **Typed errors** (QA-A05; amended by D-034(5) and **D-036**; BR-10, BR-17, BR-18, FR-34, FR-36). Errors are classified **by cause**, the same as API errors (ADR-0005). The classifier never assumes that a failure is a 401 or a 403.

   **7a. Classes.** One class per git failure, decided in this order. The first match wins. "Both 401 and 403 patterns" counts as ambiguous.

   | Class | How it is recognized | Executor action |
   |---|---|---|
   | RepOps pre-check (path too long, reserved name, folder rules; item 6) | RepOps' own check, before any `git` process | `failed` "local copy failed", detail names the check. Batch continues |
   | `CredentialRejected` (HTTP 401) | 401 pattern only (7b) | BR-18: batch stops, "credential rejected" |
   | `RemoteForbidden` (HTTP 403) | 403 pattern only (7b) | Run the 7c probe. It decides between repository-specific and global |
   | `RemoteNotFound` (HTTP 404) | `repository '<url>' not found` | That repository only. Copy: `failed` "local copy failed", detail "remote authorization refused (repository not found or not accessible)". Pre-delete check: `failed` "revalidation could not be completed", same detail |
   | `LocalFileSystem` | Known local-error patterns: `No space left on device`, `Filename too long`, `Permission denied` / `unable to create` / `could not create` **with a local path** (under the temp folder), or RepOps' own failed rename (item 6) | That repository only: `failed` "local copy failed", detail "local file system error: <sanitized text>". Batch continues |
   | `Network` | `Could not resolve host`, `Failed to connect`, `Connection timed out`, `SSL`/`schannel` errors, `RPC failed` without an HTTP status, `early EOF` | That repository only: copy → "local copy failed"; pre-delete check → "revalidation could not be completed"; detail "network error: <sanitized text>" |
   | **`Unclassified`** | Anything else, including no stderr, both 401 and 403 patterns, a git crash, a process kill not requested by RepOps, or an unexpected exit code | **Conservative (D-036):** never delete, never `succeeded`. That repository only: copy → "local copy failed"; pre-delete check → "revalidation could not be completed"; detail "unclassified git failure: <sanitized last stderr lines>". Batch continues (7d) |

   *Amended by D-066 (2026-12-10):* the `Network` row also recognizes git's `Empty reply from server` (a connection closed before any response; observed with git 2.54.0.windows.1 in the UC-05 step zero, [validation](../../qa/validation-uc-05-step0.md)); the pattern test records the git version (D-036 safeguard 3).

   The report keeps the **specific cause** as the detail, even when the outcome reason is the same "local copy failed" (D-036(b)). A remote refusal ("remote authorization refused ...") is never shown as, or merged with, a local file-system failure ("local file system error ...").

   **7b. Text patterns.** `git` exits `128` in all of these cases, so the exit code carries no cause. The HTTP status is not exposed in a structured way: the `https` remote helper (`git-remote-https`) only reports it in stderr text. `GIT_TRACE_CURL`, `GIT_CURL_VERBOSE` and other trace variables would show the status, but they also dump request headers including the token, so they stay **forbidden** (item 3, NFR-01). The child runs with `LC_ALL=C` and an empty `LANGUAGE` (item 3, D-035), so the text is not translated.

   | Pattern (git 2.54, isolated environment, `GIT_TERMINAL_PROMPT=0`, no credential helper) | Meaning |
   |---|---|
   | `could not read Username for '<url>': terminal prompts disabled` (also `Authentication failed`, `returned error: 401`) | 401 |
   | `The requested URL returned error: 403` (first request) or `RPC failed; HTTP 403` (later request) | 403 |
   | `repository '<url>' not found` | 404 |

   Lines starting with `remote:` are server-supplied text. They are kept only as sanitized detail and never matched for classification. (In the local experiment, a 403 body containing "Permission denied" arrived as a `remote:` line, and it must not be read as a local file-system error.) The patterns are a versioned table in the adapter. Each pattern test records the `git --version` it ran with (D-036 safeguard 3).

   **7c. Is a 403 repository-specific or global?** *DEV design under D-036; product-visible parts listed below for the PO and owner.* *Product-visible parts approved by D-037. The same `GET /user` probe also runs for every non-rate-limit **API** 403, so BR-18 applies wherever the failure is seen (ADR-0005 item 4a).* A git 403 alone cannot say whether only this repository is refused, or whether the credential or account is restricted. On a git 403, RepOps therefore makes **read-only** API probes (ADR-0005 item 2), at most two requests, never retried, no change request:

   | Step | Result | Classification and action |
   |---|---|---|
   | 1. `GET /user` | 401 | Global: `CredentialRejected`, BR-18 stop |
   | | 403/429 rate limit | Global: `RateLimited`, BR-18 stop |
   | | 403 not rate limit (e.g. suspended account, credential-level restriction) | **Global restriction:** stop the batch like BR-18, reason "access restricted by GitHub" with sanitized detail |
   | | 200, but `X-OAuth-Scopes` lacks a scope this operation needs (`repo`; `delete_repo` for a deletion) | **Global:** stop the batch like BR-18, reason "insufficient permission" (FR-31), detail "a required permission was removed" |
   | | Network error, 5xx, unparseable | Ambiguous: go to the conservative outcome (last row) |
   | 2. `GET /repos/{owner}/{repo}` (the ADR-0005 revalidation call, compared with the snapshot) | 403 with an `X-GitHub-SSO` header | **Global (SSO):** stop like BR-18, reason "access restricted by GitHub", detail "single sign-on authorization required". Not expected for owned repositories in the MVP, but cheap to recognize |
   | | `mismatch` (301, 404, changed data) | That repository only: `failed` "changed since preview" (BR-17) |
   | | `match` (API allows access, git refused) | **Repository-specific:** that repository only. Copy → `failed` "local copy failed"; pre-delete check → `failed` "revalidation could not be completed". Detail "remote authorization refused (HTTP 403): <sanitized git and GitHub message>". Batch continues |
   | | Any other 4xx/5xx, network error, unparseable | Ambiguous: conservative outcome |
   | Conservative outcome (ambiguous probe) | — | Treated as `Unclassified` (7a): that repository only, never deleted, detail "remote authorization refused (HTTP 403); cause could not be determined". Batch continues. A global cause that was missed is re-checked at the next repository's revalidation. There, a 401 or a rate limit stops the batch directly, and a non-rate-limit 403 runs the same classification (ADR-0005 item 4a) |

   The probes are read-only checks like those of BR-17/BR-20, not retries (FR-35). Testable: each row is one stub scenario (test strategy).

   **7d. Repeated unclassified failures do not stop the batch** (DEV design, D-036). Reasons:
   - **Safety:** an `Unclassified` result never deletes and never counts as success, so continuing cannot cause an irreversible change.
   - **Coverage:** each repository starts with an API revalidation. It stops the batch directly on a 401 or a rate limit, and on a non-rate-limit 403 it runs the ADR-0005 item 4a probe, which stops the batch on a global restriction or a removed permission (BR-18). An account-level cause is therefore caught at the next repository, whatever git printed.
   - **Simplicity:** a "stop after N unclassified failures" counter would be a heuristic with an arbitrary N, and a new product-visible stop reason. It is not proposed. If the owner wants it, it is a new decision.

   **Product-visible items for the PO and owner** (D-036: new product-visible behavior returns to the owner; **approved by D-037** and mirrored by the PO in BR-11, BR-18 and FR-31):
   - Detail texts under existing reasons: "remote authorization refused (HTTP 403)", "remote authorization refused (repository not found or not accessible)", "remote authorization refused (HTTP 403); cause could not be determined", "local file system error", "network error", "unclassified git failure".
   - New batch-stop reason "access restricted by GitHub" for a global 403 (BR-18 extension, allowed in principle by D-036(b)).
   - Batch stop with the existing reason "insufficient permission" when a required scope disappears mid-batch (BR-18 extension).
   - Read-only probes after a git 403 (a BR-11 "not a retry" mention, like BR-17/BR-20).
   - No batch stop on repeated unclassified failures (7d).

   **7e. Evidence** (2026-12-06, DEV local experiment on Windows, git 2.54.0.windows.1, local TLS server returning fixed statuses, same isolation and Basic header as production; throwaway code in the session scratchpad, not in the repository):
   - For `ls-remote --heads --tags` and `clone --bare`, a 401 always produced the "could not read Username ... terminal prompts disabled" line. This was true on the first request (with or without `WWW-Authenticate`) and on the later `git-upload-pack` POST.
   - A 403 always produced the "returned error: 403" or "RPC failed; HTTP 403" line, plus the server body as `remote: ...`.
   - A 404 produced "repository ... not found".
   - With a `pt_BR` locale this Git for Windows build printed English anyway, so the locale case is not proven.
   - The 403 scope probe (7c) and the local file-system and network patterns are **not measured yet**. They are design, to be confirmed by the tests.

   **Accepted (D-036), with QA's three safeguards** (test strategy):
   1. A translated-locale test on Linux CI, with a git build that ships translations and e.g. `LANG=de_DE.UTF-8`.
   2. One read-only live check on the machine account: `ls-remote` with an invalid token, to confirm the 401 pattern on github.com. It **needs owner approval before it runs**.
   3. The git version is recorded in every pattern test, and the tests rerun when the minimum or CI git version changes.

   If a safeguard test shows the split is unreliable on a platform, that platform falls back to stopping the batch on any git 401 or 403 pattern (BR-18). DEV reports it to the owner.

   `git` stderr is wrapped as raw text and sanitized for display. *History: until 2026-12-06 this item mapped 401 and 403 together to `CredentialRejected`, and the PoC-3 spike did the same. D-034(5) split them; D-036 accepted the split and added 7a–7d.*
8. **Interruption.** On cancellation the `git` process is killed. The leftover temp folder is reported as incomplete (BR-19).

   *Amendments by UC-05 (D-065, plan D-11; **Implemented** in UC-05 slices 4 and 5, QA-validated on Windows, where they ran; Linux and macOS compiled and vetted only (D-025); except where marked; the plan's sections are the detail):*
   - **Item 1 and the order of the checks (D-067):** in `Copy`, the name and entry pre-checks run before the git check, so a pre-check failure starts no git process.
   - **Item 2:** the clone is `git clone --bare --quiet -- <url> <temp>` into an **empty folder that RepOps created** (git accepts an existing empty directory).
   - **Item 3, stall and size settings (plan D-5):** `http.lowSpeedLimit=1` and `http.lowSpeedTime=300` (production; less than 1 byte per second for 300 s fails as a network error; tests use a few seconds through `Options.LowSpeedTime`); standard error is captured up to 1 MiB, keeping the last bytes; a reference list is read **completely** up to 64 MiB, and a list over the cap is a failure, never a truncation; `ls-remote` has an overall limit of 120 s, `for-each-ref` 60 s and `git --version` 30 s; a limit of RepOps' own is never "interrupted".
   - **Item 4, strict reference lists (QA-P5-2):** both reference lists are read completely and **parsed strictly** (exact `<oid><separator><refname>` lines, one hash length in both lists, refnames under `refs/heads/` or `refs/tags/`, no duplicate); any unexpected line, a duplicate, mixed hash lengths, a list over the cap or a non-zero exit fails closed (`unclassified`), never a match.
   - **Item 6, no-replace rename (QA-P5-1):** the rename **never replaces an existing entry**. Right before it, the target is checked again: missing, a plain empty directory (removed by a **directory-only** removal that fails if anything appeared), or anything else, which fails "target changed during the copy" with nothing renamed and nothing removed. The rename itself is a no-replace move per system (Windows `MoveFileEx` without the replace flag, Linux `renameat2` with `RENAME_NOREPLACE`, macOS `renamex_np` with `RENAME_EXCL`, where a file system without support fails the copy closed); on Linux only, a file system without support falls back to a plain `rename(2)` after the re-check (an accepted residual risk: it can replace an empty directory that appears in that instant). The table row "Target exists and empty: remove it, then rename" is read with this directory-only removal. Nothing can fail after the rename.
   - **Item 7a, "a process kill not requested by RepOps":** this row applies only when the parent context was **not** done. If the context was done when git ended, whatever ended it, the result is "interrupted" (UC-05 spec §4.10 item 4); "interrupted" is never network, local or unclassified.
   - **Item 8, process mechanics (plan D-4):** Windows: git starts with `CREATE_NO_WINDOW` (its own hidden console, so the console events of the user's terminal do not reach it) and `CREATE_SUSPENDED`, is assigned to a new job object with kill-on-close before its thread is resumed, and the whole tree is ended with `TerminateJobObject`; Linux and macOS: own process group, ended with `kill(-pgid, SIGKILL)`, and on Linux `Pdeathsig`. RepOps killed or its window closed: on Windows the job handle closes with the process and the system ends the tree (step zero Z-1), except in the short window between the creation of a suspended git and its assignment to the job (see the next point); on Unix a SIGKILL of RepOps leaves the group.
   - **D-069 (1), QA-S7-1 (owner decision, 2026-12-16):** that window on Windows is a known limitation (a hard kill of RepOps in it leaves a suspended git, with the token in its environment, that never runs by itself; reproduced by QA in 10 of 260 random kills in a tight loop of git starts). The mitigation, **Implemented in UC-05 slice 8, validated by QA offline on Windows only**: `cmd/repops` calls `cli.KillChildrenOnExit()` first thing, which assigns RepOps itself to a kill-on-close job object (Windows 8 and later nest it under any job the process already has), so a git is in that job from its creation and the system ends it when RepOps ends, however RepOps ends. Best effort: if the assignment fails, RepOps goes on without it, and the window remains. The copier's own per-process job nests under this one; console events and `TerminateJobObject` behave as before.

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
| (c) | **Windows path limit:** with Git for Windows 2.54 the https remote helper fails (`'$GIT_DIR' too big`) when the repository path exceeds **220 characters** (220 OK, 221 fails), even with `core.longpaths=true`. Set `core.longpaths=true` (needed between about 205 and 220 characters) and check the temp-folder path length **before cloning**. *Placement superseded by D-034(1):* a preventive folder check before confirmation (BR-09, FR-21) plus a per-repository check at copy time (`failed` "local copy failed", not deleted, the batch continues; BR-10, FR-26). See item 6. Unit: UTF-8 bytes (D-035). The limit is version-specific: keep it as a constant with a test, and re-measure when the minimum git version changes. Rationale and revalidation: [Windows path limit](#windows-path-limit-rationale-d-0341) | **Accepted (D-030)**; check placement per D-034(1) |
| (d) | **Windows TLS backend:** `http.sslBackend=schannel` set explicitly (see item 3 table). Tests use `http.schannelUseSSLCAInfo=true` with a test CA (verified in phase A) | **Accepted (D-029)**; not yet exercised against github.com |
| (e) | **`--mirror` vs `--bare`:** not measured in PoC-3 (the phase-B `sizecheck` was interrupted). **Measured in PoC-4**, see below | Accepted (D-032): `--bare` |

Other observations: on this Windows 11 machine `os.Mkdir("CON")` succeeds, so FR-26 relies on RepOps' own name check. curl did not forward even an unscoped header to a cross-port redirect target, but `http.followRedirects=false` remains the guarantee. Git stderr shown to users should keep the end of long lines, where the reason appears with long paths.

## PoC-4 Measurement (2026-12-06)

Evidence: [PoC-4 phase B](../poc-plan.md#poc-4-results-phase-b). Anonymous, read-only clones of public repositories with the isolated environment (item 3, schannel), git 2.54.0.windows.1, spike `spikes/poc4-github-constraints/` (`sizecheck`).

| Repository | Advertised refs | `--bare` | `--mirror` | Ratio |
|---|---|---|---|---|
| `octocat/Spoon-Knife` | heads 3, tags 0, **`refs/pull/*` 65,000** | 30.7 KiB, 0.8 s | **1.96 GiB, 3 min 11 s** | about 66,842× |
| `spf13/cobra` | heads 8, tags 29, `refs/pull/*` 1,683 | 2.23 MiB, 1.1 s (all 8 heads and 29 tags) | 14.21 MiB, 2.6 s | 6.37× |

**Finding (Validated):** `--mirror` downloads every pull-request ref and the objects behind it. Neither the user nor BR-10 needs that content. On a repository that receives many pull requests, a 30 KiB repository becomes a 2 GiB, three-minute copy. Size, time and disk-full risk then depend on other people's pull requests, not on the repository's own branches and tags.

**Accepted (D-032), 2026-12-06** (changes item 2 and D-022's "bare mirror (all refs)" wording):

1. **Copy with `git clone --bare https://github.com/<full_name>.git <tmp>`** instead of `--mirror`. A bare clone fetches `refs/heads/*` and `refs/tags/*` only. That is exactly D-019 / FR-24 ("all branches and tags"), and it is what BR-10 verifies (item 4, unchanged). `spf13/cobra` showed every advertised head and tag present in the bare copy.
2. Alternative, if an explicit refspec is preferred: `git init --bare <tmp>` + `git fetch --no-tags https://github.com/<full_name>.git "+refs/heads/*:refs/heads/*" "+refs/tags/*:refs/tags/*"`. Same content, one more process, and no reliance on clone defaults. DEV prefers option 1, because item 4's verification already fails closed if any head or tag were missing.
3. All other items are unchanged: isolation (item 3), verification and pre-delete check (items 4–5), temp folder and rename (item 6). Only the clone mode changes.
4. **Restore instructions (BR-08)** stay the same: `git clone "<copy>" <new-folder>` gives a working copy with all branches (as remote-tracking branches) and tags, as PoC-3 verified for the mirror (not re-tested with a `--bare` copy; it is standard git behavior, to be covered by the implementation tests). A bare clone differs from a mirror only in config (`remote.origin.fetch` and `mirror` are not set) and in not having `refs/pull/*`. Neither matters for restoring. To push the copy to a new remote: `git -C "<copy>" push --all <url>` and `git -C "<copy>" push --tags <url>` (instead of `push --mirror`).
5. D-022's "bare mirror (all refs)" is now "bare clone of all branches and tags" (D-032). The PO updated FR-24, FR-29, BR-08 and BR-10 (bare clone; restore and re-publish text).

## Windows Path Limit: Rationale (D-034(1))

Requested by the owner with D-034(1). Applies to the limit accepted in D-030(c) and used by BR-09, BR-10, FR-21 and FR-26.

**What it bounds.** The length of the **temporary copy folder path**, `<folder>\<repo-name>.repops-incomplete`. For a bare clone this folder *is* the repository's `$GIT_DIR`. `git clone` starts the `https` remote helper (`git-remote-https`) with that `$GIT_DIR`. With Git for Windows 2.54 the helper aborts when the path is longer than 220 characters (`fatal: '$GIT_DIR' too big`, then `fatal: remote helper 'https' aborted session`). The limit does **not** bound file paths inside the copy: those can go past Windows' 260-character `MAX_PATH` when `core.longpaths=true` is set. *Why the helper stops at 220 is not verified in git's source. DEV's Hypothesis: an internal buffer sized from `MAX_PATH` (260), less the room git keeps for names it appends to `$GIT_DIR`.*

**How it was measured (Validated, local only).**

| When | Method | Result |
|---|---|---|
| PoC-3 phase A, 2026-12-05 (`spikes/poc3-local-copy/folders_test.go`) | Windows 11, git 2.54.0.windows.1, local TLS `git http-backend`, production isolation, `core.longpaths=true`. Destination folders built so the absolute temp path was exactly N characters (ASCII only). `clone --mirror` at N = 220, and at N = 221 with RepOps' pre-check bypassed | 220: clone succeeded, and the longest file path in the copy was over 260. 221: git failed with `'$GIT_DIR' too big`. Same 220-character path with `core.longpaths=false`: failed, which shows the setting is needed (between about 205 and 220 characters). 221 and 375 with the pre-check on: refused before any `git` process |
| DEV re-check, 2026-12-06 (scratchpad experiment, not in the repository) | Same setup with **`clone --bare`** (D-032), N = 100, 200, 220, 221 | 100, 200 and 220 succeeded; 221 failed with the same message. The limit is the same for `--bare` |

It was not measured on github.com. The live PoC-3 clones used short paths.

**Why it can differ elsewhere.**
- It comes from git's code, not from Windows itself, so another Git for Windows version may move it.
- Different `core.longpaths` handling or a different build (e.g. MSYS2 or Cygwin git) can also change it.
- Windows' `LongPathsEnabled` setting is not expected to help, because the check is inside git. *Not tested.*
- Non-ASCII paths are not measured (the measurements above are ASCII only, where every count is the same).

**Unit: UTF-8 bytes of the absolute temp path (D-035, QA-A26).** This is a **conservative RepOps policy**, not an exact model of the Windows path limit. The Windows Unicode APIs count UTF-16 code units (`MAX_PATH` 260, or about 32,767 with long paths), and the 220 value is git's own limit, not a Windows one. It is conservative because, for every character, the UTF-8 byte count is at least the UTF-16 unit count: 1 = 1 for ASCII, 2 or 3 bytes vs 1 unit for other BMP characters, and 4 bytes vs 2 units outside the BMP. So a path within 220 UTF-8 bytes is within 220 under either count. Git for Windows handles paths internally as UTF-8, so if its check counts bytes, this rule is exact; if it counts UTF-16 units, the rule is stricter than needed. The cost: a destination with non-ASCII characters may be refused somewhat before git's real limit. It is never accepted above it. If a later non-ASCII measurement shows that git counts UTF-16 units, relaxing the rule is a DEV proposal for the owner.
- macOS and Linux are not affected by this Windows-specific limit (not measured; `PATH_MAX` there is 1024/4096).

**How it is revalidated.** The limit is a named constant with a boundary test that runs on Windows CI ([test strategy](../test-strategy.md)):
- at the limit, the clone succeeds;
- at limit + 1, with RepOps' pre-check bypassed, git must fail. If git succeeds, the constant is too strict and the test fails.

The test runs again whenever the minimum supported git version, or the git version on the Windows CI runner, changes. A changed boundary is a DEV finding that goes to the owner, because the number is quoted by BR-09/FR-21 through this ADR.

**Limits of the preventive check (D-034(1)).** The folder-level check (BR-09, FR-21) uses the longest selected repository name. That bounds `$GIT_DIR`, but **not** every path git creates inside the copy: loose ref files (`refs/heads/<long/branch/name>`, `refs/tags/...`), lock files, and pack and index files under `objects/pack/`. A copy can therefore still fail during execution. Such a failure is per repository: `failed` "local copy failed", not deleted, and the batch continues (BR-10, BR-11; item 6 table). What was actually observed:
- In the 2026-12-06 re-check, the source repository also had a 182-character branch name (three nested levels) and a 150-character annotated tag. At 220 characters the bare clone **succeeded**, both refs were written to `packed-refs` only (no loose ref file), and the longest path in the copy was 284 characters.
- So with git 2.54 a long ref name did **not** trigger a failure at clone time. The failure path is still required and tested. Other git versions or ref backends (e.g. reftable), or a clone that writes loose refs, may behave differently. *Not tested.*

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
