package copier

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

// configOf returns the GIT_CONFIG_KEY_n / VALUE_n pairs in order.
func configOf(t *testing.T, env []string) [][2]string {
	t.Helper()
	m := envMap(env)
	n := 0
	if m["GIT_CONFIG_COUNT"] != "" {
		for _, c := range m["GIT_CONFIG_COUNT"] {
			n = n*10 + int(c-'0')
		}
	}
	var out [][2]string
	for i := 0; i < n; i++ {
		k, ok := m["GIT_CONFIG_KEY_"+string(rune('0'+i))]
		if !ok {
			t.Fatalf("missing GIT_CONFIG_KEY_%d", i)
		}
		out = append(out, [2]string{k, m["GIT_CONFIG_VALUE_"+string(rune('0'+i))]})
	}
	return out
}

func cfgValue(cfg [][2]string, key string) (string, bool) {
	for _, kv := range cfg {
		if kv[0] == key {
			return kv[1], true
		}
	}
	return "", false
}

func TestEnvDropsEverythingButTheAllowlist(t *testing.T) {
	c := newTestCopier("linux")
	iso, err := newIsolation()
	if err != nil {
		t.Fatal(err)
	}
	defer iso.remove()
	inherited := []string{
		"PATH=/usr/bin", "HOME=/home/someone", "LANG=de_DE.UTF-8", "LC_ALL=de_DE", "LANGUAGE=de",
		"GIT_CONFIG_PARAMETERS='x'", "GIT_TRACE=/tmp/t", "GIT_TRACE_CURL=1", "GIT_CURL_VERBOSE=1", "GIT_ASKPASS=/x", "SSH_ASKPASS=/y",
		"GIT_EXEC_PATH=/fake", "GIT_TEMPLATE_DIR=/t", "GIT_SSL_NO_VERIFY=1", "GIT_DIR=/d", "GIT_CONFIG_GLOBAL=/g", "GIT_CONFIG_COUNT=9",
		"GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=X-Evil: 1", "GIT_CONFIG_SYSTEM=/s", "XDG_CONFIG_HOME=/x",
		"GCM_INTERACTIVE=always", "GIT_TERMINAL_PROMPT=1", "GIT_ALLOW_PROTOCOL=file", "GIT_CEILING_DIRECTORIES=/",
		"AWS_SECRET_ACCESS_KEY=unrelated", "https_proxy=http://p:1", "HTTP_PROXY=http://p:2", "no_proxy=x", "ALL_PROXY=socks5://p:3",
	}
	env := c.gitEnv(inherited, iso, false, "")
	m := envMap(env)
	for k := range m {
		if strings.HasPrefix(k, "GIT_") && k != "GIT_CONFIG_NOSYSTEM" && k != "GIT_CONFIG_GLOBAL" && k != "GIT_CONFIG_COUNT" &&
			!strings.HasPrefix(k, "GIT_CONFIG_KEY_") && !strings.HasPrefix(k, "GIT_CONFIG_VALUE_") &&
			k != "GIT_CEILING_DIRECTORIES" && k != "GIT_ALLOW_PROTOCOL" && k != "GIT_TERMINAL_PROMPT" {
			t.Errorf("unexpected variable %s", k)
		}
	}
	for _, k := range []string{"AWS_SECRET_ACCESS_KEY", "SSH_ASKPASS", "LANG"} {
		if _, ok := m[k]; ok {
			t.Errorf("%s was inherited", k)
		}
	}
	// A unit test that production keeps the proxy variables (QA-P5-14).
	for k, v := range map[string]string{"https_proxy": "http://p:1", "HTTP_PROXY": "http://p:2", "no_proxy": "x", "ALL_PROXY": "socks5://p:3"} {
		if m[k] != v {
			t.Errorf("proxy variable %s = %q, want %q", k, m[k], v)
		}
	}
	want := map[string]string{
		"LC_ALL": "C", "LANGUAGE": "", "HOME": iso.home(), "XDG_CONFIG_HOME": iso.xdg(), "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_CONFIG_GLOBAL": iso.global(), "GIT_CEILING_DIRECTORIES": iso.dir, "GIT_ALLOW_PROTOCOL": "https",
		"GIT_TERMINAL_PROMPT": "0", "GCM_INTERACTIVE": "never",
	}
	// The hostile values must lose: the later entry wins for the process.
	last := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		last[k] = v
	}
	for k, v := range want {
		if last[k] != v {
			t.Errorf("%s = %q, want %q", k, last[k], v)
		}
	}
	// The hostile GIT_CONFIG_* entries inherited from the parent are gone: only ours remain.
	cfg := configOf(t, env)
	if _, ok := cfgValue(cfg, "http.extraHeader"); ok {
		t.Error("an unscoped http.extraHeader exists")
	}
	// The isolation folder layout of plan §5.3.
	for _, p := range []string{iso.global(), iso.home(), iso.xdg(), iso.work()} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("isolation: %v", err)
		}
	}
	if fi, _ := os.Stat(iso.global()); fi == nil || fi.Size() != 0 {
		t.Error("the global config file must be empty")
	}
	if es, _ := os.ReadDir(iso.work()); len(es) != 0 {
		t.Error("the working folder must be empty")
	}
}

func TestEnvConfigSettings(t *testing.T) {
	const tok = "FAKE-SENTINEL-abc123"
	iso, _ := newIsolation()
	defer iso.remove()

	// Production, network command.
	c := newTestCopier("windows")
	c.opts = Production()
	cfg := configOf(t, c.gitEnv(nil, iso, true, tok))
	wantKeys := []string{"credential.helper", "core.askPass", "http.followRedirects", "core.longpaths", "http.sslBackend",
		"http.lowSpeedLimit", "http.lowSpeedTime", "http.https://github.com/.extraHeader"}
	if len(cfg) != len(wantKeys) {
		t.Fatalf("settings = %v", cfg)
	}
	for i, k := range wantKeys {
		if cfg[i][0] != k {
			t.Errorf("setting %d = %q, want %q (order matters)", i, cfg[i][0], k)
		}
	}
	for k, v := range map[string]string{"credential.helper": "", "core.askPass": "", "http.followRedirects": "false",
		"core.longpaths": "true", "http.sslBackend": "schannel", "http.lowSpeedLimit": "1", "http.lowSpeedTime": "300"} {
		if got, _ := cfgValue(cfg, k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	header, _ := cfgValue(cfg, "http.https://github.com/.extraHeader")
	if header != basicHeader(tok) || !strings.HasPrefix(header, "Authorization: Basic ") {
		t.Errorf("header = %q", header)
	}
	for _, k := range []string{"http.sslCAInfo", "http.schannelUseSSLCAInfo", "http.schannelCheckRevoke", "http.extraHeader",
		"safe.directory", "fetch.fsckObjects", "transfer.fsckObjects"} {
		if _, ok := cfgValue(cfg, k); ok {
			t.Errorf("production sets %s", k)
		}
	}

	// A local command: no token, no stall settings.
	cfg = configOf(t, c.gitEnv(nil, iso, false, tok))
	for _, kv := range cfg {
		if strings.Contains(kv[0], "extraHeader") || strings.Contains(kv[1], tok) || strings.HasPrefix(kv[0], "http.lowSpeed") {
			t.Errorf("local command carries %v", kv)
		}
	}

	// Non-Windows: no Windows settings.
	c = newTestCopier("linux")
	cfg = configOf(t, c.gitEnv(nil, iso, true, tok))
	for _, k := range []string{"core.longpaths", "http.sslBackend", "http.schannelUseSSLCAInfo"} {
		if _, ok := cfgValue(cfg, k); ok {
			t.Errorf("linux sets %s", k)
		}
	}

	// Tests only: a CA file and a short stall time.
	c = newTestCopier("windows")
	c.opts = Options{ScopeBase: "https://127.0.0.1:4443/", CAFile: "ca.pem", LowSpeedTime: 7 * time.Second}
	cfg = configOf(t, c.gitEnv(nil, iso, true, tok))
	if v, _ := cfgValue(cfg, "http.sslCAInfo"); v != "ca.pem" {
		t.Error("CA file missing")
	}
	if v, _ := cfgValue(cfg, "http.schannelUseSSLCAInfo"); v != "true" {
		t.Error("schannelUseSSLCAInfo missing")
	}
	if v, _ := cfgValue(cfg, "http.lowSpeedTime"); v != "7" {
		t.Errorf("lowSpeedTime = %q", v)
	}
	if _, ok := cfgValue(cfg, "http.https://127.0.0.1:4443/.extraHeader"); !ok {
		t.Error("scoped header must follow ScopeBase")
	}
	if _, ok := cfgValue(cfg, "http.schannelCheckRevoke"); ok {
		t.Error("schannelCheckRevoke must not be set (ADR-0006 outcome (d))")
	}
}

// The production constructor test (plan §5.1 guard 2).
func TestProductionOptions(t *testing.T) {
	p := Production()
	if p.ScopeBase != "https://github.com/" || p.CAFile != "" || p.OnStart != nil || p.CancelDelay != 0 || p.LowSpeedTime != 300*time.Second {
		t.Fatalf("Production() = %+v", p)
	}
	c := New(Production())
	if c.opts.ScopeBase != p.ScopeBase || c.opts.CAFile != "" || c.opts.LowSpeedTime != p.LowSpeedTime {
		t.Fatalf("copier options = %+v", c.opts)
	}
	// A zero Options takes the production host, never an unscoped or empty one.
	z := New(Options{})
	if z.opts.ScopeBase != "https://github.com/" || z.opts.LowSpeedTime != 300*time.Second {
		t.Fatalf("zero options = %+v", z.opts)
	}
	iso, _ := newIsolation()
	defer iso.remove()
	cfg := configOf(t, c.gitEnv(nil, iso, true, "FAKE"))
	if _, ok := cfgValue(cfg, "http.https://github.com/.extraHeader"); !ok {
		t.Error("the production header must be scoped to https://github.com/")
	}
	for _, k := range []string{"http.sslCAInfo", "http.schannelUseSSLCAInfo", "http.extraHeader"} {
		if _, ok := cfgValue(cfg, k); ok {
			t.Errorf("production sets %s", k)
		}
	}
	if v, _ := cfgValue(cfg, "http.lowSpeedTime"); v != "300" {
		t.Errorf("lowSpeedTime = %q", v)
	}
}

func TestIsolationFolderIsInTheTemporaryLocation(t *testing.T) {
	iso, err := newIsolation()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(iso.dir) != filepath.Clean(os.TempDir()) || !strings.HasPrefix(filepath.Base(iso.dir), "repops-git-") {
		t.Errorf("isolation folder %q", iso.dir)
	}
	if err := iso.remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(iso.dir); err == nil {
		t.Error("not removed")
	}
}

// QA-S4-4: git takes whole seconds and 0 disables its stall abort, so a
// sub-second value is rounded up, never to 0.
func TestLowSpeedTimeIsRoundedUp(t *testing.T) {
	iso, _ := newIsolation()
	defer iso.remove()
	for in, want := range map[time.Duration]string{time.Nanosecond: "1", 500 * time.Millisecond: "1", time.Second: "1",
		1500 * time.Millisecond: "2", 7 * time.Second: "7"} {
		c := New(Options{ScopeBase: "https://x/", LowSpeedTime: in})
		if v, _ := cfgValue(configOf(t, c.gitEnv(nil, iso, true, "T")), "http.lowSpeedTime"); v != want {
			t.Errorf("LowSpeedTime %s gave lowSpeedTime=%q, want %q", in, v, want)
		}
	}
}

// QA-S4-3: the literal limit, not the constant, is what ADR-0006 and step zero measured.
func TestWindowsPathLimitIsTheMeasuredValue(t *testing.T) {
	if windowsPathLimit != 220 {
		t.Fatalf("windowsPathLimit = %d, want 220 (git 2.54 accepts 220 and refuses 221)", windowsPathLimit)
	}
}
