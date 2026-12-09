# QA Plan Review: UC-06 Bulk Execution Safety and Result Report

- **Plan:** [uc-06-implementation-plan.md](../architecture/plans/uc-06-implementation-plan.md), Proposed, 2026-12-08
- **Spec:** [uc-06-execution-safety-and-report.md](../specs/uc-06-execution-safety-and-report.md), Approved (D-054)
- **Issue:** [#12](https://github.com/LorenaMuralha23/repops/issues/12)
- **Review date:** 2026-12-08
- **Type:** plan review. No UC-06 code exists, so no UC-06 behavior is validated. Two assumptions of the plan were tested with throwaway programs outside the repository (section 8).

## 1. Verdict

**Changes required. Return to DEV before owner approval.**

The core design is sound: observations come in and the executor owns the classification, the copy requirement comes from the confirmed operation, `Change` has one call site, positive evidence is required at every gate, and no slice gives the binary a way to delete anything (no production caller, and the adapter allowlist on `main` holds only the four existing endpoints).

Four points must be fixed first. Two are mechanisms that do not do what the plan says (resend and quoting, both reproduced). One safety rule is enforced only by convention. One group of safety rules has no test that would fail. All can be fixed in the plan text; none needs a redesign.

## 2. Blocking findings

### QA-P6-01: the HTTP transport can still re-send a change request (plan 4.3, 6.3, 6.6)

The plan's only measure against automatic resend is a transport with keep-alives disabled. That covers HTTP/1.x reuse only. The existing client clones `http.DefaultTransport`, which attempts HTTP/2, and Go's HTTP/2 transport re-sends a request by itself after `RST_STREAM REFUSED_STREAM` or `GOAWAY`, up to 7 retries, for any method whose body is absent or rewindable. That covers `DELETE` (no body) and `PATCH` (`http.NewRequest` sets `GetBody` for a byte reader). Disabling keep-alives does not turn this off.

Reproduced (Go 1.27.4, loopback TLS server that refuses the first two streams):

```
DELETE, h2, keep-alives disabled, 2 refusals: server received 3 attempt(s); status=204 proto="HTTP/2.0"
PATCH,  h2, keep-alives disabled, 2 refusals: server received 3 attempt(s); status=204 proto="HTTP/2.0"
DELETE, HTTP/1.1 only, closed without answer: server received 1 attempt(s)
```

The protocol says a refused stream was not processed, so this is not a proven double execution. It still breaks "a change request is never re-sent" (FR-35, spec 4.3), it relies on the server honoring that promise for a permanent deletion, and the executor never sees it. The proposed proof ("#13 proves with a stub that the server receives at most one request") would pass against an HTTP/1.1 stub and miss it.

**Required:** the port contract of 4.3 and 6.6 states that change requests go through a transport restricted to HTTP/1.1, with keep-alives disabled, no `Idempotency-Key` header, and still wrapped by the network allowlist and the no-redirect rule. #13 and #14 test it against a TLS stub that offers `h2`, asserting that HTTP/1.1 is negotiated and exactly one request arrives when the connection is dropped.

### QA-P6-02: the Windows restore-command quoting allows command injection (plan 7, D-3)

PowerShell treats U+2018, U+2019, U+201A and U+201B as single quotes, and U+201C, U+201D and U+201E as double quotes. The plan sends a path with a "typographic quote" to a single-quoted form and doubles only "embedded single quotes". Doubling only the ASCII quote leaves the other four able to end the string. U+2019 is common in real folder names (an apostrophe typed by a word processor or a phone).

Reproduced on PowerShell 7.7.0 and Windows PowerShell 5.1, same results:

| Path content, quoted as planned | Result |
|---|---|
| U+2018, U+2019, U+201A or U+201B in a normal name | Parse error: the command is unusable |
| The same character followed by `; Write-Output INJECTED; #` | `INJECTED` runs as a second command |
| U+201C, U+201D or U+201E inside double quotes, same payload | `INJECTED` runs as a second command |
| All five single-quote characters each doubled (proposed fix, 15 cases) | Path round-trips exactly; nothing else runs |

**Required:**

1. Name the code points. The double-quoted form is used only if the path holds none of `$`, backtick, `%`, U+201C, U+201D, U+201E (an ASCII double quote cannot occur in a Windows path; if one appears, use the placeholder).
2. In the single-quoted form, double each of U+0027, U+2018, U+2019, U+201A and U+201B with itself.
3. Tests run the generated lines in real shells and check that the argument received equals the path byte for byte, with hostile cases: each code point above, `$`, backtick, `%`, `&`, `;`, `(`, `)`, `^`, `!`, spaces, a leading `-` in the repository name. "A folder with spaces" alone (plan 7) would pass with the defect present.

### QA-P6-03: "only after an accepted confirmation" is enforced by convention only (plan 3, D-2)

`plan.NewPreview(op, anySlice).Accept()` yields an executable `Confirmed` from any list, with no confirmation value at all. ADR-0002 item 3 says the confirmed set "can only be built from a `Preview` plus a successful `Confirmation`", and AC-24 repeats it. Under D-2(a) the first command that forgets the prompt, or ignores its answer, deletes. "`Accept` callers are a review item" is not a structural control for the one step that authorizes a permanent deletion.

**Required:** `core/plan` builds `Confirmed` only from the typed answer, for example `Preview.Confirm(answer string) (Confirmed, bool)` implementing BR-04 (delete and make public: the eligible count; make private: `y` or `yes`; anything else: no). Prompting and reading input stay in #13 and #14. This is a few lines, ADR-0002 item 1 already places BR-04 parsing in `core/plan`, and tests cover wrong, empty and zero-eligible answers. If the owner prefers D-2(a), the deferral of ADR-0002 item 3 and of that AC-24 clause must be approved explicitly, and AC-24 cannot be reported as met in #12.

### QA-P6-04: two safety rules have no test that would fail (plan 3, 6.7, 8)

1. **A sent change request is not cancelled.** AC-15 says "interrupt injected from inside each fake call". A scripted operation that ignores its context returns the same result whether `Change` received the detached context or the signal context, so the main regression would pass. **Required:** the test operation, copier and gateway fakes honor the context as the adapters will; after injecting the interrupt inside `Change`, the 403 probe and `CheckState`, the test asserts that the context received is still not done and has a deadline.
2. **The operation passed to `Execute` must be the confirmed one.** Plan 3 lists six refusals; AC-21 and the plan's row for it test four. The `Kind()` mismatch (a visibility change confirmed, a delete operation passed) and delete-with-copy without a copier have no test. **Required:** one test each, with an empty step log, including a mismatch of target visibility and of destination folder only.

## 3. Non-blocking findings

Each should be fixed in the plan or carried into the slice named.

| ID | Finding | Suggested change |
|---|---|---|
| QA-P6-05 | Pre-execution precedence (6.5, D-5). `refreshIfNearExpiry` checks "error and context done" before "rejected". Reused as is, a rejected refresh with an interrupt reads "interrupted", against S-11 (a 4.2 reason wins). The plan also does not say that no refresh is sent if the interrupt arrived before it | State the order: load, token mismatch, save failure, rejection, then interrupt. The interrupt check looks at the signal context, the abort at the request context (own timeout). `Guard` behavior stays unchanged. Slice 4 tests rejection plus interrupt, and interrupt before the refresh |
| QA-P6-06 | `ProbeForbidden` returns "interrupted" whenever the context is done, even if the probe already answered 401 or a rate limit. `ProbeAccess` must not copy that, or a batch stop loses to the interrupt (plan 6.7, AC-15 last clause) | Classify an answer that arrived first; "interrupted" only for an aborted request. Test: rate limit from the probe plus interrupt |
| QA-P6-07 | D-6 adds a goroutine that writes output. A panic there is not covered by `Execute`'s `recover` and would end the process, possibly with a delete in flight and no report | Give the `AfterFunc` body its own `recover`; keep it away from report data; await it through a done channel (the stop function of `AfterFunc` does not wait). Set the "change in flight" flag before the final interrupt check |
| QA-P6-08 | The `Observer` interface is listed in plan 2 but never specified, although it carries the progress line, its write error and the in-flight flag. No test is listed for the stopping notice or its "waiting for the request" variant (S-10) | Specify it in plan 4; add `cli` tests for both notices |
| QA-P6-09 | `CheckState` returns a verdict (`StateApplied`/`StateNotApplied`), so S-7 "positive evidence about the confirmed identifier" is invisible to the executor. A 404 by name read as "deleted" would give `succeeded`. The plan names this risk but only as a general hand-off | Either return the observed identifier and state and let the executor compare, or write the rule into the port contract and give #14 and #13 an explicit criterion: identity by stable identifier, name-only evidence is never "applied" |
| QA-P6-10 | `RepoState` booleans default to false, so a response without `fork` or `archived` "matches" a repository that is neither. Plan 4.2's completeness list omits both; plan 6.4 leaves it to the #13 adapter | Make absence representable (pointer or tri-state) and treat it as incomplete in the core |
| QA-P6-11 | A 403, 401 or 429 that an adapter returns as `*UnexpectedError` (as `GetUser` does for 403 today) would fall into "other 4xx": "refused by GitHub", no probe, no batch stop | The executor treats the status like the typed error, or fails closed into the probe; one test each |
| QA-P6-12 | Plan 2 puts `Outcome` in `exec/report.go` (slice 2) while `status.Classify` takes outcomes in slice 1. Zero values are specified for observations but not for `Outcome`. ADR-0008 item 2 names `Classify(phase, outcomes)` | Define `Outcome` where slice 1 compiles; its zero value is never success and `Classify` counts any unknown value as undone; test it; record the signature in D-8 |
| QA-P6-13 | Crash bookkeeping: the plan does not say how "in progress" is tracked. A panic after an entry is recorded must not turn `succeeded` into `unknown`, and a panic in the spacing wait is "not started". The minimal fallback list after a rendering panic is not said to be sanitized and redacted | State the marker (set at "started", cleared when the entry is recorded) and that the fallback list is sanitized |
| QA-P6-14 | AC-30 uses a failing writer, which passes with or without the SIGPIPE handling of D-7 | Add a Unix child-process scenario that closes the read end of standard error mid-batch and expects the report path, not death by signal (CI) |
| QA-P6-15 | AC-26 "nothing between the last revalidation and the delete": a wait placed there does not appear in a step log | With `synctest`, assert zero time between the final read returning and `Change` starting, for all three operations |
| QA-P6-16 | AC-12 is planned at core level only, but it asserts the exit status, "asks to log in again" and that no sentinel appears. The AC-14 row omits a repository-specific 403 on the state check (stays `unknown`, batch continues) | Add the `cli` level to AC-12 and the case to AC-14 |
| QA-P6-17 | AC-20 "crash after the last repository" has no injection point: no fake is called after the last change | Name it (observer or renderer) |
| QA-P6-18 | Limits of the offline tests: AC-03 "redirect target never requested" cannot fail with a fake; AC-23 "no verified copy folder exists" is true by construction of the scripted copier; the second real interrupt is checked only where AC-23 can send one | Record these three as not verified in #12 and carry them to #13/#14 |
| QA-P6-19 | Restore commands, remaining points: a relative or `-` leading path can be read as an option; unquoted `<folder>` and `<new-remote>` placeholders are redirection syntax in every target shell; a PowerShell-form line pasted into cmd is not protected; redaction, not only sanitizing, can alter a path | Require an absolute copy path (or `--`), use placeholders without angle brackets, keep the PowerShell-only line next to the command, and use the path placeholder when redaction would change the path |
| QA-P6-20 | The network allowlist matches exact paths. #13 and #14 must extend it for `/repos/{owner}/{repo}`, and the plan's contract does not mention it | Add to 4.3: the path is built from the confirmed snapshot, owner and name are validated as single path segments, and anything else is blocked before a connection |
| QA-P6-21 | Redaction set: plan 6.5 lists "old and new" tokens. Refresh tokens and, after a delete-permission upgrade, the earlier token are also credentials of the run | Include them; the token pattern does not catch encoded forms |

## 4. Safety rules: structural or by convention

| Rule | Assessment |
|---|---|
| Only the confirmed set is processed | Structural once `Execute` runs (private copy, no listing access). Building the set is convention: QA-P6-03 |
| No delete without positive copy success and a final passing revalidation | Structural: one call site, exact positive values, requirement taken from the confirmed operation, slice 2 refuses delete-with-copy. Tests AC-06, AC-26, AC-28, AC-29 would catch a broken gate; timing needs QA-P6-15 |
| Unknown never becomes success | Mostly structural (non-zero positive values). Gaps: QA-P6-09, 10, 11, 12 |
| No automatic retry | Structural in the executor. **Not** in the transport: QA-P6-01 |
| Interrupt | Points are right. Untested detachment: QA-P6-04; precedence: QA-P6-05, 06 |
| Crash | Right design. QA-P6-07, 13 |
| Output failure | Right design, precedence matches 4.9. Unix path untested: QA-P6-14 |
| Kill or closed terminal | Rests on step order; the real check is in #14 |

## 5. Acceptance criteria coverage

Every AC-01..AC-30 has a row in plan 8. Rows judged adequate as planned: AC-01, 02, 04..11, 13, 16..19 (19 subject to QA-P6-02), 27..29. Gaps: AC-03 (QA-P6-18), AC-12 and AC-14 (QA-P6-16), AC-15 (QA-P6-04, 08), AC-20 (QA-P6-17), AC-21 (QA-P6-04), AC-22 (QA-P6-21), AC-23 (QA-P6-18), AC-24 (QA-P6-01, 03), AC-26 (QA-P6-15), AC-30 (QA-P6-14). AC-25 stays unverified until CI (D-025).

## 6. Spec problems and assumptions raised by DEV

| ID | Real? | QA resolution | Owner needed? |
|---|---|---|---|
| SP-1 | Yes: 4.6 needs message plus hint, 4.11 allows no such form (FR-19 and FR-31 also require both) | D-4(b) | **Yes**: adds a fixed phrase to approved spec text |
| SP-2 | Yes: "the copy path" is singular while several copies can exist | D-3(a) for the path choice | **Yes**, as part of D-3: a one-line clarification of 4.12 |
| SP-3 | Yes, and it is inherent: 4.9 already says detection relies on the standard error progress line, and AC-30 describes that write | Accept; add the limitation to spec 10: a failure of standard output alone is found only at the report | **Yes** for the text; no behavior change |
| A-1 | Yes: "global 403" in 4.10 cannot be known without the probe | Accept. SSO needs no probe. A repository-specific or undetermined result stays `unknown` and the batch continues (test it) | No. PO may note that AC-07 can show a state check plus a probe |
| A-2 | Yes: a wording gap | Accept: no byte of the change request was sent | No |
| A-3 | Yes: 4.5 and 4.9 both could apply | Accept: matches D-054 OQ-4 (no copy running, no change sent). A stop already returned by the first probe still wins | No |
| A-4 | Minor | Accept: display order, identical to processing order for the others | No |

## 7. Decisions D-1..D-9

| # | QA position |
|---|---|
| D-1 | **Support (a)**, with QA-P6-09, 10, 11 and the contract additions of QA-P6-01 and QA-P6-20 |
| D-2 | **Do not support (a).** BR-04 check inside `core/plan` (a narrower form of (b); input stays out of #12). See QA-P6-03 |
| D-3 | **Support (a)** for which path. **Reject the quoting as written** (QA-P6-02). Placeholder fallback is right |
| D-4 | **Support (b)** |
| D-5 | **Support (a)**: aborting a rotation can disconnect the user, and 4.9 allows aborting reads only. Condition: QA-P6-05 |
| D-6 | **Support (a)**, with QA-P6-07 |
| D-7 | **Support (a)**: caught signals are reset in the child, ignored ones are not. Condition: QA-P6-14 |
| D-8 | **Support**, adding: `Classify` signature (ADR-0008 item 2) and the location of the confirmed set (ADR-0002 item 1 lists it under `core/exec`, the plan puts it in `core/plan`) |
| D-9 | **Support (a)** slicing; intermediate states are safe. Fix QA-P6-12 for slice 1. The standing authorization is purely the owner's choice |

## 8. Evidence and limitations

- Read: the plan, the spec, the UC-06 spec review (in part), ADR-0002, 0005, 0006, 0008, the test strategy, related requirements and business rules, and the code the plan builds on (guard, probe, permission, ports, GitHub client and classifier, text, selection, signals, `main`, gateway fake).
- Plan claims about existing code that were checked and hold: the signal subscription stays active after the first signal (`os/signal` source), redirects are disabled, redaction lives in the GitHub adapter, `selectRepositories` returns the session and the selected set.
- HTTP resend: a scratch module with a minimal HTTP/2 server on loopback, Go 1.27.4, `go test -v`; output quoted in QA-P6-01. `GOAWAY` was read in the source, not reproduced. github.com was not contacted.
- Quoting: scratch scripts run with `pwsh` 7.7.0 and `powershell.exe` 5.1.26100; they only wrote strings to the pipeline. cmd and POSIX forms were assessed by reading, not run.
- Not run: the repository test suite (no code changed). No Unix behavior was observed. No GitHub write, commit or board change was made.

## 9. Re-check of revision 2 (2026-12-08)

Sections 1 to 8 describe revision 1 and are kept as the record.

### 9.1 Verdict

**No blocking finding remains. The plan can go to the owner, after two one-line corrections (QA-P6-22 and QA-P6-23) so that D-10 is not decided on a wrong statement.** Neither affects code built in #12, which contains no HTTP code. No UC-06 behavior is validated; none exists.

### 9.2 Status of QA-P6-01..21

| Findings | Status |
|---|---|
| QA-P6-01 | **Resolved as a contract** (4.3, with the `h2` stub test). The settings recipe in 6.3 is wrong: QA-P6-22 |
| QA-P6-02, 19 | **Resolved.** The rules of 7.1 were run in real shells (9.6) with no failure |
| QA-P6-03 | **Resolved**: `Preview.Confirm(answer)` is the only constructor |
| QA-P6-04 | **Resolved**: fakes honor the context, AC-15 asserts a live context with a deadline, AC-21 covers the three kinds of mismatch and the missing copier |
| QA-P6-05..08 | **Resolved** (5, 6.5, 6.7, 4.1, AC-15 row) |
| QA-P6-09..13 | **Resolved** (`EvidenceID` plus contract rule, three-valued booleans, untyped statuses, `Outcome` in `core/status`, in-progress marker) |
| QA-P6-14..18, 20, 21 | **Resolved** (AC rows, 8.2, 4.3, 6.5) |

### 9.3 New findings (non-blocking)

| ID | Finding | Suggested change |
|---|---|---|
| QA-P6-22 | **The 6.3 settings do not give HTTP/1.1 on a clone of `http.DefaultTransport`**, which is how the adapter builds its transport. The clone carries `TLSClientConfig.NextProtos = [h2 http/1.1]` (observed on the production constructor), so with the four listed settings the client still offers `h2`, a server that supports it selects it, and every request fails: with the stub offering `h2`, `DELETE`, `PATCH` and `GET` all negotiated `h2`, delivered 0 requests and ended in error. It fails safe (nothing is deleted), but no change request would work. Adding `NextProtos = ["http/1.1"]` gave HTTP/1.1 and exactly one delivery. The DEV scratch result differs, presumably because its TLS configuration was built from scratch (not verified) | Add the `NextProtos` setting to 6.3. In 4.3, require the `h2` stub test to use the production constructor and to add only the test root certificate to its TLS configuration; a test that replaces the whole configuration passes while production fails |
| QA-P6-23 | **D-10(a) does not make "never re-sent" true.** With the whole client on HTTP/1.1 and connection reuse kept for reads, Go still replays a `GET` on a reused connection that closes without an answer: the second `GET /user` was received 2 times; with keep-alives disabled, 1 time | In D-10(a), disable keep-alives for the whole client too. One transport then serves every request, which also removes the need for a separate change transport. The cost is one TLS handshake per request; there are few |
| QA-P6-24 | The 4.3 allowlist rule covers `/repos/{owner}/{repo}` only. A deletion state check by identifier (4.3, `EvidenceID`) needs another path | Name it for #14 (for example `GET /repositories/{id}`, identifier from the confirmed snapshot). #14 must also decide whether a 404 by identifier is positive evidence, since GitHub can answer 404 when access is lost |
| QA-P6-25 | Test details. (a) 6.5 decides "aborted" by the request context being cancelled: a deadline on that context must not read as interrupted, and the AC-12 row has no timeout case. (b) The 7.1 argument helper must be a native executable; a script shim would re-expand the text | Add the case and the note |

### 9.4 Delivered code (plan 6.3, "Existing delivered code")

The claim is **correct, and now reproduced** with a scratch copy of the adapter against a loopback server offering `h2`:

| Server behavior | `RequestDeviceCode`, `PollDeviceToken`, `RefreshToken`, `GetUser`, `ListOwnedRepositories` |
|---|---|
| `REFUSED_STREAM` twice | each received 3 times |
| `GOAWAY` (last stream 0) twice | each received 3 times |
| Connection dropped without an answer | each received once |

**No delivered requirement or acceptance criterion was found to be violated.**

- FR-35 concerns change requests; `main` cannot send one (allowlist).
- The "not re-sent" criteria and rows of UC-01 and UC-02 are about network failures, timeouts, server errors, redirects and rate limits. A dropped HTTP/2 connection is not re-sent (table above), and a response with a status is not retried by this logic.
- What is **not strictly true** are the general sentences: UC-01 4.3 ("does not automatically re-send failed requests", D-033), UC-02 4 step 3 ("none is re-sent automatically"), the `ports.GitHubGateway` comment ("at most one request") and the adapter comment ("never re-sent"). The exception needs the server to refuse a stream or send `GOAWAY`, which per the protocol means the request was not processed. Whether GitHub has ever done so to RepOps is unknown.
- One further case is possible only if HTTP/1.1 is in use (for example through a proxy): a `GET /user`, including the "one read-only probe", can be replayed on a reused connection. It is a read.

Impact today: none on data or safety. D-10 is the right place to close it.

### 9.5 Positions

| Item | QA position |
|---|---|
| D-1 | Support (a) |
| D-2 | **Support (a)** (`Confirm`). Tests should include `+3`, `3.0`, non-ASCII digits, a CRLF line ending and a non-ASCII look-alike of `yes` |
| D-3 | **Support (a)** with 7.1 |
| D-4..D-9 | Support the recommendations; D-8 should record the transport settings as corrected by QA-P6-22 |
| D-10 | **Support (a), with keep-alives disabled for the whole client** (QA-P6-23) and the setting of QA-P6-22; the PO adds it and its stub test to #13. (b) is acceptable if #13 should stay narrow. Not (c): it rewrites approved wording to fit a default |
| A-5 | **Accept.** BR-04 states white-space trimming only for the number, FR-18 and FR-23 verification stay satisfied, and both readings cancel rather than proceed. It is visible to the user ("y " with a trailing space cancels), so show it to the owner with D-2; the heading in plan 12 should not suggest QA had already accepted it |
| SP-1 text | **Support.** The three "Old" strings match the spec; FR-19 and FR-31 (message plus hint) are still met |
| SP-2 text | **Support.** It adds the placeholder behavior, so label it with the decision that approves it. AC-19 stays valid |
| SP-3 text | **Support.** Documents existing behavior |

The spec text changes need the owner's approval, then the PO applies them.

### 9.6 Evidence and limitations

- Transport: Go 1.27.4, `go test -v` on a copy of `internal/` outside the repository with QA test files added; loopback only, github.com not contacted.
- Quoting: PowerShell 7 and Windows PowerShell 5.1, 57 paths each, and cmd, 34 paths on the double-quoted form, with `git` replaced by a native program that printed its arguments: every argument equalled the path and nothing else ran. POSIX form: 26 paths inside Git's `sh` on Windows, no failure. Not run on Linux or macOS.
- The repository test suite was not run (no code changed). No commit, board change or GitHub write.
