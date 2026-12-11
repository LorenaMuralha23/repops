# UC-05 Implementation Plan: Delete Repositories in Bulk, with an Optional Local Copy

- **Status: Approved (D-065), 2026-12-10** (revision 2, QA-approved, [plan review](../../qa/plan-review-uc-05.md)). The owner approved D-1..D-12 as recommended except **D-8, approved with `copy` and `nocopy`**; SQ-2, SQ-4, SQ-5, SQ-6, SQ-7, SQ-8 and SQ-10 as spec clarifications; the SQ-3 test-strategy amendment; acknowledged SQ-1; answered Q-3..Q-7 as recommended (§13, §14). Owner's words: "aprovo D-1 a D-12 (D-8 com nocopy), os SQ e Q-3 a Q-7 como recomendado". **Reading of the labels from D-065 on:** [Suggestion D-n] in this plan reads as an approved decision (D-8 with option (b)); [Open question SQ-n] and [Open question Q-n] read as answered as recorded in §13 and §14; [Hypothesis], [Evidence] and [Assumption A-n] keep their meaning. Step zero is authorized by Q-3; each of slices 1..8 still needs the owner's go-ahead to start, and each live run needs its exact operation list approved first.
- **Revision 2 (2026-12-10):** addresses the [QA plan review](../../qa/plan-review-uc-05.md) of revision 1 (verdict REJECT, three blocking findings, no redesign). Blocking: QA-P5-1 no-replace rename with a re-check table and directory-only removal (§5.5 step 7, §3.5); QA-P5-2 complete reading and strict parsing of the reference lists (§5.5 step 6, §5.6); QA-P5-3 the exact test-support mechanism, its exported surface, its guards and the QA-A15 amendment text (§5.1, D-6, SQ-3). Non-blocking QA-P5-4..QA-P5-19: disposition in §18.1. No slice, including step zero (§10.0), starts before the owner's go-ahead, and each live run needs its exact operation list approved first (D-060 OQ-4 rule, D-064 OQ-7).
- **Revision 3 (2026-12-10):** adds §10.0.1, the recorded result of step zero (authorized by D-065 Q-3), pending QA validation (QA-P5-5). No approved decision, requirement or other section is changed; the proposals in §10.0.1 are Suggestions and open questions (Q-Z1..Q-Z4) for the owner.
- **Issue:** [#14](https://github.com/LorenaMuralha23/repops/issues/14) · **Spec:** [uc-05-delete-repositories.md](../../specs/uc-05-delete-repositories.md) (Approved, D-064, revision 2; ACs 1..37; S-1..S-17 approved; OQ-1..OQ-9 answered) · [QA spec review](../../qa/spec-review-uc-05.md)
- **Constraints:** [ADR-0002](../adr/0002-architecture-style.md) items 1..3, 5..7; [ADR-0004](../adr/0004-credential-storage.md) (threat model); [ADR-0005](../adr/0005-github-api-access.md) items 2..8; [ADR-0006](../adr/0006-local-copy-system-git.md) items 1..8; [ADR-0007](../adr/0007-interactive-selection-ui.md); [ADR-0008](../adr/0008-exit-status-codes.md); D-029, D-030, D-032, D-034..D-037, D-040, D-045, D-050, D-051, D-054..D-064; [UC-06 spec](../../specs/uc-06-execution-safety-and-report.md) (amended by D-064) and [plan](uc-06-implementation-plan.md); [UC-04 spec](../../specs/uc-04-change-visibility.md) and [plan](uc-04-implementation-plan.md); [UC-01 spec](../../specs/uc-01-connect-github-account.md) §4.5, §4.6; [test strategy](../test-strategy.md); [PoC plan](../poc-plan.md) PoC-3, PoC-4
- **Author:** DEV · **Date:** 2026-12-10 · **Revision:** 3 (step zero record, §10.0.1)

**Labels** (CLAUDE.md statuses, with the plan's shorthand mapped explicitly, as in the UC-04 plan). **Approved decision / Approved requirement** = [AD D-064] or the decision cited, approved by the spec or earlier, not reopened here. **Suggestion** = [Suggestion D-n], proposed by this plan, owner decision needed (§13). **Hypothesis** = [Hypothesis], not verified. **Open question** = [Open question Q-n] or [Open question SQ-n] (§14). Two shorthands, both mapped: [Evidence] = a statement about existing code, library source, documentation or a spike that was read, not run for this plan; it is a **Hypothesis** about behavior until the slice that tests it is validated. [Assumption A-n] = a **Suggestion** of DEV for QA/PO confirmation (§12). [Implemented] = delivered and QA-validated code on `main`, cited as it is. Statements without a label restate the spec or describe a consequence of the labeled ones.

**Evidence base.** Review of the code on `main` at the commit after the spec merge (`25c1bdc`): `internal/core/{exec,plan,ports,auth,visibility,status,text,model}`, `internal/cli` (`visibility`, `visibilitypreview`, `prompt`, `select`, `access`, `batch`, `report`, `restore`, `terminal`, `signals`, `cli`, `commands`, the harness and child tests), `internal/adapters/github` (`client`, `repository`, `transport`, allowlist and stub tests), `internal/testfakes` (`repository`, `execfake`), `cmd/repops/main.go`; the throwaway spike `spikes/poc3-local-copy/` (copier, isolation, `git http-backend` test server, schannel observation); the documents listed above. **No test, build, GitHub call or write operation was run for this plan.** The only commands run were read-only: `git --version` (`git version 2.54.0.windows.1` on the development machine), `wc`, `grep` and `find` over the repository. Every behavior described as "will" is a design. Revision 2 also relies on QA's throwaway experiments recorded in the plan review section 8 (E1..E6); they are QA's observations, labeled [Evidence, QA E-n] where cited, and do not validate UC-05 behavior.

## 1. Objective and Scope

Build UC-05 (#14): the second production caller of the UC-06 executor and the first that uses the copy gate, the `LocalCopier` port and the delete permission [AD D-064, spec §1].

| Built in #14 | Reused unchanged [Implemented] |
|---|---|
| The delete command, its prompts (copy choice, folder, confirmation), folder validation, git check, preview and warnings (§3) | `plan.NewPreview`, `Preview.Confirm`, `plan.Delete`, `plan.DeleteWithCopy` (D-056 D-2) |
| The upgrade placed before the listing, S-3 cancel, earlier-token hand-off (§3.3) | `auth.CheckPermission`, `auth.UpgradeDelete`, `requestDeletePermission` (UC-01, D-045) |
| `internal/core/deletion`: the delete `exec.Operation` with the OQ-4 (d) state check (§4) | `exec.Execute`, the copy gate (`exec/copy.go`), `cli.runBatch`, report, exit status (UC-06) |
| `ports.RepositoryGateway` gains `DeleteRepository` and `GetRepositoryByID`; two allowlist entries (§4.2, §4.6) | The HTTP/1.1-only, no-reuse client (D-056 D-10, #13); `httptrace` `NotSent` (#13) |
| `internal/adapters/gitcopy`: the real `LocalCopier` and the git check (§5) | `SignalContext`, `Terminal`, the prompt reader (`prompt.go`, D-061 D-5, D-062) |
| The two D-064 UC-06 amendments: re-publish form and two next steps (§7) | `text.Sanitize`, `text.Redact`, `text.IsNeutralized` |
| Child-process tests, manual harness with a deletion log, live preparation (§11) | |

**Not built (spec out of scope):** copying issues, pull requests, releases, wiki, settings, LFS or submodule contents; archive, transfer or rename instead of deleting; restoring on GitHub (OQ-5 (a)); cleaning a destination or an incomplete folder; retry; non-interactive mode; organizations; disk-space or size estimate (OQ-6 (a)); the terminal menu (#42). No new dependency: `go.mod` and `go.sum` do not change [Suggestion D-12]; `golang.org/x/sys` is already a direct dependency [Evidence: `go.mod`].

## 2. Packages and Files

```
internal/core/ports/repository.go       EDIT  RepositoryGateway gains DeleteRepository, GetRepositoryByID (D-2);
                                              RepositoryDeletion{Status}
internal/core/ports/github.go           EDIT  Step value StepRepositoryDelete ("repository deletion")
internal/core/ports/copier.go           EDIT  comments only: CopyInterrupted/RefsInterrupted follow the S-11 item 4
                                              rule ("the context was done when git ended"), no behavior change
internal/core/ports/gitcheck.go         NEW   GitCheck interface; ErrGitMissing, *GitTooOldError (D-3)
internal/core/deletion/operation.go     NEW   exec.Operation: Kind, Read, Change, CheckState (option (d)) (§4)
internal/adapters/github/repository.go  EDIT  DeleteRepository (httptrace NotSent, no body), GetRepositoryByID
internal/adapters/github/client.go      EDIT  repoPattern also allows DELETE; new idPattern for GET /repositories/{id};
                                              `allowed` stays at its four exact entries
internal/adapters/gitcopy/copier.go     NEW   the production package: New() only, a thin wrapper over internal/copier
internal/adapters/gitcopy/internal/copier/*.go NEW  the implementation (D-6): copier.go (Copy, CheckReferences),
                                              check.go (GitCheck), env.go (isolation), run.go + run_windows.go +
                                              run_unix.go (process tree), rename_windows.go + rename_linux.go +
                                              rename_darwin.go + rename_other.go (no-replace rename, directory-only
                                              removal, §5.5 step 7), paths.go (+ paths_windows.go) (folder rules),
                                              refs.go (strict reference lists, §5.5 step 6), classify.go (ADR-0006
                                              item 7 patterns); exported Options struct (§5.1)
internal/adapters/gitcopy/gitcopytest/gitcopytest.go NEW  test-support constructor over internal/copier (D-6);
                                              imported only by _test.go files (import-guard test, §5.1)
internal/importguard_test.go (or internal/cli/importguard_test.go)  NEW  go/parser guard of D-6 (§5.1)
internal/testfakes/repository.go        EDIT  scripted DeleteRepository and GetRepositoryByID; the contract
internal/testfakes/repository_contract.go EDIT  gains their cases, run against the fake and the adapter
internal/core/ports/repository_test.go  EDIT  TestRepositorySteps gains StepRepositoryDelete (QA-P5-9)
internal/adapters/github/visibility_stub_test.go  EDIT  mechanical: the `split` test implementer gains the two
                                              methods (it does not embed the interface; QA-P5-9)
internal/cli/visibilityharness_test.go  EDIT  mechanical: `harnessRepository` gains the two methods (QA-P5-9)
internal/cli/restore_test.go, restoreshell_test.go, report_test.go  EDIT  amended UC-06 text and form (§7)
internal/testfakes/gitcheck.go          NEW   scripted ports.GitCheck that records calls (AC-09)
internal/cli/dialog.go                  NEW   shared cancel, terminal-failure and confirmation helpers, parameterized by
                                              command name and messages (D-7); visibility keeps thin wrappers
internal/cli/deleteprompts.go           NEW   copy choice, folder prompt, folder parsing and validation (§3.4..§3.7)
internal/cli/deletepreview.go           NEW   preview, BR-08/BR-12/no-copy constants, confirmation prompt (§3.8)
internal/cli/delete.go                  NEW   runDelete, deleteTestConfig, messages (§3.1, §6)
internal/cli/select.go                  EDIT  selectRepositoriesFor runs the upgrade on PermissionNeedsUpgrade (OQ-1);
                                              selected gains EarlierAccess; S-3 cancel
internal/cli/visibilitypreview.go       EDIT  cancelled/terminalFailed/askConfirmation delegate to dialog.go, same text
internal/cli/restore.go                 EDIT  re-publish lines use --git-dir (D-064 OQ-9 (a), D-9 here)
internal/cli/report.go                  EDIT  two next-step wordings (D-064, QA-S5-17, QA-S5-29)
internal/cli/cli.go                     EDIT  Deps.Copier (ports.LocalCopier), Deps.Git (ports.GitCheck)
internal/cli/commands.go                EDIT  "delete" command and help
cmd/repops/main.go                      EDIT  gitcopy.New() serves Deps.Copier and Deps.Git
internal/cli/selectharness_test.go      EDIT  the package's only TestMain gains the delete harness and child gates
internal/cli/deleteharness_test.go      NEW   harness (AC-34, AC-35) and child scenarios (AC-28, AC-29), no TestMain
internal/adapters/github/*_test.go      EDIT  three existing assertions that "DELETE /repos/o/r is refused" are replaced
                                              (S-13 allows it now); DELETE elsewhere stays refused (§4.6)
README.md                               EDIT  one line: "repops delete"
docs/architecture/adr/0002, 0005, 0006, test-strategy.md  EDIT  amendment lines, after approval (D-11)
spikes/poc6-git-process/                NEW   step zero spike, own module, throwaway (§10.0, D-12; commit scope Q-7)
```

Unchanged on purpose [Assumption A-5]: the behavior of `exec`, `plan`, `status`, `auth`, `listing`, `selection`, `core/visibility`, `testfakes/gateway.go`, `testfakes/execfake`. [Evidence] `exec` already holds everything the delete operation needs: `scopes()` asks for `repo` and `delete_repo` for a deletion, `change` maps 404 to "repository not found", other 4xx to "refused by GitHub", `Redirect()` to "changed since preview" and `NotSent` to "network error"; `checkState` gives `failed` "change not applied" for `StateNotApplied` only when the operation is not a visibility change; `compare` ignores the archived flag for a deletion; `copyRepository` maps `CopyInterrupted` to the detail "interrupted" and keeps an announced folder (QA-V88).

## 3. The Command and Its Flow

### 3.1 Command (P-1) [Suggestion D-1]

`repops delete`: no flags, no positional arguments (the copy choice and the folder are prompts, S-4). `repops help delete` and `repops delete -h` print help, exit `0`, no terminal needed; any argument is a usage error, exit `2` (the existing dispatcher does both [Implemented]). The top-level help already computes its column width from the longest name (UC-04 D-1) [Implemented].

```go
func runDelete(ctx context.Context, deps Deps, cfg deleteTestConfig, stdout, stderr io.Writer) int
```

`deleteTestConfig` follows `visibilityTestConfig` [Implemented]: the view configuration, a test-only selection step (for `synctest` tests, UC-04 plan §9.1 point 2), and a `batch` seam that records the `batchConfig` (AC-17). Unexported, zero value is production, set only by `_test.go` files (QA-P3-15).

### 3.2 Step order (spec §4.1, S-1 [AD D-064])

| Step | Where | Notes |
|---|---|---|
| 1 Help, usage | `cli.run` | `0` / `2`, no terminal |
| 1b `deps.Repositories`, `deps.Copier` or `deps.Git` nil | `runDelete` | programming error: `crashMessage`, `1`, before anything else |
| 2 Terminal check, 3 guard, 4 permission `auth.OpDelete` and the upgrade, 5 listing, 6 selection view | `selectRepositoriesFor` | §3.3; exit codes of UC-03 §4.6 |
| 7 Copy choice | `askCopyChoice` | §3.4 |
| 7b `.repops-incomplete` refusal (copy only) | `refuseIncompleteSuffix` | §3.6, [Assumption A-2] for its position |
| 8 Folder prompt, validation, git check (copy only) | `askFolder`, `validateFolder`, `deps.Git.CheckGit` | §3.5, §3.7 |
| 9 Preview | `renderDeletePreview`, one write | §3.8 |
| 10 Confirmation | `askConfirmation` (shared, D-7) | §3.9 |
| 11 `runBatch` | right after `Confirm` | §6 |

No request to GitHub, no store read and no store write between the end of the listing and the accepted confirmation (S-1): steps 7 to 10 are local. A test asserts that the gateway, repository and store fakes record nothing after the last listing page on every path up to the confirmation (AC-10, AC-13).

### 3.3 Permission, upgrade before the listing, S-3 (OQ-1 (a), FR-33, D-045)

[Evidence] `selectRepositoriesFor` calls `checkPermission` and discards the `auth.Permission` it returns; today no caller passes `auth.OpDelete`, so `PermissionNeedsUpgrade` cannot reach it. The edit, inside `selectRepositoriesFor` and only for that result:

1. `PermissionNeedsUpgrade`: `requestDeletePermission(ctx, deps, s, name, stdout, stderr)` [Implemented: notice before the code, device flow for `repo delete_repo`, same-login check, both scopes required, all-or-nothing save, token-validity notice, failure rows with exit `4` or `1`]. On failure it returns its code; no listing request.
2. On success: `earlier := s.Access`, `s = granted`. Then **`ctx.Err() != nil`**: print the S-3 message ("cancelled; the delete permission was granted and stored; no repository or folder was changed; revoke it at https://github.com/settings/applications if you do not want to keep it"), exit `4`, no listing (AC-05). [Evidence] `UpgradeDelete` checks the interrupt last before `store.Save` and then completes the write (D-043), so an interrupt during the write reaches this check.
3. The listing uses `s` (the upgraded session). An interrupt during the listing keeps exit `1` (D-046) [Implemented].
4. `selected` gains `EarlierAccess ports.Secret`: `earlier` after an upgrade, empty otherwise. `OpList` and `OpVisibility` never produce `PermissionNeedsUpgrade` [Implemented: `auth.CheckPermission`], so UC-02/03/04 behavior and tests are unchanged (regression run is the evidence).

**Redaction of the earlier token.** `runBatch` already redacts `cfg.EarlierAccess` from progress lines and the report and passes it to `exec.Execute` [Implemented]. The preview receives `[]string{r.Session.Access.Reveal(), r.EarlierAccess.Reveal()}` as secrets (UC-04 Q-2 accepted that the refresh token cannot be redacted there). The earlier refresh token never reaches an output path (QA spec review §6.5).

### 3.4 Copy choice (S-4, P-1) [Approved decision D-8 (b), D-065]

`askCopyChoice` loops on `prompter.ask` [Implemented, D-061 D-5, D-062]: prompt "Keep a local copy before deleting? Type copy to keep a local copy, or nocopy to delete without a copy: ". Accepted: `copy` or `nocopy` (D-8 (b), approved by D-065), ASCII case-insensitive, `strings.TrimSpace` and the line ending removed. Any other non-empty input and `tooLong`: the re-ask message on standard output (the UC-04 SI-3 rule) and the prompt again after a discard; the selection is kept; no bound on re-asks (UC-04 A-3). Empty, `endOfInput`, `interrupted`, or a signal seen after `answered`: cancel `4`. `failed`: `1`. The result is a `plan.Operation` built here only: `plan.Delete()` or, after the folder step, `plan.DeleteWithCopy(folder)`; there is no default and the unset operation never reaches the preview (`previewDelete` refuses any kind other than `KindDelete` and `KindDeleteWithCopy` with `crashMessage`, exit `1`, AC-32).

### 3.5 Folder prompt and validation (S-4, S-5, OQ-2 (a), OQ-3 (a), P-2, P-3)

**Prompt.** "Destination folder for the local copies: ". `tooLong`, empty, `endOfInput`, `interrupted`: cancel `4` (no re-ask). `failed`: `1`.

**Parsing** (`parseFolder(line, goos, cwd)`, pure, unit-tested on every OS through the injected `GOOS` where the rule is textual):

1. Remove the line ending and surrounding white space (`strings.TrimSpace`); then remove **one** surrounding pair of ASCII double quotes if the text starts and ends with `"` and is longer than one byte. Nothing else is interpreted.
2. Any rune with `text.IsNeutralized` (the UC-02 §3 control and format set) [Implemented]: unusable "contains a control or format character" (the message shows the sanitized text).
3. Windows rules (P-2), refused as unusable with the check named: a prefix `\\.\` or `\\?\` (also with `/`); a `:` anywhere except at index 1 after an ASCII letter; any segment ending in `.` or a space (except the segments `.` and `..` themselves, which cleaning resolves); any segment that is a reserved device name by **Go's own rule** (`internal/filepathlite` `isReservedName` [Evidence, QA-P5-10]): the part before the first `.`, with trailing spaces removed, is ASCII case-insensitively `CON`, `PRN`, `AUX`, `NUL`, `COM0`..`COM9`, `LPT0`..`LPT9`, `CONIN$` or `CONOUT$` (so `CON .txt` is refused). [Open question SQ-6] Microsoft's "Naming Files, Paths, and Namespaces" also reserves `COM` and `LPT` followed by a superscript one, two or three (U+00B9, U+00B2, U+00B3); the plan proposes adding them, which is a new refusal for the owner.
4. Resolve: `filepath.Abs` (relative to the current working directory; a drive-relative `C:foo` and a root-relative `\foo` are resolved by the system's own rules [Assumption A-8]) and `filepath.Clean`. UNC paths `\\server\share\...` are accepted [Assumption A-8; H-6 applies].

**Validation** (`validateFolder(abs, longest, goos)`, in this order, first failure ends the command with exit `1`, no report, nothing created):

| # | Check | Detail named in the message |
|---|---|---|
| 1 | `os.Lstat(abs)`: exists and is a directory, or a link or junction that `os.Stat` resolves to a directory [Open question SQ-5]; exists and is not a directory: refused | "is not a folder" |
| 2 | Missing: `os.Stat(filepath.Dir(abs))` must be a directory, else "create the parent folder first" (QA-S5-13) | spec message |
| 3 | Windows (`goos == "windows"`): `len(filepath.Join(abs, longest + ".repops-incomplete")) <= 220` in UTF-8 bytes (D-034(1), D-035), the **same expression** the copier uses (§5.5 step 1), so a drive root `C:\` or a UNC share root gives no double separator and the 220/221 boundary holds there too (QA-P5-11); `longest` is the selected name with the most UTF-8 bytes. The test uses a path-joining function for the target OS, so the Windows rule is testable on every OS (AC-08) | "too long for a copy of <name> on Windows (limit 220 bytes)" |
| 4 | Existing folder: create `abs/.repops-probe-<16 random hex>` with `O_CREATE|O_EXCL|O_WRONLY` (exclusive; never opens an existing entry or link), close, remove it with a **file-only** call (`windows.DeleteFile`, `unix.Unlink`). Missing folder: `os.Mkdir(abs)` (one level, exclusive), then a **directory-only** removal (`windows.RemoveDirectory`, `unix.Rmdir`; QA-P5-1 item 3), which fails if anything appeared | "cannot be written" |

The probe name is constant text plus random hex, so it is recognizable if a crash leaves it (spec §10). [Open question SQ-7] What the command says when the probe's own removal fails. The 220 constant is one named constant shared by the preventive check (here) and the copier's per-repository check (§5.6), with the boundary test of ADR-0006 (CI, AC-36).

**A signal wins over a validation result** (QA-P5-13): `ctx.Err()` is checked **before** a validation failure is reported, and again after validation succeeds; a signal that arrived during validation cancels with `4` even when a check then failed (D-060 OQ-1, spec §4.7, AC-13). Any probe already created is still removed before returning.

### 3.6 `.repops-incomplete` refusal (S-5, AC-37)

With "keep a local copy", any selected repository whose name ends with `.repops-incomplete` (ASCII case-insensitive) ends the command before the preview: one line per such repository (sanitized `owner/name`) with the spec intent, exit `1`, nothing created. [Assumption A-2] It runs right after the copy choice, before the folder prompt, so the user is not asked for a folder that cannot be used. With "delete completely" the repository is listed and deletable as any other.

### 3.7 Git check (S-5, ADR-0006 item 1, P-4, P-6) [Suggestion D-3]

With "keep a local copy" only, after the folder validation: `deps.Git.CheckGit(ctx)`. `ports.GitCheck` is a one-method interface implemented by the copier adapter (§5.2). `ErrGitMissing` or `*GitTooOldError`: "a local copy needs git 2.32 or later; install or update git, or choose delete completely; nothing was changed", exit `1`. An interrupt during it: cancel `4`; the context is checked **before** the check's error is mapped, so a `git --version` killed by the interrupt is never reported as "git missing" (exit `1`), and an interrupted check is not cached (QA-P5-13). With "delete completely" `CheckGit` is never called and no git process starts at any point of the run (the fake records it, AC-09).

### 3.8 Preview and warnings (S-6, S-7, BR-03, BR-05, BR-08, BR-12)

`renderDeletePreview(pv, folder, secrets)` builds the whole text in memory and writes it once (a crash while building prints nothing; a write error is exit `1`), standard output, ASCII copy, repository text through `text.Sanitize(text.Redact(...))` [Implemented helpers]. Draft layout (wording is DEV copy, final in slice 6):

```
Delete 5 repositories, after a local copy of each in:
  C:\backups\gh
Repositories (5):
  owner/alpha    private          [its forks are also deleted]
  owner/beta     public
  owner/gamma    private  fork
  owner/delta    public   archived
  owner/epsilon  private          [its forks are also deleted]

Local copy:
  1. Each copy is a bare clone of the git data (all branches and tags), not a folder of files.
  2. It does not include issues, pull requests or their references, releases, wiki, settings, Git LFS
     object contents or submodule contents, nor other git references such as notes or replacements.
  3. To restore a working copy: git clone <copy path> <new folder>. To re-publish it:
     git --git-dir=<copy path> push <new remote> --all, then the same with --tags.
  4. A repository is deleted only after its copy is verified; if its copy fails, it is not deleted.
Forks: GitHub also deletes the forks of a private repository that is not a fork (marked above).
```

With "delete completely" the BR-08 block is replaced by the one line "No local copy will be made." The BR-12 line and the marks appear only when at least one selected repository is private and not a fork. Visibility is the listed value, ASCII lower-cased and sanitized. Every name in full, one per line, no clipping (150 repositories, a 100-character name). Constants: `warnCopy[0..3]`, `warnForks`, `markForks`, `lineNoCopy`, all `const` or arrays of constants that the tests look up (AC-10, AC-32 review); none is built from GitHub data. The folder line is the validated absolute path, sanitized; it passed the control-character refusal, so sanitizing does not change it.

### 3.9 Confirmation (FR-23, BR-04, BR-05, S-8)

Prompt (constant format, built from the count only): "This action is permanent and cannot be undone by RepOps. Type 4 to delete 4 repositories: " (singular "Type 1 to delete 1 repository: "). The answer is checked only by `Preview.Confirm(line)` with the line exactly as typed [Implemented: number with Unicode surrounding white space accepted, leading zero, `+4`, `4.0`, non-ASCII digits refused, D-056 A-5, D-060]. Wrong, empty, `tooLong`, `endOfInput`, a signal before `Confirm`: cancel `4`, no re-prompt; `failed`: `1`. Then `runBatch` with nothing in between (§6).

Cancel message (standard error): "repops delete: cancelled; no repository or folder was changed". Every ending that does not start the batch discards input once more (UC-04 A-2) [Implemented in the shared helper].

### 3.10 Shared dialog helpers [Suggestion D-7]

[Evidence] `cancelled`, `terminalFailed` and `askConfirmation` in `visibilitypreview.go` hard-code the command name `visibility` and its messages. `dialog.go` holds the same functions parameterized by a small value `dialog{name, cancelMsg, terminalFailMsg}`; the visibility functions become one-line wrappers with today's text. Visibility tests run unchanged and are the evidence that its text and order did not change (slice 6). The prompt reader itself (`prompt.go`) is reused as is.

## 4. The Delete Operation

### 4.1 Package [Suggestion D-3]

`internal/core/deletion` implements `exec.Operation`, by analogy with `core/visibility` [Implemented]: imports `exec`, `plan`, `ports`, `model`; no adapter, no `cli`.

```go
func New(repos ports.RepositoryGateway, op plan.Operation) *Operation
// Kind() is op when op.Kind() is KindDelete or KindDeleteWithCopy; the unset operation otherwise,
// which exec.Execute refuses before any request. Never a deletion built from an empty or unset choice.
func (o *Operation) Read(ctx, access, r) (ports.RepoState, error)
func (o *Operation) Change(ctx, access, r) (exec.ChangeStatus, error)
func (o *Operation) CheckState(ctx, access, r) (exec.StateResult, error)
```

### 4.2 Port, typed errors, Step value (P-11) [Suggestion D-2]

```go
// added to ports.RepositoryGateway
DeleteRepository(ctx context.Context, access Secret, owner, name string) (RepositoryDeletion, error)
GetRepositoryByID(ctx context.Context, access Secret, id int64) (RepoState, error)
type RepositoryDeletion struct{ Status int } // a 2xx; the body is not read beyond the cap
```

| Response | `DeleteRepository` | `GetRepositoryByID` | Classified by [Implemented] |
|---|---|---|---|
| context done | `ctx.Err()` unwrapped | same | `exec.aborted` / not reached on detached contexts |
| 2xx | `RepositoryDeletion{Status}`, nil | 200: parsed `RepoState` (same parser as `GetRepository`) | `Operation.Change` / `CheckState` |
| 3xx | `*UnexpectedError{Status}`, `Redirect()` true, never followed; the `Location` target gets no request | same | "changed since preview" / `unknown` |
| 401 | `ports.ErrRejected` | same | `directStop` |
| rate limit | `*RateLimitError` (`classifyCommon`) | same | `directStop` |
| other 403 | `*ForbiddenError{SSO, Detail}` | same | SSO stop; else one `GET /user` probe needing `repo` and `delete_repo` (`b.scopes()`) |
| 404, 409, 422, other 4xx, 5xx, body over cap, malformed `GET` body | `*UnexpectedError{Status, Detail}` (Detail = GitHub's `message`, redacted, sanitized, bounded) | same | 404 "repository not found"; other 4xx "refused by GitHub"; 5xx state check |
| transport failure | `*NetworkError{Step, Timeout, NotSent}`; `NotSent` true only if `GotConn` never fired or the allowlist blocked it (the existing `sendChange` [Implemented]) | `*NetworkError` (`NotSent` irrelevant for a read) | `NotSent` "network error" no state check; else state check |
| owner or name not a single segment | `*NetworkError{NotSent: true}`, no request | n/a | "network error", never `unknown` (S-13) |
| `id <= 0` | n/a | `*UnexpectedError{Status 0}`, no request | `unknown` (only reachable by a programming error) |

`DELETE` has **no body** (`http.NoBody`, `ContentLength` 0) and no `Idempotency-Key` or `X-Idempotency-Key` header; it carries the same `Authorization`, `Accept`, `X-GitHub-Api-Version` and `User-Agent` headers as the other requests [Implemented pattern]. New `Step` value `StepRepositoryDelete` ("repository deletion"); both state-check reads use `StepRepositoryRead` (UC-04 A-6). [Evidence, corrected in revision 2, QA-P5-9] `Step.String()` has a default, and `TestRepositorySteps` (`internal/core/ports/repository_test.go`) enumerates the repository steps and checks they are unique and positive; the new value is added to that test.

**Compile impact (QA-P5-9).** Two test implementers of `ports.RepositoryGateway` do not embed the interface and must gain the two methods in slice 1 (mechanical edits in UC-04 test files): `split` in `internal/adapters/github/visibility_stub_test.go` and `harnessRepository` in `internal/cli/visibilityharness_test.go`. `ctxSpy` embeds the interface and needs nothing.

### 4.3 Read (S-13, AC-21)

`GetRepository(ctx, access, r.Owner, r.Name)`, returned unwrapped on error (an interrupt is `context.Canceled` itself, QA-V93). Then the UC-04 S-7 visibility rule: `visibility` must be `public` or `private` (ASCII case-insensitive) and agree with a present `private`; otherwise `Visibility` is cleared, which `exec.compare` treats as incomplete ("revalidation could not be completed", nothing copied or deleted). [Assumption A-4] The 15-line rule is duplicated in `core/deletion` with the same test table rather than exported from `core/visibility` (no edit there).

### 4.4 Change (S-14, AC-18)

`DeleteRepository(ctx, access, r.Owner, r.Name)` on the executor's detached context [Implemented: `exec.change`]. `ChangeAccepted, nil` **only** for `Status == 204`; any other 2xx (200, 202) returns `0, nil`, which `exec.change` routes to the state check with "unexpected response". Errors are returned as the adapter gave them. No archived exception: `exec.changeForbidden` checks the archived text only for a visibility change [Implemented].

### 4.5 CheckState: OQ-4 option (d) [AD D-064]

One call from `exec.checkState`, at most two reads, neither a retry, both on the detached context `exec` gives (one 30 s deadline for both, [Assumption A-3]):

```
read1 := GetRepositoryByID(ctx, access, r.ID)
  err is *UnexpectedError 404     -> go to read 2
  err (anything else)             -> return StateResult{}, err      // exec: 401/rate/SSO stop; other 403 probe;
                                                                    // else unknown (3xx, 5xx, timeout, unreadable)
  200 and state.ID == r.ID        -> return {StateNotApplied, EvidenceID: r.ID}, nil   // whatever its name; no read 2
  200 otherwise (other or no id)  -> return {EvidenceID: state.ID}, nil                // exec: unknown
read2 := GetRepository(ctx, access, r.Owner, r.Name)   // documented read, confirmed name
  err is *UnexpectedError 404     -> return {StateApplied, EvidenceID: r.ID}, nil      // both 404: succeeded
  err (anything else)             -> return StateResult{}, err      // 401/rate/SSO stop (AC-19 (v)); 301, 500: unknown
  200                             -> return StateResult{}, nil                          // exec: unknown
```

[Evidence] With this, `exec.checkState` produces exactly the spec §4.11 table: `succeeded` only for both 404; `failed` "change not applied" (detail naming the original failure) only for a 200 by identifier with the confirmed `id`; `unknown` "verify on GitHub" otherwise; a stop cause from either read stops the batch with `unknown` (D-054 OQ-3). `EvidenceID` is the identifier queried for "applied" (UC-06 plan §4.3); the result is not "by name alone", because read 1 is by identifier. The undocumented-endpoint disclosure stays in the spec §10.

### 4.6 Allowlist (S-13, AC-20)

Exactly two additions, both on the API host, no query, fragment, user info or `RawPath`:

- `repoPattern.matches` accepts `DELETE` besides `GET` and `PATCH` on `/repos/{owner}/{repo}` with `validSegment` [Implemented] for both segments.
- New `idPattern`: `GET` on `/repositories/{id}`, `id` matching `[1-9][0-9]{0,18}` and parsing as a positive `int64` (so `0`, `-1`, `012`, `1/2`, letters, `%2f` are refused before a connection).

`allowed` stays at four exact entries, so `TestProductionClientConfiguration` and the length assertion pass unchanged. **Existing assertions that change, deliberately** (the requirement changed by S-13, not a weakened test): the `DELETE https://api.github.com/repos/o/r` rows of `TestAllowlistRefusesEverythingElse` (`client_test.go`), the allowlist test in `allowlist_repos_test.go`, and the `DELETE /repos/octo-user/alpha` row of `TestProductionClientRefusesWritesElsewhereBeforeAnyConnection` (`transport_patch_test.go`). Each is replaced by rows that keep `DELETE` refused on every other path and host (`/repos/o`, `/repos/o/r/x`, `/user`, `/repositories/1`, the auth host), a lower-case `delete` method row (as `get` and `patch` rows exist), identifier rows for `GET /repositories/` (`0`, `-1`, `01`, `+1`, `1/2`, `9223372036854775808`, a trailing `/`), and positive rows for the valid forms (QA plan review §4.2). QA can compare the before and after rows in the slice diff.

## 5. The Real `LocalCopier` (`internal/adapters/gitcopy`)

### 5.1 Construction and test reach (P-12) [Suggestion D-6]

Revision 2 replaces the revision 1 text, which could not be built: a separate package cannot set unexported fields (QA-P5-3). The mechanism, rewritten as QA suggests [Suggestion D-6 (a)], uses Go's `internal` package rule: a package under `.../gitcopy/internal/` can be imported only by packages rooted at `.../gitcopy/` [Evidence: Go specification of internal packages, enforced by the compiler].

**Three packages:**

```go
// internal/adapters/gitcopy/internal/copier  (implementation; importable only under internal/adapters/gitcopy/)
type Options struct {
    ScopeBase    string             // URL prefix of the scoped header and the clone URL; production "https://github.com/"
    CAFile       string             // PEM file trusted via http.sslCAInfo (+ http.schannelUseSSLCAInfo on Windows); production ""
    OnStart      func(pid int)      // called after each git process starts (and is in its job/group); production nil
    CancelDelay  time.Duration      // delays RepOps' own termination after the parent context is done (AC-22 external-kill
                                    // cases); production 0
    LowSpeedTime time.Duration      // http.lowSpeedTime; production 300 s (D-5); tests a few seconds
}
func Production() Options
func New(o Options) *Copier          // implements ports.LocalCopier and ports.GitCheck

// internal/adapters/gitcopy  (production package; the only one cmd/repops imports)
type Copier = copier.Copier          // alias, so callers can hold the value without importing the internal package
func New() *Copier                   // copier.New(copier.Production()); no other exported identifier

// internal/adapters/gitcopy/gitcopytest  (test support; may import gitcopy/internal/copier because it is under gitcopy/)
type Options struct { ScopeBase, CAFile string; OnStart func(pid int); CancelDelay, LowSpeedTime time.Duration }
func New(o Options) (*gitcopy.Copier, error)   // refuses an empty ScopeBase or CAFile, so it can never build a
                                                // copier with production trust settings by accident
type Server struct { ... }                     // the local TLS git http-backend of §9.3, standard library only
func NewServer(root string, opts ServerOptions) (*Server, error)  // no "testing" import: the harness runs outside go test
func (s *Server) URL() string; CAFile() string; Token() string; Requests() []Request; Close() error
// plus the scripted modes of §9.3 (status, close, throttle, block/release, mutation hook) as ServerOptions fields
```

**Exported surface, exactly** (what the QA-A15 amendment names): from `gitcopy/internal/copier`, `Options` (the five fields above), `Production`, `New`, `Copier` and its methods; from `gitcopy`, the `Copier` alias and `New()`; from `gitcopytest`, `Options` (the same five fields), `New`, `Server`, `ServerOptions`, `NewServer`, `Request` and the `Server` methods. Nothing else is exported, and no exported identifier of `gitcopy` reaches a non-production option.

**What the `cli` tests use** (QA-P5-3 list): `ScopeBase` and `CAFile` (point at the local server); `OnStart` (AC-28 "no git process of the run remains", AC-29 survivor observation, cleanup of survivors); `LowSpeedTime` (short stall for the throttled scenarios and the harness, QA-P5-6); `CancelDelay` is used only by the copier's own tests (AC-22) and stays in the options so one struct serves both.

**Guards:**

1. An **import-guard test** (a `_test.go` file in the module, standard library `go/parser` and `filepath.WalkDir`, as `report_test.go` and `visibility_test.go` already parse Go files [Implemented pattern]): it parses the imports of every non-`_test.go` Go file of the module (skipping `spikes/` and any folder with its own `go.mod`, and `testdata`) and fails if any file outside `internal/adapters/gitcopy/gitcopytest/` imports `.../gitcopytest`, or any file outside `internal/adapters/gitcopy/` imports `.../gitcopy/internal/...` (the compiler already refuses the second; the test documents it). It needs no `go` tool at test time.
2. The **production-constructor test**: `gitcopy.New()` builds a copier whose recorded git environment (through a test-only `Options` copy, in the `copier` package's own tests) has the header scoped to `http.https://github.com/.extraHeader`, no `http.sslCAInfo`, no `http.schannelUseSSLCAInfo`, no unscoped `http.extraHeader`, `http.lowSpeedTime=300`; and `copier.Production()` equals those values field by field.
3. **Review command** recorded in each slice's evidence: `go list -deps ./cmd/repops` shows neither `gitcopytest` nor any test-only package.

`cmd/repops` passes one `gitcopy.New()` value as `Deps.Copier` and `Deps.Git` (as one GitHub client serves `Gateway` and `Repositories`). The QA-A15 amendment text for the owner is in SQ-3 (§14).

### 5.2 Git resolution and the version check (ADR-0006 item 1, P-6)

`CheckGit(ctx)`: once per `Copier` (a mutex-guarded cached result, retried after a failure): `exec.LookPath("git")`; refused (`ErrGitMissing`) on any error, including `exec.ErrDot`, and when the result is not absolute [Evidence, corrected in revision 2, QA-P5-5 / QA E3: with only a `git.exe` in the working folder, `LookPath` returns `ErrDot` when `NoDefaultCurrentDirectoryInExePath` is unset and "executable file not found" when it is set; both are refused]; on Windows the resolved file's extension must be `.exe`, compared ASCII case-insensitively (`LookPath` can return `.EXE`, QA-P5-16) [Assumption A-8]. The context is checked before an error is mapped; an interrupted check is reported as interrupted and not cached (QA-P5-13). Then `git --version` with the full isolation (§5.3), from an empty working folder in the operating system's temporary location, with a 30 s timeout; parse `^git version (\d+)\.(\d+)` (the PoC-3 parser); below 2.32: `*GitTooOldError{Found}`. The isolation folders are removed when the check ends (AC-09 asserts that they were under `os.TempDir()` and no longer exist). `Copy` and `CheckReferences` call the same cached check first; a failure there is `CopyUnclassified` / `RefsUnclassified` "git could not be run" (never verified, never deleted). The resolved absolute path is the only `git` the copier ever starts.

### 5.3 Isolation (ADR-0006 item 3, D-029, D-030, D-035, spec §4.10 items 9..11)

One function builds the environment for every git process, from the PoC-3 design [Evidence: `spikes/poc3-local-copy/gitenv.go`], with these differences: the allowlist is applied to `os.Environ()` (proxy variables kept, every `GIT_*`, trace and askpass variable dropped); added `LC_ALL=C`, `LANGUAGE=` (D-035) after the allowlist so they win; `GIT_CONFIG_NOSYSTEM=1`; a fresh isolation folder `I = os.MkdirTemp("", "repops-git-")` per git process, removed (recursively, it is RepOps' own folder in the operating system's temporary location) after the process ends, holding three entries: `I/global` an empty file used as `GIT_CONFIG_GLOBAL`, `I/home` an empty folder used as `HOME` (and `I/home/xdg` as `XDG_CONFIG_HOME`), and `I/work` an **empty** folder used as the working directory (spec §4.10 item 11, QA-P5-12); `GIT_CEILING_DIRECTORIES=I`, so git's repository discovery starting in `I/work` stops at `I` and never reaches a folder above it; `GIT_ALLOW_PROTOCOL=https`; `GIT_TERMINAL_PROMPT=0`; `GCM_INTERACTIVE=never`; standard input empty (`cmd.Stdin = nil`). Settings by `GIT_CONFIG_COUNT`, in this order: `credential.helper=` (empty), `core.askPass=` (empty), `http.followRedirects=false`, on Windows `core.longpaths=true` and `http.sslBackend=schannel`, the stall settings of §5.4 [Suggestion D-5], and **only for network commands** (`clone`, `ls-remote`) `http.<scopeBase>.extraHeader=Authorization: Basic <base64("x-access-token:" + token)>`. Local commands (`--version`, `for-each-ref`) get no token. No `safe.directory`, no `fetch.fsckObjects` or `transfer.fsckObjects` (S-12, P-7). Tests add, only through `Options.CAFile` (§5.1, never set in production), `http.sslCAInfo=<test CA>` and on Windows `http.schannelUseSSLCAInfo=true`, without `http.schannelCheckRevoke` [Evidence: ADR-0006 outcome (d); re-observed by QA with git 2.54, plan review E1].

**Proxies in tests (QA-P5-14).** The production copier reads `os.Environ()` and keeps `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `NO_PROXY` and their lower-case forms. Real-git tests set each of the eight to empty with `t.Setenv` and set `NO_PROXY` and `no_proxy` to `127.0.0.1,localhost`, so loopback traffic never goes to a proxy (these tests are not parallel); the harness and child processes start with the same values in their environment. A unit test of the environment builder keeps proving that production passes the proxy variables through.

### 5.4 Process mechanics (S-11 items 6..8, P-5) [Suggestion D-4, D-5]

| Concern | Windows | Linux, macOS |
|---|---|---|
| Start | `CREATE_NO_WINDOW` (git gets its own hidden console, so console Ctrl+C, Ctrl+Break and close events of the user's console do not reach it [Hypothesis H-4, checked in step zero and observed in AC-28]); `CREATE_SUSPENDED`, assigned to a new job object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` before its thread is resumed, so every helper (`git-remote-https`) starts inside the job; the job handle is created **not inheritable** | `Setpgid: true` (own process group); on Linux also `Pdeathsig: SIGKILL` for the direct child, started from a goroutine that holds `runtime.LockOSThread` until `Wait` returns (QA-P5-7: the signal follows the creating **thread**, go.dev/issue/27505) |
| Terminate the tree (interrupt, own timeout, crash recovery) | `TerminateJobObject`; the job handle is closed after `Wait` | `kill(-pgid, SIGKILL)` |
| RepOps killed or window closed | the job handle closes with the process, the system ends every process of the job [Evidence, QA E2 with `cmd`/`ping`, not yet with git: step zero Z-1] | the group survives a SIGKILL of RepOps except the direct child on Linux (`Pdeathsig`); macOS has no equivalent; spec §10 limitation |

[Evidence] Go's `os.StartProcess` on Windows closes the primary thread handle (`syscall/exec_windows.go`), so the resume needs the thread found by `CreateToolhelp32Snapshot(TH32CS_SNAPTHREAD)` and `OpenThread`/`ResumeThread` (documented APIs, all in `golang.org/x/sys/windows`). QA observed the sequence end a `cmd`/`ping` tree in about 3 ms (plan review E2); step zero verifies it with git. If it fails, the fallback is assignment right after `Start` (a race window while git starts its first helper) plus `taskkill /T /F` as PoC-3 did, which D-4 presents.

**Failure paths after `Start`** (QA-P5-16, QA-P5-5 Z-1e): if the job creation, the assignment, the thread resume, a pipe or the `OnStart` call fails, the runner terminates the process (the job, or the process itself if it is not yet in one) and waits for it; the result is `CopyUnclassified` / `RefsUnclassified` (never verified, never deleted), with the temporary folder reported when it exists. [Hypothesis, Z-1b] If RepOps itself runs inside a job that forbids breakaway, nested jobs (Windows 8 and later) still allow the assignment.

`exec.CommandContext` is not used for the kill: the runner selects on the parent `ctx` and its own timer, so it knows which one ended the process (§5.7). `cmd.WaitDelay` 10 s bounds the pipe copies after a kill.

**Output capture (QA-P5-2, blocking).** Standard **error** is captured into a buffer capped at 1 MiB that keeps the last bytes; it is used only for the classification and the detail. Standard **output** of `ls-remote` and `for-each-ref` is read **completely** into memory up to a hard cap of 64 MiB [Suggestion D-5] (about 900,000 references at about 70 bytes per line); exceeding the cap is a **failure** (`CopyUnclassified` / `RefsUnclassified`, detail "reference list too large"), never a truncation. `clone` and `--version` standard output is capped at 1 MiB (it is not compared).

**Stall and time limits** [Suggestion D-5]: `clone` and `ls-remote` run with git's own low-speed abort, `http.lowSpeedLimit=1` and `http.lowSpeedTime=300` (less than 1 byte per second for 300 s fails as a network error; no total limit on a clone, S-11 item 8); the value comes from `Options.LowSpeedTime` so tests use a few seconds (QA-P5-6 item 2). `ls-remote` also has a 120 s overall timeout, `for-each-ref` 60 s, `--version` 30 s. A timeout of RepOps' own is never "interrupted" (only the parent context counts, §5.7). Its class (QA-P5-6 item 1), all failing closed: an `ls-remote` timeout is a network error ("network error: timed out"); a `for-each-ref` timeout is unclassified ("unclassified git failure: timed out"); a `--version` timeout is "git could not be run" (`ErrGitMissing` at the git check, unclassified at copy time). [Hypothesis] git's curl reports the stall as `RPC failed; curl 28 ... Operation too slow` or `Operation timed out`, which the network patterns match; step zero records the real text.

**Quiet period limitation** [Hypothesis, QA-P5-6 item 3]: with `--quiet` and standard error not a terminal, git asks for no progress, so during the server's pack preparation only server keepalive packets flow (git's `uploadpack.keepAlive`, default 5 s, for `git http-backend`). Whether GitHub sends keepalives over smart HTTP is unknown. If it does not, a very large repository whose pack preparation exceeds `lowSpeedTime` fails as a network error every time: fail closed (not deleted), but that repository could never be deleted with a copy. Observed against `git http-backend` in Z-5b; recorded in §17.

### 5.5 Copy algorithm (spec §4.9, §4.10; ADR-0006 items 2, 4, 6)

For one repository (`dest` is the validated absolute folder the executor passes, `name` the confirmed name):

1. **Name pre-checks, nothing touched:** owner and name are single valid segments (`validSegment` rule) else `PreCheckInvalidName`; name ends with `.repops-incomplete` (ASCII case-insensitive) → `PreCheckInvalidName`; on Windows a reserved device name by the same Go-aligned rule as §3.5 rule 3 (with or without extension, any case; a repository name cannot contain a space, `$` or a superscript, so only the ASCII names can match) or a name ending in `.` → `PreCheckInvalidName`; `temp = filepath.Join(dest, name+".repops-incomplete")`, `target = filepath.Join(dest, name)`; each must have `filepath.Dir(...) == dest` after `filepath.Clean`, else `PreCheckOutsideDestination`; on Windows `len(temp) > 220` bytes → `PreCheckPathTooLong` (the same `filepath.Join` expression as §3.5 check 3, QA-P5-11).
2. **Destination:** `os.Lstat(dest)`; missing → `os.Mkdir(dest)` (last level only, S-10); a creation failure is `CopyLocalError` with its sanitized text and no folder.
3. **Entry pre-checks, by an allowlist of entry types** (QA-P5-8): for each of `temp` and `target`, `os.Lstat`; only two types are recognized: a **regular file** (`Mode().Type() == 0`) and a **plain directory** (`Mode().Type() == fs.ModeDir`, no other type bit). Everything else (a symbolic link; a junction, which Go 1.27 reports as `ModeIrregular` with `IsDir()` false [Evidence, QA E3]; any other reparse point such as a cloud placeholder; a device, pipe or socket) → `PreCheckOutsideDestination`, never followed, never announced. The type is decided **before** any `onTempFolder` call (QA-P5-8 item 2). Then, first match wins:
   - `temp` is a plain directory → `onTempFolder(temp)` and `PreCheckTempExists` with `TempFolder: temp` (QA-V88 residual), never touched;
   - `temp` is a regular file → `PreCheckTargetNotEmpty` ("target folder is not empty"), as the spec §4.9 row for a file as the temporary entry says (QA-P5-8 item 1), not announced (it is not a folder of RepOps);
   - `target` is a regular file or a non-empty plain directory → `PreCheckTargetNotEmpty`;
   - `target` is an empty plain directory or missing, and `temp` is missing → continue.

   None of these starts git or creates anything. The decision is robust to `GODEBUG=winsymlink=0` (which reclassifies junctions as `ModeSymlink`, still not allowlisted).
4. **Create the temporary folder:** `onTempFolder(temp)`, then `os.Mkdir(temp)` (exclusive; fails on any existing entry, including a link created in the meantime). A failure: `CopyLocalError`, `TempFolder` set only if `Lstat` shows a directory created by this call [Assumption A-9].
5. **Clone:** `git clone --bare --quiet -- https://github.com/<owner>/<name>.git <temp>` into the empty folder (git accepts an existing empty directory [Hypothesis, step zero]). The URL is built from the confirmed snapshot's owner and name only (with `Options.ScopeBase` in tests).
6. **Verify, fail closed** (QA-P5-2, blocking): run `ls-remote --heads --tags -- <url>` and `--git-dir=<temp> for-each-ref --format=%(objectname) %(refname) refs/heads refs/tags`. Both must **exit 0** (and the parent context must not be done, §5.7) before anything is compared; otherwise the exit is classified (§5.8). Both standard outputs are read **completely** (§5.4: over the 64 MiB cap is a failure, never a truncation). Then `parseRefList(out, sep)` with a **strict grammar**, the PoC-3 `parseRefs`/`diffRefs` being only the starting point:
   - lines are split on `\n`; one final empty line is allowed; a single `\r` as the last byte of a line is removed (in case a git build writes CRLF; step zero Z-6 records what 2.54 writes); no other trimming;
   - every other line must be exactly `<oid><sep><refname>`, where `<sep>` is a TAB for `ls-remote` and one space for `for-each-ref` (the RepOps format string);
   - `<oid>` is 40 lower-case hex characters (SHA-1) or 64 (SHA-256); every line of **both** lists uses the **same** length;
   - `<refname>` starts with `refs/heads/` or `refs/tags/` and contains no TAB, space, control character or NUL;
   - on the `ls-remote` side only, a line whose refname ends with `^{}` (a peeled tag) is skipped after it passed the format check; `HEAD` cannot appear (the command lists heads and tags only), so a `HEAD` line is malformed;
   - **any** other line, an empty refname, a **duplicate** refname, or mixed hash lengths makes the result `CopyUnclassified` with detail "unexpected reference list" (never skipped, never a match).

   The two maps are then compared as bytes, name to object ID, in both directions. Different: `CopyMismatch` with a sanitized summary ("missing locally: refs/heads/x", at most 5 names, then a count). Empty repository: both lists empty is a match (H-5, AC-15 `epsilon`; residual risk QA-P5-17, Q-6).
7. **Rename, the last failable step, never replacing anything** (QA-P5-1, blocking): check the context (§5.7); then `os.Lstat(target)` once more, because the clone may have taken minutes and the target may have changed:

   | Target right before the rename | Action |
   |---|---|
   | missing | no-replace rename `temp` → `target` |
   | a plain empty directory (`Mode().Type() == fs.ModeDir`, no link or reparse point, no entry inside) | **directory-only** removal (`windows.RemoveDirectory`; `unix.Rmdir`), which fails if anything appeared; then the no-replace rename |
   | anything else: a regular file, a link, a junction, any reparse point, a non-empty directory, an entry whose type changed, or an `Lstat` error other than "not found" | `CopyLocalError` "target changed during the copy" (detail text), with `TempFolder: temp`; **no rename, nothing removed** |

   **No-replace rename** (one function per OS, file `rename_*.go`): Windows `windows.MoveFileEx(temp, target, 0)` (no `MOVEFILE_REPLACE_EXISTING`), which refuses an existing file and keeps its content and moves the folder when the target is missing [Evidence, QA E4; `os.Rename` is **not** used: it calls `MoveFileEx` with `MOVEFILE_REPLACE_EXISTING` and replaced a user's file in QA's experiment]; Linux `unix.Renameat2(AT_FDCWD, temp, AT_FDCWD, target, RENAME_NOREPLACE)`, and only when the file system answers `EINVAL` or `ENOSYS` (no support) `os.Rename`, which `rename(2)` refuses for an existing file (`ENOTDIR`) or non-empty directory (`ENOTEMPTY`); macOS `unix.RenamexNp(temp, target, RENAME_EXCL)` [Hypothesis: present in `golang.org/x/sys/unix` for darwin, checked in slice 5; if absent, `os.Rename` with the same note]; other systems `os.Rename`. **Accepted risk on Unix fallbacks only:** a concurrent same-user process that creates an empty directory at `target` between the re-check and the fallback `rename(2)` has it replaced by the copy; nothing with content can be replaced; same-user processes are outside the ADR-0004 threat model. A rename failure is `CopyLocalError` with `TempFolder`, nothing removed.

   On success return `{CopyVerified, CopyPath: target}` at once. Nothing after the rename can fail (QA-S5-16, AC-22, SQ-8).

Every non-verified result after step 4 sets `TempFolder: temp` when `os.Lstat(temp)` shows it still exists (QA-V88 residual). A verified result has `CopyPath == target` (absolute, because `dest` is absolute and validated), no `TempFolder`, no `PreCheck` (QA-V86, QA-V87); a contract test asserts all four, and `filepath.IsAbs`.

### 5.6 Reference check (spec §4.9, ADR-0006 item 5)

`CheckReferences(ctx, access, r, copyPath)`: `copyPath` must equal `filepath.Join(dir, r.Name)` for a clean absolute path and be a directory that is not a link, else `RefsLocalError` (defense in depth); then the same `ls-remote` and `for-each-ref` (on `copyPath`) comparison with the same rules as §5.5 step 6 (exit 0 of both, complete standard output, strict grammar, same hash length): equal → `RefsMatch`; different → `RefsDiffer`; a malformed or duplicate line, mixed hash lengths or a list over the cap → `RefsUnclassified` (never `RefsMatch`); git failures classified as §5.8 into the `Refs*` values. It never writes to the copy.

### 5.7 The interrupted rule (S-11 item 4, QA-S5-6)

The runner returns how the process ended and whether the **parent** context was done when `Wait` returned. Rule, applied after every git process of `Copy` and `CheckReferences`:

- parent context done when the process ended (whatever ended it: RepOps' termination, a console event, an external kill, or even a normal exit) → `CopyInterrupted` (with `TempFolder`) / `RefsInterrupted`; never network, local or unclassified [Assumption A-1 for the normal-exit case].
- parent context not done → ADR-0006 item 7 classification of the exit (a kill RepOps did not request is unclassified, D-036); a kill caused by RepOps' own timeout gets the class of §5.4 (network for `ls-remote`, unclassified for `for-each-ref`, "git could not be run" for `--version`).
- the context is also checked before step 4 and before the rename (step 7): done → interrupted with the folder, no rename. A pre-check or rename failure that happened before the context was seen as done keeps its own status (spec §4.10 item 4).

### 5.8 Classifier (ADR-0006 item 7, D-036, D-037)

A versioned pattern table in `classify.go` [Evidence: ADR-0006 7b; PoC-3 `isAuthFailure`]: lines starting with `remote:` are dropped before matching and kept for the detail; 401 patterns (`could not read Username for`, `terminal prompts disabled`, `Authentication failed`, `returned error: 401`); 403 (`returned error: 403`, `RPC failed; HTTP 403`); both 401 and 403 → unclassified; not found (`repository '...' not found`); local (`No space left on device`, `Filename too long`, `Permission denied`/`unable to create`/`could not create` with a path under `temp` or `dest`, `'$GIT_DIR' too big`; the path comparison is made after normalizing both sides to forward slashes and, on Windows, ASCII case-folding, because git prints Windows paths as `C:/...` (QA-P5-16)); network (`Could not resolve host`, `Failed to connect`, `Connection timed out`, `Operation timed out`, `Operation too slow`, `SSL`, `schannel`, `RPC failed` without an HTTP status, `early EOF`, `the remote end hung up unexpectedly` without a status); anything else, no stderr, a crash or an unexpected exit code → unclassified. The detail text is the last 3 non-empty stderr lines, redacted with every form of the access token and sanitized (`text.SafeText`) before it leaves the adapter; `exec` and `cli` redact and sanitize again [Implemented]. The 403 probes stay in the executor [Implemented: `gitForbidden`]. Every pattern test records `git --version` in its log (D-036 safeguard 3).

## 6. The `runBatch` Call Site (spec §4.8; UC-06 plan §3; slice 6 validation section 10 item 1)

```go
op := deletion.New(deps.Repositories, chosen)       // chosen: plan.Delete() or plan.DeleteWithCopy(abs), built
var copier ports.LocalCopier                         // before the preview; Kind() == conf.Operation()
if chosen.Kind() == plan.KindDeleteWithCopy { copier = deps.Copier }
pv := plan.NewPreview(op.Kind(), r.Set.Items())
conf, code, ok := previewDelete(ctx, p, pv, abs, secrets, stderr)
if !ok { return code }
return batch(ctx, stdout, stderr, conf, batchConfig{
    Operation: op, Copier: copier, Gateway: deps.Gateway, Store: deps.Store,
    Session: r.Session,             // the guard's, or the one requestDeletePermission returned
    EarlierAccess: r.EarlierAccess, // the replaced access token, or empty
    GOOS: deps.GOOS,
})
```

- `Confirm` is the only source of `conf`; `runDelete` never calls `exec.Execute` (`runBatch` stays its only caller; AC-32 grep).
- `OnCredentials` is set inside `runBatch` [Implemented]. UC-05 adds no refresh of its own; the pre-execution check runs inside `Execute` (UC-06 §4.2), including after a long stay at a prompt.
- [Implemented] `exec.Execute` refuses a `Kind()` mismatch (including the folder) and delete-with-copy without a copier; both are tested again through the `batch` seam with the real operation (AC-17).
- AC-17 test: the `batch` seam records the configuration once, after an accepted `Confirm`; after an upgrade `Session` is the upgraded one and `EarlierAccess` the guard's token (not empty, not equal to the new one); without one, the guard's session and empty; `GOOS` equals a non-default `Deps.GOOS`; `Copier` is the injected copier with a copy and nil without; never called on any cancel.

## 7. The UC-06 Amendments of D-064

1. **Re-publish form** (UC-06 §4.12 item 4, BR-08 amended, OQ-9 (a)) [Suggestion D-9]: `restoreCommands` becomes `git clone Q NEW_FOLDER`, `git Q2 push NEW_REMOTE_URL --all`, `git Q2 push NEW_REMOTE_URL --tags`, where `Q2` is one quoted token around `--git-dir=` plus the path (for example `"--git-dir=C:\a b"`, `'--git-dir=/a b'`), or the unquoted placeholder `--git-dir=COPY_PATH`. Corrected in revision 2 (QA-P5-4): the token is **not** passed to `quotePath` (its absolute-path check would refuse `--git-dir=...` and always give the placeholder). The quoting decision is made on the **path**, exactly as today [Implemented: absolute, unchanged by redaction and sanitizing, the Windows `"` and trailing-backslash rules, the `$`, backtick, `%` and smart-quote routing between double and PowerShell single quotes]; the emitted token is the chosen quote kind applied to `--git-dir=` plus the path (single quotes inside the path doubled or escaped as `quotePath` does). The prefix adds only `-` and `=`, which none of the shells treats specially inside quotes [Evidence, QA E5: `"--git-dir=<path with a space>"` pushed under `safe.bareRepository=explicit` in PowerShell 7, Windows PowerShell 5.1 and cmd]. The restore line is unchanged.
2. **Next steps** (UC-06 §6): "local copy failed" gains "checking its content before removing it"; "change not applied" gains "for a deletion, keep the local copy until you have verified the deletion on GitHub". The text is the amended UC-06 §6 table, word for word. [Evidence] `ReasonNotApplied` is produced only for a deletion (`exec.checkState`), so the line needs no operation kind.
3. **Tests:** `restore_test.go` and the real-shell tests (`restoreshell_test.go`: PowerShell 7, Windows PowerShell 5.1 when present, cmd for the double-quoted form, `sh` for the POSIX form, with the native argv helper that prints each argument in base64 [Implemented]) are updated to the new form; each argument must equal `--git-dir=` plus the path byte for byte, for every code point of UC-06 plan §7.1. `report_test.go` assertions of the two next-step lines are updated to the amended text (a requirement change by D-064, not a weakened test). AC-15 then runs the two re-publish lines for real against a throwaway bare remote with and without `safe.bareRepository=explicit` (slice 7).

These are UC-06 changes inside #14 [AD D-064]; they ship as their own small slice (slice 3) so QA can validate them against UC-06 AC-19 separately.

## 8. Exit Codes and Signals (spec §5, D-060 OQ-1)

| Scenario | Code | Where |
|---|---|---|
| Help | `0` | `cli.run` |
| After confirmation: UC-06 classes | `0`, `3`, `1` | `runBatch`; never `4` |
| Wrong, declined or empty confirmation; empty choice or folder; `tooLong` at the folder or confirmation; end of input at any prompt; Esc/Ctrl+C key in the view | `4` | §3 |
| Upgrade denied, abandoned, expired, interrupted while waiting | `4` | `requestDeletePermission` [Implemented] |
| Signal at any prompt, during the preview output, the folder validation or the git check; interrupt after the upgrade's write (S-3) | `4` | `ask` → `interrupted`, explicit `ctx.Err()` checks of §3 |
| Not a terminal; no connection; missing `repo`; other upgrade failures; listing failure; interrupt during the listing (D-046); unusable folder; `.repops-incomplete` name with a copy; git missing or too old; terminal read or write error; preview write error; crash before confirmation | `1` | §3 |
| Invalid invocation | `2` | `cli.run` |

One signal path (`SignalContext`) for everything before the confirmation, as UC-04. `cmd/repops` remains the only caller of `os.Exit`.

## 9. Test Levels and Infrastructure

### 9.1 Offline (fakes)

The UC-02/UC-04 fakes (gateway, store, scripted `ports.RepositoryGateway` extended with the two methods, fixed time zone, sentinel secrets), `testfakes/gitcheck.go`, `execfake.Copier` for the paths that do not need git, the production selection step on its own private reader (UC-04 plan §9.1 point 1) or the test-only selection step under `synctest` (point 2). The real `exec.Execute` and the real delete operation in every dispatch test. Fixture `F5` of the spec.

### 9.2 Offline (stub)

The UC-04 TLS stub pattern [Implemented: `visibility_stub_test.go`, `transport_test.go`]: the production constructor (`newClient`) with only the test root certificate added to the transport `newTransport` produced, a stub that offers `h2`, `ConnState` counting, hijack-and-close after reading the request. Extended to `DeleteRepository` and `GetRepositoryByID` (AC-20: HTTP/1.1 negotiated, one `DELETE` on a dropped connection, two connections for two requests, no idempotency header, no body; `NotSent` true for a closed port, a `DialContext` returning `*net.DNSError`, an untrusted certificate and `errBlocked`; false after a drop). AC-18 and AC-19 run the real operation, the real adapter and the real `exec.Execute` against the stub, one scenario per case, repository 2 of 3 (UC-04 D-6 two-layer rule).

### 9.3 Offline (real git): local TLS `git http-backend`, no new dependency

`gitcopytest.Server` (§5.1; used by the `gitcopy` tests, the `cli` tests, the child processes and the harness), from the PoC-3 helper [Evidence: `spikes/poc3-local-copy/helpers_test.go`; QA re-ran its TLS `git http-backend` tests with git 2.54, plan review E1]:

- `httptest.NewUnstartedServer` + `StartTLS` in front of `net/http/cgi.Handler` running `git-http-backend` found through `git --exec-path` (`.exe` on Windows), `GIT_PROJECT_ROOT` = a folder the caller gives, `GIT_HTTP_EXPORT_ALL=1`, `GIT_CONFIG_NOSYSTEM=1`; the server's certificate written as a PEM file for `Options.CAFile`. Standard library only, no `testing` import (the harness runs outside `go test`).
- Middleware: requires `Authorization: Basic base64("x-access-token:" + sentinel)` and answers 401 otherwise, then **deletes the `Authorization` header** before calling the CGI handler, because `net/http/cgi` passes request headers to the backend as `HTTP_AUTHORIZATION` and no server-side process or file may carry the sentinel (QA-P5-14); logs every request (method, path, query, whether the header was present, never its value).
- Scripted modes per repository path: fixed status (401; 403 with a `text/plain` body `Permission denied`, the content type git needs to show it as `remote:` lines (QA-P5-14); 404; 500; 301 to another path), close the connection, throttle the response (a writer that sleeps between chunks, for the stall and interrupt tests), a quiet period before the pack (Z-5b), **block until released** (the rename-race tests of §9.8), and a **mutation hook** that changes the repository **on the server's disk** (plain git on `GIT_PROJECT_ROOT`, not through the server) before serving the N-th `GET .../info/refs?service=git-upload-pack`; only those requests are counted, and with protocol v2 every git command still starts with exactly one such `GET`, so the count is stable (QA-P5-14). This produces the AC-27 races without any hook in the copier.
- Repositories are created with plain git on the server's disk (outside the isolation): `alpha` (branches `main`, `feature/x`, annotated `v1`, lightweight `v0`), `epsilon` (empty), `many` (20,000 tags; a list over the real 64 MiB cap is impractical on disk, so the `copier` package's own test lowers the cap through an unexported package variable to 1 MiB), and the AC-24 hostile repository (`.gitmodules` to a second server path, `.gitattributes` with `filter=lfs` and a custom filter, LFS pointer files, symbolic-link entries, a file at `.git/hooks/post-checkout`-like path).
- Proxies: §5.3 "Proxies in tests".
- [Assumption A-7] A missing `git` or `git-http-backend` makes these tests **fail**, not skip, with a message naming what is missing; the development machine and the CI runners have both.

### 9.4 NFR-01 sentinel scans (AC-23, AC-31)

One helper walks every file under the destination (and the isolation folders before removal, through an observer available only to the `copier` package's in-package tests) and searches, byte-wise and case-insensitively, for the sentinel raw, in the four base64 variants of the token and of `x-access-token:<token>`, URL-encoded, and the header form, using the same form list as `text.Redact` [Implemented]. It also asserts: no git argument (recorded by the `copier` package's own runner observer in its in-package tests) contains a form; the server-side request log and the backend environment carry no form (the middleware removed the header); the environment of each network git process contains a form only in the one `GIT_CONFIG_VALUE_n` whose key is `http.<scope>.extraHeader`; local git processes carry none; every copy's `remote.origin.url` has no user information; the production constructor's scope is `https://github.com/` and no unscoped `http.extraHeader` exists.

### 9.5 Hostile configuration (AC-23, AC-24)

Each hostile setting of AC-23 (global `url.<x>.insteadOf` to another port, a system config, `GIT_CONFIG_PARAMETERS`, `GIT_TRACE`, `GIT_CURL_VERBOSE`, `GIT_ASKPASS`, a working directory inside a repository whose local config adds `insteadOf` and `extraHeader`, `GIT_TEMPLATE_DIR` and `init.templateDir` with marker-writing hooks, `core.hooksPath`, `GIT_EXEC_PATH` with a fake helper, `GIT_SSL_NO_VERIFY=1`, `http.sslVerify=false` with an untrusted certificate, `clone.*` and `remote.origin.partialclonefilter` defaults) is run twice: a **control** with plain git and the same setup, proving the setting is effective, then the copier, proving it is ignored (PoC-3 pattern). The copier's environment comes from `os.Environ()`, so the tests set the hostile variables with `t.Setenv` (process-wide, so these tests do not run in parallel). Redirects are not followed; `http://` and `file://` URLs given to the runner directly are refused by `GIT_ALLOW_PROTOCOL` before any request; a 401 never prompts (standard input empty, `GIT_TERMINAL_PROMPT=0`).

### 9.6 Real git stderr fixtures (AC-26, QA-S5-15, P-8)

Fixtures are files `testdata/stderr/<case>-<git version>.txt` recorded from real git runs. Recorded locally on Windows (git 2.54): 401, 403, 404, network (closed port, closed connection), 301, `'$GIT_DIR' too big`, and `Filename too long` (produced by plain git with `core.longpaths=false` over a deep path, not by the copier). [Open question SQ-1] `No space left on device` needs a size-limited volume: on Windows that needs administrator rights (a VHD), so DEV proposes recording it on a Linux CI temporary file system (AC-36) and, until then, testing the classifier with the documented text labeled as "scripted, not real stderr". AC-26 records the git version in each test log.

### 9.7 Child-process tests (AC-28, AC-29; FR-37)

The UC-06 `batchchild` pattern [Implemented]: the test binary re-executes itself, gated in the package's only `TestMain`; the child runs `runBatch` with the real delete operation (on a fake gateway whose deletions are appended to a log file in a temporary folder, fsync'ed per line), the real copier against the local git server (throttled so the clone of repository 2 of 3 takes several seconds), `SignalContext`, and writes the report to standard output. AC-28 (Windows, real Ctrl+Break by `GenerateConsoleCtrlEvent` to a child started with its own console and the inherited ignore-Ctrl+C flag cleared, D-062 item 5; "not verified" when no console can be made): after the event, no git process of the run remains (the PIDs recorded through `gitcopytest.Options.OnStart` are checked), repository 2 `failed` "local copy failed" "interrupted" with its `.repops-incomplete` folder present and `<dest>/<repo2>` absent, repository 3 `not executed` "interrupted", the deletion log holds only repository 1, exit `3`; a second event changes nothing; the observation of which process ended git (H-4) is logged, not asserted. AC-29: the parent kills the child during the clone of repository 2: the log has no deletion of 2 or 3, `<dest>/<repo2>` does not exist; whether a git process survived and for how long is logged; the test ends any survivor in cleanup.

### 9.8 What the copier tests reach

In-package (`gitcopy/internal/copier`): every contract item of AC-22 with real git, including the external-kill cases: `Options.CancelDelay` keeps RepOps' own termination from acting for a moment, the test kills git by PID (from `Options.OnStart`), and the result is "interrupted" when the parent context was done and "unclassified git failure" when it was not. A failure injected after the rename cannot occur, because nothing follows it; the test asserts that the returned result after a successful rename is verified and that the code path has no failable call after the no-replace rename (AC-22 last sentence, SQ-8, AC-32 review).

**Rename race (QA-P5-1, AC-25 family), real git:** the server blocks the clone; while it is held, the test creates at `<dest>/<name>`, one case each, a **regular file** with known bytes, a **symbolic link** (and on Windows a **junction**) to a folder outside the destination, a **non-empty directory**, and (positive control) an **empty directory**; then releases the clone. Expected for the first three: `failed` "local copy failed" with the local detail, the temporary folder reported and present, the file's bytes unchanged, the link and its target untouched, no `DELETE`; for the empty directory: the copy succeeds. A unit test of the no-replace rename function on each OS: an existing file and a non-empty directory are refused and kept; a missing target is moved.

**Strict reference lists (QA-P5-2), real git and unit:** (1) real git, `many` with the lowered cap, one reference missing from the copy **beyond** the cap (removed from the copy with plain git before the comparison runs): the result is a failure, never verified, no `DELETE`. Cases (2)..(5) need output real git does not print, so the `copier` package's in-package tests replace the resolved git path with a **stand-in executable** (the test binary re-executed with a gate, as the `cli` argv helper [Implemented pattern]) that prints a scripted standard output and exit code for `ls-remote` or `for-each-ref`: (2) one malformed line: failure; (3) a duplicate refname: failure; (4) mixed 40/64 hash lengths: failure; (5) a non-zero exit with complete-looking output: classified failure, no comparison. Each case runs through `Copy` (step 6) and through `CheckReferences`. A `parseRefList` table test covers the grammar line by line (TAB versus space, upper-case hex, trailing space, `HEAD`, `^{}` on the `for-each-ref` side, CRLF).

## 10. Delivery Slicing [Suggestion D-10]

Each slice compiles, passes `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/repops`, and `go vet` with `GOOS=linux` and `GOOS=darwin`, and is QA-able and mergeable alone. One PR each, in sequence, `Refs #14` (the last `Closes #14` only after the owner's evidence). Until slice 7 the shipped binary reaches nothing new: the port methods, allowlist entries, operation and copier have no production caller (as UC-04 slices 2 to 4), except slice 3, which changes the text of the delivered report (re-publish lines, two next steps).

### 10.0 Step zero: the git process spike [Suggestion D-12]

Before slice 4, DEV runs a throwaway spike `spikes/poc6-git-process/` (own module, standard library plus `golang.org/x/sys`, as `poc5-windows-console`) against a local TLS `git http-backend` and records the result **in this plan** (a new subsection, in the revision after the one approved), not only in a PR. No GitHub call. Questions and expected answers:

| # | Question | Expected (Hypothesis) |
|---|---|---|
| Z-1 | A git child started `CREATE_SUSPENDED`, assigned to a kill-on-close job, then resumed through the thread snapshot: does `TerminateJobObject` end git and `git-remote-https` mid-clone? Does closing the job handle by killing the parent (a helper parent process killed from outside) end them? [QA E2 observed both with `cmd`/`ping`, not git] | yes to both; fallback D-4 (b) if not |
| Z-1b | The same while the spike itself runs inside a job that forbids breakaway (a nested job, as CI runners and some terminals create) | assignment works (nested jobs, Windows 8+) |
| Z-1c | The real Git for Windows chain when `PATH` resolves `cmd\git.exe` (a launcher that starts `mingw64\bin\git.exe`, which starts `git-remote-https`): all three are in the job and end together | yes |
| Z-1d | The job handle is not inheritable and no git process holds it, so kill-on-close still fires when the parent dies | yes |
| Z-1e | Failure path: an assignment or resume failure (forced in the spike, for example by closing the job handle first) leaves no suspended process behind | the process is terminated |
| Z-2 | With `CREATE_NO_WINDOW`, does a `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT)` sent to the parent's console reach git? Do any visible console windows appear? | no and no (H-4) |
| Z-2b | Closing the parent's console window (`CTRL_CLOSE_EVENT`): the parent's `SignalContext` fires (SIGTERM mapping), git ends within the 5 s the system allows, either by RepOps or by the job | git ended, no survivor |
| Z-3 | `http.sslBackend=schannel` with `http.sslCAInfo` and `http.schannelUseSSLCAInfo=true` against the loopback server, without `http.schannelCheckRevoke` [already observed by QA, plan review E1; the spike re-records it with the spike's runner] | works without the revoke setting |
| Z-4 | `git clone --bare -- <url> <existing empty dir>` works; `--git-dir=<copy> for-each-ref` works on a copy made by the same user on local NTFS; record whether git's ownership check runs with `--git-dir` if the spike can observe it (H-6) | yes, yes; ownership observation recorded or "not observable" |
| Z-5 | Stall: a server that stops sending mid-pack with `http.lowSpeedLimit=1`, `lowSpeedTime=10` (spike value): exit time and stderr text | aborts after about 10 s with a curl 28 line |
| Z-5b | A quiet period before the pack longer than `lowSpeedTime`, with `git http-backend`'s default keepalives (5 s): does the clone survive? | survives (keepalives count as progress) [Hypothesis] |
| Z-6 | Real stderr texts for 401, 403 (`text/plain` body), 404, 301, closed connection, `Filename too long` (plain git, `core.longpaths=false`), recorded as fixture candidates with the git version; whether `ls-remote` and `for-each-ref` write LF or CRLF to a pipe | ADR-0006 7e patterns; LF |
| Z-7 | `exec.LookPath("git")` with a `git.exe` in the current directory and none on `PATH`, with `NoDefaultCurrentDirectoryInExePath` unset and set (QA-P5-5) | refused in both cases (`ErrDot` or not found) |

If Z-1 (any part) or Z-2 fails, D-4 returns to the owner before slice 4; nothing else depends on the spike. **Validation:** as UC-04's step zero (`validation-uc-04-step0.md`), QA validates the recorded result before slice 4 starts (QA-P5-5). Whether D-10's standing authorization also covers committing the spike folder and the plan record is Q-7.

#### 10.0.1 Recorded result of step zero (DEV, 2026-12-10) [Evidence, observed; the proposals are Suggestions; QA validation pending]

**Owner decisions after the QA validation ([validation-uc-05-step0.md](../../qa/validation-uc-05-step0.md)), D-066, 2026-12-10:** Q-Z1 approved: "Empty reply from server" is a **network** pattern of the classifier (§5.8; ADR-0006 item 7a amended by D-066), built in slice 4 with the git version recorded in its pattern test; Q-Z2 approved: the slice 8 manual procedure gets one owner-run step, closing a Windows Terminal tab during a real copy (UC-05 spec AC-35 step B5); QA-Z5-3: the restore line's ownership-check limitation is recorded in the UC-05 spec §10 (RepOps never sets `safe.directory`).

**Program and evidence.** `spikes/poc6-git-process/` (own module, standard library plus `golang.org/x/sys` v0.47.0, the main module's version; see its README). The raw log of one complete run is `spikes/poc6-git-process/results/full-run-2026-12-10.txt`. Each scenario was also run on its own at least once while the spike was built, with the same results except where noted. The fixture candidates are in `spikes/poc6-git-process/fixtures/`. All traffic went to `127.0.0.1`:
- a TLS `git http-backend` behind `net/http/cgi`, with a generated test CA (CA plus a leaf for `127.0.0.1`), and for Z-3 also `httptest`'s self-signed certificate;
- no GitHub call, no keychain, no real repository of the owner.

**Sentinel (NFR-01).** The only credentials were random fake sentinels, `FAKE-SENTINEL-<hex>` and, for the wrong-token case, `FAKE-WRONG-<hex>`. Each run searched for 22 encoded forms (raw, URL-encoded, header, and four base64 variants of the value and of `x-access-token:<value>`) in:
- every destination and isolation folder;
- the server request log, which records only whether the header was present and valid;
- the environment of a server-side process (the pack hook, which also shows that `HTTP_AUTHORIZATION` was absent);
- every git standard output and error, the helper and console-child logs, the fixtures and the report.

Result: **0 hits over 441 files and 707 texts**. Each copy's `config` has no `extraheader` entry, and its `remote.origin.url` has no user information.

**Environment.**
- Go 1.27.4 windows/amd64 on Windows 11 10.0 build 26300. The display language is Portuguese (Brazil), so Windows' own messages are localized.
- `git version 2.54.0.windows.1` (Git for Windows). This session's `PATH` resolves `mingw64\bin\git.exe` first, so the spike starts the `cmd\git.exe` launcher and `mingw64\bin\git.exe` explicitly.
- `NoDefaultCurrentDirectoryInExePath` is set in the session; Z-7 sets and unsets it.
- The spike ran from the agent's Git Bash session: not in any job, and without a console window of its own.
- Console children were started three ways:
  - `CREATE_NEW_CONSOLE` gives a pseudo console (`PseudoConsoleWindow`, delegated to the Windows Terminal stack, as in PoC-5);
  - `conhost.exe` started explicitly gives a classic console window (`ConsoleWindowClass`);
  - a ConPTY created and owned by the spike (`CreatePseudoConsole`).
- The runner follows §5.4:
  - start with `CREATE_SUSPENDED|CREATE_NO_WINDOW`;
  - get a process handle from `OpenProcess(pid)` with terminate, set-quota, limited-query and synchronize rights;
  - create a new non-inheritable job with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` and assign the process to it;
  - resume the thread found by `TH32CS_SNAPTHREAD`.
- Isolation follows §5.3: allowlisted environment, proxy variables empty with `NO_PROXY=127.0.0.1,localhost`, `LC_ALL=C`, an empty global configuration, `GIT_CEILING_DIRECTORIES`, and the `GIT_CONFIG_COUNT` settings with the scoped header.
- "Mid-clone" means the server holds the upload-pack `POST`, which comes after the reference advertisement.

| # | Observed | Against the expected value |
|---|---|---|
| Z-1 | **Both entry points.** At mid-clone, every process of the tree was in the job: the direct child, `libexec\git-core\git.exe`, `git-remote-https.exe`, and a `conhost.exe` (the hidden console created by `CREATE_NO_WINDOW`). **`TerminateJobObject`:** `Wait` returned after 3.2 to 3.8 ms with exit status 1 (the code passed); every member had ended within 9 ms; no survivor. **Kill-on-close:** a helper parent that runs git in its own job was killed with `TerminateProcess`; all five git processes ended within 10.9 to 11.5 ms. | as expected: yes, yes |
| Z-1b | The helper ran inside an outer kill-on-close job without `JOB_OBJECT_LIMIT_BREAKAWAY_OK` (`IsProcessInJob` true). Its own job assignment succeeded, and every git process was in both jobs. `TerminateJobObject` on the inner job ended all of them within 10 ms. Killing the helper ended all of them within 10.4 to 10.9 ms while the outer job was still open. | as expected. **Not observed:** a job made by a real CI runner or terminal (this session's process was not in a job) |
| Z-1c | With `cmd\git.exe` the chain is: `cmd\git.exe` → `mingw64\bin\git.exe` → `libexec\git-core\git.exe` → `git-remote-https.exe`, plus a `conhost.exe` child of the launcher. All five were in the job and ended together (within 9 ms). | as expected |
| Z-1d | `GetHandleInformation` shows `HANDLE_FLAG_INHERIT` = 0 on the job handle, and killing the parent fired kill-on-close (Z-1), so no git process held the handle. **Control:** with an *inheritable* job handle the result was the same (10.9 ms). The reason: Go's `StartProcess` passes an explicit `PROC_THREAD_ATTRIBUTE_HANDLE_LIST` containing only the standard handles [Evidence, Go 1.27.4 `syscall/exec_windows.go`, read], so the job handle cannot be inherited either way. The non-inheritable creation stays as defense in depth. | as expected |
| Z-1e | **Forced assignment failure** (job handle closed first; error "invalid handle", localized): the runner ended the process with `TerminateProcess`, and `Wait` returned exit 1 after 7.4 ms. **Forced resume failure** (no thread matched): `TerminateJobObject`, exit 1 after 50 ms. In both cases the server received 0 requests and the destination stayed empty, so git never ran. **Control** without the termination: the suspended process was still alive 1 s later, as a tree of one process (no hidden console host exists before the resume). The failure-path termination is therefore required. | as expected |
| Z-2 | **Setup:** a child in a new console (pseudo console), with Ctrl+C re-enabled and `signal.Notify(Interrupt, SIGTERM)`; git started by the child with `CREATE_NO_WINDOW`. `GetConsoleProcessList` shows that no git process shares the child's console. **Events:** after `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT, 0)` and after `(CTRL_C_EVENT, 0)`, the child got `os.Interrupt` within 1 ms. All five git processes were still alive 2 s later; the child then ended them with `TerminateJobObject` in about 3 ms. **Windows:** 0 visible top-level windows owned by the git tree in every case. **Control** (git shares the console): `CTRL_BREAK` ended every git process with `0xC000013A`. `CTRL_C` ended git with **exit 128** and `fatal: expected flush after ref listing`, because the helper died first: a console event can end git with an ordinary-looking failure, which §5.7 handles (parent context done → interrupted). **Not observed:** a Ctrl+C key injected with `WriteConsoleInput` produced no event at all, even with a pending read (the pseudo console delivers it as the data byte `0x03`, as PoC-5 Q5 found). A real key press by a person was not tested (AC-28). | as expected: no and no (H-4 for Ctrl+C and Ctrl+Break events) |
| Z-2b | **How the close was produced:** a real `CTRL_CLOSE_EVENT`, two ways: `WM_CLOSE` posted to a classic conhost window, and `ClosePseudoConsole` by the owner of a ConPTY. The second is what a terminal does when it closes a tab [Hypothesis; Windows Terminal itself was not driven]. The child got `SIGTERM` (Go maps `CTRL_CLOSE_EVENT` to it); the delay was not measured on its own. **RepOps acts** (`TerminateJobObject` on `SIGTERM`): every git process ended about 8.5 ms later, and the child exited 0, 12 to 17 ms after the close. So the signal arrived within a few milliseconds. **RepOps does not act:** the system ended the child 5.0 s after the close (`0xC000013A`); the job then ended every git process within 10 ms. No survivor in either case. git never received the close event itself, because it has its own hidden console. **Not observed:** `WM_CLOSE` to the `PseudoConsoleWindow` of a `CREATE_NEW_CONSOLE` child did nothing (no signal in 45 s). A person closing a Windows Terminal tab or window was not tested. **Unexplained, reported:** in one early run, a `CREATE_NEW_CONSOLE` child got `os.Interrupt` 2 ms after it was ready, before the spike did anything. It did not recur in three later runs; the source is unknown (possibly an interaction with the terminal tab that opened on the desktop). | as expected: git ended, no survivor |
| Z-3 | **Works:** test CA and leaf, with `http.sslCAInfo` and `http.schannelUseSSLCAInfo=true`: clone and `ls-remote` exit 0. The self-signed `httptest` leaf used as the CA file: exit 0. `http.schannelCheckRevoke` was set nowhere. **Fails:** without `http.schannelUseSSLCAInfo` the CA file is ignored, giving `schannel: SEC_E_UNTRUSTED_ROOT (0x80090325) - <localized Windows message>`, the same as with no CA. **Encoding:** that message is in the ANSI code page (Windows-1252 here), **not UTF-8**, and `LC_ALL=C` does not affect it (it is a Windows message, not git's gettext). | as expected |
| Z-4 | **Bare clone:** `clone --bare --quiet -- <url> <existing empty folder>` exits 0 (8 entries). `--git-dir=<copy> for-each-ref` exits 0, and its map equals `ls-remote`'s (4 references; the `ls-remote` line `refs/tags/v1^{}` is skipped). A **non-empty** folder is refused by git ("already exists and is not an empty directory"), and the user's file stays intact. **Ownership (H-6), simulated:** git's own switch `GIT_TEST_ASSUME_DIFFERENT_OWNER=1`, which the release build honors, makes git treat the repository as owned by another user. With it, `--git-dir=<copy>` exits 0 (no check), while `-C <copy>` (discovery) fails with "detected dubious ownership" (proving the switch works); without it `-C` exits 0. The copier's allowlist drops every `GIT_*` variable, so the switch cannot reach it from the user's environment. | yes, yes. **Ownership:** git 2.54 does not apply the check with an explicit `--git-dir` [observed with the simulation switch; a folder really owned by another user, network and FAT drives not tested] |
| Z-5 | Settings: `lowSpeedLimit=1`, `lowSpeedTime=10`. **(a) clone; the server stops after 4,096 bytes of the pack response:** exit 128 after **16.5 s**, with `error: RPC failed; curl 28 Operation too slow. Less than 1 bytes/sec transferred the last 10 seconds` / `error: 61436 bytes of body are still expected` / `fetch-pack: unexpected disconnect while reading sideband packet` / `fatal: early EOF` / `fatal: fetch-pack: invalid index-pack output`. **(b) `ls-remote`; the server holds `info/refs` before any byte:** exit 128 after 10.2 s, with `fatal: unable to access '<url>': Operation too slow. Less than 1 bytes/sec transferred the last 10 seconds`. **(c) clone; the same hold:** 10.3 s, same text. | **text:** as expected (curl 28, `Operation too slow`). **Time:** about 10 s before the response, but lowSpeedTime + about 6.5 s in the middle of a transfer |
| Z-5b | Settings: the server stays quiet for 25 s before the pack (`uploadpack.packObjectsHook` sleeps); `clone --quiet`; `lowSpeedTime=10`. **Survives:** default keepalive (5 s) with the server flushing each write: exit 0 after 25.5 s; also with `lowSpeedTime=3`, shorter than the keepalive interval. **Aborts after about 16.4 s:** `uploadpack.keepAlive=0` (`curl 28 ... Operation too slow`, `early EOF`); keepalives sent but **not flushed** by the server (`net/http` buffering; `curl 28`, `fatal: expected 'packfile'`); and no byte at all before the response (`curl 28`, `fatal: expected flush after ref listing`). | as expected for `git http-backend`; GitHub's behavior is still unknown (§5.4 quiet-period limitation unchanged) |
| Z-6 | **Fixtures (21 files):** git's real standard error from clone into an existing empty folder and from `ls-remote --heads --tags`; only the port and the temporary folder are substituted (README). By case:<br>• 401, always and wrong token: `fatal: could not read Username for '<origin>': terminal prompts disabled`.<br>• 403, `text/plain` body: `remote: Permission denied` and `fatal: unable to access '<url>': The requested URL returned error: 403`.<br>• 404: `remote: Not Found` and `fatal: repository '<url>' not found`.<br>• 500: `remote: Internal Server Error` and `... returned error: 500`.<br>• 301 (`followRedirects=false`): `... returned error: 301`.<br>• Connection closed before any response: `fatal: unable to access '<url>': Empty reply from server`.<br>• Connection closed in the middle of the pack: `error: RPC failed; curl 18 transfer closed with outstanding read data remaining`, then the `early EOF` lines.<br>• Closed port: `Failed to connect to 127.0.0.1 port <p> after <n> ms: Could not connect to server`.<br>• Untrusted certificate: the Z-3 text (not UTF-8).<br>**Long paths, plain git, `core.longpaths=false`:** a 224-character destination gives `fatal: '$GIT_DIR' too big` and `fatal: remote helper 'https' aborted session` (exit 128). A 257-character destination gives **exit 1**, `warning: unable to access '<dest>/config': Filename too long` and `<dest>: Filename too long`, without a `fatal:` prefix.<br>Every failed clone left the temporary folder **existing and empty**. Both commands write **LF only** to a pipe (0 CR bytes). | ADR-0006 7e patterns hold, except "Empty reply from server" (Q-Z1); LF |
| Z-7 | `PATH` is `System32` only and a `git.exe` is in the current folder. With `NoDefaultCurrentDirectoryInExePath` unset: `("git.exe", ErrDot)`. With it set: "executable file not found in %PATH%". Now `PATH` is `System32` plus `<git>\cmd`. Unset: still `ErrDot`, because the current folder is searched first. Set: the absolute `...\cmd\git.exe`, extension `.exe` in lower case. | as expected: refused in both cases |

**Extra observation (not a Z question; relevant to the 220 constant of §3.5 and §5.5 step 1).** `clone --bare` with the production `core.longpaths=true`:
- a destination of exactly **220 characters** is accepted, and **221** is refused with `fatal: '$GIT_DIR' too big` and `fatal: remote helper 'https' aborted session`, before any request reaches the server (found by binary search);
- at 257 and 334 characters the failure is `fatal: unable to access '<dest>/config': Filename too long` (exit 128).

These are ASCII paths only; the limit applies to the whole path, so it does not depend on the length of `%TEMP%`. This supports the constant as designed (`len(temp) > 220` is refused) for ASCII paths.

**Effect on D-4, D-5 and the copier design** (proposals only; no approved decision is changed):
1. **D-4 (a) holds with real git.** Neither Z-1 nor Z-2 failed, so D-4 does not return to the owner, and the D-4 (b) fallback is not needed.
2. **Runner details for slice 4** [Suggestion]:
   - Take the process handle with `OpenProcess(pid)` right after `Start`, because Go does not expose its own. The PID cannot be reused in between, because `os.Process` keeps its handle open until `Wait`.
   - The hidden `conhost.exe` is a member of the job and ends with it.
   - After `TerminateJobObject(job, 1)` git's exit status is 1; §5.7 already tells such a kill apart by recording who ended the process.
   - **Observed side effect:** a parent that is killed, or ended by the system after a console close, never runs its cleanup. After the runs, 49 per-process isolation folders and helper or console-child destination folders of the spike's killed processes were left in `%TEMP%`, plus 2 run folders from a run that was stopped by hand; all were removed by hand. RepOps' `repops-git-*` folders (§5.3) behave the same way when RepOps is killed; this is a crash leftover of the kind spec §10 already describes, with no token inside, because the token lives only in the process environment.
3. **D-5 values unchanged.** Test timing [Suggestion]:
   - a stall in the middle of a transfer is detected about lowSpeedTime + 7 s after it starts (about 307 s in production), so tests with `LowSpeedTime = N` should wait at least N + 15 s;
   - the throttled scenarios must keep sending at least one byte per second, or they turn into stalls.
4. **`gitcopytest.Server` (§9.3)** [Suggestion; all four were observed in the spike]:
   - a handler that holds a `POST` must read the request body first, or `net/http` never notices that the client left and `Close` blocks;
   - the CGI output needs a flushing writer, or the keepalives stay in the server's buffer;
   - the quiet-period mode can use `uploadpack.packObjectsHook` passed as command-scope configuration (`GIT_CONFIG_COUNT`) in the CGI environment, because the hook is honored only from protected configuration;
   - held requests must be released on `Close`.
5. **Classifier (§5.8):**
   - Every recorded text matches the planned table, except "Empty reply from server" (Q-Z1); 500 and 301 are unclassified, as planned.
   - The schannel text is localized and not UTF-8, so matching must rely on the ASCII marker `schannel:` (already in the table). The detail text goes through `text.Sanitize`, which replaces invalid UTF-8 with U+FFFD [Implemented], so the user sees replacement characters in that line.
   - An exit code of 1 with `Filename too long` occurred only with `core.longpaths=false`, which production never sets.
6. **Z-4 confirms §5.5 steps 4 and 5.** git also refuses a non-empty destination on its own. A failed clone leaves the temporary folder empty, so a reported `TempFolder` exists and is empty.
7. **Console (AC-28, AC-29).**
   - `GenerateConsoleCtrlEvent` in the child's own console is a working way to deliver Ctrl+Break and Ctrl+C. An injected key is not: it arrives as data.
   - On a console close RepOps gets `SIGTERM` through `SignalContext` and ends git within milliseconds. If it did not act, the job would end git about 5 s later, when the system ends RepOps.
   - The spike's ConPTY launcher (`PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE`, `golang.org/x/sys`, no new dependency) is available if slice 8 wants an automated close test [Suggestion].

**Not observed** (limitations; none of these validates UC-05 behavior):
- Linux and macOS.
- GitHub's servers: keepalives over smart HTTP, empty reference lists.
- A person pressing Ctrl+C or Ctrl+Break, or closing a Windows Terminal tab.
- A job made by a real CI runner or terminal.
- A repository really owned by another user, or on a network or FAT drive.
- Non-ASCII destination paths at the length limit.
- `No space left on device` (SQ-1).

**Open questions** (for the owner through the orchestrator; nothing is decided here):
- **Q-Z1:** "Empty reply from server" (a connection closed before any response) is not among the §5.8 network patterns, so it is classified as unclassified, which fails closed. Proposed: add it to the network patterns in slice 4. This changes the ADR-0006 7e table.
- **Q-Z2:** Z-2b produced the close event with `ClosePseudoConsole` and a classic conhost `WM_CLOSE`, but not by a person closing a Windows Terminal tab. Is that enough for the close-event part of AC-28 and AC-29, or should the owner add a manual check of a tab close to the slice 8 procedure?
- **Q-Z3:** The 220/221 boundary was found with ASCII paths. Should slice 4 or 5 add a boundary test with a non-ASCII folder name (UTF-8 bytes versus UTF-16 code units), on Windows and later in CI (AC-36)?
- **Q-Z4:** With `NoDefaultCurrentDirectoryInExePath` unset and a `git.exe` in the current folder, `LookPath` returns `ErrDot` even when a valid git is later on `PATH`, so RepOps refuses git until it is run from another folder. That is safe. Should the "git missing" message mention this case? This is a spec text question for the PO.

### 10.1 Slices

| # | Slice | Contents | ACs delivered (fully or the named part) | Size |
|---|---|---|---|---|
| 1 | Port and adapter | `RepositoryGateway` additions, `RepositoryDeletion`, `StepRepositoryDelete`; adapter `DeleteRepository`, `GetRepositoryByID`; allowlist `DELETE` and `idPattern`; the three allowlist test rows replaced (§4.6); fake and contract extended; mechanical edits of the `split` and `harnessRepository` test implementers and `TestRepositorySteps` (QA-P5-9); stub tests for both methods | AC-20 (full), AC-18 adapter half (status and error typing, `Location` not requested) | 150 + 700 |
| 2 | Delete operation | `core/deletion` (Read, Change, CheckState option (d)); tests through the real `exec.Execute` with the fake port, and in `adapters/github` tests with the stub and the real adapter | AC-18 (classification), AC-19, AC-21, AC-14 (core part, `synctest`) | 120 + 800 |
| 3 | UC-06 amendments | `restore.go` `--git-dir` form, two next steps, restore and real-shell tests, report tests | UC-06 AC-19 re-run with the new form; spec §4.6 item 3 text source; AC-15 shell part prepared | 30 + 250 |
| 4 | Copier foundations | after step zero and its QA validation: the `gitcopy` / `gitcopy/internal/copier` / `gitcopytest` layout with `Options` and the import-guard test (D-6), the runner (job object or process group, `CREATE_NO_WINDOW`, `LockOSThread` + `Pdeathsig`, failure paths after `Start`, timeouts and their classes, stall settings, output capture), isolation, git resolution and `CheckGit`, path and name pre-checks with the entry-type allowlist, `ports.GitCheck`, `testfakes/gitcheck.go`, `gitcopytest.Server`; hostile-config and NFR-01 tests on `ls-remote` and a plain clone | AC-09 (adapter half), AC-23 (full), AC-25 (pre-check cases), AC-22 (pre-check items) | 500 + 1,200 |
| 5 | Copy, verification, reference check | `Copy` steps 4..7 with the no-replace rename and directory-only removal (QA-P5-1), strict reference lists (QA-P5-2), `CheckReferences`, classifier with fixtures and path normalization, interrupted rule, contract tests (QA-V86/87/88/93), rename-race and strict-list tests (§9.8) | AC-22 (full), AC-24, AC-25 (full, incl. the rename race), AC-26 (partial: the full-disk fixture waits for CI, SQ-1), AC-27, AC-37 (copier part) | 450 + 1,500 |
| 6 | Prompts and preview | `dialog.go` (visibility wrappers), `deleteprompts.go`, `deletepreview.go`: copy choice, folder parsing (Go-aligned reserved names) and validation (signal precedence, directory-only probe removal), suffix refusal, preview, warnings and prompt constants (functions, no command yet) | AC-06, AC-07 (except the drive-root case, Q-5), AC-08 (incl. root cases), AC-10, AC-11, AC-12 (content and order only; the "no request after the listing" clauses are slice 7, QA-P5-15), AC-13 (in-process, unit), AC-31 (preview and prompts), AC-37 (refusal) | 350 + 1,000 |
| 7 | Command wiring | `delete.go`, `selectRepositoriesFor` upgrade and S-3, `Deps.Copier`, `Deps.Git`, `commands.go`, `main.go`, README; regression run of UC-01..UC-04 and UC-06 tests listed in the evidence | AC-01..AC-05, AC-07 (dispatch; drive root per Q-5), AC-09 (full), AC-10, AC-11 and AC-12 "no request after the listing" clauses (dispatch), AC-13 (dispatch), AC-14, AC-15, AC-16, AC-17, AC-30, AC-31 (full), AC-32 (review list), AC-37 (full) | 250 + 1,400 |
| 8 | Evidence preparation | child tests (§9.7), manual harness with the deletion log (§11.1), live preparation document and checklist (§11.2), the D-036 safeguard 2 helper written but **not run** (§11.3) | AC-28, AC-29, AC-13 (real Ctrl+Break child), harness for AC-34/AC-35, AC-35 B3 attempt | 100 + 900 |

After slice 8: AC-33 (live, owner, exact operation list approved first), AC-34 and AC-35 (manual, owner). AC-36 waits for CI (D-025, #40). The spec and this plan are not edited by any slice except the step zero record (§10.0) and the D-11 amendment lines.

**Dependencies:** 2 needs 1; 4 needs step zero and its QA validation; 5 needs 4; 7 needs 2, 3, 5 and 6; 8 needs 7. Slices 1, 3, 4 and 6 are otherwise independent of each other. Suggested order: step zero, 1, 2, 3, 4, 5, 6, 7, 8.

**Authorization** [Suggestion D-10]: the D-061 D-7 standing form: for each slice, after QA approves it, DEV may commit on the slice's branch and open the PR, after a secret and personal-data scan; merges stay with the owner; each slice, including step zero, still needs the owner's go-ahead to start. [Open question Q-7, QA-P5-19] Whether the same standing form covers step zero's commit (the `spikes/poc6-git-process/` folder with its own `go.mod`/`go.sum`, and the revision 3 plan record of §10.0) after QA validates it, or whether that commit needs a separate approval. DEV recommends that it is covered, as the UC-04 step zero record was committed with the plan.

## 11. Live, Manual and CI Evidence (prepared, not run)

DEV and QA never claim a manual or live AC as done. Nothing in this section is executed or authorized.

### 11.1 Manual harness (AC-34, AC-35; P-9)

An env-gated test binary as the UC-04 harness [Implemented pattern]: the single `TestMain` gains a gate for `REPOPS_DELETE_HARNESS=1` that calls a function of `deleteharness_test.go`. It builds `Deps` with `OSTerminal()`, a fake store holding a credential with `repo` and `delete_repo`, the fake gateway (listing pages from the spec's manual fixture: at least 6 repositories, one of 100 characters, one with hostile text, one private fork, one public archived, two private non-forks) and a harness-local stateful `RepositoryGateway` (a map by identifier; `DELETE` removes the entry and appends `<time> DELETE <owner/name>` to the **deletion log** `REPOPS_DELETE_HARNESS_LOG` (a file in a temporary folder, opened with append, each line `Sync`ed before the response returns), so B1 and B4 can be checked after the window is gone). `REPOPS_DELETE_HARNESS_COPY=fake|real`: `fake` uses a scripted copier (steps A); `real` starts the local TLS `git http-backend` inside the harness process, with throwaway repositories in a temporary folder and a per-clone delay `REPOPS_DELETE_HARNESS_DELAY` (Go duration, 0s..1m, applied by the server's throttle mode), and uses the real copier built by `gitcopytest.New` with `LowSpeedTime` raised above the delay so the throttle never trips the stall limit (steps B). Run directly as the compiled test binary, never through `go test`. No network beyond the loopback, no keychain, no user-facing option in the shipped binary. The harness prints a `[harness]` summary line on standard error after RepOps' output (UC-04 slice 6 pattern) and the log path.

A procedure document `docs/qa/manual-uc-05-ac-34-ac-35.md` (written in slice 8 for QA and the owner, as the UC-04 one) gives the build command, the variables, the spec's steps A1..A8 and B1..B4 and the observation fields.

### 11.2 Live procedure (AC-33) preparation

Pre, D0..D7, fixtures, abort rule, inventory and evidence fields are the spec's §7, not repeated. Run by the owner on the machine account only, with the exact operation list approved first [AD D-064 OQ-7]. DEV prepares, in `docs/qa/live-prep-uc-05-ac-33.md` (slice 8):

1. **Build:** `GOTOOLCHAIN=local go build -o <temporary folder outside the repository>/repops(.exe) ./cmd/repops`, no build tags; record `git rev-parse HEAD` and `git --version`.
2. **Independent checks:** the machine account's repositories page in a browser signed in as that account; for the public fixture `curl -s -o /dev/null -w "%{http_code}" https://api.github.com/repos/<machine account>/repops-e2e-del-b` without a token (200 before, 404 after); the owner's own git on `F1` (`git clone F1/repops-e2e-del-a <work>`, then `git -C <work> branch -r` and `git -C <work> tag`).
3. **NFR-01 search (D3)**, PowerShell, read-only: `Get-ChildItem -Recurse -File -Force F1 | Select-String -SimpleMatch -Pattern 'gho_','ghu_','ghr_','x-access-token','eC1hY2Nlc3MtdG9rZW46','authorization','extraheader' -List` (case-insensitive by default); expected: no output. And `git --git-dir=F1/repops-e2e-del-a config --get remote.origin.url` shows no user information.
4. **Pre-run checklist** for QA to confirm: browser signed in as the machine account before any authorization; the fixture names exist only there; D0 revokes the RepOps authorization so the upgrade triggers (AC-32b); no `login`/`logout` between D0 and D5; the owner's personal repositories appear in no step; no token is pasted anywhere; the inventory is taken before D0 and after D7 (names only).
5. **Evidence template** for #14: date, commit, OS, git version, per step pass or fail, exit codes, outcomes, independent checks, the NFR-01 search result, the two inventories (or their difference), names of the machine account only.
6. **What the run decides:** H-1 (the repository is gone right after 204), the real revalidation and reference check match, the real upgrade (AC-32b), and NFR-01 over real copies.

### 11.3 D-036 safeguard 2 (separate approval, D-037)

Not part of AC-33 and not authorized by D-064. DEV writes, in slice 8, an env-gated helper in the `gitcopy/internal/copier` test binary (`REPOPS_GIT_SAFEGUARD2=1`) that runs **one** read-only `git ls-remote --heads --tags https://github.com/<machine account>/<fixture>.git` through the production isolation with a freshly generated invalid token (`gho_` plus 36 random characters, never a real one), and prints only the classifier's class and the git version. Its exact command line is shown to the owner before it runs (P-10, D-037); until then the 401 pattern on github.com stays a Hypothesis.

### 11.4 CI-only (AC-36)

The offline ACs including the real-git ones on Windows, macOS and Linux runners; Unix child tests with real SIGINT and SIGTERM (AC-13, AC-28 scenarios), the closed pipe, `-race`, the translated-locale git test (D-036 safeguard 1), the Windows path-limit boundary test at 220/221 (ADR-0006), and the full-disk stderr fixture (SQ-1). Windows only until CI exists (D-025); CI needs its own owner authorization (#40).

## 12. Assumptions

- **A-1** The interrupted rule (§5.7) also applies when git exits normally while the parent context is done: the result is interrupted with the folder, no rename. Conservative: it can only turn a possible verified copy into a non-deleted repository.
- **A-2** The `.repops-incomplete` refusal runs right after the copy choice, before the folder prompt; the git check runs after the folder validation (spec §4.1 step 8 order). Both are "before the preview" as the spec requires.
- **A-3** The two state-check reads share the one detached context `exec` gives `CheckState` (30 s); a slow read 1 leaves less time for read 2, whose timeout is then `unknown`. No new timeout.
- **A-4** The visibility rule of `Read` is duplicated in `core/deletion` with the same test table; `core/visibility` is not edited.
- **A-5** UC-06 behavior is reused as it is: no behavior edit of `exec`, `plan`, `status`, `auth`. Comment-only edits in `ports/copier.go` (the interrupted wording). If a slice finds that one of them needs a change, it stops and returns to the owner.
- **A-6** The probe file and probe folder names start with `.repops-probe-` and end in 16 random hex characters.
- **A-7** Real-git tests fail when `git` or `git-http-backend` is missing; they never skip silently.
- **A-8** Folder paths: a drive-relative `C:foo` and a root-relative `\foo` are resolved by `filepath.Abs` (the system's own rules) and shown absolute in the preview; UNC paths are accepted. git is resolved with `exec.LookPath`, refusing `ErrDot` and non-absolute results, and on Windows only a `.exe` (a `git.cmd` or `git.bat` shim would run through cmd.exe).
- **A-9** The copier creates the temporary folder itself (`os.Mkdir`, exclusive) after `onTempFolder`, and git clones into it; this closes the race between the pre-check and git creating the folder.
- **A-10** The copier's per-repository Windows rules use `runtime.GOOS` (they protect the real file system); the preventive folder check uses `Deps.GOOS` (AC-08 tests it on every OS).
- **A-11** The preview's BR-12 mark is the text `[its forks are also deleted]` on the lines concerned, and the warning line is shown once after the BR-08 block.
- **A-12** (revision 2) On Unix systems where the no-replace rename is not available (a file system without `RENAME_NOREPLACE`, macOS without `renamex_np` in the library, other Unix), the fallback `os.Rename` can replace only an **empty** directory or a symbolic link created by a concurrent same-user process between the re-check and the rename; anything with content is refused by the kernel. Accepted as outside the ADR-0004 threat model (QA-P5-1). Windows has no fallback: `MoveFileEx` without the replace flag is always used.
- **A-13** (revision 2) The 64 MiB cap on the standard output of `ls-remote` and `for-each-ref` (§5.4) is far above any repository this tool targets; a repository over it fails closed ("reference list too large") and cannot be deleted with a copy.

## 13. Decisions Proposed for the Owner (recommendation in bold)

**Approved (D-065, 2026-12-10):** D-1..D-7 and D-9..D-12 as recommended (in bold below); **D-8 with option (b), `copy` and `nocopy`**, instead of the recommended (a). Owner's words: "aprovo D-1 a D-12 (D-8 com nocopy), os SQ e Q-3 a Q-7 como recomendado".

| # | Decision | Options | Recommendation |
|---|---|---|---|
| D-1 | Command name and syntax (P-1) | (a) `repops delete`, no arguments; (b) `repops delete-repos`; (c) `repops remove` | **(a)**: short, like `list`, `select`, `visibility`; the copy choice and folder are prompts (S-4) |
| D-2 | Where the delete request and the identifier read live (P-11) | (a) two methods added to `ports.RepositoryGateway`, one fake, one contract; (b) a new `ports.DeletionGateway` interface implemented by the same client | **(a)**: one single-repository interface keeps one fake and one contract; ADR-0002 item 2 as amended by D-061 ("one GitHub port, two interfaces, one adapter") stays true. Cost: `core/visibility` receives an interface with a `DELETE` method it never calls (review item) |
| D-3 | Packages and the git check (P-4, P-11) | (a) `internal/core/deletion` (operation, constructor takes the `plan.Operation`), `internal/adapters/gitcopy` (copier), `ports.GitCheck` one-method interface implemented by the copier, `Deps.Copier` and `Deps.Git` the same value; (b) the git check as a method of `ports.LocalCopier` (changes the UC-06 port and `execfake`); (c) the check inside `cli` (would make `cli` run git) | **(a)**: no change to the UC-06 port, `cli` never runs git, interface segregation as D-061 D-2. ADR-0002 items 1 and 2 amendment lines |
| D-4 | Process-tree termination and console isolation on Windows (P-5, H-4) | (a) job object with kill-on-close, git started suspended and assigned before it runs, `CREATE_NO_WINDOW`; Unix process group (+ `Pdeathsig` on Linux); (b) as PoC-3: `taskkill /T /F` on cancel, job assigned after start, no console flag; (c) only `cmd.Process.Kill` | **(a)**, subject to step zero Z-1..Z-1e, Z-2, Z-2b and its QA validation: no race with the first helper, no external program, ends git also when RepOps is killed on Windows (narrows the spec §10 orphan limitation there). Linux `Pdeathsig` with `LockOSThread` (QA-P5-7). Falls back to (b) if the spike fails, reported to the owner |
| D-5 | Stall, time and size limits (P-5) | (a) git's own `http.lowSpeedLimit=1`, `http.lowSpeedTime=300` for network commands; `ls-remote` 120 s (timeout = network error), `for-each-ref` 60 s (timeout = unclassified), `--version` 30 s (timeout = "git could not be run"); reference-list standard output read completely up to 64 MiB, over it a failure; (b) RepOps reads git's `--progress` output and aborts after N s without progress; (c) a fixed total clone limit | **(a)**: uses curl's mechanism, no parser of git's progress text; (c) contradicts S-11 item 8. Known limitation: a server quiet period longer than 300 s without keepalives fails the clone (fail closed, QA-P5-6, Z-5b). Values are the owner's to change |
| D-6 | How tests outside the copier package reach the real copier pointed at a local server (P-12, QA-A15) | (a) the `internal` sub-package layout of §5.1: implementation in `gitcopy/internal/copier` with an exported `Options` struct (five fields), production package `gitcopy` exporting only `New()` and a type alias, test-support package `gitcopy/gitcopytest` exporting `Options`, `New` (refusing empty scope or CA) and the local `Server`; guards: a `go/parser` import-guard test over every non-test Go file, the production-constructor test, and `go list -deps ./cmd/repops` in each slice's evidence; (b) the same exported test constructor behind a build tag (`//go:build repops_testsupport`), so the shipped build cannot compile it; cost: every test that uses it needs `go test -tags repops_testsupport ./...`, a plain `go test ./...` silently skips those files (AC-15, AC-16, AC-28, AC-29, the harness), and the CI and slice checks must always pass the tag; (c) host the `cli` dispatch, child and harness tests inside the copier test binary through exported `cli.Run` and `Deps` | **(a)**: compiles as written (Go's internal rule), keeps `go test ./...` complete, and its exported surface is fixed and named in the QA-A15 amendment (SQ-3). It is a **deviation from QA-A15's wording**, approved by the owner as the amendment text of SQ-3. (b) is the stricter alternative at the cost above; (c) loses the `cli` test seams (private view reader, `batch` seam), so AC-15, AC-17 and the harness would lose checks |
| D-7 | Shared dialog helpers | (a) `dialog.go` parameterized by command name and messages, visibility wrappers keep their text; (b) duplicate the three helpers for delete | **(a)**: one implementation of the cancel, discard and confirmation rules (S-8) for both commands; visibility tests unchanged as the evidence |
| D-8 | Copy-choice words (P-1) | (a) `copy` and `delete`; (b) `copy` and `nocopy`; (c) `keep` and `delete` | DEV recommended (a): the spec's example; distinct first letters; the typed count still guards the deletion. QA note: in a delete command `delete` means "no copy"; the "No local copy will be made." preview line and the typed count mitigate it; (b) is slightly less ambiguous. **Approved (D-065): (b) `copy` and `nocopy`** (the owner's choice, not the recommendation) |
| D-9 | Quoting of the `--git-dir` re-publish argument (D-064 OQ-9 (a)) | (a) one quoted token, `"--git-dir=<path>"`, with the quoting decision made on the path as today (§7 item 1); (b) quote the path only, `--git-dir="<path>"` | **(a)**: the existing per-shell analysis covers one whole argument; QA E5 showed (a) working in PowerShell 7, 5.1 and cmd, and (b) in PowerShell 5.1 and 7 for a simple path. The real-shell tests of slice 3 decide for hostile paths |
| D-10 | Slicing and authorization | (a) step zero plus the eight slices of §10, one PR each, with the D-061 D-7 standing authorization (commit and PR only after QA approves each slice, on its branch, after a secret and personal-data scan; merges stay with the owner), **including** step zero's spike folder and plan record after QA validates it (Q-7); (b) same slices, each commit and PR authorized one by one; (c) merge 4+5 and 6+7 into bigger PRs | **(a)**. The authorization is the owner's choice |
| D-11 | Documents amended after approval | ADR-0002 item 1 (`core/deletion`, `adapters/gitcopy` and its `internal/copier` and `gitcopytest` sub-packages), item 2 (`RepositoryGateway` gains the delete and the identifier read; `ports.GitCheck`); ADR-0005 item 2 (`DELETE /repos/{o}/{r}` and `GET /repositories/{id}` for the OQ-4 (d) state check only, with the undocumented-endpoint note); ADR-0006 (clone into a RepOps-created empty folder; item 6 "**the rename never replaces an existing entry**: no-replace rename, re-check table, directory-only removal" (QA-P5-1); item 4 "the reference lists are read completely and parsed strictly; any unexpected line fails" (QA-P5-2); the process mechanics of D-4; stall and size settings of D-5; item 7a's "kill not requested by RepOps" superseded only when the context is done, S-11 item 4); test strategy QA-A15 with the exact text of SQ-3 (D-6); README line | **Approve** |
| D-12 | No new dependency; step zero spike; harness as an env-gated test binary | (a) as described (§10.0, §11.1); (b) skip the spike and decide D-4 in slice 4 | **(a)**: D-4 changes how every git process starts; a failed assumption found in slice 4 would rework it |

## 14. Spec Questions, Issues and Open Questions

**Approved (D-065, 2026-12-10):** SQ-2, SQ-4, SQ-5, SQ-6 (with the Go-rule extension), SQ-7, SQ-8 and SQ-10 as spec clarifications, written into the spec by the PO marked "clarified by D-065"; the SQ-3 amendment text, applied to the test strategy; SQ-1 acknowledged (AC-26 stays partial until CI); SQ-9 needs no change. Q-1 and Q-2 are answered by these approvals; Q-3..Q-7 answered as recommended (below).

**Proposed clarifications of the approved spec, for the owner to approve and the PO to write** (the spec is Approved, D-064; this plan does not edit it and decides none of these silently):

- **SQ-1 (AC-26, full-disk fixture).** The real `No space left on device` text needs a size-limited volume; on Windows that needs administrator rights. QA notes the spec already allows "a size-limited volume or CI temporary file system", so **no spec text change** is needed: the owner only acknowledges that AC-26 stays **partial** until CI (Linux temporary file system recording, AC-36), and that until then the classifier is tested with the documented text labeled "scripted"; the slice 5 evidence says so. The long-path fixture is recorded locally. Optional (owner's choice): a one-time manual Windows recording on removable media.
- **SQ-2 (§4.10 item 10, settings list).** The plan adds `http.lowSpeedLimit` and `http.lowSpeedTime` (D-5) to the isolation settings, as the stall mechanism P-5 leaves to DEV, and test-only `http.sslCAInfo` and `http.schannelUseSSLCAInfo`. Proposed (QA agrees): the PO adds "and the stall settings of P-5" to spec §4.10 item 10; the test-only settings are covered by the QA-A15 amendment (SQ-3) and never set in production.
- **SQ-3 (P-12 versus the test strategy; QA-A15 amendment text).** AC-15, AC-16, AC-28, AC-29 and AC-35 need the real copier against a local server inside `cli` tests; the test strategy (QA-A15) says "There is no flag, environment variable or exported setter". Proposed amendment, to be added to the test strategy's "Keeping the test close to production (QA-A15)" list, word for word:

  > *Amended (UC-05, D-6):* The git adapter's scope base, test CA and test hooks are the fields `ScopeBase`, `CAFile`, `OnStart`, `CancelDelay` and `LowSpeedTime` of the exported `Options` struct of `internal/adapters/gitcopy/internal/copier`, which only packages under `internal/adapters/gitcopy/` can import (Go's internal-package rule). The production package `internal/adapters/gitcopy` exports only `New()`, which uses `copier.Production()` (scope `https://github.com/`, no CA, no hooks, `LowSpeedTime` 300 s), and a type alias of the copier. The test-support package `internal/adapters/gitcopy/gitcopytest` exports `Options` (the same five fields), `New`, which refuses an empty scope base or CA, and the local test server (`Server`, `ServerOptions`, `NewServer`, `Request`). It is imported only by `_test.go` files: an import-guard test parses the imports of every non-test Go file of the module and fails otherwise, a production-constructor test checks the production values, and `go list -deps ./cmd/repops` is recorded in each slice's evidence. No flag, environment variable or setter reachable from the shipped binary's code changes these values.
- **SQ-4 (S-11 item 4, normal exit while interrupted).** The spec says the result is interrupted "whatever ended it"; the plan reads this as including a git process that exited 0 after the context was done (A-1). Confirm.
- **SQ-5 (destination is a link).** The spec refuses a target or temporary entry that is a link or junction, but says nothing of a destination folder that is itself one (for example a folder redirected by a sync tool). Proposed: allowed, as the user's explicit choice, validated as a directory through `os.Stat`; containment is checked on the lexical path below it.
- **SQ-6 (Windows reserved names).** Microsoft's "Naming Files, Paths, and Namespaces" also reserves `COM¹`, `COM²`, `COM³`, `LPT¹`, `LPT²`, `LPT³` (confirmed by QA, QA-P5-10). Go's own rule also treats `CONIN$` and `CONOUT$` as devices and ignores trailing spaces before the extension (`CON .txt`). Repository names cannot contain any of these extras (ASCII segments without spaces or `$`), but a destination path segment can. Proposed: the S-5 folder refusal follows Go's rule plus the superscript names (new refusals, so the owner decides); the plan already aligns with Go's rule for the names the spec lists.
- **SQ-7 (probe removal failure).** If the [OQ-2] probe file or folder cannot be removed right after creation, the spec gives no message. Proposed: the folder is unusable, exit `1`, with the message naming the leftover probe path so the user can remove it ("the folder <path> cannot be used: a check file <probe> could not be removed; remove it; nothing was copied or deleted").
- **SQ-8 (AC-22 last sentence).** "Given a failure after the rename is injected" cannot be produced if nothing failable follows the rename (which is the requirement). Proposed reading (QA agrees; the PO rewords AC-22's last sentence): AC-22 is met by the review that no failable call follows the no-replace rename (AC-32) and by a test that a successful rename returns verified.
- **SQ-9 (UC-06 plan §4.3, "a 404 by name is never applied").** Not a conflict: under OQ-4 (d) "applied" needs the 404 by identifier too, and `EvidenceID` is the identifier queried. QA confirmed the reading; no change.
- **SQ-10 (revision 2; AC-32 review list and AC-25).** Proposed additions for the PO, following QA-P5-1 and QA-P5-2: AC-32 gains "the rename never replaces an existing entry, and the only removal in the destination is a directory-only removal of an empty directory"; AC-25 gains the case "a file, a link (junction on Windows) or a non-empty directory appears at the target during the clone"; AC-27 gains "a reference list that is larger than the capture limit, malformed, or holds a duplicate fails the copy". These are tests the plan adds anyway (§9.8); writing them into the spec makes them mandatory.

**Other observations (no spec change proposed):**

- [Evidence] `CopyInterrupted`'s comment says "git was terminated by RepOps", narrower than S-11 item 4; comment edit only (A-5).
- [Evidence] `selectRepositoriesFor` ignores `PermissionNeedsUpgrade` today; harmless because no caller passes `OpDelete` yet; fixed in slice 7 (§3.3).
- [Hypothesis] `git ls-remote --heads` is kept by git 2.54 without a warning (QA spec review §5.3); a later git that removes it in favor of `--branches` would fail every verification closed (never deleted). Re-run AC-15 on a new major git version (spec §10).
- The PoC-3 spike used `clone --mirror` and `taskkill`; D-032 replaced `--mirror` with `--bare`, and D-4 proposes a job object. The spike is evidence for the isolation and the test server only.

**Open questions for the owner**

**Answered (D-065, 2026-12-10):** Q-1 D-1..D-12 approved, D-8 with `copy` and `nocopy`; Q-2 the SQ items approved and acknowledged as stated above; Q-3 yes, the step zero spike may run (loopback only, no GitHub call, in `spikes/poc6-git-process/`), and QA validates its record before slice 4; Q-4 confirmed, the D-036 safeguard 2 check stays outside the AC-33 approval and needs its own approval of the exact command (D-037); Q-5 yes, one AC-07 test may create and remove one uniquely named folder `C:\repops-test-<random>` in the real drive root (exclusive creation, directory-only removal, nothing else written in `C:\`); Q-6 the empty-reference-list residual risk (QA-P5-17) is recorded as a **future spec item**, no change in #14; Q-7 yes, D-10's standing authorization also covers committing the step zero spike folder and its plan record after QA validates it.

- **Q-1** Approve D-1..D-12 (§13), including the D-5 values and the D-8 words.
- **Q-2** Approve SQ-2, SQ-4, SQ-5, SQ-6 (with the Go-rule extension), SQ-7, SQ-8 and SQ-10 as clarifications for the PO to write into the spec (SQ-6 adds refusals; SQ-7 adds a message; SQ-10 adds tests to ACs); acknowledge SQ-1 (AC-26 partial until CI); approve the SQ-3 amendment text of the test strategy.
- **Q-3** May DEV run the step zero spike (§10.0) on the development machine, loopback only, no GitHub call, in `spikes/poc6-git-process/`, with QA validating its record before slice 4?
- **Q-4** The D-036 safeguard 2 helper (§11.3) is written in slice 8 but run only after a separate approval of its exact command (D-037). Confirm that it stays out of the AC-33 approval.
- **Q-5** (QA-P5-15) AC-07's case "a missing folder directly under a drive root on Windows" needs a real drive root (`subst` does not reproduce the root's access rules). May the slice 7 test create and remove one uniquely named folder `C:\repops-test-<random>` (exclusive creation, directory-only removal in cleanup, nothing else written in `C:\`)? If not, the case becomes an owner manual step added to AC-34's procedure, and AC-07 is otherwise offline.
- **Q-6** (QA-P5-17, residual risk, spec level) "Both lists empty is a match" (H-5): if GitHub ever served an empty reference list for a repository that has content, the copy would verify empty and the repository would be deleted; the reference check would very likely see the same empty list. A cross-check (for example the GraphQL `Repository.isEmpty` field in the listing) would be a UC-02 listing change outside this plan. Should it become a future spec item? DEV records it as a Hypothesis-level risk (§17) and proposes no change in #14.
- **Q-7** (QA-P5-19) Does D-10's standing authorization also cover committing step zero (the spike folder with its own `go.mod`/`go.sum`, and the plan record) after QA validates it? DEV recommends yes.

## 15. AC Traceability

Levels: **O** offline fakes (CLI dispatch or unit); **S** offline (stub); **G** offline (real git); **P** child process; **R** review; **L** live; **M** manual; **CI**. "Slice" is where the AC is first fully covered.

| AC | Level | What is asserted | Slice |
|---|---|---|---|
| 01 | O | no credential, rejected, logged out: no upgrade, listing, prompt or repository request, nothing created, `1`; not a terminal: store not read; help without terminal; usage `2` | 7 |
| 02 | O | `repo`+`delete_repo`: no upgrade text, no device-code request; no `repo`: `1`, no upgrade, listing or preview | 7 |
| 03 | O | `repo` only: FR-04 text before the code, `repo delete_repo` requested, device flow and validation before the first listing page (gateway log order), new credential stored, notice, listing with the new token, prompts follow, `runBatch` gets upgraded session and earlier token | 7 |
| 04 | O | denied, abandoned, expired, interrupted: `4`, store unchanged, no listing; other account, missing scopes, rejected token, keychain write failure, network, rate limit, non-rate-limit 403: `1`, entry kept | 7 |
| 05 | O | store cancels the context inside the write: credential complete, S-3 message, no listing, `4`; interrupt during the listing after an upgrade: `1` | 7 |
| 06 | O | `copy`/`nocopy` any ASCII case with spaces; folder prompt only after `copy`; typo, `yes`, `1`, 4,097 bytes re-ask with selection kept; empty, EOF, Ctrl+C: `4`, nothing created | 6, 7 |
| 07 | O | existing writable, relative, quoted, missing with existing parent (drive-root case on Windows per Q-5: a real `C:\` test or an owner manual step): preview shows absolute path, nothing remains; file, unwritable, missing parent, control character, device path, ADS, trailing dot or space, `COM0`, `lpt1.txt`, `CON .txt`, `CONIN$` (and the SQ-6 superscript names if approved): `1`; a signal during validation wins over a failing check: `4`; empty, EOF, Ctrl+C: `4` | 6, 7 |
| 08 | O | 220 bytes accepted, 221 refused; non-ASCII over 220 bytes refused; longest name used; no check when `GOOS` is not Windows; the 220/221 boundary also at a drive root (`C:\`) and a UNC share root, computed with `filepath.Join` as the copier does (QA-P5-11) | 6 |
| 09 | O, G | git missing or below 2.32: `1` before the preview; isolation folders in `os.TempDir()` removed; "delete completely": no `CheckGit` call, no git process | 4 (adapter), 7 |
| 10 | O | F5 with copy: operation, 5, folder, full names with visibility and markers, no skipped line, four BR-08 statements, BR-12 once with `alpha` and `epsilon` marked; without copy: no-copy line; `beta`+`gamma`: no BR-12; 150 names and a 100-char name in full (content, slice 6); no request after the listing (through dispatch, slice 7; QA-P5-15) | 6, 7 |
| 11 | O | permanence and 4 in the prompt; `4`, ` 4 `, CRLF, U+00A0 accepted; `3`, `5`, `yes`, `y`, `04`, `+4`, `4.0`, non-ASCII four, empty: `4`, no second prompt (unit, slice 6); "nothing sent after the listing, nothing created" through dispatch (slice 7) | 6, 7 |
| 12 | O | stale `4\n` discarded before the prompt write; paste at the copy choice: folder prompt waits; exact line to `Confirm`; 4,095 spaces + `4` + `x\n` cancels at the confirmation and re-asks at the choice, reader consumed through `\n` (counting reader); `bufio` mutant fails case 2 (slice 6); the dispatch-level parts that need the command (slice 7) | 6, 7 |
| 13 | O, P, CI | every cancel: no request after the listing, no copy, nothing on disk, store unchanged, no report, `4`; read error `1`; signal at each prompt, during preview, validation and git check; real Ctrl+Break child on Windows (else "not verified"); SIGINT/SIGTERM in CI | 6, 7, 8 |
| 14 | O | `alpha`, `beta` without copy: per repository `GET` then one bodiless `DELETE`, second `DELETE` at least 1 s later with the wait before the revalidation, progress lines, 2 `succeeded`, no copy path or restore lines, `0` (`synctest`, test-only selection step) | 2 (core), 7 |
| 15 | G, O | real copier through dispatch, destination with a space: order revalidation, clone, verification, rename, spacing, reference check, final revalidation, `DELETE`; copies equal the server's refs; `epsilon` empty copy; no `.repops-incomplete`; absolute copy paths; restore lines once; `git clone` line run in a real shell gives `main`, `feature/x`, both tags; re-publish lines pushed to a throwaway bare remote without and with `safe.bareRepository=explicit`, the setting given to the real shell's git through `GIT_CONFIG_COUNT=1`, `GIT_CONFIG_KEY_0=safe.bareRepository`, `GIT_CONFIG_VALUE_0=explicit` in that shell's environment, with one control run in which the old `git -C <copy> push` form fails with "cannot use bare repository" so the setting is shown in effect (QA-P5-15) | 7 |
| 16 | G, O | copy of repository 2 of 3 fails: no `DELETE` for it, "local copy failed" with detail and folder, 1 and 3 deleted, `3` | 7 |
| 17 | O | `batch` seam: once after `Confirm`; upgraded session + earlier token / guard session + empty; `GOOS`; confirmed set; real operation with matching `Kind()` incl. folder; copier only with a copy; never on cancel; earlier token in no output | 7 |
| 18 | S | 204 `succeeded` no state check; 200, 202, 500, unreadable, timeout: one state check; 307 "changed since preview", `Location` not requested; 404; SSO stop; probed 403 repository-specific and missing-scope stop; 409, 422 "refused by GitHub"; one bodiless `DELETE` without idempotency header each | 1 (adapter), 2 |
| 19 | S | the fourteen read-1/read-2 cases of option (d); name read only after a 404 by id; at most two reads; one `DELETE` | 2 |
| 20 | S | `h2` offered, HTTP/1.1 negotiated for `DELETE` and both reads; one `DELETE` on a dropped connection; two connections for two requests; allowlist valid forms allowed, invalid names, ids and other paths or methods blocked before a connection; blocked `DELETE` `NotSent` | 1 |
| 21 | O, S | other id, name, fork, visibility: "changed since preview"; missing `fork`/`archived`, `internal`, disagreement: "revalidation could not be completed"; archived change proceeds; no copy or `DELETE` on failures; interrupt in the read: `context.Canceled`, "interrupted"; `DELETE`, state check, probe on a detached context with a deadline | 2 |
| 22 | G | verified result rules (QA-V86, V87); folder reported on every non-verified result (QA-V88); `onTempFolder` before creation; pre-check starts no git and creates nothing; cancel during clone and reference check: interrupted, process tree gone, folder exists, target absent; external kill with context done: interrupted; not done: unclassified; rename is the last failable step (SQ-8) | 4, 5 |
| 23 | G | sentinel scans (§9.4); hostile settings with controls (§9.5); redirect not followed; `http://`, `file://` refused; no prompt on 401 | 4 |
| 24 | G | hostile repository content: bare, no working tree, no request to the submodule path or an LFS endpoint, no marker file, copy verifies and is deleted | 5 |
| 25 | G, O | each folder case of §5.5 in one batch with its exact detail; link and junction never followed; existing folders untouched; full disk and path-length during clone scripted; **rename race** (QA-P5-1): a file, a link (junction on Windows) or a non-empty directory appearing at the target while the clone is held gives "local copy failed" with the local detail, the folder reported, the file's bytes unchanged, no `DELETE` (an empty directory is the positive control); entry-type allowlist (junction as `ModeIrregular`) | 4, 5 |
| 26 | G, S | git 401, 403 (three probe results), 404, network, `remote:` text, unclassified, 301 on clone and on reference check; real stderr fixtures with the git version; full-disk fixture per SQ-1: **AC-26 stays partial until CI**, and the slice 5 evidence says so (QA-P5-15) | 5 (partial), CI |
| 27 | G | push between clone and verification: "copy verification failed"; push after the copy (new commit, new branch, deleted tag, moved tag): "changed since preview" with copy path, no `DELETE`; `^{}` and `HEAD` never mismatch; strict lists (QA-P5-2): a list over the capture cap with a missing reference beyond it, a malformed line, a duplicate, mixed hash lengths and a non-zero exit each fail closed, in the copy and in the reference check | 5 |
| 28 | P | §9.7 Ctrl+Break during a real clone, Windows with a console | 8 |
| 29 | P | §9.7 kill during a real clone; observation of survivors | 8 |
| 30 | O, G | the eight sub-items with the real operation, the real copier, the stub or fakes, and the real executor | 7 |
| 31 | O | hostile text and every sentinel form in prompts, preview, progress, report, restore lines, errors; one line each; restore path real and quoted, or placeholder | 6, 7 |
| 32 | R | the AC-32 review list, incl. one `Confirm`, one `Execute` caller, earlier token and `GOOS` reach `batchConfig`, bodiless `DELETE`, no retry or redirect, no default choice, disk writes before confirmation limited to OQ-2 and the git check's temporary folders, no recursive removal in the destination, no `safe.directory`, segment and suffix checks, URL from the snapshot, rename last, **the rename never replaces an existing entry** and the only removal in the destination is directory-only (QA-P5-1), reference lists read completely and parsed strictly (QA-P5-2), `gitcopytest` imported only by test files (import guard, D-6), English messages with next steps, constants | 7 |
| 33 | L | §11.2 and spec §7 Pre, D0..D7, inventory | after 8, owner |
| 34 | M | spec "Manual steps A" with the harness (copy `fake`) | after 8, owner |
| 35 | M | spec "Manual steps B" with the harness (copy `real`) and the deletion log | after 8, owner |
| 36 | CI | §11.4 | CI (D-025) |
| 37 | O, G | suffix names refused before the preview with a copy, both casings, either order; deletable without a copy; copier refuses the suffix before git; existing complete `alpha.repops-incomplete` folder: `alpha` fails "incomplete copy folder already exists", folder untouched and reported | 5 (copier), 6 (refusal), 7 |

### 15.1 UC-06 slice 6 re-verification list (validation section 10), item by item

| Item | Where in this plan | Status |
|---|---|---|
| 1 call site: `Deps.GOOS`, session, **earlier token passed** | §3.3, §6, AC-17 | Covered in slice 7 |
| 2 real `Operation` and `LocalCopier` meet QA-V93; "no verified copy folder exists" after a kill | AC-21 (operation), AC-22, AC-29 (copier) | Covered in slices 2, 5, 8 |
| 3 Unix child tests, SIGPIPE, `-race` | AC-36 | Not verified until CI |
| 4 real closed pipe on Windows | AC-35 B3, standard error only (OQ-8) | Harness, owner |
| 5 owner's look: wrapping, notice, Ctrl+C, restore commands pasted in PowerShell, cmd, bash | AC-35 B1, B2 | Owner |
| 6 report with real copy paths and `local copy:` lines | AC-15, AC-31, AC-35 B2 | Covered in slice 7, owner |
| 7 declined confirmation is `4` | AC-11, AC-13, AC-33 D2, AC-34 | Covered |
| 8 QA-V86, QA-V93 copier half; QA-V94 stays a `text` follow-up | AC-22 | Covered in slice 5 |
| 9 owner's gate on QA-V104, V107 | D-059 | Done, unrelated |

## 16. Dependency Graph and Layering (ADR-0002)

```
cmd/repops             -> cli, adapters/github, adapters/gitcopy, adapters/keychain, core/ports   (the only os.Exit)
cli                    -> core/{auth,deletion,exec,listing,model,plan,ports,selection,status,text,visibility}
core/deletion (new)    -> core/{exec,plan,ports,model}
core/exec              -> core/{auth,plan,ports,status,model,text}                                (unchanged)
adapters/gitcopy (new) -> adapters/gitcopy/internal/copier                                     (New() and a type alias only)
  internal/copier (new) -> core/{ports,model,text}, golang.org/x/sys/{windows,unix} (per-OS files)
  gitcopytest (new)    -> adapters/gitcopy, adapters/gitcopy/internal/copier; imported by _test.go files only (D-6)
adapters/github        -> core/{ports,text}
  (its tests also import core/{exec,plan,deletion,visibility}, testfakes)
testfakes              -> core/ports
```

- `core` imports no adapter, no `cli`, no terminal library; `cli` imports no adapter (the `cli` test files import `gitcopytest` under D-6). Wiring is `cmd/repops/main.go`: `g := github.New(); c := gitcopy.New(); Deps{Gateway: g, Repositories: g, Copier: c, Git: c, ...}`; the production-wiring test asserts that `Copier` and `Git` are the same non-nil value, like `Gateway` and `Repositories`.
- `go list -deps ./cmd/repops` shows no new module and no `gitcopytest` (D-6, D-12). `os.Exit` only in `cmd/repops` in non-test files (AC-32 grep).

## 17. Risks and Limitations

| Risk | Mitigation |
|---|---|
| Irreversibility: a defect deletes a repository without a verified copy or deletes the wrong one | The UC-06 gate is reused unchanged (one `Change` call site, positive evidence only, copy and reference check before the final revalidation) [Implemented]; the copier reports verified only after the rename; contract tests for QA-V86/87/88/93; AC-15, AC-16, AC-22, AC-27 with real git; the live run only on machine-account fixtures with the abort rule and the inventory |
| The undocumented `GET /repositories/{id}` changes behavior | Option (d) needs the documented read by name to agree before `succeeded`; a 200 by id only produces "change not applied" (a failure, never a false success) |
| git version differences: stderr patterns, the 220 limit, `--heads`, `safe.bareRepository`, ownership check (H-6) | Patterns recorded with the git version (D-036 safeguard 3); conservative unclassified outcome; path-limit boundary test in CI; re-publish lines with `--git-dir`; re-run AC-15, AC-23, AC-24 on a new major git version (spec §10); every unexpected git result fails closed (never deleted) |
| Windows console signals reach git (H-4) | `CREATE_NO_WINDOW` (D-4, step zero Z-2); safety does not depend on it: the interrupted rule (§5.7) gives the same outcome whichever process ends git |
| Job object or suspended start does not work as designed | Step zero Z-1 before slice 4; fallback D-4 (b) reported to the owner |
| A git process outlives RepOps (kill, closed window) and keeps the token in its environment | Job object kill-on-close on Windows (D-4); `Pdeathsig` for the direct child on Linux; spec §10 limitation otherwise; it cannot rename, so nothing is deleted |
| Ownership check (H-6) refuses copies on network or FAT drives | Verification then fails closed (not deleted); recorded limitation; UNC accepted (A-8) |
| The final rename destroys a user's file that appeared at the target during the clone (QA-P5-1; `os.Rename` replaces a file on Windows, reproduced by QA) | No-replace rename (`MoveFileEx` without the replace flag on Windows, `RENAME_NOREPLACE` / `RENAME_EXCL` on Linux / macOS), re-check table right before it, directory-only removal of an empty directory only; real-git race test (§9.8); AC-32 review item; ADR-0006 item 6 amendment (D-11) |
| The verification compares truncated or leniently parsed lists and a missing reference goes unseen (QA-P5-2, BR-10) | Exit 0 of both commands, complete standard output (over the cap is a failure), strict grammar with one hash length, duplicates and unknown lines fail; tests over the cap, malformed, duplicate (§9.8) |
| A same-user process races the folder checks (TOCTOU) | Exclusive `os.Mkdir` of the temporary folder (A-9), entry-type allowlist, re-check and no-replace rename; residual on Unix fallbacks only (A-12); same-user attacks are outside the ADR-0004 threat model |
| A server quiet period longer than `lowSpeedTime` without keepalives aborts the clone of a very large repository every time (QA-P5-6) [Hypothesis about GitHub] | Fail closed (not deleted); observed against `git http-backend` in Z-5b; the value is the owner's (D-5); the user can choose "delete completely" after copying another way |
| GitHub serves an empty reference list for a repository with content, so an empty copy verifies (QA-P5-17) [Hypothesis, residual] | Not mitigated in #14; Q-6 asks the owner whether a cross-check becomes a future spec item |
| Linux `Pdeathsig` fires when the creating OS thread exits (QA-P5-7) | git started from a goroutine holding `runtime.LockOSThread` until `Wait`; a premature kill would be unclassified with the context not done, never deleted |
| The test-support surface (`gitcopytest`, `internal/copier.Options`) is reached by production code | Go's internal rule, the `go/parser` import guard, the production-constructor test, `go list -deps` in the evidence (D-6, SQ-3) |
| Real-git tests are slow or flaky (throttled server, child processes) | Small batches, generous timeouts with explicit failure messages, process-tree cleanup in every test, leak checks for git processes by PID |
| The re-publish form breaks a shell | Real-shell argv tests in slice 3 for PowerShell 7, 5.1, cmd, sh (D-9); placeholder when a path cannot be quoted safely [Implemented] |
| Full-disk real stderr cannot be produced on Windows without admin rights | SQ-1: Linux CI recording; scripted text labeled until then |
| Type-ahead window between discard and prompt | Accepted limitation (UC-04 §10); AC-34 steps 5, 6 |
| No CI; Windows only | D-025; AC-36 waits for CI; the Unix pieces are compiled and vetted for linux and darwin |
| Live and manual ACs cannot be done by DEV or QA | §11; owner-run, evidence on #14 |

## 18. QA-Finding Traceability

Revision 1 carried the findings below; revision 2 adds the [QA plan review](../../qa/plan-review-uc-05.md) disposition in §18.1.

| Finding | Where |
|---|---|
| QA-S5-1 (suffix collision) | §3.6, §5.5 step 1, AC-37 |
| QA-S5-2 (undocumented endpoint, option (d)) | §4.5, §4.6, §17 |
| QA-S5-3, QA-S5-27 (console signals, H-4) | §5.4, D-4, §10.0 Z-2, AC-28 |
| QA-S5-4 (disk writes before confirmation, non-recursive removal) | §3.5, §3.7, §5.5 step 7, AC-32 |
| QA-S5-5 (inventory, abort rule) | §11.2 |
| QA-S5-6 (context done means interrupted) | §5.7, §9.8, A-1, SQ-4 |
| QA-S5-7, OQ-9 (re-publish form) | §7, D-9 |
| QA-S5-8 (notes and replace refs) | §3.8 statement 2 |
| QA-S5-9 (template, hooks path, TLS settings, `GCM_INTERACTIVE`) | §5.3, §9.5 |
| QA-S5-10 (orphaned git) | §5.4, D-4, AC-29 |
| QA-S5-11 (single-segment owner and name in the copier) | §5.5 step 1 |
| QA-S5-12 (409) | §4.2, AC-18 |
| QA-S5-13 (probe folder, missing parent) | §3.5 |
| QA-S5-14 (quotes, Windows path forms) | §3.5, SQ-6 |
| QA-S5-15 (real stderr fixtures) | §9.6, SQ-1 |
| QA-S5-16 (rename last) | §5.5 step 7, SQ-8 |
| QA-S5-17, QA-S5-29 (next steps) | §7 item 2 |
| QA-S5-18 (functional minimum, new major git) | §5.2, §14, §17 |
| QA-S5-19 (empty destination remains, `http.proxy` ignored) | §5.5 step 2, §5.3 |
| QA-S5-20 (H-7) | §5.5 (folder checks are the guarantee) |
| QA-S5-21 (real signals in CI) | §11.4 |
| QA-S5-23 (ownership check unverified) | §10.0 Z-4, §17 |
| QA-S5-24 (301 on clone and reference check) | §9.3, AC-26 |
| QA-V86, QA-V87, QA-V88 residual, QA-V93 copier half | §5.5, §9.8, AC-22 |
| QA-V93 operation half | §4.3, AC-21 |
| UC-06 slice 6 section 10 | §15.1 |
| D-051, QA-S3-16 (type-ahead discard), D-062 items 1, 2, 5 | §3.4, §3.9 (shared reader), §9.7 |
| D-040 (FR-03, FR-33, AC-32b) | §3.3, AC-01..AC-05, AC-33 |
| QA-U2-6 (comment wording in `exec/operation.go`) | not changed by #14; `ports/copier.go` comment edit only (A-5) |

### 18.1 QA plan review disposition (revision 2)

All findings are adopted as plan text; none is rejected. Items that need the owner are listed as D-n, SQ-n or Q-n.

| Finding | Where |
|---|---|
| QA-P5-1 (blocking: rename can replace a file) | §5.5 step 7 (re-check table, no-replace rename per OS, directory-only removal), §3.5 check 4 (directory-only probe removal), §9.8 (rename-race test), A-12, §15 AC-25 and AC-32, §17, D-11 (ADR-0006 item 6), SQ-10 |
| QA-P5-2 (blocking: comparison can fail open) | §5.4 (output capture), §5.5 step 6 (exit 0, complete output, strict grammar), §5.6, §9.8 (over-cap, malformed, duplicate, mixed length, non-zero exit), A-13, §15 AC-27 and AC-32, §17, D-5, D-11, SQ-10 |
| QA-P5-3 (blocking: D-6 not buildable) | §5.1 (three packages, exact exported surface, what the `cli` tests use, guards), §2, §9.3, §9.7, §9.8, §16, D-6 (with option (b)'s cost), SQ-3 (amendment text) |
| QA-P5-4 (D-9 through `quotePath`) | §7 item 1, D-9 |
| QA-P5-5 (step zero additions, Z-7 expectation, QA validation) | §10.0 (Z-1b..Z-1e, Z-2b, Z-4 ownership, Z-5b, Z-7 both cases, QA observations cited), §5.2 |
| QA-P5-6 (D-5 gaps) | §5.4 (timeout classes, `LowSpeedTime` option, quiet-period limitation), §5.7, D-5, §17 |
| QA-P5-7 (`Pdeathsig`) | §5.4 table, D-4, §17 |
| QA-P5-8 (entry checks) | §5.5 step 3 (allowlist, junction as `ModeIrregular`, file as temporary entry per the spec row, type before `onTempFolder`) |
| QA-P5-9 (compile impact, file list, `TestRepositorySteps`) | §2, §4.2, §10.1 slice 1 |
| QA-P5-10 (reserved names) | §3.5 rule 3, §5.5 step 1, SQ-6, §15 AC-07 |
| QA-P5-11 (220-byte check at a root) | §3.5 check 3, §5.5 step 1, §15 AC-08 |
| QA-P5-12 (working folder, ceiling wording) | §5.3 |
| QA-P5-13 (signal precedence) | §3.5, §3.7, §5.2, §15 AC-07 |
| QA-P5-14 (test server details, proxies) | §9.3, §5.3 "Proxies in tests", §9.4 |
| QA-P5-15 (AC mapping) | §10.1 slices 6 and 7, §15 AC-07, AC-10, AC-11, AC-12, AC-15, AC-26, Q-5 |
| QA-P5-16 (classifier paths, `.exe` case, failure paths after `Start`) | §5.8, §5.2, §5.4 |
| QA-P5-17 (empty-list residual risk) | Q-6, §17 (owner decides whether it becomes a future spec item) |
| QA-P5-18 (labels, hidden Unicode) | §4.2 and §5.2 evidence corrected; QA observations labeled [Evidence, QA E-n]; hidden-Unicode scan repeated for revision 2 |
| QA-P5-19 (step zero commit scope) | §10.1 authorization, D-10, Q-7 |

## 19. References

[Spec](../../specs/uc-05-delete-repositories.md); [QA spec review](../../qa/spec-review-uc-05.md); [QA plan review](../../qa/plan-review-uc-05.md); [UC-06 spec](../../specs/uc-06-execution-safety-and-report.md) §4.3..§4.12, §6; [UC-06 plan](uc-06-implementation-plan.md) §3, §4.3, §4.4, §6.2, §6.7, §7.1; [UC-04 plan](uc-04-implementation-plan.md) §3, §4, §5, §9, §10; [UC-01 spec](../../specs/uc-01-connect-github-account.md) §4.5, §4.6; [UC-06 slice 3](../../qa/validation-uc-06-slice-3.md), [slice 4](../../qa/validation-uc-06-slice-4.md), [slice 6](../../qa/validation-uc-06-slice-6.md) validations; [UC-04 step zero](../../qa/validation-uc-04-step0.md) and [slice 6](../../qa/validation-uc-04-slice-6.md) validations; [ADR-0002](../adr/0002-architecture-style.md), [ADR-0004](../adr/0004-credential-storage.md), [ADR-0005](../adr/0005-github-api-access.md), [ADR-0006](../adr/0006-local-copy-system-git.md), [ADR-0007](../adr/0007-interactive-selection-ui.md), [ADR-0008](../adr/0008-exit-status-codes.md); [test strategy](../test-strategy.md); [PoC plan](../poc-plan.md); [decisions](../../decisions.md) D-029..D-037, D-040, D-045, D-054..D-064.
