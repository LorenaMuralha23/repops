package copier_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

const tempSuffix = ".repops-incomplete"

// copyRefs reads the references of a copy with plain git, for the checks.
func copyRefs(t testing.TB, gitDir string) map[string]string {
	t.Helper()
	return refMap(t, gitOut(t, gitDir, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags"), " ")
}

func entries(t testing.TB, dir string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range des {
		out = append(out, d.Name())
	}
	return out
}

// wantNoEntry fails if the path exists (Lstat: a link counts as existing).
func wantNoEntry(t testing.TB, p string) {
	t.Helper()
	if _, err := os.Lstat(p); err == nil {
		t.Errorf("%s exists", p)
	}
}

// AC-22 results (QA-V86, QA-V87): a verified copy has an absolute path equal
// to <destination>/<name>, different from the temporary folder, no remaining
// temporary folder, no pre-check kind and no text; the folder was announced
// before it was created; the copy holds exactly the remote's branches and tags;
// no credential is in any file of the destination (AC-23); no git process of
// the run remains.
func TestCopyVerifiedContract(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	dest := t.TempDir()
	res, ann := e.copy(context.Background(), "alpha", dest)
	if res.Status != ports.CopyVerified {
		t.Fatalf("result %+v", res)
	}
	want := filepath.Join(dest, "alpha")
	if res.CopyPath != want || !filepath.IsAbs(res.CopyPath) || res.CopyPath == filepath.Join(dest, "alpha"+tempSuffix) {
		t.Errorf("CopyPath %q, want %q", res.CopyPath, want)
	}
	if res.TempFolder != "" || res.PreCheck != 0 || !res.Text.IsEmpty() {
		t.Errorf("a verified result carries more: %+v", res)
	}
	if len(ann) != 1 || ann[0].path != filepath.Join(dest, "alpha"+tempSuffix) || ann[0].existed {
		t.Errorf("announcements %+v: the temporary folder must be announced once, before it exists", ann)
	}
	wantNoEntry(t, filepath.Join(dest, "alpha"+tempSuffix))
	if got := entries(t, dest); !reflect.DeepEqual(got, []string{"alpha"}) {
		t.Errorf("destination holds %v", got)
	}
	// The copy is a bare repository with the remote's four references.
	if got := copyRefs(t, res.CopyPath); len(got) != 4 {
		t.Errorf("copy references %v", got)
	}
	if _, err := os.Stat(filepath.Join(res.CopyPath, "HEAD")); err != nil {
		t.Errorf("not a bare repository: %v", err)
	}
	for _, f := range []string{"a.txt", "b.txt", ".git"} {
		wantNoEntry(t, filepath.Join(res.CopyPath, f)) // no working tree
	}
	if hits, scanned := scanDir(t, dest, e.srv.Token()); scanned == 0 || len(hits) != 0 {
		t.Errorf("scanned %d files, credential in %v", scanned, hits)
	}
	// The three git steps started git: clone, ls-remote, for-each-ref.
	if n := e.startedCount(); n != 3 {
		t.Errorf("%d git processes", n)
	}
	for _, r := range e.srv.Requests() {
		if !r.AuthValid {
			t.Errorf("request without the credential: %+v", r)
		}
	}
}

// H-5, AC-15 epsilon: an empty repository is a success when both lists are
// empty.
func TestCopyEmptyRepositoryIsVerified(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	dest := t.TempDir()
	res, _ := e.copy(context.Background(), "epsilon", dest)
	if res.Status != ports.CopyVerified || res.CopyPath != filepath.Join(dest, "epsilon") {
		t.Fatalf("result %+v", res)
	}
	if got := copyRefs(t, res.CopyPath); len(got) != 0 {
		t.Errorf("references %v", got)
	}
	if r := e.check(context.Background(), "epsilon", res.CopyPath); r.Status != ports.RefsMatch {
		t.Errorf("check %+v", r)
	}
}

// AC-25: an empty target is used (removed by the directory-only removal, then
// the no-replace rename).
func TestCopyUsesAnEmptyTarget(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	dest := t.TempDir()
	if err := os.Mkdir(filepath.Join(dest, "alpha"), 0o777); err != nil {
		t.Fatal(err)
	}
	res, _ := e.copy(context.Background(), "alpha", dest)
	if res.Status != ports.CopyVerified {
		t.Fatalf("result %+v", res)
	}
	if got := copyRefs(t, res.CopyPath); len(got) != 4 {
		t.Errorf("references %v", got)
	}
}

// A pre-check failure starts no git process and creates nothing (AC-22).
func TestCopyPreCheckStartsNoGit(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, "alpha"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, ann := e.copy(context.Background(), "alpha", dest)
	if res.Status != ports.CopyPreCheck || res.PreCheck != ports.PreCheckTargetNotEmpty {
		t.Fatalf("result %+v", res)
	}
	if e.startedCount() != 0 || len(e.srv.Requests()) != 0 || len(ann) != 0 {
		t.Errorf("git processes %d, requests %d, announcements %d", e.startedCount(), len(e.srv.Requests()), len(ann))
	}
	if got := entries(t, dest); !reflect.DeepEqual(got, []string{"alpha"}) || readFile(t, filepath.Join(dest, "alpha")) != "mine" {
		t.Errorf("destination holds %v", got)
	}
}

// AC-22, QA-V88: cancelling during the clone gives "interrupted" (never
// network, local or unclassified), ends the git process tree, and returns the
// temporary folder, which exists while <destination>/<name> does not.
func TestCopyInterruptedDuringTheClone(t *testing.T) {
	release := make(chan struct{})
	held := make(chan struct{})
	e := newOwnerEnv(t, ownerOpts{modes: map[string]gitcopytest.Mode{
		"alpha": {Block: release, OnBlocked: func() { close(held) }}}})
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dest := t.TempDir()
	done := make(chan ports.CopyResult, 1)
	go func() { r, _ := e.copy(ctx, "alpha", dest); done <- r }()
	select {
	case <-held:
	case <-time.After(60 * time.Second):
		t.Fatal("the clone never reached the held request")
	}
	cancel()
	var res ports.CopyResult
	select {
	case res = <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("Copy did not return after the cancel")
	}
	temp := filepath.Join(dest, "alpha"+tempSuffix)
	if res.Status != ports.CopyInterrupted || res.TempFolder != temp || res.CopyPath != "" {
		t.Fatalf("result %+v", res)
	}
	if fi, err := os.Stat(temp); err != nil || !fi.IsDir() {
		t.Errorf("the temporary folder is not on disk: %v", err)
	}
	wantNoEntry(t, filepath.Join(dest, "alpha"))
	if alive := waitGone(e.allPids(), 5*time.Second); len(alive) != 0 {
		t.Errorf("git still running: %v", alive)
	}
}

// AC-22: cancelling during the verification (the ls-remote, then the
// for-each-ref) and during the reference check is also "interrupted".
func TestCopyAndCheckInterruptedAtEveryGitStep(t *testing.T) {
	for _, step := range []struct {
		name string
		n    int // the 1-based git process of the run that is interrupted
	}{{"verification ls-remote", 2}, {"verification for-each-ref", 3}} {
		t.Run(step.name, func(t *testing.T) {
			e := newOwnerEnv(t, ownerOpts{})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e.setOnStart(func(n, _ int) {
				if n == step.n {
					cancel()
				}
			})
			dest := t.TempDir()
			res, _ := e.copy(ctx, "alpha", dest)
			temp := filepath.Join(dest, "alpha"+tempSuffix)
			if res.Status != ports.CopyInterrupted || res.TempFolder != temp {
				t.Fatalf("result %+v", res)
			}
			wantNoEntry(t, filepath.Join(dest, "alpha"))
		})
	}
	for _, step := range []struct {
		name string
		n    int
	}{{"check ls-remote", 1}, {"check for-each-ref", 2}} {
		t.Run(step.name, func(t *testing.T) {
			e := newOwnerEnv(t, ownerOpts{})
			dest := t.TempDir()
			res, _ := e.copy(context.Background(), "alpha", dest)
			if res.Status != ports.CopyVerified {
				t.Fatalf("copy %+v", res)
			}
			before := e.startedCount()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e.setOnStart(func(n, _ int) {
				if n == before+step.n {
					cancel()
				}
			})
			if r := e.check(ctx, "alpha", res.CopyPath); r.Status != ports.RefsInterrupted {
				t.Fatalf("check %+v", r)
			}
			if got := copyRefs(t, res.CopyPath); len(got) != 4 {
				t.Errorf("the check changed the copy: %v", got)
			}
		})
	}
}

// QA-S5-6, AC-22: git killed BY THE TEST (not by RepOps). While the context is
// done the result is "interrupted" with the temporary folder; while it is not
// done the result is "unclassified git failure", the folder is reported and
// nothing is deleted or renamed.
func TestCopyExternalKill(t *testing.T) {
	run := func(t *testing.T, cancelFirst bool) ports.CopyResult {
		release := make(chan struct{})
		held := make(chan struct{})
		delay := time.Duration(0)
		if cancelFirst {
			delay = 30 * time.Second // RepOps' own termination waits; the test's kill comes first
		}
		e := newOwnerEnv(t, ownerOpts{cancelDelay: delay, modes: map[string]gitcopytest.Mode{
			"alpha": {Block: release, OnBlocked: func() { close(held) }}}})
		defer close(release)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		dest := t.TempDir()
		done := make(chan ports.CopyResult, 1)
		go func() { r, _ := e.copy(ctx, "alpha", dest); done <- r }()
		select {
		case <-held:
		case <-time.After(60 * time.Second):
			t.Fatal("the clone never reached the held request")
		}
		pids := e.allPids()
		tree := descendantsOf(t, pids[0])
		if cancelFirst {
			cancel()
			time.Sleep(200 * time.Millisecond)
		}
		killWithCode(t, tree[0])
		var res ports.CopyResult
		select {
		case res = <-done:
		case <-time.After(90 * time.Second):
			t.Fatal("Copy did not return after the kill")
		}
		if res.TempFolder != filepath.Join(dest, "alpha"+tempSuffix) {
			t.Errorf("TempFolder %q", res.TempFolder)
		}
		wantNoEntry(t, filepath.Join(dest, "alpha"))
		return res
	}
	t.Run("context done", func(t *testing.T) {
		if res := run(t, true); res.Status != ports.CopyInterrupted {
			t.Fatalf("result %+v", res)
		}
	})
	t.Run("context not done", func(t *testing.T) {
		if res := run(t, false); res.Status != ports.CopyUnclassified {
			t.Fatalf("result %+v", res)
		}
	})
}

// AC-27: a commit pushed to feature/x after the clone and before the
// verification: the copy fails "copy verification failed" (CopyMismatch), the
// temporary folder is reported, nothing was renamed.
func TestCopyMismatchWhenTheRemoteMovesBeforeVerification(t *testing.T) {
	mutErr := make(chan error, 1)
	e := newOwnerEnv(t, ownerOpts{})
	bare := e.bare("alpha")
	// GET info/refs #1 is the clone's, #2 is the verification's ls-remote.
	e.srv.SetMode("alpha", gitcopytest.Mode{MutateAt: 2, Mutate: func() { mutErr <- pushNewCommit(bare, "feature/x") }})
	dest := t.TempDir()
	res, _ := e.copy(context.Background(), "alpha", dest)
	select {
	case err := <-mutErr:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("the server never ran the mutation")
	}
	if res.Status != ports.CopyMismatch || !strings.Contains(res.Text.String(), "refs/heads/feature/x") {
		t.Fatalf("result %+v", res)
	}
	if res.TempFolder != filepath.Join(dest, "alpha"+tempSuffix) {
		t.Errorf("TempFolder %q", res.TempFolder)
	}
	wantNoEntry(t, filepath.Join(dest, "alpha"))
}

// AC-27: a reference moved, added or removed after the verified copy and before
// the reference check, one case each: "differ", the copy is untouched.
func TestCheckReferencesDetectsEveryChange(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(t *testing.T, bare string)
		want   string // a name that the summary must mention
	}{
		{"new commit on a branch", func(t *testing.T, b string) { commitTree(t, b, "feature/x") }, "refs/heads/feature/x"},
		{"new branch", func(t *testing.T, b string) { commitTree(t, b, "newbranch") }, "refs/heads/newbranch"},
		{"deleted tag", func(t *testing.T, b string) { gitOut(t, b, "tag", "-d", "v0") }, "refs/tags/v0"},
		{"moved tag", func(t *testing.T, b string) {
			gitOut(t, b, "tag", "-f", "v0", "refs/heads/main")
		}, "refs/tags/v0"},
		{"deleted branch", func(t *testing.T, b string) { gitOut(t, b, "branch", "-D", "feature/x") }, "refs/heads/feature/x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newOwnerEnv(t, ownerOpts{})
			dest := t.TempDir()
			res, _ := e.copy(context.Background(), "alpha", dest)
			if res.Status != ports.CopyVerified {
				t.Fatalf("copy %+v", res)
			}
			if r := e.check(context.Background(), "alpha", res.CopyPath); r.Status != ports.RefsMatch {
				t.Fatalf("unchanged remote: %+v", r)
			}
			tc.mutate(t, e.bare("alpha"))
			r := e.check(context.Background(), "alpha", res.CopyPath)
			if r.Status != ports.RefsDiffer || !strings.Contains(r.Text.String(), tc.want) {
				t.Fatalf("check %+v", r)
			}
			if got := copyRefs(t, res.CopyPath); len(got) != 4 {
				t.Errorf("the check changed the copy: %v", got)
			}
		})
	}
}

// The reference check refuses a path that is not the verified copy of this
// repository, before any git process starts (defense in depth).
func TestCheckReferencesValidatesTheCopyPath(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	dest := t.TempDir()
	res, _ := e.copy(context.Background(), "alpha", dest)
	if res.Status != ports.CopyVerified {
		t.Fatalf("copy %+v", res)
	}
	before := e.startedCount()
	file := filepath.Join(dest, "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dest, "beta")
	if err := os.Mkdir(other, 0o777); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{
		"relative":       "alpha",
		"not clean":      dest + string(filepath.Separator) + "." + string(filepath.Separator) + "alpha",
		"other name":     other,
		"missing":        filepath.Join(dest, "missing", "alpha"),
		"the temp name":  filepath.Join(dest, "alpha"+tempSuffix),
		"file as a copy": filepath.Join(file, "alpha"),
	} {
		if r := e.check(context.Background(), "alpha", p); r.Status != ports.RefsLocalError {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// A file named like the repository.
	fdir := t.TempDir()
	if err := os.WriteFile(filepath.Join(fdir, "alpha"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := e.check(context.Background(), "alpha", filepath.Join(fdir, "alpha")); r.Status != ports.RefsLocalError {
		t.Errorf("a file: %+v", r)
	}
	// A link to the real copy is not the copy.
	ldir := t.TempDir()
	symlinkLink := filepath.Join(ldir, "alpha")
	if err := os.Symlink(res.CopyPath, symlinkLink); err == nil {
		if r := e.check(context.Background(), "alpha", symlinkLink); r.Status != ports.RefsLocalError {
			t.Errorf("a link: %+v", r)
		}
	}
	if e.startedCount() != before {
		t.Errorf("a git process started for a refused path")
	}
}

// The repository named like the copy is validated as the copier validates
// every name.
func TestCheckReferencesRefusesAnInvalidName(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	dest := t.TempDir()
	r := e.c.CheckReferences(context.Background(), e.secret(), snapshotOf("a b"), filepath.Join(dest, "a b"))
	if r.Status != ports.RefsLocalError {
		t.Errorf("%+v", r)
	}
	if e.startedCount() != 0 {
		t.Error("git started")
	}
}
