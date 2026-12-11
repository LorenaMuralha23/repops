# PoC-6: Windows git process mechanics (throwaway spike)

> **Throwaway, non-production code.** Evidence for step zero of the UC-05 implementation plan
> ([section 10.0](../../docs/architecture/plans/uc-05-implementation-plan.md), Issue
> [#14](https://github.com/LorenaMuralha23/repops/issues/14)); the observed results are recorded in plan section
> 10.0.1. Not part of the RepOps application and not part of the RepOps module (own `go.mod`). Do not import,
> extend or copy it without a new review.

Windows only. Standard library plus `golang.org/x/sys` v0.47.0 (the main module's version). Network traffic goes to
`127.0.0.1` only: a local TLS `git http-backend` (`net/http/httptest` + `net/http/cgi`) with a generated test CA. No
GitHub call, no keychain, no real repository. The only credential is a random fake sentinel (`FAKE-SENTINEL-<hex>`);
every run scans the destinations, the isolation folders, the server log, the pack hook's environment, every git
standard output and error, the helper and console-child logs, the fixtures and the report itself for every encoded
form of it, and prints `leak scan: 0 hits ...` or the hits.

## Run

```
set GOTOOLCHAIN=local
set GOPROXY=off
go build -o %TEMP%\poc6\poc6.exe .
set POC6_FIXTURES=<this folder>\fixtures
%TEMP%\poc6\poc6.exe                 (all scenarios, about 7 minutes)
%TEMP%\poc6\poc6.exe z1 z7           (selected scenarios)
```

Build the binary into a folder **without spaces** in its path: the Z-5b quiet-period server uses the binary itself
as `uploadpack.packObjectsHook`, and git runs a hook path without shell metacharacters directly.

Scenarios: `z1` (TerminateJobObject mid-clone with `mingw64\bin\git.exe` and the `cmd\git.exe` launcher; kill-on-close
by killing a helper parent; inheritable-handle control), `z1b` (helper inside an outer job without breakaway),
`z1e` (forced assignment and resume failures, and a no-cleanup control), `z2` (Ctrl+Break, Ctrl+C and an injected
Ctrl+C key in a new console, git with `CREATE_NO_WINDOW` and, as a control, sharing the console), `z2b` (console
close: WM_CLOSE to a `CREATE_NEW_CONSOLE` window, WM_CLOSE to an explicit classic `conhost.exe` window, and
`ClosePseudoConsole` on a ConPTY owned by the spike; acting and passive child), `z3` (schannel with `http.sslCAInfo`),
`z4` (bare clone into an existing empty folder, `--git-dir`, ownership knob), `z5` (stall), `z5b` (quiet period
before the pack), `z6` (stderr texts and fixtures), `zlong` / `zlen` (destination length limits), `z7`
(`exec.LookPath` with a `git.exe` in the current folder).

The console scenarios open console windows (or terminal tabs) on the desktop for a few seconds each.

## Fixtures

`fixtures/<command>-<case>-git-<version>.txt` are git's real standard error bytes from these runs, with only these
substitutions: the loopback port as `<port>` or `<closed-port>` and the temporary folder as `%TEMP%`. The
`untrusted-certificate` fixtures are **not UTF-8**: the schannel text is a localized Windows message in the ANSI
code page (here Windows-1252, Portuguese). They are fixture candidates for slice 4 (plan section 9.6), not tests.

## Results

`results/full-run-2026-12-10.txt` is the scrubbed output of one complete run (the same substitutions, plus
`%USERPROFILE%`). It contains the same non-UTF-8 schannel lines as the fixtures. The interpretation is in plan
section 10.0.1.

## Test-server notes (for `gitcopytest.Server`)

- A handler that holds an upload-pack `POST` must read the request body first; otherwise `net/http` never notices
  that the client went away and `httptest.Server.Close` blocks.
- `net/http/cgi` copies the backend output without flushing; without a flushing `ResponseWriter` the
  `git http-backend` keepalive packets stay in the server's buffer (scenario `quietkanf`).
- `uploadpack.packObjectsHook` is honored only from protected configuration; the server passes it as
  `GIT_CONFIG_COUNT` command-scope configuration in the CGI environment.
