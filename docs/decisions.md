# Decision Log

Approved decisions only. Architecture decisions with significant trade-offs get a dedicated ADR in `docs/architecture/adr/` and are referenced here. Hypotheses and open questions do **not** belong in this file.

| ID | Date | Decision | Context / rationale |
|---|---|---|---|
| D-001 | 2026-12-05 | Project name: **RepOps** (Repository Operations) | Owner decision |
| D-002 | 2026-12-05 | Personal, educational, portfolio, open source project with no commercial goals | Owner decision |
| D-003 | 2026-12-05 | Initial interface is **CLI only**; a web UI is out of initial scope | Owner decision |
| D-004 | 2026-12-05 | Initial integration with **GitHub** | Owner decision |
| D-005 | 2026-12-05 | Incremental development using **Spec-Driven Development**, with an AI agent team (PO, DEV, QA) and an orchestrator | Owner decision; see [development-workflow.md](engineering/development-workflow.md) |
| D-006 | 2026-12-05 | GitHub Projects + GitHub Issues are the official tracking tools | Owner decision; see [github-projects.md](engineering/github-projects.md) |
| D-007 | 2026-12-05 | Additional budget is **R$ 0**: free/open source tools, local execution, no billing, no automatic fallback to paid services | Owner decision. Claude/ChatGPT subscriptions are outside the budget and do **not** imply free API access |
| D-008 | 2026-12-05 | Human approval required for relevant decisions and sensitive operations; authorization enforced by application rules, not only prompts | Owner decision |
| D-009 | 2026-12-05 | AI is used only when it adds real value; deterministic operations must not depend on an LLM | Owner decision |
| D-010 | 2026-12-05 | Business rules must stay independent of the CLI; avoid abstractions for features that do not exist yet | Owner decision; concrete architecture pending (Architecture phase) |
| D-011 | 2026-12-05 | Versioned content in English; communication with the owner in Brazilian Portuguese | Owner decision |
| D-012 | 2026-12-05 | License: **Apache-2.0** | Permissive, explicit patent grant, standard in the Java/Spring ecosystem |
| D-013 | 2026-12-05 | Repository `LorenaMuralha23/repops`, public, default branch `main` | Bootstrap plan approved by owner |
| D-014 | 2026-12-05 | Board custom fields: Agent, Priority, Task Type, Complexity, Phase. No `Specification Reference` field (link lives in the Issue body), no `Blocker` field (`Blocked` status + comment), dependencies via native Issue relationships | Avoid redundant fields; bootstrap plan approved |
| D-015 | 2026-12-05 | Board "RepOps — Engineering Board" is **public** | Consistent with the open source repository and portfolio goals; board holds no sensitive content |
| D-016 | 2026-12-05 | Versioning strategy: trunk-based with short-lived branches per Issue, Conventional Commits, PRs with squash merge, SemVer from `0.x` | Simple flow for a personal project; no GitFlow. Details in [development-workflow.md](engineering/development-workflow.md#versioning) |
| D-017 | 2026-12-05 | **MVP scope approved:** bulk cleanup, UC-01..UC-06 of [mvp.md](product/mvp.md). Increment 2: reduced README generation (UC-07..UC-09). Bulk description/topics and archiving deferred until after increment 2 | Owner's top pain, deterministic, no AI dependency (discovery B4-5) |
| D-018 | 2026-12-05 | MVP rules decided by owner: visibility change in **both directions**; a failure in one repository does **not** stop the batch; the keep-local-copy choice applies to the **whole batch** with a user-chosen folder; **name filter** in the selection list | Owner answers to OQ-1..OQ-4 |
| D-019 | 2026-12-05 | MVP rules decided by owner after QA spec review: **typed confirmation** (type the number of affected repositories) for delete and make-public, simple yes/no (default no) for make-private; local copy contains **all branches and tags**; delete permission requested **only on first use** of delete (feasibility to be verified by DEV); if the credential is rejected mid-batch, **stop starting new operations** and report the rest as not executed; supported OS: **Windows, macOS and Linux**; **interactive mode only**; **logout** included; "has README" indicator included **only if** DEV confirms no significant extra API cost; CLI messages in **English only** | Owner answers to QA-02/BR-Q3, RQ-4, QA-07, QA-12, RQ-1, RQ-2, RQ-3, RQ-5, RQ-6 ([spec review](qa/spec-review-mvp.md)) |
| D-020 | 2026-12-05 | If GitHub's **rate limit** is hit mid-batch, **stop starting new operations** (same as a rejected credential); remaining repositories are reported as not executed, with the reset time when available | Owner answer to BR-Q5; subsequent requests would fail the same way |
| D-021 | 2026-12-05 | **MVP requirements and business rules approved:** [requirements.md](product/requirements.md) (FR-01..FR-40, NFR-01..NFR-12) and [business-rules.md](product/business-rules.md) (BR-01..BR-21). Open technical questions (TQ-1..TQ-4, BR-Q1, BR-Q2, README-indicator cost) go to DEV at the start of Architecture; any outcome that changes product behavior returns to the owner | QA verdict "Approved with changes (minor only)", fixes applied ([spec review](qa/spec-review-mvp.md)) |

## Technology preferences (not decisions)

Java 25, Picocli, Spring AI, Spring Boot (non-web, if justified), GraalVM Native Image, Maven, SQLite (if persistence is needed), GitHub REST API, JUnit, Mockito, GitHub Actions, MCP, OpenTelemetry (if appropriate for a CLI). **Status: Suggestion** — to be evaluated by DEV in the Architecture phase. No microservices, Kubernetes, HTTP servers, external databases or distributed infrastructure without concrete justification.
