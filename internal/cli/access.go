package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// This file is the CLI side of three UC-01 capabilities that the repository
// commands of UC-02, UC-04 and UC-05 call: the guard (spec §4.4), the
// permission check before a preview (§4.5) and the delete-permission upgrade
// (§4.6). "repops list" (UC-02) calls the guard and the permission check;
// the upgrade is still verified with a fake caller only (D-040).

// Messages for the guard, the permission check and the upgrade (spec §6).
// Kept together for the AC-30 review. Every line states what failed and,
// when known, what to do.
const (
	msgGuardNotConnected = "not connected to GitHub: no stored GitHub credential was found."
	msgConnect           = `Run "repops login" to connect.`
	msgConnectAgain      = `Run "repops login" to connect again.`
	msgRunAgain          = "Run the command again."
	msgCheckNetwork      = "Check your network connection and run the command again."
	msgAfterReset        = "Run the command again after the limit resets."
	msgCheckAccess       = "Check your access on GitHub (for example, single sign-on authorization for an organization), then run the command again."
	msgGuardInterrupted  = "Interrupted before any repository was read or changed."
	msgGuardRejected     = "GitHub rejected the stored credential: it may have expired, or the RepOps app may have been revoked."
	msgRefreshNotSaved   = "GitHub renewed the stored credential, but the renewed credential could not be saved: %s. The previously stored credential is no longer valid."
	msgLacksRepo         = `insufficient permission: the stored credential lacks the "repo" permission, which RepOps needs to list repositories and change their visibility.`

	// msgDeletePermission is the FR-04 delete text (spec §4.6 step 1).
	msgDeletePermission = `Deleting a repository needs the "delete_repo" permission, which RepOps does not
have yet. RepOps will ask GitHub for "repo" and "delete_repo". "delete_repo" allows
RepOps to delete your repositories. Once granted, it stays granted until you
revoke the "RepOps" app at https://github.com/settings/applications.`
	msgUpgradeOpenURL = "To grant it, open %s in your browser,\n" +
		"signed in to GitHub as %s, and enter this code: %s"
	msgDeleteGranted = "Delete permission granted for %s."
	// msgUpgradeNotice is the FR-04 / D-028 notice after the upgrade.
	msgUpgradeNotice = `RepOps does not revoke the previous token. Tokens already issued stay valid ` +
		`until they expire or until you revoke the "RepOps" app at https://github.com/settings/applications.`
	msgDeletionNotStarted = "The deletion was not started and your stored credential was not changed."
	msgUpgradeRetry       = "To delete repositories, run the command again and approve the request on GitHub."
	msgMismatch           = "the GitHub account that authorized RepOps (%s) is not the connected account (%s). " + msgDeletionNotStarted
	msgMismatchRevoke     = `Account %s has now authorized RepOps with permission to delete repositories. ` + msgMismatchHowRevoke
	// msgMismatchOther: GitHub did not report "delete_repo" for the other
	// account, so the message does not claim it (QA-V25 i).
	msgMismatchOther     = `Account %s has now authorized RepOps on GitHub. ` + msgMismatchHowRevoke
	msgMismatchHowRevoke = `To revoke that, sign in to GitHub as %s and revoke the "RepOps" app at https://github.com/settings/applications.`
	msgMismatchRetry     = "To delete repositories, run the command again and authorize as %s."
	msgDeleteNotGiven    = `insufficient permission: GitHub did not grant the "delete_repo" permission. ` + msgDeletionNotStarted
	msgRepoNotGiven      = `insufficient permission: GitHub did not grant the "repo" permission. ` + msgDeletionNotStarted
)

// printFailure writes each line on stderr with the command prefix.
func printFailure(stderr io.Writer, name string, lines []string) {
	for _, line := range lines {
		fmt.Fprintln(stderr, "repops "+name+": "+line)
	}
}

// requireConnection runs the guard (FR-03) before any repository request of
// command name. On failure it prints the message on stderr and returns the
// error: the caller sends no repository request and exits with ExitFailure,
// except after auth.ErrInterrupted, whose exit code belongs to the calling
// UC (spec §12). A successful refresh is silent (S-9).
func requireConnection(ctx context.Context, deps Deps, name string, stderr io.Writer) (auth.Session, error) {
	s, err := auth.Guard(ctx, deps.Store, deps.Gateway)
	if err != nil {
		printFailure(stderr, name, guardFailure(err))
		return auth.Session{}, err
	}
	return s, nil
}

// guardFailure turns a Guard error into message lines. Like loginFailure, it
// prints only catalogue text, RepOps-built port error text and SafeText.
func guardFailure(err error) []string {
	var (
		unavailable *ports.UnavailableError
		refreshSave *auth.RefreshSaveError
		network     *ports.NetworkError
		rateLimit   *ports.RateLimitError
		restricted  *auth.AccessRestrictedError
		unexpected  *ports.UnexpectedError
	)
	switch {
	case errors.Is(err, auth.ErrInterrupted):
		return []string{msgGuardInterrupted}
	case errors.Is(err, auth.ErrNotConnected):
		return []string{msgGuardNotConnected, msgConnect}
	case errors.As(err, &refreshSave):
		// Before the keychain cases: RefreshSaveError unwraps to the store's
		// error, and the renewed-but-not-saved meaning must win (AC-15,
		// D-034(4), QA-V24).
		return []string{fmt.Sprintf(msgRefreshNotSaved, keychainWriteReason(refreshSave.Cause)), msgConnectAgain}
	case errors.Is(err, ports.ErrUnreadable):
		return []string{ports.ErrUnreadable.Error() + ".", msgConnectAgain}
	case errors.As(err, &unavailable):
		return []string{unavailable.Error() + ".", msgNoFiles}
	case errors.Is(err, ports.ErrAccessRefused):
		return []string{ports.ErrAccessRefused.Error() + ". Unlock it and run the command again."}
	case errors.Is(err, ports.ErrRejected):
		return []string{msgGuardRejected, msgConnectAgain}
	case errors.As(err, &network):
		return []string{network.Error() + ".", msgCheckNetwork}
	case errors.As(err, &rateLimit):
		return []string{rateLimit.Error() + ".", msgAfterReset}
	case errors.As(err, &restricted):
		return []string{restricted.Error() + ".", msgCheckAccess}
	case errors.As(err, &unexpected):
		return []string{unexpected.Error() + ".", msgRunAgain}
	default:
		// Another credential-store error while reading.
		return []string{"the system keychain could not be read.", msgRunAgain}
	}
}

// checkPermission is the pre-preview check (FR-33, spec §4.5). It returns
// ok=false after printing "insufficient permission" when "repo" is missing
// (the caller stops before the preview with ExitFailure); otherwise it
// returns whether a deletion first needs requestDeletePermission.
func checkPermission(s auth.Session, op auth.Operation, name string, stderr io.Writer) (auth.Permission, bool) {
	p, err := auth.CheckPermission(s, op)
	if err != nil {
		printFailure(stderr, name, []string{msgLacksRepo, msgConnectAgain})
		return 0, false
	}
	return p, true
}

// upgradeUI prints the upgrade progress on stdout (auth.UpgradeUI).
type upgradeUI struct{ out io.Writer }

func (u upgradeUI) DeletePermissionNotice() { fmt.Fprintf(u.out, "%s\n\n", msgDeletePermission) }

func (u upgradeUI) ShowDeviceCode(code ports.DeviceCode, connectedLogin string) {
	fmt.Fprintf(u.out, msgUpgradeOpenURL+"\n%s\n\n%s\n", code.VerificationURI, text.Sanitize(connectedLogin),
		code.UserCode, msgOnlyYourCodes, msgWaiting)
}

// requestDeletePermission runs the delete-permission upgrade (spec §4.6).
// On success ("granted") it prints the confirmation and the token-validity
// notice and returns the new session; the caller continues to its preview.
// Otherwise it prints the failure and returns the exit code: ExitCancelled
// when the user denied, abandoned or interrupted the request (D-039), else
// ExitFailure.
func requestDeletePermission(ctx context.Context, deps Deps, s auth.Session, name string,
	stdout, stderr io.Writer) (auth.Session, int, bool) {
	granted, err := auth.UpgradeDelete(ctx, deps.Store, deps.Gateway, s, upgradeUI{out: stdout})
	if err != nil {
		lines, code := upgradeFailure(err)
		printFailure(stderr, name, lines)
		return auth.Session{}, code, false
	}
	fmt.Fprintf(stdout, msgDeleteGranted+"\n%s\n", text.Sanitize(granted.Login), msgUpgradeNotice)
	return granted, ExitSuccess, true
}

// upgradeFailure turns an UpgradeDelete error into message lines and the
// exit code.
func upgradeFailure(err error) ([]string, int) {
	var (
		cancelled  *auth.CancelledError
		mismatch   *auth.AccountMismatchError
		save       *auth.SaveError
		network    *ports.NetworkError
		rateLimit  *ports.RateLimitError
		restricted *auth.AccessRestrictedError
		unexpected *ports.UnexpectedError
	)
	switch {
	case errors.As(err, &cancelled):
		switch {
		case errors.Is(err, ports.ErrDenied):
			return []string{ports.ErrDenied.Error() + ". " + msgDeletionNotStarted, msgUpgradeRetry}, ExitCancelled
		case errors.Is(err, ports.ErrExpired):
			return []string{"the code expired before you authorized RepOps. " + msgDeletionNotStarted, msgUpgradeRetry}, ExitCancelled
		default:
			return []string{"Interrupted. " + msgDeletionNotStarted}, ExitCancelled
		}
	case errors.As(err, &mismatch):
		other, connected := text.Sanitize(mismatch.Other).String(), text.Sanitize(mismatch.Connected).String()
		revoke := msgMismatchOther
		if mismatch.OtherGrantedDelete {
			revoke = msgMismatchRevoke
		}
		return []string{fmt.Sprintf(msgMismatch, other, connected), fmt.Sprintf(revoke, other, other),
			fmt.Sprintf(msgMismatchRetry, connected)}, ExitFailure
	case errors.Is(err, auth.ErrInsufficientPermission):
		return []string{msgRepoNotGiven, "To delete repositories, run the command again and approve all the requested access."}, ExitFailure
	case errors.Is(err, auth.ErrDeleteNotGranted):
		return []string{msgDeleteNotGiven, "To delete repositories, run the command again and approve all the requested access."}, ExitFailure
	case errors.As(err, &save):
		return []string{"the credential with delete permission could not be saved: " + keychainWriteReason(save.Cause) +
			". " + msgDeletionNotStarted, msgRunAgain}, ExitFailure
	case errors.Is(err, ports.ErrRejected):
		return []string{"GitHub rejected the new credential. " + msgDeletionNotStarted, msgRunAgain}, ExitFailure
	case errors.As(err, &network):
		return []string{network.Error() + ". " + msgDeletionNotStarted, msgCheckNetwork}, ExitFailure
	case errors.As(err, &rateLimit):
		return []string{rateLimit.Error() + ". " + msgDeletionNotStarted, msgAfterReset}, ExitFailure
	case errors.As(err, &restricted):
		return []string{restricted.Error() + ". " + msgDeletionNotStarted, msgCheckAccess}, ExitFailure
	case errors.As(err, &unexpected):
		return []string{unexpected.Error() + ". " + msgDeletionNotStarted, msgRunAgain}, ExitFailure
	default:
		return []string{"an unexpected error occurred. " + msgDeletionNotStarted, msgRunAgain}, ExitFailure
	}
}
