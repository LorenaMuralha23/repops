# PoC-1: Selection TUI (throwaway spike)

> **Throwaway, non-production code.** This folder exists only to produce evidence for
> [ADR-0007](../../docs/architecture/adr/0007-interactive-selection-ui.md) (Issue
> [#8](https://github.com/LorenaMuralha23/repops/issues/8), D-025). It is not part of the RepOps
> application. Do not import it, extend it, or copy it into production code without a new review.

It compares two ways to build the repository selection list (FR-09..FR-14, NFR-08, NFR-09):

| Variant | File | Notes |
|---|---|---|
| Custom Bubble Tea model | `custom.go` | Always-on filter, Space toggles, Enter continues, Esc clears filter/cancels, Ctrl+C cancels |
| `huh` MultiSelect | `huhui.go` | `/` to filter, Enter/Esc to leave filter mode, `x`/Space toggles, Enter submits, Ctrl+C cancels |

Data: 200 synthetic repositories from `fixtures.go`, including hostile names and descriptions (ANSI/OSC
escapes, CR/LF, BEL, C1 CSI, U+202E, zero-width and isolate characters, invalid UTF-8). No GitHub
access, no network, no credentials. `safetext.go` is a spike-level stand-in for the ADR-0002 `SafeText`.

## Run

Go 1.27.4. From this folder, in a real terminal (Windows Terminal, PowerShell, cmd):

```
$env:GOTOOLCHAIN = "local"            # PowerShell; in cmd: set GOTOOLCHAIN=local
go test -count=1 -v ./...             # automated teatest suite
go run . -ui custom                   # custom model
go run . -ui huh                      # huh variant (select-all disabled via Limit)
```

Results and the recommendation are recorded in
[poc-plan.md, PoC-1 results](../../docs/architecture/poc-plan.md#poc-1-results).
