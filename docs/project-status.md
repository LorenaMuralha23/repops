# Project Status

> Session recovery snapshot. Not a task tracker — task status lives on the [board](https://github.com/users/LorenaMuralha23/projects/14). Updated by the orchestrator at relevant transitions.

**Last updated:** 2026-12-06

| | |
|---|---|
| Phase | **Architecture** — closing: PoCs done, decisions D-022..D-038 recorded, amendments PR open |
| Current objective | Merge the post-PoC amendments PR, close #8, then write per-feature specs starting with #9 |
| Active Issue | #8 Define MVP architecture and answer open technical questions |
| Repository | https://github.com/LorenaMuralha23/repops |
| Board | https://github.com/users/LorenaMuralha23/projects/14 |

## Pending decisions

- Review and merge of the post-PoC amendments PR (`docs/8-post-poc-amendments`).

## Open follow-ups

- Execution spec (#12) must close QA-A29 and QA-A30 (D-038).
- Implementation phase: QA safeguard 2 — live read-only invalid-token `ls-remote` on the machine account, command shown to the owner first (D-037); translated-locale test on Linux CI (D-036).
- ADR-0009 tooling (GoReleaser, supply-chain controls) stays Proposed until CI exists (D-033).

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
