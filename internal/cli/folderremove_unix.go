//go:build unix

package cli

import "golang.org/x/sys/unix"

// removeFileOnly removes a file or a link, never a directory (unlink(2) refuses
// one), and never follows a link (UC-05 plan §3.5 check 4).
func removeFileOnly(path string) error { return unix.Unlink(path) }

// removeDirOnly removes an empty directory, never a file and never its content:
// rmdir(2) fails if anything appeared inside (QA-P5-1 item 3).
func removeDirOnly(path string) error { return unix.Rmdir(path) }
