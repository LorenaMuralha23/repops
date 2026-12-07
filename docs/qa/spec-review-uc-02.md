# QA Review: UC-02 List Owned Repositories (spec)

> **Status:** QA review of a Draft spec, 2026-12-07. Issue [#10](https://github.com/LorenaMuralha23/repops/issues/10).
> **Reviewed:** [uc-02-list-owned-repositories.md](../specs/uc-02-list-owned-repositories.md) (draft, uncommitted on branch `docs/10-spec-list-repositories`; AC-01..AC-30, S-1..S-10, OQ-1..OQ-3), against [specs/README.md](../specs/README.md), [UC-01 spec](../specs/uc-01-connect-github-account.md) (§1 table, §4.4, §4.5, §12), [requirements.md](../product/requirements.md) (FR-03, FR-05..FR-08, FR-32, FR-33, FR-40, NFR-01..NFR-05, NFR-08..NFR-12), [business-rules.md](../product/business-rules.md) (BR-01, BR-15, BR-17, BR-18), [decisions.md](../decisions.md) (D-018..D-020, D-023, D-025, D-026, D-032, D-033, D-036..D-040, D-043), [ADR-0005](../architecture/adr/0005-github-api-access.md), [ADR-0008](../architecture/adr/0008-exit-status-codes.md), Issue #10 (body and comments), and the UC-01 code in `internal/` (read only, to check guard/permission assumptions).
> **External reference:** GitHub docs, [GraphQL rate and query limits](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api) (read 2026-12-07).
> **Scope:** document review only. Nothing was executed. Every finding is a QA suggestion; the PO revises the spec and the owner decides.

## Verdict

**Changes requested before owner approval.** No Blocker. Three Majors (QA-L01..QA-L03) must be resolved in the spec first; the Minors can be resolved in the same revision.

What is good: scope is tight and the UC-03 boundary is clean (selection, filter, "no repositories match" and FR-08/FR-40 "no selection step" are handed to #11); the D-040 re-verification is mapped explicitly (FR-03 → AC-18..AC-20, FR-32 → AC-21 + AC-30, FR-33 → AC-22 + AC-30) and runs through the real flow with fakes only at the ports; FR-40 is enforced on every page including page 1, with no re-send; pagination anomalies cannot loop; README edge cases follow D-023 and FR-06's verification fixtures exactly; time-zone conversion has a concrete boundary fixture (AC-02); the only live AC is read-only on the machine account with approval before the run.

**Code assumptions checked (UC-01, `internal/`):** `auth.Guard` returns a `Session{Login, Scopes, Access}` from one `GET /user` (`internal/core/auth/guard.go`), so S-2 (scope check), S-5 (login comparison) and P-5 (reuse, no second `GET /user`) are feasible without guard changes. A non-rate-limit 403 on `GET /user` becomes `*AccessRestrictedError` and a rate limit a `*ports.RateLimitError`, matching §4.3. `ports.User` carries no `public_repos` / `owned_private_repos` (relevant to QA-L12). `text.Sanitize` **escapes** C0/C1, Cf, Zl and Zp runes and never removes them (relevant to QA-L06, QA-L07).

## Major

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-L01 | S-3, §4.5 row "403 that is not a rate limit", AC-15 | The spec says a non-rate-limit 403 on a listing request is "access restricted by GitHub" with **no** ADR-0005 item 4a probe, and AC-15 asserts that no extra `GET /user` is sent. ADR-0005 item 4a is titled "**Any** non-rate-limit 403, API or git", and **D-038(2)** confirms that the probe "applies to any non-rate-limit 403 from both git and the API". The listing query is an API request, so S-3 contradicts an accepted decision as literally worded. The README says a spec that needs a decision changed raises an Open question; a Suggestion cannot carve out an exception. The exit code is `1` either way; what differs is the **reason** shown: without the probe a revoked token, a removed `repo` scope or an SSO block all read "access restricted by GitHub". | Choose one and say so in the spec: **(a)** apply item 4a to listing 403s, rows 1, 2 and 4 (row 3 is PATCH-only): rate-limit signals → "rate limit reached"; `X-GitHub-SSO` → "access restricted by GitHub", detail "single sign-on authorization required"; otherwise one read-only `GET /user` probe, never retried: 401 → "credential was rejected"; rate limit → "rate limit reached"; 403 → "access restricted by GitHub"; 200 without `repo` → "insufficient permission"; 200 with `repo`, or network/5xx/unparseable → "access restricted by GitHub" with the sanitized message plus "; cause could not be determined" (a viewer-level listing has no repository-specific case). Rewrite AC-15 to assert one probe and each mapped reason. **(b)** Keep "no probe" and raise it as **OQ-4** for the owner: "D-038(2)/item 4a apply to batch-time 403s only; a listing 403 stops the listing without a probe" (needs a decision entry). **QA recommends (a)**: one read-only request, consistent with D-038 and with how the same 403 will be read in UC-04..UC-06, and a more useful message. |
| QA-L02 | S-3 vs S-4 precedence; §4.5; AC-13, AC-17; P-3 | GitHub documents that a GraphQL **primary** rate limit answers **HTTP 200** with an error message in the body and `x-ratelimit-remaining: 0`, and a **secondary** limit answers **200 or 403** with an error message. So a rate limit on a listing page usually arrives as "a response carrying a GraphQL error entry", which §4.5 maps to "unexpected response from GitHub" (S-4, AC-17), while the rate-limit row (S-3, AC-13) says "rate limit reached". For the same input the two ACs require different messages. P-3 leaves recognition to DEV, but the user-visible reason is a product decision. The same applies to a GraphQL error typed as a rejected credential or insufficient scopes. | State the classification order in §4.5, first match wins: (1) rate-limit signals, whatever the status (`x-ratelimit-remaining: 0`, `retry-after`, a GraphQL error typed as a rate limit, or a secondary-limit message) → "rate limit reached"; (2) 401 → "credential was rejected"; (3) non-rate-limit 403 → QA-L01; (4) redirect, 5xx (including GraphQL timeouts, which GitHub documents as **502/504**), malformed body → "unexpected response from GitHub"; (5) any other GraphQL error entry, even with partial data → "unexpected response from GitHub". Extend AC-13 with "HTTP 200, GraphQL rate-limit error, `x-ratelimit-remaining: 0`" and "HTTP 200 and HTTP 403 with a secondary-limit message"; extend AC-12 with 502 and 504. Narrow P-3 to the exact signals (header names, error `type` values). |
| QA-L03 | Completeness of pagination; §3 "complete listing"; §4.1 step 3; AC-01, AC-17; §8 | §3 equates "complete" with "the last page says no further page". That only holds if the order of the paginated connection is **stable** while pages are fetched. If GitHub orders the connection by a mutable field (update or push time), a push during listing can move a repository across the cursor: it is missed (silently incomplete) or appears twice. §8 covers creation, deletion and rename, not reordering. Also unspecified: (a) the same `databaseId` on two pages (AC-01 says "each exactly once" but no rule says what happens); (b) a page with fewer than 100 entries that still announces more (legitimate; must continue, not be treated as the last page); (c) a never-ending sequence of **distinct** cursors (the repeated-cursor check does not catch it). | Add [S] behavior: the listing is requested in an explicit, stable order on an immutable key (P-2 to confirm the GraphQL `orderBy` options, e.g. creation time ascending), so a push or update during listing cannot hide a repository; display order stays S-8. Add [S]: a `databaseId` received twice → "unexpected response from GitHub", no list (QA's preference, fail-closed), or de-duplicate (owner's call). Add [S]: a loop cap, e.g. more entries received than the connection's reported total plus one page, or more than ⌈total/100⌉ + 1 pages → "unexpected response". Add ACs: a duplicate `databaseId` across pages; a short non-last page (e.g. 60 entries, more announced, then 90) → all 150 shown; distinct cursors beyond the cap → anomaly, bounded number of requests. Add the reordering case to §8 with its resolution. |

## Minor

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-L04 | README data and GraphQL resource limits; S-4; P-2; §10 | GitHub documents that a query using too many resources can return **partial results with an error**, and heavy queries can time out (502/504, with extra rate-limit cost). The README check reads root tree entries for 100 repositories per page. If one repository has a very large root, the page may fail on **every** run (deterministic, never re-sent), so the user can never list. ADR-0005's "1 point per page" was measured on small machine-account repositories. | Keep S-4 (fail-closed is right for repository entries), but: make P-2 measure a page with a large root (e.g. thousands of root entries) and decide page size accordingly; add §10 "a repository with an extremely large root may make the listing fail on every run (no fallback)" unless P-2 shows otherwise. Optionally offer the owner an alternative: a README-specific error leaves the entry with README "unknown" instead of failing the list (needs an FR-06 clarification, so an OQ). |
| QA-L05 | S-5 owner comparison; §8 renamed login | GitHub logins are case-insensitive. A case-sensitive comparison between the entry owner and the session login, or a rename between `GET /user` and the listing, drops **every** entry and shows "no repositories found", exit `0`: an empty list presented as complete. No AC covers the rename interplay that §8 describes. | Specify an ASCII case-insensitive comparison (or compare owner identifiers if P-2 makes that cheap). Add [S]: if a non-empty listing drops **every** entry under S-5, fail with "unexpected response from GitHub" instead of "no repositories found". Add ACs: entries whose owner differs only in case → shown; guard rename `L` → `L2` with entries owned by `L2` → shown. |
| QA-L06 | S-7 "empty after sanitization and trimming"; AC-03; §8 emoji | NFR-08 allows "removed **or** shown as visible escapes", and the existing `text.Sanitize` escapes (never removes). With escaping, a description of only control characters becomes visible escapes and is never empty, so the AC-03 clause depends on an unstated choice. It is also unclear whether descriptions are displayed trimmed. §8 says emoji are "shown as-is", but U+200D ZERO WIDTH JOINER is a format character (Cf): emoji ZWJ sequences will show a visible escape. | Define the test on the **raw** text: a description made only of whitespace and characters that NFR-08 neutralizes → "no description"; otherwise display the sanitized text (state whether leading/trailing whitespace is trimmed). In §8, say that emoji sequences joined by U+200D show the escape (accepted consequence of NFR-08), or raise an exemption as an OQ. |
| QA-L07 | AC-10 fixture and "one entry" observability | AC-10 omits TAB, DEL, C1 controls (U+0085 NEL, U+009B CSI), U+2028/U+2029 (line/paragraph separators, not C0/C1 or Cf but they break lines in some terminals), and ZWJ. "Exactly one entry per repository" is not observable while the layout is DEV's (an entry may span lines). Hostile text in relayed GraphQL error messages (AC-17) is not in a hostile fixture. Repository **names** are restricted by GitHub, so the description is the realistic vector; name fixtures are still fine for defense in depth. | Add those characters to AC-10, and a relayed GraphQL error message with ANSI escapes and a sentinel to AC-17. Make "one entry" observable: no raw line break originating from GitHub data appears in the output, and the number of entries parsed by the test's layout rule equals the fixture count (DEV documents the rule in P-1). |
| QA-L08 | Missing ACs | No AC for: (a) a forced panic during listing → exit `1`, short error, no stack trace, no report (ADR-0008, NFR-05 verification "forced crash before confirmation"); (b) §8 non-Latin text and emoji shown unchanged (except QA-L06); (c) interrupt promptness: the in-flight request is aborted and RepOps ends without waiting for the per-request timeout (ADR-0005 item 7, 30 s); (d) a description at GitHub's maximum length and a 100-character name ("longest fixture name" in AC-03 is not a value). | Add (a) and (b) as offline ACs; add (c) to AC-25 under S-10 with a bound (e.g. "ends within 1 s of the interrupt with a fake that never answers"); make AC-03 concrete for (d). |
| QA-L09 | Security of the listing request; AC-11 | The pagination cursor is **GitHub-provided** (untrusted) and is sent back in the next request. Nothing says it travels as a GraphQL variable rather than being interpolated into the query text. AC-11 ("no write request recorded") is vacuous offline while the fake gateway has no write methods. | Add to §9 [S]: the query text is constant; the cursor and every other value travel only as GraphQL variables; the listing sends only `query` operations (no `mutation`). Add a **review** AC for that, and keep AC-11 as is for when write methods exist. |
| QA-L10 | AC-30 (live) executability; FR-07 coverage | (a) `owned_private_repos` is only returned to the account itself. The development `gh` credentials are the owner's (CLAUDE.md: separate from the application's), and RepOps' stored token must never be extracted, so "a read-only method shown to the owner first" has no obvious candidate. (b) The README part needs at least one machine-account repository with and one without a root README; if they do not exist, creating them is a write. (c) FR-07's Verification column ("a known collaborator or organization repository is absent") is only verified offline (AC-06, which checks the request and S-5, not GitHub's behavior); Issue #10 requires each FR to meet its Verification column. | (a) Name the method in AC-30, e.g. the owner, signed in **as the machine account** in the browser, reads the repository count on the account's Repositories tab (public + private), or the machine account has no private repositories and the public count suffices. (b) Add a precondition listing the two fixture repositories, with "create them only with owner approval" if absent. (c) Add to §10 that FR-07 is verified offline only; in OQ-3 offer the owner a live option (e.g. the machine account creates a free organization with one empty repository, a write on the machine account needing approval) or an explicit acceptance of the gap for the Issue criterion. |
| QA-L11 | §2 "Issue note" row; §12 "For the orchestrator" | Both say Issue #10's description still calls the README indicator conditional on D-019. The current Issue body says: "The README-present indicator in FR-06 is unconditional (D-023; root README file, any extension, case-insensitive)". The note is stale and repeats in the PO's Issue comment. | Remove the §2 row and the §12 item (keep D-023 in the Decisions row). |
| QA-L12 | AC-01 count oracle | "`GET /user` reporting `public_repos` + `owned_private_repos` = 150" is not observable offline: `ports.User` carries no counts, and OQ-2 rejects a runtime check, so the code never reads them. The oracle is the fixture. | Rephrase: "a fixture of 150 owned repositories"; keep the GitHub-reported count comparison only in AC-30. |
| QA-L13 | Message details | (a) The rate-limit reset time format and time zone are unspecified (UC-01's code prints UTC, RFC 3339), while push dates use the local time zone; a user reading both may be confused. (b) S-9: singular "1 repository" not stated; the total must equal the entries shown (after S-5). | (a) State in §6 that reset times follow the UC-01 format (or local time; PO's call), consistently. (b) Add the singular form and "total = entries shown" to S-9 / AC-08. |

## Notes (no change required)

- **Scope boundaries:** UC-03 (#11) boundary is correct (FR-09..FR-14, FR-10/D-018, BR-02 out; FR-08/FR-40 "no selection step" handed over). UC-06 (#12) boundary is correct: the listing keeps `databaseId` for BR-17 and does not revalidate. Suggest the §12 hand-over to UC-03 also says that the selection list reuses the S-7 fields and the S-8 order, so the two views do not diverge.
- **D-040 re-verification:** complete. For AC-18..AC-22 to be end-to-end, the test should enter through the CLI command dispatch (P-1), not call the core function directly; worth a sentence in §1.
- **Owner-only listing (BR-01):** the request asks owner affiliation only (AC-06) plus S-5. Forks, archived and private are included explicitly (AC-01). Organization and collaborator repositories cannot be produced offline except through the fake, so QA-L10(c) applies.
- **No writes / no tokens:** AC-11, AC-26, AC-27 and §9 are adequate, with QA-L09.
- **Time zones:** AC-02 is a good boundary test; P-4 must make the fixed zone injectable (on Windows, `TZ` is not the normal source).
- **Empty account:** AC-09 covers FR-08 and exit `0`; also "no total line" (S-9).

## QA Opinion on Suggestions (for §11)

| ID | QA opinion |
|---|---|
| S-1 | Supports. A read-only standalone listing is the smallest deliverable that verifies FR-05..FR-08 and FR-40 end-to-end; UC-03 reuses it. Command name stays P-1. |
| S-2 | Supports strongly. Without `repo`, GitHub returns only public repositories with **no error**, so the listing would be silently incomplete: a direct risk to FR-05 and the "never incomplete" rule. Suggest the PO state this rationale; consistent with UC-01 §4.5. |
| S-3 | Supports the mapping and the "no list because incomplete" wording, **except** the "no item 4a probe" clause, which conflicts with ADR-0005 item 4a / D-038(2) (QA-L01). Also needs the precedence of QA-L02. |
| S-4 | Supports (fail-closed on partial data and anomalies), with the QA-L02 precedence (rate limit first), the QA-L03 additions (duplicates, loop cap) and the QA-L04 limitation. |
| S-5 | Supports, with case-insensitive comparison and the "all dropped → fail" guard (QA-L05). |
| S-6 | Supports. Consistent with D-023 and FR-06 (a symbolic link is a file entry in git; directories and submodules are not files). The §10 symlink limitation is acceptable. |
| S-7 | Supports, once the emptiness test is defined on raw text (QA-L06). No truncation is right for NFR-08's "one entry" plus readability; wrapping is accepted in §10. |
| S-8 | Supports case-insensitive name order: deterministic and testable (GitHub names are ASCII, unique per owner case-insensitively, so no tie-break is needed). Most-recent-push-first is a reasonable alternative but depends on the time zone and changes between runs. |
| S-9 | Supports, with the singular form and "total = entries shown" (QA-L13). |
| S-10 | Supports, with a promptness bound in AC-25 (QA-L08(c)). Consistent with UC-01 S-8 and AC-35. |

## QA Opinion on Open Questions

- **OQ-1 (interrupt exit code):** agrees with `1`. NFR-05 defines "cancelled" by explicit user choices (selection cancelled, confirmation declined, delete permission declined) and classifies "could not start" as failure; D-039 already chose `1` for an interrupted first connect. Keep `4` for explicit cancel steps. Note for #11: whether an interrupt **during selection** counts as "selection cancelled" (`4`) is UC-03's decision, so OQ-1 should be worded "during the guard or the listing, before anything is shown".
- **OQ-2 (runtime count cross-check):** agrees with "no". Equality with GitHub's totals would fail on concurrent creation or deletion. QA-L03's loop cap uses the reported total only as an upper bound against runaway pagination, which does not create false failures in normal use.
- **OQ-3 (live AC-30):** agrees to a read-only live run on the machine account with approval before the run and revocation afterwards, subject to QA-L10 (count method, fixture repositories, explicit FR-07 decision).

## Coverage Summary

| Requirement | ACs | QA status |
|---|---|---|
| FR-05, NFR-09 | AC-01, AC-08, AC-30 | Covered; completeness depends on QA-L03 |
| FR-06 (D-023) | AC-02..AC-05, AC-30 | Covered; QA-L06, QA-L08(d) |
| FR-07, BR-01 | AC-06, AC-30 | Offline only (QA-L10(c)) |
| FR-08 | AC-09 | Covered |
| FR-40 | AC-12..AC-17 | Covered; QA-L01, QA-L02 |
| FR-03 / FR-32 / FR-33 (D-040) | AC-18..AC-22, AC-30 | Covered |
| NFR-01, NFR-02, BR-15 | AC-26 | Covered |
| NFR-04, NFR-12 | AC-12..AC-17, AC-28 | Covered |
| NFR-05 (ADR-0008) | across §5 | Panic case missing (QA-L08(a)); interrupt per OQ-1 |
| NFR-08 | AC-10, AC-15, AC-17 | Fixture gaps (QA-L07) |
| NFR-10 | AC-27 | Covered |
| NFR-03 | AC-29 | Windows only until CI (D-025) |

## Re-review (revision 2)

> **Date:** 2026-12-07. **Reviewed:** [uc-02-list-owned-repositories.md](../specs/uc-02-list-owned-repositories.md) revision 2 (uncommitted; AC-01..AC-38, S-1..S-15) and D-046 in [decisions.md](../decisions.md) (uncommitted). Document review only; nothing executed.

### Verdict

**Almost ready. Two small Majors must be fixed before owner approval** (QA-L14, QA-L15). Both are wording fixes in §4.5, S-13 and the related ACs. No Blocker. The Minors (QA-L16..QA-L18) can be fixed in the same edit. Once QA-L14 and QA-L15 are applied as suggested, QA does not need another full review; a diff check is enough.

### 1. Status of QA-L01..QA-L13

| ID | Status | Where |
|---|---|---|
| QA-L01 | Resolved. Item 4a rows 1, 2 and 4 are applied to listing 403s, with one read-only probe; the viewer-level "row 5" mapping is labeled [S-3] | §4.5 403 table, AC-15, §2 (D-038(2), BR-11) |
| QA-L02 | Resolved in structure (classification order, 200 rate limit, 502/504). **But see QA-L15**: row 1 as worded also matches a successful page | §4.5 rows 1–7, AC-12, AC-13, P-3 |
| QA-L03 | Resolved in structure (S-11 stable order, S-12 duplicates, S-13 bound, short pages in §3 and AC-32). **But see QA-L14**: S-13's page-count clause contradicts short pages | §3, §4.5, AC-31..AC-34, §8 |
| QA-L04 | Resolved | §10, §8, P-2 |
| QA-L05 | Resolved | §4.1 step 5, §4.4, AC-35 |
| QA-L06 | Resolved (emptiness test on raw text, trimming stated, ZWJ consequence accepted) | §4.2, §3, §6, §10, AC-03, AC-37 |
| QA-L07 | Resolved | §3, AC-10, AC-17, §4.2 |
| QA-L08 | Resolved: (a) AC-36, (b) AC-37, (c) AC-25 1 s bound, (d) AC-03 (maximum length via P-2) | §4.6, §4.7, §7 |
| QA-L09 | Resolved | §4.1 step 3, §9, AC-38 |
| QA-L10 | Resolved. Small robustness point in QA-L17 | AC-30, §10 |
| QA-L11 | Resolved (stale Issue note removed from §2 and §12) | — |
| QA-L12 | Resolved | AC-01 |
| QA-L13 | Resolved | §4.1 step 7, §4.5, §6, AC-08, AC-13 |

### 2. D-046

Applied correctly and consistently:
- OQ-1: exit `1` in §1, §4.6, §5 and AC-25, where the exit clause is now mandatory and correctly not marked [S]. Interrupt during selection is handed to UC-03 in §1 and §12.
- OQ-2: "Reported total" in §3 is defined as a safety bound only; §10 says there is no count comparison.
- OQ-3: AC-30 has the count procedure and the fixture repositories, and no longer lists FR-07. The FR-07 offline-only limitation is in §1 and §10.

`docs/decisions.md` (D-046 row) is uncommitted, like the spec.

### 3. New findings

#### Major

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-L14 | S-13 page-count clause vs short pages; §4.5 "Loop bound"; AC-33; §11 S-13 opinion | §3 and AC-32 say a page with fewer than 100 entries that still announces more is legitimate. S-13 also fails when there are **more pages than ⌈total/100⌉ + 1**. With short pages that bound is wrong: total 150 served as 40 + 40 + 40 + 30 is 4 pages > 3, so it fails as "unexpected response", **a false failure in normal (if unusual) use**. The page-count clause is also redundant. An empty page that announces more is already an anomaly (S-4), so every non-last page brings at least one entry, and duplicates fail (S-12). The **entry** bound alone (more entries than total + one page size) therefore guarantees termination. §11 still records QA's opinion as "no false failures in normal use", which holds only for the entry bound. | Drop the page-count clause and keep only "more entries received (counted **before** the S-5 drop) than the reported total plus one page size → unexpected response". Rewrite AC-33 to check the bound by entries: with full 100-entry fake pages it still stops after 3 requests (300 > 250). Add a case: total 150 served as 40 + 40 + 40 + 30 → succeeds. Update the §11 S-13 text. |
| QA-L15 | §4.5 row 1 "`x-ratelimit-remaining: 0` … including in an HTTP 200 response"; row 2 "`retry-after` … in an HTTP 200"; "(any HTTP status)" | GitHub reports `x-ratelimit-remaining` on **every** response, including the successful request that spends the last point. As worded, a successful page (HTTP 200, data, no errors) carrying `x-ratelimit-remaining: 0` matches row 1 and fails the listing as "rate limit reached": **a false failure**. GitHub's documented 200-rate-limit case is "status 200 **and** an error message". The same applies to `retry-after` on an otherwise successful 200, and "any HTTP status" also places a header check ahead of 401. A 429 with neither signal falls to row 5 ("unexpected"), which is odd. | Reword: row 1 is "`x-ratelimit-remaining: 0` on a **403 or 429**, or a GraphQL error entry typed as a rate limit (any status, including 200)". Row 2 is "a 429, or a 403 or 200 carrying a GraphQL/secondary-limit error message (with `retry-after` when provided)". A 2xx response with no error entry is never a rate limit, whatever its headers. Add to AC-13 a negative case: page 1 is HTTP 200 with data, no errors and `x-ratelimit-remaining: 0`, and page 2 is normal → the listing succeeds (exit `0`). Add a positive case: a bare 429 → "rate limit reached". |

#### Minor

| ID | Item | Problem | Suggested resolution |
|---|---|---|---|
| QA-L16 | Reported total missing or invalid | S-13 depends on the total from the first page, but nothing says what happens if it is absent, negative or not a number. | State that a missing or invalid total is a malformed body (row 5, "unexpected response"), and add it to AC-12's malformed cases. |
| QA-L17 | AC-30 expected count | The procedure relies on the count shown on the machine account's Repositories tab including private repositories, which QA has not verified. A number alone also cannot show *which* repository is missing or extra. | Have the owner, signed in as the machine account, also note the repository **names** (the account is small) and compare the name set with RepOps' output. If the tab count turns out to exclude private repositories, use the name list as the oracle. |
| QA-L18 | Labels and §11 opinions | (a) AC-08's case "3 returned, 1 owned by `M`" also depends on **S-5**, but is marked only [S-9]. (b) §5's `1` row lists "all entries dropped by S-5" without the [S-5] label. (c) The §11 opinions for S-11..S-15 say "New in revision 2 …", which is not an opinion. | (a) Mark that clause "[S-5]". (b) Add "[S-5]". (c) QA opinions: **S-11** supports, conditional on P-2 finding an immutable-key order; if none exists the §8 fallback (new OQ) applies, so the owner should approve it as "conditional on P-2". **S-12** supports (fail-closed). **S-13** supports, **only in the entry-bound form of QA-L14**. **S-14** supports (matches the existing sanitizer, which already escapes Zl/Zp). **S-15** supports. |

### 4. [S] ties and approval status

The rest is correct:
- Every [S]-dependent behavior is labeled.
- Whole-AC markers are right: AC-05, AC-07, AC-08, AC-17, AC-23, AC-31, AC-33, AC-34, AC-35 and AC-38.
- Inline markers are right: AC-03, AC-06, AC-10 and AC-12..AC-15 (message clauses); AC-25 (S-10 clauses, while the exit `1` comes from D-046).
- Nothing [S]-dependent is presented as approved. §11 says "None approved yet", and §12 asks for S-1..S-15.

The exceptions are QA-L18 (a) and (b). One note: AC-15's mandatory part rests on [AD D-038(2)/item 4a], and only the "cause could not be determined" mapping is [S-3]. That split is correct.

### 5. Updated QA opinions (for §11)

| ID | QA opinion |
|---|---|
| S-1..S-10 | Unchanged from the first review. The adjustments QA asked for are applied |
| S-11 | Supports, conditional on P-2 (immutable-key order exists) |
| S-12 | Supports (fail-closed) |
| S-13 | Supports only with the page-count clause removed (QA-L14) |
| S-14 | Supports |
| S-15 | Supports |

## Assumptions A-1..A-7 (D-048)

> **Date:** 2026-12-07. **Reviewed:** [UC-02 plan](../architecture/plans/uc-02-implementation-plan.md) §10 (untracked, branch `feat/10-list-repositories`), D-048 in [decisions.md](../decisions.md), and the spec amendment marked "amended by D-048" (`git diff docs/specs`, uncommitted). Document review only; nothing executed.

### Verdict

**QA confirms A-1..A-7. Nothing blocks slice 1.** The optional A-2 refinement is acceptable **only in a narrowed form** and needs its own spec amendment before it is implemented (see below). Two Minors (QA-L19, QA-L20) can be applied during slice 1.

### Opinion per assumption

| ID | QA | Testability / safety notes |
|---|---|---|
| A-1 Root tree unreadable → whole listing fails | **Confirmed** | Fail-closed is right: "absent" could be false, and FR-06 values must match GitHub's data. The offline test must distinguish an **unreadable** root (target not a commit, `entries` null) from an **empty** root (`entries: []`, a commit with an empty tree), which is a readable root with README **absent** (QA-L19). Residual risk: a repository GitHub keeps unreadable (e.g. disabled) blocks every listing; §10 records it. |
| A-2 GraphQL error `type: RATE_LIMITED` = primary rate limit | **Confirmed** | `RATE_LIMITED` is undocumented, so a miss is possible. A miss only changes the reason to "unexpected response": still no list, exit `1`, no retry. AC-13's 200 case must use that `type`. |
| A-3 403 with only `retry-after` = secondary limit | **Confirmed** | Consistent with ADR-0005 item 4 and the UC-01 helper. Worst case: a non-rate-limit 403 carrying `retry-after` skips the item 4a probe and says "rate limit reached"; exit `1` either way. Covered by AC-13. |
| A-4 Other statuses (400, 404, 422, other 4xx) → "unexpected response" | **Confirmed** | Fail-closed, one reason. Covered by AC-12. A 407 from a proxy (`HTTPS_PROXY`, D-043) also lands here; no change needed. |
| A-5 Probe redirect, or 200 without `X-OAuth-Scopes` → "cause could not be determined" | **Confirmed** | Correctly never "insufficient permission" from a missing header: a missing header is not the same as no scopes. Covered by AC-15. |
| A-6 Sort tie-break: raw name, then ID | **Confirmed** | Cannot happen on GitHub (names are unique per owner, case-insensitively). It keeps the output deterministic. Unit-testable, no AC needed. |
| A-7 More nodes than `first`, or cursor > 1,024 bytes → malformed | **Confirmed** | Safe bound on untrusted input. Covered by AC-12 (101 entries, 1,025-byte cursor). QA-L20 suggests M-1 also records real cursor lengths, to confirm the margin. |

### A-2 refinement ("200 + any GraphQL error + `x-ratelimit-remaining: 0`" = primary rate limit, even without `type`)

- **No direct conflict with QA-L15.** QA-L15 says a 2xx **without** an error entry is never a rate limit; the refinement requires an error entry.
- **The risk is a wrong reason, not a wrong outcome.** A request that spends the **last** point succeeds and returns `x-ratelimit-remaining: 0`. If that response also carries an unrelated partial-data error (e.g. a resource limit on one repository's root tree), the broad rule would say "rate limit reached" instead of "unexpected response". The user would wait for the reset and hit the same failure again. Exit `1` and no list in both cases.
- **QA accepts the refinement only in a narrowed form.** HTTP 200, `x-ratelimit-remaining: 0`, error entries **without** a `path`, and no data (`data` absent or null) → primary rate limit. A request rejected for rate limit returns no data, while an unrelated partial error carries a `path` and data.
- **The narrowed form is a user-visible mapping.** §4.5 row 1 must be amended. AC-13 gets a positive case (200, top-level error without `type`, no data, remaining 0 → "rate limit reached") and a negative case (200, data plus an error with `path`, remaining 0 → "unexpected response from GitHub"). If the PO does not amend the spec, implement A-2 as originally written, without the refinement.

### Spec amendment consistency

- **AC-03 (350 / 2,000 characters):** consistent with D-048 (D-9). The rationale holds: nothing is truncated, so the result does not depend on GitHub's real maximum.
- **AC-12 / AC-13 / AC-15:** each amended case maps to the right §4.5 row (A-4 and A-7 to row 5, A-1 to row 5, A-3 to row 2, A-5 to the probe's last row). Precedence is unchanged, and the QA-L15 negative case in AC-13 is intact.
- **AC-34:** mandatory now that S-11's condition is met. The [S-11] marker is correct, because S-11 is approved by D-047.
- **§10:**
  - The tie-break/cursor limitation (D-3) is stated honestly, including the case that cannot be detected (a deletion with offset-like cursors).
  - The A-1 limitation is consistent with the large-root one.
- **S-11 "condition met":** acceptable. `CREATED_AT` is a documented `RepositoryOrderField`; the tie-break and cursor semantics are recorded as limitations. QA-L20 suggests a cheap read-only check during M-1.
- **Housekeeping:**
  - P-3 is still listed as open although A-2 and A-3 now answer most of it; the PO may mark it partly answered.
  - The status line records A-1/A-3/A-4/A-5/A-7 as approved behavior. This QA confirmation completes the D-048 "confirmed by PO/QA" condition.

### Minor

| ID | Item | Suggested resolution |
|---|---|---|
| QA-L19 | A-1: unreadable vs empty root | AC-12's A-1 case should cover both "target not a commit" and "`entries` null", and AC-04 should add "default branch whose root tree has `entries: []`" → README absent, listing succeeds. |
| QA-L20 | Evidence for D-048 bounds and order | (a) AC-12 should include a response body over the listing cap (tested with an injected smaller cap) → "unexpected response from GitHub", no list. (b) During the authorized M-1 run, DEV records the observed cursor lengths (margin for the 1,024-byte bound) and checks on public repositories that `CREATED_AT ASC` pages are monotonic in `createdAt` across a page boundary. Read-only, within the D-048 authorization. |
