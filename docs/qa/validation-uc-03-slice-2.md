# QA Validation: UC-03 Slice 2 (View Model, Rendering and Minimal Runner)

> **Status:** QA validation, 2026-12-07. Issue [#11](https://github.com/LorenaMuralha23/repops/issues/11).
> **Under test:** the uncommitted working tree on branch `feat/11-slice2-view-model` (base `02aec03`). New files: `internal/cli/{viewtext,width,selectmodel,selectrender,selectrun}.go` and `internal/cli/{viewharness,selectview,selectescape,width}_test.go`. Changed files: `go.mod`, `go.sum`, `internal/core/selection/selection_test.go` (QA-V45).
> **Checked against:** [UC-03 plan](../architecture/plans/uc-03-implementation-plan.md) (D-052) §3, §5.2–§5.4, §6.2 (minimal runner parts), §8.1, §8.2 and the §10 slice-2 row; [spec](../specs/uc-03-select-repositories.md) AC-01, 02, 04–08, 10, 11, 19 (V/W parts), S-3, S-5..S-8, S-12; [ADR-0007](../architecture/adr/0007-interactive-selection-ui.md) as amended by D-052; [plan review](plan-review-uc-03.md) (D-1 and D-14 conditions); [slice-1 validation](validation-uc-03-slice-1.md) (QA-V45..QA-V48).
> **Environment:** Windows 11, go1.27.4 windows/amd64, `GOTOOLCHAIN=local`. Mutations ran on a copy of `go.mod`, `go.sum`, `cmd/` and `internal/` in the session scratchpad; after the last mutation `diff -rq` against the working tree showed no difference, and the copy was deleted. `git status --short` is the same as at the start. No GitHub call, no live call. The only side effect outside the repository was the real-keychain test's temporary `repops-test-*` credential, removed by the test (`cmdkey /list` shows 0 `repops-test` entries afterwards).

## Verdict

**Approved (slice 2).** Every requested check passes:

- `go.mod`/`go.sum` contain exactly the plan §3.1–§3.2 modules at the approved versions plus Bubble Tea's test graph (D-1 condition 1); `go mod verify` and `go mod tidy -diff` are clean.
- Tests (also `-count=5` for `internal/cli`), `go vet` (windows, linux, darwin), `gofmt -l .` and `go build ./cmd/repops` are clean. The real-keychain test passes on `golang.org/x/sys` v0.47.0 (D-1 condition 2).
- No Cc (other than TAB/LF), Cf, Zl or Zp rune in the twelve changed files.
- The ending latch (QA-P3-01), sanitization at the model boundary (`viewText`), ASCII-only copy, width-1 clipping, "no mouse mode", "paste never toggles, continues or cancels", the escape allowlist and the watchdog all hold, and each is pinned by a test that kills the matching mutant (§3).
- The three DEV deviations are accepted (QA-V52).
- Nothing beyond slice 2 was added (§5).

I applied 36 mutations to the slice-2 code (M1–M34; M10 and M32 in two variants each; one first attempt did not compile, one was not applied by my first expression and one was ineffective because of a quoting mistake of mine, and all three were rerun) and re-ran slice-1 mutant M7 against the QA-V45 test (S1, killed). 31 slice-2 mutants were killed. Five survived: two are a test gap in the width rule (QA-V49, Minor), one is a test gap in the name-column cap (QA-V50, Info), and two are the slice-3 options `WithoutCatchPanics`/`WithoutSignalHandler`, which slice 2 cannot falsify by design (QA-V51, Info). I have no blocking finding. `govulncheck` was **not** re-run by QA (limitation, §1.4).

## Evidence

### 1. Dependencies, build, checks, tests

#### 1.1 `go.mod` / `go.sum` against plan §3 (D-1 condition 1)

`git diff go.mod`: direct block = `charm.land/bubbletea/v2 v2.2.0`, `github.com/charmbracelet/x/ansi v0.12.0`, `github.com/zalando/go-keyring v0.2.8` (unchanged). Indirect block adds exactly the twelve §3.2 modules at the §3.2 versions (`colorprofile v0.4.3`, `ultraviolet v0.0.0-20261008173134-6b8d4baf91b4`, `x/windows v0.2.2`, `x/termios v0.1.1`, `displaywidth v0.11.0`, `uax29/v2 v2.7.0`, `go-runewidth v0.0.30`, `uniseg v0.4.7`, `go-colorful v1.4.1`, `cancelreader v0.2.2`, `terminfo v1.0.0`, `x/sync v0.22.0`) plus `x/term v0.2.2` and `golang.org/x/sys v0.47.0` (from v0.27.0) as `// indirect`, as plan §10 ("`go.mod` across slices") says for slice 2. 3 direct + 16 indirect = the plan's 5 + 14 with the two slice-3 lines still indirect.

`go.sum`: 18 lines → 54 lines. The two `x/sys v0.27.0` lines were removed; 38 lines were added = 19 modules × 2 (`h1:` and `/go.mod`): the 4 §3.1 modules, the 12 §3.2 modules and exactly the three test-graph modules the D-1 condition names (`charmbracelet/x/exp/golden v0.0.0-20241212170349-ad4b7ae0f25f`, `aymanbagabas/go-udiff v0.2.0`, `golang.org/x/exp v0.0.0-20220909182711-5c715a9e8561`). No other module. The versions match Bubble Tea v2.2.0's own `go.mod` in the module cache.

```
$ go mod verify                   -> all modules verified
$ go mod tidy -diff               -> (no output), exit 0
$ GOOS={windows,linux,darwin} go list -deps -f '{{.Module.Path}} {{.Module.Version}}' ./... | sort -u
  windows: bubbletea/v2, colorprofile, ultraviolet, x/ansi, x/term, x/windows, displaywidth, uax29/v2,
           wincred, go-colorful, go-runewidth, cancelreader, uniseg, terminfo, go-keyring, x/sync, x/sys
  linux:   same minus wincred, plus x/termios and godbus/dbus/v5
  darwin:  same minus wincred, plus x/termios
  (all at the §3 versions; no test-graph module is linked)
```

`go list -m all` also lists `github.com/bits-and-blooms/bitset v1.24.6` (required by `x/ansi`'s `go.mod`) and `github.com/clipperhouse/stringish v0.1.1` (required by `colorprofile`'s `go.mod`). They are only in the pruned module graph: `go mod why -m` reports "main module does not need module" for both, they have no `go.sum` line, and they are not linked. They are not part of the diff, so condition 1 holds (QA-V53, Info).

#### 1.2 Static checks and tests

```
$ go version                      -> go1.27.4 windows/amd64
$ go test -count=1 ./...
  ?   .../cmd/repops                    [no test files]
  ok  .../internal/adapters/github      2.470s
  ok  .../internal/adapters/keychain    0.955s
  ok  .../internal/cli                  3.290s
  ok  .../internal/core/auth            0.779s
  ok  .../internal/core/listing         0.735s
  ?   .../internal/core/model           [no test files]
  ok  .../internal/core/ports           0.850s
  ok  .../internal/core/selection       0.706s
  ok  .../internal/core/text            0.892s
  ok  .../internal/testfakes            0.739s
$ go test -count=5 ./internal/cli -> ok 11.575s (timing-based harness: no flake in 5 runs)
$ go vet ./...                    -> exit 0
$ GOOS=linux  go vet ./...        -> exit 0
$ GOOS=darwin go vet ./...        -> exit 0
$ gofmt -l .                      -> (no output)
$ go build -o <scratchpad>/repops.exe ./cmd/repops -> ok; binary deleted
$ go test -race                   -> not run: requires cgo (same limitation as earlier slices)
```

`go test -v` lists 29 passing slice-2 tests (`TestView*`, `TestModelEndingIsLatched`, `TestClassifyView`, `TestClip`, `TestClipLeft`, `TestDisplayWidthOracle`, `TestCheckStreamRejects`).

#### 1.3 Real keychain with `x/sys` v0.47.0 (D-1 condition 2)

```
$ go test -count=1 -tags keychain -v ./internal/adapters/keychain
  --- PASS: TestRealKeychainContract (0.04s)            (4 subtests)
  --- PASS: TestRealKeychainDeleteAllRemovesEveryAccount (0.02s)
  --- PASS: TestRealKeychainUnreadableValue (0.01s)
  --- PASS: TestRealKeychainWindowsTargetAndManualRemoval (0.05s)
  ... (unit tests of the package also PASS)
  ok  .../internal/adapters/keychain 0.790s
$ cmdkey /list | grep -ci repops-test -> 0
```

The four real-keychain tests ran (not skipped), on Windows Credential Manager, with the temporary `repops-test-<nanoseconds>` service.

#### 1.4 `govulncheck` (D-14) — not re-run by QA

No `govulncheck` binary was available on this machine (`%USERPROFILE%\go\bin` does not exist; none found under the user profile), and installing one needs network access I did not use. I relied on DEV's report: `govulncheck` v1.10.0, installed outside the repository, run on this branch, no vulnerabilities. I could not check it. D-14 condition (3) asks for the summary (tool version, counts, vulnerability IDs) to be recorded in the slice-2 evidence on #11; that has to be done before merge.

### 2. Control-character scan

A scratchpad Go program reported every rune in category Cc (except TAB and LF), Cf, Zl or Zp, and checked UTF-8 validity, for `go.mod`, `go.sum`, `selection_test.go` and the nine new `internal/cli` files. Result: `findings: 0`. The only non-ASCII runes in the production files are `§` in comments. Every hostile character in the tests is written as a Go escape.

### 3. Mutations (scratchpad copy; each mutant run with `go test -count=1 ./internal/cli`)

| # | Mutation | Result |
|---|---|---|
| M1 | Latch removed (no early `return m, tea.Quit` once the ending is set) | Killed (`TestViewContinueIsLatched` both Enter keys, `TestModelEndingIsLatched`) |
| M2 | Paste content processed as key presses (space toggles, CR continues, ESC cancels) | Killed (`TestViewPasteMessage` 3/3 subtests) |
| M3 | `View.MouseMode = MouseModeCellMotion` | Killed (`TestViewHostileText`: sequence outside the allowlist) |
| M4 | Lock-state mask removed (`mod := k.Mod`) | Killed (`TestViewIgnoresLockStates`) |
| M5 | Shift+Space no longer toggles (types a space) | Killed (`TestViewTypedInput`) |
| M6 | Enter continues with any modifier | Killed (`TestViewUnboundKeysDoNothing` shift+enter, alt+enter) |
| M7 | `safe()` does not sanitize | Killed (`TestViewHostileText`, `TestViewTextIsSanitized`) |
| M8 | No right margin (`lineWidth := m.width`) | Killed (`TestViewHostileText`, `TestViewCounterAlwaysVisible`) |
| M9 | `clip` lets a cluster cross the limit (wide character split) | Killed (`TestViewLinesFit`, `TestClip`) |
| M10a | `displayWidth` = wcwidth only | **Survived** (QA-V49) |
| M10b | `displayWidth` = grapheme width only | **Survived** (QA-V49) |
| M11 | Too-small layout ignores the height | Killed (`TestViewTooSmall`) |
| M12 | Esc cancels even with an active filter | Killed (`TestViewClearingFilterKeepsSelection/esc`) |
| M13 | I/O-error row removed from `classifyView` | Killed (`TestViewKillIsAnErrorWithoutSet`, `TestClassifyView`) |
| M14 | `classifyView` ignores the run context | Killed (`TestClassifyView` "run context cancelled", "signal after continue") |
| M15 | Compact counter never used | Killed (`TestViewCounterAlwaysVisible/40x8`, `TestViewTooSmall`) |
| M16 | AltGr (Ctrl+Alt with text) not typed | Killed (`TestViewTypedInput`) |
| M17 | Text typed with any modifier | Killed (`TestViewUnboundKeysDoNothing` Alt+Shift+X) |
| M18 | Empty-selection message not cleared when the count changes | Killed (`TestViewEmptySelectionMessage` both subtests) |
| M19 | PgDn moves by 1 | Killed (`TestViewPageKeys`) |
| M20 | Name column not capped at 40 | **Survived** (QA-V50) |
| M21 | No scrolling (cursor entry leaves the screen) | Killed (`TestViewCounterAlwaysVisible` all sizes) |
| M22 | Resize moves the cursor to the first entry | Killed (`TestViewResizeAndEmptyMessage`, `TestViewTooSmall`) |
| M23 | `DisableBracketedPasteMode = true` (first attempt used a wrong field name and did not compile; rewritten) | Killed (`TestViewHostileText`: no `ESC[?2004h`) |
| M24 | Ctrl+U unbound | Killed (`TestViewClearingFilterKeepsSelection`, `TestViewHostileText`) |
| M25 | Keypad Enter unbound | Killed (`TestViewContinueIsLatched/keypad_enter`) |
| M26 | Selected rows drawn with `[ ]` | Killed (`TestViewLinesFit`) |
| M27 | Too-small layout without the counter | Killed (`TestViewTooSmall`) |
| M28 | `tea.WithoutCatchPanics()` removed | **Survived** (expected in slice 2, QA-V51) |
| M29 | `tea.WithoutSignalHandler()` removed | **Survived** (expected in slice 2, QA-V51) |
| M30 | Ctrl+C unbound (the view never ends in most tests) | Killed: every affected test **fails** after 5 s with "the view did not end within 5s (watchdog killed it)"; the suite completes |
| M31 | Allowlist without the `ESC[?u` entry (DEV deviation 1) | Killed (`TestViewHostileText` both widths): the entry is needed |
| M32 | Key-help separator ` \| ` replaced by U+2502 (escape form and raw form) | Killed (`TestViewFilter`, `TestViewNoMatch` exact-text assertions). My first attempt was ineffective (my `perl` expression turned `│` into `2502`) and was rerun |
| M33 | Cursor mark never drawn | Killed (`TestViewFirstDisplay`, `TestViewHostileText`, `TestViewCounterAlwaysVisible`) |
| M34 | U+00B7 (an ambiguous-width character) added to the key-help string | Killed (`TestViewCopyIsASCII` only) |
| S1 | Slice-1 mutant M7 (toggle resolves the ID by name) re-run on the QA-V45 test | Killed (`TestToggleIsByIdentifier`) — QA-V45 closed |

M10 probe (temporary test, deleted): for clusters that survive the sanitizer, the two width methods of `x/ansi` differ in both directions: `☺` + U+FE0F gives grapheme 2 / wcwidth 1; `1` + U+FE0F + U+20E3 gives 2 / 1; `👍` + U+1F3FD gives 2 / 4; Hangul `가` from jamo (U+1100 U+1161) gives 2 / 3. `displayWidth` returns the larger value in each case (2, 2, 4, 3), so the code follows plan §5.4. No test uses such a cluster with a fixed expected value, and the AC-10 line checks measure with `displayWidth` itself, so either single-method version passes.

### 4. Review of the requested properties

| Property | How the code holds it | Pinned by |
|---|---|---|
| Ending latch (QA-P3-01) | `Update` returns `tea.Quit` without looking at the message once `ending != endingPending`; `Continue()` is called only from `enter()` while pending, so the set is the one built at Enter | M1; `TestModelEndingIsLatched` (deterministic, on the model: keys, paste and resize after continue and after cancel) and `TestViewContinueIsLatched` (Enter, Esc, Space, Up, Space back to back → set `[301 203]`) |
| Ending decided by RepOps, never by reading the selection | `classifyView` reads the latched `m.ending` and `m.set`, the `Run` error and the run context | M13, M14; `TestClassifyView` (8 rows) |
| Sanitization at the model boundary (QA-P3-20) | Layout input is `viewText`; outside `viewtext.go` no production code builds `viewText{...}` (grep); GitHub fields reach it only through `safe()` = `text.Sanitize`; `viewConst` blocks implicit conversion from a string variable | M7; `TestViewHostileText`, `TestViewTextIsSanitized` |
| AC-19 byte stream | Hostile fixture (OSC title and hyperlink, CSI color and clear, CR, LF, TAB, BEL, DEL, U+0085, U+009B, U+202E, U+200B, U+2028, U+2029, invalid UTF-8, hostile `Visibility`); the whole recorded stream is parsed; any `ESC` sequence outside the table, any OSC, any raw C0/C1/DEL, Cf, Zl, Zp or invalid byte fails | M3, M7, M23, M31; `TestCheckStreamRejects` proves the checker rejects each class |
| ASCII-only copy (QA-P3-03) | `TestViewCopyIsASCII` parses every string literal of the five production view files (≥ 20 found), allows only the truncation mark and `"\n"` | M34. The UC-02 helpers in `list.go` (`public`, `private`, `yes`, `no`, `never pushed`, `pushed `, `no description`) are outside the parsed files but ASCII by review |
| Clipping and width (P-5, D-7) | Every line goes through `clip`/`clipLeft` at `width - 1`; whole clusters; mark width from `displayWidth`; ≤ `height` lines; too-small path slices to the height | M8, M9, M11, M15, M27; `TestViewLinesFit` (40/80/81 × 8/24, straddling wide character dropped whole), `TestViewTooSmall` (30×6, 1×1, 0×0, 39×8, 40×7, 40×8), `TestViewFilterLineFits` (QA-V48: filter starting with U+0301, with U+FFFD, wide, long). Width rule itself: QA-V49 |
| No mouse mode | `View()` sets only `AltScreen`; `MouseMode`, `ReportFocus`, `WindowTitle`, `OnMouse` never assigned (grep) | M3; the test also rejects `?1000/?1002/?1003/?1006/?1004` |
| Paste never toggles, continues or cancels (S-5) | `tea.PasteMsg` → `TypeFilter` only | M2; `TestViewPasteMessage` (messages) and `TestViewPasteBytes` (raw `ESC[200~ … ESC[201~` through the pipe), both with the AC-07 inputs |
| Escape allowlist (QA-P3-17) | One table in `selectescape_test.go`; observed stream at 40 and 80 columns: DECRQM 2026/2027, modifyOtherKeys set/reset, 1049, 25, 2004, Kitty push `>1u` / pop `<1u`, `?u` query, CUP/CHA/VPA/CUB/CUF/CUD, ED, EL, ECH | M31 (each entry needed is used; the DA1 entry was not observed in this run) |
| Watchdog (QA-P3-24) | The watchdog goroutine sets `timedOut` and calls `Kill`; it never touches the context; `wait()` on the test goroutine fails the test when `timedOut` is set, whatever the ending; `Kill` with a live context is classified `endingError` with no set | M30 (hangs fail in 5 s, suite completes); `TestViewKillIsAnErrorWithoutSet` |
| Production input unwrapped (QA-P3-23) | `runView` passes `in` straight to `tea.WithInput` | review only; the `os.Stdin` identity test is slice 3 by plan |
| Test hooks inert (QA-P3-15) | `viewTestConfig` unexported; zero value = production; set only in `_test.go`; no `os.Getenv`/`LookupEnv` in the new files (grep) | review (AC-24 clause, slice 4) |

### 5. Scope

`git status --short`: only `go.mod`, `go.sum`, `internal/core/selection/selection_test.go` modified, and the nine planned `internal/cli` files new. Production code does not call `runView` or the model yet (grep). No `terminal*.go`, `signals.go`, `select.go`, `commands.go`, `cmd/repops`, README or docs change; no crash flag, first-frame flag, input discard, environment scrubbing or EOF wrapper (all slice 3). No Lip Gloss, `huh` or `teatest` (ADR-0007 as amended). The `selection_test.go` change is exactly the QA-V45 case (§3, S1).

### 6. AC coverage (V/W parts of slice 2)

| AC | Covered by |
|---|---|
| AC-01 | `TestViewFirstDisplay` (order, cursor on Alpha, counter `0 selected of 3`, filter placeholder, key help, UC-02 field formatting) |
| AC-02 | `TestViewToggleAndMoves` (1, 2, 1; Ctrl+A; ends without wrap; moves keep the count), `TestViewUnboundKeysDoNothing` (Tab, F1, Insert, Delete, Alt+a, Ctrl+B, Ctrl+A, Enter/Esc with modifiers, Shift+Down, Alt+Shift+X), `TestViewIgnoresLockStates` |
| AC-04 | `TestViewFilter` (`calc`/`CALC`, order kept, description not matched, counter with hidden and matches) |
| AC-05 | `TestViewNoMatch` |
| AC-06 | `TestViewClearingFilterKeepsSelection` (Backspace, Ctrl+U, Esc) |
| AC-07 | `TestViewPasteMessage`, `TestViewPasteBytes`, `TestViewTypedInput` (AltGr, Alt+a, Shift+Space, `é`, 100 code points) |
| AC-08 | `TestViewCounterAlwaysVisible` (80×24, 40×8, 200×60; End; 199 × Down; toggle entry 200; no match; hidden), `TestViewResizeAndEmptyMessage` |
| AC-10 | `TestDisplayWidthOracle` (spec values), `TestClip`, `TestClipLeft`, `TestViewLinesFit`, `TestViewLongNameAt140`, `TestViewTooSmall`, `TestViewFilterLineFits` (see QA-V49) |
| AC-11 | `TestViewEmptySelectionMessage` (with and without filter; keypad Enter; message goes on toggle), `TestViewContinueIsLatched` (latch race (b)) |
| AC-19 | `TestViewHostileText` (40 and 80 columns, clip inside `\u202e` at 40 columns leaves `\u2` + mark, ≤ 39 columns), `TestCheckStreamRejects`. Printed set: slice 4 |

## Findings

| ID | Severity | Finding | Suggested action |
|---|---|---|---|
| QA-V49 | Minor (test gap) | The plan §5.4 / D-7 width rule ("per cluster, the larger of grapheme width and wcwidth") is not pinned: mutants M10a (wcwidth only) and M10b (grapheme only) both survive. The spec oracle values (`abc`, `日本語`, `😀`, `e`+U+0301, `\u202e`) are equal under both methods, and the AC-10 line checks measure with `displayWidth` itself. The code is correct (probe, §3). A regression to one method would let a line exceed the terminal width under the renderer's other method (wcwidth by default, grapheme with mode 2027) without any test failing. | Add to `width_test.go` (a) a test that every rendered line in the AC-10 fixture satisfies `displayWidth(line) >= ansi.StringWidth(line)` and `>= ansi.StringWidthWc(line)` (the two methods the renderer uses), with a fixture that contains clusters where they differ in each direction (`☺`+U+FE0F, `👍`+U+1F3FD); or (b) fixed values for those two clusters (2 and 4). Not blocking; can be done in this slice or in slice 3. |
| QA-V50 | Info (test gap) | The name-column cap of 40 (plan §5.3) is not pinned: mutant M20 survives. Behavior impact is cosmetic (fields after a long name move right; the line is still clipped). | Optional: with the 100-character name and a short name on screen at 140 columns, assert the short row's `private`/`public` column starts at column 6 + 40 + 2. |
| QA-V51 | Info | `WithoutCatchPanics` (M28) and `WithoutSignalHandler` (M29) cannot be falsified in slice 2: no panic or signal path exists yet. This matches plan §10. | Slice 3 (AC-14 in-process signal paths, AC-20) and slice 5 (AC-21) must kill these two mutants; QA will re-run them then. AC-24 review keeps both. |
| QA-V52 | Info (DEV deviations, accepted) | (1) Allowlist entry `ESC[?u`: Bubble Tea's renderer sends `RequestKittyKeyboard` on the first frame (`cursed_renderer.go` L487–491, read in the module cache). It is a read-only query, not in the plan §8.1 list. M31 shows the entry is needed. The related `ESC[=flags;1u` (Kitty flags set in place) is not allowlisted; the renderer emits it only when `KeyboardEnhancements` change on the same screen, which this view never does, and a strict failure is the safe direction. (2) `classifyView` includes the §6.2 I/O-error row (with the run-context condition) already in slice 2: it is a row of the approved table, it makes a watchdog `Kill` an error and never a cancel or continue, and M13/M14 pin it. (3) Caps/Num/Scroll Lock masked before key matching: ultraviolet's Windows decoder maps `CAPSLOCK_ON`, `NUMLOCK_ON`, `SCROLLLOCK_ON` to `ModCapsLock`/`ModNumLock`/`ModScrollLock` (`decoder.go` L2096–2104); without the mask Num Lock on (the usual default) would make every bound key unbound in a real console. M4 pins it. | (1) DEV may add the query to the plan §8.1 list at the next plan edit. (3) Suggest that the AC-25 manual procedure (§9.1) run at least one terminal with Caps Lock and Num Lock on; owner decision. |
| QA-V53 | Info | `go list -m all` shows `bits-and-blooms/bitset v1.24.6` and `clipperhouse/stringish v0.1.1` from dependencies' `go.mod` files. They are not needed (`go mod why -m`), have no `go.sum` line and are not linked, so they are outside D-1 condition 1. | None. Recheck if a later slice adds `go.sum` lines for them. |

## Limitations

- `govulncheck` was not re-run by QA (no binary available, no network used). The D-14 result rests on DEV's report (v1.10.0, no vulnerabilities) and must be recorded on #11 as D-14 condition (3) requires before merge.
- `go test -race` was not run (cgo not available). The harness's shared state (`recorder`, `timedOut`, `done`) is synchronized by review.
- Validated on Windows only; `GOOS=linux`/`darwin` `go vet` is a compile check, not a behavior test.
- The view was exercised through pipes with a fixed window size, never in a real terminal (raw mode, real paste marking, real lock states): that is AC-25 (manual, owner).
- Slice 2 covers V/W parts only. AC-01, 02, 04–08, 10, 11 and 19 remain open until their C/F parts (slice 4) pass; the slice-3 rows of the plan §6.2 table (crash flag, first-frame flag, EOF wrapper, `os.Stdin` identity) are not present yet.
