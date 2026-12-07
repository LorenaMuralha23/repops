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

// Messages for login (spec §4.1-4.3, §6). Kept together for the AC-30
// review. GitHub-provided values (login, user code, URL, GitHub's messages)
// are inserted only as text.SafeText (NFR-08, S-17).
const (
	// msgPermission is the FR-04 connect text (D-039: shown, no prompt).
	msgPermission = `RepOps will ask GitHub for the "repo" permission. It grants full access to all
your public and private repositories. RepOps needs it to list your repositories
and to change their visibility. Deleting a repository needs a separate
permission, which RepOps asks for only the first time you delete one.`
	msgOpenURL = "To authorize RepOps, open %s in your browser,\n" +
		"signed in to the GitHub account you want to connect, and enter this code: %s"
	msgOnlyYourCodes    = "Only enter codes that you started yourself in RepOps."
	msgWaiting          = "Waiting for authorization on GitHub (press Ctrl+C to cancel)..."
	msgConnected        = "Connected to GitHub as %s."
	msgReconnected      = "Now connected to GitHub as %s (was %s)."
	msgAlready          = `Already connected to GitHub as %s. To connect a different account, run "repops logout" first.`
	msgStoredRejected   = "GitHub rejected the stored credential for %s. Connecting again."
	msgStoredLacksRepo  = `The stored credential for %s lacks the required "repo" permission. Connecting again.`
	msgStoredUnreadable = "The stored credential is unreadable. Connecting again."
	// D-045 (AC-61): the refresh and its write succeeded, then validation
	// failed.
	msgRenewedRejected    = "RepOps renewed and saved the stored credential for %s, but GitHub then rejected it. Connecting again."
	msgRenewedUnconfirmed = "RepOps renewed and saved the stored credential, but the later validation failed: %s; its validity could not be confirmed."

	msgNothingSaved    = "Nothing was saved."
	msgStoredKept      = "Your stored credential was not changed."
	msgStoredRenewed   = "Your stored credential was renewed and is otherwise unchanged."
	msgAuthorizedHint  = "If you already authorized RepOps on GitHub, connect again; no credential was saved."
	msgTryAgain        = `Run "repops login" to try again.`
	msgAuthAgain       = `Run "repops login" to authenticate again.`
	msgLoginAfterReset = `Run "repops login" again after the limit resets.`
	msgLoginAccess     = `Check your access on GitHub (for example, single sign-on authorization for an organization), then run "repops login" again.`
	msgNoFiles         = "RepOps never stores credentials in files; it uses only the system keychain, so it cannot work without one."
)

// loginUI prints connect progress on stdout (auth.ConnectUI).
type loginUI struct{ out io.Writer }

func (u loginUI) Reconnecting(reason auth.ReconnectReason, storedLogin string) {
	login := text.Sanitize(storedLogin)
	switch reason {
	case auth.StoredRejected:
		fmt.Fprintf(u.out, msgStoredRejected+"\n", login)
	case auth.StoredRenewedRejected:
		fmt.Fprintf(u.out, msgRenewedRejected+"\n", login)
	case auth.StoredLacksRepo:
		fmt.Fprintf(u.out, msgStoredLacksRepo+"\n", login)
	default:
		fmt.Fprintln(u.out, msgStoredUnreadable)
	}
}

func (u loginUI) PermissionNotice() { fmt.Fprintf(u.out, "%s\n\n", msgPermission) }

func (u loginUI) ShowDeviceCode(code ports.DeviceCode) {
	fmt.Fprintf(u.out, msgOpenURL+"\n%s\n\n%s\n", code.VerificationURI, code.UserCode, msgOnlyYourCodes, msgWaiting)
}

// runLogin implements "repops login" (UC-01 connect). Exit 0 on every
// success outcome, 1 on every failure including an interrupt (spec §5,
// D-039).
func runLogin(ctx context.Context, deps Deps, stdout, stderr io.Writer) int {
	res, err := auth.Connect(ctx, deps.Store, deps.Gateway, loginUI{out: stdout})
	if err != nil {
		for _, line := range loginFailure(err) {
			fmt.Fprintln(stderr, "repops login: "+line)
		}
		return ExitFailure
	}
	login := text.Sanitize(res.Login)
	switch res.Outcome {
	case auth.AlreadyConnected:
		fmt.Fprintf(stdout, msgAlready+"\n", login)
	case auth.Reconnected:
		fmt.Fprintf(stdout, msgReconnected+"\n", login, text.Sanitize(res.PreviousLogin))
	default:
		fmt.Fprintf(stdout, msgConnected+"\n", login)
	}
	return ExitSuccess
}

// loginFailure turns a Connect error into message lines. Every value it
// prints is either catalogue text, a port error text (built by RepOps from
// sanitized parts) or text.SafeText; an unknown error is never printed raw.
func loginFailure(err error) []string {
	var ce *auth.ConnectError
	stage := auth.Stage(0)
	if errors.As(err, &ce) {
		stage = ce.Stage
	}
	// What happened to the stored entry. The S-7 hint, when shown, is the
	// only statement that nothing was saved (QA-V20).
	outcome := msgNothingSaved
	if stage == auth.StageStoredValidation {
		outcome = msgStoredKept
		if ce.StoredRenewed {
			outcome = msgStoredRenewed
		}
	}
	var (
		unavailable *ports.UnavailableError
		save        *auth.SaveError
		refreshSave *auth.RefreshSaveError
		network     *ports.NetworkError
		rateLimit   *ports.RateLimitError
		restricted  *auth.AccessRestrictedError
		unexpected  *ports.UnexpectedError
	)
	switch {
	case errors.Is(err, auth.ErrInterrupted):
		return []string{"Interrupted. " + outcome}
	case errors.As(err, &refreshSave):
		return []string{fmt.Sprintf(msgRefreshNotSaved, keychainWriteReason(refreshSave.Cause)), msgAuthAgain} // AC-60
	case errors.As(err, &save):
		return []string{"the credential could not be saved: " + keychainWriteReason(save.Cause) + ". Nothing was stored.", msgTryAgain}
	case errors.As(err, &unavailable):
		return []string{unavailable.Error() + ".", msgNoFiles}
	case errors.Is(err, ports.ErrAccessRefused):
		return []string{ports.ErrAccessRefused.Error() + ". Unlock it and run \"repops login\" again."}
	case stage == auth.StageKeychain:
		return []string{"the system keychain could not be read.", msgTryAgain}
	case errors.Is(err, ports.ErrDenied):
		return []string{ports.ErrDenied.Error() + ". " + msgNothingSaved, msgTryAgain}
	case errors.Is(err, ports.ErrExpired):
		return []string{"the code expired before you authorized RepOps. " + msgNothingSaved,
			`Run "repops login" to get a new code.`}
	case errors.Is(err, ports.ErrRejected):
		return []string{ports.ErrRejected.Error() + ". " + msgNothingSaved, msgTryAgain}
	case errors.Is(err, auth.ErrInsufficientPermission):
		return []string{`insufficient permission: GitHub did not grant the "repo" permission. ` + msgNothingSaved,
			`Run "repops login" again and approve the requested access.`}
	case errors.As(err, &restricted):
		return []string{restricted.Error() + ". " + outcome, msgLoginAccess}
	case ce != nil && ce.StoredRenewed && (errors.As(err, &network) || errors.As(err, &unexpected)):
		// AC-61: validity could not be confirmed after a stored renewal.
		return []string{fmt.Sprintf(msgRenewedUnconfirmed, err.Error()), msgStoredRenewed, msgTryAgain}
	case errors.As(err, &network):
		return withHint(stage, network.Error(), outcome, msgTryAgain)
	case errors.As(err, &rateLimit):
		return withHint(stage, rateLimit.Error(), outcome, msgLoginAfterReset)
	case errors.As(err, &unexpected):
		return []string{unexpected.Error() + ". " + outcome, msgTryAgain}
	default:
		return []string{"an unexpected error occurred. " + outcome, msgTryAgain}
	}
}

// withHint ends a network or rate-limit message. When the user may already
// have authorized, the S-7 hint replaces both the outcome and the next step,
// so "no credential was saved" is said once (QA-V20).
func withHint(stage auth.Stage, failure, outcome, next string) []string {
	if stage.MayHaveAuthorized() {
		return []string{failure + ".", msgAuthorizedHint}
	}
	return []string{failure + ". " + outcome, next}
}

// keychainWriteReason names a failed write without raw detail.
func keychainWriteReason(err error) string {
	var unavailable *ports.UnavailableError
	switch {
	case errors.As(err, &unavailable):
		return unavailable.Error()
	case errors.Is(err, ports.ErrAccessRefused):
		return ports.ErrAccessRefused.Error()
	default:
		return "the system keychain reported an error"
	}
}
