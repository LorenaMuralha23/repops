package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// minGitMajor/minGitMinor: GIT_CONFIG_GLOBAL needs git >= 2.32 (ADR-0006 item 1).
const (
	minGitMajor = 2
	minGitMinor = 32

	githubScope = "https://github.com/"
)

// inheritAllow lists the only parent variables the child git may see
// (compared case-insensitively). Everything else is dropped, which removes
// GIT_* (GIT_CONFIG_PARAMETERS, GIT_DIR, GIT_SSL_*, GIT_ASKPASS ...),
// GIT_TRACE*/GIT_CURL_VERBOSE, SSH_ASKPASS, and any unrelated secrets.
// Proxy variables are kept (ADR-0006 item 3).
var inheritAllow = map[string]bool{
	"PATH": true, "PATHEXT": true, "SYSTEMROOT": true, "SYSTEMDRIVE": true, "WINDIR": true,
	"COMSPEC": true, "TEMP": true, "TMP": true, "USERPROFILE": true, "APPDATA": true,
	"LOCALAPPDATA": true, "PROGRAMDATA": true, "PROGRAMFILES": true, "PROGRAMFILES(X86)": true,
	"PROGRAMW6432": true, "COMMONPROGRAMFILES": true, "NUMBER_OF_PROCESSORS": true,
	"PROCESSOR_ARCHITECTURE": true, "LANG": true, "LC_ALL": true, "TZ": true,
	"HTTP_PROXY": true, "HTTPS_PROXY": true, "NO_PROXY": true, "ALL_PROXY": true,
}

// gitConfig is one GIT_CONFIG_KEY_n/GIT_CONFIG_VALUE_n pair.
type gitConfig struct{ key, value string }

// isolation describes one isolated git environment. Build returns the child
// environment; the token (if any) only ever lives in GIT_CONFIG_VALUE_n.
type isolation struct {
	home       string // empty temp dir used as HOME/XDG_CONFIG_HOME
	globalFile string // empty file used as GIT_CONFIG_GLOBAL
}

func newIsolation() (*isolation, error) {
	dir, err := os.MkdirTemp("", "repops-gitenv-")
	if err != nil {
		return nil, fmt.Errorf("creating isolated git home: %w", err)
	}
	g := filepath.Join(dir, "gitconfig-global-empty")
	if err := os.WriteFile(g, nil, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("creating empty global git config: %w", err)
	}
	return &isolation{home: dir, globalFile: g}, nil
}

func (i *isolation) Close() { _ = os.RemoveAll(i.home) }

// buildEnv builds the child environment from base (normally os.Environ()).
func (i *isolation) buildEnv(base []string, cfg []gitConfig) []string {
	env := make([]string, 0, len(base)+16+2*len(cfg))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			continue
		}
		if inheritAllow[strings.ToUpper(k)] {
			env = append(env, kv)
		}
	}
	env = append(env,
		"HOME="+i.home,
		"XDG_CONFIG_HOME="+filepath.Join(i.home, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+i.globalFile,
		"GIT_ALLOW_PROTOCOL=https",
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
		"GIT_CONFIG_COUNT="+strconv.Itoa(len(cfg)),
	)
	for n, c := range cfg {
		env = append(env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n, c.key),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n, c.value))
	}
	return env
}

// authHeader returns the extraHeader value for tok. Default (any value other
// than "bearer"): HTTP Basic with "x-access-token:<token>", which github.com
// accepted for git over HTTPS in PoC-3 phase B. "bearer" was REJECTED by
// github.com ("could not read Username ... terminal prompts disabled") and is
// kept only as a documented negative test.
func authHeader(tok Secret, scheme string) string {
	if scheme == "bearer" {
		return "Authorization: Bearer " + tok.Reveal()
	}
	return "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+tok.Reveal()))
}

// tokenForms returns every encoding of tok that could leak (raw, Basic).
func tokenForms(tok Secret) []string {
	if tok.Empty() {
		return nil
	}
	return []string{tok.Reveal(), base64.StdEncoding.EncodeToString([]byte("x-access-token:" + tok.Reveal()))}
}

var gitVersionRE = regexp.MustCompile(`^git version (\d+)\.(\d+)(?:\.(\d+))?`)

// checkGitVersion parses `git --version` output and enforces the minimum.
func checkGitVersion(out string) (string, error) {
	out = strings.TrimSpace(out)
	m := gitVersionRE.FindStringSubmatch(out)
	if m == nil {
		return "", fmt.Errorf("could not read the git version from %q; git %d.%d or newer is required", sanitize(out), minGitMajor, minGitMinor)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < minGitMajor || (major == minGitMajor && minor < minGitMinor) {
		return "", fmt.Errorf("git %d.%d found; RepOps needs git %d.%d or newer (for GIT_CONFIG_GLOBAL isolation). Update git and try again",
			major, minor, minGitMajor, minGitMinor)
	}
	return out, nil
}

// gitVersion runs `git --version` in an isolated environment.
func (c *Copier) gitVersion(ctx context.Context) (string, error) {
	out, _, err := c.runGit(ctx, "", false, "--version")
	if err != nil {
		return "", fmt.Errorf("could not run git (%s): %v. Install git %d.%d or newer", c.Git, err, minGitMajor, minGitMinor)
	}
	return checkGitVersion(string(out))
}
