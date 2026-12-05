# Reference Analysis

> Technical reference only: what existing tools offer for the owner's top pains and where the gaps are. No market or monetization analysis. Sources were read on 2026-12-05 (read-only; no operations run against real repositories). Facts about third-party tools are labeled **Observed** (read in their docs on that date). Everything else carries its own status label. Context: [discovery.md](discovery.md).

## 1. Bulk cleanup: list, select, change visibility, delete, local copy

| Capability | GitHub web UI | `gh` CLI | GitHub REST API |
|---|---|---|---|
| List own repositories | Yes, paginated, basic filters (type, language, sort) | `gh repo list` with filters `--visibility`, `--fork`/`--source`, `--archived`/`--no-archived`, `--language`, `--topic`, `--limit` (default 30). JSON fields include `name`, `description`, `visibility`, `isFork`, `isArchived`, `pushedAt`, `updatedAt`, `stargazerCount`, `diskUsage`, `licenseInfo` | `GET /user/repos` (paginated) |
| Interactive multi-select | No | No | No (not applicable) |
| Change visibility | One repository at a time, several confirmation steps | `gh repo edit <repo> --visibility private --accept-visibility-change-consequences`, one repository per call | `PATCH /repos/{owner}/{repo}` (`visibility`), one repository per call |
| Delete | One repository at a time. Settings → Danger Zone, typed confirmation | `gh repo delete <repo> [--yes]`. Needs the `delete_repo` scope (`gh auth refresh -s delete_repo`). Deleting a private non-fork repository also deletes its forks, which requires an extra confirmation or `--accept-cascading-deletion-of-private-forks` | `DELETE /repos/{owner}/{repo}`. Requires admin access. Classic/OAuth tokens need the `delete_repo` scope. One repository per call |
| Archive | Per repository | `gh repo archive` | `PATCH` with `archived: true` |
| Local copy | Download ZIP (default branch only) | `gh repo clone` (full git history) | Archive download endpoints (snapshot, no history) |
| Bulk operation | None | None built in. Requires shell scripting over `gh repo list` output | No bulk endpoints observed |

**Observed:** visibility changes have side effects (e.g. loss of stars/watchers, detached forks), which is why `gh` requires an explicit consequences flag.

### Gaps that justify RepOps (Hypothesis)

- **G-1** No built-in way to fetch all of one's repositories, show them as a selectable list with context (description, last push, README present, fork, stars) and apply one operation to the selection. This matches the owner's expected flow (B2-3) and the "recall what each project is" cost (B2-1).
- **G-2** Bulk operations today require writing scripts. The owner uses only the web UI (T-1), and scripts give no preview or confirmation by default.
- **G-3** No unified flow of preview → explicit confirmation → optional local clone → execution → per-repository result report (B2-6, B3-3).
- **G-4** Side effects such as the cascading deletion of private forks and visibility consequences are only surfaced as CLI flags or warnings. RepOps could make them explicit in the preview.

### What to reuse vs. avoid (Suggestion)

- Reuse as reference: `gh`'s explicit-consent pattern for dangerous actions (`--accept-visibility-change-consequences`, `--yes` ignored without an explicit target), and its JSON field set as a model for the selection-list metadata.
- Avoid: requiring users to compose shell pipelines, and silent non-interactive deletion without an explicit target list.
- Technical questions for DEV (not PO decisions): use the REST API directly vs. wrapping `gh`; token type and the minimal permissions for delete (classic `delete_repo` vs. a fine-grained equivalent, to be verified); rate limits for ~65+ repositories.

## 2. README quality reference: `steniowagner/mindCast`

**Observed** structure: title with one clickable preview screenshot; About this Project; Why?; Some Observations about this App; Installers; Functionalities (nested bullets); Getting Started (Prerequisites, Installing, Connecting the App with the Server, Running); Built With; Support tools; Contributing; License. Conversational tone, code blocks for commands and `.env`, no badges, no tables, links to external screenshots and video.

**Takeaways (Hypothesis):** the owner values a clear narrative (what / why), visible preview, concrete run instructions and a tech list. This matches the candidate sections in B3-6. Some elements (installers, external demo links, personal tone) cannot be derived from code. Under the accuracy expectation they must be omitted or asked from the user (B4-4).

## 3. README generators (references only)

| Tool | Observed | Relevance |
|---|---|---|
| `eli64s/readme-ai` (Python CLI, MIT) | Accepts a local path or a repository URL. Extracts dependencies, a directory tree (default depth 2) and a file-summary index as LLM context. Supports OpenAI, Anthropic, Gemini, Ollama (local) and an offline mode without an LLM. Styling options (badges, headers, emojis) | Reference for the analysis pipeline (structure + dependency extraction before the LLM) and for multi-provider + local support. Its template-like output with badges and emojis contrasts with the owner's "proportional, no clutter, no invented content" expectation (B3-6) |

Gap vs. owner expectations (Hypothesis): generic generators fill fixed sections. The owner expects proportional structure, no invented content, merging with an existing README, interactive questions for missing facts and publication via PR or commit.
