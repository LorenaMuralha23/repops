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
		// The production table passes the zero test configuration: no
		// runner test hook is set outside _test.go files (QA-P3-15).
		selectCommand(deps, viewTestConfig{}),
		visibilityCommand(deps, visibilityTestConfig{}),
		deleteCommand(deps, deleteTestConfig{}),
	}
}

// deleteCommand is "repops delete" (UC-05, D-1). Tests build it with test hooks;
// defaultCommands always passes the zero configuration.
func deleteCommand(deps Deps, cfg deleteTestConfig) command {
	return command{
		name:    "delete",
		summary: "Delete selected repositories, optionally keeping a local copy",
		help: `Delete repositories you own on GitHub, in bulk, optionally keeping a local copy
of each first.

RepOps reads the complete list from GitHub, as "repops list" does, and you
choose repositories as in "repops select". Then RepOps asks whether to keep a
local copy: type copy to keep one, or nocopy to delete without one. There is
no default. With copy it also asks for a destination folder (a relative path is
resolved against the current folder, and a missing last level is created by the
copy), checks that the folder can be used and that git 2.32 or later is
installed, and keeps each repository as a bare clone of its git data (branches
and tags only: not issues, pull requests, releases, wiki, settings, Git LFS
object contents or submodule contents) in <folder>/<name>. A repository is
deleted only after its copy is verified; if its copy fails, it is not deleted.

Deleting needs the "delete_repo" permission in addition to "repo". The first
time you delete, RepOps asks for it with a device code, before the list; it
stays granted until you revoke the "RepOps" app at
https://github.com/settings/applications.

Before anything is deleted, RepOps shows a preview with every selected
repository, the warnings (deleting a private repository also deletes its forks)
and asks you to type the number of repositories to delete. This action is
permanent and cannot be undone by RepOps. Any other answer, Ctrl+C or end of
input cancels, and nothing is changed or created. At the copy choice a mistyped
answer is asked again, and an empty answer, Ctrl+C or end of input cancels.

After you confirm, RepOps checks each repository again just before deleting
it, processes them one at a time, about one per second, never retrying a
deletion, shows one line of progress per repository and ends with a report
(with the path of each copy and the commands to restore it). Press Ctrl+C to
stop: no new repository is started, and a request already sent is finished and
reported.

Needs an interactive terminal (Windows Terminal, PowerShell, cmd or another
terminal) and a connection with the "repo" permission (run "repops login").
`,
		run: func(ctx context.Context, stdout, stderr io.Writer) int {
			return runDelete(ctx, deps, cfg, stdout, stderr)
		},
	}
}

// visibilityCommand is "repops visibility" (UC-04, D-1). Tests build it with
// test hooks; defaultCommands always passes the zero configuration.
func visibilityCommand(deps Deps, cfg visibilityTestConfig) command {
	return command{
		name:    "visibility",
		summary: "Make selected repositories public or private",
		help: `Change the visibility of repositories you own, to public or to private.

RepOps reads the complete list from GitHub, as "repops list" does, and you
choose repositories as in "repops select". Then RepOps asks whether to make
them public or private and shows a preview: the repositories it will change,
the ones it will skip with the reason (already in the target, forks, archived),
and warnings about the consequences. Nothing is changed until you confirm.

To confirm making repositories public, type the number of repositories that
will change. To confirm making them private, type y or yes. At this
confirmation any other answer, Ctrl+C or end of input cancels, and nothing is
changed. When asked public or private, a mistyped answer is asked again, and
an empty answer, Ctrl+C or end of input cancels. If no selected repository can
be changed, RepOps says so and asks nothing.

After you confirm, RepOps changes the repositories one at a time, about one
per second, checks each one again just before changing it, shows one line of
progress per repository, and ends with a report. Press Ctrl+C to stop: no new
repository is started, and a change already sent is finished and reported.

Making a repository public cannot be undone: forks, clones and caches made
while it was public stay. Needs an interactive terminal (Windows Terminal,
PowerShell, cmd or another terminal) and a connection with the "repo"
permission (run "repops login"). It never asks for the permission to delete.
`,
		run: func(ctx context.Context, stdout, stderr io.Writer) int {
			return runVisibility(ctx, deps, cfg, stdout, stderr)
		},
	}
}

// selectCommand is "repops select" (UC-03, D-4). Tests build it with runner
// test hooks; defaultCommands always passes the zero configuration.
func selectCommand(deps Deps, cfg viewTestConfig) command {
	return command{
		name:    "select",
		summary: "Choose repositories interactively and print their names",
		help: `Choose repositories you own from an interactive list and print the names you
selected. Nothing is changed on GitHub.

RepOps first reads the complete list from GitHub, as "repops list" does. Then:
type to filter by name, Up/Down/PgUp/PgDn/Home/End to move, Space to select
or unselect, Enter to continue, Esc to clear the filter or cancel, Ctrl+C to
cancel. Nothing is selected at the start.

Needs an interactive terminal (Windows Terminal, PowerShell, cmd or another
terminal) and a connection with the "repo" permission (run "repops login").
`,
		run: func(ctx context.Context, stdout, stderr io.Writer) int {
			return runSelect(ctx, deps, cfg, stdout, stderr)
		},
	}
}
