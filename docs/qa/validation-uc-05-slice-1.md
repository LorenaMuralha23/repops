# QA Validation: UC-05 Slice 1 (port, adapter, allowlist, fakes)

> **Status:** QA validation, 2026-12-15. Issue [#14](https://github.com/LorenaMuralha23/repops/issues/14).
> **Under test:** uncommitted working tree on branch `feat/14-slice1-port` (15 modified files and the new `internal/adapters/github/repository_delete_test.go`): `internal/core/ports/{repository,github}.go` and `repository_test.go`; `internal/adapters/github/{client,repository}.go` and the tests `allowlist_repos_test.go`, `client_test.go`, `transport_test.go`, `transport_patch_test.go`, `repository_contract_test.go`, `visibility_stub_test.go`, `repository_delete_test.go`; `internal/testfakes/repository.go`, `repository_contract.go`, `repository_test.go`; `internal/cli/visibilityharness_test.go`.
> **Checked against:** [UC-05 plan](../architecture/plans/uc-05-implementation-plan.md) §4.2, §4.6, §9.1, §9.2, §10.1 (slice 1), §15, D-2, QA-P5-9; [UC-05 spec](../specs/uc-05-delete-repositories.md) S-13, S-14, §4.11 option (d), AC-18, AC-19, AC-20; [plan review](plan-review-uc-05.md) §4.2; the earlier validations [UC-04 slice 1](validation-uc-04-slice-1.md) and [slice 2](validation-uc-04-slice-2.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64, no `-race` (no C compiler), no WSL, no Docker. Mutants and probes ran in scratch copies of the module outside the repository. The repository was not modified by QA (only this file was added). No GitHub call, no real credential, nothing live.

## Verdict

**APPROVE.** No blocking finding. Five non-blocking findings (QA-W1-1 to QA-W1-5) and a carry-forward list (section 9).

The adapter does what S-13, S-14 and AC-20 ask on every point QA could probe: the DELETE on the wire has no body, no `Content-Length` and no idempotency header; `NotSent` follows "a connection was obtained"; the allowlist gained exactly two forms and an independent property test found no path outside the grammar; the three replaced tests lost only the protection the requirement removed; the fake and the adapter are bound by 25 new contract scenarios. One limit on the mutation judgement: the DEV's mutant list (M5, M7, M21, M25, M27) is not in the repository or in what QA was given, so QA could not judge those by number (QA-W1-3).

## 1. Commands and results

| Command | Result |
|---|---|
| `go test -count=1 ./...` | all packages `ok` (cli 59.4 s, github 16.4 s, exec 0.5 s, testfakes 0.7 s, ports 0.4 s, visibility 0.8 s) |
| `go test -count=8` on the new and transport tests (`Delete`, `ByID`, `NewRepository`, `GoawayControl`, `Allowlist`, `Transport`, `Gateway`, `AdapterRepository`, `AdapterStages`) in `internal/adapters/github` | `ok`, no flake in 8 runs (14.5 s) |
| `go test -count=5 ./internal/testfakes ./internal/core/ports ./internal/core/exec ./internal/core/visibility` | `ok` |
| `go vet ./...` with `GOOS=windows`, `linux`, `darwin` | clean (Linux and macOS compiled and vetted, not executed) |
| `gofmt -l .` | empty |
| `git diff --stat go.mod go.sum` | empty (no dependency change; the new test file imports only the standard library and `core/ports`; `testfakes` gains an import of the in-module `core/text`) |
| Non-ASCII scan of the whole diff and the new file | only `§` (U+00A7); no bidi, zero-width or control character |
| Secret and personal-path scan (`ghp_`, `gho_`, `github_pat_`, the owner's user name and home path) | nothing; tests use the existing sentinels and `"tok"` |
| `git status` after QA | unchanged except this file |

## 2. DeleteRepository, independently

### 2.1 The request on the wire (own raw-socket probe, not a repository test)

A scratch test pointed the production constructor at a plain TCP listener and dumped the bytes (token replaced by `TOKEN`):

```
DELETE /repos/o/r HTTP/1.1
Host: 127.0.0.1:<port>
User-Agent: repops
Accept: application/vnd.github+json
Authorization: Bearer TOKEN
X-Github-Api-Version: 2022-11-28
Accept-Encoding: gzip
Connection: close
```

No `Content-Length`, no `Transfer-Encoding`, no body, no `Idempotency-Key`; the same headers as `GET /repositories/101` from the same probe (that GET differs only in the request line). The repository's own tests check the same facts at the request object (`Body == http.NoBody`, `GetBody == nil`, `ContentLength == 0`, no `TransferEncoding`) and at the stub (`TestDeleteRepositoryRequestShape`, `TestDeleteRepositoryRequestIsNotReplayable`).

### 2.2 Behaviour table

| Point | Evidence | Result |
|---|---|---|
| Bodiless, no idempotency header, same four headers as the other calls | probe above; `RequestShape`, `NotReplayable` tests; mutants D1, D2, D17, D18, D19 killed | ok |
| Token never in URL, query, body, error text under `%v`, `%+v`, `%#v`, result text | `TestNewRepositoryMethodsNeverLeakSecrets` (both methods, plain and prefixed sentinels, 4xx/5xx/3xx/malformed bodies, an echoing header, a `Location` carrying the token) | ok |
| Segment validation (owner and name, both positions) | `ValidatesSegmentsBeforeSending`: through the stub and with the transport replaced by a counter, so the adapter's check alone is exercised; result `*NetworkError{NotSent: true}` with the delete step, zero requests; mutants D4, D5, D6, D7 killed | ok |
| `NotSent` true: closed port, `DialContext` returning `*net.DNSError`, untrusted certificate, allowlist block | `NotSentIsDecidedByAConnection` (four subtests, each also asserts nothing reached the stub) | ok |
| `NotSent` false: drop after the request, timeout after the connection (with `Timeout` true), body cut after the status line | same test (three subtests); `DropAfterSendIsAmbiguous` on the h2-offering stub (one HTTP/1 request, one connection) | ok |
| Mutants on the `NotSent` rule: always false (D20), always true (D21), `GotConn` ignored (D23), trace never stored (D27), body-read failure marked not sent (D24) | all killed. D22 (drop the `errBlocked` term) survives and is equivalent: a blocked request never gets a connection, so `!gotConn.Load()` is already true | ok |
| Context errors unwrapped | `TestNewRepositoryMethodsReturnTheContextError`: before, during, deadline for both methods, plus cancel while reading the body; compared with `!=` against `context.Canceled` and `context.DeadlineExceeded` themselves; mutants E4, E5 (ctx error replaced by a `NetworkError`) killed | ok |
| Every 2xx (200, 201, 202, 203, 204, 299, with empty, JSON, non-JSON and error-shaped bodies) is a `RepositoryDeletion{Status}` with a nil error | `2xxIsAlwaysAnAnswerNotAnError`; mutants D9, D10, D11 killed | ok |
| 3xx (301, 302, 303, 307, 308) is a redirect `*UnexpectedError`, never followed: the `Location` server receives nothing, the first server exactly one request | `RedirectIsNeverFollowed` | ok |
| 401, 403 SSO, 403 other (GitHub's message alone), primary and secondary rate limit, 429, 404, 409, 422 (message only), 400, 410 non-JSON, 500, 502 HTML, a 200 over the body cap | `ClassifiesEveryOtherAnswer`; each case asserts type, step, status, detail and **exactly one DELETE** on the stub; mutants D12, D13, D14, D15 killed | ok |
| Exactly one request per call for 500, 502, 503, 429, 422, 409 | `NotRetriedByStatus` | ok |
| HTTP/1.1 only, one DELETE on a dropped connection, two connections for two requests | `transport_test.go` `gatewayMethods()` now lists the two new methods and the three loops (`TestTransportIsHTTP1Only`, `DroppedConnectionSendsExactlyOneRequest`, `DoesNotReuseConnections`) iterate them; `TestGatewayMethodListIsComplete` now demands nine names equal in the list, both interfaces and the client | ok |
| GOAWAY control | `TestGoawayControlAndDelete`: the default transport sends the bodiless DELETE at least twice (the control proves the server is a valid trap), the production client sends 0 HTTP/2 and 1 HTTP/1.1 request | ok |

### 2.3 GetRepositoryByID

Strict positive id: 0, -1, -101 and `math.MinInt64` are an `*UnexpectedError{Status 0}` with no request, with the stub and with the adapter alone (mutants I1, I2 killed; I4 survives and is near-equivalent, see section 6). `math.MaxInt64` is sent as its decimal text (mutant I3, hexadecimal, killed). Same parsing and classification as `GetRepository`: `TestGetRepositoryByIDAnswersLikeGetRepository` runs 22 answers (200 variants incl. string id, zero id, `null`, `[]`, empty, truncated, over the cap; 201, 204, 301, 401, three 403 forms, 429, 404, 409, 500, 502) through both methods and requires the same state, error type and error text, and one request each. A 301 `Location` is not requested. A 204 to the identifier read is an `*UnexpectedError` (not a state, not a 404), which slice 2 must treat as `unknown` (section 9).

## 3. The allowlist, independently

Production code: `repoPattern.matches` gains `DELETE`; new `idPattern` (GET only, API host, `/repositories/` then 1 to 19 ASCII digits, no leading zero, `ParseInt` positive); `RoundTrip` ORs the three forms under the unchanged outer conditions (no user info, query, `ForceQuery`, fragment, `Opaque`, `RawPath`).

- `allowed` is still four exact entries; `TestAllowlistKeepsFourExactEntriesAndTwoPatterns` asserts the length and both pattern values.
- Exactly two new forms. QA mutants: DELETE allowed on the id pattern (A2), a fifth exact entry `DELETE /user` (A13), id host check dropped (A9), id scheme dropped (A14), id pattern not consulted (A10), `RawPath` check dropped (A11), `Opaque` check dropped (A12), the digit loop removed (A5), the leading-zero rule removed (A3), empty id allowed (A8), the DELETE entry removed (A1): all killed.
- **Own property test** (not in the repository): 400,000 random paths built from an alphabet of hostile fragments (`0`, `1`, `9`, signs, `/`, `%`, `%2f`, `%31`, `%2e`, `%00`, `.`, `..`, a space, `١`, `１`, `²`, `\u202e`, NUL, newline, `?`, `#`, `@`, `:`, backslash) after seven prefixes, each built both by `url.Parse` and as a hand-made `url.URL{Path: ...}`, tried with the methods GET, DELETE, PATCH, POST, `get`, `delete`. Every allowed sample (145,659 of them) matched the grammar `^/repositories/[1-9][0-9]{0,18}$` (GET only, and `ParseInt` succeeded) or `^/repos/<seg>/<seg>$`; none outside it.
- Hand-picked breaks, all refused by the repository's own tables: leading zeros (`0`, `00`, `01`, `0101`), signs (`-1`, `+1`), overflow (`9223372036854775808`, 20 digits, `18446744073709551615`), Unicode digits (`١`, `１`), encodings (`%31` is refused through `RawPath`, `1%2f2`, `1%20`, `%2e%2e`), trailing slash, double slash, sub-resource, query (`?x=1`, a bare `?`), fragment, user info, method case (`get`, `delete`, `Delete`), other host, scheme `http`, port 8443, `/Repositories/1`, `/repository/1`, hand-built `Opaque` and `RawPath` URLs, NUL, newline and space in the id. The maximum `9223372036854775807` is allowed.
- The through-the-transport refusals (`TestProductionClientRefusesWritesElsewhereBeforeAnyConnection`) assert no connection for DELETE on every other path and for `/repositories/0`, `0101`, `101/`, `-1`.

## 4. The three replaced tests, before and after

`git diff` of the three files shows exactly one removed assertion line each, and it is the one the requirement removed:

| File | Removed row | What replaces it |
|---|---|---|
| `client_test.go` `TestAllowlistRefusesEverythingElse` | `DELETE https://api.github.com/repos/o/r` | DELETE refused on `/user`, `/graphql`, both auth-host paths, `github.com/repos/o/r`, `/repos/o`, `/repos/o/r/x`, `/repositories/1`, and a lower-case `delete` row |
| `allowlist_repos_test.go` (refused table) | `DELETE https://api.github.com/repos/o/r` | `delete` and `Delete` rows; 23 DELETE rows on other shapes (no segments, one segment, trailing slash, `/x`, deep paths, `.` and `..`, `%2f`, `%20`, query, fragment, user info, `/user`, `/graphql`, `/repositories/1`, `/Repos/`, `http`, auth host, foreign host); ~55 `/repositories/{id}` rows (methods, grammar, host, port); the hand-built `url.URL` table gains nine id rows and DELETE is added to the methods tried against every hand-built URL; the allowed table gains the DELETE and id positives |
| `transport_patch_test.go` | `DELETE /repos/octo-user/alpha` through the production client, no connection | 15 rows: DELETE on `/repos/octo-user`, trailing slash, `/branches`, `..`, a query, `/user`, `/graphql`, `/repositories/101`, lower-case, PATCH and POST on `/repositories/101`, and GET on `/repositories/0`, `0101`, `101/`, `-1` |

Judgement: no protection was lost except DELETE on exactly `/repos/{owner}/{repo}`; the refusals are strictly more numerous and cover the new id form; each file carries a comment naming the requirement change (D-064, S-13). The `RawPath` hole that an allowed pattern could have opened (`%2f` smuggling) stays closed by the unchanged outer condition and is asserted for both patterns.

## 5. Port, exec, fakes, contract, harness

- **Port and Step.** `StepRepositoryDelete` is appended after `StepVisibilityChange` (no existing value shifts); `TestRepositorySteps` checks the name "repository deletion", uniqueness and positivity (mutant S1, name changed, killed). `RepositoryDeletion{Status}` carries nothing else.
- **No exec or UC-01..UC-04 regression.** `go test ./...` passes; `go vet` on three platforms compiles every implementer of `ports.RepositoryGateway`; the only edits to pre-existing tests are the three replaced allowlist tests, the nine-method list, the `TestRepositorySteps` addition, `visibility_stub_test.go` (`split` gains two forwarding methods) and `visibilityharness_test.go` (two methods).
- **Fake and contract.** 25 new scenarios (15 delete, 10 by id), each with a handler for the adapter (`repoStageHandler`), a staging for the fake (`StageRepository`) and an expectation. `TestAdapterStagesEveryRepositoryScenario` and `TestRepositoryScenariosAreAllStaged` enforce that no scenario is unstaged. The cancelled-context check now covers all four methods. The `network` expectation changed from `notSent && !n.NotSent` to `n.NotSent != notSent`: it is stricter (a false expectation now fails when the error says true) and it passes for all pre-existing scenarios. The `NotSent: false` cases on the adapter side that the fake can only declare (timeout, body cut) are covered by the adapter tests of section 2.2, not by the contract; acceptable, since the contract only needs the dropped case.
- **Fake behaviour** (`TestFakeRepositoryDeletionAndIdentifierRead`, `...RecordNothingWhenRefused`, `...OnCallHookSeesTheNewMethods`): separate reply lists per method, `ErrUnscripted` when exhausted, calls recorded with owner, name, id and time, a done context or a non-positive id records nothing and consumes nothing, the `OnCall` hook sees both methods.
- **Visibility harness `DeleteRepository`.** It checks the context and returns `*NetworkError{NotSent: true}` without touching its map, so the harness can never delete (verified by reading: no write to `h.repos`, no counter). Judgement of the `NotSent` choice: safe and defensible (nothing was sent, which is literally true), but it is the quiet choice: if a future change made `repops visibility` call it, the batch would report a plain "network error" and no test would notice. A recorded call count that the harness summary prints, or a test failure on any call, would make a misrouting visible (QA-W1-1, non-blocking). `GetRepositoryByID` there answers from the same map and counts a read; the visibility command never calls it.

## 6. Mutants

Fifty-two mutants of the new adapter and allowlist code, run against `internal/adapters/github`, `internal/testfakes` and `internal/core/ports` in a scratch copy. 47 killed, 5 survived, 0 build failures after repair (four mutants that did not compile were rewritten as E1 to E4 and killed; E5 added).

Survivors:

| Mutant | Judgement |
|---|---|
| A4 `maxIDDigits` 19 to 20 | Equivalent: a 20-digit id with no leading zero is at least 10^19, which overflows `int64`, so `ParseInt` refuses it anyway (E1, which removes the `ParseInt` error, is killed). The length cap is a cheap early exit |
| A6 `n > 0` to `n >= 0` | Equivalent while the leading-zero rule stands: `0` is the only id that parses to 0 and it starts with `0` |
| D22 drop `errBlocked` from the `NotSent` expression | Equivalent: a request the allowlist blocks never reaches `GotConn` |
| D8 remove the `ctx.Err()` pre-check in `DeleteRepository` | Near-equivalent: with a done context `http.Client.Do` sends nothing and `sendChange` returns `ctx.Err()`. The only observable difference is the order against an invalid segment (context error versus `NotSent`), which no test or caller depends on |
| I4 same in `GetRepositoryByID` | Near-equivalent, same reasoning (`id <= 0` versus the context error) |

The DEV's equivalents M5, M7, M21, M25 and M27 could not be matched to these by number (QA-W1-3). If they are the same five or the same kinds (the id length cap, the zero comparison, the blocked term, the two context pre-checks), QA agrees they are equivalent for the reasons in the table; any that differ must be sent to QA with their text before the carry-forward is closed.

## 7. Limits

- Windows only; `-race`, Linux and macOS execution wait for CI (#40).
- The 202 and 200 DELETE answers and the 409/422 texts are fixtures, not recorded GitHub answers (the contract constant says so). The real answers are for the live run (AC-33) and the operation's own tests in slice 2.
- The harness `DeleteRepository` and the exec-level classification of the new errors are not exercised by slice 1 (no operation exists yet).

## 8. Findings

| ID | Severity | Finding | Required |
|---|---|---|---|
| QA-W1-1 | non-blocking | `harnessRepository.DeleteRepository` returns a silent `NotSent` network error. It cannot delete, but a wrong future call would look like an ordinary network failure | Prefer a recorded call that the harness summary or a test asserts is zero; DEV's choice |
| QA-W1-2 | non-blocking | No test combines a done context with an invalid segment or non-positive id, so the order "context first" (D8, I4) is unpinned | Optional one-line test, or document the order as unspecified |
| QA-W1-3 | non-blocking | The DEV's mutant list (M5, M7, M21, M25, M27) was not available to QA; QA's own 52 mutants are in section 6 | DEV to send the five definitions if QA must sign them individually |
| QA-W1-4 | non-blocking | `ports/repository.go` doc comment: one line of the edited error list is much longer than its neighbours (cosmetic, `gofmt` clean) | Rewrap when next touched |
| QA-W1-5 | non-blocking | A 422 (and 409) to the DELETE carries GitHub's `message` only, not the `errors[]` texts that `SetVisibility` adds. This matches the plan and spec ("GitHub's message") and the test pins it | Slice 2 and the live run should confirm that the message alone is enough for "refused by GitHub" |

## 9. Carry-forward

**Slice 2 (delete operation):**

1. `Operation.Change` returns `ChangeAccepted` only for `Status == 204`; 200, 201, 202 and every other 2xx must return `0, nil` so `exec.change` goes to the state check with "unexpected response"; test it through the real `exec.Execute`.
2. Adapter errors that must reach the state check, not "refused by GitHub": `*UnexpectedError` with a 2xx status (body over the cap), `*UnexpectedError` 5xx, `*NetworkError{NotSent:false}` (drop, timeout, body cut after the status line), `context.DeadlineExceeded`. `*NetworkError{NotSent:true}` must stay "network error" with no state check. `exec` already routes these; add a stub-level scenario per case (AC-18, repository 2 of 3).
3. `CheckState`: the by-id 404 is an `*UnexpectedError` with `Status == 404`; a 2xx other than 200 from `GetRepositoryByID` (for example 204) is an `*UnexpectedError` with that status, must be treated as `unknown`, never as 404 or as a state; a `*NetworkError` from either read is `unknown` (its `NotSent` is always false for reads); 401, rate limit and SSO from either read stop the batch (AC-19 (v)); the 200-by-id with another id is `unknown`.
4. `GetRepositoryByID` with `id <= 0` (programming error only) is `unknown`, never a deletion result.
5. The `Read` visibility rule (S-13 first bullet) is duplicated in `core/deletion` with its own table (plan §4.3).
6. Decide QA-W1-1 before the operation tests rely on the visibility harness.

**Later slices:**

7. Slice 7: README and the D-11 amendment lines must state that the allowlist now carries the DELETE and the identifier GET (the code header already does); no document found claims "delete is blocked".
8. AC-33 live: confirm on the one real deletion the 204, the absence of a body and the `message` texts of 403, 404, 409 and 422 (section 7); exactly one DELETE per repository is asserted offline only.
9. CI (#40): run the new and transport tests on Linux and macOS and with `-race`.
