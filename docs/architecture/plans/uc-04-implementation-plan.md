# UC-04 Implementation Plan: Change Repository Visibility in Bulk

- **Status: Approved (D-061), 2026-12-09.** Decisions D-1..D-9 (§12) approved as recommended, and Q-0 (SI-1..SI-5), Q-2 and Q-3 (§13) approved; the clarifications are written into the spec. The owner's approval of D-7 is the standing authorization described there (commit and PR only after QA approves each slice; merges stay with the owner). Each slice, including step zero (§9.0), still needs the owner's go-ahead to start, and each live run needs its exact operation list approved first. The technical content below is unchanged by the approval.
- **Issue:** [#13](https://github.com/LorenaMuralha23/repops/issues/13) · **Spec:** [uc-04-change-visibility.md](../../specs/uc-04-change-visibility.md) (Approved, D-060, revision 3; ACs 1..28; S-1..S-11 and OQ-1..OQ-8 approved) · [QA spec review](../../qa/spec-review-uc-04.md)
- **Constraints:** [ADR-0002](../adr/0002-architecture-style.md) items 1..3, 5, 7; [ADR-0003](../adr/0003-github-authentication.md) item 6; [ADR-0005](../adr/0005-github-api-access.md) items 2..6; [ADR-0007](../adr/0007-interactive-selection-ui.md); [ADR-0008](../adr/0008-exit-status-codes.md); D-040, D-050, D-051, D-052, D-054, D-056 (UC-06 plan D-1..D-10, A-5), D-058, D-059, D-060; [UC-06 plan](uc-06-implementation-plan.md); [UC-03 plan](uc-03-implementation-plan.md); [UC-06 slice 6 validation](../../qa/validation-uc-06-slice-6.md) section 10; [test strategy](../test-strategy.md)
- **Author:** DEV · **Date:** 2026-12-09 · **Revision:** 2 ([QA plan review](../../qa/plan-review-uc-04.md) QA-P4-1..QA-P4-16 addressed, §18)

**Labels** (CLAUDE.md statuses, with the plan's shorthand mapped explicitly). **Approved decision / Approved requirement** = [AD D-060], approved by the spec, not reopened here. **Suggestion** = [Suggestion D-n], proposed by this plan, owner decision needed (§12). **Hypothesis** = [Hypothesis], not verified. **Open question** = [Open question Q-n] (§13). Two shorthands remain, both mapped: [Evidence] = a statement about existing code or library source that was read, not run, and is a **Hypothesis** about behavior until the slice that tests it is validated (it becomes **Implemented/Validated** only then); [Assumption A-n] = a **Suggestion** of DEV for QA/PO confirmation (§11). Statements without a label restate the spec or describe a consequence of the labeled ones.

**Evidence base.** Review of the code on `main` at the commit after the spec merge: `internal/core/{exec,plan,ports,auth,selection,listing,status,text}`, `internal/cli` (`select`, `list`, `report`, `batch`, `restore`, `terminal`, `selectrun`, `signals`, `cli`, `commands`, harness tests), `internal/adapters/github` (client, listing, user, classify, stub tests), `internal/testfakes`, `cmd/repops/main.go`; the spec and the documents listed above; the source of `charm.land/bubbletea/v2` v2.2.0 (`tea.go`, input reader cancelation on shutdown). **No test, build, GitHub call or write operation was run for this plan.** The only command executed was `go list -m` to find the module cache. Every behavior described as "will" is a design; statements marked Hypothesis are not verified.

## 1. Objective and Scope

Build UC-04 (`#13`): the first production caller of the UC-06 executor and report. [AD D-060] The command and its flow; the target prompt; the preview with warnings; the BR-04 confirmation; the visibility `exec.Operation` and the GitHub adapter methods behind it; the whole GitHub client restricted to HTTP/1.1 without keep-alive (D-056 D-10); the re-verification of UC-06 items that #12 verified only at capability level.

| Built in #13 | Reused unchanged |
|---|---|
| `repops visibility` command, prompts, preview, warnings (§3, §6) | `plan.NewPreview`, `Preview.Confirm`, `plan.Skip` (BR-13) |
| `core/visibility`: the `exec.Operation` (§4) | `exec.Execute`, `cli.runBatch`, report, exit status (UC-06) |
| `ports.RepositoryGateway` and the adapter's `GET`/`PATCH /repos/{owner}/{repo}` (§4.2) | The guard, `auth.CheckPermission`, `listing.ListOwned`, the selection step |
| HTTP/1.1-only, no-keep-alive transport for the whole client (§5) | `SignalContext`, `Terminal`, `DiscardInput` |
| Manual harness and live-run preparation (§10) | `text.Sanitize`, `text.Redact` |

**Not built (spec out of scope):** unarchiving, forks, organizations, secret scan, retry, non-interactive mode, report files, undo, deletion (#14), the terminal menu (#42). No new dependency: `go.mod` and `go.sum` do not change [Suggestion D-9].

## 2. Packages and Files

```
internal/core/ports/repository.go     EDIT  RepoState.Private (Flag); RepositoryGateway; VisibilityChange
internal/core/ports/github.go         EDIT  Step values StepRepositoryRead, StepVisibilityChange; comment fixes
                                            ("never re-sent" true of the transport; ForbiddenError no longer "listing only")
internal/core/visibility/operation.go NEW   exec.Operation: Kind, Read, Change, CheckState; visibility check (§4.3)
internal/adapters/github/transport.go NEW   newTransport(): HTTP/1.1 only, no keep-alive (§5); used by newClient
internal/adapters/github/client.go    EDIT  newClient uses newTransport; allowlistTransport gains a SEPARATE field
                                            (repoPattern) for GET/PATCH /repos/{owner}/{repo}; `allowed` stays at its
                                            four exact entries, so TestProductionClientConfiguration (len == 4) and
                                            TestAllowlistRefusesEverythingElse (DELETE /repos/o/r stays refused) pass
                                            unchanged; comments
internal/adapters/github/repository.go NEW  GetRepository, SetVisibility, REST body parsing, httptrace NotSent
internal/testfakes/repository.go      NEW   scripted, context-honoring fake of ports.RepositoryGateway
internal/testfakes/repository_contract.go NEW  contract shared by the fake and the adapter (as gateway_contract.go)
internal/cli/prompt.go                NEW   line reader and prompter (§3.3): discard, interrupt, EOF, read error
internal/cli/visibilitypreview.go     NEW   preview rendering, warning and prompt catalogue (§6)
internal/cli/visibility.go            NEW   runVisibility, messages, test seams (§3.1)
internal/cli/select.go                EDIT  selectRepositoriesFor(..., op auth.Operation); selectRepositories keeps its
                                            signature and passes auth.OpList (UC-03 tests unchanged)
internal/cli/commands.go              EDIT  "visibility" command and help
internal/cli/cli.go                   EDIT  Deps.Repositories; top help column width from the longest command name
cmd/repops/main.go                    EDIT  one client serves Gateway and Repositories
internal/cli/selectharness_test.go    EDIT  the package's only TestMain gains two gates (visibility harness, visibility child),
                                            a few lines as UC-06 slice 6 did; no second TestMain can exist in package cli
internal/cli/visibilityharness_test.go NEW  harness and child-process helper functions only, no TestMain (§10)
README.md                             EDIT  one line: "repops visibility"
docs/architecture/adr/0002, 0005      EDIT  amendment lines, after approval (D-8)
```

Unchanged on purpose: `internal/testfakes/gateway.go`, `gateway_contract.go`, `store.go`, `execfake`, `exec`, `plan`, `status`, `auth`, `listing`, `selection` [Suggestion D-2, D-3]. `exec` and `plan` already contain everything the operation needs (`normalize`, `directStop`, `changeForbidden`, the 422 and archived recognition, `checkState`, `ReasonRevalidationFailed`).

## 3. The Command and Its Flow

### 3.1 Command (P-1) [Suggestion D-1]

`repops visibility`: no flags and no positional arguments (the target is a prompt, OQ-2 [AD D-060]). Help is `repops help visibility` and `repops visibility -h`, exit `0`, no terminal needed; any argument is a usage error, exit `2` (the existing dispatcher in `cli.run` does both). [Evidence] The top-level help prints names with `%-8s`; `visibility` has 10 characters, so the table would misalign. The width becomes the longest command name; no existing test asserts those lines (grep of `internal/cli`), re-checked in slice 5.

```go
func runVisibility(ctx context.Context, deps Deps, cfg visibilityTestConfig, stdout, stderr io.Writer) int
```

`visibilityTestConfig` carries the existing `viewTestConfig` and two test-only function fields: `batch` (default `runBatch`) so AC-15 can record the `batchConfig`, and a test-only selection step (§9.1, default the real `selectRepositoriesFor`) used by AC-14, AC-15 and AC-20. It is unexported, its zero value is production, and `defaultCommands` passes the zero value (the UC-03 pattern, QA-P3-15). Nothing outside `_test.go` files sets it.

### 3.2 Step order (spec §4.1, S-1 [AD D-060])

| Step | Where | Notes |
|---|---|---|
| 1 Help, usage | `cli.run` | exit `0` / `2`, no terminal |
| 1b `deps.Repositories == nil` | `runVisibility` | programming error: `crashMessage`, exit `1`, before anything else; never true in production |
| 2 Terminal check, 3 guard, 4 permission (`auth.OpVisibility`, needs `repo` only), 5 listing, 6 selection view | `selectRepositoriesFor` | the code path of `repops select`; exit codes of UC-03 §4.6 (cancel `4`, interrupt before the view `1`) |
| 7 Target prompt | `askTarget` | §3.4 |
| 8 Preview, zero-eligible end | `renderPreview`, one write | §6 |
| 9 Confirmation prompt | `askConfirmation` | §3.5 |
| 10 `runBatch` | right after `Confirm` | §7 |

No request to GitHub is sent between the end of the listing and the accepted confirmation: the target prompt, preview and confirmation make no gateway call, no store read and no store write (AC-07, AC-10 check the gateway and store logs).

`selectRepositoriesFor` is the current body of `selectRepositories` with the operation as a parameter (P-2). `selectRepositories` stays as a one-line wrapper with `auth.OpList`, so `runSelect`, `list` and every UC-03 test are untouched [Suggestion D-3 consequence]. The permission message `msgLacksRepo` already names visibility changes.

### 3.3 Where the prompts live and how input is handled (P-3) [Suggestion D-5]

The prompts are plain line prompts in `internal/cli/prompt.go`, after the selection view has closed and the terminal is back in normal (cooked) mode [Evidence: `runView` restores and discards before returning]. They are **not** Bubble Tea states: ADR-0007 rejected line prompts only for the filter-while-selecting view; a text prompt needs no raw mode. No new dependency, no new terminal code path except the line reader.

```go
type prompter struct{ t Terminal; out io.Writer }          // out is the run's stdout
func (p prompter) ask(ctx context.Context, prompt string) (line string, k answerKind)
// answerKind: answered | tooLong | endOfInput | interrupted | failed
```

`answerKind` is `answered | tooLong | endOfInput | interrupted | failed`. `ask`, in this order:

1. `ctx` already done: `interrupted` (nothing written, nothing read).
2. `t.DiscardInput()` (S-6 [AD D-060]: right before the prompt is written; also before every re-ask of the target). It must not block when a read is pending on the cancel path (spike, below). [Approved, D-062, QA-S0-2] Observed: it neither completes nor cancels the pending read and does not remove text already typed into it. **Invariant:** `ask` is never entered with a read pending (a reader goroutine starts only after the previous one returned), so the half-typed-line case arises only on the cancel path, where the command is ending and does not ask again. Test: after `interrupted` no second `ask` runs and the reader is not waited for.
3. Write the prompt to `out` (the prompt only; the preview was already written, §3.5). A write error: `failed`.
4. Read one line **from `t.In` with one-byte reads, never buffered**, in a goroutine, up to the first `\n`. The goroutine has its own `recover` (below). The caller waits on a channel and on `ctx.Done()`. A `(0, nil)` read is retried at most 100 times in a row, then `failed` (no spin).
5. `ctx` done first: `interrupted`. A `\n`-terminated line of at most 4,096 bytes **including its line ending**: `answered`, returned **exactly as typed, with its line ending** (S-5). `io.EOF` before a `\n`, including a partial unterminated line: `endOfInput` [Assumption A-1]. Any other read error, or a panic in the goroutine: `failed`.

**Over-long line (QA-P4-1, blocking).** If 4,096 bytes are read without a `\n`, the reader stops and the result is `tooLong`; **the text read is never returned as an answer**, so no truncated prefix (for example 4,095 spaces and `3`, which `Preview.Confirm`'s `TrimSpace` would accept) can reach `Confirm` or the target parser. [Approved, D-062, replacing the earlier sentence that left the rest in the OS buffer for `DiscardInput`; observed on ConPTY, QA-S0-1: the console flush does not remove the remainder of a line the console already completed] On `tooLong` the reader **drains and discards bytes up to the next `\n`** (bounded by `ctx`, no allocation, nothing kept) before returning `tooLong`; the text is still never an answer. After `endOfInput` nothing is drained (a read would block); the `\r\n` that follows a Ctrl+Z survives the flush, an observation for AC-24 step 5 and A9 (not verified for the real shell). Rule at both prompts: **target prompt**: `tooLong` is invalid input, the message "target must be public or private" and the prompt again (after a discard); **confirmation prompt**: `tooLong` cancels, exit `4`, no re-prompt, like any wrong answer. Tests (slice 4, then through dispatch in slice 5): `4,095 spaces + "3" + "x\n"` at the confirmation for 3 eligible (cancels, nothing starts); `4,095 spaces + "public" + "x\n"` at the target (asks again, selection kept); an exactly 4,096-byte line ending in `\n` that is a valid answer after trimming is **not** produced by the cap rule (it is answered normally, and `Confirm` decides); a 4,097-byte line is `tooLong`. [Approved, D-062] Added, for both prompts: a **counting reader** proves that after `tooLong` the reader consumed through the next `\n` (the remainder of an over-long line never answers the next prompt) and made no read after `endOfInput`.

**Panic in the read goroutine (QA-P4-3, blocking).** The goroutine is `go func(){ defer func(){ if recover() != nil { send failed (value discarded, never printed) } }() ... }()`. `cli.run` recovers only on its own goroutine, so without this a panic would end the process with a Go trace and exit status 2 (ADR-0008 item 3 forbids it). Test: a `Terminal.In` whose `Read` panics gives `crashMessage` or the terminal-failure message, no stack trace, exit `1`, nothing started, at both prompts.

**Why unbuffered, honestly (QA-P4-8).** The one-byte reader keeps no state between prompts and is correct for any input source that delivers several lines in one read (pipes, the fake terminal of AC-12 case 2). A `bufio.Reader` over a pipe or fake would take the rest of a two-line paste into its own buffer, beyond the reach of `DiscardInput`, and the second line would answer the confirmation. [Hypothesis] On a real terminal in cooked mode the OS already returns one line per read (the Unix line discipline; `ReadConsole` with line input on Windows), so `bufio` might not over-read there either; the one-byte design does not depend on it. [Approved, D-062, QA-S0-3; observed on ConPTY with injected input, Windows build 26300, §9.0.1] `bufio.Reader` did not over-read: `ReadConsole` serves one line per call in cooked mode. The one-byte reader is kept because it is stateless across prompts and correct for any source that delivers several lines in one read (pipes, the fake terminal of AC-12 case 2); the `bufio` mutant test stays as a unit-level guard, not a console behavior. Not tested: legacy conhost, a real paste (still Hypothesis for real terminals). Test list includes a **mutant**: replacing the reader with a `bufio.Reader` must fail AC-12 case 2.

**Windows console spike (QA-P4-9), run before slice 1 and recorded in this plan (§9.0).** Owner of the spike: DEV automates what can be automated; anything that needs a human is the owner's and is also AC-24. Method: a throwaway program outside the repository, with its own console, injecting key events with `WriteConsoleInput` (`public`, Enter, `3`, Enter as one block), doing one-byte reads from `os.Stdin`, then `FlushConsoleInputBuffer`. Questions and expected results: (1) one-byte reads return the first line only and the injected second line is removed by the flush; (2) [Evidence, Go 1.27.4 `internal/poll/fd_windows.go`] a Ctrl+Z (0x1A) at the start of a read returns zero bytes, which `poll` turns into `io.EOF`, so "Ctrl+Z, Enter" is an end of input (the remainder of that line stays in the console's line input and is not removed by the flush [Observed, D-062, QA-S0-1]; harmless only because the command then returns); (3) a `(0, nil)` read does not occur or is bounded (step 4); (4) `FlushConsoleInputBuffer` does not block while a read is pending (the cancel path, A-2); (5) what a pending cooked read does on Ctrl+C. If the spike cannot be automated (no console injection), it stays an owner step and slice 4 does not start until it is recorded.

**Interrupt.** [Evidence] `SignalContext` keeps the subscription active, so Ctrl+C, Ctrl+Break and SIGTERM cancel `ctx` while a read is pending in cooked mode. The read goroutine cannot be cancelled and is left blocked; this is safe in production because every `interrupted`, `tooLong`-cancel and `failed` ending returns from the command at once and `main` exits (only `cmd/repops` calls `os.Exit`). Invariant: after `interrupted` or `failed`, `ask` is never called again. Test: a counting reader; a test calls the command path after the cancel and the build of that test fails if a second `Read` starts. In tests the fake `In` is closable, every test ending in `interrupted` or `failed` closes it in cleanup, and a leak check (as `internal/adapters/github/leak_test.go`) asserts the goroutine ended (QA-P4-2 point 3). [Hypothesis] Whether the console aborts the pending `ReadFile` on Ctrl+C does not matter: the code returns on `ctx.Done()` either way.

At every ending that does **not** start the batch (cancel, EOF, read error, zero eligible), the command calls `DiscardInput` once more before returning, so the rest of a paste is not left for the shell [Assumption A-2].

### 3.4 Target prompt (spec §4.2, OQ-2 [AD D-060])

`askTarget` loops on `ask`. Accepted: `public` or `private`, ASCII case-insensitive, surrounding white space (`strings.TrimSpace`) and line ending ignored. Any other non-empty input, and `tooLong`: the short message "target must be public or private" and the prompt again (each re-ask discards first; the selection is kept; no bound on re-asks, as the spec says [Assumption A-3]). Empty input, `endOfInput` and `interrupted`: cancel, exit `4`. `failed`: exit `1`. The target is an enum (`plan.Visibility`) from this function only; `plan.ChangeVisibility(target)` builds the operation; an unset result (impossible by construction) is an internal error, `crashMessage`, exit `1` (AC-22: an unset operation or target never reaches the preview).

### 3.5 Preview and confirmation (spec §4.4 to §4.7)

After the target, `plan.NewPreview(op, r.Set.Items())` partitions by BR-13 (precedence already-in-target, fork, archived, in `plan.Skip`; the UC-06 tests cover the precedence). [Evidence] Checked against the code: F4 with target `private` gives `gamma` eligible and `alpha`, `beta`, `zeta`, `eta` "already private", `delta` fork, `epsilon` archived; with `public`, `alpha` and `beta` eligible, `gamma`, `delta`, `epsilon` "already public", `zeta`, `eta` fork (the AC-06 table).

`renderPreview(pv, secrets)` builds the whole preview text **without the prompt** in memory; it is written with **one write** (a crash while building prints nothing; a write error is exit `1`, nothing changed). Then `ask` discards pending input and writes the prompt (QA-P4-15), so the order the recorder sees is: preview write, `DiscardInput`, prompt write, read. A test asserts that order for the target prompt and for the confirmation prompt. The zero-eligible path writes the preview and its one line, and no prompt. Contents: §6.

Confirmation, in order:

1. If `ctx.Err() != nil` after the preview is written: cancel `4`.
2. `ask` with the confirmation prompt (§6.3).
3. `interrupted` or, after an `answered`, `ctx.Err() != nil` **before** `Confirm`: cancel `4` (S-5, OQ-1). `endOfInput` and `tooLong`: cancel `4`. `failed`: exit `1`.
4. `conf, ok := pv.Confirm(line)` with the line exactly as typed. `!ok`: cancel `4`, no re-prompt, no report.
5. `ok`: go to §7 with no code in between and no further `ctx` check (the UC-06 plan requires it).

Cancel prints "repops visibility: cancelled; nothing was changed" on standard error.

## 4. The Visibility Operation

### 4.1 Package [Suggestion D-3]

`internal/core/visibility` implements `exec.Operation`. It imports `exec` (the interface and result types), `plan`, `ports` and `model`; it imports no adapter and no `cli`. `exec` does not import it (no cycle). The alternative, a file in `core/exec`, mixes the "executor owns every classification table" package with one operation's request knowledge; rejected for that reason, at the cost of one more package and an ADR-0002 item 1 amendment line.

```go
func New(repos ports.RepositoryGateway, target plan.Visibility) *Operation
func (o *Operation) Kind() plan.Operation          // plan.ChangeVisibility(target); unset if target is invalid, so Execute refuses it
func (o *Operation) Read(ctx, access, r) (ports.RepoState, error)
func (o *Operation) Change(ctx, access, r) (exec.ChangeStatus, error)
func (o *Operation) CheckState(ctx, access, r) (exec.StateResult, error)
```

### 4.2 Port, typed errors, Step values (P-9) [Suggestion D-2]

A **separate** port in `ports/repository.go`, implemented by the same `*github.Client`:

```go
type RepositoryGateway interface {
    GetRepository(ctx context.Context, access Secret, owner, name string) (RepoState, error)
    SetVisibility(ctx context.Context, access Secret, owner, name, visibility string) (VisibilityChange, error)
}
type VisibilityChange struct { Status int; State RepoState } // a 2xx; State holds what the body carried
```

`RepoState` gains `Private Flag` (zero = absent; additive, so `exec.compare` and the UC-06 tests do not change). `visibility` is `"public"` or `"private"`; the adapter builds the body from a fixed table, never from the argument's text (spec §4.10, §9).

Why separate (QA-P4-7, corrected): extending `ports.GitHubGateway` would force two new methods into `testfakes.Gateway`, its contract (`gateway_contract.go`) and `stageAdapter`; it would not be a mass edit (`ports.GitHubGateway` appears 6 times in test files, and the 260 `testfakes.Gateway` uses are struct constructions). The reason is **interface segregation**: the guard, listing, permission and probe code need only the five existing methods and should not see a write method; the spec suggests it too (P-9). UC-01/02/03 tests stay unchanged. Cost: `Deps` gains a field, `cmd/repops` passes one client twice, and the ports comment "later use cases add their methods here" is amended.

**This is a change to an Accepted ADR (QA-P4-4).** ADR-0002 item 2 reads "Exactly three ports" (`GitHubGateway`, `LocalCopier`, `CredentialStore`); `RepositoryGateway` is a fourth Go interface. Proposed amendment wording for the owner to approve (D-8): "One GitHub port, two interfaces, one adapter: `GitHubGateway` (authentication and listing) and `RepositoryGateway` (single-repository read and visibility change), both implemented by `adapters/github.Client`; the port count is still three kinds of outside world (GitHub, local git, credential store)." If the owner prefers the literal reading, D-2(b) applies instead.

**Typed errors** (no new type; every `Detail` is GitHub's message alone, redacted and sanitized):

| Response | Error returned by the adapter | Classified by (existing code) |
|---|---|---|
| context done | `ctx.Err()` unwrapped (before and during the request) | `exec.aborted`, AC-28 |
| 2xx on `PATCH` | `VisibilityChange{Status, State}`, nil error | `Operation.Change` (§4.4) |
| 200 on `GET` | `RepoState`, nil | `Operation.Read` / `CheckState` |
| 301, 307, any 3xx | `*UnexpectedError{Status}` with `Redirect()` true, never followed | `readFailure` / `change`: "changed since preview" |
| 401 | `ports.ErrRejected` | `directStop` |
| rate limit (429, 403 with remaining 0, retry-after, secondary text) | `*RateLimitError` via `classifyCommon` | `directStop` |
| other 403 | `*ForbiddenError{SSO, Detail}` (archived message arrives in `Detail`) | SSO `directStop`; archived text `changeForbidden`; else probe |
| 404, 422, other 4xx, 5xx, body over the cap, malformed `GET` body | `*UnexpectedError{Status, Detail}` | `readFailure`, `change` (404 not found; 422 with "previous visibility change is still in progress" refused with "try again later"; other 4xx refused; 5xx state check) |
| connect, TLS, timeout, body read failure | `*NetworkError{Step, Timeout, NotSent}` | `change`: `NotSent` failed "network error", else state check |
| name or owner fails the segment check, or `errBlocked` from the allowlist | `GET`: `*UnexpectedError{Status 0}` (existing `errBlocked` path, "revalidation could not be completed"); `PATCH`: **`*NetworkError{NotSent: true}`**, also when `errBlocked` comes from the allowlist (the existing `transportError` would give `UnexpectedError{Status 0}`, which `exec.change` routes to a state check and `unknown`; the `PATCH` path therefore maps `errBlocked` itself; tested) | AC-19 |
| `visibility` argument other than `"public"` or `"private"` | `*NetworkError{NotSent: true}` before any request | AC-22 |

Requests carry the same `Authorization`, `Accept`, `X-GitHub-Api-Version` and `User-Agent` headers as `GetUser`; no header, URL or body ever reaches an error text.

New `Step` values: `StepRepositoryRead` ("repository read") and `StepVisibilityChange` ("visibility change"). The state check uses `StepRepositoryRead`. [Evidence] `Step.String()` has a default for unknown values and no test enumerates the values, so adding two is additive. `ForbiddenError`'s doc comment ("listing only") and the `GitHubGateway` comment ("never re-sent") are corrected by comment edits only.

**422 recognition independent of the JSON shape (QA-P4-12).** [Hypothesis] PoC-4 recorded the text "Failed to update visibility. A previous visibility change is still in progress." (ADR-0005), not its position in the JSON. For the visibility `PATCH` only, the adapter builds the `Detail` of a 4xx from the top-level `message` **plus the first three `errors[].message` values** (joined, redacted, bounded and sanitized as `safeDetail` does), so `exec`'s lower-case substring match holds whether the text is in `message` or in `errors[]`, and the live result stops mattering. Stub tests cover both shapes.

### 4.3 Read (revalidation) and the visibility check [AD D-060]

`GetRepository` returns the parsed body: `id` (absent or not a positive integer: 0), `name`, `owner.login`, `visibility`, `private`, `fork`, `archived`, each pointer-typed so absence is visible (`Flag` for the booleans). `Read` then applies the S-7 rule in one function shared with `Change` and `CheckState`:

```
visibilityOf(state): "" unless state.Visibility is "public" or "private" (ASCII case-insensitive)
                     and, when state.Private is present, it agrees (private <=> "private");
                     otherwise "" (fail closed; incomplete for exec.compare)
```

So `internal`, an empty value, `INTERNAL` and a disagreement all give `failed` "revalidation could not be completed" with no `PATCH` (AC-27); `PUBLIC`, `Public`, `private` are accepted. [Hypothesis, spec H-2] If GitHub omits `visibility` (the schema marks it optional), every repository ends `failed` at revalidation, fail closed; live step L1 shows whether the real body carries it. The plan does **not** derive visibility from `private` when `visibility` is absent: the spec says the state is complete only with a non-empty visibility [Assumption A-4].

Context: `Read` passes the executor's `ctx` straight to the adapter and returns the adapter's error unwrapped, so an interrupt gives `context.Canceled` itself (AC-28 first half). The adapter's `sendCapped` already returns `ctx.Err()` before and after the request [Evidence: `transportError`].

### 4.4 Change and CheckState [AD D-060 S-8]

`Change`: `SetVisibility(ctx, access, r.Owner, r.Name, target)`. Returns `ChangeAccepted, nil` **only** if `Status == 200`, `State.ID == r.ID` and `visibilityOf(State)` equals the target. Anything else with a nil error (a different identifier, the old visibility, an unreadable body, 201, 202, 204) returns `0, nil`, which `exec.change` already routes to `checkState(r, PhraseUnexpected)`. Errors are returned as the adapter gave them. The body is `{"visibility":"public"}` or `{"visibility":"private"}` and nothing else (AC-16, AC-22).

`CheckState`: `GetRepository`, once. `StateResult.EvidenceID` is the response `id`; `State` is `StateApplied` if `visibilityOf` equals the target, `StateNotApplied` if it is the other valid value, zero otherwise (unknown value, disagreement). `exec.checkState` then makes `succeeded` only for applied with `EvidenceID == r.ID`, and `unknown` "verify on GitHub" for everything else, including a not-applied visibility change (D-032) [Evidence: `change.go`]. 404, 3xx, 5xx and timeouts come back as errors and stay `unknown`; 401, rate limit and global 403 reach `stateCheckFailure` (stop cause) unchanged.

Timeouts (P-8) [Suggestion, no new value]: the executor's `completionTimeout` (30 s, detached context) bounds the `PATCH`, the state check and the probe; the adapter's `http.Client.Timeout` is the existing 30 s (ADR-0005 item 7). No new timeout is introduced.

Spacing (1 s between change requests, waited before the revalidation) is already in `exec` (`changeSpacing`); the operation does nothing for it.

### 4.5 NotSent via httptrace (H-3) [Hypothesis]

`SetVisibility` attaches `httptrace.ClientTrace{GotConn: ...}` to the request context. On a transport error, `NotSent = !gotConn`: DNS, dial, proxy and TLS failures before a connection was handed to the request. A body-read failure after the status line, a dropped connection and a timeout after `GotConn` are `NotSent = false`. A blocked request (`errBlocked`) is `NotSent = true` (never reached the network). The allowlist runs inside `RoundTrip`, before `GotConn`, so it is covered by the same rule. Verified by AC-18 against a stub with deterministic cases (QA-P4-11): a **closed port**; a **`DialContext` override** on the cloned transport, inside the adapter's package test, returning a `*net.DNSError` (no real DNS, the production constructor is unchanged); a **TLS handshake failure** (a stub with a certificate the client does not trust); and a **connection dropped after the request** (`NotSent` false, a state check follows).

[Suggestion, defense in depth, part of D-4] The `PATCH` body is wrapped so `http.NewRequest` does not set `GetBody` (`io.NopCloser(bytes.NewReader(...))`) and **`req.ContentLength` is set explicitly** to the body size (otherwise the request would be chunked; QA confirmed `ContentLength == 0` with `NopCloser`). Without `GetBody` neither Go's HTTP/2 nor HTTP/1.1 retry path can replay the body, in addition to §5. Test: the stub sees `Content-Length` equal to the body size, `Content-Type: application/json`, no `Transfer-Encoding`, and a body of exactly one field.

## 5. The HTTP/1.1-Only Transport (D-056 D-10, AC-17)

[AD D-060] The whole client, not only change requests. [Suggestion D-4] Delivered first (slice 1), before any new endpoint, because it changes behavior of already-delivered UC-01/UC-02 requests.

`transport.go`: `newTransport()` clones `http.DefaultTransport` and sets `Protocols` to HTTP/1 only, `ForceAttemptHTTP2 = false`, `TLSNextProto` to an empty non-nil map, `TLSClientConfig.NextProtos = []string{"http/1.1"}` and `DisableKeepAlives = true`. `newClient` wraps it in the allowlist as today; `New()` is `newClient(authBase, apiBase, requestTimeout)`. [Evidence] The `Protocols` field exists in the repository's Go (1.27.4, `go.mod`); the UC-06 plan's scratch test (with the full TLS configuration replaced) is not the AC-17 test.

**Production-constructor test (AC-17).** The test starts a TLS stub with `httptest.NewUnstartedServer`, `EnableHTTP2 = true` and `StartTLS()` (it offers `h2` and `http/1.1`), builds the client with `newClient(stubURL, stubURL, timeout)` (the same function `New()` calls) and then **only** adds the stub's certificate to `TLSClientConfig.RootCAs` of the transport that `newTransport` produced, reached through `Client.http.Transport.(*allowlistTransport).base.(*http.Transport)`; it creates an `x509.CertPool` when `RootCAs` is nil (appending to nil does nothing) and never assigns a new `TLSClientConfig` (`newTransport` returns a non-nil one). A second test asserts each of the five settings on `New()` itself, so a change that diverges `New()` from `newClient` fails (each setting alone is defense in depth; none is individually provable by behavior). **Negative control** in the same file (QA-P4-10): a client built on an unrestricted clone of `http.DefaultTransport` against the same stub negotiates `h2`; this proves the stub offers it and that the test fails if the restriction is removed. For each of the seven gateway methods (device code, token poll, refresh, `GET /user`, listing page, repository `GET`, `PATCH`):

- the handler records `r.ProtoMajor == 1` and `r.TLS.NegotiatedProtocol != "h2"` (**not** `== "http/1.1"`: with `Protocols` HTTP/1 only the transport sends no ALPN, so QA observed `""`);
- the handler hijacks the connection after reading the request and closes it; the client returns a `*NetworkError`; the stub saw exactly **one** request. [Evidence] Go's retries happen inside `Client.Do` before it returns, so the count taken after the call returns needs no sleep;
- two consecutive calls open two connections (`ConnState` `StateNew` count);
- no `Idempotency-Key` or `X-Idempotency-Key` header.

The existing UC-01/UC-02 adapter tests use plain `httptest.NewServer` and are expected to pass unchanged (HTTP/1.1 already); `go test -count=1 ./...` before and after is the evidence.

**Allowlist.** `allowlistTransport` keeps its four exact entries in `allowed` and gains one **separate field** with the pattern (QA-P4-5): `GET` and `PATCH` on the API host with path `/repos/{owner}/{repo}`, where each segment matches `[A-Za-z0-9._-]+` and is not `.` or `..`. Query, fragment, user info, `RawPath` (so `%2f`), `DELETE` and every other path or host stay blocked before a connection (AC-19). The adapter validates the segments first so that `PATCH` can return `NotSent: true`; the allowlist check stays as the second line.

**Cost.** One TLS handshake per request, including listing pages and the revalidation `GET` before each change. [Hypothesis] Under a few hundred milliseconds each; with a 1 s spacing per change it is not visible. Recorded as a trade-off (UC-06 plan D-10).

## 6. Preview, Eligibility, Warnings, Prompts (FR-16..FR-18, FR-39)

### 6.1 Layout (S-3 [AD D-060]; wording is DEV copy, draft here)

Standard output, ASCII only (RepOps' own copy, as ADR-0007), repository text through `text.Sanitize(text.Redact(...))`. The preview below the dashed line is **one write and does not contain the prompt**; the prompt is written afterwards by `ask`, after the discard (§3.3, §3.5):

```
Make 2 repositories public.

Will change (2):
  owner/alpha  (now private)
  owner/beta   (now private)

Skipped (1):
  owner/gamma  already public

<warnings, public or private, only the chosen target>
------ end of the preview write; next, DiscardInput, then the prompt write:
2 repositories will become public; type 2 to confirm:
```

Eligible first, then skipped, then warnings, then the prompt (the warning is closest to the prompt). Every name is printed in full, one per line, no clipping, no "and N more" (AC-04: 150 eligible, a 100-character name). The current visibility is the listed value, sanitized and lower-cased in ASCII (an unexpected value such as `INTERNAL` is shown, per OQ-5 [AD D-060], and fails closed at `Read`). Reasons come from `plan.SkipReason.String()` (exactly one per repository, in display order, A-4 of the UC-06 plan).

Redaction: the preview redacts with the session access token plus the token-shape pattern of `text.Redact`. [Open question Q-2] The preview code does not know the refresh token (`selected` carries only the session), and AC-21 lists refresh sentinels for the preview too; see §13.

### 6.2 Warnings: constants the tests can see (AC-04, AC-05)

`visibilitypreview.go` holds two arrays of constants, each statement numbered in the output:

- `warnPublic[0..3]` (BR-07 as amended by D-060): (1) all current files and the entire commit history become publicly visible; (2) this includes secrets or personal data committed in the past, **and the repository's GitHub Actions history and logs, which can also hold secrets**; (3) RepOps does not check for them; (4) the exposure cannot be undone: making the repository private again does not remove forks, clones or caches made while it was public.
- `warnPrivate[0..2]` (BR-06, D-023): (1) loss of stars and watchers and detached forks; (2) on GitHub Free, making a repository private unpublishes its GitHub Pages site; (3) a custom domain left pointing at that site can be taken over.

Tests assert each constant appears in the output for its target and none of the other target's constants appears, and that no warning is built from GitHub data (AC-22 review).

### 6.3 Prompts

- Public: `"%d repositories will become public; type %d to confirm: "` (singular form for 1, "type 1").
- Private: `"%d repositories will become private; continue? [y/N] "`.

Both are built from the eligible count only. The number typed is `Confirm`'s: surrounding Unicode white space ignored (U+00A0 accepted, S-5 [AD D-060]); `y`/`yes` with only the line ending removed. Wrong number (for example the selected count), `03`, `+3`, `3.0`, non-ASCII digits, empty input: cancel. [Evidence] All are what `Preview.Confirm` does today (`strings.TrimSpace(answer) == strconv.Itoa(eligible)`, `isYes`); the plan adds no check of its own, and a test makes the fake terminal answer a wrong text and shows nothing starts (AC-11).

### 6.4 Zero eligible (FR-39, BR-21, S-4)

`!pv.HasEligible()`: the preview with the skipped list and the line "no selected repository can be changed; nothing was changed" (no warning, no prompt), then `DiscardInput` (A-2), exit `0`. No `runBatch`, no report, no request after the listing (AC-07: the fake terminal records no line read; the gateway and repository fakes record nothing after the listing).

## 7. The `runBatch` Call Site (spec §4.8, QA-V92(e))

```go
return cfg.batch(ctx, stdout, stderr, conf, batchConfig{
    Operation: op,                 // visibility.New(deps.Repositories, target), built before the prompt; Kind() == conf.Operation()
    Gateway:   deps.Gateway,       // the GitHubGateway: probes (GetUser)
    Store:     deps.Store,
    Session:   r.Session,          // the guard's session of this run, including a token the guard refreshed
    // EarlierAccess: zero value (no upgrade in UC-04, S-9)
    GOOS:      deps.GOOS,
    // Copier: nil (no copy for a visibility change)
})
```

- `conf` comes only from `Preview.Confirm` of the typed line; `exec.Execute` is never called from `visibility.go`; `runBatch` stays the only caller of `Execute` (AC-22: grep).
- `OnCredentials` is set inside `runBatch`, so the renewed pair reaches the progress-line redaction (QA-V102). UC-04 adds no refresh, permission or credential request of its own (UC-06 §4.2 runs inside `Execute`).
- [Suggestion] The operation is constructed once, after the target is known and before the confirmation prompt, so the line after `Confirm` is the `runBatch` call. A constructor mismatch (`Kind()` differs) cannot happen by construction; `Execute` refuses it anyway (`internal error`, exit `1`).
- Long stay before confirmation (S-9): nothing here refreshes a token; UC-06 §4.2 does it at the start of execution.
- AC-15 test: the `batch` seam records the `batchConfig`: called once, after an accepted `Confirm`, `Session` equals the selection step's, `EarlierAccess` empty, `GOOS == deps.GOOS` (a non-default value in the test, so the QA-V103 gap is closed for this call site), `Copier` nil, `Operation.Kind()` equal to `conf.Operation()`; not called on any cancel or on zero eligible.

## 8. Exit Codes and Signals (spec §5, OQ-1 [AD D-060])

| Scenario | Code | Where |
|---|---|---|
| Help | `0` | `cli.run` |
| Zero eligible, empty account | `0` | §6.4, UC-02 |
| After confirmation: UC-06 classes | `0`, `3`, `1` | `runBatch`; never `4` |
| Wrong or empty confirmation; empty or EOF target; EOF at a prompt; Esc/Ctrl+C key in the view | `4` | §3 |
| **Any signal (SIGINT, Ctrl+Break, SIGTERM) at the target prompt, during the preview, at the confirmation prompt, or between the view and a prompt** | `4`, "cancelled; nothing was changed" | `ask` returns `interrupted`, or `ctx.Err()` checks of §3.5 |
| Not a terminal; no connection; missing `repo`; listing failure; interrupt before the view is shown (D-046); prompt read or write error; preview write error; crash before confirmation | `1` | §3 |
| Invalid invocation | `2` | `cli.run` |

One rule for everything before the confirmation is accepted, because `SignalContext` is the only signal path (no per-signal branch). A signal after `Confirm` accepted belongs to UC-06 (`4` is never produced there). `cmd/repops` remains the only caller of `os.Exit`: `runVisibility` and its helpers return integers.

## 9. Delivery Slicing (D-7)

Each slice compiles, passes `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/repops` and `go vet` with `GOOS=linux` and `GOOS=darwin`, and is QA-able and mergeable alone. One PR each, in sequence, `Refs #13` (the last `Closes #13`). Sizes are rough (production + test lines). Until slice 5 the shipped binary can reach nothing new: the port, the adapter methods, the allowlist pattern and the operation have no production caller (as `runBatch` before #13); only slice 1 changes the behavior of delivered requests.

### 9.0 Step zero: the Windows console spike (QA-P4-9)

Before slice 1, DEV runs the spike of §3.3 (automated with injected console input if possible, otherwise as an owner step) and records the result **in this plan** (a new subsection here, in revision 3), not only in a PR. The answer can reshape slices 4 and 5; if it fails the reader design returns to the owner (D-5). It needs no repository change.

#### 9.0.1 Recorded result (DEV, 2026-12-09) [Evidence, observed; the proposals are Suggestions]

Throwaway program: `spikes/poc5-windows-console/` (own module, standard library only, see its README). Environment: Go 1.27.4 windows/amd64, Windows 11 10.0 build 26300. Each scenario ran in a child started with `CREATE_NEW_CONSOLE`; the full set was run three times after fixing a key-code bug in the spike, with the same results (Ctrl+C scenarios: with and without the re-enable flag, see Q5). **Terminal host:** the child console was a pseudo console (window class `PseudoConsoleWindow`, one extra `OpenConsole.exe` and `conhost.exe` per child, no new `WindowsTerminal.exe`), so this machine delegates new consoles to the Windows Terminal stack (ConPTY) [inferred from window classes and process counts, not from a documented setting; QA-S0-7]; no classic `conhost` window was exercised, and a legacy conhost was not tested. The input mode was cooked (`0x1F7`: line, echo, processed input on).

| Q | Observed |
|---|---|
| 1 | Injected `public`, Enter, `3`, Enter as one block (18 key events). One-byte reads returned `"public\r\n"` only; 5 events (the second line) stayed queued. `FlushConsoleInputBuffer` left 0. The next injected line `x` was read as `"x\r\n"`. Control without the flush: the second line `"3\r\n"` was read. Matches the plan. |
| 2 | Ctrl+Z, Enter: first read `n=0, io.EOF`; then reads 2 and 3 returned `\r` and `\n` (EOF is not sticky: the rest of the line is still served), read 4 blocked. Mid-line `a`, `b`, Ctrl+Z, Enter: `a`, `b`, `io.EOF`, `\r`, `\n`, then blocked (EOF after a partial line, as A-1). Ctrl+Z alone without Enter: the read did not return in 2 s (the cooked read needs Enter). Matches the plan. |
| 3 | No `(0, nil)` read in any scenario (each scenario logs its count, 0 in all; Q3 alone did 14 one-byte reads over empty lines, Ctrl+Z and partial lines). Bounded-retry rule stays as a safeguard, never exercised. |
| 4 | `FlushConsoleInputBuffer` with a read pending returned immediately (0 s) in both runs. The pending read was **not** completed or cancelled by it: it stayed pending and later returned the next injected line. **Finding:** text already typed into the pending cooked line is not removed by the flush (injected `ab`, flushed, then `z`, Enter: the read returned `a`, then `bz\r\n`). |
| 5 | With a pending cooked read and Ctrl+C enabled, `GenerateConsoleCtrlEvent(CTRL_C_EVENT)` fired the `signal.NotifyContext` context, and the pending read did **not** return (still blocked 1.5 s later; it returned only after a line was injected). A Ctrl+C injected as a key event through `WriteConsoleInput` did not signal: the pseudo console delivered it as the data byte `0x03`, so it is not a valid test of the signal. Without clearing the inherited ignore-Ctrl+C flag (the spike launched from this tool environment), `GenerateConsoleCtrlEvent` returned success but the context did not fire. |
| 6 | Comparison: `bufio.Reader.ReadString` on the same injected block returned `"public\r\n"` with 0 bytes buffered and left the second line queued, exactly as the one-byte reader; with the flush it also left nothing. On this console `ReadConsole` serves one line per call, so `bufio` did not over-read. |

**Labels added after QA validation (QA-S0-5, QA-S0-7, D-062).** (a) The injected block is written before the read starts, so the ordering of a real paste relative to the read is not reproduced. (b) Q5 depended on the environment: without clearing the inherited ignore-Ctrl+C flag the signal was not delivered; the slice 6 Ctrl+Break child must clear the same flag or the test is a false negative (carried to §9.1 point 5 and AC-13). (c) In scenario `q3` the per-input log labels are shifted (leftovers of one input appear under the next label); the `(0, nil)` count of 0 is still valid. (d) "Run three times" is DEV-reported; QA reproduced one full run plus Q5 twice. (e) Not verified: what the real shell receives after Ctrl+C or Ctrl+Z (QA-S0-1 extra scenarios: `FlushConsoleInputBuffer` does not remove the unread remainder of a completed line, and the `\r\n` after Ctrl+Z survives it). The AC-24 observations proposed by QA-S0-4 need a spec text change and are for the PO and the owner (see `docs/qa/validation-uc-04-step0.md`); this plan does not edit the spec.

**Limitations.** Injected events are not a human typing or a terminal paste; only ConPTY was exercised (no legacy conhost, no other terminal); injected Ctrl+C is not a real Ctrl+C; one machine. **What stays manual (AC-24, owner):** Ctrl+C typed at a prompt in the real terminal (and that the command returns without another keystroke); a multi-line paste into the first prompt; Ctrl+Z then Enter, and Ctrl+Z without Enter; optionally the same on a classic conhost window.

**Effect on D-5 and A-2.** D-5 (one-byte reads plus the discard) works as designed here; nothing contradicts it. A-2 holds in that the discard does not block with a read pending (cancel path), with two caveats. Proposals (not applied; the approved text is unchanged): (a) the pending read survives the discard and the cancel, so it will consume the next line typed if the process lived on; the plan already ends the command and counts reads, so this only confirms that the reader goroutine must never be waited for; (b) a half-typed line in the pending cooked read is not discarded by `DiscardInput`, so "nothing left for the shell" (AC-24 step 5) is true only for complete queued lines; the real terminal observation should confirm. Possible plan note: the `bufio` mutant test (QA-P4-8) is a unit-level guard, not a console behavior, since `bufio` did not over-read on this console.

**Questions for the owner or QA (no plan decision altered).** Q-A: is the rationale "bufio would swallow the second line" (section 3.3) to be restated as a pipe-only risk, given Q6? Q-B: should AC-24 add the half-typed-line case at step 5? Q-C: is a test on a classic conhost required before slice 4?

### 9.1 Test seams and costs for slices 3 to 6 (QA-P4-2)

1. **The view's own reader.** [Evidence, QA-verified in `cancelreader` and Bubble Tea v2] For input that is not a file the library's reader cannot be interrupted, and after the cancel the next bytes that arrive are read by the stale goroutine and dropped. A single fake `Terminal.In` shared by the real view and the later prompts would lose the first chunk typed at the target prompt. Seam: **every test that runs the real selection view** (dispatch tests AC-03, AC-12 through dispatch, the Ctrl+Break child of slice 6) gives the view its own private reader through the existing `viewTestConfig.input` hook, while `Terminal.In` serves only the prompts. The child scenario does the same.
2. **`synctest` and the real view.** A Bubble Tea program on pipes inside a `synctest` bubble is unproven (real I/O is not durably blocking; the library has its own timers). Decision [Suggestion D-6 sub-point]: `visibilityTestConfig` gets a **test-only selection step** (a fake caller returning a `selected` value, as the UC-03 fake caller) used by AC-14, AC-15 and AC-20, which need the controlled clock; the real view is exercised by the ACs that need it (AC-03, AC-12, AC-13 through dispatch) on the real clock with no `synctest`. If DEV later proves the real view runs inside a bubble, that is recorded and the seam may be dropped.
3. **Real-clock cost.** The stub-based tests of slice 3 (AC-16, AC-18, AC-20 stub subset, AC-28) run on the real clock because a bubble cannot contain a real TLS stub; the 1 s spacing between change requests counts in their duration (a batch of 3 costs about 2 s); DEV keeps those batches small.
4. **Blocked reader goroutines.** The fake `In` is closable; every test that ends in `interrupted`, `tooLong` or `failed` closes it in cleanup; a leak check (as `leak_test.go`) asserts the goroutine ended; a counting reader proves no second read after the cancel (§3.3).
5. **Windows Ctrl+Break child.** The child reads its prompts from a pipe, so it proves the **signal path**, not the console read (that is the spike and AC-24). [Approved, D-062, QA-S0-7; AC-13] The child must clear an inherited ignore-Ctrl+C flag (`SetConsoleCtrlHandler(NULL, FALSE)`) or use the group-based path, otherwise the Ctrl+Break/Ctrl+C test can be a false negative (observed in the spike, §9.0.1).
| # | Slice | Contents | ACs delivered (fully or the named part) | Size |
|---|---|---|---|---|
| 1 | HTTP/1.1 transport | `transport.go`, `newClient` change, comments ("never re-sent"), stub tests for the five existing gateway methods, structural test on `New()` | AC-17 (existing methods: device code, poll, refresh, `GET /user`, listing) | 60 + 350 |
| 2 | Port and adapter | `ports.RepositoryGateway`, `RepoState.Private`, Steps; `repository.go`; allowlist pattern; NotSent trace; non-rewindable body; `testfakes/repository.go` and its contract run against fake and adapter | AC-17 (repository `GET`, `PATCH`: all seven methods), AC-18 (adapter half), AC-19 (allowlist half) | 350 + 800 |
| 3 | The Operation | `core/visibility`; tests through the real `exec.Execute` with the fake port and, in `adapters/github` tests, with the stub and the real adapter (§11 D-6) | AC-16, AC-18 (classification), AC-19 (Read, Change), AC-20.2, 20.3, 20.4 (stub subset), AC-27, AC-28 | 130 + 700 |
| 4 | Prompts and preview | Depends on the recorded spike (§9.0). `prompt.go` (cap rule, recover, one-byte reader, bufio mutant test, leak and counting-reader tests), `visibilitypreview.go`, warning and prompt constants, `askTarget`, `askConfirmation` (functions, no command yet) | AC-03, AC-04, AC-05, AC-06, AC-07 (unit), AC-08, AC-09, AC-11, AC-12, AC-13 (in-process), AC-21 (preview and prompts) | 300 + 800 |
| 5 | Command wiring | `visibility.go`, `selectRepositoriesFor`, `Deps.Repositories`, `commands.go`, `main.go`, help width, README line; ADR amendment lines; regression run of UC-01/02/03 and UC-06 tests listed in the evidence | AC-01, AC-02, AC-07, AC-10, AC-13, AC-14, AC-15, AC-20 (fakes), AC-21 (full), AC-22 (review list) | 250 + 1,000 |
| 6 | Evidence preparation | Manual harness and child-process tests (§10); owner checklists | AC-13 (real Ctrl+Break child on Windows, when a console exists), harness for AC-24 and AC-25, the closed-pipe attempt (P-5) | 60 + 500 |

After slice 6: AC-23 (live, owner, exact operation list approved first), AC-24 and AC-25 (manual, owner). AC-26 and the Unix parts wait for CI (D-025). No slice is a "docs only" slice; the plan and spec stay as they are.

Dependencies between slices: 2 needs 1 (same files); 3 needs 2; 5 needs 3 and 4; 6 needs 5. Slices 3 and 4 are independent of each other.

## 10. Live, Manual and Child-Process Evidence (prepared, not run)

DEV never claims a manual or live AC as done (specs README). Nothing in this section was executed or authorized.

### 10.1 Manual harness (AC-24, AC-25; P-4) [Suggestion D-9]

An env-gated test binary, as the UC-03 harness. The package's single `TestMain` (in `selectharness_test.go`) gets a gate that checks `REPOPS_VISIBILITY_HARNESS=1` before `m.Run` and calls a function of `visibilityharness_test.go`, which has no `TestMain` of its own. The function builds `Deps` with the production terminal (`OSTerminal()`), a fake store with a valid fake credential, the fake `GitHubGateway` (listing pages and a `GetUser` with `repo`) and a harness-local stateful `ports.RepositoryGateway` (a map by identifier; `PATCH` changes the state; an optional delay `REPOPS_VISIBILITY_HARNESS_DELAY`, a Go duration 0s..1m, for the type-ahead and interrupt steps). It runs `cli.Run(SignalContext, []string{"visibility"}, ...)` and `os.Exit(code)`. Run directly as the compiled test binary, never through `go test`. No network, no keychain, no file written, no user-facing option in the shipped binary.

Fixture (spec §7 manual steps A): at least 5 private repositories (names of different lengths, one of 100 characters, one with hostile text as UC-03 AC-19) and 3 public, plus a batch of 6 eligible for steps B. Procedure: the spec's "Manual steps A" and "Manual steps B", unchanged. The harness is also the rehearsal of the typed sequences before any live run.

[Assumption A-5, Open question Q-3] The spec's manual steps A have no step for end of input at a prompt (Ctrl+D on Unix, Ctrl+Z then Enter on Windows), although §4.6 depends on it and the real Windows behavior of Ctrl+Z through Go's console reader is not known [Hypothesis]. The plan proposes an extra **observation** step A9 (EOF at the target prompt and at the confirmation prompt: expected cancel, exit `4`, recorded per terminal), not a pass criterion unless the owner adds it.

### 10.2 Closed pipe (P-5, AC-25 step B3)

Owner reduction accepted (OQ-8 [AD D-060]): standard error only. [Hypothesis] A child-process scenario (the UC-06 `batchchild` pattern) can run the visibility flow with a fake terminal on a pipe and standard error as a real `os.Pipe` whose read end the parent closes mid-batch; on Windows the write then fails and the batch reports "output failed". If it behaves reliably on Windows, the step stops depending on a shell trick; if not, B3 stays "not verified" as the spec allows. The Unix SIGPIPE variant needs CI.

### 10.3 Live procedure (AC-23) preparation

Steps L0..L3 and L5..L8, the fixtures, the rules and the evidence fields are the spec's section 7 and are not repeated. [AD D-060] Run by the owner; each run needs the exact operation list approved first. DEV prepares:

1. **Build** the shipped binary: from the repository root at the checked commit, `GOTOOLCHAIN=local go build -o <temporary folder outside the repository>/repops(.exe) ./cmd/repops`, no build tags; record `git rev-parse HEAD`.
2. **Independent check** after each write step (spec): `curl -s -o /dev/null -w "%{http_code}" https://api.github.com/repos/yeahOkLu23/<fixture>` without a token (200 = public, 404 = private), and/or the machine account's repositories page in a browser signed in as that account. `repops list` is not evidence of GitHub's state.
3. **Pre-run checklist** for QA to confirm (QA-S4-3): the browser is signed in as the machine account; the fixture names exist only there; L1 follows L0 with no `logout` or `login` between; the owner's personal repositories appear in no step; no token is pasted anywhere.
4. **Evidence template** to record on #13 (owner or orchestrator quoting the owner): date, commit hash, OS and terminal, per step pass or fail, exit code, visibility after each step by the independent check; no token, no private repository name beyond the fixtures.
5. **What the live run decides** (hypotheses): H-1 (listing and REST agree on identifier, owner casing, visibility value), H-2 (the real 200 to the `PATCH` carries `visibility`, in both directions; the public direction body was never observed), and that the revalidation matched on a real repository.

## 11. Assumptions

- **A-1** An input that ends (`io.EOF`) before a `\n` is `endOfInput` even if some characters were typed: only a line terminated by Enter is an answer (so a partial text is never passed to `Confirm`). Conservative: it cancels.
- **A-2** Every ending that does not start the batch calls `DiscardInput` once more before returning (best effort), so the rest of a paste is not handed to the shell. The spec requires the discard before each prompt (S-6), not at exit; harmless to add, needs QA's agreement.
- **A-3** The re-ask of a mistyped target is unbounded and its message goes to standard output as part of the dialogue; the spec says "asks again with a short message" and sends cancel and error messages to standard error, but names no stream for this one.
- **A-4** `Read` does not derive visibility from `private` when `visibility` is absent (spec §4.10: the state is complete only with a non-empty visibility).
- **A-5** Manual observation step A9 (end of input) is added to the owner's manual steps (Open question Q-3).
- **A-6** The state check reuses `GetRepository` with `StepRepositoryRead`; no third port method and no third Step value.
- **A-7** The preview does not read the credential store. Between the listing and the confirmation the command makes no store read and no store write.
- **A-8** UC-06 behavior is reused as it is: no edit of `exec`, `plan`, `status` or `auth`. If slice 3 or 5 finds that one of them needs a change, the slice stops and returns to the owner (UC-06 is Approved, D-054/D-056).
- **A-9** `core/visibility` tests import `testfakes` and `core/exec`; `adapters/github` tests import `core/exec`, `core/plan`, `core/visibility` and `testfakes` (adapters depend on the core; no cycle).

## 12. Decisions Proposed for the Owner (recommendation in bold)

**Approved decisions (D-061, 2026-12-09): D-1..D-9, each as recommended.** The table below is kept as written.

| # | Decision | Options | Recommendation |
|---|---|---|---|
| D-1 | Command name and syntax (P-1) | (a) `repops visibility`, no arguments; (b) `repops set-visibility`; (c) `repops change-visibility`. A target argument is excluded by OQ-2 | **(a)**: short, like `list` and `select`, accurate for both directions. Requires the top help to compute the column width (§3.1) |
| D-2 | Where the repository read and the visibility change live (P-9) | (a) new `ports.RepositoryGateway`, implemented by the same client, `Deps.Repositories`; (b) add the two methods to `ports.GitHubGateway`, the fake and its contract | **(a)**: the five UC-01/02 methods, `testfakes.Gateway`, its contract and the 6 typed test references (`ports.GitHubGateway` in `_test.go` files) stay untouched; the argument is interface segregation (§4.2). ADR-0002 item 2 amendment line |
| D-3 | Package of the operation and the select parameterization | (a) `internal/core/visibility`, and `selectRepositoriesFor` with `selectRepositories` kept as a wrapper; (b) the operation inside `core/exec`; (c) change the `selectRepositories` signature | **(a)**: keeps `exec` free of request knowledge and the UC-03 tests unchanged. ADR-0002 item 1 amendment line |
| D-4 | Transport (D-056 D-10) | (a) slice 1 first, whole client, `newTransport`, production-constructor stub test, plus the non-rewindable `PATCH` body; (b) fold into slice 2; (c) transport only, no body hardening | **(a)**: it changes delivered behavior and is independently QA-able; the body hardening is one line and removes a second replay path |
| D-5 | Prompt input | (a) unbuffered one-byte line reads from `Terminal.In` in a goroutine with its own `recover`, `select` with `ctx`, a 4,096-byte cap after which the line is `tooLong` and never an answer, `DiscardInput` before each prompt and at non-batch endings (§3.3); (b) `bufio` over `os.Stdin`; (c) Bubble Tea text input | **(a)**: stateless across prompts and the only design that passes AC-12 case 2 with a fake terminal (b would probably also work on a real cooked terminal, Hypothesis, but fails the fake); (c) adds raw-mode states for no gain. Depends on the console spike (§9.0, Hypothesis) |
| D-6 | Level of the "real adapter through the CLI dispatch" tests (AC-16, AC-20) | (a) two layers: `cli` dispatch with the real operation and the fake `RepositoryGateway`; and, in `adapters/github` tests, the real operation, the real adapter, a stub and the real `exec.Execute`; (b) export a test constructor from the adapter so `cli` tests can point the real client at a stub | **(a)**: no production seam that accepts arbitrary base URLs; the only code not covered together is wiring (`main.go`, one line, covered by `TestProductionDepsPassTheRealSystem`-style test). Deviates from the literal wording of AC-20's header; QA to accept (§13 SI-1) |
| D-7 | Slicing and authorization | (a) the six slices of §9, one PR each, with a D-042/D-056 D-9 style standing authorization to commit and open the PR after QA approves each slice (merges stay with the owner); (b) same slices, each commit and PR authorized one by one; (c) merge 1+2 and 3+4 into two bigger PRs | **(a)**. The authorization is the owner's choice |
| D-8 | Documents amended after approval | ADR-0002 item 1 (`core/visibility`); item 2 **amends "Exactly three ports"** with the wording of §4.2 ("one GitHub port, two interfaces, one adapter"), which the owner approves as a change to an Accepted ADR; ADR-0005 item 3 check: it already says "whole client" or one line is added; UC-01/UC-02 spec wording "never re-sent" is already true after slice 1 (the spec text is not edited by DEV, PO decides); README line | **Approve** |
| D-9 | No new dependency; manual harness as an env-gated test binary (§10.1) | (a) as described; (b) a user-facing demo option in the shipped binary (rejected by the spec: no option added) | **(a)** |

## 13. Spec Questions, Issues and Open Questions

**Proposed clarifications of the approved spec, for the owner to approve and the PO to write** (the spec is Approved, D-060; this plan does not edit it and DEV decides nothing here silently). QA's opinion follows each.

- **SI-1 (AC-20 header).** Proposed wording, replacing "the real operation and adapter through the CLI dispatch" in AC-20's header: "the real operation through the CLI dispatch with a fake repository gateway, and the real operation and the real adapter through a local TLS stub with the real executor; the one line that joins the two (`cmd/repops` wiring) is checked by the production-wiring test, which asserts that `Gateway` and `Repositories` are the same non-nil client". Reason: `cli` cannot build a client that points at a stub without an exported constructor accepting base URLs (D-6). QA: accept the two layers (the wiring test must assert the same non-nil client).
- **SI-2 (AC-21, refresh token in the preview).** Proposed wording for AC-21: "in the preview and the prompts, no raw control character, no access token (raw or encoded) and no token-shaped value appears; in the progress lines, the report and every error message, none of the run's sentinel credentials, raw or encoded, appears". Reason: the preview code knows only the session access token (A-7: no store read). QA: reword AC-21 this way; a store read after the guard is not recommended.
- **SI-3 (re-ask stream).** Proposed addition to spec §4.2/§4.4: "The 'target must be public or private' message is part of the dialogue and goes to standard output; cancel and error messages go to standard error." QA: accept.
- **SI-4 (manual step A9).** Proposed addition to "Manual steps A": "9. At the target prompt and at the confirmation prompt, send end of input (Ctrl+D on Unix; Ctrl+Z then Enter on Windows): expected cancel, exit `4`, terminal usable; record per terminal. Observation, not a pass criterion." QA: accept as observation only (Go's `readConsole` very likely turns Ctrl+Z into `io.EOF`).
- **SI-5 (S-8 and `private`).** Proposed addition to S-8: "A 200 whose `private` field is present and contradicts `visibility` does not prove success: it is ambiguous, as for the state check, which then gives `unknown`, never `succeeded`." QA: accept; it can only turn a possible `succeeded` into `unknown`; AC-16 stub bodies must be self-consistent.

**Other observations (no spec change proposed):**

- **SI-6** An input that ends without a line terminator (EOF after some characters) is an end of input, cancel (A-1); the spec's "end of input counts as an empty answer" already covers it (QA agrees).
- **SI-7** [Evidence] The top-level help uses `%-8s`; the new name has 10 characters. A cosmetic consequence of D-1; `TestTopLevelHelpListsCommands` uses `Contains`, so nothing breaks.
- **SI-8** No conflict found between the spec and `plan.Skip`, `Preview.Confirm`, `exec.change` or `exec.readFailure`: the AC-06 and AC-08/AC-09 tables, H-1, the 422 and archived rows and the "no `Confirm` from a computed string" rule match the code as read (QA confirmed by reading).

**Open questions for the owner**

**Answered (D-061, 2026-12-09):** D-1..D-9 approved as recommended; Q-0, Q-2 and Q-3 approved as recommended (the questions are kept below as written).

- **Q-1** D-1..D-9 of §12. **Approved decision (D-061).**
- **Q-0** Approve SI-1..SI-5 as clarifications for the PO to write into the spec. **Approved decision (D-061); written into the spec.**
- **Q-2** (SI-2) Is it acceptable that the preview cannot redact a refresh token it does not know (only the raw token shape is covered), or should the selection hand-off carry the refresh token for redaction? Recommended: accept; a repository name never legitimately contains a token and the access token is covered. **Approved decision (D-061): accept.**
- **Q-3** (SI-4) Add an observation-only step A9 (EOF at both prompts) to the manual steps? Recommended: yes, observation only. **Approved decision (D-061): yes, step A9 added to the spec.**
- **Q-4** Should the live run L4 (the 422 window) stay out, as D-060 decided? Not reopened; mentioned because the 422 text position in the JSON (§4.2 Hypothesis) is otherwise only checked by a stub.

## 14. AC Traceability

Levels: **O** offline fakes (CLI dispatch or unit); **S** local TLS stub; **L** live; **M** manual; **R** review; **CI**. "Slice" is where the AC is first fully covered; partial coverage is in §9.

| AC | Level | What is asserted | Slice |
|---|---|---|---|
| 01 | O | no credential, rejected, logged-out: no listing, selection, prompt or repository request; not a terminal: store not read; help without terminal; usage `2` | 5 |
| 02 | O | `repo` without `delete_repo`: whole flow, no delete prompt, no scope request; no `repo`: UC-02 message, `1`, no listing | 5 |
| 03 | O | `public`, `PUBLIC`, ` private `, `Private`; `publik`, `both`, `1` ask again and keep the selection; empty, EOF, signal cancel `4` | 4 (unit), 5 |
| 04 | O | operation, target, full names, count, four BR-07 statements incl. Actions logs, no write; current visibility; 100-char name, 150 repositories | 4 |
| 05 | O | BR-06 statements only for private, BR-07 only for public | 4 |
| 06 | O | F4 tables for both targets; one reason each; skipped shown before the prompt | 4 |
| 07 | O | all already in target, all forks, all archived, mixture: no warning, one line, no prompt, no request after the listing, no report, `0` | 4, 5 |
| 08 | O | `3`, ` 3 `, CRLF, NBSP accepted; `2`, `5`, `yes`, `y`, `03`, `+3`, `3.0`, non-ASCII digit, empty cancel `4`; prompt names 3 | 4 |
| 09 | O | `y`, `Y`, `yes`, `YES`, `Yes` accepted; empty, `n`, `no`, ` y`, `y `, `yy`, `2`, look-alike, `ok` cancel | 4 |
| 10 | O | every cancel: no request, store unchanged, no file, no report, `4`; read error `1`; ending decided by the prompt result | 5 |
| 11 | O | `Confirm` gets the typed text; wrong text starts nothing; no path builds the set from a count (with 22) | 4, 5 |
| 12 | O | stale input discarded before the prompt is written (recorder order: preview write, discard, prompt write); two-line paste: second line discarded and the confirmation waits; terminal without discard still works; `bufio` mutant fails case 2; over-long line (QA-P4-1) never an answer | 4 |
| 13 | O, CI, M | in-process signal at each state gives `4`; real Ctrl+Break child on Windows with a console (else "not verified"); SIGINT/SIGTERM under CI; signal after the accepted answer follows UC-06 | 4, 5, 6 |
| 14 | O | end to end through dispatch with the test-only selection step (§9.1), the real operation, a fake port and `synctest`: per repository `GET`, one `PATCH` `{"visibility":...}`, 1 s spacing before the next revalidation, progress lines, report, `0`; both targets; mixed selection | 5 |
| 15 | O | `batch` seam: once, after `Confirm`, guard session (a test where the guard refreshed the token at the start: the session passed holds the new token), empty earlier token, `GOOS`, confirmed set, real operation with matching `Kind()`, no copier; never on cancel or zero eligible | 5 |
| 16 | S, O | seven `PATCH` cases (200 matching, other `id`, old visibility, unreadable, 204, 500, timeout after connection) and state-check results; one `PATCH` each; probe after a non-SSO state-check 403; stop causes; body one field | 3 |
| 17 | S | `h2` offered, HTTP/1.1 negotiated, one request on drop, two connections for two requests, no idempotency header, for all seven methods; UC-01/02 tests unchanged | 1 (five methods), 2 (all seven) |
| 18 | S | 301/307 not followed, second path receives nothing, `failed` "changed since preview"; `NotSent` true for closed port, a `DialContext` override returning `*net.DNSError`, an untrusted-certificate TLS failure and `errBlocked` on a `PATCH` (`failed` "network error", no state check); false after a dropped connection (state check follows) | 2 (adapter), 3 (classification) |
| 19 | O, S | allowlist allows valid `GET`/`PATCH`; blocks `/`, `..`, `%2f`, space, control, empty, other path or host before a connection; `Read` fails revalidation, `Change` is `NotSent` | 2, 3 |
| 20 | O, S | seven sub-items with the real operation: one refused change, stops, 403 probe, archived, 404, 422 (one `PATCH`), revalidation changes, one request per repository, panic partial report | 5 (fakes), 3 (stub subset) |
| 21 | O | hostile names and sentinels in preview, prompts, progress, report, errors; one line each; no file | 4 (preview, prompts), 5 |
| 22 | R | the review list of AC-22 (one `Confirm`, one `Execute` caller, `Deps.GOOS`, one-field body, no retry or redirect, unset operation unreachable, no delete permission, English text with a next step, constants not built from GitHub data) | 5 |
| 23 | L | §10.3 and spec §7 L0..L8 | after 6, owner |
| 24 | M | spec "Manual steps A" (+ A9, Q-3) with the harness | after 6, owner |
| 25 | M | spec "Manual steps B"; B3 as §10.2 | after 6, owner |
| 26 | CI | offline ACs on three OS with `-race`, Unix child tests | CI (D-025: Windows only until then) |
| 27 | O, S | `internal`, empty, `INTERNAL`, disagreement: `failed` "revalidation could not be completed", no `PATCH`; `PUBLIC`/`Public`/`private` accepted | 3 |
| 28 | S | interrupt during the revalidation `GET`: `context.Canceled` unwrapped, `failed` "interrupted", no `PATCH`; during `PATCH`, state check, probe: detached context with a deadline of about 30 s, not cancelled, finishes, not re-sent | 3, 5 |

### 14.1 UC-06 slice 6 re-verification list (validation section 10), item by item (QA-P4-14)

| Item | Where in this plan | Status |
|---|---|---|
| 1 call site: `Deps.GOOS`, session, earlier token | AC-15 (slice 5); non-default `GOOS` in the test closes QA-V103 for this site; the earlier token is empty by S-9 | Covered; the "earlier token is passed" half is #14 |
| 2 real `Operation` meets the context contract (QA-V93) | AC-28 (slices 3 and 5) | Covered for the operation; the copier half is #14 |
| 3 Unix child tests, `-race` | AC-26, CI | Not verified until CI exists |
| 4 real closed pipe | OQ-8: standard error only; AC-25 B3; §10.2 | Covered as reduced by the owner |
| 5 owner's manual look (wrapping, notice, Ctrl+C) | AC-25 B1, B2 | Restore commands: not applicable (no copy) |
| 6, 8 real copier, QA-V86, V87, V93 copier half | not applicable | #14 |
| 7 declined confirmation is `4` | AC-08, 09, 10 | Covered |
| 9 owner's gate on QA-V104, V107 | D-059 | Done, unrelated |
| QA-V94 invisible characters in `Sanitize` | AC-21 | `Sanitize` removes category Cf (U+200B, U+202E); GitHub names are ASCII; no work |

## 15. Dependency Graph and Layering (ADR-0002)

```
cmd/repops            -> cli, adapters/github, adapters/keychain, core/ports      (the only os.Exit)
cli                   -> core/{auth,exec,listing,model,plan,ports,selection,status,text,visibility}
core/visibility (new) -> core/{exec,plan,ports,model}
core/exec             -> core/{auth,plan,ports,status,model,text}                 (unchanged)
adapters/github       -> core/{ports,text}
  (its tests also import core/{exec,plan,visibility}, testfakes)
testfakes             -> core/ports                                               (unchanged imports)
```

- `core` imports no adapter, no `cli`, no terminal library. `ports.RepositoryGateway` is an interface in `core/ports`; only `adapters/github` implements it for production; `testfakes` implements it for tests.
- `cli` does not import `adapters/*`. Wiring is `cmd/repops/main.go`: `c := github.New()`; `Deps{Gateway: c, Repositories: c, ...}`.
- `go list -deps` of the production binary must show no new module (D-9). A review check (AC-22) greps that `os.Exit` appears only in `cmd/repops` **in non-test files** (the existing harnesses call it from `TestMain`). The production-wiring test asserts that `Gateway` and `Repositories` are the same non-nil client.

## 16. Risks and Limitations

| Risk | Mitigation |
|---|---|
| One-byte line reads or the discard do not behave as designed on a Windows console (Hypothesis, §3.3); Ctrl+C at a cooked read | Console spike before slice 1 (§9.0), recorded in this plan; AC-24 steps 3 to 6; if it fails the reader design returns to the owner (no code merged on a failed spike) |
| An over-long pasted line is truncated into an accepted answer | Cap rule: `tooLong` is never an answer (§3.3); tests with 4,095 spaces plus the answer |
| A panic in the prompt read goroutine escapes `cli.run`'s recover | The goroutine has its own `recover` giving `failed`; test with a panicking reader |
| Shared fake input between the real view and the prompts loses bytes | Private reader for the view via `viewTestConfig.input` (§9.1) |
| First line typed at the target prompt swallowed by the selection view's input reader still active after `Run` | [Evidence] the library cancels its input reader and waits for the read loop on shutdown (`tea.go`, `releaseTerminal`); the end-to-end behavior is a Hypothesis, covered by the spike and by AC-24 step 1 |
| The real GitHub bodies differ from the assumed shape (`visibility` absent, 422 text position, archived 403 text) | Fail-closed design: absent visibility fails revalidation; the 422 text is recognized in `message` or in `errors[].message` (§4.2), and any other shape still gives a safe "refused by GitHub"; an archived text mismatch falls to the probe row; AC-23 L1, L2 and stub tests of both shapes |
| The transport change alters delivered UC-01/UC-02 requests (handshake per request, HTTP/1.1 only) | Slice 1 alone; existing tests unchanged; proxy settings of `DefaultTransport` kept; trade-off recorded |
| Type-ahead window between the discard and the user reading the prompt | Accepted limitation (spec §10); AC-24 steps 5 and 6 record real behavior |
| A leftover read goroutine after a signal | Command returns at once, `main` exits; invariant tested and reviewed (§3.3) |
| `GotConn` not called does not equal "no byte sent" in some proxy setup | [Hypothesis, H-3] AC-18 with the production transport; if it fails the rule is conservative in the other direction only after `GotConn` (ambiguous), so a wrong `NotSent: false` never produces a false `failed` |
| 150-repository preview scrolls past the terminal | Spec S-3: printed in full, scrollback is the user's means; the warning is last, next to the prompt |
| A refresh token cannot be redacted from the preview | Q-2, A-7; low likelihood |
| No CI; Windows only | D-025; AC-26 waits for CI; the Unix pieces are compiled and vetted for linux and darwin |
| Live and manual ACs cannot be done by DEV or QA | §10; owner-run, evidence recorded on #13 |
| The plan changes no `exec` behavior, but a slice may find a gap | A-8: stop and return to the owner |

## 17. References

[Spec](../../specs/uc-04-change-visibility.md); [QA spec review](../../qa/spec-review-uc-04.md); [UC-06 plan](uc-06-implementation-plan.md) §3, §4.1..§4.3, §6.3, §6.6, §6.7; [UC-03 plan](uc-03-implementation-plan.md) §6, §7.1, §7.2; [UC-06 slice 6 validation](../../qa/validation-uc-06-slice-6.md) section 10; [ADR-0002](../adr/0002-architecture-style.md), [ADR-0005](../adr/0005-github-api-access.md), [ADR-0007](../adr/0007-interactive-selection-ui.md), [ADR-0008](../adr/0008-exit-status-codes.md); [decisions](../../decisions.md) D-054..D-060.

## 18. QA Plan Review Disposition (revision 2)

All findings are adopted; none is rejected. SI-1..SI-5 are not applied to the spec: they are listed in §13 as proposed clarifications for the owner, to be written by the PO.

| Finding | Where |
|---|---|
| QA-P4-1 | §3.3 (cap rule, `tooLong`), §3.4, §3.5, §14 AC-12, §16 |
| QA-P4-2 | §9.1, §14 AC-14, §16 |
| QA-P4-3 | §3.3 (recover, test), §16 |
| QA-P4-4 | §4.2, D-8 |
| QA-P4-5 | §2, §5 |
| QA-P4-6 | §2, §10.1, §15 |
| QA-P4-7 | §4.2 |
| QA-P4-8 | §3.3, D-5, AC-12 row |
| QA-P4-9 | §3.3 (spike), §9.0, §9.1 point 5 |
| QA-P4-10 | §5 |
| QA-P4-11 | §4.2 (errBlocked), §4.5, §14 AC-18 |
| QA-P4-12 | §4.2 |
| QA-P4-13 | §4.2, §4.5 |
| QA-P4-14 | §14.1 |
| QA-P4-15 | §3.5, §6.1 |
| QA-P4-16 | header labels, §9 (dead code until slice 5) |
