package copier

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

func newTestCopier(goos string) *Copier {
	c := New(Production())
	c.goos = goos
	return c
}

func snap(owner, name string) model.RepoSnapshot {
	return model.RepoSnapshot{ID: 1, Owner: owner, Name: name}
}

func TestReservedWindowsNames(t *testing.T) {
	reserved := []string{"CON", "con", "Con", "aux", "AUX", "nul", "nul.txt", "NUL.tar.gz", "COM0", "com1", "COM9", "lpt1", "LPT0",
		"prn", "CONIN$", "conout$", "CON .txt", "aux ", "con.", "nul..x"}
	for _, n := range reserved {
		if !isReservedWindowsName(n) {
			t.Errorf("%q must be reserved", n)
		}
	}
	free := []string{"", "CONN", "console", "COM", "COM10", "LPT", "lpt10", "COMA", "xcon", "con-x", "a.con", "aux_1", "nulx",
		"nul" + string(rune(0x00b9)), // the superscript names are SQ-6, not the plan's rule 3 text
	}
	for _, n := range free {
		if isReservedWindowsName(n) {
			t.Errorf("%q must not be reserved", n)
		}
	}
	// A letter whose upper case is ASCII under Unicode rules must not match:
	// U+0131 (dotless i) upper-cases to I, U+017F (long s) to S.
	if isReservedWindowsName("pr" + string(rune(0x0131)) + "n") {
		t.Error("non-ASCII letters must not match a reserved name")
	}
}

func TestNameProblem(t *testing.T) {
	bad := []struct {
		owner, name, goos string
	}{
		{"o", "", "linux"},
		{"o", ".", "linux"},
		{"o", "..", "linux"},
		{"o", "a/b", "linux"},
		{"o", `a\b`, "linux"},
		{"o", "a b", "linux"},
		{"o", "a%2fb", "linux"},
		{"o", "a" + string(rune(0x00e9)), "linux"},
		{"o", "a\x00b", "linux"},
		{"", "r", "linux"},
		{"o/p", "r", "linux"},
		{"o", "x.repops-incomplete", "linux"},
		{"o", "x.REPOPS-INCOMPLETE", "linux"},
		{"o", ".repops-incomplete", "linux"},
		{"o", "CON", "windows"}, {"o", "aux", "windows"}, {"o", "nul", "windows"}, {"o", "nul.txt", "windows"},
		{"o", "COM0", "windows"}, {"o", "lpt1", "windows"}, {"o", "name.", "windows"},
	}
	for _, b := range bad {
		if !nameProblem(b.owner, b.name, b.goos) {
			t.Errorf("%q/%q on %s must be refused", b.owner, b.name, b.goos)
		}
	}
	good := []struct{ owner, name, goos string }{
		{"o", "repo", "linux"}, {"o", "CON", "linux"}, {"o", "a.b-c_d", "windows"}, {"o", "COM10", "windows"},
		{"o", "x.repops-incomplet", "windows"}, {"o", "incomplete", "linux"}, {"o", "x.repops-incompleteX", "linux"},
	}
	for _, g := range good {
		if nameProblem(g.owner, g.name, g.goos) {
			t.Errorf("%q/%q on %s must be accepted", g.owner, g.name, g.goos)
		}
	}
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantPreCheck(t *testing.T, res ports.CopyResult, want ports.PreCheck) {
	t.Helper()
	if res.Status != ports.CopyPreCheck || res.PreCheck != want {
		t.Fatalf("result = %+v, want pre-check %d", res, want)
	}
}

// AC-22 and AC-25: a pre-check failure starts no git process and creates nothing.
func TestInvalidNamesCreateNothing(t *testing.T) {
	for _, tc := range []struct {
		goos, owner, name string
	}{
		{"windows", "o", "CON"}, {"windows", "o", "aux"}, {"windows", "o", "nul"}, {"windows", "o", "nul.txt"},
		{"windows", "o", "COM0"}, {"windows", "o", "lpt1"}, {"windows", "o", "trail."},
		{"linux", "o", "x.repops-incomplete"}, {"linux", "o", "a/b"}, {"linux", "o", ".."}, {"linux", "o/x", "r"},
		{"linux", "o", `..\x`},
	} {
		t.Run(tc.goos+"_"+tc.owner+"_"+tc.name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "dest") // missing: must stay missing
			c := newTestCopier(tc.goos)
			runs := 0
			c.observer = func(runInfo) { runs++ }
			c.lookPath = func(string) (string, error) { return "", errors.New("must not be looked up") }
			called := false
			res := c.Copy(context.Background(), ports.NewSecret("x"), snap(tc.owner, tc.name), dest, func(string) { called = true })
			wantPreCheck(t, res, ports.PreCheckInvalidName)
			if _, err := os.Lstat(dest); err == nil {
				t.Fatal("the destination was created")
			}
			if called || runs != 0 {
				t.Fatalf("onTempFolder called %v, git runs %d", called, runs)
			}
		})
	}
}

func TestEntryPreChecks(t *testing.T) {
	setup := func(t *testing.T) (*Copier, string) {
		return newTestCopier(runtime.GOOS), t.TempDir()
	}
	call := func(c *Copier, dest, name string) (ports.CopyResult, []string) {
		var announced []string
		_, res, ok := c.preChecks(dest, snap("o", name), func(p string) { announced = append(announced, p) })
		if ok {
			return ports.CopyResult{}, announced
		}
		return res, announced
	}

	t.Run("nothing there continues", func(t *testing.T) {
		c, dest := setup(t)
		p, _, ok := c.preChecks(dest, snap("o", "r"), nil)
		if !ok || p.temp != filepath.Join(dest, "r.repops-incomplete") || p.target != filepath.Join(dest, "r") {
			t.Fatalf("ok=%v paths=%+v", ok, p)
		}
		if got := listDir(t, dest); len(got) != 0 {
			t.Fatalf("pre-checks created %v", got)
		}
	})
	t.Run("missing destination is created, one level", func(t *testing.T) {
		c, base := setup(t)
		dest := filepath.Join(base, "new")
		if _, _, ok := c.preChecks(dest, snap("o", "r"), nil); !ok {
			t.Fatal("not ok")
		}
		if fi, err := os.Stat(dest); err != nil || !fi.IsDir() {
			t.Fatal("destination not created")
		}
		deep := filepath.Join(base, "a", "b")
		res, _ := call(c, deep, "r")
		if res.Status != ports.CopyLocalError {
			t.Fatalf("two missing levels: %+v", res)
		}
		if _, err := os.Lstat(filepath.Join(base, "a")); err == nil {
			t.Fatal("a parent level was created")
		}
	})
	t.Run("relative destination", func(t *testing.T) {
		c, _ := setup(t)
		if res, _ := call(c, "rel", "r"); res.Status != ports.CopyLocalError {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("destination is a file", func(t *testing.T) {
		c, base := setup(t)
		f := filepath.Join(base, "f")
		mustWrite(t, f, "keep")
		if res, _ := call(c, f, "r"); res.Status != ports.CopyLocalError {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("empty target is used", func(t *testing.T) {
		c, dest := setup(t)
		if err := os.Mkdir(filepath.Join(dest, "r"), 0o777); err != nil {
			t.Fatal(err)
		}
		if _, _, ok := c.preChecks(dest, snap("o", "r"), nil); !ok {
			t.Fatal("an empty target must continue")
		}
		if _, err := os.Stat(filepath.Join(dest, "r")); err != nil {
			t.Fatal("the empty target was removed by the pre-check")
		}
	})
	t.Run("non-empty target", func(t *testing.T) {
		c, dest := setup(t)
		_ = os.Mkdir(filepath.Join(dest, "r"), 0o777)
		mustWrite(t, filepath.Join(dest, "r", "keep.txt"), "keep")
		res, announced := call(c, dest, "r")
		wantPreCheck(t, res, ports.PreCheckTargetNotEmpty)
		if len(announced) != 0 || res.TempFolder != "" {
			t.Fatalf("announced %v temp %q", announced, res.TempFolder)
		}
		if b, _ := os.ReadFile(filepath.Join(dest, "r", "keep.txt")); string(b) != "keep" {
			t.Fatal("content changed")
		}
	})
	t.Run("target is a file", func(t *testing.T) {
		c, dest := setup(t)
		mustWrite(t, filepath.Join(dest, "r"), "keep")
		res, _ := call(c, dest, "r")
		wantPreCheck(t, res, ports.PreCheckTargetNotEmpty)
		if b, _ := os.ReadFile(filepath.Join(dest, "r")); string(b) != "keep" {
			t.Fatal("content changed")
		}
	})
	t.Run("temporary folder exists", func(t *testing.T) {
		c, dest := setup(t)
		temp := filepath.Join(dest, "r.repops-incomplete")
		_ = os.Mkdir(temp, 0o777)
		mustWrite(t, filepath.Join(temp, "partial"), "keep")
		res, announced := call(c, dest, "r")
		wantPreCheck(t, res, ports.PreCheckTempExists)
		if res.TempFolder != temp || len(announced) != 1 || announced[0] != temp {
			t.Fatalf("temp %q announced %v", res.TempFolder, announced)
		}
		if b, _ := os.ReadFile(filepath.Join(temp, "partial")); string(b) != "keep" {
			t.Fatal("the leftover was touched")
		}
	})
	t.Run("temporary entry is a file", func(t *testing.T) {
		c, dest := setup(t)
		mustWrite(t, filepath.Join(dest, "r.repops-incomplete"), "keep")
		res, announced := call(c, dest, "r")
		wantPreCheck(t, res, ports.PreCheckTargetNotEmpty)
		if len(announced) != 0 || res.TempFolder != "" {
			t.Fatalf("a file is not a folder of RepOps: announced %v temp %q", announced, res.TempFolder)
		}
	})
	t.Run("temporary folder and non-empty target: the temporary folder wins", func(t *testing.T) {
		c, dest := setup(t)
		_ = os.Mkdir(filepath.Join(dest, "r.repops-incomplete"), 0o777)
		mustWrite(t, filepath.Join(dest, "r"), "keep")
		res, _ := call(c, dest, "r")
		wantPreCheck(t, res, ports.PreCheckTempExists)
	})
	t.Run("destination that is a link to a folder is allowed", func(t *testing.T) {
		c, base := setup(t)
		real := filepath.Join(base, "real")
		_ = os.Mkdir(real, 0o777)
		link := filepath.Join(base, "link")
		if err := makeLink(t, link, real); err != nil {
			t.Skipf("cannot create a link here: %v", err)
		}
		if _, _, ok := c.preChecks(link, snap("o", "r"), nil); !ok {
			t.Fatal("a link to a folder is a valid destination (SQ-5)")
		}
	})
}

// makeLink creates a directory link: a junction on Windows (no privilege
// needed), a symbolic link elsewhere.
func makeLink(t *testing.T, link, target string) error {
	t.Helper()
	if runtime.GOOS == "windows" {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
		if err != nil {
			return errors.New(strings.TrimSpace(string(out)))
		}
		return nil
	}
	return os.Symlink(target, link)
}

// AC-25: a link (and on Windows a junction) as the target or the temporary
// entry is refused and never followed, never announced.
func TestLinkedEntriesAreOutsideDestination(t *testing.T) {
	for _, entry := range []string{"r", "r.repops-incomplete"} {
		t.Run(entry, func(t *testing.T) {
			c := newTestCopier(runtime.GOOS)
			base := t.TempDir()
			dest := filepath.Join(base, "dest")
			outside := filepath.Join(base, "outside")
			_ = os.Mkdir(dest, 0o777)
			_ = os.Mkdir(outside, 0o777)
			mustWrite(t, filepath.Join(outside, "keep.txt"), "keep")
			if err := makeLink(t, filepath.Join(dest, entry), outside); err != nil {
				t.Skipf("cannot create a link here: %v", err)
			}
			var announced []string
			_, res, ok := c.preChecks(dest, snap("o", "r"), func(p string) { announced = append(announced, p) })
			if ok {
				t.Fatal("a link must be refused")
			}
			wantPreCheck(t, res, ports.PreCheckOutsideDestination)
			if len(announced) != 0 || res.TempFolder != "" {
				t.Fatalf("a link must not be announced: %v %q", announced, res.TempFolder)
			}
			if got := listDir(t, outside); len(got) != 1 || got[0] != "keep.txt" {
				t.Fatalf("the link target was touched: %v", got)
			}
		})
	}
}

// QA-P5-8: the decision is by an allowlist of types, so a link to a file or a
// dangling link is refused too.
func TestDanglingAndFileLinksAreRefused(t *testing.T) {
	c := newTestCopier(runtime.GOOS)
	dest := t.TempDir()
	if err := os.Symlink(filepath.Join(dest, "missing"), filepath.Join(dest, "r")); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	_, res, ok := c.preChecks(dest, snap("o", "r"), nil)
	if ok {
		t.Fatal("must be refused")
	}
	wantPreCheck(t, res, ports.PreCheckOutsideDestination)
}

// D-034, D-035: the limit is 220 UTF-8 bytes of the temporary path, counted
// the same way for ASCII and non-ASCII folders (QA-Z5-4).
func TestWindowsPathLimitBoundary(t *testing.T) {
	const name = "repo"
	for _, filler := range []string{"", string(rune(0x00e9)), string(rune(0x20ac)), string(rune(0x1f600))} {
		t.Run("filler_bytes_"+string(rune('0'+len(filler))), func(t *testing.T) {
			base := t.TempDir()
			for _, want := range []int{windowsPathLimit, windowsPathLimit + 1} {
				// len(temp) = len(base) + 1 + len(component) + 1 + len(name + suffix)
				comp := want - len(base) - 2 - len(name+tempSuffix)
				lead := strings.Repeat(filler, 5)
				if comp < len(lead) {
					t.Skipf("the temporary folder path is too long for this test: %d", len(base))
				}
				dest := filepath.Join(base, lead+strings.Repeat("a", comp-len(lead)))
				if got := len(filepath.Join(dest, name+tempSuffix)); got != want {
					t.Fatalf("built a path of %d bytes, want %d", got, want)
				}
				if err := os.Mkdir(dest, 0o777); err != nil {
					t.Skipf("cannot create the folder: %v", err)
				}
				_, res, ok := newTestCopier("windows").preChecks(dest, snap("o", name), nil)
				if want == windowsPathLimit && !ok {
					t.Errorf("%d bytes must be accepted, got %+v", want, res)
				}
				if want == windowsPathLimit+1 {
					wantPreCheck(t, res, ports.PreCheckPathTooLong)
				}
				// The same path on another OS is never a path-length failure.
				if _, res, ok := newTestCopier("linux").preChecks(dest, snap("o", name), nil); !ok {
					t.Errorf("linux rule: %+v", res)
				}
			}
		})
	}
}

// Defense in depth: every temporary and target path is a direct child of dest.
func TestResolvedPathsAreDirectChildren(t *testing.T) {
	c := newTestCopier(runtime.GOOS)
	dest := t.TempDir()
	p, _, ok := c.preChecks(dest+string(filepath.Separator)+string(filepath.Separator), snap("o", "r"), nil)
	if !ok {
		t.Fatal("not ok")
	}
	for _, e := range []string{p.temp, p.target} {
		if filepath.Dir(e) != filepath.Clean(dest) {
			t.Errorf("%q is not a direct child of %q", e, dest)
		}
	}
}

// A pre-check failure of Copy never looks for git and never starts it, and the
// result stays a pre-check even when git is missing.
func TestCopyPreCheckBeforeGit(t *testing.T) {
	c := newTestCopier(runtime.GOOS)
	c.lookPath = func(string) (string, error) { return "", errors.New("no git") }
	runs := 0
	c.observer = func(runInfo) { runs++ }
	dest := t.TempDir()
	mustWrite(t, filepath.Join(dest, "r"), "keep")
	res := c.Copy(context.Background(), ports.NewSecret("x"), snap("o", "r"), dest, nil)
	wantPreCheck(t, res, ports.PreCheckTargetNotEmpty)
	if runs != 0 {
		t.Fatalf("%d git runs", runs)
	}
}

// A copy that passes the pre-checks but cannot start git fails closed: it is
// unclassified (never verified), creates no temporary folder, and a done
// context is interrupted. The reference check never matches without git.
func TestCopyWithoutGitFailsClosed(t *testing.T) {
	c := newTestCopier(runtime.GOOS)
	c.lookPath = func(string) (string, error) { return "", errors.New("no git") }
	dest := t.TempDir()
	called := false
	res := c.Copy(context.Background(), ports.NewSecret("x"), snap("o", "r"), dest, func(string) { called = true })
	if res.Status != ports.CopyUnclassified || res.TempFolder != "" || called {
		t.Fatalf("status %d temp %q announced %v", res.Status, res.TempFolder, called)
	}
	if got := listDir(t, dest); len(got) != 0 {
		t.Fatalf("created %v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if res := c.Copy(ctx, ports.NewSecret("x"), snap("o", "r"), dest, nil); res.Status != ports.CopyInterrupted {
		t.Fatalf("done context: status %d", res.Status)
	}
	copyPath := filepath.Join(dest, "r")
	if err := os.Mkdir(copyPath, 0o777); err != nil {
		t.Fatal(err)
	}
	res2 := c.CheckReferences(context.Background(), ports.NewSecret("x"), snap("o", "r"), copyPath)
	if res2.Status != ports.RefsUnclassified {
		t.Fatalf("the reference check without git: status %d", res2.Status)
	}
}

// QA-S4-7: the adapter does not create a destination whose own name is not
// valid on Windows (a reserved device name, a trailing dot or space), whatever
// the command did before. Nothing is created; a root has no such name.
func TestWindowsDestinationNameIsRefusedBeforeAnythingIsCreated(t *testing.T) {
	c := newTestCopier("windows")
	base := t.TempDir()
	for _, name := range []string{"CON", "con", "NUL", "aux.txt", "COM1", "lpt0", "dest.", "dest ", "x.y."} {
		dest := base + string(filepath.Separator) + name
		_, res, ok := c.preChecks(dest, snap("o", "r"), nil)
		if ok || res.Status != ports.CopyLocalError {
			t.Errorf("%q: ok=%v res=%+v", name, ok, res)
		}
		if got := listDir(t, base); len(got) != 0 {
			t.Fatalf("%q: created %v", name, got)
		}
	}
	for _, p := range []string{`C:\`, `\server\share`, `C:\dest`, `C:\a.b\dest`, `C:\console`} {
		if destNameProblem(p) {
			t.Errorf("%q must be accepted", p)
		}
	}
	// Other systems do not apply the rule (not run on Windows, where it would create a folder named CON).
	if runtime.GOOS != "windows" {
		cl := newTestCopier("linux")
		dest := filepath.Join(base, "CON")
		if _, _, ok := cl.preChecks(dest, snap("o", "r"), nil); !ok {
			t.Error("a folder named CON is fine off Windows")
		}
	}
}

// QA slice 4 opinion 5: the rule of reserved Windows names is written here and in
// the command (internal/cli cannot import this package). This table is the
// same, row for row, as reservedNameTable in internal/cli/deleteprompts_test.go
// (the superscript names, which only a destination folder can hold, SQ-6, are
// checked after the table, as there); a drift fails one of the two tests.
func TestReservedNameTableOfTheCommand(t *testing.T) {
	table := []struct {
		name     string
		reserved bool
	}{
		{"CON", true}, {"con", true}, {"Con", true}, {"PRN", true}, {"AUX", true}, {"NUL", true}, {"nul.txt", true},
		{"COM0", true}, {"com1", true}, {"COM9", true}, {"LPT0", true}, {"lpt1", true}, {"LPT9.txt", true},
		{"CONIN$", true}, {"conout$", true}, {"CON .txt", true}, {"aux  .a.b", true}, {"com1.tar.gz", true},
		{"COM10", false}, {"CON1", false}, {"COMX", false}, {"LPT", false}, {"COM", false}, {"console", false},
		{"conin", false}, {"nul0", false}, {"xcon", false}, {"con-x", false}, {".con", false}, {"", false},
		{"a.con", false}, {"K", false},
		{string(rune(0x212a)), false}, {"AU" + string(rune(0x17f)), false}, {"nu" + string(rune(0x17f)) + "l", false},
	}
	for _, c := range table {
		if got := isReservedWindowsName(c.name); got != c.reserved {
			t.Errorf("isReservedWindowsName(%q) = %v, want %v", c.name, got, c.reserved)
		}
	}
	// QA-S6-6: COM and LPT with a superscript one, two or three, with an
	// extension and trailing spaces as for the ASCII digits; not with two of them.
	for _, c := range []string{"COM", "lpt", "Com"} {
		for _, s := range superscriptDigits {
			for _, name := range []string{c + s, c + s + ".txt", c + s + " .x"} {
				if !isReservedWindowsName(name) {
					t.Errorf("%q must be reserved (SQ-6)", name)
				}
			}
			if isReservedWindowsName(c+s+s) || isReservedWindowsName("x"+c+s) || isReservedWindowsName(s) {
				t.Errorf("%q followed or preceded by more text must not be reserved", c+s)
			}
		}
	}
}

// QA-S6-6, QA-S7-5: every segment of the destination is checked on Windows, not
// only the last one, for the reserved names (superscript ones included), a
// trailing dot and a trailing space; a segment that only looks like one is fine.
func TestWindowsDestinationChecksEverySegment(t *testing.T) {
	sup := string(rune(0x00b9))
	for _, p := range []string{
		`C:\CON\dest`, `C:\a\aux.txt\b\dest`, `C:\a\com` + sup + `\dest`, `C:\x\LPT` + sup + `.txt`, `C:\dir.\dest`,
		`C:\dir \dest`, `\\server\share\nul\dest`, `C:\a\b\COM0`, "C:/x/CON/dest", `D:\conin$\x`,
	} {
		if !destNameProblem(p) {
			t.Errorf("%q must be refused", p)
		}
	}
	for _, p := range []string{`C:\`, `C:\dest`, `C:\console\dest`, `C:\a.b\c\dest`, `\\server\share`, `\\server\share\dest`,
		`C:\com10\dest`, `C:\xcon\dest`, `C:\a\.con\dest`} {
		if destNameProblem(p) {
			t.Errorf("%q must be accepted", p)
		}
	}
	// And through the pre-checks, on any host: nothing is created.
	c := newTestCopier("windows")
	base := t.TempDir()
	for _, mid := range []string{"CON", "com" + sup, "dir.", "dir "} {
		dest := filepath.Join(base, mid, "dest")
		_, res, ok := c.preChecks(dest, snap("o", "r"), nil)
		if ok || res.Status != ports.CopyLocalError {
			t.Errorf("%q: ok=%v res=%+v", mid, ok, res)
		}
	}
	if got := listDir(t, base); len(got) != 0 {
		t.Fatalf("created %v", got)
	}
}

// The limit is the one constant of the core, shared with the command's check.
func TestPathLimitIsTheSharedConstant(t *testing.T) {
	if windowsPathLimit != ports.WindowsPathLimit {
		t.Fatalf("windowsPathLimit %d is not ports.WindowsPathLimit %d", windowsPathLimit, ports.WindowsPathLimit)
	}
}
