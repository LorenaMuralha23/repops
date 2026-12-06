// Command poc3 is the PoC-3 spike (local copy via isolated system git) for
// RepOps, Issue #8. Throwaway, non-production code. See README.md.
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
	git, err := exec.LookPath("git")
	if err != nil {
		fmt.Fprintln(os.Stderr, "git was not found on PATH. Install git 2.32 or newer.")
		os.Exit(exitFailure)
	}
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
