//go:build !windows && !linux && !darwin

package copier

import (
	"os"
	"syscall"
)

// renameNoReplace is os.Rename on systems without a no-replace rename that
// this build knows: rename(2) refuses an existing file and a non-empty
// directory, and replaces an empty one (the accepted risk of plan §5.5 step 7).
func renameNoReplace(from, to string) error { return os.Rename(from, to) }

// removeEmptyDir removes a directory and nothing else.
func removeEmptyDir(path string) error { return syscall.Rmdir(path) }
