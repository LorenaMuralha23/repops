package copier

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMain lets a copy of the test binary stand in for another program (see
// MakeStandin): its file name says which. The copies run with the isolated
// environment of the runner, so they read their script from the files next to
// them, not from the environment.
//
//	standin-git      prints "stdout" to standard output and "stderr" to standard
//	                 error, then sleeps the seconds in "sleep" (if the file exists) and exits with
//	                 the number in "exit" (default 0)
//	                 per command (clone, ls-remote, for-each-ref, version): stdout-<command>,
//	                 stderr-<command>, exit-<command> replace the generic files
//	                 with a file "spawn" it first starts a grandchild that sleeps 60 s
//	git-remote-https, standin-askpass
//	                 write the file "called" next to the program and exit 1
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "standin-child" {
		time.Sleep(60 * time.Second) // a grandchild that outlives its parent
		os.Exit(0)
	}
	exe, err := os.Executable()
	if err == nil {
		base := strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), ".exe")
		dir := filepath.Dir(exe)
		switch base {
		case "standin-git":
			// The command (the first argument that is not --git-dir=...) can
			// have its own script: stdout-<command>, stderr-<command>,
			// exit-<command> win over the generic files.
			key := ""
			for _, a := range os.Args[1:] {
				if !strings.HasPrefix(a, "--git-dir=") {
					key = strings.TrimPrefix(a, "--")
					break
				}
			}
			pick := func(name string) string {
				if _, err := os.Stat(filepath.Join(dir, name+"-"+key)); err == nil {
					return name + "-" + key
				}
				return name
			}
			out, _ := os.ReadFile(filepath.Join(dir, pick("stdout")))
			errb, _ := os.ReadFile(filepath.Join(dir, pick("stderr")))
			fmt.Fprint(os.Stdout, string(out))
			fmt.Fprint(os.Stderr, string(errb))
			if _, err := os.Stat(filepath.Join(dir, "spawn")); err == nil {
				// Leave a grandchild behind in this process's job and working folder.
				child := exec.Command(exe, "standin-child")
				_ = child.Start()
			}
			if b, err := os.ReadFile(filepath.Join(dir, pick("sleep"))); err == nil {
				secs, _ := strconv.Atoi(strings.TrimSpace(string(b)))
				time.Sleep(time.Duration(secs) * time.Second)
			}
			code := 0
			if b, err := os.ReadFile(filepath.Join(dir, pick("exit"))); err == nil {
				code, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			}
			os.Exit(code)
		case "git-remote-https", "standin-askpass":
			_ = os.WriteFile(filepath.Join(dir, "called"), []byte(strings.Join(os.Args, " ")), 0o600)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}
