# ADR-0003: GitHub Authentication: OAuth App Device Flow with Incremental Classic Scopes

- **Status:** Accepted (D-022), 2026-12-05. Token expiry and refresh handling (Decision items 6–7): **Accepted (D-028)** — expiring tokens with refresh without a client secret; fallback (opting out of expiry) not needed. See "PoC-2 Outcome" below. Item 6 "refresh succeeded, store failed" case decided by D-034(4) (2026-12-06).
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

Listing and visibility changes must work without the delete permission. The delete permission is requested only on the first deletion and checked before the preview (FR-33, FR-04). Visibility change and delete both need *Administration: write* with fine-grained tokens and GitHub Apps, so only classic scopes can separate them (TQ-2). A public CLI cannot keep a client secret.

## Decision

1. Register **one OAuth App** ("RepOps") under the owner's account, with **Device Flow enabled**. Only its public **client ID** is embedded in the source. No client secret is used or stored ([PoC plan](../poc-plan.md#prerequisites-needing-owner-action)).
2. `repops login` runs the device flow with scope **`repo`**. RepOps then calls `GET /user`, shows the login (FR-01) and stores the token (ADR-0004).
3. On the first deletion, if `X-OAuth-Scopes` lacks `delete_repo`, RepOps explains why it needs it (FR-04) and runs the device flow again with **`repo delete_repo`**. The new token **replaces** the stored one (QA-A10). The old `repo`-only token cannot be revoked by RepOps (revocation needs the client secret). It is discarded locally. The upgrade notice follows FR-04 (D-028): already-issued tokens stay valid until they expire or until the "RepOps" app is revoked at https://github.com/settings/applications.
4. Before each preview, RepOps reads `X-OAuth-Scopes` from `GET /user`, because users can edit scopes after the flow. If the scopes are insufficient, it stops before any copy or change (FR-33).
5. **Device-flow outcomes** (QA-A11):

   | Situation | Result |
   |---|---|
   | Denied, expired or timed out at **login** | Failure (exit 1), nothing stored |
   | Denied, expired or timed out during the **delete upgrade** | Cancelled (exit 4), no changes (FR-33, NFR-05) |
   | `slow_down` / `interval` | Respected. Polling is not a change request, so FR-35 does not apply |

   User-facing docs and the prompt say: "Only enter codes that you started yourself in RepOps." Device-code phishing with a public client ID is inherent to the flow; the device flow is designed for public clients.
6. *(Accepted, D-028)* **Expiring tokens.** Newly registered OAuth Apps default to an 8 h access token plus a 6-month rotating refresh token, and from 2027-01-05 new apps will only support expiring tokens. RepOps stores both tokens and the expiry together (ADR-0004). It refreshes **before** listing when the access token has less than 1 h left. It **never refreshes mid-batch**: a 401 mid-batch follows BR-18 (stop). A refresh rotates both tokens, so the new pair is written to the keychain before use. If that write fails, RepOps asks the user to log in again.
   - **Pre-execution check** (QA-A17). The same expiry check runs once more **after confirmation and before the first copy or change**, and refreshes there if the access token has less than 1 h left (initial threshold, tuned in implementation). The refresh changes no repository and does not touch the confirmed set (BR-17). The rotation rule above applies unchanged: the new pair is stored before it is used. If the refresh request itself fails, the current access token is still valid, so RepOps continues with it, and a later 401 follows BR-18. If GitHub rotated the pair but storing it fails, the old access token is already invalid (D-034(4), BR-18, FR-36): RepOps discards the new pair from memory without printing it (NFR-01, BR-15), processes no repository, reports every confirmed repository as `not executed` "credential could not be saved", asks the user to log in again, and exits `1` (NFR-05).
7. *(Not needed, D-028)* **Fallback** if PoC-2 shows that an OAuth App refresh needs the client secret: re-run the device flow when the access token expires (at most once per 8 h). Or, only if the app was registered before 2027-01-05, deselect "Expire user access tokens". Both options go to the owner.
8. **Logout** (FR-32, D-023, D-028; QA-A25) deletes the stored entry and says that RepOps cannot revoke tokens on GitHub: already-issued tokens stay valid until they expire or until the "RepOps" app is revoked at https://github.com/settings/applications. The exact wording belongs to FR-32.
9. **FR-04 text** must state that `repo` grants full access to public and private repositories, and that `delete_repo` stays granted until the user revokes it on GitHub (QA-A10). The wording belongs to the PO.

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| Fine-grained PAT pasted by the user | Cannot separate delete from visibility change (both need *Administration: write*), so it breaks FR-33. Pasting tokens is also poor UX |
| GitHub App user tokens | Same permission coupling, plus an installation step |
| Reusing the `gh` CLI token | Couples RepOps to another tool's credentials (CLAUDE.md keeps development credentials separate) |
| Session-only token for delete | Contradicts FR-33's "only the first time" (QA-A10) |

## PoC-2 Outcome (2026-12-05)

Evidence: [PoC-2 results](../poc-plan.md#poc-2-results-phase-b). The run used the real RepOps OAuth App, the machine account and Windows.

| Finding | Status |
|---|---|
| Device flow with `repo`, then `repo delete_repo`; `X-OAuth-Scopes` reads `[repo]` before and `[delete_repo, repo]` after (items 2–4) | Validated |
| The app issues **expiring tokens**: the token response has `expires_in`, `refresh_token` and `refresh_token_expires_in` | Validated (presence only; values not printed) |
| The refresh-token grant works **without a client secret** (`client_id`, `grant_type=refresh_token`, `refresh_token` → HTTP 200 with a new pair) | Validated |
| A refresh **rotates both tokens** and **invalidates the previous access token** (`GET /user` 401 right after) | Validated |
| After the scope upgrade, the previous `repo` token **stays valid** (`GET /user` 200, scopes `[repo]`). It cannot be revoked by RepOps (item 3) | Validated. Lasting until expiry (~8 h) is inferred from GitHub's documented lifetime |
| Denied/expired outcomes (item 5) | Offline tests only. GitHub's device page showed the owner no cancel option after entering the code, so abandonment and code expiry are the realistic live paths |

**Recommendation** (points 1–3 accepted by D-028; point 4 applied by the PO to FR-02/FR-04/FR-32/FR-33 per D-028; the QA-A17 check is now item 6):

1. Accept **item 6** as written. The expiring-token model with refresh is viable without a client secret. The QA-A17 point (check expiry once after confirmation and before the first change) is compatible with it.
2. Item 7's fallback is **not needed**. Do not opt out of "Expire user access tokens"; the 2027-01-05 registration deadline no longer matters for RepOps.
3. Because rotation invalidates the old access token, item 6's "write the new pair before use" is mandatory. Two RepOps processes refreshing at once could invalidate each other's pair. The MVP is single-process interactive, so this is documented as a known limitation rather than handled with locking (Suggestion).
4. **For the PO (product text, not changed here):** after the delete upgrade, the old `repo` token stays usable on GitHub until it expires (about 8 h), and its refresh token is discarded locally. This makes no local difference, but:
   - the FR-04/FR-33 upgrade notice should not suggest that the old permission ends immediately;
   - the FR-32 logout notice should say that tokens already issued stay valid until they expire or the user revokes "RepOps" at the settings link. Revoking the app authorization there revokes all its tokens.
   - The ADR-0003 item 5 wording "denied" should cover "abandoned or expired", since an explicit denial may not be offered on GitHub's page.

## Consequences

- `repo` is broad, and this is explained at connect time (D-022 accepted it).
- GitHub keeps up to 10 tokens per user/app/scope. Repeated logins rotate the old ones out.
- The client ID is public by design.

## References

- [Device flow](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#device-flow) · [OAuth scopes](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps) · [Fine-grained permissions](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens)
- [Creating an OAuth app](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app) · [Changelog 2026-08-14 (expiring tokens for OAuth apps)](https://github.blog/changelog/2026-08-14-multiple-redirect-uris-and-token-refresh-for-oauth-apps) · [Refreshing user access tokens (GitHub Apps; device-flow secret exemption)](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens)
- [Delete an app token (needs client secret)](https://docs.github.com/en/rest/apps/oauth-applications?apiVersion=2022-11-28#delete-an-app-token)
- [QA review](../../qa/architecture-review-mvp.md) QA-A10, QA-A11
