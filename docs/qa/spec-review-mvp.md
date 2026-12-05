# QA Spec Review: MVP Requirements and Business Rules

> **Status:** QA review of Draft documents, 2026-12-05. Issue [#6](https://github.com/LorenaMuralha23/repops/issues/6).
> **Reviewed:** [mvp.md](../product/mvp.md), [requirements.md](../product/requirements.md), [business-rules.md](../product/business-rules.md), against [decisions.md](../decisions.md) (D-017, D-018) and, for traceability, [discovery.md](../product/discovery.md) and [reference-analysis.md](../product/reference-analysis.md).
> **Scope:** specification only. No code exists, so nothing was executed. Every finding below is a QA suggestion. The PO and the owner decide.

## Verdict

**Approved with changes.** Scope and approved decisions are covered consistently (D-017: UC-01..UC-06; D-018: FR-15, FR-28/BR-11, FR-20/BR-09, FR-10). Most criteria have an observable outcome. **QA-01 (Blocker) must be resolved before owner approval.** Majors QA-02..QA-08 must be resolved, or the owner must defer them explicitly, before the per-feature specs are written.

## Blocker

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-01 | BR-03, BR-04, FR-16..FR-19, FR-22..FR-27 | The rules say no change happens before confirmation. They do not say that the confirmed set and the executed set are the same. They also say nothing about state changing between listing, preview and execution. Cases not covered: a repository renamed, deleted and recreated with the same name, transferred, or changed visibility after the listing; a previewed entry resolved by name to a different repository. For deletion this can destroy a repository the user never previewed. | Add a rule: (1) the executed set is **exactly** the confirmed preview set. Nothing is added, replaced or re-resolved. (2) Repositories are identified by a stable GitHub identifier, not only by `owner/name`. (3) Just before each repository is processed, RepOps revalidates it: same identifier, still owned by the user, and still eligible (for visibility: not already in the target; for deletion: same fork/visibility facts as shown in the warnings). (4) A mismatch gives `skipped` or `failed` with the reason "changed since preview", and RepOps never substitutes another repository. Verification: change a repository's state between preview and confirmation (mocked) and check that it is not processed and is reported with that reason. |

## Major

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-02 | BR-04, BR-05, FR-23, BR-Q3 | The irreversible bulk delete uses the same "yes" as a visibility change. The accepted input is also undefined ("yes" only? "y"? case-sensitive?), so BR-04 cannot be tested exactly. GitHub's own UI asks the user to type the repository name before deletion. | Define the exact accepted token(s). **Owner decision:** for deletion (and possibly make-public, BR-Q3), require a typed confirmation tied to the batch, for example the number of repositories to delete. A mistyped value must cancel. B2-6 (the owner's example sentence) stays as the warning text. |
| QA-03 | BR-14, FR-29, FR-31, NFR-06 | Some outcomes are ambiguous: a timeout or network error after the delete or visibility request was sent. The result can then be "succeeded" on GitHub while RepOps reports "failed". That misleads the user and invites a manual retry on the wrong assumption. | After an ambiguous error, check the actual state on GitHub. If it still cannot be determined, report a distinct outcome or reason ("result unknown, verify on GitHub"). Verification: mocked timeout after a server-side success. |
| QA-04 | BR-Q4 (open) | Interruption (Ctrl+C, terminal closed) during execution is unspecified. For delete-with-copy this is the riskiest point: a partial local copy, a delete in flight, or a missing report. | Resolve BR-Q4 as a rule before the spec. Suggested guarantees: no new repository starts after the interrupt; the repository in progress is finished or left untouched; RepOps never deletes a repository whose copy did not complete; results so far are printed; a partial copy folder is reported, not presented as a valid copy. |
| QA-05 | FR-24, BR-10, RQ-4 | "Copy completed successfully" is not defined in observable terms, and RQ-4 (default branch only, or all branches and tags) is still open. With default branch only, other branches are lost forever once the repository is deleted. Other cases not covered: empty repositories (no commits), Git LFS objects, submodules. | Define success as a verifiable check (for example the clone finished without error and the local refs match the remote refs). **Owner decision on RQ-4.** QA recommends all branches and tags. Say how empty repositories are handled. Add "Git LFS objects are not included" to BR-08 if that is true. |
| QA-06 | NFR-01, FR-24 | Cloning private repositories needs credentials. A common shortcut puts the token in the remote URL, which then ends up in `<folder>/<repo>/.git/config`, a file RepOps created. NFR-01 forbids this in principle, but its verification does not name this file. | Add an explicit check to NFR-01: after a delete-with-copy run, no credential appears in any local copy (`.git/config`, remote URLs, logs). |
| QA-07 | FR-04, H-11, mvp.md risks | Least privilege is only disclosed (FR-04), never required. Deletion needs an elevated permission (`delete_repo` or an equivalent). Nothing says whether listing and visibility changes can run without it, or whether RepOps checks permissions before a batch. A missing permission makes every repository fail, after local copies have already been made. | Add a requirement: RepOps works with the minimal permission for each operation, and only deletion needs the delete permission. When the granted permissions can be detected, RepOps checks them before the preview and stops before any copy or change if they are insufficient. **Owner decision** on whether a delete-capable credential may be requested only when the user first deletes. |
| QA-08 | NFR-08 | "Displayed inert" cannot be tested as written. Newlines, carriage returns and Unicode bidi controls in a description can fake extra lines or entries in the selection list, which can lead to selecting the wrong repository. Relayed GitHub error messages (FR-31) are also untrusted text and are not covered. | Reword: "Before display, all C0/C1 control characters (including ESC, CR, LF) and Unicode bidi/format controls in repository metadata and relayed GitHub messages are removed or shown as visible escapes. Each repository occupies exactly one entry." Verification: fixtures containing ANSI escapes, `\n`/`\r`, and U+202E. |

## Minor

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-09 | FR-17, BR-13 | A batch can have 0 eligible repositories (everything already in the target), and the expected behavior is undefined. Should RepOps still ask for confirmation? Which exit status (NFR-05)? | With 0 eligible: show the preview with the skipped list, ask no confirmation, change nothing, and use a defined exit status. |
| QA-10 | FR-10 | The filter can match nothing, and the expected behavior is undefined. | Show "no repositories match" and keep the selection (FR-11) and the counter (FR-12) unchanged. |
| QA-11 | FR-13 | The verification allows two different outcomes ("stays in selection, or exits"), so it is not deterministic. | Pick one. Suggested: stay in selection with a message. |
| QA-12 | FR-31, NFR-02 | There is no reason for "credential rejected or expired" (expired mid-batch) as distinct from "insufficient permission". After an authentication failure, every remaining repository will also fail. | Add the reason. **Owner decision:** after an authentication failure, keep going (D-018 as written) or stop starting new repositories and report the rest as failed with that reason. D-018 covers per-repository failures, so the owner may want an exception for global failures. |
| QA-13 | NFR-06, BR-11 | Retries are only addressed for deletion ("never retried automatically"). For visibility changes under a rate limit, nobody says whether RepOps waits, retries or fails. | State the policy for rate limits (primary and secondary). Suggested: no automatic retry in the MVP; report the reset time. |
| QA-14 | FR-24, FR-26 | Folder edge cases are not covered: an existing **empty** target subfolder; repository names that are valid on GitHub but invalid as Windows folder names (`CON`, `aux`, `nul`); a disk that becomes full mid-batch; the leftover folder after a copy succeeded but the delete failed. | Specify each case. Under BR-10 they all fail safely (not deleted). The report must show the copy path when the copy exists but the delete failed. |
| QA-15 | BR-03, NFR-09 | The test scale (100) equals the GitHub API maximum page size, so it may not cross a page boundary. Also, nothing says the preview is never truncated. | Use ≥150 repositories in the test data. Add "the preview lists every eligible repository, without truncation" to the BR-03 verification. |
| QA-16 | FR-05, FR-06 | The test oracles are vague: "the account's owned-repository count" and "values match GitHub" (date format, time zone). | Name the oracle (for example the authenticated user's public plus owned private counts from the GitHub API) and the date format. |
| QA-17 | BR-07 | The warning does not say that exposure cannot be undone: making the repository private again does not remove forks, clones or caches made while it was public. | Add that sentence to the BR-07 warning. |
| QA-18 | Traceability | FR-31 cites NFR-05 (exit status) as a source; the intended source is probably NFR-02. BR-07 cites "orchestrator note", which is not a traceable source (D-018 is enough). FR-17 derives from BR-13 (Suggestion) but is not marked as a suggestion. | Fix the citations and the labels. |
| QA-19 | Privacy (Q-18) | Q-18 (AI consent) does not affect the MVP, because NFR-07 and BR-16 exclude AI. However, no requirement limits where repository data goes. | Optional NFR: the MVP sends data only to GitHub. Q-18 stays for increment 2. |
| QA-20 | BR-Q2 | Repositories GitHub may refuse to change (archived, some forks) are still undecided. BR-14 makes either option testable. | Resolve this in the spec once DEV has verified the GitHub constraints. Not blocking. |

## Opinion on PO Suggestions

| Item | QA opinion |
|---|---|
| FR-10 | Keep. The filter is an approved decision (D-018). Only the matching semantics (case-insensitive substring) is a suggestion, and it is reasonable. |
| FR-11 | Keep, as a requirement. It enforces BR-02 and prevents hidden selections from being lost or added. QA also recommends no "select all visible" action in the MVP. |
| FR-12 | Keep. It costs little and lets the user catch selection mistakes before the preview. |
| FR-24 | Keep, with QA-05 (RQ-4) and QA-06. The one-subfolder-per-repository layout is easy to verify. |
| FR-26 | Keep. Never overwriting is the safe default. Add the empty-folder case (QA-14). |
| BR-04 | Keep, and strengthen for deletion (QA-02). |
| BR-13 | Keep. Skipped repositories are not failures, and the outcome is easy to test. |
| NFR-05 | Keep. Exit statuses give QA an observable oracle. Add the "nothing to do" case (QA-09). |
| NFR-09 | Keep, with ≥150 repositories in the test data (QA-15). |

## Questions for the Owner

1. QA-02 / BR-Q3: should deletion (and making repositories public) require a typed confirmation, such as the repository count, instead of "yes"?
2. QA-05 / RQ-4: should the local copy contain all branches and tags, or only the default branch?
3. QA-07: should RepOps ask for delete permission only when the user first uses deletion?
4. QA-12: after the credential is rejected mid-batch, should RepOps keep going or stop starting new repositories?

## Re-check (round 2)

> 2026-12-05. I re-checked the revised [requirements.md](../product/requirements.md) (39 FR, 12 NFR), [business-rules.md](../product/business-rules.md) (21 BR) and [mvp.md](../product/mvp.md) against [D-019](../decisions.md). Each finding was checked in the documents themselves; the PO's mapping was not taken on trust. This is still a specification review: nothing was executed.

### Status of round-1 findings

| ID | Status | Where | Note |
|---|---|---|---|
| QA-01 | Resolved | BR-17, FR-34, "Confirmed set" term | Stable identifier, revalidation before the copy, the deletion and the visibility change, no substitution, and one fixture per case. The remaining race window (TQ-1) is accepted. See QA-21 for one gap that remains. |
| QA-02 | Resolved | BR-04, FR-18, FR-23 | Accepted input defined exactly (digits, whitespace ignored; `y`/`yes` case-insensitive). A wrong answer cancels with no re-prompt. Matches D-019. |
| QA-03 | Resolved | BR-14, BR-20, FR-38 | Adds a state check after an ambiguous error and an `unknown` outcome. |
| QA-04 | Resolved | BR-19, FR-37 | The guarantees match the suggestion. A closed terminal is left to TQ-3, which is acceptable. |
| QA-05 | Resolved | BR-10, BR-08, FR-24 | Copy success is now verifiable (refs compared). Empty repositories, LFS and submodules are covered. |
| QA-06 | Resolved | BR-15, NFR-01 | Local copies are named explicitly in both the rule and the verification. |
| QA-07 | Resolved (conditional on TQ-2) | FR-33, FR-04 | If DEV finds that requesting the permission on first use or detecting it is not feasible, the fallback goes back to the owner. It must not be decided silently in the spec. |
| QA-08 | Resolved | NFR-08, FR-31 | The rule is testable, and relayed GitHub messages are covered. |
| QA-09 | Resolved | BR-21, FR-39 | See QA-22 on the exit status classes. |
| QA-10 | Resolved | FR-10 | |
| QA-11 | Resolved | FR-13 | |
| QA-12 | Resolved | BR-18, FR-36, FR-31 | Matches D-019. See QA-24 (outcome of the repository in progress). |
| QA-13 | Resolved | BR-11, FR-35, NFR-06, FR-31 | See QA-23: the FR-35 verification wording conflicts with BR-17 and BR-20. |
| QA-14 | Resolved | FR-26, FR-29, BR-10 | |
| QA-15 | Resolved | NFR-09, FR-05, BR-03, FR-16, FR-22 | |
| QA-16 | Resolved | FR-05, FR-06 | |
| QA-17 | Resolved | BR-07 | |
| QA-18 | Resolved | FR-31, BR-07, FR-17 | Citations and labels fixed. |
| QA-19 | Resolved | NFR-10 | |
| QA-20 | Accepted as open | BR-Q2 | A DEV question. BR-14 makes either answer testable. |

**D-019 applied correctly:** typed count for delete and make-public, yes/no for make-private (BR-04, FR-18, FR-23); all branches and tags (FR-24, BR-10, BR-08); delete permission on first use (FR-33, feasibility in TQ-2); stop on rejected credential (BR-18, FR-36); Windows, macOS and Linux (NFR-03); interactive only (NFR-11); logout (FR-32); conditional README indicator (FR-06); English only (NFR-12). RQ-1..RQ-6 and BR-Q3 are closed consistently.

**PO notes:** (a) a "changed since preview" mismatch gives `failed`. Agreed: it is more visible and shows up in the exit status. (b) The residual race window depends on TQ-1. Acceptable: the window is small and does not block the spec. (c) A rate limit still means "continue" until the owner answers BR-Q5. Acceptable, because nothing is retried and nothing is wrongly reported as succeeded. QA's opinion for BR-Q5: after the primary limit is exhausted, every remaining repository will fail anyway, so stopping as in BR-18 (rest reported `not executed` "rate limit") gives a clearer report. Either option is safe.

### New findings

| ID | Severity | Item | Problem | Suggested resolution |
|---|---|---|---|---|
| QA-21 | Minor | BR-17, BR-10 | The revalidation before deletion checks identity, ownership, fork status and visibility, but not the content. A push between a successful copy and the delete (for example by a workflow or bot) would be lost permanently, even though the user chose to keep a copy. | Before deleting, also check that the remote branch and tag refs still match the copy. On mismatch: `failed` "changed since preview", not deleted. |
| QA-22 | Minor | NFR-05, BR-21, FR-08 | The exit status classes overlap, so a test cannot pick the expected value. "All failed" matches both partial failure and failure. "All skipped" (BR-21) matches both success and failure ("none succeeded"). An interruption mid-batch matches both cancelled and partial failure. | Make the classes disjoint, or define their precedence. Suggested: cancelled = the user cancelled before execution started; failure = could not start, or every processed repository ended `failed`/`unknown`; partial failure = at least one `succeeded` and at least one `failed`/`not executed`/`unknown`; success = everything else, including nothing to do. State explicitly how an interruption mid-batch is classified. |
| QA-23 | Minor | FR-35 | The verification says "exactly one request per repository and operation". But BR-17 (revalidation reads) and BR-20 (state check) send extra read requests, so a correct implementation would fail this test. | Reword: "exactly one **change** request (visibility change or delete) per repository; read-only checks required by BR-17/BR-20 are not retries". |
| QA-24 | Minor | BR-18 | "The current repository gets its outcome per BR-14" does not say which outcome. | State it: `failed` "credential rejected" when the rejection came on that repository's request. If its copy succeeded before the rejection, the copy path is reported (FR-29). |
| QA-25 | Minor | FR-05, listing | Nothing says what happens if listing fails partway (rate limit or network error on a later page). A partial list shown as complete contradicts FR-05. FR-35 forbids retries, so this case will happen. | A failed listing ends with an error (no selection step and exit status "failure"). It is never shown as a partial list. |
| QA-26 | Minor | mvp.md OQ-2 | It still says only "a failure does not stop the batch", without the D-019 exception (BR-18). | Add "except a rejected credential (D-019)". |

### Opinion on the new Suggestion items

| Item | QA opinion |
|---|---|
| FR-26 empty subfolder / invalid folder names | Keep. Using an empty subfolder causes no data loss. Invalid names fail safely under BR-10 (the repository is not deleted). |
| BR-10 empty repositories | Keep. The success criterion (no remote refs) is objective. |
| BR-08 LFS / submodules | Keep the warning. Submodule contents belong to other repositories, so excluding them is right. LFS inclusion is a matter for TQ-4. |
| BR-21 exit status "success" | Keep "success" for nothing to do, once QA-22 makes the classes disjoint. |

Note: with a single eligible repository, typing "1" is about as strong as "yes". This is an owner decision (D-019) and QA accepts it.

### Updated verdict

**Approved with changes (minor only).** No Blocker or Major remains, so owner approval can go ahead. QA-21..QA-26 are wording fixes. The PO can apply them now, or carry them into the per-feature specs; they must be closed before implementation. TQ-1..TQ-4, BR-Q1, BR-Q2, BR-Q5 and the README-indicator cost stay open technical or owner questions. None makes the spec unsafe, because every one of them has a safe default in the current rules.
