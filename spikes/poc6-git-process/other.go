//go:build !windows

// Command poc6-git-process is a Windows-only throwaway spike (Issue #14, step
// zero of the UC-05 plan).
package main

import "fmt"

func main() { fmt.Println("poc6-git-process runs on Windows only") }
