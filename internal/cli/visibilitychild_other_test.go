//go:build !windows

package cli

// clearInheritedCtrlCIgnore has nothing to clear outside Windows: SIGINT and
// SIGTERM reach the child through SignalContext.
func clearInheritedCtrlCIgnore() error { return nil }
