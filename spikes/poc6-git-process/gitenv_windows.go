//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// allow lists the parent variables a git child may see (plan section 5.3).
// Proxy variables are dropped here and set to empty values below, because
// all traffic of this spike goes to 127.0.0.1 (plan section 5.3, QA-P5-14).
var allow = map[string]bool{
	"PATH": true, "PATHEXT": true, "SYSTEMROOT": true, "SYSTEMDRIVE": true, "WINDIR": true,
	"COMSPEC": true, "TEMP": true, "TMP": true, "USERPROFILE": true, "APPDATA": true,
	"LOCALAPPDATA": true, "PROGRAMDATA": true, "PROGRAMFILES": true, "PROGRAMFILES(X86)": true,
	"PROGRAMW6432": true, "COMMONPROGRAMFILES": true, "NUMBER_OF_PROCESSORS": true,
	"PROCESSOR_ARCHITECTURE": true, "TZ": true,
}

// iso is one isolation folder: I/global (empty file), I/home, I/home/xdg, I/work.
type iso struct{ dir string }

func newIso() (*iso, error) {
	d, err := os.MkdirTemp("", "poc6-git-")
	if err != nil {
		return nil, err
	}
	for _, sub := range []string{"home", filepath.Join("home", "xdg"), "work"} {
		if err := os.Mkdir(filepath.Join(d, sub), 0o700); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(filepath.Join(d, "global"), nil, 0o600); err != nil {
		return nil, err
	}
	return &iso{dir: d}, nil
}

// gitOpts describes one git invocation.
type gitOpts struct {
	git       string   // absolute path of git
	args      []string // git arguments
	scope     string   // URL prefix for the scoped header; empty: no header
	sentinel  string   // fake credential (never a real token)
	caFile    string   // test CA; empty: none
	noUseCA   bool     // omit http.schannelUseSSLCAInfo (Z-3 control)
	lowSpeed  int      // http.lowSpeedTime seconds; 0: 300
	extraEnv  []string // appended last (Z-4 ownership knob)
	extraCfg  [][2]string
	flags     uint32 // creation flags added to CREATE_SUSPENDED
	timeout   time.Duration
	keepIso   bool // caller scans and removes the isolation folder
	inherit   bool // job handle inheritable (Z-1d control)
	fail      failMode
	stdoutCap int
}

func basicHeader(sentinel string) string {
	return "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+sentinel))
}

func (o gitOpts) env(i *iso) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if ok && k != "" && allow[strings.ToUpper(k)] {
			env = append(env, kv)
		}
	}
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		env = append(env, k+"=")
	}
	env = append(env, "NO_PROXY=127.0.0.1,localhost", "no_proxy=127.0.0.1,localhost")
	env = append(env,
		"LC_ALL=C", "LANGUAGE=",
		"HOME="+filepath.Join(i.dir, "home"),
		"XDG_CONFIG_HOME="+filepath.Join(i.dir, "home", "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+filepath.Join(i.dir, "global"),
		"GIT_CEILING_DIRECTORIES="+i.dir,
		"GIT_ALLOW_PROTOCOL=https",
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
	)
	low := o.lowSpeed
	if low == 0 {
		low = 300
	}
	cfg := [][2]string{
		{"credential.helper", ""},
		{"core.askPass", ""},
		{"http.followRedirects", "false"},
		{"core.longpaths", "true"},
		{"http.sslBackend", "schannel"},
		{"http.lowSpeedLimit", "1"},
		{"http.lowSpeedTime", strconv.Itoa(low)},
	}
	if o.caFile != "" {
		cfg = append(cfg, [2]string{"http.sslCAInfo", o.caFile})
		if !o.noUseCA {
			cfg = append(cfg, [2]string{"http.schannelUseSSLCAInfo", "true"})
		}
	}
	if o.scope != "" {
		cfg = append(cfg, [2]string{"http." + o.scope + ".extraHeader", basicHeader(o.sentinel)})
	}
	cfg = append(cfg, o.extraCfg...)
	env = append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(len(cfg)))
	for n, c := range cfg {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n, c[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n, c[1]))
	}
	return append(env, o.extraEnv...)
}

// result of one git run.
type result struct {
	stdout, stderr []byte
	err            error
	exit           int
	elapsed        time.Duration
	iso            *iso
	timedOut       bool
}

// capBuf keeps at most max bytes (the spike never needs more).
type capBuf struct {
	bytes.Buffer
	max int
}

func (c *capBuf) Write(p []byte) (int, error) {
	if room := c.max - c.Len(); room > 0 {
		if len(p) > room {
			c.Buffer.Write(p[:room])
		} else {
			c.Buffer.Write(p)
		}
	}
	return len(p), nil
}

func (o gitOpts) command(i *iso) (*exec.Cmd, *capBuf, *capBuf) {
	cmd := exec.Command(o.git, o.args...)
	cmd.Dir = filepath.Join(i.dir, "work")
	cmd.Env = o.env(i)
	cmd.Stdin = nil
	max := o.stdoutCap
	if max == 0 {
		max = 4 << 20
	}
	out, errb := &capBuf{max: max}, &capBuf{max: 1 << 20}
	cmd.Stdout, cmd.Stderr = out, errb
	cmd.WaitDelay = 10 * time.Second
	return cmd, out, errb
}

// runGit runs git in a job (CREATE_SUSPENDED|CREATE_NO_WINDOW by default),
// waits for it, and returns its output.
func runGit(o gitOpts) result {
	i, err := newIso()
	if err != nil {
		return result{err: err, exit: -1}
	}
	cmd, out, errb := o.command(i)
	flags := o.flags
	if flags == 0 {
		flags = windows.CREATE_NO_WINDOW
	}
	start := time.Now()
	p, err := startInJob(cmd, flags, o.inherit, o.fail)
	if err != nil {
		r := result{err: err, exit: -1, iso: i, elapsed: time.Since(start)}
		leaks.dir("iso", i.dir)
		if !o.keepIso {
			os.RemoveAll(i.dir)
		}
		return r
	}
	defer p.close()
	d := o.timeout
	if d == 0 {
		d = 120 * time.Second
	}
	werr, ok := p.waitTimeout(d)
	r := result{iso: i}
	if !ok {
		_ = windows.TerminateJobObject(p.job, 1)
		werr = <-p.waitErr
		r.timedOut = true
	}
	r.elapsed = time.Since(start)
	r.stdout, r.stderr, r.err = out.Bytes(), errb.Bytes(), werr
	r.exit = cmd.ProcessState.ExitCode()
	leaks.text("stdout", r.stdout)
	leaks.text("stderr", r.stderr)
	leaks.dir("iso", i.dir)
	if !o.keepIso {
		os.RemoveAll(i.dir)
	}
	return r
}

// plainGit runs a local git command with the same isolation (no network);
// used to build the server repositories.
func plainGit(git, dir string, stdin []byte, args ...string) (string, error) {
	i, err := newIso()
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(i.dir)
	cmd := exec.Command(git, args...)
	cmd.Dir = dir
	if dir == "" {
		cmd.Dir = filepath.Join(i.dir, "work")
	}
	cmd.Env = append(gitOpts{}.env(i),
		"GIT_AUTHOR_NAME=poc6", "GIT_AUTHOR_EMAIL=poc6@example.invalid",
		"GIT_COMMITTER_NAME=poc6", "GIT_COMMITTER_EMAIL=poc6@example.invalid",
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %v: %v: %s", args, err, errb.String())
	}
	return strings.TrimSpace(out.String()), nil
}
