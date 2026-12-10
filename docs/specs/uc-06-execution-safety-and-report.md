# UC-06: Bulk Execution Safety and Result Report

- **Status: Approved (D-054), 2026-12-08** — all suggestions S-1..S-17 approved and OQ-1..OQ-6 decided as option (a) (revision 3; QA findings QA-S6-01..QA-S6-23 addressed and approved by QA)
- **Clarified by D-058 (2026-12-09):** the notice for an interrupt is shown only when the interrupt cut something short (§4.9, §4.12 item 1, S-13)
- **Amended by D-056 (2026-12-08):** the "try again later" detail (§4.6, §4.11, AC-10), the path used by the restore commands (§4.12) and one known limitation (§10); see the [implementation plan](../architecture/plans/uc-06-implementation-plan.md) §12
- **Amended by D-064 (2026-12-10):** the restore and re-publish command form (§4.12 item 4: `git --git-dir=<copy path> push ...`), and two next steps in §6 ("local copy failed": check an incomplete folder's content before removing it; "change not applied": for a deletion, keep the local copy until the deletion is verified on GitHub). Still Approved (D-054); implemented within #14
- **Issue:** [#12](https://github.com/LorenaMuralha23/repops/issues/12)
- **Date:** 2026-12-08
- Structure, labels and AC levels: [docs/specs/README.md](README.md)
- QA review: [spec-review-uc-06.md](../qa/spec-review-uc-06.md)
- Depends on: UC-01 ([spec](uc-01-connect-github-account.md), #9): guard, credential lifecycle; UC-02 ([spec](uc-02-list-owned-repositories.md), #10): snapshot fields and stable identifier; UC-03 ([spec](uc-03-select-repositories.md), #11): selected set (§4.9)
- Used by: UC-04 visibility ([#13](https://github.com/LorenaMuralha23/repops/issues/13)), UC-05 deletion ([#14](https://github.com/LorenaMuralha23/repops/issues/14))
- Closes the carried items QA-A29 (§4.7) and QA-A30 (§4.11) of the [architecture review](../qa/architecture-review-mvp.md), as required by D-038(3)

## 1. Purpose and Scope

UC-06 is the shared behavior that runs **after a bulk operation's confirmation is accepted**: it processes exactly the confirmed set, safely, and ends with a per-repository report and a well-defined exit status. It has no operation and no user-facing command of its own.

**In scope**

| Item | Source | Label |
|---|---|---|
| Confirmed set, revalidation, copy gate, fail-closed | FR-34, BR-10, BR-17 | [AR]; read order [S-16], [S-17] |
| Independent processing, no automatic re-send, 403 classification | FR-28, FR-35, BR-11, D-038(1)(2) | [AR], [AD] |
| Pre-execution credential check and batch-stopping failures | FR-36, BR-18, NFR-06, ADR-0003 item 6 | [AR], [AD]; uncovered cases [S-3] |
| Ambiguous results | FR-38, BR-20 | [AR]; gaps [S-5], [S-7], [AD D-054 (OQ-3)] |
| Interruption, terminal closure, crash, output failure | FR-37, BR-19 | [AR]; details [S-10], [S-11], [S-14], [AD D-054 (OQ-4)] |
| Outcomes, reasons, details, report, exit status | FR-29, FR-30, FR-31, BR-14, NFR-05 | [AR]; format [S-8], [S-9], [S-12], [S-13], [AD D-054 (OQ-1, OQ-6)] |
| Zero eligible repositories | FR-39, BR-21 | [AR]; refusal rule [S-1] |

**Out of scope**

| Item | Goes to |
|---|---|
| Preview, warnings, eligibility at preview, confirmation input, cancel and Ctrl+C at confirmation | #13, #14 (BR-03, BR-04, BR-05; §12 hand-off) |
| The visibility-change request, its success response, state check and eligibility rules in detail | #13 (this spec fixes the shared outcomes) |
| The delete request, its success response and state check; destination folder validation; local copy, verification, git error classification | #14 (BR-09, BR-10, ADR-0006). This spec fixes how their results become outcomes, reasons and details |
| Operation history, report files, machine-readable output, non-interactive mode | Out of MVP (NFR-11, D-019) |
| Command names | DEV, with #13/#14 |

**Verification levels.** [AD D-054 (OQ-5)] UC-06 is verified at **capability level, offline**: a fake caller stands in for the confirmed preview, and a **test operation** (test code only) stands in for the visibility change and the deletion with and without copy, including scripted copy-step and reference-check results. Real requests, real git and real terminals are re-verified in #13 and #14 (§12). No live or manual AC exists here, and no command is added.

| Requirement | Capability level here | Re-verified end-to-end in |
|---|---|---|
| FR-28..FR-31, FR-34..FR-36, FR-38 | AC-01..AC-14, AC-17..AC-20, AC-26..AC-30 | #13 (visibility), #14 (deletion, git paths, real copy paths) |
| FR-37 | AC-15, AC-16, AC-23 | #14 (interrupt during a real copy, terminal closed) |
| FR-39 | AC-21 | #13 |

## 2. Traceability

| Kind | IDs |
|---|---|
| Use case | UC-06 ([mvp.md](../product/mvp.md)), D-017, D-018 |
| Requirements | FR-28, FR-29, FR-30, FR-31, FR-34, FR-35, FR-36, FR-37, FR-38, FR-39; parts of FR-17, FR-19, FR-25, FR-26 that shape outcomes ([requirements.md](../product/requirements.md)) |
| NFRs | NFR-01, NFR-02, NFR-03, NFR-04, NFR-05, NFR-06, NFR-08, NFR-12 |
| Business rules | BR-08 (restore text), BR-10, BR-11, BR-13, BR-14, BR-15, BR-17, BR-18, BR-19, BR-20, BR-21 ([business-rules.md](../product/business-rules.md)) |
| Decisions | D-018, D-019, D-020, D-022, D-023, D-024, D-032, D-034, D-035, D-036, D-037, D-038, D-040, D-052 (signal handling), **D-054** (approval of this spec: S-1..S-17, OQ-1..OQ-6) |
| Architecture (constraints) | [ADR-0002](../architecture/adr/0002-architecture-style.md) items 3–7; [ADR-0003](../architecture/adr/0003-github-authentication.md) item 6; [ADR-0005](../architecture/adr/0005-github-api-access.md) items 3–8; [ADR-0006](../architecture/adr/0006-local-copy-system-git.md) items 5–8; [ADR-0008](../architecture/adr/0008-exit-status-codes.md) |
| QA | [Architecture review](../qa/architecture-review-mvp.md): QA-A06, QA-A17, QA-A28, QA-A29, QA-A30; [UC-06 spec review](../qa/spec-review-uc-06.md): QA-S6-01..QA-S6-23 |

## 3. Definitions

Terms of [business-rules.md](../product/business-rules.md#terms) apply (confirmed set, eligible, skipped, outcome). In addition:

- **Operation**: change visibility (with its target), delete completely, or delete with a local copy. One per batch.
- **Started** [S-17]: a repository is started when RepOps begins its **first revalidation**. That revalidation always comes before any copy pre-check or clone. A repository not started can only be `not executed` (FR-29 keeps `failed` and `unknown` for started ones [AR]).
- **Change request**: the single visibility-change or delete request for a repository.
- **Reference check**: the pre-deletion comparison of remote branch and tag references with the verified copy (BR-17).
- **Reason**: why a repository did not succeed, from the closed list in §4.11. **Detail**: optional second field that narrows the reason.
- **Batch stop**: a BR-18 failure after which no new repository starts.
- **Interrupt**: see §4.9 [S-10].

## 4. Behavior

### 4.1 Hand-off: what UC-06 receives

[AD ADR-0002 item 3], [S-1] After, and only after, the confirmation is accepted, the calling operation hands over:

- the operation, **stated explicitly with no default** (an unset value never means "delete completely"), with the target visibility or the copy choice and destination folder;
- the **confirmed set**: the eligible repositories of the confirmed preview, each with the stable identifier, owner, name, visibility, fork and archived values taken from the UC-03 selected set (§4.9 there);
- the **skipped** selected repositories, each with its BR-13 reason from the preview;
- the guard session and credential access of this run.

[S-1] An execution cannot be built or started from an empty confirmed set, a duplicate identifier, a missing identifier or an unset operation: no request is sent; it is handled as an internal error after confirmation [AR BR-19]: every handed-over eligible repository is `not executed` "internal error" in the report, exit `1`.

[AR BR-17] Nothing is added, replaced or re-resolved afterwards. Every selected repository ends with exactly one outcome [AR BR-14], including those skipped at preview.

[AR FR-39, BR-21] With zero eligible repositories there is no confirmation, no execution, no request and **no report** (the preview already lists the skipped ones), and the exit status is `0`. [AR FR-14, NFR-05] A declined or wrong confirmation likewise starts nothing (`4`).

### 4.2 Pre-execution credential check

The report phase starts at confirmation [AR BR-19]. Before the first repository, RepOps refreshes the access token if less than 1 h is left [AD ADR-0003 item 6]. It never refreshes mid-batch. [S-3] The stored entry is read once at this point, **whether or not** the token is near expiry.

| Situation (first match wins) | Behavior | Exit | Label |
|---|---|---|---|
| Stored credential cannot be read (keychain locked, entry removed meanwhile) | Nothing processed; every confirmed repository `not executed` "credential could not be read" | `1` | [S-3] |
| Stored access token is not the one this run is using, as last validated by the guard or by the delete-permission upgrade (another login or renewal meanwhile) | Nothing processed; every confirmed repository `not executed` "stored credential changed" | `1` | [S-3] |
| Not near expiry | Execution starts | — | [AD ADR-0003 item 6] |
| Refresh succeeds and is saved | New pair stored before use; execution starts | — | [AD ADR-0003 item 6] |
| Refresh succeeds, save fails | Nothing processed; every confirmed repository `not executed` "credential could not be saved"; asks to log in again; new pair never kept or shown. Wins over an interrupt [S-11] | `1` | [AR BR-18, FR-36, D-034(4)] |
| Refresh **rejected** by GitHub | Nothing processed; every confirmed repository `not executed` "credential rejected" | `1` | [S-3] |
| Refresh fails otherwise (network, server, unexpected response, rate limit) | Continue with the current token; a later 401 or rate limit follows §4.8 | — | [AD ADR-0003 item 6, D-043] |

### 4.3 Processing order and the delete gate

- [AD ADR-0002 item 5] Repositories are processed one at a time, [S-2] in the display order of the confirmed set (UC-02 S-8).
- [AR BR-17] Per repository: revalidate → (deletion with copy: copy per BR-10 → reference check and revalidation again) → **one** change request.
- [AR BR-17] Only a positive revalidation allows the next action. [AR BR-10] **Only a positive copy success (clone, verification and rename) allows the pre-deletion reads and the deletion.** Any other result, including one the executor does not know, is a failed copy.
- [AR BR-17, "immediately before"] The spacing of at least 1 s between change requests [AD ADR-0005 item 6] is waited **before** the final reads start. Between a positive final revalidation and the change request there is only the interrupt check.
- [S-16] For deletion with copy, the reference check runs first and the identity revalidation runs **last**.
- [AR FR-28, BR-11] A per-repository failure affects only that repository. Completed changes are not rolled back. Only §4.8 stops the batch.
- [AR FR-35, BR-11] A change request is never re-sent. Read-only revalidations, state checks and 403 probes are not retries.
- [S-15] Before each repository starts, one progress line on standard error with its position and full name (e.g. `2 of 5: owner/name`).

### 4.4 Revalidation results (API revalidation and reference check)

Applies to every revalidation and reference check. **First match wins.** No change request or copy follows any row except the last.

| # | Result | Outcome | Label |
|---|---|---|---|
| 1 | 401, from the API or git | Batch stop "credential rejected" | [AR BR-17, BR-18] |
| 2 | Rate limit | Batch stop "rate limit reached" | [AR BR-18] |
| 3 | API 403 with `X-GitHub-SSO` | Batch stop "access restricted by GitHub" (no probe) | [AD ADR-0005 item 4a] |
| 4 | Other API 403: one `GET /user` probe | Global → batch stop with the matching reason. Repository-specific → `failed` "revalidation could not be completed", detail "remote authorization refused (HTTP 403)". Probe cannot tell → same reason, detail "remote authorization refused (HTTP 403); cause could not be determined" | [AR BR-17], [AD D-038(2), ADR-0005 item 4a] |
| 5 | git 403 (reference check): probes `GET /user`, then the repository read | Global → batch stop. Repository read differs from the snapshot → `failed` "changed since preview". Matches → `failed` "revalidation could not be completed", detail "remote authorization refused (HTTP 403)". Cannot tell → detail "…; cause could not be determined" | [AR BR-17], [AD ADR-0006 item 7c] |
| 6 | **API** redirect (301) or 404 | `failed` "changed since preview" | [AD ADR-0005 item 4] |
| 7 | **git** "repository not found" (reference check) | `failed` "revalidation could not be completed", detail "remote authorization refused (repository not found or not accessible)" | [AR BR-17], [AD ADR-0006 item 7a] |
| 8 | Check fails otherwise: network, timeout, 5xx, unreadable response, other 4xx, local, network or unclassified git failure, a result the executor does not know | `failed` "revalidation could not be completed" with a detail (§4.11) | [AR BR-17, FR-34] |
| 9 | Read succeeds, identity differs (identifier, full name, owner) | `failed` "changed since preview" | [AR BR-17]; precedence over row 10 [S-4] |
| 10 | Visibility change only: now already in the target, a fork, or archived | `skipped`, one BR-13 reason: "already <visibility>" over "fork" over "archived" | [AR BR-13] |
| 11 | Any other difference (for deletion: fork status or visibility; references differ from the copy) | `failed` "changed since preview" | [AR BR-17, FR-34] |
| 12 | Everything matches | Proceed | [AR BR-17] |

### 4.5 Copy step results (deletion with copy)

#14 performs the copy; UC-06 fixes what each result means. **First match wins.** In every row but the last, no pre-deletion read and no delete request follows, and a temporary folder that remains is reported as **incomplete** [AR BR-10], including when the batch stops.

| Copy result | Outcome | Label |
|---|---|---|
| Interrupted (git terminated by RepOps) | `failed` "local copy failed", [S-9] detail "interrupted" | [AR BR-10, BR-19] |
| git 401 | `failed` "credential rejected" (**wins over** "local copy failed"); batch stops | [AR BR-18, FR-36], [AD ADR-0006 item 7a] |
| git 403 with a global result of the probes | `failed` with the stop reason (wins over "local copy failed"); batch stops | [AR BR-18], [AD ADR-0006 item 7c] |
| git 403, probe finds the repository differs | `failed` "changed since preview" | [AD ADR-0006 item 7c] |
| git 403, repository-specific or cannot tell | `failed` "local copy failed", detail "remote authorization refused (HTTP 403)" (plus "; cause could not be determined") | [AR BR-10] |
| One of RepOps' own pre-checks fails | `failed` "local copy failed", pre-check detail (§4.11) | [AR BR-10, FR-26]; names [S-9] |
| git "repository not found" | `failed` "local copy failed", detail "remote authorization refused (repository not found or not accessible)" | [AR BR-10] |
| Local file system error (including a failed rename), network error | `failed` "local copy failed" with that detail | [AR BR-10, FR-26] |
| Verification mismatch | `failed` "local copy failed", [S-9] detail "copy verification failed" | [AR BR-10] |
| Unclassified failure, or a result the executor does not know | `failed` "local copy failed", detail "unclassified git failure" | [AR BR-10] |
| Clone finished, verification passed, rename done | Proceed to the pre-deletion reads | [AR BR-10] |

### 4.6 Change-request responses

**First match wins.** [S-5] "Success" is exactly the response the operation declares as success (#13, #14). Any response that matches no row is ambiguous.

| Response to the change request | Outcome of that repository | Batch | Label |
|---|---|---|---|
| Success | `succeeded` | Continues | [AR FR-19, FR-27] |
| 401 | `failed` "credential rejected" | Stops | [AR BR-18] |
| Rate limit (primary or secondary) | `failed` "rate limit reached" | Stops | [AR BR-18, NFR-06] |
| Redirect (never followed, not re-sent) | `failed` "changed since preview" | Continues | [AR BR-17, FR-34] |
| 403 with `X-GitHub-SSO` | `failed` "access restricted by GitHub" | Stops | [AD ADR-0005 item 4a] |
| **403 refusing a visibility change because the repository is archived** (archived after its revalidation) | `failed` "refused by GitHub" [AD D-054 (OQ-1)], GitHub's sanitized message as detail. No probe. **Not** `skipped`, **not** "remote authorization refused (HTTP 403)", **not** "insufficient permission" | Continues | [AR BR-13, FR-17], [AD ADR-0005 item 4a row 3]; QA-A29 |
| Any other 403: one `GET /user` probe → global (401, rate limit, 403, or a required permission missing) | `failed` with the stop reason | Stops | [AR BR-18], [AD ADR-0005 item 4a] |
| Same, probe shows repository-specific or cannot tell | `failed` "remote authorization refused (HTTP 403)" | Continues | [AR BR-18, FR-31], [AD D-038(1)] |
| 422 "previous visibility change is still in progress" | `failed` "refused by GitHub" [AD D-054 (OQ-1)], detail "try again later: <GitHub's sanitized message>" (amended by D-056) | Continues | [AR FR-19, BR-11] |
| 404 | `failed` "repository not found" | Continues | [S-6] |
| Other 4xx | `failed` "refused by GitHub" [AD D-054 (OQ-1)], GitHub's sanitized message | Continues | [AR FR-31 "other"] |
| Not sent, and it is **certain** that nothing left the machine | `failed` "network error" | Continues | [AR FR-31]; [S-6] |
| Timeout or network error otherwise | Ambiguous, §4.10 | per §4.10 | [AR BR-20] |
| 5xx, unreadable response, any unlisted response | Ambiguous, §4.10 | per §4.10 | [S-5] |

### 4.7 Archived exception (QA-A29)

BR-18 and FR-31 report a repository-specific 403 on a change request as "remote authorization refused (HTTP 403)". **The archived refusal is the exception and takes precedence** [AR BR-13, FR-17]. RepOps recognizes it by GitHub's archived message [AD ADR-0005 item 4a row 3]; if GitHub changes that text, the response falls through to the probe and is reported as "remote authorization refused (HTTP 403)" with GitHub's message: still per repository, still safe. [AD D-054 (OQ-2)] BR-18 and FR-31 now state this exception.

### 4.8 Batch stops

[AR BR-18, FR-36, NFR-06] "credential rejected" (including git HTTP 401), "rate limit reached", "access restricted by GitHub", "insufficient permission" (a required permission removed). Whether seen at a revalidation, a git step or a change request:

- the repository that got the response is `failed` with that reason (except when the response went to a state check, §4.10); its copy path or incomplete folder is reported;
- no new repository starts; every remaining confirmed repository is `not executed` with the same reason, plus the reset time or wait for a rate limit when GitHub provides it (§4.11);
- finished and skipped repositories keep their outcomes;
- RepOps does not wait for a reset (D-020).

Repository-specific refusals and repeated unclassified git failures never stop the batch [AR BR-11].

### 4.9 Interruption, terminal closure, crash, output failure

[AR BR-19, FR-37] On interrupt: no new repository starts; no deletion without a succeeded copy; the report is shown; remaining repositories are `not executed`; a partial copy folder is reported as incomplete. Never "cancelled" [AR NFR-05].

- [S-10] "Interrupt" is Ctrl+C, Ctrl+Break, SIGTERM, and a Windows console close, logoff or shutdown (best effort; no report guaranteed), the same set as the other commands (D-052).
- [S-10] RepOps says it is stopping (and, if a change request is in flight, that it is waiting for it). Only reads made **before** a change request is sent may be aborted. A change request already sent is **not** cancelled [AD ADR-0002 item 6], and **the 403 probe and the state check that follow it always complete** within their timeouts. Further interrupts are ignored until the report is printed.
- [S-11] Reason of the repositories not started: "interrupted". A batch-stop or §4.2 reason wins over it.
- [S-13] (Clarified by D-058.) The report's notice for an interrupt is shown only if the interrupt cut something short: a repository was not started because of it, or a started one ended `failed` "interrupted" or with the copy detail "interrupted". The stopping notice of this section, shown when the interrupt arrives, is separate and is always shown.
- Interrupt during a copy: git is terminated [AD ADR-0006 item 8]; §4.5 first row.
- [S-17] The spacing wait of a visibility change or a deletion without copy comes before the revalidation, so the repository is not started: an interrupt there gives `not executed` "interrupted".
- Interrupt while a started repository has **no change request sent** and no copy running (during a revalidation, between copy and deletion, during the spacing wait of a deletion with copy): `failed` "interrupted"; no change request is sent, and an existing copy path is reported [AD D-054 (OQ-4)].
- Interrupt during the pre-execution check: a credential write completes first [AD D-040, UC-01 S-8]; every confirmed repository `not executed`, [S-11] "interrupted".

[AR BR-19] **Terminal closed or process killed**: the safety guarantees hold, no report is promised, and a leftover temporary copy folder stays visibly incomplete.

[AR BR-19, FR-29], [AD ADR-0008 item 3] **Crash**: short error, no stack trace, partial report: finished repositories keep their outcomes, the repository in progress is `unknown` "verify on GitHub", the rest `not executed` "internal error". [AR FR-29, BR-10] The in-progress repository shows its verified copy path, or its incomplete folder, whether the crash happened during or after the copy. A crash after confirmation and before the first repository: every confirmed repository `not executed` "internal error".

[S-14] **Output failure** (standard output or error closed or broken while executing): the repository in progress finishes normally, no new one starts, the rest are `not executed` "output failed", the report is attempted, and the exit status follows the outcomes. When several causes apply to the repositories not started, a batch-stop reason wins over "output failed", which wins over "interrupted". Detection during execution relies on the [S-15] progress line being the next write; without S-15, a failure would only be noticed at the report.

### 4.10 Ambiguous results

[AR BR-20, FR-38] After an ambiguous change request, RepOps makes one read-only state check. The operation (#13, #14) says how each result is read, within these invariants [S-7]: "applied" and "not applied" require **positive evidence about the confirmed identifier**; every other result, including one the executor does not know, is "cannot be determined" and never `succeeded`.

| State check | Outcome | Label |
|---|---|---|
| Applied | `succeeded` | [AR BR-20] |
| Not applied, deletion | `failed`, [S-7] reason "change not applied", detail naming the original failure | [AR BR-20] |
| Old visibility still shown (visibility change) | `unknown` "verify on GitHub", [S-7] detail naming the original failure | [AR BR-20, D-032] |
| Cannot be determined | `unknown` "verify on GitHub", [S-7] detail naming the original failure | [AR BR-20] |
| The state check itself gets a batch-stopping response (401, rate limit, global 403) | `unknown` "verify on GitHub" with the stop cause as detail; the batch stops | [AD D-054 (OQ-3)] |

[S-7] The detail naming the original failure is "network error" (timeout or network) or "unexpected response from GitHub" (5xx, unreadable, unlisted).

### 4.11 Outcomes, reasons and details

[AR BR-14] Outcomes: `succeeded`, `skipped`, `failed`, `not executed`, `unknown`.

**Fields (QA-A30)** [AD D-038(3)], [S-8]: every entry that is not `succeeded` has a **reason** and an optional **detail**, shown as two separate, labeled fields and never concatenated into one. An entry whose reason or detail is "rate limit reached" also has a third labeled field, **retry after**: the reset time (UTC, RFC 3339) or the wait, omitted when GitHub provides neither. Tests assert each field separately.

| Outcome | Reasons | Label |
|---|---|---|
| `skipped` | "already public", "already private", "fork: visibility cannot be changed", "archived" | [AR BR-13] |
| `failed` | "changed since preview", "revalidation could not be completed", "local copy failed", "remote authorization refused (HTTP 403)", the four batch-stop reasons, "network error", "repository not found", "refused by GitHub" [AD D-054 (OQ-1)], [S-7] "change not applied", "interrupted" [AD D-054 (OQ-4)] | [AR FR-31] except as marked |
| `not executed` | The four batch-stop reasons, "internal error", "credential could not be saved", [S-3] "credential could not be read", "stored credential changed", [S-11] "interrupted", [S-14] "output failed" | [AR FR-31, BR-18, BR-19] except as marked |
| `unknown` | "verify on GitHub" | [AR BR-20] |

**One detail format** [S-8]. A detail is exactly one of:

1. a fixed phrase;
2. a fixed phrase, then `": "`, then sanitized text (from GitHub, git or the file system);
3. GitHub's sanitized message alone, only under the reasons "remote authorization refused (HTTP 403)", "access restricted by GitHub" and "refused by GitHub", which already name the cause.

Any phrase listed in BR-10, BR-17 or ADR-0006 may therefore be followed by `": <text>"`, as ADR-0006 item 7c already writes it. Tests match the phrase exactly and check the appended text separately.

| Fixed phrase | Used under | Label |
|---|---|---|
| "remote authorization refused (HTTP 403)" | "local copy failed", "revalidation could not be completed" | [AR BR-10, BR-17] |
| "remote authorization refused (repository not found or not accessible)" | same | [AR BR-10, BR-17] |
| "remote authorization refused (HTTP 403); cause could not be determined" | same | [AR BR-10, BR-17] |
| "local file system error" | same | [AR BR-10, BR-17] |
| "network error" (includes timeouts [S-8]) | same; "change not applied", "verify on GitHub" [S-7] | [AR BR-10, BR-17] |
| "unclassified git failure" | "local copy failed", "revalidation could not be completed" | [AR BR-10, BR-17] |
| "unexpected response from GitHub" | "revalidation could not be completed" (5xx, unreadable, other 4xx), "change not applied", "verify on GitHub" | [S-8] |
| "try again later" | "refused by GitHub", for the "previous visibility change is still in progress" refusal, followed by GitHub's message | [AR FR-19] (added by D-056) |
| "cause could not be determined" | "remote authorization refused (HTTP 403)" on a change request, followed by GitHub's message | [AR BR-18] |
| "a required permission was removed" | "insufficient permission" | [AR BR-18] |
| "single sign-on authorization required" | "access restricted by GitHub" | [AD ADR-0005 item 4a] |
| "interrupted", "copy verification failed" | "local copy failed" | [S-9] |
| "internal error" | "verify on GitHub", after a crash | [S-7] |
| The four batch-stop reason texts | "verify on GitHub", when the state check is what hit the stop | [AD D-054 (OQ-3)] |

**Details of RepOps' own pre-checks (QA-A30)** [S-9], all under "local copy failed", never merged with a remote refusal [AR BR-10]. #14 produces them:

| Pre-check (ADR-0006 item 6) | Detail |
|---|---|
| Temporary copy path over the Windows limit | "local file system error: path too long" |
| Repository name not valid as a folder name | "local file system error: invalid folder name" |
| Target folder exists and is not empty | "local file system error: target folder is not empty" |
| Temporary folder already exists | "local file system error: incomplete copy folder already exists" |
| Resolved path not a direct child of the destination | "local file system error: path outside the destination folder" |

### 4.12 Report

[AR FR-29, BR-19] Shown for every failure RepOps can handle after confirmation, even when no repository was processed; one entry per selected repository. Before confirmation there is no report.

[S-12] Layout, in this order:

1. [S-13] After a batch stop, interrupt or output failure, one notice saying what stopped the batch, with the retry-after value when known. (Clarified by D-058.) An interrupt or output failure that cut nothing short, for example one that arrived while the last repository finished with its real outcome, gets no notice; the exit status does not depend on this (§5).
2. Entries grouped by outcome, in the order succeeded, skipped, failed, unknown, then not executed under a heading that says these were **not started** [AR FR-29: visibly separate from execution failures]. Empty groups are omitted; within a group, processing order. An entry shows the full name `owner/name` (never truncated; identifier not shown), reason, detail, retry after, and when applicable **local copy** (path of a verified copy) or **incomplete copy folder** (path).
3. [S-13] The next step (§6), once for each distinct cause present.
4. [AR FR-29, BR-08] When at least one verified copy exists: how to restore a working copy and how to re-publish it, once. The commands use the path of one verified copy (the first that can be quoted safely) and say that any copy path listed above can be used in its place. [S-12] The path is quoted so that the shell receives it unchanged, spaces and special characters included; when that cannot be guaranteed, a placeholder is shown instead. (Amended by D-056.) The commands are `git clone <copy path> <new folder>` to restore, and `git --git-dir=<copy path> push <new remote> --all` then `git --git-dir=<copy path> push <new remote> --tags` to re-publish, so that they also work when `safe.bareRepository` is `explicit` (amended by D-064).
5. [AR FR-30] Totals: all five outcomes, including zeros, with `failed` and `unknown` (execution failures) shown apart from `not executed`. `not executed` is never counted as `failed`.

[S-14] The report goes to standard output (short errors to standard error, as `repops list`); RepOps writes it to no file.

## 5. Exit Status

[AR NFR-05], [AD ADR-0008]. Every scenario maps to exactly one row.

| Scenario | Code | Label |
|---|---|---|
| Zero eligible (FR-39) | `0` | [AR BR-21] |
| Normal end (including batch stop and output failure): every outcome `succeeded` or `skipped` | `0` | [AR NFR-05] |
| Normal end: at least one `succeeded` and at least one `failed`, `not executed` or `unknown` | `3` | [AR NFR-05] |
| Normal end: no `succeeded` and at least one `failed`, `not executed` or `unknown`, including every §4.2 failure | `1` | [AR NFR-05] |
| Interrupt that left something undone (`failed`, `not executed` or `unknown` present) | `3` if at least one `succeeded`, else `1` | [AR NFR-05] |
| Interrupt that left nothing undone (every outcome `succeeded` or `skipped`) | `0` | [AD D-054 (OQ-6)] |
| **Crash** after confirmation, whatever the outcomes, even all `succeeded` or `skipped`: never `0`. This row wins over the interrupt rows when both happen | `3` if at least one `succeeded`, else `1` | [AR NFR-05], [AD D-024, ADR-0008 item 3] |
| Cancelled (`4`) | Never once confirmation is accepted (declined confirmation: #13/#14) | [AR NFR-05] |
| Usage error (`2`) | Not applicable | — |

## 6. Messages

**Shown**: the report (§4.12); [S-15] progress lines; [S-10] the stopping notice on interrupt; the short internal-error message on a crash.

**Never shown, logged or written to a file RepOps creates** [AR NFR-01, NFR-02, BR-15]: tokens (including their encoded form sent to git), authorization headers, the keychain value, panic values, stack traces. [AR NFR-02] The run's credential values, raw and encoded, are **redacted** from any relayed GitHub message, git output or path before display.

**Sanitization** [AR NFR-08], [AD ADR-0002 item 7]: every name, GitHub message, git output and file path is sanitized (UC-02 §3 set, visible escapes); each repository occupies exactly one entry.

**Message intents** [S-13] (not final copy), English [AR NFR-12], each with what to do when known [AR NFR-04]:

| Cause | Next step |
|---|---|
| credential rejected / could not be saved / could not be read / changed | log in again |
| insufficient permission | log in again and grant the permission |
| rate limit reached | run again after the retry-after time, when known |
| access restricted by GitHub | check the account and app authorization on GitHub |
| changed since preview | run again to get a fresh list and preview |
| revalidation could not be completed | check the detail, then run again |
| local copy failed | fix the cause in the detail; remove an incomplete folder yourself (RepOps never reuses or deletes it), checking its content before removing it (amended by D-064); run again |
| remote authorization refused (HTTP 403), refused by GitHub | read GitHub's message and check the repository on GitHub |
| network error | check the connection, then run again |
| repository not found | check the repository on GitHub |
| change not applied | check on GitHub before running again: the change may still be applied later; for a deletion, keep the local copy until you have verified the deletion on GitHub (amended by D-064) |
| interrupted, internal error, output failed | check the entries, then run again for what is left |
| unknown entries | verify on GitHub before running again |

## 7. Acceptance Criteria

All offline ACs use fakes for the ports, the test operation and fake caller of §1, a controlled clock, and sentinel secrets. "Batch of N" means N confirmed repositories. The fakes record every request and step in order. All ACs are mandatory: the owner approved S-1..S-17 and decided OQ-1..OQ-6 (D-054); the inline marks are kept for traceability. AC-01..AC-25 keep their revision-1 numbers; AC-26..AC-30 were added in revision 2.

**Confirmed set and revalidation**

- **AC-01** (FR-34, BR-14, BR-17, NFR-05; offline) Given a batch of 3 plus 1 repository skipped at preview, all calls succeeding, when execution runs, then there is one revalidation before each change request, exactly one change request per confirmed repository and none for any other; the report has 4 entries (3 `succeeded`, 1 `skipped` with its preview reason); exit `0`. [S-2] Requests follow display order. [S-15] A progress line precedes each repository, on standard error.
- **AC-02** (FR-28, BR-11; offline) Given a batch of 3 whose second change request is refused, then the other two are processed and `succeeded`, exit `3`; with all three refused, exit `1`.
- **AC-03** (FR-34, BR-17; offline) Given, separately, repository 2 of 3 renamed (301), recreated with a new identifier, transferred, with changed visibility (deletion), with changed fork status (deletion), gone (API 404), and answering the change request with a redirect, then it is `failed` "changed since preview", the redirect target is never requested, no change request is sent for it (in the last case exactly one, not re-sent), and repositories 1 and 3 are processed. For deletion with copy, a reference added after the copy gives the same outcome, with the copy path reported and no delete request.
- **AC-04** (BR-13, NFR-05; offline) Given a visibility change where revalidation finds, separately, the target visibility already set, the repository a fork, archived, a fork that is also archived, and already in the target and archived, then it is `skipped` with exactly one reason by BR-13 precedence and no change request; with no other failure, exit `0`. [S-4] A renamed and archived repository is `failed` "changed since preview".
- **AC-05** (FR-34, BR-17; offline) Given, separately, an API revalidation that fails with a network error, timeout, 500, unreadable body, other 4xx and a result value the executor does not know, then no change request and no copy happen for it, the entry is `failed` "revalidation could not be completed" with the §4.11 detail phrase ([S-8] "network error" or "unexpected response from GitHub"), and the next repository is processed.
- **AC-06** (FR-25, FR-26, FR-31, FR-35, FR-36, BR-10; offline, test operation) Given a deletion with copy over 9 repositories whose copies give, in turn, a repository-specific 403, a 403 whose first probe times out, "not found", a local permission error, a network error, a verification mismatch, an unclassified failure, an unknown result value and success, then the first 8 are `failed` "local copy failed", each with exactly its §4.5 detail ([S-9] "copy verification failed" for the mismatch), none of them has a reference check or delete request, the 403 cases record only their read-only probes (two, and one), and the 9th is deleted. Given unclassified failures on repositories 1–3 of 5, then 4 and 5 are processed and deleted. [S-9] Each of the five pre-checks yields exactly its detail string.
- **AC-27** (FR-31, FR-35, BR-17, BR-18, D-038(2); offline) Given an API 403 on the revalidation of repository 2 of 3, when the probe returns 200 with the required scopes, then 2 is `failed` "revalidation could not be completed", detail "remote authorization refused (HTTP 403)", and 3 is processed; with a probe timeout, the detail adds "cause could not be determined". Exactly one probe is recorded and no change request or copy for 2. When the probe returns, separately, 401, a rate limit, 403, and 200 without a required scope, and when the 403 carries `X-GitHub-SSO` (no probe), then 2 is `failed` with the stop reason ("a required permission was removed" as detail for the missing scope) and 3 is `not executed` with it.
- **AC-28** (FR-31, FR-34, FR-35, BR-17; offline, test operation) Given a verified copy of repository 1 of 2 and a reference check that gives, separately, a network error, a repository-specific 403, an ambiguous 403, git "not found", a local file system error, an unclassified failure and an unknown result value, then 1 is `failed` "revalidation could not be completed" with exactly its detail phrase, the copy path is reported, no delete request is recorded for it, and 2 is processed. A git 403 whose repository read differs from the snapshot gives "changed since preview". Probes recorded are only the read-only ones of §4.4 row 5.

**Order and copy gate**

- **AC-26** (BR-10, BR-17, ADR-0005 item 6; offline, test operation) Given a deletion with copy of 2 repositories, then the recorded order for each is: revalidation, copy (clone, verification, rename), reference check, revalidation, delete, with nothing between the last revalidation and the delete. [S-16] The reference check precedes the final revalidation. With the controlled clock, the second delete is at least 1 s after the first and the wait ends before the second repository's final reads; for a visibility change it ends before the revalidation. Given a first revalidation that fails, no copy step is recorded. Given a verified copy and a passing reference check, when the **final** revalidation gives, separately, a new identifier, a redirect, a 404, changed visibility, changed fork status, a network error and an unknown value, then no delete request is recorded, the copy path is reported, and the outcome is the §4.4 one: `failed` "changed since preview" for the first five, `failed` "revalidation could not be completed" for the last two.
- **AC-29** (BR-10, BR-18, FR-36; offline, test operation) Given a deletion with copy of 3 and, during the copy of repository 2, separately: git 401, a 403 with a global probe result, and a 403 whose repository read differs, with a temporary folder left behind, then 2 is `failed` with "credential rejected", the global stop reason, or "changed since preview" (never "local copy failed"), its incomplete folder is reported and no delete request exists for it; 3 is `not executed` with the stop reason in the first two cases and processed in the third.

**Change requests**

- **AC-07** (FR-35, BR-11; offline) Given each non-success response of §4.6 in turn, then exactly one change request is recorded per repository, plus at most the read-only probe or state check stated there.
- **AC-08** (FR-31, BR-18, D-038(1)(2); offline) Given a non-archived 403 on the change request of repository 3 of 5, when the probe returns 200 with the required scopes, then 3 is `failed` "remote authorization refused (HTTP 403)" with GitHub's sanitized message as detail and 4–5 are processed; with a probe timeout, the detail adds "cause could not be determined"; it never says "insufficient permission". When the probe returns, separately, 401, a rate limit, 403, and 200 without `repo` (visibility) or `delete_repo` (deletion), and when the 403 carries `X-GitHub-SSO` (no probe), then 3 is `failed` with the matching stop reason and 4–5 are `not executed` with it; for the missing scope the detail is "a required permission was removed".
- **AC-09** (BR-13, FR-17, QA-A29; offline) Given a visibility change where repository 2 of 3 passes revalidation and its change request gets 403 "Repository was archived so is read-only.", then 2 is `failed` "refused by GitHub" with that message as detail, no probe is sent, it is neither `skipped` nor "remote authorization refused (HTTP 403)" nor "insufficient permission", it is not unarchived, and 1 and 3 are processed. With a different 403 text and a successful probe, it is `failed` "remote authorization refused (HTTP 403)" with that text.
- **AC-10** (FR-19, FR-31, BR-20; offline) Given the 422 "still in progress" response, then `failed` "refused by GitHub" with detail "try again later: <GitHub's sanitized message>". (Amended by D-056.) [S-6] A 404 on the change request gives "repository not found"; a request that certainly never left gives "network error" with no state check, while a network error after which transmission is not certain gets a state check.

**Credential and batch stops**

- **AC-11** (FR-36, BR-18, NFR-06; offline) Given a batch of 5 plus 1 skipped, and on repository 3, separately: 401 on the change request, git 401 on the reference check, a rate limit with a reset time on the revalidation, a global 403, a removed permission; then 1–2 keep `succeeded`, 3 is `failed` with the reason, 4–5 are `not executed` with the same reason ([S-8] and the retry-after field for the rate limit), the skipped one stays `skipped`, no request for 4–5 is sent, exit `3`.
- **AC-12** (FR-36, BR-18, ADR-0003 item 6; offline) Given an access token near expiry, then one refresh happens before the first revalidation and the new pair is stored before use; with a refresh network failure, execution continues with the old token; with a save failure, no repository request is sent, all confirmed are `not executed` "credential could not be saved" (also when an interrupt arrives during the save [S-11]), the user is asked to log in again, no sentinel appears, exit `1`. [S-3] A rejected refresh, an unreadable entry and, with a token not near expiry, a stored token different from the session's each give their §4.2 row, no repository request, exit `1`. [S-3] Given a stored token replaced by the delete-permission upgrade of this run and validated by it, execution starts.

**Ambiguous results**

- **AC-13** (FR-38, BR-20; offline) Given a timeout after the change request, then exactly one state check runs and: applied → `succeeded`; not applied (deletion) → `failed`; old visibility (visibility change) → `unknown` "verify on GitHub"; check fails → `unknown` "verify on GitHub". [S-5] A 500, an unreadable response and a status the operation does not declare as success (and no row lists) behave like the timeout. [S-7] A state-check value the executor does not know gives `unknown`, never `succeeded`; reasons and details are as §4.10.
- **AC-14** (BR-18, BR-20, D-054; offline) Given a timeout on repository 2 of 3 and a state check answered, separately, with a rate limit and with 401, then 2 is `unknown` "verify on GitHub" with the stop cause as detail and 3 is `not executed` with the stop reason.

**Interruption, crash, output**

- **AC-15** (FR-37, BR-19, NFR-05; offline) Given a batch of 3, when interrupted, separately: after repository 1 succeeded and before 2 starts; during the copy of 2; while the change request of 2 is pending; during the state check of 2; and during the 403 probe that follows the refused change of 2; then 3 is `not executed` and the report is shown with exit `3`. In the copy case 2 is not deleted, is `failed` "local copy failed" and its incomplete folder is reported. In the last three cases the pending request completes, is not re-sent, [S-10] the probe and state check complete, and 2 gets its real outcome. With no success, exit `1`. Given an interrupt during the pre-execution check, all are `not executed`, exit `1`. [S-10] A second interrupt changes nothing. [S-11] The reason of the repositories not started is "interrupted"; when a rate limit and an interrupt both occur on 2, 3 says "rate limit reached".
- **AC-16** (BR-19, D-054; offline) Given an interrupt during the revalidation of repository 2, and separately between its copy and its deletion, then no change request is sent for it, it is `failed` "interrupted", and the copy path is reported when a copy exists.
- **AC-17** (FR-29, BR-10, BR-19, NFR-05, ADR-0008; offline) Given a forced panic during repository 2 of 4, then 1 keeps its outcome, 2 is `unknown` "verify on GitHub", 3–4 are `not executed` "internal error", exit `3` if 1 `succeeded`, else `1`. With the panic during 2's copy, its incomplete folder is reported; after its copy, its copy path. Given a panic after confirmation and before the first repository, all are `not executed` "internal error", exit `1`. No stack trace or panic value appears.
- **AC-30** [S-14] (BR-19, NFR-05; offline) Given an output stream that starts failing during repository 2 of 3, then 2 finishes with its real outcome, [S-15] the first failing write detected is the progress line before 3, no request for 3 is sent, 3 is `not executed` "output failed" in the report handed to the (failing) writer, and the exit status follows §5.

**Report and exit status**

- **AC-18** (FR-29, FR-30, BR-14; offline) Given a run producing all five outcomes, then there is exactly one entry per selected repository, every non-succeeded entry has a reason, `not executed` entries are visibly separate from `failed` and `unknown`, and the totals equal the entries, with `not executed` not counted as `failed`. [S-12] Order, grouping, zero totals and `owner/name` are as §4.12. [S-13] After a rate-limit stop the notice and the entries show the retry-after value, and each cause present has its next step once.
- **AC-19** (FR-29, BR-08; offline, test operation) Given a deletion where one copy succeeds and the delete fails, one succeeds fully and one copy fails leaving a folder, then both verified copy paths are shown, the incomplete folder is labeled incomplete and never as a copy, and the restore and re-publish instructions appear once. With no verified copy, they do not appear. [S-12] With a destination containing a space, the paths in the commands are quoted.
- **AC-20** (NFR-05, D-024; offline) Given normal ends with outcome sets, separately: all `succeeded`; all `skipped`; `succeeded` plus `skipped`; `succeeded` plus `unknown`; `skipped` plus `failed`; only `unknown`; only `not executed`; then the exit is `0`, `0`, `0`, `3`, `1`, `1`, `1`. Given a crash after the last repository with all `succeeded`, then `3`; with all `skipped`, `1`. Given an interrupt after the last repository with all `succeeded` or `skipped`, then `0` (D-054).
- **AC-21** [S-1] (FR-39, BR-21; offline) Given, separately, an empty confirmed set, a duplicate identifier, a missing identifier and an unset operation, when an execution is built, then it is refused, no request or copy step is recorded, nothing can be started from it, any eligible repository handed over is `not executed` "internal error", and the exit is `1`. Given a selection with zero eligible repositories, the fake caller asks for no confirmation and shows no report, exit `0`.

**Cross-cutting**

- **AC-22** (NFR-01, NFR-02, NFR-08, BR-15; offline) Given names, GitHub messages, git output and paths containing ANSI escapes, CR/LF, U+202E and the run's sentinel credentials (raw and in the git header form), then nothing raw appears, no sentinel appears in any output or file (relayed occurrences are redacted), and each repository is one entry.
- **AC-23** (FR-37, BR-10, BR-19, ADR-0008; offline, child process) Given a test-helper child (as UC-03 AC-14) running the test operation through the production signal and crash wiring and recording its requests, when it gets, separately, a forced panic and a real interrupt (Ctrl+Break on Windows when the run has a console, otherwise recorded as not verified), then the report reaches standard output and the exit code matches §5. When the child is killed during a copy, no delete request was recorded and no verified copy folder exists.
- **AC-24** (BR-17, FR-35, NFR-12, NFR-04, ADR-0002; review) Given the code and message catalogue, then the confirmed set is immutable and can only be built from a preview plus an accepted confirmation; execution is serial; no change request has a retry path or follows redirects; unknown results are treated as errors; every cause in the §6 table has its next step; messages are English; no user-facing command or option was added for UC-06.
- **AC-25** (NFR-03; CI) The offline ACs pass on Windows, macOS and Linux runners. *Until CI exists, Windows only (D-025).*

## 8. Edge Cases

- A repository changed in the milliseconds between revalidation and the write: the residual window accepted in BR-17.
- A batch longer than the remaining token lifetime: the 401 stops it; no mid-batch refresh [AD ADR-0003 item 6].
- A successful change that uses the last rate-limit point stays `succeeded`; the stop happens at the next refused request [AD ADR-0005 item 4].
- A copy exists and the deletion is `failed`, `unknown` or `not executed`: the path is still reported [AR FR-29].
- An account-level cause missed by an ambiguous 403 probe is caught at the next repository [AD ADR-0005 item 4a row 5].

## 9. Security Notes

- [AR BR-17] Identity by stable identifier, fail-closed, no redirect on writes, no substitution: the safeguards for irreversible operations.
- [AR BR-10] Nothing ambiguous or unclassified ever leads to a deletion or to `succeeded`.
- [AR NFR-01, NFR-08] GitHub messages and git output are untrusted data: displayed sanitized and redacted, never interpreted as instructions. Only GitHub's archived message and the documented classification signals affect classification.

## 10. Known Limitations

- GitHub cannot address writes by identifier (TQ-1, D-022).
- No report after abrupt termination, and no history: the user must check GitHub [AD D-035]. [S-15] The progress lines are then the only trace of how far the batch got.
- A deletion reported "change not applied" after a timeout may still be applied later by GitHub.
- [S-14] A failure of standard output alone is found only when the report is written, because nothing is written there during execution; it does not stop the batch. (Added by D-056.)
- [S-16] A push that lands between the reference check and the delete is not in the copy.
- The crash handler covers the main goroutine; a panic on another goroutine (for example inside a library) ends the process without a report.
- Recognizing the archived refusal and "still in progress" depends on GitHub's message text.
- UC-06 alone is not usable by the user; real behavior is only observed with #13/#14.
- Validated on Windows only until CI exists (D-025).

## 11. Suggestions for Approval

**All Suggestions S-1..S-17 were approved by the owner (D-054, 2026-12-08); their ACs are mandatory.** QA opinions are from the [UC-06 spec review](../qa/spec-review-uc-06.md) of revision 1 and its re-check of revision 2 (section 9).

| ID | Suggestion | ACs | QA opinion |
|---|---|---|---|
| S-1 | Hand-off contract of §4.1; operation explicit with no default; refuse an empty confirmed set, a duplicate or missing identifier | AC-21 | Support with change (explicit operation, refusals). Applied |
| S-2 | Process in display order | AC-01 clause | Support |
| S-3 | Pre-execution check: stored entry always read; unreadable entry, changed credential or rejected refresh → nothing processed, all `not executed`, exit `1` | AC-12 clause | Support with change. Applied, comparing the stored **token** instead of the login (a failed re-key leaves a stale login on a valid credential, UC-01 AC-55). QA accepted the difference; wording fixed per QA-S6-21 |
| S-4 | At revalidation, an identity difference wins over a BR-13 skip | AC-04 clause | Support |
| S-5 | Success is only what the operation declares; 5xx, unreadable or unlisted responses to a change request are ambiguous (BR-20) | AC-13 clause | Support (scope widened for QA-S6-04) |
| S-6 | "repository not found" = 404 on the change request; "network error" only when non-transmission is certain | AC-10 clause | Support with change. Applied |
| S-7 | State-check invariant (positive evidence only); "change not applied" reason; details naming the original failure; crash detail "internal error" | AC-13 clause | Support with change. Applied |
| S-8 | Reason, detail and retry-after as separate labeled fields; the one detail format; "unexpected response from GitHub"; timeout = "network error" (separate reason and detail are already required by D-038(3)) | AC-05, AC-06, AC-08, AC-11 clauses | Support with change (reset-time field). Applied |
| S-9 | Names of the five pre-check details; "interrupted" and "copy verification failed" details | AC-06 clause | Support, including "copy verification failed" |
| S-10 | Interrupt events and stopping notice; abort only reads made before a change request; the sent change, its probe and state check complete; further interrupts ignored | AC-15 clause | Support with change. Applied; the exit-class question moved to OQ-6 |
| S-11 | Reason "interrupted" for repositories not started; batch-stop and pre-execution reasons win over it | AC-12, AC-15 clauses | Support |
| S-12 | Report layout; restore text before totals, with quoted paths; totals with zeros | AC-18, AC-19 clauses | Support |
| S-13 | Stop notice; next step per cause; retry-after in UTC RFC 3339. The notice for an interrupt is shown only if it cut something short (D-058) | AC-18 clause | Support |
| S-14 | Report on standard output, never written to a file; on output failure start no new repository, attempt the report, classify by outcomes | AC-30; AC-23, AC-24 | Support with change (output failure). Applied; precedence added per QA-S6-22 |
| S-15 | One progress line on standard error before each repository | AC-01 clause | Support, and QA would make it mandatory. The PO had it as optional and now agrees |
| S-16 | Deletion with copy: reference check first, identity revalidation last | AC-26 clause | Support; the push window is in §10 |
| S-17 | "Started" = first revalidation begins; it precedes copy pre-checks and clone | Setup of AC-05, AC-16 | Support |

## 12. Open Points

**Open questions for the owner**

None. [AD D-054] The owner approved S-1..S-17 (§11) and decided OQ-1..OQ-6.

**Owner decisions recorded (D-054)** (option (a) in every case; QA agreed with each)

- OQ-1 → [AD D-054] The reason for a GitHub refusal (FR-31 "other": the archived race, "still in progress", other 4xx) is "refused by GitHub", with GitHub's sanitized message as detail.
- OQ-2 → [AD D-054] The product documents record the exceptions: the archived refusal (BR-18, FR-31), the `: <sanitized text>` suffix (BR-10, BR-17), the OQ-3 outcome (BR-18, BR-20), "interrupted" (FR-31) and the OQ-6 outcome (NFR-05, ADR-0008).
- OQ-3 → [AD D-054] A state check that gets a batch-stopping response leaves the repository `unknown` "verify on GitHub", with the stop cause as detail, and the batch stops.
- OQ-4 → [AD D-054] A started repository with no change request sent and no copy running when interrupted is `failed` "interrupted".
- OQ-5 → [AD D-054] #12 is verified offline with the test operation and closes at capability level; #13 and #14 get explicit re-verification criteria, including terminal closure, real git failure details and an interrupt during a real copy.
- OQ-6 → [AD D-054] An interrupt that left nothing undone (during or after the last repository; every outcome `succeeded` or `skipped`) exits `0`.

**Technical points for DEV** (not decided here)

- P-1: shape of the operation contract (revalidation, optional copy step and reference check, change request and its success response, state check) without speculative abstraction (D-010).
- P-2: crash handler and signal wiring so the partial report survives a panic, and how AC-23 drives it.
- P-3: comparing listing values (GraphQL) with revalidation values (REST), e.g. visibility casing and push-independent fields.
- P-4: how the pre-execution check reads the stored entry, compares the token and replaces the session token.
- P-5: align ADR-0005 item 4 (the "any other 4xx" row gives GitHub's message alone as detail) with the §4.11 format (S-8). ADR-0008 item 1 was aligned with the OQ-6 outcome (D-054).
- P-6: how it is known for certain that a change request never left the machine (S-6), and how paths are quoted in the restore commands on each shell (S-12).
- P-7: on Unix, a broken pipe on standard output or error ends a Go process by default (SIGPIPE) before the S-14 behavior can run.

**Handed to other specs**

- #13 and #14 (from UC-03 §12, still open there, not decided here):
  - the confirmation prompt discards input received before it is displayed (QA-S3-16, D-051), with the manual paste test;
  - preview built from the selected set, with full, unclipped names;
  - re-verify FR-13 and FR-14 end-to-end; cancel during their selection step exits `4`;
  - decide Ctrl+C at the preview and confirmation prompt consistently with D-050 (QA expects `4`);
  - state whether "back to selection" exists.
- #13 and #14: re-verify FR-03 and FR-33 (D-040); supply the §4.1 hand-off; declare their success response and state check within §4.10; add real-terminal interrupt checks.
- #13 and #14: a long stay in the selection view may leave the access token expired at the pre-preview permission check, which runs before the §4.2 refresh. Decide what happens there (UC-03 §8 only mentions the pre-execution refresh).
- #14: git classification and 403 probes (ADR-0006 item 7), the pre-check and verification detail strings, the git version check before confirmation, terminal closed during a real copy, an interrupt during the delete-permission upgrade (UC-01 §4.6), live AC-32b, and the D-036 safeguards.
