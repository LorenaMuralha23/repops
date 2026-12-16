package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

// UC-05 slice 7, part 3: "repops delete" through the dispatcher with the real
// copier, the real delete operation and the real executor, on the local TLS git
// server of gitcopytest (plan §9.3). The GitHub side is the fake repository
// gateway; nothing leaves loopback. A missing git fails the tests (A-7).

const owner5 = listLogin

// realRig is the local git server over <root>/<owner>/<name>.git and a copier
// pointed at it. The server's credential is the session token of the fake
// selection step, so a clone only works if the executor handed the copier the
// run's token.
type realRig struct {
	t      *testing.T
	root   string
	srv    *gitcopytest.Server
	c      *gitcopy.Copier
	starts atomic.Int32
	tmp    string
}

// realEnv is the environment of the test's own plain git (never the copier's): no
// inherited GIT_* variable, no user or system configuration, a fixed identity.
func realEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); !strings.HasPrefix(strings.ToUpper(k), "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
}

func plain(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return runGitReal(t, realEnv(), dir, args...)
}

// seedRepo creates <root>/<owner>/<name>.git: "full" has branches main and
// feature/x, a lightweight tag v0 and an annotated tag v1; "plain" has one commit
// on main; "empty" has no reference.
func seedRepo(t *testing.T, root, name, kind string) string {
	t.Helper()
	bare := filepath.Join(root, owner5, name+".git")
	if err := os.MkdirAll(filepath.Dir(bare), 0o755); err != nil {
		t.Fatal(err)
	}
	if kind == "empty" {
		plain(t, root, "init", "-q", "--bare", bare)
		return bare
	}
	work := t.TempDir()
	plain(t, work, "init", "-q", "-b", "main")
	commit := func(file string) {
		if err := os.WriteFile(filepath.Join(work, file), []byte("content of "+file+" in "+name), 0o600); err != nil {
			t.Fatal(err)
		}
		plain(t, work, "add", file)
		plain(t, work, "commit", "-q", "-m", "add "+file)
	}
	commit("a.txt")
	if kind == "full" {
		plain(t, work, "tag", "v0")
		plain(t, work, "branch", "feature/x")
		commit("b.txt")
		plain(t, work, "tag", "-a", "v1", "-m", "annotated")
	}
	plain(t, root, "clone", "-q", "--bare", work, bare)
	return bare
}

// refsOf is the heads and tags of a bare repository, object ID and name, one per
// line, sorted by git; an annotated tag shows its tag object (unpeeled).
func refsOf(t *testing.T, bare string) string {
	t.Helper()
	return plain(t, "", "--git-dir="+bare, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags")
}

// newRealRig starts the server over a fresh root with the named repositories
// (kind by name: "alpha" full, "epsilon" empty, anything else plain) and a copier
// for it. The temporary location is redirected, so leftover isolation folders are
// seen, and proxies are bypassed (QA-P5-14).
func newRealRig(t *testing.T, modes map[string]gitcopytest.Mode, names ...string) *realRig {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is missing from PATH: %v", err)
	}
	tmp, err := os.MkdirTemp("", "repops-test-tmp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMPDIR", tmp)
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(k, "")
	}
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("no_proxy", "127.0.0.1,localhost")
	rg := &realRig{t: t, tmp: tmp, root: t.TempDir()}
	for _, n := range names {
		kind := map[string]string{"alpha": "full", "epsilon": "empty"}[n]
		if kind == "" {
			kind = "plain"
		}
		seedRepo(t, rg.root, n, kind)
	}
	srv, err := gitcopytest.NewServer(rg.root, gitcopytest.ServerOptions{Token: sentinelAccess, Modes: modes})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	rg.srv = srv
	c, err := gitcopytest.New(gitcopytest.Options{ScopeBase: srv.URL() + "/", CAFile: srv.CAFile(),
		OnStart: func(int) { rg.starts.Add(1) }, LowSpeedTime: 120 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	rg.c = c
	t.Cleanup(func() {
		if left, _ := filepath.Glob(filepath.Join(tmp, "repops-git-*")); len(left) != 0 {
			t.Errorf("isolation folders left in the temporary location: %v", left)
		}
	})
	return rg
}

func (g *realRig) bare(name string) string { return filepath.Join(g.root, owner5, name+".git") }

// refRequests counts the reference advertisements the server answered for name.
func (g *realRig) refRequests(name string) int {
	n := 0
	for _, r := range g.srv.Requests() {
		if r.Method == "GET" && strings.HasSuffix(r.Path, "/"+owner5+"/"+name+".git/info/refs") {
			n++
		}
	}
	return n
}

func (g *realRig) anyRequestFor(name string) bool {
	for _, r := range g.srv.Requests() {
		if strings.Contains(r.Path, "/"+name+".git/") {
			return true
		}
	}
	return false
}

// runCopy drives a whole run with a copy into dest and returns the finished run;
// answer is the typed confirmation.
func (g *realRig) runCopy(t *testing.T, su delSetup, dest, answer string) (*visRun, visResult) {
	t.Helper()
	su.fake, su.copier, su.git = true, g.c, g.c
	if su.goos == "" {
		su.goos = runtime.GOOS
	}
	r := startDelete(t, su)
	items := len(su.snaps)
	r.ask(promptCopyChoice, 1, "copy\n")
	r.ask(promptFolder, 1, dest+"\n")
	r.ask(deleteConfirmPrompt(items), 1, answer)
	return r, r.wait()
}

// destInTemp is a destination whose last level is missing (the copy creates it)
// and whose name has a space and non-ASCII characters.
func destInTemp(t *testing.T) string {
	return filepath.Join(t.TempDir(), "out dir "+string(rune(0xe9))+string(rune(0x4e2d)))
}

// subSnaps picks listed repositories by name, in the order given (the view
// would show them sorted; the tests pass them sorted).
func subSnaps(names ...string) []model.RepoSnapshot {
	var out []model.RepoSnapshot
	for _, n := range names {
		for _, s := range f5Listed() {
			if s.Name == n {
				out = append(out, s)
			}
		}
	}
	return out
}

// --- AC-15 ------------------------------------------------------------------

// shellRun runs lines in every shell of the test machine: PowerShell 7 and
// Windows PowerShell when present, and cmd, on Windows; sh elsewhere. Each shell
// run replaces RESTORED_DIR in the lines with its own number, so a second shell
// never meets the folder of the first. It returns how many runs there were.
func shellRun(t *testing.T, lines []string, env []string) (runs int) {
	t.Helper()
	numbered := func() []string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = strings.ReplaceAll(l, "RESTORED_DIR", fmt.Sprint(runs))
		}
		return out
	}
	if runtime.GOOS != "windows" {
		sh, err := exec.LookPath("sh")
		if err != nil {
			t.Skip("not verified: sh is not installed")
		}
		file := filepath.Join(neutralTemp(t), "run.sh")
		if err := os.WriteFile(file, []byte("set -e\n"+strings.Join(numbered(), "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(sh, file)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("sh failed: %v\n%s", err, out)
		}
		return 1
	}
	for _, program := range []string{"pwsh", "powershell"} {
		path, err := exec.LookPath(program)
		if err != nil {
			continue
		}
		var script []string
		for _, l := range numbered() {
			script = append(script, l, "if ($LASTEXITCODE -ne 0) { exit 1 }")
		}
		file := filepath.Join(neutralTemp(t), "run.ps1")
		body := append([]byte{0xef, 0xbb, 0xbf}, []byte(strings.Join(script, "\r\n")+"\r\n")...)
		if err := os.WriteFile(file, body, 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(path, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s failed: %v\n%s", program, err, out)
		}
		t.Logf("ran the printed lines in %s", program)
		runs++
	}
	if runs == 0 {
		t.Skip("not verified: no PowerShell is installed")
	}
	for _, l := range numbered() {
		cmd := cmdCommand(l)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cmd failed on %s: %v\n%s", l, err, out)
		}
	}
	t.Logf("ran the printed lines in cmd")
	runs++
	return runs
}

// printedCommands are the three command lines of the report, trimmed.
func printedCommands(t *testing.T, stdout string) (clone, all, tags string) {
	t.Helper()
	for _, l := range strings.Split(stdout, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "git clone "):
			clone = l
		case strings.HasSuffix(l, " --all"):
			all = l
		case strings.HasSuffix(l, " --tags"):
			tags = l
		}
	}
	if clone == "" || all == "" || tags == "" {
		t.Fatalf("the restore commands are missing:\n%s", stdout)
	}
	if strings.Count(stdout, "Restore and re-publish a copy:") != 1 {
		t.Fatalf("the restore text appears %d times", strings.Count(stdout, "Restore and re-publish a copy:"))
	}
	return clone, all, tags
}

func quoteFor(path string) string {
	if runtime.GOOS == "windows" {
		return `"` + path + `"`
	}
	return "'" + path + "'"
}

func TestDeleteWithACopyThroughDispatchRealGit(t *testing.T) { // AC-15, FR-24, FR-25, BR-08, BR-10
	rig := newRealRig(t, nil, "alpha", "epsilon")
	wantAlpha := refsOf(t, rig.bare("alpha"))
	snaps := subSnaps("alpha", "epsilon")
	rg := &testfakes.Repository{}
	scriptDeletes(rg, true, snaps...)
	// The order of the requests, from the server's log at each fake request: the
	// first revalidation comes before any git request for the repository, the
	// final one after the clone, the verification and the reference check, and
	// nothing happens between the final read and the deletion.
	type event struct {
		method, name string
		refs         int
	}
	var events []event
	rg.OnCall = func(_ context.Context, method string) error {
		last := rg.Calls[len(rg.Calls)-1]
		events = append(events, event{method, last.Name, rig.refRequests(last.Name)})
		return nil
	}
	dest := destInTemp(t)
	r, res := rig.runCopy(t, delSetup{snaps: snaps, repos: rg}, dest, "2\n")
	if res.code != ExitSuccess {
		t.Fatalf("exit %d; stderr:\n%s\nstdout:\n%s", res.code, res.stderr, res.stdout)
	}
	want := []event{{"GetRepository", "alpha", 0}, {"GetRepository", "alpha", 3}, {"DeleteRepository", "alpha", 3},
		{"GetRepository", "epsilon", 0}, {"GetRepository", "epsilon", 3}, {"DeleteRepository", "epsilon", 3}}
	if !slices.Equal(events, want) {
		t.Fatalf("events\n got %v\nwant %v", events, want)
	}
	// The copies: bare repositories equal to the server's, no leftover temporary folder.
	if got := listNames(t, dest); !slices.Equal(got, []string{"alpha", "epsilon"}) {
		t.Fatalf("destination holds %v", got)
	}
	alpha, epsilon := filepath.Join(dest, "alpha"), filepath.Join(dest, "epsilon")
	if got := refsOf(t, alpha); got != wantAlpha {
		t.Fatalf("alpha's references\n got %s\nwant %s", got, wantAlpha)
	}
	if got := refsOf(t, epsilon); got != "" {
		t.Fatalf("epsilon's references %q, want none", got)
	}
	for _, p := range []string{alpha, epsilon} {
		if got := plain(t, "", "--git-dir="+p, "rev-parse", "--is-bare-repository"); got != "true" {
			t.Fatalf("%s is not a bare repository", p)
		}
	}
	// Both are succeeded with their absolute copy paths; the restore text appears once.
	mustContain(t, res.stdout, "Succeeded (2)", "      local copy: "+alpha+"\n", "      local copy: "+epsilon+"\n", "  succeeded: 2")
	if strings.Contains(res.stdout, "incomplete copy folder") {
		t.Fatal("an incomplete folder in the report")
	}
	clone, all, tags := printedCommands(t, res.stdout)
	// Every request carried the run's token and none went to another path.
	for _, q := range rig.srv.Requests() {
		if !q.AuthValid {
			t.Fatalf("a request without the credential: %+v", q)
		}
	}
	if rig.starts.Load() == 0 || len(r.repos.Calls) != 6 {
		t.Fatalf("%d git processes, %d repository requests", rig.starts.Load(), len(r.repos.Calls))
	}

	// The printed lines, run in the machine's real shell(s): the clone line gives a
	// working copy with both branches as remote-tracking branches and both tags;
	// the two re-publish lines push to a throwaway bare remote, without and with
	// safe.bareRepository=explicit (in effect: the control, with the old -C form,
	// fails).
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprintf("shell, explicit=%v", explicit), func(t *testing.T) {
			if explicit {
				requireExplicit(t)
			}
			base := neutralTemp(t)
			remote := filepath.Join(base, "remote.git")
			restored := filepath.Join(base, "restored")
			plain(t, base, "init", "-q", "--bare", remote)
			sub := func(l string) string {
				l = strings.Replace(l, "NEW_FOLDER", quoteFor(restored+"RESTORED_DIR"), 1)
				return strings.Replace(l, "NEW_REMOTE_URL", quoteFor(remote), 1)
			}
			env := gitEnv(explicit)
			runs := shellRun(t, []string{sub(clone)}, env)
			for i := range runs {
				dir := fmt.Sprintf("%s%d", restored, i)
				branches := runGitReal(t, gitEnv(false), "", "-C", dir, "branch", "-r", "--format=%(refname:short)")
				tagList := runGitReal(t, gitEnv(false), "", "-C", dir, "tag", "--list")
				for _, w := range []string{"origin/main", "origin/feature/x"} {
					if !strings.Contains(branches, w) {
						t.Errorf("the restored copy %d lacks %s: %q", i, w, branches)
					}
				}
				if !slices.Equal(strings.Fields(tagList), []string{"v0", "v1"}) {
					t.Errorf("tags %q", tagList)
				}
			}
			shellRun(t, []string{sub(all), sub(tags)}, env)
			if got := remoteRefs(t, remote); got != "refs/heads/feature/x\nrefs/heads/main\nrefs/tags/v0\nrefs/tags/v1" {
				t.Errorf("the remote holds %q", got)
			}
			if explicit {
				old := exec.Command("git", "-C", alpha, "push", remote, "--all")
				old.Env = gitEnv(true)
				if out, err := old.CombinedOutput(); err == nil || !strings.Contains(string(out), "safe.bareRepository") {
					t.Errorf("the -C control did not fail on safe.bareRepository: %v\n%s", err, out)
				}
			}
		})
	}
}

// --- AC-16 and AC-37 (copier part) ---------------------------------------------

func TestDeleteACopyThatFailsDoesNotDeleteAndTheOthersGo(t *testing.T) { // AC-16, FR-25, FR-26, BR-10, BR-11
	rig := newRealRig(t, map[string]gitcopytest.Mode{"beta": {Status: 500}}, "alpha", "beta", "epsilon")
	snaps := subSnaps("alpha", "beta", "epsilon")
	rg := &testfakes.Repository{}
	scriptDeletes(rg, true, snaps[0])
	rg.Reads = append(rg.Reads, testfakes.RepoReply{State: delRepoState(snaps[1])}) // beta: the first read only
	scriptDeletes(rg, true, snaps[2])
	dest := destInTemp(t)
	_, res := rig.runCopy(t, delSetup{snaps: snaps, repos: rg}, dest, "3\n")
	if res.code != ExitPartial {
		t.Fatalf("exit %d, want 3; stderr:\n%s\nstdout:\n%s", res.code, res.stderr, res.stdout)
	}
	want := []string{"GET alpha", "GET alpha", "DELETE alpha", "GET beta", "GET epsilon", "GET epsilon", "DELETE epsilon"}
	if got := delRequests(rg); !slices.Equal(got, want) {
		t.Fatalf("requests\n got %v\nwant %v", got, want)
	}
	mustContain(t, res.stdout, "Failed (1)", "reason: local copy failed", "detail: ", "incomplete copy folder: "+filepath.Join(dest, "beta.repops-incomplete"),
		"  succeeded: 2", "  failed: 1")
	if got := listNames(t, dest); !slices.Equal(got, []string{"alpha", "beta.repops-incomplete", "epsilon"}) {
		t.Fatalf("destination holds %v", got)
	}
	if strings.Contains(res.stdout, filepath.Join(dest, "beta")+"\n") {
		t.Fatal("a copy path for the failed repository")
	}
}

func TestDeleteAnExistingIncompleteFolderFailsThatRepositoryOnly(t *testing.T) { // AC-37, AC-25
	rig := newRealRig(t, nil, "alpha", "epsilon")
	snaps := subSnaps("alpha", "epsilon")
	dest := destInTemp(t)
	leftover := filepath.Join(dest, "alpha.repops-incomplete")
	if err := os.MkdirAll(leftover, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(leftover, "marker.txt")
	if err := os.WriteFile(marker, []byte("an earlier run"), 0o600); err != nil {
		t.Fatal(err)
	}
	rg := &testfakes.Repository{}
	rg.Reads = append(rg.Reads, testfakes.RepoReply{State: delRepoState(snaps[0])}) // alpha: the first read only
	scriptDeletes(rg, true, snaps[1])
	_, res := rig.runCopy(t, delSetup{snaps: snaps, repos: rg}, dest, "2\n")
	if res.code != ExitPartial {
		t.Fatalf("exit %d; stdout:\n%s", res.code, res.stdout)
	}
	mustContain(t, res.stdout, "reason: local copy failed", "incomplete copy folder already exists", "incomplete copy folder: "+leftover)
	if b, err := os.ReadFile(marker); err != nil || string(b) != "an earlier run" {
		t.Fatalf("the earlier folder was touched: %v %q", err, b)
	}
	if _, err := os.Lstat(filepath.Join(dest, "alpha")); err == nil {
		t.Fatal("alpha was copied")
	}
	if got := delRequests(rg); slices.Contains(got, "DELETE alpha") {
		t.Fatalf("alpha was deleted: %v", got)
	}
}

// --- a repository that changes between the copy and the final read (slice 5 Q3, AC-27, AC-30 (4)) ---

func TestDeleteChangedAfterTheCopyGetsNoDelete(t *testing.T) {
	alpha := subSnaps("alpha")[0]
	cases := []struct {
		name    string
		final   testfakes.RepoReply // the final revalidation read
		wantErr string
	}{
		{"recreated: another identifier", testfakes.RepoReply{State: func() ports.RepoState { s := delRepoState(alpha); s.ID = 999; return s }()}, ""},
		{"renamed: another name", testfakes.RepoReply{State: func() ports.RepoState { s := delRepoState(alpha); s.Name = "alpha-renamed"; return s }()}, ""},
		{"transferred: another owner", testfakes.RepoReply{State: func() ports.RepoState { s := delRepoState(alpha); s.Owner = "someone-else"; return s }()}, ""},
		{"visibility changed", testfakes.RepoReply{State: stateFor(alpha, "public")}, ""},
		{"became a fork", testfakes.RepoReply{State: func() ports.RepoState { s := delRepoState(alpha); s.IsFork = ports.FlagOf(true); return s }()}, ""},
		{"moved (301)", testfakes.RepoReply{Err: &ports.UnexpectedError{Status: 301, Step: ports.StepRepositoryRead}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rig := newRealRig(t, nil, "alpha")
			rg := &testfakes.Repository{}
			rg.Reads = []testfakes.RepoReply{{State: delRepoState(alpha)}, tc.final}
			dest := destInTemp(t)
			_, res := rig.runCopy(t, delSetup{snaps: []model.RepoSnapshot{alpha}, repos: rg}, dest, "1\n")
			if res.code != ExitFailure {
				t.Fatalf("exit %d; stdout:\n%s", res.code, res.stdout)
			}
			if got := delRequests(rg); !slices.Equal(got, []string{"GET alpha", "GET alpha"}) {
				t.Fatalf("requests %v: a deletion was sent", got)
			}
			mustContain(t, res.stdout, "reason: changed since preview", "      local copy: "+filepath.Join(dest, "alpha")+"\n", "  failed: 1")
			if got := refsOf(t, filepath.Join(dest, "alpha")); got != refsOf(t, rig.bare("alpha")) {
				t.Fatal("the reported copy does not match the server")
			}
		})
	}
}

// A first revalidation that finds a change starts no git process and sends no
// request to the git server (AC-30 (4), FR-34).
func TestDeleteChangedAtTheFirstReadCopiesNothing(t *testing.T) { // AC-30 (4), AC-21
	alpha := subSnaps("alpha")[0]
	cases := map[string]testfakes.RepoReply{
		"renamed (301)": {Err: &ports.UnexpectedError{Status: 301, Step: ports.StepRepositoryRead}},
		"recreated":     {State: func() ports.RepoState { s := delRepoState(alpha); s.ID = 999; return s }()},
		"transferred":   {State: func() ports.RepoState { s := delRepoState(alpha); s.Owner = "someone-else"; return s }()},
		"gone (404)":    {Err: &ports.UnexpectedError{Status: 404, Step: ports.StepRepositoryRead}},
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			rig := newRealRig(t, nil, "alpha")
			rg := &testfakes.Repository{Reads: []testfakes.RepoReply{reply}}
			dest := destInTemp(t)
			_, res := rig.runCopy(t, delSetup{snaps: []model.RepoSnapshot{alpha}, repos: rg}, dest, "1\n")
			if res.code != ExitFailure {
				t.Fatalf("exit %d; stdout:\n%s", res.code, res.stdout)
			}
			if rig.anyRequestFor("alpha") || rig.starts.Load() != 1 { // only "git --version" ran
				t.Fatalf("a clone started: %d git processes", rig.starts.Load())
			}
			if strings.Contains(res.stdout, "local copy:") {
				t.Fatal("a copy path without a copy")
			}
			if got := delRequests(rg); !slices.Equal(got, []string{"GET alpha"}) {
				t.Fatalf("requests %v", got)
			}
			if _, err := os.Lstat(dest); err == nil {
				if got := listNames(t, dest); len(got) != 0 {
					t.Fatalf("the destination holds %v", got)
				}
			}
		})
	}
}

// pushToServer adds a commit to feature/x of a served repository, with plain git
// on the server's disk (as a push by someone else). A failure is recorded, never
// t.Fatal, because it runs on the server's goroutine.
func pushToServer(bare string, failed *atomic.Value) func() {
	return func() {
		work, err := os.MkdirTemp("", "repops-push-")
		if err != nil {
			failed.Store(err.Error())
			return
		}
		defer os.RemoveAll(work)
		for _, args := range [][]string{{"clone", "-q", bare, "w"}, {"-C", "w", "commit", "-q", "--allow-empty", "-m", "pushed by someone else"},
			{"-C", "w", "push", "-q", "origin", "HEAD:refs/heads/feature/x"}} {
			cmd := exec.Command("git", args...)
			cmd.Dir, cmd.Env = work, realEnv()
			if out, err := cmd.CombinedOutput(); err != nil {
				failed.Store(fmt.Sprintf("git %v: %v: %s", args, err, out))
				return
			}
		}
	}
}

func TestDeleteAPushDuringTheCopyOrAfterItGetsNoDelete(t *testing.T) { // AC-27
	alpha := subSnaps("alpha")[0]
	// Every git command of the copier starts with one GET of the reference
	// advertisement: the clone is the first, the verification the second, the
	// reference check the third.
	cases := []struct {
		name     string
		mutateAt int
		reason   string
		reads    int
		detail   string
	}{
		{"between the clone and the verification", 2, "reason: local copy failed", 1, "copy verification failed"},
		{"after the verified copy, before the reference check", 3, "reason: changed since preview", 1, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var failed atomic.Value
			rig := newRealRig(t, nil, "alpha")
			rig.srv.SetMode("alpha", gitcopytest.Mode{MutateAt: tc.mutateAt, Mutate: pushToServer(rig.bare("alpha"), &failed)})
			before := refsOf(t, rig.bare("alpha"))
			rg := &testfakes.Repository{}
			for range tc.reads {
				rg.Reads = append(rg.Reads, testfakes.RepoReply{State: delRepoState(alpha)})
			}
			dest := destInTemp(t)
			_, res := rig.runCopy(t, delSetup{snaps: []model.RepoSnapshot{alpha}, repos: rg}, dest, "1\n")
			if v := failed.Load(); v != nil {
				t.Fatalf("the push on the server failed: %v", v)
			}
			if refsOf(t, rig.bare("alpha")) == before {
				t.Fatal("the server did not change: the test proves nothing")
			}
			if res.code != ExitFailure {
				t.Fatalf("exit %d; stdout:\n%s", res.code, res.stdout)
			}
			mustContain(t, res.stdout, tc.reason, tc.detail)
			if got := delRequests(rg); slices.Contains(got, "DELETE alpha") {
				t.Fatalf("alpha was deleted: %v", got)
			}
			if tc.mutateAt == 3 {
				mustContain(t, res.stdout, "      local copy: "+filepath.Join(dest, "alpha")+"\n")
			}
		})
	}
}

// --- AC-30 with the real copier ----------------------------------------------

func TestDeleteBatchOfFiveWithACopyOneRefusedDeletion(t *testing.T) { // AC-30 (1), (2), (5), AC-16, FR-28, FR-30
	names := []string{"alpha", "beta", "delta", "epsilon", "gamma"}
	rig := newRealRig(t, nil, names...)
	snaps := subSnaps(names...)
	rg := &testfakes.Repository{}
	scriptDeletes(rg, true, snaps...)
	// The third deletion is refused with a 403 that the probe says is specific to the repository.
	rg.Deletions[2] = testfakes.DeletionReply{Err: &ports.ForbiddenError{Detail: text.Sanitize("Must have admin rights to Repository.")}}
	gw := &testfakes.Gateway{Users: []testfakes.UserReply{user(listLogin, "repo", "delete_repo")}}
	store, _ := connectedAs(listLogin, "repo", "delete_repo")
	dest := destInTemp(t)
	_, res := rig.runCopy(t, delSetup{snaps: snaps, repos: rg, gw: gw, store: store}, dest, "5\n")
	if res.code != ExitPartial {
		t.Fatalf("exit %d; stdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	mustContain(t, res.stdout, "  succeeded: 4", "  failed: 1", "remote authorization refused (HTTP 403)",
		"      local copy: "+filepath.Join(dest, "delta")+"\n")
	if n := rg.CallCount(testfakes.MethodDeleteRepository); n != 5 {
		t.Fatalf("%d deletions for 5 repositories", n)
	}
	if got := listNames(t, dest); !slices.Equal(got, names) {
		t.Fatalf("destination holds %v", got)
	}
	_, report, _ := strings.Cut(res.stdout, "to delete 5 repositories: ")
	if n := strings.Count(report, "\n  "+listLogin+"/"); n != 5 {
		t.Fatalf("%d entries, want one per repository", n)
	}
}

// The stops of AC-30 (6) on repository 3 of 5, with the real operation and the
// real executor; the copier is scripted (the real one is covered above).
func TestDeleteBatchStopsOnRepositoryThreeOfFive(t *testing.T) { // AC-30 (6), FR-36, BR-18
	dest := filepath.Join(t.TempDir(), "backups")
	snaps := subSnaps("alpha", "beta", "delta", "epsilon", "gamma")
	verified := func(i int) execfake.CopyReply {
		return execfake.CopyReply{Result: ports.CopyResult{Status: ports.CopyVerified, CopyPath: filepath.Join(dest, snaps[i].Name)}}
	}
	ok := func(i int, rg *testfakes.Repository, cp *execfake.Copier) {
		rg.Reads = append(rg.Reads, testfakes.RepoReply{State: delRepoState(snaps[i])}, testfakes.RepoReply{State: delRepoState(snaps[i])})
		rg.Deletions = append(rg.Deletions, testfakes.DeletionReply{Deletion: ports.RepositoryDeletion{Status: 204}})
		cp.Copies[snaps[i].ID] = []execfake.CopyReply{verified(i)}
		cp.Refs[snaps[i].ID] = []ports.RefResult{{Status: ports.RefsMatch}}
	}
	third := func(rg *testfakes.Repository, cp *execfake.Copier) { // reads and a verified copy of repository 3
		rg.Reads = append(rg.Reads, testfakes.RepoReply{State: delRepoState(snaps[2])}, testfakes.RepoReply{State: delRepoState(snaps[2])})
		cp.Copies[snaps[2].ID] = []execfake.CopyReply{verified(2)}
		cp.Refs[snaps[2].ID] = []ports.RefResult{{Status: ports.RefsMatch}}
	}
	cases := []struct {
		name     string
		script   func(rg *testfakes.Repository, cp *execfake.Copier, gw *testfakes.Gateway)
		wantCopy bool // repository 3 shows its copy path
	}{
		{"401 on the first read", func(rg *testfakes.Repository, _ *execfake.Copier, _ *testfakes.Gateway) {
			rg.Reads = append(rg.Reads, testfakes.RepoReply{Err: ports.ErrRejected})
		}, false},
		{"rate limit on the first read", func(rg *testfakes.Repository, _ *execfake.Copier, _ *testfakes.Gateway) {
			rg.Reads = append(rg.Reads, testfakes.RepoReply{Err: &ports.RateLimitError{Step: ports.StepRepositoryRead}})
		}, false},
		{"401 from git", func(rg *testfakes.Repository, cp *execfake.Copier, _ *testfakes.Gateway) {
			rg.Reads = append(rg.Reads, testfakes.RepoReply{State: delRepoState(snaps[2])})
			cp.Copies[snaps[2].ID] = []execfake.CopyReply{{Announce: filepath.Join(dest, "delta.repops-incomplete"),
				Result: ports.CopyResult{Status: ports.CopyUnauthorized, TempFolder: filepath.Join(dest, "delta.repops-incomplete")}}}
		}, false},
		{"401 on the deletion", func(rg *testfakes.Repository, cp *execfake.Copier, _ *testfakes.Gateway) {
			third(rg, cp)
			rg.Deletions = append(rg.Deletions, testfakes.DeletionReply{Err: ports.ErrRejected})
		}, true},
		{"global 403 on the deletion", func(rg *testfakes.Repository, cp *execfake.Copier, _ *testfakes.Gateway) {
			third(rg, cp)
			rg.Deletions = append(rg.Deletions, testfakes.DeletionReply{Err: &ports.ForbiddenError{SSO: true, Detail: text.Sanitize("SSO")}})
		}, true},
		{"delete_repo removed", func(rg *testfakes.Repository, cp *execfake.Copier, gw *testfakes.Gateway) {
			third(rg, cp)
			rg.Deletions = append(rg.Deletions, testfakes.DeletionReply{Err: &ports.ForbiddenError{Detail: text.Sanitize("denied")}})
			gw.Users = []testfakes.UserReply{user(listLogin, "repo")}
		}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rg, cp, gw := &testfakes.Repository{}, &execfake.Copier{Copies: map[int64][]execfake.CopyReply{}, Refs: map[int64][]ports.RefResult{}}, &testfakes.Gateway{}
			ok(0, rg, cp)
			ok(1, rg, cp)
			tc.script(rg, cp, gw)
			store, _ := connectedAs(listLogin, "repo", "delete_repo")
			r := startDelete(t, delSetup{fake: true, snaps: snaps, repos: rg, copier: cp, store: store, gw: gw})
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, dest+"\n")
			r.ask(deleteConfirmPrompt(5), 1, "5\n")
			res := r.wait()
			if res.code != ExitPartial {
				t.Fatalf("exit %d, want 3; stdout:\n%s", res.code, res.stdout)
			}
			mustContain(t, res.stdout, "  succeeded: 2", "  failed: 1", "  not executed (not started): 2", "Stopped: ")
			wantPath := "      local copy: " + filepath.Join(dest, "delta") + "\n"
			if got := strings.Contains(res.stdout, wantPath); got != tc.wantCopy {
				t.Errorf("repository 3's copy path shown: %v, want %v", got, tc.wantCopy)
			}
			for _, name := range []string{"epsilon", "gamma"} {
				if slices.Contains(delRequests(rg), "GET "+name) || slices.Contains(delRequests(rg), "DELETE "+name) {
					t.Errorf("%s was started after the stop", name)
				}
			}
			if n := rg.CallCount(testfakes.MethodDeleteRepository); n > 3 {
				t.Errorf("%d deletions", n)
			}
		})
	}
}

// AC-30 (8): a panic in the middle of repository 2's copy gives the partial
// report with its incomplete folder, and after its copy its copy path, with no
// panic value anywhere.
type panicCopier struct {
	ports.LocalCopier
	id       int64
	inCopy   bool // panic in Copy (after announcing a real temporary folder); else in CheckReferences
	panicked atomic.Bool
}

func (p *panicCopier) Copy(ctx context.Context, access ports.Secret, r model.RepoSnapshot, folder string,
	onTemp func(string)) ports.CopyResult {
	if r.ID != p.id || !p.inCopy {
		return p.LocalCopier.Copy(ctx, access, r, folder, onTemp)
	}
	temp := filepath.Join(folder, r.Name+".repops-incomplete")
	_ = os.MkdirAll(temp, 0o755)
	onTemp(temp)
	p.panicked.Store(true)
	panic("PANIC-VALUE " + temp)
}

func (p *panicCopier) CheckReferences(ctx context.Context, access ports.Secret, r model.RepoSnapshot, path string) ports.RefResult {
	if r.ID == p.id && !p.inCopy {
		p.panicked.Store(true)
		panic("PANIC-VALUE " + path)
	}
	return p.LocalCopier.CheckReferences(ctx, access, r, path)
}

func TestDeleteAPanicDuringTheCopyGivesThePartialReport(t *testing.T) { // AC-30 (8), UC-06 AC-17
	for _, inCopy := range []bool{true, false} {
		t.Run(fmt.Sprintf("in the copy=%v", inCopy), func(t *testing.T) {
			rig := newRealRig(t, nil, "alpha", "beta")
			snaps := subSnaps("alpha", "beta")
			rg := &testfakes.Repository{}
			scriptDeletes(rg, true, snaps[0])
			reads := 1
			if !inCopy {
				reads = 1 // beta's final read is never reached
			}
			for range reads {
				rg.Reads = append(rg.Reads, testfakes.RepoReply{State: delRepoState(snaps[1])})
			}
			pc := &panicCopier{LocalCopier: rig.c, id: snaps[1].ID, inCopy: inCopy}
			dest := destInTemp(t)
			su := delSetup{snaps: snaps, repos: rg, fake: true, goos: runtime.GOOS, copier: pc, git: rig.c}
			r := startDelete(t, su)
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, dest+"\n")
			r.ask(deleteConfirmPrompt(2), 1, "2\n")
			res := r.wait()
			if !pc.panicked.Load() {
				t.Fatal("the panic was not reached")
			}
			if res.code != ExitPartial {
				t.Fatalf("exit %d, want 3; stdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
			}
			if strings.Contains(res.stdout+res.stderr, "PANIC-VALUE") {
				t.Fatal("the panic value was printed")
			}
			mustContain(t, res.stderr, crashMessage, "[1/2] ")
			mustContain(t, res.stdout, "  succeeded: 1", "      local copy: "+filepath.Join(dest, "alpha")+"\n")
			if inCopy {
				mustContain(t, res.stdout, "incomplete copy folder: "+filepath.Join(dest, "beta.repops-incomplete"))
			} else {
				mustContain(t, res.stdout, "      local copy: "+filepath.Join(dest, "beta")+"\n")
			}
			if got := delRequests(rg); slices.Contains(got, "DELETE beta") {
				t.Fatalf("beta was deleted: %v", got)
			}
		})
	}
}
