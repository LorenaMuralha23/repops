# UC-03 Implementation Plan: Select Repositories Interactively with Name Filter

- **Status: Approved (D-052), 2026-12-07.** Decisions D-1..D-14 (§11) approved as recommended, with QA's conditions; A-7 approved as a spec §10 limitation. Implemented in slices 1–5 (PRs #34–#37 and the slice-5 PR); AC-25 (manual) and AC-27 (live) run by the owner on 2026-12-08 (evidence on #11); AC-26 and the Unix parts need CI.
- **Revision 2 (2026-12-07):** QA findings QA-P3-01..QA-P3-13 addressed and Notes QA-P3-14..QA-P3-21 applied or recorded ([plan review](../../qa/plan-review-uc-03.md)). Main changes: the ending is latched in `Update` and a runner-level crash flag decides crashes (§5.2, §6.2); RepOps' own copy is ASCII only (§5.3); first-frame tracking for the exit `1`/`4` boundary (§6.2); input EOF becomes an I/O error (§6.2); filter drops non-printable runes (§5.1); corrected environment-scrubbing and D-5 rationale (§6.3, §6.2); slice 2/3 order fixed (§10); AC-25/AC-27 procedure fixes (§9); test-strategy amendment (D-3); D-1/D-12 conditions; new D-14 (one local `govulncheck` run).
- **Revision 3 (2026-12-07):** QA diff check of revision 2 ([plan review, "Diff check (revision 2)"](../../qa/plan-review-uc-03.md)). QA-P3-23: production passes `os.Stdin` **unwrapped** (raw mode and the library's Windows console reader depend on the input value being the terminal file); the EOF wrapper applies only to non-terminal input (tests); input EOF on a real terminal is a recorded limitation; AC-24 review check added (§6.2 step 4). QA-P3-22: `displayed` is set only if the run context is not cancelled at that `View` call (§6.2 step 3, A-13). QA-P3-24: the watchdog goroutine calls `Kill`, and the test goroutine reports the failure (§6.2). D-14 carries QA's conditions.
- **Issue:** [#11](https://github.com/LorenaMuralha23/repops/issues/11) · **Spec:** [uc-03-select-repositories.md](../../specs/uc-03-select-repositories.md) (Approved, D-051; S-1..S-12 approved; OQ-1..OQ-4 decided in D-050)
- **Constraints:** [ADR-0002](../adr/0002-architecture-style.md), [ADR-0007](../adr/0007-interactive-selection-ui.md), [ADR-0008](../adr/0008-exit-status-codes.md), [ADR-0009](../adr/0009-distribution-and-packaging.md) item 5 (supply chain), D-025, D-027, D-033, D-035, D-041, D-046, D-047, D-050, D-051; [test strategy](../test-strategy.md) "TUI" row; [PoC-1 results](../poc-plan.md#poc-1-results); UC-01/UC-02 code (delivered in #9, #10)
- **Author:** DEV · **Date:** 2026-12-07
- **Evidence base** (all on 2026-12-07, Windows 11, Go 1.27.4, `GOTOOLCHAIN=local`):
  - Versions from the official Go module proxy (`proxy.golang.org/<module>/@latest` and `/@v/list`).
  - Source review of `charm.land/bubbletea/v2` v2.2.0, `github.com/charmbracelet/ultraviolet` (the pseudo-version pinned by Bubble Tea v2.2.0), `github.com/charmbracelet/x/term` v0.2.2, `github.com/charmbracelet/x/ansi` v0.12.0, `github.com/charmbracelet/x/exp/teatest/v2` (PoC-1 pseudo-version), and the Go 1.27.4 runtime (`runtime/os_windows.go` `ctrlHandler`, `os/signal` docs). File and line references below are to those versions.
  - Microsoft Learn, "CTRL+C and CTRL+BREAK Signals" (linked in §13).
  - A **scratch module outside the repository** resolving the proposed dependency set (`go get`, `go mod tidy`, `go mod verify`, `go list -deps` for windows/linux/darwin, cross-OS `go vet`), and a **scratch copy** of the repository (`git archive HEAD`) with `golang.org/x/sys` raised to v0.47.0: `go build ./...`, `go vet ./...` and `go test -count=1 ./...` passed in every package. The repository's `go.mod`/`go.sum` were **not** changed.
  - **No GitHub call** (live or otherwise) was made for this plan. Statements marked *Hypothesis* are not verified.

## 1. Objective and Scope

**Implements** all 28 UC-03 ACs (AC-01..AC-28). AC-25 is **manual** (owner-run, harness prepared here, §9.1) and AC-27 is **live** (machine account only, read-only, owner approval before the run, §9.2). DEV and QA never claim either as done (specs README, "manual" level).

- `repops select` (P-1): help/usage → interactive-terminal check (S-9) → guard and `repo` check exactly as `repops list` → complete listing exactly as `repops list` → selection view (FR-09..FR-14, S-3..S-12) → on continue with ≥1 selected, the printed set (S-1).
- The shared selection step that UC-04/UC-05 will call, returning the selected set and the guard session (S-2, P-6), verified now with a fake caller.
- Every ending of spec §4.6 with its exit code; terminal restore (S-10); crash handling with the UI library's catcher disabled (§4.11, P-7); input discard before and after the view (S-11).

**Does not implement:** preview, confirmation, visibility change, deletion, revalidation (UC-04..UC-06); the #13/#14 confirmation-prompt input discard (handed off, D-051); any non-interactive mode (D-019); mouse input; CI (separate authorization); any GitHub write.

## 2. Packages and Files

```
internal/core/selection/selection.go   NEW  Selection state: entries (as listed), selected-by-ID set, filter,
                                            visible entries, cursor; Set (the hand-off, §4.9)
internal/core/selection/filter.go      NEW  filter input rules (S-5): accept/drop per rune, 100 code points,
                                            ASCII case-insensitive substring on the raw name
internal/core/text/safetext.go         EDIT export IsNeutralized(r rune) bool: the predicate Sanitize already uses
internal/cli/selectmodel.go            NEW  Bubble Tea model: key map (S-3), paste (S-5), resize, empty-selection
                                            message (S-8), endings; command wrapper that turns a panic into a crash
internal/cli/selectrender.go           NEW  layout (S-6, S-7, S-12): counter, filter line, status, rows, key help,
                                            "terminal too small"
internal/cli/width.go                  NEW  displayWidth and clip (P-5), on x/ansi
internal/cli/selectrun.go              NEW  runner: program options, recover + restore, runner crash flag, first-frame
                                            flag, ending classification, EOF-to-error input wrapper (non-terminal input only), UI-library
                                            environment scrubbing (P-3, P-7, S-11 call sites); minimal in slice 2,
                                            completed in slice 3 (§10)
internal/cli/viewtext.go               NEW  viewText: the only input type of clip/layout, built from text.SafeText or
                                            RepOps constants (QA-P3-20)
internal/cli/terminal.go               NEW  Terminal (injected in Deps), OSTerminal() for production (P-2)
internal/cli/terminal_windows.go       NEW  discardInput: FlushConsoleInputBuffer
internal/cli/terminal_linux.go         NEW  discardInput: ioctl TCFLSH, TCIFLUSH
internal/cli/terminal_bsd.go           NEW  discardInput: ioctl TIOCFLUSH (darwin, *bsd)
internal/cli/terminal_other.go         NEW  discardInput: no-op (other GOOS; build stays green)
internal/cli/signals.go                NEW  SignalContext(parent): os.Interrupt + SIGTERM (D-5)
internal/cli/select.go                 NEW  runSelect (standalone), selectRepositories (shared step), messages,
                                            printed set
internal/cli/commands.go               EDIT "select" command + help text
internal/cli/cli.go                    EDIT Deps.Terminal
cmd/repops/main.go                     EDIT ctx from cli.SignalContext; Deps.Terminal = cli.OSTerminal()
internal/cli/selectharness_test.go     NEW  P-4 manual harness + child-process helper (AC-14, AC-21)
internal/cli/viewharness_test.go       NEW  in-repo program harness (pipe input, recorded output) (D-3)
internal/core/selection/*_test.go, internal/cli/select*_test.go, width_test.go   NEW  tests
go.mod, go.sum                         EDIT new requirements (D-1), only after the owner approves D-1
README.md                              EDIT one line: "repops select"
docs/architecture/adr/0007-...md       EDIT amendment lines (D-2, D-3, D-6), after approval
docs/architecture/test-strategy.md     EDIT "TUI" row: "Golden output with teatest" → in-repo program harness that runs
                                            the production runner (D-3), after approval
```

Outside DEV's files, for the PO after the owner decides (QA-P3-07, QA-P3-08): a housekeeping note in UC-03 spec §2 that the model is "custom Bubble Tea" without Lip Gloss (D-2); a one-line note in UC-01 §4.3/§4.4 and UC-02 §4.6 that "interrupt" includes SIGTERM and a Windows console close, best effort (D-5).

**ADR-0002 fit.** `internal/core/selection` is already in ADR-0002 item 1 ("selection + filter view (the filter never mutates the selection)"): no amendment. It imports `core/model` and `core/text` only, never Bubble Tea or `x/ansi` (ADR-0002 item 2: no terminal library in `core`). The Bubble Tea model, rendering, width, runner and terminal code live in `internal/cli` ("selection TUI", ADR-0002 item 1). The terminal is **not a port** (ADR-0002 Consequences: "The TUI is not a port"); it is a plain `Deps` value like `GOOS` and `Location`.

**Layering.** `cli/select.go` → `requireConnection` (guard, existing) → `checkPermission(s, auth.OpList, ...)` (existing) → `listing.ListOwned` (existing) → `selection.New` → `runView` → `selection.Set`. The command calls **the same functions** as `runList` (AC-24); nothing in UC-01/UC-02 code is duplicated.

## 3. Third-Party Dependencies (D-1, D-2, D-3) — for owner decision

Adding dependencies needs explicit authorization (CLAUDE.md, ADR-0009 item 5). Versions verified on the Go module proxy on 2026-12-07; licenses read from each module's `LICENSE` in the module cache. Nothing is added before D-1 is approved; the dependency change lands in slice 2 (§10), not earlier.

### 3.1 Direct requirements proposed (D-1)

| Module | Version (pinned by `go.sum`) | License | Why it is needed | Latest on proxy |
|---|---|---|---|---|
| `charm.land/bubbletea/v2` | **v2.2.0** | MIT | ADR-0007 (D-027): the selection view's event loop, raw mode, alternate screen, bracketed paste, key and paste parsing, resize | v2.2.0 (2026-11-26) |
| `github.com/charmbracelet/x/ansi` | **v0.12.0** | MIT | P-5 display width and grapheme clusters, the same code Bubble Tea's renderer uses to measure lines. Already required by Bubble Tea; becomes direct because RepOps imports it | v0.12.0 |
| `github.com/charmbracelet/x/term` | **v0.2.2** | MIT | P-2 terminal check (`IsTerminal`), the same function Bubble Tea uses to decide raw mode. Already required by Bubble Tea | v0.2.2 |
| `golang.org/x/sys` | **v0.47.0** (today v0.27.0, indirect) | BSD-3-Clause | S-11 input discard (`windows.FlushConsoleInputBuffer`, `unix.IoctlSetInt`/`IoctlSetPointerInt`). Bubble Tea v2.2.0 requires ≥ v0.47.0, so the version rises anyway (minimal version selection); RepOps importing it makes it direct | v0.50.0 |

### 3.2 New indirect modules linked into the binary

From `go list -deps` of the scratch module for windows, linux and darwin. All are required by Bubble Tea v2.2.0 at exactly these versions.

| Module | Version | License | Role |
|---|---|---|---|
| `github.com/charmbracelet/colorprofile` | v0.4.3 | MIT | Terminal color profile detection |
| `github.com/charmbracelet/ultraviolet` | v0.0.0-20261008173134-6b8d4baf91b4 (**pseudo-version, no tagged release**) | MIT | Screen buffer, input reader, Windows console input |
| `github.com/charmbracelet/x/windows` | v0.2.2 | MIT | Windows console calls |
| `github.com/charmbracelet/x/termios` | v0.1.1 | MIT | Unix termios (linux, darwin only) |
| `github.com/clipperhouse/displaywidth` | v0.11.0 | MIT | Character width tables |
| `github.com/clipperhouse/uax29/v2` | v2.7.0 | MIT | Grapheme segmentation |
| `github.com/mattn/go-runewidth` | v0.0.30 | MIT | wcwidth-style widths |
| `github.com/rivo/uniseg` | v0.4.7 | MIT | Grapheme segmentation |
| `github.com/lucasb-eyer/go-colorful` | v1.4.1 | MIT | Color math |
| `github.com/muesli/cancelreader` | v0.2.2 | MIT | Cancelable input reader |
| `github.com/xo/terminfo` | v1.0.0 | MIT | terminfo lookup |
| `golang.org/x/sync` | v0.22.0 | BSD-3-Clause | Sync helpers |

Test-graph only (recorded in `go.sum`, never linked): Bubble Tea's own test dependencies (`charmbracelet/x/exp/golden`, `aymanbagabas/go-udiff`, `golang.org/x/exp`); exact lines are whatever `go mod tidy` writes in slice 2 and are reviewed by QA. Resulting `go.mod` in the scratch module: 5 direct (keyring + the 4 above), 14 indirect; `go mod verify`: all modules verified.

**Not proposed:**

- **Lip Gloss** (`charm.land/lipgloss/v2` v2.1.1, MIT; D-2). ADR-0007 names it for styling. No requirement needs styling: selection is shown by a text mark (S-7), the cursor by `>`, and FR-12/S-6 are text. Without Lip Gloss the view has no colors, so "no leftover colors" (S-10) holds trivially, and colorless terminals look the same. It would add one module to the binary (everything else is shared with Bubble Tea) and an OS console query path (`lipgloss/query.go` opens `CONIN$` if background detection is called). Recommendation: **do not add**; amend ADR-0007 with one line.
- **teatest** (`github.com/charmbracelet/x/exp/teatest/v2`, MIT, experimental, pseudo-versions only; latest v2.0.0-20261206002344-4cc49e817cf1, PoC-1 used v2.0.0-20261204065325-e2f5afe308ce; D-3). teatest builds its own `tea.Program`, so it cannot run RepOps' **production runner** (program options, panic recovery, ending classification, input discard), which is what AC-14, AC-20 and AC-21 must exercise. The mechanism teatest uses (pipe input, recorded output, fixed window size) is about 60 lines of test code (`viewharness_test.go`). No golden files are needed: assertions are structural. Recommendation: **do not add**; the spec's "teatest-style" wording is met. If the owner prefers teatest for model-level tests, pin v2.0.0-20261204065325-e2f5afe308ce (PoC-validated); it would be test-only.
- **A separate width library** (D-7): `x/ansi` already wraps `displaywidth`, `uniseg` and `go-runewidth`.

### 3.3 Impact on the token path (ADR-0009 item 5)

`golang.org/x/sys` is used by the keychain adapter's dependency `danieljoos/wincred` (Windows) and by `godbus/dbus` paths. Raising it from v0.27.0 to v0.47.0 is forced by Bubble Tea. Evidence so far: the scratch copy of the repository builds, vets and passes all tests with v0.47.0. Slice 2 also runs the real-keychain test (`go test -tags keychain ./internal/adapters/keychain`, `repops-test-*` service, Windows, as D-041 allows) and records the result. `govulncheck` is not installed locally and CI does not exist: a vulnerability scan of the new modules is **not done** (ADR-0009 item 5 puts `govulncheck` in CI). D-14 proposes one local run before slice 2 is merged; otherwise the limitation is recorded in slice-2 evidence. Integrity is covered by `go.sum` and the public checksum database, which also pin the untagged ultraviolet pseudo-version (QA-P3-16).

## 4. CLI Proposal (P-1) — for owner decision (D-4)

| Option | Pros | Cons |
|---|---|---|
| **`repops select`** (recommended) | Verb, consistent with `login`/`logout`/`list` (D-041, D-048); says what it does; no change to the dispatcher | None found |
| `repops pick` / `repops choose` | Short | Less precise; "pick" suggests one item |
| `repops list --select` | One command | `list` has no flags and works without a terminal (D-048); mixing an interactive mode into it breaks that and needs flag parsing |

**Invocation and exits**

| Invocation | Behavior | Exit |
|---|---|---|
| `repops select` | Spec §4 | `0` set printed or "no repositories found"; `1` no terminal, guard/listing failure, interrupt before the view, terminal error, crash; `4` cancel while the view is open |
| `repops select -h`, `repops help select` | Help on stdout; works without a terminal | `0` |
| `repops select <anything>`, `repops select --x` | Short error + usage on stderr (existing dispatcher); works without a terminal | `2` |

The dispatcher parses arguments before `run` is called, so help and usage errors never reach the terminal check (spec §4.1 step 1, AC-18).

**Streams.** The view is drawn on standard output (required to be a terminal). Printed set → stdout. Cancel, error and "needs a terminal" messages → stderr with the `repops select:` prefix (as `printFailure`). "no repositories found" → stdout, as `repops list`.

**Printed set (S-1, AC-12).** After the terminal is restored:

```
Alpha
gamma

2 repositories selected
```

One sanitized, **unclipped** name per line in display order, an empty line, then `1 repository selected` / `N repositories selected` (same layout rule as `repops list`: entries are the lines before the first empty line; the last line is the count; A-4). No identifiers.

**Help text (draft).**

```
Usage:
  repops select

Choose repositories you own from an interactive list and print the names you
selected. Nothing is changed on GitHub.

RepOps first reads the complete list from GitHub, as "repops list" does. Then:
type to filter by name, Up/Down/PgUp/PgDn/Home/End to move, Space to select
or unselect, Enter to continue, Esc to clear the filter or cancel, Ctrl+C to
cancel. Nothing is selected at the start.

Needs an interactive terminal (Windows Terminal, PowerShell, cmd or another
terminal) and a connection with the "repo" permission (run "repops login").
```

Top-level summary: `select   Choose repositories interactively and print their names`.

## 5. View Design (S-3, S-5..S-8, S-12) and Display Width (P-5)

### 5.1 Core state (`core/selection`)

```go
// New builds the selection over the listing, in the given (UC-02 S-8) order.
// Entries are keyed by RepoSnapshot.ID; duplicate IDs are an error (the listing
// already refuses them, S-12 of UC-02).
func New(entries []model.RepoSnapshot) (*Selection, error)

func (s *Selection) Toggle()                 // entry under the cursor; no-op when nothing is visible
func (s *Selection) TypeFilter(text string)  // typed or pasted text: S-5 rules, cap 100 code points
func (s *Selection) Backspace()              // removes one code point
func (s *Selection) ClearFilter()
func (s *Selection) Move(delta int)          // stops at the ends (no wrap)
func (s *Selection) Home(); func (s *Selection) End()
func (s *Selection) Counts() Counts          // Selected (incl. hidden), Hidden, Total, Matches
func (s *Selection) Visible() []int          // indexes into entries, display order
func (s *Selection) Continue() (Set, bool)   // false when 0 selected; never mutates state

// Set is the hand-off (§4.9, S-2): ≥1 item, unique IDs, display order, raw values.
// Fields are unexported; only Continue builds one (like ConfirmedSet, ADR-0002 item 3).
type Set struct{ items []model.RepoSnapshot }
func (s Set) Items() []model.RepoSnapshot   // a copy
func (s Set) Len() int
```

- Selected state is `map[int64]bool` keyed by ID (ADR-0007, AC-03). Filter edits recompute `visible` and move the cursor to the first visible entry (S-3); they never touch the map (FR-11). No method changes more than one entry (BR-02); there is no select-all.
- **Filter rules (S-5, QA-P3-06).** A rune is dropped when `text.IsNeutralized(r) || !unicode.IsPrint(r)` (the neutralized set is the exact set `Sanitize` escapes: C0, C1, DEL, Cf, Zl, Zp; `!IsPrint` also drops unassigned code points, private use such as U+E000, non-ASCII spaces such as U+00A0 and U+3000, and noncharacters) or when it is `utf8.RuneError` from invalid input. `unicode.IsPrint` accepts the ASCII space, so pasted spaces are kept. The filter holds at most 100 code points; extra input is ignored. Matching: ASCII case folding of both the raw name and the filter (`A`–`Z` → `a`–`z` only), then `strings.Contains`; non-ASCII compares exactly. The filter line displays `text.Sanitize(filter)` (spec §4.4 "displayed sanitized"; a no-op after the drop rule, kept so the boundary is explicit).
- `Counts().Hidden` = selected entries not in `visible` (S-12).

### 5.2 Key map (`cli/selectmodel.go`)

Matched on `tea.KeyPressMsg` `Code` and `Mod` (not on display strings):

| Key | Action |
|---|---|
| Up / Down | `Move(∓1)` |
| PgUp / PgDn | `Move(∓rows)`, rows = entry rows on screen (A-9) |
| Home / End | first / last visible |
| Space, and Shift+Space (QA-P3-14) | `Toggle()`; clears the empty-selection message when the count changes (S-8). Shift+Space is bound to toggle so it never types a space into the filter |
| Backspace | `Backspace()` |
| Ctrl+U | `ClearFilter()` |
| Enter, including keypad Enter, with no modifier | 0 selected → show the empty-selection message, stay open; ≥1 → `Continue()`, ending = continue, `tea.Quit` |
| Enter with any modifier (Shift, Ctrl, Alt) (QA-P3-14) | nothing |
| Esc | filter active → `ClearFilter()`; empty → ending = cancel, `tea.Quit` |
| Ctrl+C | ending = cancel, `tea.Quit` (D-050) |
| Printable text with no modifier, Shift, or AltGr (Ctrl+Alt with text, A-3) | `TypeFilter(k.Text)` |
| Anything else (Tab, F-keys, Insert, Delete, Alt+letter, other Ctrl+letter incl. Ctrl+A, key releases) | nothing |

`tea.PasteMsg` → `TypeFilter(content)` (never an action). `tea.WindowSizeMsg` → store size; selection, filter and cursor entry unchanged (S-7). The view never enables mouse modes (`View.MouseMode` stays `MouseModeNone`), focus reporting or a window title.

**The ending is latched (QA-P3-01).** `tea.Quit` is a command: its `QuitMsg` is delivered through `p.Send` from a goroutine (`tea.go` L767–805, L609–612), so key messages already queued (unmarked paste, type-ahead, key repeat) reach `Update` **before** it. Rule: the model's ending starts as *pending*; the first of continue or cancel sets it **once**; after that, `Update` ignores every message (keys, paste, resize) and returns `tea.Quit` again, **except** `crashMsg`, which sets the runner-level crash flag (§6.2). `Continue()` therefore runs at most once per view, and the set is the one built when Enter was processed. Crashes are **not** a model ending: they are a flag owned by the runner, set by `safeCmd` and by the `Run` recovery, independent of the model, so a crash after continue still yields no set (A-2).

### 5.3 Layout (S-6, S-7, S-12) — draft, final copy reviewed under AC-23

From 40×8 upward, top to bottom:

```
3 selected (2 hidden) of 200 | 1 match          <- counter, always line 1
Filter: calc                                    <- "Filter: (type to filter)" when empty
Select at least one repository to continue.     <- status: empty-selection message or blank
> [x] Alpha     private  fork: no  archived: no  README: yes  pushed 2026-02-28  A sample project
  [ ] my-calc   public   fork: no  archived: no  README: no   never pushed  no description
  ...                                           <- entry rows (or "No repositories match")
space toggle | enter continue | esc clear filter/cancel | ctrl+c cancel | type to filter
```

- **ASCII-only copy (QA-P3-03, D-7, D-8).** Every string RepOps itself adds to the view (counter, labels, messages, key help, marks `>`, `[x]`, `[ ]`, separators `|`, "40x8") is ASCII. The truncation mark `…` is the only non-ASCII character RepOps adds to a line, so the one-column right margin (§5.4) covers every RepOps-added ambiguous-width character. A W-level test asserts that every constant string of the view is ASCII, except the truncation mark.
- Counter: `N selected`, then `(H hidden)` and `| M match(es)` only while a filter is active, and `of T`. If the full line does not fit, a compact form `N selected | H hidden | M/T` is used (fits 40 columns up to 9,999 entries).
- Rows: cursor mark (`>` or space), selection mark `[x]`/`[ ]` (text, S-7), name, then the UC-02 fields with the same formatting helpers as `repops list` (`visibility`, `yesNo`, `pushed`, `description`; `Deps.Location`). The name column is padded to the widest name among the rows on screen, capped at 40 columns, so the name is first and clipped last.
- 40×8 gives 3 header lines + 4 entry rows + key help. Below 40×8 (or 0×0, 1×1): line 1 counter (clipped), line 2 "Terminal too small: enlarge it to at least 40x8." (clipped), as many lines as the height allows (none at height 0). Keys keep working; state is kept.
- The view has exactly `height` lines or fewer, and every line is clipped (§5.4) before being joined. No styles: plain text (D-2).

### 5.4 Display width and clipping (P-5, D-7)

Bubble Tea's renderer measures lines with **wcwidth** semantics by default and switches to **grapheme** semantics only if the terminal reports Unicode core mode 2027 (`tea.go` L865–867, `cursed_renderer.go` L825–838). To fit both:

```go
// displayWidth is RepOps' documented width function (P-5): the sum over the
// grapheme clusters of s of max(grapheme width, wcwidth width), both from x/ansi.
func displayWidth(s string) int

// clip returns s if displayWidth(s) <= w. Otherwise it keeps whole clusters while
// they fit in w-1 columns and appends "…" (U+2026). A cluster that would cross the
// limit is dropped whole (a wide character is never split). w <= 0 → "".
func clip(s viewText, w int) string

// viewText is text that may be laid out in the view (QA-P3-20). Unexported field;
// built only by fromSafe(text.SafeText) or by constants of this package, so a raw
// GitHub string cannot reach the layout without passing through Sanitize.
type viewText struct{ s string }
```

- In this document every sanitizer escape is written as literal ASCII text (backslash, `u`, four hex digits), never as the raw character; the plan is scanned for Cc/Cf/Zl/Zp characters before commit (QA-P3-02).
- Input to `clip` is always sanitized plain text (`viewText`, built from `SafeText` or RepOps' own constants), so there is no escape sequence to cut. A visible escape such as `\u202e` is ASCII; cutting inside it leaves harmless ASCII (`\u2`) and never a raw control character (AC-19).
- **Fixed-value oracle (AC-10, QA-S3-20):** `abc` = 3, `日本語` = 6, `😀` = 2, `e` + U+0301 = 1, `\u202e` (the sanitizer's escape form, 6 ASCII characters) = 6. Tested as constants, independent of the implementation.
- **Truncation mark** `…` (U+2026): non-ASCII, so it cannot be part of a name (GitHub names are ASCII), as QA-S3-12 asks. It is East Asian **Ambiguous** width: `displayWidth` counts 1, a terminal set to "ambiguous = wide" draws 2. **Right margin (D-7):** lines are clipped to `width − 1` columns, so one ambiguous-width mark per line cannot reach the last column, and conhost's last-column wrap quirk cannot trigger. AC-10's "≤ terminal width" holds with margin; 100-character names still fit at 140 columns.
- East Asian Ambiguous characters inside descriptions may still misalign in some terminals (spec §10, cosmetic).
- **`RUNEWIDTH_EASTASIAN` (QA-P3-19).** `x/ansi` reads it once at package init (`method.go` L20–25); when set it makes ambiguous characters 2 wide. That only over-estimates (safe). The fixed oracle contains no ambiguous character, and the clip tests derive the mark's width from `displayWidth("…")` instead of assuming 1, so they pass whatever the environment.

## 6. Terminal, Signals, Crash and Input Discard (P-2, P-3, P-7, S-11)

### 6.1 Interactive-terminal check (P-2)

```go
type Terminal struct {
    In            io.Reader // the view's input; os.Stdin in production
    Out           io.Writer // the view's output; os.Stdout in production
    InIsTerminal  func() bool
    OutIsTerminal func() bool
    DiscardInput  func()    // S-11; best effort, errors ignored (nothing useful to report)
}
func OSTerminal() Terminal  // x/term.IsTerminal on os.Stdin/os.Stdout Fd; OS discardInput
```

| Platform | `IsTerminal` (x/term v0.2.2) | Result |
|---|---|---|
| Windows: conhost (PowerShell, cmd), Windows Terminal (ConPTY) | `GetConsoleMode` succeeds on console handles | terminal |
| Windows: `< nul`, `> file`, output piped to `more`, pipes from Git Bash/mintty (without winpty) | `GetConsoleMode` fails on NUL, files and pipes | **not** a terminal → S-9 message, exit `1` (spec §10 expects mintty to be refused) |
| Linux/macOS | `ioctl(TCGETS/TIOCGETA)` | terminal only for a tty |

The check runs **before** the guard (no credential read, no request) and needs **both** stdin and stdout (S-9; stderr is not checked, A-11). It is the same function Bubble Tea uses: when RepOps' check passes, Bubble Tea takes the same "is a terminal" path, and its fallback that opens `CONIN$`/`/dev/tty` when stdin is not a terminal (`tea.go` L1124–1141) is never reached in production. Tests inject `InIsTerminal`/`OutIsTerminal`, so the in-process and child-process tests run the view over pipes (QA-S3-19). A Windows test also asserts the production predicates return false for an `os.Pipe` and for `NUL` (a positive real-console case cannot be asserted under `go test`; it is AC-25 step 9).

### 6.2 Signals (P-3, D-5)

Facts (sources in §13):

- Raw mode turns **Ctrl+C into a key** on every OS (Windows clears `ENABLE_PROCESSED_INPUT`, x/term `makeRaw`; Unix clears `ISIG`). PoC-1 confirmed it in PowerShell and cmd.
- **Ctrl+Break is always a signal** on Windows (Microsoft Learn); Go delivers it as `os.Interrupt` (`ctrlHandler`, `runtime/os_windows.go` L1051–1052).
- Console **close, logoff, shutdown** reach Go as `syscall.SIGTERM` only if the program calls `signal.Notify` for it; Go then blocks the control-handler thread so the program can clean up before Windows ends the process (L1053–1066; `os/signal` docs).
- Bubble Tea's own handler maps SIGINT → `InterruptMsg` → `ErrInterrupted`, and **SIGTERM → `QuitMsg` → a normal return with no error** (`tea.go` L696–748, L839–840). A normal return carries the live model, so reading the selection after it would hand off a set the user never confirmed (QA-S3-02).

Design:

1. `cmd/repops` creates the run context with `cli.SignalContext(ctx)` = `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` (today: `os.Interrupt` only). The subscription stays active until `main` returns, so a second signal never takes the runtime's default path mid-restore.
2. The program runs with `tea.WithoutSignalHandler()` and `tea.WithContext(runCtx)`. Every signal therefore has **one** path: the run context is cancelled → `Run` returns `ErrProgramKilled` wrapping `context.Canceled` after the library's `shutdown`, which restores the terminal (`tea.go` L1286–1306).
3. **First-frame flag (QA-P3-13).** The runner owns a `displayed` flag, set by the model the first time `View` is called while the ending is pending **and the run context is not yet cancelled** (`View` checks `runCtx.Err()`; it runs on the `Run` goroutine). The check is needed because the library calls `View` right after `Init` unconditionally, even if the context was cancelled during `Init` (`tea.go` L1251, L1266–1267; QA-P3-22). The renderer flushes that frame on its next tick, within one frame interval. A cancellation of the run context **before** `displayed` is set is classified as "interrupt before the first display" (exit `1`, D-046), not as cancel. The residual gap is the time between that first `View` call and the frame reaching the terminal (at most one frame interval, about 16 ms at the default 60 FPS); A-13 records this definition of "first displayed".
4. **Input EOF (QA-P3-05).** ultraviolet treats `io.EOF` on input as a normal end (`terminal_reader.go` L152–154) and `readLoop` stops silently (`tty.go` L103–112), so the view would stay open with no input until a signal.
   - **Production: `os.Stdin` is passed unwrapped (QA-P3-23).** Bubble Tea sets raw mode only if the `WithInput` value is a `term.File` whose descriptor is a terminal (`tty_windows.go` L17–18, `tty_unix.go` L17–18), and ultraviolet uses its Windows console reader (and its start-of-view `FlushConsoleInputBuffer`) only if the input is a file whose descriptor equals `os.Stdin`'s (`cancelreader_windows.go` L34–39). A wrapper would silently put the production view in cooked mode (echo, line buffering, Ctrl+C as a signal, no library flush), which no pipe-based offline test could detect.
   - **Non-terminal input only (tests):** when `Terminal.In` is not a terminal file, the runner wraps it in a reader that turns `io.EOF` into `errInputClosed`; `StreamEvents` then returns it, `readLoop` sends it to `p.errs`, and `Run` ends with `ErrProgramKilled` wrapping it → terminal I/O error, exit `1` (spec §4.6). In production this branch is never taken, because the S-9 check has already required stdin to be a terminal.
   - **Limitation:** input EOF on a real terminal is **not handled**: the view waits for a key or a signal. On a raw-mode terminal EOF is not a normal event (Ctrl+D and Ctrl+Z arrive as bytes and are unbound keys), and a hang-up is outside the guarantee (D-035).
   - **Check:** a unit test asserts that the input value `OSTerminal()` produces, and that the runner passes to `WithInput` for it, is `os.Stdin` itself (pointer identity, no wrapper); the same item is in the AC-24 review clause. AC-25 (manual) confirms raw mode in real terminals. **Write errors** do not end the view: the library only keeps the first one (`keepWriteErr`, `tea.go` L1418–1429) and returns it when `Run` ends. So a write failure is classified at the next ending (user key or signal) as an I/O error: exit `1`, no set.
5. The ending is decided by RepOps, never by reading the model's selection. Inputs to the decision: the runner's **crash flag** (set by `safeCmd` or by the `Run` recovery, §6.3), the runner's **displayed** flag, the classified `Run` error, the run context, and the model's **latched** ending (§5.2):

| Condition after `Run` (first match wins) | Ending | Set | Exit (standalone) |
|---|---|---|---|
| Crash flag set (§6.3), whatever the model's ending | crash | none | `1`, `crashMessage` |
| Run context cancelled and `displayed` not set | interrupt before the first display | none | `1`, "Interrupted before the selection started; nothing was selected or changed." (D-046) |
| `Run` error that is neither `ErrInterrupted` nor caused by the cancelled run context (input error incl. `errInputClosed`; kept write error), **and** the run context is not cancelled | terminal I/O error | none | `1`, short error |
| Latched model ending = continue (set built once, inside `Update`, when Enter was processed) | continue | yes | `0`, printed set |
| Anything else: latched Esc or Ctrl+C key, run context cancelled after the first display (SIGINT, Ctrl+Break, SIGTERM, console close/logoff/shutdown), `ErrInterrupted`, a `QuitMsg` the model did not send | cancel | none | `4`, cancel message |

  A signal arriving **after** the model latched continue still yields continue (S-4 "after continue"); printing does not check the context (AC-28). An I/O error or a crash, even after continue, yields no set (fail-safe; A-2).
6. **Before `runView`** (after the listing): `runCtx.Err() != nil` → the same "Interrupted before the selection started" message, exit `1` (D-046, AC-28); `runView` is not called. SIGTERM before the view takes the same path (A-1).

**Effect on other commands (D-5) — a behavior change to delivered features #9 and #10 (QA-P3-07).** The UC-01 and UC-02 specs do not mention SIGTERM: their interrupt rows say "the user interrupts", and D-035 is about report generation during execution, not about these commands. With SIGTERM in the shared context, `login`, `logout` and `list` handle SIGTERM (`kill <pid>` on Linux/macOS) and a Windows console close/logoff/shutdown like Ctrl+C: their existing interrupt messages and exit `1`, instead of the OS default termination. Consequence that QA considers an improvement: a keychain write in progress completes (UC-01 AC-57 semantics) instead of being cut. Recorded in the D-5 decision text; the PO adds a one-line note to UC-01 §4.3/§4.4 and UC-02 §4.6 that "interrupt" includes SIGTERM and a Windows console close (best effort). Verification: slice 4 re-runs the full UC-01/UC-02 interrupt test sets as a regression and lists them in its evidence; real SIGTERM on Linux/macOS goes under AC-26 (CI); on Windows the SIGTERM subscription of `SignalContext` is checked **by review only**, because Go cannot send SIGTERM to a process there (QA-S3-17). Alternative: subscribe SIGTERM only inside `repops select` (an injected hook in `Deps`); it keeps other commands as today, adds a second signal path, and gives no safety gain.

**How AC-14 drives each path** (spec matrix):

| Path | Offline, in-process (every OS) | Real |
|---|---|---|
| SIGINT, Ctrl+Break, SIGTERM, console close | Cancel the run context the runner received (exactly what `SignalContext` does for each of them); also send `tea.InterruptMsg{}` and a foreign `tea.QuitMsg{}` to prove the library paths end as cancel | — |
| Ctrl+C key | `KeyPressMsg{Code: 'c', Mod: ModCtrl}` with empty filter, active filter, after the empty-selection message | AC-25 step 7 |
| Latch races (QA-P3-01) | (a) Ctrl+C then Enter with 2 selected, sent back to back before the `QuitMsg`, and as raw bytes `\x03\r` written in one pipe write → cancel, no set, exit `4`; (b) Enter then Esc then Space → continue with the set as it was at Enter; (c) Enter then a panicking command → crash, no set, exit `1` | — |
| Signal before the first frame (QA-P3-13) | run context cancelled before the first `View` call (test hook delays `Init`) → exit `1`, interrupt message | — |
| Ctrl+Break | — | Windows child process (§8.3): new process group, `windows.GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT, pid)`; skipped with the reason logged when the test run has no console (skip = **not verified**) |
| SIGINT, SIGTERM | — | Linux/macOS child process, `cmd.Process.Signal`; runs only under CI (AC-26) |
| Console close, logoff, shutdown | covered by the SIGTERM in-process path | not automatable (spec §10) |
| Reader error | pipe closed with `CloseWithError` → I/O error, exit `1`, no set | — |
| Input EOF (non-terminal input) | pipe closed with plain `Close` → `errInputClosed` → exit `1`, no set (without the wrapper this would hang). Real terminal: limitation, step 4 | — |
| Writer failure | failing writer; the test then ends the view with Esc, and separately with Enter (≥1 selected) → exit `1`, no set | — |

Every V and C test runs the view under a watchdog: if the runner has not returned within a fixed deadline (e.g. 5 s), the watchdog goroutine records the timeout and calls `Kill` on the program; the **test goroutine**, once the runner returns, reports the failure with `t.Fatal` (QA-P3-24: `t.Fatal` must run on the test goroutine and stops it, so it cannot come before `Kill`). A hang therefore **fails** the test instead of blocking the suite (QA-P3-05). The watchdog never cancels the run context, which would be indistinguishable from a signal and could make a hang look like a passing cancel.

### 6.3 Crash handling (P-7, D-6)

The UI library's catcher prints the panic value and stack to `os.Stderr` and, with `TEA_DEBUG=true`, writes `bubbletea-panic-<unix>.log` in the working directory (`tea.go` L1465–1517; QA-S3-01). Design:

- `tea.WithoutCatchPanics()`. Every library recovery site is gated by that option (`tea.go` L790, L977, L1003, L1021, L1151, L1679), so the `TEA_DEBUG` code is unreachable.
- **Update and render** (`Update`, `View`) run on the goroutine that calls `Run` (`tea.go` L960–965). A panic there unwinds out of `Run` into `runView`, which recovers it, **discards the value**, calls `p.Kill()` (runs the library's `shutdown(true)`: renderer `close()` writes the mode resets, then console/termios modes are restored), and sets the runner's **crash flag**. The value is never printed or stored. **Validated offline, byte stream only (D-053, QA-V59):** after a recovered panic, `Kill` writes the same mode-reset block as Esc, continue and context-cancel endings (AC-20 tests, [slice-3 validation](../../qa/validation-uc-03-slice-3.md)). *Still a Hypothesis:* console/termios mode restore after such a panic (same `shutdown` → `restoreTerminalState` path by source review; AC-21 and AC-25 test it). Original statement: `Kill` after a panic that escaped `Run` restores fully (source shows `Run`'s deferred `p.cancel()`, the unlock of `runMu` after initialization or through the deferred unlock, and `shutdownOnce`; AC-20 and AC-21 test it). **Named fallback (QA-P3-18):** if AC-20/AC-21 show an incomplete restore, the runner writes the reset sequences itself (alternate screen off, cursor on, bracketed paste off, modifyOtherKeys reset, Kitty keyboard pop) and restores the console/termios state it saved with `x/term.GetState` before starting the program, using `x/term.Restore`. If that also falls short, the gap returns to the owner before slice 3 is merged.
- **Background commands** run on library goroutines; with catching disabled a panic there would kill the process. Every command the model returns goes through `safeCmd`, which recovers inside the goroutine, sets the runner's crash flag and returns a `crashMsg{}` (no value); the model returns `tea.Quit`. The flag, not the model's ending, decides the crash (QA-P3-01), so a crash after a latched continue still yields no set. The view itself needs no command besides `tea.Quit`; AC-21 injects a panicking command through a test hook.
- **Test hooks are inert in production (QA-P3-15).** The runner's test-only inputs (fixed window size, a panicking `Update`/`View`/command hook, an `Init` delay) are unexported fields of an unexported config, zero in production, and **not** settable through environment variables, flags or `Deps`. Only `_test.go` files in package `cli` set them. Part of the AC-24 review clause.
- **Environment scrubbing (corrected, QA-P3-04)**, before `tea.NewProgram`:
  - `TEA_TRACE`: `NewProgram` reads it with `os.LookupEnv` (`tea.go` L688) and `Run` then creates a log file with **every byte written to the terminal** (repository names included; L1095–1100, L1408). `tea.WithEnvironment` does **not** control it. The control is `os.Unsetenv("TEA_TRACE")` before `NewProgram`; AC-15 tests that the file is absent.
  - `TEA_DEBUG`: read only inside `recoverFromPanic`, which is unreachable once catching is disabled. `os.Unsetenv` is defensive only.
  - `UV_DEBUG`: read only by ultraviolet's `NewTerminalScreen` (`terminal_screen.go` L70–71), which Bubble Tea v2.2.0 never calls (it uses `NewTerminalRenderer`, `NewScreenBuffer`, `NewCancelReader`, `NewTerminalReader`). Not reachable today; removed from the environment passed with `tea.WithEnvironment` (with the other `TEA_*` keys) as a guard for future upgrades. The AC-15 `UV_DEBUG` case is a **regression guard, not falsifiable on v2.2.0**.
- RepOps' handler prints only `crashMessage` (existing, UC-01/UC-02) after the restore, exit `1`, no set, no report (ADR-0008 item 3, D-035).
- **Residual (A-7, risk):** a panic inside a library-owned goroutine (renderer ticker, input reader) cannot be recovered by any code RepOps controls once catching is disabled; Go would print the panic and exit `2`. These goroutines only process RepOps' sanitized view text and terminal input. The PO is asked to add this to spec §10.

### 6.4 Input discard (S-11)

| Moment | Windows | Linux | macOS / BSD |
|---|---|---|---|
| Before the first display | **Already done by the library**: ultraviolet's Windows reader calls `FlushConsoleInputBuffer` when it is created (`cancelreader_windows.go` L47–48), after raw mode and before the first frame. RepOps also calls `DiscardInput` right before `tea.NewProgram` (does not depend on library internals) | RepOps: `ioctl(fd, TCFLSH, TCIFLUSH)` right before `tea.NewProgram` | RepOps: `ioctl(fd, TIOCFLUSH, &FREAD)`; FREAD and TCIFLUSH are both 1 on darwin (*Hypothesis*, CI) |
| At close (after restore, before any output) | RepOps: `FlushConsoleInputBuffer(stdin)` | RepOps: `TCFLSH, TCIFLUSH` | RepOps: `TIOCFLUSH` |

Input the library already read but had not processed when `Run` returned is dropped with the event loop. The remaining gap: input that arrives between the start-of-view discard and the first frame (milliseconds) or after the close discard (a paste still being delivered) is not discarded (risk, §11).

**What can be verified where:**

- **Offline, every OS:** the ordered recorder (§8.1) shows `DiscardInput` called before the program starts and after the restore sequences, before any message or printed set.
- **Windows, automated (best effort):** a test that writes key records into the console input buffer (`WriteConsoleInput`), calls the production discard, and checks the buffer is empty (`GetNumberOfConsoleInputEvents`). It needs a console; without one it is skipped and recorded as not verified.
- **Windows, manual:** AC-25 step 5 (type-ahead during a harness delay) and step 4 (unmarked paste `calc⏎3⏎`: `3` not run at the prompt).
- **Linux/macOS:** compiled and vetted now (`GOOS=linux/darwin/freebsd go vet` passed in the scratch module); real behavior only under CI or a manual check on those systems (spec §10 already says so).

## 7. Hand-off to UC-04/UC-05 (P-6) and Offline Harness (P-4)

### 7.1 Shared selection step

```go
// selectRepositories is the selection step of "repops select" and, later, of
// UC-04/UC-05 (spec §4.9). ok is true only after continue with ≥1 selected;
// otherwise every message is already printed and code is the exit status.
func selectRepositories(ctx context.Context, deps Deps, name string, stdout, stderr io.Writer) (r selected, code int, ok bool)

type selected struct {
    Session auth.Session  // this run's guard session (Access, Login, Scopes); not re-validated
    Set     selection.Set // ≥1 item, display order, raw RepoSnapshot values (ID, Owner, Name, fields)
}
```

- `runSelect` = `selectRepositories` + the printed set (S-1). The printed set is rendered **in memory first** and written with one write, like `renderList` (QA-P3-21). A crash while building it is caught by the existing `cli.run` recovery: `crashMessage`, exit `1`, and **no** name printed. One C test fixes this behavior (panic hook in the renderer of the printed set).
- UC-04/UC-05 commands (same package) call `selectRepositories` and build their preview from `Set.Items()`; they sanitize before display (NFR-08). No request is sent after the view opens (spec §8).
- **As implemented (slice 4, QA-V65):** the signature has one more parameter, `cfg viewTestConfig`, after `deps`: the only way test hooks reach the runner (not through `Deps`, environment or flags; QA-P3-15). Production callers pass the literal `viewTestConfig{}`; UC-04/UC-05 callers must do the same (AC-24 review item).
- AC-03 and AC-09 use a **fake caller**: a test command in the test file that calls `selectRepositories` through the dispatcher and records `(set, code, ok)`.
- `teatest` pinning (P-6 mention) is moot if D-3 is approved; otherwise §3.2 gives the pin.

### 7.2 Offline harness for AC-25 (P-4, D-11)

The harness is a **test function** in `internal/cli/selectharness_test.go`, built as a test binary. It adds nothing to the shipped binary or its options:

- **Gate in `TestMain` (QA-P3-11).** `TestMain` of package `cli` checks `REPOPS_SELECT_HARNESS=1` **before** `m.Run`; if set, it runs the harness and calls `os.Exit(code)` itself. Outside a running test, `os.Exit(0)` is allowed (under `go test`, `-test.paniconexit0` turns `os.Exit(0)` *during* a test into a panic and exit `2`, `os/proc.go` L63–67), so exit `0` (continue, empty account) is reported correctly. If the variable is unset, `TestMain` returns `os.Exit(m.Run())` as usual. The harness is still **run only as the compiled test binary, directly, never through `go test`** (which pipes stdout, so the terminal check would refuse anyway). The `TestSelectHarness` name below is the `-test.run` value documented for the owner; it is a no-op test when reached through `m.Run`.
- With the variable set, the harness builds `Deps` with the production terminal (`OSTerminal()`, real check and real discard), the fake store with a valid credential, and a fake gateway returning a fixture of **≥200 entries** over 50-entry pages: hostile names/descriptions (the AC-19 set), a Japanese description, a single-emoji description, a ZWJ sequence, combining marks, a 100-character name, `Calculator`, `my-calc`, `CALC-legacy`, `clock`, one fork, one archived, with and without README.
- Optional `REPOPS_SELECT_HARNESS_DELAY` (e.g. `5s`) delays the last listing page (type-ahead, step 5).
- It runs `cli.Run(cli.SignalContext(...), []string{"select"}, os.Stdout, os.Stderr, deps)` — the **production** command, guard, listing, view, runner and signal wiring — and calls `os.Exit(code)` itself, so the testing framework prints nothing after the view and `$LASTEXITCODE` is RepOps' exit code.
- No network: the fake gateway has no transport. No keychain access: the fake store.

The same helper pattern (test binary re-executing itself, env-gated) is used for the AC-14 and AC-21 child processes (§8.3), with `InIsTerminal`/`OutIsTerminal` injected as true.

**As implemented (slice 5, QA-V73):** the fixture has 212 entries in 5 pages (4 x 50 + 12), all names synthetic, plus `docs`, whose description (not name) contains "calc". `REPOPS_SELECT_HARNESS_DELAY` accepts a Go duration from `0s` to `1m` and delays only the last listing page; a cancelled run context ends the wait like a real request; an invalid value prints a harness error and exits `2`. `TestSelectHarness` is a skipping placeholder (the gate in `TestMain` runs first). Offline tests of the harness: `TestHarnessFixtureForAC25`, `TestParseHarnessDelay`, `TestHarnessDelayHoldsTheLastPage`, `TestHarnessRefusesWithoutTerminal` (the real harness process with no terminal: S-9 message, exit `1`, no file).

## 8. Test Strategy

Stdlib `testing` only; no new test dependency (D-3). Fakes at the ports only. `testing/synctest` where time matters (D-041).

### 8.1 Harnesses

- **Core unit** (`core/selection`): state transitions, filter rules, counts, `Set` contract.
- **Program harness** (`viewharness_test.go`, from slice 2): runs the **production runner** `runView` (its minimal slice-2 form, extended in slice 3; QA-P3-09) with `Terminal{In: io.Pipe reader, Out: recorder, InIsTerminal/OutIsTerminal: true, DiscardInput: recorded}` and a fixed size (`tea.WithWindowSize` in test-only runner config). It can (a) write raw bytes to the pipe, including bracketed-paste markers `ESC[200~ … ESC[201~` and `ESC`, (b) `Send` messages (`KeyPressMsg`, `PasteMsg`, `WindowSizeMsg`, `InterruptMsg`, `QuitMsg`), (c) probe the model state between messages (PoC-1 `probeMsg` technique, test-only message), (d) cancel the run context.
- **Ordered recorder**: one log of `(stream, bytes)` for view output, stdout, stderr and `DiscardInput` calls, so AC-20's "restore before any message" and S-11's call order are asserted across streams.
- **Width oracle** (`width_test.go`): fixed values (§5.4), the clipping table, and the ASCII-only check of every constant view string except the truncation mark (QA-P3-03).
- **Escape allowlist (QA-P3-17)**: one table in one test file lists every escape sequence the renderer may emit (cursor movement and positioning, erase, SGR reset, modes 1049/25/2004 set and reset, modifyOtherKeys set/reset, Kitty keyboard push/pop, synchronized-output and Unicode-core mode set/reset, the DECRQM queries for modes 2026 and 2027 that Bubble Tea sends when `shouldQuerySynchronizedOutput` is true, `tea.go` L1056 and L1242–1247, and the DA1 request of `drainQueryReplies`). AC-19 parses the stream and fails on any `ESC` sequence not in the table, so the list is reviewable in one place.
- **Watchdog**: every V and C run is bounded (§6.2), so a hang fails.
- **CLI end-to-end**: `cli.Run(ctx, []string{"select"}, ...)` with the fake store/gateway and the injected terminal (D-040 style: enter through the dispatcher).
- **Child process** (§8.3).
- **Static per slice:** `gofmt -l .` (empty), `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/repops`; cross-OS `GOOS=linux go vet ./...` and `GOOS=darwin go vet ./...` (compile check of the per-OS files; not a behavior test).

### 8.2 AC → test traceability

U = core unit; V = program harness (view + runner); W = width oracle; C = CLI end-to-end with fakes; F = fake caller; P = child process; R = review; M = manual (owner); L = live (owner approval); CI = needs CI.

| AC | Level | How | Slice |
|---|---|---|---|
| 01 | offline | U (initial state) + V (rendered order, counter 0, cursor) + C (gateway call log has only guard/listing reads; the port has no write method) | 1, 2, 4 |
| 02 | offline | U + V (toggle sequence; Ctrl+A; Tab, F1, Insert, Delete, Alt+a, Ctrl+B unchanged; ends without wrap; moves keep the count) | 1, 2 |
| 03 | offline | U (same name, two IDs) + F (only the first ID received) | 1, 4 |
| 04 | offline | U (matching table incl. description not matched) + V | 1, 2 |
| 05 | offline | U + V ("No repositories match", Space keeps 2) | 1, 2 |
| 06 | offline | U + V (Backspace, Ctrl+U, Esc runs) | 1, 2 |
| 07 | offline | U (drop set incl. U+E000 and U+00A0 (QA-P3-06), 100 code points, Backspace by code point, `é`, `-`) + V (AltGr: modifiers Ctrl+Alt with `Text: "@"` → filter `@`; `Mod: Alt`, `Code: 'a'` → nothing; Shift+Space toggles, A-3) (`PasteMsg` **and** raw bracketed-paste bytes through the pipe: `"a b\r"`, `" \r\x1b"`, mixed controls around `calc`; view stays open, no message) | 1, 2 |
| 08 | offline | V (200 entries; sizes 80×24, 40×8, 200×60; End and repeated Down; no-match; resize chain; empty-selection message; total, matches, hidden) | 2 |
| 09 | offline | F (two items in display order with fixture ID, owner, name, raw fields; toggled off excluded; received once; gateway call count unchanged after the view opened) + U (`Set` copy semantics) | 1, 4 |
| 10 | offline | W (oracle) + V. Fixture (QA-P3-12): a 100-character name, a 2,000-character description, a Japanese (CJK) description, a single-emoji description, an emoji ZWJ sequence (escaped by the sanitizer), combining marks, and a wide character **placed per tested width** so that it straddles the clip column at 40, 80 and 81 columns. Assertions: every line `displayWidth` ≤ width, line count ≤ height, at 40/80/81 × 8/24; each entry one row with the truncation mark when clipped; counter line present; 140 columns shows the 100-character name in full; start at 30×6 shows counter + "terminal too small"; resize through 1×1, 0×0, 39×8, 40×7 with no crash and state kept; full guarantee at 40×8; **the selection mark `[x]` is a visible character on every selected row** | 2 |
| 11 | offline | U + V + F (message after Enter only; gone when the count changes; nothing received; still running; latch race (b) of §6.2: Enter then Esc then Space → continue with the set at Enter) | 1, 2, 4 |
| 12 | offline | C (stdout lines, counts, no ID, 100-character name complete at 80 columns, exit 0) | 4 |
| 13 | offline | V (Esc twice with filter; latch race: Esc then Enter back to back → cancel) + C (stderr message, empty stdout, exit 4) + F ("no set") | 3, 4 |
| 14 | offline | V/C (Ctrl+C three states; latch races (a) and (c) of §6.2 incl. raw `\x03\r` in one pipe write; in-process signal paths of §6.2; reader error, input EOF and writer failure → exit 1, no set; all under the watchdog) + P on Windows (real Ctrl+Break; the evidence must show the test **run** in `-v` output; a skip is recorded as not verified); SIGINT/SIGTERM real: P under **CI** | 3, 5 |
| 15 | offline | C (every §4.6 ending and §4.7 outcome: gateway log, working and temp directory listings before/after, store unchanged unless refreshed; with `TEA_DEBUG`, `TEA_TRACE` and `UV_DEBUG` pointing into the temp directory → no file, A-6. `TEA_TRACE` is the falsifiable case; `UV_DEBUG` is a regression guard, not falsifiable on v2.2.0 (§6.3)) | 4 |
| 16 | offline | C ("no repositories found", exit 0; the runner is never invoked and the view output receives zero bytes, A-5) | 4 |
| 17 | offline | C (no credential; 401 at `GET /user`; rate limit; no `repo`; page 2 → 500; interrupt with page 2 pending: UC-02 messages, exit 1, view output empty) | 4 |
| 18 | offline | C (stdin not a terminal; stdout not a terminal: stderr message, store `Load` count 0, gateway count 0, exit 1, returns without reading input; `help select` → 0, `select x` → 2) + Windows unit (production predicate false for a pipe and `NUL`) | 3, 4 |
| 19 | offline | V (byte stream: no fixture control byte, no `ESC]`, no BEL, no 0x9B from data; every `ESC` begins a sequence from the explicit allowlist table of §8.1; one row per repository; counter correct; clip inside an escape at 40 columns) + C (printed set) | 2, 4 |
| 20 | offline | V + ordered recorder (continue, Esc, Ctrl+C, each in-process signal path, forced panic in `Update`: alternate screen, cursor, bracketed paste, modifyOtherKeys and Kitty keyboard resets appear before any stdout/stderr byte; no mouse-enable sequence ever; nothing else written while open) | 3 |
| 21 | offline | P (child: panic with a sentinel in `Update`, in `View`, in a background command; `TEA_DEBUG=true`, fresh working directory: only `crashMessage`, no sentinel, no `goroutine`, no `panic:`, no `Caught panic`, no new file, exit 1) | 5 |
| 22 | offline | C (sentinel access/refresh tokens through every flow above incl. panic: absent from stdout, stderr, files, recorded URLs) | 4 |
| 23 | review | R (`select.go` catalogue + view strings) | 4 |
| 24 | review | R (ID keys; single-entry actions; no select-all; filter never touches the map; set read only on continue; **the ending is set once and `Update` ignores later messages; the crash decision is the runner's flag** (QA-P3-01); no `huh`, no mouse; `WithoutCatchPanics` and only RepOps' handler; **test hooks unexported, zero in production, not settable by environment, flags or `Deps`** (QA-P3-15); **production passes `os.Stdin` itself to `WithInput`, never a wrapper** (QA-P3-23); layout input is `viewText` only (QA-P3-20); same guard/listing functions as `runList`) | 4 |
| 25 | **manual** | M (owner, §9.1), after slice 5 | after 5 |
| 26 | CI | Offline suite on Windows now; macOS/Linux when CI exists (D-025) | all |
| 27 | **live** | L (owner approval, machine account, §9.2), after slice 5 | after 5 |
| 28 | offline | C (context cancelled after the last page, before `runView`: exit 1, runner not invoked; cancelled inside `runView` before the first `View` call: exit 1 (QA-P3-13); cancelled while printing after continue: full set, exit 0; crash while building the printed set: `crashMessage`, exit 1, no name printed (QA-P3-21)) | 3, 4 |

### 8.3 Child-process tests (AC-14 real signals, AC-21)

The parent test re-executes the test binary (`os.Args[0] -test.run=TestSelectChild`) with `REPOPS_SELECT_CHILD=<scenario>`, stdin/stdout/stderr as pipes, and `cmd.Dir = t.TempDir()`. The child runs `cli.Run` with `SignalContext`, fakes, and the terminal check injected as true (QA-S3-19). The parent waits until the child's stdout shows the counter line (view displayed), then acts. Only output content, files and exit code are asserted in the child; restore order is AC-20 (in-process).

- Windows Ctrl+Break: `SysProcAttr.CreationFlags = CREATE_NEW_PROCESS_GROUP`, then `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT, pid)`. Needs a console shared by parent and child; if the call fails, `t.Skip` with the error text (counts as not verified).
- Linux/macOS (CI): `Process.Signal(syscall.SIGINT)` and `SIGTERM`; expected exit 4, empty stdout set, cancel message.
- AC-21: the scenario sets an unexported test hook that panics in `Update`, `View` or an injected command, with a random sentinel in the value; `TEA_DEBUG=true` in the child environment.

**As implemented (slice 5, QA-V73):**

- The child is gated in `TestMain` (`REPOPS_SELECT_CHILD=<scenario>`, before `m.Run`), like the harness; the parent still passes `-test.run=^TestSelectChild$`, and `TestSelectChild` is a skipping placeholder.
- The child runs the internal dispatcher `run` with the production command table in which only `select` is rebuilt with `viewTestConfig` (fixed 80x24 size and the scenario hooks), not the exported `cli.Run`: the hooks can only reach the runner that way (QA-P3-15). It uses `SignalContext` as `cmd/repops` does.
- Per-OS files: `selectchild_windows_test.go` (`TestSelectChildCtrlBreak`) and `selectchild_unix_test.go` (`TestSelectChildSignals`, SIGINT and SIGTERM, CI only); shared helpers in `selectharness_test.go`.
- The panic is triggered by the parent typing `!` after the first display. The child environment also has `TEA_TRACE=trace.log`.
- AC-21 (`TestSelectChildCrashShowsOnlyTheShortError`) also asserts that the five restore sequences appear in the child's stdout after the panic, beyond the content, file and exit-code checks above.
- `TestSelectChildContinues` is a control for the mechanism (raw Space and Enter over the pipe, exit `0`, restore before the printed set), so a skip or failure of the signal tests is not a harness problem.

## 9. Manual and Live Procedures (prepared, not run)

### 9.1 AC-25 — manual, owner-run, offline data (after slice 5)

> **Amended in slice 5** to match the harness as implemented (`internal/cli/selectharness_test.go`): complete PowerShell, everything under `$env:TEMP\repops-ac25`, the shell's working directory moved there while the harness runs, `TEA_DEBUG`/`TEA_TRACE` set as a file-creation check, the paste contents prepared with `Set-Clipboard`, a Caps Lock/Num Lock run (QA-V52), an insert-mode check after every close (QA-V70), and evidence as counts and pass/fail only. Step 4's unmarked-paste case (run B) selects one entry first, so the pasted line break continues (with 0 selected it would only show the empty-selection message). Step 9's exit code for piped output is read from a captured run, because `$LASTEXITCODE` after `| more` is the exit code of `more`.

Windows only (D-025). Evidence on #11 per the specs README "manual" rules. DEV and QA never claim it.

**What the harness is.** The package's test binary, built with `go test -c`. With `REPOPS_SELECT_HARNESS=1`, `TestMain` runs the **production** `repops select` before any test runs: the dispatcher, the terminal check on the real stdin/stdout (`OSTerminal()`), the guard, the listing, the view, the runner, the input discard and `SignalContext`. Only the ports are fakes. The credential store holds a fake credential, and the gateway has no transport, so there is no network and no keychain access. The harness writes no file. Its exit code is RepOps' exit code. If `REPOPS_SELECT_HARNESS` is not set, the binary prints `PASS` and no view appears.

**Fixture.** 212 repositories in 5 pages of up to 50 entries, all with synthetic names:

- the AC-19 hostile set (7 entries: OSC title and hyperlink, CSI color and clear screen, CR/LF/TAB/BEL, DEL and C1, U+202E, zero-width and line/paragraph separators, invalid UTF-8);
- a 100-character name (`long-name-xxx...`);
- descriptions in Japanese, a single emoji, an emoji ZWJ sequence, combining marks, and a 2,000-character description;
- `Calculator` (private, README), `CALC-legacy` (archived), `clock`, `my-calc` (fork), and `docs`, whose **description** (not its name) contains "calc";
- `sample-001`...`sample-195`, with and without README, some never pushed.

`REPOPS_SELECT_HARNESS_DELAY` (a Go duration from `0s` to `1m`, e.g. `5s`) delays the last listing page. An invalid value prints a harness error and exits `2`.

#### Preparation (once, Windows Terminal, PowerShell, repository root, at the commit being checked)

```powershell
$env:GOTOOLCHAIN = "local"
git status --short                                   # expected: no output (clean tree)
git rev-parse --short HEAD                           # record the commit
go version                                           # record
[Environment]::OSVersion.Version                     # record the OS build
$t = Join-Path $env:TEMP "repops-ac25"
New-Item -ItemType Directory -Force $t | Out-Null
$h = Join-Path $t "repops-select-harness.exe"
go test -c -o $h ./internal/cli                      # the test binary; not the shipped binary
$LASTEXITCODE                                        # expected: 0
```

#### Session setup (in **every** PowerShell window that runs the harness)

```powershell
$t = Join-Path $env:TEMP "repops-ac25"; $h = Join-Path $t "repops-select-harness.exe"
Push-Location $t                                     # any stray file would land in the temp folder
$env:REPOPS_SELECT_HARNESS = "1"
$env:TEA_DEBUG = "true"; $env:TEA_TRACE = "trace.log"   # RepOps must ignore both: no file may appear
function Test-InsertMode { Write-Host -NoNewline "abcdef"; Write-Host -NoNewline ([char]13); Write-Host "XY" }
$PSVersionTable.PSVersion                            # record
```

Run the harness with `& $h "-test.run=TestSelectHarness"; $LASTEXITCODE`. Keep the quotes: Windows PowerShell 5.1 splits an unquoted `-test.run=...` at the dot.

cmd setup (in the cmd window):

```bat
cd /d "%TEMP%\repops-ac25"
set REPOPS_SELECT_HARNESS=1
set TEA_DEBUG=true
set TEA_TRACE=trace.log
ver
```

In cmd, run the harness with `.\repops-select-harness.exe -test.run=TestSelectHarness` and then `echo %ERRORLEVEL%`. Keep the `.\` prefix: cmd can be configured not to search the current folder. The insert-mode check in cmd is `powershell -NoProfile -Command "Write-Host -NoNewline 'abcdef'; Write-Host -NoNewline ([char]13); Write-Host 'XY'"`.

**Terminals:**

- Windows Terminal (record the version from About), with PowerShell;
- PowerShell in conhost: from any shell, `conhost.exe powershell`;
- cmd in conhost: `conhost.exe cmd`.

Run the session setup in each window.

**After every view closes** (runs A to E), check the following before the next run:

- the prompt is back and the cursor is visible;
- typed text echoes, the arrow keys edit the line, and paste works in the shell;
- there are no leftover colors, and the previous scrollback is back;
- `Test-InsertMode` (or the cmd line above) prints `XYcdef`. If it prints `XYabcdef`, the terminal was left in insert mode (QA-V70).

#### Steps (spec AC-25 numbering), in each terminal

The steps take five harness runs per terminal:

- run A: steps 1, 2, 3, then 6, then the first two paste cases of 4, then 7 (Esc) (amended after QA-V71: step 6 comes before the pastes, because an unmarked pasted space would select an entry);
- run B: step 4, unmarked case, only where pastes are not marked;
- run C: step 5;
- run D: step 7 (Ctrl+C);
- run E: step 8.

1. **Run A.** Start the harness. Look at the hostile entries:
   - the escapes are visible text;
   - the data causes no title change, screen clear, colors, links or bell;
   - U+202E reads left to right (it is shown as the escape text);
   - each repository takes one row;
   - the Japanese, emoji, ZWJ and combining-mark rows do not wrap.
2. The counter `0 selected of 212` stays visible:
   - at the start;
   - while you hold Down to the last entry;
   - while you resize the window;
   - below 40x8, where the view shows "Terminal too small: enlarge it to at least 40x8.";
   - after you resize back.
3. Filter checks:
   - Type `calc`: exactly `CALC-legacy`, `Calculator` and `my-calc` are shown (not `docs`).
   - Clear with Ctrl+U and type `zzz`: "No repositories match", and the counter is unchanged.
   - Clear, then with the ABNT2 layout type `é` (dead key): nothing is toggled, continued or cancelled, and `é` is in the filter.
   - Type an AltGr character (e.g. AltGr+Q gives `/`): it goes into the filter, and no action happens (A-3).
   - Clear with Ctrl+U.
4. Paste. Record for each case whether the terminal marked the paste. Prepare the clipboard **in a second PowerShell window**, not in the window that runs the view:
   - `Set-Clipboard -Value ("calc" + [char]13 + [char]10)`. Paste it into the view. Expected when marked: `calc` is in the filter, and there is no toggle and no continue. Clear with Ctrl+U.
   - `Set-Clipboard -Value "my calc"`. Paste it into the view. Expected when marked: `my calc` is in the filter, and the space does not toggle. Clear with Ctrl+U.
   - After these two pastes, check that the counter reads `0 selected of 212`. If it does not, the terminal did not mark a paste and a pasted space toggled an entry (or a pasted line break continued): record what happened, end the run (Ctrl+C, exit `4`; or note the exit `0` if it continued), start the harness again and do step 7 (Esc) in the new run.
   - **Run B, only in a terminal that did not mark the pastes above:**
     - Prepare `Set-Clipboard -Value ("calc" + [char]13 + [char]10 + "3" + [char]13 + [char]10)`.
     - Start the harness, press Space once (1 selected), then paste.
     - Expected: the view continues, with one name printed and exit `0`, and `3` is **not** echoed or run at the prompt afterwards.
     - Then do the after-close checks.
     - In a terminal that marks pastes, record "not applicable": that paste would only enter `calc3` into the filter.
5. **Run C**, type-ahead (S-11):
   - PowerShell: `$env:REPOPS_SELECT_HARNESS_DELAY = "5s"`. cmd: `set REPOPS_SELECT_HARNESS_DELAY=5s`.
   - Start the harness. During the 5-second delay, hold Space and press Enter.
   - Expected: the view starts with `0 selected`, and the empty-selection message is not shown.
   - Press Ctrl+C. Expected: exit `4`, and none of the typed input acts at the prompt.
   - Remove the delay. PowerShell: `Remove-Item Env:REPOPS_SELECT_HARNESS_DELAY`. cmd: `set REPOPS_SELECT_HARNESS_DELAY=`.
6. (Run A, right after step 3 and before the pastes of step 4.) Press Enter with 0 selected: "Select at least one repository to continue." appears, and the view stays.
7. Two ways to cancel:
   - (Run A, end.) Type `calc`, press Esc (the filter clears), then press Esc again. Expected: the cancel message "Selection cancelled; nothing was changed." and exit `4`. Do the after-close checks.
   - **Run D.** Start the harness and press the **Ctrl+C key**. Expected: the same message and exit `4`. Do the after-close checks.
8. **Run E.** Start the harness:
   - Select 2 entries: type `long`, press Space (selects `long-name-...`), press Ctrl+U, move to any other entry and press Space; then press Enter.
   - Expected: both full names are printed, the 100-character name complete, then an empty line, then `2 repositories selected`, and exit `0`.
   - Do the after-close checks.
9. Not a terminal (S-9). Expected each time: the message "this command needs an interactive terminal..." on stderr, the exit code shown, no hang, and afterwards the prompt echoes normally (the terminal is not raw).
   - PowerShell:
     ```powershell
     cmd /c ".\repops-select-harness.exe -test.run=TestSelectHarness < nul"; $LASTEXITCODE             # 1
     & $h "-test.run=TestSelectHarness" > (Join-Path $t "out.txt"); $LASTEXITCODE                     # 1
     [string]::IsNullOrEmpty((Get-Content (Join-Path $t "out.txt") -Raw))                              # True
     & $h "-test.run=TestSelectHarness" | more                                                         # message, no hang
     $o = & $h "-test.run=TestSelectHarness"; $LASTEXITCODE; [string]::IsNullOrEmpty(-join $o)         # 1, then True
     ```
   - cmd:
     - `.\repops-select-harness.exe -test.run=TestSelectHarness < nul`, then `echo %ERRORLEVEL%` (expected `1`);
     - `.\repops-select-harness.exe -test.run=TestSelectHarness > out.txt`, then `echo %ERRORLEVEL%` (expected `1`);
     - `.\repops-select-harness.exe -test.run=TestSelectHarness | more` (expected: the message, no hang).
   - Git Bash (once, optional). In PowerShell, print the command line:
     ```powershell
     Write-Output ("REPOPS_SELECT_HARNESS=1 '" + ($h -replace '\\', '/') + "' -test.run=TestSelectHarness; echo exit=" + '$?')
     ```
     Paste that line into Git Bash (mintty). Record whether the view works or the message appears (exit `1`). It must never hang.
10. Caps Lock and Num Lock (QA-V52). Once, in Windows Terminal, turn **both** on and repeat runs A, D and E (without the paste and dead-key cases). Expected: the same results, with the keys working as before. With Caps Lock on, `calc` is typed as `CALC` and shows the same three matches (matching ignores ASCII case).
11. No file (AC-15, A-6). At the end, in PowerShell, run `Get-ChildItem -Name $t`. Expected: only `repops-select-harness.exe` and `out.txt` (no `trace.log`, no `bubbletea-panic-*.log`). In cmd, use `dir /b`.

**Evidence on #11 (counts and pass/fail only; no screenshots needed):**

- date, commit, OS build, Go version;
- per terminal:
  - the terminal and its version, and the PowerShell version or `ver`;
  - steps 1-9 and 11 pass/fail;
  - exit codes (step 4 run B `0` or "not applicable", step 5 `4`, step 7 run A `4` and run D `4`, step 8 `0`, step 9 each `1`);
  - pastes marked: yes/no;
  - for each paste case in a terminal that does not mark pastes: what happened, in words (spec AC-25 step 4), without pasting terminal output;
  - insert-mode check: `XYcdef` each time, yes/no;
- step 10 pass/fail;
- the Git Bash result.

Any failure is described in words, without pasting terminal output.

#### Cleanup (each PowerShell window; close the cmd window)

```powershell
Pop-Location
Remove-Item Env:REPOPS_SELECT_HARNESS, Env:TEA_DEBUG, Env:TEA_TRACE -ErrorAction SilentlyContinue
Remove-Item Env:REPOPS_SELECT_HARNESS_DELAY -ErrorAction SilentlyContinue
```

Finally, in the preparation window:

```powershell
Remove-Item -Recurse -Force (Join-Path $env:TEMP "repops-ac25")
Remove-Item Env:GOTOOLCHAIN -ErrorAction SilentlyContinue
git status --short                                   # expected: no output; nothing is committed
```

### 9.2 AC-27 — live, machine account only, read-only (after slice 5, owner approval before the run)

Follows the corrected UC-02 live procedure ([validation-uc-02-slice-3.md](../../qa/validation-uc-02-slice-3.md), QA-V42) for connection and evidence hygiene: temporary folder outside the repository; forced `logout`, then `login` with `repo` only, authorized in a browser **signed in as the machine account (D-026), verified before authorizing**; evidence as counts and pass/fail only.

"Shipped binary" = the production binary built from `./cmd/repops` at the checked commit (no release pipeline exists yet; A-8).

> **Reviewed in slice 5 (not run).** The procedure matches the shipped command:
>
> - the command is `repops select`, with no flags;
> - the view is drawn on stdout, and only stdout and stdin must be a terminal, so redirecting stderr is allowed (A-11);
> - exit codes are `0` after continue and `4` after the Ctrl+C key;
> - the cancel message "Selection cancelled; nothing was changed." contains `cancelled`;
> - the counter reads `N selected of T`, and `repops list` ends with `N repositories`.
>
> Two lines were added to the procedure: the commit check, and a fallback for a shell that also redirects stdout when stderr is redirected. After QA-V72, both `Select-String` lines use `-Quiet`, so they print only `True`/`False` and never a matching line (as in the corrected UC-02 procedure).

```powershell
$env:GOTOOLCHAIN = "local"
git status --short; git rev-parse --short HEAD                # clean tree; record the commit
$d = Join-Path $env:TEMP "repops-ac27"; New-Item -ItemType Directory -Force $d | Out-Null
go build -o "$d\repops.exe" ./cmd/repops                      # no build tags
& "$d\repops.exe" logout
& "$d\repops.exe" login                                       # authorize as the machine account only
& "$d\repops.exe" list > "$d\list1.txt" 2> "$d\list1-err.txt"; $LASTEXITCODE    # 0; last line "N repositories"
notepad "$d\list1.txt"                                        # keep open for the visual comparison
& "$d\repops.exe" select 2> "$d\select1-err.txt"; $LASTEXITCODE                 # select 2, Enter → 2 names, exit 0
& "$d\repops.exe" select 2> "$d\select2-err.txt"; $LASTEXITCODE                 # Ctrl+C → exit 4
Select-String -Path "$d\select2-err.txt" -SimpleMatch "cancelled" -Quiet        # True: cancel message present
& "$d\repops.exe" list > "$d\list2.txt" 2> "$d\list2-err.txt"
(Get-FileHash "$d\list1.txt").Hash -eq (Get-FileHash "$d\list2.txt").Hash       # True: nothing changed
Select-String -Path "$d\*.txt" -Pattern 'gh[opsur]_|github_pat_|Bearer' -Quiet  # False: no token pattern (never prints a match)
& "$d\repops.exe" logout; Remove-Item -Recurse -Force $d
```

Checks (QA-P3-10):

1. **Same names as `repops list`** (spec AC-27): in the first `select` run the owner scrolls the view (PgDn/End) and compares the names **visually** with `list1.txt` open in Notepad: same names, same order, and the counter total "of N" equals the `list` total. Recorded as pass/fail only.
2. The two printed names are compared **visually** with `list1.txt`. No repository name is typed or pasted into the shell (PSReadLine keeps a persistent history file outside the temporary folder).
3. Exit codes `0` and `4`; the cancel message is in `select2-err.txt` (stderr redirection is allowed, A-11; stdout stays the terminal). If a `select` line ends at once with exit `1` and no view, and its stderr file holds the "needs an interactive terminal" message, the shell redirected stdout too: run that line again without `2> ...` and check the exit code and the cancel message on screen (amended in slice 5).
4. The two listings are identical (read-only); no token pattern in any captured file, `select` stderr included.
5. No screenshots of the view or of the printed names are posted; evidence is counts and pass/fail only (QA-V42).

Then revoke the RepOps app on the machine account if the PO's procedure requires it.

## 10. Delivery Slicing (D-12)

Each slice compiles, passes the static checks and tests, and is QA-able alone. Conventional Commits, `Refs #11` (last `Closes #11`). One PR per slice, in sequence (as D-041/D-048).

| # | Slice | Contents | ACs fully or partly covered | New deps | Approx. size |
|---|---|---|---|---|---|
| 1 | Selection core | `core/selection` (state, filter, `Set`), `text.IsNeutralized` | 01–07, 09, 11 (U parts) | none | ~250 prod + ~500 test |
| 2 | View model, rendering and minimal runner | dependencies added (D-1); `selectmodel.go` (incl. the ending latch), `selectrender.go`, `width.go`, `viewtext.go`; a **minimal `runView`** in `selectrun.go` (program options `WithInput`/`WithOutput`/`WithContext`/`WithoutSignalHandler`/`WithoutCatchPanics`, latched-ending read; no crash flag, discard or env scrubbing yet) so the program harness runs the production runner from the start (QA-P3-09 option a); program harness, escape allowlist, watchdog; keychain integration test re-run after the `x/sys` bump; `govulncheck` per D-14 | 01, 02, 04–08, 10, 11, 19 (V/W parts) | D-1 | ~450 + ~850 |
| 3 | Runner and terminal | `selectrun.go` completed (crash flag, recover + `Kill` and the named fallback if needed, first-frame flag, EOF wrapper for non-terminal input with the `os.Stdin` identity test, ending table, env scrubbing), `terminal*.go` (check, discard), `signals.go`; Windows discard test. Slice-2 V tests re-run unchanged | 13, 14 (in-process incl. latch races), 18 (unit), 20, 28 (first-frame part) | — | ~250 + ~650 |
| 4 | `repops select` and hand-off | `select.go`, command + help, `Deps.Terminal`, `main.go` wiring, `selectRepositories` + fake caller, messages, README line; **regression: full UC-01/UC-02 interrupt test sets re-run and listed in the evidence** (D-5) | 01, 03, 09, 12, 13, 15–19, 22–24, 28 (C/F/R parts) | — | ~250 + ~900 |
| 5 | Child processes and manual harness | `selectharness_test.go` (AC-25 harness, AC-14 Windows Ctrl+Break, AC-21) | 14 (real Windows), 21; harness for 25 | — | ~50 + ~400 |

After slice 5: AC-25 (owner, manual) and AC-27 (owner approval, live). AC-26 and the Unix parts of AC-14/S-11 wait for CI.

**`go.mod` across slices (QA-P3-09).** Slice 2 imports `bubbletea/v2` and `x/ansi`, so `go mod tidy` marks `x/term` and `golang.org/x/sys` `// indirect` there (already at the §3 versions, pulled in by Bubble Tea). Slice 3 imports them, so `go.mod` changes a second time: **only** those two lines move from the indirect block to the direct block, with no module or version change and no `go.sum` change. QA checks exactly that in the slice-3 diff; anything else returns to the owner. This second change is accepted instead of adding unused imports in slice 2.

## 11. Risks, Assumptions and Decisions

**Risks and trade-offs**

| Risk | Mitigation |
|---|---|
| `ultraviolet` has no tagged releases (pseudo-version pinned by Bubble Tea); library internals relied on (error shapes of `Run`, Windows flush at reader creation, close sequences, `Kill` after an escaped panic) can change on upgrade | Pin exact versions in `go.sum`; tests assert each behavior (AC-14, AC-20, AC-21, S-11 call order); any upgrade re-runs them and re-reads the cited lines |
| `golang.org/x/sys` 0.27.0 → 0.47.0 on the token path | Forced by Bubble Tea; existing suite passed in a scratch copy; keychain integration test re-run in slice 2 and recorded; one local `govulncheck` run (D-14) or the limitation recorded in slice-2 evidence |
| Queued keys after an ending (unmarked paste, type-ahead, key repeat) could change the ending before `QuitMsg` arrives (QA-P3-01) | Ending latched in `Update`; crash decided by the runner flag; back-to-back race tests incl. raw `\x03\r` (§6.2) |
| Signal between the first `View` call and the frame reaching the terminal is classified as cancel (`4`) (QA-P3-13) | At most one frame interval (~16 ms); A-13 defines "first displayed" as the first `View` call with the run context not cancelled (QA-P3-26) |
| `Kill` may not restore fully after a panic that escaped `Run` | Named fallback (§6.3): RepOps writes the resets and restores the saved console state with `x/term`; otherwise back to the owner before slice 3 merges |
| Input EOF on a real terminal leaves the view waiting (QA-P3-23) | Recorded limitation (§6.2 step 4); not a normal event in raw mode; hang-up outside the guarantee (D-035); a key or signal still ends the view |
| A library change re-enabling silent input EOF or new debug variables | EOF wrapper for non-terminal input (§6.2); scrubbing of `TEA_*` and `UV_DEBUG`; upgrade re-runs AC-14/15/20/21 |
| Panic in a library-owned goroutine is unrecoverable (A-7) | Those goroutines only process sanitized text and terminal input; PO records it in spec §10 |
| Input arriving between the start discard and the first frame, or after the close discard (slow paste) | Window of milliseconds; AC-25 steps 4–5 record real behavior; #13/#14 confirmation discards input again (D-051) |
| Unix discard and macOS `TIOCFLUSH` argument unverified | Compiled for linux/darwin/freebsd; behavior under CI or a later manual check (spec §10) |
| Real Ctrl+Break test needs a console | Skip recorded as not verified (spec AC-14) |
| Terminal with ambiguous = wide | 1-column right margin (D-7); spec §10 cosmetic limitation |
| conhost may not mark pastes | Spec §10 limitation; AC-25 step 4 records it per terminal |
| Windows console close: Windows ends the process after its own timeout | Best effort (spec §5); exact timeout not verified here (*Hypothesis*: a few seconds) |
| SIGTERM and console close now handled for `login`/`logout`/`list`: a behavior change to delivered #9/#10 (D-5, QA-P3-07) | Recorded in D-5; PO note in UC-01/UC-02 specs; UC-01/UC-02 interrupt tests re-run in slice 4; Windows SIGTERM subscription checked by review only; real SIGTERM under CI |

**Assumptions to confirm (PO/QA)**

- **A-1** SIGTERM (and a Windows console close) **before** the first display ends like an interrupt: exit `1`, no view (spec §4.6 "an interrupt (Ctrl+C or signal) before the view is first displayed").
- **A-2** Ending precedence (§6.2): crash (runner flag) > interrupt before the first display > terminal I/O error (run context not cancelled) > latched continue > cancel. The model's ending is set once (QA-P3-01). A signal after continue → continue (exit `0`); an I/O error or a crash after continue → no set, exit `1`.
- **A-3** AltGr (reported as Ctrl+Alt with text on Windows) types its character into the filter; every other Ctrl or Alt combination, except the bound keys, does nothing.
- **A-4** Printed set: names, an empty line, then the count (same layout rule as `repops list`).
- **A-5** AC-16 "no switch to interactive mode" is observed offline as: the runner is never invoked and the view output receives zero bytes.
- **A-6** `TEA_TRACE` files fall under AC-15/§4.11 "no file created" like `TEA_DEBUG`; tested in AC-15. `UV_DEBUG` is scrubbed as defense in depth only (not reachable on v2.2.0, §6.3).
- **A-7** Library-goroutine panics are outside RepOps' handler. **Needs the PO** (spec §10, owner approves). Proposed wording (QA): "a panic inside the UI library's own goroutines (not RepOps code) is outside RepOps' handler; Go prints it and exits `2`".
- **A-8** AC-27's "shipped binary" is the build of `./cmd/repops` at the checked commit, with `GOTOOLCHAIN=local` and no build tags, until a release pipeline exists. **Needs the PO** to confirm the AC-27 wording.
- **A-9** PgUp/PgDn move by the number of entry rows currently on screen.
- **A-10** The counter shows "hidden" and "matches" only while a filter is active (both are trivial without one).
- **A-11** The terminal check covers stdin and stdout only; stderr may be redirected.
- **A-12** A filter longer than the filter line shows its **end** with `…` at the left, so the last typed characters stay visible.
- **A-13** (QA-P3-13) "The view is first displayed" = the model's first `View` call made while the ending is pending and the run context is not cancelled (§6.2 step 3, QA-P3-22). A cancellation before it exits `1` (D-046); after it, `4`. The residual difference from "the frame reached the terminal" is at most one frame interval (~16 ms). QA accepted this as a plan detail in its revision-2 diff check, conditional on QA-P3-22 (applied); no PO change is needed.

**Decisions needed from the owner** (DEV recommendation in bold)

| # | Decision | Recommendation |
|---|---|---|
| D-1 | Dependencies §3.1–§3.2: direct `charm.land/bubbletea/v2` v2.2.0, `github.com/charmbracelet/x/ansi` v0.12.0, `github.com/charmbracelet/x/term` v0.2.2, `golang.org/x/sys` v0.47.0 (raised from v0.27.0); 12 indirect modules in the binary, all MIT/BSD-3-Clause. **Conditions (QA):** (1) the slice-2 `go.mod`/`go.sum` diff contains only the §3.1–§3.2 modules at those versions plus Bubble Tea's test graph (`charmbracelet/x/exp/golden`, `aymanbagabas/go-udiff`, `golang.org/x/exp`); any other module returns to the owner; (2) the real-keychain test (`-tags keychain`, `repops-test-*` service) is re-run with `x/sys` v0.47.0 and recorded; (3) vulnerability scanning per D-14, or the limitation recorded explicitly in slice-2 evidence; (4) any later upgrade re-runs AC-14, AC-20, AC-21 and the S-11 order tests | **Approve with the conditions; added in slice 2 only** |
| D-2 | Lip Gloss not added; plain-text view; ASCII-only RepOps copy (§5.3); one-line ADR-0007 amendment; PO housekeeping note in spec §2 | **Approve** (alternative: add `charm.land/lipgloss/v2` v2.1.1 for bold/faint only) |
| D-3 | teatest not added; in-repo program harness that runs the production runner, with watchdog; amendments to ADR-0007 **and** to the test-strategy "TUI" row ("Golden output with `teatest`" → program harness through the production runner) (QA-P3-08) | **Approve** (alternative: teatest test-only at v2.0.0-20261204065325-e2f5afe308ce) |
| D-4 | Command `repops select`, no flags or arguments; printed-set format and streams (§4) | **Approve** |
| D-5 | Signals: `cli.SignalContext` (`os.Interrupt` + `SIGTERM`) used by `main` for all commands; Bubble Tea's handler disabled; one signal path through the run context. **This is a behavior change to delivered #9/#10:** `kill <pid>` (Linux/macOS) and a Windows console close/logoff/shutdown during `login`, `logout` or `list` now give their "Interrupted …" message and exit `1` instead of the OS default; a keychain write in progress completes instead of being cut. UC-01/UC-02 interrupt tests re-run in slice 4; PO adds a one-line spec note to UC-01 and UC-02 | **Approve** (alternative: SIGTERM only inside `select` via a `Deps` hook; a second signal path, no safety gain) |
| D-6 | Crash: `WithoutCatchPanics`, RepOps recover + `Kill` with the named fallback (§6.3), runner-level crash flag, `safeCmd`, inert test hooks, environment scrubbing with the corrected rationale (`TEA_TRACE` via `os.Unsetenv` is the real control; `TEA_DEBUG` unreachable; `UV_DEBUG` defense in depth); ADR-0007's sentence "Bubble Tea's panic recovery restores the terminal before the crash handler runs" amended accordingly | **Approve** |
| D-7 | Width = per-cluster max of grapheme and wcwidth widths (x/ansi); mark `…`; clip to width − 1. **Conditional on the ASCII-only RepOps copy** (§5.3), without which the margin does not cover the key-help line | **Approve** (alternative: no margin) |
| D-8 | Layout and copy draft (§5.3), ASCII only (pipe-character separators, `40x8`), final wording reviewed under AC-23 | **Approve as draft** |
| D-9 | Terminal check with `x/term` and `Deps.Terminal` injection; production passes `os.Stdin` unwrapped; input EOF turned into an I/O error for non-terminal input only, EOF on a real terminal recorded as a limitation; S-11 discard per OS (§6.4) | **Approve** |
| D-10 | Hand-off: `selection.Set` (immutable, built only by `Continue`, at most once per view because the ending is latched) + `selectRepositories` returning the guard session (§7.1) | **Approve** |
| D-11 | AC-25 harness as an env-gated test binary, gated in `TestMain`, run directly only, writing only to a temporary folder (§7.2, §9.1); no user-facing option | **Approve** |
| D-12 | 5 slices, one PR each, in sequence (slice 2 includes a minimal runner; slice 3 moves `x/term` and `x/sys` from indirect to direct, nothing else, §10); the D-042 standing commit/PR authorization extended to #11 (after QA approval of each slice only; merges stay with the owner). D-042's "a new dependency returns to the owner" clause is satisfied by D-1 **only for the exact §3.1–§3.2 module list and versions** (plus Bubble Tea's test graph); any other module or version returns to the owner | **Approve** |
| D-13 | Assumptions A-1..A-13 | **A-7 and A-8 to the PO** (spec wording). A-13 accepted by QA (conditional on QA-P3-22, applied); PO informed only. Before slice 1: A-3, A-4, A-9, A-10, A-12. Before slice 3: A-1, A-2, A-7, A-13 |
| D-14 | One local `govulncheck ./...` run before slice 2 is merged (QA-P3-16): `golang.org/x/vuln/cmd/govulncheck`, free, from the Go team; it queries the public Go vulnerability database with module paths and versions only; **Conditions (QA):** (1) a **pinned** `govulncheck` version (not `@latest`), installed with `go install golang.org/x/vuln/cmd/govulncheck@<version>` outside the repository's `go.mod` (no change to `go.mod`/`go.sum`), the version recorded; (2) run on the slice-2 branch, after the dependencies are added; (3) the result recorded in the slice-2 evidence as a summary (counts and vulnerability IDs); (4) any vulnerability reported in **called** code returns to the owner before merge. Alternative: no run, limitation recorded in slice-2 evidence until CI exists | **Authorize the one-time run with the conditions** |

## 12. What the Owner Is Not Asked

No CI, no billing, no GitHub write, no change to business rules or ACs. ADR-0002 needs no amendment (`core/selection` is already listed). ADR-0007 gets amendment lines only for D-2, D-3 and D-6, and the test-strategy "TUI" row only for D-3, after approval. The PO items (outside this plan) are: A-7 (spec §10), A-8 (AC-27 wording), the D-5 notes in the UC-01/UC-02 specs, and the spec §2 housekeeping note after D-2.

## 13. References

- Bubble Tea v2.2.0 (`charm.land/bubbletea/v2`): `options.go` (`WithContext`, `WithInput`, `WithOutput`, `WithEnvironment`, `WithoutSignalHandler`, `WithoutCatchPanics`), `tea.go` (`handleSignals` L696–748, event loop L839–840, `Run` L1075–1316, `Kill` L1353, `shutdown` L1441, `recoverFromPanic` L1465–1517, `TEA_TRACE` L688), `tty.go`, `tty_windows.go`, `cursed_renderer.go` (`close` L191–303, width method L825–838) — [repository](https://github.com/charmbracelet/bubbletea)
- ultraviolet: `cancelreader_windows.go` L47–48 (`FlushConsoleInputBuffer`), `terminal_screen.go` L70–71 (`UV_DEBUG`) — [repository](https://github.com/charmbracelet/ultraviolet)
- `x/term` v0.2.2 (`term_windows.go`, `term_unix.go`), `x/ansi` v0.12.0 (`width.go`, `truncate.go`, `method.go`) — [repository](https://github.com/charmbracelet/x)
- Go 1.27.4: `runtime/os_windows.go` `ctrlHandler` L1047–1070; [`os/signal` (Windows)](https://pkg.go.dev/os/signal#hdr-Windows)
- Microsoft Learn: [CTRL+C and CTRL+BREAK Signals](https://learn.microsoft.com/en-us/windows/console/ctrl-c-and-ctrl-break-signals), [FlushConsoleInputBuffer](https://learn.microsoft.com/en-us/windows/console/flushconsoleinputbuffer)
- Go module proxy: `https://proxy.golang.org/<module>/@latest`
- RepOps: [UC-02 plan](uc-02-implementation-plan.md) (format, reused components) · [UC-03 spec review](../../qa/spec-review-uc-03.md) (QA-S3-01, -02, -04, -12, -19, -20) · [PoC-1 spike](../../../spikes/poc1-selection-ui/)
