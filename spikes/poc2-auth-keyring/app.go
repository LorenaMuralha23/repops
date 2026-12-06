package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	exitOK        = 0
	exitFailure   = 1
	exitUsage     = 2
	exitCancelled = 4

	revocationURL = "https://github.com/settings/applications"
)

// App wires the CLI to its ports. Tests build it with a fake GitHub server,
// an in-memory store and a fake clock. There is deliberately no flag or
// environment variable that changes the GitHub hosts.
type App struct {
	GH    *Client
	Store Store
	Clock Clock
	Out   io.Writer
	Err   io.Writer
}

const usage = `PoC-2 auth + keyring spike (throwaway, non-production).
Authorize ONLY with the machine account ` + expectedLogin + `.

Usage: poc2 <command>
  login              device flow with scope "repo", guard, store in keyring
  whoami             guard, show login and granted scopes (X-OAuth-Scopes)
  upgrade            device flow with "repo delete_repo", replace token, check old token
  refresh            try the refresh-token grant WITHOUT a client secret
  expiry             show whether the token response had expires_in / refresh_token
  leakcheck <path>... count occurrences of the stored tokens in files/folders (values never shown)
  logout             delete the keyring entry, show the revocation link
`

func (a *App) Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.Err, usage)
		return exitUsage
	}
	cmd, rest := args[0], args[1:]
	if cmd != "leakcheck" && len(rest) != 0 {
		fmt.Fprint(a.Err, usage)
		return exitUsage
	}
	switch cmd {
	case "login":
		return a.cmdLogin(ctx)
	case "whoami":
		return a.cmdWhoami(ctx)
	case "upgrade":
		return a.cmdUpgrade(ctx)
	case "refresh":
		return a.cmdRefresh(ctx)
	case "expiry":
		return a.cmdExpiry(ctx)
	case "leakcheck":
		if len(rest) == 0 {
			fmt.Fprint(a.Err, usage)
			return exitUsage
		}
		return a.cmdLeakcheck(ctx, rest)
	case "logout":
		return a.cmdLogout()
	case "help", "-h", "--help":
		fmt.Fprint(a.Out, usage)
		return exitOK
	}
	fmt.Fprint(a.Err, usage)
	return exitUsage
}

// ---------- account guard (D-026, QA-A22) ----------

type guardStatus int

const (
	guardOK guardStatus = iota
	guardRejected
	guardWrongAccount
	guardError
)

// guard calls GET /user with tok. If the login is not the machine account,
// it deletes the spike's keyring entry, prints a clear error and returns
// guardWrongAccount; callers must then drop every reference to tok and exit
// non-zero. GitHub logins are case-insensitive, so the comparison is too.
func (a *App) guard(ctx context.Context, tok Secret, label string) (UserResult, guardStatus) {
	u, err := a.GH.GetUser(ctx, tok)
	if err != nil {
		fmt.Fprintf(a.Err, "Account guard (%s): could not reach GitHub: %v\n", label, err)
		return u, guardError
	}
	switch {
	case u.Status == 401:
		return u, guardRejected
	case u.Status != 200:
		fmt.Fprintf(a.Err, "Account guard (%s): GET /user returned HTTP %d: %s\n", label, u.Status, sanitize(u.Message))
		return u, guardError
	case !strings.EqualFold(u.Login, expectedLogin):
		derr := a.Store.Delete()
		fmt.Fprintf(a.Err, "ACCOUNT GUARD FAILED (%s): the token belongs to %q, not %q.\n", label, sanitize(u.Login), expectedLogin)
		if derr != nil && !errors.Is(derr, ErrNotFound) {
			fmt.Fprintf(a.Err, "The token was discarded from memory, but the keyring entry could not be deleted: %v\n", derr)
			fmt.Fprintf(a.Err, "Delete the Windows Credential Manager entry %q manually.\n", keyringService+":"+keyringAccount)
		} else {
			fmt.Fprintln(a.Err, "The token was discarded from memory and the spike keyring entry was deleted.")
		}
		fmt.Fprintf(a.Err, "Revoke the authorization now at %s while signed in as %q.\n", revocationURL, sanitize(u.Login))
		return u, guardWrongAccount
	}
	return u, guardOK
}

// loadGuarded loads the stored credential and runs the guard before anything
// else. allowRejected lets refresh/expiry/leakcheck continue when GitHub
// rejects the access token (for example because it expired).
func (a *App) loadGuarded(ctx context.Context, label string, allowRejected bool) (Credential, UserResult, int, bool) {
	c, err := a.Store.Load()
	if errors.Is(err, ErrNotFound) {
		fmt.Fprintln(a.Err, "Not logged in: no stored credential. Run \"login\" first.")
		return Credential{}, UserResult{}, exitFailure, false
	}
	if err != nil {
		fmt.Fprintf(a.Err, "Could not read the stored credential: %v\n", err)
		return Credential{}, UserResult{}, exitFailure, false
	}
	u, st := a.guard(ctx, c.Access, label)
	switch st {
	case guardOK:
		return c, u, exitOK, true
	case guardRejected:
		if allowRejected {
			fmt.Fprintln(a.Out, "Note: GitHub rejected the stored access token (GET /user 401); the account could not be re-checked with it.")
			return c, u, exitOK, true
		}
		fmt.Fprintln(a.Err, "The stored credential was rejected by GitHub (GET /user 401). Run \"login\" again.")
		return Credential{}, u, exitFailure, false
	default:
		return Credential{}, u, exitFailure, false
	}
}

// ---------- device flow ----------

func (a *App) deviceFlow(ctx context.Context, scope string) (TokenResult, error) {
	dc, err := a.GH.RequestDeviceCode(ctx, scope)
	if err != nil {
		return TokenResult{}, err
	}
	fmt.Fprintf(a.Out, "Requested scopes: %s\n", scope)
	fmt.Fprintf(a.Out, "Open:  %s\n", sanitize(dc.VerificationURI))
	fmt.Fprintf(a.Out, "Code:  %s\n", sanitize(dc.UserCode))
	fmt.Fprintln(a.Out, "Only enter codes that you started yourself in RepOps.")
	fmt.Fprintf(a.Out, "Before approving, confirm that GitHub's page shows the account %q. Do not approve with any other account.\n", expectedLogin)
	fmt.Fprintln(a.Out, "Waiting for authorization...")
	return a.GH.PollToken(ctx, dc, a.Clock, a.Out)
}

func printTokenFlags(w io.Writer, tr TokenResult) {
	fmt.Fprintf(w, "Token response: expires_in %s, refresh_token %s, refresh_token_expires_in %s\n",
		presence(tr.HasExpiresIn), presence(tr.HasRefreshToken), presence(tr.HasRefreshExpiresIn))
}

func presence(b bool) string {
	if b {
		return "present"
	}
	return "absent"
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func printScopes(w io.Writer, u UserResult) {
	if !u.ScopesHeaderPresent {
		fmt.Fprintln(w, "Granted scopes (X-OAuth-Scopes): header not present")
		return
	}
	s := make([]string, len(u.Scopes))
	for i, v := range u.Scopes {
		s[i] = sanitize(v)
	}
	fmt.Fprintf(w, "Granted scopes (X-OAuth-Scopes): [%s]\n", strings.Join(s, ", "))
	fmt.Fprintf(w, "delete_repo granted: %s\n", yesNo(hasScope(u.Scopes, "delete_repo")))
}

// ---------- commands ----------

func (a *App) cmdLogin(ctx context.Context) int {
	tr, err := a.deviceFlow(ctx, scopeLogin)
	if err != nil {
		fmt.Fprintf(a.Err, "Login failed: %v. Nothing was stored.\n", err)
		return exitFailure
	}
	u, st := a.guard(ctx, tr.Access, "login")
	switch st {
	case guardOK:
	case guardRejected:
		fmt.Fprintln(a.Err, "Login failed: GitHub rejected the new token (GET /user 401). Nothing was stored.")
		return exitFailure
	default:
		tr = TokenResult{} // drop the token
		fmt.Fprintln(a.Err, "Login failed. Nothing was stored.")
		return exitFailure
	}
	if err := a.Store.Save(credentialFrom(tr, a.Clock.Now())); err != nil {
		tr = TokenResult{}
		fmt.Fprintf(a.Err, "Login failed: could not store the credential in the OS keyring (%v). Nothing was stored and the token was discarded; there is no plaintext fallback.\n", err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "Logged in as %s (account guard passed). Credential stored in the OS keyring (service %q).\n", sanitize(u.Login), keyringService)
	printScopes(a.Out, u)
	printTokenFlags(a.Out, tr)
	return exitOK
}

func (a *App) cmdWhoami(ctx context.Context) int {
	_, u, code, ok := a.loadGuarded(ctx, "whoami", false)
	if !ok {
		return code
	}
	fmt.Fprintf(a.Out, "Login: %s (account guard passed)\n", sanitize(u.Login))
	printScopes(a.Out, u)
	return exitOK
}

func (a *App) cmdUpgrade(ctx context.Context) int {
	old, oldUser, code, ok := a.loadGuarded(ctx, "upgrade, current token", true)
	if !ok {
		return code
	}
	if oldUser.Status == 200 {
		fmt.Fprint(a.Out, "Before upgrade: ")
		printScopes(a.Out, oldUser)
	}
	tr, err := a.deviceFlow(ctx, scopeUpgrade)
	if err != nil {
		var de *DeviceError
		if errors.As(err, &de) {
			fmt.Fprintf(a.Err, "Upgrade cancelled: %v. No changes; the previous token is kept.\n", err)
			return exitCancelled
		}
		fmt.Fprintf(a.Err, "Upgrade failed: %v. No changes; the previous token is kept.\n", err)
		return exitFailure
	}
	u, st := a.guard(ctx, tr.Access, "upgrade, new token")
	switch st {
	case guardOK:
	case guardRejected:
		fmt.Fprintln(a.Err, "Upgrade failed: GitHub rejected the new token (GET /user 401). The previous token is kept.")
		return exitFailure
	default:
		tr, old = TokenResult{}, Credential{}
		fmt.Fprintln(a.Err, "Upgrade failed.")
		return exitFailure
	}
	if err := a.Store.Save(credentialFrom(tr, a.Clock.Now())); err != nil {
		tr = TokenResult{}
		fmt.Fprintf(a.Err, "Upgrade failed: could not store the new credential (%v). The previous keyring entry was left unchanged.\n", err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "Upgraded as %s (account guard passed). The new token replaced the stored one.\n", sanitize(u.Login))
	fmt.Fprint(a.Out, "After upgrade: ")
	printScopes(a.Out, u)
	printTokenFlags(a.Out, tr)

	// QA-A10: does the previous token still work? Observed with GET /user only.
	ou, err := a.GH.GetUser(ctx, old.Access)
	old = Credential{}
	if err != nil {
		fmt.Fprintf(a.Out, "Previous token check: GET /user failed: %v\n", err)
	} else {
		fmt.Fprintf(a.Out, "Previous token check: GET /user returned HTTP %d", ou.Status)
		if ou.Status == 200 {
			fmt.Fprintf(a.Out, " (still valid on GitHub; scopes [%s]). It was discarded locally; RepOps cannot revoke it.\n", strings.Join(ou.Scopes, ", "))
		} else {
			fmt.Fprintln(a.Out, " (no longer accepted).")
		}
	}
	return exitOK
}

func (a *App) cmdRefresh(ctx context.Context) int {
	c, _, code, ok := a.loadGuarded(ctx, "refresh, current token", true)
	if !ok {
		return code
	}
	if c.Refresh.Empty() {
		fmt.Fprintln(a.Out, "Refresh not tested: the stored token response had no refresh_token (the app issued a non-expiring token).")
		return exitFailure
	}
	fmt.Fprintln(a.Out, "Refresh request: POST /login/oauth/access_token, grant_type=refresh_token, client_id only (NO client_secret).")
	tr, err := a.GH.RefreshToken(ctx, c.Refresh)
	if err != nil {
		fmt.Fprintf(a.Out, "Refresh WITHOUT client secret: FAILED (%v)\n", err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "HTTP status: %d\n", tr.HTTPStatus)
	fmt.Fprintf(a.Out, "Response fields present: [%s]\n", strings.Join(tr.Keys, ", "))
	if tr.Error != "" || tr.Access.Empty() {
		fmt.Fprintf(a.Out, "error: %s\n", sanitize(tr.Error))
		fmt.Fprintf(a.Out, "error_description: %s\n", sanitize(tr.ErrorDescription))
		fmt.Fprintln(a.Out, "Refresh WITHOUT client secret: FAILED. The stored credential was not changed.")
		return exitFailure
	}
	// A refresh rotates both tokens, so the new pair is stored before use
	// (ADR-0003 item 6). A refresh token is bound to the same grant, so the
	// guard runs right after storing.
	if err := a.Store.Save(credentialFrom(tr, a.Clock.Now())); err != nil {
		fmt.Fprintf(a.Out, "Refresh WITHOUT client secret: SUCCEEDED, but the new pair could not be stored (%v). Run \"login\" again.\n", err)
		return exitFailure
	}
	u, st := a.guard(ctx, tr.Access, "refresh, new token")
	if st != guardOK {
		if st == guardRejected {
			fmt.Fprintln(a.Err, "The refreshed token was rejected by GitHub (GET /user 401).")
		}
		return exitFailure
	}
	fmt.Fprintln(a.Out, "Refresh WITHOUT client secret: SUCCEEDED. The rotated pair replaced the stored one.")
	fmt.Fprintf(a.Out, "Login: %s (account guard passed)\n", sanitize(u.Login))
	printScopes(a.Out, u)
	printTokenFlags(a.Out, tr)
	fmt.Fprintf(a.Out, "New refresh_token differs from the previous one: %s\n", yesNo(tr.Refresh.Reveal() != c.Refresh.Reveal()))
	ou, err := a.GH.GetUser(ctx, c.Access)
	c = Credential{}
	if err != nil {
		fmt.Fprintf(a.Out, "Previous access token check: GET /user failed: %v\n", err)
	} else {
		fmt.Fprintf(a.Out, "Previous access token check: GET /user returned HTTP %d\n", ou.Status)
	}
	return exitOK
}

func (a *App) cmdExpiry(ctx context.Context) int {
	c, _, code, ok := a.loadGuarded(ctx, "expiry", true)
	if !ok {
		return code
	}
	fmt.Fprintf(a.Out, "Token obtained at (UTC): %s\n", c.ObtainedAt.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(a.Out, "token_type: %s\n", sanitize(c.TokenType))
	fmt.Fprintf(a.Out, "Granted scope in token response: %s\n", sanitize(c.Scope))
	fmt.Fprintf(a.Out, "expires_in: %s\n", presence(c.HasExpiresIn))
	fmt.Fprintf(a.Out, "refresh_token: %s\n", presence(c.HasRefreshToken))
	fmt.Fprintf(a.Out, "refresh_token_expires_in: %s\n", presence(c.HasRefreshExpiresIn))
	return exitOK
}

func (a *App) cmdLogout() int {
	err := a.Store.Delete()
	switch {
	case errors.Is(err, ErrNotFound):
		fmt.Fprintln(a.Out, "No stored credential; nothing to delete.")
	case err != nil:
		fmt.Fprintf(a.Err, "Logout failed: could not delete the keyring entry (%v).\n", err)
		return exitFailure
	default:
		fmt.Fprintf(a.Out, "Deleted the stored credential from the OS keyring (service %q).\n", keyringService)
	}
	fmt.Fprintln(a.Out, "The token was NOT revoked on GitHub. To revoke it, open:")
	fmt.Fprintln(a.Out, revocationURL)
	return exitOK
}
