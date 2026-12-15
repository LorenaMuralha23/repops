package copier_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
)

func TestRunLsRemote(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	var obs []copier.Observed
	e.c.Observe(func(o copier.Observed) { obs = append(obs, o) })
	out := e.run(context.Background(), "ls-remote", "--heads", "--tags", "--", e.repoURL("alpha"))
	if !out.Started || out.LaunchErr != nil || out.ExitCode != 0 || out.TimedOut || out.CtxDone {
		t.Fatalf("outcome = %+v", out)
	}
	if len(out.Stderr) != 0 {
		t.Errorf("stderr = %q", out.Stderr)
	}
	refs := refMap(t, string(out.Stdout), "\t")
	for _, r := range []string{"refs/heads/main", "refs/heads/feature/x", "refs/tags/v0", "refs/tags/v1"} {
		if refs[r] == "" {
			t.Errorf("missing %s in %v", r, refs)
		}
	}
	for _, r := range e.srv.Requests() {
		if !strings.HasPrefix(r.Path, "/alpha.git/") || !r.AuthValid {
			t.Errorf("request %+v", r)
		}
	}
	if len(obs) != 1 {
		t.Fatalf("observed %d runs", len(obs))
	}
	if _, err := os.Stat(obs[0].IsoDir); err == nil {
		t.Error("the isolation folder was not removed")
	}
	// The empty repository.
	out = e.run(context.Background(), "ls-remote", "--heads", "--tags", "--", e.repoURL("epsilon"))
	if out.ExitCode != 0 || len(bytes.TrimSpace(out.Stdout)) != 0 {
		t.Errorf("empty repository: exit %d stdout %q stderr %q", out.ExitCode, out.Stdout, out.Stderr)
	}
}

func TestRunWithDoneContextStartsNothing(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	runs := 0
	e.c.Observe(func(copier.Observed) { runs++ })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := e.run(ctx, "ls-remote", "--", e.repoURL("alpha"))
	if out.Started || !out.CtxDone || runs != 0 || len(e.srv.Requests()) != 0 {
		t.Fatalf("outcome %+v runs %d requests %d", out, runs, len(e.srv.Requests()))
	}
}

// RepOps' own timeout ends the process and is never "interrupted" (plan §5.4, §5.7).
func TestRunOwnTimeout(t *testing.T) {
	dir := t.TempDir()
	path := copier.MakeStandin(t, dir, "standin-git", map[string]string{"stdout": "git version 2.40.0\n"})
	c := checkerWith(t, path)
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sleep"), []byte("30"), 0o600); err != nil {
		t.Fatal(err)
	}
	var iso []string
	c.Observe(func(o copier.Observed) { iso = append(iso, o.IsoDir) })
	start := time.Now()
	out := c.RunGit(context.Background(), copier.GitRun{Args: []string{"x"}, Timeout: 300 * time.Millisecond, StdoutCap: 1 << 20})
	if !out.TimedOut || out.CtxDone || out.ExitCode == 0 || !out.Started {
		t.Fatalf("outcome = %+v", out)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Fatalf("took %s", d)
	}
	if len(iso) != 1 {
		t.Fatalf("runs = %d", len(iso))
	}
	if _, err := os.Stat(iso[0]); err == nil {
		t.Error("isolation folder left after the timeout")
	}
}

func TestRunOutputCaps(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	// Standard output over the cap: kept up to the cap, and flagged (the caller fails, never truncates).
	out := e.c.RunGit(context.Background(), copier.GitRun{Args: []string{"ls-remote", "--heads", "--tags", "--", e.repoURL("alpha")},
		Network: true, Token: e.srv.Token(), StdoutCap: 10, Timeout: time.Minute})
	if out.ExitCode != 0 || !out.StdoutOver || len(out.Stdout) != 10 {
		t.Fatalf("exit %d over %v len %d", out.ExitCode, out.StdoutOver, len(out.Stdout))
	}
	out = e.run(context.Background(), "ls-remote", "--heads", "--tags", "--", e.repoURL("alpha"))
	if out.StdoutOver {
		t.Fatal("the cap flag is set under the cap")
	}

	// Standard error keeps its last 1 MiB.
	big := bytes.Repeat([]byte("x"), 3<<20)
	copy(big[len(big)-4:], "TAIL")
	copy(big[:4], "HEAD")
	c := checkerWith(t, copier.MakeStandin(t, t.TempDir(), "standin-git", map[string]string{"stdout": "git version 2.40.0\n", "stderr": string(big)}))
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := c.RunGit(context.Background(), copier.GitRun{Args: []string{"x"}, StdoutCap: 1 << 20, Timeout: time.Minute})
	if len(res.Stderr) != 1<<20 || !bytes.HasSuffix(res.Stderr, []byte("TAIL")) || bytes.Contains(res.Stderr, []byte("HEAD")) {
		t.Fatalf("stderr: len %d suffix %q", len(res.Stderr), res.Stderr[len(res.Stderr)-4:])
	}
}

func TestOnStartIsCalledOncePerProcess(t *testing.T) {
	var mu sync.Mutex
	var pids []int
	e := newEnv(t, func(pid int) { mu.Lock(); pids = append(pids, pid); mu.Unlock() }, 0, nil)
	mu.Lock()
	pids = nil // the CheckGit of newEnv
	mu.Unlock()
	e.run(context.Background(), "ls-remote", "--", e.repoURL("alpha"))
	e.run(context.Background(), "ls-remote", "--", e.repoURL("alpha"))
	mu.Lock()
	defer mu.Unlock()
	if len(pids) != 2 || pids[0] <= 0 || pids[0] == pids[1] {
		t.Fatalf("pids = %v", pids)
	}
}

// blockedClone starts a clone that the server holds after the reference
// advertisement, and returns when it is held. The caller closes release.
type blockedClone struct {
	e       *env
	dest    string
	pid     chan int
	done    chan copier.GitOutcome
	release chan struct{}
	tree    []int
}

func startBlockedClone(t *testing.T, ctx context.Context, cancelDelay time.Duration) *blockedClone {
	t.Helper()
	release := make(chan struct{})
	held := make(chan struct{})
	var once sync.Once
	pid := make(chan int, 8)
	e := newEnv(t, func(p int) { pid <- p }, cancelDelay, map[string]gitcopytest.Mode{
		"alpha": {Block: release, OnBlocked: func() { once.Do(func() { close(held) }) }},
	})
	for len(pid) > 0 {
		<-pid // the CheckGit of newEnv
	}
	b := &blockedClone{e: e, dest: t.TempDir(), pid: pid, done: make(chan copier.GitOutcome, 1), release: release}
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	go func() {
		b.done <- e.run(ctx, "clone", "--bare", "--quiet", "--", e.repoURL("alpha"), b.dest)
	}()
	select {
	case <-held:
	case <-time.After(60 * time.Second):
		t.Fatal("the clone never reached the held request")
	}
	b.tree = descendantsOf(t, <-pid)
	return b
}

func (b *blockedClone) result(t *testing.T, d time.Duration) copier.GitOutcome {
	t.Helper()
	select {
	case out := <-b.done:
		return out
	case <-time.After(d):
		t.Fatalf("the runner did not return within %s", d)
		return copier.GitOutcome{}
	}
}

// AC-22 (process half), QA-Z5-1, QA-Z5-2: cancelling the context during a
// clone ends the whole process tree before the runner returns, reports that
// the parent context was done, leaves no isolation folder and no process that
// holds the destination; a killed clone can leave a partial repository in the
// destination, which holds no credential.
func TestRunCancelEndsTheWholeTree(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := startBlockedClone(t, ctx, 0)
	var iso []string
	b.e.c.Observe(func(o copier.Observed) { iso = append(iso, o.IsoDir) })
	if len(b.tree) < 2 {
		t.Logf("tree at the held request: %v (git alone: no helper seen)", b.tree)
	}
	cancelled := time.Now()
	cancel()
	out := b.result(t, 60*time.Second)
	if d := time.Since(cancelled); d > 15*time.Second {
		t.Errorf("RepOps took %s to end git after the cancellation", d)
	}
	if !out.CtxDone || out.TimedOut || out.ExitCode == 0 || !out.Started {
		t.Fatalf("outcome = %+v", out)
	}
	if alive := waitGone(b.tree, 0); len(alive) != 0 {
		t.Fatalf("processes of the tree still running right after the runner returned: %v of %v", alive, b.tree)
	}
	if out.IsoLeft != "" {
		t.Errorf("isolation folder left: %s", out.IsoLeft)
	}
	for _, d := range iso {
		if _, err := os.Stat(d); err == nil {
			t.Errorf("isolation folder %s still exists", d)
		}
	}
	entries, err := os.ReadDir(b.dest)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, en := range entries {
		names = append(names, en.Name())
	}
	t.Logf("destination after the kill holds %v", names) // QA-Z5-2: can be a partial repository
	if hits, _ := scanDir(t, b.dest, b.e.srv.Token()); len(hits) != 0 {
		t.Errorf("credential in the partial clone: %v", hits)
	}
	if err := os.RemoveAll(b.dest); err != nil {
		t.Errorf("a process still holds the destination: %v", err)
	}
}

// QA-S5-6 / AC-22: git killed by someone else. While the context is not done
// the result says so (unclassified by the caller); while it is done, it says
// "context done" whatever ended git. CancelDelay keeps RepOps' own kill away.
func TestRunExternalKill(t *testing.T) {
	t.Run("context not done", func(t *testing.T) {
		b := startBlockedClone(t, context.Background(), 0)
		wantExit := killWithCode(t, b.tree[0])
		out := b.result(t, 60*time.Second)
		if out.CtxDone || out.TimedOut || out.ExitCode != wantExit {
			t.Fatalf("outcome = %+v, want exit %d", out, wantExit)
		}
		if alive := waitGone(b.tree, 0); len(alive) != 0 {
			t.Fatalf("processes of the tree still running: %v", alive)
		}
		if out.IsoLeft != "" {
			t.Errorf("the job did not empty, so the isolation folder was left: %s", out.IsoLeft)
		}
	})
	t.Run("context done, killed by the test during the delay", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		b := startBlockedClone(t, ctx, 30*time.Second)
		cancel()
		time.Sleep(200 * time.Millisecond)
		wantExit := killWithCode(t, b.tree[0])
		start := time.Now()
		out := b.result(t, 60*time.Second)
		if !out.CtxDone || out.TimedOut || out.ExitCode != wantExit {
			t.Fatalf("outcome = %+v, want exit %d (the test's kill, not RepOps')", out, wantExit)
		}
		if time.Since(start) > 25*time.Second {
			t.Fatalf("RepOps waited for its own delay: %s", time.Since(start))
		}
	})
	t.Run("context done, RepOps ends git after the delay", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		b := startBlockedClone(t, ctx, 500*time.Millisecond)
		cancel()
		out := b.result(t, 60*time.Second)
		if !out.CtxDone || out.ExitCode == 0 {
			t.Fatalf("outcome = %+v", out)
		}
		if alive := waitGone(b.tree, 0); len(alive) != 0 {
			t.Fatalf("processes of the tree still running: %v", alive)
		}
	})
}

func TestRunNoIsolationFolderRemainsAfterRuns(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	var iso []string
	e.c.Observe(func(o copier.Observed) { iso = append(iso, o.IsoDir) })
	for i := 0; i < 3; i++ {
		e.run(context.Background(), "ls-remote", "--", e.repoURL("alpha"))
	}
	e.run(context.Background(), "ls-remote", "--", e.repoURL("missing"))
	for _, d := range iso {
		if _, err := os.Stat(d); err == nil {
			t.Errorf("%s remains", d)
		}
	}
	if len(iso) != 4 {
		t.Errorf("runs = %d", len(iso))
	}
	if filepath.Dir(iso[0]) != filepath.Clean(os.TempDir()) {
		t.Errorf("isolation folder %s not under the temporary location", iso[0])
	}
}

// QA-Z5-1: "Wait" returns before the whole job has ended. A grandchild that
// outlives git (and holds the working folder as its current directory) is ended
// and awaited before the isolation folder is removed, so no "repops-git-*"
// folder is left behind and no process of the run remains.
func TestRunEndsAndAwaitsTheJobBeforeRemovingTheIsolationFolder(t *testing.T) {
	dir := t.TempDir()
	path := copier.MakeStandin(t, dir, "standin-git", map[string]string{"stdout": "git version 2.40.0\n"})
	c := checkerWith(t, path)
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(dir, "spawn"), "1")
	var iso []string
	c.Observe(func(o copier.Observed) { iso = append(iso, o.IsoDir) })
	start := time.Now()
	out := c.RunGit(context.Background(), copier.GitRun{Args: []string{"x"}, Timeout: time.Minute, StdoutCap: 1 << 20})
	if !out.Started || out.ExitCode != 0 || out.CtxDone || out.TimedOut {
		t.Fatalf("outcome = %+v", out)
	}
	if out.IsoLeft != "" {
		t.Errorf("the job did not empty in time: %s", out.IsoLeft)
	}
	if len(iso) != 1 {
		t.Fatalf("runs = %d", len(iso))
	}
	if _, err := os.Stat(iso[0]); err == nil {
		t.Errorf("isolation folder %s was left behind", iso[0])
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("took %s", d)
	}
}
