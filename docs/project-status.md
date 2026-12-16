# Project Status

> Session recovery snapshot. Not a task tracker — task status lives on the [board](https://github.com/users/LorenaMuralha23/projects/14). Updated by the orchestrator at relevant transitions.

**Last updated:** 2026-12-10

| | |
|---|---|
| Phase | **MVP implementation** — UC-01 (#9), UC-02 (#10), UC-03 (#11), UC-06 (#12) and UC-04 (#13) delivered |
| Current objective | #14 (UC-05 bulk delete with optional local copy): spec approved (D-064), implementation plan approved (D-065); step zero (Windows git process spike) done and validated, D-066 recorded; slices 1 to 8 (port methods and adapter; the deletion operation; the UC-06 changes of D-064; the copier foundations; copy, verification and reference check; prompts and preview; command wiring; evidence preparation) done and QA-approved ([slice 1](qa/validation-uc-05-slice-1.md), [slice 2](qa/validation-uc-05-slice-2.md), [slice 3](qa/validation-uc-05-slice-3.md), [slice 4](qa/validation-uc-05-slice-4.md), [slice 5](qa/validation-uc-05-slice-5.md), [slice 6](qa/validation-uc-05-slice-6.md), [slice 7](qa/validation-uc-05-slice-7.md), [slice 8](qa/validation-uc-05-slice-8.md)); next: the owner's manual runs (AC-34, AC-35, [procedure](qa/manual-uc-05-ac-34-ac-35.md)) and the live run (AC-33, [preparation](qa/live-prep-uc-05-ac-33.md), exact operation list to be approved first; D-036 safeguard 2 separate approval); AC-36 waits for CI (#40); then the terminal menu (#42) |
| Active Issue | #14 UC-05 (step zero and slices 1 to 8 done; slices 1 to 8 merged; manual and live evidence next, owner-run) |
| Repository | https://github.com/LorenaMuralha23/repops |
| Board | https://github.com/users/LorenaMuralha23/projects/14 |

## Delivered

- **#9 UC-01 Connect GitHub account** — Done (2026-12-07). `repops login` / `repops logout`, OS keyring credential, guard with token refresh, permission check and delete-permission upgrade (capabilities). Spec: [uc-01](specs/uc-01-connect-github-account.md); decisions D-039..D-045.
- **#10 UC-02 List owned repositories** — Done (2026-12-07). `repops list` (GraphQL listing, page size 50, all-or-nothing output); AC-30 validated live on the machine account ([evidence](qa/live-ac-30-uc-02.md)). Spec: [uc-02](specs/uc-02-list-owned-repositories.md); decisions D-046..D-049.
- **#11 UC-03 Select repositories** — Done (2026-12-08). `repops select` (interactive view with name filter), delivered in five slices; AC-25 (manual) and AC-27 (live) evidence on [#11](https://github.com/LorenaMuralha23/repops/issues/11). Spec: [uc-03](specs/uc-03-select-repositories.md); plan: [uc-03](architecture/plans/uc-03-implementation-plan.md); decisions D-050..D-053. AC-26 and the macOS/Linux parts wait for CI.
- **#12 UC-06 Bulk execution safety and result report** — Done (2026-12-09), delivered in six slices. Spec: [uc-06](specs/uc-06-execution-safety-and-report.md) (D-054); plan: [uc-06](architecture/plans/uc-06-implementation-plan.md) (D-056); validations: [slice 1](qa/validation-uc-06-slice-1.md) .. [slice 6](qa/validation-uc-06-slice-6.md); decisions D-054..D-059. Verified at capability level only; there is still no production caller of `runBatch`: #13 and #14 add it and must re-verify the items in the slice 6 validation section 10 (call site with `Deps.GOOS`, session and earlier token; `OnCredentials`; real `Operation` and copier contract, QA-V86, V87, V93; Unix child tests, SIGPIPE and `-race` in CI; a real closed pipe; the owner's real-terminal look at the report; declined confirmation gives exit 4). QA-V94 is #50.
- **#13 UC-04 Change visibility in bulk** — Done (2026-12-10). `repops visibility` (public or private, typed confirmation, BR-07 warnings incl. Actions logs), delivered in a step zero and six slices on the UC-06 executor; the whole GitHub client is HTTP/1.1 only without connection reuse (D-10). Spec: [uc-04](specs/uc-04-change-visibility.md) (D-060, clarified D-061..D-063); plan: [uc-04](architecture/plans/uc-04-implementation-plan.md) (D-061); validations: [step zero](qa/validation-uc-04-step0.md), [slice 1](qa/validation-uc-04-slice-1.md) .. [slice 6](qa/validation-uc-04-slice-6.md). AC-24/AC-25 manual ([procedure](qa/manual-uc-04-ac-24-ac-25.md)) and AC-23 live ([procedure](qa/live-prep-uc-04-ac-23.md)) evidence on [#13](https://github.com/LorenaMuralha23/repops/issues/13); B3 not verified (allowed). AC-26 (Unix child tests, EPIPE, `-race`) waits for CI (#40). H-2 stays a Hypothesis.

## In progress

- #14 UC-05: spec [uc-05-delete-repositories.md](specs/uc-05-delete-repositories.md) **Approved (D-064)**, clarified by D-065 and D-066; implementation plan [uc-05](architecture/plans/uc-05-implementation-plan.md) **Approved (D-065)** after the [QA plan review](qa/plan-review-uc-05.md). Step zero (the Windows git process spike, `spikes/poc6-git-process/`) is done and validated by QA ([validation](qa/validation-uc-05-step0.md)); D-066 recorded the owner's decisions on it (Q-Z1 "Empty reply from server" as a network pattern, ADR-0006 7a amended; Q-Z2 manual tab-close step in slice 8; QA-Z5-3 restore-line limitation in the spec). Code complete in slices 1 to 8 (all merged). Next: the owner's manual runs (AC-34, AC-35) and the live run (AC-33); D-070 records the owner's slice 8 decisions; the exact live operation list and the D-036 safeguard 2 command line still need the owner's approval. The UC-06 changes approved by D-064 are implemented within #14's slices. Each live run (AC-33) still needs the exact operation list approved by the owner before it runs; the D-036 safeguard 2 stays a separate approval (D-037).

## Pending decisions

None.

## Open follow-ups

- #13/#14 must re-verify FR-03, FR-32 and FR-33 end-to-end (D-040); #14 carries the AC-32b live upgrade.
- #13/#14 confirmation prompt must discard input received before it is shown (UC-03 QA-S3-16, D-051), with a manual paste test, and decide Ctrl+C at confirmation consistently with D-050.
- MVP order after #12: #13, #14, then the terminal menu (#42, D-055). #40 (CI) and #41 (release) are in the Backlog; neither authorizes a pipeline or a release.
- CI (separate owner authorization): UC-03 AC-26 and Unix signal tests, AC-31 real keychain on macOS/Linux, macOS child-process check of AC-29, translated-locale test on Linux (D-036), QA safeguard 2 live invalid-token `ls-remote` with owner approval (D-037).
- ADR-0009 tooling (GoReleaser, supply-chain controls) stays Proposed until CI exists (D-033).
- Future spec item (D-065 Q-6, QA-P5-17): the residual risk that GitHub serves an empty reference list for a repository with content, so an empty copy would verify; a cross-check (for example the listing's `isEmpty` field) would be a UC-02 listing change. No change in #14.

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
- Specs: [README](specs/README.md) · [UC-01](specs/uc-01-connect-github-account.md) · [UC-02](specs/uc-02-list-owned-repositories.md) · [UC-03](specs/uc-03-select-repositories.md) · [UC-04](specs/uc-04-change-visibility.md) · [UC-05](specs/uc-05-delete-repositories.md) · [UC-06](specs/uc-06-execution-safety-and-report.md)
- Architecture: [Proposal](architecture/mvp-architecture-proposal.md) · [ADRs](architecture/adr/) · [Test strategy](architecture/test-strategy.md) · [PoC plan](architecture/poc-plan.md) · [UC-01 plan](architecture/plans/uc-01-implementation-plan.md) · [UC-02 plan](architecture/plans/uc-02-implementation-plan.md) · [UC-03 plan](architecture/plans/uc-03-implementation-plan.md) · [UC-06 plan](architecture/plans/uc-06-implementation-plan.md) · [UC-04 plan](architecture/plans/uc-04-implementation-plan.md) · [UC-05 plan](architecture/plans/uc-05-implementation-plan.md)
- QA: [MVP spec review](qa/spec-review-mvp.md) · [Architecture review](qa/architecture-review-mvp.md) · [UC-01 spec review](qa/spec-review-uc-01.md) · [UC-02 spec review](qa/spec-review-uc-02.md) · [UC-03 spec review](qa/spec-review-uc-03.md) · slice validations and live evidence in `qa/` · [Learning log](learning/learning-log.md)
