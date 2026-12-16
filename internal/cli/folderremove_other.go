//go:build !windows && !unix

package cli

import (
	"errors"
	"os"
)

// Systems without a file-only or directory-only removal call in x/sys: the
// type is checked first with Lstat, then os.Remove is used. RepOps supports
// Windows, Linux and macOS (ADR-0006); this only keeps the package building.

func removeFileOnly(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return errors.New("is a directory")
	}
	return os.Remove(path)
}

func removeDirOnly(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New("not a directory")
	}
	return os.Remove(path)
}
