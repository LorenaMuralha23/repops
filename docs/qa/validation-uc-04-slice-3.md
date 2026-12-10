# QA Validation: UC-04 Slice 3 (the visibility Operation)

> **Status:** QA validation, 2026-12-09. Issue [#13](https://github.com/LorenaMuralha23/repops/issues/13).
> **Under test:** uncommitted working tree on branch `feat/13-slice3-operation`: new `internal/core/visibility/{operation.go, harness_test.go, operation_test.go, scenarios_test.go}` and `internal/adapters/github/visibility_stub_test.go`; edits to `internal/core/exec/operation.go` (comment), `internal/core/ports/repository.go` (doc), `internal/adapters/github/{repository_test.go, allowlist_repos_test.go}` and `docs/architecture/adr/0002-architecture-style.md`.
> **Checked against:** [UC-04 plan](../architecture/plans/uc-04-implementation-plan.md) §4, §9 (slice 3 row), §9.1, §14, §14.1, §18, D-3, D-6, D-8; [UC-04 spec](../specs/uc-04-change-visibility.md) §4.10, S-7, S-8, SI-1, SI-5, AC-15, AC-16, AC-18, AC-19, AC-20, AC-27, AC-28; [slice 2 validation](validation-uc-04-slice-2.md) (QA-U2-1..U2-9 and its section 9); [slice 1 validation](validation-uc-04-slice-1.md); the real `internal/core/exec` code (`change.go`, `revalidate.go`, `operation.go`); D-032; ADR-0002 and ADR-0005.
> **Environment:** Windows 11, go1.27.4 windows/amd64, `CGO_ENABLED=0` and no C compiler (no `-race`), no WSL, no Docker. All own scenarios and mutants ran in a scratch copy of the module outside the repository; the repository was not modified by QA (only this file was added). No GitHub call, no real credential. The DEV report was not used as evidence; every result below was produced by QA.

## Verdict

**APPROVE.** No blocking finding. Eight non-blocking findings (QA-U3-1 to QA-U3-8) and a carry-forward list (section 9).

I tried, with 31 change-request cases, 5 interrupt cases and a closed-port case against a stateful TLS stub (the stub keeps the real visibility of each repository, so the report can be compared with the truth), to make the executor report a failed or ambiguous change as `succeeded`, a changed repository as `failed`, or to send a second `PATCH`. I did not manage to. `operation.go` is 126 lines, does what the plan says in every row I probed, and 28 of 31 valid mutants of it were killed; the three survivors are one test gap (QA-U3-1, with two mutants of the same class) and one equivalent mutant.

## 1. Commands and results

| Command | Result |
|---|---|
| `go test -count=1 ./...` | all packages `ok`: adapters/github 15.4 s (was 2.4 s in slice 2), cli 47.6 s, core/visibility 0.7 s, exec 0.8 s, the rest under 1 s |
| `go test -count=8 ./internal/adapters/github ./internal/core/visibility` | `ok`, 118.5 s total (about 14.8 s per run), no flake in 8 runs |
| `go test -count=4 -cpu 2 -parallel 64 -run TestVisibility ./internal/adapters/github` | `ok`, 50.6 s, no flake |
| three such processes at the same time, `-count=2 -cpu 2 -parallel 64`, for `TestVisibility`, `TestRepository`, `TestSetVisibility` | all three `ok` (26.9 s each); no flake under load |
| `go test -run TestVisibility ./internal/adapters/github`: parallel, and with `-parallel 1` | 12.7 s and 60.8 s (see QA-U3-3) |
| `go vet ./...` with `GOOS=windows`, `linux`, `darwin` | clean (Linux and macOS compiled and vetted, not executed) |
| `gofmt -l .` | empty |
| `go build ./cmd/repops` | ok |
| `git status --short go.mod go.sum` | empty (no dependency change) |
| `go list` imports of `internal/core/visibility` (non-test) | `exec`, `model`, `plan`, `ports` (plus the standard `context`): exactly the plan's list (ADR-0002 item 1 amendment is accurate) |
| Unicode scan (Cf, Cc, Zl, Zp, Zs and any non-ASCII) over the 10 modified or new files | no hidden or bidi character; the only non-ASCII are `§` (U+00A7) and one arrow (U+2192) in ADR-0002, both already in `HEAD`. The hostile strings in the new tests are escapes (`"a\u202eb"`, `"privaté"`, `"publıc"`), not raw characters |
| Secret and personal-path scan (`ghp_`, `gho_`, `github_pat_`, private-key header, the owner's local user name and home path) | only the module import path `github.com/<owner>/repops/...`; tests use the sentinel `visibility-access-token`, `visibility-stub-access-token` and `qa-token`-style literals |

## 2. The Operation against exec semantics (read of `operation.go` plus probes)

| Method | Required | Verified how |
|---|---|---|
| `Kind` | `plan.ChangeVisibility(target)`; invalid target gives the unset kind, so `Execute` refuses before any request | DEV test `TestExecuteRefusesAMismatchedOperationWithoutARequest` (unset target and the other target: `InternalError`, zero repository requests, zero probes); mutant M01 (constant `Public`) killed |
| `Read` | `ctx` passed through; gateway error returned as it came (identity, `context.Canceled` itself); valid `visibility` only `public` or `private`, ASCII case-insensitive; `Private` present and disagreeing is invalid; a missing visibility is never derived from `Private`; only `Visibility` is blanked, so `exec.compare` gives `stateIncomplete` and the repository is `failed` "revalidation could not be completed" with no `PATCH` | read in `operation.go:47-56` and `visibilityOf:100-114`; stub scenarios (own, through the real adapter and `exec.Execute`): visibility absent, `internal`, `INTERNAL`, empty, disagreement in both directions all give the failure and zero `PATCH`; mutants M02 (background context), M03 (wrapped error), M04 (no blanking), M05 (blank the whole state: same executor outcome, caught only because the DEV test compares the returned state exactly), M20 and M21 (agreement dropped, inverted), M22 (case-sensitive), M23 (`TrimSpace`), M24 (absent `Private` read as false), M32 (detached context) all killed. M06 (derive from `Private`) did not compile in my first form; the DEV tests `{"empty visibility, private says public"}` and the stub row "visibility absent" cover the property directly |
| `Change` | `ChangeAccepted` only for status 200 and same id and visibility equal to target and consistent `Private`; every other nil-error answer `0, nil`; errors as given; one `SetVisibility` call | read in `operation.go:64-73`; DEV table of 23 rows (201, 202, 204, 299, 0, 300, other id, no id, old visibility, empty, `internal`, contradiction both targets, unreadable body); mutants M07..M13, M26, M27, M30 (two `PATCH` calls), M31 (retry on error) all killed |
| `CheckState` | one `GET`; `EvidenceID` is the response id (never `r.ID`); applied, not applied or zero; a different id never counts | read in `operation.go:80-94`; DEV table of 12 rows; mutants M14..M18, M29 (two `GET`) killed. The executor then discards another id (`result.EvidenceID != r.ID` gives `unknown`): own cases "200 with another id, NOT applied" and "applied" both give the correct `unknown` or `succeeded` |
| D-032 | a not-applied visibility change is never `failed`, always `unknown` | own cases "200 old visibility, NOT applied", "202", "204", "500", "drop", "timeout", each with the server still old: `unknown`, never `failed` |
| 403 archived text | `exec.changeForbidden` compares `Detail` with `archivedMessage` exactly | own case on the stub: message alone gives `failed` "refused by GitHub" with that text and zero probes; DEV case with an added `errors[]` array gives the same (slice 2 kept `Detail` the message alone for a 403) |
| 422 "still in progress" | detail in `message` or in `errors[]` | own cases: both shapes give `failed`, "try again later", one `PATCH`, no state check |
| Goroutines and imports | none; no adapter, `cli`, `testfakes`, `net/*`, `os` | the AST test passes; read: no `go` statement in the package. See QA-U3-5 for the weakness of that test |

## 3. End to end through `exec.Execute` (own scenarios)

Method: a throwaway TLS stub (HTTP/2 offered) kept the real visibility of each repository and counted `GET` and `PATCH` per repository; `newClient`, the constructor `New()` calls, was pointed at it with only the stub's certificate added; the real `visibility.Operation` and the real `exec.Execute` ran a batch of three repositories (public target, the other direction in a separate case), with repository 2 under test and a client timeout of 1 s. After every case the harness checked three invariants against the stub's truth: (I1) `succeeded` implies the server holds the target; (I2) a repository whose `PATCH` was applied is never `failed` or `not executed`; (I3) at most one `PATCH` per repository, and in these cases exactly one for repository 2. It also checked that a `PATCH` is followed by the next revalidation only after 1 s.

All 31 cases passed all invariants:

| Case (repository 2) | Outcome observed | State check | Probe |
|---|---|---|---|
| 200 with id and target | `succeeded` | none | none |
| 200 with the old visibility; server applied / not applied | `succeeded` / `unknown` | one | none |
| 200 with another id; applied / not applied | `succeeded` / `unknown` | one | none |
| 200 with `private` contradicting `visibility`; applied / not applied | `succeeded` / `unknown` | one | none |
| 201; 202 (not applied); 204 (applied, not applied) | `succeeded` / `unknown` | one each | none |
| 200 with a non-JSON body (applied); 200 with a 3 MiB body (applied) | `succeeded` | one | none |
| connection dropped after the request (applied, not applied) | `succeeded` / `unknown` | one | none |
| timeout after the connection (applied, not applied) | `succeeded` / `unknown` | one | none |
| 500 (applied, not applied) | `succeeded` / `unknown` | one | none |
| 401 | `failed` "credential rejected", batch stops, repository 3 `not executed` | none | none |
| 403 with `X-GitHub-SSO` | `failed` "access restricted", batch stops | none | none |
| 403 `remaining 0` and reset; 403 secondary-rate-limit text with `Retry-After`; 429 with `Retry-After` | `failed` "rate limit reached", batch stops | none | none |
| 403 archived | `failed` "refused by GitHub" with the text | none | none |
| 403 plain (probe sees `repo`) | `failed` "remote authorization refused (HTTP 403)" with the text | none | one |
| 404 | `failed` "repository not found" | none | none |
| 422 in progress (message; `errors[]`); 422 other | `failed` "refused by GitHub", "try again later" for the first two | none | none |
| 302 with `Location` | `failed` "changed since preview" | none | none |

Further own scenarios, same invariants:

- A closed port at the moment of the `PATCH` (the stub closes its listener while answering the revalidation): `failed` "network error", zero `PATCH` at the stub, no state check (`NotSent` reached `exec` correctly through the real adapter).
- Interrupt while the revalidation `GET` of repository 1 is pending: `Read` ends in 5 ms (client timeout 20 s), repository 1 `failed` "interrupted", repository 2 `not executed`, zero `PATCH`.
- Interrupt while the `PATCH` is pending (the stub cancels the run, waits 400 ms, checks that the client still holds the connection, then applies and answers): repository 1 `succeeded`, repository 2 `not executed` "interrupted", one `PATCH`, one `GET` for repository 1.
- Interrupt while the state check is pending (after a 500 that was applied): repository 1 `succeeded` from the state check, repository 2 `not executed`, one `PATCH`, two `GET`.
- A context already cancelled before `Execute`: repository `not executed` "interrupted", no request recorded.
- The private direction (two public repositories): both `succeeded`.

The spacing check had no violation in any case (including the failure rows: the 1 s counts from the return of the change request whatever its result). The DEV stub tests also check the detached context's deadline from inside the stub run (between 29 s and 30 s, not done) for the `PATCH`, the state check and the probe; I read them and the unit-level twins (exactly 30 s on the controlled clock, with a 1 s sleep so a deadline shared with the interrupt would show); mutant M32 and the DEV tests agree.

**Comparison with the DEV's tests.** The DEV stub tests cover: the seven AC-16 cases plus a "timeout, still old" row; eight state-check results; five state-check stop rows (401, 429, SSO 403, global 403, 403 with no global cause); both redirects; the `NotSent` matrix (closed port, `DialContext` returning `*net.DNSError`, untrusted certificate, allowlist block with valid names, `a/b`, `a%2fb`, an owner with a space) plus the dropped-connection row; 13 hostile names at the revalidation; the AC-27 table through the real adapter's parsing; the 403 and 422 rows; the spacing in both directions; the interrupt during the read and the three completion requests. Gaps against my matrix: QA-U3-4.

## 4. AC-20 layer 1, AC-27, AC-28, and the rest of slice 3's ACs

| AC | Slice 3 part | Evidence |
|---|---|---|
| AC-16 (S, O) | ten ambiguous `PATCH` answers times eleven state-check results at operation level (110 combinations), `PATCH` body one field on the stub (`assertPatches`: body, `Content-Length`, no `Transfer-Encoding`, `Content-Type`, HTTP/1.1, no idempotency header), state-check stops, one probe after a non-SSO 403 | covered; my 31-case matrix agrees |
| AC-18 | classification half: 301 and 307 not followed, `failed` "changed since preview", second path receives nothing; `NotSent` matrix; dropped connection gives a state check | covered; the `DialContext` and untrusted-certificate rows re-use the slice 2 mechanism and I confirmed the closed-port row independently |
| AC-19 | `Read` blocked names give "revalidation could not be completed" with no connection; `Change` blocked is `NotSent`, `failed` "network error", no state check | covered (`TestVisibilityReadBlockedNames`: 13 hostile names plus a bad owner, only the valid repository's two requests reach the stub; `TestVisibilityNotSentMatrix`) |
| AC-20 layer 1 (fakes, operation level) | 20.1 (five plus one skipped: one refused gives partial, all refused gives failure, six entries), 20.2 (403 archived, 403 with probe, 404, 422 in progress once), 20.3 (301, 307, 404, new id, other owner, other name, already in target, fork, archived at the revalidation; no `PATCH`), 20.4 (every table asserts the request log), 20.5 (five stop causes on repository 3 of 5 with the skipped one staying `skipped`, retry-after value for the rate limit), 20.6 (the timeout cases), 20.7 (panic gives the partial report, repository in progress `unknown`) | covered at operation level. Not in slice 3 by design: the exit codes (`3`, `1`) are asserted as report classes (`ClassPartial`, `ClassFailure`), the exit code itself belongs to slice 5; the second clause of 20.5 ("a credential renewed before execution whose save fails gives all `not executed`, exit `1`") has no test in this slice (QA-U3-7) |
| AC-20 stub subset | the 403 archived, 403 plus probe, 404, 422 (two shapes), redirects, `NotSent`, spacing on the real adapter | covered; PATCH-level 401, rate limit and SSO only in fakes (QA-U3-4) |
| AC-27 | `internal`, empty, `INTERNAL`, disagreement, absent visibility fail closed with no `PATCH` and the neighbours processed; `PUBLIC`, `Public`, `private`, `pUbLiC` pass, at operation level (20 rows) and through the real parser (11 rows) | covered; one weak row, QA-U3-1 |
| AC-28 | `Read` returns `context.Canceled` itself (identity); `failed` "interrupted"; no `PATCH`; the three completion requests on the detached context, not cancelled, finishing, not re-sent, batch ends as interrupted | covered at both layers; confirmed independently |

## 5. Closure of the slice 2 findings

| Finding | Closed? | How I checked |
|---|---|---|
| QA-U2-1 (an in-flight `PATCH` that ignores its context passes) | **Closed** | my mutant R37c (`httptrace.WithClientTrace(context.Background(), ...)`) now fails `TestRepositoryMethodsReturnTheContextError/SetVisibility/during` and `/deadline_during_the_PATCH...` (5.00 s each, over the new 2 s bound) and `TestSetVisibilityBodyReadFailures`; before it passed |
| QA-U2-2 (body-read failure path) | **Closed** | new `TestSetVisibilityBodyReadFailures` (cancel, deadline, stall past the client timeout): mutants R11 (context error not returned on a body-read failure) and R49 (`Timeout` flag dropped) are now killed. The deadline subtest has no elapsed-time assertion; with the mutant the deadline case is still caught by R11, so no gap remains |
| QA-U2-3 (`GET` accepting another 2xx) | **Closed** | `TestGetRepositoryAnswersOtherThan200AreUnexpected` (201, 202, 204, 299 with the zero state and `UnexpectedError{Status}`): my mutant R32 (`GET` accepts 201 to 204) is killed |
| QA-U2-4 (`Opaque` with a valid `Path`) | **Closed** | two new hand-built URLs; my mutant C16 (`u.Opaque == ""` removed) is killed |
| QA-U2-5 (record the 403 narrowing) | **Closed** | the `RepositoryGateway` doc now says the `Detail` of a `ForbiddenError` is GitHub's message alone, on purpose, and the `PATCH` 4xx `Detail` is the message plus up to three `errors[].message` values; a sentence in `exec/operation.go` repeats it |
| QA-U2-6 (`exec/operation.go` comment) | **Closed** | comment-only diff, four lines; `git diff` shows no code change in `exec` (A-8 respected) |
| QA-U2-7 (300-rune truncation can drop the "in progress" text) | Open, by design | still a live-run item (carry-forward 12) |
| QA-U2-8 (JSON key case, duplicates) | Open, informational | no change needed |
| QA-U2-9 (comment names `TestBlockedPatchIsNotSent` above another test) | Open, cosmetic | still at `repository_test.go:178` (QA-U3-6) |

## 6. Mutants of `operation.go` (scratch copy, one change at a time)

`go test -count=1 ./internal/core/visibility`, then `./internal/adapters/github -run TestVisibility` for those not killed at the first level. 32 mutants, one did not compile (M06, not counted), so **31 valid: 28 killed, 3 survived.**

Killed (28): M01 constant target in `Kind`; M02 `Read` with `context.Background()`; M03 `Read` wraps the error; M04 no blanking; M05 blank the whole state; M07 any 2xx accepted; M08 id not checked; M09 any valid visibility accepted; M10 `Change` swallows the error; M11 `Change` accepted on error; M12 owner and name swapped; M13 body fixed to `public`; M14 `EvidenceID` is `r.ID`; M15 applied and not applied swapped; M16 undetermined read as not applied; M17 `CheckState` swallows the error; M18 undetermined read as applied; M20 agreement with `Private` removed; M21 agreement inverted; M22 case-sensitive; M23 `TrimSpace`; M24 absent `Private` read as false; M26 `State.ID != 0` instead of equality; M27 status not required; M29 two reads in `CheckState`; M30 two `PATCH` calls; M31 retry on error; M32 `Read` on a detached context.

Survivors:

| Mutant | Verdict |
|---|---|
| M19 `asciiLower` replaced by `strings.ToLower` | **Gap, not equivalent** (QA-U3-1). `unicode.ToLower(U+0130)` is `i`, so `strings.ToLower("PUBLİC")` is `public` and `"PRİVATE"` is `private`; the production code, which lower-cases ASCII only, rejects both, but no test uses U+0130. The tests that claim to cover this use U+0131 (dotless i) and U+00E9, which `ToLower` does not fold |
| M25 the same with an explicit U+0130 map | the same gap (same class as M19) |
| M28 the ASCII range cut from `'Z'` to `'Y'` | **Equivalent**: neither valid word contains `z` |

The DEV's own M19 and M22 were not given to me, so I could not map them to mine and I do not judge them; if the DEV's two "equivalents" are in the list of survivors above, M28 is the only one I accept as equivalent, and a DEV survivor of the `ToLower` kind is not equivalent.

## 7. Findings

All non-blocking.

**QA-U3-1 (non-blocking, test gap): the "ASCII case-insensitive" rule is not pinned against Unicode folding.** See M19. Add `"PUBLİC"` and `"PRİVATE"` (capital dotted I; they fold to the valid words under `strings.ToLower` but not under the code's ASCII rule) to `TestRevalidationEnforcesPublicOrPrivate`, `TestReadBlanksOnlyAnInvalidVisibility` and the stub rule table, and one row to `TestChangeAcceptsOnlyAProvenSuccess` and `TestCheckStateIsEvidenceByIdentifierAndVisibility`. No production defect: spec S-7 is met today.

**QA-U3-2 (non-blocking, documentation): ADR-0005 item 3 still says "(D-056; not implemented yet)" although the transport shipped in slice 1.** `docs/architecture/adr/0005-github-api-access.md` line 26 is unchanged in this diff; the plan puts the ADR-0005 check with the amendment lines (D-8, slice 5 row) and slice 2 listed it as "plan puts it with slices 3 and 5". Judgment: leaving it for slice 5 is acceptable because slice 3 touches no transport behavior, but it must not be forgotten: at the latest in slice 5 replace the label with a status statement that is true (implemented in slice 1, PR #55, and QA-validated in the slice 1 and 2 reports), without promoting anything the owner has not approved. On the ADR-0002 edit itself (judged): the item 1 amendment is accurate (the non-test imports are exactly `exec`, `plan`, `ports`, `model`, no adapter, no `cli`; `exec` does not import the package) and faithful to plan §4.1 and D-3; the status line now names D-061 for two different items, which is correct but slightly dense, and the package tree above item 1 does not list `RepositoryGateway` next to `GitHubGateway` (the amendment under item 2 covers it). Nothing to change for approval.

**QA-U3-3 (non-blocking, test cost and flakiness): `adapters/github` went from about 2.4 s to about 15 s.** The slice 3 stub tests cost 12.7 s with the default parallelism (12 logical CPUs here), 60.8 s with `-parallel 1`, because the 1 s spacing runs on the real clock (bubbles cannot hold a real TLS stub; plan §9.1 point 3 accepted this). No flake: 8 full runs, 4 runs at `-cpu 2 -parallel 64`, and two rounds under three simultaneous processes. Residual risk for a small CI runner (D-025: none exists yet): the "success" rows of `TestVisibilityChangeCasesOnTheStub` and `TestVisibilityStateCheckResultsOnTheStub` use a 1 s client timeout, so a TLS handshake slower than 1 s under load would turn a `succeeded` into `unknown`; the timeout rows need the short timeout, the other rows do not. Suggestions, not required now: give the non-timeout cases a 2 to 5 s client, and use two-repository batches where the neighbour is not under test.

**QA-U3-4 (non-blocking, test gap): the `PATCH`-level stop responses are not run through the real adapter.** 401, 429 or secondary rate limit with `Retry-After`, 403 `remaining 0` and the SSO header are exercised on the `PATCH` only with fake errors (`TestBatchStopsOnRepositoryThree`), and through the stub only on the state check. I ran all of them through adapter plus executor (section 3): correct, batch stops, one `PATCH`. Add them as three or four rows to `TestVisibilityRefusedChangesOnTheStub` (or a small stop table) so a regression in the adapter's mapping of those headers on a `PATCH` is caught by this suite, not only by the slice 2 contract.

**QA-U3-5 (non-blocking, test strength): the package guard is a deny-list.** `TestPackageHasNoGoroutinesAndNoForbiddenImports` rejects `/adapters/`, `/cli`, `testfakes`, `net/*` and `os`; an import of `core/auth`, `core/status`, `core/text` or a third-party module would pass, while the plan and the ADR amendment say the package imports exactly `exec`, `plan`, `ports`, `model`. It also checks only `go` statements (not, for example, `time.AfterFunc`). Make it an allow-list of the four repository packages plus the standard library; the production file is correct today (verified with `go list`).

**QA-U3-6 (non-blocking, cosmetic):** the comment above `inBubble` is headed "inSecond"; `threeOnStub` takes an unused `s *vStub`; QA-U2-9 is unchanged (`repository_test.go:178` heads `TestBlockedRequestsMapPerMethod` with the name `TestBlockedPatchIsNotSent`).

**QA-U3-7 (non-blocking, scope note): AC-20 is only half delivered in slice 3, as the plan says.** Not covered here and to be delivered in slice 5 through `runBatch` and the dispatch: the exit codes `3` and `1` (slice 3 asserts report classes), and the credential-save-failure clause of 20.5 (all `not executed` "credential could not be saved", exit `1`). The production-wiring assertion that `Gateway` and `Repositories` are the same non-nil client (SI-1) is slice 5.

**QA-U3-8 (informational, how this slice was validated):** 31 valid mutants of `operation.go`, 5 of slice 2's survivors re-run (section 5), 31 plus 6 own end-to-end scenarios; the DEV's mutant list was not available, so no claim is made about it. Not verified: `-race` (no C compiler), Linux and macOS execution, behavior against the real GitHub, behavior behind a real proxy.

## 8. Limitations

Windows only; no `-race`; local stubs only; no GitHub call; one machine (12 logical CPUs), so the load runs approximate but do not reproduce a small CI runner; the per-case stub batches used a 1 s client timeout, which is where QA-U3-3 comes from; `visibility` and `private` fields as GitHub really sends them (H-2) are not verifiable offline.

## 9. Carry-forward

**Slice 3 follow-ups (DEV, can ride with slice 4 or 5, none blocks the slice 3 commit)**
1. QA-U3-1: add the U+0130 rows (five test tables). 2. QA-U3-4: three or four `PATCH`-level stop rows on the stub. 3. QA-U3-5: allow-list import test. 4. QA-U3-3: longer client timeouts for the non-timeout stub rows. 5. QA-U3-6: the three cosmetic items.

**Slices 4 to 6**
6. (Slice 5) The ADR-0005 item 3 label (QA-U3-2) with the other amendment lines; README line.
7. (Slice 5) Production-wiring test: `Gateway` and `Repositories` are the same non-nil client (SI-1); `main.go` passes one client twice.
8. (Slice 5) AC-15: the `batch` seam records `Operation.Kind()` equal to `conf.Operation()`, `GOOS` non-default, guard-refreshed token in the session, no copier; the operation is built with the real `visibility.New(deps.Repositories, target)`.
9. (Slice 5) AC-20 other half: exit codes `3` and `1`, the credential-save-failure clause of 20.5, all through dispatch with the real operation and a fake `RepositoryGateway`; `Deps.Repositories == nil` is a programming error exit `1` (plan §3.2 step 1b).
10. (Slice 5) The preview shows the listed visibility; a listed value that is neither public nor private fails closed at `Read`, so an `INTERNAL` row must be shown, eligible, and then fail at the revalidation (OQ-5, AC-27 preview side).
11. (Slices 4, 5) AC-21 sentinels in the preview and prompts; the 4,096-byte cap, the panic and the leak tests of plan §3.3 and §9.1.
12. (Slice 6) Whole-suite regression again; `-race` and the Unix runs remain unverified here (no C compiler); the Ctrl+Break child must clear the inherited ignore-Ctrl+C flag (plan §9.1 point 5).

**Live run (owner, exact operation list approved first)**
13. H-1 and H-2: the real `visibility` and `private` fields on `GET` and on the `PATCH` 200 in both directions (the public direction body has never been observed); if `visibility` is absent every repository ends `failed` at revalidation (fail closed, by design).
14. Whether the real archived 403 text equals `exec`'s constant, where the real 422 "in progress" text sits, and whether the 300-rune truncation can drop it (QA-U2-7); the real `id` is a positive JSON integer.
15. The real network stack: HTTP/1.1 negotiated by the production client, `GotConn` behind a real proxy (reasoned, not tested).
16. The slice 3 scenarios are offline: the 422 window and a real asynchronous visibility change (the 200 showing the old value) can only be seen live, and L4 is out by D-060; the stub and fake cases stand in for them.
