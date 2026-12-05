# Product Discovery

> Findings from discovery with the owner ([Issue #6](https://github.com/LorenaMuralha23/repops/issues/6)). Every item has a knowledge status label (see [CLAUDE.md](../../CLAUDE.md#knowledge-status-labels)). "Approved (context)" means a fact the owner stated about their situation. It is **not** an approved requirement or MVP scope. Vision hypotheses: [vision.md](vision.md).

## Owner profile and goals

| # | Statement | Status |
|---|---|---|
| O-1 | Backend developer, mainly experienced in Java, Spring Boot, Go, AWS, integrations, distributed systems and multi-agent architectures | Approved (context) |
| O-2 | Goals: solve real problems managing their own repositories; bring together operations now spread across tools and scripts; learn backend and AI engineering; build a professional-quality open source portfolio project | Approved (context) |
| O-3 | Learning is as important as delivery | Approved (context) |

## Block 1: Problems and current workflow (answered 2026-12-05)

### Repository landscape

| # | Statement | Status |
|---|---|---|
| F-1 | About 65 repositories, all in the personal account (no organizations mentioned) | Approved (context) |
| F-2 | About 8 are active. The rest are abandoned projects, studies and experiments, plus 1–2 forks | Approved (context) |
| F-3 | Many are small projects from childhood onward (courses, experiments, YouTube tutorials, tests such as a calculator or a clock). They had value once but now "pollute" the public profile | Approved (context) |

### Pain points and episodes

| # | Statement | Status |
|---|---|---|
| P-1 | The owner wants to delete many repositories or change their visibility. Doing it one by one in the web UI is slow and takes several steps per repository | Approved (context) |
| P-2 | The owner made unwanted repositories private by hand and said it cost "about 1h30 for each project" | Approved (context); clarified in B2-1 (≈15 min per repository) |
| P-3 | The owner started deleting repositories but keeps putting it off because of the effort. Less than 1/3 of the target has been deleted so far | Approved (context) |
| P-4 | Some finished projects have no decent README. Analyzing each project and writing a README by hand takes too much effort | Approved (context) |
| P-5 | The owner now writes a README when creating a project, but it often stays incomplete | Approved (context) |
| P-6 | Frequent maintenance tasks: change visibility, adjust description and topics, review or write READMEs, clean up old repositories, prepare repositories for the portfolio. They come up often but are usually not done because of the effort | Approved (context) |
| P-7 | **Biggest pain:** deleting or changing the visibility of several repositories at once, selected by name | Approved (context) |

### Current tools

| # | Statement | Status |
|---|---|---|
| T-1 | Only the GitHub web UI. No `gh` CLI, scripts or direct API use reported | Approved (context) |
| T-2 | Main irritation: handling repositories one at a time, with several steps per task (e.g. deleting a repository) | Approved (context) |

## Block 2: Selection, safety and README priority (answered 2026-12-05)

| # | Statement | Status |
|---|---|---|
| B2-1 | The 1h30 covered the whole batch of about 5–6 repositories (≈15 min each). The time went into confirmation clicks and into reviewing what each project was | Approved (context) |
| B2-2 | The owner's mental criteria for cleanup: old projects, abandoned projects, projects done only for learning | Approved (context) |
| B2-3 | Desired selection, in the owner's words: fetch the existing repositories, show them as a selection list, and let the user pick which ones the operation applies to | Approved (context); describes the expected behavior, not yet an approved requirement |
| B2-4 | A missing README "could be nice" as an indicator during selection | Approved (context) |
| B2-5 | Choosing between delete and make private: "the user decides". In the owner's case the reasons were old, outdated or half-abandoned projects | Approved (context) |
| B2-6 | What makes a bulk delete feel safe: seeing the exact list of affected repositories beforehand, plus an explicit confirmation such as "Are you sure you want to continue? This action is permanent." | Approved (context) |
| B2-7 | No regret episodes (accidental deletion or change) reported | Approved (context) |
| B2-8 | README pain rated 5/5 compared to bulk cleanup. Scope: all repositories | Approved (context) |
| B2-9 | The owner expects a ready-to-use README, and also says "the actual check stays with the user reading them one by one, there's no way around it" | Approved (context) |

## Block 3: Audience, preservation, README, AI usage (answered 2026-12-05)

### Audience, deletion and delivery

| # | Statement | Status |
|---|---|---|
| B3-1 | RepOps should work for anyone: installed and run on the user's own machine, against the user's own GitHub account | Approved (context) |
| B3-2 | Organizations and collaborations were not mentioned in the answer. They are not excluded, just not addressed | Approved (context) |
| B3-3 | Before deleting, offer both options: keep a local copy, or delete completely. The user decides | Approved (context) |
| B3-4 | An approved README is delivered either through a pull request the user approves on GitHub, or directly to the default branch. The user decides | Approved (context) |
| B3-5 | The owner accepts sending public and private repository content to an external AI service, provided the user explicitly consents in order to use the tool | Approved (context) |

### README expectations (B3-6)

**Status: Approved (context): owner expectations.** These are not approved requirements; the owner explicitly asked the PO to refine them before requirements and MVP scope are defined.

| Aspect | Expectation |
|---|---|
| Purpose | Technical documentation plus a professional presentation for developers, recruiters and contributors. A visitor quickly understands what the project is, the problem it solves, why it exists, its features, technologies (and why), how to install/configure/run it, its status and known limitations |
| Quality reference | README of `steniowagner/mindCast` on GitHub: organization, visual presentation, section split, project context. A reference, **not** a template |
| Candidate sections (each only when relevant) | Title, Preview, About, Motivation, Features, Project Status (incl. limitations), Getting Started, Usage, Built With (with purpose of each tech), Architecture, Testing, Contributing, License (existing only), Contact (only if provided). Badges, diagrams, tables when they add value, without clutter |
| Proportionality | Structure and depth follow each project's nature, complexity and maturity (study project → short; API → endpoints, env config; mobile → screenshots, install; CLI → commands, examples; complex → architecture, decisions, test strategy). "Consistency in quality, not in the number of sections" |
| Language | English by default. The user can choose another language (e.g. Portuguese) at generation time |
| Accuracy (owner: VERY important) | Based on real repository content (config, dependencies, source, tests, structure, existing docs). Never invent features, technologies, decisions, run instructions, test results, metrics, personal motivations, licenses, links, screenshots or demos. Never present planned features as implemented. When information can't be reliably identified: omit it or ask the user, depending on relevance |
| Existing READMEs | Use as context: preserve relevant content, flag possibly outdated parts, propose improvements without discarding content needlessly |
| Review | The user sees the generated README or the proposed changes before authorizing publication |
| Owner's summary | "An intelligent technical documentation assistant that understands each project individually and produces professional, contextualized, reliable, portfolio-ready READMEs" |

## Block 4: AI access, consent, README review, priority (answered 2026-12-05)

| # | Statement | Status |
|---|---|---|
| B4-1 | AI access: the user connects their own provider account (owner mentioned Grok and Claude, open to suggestions, unsure about GPT) to generate their own READMEs, possibly on a free tier with its limits. AI features require this connection. All other features work without it | Approved (context): owner expectation. Feasibility to be verified (H-13, Q-17) |
| B4-2 | Consent to send repository content to AI: once, at first setup | Approved (context); sufficiency to be reviewed (Q-18) |
| B4-3 | Unsatisfactory README: the user edits it manually or asks to regenerate with an instruction | Approved (context) |
| B4-4 | When information can't be identified reliably during README generation: ask the user at that moment | Approved (context) |
| B4-5 | First priority: bulk cleanup (delete / visibility change), "without a doubt" | Approved (context) |

**Discovery questioning: complete** (2026-12-05). Remaining low-priority gaps (Q-10, Q-11, Q-16) go to use-case validation. Reference analysis: [reference-analysis.md](reference-analysis.md). MVP proposal: [mvp.md](mvp.md).

## Inferences

| # | Statement | Status |
|---|---|---|
| H-1 | The main problem is the per-repository effort of bulk cleanup (clicks plus recalling what each project is), not a lack of features | Hypothesis, supported by B2-1 and P-3 |
| H-2 | Automatic criteria (activity, size, fork status) would identify cleanup targets | **Refuted as primary mechanism** (B2-2, B2-3): manual selection from a list. Metadata may help as indicators (H-6) |
| H-3 | Safety matters as much as speed for deletion | Hypothesis, largely confirmed: preview + explicit confirmation (B2-6), optional local copy (B3-3) |
| H-4 | README generation is the clearest candidate for AI value. Bulk delete and visibility changes are deterministic (D-009) | Hypothesis, reinforced by B3-6 |
| H-5 | Vision items with no reported pain so far: operation history, natural-language requests, general commit/PR automation beyond README delivery | Hypothesis (no discovery evidence yet) |
| H-6 | Showing per-repository indicators in the selection list (e.g. description, last update, README present) could cut review time | Hypothesis (Q-11) |
| H-7 | Bulk cleanup and README generation are both top priority. Order for the first version not decided | **Superseded** by B4-5 (bulk cleanup first) |
| H-8 | "Ready to use" and "user reads each one" fit together: no edits needed normally, but human review before publication | Hypothesis, supported by B3-6 (Review) and B3-4 |
| H-9 | The README expectations (B3-6) are the largest and riskiest scope item: proportional structure, multi-language output, no-hallucination guarantees, merging with existing READMEs. A first version may need a reduced subset | Hypothesis (to be challenged in MVP proposal) |
| H-10 | Since RepOps targets any user (B3-1) and the budget is zero (D-007), each user probably supplies their own AI access (own key or free-tier account). The provider choice belongs to DEV | Hypothesis (Q-12) |
| H-11 | Delete operations need a high-privilege GitHub credential for the user. This is a security consideration for the spec (least privilege, clear disclosure). Mechanism left to DEV | Hypothesis (security consideration) |
| H-12 | Archive was not raised again by the owner after two opportunities. It is likely low priority | Hypothesis |
| H-13 | Consumer chat subscriptions (e.g. Claude.ai, Grok in X, ChatGPT) generally do not grant API access to third-party tools. The realistic model is probably "bring your own API key" per provider. Free API tiers vary by provider and change over time: some providers have none, some do, and local runtimes are free but lower quality | Hypothesis, to be verified by DEV (Architecture). No provider chosen |
| H-14 | "Ask the user at that moment" (B4-4) makes README generation interactive. The CLI may need both interactive and non-interactive modes | Hypothesis (CLI design input for DEV) |

## Open questions

| # | Question | Status |
|---|---|---|
| Q-1 | Meaning of "1h30 for each project" | **Resolved** (B2-1) |
| Q-2 | How repositories are selected | **Resolved** (B2-3) |
| Q-3 | Backup/archive before deleting | **Resolved** for backup (B3-3). Archive: see Q-16 |
| Q-4 | Criterion for delete vs. private | **Resolved** (B2-5) |
| Q-5 | README priority vs. bulk operations | **Resolved** (B2-8) |
| Q-6 | Target audience | **Resolved** (B3-1) |
| Q-7 | What a "decent README" is | **Resolved** as owner expectations (B3-6); refinement into requirements pending |
| Q-8 | How a generated README is applied | **Partially resolved** (B3-4). What happens when the result is not good (edit, regenerate with instructions, discard) is still open: see Q-13 |
| Q-9 | Sending repository content to an AI provider | **Resolved** (B3-5), with consent. Granularity: see Q-15 |
| Q-10 | Organizations / collaborator repositories in scope? | Open question, low priority (not addressed in B3-2) |
| Q-11 | Which per-repository information helps during selection? | Open question (validate with use cases) |
| Q-12 | Who supplies and pays for AI access? | **Resolved** as expectation (B4-1): the user supplies their own. Local-only option not answered: open, low priority |
| Q-13 | What happens when a generated README is not good enough? | **Resolved** (B4-3, B4-4) |
| Q-14 | Which top pain comes first? | **Resolved** (B4-5): bulk cleanup |
| Q-15 | Consent granularity | **Resolved** (B4-2): once at setup |
| Q-16 | Is archiving needed at all? | Open question, low priority (H-12) |
| Q-17 | Feasibility of "connect your own account": which providers offer API access usable by a third-party CLI at zero cost to the project, and under what limits? | Open question for DEV (Architecture) |
| Q-18 | Is one-time consent at setup enough for any user's private repositories? How is it recorded, shown and revoked? | Open question for QA/spec review |
