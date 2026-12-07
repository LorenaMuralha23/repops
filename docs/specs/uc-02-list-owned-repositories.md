# UC-02: List Owned Repositories

- **Status: Approved (D-047), 2026-12-07** — all suggestions S-1..S-15 approved; S-11 conditional on DEV P-2 (revision 3; QA findings QA-L01..QA-L18 addressed; OQ-1..OQ-3 decided in D-046)
- **Amended by D-048, 2026-12-07** (still Approved): implementation plan outcomes ([plan](../architecture/plans/uc-02-implementation-plan.md)): command `repops list`; S-11 condition met (`CREATED_AT` ascending); undocumented tie-break/cursor limitation (D-3); AC-03 reading (D-9); plan assumptions A-1, A-3, A-4, A-5, A-7 recorded as approved behavior (D-11). Every amended passage is marked "amended by D-048"
- **Amended by D-049, 2026-12-07** (still Approved): listing page size 50 instead of 100; page-size numbers in AC-01, AC-12, AC-32 and AC-33 adjusted. Every amended passage is marked "amended by D-049"
- **Amended by D-052, 2026-12-07** (still Approved): "interrupt" in §4.6 also covers SIGTERM and a Windows console close/logoff/shutdown (best effort), exit `1` ([UC-03 plan](../architecture/plans/uc-03-implementation-plan.md) D-5; behavior change to delivered #10). Every amended passage is marked "amended by D-052"
- **Issue:** [#10](https://github.com/LorenaMuralha23/repops/issues/10)
- **Date:** 2026-12-07
- Structure, labels and AC levels: [docs/specs/README.md](README.md)
- Depends on: UC-01 ([spec](uc-01-connect-github-account.md), delivered in #9): guard (§4.4) and granted-permission data (§4.5)

## 1. Purpose and Scope

The user sees **every** repository they own on GitHub, with context indicators that help them recall what each one is (B2-1). RepOps never presents an incomplete list as complete.

**In scope**

| Item | Source | Label |
|---|---|---|
| List all owned repositories: public and private, forks and non-forks, archived and non-archived, across all pages | FR-05, NFR-09 | [AR]; stable order and pagination safety [S-11], [S-12], [S-13] |
| Fields per entry, including the README-present indicator and its definition | FR-06 (D-023) | [AR]; display details [S-7], README matching details [S-6] |
| Exclude organization and collaborator repositories | FR-07, BR-01 | [AR]; defense in depth [S-5] |
| Empty account: "no repositories found" | FR-08 | [AR] |
| Listing fails partway: error naming the cause, no list | FR-40 | [AR]; 403 classification [AD D-038(2), ADR-0005 item 4a]; cause mapping and precedence [S-3], [S-4] |
| Untrusted text in names, descriptions and relayed messages | NFR-08 | [AR]; line separators [S-14]; request construction [S-15] |
| Guard before any listing request (UC-01 §4.4) and the end-to-end re-verification of FR-03, FR-32, FR-33 | FR-03, FR-32, FR-33, D-040 | [AR], [AD D-040]; permission check [S-2] |
| Exit code when the user interrupts during the guard or the listing (handed over by UC-01 §12) | UC-01 §4.4, AC-35 | [AD D-046]: `1` |
| What the listing does on its own (before UC-03 exists) | — | [S-1] |

**What listing outputs on its own** [S-1]: the complete list of owned repositories (or "no repositories found", or an error), then RepOps ends. Read-only: no repository is changed, no selection, no filter, no prompt. UC-03 later uses the same listing (same guard, same completeness rules, same fields and order) as the input to selection.

**Out of scope**

| Item | Goes to |
|---|---|
| Interactive selection, selected counter, empty-selection rule, cancel (FR-09, FR-11..FR-14, BR-02); exit code of an interrupt **during selection** (D-046) | UC-03 spec (#11) |
| Name filter and "no repositories match" (FR-10, D-018) | UC-03 spec (#11) |
| Visibility change, deletion, previews, revalidation (BR-17) | UC-04 (#13), UC-05 (#14), UC-06 (#12) |
| Organization repositories, collaborator repositories (BR-01) | Not planned |
| Non-interactive or scripted output (e.g. machine-readable format) (NFR-11, D-019) | Out of MVP |
| Command names, options, output stream choice, entry layout | DEV (P-1). Decided (amended by D-048): command `repops list`, no flags; one line per repository; list on stdout, errors on stderr; total at the end |

**Verification levels.** Most ACs are offline (fake GitHub gateway and fake credential store, as in UC-01). UC-02 is the first real caller of the guard, so the UC-01 capability-level checks of FR-03, FR-32 and FR-33 are re-run here **end-to-end** (D-040): the tests enter through the CLI command dispatch (P-1), not by calling the core function directly, with fakes only at the ports. One live AC (AC-30) runs on the machine account, read-only, with owner approval before the run (D-046). FR-07 is verified offline only (D-046, §10).

## 2. Traceability

| Kind | IDs |
|---|---|
| Use case | UC-02 ([mvp.md](../product/mvp.md)), D-017 |
| Requirements | FR-05, FR-06, FR-07, FR-08, FR-40 ([requirements.md](../product/requirements.md)); end-to-end re-verification of FR-03, FR-32, FR-33 (D-040) |
| NFRs | NFR-01, NFR-02, NFR-03, NFR-04, NFR-05, NFR-08, NFR-09, NFR-10, NFR-12 |
| Business rules | BR-01, BR-11 (a read-only 403 probe is not a retry), BR-15; BR-18 (reason wording "credential rejected", "rate limit reached", "access restricted by GitHub", "insufficient permission" reused, as UC-01 does) ([business-rules.md](../product/business-rules.md)) |
| Decisions | D-017, D-018 (boundary: filter is UC-03), D-019 + D-023 (README indicator, unconditional, defined meaning), D-020 (no waiting on rate limit), D-025 (Windows-only validation until CI), D-026 (live tests on the machine account), D-033 (ADR-0005, no automatic re-send), D-037 ("access restricted by GitHub"), **D-038(2)** (item 4a probe for any non-rate-limit API 403), D-039 (interrupt precedent), D-040, D-041 (CLI precedent), D-043 (rate limit and 403 in the guard), **D-046** (OQ-1..OQ-3 of this spec) |
| Architecture (constraints) | [ADR-0005](../architecture/adr/0005-github-api-access.md) items 2 (GraphQL listing, all pages before display, root tree entries for README), 3 (no redirects), 4 (rate-limit signals), 4a (non-rate-limit 403 classification), 6 (rate limits only reported), 7 (timeouts), 8 (typed errors, sanitized text); [ADR-0008](../architecture/adr/0008-exit-status-codes.md) |
| Spec dependency | [UC-01](uc-01-connect-github-account.md) §4.4 (guard), §4.5 (granted permissions), §1 verification table, §12 (interrupt exit code handed to UC-02) |
| QA | [UC-02 spec review](../qa/spec-review-uc-02.md): QA-L01..QA-L13 |

## 3. Definitions

- **Owned repository** [AR BR-01, FR-07]: a repository whose owner is the authenticated user's account. Repositories of organizations, and repositories where the user is only a collaborator, are not owned.
- **Complete listing** [AR FR-40], [AD ADR-0005 item 2]: every page of the owned-repository query has been received successfully, the last page reports that no further page exists, and no pagination check of §4.5 has failed. A page with fewer entries than the page size that still announces more pages is **not** the last page; RepOps continues. Anything else is a failed listing.
- **Stable order** [S-11]: the listing is requested ordered by an immutable key (amended by D-048: P-2 answered, the order is creation time ascending, `CREATED_AT ASC`; AC-34 is mandatory), so a push or update during listing cannot move a repository across a page boundary. The display order is a separate rule (S-8).
- **Reported total**: the total count of owned repositories that GitHub reports with the first page of the query. [AD D-046] It is used **only** as a pagination safety bound (S-13), never compared with the listed count. A missing, negative or non-numeric total is a malformed body (§4.5 row 5) [S-13].
- **README present** [AR FR-06]: the root of the default branch contains a **file** named `README` or `README.<extension>`, case-insensitive. Absent otherwise, including other names starting with `README` (e.g. `README-old.md`), a directory named `README`, and an empty repository (no default branch). Matching details [S-6]: "file" means a file entry in the root tree (regular, executable or symbolic link); directories and submodules are not files; the name comparison is ASCII case-insensitive; `<extension>` is at least one character after the first dot (so `README.md.bak` is present and `README.` is absent). Amended by D-048 (plan A-1): when the default branch exists but its root tree cannot be read (its target is not a commit, or GitHub returns no entry list), README is **not** reported absent: the whole listing fails as "unexpected response from GitHub" (§4.5 row 5), because "absent" could be false (FR-06 values must match GitHub's data) and FR-06 has no "unknown" value.
- **Neutralized characters** [AR NFR-08], [S-14]: C0/C1 control characters (including TAB, ESC, CR, LF, DEL, U+0085, U+009B), Unicode bidi/format characters (category Cf, e.g. U+202E, U+200B, U+200D), and [S-14] the line and paragraph separators U+2028 and U+2029. Before display each is shown as a visible escape (the UC-01 sanitizer escapes; it never removes).
- **Guard session**: the result of the UC-01 guard (§4.4): the current login and the granted permissions, from one `GET /user` per run [AD D-040, UC-01 S-2].

## 4. Behavior

### 4.1 Successful listing

1. [AR FR-03], [AD UC-01 §4.4] RepOps runs the guard. Any guard failure ends the run per §4.3, **before any listing request**.
2. [S-2] RepOps checks that the guard session's granted permissions include `repo`. Missing → §4.3. Rationale: without `repo`, GitHub returns only public repositories **with no error**, so the listing would be silently incomplete (FR-05, FR-40). The delete permission is **not** required and never requested [AR FR-33].
3. [AR FR-05, FR-07], [AD ADR-0005 item 2] RepOps requests the owned repositories page by page (owner affiliation only), [S-11] in stable order, until the listing is complete (§3). **Nothing is displayed until the listing is complete** [AR FR-40]. Requests are serial; none is re-sent automatically [AD D-033]. [S-15] The query text is constant; the cursor and every other value travel only as GraphQL variables; only `query` operations are sent.
4. [S-12], [S-13] RepOps applies the pagination checks of §4.5 (duplicate identifier, loop bound).
5. [S-5] Any entry whose owner is not the guard session's login (ASCII case-insensitive) is dropped. If the query returned at least one entry and **every** entry is dropped, the listing fails as "unexpected response from GitHub" (§4.5); it never shows "no repositories found" in that case.
6. [AD ADR-0005 item 2, BR-17] Each entry keeps GitHub's stable repository identifier for later steps (UC-03..UC-06). It is not displayed.
7. [AR FR-06], [S-7], [S-8] RepOps displays one entry per repository, in case-insensitive ascending name order, with the fields in §4.2. [S-9] After the list, it shows the total: "1 repository" or "N repositories", equal to the number of entries shown.
8. Exit `0` [AR NFR-05].

No repository is changed. The only possible write is the guard's credential refresh (UC-01 §4.4).

### 4.2 Fields per entry

| Field | Rule | Label |
|---|---|---|
| Name | Repository name, sanitized (§6), never truncated | [AR FR-06, NFR-08]; no truncation [S-7] |
| Visibility | `public` or `private`. Any other value GitHub reports is shown as reported, sanitized | [AR FR-06]; wording [S-7] |
| Description | Missing or empty → "no description". [S-7] The emptiness test runs on the **raw** text: a description made only of whitespace and neutralized characters (§3) → "no description". Otherwise the sanitized text is shown with leading and trailing whitespace trimmed, not truncated | [AR FR-06]; raw-text test, trimming, no truncation [S-7] |
| Last push | Date of last push as `YYYY-MM-DD` in the user's local time zone | [AR FR-06] |
| Last push missing | GitHub reports no push date → "never pushed" | [S-7] |
| Fork | Shown on every entry, with both states explicit (e.g. "fork: yes / no") | [AR FR-06]; explicit both states [S-7] |
| Archived | Shown on every entry, both states explicit | [AR FR-06]; [S-7] |
| README | Shown on every entry, both states explicit, per §3 | [AR FR-06, D-023]; matching details [S-6]; [S-7] |

Each repository occupies exactly one list entry [AR NFR-08]: no raw line break originating from GitHub data appears in the output, and DEV documents the layout rule that delimits an entry (P-1) so tests can count entries. Terminal wrapping of a long entry does not create a second entry. The visual layout (columns, separators) is DEV's, within these rules.

### 4.3 Failures before any listing request (guard and permission)

The guard is UC-01's; every row below is its §4.4 behavior seen through the listing. No listing request is sent in any row.

| Situation | Behavior | Exit | Label |
|---|---|---|---|
| No stored credential (never connected, or after logout) | Message explains how to connect | `1` | [AR FR-03, FR-32] |
| Stored credential unreadable | "the stored credential is unreadable; connect again" | `1` | [AR FR-03], [AD UC-01 S-4] |
| Keychain unavailable, locked or access refused | UC-01 §4.3 keychain message | `1` | [AR FR-03], [AD UC-01 S-6] |
| Refresh rejected, or `GET /user` 401 | "credential was rejected", how to connect again | `1` | [AR FR-03], [AD UC-01 §4.4] |
| Refresh rotated the pair but the write fails | "credential could not be saved", connect again | `1` | [AD UC-01 §4.4] |
| `GET /user` network failure or 5xx | Network or GitHub error | `1` | [AR NFR-04], [AD UC-01 §4.4] |
| `GET /user` rate limit | "rate limit reached", reset time when provided; no waiting, no re-send | `1` | [AD D-043, D-020, D-033] |
| `GET /user` 403 not a rate limit | "access restricted by GitHub", GitHub's sanitized message | `1` | [AD D-043, D-037] |
| Granted permissions lack `repo` | "insufficient permission", how to connect again | `1` | [S-2] |
| Granted permissions have `repo` but not `delete_repo` | Listing proceeds (§4.1); no delete-permission text, no device flow | `0` | [AR FR-33] |

Silent cases the guard handles and then continues (near-expiry refresh, refresh network failure, renamed login) behave as in UC-01 §4.4 and lead to §4.1.

### 4.4 Empty account

[AR FR-08] The listing is complete and the query returned zero entries: RepOps shows "no repositories found" and ends. No selection step starts (none exists in UC-02; UC-03 must keep this). Exit `0`. [S-9] No total line in this case. (A non-empty response whose entries are all dropped by S-5 is a failure, §4.1 step 5.)

### 4.5 Listing fails partway (FR-40)

[AR FR-40] If **any** listing request fails (the first page or a later one), or a pagination check fails, RepOps shows an error naming the cause and ends. It shows **no** entry, including those from pages already received, and starts no selection. No further listing request is sent; the failed one is not re-sent [AD D-033]. Exit `1` [AR NFR-05: listing failed].

**Classification order** [S-3] (QA-L02), first match wins. Message intents reuse UC-01 and BR-18 wording:

A **2xx response with no error entry is never a rate limit**, whatever its headers (GitHub sends `x-ratelimit-remaining` on every response, including the successful request that spends the last point) [S-3].

| # | Cause on a listing response | Reason shown | Label |
|---|---|---|---|
| 1 | Primary rate limit: `x-ratelimit-remaining: 0` on a **403 or 429**, or a GraphQL error entry typed as a rate limit (any status, including 200) | "rate limit reached", with the reset time when GitHub provides it; no waiting | [AD ADR-0005 item 4, D-020]; precedence [S-3] |
| 2 | Secondary rate limit: any 429 (even with no other signal), or a 403 or 200 carrying GitHub's secondary-limit error message (with `retry-after` when provided), or (amended by D-048, plan A-3) a 403 carrying `retry-after` with no other signal | "rate limit reached", with the retry-after wait when provided | [AD ADR-0005 item 4]; precedence [S-3] |
| 3 | 401 | "credential was rejected", how to connect again | [S-3] |
| 4 | 403 that is not a rate limit | Classified by ADR-0005 item 4a (below) | [AD D-038(2), ADR-0005 item 4a]; listing mapping [S-3] |
| 5 | Redirect (never followed, [AD ADR-0005 item 3]), 5xx (including 502 and 504, which GitHub uses for GraphQL timeouts), malformed body. Amended by D-048: any other status not listed in this table (e.g. 400, 404, 422) (plan A-4); a page with more entries than the page size, or a cursor longer than 1,024 bytes (plan A-7); a repository whose default branch exists but whose root tree cannot be read (plan A-1) | "unexpected response from GitHub", sanitized detail | [S-3]; [AD D-048] for the amended cases |
| 6 | Network failure or timeout (no response) | "network error" | [AR NFR-04]; [S-3] |
| 7 | Any other GraphQL error entry, **even with partial data** | "unexpected response from GitHub", GitHub's sanitized message | [S-4] |

**Non-rate-limit 403 on a listing request** [AD D-038(2), ADR-0005 item 4a] (rows 1, 2 and 4 of item 4a apply; row 3 is PATCH-only; the probe is read-only, one request, never retried, and not a retry under BR-11):

| Check | Reason shown | Label |
|---|---|---|
| 403 carries an `X-GitHub-SSO` header | "access restricted by GitHub", detail "single sign-on authorization required". No probe | [AD ADR-0005 item 4a row 2] |
| Otherwise, probe `GET /user` → 401 | "credential was rejected", how to connect again | [AD item 4a row 4] |
| Probe → rate limit | "rate limit reached", reset time when provided | [AD item 4a row 4] |
| Probe → 403 not a rate limit | "access restricted by GitHub", GitHub's sanitized message | [AD item 4a row 4] |
| Probe → 200 without `repo` | "insufficient permission", detail "a required permission was removed", how to connect again | [AD item 4a row 4] |
| Probe → 200 with `repo`, or network error, timeout, 5xx, unparseable, or (amended by D-048, plan A-5) a redirect or a 200 without the granted-permissions header | "access restricted by GitHub", the listing 403's sanitized message plus "; cause could not be determined". A viewer-level listing has no repository-specific case, so item 4a row 5 maps here | [S-3] |

**Pagination checks** (any failure → "unexpected response from GitHub"; RepOps never loops):

| Check | Label |
|---|---|
| More pages announced but no cursor; the same cursor repeated; an empty page that announces more pages | [S-4] |
| The same repository identifier (`databaseId`) received twice | [S-12] (fail-closed, not de-duplicated) |
| Loop bound: more entries received (counted **before** the S-5 drop) than the reported total plus one page size. The extra page tolerates repositories created during listing. No page-count bound: short non-last pages are legitimate (§3), and termination follows from this bound because every non-last page brings at least one entry (S-4) and duplicates fail (S-12) | [S-13], [AD D-046] (total as safety bound only) |

Every failure message also says that no list is shown because it would be incomplete, and that the user can try again later [S-3]. Reset times use the UC-01 format (UTC, RFC 3339), so guard and listing messages are consistent [S-3].

### 4.6 Interruption

[S-10] If the user interrupts during the guard or the listing, RepOps aborts the in-flight request without waiting for its timeout, sends no further request and shows no list. If the interrupt arrives between a refresh response and its write, the write completes first (UC-01 §4.4, AC-35). [AD D-046] Exit `1`.

[AD D-052] Note (amended by D-052, UC-03 plan D-5): "interrupt" means Ctrl+C or Ctrl+Break **and also** SIGTERM and a Windows console close, logoff or shutdown event (best effort: Windows may end the process after its timeout); each is handled like Ctrl+C, with the interrupt message and exit `1`.

### 4.7 Unexpected internal error

[AR NFR-05], [AD ADR-0008] A crash during the guard or the listing is a failure before confirmation: exit `1`, a short error, no stack trace as the only output [AR NFR-04], no list and no report.

## 5. Exit Status

Per NFR-05 / ADR-0008:

| Code | Cases in this UC |
|---|---|
| `0` success | Complete list shown (§4.1); empty account (§4.4, FR-08) |
| `1` failure | Every guard failure (§4.3); missing `repo` [S-2]; any listing failure or pagination check (§4.5, FR-40); all entries dropped [S-5]; interruption during the guard or the listing [AD D-046]; crash (§4.7) |
| `2` usage error | Invalid invocation (CLI level, P-1) |
| `3` partial failure | Not applicable (no repository is processed) |
| `4` cancelled | Not applicable (D-046) |

## 6. Messages

**Shown**: the entries (§4.2); "no repositories found"; [S-9] the total ("1 repository" / "N repositories"); guard messages (UC-01); listing failure reason (§4.5) with "no list shown because it would be incomplete".

**Never shown, logged or written to a file RepOps creates** [AR NFR-01, NFR-02, BR-15]: access token, refresh token, authorization headers, the keychain value. The token travels only in the request header, never in a URL or query string [AD UC-01 S-16]. The stable repository identifier is not displayed (§4.1 step 6); it is not a secret.

**Sanitization** [AR NFR-08], [S-14]: every GitHub-provided string shown (name, description, visibility value, relayed GitHub and GraphQL error messages) has the neutralized characters of §3 shown as visible escapes. Root tree entry names used for the README check are never displayed; only the yes/no result is. Emoji sequences joined by U+200D (ZWJ) therefore show an escape; this is an accepted consequence of NFR-08 (§10).

**Times**: push dates in the local time zone (FR-06); rate-limit reset times in UTC, RFC 3339, as in UC-01 [S-3].

All messages in English [AR NFR-12]; each error states what failed and, when known, what to do; never only a stack trace [AR NFR-04].

**Message intents** (not final copy): entry line; "no repositories found"; "1 repository" / "N repositories" [S-9]; "insufficient permission" + how to connect again [S-2]; listing failure: reason (§4.5) + "no list shown because it would be incomplete" + try again later; "access restricted by GitHub" + "single sign-on authorization required" or "; cause could not be determined"; guard messages reused from UC-01 unchanged.

## 7. Acceptance Criteria

Offline ACs use a fake GitHub gateway (records every request with its variables, returns scripted pages, headers and typed errors), a fake credential store, an injectable fixed local time zone (P-4), and sentinel values for every secret. "Lists" means the user runs the listing flow through the CLI command dispatch (command name per P-1). ACs on an [S-n] apply only if the owner approves that Suggestion; partial dependencies are marked inline (README). AC-01..AC-30 keep their revision-1 numbers; AC-31..AC-38 were added in revision 2.

**Successful listing**

- **AC-01** (FR-05, NFR-09, NFR-05; offline) Given a usable connection for `L` with `repo`, and a fixture of 150 owned repositories over three pages of 50 (amended by D-049: page size 50) mixing public, private, fork, non-fork, archived and non-archived, when the user lists, then the output has exactly 150 entries, each fixture repository exactly once; the gateway recorded exactly three listing requests, each after the first carrying the previous page's cursor as a variable; exit `0`. The same holds for 50 repositories in one page (one listing request) and for 51 over two pages (amended by D-049).
- **AC-02** (FR-06; offline) Given a known fixture repository (name, visibility private, description, push time, fork, not archived, `README.md` at the root), when the user lists, then its entry shows each FR-06 field with values matching the fixture. Given push time `2026-03-01T02:30:00Z` and local time zone UTC−03:00, the date shown is `2026-02-28`; with time zone UTC, `2026-03-01`.
- **AC-03** (FR-06; offline) Given repositories with a null description and an empty description, when the user lists, then each shows "no description". [S-7] A raw description made only of spaces, TAB, ESC, U+200B and U+202E also shows "no description"; a description `"  text  "` is shown as `text`; a repository with no push date shows "never pushed"; fork, archived and README show both states explicitly on every entry; descriptions of 350 and of 2,000 characters and a 100-character name are shown in full (amended by D-048, D-9: GitHub does not document a maximum description length; 350 is the commonly reported web-form limit and 2,000 covers longer API values; since nothing is truncated, the result does not depend on the real maximum).
- **AC-04** (FR-06, D-023; offline) Given root trees on the default branch containing, separately, `README.md`, `readme.rst` and `README`, when the user lists, then each shows README present. Given, separately, only `docs/README.md`, only `README-old.md`, a `README` directory, an empty repository (no default branch) and no README, then each shows README absent.
- **AC-05** [S-6] (FR-06; offline) Given root entries, separately, `ReAdMe.Md` (file), `README.md.bak` (file), `README` as a symbolic link, `README` as an executable file, `README.` (file) and `README` as a submodule, when the user lists, then the first four show README present and the last two show README absent.
- **AC-06** (FR-07, BR-01; offline) Given any listing, then every listing request asks for owner-affiliated repositories only. [S-5] Given the fake also returns one entry owned by `M` ≠ `L`, then that entry is not shown and the total excludes it.
- **AC-07** [S-8] (offline) Given repositories `beta`, `Alpha`, `gamma`, `alpha-2` returned in that order, when the user lists, then they are shown as `Alpha`, `alpha-2`, `beta`, `gamma`.
- **AC-08** [S-9] (FR-05; offline) Given 150 owned repositories, when the user lists, then the output ends with "150 repositories"; given 1, it ends with "1 repository". [S-5] Given 3 returned of which 1 is owned by `M`, it ends with "2 repositories", equal to the entries shown.
- **AC-09** (FR-08, NFR-05; offline) Given a complete listing whose query returned zero entries, when the user lists, then the output says "no repositories found", no other entry, total or prompt appears, exit `0`.
- **AC-10** (NFR-08; offline) Given names and descriptions containing ANSI escape sequences, `\n`, `\r`, TAB, DEL, U+0085, U+009B, U+202E, U+200B and U+200D, [S-14] plus U+2028 and U+2029, when the user lists, then none of those characters appears raw in the output (each is a visible escape), the output produces no terminal control effect, no raw line break originating from fixture data appears, and the number of entries counted by DEV's documented layout rule (P-1) equals the fixture count.
- **AC-11** (FR-05; offline) Given any successful listing, then no repository write request (visibility change or delete) was recorded, and the store changed only if the guard refreshed the credential.

**Listing fails partway (FR-40)**

- **AC-12** (FR-40, NFR-04, NFR-05, D-033; offline) Given two pages where page 1 succeeds and page 2 fails with, separately, a network error, a timeout, a 500, a 502, a 504 and a malformed body (including, [S-13], a first page whose reported total is missing, negative or not a number), when the user lists, then each run shows an error naming the cause, the output contains **no** repository name from page 1, no prompt appears, the gateway recorded no request after the failed one (not re-sent), exit `1`. The same holds when page 1 itself fails. [S-3] The message says "network error" for the network error and timeout and "unexpected response from GitHub" for the others, and says no list is shown because it would be incomplete. Amended by D-048: the same outcome ("unexpected response from GitHub", no list, exit `1`) holds for page 2 answering, separately, a 400, a 404 and a 422 (plan A-4); a page with 51 entries (amended by D-049: page size 50), and a cursor of 1,025 bytes (plan A-7); and a repository whose default branch exists but whose root tree is not readable (plan A-1, never shown as README absent).
- **AC-13** (FR-40, BR-18, D-020, ADR-0005 item 4; offline) Given page 2 answers with, separately, a 403 with `x-ratelimit-remaining: 0` (with a reset time and without), an **HTTP 200** with a GraphQL rate-limit error and `x-ratelimit-remaining: 0`, an HTTP 200 and an HTTP 403 each with a secondary-limit message and a retry-after wait, when the user lists, then no entry is shown, no further request is sent, exit `1`. [S-3] Every run says "rate limit reached" (never "unexpected response"), with the reset time (UTC, RFC 3339) or the wait when provided and no time otherwise. Given instead a bare 429 with no other signal, the output also says "rate limit reached", exit `1`; amended by D-048 (plan A-3), the same for a 403 carrying only `retry-after`, with the wait shown. **Negative case:** given page 1 is an HTTP 200 with data, no error entry and `x-ratelimit-remaining: 0`, and page 2 is normal, then the listing succeeds, all entries are shown, exit `0`.
- **AC-14** (FR-40; offline) Given page 2 answers 401, when the user lists, then no entry is shown, exit `1`. [S-3] The message says the credential was rejected and how to connect again.
- **AC-15** (FR-40, D-038(2), ADR-0005 item 4a, BR-11, NFR-08; offline) Given page 2 answers a 403 that is not a rate limit, with a message containing ANSI escapes and a sentinel, when the user lists, then no entry is shown, no sentinel appears, exit `1`, and: with an `X-GitHub-SSO` header, no `GET /user` probe is sent and the output says "access restricted by GitHub" with "single sign-on authorization required"; without it, exactly **one** `GET /user` probe is sent, never repeated, and the output says, per probe result: 401 → credential was rejected; rate limit → "rate limit reached"; 403 → "access restricted by GitHub"; 200 without `repo` → "insufficient permission" with "a required permission was removed". [S-3] Probe 200 with `repo`, and separately a probe network error, 5xx and unparseable body → "access restricted by GitHub" with the sanitized message and "; cause could not be determined". Amended by D-048 (plan A-5): the same for a probe answered with a redirect, and for a probe 200 without the granted-permissions header (never "insufficient permission").
- **AC-16** (FR-40, ADR-0005 item 3; offline) Given page 2 answers a 307 redirect, when the user lists, then the redirect is not followed (no request to the `Location`), no entry is shown, exit `1`.
- **AC-17** [S-4] (FR-40, NFR-08; offline) Given page 2 returns repository data **and** a GraphQL error entry not typed as a rate limit, whose message contains ANSI escapes and a sentinel, when the user lists, then no entry is shown, the message says "unexpected response from GitHub" with the sanitized error text and no sentinel, exit `1`. Given, separately, a page announcing more pages with no cursor, a page repeating the previous cursor, and an empty page announcing more pages, then each run ends with "unexpected response from GitHub", exit `1`, and the gateway records no listing request after the anomalous page (no loop).
- **AC-31** [S-12] (FR-40; offline) Given page 1 and page 2 both contain an entry with the same `databaseId`, when the user lists, then no entry is shown, the message says "unexpected response from GitHub", exit `1`.
- **AC-32** (FR-05, FR-40; offline) Given a reported total of 150 and pages of 30, 50 and 50 entries (more announced) then 20 entries (no more) (amended by D-049: page size 50), when the user lists, then all 150 entries are shown and four listing requests were recorded.
- **AC-33** [S-13] (FR-40, D-046; offline) Given a reported total of 150 (page size 50, amended by D-049) and a fake that keeps announcing more pages of 50 with distinct cursors and new identifiers, when the user lists, then the listing stops with "unexpected response from GitHub" once more than 200 entries (150 + 50) have been received, i.e. after 5 full pages, no entry is shown, exit `1`. Given instead 151 entries served as 50 + 50 + 50 + 1 (one repository created during listing; amended by D-049), the listing succeeds. Given a total of 150 served as pages of 40 + 40 + 40 + 30 (more announced on the first three), the listing succeeds with 150 entries and 4 listing requests.
- **AC-34** [S-11] (FR-05; offline) Given any listing, then every listing request carries the same explicit order on the immutable key chosen in P-2: creation time ascending (amended by D-048; S-11's condition is met, so this AC is mandatory).

**Owner check (S-5)**

- **AC-35** [S-5] (BR-01; offline) Given the guard login `L` and entries whose owner is `l` (differs only in case), when the user lists, then those entries are shown. Given the guard reports the renamed login `L2` and the entries are owned by `L2`, then they are shown. Given a non-empty response whose entries are all owned by `M`, then no entry is shown, the output says "unexpected response from GitHub" (not "no repositories found"), exit `1`.

**Guard and permissions, end to end (re-verification of FR-03, FR-32, FR-33, D-040)**

- **AC-18** (FR-03, D-040, NFR-05; offline, end-to-end) Given no stored credential, and separately an unreadable entry and an unavailable keychain, when the user lists, then the gateway records **no listing request**, the message explains how to connect (or the UC-01 unreadable/keychain message), exit `1`.
- **AC-19** (FR-03, D-040; offline, end-to-end) Given a stored credential whose refresh is rejected, and separately one whose `GET /user` returns 401, when the user lists, then no listing request is recorded, the output says the credential was rejected and how to connect again, exit `1`.
- **AC-20** (FR-03, D-043, BR-18; offline, end-to-end) Given `GET /user` answers, separately, a rate limit and a 403 that is not a rate limit, when the user lists, then no listing request is recorded, the output says "rate limit reached" (reset time when provided) or "access restricted by GitHub" (sanitized message), exit `1`. Given `GET /user` fails with a network error or 5xx, then no listing request is recorded, exit `1`.
- **AC-21** (FR-32, FR-03, D-040; offline, end-to-end) Given a connected user who lists successfully, when the user logs out and then lists, then the second listing records no listing request, says how to connect, exit `1`.
- **AC-22** (FR-33, D-040; offline, end-to-end) Given granted permissions `repo` only (no `delete_repo`), when the user lists, then the listing completes per AC-01, no delete-permission text appears, no device-code request is recorded, exit `0`.
- **AC-23** [S-2] (FR-05; offline) Given the guard passes but granted permissions lack `repo`, when the user lists, then no listing request is recorded, the output says "insufficient permission" and how to connect again, exit `1`.
- **AC-24** (ADR-0003 item 6, UC-01 AC-13; offline, end-to-end) Given an access token near expiry and a refresh returning a new pair, when the user lists, then the store holds the new pair before the first listing request, every listing request uses the new token, and no refresh-related output appears.
- **AC-25** (D-046, UC-01 AC-35; offline) Given the user interrupts, separately, during the guard's `GET /user`, between a refresh response and its write, and while page 2 is pending, when RepOps ends, then no list is shown and exit `1`. [S-10] No request is sent after the interrupt; in the refresh case the store holds the complete new pair; with a fake that never answers page 2, RepOps ends within 1 s of the interrupt (not after the per-request timeout).

**Cross-cutting**

- **AC-26** (NFR-01, NFR-02, BR-15; offline) Given sentinel access and refresh tokens, when every flow above runs, then no sentinel appears in stdout, stderr, logs, panic output, any file RepOps created, or any request URL or query string recorded by the fake; the token appears only in the authorization header of recorded requests.
- **AC-27** (NFR-10; offline) Given any listing run, then every recorded request goes to GitHub's API (the guard's `GET /user`, the refresh endpoint, the listing endpoint, the item 4a probe) and nowhere else.
- **AC-28** (NFR-12, NFR-04; review) Given the message catalogue for this UC, then every message is English, states what failed and, when known, what to do, and none is only a stack trace.
- **AC-29** (NFR-03; CI) Given CI runners on Windows, macOS and Linux, the offline ACs pass on each. *Until CI exists (separate owner authorization), run on Windows only (D-025).*
- **AC-36** (NFR-05, NFR-04, ADR-0008, NFR-01; offline) Given a forced panic during the listing (after page 1), when RepOps ends, then exit `1`, a short error is shown, no stack trace is the only output, no entry and no report appear, and no sentinel appears.
- **AC-37** (NFR-08; offline) Given descriptions in Japanese, Arabic without bidi controls, and with single emoji (e.g. U+1F600), when the user lists, then they are shown unchanged. Given an emoji ZWJ sequence, then each U+200D is shown as a visible escape (§6).
- **AC-38** [S-15] (NFR-08; review) Given the listing adapter, then the GraphQL query text is a constant, the cursor and all other values are passed only as GraphQL variables (no string interpolation into the query), and only `query` operations are sent (no `mutation`).
- **AC-30** (FR-03, FR-05, FR-06, FR-32, FR-33, D-046; **live**, machine account only, owner approval before the run, read-only) Preconditions: RepOps connected as the machine account with `repo` only (no `delete_repo`), with the browser session verified as the machine account (D-026); the machine account has at least one repository with a root README and one without (fixture repositories; if missing, they are created only with the owner's approval, as a separate write step before the run). **Expected set**: the owner, signed in **as the machine account** in the browser, notes the **names** of every repository listed on the account's Repositories tab and their count; no token is extracted from RepOps and the owner's development credentials are not used. Precondition the owner checks before the run: the tab, viewed as the machine account, shows the account's private repositories too (or the machine account has none). If it does not show them, the run is not started and the PO is told, so the procedure can be revised. When the user lists, then the set of names shown equals the noted set and the number of entries equals the noted count, the two fixture repositories show README present and absent respectively, exit `0`. When the user then logs out and lists again, the output says how to connect, exit `1`. No repository is changed. Afterwards the RepOps app authorization is revoked on the machine account at https://github.com/settings/applications. ≥150 repositories and FR-07 are verified offline only (AC-01, AC-06).

## 8. Edge Cases

- A repository created, deleted or renamed on GitHub while the pages are being fetched may be missing or appear under its old name; the list is a snapshot, not detected (§10). Later steps revalidate (BR-17). A repository created during listing can add at most a few entries; the S-13 bound tolerates one extra page.
- A push or update during listing: with the stable order of S-11 (creation time ascending, amended by D-048) it cannot move a repository across a page boundary. Repositories created in the same second, or a deletion during listing, depend on undocumented GitHub behavior (§10).
- Empty repository (no default branch): README absent [AR FR-06]; push date may be missing → "never pushed" [S-7].
- A repository whose root tree is very large: the README result depends on GitHub returning the full root entry list, and a heavy page may fail (P-2, §10).
- Repositories disabled or locked by GitHub but still owned: listed as GitHub reports them; operations on them are UC-04/UC-05 concerns.
- The user renames their login between connect and listing: the guard continues as the new login (UC-01 S-15); S-5 compares with that login, case-insensitively (AC-35).
- Two RepOps processes at once: UC-01 §8 applies (a concurrent refresh can make the other run fail with "credential was rejected").
- Descriptions with emoji or non-Latin text are shown as-is, except neutralized characters; emoji joined by U+200D show an escape (AC-37).

## 9. Security Notes

- [AR NFR-08] Repository names, descriptions and relayed messages are untrusted; they are sanitized before display and never interpreted. Root tree entry names are compared, never displayed.
- [S-15] The pagination cursor is GitHub-provided (untrusted): it is sent back only as a GraphQL variable; the query text is constant; the listing sends no `mutation`. Amended by D-048 (plan A-7): a cursor longer than 1,024 bytes is a malformed response; the cursor is never displayed or logged.
- [AD ADR-0005 item 3] Listing requests never follow redirects.
- [AD UC-01 S-16] The token is sent only in the authorization header.
- [AR NFR-10] Listing contacts only GitHub.
- [AR BR-01] Owner-only query; [S-5] dropping any non-owned entry keeps a GitHub-side anomaly from reaching UC-03..UC-05.

## 10. Known Limitations

- The list is a snapshot of one moment; changes during or after listing are not reflected (later steps revalidate, BR-17).
- [AR FR-40], [AD ADR-0005 item 2] Reading the full list may need several pages; the user sees nothing until all pages arrive. No progress indicator is required.
- [S-4] A repository with an extremely large root may make every listing fail (GitHub resource limits or timeouts, never re-sent, no fallback), unless P-2 shows otherwise. A README "unknown" fallback is not proposed: it would need an FR-06 change; the PO raises it only if P-2 shows a real risk.
- [S-6] A symbolic link named `README` counts as present even if its target is missing or a directory.
- [S-7] Long descriptions are not truncated, so entries may wrap on narrow terminals.
- [AR NFR-08] Emoji ZWJ sequences show a visible escape for each U+200D.
- [AD UC-01 S-2] One extra `GET /user` request per run (guard), plus one probe only after a non-rate-limit 403 (D-038(2)).
- [AD D-046] RepOps does not compare the listed count with GitHub's reported total; FR-05's count comparison is a test check (AC-01, AC-30).
- [AD D-046] FR-07 (organization and collaborator repositories absent) is verified offline only (AC-06): the request asks owner affiliation only and S-5 drops other owners; GitHub's live behavior is not checked.
- [AD D-025] Validated on Windows only until CI exists (AC-29).
- [AD D-048] (amended by D-048, plan D-3) GitHub does not document how repositories with the same creation time (one-second resolution) are ordered, nor what its pagination cursors encode (they are opaque). If a cursor behaved like an offset, a repository **deleted** during listing could shift the next page so that another repository is missed, and the miss would not be detected. A duplicate caused by such a shift is caught (S-12, the listing fails). Both need a concurrent change during the listing, which is a snapshot anyway (later steps revalidate, BR-17).
- [AD D-048] (amended by D-048, plan A-1) A repository whose default branch exists but whose root tree GitHub cannot return makes every listing fail ("unexpected response from GitHub") until the cause is fixed on GitHub; there is no "README unknown" fallback (it would need an FR-06 change). Same nature as the large-root limitation above.

## 11. Suggestions for Approval

**All Suggestions S-1..S-15 were approved by the owner (D-047, 2026-12-07); S-11 is conditional on DEV P-2.** "ACs" lists the ACs (or AC parts) each Suggestion makes mandatory. QA opinions from the [UC-02 spec review](../qa/spec-review-uc-02.md) and its re-review (revision 2); revision 3 includes every adjustment QA asked for.

| ID | Suggestion | ACs | QA opinion |
|---|---|---|---|
| S-1 | UC-02 delivers a read-only listing the user can run on its own: complete list (or "no repositories found", or an error), then RepOps ends; no selection, no filter. UC-03 reuses the same listing, fields and order as input to selection | Basis of every AC in §7 | Supports: smallest deliverable that verifies FR-05..FR-08 and FR-40 end-to-end |
| S-2 | Listing requires `repo` in the guard session's granted permissions; missing → "insufficient permission" + how to connect again, no listing request, exit `1`. Rationale: without `repo` GitHub silently returns only public repositories | AC-23 | Supports strongly (silent incompleteness risk); rationale added |
| S-3 | Listing failure classification, first match wins: primary rate limit (`x-ratelimit-remaining: 0` on 403/429, or a GraphQL rate-limit error at any status incl. 200) → secondary limit (any 429, or a 403/200 with the secondary-limit message) → 401 → non-rate-limit 403 per item 4a (listing mapping: probe 200 with `repo` or probe error → "access restricted by GitHub" + "; cause could not be determined") → redirect/5xx (incl. 502/504)/malformed → network error. A 2xx with no error entry is never a rate limit. Every message adds "no list shown because it would be incomplete" + try again later; reset times in UTC RFC 3339 as UC-01 | AC-12..AC-15 (message and mapping clauses) | Supports, provided the item 4a probe is applied (QA-L01) and the precedence is stated (QA-L02), with rate-limit headers counted only on 403/429 (QA-L15). All applied |
| S-4 | Any other GraphQL error entry fails the whole listing, even with partial data; pagination anomalies (no cursor, repeated cursor, empty page announcing more) fail as "unexpected response", never loop. Limitation: a huge root may fail every run | AC-17 | Supports, with rate limit first (QA-L02), duplicates and loop cap (QA-L03) and the large-root limitation (QA-L04). Applied (S-12, S-13, §10) |
| S-5 | Defense in depth for BR-01: drop entries whose owner is not the guard login, ASCII case-insensitive; if a non-empty response loses **every** entry, fail as "unexpected response" (never "no repositories found") | AC-06 (second sentence), AC-35 | Supports, with case-insensitive comparison and "all dropped → fail" (QA-L05). Applied |
| S-6 | README matching details: file = regular, executable or symbolic-link entry (not directory or submodule); ASCII case-insensitive; `<extension>` = at least one character after the first dot | AC-05 | Supports; consistent with D-023 and FR-06; symlink limitation acceptable |
| S-7 | Display details: visibility as `public` / `private`; fork, archived and README with both states on every entry; missing push date → "never pushed"; "no description" when the **raw** description is only whitespace and neutralized characters; sanitized description trimmed; names and descriptions never truncated | AC-03 (S-7 clauses) | Supports, once the emptiness test is on raw text (QA-L06). Applied |
| S-8 | Display order: case-insensitive ascending by name. Alternative: most recent push first | AC-07 | Supports name order: deterministic and testable; push order depends on time zone and changes between runs |
| S-9 | Show the total after the list: "1 repository" / "N repositories", equal to the entries shown; no total for an empty account | AC-08 | Supports, with singular and "total = entries shown" (QA-L13). Applied |
| S-10 | Interrupt during guard or listing: the in-flight request is aborted, no further request, no list; a refresh write in progress completes first; RepOps ends within 1 s of the interrupt | AC-25 (S-10 clauses) | Supports, with a promptness bound (QA-L08(c)). Applied |
| S-11 | Request the listing in a stable order on an immutable key (e.g. creation time ascending, P-2), so a push during listing cannot hide or duplicate a repository. **Approve as conditional on P-2**: if no such order exists, the §8 fallback applies (new Open question). **Condition met (amended by D-048):** P-2 confirmed `CREATED_AT ASC`; tie-break/cursor limitation in §10 | AC-34 | Supports, conditional on P-2 finding an immutable-key order |
| S-12 | The same `databaseId` received twice → "unexpected response", no list (fail-closed, not de-duplicated) | AC-31 | Supports (fail-closed) |
| S-13 | Loop bound by entries only: more entries received (before the S-5 drop) than the reported total plus one page size → "unexpected response". No page-count bound. A missing or invalid total is a malformed body. The total is used only as this bound (D-046) | AC-33; AC-12 (missing/invalid total clause) | Supports, only in this entry-bound form (QA-L14). Applied |
| S-14 | Line and paragraph separators U+2028 / U+2029 are neutralized like control characters (NFR-08 names only C0/C1 and bidi/format) | AC-10 (U+2028/U+2029 clause) | Supports (the existing sanitizer already escapes them) |
| S-15 | Constant query text; the cursor and every value only as GraphQL variables; only `query` operations | AC-38 | Supports |

## 12. Open Points

**Open questions for the owner**

- Approve or reject each S-1..S-15 (§11).

**Owner decisions recorded (D-048)**

- [AD D-048] Command `repops list`; P-2 answered (S-11 met with `CREATED_AT ASC`); AC-03 reading (D-9); plan assumptions A-1, A-3, A-4, A-5, A-7 recorded in §3, §4.5, §7 and §10 (A-2 and A-6 are implementation details with no spec change).

**Owner decisions recorded (D-046)**

- OQ-1 → [AD D-046] Interrupting during the guard or the listing exits `1`; an interrupt during selection is UC-03's decision (§4.6, AC-25).
- OQ-2 → [AD D-046] No comparison of the listed count with GitHub's reported total; the total serves only as a pagination safety bound (S-13, §10).
- OQ-3 → [AD D-046] AC-30 is a read-only live check on the machine account, with the count procedure and README fixture repositories stated; FR-07 is verified offline only, recorded in §10.

**Technical points for DEV** (not decided here)

- P-1: answered (amended by D-048): `repops list`, no flags; one line per repository (the layout rule for AC-10); list on stdout, errors on stderr; usage errors exit `2`.
- P-2: answered in the [plan](../architecture/plans/uc-02-implementation-plan.md) §4 (amended by D-048): `CREATED_AT ASC` with `ownerAffiliations: [OWNER]`; README from the default branch's root tree; description maximum not documented (AC-03 reading, D-9). Still open: the M-1 measurement (authorized by D-048) of a page that includes a repository with thousands of root entries: whether GitHub returns the complete root entry list, the body size, and whether page size 100 holds (QA-L04). Amended by D-049: M-1 and M-2 done; page size is **50** (GitHub's 10 s per-request limit).
- P-3: the exact rate-limit signals for §4.5 rows 1–2: header names (`x-ratelimit-remaining`, `x-ratelimit-reset`, `retry-after`), GraphQL error `type` values for rate limits, and GitHub's secondary-limit message.
- P-4: local time zone source for the push date and how tests inject a fixed zone (on Windows, `TZ` is not the normal source) (AC-02).
- P-5: reuse the guard session (login, permissions, token) for the listing; no second `GET /user` except the item 4a probe.
- P-6: per-request timeout for listing pages (ADR-0005 item 7), and aborting the in-flight request on interrupt (S-10).

**Handed to other specs**

- UC-03 (#11): selection on top of this listing, reusing the S-7 fields and S-8 order so the two views do not diverge; name filter (D-018); "no repositories match"; keeping FR-08 / FR-40 ("no selection step starts"); exit code of an interrupt during selection (D-046).
- UC-04 (#13), UC-05 (#14): FR-33 end-to-end re-verification for visibility change and deletion (D-040).
