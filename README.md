# RepOps

**Repository Operations** — an AI-powered CLI for intelligent repository management, automation and documentation.

> **Status: early development.** The MVP scope (bulk repository cleanup) and the architecture (Go CLI) are approved; the first feature is being built. So far you can connect and disconnect a GitHub account (`repops login`, `repops logout`), list the repositories you own (`repops list`), choose some interactively (`repops select`) and make selected repositories public or private (`repops visibility`) — see [Development](#development) and the [project status](docs/project-status.md).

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

## Development

> **Status: in development.** Connecting a GitHub account ([#9](https://github.com/LorenaMuralha23/repops/issues/9)), listing owned repositories ([#10](https://github.com/LorenaMuralha23/repops/issues/10)) and interactive selection ([#11](https://github.com/LorenaMuralha23/repops/issues/11)) are done; bulk execution safety ([#12](https://github.com/LorenaMuralha23/repops/issues/12)) and changing visibility in bulk ([#13](https://github.com/LorenaMuralha23/repops/issues/13)) are done; bulk delete with an optional local copy ([#14](https://github.com/LorenaMuralha23/repops/issues/14)) is built and awaits its validation (`repops delete`, below).
>
> - `repops login` connects RepOps to your GitHub account with GitHub's device flow. It asks for the `repo` permission, which grants full access to all your public and private repositories. You approve the access on GitHub's own page (`https://github.com/login/device`) with the code RepOps shows. Only enter codes that you started yourself in RepOps. Press Ctrl+C while it waits to cancel; nothing is saved. If you are already connected, it says so and changes nothing.
> - `repops logout` removes the stored GitHub credential from the system keychain, offline.
> - `repops list` lists every repository you own: public and private, forks and archived ones included (not organization repositories, and not repositories where you are only a collaborator). It takes no flags. Each repository is one line with its name, visibility, `fork: yes/no`, `archived: yes/no`, `README: yes/no` (a file named `README` or `README.<extension>` at the root of the default branch), the date of the last push in your local time zone (or `never pushed`) and the description (or `no description`); then an empty line and the total. Repositories are sorted by name. An account with none shows `no repositories found`. It reads every page from GitHub before showing anything: if any page fails (network, rate limit, access restricted, credential rejected, unexpected response, Ctrl+C), it shows the reason on stderr and **no list**, because the list would be incomplete, and exits with `1`. It changes nothing on GitHub and needs the `repo` permission.
> - `repops select` reads the same complete list as `repops list` and opens an interactive view where you choose repositories: type to filter by name, Space to select or unselect, Enter to continue; then it prints the names you selected and their count. It takes no flags, needs an interactive terminal (standard input and output must not be redirected), changes nothing on GitHub, and needs the `repo` permission. Esc (with an empty filter) or Ctrl+C cancels with exit code `4`.
> - `repops visibility` changes the visibility of repositories you own, to public or to private, in bulk. It takes no flags. It reads the same complete list as `repops select` and opens the same view; after you continue it asks "public or private", shows a preview (the repositories it will change, the ones it will skip with the reason: already in the target, fork, archived; and warnings about the consequences), and changes nothing until you confirm: for public, type the number of repositories that will change; for private, type `y` or `yes`. At the confirmation, any other answer, Ctrl+C or end of input cancels with exit code `4` and nothing is changed; at the public-or-private question a mistyped answer is asked again, and an empty answer, Ctrl+C or end of input cancels the same way. If nothing selected can be changed, it says so and asks nothing (exit `0`). After you confirm, it checks each repository again just before changing it, changes them one at a time (about one per second, never retrying a change), shows one progress line per repository on stderr and ends with a report on stdout; the exit code is `0` (all succeeded or skipped), `3` (some succeeded, some did not) or `1`. It needs an interactive terminal and the `repo` permission; it never asks for the permission to delete. Making a repository public cannot be undone: forks, clones and caches made while it was public remain.
> - `repops delete` deletes repositories you own, in bulk, optionally keeping a local copy of each first. It takes no flags. It reads the same complete list as `repops select` and opens the same view; after you continue it asks `copy` or `nocopy` (there is no default). With `copy` it also asks for a destination folder, checks that the folder can be used (it creates and removes a check entry in it, or the missing last folder) and that `git` 2.32 or later is installed, and keeps each repository as a **bare clone** of its git data (branches and tags only, not issues, pull requests, releases, wiki, settings, Git LFS or submodule contents) in `<folder>/<name>`; a repository is deleted only after its copy is verified against GitHub, and a copy that fails is never deleted. It then shows a preview (every repository in full, the warnings, including that deleting a private repository also deletes its forks) and asks you to **type the number of repositories to delete**. This action is permanent and cannot be undone by RepOps. Any other answer, Ctrl+C or end of input cancels with exit code `4`, and nothing is changed or created. After you confirm, it checks each repository again just before deleting it, deletes them one at a time (about one per second, never retrying a deletion), shows one progress line per repository on stderr and ends with a report on stdout that lists each copy path and the commands to restore and re-publish it; the exit code is `0`, `3` or `1` as for `repops visibility`. Deleting needs the `delete_repo` permission in addition to `repo`: the first time, RepOps asks GitHub for it with a device code, before the list; it stays granted until you revoke the "RepOps" app at https://github.com/settings/applications. It needs an interactive terminal and `git` only for `copy`.
>
> GitHub access tokens expire after about 8 hours. When less than 1 hour is left, RepOps silently renews the token with its refresh token and saves the new pair in the keychain before using it (`repops login` does this too when it checks an existing connection). If GitHub renewed the token but the keychain could not save it, the stored credential no longer works and RepOps asks you to connect again.
>
> `repops list` runs the connection check and the `repo` permission check first. `repops visibility` runs the same checks. `repops delete` runs them too, and when the stored credential has `repo` but not `delete_repo` it first asks for the `delete_repo` permission (once, before the list), as described below.
>
> **`repops list` limitations.** The list is a snapshot: repositories created, deleted or renamed while it is being read may be missing or appear under their old name. Long names and descriptions are never truncated, so lines may wrap on narrow terminals, and wide characters (for example CJK) may misalign the columns. Control and invisible formatting characters in names and descriptions are shown as visible escapes such as `\x1b` or `\u200d` (so emoji joined with U+200D show an escape). A repository whose root GitHub cannot return within its limits makes every listing fail. Validated on Windows only so far ([spec §10](docs/specs/uc-02-list-owned-repositories.md)).
>
> **`repops visibility` limitations.** Validated on Windows only: offline (fakes and a local TLS stub), by the owner in three real Windows terminals (paste, Ctrl+C and Ctrl+Z at the two prompts, interrupt, report look), and live on a test account (visibility changed both ways, checked independently); evidence on [#13](https://github.com/LorenaMuralha23/repops/issues/13). macOS and Linux are compiled and vetted only. Clearing text typed ahead of a prompt is best effort: input that arrives after RepOps clears it and before you have read the prompt is taken as the answer (a known, accepted window). Repositories whose listed visibility is neither public nor private (for example `internal`) are shown and then fail at the re-check, without being changed. The state of the repositories after a run is what GitHub shows; the report says `unknown` ("verify on GitHub") when a change request may have gone through but could not be confirmed ([spec](docs/specs/uc-04-change-visibility.md)).
>
> **`repops delete` limitations.** Built in slice 7 of [#14](https://github.com/LorenaMuralha23/repops/issues/14); validated offline on Windows only so far (fakes, a local TLS stub and a local `git http-backend`, loopback only); the live run on a test account and the manual terminal steps are still to come, and macOS and Linux are compiled and vetted only. The network allowlist of the GitHub adapter now also allows `DELETE /repos/{owner}/{repo}` and `GET /repositories/{id}` (the state check after an ambiguous deletion; this endpoint is not in GitHub's documentation), and nothing else new ([spec](docs/specs/uc-05-delete-repositories.md), [ADR-0005](docs/architecture/adr/0005-github-api-access.md)). A copy has no issues, pull requests, releases, wiki or settings, and verification compares branches and tags only. If RepOps is killed during a copy, a `.repops-incomplete` folder may remain and RepOps never reuses or deletes it. On Windows RepOps puts itself in a job object when it starts, so the system ends the git processes it started when RepOps ends, even if it is killed (new in slice 8, validated offline on Windows only (QA, slice 8)). It is best effort: if it cannot be set up, a hard kill of RepOps (for example `taskkill /F`) in the short moment between the creation of a git process and its assignment to its own job can leave a suspended git; on Linux and macOS a SIGKILL of RepOps leaves its git processes. A git process that remains keeps the token in its environment until it ends (known limitation, [spec section 10](docs/specs/uc-05-delete-repositories.md)). Its error texts for a failed copy can carry the operating system's own message.

Requirements: Go 1.27.4 or later ([ADR-0001](docs/architecture/adr/0001-language-and-runtime.md)). Third-party dependencies: [`zalando/go-keyring`](https://github.com/zalando/go-keyring) for the system keychain ([ADR-0004](docs/architecture/adr/0004-credential-storage.md), D-041), and [Bubble Tea v2](https://github.com/charmbracelet/bubbletea) with `charmbracelet/x/ansi` and `x/term` for the interactive selection screen ([ADR-0007](docs/architecture/adr/0007-interactive-selection-ui.md), D-052); exact versions are pinned in `go.mod`/`go.sum`. On Linux, RepOps needs a Secret Service (GNOME Keyring or KWallet); it never stores credentials in files.

From the repository root:

```sh
go build -o repops.exe ./cmd/repops   # build the binary (use -o repops on macOS/Linux; binaries are git-ignored)
go test ./...                          # run the tests
go vet ./...                           # static checks
gofmt -l .                             # list unformatted files (should print nothing)
```

The real OS keychain is tested only on request, with a temporary `repops-test-*` entry that the test removes (validated on Windows; macOS and Linux need CI):

```sh
go test -tags keychain ./internal/adapters/keychain/
```

The credential is stored as one keychain entry: service `repops`, account `github.com` (on Windows, the generic credential `repops:github.com`).

**Network and proxies.** RepOps talks only to `https://github.com/login/device/code`, `https://github.com/login/oauth/access_token`, `https://api.github.com/user` and `https://api.github.com/graphql` (read-only listing queries) and `GET` and `PATCH` on `https://api.github.com/repos/{owner}/{repo}` (the re-check and the visibility change), uses HTTP/1.1 only and opens a new connection for every request (so a change request cannot be sent twice on its own), never follows redirects, and gives each request 30 seconds. It honors the standard `HTTPS_PROXY` and `NO_PROXY` environment variables (like `git` and `gh`), so behind a corporate proxy its GitHub traffic goes through that proxy. The proxy only tunnels the connection: TLS certificate verification of github.com is unchanged, so a proxy cannot read or alter the traffic unless your system trusts its certificate. To keep RepOps off a configured proxy, add `github.com,api.github.com` to `NO_PROXY`.

**Known limitation.** RepOps assumes a single process: only one RepOps process should use the credential at a time ([spec §8](docs/specs/uc-01-connect-github-account.md)). Each renewal replaces both tokens, so two processes renewing at once can invalidate each other's tokens; the other process then reports that GitHub rejected the stored credential, and you must run `repops login` again. Tokens that GitHub already issued stay valid until they expire or until you revoke the "RepOps" app at https://github.com/settings/applications; `repops logout` cannot revoke them.

Exit codes: `0` success, `1` failure, `2` usage error, `3` partial failure, `4` cancelled ([ADR-0008](docs/architecture/adr/0008-exit-status-codes.md)).

The `spikes/` folders are throwaway proofs of concept with their own `go.mod`; they are not part of the RepOps module.

## License

[Apache License 2.0](LICENSE)
