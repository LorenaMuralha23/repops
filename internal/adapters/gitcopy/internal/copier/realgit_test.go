package copier_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// seedMany creates <repos>/many.git: main plus n lightweight tags written
// straight into packed-refs (the plan's "many" repository, §9.3).
func seedMany(t testing.TB, repos string, n int) {
	t.Helper()
	work := t.TempDir()
	plainGit(t, work, "init", "--quiet", "-b", "main")
	if err := os.WriteFile(filepath.Join(work, "f.txt"), []byte("many"), 0o600); err != nil {
		t.Fatal(err)
	}
	plainGit(t, work, "add", "f.txt")
	plainGit(t, work, "commit", "--quiet", "-m", "one")
	plainGit(t, repos, "clone", "--quiet", "--bare", work, "many.git")
	oid := plainGit(t, work, "rev-parse", "HEAD")
	var b bytes.Buffer
	b.WriteString("# pack-refs with: peeled fully-peeled sorted \n")
	fmt.Fprintf(&b, "%s refs/heads/main\n", oid)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%s refs/tags/t%05d\n", oid, i)
	}
	if err := os.WriteFile(filepath.Join(repos, "many.git", "packed-refs"), b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(repos, "many.git", "refs", "heads", "main")) // the packed value is the one
}

// QA-P5-2 case (1), real git: a reference missing from the copy BEYOND the
// capture limit. The cap is lowered to 100 KiB, the repository has 3,000 tags
// (about 174 KiB per list). A truncating implementation would compare the
// first 100 KiB of both lists, which are equal. (The plan says 20,000 tags and
// 1 MiB; the local git http-backend behind net/http/cgi answers the fetch of a
// 20,000-tag clone with HTTP 400, observed, so the same shape is used at a
// size the test server serves. Reported as a deviation.) The result must be a failure,
// never a match, through Copy and through CheckReferences; and with the real
// cap the same repository verifies.
func TestReferenceListOverTheCapWithRealGit(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{extraSeed: func(t testing.TB, repos string) { seedMany(t, repos, 3000) }})
	// With the real 64 MiB cap the big repository verifies, and the check matches.
	dest := t.TempDir()
	res, _ := e.copy(context.Background(), "many", dest)
	if res.Status != ports.CopyVerified {
		t.Fatalf("with the real cap: %+v", res)
	}
	if r := e.check(context.Background(), "many", res.CopyPath); r.Status != ports.RefsMatch {
		t.Fatalf("check with the real cap: %+v", r)
	}
	e.c.SetRefCap(100 << 10)
	// One reference (the last one, beyond the cap) is missing from the copy.
	plainGit(t, res.CopyPath, "update-ref", "-d", "refs/tags/t02999")
	r := e.check(context.Background(), "many", res.CopyPath)
	if r.Status == ports.RefsMatch || r.Status != ports.RefsUnclassified || !strings.Contains(r.Text.String(), "reference list too large") {
		t.Fatalf("check over the cap: %+v", r)
	}
	// The same through Copy: the clone is complete, a tag is removed from the
	// clone before the comparison runs, and the copy is never verified.
	e.c.SetHook(func(point, path string) {
		if point == "before-verify" {
			if err := gitRunErr(path, "update-ref", "-d", "refs/tags/t02999"); err != nil {
				t.Error(err)
			}
		}
	})
	dest2 := t.TempDir()
	res2, _ := e.copy(context.Background(), "many", dest2)
	if res2.Status != ports.CopyUnclassified || res2.CopyPath != "" || !strings.Contains(res2.Text.String(), "reference list too large") {
		t.Fatalf("copy over the cap: %+v", res2)
	}
	wantNoEntry(t, filepath.Join(dest2, "many"))
}

// seedBig creates <repos>/big.git with a 300 KiB incompressible file, so the
// pack response is larger than a scripted stall point.
func seedBig(t testing.TB, repos string) {
	t.Helper()
	work := t.TempDir()
	plainGit(t, work, "init", "--quiet", "-b", "main")
	data := make([]byte, 300<<10)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "blob.bin"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	plainGit(t, work, "add", "blob.bin")
	plainGit(t, work, "commit", "--quiet", "-m", "big")
	plainGit(t, repos, "clone", "--quiet", "--bare", work, "big.git")
}

func gitRunErr(dir string, args ...string) error {
	_, err := gitRun(dir, append([]string{"--git-dir=" + dir}, args...)...)
	return err
}

// AC-26 (and AC-22 results): the local server answers git on the clone and,
// separately, on the reference check. The detail of each class is recorded in
// the log; the 301 is unclassified and never deleted.
func TestGitFailureClassesOnCloneAndOnReferenceCheck(t *testing.T) {
	if out, err := exec.Command("git", "--version").Output(); err == nil { // D-036 safeguard 3
		t.Logf("pattern test runs with %s", strings.TrimSpace(string(out)))
	}
	cases := []struct {
		name string
		mode gitcopytest.Mode
		copy ports.CopyStatus
		ref  ports.RefStatus // 0: not applicable to the reference check
	}{
		{"401", gitcopytest.Mode{Status: 401}, ports.CopyUnauthorized, ports.RefsUnauthorized},
		{"403 (remote text)", gitcopytest.Mode{Status: 403}, ports.CopyForbidden, ports.RefsForbidden},
		{"404", gitcopytest.Mode{Status: 404}, ports.CopyNotFound, ports.RefsNotFound},
		{"connection closed", gitcopytest.Mode{Close: true}, ports.CopyNetworkError, ports.RefsNetworkError},
		{"500 (remote text, not local)", gitcopytest.Mode{Status: 500}, ports.CopyUnclassified, ports.RefsUnclassified},
		{"301 to another path", gitcopytest.Mode{Status: 301, Redirect: "/o/other.git/"}, ports.CopyUnclassified, ports.RefsUnclassified},
		{"403 on the upload-pack POST", gitcopytest.Mode{PackStatus: 403}, ports.CopyForbidden, 0},
	}
	for _, tc := range cases {
		t.Run("clone "+tc.name, func(t *testing.T) {
			e := newOwnerEnv(t, ownerOpts{modes: map[string]gitcopytest.Mode{"alpha": tc.mode}})
			dest := t.TempDir()
			res, ann := e.copy(context.Background(), "alpha", dest)
			t.Logf("clone detail: status %d text %q", res.Status, res.Text.String())
			if res.Status != tc.copy {
				t.Fatalf("status %d, want %d", res.Status, tc.copy)
			}
			temp := filepath.Join(dest, "alpha"+tempSuffix)
			if res.TempFolder != temp || len(ann) != 1 || res.CopyPath != "" {
				t.Errorf("TempFolder %q, announcements %v, CopyPath %q", res.TempFolder, ann, res.CopyPath)
			}
			wantNoEntry(t, filepath.Join(dest, "alpha"))
			if strings.Contains(res.Text.String(), e.srv.Token()) {
				t.Error("the detail holds the credential")
			}
		})
		if tc.ref == 0 {
			continue
		}
		t.Run("check "+tc.name, func(t *testing.T) {
			e := newOwnerEnv(t, ownerOpts{})
			dest := t.TempDir()
			res, _ := e.copy(context.Background(), "alpha", dest)
			if res.Status != ports.CopyVerified {
				t.Fatalf("copy %+v", res)
			}
			e.srv.SetMode("alpha", tc.mode)
			r := e.check(context.Background(), "alpha", res.CopyPath)
			t.Logf("check detail: status %d text %q", r.Status, r.Text.String())
			if r.Status != tc.ref {
				t.Fatalf("status %d, want %d", r.Status, tc.ref)
			}
		})
	}
}

// S-11 item 8, D-5: a stall in the middle of the pack is git's own low-speed
// abort: a network error, with the temporary folder reported. The test value
// is 3 s; the detection takes about lowSpeedTime + 7 s (step zero Z-5).
func TestStallIsANetworkError(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{lowSpeedTime: 3 * time.Second, extraSeed: seedBig,
		modes: map[string]gitcopytest.Mode{"big": {StallAfter: 4096}}})
	dest := t.TempDir()
	start := time.Now()
	res, _ := e.copy(context.Background(), "big", dest)
	t.Logf("stall: ended after %s with status %d, text %q", time.Since(start).Round(time.Second), res.Status, res.Text.String())
	if res.Status != ports.CopyNetworkError || res.TempFolder != filepath.Join(dest, "big"+tempSuffix) {
		t.Fatalf("result %+v", res)
	}
	if time.Since(start) < 3*time.Second {
		t.Errorf("ended before the low-speed time: %s", time.Since(start))
	}
}

// QA-S4-3, QA-Z5-4, ADR-0006 PoC-3 (c): the Windows temporary path limit is
// 220 UTF-8 BYTES. A COMPLETE clone succeeds at exactly 220 bytes with
// non-ASCII characters in the path; the copier refuses 221 before git starts;
// and git itself, run through the runner at 221 bytes, refuses it too (so the
// constant is not too lax for non-ASCII paths).
func TestWindowsPathBoundaryWithAClone(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the 220-byte limit is a Windows limit; the rule itself is tested on every OS in the unit tests")
	}
	e := newOwnerEnv(t, ownerOpts{})
	base := t.TempDir()
	// dest = base \ <padding>; temp = dest \ alpha.repops-incomplete.
	build := func(total int) string {
		fixed := len(filepath.Join(base, "x", "alpha"+tempSuffix)) - 1 // without the padding's one byte
		pad := total - fixed
		seg := strings.Repeat(string(rune(0xe9)), pad/2) + strings.Repeat("a", pad%2) // U+00E9, 2 bytes in UTF-8
		return filepath.Join(base, seg)
	}
	dest := build(220)
	if got := len(filepath.Join(dest, "alpha"+tempSuffix)); got != 220 {
		t.Fatalf("test setup: the temporary path has %d bytes", got)
	}
	res, _ := e.copy(context.Background(), "alpha", dest)
	if res.Status != ports.CopyVerified {
		t.Fatalf("a complete clone at 220 bytes failed: %+v", res)
	}
	if got := copyRefs(t, res.CopyPath); len(got) != 4 {
		t.Errorf("references %v", got)
	}
	// 221: the pre-check refuses, git never starts.
	dest221 := build(221)
	if got := len(filepath.Join(dest221, "alpha"+tempSuffix)); got != 221 {
		t.Fatalf("test setup: the temporary path has %d bytes", got)
	}
	before := e.startedCount()
	res221, _ := e.copy(context.Background(), "alpha", dest221)
	if res221.Status != ports.CopyPreCheck || res221.PreCheck != ports.PreCheckPathTooLong || e.startedCount() != before {
		t.Fatalf("221 bytes: %+v (git started: %v)", res221, e.startedCount() != before)
	}
	// Plain git through the runner at 221 bytes is refused by git itself.
	if err := os.MkdirAll(dest221, 0o777); err != nil {
		t.Fatal(err)
	}
	out := e.run(context.Background(), "clone", "--bare", "--quiet", "--", e.srv.URL()+"/o/alpha.git",
		filepath.Join(dest221, "alpha"+tempSuffix))
	t.Logf("git at 221 bytes: exit %d, stderr %q", out.ExitCode, out.Stderr)
	if out.ExitCode == 0 {
		t.Error("git accepted a 221-byte path: the limit would be too strict, re-check ADR-0006")
	}
}
