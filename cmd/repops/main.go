// Command repops is the RepOps command-line tool.
package main

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
	"github.com/LorenaMuralha23/repops/internal/adapters/github"
	"github.com/LorenaMuralha23/repops/internal/adapters/keychain"
	"github.com/LorenaMuralha23/repops/internal/cli"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

func main() {
	// On Windows, every process RepOps starts ends with RepOps, a hard kill
	// included (D-069 (1)). Best effort: the error is not shown, because the
	// protection is an extra and its absence is a documented limitation
	// (UC-05 spec section 10).
	_ = cli.KillChildrenOnExit()

	// An interrupt (Ctrl+C, Ctrl+Break) or SIGTERM (kill on Linux and macOS;
	// a console close, logoff or shutdown on Windows) cancels ctx, for every
	// command (UC-03 plan §6.2, D-5); commands decide what an interrupt means
	// (ADR-0002 item 6). Keeping the notification for the whole run means a
	// second signal does not kill the process in the middle of a keychain
	// write or of the terminal restore.
	ctx, stop := cli.SignalContext(context.Background())
	code := run(ctx)
	stop()
	os.Exit(code) // the only os.Exit in RepOps (ADR-0008 item 2)
}

// run wires the production adapters (ADR-0002). Creating the keychain store
// does not touch the OS keychain, and creating the GitHub client makes no
// request; only the commands that need them do.
func run(ctx context.Context) int {
	store, err := keychain.New(keychain.Service)
	if err != nil {
		fmt.Fprintln(os.Stderr, "repops: internal error: the keychain store could not be set up.")
		return cli.ExitFailure
	}
	return cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, productionDeps(store))
}

// productionDeps is what the commands get. GOOS is the real system, which
// selects the form of the restore commands in the batch report (UC-06 plan §7.1).
// One GitHub client serves both interfaces of the GitHub port (ADR-0002 item 2,
// UC-04 plan §4.2): Gateway and Repositories are the same value. Likewise one
// production copier serves Copier and Git (UC-05 plan §5.1, §16). It is
// gitcopy.New() and nothing else: the test constructor (gitcopytest) is never
// imported here (D-6).
func productionDeps(store ports.CredentialStore) cli.Deps {
	c := github.New()
	g := gitcopy.New()
	return cli.Deps{Store: store, Gateway: c, Repositories: c, Copier: g, Git: g, GOOS: runtime.GOOS,
		Terminal: cli.OSTerminal()}
}
