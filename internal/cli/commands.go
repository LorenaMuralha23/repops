package cli

import (
	"context"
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
Only enter codes that you started yourself in RepOps. Press Ctrl+C while
RepOps waits to cancel; nothing is saved.

If RepOps is already connected, it says so and changes nothing. To connect a
different account, run "repops logout" first.

The credential is stored only in the system keychain (Windows Credential
Manager, macOS Keychain, or a Linux Secret Service such as GNOME Keyring or
KWallet). RepOps never stores credentials in files.
`,
			run: func(ctx context.Context, stdout, stderr io.Writer) int {
				return runLogin(ctx, deps, stdout, stderr)
			},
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
