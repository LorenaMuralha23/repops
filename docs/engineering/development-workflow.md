# Development Workflow

RepOps follows **Spec-Driven Development (SDD)** with incremental delivery and continuous validation, executed by a team of AI subagents (PO, DEV, QA) coordinated by an orchestrator (the main Claude Code session) under human approval.

Status of this document: **Approved decision** (bootstrap, 2026-12-05). Changes require owner approval.

## Roles

| Role | Definition | Writes to |
|---|---|---|
| Owner (HUMAN) | Makes product/technical decisions, approves gates | — |
| Orchestrator | Coordinates agents, enforces gates, verifies reported work, keeps board and status in sync | `CLAUDE.md`, `docs/project-status.md`, `docs/decisions.md`, board |
| PO | Discovery, requirements, specs, backlog | `docs/` (product/specs), Issues, board |
| DEV | Architecture, ADRs, implementation, tests | code, `docs/architecture/`, board |
| QA | Spec review, test plans, validation, verdicts | `docs/qa/`, Issues, board |

Agents run **one at a time**. Subagents cannot delegate to each other; all hand-offs go through the orchestrator.

## Phases

### Discovery
1. PO investigates problems and goals with the owner (small question blocks).
2. PO analyzes reference tools.
3. PO identifies use cases and proposes MVP scope.
4. PO documents requirements and business rules.
5. QA reviews the specifications.
6. PO resolves gaps with the owner.
7. **Gate — owner approves specifications.**
8. PO organizes the approved backlog on the board.

### Architecture
1. DEV analyzes approved requirements and proposes alternatives.
2. DEV evaluates candidate technologies (cost, risk, trade-offs).
3. DEV builds proofs of concept **when approved**.
4. QA reviews testability and security.
5. **Gate — owner approves relevant decisions.**
6. DEV records ADRs; orchestrator updates project status.

### Implementation (per feature)
1. PO prepares the spec → QA reviews spec and acceptance criteria.
2. **Gate — owner approves the spec.** PO moves the task to `Ready for Development`.
3. DEV presents the implementation plan.
4. **Gate — owner authorizes implementation.** DEV moves to `In Development`.
5. DEV implements and runs technical tests, records changes, moves to `In Review` / hands to QA.
6. QA moves to `In QA` and validates independently. Rejected → back to DEV → re-validated.
7. QA moves approved work to `Awaiting Human Approval`.
8. **Gate — owner approves delivery.**
9. Orchestrator coordinates authorized versioning (commit/PR/merge).
10. PO updates docs and backlog; task is marked `Done`.

One approval may cover a clearly bounded set of related activities. Avoid redundant ceremonies.

## Board statuses

| Status | Meaning |
|---|---|
| Backlog | Identified, not yet prepared for execution |
| In Specification | PO is writing or refining the specification |
| Ready for Development | Specification reviewed and approved |
| In Development | DEV is implementing |
| In Review | Implementation finished, under technical review |
| In QA | QA is validating |
| Awaiting Human Approval | Waiting for an owner decision or approval |
| Done | Completed, validated and approved per its Definition of Done |
| Blocked | Cannot proceed (dependency, error or pending decision); reason in an Issue comment |

## Definition of Ready

**Features:** objective defined; spec approved; verifiable acceptance criteria; dependencies identified; relevant risks identified; on the board; implementation authorized.

**Non-code tasks (discovery, research, architecture, docs):** objective and expected output defined; scope boundaries stated; on the board.

## Definition of Done

**Features:** acceptance criteria met; implementation complete; relevant tests executed with real results recorded; QA validation recorded; blocking issues resolved; remaining limitations documented; docs updated; owner approved; changes versioned through the authorized flow; board updated.

**Non-code tasks:** expected output produced and versioned; open questions and limitations recorded; review by QA when the output is a spec; owner approved; board updated. No software tests are required for documentation-only work.

Coverage or quality metrics are not used as targets in isolation.

## Activity tracking

When an agent starts relevant work: identify the Issue → set `Agent` → set `Status` → post a short start comment → do the authorized work → post the actual result → update status → hand off or report a blocker.

Comment prefixes: `[PO]`, `[DEV]`, `[QA]`, `[ORCHESTRATOR]`. Format:

```markdown
**[DEV] Implementation completed**

Changes:
- ...

Validation:
- <actual command> → <actual result>

Next step: Independent QA validation.
```

Comments must describe real events only. Never post internal reasoning, full prompts, secrets or logs containing credentials. Comment at state transitions, not at every internal step.

## Agent summary

Every delegated task ends with:

```markdown
- Agent:
- Issue:
- Objective:
- Result:
- Files changed:
- Evidence:
- Limitations:
- Blockers:
- Recommended next action:
```

## Session recovery

At the start of each session the orchestrator:

1. Reads `CLAUDE.md` and `docs/project-status.md`.
2. Queries the board (`gh project item-list`, see [github-projects.md](github-projects.md)).
3. Identifies in-progress tasks and pending decisions.
4. Checks for uncommitted local changes (`git status`).
5. Flags inconsistencies between board, docs and local state.
6. Presents a concise summary to the owner.
7. Resumes only authorized activities. Never assumes a task is complete because the previous session ended.

## Sync failures

If a GitHub update fails: report it (never report success), keep the needed data locally (e.g. in `docs/project-status.md` under a temporary "Pending sync" note), reconcile remote state before retrying to avoid duplicate Issues, and remove the note once the update is confirmed.

## Versioning

Approved decision D-016. Bootstrap used a single approved initial commit on `main`; from then on:

| Topic | Rule |
|---|---|
| Branches | `main` is always stable. One short-lived branch per Issue: `<type>/<issue>-<slug>` (e.g. `docs/6-product-discovery`). No GitFlow |
| Commits | [Conventional Commits](https://www.conventionalcommits.org/) (`feat`, `fix`, `docs`, `chore`, `test`, `refactor`, ...), Issue referenced in the footer |
| Integration | PR to `main` with `Closes #N`; owner reviews and approves; squash merge |
| Protection | Branch protection on `main` (no direct or force push) to be enabled with the first PR, with owner approval |
| CI | Only once there is code to build and test |
| Releases | SemVer starting at `0.x`; manual tags and GitHub Releases once a usable MVP exists |

Every commit, push, PR, merge and release still requires explicit owner authorization.
