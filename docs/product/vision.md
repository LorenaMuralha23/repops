# Product Vision (Preliminary)

> **Status: Hypothesis.** Everything below is an initial product hypothesis written before discovery. Nothing here is an approved requirement or part of the MVP. Scope will be defined with the owner during discovery ([docs/project-status.md](../project-status.md)).

## Problem statement (to be validated)

Managing many GitHub repositories requires different tools, commands and ad-hoc scripts. Routine maintenance (visibility, archiving, descriptions, topics, documentation quality) is repetitive and scattered.

## Goal (approved)

A centralized CLI for repository management, maintenance and intelligent automation, initially integrated with GitHub, using AI only where interpretation, analysis or generation adds real value.

## Candidate capabilities (hypotheses)

### Repository Management — deterministic operations
- GitHub authentication
- Listing, searching and filtering repositories
- Visibility management
- Archiving
- Descriptions and topics
- Multi-repository selection and batch operations

### Repository Intelligence — AI-assisted analysis
- Project structure and content analysis
- Language, framework and technology detection
- Contextual README generation and updates
- Documentation problem detection
- Improvement suggestions
- Portfolio-oriented repository analysis

### Repository Automation — controlled execution
- Operation planning, preview and dry-run
- Human approval of sensitive operations
- Controlled execution of changes
- Commits, pushes and pull requests
- Operation history and audit
- Partial failure handling
- Possible natural-language requests interpreted by AI agents

## Fixed constraints

See [docs/decisions.md](../decisions.md) (CLI-only initial interface, GitHub first, zero budget, human approval for sensitive operations, AI only with real value).
