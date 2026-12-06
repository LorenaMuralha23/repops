//go:build keychain && windows

package keychain

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// The entry is the generic credential "<service>:github.com", and the manual
// removal shown by "repops logout" on failure (cmdkey /delete:repops:github.com)
// works on it. cmdkey prints target names only, never credential values.
func TestRealKeychainWindowsTargetAndManualRemoval(t *testing.T) {
	s, service := realStore(t)
	if err := s.Save(ports.Credential{Login: "L", Access: ports.NewSecret("gho_fake_integration")}); err != nil {
		t.Fatal(err)
	}
	target := service + ":" + Account

	list, err := exec.Command("cmdkey", "/list").CombinedOutput()
	if err != nil {
		t.Fatalf("cmdkey /list failed: %v", err)
	}
	if !strings.Contains(string(list), "target="+target) {
		t.Fatalf("cmdkey /list does not show target %q", target)
	}

	if out, err := exec.Command("cmdkey", "/delete:"+target).CombinedOutput(); err != nil {
		t.Fatalf("cmdkey /delete:%s failed: %v\n%s", target, err, out)
	}
	if _, err := s.Load(); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Load() after manual removal = %v, want ErrNotFound", err)
	}
}
