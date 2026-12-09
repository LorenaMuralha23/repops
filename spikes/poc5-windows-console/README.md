# PoC-5: Windows console input (throwaway spike)

> **Throwaway, non-production code.** Evidence for step zero of the UC-04 implementation plan
> ([section 9.0](../../docs/architecture/plans/uc-04-implementation-plan.md), Issue
> [#13](https://github.com/LorenaMuralha23/repops/issues/13)). Not part of the RepOps application and not part of
> the RepOps module (own `go.mod`). Do not import, extend or copy it without a new review.

Standard library only (`syscall`, no new dependency). Windows only. No network, no credentials, no repository access.

## How it works

The parent starts one child per scenario with `CREATE_NEW_CONSOLE`. Each child reopens `CONIN$` as its standard
input, injects key events into it with `WriteConsoleInput`, does `os.Stdin` reads and writes plain-text observations
to a temporary result file that the parent prints and deletes.

```
set GOTOOLCHAIN=local
"C:\Program Files\Go\bin\go.exe" build -o poc5.exe .
poc5.exe
```

Set `POC5_CTRLC=enablectrlc` to make each child clear an inherited "ignore Ctrl+C" flag first
(`SetConsoleCtrlHandler(NULL, FALSE)`); needed when the spike is launched from a host that disabled Ctrl+C.

Scenarios: `q1` block and flush, `q2a/b/c` Ctrl+Z, `q3` varied input and `(0, nil)` count, `q4a/b` flush with a
pending read, `q5a/b` Ctrl+C with a pending read, `q6` `bufio` comparison. Observed results are recorded in plan
section 9.0.
