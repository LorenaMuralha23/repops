# Feature Specifications

One file per use case or feature, written by the PO, reviewed by QA and approved by the owner before implementation starts ([workflow](../engineering/development-workflow.md)).

Specs **reference** requirements, rules and decisions by ID. They never copy the text of [requirements.md](../product/requirements.md), [business-rules.md](../product/business-rules.md) or [decisions.md](../decisions.md). If a spec needs one of those changed, it says so as an Open question.

## Naming and status

- File: `uc-NN-short-name.md` (e.g. `uc-01-connect-github-account.md`). Non-UC features: `feat-short-name.md`.
- Status line: `Draft — pending QA review and owner approval` → `Approved (D-xxx)` → `Implemented` → `Validated`.

## Labels

Every behavior statement carries one knowledge label (CLAUDE.md), abbreviated in specs as:

| Abbreviation | Meaning |
|---|---|
| **[AR <ID>]** | Approved requirement (FR/NFR/BR) |
| **[AD <ID>]** | Approved decision (D-xxx, accepted ADR item) |
| **[S-n]** | Suggestion, numbered and listed in the spec's "Suggestions for approval" table |
| **[OQ-n]** | Open question for the owner |

A spec never promotes a Suggestion; the owner approves or rejects each **S-n** individually, and the decision entry lists the approved IDs.

## Acceptance criteria

- Numbered `AC-NN`, written as Given/When/Then, each mapped to FR/NFR/BR/D IDs.
- Each AC has one **level**:

  | Level | Meaning |
  |---|---|
  | **offline** | Automated, with fakes for the ports. No network, no real keychain |
  | **CI** | Automated on CI runners (real OS services). Needs CI to exist (separate owner authorization) |
  | **review** | Checked by reading code or the message catalogue |
  | **live** | Real GitHub, **machine account only**, never the owner's personal account, with owner approval before each run |

- An AC that verifies an **[S-n]** behavior applies only once the owner approves that Suggestion. If the Suggestion is rejected, the AC is removed or rewritten.
- If only part of an AC depends on an S-n, mark **that part** (e.g. "[S-9] no refresh output"); the rest stays mandatory. Mark the whole AC only when all of it depends on the Suggestion.
- When a requirement can only be verified end-to-end by a later use case, the spec verifies it at **capability level** (a fake caller stands in for the later flow) and names the Issue that re-verifies it end-to-end.

## Section template

The header (title, status, Issue, date) is unnumbered. Then:

1. **Purpose and scope**: in scope, out of scope (with where it goes instead), verification levels.
2. **Traceability**: UC, FR, NFR, BR, D-xxx, ADR IDs.
3. **Definitions** (only if needed).
4. **Behavior**: flows at the level of what the user sees and what changes. No command names or syntax unless approved; CLI organization is a DEV proposal.
5. **Exit status**: one row per outcome, per NFR-05.
6. **Messages**: what is shown, what is never shown, and message intents (not final copy).
7. **Acceptance criteria**.
8. **Edge cases**.
9. **Security notes**.
10. **Known limitations**.
11. **Suggestions for approval**: one row per S-n, with the ACs it makes mandatory and QA's opinion.
12. **Open points**: Open questions for the owner, technical points for DEV, items handed to other specs, owner decisions recorded.

Keep specs short. If a section has nothing specific, write "None".
