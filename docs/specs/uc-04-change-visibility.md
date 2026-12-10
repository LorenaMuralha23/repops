# UC-04: Change Repository Visibility in Bulk (Both Directions)

- **Status: Approved (D-060), 2026-12-09** (revision 3; [QA review](../qa/spec-review-uc-04.md) of revisions 1 and 2 addressed and approved by QA). The owner approved S-1..S-11 and answered OQ-1..OQ-8 with the recommended option each (D-060). **Reading of the labels from D-060 on:** every [S-n] in this spec is an **approved decision** (as [AD D-060]) and every [OQ-n] is **answered** as recorded in §12; [AR] and [AD] keep their meaning; [H-n] stay **Hypotheses** (not verified) until AC-23 or AC-18.
- **Amended by D-060:** the make-public warning gains "Actions logs" (§4.5, BR-07 amended in [business-rules.md](../product/business-rules.md)).
- **Clarifications approved by D-061 (2026-12-09):** SI-1..SI-5 of the [UC-04 plan](../architecture/plans/uc-04-implementation-plan.md) §13, written in §4.4 (SI-3), §4.10 (SI-5), AC-20 (SI-1), AC-21 (SI-2) and manual step A9 (SI-4). Nothing else in the spec changed; AC numbering is unchanged.
- **Live runs:** the owner's approval of the procedure (D-060, steps L0..L3 and L5..L8) does not replace the approval of the **exact operation list before each live run** (AC-23).
- **Issue:** [#13](https://github.com/LorenaMuralha23/repops/issues/13)
- **Date:** 2026-12-09
- Structure, labels and AC levels: [docs/specs/README.md](README.md)
- QA review: [spec-review-uc-04.md](../qa/spec-review-uc-04.md) (revision 1: REJECT, text fixes; re-check pending)
- Depends on: UC-01 ([spec](uc-01-connect-github-account.md), #9): guard, permission check; UC-02 ([spec](uc-02-list-owned-repositories.md), #10): listing and snapshot fields; UC-03 ([spec](uc-03-select-repositories.md), #11): selection step and selected set (§4.9 there); UC-06 ([spec](uc-06-execution-safety-and-report.md), #12): everything after an accepted confirmation
- Related: UC-05 deletion ([#14](https://github.com/LorenaMuralha23/repops/issues/14)) shares the confirmation and execution call site; the terminal menu ([#42](https://github.com/LorenaMuralha23/repops/issues/42), D-055) will offer this operation later

## 1. Purpose and Scope

UC-04 lets the user pick repositories they own (UC-03), choose a target visibility, review a preview with the applicable warnings, confirm in the way BR-04 requires, and have RepOps change the visibility of exactly the confirmed repositories, in both directions (D-018). It is the **first production caller** of the UC-06 executor and report: `runBatch` has no production caller until this use case (UC-06 plan §1).

**In scope**

| Item | Source | Label |
|---|---|---|
| The command and its flow: terminal check, connection, permission, listing, selection, target, preview, confirmation, execution, report | FR-03, FR-13..FR-19, UC-03 §4.9 | [AR]; step order and placement [S-1] |
| Choice of the target visibility, `public` or `private` | FR-15, D-018 | [AR]; how it is asked [OQ-2], [S-2] |
| Preview: operation and target, every eligible repository in full, every skipped one with its reason, warnings | FR-16, BR-03, BR-06, BR-07 | [AR]; layout and streams [S-3], [S-4] |
| Eligibility: already in the target, forks, archived | FR-17, BR-13, BR-Q2, D-023, D-032, D-034 | [AR] (already decided, not an open question) |
| Confirmation: typed count to make public, `y`/`yes` to make private; anything else cancels | FR-18, BR-04, D-019, D-056 (A-5) | [AR], [AD]; prompt details [S-5], [S-6] |
| Cancel and Ctrl+C at the target prompt, the preview and the confirmation | FR-14, NFR-05, D-050 | [AR]; Ctrl+C exit status [OQ-1] |
| Zero eligible repositories: no confirmation, no change, no report, exit `0` | FR-39, BR-21 | [AR] |
| The visibility change as a UC-06 `Operation`: request, success response, state check, what counts as unknown | FR-19, FR-35, FR-38, BR-17, BR-20, UC-06 §4.10 | [AR], [AD]; declaration [S-7], [S-8] |
| Required permission and the obligations at the `runBatch` call site | FR-33, FR-36, D-040, D-056 | [AR], [AD]; [S-9] |
| The whole GitHub client restricted to HTTP/1.1, no keep-alive | D-056 (D-10), ADR-0005 item 3 amendment | [AD]; test criteria [S-10] |
| End-to-end re-verification of FR-28..FR-31, FR-34..FR-36, FR-38, FR-39 and of FR-03, FR-33 (D-040) | UC-06 §1, §12 | [AR], [AD] |
| Live validation on the machine account; real-terminal checks | D-026, D-050 | [AD]; procedure [S-11], [OQ-4] |

**Out of scope**

| Item | Goes to |
|---|---|
| Unarchiving a repository, changing forks, any other repository setting (description, topics, archive state) | Not planned (BR-13, FR-17: RepOps never unarchives) |
| Organization repositories, internal visibility | Not in the MVP (BR-01) |
| Scanning a repository for secrets before making it public | Not in the MVP (D-023, BR-Q1); the BR-07 warning is the safeguard |
| Retrying a refused or ambiguous change; waiting for a rate limit | Never in the MVP (FR-35, D-020) |
| Non-interactive mode, scripted confirmation, machine-readable output, a "yes to all" option | Out of MVP (NFR-11, D-019) |
| Report files, history, undo | Out of MVP (D-019, D-035) |
| The delete-permission flow, local copy | UC-05 (#14); never part of this use case (FR-33) |
| The terminal menu | #42 |
| Command name, flag syntax, key help, visual layout | DEV (P-1) |
| After-confirmation behavior (revalidation, ordering, stops, ambiguity, interrupt, crash, report, exit status) | UC-06 spec, reused unchanged |

**Verification levels.** Most behavior is verified **offline**: the real selection step, preview, prompts and the real visibility `Operation` run through the CLI dispatch with fakes at the ports, and a local TLS stub server stands in for GitHub where the real HTTP adapter must be exercised (AC-17..AC-20). A **live** AC on the machine account `yeahOkLu23` (AC-23) and two **manual** ACs in real Windows terminals (AC-24, AC-25) cover what offline tests cannot show. The UC-06 requirements that UC-06 verified only at capability level (§1 there) are re-verified here end-to-end (§7 "Re-verification map").

## 2. Traceability

| Kind | IDs |
|---|---|
| Use case | UC-04 ([mvp.md](../product/mvp.md)), D-017, D-018 |
| Requirements | FR-15, FR-16, FR-17, FR-18, FR-19 ([requirements.md](../product/requirements.md)); end-to-end re-verification of FR-03, FR-13, FR-14, FR-28, FR-29, FR-30, FR-31, FR-32, FR-33, FR-34, FR-35, FR-36, FR-37, FR-38, FR-39, FR-40 (reused from UC-02/UC-03) |
| NFRs | NFR-01, NFR-02, NFR-03, NFR-04, NFR-05, NFR-06, NFR-08, NFR-10, NFR-11, NFR-12 |
| Business rules | BR-03, BR-04, BR-06, BR-07, BR-11, BR-13, BR-15, BR-17, BR-18, BR-19, BR-20, BR-21 ([business-rules.md](../product/business-rules.md)); BR-Q1, BR-Q2, TQ-1, TQ-2 (resolved) |
| Decisions | D-017, D-018, D-019, D-020, D-023, D-026 (machine account), D-031, D-032 (visibility state check, archived, "in progress"), D-034, D-036, D-037, D-038, D-040 (end-to-end re-verification), D-041, D-050 (Ctrl+C, manual level), D-051 (type-ahead), D-052, D-054, D-056 (D-1..D-10, A-5), D-058 |
| Architecture (constraints) | [ADR-0002](../architecture/adr/0002-architecture-style.md) items 3, 5, 7; [ADR-0003](../architecture/adr/0003-github-authentication.md) item 6; [ADR-0005](../architecture/adr/0005-github-api-access.md) items 2, 3 (and its D-056 amendment), 4, 4a, 5, 6; [ADR-0008](../architecture/adr/0008-exit-status-codes.md); [UC-06 plan](../architecture/plans/uc-06-implementation-plan.md) §3, §4.1..§4.3, §6.3, §6.6, §8.2, D-10 |
| QA | [UC-06 slice 6 validation](../qa/validation-uc-06-slice-6.md) section 10 (the re-verification list for #13); [UC-03 spec review](../qa/spec-review-uc-03.md) QA-S3-16; [UC-06 plan review](../qa/plan-review-uc-06.md) QA-P6-01, QA-P6-22, QA-P6-23 |

## 3. Definitions

Terms of [business-rules.md](../product/business-rules.md#terms) and UC-06 §3 apply (confirmed set, eligible, skipped, outcome, started, change request). In addition:

- **Target**: the visibility the user chose, `public` or `private`.
- **Eligible / skipped at preview**: the partition of the selected set made by BR-13 for the target (UC-06 plan `plan.NewPreview`).
- **Prompt**: any point where RepOps waits for a line typed by the user: the target prompt and the confirmation prompt.
- **Cancel**: any ending before the confirmation is accepted that produces no change.

## 4. Behavior

### 4.1 Order of steps

[S-1] The command runs these steps in this order. Nothing is sent to GitHub except what is stated.

1. Help for the command is shown, exit `0`; an invalid invocation is a usage error, exit `2` [AR NFR-05]. Both work without a terminal.
2. [AD UC-03 S-9, ADR-0007] Interactive-terminal check **before** the guard (stdin and stdout must be terminals). On failure: message on standard error, exit `1`, no credential read, no request.
3. [AR FR-03] Connection and guard exactly as UC-02/UC-03. No connection, or a rejected one, fails here, **before any repository request**, with the message that tells how to connect.
4. [AR FR-33] Permission check for the visibility operation (§4.9). It needs `repo` only.
5. [AR FR-05, FR-40] Complete listing exactly as UC-02. Empty account or listing failure: UC-02 messages, the selection never opens.
6. [AR FR-09..FR-14] The UC-03 selection view (the **same** step the standalone `select` command uses, UC-03 §4.12). Cancel in it exits `4` (UC-03 §4.6).
7. Target prompt (§4.2).
8. Preview (§4.3, §4.4, §4.5). With zero eligible repositories the run ends here (§4.6).
9. Confirmation prompt (§4.6).
10. [AD ADR-0002 item 3, UC-06 plan §3] On an accepted confirmation, `runBatch` is called at once, with nothing in between. From here UC-06 governs (§4.8).

[S-1] **No request is sent to GitHub between the end of the listing and the accepted confirmation.** The preview is built from the selected set (UC-03 §4.9); it is a snapshot, and BR-17 revalidation catches any change later.

### 4.2 Target prompt

- [AR FR-15] The user chooses `public` or `private`. There is no default.
- [OQ-2] Recommended: it is asked **after** the selection, as a prompt. The alternative (the target given when the command starts) is the owner's choice.
- [S-2] If asked by prompt: the user types `public` or `private` (ASCII case-insensitive; surrounding white space and the line ending ignored). [OQ-2] Recommended: any other non-empty input (a typo such as `publik`) **asks again** with a short message, since nothing is at risk and a cancel would lose the selection; **empty input, end of input and Ctrl+C cancel** (nothing changed, exit `4`). The BR-04 rule "not prompted again" applies to the confirmation (§4.6), not to this choice. Alternative: any other input cancels with exit `4`.
- [S-6] Input typed before the prompt is displayed is discarded (§4.6).
- [AR FR-14] Cancel is possible at any point before confirmation; nothing changes.
- [AD D-056 D-1] The operation handed to `plan.NewPreview` is explicit: a visibility operation with the chosen target. An unset target never reaches the preview.

### 4.3 Eligibility (BR-13, BR-Q2: already decided)

[AR BR-13, FR-17, D-023, D-032, D-034] For the chosen target, each selected repository is partitioned at the preview:

| Condition (precedence top to bottom) | Preview | Reason shown |
|---|---|---|
| Already in the target visibility | skipped | "already public" or "already private" |
| Fork | skipped | "fork: visibility cannot be changed" |
| Archived | skipped | "archived" |
| None of the above | eligible | - |

- [AR BR-13] Each skipped repository has **exactly one** reason, by that precedence. Skipped is not a failure. RepOps never unarchives a repository.
- [AR BR-17] The same rules are applied again at revalidation (UC-06 §4.4 row 10), so a repository that became ineligible between preview and execution is `skipped`, and one archived after its revalidation and refused by GitHub is `failed` "refused by GitHub" (UC-06 §4.6, D-054 OQ-1).
- [H-1] Hypothesis: a repository owned by a personal account is only ever `public` or `private` (never `internal`). Nothing in the executor enforces this: `plan.Skip` does not skip another listed value (it would be **eligible** in the preview) and `exec` only requires a non-empty visibility, so a read returning `internal` would match the snapshot. [S-7] Therefore the **`Read` of the visibility operation** enforces it (§4.10): any value other than `public` or `private` (ASCII case-insensitive) makes the state incomplete, so the repository is `failed` "revalidation could not be completed" and no change request is sent (AC-27). How the **preview** treats a listed value other than PUBLIC or PRIVATE is [OQ-5].

### 4.4 Preview content

[AR BR-03, FR-16] Before any change, RepOps shows:

- the operation and the target ("make N repositories public" or "private");
- **every** eligible repository by full name `owner/name`, with no truncation, no clipping and no "and N more";
- every skipped repository with its reason (§4.3);
- the warnings of §4.5;
- the number of eligible repositories.

[S-3] Details: one repository per line, sanitized with the UC-02 §3 set so that a name or description can never alter the terminal (NFR-08); an eligible line also shows the repository's **current visibility**; eligible repositories first, then skipped ones, then the warnings and the prompt (so the warning is the text closest to the prompt). The preview, warnings and prompts go to standard output (the interactive dialogue, the terminal being required); cancel and error messages go to standard error (as `repops list`, D-048). [Clarification SI-3, approved by D-061] The "target must be public or private" message of the re-ask (§4.2) is part of the dialogue and goes to standard output; cancel and error messages go to standard error. For a long list (for example 150 eligible repositories) everything is printed; the terminal's scrollback is the user's means to review it.

### 4.5 Warnings

[AR BR-03(d)] Only the warning of the chosen target is shown, and only when at least one repository is eligible [S-4].

**Make public** [AR BR-07]. The warning states all of the following:

1. all current files **and the entire commit history** become publicly visible;
2. this includes secrets or personal data committed in the past, and [AD D-060, BR-07 amended] **the repository's GitHub Actions history and logs**, which can also hold secrets;
3. RepOps does not check for them (no secret scan in the MVP, D-023);
4. the exposure **cannot be undone**: making the repository private again does not remove forks, clones or caches made while it was public.

**Make private** [AR BR-06, D-023]. The warning states GitHub's documented consequences:

1. loss of stars and watchers, and detached forks (the BR-06 examples);
2. on GitHub Free, making a repository private **unpublishes its GitHub Pages site**;
3. a custom domain left pointing to that site can be taken over.

[S-3] Wording is final copy by DEV; the AC checks that each numbered statement (including the Actions logs part of public statement 2) is present, through fixed catalogue constants that tests can see. [AD D-060] Nothing else from GitHub's visibility documentation (push rulesets, the Archive Program, code scanning) was added.

### 4.6 Confirmation and cancel

[AR BR-04, FR-18, D-019] The prompt states what will happen and what to type:

| Target | Accepted answer | Source |
|---|---|---|
| public | the **number of eligible repositories** in the preview, in decimal digits | [AR BR-04] |
| private | `y` or `yes`, ASCII case-insensitive | [AR BR-04] |

- [AD D-056 D-2, A-5] The accepted-answer check is `Preview.Confirm(answer)` in `core/plan`, the only constructor of the confirmed set. For the number, surrounding white space is ignored. [S-5] (not approved) "White space" means the set `strings.TrimSpace` removes, which includes Unicode white space such as U+00A0; this is what `Confirm` does today, so `3` with a non-breaking space is accepted, and the owner approves or rejects that reading (AC-08). A number written with a leading zero, `+3`, `3.0` or non-ASCII digits is refused. For `y`/`yes` only the line ending is removed. Empty input is "no".
- [AR BR-04] Any other input, including a wrong number (for example the number of **selected** instead of **eligible** repositories), **cancels**: nothing changes, the user is not prompted again, no request is sent, **no report**, exit `4` [AR NFR-05, FR-14].
- [S-5] The prompt for public names the exact number to type ("type 3 to make 3 repositories public" is the intent). Input that ends before an answer (end of input on the terminal, for example Ctrl+D or Ctrl+Z, Enter) counts as an empty answer: cancel, exit `4`. A failure to **read** the terminal (not an end of input) is a failure before confirmation: short error, exit `1`, nothing changed.
- [S-5] The line passed to `Confirm` is **exactly what the user typed** (with its line ending), not a computed string. A test makes the fake terminal answer a wrong text and shows that nothing starts.
- [S-6] **Type-ahead is discarded** before each prompt is displayed, so the rest of a paste or keystrokes typed earlier can never answer it (QA-S3-16, D-051 carried to #13/#14). The discard happens right before the prompt is written. Residual risk: input that reaches the terminal after the discard but before the user could read the prompt is taken as the answer; accepted as a limitation (§10).
- [OQ-1] Ctrl+C and Ctrl+Break at the target prompt, during the preview output or at the confirmation prompt. Recommended: **cancel, exit `4`**, message "cancelled; nothing was changed", consistent with D-050 and with Esc. The alternative is exit `1` as an interrupted network step (D-046). **SIGTERM** (an external stop, not a decline; D-052 D-5 gives it exit `1` elsewhere) is part of the same question: recommended one rule for everything before the confirmation is accepted, **all signals cancel with `4`** (simplicity); the alternative splits it (Ctrl+C and Ctrl+Break `4`, SIGTERM `1`). #14 follows the answer.
- [S-5] A signal that arrives while the answer is being read is a cancel (OQ-1). If it arrives **after** the answer was accepted, UC-06 §4.9 and §5 govern (interrupt during execution). The code checks for a pending interrupt after reading the answer and before `Confirm`; once `Confirm` has accepted, it calls `runBatch` without another check, as the UC-06 plan requires.

### 4.7 Zero eligible repositories (FR-39, BR-21)

[AR FR-39, BR-21] When no selected repository is eligible (for example all already in the target):

- the preview shows the skipped list with reasons;
- [S-4] no warning is shown (nothing will change) and one line says that no selected repository can be changed and nothing was changed;
- **no confirmation prompt**, no request after the listing (not even a revalidation or a credential refresh), no change, exit `0` [AR FR-39, BR-21]; [S-4] **no report** (BR-21 does not say it; the Issue and this suggestion do).

The same holds when the selected repositories are all forks, all archived, or any mixture of skipped reasons.

### 4.8 After the confirmation: UC-06

[AR UC-06 §4.1..§4.12, §5] Everything after an accepted confirmation is UC-06: pre-execution credential check, serial processing in display order, one progress line per repository on standard error, revalidation, one change request, no retry, ambiguity, batch stops, interrupt, crash, output failure, the report on standard output and the exit status (`0`, `3`, `1` by outcomes; never `4` after confirmation). UC-04 adds only what follows.

**Call-site obligations at `runBatch`** (UC-06 plan §3, §6.5; slice 6 validation section 10 item 1):

1. [AD D-056 D-2] `runBatch` is called **right after** `Confirm` returned the confirmed set, with nothing between them, and the code never calls `exec.Execute` directly (so the signal wiring, the progress line, `OnCredentials` and the crash handler are always used). The confirmed set comes only from `Confirm`.
2. [AR NFR-01, BR-15] `batchConfig.Session` is **the guard's session of this run** (the one returned by the selection step). [S-9] UC-04 never upgrades the credential, so there is **no earlier access token** to pass; `EarlierAccess` is empty. (#14 re-verifies the upgrade case, where the earlier token must be passed.)
3. [AD UC-06 plan §6.5] `OnCredentials` is set by `runBatch` itself; UC-04's obligation is that no other path executes the batch. This is how the renewed access and refresh tokens reach the progress-line redaction (QA-V102).
4. [AD UC-06 plan §7.1] `batchConfig.GOOS` is `Deps.GOOS`. For a visibility change the report has no restore commands (no copy exists), so the value has no visible effect here; it is checked by review (AC-22) and exercised for real by #14.
5. [AD UC-06 §4.2] The pre-execution credential check runs inside `runBatch`; UC-04 adds no refresh or permission request of its own.

[S-9] **Long stay before confirmation.** UC-04 makes no request between the listing and the confirmation (§4.1). If the user stays long in the view or at a prompt and the access token expires, UC-06 §4.2 handles it when execution starts: the token is refreshed (an expired access token is "less than 1 h left"), or, if the refresh is rejected, every confirmed repository is `not executed` "credential rejected", exit `1`. This resolves the point UC-06 §12 handed to #13/#14 [S-9]. The permission list was read at the guard; a permission removed meanwhile shows up as the §4.6 "insufficient permission" stop of UC-06.

### 4.9 Required permission (FR-33)

- [AR FR-33, D-022, TQ-2] A visibility change needs `repo` and **never** `delete_repo`. Listing and visibility changes work with a credential that lacks the delete permission, and UC-04 **never requests** the delete permission (no upgrade flow, no prompt about it).
- [AR FR-33] The granted scopes are checked **before the preview** (here: at step 4, before the listing, with the same code path as UC-02/UC-03, which also needs `repo`). A credential without `repo` fails with the UC-02 permission message, exit `1`, before any listing request and before the preview.
- [AD D-040] FR-03 and FR-33 are re-verified end-to-end here: AC-01, AC-02, AC-23.
- [S-9] The permission check of this command uses the visibility operation's requirement (`repo`), which equals the listing's. How DEV parameterizes it is P-2.

### 4.10 The visibility change as a UC-06 `Operation`

This is the declaration UC-06 §4.6 and §4.10 expect from the caller. UC-06 owns every classification table; the operation only **reports observations** (UC-06 plan §4.1, §4.2). Labels: [AD ADR-0005 item 2] for the endpoints, [S-7] and [S-8] for what this spec adds.

**Kind.** `plan.Operation` visibility with the target. [AD UC-06 plan §3] `Execute` refuses an operation whose `Kind()` differs from the confirmed one.

**Read (revalidation)** [AD ADR-0005 item 2, UC-06 §4.4]: `GET /repos/{owner}/{repo}` built from the confirmed snapshot. The state is complete only if the identifier is greater than 0 and owner, name and visibility are non-empty, and `fork` and `archived` are present (UC-06 plan §4.2, §6.4). [S-7] **This operation's `Read` additionally enforces that visibility is `public` or `private`** (ASCII case-insensitive) by returning an empty visibility for any other value (for example `internal`), because `exec.compare` only requires a non-empty value; when the `visibility` and `private` fields are both present and disagree, the state is incomplete too (P-7). Incomplete means fail closed. [S-7] `Read` returns the context's error itself (`context.Canceled`), never wrapped as a network error, when the interrupt aborted it; the change request, the state check and the probe use the detached context with its deadline (UC-06 plan §6.7; QA-V93 operation half, AC-28).

**Change request** [AD ADR-0005 item 2]: `PATCH /repos/{owner}/{repo}` with a JSON body of **exactly one field**, `{"visibility":"public"}` or `{"visibility":"private"}` (validated live in PoC-4). [S-7] The body never carries another field (in particular never `archived`, `name` or `private`). `owner` and `name` are validated as single path segments (ASCII letters, digits, `.`, `-`, `_`; not `.` or `..`) and anything else is blocked before a connection (UC-06 plan §4.3).

**Success response (S-5 of UC-06)** [S-8]: exactly one response counts as success: **HTTP 200 whose body is readable and states the confirmed identifier (`id`) and the target visibility**. PoC-4 observed a 200 with the new visibility in the body for the private direction. Anything else that is not matched by a row of UC-06 §4.6 is ambiguous: this includes a 200 whose body has a different identifier, shows the **old** visibility (GitHub applies visibility changes asynchronously, [H-2]), is unreadable or incomplete, and any other 2xx (201, 202, 204). [Clarification SI-5, approved by D-061] A 200 whose `private` field is present and contradicts `visibility` does not prove success: it is ambiguous, as for the state check, which then gives `unknown`, never `succeeded`.

**Responses.** Every other response follows UC-06 §4.6 unchanged. Visibility-specific recognition, in the core and only for this operation [AD UC-06 plan §4.3]: the 403 with GitHub's archived message ("Repository was archived so is read-only.", PoC-4) and the 422 "A previous visibility change is still in progress" are recognized from the sanitized message. A 307 or 301 is never followed and never re-sent: "changed since preview" [AD ADR-0005 item 3]. No `Idempotency-Key` or `X-Idempotency-Key` header is sent.

**State check (S-7 of UC-06)** [S-8]: `GET /repos/{owner}/{repo}` from the confirmed snapshot, once, read-only. `EvidenceID` is the `id` read from the response. Results:

| Response | State | Outcome through UC-06 §4.10 |
|---|---|---|
| 200, `id` equal to the confirmed identifier, visibility equal to the target | applied | `succeeded` |
| 200, `id` equal to the confirmed identifier, visibility is the other value | not applied | `unknown` "verify on GitHub", detail names the original failure (D-032: never `failed`) |
| 200 with a different `id`, an unreadable or incomplete body, an unknown visibility value; 404 or 3xx (a name-only result is never evidence); 5xx; timeout; any other result | cannot be determined | `unknown` "verify on GitHub" |
| 401, rate limit, global 403 | stop cause | `unknown` "verify on GitHub" with the stop cause as detail; the batch stops (D-054 OQ-3) |

**What counts as unknown.** A change request that was **sent** (or may have been) and whose outcome the state check cannot prove: timeout or network error after a connection was obtained, 5xx, unreadable response, an unlisted status, a 200 that does not prove success, with a state check that shows the old visibility or cannot determine the state. [AR BR-20, FR-38] Never `succeeded` without positive evidence about the confirmed identifier. A request that **certainly never left the machine** (no connection obtained, [H-3]) is `failed` "network error" and gets no state check (UC-06 §4.6, S-6).

**Spacing.** [AD ADR-0005 item 6, UC-06 §4.3] At least 1 s between change requests, waited before the revalidation of a visibility change. [AR FR-19, BR-11] A "still in progress" 422 is `failed` "refused by GitHub" with detail "try again later: <GitHub's sanitized message>" and is never retried.

### 4.11 The GitHub client is HTTP/1.1 only (D-056 D-10)

[AD D-056 D-10, ADR-0005 item 3 amendment] When the adapter is edited for #13, the **whole** GitHub client is restricted to HTTP/1.1 with keep-alives disabled, so one transport serves every request, change requests included. Reason: Go's HTTP/2 client can re-send a `PATCH` after `REFUSED_STREAM` or `GOAWAY`, and its HTTP/1.1 client can replay a request on a reused connection; "never re-sent" (FR-35) must hold at the transport (UC-06 plan §6.3, QA-P6-01, QA-P6-22, QA-P6-23). Required settings: `Protocols` HTTP/1 only, `ForceAttemptHTTP2` false, an empty `TLSNextProto` map, `TLSClientConfig.NextProtos = ["http/1.1"]`, `DisableKeepAlives` true; still behind the network allowlist and the no-redirect rule (NFR-10). The allowlist gains `GET` and `PATCH` on `/repos/{owner}/{repo}` with the §4.10 path validation.

The **criterion** [AD D-056] is the stub test of AC-17: it uses the **production constructor** of the client, adding only the test root certificate to its TLS configuration (a test that replaces the whole TLS configuration can pass while production fails), against a TLS stub that offers `h2`, and shows that HTTP/1.1 is negotiated and that exactly one request arrives when the connection is dropped, for every gateway method. The delivered UC-01 and UC-02 tests must pass unchanged. [S-10] After this change, the wording "never re-sent" in UC-01, UC-02, `ports.GitHubGateway` and the adapter comments becomes true of the transport, and DEV updates those comments.

## 5. Exit Status

[AR NFR-05], [AD ADR-0008]. Every scenario maps to one row.

| Scenario | Code | Label |
|---|---|---|
| Help | `0` | [AR] |
| Zero eligible repositories at the preview (§4.7), including all skipped; empty account (UC-02) | `0` | [AR FR-39, BR-21, FR-08] |
| Executed (UC-06): every outcome `succeeded` or `skipped` | `0` | [AD UC-06 §5] |
| Executed: at least one `succeeded` and at least one `failed`, `not executed` or `unknown` | `3` | [AD UC-06 §5] |
| Executed: no `succeeded` and at least one `failed`, `not executed` or `unknown`, including every pre-execution failure (UC-06 §4.2) | `1` | [AD UC-06 §5] |
| Interrupt, crash, output failure after confirmation | as UC-06 §5 | [AD UC-06 §5] |
| Declined, wrong or empty confirmation; empty target; Esc or Ctrl+C key in the selection view; end of input at a prompt (a mistyped target asks again, [OQ-2]) | `4` | [AR BR-04, FR-14, NFR-05], [AD D-050] |
| Signal (SIGINT, Ctrl+Break, SIGTERM) at a prompt or the preview | `4` | [OQ-1] recommended for all signals; alternatives: `1`, or SIGTERM `1` only |
| Not an interactive terminal; no connection or rejected; missing `repo`; listing failure; interrupt before the selection view is shown (D-046); terminal read or write error; crash before confirmation | `1` | [AR NFR-05, FR-03, FR-33, FR-40], [AD D-046, UC-03 §4.6] |
| Invalid invocation | `2` | [AR NFR-05] |
| `4` once the confirmation was accepted | never | [AD UC-06 §5] |

## 6. Messages

**Shown**: the UC-02/UC-03 messages for terminal, connection, permission and listing outcomes, unchanged; the target prompt [S-2]; the preview and warnings [AR BR-03, BR-06, BR-07]; the confirmation prompt [S-5]; "cancelled; nothing was changed" [AR FR-14]; the zero-eligible line [S-4]; from the accepted confirmation on, the UC-06 progress lines, stopping notice, report and messages (including the extra line on standard error when the report cannot be written to standard output, approved at the UC-06 gate, D-059).

**Never shown, logged or written to a file RepOps creates** [AR NFR-01, NFR-02, BR-15]: tokens (raw or encoded), authorization headers, the keychain value, panic values and stack traces. RepOps creates no file in this use case.

**Sanitization** [AR NFR-08], [AD ADR-0002 item 7]: every repository name, owner, description and GitHub message is sanitized (UC-02 §3 set, visible escapes) at the preview, in the prompts and in the report; each repository occupies exactly one line or entry. The warnings and prompts are RepOps' own constant text, never built from GitHub data.

**Message intents** (not final copy), English [AR NFR-12], each saying what to do when known [AR NFR-04]:

| Situation | Intent |
|---|---|
| Not a terminal, no connection, no `repo`, listing failure | UC-02/UC-03 messages |
| Mistyped target | "target must be public or private" and the prompt again [OQ-2] |
| 200 with a different identifier | the report says only "verify on GitHub" (UC-06 phrase list is closed); see §10 and [OQ-7] |
| Cancel at any prompt | "cancelled; nothing was changed" |
| Zero eligible | "no selected repository can be changed; nothing was changed" |
| Confirmation for public | "N repositories will become public; type N to confirm" |
| Confirmation for private | "N repositories will become private; continue? [y/N]" |
| Terminal could not be read at a prompt | "the terminal could not be read; nothing was changed; run the command again in an interactive terminal" |
| After confirmation | UC-06 §6 table |

## 7. Acceptance Criteria

Offline ACs use the UC-02 fakes (gateway, credential store, fixed time zone, sentinel secrets), the UC-06 test pieces, the selection fake caller or the production selection step driven by a fake terminal, a controlled clock (`testing/synctest`, D-041) and a **local TLS stub server** where the real HTTP adapter is needed. Fixture `F4`: owned repositories `alpha` (private), `beta` (private), `gamma` (public), `delta` (public fork), `epsilon` (public, archived), `zeta` (private, archived fork), `eta` (private fork), with distinct identifiers. All ACs are mandatory once the owner approves the Suggestions they depend on; inline marks keep the dependency visible. A manual or live AC is satisfied only by the evidence the README requires; DEV and QA never claim one as done.

**Start, connection and permission**

- **AC-01** (FR-03, FR-32, D-040, UC-03 S-9; offline) Given, separately, no stored credential, a credential rejected at `GET /user`, and a connection removed by `logout` just before the run, when the visibility command runs, then it fails with the UC-01 message telling how to connect, no listing, selection, target prompt or repository request happens (the gateway records only the guard's calls), exit `1`. Given standard input or standard output not a terminal, then the message of UC-03 S-9, the credential store is not read, no request, exit `1`. Help works without a terminal; an invalid invocation exits `2`.
- **AC-02** (FR-33, D-040; offline) Given a credential with `repo` and without `delete_repo`, then the whole flow of AC-14 succeeds, no delete-permission request or prompt appears, and no scope request is made. Given a credential without `repo`, then the UC-02 permission message appears, exit `1`, and neither the listing nor the preview is reached.

**Target, preview, eligibility**

- **AC-03** [S-2] (FR-15; offline) Given a selection, when the user types `public`, `PUBLIC`, ` private ` (spaces) or `Private`, then the run continues with that target. [OQ-2] Given `publik`, `both` or `1`, then a short message and the prompt again (the selection is kept); given empty input, end of input or Ctrl+C at that prompt, then it cancels: no request after the listing, no report, exit `4`. (If the owner chooses the alternative of OQ-2, any of these inputs cancels.) Both options are available.
- **AC-04** (FR-16, BR-03, BR-07; offline) Given `alpha`, `beta` (private) selected and target `public`, then the preview names the operation and the target, lists `owner/alpha` and `owner/beta` by full name, shows the number of eligible repositories (2) and the four BR-07 statements (§4.5), including that the Actions history and logs become visible (D-060), and the gateway recorded no write. [S-3] Each eligible line shows its current visibility. Given a 100-character name and 150 eligible repositories, every name is printed in full, one per line, none clipped or omitted.
- **AC-05** (FR-16, BR-03, BR-06; offline) Given `gamma` selected and target `private`, then the preview shows the three BR-06 statements and not the BR-07 ones; with target `public` the BR-07 statements and not the BR-06 ones.
- **AC-06** (FR-17, BR-13, BR-Q2, D-034; offline) Given `F4` fully selected and target `private`, then `gamma` is eligible, `alpha`, `beta`, `zeta` and `eta` are skipped "already private" (`zeta`: "already private" over fork over archived, `eta`: "already private" over fork), `delta` skipped "fork: visibility cannot be changed", `epsilon` skipped "archived"; each has exactly one reason; the repositories keep their state. With target `public`: `alpha`, `beta` eligible; `gamma` "already public"; `delta` "already public"; `epsilon` "already public"; `zeta` and `eta` "fork: visibility cannot be changed". The FR-17 fixture (one public, one private, one fork, one archived public non-fork, target private) gives 1 eligible, "already private", "fork: visibility cannot be changed" and "archived". The skip lines are shown before the prompt.
- **AC-07** (FR-39, BR-21, D-018; offline) Given, separately, all selected already in the target, all forks, all archived, and a mixture, then the preview lists the skipped repositories with reasons, [S-4] no warning is shown and one line says nothing can be changed; no prompt is shown (the fake terminal records no read of a line after the preview), no revalidation, refresh, change or other request is sent **after the listing**, [S-4] no report, exit `0`.

**Confirmation and cancel**

- **AC-08** (FR-18, BR-04, D-056 A-5; offline) Given target `public` with 3 eligible (and 5 selected), when the user types `3`, ` 3 `, `3` followed by CRLF or `3` with a non-breaking space around it, then the run proceeds; for `2`, `5`, `yes`, `y`, `03`, `+3`, `3.0`, a non-ASCII digit three and empty input, it cancels, nothing is sent after the listing, no report, exit `4`, and the user is not prompted again. [S-5] The prompt contains the number 3.
- **AC-09** (FR-18, BR-04; offline) Given target `private` with 2 eligible, when the user types `y`, `Y`, `yes`, `YES`, `Yes`, then the run proceeds; for empty input, `n`, `no`, ` y`, `y ` (trailing space), `yy`, `2`, a non-ASCII look-alike of `yes` and `ok`, it cancels as AC-08.
- **AC-10** (FR-14, NFR-05; offline, capability level and end-to-end) Given any cancel of this use case (Esc or Ctrl+C key in the view, wrong target, wrong or empty answer, end of input at a prompt, and per [OQ-1] a signal at a prompt), then no visibility change, revalidation, refresh or any other request is sent after the listing, the credential store is unchanged (unless the guard refreshed), no file or folder was created, no report, and the exit status is `4` (a read error at a prompt: `1`). The ending is decided by the prompt result and never by reading the selection afterwards.
- **AC-11** [S-5] (BR-04, FR-18; offline) Given a fake terminal whose answer is a wrong text while the preview is for 3 eligible repositories, then `Confirm` receives exactly the typed text and nothing starts; given the code, no path builds the confirmed set from a computed count (also AC-22).
- **AC-12** [S-6] (QA-S3-16, D-051; offline) Two cases with a fake terminal. (1) Stale input: the input buffer holds `3\n` when the confirmation prompt is about to be displayed; then the terminal's discard was called **before** the prompt was written, the stale text was not read as an answer, and the run waits for the next typed line (a wrong line cancels, a correct one proceeds); the same for the target prompt. (2) A two-line paste `public\n3\n` arriving at the target prompt: the target prompt reads `public`, the second line `3` is still pending when the confirmation prompt is about to be displayed, is discarded, and the confirmation waits. With a terminal that has no discard, the run still works (best effort).
- **AC-13** (FR-14, NFR-05, D-050; offline) Given the prompts, the preview output and the view, when a signal ends the run in each state, then the result follows [OQ-1] (recommended: no change, "cancelled" message, exit `4`). In-process the signal is delivered as production maps it; a **real Ctrl+Break** reaches a test-helper child on Windows when the run has a console (otherwise recorded as **not verified**); real SIGINT and SIGTERM only under CI. A signal that arrives after the accepted answer is handled by UC-06 (AC-14 of UC-06): the batch result is reported and the exit follows UC-06 §5.

**Execution (call site and operation)**

- **AC-14** (FR-15..FR-19, FR-29, BR-17; offline, end to end through the CLI dispatch with the real visibility `Operation`, a fake gateway and a controlled clock) Given `alpha`, `beta` selected and target `public`, confirmed with `2`, then the gateway log shows for each repository in display order a revalidation `GET`, then exactly one `PATCH` whose body is `{"visibility":"public"}`; the second `PATCH` is at least 1 s after the first and the spacing wait ends before the second revalidation; a progress line precedes each repository on standard error; the report on standard output has 2 `succeeded` entries and the totals; exit `0`. The same with target `private`, `gamma`, confirmed with `y`. Given a mixed selection, the skipped ones keep their preview reason in the report (UC-06 AC-01).
- **AC-15** [S-9] (D-056, UC-06 plan §3; offline) Given a fake that records the `runBatch` configuration, then it is called once, directly after an accepted `Confirm`, with the guard's session, an empty earlier token, `GOOS` equal to `Deps.GOOS`, the confirmed set built by `Confirm`, the real visibility `Operation` whose `Kind()` equals the confirmed operation, no `Copier`, and the run's gateway and credential store; it is not called on any cancel or on zero eligible; no other code path calls `exec.Execute`. Given a guard that refreshed the token at the start, the session passed holds the new token.
- **AC-16** [S-7], [S-8] (FR-19, FR-35, FR-38, BR-20, UC-06 §4.6/§4.10; offline, real operation against a fake HTTP responder through the real adapter) Given, one case at a time on repository 2 of 3: `PATCH` returns 200 with the confirmed `id` and the target visibility; 200 with a different `id`; 200 with the old visibility; 200 with an unreadable body; 204; 500; a timeout after a connection was obtained. Then the first is `succeeded` (no state check) and the others follow §4.10: exactly one `PATCH` is recorded for repository 2, one state check follows, and the outcome is `succeeded` only if the state check returns 200 with the confirmed `id` and the target visibility; if it returns the old visibility, a different `id`, 404, a redirect, an unreadable body, 5xx or a timeout, the repository is `unknown` "verify on GitHub" with the detail naming the original failure; repositories 1 and 3 are processed. A state-check stop response (401, rate limit, global 403) gives `unknown` with the stop cause and stops the batch; a state-check 403 that is not SSO is followed by one read-only `GET /user` probe (assumption A-1 of the UC-06 implementation plan, §12), so the log then shows the state check plus that probe. The `PATCH` body has exactly one field in every case.
- **AC-17** [S-10] (FR-35, ADR-0005 item 3, D-056 D-10; offline, local TLS stub) Given the **production constructor** of the GitHub client with only the stub's test root certificate added, against a stub that offers `h2` and `http/1.1`, then for **every** gateway method (device code, token poll, refresh, `GET /user`, the GraphQL listing page, the repository `GET`, the `PATCH`) HTTP/1.1 is negotiated; when the stub drops the connection after reading the request, exactly **one** request of that kind arrived at the stub (no re-send), including the `PATCH`; two consecutive requests use two connections (no reuse); no `Idempotency-Key` or `X-Idempotency-Key` header is sent. The UC-01 and UC-02 tests pass with no change of expectation (their fakes and contract tests may need new methods, P-9).
- **AC-18** [H-3] (BR-17, FR-34, ADR-0005 item 3, UC-06 plan §6.6; offline, local TLS stub) Given a stub that answers a `GET` with 301 and a `PATCH` with 307, each with a `Location` that points at a second stub path, then the second path receives **no request**, the `PATCH` is not re-sent, and the repository is `failed` "changed since preview". Given a change request that fails before any connection is obtained (the stub port closed, a name that cannot resolve), then `NotSent` is true and the repository is `failed` "network error" with no state check; given a connection obtained and then dropped, `NotSent` is false and a state check follows.
- **AC-19** [S-7] (FR-35, NFR-10, ADR-0005; offline) Given the allowlist, then a `GET` and a `PATCH` on `/repos/{owner}/{repo}` with a valid owner and name are allowed; a name containing `/`, `..`, `%2f`, a space or a control character, an empty segment, or any other path or host is blocked before a connection, with no network call. For `Read` the repository is `failed` "revalidation could not be completed"; if `Change` could be blocked it reports `NotSent` (`failed` "network error"), never `unknown`.
- **AC-27** [S-7] (BR-17, FR-34; offline) Given a revalidation read that returns visibility `internal`, an empty visibility, `INTERNAL`, or `visibility` and `private` that disagree, through the real operation, then the repository is `failed` "revalidation could not be completed", no `PATCH` is sent for it, and the others are processed. `Read` accepts `PUBLIC`, `Public` and `private` (case-insensitive). [OQ-5] The preview side is tested according to the owner's answer.
- **AC-28** [S-7] (BR-19, QA-V93 Operation half, D-052; offline, real operation and adapter through a stub or fake HTTP) Given an interrupt during the revalidation `GET`, then `Read` returns `context.Canceled` itself (never wrapped as a network error), the repository is `failed` "interrupted" and no `PATCH` is sent. Given an interrupt while the `PATCH` is pending, while the state check is pending, and while the 403 probe is pending, then each request runs on the detached context with its deadline (not done, deadline present, about 30 s), is not cancelled, finishes, is not re-sent, and the repository gets its real outcome; the batch then ends as UC-06 AC-15. (AC-27 and AC-28 were added in revision 2 and are placed here by topic, after AC-19; the list is therefore not in numeric order.)
- **AC-20** (re-verification, see the map below; offline, the real operation through the CLI dispatch with a fake repository gateway, and the real operation and the real adapter through a local TLS stub with the real executor; the one line that joins the two (`cmd/repops` wiring) is checked by the production-wiring test, which asserts that `Gateway` and `Repositories` are the same non-nil client. [Clarification SI-1, approved by D-061]) Given a batch of 5 plus 1 skipped at preview, then:
  1. (FR-28, FR-30) one refused change gives `failed` for that repository only, the others `succeeded`, exit `3`; all refused, exit `1`; the report has one entry per selected repository, `not executed` apart from `failed`, with totals;
  2. (FR-31, UC-06 AC-08, AC-09, AC-10) a non-archived 403 on the change with a successful probe gives `failed` "remote authorization refused (HTTP 403)"; the archived message gives `failed` "refused by GitHub" with that message and no probe; a 404 gives "repository not found"; the 422 "in progress" gives "refused by GitHub" with detail "try again later: ..." and exactly one `PATCH`;
  3. (FR-34) a renamed (301), recreated (new id), transferred and gone (404) repository at revalidation each give `failed` "changed since preview", and a repository now already in the target, a fork or archived gives `skipped` with one reason; no `PATCH` for any of them; the others are processed;
  4. (FR-35) every case above shows one change request per repository at most;
  5. (FR-36, BR-18) a 401, a rate limit with a reset time, a global 403 and a removed `repo` on repository 3 stop the batch: 3 `failed` with the reason, 4 and 5 `not executed` with it (and the retry-after value), 1 and 2 keep `succeeded`, the skipped one stays `skipped`, exit `3`; a credential renewed before execution whose save fails gives all `not executed` "credential could not be saved", exit `1`;
  6. (FR-38, BR-20) the timeout cases of AC-16;
  7. (FR-29) a panic injected after the confirmation gives the partial report (UC-06 AC-17), with no panic value.
- **AC-21** (NFR-01, NFR-02, NFR-08, BR-15; offline) Given repository names, owners, descriptions and GitHub messages containing ANSI and OSC sequences, CR/LF, U+202E, U+200B and the run's sentinel credentials (access, refresh, renewed pair, raw and encoded), then in the preview and the prompts no raw control character, no access token (raw or encoded) and no token-shaped value appears; in the progress lines, the report and every error message no raw control character appears and none of the run's sentinel credentials, raw or encoded, appears; each repository is one line or entry, and no file was created. [Clarification SI-2, approved by D-061: the preview knows only the session access token, so a refresh token it does not know is covered only by the token shape (Q-2)]
- **AC-22** (FR-34, FR-35, ADR-0002, UC-06 AC-24; review) Given the code and message catalogue, then: the confirmed set is built only by `Confirm`, from the typed line; `runBatch` is the only caller of `exec.Execute`; `Deps.GOOS` reaches `batchConfig.GOOS`; the `PATCH` body has one field; no retry path or redirect-following exists for a change request; the unset operation or target cannot reach the preview; the delete permission is never requested; no option such as "yes to all" exists; every message is English and states what to do (NFR-04, NFR-12); the preview, warnings and prompts are constants not built from GitHub data.
**Live, manual and CI**

- **AC-23** [S-11] (FR-03, FR-19, FR-28..FR-31, FR-33, FR-34, FR-35, FR-38, FR-39, BR-07; **live**, machine account `yeahOkLu23` only, never the owner's personal repositories, the exact operation list approved by the owner **before** the run, D-026) Procedure and evidence below. Pass criteria: every step's expected result observed; the visibility seen on GitHub matches the report; nothing outside the approved fixture repositories changed.
- **AC-24** [S-6] (FR-14, FR-18, BR-04, NFR-08, QA-S3-16; **manual**, real Windows terminals: Windows Terminal, PowerShell/conhost, cmd; offline fixture data through a harness, no GitHub) The owner follows the steps in "Manual steps A" and records the evidence the README requires. [Clarification approved by D-062] Three **observation-only** items are recorded per terminal in the same run and are **not pass criteria**: (i) whether a half-typed line is left after Ctrl+C at a prompt; (ii) whether the shell receives a stray line after Ctrl+Z then Enter at a prompt (the `\r\n` survives the input flush); (iii) a paste of more than 4,096 bytes at a prompt: it is drained, never taken as an answer, and not left for the next prompt. Optionally, at the owner's choice, steps 3 to 6 are repeated on a classic console.
- **AC-25** [S-5] (FR-37, BR-19, NFR-05, D-052, UC-06 §4.9; **manual**, real Windows terminals, offline fixture data) The owner follows "Manual steps B".
- **AC-26** (NFR-03; CI) The offline ACs pass on Windows, macOS and Linux runners, including the SIGINT, SIGTERM and closed-stderr child tests of UC-06 (UC-06 slice 6 validation section 10 item 3) and the race detector. *Until CI exists (separate owner authorization), Windows only (D-025).*

### Re-verification map

[AD UC-06 §1, §12; UC-06 slice 6 validation section 10] What UC-06 verified only at capability level, and where it is re-verified here.

| Requirement or item | Offline here | Live or manual here |
|---|---|---|
| FR-03 (no connection fails before any repository request), FR-32 (after logout) | AC-01 | AC-23 steps L0, L7 |
| FR-33 (visibility without delete permission) | AC-02 | AC-23 steps L1, L2 |
| FR-13, FR-14 (empty selection, cancel; end to end) | AC-10 (UC-03 AC-11/13 reused) | AC-24 |
| FR-28, FR-30 | AC-14, AC-20.1 | AC-23 L1..L4 |
| FR-29 (report) | AC-14, AC-20.1, AC-20.7 | AC-23, AC-25 (real look) |
| FR-31 | AC-20.2 | AC-23 (success path only; the failures are not provoked live) |
| FR-34 | AC-18, AC-20.3 | AC-23 L1 (real revalidation matches) |
| FR-35 | AC-16, AC-17, AC-18, AC-20.4 | AC-23 (one `PATCH` per repository) |
| FR-36 | AC-20.5 | - (not provoked live) |
| FR-38 | AC-16, AC-20.6 | - (a real timeout is not provoked) |
| FR-39 | AC-07, AC-10 | AC-23 L5 |
| Call site: `Deps.GOOS`, session, earlier token, `OnCredentials` (QA-V92(e)) | AC-15, AC-22 | - |
| Declined confirmation gives exit `4` | AC-08, AC-09, AC-10 | AC-23 L6, AC-24 |
| Unix child tests, SIGPIPE, `-race` | AC-26 (CI) | - |
| A real closed pipe on Windows | - | AC-25 step B3 (standard error only; see §10) |
| Owner's look at the report in a real terminal | - | AC-25 |
| Ctrl+C in a real terminal; type-ahead and paste | AC-12, AC-13 | AC-24, AC-25 |
| QA-V93, Operation half (interrupted read returns `ctx.Err()` unwrapped; change request, state check and probe on the detached context with the 30 s deadline) | AC-28 | - |
| QA-V93 copier half, QA-V86, QA-V87 (real copier contract) | not applicable (no copy) | #14 |

### Live procedure (AC-23) [S-11] [OQ-4]

Pending the owner's approval of this exact list, nothing below is authorized. Rules: machine account only (browser signed in as `yeahOkLu23` and **verified before authorizing**, D-026); only the fixture repositories named below, created or confirmed by the owner for this purpose, private or public as stated, non-fork, non-archived, empty, no description and no data of value; the shipped binary built from `./cmd/repops` at the checked commit with `GOTOOLCHAIN=local` and no build tags (as UC-03 AC-27); temporary folder outside the repository; evidence as repository names, visibility before and after, exit codes and pass or fail only, never tokens; cleanup is step L8. The visibility command itself does **not** print the connected account, so the protection against writing to another account is: (1) L0 shows "connected as `yeahOkLu23`" and L1 follows **immediately**, with no `logout` or `login` in between; (2) the fixture names are unique and exist only in that account; (3) the owner checks the fixtures in the machine account's browser before L1. The owner's personal repositories are never named in any step.

**Independent check of GitHub's state** (instead of asking RepOps itself): after each write step, an unauthenticated read-only `GET https://api.github.com/repos/yeahOkLu23/<name>` (no token): HTTP 200 means public, 404 means private; and/or the machine account's repositories page in a browser signed in as that account. `repops list` is not used as evidence of GitHub's state.

Fixtures (to be created by the owner, each creation being a write that is part of this approval): `repops-e2e-vis-a` and `repops-e2e-vis-b` (private), `repops-e2e-vis-c` (public). Names are placeholders until approved.

| Step | Operation | Expected |
|---|---|---|
| L0 | `logout`, then `login` with `repo` only as the machine account; the scopes lack `delete_repo` | connected as `yeahOkLu23`; no delete-permission request (FR-33) |
| L1 | Run the command, select `a` and `b`, target `public`, type `2` | both `succeeded`, exit `0`, and the independent unauthenticated check shows both public (200); the revalidation matched (H-1, P-3 values compared live). Clarified by D-063: whether the real 200 body already carried the new `visibility` (H-2) is not observable on the shipped binary (a 200 that does not prove the change leads to a state-check `GET`, and both paths report `succeeded`), so it is not an expected result; H-2 stays a Hypothesis. The spacing is not observable on the shipped binary; it is AC-14 |
| L2 | After at least 60 s (the 422 window was not measured, ADR-0005), run again, select `a` and `b`, target `private`, type `y` | both `succeeded`, exit `0`; the independent check shows both private (404) |
| L3 | Select `a`, `b` (private) and `c` (public), target `private`, type `y` | `c` the only change: `a` and `b` skipped "already private" in the preview; `c` `succeeded`, exit `0` |
| L4 | Optional. Right after L3, select `c` (now private) and target `public`, type `1` | Timing decides: if GitHub still answers 422 "in progress", `c` is `failed` "refused by GitHub" with detail "try again later: ...", one `PATCH`, exit `1`; if not, `c` is `succeeded` and public. Either result is recorded; skipped if the owner prefers not to provoke it |
| L5 | Select `a` and `b` (both private), target `private` | zero eligible: preview with skipped list, no prompt, no `PATCH`, no report, exit `0` |
| L6 | Select `a`, target `public`, type `5` (wrong) | cancelled, exit `4`; `a` unchanged on GitHub |
| L7 | `logout`, then run the command | fails as FR-03 before any repository request, exit `1`; no credential remains (FR-32) |
| L8 | Cleanup, by the owner in the browser, not by RepOps | The owner revokes the RepOps authorization on the machine account at https://github.com/settings/applications (the stored token is already deleted by L7; GitHub keeps issued tokens valid until revoked, FR-32) and keeps or deletes the fixtures. Not a pass criterion |

Archived and fork fixtures are **not** used live: their skip rules and the archived race are covered offline (AC-06, AC-20) and by the PoC-4 live evidence (ADR-0005). If the owner wants them, that is an additional approval.

Evidence (visibility "after each step" comes from the independent check above): recorded on [#13](https://github.com/LorenaMuralha23/repops/issues/13) by the owner or by the orchestrator quoting the owner's report: date, commit hash, OS, per step pass or fail, exit codes, GitHub's visibility after each step.

### Manual steps A (AC-24): prompts, paste, Ctrl+C

Harness: the production flow with a fake gateway and offline fixture data (P-4 of UC-03; no user-facing option added). Fixture: at least 5 private repositories (names of different lengths including one of 100 characters, one with hostile text as UC-03 AC-19) and 3 public ones. Windows Terminal, PowerShell/conhost and cmd, each recording whether the terminal marks pastes.

1. Select 3 private repositories, continue, answer `public`: the preview lists the 3 in full, each with its current visibility, shows the four public-exposure statements, and ends at a prompt that names the number 3. Hostile text appears as visible escapes; no title change, clear or color.
2. Type `2`, Enter: cancelled, prompt returns, cursor visible, typed input echoes, exit code `4` (`$LASTEXITCODE` or `%ERRORLEVEL%`), nothing changed (the harness shows no `PATCH`).
3. Repeat to the confirmation and press Ctrl+C: [OQ-1] result as decided (recommended: cancelled, exit `4`), terminal usable.
4. Repeat to the target prompt and press Ctrl+C: same.
5. Paste test. At the target prompt, paste the two lines `public` and `3` as one block (in a terminal that does not mark pastes the lines arrive as keystrokes). Expected: the target prompt takes `public`; the preview appears; the confirmation prompt **still waits for input**; the `3` was discarded and not run or echoed at the shell later. Repeat with a private target and `private`, `y`. Record whether the terminal marked the paste and what happened.
6. Type-ahead: with the preview shown, press Enter several times before the prompt appears (harness delay): the confirmation does not accept them; a blank answer is only counted after the prompt is displayed. Record the result.
7. Target `private`, answer `y`: the private warning (stars and watchers, forks, Pages, domain) shows before the prompt; `y` proceeds; the run reports success.
8. A selection of only already-private repositories with target `private`: preview, skipped reasons, no prompt, exit `0`.
9. [Clarification SI-4, approved by D-061] At the target prompt and at the confirmation prompt, send end of input (Ctrl+D on Unix; Ctrl+Z then Enter on Windows): expected cancel, exit `4`, terminal usable; record per terminal. Observation, not a pass criterion.

### Manual steps B (AC-25): interrupt, report look, closed pipe

Same harness, with a fake gateway whose change requests return at once (the 1 s spacing gives a window of about N seconds for N repositories, so no artificial delay is needed; DEV may add a slower fake, P-4).

1. Batch of 6 eligible repositories confirmed. After the second progress line, press Ctrl+C in a real terminal: the stopping notice appears on standard error (interleaved with the progress lines, record how it reads), the repository in flight finishes, the rest are `not executed` "interrupted", the report is shown, exit `3` (at least one success); with the interrupt before any success, exit `1`. Terminal usable afterwards. Press Ctrl+C twice quickly: the second changes nothing.
2. A run that finishes normally: the report layout in each terminal: grouping, headings, totals, the full 100-character name (wrapped by the terminal, not clipped by RepOps), no raw control character.
3. Run with `cmd` as `repops ... 2>&1 >CON | more` (or an equivalent that closes a pipe on standard error) and quit `more` early: the run ends without a crash message, the report reaches the console, the exit code follows the outcomes. If the syntax cannot be made to work, record "not verified". [P-5]
4. Close the terminal window during execution: nothing guarantees a report (UC-06 §4.9); re-run `repops list` on the harness to confirm that no repository was changed after the last progress line the owner saw. Recorded as observation, not a pass criterion. Clarified by D-063: the `repops list` re-run is not possible because the harness keeps its fake state in memory only; the replacement observation in the [manual procedure](../qa/manual-uc-04-ac-24-ac-25.md) step B4 (no harness process left after the window is closed) is used instead.

## 8. Edge Cases

- One eligible repository: the number to type for public is `1`.
- Selected 5, eligible 3, target public: `3` is correct and `5` cancels (AC-08).
- A repository that becomes ineligible between preview and execution is `skipped` at revalidation; the report shows it with its reason and the run can still exit `0` (UC-06 §4.4 row 10).
- All eligible repositories turn out skipped at revalidation: report shown, exit `0`.
- A repository renamed while the user is at the prompt: revalidation gives `failed` "changed since preview"; no other repository is substituted (BR-17).
- Making a repository public and private again within seconds on the same repository: GitHub's 422 "in progress"; reported as failed with "try again later", never retried (FR-19).
- A very long preview (>150 repositories): printed in full; the user scrolls (S-3).
- A long stay before confirmation: handled by UC-06 §4.2 (§4.8).
- A repository with 0 commits: visibility change is allowed; no special handling (PoC-4 used empty repositories).

## 9. Security Notes

- [AR BR-17] The executed set is the confirmed set, identified by stable identifier; revalidation immediately before each change; change requests never follow redirects and are never re-sent, now enforced at the transport (§4.11).
- [AR BR-07, D-023] Making a repository public is the irreversible-in-effect direction. The typed count (BR-04) and the exposure warning are the only gate; RepOps does not scan. The prompt text must not be answerable by input that was typed or pasted earlier ([S-6], QA-S3-16).
- [AR NFR-01, NFR-08] Repository names, descriptions and GitHub messages are untrusted data: sanitized everywhere they are shown, never interpreted, never used to build a prompt, a request path (validated, §4.10) or a command.
- [AR FR-33] Least privilege: the visibility change never asks for `delete_repo`.
- [AR BR-15] No token, header or panic value in any output; the run's credential values, raw and encoded, are redacted from relayed text (UC-06 §6).
- The `PATCH` body is a fixed one-field object built by RepOps; no user or GitHub text is copied into it.

## 10. Known Limitations

- GitHub cannot address writes by identifier, so a residual window of milliseconds remains between revalidation and the `PATCH` (TQ-1, D-022, BR-17).
- Windows only until CI exists; real-terminal checks cover Windows terminals only (D-025).
- [S-6] Type-ahead discard is best effort: input that arrives after the discard and before the user reads the prompt is taken as an answer. On macOS and Linux the discard is unverified until CI or a manual check there (UC-03 §10).
- [H-2] Whether GitHub applies a visibility change before returning 200 is not documented; the design treats a 200 that does not show the target as ambiguous and never as success.
- Recognizing the archived refusal and the "still in progress" 422 depends on GitHub's message text (UC-06 §10).
- [OQ-8] **Reduction the owner must accept.** The command requires a terminal on both standard input and standard output (UC-03 S-9), so a closed pipe on **standard output** cannot occur through this command; only a closed standard error can (AC-25 step B3). The UC-06 slice 6 item "stdout and stderr closed pipe, with the real binary" is therefore reduced to standard error, through the harness and not the shipped binary. Step B4 (terminal closed) is an observation only, not a pass criterion.
- **Consequence of TQ-1** (QA-S4-7): a `PATCH` answered 200 with a **different identifier** means the name now points to another repository, so **a repository outside the confirmed set may have been changed**. It is reported only as `unknown` "verify on GitHub" with the generic detail (UC-06's phrase list is closed); the user must check on GitHub. A specific detail would be a UC-06 amendment ([OQ-7]).
- A visibility change after a timeout reported `unknown` may still be applied later by GitHub; the user checks on GitHub (UC-06 §10).
- The live run provokes no failure (rate limit, 401, timeout, SSO); those paths are verified offline and with the stub.
- Git Bash/mintty may be refused as "not a terminal" (UC-03 §10).

## 11. Suggestions for Approval

**All S-1..S-11 were approved by the owner (D-060, 2026-12-09), including the Unicode white-space reading in S-5 (U+00A0 accepted); their ACs are mandatory.** QA opinions are from the [QA review](../qa/spec-review-uc-04.md) section 7 and its re-check of revision 2.

| ID | Suggestion | ACs | QA opinion |
|---|---|---|---|
| S-1 | Step order of §4.1; no request to GitHub between the end of the listing and the accepted confirmation | AC-01, AC-10, AC-14 | Support; steps 3 to 6 in one call is an implementation detail (P-2) |
| S-2 | Target prompt: `public` or `private`, ASCII case-insensitive, white space ignored; a mistyped value asks again; empty input, end of input and Ctrl+C cancel with exit `4` (alternative in OQ-2: anything else cancels) | AC-03 | QA supports re-asking (QA-S4-9) |
| S-3 | Preview layout: one line per repository, current visibility on eligible lines, eligible then skipped then warnings; on standard output; warnings are catalogue constants with the numbered statements | AC-04, AC-05, AC-21 | Support |
| S-4 | With zero eligible repositories: no warning, one explanatory line, no prompt, no request, no report, exit `0` | AC-07 | Support; "no report" labeled S-4 (QA-S4-12) |
| S-5 | Confirmation prompt: names the number to type; end of input is an empty answer (cancel `4`); a terminal read failure is exit `1`; the line passed to `Confirm` is exactly what was typed; the pending-interrupt check after the answer is read; the Unicode white-space reading of the typed number (U+00A0 accepted, as `Confirm` does today) | AC-08, AC-09, AC-11, AC-13, AC-25 | Support; add the white-space decision (QA-S4-8) |
| S-6 | Type-ahead is discarded right before each prompt is displayed; manual paste test | AC-12, AC-24 | Support; AC-12 rewritten (QA-S4-11) |
| S-7 | The visibility `Operation`: `GET /repos/{owner}/{repo}` to read, enforcing `public`/`private` itself and returning the context error unwrapped; `PATCH` with a one-field body; validated path segments; no idempotency header | AC-16, AC-19, AC-27, AC-28 | Support with changes (QA-S4-1, S4-2, S4-6; applied) |
| S-8 | Success is exactly HTTP 200 with the confirmed `id` and the target visibility; any other 2xx or a 200 that does not prove it is ambiguous; state check by name with the id as evidence (name-only results are never evidence) | AC-16 | Support; QA-S4-7 and QA-S4-17 |
| S-9 | `runBatch` call site: guard session, empty earlier token (no upgrade in #13), `Deps.GOOS`, never `exec.Execute` directly; no permission or token check between listing and execution (UC-06 §4.2 handles expiry) | AC-02, AC-15, AC-22 | Support; QA-S4-15 |
| S-10 | Test criteria for the HTTP/1.1-only client (every gateway method, drop test, no reuse, no idempotency header); comment updates for "never re-sent" | AC-17 | Support; QA-S4-5 |
| S-11 | The live procedure L0..L3 and L5..L8 (L4 left out) and its fixture rules (§7) | AC-23 | Support only with QA-S4-3 (applied in revision 2) |

**Hypotheses** (not verified, not approved)

| ID | Hypothesis | Where it is checked |
|---|---|---|
| H-1 | A personal-account repository is only ever `public` or `private` in both APIs, and listing (GraphQL) and revalidation (REST) agree on identifier, owner casing and visibility value (UC-06 plan §6.4, P-3) | AC-23 L1 |
| H-2 | GitHub's 200 to the `PATCH` already shows the new visibility; if the change is applied asynchronously, the 200 may show the old value, which the design treats as ambiguous. Also, GitHub's schema marks `visibility` optional in the 200 body while this spec requires it for success and for the read (safe, but if absent every repository would end `unknown`); the public direction body was never observed (PoC-4 saw the private one) | AC-16 offline. Clarified by D-063: not observable in AC-23 with the shipped binary (L1 checks only `succeeded` and the independent check); stays a Hypothesis |
| H-3 | `NotSent` true only when no connection was obtained (`httptrace.GotConn` never called) identifies "certainly never left the machine" | AC-18 |

## 12. Open Points

**Open questions for the owner**

None open. [AD D-060] The owner answered OQ-1..OQ-8 with the recommended option each (below, kept for traceability; the "Recommended" text is the option chosen).

- **[OQ-1] Ctrl+C and signals at the target prompt, the preview and the confirmation prompt.** (a) Cancel, exit `4`, message "cancelled; nothing was changed", for **all** signals including SIGTERM (consistent with D-050 and the QA expectation, UC-03 §12; one rule for everything before the confirmation is accepted); (b) exit `1`, as an interrupt of a pending network step (D-046); (c) split: Ctrl+C and Ctrl+Break `4`, SIGTERM `1` as D-052 D-5 gives it elsewhere. **Recommended: (a)**: the user is declining, nothing happened, one code is easier to remember. QA agrees with (a) and accepts (c). After the answer was accepted, UC-06 governs. #14 follows the answer.
- **[OQ-2] How the target is chosen, and what a typo does.** (a) A prompt after the selection, as §4.2, where a mistyped value **asks again** and only empty input, end of input and Ctrl+C cancel (nothing is at risk and a cancel would lose the selection; BR-04's "not prompted again" is about the confirmation); (a') the same prompt, but any other input cancels with `4`; (b) a required command argument given at the start (an invalid target is a usage error `2` before anything runs, but the syntax is a new user-facing contract). **Recommended: (a).** QA agrees.
- **[OQ-3] "Back to selection" from the preview.** UC-03 §12 asks #13/#14 to state whether it exists. (a) No: cancel and run the command again; (b) yes: more states, more tests. **Recommended: (a)** (simplicity; the selection is cheap to repeat and the listing is one request set).
- **[OQ-4] The live procedure.** Does the owner approve the exact list L0..L3 and L5..L8 and the fixtures in §7 (L4 is left out), and who types the commands: the owner (recommended, as the UC-02 and UC-03 live checks) or DEV/QA under the owner's approval for each write? **Recommended: approve L0..L3 and L5..L8 (L4 left out, it is timing-dependent and has no pass criterion), run by the owner, after QA confirms the safeguards of §7 (QA-S4-3 applied).** The fixture creations are writes inside that approval.
- **[OQ-5] A listed visibility other than PUBLIC or PRIVATE** (for example `INTERNAL`; believed impossible for a personal account, H-1). (a) Leave it eligible in the preview and rely on `Read` to fail closed after confirmation (`failed` "revalidation could not be completed", nothing changed); (b) the preview treats it as not eligible, which needs a new skip reason, i.e. an amendment of the approved BR-13 and `plan.Skip`; (c) refuse to start with a short error naming the repository. **Recommended: (a)**: the case is believed impossible, and (b) amends approved text for it. QA preferred not showing it as eligible, so (b) or (c) is the safer-looking alternative at higher cost.
- **[OQ-6] Warning text.** GitHub's documentation also says that making a repository public makes its **Actions history and logs** visible and disables push rulesets, and that making it private removes it from the GitHub Archive Program and affects code scanning (QA-S4-14). BR-06/BR-07 are approved text and mention none of these. (a) Keep BR-07 as approved; (b) add "Actions logs" to the public warning (an amendment to BR-07). Not decided here; no addition without the owner's approval. **Recommended: (b) for Actions logs only**, as a likely carrier of secrets, if the owner agrees to amend BR-07. **Answered (D-060): (b), "Actions logs" only, in the make-public warning; BR-07 amended.**
- **[OQ-7] A `PATCH` answered 200 with a different identifier** (§10): (a) keep `unknown` "verify on GitHub" with the generic detail; (b) amend UC-06 with a specific detail telling that another repository may have been changed. **Recommended: (a) for now**, (b) as a follow-up if the owner wants it.
- **[OQ-8] Closed-pipe reduction** (§10): the owner accepts, or not, that the closed-pipe re-verification is reduced to standard error through the harness. **Recommended: accept.**

**Technical points for DEV** (not decided here)

- P-1: command name and syntax; key help; the wording of the prompts, warnings and messages (within the intents and the numbered statements).
- P-2: how the permission check is parameterized so that the visibility command states its requirement (`repo`, `auth.OpVisibility`) while sharing the selection step that currently checks `auth.OpList`.
- P-3: the prompt reader: how it is interrupted by a signal while waiting for a line (OQ-1), how EOF and read errors are told apart, how the discard works on each OS (UC-03 plan D-9), and how an in-flight line read is released when a signal arrives.
- P-4: how the manual harness (offline fixture data and a fake gateway for the production flow, optionally slower than the 1 s spacing) is exposed to the owner without adding a user-facing option.
- P-5: how the closed-pipe check of AC-25 step B3 is driven on Windows without relying on a shell trick; if no reliable way exists, the step stays "not verified".
- P-6: the production constructor of the GitHub client and how the stub test adds only the test root certificate and redirects traffic to the stub without replacing the TLS configuration (D-056 D-10).
- P-7: the REST body fields to compare: `visibility` against `private` when both are present, and what a disagreement means (the spec treats it as incomplete).
- P-9 (QA-S4-5): where the repository read and the visibility change live. `ports.GitHubGateway` has none, and `ForbiddenError` is documented "listing only"; a separate port avoids touching `internal/testfakes` and the gateway contract tests. The typed errors they return (404, 422 and the archived 403 as `UnexpectedError` or `ForbiddenError` with `Detail`) and any new `Step` values are DEV's to propose.
- P-8: the timeouts of the `PATCH`, the state check and the probe (UC-06 plan §6.7).

**Handed to other specs**

- #14 (UC-05): shares the target-less part of this flow (the confirmation prompt rules, type-ahead discard, Ctrl+C decision [OQ-1], the call site obligations) and adds the delete-permission upgrade (the earlier access token must be passed to `runBatch`), the copy folder, the real copier contract (QA-V86, QA-V87, QA-V93), git classification, and the live AC-32b. The HTTP/1.1 client restriction done in #13 is reused.
- UC-06 spec: not amended by this spec. The extra standard-error line when the report cannot be written to standard output (QA-V104) was approved at the UC-06 gate (D-059); the UC-06 §6 message list does not name it, and the owner may want the UC-06 spec to mention it when #12 closes.
- #42 (terminal menu): calls the same flow; no new operation.
- Issue #13 text: its line "out of scope: archived/fork constraints until BR-Q2 is answered" is stale (BR-Q2 is resolved, D-032); the PO updates the Issue at approval.

**Owner decisions recorded**

[AD D-060] (2026-12-09, owner's words: "aprovo S-1 a S-11 e OQ-1 a OQ-8 nas recomendadas"):

- S-1..S-11 approved, including the Unicode white-space reading of S-5.
- OQ-1 (a): all signals, SIGTERM included, cancel with exit `4` before the confirmation is accepted; #14 follows.
- OQ-2 (a): the target is a prompt after the selection; a mistyped value asks again; empty input, end of input and Ctrl+C cancel (`4`).
- OQ-3 (a): no "back to selection" from the preview.
- OQ-4: live steps L0..L3 and L5..L8 approved (L4 left out), run by the owner; each live run still needs the exact operation list approved first.
- OQ-5 (a): an unsupported listed visibility stays eligible in the preview; `Read` fails closed after confirmation.
- OQ-6 (b): "Actions logs" added to the make-public warning only; BR-07 amended.
- OQ-7 (a): a 200 with a different identifier stays `unknown` "verify on GitHub" with the generic detail.
- OQ-8: the closed-pipe re-verification reduced to standard error through the harness is accepted.

D-059 (UC-06 slice 6 gate) is unrelated to this spec.
