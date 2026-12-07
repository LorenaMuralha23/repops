package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// Messages for logout (spec §4.7, §6). Kept together for the AC-30 review.
const (
	msgLoggedOut = "Logged out: the GitHub credential was removed from this computer."
	// msgNotConnected: "no ... was found" rather than "nothing to remove",
	// because the sweep may still remove stale entries (QA-V09, spec §6).
	msgNotConnected = "Not connected: no stored GitHub credential was found."
	// msgRevokeNotice is the FR-32 / D-028 token-validity notice.
	msgRevokeNotice = `RepOps cannot revoke tokens on GitHub. Tokens already issued stay valid until they expire ` +
		`or until you revoke the "RepOps" app at https://github.com/settings/applications.`
)

// runLogout implements "repops logout" (FR-32, S-12, S-13, S-14). It uses only
// the credential store, so it makes no network request.
func runLogout(deps Deps, stdout, stderr io.Writer) int {
	result, err := auth.Logout(deps.Store)
	if err != nil {
		fmt.Fprintf(stderr, "repops logout: the GitHub credential may still be stored: %s.\n%s\n",
			keychainReason(err), manualRemoval(deps.GOOS))
		return ExitFailure
	}
	switch result {
	case auth.NotConnected:
		fmt.Fprintln(stdout, msgNotConnected)
	default:
		fmt.Fprintln(stdout, msgLoggedOut)
	}
	fmt.Fprintln(stdout, msgRevokeNotice)
	return ExitSuccess
}

// keychainReason states which keychain failure happened, without raw detail.
func keychainReason(err error) string {
	var unavailable *ports.UnavailableError
	switch {
	case errors.As(err, &unavailable):
		return unavailable.Error()
	case errors.Is(err, ports.ErrAccessRefused):
		return ports.ErrAccessRefused.Error()
	default:
		return ports.ErrDeleteFailed.Error()
	}
}

// manualRemoval names the OS tool and the entry to remove by hand (S-14). The
// entry is service "repops", account "github.com" (D-041).
func manualRemoval(goos string) string {
	switch goos {
	case "windows":
		return `To remove it manually, open Credential Manager > Windows Credentials and remove the ` +
			`generic credential "repops:github.com", or run: cmdkey /delete:repops:github.com`
	case "darwin":
		return `To remove it manually, open Keychain Access and delete the items named "repops", ` +
			`or run: security delete-generic-password -s repops`
	default:
		return `To remove it manually, open your keyring manager (for example Seahorse or KWalletManager) ` +
			`and delete the items for service "repops", or run: secret-tool clear service repops`
	}
}
