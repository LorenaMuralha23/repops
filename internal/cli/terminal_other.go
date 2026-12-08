//go:build !windows && !linux && !android && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd

package cli

import "os"

// discardInput is a no-op where RepOps has no discard (S-11 is best effort;
// the build stays green on other systems).
func discardInput(*os.File) {}
