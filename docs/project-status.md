# Project Status

> Session recovery snapshot. Not a task tracker — task status lives on the [board](https://github.com/users/LorenaMuralha23/projects/14). Updated by the orchestrator at relevant transitions.

**Last updated:** 2026-12-05

| | |
|---|---|
| Phase | **Architecture** — direction approved (D-022..D-024), ADRs written, PoCs pending |
| Current objective | Owner approval of PoC prerequisites (P-1..P-7); then PoCs; then per-feature specs |
| Active Issue | #8 Define MVP architecture and answer open technical questions |
| Repository | https://github.com/LorenaMuralha23/repops |
| Board | https://github.com/users/LorenaMuralha23/projects/14 |

## Pending decisions

- PoC prerequisites P-1..P-7 ([poc-plan.md](architecture/poc-plan.md)).
- Owner actions: create the machine account; register the OAuth App **before 2027-01-05** (token-expiry policy change, see ADR-0003).

## Open follow-ups (not blocking the PR)

- QA minor findings QA-A15..QA-A22 and D-024: DEV folds them into PoCs/ADRs; PO updates FR-04 (QA-A10), BR-17/FR-34, NFR-05, FR-06 and restore text before per-feature specs ([architecture review](qa/architecture-review-mvp.md)).
- BR-Q2 for archived repositories pending PoC-4.

## Blockers

None.

## Known limitations

- Board views are configured manually ([instructions](engineering/github-projects.md#views-manual-setup)).
- Agent path boundaries are enforced by instructions + orchestrator verification, not technically.
- `.claude/settings.json` permission rules and `gh` on PATH take effect only after a Claude Code restart.

## Key documents

- [CLAUDE.md](../CLAUDE.md) · [Workflow](engineering/development-workflow.md) · [Board integration](engineering/github-projects.md) · [Decisions](decisions.md)
- Product: [Vision (hypotheses)](product/vision.md) · [Discovery](product/discovery.md) · [Reference analysis](product/reference-analysis.md) · [MVP](product/mvp.md) · [Requirements](product/requirements.md) · [Business rules](product/business-rules.md)
- Architecture: [Proposal](architecture/mvp-architecture-proposal.md) · [ADRs](architecture/adr/) · [Test strategy](architecture/test-strategy.md) · [PoC plan](architecture/poc-plan.md)
- QA: [MVP spec review](qa/spec-review-mvp.md) · [Architecture review](qa/architecture-review-mvp.md) · [Learning log](learning/learning-log.md)
