package gitcopytest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain lets a copy of the test binary named "standin-backend" stand in for
// git-http-backend: it writes its environment next to itself and answers with a
// minimal CGI response, so a test can see what a server-side process receives.
func TestMain(m *testing.M) {
	if exe, err := os.Executable(); err == nil &&
		strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), ".exe") == "standin-backend" {
		_ = os.WriteFile(filepath.Join(filepath.Dir(exe), "env.txt"), []byte(strings.Join(os.Environ(), "\n")), 0o600)
		fmt.Print("Status: 200 OK\r\nContent-Type: text/plain\r\n\r\nok")
		os.Exit(0)
	}
	os.Exit(m.Run())
}
