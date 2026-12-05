# GitHub Projects Integration

The GitHub Project **"RepOps — Engineering Board"** is the source of truth for task status, owner agent, priority and backlog order. Issues hold descriptions, acceptance criteria, evidence and discussion. See [development-workflow.md](development-workflow.md) for status meanings and the tracking protocol.

## References

| Item | Value |
|---|---|
| Board | https://github.com/users/LorenaMuralha23/projects/14 |
| Owner | `LorenaMuralha23` (user) |
| Project number | `14` |
| Project node ID | `PVT_kwHOBcY8nc4BuwRP` |
| Linked repository | `LorenaMuralha23/repops` |

## Fields and option IDs

IDs are stable unless an option is renamed or recreated. If a command fails with an unknown ID, refresh with `gh project field-list 14 --owner LorenaMuralha23 --format json`.

| Field | Field ID | Options |
|---|---|---|
| Status | `PVTSSF_lAHOBcY8nc4BuwRPzhszNHs` | Backlog `9b6a677f` · In Specification `86ac5e3a` · Ready for Development `84d19d6e` · In Development `53841ba0` · In Review `bde0cec7` · In QA `79ad93b3` · Awaiting Human Approval `712c9970` · Done `d9fe722e` · Blocked `af5fdfb9` |
| Agent | `PVTSSF_lAHOBcY8nc4BuwRPzhszNO4` | PO `f623020d` · DEV `5d155332` · QA `89dac1d7` · ORCHESTRATOR `a49266dc` · HUMAN `fb1b8ee8` |
| Priority | `PVTSSF_lAHOBcY8nc4BuwRPzhszNP0` | Critical `f9fa0f21` · High `7eae5710` · Medium `fb49c6eb` · Low `8dd20d80` |
| Task Type | `PVTSSF_lAHOBcY8nc4BuwRPzhszNQw` | Feature `69e3cbe6` · Bug `0dd9ebbd` · Research `6d126655` · Architecture `60f8975f` · Documentation `d3a5d890` · Testing `2c6f622d` · Infrastructure `8fd28a58` · Chore `74ba8215` |
| Complexity | `PVTSSF_lAHOBcY8nc4BuwRPzhszNQ0` | XS `b5fb4550` · S `252f2965` · M `1da59709` · L `d82a3258` · XL `022e4a8b` |
| Phase | `PVTSSF_lAHOBcY8nc4BuwRPzhszNQ4` | Bootstrap `e302558d` · Discovery `4c1776d3` · Architecture `c10d1ada` · MVP `f0e1babc` · AI Integration `46a57bde` · Release `53ccd885` |

Deliberately **not** created: `Specification Reference` (link goes in the Issue body), `Blocker` (use `Blocked` status + comment), dependency field (use native Issue relationships "blocked by" / sub-issues).

## Common commands

Requires the `project` token scope (`gh auth status`).

```bash
# Board state (session recovery)
gh project item-list 14 --owner LorenaMuralha23 --format json --limit 100

# Create an Issue and add it to the board
gh issue create --repo LorenaMuralha23/repops --title "..." --body-file body.md
gh project item-add 14 --owner LorenaMuralha23 --url <issue-url> --format json --jq .id   # -> ITEM_ID

# Set a single-select field (status, agent, ...)
gh project item-edit --project-id PVT_kwHOBcY8nc4BuwRP --id <ITEM_ID> \
  --field-id <FIELD_ID> --single-select-option-id <OPTION_ID>

# Find the ITEM_ID of an Issue already on the board
gh project item-list 14 --owner LorenaMuralha23 --format json --limit 100 \
  --jq '.items[] | select(.content.number==<N>) | .id'

# Progress comment
gh issue comment <N> --repo LorenaMuralha23/repops --body-file comment.md
```

Before creating an Issue, search for duplicates: `gh issue list --repo LorenaMuralha23/repops --search "<keywords>" --state all`.

## Views (manual setup)

The Projects v2 public API does not support creating views, so they are configured in the web UI. Open the board → **New view** (or the view tab menu → *Duplicate* / *Rename*):

| View | Layout | Configuration |
|---|---|---|
| Engineering Board | Board | Column field: `Status`. Rename the default view to this name |
| Agent Board | Board | Column field: `Agent` |
| Product Backlog | Table | Show fields: Title, Status, Priority, Complexity, Task Type, Phase, Agent, Parent issue. Sort by `Priority` |
| Human Review | Table | Filter: `status:"Awaiting Human Approval"` |
| Bugs & Quality | Table | Filter: `"task type":Bug,Testing` or `agent:QA` |
| Roadmap | Roadmap | **Deferred** until real dates or milestones exist. No invented dates |

Save each view after changing it (the *Save changes* button).
