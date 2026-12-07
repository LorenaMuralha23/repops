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
		{
			name:    "list",
			summary: "List the repositories you own on GitHub",
			help: `List every repository you own on GitHub: public and private, forks and
archived ones included. Repositories of organizations, and repositories where
you are only a collaborator, are not listed.

RepOps reads every page from GitHub before showing anything. If any page
cannot be read, it shows an error and no list, because the list would be
incomplete. Nothing is changed on GitHub.

Each repository is one line: name, visibility, fork, archived, README at the
root of the default branch, date of the last push (in your local time zone)
and description. Repositories are sorted by name; the total follows after an
empty line.

Needs a connection with the "repo" permission (run "repops login").
`,
			run: func(ctx context.Context, stdout, stderr io.Writer) int {
				return runList(ctx, deps, stdout, stderr)
			},
		},
	}
}
