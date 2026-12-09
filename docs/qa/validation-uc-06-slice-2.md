# QA Validation: UC-06 Slice 2 (Executor Without Copy)

> **Status:** QA validation, 2026-12-08. Issue [#12](https://github.com/LorenaMuralha23/repops/issues/12).
> **Under test:** the uncommitted working tree on branch `feat/12-slice2-executor` (base `54429ef`). New: `internal/core/exec`, `internal/testfakes/execfake`. Changed: `internal/core/auth/probe.go` and `probe_test.go`.
> **Checked against:** [UC-06 spec](../specs/uc-06-execution-safety-and-report.md) (D-054, D-056), [implementation plan](../architecture/plans/uc-06-implementation-plan.md) slice 2 (D-056), [plan review](plan-review-uc-06.md), [slice 1 validation](validation-uc-06-slice-1.md), [ADR-0005](../architecture/adr/0005-github-api-access.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. Mutations and probe tests ran on scratch copies outside the repository. No GitHub write, no live call, no interactive command.

## Verdict

**Approve.** No blocking finding. Four non-blocking findings (section 8). No reading or deviation needs a new owner decision.

The approval covers the executor without copy, with fakes. It does not cover interrupt, crash, output failure, the pre-execution check, the local copy, rendering, or any real request. The program does not link the executor, so nothing here can change a repository today. That is a condition of the approval: no caller may be added before slice 4 (QA-V80).

## 1. Scope

| Check | Result |
|---|---|
| New dependency | None. `go.mod` and `go.sum` unchanged; `go mod verify` passes; `go mod tidy -diff` is empty |
| New command or option | None. `go list -deps ./cmd/repops` lists neither `core/exec`, `core/plan` nor `execfake` |
| HTTP write code | None. No adapter file changed; `exec` imports only core packages and the standard library |
| Later-slice work | None found. The package comment states what is missing |
| Existing tests | `probe_test.go` only gained tests; no existing assertion was changed |

## 2. Build and tests

```
$ gofmt -l .                                            -> (empty)
$ go vet ./...   (GOOS=windows, linux, darwin)          -> exit 0 each
$ go test -count=1 -timeout 5m ./...                    -> exit 0, every package with tests "ok"
$ go test -count=30 -shuffle=on ./internal/core/{exec,auth} -> ok, ok
$ go build ./cmd/repops                                 -> exit 0
$ go test -cover ./internal/core/{exec,auth}            -> exec 96.2%, auth 87.4%
```

In `exec`, the only functions below 100% are the two `String` methods of `operation.go`.

## 3. Safety rules

| Rule | Evidence | Result |
|---|---|---|
| Only confirmed items are acted on (BR-17) | `run` ranges over `Confirmed.Items()`, a copy; skipped items are never started; every call gets the confirmed snapshot, never the observed state. Changing the caller's slice after `Confirm` changes nothing (test) | Met |
| Change only after a positive revalidation | One call site of `Operation.Change`, reached only through `proceed == true` | Met |
| Revalidation is the last thing before the change | Between them: the `inFlight` flag and `Observer.ChangeInFlight(true)`, no wait and no I/O of its own. Zero fake time between the read returning and the change starting (test). The interrupt check is slice 4 | Met |
| No retry (FR-35) | One call site, no loop around it; a retry mutant is killed | Met in the executor. Transport behavior is #13 |
| Unknown or unlisted never becomes success | `Succeeded` is set in two places only: nil error with `ChangeAccepted`, and `StateApplied` with the confirmed identifier | Met |
| Detached contexts with deadlines (S-10) | Change, the probe after it, the state check and its probe each get their own 30 s context that an interrupt does not cancel (test, mutants killed) | Met |
| Delete with copy refused | `accepted` lists the two allowed kinds; also refused when the implementation's `Kind()` differs | Met |
| QA-V75 (zero `Item`, unset operation) | Both refused before any request | Closed |
| QA-V76 (incomplete read taken as "no") | Completeness, both flags included, is checked before any comparison and before `Skip` | Closed |

### Randomized check

A QA probe ran 20000 batches of 4 repositories with random read results, change answers, errors (including wrapped errors and statuses 0 to 600), state checks and probe answers, against its own oracle:

- a change request only after a complete, matching read; at most one per repository;
- `succeeded` only with an accepted change or an "applied" state check on the confirmed identifier;
- `unknown` only after a state check;
- no request for any repository after a batch stop.

No violation. Outcomes seen: 10729 succeeded, 35489 failed, 20887 unknown, 12895 not executed.

## 4. Spec tables

| Table | Rows in this slice | Result |
|---|---|---|
| 4.4 revalidation | 1-4, 6, 8-12 | Each gives the specified outcome, reason, detail and stop. Rows 5 and 7 are git rows (slice 3) |
| 4.6 change responses | All 14 | Match, in "first match wins" order. Untyped 401, 403 and 429 are treated as their typed errors |
| 4.7 archived exception | Visibility change only, no probe | Match |
| 4.8 batch stops | All four reasons | The repository is `failed`; the rest `not executed` with the same reason and retry-after; skipped and finished keep their outcome; no further request or progress line |
| 4.10 ambiguous | All five rows | Match. A non-global 403 on the state check stays `unknown` and the batch continues (plan A-1) |
| 4.11 reasons and phrases | Those of this slice | Texts match the spec byte for byte |

AC coverage claimed by the plan for slice 2 (01-03, 05, 07-11, 13, 14, 21, 27) is present at capability level. AC-03 "the redirect target is never requested" stays with #13 and #14 (plan 8.2).

## 5. `ProbeAccess` and listing

A differential test ran the `ProbeForbidden` of `54429ef` and the new one over 128 cases (16 probe answers, with and without SSO, live, cancelled before, cancelled during, expired deadline). Three differ:

| Probe answer | Before | After |
|---|---|---|
| Untyped 401 | access restricted, undetermined | credential rejected |
| Untyped 429 | access restricted, undetermined | rate limit |
| Typed `*ForbiddenError` | access restricted, undetermined | access restricted, global |

None of the three can come from the current adapter: `GetUser` returns `ErrRejected` for 401, `*RateLimitError` for 429, and never `*ForbiddenError`. Listing behavior is therefore unchanged, and the UC-01 and UC-02 tests pass.

## 6. DEV's choices

### (a) Interrupt deferred to slice 4

It matches the plan: slice 4 holds "interrupt rows", with AC-15 and AC-16 (plan section 9). It is safe only because nothing calls `Execute`. Observed today with a cancelled context:

| Cancel | Observed |
|---|---|
| Before `Execute`, 3 repositories | 3 progress lines; all `failed` "revalidation could not be completed" / "unexpected response from GitHub"; no request |
| During read 1, which still answers | **the change of repository 1 is sent**; 2 and 3 `failed` as above |
| During read 1, aborted | 1 to 3 `failed` as above; no change |
| During change 1 | 1 `succeeded`; 2 and 3 `failed` as above |

So the outcomes under interrupt are wrong today, and the only thing preventing later changes is that `Read` honors the context. What slice 4 must test is listed under QA-V80.

### (b) Deviations

| Deviation | Judgment |
|---|---|
| Test operation in `testfakes/execfake` instead of `testfakes/operation.go` | Accepted. Reproduced: placing it in `testfakes` gives "import cycle not allowed in test" for `core/auth` |
| `ProbeAccess` treats typed forbidden and untyped 401/429 as global | Accepted. Extends the fail-closed rule of plan 4.3 to the probe; no effect on listing (section 5) |
| `Observer` partly unused (`Starting` error ignored, `OutputFailed` not read) | Accepted for this slice; slice 4 and AC-30 |
| `Config` takes `Access` | Accepted for this slice. Slice 4 adds the pre-execution check and must use the token it returns for reads, changes, state checks and probes |
| Extra refusals (nil operation, gateway or observer; negative identifier; duplicate with a skipped item) | Accepted. All fail closed, with exit class failure |

### (c) Readings

| Reading | Decided by approved text? |
|---|---|
| No detail on `not executed` entries after a stop | Yes. Spec 4.8 and AC-11, AC-27 ask for "the same reason" plus retry-after; 4.11 makes the detail optional |
| Archived message matched exactly | Yes. ADR-0005 item 4a row 3 quotes the whole message; spec 4.7 accepts that another text falls through |
| "still in progress" matched as a substring | Yes. Spec 4.6 quotes a fragment of the message observed in PoC-4, which contains it. See QA-V83 |
| Any 3xx is "changed since preview" | Yes. Plan 4.3 defines the redirect as `Redirect()`, any 3xx. Spec 4.4 and 4.6 say "redirect" |
| SSO 403 drops GitHub's message | Yes. ADR-0005 item 4a row 2 and spec 4.11 give the fixed phrase; appending text is allowed, not required. Same as listing |

## 7. Falsifiability

QA's own mutations, one at a time on a scratch copy, run against `exec`, `auth` and `listing`. 104 mutants compiled and ran: **100 killed, 4 survived**.

| Survivor | Meaning |
|---|---|
| A second spacing wait added after the revalidation | Equivalent: the time has already passed. Moving the wait there is killed |
| Archived comparison removed from revalidation | Equivalent: an eligible visibility-change item is never archived, and a newly archived one is skipped first |
| Upper bound of "other 4xx" lowered from 499 to 450 | Test gap, QA-V81 |
| Expired deadline treated as interrupt by `ProbeAccess` | Test gap, QA-V82 |

## 8. Findings

### Blocking

None.

### Non-blocking

| ID | Finding | Suggested action |
|---|---|---|
| QA-V80 | Interrupt is not handled (section 6a): a cancel between revalidation and change still sends the change, later repositories are reported `failed` instead of `not executed`, they still get progress lines, and the spacing wait cannot be aborted | Slice 4, before any caller exists. Tests: (1) cancel inside a read that still returns a match, and inside `ChangeInFlight(true)`: no change, `failed` "interrupted"; a mutant removing the check must fail; (2) cancel after repository 1, with a fake read that ignores the context: no request and no progress line for the rest, all `not executed` "interrupted"; (3) cancel in the spacing wait: ends at once, `not executed`; (4) aborted read and aborted revalidation probe: "interrupted", not "revalidation could not be completed" or "cause could not be determined"; (5) cancel during change, its probe and state check: real outcome, rest `not executed`; (6) a batch stop and an interrupt together: the stop reason wins; (7) a second interrupt changes nothing |
| QA-V81 | No test sends a change-request status above 422 in the 4xx range, so narrowing the range (making 451 or 499 ambiguous) goes unnoticed | Add 499 or 451 to `TestChangeResponses` |
| QA-V82 | No test covers `ProbeAccess` with an already expired deadline, which plan 6.5 says is a failed probe, not an interrupt | Add the case with slice 4 |
| QA-V83 | The two recognized texts are matched against `Detail`, which the adapter fills from the body's `message` (or `error`) only. PoC-4 records the 422 text but this validation did not confirm which body field carried it. If it were under `errors[]`, the "try again later" phrase would be lost (still `failed` "refused by GitHub", so safe) | #13: contract test with the real body shape of both refusals |

## 9. Hygiene

The 13 changed and new Go files were scanned: no control, format or unusual space characters other than tab and line feed; no CR or BOM; the only non-ASCII characters are the section sign and an arrow. No local path, email address, private key or token-shaped value (the two scanner hits in `execute_test.go` are `\n` escapes in a format string). The test token is an obvious placeholder.

## 10. Limitations

- Windows only; Linux and macOS were vetted, not run (D-025).
- No `-race` run. `exec` starts no goroutine.
- Everything is verified against fakes. How the real adapter reports observations (`NotSent`, success status, evidence identifier, redaction of `Detail`) is #13 and #14.
- Reads and the revalidation probe have no deadline of their own in the executor; they rely on the adapter's 30 s client timeout, which #13 must keep for the new methods.
- `docs/decisions.md` records the authorization of slice 1 (D-057) and the plan with per-slice commit and PR (D-056); QA did not check any separate authorization for slice 2.
- No commit, push, PR, board change or comment was made, as instructed. The `[QA]` evidence is not yet on #12.
