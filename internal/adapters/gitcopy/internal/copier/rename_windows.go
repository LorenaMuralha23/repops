//go:build windows

package copier

import "golang.org/x/sys/windows"

// renameNoReplace moves from to to and never replaces anything: MoveFileEx
// without MOVEFILE_REPLACE_EXISTING refuses an existing file or folder and
// keeps its content. os.Rename is NOT used: it passes MOVEFILE_REPLACE_EXISTING
// and replaced a user's file in QA's experiment (plan §5.5 step 7, QA-P5-1).
func renameNoReplace(from, to string) error {
	f, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	t, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(f, t, 0)
}

// removeEmptyDir removes a directory and nothing else: RemoveDirectory fails
// on a file and on a directory that has any entry.
func removeEmptyDir(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.RemoveDirectory(p)
}
