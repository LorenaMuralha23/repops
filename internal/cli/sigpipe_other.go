//go:build !unix

package cli

// holdSIGPIPE does nothing where there is no SIGPIPE: a write to a closed pipe
// returns an error.
func holdSIGPIPE() (release func()) { return func() {} }
