package main

// Account guard, login, whoami, upgrade, logout and leakcheck, adapted from
// spikes/poc3-local-copy/auth.go and spikes/poc2-auth-keyring/app.go.
// PoC-4 change: a passed guard approves the token in the transport gate;
// nothing but GET /user can be sent with a token that was not approved.
// Throwaway.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
)

type guardStatus int

const (
	guardOK guardStatus = iota
	guardRejected
	guardWrongAccount
	guardError
)

// guard: GET /user must return the machine account (D-026, QA-A22).
// On a mismatch the keyring entry is deleted and the caller must stop.
func (a *App) guard(ctx context.Context, tok Secret, label string) (UserResult, guardStatus) {
	u, st := a.guardCheck(ctx, tok, label)
	if st == guardOK {
		a.GH.approve(tok)
	} else {
		a.GH.revoke()
	}
	return u, st
}

func (a *App) guardCheck(ctx context.Context, tok Secret, label string) (UserResult, guardStatus) {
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
			fmt.Fprintf(a.Err, "The keyring entry could not be deleted (%v); delete %q in Credential Manager.\n", derr, keyringService+":"+keyringAccount)
		} else {
			fmt.Fprintln(a.Err, "The token was discarded from memory and the keyring entry was deleted. No repository request was sent.")
		}
		fmt.Fprintf(a.Err, "Revoke the authorization at %s while signed in as %q.\n", revocationURL, sanitize(u.Login))
		return u, guardWrongAccount
	}
	return u, guardOK
}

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
			fmt.Fprintln(a.Out, "Note: GitHub rejected the stored access token (GET /user 401).")
			return c, u, exitOK, true
		}
		fmt.Fprintln(a.Err, "The stored credential was rejected by GitHub (GET /user 401). Run \"login\" again.")
		return Credential{}, u, exitFailure, false
	}
	return Credential{}, u, exitFailure, false
}

func printScopes(a *App, u UserResult) {
	if !u.ScopesHeaderPresent {
		fmt.Fprintln(a.Out, "Granted scopes (X-OAuth-Scopes): header not present")
		return
	}
	s := make([]string, len(u.Scopes))
	for i, v := range u.Scopes {
		s[i] = sanitize(v)
	}
	fmt.Fprintf(a.Out, "Granted scopes (X-OAuth-Scopes): [%s]\n", strings.Join(s, ", "))
}

func (a *App) cmdLogin(ctx context.Context) int {
	dc, err := a.GH.RequestDeviceCode(ctx, scopeLogin)
	if err != nil {
		fmt.Fprintf(a.Err, "Login failed: %v. Nothing was stored.\n", err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "Requested scopes: %s\n", scopeLogin)
	fmt.Fprintf(a.Out, "Open:  %s\n", sanitize(dc.VerificationURI))
	fmt.Fprintf(a.Out, "Code:  %s\n", sanitize(dc.UserCode))
	fmt.Fprintln(a.Out, "Only enter codes that you started yourself in RepOps.")
	fmt.Fprintf(a.Out, "Before approving, confirm that GitHub's page shows the account %q.\n", expectedLogin)
	fmt.Fprintln(a.Out, "Waiting for authorization...")
	tr, err := a.GH.PollToken(ctx, dc, a.Clock, a.Out)
	if err != nil {
		fmt.Fprintf(a.Err, "Login failed: %v. Nothing was stored.\n", err)
		return exitFailure
	}
	u, st := a.guard(ctx, tr.Access, "login")
	if st != guardOK {
		tr = TokenResult{}
		fmt.Fprintln(a.Err, "Login failed. Nothing was stored.")
		return exitFailure
	}
	if err := a.Store.Save(credentialFrom(tr, a.Clock.Now())); err != nil {
		fmt.Fprintf(a.Err, "Login failed: could not store the credential in the OS keyring (%v). Nothing was stored.\n", err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "Logged in as %s (account guard passed). Credential stored in the OS keyring (service %q).\n", sanitize(u.Login), keyringService)
	printScopes(a, u)
	return exitOK
}

func (a *App) cmdWhoami(ctx context.Context) int {
	_, u, code, ok := a.loadGuarded(ctx, "whoami", false)
	if !ok {
		return code
	}
	fmt.Fprintf(a.Out, "Login: %s (account guard passed)\n", sanitize(u.Login))
	printScopes(a, u)
	return exitOK
}

func (a *App) cmdUpgrade(ctx context.Context) int {
	_, oldUser, code, ok := a.loadGuarded(ctx, "upgrade, current token", true)
	if !ok {
		return code
	}
	if oldUser.Status == 200 {
		fmt.Fprint(a.Out, "Before upgrade: ")
		printScopes(a, oldUser)
	}
	dc, err := a.GH.RequestDeviceCode(ctx, scopeUpgrade)
	if err != nil {
		fmt.Fprintf(a.Err, "Upgrade failed: %v. No changes; the previous token is kept.\n", err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "Requested scopes: %s\n", scopeUpgrade)
	fmt.Fprintf(a.Out, "Open:  %s\n", sanitize(dc.VerificationURI))
	fmt.Fprintf(a.Out, "Code:  %s\n", sanitize(dc.UserCode))
	fmt.Fprintln(a.Out, "Only enter codes that you started yourself in RepOps.")
	fmt.Fprintf(a.Out, "Before approving, confirm that GitHub's page shows the account %q.\n", expectedLogin)
	fmt.Fprintln(a.Out, "Waiting for authorization...")
	tr, err := a.GH.PollToken(ctx, dc, a.Clock, a.Out)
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
		fmt.Fprintln(a.Err, "Upgrade failed.")
		return exitFailure
	}
	if err := a.Store.Save(credentialFrom(tr, a.Clock.Now())); err != nil {
		fmt.Fprintf(a.Err, "Upgrade failed: could not store the new credential (%v). The previous keyring entry was left unchanged.\n", err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "Upgraded as %s (account guard passed). The new token replaced the stored one.\n", sanitize(u.Login))
	fmt.Fprint(a.Out, "After upgrade: ")
	printScopes(a, u)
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

var tokenShape = regexp.MustCompile(`gh[oprsu]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,}`)

// cmdLeakcheck counts stored-token occurrences (raw and the Basic
// x-access-token form) and token-shaped strings; prints counts only.
func (a *App) cmdLeakcheck(ctx context.Context, paths []string) int {
	c, _, code, ok := a.loadGuarded(ctx, "leakcheck", true)
	if !ok {
		return code
	}
	var needles [][]byte
	for _, f := range append(tokenForms(c.Access), tokenForms(c.Refresh)...) {
		needles = append(needles, []byte(f))
	}
	c = Credential{}
	total, files := 0, 0
	for _, root := range paths {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() > 256<<20 {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				fmt.Fprintf(a.Err, "skip %s: %v\n", sanitize(p), err)
				return nil
			}
			files++
			if n := countLeaks(data, needles); n > 0 {
				fmt.Fprintf(a.Out, "MATCH: %s contains %d token occurrence(s)\n", sanitize(p), n)
				total += n
			}
			return nil
		})
	}
	fmt.Fprintf(a.Out, "leakcheck: scanned %d file(s); stored-token (raw or Basic) or token-shaped matches: %d\n", files, total)
	if total > 0 {
		return exitFailure
	}
	return exitOK
}

func countLeaks(data []byte, needles [][]byte) int {
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0xfe {
		u := make([]uint16, 0, len(data)/2)
		for i := 2; i+1 < len(data); i += 2 {
			u = append(u, uint16(data[i])|uint16(data[i+1])<<8)
		}
		data = []byte(string(utf16.Decode(u)))
	}
	exact := 0
	for _, n := range needles {
		if len(n) > 0 {
			exact += bytes.Count(data, n)
		}
	}
	if shaped := len(tokenShape.FindAllIndex(data, -1)); shaped > exact {
		return shaped
	}
	return exact
}
