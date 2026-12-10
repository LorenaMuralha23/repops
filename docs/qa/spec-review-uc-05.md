# QA Spec Review: UC-05 Delete Repositories in Bulk, with an Optional Local Copy

- **Spec:** [uc-05-delete-repositories.md](../specs/uc-05-delete-repositories.md), Draft revision 1, 2026-12-10 (uncommitted on `docs/14-uc-05-spec`), plus the edits to `docs/specs/README.md` (index row) and `docs/project-status.md` (pending decisions, key documents)
- **Issue:** [#14](https://github.com/LorenaMuralha23/repops/issues/14) (body and the D-040 orchestrator comment)
- **Review date:** 2026-12-10
- **Type:** document review only. Nothing was run against GitHub, no credential was used, and no behavior of RepOps is validated. The spec was not edited.
- **Compared with:** requirements.md (FR-03, FR-04, FR-13, FR-14, FR-20..FR-38), business-rules.md (BR-03..BR-05, BR-08..BR-20, TQ-1..TQ-4), mvp.md, the UC-06 spec (§4.1..§4.12, §5, §6) and plan (§3, §4.3, §4.4, §6.7, §7.1, §14), the UC-04 spec and plan, the UC-01 spec (§4.5, §4.6, AC-32b, D-045), ADR-0002, ADR-0005 (PoC-4 outcome), ADR-0006 (all items, PoC-3/PoC-4 sections), the PoC-3 spike (`gitenv.go`), the PoC plan, the UC-06 slice 3, 4 and 6 validations (QA-V86..V93, section 10), decisions D-017..D-063, the specs README, and the real code: `internal/core/exec/{execute,copy,change,revalidate,operation}.go`, `internal/core/ports/copier.go`, `internal/core/plan/operation.go`, `internal/core/visibility/operation.go`, `internal/adapters/github/{client,repository}.go`, `internal/cli/{access,batch,restore,visibility}.go`.
- **External documentation** fetched on 2026-12-10: GitHub REST "Delete a repository"; git-scm `git-clone` and `git-config` (`safe.directory`, `safe.bareRepository`, ENVIRONMENT); Microsoft Learn "CTRL+C and CTRL+BREAK Signals". Results in section 5.
- **Local experiments** (git 2.54.0.windows.1, throwaway repositories in the session scratchpad, `file` transport only, no network, nothing versioned): section 5.3.

## 1. Verdict

**REJECT. Changes required before the owner approval. All are spec text changes; none needs a product amendment except where an OQ already asks the owner.**

The spec is careful and close to approvable. The declared `Operation` fits the real `exec.Operation` (`Read`, `Change` with `ChangeAccepted` only for 204, `CheckState` with `EvidenceID`), the delete gate it relies on is real (`exec.accepted` refuses a deletion with copy without a copier; `process` reaches `change` only after `CopyVerified` with a path, `RefsMatch` and a second positive revalidation), the case-sensitive identity comparison in `exec.compare` makes a case-only rename "changed since preview", the 307 is never followed, and nearly every FR/BR and UC-06/UC-01 carry-over item has an AC with a level.

Six findings are blocking:

1. a repository named `<x>.repops-incomplete` collides with the temporary folder of repository `<x>`, and the specified flow then tells the user to remove what is really the only verified copy of an already deleted repository (QA-S5-1);
2. the recommended state check treats a 404 from an **undocumented** endpoint as proof of deletion, which the spec does not disclose and which ADR-0005 itself refused to rely on (QA-S5-2);
3. H-4 and AC-28 rest on a premise that Microsoft's documentation contradicts (keyboard Ctrl+Break and console close reach every process attached to the console, whatever its process group) (QA-S5-3);
4. two internal contradictions that AC-32 would fail on ("nothing created on disk before the confirmation" vs the isolated git version check; "never deletes a folder" vs removing an empty target) (QA-S5-4);
5. the live AC-33 has a pass criterion with no method and no "stop if the preview is not exactly the fixtures" step (QA-S5-5);
6. the copier contract does not say what the copier reports when the context is done but git died on its own, so the "interrupted, never unclassified" rule is not implementable as written on Windows (QA-S5-6, tied to QA-S5-3).

**BR-10 itself holds in the specified flow** at every point I could construct (section 6.1), except QA-S5-1, which does not delete a repository without a copy but can lead the user to destroy the copy afterwards.

## 2. Blocking findings

| ID | Where | Finding | Required change |
|---|---|---|---|
| QA-S5-1 | §3 (temporary copy folder), §4.9 folder table, ADR-0006 item 6, UC-06 §6 "local copy failed" next step | **Temporary-name collision between two repositories, or with an earlier run.** GitHub names allow letters, digits, `.`, `-` and `_`, so `alpha.repops-incomplete` is a valid repository name. Batch `[alpha.repops-incomplete, alpha]` into one destination: the first is copied, verified, renamed to `<dest>/alpha.repops-incomplete` and **deleted on GitHub**. Then `alpha`'s pre-check finds `<dest>/alpha.repops-incomplete` and reports "incomplete copy folder already exists"; `onTempFolder` announces it, `exec.copyRepository` writes it into `entry.IncompleteFolder`, the report lists it under "incomplete copy folder", and the UC-06 next step says "remove an incomplete folder yourself". The same happens when the folder is a verified copy from an earlier run. Following RepOps' own advice destroys the only copy of a deleted repository. On case-insensitive file systems the suffix also matches in any letter case. Not caught by the containment, reserved-name or symbolic-link checks | Add a pre-check: a repository whose name ends with `.repops-incomplete` (ASCII case-insensitive) cannot be copied (detail "invalid folder name", or a named new detail, which needs owner approval as UC-06 §4.11 is closed). It is still deletable with "delete completely". Prefer refusing it **before the preview** as well, with the folder validation (one line naming it), so the user is not surprised at execution. Add an AC (one batch with both names in both orders, and one with an earlier verified copy named so). Record in §8 |
| QA-S5-2 | §4.11 state check, OQ-4, H-2, §10 | **The recommended `succeeded` rests on an undocumented endpoint, and the spec does not say so.** GitHub's "Delete a repository" page documents 204, 307, 403, 404 and 409 and no `GET /repositories/{id}`; ADR-0005's alternatives table says writes by `/repositories/{id}` are "undocumented, so not relied on". PoC-4 observed the read once. With option (a), a change of that endpoint to answer 404 for everything would turn **every ambiguous deletion into `succeeded`**, silently. The H-2 residual (transfer misread as deletion) is also avoidable: a transfer or rename answers 301 by name, a deletion 404 by name and by identifier (PoC-4 W7 saw both) | State in §4.11 and OQ-4 that the endpoint is undocumented (cite ADR-0005). Add option (d) to OQ-4 and, in QA's opinion, recommend it: two read-only reads, `GET /repositories/{id}` and the documented `GET /repos/{owner}/{name}`; `succeeded` only when **both** are 404; `failed` "change not applied" only for a 200 by identifier with the confirmed `id`; anything else `unknown`. Within BR-20 (state checks are read-only and not retries, BR-11) and UC-06 §4.10 (positive evidence about the confirmed identifier). Adjust AC-19, the allowlist line and the H-2 wording. If the owner keeps (a), §10 must say the reading depends on undocumented behavior |
| QA-S5-3 | §4.10 item 7, H-4, AC-28, AC-35 B1 | **H-4's premise is contradicted by the vendor documentation.** Microsoft: Ctrl+C and Ctrl+Break typed at the keyboard "are passed to all console processes that are attached to the console (Detached processes are not affected)", and "CTRL+BREAK is always treated as a signal". A new process group only inherits the "ignore Ctrl+C" flag; it does not stop keyboard Ctrl+Break or a console close from reaching git. AC-28 sends Ctrl+Break and requires that "the git process did not die from the console signal on its own": with a process group alone this is expected to fail | Rewrite H-4: only a git started **without the console** (detached or with no window, P-5) is unaffected; a process group stops keyboard Ctrl+C at most. Make the outcome independent of which process ends git (QA-S5-6). In AC-28 require the outcome ("interrupted", not unclassified, not deleted, folder reported) and keep "git did not die on its own" as an observation |
| QA-S5-4 | §4.4 last paragraph, §4.10 items 10..11, §9 S-10 bullet, AC-32 | **Two contradictions that AC-32 would fail on.** (a) "Nothing is created on disk before the confirmation" (§4.4, §9) and AC-32 "nothing writes to disk before the confirmation except OQ-2's probe", while the git check runs before the preview and item 11 says git **always** runs from an empty RepOps temporary folder, with `HOME` and `GIT_CONFIG_GLOBAL` in another temporary folder (the PoC-3 spike's `gitVersion` creates `repops-gitenv-*` for exactly this). (b) §9: RepOps "never deletes a folder", while §4.9 and ADR-0006 item 6 remove an existing empty target before the rename, and the isolation folders must be removed | (a) Either allow the isolation folder in the OS temporary location (created and removed by RepOps, never in the destination) and say so in §4.4, §9 and AC-32, or state that `git --version` runs with the allowlisted environment from an existing neutral folder and nothing is created. (b) Reword §9 ("never deletes a copy, a temporary copy folder or anything it did not create; the only removal in the destination is an **empty** target, by a non-recursive removal that fails if the folder is not empty") and add to AC-32 that the copier has no recursive removal in the destination |
| QA-S5-5 | §7 AC-33, live procedure | **The live pass criterion "nothing outside the approved fixtures changed" has no method, and there is no abort rule at the preview.** On the machine account the selection view lists every repository (UC-04 and PoC fixtures included); one wrong key in D3 or D5 deletes a repository that is not a fixture. The typed count does not protect against a wrong selection of the same size | Add (1) an inventory of the machine account's repositories (names, from the browser) before D0 and after D7, compared as the pass method; (2) in D2..D5 an explicit check "the preview lists exactly <fixtures>; otherwise type a wrong answer (exit `4`) and stop"; (3) the expected full names `yeahOkLu23/<fixture>` in each preview, which also proves the account before every write |
| QA-S5-6 | §4.10 items 4, 6, 7; AC-22 | **The copier rule for an interrupted copy is not decidable as written.** Item 4 says a copy "cut short by the context" returns interrupted; item 7 tries to guarantee that only RepOps ends git. When git dies on its own from a console event (QA-S5-3) or a window close while the context is also done, the copier must still pick one status, and today ADR-0006 item 7a lists "a process kill not requested by RepOps" as **unclassified** | Add one rule: if the context is done when the git process ends, by whatever cause, the result is "interrupted" (and the temporary folder is returned); a git failure with the context not done follows ADR-0006 item 7. Say it supersedes item 7a's "kill not requested" only in that case. AC-22 adds the case "git terminated by an external kill while the context is done" |

## 3. Non-blocking findings

| ID | Where | Finding | Suggested change |
|---|---|---|---|
| QA-S5-7 | UC-06 restore commands (delivered `internal/cli/restore.go`), §4.6 item 3, AC-15, AC-35 B2 | **The re-publish commands fail under `safe.bareRepository=explicit`**, which git's documentation says "will be the default in Git 3.0" and which users may already set. Verified locally: `git -C <copy> push ... --all` gives "fatal: cannot use bare repository ... (safe.bareRepository is 'explicit')"; `git --git-dir=<copy> push ... --all` works; `git clone <copy> <folder>` works. BR-08's `git push <new-remote> --all` run inside the copy fails the same way | Not a UC-05 spec defect, but #14 is where the commands are shown for real. Raise to the owner: switch the report form to `git --git-dir=<copy> push ...` (UC-06 change, D-056 D-3) and amend BR-08's wording accordingly. Make AC-15 also run the two push lines against a throwaway bare remote |
| QA-S5-8 | §4.9 "What is copied", §4.6 BR-08 statements, S-9 | Verified locally: a bare clone omits `refs/notes/*` and `refs/replace/*` while `ls-remote` without filters shows them. The spec records it only in §10, which the user never sees before confirming | Keep BR-08 unamended (S-9), but add to the BR-08 warning constant "other references, for example notes, are not included" (S-7 detail, no rule change) |
| QA-S5-9 | AC-23, §4.10 item 10 | The hostile-setting list omits settings that can run code or change what is fetched during a clone: `GIT_TEMPLATE_DIR` and `init.templateDir` (a template can install hooks into the new repository; whether a hook such as `reference-transaction` runs during `clone` was not verified here), `core.hooksPath`, `GIT_EXEC_PATH`, `GIT_SSL_NO_VERIFY`, `http.sslVerify=false` in a global config, `remote.origin.partialclonefilter`/`clone.*` defaults. The isolation should already cover all of them (allowlist environment, no global or system config) | Add them to AC-23 with control runs, so the evidence shows each one is ignored. Mention `GCM_INTERACTIVE=never` (set by the PoC-3 spike, not listed in item 10) or state why it is not needed |
| QA-S5-10 | §4.9, AC-29, P-5 | **An orphaned git process can outlive RepOps** after a kill, a crash or a closed window (Windows does not end child processes with their parent; Unix children survive a SIGKILL of the parent). It keeps the token in its environment and keeps transferring after RepOps is gone. Safe for BR-10 (nothing is renamed, so the folder stays `.repops-incomplete`) but it extends the ADR-0006 accepted risk beyond RepOps' lifetime | P-5: a Windows job object with kill-on-close and a Unix process-group kill on every exit path. AC-29 and AC-35 B4: observe whether a git process of that run remains, as an observation |
| QA-S5-11 | §4.9, §4.11 S-13 | Segment validation is specified for the API path only. The clone URL `https://github.com/<owner>/<name>.git` and the folder name use the same snapshot values. Today the revalidation `Read` (allowlist) blocks an invalid name before any copy, so this is defense in depth | Require the copier to apply the same segment rule to owner and name before building the URL or a path (pre-check "invalid folder name"), and test it in AC-25 |
| QA-S5-12 | §4.11 "Other responses", AC-18 | GitHub documents **409 Conflict** for `DELETE /repos/{owner}/{repo}`. It falls into "other 4xx", "refused by GitHub", which is fine | Add 409 to AC-18's list so the documented response is tested |
| QA-S5-13 | §4.4 OQ-2 (a), AC-07 | **The parent probe fails on a common choice.** On Windows, the default ACL of a drive root lets ordinary users create folders but not files (known default, not tested here), so a missing `C:\backup` would be refused because the probe file cannot be written in `C:\`, although the folder could be created. A missing folder two levels deep (`D:\backup\2026`) is refused too | For a missing folder, check that the parent exists and is a directory, and probe by creating and removing a uniquely named **directory** (or no probe: a creation failure at copy time is a per-repository failure, still safe). Name the two-level case in the message ("create the parent folder first") |
| QA-S5-14 | §4.4 folder prompt, P-2 | Windows Explorer's "Copy as path" puts the path between double quotes; S-4 keeps quotes, so the most likely paste fails the validation with an unhelpful message. Windows path forms are not listed: device paths (`\\.\`, `\\?\`), a `:` after the drive (alternate data streams), segments ending in a dot or space, reserved names in the destination path itself, and the newer reserved names `COM0`, `LPT0` | Owner choice: strip one surrounding pair of ASCII double quotes, or name quotes in the error. P-2: list the refused path forms |
| QA-S5-15 | §4.9 disk space, AC-25 | The full-disk case uses a scripted copier result, which tests the executor mapping, not the real copier's classification of git's text (`No space left on device`, ADR-0006 item 7a). The FR-26 "path-length failure during the copy" is not in any AC | Add a classifier pattern test with the real stderr text (recorded from a size-limited volume or CI tmpfs, D-036 safeguard 3), and one AC case for a local error during the clone (scripted is fine) |
| QA-S5-16 | §4.10 item 1, §4.9 table | The contract does not forbid failable steps **after** the rename. If the copier renamed and then reported a failure, the verified folder at `<destination>/<name>` would be reported as neither copy nor incomplete folder; a re-run then fails "target folder is not empty" | Add: the rename is the last failable step; the copier reports verified if and only if the rename succeeded |
| QA-S5-17 | §4.11 state check, UC-06 §6 next step | A deletion whose `DELETE` timed out after 30 s may still be in progress at GitHub; an immediate 200 by identifier gives `failed` "change not applied" (BR-20 as approved) and the user may later find it deleted. UC-06's next step says "the change may still be applied later" | For the delete case, have the next step say to keep the local copy until the deletion is verified on GitHub (wording only, UC-06 catalogue) |
| QA-S5-18 | §4.9 git version, ADR-0006 item 1 | 2.32 is a **functional** floor (needed for `GIT_CONFIG_GLOBAL`; `GIT_CONFIG_COUNT` is 2.31). It is not a security floor: several git advisories since 2.32 affect clone. The paths RepOps uses avoid the known ones (no checkout, no submodule recursion, no local clone of another user's repository, git run outside any working tree), but that is reasoning, not evidence. Git 3.0 changes (reftable default, `safe.bareRepository`) may move the 220-byte limit and the restore commands | Say in §4.9 or §10 that 2.32 is a functional minimum, list why the known clone advisories do not apply, and add "re-measure the path limit and re-run AC-15/AC-24 on a new major git version" to §10 |
| QA-S5-19 | §4.9 last row of the table, §10 | When the destination is created by the copy step and every copy fails, an empty destination folder remains. A proxy configured only in the user's git config (`http.proxy`) is dropped by the isolation, so every copy fails with a network error | Add both to §8 or §10 |
| QA-S5-20 | §4.9 "GitHub repository names are unique per owner regardless of case" | Labeled [AR FR-24], but FR-24 does not say it. It is a statement about GitHub | Label it a Hypothesis (or cite GitHub documentation), and note that the folder checks are the guarantee anyway (a collision would fail "target folder is not empty") |
| QA-S5-21 | AC-13, AC-28, AC-22 | The README requires exactly one level per AC. AC-13 and AC-28 include CI parts ("real SIGINT and SIGTERM only in CI"; "SIGINT in CI"); AC-22 mixes real git and contract tests (both offline, acceptable) | Move the CI parts to AC-36 (it already lists Unix child tests) |
| QA-S5-22 | S-15, README | "offline (stub)" and "offline (real git)" use the loopback network, while the README defines offline as "no network". UC-04 used the stub variant under the same reading | If the owner approves S-15, the README's offline row should say "no network beyond the loopback" in the same change |
| QA-S5-23 | §4.10 item 13, H-6 | With an explicit `--git-dir` (item 11), it is not established that git's ownership check applies at all (the `safe.directory` documentation does not say; not tested). H-6 may be moot | Keep H-6 as a Hypothesis, but say the check is "unverified for `--git-dir`", not that it fails on some drives |
| QA-S5-24 | §4.10 item 5, AC-26 | A renamed repository between the revalidation and the clone gives a 301 to git, which `http.followRedirects=false` refuses; the text git prints is not in the ADR-0006 patterns, so it becomes "unclassified". Safe, never deleted | Add a 301 case on the clone and on the reference check to AC-26 asserting "not deleted" and recording the detail |
| QA-S5-25 | `docs/project-status.md` edit | "Active Issue: #14 (not started; needs the owner's go-ahead)" and "In progress: None" are stale once the spec draft exists. The Issue #14 body ("LFS until TQ-4 is answered") is stale: TQ-4 is resolved (requirements.md, D-022/D-023) | Orchestrator: update the two rows. PO: update the Issue text at approval |
| QA-S5-26 | Spec size | 595 lines, 36 ACs, 17 Suggestions, 8 OQs. Long, but this is the irreversible operation and the first real copier; I do not recommend a split. Some repetition of UC-06 could go (the "Other responses" paragraph of §4.11 restates UC-06 §4.6) | Optional trims only. Keep §4.10 in the spec: it is the contract QA will validate against |

## 4. Coverage check

### 4.1 UC-05 requirements and rules

| Item | AC | Level | Result |
|---|---|---|---|
| FR-20, BR-09 (one choice, folder only for copy) | AC-06 | offline | Covered |
| FR-21, BR-09 (validation, 220 UTF-8 bytes, longest name) | AC-07, AC-08 | offline | Covered; see QA-S5-13, QA-S5-14 |
| FR-22, BR-03 (every name, no truncation; (e) copy and folder) | AC-10 | offline | Covered |
| FR-23, BR-04, BR-05 (typed count, permanence) | AC-11 | offline | Covered |
| BR-08 (bare, exclusions, restore, re-publish) | AC-10, AC-15 | offline | Covered; QA-S5-7, QA-S5-8 |
| BR-12 (private non-fork, once, marked) | AC-10 | offline | Covered |
| FR-24 (bare, refs equal "as captured before deletion", no temp) | AC-15, AC-33 D3 | offline (real git), live | Covered |
| FR-25, BR-10, BR-11 | AC-16, AC-22, AC-27 | offline (real git) | Covered |
| FR-26 (folder cases, full disk, path, git details) | AC-25, AC-26 | offline (real git), fakes | Covered with QA-S5-15 gaps |
| FR-27 | AC-14, AC-33 D3, D5 | offline, live | Covered |
| BR-17 reference check | AC-21, AC-27 | offline | Covered |
| NFR-01 every local copy | AC-23, AC-33 D3 | offline (real git), live | Covered |
| Issue: "declares the success response and the state check" | §4.11 | | Declared; see QA-S5-2 |

### 4.2 UC-06 and UC-01 carry-over (slice 6 section 10, D-040)

| Item | Where | Result |
|---|---|---|
| FR-03, FR-32, FR-33, AC-32b | AC-01..AC-05, AC-33 D0..D3, D6 | Covered. D0..D3 match UC-01's AC-32b outline (revoked app, abandonment by interrupt exit `4`, approval, declined confirmation exit `4`) |
| FR-28..FR-31, FR-34..FR-36, FR-38 end-to-end | AC-14..AC-21, AC-26, AC-30 | Covered offline with the real operation and copier; live only for success (stated in §7) |
| FR-37 interrupt and terminal closure during a real copy | AC-28, AC-29, AC-35 B1, B4 | Covered, subject to QA-S5-3 and QA-S5-6. AC-29 is a kill, not a console close; B4 is the console close (pass only with the P-9 log) |
| Real git failure details (copy and reference check) | AC-26, AC-27 | Covered |
| Call site (session, earlier token, `Deps.GOOS`, `OnCredentials`, real Operation, Copier) | AC-17, AC-32 | Covered |
| QA-V86, V87, V88 residual, V93 (copier and operation halves) | AC-21, AC-22 | Covered |
| Restore commands per shell; real copy paths | AC-15, AC-31, AC-35 B2 | Covered; QA-S5-7 |
| Real closed pipe | AC-35 B3 (standard error only) | Reduction is OQ-8 |
| Unix child tests, SIGPIPE, `-race` | AC-36 | CI only; cannot close in #14 without CI (as #13) |
| Declined confirmation exit `4` | AC-11, AC-13, AC-33 D2 | Covered |
| QA-S3-16 type-ahead (D-051) | AC-12, AC-34 | Covered |

## 5. Claims checked against documentation and local runs

### 5.1 GitHub REST "Delete a repository"

| Spec claim | Documentation | Result |
|---|---|---|
| 204 is GitHub's documented success | 204 No Content | Confirmed |
| 307 after a rename | 307 Temporary Redirect | Confirmed |
| 403 and 404 handled | 403 (organization setting example), 404 | Confirmed; personal repositories are not in the 403 example |
| Other responses | **409 Conflict** also documented | Not in AC-18 (QA-S5-12) |
| `delete_repo` scope and admin access needed | "need the delete_repo scope"; "requires admin access" | Confirmed |
| `GET /repositories/{id}` | Not documented on the page | QA-S5-2 |

### 5.2 git and Windows documentation

| Claim | Source | Result |
|---|---|---|
| `--bare` copies branch heads; tags cloned by default | git-clone: "branch heads at the remote are copied directly"; "By default, tags are cloned" | Confirmed |
| No notes or other namespaces in a bare clone | git-clone: only `--mirror` "maps all refs (including ... notes etc.)" | Confirmed; also locally (5.3) |
| `GIT_CONFIG_COUNT` pairs override config files | git-config ENVIRONMENT | Confirmed. Version numbers not stated on the page (2.31/2.32 from git release notes, not fetched: unverified here) |
| `safe.bareRepository=explicit` default in Git 3.0, works only with `--git-dir` or `GIT_DIR` | git-config | QA-S5-7 |
| Ownership check with explicit `--git-dir` | git-config `safe.directory` does not say | Unverified (QA-S5-23) |
| A process group keeps Ctrl+C from reaching git (H-4) | Microsoft: keyboard signals go to all processes attached to the console; detached ones are not affected; Ctrl+Break is always a signal | Contradicted for Ctrl+Break and console close (QA-S5-3) |

### 5.3 Local experiments (git 2.54.0.windows.1, isolated config, `file` transport)

| Experiment | Observed |
|---|---|
| Remote with branches `master`, `Feature`, annotated tag `v1`, `refs/notes/commits`, `refs/replace/<x>`; `clone --bare` | Copy has `refs/heads/*` and `refs/tags/*` only; `ls-remote --heads --tags` equals `for-each-ref refs/heads refs/tags` once `^{}` is excluded; unfiltered `ls-remote` also shows notes and replace refs; copy `HEAD` is the symbolic default branch |
| Branches differing only in case (`Feature`, `feature`) on NTFS | Clone exit 0; both refs in the copy (packed refs); a working clone of that copy has both remote-tracking branches |
| `ls-remote --heads` on 2.54 | No deprecation warning |
| Fresh bare repository template files searched with the AC-33 D3 patterns (`gho_`, `ghu_`, `ghr_`, `x-access-token`, `eC1hY2Nlc3MtdG9rZW46`, `authorization`, `extraheader`, case-insensitive) | No match, so no false positive from the hook samples. The base64 prefix of `x-access-token:` is `eC1hY2Nlc3MtdG9rZW46` (correct) |
| Under `safe.bareRepository=explicit` | `git -C <copy> push --dry-run <remote> --all`: fatal "cannot use bare repository"; `git --git-dir=<copy> push --dry-run <remote> --all`: works; `git clone <copy> <dir>`: works |

## 6. Specific checks requested

### 6.1 BR-10 under every interruption point (with `exec.process` as delivered)

| Point | Path in the code / spec | Deleted without a verified copy? |
|---|---|---|
| Before the copy, after the first revalidation | `process`: `interrupted()` check before `copyRepository` | No |
| During the clone, verification or rename | copier returns interrupted (§4.10 item 4); any non-verified result stops | No; see QA-S5-6 for the status |
| After a successful rename, before the spacing | `waitSpacing` returns false on interrupt | No; copy path reported |
| During the reference check or final revalidation | `RefsInterrupted`, `aborted` | No |
| After the final revalidation | last `interrupted()` check before `change` | No |
| Crash anywhere | recover; in-progress `unknown` with its paths | No (git may be orphaned, QA-S5-10) |
| Kill or window close | no rename happens without RepOps | No; folder stays `.repops-incomplete` |
| Partial copy, rename failure | non-verified result | No; folder reported incomplete (a complete clone may be labelled incomplete, acceptable) |
| Symbolic link or junction as target or temporary entry | pre-check, never followed (S-10) | No |
| Path traversal in names | blocked at `Read` by the allowlist before any copy | No (QA-S5-11 for defense in depth) |
| Windows path length | preventive and per-repository checks | No |
| Case-insensitive collisions between repositories | GitHub names are unique regardless of case (Hypothesis, QA-S5-20); otherwise "target folder is not empty" | No |
| Temporary-suffix collision | QA-S5-1 | No deletion without copy, but the copy can be destroyed by the user on RepOps' advice |
| Renamed between preview and delete | 301 at revalidation; 301 on git (QA-S5-24); 307 on `DELETE` | No |
| Push during the copy / after the copy | verification mismatch / reference check mismatch | No; a push after the reference check is lost (documented) |

### 6.2 Copy completeness and verification

Bare clone of heads and tags is what BR-10 and D-032 require; clone runs git's connectivity check, so references present imply objects present. Notes and replace refs are excluded (QA-S5-8). `HEAD` is not verified, which BR-10 does not require; the restore uses it. The comparison of unpeeled references on both sides is right; peeled and symbolic lines excluded. A race with pushes fails closed.

### 6.3 NFR-01 and untrusted content

The design matches ADR-0006 and D-030: header only in one `GIT_CONFIG_VALUE_n`, scoped to `https://github.com/`, no helper, no URL credentials, allowlisted environment, no system or global config, empty working directory with `GIT_CEILING_DIRECTORIES`, `--git-dir` addressing. A bare clone writes no `FETCH_HEAD` and, bare repositories having no reflog by default, no `logs`; AC-23 checks them anyway. Gaps: QA-S5-9 (template, hooks path, TLS settings), QA-S5-10 (orphan git).

### 6.4 The PO's deviations

- **extraHeader instead of a credential helper:** not a deviation. ADR-0006 item 3 and D-030 chose the scoped header; the helper is listed there as a rejected alternative, to be reconsidered only if PoC-3 found a problem, and it found none. The spec is right not to reopen it. The only residual is the accepted same-user environment exposure, now also for orphaned git processes (QA-S5-10).
- **TQ-4 resolved:** correct (requirements.md "TQ-1..TQ-4 ... resolved in the Architecture phase", business-rules TQ-4). The Issue text is stale (QA-S5-25).

### 6.5 Upgrade timing and tokens

Option (a) fits FR-33 ("before the preview", "stops before any copy or change"), keeps the no-request window of S-1, and needs no special case in the UC-06 §4.2 stored-token comparison. `requestDeletePermission` returns only the new session, so the call site must keep the guard's access token as `EarlierAccess`: AC-17 checks it. The earlier refresh token never reaches `runBatch` or any output path, so not redacting it there is acceptable. S-3 (interrupt during the write: complete it, then exit `4`) is consistent with D-043 and D-060 OQ-1.

### 6.6 Prompts

S-8 carries the UC-04 rules (exact line, type-ahead discard, unbuffered reads, 4,096-byte cap with drain, EOF as empty, read error `1`) to all three prompts, and signals before acceptance give `4` (D-060 OQ-1). The re-ask at the copy choice and the cancel at the folder and confirmation prompts are consistent with D-060 OQ-2 and BR-04.

## 7. Suggestions S-1..S-17 (QA opinion for the §11 table)

| ID | QA opinion |
|---|---|
| S-1 | Support |
| S-2 | Support |
| S-3 | Support |
| S-4 | Support with change: QA-S5-14 (quotes, path forms) |
| S-5 | Support with change: QA-S5-4 (isolation folder of the git check) |
| S-6 | Support |
| S-7 | Support with change: add the notes/other references line (QA-S5-8) |
| S-8 | Support |
| S-9 | Support with change: keep BR-08 as is, but tell the user in the warning (QA-S5-8) |
| S-10 | Support with change: QA-S5-1 (suffix collision), QA-S5-4 (b) (non-recursive removal of an empty target), QA-S5-11 |
| S-11 | Support with change: QA-S5-3, QA-S5-6, QA-S5-10, QA-S5-16 |
| S-12 | Support with change: QA-S5-9 |
| S-13 | Support with change: allowlist entries depend on OQ-4 (QA-S5-2 adds no new endpoint: `GET /repos/{owner}/{repo}` is already allowed) |
| S-14 | Support; add 409 to AC-18 (QA-S5-12) |
| S-15 | Support, with the README wording (QA-S5-22) |
| S-16 | Support with change: QA-S5-5 |
| S-17 | Support |

**Hypotheses.** H-1: plausible, observed in PoC-4. H-2: becomes unnecessary with OQ-4 (d); otherwise keep and disclose (QA-S5-2). H-3: unverified, fine as long as OQ-5 is (a). H-4: rewrite (QA-S5-3). H-5: consistent with git behavior, verified by AC-15. H-6: may be moot (QA-S5-23).

## 8. Open questions (QA opinion)

| OQ | Opinion |
|---|---|
| OQ-1 | **(a)** agreed. (b) breaks the no-request window and splits the run over two tokens; (c) is excluded by FR-33 and D-045 |
| OQ-2 | **(a)** for an existing folder (unique name, exclusive create, no link followed, removed at once). For a missing folder, not a file probe in the parent (QA-S5-13): check that the parent is a directory and probe with a directory, or not at all |
| OQ-3 | **(a)** agreed (approved BR-09 text, D-060 OQ-3 precedent) |
| OQ-4 | **New option (d)** recommended (QA-S5-2): 404 by identifier **and** 404 by name for `succeeded`; 200 by identifier with the confirmed `id` for "change not applied"; else `unknown`. If the owner prefers (a), disclose the undocumented endpoint in §4.11 and §10. Not (b): a `GET /user` adds nothing, because lost access already gives 401 for an OAuth token. Not (c): it throws away evidence PoC-4 showed to be reliable |
| OQ-5 | **(a)** agreed: keeps BR-05 unambiguous and needs no claim about GitHub's conditions |
| OQ-6 | **(a)** agreed |
| OQ-7 | Approve **after** QA-S5-5; run by the owner; the exact list confirmed again before the run (D-060 OQ-4 rule); the D-036 safeguard 2 stays a separate approval (D-037) |
| OQ-8 | **Accept**, as UC-04 OQ-8 (D-060) |

## 9. What QA will check on delivery

The delete gate end to end with the real copier against a local `git http-backend` (AC-15, AC-16, AC-22, AC-27), the suffix-collision pre-check (QA-S5-1), the interrupted-status rule with an external kill (QA-S5-6), the NFR-01 search over every file of every copy with every encoding, the allowlist and the state-check reading chosen for OQ-4, and the live evidence against the inventory of QA-S5-5.

## 10. Limitations of this review

- Document review only. No RepOps code for UC-05 exists yet; the statements about `exec`, `ports`, `cli` and the adapter are from reading the delivered code, not from running it.
- Nothing was sent to GitHub. GitHub's behavior for `GET /repositories/{id}`, the 301 to git after a rename, and the delete timing are as recorded in PoC-4 or unverified.
- The git experiments used the `file` transport on one Windows machine with git 2.54; HTTPS, other git versions, macOS and Linux were not exercised. The Windows drive-root ACL in QA-S5-13 is the known default, not tested here. Whether a template hook runs during `clone` (QA-S5-9) was not tested.
- The Microsoft and git documentation was read through a fetch tool; the git-config page was read in parts.

## 11. Re-check of revision 2 (2026-12-10)

- **Scope:** `docs/specs/uc-05-delete-repositories.md` revision 2 (uncommitted), the `docs/specs/README.md` index row and the `docs/project-status.md` edits, checked against QA-S5-1..QA-S5-26. Document review only: nothing was run against GitHub, and the spec was not edited.
- **Extra source:** Microsoft Learn "HandlerRoutine callback function", fetched 2026-12-10. It says `CTRL_CLOSE_EVENT` is sent "to all processes attached to a console when the user closes the console", with a 5,000 ms timeout.
- **Hidden-character scan:** a script checked the spec, the README, project-status and this review for C0/C1 controls (other than tab and newline), Unicode format characters (category Cf, including U+202E, U+200B and U+FEFF), private-use and unassigned code points, and non-ASCII spaces. **None found.**

### 11.1 Verdict

**APPROVE for owner review.** All six blocking findings are resolved. No new blocking finding. Three non-blocking findings (QA-S5-27..QA-S5-29) are wording fixes that can be done with the approval or left as recorded.

### 11.2 Blocking findings

| ID | Where in revision 2 | Result |
|---|---|---|
| QA-S5-1 | §4.4 "Names that cannot be copied" (refused **before the preview**, exit `1`, nothing created, still deletable completely); §4.9 table (copier pre-check "invalid folder name"); §5; §8; §9; AC-25; **AC-37** (both orders, the mixed-case suffix, delete-completely path, a direct copier call, an earlier folder of that name) | **Resolved.** RepOps can no longer produce a verified copy whose folder ends in `.repops-incomplete`. A folder of that name in the destination is therefore either a real leftover of `<x>` (its repository was not deleted) or something RepOps did not create, and §8 tells the user to check its content. Residual: QA-S5-29 |
| QA-S5-2 | §4.11 "Disclosure" and option (d) table; §4.12 allowlist note; §10; H-2; OQ-4 options (a)..(d); AC-19 cases (i)..(xiv) | **Resolved.** First-match order is correct: stop causes on either read come first; then 200 with the confirmed `id`; then 404 **and** 404; everything else `unknown`. The name read is made only after an identifier 404. The design fits the existing `exec.CheckState`: one call, `EvidenceID` checked, a stop error from read 2 surfaced as an error to `stateCheckFailure`. `GET /repos/{owner}/{repo}` is already in the allowlist. AC-19 is testable and complete for the table |
| QA-S5-3 | §4.10 item 7, H-4, AC-28, AC-35 B1, §9 | **Resolved.** Consistent with Microsoft's documentation: keyboard Ctrl+C and Ctrl+Break and a console close reach every attached process. The guarantee is now the outcome, and whether git dies on its own is an observation. AC-28 is testable: the outcome, plus no git process of the run remaining, which RepOps' tree kill provides. Citation detail: QA-S5-27 |
| QA-S5-4 | §4.4 "What is written to disk before the confirmation"; §4.9 table row and "Partial copies and cleanup"; §4.10 item 11; §9; AC-09; AC-32 | **Resolved.** The isolation folders live in the OS temporary location and are removed after use. The only removal in the destination is a non-recursive removal of an empty target, and AC-25 tests the case where that removal fails. One leftover sentence: QA-S5-28 |
| QA-S5-5 | Live procedure: "Inventory", "Abort rule at every preview", step Pre, D2..D5 expectations, D7, AC-33 pass criteria, evidence | **Resolved.** The inventory gives "nothing else changed" a method (after D7 = before D0 minus the four fixtures). The abort answer `0` is refused by `Confirm`, so it cancels with exit `4`. The full names in each preview also prove the account before every write |
| QA-S5-6 | §4.10 item 4; AC-22 (external kill with the context done gives "interrupted", with it not done gives "unclassified"); AC-28 | **Resolved.** The rule is decidable. It supersedes ADR-0006 item 7a only when the context is done, which is stated. It is conservative: a git that exited cleanly after the context ended also gives "interrupted", so nothing is deleted. Rename as the last failable step (item 1) is consistent with it: an interrupt after the rename is handled by the executor's `waitSpacing`, and no DELETE is sent |

### 11.3 Non-blocking dispositions (QA-S5-7..QA-S5-26)

All dispositions in spec §12 are acceptable.

- **QA-S5-7** is now OQ-9 (owner decision, UC-06 and BR-08 not edited). Correct, because it changes delivered behavior and an approved rule.
- **QA-S5-8, S5-9, S5-10, S5-11, S5-12, S5-13, S5-14, S5-15, S5-16, S5-18, S5-19, S5-20, S5-21, S5-23, S5-24:** applied as listed. I checked each against the text of §4.4, §4.6, §4.9, §4.10, §4.11, §8, §10, H-6, H-7 and AC-07, AC-18, AC-22, AC-23, AC-25, AC-26, AC-28, AC-29, AC-36.
- **QA-S5-17:** recorded in §8 and handed to the owner for the UC-06 wording.
- **QA-S5-22:** deferred to S-15 approval. Acceptable; the README offline row must change in the same change as that approval.
- **QA-S5-25:** project-status "Active Issue" and "In progress" rows updated. The Issue body is left to the orchestrator and PO.
- **QA-S5-26:** rejected, with a reason. Accepted; it was optional.

### 11.4 BR-10, labels, testability

- **BR-10:** no new text adds a path to a DELETE without a verified copy. The pre-preview refusal and the copier pre-check only refuse. The interrupted rule only turns results into failures. The OQ-4 (d) table cannot make a repository `succeeded` with less evidence than revision 1 (it now needs two 404s). The empty-target removal is non-recursive and happens before the rename.
- **Labels:** nothing is promoted. New statements are marked [S-n], [H-4]/[H-6]/[H-7] or [OQ-2]/[OQ-4]/[OQ-9]. §10's advisory reasoning says "reasoning, not evidence". The §11 "QA opinion" column quotes section 7 correctly.
- **Testability:**
  - AC-37, AC-19, AC-22 and AC-28 have observable pass conditions.
  - The H-4 part of AC-28 is correctly an observation.
  - AC-33's inventory and abort rule are operational.

### 11.5 New findings (non-blocking)

| ID | Where | Finding | Suggested change |
|---|---|---|---|
| QA-S5-27 | §4.10 item 7 | The sentence attributes "a console close likewise reaches every attached process" to the "CTRL+C and CTRL+BREAK Signals" page. That page does not say it; the HandlerRoutine page does (`CTRL_CLOSE_EVENT` "sent to all processes attached to a console", 5,000 ms before termination) | Cite the HandlerRoutine page for the close event. Optionally note the 5 s window RepOps has to end git after a window close |
| QA-S5-28 | §4.1 step 8 | Still says "Nothing is created on disk", while §4.4 now allows the [OQ-2] check and the isolation folders, both removed at once | Reword to "nothing remains on disk (§4.4)" |
| QA-S5-29 | AC-37 last clause, §8, UC-06 §6 | A folder named `<x>.repops-incomplete` made by the user or another tool is still reported by UC-06 as an "incomplete copy folder", and UC-06's next step says to remove it. §8 tells the user to check the content first, but the report itself does not. RepOps can no longer create such a folder from another repository, so this is not data loss caused by RepOps | Add it to the owner's UC-06 wording item next to QA-S5-17: the next step could say "check its content before removing it". No change to this spec required |

### 11.6 Final opinion on the open questions

| OQ | QA opinion |
|---|---|
| OQ-1 | (a) |
| OQ-2 | (a) as revised (file probe in an existing folder; for a missing one, parent must exist, then a one-level directory probe removed non-recursively) |
| OQ-3 | (a) |
| OQ-4 | (d) |
| OQ-5 | (a) |
| OQ-6 | (a) |
| OQ-7 | Approve as revised (Pre, inventory, abort rule, D0..D7), run by the owner, exact list confirmed again before the run; D-036 safeguard 2 stays separate (D-037) |
| OQ-8 | Accept |
| OQ-9 | (a), as a **separate** owner decision (UC-06 change and BR-08 amendment). The spec's approval does not depend on it: AC-15's OQ-9 clause is conditional |

### 11.7 Limitations of the re-check

Document review only. The diff between revisions was not available as a commit, so I compared revision 2 against section 2 and 3 of this review section by section. Not re-run: the local git experiments of section 5.3. No GitHub request was made.
