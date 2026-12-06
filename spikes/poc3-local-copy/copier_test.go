package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitVersionCheck(t *testing.T) {
	cases := []struct {
		out string
		ok  bool
	}{
		{"git version 2.54.0.windows.1", true},
		{"git version 2.32.0", true},
		{"git version 3.0.1", true},
		{"git version 2.31.8", false},
		{"git version 1.9.5.msysgit.1", false},
		{"not git at all", false},
		{"", false},
	}
	for _, tc := range cases {
		_, err := checkGitVersion(tc.out)
		if (err == nil) != tc.ok {
			t.Errorf("%q: err=%v, want ok=%v", tc.out, err, tc.ok)
		}
		if err != nil && tc.out != "" && strings.HasPrefix(tc.out, "git version") && !strings.Contains(err.Error(), "2.32 or newer") {
			t.Errorf("%q: unclear error %q", tc.out, err)
		}
	}
}

func TestRealGitVersionPasses(t *testing.T) {
	c := NewGitHubCopier(gitPath(t), cleanBaseEnv(), Secret{}, "bearer")
	v, err := c.gitVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("system git: %s", v)
}

// QA-A01: the child environment, as built by the production constructor.
func TestIsolatedEnvContents(t *testing.T) {
	tok := randTok("gho_")
	base := []string{
		"PATH=C:\\bin", "SystemRoot=C:\\Windows", "TEMP=C:\\t",
		"HTTPS_PROXY=http://proxy.example:8080", "no_proxy=localhost",
		"GIT_TRACE=1", "GIT_TRACE_CURL=1", "GIT_CURL_VERBOSE=1", "GIT_TRACE_PACKET=1", "GIT_TRACE_REDACT=0",
		"GIT_ASKPASS=C:\\evil.exe", "SSH_ASKPASS=C:\\evil.exe", "GIT_CONFIG_PARAMETERS='http.extraheader'='X-Evil: 1'",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url.https://evil.example/.insteadOf", "GIT_CONFIG_VALUE_0=https://github.com/",
		"GIT_DIR=C:\\elsewhere", "GIT_SSL_NO_VERIFY=1", "GIT_CONFIG_SYSTEM=C:\\evil-system", "GIT_EXEC_PATH=C:\\evil",
		"HOME=C:\\hostile-home", "XDG_CONFIG_HOME=C:\\hostile-xdg", "UNRELATED_SECRET=x",
	}
	c := NewGitHubCopier("git", base, NewSecret(tok), "bearer")
	iso, err := newIsolation()
	if err != nil {
		t.Fatal(err)
	}
	defer iso.Close()
	env := iso.buildEnv(c.BaseEnv, c.configs(true))
	get := map[string][]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		get[strings.ToUpper(k)] = append(get[strings.ToUpper(k)], v)
	}
	want := map[string]string{
		"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": iso.globalFile, "GIT_ALLOW_PROTOCOL": "https",
		"GIT_TERMINAL_PROMPT": "0", "HOME": iso.home, "HTTPS_PROXY": "http://proxy.example:8080", "NO_PROXY": "localhost",
		"PATH": "C:\\bin", "SYSTEMROOT": "C:\\Windows",
	}
	for k, v := range want {
		if len(get[k]) != 1 || get[k][0] != v {
			t.Errorf("%s: got %d value(s), want exactly %q", k, len(get[k]), v)
		}
	}
	for _, k := range []string{"GIT_TRACE", "GIT_TRACE_CURL", "GIT_CURL_VERBOSE", "GIT_TRACE_PACKET", "GIT_TRACE_REDACT",
		"GIT_ASKPASS", "SSH_ASKPASS", "GIT_CONFIG_PARAMETERS", "GIT_DIR", "GIT_SSL_NO_VERIFY", "GIT_CONFIG_SYSTEM",
		"GIT_EXEC_PATH", "UNRELATED_SECRET"} {
		if len(get[k]) != 0 {
			t.Errorf("%s must not reach the child", k)
		}
	}
	if fi, err := os.Stat(iso.globalFile); err != nil || fi.Size() != 0 {
		t.Errorf("GIT_CONFIG_GLOBAL is not an empty file")
	}
	// The GIT_CONFIG_* block is ours only, and the header is scoped to github.com (QA-A15).
	if len(get["GIT_CONFIG_COUNT"]) != 1 {
		t.Fatalf("GIT_CONFIG_COUNT appears %d times", len(get["GIT_CONFIG_COUNT"]))
	}
	cfg := map[string]string{}
	for i, kv := range c.configs(true) {
		_ = i
		cfg[kv.key] = kv.value
	}
	if v, ok := cfg["http.followRedirects"]; !ok || v != "false" {
		t.Error("http.followRedirects=false missing")
	}
	if v, ok := cfg["credential.helper"]; !ok || v != "" {
		t.Error("empty credential.helper missing")
	}
	if _, ok := cfg["http.https://github.com/.extraHeader"]; !ok {
		t.Error("production header is not scoped to https://github.com/")
	}
	for k := range cfg {
		if strings.EqualFold(k, "http.extraHeader") {
			t.Error("unscoped http.extraHeader present")
		}
	}
	// The token appears only inside a GIT_CONFIG_VALUE_n entry.
	for _, kv := range env {
		if strings.Contains(kv, tok) && !strings.HasPrefix(kv, "GIT_CONFIG_VALUE_") {
			t.Error("token present outside GIT_CONFIG_VALUE_n")
		}
	}
	// Local-only commands get no token at all.
	for _, kv := range iso.buildEnv(c.BaseEnv, c.configs(false)) {
		if strings.Contains(kv, tok) {
			t.Error("token present in a local-only environment")
		}
	}
}

// QA-A02: authenticated leak test against git http-backend over TLS.
func TestAuthenticatedLeakTest(t *testing.T) {
	for _, auth := range []string{"bearer", "basic"} {
		t.Run(auth, func(t *testing.T) {
			g := newGitServer(t, true)
			seededRepo(t, g, "multi.git")
			before := len(g.requests())
			c := g.copier(t, g.token, auth)
			var argvs [][]string
			var homes []string
			c.onRun = func(args, env []string) {
				argvs = append(argvs, args)
				for _, kv := range env {
					if strings.HasPrefix(kv, "HOME=") {
						homes = append(homes, strings.TrimPrefix(kv, "HOME="))
					}
				}
			}
			dest := t.TempDir()
			res, err := c.Copy(context.Background(), g.URL()+"/multi.git", dest, "multi")
			if err != nil {
				t.Fatalf("copy failed: %v", err)
			}
			// 1. The clone succeeded and the server only served authorized requests.
			reqs := g.requests()[before:]
			if len(reqs) == 0 {
				t.Fatal("no requests reached the server")
			}
			for _, r := range reqs {
				if !r.authOK {
					t.Errorf("request without a valid token: %s %s", r.method, r.path)
				}
			}
			if len(res.Refs) != fixtureBranches+fixtureTags {
				t.Errorf("verified refs = %d, want %d", len(res.Refs), fixtureBranches+fixtureTags)
			}
			// 2. The token is in no file of the copy, in any encoding.
			if hits := filesContaining(t, res.Path, secretForms(g.token)); len(hits) > 0 {
				t.Errorf("token found in copy files: %v", hits)
			}
			if _, err := os.Stat(filepath.Join(dest, "multi"+incompleteSuffix)); !os.IsNotExist(err) {
				t.Error("temporary folder still present after success")
			}
			// 3. Not in argv.
			for _, a := range argvs {
				for _, s := range secretForms(g.token) {
					if strings.Contains(strings.Join(a, " "), s) {
						t.Errorf("token in git argv")
					}
				}
			}
			// The isolated HOME folders (with the empty global config) are removed.
			for _, h := range homes {
				if _, err := os.Stat(h); !os.IsNotExist(err) {
					t.Errorf("isolated home not removed")
				}
			}
			// Mirror semantics: refs/pull/* is copied but excluded from verification.
			out, _, _ := c.runGit(context.Background(), "", false, "--git-dir="+res.Path, "for-each-ref", "--format=%(refname)", "refs/pull")
			if !strings.Contains(string(out), "refs/pull/1/head") {
				t.Error("mirror did not copy refs/pull/1/head")
			}
			if _, ok := res.Refs["refs/pull/1/head"]; ok {
				t.Error("refs/pull included in verification")
			}
		})
	}
}
