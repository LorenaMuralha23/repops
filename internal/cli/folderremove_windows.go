package cli

import "golang.org/x/sys/windows"

// removeFileOnly removes a file, never a directory: DeleteFile refuses a
// directory, so a check file that was swapped for a folder is not touched
// (UC-05 plan §3.5 check 4).
func removeFileOnly(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.DeleteFile(p)
}

// removeDirOnly removes an empty directory, never a file and never its content:
// RemoveDirectory fails if anything appeared inside (QA-P5-1 item 3).
func removeDirOnly(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.RemoveDirectory(p)
}
