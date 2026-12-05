# ADR-0003: GitHub Authentication: OAuth App Device Flow with Incremental Classic Scopes

- **Status:** Accepted (D-022), 2026-12-05. **Token expiry and refresh handling (Decision items 6–7): Proposed, pending PoC-2.**
- **Issue:** [#8](https://github.com/LorenaMuralha23/repops/issues/8)

## Context

Listing and visibility changes must work without the delete permission. The delete permission is requested only on the first deletion and checked before the preview (FR-33, FR-04). Visibility change and delete both need *Administration: write* with fine-grained tokens and GitHub Apps, so only classic scopes can separate them (TQ-2). A public CLI cannot keep a client secret.

## Decision

1. Register **one OAuth App** ("RepOps") under the owner's account, with **Device Flow enabled**. Only its public **client ID** is embedded in the source. No client secret is used or stored ([PoC plan](../poc-plan.md#prerequisites-needing-owner-action)).
2. `repops login` runs the device flow with scope **`repo`**. RepOps then calls `GET /user`, shows the login (FR-01) and stores the token (ADR-0004).
3. On the first deletion, if `X-OAuth-Scopes` lacks `delete_repo`, RepOps explains why it needs it (FR-04) and runs the device flow again with **`repo delete_repo`**. The new token **replaces** the stored one (QA-A10). The old `repo`-only token cannot be revoked by RepOps (revocation needs the client secret). It is discarded locally, and the docs say so.
4. Before each preview, RepOps reads `X-OAuth-Scopes` from `GET /user`, because users can edit scopes after the flow. If the scopes are insufficient, it stops before any copy or change (FR-33).
5. **Device-flow outcomes** (QA-A11):

   | Situation | Result |
   |---|---|
   | Denied, expired or timed out at **login** | Failure (exit 1), nothing stored |
   | Denied, expired or timed out during the **delete upgrade** | Cancelled (exit 4), no changes (FR-33, NFR-05) |
   | `slow_down` / `interval` | Respected. Polling is not a change request, so FR-35 does not apply |

   User-facing docs and the prompt say: "Only enter codes that you started yourself in RepOps." Device-code phishing with a public client ID is inherent to the flow; the device flow is designed for public clients.
6. *(Proposed)* **Expiring tokens.** Newly registered OAuth Apps default to an 8 h access token plus a 6-month rotating refresh token, and from 2027-01-05 new apps will only support expiring tokens. RepOps stores both tokens and the expiry together (ADR-0004). It refreshes **before** listing when the access token has less than 1 h left. It **never refreshes mid-batch**: a 401 mid-batch follows BR-18 (stop). A refresh rotates both tokens, so the new pair is written to the keychain before use. If that write fails, RepOps asks the user to log in again.
7. *(Proposed)* **Fallback** if PoC-2 shows that an OAuth App refresh needs the client secret: re-run the device flow when the access token expires (at most once per 8 h). Or, only if the app was registered before 2027-01-05, deselect "Expire user access tokens". Both options go to the owner.
8. **Logout** (FR-32, D-023) deletes the stored entry and prints the link to `https://github.com/settings/applications`, with the notice that the token is not revoked on GitHub.
9. **FR-04 text** must state that `repo` grants full access to public and private repositories, and that `delete_repo` stays granted until the user revokes it on GitHub (QA-A10). The wording belongs to the PO.

## Alternatives Considered

| Option | Why not chosen |
|---|---|
| Fine-grained PAT pasted by the user | Cannot separate delete from visibility change (both need *Administration: write*), so it breaks FR-33. Pasting tokens is also poor UX |
| GitHub App user tokens | Same permission coupling, plus an installation step |
| Reusing the `gh` CLI token | Couples RepOps to another tool's credentials (CLAUDE.md keeps development credentials separate) |
| Session-only token for delete | Contradicts FR-33's "only the first time" (QA-A10) |

## Consequences

- `repo` is broad, and this is explained at connect time (D-022 accepted it).
- GitHub keeps up to 10 tokens per user/app/scope. Repeated logins rotate the old ones out.
- The client ID is public by design.

## References

- [Device flow](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#device-flow) · [OAuth scopes](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps) · [Fine-grained permissions](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens)
- [Creating an OAuth app](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app) · [Changelog 2026-08-14 (expiring tokens for OAuth apps)](https://github.blog/changelog/2026-08-14-multiple-redirect-uris-and-token-refresh-for-oauth-apps) · [Refreshing user access tokens (GitHub Apps; device-flow secret exemption)](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens)
- [Delete an app token (needs client secret)](https://docs.github.com/en/rest/apps/oauth-applications?apiVersion=2022-11-28#delete-an-app-token)
- [QA review](../../qa/architecture-review-mvp.md) QA-A10, QA-A11
