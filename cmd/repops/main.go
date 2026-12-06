// Command repops is the RepOps command-line tool.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/LorenaMuralha23/repops/internal/cli"
)

func main() {
	// The interrupt cancels ctx; commands decide what an interrupt means
	// (ADR-0002 item 6). Keeping the notification for the whole run means a
	// second Ctrl+C does not kill the process in the middle of a keychain write.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code) // the only os.Exit in RepOps (ADR-0008 item 2)
}
