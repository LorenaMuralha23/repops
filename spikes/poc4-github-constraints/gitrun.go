package main

// Minimal isolated git runner for the anonymous sizecheck, reduced from
// spikes/poc3-local-copy/copier.go (no token is ever configured here).
// Throwaway.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type gitRunner struct {
	Git     string
	BaseEnv []string
	// caFile is a test-only TLS trust file for the local server (QA-A15
	// pattern: unexported, no flag or environment variable).
	caFile string
}

func (c *gitRunner) configs() []gitConfig {
	cfg := []gitConfig{
		{"credential.helper", ""},
		{"http.followRedirects", "false"},
		{"core.askPass", ""},
	}
	if runtime.GOOS == "windows" {
		cfg = append(cfg, gitConfig{"core.longpaths", "true"})
		if c.caFile == "" {
			// D-029: explicit schannel on Windows (production path only).
			cfg = append(cfg, gitConfig{"http.sslBackend", "schannel"})
		}
	}
	if c.caFile != "" {
		cfg = append(cfg, gitConfig{"http.sslCAInfo", c.caFile})
	}
	return cfg
}

// runGit runs git from an empty isolated folder (D-030 b) with empty stdin.
// On cancellation (Ctrl+C or timeout) the whole process tree is killed.
func (c *gitRunner) runGit(ctx context.Context, dir string, args ...string) ([]byte, []byte, error) {
	iso, err := newIsolation()
	if err != nil {
		return nil, nil, err
	}
	defer iso.Close()
	env := iso.buildEnv(c.BaseEnv, c.configs())
	if dir == "" {
		dir = iso.home
	}
	env = append(env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(iso.home))
	cmd := exec.CommandContext(ctx, c.Git, args...)
	cmd.Env = env
	cmd.Dir = dir
	cmd.Stdin = nil
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	cmd.Cancel = func() error { return killTree(cmd.Process) }
	cmd.WaitDelay = 10 * time.Second
	err = cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

func killTree(p *os.Process) error {
	if p == nil {
		return nil
	}
	if runtime.GOOS == "windows" {
		k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(p.Pid))
		if k.Run() == nil {
			return nil
		}
	}
	return p.Kill()
}

func cleanStderr(b []byte) string {
	s := strings.TrimSpace(strings.ReplaceAll(string(b), "\r", ""))
	lines := strings.Split(s, "\n")
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	for i := range lines {
		lines[i] = sanitize(lines[i])
	}
	return strings.Join(lines, " | ")
}

// refCounts counts refs by namespace. Input: `git ls-remote` lines
// ("<oid>\t<ref>") or `git for-each-ref --format=%(refname)` lines.
// Peeled "^{}" entries and HEAD are not counted.
type refCounts struct{ Heads, Tags, Pull, Other int }

func countRefs(out string) refCounts {
	var c refCounts
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if i := strings.IndexByte(l, '\t'); i >= 0 {
			l = l[i+1:]
		}
		switch {
		case l == "" || l == "HEAD" || strings.HasSuffix(l, "^{}"):
		case strings.HasPrefix(l, "refs/heads/"):
			c.Heads++
		case strings.HasPrefix(l, "refs/tags/"):
			c.Tags++
		case strings.HasPrefix(l, "refs/pull/"):
			c.Pull++
		default:
			c.Other++
		}
	}
	return c
}

func (r refCounts) String() string {
	return "heads " + strconv.Itoa(r.Heads) + ", tags " + strconv.Itoa(r.Tags) +
		", pull " + strconv.Itoa(r.Pull) + ", other " + strconv.Itoa(r.Other)
}

func dirSize(root string) int64 {
	var n int64
	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, e := d.Info(); e == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return strconv.FormatFloat(float64(n)/(1<<30), 'f', 2, 64) + " GiB"
	case n >= 1<<20:
		return strconv.FormatFloat(float64(n)/(1<<20), 'f', 2, 64) + " MiB"
	case n >= 1<<10:
		return strconv.FormatFloat(float64(n)/(1<<10), 'f', 1, 64) + " KiB"
	}
	return strconv.FormatInt(n, 10) + " B"
}
