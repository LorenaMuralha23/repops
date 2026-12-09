# MVP Scope

> **Status: Approved decision** for scope ([D-017](../decisions.md), [D-018](../decisions.md)), 2026-12-05. MVP rules refined in [D-019](../decisions.md) and [D-020](../decisions.md) after QA review, and adjusted by [D-022/D-023](../decisions.md) after Architecture and by [D-024/D-028/D-030/D-032/D-034..D-037](../decisions.md) after the PoCs and QA rounds 3–4. Outcome and exit-status exceptions amended by [D-054](../decisions.md); terminal menu added by [D-055](../decisions.md). Detailed behavior lives in [requirements.md](requirements.md) and [business-rules.md](business-rules.md) (Approved requirement, D-021, amended by D-022/D-023/D-024/D-028/D-030/D-032/D-034/D-035/D-036/D-037). No stack or architecture here (DEV, Architecture phase). Sources: [discovery.md](discovery.md), [reference-analysis.md](reference-analysis.md).

## Rationale

- Bulk cleanup is the owner's first priority (B4-5) and the most concrete unfinished pain (P-3, P-7). Today it costs about 15 min per repository (B2-1).
- It is deterministic (D-009) and needs no AI provider. That avoids the AI-access feasibility question (H-13, Q-17) and any cost risk (D-007).
- It builds the safety path for sensitive operations (selection, preview, confirmation, per-repository report) that README publication will reuse (D-008).

## Use cases and increments

| ID | Use case | Increment | Status |
|---|---|---|---|
| UC-01 | Connect the user's GitHub account (own machine, own account) | **MVP** | Approved (D-017) |
| UC-02 | List all repositories owned by the user, with context indicators | **MVP** | Approved (D-017) |
| UC-03 | Interactively select several repositories, with a name filter | **MVP** | Approved (D-017, D-018) |
| UC-04 | Change visibility of selected repositories in bulk, both directions (private ↔ public) | **MVP** | Approved (D-017, D-018) |
| UC-05 | Delete selected repositories in bulk, with an optional batch-wide local copy first | **MVP** | Approved (D-017, D-018) |
| UC-06 | Per-repository result report; one failure does not stop the batch | **MVP** | Approved (D-017, D-018) |
| UC-07 | Configure an AI provider with the user's own access; one-time consent at setup; AI optional | Increment 2 | Approved direction (D-017); not yet specified |
| UC-08 | Generate a README for one repository from its real content (reduced scope) | Increment 2 | Approved direction (D-017); not yet specified |
| UC-09 | Publish an approved README via pull request or direct commit, as the user chooses | Increment 2 | Approved direction (D-017); not yet specified |
| UC-10 | Bulk edit descriptions and topics | After increment 2 | Deferred (D-017) |
| UC-11 | Archive repositories | After increment 2 | Deferred (D-017) |
| UC-12 | README extensions: language choice, merge with an existing README, batch generation, generated visuals | Later | Suggestion |

**Terminal menu (Approved decision, [D-055](../decisions.md)):** an interactive terminal menu with the owner's logo, from which the user picks an operation, is part of the MVP ([#42](https://github.com/LorenaMuralha23/repops/issues/42)). It is built after UC-04 and UC-05 ([#13](https://github.com/LorenaMuralha23/repops/issues/13), [#14](https://github.com/LorenaMuralha23/repops/issues/14)) and adds no new operation. Its spec is still to be written; it settles how the menu is opened (the owner's example: running `repops`).

**Out of scope (Suggestion, no discovery evidence yet, H-5):** organization and collaborator repositories (Q-10), operation history/audit, natural-language requests, portfolio analysis, web UI (D-003).

### Increment 2 reduced README scope (approved direction, to be specified)

One repository per run, English output, proportional structure, strict no-invention rule, interactive questions for missing facts, existing README used only as read context. Not in the first cut: language choice, merging/diffing an existing README, batch generation, generated visuals.

## Owner decisions on the proposal's open questions

| ID | Decision |
|---|---|
| OQ-1 | Visibility change in both directions (D-018). Making a repository public carries an explicit exposure warning ([BR-07](business-rules.md)) |
| OQ-2 | A failure in one repository does not stop the batch (D-018), except a rejected credential (D-019) or a reached rate limit (D-020). In those cases no new repository starts and the rest are reported as not executed |
| OQ-3 | The keep-local-copy choice applies to the whole batch, with a user-chosen folder (D-018) |
| OQ-4 | Name filter in the selection list is in the MVP (D-018) |
| OQ-5 | Description/topics and archiving deferred until after increment 2 (D-017) |
| OQ-6 | Reduced README scope accepted as the increment 2 direction (D-017) |

## Main risks

| Risk | Note |
|---|---|
| Deleting the wrong repository | Irreversible. Mitigated by selection, preview and confirmation rules. Main QA focus |
| Exposure when making repositories public | Old commits may contain secrets or personal data. Warning required (BR-07). No secret scan in the MVP (D-023) |
| High-privilege credential | Deletion needs elevated GitHub permissions (H-11). `delete_repo` is requested only on first delete (FR-33, D-022). RepOps cannot revoke tokens on GitHub: already-issued tokens stay valid until they expire or the app is revoked on GitHub (FR-04, FR-32, D-028) |
| GitHub constraints | Forks and archived repositories are skipped on visibility change (D-023, D-032). A visibility change too soon after another one is refused by GitHub and reported as failed, never retried (D-032). Rate limits stop the batch (D-020) |
| README scope creep | The B3-6 expectations are large. Increment 2 keeps a reduced first cut (H-9) |
