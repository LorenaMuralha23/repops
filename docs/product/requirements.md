# Requirements: MVP (Bulk Cleanup)

> **Status: Approved requirement (D-021, 2026-12-05); amended by D-022/D-023** (product outcomes of the Architecture phase, owner-approved). Amended items say so in their source column. Scope: UC-01..UC-06 only ([mvp.md](mvp.md), D-017, D-018, D-019, D-020). Business rules: [business-rules.md](business-rules.md). QA review: [spec-review-mvp.md](../qa/spec-review-mvp.md). Interaction behavior is described here; CLI commands and syntax, stack and architecture belong to DEV. Per-feature specs under `docs/specs/` come after approval. IDs are kept stable across revisions; new requirements are appended.

## Functional requirements

### UC-01: Connect GitHub account

| ID | Requirement | Verification (observable) | Source |
|---|---|---|---|
| FR-01 | The user can connect RepOps to their own GitHub account | After connecting, RepOps shows the authenticated GitHub login | B3-1 |
| FR-02 | RepOps validates the credential when connecting | An invalid or expired credential produces an error stating the credential was rejected. No connection is recorded | B3-1, NFR-04 |
| FR-03 | Repository operations require a connected account | With no valid connection, any listing or bulk operation fails before contacting any repository, with a message explaining how to connect | NFR-04 |
| FR-04 | RepOps tells the user which GitHub permissions each operation needs and why | Permission information shown at connection time and when the delete permission is requested (FR-33) | H-11, QA-07 |
| FR-32 | The user can **log out**. RepOps deletes the token it stored locally and shows the link to GitHub's authorized-applications settings, where the user can revoke the token. RepOps cannot revoke the token on GitHub itself, and the message says so | After logout, a listing fails per FR-03, no credential stored by RepOps remains on the machine, and the output contains the revocation link and the "not revoked on GitHub" notice | D-019. **Amended by D-023** |
| FR-33 | **Least privilege:** listing and visibility changes work without the delete permission. The delete permission is requested **only the first time the user starts a deletion**, with an explanation; declining cancels the deletion with no changes. When granted permissions can be detected, RepOps checks them **before the preview** and stops before any copy or change if they are insufficient | With a credential lacking delete permission: listing and visibility change succeed; starting a deletion triggers the request; declining leaves every repository and folder unchanged | D-019, QA-07. Feasible via OAuth device flow with classic scopes: `repo` at connect, `delete_repo` on first delete, scopes checked before the preview (TQ-2, D-022) |

### UC-02: List repositories

| ID | Requirement | Verification (observable) | Source |
|---|---|---|---|
| FR-05 | RepOps lists **all** repositories owned by the authenticated user: public and private, forks and non-forks, archived and non-archived | With ≥150 owned repositories (crossing a page boundary), the list count equals the owned-repository count reported by the GitHub API for the authenticated user (public + owned private) | F-1, BR-01, QA-15, QA-16 |
| FR-40 | If listing fails partway (e.g. rate limit or network error on a later page), RepOps ends with an error naming the cause. It never shows a partial list or starts the selection step | Fixture failing on page 2 of 2: error message, no list, no selection step, "failure" exit status | QA-25 |
| FR-06 | Each entry shows: name, visibility, description (or "no description"), date of last push as `YYYY-MM-DD` in the user's local time zone, fork indicator, archived indicator, **README-present indicator**. A README is present when the repository root (default branch) contains a file named `README` with any extension or none, case-insensitive (e.g. `README.md`, `readme.txt`, `Readme`) | Each field is present for each entry, and values match the GitHub API data for a known fixture. README fixtures: `README.md`, `readme.rst`, `README` at the root → present; only `docs/README.md` or no README → absent | B2-1, B2-4, H-6, D-019, QA-16. **Amended by D-023** (definition; no longer conditional) |
| FR-07 | Repositories not owned by the user (organization or collaborator) are not listed | A known collaborator or organization repository is absent | BR-01 |
| FR-08 | An account with no owned repositories shows "no repositories found", and no selection step starts | Observed message; the process ends with the "success" exit status | NFR-04 |

### UC-03: Select repositories

| ID | Requirement | Verification (observable) | Source |
|---|---|---|---|
| FR-09 | The user selects one or more repositories interactively from the list, toggling each item. Nothing is pre-selected. There is no "select all" | At first display the selected count is 0. Each toggle changes the count by 1 | B2-3, BR-02 |
| FR-10 | The user can filter the list by name, using a case-insensitive substring match on the repository name. If nothing matches, RepOps shows "no repositories match", and the selection and counter stay unchanged | Filter "calc" shows `Calculator` and `my-calc`, hides `clock`. Filter "zzz" shows the message, and the counter is unchanged | D-018, QA-10 |
| FR-11 | Selections are kept when the filter changes or is cleared. The filter never selects or deselects | Select A, filter to hide A, clear the filter: A is still selected | BR-02 |
| FR-12 | The number of selected repositories is always visible during selection | Observed counter | Suggestion (kept per QA opinion) |
| FR-13 | The user cannot continue with an empty selection. RepOps shows a message and stays in the selection step | Continuing with 0 selected: message shown, still in selection, no preview | BR-02, QA-11 |
| FR-14 | The user can cancel at any point before confirmation, and nothing changes | After cancellation, no repository changed on GitHub and no local folder was created | BR-04 |

### UC-04: Change visibility (both directions)

| ID | Requirement | Verification (observable) | Source |
|---|---|---|---|
| FR-15 | The user chooses the target visibility: **public** or **private** | Both options available | D-018 |
| FR-16 | Before execution, RepOps shows the preview defined in BR-03, with BR-06 (to private) or BR-07 (to public) | Preview contents match BR-03, and every eligible repository is listed with no truncation | BR-03, BR-06, BR-07 |
| FR-17 | Repositories already in the target visibility, and **forks**, are shown as skipped with their reason and not processed (BR-13) | Selecting one public, one private and one fork repository with target "private" gives 1 eligible, 1 skipped "already private" and 1 skipped "fork: visibility cannot be changed" | BR-13 (Suggestion), QA-18. **Amended by D-023** (forks) |
| FR-18 | Confirmation per BR-04: **make public** requires typing the number of eligible repositories; **make private** requires `y`/`yes`. Empty or any other input cancels | Make public, 3 eligible: "3" proceeds; "2", "yes" or empty cancels with no changes. Make private: "Y" proceeds; empty or "n" cancels | BR-04, D-019, QA-02 |
| FR-19 | Each eligible repository's visibility is changed on GitHub | After execution, GitHub shows the target visibility for each `succeeded` repository | P-7 |

### UC-05: Delete repositories

| ID | Requirement | Verification (observable) | Source |
|---|---|---|---|
| FR-20 | Before deletion, the user chooses once for the batch: "keep a local copy" (with a destination folder) or "delete completely" | One choice per batch; the folder is requested only for "keep a local copy" | BR-09, D-018 |
| FR-21 | The destination folder is validated before confirmation and before any copy or deletion | An unwritable folder produces an error; nothing is copied or deleted | BR-09 |
| FR-22 | Before execution, RepOps shows the preview defined in BR-03, with BR-08 and BR-12 warnings where applicable | Preview contents match BR-03, with no truncation | BR-03, BR-08, BR-12 |
| FR-23 | Confirmation per BR-04 and BR-05: the user types the number of eligible repositories, after a message stating the action is permanent | 4 eligible: "4" proceeds; "3", "yes" or empty cancels with no changes. The message contains the permanence statement | BR-04, BR-05, D-019, QA-02 |
| FR-24 | With "keep a local copy", each repository is copied as a **bare mirror** (all branches and tags with history) into a temporary folder, verified, then renamed to its own subfolder `<folder>/<repo-name>` (BR-10) | For each `succeeded` repository, `<folder>/<repo-name>` is a bare repository whose branch and tag references equal the remote ones (names and commit IDs) as captured before deletion, and no temporary folder remains | D-019, B3-3, BR-10, QA-05. **Amended by D-022** (bare mirror) **and D-023** (temporary folder) |
| FR-25 | A repository is deleted only after its copy succeeded (BR-10). A failed copy leaves the repository undeleted, with outcome `failed` "local copy failed" | Simulated copy failure for one of 3 repositories: it still exists on GitHub and is reported failed; the other 2 proceed | BR-10, BR-11 |
| FR-26 | Local folder cases: target subfolder **exists and is not empty**: copy fails (no overwrite), repository not deleted. Target subfolder **exists and is empty**: used. Repository name **not valid as a folder name** on the current OS (e.g. `CON`, `aux`, `nul` on Windows): copy fails, repository not deleted. **Disk full** mid-copy: copy fails, repository not deleted, leftover temporary folder reported as incomplete | One fixture per case, with the outcome and GitHub state observed as stated | BR-10, QA-14. Empty-folder and invalid-name handling: Suggestion. Amended by D-023 (temporary folder) |
| FR-27 | Each eligible repository is deleted on GitHub | After execution, each `succeeded` repository no longer exists on GitHub | P-7 |

### UC-06: Execution safety and result report

| ID | Requirement | Verification (observable) | Source |
|---|---|---|---|
| FR-28 | A per-repository failure does not stop processing of the rest (except a rejected credential or a reached rate limit, FR-36) | One forced failure in a 3-repository batch: the other 2 are processed | BR-11, D-018 |
| FR-29 | After a bulk operation, RepOps reports each selected repository's outcome (`succeeded`, `skipped`, `failed`, `not executed`, `unknown`), with a reason for every non-succeeded one. For deletion with copy, it shows the local copy path whenever a copy exists, including when the copy succeeded but the deletion failed, and explains how to restore a working copy from the bare mirror (BR-08) | One entry per selected repository; copy path present in the "copy ok, delete failed" fixture; restore instruction present when at least one copy exists | BR-14, QA-14. **Amended by D-022** (restore instruction) |
| FR-30 | The report ends with totals per outcome | Totals equal the per-repository entries | UC-06 |
| FR-31 | Failure reasons distinguish at least: insufficient permission, credential rejected, repository not found, changed since preview, revalidation could not be completed (BR-17 fail-closed), rate limit reached (with reset time when GitHub provides it), network error, local copy failed, other (GitHub's message, sanitized per NFR-08 and without credentials) | Each reason appears for its simulated failure | NFR-02, NFR-04, NFR-06, QA-12, QA-13, QA-18 |
| FR-34 | **Executed set = confirmed set**, with revalidation immediately before each action (BR-17). RepOps never processes a repository outside the confirmed set and never substitutes one | Mocked state changes between preview and execution, one per case: renamed; deleted and recreated with the same name (new identifier); transferred; visibility changed; for deletion with copy, a new commit pushed after the copy. Each affected repository is not processed and gets outcome `failed` "changed since preview" (or `skipped` per BR-13). No other repository is touched. **Fail-closed:** a revalidation read that errors (network error, server error, git error) → repository not processed, `failed` with the specific reason. A redirect response to a change request → not re-sent, `failed` "changed since preview" | QA-01, QA-21. **Amended by D-022** (QA-A03, TQ-1) |
| FR-35 | RepOps **never retries** a change request automatically | Mocked network failures: exactly one **change** request (visibility change or delete) per repository. Read-only checks required by BR-17/BR-20 are not retries | BR-11, QA-13, QA-23 |
| FR-36 | If the credential is rejected or a rate limit is reached mid-batch, RepOps follows BR-18: the repository that got the response is `failed` with that reason; no new repository starts; the remaining ones are `not executed` with the same reason (and the reset time for the rate limit, when available) | Credential revoked (mocked) on the 3rd of 5 repositories: 1–2 keep their outcomes, 3 is `failed` "credential rejected", 4–5 are untouched and `not executed`. Same fixture with a rate-limit response: reason "rate limit reached" plus reset time | BR-18, D-019, D-020, QA-12, QA-24 |
| FR-37 | On user interruption or terminal closure during execution, RepOps follows BR-19 | Interrupt during the copy of repository 2 of 3: repository 2 not deleted and its temporary folder reported incomplete; repository 3 `not executed`; report printed. Terminal closed at the same point: repositories 2 and 3 still exist on GitHub, a visibly incomplete temporary folder may remain, and no report is required | BR-19, QA-04. **Amended by D-023** (TQ-3) |
| FR-38 | Ambiguous results are resolved per BR-20 | Mocked timeout after a server-side success: outcome `succeeded` after state check. If the state check also fails: `unknown` "verify on GitHub" | BR-20, QA-03 |
| FR-39 | With 0 eligible repositories, RepOps follows BR-21 (no confirmation, no changes, "success" exit status) | All selected already private, target "private": preview with skipped list; no prompt; exit status "success" | BR-21, QA-09 |

## Non-functional requirements

| ID | Requirement | Verification | Source |
|---|---|---|---|
| NFR-01 | **Credential protection:** RepOps never displays, prints or logs credentials, and never writes them in plain text to any file it creates | After a full run including delete-with-copy, search the output, logs, RepOps-created files **and every local copy** (`.git/config`, remote URLs) for the credential value: none found | Hard rules, BR-15, QA-06 |
| NFR-02 | **No secrets in output:** error messages and reports never include credentials or authorization headers, even when relaying GitHub errors | Force authentication errors and inspect the output | Hard rules |
| NFR-03 | **Supported OS:** Windows, macOS and Linux | Main flows (FR-01..FR-40) pass on each OS | D-019 |
| NFR-04 | **Clear errors:** every error states what failed and, when known, what the user can do. Errors never appear only as stack traces | Review the messages for each reason in FR-31 | Hard rules, B2-6 |
| NFR-05 | **Exit status:** five mutually exclusive classes, assigned in this order: (1) **usage error** (code `2`): the invocation itself is invalid (e.g. unknown command or option), detected before anything else starts; (2) **cancelled** (code `4`): the user cancelled before any repository was processed (selection cancelled, confirmation declined or wrong, delete permission declined); (3) **failure** (code `1`): RepOps could not start (e.g. no connection, listing failed, unusable folder), or execution started and **no** repository ended `succeeded` while at least one ended `failed`, `not executed` or `unknown`; (4) **partial failure** (code `3`): at least one `succeeded` and at least one `failed`, `not executed` or `unknown`; (5) **success** (code `0`): every outcome is `succeeded` or `skipped`, including nothing to do (BR-21) and an empty account (FR-08). An **interruption during execution** is classified by the resulting outcomes (class 3 or 4), not as cancelled | One scenario per class (including an invalid invocation), plus all-failed, all-skipped and an interruption after the first success. Each maps to exactly one class and its code | Suggestion (kept per QA opinion), QA-09, QA-22. **Amended by D-023** (codes; usage error class) |
| NFR-06 | **Rate-limit awareness:** when a GitHub rate limit (primary or secondary) is hit, RepOps reports it with the reset time when available, stops starting new repositories (BR-18), never reports an unprocessed repository as `succeeded`, and does not retry (FR-35) | Simulated rate-limit response mid-batch: behavior per FR-36 | Reference analysis, D-020, QA-13 |
| NFR-07 | **Zero cost:** the MVP needs no paid service and no AI provider | The full MVP flow runs with only a GitHub account and no AI configuration | D-007, D-009, BR-16 |
| NFR-08 | **Untrusted text:** before display, all C0/C1 control characters (including ESC, CR, LF) and Unicode bidi/format controls in repository metadata and relayed GitHub messages are removed or shown as visible escapes. Each repository occupies exactly one list entry | Fixtures with ANSI escapes, `\n`, `\r` and U+202E in names and descriptions: no terminal effect, one entry per repository | Hard rules, QA-08 |
| NFR-09 | **Scale:** listing, filtering, preview and bulk operations work for at least 150 owned repositories | Test data with ≥150 repositories (crosses an API page boundary) | F-1, QA-15. Suggestion |
| NFR-10 | **Data destination:** in the MVP, RepOps sends repository data only to GitHub. Local copies are written only to the user-chosen folder | Network inspection during a full run shows no other destination | QA-19 |
| NFR-11 | **Interactive only:** the MVP has no non-interactive mode; every bulk operation goes through selection, preview and confirmation | No way to run a bulk operation without the confirmation step | D-019 |
| NFR-12 | **Language:** all user-facing messages are in English | Review of the message catalogue/output | D-019 |

## Out of MVP scope

Non-interactive or scripted execution (D-019), organization repositories, archive, description/topics editing, operation history, AI features (D-017).

## Resolved open questions

| ID | Resolution |
|---|---|
| RQ-1 | Windows, macOS, Linux (D-019) → NFR-03 |
| RQ-2 | Logout included (D-019) → FR-32 |
| RQ-3 | Interactive only (D-019) → NFR-11 |
| RQ-4 | All branches and tags (D-019) → FR-24, BR-10 |
| RQ-5 | English only (D-019) → NFR-12 |
| RQ-6 | Conditional on DEV confirming no significant API cost (D-019). Cost confirmed negligible; indicator included with a defined meaning (D-023) → FR-06 |
| BR-Q3 | Typed count for delete and make public (D-019) → BR-04 |
| BR-Q5 | A reached rate limit stops the batch like a rejected credential (D-020) → BR-18, FR-36, NFR-06 |

## Open questions

TQ-1..TQ-4, BR-Q1 and BR-Q2 (forks) were resolved in the Architecture phase (D-022/D-023). Outcomes are in [business-rules.md](business-rules.md#resolved-questions-architecture-phase-d-022d-023). Still open: BR-Q2 for archived repositories (PoC-4), see [business-rules.md](business-rules.md#open-questions).
