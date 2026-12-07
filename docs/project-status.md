# Project Status

> Session recovery snapshot. Not a task tracker — task status lives on the [board](https://github.com/users/LorenaMuralha23/projects/14). Updated by the orchestrator at relevant transitions.

**Last updated:** 2026-12-07

| | |
|---|---|
| Phase | **MVP implementation** — UC-01 (#9) and UC-02 (#10) delivered; UC-03 (#11) spec and implementation plan approved |
| Current objective | Implement UC-03 (interactive selection with name filter) in 5 slices per the approved plan (D-052) |
| Active Issue | #11 UC-03: Select repositories interactively with name filter |
| Repository | https://github.com/LorenaMuralha23/repops |
| Board | https://github.com/users/LorenaMuralha23/projects/14 |

## Delivered

- **#9 UC-01 Connect GitHub account** — Done (2026-12-07). `repops login` / `repops logout`, OS keyring credential, guard with token refresh, permission check and delete-permission upgrade (capabilities). Spec: [uc-01](specs/uc-01-connect-github-account.md); decisions D-039..D-045.
- **#10 UC-02 List owned repositories** — Done (2026-12-07). `repops list` (GraphQL listing, page size 50, all-or-nothing output); AC-30 validated live on the machine account ([evidence](qa/live-ac-30-uc-02.md)). Spec: [uc-02](specs/uc-02-list-owned-repositories.md); decisions D-046..D-049.

## In progress

- **#11 UC-03 Select repositories** — spec approved (D-050, D-051): [uc-03](specs/uc-03-select-repositories.md); implementation plan approved (D-052): [plan](architecture/plans/uc-03-implementation-plan.md). Next: slice 1 (selection core, no new dependencies). New dependencies arrive in slice 2 (D-1), with a pinned local `govulncheck` run before it merges (D-14).

## Pending decisions

None.

## Open follow-ups

- #13/#14 must re-verify FR-03, FR-32 and FR-33 end-to-end (D-040); #14 carries the AC-32b live upgrade.
- #13/#14 confirmation prompt must discard input received before it is shown (UC-03 QA-S3-16, D-051), with a manual paste test, and decide Ctrl+C at confirmation consistently with D-050.
- UC-03 AC-25 is a **manual** AC (D-050): the owner records the run on #11.
- Execution spec (#12) must close QA-A29 and QA-A30 (D-038).
- CI (separate owner authorization): AC-31 real keychain on macOS/Linux, macOS child-process check of AC-29, translated-locale test on Linux (D-036), QA safeguard 2 live invalid-token `ls-remote` with owner approval (D-037).
- ADR-0009 tooling (GoReleaser, supply-chain controls) stays Proposed until CI exists (D-033).

## Blockers

None.

## Known limitations

- Validated on Windows only until CI exists.
- `repops list`: FR-07 and FR-05 at ≥150 repositories verified offline only (D-046).
- Board views are configured manually ([instructions](engineering/github-projects.md#views-manual-setup)).
- Agent path boundaries are enforced by instructions + orchestrator verification, not technically.

## Key documents

- [CLAUDE.md](../CLAUDE.md) · [Workflow](engineering/development-workflow.md) · [Board integration](engineering/github-projects.md) · [Decisions](decisions.md)
- Product: [Vision (hypotheses)](product/vision.md) · [Discovery](product/discovery.md) · [Reference analysis](product/reference-analysis.md) · [MVP](product/mvp.md) · [Requirements](product/requirements.md) · [Business rules](product/business-rules.md)
- Specs: [README](specs/README.md) · [UC-01](specs/uc-01-connect-github-account.md) · [UC-02](specs/uc-02-list-owned-repositories.md) · [UC-03](specs/uc-03-select-repositories.md)
- Architecture: [Proposal](architecture/mvp-architecture-proposal.md) · [ADRs](architecture/adr/) · [Test strategy](architecture/test-strategy.md) · [PoC plan](architecture/poc-plan.md) · [UC-01 plan](architecture/plans/uc-01-implementation-plan.md) · [UC-02 plan](architecture/plans/uc-02-implementation-plan.md) · [UC-03 plan](architecture/plans/uc-03-implementation-plan.md)
- QA: [MVP spec review](qa/spec-review-mvp.md) · [Architecture review](qa/architecture-review-mvp.md) · [UC-01 spec review](qa/spec-review-uc-01.md) · [UC-02 spec review](qa/spec-review-uc-02.md) · [UC-03 spec review](qa/spec-review-uc-03.md) · slice validations and live evidence in `qa/` · [Learning log](learning/learning-log.md)
