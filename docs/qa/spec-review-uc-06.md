# QA Spec Review: UC-06 Bulk Execution Safety and Result Report

- **Spec:** [uc-06-execution-safety-and-report.md](../specs/uc-06-execution-safety-and-report.md), Draft, 2026-12-08
- **Issue:** [#12](https://github.com/LorenaMuralha23/repops/issues/12)
- **Review date:** 2026-12-08
- **Type:** document review only. No code exists for UC-06; nothing was executed and no behavior is validated.
- **Compared with:** Issue #12 and its D-038 comment, requirements.md, business-rules.md, mvp.md, decisions.md, specs README, ADR-0002, 0003, 0005, 0006, 0008, [architecture review](architecture-review-mvp.md) rounds 4 and 5, and the related parts of the UC-01, UC-02 and UC-03 specs (searched, not re-read in full).

## 1. Verdict

**Changes required. Return to the PO before owner approval.**

The structure is sound: the confirmed set is bound by stable identifier, revalidation is fail-closed, nothing is re-sent, and the outcome list matches BR-14. No path was found where the spec, as intended, acts on a repository outside the confirmed set. Seven items leave a safety rule unstated or give one scenario two results. All are text fixes; none needs a new design.

## 2. Blocking findings

| ID | Where | Finding | Required change |
|---|---|---|---|
| QA-S6-01 | §4.4, §4.5, §4.9 | **A 403 on a revalidation gets the wrong reason.** §4.4 sends it to "§4.5 classification". §4.5 is the change-request table, whose repository-specific row gives reason "remote authorization refused (HTTP 403)". BR-17 and ADR-0005 4a row 5 require reason "revalidation could not be completed" with that text as **detail**, as §4.9 also says. Also: §4.4 has no "first match wins", so a git 401 matches both "check fails: git error" and "batch stop"; an API 404 ("changed since preview") and a git 404 on the reference check ("revalidation could not be completed", ADR-0006 7a) are not told apart. No AC covers a 403 on a revalidation | Give revalidation 403 its own rows (global: stop; repository-specific or ambiguous: "revalidation could not be completed" + detail). State precedence. Separate API 404 from git 404. Add an AC |
| QA-S6-02 | §4.3, §4.6, §4.7 | **The copy step has no result table, and the delete gate is not stated.** §4.3 says only a positive **revalidation** allows the next action; it does not say that only a positive **copy success** (clone, verification and rename, BR-10) allows the pre-delete check and the delete, or that an unknown copy result counts as failure (only §9 and review AC-24 hint at it). Undefined or implicit: verification mismatch; git 401 during the clone (BR-10 says "local copy failed", BR-18 says "credential rejected"; §4.6 implies the latter without saying it wins); a 403 probe during the copy that gives a global stop or "changed since preview" (ADR-0006 7c); whether the incomplete folder is reported when a stop hits mid-copy | Add a copy-step table (success, per-repository failure, batch stop, changed since preview, interrupted, unknown value) with outcome, reason, folder reported, and precedence over "local copy failed". State the gate as an [AR BR-10] rule |
| QA-S6-03 | §7 | **The most dangerous Verification cases have no AC.** (a) No AC asserts the order revalidate, copy, verify, revalidate, delete, or that the first revalidation failing starts no copy. (b) FR-34 requires git failures on the pre-deletion check: network or git error, repository 403, 404, ambiguous 403, unclassified; AC-05 lists only API failures and asserts only "a non-empty detail"; only "reference added" (AC-03) and "git 401" (AC-11) exist. (c) FR-31 requires each git detail under both reasons; "not found or not accessible" and "cause could not be determined" are not asserted for copies, and none for revalidation. (d) FR-35 requires 403 fixtures on the git copy and the revalidation read; AC-07 covers only change responses. (e) FR-36 requires repositories 4 and 5 to be processed after unclassified failures on 1 to 3; AC-06 does not say that any repository follows them. (f) BR-17 fork-status change for deletion is not in AC-03 | Add ACs, using the scripted test operation, for each item. Each must assert the exact recorded requests and that no delete request exists |
| QA-S6-04 | §4.5, §4.8 | **No fail-closed default for change responses and state checks.** (a) "Success" is not defined; a response matching no row (another 2xx, an unlisted status) has no outcome. (b) "Not sent" is given by example only; if it cannot be proven that nothing left the machine, the request must be treated as ambiguous, or a deletion that happened is reported "network error" with no state check. (c) §4.8 leaves "applied" to #13/#14 with no shared invariant: nothing says that only positive evidence about the confirmed repository counts as applied, or that an unknown state-check value means "cannot be determined". AC-13 does not test an unknown value | State: success is exactly what the operation declares; anything unlisted is ambiguous; "network error" only when non-transmission is certain; "applied" only on positive evidence for the confirmed identifier; any other or unknown state result is "cannot be determined", never `succeeded`. Add AC clauses |
| QA-S6-05 | §4.3, §4.7 | **The 1 s spacing can sit between revalidation and the write.** BR-17 requires revalidation "immediately before" the action and accepts only a window of milliseconds. The spec does not place the wait, and §4.7 lists it among the points where a started repository has no change request sent, which suggests it can follow revalidation. A rename plus a new repository with the same name inside that second would then be deleted | State that the spacing wait ends **before** the final revalidation starts, and that only the interrupt check lies between a positive revalidation and the change request. For deletion with copy, state which of the two pre-delete reads (identity, references) runs last (QA suggests identity last). Add an AC with the controlled clock |
| QA-S6-06 | §4.7 [S-10], §4.8 | **Interrupt rules contradict each other after a change request.** "A read-only request in flight is aborted" and "if its result is ambiguous, the §4.8 state check still runs" conflict when the interrupt arrives during the state check, which is a read-only request. The 403 probe that follows a refused change request is also read-only; if aborted, the outcome is undefined (OQ-4 does not apply, the request was sent) | Limit the abort to reads made **before** a change request is sent. The 403 probe and the state check of a sent request always complete within their timeouts. Add both cases to AC-15 |
| QA-S6-07 | §5, AC-15 | **A crash (or interrupt) with every outcome `succeeded` or `skipped` maps to two classes.** §5 gives `0` by outcomes (and lists "crash" under `1`). ADR-0008 item 3 and the NFR-05 sentence on interruption and crash give `3` if at least one `succeeded`, otherwise `1`. A crash after the last repository (for example while printing the report) is such a scenario. The Issue requires exactly one class per scenario | Add one explicit row for each. QA suggests: interrupt with nothing left undone: `0` (as [S-10], to be approved knowing it narrows the NFR-05 sentence); crash: never `0`, as ADR-0008. Add both to AC-20 |

## 3. Non-blocking findings

| ID | Finding | Suggested change |
|---|---|---|
| QA-S6-08 | The rate-limit reset time has no field. §4.9 limits a detail to three forms, none of which holds a time; §4.6 and AC-11 expect it on the entries; the stop notice is only [S-13] | Name where it appears on each entry (a third labeled field, or a defined detail form) and the format |
| QA-S6-09 | Detail format gaps: ADR-0005 item 4 still gives GitHub's message alone under "revalidation could not be completed", which §4.9 forbids; OQ-2(a) amends BR-10, BR-18 and FR-31 only, though BR-17 lists the same phrases; no phrase is defined for a timeout; the "old visibility" `unknown` row has no stated detail | Widen OQ-2(a) to BR-17 and ask DEV to align ADR-0005; map timeout to "network error"; state the detail of the old-visibility row |
| QA-S6-10 | §4.7 says "In every option no change request is sent", but OQ-4(c) sends one | Restrict the sentence to (a) and (b) |
| QA-S6-11 | §3 "Started" is a new rule with no label, and it decides `failed` versus `not executed`. It mentions "a copy pre-check" as a possible first step, while §4.3 puts revalidation first: a renamed repository with an invalid folder name would get one of two reasons | Label it and fix the order of pre-checks relative to revalidation |
| QA-S6-12 | Crash during or after a copy: the spec does not say that the copy path or incomplete folder is reported (FR-29, BR-10). The recover in `main` also does not cover panics on other goroutines | State both folder cases, add an AC-17 clause, and list the goroutine limitation in §10 |
| QA-S6-13 | Stated behaviors with no AC: interrupt during the pre-execution check; batch stop together with interrupt ([S-11] precedence); BR-13 "fork" and precedence at revalidation; detail "a required permission was removed" (FR-36 fixture). Save failure plus interrupt has no stated reason. FR-37 "terminal closed" has no capability-level check, only the hand-off to #14 | Add the clauses; "credential could not be saved" should win over "interrupted". Optionally kill the AC-23 child mid-copy and assert no delete request was recorded |
| QA-S6-14 | AC-21 tests only the fake caller: every assertion is true or false by the test's own code | Make UC-06 own a testable rule (for example, an execution cannot be built or started with zero eligible repositories) and assert that |
| QA-S6-15 | §4.2: unclear whether the stored entry is read when the token is not near expiry (the "unreadable entry" row depends on it), and nothing says that the account cannot change if the entry was replaced by another login meanwhile | State when the entry is read; stop with nothing processed if the stored login differs from the session login |
| QA-S6-16 | A timed-out deletion that the state check shows as "not applied" may still be applied later by GitHub. BR-20 requires `failed`, but the user is not warned. §6 also has no next step for several FR-31 reasons (changed since preview, revalidation, local copy failed, HTTP 403, network error, change not applied), which NFR-04 asks to review | Add the limitation to §10 with a "check before running again" hint; complete the §6 table and name it in AC-24 |
| QA-S6-17 | AC-22 requires that sentinel secrets inside GitHub messages, git output and paths never appear. §6 only describes control-character sanitization; no redaction rule exists. The BR-08 restore command is not usable if the copy path has spaces and is not quoted | State that the run's credential values (raw and encoded) are redacted from relayed text; quote paths in the restore commands |
| QA-S6-18 | Output failure mid-batch (closed or broken standard output or error) is undefined, although execution would continue making changes | State the behavior; QA suggests: start no new repository, attempt the report, classify by outcomes |
| QA-S6-19 | Editorial: "(UC-01 S-8)" reads like an open suggestion; it was approved (D-040). The §1 table omits AC-17 for FR-29 | Label as [AD D-040]; add AC-17 |

## 4. Traceability

FR-28..31, FR-34..39, BR-11, 14, 17..21 and NFR-04..06 are all cited and have behavior text. Against the Verification column:

| Requirement | Result |
|---|---|
| FR-28, FR-30, FR-38, NFR-06 | Covered (AC-02, AC-18, AC-13, AC-11) |
| FR-29 | Covered (AC-17, AC-18, AC-19); see QA-S6-12 |
| FR-31, FR-34, FR-35, FR-36 | Partial: QA-S6-01, 03, 13 |
| FR-37 | Interrupt covered; terminal closure deferred to #14 (QA-S6-13) |
| FR-39 | Weak at capability level (QA-S6-14); end-to-end in #13 |
| NFR-04 | Review only; next steps incomplete (QA-S6-16) |
| NFR-05 | Gap: QA-S6-07. The "crash before confirmation" fixture belongs to the calling flows |

## 5. Labels and carried items

- No suggestion or open question was found presented as approved. Exceptions to fix: the unlabeled "Started" definition (QA-S6-11), the §4.4 403 row attributed to D-038 and ADR-0005 while giving a different result (QA-S6-01), and the spacing placement left unstated (QA-S6-05).
- **QA-A29: closed in the spec.** §4.5 states the archived exception, its precedence and the fall-through, and AC-09 tests it. It stays conditional on OQ-1, and BR-18 and FR-31 still read as conflicting until OQ-2 is decided.
- **QA-A30: closed in substance, with reservations.** Separate fields, one format and the five pre-check names are defined and AC-06 asserts them. Finish with QA-S6-01, 08 and 09.

## 6. Open questions

| ID | QA position |
|---|---|
| OQ-1 | **(a)** "refused by GitHub" with GitHub's message as detail. Keeps reasons a closed list |
| OQ-2 | **(a)**, widened to BR-17 (QA-S6-09) and to record the OQ-3 outcome in BR-18 or BR-20 |
| OQ-3 | **(a)** `unknown` with the stop cause as detail, and stop. A deletion that may have happened must not read as `failed`. It departs from the BR-18 wording, so record it. AC-14 should also cover 401 |
| OQ-4 | **(a)** `failed` "interrupted". Matches FR-29 (started versus not started). Add "interrupted" to the FR-31 list when the PO amends it |
| OQ-5 | **(a)** capability level. Condition: #13 and #14 receive explicit re-verification criteria, including terminal closure, real git failure details and interrupt during a real copy. (c) not recommended |

## 7. Suggestions

| ID | QA position |
|---|---|
| S-1 | **Support with change:** the operation is explicit, with no default (an unset value must never mean "delete completely"); refuse an empty confirmed set, a duplicate or a missing identifier |
| S-2 | Support |
| S-3 | **Support with change:** QA-S6-13 precedence and QA-S6-15 |
| S-4 | Support |
| S-5 | Support. Safer than a plain failure |
| S-6 | **Support with change:** "network error" only when non-transmission is certain (QA-S6-04) |
| S-7 | **Support with change:** state-check invariant and detail mapping (QA-S6-04, 09) |
| S-8 | **Support with change:** field for the reset time (QA-S6-08) |
| S-9 | Support |
| S-10 | **Support with change:** QA-S6-06 and QA-S6-07 |
| S-11 | Support |
| S-12 | Support |
| S-13 | Support |
| S-14 | **Support with change:** define output failure (QA-S6-18) |
| S-15 | Support, and QA would make it mandatory: after an abrupt termination it is the only trace of how far the batch got. Say which stream it uses |

## 8. Limitations of this review

- Document review only. GitHub and git behavior cited here comes from the ADRs and was not re-tested.
- UC-01..UC-03 specs and test-strategy.md were searched for the relevant parts, not read in full.
- No comment was posted on Issue #12 and the board was not changed, as instructed.

## 9. Re-check of revision 2

> 2026-12-08. Document review of revision 2 of the spec against QA-S6-01..19 and the "support with change" points. UC-01 was searched for the re-key and renamed-login rows behind the S-3 change. Nothing was executed. Section numbers below are those of revision 2. Sections 1 to 8 above refer to revision 1 and are kept as history.

### 9.1 Verdict

**One blocking item left (QA-S6-20), a one-clause AC addition.** Everything else from revision 1 is resolved. Once that clause is in, QA has no objection to the spec going to the owner; a check of the diff is enough.

### 9.2 Revision 1 findings

| ID | Status | Evidence in revision 2 |
|---|---|---|
| QA-S6-01 | Closed | §4.4 has its own ordered table: API 403 and git 403 with the right reason and detail, API 404 and git "not found" apart; AC-27 |
| QA-S6-02 | Closed | §4.3 states the copy gate; §4.5 lists every copy result, stop precedence and the incomplete folder; AC-29 |
| QA-S6-03 | Closed except one case | AC-03 (fork status), AC-06, AC-26, AC-28, AC-29. The remaining case is QA-S6-20 |
| QA-S6-04 | Closed | §4.6 defines success, "certain that nothing left" and the ambiguous default; §4.10 invariant; AC-10, AC-13 |
| QA-S6-05 | Closed | §4.3 places the wait before the final reads; [S-16]; AC-26 |
| QA-S6-06 | Closed | [S-10] aborts only reads made before a change request; AC-15 covers the probe and the state check |
| QA-S6-07 | Closed, [OQ-6] pending | §5 has one row per scenario; crash is never `0`; AC-20 |
| QA-S6-08 | Closed | "retry after" field (§4.11), AC-11, AC-18 |
| QA-S6-09 | Closed | OQ-2(a) widened, timeout mapped, old-visibility detail stated, P-5 |
| QA-S6-10, 11, 12 | Closed | §4.9 wording; [S-17]; crash folder cases, AC-17, §10 |
| QA-S6-13, 14 | Closed | AC-04, AC-08, AC-12, AC-15, AC-23 (kill mid-copy), AC-27; AC-21 now tests a UC-06 rule |
| QA-S6-15 | Closed, with QA-S6-21 | §4.2 reads the entry once and compares the token |
| QA-S6-16, 17, 18, 19 | Closed | §6 next steps and redaction, §10, quoting, [S-14], editorial fixes |

**Support-with-change points:** S-1, S-6, S-7, S-8, S-10 and S-14 are applied. S-3 is applied differently, see below.

**S-3, token instead of login: accepted.** It is the better check. A change of account always changes the token, and UC-01 (D-043, AC-55) allows a valid credential with a stale login, which a login comparison would wrongly refuse. It also stops after a new login to the same account or a renewal by another process; that is conservative, processes nothing and is cheap to repeat. See QA-S6-21 for the wording.

**QA-A29 and QA-A30:** closed in the spec. QA-A29 stays conditional on OQ-1, and the product wording on OQ-2.

### 9.3 New blocking finding

| ID | Where | Finding | Required change |
|---|---|---|---|
| QA-S6-20 | §7 (AC-03, AC-26, AC-28) | **No AC shows that a negative final revalidation blocks the delete after a verified copy.** AC-26 asserts the order and that a failing **first** revalidation starts no copy. AC-28 covers only the reference check, and AC-03 covers the references after the copy. An implementation that ignores the result of the last identity revalidation, the last gate before an irreversible delete, would pass every AC. The behavior text (§4.3, §4.4) is correct | Add to AC-28 or AC-26: given a verified copy and a passing reference check, when the final revalidation gives, separately, a new identifier, a redirect or 404, changed visibility or fork status, a network error and an unknown value, then no delete request is recorded, the outcome is the §4.4 one and the copy path is reported |

### 9.4 New non-blocking findings

| ID | Finding | Suggested change |
|---|---|---|
| QA-S6-21 | §4.2 compares with the token "this run's guard validated". On a first deletion, the delete-permission upgrade (UC-01 §4.6) replaces the stored token after the guard ran. Read literally, that run ends with "stored credential changed". It fails safe, but it would block the first deletion | Say "the token this run is using, as last validated by the guard or by the permission upgrade". Add that case to AC-12 or hand it to #14 |
| QA-S6-22 | [S-14]: no precedence between "output failed", "interrupted" and a batch-stop reason. Mid-batch detection relies on the [S-15] progress line being the next write. On Unix, a broken pipe on standard output or error ends a Go process by default (SIGPIPE) before any of this runs | State the precedence (QA suggests batch stop, then output failure, then interrupt) and the dependency on S-15; add the SIGPIPE point to the DEV technical points. AC-30 should say the first failing write is the next progress line |
| QA-S6-23 | Small gaps: §4.1 refuses a bad hand-off "as an internal error" but AC-21 asserts no exit status or report; a crash after an interrupt matches two §5 rows; the OQ-6 text says "arrived after the last repository" while §5 also covers an interrupt during the last one; ADR-0008 item 1 also needs the OQ-6 outcome; the spacing wait of a visibility change or plain deletion falls before the repository is "started" | Assert exit `1` in AC-21; say the crash row wins; align the OQ-6 wording; add ADR-0008 to P-5; one sentence that an interrupt in that wait gives `not executed` |

### 9.5 New items

| Item | QA position |
|---|---|
| OQ-6 | **(a)** `0`. Nothing was left undone, and a failure code would invite running a destructive operation again. It matches the NFR-05 success class and narrows its interruption sentence, so record it in NFR-05 through OQ-2(a) |
| S-16 | **Support.** Identity last protects against acting on a different repository, the worse error. The cost is that a push landing between the reference check and the delete (one API read, longer than before) is not in the copy; worth one line in §10 |
| S-17 | **Support.** Gives one reason per case and keeps `not executed` for repositories never revalidated |
| "copy verification failed" ([S-9]) | Support. Distinct from git failures and under the right reason |
| "stored credential changed" ([S-3]) | Support. Covered by AC-12; next step "log in again" is in §6 |
| "output failed" ([S-14]) | Support, with QA-S6-22 |

## 10. Check of revision 3

> 2026-12-08. Document check only; nothing was executed.

**Verdict: approved by QA. The spec is ready for the owner's decision.** No finding is open.

| ID | Status | Evidence in revision 3 |
|---|---|---|
| QA-S6-20 | Closed | AC-26: seven negative final revalidations after a verified copy; no delete request, copy path reported, outcomes consistent with the §4.4 rows |
| QA-S6-21 | Closed | §4.2 compares with the token the run is using, including after the permission upgrade; AC-12 clause |
| QA-S6-22 | Closed | §4.9 precedence and S-15 dependency; AC-30; P-7 |
| QA-S6-23 | Closed | §4.1 and AC-21 (exit `1`), §4.9 spacing wait, §5 crash row, OQ-6 wording, P-5 |
| §10 push window (S-16) | Added | §10 |

**Integrity after the scripted edit:** AC-01..AC-30 each defined once (AC-27 and AC-28 are listed before AC-26, as in revision 2), S-1..S-17, OQ-1..OQ-6 and P-1..P-7 complete; all sections present; no duplicated long line, no table with a wrong column count, no unbalanced bold or code mark, no control or invisible character; the file ends cleanly. The spec is untracked, so there is no diff against revision 2: unchanged text was compared by reading.

**Still with the owner:** OQ-1..OQ-6 and S-1..S-17. QA positions are in sections 6, 7 and 9.5.

## 11. Check of the recorded approval (D-054, D-055)

> 2026-12-08. Document check of the uncommitted changes: `git diff` of five files, the spec, and Issue #42 (read only). Nothing was executed.

**Verdict: the UC-06 approval is recorded correctly. Two small points to fix or confirm before commit.**

- **D-054** matches the approval (S-1..S-17, OQ-1..OQ-6 option (a), 30 ACs).
- **BR-10, BR-17, BR-18, BR-20, FR-31, NFR-05, ADR-0008 item 1** carry only the OQ-2(a) amendments.
- **Spec:** only status and labels changed, plus the decided options written in place of the open questions and one parenthetical in §4.8 that follows OQ-3. No behavior changed against revision 3. No `[OQ-n]` mark is left. The spec is untracked, so this was compared by reading.

| ID | Item | Problem | Suggested fix |
|---|---|---|---|
| QA-S6-24 | D-055, mvp.md | Both record that the menu is "shown when running `repops` with no arguments", which is more than the stated approval (menu with the owner's logo, in the MVP, after #13 and #14, no new operation). Issue #42 has the same sentence. It would change delivered behavior: running with no arguments is a usage error today (`no command given`, covered by a CLI test). The D-055 rationale ("said it would be nice ... was told it was being included") also reads weaker than an explicit approval | Ask the owner to confirm the trigger and the inclusion; otherwise remove the trigger and leave it to the #42 spec |
| QA-S6-25 | FR-36 | Still says without exception that the repository that got a batch-stopping response is `failed`. It says it follows BR-18, which now has the state-check exception, but the sentence alone contradicts BR-20 | Add "(except a state check, BR-20; amended by D-054)". FR-36 was not in the OQ-2(a) list, so tell the owner |

Optional wording: in BR-18, "This does not apply to the archived refusal" follows the sentence about "insufficient permission", so "This" is unclear; name the reason "remote authorization refused (HTTP 403)". The mvp.md status line does not list D-054 among the amendments to requirements and business rules.
