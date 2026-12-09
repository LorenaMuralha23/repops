//go:build !windows

package cli

import "os/exec"

// cmdCommand is never reached: the cmd test skips itself off Windows.
func cmdCommand(string) *exec.Cmd { return nil }
