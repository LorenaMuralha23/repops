# QA Validation: UC-04 Slice 2 (port, adapter, allowlist, fake)

> **Status:** QA validation, 2026-12-09. Issue [#13](https://github.com/LorenaMuralha23/repops/issues/13).
> **Under test:** uncommitted working tree on branch `feat/13-slice2-port-adapter`: `internal/core/ports/{repository,github,listing}.go` and `repository_test.go`; `internal/adapters/github/{client,repository}.go` and `transport_test.go`, `allowlist_repos_test.go`, `repository_test.go`, `repository_contract_test.go`, `transport_patch_test.go`; `internal/testfakes/repository.go`, `repository_contract.go`, `repository_test.go`; one amendment paragraph in ADR-0002.
> **Checked against:** [UC-04 plan](../architecture/plans/uc-04-implementation-plan.md) §2, §4.2, §4.5, §5, §9 (slice 2 row), §9.1, §14, §14.1, §18, D-2, D-8, QA-P4-4/5/7/11/12/13; [UC-04 spec](../specs/uc-04-change-visibility.md) §4.10, S-7, S-8, P-9, AC-16..AC-19, AC-21, AC-27, AC-28; [slice 1 validation](validation-uc-04-slice-1.md) carry-forward C1..C8; [UC-06 plan](../architecture/plans/uc-06-implementation-plan.md) and the real `internal/core/exec` code (`change.go`, `revalidate.go`, `operation.go`); [ADR-0002](../architecture/adr/0002-architecture-style.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `CGO_ENABLED=0` and no C compiler (no `-race`), no WSL, no Docker. Mutants and probes ran in scratch copies of the module outside the repository; the repository was not modified by QA (only this file was added). No GitHub call, no real credential. The DEV report was not used as evidence; every result below was produced by QA.

## Verdict

**APPROVE.** No blocking finding. Nine non-blocking findings (QA-U2-1 to QA-U2-9) and a carry-forward list (section 9).

The adapter is correct on every point QA could probe: the request on the wire is exactly one field with an explicit length and no chunking, `NotSent` follows "a connection was obtained" and cannot be confused with a response in either direction, the allowlist is strict, and the fake and the adapter pass the same 26-scenario contract. Of 95 valid mutants, 83 were killed and 12 survived: 5 are equivalent (no observable difference), 2 are equivalent in behavior (defense in depth), and 5 expose test gaps with no production defect (QA-U2-1 to QA-U2-4). The most useful of them is QA-U2-1: an in-flight `PATCH` that ignores its context passes every test.

## 1. Commands and results

| Command | Result |
|---|---|
| `go test -count=1 ./...` | all packages `ok` (cli 48.8 s, github 2.4 s, testfakes 0.6 s, ports 0.8 s, exec 0.8 s) |
| `go test -count=5 ./internal/adapters/github ./internal/testfakes ./internal/core/ports` | `ok` (no flake in 5 runs, github 8.9 s) |
| `go vet ./...` with `GOOS=windows`, `linux`, `darwin` | clean (Linux and macOS compiled and vetted, not executed) |
| `gofmt -l .` | empty |
| `go build ./cmd/repops` | ok (binary removed afterwards) |
| `git status --short go.mod go.sum` | empty (no new dependency; new production file imports only the standard library and `core/ports`) |
| UC-01/02/03/06 tests unchanged | `git status` shows only two existing test files modified: `transport_test.go` (slice 1 list becomes seven methods, plus the guard) and `core/ports/repository_test.go` (adds `zero private` and `TestRepositorySteps`, additive); every other pre-existing test file is untouched and passes |
| Unicode scan (Python, categories Cf, Cc, Zl, Zp and any non-ASCII) over every modified or new file | flagged only `U+2192` (an arrow) at ADR-0002 line 51, which is in `HEAD` too (not in the diff); the `§` in comments is the only other non-ASCII character. No bidi or zero-width character. Scan of all tracked `.go/.md/.json/.mod` files for category Cf: 0. The hostile strings in tests are written as `\u202e` escapes (`repository_test.go:105`, `allowlist_repos_test.go:129`), not raw characters |
| Secret and personal path scan (the owner's local user name and home path, `ghp_`, `gho_`, `github_pat_`, `BEGIN ... PRIVATE`) | only the module import path `github.com/<owner>/repops/...`; tests use the sentinels and the literal `"tok"` |

## 2. The adapter, independently

### 2.1 The request on the wire (own raw-socket probe, not a repository test)

A scratch test pointed the client at a plain TCP listener and dumped the bytes of `SetVisibility(..., "public")` (token replaced by `<TOKEN>`):

```
PATCH /repos/o/r HTTP/1.1
Host: 127.0.0.1:<port>
User-Agent: repops
Content-Length: 23
Accept: application/vnd.github+json
Authorization: Bearer <TOKEN>
Content-Type: application/json
X-Github-Api-Version: 2022-11-28
Accept-Encoding: gzip
Connection: close

{"visibility":"public"}
```

Exactly one field, explicit `Content-Length`, no `Transfer-Encoding`, no idempotency header, `Connection: close`. `Accept-Encoding: gzip` is added by Go's transport; the body cap is applied after decompression (`io.LimitReader` on the decoded body), so it is not a bypass. The repository test `TestSetVisibilityBodyIsNotRewindable` asserts `GetBody == nil` and `TestSetVisibilityRequestShape` asserts the same facts at the server. Headers equal `GetUser`'s (`Authorization`, `Accept`, `X-GitHub-Api-Version`, `User-Agent`; read in `repository.go` and `user.go`). The token appears in no URL, query, error text or `%v/%+v/%#v` of a result (`TestRepositorySecretsNeverLeak`, mutant R36 killed).

The body is chosen from the fixed table `visibilityBodies`; the argument's text is never copied (twelve hostile arguments, including `public","archived":true`, are refused with `NotSent` and zero requests).

### 2.2 `NotSent` against the real transport

Rule: `NotSent = errors.Is(err, errBlocked) || !gotConn`, where `gotConn` is set by `httptrace.GotConn`. A response implies a connection, so a response is never `NotSent`; a body-read failure is never `NotSent` (hard-coded false); everything that fails before the TLS handshake finishes is `NotSent`. Cases run by the repository tests and reproduced by mutants:

| Case | `NotSent` | Evidence |
|---|---|---|
| closed port | true | `TestNotSentIsDecidedByAConnection/closed_port` and the contract scenario |
| `DialContext` override returning `*net.DNSError` | true | subtest, zero requests at the stub |
| TLS handshake failure (untrusted certificate) | true | subtest, zero requests |
| allowlist block (`errBlocked`) | true | `TestBlockedRequestsMapPerMethod` (PATCH `NotSent`, GET `UnexpectedError{Status 0}`) |
| invalid segment or visibility argument | true, no request | `TestAdapterChecksSegmentsOnItsOwn` (transport replaced by a counter, so the adapter check is proven without the allowlist) |
| connection hijacked and closed after the request was read | false, one request | subtest and `TestSetVisibilityDropAfterSendIsAmbiguous` on the production constructor with the h2 stub |
| `http.Client.Timeout` after the connection | false, `Timeout` true | subtest |
| body cut after the status line | false | subtest |

Mutants confirm each direction: always-false (R06), always-true (R07), no trace (R37b `Store(false)`), `!gotConn` dropped (R09) and the body-read `NotSent: true` (R12) are all killed. R08 (`errBlocked ||` removed) survives and is equivalent: the allowlist runs inside `RoundTrip`, before any connection, so `!gotConn` is already true.

Context: a context that is done before the call, or ends during the call, returns `ctx.Err()` itself, `context.Canceled` and `context.DeadlineExceeded` alike, compared with `!=` (not `errors.Is`) in `TestRepositoryMethodsReturnTheContextError`. Gaps in this area are QA-U2-1 and QA-U2-2.

### 2.3 Status classification (own cases plus the contract)

| Response | Result | Checked by |
|---|---|---|
| GET 200 | `RepoState`, absent values stay zero (`Flag` absent, not false) | R53, R54, R55 killed |
| 401 | `ports.ErrRejected` | contract, R15 killed |
| 403 SSO header | `*ForbiddenError{SSO: true}` | contract |
| 403 not a rate limit | `*ForbiddenError`, `Detail` = message alone | contract, R19 and R47 killed |
| 403 archived | `*ForbiddenError`, `Detail` equals `exec.archivedMessage` exactly | contract (`forbidden(...)` compares `Detail` with `!=`) |
| 403 with `remaining 0` or secondary text | `*RateLimitError` | contract |
| 404 | `*UnexpectedError{404}` | contract |
| 422 (PATCH) | `*UnexpectedError{422}`, `Detail` = `message; err1; err2; err3` | `TestVisibilityChange4xxDetail...`, R16, R17, R18, R44, R48 killed |
| 301, 302, 307, 308, both methods | `UnexpectedError.Redirect()`, second server sees 0 requests | `TestRedirectsAreNeverFollowedOrReSent`, R46 killed |
| 5xx, 429 | one request per call, no retry | `TestRepositoryCallsOnTheProductionTransportAreNotRetriedByStatus` |
| PATCH 200 to 299, any body, even `not json` | `VisibilityChange{Status, State}` (zero `State` if unreadable), nil error | `TestSetVisibility2xxIsAlwaysAnAnswerNotAnError`, R13 and R14 killed |
| body over the cap | `UnexpectedError{Status: resp status, "too large"}` (for a PATCH 200 this reaches `exec.change` as an `UnexpectedError` with status 200, which goes to the state check, the safe branch) | R40 killed |

`id` is parsed from the raw JSON token and is valid only as a positive int64: a string, a fraction, an exponent, zero, negative, `null` and 20 digits all give 0 (cases in `TestGetRepositoryParsesWhatIsPresent`; R45 killed). `visibility`, `private`, `fork`, `archived`, `owner.login` and `name` are pointer-typed, so absence is visible (R53..R57 killed). A body that is not an object of the expected types (`null`, `[]`, `"x"`, `7`, empty, truncated, `{"private":"yes"}`, `{"owner":"x"}`) is a "malformed response body" `UnexpectedError` for `GET` and the zero state for a `PATCH` 2xx (R33 killed).

**403 narrowing (the DEV's deviation).** Plan §4.2 says that for the visibility `PATCH` the `Detail` of a 4xx is the message plus the first three `errors[].message` values, and §4.2's table says the archived text "arrives in `Detail`" of a `ForbiddenError`. `exec.changeForbidden` (`internal/core/exec/change.go:86`) tests `forbidden.Detail.String() == archivedMessage`, an exact comparison. If the 403 `Detail` also carried `errors[].message` values, the archived text would stop matching whenever GitHub adds an `errors` array, and the repository would fall to the probe row (a slower, still safe path) instead of the immediate refusal. The narrowing keeps the plan's intent. R19 (403 uses the joined detail) is killed by a test that sends an `errors` array with a 403. My verdict: acceptable without the owner; it is a precision of the plan, not a change of behavior or scope. It should be written down (QA-U2-5).

### 2.4 The allowlist

`allowed` keeps its four exact entries (`TestAllowlistKeepsFourExactEntriesAndAPattern`: `len == 4`, pattern equal to `{https, api.github.com}`; C20, a fifth entry, is killed), `TestProductionClientConfiguration` and `TestAllowlistRefusesEverythingElse` (DELETE `/repos/o/r` stays refused) pass unchanged. The pattern accepts only `GET` and `PATCH`, on the API scheme and host exactly (host case, port, `github.com`, `api.github.com.evil.example` all refused), path `/repos/{owner}/{repo}` with each segment `[A-Za-z0-9._-]+`, not `.` or `..`. `RawPath != ""` (so `%2f`, `%2e%2e`, `%20`, `%41`), query, `?` alone, fragment, user info and `Opaque` are refused. Verified by the 52-row refusal table plus nine hand-built URLs, and by the mutants: allow DELETE (C01), allow PUT (C02), PATCH only or GET only (C03), any scheme (C04), any host (C05), `%` in a segment (C06), no `..` (C07), no `.` (C08), empty segment (C09), no digits (C10), `RawPath` check removed (C11), query (C13), `ForceQuery` (C14), fragment (C15), user info (C17), unclosed body of a blocked request (C18), case-insensitive host (C19), `pathRepos` without the trailing slash (C21) and non-ASCII bytes in a segment (C22) are all killed.

Lookalikes: a segment with `U+00E9` (as a raw character, as `%C3%A9` and as a Unicode escape) and with `U+202E` is refused by the byte-wise ASCII check (C22 proves the test would notice). A trailing slash, a double slash and a deeper path are refused. The one hole a test does not close is QA-U2-4 (`Opaque` together with a valid `Path`).

`TestProductionClientRefusesWritesElsewhereBeforeAnyConnection` runs the production constructor against the h2 stub with DELETE, PUT, POST, HEAD, OPTIONS and malformed PATCH paths: each returns `errBlocked`, with 0 requests and 0 connections at the stub (carry-forward C2, C4).

## 3. The port types against the real `exec.Operation`

Read in `internal/core/exec/{operation,change,revalidate}.go`:

- `RepoState.Private Flag` is additive and not read by `exec.compare` (it checks `ID`, `Owner`, `Name`, `Visibility`, `IsFork`, `IsArchived`); the zero value is absent. The visibility operation of slice 3 must apply the S-7 agreement rule itself, as planned.
- `exec.change` needs: `ChangeAccepted` only from a nil error; a nil error with `0` goes to the state check; `*ForbiddenError` (SSO direct stop, archived by `==`, else probe); `*UnexpectedError` (`Redirect()`, 422 with `inProgressPart` in `Detail`, 404, other 4xx, else state check); `*NetworkError{NotSent}`; `context.DeadlineExceeded`; and `ErrRejected` and `*RateLimitError` by `directStop`. `VisibilityChange{Status, State}` carries exactly what `Operation.Change` needs to apply the S-8 rule (status 200, `ID`, visibility, `Private` agreement). The adapter's mapping of each response to one of these types is the table in section 2.3.
- New `Step` values: nothing in `core`, `cli` or `exec` switches on `Step`; `TestRepositorySteps` checks the names and uniqueness; adding two values is additive.
- `ForbiddenError` doc ("also returned by `RepositoryGateway`") and the `GitHubGateway` doc ("the adapter's transport also never re-sends") are comment-only changes and now accurate. The `(listing only)` left in the `GitHubGateway` doc is correct for that interface.
- `exec/operation.go` still says an `UnexpectedError` "carries GitHub's message alone in `Detail`"; for the visibility `PATCH` 4xx this is no longer exact (QA-U2-6).

## 4. The fake and the contract

26 scenarios (12 for `GetRepository`, 14 for `SetVisibility`) plus a cancelled-context check run against both the fake (`TestFakeRepositoryContract`) and the adapter through a local stub (`TestAdapterRepositoryContract`); 56 PASS lines in the combined verbose run. `TestAdapterStagesEveryRepositoryScenario` and `TestRepositoryScenariosAreAllStaged` prevent a scenario from being left unstaged.

How well do they bind? Five mutants of `StageRepository` (archived detail changed, 404 as 410, `NotSent` false, 204 as 200, unreadable body with a state) are killed by the fake contract; the adapter contract kills the matching adapter mutants (R13, R14, R18, R31, R33, R34, R35, R41, R47, R50). The fake validates only the visibility argument (F01 and F05 killed) and the context (F03, F04 killed), records requests (F02, F06, F07 killed), and does not validate owner and name, which its doc comment states; those rules are tested against the adapter only.

Observations on the contract (not defects): the GET network scenario asserts `NotSent` only when the expectation is true, so it does not forbid `NotSent: true` on a read; 429, an invalid body on a PATCH 4xx, and a 403 carrying `errors[]` are covered by adapter tests, not by the shared contract. None of these can make the fake lie about what slice 3 observes.

## 5. h2 stub, GOAWAY, count guard

- `gatewayMethods()` has seven entries; `TestTransportIsHTTP1Only`, `...DroppedConnectionSendsExactlyOneRequest` and `...DoesNotReuseConnections` run for every one against the production constructor, all PASS (21 subtests), plus the negative control that the default transport negotiates `h2`.
- `TestGoawayControlAndPatch`: the control shows the default transport sending at least two HTTP/2 requests for a rewindable PATCH; the production client sends exactly one HTTP/1.1 request (`h2 = 0`, `http/1.1 = 1`). T01 (`DisableKeepAlives = false`) and T02 (HTTP/2 enabled) are killed.
- `TestGatewayMethodListIsComplete`, tried to break: (a) adding an exported method `DeleteRepository` to `*Client` fails it (client set has eight names against seven); (b) adding `Ping()` to `RepositoryGateway`, to `*Client` and to the fake, so everything compiles, fails it (interfaces and client have eight names, the list seven). It reflects over both interfaces and the client's exported methods; it does not check that each list entry really calls the method it names (a copy-paste error would pass). That is acceptable.

## 6. Mutants

Scratch copy of the module, one change at a time, `go test -count=1` of `internal/adapters/github` and `internal/testfakes` (plus `go build`); three of my first mutants did not compile and were rewritten (R26, R37, R43), those are not counted.

| Group | Valid | Killed | Survived |
|---|---|---|---|
| `repository.go` (R01..R57, with the rewritten ones) | 59 | 49 | 10 |
| `client.go` allowlist (C01..C22) | 22 | 20 | 2 |
| `transport.go` (T01, T02) | 2 | 2 | 0 |
| fake (F01..F07) | 7 | 7 | 0 |
| contract stage (S01..S05) | 5 | 5 | 0 |
| **Total** | **95** | **83** | **12** |

Killed mutants, by property: body table and shape (R01..R05, R52, R51), NotSent and the trace (R06, R07, R09, R12, R26b, R37b, R43b), context (R10, and the F03/F04 fake equivalents), status ranges (R13, R14, R15, R31, R33, R34, R35, R40, R46, R47, R50), detail composition (R16..R19, R41, R44, R44b, R48), parsing (R22, R23, R45, R53..R57), segment validation in the adapter (R24, R25), headers (R27..R30), secrets (R36), allowlist (C01..C22 except C12 and C16), transport (T01, T02), fake (F01..F07), contract stage (S01..S05).

Survivors:

| Mutant | Verdict | Why |
|---|---|---|
| R08 `errBlocked ||` removed from `NotSent` | equivalent | the block happens before `GotConn`, so `!gotConn` already holds |
| R20 `id >= 0` | equivalent | `id == 0` leaves `State.ID` at 0 either way |
| R21 no `TrimSpace` on the raw `id` | equivalent | `json.RawMessage` holds no surrounding space |
| C12 `ok` of `strings.Cut` ignored | equivalent | `/repos/o` leaves an empty name, rejected by `validSegment` |
| R42 4xx range 400..498 | equivalent for classification | a 499 becomes `UnexpectedError` via `quoted`, same type and status; only its `Detail` composition (message alone) differs |
| R38, R39 `ctx.Err()` pre-check removed | equivalent in behavior (defense in depth) | Go's transport refuses a request whose context is done before connecting; the test sees `context.Canceled` and zero requests either way |
| R37c trace attached to `context.Background()` instead of `ctx` | **gap** | QA-U2-1 |
| R11 ctx error not unwrapped when the body read fails | **gap** | QA-U2-2 |
| R49 `Timeout` flag dropped on a body-read failure | **gap** | QA-U2-2 |
| R32 `GET` accepts any 2xx | **gap** | QA-U2-3 |
| C16 `u.Opaque == ""` removed | **gap** | QA-U2-4 |

I could not map the DEV's own M05 and M18 to these, because the DEV report was not used; both of mine that look like "equivalents" (R08, R38/R39) are judged above on their merits.

## 7. Findings

All non-blocking.

**QA-U2-1 (non-blocking, test gap): an in-flight `PATCH` that ignores its context passes every test.** `SetVisibility` builds the request on `traced := httptrace.WithClientTrace(ctx, ...)`. With the mutant `httptrace.WithClientTrace(context.Background(), ...)` (R37c) the `PATCH` is no longer cancellable by `ctx`; `TestRepositoryMethodsReturnTheContextError` still passes because the call then ends through `http.Client.Timeout` (5 s) and the code returns `ctx.Err()` after the fact. Reproduced: the subtests `SetVisibility/during` and `deadline_during_the_PATCH` each took 5.00 s with the mutant (against 0.00 s and 0.10 s with the real code, measured). No defect in the code today, and in production the executor's detached context deadline (30 s) equals the client timeout, so the effect would be small; but AC-28 and "ctx errors unwrapped" are about promptness. Fix: assert that those two subtests return in well under the client timeout (for example under 2 s), which fails the mutant.

**QA-U2-2 (non-blocking, test gap): the body-read failure path of the `PATCH` is only partly tested.** R11 (context error not returned unwrapped when the response body read fails after a cancel) and R49 (`Timeout` flag not set on a body-read timeout) survive. `exec` treats both results the same (state check), so there is no behavior risk now. Add one subtest: headers sent, body stalled, cancel or deadline, expect the context error itself; and a body stall past `http.Client.Timeout`, expect `Timeout` true and `NotSent` false.

**QA-U2-3 (non-blocking, test gap): `GetRepository` with a 2xx other than 200.** R32 (accepting 201..204) survives. A 201 with a valid repository body would be returned as a state. Plan §4.2 says "200 on GET". Add a case with 201 and a valid body and 204 expecting `UnexpectedError`.

**QA-U2-4 (non-blocking, test gap): `Opaque` with a valid `Path` is not tested.** C16 survives: the tests use `Opaque` with an empty `Path` (which fails the pattern anyway). The check is pre-existing and real defense (an opaque URL is sent as the request target); add one hand-built URL with a valid `Path` and an `Opaque` value to `allowlist_repos_test.go`.

**QA-U2-5 (non-blocking, record the narrowing): the 403 `Detail` is the message alone.** See section 2.3. Acceptable because `exec.changeForbidden` compares with `==`; no owner decision needed. Write it into the plan or the slice 3 notes so the literal wording of §4.2 ("Detail of a 4xx") is not later "fixed" back (R19 is killed by a test that would then fail, which is good), and add one sentence to the `RepositoryGateway` doc: the `Detail` of a `ForbiddenError` is GitHub's message alone; the `Detail` of a `PATCH` 4xx `UnexpectedError` is the message followed by up to three `errors[].message` values.

**QA-U2-6 (non-blocking, documentation): `exec/operation.go` says an `UnexpectedError` carries "GitHub's message alone".** It is no longer exact for the visibility `PATCH` 4xx. A comment-only edit in slice 3 (A-8 forbids behavior changes in `exec`, not comments), or a note in the plan.

**QA-U2-7 (non-blocking, low probability): the 300-rune truncation can drop the "in progress" text.** `safeDetail` truncates the joined detail (message first, then the three error messages) to 300 runes before `exec` looks for `previous visibility change is still in progress`. Probe: a 400-character `message` plus `errors[0].message` carrying the sentence gives a 303-byte `Detail` that does not contain it, so the repository would be `failed` "refused" with the text instead of "try again later". Safe (a per-repository failure, no state change). Also the `exec` match is case-sensitive on `previous visibility change is still in progress` (the plan says lower-case; the constant is lower-case but the `Detail` is not lowered): GitHub's observed text "A previous visibility change..." matches. The live run (L2/L4 are the owner's) would show whether either matters.

**QA-U2-8 (non-blocking, informational): the JSON keys are matched case-insensitively and a duplicate key keeps the last value.** Probe: `{"ID":5,"VISIBILITY":"public"}` is read as `id` and `visibility`; `{"id":5,"id":6}` gives 6. GitHub sends lower-case, unique keys; every field is still checked by the revalidation and a mismatch fails closed, so there is no practical effect. Noted for completeness.

**QA-U2-9 (non-blocking, cosmetic): comment and wording.** `repository_test.go:178` names `TestBlockedPatchIsNotSent` above `TestBlockedRequestsMapPerMethod`. In the ADR-0002 amendment (section 8) the text adds one sentence to the plan's wording; faithful but longer.

## 8. ADR-0002

`git diff` of `docs/architecture/adr/0002-architecture-style.md` is one blank line and one paragraph after item 2 ("Exactly three ports" is left as is):

> *Amendment (D-061):* One GitHub port, two interfaces, one adapter: `GitHubGateway` (authentication and listing) and `RepositoryGateway` (single-repository read and visibility change), both implemented by `adapters/github.Client`; the port count is still three kinds of outside world (GitHub, local git, credential store). The split is interface segregation: the guard, listing, permission and probe code see no write method ([UC-04 plan](../plans/uc-04-implementation-plan.md) §4.2, D-2, D-8).

It is the D-8 item 2 wording of plan §4.2 word for word, plus a reasoning sentence taken from the same section, labeled D-061 as the D-057 amendment above it is labeled D-057. Nothing else in the ADR changed. Not yet amended, correctly for this slice: item 1 (`core/visibility`) and the ADR-0005 item 3 check, which the plan puts with slices 3 and 5.

## 9. Carry-forward

**Slice 3 (the Operation)**
1. `Read`: apply the S-7 rule (valid `visibility`, case-insensitive, and `Private` must agree when present) over the `RepoState` this adapter returns; return the adapter's error unwrapped.
2. `Change`: `ChangeAccepted` only for `Status == 200`, `State.ID == r.ID`, visibility equal to the target and `Private` consistent (SI-5); anything else with a nil error returns `0, nil`. A 2xx with an unreadable body arrives as the zero `State`.
3. Do not rely on the fake to validate owner and name; only the adapter does.
4. Tests through the real `exec.Execute` and the real adapter over the stub (AC-16, AC-18 classification, AC-19, AC-27, AC-28), using the `NotSent` matrix of section 2.2; keep batches small, the 1 s spacing runs on the real clock.
5. AC-28: the `PATCH` must not be cancelled by an interrupt (detached context with a deadline); add the elapsed-time assertions of QA-U2-1 and QA-U2-2 while there.
6. Carry QA-U2-5 and QA-U2-6 (record the 403 narrowing, correct the `exec/operation.go` comment).
7. ADR-0002 item 1 amendment line for `core/visibility`; ADR-0005 item 3 check (plan D-8).
8. Close QA-U2-3 and QA-U2-4 as small test additions in `repository_test.go` and `allowlist_repos_test.go`.

**Slices 4 to 6 and the live run**
9. (Slice 5) Production-wiring test: `Gateway` and `Repositories` are the same non-nil client (SI-1); `main.go` passes one client twice.
10. (Slice 5) The preview's current-visibility text, the AC-21 sentinels and the real `Deps.GOOS` call site, as in plan §14.1.
11. (Slice 6, C8) Whole-suite regression again; `-race` and Linux/macOS execution remain unverified here (no C compiler).
12. (Live run L1, C6) Confirm the real GitHub negotiates HTTP/1.1 with the production client; H-1 and H-2 (real `visibility` and `private` fields, public direction body); whether the real archived 403 text equals `exec`'s constant, where the real 422 text sits (QA-U2-7), and the real `id` as a positive JSON integer.
13. (Owner machine, C7) Behavior under a real proxy and `HTTPS_PROXY`: `GotConn` after a proxy `CONNECT` was reasoned about, not tested.
14. (Limitation) The `NotSent` rule rests on `httptrace.GotConn`; it was tested against a local stub, a closed port, a dial override and an untrusted certificate, not against a real network path. A wrong `false` can only turn a failed repository into `unknown`, never into a false `failed`.

## 10. Limitations

Windows only; no `-race`; no Linux or macOS execution; local stubs only; no GitHub call; the 95 mutants cover `repository.go`, the allowlist, the transport and the fakes but not `classify.go` beyond R46; the DEV's mutant list was not used. All 12 survivors are classified above; none is an unexamined result.
