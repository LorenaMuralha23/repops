//go:build windows

// Command poc5-windows-console is a throwaway spike (Issue #13, step zero of the
// UC-04 plan). The parent starts one child per scenario in its own console
// (CREATE_NEW_CONSOLE). Each child injects key events into its own console input
// with WriteConsoleInput, runs os.Stdin reads and writes plain-text observations to
// a result file. No network, no credentials, no repository access.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

var scenarios = []string{"q1", "q2a", "q2b", "q2c", "q3", "q4a", "q4b", "q5a", "q5b", "q6"}

func main() {
	if len(os.Args) >= 4 && os.Args[1] == "child" {
		runChild(os.Args[2], os.Args[3])
		return
	}
	runParent()
}

func runParent() {
	dir, err := os.MkdirTemp("", "poc5-")
	if err != nil {
		fmt.Println("tempdir:", err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)
	fmt.Printf("go=%s windows(parent)=%s\n", runtime.Version(), windowsVersion())
	exe, _ := os.Executable()
	for _, name := range scenarios {
		out := dir + string(os.PathSeparator) + name + ".txt"
		cmd := exec.Command(exe, "child", name, out, os.Getenv("POC5_CTRLC"))
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000010} // CREATE_NEW_CONSOLE
		if err := cmd.Start(); err != nil {
			fmt.Println(name, "start:", err)
			continue
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(40 * time.Second):
			_ = cmd.Process.Kill()
			<-done
			fmt.Println(name, "KILLED by parent after 40s")
		}
		b, _ := os.ReadFile(out)
		fmt.Printf("---- %s ----\n%s", name, b)
	}
}
