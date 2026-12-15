package copier

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// inheritAllow lists the only variables of RepOps' own environment that a git
// process may see, compared ASCII case-insensitively. Everything else is
// dropped, which removes every GIT_* variable (GIT_CONFIG_PARAMETERS, GIT_DIR,
// GIT_SSL_*, GIT_ASKPASS, GIT_TRACE*, GIT_EXEC_PATH, GIT_TEMPLATE_DIR ...),
// SSH_ASKPASS and any unrelated secret. Proxy variables are kept (ADR-0006
// item 3).
var inheritAllow = map[string]bool{
	"PATH": true, "PATHEXT": true, "SYSTEMROOT": true, "SYSTEMDRIVE": true, "WINDIR": true,
	"COMSPEC": true, "TEMP": true, "TMP": true, "TMPDIR": true, "USERPROFILE": true, "APPDATA": true,
	"LOCALAPPDATA": true, "PROGRAMDATA": true, "PROGRAMFILES": true, "PROGRAMFILES(X86)": true,
	"PROGRAMW6432": true, "COMMONPROGRAMFILES": true, "NUMBER_OF_PROCESSORS": true,
	"PROCESSOR_ARCHITECTURE": true, "TZ": true,
	"HTTP_PROXY": true, "HTTPS_PROXY": true, "NO_PROXY": true, "ALL_PROXY": true,
}

// isolation is one isolation folder I, made per git process in the operating
// system's temporary location and removed after the process and its job ended
// (plan §5.3):
//
//	I/global  an empty file, GIT_CONFIG_GLOBAL
//	I/home    an empty folder, HOME (and I/home/xdg, XDG_CONFIG_HOME)
//	I/work    an empty folder, the working directory
type isolation struct{ dir string }

func newIsolation() (*isolation, error) {
	dir, err := os.MkdirTemp("", "repops-git-")
	if err != nil {
		return nil, err
	}
	i := &isolation{dir: dir}
	for _, sub := range []string{"home", filepath.Join("home", "xdg"), "work"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
	}
	if err := os.WriteFile(i.global(), nil, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return i, nil
}

func (i *isolation) global() string { return filepath.Join(i.dir, "global") }
func (i *isolation) home() string   { return filepath.Join(i.dir, "home") }
func (i *isolation) xdg() string    { return filepath.Join(i.dir, "home", "xdg") }
func (i *isolation) work() string   { return filepath.Join(i.dir, "work") }

// remove deletes the folder; it is RepOps' own folder in the temporary location.
func (i *isolation) remove() error { return os.RemoveAll(i.dir) }

// basicHeader is the header value of ADR-0006 item 3 as amended by PoC-3 (a),
// D-030.
func basicHeader(token string) string {
	return "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token))
}

// gitEnv builds the environment of one git process (plan §5.3). inherited is
// RepOps' own environment (os.Environ() in production). token is used only
// when network is true, and then only inside the one GIT_CONFIG_VALUE_n of the
// scoped extraHeader.
func (c *Copier) gitEnv(inherited []string, i *isolation, network bool, token string) []string {
	var env []string
	for _, kv := range inherited {
		k, _, ok := strings.Cut(kv, "=")
		if ok && k != "" && inheritAllow[strings.ToUpper(k)] {
			env = append(env, kv)
		}
	}
	// Added after the allowlist, so they win.
	env = append(env,
		"LC_ALL=C", "LANGUAGE=",
		"HOME="+i.home(),
		"XDG_CONFIG_HOME="+i.xdg(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+i.global(),
		"GIT_CEILING_DIRECTORIES="+i.dir,
		"GIT_ALLOW_PROTOCOL=https",
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
	)
	cfg := [][2]string{
		{"credential.helper", ""},
		{"core.askPass", ""},
		{"http.followRedirects", "false"},
	}
	if c.goos == "windows" {
		cfg = append(cfg, [2]string{"core.longpaths", "true"}, [2]string{"http.sslBackend", "schannel"})
	}
	if network {
		cfg = append(cfg,
			[2]string{"http.lowSpeedLimit", "1"},
			[2]string{"http.lowSpeedTime", strconv.Itoa(int(c.opts.LowSpeedTime.Seconds()))})
	}
	if c.opts.CAFile != "" {
		cfg = append(cfg, [2]string{"http.sslCAInfo", c.opts.CAFile})
		if c.goos == "windows" {
			cfg = append(cfg, [2]string{"http.schannelUseSSLCAInfo", "true"})
		}
	}
	if network {
		cfg = append(cfg, [2]string{"http." + c.opts.ScopeBase + ".extraHeader", basicHeader(token)})
	}
	env = append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(len(cfg)))
	for n, kv := range cfg {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n, kv[1]))
	}
	return env
}
