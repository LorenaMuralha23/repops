//go:build !windows

package cli

import "errors"

// assignToOuterJob exists only for the Windows stand-in parent.
func assignToOuterJob() error { return errors.New("jobs exist on Windows only") }
