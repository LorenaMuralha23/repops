# QA Validation: UC-03 Slice 1 (Selection Core)

> **Status:** QA validation, 2026-12-07. Issue [#11](https://github.com/LorenaMuralha23/repops/issues/11).
> **Under test:** the uncommitted working tree on branch `feat/11-slice1-selection-core` (base `28edfca`). New files: `internal/core/selection/{filter,selection,selection_test}.go`. Changed files: `internal/core/text/safetext.go` (+`IsNeutralized`) and `internal/core/text/safetext_test.go`.
> **Checked against:** [UC-03 plan](../architecture/plans/uc-03-implementation-plan.md) §2, §5.1, §8.1, §8.2 and the §10 slice-1 row; [spec](../specs/uc-03-select-repositories.md) §3, §4.2–§4.5, §4.9, §8, S-2, S-3, S-5, S-6, S-8, S-12, AC-01..AC-09 and AC-11 (unit parts); [ADR-0002](../architecture/adr/) items 1–3; [D-052](../decisions.md).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. All mutations and probes ran on a copy of `go.mod`, `go.sum` and `internal/` in the session scratchpad. The working tree was not modified by QA: after the last mutation `diff -rq internal <working tree>/internal` shows no difference, and `git status --short` is the same as at the start. No network call, no GitHub call.

## Verdict

**Approved (slice 1).** Every requested check passes:

- Tests, `go vet` (windows, linux, darwin), `gofmt -l .` and `go build ./cmd/repops` are clean. `go.mod` and `go.sum` are unchanged.
- `core/selection` depends only on `core/model`, `core/text` and the standard library: no terminal library (ADR-0002 item 2), no new module.
- No Cc (other than TAB/LF), Cf, Zl or Zp rune in the five changed files.
- The core cannot hand off a set without `Continue` (unexported `Set` field), never with 0 items, never with duplicates (IDs are unique by construction in `New`), always in display order, hidden-selected entries included, values raw. These properties are each pinned by a test that kills the matching mutant (§3).
- The S-5 filter rules are implemented as the plan states them: drop `text.IsNeutralized(r) || !unicode.IsPrint(r)` and invalid UTF-8; 100 code points; Backspace by code point; ASCII-only case folding on the raw name. `IsNeutralized` is proved equal to the set `Sanitize` escapes over every valid rune.
- Nothing beyond slice 1 was added (§5).

I applied 22 mutations (one first attempt did not compile and was rewritten). 21 were killed. The one survivor (M7) is a test gap with no behavior defect (QA-V45, Minor). DEV's two review notes are accepted (QA-V46, QA-V47). I have no blocking finding.

## Evidence

### 1. Build, checks, tests

```
$ go version                      -> go1.27.4 windows/amd64
$ go test -count=1 ./...
  ?   .../cmd/repops                    [no test files]
  ok  .../internal/adapters/github      2.305s
  ok  .../internal/adapters/keychain    0.664s
  ok  .../internal/cli                  0.601s
  ok  .../internal/core/auth            0.556s
  ok  .../internal/core/listing         0.559s
  ?   .../internal/core/model           [no test files]
  ok  .../internal/core/ports           0.629s
  ok  .../internal/core/selection       0.528s
  ok  .../internal/core/text            0.698s
  ok  .../internal/testfakes            0.551s
$ go vet ./...                    -> exit 0
$ GOOS=linux  go vet ./...        -> exit 0
$ GOOS=darwin go vet ./...        -> exit 0
$ gofmt -l .                      -> (no output)
$ go build ./cmd/repops           -> ok (binary removed afterwards; *.exe is git-ignored)
$ git diff --quiet HEAD -- go.mod go.sum -> unchanged
$ go list -deps ./internal/core/selection (non-std)
  github.com/LorenaMuralha23/repops/internal/core/model
  github.com/LorenaMuralha23/repops/internal/core/text
  github.com/LorenaMuralha23/repops/internal/core/selection
  (68 packages in total; every other one is standard library)
$ go test -race                   -> not run: requires cgo (same limitation as UC-01/UC-02)
```

`go test -count=1 -v` lists 21 passing tests in `core/selection` and 6 in `core/text`, including the new `TestIsNeutralizedMatchesSanitize` (0.15 s, iterates U+0000..U+10FFFF except surrogates).

### 2. Control-character scan

A scratchpad Go program reported every rune in Unicode category Cc (except TAB and LF), Cf, Zl or Zp, and checked UTF-8 validity, for `safetext.go`, `safetext_test.go`, `filter.go`, `selection.go`, `selection_test.go`. Result: `findings: 0`. Every hostile character in the tests is written as a Go escape.

### 3. Mutations (scratchpad copy; each mutant run with `go test -count=1` on its package)

| # | Mutation | Result |
|---|---|---|
| M1 | `Continue` returns `true` with 0 selected | Killed (`TestEmptyListing`; also `TestContinueWithNothingSelected`) |
| M2 | `Continue` iterates only visible entries (hidden-selected dropped) | Killed (`TestNoMatch`) |
| M3 | `unicode.IsPrint` check removed (rewritten after a first attempt failed to compile) | Killed (`TestFilterInputRules`: U+E000, U+00A0, U+3000, U+FFFF, U+0378) |
| M4 | `strings.ToLower` (Unicode folding) instead of ASCII-only | Killed (`TestMatchingRules`) |
| M5 | Cap off by one (`n <= MaxFilterLen`) | Killed (`TestFilterLengthAndBackspace`) |
| M6 | Filter edit keeps the cursor instead of moving it to the first match | Killed (`TestFilterMatchesNameCaseInsensitively`) |
| M7 | `Toggle` resolves the ID through the first entry with the same **name** | **Survived** (QA-V45) |
| M8 | `Set.Items` returns the internal slice | Killed (`TestSetIsASnapshot`) |
| M9 | Duplicate-ID check removed from `New` | Killed (`TestNewRefusesDuplicateIDs`) |
| M10 | `IsNeutralized` without Cf/Zl/Zp | Killed (`TestIsNeutralizedMatchesSanitize`: U+00AD) |
| M11 | `Counts.Hidden` always 0 | Killed (`TestFilterMatchesNameCaseInsensitively`) |
| M12 | Backspace removes one byte, not one code point | Killed (`TestFilterLengthAndBackspace`: `"caf\xc3"`) |
| M13 | Cursor wraps to the first entry past the end | Killed (`TestMovesStopAtEndsAndKeepSelection`) |
| M14 | `Continue` clears the filter (mutates state) | Killed (`TestContinueWithNothingSelected`) |
| M15 | `Toggle` also selects the next entry (two entries per action) | Killed (`TestToggleSequence`) |
| M16 | A filter edit unselects an entry | Killed (`TestMovesStopAtEndsAndKeepSelection`) |
| M17 | `New` keeps the caller's slice | Killed (`TestNewCopiesEntries`) |
| M18 | `Continue` builds the set in reverse order | Killed (`TestContinueBuildsSetInDisplayOrder`) |
| M19 | Invalid UTF-8 bytes kept (as U+FFFD) | Killed (`TestFilterInputRules/invalid_UTF-8_dropped`) |
| M20 | An unchanged filter text still resets the cursor | Killed (`TestMovesStopAtEndsAndKeepSelection`; DEV note 2) |
| M21 | Filter also matches the description | Killed (`TestFilterMatchesNameCaseInsensitively`) |

M7 probe (temporary test, deleted): with two entries named `same` (IDs 11, 22), `End` then `Toggle` must select only index 1 and `Continue` must hand off ID 22. The probe passes on the working-tree code and fails under M7, so the gap is only in the test (QA-V45).

The "toggle by name" mutant that keys the selected map by name instead of ID is a different mutant: `TestToggleIsByIdentifier` already catches it through `IsSelected(1)` and the counter.

### 4. Hand-off properties and S-5 rules (review + tests)

| Property | How the code holds it | Pinned by |
|---|---|---|
| No set without continue | `Set.items` unexported; only `Continue` builds a non-empty `Set`; zero `Set` has `Len() == 0` | review; `TestSetIsASnapshot` (zero value) |
| ≥1 item | `Continue` returns `false` when `len(selected) == 0` | M1 |
| No duplicates | `New` refuses duplicate IDs; `Continue` walks `entries` once | M9; review |
| Display order, not toggle order | `Continue` walks `entries` (listing order) | M18; AC-09 test toggles `gamma` then `Alpha` |
| Hidden-selected included, toggled-off excluded | walks all entries; map stores only `true` | M2; `TestContinueBuildsSetInDisplayOrder` |
| Raw values | items are the listed `RepoSnapshot` values (fixture has ESC and U+202E in descriptions; compared with `slices.Equal`) | `TestContinueBuildsSetInDisplayOrder` |
| Snapshot | `New` and `Items` copy | M8, M17; `RepoSnapshot` has no reference fields (`time.Time` is a value) |
| One entry per action, filter never touches the selection (BR-02, FR-11) | only `Toggle` writes the map, one key | M15, M16; randomized `TestOnlyToggleChangesSelectionByOne` (200 runs × 60 ops) |
| S-5 drop set | `!IsNeutralized(r) && IsPrint(r)`, invalid bytes skipped | M3, M10, M19 |
| S-5 100 code points, Backspace by code point | counter of runes; `DecodeLastRuneInString` | M5, M12 |
| S-5 ASCII-only case folding on the raw name | byte map `A`–`Z` only | M4; `KELVIN`/U+212A and `é`/`É` cases |
| Name only | `matches(e.Name, …)` | M21; AC-04 `docs` fixture with `calc` in its description |

Extra probes (temporary test, deleted): a valid U+FFFD is accepted, a lone combining mark U+0301 is accepted, a tag character U+E0041 and U+00AD are dropped, and a ZWJ inside an emoji sequence is dropped (`"👨👩"` remains). All are consistent with S-5 and plan §5.1 (see QA-V48).

### 5. Scope

`git status --short` shows only `internal/core/text/safetext{,_test}.go` modified and `internal/core/selection/` new (three files). No change under `internal/cli`, `cmd/`, `go.mod`, `go.sum`, docs or README. No Bubble Tea, `x/ansi` or rendering code. The exported API is plan §5.1 plus the read accessors and identifiers of DEV note 1 (QA-V47).

### 6. AC coverage (unit parts only)

| AC | Unit part covered by |
|---|---|
| AC-01 | `TestNewInitialState` (order, 0 selected, cursor on `Alpha`, empty filter) |
| AC-02 | `TestToggleSequence` (1, 2, 1; only `beta`), `TestMovesStopAtEndsAndKeepSelection`, `TestOnlyToggleChangesSelectionByOne`. The key clauses (Ctrl+A, Tab, F1, …) are slice 2 (V) |
| AC-03 | `TestToggleIsByIdentifier` (first entry only; see QA-V45) |
| AC-04 | `TestFilterMatchesNameCaseInsensitively`, `TestMatchingRules` |
| AC-05 | `TestNoMatch` |
| AC-06 | `TestClearingFilterKeepsSelection` (Backspace, clear-all, Esc-as-clear) |
| AC-07 | `TestFilterInputRules`, `TestPastedControlsFilterAsTyped`, `TestFilterLengthAndBackspace`, `TestFilterPunctuation`. The paste-never-toggles/continues clauses are slice 2 (V) |
| AC-08 | `TestCountsHidden` (3 selected, 200 total, 2 hidden, 8 matches) |
| AC-09 | `TestContinueBuildsSetInDisplayOrder`, `TestSetIsASnapshot`. Fake caller is slice 4 (F) |
| AC-11 | `TestContinueWithNothingSelected` (with and without filter; no state change) |

## Findings

| ID | Severity | Finding | Suggested action |
|---|---|---|---|
| QA-V45 | Minor (test gap) | Mutant M7 survives: `TestToggleIsByIdentifier` toggles only the **first** of two same-name entries, so a name-based lookup that returns the first match passes. The code is correct (QA probe on the second entry passes). | Add the second-entry case (cursor on index 1, toggle, set holds only ID 22) to `TestToggleIsByIdentifier`. Can be done in this slice or in slice 2; not blocking. |
| QA-V46 | Info (DEV note 2, accepted) | An input that leaves the filter text unchanged (all runes dropped, cap reached, Backspace or clear on an empty filter) keeps the cursor. S-3 says the cursor moves to the first match "after each filter edit"; an input that changes no character is not an edit, and spec §4.4 says extra input "is ignored". This reading also protects AC-02: if slice 2 routes the text of an unbound key into `TypeFilter`, the cursor must stay put. A filter change that leaves the visible set the same still resets the cursor, as S-3 requires. Pinned by M20. | None. Slice 2 V tests should keep the AC-02 "cursor unchanged" assertions for unbound keys. |
| QA-V47 | Info (DEV note 1, accepted) | Extra exported API: `Cursor`, `Entry`, `IsSelected`, `Filter`, `ErrDuplicateID`, `MaxFilterLen`. They are read-only and none can build or change a `Set`. `Entry(i)` and `IsSelected(i)` panic on an index outside the listing; the documented contract is "an index from `Visible`". `Entry` returns raw text and says so. | Slice 2: the renderer must pass only indexes from `Visible()` and sanitize `Entry` fields (`viewText`, QA-P3-20). Slice 4: decide on `ok` from `Continue`, never on `Set.Len()`, and map `ErrDuplicateID` to an internal-error ending (unreachable after UC-02 S-12). |
| QA-V48 | Info | A validly encoded U+FFFD and a lone combining mark are accepted into the filter; both are printable and not neutralized, which matches S-5 and plan §5.1 ("RuneError from invalid input"). They match no GitHub name. Their display width on the filter line is a slice-2 concern. | Slice 2: include a filter that starts with U+0301 and one with U+FFFD in the AC-10 width checks of the filter line. |

## Limitations

- `go test -race` was not run (cgo is not available), as in earlier slices. The core is documented as not safe for concurrent use; the Bubble Tea model will own it from one goroutine (slice 2).
- Validated on Windows only; `GOOS=linux`/`darwin` `go vet` is a compile check, not a behavior test.
- This slice covers unit parts only. AC-01..AC-09 and AC-11 remain open until their V, C and F parts pass in slices 2 and 4.
- `go build ./cmd/repops` wrote `repops.exe` in the repository root (git-ignored), and I removed it afterwards. If an earlier binary with that name existed, it was overwritten and then removed.
