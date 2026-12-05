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

## Technology preferences (not decisions)

Java 25, Picocli, Spring AI, Spring Boot (non-web, if justified), GraalVM Native Image, Maven, SQLite (if persistence is needed), GitHub REST API, JUnit, Mockito, GitHub Actions, MCP, OpenTelemetry (if appropriate for a CLI). **Status: Suggestion** — to be evaluated by DEV in the Architecture phase. No microservices, Kubernetes, HTTP servers, external databases or distributed infrastructure without concrete justification.
