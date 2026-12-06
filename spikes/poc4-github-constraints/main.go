// Command poc4 is the PoC-4 spike (GitHub constraints: archived repositories,
// renames and redirects, deletion, --mirror vs --bare size) for RepOps,
// Issue #8. Throwaway, non-production code. See README.md.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
)

func main() {
	gh, err := NewClient(defaultAuthBase, defaultAPIBase, clientID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitFailure)
	}
	git, _ := exec.LookPath("git") // only sizecheck needs git; it reports a missing git itself
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	app := &App{
		GH:      gh,
		Store:   KeyringStore{Service: keyringService, Account: keyringAccount},
		Clock:   realClock(),
		Out:     os.Stdout,
		Err:     os.Stderr,
		Git:     git,
		BaseEnv: os.Environ(), // filtered by the allowlist in gitenv.go; never printed
	}
	code := app.Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
