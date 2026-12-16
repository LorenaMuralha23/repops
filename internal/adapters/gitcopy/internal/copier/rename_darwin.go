//go:build darwin

package copier

import "golang.org/x/sys/unix"

// renameNoReplace moves from to to and never replaces anything: renamex_np
// with RENAME_EXCL. A file system that does not support the flag makes the
// call fail, and the copy fails closed with the temporary folder reported.
func renameNoReplace(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}

// removeEmptyDir removes a directory and nothing else: rmdir(2) fails on a
// file and on a directory that has any entry.
func removeEmptyDir(path string) error { return unix.Rmdir(path) }
