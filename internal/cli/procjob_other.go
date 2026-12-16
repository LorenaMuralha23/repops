//go:build !windows

package cli

// KillChildrenOnExit does nothing off Windows: the git copier ends its own
// process group, and Linux also sets Pdeathsig (plan §5.4). A SIGKILL of RepOps
// still leaves its git children on Unix (spec section 10).
func KillChildrenOnExit() error { return nil }
