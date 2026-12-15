package copier_test

import (
	"os"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
)

// Plan §5.1 guard 2: the constructor the shipped binary uses has the production
// settings, read through the environment it builds.
func TestNewHasProductionSettings(t *testing.T) {
	env, iso, err := gitcopy.New().Env(os.Environ(), true, "FAKE-SENTINEL-x")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(iso)
	cfg := map[string]string{}
	for i := 0; ; i++ {
		var k, v string
		for _, kv := range env {
			if strings.HasPrefix(kv, "GIT_CONFIG_KEY_"+itoa(i)+"=") {
				k = strings.SplitN(kv, "=", 2)[1]
			}
			if strings.HasPrefix(kv, "GIT_CONFIG_VALUE_"+itoa(i)+"=") {
				v = strings.SplitN(kv, "=", 2)[1]
			}
		}
		if k == "" {
			break
		}
		cfg[k] = v
	}
	if _, ok := cfg["http.https://github.com/.extraHeader"]; !ok {
		t.Errorf("the header is not scoped to https://github.com/: %v", cfg)
	}
	for _, k := range []string{"http.sslCAInfo", "http.schannelUseSSLCAInfo", "http.extraHeader"} {
		if _, ok := cfg[k]; ok {
			t.Errorf("production sets %s", k)
		}
	}
	if cfg["http.lowSpeedTime"] != "300" {
		t.Errorf("lowSpeedTime = %q", cfg["http.lowSpeedTime"])
	}
}

func itoa(i int) string { return string(rune('0' + i)) }
