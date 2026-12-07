// Command repops is the RepOps command-line tool.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"

	"github.com/LorenaMuralha23/repops/internal/adapters/github"
	"github.com/LorenaMuralha23/repops/internal/adapters/keychain"
	"github.com/LorenaMuralha23/repops/internal/cli"
)

func main() {
	// The interrupt cancels ctx; commands decide what an interrupt means
	// (ADR-0002 item 6). Keeping the notification for the whole run means a
	// second Ctrl+C does not kill the process in the middle of a keychain write.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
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
	return cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, cli.Deps{Store: store, Gateway: github.New(), GOOS: runtime.GOOS})
}
