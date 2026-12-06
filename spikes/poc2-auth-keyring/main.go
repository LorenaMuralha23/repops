// Command poc2 is the PoC-2 spike (Auth + Keychain) for RepOps, Issue #8.
// Throwaway, non-production code. See README.md.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
)

func main() {
	gh, err := NewClient(defaultAuthBase, defaultAPIBase, clientID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitFailure)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	app := &App{
		GH:    gh,
		Store: KeyringStore{Service: keyringService, Account: keyringAccount},
		Clock: realClock(),
		Out:   os.Stdout,
		Err:   os.Stderr,
	}
	code := app.Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
