package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const incompleteSuffix = ".repops-incomplete"

// maxWindowsGitDir: longest repository path the Windows https remote helper
// accepted in PoC-3 (220 OK, 221 fails), git 2.54.0.windows.1.
const maxWindowsGitDir = 220

// Copier runs the system git in an isolated environment (ADR-0006).
type Copier struct {
	Git     string   // path to git
	BaseEnv []string // parent environment (os.Environ() in production)
	Token   Secret   // empty = anonymous
	Auth    string   // "basic" (default; what github.com accepts) or "bearer" (negative test only)

	// scopeBase is the URL prefix the auth header is scoped to. Production:
	// "https://github.com/". It is unexported, with no flag or environment
	// variable, so only in-package tests can point it at a local server (QA-A15).
	scopeBase string
	// caFile and sslBackend are test-only TLS settings for the local server.
	caFile     string
	sslBackend string
	extraCfg   []gitConfig // test-only extra settings (e.g. schannel options)

	// onRun, if set, observes each git invocation (argv and env). Tests use it
	// to prove the token is not in argv. It never prints.
	onRun func(args, env []string)
	// afterClone, if set, runs between clone and verification (tests only).
	afterClone func()
}

// NewGitHubCopier is the production constructor: header scoped to github.com.
func NewGitHubCopier(git string, base []string, tok Secret, auth string) *Copier {
	return &Copier{Git: git, BaseEnv: base, Token: tok, Auth: auth, scopeBase: githubScope}
}

func (c *Copier) configs(withToken bool) []gitConfig {
	cfg := []gitConfig{
		{"credential.helper", ""},
		{"http.followRedirects", "false"},
		{"core.askPass", ""},
	}
	if runtime.GOOS == "windows" {
		cfg = append(cfg, gitConfig{"core.longpaths", "true"})
	}
	if withToken && !c.Token.Empty() {
		cfg = append(cfg, gitConfig{"http." + c.scopeBase + ".extraHeader", authHeader(c.Token, c.Auth)})
	}
	if c.sslBackend != "" {
		cfg = append(cfg, gitConfig{"http.sslBackend", c.sslBackend})
	}
	if c.caFile != "" {
		cfg = append(cfg, gitConfig{"http.sslCAInfo", c.caFile})
	}
	return append(cfg, c.extraCfg...)
}

// runGit runs git with the isolated environment. Stdin is empty, so git can
// never wait for input. On cancellation the whole process tree is killed.
func (c *Copier) runGit(ctx context.Context, dir string, network bool, args ...string) ([]byte, []byte, error) {
	iso, err := newIsolation()
	if err != nil {
		return nil, nil, err
	}
	defer iso.Close()
	// Local-only commands never get the token.
	env := iso.buildEnv(c.BaseEnv, c.configs(network))
	if dir == "" {
		// Never inherit the caller's working directory: if RepOps is started
		// inside a (possibly hostile) repository, git would load that
		// repository's LOCAL config (insteadOf, extraHeader ...), which
		// GIT_CONFIG_NOSYSTEM/GIT_CONFIG_GLOBAL do not cover. Run from the
		// empty isolated folder and stop repository discovery above it.
		dir = iso.home
		env = append(env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(iso.home))
	}
	cmd := exec.CommandContext(ctx, c.Git, args...)
	cmd.Env = env
	cmd.Dir = dir
	cmd.Stdin = nil
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	cmd.Cancel = func() error { return killTree(cmd.Process) }
	cmd.WaitDelay = 10 * time.Second
	if c.onRun != nil {
		c.onRun(append([]string{c.Git}, args...), env)
	}
	err = cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

// killTree kills git and its helpers (git-remote-https). On Windows killing
// git.exe alone can leave the helper running and holding the temp folder.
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

// ---------- errors ----------

type ErrKind string

const (
	ErrInvalidName        ErrKind = "invalid folder name"
	ErrNotContained       ErrKind = "path outside destination"
	ErrDestination        ErrKind = "destination folder unusable"
	ErrTargetNotEmpty     ErrKind = "target folder exists and is not empty"
	ErrTempExists         ErrKind = "leftover temporary folder exists"
	ErrCredentialRejected ErrKind = "credential rejected"
	ErrCloneFailed        ErrKind = "local copy failed"
	ErrInterrupted        ErrKind = "interrupted"
	ErrVerifyMismatch     ErrKind = "references differ from the remote"
	ErrVerifyFailed       ErrKind = "verification could not be completed"
	ErrRenameFailed       ErrKind = "rename failed"
	ErrPathTooLong        ErrKind = "destination path too long for git on Windows"
)

// CopyError is the typed result of a failed copy (ADR-0006 item 7).
type CopyError struct {
	Kind       ErrKind
	Incomplete string // leftover temp folder, if any
	Detail     string // sanitized, token-free
}

func (e *CopyError) Error() string {
	s := string(e.Kind)
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	if e.Incomplete != "" {
		s += " (incomplete copy left at " + e.Incomplete + ")"
	}
	return s
}

func kindOf(err error) ErrKind {
	var ce *CopyError
	if errors.As(err, &ce) {
		return ce.Kind
	}
	return ""
}

// cleanStderr makes git stderr safe to show: token forms redacted (defense
// in depth; they should never be there), terminal-sanitized, length capped.
func (c *Copier) cleanStderr(b []byte) string {
	s := string(b)
	for _, f := range tokenForms(c.Token) {
		s = strings.ReplaceAll(s, f, redacted)
	}
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
	lines := strings.Split(s, "\n")
	if len(lines) > 6 {
		lines = lines[len(lines)-6:]
	}
	for i := range lines {
		// Keep head and tail of long lines: with long paths the reason is at the end.
		if r := []rune(lines[i]); len(r) > 280 {
			lines[i] = string(r[:100]) + " ... " + string(r[len(r)-170:])
		}
		lines[i] = sanitize(lines[i])
	}
	return strings.Join(lines, " | ")
}

func isAuthFailure(stderr string) bool {
	l := strings.ToLower(stderr)
	for _, s := range []string{"authentication failed", "terminal prompts disabled", "could not read username",
		"could not read password", "returned error: 401", "returned error: 403", "invalid username or", "http basic: access denied"} {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}

// ---------- folder rules (ADR-0006 item 6, FR-26) ----------

var windowsReserved = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
	"COM¹": true, "COM²": true, "COM³": true, "LPT¹": true, "LPT²": true, "LPT³": true, "CONIN$": true, "CONOUT$": true}

// validFolderName checks a repository name as a folder name on this OS.
func validFolderName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return fmt.Errorf("%q is not a valid folder name", sanitize(name))
	}
	if runtime.GOOS == "windows" {
		if strings.ContainsAny(name, `<>:"|?*`) || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
			return fmt.Errorf("%q is not a valid folder name on Windows", sanitize(name))
		}
		for _, r := range name {
			if r < 32 {
				return fmt.Errorf("%q is not a valid folder name on Windows", sanitize(name))
			}
		}
		base := strings.ToUpper(strings.TrimRight(strings.SplitN(name, ".", 2)[0], " "))
		if windowsReserved[base] {
			return fmt.Errorf("%q is a reserved device name on Windows", sanitize(name))
		}
	}
	return nil
}

type plan struct {
	dest, target, temp string
	targetEmptyDir     bool
}

func planPaths(dest, name string) (plan, error) {
	if err := validFolderName(name); err != nil {
		return plan{}, &CopyError{Kind: ErrInvalidName, Detail: err.Error()}
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		return plan{}, &CopyError{Kind: ErrDestination, Detail: err.Error()}
	}
	abs = filepath.Clean(abs)
	p := plan{dest: abs, target: filepath.Join(abs, name), temp: filepath.Join(abs, name+incompleteSuffix)}
	// Path containment (QA-A08): both must be direct children of dest.
	if filepath.Dir(p.target) != abs || filepath.Dir(p.temp) != abs {
		return plan{}, &CopyError{Kind: ErrNotContained, Detail: "resolved path is not directly inside the destination"}
	}
	// Measured in PoC-3 (Git for Windows 2.54): the https remote helper fails
	// with "'$GIT_DIR' too big" when the repository path exceeds 220
	// characters, even with core.longpaths=true. Fail before cloning.
	if runtime.GOOS == "windows" && len(utf16.Encode([]rune(p.temp))) > maxWindowsGitDir {
		return plan{}, &CopyError{Kind: ErrPathTooLong, Detail: fmt.Sprintf("the temporary folder path would be %d characters; git supports at most %d here. Choose a shorter destination folder", len(utf16.Encode([]rune(p.temp))), maxWindowsGitDir)}
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return plan{}, &CopyError{Kind: ErrDestination, Detail: "destination folder does not exist or is not a folder"}
	}
	if _, err := os.Lstat(p.temp); err == nil {
		return plan{}, &CopyError{Kind: ErrTempExists, Incomplete: p.temp, Detail: "left by an earlier run; it is never reused or deleted"}
	}
	empty, err := targetState(p.target)
	if err != nil {
		return plan{}, err
	}
	p.targetEmptyDir = empty
	return p, nil
}

// targetState: missing → (false, nil); empty dir → (true, nil); otherwise error.
func targetState(target string) (bool, error) {
	st, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, &CopyError{Kind: ErrDestination, Detail: err.Error()}
	}
	if !st.IsDir() {
		return false, &CopyError{Kind: ErrTargetNotEmpty, Detail: "a file with that name exists"}
	}
	f, err := os.Open(target)
	if err != nil {
		return false, &CopyError{Kind: ErrDestination, Detail: err.Error()}
	}
	defer f.Close()
	if _, err := f.Readdirnames(1); errors.Is(err, io.EOF) {
		return true, nil
	}
	return false, &CopyError{Kind: ErrTargetNotEmpty, Detail: "no overwrite"}
}

// ---------- copy ----------

// CopyResult describes a successful copy.
type CopyResult struct {
	Path string
	Refs map[string]string // refs/heads/* and refs/tags/* → object ID
}

// Copy makes a bare mirror of remote into dest/<name>.repops-incomplete,
// verifies heads and tags against the remote, then renames to dest/<name>.
func (c *Copier) Copy(ctx context.Context, remote, dest, name string) (CopyResult, error) {
	p, err := planPaths(dest, name)
	if err != nil {
		return CopyResult{}, err
	}
	// No working directory: a destination longer than MAX_PATH cannot be a
	// process start directory on Windows; clone uses absolute paths anyway.
	_, stderr, err := c.runGit(ctx, "", true, "clone", "--mirror", "--quiet", "--", remote, p.temp)
	if err != nil {
		inc := existing(p.temp)
		switch {
		case ctx.Err() != nil:
			return CopyResult{}, &CopyError{Kind: ErrInterrupted, Incomplete: inc, Detail: "git was stopped"}
		case isAuthFailure(string(stderr)):
			return CopyResult{}, &CopyError{Kind: ErrCredentialRejected, Incomplete: inc, Detail: c.cleanStderr(stderr)}
		default:
			detail := c.cleanStderr(stderr)
			if detail == "" {
				detail = sanitize(err.Error())
			}
			return CopyResult{}, &CopyError{Kind: ErrCloneFailed, Incomplete: inc, Detail: detail}
		}
	}
	if c.afterClone != nil {
		c.afterClone()
	}
	refs, diff, err := c.Compare(ctx, remote, p.temp)
	if err != nil {
		var ce *CopyError
		if errors.As(err, &ce) {
			ce.Incomplete = existing(p.temp)
			return CopyResult{}, ce
		}
		return CopyResult{}, &CopyError{Kind: ErrVerifyFailed, Incomplete: existing(p.temp), Detail: err.Error()}
	}
	if len(diff) > 0 {
		return CopyResult{}, &CopyError{Kind: ErrVerifyMismatch, Incomplete: existing(p.temp), Detail: strings.Join(diff, "; ")}
	}
	// Re-check the target right before the rename (it may have changed).
	empty, err := targetState(p.target)
	if err != nil {
		var ce *CopyError
		errors.As(err, &ce)
		ce.Incomplete = existing(p.temp)
		return CopyResult{}, ce
	}
	if empty {
		if err := os.Remove(p.target); err != nil {
			return CopyResult{}, &CopyError{Kind: ErrRenameFailed, Incomplete: existing(p.temp), Detail: err.Error()}
		}
	}
	if err := os.Rename(p.temp, p.target); err != nil {
		return CopyResult{}, &CopyError{Kind: ErrRenameFailed, Incomplete: existing(p.temp), Detail: err.Error()}
	}
	return CopyResult{Path: p.target, Refs: refs}, nil
}

func existing(p string) string {
	if _, err := os.Lstat(p); err == nil {
		return p
	}
	return ""
}

// Compare lists remote heads/tags (ls-remote) and local heads/tags
// (for-each-ref) and returns the differences. Peeled "^{}" lines, HEAD and
// other namespaces (refs/pull/*) are excluded on both sides (BR-10, QA-A03).
// Also used for the BR-17 pre-delete check.
func (c *Copier) Compare(ctx context.Context, remote, local string) (map[string]string, []string, error) {
	rout, rerr, err := c.runGit(ctx, "", true, "ls-remote", "--", remote)
	if err != nil {
		if isAuthFailure(string(rerr)) {
			return nil, nil, &CopyError{Kind: ErrCredentialRejected, Detail: c.cleanStderr(rerr)}
		}
		return nil, nil, &CopyError{Kind: ErrVerifyFailed, Detail: "ls-remote: " + c.cleanStderr(rerr)}
	}
	lout, lerr, err := c.runGit(ctx, "", false, "--git-dir="+local, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags")
	if err != nil {
		return nil, nil, &CopyError{Kind: ErrVerifyFailed, Detail: "for-each-ref: " + c.cleanStderr(lerr)}
	}
	rm := parseRefs(string(rout), "\t")
	lm := parseRefs(string(lout), " ")
	return lm, diffRefs(rm, lm), nil
}

func parseRefs(out, sep string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		oid, ref, ok := strings.Cut(strings.TrimSpace(line), sep)
		if !ok {
			continue
		}
		ref = strings.TrimSpace(ref)
		if strings.HasSuffix(ref, "^{}") {
			continue
		}
		if strings.HasPrefix(ref, "refs/heads/") || strings.HasPrefix(ref, "refs/tags/") {
			m[ref] = oid
		}
	}
	return m
}

func diffRefs(remote, local map[string]string) []string {
	var d []string
	for r, o := range remote {
		lo, ok := local[r]
		switch {
		case !ok:
			d = append(d, "missing locally: "+sanitize(r))
		case lo != o:
			d = append(d, "different commit: "+sanitize(r))
		}
	}
	for r := range local {
		if _, ok := remote[r]; !ok {
			d = append(d, "not on remote: "+sanitize(r))
		}
	}
	sort.Strings(d)
	return d
}
