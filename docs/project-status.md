# Project Status

> Session recovery snapshot. Not a task tracker — task status lives on the [board](https://github.com/users/LorenaMuralha23/projects/14). Updated by the orchestrator at relevant transitions.

**Last updated:** 2026-12-10

| | |
|---|---|
| Phase | **MVP implementation** — UC-01 (#9), UC-02 (#10), UC-03 (#11) and UC-06 (#12) delivered; UC-04 (#13) spec approved (D-060) and implementation plan approved (D-061) |
| Current objective | #13 implementation per the plan: all six slices done; H-2 and B4 decided (D-063); remaining before closing: the owner's manual AC-24/AC-25 runs with the harness, then the approval of the exact AC-23 operation list (including the L8 keep-or-delete choice) and the live run; AC-26 waits for CI; then #14 |
| Active Issue | #13 UC-04: Change repository visibility in bulk |
| Repository | https://github.com/LorenaMuralha23/repops |
| Board | https://github.com/users/LorenaMuralha23/projects/14 |

## Delivered

- **#9 UC-01 Connect GitHub account** — Done (2026-12-07). `repops login` / `repops logout`, OS keyring credential, guard with token refresh, permission check and delete-permission upgrade (capabilities). Spec: [uc-01](specs/uc-01-connect-github-account.md); decisions D-039..D-045.
- **#10 UC-02 List owned repositories** — Done (2026-12-07). `repops list` (GraphQL listing, page size 50, all-or-nothing output); AC-30 validated live on the machine account ([evidence](qa/live-ac-30-uc-02.md)). Spec: [uc-02](specs/uc-02-list-owned-repositories.md); decisions D-046..D-049.
- **#11 UC-03 Select repositories** — Done (2026-12-08). `repops select` (interactive view with name filter), delivered in five slices; AC-25 (manual) and AC-27 (live) evidence on [#11](https://github.com/LorenaMuralha23/repops/issues/11). Spec: [uc-03](specs/uc-03-select-repositories.md); plan: [uc-03](architecture/plans/uc-03-implementation-plan.md); decisions D-050..D-053. AC-26 and the macOS/Linux parts wait for CI.

- **#12 UC-06 Bulk execution safety and result report** — Done (2026-12-09), delivered in six slices. Spec: [uc-06](specs/uc-06-execution-safety-and-report.md) (D-054); plan: [uc-06](architecture/plans/uc-06-implementation-plan.md) (D-056); validations: [slice 1](qa/validation-uc-06-slice-1.md) .. [slice 6](qa/validation-uc-06-slice-6.md); decisions D-054..D-059. Verified at capability level only; there is still no production caller of `runBatch`: #13 and #14 add it and must re-verify the items in the slice 6 validation section 10 (call site with `Deps.GOOS`, session and earlier token; `OnCredentials`; real `Operation` and copier contract, QA-V86, V87, V93; Unix child tests, SIGPIPE and `-race` in CI; a real closed pipe; the owner's real-terminal look at the report; declined confirmation gives exit 4). QA-V94 is #50.

## In progress

- **#13 UC-04 Change visibility in bulk** — spec approved (D-060): [uc-04](specs/uc-04-change-visibility.md); [QA review](qa/spec-review-uc-04.md). BR-07 amended (Actions logs). Plan approved (D-061): [plan](architecture/plans/uc-04-implementation-plan.md); [QA plan review](qa/plan-review-uc-04.md); six slices, one PR each, with the standing commit and PR authorization only after QA approves each slice (merges stay with the owner); spec clarifications SI-1..SI-5 written into the spec. Step zero (Windows console spike) is done and recorded in plan §9.0.1 ([QA validation](qa/validation-uc-04-step0.md); owner approvals D-062; the plan stays Approved, D-061). Slice 1 (whole-client HTTP/1.1 transport, D-4) is implemented and QA-approved ([validation](qa/validation-uc-04-slice-1.md)); it covers the five existing methods, and slice 2 extends the tests to the seven-method set (QA carry-forward C1..C8). Slice 2 (port `RepositoryGateway`, adapter, allowlist pattern, fake; ADR-0002 item 2 amended) is implemented and QA-approved ([validation](qa/validation-uc-04-slice-2.md)); QA-U2-1..U2-9 are non-blocking and carried to slice 3. Slice 3 (the visibility `Operation` in `core/visibility`; ADR-0002 item 1 amended) is implemented and QA-approved ([validation](qa/validation-uc-04-slice-3.md)); QA-U3-1..U3-8 are non-blocking and ride with slices 4 and 5 (ADR-0005 label fix in slice 5). Slice 4 (prompts and preview, functions only, no command yet) is implemented and QA-approved ([validation](qa/validation-uc-04-slice-4.md)); QA-U4-1..U4-9 are non-blocking and ride with slice 5 or later. Next: slice 5 (command wiring), which needs the owner's go-ahead to start; the manual AC-12 and AC-24 runs are the owner's once the command exists. Slice 5 (the `repops visibility` command wiring) is implemented and QA-approved ([validation](qa/validation-uc-04-slice-5.md)); QA-U5-1..U5-8 are non-blocking. Slice 6 (env-gated manual harness with a fake GitHub, Ctrl+Break and closed-stderr child tests, owner procedure [manual-uc-04-ac-24-ac-25](qa/manual-uc-04-ac-24-ac-25.md), live preparation [live-prep-uc-04-ac-23](qa/live-prep-uc-04-ac-23.md), not approved) is implemented and QA-approved after one fix ([validation](qa/validation-uc-04-slice-6.md)). H-2 (QA-U6-2) and the B4 replacement (QA-U6-5) are decided (D-063) and written into the spec and the live preparation. Before #13 can close: the owner runs AC-24/AC-25 with the harness, then approves the exact AC-23 operation list (including the L8 keep-or-delete choice) and does the live run; AC-26 waits for CI. Do not run `repops visibility` against a real account outside the approved live run. Live runs (AC-23, steps L0..L3 and L5..L8, run by the owner) each need the exact operation list approved first. D-059 records the owner's approvals at the UC-06 slice 6 gate.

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
- Specs: [README](specs/README.md) · [UC-01](specs/uc-01-connect-github-account.md) · [UC-02](specs/uc-02-list-owned-repositories.md) · [UC-03](specs/uc-03-select-repositories.md) · [UC-04](specs/uc-04-change-visibility.md) · [UC-06](specs/uc-06-execution-safety-and-report.md)
- Architecture: [Proposal](architecture/mvp-architecture-proposal.md) · [ADRs](architecture/adr/) · [Test strategy](architecture/test-strategy.md) · [PoC plan](architecture/poc-plan.md) · [UC-01 plan](architecture/plans/uc-01-implementation-plan.md) · [UC-02 plan](architecture/plans/uc-02-implementation-plan.md) · [UC-03 plan](architecture/plans/uc-03-implementation-plan.md) · [UC-06 plan](architecture/plans/uc-06-implementation-plan.md) · [UC-04 plan](architecture/plans/uc-04-implementation-plan.md)
- QA: [MVP spec review](qa/spec-review-mvp.md) · [Architecture review](qa/architecture-review-mvp.md) · [UC-01 spec review](qa/spec-review-uc-01.md) · [UC-02 spec review](qa/spec-review-uc-02.md) · [UC-03 spec review](qa/spec-review-uc-03.md) · slice validations and live evidence in `qa/` · [Learning log](learning/learning-log.md)
