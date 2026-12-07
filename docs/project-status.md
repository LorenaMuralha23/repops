# Project Status

> Session recovery snapshot. Not a task tracker — task status lives on the [board](https://github.com/users/LorenaMuralha23/projects/14). Updated by the orchestrator at relevant transitions.

**Last updated:** 2026-12-07

| | |
|---|---|
| Phase | **MVP implementation** — UC-01 (#9) delivered; UC-02 (#10) in specification |
| Current objective | Write, review and approve the UC-02 spec (list owned repositories), then plan and implement it |
| Active Issue | #10 UC-02: List owned repositories |
| Repository | https://github.com/LorenaMuralha23/repops |
| Board | https://github.com/users/LorenaMuralha23/projects/14 |

## Delivered

- **#9 UC-01 Connect GitHub account** — Done (2026-12-07). `repops login` / `repops logout`, OS keyring credential, guard with token refresh, permission check and delete-permission upgrade (capabilities). Spec: [uc-01](specs/uc-01-connect-github-account.md); decisions D-039..D-045.

## Pending decisions

None.

## Open follow-ups

- #10 must re-verify FR-03, FR-32 and FR-33 end-to-end (D-040); #13/#14 likewise; #14 carries the AC-32b live upgrade.
- Execution spec (#12) must close QA-A29 and QA-A30 (D-038).
- CI (separate owner authorization): AC-31 real keychain on macOS/Linux, macOS child-process check of AC-29, translated-locale test on Linux (D-036), QA safeguard 2 live invalid-token `ls-remote` with owner approval (D-037).
- ADR-0009 tooling (GoReleaser, supply-chain controls) stays Proposed until CI exists (D-033).

## Blockers

None.

## Known limitations

- Validated on Windows only until CI exists.
- Board views are configured manually ([instructions](engineering/github-projects.md#views-manual-setup)).
- Agent path boundaries are enforced by instructions + orchestrator verification, not technically.

## Key documents

- [CLAUDE.md](../CLAUDE.md) · [Workflow](engineering/development-workflow.md) · [Board integration](engineering/github-projects.md) · [Decisions](decisions.md)
- Product: [Vision (hypotheses)](product/vision.md) · [Discovery](product/discovery.md) · [Reference analysis](product/reference-analysis.md) · [MVP](product/mvp.md) · [Requirements](product/requirements.md) · [Business rules](product/business-rules.md)
- Specs: [README](specs/README.md) · [UC-01](specs/uc-01-connect-github-account.md)
- Architecture: [Proposal](architecture/mvp-architecture-proposal.md) · [ADRs](architecture/adr/) · [Test strategy](architecture/test-strategy.md) · [PoC plan](architecture/poc-plan.md) · [UC-01 plan](architecture/plans/uc-01-implementation-plan.md)
- QA: [MVP spec review](qa/spec-review-mvp.md) · [Architecture review](qa/architecture-review-mvp.md) · [UC-01 spec review](qa/spec-review-uc-01.md) · UC-01 slice validations in `qa/` · [Learning log](learning/learning-log.md)
