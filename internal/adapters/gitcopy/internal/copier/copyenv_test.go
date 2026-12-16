package copier_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// ownerName is the owner of every served repository: the production URL shape
// is <scope>/<owner>/<name>.git.
const ownerName = "o"

// ownerEnv is a local server in the production URL shape (<root>/o/<name>.git
// with alpha and epsilon seeded), a copier pointed at it, and a record of every
// git process the copier started (AC-22: no git process of the run remains).
type ownerEnv struct {
	t     *testing.T
	root  string // the server's root
	repos string // <root>/o
	srv   *gitcopytest.Server
	c     *gitcopy.Copier

	mu      sync.Mutex
	pids    []int
	started int
	onStart func(n, pid int) // optional: called after each process start, n is 1-based
}

type ownerOpts struct {
	modes        map[string]gitcopytest.Mode
	cancelDelay  time.Duration
	lowSpeedTime time.Duration
	extraSeed    func(t testing.TB, repos string)
}

func newOwnerEnv(t *testing.T, o ownerOpts) *ownerEnv {
	t.Helper()
	requireGit(t)
	redirectTemp(t)
	noProxy(t)
	e := &ownerEnv{t: t, root: t.TempDir()}
	e.repos = filepath.Join(e.root, ownerName)
	if err := os.Mkdir(e.repos, 0o777); err != nil {
		t.Fatal(err)
	}
	seedAlpha(t, e.repos)
	seedEmpty(t, e.repos)
	if o.extraSeed != nil {
		o.extraSeed(t, e.repos)
	}
	srv, err := gitcopytest.NewServer(e.root, gitcopytest.ServerOptions{Modes: o.modes})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	e.srv = srv
	if o.lowSpeedTime == 0 {
		o.lowSpeedTime = 120 * time.Second
	}
	c, err := gitcopytest.New(gitcopytest.Options{ScopeBase: srv.URL() + "/", CAFile: srv.CAFile(),
		OnStart: e.record, CancelDelay: o.cancelDelay, LowSpeedTime: o.lowSpeedTime})
	if err != nil {
		t.Fatal(err)
	}
	e.c = c
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatalf("CheckGit: %v", err)
	}
	e.mu.Lock()
	e.pids, e.started = nil, 0 // the CheckGit run is not part of a copy
	e.mu.Unlock()
	// AC-22: no git process of the run remains when the test ends.
	t.Cleanup(func() {
		e.mu.Lock()
		pids := append([]int(nil), e.pids...)
		e.mu.Unlock()
		if alive := waitGone(pids, 5*time.Second); len(alive) != 0 {
			t.Errorf("git processes of the run still running: %v", alive)
		}
	})
	return e
}

func (e *ownerEnv) record(pid int) {
	e.mu.Lock()
	e.pids = append(e.pids, pid)
	e.started++
	n, f := e.started, e.onStart
	e.mu.Unlock()
	if f != nil {
		f(n, pid)
	}
}

func (e *ownerEnv) setOnStart(f func(n, pid int)) {
	e.mu.Lock()
	e.onStart = f
	e.mu.Unlock()
}

func (e *ownerEnv) startedCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.started
}

func (e *ownerEnv) allPids() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]int(nil), e.pids...)
}

func (e *ownerEnv) bare(name string) string { return filepath.Join(e.repos, name+".git") }

func snapshotOf(name string) model.RepoSnapshot {
	return model.RepoSnapshot{ID: 1, Owner: ownerName, Name: name}
}

func (e *ownerEnv) secret() ports.Secret { return ports.NewSecret(e.srv.Token()) }

// copy runs Copy and records what onTempFolder saw.
func (e *ownerEnv) copy(ctx context.Context, name, dest string) (res ports.CopyResult, announced []announcement) {
	res = e.c.Copy(ctx, e.secret(), snapshotOf(name), dest, func(p string) {
		_, err := os.Lstat(p)
		announced = append(announced, announcement{path: p, existed: err == nil})
	})
	return res, announced
}

type announcement struct {
	path    string
	existed bool // the folder existed when it was announced (it must not)
}

func (e *ownerEnv) check(ctx context.Context, name, copyPath string) ports.RefResult {
	return e.c.CheckReferences(ctx, e.secret(), snapshotOf(name), copyPath)
}

// gitOut runs plain git (outside the copier) and returns its output; for the
// seeding of the server's disk and the checks of a copy.
func gitOut(t testing.TB, dir string, args ...string) string {
	t.Helper()
	return plainGit(t, dir, args...)
}

// gitRun is plainGit for goroutines other than the test's: it returns the
// output and the error instead of failing the test.
func gitRun(dir string, args ...string) (string, error) {
	g, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	cmd := exec.Command(g, args...)
	cmd.Dir = dir
	env := []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(strings.ToUpper(k), "GIT_") {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

// pushNewCommit points refs/heads/<branch> at a new commit on top of main in
// the bare repository, on the server's disk (not through the server): the
// AC-27 mutation. Safe to call from the server's goroutine; the error is
// reported through fail.
func pushNewCommit(bare, branch string) error {
	tree, err := gitRun(bare, "rev-parse", "refs/heads/main^{tree}")
	if err != nil {
		return err
	}
	c, err := gitRun(bare, "commit-tree", tree, "-p", "refs/heads/main", "-m", "late commit "+branch)
	if err != nil {
		return err
	}
	_, err = gitRun(bare, "update-ref", "refs/heads/"+branch, c)
	return err
}

// commitTree makes a commit on top of main in the bare repository and points
// refs/heads/<branch> at it (plain git, no worktree).
func commitTree(t testing.TB, bare, branch string) {
	t.Helper()
	tree := gitOut(t, bare, "rev-parse", "refs/heads/main^{tree}")
	c := gitOut(t, bare, "commit-tree", tree, "-p", "refs/heads/main", "-m", "late commit "+branch)
	gitOut(t, bare, "update-ref", "refs/heads/"+branch, c)
}

// requireSymlinks skips the case where the machine cannot create a symbolic
// link (Windows without the privilege) and says so: the case is then "not
// verified here". On Unix it is fatal, so CI cannot pass by skipping (QA-S4-6).
func requireSymlinks(t *testing.T) {
	t.Helper()
	d := t.TempDir()
	if err := os.Symlink(d, filepath.Join(d, "probe")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links cannot be created on this machine (%v): not verified here", err)
		}
		t.Fatal(err)
	}
}

func readFile(t testing.TB, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// run runs git through the copier's runner with the token and the scoped header.
func (e *ownerEnv) run(ctx context.Context, args ...string) copier.GitOutcome {
	return e.c.RunGit(ctx, copier.GitRun{Args: args, Network: true, Token: e.srv.Token(), Timeout: 2 * time.Minute,
		StdoutCap: 1 << 20})
}
