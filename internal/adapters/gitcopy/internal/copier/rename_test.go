package copier_test

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

const changedText = "target changed during the copy"

// makeJunction creates a junction (Windows) at link to target; it fails the
// test when it cannot.
func makeJunction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v: %s", err, out)
	}
}

// raceCopy runs Copy of alpha while the server holds the clone, calls during
// with the destination, then releases the clone (plan §9.8, QA-P5-1).
func raceCopy(t *testing.T, during func(dest string)) (ports.CopyResult, string, *ownerEnv) {
	t.Helper()
	release := make(chan struct{})
	held := make(chan struct{})
	var once sync.Once
	e := newOwnerEnv(t, ownerOpts{modes: map[string]gitcopytest.Mode{
		"alpha": {Block: release, OnBlocked: func() { once.Do(func() { close(held) }) }}}})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	dest := t.TempDir()
	done := make(chan ports.CopyResult, 1)
	go func() { r, _ := e.copy(context.Background(), "alpha", dest); done <- r }()
	select {
	case <-held:
	case <-time.After(60 * time.Second):
		t.Fatal("the clone never reached the held request")
	}
	during(dest)
	close(release)
	select {
	case res := <-done:
		return res, dest, e
	case <-time.After(90 * time.Second):
		t.Fatal("Copy did not return")
		return ports.CopyResult{}, "", nil
	}
}

// wantTargetChanged: the copy failed locally with the "target changed" detail,
// the temporary folder is reported and still holds the clone.
func wantTargetChanged(t *testing.T, res ports.CopyResult, dest string) {
	t.Helper()
	temp := filepath.Join(dest, "alpha"+tempSuffix)
	if res.Status != ports.CopyLocalError || res.Text.String() != changedText || res.CopyPath != "" {
		t.Fatalf("result %+v", res)
	}
	if res.TempFolder != temp {
		t.Errorf("TempFolder %q, want %q", res.TempFolder, temp)
	}
	if got := copyRefs(t, temp); len(got) != 4 {
		t.Errorf("the temporary folder lost its clone: %v", got)
	}
}

// AC-25 (SQ-10), QA-P5-1: a file, a link, a junction or a non-empty directory
// that appears at the target DURING the clone. Each fails "local copy failed"
// with the local detail, nothing is replaced, removed or followed, the
// temporary folder is reported and present; an empty directory is used.
func TestRenameRace(t *testing.T) {
	t.Run("regular file", func(t *testing.T) {
		res, dest, _ := raceCopy(t, func(dest string) {
			if err := os.WriteFile(filepath.Join(dest, "alpha"), []byte("precious"), 0o600); err != nil {
				t.Fatal(err)
			}
		})
		wantTargetChanged(t, res, dest)
		if got := readFile(t, filepath.Join(dest, "alpha")); got != "precious" {
			t.Errorf("the user's file now holds %q", got)
		}
	})
	linkCase := func(name string, mk func(t *testing.T, link, target string)) {
		t.Run(name, func(t *testing.T) {
			if name == "symbolic link" {
				requireSymlinks(t) // before the copy starts: a skip must not leave it running
			}
			outside := t.TempDir()
			if err := os.WriteFile(filepath.Join(outside, "keep.txt"), []byte("outside"), 0o600); err != nil {
				t.Fatal(err)
			}
			res, dest, _ := raceCopy(t, func(dest string) { mk(t, filepath.Join(dest, "alpha"), outside) })
			wantTargetChanged(t, res, dest)
			if fi, err := os.Lstat(filepath.Join(dest, "alpha")); err != nil || fi.Mode().Type() == 0 || fi.Mode().Type() == fs.ModeDir {
				t.Errorf("the link is gone or replaced: %v", err)
			}
			if got := entries(t, outside); !reflect.DeepEqual(got, []string{"keep.txt"}) {
				t.Errorf("something was written outside the destination: %v", got)
			}
			if got := readFile(t, filepath.Join(outside, "keep.txt")); got != "outside" {
				t.Errorf("outside file changed: %q", got)
			}
		})
	}
	linkCase("symbolic link", func(t *testing.T, link, target string) {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	})
	if runtime.GOOS == "windows" {
		linkCase("junction", makeJunction)
	}
	t.Run("non-empty directory", func(t *testing.T) {
		res, dest, _ := raceCopy(t, func(dest string) {
			d := filepath.Join(dest, "alpha")
			if err := os.Mkdir(d, 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(d, "mine.txt"), []byte("mine"), 0o600); err != nil {
				t.Fatal(err)
			}
		})
		wantTargetChanged(t, res, dest)
		if got := entries(t, filepath.Join(dest, "alpha")); !reflect.DeepEqual(got, []string{"mine.txt"}) {
			t.Errorf("the directory now holds %v", got)
		}
	})
	t.Run("empty directory is used", func(t *testing.T) {
		res, dest, _ := raceCopy(t, func(dest string) {
			if err := os.Mkdir(filepath.Join(dest, "alpha"), 0o777); err != nil {
				t.Fatal(err)
			}
		})
		if res.Status != ports.CopyVerified || res.CopyPath != filepath.Join(dest, "alpha") || res.TempFolder != "" {
			t.Fatalf("result %+v", res)
		}
		if got := copyRefs(t, res.CopyPath); len(got) != 4 {
			t.Errorf("references %v", got)
		}
	})
}

// QA-P5-1 item 3: the removal of an empty target is directory-only. A file
// that appears in it between the check and the removal makes the removal fail,
// is never deleted, and the copy fails with the temporary folder reported.
func TestEmptyTargetRemovalIsDirectoryOnly(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	dest := t.TempDir()
	target := filepath.Join(dest, "alpha")
	if err := os.Mkdir(target, 0o777); err != nil {
		t.Fatal(err)
	}
	e.c.SetHook(func(point, path string) {
		if point == "before-remove" {
			if err := os.WriteFile(filepath.Join(path, "appeared.txt"), []byte("late"), 0o600); err != nil {
				t.Error(err)
			}
		}
	})
	res, _ := e.copy(context.Background(), "alpha", dest)
	if res.Status != ports.CopyLocalError || res.TempFolder != filepath.Join(dest, "alpha"+tempSuffix) || res.Text.IsEmpty() {
		t.Fatalf("result %+v", res)
	}
	if got := entries(t, target); !reflect.DeepEqual(got, []string{"appeared.txt"}) || readFile(t, filepath.Join(target, "appeared.txt")) != "late" {
		t.Errorf("the target holds %v", got)
	}
}

// QA-P5-1: an entry created between the re-check and the rename itself (a file
// or an empty directory) is never replaced: the no-replace rename refuses.
func TestNoReplaceRenameRefusesWhatAppearsAtTheLastMoment(t *testing.T) {
	for _, tc := range []struct {
		name string
		make func(t *testing.T, target string)
		keep func(t *testing.T, target string)
	}{
		{"file", func(t *testing.T, target string) {
			if err := os.WriteFile(target, []byte("precious"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, target string) {
			if readFile(t, target) != "precious" {
				t.Error("the file was replaced")
			}
		}},
		{"empty directory", func(t *testing.T, target string) {
			if err := os.Mkdir(target, 0o777); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, target string) {
			if got := entries(t, target); len(got) != 0 {
				t.Errorf("the directory was replaced by the copy: %v", got)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "empty directory" && runtime.GOOS == "linux" {
				t.Log("on Linux a file system without RENAME_NOREPLACE falls back to rename(2), which may replace an empty directory (plan §5.5 step 7, accepted risk); this machine's answer is recorded by the pass or fail of this case")
			}
			e := newOwnerEnv(t, ownerOpts{})
			dest := t.TempDir()
			e.c.SetHook(func(point, path string) {
				if point == "before-rename" {
					tc.make(t, path)
				}
			})
			res, _ := e.copy(context.Background(), "alpha", dest)
			if res.Status != ports.CopyLocalError || res.Text.String() != changedText ||
				res.TempFolder != filepath.Join(dest, "alpha"+tempSuffix) {
				t.Fatalf("result %+v", res)
			}
			tc.keep(t, filepath.Join(dest, "alpha"))
			if got := copyRefs(t, res.TempFolder); len(got) != 4 {
				t.Errorf("the temporary folder lost its clone: %v", got)
			}
		})
	}
}

// QA-S5-16, AC-22, SQ-8: nothing after the rename can turn the result into a
// failure. A context that is done right after the rename still gives verified.
func TestVerifiedSurvivesAContextDoneAfterTheRename(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.c.SetHook(func(point, _ string) {
		if point == "after-rename" {
			cancel()
		}
	})
	dest := t.TempDir()
	res, _ := e.copy(ctx, "alpha", dest)
	if res.Status != ports.CopyVerified || res.CopyPath != filepath.Join(dest, "alpha") {
		t.Fatalf("result %+v", res)
	}
}

// §5.7: the context is checked before the rename; done means interrupted with
// the temporary folder, and no rename.
func TestContextDoneBeforeTheRenameIsInterrupted(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.c.SetHook(func(point, _ string) {
		if point == "after-verify" {
			cancel()
		}
	})
	dest := t.TempDir()
	res, _ := e.copy(ctx, "alpha", dest)
	if res.Status != ports.CopyInterrupted || res.TempFolder != filepath.Join(dest, "alpha"+tempSuffix) {
		t.Fatalf("result %+v", res)
	}
	wantNoEntry(t, filepath.Join(dest, "alpha"))
}

// Unit tests of the per-OS functions (plan §9.8): the no-replace rename moves a
// folder to a missing target, and refuses an existing file and a non-empty
// directory and keeps them; the directory-only removal refuses a file and a
// non-empty directory.
func TestRenameNoReplace(t *testing.T) {
	mkSrc := func(t *testing.T) (dir, src string) {
		dir = t.TempDir()
		src = filepath.Join(dir, "src")
		if err := os.Mkdir(src, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "f"), []byte("clone"), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir, src
	}
	t.Run("missing target is moved", func(t *testing.T) {
		dir, src := mkSrc(t)
		dst := filepath.Join(dir, "dst")
		if err := copier.RenameNoReplace(src, dst); err != nil {
			t.Fatal(err)
		}
		if readFile(t, filepath.Join(dst, "f")) != "clone" {
			t.Error("not moved")
		}
		wantNoEntry(t, src)
	})
	t.Run("existing file is refused and kept", func(t *testing.T) {
		dir, src := mkSrc(t)
		dst := filepath.Join(dir, "dst")
		if err := os.WriteFile(dst, []byte("user"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := copier.RenameNoReplace(src, dst); err == nil {
			t.Fatal("replaced a file")
		}
		if readFile(t, dst) != "user" || readFile(t, filepath.Join(src, "f")) != "clone" {
			t.Error("a side changed")
		}
	})
	t.Run("non-empty directory is refused and kept", func(t *testing.T) {
		dir, src := mkSrc(t)
		dst := filepath.Join(dir, "dst")
		if err := os.Mkdir(dst, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, "u"), []byte("user"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := copier.RenameNoReplace(src, dst); err == nil {
			t.Fatal("replaced a directory")
		}
		if got := entries(t, dst); !reflect.DeepEqual(got, []string{"u"}) {
			t.Errorf("target holds %v", got)
		}
	})
	t.Run("empty directory", func(t *testing.T) {
		dir, src := mkSrc(t)
		dst := filepath.Join(dir, "dst")
		if err := os.Mkdir(dst, 0o777); err != nil {
			t.Fatal(err)
		}
		err := copier.RenameNoReplace(src, dst)
		if runtime.GOOS == "linux" {
			t.Logf("empty directory target on Linux: error %v (a file system without the flag falls back, §5.5 step 7)", err)
			return
		}
		if err == nil {
			t.Fatal("replaced an empty directory")
		}
	})
}

func TestRemoveEmptyDirIsDirectoryOnly(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	full := filepath.Join(dir, "full")
	file := filepath.Join(dir, "file")
	for _, d := range []string{empty, full} {
		if err := os.Mkdir(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(full, "u"), []byte("user"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("user"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copier.RemoveEmptyDir(full); err == nil {
		t.Error("removed a non-empty directory")
	}
	if err := copier.RemoveEmptyDir(file); err == nil {
		t.Error("removed a file")
	}
	if readFile(t, filepath.Join(full, "u")) != "user" || readFile(t, file) != "user" {
		t.Error("content lost")
	}
	if err := copier.RemoveEmptyDir(empty); err != nil {
		t.Errorf("empty directory: %v", err)
	}
	wantNoEntry(t, empty)
}
