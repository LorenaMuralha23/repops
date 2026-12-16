package copier_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// standinGit builds a "git" that prints version and exits with exit.
func standinGit(t *testing.T, stdout, stderr string, exit int, sleepSecs int) string {
	t.Helper()
	files := map[string]string{"stdout": stdout, "stderr": stderr, "exit": strconv.Itoa(exit)}
	if sleepSecs > 0 {
		files["sleep"] = strconv.Itoa(sleepSecs)
	}
	return copier.MakeStandin(t, t.TempDir(), "standin-git", files)
}

func checkerWith(t *testing.T, gitPath string) *copier.Copier {
	t.Helper()
	redirectTemp(t)
	noProxy(t)
	c := copier.New(copier.Production())
	c.SetLookPath(func(string) (string, error) { return gitPath, nil })
	return c
}

// AC-09 (adapter half): a successful check ran in an isolation folder in the
// operating system's temporary location, which no longer exists afterwards; it
// carries no credential; the result is cached.
func TestCheckGitRealAndCached(t *testing.T) {
	requireGit(t)
	redirectTemp(t)
	noProxy(t)
	c := copier.New(copier.Production())
	var runs []copier.Observed
	var existedDuring []bool
	c.Observe(func(o copier.Observed) {
		runs = append(runs, o)
		_, err := os.Stat(o.IsoDir)
		existedDuring = append(existedDuring, err == nil)
	})
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("git ran %d times, want 1 (cached)", len(runs))
	}
	o := runs[0]
	if len(o.Args) != 2 || o.Args[1] != "--version" || !filepath.IsAbs(o.Args[0]) {
		t.Errorf("args = %v", o.Args)
	}
	if !existedDuring[0] {
		t.Error("the isolation folder did not exist while git ran")
	}
	if filepath.Dir(o.IsoDir) != filepath.Clean(os.TempDir()) {
		t.Errorf("isolation folder %q is not in the temporary location %q", o.IsoDir, os.TempDir())
	}
	if filepath.Dir(o.WorkDir) != o.IsoDir || filepath.Base(o.WorkDir) != "work" {
		t.Errorf("working folder %q", o.WorkDir)
	}
	if _, err := os.Stat(o.IsoDir); err == nil {
		t.Error("the isolation folder still exists after the check")
	}
	for _, kv := range o.Env {
		if strings.Contains(strings.ToLower(kv), "extraheader") || strings.Contains(kv, "x-access-token") {
			t.Errorf("a local command carries %q", kv)
		}
	}
	if o.Network {
		t.Error("git --version is not a network command")
	}
}

func TestCheckGitMissingKinds(t *testing.T) {
	noProxy(t)
	for _, tc := range []struct {
		name string
		goos string
		look func(string) (string, error)
	}{
		{"lookup error", runtime.GOOS, func(string) (string, error) { return "", errors.New("not found") }},
		{"ErrDot", runtime.GOOS, func(string) (string, error) { return "git.exe", errors.New("dot") }},
		{"relative path", runtime.GOOS, func(string) (string, error) { return "git", nil }},
		{"relative path with the extension", runtime.GOOS, func(string) (string, error) { return filepath.Join("sub", "git.exe"), nil }},
		{"not an exe on Windows", "windows", func(string) (string, error) { return filepath.Join(t.TempDir(), "git.cmd"), nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.goos == "windows" && runtime.GOOS != "windows" {
				t.Skip("path rule of Windows needs an absolute Windows path")
			}
			c := copier.New(copier.Production())
			c.SetGOOS(tc.goos)
			c.SetLookPath(tc.look)
			runs := 0
			c.Observe(func(copier.Observed) { runs++ })
			err := c.CheckGit(context.Background())
			if !errors.Is(err, ports.ErrGitMissing) {
				t.Fatalf("err = %v", err)
			}
			if runs != 0 {
				t.Fatalf("git was started %d times", runs)
			}
		})
	}
}

// Step zero Z-7 (QA-P5-5): a git in the working folder and none on PATH is
// refused, whether LookPath answers ErrDot or "not found".
func TestCheckGitIgnoresGitInWorkingFolder(t *testing.T) {
	noProxy(t)
	dir := t.TempDir()
	name := "git"
	if runtime.GOOS == "windows" {
		name = "git.exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("not a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	empty := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("PATH", empty)
	} else {
		t.Setenv("PATH", ".")
	}
	for _, noDefault := range []string{"", "1"} {
		t.Run("NoDefaultCurrentDirectoryInExePath="+noDefault, func(t *testing.T) {
			if noDefault == "" {
				_ = os.Unsetenv("NoDefaultCurrentDirectoryInExePath")
			} else {
				t.Setenv("NoDefaultCurrentDirectoryInExePath", noDefault)
			}
			c := copier.New(copier.Production())
			runs := 0
			c.Observe(func(copier.Observed) { runs++ })
			if err := c.CheckGit(context.Background()); !errors.Is(err, ports.ErrGitMissing) {
				t.Fatalf("err = %v", err)
			}
			if runs != 0 {
				t.Fatal("the git of the working folder was started")
			}
		})
	}
}

func mustWriteFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCheckGitVersions(t *testing.T) {
	dir := t.TempDir()
	path := copier.MakeStandin(t, dir, "standin-git", nil)
	for _, tc := range []struct {
		out     string
		exit    int
		wantOld string // GitTooOldError.Found
		missing bool
	}{
		{out: "git version 2.54.0.windows.1\n"},
		{out: "git version 2.32.0\n"},
		{out: "git version 2.40.1 (Apple Git-143)\n"},
		{out: "git version 3.0.0\n"},
		{out: "git version 2.31.1\n", wantOld: "2.31"},
		{out: "git version 1.9.5\n", wantOld: "1.9"},
		{out: "git version 2.9.0\n", wantOld: "2.9"},
		{out: "git 2.40.0\n", missing: true},
		{out: "", missing: true},
		{out: "git version x.y\n", missing: true},
		{out: "git version 2.40.0\n", exit: 1, missing: true},
	} {
		t.Run(strings.TrimSpace(tc.out), func(t *testing.T) {
			mustWriteFile(t, filepath.Join(dir, "stdout"), tc.out)
			mustWriteFile(t, filepath.Join(dir, "exit"), strconv.Itoa(tc.exit))
			c := checkerWith(t, path)
			err := c.CheckGit(context.Background())
			var old *ports.GitTooOldError
			switch {
			case tc.wantOld != "":
				if !errors.As(err, &old) || old.Found != tc.wantOld {
					t.Fatalf("err = %v, want too old %s", err, tc.wantOld)
				}
			case tc.missing:
				if !errors.Is(err, ports.ErrGitMissing) {
					t.Fatalf("err = %v, want missing", err)
				}
			default:
				if err != nil {
					t.Fatalf("err = %v", err)
				}
			}
		})
	}
}

// A failure is retried, not cached.
func TestCheckGitFailureIsRetried(t *testing.T) {
	dir := t.TempDir()
	path := copier.MakeStandin(t, dir, "standin-git", map[string]string{"stdout": "git version 2.31.0\n"})
	c := checkerWith(t, path)
	var old *ports.GitTooOldError
	if err := c.CheckGit(context.Background()); !errors.As(err, &old) {
		t.Fatalf("err = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stdout"), []byte("git version 2.40.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatalf("second call: %v", err)
	}
}

// The 30 s timeout of "git --version" (here shortened) is "git could not be run".
func TestCheckGitTimeout(t *testing.T) {
	c := checkerWith(t, standinGit(t, "git version 2.40.0\n", "", 0, 20))
	c.SetVersionTimeout(300 * time.Millisecond)
	start := time.Now()
	err := c.CheckGit(context.Background())
	if !errors.Is(err, ports.ErrGitMissing) {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Fatalf("took %s", d)
	}
}

// QA-P5-13: an interrupted check is reported as interrupted (never as "git
// missing") and is not cached.
func TestCheckGitInterrupted(t *testing.T) {
	path := standinGit(t, "git version 2.40.0\n", "", 0, 20)
	c := checkerWith(t, path)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(500 * time.Millisecond)
		cancel()
	}()
	err := c.CheckGit(ctx)
	if !errors.Is(err, context.Canceled) || errors.Is(err, ports.ErrGitMissing) {
		t.Fatalf("err = %v", err)
	}
	// Already-done context: no process at all.
	runs := 0
	c.Observe(func(copier.Observed) { runs++ })
	if err := c.CheckGit(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if runs != 0 {
		t.Fatal("git started with a done context")
	}
	// Not cached: a later call with a live context runs git again.
	if err := os.Remove(filepath.Join(filepath.Dir(path), "sleep")); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckGit(context.Background()); err != nil {
		t.Fatalf("after the interrupt: %v", err)
	}
	if runs != 1 {
		t.Fatalf("runs = %d, want 1", runs)
	}
}

// QA-S4-3: a git that is too old stays too old at the second call (a failure
// is not cached as a success), and Copy's own check refuses it too.
func TestCheckGitTooOldIsNeverCached(t *testing.T) {
	c := checkerWith(t, standinGit(t, "git version 2.31.0\n", "", 0, 0))
	runs := 0
	c.Observe(func(copier.Observed) { runs++ })
	for i := 0; i < 2; i++ {
		var old *ports.GitTooOldError
		if err := c.CheckGit(context.Background()); !errors.As(err, &old) {
			t.Fatalf("call %d: err = %v", i+1, err)
		}
	}
	if runs != 2 {
		t.Fatalf("runs = %d, want 2 (a failure is retried)", runs)
	}
}

// QA-S4-3: a done context beats a lookup error.
func TestCheckGitDoneContextBeatsLookupError(t *testing.T) {
	c := copier.New(copier.Production())
	c.SetLookPath(func(string) (string, error) { return "", errors.New("not found") })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.CheckGit(ctx); !errors.Is(err, context.Canceled) || errors.Is(err, ports.ErrGitMissing) {
		t.Fatalf("err = %v", err)
	}
}

// Q64 pinned (slice 4 carry-forward): an interrupt DURING Copy's own git check
// is "interrupted", never "git could not be run" (unclassified), and the same
// for CheckReferences. Nothing is created and no temporary folder is announced.
func TestInterruptDuringCopysGitCheckIsInterrupted(t *testing.T) {
	path := standinGit(t, "git version 2.40.0\n", "", 0, 20)
	c := checkerWith(t, path)
	dest := t.TempDir()
	announced := false
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(500 * time.Millisecond)
		cancel()
	}()
	res := c.Copy(ctx, ports.NewSecret("FAKE-SENTINEL-0123456789abcdef"), model.RepoSnapshot{ID: 1, Owner: "o", Name: "r"}, dest,
		func(string) { announced = true })
	if res.Status != ports.CopyInterrupted || res.TempFolder != "" || announced {
		t.Fatalf("Copy: %+v announced %v", res, announced)
	}
	if des, _ := os.ReadDir(dest); len(des) != 0 {
		t.Fatalf("created %v", des)
	}
	// The same for the reference check, with a copy folder that passes its checks.
	c2 := checkerWith(t, standinGit(t, "git version 2.40.0\n", "", 0, 20))
	copyDir := filepath.Join(t.TempDir(), "r")
	if err := os.Mkdir(copyDir, 0o777); err != nil {
		t.Fatal(err)
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() {
		time.Sleep(500 * time.Millisecond)
		cancel2()
	}()
	ref := c2.CheckReferences(ctx2, ports.NewSecret("FAKE-SENTINEL-0123456789abcdef"), model.RepoSnapshot{ID: 1, Owner: "o", Name: "r"}, copyDir)
	if ref.Status != ports.RefsInterrupted {
		t.Fatalf("CheckReferences: %+v", ref)
	}
}
