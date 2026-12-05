# Learning Log

Concise record of engineering lessons and candidate topics for technical posts. Only real, demonstrated results are recorded here. Nothing is published automatically.

## Engineering notes

### 2026-12-05 — Bootstrap of an AI agent team with least privilege
- Claude Code subagents (`.claude/agents/*.md`) restrict **tools** per agent, not **paths**. Path boundaries (e.g. "PO writes only docs") rely on instructions plus orchestrator verification via `git diff`; enforcing them technically would require hooks.
- Subagents cannot delegate to other subagents, so all hand-offs pass through the orchestrator — which naturally supports sequential execution and human gates.
- Destructive git/gh commands are blocked by project-level `deny` rules in `.claude/settings.json`, and commits/pushes require confirmation via `ask` rules: a technical guardrail independent of prompts.
- The GitHub Projects v2 public API cannot create views; views are configured manually.

## Candidate post topics

- Spec-Driven Development with AI agents
- Least privilege for AI coding agents: tools, permission rules and their limits
- Integrating agents with GitHub Projects as an observable engineering board
- Human-in-the-loop as an application rule, not a prompt
