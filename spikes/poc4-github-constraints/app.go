package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	exitOK        = 0
	exitFailure   = 1
	exitUsage     = 2
	exitCancelled = 4

	revocationURL = "https://github.com/settings/applications"
)

var publicRepo = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)

type App struct {
	GH      *Client
	Store   Store
	Clock   Clock
	Out     io.Writer
	Err     io.Writer
	Git     string
	BaseEnv []string

	// Test-only (unexported): sizecheck remote base and TLS trust file.
	remoteBase string
	caFile     string
}

const usage = `PoC-4 GitHub constraints spike (throwaway, non-production).
Every token-using command runs the account guard (` + expectedLogin + `) BEFORE any other API call.
Allowed repositories (owner ` + expectedLogin + ` only): ` + poc3Repo + `, repops-e2e-poc4-<3-12 lowercase letters/digits>.
Redirects are never followed. No request is ever retried.

Usage: poc4 <command> [args] [flags]
  login                          device flow, scope "repo" (keyring service "repops-poc2")
  upgrade                        device flow, scopes "repo delete_repo" (needed before delete)
  whoami                         guard, show login and scopes
  state <name> [-id N]           READ: GET /repos/` + expectedLogin + `/<name> (and GET /repositories/N)
  create <new-name>              WRITE: POST /user/repos (private, empty; repops-e2e-poc4-* only)
  archive <name>                 WRITE: PATCH {"archived": true}
  unarchive <name>               WRITE: PATCH {"archived": false} (contingency only)
  visibility <name> public|private
                                 WRITE: PATCH {"visibility": ...}
  rename <name> <new-name>       WRITE: PATCH {"name": <new-name>} (repops-e2e-poc4-* only)
  delete <name> [-id N]          WRITE: DELETE (needs delete_repo), then BR-20 state check
  sizecheck <owner/repo> [-timeout 5m]
                                 anonymous, read-only: --bare vs --mirror size and ref counts
  leakcheck <path>...            count stored-token occurrences in files
  logout                         delete the keyring entry, show the revocation link
Flags (anywhere after the command):
  -no-revalidate   send the write WITHOUT the revalidation GET (probe of GitHub's own answer)
  -id N            expected repository id (revalidation, state, BR-20 check)
  -timeout D       per-step timeout for sizecheck (Go duration, default 5m)
`

type opts struct {
	noReval bool
	id      int64
	timeout time.Duration
}

func parseArgs(args []string) (string, []string, opts, error) {
	o := opts{timeout: 5 * time.Minute}
	if len(args) == 0 {
		return "", nil, o, errors.New("no command")
	}
	var rest []string
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "-no-revalidate":
			o.noReval = true
		case "-id":
			if i+1 >= len(args) {
				return "", nil, o, errors.New("-id needs a value")
			}
			n, err := strconv.ParseInt(args[i+1], 10, 64)
			if err != nil || n <= 0 {
				return "", nil, o, errors.New("-id must be a positive integer")
			}
			o.id = n
			i++
		case "-timeout":
			if i+1 >= len(args) {
				return "", nil, o, errors.New("-timeout needs a value")
			}
			d, err := time.ParseDuration(args[i+1])
			if err != nil || d <= 0 {
				return "", nil, o, errors.New("-timeout must be a positive duration")
			}
			o.timeout = d
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return "", nil, o, fmt.Errorf("unknown flag %q", sanitize(args[i]))
			}
			rest = append(rest, args[i])
		}
	}
	return args[0], rest, o, nil
}

func (a *App) Run(ctx context.Context, args []string) int {
	cmd, rest, o, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(a.Err, "Usage error: %v\n\n%s", err, usage)
		return exitUsage
	}
	need := map[string]int{"login": 0, "upgrade": 0, "whoami": 0, "logout": 0, "state": 1, "create": 1,
		"archive": 1, "unarchive": 1, "visibility": 2, "rename": 2, "delete": 1, "sizecheck": 1}
	if n, ok := need[cmd]; ok && len(rest) != n {
		fmt.Fprint(a.Err, usage)
		return exitUsage
	}
	switch cmd {
	case "login":
		return a.cmdLogin(ctx)
	case "upgrade":
		return a.cmdUpgrade(ctx)
	case "whoami":
		return a.cmdWhoami(ctx)
	case "state":
		return a.cmdState(ctx, rest[0], o)
	case "create":
		return a.cmdCreate(ctx, rest[0])
	case "archive":
		return a.cmdArchive(ctx, rest[0], true, o)
	case "unarchive":
		return a.cmdArchive(ctx, rest[0], false, o)
	case "visibility":
		return a.cmdVisibility(ctx, rest[0], rest[1], o)
	case "rename":
		return a.cmdRename(ctx, rest[0], rest[1], o)
	case "delete":
		return a.cmdDelete(ctx, rest[0], o)
	case "sizecheck":
		return a.cmdSizecheck(ctx, rest[0], o.timeout)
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

// checkName validates a target BEFORE the token is loaded.
func (a *App) checkName(name string) bool {
	if err := allowedRepo(expectedLogin, name); err != nil {
		fmt.Fprintf(a.Err, "Refusing: %v. Nothing was sent.\n", err)
		return false
	}
	return true
}

func (a *App) checkNewName(name string) bool {
	if err := allowedNewName(name); err != nil {
		fmt.Fprintf(a.Err, "Refusing: %v. Nothing was sent.\n", err)
		return false
	}
	return true
}

// guarded loads the token and runs the account guard (which approves the
// token in the transport gate). Returns ok=false when the caller must stop.
func (a *App) guarded(ctx context.Context, label string) (Secret, UserResult, int, bool) {
	c, u, code, ok := a.loadGuarded(ctx, label, false)
	if !ok {
		return Secret{}, u, code, false
	}
	fmt.Fprintf(a.Out, "Account guard passed (%s). ", expectedLogin)
	printScopes(a, u)
	return c.Access, u, exitOK, true
}

func (a *App) printResult(r APIResult, write bool) Kind {
	k := classify(r)
	fmt.Fprintf(a.Out, "  HTTP status: %d\n", r.Status)
	fmt.Fprintf(a.Out, "  Mapped to: %s -> %s\n", k, meaning(k, write))
	if r.Location != "" {
		fmt.Fprintf(a.Out, "  Location: %s\n", sanitize(r.Location))
	}
	if r.Message != "" {
		fmt.Fprintf(a.Out, "  GitHub message: \"%s\"\n", sanitize(r.Message))
	}
	if r.DocURL != "" {
		fmt.Fprintf(a.Out, "  documentation_url: %s\n", sanitize(r.DocURL))
	}
	for _, e := range r.Errors {
		fmt.Fprintf(a.Out, "  error: %s\n", sanitize(e))
	}
	if r.Repo != nil {
		fmt.Fprintf(a.Out, "  repository: id %d, full_name %s, visibility %s, private %t, archived %t, fork %t\n",
			r.Repo.ID, sanitize(r.Repo.FullName), sanitize(r.Repo.Visibility), r.Repo.Private, r.Repo.Archived, r.Repo.Fork)
	}
	if r.RequestID != "" {
		fmt.Fprintf(a.Out, "  x-github-request-id: %s\n", sanitize(r.RequestID))
	}
	if r.RateRemain != "" || r.RetryAfter != "" {
		fmt.Fprintf(a.Out, "  x-ratelimit-remaining: %s, x-ratelimit-reset: %s, retry-after: %s (reported only, never waited on)\n",
			sanitize(r.RateRemain), sanitize(r.RateReset), sanitize(r.RetryAfter))
	}
	return k
}

func (a *App) cmdState(ctx context.Context, name string, o opts) int {
	if !a.checkName(name) {
		return exitUsage
	}
	tok, _, code, ok := a.guarded(ctx, "state")
	if !ok {
		return code
	}
	fmt.Fprintf(a.Out, "READ: GET %s (redirects not followed)\n", repoPath(name))
	r, err := a.GH.GetRepo(ctx, tok, name)
	if err != nil {
		fmt.Fprintf(a.Err, "FAILED: %v\n", err)
		return exitFailure
	}
	a.printResult(r, false)
	rv, why := revalidate(r, nil, name, o.id)
	fmt.Fprintf(a.Out, "  Revalidation (ADR-0005 item 4): %s %s\n", rv, why)
	var byID *APIResult
	var idErr error
	if o.id > 0 {
		fmt.Fprintf(a.Out, "READ: GET /repositories/%d (redirects not followed)\n", o.id)
		ri, err := a.GH.GetRepoByID(ctx, tok, o.id)
		byID, idErr = &ri, err
		if err != nil {
			fmt.Fprintf(a.Err, "FAILED: %v\n", err)
		} else {
			a.printResult(ri, false)
		}
	}
	st, sw := deleteState(r, nil, byID, idErr)
	fmt.Fprintf(a.Out, "  BR-20 delete-state classification: %s (%s)\n", st, sw)
	if r.Status == 200 || (byID != nil && idErr == nil && byID.Status == 200) {
		return exitOK
	}
	return exitFailure
}

// preflight runs the revalidation GET (unless disabled) and returns the
// current repository and whether the write may be sent.
func (a *App) preflight(ctx context.Context, tok Secret, name string, o opts) (*RepoInfo, bool) {
	if o.noReval {
		fmt.Fprintln(a.Out, "Revalidation SKIPPED (-no-revalidate): probing GitHub's own answer to this write.")
		return nil, true
	}
	fmt.Fprintf(a.Out, "Revalidation: GET %s\n", repoPath(name))
	r, err := a.GH.GetRepo(ctx, tok, name)
	if err == nil {
		a.printResult(r, false)
	}
	rv, why := revalidate(r, err, name, o.id)
	fmt.Fprintf(a.Out, "  Revalidation result: %s %s\n", rv, why)
	if rv != RevalMatch {
		fmt.Fprintln(a.Out, "Write request NOT sent (fail-closed, BR-17).")
		return nil, false
	}
	return r.Repo, true
}

// sendWrite sends one change request, prints the result and returns the
// response, or reports "sent, no response" (BR-20) via sent=true.
func (a *App) sendWrite(label string, do func() (APIResult, error)) (APIResult, Kind, bool, error) {
	fmt.Fprintf(a.Out, "WRITE: %s\n", label)
	r, err := do()
	var se *SentError
	if errors.As(err, &se) {
		fmt.Fprintf(a.Out, "  Result: SENT, NO RESPONSE (%v)\n", sanitize(se.Err.Error()))
		return r, "", true, err
	}
	if err != nil {
		fmt.Fprintf(a.Err, "  NOT SENT: %v\n", err)
		return r, "", false, err
	}
	return r, a.printResult(r, true), false, nil
}

func exitFor(k Kind) int {
	if k == KindOK {
		return exitOK
	}
	return exitFailure
}

func (a *App) cmdCreate(ctx context.Context, name string) int {
	if !a.checkNewName(name) {
		return exitUsage
	}
	tok, _, code, ok := a.guarded(ctx, "create")
	if !ok {
		return code
	}
	fmt.Fprintf(a.Out, "Pre-check: GET %s (must be 404)\n", repoPath(name))
	r, err := a.GH.GetRepo(ctx, tok, name)
	if err != nil {
		fmt.Fprintf(a.Err, "FAILED: %v. Nothing was created.\n", err)
		return exitFailure
	}
	if r.Status != 404 {
		a.printResult(r, false)
		fmt.Fprintln(a.Err, "Refusing: the name is not free (expected 404). Nothing was created.")
		return exitFailure
	}
	r, k, sent, err := a.sendWrite(`POST /user/repos {"name": "`+name+`", "private": true, "auto_init": false}`,
		func() (APIResult, error) { return a.GH.CreateRepo(ctx, tok, name) })
	if err != nil {
		if sent {
			fmt.Fprintf(a.Out, "Verify with: poc4 state %s\n", name)
		}
		return exitFailure
	}
	if k == KindOK && r.Repo != nil {
		fmt.Fprintf(a.Out, "Created %s (id %d). Keep this id for later -id checks.\n", sanitize(r.Repo.FullName), r.Repo.ID)
	}
	return exitFor(k)
}

func (a *App) cmdArchive(ctx context.Context, name string, archive bool, o opts) int {
	if !a.checkName(name) {
		return exitUsage
	}
	tok, _, code, ok := a.guarded(ctx, "archive")
	if !ok {
		return code
	}
	cur, ok := a.preflight(ctx, tok, name, o)
	if !ok {
		return exitFailure
	}
	if cur != nil && cur.Archived == archive {
		fmt.Fprintf(a.Out, "Already archived=%t; request NOT sent.\n", archive)
		return exitOK
	}
	_, k, _, err := a.sendWrite(fmt.Sprintf(`PATCH %s {"archived": %t}`, repoPath(name), archive),
		func() (APIResult, error) { return a.GH.PatchRepo(ctx, tok, name, "archived", archive) })
	if err != nil {
		fmt.Fprintf(a.Out, "Verify with: poc4 state %s\n", name)
		return exitFailure
	}
	return exitFor(k)
}

func visibilityWarning(w io.Writer, target string) {
	if target == "private" {
		fmt.Fprintln(w, "Warning (BR-06): making a repository private can lose stars and watchers and detach forks;")
		fmt.Fprintln(w, "on GitHub Free it unpublishes the GitHub Pages site, and a custom domain left pointing to it can be taken over.")
		return
	}
	fmt.Fprintln(w, "Warning (BR-07): making a repository public exposes ALL its content and history to everyone,")
	fmt.Fprintln(w, "including any secret ever committed. RepOps does not scan for secrets in the MVP.")
}

func (a *App) cmdVisibility(ctx context.Context, name, target string, o opts) int {
	if target != "public" && target != "private" {
		fmt.Fprint(a.Err, usage)
		return exitUsage
	}
	if !a.checkName(name) {
		return exitUsage
	}
	tok, _, code, ok := a.guarded(ctx, "visibility")
	if !ok {
		return code
	}
	visibilityWarning(a.Out, target)
	cur, ok := a.preflight(ctx, tok, name, o)
	if !ok {
		return exitFailure
	}
	if cur != nil {
		switch {
		case strings.EqualFold(cur.Visibility, target):
			fmt.Fprintf(a.Out, "Skipped (BR-13): already %s. Request NOT sent.\n", target)
			return exitOK
		case cur.Fork:
			fmt.Fprintln(a.Out, "Skipped (BR-13): fork: visibility cannot be changed. Request NOT sent.")
			return exitOK
		case cur.Archived:
			fmt.Fprintln(a.Out, "Note: the repository is ARCHIVED; attempting and reporting GitHub's answer (BR-13, BR-Q2).")
		}
	}
	_, k, sent, err := a.sendWrite(fmt.Sprintf(`PATCH %s {"visibility": "%s"}`, repoPath(name), target),
		func() (APIResult, error) { return a.GH.PatchRepo(ctx, tok, name, "visibility", target) })
	if sent {
		r, gerr := a.GH.GetRepo(ctx, tok, name)
		st, why := visibilityState(r, gerr, target)
		a.reportBR20(st, why)
		return exitFailure
	}
	if err != nil {
		return exitFailure
	}
	return exitFor(k)
}

func (a *App) cmdRename(ctx context.Context, name, newName string, o opts) int {
	if !a.checkName(name) || !a.checkNewName(newName) {
		return exitUsage
	}
	if name == newName {
		fmt.Fprintln(a.Err, "Refusing: the new name equals the current name.")
		return exitUsage
	}
	tok, _, code, ok := a.guarded(ctx, "rename")
	if !ok {
		return code
	}
	cur, ok := a.preflight(ctx, tok, name, o)
	if !ok {
		return exitFailure
	}
	r, k, _, err := a.sendWrite(fmt.Sprintf(`PATCH %s {"name": "%s"}`, repoPath(name), newName),
		func() (APIResult, error) { return a.GH.PatchRepo(ctx, tok, name, "name", newName) })
	if err != nil {
		fmt.Fprintf(a.Out, "Verify with: poc4 state %s  and  poc4 state %s\n", name, newName)
		return exitFailure
	}
	if k == KindOK {
		id := int64(0)
		if r.Repo != nil {
			id = r.Repo.ID
		} else if cur != nil {
			id = cur.ID
		}
		fmt.Fprintf(a.Out, "Renamed. Old name: %s/%s; new name: %s/%s; id %d.\n", expectedLogin, name, expectedLogin, newName, id)
	}
	return exitFor(k)
}

func (a *App) cmdDelete(ctx context.Context, name string, o opts) int {
	if !a.checkName(name) {
		return exitUsage
	}
	tok, u, code, ok := a.guarded(ctx, "delete")
	if !ok {
		return code
	}
	if !hasScope(u.Scopes, "delete_repo") {
		fmt.Fprintln(a.Err, "Refusing: the token lacks the delete_repo scope. Run \"upgrade\" first. Nothing was sent.")
		return exitFailure
	}
	cur, ok := a.preflight(ctx, tok, name, o)
	if !ok {
		return exitFailure
	}
	id := o.id
	if id == 0 && cur != nil {
		id = cur.ID
	}
	_, k, sent, err := a.sendWrite("DELETE "+repoPath(name),
		func() (APIResult, error) { return a.GH.DeleteRepo(ctx, tok, name) })
	if err != nil && !sent {
		return exitFailure
	}
	if sent || k == KindOK {
		label := "Follow-up state check"
		if sent {
			label = "BR-20 state check (ambiguous result)"
		}
		fmt.Fprintf(a.Out, "%s: GET %s", label, repoPath(name))
		if id > 0 {
			fmt.Fprintf(a.Out, " and GET /repositories/%d", id)
		}
		fmt.Fprintln(a.Out)
		byName, nerr := a.GH.GetRepo(ctx, tok, name)
		if nerr == nil {
			fmt.Fprintf(a.Out, "  GET by name: HTTP %d\n", byName.Status)
		}
		var byID *APIResult
		var idErr error
		if id > 0 {
			ri, e := a.GH.GetRepoByID(ctx, tok, id)
			byID, idErr = &ri, e
			if e == nil {
				fmt.Fprintf(a.Out, "  GET by id: HTTP %d\n", ri.Status)
			}
		}
		st, why := deleteState(byName, nerr, byID, idErr)
		if sent {
			a.reportBR20(st, why)
			if st == StateApplied {
				return exitOK
			}
			return exitFailure
		}
		fmt.Fprintf(a.Out, "  Deleted-state classification: %s (%s)\n", st, why)
	}
	return exitFor(k)
}

func (a *App) reportBR20(st State, why string) {
	switch st {
	case StateApplied:
		fmt.Fprintf(a.Out, "  BR-20 outcome: succeeded (state shows the change applied: %s)\n", why)
	case StateNotApplied:
		fmt.Fprintf(a.Out, "  BR-20 outcome: failed (state shows the change not applied: %s)\n", why)
	default:
		fmt.Fprintf(a.Out, "  BR-20 outcome: unknown, verify on GitHub (%s)\n", why)
	}
}

// cmdSizecheck measures --bare vs --mirror for a PUBLIC repository,
// anonymously (no token, no guard), each step with its own timeout.
// Ctrl+C or a timeout kills the git process tree; temp copies are removed.
func (a *App) cmdSizecheck(ctx context.Context, repo string, timeout time.Duration) int {
	if !publicRepo.MatchString(repo) || strings.Contains(repo, "..") {
		fmt.Fprintf(a.Err, "Invalid repository %q (expected owner/name).\n", sanitize(repo))
		return exitUsage
	}
	g := &gitRunner{Git: a.Git, BaseEnv: a.BaseEnv, caFile: a.caFile}
	v, err := g.gitVersion(ctx)
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return exitFailure
	}
	base := a.remoteBase
	if base == "" {
		base = githubScope
	}
	url := base + repo + ".git"
	dir, err := os.MkdirTemp("", "repops-poc4-size-")
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return exitFailure
	}
	defer os.RemoveAll(dir)
	fmt.Fprintf(a.Out, "%s. Remote (anonymous, read-only, no token): %s. Per-step timeout: %s.\n", sanitize(v), sanitize(url), timeout)

	step := func(label string, dirArg string, args ...string) ([]byte, bool) {
		fmt.Fprintf(a.Out, "Step: %s ...\n", label)
		sctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		start := time.Now()
		out, stderr, err := g.runGit(sctx, dirArg, args...)
		el := time.Since(start).Round(100 * time.Millisecond)
		switch {
		case ctx.Err() != nil:
			fmt.Fprintf(a.Err, "  INTERRUPTED after %s (git process tree killed).\n", el)
			return nil, false
		case errors.Is(sctx.Err(), context.DeadlineExceeded):
			fmt.Fprintf(a.Err, "  TIMED OUT after %s (git process tree killed).\n", el)
			return nil, false
		case err != nil:
			fmt.Fprintf(a.Err, "  FAILED after %s: %s\n", el, cleanStderr(stderr))
			return nil, false
		}
		fmt.Fprintf(a.Out, "  done in %s\n", el)
		return out, true
	}

	out, ok := step("git ls-remote (ref counts only)", "", "ls-remote", "--", url)
	if !ok {
		return a.sizeFail(ctx)
	}
	fmt.Fprintf(a.Out, "  advertised refs: %s\n", countRefs(string(out)))
	sizes := map[string]int64{}
	for _, mode := range []string{"--bare", "--mirror"} {
		target := filepath.Join(dir, strings.TrimPrefix(mode, "--"))
		if _, ok := step("git clone "+mode, dir, "clone", mode, "--quiet", "--", url, target); !ok {
			return a.sizeFail(ctx)
		}
		refs, _, _ := g.runGit(ctx, "", "--git-dir="+target, "for-each-ref", "--format=%(refname)")
		sizes[mode] = dirSize(target)
		fmt.Fprintf(a.Out, "  %-8s size %s (%d bytes), local refs: %s\n", mode, human(sizes[mode]), sizes[mode], countRefs(string(refs)))
	}
	if sizes["--bare"] > 0 {
		fmt.Fprintf(a.Out, "Ratio --mirror / --bare: %.2f\n", float64(sizes["--mirror"])/float64(sizes["--bare"]))
	}
	fmt.Fprintln(a.Out, "Temporary copies removed.")
	return exitOK
}

func (a *App) sizeFail(ctx context.Context) int {
	fmt.Fprintln(a.Err, "sizecheck incomplete; temporary copies removed.")
	if ctx.Err() != nil {
		return exitCancelled
	}
	return exitFailure
}
