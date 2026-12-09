# QA Spec Review: UC-04 Change Repository Visibility in Bulk

- **Spec:** [uc-04-change-visibility.md](../specs/uc-04-change-visibility.md), Draft revision 1, 2026-12-09 (uncommitted)
- **Issue:** [#13](https://github.com/LorenaMuralha23/repops/issues/13)
- **Review date:** 2026-12-09
- **Type:** document review only. Nothing was executed against GitHub and no behavior is validated. The spec was not edited.
- **Compared with:** Issue #13 (body and the D-040 comment), requirements.md (FR-15..FR-19, FR-28..FR-39), business-rules.md (BR-03, 04, 06, 07, 13, 21), the UC-06 spec (§4.2 to §4.10, §12), the UC-06 plan (§4.1 to §4.3, §6.4 to §6.7), the UC-06 slice 6 validation (section 10), project-status.md, decisions D-017..D-059, the README, and the real code: `internal/core/exec/{operation,change,revalidate}.go`, `internal/core/ports/{github,repository}.go`, `internal/core/plan/{operation,preview,eligibility}.go`, `internal/cli/batch.go`, `internal/adapters/github/client.go`.
- **GitHub documentation** was fetched on 2026-12-09 (REST "Update a repository", "Get a repository", REST rate limits, "Setting repository visibility"). Results are in section 5; what the pages do not say is marked unverified.

## 1. Verdict

**REJECT. Changes required, all text fixes, before the owner approval.**

The spec is strong. The `Operation` it declares fits the real `exec.Operation` and `ports` types (kind, `Read`, `Change`, `CheckState`, `ChangeAccepted`, `EvidenceID`, `NotSent`), the success rule is positive-evidence only, the eligibility table matches `plan.Skip`, the confirmation rules match `Preview.Confirm` (A-5), and almost every re-verification item has an AC with a level. Four findings are blocking: one UC-06 carried item is wrongly marked "not applicable" (QA-S4-1), one fail-closed claim is contradicted by the plan and the code (QA-S4-2), the live procedure relies on a safeguard that does not exist and omits a cleanup step (QA-S4-3), and the committed docs edit contains a statement that is already false (QA-S4-4).

## 2. Blocking findings

| ID | Where | Finding | Required change |
|---|---|---|---|
| QA-S4-1 | Re-verification map last row; §4.10; AC-14..AC-20 | **QA-V93 is marked "not applicable (no copy), goes to #14", but half of it is #13's.** The slice 4 validation says: "the real adapters (`Operation`, `LocalCopier`) must meet the context contract of QA-V93 (#13, #14)": an interrupted read returns `ctx.Err()` itself, never wrapped as a network error; a change request, its state check and its probe run on the detached context with the 30 s deadline. The slice 6 list (item 2) and project-status repeat it for the real `Operation`. No AC tests it with the real adapter. `exec` maps `context.Canceled` to `failed` "interrupted" only if the error is not wrapped (`aborted`), so a wrapped one would be a "network error" or "revalidation could not be completed". AC-13 covers only the prompts and UC-06's AC-14 uses a test operation | Split the row: the copier half to #14, the Operation half here. Add an offline AC (stub or fake HTTP): an interrupt during the revalidation `GET` gives `failed` "interrupted" with no `PATCH`; an interrupt during the `PATCH`, the state check and the probe does not cancel them (they finish within their deadline); `Read` returns `context.Canceled` unwrapped |
| QA-S4-2 | §4.3 [H-1]; §4.10 Read | **The "fail closed" claim for an unexpected visibility value is not what the code does.** §4.10 says state is complete only if visibility is `public` or `private`, and H-1 says another value gives `failed` "revalidation could not be completed" and "nothing would be changed". The plan (§6.4) and `exec.compare` only require a non-empty visibility. A listing value `INTERNAL` is not skipped by `plan.Skip`, so it is **eligible** in the preview; a read that returns `internal` matches the snapshot (case-insensitive equal) and the `PATCH` is sent. Only the `Operation.Read` implementation can enforce the spec's rule (return an empty visibility for any other value), and the spec does not say that, nor test it | State who enforces the rule (the `Read` of the visibility operation returns an empty visibility for any value other than `public`/`private`, case-insensitive) and add an AC: a read with `internal` (or `INTERNAL` in the listing) gives `failed` "revalidation could not be completed" and no `PATCH`. Decide the preview side as well: a listed visibility other than PUBLIC/PRIVATE should not be shown as eligible (suggest an explicit "unsupported visibility" handling, or confirm it is impossible and keep H-1 as a Hypothesis with no claim of fail-closed) |
| QA-S4-3 | §7 "Live procedure", AC-23 | **The live procedure depends on a safeguard that does not exist, and has gaps that matter for owner approval of an exact list.** (a) "Before every write step the run shows the login (`yeahOkLu23`)": nothing in §4 or the ACs makes the visibility command print the account; only `login` does (L0). The protection against writing to the owner's personal account is therefore not realized. (b) "GitHub's visibility after each step" has no independent method. The owner's `gh` (development credentials, separate from the app) cannot see the machine account's private repositories, and using `repops list` is the program checking itself. (c) "The OAuth app revoked on the machine account at the end if the procedure says so": the procedure does not say so. (d) L1 expects "the second change at least 1 s after the first": not observable on the shipped binary (no timestamps in progress lines) | (a) Add a step that proves the account before the first write (for example the L0 output "Connected to GitHub as yeahOkLu23" immediately before L1, no `logout` or `login` in between, and the fixture names exist only in that account), or have the spec require the account in the flow. (b) Name the method: unauthenticated `GET /repos/{owner}/{repo}` (200 means public, 404 means private) and/or the machine account's browser. (c) Say whether the authorization is revoked after L7. (d) Remove the timing from L1 (it is AC-14, offline) |
| QA-S4-4 | `docs/specs/README.md` index; `docs/project-status.md` | **Stale statements in the docs edit.** The index says UC-06 is "implemented, awaiting owner approval to close", but Issue #12 was closed on 2026-12-09 (closing comment: "Delivered and approved by the owner"). The project-status edit changed only "Pending decisions": the Phase row, "Current objective" (Close #12), "Active Issue" (#12) and the "In progress" entry of #12 still say it awaits approval. The index uses "delivered", which is not in the README status vocabulary (Draft, Approved, Implemented, Validated) | Fix the UC-06 row and the project-status rows (orchestrator or PO, both are docs). See section 6 for the index convention |

## 3. Non-blocking findings

| ID | Where | Finding | Suggested change |
|---|---|---|---|
| QA-S4-5 | §4.10, P-6 | The port additions are not declared. `ports.GitHubGateway` has no repository read or visibility change; `ForbiddenError` is documented "listing only"; `ports.Step` has no step for them. Adding methods to the interface also forces `internal/testfakes` and the gateway contract tests to change, so "UC-01 and UC-02 tests pass unchanged" (AC-17) cannot be literal | Add a technical point for DEV: where the methods live (a separate port avoids touching the fakes), the typed errors they return (404, 422 and the archived 403 as `UnexpectedError`/`ForbiddenError` with `Detail`), the new `Step` values. Reword "unchanged" as "pass with no change of expectation" |
| QA-S4-6 | AC-19 | The outcome of a request blocked by the allowlist or the path validation is "handled as a failure of that request": not testable. In the real code an untyped error from `Change` goes to the ambiguous branch (state check, then `unknown`), while the same invalid name is caught first by `Read` (`failed` "revalidation could not be completed") | State the outcome: `Read` blocked gives `failed` "revalidation could not be completed"; if `Change` could be blocked, it must report `NotSent` (`failed` "network error"), never `unknown` |
| QA-S4-7 | §4.10, §10 | A 200 to the `PATCH` with a **different identifier** means the name now points to another repository (the TQ-1 window): **a repository outside the confirmed set may have been changed**. The spec reports it as `unknown` "verify on GitHub" with the generic detail, which does not tell the owner that. UC-06's phrase list is closed | Add it to §10 as a named consequence of TQ-1 and to the message intents (the report says only "verify on GitHub"); ask the owner whether UC-06 should get a specific detail (an amendment, not for this spec) |
| QA-S4-8 | §4.6, AC-08, AC-09 | `Preview.Confirm` uses `strings.TrimSpace`, which removes **Unicode** white space (for example U+00A0). The spec says "surrounding white space" without a set, and AC-08 tests only a non-ASCII digit | Say which white space, and add a case (`3` with a non-breaking space) to match or to refuse it; add `y ` (trailing space) to AC-09 |
| QA-S4-9 | §4.2 [S-2], OQ-2 | Any typo at the target prompt (`publik`) cancels the whole run with exit `4` and loses the selection, perhaps 150 repositories. BR-04's "not prompted again" applies to the confirmation, not to the choice of target. Nothing is at risk if the target is asked again | Prefer re-asking (empty input, EOF or Ctrl+C cancel). See OQ-2 |
| QA-S4-10 | §4.6 [OQ-1], §5 | OQ-1 puts SIGTERM with Ctrl+C at exit `4`. D-052 (D-5) gives SIGTERM the interrupt message and exit `1` for the other commands, and D-050 limits `4` to the Ctrl+C key. SIGTERM is an external stop, not a decline | Make the decision explicit for SIGTERM. See OQ-1 |
| QA-S4-11 | AC-12, AC-07, AC-10 | AC-12's first sentence is contradictory (an input buffer holding `public\n3\n` "when the target prompt is displayed" is discarded, which is not the paste case of manual step 5, where the paste arrives after the prompt). AC-07 says "no refresh" although the guard may refresh at the start (AC-10 has the exception) | Rewrite AC-12 as two cases (stale input at display; a two-line paste read by the target prompt, then the second line pending at the confirmation). In AC-07 say "after the listing" |
| QA-S4-12 | §2, §1 | FR-37, FR-40, FR-05..FR-12 and BR-19 are cited in ACs or steps but FR-37 and FR-40 are missing from the requirement traceability. In §4.7 "no report" is labeled [AR FR-39, BR-21], but BR-21 does not say it (it is the Issue's wording and [S-4]) | Add FR-37 and FR-40; label "no report" [S-4]. The Issue #13 text "out of scope: archived/fork constraints until BR-Q2 is answered" is stale; the PO should update the Issue at approval |
| QA-S4-13 | Re-verification map; §10; AC-25 B3, B4 | The slice 6 item "real closed pipe on Windows, stdout and stderr, **with the real binary**" is reduced to standard error only, and through a fake-gateway harness, not the shipped binary. B4 (terminal closed) runs `repops list` "on the harness", which cannot show anything about GitHub. The reduction is reasonable (the command requires a terminal on stdout) but it is a scope change of a re-verification the owner asked for | List both as explicit owner-accepted limitations in §12 (Owner decisions), or make B3 use the shipped binary with a fixture. Treat B4 as an observation only (already said) |
| QA-S4-14 | §4.5 | GitHub's page "Setting repository visibility" also lists, for **public**, that Actions history and logs become visible to everyone and that push rulesets are disabled, and for **private**, removal from the GitHub Archive Program and loss of code scanning without a license. BR-07 does not mention Actions logs, a likely carrier of secrets | Suggestion for the owner (BR-07 is approved text, so any addition needs approval): add "Actions logs" to the public warning. Not required for this spec |
| QA-S4-15 | §4.8 item 1..5, AC-15 | The call-site list names Session, EarlierAccess, `GOOS`, `OnCredentials`, but not the other `batchConfig` fields: the real `Operation` (its `Kind()` equal to the confirmed one), `Copier` (nil, no copy), `Gateway`, `Store` | Add them to AC-15 |
| QA-S4-16 | §4.10 State check | A state-check 403 that is not SSO triggers a probe `GET /user` (`stateCheckFailure`), so AC-16's "exactly one state check follows" is not the only extra request in that case; the spec lists only the stop causes | Mention the probe in AC-16 for the 403 case |
| QA-S4-17 | §4.10 Success response | GitHub's schema marks `id` and `private` required in the 200 body and `visibility` as optional. The spec makes `visibility` mandatory for success and for the read. Safe (it fails closed), but if a response lacked it, every repository would end `unknown` | Keep. Add to H-2: L1 also checks that `visibility` is present in the real 200 (the public direction was never observed live; PoC-4 saw the body only for the private direction) |
| QA-S4-18 | D-059 | Wording does not over-claim and matches the #12 closing comment (the owner approved keeping the extra line and the plan §6.7/§7.1 edits). Gaps: it has no owner quote (D-058 has one), it does not record the slice 6 authorization date (QA-V107's second point), and the approved UC-06 message catalogue still lacks the line (the spec stays unchanged by design; UC-04 §12 already notes it) | Optional: quote the owner's words or cite the Issue comment as the source |

## 4. Coverage check

### 4.1 UC-04 requirements and rules

| Item | AC | Level | Result |
|---|---|---|---|
| FR-15 both options | AC-03 | offline | Covered (see QA-S4-9) |
| FR-16, BR-03 (preview, no truncation) | AC-04, AC-05 | offline | Covered |
| FR-17, BR-13 (one reason, precedence; race fixture) | AC-06, AC-20.2, AC-20.3 | offline | Covered. I rechecked the F4 expectations for both targets against `plan.Skip`: all match |
| FR-18, BR-04, A-5 | AC-08, AC-09, AC-11 | offline | Covered; whitespace set open (QA-S4-8) |
| FR-19 (state, 422 in progress, one request) | AC-14, AC-20.2, AC-23 | offline, live | Covered |
| BR-06, BR-07 (warnings) | AC-04, AC-05, AC-24 steps 1, 7 | offline, manual | Covered; see QA-S4-14 |
| BR-13 at revalidation | AC-20.3 | offline | Covered (a binary visibility cannot differ without becoming "already in the target", so no "visibility changed" `failed` case exists) |
| FR-39, BR-21 | AC-07, AC-23 L5, AC-24 step 8 | offline, live, manual | Covered |
| No GitHub request between the listing and the confirmation | AC-10, AC-14, AC-15 | offline | Covered |
| Issue #13 criteria (typed count, BR-07, success response and state check declared, real-terminal interrupt, D-10) | AC-08, §4.10, AC-24/25, AC-17 | | All present |

### 4.2 UC-06 re-verification list for #13

| Item | AC | Result |
|---|---|---|
| FR-28, FR-30, FR-31 | AC-14, AC-20.1, AC-20.2 | Covered. FR-31's other reasons (credential rejected, rate limit, network error, internal error, save failure) are reached through AC-20.5, AC-18, AC-20.7 |
| FR-34 | AC-18, AC-20.3 | Covered |
| FR-35 | AC-16, AC-17, AC-18, AC-20.4 | Covered |
| FR-36 | AC-20.5 | Covered offline; live only by decision (limitation stated) |
| FR-38 | AC-16, AC-20.6 | Covered offline |
| FR-39 | AC-07, AC-23 L5 | Covered |
| D-10 HTTP/1.1 | AC-17 | Covered with the production constructor and the drop test |
| Call site: `GOOS`, session, earlier token, `OnCredentials` | AC-15, AC-22 | Covered; QA-S4-15 |
| Type-ahead discard and paste test | AC-12, AC-24 step 5, 6 | Covered; QA-S4-11 |
| Decline gives exit 4 | AC-08..AC-10, AC-23 L6 | Covered |
| Unix child tests, SIGPIPE, `-race` | AC-26 (CI) | Covered at CI level, not runnable until CI exists (limitation stated) |
| Closed pipe on Windows | AC-25 B3 | Partial (QA-S4-13) |
| Report look, interrupt in a real terminal | AC-25 | Covered |
| QA-V93 (Operation half) | none | **Missing (QA-S4-1)** |
| QA-V86, V87 | #14 | Correctly deferred |

### 4.3 The `Operation` against the real types

| Point | Spec | Code | Result |
|---|---|---|---|
| Kind | `plan.Operation` with the target; `Execute` refuses a mismatch | `Kind() plan.Operation`; UC-06 AC-21 | Match |
| Success | 200 with the confirmed `id` and the target | `Change` returns `ChangeAccepted` only on success; the zero status with a nil error goes to the state check | Match. Anything else the operation returns as the zero status or an error is ambiguous |
| State check | `EvidenceID` is the id read; result used only when equal | `result.EvidenceID != r.ID` gives `unknown`; `StateNotApplied` for a visibility change gives `unknown` | Match. A name-only result (404, 3xx) must come back as an error, and does |
| `NotSent` | true only if `GotConn` never fired | `NetworkError.NotSent` false by default; true gives `failed` "network error" and no state check | Match; the adapter has no such code yet (H-3 stays a Hypothesis until AC-18) |
| What is unknown | sent or maybe sent, not proven | `checkState` | Match |
| Read completeness | public or private only | non-empty only | **Mismatch (QA-S4-2)** |
| Archived 403 and 422 "in progress" | recognized in the core | `archivedMessage` equality, `inProgressPart` contains | Match |
| Idempotency | none sent | none | Match |
| Spacing | before the revalidation | UC-06 §4.3 and S-17 | Match |

## 5. GitHub API claims against the documentation

Fetched on 2026-12-09. "Observed" means PoC-4 live evidence in [poc-plan.md](../architecture/poc-plan.md), not the documentation.

| Claim | Documentation | Status |
|---|---|---|
| `PATCH /repos/{owner}/{repo}` with `{"visibility":"public"}` or `"private"` | The `visibility` parameter exists with values `public` and `private`. `private` (boolean) is the older alternative; the page has no rule about sending both | Verified. The one-field body is sound |
| 200 response shape | Full repository schema: `id` (integer, required), `private` (required), `fork` (required), `archived` (required), `visibility` (optional string) | Verified; `visibility` optional (QA-S4-17). Private direction body observed in PoC-4; the public direction body was never observed |
| 307 on a renamed repository for `PATCH`, 301 for `GET` | PATCH lists 307, GET lists 301 | Verified (also observed, D-032) |
| 404 | Listed for both | Verified |
| 403 archived "Repository was archived so is read-only." | 403 listed without a message | **Observed only**, not documented (spec says PoC-4: correct) |
| 422 "previous visibility change is still in progress" | 422 documented as "Validation failed, or the endpoint has been spammed" | **Observed only**; other 422 values fall to "refused by GitHub" with GitHub's message, which is safe. The documentation also warns of a 422 when an organization restricts visibility to owners (out of scope) |
| Required scope `repo` | The page lists no scope for this endpoint | **Unverified in the documentation**; supported by PoC-4 (machine account token with `repo`) |
| Rate limits | At most 80 content-generating requests per minute and 500 per hour; most writes cost 5 points; secondary limits can change; on 403/429 use `retry-after`, then `x-ratelimit-reset`, else wait at least a minute | Verified; a serial run with at least 1 s spacing stays below 60 per minute. The "1 s between writes" rule itself is ADR-0005 item 6; the fetched page gives no minimum delay, so that detail is **not confirmed by this page** |
| GET by name, `visibility` field vs `private` | `visibility` is in the GET schema; `private` required | Verified; comparing both when present (P-7) is sensible |
| Asynchronous application (H-2) | Not documented | Unverified, inferred from the 422 |
| Consequences of visibility changes (BR-06, BR-07) | Private: forks detached, stars and watchers erased, Pages unpublished on Free, custom domain takeover advice. Public: history visible, Actions logs visible, push rulesets disabled, stars erased | Verified. Spec lists are a correct subset (QA-S4-14) |

## 6. Specific checks requested

- **H-1..H-3.** All safe as stated if they stay Hypotheses with a fail-closed effect. H-1's effect is not fail-closed as written (QA-S4-2). H-2 and H-3 fail toward `unknown` or `failed`, never `succeeded`. L1 is the first time the public-direction body and the two APIs' values are compared live; that is the right place.
- **L0..L7 safety.** Machine account only, fixture repositories only, owner's repository list not involved, exact list needing approval, the three fixture creations counted as writes: all good. Gaps: QA-S4-3. L2's 60 s wait is sound (PoC-4 succeeded after 15 s; the window was not measured). L3 and L5 do not change `a` or `b`, so no 422 window applies. L4 is timing-dependent and cannot be a pass criterion; the spec already says either result is recorded.
- **BR-07 warning and typed count.** Both match BR-04, A-5 and `Confirm` (QA-S4-8 for the white space set). The `Confirm` input is the typed line (AC-11) and its only constructor is in `core/plan`.
- **No request between the end of the listing and the confirmation.** Stated (§4.1) and testable (AC-10, AC-14). A long stay is handled by UC-06 §4.2 (S-9), which also answers the UC-06 §12 hand-off; the permission is read at the guard, before the view, so there is no stale pre-preview check.
- **Security.** Untrusted names, descriptions and messages are sanitized everywhere (AC-21), the warnings are constants, paths are validated as single segments, the body has one fixed field, no file is created, and sentinel secrets are tested. No gap beyond QA-S4-6 and QA-S4-7.
- **Contradictions with approved decisions.** None found. Two points need explicit owner answers: SIGTERM (QA-S4-10) and the closed-pipe reduction (QA-S4-13).
- **Unlabeled or over-promoted statements.** Every statement has a label. Only "no report" in §4.7 is attributed to [AR] without support in BR-21 (QA-S4-12). `H-1` is correctly a Hypothesis, but its consequence is stated as fact (QA-S4-2).
- **README index convention.** The idea is good (one place to find every spec), but the Status column repeats the header of each spec and decisions.md, which are the sources of truth (CLAUDE.md: no parallel status). It went stale on the first day (QA-S4-4). **Opinion: acceptable with a change.** Keep Spec and Issue, replace Status with the approval decision (`D-040`, `D-047`, `D-051`, `D-054`, none yet for UC-04), and add one line to the README: "the header of each spec is authoritative; update this index in the same change". If the Status column stays, use the README vocabulary.
- **project-status edit.** The new "Pending decisions" entry is accurate. The rest of the file was left stale (QA-S4-4).
- **D-059.** No over-claim (QA-S4-18).

## 7. Suggestions S-1..S-11 (QA opinion for the §11 table)

| ID | QA opinion |
|---|---|
| S-1 | Support. Step order is sound; the combination of steps 3 to 6 in one `selectRepositories` call is an implementation detail (P-2) |
| S-2 | Support with change: re-ask on an invalid target (QA-S4-9) |
| S-3 | Support |
| S-4 | Support; label "no report" as S-4 (QA-S4-12) |
| S-5 | Support; add the white space decision (QA-S4-8) |
| S-6 | Support; AC-12 rewrite (QA-S4-11) |
| S-7 | Support with QA-S4-2 and QA-S4-6 |
| S-8 | Support; QA-S4-7 and QA-S4-17 |
| S-9 | Support; QA-S4-15 |
| S-10 | Support; QA-S4-5 |
| S-11 | Support only with QA-S4-3 |

## 8. Open questions

| ID | QA position |
|---|---|
| OQ-1 | **(a) for Ctrl+C and Ctrl+Break** (a user declining before anything happened, consistent with D-050). For **SIGTERM** ask explicitly: it is an external stop and D-052 (D-5) gives it exit `1` for the other commands. QA leans to one rule for "before the confirmation is accepted" (all signals cancel, exit `4`) for simplicity, but accepts the split; the owner should pick one and #14 follows |
| OQ-2 | **(a)**, provided an invalid target re-asks instead of cancelling (QA-S4-9). The terminal menu (#42) can pass the target to the same flow function. Option (b) is safe too (a usage error `2` before anything runs) but fixes a new flag contract |
| OQ-3 | **(a) No "back to selection".** Fewer states; a cancel loses only a cheap listing and a selection. Say so in the owner decision so #14 follows |
| OQ-4 | **Approve the list L0..L7 only after QA-S4-3 is fixed**, without L4 unless the owner wants to see the 422 (timing-dependent, no pass criterion), run by the owner, as the UC-02 and UC-03 live checks. The three fixture creations are writes inside that approval |

## 9. What QA will check on delivery

The ACs as written once the findings are fixed; the real `Operation` against the stub with the production constructor; a read-only review that `runBatch` is the only caller of `exec.Execute`; the manual records A and B and the live record, written on the Issue by the owner; and a re-run of QA-V93. No live or manual AC is claimed done by DEV or QA.

## 10. Limitations of this review

- Document review only: no code for UC-04 exists.
- GitHub behavior was checked against its documentation only; nothing was run against GitHub.
- The documentation fetch returned summaries; the exact wording of each page was not read in full. The 1 s spacing guidance was not confirmed by the pages fetched.
- Whether the owner approved the items in D-059 was checked only against the Issue #12 closing comment.

## 11. Re-check of revision 2 (2026-12-09)

Scope: revision 2 of the spec, the README index and the project-status edit, against QA-S4-1..S4-18. Document review only; the spec was not edited. Unicode scan (a script over the spec, README, project-status, decisions and this review): the only non-ASCII character in the spec is the section sign (115 occurrences, normal); no zero-width, bidirectional, no-break-space or control character.

### 11.1 Blocking findings

| ID | Result | Evidence |
|---|---|---|
| QA-S4-1 | **Resolved** | AC-28 tests the real operation and adapter: an interrupt during the revalidation `GET` gives `Read` returning `context.Canceled` unwrapped, `failed` "interrupted", no `PATCH`; interrupts during the `PATCH`, the state check and the probe leave the request on the detached context with its deadline (about 30 s), not re-sent, real outcome. §4.10 Read states the contract; the map splits QA-V93 into Operation half (AC-28) and copier half (#14). Testable (`ctx.Deadline`, `ctx.Err`) |
| QA-S4-2 | **Resolved** | §4.3 H-1 and §4.10 now say the code does not enforce it and that `Read` returns an empty visibility for anything but `public`/`private` (case-insensitive) and for a `visibility`/`private` disagreement. AC-27 covers `internal`, empty, `INTERNAL`, disagreement (`failed` "revalidation could not be completed", no `PATCH`, others processed) and the accepted casings. The preview side is a named owner question (OQ-5), not hidden |
| QA-S4-3 | **Resolved** | The live procedure now says the command does not print the account and replaces the claim by three safeguards (L0 then L1 immediately, unique fixture names, owner checks the machine account in the browser); an independent unauthenticated `GET` (200 public, 404 private) and the browser; `repops list` is excluded as evidence; L8 revokes the authorization and is not a pass criterion; the timing is removed from L1. Residual, non-blocking: QA-S4-19 |
| QA-S4-4 | **Resolved** | The index has no status column (Spec, Issue, approval decision D-040, D-047, D-051, D-054, none for UC-04) and a rule that the header is authoritative. Project-status: Phase, Current objective, Active Issue, the #12 entry (Done 2026-12-09), "In progress" and Pending decisions are consistent with Issue #12 being closed. I did not check the board (not asked) |

### 11.2 Non-blocking findings from revision 1

| ID | Result |
|---|---|
| QA-S4-5 | Resolved (P-9; "unchanged" reworded in AC-17) |
| QA-S4-6 | Resolved (AC-19 states both outcomes) |
| QA-S4-7 | Resolved (§10, message intents, OQ-7) |
| QA-S4-8 | Resolved. §4.6 and AC-08 state that `TrimSpace` (Unicode white space, e.g. U+00A0) is accepted, as `Confirm` does today, and AC-09 adds `y ` |
| QA-S4-9 | Resolved (S-2, AC-03, OQ-2, section 5 row) |
| QA-S4-10 | Resolved (OQ-1 has options (a), (b), (c)) |
| QA-S4-11 | Resolved (AC-12 in two cases; AC-07 "after the listing") |
| QA-S4-12 | Resolved (FR-37, FR-40 added; "no report" labeled [S-4]; the stale Issue text is listed in section 12) |
| QA-S4-13 | Resolved as a question: §10 and OQ-8 |
| QA-S4-14 | Resolved as a question: OQ-6 |
| QA-S4-15 | Resolved (AC-15 lists Operation, no Copier, gateway, store) |
| QA-S4-16 | Resolved (AC-16 probe sentence). The reference "UC-06 A-1" should read "UC-06 plan A-1" (assumption A-1 of the plan; the spec has no A-1): QA-S4-20 |
| QA-S4-17 | Resolved (H-2 and L1) |
| QA-S4-18 | Not applied (it was optional) |

### 11.3 New findings

| ID | Severity | Finding | Suggested change |
|---|---|---|---|
| QA-S4-19 | Non-blocking | The §11 table row S-11 and the §1 table still say "L0..L7"; OQ-4 says "L0..L3 and L5..L8". The procedure has L0..L8. Also the owner checks that no one else connected: "no other connection on the machine" is not observable | Say L0..L8 in S-11; drop or reword the unobservable clause |
| QA-S4-20 | Non-blocking | AC-16 cites "UC-06 A-1"; it is the UC-06 plan's assumption A-1 | Cite the plan |
| QA-S4-21 | Non-blocking | The "QA opinion" column of §11 is still "Pending" for S-1, S-3..S-6, S-8..S-11 and the header says "QA opinions will be added after the QA review" | Fill it from section 7 of this review (S-2 and S-7 already are) |
| QA-S4-22 | Non-blocking | AC-27 and AC-28 sit between AC-19 and AC-20 (numbering out of order) | Cosmetic; leave or move |
| QA-S4-23 | Note | §4.6 now labels as [AD D-056 D-2, A-5] that U+00A0 is accepted ("this is what `Confirm` does today"). A-5 says only "surrounding white space"; the Unicode reading is a code fact promoted into an approved label | Keep the sentence but mark the Unicode part [S-5] so the owner approves it as a suggestion |

### 11.4 New open questions (OQ-5..OQ-8) and revised OQ-1..OQ-4: QA opinions

- **OQ-1.** Agree with (a); (c) acceptable.
- **OQ-2.** Agree with (a) (re-ask). The re-ask loop has no bound, which is safe (empty, end of input and Ctrl+C cancel); AC-03 covers it.
- **OQ-3.** Agree with (a).
- **OQ-4.** Agree: approve L0..L3 and L5..L8 without L4, run by the owner. Safeguards now meet my condition.
- **OQ-5.** (a) is acceptable now that AC-27 makes `Read` enforce it and the case is believed impossible for a personal account. I withdraw my earlier preference for (b)/(c): they amend approved BR-13 for an impossible case. Keep H-1 a Hypothesis, and L1 as its check.
- **OQ-6.** Agree that no change to BR-07 happens without the owner. (b) for Actions logs only is reasonable: GitHub's visibility page says so, and logs are a plausible carrier of secrets.
- **OQ-7.** Agree with (a) for now.
- **OQ-8.** Agree to accept, with the limitation written in §10 as it is.

### 11.5 Promotion check

No statement is promoted. Every [S-n], [H-n], [OQ-n] is still unapproved; revision 2 text that describes the code (H-1, the Unicode white space) is marked as such, except QA-S4-23. The spec still says "Draft"; the README and project-status say Draft and "none yet".

### 11.6 Verdict

**APPROVE the revision for owner review**, with the non-blocking items QA-S4-19..S4-23 left to the PO's judgment (none changes behavior). Approval of the spec itself is the owner's, after answering OQ-1..OQ-8 and the suggestions S-1..S-11.
