package cli

import (
	"context"
	"fmt"
	"io"
)

// defaultCommands is the command table of the RepOps binary (D-041).
func defaultCommands(deps Deps) []command {
	return []command{
		{
			name:    "login",
			summary: "Connect RepOps to your GitHub account (stored in the system keychain)",
			help: `Connect RepOps to your GitHub account.

RepOps asks GitHub for the "repo" permission, which grants full access to all
your public and private repositories. It is needed to list repositories and to
change their visibility. Deleting a repository needs a separate permission,
which RepOps asks for only the first time you delete one.

You approve the access on GitHub's own page, using a code that RepOps shows.
Only enter codes that you started yourself in RepOps.

The credential is stored only in the system keychain (Windows Credential
Manager, macOS Keychain, or a Linux Secret Service such as GNOME Keyring or
KWallet). RepOps never stores credentials in files.
`,
			run: notImplemented("login"),
		},
		{
			name:    "logout",
			summary: "Remove the stored GitHub credential from this computer",
			help: `Remove the stored GitHub credential from this computer. Works offline.

RepOps cannot revoke tokens on GitHub. Tokens already issued stay valid until
they expire or until you revoke the "RepOps" app at
https://github.com/settings/applications.
`,
			run: func(_ context.Context, stdout, stderr io.Writer) int {
				return runLogout(deps, stdout, stderr)
			},
		},
	}
}

// notImplemented is the placeholder for commands whose behavior lands in later
// slices of Issue #9 (D-041). It fails visibly (exit 1, "could not start",
// ADR-0008) and never reports success. Removed when the command is implemented.
func notImplemented(name string) func(context.Context, io.Writer, io.Writer) int {
	return func(_ context.Context, _, stderr io.Writer) int {
		fmt.Fprintf(stderr, "repops %s: not implemented yet. RepOps is in development "+
			"(https://github.com/LorenaMuralha23/repops/issues/9); nothing was done.\n", name)
		return ExitFailure
	}
}
