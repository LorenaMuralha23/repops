# Business Rules: MVP (Bulk Cleanup)

> **Status: Approved requirement (D-021, 2026-12-05); amended by D-022/D-023** (product outcomes of the Architecture phase, owner-approved). Amended rules say so in their source column. Scope: UC-01..UC-06 ([mvp.md](mvp.md), D-017, D-018, D-019, D-020). Rules apply regardless of interface (D-010). Functional requirements: [requirements.md](requirements.md). QA review: [spec-review-mvp.md](../qa/spec-review-mvp.md). Rule IDs are kept stable across revisions; new rules are appended.

## Terms

| Term | Meaning |
|---|---|
| Bulk operation | "Change visibility" or "Delete", applied to a selection of one or more repositories |
| Selection | The set of repositories the user explicitly marked in the current session |
| Preview | The screen shown after selection and before confirmation, listing exactly what will happen |
| Confirmed set | The eligible repositories listed in the preview the user confirmed, each identified by GitHub's stable repository identifier (BR-17) |
| Eligible / skipped | Eligible repositories will be processed. Skipped ones are in the selection but will not be processed, and the preview gives the reason |
| Outcome | Final result of one repository: `succeeded`, `skipped`, `failed`, `not executed` or `unknown` (BR-14) |

## Rules

| ID | Rule | Source |
|---|---|---|
| BR-01 | Only repositories **owned by the authenticated user** are listed, selectable and operated on. Organization repositories and repositories where the user is only a collaborator are excluded | B3-1, B3-2, Q-10 |
| BR-02 | A bulk operation requires a **non-empty, explicit selection**. Nothing is pre-selected. Applying or changing the name filter never selects or deselects repositories. There is no "select all" action in the MVP | B2-3, D-018, QA opinion on FR-11 |
| BR-03 | Every bulk operation shows a **preview before any change**. It lists: (a) the operation and, for visibility, the target; (b) **every** eligible repository by full name (`owner/name`), with no truncation; (c) every skipped repository with its reason; (d) applicable warnings (BR-06, BR-07, BR-08, BR-12); (e) for deletion, whether a local copy will be made and the destination folder. No repository is changed and no local copy is started before confirmation | B2-6, QA-15 |
| BR-04 | **Confirmation:** **Delete** and **make public** require the user to **type the number of eligible repositories** in the preview (decimal digits, surrounding whitespace ignored). **Make private** requires `y` or `yes` (case-insensitive). The default answer (empty input) is "no". Any other input, including a wrong number, **cancels**: nothing changes and the user is not prompted again | D-019, QA-02 |
| BR-05 | The deletion confirmation states that **deletion is permanent** and cannot be undone by RepOps (e.g. "Are you sure you want to continue? This action is permanent.") | B2-6 |
| BR-06 | When the target is **private**, the preview warns about GitHub's documented consequences of making a repository private (e.g. loss of stars and watchers, detached forks). It also warns that on GitHub Free, making a repository private **unpublishes its GitHub Pages site**, and that a custom domain left pointing to it can be taken over | Reference analysis. **Amended by D-023** (Pages) |
| BR-07 | When the target is **public**, the preview warns that **all current files and the entire commit history become publicly visible**, including secrets or personal data committed in the past. It also says that RepOps does not check for them, and that the exposure **cannot be undone**: making the repository private again does not remove forks, clones or caches made while it was public | D-018, QA-17. D-023: no secret scan in the MVP; this warning remains the safeguard (BR-Q1 resolved) |
| BR-08 | For deletion with a local copy, the preview warns that the copy is a **bare mirror** of the repository's git data (all branches and tags), not a working folder with files. It does **not** include issues, pull requests, releases, wiki, settings, Git LFS object contents or submodule contents. RepOps tells the user how to restore a working copy from it (e.g. `git clone <copy-path>`) | D-019, B3-3, QA-05. **Amended by D-022** (bare mirror). LFS excluded confirmed by TQ-4 |
| BR-09 | Before deletion, the user chooses **once for the whole batch** between "keep a local copy" and "delete completely". With "keep a local copy", the user provides a destination folder. RepOps validates it (exists or can be created, and is writable) **before the preview is confirmed and before any copy or deletion**. If the folder is unusable, nothing is copied or deleted | B3-3, D-018 |
| BR-10 | With "keep a local copy", a repository is deleted **only after its copy succeeded**. The copy is made into a **temporary folder** inside the destination and renamed to `<folder>/<repo-name>` only after verification. **Copy success** means the bare mirror clone finished without error, the local branch and tag references match the remote ones (same names and commit IDs, compared consistently on both sides), **and** the rename completed. For a repository with no commits, success means the clone finished without error and the remote has no references. Any other result (error, mismatch, interruption, full disk, unusable folder name) means the copy **failed**: the repository is **not deleted**, its outcome is `failed` with reason "local copy failed", and any leftover temporary folder is reported as incomplete. A leftover temporary folder is named so that it is visibly incomplete | D-019, QA-05, QA-14. **Amended by D-022** (bare mirror) **and D-023** (temporary folder then rename) |
| BR-11 | Repositories are processed **independently**. A per-repository failure does not stop the others (exceptions: rejected credential and rate limit, BR-18). Completed changes are not rolled back. **No change request is retried automatically** in the MVP. Read-only checks required by BR-17 and BR-20 are not retries | D-018, D-020, QA-13, QA-23 |
| BR-12 | When deleting a **private, non-fork** repository, the preview warns that GitHub also deletes its forks | Reference analysis |
| BR-13 | For a visibility change, these repositories are **skipped**, both in the preview and at revalidation (BR-17): (a) already in the target visibility, reason "already <visibility>"; (b) **forks**, reason "fork: visibility cannot be changed" (GitHub does not allow it). Skipped is not a failure. Forks can still be deleted. Archived repositories are attempted, and a refusal is reported as `failed` with GitHub's sanitized message, until verified (BR-Q2) | Suggestion. **Amended by D-023** (forks) |
| BR-14 | Every selected repository gets exactly one outcome: **succeeded**; **skipped** (with reason); **failed** (with reason); **not executed** (the batch stopped or was interrupted before it started, BR-18/BR-19); or **unknown**: the request was sent, the result could not be confirmed, and the user should verify on GitHub (BR-20) | UC-06, D-018, D-019, QA-03 |
| BR-15 | Credentials are never displayed, printed, logged, included in error messages or reports, or written to any file RepOps creates, including local copies (e.g. `.git/config`, remote URLs) | Hard rules, QA-06 |
| BR-16 | Bulk cleanup works without any AI provider configured | D-009, B4-1 |
| BR-17 | **Executed set = confirmed set.** RepOps processes exactly the confirmed repositories, identified by GitHub's stable repository identifier, not by name only. Nothing is added, replaced or re-resolved. **Immediately before** acting on each repository (before its copy and again before its deletion; before its visibility change), RepOps revalidates that: the identifier at that `owner/name` is the same; the user still owns it; it is still eligible; and, for deletion, its fork status and visibility still match what the preview warned about. For **deletion with a local copy**, the check before deletion also confirms that the remote branch and tag references still match the copy (no new commits, branches or tags since the copy). On mismatch the repository is not processed: outcome `failed`, reason "changed since preview" (or `skipped` per BR-13). **Fail-closed:** only a positive revalidation (everything matches) allows the action. If the check itself fails (network error, server error, git error), the repository is not processed: outcome `failed` with the specific reason, or BR-18 for a rejected credential or rate limit. Change requests **never follow redirects**: a redirect response means "changed since preview", and the request is not re-sent. RepOps **never substitutes** another repository. GitHub cannot address writes by identifier (TQ-1), so a residual window of milliseconds between revalidation and the write remains (accepted) | QA-01, QA-21. **Amended by D-022** (QA-A03 fail-closed; TQ-1 outcome) |
| BR-18 | **Batch-stopping failures:** if, during a batch, GitHub **rejects the credential** (invalid, expired or revoked) or a **rate limit** (primary or secondary) is reached, RepOps stops starting new repositories. The repository whose request got that response is `failed`, with reason "credential rejected" or "rate limit reached". If its local copy had already succeeded, the copy path is reported (FR-29). Repositories already finished keep their outcomes. All remaining ones are `not executed` with the same reason, plus, for the rate limit, the reset time when GitHub provides it | D-019, D-020, QA-12, QA-24 |
| BR-19 | **User interruption** (interrupt signal) during execution: no new repository is started; a repository whose copy has not succeeded is never deleted; results so far are reported, the rest as `not executed`; a partial copy folder is reported as incomplete, never as a valid copy. A GitHub request already sent is reported per BR-20 if its result cannot be confirmed. If the **terminal is closed** mid-batch, the same safety guarantees hold (no new repository started, never delete without a verified copy), but **no report can be shown**. A leftover temporary copy folder (BR-10) remains visibly incomplete | QA-04. **Amended by D-023** (TQ-3) |
| BR-20 | **Ambiguous result:** if a timeout or network error occurs after a change request was sent, RepOps checks the repository's actual state on GitHub. If the state shows the change applied, the outcome is `succeeded`; if not applied, `failed`. If the state cannot be determined, the outcome is `unknown` with "verify on GitHub" | QA-03 |
| BR-21 | When **no selected repository is eligible** (e.g. all already in the target visibility), RepOps shows the preview with the skipped list, asks for **no** confirmation, changes nothing, and ends with the "success" exit status (NFR-05) | QA-09 |

## PO notes on QA findings

- **QA-01:** BR-17 revalidates at the last moment. TQ-1 confirmed that GitHub writes can only be addressed by `owner/name`, so a residual window of milliseconds remains. It is mitigated by immediate revalidation, fail-closed checks and no redirects on writes, and is accepted.
- **QA-12 scope:** the stop rule covers a rejected credential (D-019) and a reached rate limit (D-020, which answers BR-Q5). Every other per-repository failure follows D-018 and does not stop the batch.
- **BR-17 mismatch outcome:** QA allowed `skipped` or `failed`. The PO chose `failed` (except "already <visibility>") so that the change shows up in the partial-failure exit status and is not overlooked.

## Resolved questions (Architecture phase, D-022/D-023)

Evidence: [mvp-architecture-proposal.md §4](../architecture/mvp-architecture-proposal.md).

| ID | Outcome | Affects |
|---|---|---|
| BR-Q1 | No secret scan in the MVP. The BR-07 warning remains (D-023) | BR-07 |
| BR-Q2 | Forks: skipped on visibility change with a reason (D-023). **Archived repositories: still open**, see below | BR-13 |
| TQ-1 | Writes cannot be addressed by stable ID. The residual window is mitigated by immediate revalidation, fail-closed checks and no redirects on writes (D-022) | BR-17 |
| TQ-2 | Feasible via OAuth device flow with classic scopes: `repo` at connect, `delete_repo` requested on first delete; granted scopes checked before the preview (D-022) | FR-33 |
| TQ-3 | Terminal closed: safety guarantees hold, no report; copies use a temporary folder then rename (D-023) | BR-10, BR-19 |
| TQ-4 | LFS needs extra setup on some OSes; not included. BR-08 unchanged on LFS | BR-08 |

## Open questions

| ID | Question | For |
|---|---|---|
| BR-Q2 (archived) | Can visibility be changed, and can deletion work, while a repository is archived? To be verified by PoC-4. Until then: attempt and report (BR-13) | DEV |
