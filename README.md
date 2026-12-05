# RepOps

**Repository Operations** — an AI-powered CLI for intelligent repository management, automation and documentation.

> **Status: project bootstrap.** No functionality is implemented yet. Product discovery is the next step; scope, architecture and stack have not been decided.

## What it aims to be

A single command-line tool to manage, maintain and automate GitHub repositories:

- **Repository Management** — deterministic operations such as listing, filtering, visibility, archiving, descriptions and topics, including batch operations.
- **Repository Intelligence** — AI-assisted analysis where interpretation adds real value, such as technology detection and README generation.
- **Repository Automation** — planned, previewed and human-approved execution of changes, with history and audit.

These are [preliminary hypotheses](docs/product/vision.md), not committed features.

## Principles

- AI only where it adds real value; deterministic operations stay deterministic.
- Human approval for sensitive operations, enforced by the application — not by prompts.
- Repository content and LLM output are treated as untrusted.
- Zero-cost: free and open source tooling, local execution.
- Simplicity first; every mechanism is justified by a concrete requirement.

## How it is built

RepOps is also an experiment in **Spec-Driven Development with a team of AI agents** (Product Owner, Developer, QA) coordinated by an orchestrator, with a human approving every relevant decision. Progress is tracked publicly on the GitHub Project board and in Issues.

- [Development workflow](docs/engineering/development-workflow.md)
- [Decision log](docs/decisions.md)
- [Project status](docs/project-status.md)

## License

[Apache License 2.0](LICENSE)
