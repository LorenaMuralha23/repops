# UC-05: Delete Repositories in Bulk, with an Optional Local Copy

- **Status: Approved (D-064), 2026-12-10** (revision 2, with the QA-S5-27 and QA-S5-28 wording fixes; [QA review](../qa/spec-review-uc-05.md) of revision 1 addressed, revision 2 approved by QA for owner review). The owner approved S-1..S-17 and answered OQ-1..OQ-8 with the recommended option each, OQ-4 with option (d), and OQ-9 with option (a) (D-064). **Reading of the labels from D-064 on:** every [S-n] in this spec is an **approved decision** (as [AD D-064]) and every [OQ-n] is **answered** with the option recorded in §12; [AR] and [AD] keep their meaning; [H-n] stay **Hypotheses** (not verified) until the ACs named in §11 check them. AC numbering is unchanged.
- **Clarifications approved by D-065 (2026-12-10):** the copy-choice words `copy` and `nocopy` (plan D-8 (b); §4.4, §6, AC-06) and SQ-2, SQ-4, SQ-5, SQ-6, SQ-7, SQ-8, SQ-10 of the [UC-05 implementation plan](../architecture/plans/uc-05-implementation-plan.md) §14, written in §4.4 (SQ-5, SQ-6, SQ-7), §4.9 (SQ-5), §4.10 items 4 and 10 (SQ-4, SQ-2), §6 (SQ-7) and AC-22, AC-25, AC-27, AC-32 (SQ-8, SQ-10), each marked "clarified by D-065". Still Approved (D-064); AC numbering unchanged.
- **Clarifications approved by D-066 (2026-12-10):** a known limitation in §10 (QA-Z5-3, the restore line and git's ownership check) and manual step B5 of AC-35 (Q-Z2, closing a Windows Terminal tab during a real copy), each marked "clarified by D-066". Still Approved (D-064); AC numbering unchanged.
- **Related changes approved by D-064 outside this spec:** OQ-9 (a) re-publish commands with `git --git-dir=<copy> push` ([UC-06](uc-06-execution-safety-and-report.md) §4.12 and BR-08 amended); QA-S5-17 and QA-S5-29, two UC-06 next-step wordings (UC-06 §6 amended). They are implemented within #14's slices.
- **Live runs:** the owner's approval of the procedure (OQ-7) does not replace the approval of the **exact operation list before each live run** (AC-33).
- **Revision 2 (2026-12-10):** addresses the [QA review](../qa/spec-review-uc-05.md) of revision 1 (verdict REJECT, text fixes). Blocking findings QA-S5-1..QA-S5-6 applied: the `.repops-incomplete` name collision (§4.4, §4.9, AC-37), the undocumented identifier endpoint and the new OQ-4 option (d) (§4.11, AC-19), H-4 and AC-28 rewritten against Microsoft's documentation (§4.10), the two contradictions about disk writes and folder removal (§4.4, §4.9, §9, AC-32), the live inventory and abort rule (§7), and the "context done means interrupted" rule (§4.10). Non-blocking findings: disposition in §12. QA-S5-7 is the new [OQ-9].
- **Issue:** [#14](https://github.com/LorenaMuralha23/repops/issues/14)
- **Date:** 2026-12-10
- Structure, labels and AC levels: [docs/specs/README.md](README.md)
- QA review: [spec-review-uc-05.md](../qa/spec-review-uc-05.md) (revision 1: REJECT, text fixes; re-check pending)
- Depends on: UC-01 ([spec](uc-01-connect-github-account.md), #9): guard, permission check, delete-permission upgrade (§4.5, §4.6 there); UC-02 ([spec](uc-02-list-owned-repositories.md), #10): listing and snapshot fields; UC-03 ([spec](uc-03-select-repositories.md), #11): selection step and selected set; UC-06 ([spec](uc-06-execution-safety-and-report.md), #12): everything after an accepted confirmation, including the copy gate; UC-04 ([spec](uc-04-change-visibility.md), #13): the first caller of the executor, whose prompt rules, call-site obligations and HTTP/1.1-only client this spec reuses
- Related: the terminal menu ([#42](https://github.com/LorenaMuralha23/repops/issues/42), D-055) will offer this operation later

## 1. Purpose and Scope

UC-05 lets the user pick repositories they own (UC-03), choose once for the batch between "keep a local copy" (with a destination folder) and "delete completely", review a preview with the applicable warnings, confirm by typing the number of repositories, and have RepOps delete exactly the confirmed repositories. With a local copy, a repository is deleted only after its copy is verified (BR-10). It is the **second production caller** of the UC-06 executor and the **first** that uses the copy gate, the `LocalCopier` port and the delete permission: #12 built them, verified offline with a test operation and a scripted copier; #14 adds the real copier (system `git`, ADR-0006), the real delete operation and the command.

**In scope**

| Item | Source | Label |
|---|---|---|
| The command and its flow: terminal check, connection, permission and delete-permission upgrade, listing, selection, copy choice, destination folder, preview, confirmation, execution, report | FR-03, FR-13, FR-14, FR-20..FR-23, FR-33, UC-03 §4.9 | [AR]; step order [S-1], upgrade placement [OQ-1] |
| Delete-permission upgrade on first use, and its live check AC-32b | FR-04, FR-33, UC-01 §4.6, D-040, D-045 | [AR], [AD]; placement [OQ-1] |
| Copy choice and destination folder, validated before confirmation (including the Windows path-length check) | FR-20, FR-21, BR-09, D-034, D-035 | [AR]; prompt details [S-4], validation side effects [OQ-2] |
| Preview, warnings (BR-08 copy content, BR-12 forks of private repositories), permanence statement (BR-05) | FR-22, FR-23, BR-03, BR-05, BR-08, BR-12 | [AR]; layout [S-6], [S-7] |
| Eligibility: every selected repository is eligible (forks and archived included) | BR-13 (last sentences), D-032 | [AR] |
| Confirmation: the typed number of repositories; anything else cancels | FR-23, BR-04, D-019, D-056 (A-5) | [AR], [AD]; prompt rules reused from UC-04 [S-8], signals [AD D-060 OQ-1] |
| The local copy: bare clone of all branches and tags, temporary folder, verification, rename, reference check before deletion, restore commands | FR-24..FR-26, BR-08, BR-10, BR-17, NFR-01, ADR-0006 | [AR], [AD]; details [S-9]..[S-12] |
| The real `LocalCopier` contract (context, process, isolation, credentials, untrusted content, result rules QA-V86, QA-V87, QA-V88, QA-V93) | UC-06 plan §4.4, ADR-0006, slice 3/4/6 validations | [AD]; contract [S-11] |
| The deletion as a UC-06 `Operation`: request, success response, state check, what counts as unknown | FR-27, FR-35, FR-38, BR-17, BR-20, UC-06 §4.6, §4.10 | [AR], [AD]; declaration [S-13], [S-14], state check [OQ-4] |
| End-to-end re-verification of FR-28..FR-31, FR-34..FR-38 with real deletion and real copy paths, and of FR-03, FR-33, AC-32b (D-040) | UC-06 §1, §12; slice 6 validation section 10; D-054 | [AR], [AD] |
| Live validation on the machine account; real-terminal checks; real git locally | D-026, D-050, D-037 | [AD]; procedure [S-16], [OQ-7] |

**Out of scope**

| Item | Goes to |
|---|---|
| Copying issues, pull requests (and `refs/pull/*`), releases, wiki, settings, Git LFS object contents, submodule contents | Not in the MVP (BR-08, TQ-4, D-032); the BR-08 warning says so |
| Archiving, unarchiving, transferring or renaming instead of deleting | Not planned (D-017: archive deferred) |
| Restoring a deleted repository on GitHub | Not a RepOps feature; see [OQ-5] for whether it is mentioned |
| Deleting or reusing an incomplete copy folder; cleaning the destination folder | Never (ADR-0006 item 6, UC-06 §6: the user removes it) |
| Retrying a refused or ambiguous deletion or copy; waiting for a rate limit | Never in the MVP (FR-35, D-020) |
| Non-interactive mode, a "yes to all" option, scripted confirmation, report files, history, undo | Out of MVP (NFR-11, D-019, D-035) |
| Organization repositories | Not in the MVP (BR-01) |
| A disk-space estimate before the copy | [OQ-6] recommends leaving it out |
| The terminal menu | #42 |
| Command name, flag syntax, wording, layout, process and timeout mechanics | DEV (P-1..P-12) |
| After-confirmation behavior (revalidation, ordering, copy gate tables, stops, ambiguity, interrupt, crash, report, exit status) | UC-06 spec, reused unchanged |

**Verification levels.** Most behavior is verified **offline** with fakes at the ports, through the CLI dispatch, as in UC-04. Two offline variants are named so that their evidence is not confused: **offline (stub)**, the real HTTP adapter against a local TLS stub server (as UC-04 AC-17); **offline (real git)**, the real copier running the system `git` against a local TLS `git http-backend` server with throwaway repositories in a temporary folder, as the [test strategy](../architecture/test-strategy.md) (QA-A02) and PoC-3 phase A do. Neither touches GitHub. [S-15] Both count as the "offline" level of the specs README (automated, no network beyond the loopback). A **live** AC on the machine account `yeahOkLu23` (AC-33, which also carries AC-32b) and two **manual** ACs in real Windows terminals (AC-34, AC-35) cover what offline tests cannot show. The UC-06 requirements verified only at capability level are re-verified here end-to-end (§7 "Re-verification map").

## 2. Traceability

| Kind | IDs |
|---|---|
| Use case | UC-05 ([mvp.md](../product/mvp.md)), D-017, D-018 |
| Requirements | FR-20, FR-21, FR-22, FR-23, FR-24, FR-25, FR-26, FR-27 ([requirements.md](../product/requirements.md)); end-to-end re-verification of FR-03, FR-04, FR-13, FR-14, FR-28, FR-29, FR-30, FR-31, FR-32, FR-33, FR-34, FR-35, FR-36, FR-37, FR-38 |
| NFRs | NFR-01, NFR-02, NFR-03, NFR-04, NFR-05, NFR-06, NFR-08, NFR-10, NFR-11, NFR-12 |
| Business rules | BR-03, BR-04, BR-05, BR-08, BR-09, BR-10, BR-11, BR-12, BR-13 (deletion part), BR-14, BR-15, BR-17, BR-18, BR-19, BR-20 ([business-rules.md](../product/business-rules.md)); TQ-1, TQ-2, TQ-3, TQ-4 (resolved) |
| Decisions | D-017, D-018, D-019, D-020, D-022, D-023, D-026, D-028, D-029, D-030, D-032, D-034, D-035, D-036, D-037, D-038, D-039, D-040 (FR-03, FR-33, AC-32b re-verification), D-044, D-045, D-050, D-051, D-052, D-054, D-056 (D-2, D-3, D-10, A-5), D-058, D-060 (OQ-1: signals before confirmation exit `4`, "#14 follows"), D-061, D-062 |
| Architecture (constraints) | [ADR-0002](../architecture/adr/0002-architecture-style.md) items 1, 2, 3, 5, 6, 7; [ADR-0003](../architecture/adr/0003-github-authentication.md) items 3..6; [ADR-0004](../architecture/adr/0004-credential-storage.md) (threat model); [ADR-0005](../architecture/adr/0005-github-api-access.md) items 2..8; [ADR-0006](../architecture/adr/0006-local-copy-system-git.md) items 1..8; [ADR-0008](../architecture/adr/0008-exit-status-codes.md); [UC-06 plan](../architecture/plans/uc-06-implementation-plan.md) §3, §4.3, §4.4, §6.2, §6.7, §7.1, §14; [UC-04 plan](../architecture/plans/uc-04-implementation-plan.md) §3.3, §3.5, §5, §10 |
| QA | [UC-06 slice 3](../qa/validation-uc-06-slice-3.md) QA-V86, QA-V87, QA-V88; [slice 4](../qa/validation-uc-06-slice-4.md) QA-V88 residual, QA-V93; [slice 6](../qa/validation-uc-06-slice-6.md) section 10; [UC-03 spec review](../qa/spec-review-uc-03.md) QA-S3-16; [architecture review](../qa/architecture-review-mvp.md) QA-A01, QA-A02, QA-A03, QA-A05, QA-A08, QA-A13 |

## 3. Definitions

Terms of [business-rules.md](../product/business-rules.md#terms), UC-06 §3 and UC-04 §3 apply (confirmed set, eligible, outcome, started, change request, reference check, prompt, cancel). In addition:

- **Copy choice**: "keep a local copy" or "delete completely", chosen once for the batch (BR-09).
- **Destination folder**: the folder the user gives for "keep a local copy", as an absolute, cleaned path.
- **Temporary copy folder**: `<destination>/<repo-name>.repops-incomplete` (ADR-0006 item 6), where git writes the bare clone before verification.
- **Copy path**: `<destination>/<repo-name>`, the verified bare copy after the rename (FR-24).
- **Upgrade**: the UC-01 §4.6 device flow that adds `delete_repo` and replaces the stored credential.
- **Earlier access token**: the access token the upgrade replaced; passed to the executor for redaction only (UC-06 plan §3).

## 4. Behavior

### 4.1 Order of steps

[S-1] The command runs these steps in this order. Nothing is sent to GitHub except what is stated.

1. Help for the command is shown, exit `0`; an invalid invocation is a usage error, exit `2` [AR NFR-05]. Both work without a terminal.
2. [AD UC-03 S-9, ADR-0007] Interactive-terminal check **before** the guard. On failure: message on standard error, exit `1`, no credential read, no request.
3. [AR FR-03] Connection and guard exactly as UC-02/UC-03. No connection, or a rejected one, fails here, **before any repository request**, with the message that tells how to connect.
4. [AR FR-33] Permission check for deletion (UC-01 §4.5, [AD UC-01 S-18]): `repo` and `delete_repo`. `repo` missing: "insufficient permission", exit `1`. Both present: continue, no request. Only `repo`: the upgrade (§4.2) runs **here** [OQ-1].
5. [AR FR-05, FR-40] Complete listing exactly as UC-02, with the credential of this run (the upgraded one after an upgrade).
6. [AR FR-09..FR-14] The UC-03 selection view, the same step as `repops select` and `repops visibility`. Cancel in it exits `4` (UC-03 §4.6).
7. Copy choice prompt (§4.4).
8. With "keep a local copy": destination folder prompt, folder validation and the git check (§4.4). Nothing remains on disk afterwards (§4.4 says what is created and removed at once).
9. Preview (§4.5, §4.6).
10. Confirmation prompt (§4.7).
11. [AD ADR-0002 item 3, UC-06 plan §3] On an accepted confirmation, `runBatch` is called at once, with nothing in between. From here UC-06 governs (§4.8).

[S-1] **No request is sent to GitHub between the end of the listing and the accepted confirmation**, as in UC-04 §4.1. The copy choice, the folder validation and the git check are local. The preview is built from the selected set (UC-03 §4.9); BR-17 revalidation catches any change later.

[S-2] There is no "back to selection" from the copy choice, the folder prompt or the preview: the user cancels and runs the command again (the UC-04 answer to the same question, D-060 OQ-3, applied here).

### 4.2 Delete-permission upgrade (FR-33, FR-04)

[AR FR-33] The delete permission is requested **only the first time the user starts a deletion**: when the stored credential has `repo` but not `delete_repo`. A credential that already has both never sees the upgrade text and causes no device-flow request. Listing and visibility changes never trigger it (verified in #10 and #13).

[AD UC-01 §4.6] The upgrade itself is the delivered UC-01 capability, unchanged: the FR-04 explanation that `delete_repo` **stays granted until revoked on GitHub**, shown before the code; the device flow for `repo delete_repo`; the same-login check; the requirement that the new token has **both** `repo` and `delete_repo` (D-045); the all-or-nothing replacement of the stored entry; the token-validity notice with https://github.com/settings/applications. Its failure rows (denied, abandoned, expired, interrupted while waiting: exit `4`; another account, missing scope, rejected new token, keychain write failure, network failure, rate limit, non-rate-limit 403: exit `1`) end the command at once, before any listing request, with nothing else changed.

**When it happens** [OQ-1]. Recommended: at step 4, **before the listing**. Reasons: (1) FR-33 requires the permission to be checked before the preview and "stops before any copy or change"; (2) it keeps the S-1 rule "no request between the listing and the confirmation"; (3) the listing, revalidation and deletion all use the same, upgraded credential, so the pre-execution check of UC-06 §4.2 (stored token equal to the session's) holds without a special case; (4) after a long device flow the listing is fresh. Cost: a user who then cancels in the selection has granted `delete_repo` without deleting anything (it stays granted until revoked, which the FR-04 text says before the code). Alternatives in §12.

[AD D-045] A successful upgrade never replaces the human confirmation: the preview and the typed count still follow.

[S-3] **Interrupt after the upgrade's write started.** UC-01 §4.6 (D-043, AC-57) completes the write and reports "granted" to the caller. The delete command then sees the interrupt and **cancels with exit `4`** before the listing (consistent with D-060 OQ-1 and with "interrupted while waiting" giving `4`, D-039), with a message saying that the delete permission was granted and stored, that no repository or folder was changed, and how to revoke the permission. An interrupt during the listing that follows keeps exit `1` (D-046, as UC-04 §5).

[AD UC-06 plan §3, slice 6 validation section 10 item 1] After an upgrade, `runBatch` receives the **upgraded session** and the **earlier access token** (for redaction only). Without an upgrade, the guard's session and an empty earlier token.

### 4.3 Eligibility

[AR BR-13] BR-13's skip rules apply to visibility changes only; "forks and archived repositories can still be deleted" and RepOps never unarchives. Therefore **every selected repository is eligible** for deletion, with or without a copy: there is no skip reason and no skipped line in the preview.

- [AR FR-13, BR-02] The selection is never empty, so the zero-eligible path of FR-39/BR-21 cannot occur here. [S-1] The code still refuses to build a preview with zero eligible repositories (UC-06 S-1 refusal), which is tested at capability level only.
- [AR BR-17] At revalidation, a repository whose identifier, owner, name, **fork status or visibility** differs from the confirmed snapshot is `failed` "changed since preview" (UC-06 §4.4 rows 9 and 11). [AD UC-06 plan §6.4] The archived flag must be present in the read but is not compared for a deletion: archiving or unarchiving after the preview does not block the deletion.
- [S-13] As in UC-04 S-7, the delete operation's `Read` accepts only `public` or `private` (ASCII case-insensitive) and treats any other value, or `visibility` and `private` that disagree, as an incomplete state, so the repository is `failed` "revalidation could not be completed" and nothing is copied or deleted.

### 4.4 Copy choice and destination folder

**Copy choice** [AR FR-20, BR-09, D-018]: asked once, after the selection, for the whole batch.

- [S-4] The user types one of two distinct words: `copy` for "keep a local copy" and `nocopy` for "delete completely" (clarified by D-065, plan D-8 (b)), ASCII case-insensitive, surrounding white space and the line ending ignored. There is **no default**: empty input, end of input and any signal **cancel** (exit `4`). Any other non-empty input, and a line over the 4,096-byte cap (§4.7), shows a short message naming the two words and asks again; the selection is kept (the UC-04 target-prompt rule, D-060 OQ-2, applied here). [AD UC-06 §4.1] An unset choice never means "delete completely": it never reaches the preview.
- [AR FR-20] The folder is asked **only** for "keep a local copy".

**Destination folder prompt** [S-4]:

- The user types a path. Surrounding white space and the line ending are removed, and [S-4] **one surrounding pair of ASCII double quotes** is removed (Windows Explorer's "Copy as path" adds them, QA-S5-14); nothing else is interpreted (no `~`, no environment variables, no other quotes; P-2). A relative path is resolved against the current working directory and cleaned; the preview shows the resulting absolute path.
- [S-5] On Windows, these path forms are refused as unusable (P-2 lists the exact rules): device paths (`\\.\`, `\\?\`), a `:` anywhere other than after the drive letter (alternate data streams), a path segment ending in a dot or a space, and a segment that is a reserved device name (`CON`, `PRN`, `AUX`, `NUL`, `COM0`..`COM9`, `LPT0`..`LPT9`, also with an extension). Clarified by D-065 (SQ-6): the reserved-name refusal follows Go's own rule for Windows device names (which also treats `CONIN$` and `CONOUT$` as devices and ignores trailing spaces before the extension, as in `CON .txt`), plus the superscript names `COM¹`, `COM²`, `COM³`, `LPT¹`, `LPT²`, `LPT³` (U+00B9, U+00B2, U+00B3) that Microsoft's "Naming Files, Paths, and Namespaces" also reserves. Repository names cannot contain these extras; a destination path segment can.
- Empty input, end of input and any signal cancel (exit `4`). A line over 4,096 bytes cancels too (a path is not re-asked, see below).
- [S-5] A path that contains a control or Unicode format character (the UC-02 §3 sanitize set) is refused as unusable, so the path shown in the preview and in the restore commands is the path used.

**Folder validation** [AR FR-21, BR-09], before the preview and before any copy or deletion. The folder is usable only if all of these hold:

1. it exists and is a directory, or it does not exist, its parent is an existing directory, and it can be created [OQ-2 decides how this is checked]; a missing parent is refused with "create the parent folder first" (QA-S5-13). Clarified by D-065 (SQ-5): a destination folder that is **itself** a symbolic link or junction (for example a folder redirected by a sync tool) is **allowed**, as the user's explicit choice, and validated as a directory through the link; containment is checked on the lexical path below it. The refusal of links in §4.9 applies to the target and temporary entries inside the destination;
2. it is writable [OQ-2]. Clarified by D-065 (SQ-7): if the [OQ-2] probe file or folder cannot be removed right after it was created, the folder is unusable (exit `1`) and the message names the leftover probe path so that the user can remove it;
3. [AR FR-21, BR-09, D-034(1), D-035] on Windows: the temporary copy path for the **longest selected repository name**, `<absolute folder>\<name>.repops-incomplete`, is within the ADR-0006 limit (220) counted in **UTF-8 bytes**: exactly the limit is accepted, one byte more is refused. A non-ASCII folder can be refused earlier than strictly needed (D-035). On macOS and Linux this check does not apply (ADR-0006).

[AR BR-09, NFR-05] An unusable folder ends the command: short error on standard error naming the folder and the failed check, nothing copied, deleted or created, **no report**, exit `1`. [OQ-3] Recommended: no re-ask (BR-09 as approved).

**Names that cannot be copied** [S-5] (QA-S5-1). With "keep a local copy", a selected repository whose name ends with `.repops-incomplete` (ASCII case-insensitive) is refused **before the preview**: its copy folder would carry the temporary-folder suffix of another repository (`x.repops-incomplete` is both the copy of repository `x.repops-incomplete` and the temporary folder of repository `x`), and the report would then advise removing a verified copy as "incomplete". Short error naming each such repository and saying it can be deleted with "delete completely" or deselected; nothing copied, deleted or created; no report; exit `1` (the same class as an unusable folder, BR-09). The copier also refuses it at copy time as a pre-check (§4.9), as defense in depth.

**Git check** [AD ADR-0006 item 1; UC-06 §12 hand-off]. [S-5] With "keep a local copy" only, RepOps checks once, before the preview, that the system `git` can be run and is at least 2.32. Missing or too old: short error naming the minimum version, nothing done, exit `1`. With "delete completely", `git` is never run. [AD ADR-0006 item 1] 2.32 is a **functional** minimum (needed for `GIT_CONFIG_GLOBAL`), not a security floor (§10).

[S-5] **What is written to disk before the confirmation** (QA-S5-4 (a)): nothing in the destination folder or its parent, except the [OQ-2] check, which removes what it creates at once. The git check runs git with the same isolation as a copy (§4.10 items 10, 11), which needs an empty working folder and an empty configuration folder: RepOps creates them under the **operating system's temporary location** (never in the destination) and removes them when the check ends. Nothing else is created. FR-14: after a cancel, no folder or file created by RepOps remains (a crash or a closed window between a creation and its removal can leave an empty isolation folder in the temporary location or an [OQ-2] leftover; §10).

### 4.5 Preview content

[AR BR-03, FR-22] Before any change, RepOps shows:

- the operation: delete N repositories, and (BR-03(e)) whether a local copy will be made and the destination folder (absolute);
- **every** selected repository by full name `owner/name`, with no truncation, no clipping and no "and N more";
- the warnings of §4.6;
- the number of repositories to delete.

[S-6] Details, as UC-04 S-3: one repository per line, sanitized (NFR-08); each line also shows the repository's **visibility** and, when they apply, **fork** and **archived** markers (BR-17 revalidates fork status and visibility "against what the preview warned about", so the preview shows them); lines first, then warnings, then the prompt. The preview, warnings and prompts go to standard output; cancel and error messages to standard error. For 150 repositories everything is printed.

### 4.6 Warnings

[AR BR-03(d)] Shown only when they apply.

**Local copy** [AR BR-08], only with "keep a local copy". The warning states:

1. the copy is a **bare clone** of the git data (all branches and tags), not a working folder with files;
2. it does **not** include issues, pull requests (or their references), releases, wiki, settings, Git LFS object contents or submodule contents; [S-7] nor other git references such as notes (`refs/notes/*`) or replacements (QA-S5-8: a bare clone omits them; this is a detail of the BR-08 list, not a rule change);
3. how to restore a working copy (`git clone <copy-path> <folder>`) and how to re-publish it (`git --git-dir=<copy-path> push <new-remote> --all`, then `... --tags`; [OQ-9] answered (a), BR-08 amended by D-064);
4. [S-7] a repository is deleted only after its copy is verified; if its copy fails, it is not deleted (BR-10, informative).

**Forks of private repositories** [AR BR-12]: when at least one selected repository is **private and not a fork**, the preview warns that GitHub also deletes its forks. [S-7] The warning is shown once, and each such repository's line is marked, so the user sees which ones it concerns. Not shown when every selected repository is public or a fork.

**No copy** [S-7]: with "delete completely", one line says that no local copy will be made.

**Permanence** [AR BR-05, FR-23]: the confirmation prompt (§4.7) states that the deletion is permanent and cannot be undone by RepOps.

[S-7] The wording is final copy by DEV; the ACs check that each numbered statement is present, through catalogue constants the tests can see (as UC-04 S-3). Whether GitHub's own restore of deleted repositories is mentioned is [OQ-5].

### 4.7 Confirmation and cancel

[AR BR-04, BR-05, FR-23, D-019] The prompt states that the action is **permanent** and asks the user to type the **number of repositories** to delete, naming that number ("This action is permanent. Type 4 to delete 4 repositories." is the intent).

- [AD D-056 D-2, A-5] The check is `Preview.Confirm(answer)` in `core/plan`, the only constructor of the confirmed set. Surrounding white space is ignored for the number, including Unicode white space such as U+00A0 (the behavior of the shared `Confirm`, whose reading the owner approved for UC-04, D-060). A leading zero, `+4`, `4.0`, non-ASCII digits, `yes` and empty input are refused.
- [AR BR-04] Any other input, including a wrong number, **cancels**: nothing changes, the user is not prompted again, no request is sent, no folder is created, **no report**, exit `4` [AR NFR-05, FR-14].
- [S-8] The UC-04 prompt rules, applied unchanged to all three prompts of this command (copy choice, folder, confirmation) [AD D-061 D-5, D-062 for UC-04; reused here as a Suggestion]:
  1. the line passed to `Confirm` is **exactly what the user typed**, with its line ending;
  2. **type-ahead is discarded** right before each prompt is written (QA-S3-16, D-051 carried to #14), so a paste or earlier keystrokes never answer it; residual risk as UC-04 §10;
  3. lines are read unbuffered, one byte at a time; a line over **4,096 bytes** including its ending is never an answer: the reader drains through the next newline and the result is "too long" (re-ask at the copy choice; cancel at the folder and confirmation prompts);
  4. end of input before an answer counts as an empty answer (cancel, `4`); a failure to **read** the terminal is exit `1`, nothing changed;
  5. after every ending that does not start the batch, pending input is discarded once more.
- [AD D-060 OQ-1, "#14 follows"] **Signals** (Ctrl+C, Ctrl+Break, SIGTERM) at any prompt, during the preview output or during the folder validation and git check **cancel with exit `4`**, message "cancelled; no repository or folder was changed". RepOps checks for a pending interrupt after reading the answer and before `Confirm`; once `Confirm` accepted, it calls `runBatch` without another check (UC-06 plan §3). A signal after acceptance is UC-06 §4.9 (never `4`).

### 4.8 After the confirmation: UC-06

[AR UC-06 §4.1..§4.12, §5] Everything after an accepted confirmation is UC-06, unchanged: pre-execution credential check, serial processing in display order, progress lines, revalidation, the copy gate (§4.5 there), the reference check and final revalidation (§4.3, §4.4 there; reference check first, S-16), one delete request, no retry, ambiguity, batch stops, interrupt, crash, output failure, the report with copy paths, incomplete folders and restore commands, and the exit status.

**Call-site obligations at `runBatch`** (UC-06 plan §3; slice 6 validation section 10 items 1, 6, 7):

1. [AD D-056 D-2] `runBatch` is called right after `Confirm` returned the confirmed set, with nothing between them; no code path calls `exec.Execute` directly.
2. [AR NFR-01, BR-15] `Session` is this run's session: the guard's, or the one the upgrade returned; `EarlierAccess` is the access token the upgrade replaced, or empty. Both are redacted from every output.
3. [AD UC-06 plan §6.5] `OnCredentials` is set by `runBatch` itself.
4. [AD UC-06 plan §7.1] `GOOS` is `Deps.GOOS`; it selects the form of the restore commands, which this use case shows for real.
5. [AD UC-06 plan §3] `Operation` is the real delete operation, whose `Kind()` equals the confirmed operation: delete, or delete with a copy **into the validated destination folder** (Execute refuses a mismatch of kind or folder). `Copier` is the real copier with a copy, and nil without one.
6. [AD UC-06 §4.2] The pre-execution credential check runs inside `runBatch`; UC-05 adds no refresh of its own. A long stay before the confirmation is handled there (UC-04 S-9, same reasoning).

### 4.9 The local copy

**What is copied** [AR FR-24, BR-08, D-019, D-032], [AD ADR-0006 item 2]: `git clone --bare https://github.com/<owner>/<name>.git <temporary copy folder>`, the URL built **only** from the confirmed snapshot's owner and name, which the revalidation just matched. All branches (`refs/heads/*`) and tags (`refs/tags/*`) with their history; no `refs/pull/*`, no notes or other namespaces (§10), no working tree, no LFS objects, no submodule contents.

**Where and how it is named** [AR FR-24, BR-10], [AD ADR-0006 item 6]:

| Case | Behavior | Detail when it fails ([AD UC-06 §4.11]) |
|---|---|---|
| Temporary folder `<destination>/<name>.repops-incomplete` already exists (earlier run) | Copy fails before git starts; the folder is never reused or deleted, and is reported as incomplete | "local file system error: incomplete copy folder already exists" |
| Target `<destination>/<name>` missing | Clone into the temporary folder, verify, rename | - |
| Target exists and is an empty directory | Used: removed by a **non-recursive** removal that fails if the directory is not empty (QA-S5-4 (b)), then the rename; if the removal fails, the copy fails and the temporary folder is reported incomplete | "local file system error: <sanitized text>" |
| [S-10] Repository name ends with `.repops-incomplete` (ASCII case-insensitive; also refused before the preview, §4.4), or owner or name is not a single valid path segment (ASCII letters, digits, `.`, `-`, `_`; not `.` or `..`; QA-S5-11) | Copy fails before git starts; nothing created | "local file system error: invalid folder name" |
| Target exists and is not empty | Copy fails before git starts; nothing overwritten | "local file system error: target folder is not empty" |
| [S-10] Target or temporary entry exists and is a file, a symbolic link or a junction (any reparse point) | Copy fails before git starts; RepOps never follows it. (Clarified by D-065, SQ-5: this applies to entries inside the destination; the destination folder itself may be a link or junction, §4.4.) | file: "target folder is not empty"; link or junction: "local file system error: path outside the destination folder" |
| Name not valid as a folder name on this OS (Windows reserved names `CON`, `PRN`, `AUX`, `NUL`, `COM0`..`COM9`, `LPT0`..`LPT9` in any case, also with an extension, and names ending in a dot or space) | Copy fails before git starts | "local file system error: invalid folder name" |
| Resolved temporary or target path not a direct child of the destination (QA-A08) | Copy fails before git starts | "local file system error: path outside the destination folder" |
| Windows: this repository's temporary path over the limit (per-repository check, D-034(1)) | Copy refused before git starts | "local file system error: path too long" |
| Destination folder missing at copy time [OQ-2] | Created by the copy step (last level only, [S-10]); a creation failure is that repository's copy failure. If every copy then fails, the empty destination folder remains (§10) | "local file system error: <sanitized text>" |

[H-7] GitHub repository names are unique per owner regardless of letter case (a statement about GitHub, not in FR-24), so two repositories of one batch should never map to the same folder on a case-insensitive file system. The folder checks are the guarantee anyway: a collision would fail "target folder is not empty" or "incomplete copy folder already exists", never overwrite. [AR FR-24] The folder name is the repository name only (no owner, no `.git` suffix).

**Verification** [AR BR-10], [AD ADR-0006 item 4]: `git ls-remote --heads --tags` (same isolation) against `for-each-ref refs/heads refs/tags` in the copy, comparing name and object ID of unpeeled references; `^{}` peeled lines and the symbolic `HEAD` are excluded on both sides. An empty repository is a success when the clone finished and the remote has no references. Success = clone finished without error, references equal, **and** rename done. Anything else is a failed copy (UC-06 §4.5), and the repository is not deleted.

**Reference check before deletion** [AR BR-17], [AD ADR-0006 item 5, UC-06 S-16]: after the 1 s spacing, the same `ls-remote` comparison against the **verified copy**; then the final API revalidation; then the delete request. A reference added, removed or moved since the copy gives `failed` "changed since preview", with the copy path reported, and no delete request. A git failure of the check follows UC-06 §4.4 rows 1, 5, 7, 8 ("revalidation could not be completed" with the specific detail).

**Credential protection** [AR NFR-01, BR-15], [AD ADR-0006 item 3, D-030]: the token reaches git **only** as one `GIT_CONFIG_VALUE_n` entry of the child's environment, as `http.https://github.com/.extraHeader=Authorization: Basic <base64("x-access-token:" + token)>`, scoped to `https://github.com/`. It is never in the arguments, the clone URL, the copy's `config` file, `packed-refs`, `FETCH_HEAD`, logs or any other file, and no credential helper is used (`credential.helper` empty). The copy's `remote.origin.url` is the plain `https://github.com/<owner>/<name>.git`. [AD ADR-0006, ADR-0004] Accepted risk: while git runs, same-user processes can read its environment. (A credential helper re-invoking RepOps was considered and not chosen in ADR-0006; this spec does not reopen it.)

**Git LFS** [AR BR-08, TQ-4 resolved]: not included. A bare clone runs no checkout, so no LFS filter or hook runs and no LFS object or quota is used; LFS pointer files are copied as ordinary git objects. [OQ-6] Recommended: no LFS detection in the preview; the BR-08 warning covers it.

**Disk space** [AR FR-26]: there is no pre-check. A full disk during a copy is that repository's copy failure ("local file system error: ..."), it is not deleted, its temporary folder is reported incomplete, and the batch continues. [OQ-6] covers a size estimate.

**Partial copies and cleanup** [AR BR-10, BR-19], [AD ADR-0006 items 6, 8]: RepOps **never deletes, reuses or repairs** a temporary copy folder or a copy, and never removes anything it did not create. The only removals are: an **empty** target directory, non-recursively, just before the rename (table above); the [OQ-2] check's own probe; and git's isolation folders in the operating system's temporary location. Every failed or interrupted copy that left one reports it as "incomplete copy folder" (UC-06 §4.12); its name ends in `.repops-incomplete` so it stays visibly incomplete after a closed terminal. The next step tells the user to remove it. A verified copy whose deletion then failed, was `not executed` or is `unknown` is kept and its copy path is reported (FR-29).

**Re-running after a failure** [S-10]: a verified copy left by an earlier run makes the next copy of the same repository into the same destination fail with "target folder is not empty" (no overwrite, FR-26), so the repository is not deleted. The user moves the old copy, chooses another folder, or chooses "delete completely" after checking the old copy. §8 lists it.

**Restore commands** [AR FR-29, BR-08], [AD UC-06 §4.12, D-056 D-3, UC-06 plan §7.1]: shown once in the report when at least one verified copy exists, with the path of the first verified copy that can be quoted safely for the user's system (`Deps.GOOS`) or a placeholder, and a line saying that any listed copy path can be used instead.

### 4.10 The copier contract (real `LocalCopier`)

[AD UC-06 plan §4.4] The copier reports observations; the executor owns every table. [S-11] The real copier meets this contract, which carries QA-V86, QA-V87, QA-V88 (residual) and QA-V93 (copier half):

**Results**

1. A verified result has a non-empty copy path that is **absolute**, equal to `<destination>/<name>`, different from the temporary folder, with **no remaining temporary folder** and **no pre-check kind** (QA-V86, QA-V87). The rename is the **last step that can fail**: the copier reports verified if and only if the rename succeeded, and nothing after the rename can turn the result into a failure (QA-S5-16).
2. Every non-verified result that leaves a folder on disk, including a leftover found by the pre-check, sets that folder as the remaining temporary folder (QA-V88 residual); `onTempFolder` is called just before the temporary folder is created and for a leftover that already exists.
3. A pre-check failure starts no git process and creates nothing; it carries exactly one of the five pre-check kinds of UC-06 §4.11.
4. **Interrupted rule** (QA-S5-6): if the context is done when the git process ends, **whatever ended it** (RepOps' own termination, a console Ctrl+C, Ctrl+Break or close event that reached git directly, or an external kill), the result is **interrupted**, never network, local or unclassified, and an interrupted copy returns its temporary folder (QA-V93, QA-V88). A git failure while the context is **not** done follows ADR-0006 item 7. This supersedes ADR-0006 item 7a's "a process kill not requested by RepOps is unclassified" **only** when the context is done; with the context not done, such a kill stays unclassified (never deleted). The same rule applies to the reference check. A pre-check or rename failure that happens before the context is seen as done keeps its own status. Clarified by D-065 (SQ-4): "whatever ended it" includes a git process that **exited normally (status 0)** after the context was done: the result is still interrupted, and the copy is not verified or renamed.
5. Git failures are classified by ADR-0006 item 7 (401, 403, not found, local file system, network, unclassified; `remote:` lines never matched; both 401 and 403 patterns = unclassified), with the last stderr lines as raw text for the sanitized detail. The 403 probes run in the executor, not in the copier.

**Context and process** [AD ADR-0002 item 6, ADR-0006 item 8]

6. The copy and the reference check run on the **signal context**: an interrupt terminates the git **process tree** at once (no remote state changes during a copy).
7. [S-11] **Console signals** (QA-S5-3). Microsoft's documentation ("CTRL+C and CTRL+BREAK Signals") says that Ctrl+C and Ctrl+Break typed at the keyboard are passed to **every process attached to the console** (detached processes are not affected), and that Ctrl+Break is always treated as a signal; Microsoft's "HandlerRoutine callback function" page says that a console close (`CTRL_CLOSE_EVENT`) is likewise sent to every process attached to the console, which the system ends after a 5,000 ms timeout (QA-S5-27). A new process group only inherits the "ignore Ctrl+C" flag; it does **not** stop Ctrl+Break or a console close from reaching git. RepOps therefore **does not guarantee** that git is ended by RepOps only. What it guarantees is the **outcome**, whichever process ends git first: item 4 (interrupted, never deleted, temporary folder reported). [H-4] Starting git without the console (detached, or with no console window; P-5) may keep console events from reaching git; whether DEV does so is P-5, and it is not a pass criterion.

   [S-11] **No orphaned git** (QA-S5-10): every git process of a run ends when RepOps ends or abandons it, on every exit path RepOps controls (normal end, interrupt, crash recovery): RepOps terminates the whole process tree (P-5 proposes the mechanism, for example a Windows job object with kill-on-close and a Unix process-group kill). After a kill of RepOps itself or a closed window, a git process may survive while the operating system allows it (Windows does not end children with their parent); it keeps the token in its environment until it ends, which extends the ADR-0006 accepted risk; it cannot rename anything, so the folder stays `.repops-incomplete` and nothing is deleted. Recorded in §10; observed in AC-29 and AC-35 B4.
8. [S-11] A clone has **no fixed overall time limit** (a large repository may take long; the user can interrupt), but a transfer that makes **no progress** for a bounded time fails as "network error"; `ls-remote` and `for-each-ref` have a time limit. Values and mechanism are DEV's (P-5).

**Invocation and isolation** [AD ADR-0006 items 1, 3, D-029, D-030, D-035]

9. System `git` at least 2.32, found on `PATH`, never a `git` in the current directory (P-6).
10. Environment built from an allowlist (every inherited `GIT_*`, trace and askpass variable dropped; proxy variables kept); `GIT_CONFIG_NOSYSTEM=1`; `GIT_CONFIG_GLOBAL` an empty temporary file; `HOME` and `XDG_CONFIG_HOME` an empty temporary folder; `GIT_ALLOW_PROTOCOL=https`; `GIT_TERMINAL_PROMPT=0`; `GCM_INTERACTIVE=never` (harmless with no helper; kept as the PoC-3 spike did, in case a Git Credential Manager is reached by another path); `LC_ALL=C` and an empty `LANGUAGE`; settings by `GIT_CONFIG_COUNT`: empty `credential.helper` and `core.askPass`, `http.followRedirects=false`, the scoped header, `core.longpaths=true` and `http.sslBackend=schannel` on Windows, and the stall settings of P-5 (clarified by D-065, SQ-2: `http.lowSpeedLimit` and `http.lowSpeedTime`, plan D-5; the test-only `http.sslCAInfo` and `http.schannelUseSSLCAInfo` are covered by the test strategy's QA-A15 amendment and never set in production); empty standard input.
11. git always runs from an empty RepOps temporary folder (in the operating system's temporary location, created and removed by RepOps) with `GIT_CEILING_DIRECTORIES` set, never from the user's working directory, and addresses the copy with `--git-dir` (D-030(b)).

**Untrusted repository content** [S-12]

12. The repository's content is untrusted data. The copy is bare: **no checkout**, so no filter, smudge, LFS or attribute-driven process runs; **no submodule** is fetched (no recursion option); no hook from the repository exists in a clone, and hooks or other settings from the user's configuration are ignored by the isolation. RepOps runs no git command that reads or executes content (only `clone --bare`, `ls-remote`, `for-each-ref`).
13. RepOps does **not** set `safe.directory` (and never `*`). Whether git's ownership check applies at all with an explicit `--git-dir` is **unverified** (git's documentation does not say; QA-S5-23). If it applies and refuses a copy (for example on some network or FAT drives, [H-6]), verification fails and the repository is not deleted: conservative, recorded in §10.
14. RepOps does not enable `fetch.fsckObjects` (P-7): a stricter object check could refuse legitimate old repositories, which would then never be deletable with a copy.
15. Reference names and git output are untrusted text: compared as bytes, shown only redacted and sanitized.

### 4.11 The deletion as a UC-06 `Operation`

This is the declaration UC-06 §4.6 and §4.10 expect from the caller (UC-06 Issue criterion "declares the success response and the state check"). UC-06 owns every classification table; the operation only reports observations. Labels: [AD ADR-0005 item 2] for the endpoint, [S-13], [S-14] and [OQ-4] for what this spec adds.

**Kind.** `plan.Operation` delete, or delete with copy into the validated destination folder. [AD UC-06 plan §3] `Execute` refuses an operation whose `Kind()` differs from the confirmed one.

**Read (revalidation)** [AD ADR-0005 item 2, UC-06 §4.4]: `GET /repos/{owner}/{repo}` built from the confirmed snapshot; complete only if identifier > 0, non-empty owner, name and visibility, and `fork` and `archived` present (UC-06 plan §4.2). [S-13] Visibility must be `public` or `private` (§4.3). `Read` returns the context's error itself (`context.Canceled`) when an interrupt aborted it (QA-V93).

**Change request** [AD ADR-0005 item 2]: `DELETE /repos/{owner}/{repo}`, **no body**, no `Idempotency-Key` or `X-Idempotency-Key` header. [S-13] `owner` and `name` are validated as single path segments (ASCII letters, digits, `.`, `-`, `_`; not `.` or `..`) and anything else is blocked before a connection (UC-06 plan §4.3), reported `NotSent` ("network error"), never `unknown`. It runs on the detached context with its deadline (UC-06 plan §6.7).

**Success response** [S-14]: exactly one response counts as success: **HTTP 204** (observed live in PoC-4, ADR-0005; GitHub's documented response). Any other 2xx (200, 202), a 5xx, an unreadable or unlisted response, and a timeout or network error after a connection was obtained are **ambiguous** (UC-06 §4.6, §4.10).

**Other responses**, unchanged from UC-06 §4.6: 401 "credential rejected" (stop); rate limit (stop); 3xx (PoC-4: 307 after a rename) never followed, never re-sent, "changed since preview"; 403 with `X-GitHub-SSO` (stop); any other 403: one `GET /user` probe needing `repo` **and** `delete_repo` (a missing one is "insufficient permission", detail "a required permission was removed", stop), else "remote authorization refused (HTTP 403)" with GitHub's message; 404 "repository not found"; other 4xx, including GitHub's documented **409** Conflict, "refused by GitHub"; certainly not sent "network error". There is **no archived exception** for deletion (UC-06 §4.7 is visibility only; PoC-4: `DELETE` on an archived repository returns 204).

**State check** [OQ-4], one read-only state check after an ambiguous response (UC-06 §4.10), made of at most **two reads**, neither of them a retry (BR-11, BR-20). `EvidenceID` is the identifier queried (UC-06 plan §4.3).

**Disclosure** (QA-S5-2): `GET /repositories/{id}` is **not documented** by GitHub (the REST "Delete a repository" page and the repository endpoints do not list it). ADR-0005's alternatives table refused to rely on the `/repositories/{id}` form for writes for that reason; PoC-4 observed the read live once (200 after a rename, 404 after a deletion). Any reading that rests on it alone depends on undocumented behavior: if GitHub changed it to answer 404 for everything, option (a) would turn every ambiguous deletion into `succeeded`. The documented read is `GET /repos/{owner}/{repo}` (ADR-0005 item 2, already allowed). Recommended reading, option **(d)** of OQ-4, in this order, first match wins:

| Reads (1: `GET /repositories/{id}` with the confirmed identifier; 2: `GET /repos/{owner}/{repo}` with the confirmed name, only when read 1 is 404) | State | Outcome through UC-06 §4.10 |
|---|---|---|
| Read 1 or read 2 gets 401, a rate limit, a 403 with `X-GitHub-SSO`, or another 403 probed as global | stop cause | `unknown` "verify on GitHub" with the stop cause as detail; the batch stops (D-054 OQ-3) |
| Read 1: 200 whose `id` equals the confirmed identifier (whatever its name: a renamed repository still exists) | not applied | `failed` "change not applied", detail naming the original failure; read 2 is not made |
| Read 1: 404 **and** read 2: 404 | applied (deleted) | `succeeded` |
| Read 1: 404 and read 2: 200, 301 or anything else; read 1: 200 with a different or missing `id`, an unreadable body, 3xx, 5xx, timeout, a 403 probed as repository-specific or undetermined (UC-06 plan A-1), any other result | cannot be determined | `unknown` "verify on GitHub" |

[H-2] With option (d), a deletion is read as applied only when **both** the identifier and the name answer 404. A transfer or rename gives 301 by name (PoC-4), so it is not misread as a deletion; the remaining dependency on the undocumented read is that its 200 is trusted for "not applied", which errs toward reporting a failure, never a false success.

**What counts as unknown.** A delete request that was sent (or may have been) and whose result the state check cannot prove: never `succeeded` without the 204 or both 404s; never `failed` "change not applied" without a 200 by identifier about the confirmed identifier. [AR BR-20, FR-38] A request that certainly never left the machine (no connection obtained, UC-04 H-3) is `failed` "network error" with no state check.

**Spacing** [AD ADR-0005 item 6, UC-06 §4.3]: at least 1 s between delete requests; without a copy it is waited before the revalidation (an interrupt there leaves the repository `not executed`), with a copy before the reference check and final revalidation.

### 4.12 The GitHub client

[AD D-056 D-10, ADR-0005 item 3 amendment] The whole client is already HTTP/1.1 only without connection reuse (#13). UC-05 adds no transport setting. [S-13] The network allowlist gains exactly two entries: `DELETE /repos/{owner}/{repo}` (validated segments) and `GET /repositories/{id}` (a positive decimal identifier taken from the confirmed snapshot, nothing else; needed by OQ-4 options (a), (b) and (d), not by (c)). The state check's name read uses the already allowed `GET /repos/{owner}/{repo}`. The stub test of UC-04 AC-17 is extended to the delete request and the state check (AC-20).

## 5. Exit Status

[AR NFR-05], [AD ADR-0008]. Every scenario maps to one row.

| Scenario | Code | Label |
|---|---|---|
| Help | `0` | [AR] |
| Executed: every outcome `succeeded` | `0` | [AD UC-06 §5] |
| Executed: at least one `succeeded` and at least one `failed`, `not executed` or `unknown` | `3` | [AD UC-06 §5] |
| Executed: no `succeeded` and at least one `failed`, `not executed` or `unknown`, including every pre-execution failure (UC-06 §4.2) | `1` | [AD UC-06 §5] |
| Interrupt, crash, output failure after confirmation | as UC-06 §5 | [AD UC-06 §5] |
| Wrong, declined or empty confirmation; empty copy choice or folder; Esc or Ctrl+C key in the selection view; end of input at a prompt; a too-long line at the folder or confirmation prompt | `4` | [AR BR-04, FR-14, NFR-05], [AD D-050]; prompts [S-4], [S-8] |
| Delete-permission upgrade denied, abandoned, expired or interrupted | `4` | [AR NFR-05], [AD D-039, UC-01 §4.6] |
| Signal at a prompt, during the preview output, the folder validation or the git check; interrupt after the upgrade's write | `4` | [AD D-060 OQ-1]; [S-3] |
| Not an interactive terminal; no connection or rejected; missing `repo`; an upgrade failure other than "cancelled" (UC-01 §4.6 rows); listing failure; interrupt during the listing (D-046); unusable folder (BR-09); a selected name ending in `.repops-incomplete` with a copy ([S-5]); git missing or too old; terminal read or write error; crash before confirmation | `1` | [AR NFR-05, FR-03, FR-21, FR-33, FR-40, BR-09], [AD D-045, D-046, ADR-0006 item 1] |
| Invalid invocation | `2` | [AR NFR-05] |
| `4` once the confirmation was accepted | never | [AD UC-06 §5] |

Zero eligible repositories (exit `0` without a prompt) cannot occur (§4.3).

## 6. Messages

**Shown**: the UC-02/UC-03 messages for terminal, connection, permission and listing; the UC-01 §4.6 upgrade texts (FR-04 permission explanation, device code, warning, token-validity notice, failure messages), unchanged; the copy choice and folder prompts [S-4]; folder and git errors; the preview and warnings [AR BR-03, BR-05, BR-08, BR-12]; the confirmation prompt; the cancel message; from the accepted confirmation on, the UC-06 progress lines, stopping notice, report (copy paths, incomplete copy folders, restore commands) and messages, including the D-059 line.

**Never shown, logged or written to a file RepOps creates** [AR NFR-01, NFR-02, BR-15]: tokens (raw, base64 in each variant, URL-encoded, in the git header form), authorization headers, the keychain value, panic values, stack traces. **No local copy contains any credential** (§4.9). [AR NFR-02] The run's credential values, including the earlier access token of an upgrade, are redacted from relayed GitHub messages, git output and paths.

**Sanitization** [AR NFR-08], [AD ADR-0002 item 7]: every repository name, owner, description, GitHub message, git output, reference name and path is sanitized (UC-02 §3 set, visible escapes) wherever it is shown; one line or entry per repository. Warnings and prompts are constants, never built from GitHub data.

**Message intents** (not final copy), English [AR NFR-12], each saying what to do when known [AR NFR-04]:

| Situation | Intent |
|---|---|
| Not a terminal, no connection, no `repo`, listing failure | UC-02/UC-03 messages |
| Delete-permission upgrade | UC-01 §4.6 messages |
| Interrupt after the upgrade was stored [S-3] | "cancelled; the delete permission was granted and stored; no repository or folder was changed; revoke it at https://github.com/settings/applications if you do not want to keep it" |
| Copy choice re-ask | "type copy to keep a local copy, or nocopy to delete without a copy" (words clarified by D-065) |
| Unusable folder | "the folder <path> cannot be used: <check that failed>; nothing was copied or deleted" |
| Probe could not be removed (clarified by D-065, SQ-7) | "the folder <path> cannot be used: a check file <probe> could not be removed; remove it; nothing was copied or deleted" |
| Windows path too long | "the folder path is too long for a copy of <longest name> on Windows (limit <n> bytes); choose a shorter folder; nothing was copied or deleted" |
| Missing parent folder (QA-S5-13) | "the folder <path> does not exist and its parent folder does not exist either; create the parent folder first; nothing was copied or deleted" |
| Name ending in `.repops-incomplete` with a copy [S-5] | "<owner/name> cannot be copied because its name ends with .repops-incomplete, which RepOps uses for incomplete copies; deselect it or choose delete completely; nothing was changed" |
| git missing or too old | "a local copy needs git <min> or later; install or update git, or choose delete completely; nothing was changed" |
| Confirmation | "This action is permanent and cannot be undone by RepOps. Type N to delete N repositories." |
| Cancel at any prompt | "cancelled; no repository or folder was changed" |
| Terminal could not be read | "the terminal could not be read; nothing was changed; run the command again in an interactive terminal" |
| After confirmation | UC-06 §6 table |

## 7. Acceptance Criteria

Offline ACs use the UC-02 fakes (gateway, credential store, fixed time zone, sentinel secrets), the UC-06 test pieces, the production selection step driven by a fake terminal or the test-only selection step, a controlled clock (`testing/synctest`, D-041), the local TLS stub (offline (stub)) and the local TLS `git http-backend` server with throwaway repositories (offline (real git)). Fixture `F5`: owned repositories `alpha` (private, non-fork; branches `main` and `feature/x`, an annotated tag `v1`, a lightweight tag `v0`), `beta` (public, non-fork), `gamma` (private fork), `delta` (public, archived), `epsilon` (private, no commits), with distinct identifiers. All ACs become mandatory only with the Suggestions and answers they depend on; inline marks keep the dependency visible. A manual or live AC is satisfied only by the evidence the specs README requires; DEV and QA never claim one as done.

**Start, permission and upgrade**

- **AC-01** (FR-03, FR-32, D-040, UC-03 S-9; offline) Given, separately, no stored credential, a credential rejected at `GET /user`, and a connection removed by `logout` just before the run, when the delete command runs, then it fails with the UC-01 message telling how to connect, no upgrade, listing, selection, prompt or repository request happens, no folder is created, exit `1`. Given standard input or output not a terminal, then the UC-03 S-9 message, the store is not read, no request, exit `1`. Help works without a terminal; an invalid invocation exits `2`.
- **AC-02** (FR-33, UC-01 S-18; offline) Given a credential with `repo` and `delete_repo`, then no upgrade text appears and no device-code request is made. Given a credential without `repo`, then "insufficient permission", exit `1`, and neither the upgrade, the listing nor the preview is reached.
- **AC-03** [OQ-1] (FR-04, FR-33, D-040, D-045; offline) Given a credential with `repo` only, when the delete command runs, then the FR-04 delete-permission text (including "stays granted until revoked") is shown before the device code, the device-code request asks for `repo delete_repo`, and the upgrade completes **before any listing request** (the gateway log shows the device flow and its validation before the first listing page); after approval the store holds the new credential, the token-validity notice with the settings link is shown, the listing uses the new token, the selection, prompts, preview and typed confirmation still follow, and `runBatch` receives the upgraded session and the earlier access token (AC-17).
- **AC-04** (FR-33, NFR-05, D-039, D-044, D-045; offline) Given a credential with `repo` only and the upgrade, separately, denied, abandoned, expired, and interrupted while waiting, then the command ends with exit `4`, the store is unchanged, no listing or repository request is recorded, and no file or folder was created. Given, separately, approval by another account, a new token without `delete_repo`, a new token without `repo`, a rejected new token, a keychain write failure, a network failure, a rate limit and a non-rate-limit 403 on the validation, then the UC-01 §4.6 message, exit `1`, the previous entry kept, no listing request, nothing created.
- **AC-05** [S-3] (D-043, D-060 OQ-1; offline) Given the fake store cancels the run's context inside the upgrade's write, then the store holds the complete new credential, the command prints the S-3 message (granted and stored, nothing else changed, how to revoke), makes no listing request and exits `4`. Given an interrupt during the listing that follows a successful upgrade, then exit `1` (D-046).

**Copy choice and folder**

- **AC-06** [S-4] (FR-20, BR-09; offline) Given a selection, when the user types `copy` or `nocopy` (clarified by D-065) in any ASCII case with surrounding spaces, then the run continues with that choice; the folder prompt appears **only** after the copy word. Given a typo, `yes`, `1` or a 4,097-byte line, then a short message and the prompt again, with the selection kept. Given empty input, end of input or Ctrl+C, then cancel: no request after the listing, nothing created, no report, exit `4`. There is no default.
- **AC-07** [OQ-2], [S-4], [S-5] (FR-14, FR-21, BR-09; offline, with a temporary directory tree) Given, separately: an existing writable folder; a relative path; a path between one pair of ASCII double quotes; a missing folder whose parent exists (including a missing folder directly under a drive root on Windows, where the default access rules let users create folders but not files, QA-S5-13); then the run reaches the preview, which shows the absolute, cleaned path, and **nothing remains** that the check created (the missing folder still does not exist; per [OQ-2] option (a) the probe is gone). Given, separately: a path that names a file; an existing folder that cannot be written; a missing folder whose parent does not exist (message "create the parent folder first"); a path containing a control character (written in the test as a `\u` escape); on Windows a device path, an alternate-data-stream path, a segment ending in a dot or a space, and a segment named `COM0` or `lpt1.txt`; then a short error naming the folder and the check, no preview, no report, nothing created, exit `1`. Given empty input, end of input or Ctrl+C at the folder prompt, then cancel, exit `4`.
- **AC-08** (FR-21, BR-09, D-034, D-035; offline, Windows rule tested on every OS through the injected `GOOS`) Given a selection whose longest name is `n` bytes and a folder for which the temporary path of that name is exactly 220 UTF-8 bytes, then the folder is accepted; one byte more, refused as unusable (exit `1`, nothing created, no report). A folder within 220 characters but over 220 UTF-8 bytes (non-ASCII) is refused. The check uses the **longest** selected name, not the first. With `GOOS` not Windows, no length check applies.
- **AC-09** [S-5] (ADR-0006 item 1; offline, fake git runner) Given "keep a local copy" and, separately, no runnable `git` and a `git --version` below 2.32, then a short error naming the minimum version before the preview, exit `1`, nothing created in the destination. Given a successful check, then the isolation folders it used were in the operating system's temporary location and no longer exist afterwards. Given "delete completely", then no git process is started at any point of the run (the runner records none).

**Preview and warnings**

- **AC-10** (FR-22, BR-03, BR-08, BR-12, BR-13; offline) Given `F5` fully selected with "keep a local copy", then the preview names the operation, the number 5, the absolute destination folder and that a local copy will be made; lists the five repositories by full name, each with its visibility and, for `gamma` and `delta`, the fork and archived markers; shows **no skipped line** (forks and archived are eligible); shows the four BR-08 statements of §4.6, including [S-7] that notes and other references are not included; shows the BR-12 warning once and marks `alpha` and `epsilon` (private, non-fork) and not `gamma` (private fork) or `beta`, `delta` (public); and the gateway recorded no request after the listing. With "delete completely": no BR-08 statements, the [S-7] "no local copy" line, BR-12 as before. Selecting only `beta` and `gamma`: no BR-12 warning. Given a 100-character name and 150 repositories, every name is printed in full, one per line.

**Confirmation and cancel**

- **AC-11** (FR-23, BR-04, BR-05, D-056 A-5; offline) Given 4 selected, then the prompt contains the permanence statement and the number 4; `4`, ` 4 `, `4` with CRLF and `4` with U+00A0 around it proceed; `3`, `5`, `yes`, `y`, `04`, `+4`, `4.0`, a non-ASCII digit four and empty input cancel: nothing sent after the listing, nothing created, no report, exit `4`, no second prompt.
- **AC-12** [S-8] (QA-S3-16, D-051; offline, fake terminal) (1) Stale input `4\n` pending when the confirmation prompt is about to be written: discarded before the prompt, not taken as the answer. (2) A paste `copy\nC:\tmp\n4\n` at the copy choice: the choice takes `copy`, the folder line and `4` are discarded before the folder prompt is written, and the folder prompt waits. (3) `Confirm` receives exactly the typed line; a fake terminal answering a wrong text starts nothing. (4) A line of 4,095 spaces, `4` and `x\n` at the confirmation cancels (too long), and the reader consumed through the newline; at the copy choice the same shape asks again. (5) A `bufio` reader mutant fails case (2).
- **AC-13** [S-8] (FR-14, NFR-05, D-050, D-060 OQ-1; offline) Given each cancel of this use case (Esc or Ctrl+C key in the view, empty copy choice, empty folder, wrong or empty confirmation, end of input at each prompt, a signal at each prompt, during the preview output, during the folder validation and during the git check), then no repository request after the listing, no copy, no folder or file left on disk, the store unchanged (except a completed upgrade, AC-05), no report, exit `4`; a terminal read error at a prompt gives `1`. A signal after the accepted answer is UC-06's (UC-06 AC-15). In-process the signal is delivered as production maps it; a real Ctrl+Break reaches a test-helper child on Windows when a console exists (otherwise "not verified"). Real SIGINT and SIGTERM are AC-36 (CI).

**Execution: call site and operation**

- **AC-14** (FR-23, FR-27, FR-29, BR-17; offline, through the CLI dispatch with the real delete `Operation`, a fake repository gateway and a controlled clock) Given `alpha` and `beta` with "delete completely", confirmed with `2`, then the gateway log shows for each, in display order, a revalidation `GET` then exactly one `DELETE` with no body; the second `DELETE` is at least 1 s after the first and the wait ends before the second revalidation; a progress line precedes each repository; the report has 2 `succeeded` entries and the totals; no copy path and no restore commands; exit `0`.
- **AC-15** (FR-24, FR-25, FR-27, FR-29, BR-08, BR-10, BR-17; offline (real git), through the CLI dispatch with the real copier, a fake repository gateway and the local git server serving `alpha` and `epsilon`) Given "keep a local copy" into a destination whose path contains a space, confirmed with `2`, then for each repository the order is revalidation, clone, verification, rename, spacing, reference check, final revalidation, `DELETE`; afterwards `<destination>/alpha` is a bare repository whose `refs/heads/*` and `refs/tags/*` equal the server's (names and object IDs, annotated tag unpeeled) as captured before the deletion; `<destination>/epsilon` is a bare repository with no references; no `.repops-incomplete` folder remains; both are `succeeded` with their **absolute** copy paths; the restore and re-publish commands appear once, quoted for the system, and running the `git clone` line in a real shell of the test machine gives a working copy with `main` and `feature/x` as remote-tracking branches and both tags; [OQ-9] the two re-publish lines, run against a throwaway bare remote, push both branches and both tags (also with `safe.bareRepository=explicit` set; OQ-9 (a), D-064).
- **AC-16** (FR-25, FR-26, BR-10, BR-11; offline (real git)) Given 3 repositories with a copy where the copy of repository 2 fails, then repository 2 has no `DELETE`, is `failed` "local copy failed" with its detail, its incomplete folder (if any) is reported, and repositories 1 and 3 are deleted; exit `3`.
- **AC-17** [S-1] (D-056, UC-06 plan §3, slice 6 section 10 item 1; offline) Given a fake that records the `runBatch` configuration, then it is called once, directly after an accepted `Confirm`, with: the upgraded session and the **earlier access token** after an upgrade (and the guard's session with an empty earlier token without one); `GOOS` equal to `Deps.GOOS`; the confirmed set built by `Confirm`; the real delete `Operation` whose `Kind()` equals the confirmed operation, including the destination folder; the real copier with a copy and none without; it is never called on a cancel; no other code path calls `exec.Execute`. The earlier token, raw and encoded, appears in no output of a run that redacts it.
- **AC-18** [S-13], [S-14] (FR-27, FR-31, FR-35, FR-38, BR-18, BR-20; offline (stub), real operation and adapter, one case at a time on repository 2 of 3) Given the `DELETE` answered with: 204; 200; 202; 500; an unreadable response; a timeout after a connection was obtained; 307 with a `Location`; 404; 403 with `X-GitHub-SSO`; a 403 whose probe returns 200 with `repo` and `delete_repo`; a 403 whose probe returns 200 without `delete_repo`; 409; 422; then: 204 is `succeeded` with no state check; 200, 202, 500, unreadable and timeout get one state check (AC-19); 307 is `failed` "changed since preview" and the `Location` target receives no request; 404 "repository not found"; SSO stops the batch "access restricted by GitHub"; the first probed 403 is `failed` "remote authorization refused (HTTP 403)" with GitHub's message and the batch continues; the missing scope stops the batch "insufficient permission" with "a required permission was removed"; 409 and 422 are `failed` "refused by GitHub" with GitHub's message. Exactly one `DELETE` is recorded for repository 2 in every case, with no body and no idempotency header; repositories 1 and 3 behave per UC-06 §4.8.
- **AC-19** [OQ-4] (FR-38, BR-20, BR-11, UC-06 §4.10; offline (stub)) Written for the recommended option (d); rewritten if the owner chooses another. Given an ambiguous `DELETE` on repository 2 of 3, and the identifier read `GET /repositories/{id}` for the **confirmed identifier** answered, one case at a time, with: (i) 404, then the name read `GET /repos/{owner}/{repo}` answered 404; (ii) 404, then name read 200; (iii) 404, then name read 301; (iv) 404, then name read 500; (v) 404, then name read 401; (vi) 200 with the confirmed `id` and the same name; (vii) 200 with the confirmed `id` and another name; (viii) 200 with another `id`; (ix) an unreadable body; (x) 301; (xi) 500; (xii) a timeout; (xiii) 401; (xiv) a rate limit; then: (i) `succeeded`; (vi), (vii) `failed` "change not applied", detail naming the original failure, with **no** name read; (ii), (iii), (iv), (viii)..(xii) `unknown` "verify on GitHub"; (v), (xiii), (xiv) `unknown` with the stop cause and the batch stopped. The name read is made only after a 404 by identifier; at most two reads; exactly one `DELETE` is recorded.
- **AC-20** [S-13] (FR-35, NFR-10, ADR-0005 item 3, D-056 D-10; offline (stub)) Given the production constructor with only the test root certificate added, against a stub that offers `h2`, then the `DELETE` and the state check negotiate HTTP/1.1; when the stub drops the connection after reading the `DELETE`, exactly one `DELETE` arrived; two consecutive requests use two connections. Given the allowlist, then `DELETE /repos/{owner}/{repo}` and `GET /repositories/{id}` with a valid owner, name and positive decimal identifier are allowed; a name with `/`, `..`, `%2f`, a space or a control character, an identifier `0`, `-1`, `1/2` or with letters, and any other path or method are blocked before a connection. A blocked or never-connected `DELETE` reports `NotSent` (`failed` "network error", no state check); a dropped connection after the request is ambiguous.
- **AC-21** [S-13] (BR-17, FR-34, QA-V93; offline) Given the revalidation read returns, separately: another identifier; another name; a fork flag that changed; a visibility that changed; a missing `fork` or `archived` field; visibility `internal`; `visibility` and `private` that disagree; `archived` changed from false to true; then the first four are `failed` "changed since preview", the next three `failed` "revalidation could not be completed", and the archived change proceeds to the deletion; no copy and no `DELETE` in the failing cases. Given an interrupt during the read, then `Read` returns `context.Canceled` itself and the repository is `failed` "interrupted". Given an interrupt while the `DELETE`, the state check or the 403 probe is pending, then each runs on a context that is not done and has a deadline, finishes, is not re-sent, and the repository gets its real outcome.

**The copy, the copier and git**

- **AC-22** [S-11] (QA-V86, QA-V87, QA-V88, QA-V93, UC-06 AC-17; offline (real git) and offline contract tests of the real copier) Given the real copier, then: a verified result has an absolute path equal to `<destination>/<name>`, different from the temporary folder, no remaining folder and no pre-check kind; every failed result that left a folder (git failure, verification mismatch, failed rename, leftover found by the pre-check) reports it, and `onTempFolder` was called before the folder was created; a pre-check failure started no git process and created nothing; cancelling the context during the clone and during the reference check returns "interrupted" (never network, local or unclassified), terminates the git process tree (no git process of that run remains), and the interrupted copy returns its temporary folder, which exists on disk while `<destination>/<name>` does not. [QA-S5-6] Given the git process is killed **by the test** (not by RepOps) while the context is done, then the result is "interrupted" with the temporary folder; given the same kill while the context is **not** done, then the result is "unclassified git failure" and the repository is not deleted. Clarified by D-065 (SQ-8): the requirement that the rename is the last failable step (QA-S5-16) is met by the AC-32 review that no failable call follows the no-replace rename, and by a test that a successful rename returns verified (nothing failable can be injected after it).
- **AC-23** (NFR-01, BR-15, ADR-0006 item 3, QA-A01, QA-A02, D-030; offline (real git)) Given the local server requiring `Authorization: Basic base64("x-access-token:" + sentinel)`, then the clone succeeds (the token was used); the sentinel, its base64 forms, its URL-encoded form and the header form appear in **no file** under the destination folder (including each copy's `config`, `packed-refs`, `FETCH_HEAD` and `logs`), in no git argument, in no output, and in the environment of each git process only as the one scoped `GIT_CONFIG_VALUE_n`; each copy's `remote.origin.url` has no user information; the production constructor scopes the header to `http.https://github.com/` and sets no unscoped `http.extraHeader`. Given hostile settings (a global config with `url.<x>.insteadOf` to another port, a system config, `GIT_CONFIG_PARAMETERS`, `GIT_TRACE`, `GIT_CURL_VERBOSE`, `GIT_ASKPASS`, a working directory inside a repository whose local config adds an `insteadOf` and an `extraHeader`; and, added for QA-S5-9, `GIT_TEMPLATE_DIR` and a global `init.templateDir` pointing at a template whose hooks write a marker file, a global `core.hooksPath` with the same hooks, `GIT_EXEC_PATH` pointing at a folder with a fake helper, `GIT_SSL_NO_VERIFY=1`, a global `http.sslVerify=false` with a server certificate that is not trusted, and global `clone.*` and `remote.origin.partialclonefilter` defaults), then each is ignored (no marker file, the untrusted certificate is refused, the copy is complete) (each with a control run that shows the setting is effective on plain git); a redirect is not followed; `http://` and `file://` are refused before any request; a rejected credential never prompts.
- **AC-24** [S-12] (security, ADR-0006; offline (real git)) Given a served repository containing a `.gitmodules` pointing at a second server path, a `.gitattributes` with `filter=lfs` and a custom filter, LFS pointer files, symbolic-link entries and a file whose path looks like `.git/hooks/post-checkout`, and a hostile global config defining that custom filter as a command that writes a marker file, then the copy is bare with no working tree, the second server path and any LFS endpoint receive **no request**, the marker file is never created, and the copy verifies and is deleted normally.
- **AC-25** [S-10] (FR-26, BR-10, BR-11, ADR-0006 item 6; offline (real git) on the test machine, offline fakes for the cases a machine cannot produce) Given one repository per case in a batch of several: target exists and not empty; target exists and empty (used, the copy succeeds); target is a file; target is a symbolic link (and on Windows a junction) to a folder outside the destination; temporary folder already exists; name `CON`, `aux`, `nul`, `nul.txt`, `COM0` and `lpt1` on Windows; a name ending in `.repops-incomplete` reaching the copier (defense in depth, AC-37); an owner or name that is not a single valid path segment given to the copier directly (QA-S5-11); a path over the limit for that repository only (Windows, pre-check); a path-length failure **during** the clone (scripted local error; FR-26); a full disk (scripted local error, or a size-limited volume where DEV has one, P-8); an empty target whose non-recursive removal fails because a file appears in it; clarified by D-065 (SQ-10): a file, a link (junction on Windows) or a non-empty directory that appears at the target during the clone; then each is `failed` "local copy failed" with exactly its §4.9 detail, the link is never followed (nothing is written outside the destination), existing folders are untouched, the temporary folder is reported incomplete where one exists, the repository is not deleted, and the others are processed.
- **AC-26** (FR-26, FR-31, FR-34, FR-36, BR-10, BR-17, BR-18, D-036, D-037; offline (real git), plus the API stub or fake for the probes) Given the local server answering git, on the clone and separately on the reference check, with: 401; 403 whose probes say repository-specific; 403 whose probes say global; 403 with an ambiguous probe; 404; a closed connection (network); a server error body with `remote: Permission denied` lines; an unrecognized failure; and a 301 to another path (a rename between the revalidation and the clone, QA-S5-24); then the 301 case is not deleted and its detail is recorded as observed (expected "unclassified git failure: ..."), and the other clone cases give `failed` "local copy failed" with, respectively, a batch stop "credential rejected", "remote authorization refused (HTTP 403)", the global stop reason, "...; cause could not be determined", "remote authorization refused (repository not found or not accessible)", "network error: ...", a detail that is **not** "local file system error" for the `remote:` text, and "unclassified git failure: ..."; the reference-check cases give the same details under "revalidation could not be completed" (UC-06 §4.4), with the copy path reported and no `DELETE`. Each pattern test records the `git --version` used (D-036 safeguard 3). The classifier's local file-system patterns are also tested with **real** git stderr text for a full disk (`No space left on device`) and a long path (`Filename too long`), recorded from a size-limited volume or CI temporary file system and kept as fixtures with their git version (QA-S5-15).
- **AC-27** (BR-10, BR-17, FR-34, ADR-0006 items 4, 5; offline (real git)) Given a server hook that pushes a new commit to `feature/x` after the clone and before the verification, then the copy fails with "copy verification failed" and the repository is not deleted. Given a push after the verified copy and before the reference check (new commit, new branch, deleted tag, moved tag; one case each), then `failed` "changed since preview", copy path reported, no `DELETE`. Peeled `^{}` lines and `HEAD` never cause a mismatch. Clarified by D-065 (SQ-10): a reference list that is larger than the capture limit, malformed, or holds a duplicate fails the copy (and, at the reference check, the check), and the repository is not deleted.

**Interrupt, terminal closure and the end-to-end UC-06 set**

- **AC-28** (FR-37, BR-19, NFR-05, UC-06 AC-15, AC-23; offline (real git), child process) Given a test-helper child running the delete command's batch with the real copier against a local server slowed so that the clone of repository 2 of 3 takes several seconds, when a real Ctrl+Break arrives during that clone (Windows, when the run has a console; otherwise recorded as "not verified"; SIGINT on Unix is AC-36), then **whichever process ends git first** (QA-S5-3, QA-S5-6): no git process of the run remains, repository 2 is `failed` "local copy failed" with detail "interrupted" (never unclassified), it has no `DELETE`, its incomplete folder is reported and exists on disk, `<destination>/<repo2>` does not exist, repository 3 is `not executed` "interrupted", the report reaches standard output, and the exit code follows UC-06 §5 (`3` when repository 1 `succeeded`). A second interrupt changes nothing. **Observation, not a pass criterion:** whether git died from the console event itself or was ended by RepOps ([H-4], P-5).
- **AC-29** (FR-37, BR-19, TQ-3, UC-06 §8.2; offline (real git), child process) Given the same setup, when the parent kills the child during the clone of repository 2, then the child's request log has no `DELETE` for repository 2 or 3, `<destination>/<repo2>` does not exist, and a `<repo2>.repops-incomplete` folder may remain. No report is required. **Observation, not a pass criterion** (QA-S5-10): whether a git process of the killed run is still running afterwards and for how long; the test ends it in cleanup.
- **AC-30** (re-verification, see the map; offline through the CLI dispatch with the real operation and copier, fakes or the stub at the API side, and the real executor) Given a batch of 5 with a copy, then: (1) FR-28, FR-30: one refused deletion leaves the others `succeeded`, exit `3`; all refused, exit `1`; one entry per repository, `not executed` apart from `failed`, totals; (2) FR-29: a verified copy whose deletion fails, is `not executed` (batch stop) or `unknown` still shows its copy path, and the restore commands appear once; (3) FR-31: each reason and detail of AC-18, AC-19, AC-25, AC-26 appears as separate labeled fields; (4) FR-34: renamed (301), recreated (new id), transferred and gone (404) at the **first** revalidation give "changed since preview" with no clone; the same at the **final** revalidation give it with the copy path and no `DELETE`; (5) FR-35: at most one `DELETE` per repository in every case; (6) FR-36, BR-18: a 401, a rate limit with reset time, a global 403 and a removed `delete_repo` on repository 3 (on its read, its git step and its `DELETE`, one at a time) stop the batch: 3 `failed` with the reason and its copy path or incomplete folder, 4 and 5 `not executed` with it, 1 and 2 keep `succeeded`, exit `3`; a renewed credential whose save fails gives all `not executed` "credential could not be saved", exit `1`; (7) FR-38: the timeout cases of AC-19; (8) a panic injected during the copy of repository 2 gives the partial report with its incomplete folder, and after its copy, its copy path (UC-06 AC-17), with no panic value.
- **AC-31** (NFR-01, NFR-02, NFR-08, BR-15, QA-V87; offline) Given names, descriptions, GitHub messages, git stderr, reference names and a destination path containing ANSI and OSC sequences, CR/LF, U+202E, U+200B and the run's sentinels (session, earlier, stored, renewed tokens; raw, base64, URL-encoded, git header form), then no raw control character and no sentinel appears in the prompts, preview, progress lines, report, restore commands or errors; each repository is one line or entry; the restore commands use the real absolute copy path from the copier, quoted per system (UC-06 plan §7.1), or the placeholder when it cannot be quoted safely.
- **AC-32** (FR-34, FR-35, ADR-0002, UC-06 AC-24; review) Given the code and message catalogue, then: the confirmed set is built only by `Confirm` from the typed line; `runBatch` is the only caller of `exec.Execute`; the upgraded session and the earlier token reach `batchConfig`; `Deps.GOOS` reaches `batchConfig.GOOS`; the `DELETE` has no body, no retry path and no redirect-following; the copy choice has no default and an unset choice cannot reach the preview; before the confirmation nothing writes to disk except [OQ-2]'s check (removed at once) and the git check's isolation folders in the operating system's temporary location (removed when it ends), and nothing writes in the destination or its parent except [OQ-2]'s check; the copier never deletes or reuses a temporary copy folder or a copy, has **no recursive removal** in the destination (the only removal there is the non-recursive removal of an empty target), never sets `safe.directory`, validates owner and name as single segments and refuses the `.repops-incomplete` suffix, and builds the clone URL only from the confirmed snapshot; the rename is the copier's last failable step; clarified by D-065 (SQ-10): the rename never replaces an existing entry, and the only removal in the destination is a directory-only removal of an empty directory; no "yes to all" option; every message is English with a next step; warnings and prompts are constants.

**Live, manual and CI**

- **AC-33** [S-16] [OQ-7] (FR-03, FR-04, FR-24, FR-27, FR-28..FR-30, FR-33, FR-34, FR-35, NFR-01, BR-10, D-040 AC-32b; **live**, machine account `yeahOkLu23` only, never the owner's personal repositories, the exact operation list approved by the owner **before** the run, D-026) Procedure and evidence below. Pass criteria: every step's expected result observed; the GitHub state seen independently matches the report; the copies match; no credential found in any copy; every preview listed exactly the expected fixtures by full name; and the **inventory** of the machine account's repositories after D7 equals the inventory before D0 minus the four fixtures (QA-S5-5).
- **AC-34** [S-8] (FR-14, FR-20, FR-23, BR-04, NFR-08, QA-S3-16; **manual**, real Windows terminals: Windows Terminal, PowerShell/conhost, cmd; offline harness data, no GitHub) The owner follows "Manual steps A".
- **AC-35** [S-17] (FR-29, FR-37, BR-08, BR-19, NFR-05, slice 6 section 10 items 4, 5; **manual**, real Windows terminals; harness with the real copier against a local git server) The owner follows "Manual steps B", including step 5, closing a Windows Terminal tab during a real copy (clarified by D-066).
- **AC-36** (NFR-03; CI) The offline ACs, including the real-git ones, pass on Windows, macOS and Linux runners, with the UC-06 Unix child tests, real SIGINT and SIGTERM in the AC-13 and AC-28 child scenarios (moved here so that each AC has one level, QA-S5-21), the closed-pipe test, `-race`, the translated-locale git test (D-036 safeguard 1) and the Windows path-limit boundary test (ADR-0006). *Until CI exists (separate owner authorization), Windows only (D-025).*

**Added in revision 2** (placed here so the numbers above stay stable)

- **AC-37** [S-5], [S-10] (BR-10, FR-26, QA-S5-1; offline, plus offline (real git) for the copier part) Given "keep a local copy" and a selection containing a repository named `alpha.repops-incomplete` (and, separately, `ALPHA.Repops-Incomplete`), with or without `alpha`, in either order, then the run ends **before the preview** with the message naming it, nothing copied, deleted or created, no report, exit `1`. Given the same selection with "delete completely", then the preview lists it as any other repository and it can be deleted. Given the copier is called directly with such a name, then it refuses with "local file system error: invalid folder name" before git starts and creates nothing. Given a destination that already holds a folder `alpha.repops-incomplete` that is a complete bare copy from an earlier run, and `alpha` is copied, then `alpha` fails "incomplete copy folder already exists" and is not deleted, the folder is untouched, and (unchanged UC-06 behavior) it is reported as an incomplete folder; §8 records this case.

### Re-verification map

[AD UC-06 §1, §12, D-054 OQ-5; slice 6 validation section 10; Issue #14 criteria] What UC-06 and UC-01 verified only at capability level, and where it is re-verified here.

| Requirement or item | Offline here | Live or manual here |
|---|---|---|
| FR-03 (no connection fails before any repository request), FR-32 | AC-01 | AC-33 D6 |
| FR-33 (starting a deletion triggers the request; declining changes nothing) | AC-02, AC-03, AC-04 | AC-33 D1, D2 (AC-32b) |
| AC-32b (live upgrade, UC-01) | - | AC-33 D0..D3 |
| FR-13, FR-14 (end to end) | AC-06, AC-07, AC-13 | AC-34 |
| FR-28, FR-30 | AC-14, AC-16, AC-30.1 | AC-33 D3, D4, D5 |
| FR-29 (report, copy path even when the deletion did not happen, restore commands) | AC-15, AC-30.2, AC-30.8, AC-31 | AC-33 D3, AC-35 B2 |
| FR-31 (reasons and git details, real git) | AC-18, AC-25, AC-26, AC-30.3 | AC-33 D4 (one pre-check detail) |
| FR-34 (first and final revalidation, reference check) | AC-21, AC-27, AC-30.4 | AC-33 D3 (real revalidation and reference check match) |
| FR-35 | AC-18, AC-20, AC-30.5 | AC-33 (one `DELETE` per repository) |
| FR-36 (including git 401 and a removed `delete_repo`) | AC-26, AC-30.6 | - (not provoked live) |
| FR-37 (interrupt during a real copy; terminal closed during a real copy) | AC-28, AC-29 | AC-35 B1, B4 |
| FR-38 | AC-19, AC-30.7 | - (not provoked live) |
| Real git failure details of the copy and of the reference check (UC-06 §4.4, §4.5, §4.11) | AC-26, AC-27 | - |
| Call site: session, earlier token, `Deps.GOOS`, `OnCredentials` (slice 6 item 1) | AC-17, AC-32 | - |
| Real `LocalCopier` contract: QA-V86, QA-V87, QA-V88 residual, QA-V93 copier half; "no verified copy folder exists" after a kill (slice 6 item 2) | AC-22, AC-29 | - |
| QA-V93 operation half for the delete operation | AC-21 | - |
| Report with real copy paths per system (slice 6 item 6, QA-V87) | AC-15, AC-31 | AC-35 B2 |
| Declined confirmation gives exit `4` (slice 6 item 7) | AC-11, AC-13 | AC-33 D2, AC-34 |
| Restore commands pasted in PowerShell, cmd and bash (slice 6 item 5) | AC-15 (one shell) | AC-35 B2 |
| A real closed pipe (slice 6 item 4) | - | AC-35 B3 (standard error only, [OQ-8]) |
| Unix child tests, SIGPIPE, `-race` (slice 6 item 3) | AC-36 (CI) | - |
| NFR-01 over every local copy | AC-23 | AC-33 D3 |

### Live procedure (AC-33) [S-16] [OQ-7]

Pending the owner's approval of this exact list, nothing below is authorized. Rules (as UC-04 AC-23): machine account only, the browser signed in as `yeahOkLu23` and **verified before any authorization**; only the fixture repositories named below, created by the owner for this purpose, with no data of value; the shipped binary built from `./cmd/repops` at the checked commit with `GOTOOLCHAIN=local` and no build tags; local folders in a temporary location outside the repository; evidence as repository names, exit codes, outcomes, reference lists and pass or fail only, never tokens; the owner's personal repositories are never named. The delete command does not print the connected account, so D0 shows "connected as `yeahOkLu23`" and the later steps follow with no `login` or `logout` in between (except D6); the fixture names exist only in that account.

**Inventory** (QA-S5-5; the pass method for "nothing else changed"): before D0 and again after D7, the owner records the **full list of repository names** of the machine account from its repositories page in a browser signed in as `yeahOkLu23` (names only; private names of the machine account are test data, not the owner's personal repositories). Pass: the list after D7 equals the list before D0 minus exactly the four fixtures.

**Abort rule at every preview** (QA-S5-5): in D2, D3, D4 and D5 the owner checks, before typing anything, that the preview lists **exactly** the expected full names (`yeahOkLu23/repops-e2e-del-...`, as written in that step) and nothing else, with the expected copy choice and folder. If it does not, the owner types a wrong answer (for example `0`), which cancels with exit `4`, and **stops the procedure**; the step is recorded as failed. The full names in the preview also confirm the account before every write.

**Independent checks** (not RepOps): the machine account's repositories page in a browser signed in as `yeahOkLu23` (exists or not); for the public fixture also an unauthenticated `GET https://api.github.com/repos/yeahOkLu23/<name>` (200 exists, 404 gone); for copies, the owner's own `git` on the local copy folder.

**Fixtures** (created by the owner in the web UI; each creation is a write inside this approval; names are placeholders until approved): `repops-e2e-del-a` (private, initialized with a README, plus a branch `feature-x` and a tag `v0.1` created through the web UI); `repops-e2e-del-b` (public, initialized with a README); `repops-e2e-del-c` and `repops-e2e-del-d` (private, initialized with a README). Before D3 the owner writes down the branches and tags of `del-a` as shown in the web UI. Local: `F1` = a folder path that does not exist yet; `F2` = an existing folder containing a non-empty subfolder named `repops-e2e-del-d`.

| Step | Operation | Expected |
|---|---|---|
| Pre | Inventory before (above); the fixtures exist; `F1` does not exist; `F2/repops-e2e-del-d` holds a file | recorded; not a pass criterion by itself |
| D0 | RepOps authorization revoked on the machine account at https://github.com/settings/applications (so the upgrade triggers); `logout`, then `login` as the machine account (scope `repo` only) | connected as `yeahOkLu23` |
| D1 | Run the delete command; at the device code, press Ctrl+C without entering it | the delete-permission text (including "stays granted until revoked") before the code; cancelled, exit `4`; no selection shown (AC-32b abandonment) |
| D2 | Run it again; enter the code in the machine-account browser and approve; select `del-a`; choose "keep a local copy", folder `F1`; at the preview, type `2` (wrong) | token-validity notice with the link; selection shown (listing works with the new credential); preview shows exactly `yeahOkLu23/repops-e2e-del-a` (abort rule), `F1` as an absolute path, the BR-08 and BR-12 warnings; cancelled, exit `4`; `del-a` still exists; `F1` does not exist (AC-32b approval and decline) |
| D3 | Run it again; select `del-a` and `del-b`; "keep a local copy", folder `F1`; type `2` | **no** upgrade text (scopes observed through behavior); the preview lists exactly `yeahOkLu23/repops-e2e-del-a` and `yeahOkLu23/repops-e2e-del-b` (abort rule); both `succeeded`, exit `0`; report shows two copy paths and the restore commands. Independent checks: both repositories gone (browser; `del-b` 200 before and 404 after); `F1` holds `repops-e2e-del-a` and `repops-e2e-del-b`, no `.repops-incomplete`; `git clone F1/repops-e2e-del-a <work>` gives the branches and the tag written down before D3; NFR-01: a case-insensitive search of every file under `F1` for `gho_`, `ghu_`, `ghr_`, `x-access-token`, `eC1hY2Nlc3MtdG9rZW46` (the base64 of `x-access-token:`), `authorization` and `extraheader` finds nothing; each copy's remote URL is `https://github.com/yeahOkLu23/<name>.git` with no user information |
| D4 | Select `del-d`; "keep a local copy", folder `F2`; type `1` | the preview lists exactly `yeahOkLu23/repops-e2e-del-d` (abort rule); `failed` "local copy failed", detail "local file system error: target folder is not empty"; exit `1`; `del-d` still exists; `F2/repops-e2e-del-d` unchanged |
| D5 | Select `del-c` and `del-d`; "delete completely"; type `2` | the preview lists exactly `yeahOkLu23/repops-e2e-del-c` and `yeahOkLu23/repops-e2e-del-d` and says no local copy will be made (abort rule); both `succeeded`, exit `0`; no folder created; both gone (browser) |
| D6 | `logout`, then run the delete command | fails as FR-03 before any repository request, exit `1` |
| D7 | Cleanup, by the owner, not by RepOps | revoke the RepOps authorization on the machine account (tokens stay valid until revoked, FR-32); delete `F1`, `F2` and `<work>` locally; then the inventory after, compared with the one before (the comparison **is** a pass criterion of AC-33; the cleanup actions are not) |

Not done live: failures (401, rate limit, 403, timeouts), interrupts during a real copy (covered by AC-28, AC-29, AC-35 with a local server), archived and fork fixtures (covered offline; PoC-4 showed `DELETE` on an archived repository returns 204), and the D-036 safeguard 2 (`ls-remote` with an invalid token), which needs its own command shown to the owner first (D-037; P-10).

Evidence on [#14](https://github.com/LorenaMuralha23/repops/issues/14), by the owner or by the orchestrator quoting the owner: date, commit hash, OS, git version, per step pass or fail, exit codes, outcomes, the independent checks, the NFR-01 search result, and the two inventories (or their difference) as names of the machine account only.

### Manual steps A (AC-34): prompts, paste, Ctrl+C

Harness: the production flow with a fake gateway and offline fixture data, as the UC-04 harness (P-9); the copier may be the fake one for these steps. Fixture: at least 6 repositories (one of 100 characters, one with hostile text as UC-03 AC-19, one private fork, one public archived, two private non-forks). Windows Terminal, PowerShell/conhost and cmd, each recording whether the terminal marks pastes.

1. Select 4 repositories, type a wrong word at the copy choice: a short message and the prompt again; then the copy word: the folder prompt appears.
2. Give a relative folder: the preview shows its absolute path, all 4 names in full with visibility and markers, the BR-08 statements, the BR-12 warning with its marked lines, and a prompt naming 4 that says the action is permanent. Hostile text shows as visible escapes.
3. Type `3`: cancelled, exit `4`, the folder was not created.
4. Repeat to the confirmation and press Ctrl+C; then at the copy choice; then at the folder prompt: each cancelled, exit `4`, terminal usable.
5. Paste test: at the copy choice paste `copy`, a folder path and `4` as one block: the choice takes `copy`, the folder prompt **still waits**, and nothing of the paste answers it or appears at the shell later. Record what the terminal did.
6. Type-ahead: press Enter several times while the preview is being written (harness delay): the confirmation does not accept them.
7. "Delete completely" path: no folder prompt; the "no local copy" line; `4` proceeds; the run reports success.
8. End of input (Ctrl+Z then Enter) at each prompt: cancel, exit `4`; observation per terminal, not a pass criterion. A paste over 4,096 bytes at the confirmation: never taken as an answer; observation.

### Manual steps B (AC-35): real copy, interrupt, report, closed pipe, closed window [S-17]

Harness: as A, but with the **real copier** against a local TLS git server serving throwaway repositories, slowed so that each clone takes a few seconds, and a fake API whose deletions are appended to a **log file** in a temporary folder (P-9) so that steps B1 and B4 can be checked after the window is gone.

1. Batch of 4 with a copy into a folder whose path has a space. During the clone of repository 2 press Ctrl+C (and, in a second run, Ctrl+Break): the stopping notice appears; git ends (whichever process ends it, §4.10 item 7); repository 2 is `failed` "local copy failed" "interrupted" with its incomplete folder listed; 3 and 4 `not executed` "interrupted"; the report is shown; exit `3`. On disk: `<folder>\<repo2>.repops-incomplete` exists and `<folder>\<repo2>` does not; the deletion log holds only repository 1. Ctrl+C twice: the second changes nothing.
2. A run that finishes normally: the report layout in each terminal (grouping, totals, the full 100-character name, long copy paths wrapped by the terminal and not clipped, no raw control character); then paste the `git clone` restore line into PowerShell and, when the double-quoted form is shown, into cmd, and (observation) into Git Bash: the clone succeeds and has the expected branches and tags.
3. Closed standard-error pipe as UC-04 step B3 ([OQ-8]); "not verified" if the syntax cannot be made to work.
4. Close the terminal window during the clone of repository 2: afterwards the deletion log has no entry for repository 2 or later, `<folder>\<repo2>` does not exist, and an incomplete folder may remain. [S-17] Pass criterion if the harness log exists (P-9); otherwise an observation. Observation (QA-S5-10): whether a git process of that run is still running after the window closed (Task Manager), and for how long.
5. Clarified by D-066 (Q-Z2): in **Windows Terminal**, close the **tab** (not the whole window) during the clone of repository 2. Record the outcome: whether a git process of that run remains (Task Manager), what is left in the destination (`<folder>\<repo2>` must not exist; an incomplete folder may remain), and the deletion log (no entry for repository 2 or later). Run by the owner; the step zero spike produced the close event automatically but not by a person closing a tab.

## 8. Edge Cases

- One repository: the number to type is `1`.
- A repository with no commits: the copy is an empty bare repository and is a success (BR-10); the deletion proceeds (AC-15).
- A verified copy from an earlier run in the same destination: the next copy of that repository fails "target folder is not empty" and it is not deleted (§4.9 re-run).
- An incomplete folder from an earlier interrupted run: that repository fails "incomplete copy folder already exists" until the user removes it.
- A repository renamed while the user is at a prompt: revalidation gives "changed since preview"; no copy is made; no other repository is substituted.
- A push between the copy and the deletion: "changed since preview", copy kept and reported, not deleted. A push after the reference check and before the `DELETE` is lost (UC-06 §10, S-16).
- A repository archived after the preview: still deleted (archived is not compared for deletion).
- The access token expires during a long stay at a prompt: UC-06 §4.2 refreshes it before the first repository.
- The batch outlives the access token: the 401 stops it; the remaining repositories are `not executed` and not deleted.
- The upgrade is approved but the user then cancels in the selection: `delete_repo` stays granted (FR-04 text said so); nothing else changed.
- A private fork: no BR-12 mark (it is a fork).
- The destination is the current directory or a parent of the user's working repository: allowed; git never runs there (it runs from its own empty folder).
- A repository named `<x>.repops-incomplete` (QA-S5-1): refused before the preview with a copy, deletable with "delete completely" (§4.4, AC-37). A folder with that name already in the destination (made by the user or by another tool) makes the copy of `<x>` fail "incomplete copy folder already exists", and UC-06's report lists it as an incomplete folder; the user should check its content before removing it.
- The destination is created by the copy step and every copy fails: an empty destination folder remains (QA-S5-19).
- A proxy set only in the user's git configuration (`http.proxy`) is ignored by the isolation, so every copy fails with "network error"; the `HTTPS_PROXY` environment variable is kept (ADR-0006 item 3, D-043) (QA-S5-19).
- A deletion that timed out may still be completed by GitHub after the state check said "change not applied": keep the local copy until the repository's state is verified on GitHub (QA-S5-17; the UC-06 next-step wording is handed to the owner in §12).

## 9. Security Notes

- [AR BR-05, BR-10, BR-17] Deletion is irreversible. The gates are: explicit selection, the preview with every name, the typed count with the permanence statement, revalidation by stable identifier immediately before the copy and before the deletion, the copy gate (verified copy and matching references), no redirects, no re-send (also at the transport), and fail-closed handling of every unknown or ambiguous result.
- [AR FR-33, D-045] Least privilege: `delete_repo` only when a deletion starts; it stays granted until revoked, which the user is told before granting.
- [AR NFR-01, BR-15] The token never reaches a file, argument, URL or output; in local copies it is checked offline with sentinels in every encoding and live with token-shape patterns (AC-23, AC-33 D3).
- [S-12] Repository content is untrusted: bare clone, no checkout, no submodules, no filters or hooks, isolated configuration; git output and reference names are sanitized and never used to build a command or path.
- [S-10] Path safety: the folder name comes only from the validated repository name (single segment, not ending in `.repops-incomplete`); reserved names, path containment, existing files, symbolic links and junctions are checked before git runs; RepOps never follows a link and never overwrites. RepOps **never deletes a copy, a temporary copy folder or anything it did not create**; the only removal in the destination is an **empty** target directory, by a non-recursive removal that fails if the directory is not empty (QA-S5-4 (b)).
- [S-5] Before the confirmation nothing is written in the destination or its parent except [OQ-2]'s check (removed at once), and the git check's isolation folders live in the operating system's temporary location and are removed when it ends; a cancel leaves no trace there in normal operation (QA-S5-4 (a)).
- [S-11] Console events can reach git directly on Windows; safety does not depend on which process ends git (§4.10 items 4, 7). An orphaned git after a kill of RepOps keeps the token in its environment until it ends (§10).
- [AR NFR-08] Names, descriptions, GitHub messages, git output and paths are untrusted text: sanitized wherever shown.
- [AD ADR-0006, ADR-0004] Accepted risk: same-user processes can read the token from git's environment while a copy runs.

## 10. Known Limitations

- GitHub cannot address writes by identifier: a residual window of milliseconds remains between the final revalidation and the `DELETE` (TQ-1, BR-17).
- A push that lands between the reference check and the `DELETE` is not in the copy (UC-06 §10).
- A deletion reported "change not applied" after a timeout may still be applied later; the user checks on GitHub.
- [OQ-4] The state check uses `GET /repositories/{id}`, which GitHub does **not** document (ADR-0005 refused to rely on that form for writes). With the recommended option (d), a false `succeeded` would need both that read and the documented read by name to answer 404; with option (a), the reading would depend on the undocumented endpoint alone, and a transfer to another owner within the same seconds could be misread as a deletion ([H-2]).
- The copy holds branches and tags only: no `refs/notes/*`, `refs/replace/*` or other namespaces, besides the BR-08 exclusions. [S-9] BR-08 is not amended for this; [S-7] the warning shown before the confirmation says it (QA-S5-8).
- The Windows path limit (220 bytes) was measured on Git for Windows 2.54 only; other git versions may differ (ADR-0006); the folder-level check is not a guarantee (D-034).
- [AD ADR-0006 item 1] git 2.32 is a **functional** minimum, not a security floor (QA-S5-18). Known git clone advisories since 2.32 involve a checkout, submodule recursion, a local clone of another user's repository or running inside a working tree; RepOps' copy does none of these (§4.10). This is reasoning, not evidence. On a new **major** git version (for example git 3.0, with the reftable default and `safe.bareRepository` changes) the path limit must be re-measured and AC-15, AC-23 and AC-24 re-run.
- [H-6] Whether git's ownership check applies with an explicit `--git-dir` is unverified; if it does, some network or FAT drives may refuse the new copy, which then fails and the repository is not deleted.
- Clarified by D-066 (QA-Z5-3): the restore line `git clone <copy> <folder>` can fail with git's ownership check ("detected dubious ownership") when the copy is in a folder git considers owned by another user (for example on a network or other drive whose owner git cannot match). The copy is complete and the `--git-dir` re-publish lines are not affected. The user may add that folder to git's `safe.directory` themselves; RepOps never sets `safe.directory` (§4.10 item 13).
- [S-11] A git process may outlive RepOps after a kill or a closed window (Windows does not end children with their parent; on Unix a SIGKILL of RepOps leaves its children). It keeps the token in its environment and may keep transferring until it ends; it cannot rename the folder, which stays `.repops-incomplete`, and nothing is deleted (QA-S5-10).
- Clarified by D-069 (1) (QA-S7-1): on Windows the copier creates git suspended and assigns it to its own job object right after (§4.10 item 7). A hard kill of RepOps (Task Manager, `taskkill /F`) in that short window leaves a suspended git, which keeps the token in its environment and never runs by itself; QA reproduced it in 10 of 260 random kills in a tight loop of git starts. The owner accepted this as a known limitation and scheduled a mitigation, built in slice 8 [Implemented; validated by QA offline on Windows only, slice 8]: RepOps assigns itself to a kill-on-close job object when it starts (Windows 8 and later nest it under any job the process already has), so a process RepOps creates is in the job from its creation and the system ends it when RepOps ends, however RepOps ends. It is best effort: if the assignment fails, RepOps goes on without it and the window above remains. It does not cover Linux and macOS, where a SIGKILL of RepOps leaves the git children (the previous item), or a git that another program started.
- A crash or closed window between a creation and its removal can leave an [OQ-2] probe or an empty isolation folder in the operating system's temporary location.
- No disk-space estimate: a full disk is found during the copy ([OQ-6]).
- No report after a closed terminal or a kill; the progress lines are the only trace (UC-06 §10).
- Type-ahead discard is best effort (UC-04 §10).
- Windows only until CI exists (D-025); real-terminal checks cover Windows terminals only.
- The live run provokes no failure, interrupt or timeout; those are verified with real git locally, the stub and the harness.
- The git error classification relies on git's English text (D-036), with its safeguards (AC-36, P-10).

## 11. Suggestions for Approval

**All S-1..S-17 were approved by the owner (D-064, 2026-12-10); their ACs are mandatory.** QA opinions are from the [QA review](../qa/spec-review-uc-05.md) section 7 of revision 1; "Applied" says what revision 2 changed for them.

| ID | Suggestion | ACs | QA opinion |
|---|---|---|---|
| S-1 | Step order of §4.1; no request to GitHub between the listing and the accepted confirmation; the zero-eligible refusal kept at capability level; call-site obligations of §4.8 | AC-01, AC-13, AC-14, AC-17, AC-32 | Support |
| S-2 | No "back to selection" from the copy choice, the folder prompt or the preview | - | Support |
| S-3 | An interrupt after the upgrade's write started cancels with exit `4` and says the permission was stored | AC-05 | Support |
| S-4 | Copy choice by two typed words, no default, re-ask on a typo, empty/EOF/signal cancel; folder prompt: path taken literally except one surrounding pair of ASCII double quotes, relative resolved to absolute, empty/EOF/signal/too-long cancel | AC-06, AC-07 | Support with change (QA-S5-14). Applied: quote pair removed, Windows path forms listed |
| S-5 | A folder path with control or format characters, or a refused Windows path form, is unusable; a selected name ending in `.repops-incomplete` is refused before the preview with a copy; git presence and version checked before the preview only with a copy; before the confirmation nothing is written in the destination or its parent except the [OQ-2] check, and the git check's isolation folders live in the operating system's temporary location | AC-07, AC-09, AC-37 | Support with change (QA-S5-4 (a)). Applied; QA-S5-1 also applied |
| S-6 | Preview layout: one line per repository with visibility, fork and archived markers; standard output; 150 names in full | AC-10 | Support |
| S-7 | Warnings as constants with numbered statements; BR-08 adds "deleted only after its copy is verified" and "notes and other references are not included"; BR-12 shown once with marked lines; a "no local copy" line for "delete completely" | AC-10 | Support with change (QA-S5-8). Applied |
| S-8 | The UC-04 prompt rules (exact typed line, type-ahead discard, unbuffered reads, 4,096-byte cap with drain, EOF = empty, read error = `1`, discard at the end) for all three prompts | AC-11, AC-12, AC-13, AC-34 | Support |
| S-9 | BR-08 is not amended for non-branch, non-tag references; the limitation is in §10 and in the warning | - | Support with change (QA-S5-8). Applied |
| S-10 | Folder rules beyond ADR-0006: the `.repops-incomplete` suffix and invalid segments refused at copy time; files, symbolic links and junctions as targets refused and never followed; an empty target removed only non-recursively; the destination's last level created by the copy step only; re-run behavior documented | AC-25, AC-37 | Support with change (QA-S5-1, QA-S5-4 (b), QA-S5-11). Applied |
| S-11 | The real copier contract of §4.10: result rules (QA-V86/V87/V88/V93; the rename as the last failable step); the "context done means interrupted" rule; signal context and process-tree kill; outcome guaranteed whichever process ends git; no orphaned git on the exit paths RepOps controls; no fixed clone time limit but a stall limit | AC-22, AC-28, AC-29 | Support with change (QA-S5-3, S5-6, S5-10, S5-16). Applied |
| S-12 | Untrusted content: bare clone only, no checkout, no submodules, no filters, no `safe.directory`, no `fetch.fsckObjects`; the extended hostile-setting list | AC-23, AC-24 | Support with change (QA-S5-9). Applied |
| S-13 | The delete `Operation`: `Read` enforcing `public`/`private`, `DELETE` with no body and validated segments, allowlist entries for `DELETE /repos/{o}/{r}` and `GET /repositories/{id}` (the latter only if OQ-4 is not (c)) | AC-18, AC-20, AC-21 | Support with change (allowlist depends on OQ-4). Applied |
| S-14 | Success is exactly HTTP 204; every other 2xx is ambiguous; 409 is "refused by GitHub" | AC-18 | Support; 409 added (QA-S5-12) |
| S-15 | "offline (stub)" and "offline (real git)" are sub-kinds of the README's offline level; if approved, the README's offline row says "no network beyond the loopback" in the same change (QA-S5-22) | - | Support, with the README wording |
| S-16 | The live procedure Pre and D0..D7, its fixtures, the inventory before and after, and the abort rule at every preview | AC-33 | Support with change (QA-S5-5). Applied |
| S-17 | Manual steps B with the real copier against a local server and a harness deletion log that survives a closed window | AC-35 | Support |

**Hypotheses** (not verified, not approved)

| ID | Hypothesis | Where it is checked |
|---|---|---|
| H-1 | GitHub applies the deletion before answering 204, so the repository is gone when the next request runs (PoC-4 observed 404 right after) | AC-33 D3, D5 |
| H-2 | A 404 from the undocumented `GET /repositories/{id}` for an owned repository, with a credential GitHub accepts, means the repository was deleted. Needed alone only by OQ-4 (a); with (d) a documented read by name must agree | AC-19 (offline reading only); not provoked live |
| H-3 | GitHub lets a personal account restore some deleted repositories for a limited time; not verified by this project, and it may not apply to every repository (for example one in a fork network) | [OQ-5]; not checked |
| H-4 | Rewritten in revision 2 (QA-S5-3). A git process started **without the console** (detached, or with no console window) does not receive console Ctrl+C, Ctrl+Break or close events (Microsoft: detached processes are not affected). A separate process group alone stops at most keyboard Ctrl+C, never Ctrl+Break or a console close. Safety does not depend on this hypothesis (§4.10 items 4, 7) | AC-28 observation; P-5 |
| H-5 | A `git clone --bare` of an empty repository exits successfully with no references (ADR-0006 item 4) | AC-15 (`epsilon`) |
| H-6 | Whether git's ownership check applies at all with an explicit `--git-dir` is unverified (QA-S5-23); if it applies, it passes for a copy created by the same user on local NTFS, ext4 and APFS and may fail on some network or FAT drives | AC-15 (local); other drives not tested |
| H-7 | GitHub repository names are unique per owner regardless of letter case (QA-S5-20; not in FR-24). The folder checks are the guarantee if it is false | Not checked; AC-25 covers a collision as "target folder is not empty" |

## 12. Open Points

**Open questions for the owner**

None open. [AD D-064] The owner answered OQ-1..OQ-9 (below, kept for traceability; "Owner decisions recorded" at the end of this section gives the option chosen for each). QA's opinions are from the [QA review](../qa/spec-review-uc-05.md) section 8.

- **[OQ-1] When the delete-permission upgrade happens.** (a) At the permission step, **before the listing** (§4.2): keeps "no request between the listing and the confirmation", one credential for the whole run, simplest; cost: the permission may be granted and the user may then cancel in the selection. (b) After the selection and the copy choice, **before the preview**: the user grants it only once they have chosen; cost: a device flow (minutes) between the listing and the confirmation, the listing done with the old token and the batch with the new one, and the snapshot older at the confirmation. (c) After the confirmation: **not possible**, because FR-33 requires the check before the preview and D-045 keeps the human confirmation after the upgrade. **Recommended: (a).** QA agrees.
- **[OQ-2] How the folder is validated without leaving anything on disk** (BR-09 "exists or can be created, and is writable"; FR-14 "no local folder was created" after a cancel). Revised in revision 2 (QA-S5-13: a file probe in a drive root fails on Windows, where ordinary users may create folders but not files there). (a) **Existing** folder: create (exclusively, never following a link) and immediately remove a uniquely named probe file inside it. **Missing** folder: its parent must be an existing directory (otherwise "create the parent folder first"); then create the folder itself, exclusively and one level only, and remove it at once by a non-recursive removal; the folder is created for real only by the copy step after the confirmation. (b) Create the folder at validation and keep it, removing it on cancel (a crash or closed window can leave it). (c) Static checks only (permission bits): unreliable on Windows. (d) For a missing folder, no probe at all: a creation failure at copy time is a per-repository copy failure, still safe, but found only after the confirmation. **Recommended: (a).** A crash between a creation and its removal can leave a probe file or an empty folder, named so that it is recognizable (§10). QA: (a) for an existing folder; for a missing one, a directory probe or none, which (a) now follows.
- **[OQ-3] Unusable folder: end or ask again?** (a) End with exit `1` (BR-09 as approved); the user runs the command again; (b) ask for another folder, which keeps the selection but needs a BR-09 amendment. **Recommended: (a)** (approved text, simplicity; the selection is cheap to repeat, as in D-060 OQ-3). QA agrees.
- **[OQ-4] Reading of the state check after an ambiguous deletion.** Revised in revision 2 (QA-S5-2). `GET /repositories/{id}` is **not documented** by GitHub (§4.11, ADR-0005). (a) Identifier read only: 404 = deleted (`succeeded`), 200 with the confirmed identifier = not deleted (`failed` "change not applied"), anything else `unknown`; depends on the undocumented endpoint alone for `succeeded`; a transfer within seconds could be misread. (b) As (a), plus a `GET /user` requiring `repo` and `delete_repo` before a 404 counts; QA notes that lost access already gives 401 for an OAuth token, so it adds little. (c) Never `succeeded` after an ambiguous deletion (always `unknown`, or "change not applied" only on a documented 200 by name); throws away evidence PoC-4 found reliable and needs no undocumented endpoint. (d) Two reads: the identifier read, then, only after its 404, the documented `GET /repos/{owner}/{repo}`; `succeeded` only when **both** are 404; "change not applied" only for a 200 by identifier with the confirmed `id`; anything else `unknown` (§4.11 table). **Recommended: (d)**, as QA recommends: the documented read guards against a change of the undocumented one turning every ambiguous deletion into `succeeded`, a transfer or rename (301 by name) is no longer misread, and both reads are read-only, within BR-11 and BR-20. Cost: one more read in a rare path. If the owner chooses (a), §10 keeps the disclosure that the reading depends on undocumented behavior.
- **[OQ-5] Mention GitHub's own restore of deleted repositories?** (a) No: the preview and the prompt only say the deletion is permanent and cannot be undone by RepOps (BR-05); (b) the report's next step mentions that GitHub may allow restoring some deleted repositories for a limited time, without a promise ([H-3], to be verified first). **Recommended: (a)**: it keeps the permanence message unambiguous and needs no verification of GitHub's conditions. QA agrees.
- **[OQ-6] LFS and disk space in the preview.** (a) Nothing extra: the BR-08 warning already says LFS contents are not included, and a full disk is a per-repository copy failure; (b) show the repository size from the listing and flag LFS use, which needs new listing fields or content reads (a change to UC-02's query or requests between the listing and the confirmation). **Recommended: (a).** QA agrees.
- **[OQ-7] The live procedure.** Does the owner approve Pre and D0..D7, the fixtures, the inventory before and after and the abort rule (§7), run by the owner, with the exact list confirmed again before the run (D-060 OQ-4 rule)? **Recommended: approve, run by the owner, after QA confirms the safeguards.** The fixture creations, the authorization revocation and the deletions are the writes inside that approval; the D-036 safeguard 2 (`ls-remote` with an invalid token) stays a separate approval (D-037). QA: approve after QA-S5-5, which revision 2 applies.
- **[OQ-8] Closed-pipe reduction.** As UC-04 OQ-8: the closed-pipe re-verification is reduced to standard error through the harness, because the command requires a terminal on standard output. **Recommended: accept.** QA agrees.
- **[OQ-9] Re-publish commands and `safe.bareRepository=explicit`** (new in revision 2, QA-S5-7). git's documentation says `safe.bareRepository=explicit` "will be the default in Git 3.0", and users may already set it. QA verified locally (git 2.54) that the delivered UC-06 re-publish form `git -C <copy> push <remote> --all` then fails ("cannot use bare repository"), while `git --git-dir=<copy> push <remote> --all` and the restore `git clone <copy> <folder>` work. BR-08's `git push <new-remote> --all`, run inside the copy, fails the same way. This affects delivered UC-06 code (restore commands, D-056 D-3) and approved BR-08 text, which this spec does **not** change. (a) Change the report's re-publish lines to `git --git-dir=<copy> push <new-remote> --all` and `... --tags` (a UC-06 change under the same quoting rules) and amend BR-08's wording accordingly, with AC-15 running both lines against a throwaway bare remote with the setting on; (b) keep the commands and add one line saying that with `safe.bareRepository=explicit` the user must use `--git-dir` instead of `-C`; (c) keep everything and record it as a known limitation. **Recommended: (a)**: the commands then work with and without the setting and keep working after Git 3.0; the change is small and the restore line is unchanged. It needs the owner's amendment of BR-08 and a change to the approved UC-06 behavior, so it is a separate decision from this spec's approval.

**Technical points for DEV** (not decided here)

- P-1: command name and syntax; the two copy-choice words; wording of prompts, warnings and messages within the intents.
- P-2: path handling: resolution and cleaning per OS; the exact refused Windows forms (device paths `\\.\` and `\\?\`, a `:` other than after the drive letter, segments ending in a dot or space, reserved device names including `COM0` and `LPT0`, also with an extension); UNC and drive-relative paths; removing one surrounding pair of ASCII double quotes; what "control or format character" means for a path; how the absolute path is shown.
- P-3: the [OQ-2] check (probe file and probe folder names, exclusive creation, no link followed, non-recursive removal) and the creation of the last level by the copy step.
- P-4: how the folder validation and the git check are reached without a request (they are local), where the git version is parsed, and the isolation folders of the git check in the operating system's temporary location.
- P-5: process mechanics: whether git is started without the console ([H-4]); process-tree termination on every exit path RepOps controls (for example a Windows job object with kill-on-close, a Unix process-group kill); the stall limit of a clone and the time limits of `ls-remote` and `for-each-ref`; how "the context is done when git ends" is decided (§4.10 item 4).
- P-6: how `git` is resolved on `PATH` without the current directory on each OS.
- P-7: whether any additional git setting hardens the bare clone without refusing legitimate repositories (for example `transfer.fsckObjects`), with evidence; this spec recommends none.
- P-8: how the full-disk and long-path cases are produced in tests (scripted local error, a size-limited volume or CI temporary file system) and recorded as classifier fixtures with their git version.
- P-9: the harness for manual steps A and B (fake gateway, real copier against a local TLS git server, slowed transfers, a deletion log file), exposed without a user-facing option, as the UC-04 harness.
- P-10: the D-036 safeguards: translated-locale test (CI), the live invalid-token `ls-remote` check (needs its exact command shown to the owner, D-037), pattern tests recording the git version.
- P-11: where the delete operation lives (by analogy with `internal/core/visibility`), the `RepositoryGateway` methods for `DELETE` and the state-check reads, and their typed errors.
- P-12: how the real copier's scope base and test CA stay unexported and test-only (test strategy, QA-A15), and how the real-git tests and the AC-28/AC-29 child process reach them.

**Handed to other specs**

- #42 (terminal menu): calls the same flow; no new operation.
- UC-01: no change; its AC-32b is carried here (AC-33 D0..D3).
- UC-06: no change made by this spec. Two items for the owner, not decided here: [OQ-9] (re-publish command form and BR-08 wording); and QA-S5-17, the "change not applied" next step for a **deletion**, which could say to keep the local copy until the deletion is verified on GitHub (a wording change of the approved UC-06 §6 catalogue).
- Issue #14 text: "LFS until TQ-4 is answered" is stale (TQ-4 is resolved); the PO updates the Issue at approval (QA-S5-25).

**Revision 2: disposition of the non-blocking QA findings**

| Finding | Disposition |
|---|---|
| QA-S5-7 | Raised to the owner as [OQ-9]; UC-06 and BR-08 not edited |
| QA-S5-8 | Accepted: warning statement added (§4.6 item 2, S-7, S-9), BR-08 not amended |
| QA-S5-9 | Accepted: AC-23 extended; `GCM_INTERACTIVE=never` added to §4.10 item 10 |
| QA-S5-10 | Accepted: §4.10 item 7 (no orphaned git on controlled exit paths), §10, P-5; observations in AC-29 and AC-35 B4 |
| QA-S5-11 | Accepted: segment rule in the copier (§4.9 table), AC-25 |
| QA-S5-12 | Accepted: 409 in §4.11 and AC-18 |
| QA-S5-13 | Accepted: OQ-2 (a) revised (probe folder for a missing folder, parent must exist, message "create the parent folder first"), AC-07 |
| QA-S5-14 | Accepted: one pair of ASCII double quotes removed (S-4, owner may reject); refused Windows path forms (§4.4, P-2, AC-07); `COM0`, `LPT0` added to the reserved names |
| QA-S5-15 | Accepted: real stderr fixtures for full disk and long path (AC-26), scripted path-length failure during the clone (AC-25) |
| QA-S5-16 | Accepted: the rename is the last failable step (§4.10 item 1, AC-22) |
| QA-S5-17 | Accepted as an owner item under "Handed to other specs" (UC-06 wording) and recorded in §8; UC-06 not edited |
| QA-S5-18 | Accepted: §4.4 and §10 (functional minimum, reasoning about clone advisories, re-run on a new major git version) |
| QA-S5-19 | Accepted: §8 (empty destination remains; `http.proxy` in the user's git configuration is ignored) |
| QA-S5-20 | Accepted: relabeled as Hypothesis H-7 |
| QA-S5-21 | Accepted: real SIGINT and SIGTERM moved from AC-13 and AC-28 to AC-36. AC-22 keeps real-git and contract tests together, both offline, as QA accepts |
| QA-S5-22 | Accepted: noted in the S-15 row; the README is edited only if the owner approves S-15 |
| QA-S5-23 | Accepted: §4.10 item 13 and H-6 reworded ("unverified for `--git-dir`") |
| QA-S5-24 | Accepted: 301 case on the clone and the reference check in AC-26 |
| QA-S5-25 | Partly applied: the two stale `docs/project-status.md` rows updated in this change; the Issue #14 body is left to the orchestrator and the PO at approval (above) |
| QA-S5-26 | Rejected (optional trims): the "Other responses" paragraph of §4.11 stays, because the Issue asks this spec to declare the operation's responses within UC-06 §4.10, and keeping them in one place helps the QA validation; no split, as QA advises |

**Owner decisions recorded**

[AD D-064] (2026-12-10, owner's words: "aprovo S-1 a S-17 e OQ-1 a OQ-8 nas recomendadas, e OQ-9, QA-S5-17 e QA-S5-29 também"):

- S-1..S-17 approved.
- OQ-1 (a): the delete-permission upgrade runs at the permission step, before the listing.
- OQ-2 (a), as revised: existing folder, a probe file created and removed at once; missing folder, the parent must exist and the folder is created and removed at once, non-recursively; the folder is created for real only by the copy step after the confirmation.
- OQ-3 (a): an unusable folder ends with exit `1` (BR-09); no re-ask.
- OQ-4 (d): after an ambiguous deletion, `succeeded` only when both the identifier read and `GET /repos/{owner}/{repo}` return 404; "change not applied" only for a 200 by identifier with the confirmed `id`; anything else `unknown`.
- OQ-5 (a): GitHub's restore of deleted repositories is not mentioned.
- OQ-6 (a): no LFS or size information in the preview.
- OQ-7: the live procedure (Pre inventory, D0..D7, abort rule at every preview) is approved, run by the owner, with the exact operation list confirmed again before the run; the D-036 safeguard 2 stays a separate approval (D-037).
- OQ-8: the closed-pipe re-verification reduced to standard error through the harness is accepted.
- OQ-9 (a): the re-publish commands use `git --git-dir=<copy> push <new-remote> --all` and `... --tags`; BR-08 and UC-06 §4.12 amended; tested in AC-15 with `safe.bareRepository=explicit` set.
- QA-S5-17 and QA-S5-29: the two UC-06 next-step wordings ("for a deletion, keep the local copy until you have verified the deletion on GitHub"; "check its content before removing it"), UC-06 §6 amended.
