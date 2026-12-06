# RepOps

**Repository Operations** — an AI-powered CLI for intelligent repository management, automation and documentation.

> **Status: early development.** The MVP scope (bulk repository cleanup) and the architecture (Go CLI) are approved; the first feature is being built. No user-facing functionality works yet — see [Development](#development) and the [project status](docs/project-status.md).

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

> **Status: in development.** The first feature, connecting a GitHub account ([#9](https://github.com/LorenaMuralha23/repops/issues/9)), is being built in slices. `repops logout` works: it removes the stored GitHub credential from the system keychain, offline. `repops login` is **not implemented yet**: it exits with code `1` and does nothing.

Requirements: Go 1.27.4 or later ([ADR-0001](docs/architecture/adr/0001-language-and-runtime.md)). The only third-party dependency is [`zalando/go-keyring`](https://github.com/zalando/go-keyring) ([ADR-0004](docs/architecture/adr/0004-credential-storage.md), D-041). On Linux, RepOps needs a Secret Service (GNOME Keyring or KWallet); it never stores credentials in files.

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

Exit codes: `0` success, `1` failure, `2` usage error, `3` partial failure, `4` cancelled ([ADR-0008](docs/architecture/adr/0008-exit-status-codes.md)).

The `spikes/` folders are throwaway proofs of concept with their own `go.mod`; they are not part of the RepOps module.

## License

[Apache License 2.0](LICENSE)
