# Project Status

> Session recovery snapshot. Not a task tracker — task status lives on the [board](https://github.com/users/LorenaMuralha23/projects/14). Updated by the orchestrator at relevant transitions.

**Last updated:** 2026-12-09

| | |
|---|---|
| Phase | **MVP implementation** — UC-01 (#9), UC-02 (#10) and UC-03 (#11) delivered; UC-06 (#12) implemented (all six slices), awaiting owner approval |
| Current objective | Close #12 (owner approval), then #13 and #14 |
| Active Issue | #12 UC-06: Bulk execution safety and result report |
| Repository | https://github.com/LorenaMuralha23/repops |
| Board | https://github.com/users/LorenaMuralha23/projects/14 |

## Delivered

- **#9 UC-01 Connect GitHub account** — Done (2026-12-07). `repops login` / `repops logout`, OS keyring credential, guard with token refresh, permission check and delete-permission upgrade (capabilities). Spec: [uc-01](specs/uc-01-connect-github-account.md); decisions D-039..D-045.
- **#10 UC-02 List owned repositories** — Done (2026-12-07). `repops list` (GraphQL listing, page size 50, all-or-nothing output); AC-30 validated live on the machine account ([evidence](qa/live-ac-30-uc-02.md)). Spec: [uc-02](specs/uc-02-list-owned-repositories.md); decisions D-046..D-049.
- **#11 UC-03 Select repositories** — Done (2026-12-08). `repops select` (interactive view with name filter), delivered in five slices; AC-25 (manual) and AC-27 (live) evidence on [#11](https://github.com/LorenaMuralha23/repops/issues/11). Spec: [uc-03](specs/uc-03-select-repositories.md); plan: [uc-03](architecture/plans/uc-03-implementation-plan.md); decisions D-050..D-053. AC-26 and the macOS/Linux parts wait for CI.

## In progress

- **#12 UC-06 Bulk execution safety and result report** — spec approved (D-054): [uc-06](specs/uc-06-execution-safety-and-report.md); [QA review](qa/spec-review-uc-06.md). Implementation plan approved (D-056): [plan](architecture/plans/uc-06-implementation-plan.md). Slice 1 (foundations) implemented and QA-approved ([validation](qa/validation-uc-06-slice-1.md)); Slice 2 (executor without copy) implemented and QA-approved ([validation](qa/validation-uc-06-slice-2.md)); All six slices implemented and QA-approved ([slice 5](qa/validation-uc-06-slice-5.md), [slice 6](qa/validation-uc-06-slice-6.md)); slice 6 wires `runBatch` (signals, progress line, SIGPIPE, exit status, crash message on stderr, child-process tests on Windows). Interrupt notice rule: D-058. Owner items at the slice 6 gate: QA-V104 (extra stderr line when the report cannot be written; not in the spec) and QA-V107 (plan §6.7/§7.1 edits). There is still no production caller of `runBatch`; #13 and #14 add it and must re-verify: pass `Deps.GOOS`, the session and the earlier token; set `OnCredentials`; real copier contract (QA-V86, V87, V93); Unix child tests, SIGPIPE and `-race` in CI; a real closed pipe on Windows; the owner's real-terminal look at the report; declined confirmation gives exit 4. Closing #12 needs the owner's approval. QA-V94 is #50.

## Pending decisions

None.

## Open follow-ups

- #13/#14 must re-verify FR-03, FR-32 and FR-33 end-to-end (D-040); #14 carries the AC-32b live upgrade.
- #13/#14 confirmation prompt must discard input received before it is shown (UC-03 QA-S3-16, D-051), with a manual paste test, and decide Ctrl+C at confirmation consistently with D-050.
- MVP order after #12: #13, #14, then the terminal menu (#42, D-055). #40 (CI) and #41 (release) are in the Backlog; neither authorizes a pipeline or a release.
- CI (separate owner authorization): UC-03 AC-26 and Unix signal tests, AC-31 real keychain on macOS/Linux, macOS child-process check of AC-29, translated-locale test on Linux (D-036), QA safeguard 2 live invalid-token `ls-remote` with owner approval (D-037).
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
- Specs: [README](specs/README.md) · [UC-01](specs/uc-01-connect-github-account.md) · [UC-02](specs/uc-02-list-owned-repositories.md) · [UC-03](specs/uc-03-select-repositories.md) · [UC-06](specs/uc-06-execution-safety-and-report.md)
- Architecture: [Proposal](architecture/mvp-architecture-proposal.md) · [ADRs](architecture/adr/) · [Test strategy](architecture/test-strategy.md) · [PoC plan](architecture/poc-plan.md) · [UC-01 plan](architecture/plans/uc-01-implementation-plan.md) · [UC-02 plan](architecture/plans/uc-02-implementation-plan.md) · [UC-03 plan](architecture/plans/uc-03-implementation-plan.md) · [UC-06 plan](architecture/plans/uc-06-implementation-plan.md)
- QA: [MVP spec review](qa/spec-review-mvp.md) · [Architecture review](qa/architecture-review-mvp.md) · [UC-01 spec review](qa/spec-review-uc-01.md) · [UC-02 spec review](qa/spec-review-uc-02.md) · [UC-03 spec review](qa/spec-review-uc-03.md) · slice validations and live evidence in `qa/` · [Learning log](learning/learning-log.md)
