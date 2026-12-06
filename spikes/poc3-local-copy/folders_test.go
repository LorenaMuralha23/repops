package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCopy_EmptyRepository(t *testing.T) {
	g := newGitServer(t, true)
	c := g.copier(t, g.token, "bearer")
	newBareRepo(t, c, g.root, "empty.git")
	dest := t.TempDir()
	res, err := c.Copy(context.Background(), g.URL()+"/empty.git", dest, "empty")
	if err != nil {
		t.Fatalf("empty repo copy failed: %v", err)
	}
	if len(res.Refs) != 0 {
		t.Errorf("refs = %d, want 0", len(res.Refs))
	}
	if _, err := os.Stat(filepath.Join(res.Path, "HEAD")); err != nil {
		t.Error("copy is not a bare repository (no HEAD file)")
	}
	if _, err := os.Stat(filepath.Join(dest, "empty"+incompleteSuffix)); !os.IsNotExist(err) {
		t.Error("temp folder left after success")
	}
}

func TestCopy_MultiBranchAndTags(t *testing.T) {
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	c := g.copier(t, g.token, "bearer")
	res, err := c.Copy(context.Background(), g.URL()+"/multi.git", t.TempDir(), "multi")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"refs/heads/main", "refs/heads/feature-a", "refs/heads/feature-b", "refs/tags/v0.1", "refs/tags/v1.0"} {
		if _, ok := res.Refs[r]; !ok {
			t.Errorf("missing %s", r)
		}
	}
	// Annotated tag: the copy keeps the tag object (unpeeled), same as ls-remote's unpeeled line.
	out, _, _ := c.runGit(context.Background(), "", false, "--git-dir="+res.Path, "cat-file", "-t", "refs/tags/v1.0")
	if strings.TrimSpace(string(out)) != "tag" {
		t.Errorf("v1.0 is %q, want an annotated tag object", strings.TrimSpace(string(out)))
	}
	// The local copy is restorable as a working copy (BR-08).
	// The user runs plain git, as the restore instruction says.
	work := filepath.Join(t.TempDir(), "restored")
	if err := naiveGit(t, []string{"GIT_CONFIG_NOSYSTEM=1"}, "clone", "--quiet", res.Path, work); err != nil {
		t.Fatalf("restore with plain git clone failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(work, "README.md")); err != nil {
		t.Error("restored working copy has no README.md")
	}
}

func TestParseRefs_PeeledHEADAndPullExcluded(t *testing.T) {
	ls := "aaa\tHEAD\nbbb\trefs/heads/main\nccc\trefs/tags/v1.0\nddd\trefs/tags/v1.0^{}\neee\trefs/pull/1/head\nfff\trefs/notes/x\n"
	got := parseRefs(ls, "\t")
	want := map[string]string{"refs/heads/main": "bbb", "refs/tags/v1.0": "ccc"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	d := diffRefs(map[string]string{"refs/heads/a": "1", "refs/heads/b": "2"}, map[string]string{"refs/heads/a": "9", "refs/tags/t": "3"})
	wantD := []string{"different commit: refs/heads/a", "missing locally: refs/heads/b", "not on remote: refs/tags/t"}
	if strings.Join(d, "|") != strings.Join(wantD, "|") {
		t.Errorf("diff = %v", d)
	}
}

// A failed verification leaves no final folder and a visibly incomplete
// temp folder, which then blocks the next attempt (never reused or deleted).
func TestCopy_MismatchLeavesIncompleteFolder(t *testing.T) {
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	c := g.copier(t, g.token, "bearer")
	pusher := g.copier(t, g.token, "bearer")
	c.afterClone = func() {
		if err := pusher.Advance(context.Background(), g.URL()+"/multi.git"); err != nil {
			t.Errorf("advance: %v", err)
		}
	}
	dest := t.TempDir()
	_, err := c.Copy(context.Background(), g.URL()+"/multi.git", dest, "multi")
	if kindOf(err) != ErrVerifyMismatch || !strings.Contains(err.Error(), "different commit: refs/heads/feature-a") {
		t.Fatalf("got %v", err)
	}
	temp := filepath.Join(dest, "multi"+incompleteSuffix)
	if ce := err.(*CopyError); ce.Incomplete != temp {
		t.Errorf("incomplete = %q, want %q", ce.Incomplete, temp)
	}
	if _, err := os.Stat(filepath.Join(dest, "multi")); !os.IsNotExist(err) {
		t.Error("final folder exists after mismatch")
	}
	fi, err := os.Stat(temp)
	if err != nil || !fi.IsDir() {
		t.Fatal("incomplete temp folder missing")
	}
	// Second attempt: stale temp folder → fail, untouched, no git run.
	c.afterClone = nil
	runs := 0
	c.onRun = func([]string, []string) { runs++ }
	_, err = c.Copy(context.Background(), g.URL()+"/multi.git", dest, "multi")
	if kindOf(err) != ErrTempExists {
		t.Errorf("second attempt: got %v", err)
	}
	if runs != 0 {
		t.Errorf("git ran %d time(s) despite the stale temp folder", runs)
	}
	if fi2, err := os.Stat(temp); err != nil || !fi2.ModTime().Equal(fi.ModTime()) {
		t.Error("stale temp folder was modified")
	}
	// BR-17 style re-check against the copy left behind also reports the change.
	_, diff, err := c.Compare(context.Background(), g.URL()+"/multi.git", temp)
	if err != nil || len(diff) != 1 {
		t.Errorf("compare: diff=%v err=%v", diff, err)
	}
}

func TestFolderRules(t *testing.T) {
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	url := g.URL() + "/multi.git"

	t.Run("target exists and is not empty", func(t *testing.T) {
		dest := t.TempDir()
		keep := filepath.Join(dest, "multi", "keep.txt")
		_ = os.MkdirAll(filepath.Dir(keep), 0o700)
		_ = os.WriteFile(keep, []byte("user data"), 0o600)
		c := g.copier(t, g.token, "bearer")
		runs := 0
		c.onRun = func([]string, []string) { runs++ }
		_, err := c.Copy(context.Background(), url, dest, "multi")
		if kindOf(err) != ErrTargetNotEmpty || runs != 0 {
			t.Errorf("got %v, git runs %d", err, runs)
		}
		if b, _ := os.ReadFile(keep); string(b) != "user data" {
			t.Error("existing content changed")
		}
	})
	t.Run("target is a file", func(t *testing.T) {
		dest := t.TempDir()
		_ = os.WriteFile(filepath.Join(dest, "multi"), []byte("x"), 0o600)
		_, err := g.copier(t, g.token, "bearer").Copy(context.Background(), url, dest, "multi")
		if kindOf(err) != ErrTargetNotEmpty {
			t.Errorf("got %v", err)
		}
	})
	t.Run("target exists and is empty", func(t *testing.T) {
		dest := t.TempDir()
		_ = os.Mkdir(filepath.Join(dest, "multi"), 0o700)
		res, err := g.copier(t, g.token, "bearer").Copy(context.Background(), url, dest, "multi")
		if err != nil {
			t.Fatalf("got %v", err)
		}
		if _, err := os.Stat(filepath.Join(res.Path, "HEAD")); err != nil {
			t.Error("copy not in the formerly empty folder")
		}
	})
	t.Run("target appears between clone and rename", func(t *testing.T) {
		dest := t.TempDir()
		c := g.copier(t, g.token, "bearer")
		c.afterClone = func() {
			_ = os.MkdirAll(filepath.Join(dest, "multi"), 0o700)
			_ = os.WriteFile(filepath.Join(dest, "multi", "late.txt"), []byte("x"), 0o600)
		}
		_, err := c.Copy(context.Background(), url, dest, "multi")
		if kindOf(err) != ErrTargetNotEmpty || err.(*CopyError).Incomplete == "" {
			t.Errorf("got %v", err)
		}
	})
	t.Run("invalid names fail before cloning", func(t *testing.T) {
		bad := []string{"", ".", "..", "a/b", `a\b`}
		if runtime.GOOS == "windows" {
			bad = append(bad, "CON", "con", "Aux", "NUL", "nul.txt", "COM1", "lpt9", "PRN.git", "CONIN$", "name.", "name ", "a:b", "a*b", "a?b", `a"b`, "a<b", "a|b")
		}
		for _, name := range bad {
			c := g.copier(t, g.token, "bearer")
			runs := 0
			c.onRun = func([]string, []string) { runs++ }
			_, err := c.Copy(context.Background(), url, t.TempDir(), name)
			if kindOf(err) != ErrInvalidName || runs != 0 {
				t.Errorf("%q: got %v, git runs %d", name, err, runs)
			}
		}
		for _, ok := range []string{"my-repo", "console", "con-tools", "auxiliary", ".github", "a.b", "COM10"} {
			if err := validFolderName(ok); err != nil {
				t.Errorf("%q rejected: %v", ok, err)
			}
		}
	})
	t.Run("containment", func(t *testing.T) {
		if _, err := planPaths(t.TempDir(), "../escape"); kindOf(err) != ErrInvalidName {
			t.Errorf("got %v", err)
		}
	})
	t.Run("destination missing", func(t *testing.T) {
		_, err := g.copier(t, g.token, "bearer").Copy(context.Background(), url, filepath.Join(t.TempDir(), "nope"), "multi")
		if kindOf(err) != ErrDestination {
			t.Errorf("got %v", err)
		}
	})
}

// Observation: what Windows itself does with a reserved name (logged only).
func TestObserveWindowsReservedName(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	d := t.TempDir()
	err := os.Mkdir(filepath.Join(d, "CON"), 0o700)
	entries, _ := os.ReadDir(d)
	t.Logf("os.Mkdir(<tmp>\\CON): err=%v, entries created=%d", err, len(entries))
}

func TestCopy_LongPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	base := t.TempDir()
	// destFor returns a destination whose temp path for repo "r" has exactly n characters.
	destFor := func(tag string, n int) string {
		pad := n - len(base) - 2 - len(tag) - len("r"+incompleteSuffix)
		d := filepath.Join(base, tag)
		for pad > 0 { // components of at most 150 chars (Windows limit is 255 per component)
			k := min(pad, 150)
			if pad-k == 1 {
				k--
			} // avoid a 0-length last component after the separator
			d += string(filepath.Separator) + strings.Repeat("p", k-1)
			pad -= k
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if got := len(filepath.Join(d, "r"+incompleteSuffix)); got != n {
			t.Fatalf("temp path %d chars, want %d", got, n)
		}
		return d
	}

	// At the limit (220): works, and files inside exceed MAX_PATH (core.longpaths needed).
	d := destFor("a", maxWindowsGitDir)
	res, err := g.copier(t, g.token, "bearer").Copy(context.Background(), g.URL()+"/multi.git", d, "r")
	if err != nil {
		t.Fatalf("copy at %d chars failed: %v", maxWindowsGitDir, err)
	}
	longest := 0
	_ = filepath.WalkDir(res.Path, func(p string, _ os.DirEntry, _ error) error {
		if len(p) > longest {
			longest = len(p)
		}
		return nil
	})
	t.Logf("temp path %d chars: OK; longest file path in the copy %d chars", maxWindowsGitDir, longest)
	if longest <= 260 {
		t.Errorf("fixture does not exceed MAX_PATH; the core.longpaths check proves nothing")
	}

	// Same length without core.longpaths: fails (shows why the setting is needed).
	c := g.copier(t, g.token, "bearer")
	c.extraCfg = []gitConfig{{"core.longpaths", "false"}}
	if _, err := c.Copy(context.Background(), g.URL()+"/multi.git", destFor("b", maxWindowsGitDir), "r"); err == nil {
		t.Error("copy without core.longpaths unexpectedly succeeded")
	} else {
		t.Logf("same length, core.longpaths=false: %v", err)
	}

	// One over the limit, and far over: refused before any git process.
	for _, n := range []int{maxWindowsGitDir + 1, 375} {
		c := g.copier(t, g.token, "bearer")
		runs := 0
		c.onRun = func([]string, []string) { runs++ }
		_, err := c.Copy(context.Background(), g.URL()+"/multi.git", destFor(fmt.Sprintf("c%d", n), n), "r")
		if kindOf(err) != ErrPathTooLong || runs != 0 {
			t.Errorf("%d chars: got %v, git runs %d", n, err, runs)
		}
	}

	// Evidence for the limit itself: bypassing the pre-check at 221 chars, git fails.
	c2 := g.copier(t, g.token, "bearer")
	_, stderr, gerr := c2.runGit(context.Background(), "", true, "clone", "--mirror", "--quiet", "--",
		g.URL()+"/multi.git", filepath.Join(destFor("d", maxWindowsGitDir+1), "r"+incompleteSuffix))
	if gerr == nil {
		t.Errorf("git accepted a %d-char path; maxWindowsGitDir may be too strict for this git", maxWindowsGitDir+1)
	} else {
		t.Logf("git at %d chars (pre-check bypassed): %s", maxWindowsGitDir+1, c2.cleanStderr(stderr))
	}
}

// Disk-full stand-in: the server drops the connection mid-transfer.
func TestCopy_TransferAbortedMidway(t *testing.T) {
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	g.mu.Lock()
	g.abortAt = 300
	g.mu.Unlock()
	dest := t.TempDir()
	_, err := g.copier(t, g.token, "bearer").Copy(context.Background(), g.URL()+"/multi.git", dest, "multi")
	if kindOf(err) != ErrCloneFailed {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "multi")); !os.IsNotExist(err) {
		t.Error("final folder exists after aborted transfer")
	}
	t.Logf("aborted transfer: %v", err)
}

// Interruption (ADR-0006 item 8): git is killed (whole tree); the temp
// folder is reported as incomplete and can be removed (no process holds it).
func TestCopy_InterruptedMidClone(t *testing.T) {
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	g.mu.Lock()
	g.block = make(chan struct{})
	g.started = make(chan struct{}, 1)
	g.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-g.started:
		case <-time.After(30 * time.Second):
		}
		cancel()
	}()
	dest := t.TempDir()
	_, err := g.copier(t, g.token, "bearer").Copy(ctx, g.URL()+"/multi.git", dest, "multi")
	if kindOf(err) != ErrInterrupted {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "multi")); !os.IsNotExist(err) {
		t.Error("final folder exists after interruption")
	}
	inc := err.(*CopyError).Incomplete
	t.Logf("interrupted: incomplete=%q", inc)
	if inc != "" {
		var rmErr error
		for i := 0; i < 20; i++ {
			if rmErr = os.RemoveAll(inc); rmErr == nil {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if rmErr != nil {
			t.Errorf("incomplete folder still locked after kill: %v", rmErr)
		}
	}
}

// Permission error: the destination denies writes (Windows ACL), copy fails cleanly.
func TestCopy_PermissionDenied(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	g := newGitServer(t, true)
	seededRepo(t, g, "multi.git")
	dest := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	user := os.Getenv("USERNAME")
	if user == "" {
		t.Skip("USERNAME not set")
	}
	if out, err := exec.Command("icacls", dest, "/deny", user+":(OI)(CI)(W)").CombinedOutput(); err != nil {
		t.Skipf("icacls deny failed: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("icacls", dest, "/remove:d", user).Run() })
	_, err := g.copier(t, g.token, "bearer").Copy(context.Background(), g.URL()+"/multi.git", dest, "multi")
	if err == nil {
		t.Fatal("copy succeeded in a write-denied folder")
	}
	if k := kindOf(err); k != ErrCloneFailed && k != ErrDestination {
		t.Errorf("kind = %q", k)
	}
	t.Logf("permission denied: %v", err)
}
