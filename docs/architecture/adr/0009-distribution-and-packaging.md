# ADR-0009: Distribution and Packaging

- **Status:** Accepted (D-022) for the policy (Decision items 1, 3, 4). **Tooling (item 2) and supply-chain controls (item 5): Proposed**, to be set up with CI once code exists (D-016).
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

Windows, macOS and Linux must be supported (NFR-03) at zero cost (D-007). Code signing and Apple notarization cost money. Checksums published next to the binaries only detect corruption, not tampering (QA-A14).

## Decision

1. Release **unsigned** binaries for windows/darwin/linux × amd64/arm64 as GitHub Release assets, with a `checksums.txt`.
2. *(Proposed)* Build them with **GoReleaser** (OSS edition, MIT) in GitHub Actions (free for public repositories), triggered **only by version tags**. Never build releases locally.
3. Publish **GitHub artifact attestations** (build provenance, free for public repositories) for every binary. Users can verify them with `gh attestation verify <file> -R LorenaMuralha23/repops`.
4. Install docs cover: download, checksum or attestation verification, the Gatekeeper/SmartScreen warnings for unsigned binaries, and `go install` as an alternative. The prerequisites are `git` ≥ 2.32 and, on Linux, a Secret Service. Homebrew tap and Scoop bucket are deferred, because they need extra repositories (owner approval).
5. *(Proposed)* **Supply chain** (QA-A14):
   - dependencies pinned by `go.sum`;
   - Actions pinned by commit SHA;
   - workflow `permissions:` minimal (`contents: write`, `id-token: write`, `attestations: write` only in the release job);
   - Dependabot for Go modules and Actions;
   - `govulncheck` in CI;
   - dependencies on the token path (keychain, HTTP) kept to the minimum (stdlib HTTP, one keychain library).

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| Paid code signing / notarization | Violates D-007 |
| Hand-written release scripts | GoReleaser covers cross-builds, archives and checksums with a declarative config |
| Package managers in the MVP | Each needs an extra repository and maintenance; deferred |

## Consequences

- First-run OS warnings on macOS and Windows for browser downloads. These are documented.
- Release integrity relies on CI-only builds plus attestations.

## References

- [Artifact attestations](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations) · [GoReleaser](https://goreleaser.com/) · [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck)
- [QA review](../../qa/architecture-review-mvp.md) QA-A14
