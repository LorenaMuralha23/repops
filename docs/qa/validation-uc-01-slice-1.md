# QA Validation: UC-01 Slice 1 (Project Skeleton + CLI)

> **Status:** QA validation, 2026-12-06. Issue [#9](https://github.com/LorenaMuralha23/repops/issues/9).
> **Under test:** uncommitted working tree on branch `feat/9-connect-github-account`: `go.mod`, `cmd/repops/main.go`, `internal/cli/{cli,commands,exit}.go`, `internal/cli/cli_test.go`, the `.gitignore` Go block, the README "Development" section, and the ADR-0002/ADR-0004 amendments.
> **Against:** [UC-01 implementation plan](../architecture/plans/uc-01-implementation-plan.md) §2, §3, §7 (row "usage 2, help 0, crash → 1"), §8 slice 1; [D-041](../decisions.md); [ADR-0008](../architecture/adr/0008-exit-status-codes.md).
> **Environment:** Windows 11, `go version go1.27.4 windows/amd64`, `GOTOOLCHAIN=local`. Binary built into the session scratchpad, outside the repository. No network, keychain or GitHub access was used or needed.

## Verdict

**Approved (slice 1).** Build, vet, gofmt and tests pass. The binary meets the plan's CLI table: help → `0` on stdout, usage errors → `2` on stderr with usage text, `login`/`logout` → `1` with an honest "not implemented yet; nothing was done". Scope matches D-041 (no dependencies, spikes outside the module, a single `os.Exit`, crash handler without stack trace or panic value). No blocking finding. The non-blocking findings QA-V01..QA-V07 are test gaps and small points, best fixed in slice 2 or before slice 4.

## Evidence

### 1. Build, static checks, tests (repo root)

```
$ go version                      -> go version go1.27.4 windows/amd64
$ go build ./...                  -> exit=0 (no output)
$ go vet ./...                    -> exit=0 (no output)
$ gofmt -l .                      -> exit=0 (no output; includes spikes/)
$ go test -count=1 -v ./...       -> exit=0
  --- PASS: TestHelpExitsZeroOnStdout (8 subtests)
  --- PASS: TestTopLevelHelpListsCommands
  --- PASS: TestCommandHelpDescribesCommand
  --- PASS: TestUsageErrorsExitTwoOnStderr (7 subtests)
  --- PASS: TestUsageErrorQuotesControlCharacters
  --- PASS: TestNotImplementedCommandsFailWithoutFakingSuccess (login, logout)
  --- PASS: TestCommandErrorCodeIsReturned
  --- PASS: TestCrashHandlerExitsOneWithoutStackOrPanicValue
  --- PASS: TestExitCodesMatchADR0008
  ok  github.com/LorenaMuralha23/repops/internal/cli  0.516s
$ go list -m all                  -> github.com/LorenaMuralha23/repops   (only the main module)
$ go list ./...                   -> .../repops, .../repops/cmd/repops, .../repops/internal/cli
```

`go.mod` has `module github.com/LorenaMuralha23/repops` and `go 1.27.4`, no `require`; there is no `go.sum`. Each `spikes/*` folder has its own `go.mod`, and `go list ./...` lists no spike package.

### 2. Binary exercised (`go build -o <scratchpad>/bin/repops.exe ./cmd/repops`)

| Invocation | Exit | stdout | stderr (first line) |
|---|---|---|---|
| *(no args)* | 2 | 0 B | `repops: no command given` + top usage |
| `help` | 0 | 325 B top help | 0 B |
| `-h` / `--help` | 0 | 325 B top help | 0 B |
| `help login` | 0 | 688 B (`Usage: repops login`, `repo` full-access text, keychain) | 0 B |
| `logout -h` | 0 | 268 B (`Usage: repops logout`, "Works offline", settings link) | 0 B |
| `login` | 1 | 0 B | `repops login: not implemented yet. RepOps is in development (https://github.com/LorenaMuralha23/repops/issues/9); nothing was done.` |
| `logout` | 1 | 0 B | `repops logout: not implemented yet. … nothing was done.` |
| `login --` | 1 | 0 B | same as `login` |
| `frobnicate` | 2 | 0 B | `repops: unknown command "frobnicate"` + top usage |
| `--verbose` | 2 | 0 B | `repops: unknown flag "--verbose"` + top usage |
| `login --force` | 2 | 0 B | `repops login: flag provided but not defined: -force` + login usage |
| `login extra` / `logout extra` | 2 | 0 B | `repops login: unexpected argument "extra"` + command usage |
| `login -- extra` | 2 | 0 B | `repops login: unexpected argument "extra"` |
| `-h extra` | 2 | 0 B | `repops: unexpected argument "extra"` |
| `help login logout` | 2 | 0 B | `repops: unexpected argument "logout"` |
| `help -h` | 2 | 0 B | `repops: unknown command "-h"` (QA-V04) |

stdout and stderr are cleanly separated: help only on stdout; every error and usage-on-error only on stderr.

**Untrusted input in error messages (NFR-08 spirit).** Arguments passed with real control characters from PowerShell:

```
arg U+0061 U+202E U+0062        -> repops: unknown command "a\u202eb"
login -x<U+202E>y               -> repops login: flag provided but not defined: -x\u202ey
login --a<U+009B>b              -> repops login: flag provided but not defined: -a\u009bb
x<ESC>[2Jy                      -> repops: unknown command "x\x1b[2Jy"
contains raw U+202E/U+009B/ESC: False (all four)
```

From Git Bash, `bad<ESC>[31mcmd<CR>` → `repops: unknown command "bad\x1b[31mcmd\r"` (checked with `od -c`), exit 2.

### 3. Scope (plan §8 slice 1, D-041)

| Check | Result |
|---|---|
| No third-party dependency | Pass: `go list -m all` shows only the main module; no `require`, no `go.sum` |
| Root module excludes `spikes/` | Pass: each spike has its own `go.mod`; `go list ./...` shows 3 packages, none under `spikes/` |
| Single `os.Exit`, in `cmd/repops` | Pass: `grep -rn "os\.Exit" cmd internal` → only `cmd/repops/main.go:19` (other hits are comments) |
| No goroutine runs RepOps logic | Pass: no `go func`/`go ` statement in `cmd` or `internal` |
| Crash handler: exit 1, no stack, no panic value | Pass (code + test + mutation, below). `recover()` in `run` prints the fixed `crashMessage` and returns `ExitFailure`; `runtime/debug` is not imported |
| Nothing beyond slice 1 | Pass: no `core/`, `adapters/`, keychain or HTTP code; the `core/text` sanitizer was moved to slice 3 (plan §8) |

**Panic path.** It cannot be triggered from the binary without changing code. It is covered by `TestCrashHandlerExitsOneWithoutStackOrPanicValue`, which calls the same `run` that `Run` calls, with a test command that panics with a sentinel string, a struct holding the sentinel and an `error`. It asserts exit 1, "internal error", and the absence of the sentinel, `goroutine`, `panic` and `.go:`. Mutation checks on a scratchpad copy of the package (not on the repository):

| Mutation | Result |
|---|---|
| M1: crash handler also prints the panic value | Test **fails** (killed) |
| M2: `recover()` removed | Test **fails**: process panics with the sentinel (killed) |
| M3: `<cmd> -h` prints the top-level help instead of the command help | All tests **pass** (survived) → QA-V02 |
| M4: `quote()` returns raw text | `TestUsageErrorQuotesControlCharacters` **fails** (killed) |
| M5: `escape()` returns its input unchanged | All tests **pass** (survived) → QA-V01 |

Not covered by any test: `main` itself (exit-code propagation through `os.Exit`, signal wiring). Exit-code propagation is verified by the binary table above. Signal behavior has no behavior in this slice (QA-V06).

### 4. Honesty (`login`/`logout`)

Pass. Both exit `1` (ADR-0008 "could not start"), write nothing to stdout, and say "not implemented yet … nothing was done". `TestNotImplementedCommandsFailWithoutFakingSuccess` asserts exit 1, empty stdout, and the absence of "connected as", "logged out" and "removed". The README Development section states the same ("not implemented yet: they exit with code `1` and do nothing"). The `help` texts describe the intended behavior and do not claim it works.

### 5. `.gitignore` and working tree

```
$ git ls-files -ci --exclude-standard            -> (empty: no tracked file is ignored)
$ git status --short --ignored | grep '^!!'       -> !! .claude/settings.local.json   (pre-existing, expected)
$ find . -path ./.git -prune -o -type f \( -name '*.exe' -o -name repops -o -name '*.test' -o -name '*.out' -o -name '*.dll' \) -print
                                                  -> (empty: no binary in the working tree)
```

The new block (`/repops`, `*.exe`, `*.exe~`, `*.dll`, `*.so`, `*.dylib`, `*.test`, `*.out`, `/dist/`) covers the README build command `go build -o repops.exe ./cmd/repops` (and `-o repops` on macOS/Linux).

### 6. ADR amendments vs D-041

| ADR | D-041 | Result |
|---|---|---|
| ADR-0002 item 1: adds `internal/core/auth/` + amendment note; status line cites D-041 | "new package `internal/core/auth` — amends ADR-0002 item 1" | Match |
| ADR-0004 item 1: service `repops`, account `github.com` (fixed), login stored inside the value, single write; amendment note (`DeleteAll("repops")` at logout); Windows target `repops:github.com`; status line cites D-041 | "a single fixed keyring entry (service `repops`, account `github.com`, login stored inside) — amends ADR-0004 item 1" | Match. The `DeleteAll` detail comes from plan §4 P-2 (approved with the plan by D-041) |

## Findings

All non-blocking.

| ID | Item | Finding | Suggested resolution |
|---|---|---|---|
| QA-V01 | `escape()` (flag-error path) | No test reaches it: mutation M5 (identity) survives. Only the `quote()` path (unknown command) is tested. The binary check above shows it works today, but a regression would go unnoticed. | Add a test case: `login` with a flag containing ESC, a C1 control (U+009B) and U+202E; assert none appears raw on stderr and exit is 2. |
| QA-V02 | `<cmd> -h` content | `TestHelpExitsZeroOnStdout` asserts only a non-empty stdout for `login -h`/`logout --help`; mutation M3 (top-level help printed instead) survives. | Assert that `login -h` output equals `help login` output (same for logout). |
| QA-V03 | `TestUsageErrorQuotesControlCharacters` | Checks only ESC and CR. Does not check exit `2`, C1 controls or bidi controls (U+202E), which NFR-08 names. | Extend the fixture with U+009B and U+202E and assert the exit code. |
| QA-V04 | `repops help -h` | Exits `2` with `unknown command "-h"`. The plan's table does not define this invocation, so it is not a defect, but users commonly type it. | DEV/PO call: treat `help -h` as top-level help (exit `0`), or accept as is and add a test that pins the chosen behavior. |
| QA-V05 | Flag error text | `login --force` reports `-force` (the `flag` package normalizes the name), so the message does not echo what the user typed. Cosmetic. | Optional: report the argument as typed. |
| QA-V06 | Signal wiring (`main.go`) | `signal.NotifyContext` stays active for the whole run, so Ctrl+C no longer terminates the process by default. Any later command that blocks without honoring `ctx` becomes uninterruptible. No impact in slice 1 (commands return immediately); nothing tests it. | Slice 4: the AC-33/AC-34 tests must cover every blocking wait (polling, keychain, HTTP) honoring `ctx`, plus the manual Ctrl+C check in the plan's §9 risk table. |
| QA-V07 | ADR-0004 item 2 | Still reads "*(Proposed)* Library …" although the status line says it was accepted by D-028, and the PoC-2 recommendation says "pending owner approval". This predates the slice and is outside the D-041 amendment. | PO/DEV: align item 2 and the recommendation line with D-028 in a docs commit. |

## Limitations

- Validated on Windows only. macOS/Linux builds were not run (no CI, D-025); nothing in slice 1 is OS-specific apart from `os.Interrupt`.
- The panic path was verified through the unit test and mutation analysis, not by crashing the real binary (that would need a production-code change).
- Signal handling (Ctrl+C) was not exercised; it has no behavior in this slice.
