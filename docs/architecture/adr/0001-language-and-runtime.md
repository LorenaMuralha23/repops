# ADR-0001: Language and Runtime: Go

- **Status:** Accepted (D-022), 2026-12-05
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

The MVP is an interactive CLI (FR-09..FR-14) for Windows, macOS and Linux (NFR-03). It stores a token in the OS keychain (NFR-01) and must cost nothing to build and distribute (D-007). The owner knows Java and Go. Java 25 was the owner's stated preference, but it was not an approved decision. The evaluation is in the [proposal, §2.1](../mvp-architecture-proposal.md#21-language-and-runtime-java-25-vs-go).

## Decision

Use **Go** (current stable release, 1.27.x on 2026-12-05) as the only language for the MVP. Pin the toolchain version in `go.mod` (`go` and `toolchain` directives).

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| Java 25 (Picocli + JLine 4 + `jlink`) | Viable. Higher risk on the three hardest drivers: no off-the-shelf multi-select with filter, a per-OS runtime image or GraalVM build, and a weaker keychain library situation |
| Java 25 + GraalVM native image | Adds MSVC on Windows, per-OS builds and reflection metadata, for a benefit Go gives by default |

## Consequences

- One static binary per OS/arch, cross-compiled from any machine (ADR-0009).
- A mature TUI ecosystem (ADR-0007) and keychain library (ADR-0004).
- `net/http` follows 307 redirects on DELETE/PATCH by default. This must be disabled and tested (ADR-0005).
- Go panics exit with code 2, which collides with "usage error". A crash handler is required (ADR-0008).
- Spring Boot, Spring AI, GraalVM and Maven are out of the MVP (D-022). Increment 2 will pick AI libraries from the Go ecosystem when it is specified.
- The owner must install Go; it is not installed today ([PoC plan](../poc-plan.md#prerequisites-needing-owner-action)).

## References

- [Proposal §2](../mvp-architecture-proposal.md#2-technology-evaluation), [decisions.md D-022](../../decisions.md)
- [Go downloads](https://go.dev/dl/)
