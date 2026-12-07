# UC-01: Connect GitHub Account

- **Status: Approved (D-040), 2026-12-06** — all suggestions S-1..S-19 approved (revision 3: QA findings [QA-S01..QA-S22](../qa/spec-review-uc-01.md) addressed; OQ-1..OQ-3 decided in D-039)
- **Amended by D-043, 2026-12-06** (still Approved): rate limit and non-rate-limit 403 at connect and in the guard ([QA-V18](../qa/validation-uc-01-slice-3.md), replaces plan assumption A-4); plan assumptions A-1..A-3 recorded as approved behavior with QA's scope notes; proxy note (QA-V17). Every amended passage is marked "amended by D-043"; new ACs AC-51..AC-57
- **Amended by D-044, 2026-12-06** (still Approved): rate limit and non-rate-limit 403 during the delete-permission upgrade (§4.6); new ACs AC-58, AC-59. Message-intent wording pass for [QA-V20](../qa/validation-uc-01-slice-4.md) and [QA-V09](../qa/validation-uc-01-slice-2.md) (§6, no behavior change)
- **Amended by D-045, 2026-12-06** (still Approved): [QA-V28](../qa/validation-uc-01-slice-5.md) DEV points (a) refresh rotated at connect but the write failed, (b) validation failed after a successful refresh and write at connect, (c) upgrade requires both `repo` and `delete_repo` and a rejected new token stops it; new ACs AC-60..AC-63
- **Amended by D-052, 2026-12-07** (still Approved): "interrupt" in §4.3 and §4.4 also covers SIGTERM and a Windows console close/logoff/shutdown (best effort), exit `1` ([UC-03 plan](../architecture/plans/uc-03-implementation-plan.md) D-5; behavior change to delivered #9). Every amended passage is marked "amended by D-052"
- **Issue:** [#9](https://github.com/LorenaMuralha23/repops/issues/9)
- **Date:** 2026-12-06
- Structure, labels and AC levels: [docs/specs/README.md](README.md)

## 1. Purpose and Scope

The user connects RepOps to their own GitHub account, learns which permissions RepOps needs and why, and can log out. The credential is stored only in the OS keychain and is never shown.

**In scope**

| Item | Source | Call and reason |
|---|---|---|
| Connect: device flow with `repo`, validation, show login, store in keychain | FR-01, FR-02, FR-04 (connect text) | [AR] |
| Guard before any repository operation: usable connection required | FR-03 | [AR] Listed in Issue #9 |
| Credential lifecycle in the guard: expiry refresh, validation with GitHub, rejected credential | ADR-0003 item 6 (D-028), D-039 | [AD] mechanism; user-visible handling [S-2], [S-9]. Shared by UC-02..UC-06, so specified once here |
| Logout | FR-32 | **In.** Issue #9 lists FR-32 and its objective says "and log out"; no other UC Issue claims it |
| Permission check before a preview, and the delete-permission upgrade | FR-33, FR-04 (delete text) | **In, as a reusable capability.** Issue #9 lists FR-33, and Issue #14 states "FR-33 comes from UC-01". This spec defines what the check and the upgrade do; UC-04/UC-05 decide where their flows call them |

**Out of scope**

| Item | Goes to |
|---|---|
| Where the delete-permission request happens in the delete flow | UC-05 spec (#14) |
| Pre-execution refresh after confirmation, "credential could not be saved" for a confirmed batch (BR-18, FR-36, D-034(4)) | UC-06 spec (#12) |
| Credential rejected or permission removed **mid-batch** (BR-18, FR-36) | UC-06 spec (#12) |
| Listing and the actual visibility/delete operations | UC-02, UC-04, UC-05 |
| Multiple connected accounts at once, organizations (BR-01, H-5) | Not planned |
| AI provider credentials (UC-07) | Increment 2 |
| Command names, options, command structure | DEV proposal (P-1) |

**Verification levels (QA-S01).** UC-01 is delivered before UC-02/UC-04/UC-05, so no listing, visibility change or deletion exists yet. UC-01 verifies the guard, the permission check and the upgrade **at capability level**: a fake caller stands in for list/visibility/delete. The end-to-end parts of the FR verification columns are completed later:

| Requirement | Verified in UC-01 (capability) | Re-verified end-to-end in |
|---|---|---|
| FR-03 | AC-12, AC-36, AC-14, AC-41, AC-45; AC-52, AC-54 (amended by D-043) | #10 (UC-02: listing with no or rejected connection), and #13/#14 for the bulk operations |
| FR-32 | AC-25, AC-38 | #10 (UC-02: a listing after logout fails per FR-03) |
| FR-33 | AC-17..AC-24, AC-46, AC-49; AC-58, AC-59 (amended by D-044); AC-62, AC-63 (amended by D-045) | #10 (UC-02: listing succeeds without delete permission), #13 (UC-04: visibility change succeeds without delete permission), #14 (UC-05: starting a deletion triggers the request; declining leaves every repository and folder unchanged; live AC-32b) |

Adding these re-verification criteria to #10, #13 and #14, and adjusting Issue #9's criterion "FR-03, FR-32, FR-33 meet their Verification column" to "at capability level", are **approved (D-040)** and applied to the Issues.

## 2. Traceability

| Kind | IDs |
|---|---|
| Use case | UC-01 ([mvp.md](../product/mvp.md)), D-017 |
| Requirements | FR-01, FR-02, FR-03, FR-04, FR-32, FR-33 ([requirements.md](../product/requirements.md)) |
| NFRs | NFR-01, NFR-02, NFR-03, NFR-04, NFR-05, NFR-08, NFR-12 |
| Business rules | BR-15; BR-18 (boundary only; its reasons "rate limit reached" and "access restricted by GitHub" reused at connect and in the guard, amended by D-043) ([business-rules.md](../product/business-rules.md)) |
| Decisions | D-019, D-020, D-022, D-023, D-025, D-026, D-028, D-033, D-034(4) (boundary), D-037, **D-039** (OQ-1..OQ-3 of this spec), **D-043** (amendment: QA-V18, A-1..A-3, QA-V17), **D-044** (amendment: rate limit and 403 in the §4.6 upgrade), **D-045** (amendment: QA-V28 points a/b/c) |
| Architecture (constraints) | [ADR-0003](../architecture/adr/0003-github-authentication.md), [ADR-0004](../architecture/adr/0004-credential-storage.md), [ADR-0005](../architecture/adr/0005-github-api-access.md) (item 4a, amended by D-043), [ADR-0008](../architecture/adr/0008-exit-status-codes.md); [UC-01 plan](../architecture/plans/uc-01-implementation-plan.md) assumptions A-1..A-4 |
| QA | [Slice-3 validation](../qa/validation-uc-01-slice-3.md): QA-V17, QA-V18, opinion on A-1..A-4 (amended by D-043) |

## 3. Definitions

- **Stored credential**: the keychain entry holding the access token, plus the refresh token and expiry **when present** (ADR-0004 item 1). [AD] An entry without refresh token and expiry is valid and is never refreshed.
- **Unreadable entry** [S-4]: an entry that cannot be parsed or has no access token. Nothing else makes an entry unreadable (QA-S17).
- **RepOps entry**: any keychain entry under the RepOps service, for any login.
- **Validation**: read the entry, refresh if near expiry, then `GET /user` accepted by GitHub (§4.4 steps 1–3). It returns the current login and granted permissions. Used when connecting with an existing entry [AD D-039] and, before any repository operation, by the guard [S-2].
- **Usable connection**: a stored credential that GitHub accepts when validated [AD D-039]; the mere presence of an entry is not enough. Its granted permissions must also include `repo` [S-3] (at connect, [S-5]).
- **Secrets**: access token, refresh token and device code. The **user code** and verification URL are not secrets; they must be shown.

## 4. Behavior

### 4.1 First connect (no usable connection)

1. [S-1] RepOps checks that the OS keychain is available **before** starting authorization, so the user does not authorize on GitHub for nothing. The check must leave no entry behind; it depends on P-3. If unavailable or refused: §4.3.
2. [AR FR-04], [AD D-039] RepOps **displays** the permission information, with no confirmation prompt: it asks for `repo`, which grants **full access to all the user's public and private repositories**; `repo` is needed to list repositories and change visibility; deletion needs a separate permission, requested only on the first deletion (FR-33). This text appears **before** the code.
3. [AD ADR-0003] RepOps starts the device flow with scope `repo` only, then shows the verification URL, the user code and the warning "Only enter codes that you started yourself in RepOps." It waits, respecting GitHub's `interval` and `slow_down`; `authorization_pending` keeps the wait going.
4. [AR FR-02] After authorization, RepOps validates the credential with `GET /user` and reads the login and granted permissions.
5. [AD ADR-0004] RepOps stores the credential in the keychain. The write is all-or-nothing: no partial entry [S-8].
6. [AR FR-01] RepOps shows "connected as `<login>`". Exit `0`.

Nothing is recorded until step 5 succeeds. Any failure in steps 1–5 leaves no new entry and exits `1`.

[AD D-043, plan A-3] **Interrupt after the write started** (amended by D-043): once the step-5 write has started, an interrupt does not stop it; the write completes and the run reports success (step 6, exit `0`). This also applies when §4.2 replaces an entry. An interrupt **before** the write starts follows §4.3 (AC-34). AC-57.

### 4.2 Connect when an entry already exists

RepOps runs validation (§4.4 steps 1–3) on the stored credential first [AD D-039].

| Situation | Behavior | Exit | Label |
|---|---|---|---|
| Usable connection for `L` | "already connected as `L`"; logging out is the way to connect a different account. No authorization starts; entry unchanged | `0` | [AD D-039] |
| GitHub rejects the stored credential (refresh rejected, or `GET /user` 401), or it lacks `repo` | Says so and runs §4.1 from step 2. On success the old entry is replaced | `0` / per §4.3 | [S-3] |
| The new authorization is for a **different account** `M` | Accepted, because the old credential was already rejected; output "now connected as `M` (was `L`)". Exactly one RepOps entry remains, for `M` | `0` | [S-3] |
| Login renamed on GitHub (entry stored for `L`, `GET /user` returns `L2`) | Treated as usable; "already connected as `L2`". Exactly one RepOps entry remains, for `L2` | `0` | [S-15] |
| Login renamed and the re-key write fails (amended by D-043) | Still "already connected as `L2`"; the entry keeps its credential, and only the stored login field stays stale. Applies only when that write carries no new token pair; if it also stores a refreshed pair, the §4.4 row "refresh rotated the pair but the write fails" takes precedence (exit `1`) | `0` | [AD D-043, plan A-1, QA scope note] |
| Validation hits a rate limit (refresh, or `GET /user`) (amended by D-043) | A rate limit on the refresh follows §4.4 (continue with the current token). A rate limit on `GET /user`: "rate limit reached", with the reset time when GitHub provides it; no authorization starts; entry unchanged | `1` | [AD D-043], BR-18, NFR-05 |
| `GET /user` returns 403 that is not a rate limit (amended by D-043) | "access restricted by GitHub", with GitHub's sanitized message; no authorization starts; entry unchanged | `1` | [AD D-043], BR-18, D-037, ADR-0005 item 4a |
| Entry unreadable (unparseable or no access token) | "the stored credential is unreadable; connecting again"; runs §4.1; the entry is replaced | `0` / per §4.3 | [S-4] |
| Entry with access token only (no refresh token or expiry) | Valid; validated without refresh, then as the rows above | as above | [AD ADR-0004 item 1] |
| Validation refreshed the pair (GitHub rotated it) but the write of the new pair fails (amended by D-045) | "credential could not be saved"; says the **previously stored credential is no longer valid** (the old pair is invalidated by the rotation, D-028) and that the user must **authenticate again** (connect again). No new authorization starts in this run; the new pair is discarded, never shown | `1` | [AD D-045, QA-V28 (a)]; consistent with the §4.4 row and D-034(4) |
| Validation refreshed and saved the new pair, then `GET /user` fails (amended by D-045) | The message states explicitly that **renewal and storage succeeded** and that **the later validation failed**, and says which: **rejected by GitHub** (401), after which the "GitHub rejects the stored credential" row above continues (new device flow); or **validity could not be confirmed** (network, 5xx, unexpected response), after which no authorization starts and the run exits `1`; the entry holds the renewed pair and is otherwise unchanged (never reported as "not changed") | per row / `1` | [AD D-045, QA-V28 (b)] |
| Validation cannot complete (network failure) | Network error; no authorization starts; entry unchanged | `1` | [S-7] |

### 4.3 Connect failures

| Situation | Behavior | Exit | Label |
|---|---|---|---|
| User denies on GitHub | "authorization was denied"; nothing stored | `1` | [AR FR-02], [AD ADR-0003 item 5] |
| Code abandoned or expired | Same as denial; message says the code expired and how to retry | `1` | [AR FR-02], [AD D-028] |
| User interrupts while waiting | Nothing stored; no further GitHub request; RepOps ends within one polling interval | `1` | [AD D-039]; timing [S-8] |
| User interrupts after the token is received and before the write | Token discarded from memory, never shown; nothing stored. The token stays valid on GitHub until it expires (§10) | `1` | [AD D-039]; [S-8] |
| Credential rejected at validation | "credential was rejected"; nothing stored | `1` | [AR FR-02] |
| Granted permissions lack `repo` | "insufficient permission"; nothing stored | `1` | [S-5] |
| No OS keychain available | Names the missing component (Windows Credential Manager, macOS Keychain, Linux Secret Service such as GNOME Keyring or KWallet) and says RepOps never stores credentials in files | `1` | [AD D-022, ADR-0004 item 3]; check-first [S-1] |
| Keychain present but locked, access refused, or unlock prompt cancelled | "the system keychain refused access (locked or denied)"; nothing stored | `1` | [S-6] |
| Keychain write fails after authorization | "credential could not be saved"; credential discarded from memory, never shown; nothing stored | `1` | [AD ADR-0004 item 3]; message [S-6] |
| Network failure: device-code request, a poll, or validation | "network error" naming the failed step. For a failed poll or validation the message adds: "if you already authorized RepOps on GitHub, connect again; no credential was saved". A failed poll **ends the flow**; it is not re-sent | `1` | [AR NFR-04]; [S-7] |
| GitHub server error or unexpected response (5xx, `device_flow_disabled`, `incorrect_device_code`, unknown error code, malformed body, verification URL not under `https://github.com/`, a redirect) | States what failed; GitHub's text sanitized and without credentials | `1` | [AR NFR-02, NFR-04, NFR-08]; URL and redirect rules [S-16], [S-17] |
| Rate limit (primary or secondary) on the device-code request, a poll, or `GET /user` (amended by D-043) | "rate limit reached" naming the step, with the reset time when GitHub provides it (for a secondary limit, the retry-after wait when provided); nothing stored. The flow ends: no waiting for the reset (D-020) and no re-send (D-033). For a poll or the validation, the message adds the S-7 hint "if you already authorized RepOps on GitHub, connect again; no credential was saved" | `1` | [AD D-043], BR-18, NFR-05 (RepOps could not complete the connect: class failure) |
| `GET /user` returns 403 that is not a rate limit (e.g. SSO enforcement, "Resource not accessible") (amended by D-043) | "access restricted by GitHub", with GitHub's sanitized message; nothing stored; token discarded, never shown | `1` | [AD D-043], BR-18, D-037, ADR-0005 item 4a; NFR-05 |

[AD D-052] Note (amended by D-052, plan D-5): in this section and §4.4, "interrupt" means Ctrl+C or Ctrl+Break **and also** SIGTERM and a Windows console close, logoff or shutdown event (best effort: Windows may end the process after its timeout); each is handled like Ctrl+C, with the row's interrupt message and exit `1`.

[AD D-033] RepOps does not automatically re-send failed requests. Polling at GitHub's interval is part of the flow, not a retry (ADR-0003 item 5).

### 4.4 Guard before any repository operation

Called by listing, visibility change and deletion (UC-02, UC-04, UC-05) before any repository request.

**Sequence** [S-2]: (1) read the entry; (2) refresh if the access token is near expiry (threshold initially 1 h, ADR-0003 item 6); (3) `GET /user` to validate, confirm the login and read the granted permissions; (4) only then any repository request. One extra API request per run.

| Situation | Behavior | Exit | Label |
|---|---|---|---|
| No entry | Fails before any repository request; message explains how to connect | `1` | [AR FR-03] |
| Entry unreadable (unparseable or no access token) | Fails before any repository request: "the stored credential is unreadable; connect again" | `1` | [AR FR-03]; message [S-4] |
| Entry without refresh token or expiry | No refresh; step 3 validates; a 401 follows the `GET /user` 401 row | — | [AD ADR-0004 item 1] |
| `GET /user` returns a login `L2` different from the entry key `L` (renamed login) | Continue as `L2`; the entry is re-keyed so exactly one RepOps entry remains | — | [S-15] |
| Renamed login and the re-key write fails (amended by D-043) | The guard continues as `L2`; the credential is valid and unchanged, and only the stored login field stays stale. Applies **only** when that write carries no new token pair; if it also stores a refreshed pair, the row "refresh rotated the pair but the write fails" takes precedence | — | [AD D-043, plan A-1, QA scope note] |
| Keychain unavailable, locked or access refused when reading | Fails before any repository request; message per §4.3 | `1` | [S-6] |
| Token near expiry | Refresh; write the new pair **before** using it; continue. No output | — | [AD ADR-0003 item 6]; silent [S-9] |
| Refresh rejected (refresh token expired or app revoked) | "credential was rejected", how to connect again; no repository request | `1` | [AR FR-02, FR-03] |
| Refresh rotated the pair but the write fails | No repository request; "credential could not be saved"; asks to connect again; new pair discarded, never shown | `1` | [AD ADR-0003 item 6] |
| Interrupt between the refresh response and the write | The write completes first (the old access token is already invalid); then RepOps stops with no repository request. **Exit code handed to UC-02/UC-03** (NFR-05 classifies interruptions only during execution; D-039's `1` for an interrupted first connect is the precedent) | see §12 | [S-8] |
| Refresh request fails (network) while the access token is still valid | Continue with the current token | — | [AD ADR-0003 item 6] |
| Refresh gets a 5xx, a malformed body, a redirect (3xx) or a rate limit (amended by D-043) | Treated like a network failure: continue with the current token; step 3 (`GET /user`) decides. If GitHub did rotate the pair, `GET /user` returns 401 and the 401 row applies ("credential was rejected"). Never applies to a **rejected** refresh (row above) | — | [AD D-043, plan A-2, QA scope note (rate limit)] |
| `GET /user` returns 401 (token not near expiry: revoked app, token rotated by another process) | "credential was rejected", how to connect again; no repository request | `1` | [AR FR-03]; [S-2] |
| `GET /user` fails (network, 5xx) | Network or GitHub error; no repository request | `1` | [AR NFR-04]; [S-2] |
| `GET /user` hits a rate limit (primary or secondary) (amended by D-043) | "rate limit reached", with the reset time when GitHub provides it (for a secondary limit, the retry-after wait when provided); no repository request; no waiting (D-020), no re-send (D-033) | `1` | [AD D-043], BR-18, NFR-05 (could not start) |
| `GET /user` returns 403 that is not a rate limit (amended by D-043) | "access restricted by GitHub", with GitHub's sanitized message; no repository request. `GET /user` is not repository-specific, so the refusal is global (ADR-0005 item 4a), with the same meaning UC-02+ inherit | `1` | [AD D-043], BR-18, D-037; NFR-05 (could not start) |

[AD D-043, plan A-3] An interrupt that arrives after the refresh write has started: the write completes; then the "interrupt between the refresh response and the write" row applies (no repository request; exit code handed to UC-02/UC-03). Amended by D-043.

[AD D-052] Note (amended by D-052, plan D-5): "interrupt" here includes SIGTERM and a Windows console close, logoff or shutdown event (best effort), as in §4.3; exit `1` (D-046).

### 4.5 Permission check before a preview (FR-33)

[AD ADR-0003 item 4] Before each preview, RepOps reads the granted permissions from `GET /user`. With S-2, this is the guard's validation; without S-2, the check makes its own `GET /user`.

- Visibility change: `repo` present → continue; no delete permission requested [AR FR-33]. `repo` missing → stop before the preview with "insufficient permission" and how to connect again; no change request; exit `1`.
- Deletion [S-18]: needs **both** `repo` and `delete_repo`. `repo` missing → "insufficient permission", exit `1`, as for visibility. Only `repo` present → §4.6. Both present → continue, no request. [AR FR-33], [AD ADR-0003 item 3]

### 4.6 Delete-permission upgrade (FR-33, FR-04)

1. [AR FR-04] RepOps explains why deletion needs `delete_repo`, and that once granted it **stays granted until the user revokes it on GitHub**. Displayed before the code.
2. [AD ADR-0003 item 3] Device flow with `repo delete_repo`; same display and warning as §4.1 step 3.
3. RepOps checks that the authorizing login equals the connected login [S-10], and that the new token has **both** `repo` and `delete_repo` [S-19]; amended by D-045: `repo` is required too (consistent with S-18), so a working `repo` credential is never replaced by one without it.
4. [AR FR-04] The new credential **replaces** the stored one (all-or-nothing write). RepOps says the previous token is not revoked by RepOps: already-issued tokens stay valid until they expire or until the "RepOps" app is revoked at https://github.com/settings/applications.
5. The capability reports "granted" to the caller; the deletion continues to its preview (UC-05).

[AD D-043, plan A-3] An interrupt that arrives after the step-4 write has started: the write completes and the capability reports "granted" (amended by D-043). What the delete flow then does with the interrupt is UC-05's (#14). AC-57.

| Situation | Behavior | Exit | Label |
|---|---|---|---|
| Denied, abandoned or expired code; interrupted while waiting or before the write | Caller gets "cancelled"; no copy, no change; stored credential unchanged; a received token is discarded, never shown | `4` | [AR FR-33, NFR-05], [AD ADR-0003 item 5, D-039]; before-write case [S-8] |
| Approved for `L` but `delete_repo` still not granted | Deletion not started; "insufficient permission"; nothing stored; received token discarded, never shown | `1` | [S-19] |
| Approved for `L` but the new token lacks `repo` (amended by D-045) | Deletion not started; "insufficient permission"; nothing stored; previous entry kept; received token discarded, never shown | `1` | [AD D-045, QA-V28 (c)] |
| Validation `GET /user` rejects the new token (401) (amended by D-045) | Deletion not started; "GitHub rejected the new credential"; nothing stored; previous entry kept; received token discarded, never shown. A failure, not a user cancellation | `1` | [AD D-045, QA-V28 (c)]; NFR-05 |

[AD D-045] Even after a successful upgrade, the human confirmation before any deletion is kept; it belongs to UC-05 (#14). Amended by D-045.
| Authorized by a different account `M` | Deletion not started; nothing stored. Message: the authorizing account does not match the connected one, **and** account `M` has authorized RepOps with delete permission; revoke it at https://github.com/settings/applications while signed in as `M` | `1` | [S-10] |
| Keychain write fails | Deletion not started; "credential could not be saved"; previous entry left as is; new credential discarded, never shown | `1` | [S-11] |
| Network failure | Deletion not started; stored credential unchanged | `1` | [AR NFR-04] |
| Rate limit (primary or secondary) on the upgrade's device-code request, a poll, or the validation `GET /user` (amended by D-044) | Deletion not started; "rate limit reached", with the reset time when GitHub provides it; nothing saved; previous entry kept; a received token is discarded, never shown. No waiting (D-020), no re-send (D-033) | `1` | [AD D-044], BR-18, NFR-05 (not a user cancellation) |
| Validation `GET /user` returns 403 that is not a rate limit (amended by D-044) | Deletion not started; "access restricted by GitHub", with GitHub's sanitized message; nothing saved; previous entry kept; received token discarded, never shown | `1` | [AD D-044], BR-18, D-037, ADR-0005 item 4a; NFR-05 |

### 4.7 Logout (FR-32)

| Situation | Behavior | Exit | Label |
|---|---|---|---|
| Connected | Deletes **every RepOps entry, for any login** (covers renamed logins and earlier accounts). Output: RepOps cannot revoke tokens on GitHub; already-issued tokens stay valid until they expire or until the "RepOps" app is revoked at https://github.com/settings/applications | `0` | [AR FR-32], [AD D-023, D-028]; mechanism P-2 |
| Not connected | "not connected: no stored GitHub credential was found", plus the same notice (wording pass QA-V09) | `0` | [S-12] |
| Keychain unavailable, locked, or delete fails | Says the credential **may still be stored**, and names the OS tool and entry to remove it manually | `1` | [S-14] |

[S-13] Logout makes no network request (RepOps cannot revoke on GitHub), so it works offline.

## 5. Exit Status

Per NFR-05 / ADR-0008:

| Code | Cases in this UC |
|---|---|
| `0` success | Connected; already connected; reconnected (§4.2) [S-3]; logged out; not connected at logout [S-12] |
| `1` failure | Every connect failure, including interruption at first connect [AD D-039] and, amended by D-043, "rate limit reached" and "access restricted by GitHub" at connect; guard failures (including those two, amended by D-043); permission check failure; upgrade failures other than "cancelled" (including, amended by D-044, "rate limit reached" and "access restricted by GitHub", and, amended by D-045, a missing `repo` or a rejected new token); connect when the renewed pair could not be saved or its later validation could not be confirmed (amended by D-045); logout failure. Interruption during the guard: handed to UC-02/UC-03 (§12) |
| `4` cancelled | Delete upgrade denied, abandoned, expired or interrupted [AD D-039] |
| `2` usage error | Invalid invocation (CLI-level, P-1) |
| `3` partial failure | Not applicable |

## 6. Messages

**Shown**: permission information (FR-04) before the code; verification URL; user code; the "only enter codes you started" warning; the GitHub login; the token-validity notice with the link (FR-04, FR-32); sanitized GitHub messages.

**Never shown, logged or written to a file RepOps creates** [AR NFR-01, NFR-02, BR-15]: access token, refresh token, device code, authorization headers, the keychain value. In addition [S-16]: secrets never appear in child-process argv or environment (e.g. macOS `security`, a browser opener if P-4 is adopted), in panic/crash output, or in error text that embeds a URL; secrets travel only in request bodies or headers, never in query strings; authentication requests (device code, token, refresh) **do not follow redirects**.

[S-17] Every GitHub-provided string shown at connect (verification URL, user code, login, `error_description`) is sanitized per NFR-08. The verification URL is shown only if it starts with `https://github.com/`; otherwise the flow fails as "unexpected response".

All messages in English [AR NFR-12]; each states what failed and, when known, what to do; never only a stack trace [AR NFR-04].

**Message intents** (not final copy): connect permission text (§4.1 step 2); delete permission text (§4.6 step 1); "already connected as `L`" + how to switch; "now connected as `M` (was `L`)"; denied; code expired; credential rejected + how to connect; insufficient permission + how to connect; no keychain (component named); keychain refused access; credential could not be saved; unreadable stored credential; network error (step named, "if you already authorized…" for poll/validation; wording pass QA-V20: that hint is the only statement that nothing was saved, not repeated in the same message); unexpected GitHub response; account mismatch + revoke notice for `M`; token-validity notice + link; logout "may still be stored" + manual removal; not connected (wording pass QA-V09: at logout, "no stored GitHub credential was found" rather than "nothing to remove", because the sweep may still have removed stale entries; this supersedes the §4.7 phrase, behavior unchanged); interrupted while validating a stored entry (wording pass QA-V20: says the stored credential was not changed, as the other stored-validation failures do, not "nothing was saved"); amended by D-043: "rate limit reached" (step named at connect, reset time when provided, S-7 hint for poll/validation, stated once) and "access restricted by GitHub" (sanitized GitHub message), both reusing the BR-18 reason wording; amended by D-045: at connect, renewed credential could not be saved + "the previously stored credential is no longer valid" + authenticate again (connect again); at connect, "renewal and storage succeeded, but the later validation failed" + either "GitHub rejected the credential" (401) or "its validity could not be confirmed" (network, server or unexpected error), with the entry described as renewed and otherwise unchanged; upgrade, "GitHub rejected the new credential" + deletion not started.

## 7. Acceptance Criteria

Offline ACs use fakes for the GitHub gateway and the credential store (the fake store enumerates entries by service), a fake clock, and sentinel values for every secret. "Fake caller" stands in for list/visibility/delete (§1). ACs on an [S-n] apply only if the owner approves that Suggestion (README). Where only part of an AC depends on a Suggestion, that part is marked inline; the rest is mandatory. IDs AC-01..AC-31 keep their revision-1 numbers; AC-33..AC-46 were added in revision 2, AC-47..AC-50 in revision 3, AC-51..AC-57 by the D-043 amendment (listed under "Amended by D-043" below), AC-58..AC-59 by the D-044 amendment (end of the upgrade group), AC-60..AC-63 by the D-045 amendment (AC-60/AC-61 in the existing-entry group, AC-62/AC-63 at the end of the upgrade group).

**Connect**

- **AC-01** (FR-01, FR-04, FR-33, D-039, NFR-05; offline) Given no entry and an available keychain, and a fake GitHub that approves the device flow and returns login `L`, when the user connects, then the output contains, **in this order**: the connect permission text (full-access statement, "needed to list and change visibility", "deletion asked separately on first use"), then the verification URL, user code and the "Only enter codes that you started yourself in RepOps." warning, then "connected as `L`". No confirmation prompt appears. The device-code request asked for scope `repo` only; the store holds exactly one RepOps entry; exit `0`.
- **AC-02** (FR-02, NFR-05; offline) Given the fake returns `access_denied`, when the user connects, then the output says authorization was denied, the store is empty, exit `1`.
- **AC-03** (FR-02, D-028; offline) Given the fake returns `expired_token`, or no approval arrives before the code lifetime ends (fake clock), when the user connects, then the outcome equals AC-02 and the message says the code expired.
- **AC-04** (FR-02; offline) Given authorization succeeds but `GET /user` returns 401, when the user connects, then the output says the credential was rejected, the store is empty, exit `1`.
- **AC-05** (ADR-0003 item 5; offline) Given a fake clock and a fake that answers `authorization_pending`, then `slow_down` twice, then success, when RepOps polls, then no poll is sent before the initial `interval`; after each `slow_down` every later poll respects the increased interval (cumulative, +5 s each); `authorization_pending` keeps the flow waiting.
- **AC-06** [S-1] (D-022, ADR-0004 item 3, NFR-01; offline) Given the keychain is unavailable, when the user connects, then the output names the missing component and says credentials are never stored in files; no device-code request is sent; any availability probe leaves no entry; no file containing a sentinel exists; exit `1`. *If P-3 shows a probe is not feasible, the "no device-code request" assertion is dropped and the failure happens at the write (AC-07).*
- **AC-07** (ADR-0004 item 3, NFR-01, NFR-04; offline) Given authorization succeeds but the keychain write fails, when the user connects, then the output states the failure and contains no sentinel, the store is empty, exit `1`. [S-6] The message says the credential could not be saved.
- **AC-08** (NFR-04; offline) Given a network failure at, separately, the device-code request, a poll and the validation, when the user connects, then each run states a network error, the store is empty, exit `1`. [S-7] Each message names the failed step; the poll and validation runs also say "if you already authorized RepOps on GitHub, connect again; no credential was saved"; after the failed poll no further poll is sent.
- **AC-09** (NFR-02, NFR-08; offline) Given a relayed GitHub error whose `error_description` contains ANSI escapes, CR/LF and U+202E and echoes a sentinel token, when it is shown, then the output has no control effect and no sentinel or `Authorization` header. [S-17] The same holds for `user_code` and login fixtures with those characters; and given a `verification_uri` not starting with `https://github.com/`, it is not displayed and the flow fails as "unexpected response", exit `1`.
- **AC-33** (D-039; offline) Given the flow is waiting for authorization, when the user interrupts, then nothing is stored, exit `1`. [S-8] No GitHub request is sent after the interrupt, and RepOps ends within one polling interval.
- **AC-34** [S-8] (D-039, NFR-01; offline) Given the token response has been received and the store write has not started, when the user interrupts, then nothing is stored, no sentinel appears, exit `1`. Same for the upgrade (§4.6): the previous entry is unchanged, exit `4`.
- **AC-43** [S-5] (offline) Given authorization succeeds and `GET /user` reports scopes without `repo`, when the user connects, then the output says "insufficient permission", the store is empty, exit `1`.
- **AC-44** (NFR-02, NFR-04, NFR-08; offline) Given, separately, a 5xx, `device_flow_disabled`, `incorrect_device_code`, an unknown error code, a malformed body and a 307 redirect on the token endpoint, when the user connects, then each run states what failed with sanitized text, the store is empty, exit `1`; for the redirect, the request body is not re-sent [S-16].

**Connect with an existing entry**

- **AC-10** (D-039; offline) Given an entry for `L` that passes validation with `repo`, when the user connects, then the output says "already connected as `L`" and how to connect another account; no device-code request; the store is unchanged; exit `0`.
- **AC-11** [S-3] (FR-02, D-039; offline) Given an entry for `L` that GitHub rejects (`GET /user` 401, token not near expiry), when the user connects, then the output says the stored credential was rejected and a new device flow runs; on success as `L`, exactly one RepOps entry remains, holding the new credential.
- **AC-37** [S-3] (FR-32; offline) Given an entry for `L` that GitHub rejects, when the user reconnects and authorizes as `M`, then the output says "now connected as `M` (was `L`)" and the store holds exactly one RepOps entry, for `M`.
- **AC-39** [S-15] (offline) Given an entry stored for `L` whose token `GET /user` reports as `L2`, when the user connects, then the output says "already connected as `L2`" and the store holds exactly one RepOps entry, for `L2`; when the fake caller invokes the guard instead, the caller proceeds and the store holds exactly one RepOps entry, for `L2`.
- **AC-41** (FR-03; offline) Given an unparseable entry and, separately, an entry without an access token, when the fake caller invokes the guard, then it fails before any repository request, exit `1`. [S-4] The message says the stored credential is unreadable and to connect again; and when the user connects instead, the device flow runs and afterwards exactly one valid entry remains.
- **AC-47** (ADR-0004 item 1, FR-03; offline) Given an entry with an access token and **no** refresh token or expiry, when the fake caller invokes the guard, then no refresh request is sent, `GET /user` validates the token and the caller proceeds; when `GET /user` returns 401 instead, the outcome follows AC-36. When the user connects with that entry valid, the outcome follows AC-10.
- **AC-48** [S-3] (offline) Given an entry for `L` that GitHub accepts but whose scopes lack `repo`, when the user connects, then the output says the stored credential lacks the required permission and a new device flow runs; on success exactly one RepOps entry remains, holding the new credential.
- **AC-60** (D-045, D-028, D-034(4), NFR-01; offline; amended by D-045) Given an entry for `L` whose access token is near expiry, a refresh that returns a new pair, and a fake store whose write fails, when the user connects, then the output says the renewed credential could not be saved, that the previously stored credential is no longer valid, and that the user must authenticate again; no device-code request is sent; no sentinel of either pair appears; exit `1`.
- **AC-61** (D-045; offline; amended by D-045) Given an entry for `L` whose access token is near expiry, a refresh that returns a new pair and a successful write, when `GET /user` then returns 401, then the output says renewal and storage succeeded and the later validation was rejected by GitHub, and the outcome continues per AC-11 (new device flow). When `GET /user` instead fails with, separately, a network error, a 5xx and a malformed body, then each output says renewal and storage succeeded and the credential's validity could not be confirmed, no device-code request is sent, the store holds the renewed pair, the output does not say the credential was "not changed", exit `1`.
- **AC-42** [S-7] (offline) Given an entry for `L` and a network failure at validation, when the user connects, then a network error is shown, no device-code request is sent, the entry is unchanged, exit `1`.

**Guard (capability level, fake caller)**

- **AC-12** (FR-03, NFR-05; offline) Given no entry, when the fake caller invokes the guard, then the fake gateway records no repository request, the message explains how to connect, exit `1`.
- **AC-13** (ADR-0003 item 6; offline) Given an access token with less than the threshold left, when the guard runs, then RepOps refreshes, the store holds the new pair **before** the first request that uses it, and the caller proceeds. [S-2] `GET /user` follows the refresh. [S-9] No refresh-related output appears.
- **AC-14** (FR-02, FR-03; offline) Given the refresh is rejected, when the guard runs, then no repository request is sent, the output says the credential was rejected and how to connect again, exit `1`.
- **AC-15** (ADR-0003 item 6, NFR-01; offline) Given the refresh succeeds but the store write fails, when the guard runs, then no repository request is sent, the output says the credential could not be saved and asks to connect again, no sentinel of the new pair appears, exit `1`.
- **AC-16** (ADR-0003 item 6; offline) Given the refresh request fails with a network error and the access token is still valid, when the guard runs, then it continues with the current token.
- **AC-35** [S-8] (ADR-0003 item 6; offline) Given the refresh response has been received, when the user interrupts before the write, then the store holds the complete new pair when RepOps ends, and no repository request is sent. The exit code is not asserted here (handed to UC-02/UC-03, §12).
- **AC-36** [S-2] (FR-03; offline) Given an access token not near expiry that GitHub rejects at `GET /user` (401), when the guard runs, then no repository request is sent, the output says the credential was rejected and how to connect again, exit `1`. Given `GET /user` fails with a network error or 5xx, then no repository request is sent, exit `1`.
- **AC-40** [S-6] (NFR-04; offline) Given the keychain is locked or refuses access (including a cancelled unlock prompt), when the user connects, then the output says the system keychain refused access, nothing is stored, exit `1`; when the guard runs instead, it fails before any repository request, exit `1`.
- **AC-45** (FR-03; offline) Given the keychain is unavailable when the guard reads, then it fails before any repository request, exit `1`. [S-6] The message is the §4.3 "no OS keychain" message.

**Amended by D-043 (rate limit, 403, A-1..A-3)**

The fake gateway returns the typed rate-limit result (primary with a reset time, secondary with a retry-after wait) and a non-rate-limit 403 with a message; the fake store can fail a write or cancel the run's context inside the write. All offline.

- **AC-51** (D-043, BR-18, NFR-05, D-020, D-033; offline) Given no entry and, separately, a rate limit on the device-code request, on a poll and on `GET /user` (each run once with a reset time and once without), when the user connects, then each run says "rate limit reached" and names the step; the reset time (or retry-after wait) is shown when the fake provides it and no time is shown otherwise; the gateway records no request after the rate-limited one; the poll and validation runs include the hint "if you already authorized RepOps on GitHub, connect again; no credential was saved"; the store is empty; no sentinel appears; exit `1`. Given instead an entry for `L` whose validation `GET /user` is rate-limited, then the same message appears, no device-code request is sent, the entry is unchanged, exit `1`.
- **AC-52** (D-043, BR-18, FR-03, NFR-05; offline, fake caller) Given an entry whose `GET /user` is rate-limited, when the guard runs, then no repository request is sent, the output says "rate limit reached" with the reset time when provided, no further `GET /user` is sent, exit `1`.
- **AC-53** (D-043, BR-18, D-037, NFR-08; offline) Given authorization succeeds and `GET /user` returns a 403 that is not a rate limit, with a message containing ANSI escapes and a sentinel, when the user connects, then the output says "access restricted by GitHub" with the sanitized message and no sentinel, the store is empty, exit `1`. Given instead an entry for `L` whose validation gets that 403, then the same message appears, no device-code request is sent, the entry is unchanged, exit `1`.
- **AC-54** (D-043, BR-18, D-037, FR-03; offline, fake caller) Given an entry whose `GET /user` returns a 403 that is not a rate limit, when the guard runs, then no repository request is sent, the output says "access restricted by GitHub" with GitHub's sanitized message, exit `1`.
- **AC-55** (D-043, plan A-1, S-15; offline) Given an entry for `L` with a token not near expiry, `GET /user` reporting `L2`, and a fake store whose re-key write fails, when the fake caller invokes the guard, then the caller proceeds as `L2` and the store still holds exactly one RepOps entry with the unchanged credential; when the user connects instead, then the output says "already connected as `L2`", exit `0`, the entry is unchanged. Whenever the failing write also carries a refreshed pair, the outcome follows AC-15 instead (no repository request, exit `1`).
- **AC-56** (D-043, plan A-2, ADR-0003 item 6; offline, fake caller) Given an access token near expiry and, separately, a refresh answered with a 5xx, a malformed body, a 307 redirect and a rate limit, when the guard runs, then the store is unchanged, `GET /user` is sent with the current token and the caller proceeds when it returns 200; when `GET /user` returns 401 instead, the outcome follows AC-36 ("credential was rejected", no repository request, exit `1`). A rejected refresh still follows AC-14.
- **AC-57** (D-043, plan A-3, D-039; offline) Given authorization succeeds and the fake store cancels the run's context inside the write, when the user connects, then the store holds the complete new credential, the output says "connected as `L`", exit `0`. Given the same during the delete upgrade (§4.6 step 4), then the store holds the new credential and the caller receives "granted".

**Permission check and delete upgrade (capability level, fake caller)**

- **AC-17** (FR-33; offline) Given scopes `repo` only, when the fake visibility caller runs the pre-preview check, then it passes and no delete-permission request or text appears.
- **AC-18** (FR-33, NFR-04; offline) Given scopes without `repo`, when the fake visibility caller and, separately, the fake deletion caller [S-18] run the check, then each stops before the preview with "insufficient permission" and how to connect again; no change request; exit `1`.
- **AC-19** (FR-04, FR-33; offline) Given scopes `repo` only, when the fake deletion caller runs the check, then the output contains the delete-permission text with "stays granted until revoked" **before** the code, the device-code request asks for `repo delete_repo`, and the code warning is shown.
- **AC-20** (FR-04, FR-33; offline) Given the upgrade is approved for `L`, when it completes, then the store holds exactly one RepOps entry with the new credential, the output contains the token-validity notice and https://github.com/settings/applications, and the caller receives "granted".
- **AC-21** (FR-33, NFR-05, D-039; offline) Given the upgrade is denied, abandoned, expires, or is interrupted while waiting, when it ends, then the caller receives "cancelled", the gateway records no copy or change request, the store is unchanged, exit `4`.
- **AC-22** (FR-33; offline) Given scopes include `repo` and `delete_repo`, when the fake deletion caller runs the check, then no upgrade and no delete-permission text appear.
- **AC-23** [S-10] (D-028; offline) Given the upgrade is authorized by `M` ≠ `L`, when it completes, then nothing is stored, the caller does not proceed, the output states the mismatch **and** that `M` has authorized RepOps with delete permission, with the settings link to revoke it while signed in as `M`; exit `1`.
- **AC-24** [S-11] (NFR-05, NFR-01; offline) Given the upgrade is approved but the store write fails, when it completes, then the caller does not proceed, the previous entry is unchanged, no sentinel appears, exit `1`.
- **AC-49** [S-19] (FR-33; offline) Given the upgrade is approved by `L` but `GET /user` still reports scopes without `delete_repo`, when it completes, then nothing is stored, the caller does not proceed, the output says "insufficient permission", no sentinel appears, exit `1`.
- **AC-46** (NFR-04; offline) Given a network failure during the upgrade (device-code request, poll or validation), then the caller does not proceed, the stored credential is unchanged, exit `1`.
- **AC-58** (D-044, BR-18, NFR-05, D-020, D-033; offline, fake caller; amended by D-044) Given scopes `repo` only, an entry for `L`, and, separately, a rate limit on the upgrade's device-code request, on a poll and on the validation `GET /user` (each run once with a reset time and once without), when the fake deletion caller runs the upgrade, then each run says "rate limit reached", with the reset time when the fake provides it and no time otherwise; the gateway records no request after the rate-limited one; the caller does not proceed (no copy or delete request); the store holds the previous entry unchanged; no sentinel appears; exit `1`.
- **AC-59** (D-044, BR-18, D-037, NFR-08; offline, fake caller; amended by D-044) Given scopes `repo` only, an entry for `L`, the upgrade approved, and the validation `GET /user` returning a 403 that is not a rate limit, with a message containing ANSI escapes and a sentinel, when the upgrade completes, then the output says "access restricted by GitHub" with the sanitized message and no sentinel; the caller does not proceed; the store holds the previous entry unchanged; exit `1`.
- **AC-62** (D-045, S-18, FR-33; offline, fake caller; amended by D-045) Given scopes `repo` only, an entry for `L`, and the upgrade approved by `L` but the new token's scopes include `delete_repo` without `repo`, when the upgrade completes, then the output says "insufficient permission", the caller does not proceed, the store holds the previous entry unchanged, no sentinel appears, exit `1`.
- **AC-63** (D-045, NFR-05; offline, fake caller; amended by D-045) Given scopes `repo` only, an entry for `L`, and the upgrade approved but the validation `GET /user` returning 401 for the new token, when the upgrade completes, then the output says GitHub rejected the new credential and the deletion was not started, the caller does not proceed (it does not receive "cancelled"), the store holds the previous entry unchanged, no sentinel appears, exit `1`.

**Logout**

- **AC-25** (FR-32, FR-03; offline) Given an entry for `L`, when the user logs out, then the store holds no RepOps entry, the output contains the "cannot revoke / stay valid until they expire or the app is revoked" notice and the link, exit `0`; a following guard invocation fails per AC-12.
- **AC-38** (FR-32; offline) Given RepOps entries for `L`, `M` and a stale renamed login, when the user logs out, then the fake store holds **zero** RepOps entries for any login.
- **AC-26** [S-12] (offline) Given no entry, when the user logs out, then the output says not connected and shows the notice, exit `0`.
- **AC-27** [S-14] (NFR-04; offline) Given the keychain delete fails or the keychain is unavailable or locked, when the user logs out, then the output says the credential may still be stored and how to remove it manually, exit `1`.
- **AC-28** [S-13] (offline) Given any logout, then the fake gateway records no network request.

**Cross-cutting**

- **AC-29** (NFR-01, NFR-02, BR-15; [S-16] for the extensions; offline) Given sentinel values for access token, refresh token and device code, when every flow above runs (success and each error path), plus a forced panic during connect and during refresh, then no sentinel appears in stdout, stderr, logs, panic output, any file RepOps created, the argv or environment of any child process it starts (captured by the test), or any request URL or query string recorded by the fake.
- **AC-30** (NFR-12, NFR-04; review) Given the message catalogue for this UC, then every message is English, states what failed and, when known, what to do, and none is only a stack trace.
- **AC-50** [S-8] (ADR-0004 item 1; review) Given the credential-store adapter, then every save or replace of an entry is a single write call of one complete value (no field-by-field writes), so an interrupted or failed write cannot leave a partial entry. Atomicity of that single call is the OS keychain's (§10).
- **AC-31** (NFR-03, ADR-0004; CI) Given real OS keychains on CI runners: Windows and macOS cover store, read, replace and delete (AC-01, AC-20, AC-25 behavior); Linux covers the same plus "keychain missing" on a runner without a D-Bus session (AC-06). *Until CI exists (separate owner authorization), validated on Windows only (D-025); macOS and Linux stay "not validated".*
- **AC-32a** (FR-01, FR-02, FR-04, FR-32, NFR-01, D-026; **live**, machine account, owner approval before the run) Preconditions: no RepOps entry on the test machine; the browser session used for the device page is **signed in as the machine account, verified before the code is entered** (D-026: authorization only with the machine account). When the user connects and then logs out, then the shown login is the machine account; after logout the OS tool (e.g. Windows Credential Manager) shows no RepOps entry; no token appears in the output. No repository is read beyond `GET /user` and none is changed. After the run, the RepOps app authorization is **revoked on the machine account** at https://github.com/settings/applications, because the issued tokens stay valid after logout (test strategy E2E rule).
- **AC-32b** (FR-04, FR-33; **live**) **Traceability only; not an AC of UC-01.** Moved to the UC-05 live E2E (#14). QA's outline: precondition "RepOps app revoked at the settings link on the machine account" (so the upgrade triggers); abandonment via interruption → exit `4`; approval → scopes observed through RepOps behavior (the pre-preview check passes and no second upgrade is requested); stop at the confirmation (declined → exit `4`), so no repository changes.

## 8. Edge Cases

- Two RepOps processes refreshing at once can invalidate each other's pair (ADR-0003, PoC-2). With the guard's validation (S-2), the other process sees "credential rejected" and the user must connect again. Single-process use is assumed; no locking. User docs should say so. [AD ADR-0003 recommendation 3]
- The user revokes the app on GitHub while connected: the next guard fails per AC-36 (or AC-14 near expiry); connect then works per AC-11.
- The user edits permissions on GitHub after connecting: detected at validation (AC-18).
- The user deletes the entry outside RepOps: behaves as not connected (AC-12).
- The user renames their GitHub login: AC-39; if the re-key write fails, AC-55 (amended by D-043).
- [AD D-043, plan A-2, QA scope note] A refresh answered with a malformed body or a redirect may hide a real rotation on GitHub. RepOps continues with the current token, and the refresh token it keeps may be dead; a later run then gets "credential was rejected" and the user must connect again (AC-56). Same outcome as the concurrency case above. Amended by D-043.

## 9. Security Notes

- [AD D-022, D-026] Only the public client ID is embedded; no client secret exists.
- [AD ADR-0003 item 5] Device-code phishing is inherent to the flow; mitigated only by the warning text.
- [AD ADR-0004] The keychain protects data at rest and from other users, not from malware running as the same user.
- [AR NFR-08], [S-17] Every GitHub-provided string is sanitized; only a `https://github.com/` verification URL is shown.
- [S-16] Secrets only in request bodies or headers; authentication requests do not follow redirects (consistent with D-033's no-redirect stance on writes).
- [AD D-022] `repo` is broad; this is disclosed at connect time (FR-04).

## 10. Known Limitations

- [AD D-028] RepOps cannot revoke tokens. After logout, the delete upgrade, or an interrupt before the write, already-issued tokens stay valid until they expire (access token about 8 h; refresh token about 6 months, per GitHub's documented lifetimes) or until the app is revoked at the settings link.
- [AD ADR-0003] `delete_repo`, once granted, stays granted until the user revokes the app.
- [AD ADR-0003] GitHub keeps up to 10 tokens per user, app and scope; repeated connects rotate old ones out.
- [S-2] The guard adds one `GET /user` request per run.
- [S-8] RepOps writes each entry in one call; whether that call is atomic is up to the OS keychain and the library (ADR-0004).
- [AD ADR-0004 item 1] An entry without refresh token and expiry is never refreshed; when GitHub rejects it, the user must connect again (AC-47).
- [AD D-043, QA-V17] RepOps honors the `HTTPS_PROXY` / `NO_PROXY` environment variables (standard behavior, like git and gh), so its GitHub traffic goes through a configured proxy. TLS certificate verification of github.com is unchanged (the proxy only tunnels the connection), and only the allowlisted GitHub endpoints are requested. To be documented for users. Amended by D-043.
- [AD D-025] Keychain behavior validated only on Windows; macOS/Linux depend on CI, which does not exist yet and needs separate owner authorization (AC-31). Linux needs a Secret Service (prerequisite).

## 11. Suggestions for Approval

**All Suggestions S-1..S-19 were approved by the owner (D-040, 2026-12-06); their ACs are mandatory.** "ACs" lists the ACs each Suggestion makes mandatory.

| ID | Suggestion | ACs | QA opinion |
|---|---|---|---|
| S-1 | Check the keychain before starting authorization; the check leaves no entry (depends on P-3) | AC-06 | Supports, conditional on P-3 and no residue (QA-S07) |
| S-2 | The guard validates the stored credential with `GET /user` before any repository request (one call per run) | AC-36; AC-13 (`GET /user` clause) | Proposed it (QA-S02); otherwise FR-03 wording must change |
| S-3 | A rejected stored credential, or one lacking `repo`, triggers a new connection that replaces it; a different account is accepted with "now connected as `M` (was `L`)" | AC-11, AC-37, AC-48 | Proposed accepting the switch (QA-S05) |
| S-4 | An unreadable entry (unparseable or **no access token**) counts as not connected: connect replaces it; the guard fails with "unreadable; connect again". An entry without refresh token/expiry is **not** unreadable (ADR-0004 item 1) | AC-41 (message and reconnect clauses) | Proposed it (QA-S08); approve only in this corrected form (QA-S17) |
| S-5 | At connect, if granted permissions lack `repo`: "insufficient permission", nothing stored | AC-43 | Asked for an AC (QA-S08); no objection |
| S-6 | Keychain error handling: write failure, locked/refused (incl. cancelled unlock), unavailable when reading; specific messages | AC-40; AC-07, AC-45 (message clauses) | Supports, with the locked case added (QA-S07) |
| S-7 | Network messages name the failed step; a failed poll ends the flow (no re-send) and says "if you already authorized, connect again"; a failed validation of an existing entry leaves it unchanged | AC-42; AC-08 (step, hint and no-re-send clauses) | Proposed it (QA-S04) |
| S-8 | Interrupts: the wait ends within one polling interval with no further request; at connect/upgrade, an interrupt before the write discards the token; during refresh, the new pair is written before stopping; entries are written in one call (no partial entry) | AC-34, AC-35, AC-50; AC-33 (timing clause) | Proposed it (QA-S03) |
| S-9 | Successful refresh is silent | AC-13 (output clause) | Supports |
| S-10 | Upgrade authorized by a different account is refused, with the notice that `M` granted delete permission and how to revoke it | AC-23 | Supports, with the revoke notice (QA-S11) |
| S-11 | Upgrade write failure: deletion not started, previous entry kept, exit `1` | AC-24 | No specific opinion; consistent with NFR-05 |
| S-12 | Logout when not connected: message + notice, exit `0` | AC-26 | Supports |
| S-13 | Logout makes no network request (works offline) | AC-28 | Supports |
| S-14 | Logout keychain failure: "may still be stored" + manual removal, exit `1` | AC-27 | Supports (keychain-error handling) |
| S-15 | Renamed login: treated as connected with the current login, at connect and in the guard; one entry, re-keyed | AC-39 | Proposed covering it (QA-S05, QA-S20) |
| S-16 | Secrets never in argv, child environment, panic output, error URLs or query strings; authentication requests do not follow redirects | AC-29 (extensions), AC-44 (redirect) | Proposed it (QA-S09) |
| S-17 | Sanitize every GitHub-provided string at connect (`user_code`, login, not only relayed errors); show the verification URL only if it starts with `https://github.com/` | AC-09 (`user_code`/login and URL clauses) | Proposed it (QA-S10) |
| S-18 | Deletion requires both `repo` and `delete_repo`; missing `repo` → "insufficient permission" | AC-18 (deletion part) | Proposed it (QA-S12) |
| S-19 | Upgrade approved but `delete_repo` still not granted: "insufficient permission", nothing stored, exit `1` | AC-49 | Asked for a row and an AC (QA-S20) |

## 12. Open Points

**Owner decisions recorded (D-039)**

- OQ-1 → [AD D-039] Connect when already connected reports "already connected" and stops; "connected" is decided by validation with GitHub (§4.2).
- OQ-2 → [AD D-039] Interrupting the first connection exits `1`; the delete-permission request keeps `4`.
- OQ-3 → [AD D-039] The permission notice is only displayed, before the device code (AC-01, AC-19 check the order).

**Open questions for the owner**

- Approve or reject each S-1..S-19 (§11).
- Approve the proposed re-verification criteria for #10, #13, #14 and the adjusted Issue #9 criterion (§1).

**Technical points for DEV** (not decided here)

- P-1: command names and organization (connect, logout, how the upgrade is triggered); usage errors (exit `2`).
- P-2: how entries are keyed and enumerated so that §4.2 keeps exactly one RepOps entry and logout removes every RepOps entry for any login (AC-37, AC-38, AC-39).
- P-3: whether keychain availability can be checked without leaving an entry (S-1, AC-06).
- P-4: whether to open the browser automatically. The product only requires the URL and code to be shown; any opener must meet S-16.
- P-5: classification of device-flow error responses into the §4.3 rows. (Whether a failed poll is re-sent is decided: it is not, S-7.)

**Handed to other specs**

- UC-05 (#14): where the delete-permission request happens in the delete flow; live AC-32b.
- UC-06 (#12): pre-execution refresh, "credential could not be saved" for a confirmed batch, mid-batch rejection (BR-18, FR-36, D-034(4)).
- UC-02 (#10) / UC-03 (#11): the exit code when the user interrupts during the guard, before listing or selection (§4.4, AC-35). NFR-05 classifies interruptions only during execution; D-039's `1` for an interrupted first connect is the precedent (QA-S21).
- UC-02 (#10), UC-04 (#13), UC-05 (#14): end-to-end re-verification of FR-03, FR-32, FR-33 (§1).
