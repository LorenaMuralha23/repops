# UC-06 Implementation Plan: Bulk Execution Safety and Result Report

- **Status: Approved (D-056), 2026-12-08.** Decisions D-1..D-10 (§11) approved as recommended, including the strict reading A-5 (§12); the three spec text changes of §12 approved and applied to the spec. D-9: the owner authorized commit and PR for each slice after QA approves it; merges stay with the owner. Implementation: slices 1 to 6 (slice 2 authorized by the owner on 2026-12-08, slices 3 to 6 on 2026-12-09); all six slices implemented and QA-approved; the owner decides on QA-V104 and QA-V107 at the slice 6 gate.
- **Revision 2 (2026-12-08):** [QA plan review](../../qa/plan-review-uc-06.md) findings QA-P6-01..QA-P6-21 addressed (§13). Main changes: change requests restricted to HTTP/1.1; PowerShell quoting by named code points; the confirmed set is built only from the typed confirmation answer (BR-04); tests added for request detachment and operation mismatch. The QA re-check (plan review section 9) found nothing blocking; its corrections QA-P6-22..QA-P6-25 are applied.
- **Issue:** [#12](https://github.com/LorenaMuralha23/repops/issues/12) · **Spec:** [uc-06-execution-safety-and-report.md](../../specs/uc-06-execution-safety-and-report.md) (Approved, D-054; S-1..S-17, OQ-1..OQ-6) · [QA spec review](../../qa/spec-review-uc-06.md)
- **Constraints:** [ADR-0002](../adr/0002-architecture-style.md), [ADR-0003](../adr/0003-github-authentication.md) item 6, [ADR-0004](../adr/0004-credential-storage.md), [ADR-0005](../adr/0005-github-api-access.md), [ADR-0006](../adr/0006-local-copy-system-git.md) items 5-8, [ADR-0008](../adr/0008-exit-status-codes.md); D-010, D-025, D-041, D-052; [test strategy](../test-strategy.md)
- **Author:** DEV · **Date:** 2026-12-08
- **Evidence base:** review of the code on `main`; Go 1.27.4 source (`os/signal`, `net/http` and its internal `http2` retry loop, `httptrace`); scratch modules outside the repository: `go vet` for windows, linux and darwin with the SIGPIPE calls of §6.7, and a loopback TLS server offering `h2`, against which the transport settings of §6.3 negotiated HTTP/1.1 and delivered one `DELETE` or `PATCH` when the connection was dropped. That DEV test replaced the whole TLS configuration, so it missed the setting QA-P6-22 adds (§6.3). QA's resend and quoting reproductions are in the plan review. No GitHub call that writes was made. No test of this design has run. Statements marked *Hypothesis* are not verified.

## 1. Objective and Scope

Build the shared behavior that runs after a bulk confirmation is accepted (spec §4-§6), verified offline with a test operation (OQ-5). No command, option or GitHub endpoint is added; `go.mod` does not change.

| Built in #12 | Plugged in by #13 (visibility) | Plugged in by #14 (deletion) |
|---|---|---|
| `core/plan`: operation, BR-13 eligibility, preview data, BR-04 answer check, confirmed set | Preview screen, warnings, prompt and input reading, command | Deletion warnings, copy choice, folder validation, delete-permission flow, command |
| `core/exec`: the executor, every spec table, report data | The visibility `exec.Operation`: read, PATCH, success response, state check | The delete `exec.Operation`: read, DELETE, success response, state check |
| `core/status`: outcomes and exit classes | `GitHubGateway` methods and HTTP adapter for the read and the PATCH (§4.3), with contract tests | `GitHubGateway` DELETE; `internal/adapters/gitcopy` |
| `ports`: repository state, `LocalCopier` interface and result types | Meets the port contract of §4.3 | Implements `LocalCopier` (§4.4), real git tests |
| `auth`: pre-execution credential check, reusable 403 probe | | |
| `cli`: report rendering, execution wiring (signals, crash, progress) | Calls `runBatch` right after the confirmation | Calls `runBatch` right after the confirmation |
| `testfakes`: scripted operation and copier | Live re-verification (spec §1, §12; §8.2) | Live and real-git re-verification (§8.2) |

`cli.runBatch` has no production caller until #13. It is exercised by tests only.

## 2. Packages and Files

```
internal/core/status/status.go      NEW  Outcome (zero value is not success), Classify(outcomes, internalError)
internal/core/plan/operation.go     NEW  Operation value: unset zero value; visibility(target), delete, delete with copy(folder)
internal/core/plan/eligibility.go   NEW  BR-13 skip reason and precedence (used by revalidation now, by the preview in #13)
internal/core/plan/preview.go       NEW  Preview, Confirm(answer) (BR-04), Confirmed (immutable)
internal/core/exec/operation.go     NEW  Operation interface, ChangeStatus, StateResult, Observer
internal/core/exec/execute.go       NEW  Execute: validation, pre-execution check, serial loop, spacing, interrupt, recover
internal/core/exec/revalidate.go    NEW  spec 4.4 (reads, comparison, 403 rows)
internal/core/exec/change.go        NEW  spec 4.6, 4.7, 4.10
internal/core/exec/copy.go          NEW  spec 4.5 and the reference check (slice 3)
internal/core/exec/report.go        NEW  Reason, Detail, Entry, Report, stop cause
internal/core/auth/preexec.go       NEW  spec 4.2
internal/core/auth/probe.go         EDIT ProbeAccess (global | repository-specific | undetermined); ProbeForbidden built on it
internal/core/auth/guard.go         EDIT refreshIfNearExpiry takes the signal and request contexts (§6.5)
internal/core/ports/repository.go   NEW  RepoState
internal/core/ports/copier.go       NEW  LocalCopier, CopyResult, RefResult
internal/core/ports/github.go       EDIT NetworkError.NotSent
internal/core/text/redact.go        NEW  credential redaction, moved from the GitHub adapter and extended with the git header form
internal/adapters/github/classify.go EDIT use text redaction (no behavior change)
internal/testfakes/operation.go, copier.go  NEW  scripted, context-honoring test operation and copier with one ordered step log
internal/cli/report.go, restore.go  NEW  rendering, next steps, restore commands and quoting
internal/cli/batch.go               NEW  runBatch: signals, progress, stopping notice, SIGPIPE, report, exit code
internal/cli/exit.go                EDIT comment on ExitPartial
internal/cli/selectharness_test.go  EDIT TestMain gate for the UC-06 child scenarios
internal/cli/batchchild*_test.go    NEW  AC-23
docs/architecture/adr/0002, 0005, 0008  EDIT amendment lines (D-8), after approval
```

**ADR-0002 fit.** `core/plan`, `core/exec` and `core/status` are already listed in item 1. The confirmed set moves from `exec` (as listed there) to `plan`, next to the confirmation that creates it (D-8). `core` imports no adapter, no `cli` and no terminal library. `exec.Operation` is not a fourth outside-world port: it is the strategy with three implementations (test, #13, #14). `LocalCopier` is the third port of item 2; its production adapter arrives in #14.

## 3. Hand-off from Selection to Execution

```go
// core/plan
func NewPreview(op Operation, selected []model.RepoSnapshot) Preview // copies; partitions by BR-13
func (p Preview) HasEligible() bool                                  // FR-39: false -> the caller asks nothing
func (p Preview) Confirm(answer string) (Confirmed, bool)            // BR-04; the only constructor
// Confirmed: operation plus every selected repository in display order, each
// eligible or skipped with its reason. Unexported fields; accessors return copies.
```

`Confirm` returns `false` for an unset operation, no eligible repository, or a wrong answer:

| Operation | Accepted answer (after removing the line ending) |
|---|---|
| Delete (with or without copy), make public | the number of eligible repositories in decimal digits, surrounding white space ignored |
| Make private | `y` or `yes`, ASCII case-insensitive |
| Anything else, including empty input | no |

Prompting and reading the line stay in #13 and #14, as does "not prompted again". The zero `Confirmed` is refused by `Execute`.

- #13/#14 call `selectRepositories` (UC-03, returns `auth.Session` and `selection.Set`), run the permission check, build `NewPreview(op, r.Set.Items())`, show it, read the answer, call `Confirm` with the line the user typed, and call `runBatch` with nothing in between (the report phase starts at confirmation).
- The session passed is the one the run is using: the guard's, or the one returned by `auth.UpgradeDelete`. After an upgrade the caller also passes the earlier access token, for redaction only.
- `NewPreview` takes a slice so that the S-1 refusals (duplicate or missing identifier) can be tested. The values are still those of the selected set, because `selection.Set` is the only production source.
- `Execute` refuses, before any request or credential read: an unset operation, no eligible repository, a duplicate or zero identifier, an `exec.Operation` whose `Kind()` differs from the confirmed operation (including target and folder), and delete-with-copy without a copier. A refusal marks every eligible repository `not executed` "internal error" and sets `InternalError`, so the exit status is never `0`.
- `Execute` converts `Confirmed` into an unexported hand-off value and runs that. In-package tests use it to reach the refusals that `Confirm` can no longer produce (unset operation or empty set with a set operation), so AC-21 is fully tested without opening a second constructor.

## 4. Contracts (P-1)

### 4.1 Operation and observer

```go
// core/exec
type Operation interface {
    Kind() plan.Operation
    Read(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (ports.RepoState, error)
    Change(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (ChangeStatus, error)
    CheckState(ctx context.Context, access ports.Secret, r model.RepoSnapshot) (StateResult, error)
}
// StateResult: State (StateApplied, StateNotApplied) and EvidenceID, the stable
// identifier the evidence is about. ChangeAccepted and both states are non-zero.

type Observer interface {                     // implemented by cli; must not block
    Starting(position, total int, r model.RepoSnapshot) error // the S-15 line; error = output failed
    ChangeInFlight(inFlight bool)             // true from before Change until its entry is recorded
    OutputFailed() bool                       // also set by a failed stopping notice
    Recorded(position int)                    // after an entry is recorded
}
```

- Operations and adapters **report observations**; the executor owns every classification table. Precedence (identity over skip, row order, probes) is then written and tested once, not three times.
- `Read` is one method for revalidation and for the repository read after a git 403.
- No batch, retry, preview or rollback method: nothing the spec does not need (D-010).
- The access token is a parameter, so the token renewed by the pre-execution check is the one used.

### 4.2 Positive evidence everywhere

| Result | Counts as positive only when | Anything else |
|---|---|---|
| Revalidation | `err == nil` and a complete `RepoState` (identifier > 0; non-empty owner, name, visibility; fork and archived **present**) equal to the snapshot | not processed |
| Copy | status is exactly `CopyVerified` with a non-empty copy path | copy failed; no reference check, no delete |
| Reference check | status is exactly `RefsMatch` | not deleted |
| Change request | `err == nil` and `ChangeAccepted` | failed or ambiguous per spec 4.6 |
| State check | `err == nil`, a known state and `EvidenceID` equal to the confirmed identifier | `unknown` |
| Outcome | `Succeeded` is set explicitly; the zero or an unknown value counts as not done | exit is not `0` |

`RepoState.IsFork` and `IsArchived` are a three-valued type whose zero value is "absent", so a response without the field is incomplete in the core, not "false".

### 4.3 Port contract the HTTP adapter must meet (#13, #14)

- **Errors** reuse the existing typed errors: `ErrRejected`, `*RateLimitError`, `*ForbiddenError` (with `SSO`), `*NetworkError`, `*UnexpectedError` (status; `Redirect()` for 3xx; 404 and other 4xx by status). `Detail` carries GitHub's message alone, redacted and sanitized. One new field: `NetworkError.NotSent`, false by default (ambiguous), true only when it is certain that the change request did not leave (§6.6). The archived 403 and the "still in progress" 422 are recognized **in the core** from `Detail`, only for a visibility change.
- **Fail closed on untyped statuses.** The executor treats an `*UnexpectedError` with status 401 as `ErrRejected`, 429 as a rate limit and 403 as a forbidden response (probe), on reads, change requests and state checks.
- **State check (S-7).** Identity is by stable identifier. `EvidenceID` is the identifier read from the response (visibility) or the identifier that was queried (deletion). A name-only result, including a 404 by name, is never "applied" and never "not applied". #13 and #14 each carry this as an acceptance criterion.
- **Change requests are never re-sent** (§6.3). Their transport is restricted to HTTP/1.1 with keep-alives disabled, sends no `Idempotency-Key` (or `X-Idempotency-Key`) header, and stays wrapped by the network allowlist and the no-redirect rule. #13 and #14 test it against a TLS stub that offers `h2`, using the **production constructor** and adding only the test root certificate to its TLS configuration (a test that replaces the configuration can pass while production fails): HTTP/1.1 is negotiated and exactly one request arrives when the connection is dropped.
- **Allowlist.** It matches exact paths today. For `/repos/{owner}/{repo}` the path is built from the confirmed snapshot, owner and name are validated as single path segments (ASCII letters, digits, `.`, `-`, `_`; not `.` or `..`), and anything else is blocked before a connection. A deletion state check by identifier needs a second path, for #14 to add (for example `GET /repositories/{id}`, with the identifier from the confirmed snapshot). #14 must also decide whether a 404 by identifier is positive evidence, since GitHub can answer 404 when access is lost.

### 4.4 Copier

```go
// core/ports
type LocalCopier interface {
    // onTempFolder is called just before the temporary folder is created, and
    // for a leftover folder that already exists.
    Copy(ctx context.Context, access Secret, r model.RepoSnapshot, folder string,
        onTempFolder func(path string)) CopyResult
    CheckReferences(ctx context.Context, access Secret, r model.RepoSnapshot, copyPath string) RefResult
}
```

- `CopyResult`: status (verified, interrupted, unauthorized, forbidden, not found, pre-check, local error, network, verification mismatch, unclassified; zero = unknown), pre-check kind (the five of spec §4.11), sanitized text, verified copy path (absolute), remaining temporary folder.
- `RefResult`: match, differ, interrupted, unauthorized, forbidden, not found, local error, network, unclassified; zero = unknown.
- The callback exists for AC-17: after a panic inside `Copy`, no result is returned, so the executor must already know the folder.
- The git 403 probes (`GET /user`, then `Read`) run in the executor, not in the adapter.

## 5. Execution Flow

```
Execute (defer recover from the first line)
  validate the hand-off (§3)
  pre-execution check (§6.5)
  for each eligible repository, in display order:
      batch stop, output failure or interrupt?      -> this and the rest "not executed"
      without copy: wait out the 1 s spacing        (interrupt -> not executed)
      interrupt? ; progress line on stderr          (write error -> not executed "output failed")
      -- started: mark "in progress" --
      revalidate (Read)
      with copy:  interrupt? ; Copy ; interrupt? ; wait out the spacing ;
                  CheckReferences ; interrupt? ; revalidate (Read)
      set "change in flight" ; interrupt?           -> failed "interrupted"
      Change, once, detached from the signal
      error or no success: probe or CheckState, also detached
      record the entry, clear "in progress" and "in flight"
```

The spacing is measured from the return of the previous change request. Time is controlled in tests with `testing/synctest` (D-041); no clock abstraction.

## 6. How the Safety Rules Are Enforced

### 6.1 Confirmed set only

`Confirm` is the only constructor of a non-empty `Confirmed` (ADR-0002 item 3, AC-24). The loop ranges over a private copy. `Execute` receives no listing, selection or name lookup. Every `Operation` and copier call takes the confirmed snapshot; the observed `RepoState` is only compared, never used to address a later call. That the caller passes what the user typed, not a computed string, is a review item for #13/#14.

### 6.2 Delete gate

- Whether a copy is required comes from the **confirmed operation**, never from what the implementation happens to offer (no optional-interface type assertion, which could skip the copy silently).
- `Change` has one call site. It is reached only by returning "proceed" from each step before it; every other path returns an entry. For delete-with-copy the steps are: read match, `CopyVerified`, `RefsMatch`, read match.
- Between the last read and `Change` there is only setting the in-flight flag and the interrupt check (S-16, AC-26); no wait and no I/O.
- Slice 2 refuses delete-with-copy as an internal error; slice 3 adds the gate. No intermediate state of `main` can delete without a copy.

### 6.3 No retry

In the executor: one call site, no loop around it, no error path that returns to it. Reads, probes and state checks are separate calls.

In the transport: redirects are already disabled, but that is not enough. Go's HTTP/2 client re-sends a request on its own after `REFUSED_STREAM` or `GOAWAY`, for any method whose body is absent or rewindable, including `DELETE` and `PATCH`, even with keep-alives disabled (reproduced by QA). Its HTTP/1.1 client can re-send on a reused connection when nothing was written. Hence the contract of §4.3: HTTP/1.1 only and no connection reuse for change requests. Required settings: `Protocols` with HTTP/1 only, `ForceAttemptHTTP2 = false`, an empty `TLSNextProto` map, `TLSClientConfig.NextProtos = ["http/1.1"]` and `DisableKeepAlives = true`. `NextProtos` is necessary because a clone of `http.DefaultTransport`, which is how the adapter builds its transport, still offers `h2`; without it the server selects `h2` and every request fails (QA-P6-22: fails safe, but no change request would work).

**Existing delivered code.** `main` sends **no change request**: the allowlist holds only the device-code, token, `GET /user` and GraphQL endpoints, so FR-35 is not affected. The same transport behavior does apply to those requests: the client clones `http.DefaultTransport` (HTTP/2 enabled) and the POST bodies are rewindable, so device-code, token-poll, token-refresh and listing requests can be re-sent after the server refuses a stream, and `GET /user` can be replayed on a reused connection. DEV found this by source reading; QA then reproduced it for all five gateway methods (plan review 9.4) and found no delivered requirement or acceptance criterion violated. In each case the protocol says the first attempt was not processed (or the request is a read). The wording "never re-sent" in UC-01, UC-02, `ports.GitHubGateway` and the adapter is therefore true of RepOps' own code, not strictly of the transport (D-10). #12 changes none of it.

### 6.4 Revalidation order

The comparison follows spec §4.4 top to bottom. Identity (identifier, owner, full name) is checked before the BR-13 skip (S-4). Values compared (**P-3**):

| Value | Listing (GraphQL) | Read (REST) | Comparison |
|---|---|---|---|
| Identifier | `databaseId` | `id` | equal integers |
| Owner, name | `owner.login`, `name` | `owner.login`, `name` | exact bytes (a case-only rename counts as changed: fail-closed) |
| Visibility | `PUBLIC`, `PRIVATE` | `public`, `private` | ASCII case-insensitive; empty is incomplete |
| Fork, archived | `isFork`, `isArchived` | `fork`, `archived` | equal booleans, absent is incomplete; archived only matters for a visibility change |
| Pushed date, description, README | listed | ignored | not part of BR-17; a push never blocks an operation by itself (the reference check covers the copy) |

That the two APIs return identical identifiers, owner casing and visibility values for the same repository is a *Hypothesis* until #13's live check.

### 6.5 Pre-execution check (P-4)

`auth.PreExecution(ctx, store, gateway, session)`, in this order, first match wins:

1. `store.Load()` once, always. Any error: "credential could not be read".
2. Stored access token differs from `session.Access`: "stored credential changed".
3. Near expiry and the signal context is **not** done: send the refresh on its own context (detached from the signal, with a timeout; D-5). No refresh is sent if the interrupt came first.
4. Save failure: "credential could not be saved". Rejection: "credential rejected". Any other refresh failure, including a timeout: keep the current token.
5. Only then, signal context done: "interrupted". So every §4.2 reason wins over an interrupt (S-11).

`refreshIfNearExpiry` takes the two contexts: "aborted" is decided by the request context being **cancelled** (its deadline expiring is a refresh failure, never "interrupted"), "interrupted" by the signal context. `Guard` passes the same context twice and keeps its behavior.

The function returns the session with the token to use and the run's credential values for redaction: the session access token, the stored access and refresh tokens, the renewed pair, and the pre-upgrade access token passed by the caller; each raw, base64 (four variants), URL-encoded and in the git header form. Refresh tokens that were already discarded before this point are not known; the token-format pattern covers their raw form only. Nothing is refreshed later.

**Probe.** `ProbeAccess` classifies an answer that decides something (401, rate limit, 403, missing scope, a granted probe) even if an interrupt arrived meanwhile; any other failure while the interrupt is set (network, 5xx, 404) is "interrupted", since it cannot be told from an aborted request (wording corrected by QA-V90, 2026-12-09; behavior unchanged). `ProbeForbidden` (listing) keeps its current behavior on top of it.

### 6.6 Not sent for certain (P-6, first half)

`NotSent` is true only if `httptrace.ClientTrace.GotConn` was never called for the change request: DNS, dial, proxy or TLS failure before a connection was handed to the request. Once a connection was obtained, any failure is ambiguous. This is a *Hypothesis* until #13 tests it with the §4.3 transport; in #12 only the core handling of the flag is tested.

### 6.7 Interrupt, crash and output (P-2, P-7)

**Interrupt.** `cli.SignalContext` (D-052) already covers Ctrl+C, Ctrl+Break and SIGTERM; the subscription stays active after the first signal, so further signals are ignored until `stop` (checked in the Go source). The executor reads `ctx.Err()` at the points of §5. Reads and the copy get the signal context; `Change`, the probe after it and `CheckState` get `context.WithTimeout(context.WithoutCancel(ctx), ...)`. A read is reported "interrupted" only when it was actually aborted; a result that did arrive keeps its own row, so a batch stop wins over the interrupt.

**Stopping notice (D-6).** `context.AfterFunc` in `cli`. The notice is written whenever an interrupt arrives while the batch runs (spec §4.9); D-058 limits only the notice inside the report. Its body has its own `recover`, touches no report data (only the writer lock, the in-flight flag and the output-failed flag) and closes a done channel; `runBatch` calls the stop function and, if the body already started, waits on that channel before writing the report. If the notice runs between setting the in-flight flag and the interrupt check, it says it is waiting for a request that is then not sent; harmless.

**Crash.** The report data lives in `Execute`. "In progress" is a marker set at "started" and cleared when the entry is recorded. The deferred `recover` gives the marked repository `unknown` (detail "internal error", with its copy path or temporary folder) and every unrecorded other one `not executed` "internal error". A recorded entry never changes, and a panic in the spacing wait or progress line leaves the repository not started. The panic value is discarded. `runBatch` renders under a second `recover`; if rendering panics, it prints the existing `crashMessage` and a minimal list (name, outcome, paths), redacted and sanitized like the report, and treats the run as a crash. If that also panics, only `crashMessage`.

**Output failure.** A failed progress line or stopping notice sets the flag the executor checks; precedence batch stop, output failure, interrupt. On Unix, `runBatch` calls `signal.Notify` for `SIGPIPE` (channel never read) from before the first line until the report is written, so a broken pipe returns `EPIPE` instead of killing the process. `Notify`, not `Ignore`, so the `git` child does not inherit an ignored SIGPIPE (D-7). Behavior on Unix is a *Hypothesis* until CI.

**Terminal closed or killed.** No code runs; safety comes from the order of §6.2 and the temporary folder (ADR-0006).

**AC-23.** The test binary re-executes itself (the UC-03 pattern, gated in `TestMain`) and runs `runBatch` with `SignalContext` and the test operation, logging each step to a file in a temporary folder. Scenarios: forced panic; real Ctrl+Break (Windows, skipped and recorded as not verified without a console) and SIGINT/SIGTERM (CI); parent kills the child while the test copier is blocked mid-copy, then checks that the log holds no delete; Unix only, parent closes the read end of standard error mid-batch and expects the report on standard output and a normal exit, not death by signal (AC-30, CI).

## 7. Report (S-12, S-13)

- `core/exec` produces data; `cli/report.go` renders it into one buffer, written once to standard output. Grouping, headings, totals, notice and next steps follow spec §4.12 and §6; "next step" is one line per distinct cause, prefixed by the cause.
- Reasons and fixed phrases are constants of one file each, so AC-24 reviews them in one place. Detail is a `{phrase, text}` pair, rendered per spec §4.11; "retry after" is its own field.
- Every name, message, git text and path is redacted and then sanitized (`text.SafeText`) at the point of rendering, whatever the adapter already did.

**P-5.** ADR-0005 item 4's "any other 4xx on revalidation" gives the detail `unexpected response from GitHub: <message>` (one amendment line, D-8). ADR-0008 item 1 is already aligned (D-054).

### 7.1 Restore commands and quoting (P-6, second half; D-3)

The commands are `git clone PATH NEW_FOLDER`, `git -C PATH push NEW_REMOTE_URL --all` and `git -C PATH push NEW_REMOTE_URL --tags`. `NEW_FOLDER` and `NEW_REMOTE_URL` are placeholders without angle brackets (which are redirection syntax). `PATH` is the first verified copy path that can be written safely.

A placeholder `COPY_PATH` replaces the path when it is not absolute (so it can never be read as an option), when redaction or sanitizing would change it, or when it holds an ASCII double quote on Windows.

| System | Form |
|---|---|
| Linux, macOS | POSIX single quotes; each U+0027 written as `'\''` |
| Windows, path holds none of `$`, backtick, `%`, U+201C, U+201D, U+201E | ASCII double quotes (PowerShell and cmd) |
| Windows, otherwise | PowerShell single quotes; each of U+0027, U+2018, U+2019, U+201A and U+201B doubled **with itself**; the line next to the command says it is for PowerShell only and must not be run in cmd |

Tests (slice 5) run each generated line in real shells (PowerShell 7 and Windows PowerShell 5.1 when present, cmd for the double-quoted form, `sh` for the POSIX form), with `git` replaced by a native executable helper (not a script shim, which would expand the text again) that prints its arguments in base64, and require the argument to equal the path byte for byte and nothing else to run. Cases: every code point above, `$`, backtick, `%`, `&`, `;`, `(`, `)`, `^`, `!`, spaces, a repository name starting with `-`, and each quote followed by a second command. A shell that is not installed is recorded as not verified. cmd with delayed expansion turned on would still expand `!`; recorded as a limitation.

Other recorded limitations (QA-V96): the double-quoted form is written for PowerShell or cmd and says so; in Git Bash on Windows it can lose a backslash of a UNC path, and an interactive bash expands `!` inside double quotes. A `git.cmd` shim in place of `git.exe` was not tried. The POSIX test runs the line from a script file, not `sh -c`, because Git's `sh` on Windows collapses a double backslash in a command-line argument.

## 8. Acceptance Criteria Coverage

U = core unit test (executor with fakes); C = `cli` test through `runBatch` with fakes; P = child process; R = review; CI = needs CI. All tests are offline, with sentinel secrets.

**Fakes honor the context.** The test operation, the copier and the gateway fake return `ctx.Err()` when their context is done, as the adapters will.

| AC | Level | What is asserted | Slice |
|---|---|---|---|
| 01 | U, C | step log, display order, one change per repository, 4 entries, progress lines, exit | 2, 6 |
| 02 | U | one and all refused; classes | 2 |
| 03 | U | table of moves and differences; reference added after copy | 2, 3 |
| 04 | U | BR-13 precedence; identity over skip | 1, 2 |
| 05 | U | each read failure, an unknown error type, absent fork or archived field; detail phrase; next repository | 2 |
| 06 | U | nine copy results, probe counts, three unclassified in a row, five pre-checks | 3 |
| 07 | U | table of every non-success response, including untyped 401, 403 and 429: exactly one change | 2 |
| 08 | U | 403 probe matrix on the change; rate limit from the probe plus interrupt stays a rate-limit stop | 2, 4 |
| 09 | U | archived message and a different text | 2 |
| 10 | U | 422 hint (D-4), 404, `NotSent` true and false | 2 |
| 11 | U | five stops on repository 3, retry after | 2, 3 (git 401) |
| 12 | U, C | every row of spec 4.2, call order, token used afterwards, upgraded session, save failure or rejection with interrupt, interrupt before the refresh (no request), refresh deadline expiring (not "interrupted"; current token kept); exit, log-in message, no sentinel | 4, 6 |
| 13 | U | state-check table, 500, unreadable, unlisted, unknown values, evidence identifier that differs | 2 |
| 14 | U | state check answered by rate limit, 401 and a global 403; repository-specific or undetermined 403 stays `unknown` and the batch continues | 2 |
| 15 | U, C | interrupt injected inside each fake call; inside `Change`, the 403 probe and `CheckState` the received context is **not done and has a deadline**; both stopping notices, including "waiting for the request" | 4, 6 |
| 16 | U | interrupt in revalidation and between copy and deletion | 4 |
| 17 | U, C | panic in each step, before the first repository, in the spacing wait, and after an entry is recorded (it stays `succeeded`); paths; no panic value | 4, 6 |
| 18 | C | grouping, order, totals, notice, retry after, next steps | 5 |
| 19 | C | copy and incomplete paths, restore text once or absent, §7.1 shell tests | 5 |
| 20 | U, C | classifier table with unknown and zero outcomes; crash after the last repository injected by `Observer.Recorded` (U) and a renderer hook (C); interrupt injected by `Observer.Recorded` | 1, 4, 6 |
| 21 | U | unset operation, empty set, duplicate, zero identifier; `Kind()` mismatch by operation, by target visibility only and by destination folder only; delete-with-copy without a copier: each with an empty step log and exit `1`; `Confirm` refuses wrong, empty and zero-eligible answers, `+3`, `3.0`, non-ASCII digits and a non-ASCII look-alike of `yes`, and accepts a correct answer ending in CRLF | 1, 2, 3 |
| 22 | C | hostile text and sentinels (every value of §6.5, encoded forms included) in every untrusted field, report and fallback list; files searched | 5, 6 |
| 23 | P | §6.7 | 6 |
| 24 | R | one constructor of the confirmed set, serial loop, one `Change` call site, no goroutine in `exec`, zero values, next steps, no new command. The redirect and resend clause for real requests is reviewed in #13/#14 | 6 |
| 25 | CI | Windows only until CI (D-025) | all |
| 26 | U | exact step order; spacing with `synctest`; **zero time** between the final read returning and `Change` starting, for all three operations; seven negative final reads | 3 |
| 27 | U | 403 probe matrix on revalidation | 2 |
| 28 | U | reference-check failures, copy path reported, no delete | 3 |
| 29 | U | git 401 and 403 during the copy, incomplete folder, stop or continue | 3 |
| 30 | U, C, P (CI) | writer failing during repository 2; precedence over interrupt; Unix closed pipe | 4, 6 |

### 8.1 Checks

Per slice: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/repops`, and `go vet` with `GOOS=linux` and `GOOS=darwin`. The UC-01 and UC-02 tests must pass unchanged after the probe, guard and redaction edits.

### 8.2 Not verified in #12, carried to #13/#14

| Item | Why offline tests cannot show it | Carried to |
|---|---|---|
| AC-03 "the redirect target is never requested" | a fake has no redirect to follow | #13, #14 (stub server) |
| AC-23 "no verified copy folder exists" after a kill | true by construction of the scripted copier; only "no delete recorded" is meaningful | #14 (real copy) |
| A second **real** interrupt | only where AC-23 can send one (console on Windows; CI elsewhere) | #13, #14 (real terminal) |
| One request per change at the transport; `NotSent` detection | no HTTP code in #12 | #13, #14 (§4.3 tests) |

## 9. Delivery Slicing (D-9)

Each slice compiles, passes the checks and is reviewable alone. One PR each, in sequence, `Refs #12` (last one closes it).

| # | Slice | Contents | ACs | Approx. size (production + test) |
|---|---|---|---|---|
| 1 | Foundations | `core/status` (`Outcome`, `Classify`), `core/plan` with `Confirm`, `text` redaction (adapter switched to it), `RepoState`, `NetworkError.NotSent` | 04, 20, 21 (parts) | 300 + 500 |
| 2 | Executor without copy | `exec` (revalidation, change, ambiguity, stops, spacing, report data, refusals, observer), `auth.ProbeAccess`, test operation; delete-with-copy refused | 01-03, 05, 07-11, 13, 14, 21, 27 | 500 + 950 |
| 3 | Copy gate | `LocalCopier` and result types, `exec/copy.go`, git probes, fake copier | 03, 06, 11, 21, 26, 28, 29 | 300 + 650 |
| 4 | Pre-execution, interrupt, crash, output | `auth.PreExecution`, recover, interrupt rows, output flag | 08, 12, 15-17, 20, 30 (core) | 250 + 700 |
| 5 | Report | `cli/report.go`, `restore.go`, shell tests | 18, 19, 22 (rendering) | 300 + 600 |
| 6 | Wiring and child process | `cli/batch.go` (signals, progress, notice, SIGPIPE, exit), AC-23, AC-24 review list | 01, 12, 15, 17, 20, 22-24, 30 | 150 + 600 |

## 10. Dependencies

**None.** Standard library only. No change to `go.mod` or `go.sum`.

## 11. Decisions (Approved, D-056)

The owner approved every recommendation below on 2026-12-08.

| # | Decision | Options | Approved (as recommended) |
|---|---|---|---|
| D-1 | Operation contract and what #12 builds (§1, §4) | (a) `exec.Operation` plus the `LocalCopier` port; observations in, classification in the core; the §4.3 contract for #13/#14; no HTTP code in #12. (b) add the gateway read and write methods and adapter now: more real code, but unused and written before #13/#14 specify success and state checks. (c) operations return verdicts: simpler executor, spec tables repeated per operation | **(a)** |
| D-2 | What builds the confirmed set (§3) | (a) `Preview.Confirm(answer)` with the BR-04 check in `core/plan`; prompt and input stay in #13/#14 (QA's position; adopted). (b) `Preview.Accept()` with callers reviewed: needs explicit deferral of ADR-0002 item 3 and of that AC-24 clause, which then cannot be reported as met in #12. Option (a) includes the strict reading of A-5 (§12), visible to the user | **(a)** |
| D-3 | Restore commands (§7.1; SP-2) | Path: (a) the first verified copy path, saying any listed path can be used; (b) the destination folder plus a name placeholder. Quoting as in §7.1 (QA's required form; adopted) | **(a)** with §7.1 |
| D-4 | "try again later" hint (SP-1) | (a) detail `<GitHub message>; try again later`, an exception to the three forms; (b) a new fixed phrase: `try again later: <message>`; (c) move the hint to the next-step lines | **(b)** |
| D-5 | Interrupt while the pre-execution refresh is in flight | (a) the refresh is not cancelled: it completes (with a timeout) and the new pair is saved, then nothing is processed; (b) abort it as the guard does: GitHub may already have rotated the pair, leaving the user disconnected | **(a)** |
| D-6 | Stopping notice while a request is blocking | (a) `context.AfterFunc` in `cli` under the rules of §6.7; (b) print it after the pending step returns: up to 30 s of silence, not what S-10 asks | **(a)** |
| D-7 | Broken pipe on Unix (P-7) | (a) `signal.Notify(SIGPIPE)` only during execution; (b) `signal.Ignore`: inherited by `git`; (c) for the whole program: changes `repops list` | **(a)** |
| D-8 | ADR amendment lines | ADR-0002 item 1: the confirmed set is in `core/plan`. ADR-0005 item 4: the revalidation detail (P-5); item 3 or 7: the HTTP/1.1 change transport with the §6.3 settings. ADR-0008 item 2: `Classify(outcomes, internalError)` instead of `Classify(phase, outcomes)`; item 3: the recover that builds the report is in `exec.Execute`, and the signal goroutine may also write the stopping notice | **Approve** |
| D-9 | Slicing and versioning | (a) the six slices of §9, with a D-042-style standing authorization to commit and open each PR after QA approves the slice (merges stay with the owner); (b) same slices, each commit and PR authorized one by one | **(a)** (the authorization is purely the owner's choice) |
| D-10 | Transport resend of the **existing** authentication and listing requests (§6.3) | (a) in #13, when the adapter is edited, restrict the **whole** client to HTTP/1.1 with keep-alives disabled and the §6.3 settings, with the stub test: one transport then serves every request, change requests included; the cost is one TLS handshake per request, and there are few. Keeping connection reuse for reads would not be enough: Go replays a `GET` on a reused connection that closes without an answer (QA-P6-23). (b) a separate follow-up Issue, if #13 should stay narrow; (c) accept and reword "never re-sent" in the specs and comments | **(a)**. It is outside #12 and needs the PO to add it and its test to #13 |

## 12. Spec Problems and Approved Text

The owner approved these three changes (D-056). They are applied to the spec exactly as written here, each amended passage marked with the decision number.

**SP-1** (D-4(b)): §4.6 wants GitHub's message plus a hint; no §4.11 detail form holds both.

- §4.6, row "422". Old: `GitHub's message plus a "try again later" hint`. New: `detail "try again later: <GitHub's sanitized message>"`.
- §4.11, fixed-phrase table, add after the "unexpected response from GitHub" row: `| "try again later" | "refused by GitHub", for the "previous visibility change is still in progress" refusal, followed by GitHub's message | [AR FR-19] |`
- AC-10. Old: `` then `failed` with GitHub's message and the "try again later" hint. `` New: `` then `failed` "refused by GitHub" with detail "try again later: <GitHub's sanitized message>". ``

**SP-2** (D-3): "the copy path" is singular while several copies can exist. The new text also **adds behavior** the spec does not have today, the placeholder fallback; approving D-3 approves it. §4.12 item 4:

- Old: `[S-12] The copy path in these commands is quoted so that a path with spaces works.`
- New: `The commands use the path of one verified copy (the first that can be quoted safely) and say that any copy path listed above can be used in its place. [S-12] The path is quoted so that the shell receives it unchanged, spaces and special characters included; when that cannot be guaranteed, a placeholder is shown instead.`

**SP-3**: nothing is written to standard output during execution, so its failure alone cannot be noticed before the report. Behavior unchanged; §10, add:

- New: `- [S-14] A failure of standard output alone is found only when the report is written, because nothing is written there during execution; it does not stop the batch.`

**Assumptions.** A-1..A-4 were accepted by QA in the first review and need no owner decision. A-5 was added in revision 2, accepted by QA in the re-check and approved by the owner with D-2 (D-056).

- **A-1.** A non-rate-limit 403 on a state check is probed (SSO needs no probe). A repository-specific or undetermined result stays `unknown` and the batch continues. AC-07 can therefore show a state check plus a probe.
- **A-2.** "Certain that nothing left the machine" (S-6) means no byte of the change request was sent.
- **A-3.** An interrupt that aborts the probes after a git 403 gives `failed` "interrupted", with the incomplete folder; a stop already returned by the first probe still wins.
- **A-4.** Report order for repositories skipped at preview is display order.
- **A-5** (new). BR-04 ignores surrounding white space for the number; for `y`/`yes` only the line ending is removed, and a number written with a leading zero is refused. Both are the stricter reading: they cancel.

## 13. QA Findings Disposition

All findings are adopted; none is rejected.

| Finding | Where |
|---|---|
| QA-P6-01 | §4.3, §6.3, §8.2, D-8, D-10 |
| QA-P6-02, 19 | §7.1 |
| QA-P6-03 | §3, §6.1, D-2 |
| QA-P6-04 | §8 (fakes honor the context; AC-15, AC-21 rows) |
| QA-P6-05, 06 | §6.5 |
| QA-P6-07 | §5, §6.7 |
| QA-P6-08 | §4.1, AC-15 row |
| QA-P6-09 | §4.1 (`EvidenceID`), §4.2, §4.3: both suggested remedies, because for a deletion the identifier is only what the operation queried |
| QA-P6-10, 11 | §4.2, §4.3 |
| QA-P6-12 | §2, §4.2, slice 1, D-8 |
| QA-P6-13 | §6.7 |
| QA-P6-14, 15, 16, 17 | §6.7, §8 rows |
| QA-P6-18 | §8.2 |
| QA-P6-20 | §4.3 |
| QA-P6-21 | §3, §6.5, AC-22 row |
| QA-P6-22 | §4.3, §6.3, D-8 |
| QA-P6-23 | D-10 |
| QA-P6-24 | §4.3 |
| QA-P6-25 | §6.5, AC-12 row, §7.1 |

## 14. Risks and Limitations

| Risk | Mitigation |
|---|---|
| `exec` tests pass but the real adapters report observations wrongly (for example `NotSent`, success status, evidence identifier) | The port contract of §4.3 and positive-evidence rules; #13/#14 add contract and stub tests and live re-verification |
| A future Go version or edit re-enables HTTP/2 for change requests | The §4.3 stub test offers `h2` and fails if it is negotiated |
| On Windows, Ctrl+C reaches every process on the console, so `git` may die before RepOps terminates it and look like an unclassified failure | Hand-off to #14: start `git` in its own process group so only RepOps ends it; real test there |
| A caller passes a computed string to `Confirm` instead of the user's input | Review item in #13/#14, with a test that a wrong typed answer starts nothing |
| A panic on a library goroutine, or a fatal runtime error, cannot be recovered | Spec §10 limitation |
| A panic between the copier's rename and its return would report the temporary path instead of the final one | Window of a few instructions; the user still sees the folder and nothing is deleted |
| Further interrupts are ignored, so a stuck state check delays the exit until its timeout | Intended (S-10); every request has a timeout |
| `runBatch` stays unused by the binary until #13 | Covered by tests; #13 is next |
| Windows console close ends the process after the system's own timeout | No report promised (spec §4.9) |
| Validated on Windows only | AC-25, CI (D-025) |
