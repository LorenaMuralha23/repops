package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2

	revocationURL = "https://github.com/settings/applications"
)

// Only machine-account repositories with this exact name pattern can be
// seeded, advanced, copied or verified.
var e2eRepoName = regexp.MustCompile(`^repops-e2e-poc3-[a-z0-9]{3,12}$`)
var publicRepo = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)

type App struct {
	GH      *Client
	Store   Store
	Clock   Clock
	Out     io.Writer
	Err     io.Writer
	Git     string
	BaseEnv []string

	// remoteBase is "https://github.com/" in production; unexported so only
	// tests can point it at the local TLS server.
	remoteBase string
	// tune lets tests set test-only TLS/scope options on every Copier.
	tune func(*Copier)
}

const usage = `PoC-3 local copy spike (throwaway, non-production).
Token-using commands run the account guard (` + expectedLogin + `) first.

Usage: poc3 <command> [args] [-auth basic|bearer]
  -auth basic   (default) Authorization: Basic x-access-token:<token>, the form github.com accepts for git
  -auth bearer  NEGATIVE TEST ONLY: github.com rejects it for git over HTTPS (PoC-3 phase B)
  -auth may appear anywhere after <command>.
  login                     device flow with scope "repo" (stored like PoC-2)
  whoami                    guard, show login and scopes
  gitcheck                  git version check + effective config of the isolated env (no token)
  seed <repo>               guard, push the fixture to the EMPTY repo ` + expectedLogin + `/<repo>
  copy <repo> <folder>      guard, bare mirror -> verify heads/tags -> rename to <folder>/<repo>
  verify <repo> <copy>      guard, compare remote heads/tags with an existing copy (BR-17)
  advance <repo>            guard, push one fast-forward commit to feature-a
  sizecheck <owner/repo>    anonymous: size of --mirror vs --bare for a PUBLIC repo
  leakcheck <path>...       count stored-token occurrences (raw and Basic) in files
  logout                    delete the keyring entry, show the revocation link
<repo> must match repops-e2e-poc3-<3-12 lowercase letters/digits>.
`

func (a *App) Run(ctx context.Context, args []string) int {
	// "-auth <form>" may appear anywhere after the command (phase B showed
	// the position-dependent parsing caused usage errors). Default: basic.
	auth := "basic"
	var kept []string
	for i := 0; i < len(args); i++ {
		if i > 0 && args[i] == "-auth" {
			if i+1 >= len(args) || (args[i+1] != "bearer" && args[i+1] != "basic") {
				fmt.Fprint(a.Err, usage)
				return exitUsage
			}
			auth = args[i+1]
			i++
			continue
		}
		kept = append(kept, args[i])
	}
	args = kept
	if len(args) == 0 {
		fmt.Fprint(a.Err, usage)
		return exitUsage
	}
	cmd, rest := args[0], args[1:]
	need := map[string]int{"login": 0, "whoami": 0, "gitcheck": 0, "logout": 0, "seed": 1, "advance": 1,
		"copy": 2, "verify": 2, "sizecheck": 1}
	if n, ok := need[cmd]; ok && len(rest) != n {
		fmt.Fprint(a.Err, usage)
		return exitUsage
	}
	switch cmd {
	case "login":
		return a.cmdLogin(ctx)
	case "whoami":
		return a.cmdWhoami(ctx)
	case "gitcheck":
		return a.cmdGitcheck(ctx)
	case "seed":
		return a.withRepo(ctx, rest[0], auth, "seed", func(c *Copier, url string) int { return a.cmdSeed(ctx, c, url) })
	case "advance":
		return a.withRepo(ctx, rest[0], auth, "advance", func(c *Copier, url string) int { return a.cmdAdvance(ctx, c, url) })
	case "copy":
		return a.withRepo(ctx, rest[0], auth, "copy", func(c *Copier, url string) int { return a.cmdCopy(ctx, c, url, rest[1], rest[0]) })
	case "verify":
		return a.withRepo(ctx, rest[0], auth, "verify", func(c *Copier, url string) int { return a.cmdVerify(ctx, c, url, rest[1]) })
	case "sizecheck":
		return a.cmdSizecheck(ctx, rest[0])
	case "leakcheck":
		if len(rest) == 0 {
			fmt.Fprint(a.Err, usage)
			return exitUsage
		}
		return a.cmdLeakcheck(ctx, rest)
	case "logout":
		return a.cmdLogout()
	case "help", "-h", "--help":
		fmt.Fprint(a.Out, usage)
		return exitOK
	}
	fmt.Fprint(a.Err, usage)
	return exitUsage
}

func (a *App) base() string {
	if a.remoteBase != "" {
		return a.remoteBase
	}
	return githubScope
}

func (a *App) newCopier(tok Secret, auth string) *Copier {
	c := NewGitHubCopier(a.Git, a.BaseEnv, tok, auth)
	if a.tune != nil {
		a.tune(c)
	}
	return c
}

// withRepo validates the repository name, loads the token, runs the account
// guard BEFORE any git process starts (QA-A22), checks the git version, and
// then calls fn with a Copier and the machine-account URL.
func (a *App) withRepo(ctx context.Context, repo, auth, label string, fn func(*Copier, string) int) int {
	if !e2eRepoName.MatchString(repo) {
		fmt.Fprintf(a.Err, "Refusing %q: only repositories named repops-e2e-poc3-<suffix> on %s are allowed.\n", sanitize(repo), expectedLogin)
		return exitUsage
	}
	cred, _, code, ok := a.loadGuarded(ctx, label, false)
	if !ok {
		return code
	}
	c := a.newCopier(cred.Access, auth)
	cred = Credential{}
	v, err := c.gitVersion(ctx)
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "Account guard passed (%s). %s. Auth header form: %s.\n", expectedLogin, sanitize(v), auth)
	url := a.base() + expectedLogin + "/" + repo + ".git"
	fmt.Fprintf(a.Out, "Remote: %s\n", sanitize(url))
	return fn(c, url)
}

func (a *App) reportErr(err error) int {
	var ce *CopyError
	if errors.As(err, &ce) {
		fmt.Fprintf(a.Err, "FAILED: %s\n", ce.Kind)
		if ce.Detail != "" {
			fmt.Fprintf(a.Err, "  detail: %s\n", ce.Detail)
		}
		if ce.Incomplete != "" {
			fmt.Fprintf(a.Err, "  incomplete copy left at: %s (not deleted, not reused)\n", ce.Incomplete)
		}
		if ce.Kind == ErrCredentialRejected {
			fmt.Fprintln(a.Err, "  The credential was rejected: a batch would stop here (BR-18).")
		}
		return exitFailure
	}
	fmt.Fprintf(a.Err, "FAILED: %v\n", err)
	return exitFailure
}

func (a *App) cmdGitcheck(ctx context.Context) int {
	c := a.newCopier(Secret{}, "basic")
	v, err := c.gitVersion(ctx)
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return exitFailure
	}
	fmt.Fprintf(a.Out, "%s (minimum %d.%d): OK\n", sanitize(v), minGitMajor, minGitMinor)
	out, stderr, err := c.runGit(ctx, "", false, "config", "--list", "--show-origin", "--show-scope")
	if err != nil {
		fmt.Fprintf(a.Err, "git config --list failed: %s\n", c.cleanStderr(stderr))
		return exitFailure
	}
	fmt.Fprintln(a.Out, "Effective git config in the isolated environment (no token; global/system must be absent):")
	for _, l := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(out), "\r", "")), "\n") {
		fmt.Fprintf(a.Out, "  %s\n", sanitize(l))
	}
	return exitOK
}

func (a *App) cmdSeed(ctx context.Context, c *Copier, url string) int {
	if err := c.Seed(ctx, url); err != nil {
		return a.reportErr(err)
	}
	fmt.Fprintf(a.Out, "Seeded: pushed %d branches (main, feature-a, feature-b) and %d tags (v0.1 lightweight, v1.0 annotated). No force push.\n", fixtureBranches, fixtureTags)
	return exitOK
}

func (a *App) cmdAdvance(ctx context.Context, c *Copier, url string) int {
	if err := c.Advance(ctx, url); err != nil {
		return a.reportErr(err)
	}
	fmt.Fprintln(a.Out, "Advanced: pushed one fast-forward commit to feature-a.")
	return exitOK
}

func (a *App) cmdCopy(ctx context.Context, c *Copier, url, dest, repo string) int {
	res, err := c.Copy(ctx, url, dest, repo)
	if err != nil {
		return a.reportErr(err)
	}
	fmt.Fprintf(a.Out, "Copy OK: %s\n", sanitize(res.Path))
	printRefs(a.Out, res.Refs)
	fmt.Fprintf(a.Out, "This is a bare mirror. Restore a working copy with: git clone \"%s\" <new-folder>\n", sanitize(res.Path))
	return exitOK
}

func (a *App) cmdVerify(ctx context.Context, c *Copier, url, copyPath string) int {
	refs, diff, err := c.Compare(ctx, url, copyPath)
	if err != nil {
		return a.reportErr(err)
	}
	if len(diff) > 0 {
		fmt.Fprintln(a.Out, "MISMATCH: the remote changed since the copy (BR-17: the repository would NOT be deleted):")
		for _, d := range diff {
			fmt.Fprintf(a.Out, "  %s\n", d)
		}
		return exitFailure
	}
	fmt.Fprintln(a.Out, "MATCH: remote heads and tags equal the copy.")
	printRefs(a.Out, refs)
	return exitOK
}

func printRefs(w io.Writer, refs map[string]string) {
	names := make([]string, 0, len(refs))
	heads, tags := 0, 0
	for r := range refs {
		names = append(names, r)
		if strings.HasPrefix(r, "refs/heads/") {
			heads++
		} else {
			tags++
		}
	}
	sort.Strings(names)
	fmt.Fprintf(w, "Verified refs: %d (branches %d, tags %d; peeled tags, HEAD and other namespaces excluded)\n", len(refs), heads, tags)
	for _, n := range names {
		o := refs[n]
		if len(o) > 12 {
			o = o[:12]
		}
		fmt.Fprintf(w, "  %s %s\n", sanitize(o), sanitize(n))
	}
}

// cmdSizecheck measures --mirror vs --bare for a PUBLIC repository,
// anonymously (no token, no guard needed), then deletes the temp copies.
func (a *App) cmdSizecheck(ctx context.Context, repo string) int {
	if !publicRepo.MatchString(repo) {
		fmt.Fprintf(a.Err, "Invalid repository %q (expected owner/name).\n", sanitize(repo))
		return exitUsage
	}
	c := a.newCopier(Secret{}, "basic")
	if _, err := c.gitVersion(ctx); err != nil {
		fmt.Fprintln(a.Err, err)
		return exitFailure
	}
	url := a.base() + repo + ".git"
	dir, err := os.MkdirTemp("", "repops-poc3-size-")
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return exitFailure
	}
	defer os.RemoveAll(dir)
	fmt.Fprintf(a.Out, "Remote (anonymous, read-only): %s\n", sanitize(url))
	for _, mode := range []string{"--mirror", "--bare"} {
		target := filepath.Join(dir, strings.TrimPrefix(mode, "--"))
		_, stderr, err := c.runGit(ctx, dir, true, "clone", mode, "--quiet", "--", url, target)
		if err != nil {
			fmt.Fprintf(a.Err, "clone %s failed: %s\n", mode, c.cleanStderr(stderr))
			return exitFailure
		}
		out, _, _ := c.runGit(ctx, "", false, "--git-dir="+target, "for-each-ref", "--format=%(refname)")
		counts := map[string]int{}
		for _, r := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			switch {
			case strings.HasPrefix(r, "refs/heads/"):
				counts["heads"]++
			case strings.HasPrefix(r, "refs/tags/"):
				counts["tags"]++
			case strings.HasPrefix(r, "refs/pull/"):
				counts["pull"]++
			case r != "":
				counts["other"]++
			}
		}
		fmt.Fprintf(a.Out, "%-8s size %s, refs: heads %d, tags %d, pull %d, other %d\n",
			mode, human(dirSize(target)), counts["heads"], counts["tags"], counts["pull"], counts["other"])
	}
	return exitOK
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
		return fmt.Sprintf("%.2f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.2f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
