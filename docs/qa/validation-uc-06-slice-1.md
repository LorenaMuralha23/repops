# QA Validation: UC-06 Slice 1 (Foundations)

> **Status:** QA validation, 2026-12-08. Issue [#12](https://github.com/LorenaMuralha23/repops/issues/12).
> **Under test:** the uncommitted working tree on branch `feat/12-slice1-foundations` (base `357e64b`). New: `internal/core/plan`, `internal/core/status`, `internal/core/ports/repository.go`, `internal/core/text/redact.go`, with their tests. Changed: `internal/adapters/github/classify.go`, `internal/core/ports/github.go`, `internal/core/ports/secret.go`, `docs/architecture/adr/0002-architecture-style.md`.
> **Checked against:** [UC-06 spec](../specs/uc-06-execution-safety-and-report.md) (D-054, D-056), [implementation plan](../architecture/plans/uc-06-implementation-plan.md) slice 1 (D-056), [plan review](plan-review-uc-06.md), BR-04, BR-13, BR-14, BR-17, NFR-05, [decisions](../decisions.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. Mutations and probe tests ran on a scratch copy outside the repository, deleted afterwards. No GitHub write, no live call, no interactive command.

## Verdict

**Approve.** No blocking finding. Six non-blocking findings (section 6), one of which needs a confirmation from the owner (QA-V74).

Slice 1 has no caller in the program: nothing here can send a request or change a repository. The approval covers the foundations only. It says nothing about execution behavior, which does not exist yet.

## 1. Scope

| Check | Result |
|---|---|
| `go.mod`, `go.sum` | Unchanged; `go mod verify` passes; `go mod tidy -diff` is empty |
| New dependency | None. `plan` imports `model` and the standard library; `status` imports only `strconv` |
| New command or option | None. Nothing outside `plan` and `status` imports them |
| Write request | None. No HTTP code added; the adapter allowlist is untouched (device code, token, `GET /user`, GraphQL) |
| Existing tests | No existing test file was modified |
| Later-slice work | None (no `exec`, copier, probe change, report or wiring) |

## 2. Build and tests

```
$ go vet ./...   (GOOS=windows, linux, darwin)          -> exit 0 each
$ gofmt -l .                                            -> (empty)
$ go test -count=1 -timeout 5m ./...                    -> exit 0, every package with tests "ok"
$ GOOS={linux,darwin} go test -c ./internal/core/{plan,status,text,ports} -> compile
$ go test -cover ./internal/core/...                    -> plan 88.2%, status 100%, text 100%, ports 92.4%
```

The statements of `plan` not covered are in `String` methods; `Confirm`, `Skip`, the constructors and the accessors are at 100%.

## 3. Rules checked

### 3.1 Confirmed set (ADR-0002 item 3, BR-17, AC-24)

- A package outside `plan` cannot build a non-empty `Confirmed`. A probe file with a keyed literal, an unkeyed literal and a conversion from a look-alike struct failed to compile in all three forms.
- Inside `plan`, `Preview.Confirm` is the only constructor. Every refusal returns the zero value.
- The set is immutable: `NewPreview`, `Confirm` and both `Items` accessors copy. `RepoSnapshot` holds only value fields (the `*Location` inside `time.Time` is not a way to change the set), and `Operation` is a value type.
- Residual, outside this code: a caller can compute the answer from `EligibleCount`. The plan records this as a review item for #13 and #14.

### 3.2 BR-04 and A-5

Besides DEV's table, a QA probe tried every Unicode code point before and after the number, and in several positions of `y` and `yes`:

```
accepted number variants=100 yes variants=10 unexpected=[]
```

The only characters accepted around the number are Unicode white space. The only variants of `yes` accepted are ASCII casings, with or without a final line feed. Confirmed as required: leading zero, sign, decimal point, non-ASCII digits and U+017F in place of `s` are refused; for make private, surrounding white space is refused; an unset operation and a preview with nothing eligible are refused for every answer.

Note for #13 and #14: because surrounding white space includes line breaks, `Confirm` accepts `"\n4"` for a number. This follows BR-04, and assumes the caller passes one line.

### 3.3 BR-13

Reasons match spec section 4.11 and BR-13 word for word. Precedence is "already <visibility>", then fork, then archived. Only a visibility change skips. Both listing and REST casings match. `strings.EqualFold` is safe here: neither `public` nor `private` has a letter with a non-ASCII case fold.

### 3.4 Exit classification (spec section 5, NFR-05)

A QA probe compared `Classify` with an independent reading of the table over all sequences of up to 4 values from `{-1, 0, 1..5, 6}`, with and without `internalError` (9362 cases): no difference. Unknown and zero outcomes count as undone; a crash or refusal is never success; an interrupt needs no input (D-054 OQ-6). `Classify(nil, false)` is success, as NFR-05 requires for nothing to do; a refused empty set must therefore pass `internalError`, as plan section 3 says.

### 3.5 Zero values

| Value | Zero means | Fails safe |
|---|---|---|
| `Kind`, `Operation`, `Visibility` | unset; invalid constructor input gives unset, never a delete | Yes |
| `Confirmed`, `Preview` | no set; the zero preview confirms nothing | Yes |
| `Outcome`, `Class` | no outcome (undone); no class | Yes |
| `Flag`, `RepoState` | absent, incomplete | Yes in the type; see QA-V76 |
| `NetworkError.NotSent` | may have been sent (ambiguous) | Yes; no code sets it yet |
| `SkipReason`, `Item` | `NotSkipped`: eligible | No; see QA-V75 |

### 3.6 Redaction

No weakening found.

- The new form list contains the six old forms, in the old relative order, plus four git header forms tried first. The token pattern is the same. `ports.Redacted` and `text.Redacted` are the same string. Length bounding still happens after redaction.
- A differential probe compared the redaction on `HEAD` with `text.Redact` on 100000 inputs built from every form of random secrets: **0** inputs where the new code left a secret form that the old code removed. Outputs differ only where the header form occurs, now removed whole:

```
header old="eC1hY2Nlc3MtdG9rZW46[REDACTED]" new="[REDACTED]"
```

- The adapter's leak and classification tests pass unchanged.

## 4. Falsifiability

QA's own mutations, one at a time on the scratch copy. 55 mutants compiled; **53 were killed, 2 survived**.

| Area | Mutants | Examples | Survived |
|---|---|---|---|
| `Confirm`, BR-04, A-5 | 15 | `Atoi` parsing, Unicode fold, trim on `yes`, count of selected instead of eligible, unset operation accepting `yes`, wrong answer returning the set, shared slices | 0 |
| Single constructor | 7 | second function, pointer mutator, package variable, alias, exported field, two value-receiver methods | 2 (QA-V77) |
| Operation, BR-13 | 10 | empty folder giving a plain delete, precedence swaps, delete skipping, case-sensitive match | 0 |
| Outcomes and classifier | 8 | each undone value ignored, skipped counted as success, `internalError` ignored, zero outcome as success | 0 |
| `Flag` | 3 | zero as false, unlisted value as present | 0 |
| Redaction and adapter | 12 | header forms removed or tried last, each form dropped, redaction after truncation, secrets not passed | 0 |

`NetworkError.NotSent` is a field with no behavior in this slice, so no test can fail on it yet.

## 5. Departures from the plan and choices it left open

The QA task did not list DEV's two deviations, and no DEV comment on #12 records them. The first two rows below are the departures QA found by comparing the diff with the plan; if DEV meant others, they have not been judged.

| Item | QA judgment |
|---|---|
| Second ADR-0002 amendment (`Outcome` in `core/status`). D-056 D-8 lists only the `ConfirmedSet` line for ADR-0002 | Content accepted: it matches plan section 2 and QA-P6-12. Approval record: QA-V74 |
| `ports/secret.go` edited, not listed in plan section 2: `Redacted` now comes from `core/text` | Accepted. One definition of the mark, no import cycle, no behavior change |
| Plan says "no behavior change" for `classify.go`, but the header form is now redacted whole | Accepted: strictly stronger (section 3.6) |
| Extra accessors (`Preview.Operation`, `Items`, `EligibleCount`) and a source-reading constructor test | Accepted. Accessors return copies |
| Invalid target or empty folder gives the unset operation instead of an error | Accepted: fails safe |
| `Skip` takes plain values so listing and revalidation share it | Accepted, with QA-V76 |
| Number compared as text; line ending removed before the check | Accepted: matches A-5 |
| Skip reason texts live in `plan/eligibility.go`, not with the `exec` reason constants (plan section 7) | Accepted; add the file to the AC-24 review list in slice 6 |

## 6. Findings

### Blocking

None.

### Non-blocking

| ID | Finding | Suggested action |
|---|---|---|
| QA-V74 | The ADR-0002 amendment cites "owner approval 2026-12-08" for `Outcome` in `core/status`. `docs/decisions.md` has no record of an approval beyond D-056, whose D-8 text does not include this line. QA cannot verify the approval from the repository | Owner or orchestrator confirms before the commit; record it, or reword the line to cite only plan section 2 (D-056) |
| QA-V75 | The zero `Item` is eligible (`NotSkipped` is the zero `SkipReason`). Not reachable today: items come only from `NewPreview`, and the zero `Confirmed` has none. Related: a preview of an unset operation reports `HasEligible` true, so a caller would prompt and then be refused (nothing runs) | Slice 2: build no `Item` by hand outside tests; refuse a zero identifier and an unset operation in `Execute`, as planned |
| QA-V76 | `Skip` takes plain booleans and treats an empty visibility as eligible, and `Flag.Value()` returns `false` for an absent value. A revalidation that calls `Skip` before checking completeness would read an incomplete response as "not a fork, not archived" | Slice 2: check completeness (including both flags' `present`) before comparing or calling `Skip`; test it (planned under AC-05) |
| QA-V77 | `TestConfirmIsTheOnlyConstructor` lets two in-package changes through: a value-receiver method that writes into `c.items[0]` (shared backing array), and one that returns a modified copy as `any`. No such code exists | Accept, and cover by the AC-24 review in slice 6; or tighten the test to reject assignments inside `Confirmed` methods |
| QA-V78 | `Class` zero is "no class". The future mapping to exit codes must not send an unmapped class to `0` | Slice 6: map explicitly with a non-zero default and test it |
| QA-V79 | `Preview.Confirm` assumes `answer` is one line typed by the user (section 3.2). Only its comment enforces that | #13 and #14: pass one line, discard earlier input (D-051), and test that a wrong typed answer starts nothing |

## 7. Hygiene

All 17 changed and new files were scanned: no control, format or unusual space characters other than tab and line feed; no CRLF or BOM; the only non-ASCII characters are the section sign and an arrow. No local path, email address, private key or token-shaped value of realistic length. Test secrets are obvious placeholders.

## 8. Limitations

- Windows only; Linux and macOS were vetted and compiled, not run (D-025).
- No `-race` run. The slice has no goroutine.
- AC-04, AC-20 and AC-21 are only partly covered by slice 1 (rule, classifier and answer check). Their execution parts belong to slices 2 to 6.
- No commit, push, PR, board change or comment was made, as instructed. The `[QA]` evidence is not yet on #12.
