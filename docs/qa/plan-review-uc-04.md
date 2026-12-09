# QA Plan Review: UC-04 Change Repository Visibility in Bulk

- **Plan:** [uc-04-implementation-plan.md](../architecture/plans/uc-04-implementation-plan.md), Draft revision 1, 2026-12-09 (uncommitted on branch `docs/13-uc-04-plan`)
- **Spec:** [uc-04-change-visibility.md](../specs/uc-04-change-visibility.md), Approved (D-060); [QA spec review](spec-review-uc-04.md)
- **Issue:** [#13](https://github.com/LorenaMuralha23/repops/issues/13)
- **Review date:** 2026-12-09
- **Type:** documentation review of a plan. No UC-04 code exists, so no UC-04 behavior is validated. Claims were checked against the code on `main` by reading it, and three plan assumptions were tested with a throwaway program outside the repository (section 8). No repository file other than this review was written; no commit, push or board change.

## 1. Verdict

**REJECT. Return to DEV for plan text fixes (three blocking findings); then re-review.** No redesign is needed.

The architecture is sound and fits the delivered code. The operation reports observations and `exec` keeps every classification table; `Preview.Confirm` stays the only gate; `runBatch` stays the only caller of `Execute`; the HTTP/1.1 transport goes first and alone; the preview and prompts make no GitHub request; the dependency direction is correct; the traceability table covers AC-01..AC-28. The reader design (one-byte, unbuffered, racing `ctx.Done`) is workable.

The three blocking points are: a hole in the BR-04 gate that the plan calls impossible (QA-P4-1), end-to-end tests of slice 5 that the plan promises but whose seams it does not provide and that cannot work as described (QA-P4-2), and a goroutine that escapes the crash handler of ADR-0008 (QA-P4-3). Everything else is non-blocking text, evidence or test-design corrections, plus items that only the owner can decide (section 6).

## 2. Blocking findings

### QA-P4-1: an over-long input line can be accepted as the confirmation (plan 3.3 step 4, 3.5, 6.3)

Plan 3.3 caps a line at 4,096 bytes and says "a longer line returns what was read, which is never a correct answer". That is false. `Preview.Confirm` ignores surrounding white space (`strings.TrimSpace(answer) == strconv.Itoa(eligible)`, read in `internal/core/plan/preview.go`). A line of 4,095 spaces, then `3`, then more text, then Enter returns its first 4,096 bytes (spaces plus `3`), and `Confirm` accepts it for 3 eligible repositories. The same holds for the target prompt (`TrimSpace`, then `public`) and, with `y` followed by trailing garbage beyond the cap, for the private gate (`isYes` removes only the line ending, so that one is safe, but the rule must not depend on it). A paste from an untrusted source can be built this way, and the make-public gate is the one protection of an irreversible-in-effect action (spec 9).

**Required:** an over-long line is never an answer. Define a fourth result (for example `tooLong`) or return `answered` with a value that no gate can accept; at the confirmation it cancels (`4`), at the target prompt it asks again after a discard. Add a test with `4,095 spaces + "3" + "x\n"` at the confirmation (cancels, nothing starts) and the same with `public`. Remove the sentence "never a correct answer".

### QA-P4-2: the slice 4 and 5 tests cannot be built as described; the seams are not in the plan (plan 3.1, 9, 14: AC-03, 08, 12, 13, 14, 15, 20; 10.1)

Three verified obstacles. None is mentioned.

1. **The selection view's input reader outlives a pipe.** [Evidence, read in `cancelreader@v0.2.2` and `bubbletea/v2@v2.2.0`] For input that is not a file, the UI library falls back to a reader whose `Cancel()` returns false and cannot interrupt a blocked `Read`; after the cancel, the next bytes that arrive are read by the stale goroutine and dropped (`return 0, ErrCanceled`). `releaseTerminal` then waits up to its read-loop timeout. So a fake terminal whose single `In` pipe feeds both the real view and the later prompts loses the first chunk typed at the target prompt. Plan risk row 2 treats this only as a real-terminal question. Slice 5 end-to-end tests (AC-03 through dispatch, AC-12, AC-14, AC-15, AC-20) and the slice 6 Ctrl+Break child (stdin is a pipe there) hit it.
   **Required:** state the seam. The existing `viewTestConfig.input` hook (replaces the reader the view reads) can give the view its own private reader while `Terminal.In` serves the prompts; say that every test that runs the real view does so, and that the child scenario does the same.
2. **`synctest` and the real view.** AC-14 requires a controlled clock (`testing/synctest`, D-041) through the CLI dispatch. A Bubble Tea program on pipes inside a bubble is unproven (real I/O is not durably blocking; the library has its own timers). The plan names no selection seam.
   **Required:** choose and write down one of: a test-only selection step in `visibilityTestConfig` (the spec allows "the selection fake caller", spec section 7) for AC-14, AC-15 and AC-20, with the real view covered by the ACs that need it; or a recorded proof that the real view runs inside a bubble. Also say that the stub-based tests of slice 3 (AC-16, 18, 20.x, 28) run on the real clock, with the 1 s spacing counted in their duration, because a bubble cannot contain a real TLS stub.
3. **Blocked read goroutines at test end.** After `interrupted`, the plan leaves the reader goroutine blocked by design (3.3). Under `synctest` a goroutine left blocked fails the bubble, and elsewhere it keeps reading the fake. **Required:** the fake terminal's `In` must be closable, every test that ends with `interrupted` or `failed` closes it in cleanup, and a leak check (as `leak_test.go` in the adapter package) asserts the goroutine ended. The "after `interrupted` or `failed`, `ask` is never called again" invariant needs a test that calls `ask` after the cancel and fails the build of that test if a second read starts (a counting reader).

### QA-P4-3: the read goroutine escapes the crash handler (plan 3.3, 8; ADR-0008 item 3)

`cli.run` recovers panics only on the goroutine that calls it. A panic in the goroutine that `ask` starts (a reader of a fake or a future terminal type) is not recovered: the process dies with the Go stack trace and exit status 2, which ADR-0008 forbids (panic before confirmation: short error, no trace, exit `1`) and which would be indistinguishable from a usage error. UC-03 solved the same problem for library goroutines with `safeCmd`.

**Required:** the read goroutine has its own `recover` that turns a panic into `failed` (value discarded, never printed), and a test with a reader that panics shows `crashMessage`, no trace, exit `1`, nothing started.

## 3. Non-blocking findings

### QA-P4-4: the new port contradicts "Exactly three ports" and the plan does not say so (plan 4.2, D-2, D-8)

ADR-0002 item 2 reads "Exactly three ports" (`GitHubGateway`, `LocalCopier`, `CredentialStore`). `ports.RepositoryGateway` is a fourth interface. D-8 calls it "a second interface of the GitHub port", which is a reasonable reading, but it is a change to an Accepted ADR and must be presented as one. State the proposed wording ("one GitHub port, two interfaces, one adapter") and that it is an amendment the owner approves. Opinion on D-2 is in section 5.

### QA-P4-5: the allowlist test that exists today constrains how the pattern is stored (plan 5, 9 slice 2)

`TestProductionClientConfiguration` (`internal/adapters/github/client_test.go`) asserts `len(tr.allowed) == 4` and iterates the entries. If the `/repos/{owner}/{repo}` pattern is appended to `allowed`, that delivered test fails and the plan's statement "UC-01/UC-02 tests unchanged" is false. Specify a separate field for the pattern (the list stays at four exact entries), or list this test as a justified edit. Also keep `DELETE /repos/o/r` in the refused list of `TestAllowlistRefusesEverythingElse`: it stays refused because only `GET` and `PATCH` are added.

### QA-P4-6: only one `TestMain` can exist in package `cli` (plan 2, 10.1)

The plan adds `visibilityharness_test.go` with a `TestMain` that checks `REPOPS_VISIBILITY_HARNESS`. `internal/cli/selectharness_test.go` already holds the package's only `TestMain` (it dispatches the argv helper, the batch child, the select child and the select harness). List that file as an edit (a few lines, as slice 6 of UC-06 did) and the new file as helper functions only. The AC-22 grep "`os.Exit` appears only in `cmd/repops`" must be scoped to non-test files, since the existing harnesses call it from `TestMain`.

### QA-P4-7: the evidence behind D-2 is wrong (plan 4.2)

"about 150 references in 17 test files typed `ports.GitHubGateway`". Measured on `main`: `ports.GitHubGateway` appears 6 times in `_test.go` files; `testfakes.Gateway` appears 260 times in 19 test files, but those are struct constructions that do not break when the fake gains methods. Extending the interface would force two new methods in `testfakes.Gateway`, its contract (`gateway_contract.go`) and `stageAdapter`, not a mass edit. D-2(a) still holds on interface-segregation grounds (the guard, listing, permission and probe code need only the five existing methods) and because the spec itself suggests it (P-9). Correct the numbers and the argument.

### QA-P4-8: the case against `bufio` is overstated (plan 3.3, D-5)

"A `bufio.Reader` would read past the end of the first line of a two-line paste" is true for pipes and for the fake terminal that AC-12 case 2 requires. On a real terminal in cooked mode the OS already returns one line per read (the Unix line discipline, and `ReadConsole` with line input on Windows), so `bufio` would probably not over-read there either. The one-byte reader is still the right choice (stateless across prompts, correct for any input that delivers several lines in one read, and the only design AC-12 case 2 passes with a fake), but the text must say that this is the reason, and mark the real-terminal claim as a Hypothesis, as the paragraph on Windows already does. Add a mutant to the test list: replacing the reader with a `bufio.Reader` must fail AC-12 case 2.

### QA-P4-9: the Windows console spike needs an owner, a method and an exit criterion (plan 3.3, 9 slice 4, 16)

The spike decides D-5 but the plan does not say who runs it. DEV cannot type or paste interactively, so either the owner runs it or it is automated: a child process with its own console, with key events injected through `WriteConsoleInput` (for example `public`, Enter, `3`, Enter as one block), doing one-byte reads and then the discard. Notes from reading Go's `internal/poll/fd_windows.go` (`readConsole`, Go 1.27.4):

- Each `ReadConsole` asks for at most `len(b)` UTF-16 units, so one-byte reads are served from the console's cooked line, as the plan hypothesizes.
- `0x1A` (Ctrl+Z) at the start of a read returns zero bytes, which `poll` turns into `io.EOF`. So "Ctrl+Z, Enter" is likely an end of input and cancels (relevant to Q-3). The rest of that line (`\r\n`) stays in the runtime's own buffer, out of reach of `DiscardInput`, harmless because the command then returns.
- A `(0, nil)` read must not spin the reader loop: define it as retry-with-bound or `failed`.
- The spike should also check that `DiscardInput` (`FlushConsoleInputBuffer`) does not block while a read is pending on the cancel path (A-2), and what a pending cooked `ReadConsole` does on Ctrl+C.

Run the spike first (before slice 1), since it is cheap and the answer can reshape slices 4 and 5; record the result in the plan, not only in a PR. Anything that needs a human (Windows Terminal paste marking, Ctrl+C behavior) is AC-24 and belongs to the owner. The slice 6 Ctrl+Break child reads from a pipe, so it proves the signal path and not the console read; say so.

### QA-P4-10: the AC-17 test needs a negative control and exact reach-in steps (plan 5)

Verified in a throwaway program (section 8): the plan's transport negotiates HTTP/1.1 against an `h2` stub, and a default clone negotiates `h2`. Three corrections:

1. With `Protocols` set to HTTP/1 only, the transport ignores `TLSClientConfig.NextProtos` and sends no ALPN, so the server sees `NegotiatedProtocol == ""`, not `"http/1.1"`. The plan's assertion `!= "h2"` plus `ProtoMajor == 1` is right; the spec's wording "HTTP/1.1 is negotiated" must be tested as exactly that, not as `== "http/1.1"`. State it, so DEV does not write the wrong assertion.
2. Add a negative control in the same test file: a client built from an unrestricted clone of `DefaultTransport` against the same stub negotiates `h2`. Without it the test cannot be shown to fail when the restriction is removed, and the stub's `h2` offer is unproven.
3. `newTransport` returns a `*http.Transport` with a non-nil `TLSClientConfig` (needed for `NextProtos`); the test reaches it through `Client.http.Transport.(*allowlistTransport).base.(*http.Transport)` and must create a `x509.CertPool` when `RootCAs` is nil (appending to nil does not work). Each of the five settings is also asserted on `New()` directly, as planned; each one separately is defense in depth, none is individually provable by behavior.

### QA-P4-11: "a name that cannot resolve" is a flaky test (plan 4.5, AC-18)

DNS behavior of an unresolvable name depends on the resolver, a captive DNS or a long timeout on Windows. Use the closed port for "no connection obtained" and, for the DNS path, an in-package override of the cloned transport's `DialContext` that returns a `*net.DNSError` (the production constructor is unchanged). A TLS handshake failure (a stub with an untrusted certificate) is a second deterministic case for `NotSent: true`. Also test that `errBlocked` returned by the allowlist on a `PATCH` is mapped to `NetworkError{NotSent: true}`, not to `UnexpectedError{Status: 0}`: the existing `transportError` maps it to the latter, which `exec.change` would route to a state check and `unknown`, contradicting AC-19 ("never `unknown`").

### QA-P4-12: make the 422 recognition independent of where GitHub puts the text (plan 4.2 Hypothesis)

`parseGitHubText` reads only top-level `message`/`error`. If GitHub puts "A previous visibility change is still in progress" in `errors[].message` with a generic top-level `Validation Failed`, the 422 falls into "refused by GitHub" without the hint (safe, but AC-20.2 expects "try again later"). The plan proposes only a stub test of both shapes. Better: for the visibility `PATCH`, build the 422 `Detail` from `message` plus the first few `errors[].message` values (bounded, redacted, sanitized as `safeDetail` does), so the recognition holds in either shape and the live result stops mattering. The ADR-0005 text recorded is "Failed to update visibility. A previous visibility change is still in progress." and `exec` matches the lower-case substring, which is compatible.

### QA-P4-13: small adapter requirements to write into the plan (plan 4.2, 4.5)

- `SetVisibility` takes a string. It must reject anything other than `"public"` or `"private"` before any request (a `NetworkError{NotSent: true}`), not only "build the body from a fixed table".
- The `PATCH` with a non-rewindable body: `NopCloser` over a `bytes.Reader` sets no `GetBody` and leaves `ContentLength` at 0, which makes the request chunked (confirmed in the scratch program). The plan says it sets `ContentLength` explicitly; add a test that the request carries `Content-Length` equal to the body size and `Content-Type: application/json`, and has no `Transfer-Encoding`.
- `GetRepository` and `SetVisibility` use the same `Authorization`, `Accept`, `X-GitHub-Api-Version` and `User-Agent` headers as `GetUser`; say so, and that no header or URL ever reaches an error.

### QA-P4-14: map the UC-06 slice 6 re-verification items explicitly (plan 14)

Section 14 maps ACs. The task of #13 is the list of [validation-uc-06-slice-6.md](validation-uc-06-slice-6.md) section 10. Add a short table, item by item. QA's reading of where each lands:

| Item | Plan coverage | Verdict |
|---|---|---|
| 1 call site: `Deps.GOOS`, session, earlier token | AC-15 (slice 5), `GOOS` non-default closes QA-V103 for this site; earlier token is empty by S-9 | Covered. The "earlier token is passed" half is #14 |
| 2 real `Operation` meets the context contract | AC-28 (slice 3, 5). The copier half is #14 | Covered for the operation |
| 3 Unix child tests, `-race` | AC-26, CI | Not verifiable until CI; say "not verified" |
| 4 real closed pipe, stdout and stderr | OQ-8: stderr only, AC-25 B3, plan 10.2 | Covered as reduced by the owner |
| 5 owner's manual look (wrapping, notice, Ctrl+C, restore commands) | AC-25 steps B1, B2 | Restore commands: not applicable (no copy) |
| 6, 8 real copier, QA-V86/87/93 copier half | not applicable | #14 |
| 7 declined confirmation is `4` | AC-08, 09, 10 | Covered |
| 9 owner's gate on QA-V104 and QA-V107 | D-059 | Done, unrelated |
| QA-V94 invisible characters in `Sanitize` | not mentioned | `Sanitize` removes category Cf (U+200B, U+202E), which AC-21 lists; GitHub names are ASCII, so the preview shows nothing else. Note it, no work |

### QA-P4-15: sequence of the preview write, the discard and the prompt (plan 3.3, 3.5)

3.5 says the preview "or the zero-eligible path writes it with one write", and the layout in 6.1 shows the prompt as the last line. If the prompt is part of the preview write, the discard happens after the prompt is displayed, which breaks S-6 and AC-12 (recorder order: discard, then prompt). State: the preview text (without the prompt) is one write; `ask` then discards and writes the prompt. A test asserts the recorder order for both the target and the confirmation prompt.

### QA-P4-16: smaller points

- **Labels.** "Evidence" and "Assumption" are not among the statuses of CLAUDE.md (Hypothesis, Suggestion, Open question, Approved decision, Approved requirement, Implemented, Validated). The plan defines them in its header and the UC-06 plan did the same, so it is not blocking; keep each [Evidence] limited to "read in the code, not run", and map it to Implemented or Hypothesis when the plan is approved.
- **Dead code until slice 5.** Slice 2 adds `RepositoryGateway`, a `PATCH`-capable adapter method and an allowlist entry with no production caller until slice 5. Acceptable (UC-06 did the same) but say that the shipped binary can reach nothing new until slice 5.
- **Stdout vs stderr for the re-ask message** is SI-3, see section 5.
- **Hidden Unicode.** Scanned: the plan holds only U+00A7 and U+00B7 (category Po). No format, control, bidi or separator code point.
- **Personal data.** No local path or secret. The machine-account name appears in 10.3, as in the approved spec.

## 4. Coverage check

### 4.1 ACs and verification levels

All 28 ACs appear in plan section 14 with a level and a slice. QA's judgment of whether each level can prove it:

| AC | Plan level and slice | QA judgment |
|---|---|---|
| 01, 02, 10 | O, slice 5 | Can prove, if the seams of QA-P4-2 exist |
| 03, 08, 09 | O, slices 4 and 5 | Unit tests of the prompt functions prove them; the dispatch part needs QA-P4-2 (1) |
| 04, 05, 06, 07 | O, slice 4 (07 also 5) | Can prove. AC-04 with 150 repositories and a 100-character name is a pure rendering test |
| 11 | O, slices 4, 5 | Can prove; plus QA-P4-1 case |
| 12 | O, slice 4 | Can prove with a stateful fake; add the `bufio` mutant (QA-P4-8) |
| 13 | O, CI, M; slices 4, 5, 6 | In-process: can prove the ending rule. Real Ctrl+Break child on Windows: proves the signal path only (QA-P4-9). SIGINT/SIGTERM: CI |
| 14 | O, slice 5 | Needs the selection seam and `synctest` decision (QA-P4-2 (2)) |
| 15 | O, slice 5 | Can prove with the `batch` seam; the refreshed-token case appears only in the traceability table (section 14), not in the test list of section 7: add it there |
| 16, 18, 19, 27, 28 | S and O, slice 3 (and 2) | Can prove on a TLS stub with the real adapter and real `Execute`; QA-P4-11 for the DNS case |
| 17 | S, slices 1 and 2 | Can prove, with QA-P4-10 corrections |
| 20 | O and S, slices 3 and 5 | Two layers (D-6); see SI-1 |
| 21 | O, slices 4 and 5 | Can prove, except the refresh sentinel in the preview (SI-2) |
| 22 | R, slice 5 | Review list; QA will run the greps (scope per QA-P4-6) |
| 23, 24, 25 | L and M, owner, after slice 6 | Cannot be done by DEV or QA; the plan says so |
| 26 | CI | Waits for CI (D-025); stays "not verified" |

### 4.2 Plan statements checked against the code (all confirmed unless stated)

- `plan.Skip` precedence and the F4 tables for both targets (plan 3.5) match `internal/core/plan/eligibility.go`.
- `Preview.Confirm`: white space via `TrimSpace` (U+00A0 accepted), `03`, `+3`, `3.0` refused, `isYes` ASCII-only, line ending removal, zero eligible refused. As described.
- `exec.change`: the `ChangeAccepted` and `0, nil` routes, the 422 match on the `Detail`, the archived exact-text match, `NotSent` rows, `DeadlineExceeded` to state check, `stateCheckFailure`, StateNotApplied for visibility stays `unknown` (D-032). As described. The operation can satisfy these semantics.
- `exec.compare`: only a non-empty `Visibility` is required, so the `Read` rule of 4.3 (return an empty visibility for an invalid or disagreeing value) is the right place; `Private Flag` is additive and existing test literals are keyed (`exec/harness_test.go`, `cli/batch_test.go`).
- `exec.accepted` refuses an operation whose `Kind()` differs, and an unset kind. As described.
- `waitSpacing` is called before each revalidation (execute.go:128) for every operation, so the operation needs nothing for the 1 s spacing.
- `sendCapped`/`transportError` return `ctx.Err()` unwrapped before and after the request. As described. A deadline that fires before a connection (30 s) is reported as `ctx.Err()` (ambiguous), which is safe.
- `runView` discards input after the program is restored, before returning; `Terminal.In` is `os.Stdin` itself in production. As described.
- `selectRepositories` is the body the plan wraps; `checkPermission` takes the operation. A wrapper with `auth.OpList` leaves `runSelect`, `list` and their tests untouched.
- `cli.run` dispatches help and usage before the command runs; the top help uses `%-8s`; `TestTopLevelHelpListsCommands` uses `Contains`, so a wider column breaks nothing.
- Dependency graph (plan 15): `core/visibility -> exec, plan, ports, model`; `exec` does not import it; adapters import only `ports` and `text`; `cli` imports no adapter; `os.Exit` only in `cmd/repops` (non-test files). No cycle. `go.mod` needs no change (`net/http/httptrace`, `crypto/x509` are the standard library).
- Not as described: the "150 references" evidence (QA-P4-7); "tests unchanged" for the allowlist (QA-P4-5); a single `TestMain` (QA-P4-6).

## 5. Opinions on D-1..D-9, Q-2..Q-4, A-1..A-9 and SI-1..SI-8

**Decisions**

| ID | Opinion |
|---|---|
| D-1 | Support (a) `repops visibility`. The help-column change is cosmetic and no existing test asserts the lines |
| D-2 | Support (a), with the corrected argument (QA-P4-7) and an explicit statement that it amends "Exactly three ports" (QA-P4-4); owner approves the ADR wording |
| D-3 | Support (a). `core/visibility` keeps `exec` free of request knowledge; the wrapper keeps UC-03 tests untouched |
| D-4 | Support (a), strongly. Slice 1 first and alone; the body hardening is one line and verified (QA-P4-13). With the QA-P4-10 test corrections |
| D-5 | Support (a) after QA-P4-1, 3, 8, 9. The reader is the right design; its justification and its spike need the corrections above |
| D-6 | Accept (a) on substance; see SI-1: the owner acknowledges the deviation from the AC-20 header |
| D-7 | Support (a), on the D-042 conditions: commit and PR only after QA approves that slice, only on its branch, with a secret and personal-data scan; merges stay with the owner; any failed QA, new dependency, scope change or product-visible change returns to the owner. Slice 1 changes delivered UC-01/UC-02 transport behavior, but D-056 D-10 and D-060 already approved it, so it is inside the authorization |
| D-8 | Approve, adding the wording of the "three ports" amendment (QA-P4-4); the UC-01/UC-02 spec wording "never re-sent" is a PO edit |
| D-9 | Support (a). The harness is a test binary behind an environment variable, never in the shipped binary (QA-P4-6 for `TestMain`) |

**Questions**

- **Q-2 (refresh token in the preview):** see SI-2. Opinion: accept the plan's proposal, but only with an owner or PO wording change of AC-21.
- **Q-3 (manual step A9):** yes, as observation only. From Go's `readConsole`, Ctrl+Z then Enter on Windows very likely yields `io.EOF` (cancel); the observation confirms it in a real terminal.
- **Q-4 (L4 out):** agree, not reopened. QA-P4-12 removes the dependency on the live 422 shape.

**Assumptions:** A-1 (EOF with a partial line is an end of input, cancel) agree; A-2 (discard again at every non-batch ending) agree, harmless, and it supports AC-24 step 5 (nothing left for the shell), provided QA-P4-9 shows `DiscardInput` cannot block with a read pending; A-3 agree (SI-3); A-4 agree (matches spec H-2, fail closed); A-5 agree (Q-3); A-6 agree; A-7 agree (SI-2); A-8 agree and keep: a slice that needs an edit of `exec`, `plan`, `status` or `auth` stops; A-9 agree.

**Spec issues raised by DEV.** The spec is Approved (D-060). QA cannot approve a change to it; each item below needs the owner's or PO's recorded answer, and DEV must not edit the spec.

| SI | Judgment |
|---|---|
| SI-1 (AC-20 "real operation and adapter through the CLI dispatch") | Accept the two-layer proposal on substance: the dispatch is covered with the real operation and a fake port, the real adapter with the real operation, a stub and the real `Execute`; the gap is one line of wiring (`main.go`), covered by a `productionDeps` test that must also assert that `Gateway` and `Repositories` are the same non-nil client. AC-14 and AC-16 already say it this way; only AC-20's header differs. The owner records it as a clarification of AC-20 |
| SI-2 (refresh token in the preview) | Owner decision. The preview's only GitHub text is repository names; a refresh token would have to be in a name, and the raw form is caught by the token-shape pattern. Accept A-7, but AC-21 lists the refresh sentinel for the preview, "raw and encoded", which the plan cannot meet literally. The owner (via PO) rewords AC-21 for the preview and prompts to "the access token and token-shaped values". The alternative (a store read after the guard) contradicts the plan's own no-store-read assertions and is not recommended |
| SI-3 (stream of the re-ask message) | Accept standard output: the spec puts the dialogue (preview, warnings, prompts) on standard output and cancel and error messages on standard error; a hint to retype belongs to the dialogue, and a user who redirects standard error would otherwise not see it. Record as a clarification |
| SI-4 (no end-of-input manual step) | Accept the observation-only step A9. The owner adds it to "Manual steps A" |
| SI-5 (`private` contradicts `visibility` in the `PATCH` body and the state check) | Accept. It only turns a possible `succeeded` into `unknown`, never the reverse, and matches P-7 and AC-27. The AC-16 stub bodies must be self-consistent. Record as a clarification of S-8 |
| SI-6 (EOF after some characters) | Accept A-1: "end of input counts as an empty answer" already covers it. Cancel |
| SI-7 (help column) | Accept; cosmetic, not a spec conflict |
| SI-8 (no conflict found) | Confirmed for `plan.Skip`, `Preview.Confirm`, `exec.change`, `exec.readFailure` (section 4.2) |

## 6. What needs the owner

1. **D-1..D-9**, in particular D-2/D-8 as an ADR-0002 amendment ("Exactly three ports"), and D-7 (the standing authorization, as D-042).
2. **SI-1** (AC-20 header clarification), **SI-2** (AC-21 wording for the preview and prompts), **SI-3**, **SI-4** (manual step A9), **SI-5** (S-8 clarification), recorded in the spec by the PO.
3. **The Windows console spike** (QA-P4-9): whether the owner runs it interactively or DEV automates it with injected console input; and the later AC-23, AC-24 and AC-25 runs, which are the owner's by D-060.
4. Nothing else. No decision here reopens D-060.

## 7. What QA will check on each slice, after the plan is approved

Run on every slice: `gofmt -l .`, `go vet ./...` and with `GOOS=linux` and `GOOS=darwin`, `go test -count=1 ./...`, `go build ./cmd/repops`, `go list -deps` for a new module (none expected), hidden-character and secret scans of the diff.

- **Slice 1:** the AC-17 test with its negative control; mutants that remove each of the five transport settings and the `New()` structural test; the existing UC-01/UC-02 adapter tests unchanged.
- **Slice 2:** the contract run against fake and adapter; the allowlist cases (`/`, `..`, `%2f`, space, control, empty segment, other host, query); `NotSent` per QA-P4-11; the body checks of QA-P4-13; `TestProductionClientConfiguration` and `TestAllowlistRefusesEverythingElse` outcome.
- **Slice 3:** the AC-16 matrix with the real `Execute`; mutants: `Change` returning `ChangeAccepted` for a different `id`, for the old visibility, for 201/204; `Read` accepting `internal`; `Change` using the cancelable context; `CheckState` returning `StateApplied` without the `id`.
- **Slice 4:** the one-byte reader, the cap case (QA-P4-1), the panic case (QA-P4-3), the `bufio` mutant, the recorder order (QA-P4-15), the leak checks; the spike record.
- **Slice 5:** the seams of QA-P4-2; greps for AC-22 (`Confirm` only from the typed line, one `Execute` caller, `Deps.GOOS`); regression of UC-01/02/03 and UC-06 tests; the `batch` seam mutants (a wrong `GOOS`, a stale session, a missing `Confirm`).
- **Slice 6:** the harness against its own rehearsal; the Windows child test with a console, or "not verified".

## 8. Evidence and limitations

**Read:** the plan; the spec (all of it); `docs/qa/plan-review-uc-06.md` (format); `docs/qa/validation-uc-06-slice-6.md` section 10; ADR-0002, ADR-0005, ADR-0007, ADR-0008 (the passages cited); `docs/decisions.md` D-042; `internal/core/{exec,plan,ports,auth,text,model}`, `internal/cli` (`select`, `selectrun`, `terminal`, `batch`, `cli`, `commands`, `access`, `selectharness_test`, `cli_test`), `internal/adapters/github` (`client`, `classify`, `user`, `listing`, tests), `internal/testfakes/gateway.go`, `cmd/repops` (`main`, `main_test`); Go's `internal/poll/fd_windows.go`; `cancelreader@v0.2.2` and `bubbletea/v2@v2.2.0` (`tea.go`, `tty.go`).

**Commands run (read-only, outside the repository for the experiment):**

| Command | Result |
|---|---|
| `grep` counts of `GitHubGateway` and `testfakes.Gateway` in `_test.go` files | 6 and 260 (19 files) |
| scan of the plan for non-ASCII characters | 78 characters: U+00A7 (74), U+00B7 (4), both category Po |
| throwaway Go program (a TLS stub with HTTP/2 enabled): the default cloned transport | negotiates `h2`, one request |
| the same stub, the plan's transport (`Protocols` HTTP/1 only, `ForceAttemptHTTP2` false, empty `TLSNextProto`, `NextProtos`, `DisableKeepAlives`) | HTTP/1.1, `NegotiatedProtocol == ""`; with the connection dropped after the request: error `EOF`, the stub counted exactly 1 request |
| the same, with `NopCloser` over a byte reader | `GetBody == nil`, `ContentLength == 0` (so `Content-Length` must be set by hand) |
| `httptrace.GotConn` against a closed port | the request fails, `GotConn` never called (so `NotSent = !gotConn` holds for this case) |

**Not done:** no repository test or build was run (documentation review); no Windows console, Linux or macOS behavior was observed, so every statement about `ReadConsole`, paste, Ctrl+C or Ctrl+Z is read from Go's source, not run; the h2 retry behavior was not re-run (it is QA-P6-01's finding); the plan's size estimates and the real GitHub bodies were not checked. Everything in section 4.2 is confirmed by reading the code, not by running it.

## 9. Re-check of revision 2 (2026-12-09)

**Verdict: APPROVE for owner review**, on two small text corrections (QA-P4-17, QA-P4-18) that DEV makes without a new QA round; QA checks them in the diff. All three blocking findings are resolved. No new blocking finding.

### 9.1 Blocking findings

| Finding | Check | Result |
|---|---|---|
| QA-P4-1 | Plan 3.3 adds `tooLong`: 4,096 bytes read without `\n` stop the reader and the text is never returned. At the target prompt it asks again after a discard; at the confirmation it cancels (`4`). Boundaries are stated (4,096 bytes including `\n` is answered normally; 4,097 is `tooLong`). Tests named at both prompts: 4,095 spaces + `3` + `x\n` and 4,095 spaces + `public` + `x\n`, in slice 4 and again through dispatch in slice 5. Also in D-5, 3.4, 3.5, AC-12 row, section 16 | Resolved |
| QA-P4-2 | Plan 9.1: private reader for the view through `viewTestConfig.input` (dispatch tests and the child); a test-only selection step so `synctest` never contains the real view (AC-14, 15, 20); stub tests on the real clock with the 1 s spacing counted; closable fake `In`, closed in cleanup, leak check, counting reader | Resolved (see QA-P4-19 for one stale sentence) |
| QA-P4-3 | Plan 3.3: the goroutine has its own `recover` giving `failed`; test with a panicking `In` at both prompts: no trace, exit `1`, nothing started | Resolved |

### 9.2 QA-P4-4 to QA-P4-16

Resolved: 4 (amendment wording "one GitHub port, two interfaces, one adapter", D-8), 5 (separate `repoPattern` field, `allowed` stays at four), 6 (existing `TestMain` edited, helpers only, grep scoped to non-test files), 8 (honest rationale, `bufio` mutant), 9 (step zero, method, five questions, who runs it, `(0, nil)` bound, flush with a pending read), 10 (negative control, `!= "h2"`, `CertPool`), 11 (closed port, `DialContext` override, untrusted certificate, `errBlocked` on `PATCH` mapped to `NotSent`), 12 (`errors[].message` in the `Detail`, both shapes tested), 13 (argument check, `Content-Length`, headers), 14 (14.1 table, matches QA's), 15 (preview write, discard, prompt; recorder order tested), 16 (labels mapped to CLAUDE.md statuses; dead code until slice 5 stated). Partly resolved: 7 (see QA-P4-18). Section 18 traceability is accurate for every finding.

### 9.3 SI-1..SI-5, D-1..D-9, Q-0, Q-2, Q-3

- **SI-1..SI-5:** the five proposed wordings are suitable for the PO to write as they stand. SI-1 includes the wiring test (same non-nil client). SI-2 limits the change to the preview and prompts and keeps the sentinel rule for progress lines, report and errors. SI-3 to SI-5 are exact additions. The plan correctly does not edit the spec and routes them through Q-0.
- **D-1..D-9, Q-0, Q-2, Q-3:** QA opinions unchanged from section 5. D-5 now carries the cap and `recover`; D-8 carries the ADR-0002 item 2 wording; D-7 unchanged. Q-0 (approve SI-1..SI-5 as clarifications) is the right way to ask; QA supports it.
- Hidden Unicode: scanned again; only U+00A7 and U+00B7 (Po). No personal path or secret.

### 9.4 New findings (non-blocking, text only)

- **QA-P4-17: the slice table in section 9 is broken.** After the five numbered points of 9.1, the six slice rows (`| 1 | HTTP/1.1 transport | ...` to `| 6 | Evidence preparation | ...`) have no header row and no separator, so they render as loose text and the slicing that D-7 asks the owner to approve is unreadable. Restore the header (`| # | Slice | Contents | ACs delivered | Size |`) and separator, as in revision 1, after the 9.1 list or in its own subsection.
- **QA-P4-18: the D-2 row in section 12 still says "about 150 test references stay untouched".** Section 4.2 corrected this (6 typed references; the 260 `testfakes.Gateway` uses are struct constructions). Align the D-2 row with 4.2 (interface segregation; two methods added to the fake, its contract and `stageAdapter` would be the cost of option b).
- **QA-P4-19: three stale sentences.** (a) The code comment in 3.3 still lists `answerKind` without `tooLong` (line right after the signature); the next paragraph has the full list. (b) 3.1 says `visibilityTestConfig` has "one test-only function field `batch`"; 9.1 adds the selection step. (c) The section 16 row on the real GitHub bodies still says a 422 text outside `message` "still gives a safe 'refused by GitHub'", which 4.2 now avoids by reading `errors[].message`. Align all three.

### 9.5 What still needs the owner

Unchanged from section 6: D-1..D-9 (the ADR-0002 item 2 wording and the D-7 standing authorization), Q-0 (SI-1..SI-5 for the PO to write), Q-2, Q-3, and who runs the Windows console spike (step zero) and the later live and manual runs.

### 9.6 Limitations of this re-check

Documentation read only: revision 2 of the plan in full, a non-ASCII scan and a grep for the stale sentences. No test or build was run, and nothing in the spike (section 9.0 of the plan) has been executed by anyone yet.
