//go:build linux

package copier

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// renameNoReplace moves from to to and never replaces anything: renameat2 with
// RENAME_NOREPLACE. Only when the file system does not support the flag
// (EINVAL, ENOSYS) it falls back to rename(2), which refuses an existing file
// (ENOTDIR) or a non-empty directory (ENOTEMPTY). Accepted risk of the
// fallback only: a same-user process that creates an EMPTY directory at the
// target between the caller's re-check and the call has it replaced; nothing
// with content can be replaced (plan §5.5 step 7).
func renameNoReplace(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
		return os.Rename(from, to)
	}
	return err
}

// removeEmptyDir removes a directory and nothing else: rmdir(2) fails on a
// file and on a directory that has any entry.
func removeEmptyDir(path string) error { return unix.Rmdir(path) }
