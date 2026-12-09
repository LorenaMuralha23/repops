# QA Validation: UC-06 Slice 3 (Copy Gate)

> **Status:** QA validation, 2026-12-09. Issue [#12](https://github.com/LorenaMuralha23/repops/issues/12).
> **Under test:** the uncommitted working tree on branch `feat/12-slice3-copy-gate` (base `39fd1a1`). New: `internal/core/ports/copier.go`, `internal/core/exec/copy.go`, `copy_test.go`, `internal/testfakes/execfake/copier.go`. Changed: `execute.go`, `revalidate.go`, `report.go`, `operation.go` and their tests, `internal/core/auth/probe_test.go`.
> **Checked against:** [UC-06 spec](../specs/uc-06-execution-safety-and-report.md) (D-054, D-056) §4.3, §4.4, §4.5, §4.8, §4.11, AC-03, 06, 11, 21, 26, 28, 29; [implementation plan](../architecture/plans/uc-06-implementation-plan.md) slice 3 (D-056); [ADR-0006](../architecture/adr/0006-local-copy-system-git.md) items 5-8; [slice 2 validation](validation-uc-06-slice-2.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. Mutations and probe tests ran on scratch copies outside the repository. No GitHub call, no real git, no interactive command.

## Verdict

**Approve.** No blocking finding. Five non-blocking findings (section 8). Nothing needs a new owner decision.

No path was found that sends a delete, for a deletion with copy, without a verified copy, a matching reference check and a passing final revalidation, in that order.

The approval covers the gate with fakes only. It does not cover interrupt, crash, output failure, the real copier, or any real request. The program still does not link the executor. As in slice 2, that is a condition of the approval: no caller may be added before slice 4 (QA-V80, QA-V84).

## 1. Scope

| Check | Result |
|---|---|
| New dependency | None. `go.mod` and `go.sum` unchanged; `go mod verify` passes; `go mod tidy -diff` is empty |
| Caller outside tests | None. `go list -deps ./cmd/repops` lists neither `core/exec`, `core/plan` nor `execfake` |
| Real git, HTTP or file system code | None. `core/exec`, `core/ports` and `execfake` import no `os`, `os/exec` or `net` package; no adapter file changed |
| Later-slice work | None found. The package comment states what is missing |
| Existing tests | One refusal case changed from "no copier yet" to "without a copier", which follows from this slice. No other assertion was removed or weakened |

## 2. Build and tests

```
$ gofmt -l .                                            -> (empty)
$ go vet ./...   (GOOS=windows, linux, darwin)          -> exit 0 each
$ go test -count=1 -timeout 5m ./...                    -> exit 0, every package with tests "ok"
$ go test -count=30 -shuffle=on ./internal/core/{exec,auth} -> ok, ok
$ go build ./cmd/repops                                 -> exit 0
$ go test -cover ./internal/core/{exec,auth}            -> exec 97.2%, auth 87.4%
$ git diff --check                                      -> exit 0
```

In `exec`, the only functions below 100% are the two `String` methods of `operation.go`.

## 3. Gate order

| Rule | Evidence | Result |
|---|---|---|
| Revalidation, copy, reference check, revalidation, delete | `process` returns the verdict at every step that does not say "proceed"; exact step log in `TestCopyGateOrder`; order mutants killed | Met |
| No copy without a positive first revalidation | Test and mutant | Met |
| The confirmed operation alone decides the copy | `withCopy` reads the confirmed kind, not the presence of a copier (mutant killed) | Met |
| Delete with copy without a copier is refused | `accepted`; no request, exit class failure | Met |
| Spacing waited after the copy and before the reference check and final read (§4.3) | Fake clock; four mutants that move or remove the wait are killed | Met |
| Nothing between the final read and the delete | Zero fake time (test and randomized run). The interrupt check is slice 4 | Met |
| No retry | One call each of `Copy`, `CheckReferences` and `Change` per repository; retry mutants killed | Met in the executor |
| Zero or unknown values never proceed | Copy status, pre-check kind, reference status, read result, change status. `proceed` needs exactly `CopyVerified` with a non-empty path, and exactly `RefsMatch` | Met |

### Randomized check

A QA probe ran 20000 deletion-with-copy batches of 4 repositories with random reads, copy results (statuses -3 to 12, empty paths, leftover folders), reference results, probe answers, change answers and state checks, against its own oracle:

- a delete only after a matching read, `CopyVerified` with a path, `RefsMatch` and a second matching read, in that order;
- at most one copy, one reference check and one delete per repository;
- no reference check without a verified copy, no copy without a positive read;
- the copy path on the entry only for a verified copy; the incomplete folder equal to the one the copier returned;
- no step for any repository after a batch stop;
- at least 1 s between deletes, no time between the final read and the delete.

No violation. 19343 deletes; outcomes: 11834 succeeded, 51580 failed, 4356 unknown, 12230 not executed; 7301 batches stopped.

## 4. Result rows

### Copy (§4.5)

| Row | Outcome, reason, detail | Stop | Paths | Result |
|---|---|---|---|---|
| Interrupted | failed, local copy failed, "interrupted" | No | incomplete | Match |
| git 401 | failed, credential rejected | Yes | incomplete | Match |
| git 403, global probe | failed, stop reason | Yes | incomplete | Match |
| git 403, repository differs | failed, changed since preview | No | incomplete | Match |
| git 403, specific / cannot tell | failed, local copy failed, the 403 phrase (plus "cause could not be determined"), git text | No | incomplete | Match |
| Five pre-checks | failed, local copy failed, the exact §4.11 string, no text | No | incomplete | Match |
| Not found, local, network | failed, local copy failed, phrase and text | No | incomplete | Match |
| Mismatch | failed, local copy failed, "copy verification failed" | No | incomplete | Match |
| Unclassified, unknown, zero, unknown pre-check, verified without a path | failed, local copy failed, "unclassified git failure" | No | incomplete | Match (see QA-V88) |
| Verified | proceeds | - | copy path | Match |

### Reference check (§4.4)

| Result | Outcome, reason, detail | Stop | Result |
|---|---|---|---|
| Unauthorized | failed, credential rejected | Yes | Match |
| Forbidden | the 403 probe rows below | per probe | Match |
| Not found | failed, revalidation could not be completed, "repository not found or not accessible" phrase | No | Match |
| Local, network, unclassified, unknown, zero | failed, revalidation could not be completed, the §4.11 phrase | No | Match |
| Differ | failed, changed since preview | No | Match |
| Interrupted | failed, interrupted (D-054 OQ-4) | No | Match |
| Match | proceeds | - | Match |

The copy path is kept on every row, and after a refused, ambiguous or stopping delete (§8).

### git 403 probes (ADR-0006 item 7c)

`GET /user` first; the repository read only when the credential works. 20 probe cases run for both the copy and the reference check: 401, rate limit, 403, SSO and a removed scope stop the batch; a difference, redirect or 404 is "changed since preview"; a match is repository-specific; anything else, an incomplete read included, is "cause could not be determined". Both probes are read-only and sent once. No row lets the repository proceed.

A stop that comes from the repository read (401, rate limit) is not listed in ADR-0006 step 2, but follows spec §4.4 rows 1 and 2.

### Final revalidation (AC-26)

New identifier, redirect, 404, changed visibility, changed fork status, network error, unknown value, empty result, a match returned together with an error, 401 and rate limit: no delete, copy path reported.

## 5. QA-V81 and QA-V82

Both closed. Lowering the 4xx upper bound to 450 or to 498 is now killed. Treating an expired deadline as an interrupt is killed, both before the probe and after its answer.

## 6. DEV's deviations and readings

DEV's own list of deviations and five readings was **not available** to this validation: it was not in the task and is not on #12. The rows below are the ones QA identified in the code. If DEV's list holds a point that is not here, it was not judged.

| Point | Judgment | Owner decision |
|---|---|---|
| The gate accepts a verified copy path that is not absolute | Accepted, see below | No |
| Fake copier in `testfakes/execfake` instead of `testfakes/copier.go` (plan §2) | Accepted. Test code, next to the fake operation | No |
| The folder in the result replaces the one announced during the copy | Consistent with the port contract ("the temporary folder that remains"). See QA-V88 | No |
| Reference check interrupted gives reason "interrupted", no detail | Required by D-054 OQ-4 | No |
| No text after the five pre-check details and "interrupted" | Consistent with AC-06 ("exactly its detail string"); §4.11 allows text but does not require it | No |
| An unknown pre-check kind is "unclassified git failure" | Required by §4.5 ("a result the executor does not know") | No |
| Spacing waited between the copy and the reference check | Required by §4.3 and AC-26 | No |

### Relative copy path

It is consistent with the approved text. Spec §4.3 asks for a positive copy success (clone, verification, rename). Plan §4.2 defines positive evidence as `CopyVerified` with a **non-empty** path. "Absolute" appears in plan §4.4 and in the port comment as what the adapter must deliver, and plan §7.1 already handles a non-absolute path in the report (placeholder).

It is safe for the gate: whether the path is relative does not change whether the copy was verified, which the executor can only take from the copier. The residual risk is after the deletion: the report would show a path the user may not be able to resolve. This is covered by QA-V87. Requiring an absolute path in the core would be stricter than the approved table and would also need no owner decision.

## 7. Falsifiability

QA's own mutations, one at a time on a scratch copy, run against `exec`, `auth` and `listing`. 79 mutants compiled and ran: **75 killed, 4 survived**.

The four survivors are one gap (QA-V85): the context given to `Copy`, to `CheckReferences`, to the `GET /user` probe after a git 403 and to the repository read after it can be replaced by one that is never cancelled.

## 8. Findings

### Blocking

None.

### Non-blocking

| ID | Finding | Suggested action |
|---|---|---|
| QA-V84 | Interrupt is not handled in the copy flow (extends QA-V80, section 9) | Slice 4, before any caller exists |
| QA-V85 | No test fails if the copy, the reference check or the git 403 probes stop receiving the signal context. An interrupt would then not terminate git | Slice 4: in each of the four calls, cancel and assert that the received context is done |
| QA-V86 | Contradictory "verified" results are accepted and the delete is sent: a temporary folder reported as remaining; a copy path equal to the announced temporary folder (rename not done); a pre-check kind set. The code follows plan §4.2, and only a faulty copier can produce them | #14: contract tests that a verified result has no remaining folder, no pre-check, and a path different from the temporary one. Optional hardening in slice 4: treat these as unclassified |
| QA-V87 | Nothing checks that the verified copy path is absolute, and the fixtures (`/backups/repo-1`, destination `backups`) are not absolute paths on Windows | #14: pass an absolute destination folder and test that the returned path is absolute. Slice 5: use really absolute paths per OS in the restore-command tests |
| QA-V88 | If a result carries no `TempFolder`, the folder announced through `onTempFolder` is dropped, even for a zero or unknown result. A folder left on disk would then not be reported as incomplete (§4.5) | #14: contract test that every non-verified result with a remaining folder, including a leftover found by the pre-check, sets `TempFolder`. Alternative: the executor keeps the announced path when the status is unknown |

## 9. Interrupts in the copy flow: what slice 4 must test

Observed today on a cancelled context, deletion with copy of 2 repositories:

| Cancel | Observed | Expected (spec §4.9, plan A-3) |
|---|---|---|
| During the first read, which still answers | `Copy` is called; `failed` local copy failed, "interrupted" | `failed` "interrupted", no copy started |
| During the copy, which reports interrupted | `failed` local copy failed, "interrupted" | Same, with the incomplete folder |
| During the copy, which finishes anyway | `failed` "interrupted" with the copy path, only because the reference check honors the context | Same, by the executor's own check |
| During the reference check | `failed` "interrupted", copy path | Same |
| During the final read, which still answers | **the delete is sent** | `failed` "interrupted", copy path, no delete |
| During `GET /user` after a git 403 | local copy failed, "cause could not be determined" | `failed` "interrupted", incomplete folder |
| Any of the above, repository 2 | `failed` "revalidation could not be completed" | `not executed` "interrupted", no step |

Slice 4 tests, in addition to the seven of QA-V80:

1. Cancel inside each step with a fake that **completes anyway** (first read, copy, reference check, final read) and inside `ChangeInFlight(true)`: no later step, no delete, copy path or incomplete folder reported. Fakes that honor the context hide a missing check.
2. Cancel during the copy: the copier's context is done, `failed` local copy failed "interrupted", incomplete folder, never a copy path.
3. Cancel during the spacing wait of a deletion with copy: it ends at once, `failed` "interrupted", copy path.
4. Cancel during each probe after a git 403, in the copy and in the reference check: aborted gives `failed` "interrupted"; an answer that did arrive keeps its row; a stop from `GET /user` still wins (A-3).
5. Interrupt together with git 401 or a global 403 in either step: the stop reason wins, for this repository and the rest.
6. Interrupt during the delete of a deletion with copy: real outcome, copy path kept, state check completes.
7. A panic inside `Copy` and inside `CheckReferences`: incomplete folder or copy path respectively (AC-17). Today only the entry field is tested, through `ProcessOne`.
8. The child-process kill during a copy (AC-23, slice 6): no delete recorded.

## 10. Hygiene

The 13 changed and new Go files were scanned: no control, format or unusual space characters other than tab and line feed; no CR or BOM; the only non-ASCII character is the section sign. No local path, email address, private key or token-shaped value.

## 11. Limitations

- Windows only; Linux and macOS were vetted, not run (D-025).
- No `-race` run. `exec` starts no goroutine.
- Everything is verified against fakes. The real copier (verification, rename, error classification, `TempFolder`, path form, redaction of its text) is #14.
- DEV's list of deviations and readings was not available (section 6).
- `docs/project-status.md` still lists QA-V81 and QA-V82 as open; they are closed by this slice.
- No commit, push, PR, board change or comment was made, as instructed. The `[QA]` evidence is not yet on #12.
