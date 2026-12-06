# PoC-4: GitHub Constraints (throwaway spike)

> **Throwaway, non-production code.** This folder exists only to produce evidence for
> [ADR-0005](../../docs/architecture/adr/0005-github-api-access.md), BR-Q2 (archived repositories) and
> [ADR-0006](../../docs/architecture/adr/0006-local-copy-system-git.md) outcome (e) (Issue
> [#8](https://github.com/LorenaMuralha23/repops/issues/8)). It is not part of the RepOps application. Do not
> import it, extend it, or copy it into production code without a new review.

Stdlib + system `git` (sizecheck only). The only module dependency is `zalando/go-keyring` (approved, D-025/D-028),
used to reuse the PoC-2 login (keyring service `repops-poc2`). `secret.go` and `store.go` are copied from
`spikes/poc3-local-copy`; `github.go`, `auth.go` and `gitenv.go` are adapted from it; `gitrun.go` is a reduced copy
of its git runner.

## Safety rules enforced in code

| Rule | Where |
|---|---|
| Account guard: `GET /user` must return `yeahOkLu23` before anything else; a wrong account deletes the stored token | `auth.go` (`guard`) |
| Token gate: the transport refuses every API call except `GET /user` unless the token (compared by SHA-256 digest) passed the guard in this process | `github.go` (`tokenGate`) |
| Repository allowlist: owner `yeahOkLu23` only; names `repops-e2e-poc3-k7m2q9` or `repops-e2e-poc4-<3-12 [a-z0-9]>`; new names (create, rename) only `repops-e2e-poc4-*` | `policy.go`, checked in the command layer (before the token is loaded) and in the transport (before connecting) |
| Endpoint allowlist: `GET /user`; `GET/PATCH/DELETE /repos/yeahOkLu23/<allowed>`; `GET /repositories/<id>`; `POST /user/repos` (private, `auto_init=false`, poc4 name). PATCH bodies must change exactly one of `visibility`, `archived`, `name`. No query strings, no escaped paths, no other host | `policy.go`, `github.go` |
| No redirect is ever followed (`CheckRedirect` → `http.ErrUseLastResponse`); a 3xx on a write is reported as "changed since preview", not re-sent | `github.go`, `api.go` |
| No retry: exactly one change request per command; an ambiguous result triggers one read-only BR-20 state check | `app.go` |
| `delete` refuses locally without the `delete_repo` scope | `app.go` |
| Tokens never printed; server text sanitized | `secret.go`, `sanitize` |

## Commands

`login`, `upgrade` (adds `delete_repo`), `whoami`, `state <name> [-id N]` (read), `create <new-name>`,
`archive <name>`, `unarchive <name>`, `visibility <name> public|private`, `rename <name> <new-name>`,
`delete <name> [-id N]`, `sizecheck <owner/repo> [-timeout 5m]` (anonymous, read-only), `leakcheck <path>...`,
`logout`. Writes revalidate first (GET; ADR-0005 item 4) unless `-no-revalidate` is given, which is used only to
probe GitHub's own answer to a write addressed to an old name.

## Offline tests (phase A)

```powershell
cd C:\Workspace\repops\spikes\poc4-github-constraints
$env:GOTOOLCHAIN = "local"
& "C:\Program Files\Go\bin\go.exe" test -count=1 ./...
& "C:\Program Files\Go\bin\go.exe" vet ./...
```

The tests use two `httptest` servers (OAuth and REST) as a fake GitHub. The fake's answers for old names (301 on
GET, 307 on PATCH/DELETE) and for archived repositories (403 "Repository was archived so is read-only.") are
**assumptions** that phase B must confirm or correct. The sizecheck timeout and interrupt tests use a local TLS
server that never answers. No call goes to github.com.

## Phase B (real GitHub, machine account only) — approved in D-031, run on 2026-12-06

Results and deviations (R2 already existed, so W1 was skipped; the archived contingency ran) are in
[poc-plan.md](../../docs/architecture/poc-plan.md#poc-4-results-phase-b). Approved operations, in order. R1 = `yeahOkLu23/repops-e2e-poc3-k7m2q9` (exists, private, 3 branches, 2 tags);
R2 = `yeahOkLu23/repops-e2e-poc4-arc5v1` (new, private, **empty**).

| # | Command | Request | Target | Expected |
|---|---|---|---|---|
| R0 | `state` | `GET /repos/...` | R1 | 200, private, not archived, not a fork; record the id |
| W1 | `create` | `POST /user/repos` | R2 | 201, private, empty |
| W2 | `visibility public` | `PATCH {"visibility":"public"}` | R2 | 200 (empty repository: only the name/description become public) |
| W3 | `visibility private` | `PATCH {"visibility":"private"}` | R2 | 200 |
| W4 | `archive` | `PATCH {"archived":true}` | R2 | 200 |
| W5 | `visibility public` | `PATCH {"visibility":"public"}` on archived R2 | R2 | **BR-Q2: unknown**; record status and message |
| W6 | `visibility private` (only if W5 = 200) | `PATCH {"visibility":"private"}` on archived R2 | R2 | BR-Q2: record |
| — | `upgrade` | device flow `repo delete_repo` | auth | scopes `[delete_repo, repo]` |
| W7 | `delete` | `DELETE` on archived R2, then GET by name and id | R2 | **BR-Q2: unknown**; expected 204, then 404/404 |
| W8 | `rename` | `PATCH {"name":"repops-e2e-poc4-k7m2q9"}` | R1 | 200 |
| R | `state` old name `-id` | `GET` old name, `GET /repositories/{id}` | R1 | **TQ-1:** 301 + Location (expected); id 200 |
| W9 | `visibility private -no-revalidate` | `PATCH {"visibility":"private"}` on the OLD name (same value: harmless if applied) | R1 | expected 307, not re-sent |
| W10 | `delete` old name (with revalidation) | `GET` old name → 301 → **no DELETE sent** | R1 | revalidation mismatch |
| W11 | `delete -no-revalidate` | `DELETE` on the OLD name | R1 | expected 307, not re-sent. If GitHub deletes instead (204), R1 is gone; that is recorded |
| W12 | `delete` new name | `DELETE`, then GET by name and id | R1 | 204, then 404/404 |
| S1–S2 | `sizecheck` | anonymous `git ls-remote`, `clone --bare`, `clone --mirror` | `octocat/Spoon-Knife`, `spf13/cobra` | sizes and `refs/pull/*` counts, or a timeout |
| C | `state` (both old and new names, R2) `-id` | GET only | R1, R2 | 404 everywhere: no test repository remains |

Contingencies (only if needed): if W5 is refused, `unarchive` → `visibility public` → `archive` → `visibility
private` on R2 to test the other direction; if W7 is refused, `unarchive` then `delete`.
