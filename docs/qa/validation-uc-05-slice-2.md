# QA Validation: UC-05 Slice 2 (the deletion Operation, `core/deletion`)

Issue #14, branch `feat/14-slice2-operation`, uncommitted tree. Status of this record: **Validated** by QA against the working tree on the date of the run. Offline only: no GitHub call, nothing live, no repository touched. All probes and mutants ran in scratch copies of the tree; the production tree and tests were not edited.

Scope reviewed: `internal/core/deletion/{operation,harness_test,operation_test,scenarios_test}.go`, `internal/adapters/github/deletion_stub_test.go`, the `deletions` counter in `internal/cli/visibilityharness_test.go`, against spec S-13, S-14, section 4.11 (option (d) table), AC-14, AC-18, AC-19, AC-21, the UC-05 plan (sections 4, 9, 10, 15, 18), the UC-06 executor (`core/exec`) and the slice 1 carry-forward.

## 1. Verdict

**APPROVE.** No blocking finding. Six non-blocking findings (QA-W2-1 to QA-W2-6, section 8). The operation reports exactly what the spec table asks, and the executor turns it into the right outcome in every combination QA could build. QA found no way to make an existing repository `succeeded`, to hide a deletion behind `failed` through the operation's own logic, or to send a second DELETE.

Two residual risks come from the specified design, not from the code (QA-W2-6). They are for the owner and for the live run.

## 2. Evidence summary

| Check | Result |
|---|---|
| `go vet ./...` with GOOS windows, linux, darwin | clean |
| `gofmt -l internal cmd` | no output |
| `go.mod`, `go.sum` | unchanged (`git status` clean for both) |
| `go test -count=1 ./...` | all packages ok (adapters/github 32 s, cli 59 s, deletion 0.7 s) |
| Flakiness: `-run TestDeletion` in adapters/github with `-cpu` 1, 2, 12, "1,4", `-count=2` | pass every time, about 32 s each |
| Flakiness: core/deletion `-count=20 -cpu 1,4` | pass |
| Hidden Unicode in the new and edited files (scan of every non-ASCII code point, format and control categories) | none; the only non-ASCII character is U+00A7 (section sign) in comments |
| Personal paths, tokens, key blocks in new files | none |
| Import allow-list and no-goroutine test, deliberately broken (section 6) | caught in 8 of 9 attempts; the 9th is QA-W2-5 |
| Token echo (AC-21) | no leak (section 5) |

## 3. Operation semantics

Read from `operation.go` and confirmed by the probes below.

- **Kind.** `New` keeps the operation only for `KindDelete` and `KindDeleteWithCopy`; anything else (visibility change, the zero value) becomes the unset operation, which `exec.Execute` refuses before any request. Mutants N1 to N6 are killed by the core tests.
- **Read.** Delegates to `GetRepository(owner, name)` and returns the gateway error untouched. Visibility is valid only as ASCII-case-insensitive `public` or `private`, and a present `private` field must agree; otherwise `Visibility` is blanked and the executor fails closed (incomplete). The fork flag and the archived flag are returned as read. Archived is not compared for a deletion (the executor does that), which is correct per AC-21 ("archived changed proceeds").
- **Change.** `ChangeAccepted` only when the adapter reports exactly 204. Another 2xx returns `0, nil`, which the executor sends to the state check. Every error is returned as given (so `NotSent` and the ambiguous classes reach the executor unchanged).
- **CheckState.** Read 1 by confirmed identifier. Error that is not a 404: returned as is. 200 with the confirmed identifier: `StateNotApplied`, no name read. 200 with another identifier (or 0): result carries that identifier, which the executor ignores (unknown). 404: read 2 by name; 404 there is `StateApplied`, any other result is the undetermined zero result or the error. At most two reads, no retry, no goroutine, the given context passed straight through.

### 3.1 Independent matrix (CheckState x executor)

QA wrote its own table-driven probe through the real `exec.Execute` (3 repositories, repository 2 under test, original DELETE answered 500). It crosses 28 results for the identifier read with the same 28 for the name read (784 combinations), with its own oracle written from the spec table, not from the DEV tests.

Results of the identifier read: 200 same id same name; 200 same id other name (renamed); 200 other id; 200 id 0; 404; 404 wrapped with `%w`; 204; 201; 301; 304; 410; 401 typed; 401 untyped `UnexpectedError`; 403 with SSO; 403 probed global (scope missing); 403 probed repository-specific; 403 probe undetermined; 403 untyped; 429 typed; 429 untyped; secondary rate limit; 5xx; network error after connection; network error not sent; `context.DeadlineExceeded`; `context.Canceled`; malformed body (`UnexpectedError` 200); plain error.

Checked in every combination: the outcome against the oracle, the batch stop, exactly one `DELETE octo/repo-2`, exactly one read by id and one name read only after a 404 (so two reads in total), no read after a stopping cause, repository 3 started only when no stop.

| Outcome class | Combinations | Meaning |
|---|---|---|
| `succeeded` | 4 | only (404 or wrapped 404) by id **and** (404 or wrapped 404) by name |
| `failed` "change not applied" | 56 | only 200 by id with the confirmed identifier (renamed or not), any name read (never made) |
| `unknown` "verify on GitHub" with a stop cause | 210 | 401 (typed or untyped), rate limit (typed, untyped 429, secondary), SSO, a 403 probed global ("insufficient permission"), by id or, after a 404, by name |
| `unknown` "verify on GitHub", no stop | 514 | everything else, including 200 other id, 200 id 0, 204, 201, 301, 304, 410, 5xx, timeout, network, canceled, malformed, repository-specific or undetermined 403, and 404 followed by anything other than 404 |

Zero mismatches against the oracle. A 2xx other than 200 on a read (204, 201) is an `UnexpectedError` with that status in the adapter, so it is never read as a 404, and stays unknown (also asserted by DEV test "a 204 by identifier is never a 404").

Attempts to break the invariant, all negative: a repository that still exists reported `succeeded` needs both reads to say 404 (the specified residual, QA-W2-6); a deleted repository reported `failed` needs a 200 by the confirmed identifier, which would mean GitHub itself says it exists; a second DELETE was never sent in any combination or e2e case.

## 4. End to end through `exec.Execute` on a stateful TLS stub

QA wrote its own stateful `httptest` TLS server (HTTP/2 offered, production `newClient` with only the stub certificate added, real clock). The DELETE really removes state; reads answer from that state. Repositories 1 and 3 are plain successes.

| Case | Result | DELETE of repo 2 |
|---|---|---|
| normal | all `succeeded`, state removed | 1 |
| DELETE applies, answers 500 | `succeeded` (404 and 404) | 1 |
| DELETE applies, answers 200 | `succeeded` | 1 |
| DELETE applies, then hangs past the client timeout | `succeeded` via the state check | 1 |
| DELETE 500, no effect | `failed` "change not applied" | 1 |
| renamed before the run, old name 404 | `failed` "changed since preview", no DELETE | 0 |
| renamed before the run, old name 301 | revalidation `failed` (the 301 is not followed), no DELETE | 0 |
| recreated (same name, other id) | `failed` "changed since preview", no DELETE, the new repository untouched | 0 |
| renamed between Read and DELETE, DELETE gets 404 | `failed` "repository not found"; renamed repository still exists | 1 |
| renamed between Read and DELETE, DELETE 500 | `failed` "change not applied" (200 by id) | 1 |
| DELETE 500, id 404, name 200 | `unknown`; no re-send | 1 |
| DELETE 500, both reads 404 though the repository exists | `succeeded` (QA-W2-6) | 1 |
| DELETE 401 / secondary rate limit / 403 SSO / 403 with `delete_repo` missing | repo 2 `failed` with the stop cause, repo 3 `not executed`, no request for repo 3 | 1 |
| DELETE 500 then 401 on the id read | `unknown` with the stop cause, repo 3 not started | 1 |
| revalidation read answers 500 | `failed` "revalidation could not be completed", no DELETE, batch continues | 0 |

Spacing: in every case the gap between two DELETE requests was at least 1 s on the real clock (asserted per run).

Interrupts (cancel arriving while the request is in flight, 300 ms server delay, second repository must not start):

| Interrupt during | Result |
|---|---|
| revalidation read | repo 1 `failed` "interrupted", no DELETE, ended in about 8 ms (not the 10 s client timeout), repo 2 `not executed` |
| DELETE | request finishes on the detached context, `succeeded`, sent once, repo 2 not started |
| id read after a 500 | finishes, `succeeded`, no re-send |
| name read | finishes, `succeeded`, no re-send |
| probe after a 403 | finishes, `failed` "remote authorization refused (HTTP 403)", batch ends interrupted |

The 30 s detached deadline itself is asserted by the DEV test (`TestDeletionInterruptDuringCompletionRequests`, deadline between 29 s and 30 s, context not done); QA did not duplicate it and did not run a 30 s timeout.

Not tested by QA, by instruction: the copy gate (slice 5).

## 5. AC-21 and secrets

QA probe: for DELETE and the id read answering 307, 401, 403, 404, 409, 422, 429, 500, 200 and 202, every body echoed the token (plain, as `Bearer <token>`, inside `errors[]`), and `Location`, `X-GitHub-SSO` carried it too. The report (`%v`, `%+v`, `%#v`, every detail text, reason and phrase) never contained the token, and the stub log shows no request to a `Location` target. The DEV's `TestDeletionNeverLeaksTheToken` passes in the same way.

## 6. Mutation testing

QA ran 61 mutants of `operation.go`, each against **both** `core/deletion` tests and `adapters/github` `-run TestDeletion` (two of them, C6 and K20, did not compile at first and were re-run in a compilable form). The DEV's list M1 to M34 was not available by number; every kind named in the task is covered here (Change accepts any 2xx, 200, 202; error swallowed; owner and name swapped; DELETE sent twice; CheckState `byID.ID != r.ID`, no `r.ID > 0` guard, 200 by id applied, 4xx or 301 as 404, all errors go on to the name read, both 404 gives not applied, 404 by id alone applied, errors swallowed, id+1, extra name read, id read retried; Read never blanks, ignores private, swaps owner and name, `strings.ToLower`; New keeps any kind, refuses the copy kind). Additional QA mutants: DELETE retried on error, error type lost in Change and Read, detached context in Change and CheckState, name read 200 as applied, name-read error as applied or swallowed, evidence ID changed in four ways, `isNotFound` widened to 301, 2xx, 410, 5xx and every 4xx, trimmed or case-sensitive visibility, visibility derived from `private`, missing `private` as invalid, forced fork or archived flag, Read by id, Kind always delete, folder dropped.

Result: 58 of 61 killed by the core tests; 48 killed by both suites. Three survived the core suite (K4d, K16, K20 below); ten more survived only the stub suite.

Survived in **both** suites:

| Mutant | Judgement |
|---|---|
| K4d `isNotFound` also accepts 410 | real gap, QA-W2-2. A 410 on both reads would turn into `succeeded`, which the spec table does not allow (only 404 and 404) |
| K20 `isNotFound` without `errors.As` (direct type assertion, a wrapped 404 no longer recognised) | gap against the documented contract, QA-W2-3. Equivalent today because the adapter returns the typed error unwrapped |
| K16 not-applied evidence is `byID.ID` instead of `r.ID` | equivalent: in that branch they are equal |

Survived the **stub** suite but killed by the core suite (the stub file tests the production client, not these units): C5 (accepts 205 to 299), K2 (no `r.ID > 0` guard), K17, N1, N2, N4, N5, N6, R14 (`TrimSpace` on visibility), R15 (missing `private` invalid). Accepted: those are unit rules, and the core suite pins each one. C5 is the only one a wire row would also cheaply cover (QA-W2-4).

Import allow-list and no-goroutine test, attacked in a scratch copy: importing `net/http`, `os`, `core/visibility`, `adapters/github` or `core/auth`; a `go` statement in an existing or a new file; `time.AfterFunc`. All eight were caught. Not caught: a production file in a **subdirectory** of `core/deletion` (the scan reads only the package directory, QA-W2-5).

## 7. Harness counter (QA-W1-1)

`harnessRepository.DeleteRepository` now counts calls that get past the context check and returns the `NotSent` network error as before; `TestHarnessRepositoryIsStateful` pins the count and that the fixture is untouched.

QA mutant: `visibility.Operation.Change` calls `DeleteRepository` before `SetVisibility` (result ignored). Outcome: `TestVisibilityHarnessRehearsal` (cases A1, A7, B1, A8) and `TestHarnessRepositoryIsStateful` stay **green**. The counter is asserted to be zero only in case A8, where the batch has nothing to change and no batch runs at all, so that assertion cannot fail for a wrong call. (Other cli and visibility tests with different fakes did fail on the mutant, so the regression would not pass the suite, but not through the counter.) See QA-W2-1.

## 8. Findings

| ID | Severity | Finding | Recommendation |
|---|---|---|---|
| QA-W2-1 | non-blocking | The `deletions` counter makes a wrong call visible only if asserted where a batch really runs. It is asserted zero only in A8 (nothing to change, no batch), so the QA mutant that deletes in the visibility operation passes all harness tests | Assert `h.deletions == 0` in A1, A7 and B1 (the cases that execute changes) |
| QA-W2-2 | non-blocking | Mutant K4d survives both suites: no test answers the id read or the name read with 410 (or another non-404 4xx that is neither 401, 403 nor 429) after a 404 on the other read | Add a 410 row (and one more 4xx such as 400) for each read in `TestCheckStateIsOptionD` and a wire row in the stub option-d test; expect `unknown` |
| QA-W2-3 | non-blocking | Mutant K20 survives: no test wraps a 404 (`fmt.Errorf("...: %w", err)`). The port documents typed errors, and the adapter does not wrap, so this is a latent rather than a live defect | Add a wrapped-404 row for each read, or document that errors are never wrapped |
| QA-W2-4 | non-blocking | The stub suite only sends 200 and 202 as the "other 2xx" on DELETE (mutant C5, 205 to 299, survives it). Core tests cover it | Optional: one 205 row (or 206) in `TestDeletionRequestAnswersOnTheStub` |
| QA-W2-5 | non-blocking | The import and goroutine scan reads only the package directory; a subpackage under `core/deletion` would go unchecked | Optional: walk the tree with `filepath.WalkDir`, or note that the package is flat by design |
| QA-W2-6 | residual (owner and live run, no change requested) | (a) After an ambiguous DELETE, 404 by id plus 404 by name is read as deleted. If GitHub answered 404 to both for another reason (an outage or an authorization quirk), an existing repository is reported `succeeded`. Spec H-2 accepts this; QA reproduced it (section 4). (b) A 200 by the confirmed identifier is "not applied" even if the answer is stale (replica lag after a real deletion), so a deleted repository can be reported `failed` "change not applied"; the report is wrong but safe. (c) The DELETE goes to `/repos/{owner}/{name}`; a rename and name reuse between the Read and the DELETE cannot be excluded by any client-side test, only made unlikely by the 1 s window | Keep these as stated limitations in the final report wording and in the live run notes; the owner confirms the report text for "change not applied" does not promise that the repository exists |

## 9. Carry-forward

Slice 3 and later (QA's list, in order of use):

1. Slice 3 (confirmation and preview): nothing in this operation depends on it. The final report text for `failed` "change not applied" and `unknown` should say the state is unconfirmed (QA-W2-6 b).
2. Slice 4 (`LocalCopier` port and fake): `deletion.New` accepts `DeleteWithCopy`, but `exec` still refuses it without a copier; re-run the AC-18 and AC-19 rows with a copy kind once the fake exists (the operation does not change, the executor path does).
3. Slice 5 (copy gate): the second revalidation reuses `Read`; test that a repository changed between the copy and the final read gets no DELETE (not tested here, by instruction).
4. Slice 6 (the real copier): none for this operation.
5. Slice 7 (`runBatch` call site and CLI): verify one `DELETE` per repository through the CLI dispatch (AC-14), the spacing with a controlled clock, and that the harness counter assertion of QA-W2-1 is in place before the rehearsal.
6. Slice 8 (CI, docs): keep `-run TestDeletion` in adapters/github (about 30 s) within the CI budget; the stub tests use the real clock.
7. Live run (AC-33): do not provoke the ambiguous state check; the option-d reading of `GET /repositories/{id}` (undocumented) stays "observed once in PoC-4". At the live run, record that a 404 by id and a 404 by name both appear after a real 204, and record any 410 or other unexpected status.
8. Before the first live deletion, the owner decides on QA-W2-6 wording (accepted risk of H-2).

## 10. Limitations of this validation

- No live GitHub behaviour was observed. Everything about `GET /repositories/{id}` rests on the stub and on PoC-4.
- The DEV's mutant list could not be matched by number; QA's 61 mutants cover its described kinds.
- The 30 s detached deadline was not exercised with a real 30 s wait; QA relied on the DEV's deadline assertion and observed the detached behaviour at 300 ms.
- The scratch probes (matrix, stateful stub, leak and interrupt probes, mutation runner) are not committed; their results are tabulated above. They can be re-supplied on request.
