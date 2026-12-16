package copier_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// gitStdin runs plain git with the given standard input, for git mktree.
func gitStdin(t testing.TB, dir, input string, args ...string) string {
	t.Helper()
	cmd := exec.Command(requireGit(t), args...)
	cmd.Dir = dir
	cmd.Env = cleanGitEnv(t)
	cmd.Stdin = strings.NewReader(input)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, errb.String())
	}
	return strings.TrimSpace(out.String())
}

// seedHostile creates <repos>/<name>.git, a bare repository whose content is
// hostile (AC-24): a .gitmodules pointing at a second path of the same server,
// a .gitattributes that routes files to the lfs filter and to a custom filter,
// an LFS pointer file, symbolic-link entries (as objects, no link is created on
// disk), a gitlink, and, with dotGit, a file at .git/hooks/post-checkout (git
// refuses to check such a path out, so the control clone leaves it out).
func seedHostile(t testing.TB, repos, name, serverURL string, dotGit bool) {
	t.Helper()
	plainGit(t, repos, "init", "--quiet", "--bare", "-b", "main", name+".git")
	bare := filepath.Join(repos, name+".git")
	tmp := t.TempDir()
	n := 0
	blob := func(content string) string {
		n++
		f := filepath.Join(tmp, fmt.Sprint("b", n))
		if err := os.WriteFile(f, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return plainGit(t, bare, "hash-object", "-w", f)
	}
	var listing strings.Builder
	add := func(mode, kind, oid, path string) { fmt.Fprintf(&listing, "%s %s %s\t%s\n", mode, kind, oid, path) }
	add("100644", "blob", blob("[submodule \"evil\"]\n\tpath = evil\n\turl = "+serverURL+"/o/second.git\n"), ".gitmodules")
	add("100644", "blob", blob("*.dat filter=evil\n*.bin filter=lfs diff=lfs merge=lfs -text\n"), ".gitattributes")
	add("100644", "blob", blob("version https://git-lfs.github.com/spec/v1\noid sha256:"+strings.Repeat("0", 64)+"\nsize 12345\n"), "big.bin")
	add("100644", "blob", blob("payload"), "data.dat")
	add("120000", "blob", blob("../outside"), "link")
	add("120000", "blob", blob("/etc/passwd"), "link-abs")
	add("160000", "commit", strings.Repeat("a", 40), "evil")
	if dotGit {
		hook := blob("#!/bin/sh\necho hook\n")
		t1 := gitStdin(t, bare, "100755 blob "+hook+"\tpost-checkout\n", "mktree")
		t2 := gitStdin(t, bare, "040000 tree "+t1+"\thooks\n", "mktree")
		add("040000", "tree", t2, ".git")
	}
	tree := gitStdin(t, bare, listing.String(), "mktree", "--missing")
	commit := plainGit(t, bare, "commit-tree", tree, "-m", "hostile")
	plainGit(t, bare, "update-ref", "refs/heads/main", commit)
}

// AC-24 (S-12): a repository with a .gitmodules to a second server path, a
// .gitattributes with filter=lfs and a custom filter, LFS pointer files,
// symbolic-link entries and a file at .git/hooks/post-checkout, with a hostile
// global configuration that defines both filters as commands that write a
// marker file and a hooksPath whose hook writes one. A CONTROL clone with plain
// git proves the filters are effective on this machine. The copy is bare with
// no working tree, the second server path and any LFS endpoint get no request,
// no marker is created, and the copy verifies.
func TestHostileRepositoryContent(t *testing.T) {
	e := newOwnerEnv(t, ownerOpts{})
	seedHostile(t, e.repos, "hostile", e.srv.URL(), true)
	seedHostile(t, e.repos, "hostilecontrol", e.srv.URL(), false)
	plainGit(t, e.repos, "init", "--quiet", "--bare", "second.git")

	mdir := t.TempDir()
	slash := filepath.ToSlash
	script := filepath.Join(mdir, "evil.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho x > \"$1\"\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	markers := map[string]string{"evil": filepath.Join(mdir, "marker-evil"), "lfs": filepath.Join(mdir, "marker-lfs"),
		"hook": filepath.Join(mdir, "marker-hook")}
	hooks := filepath.Join(mdir, "hooks")
	if err := os.Mkdir(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	hookBody := "#!/bin/sh\necho x > \"" + slash(markers["hook"]) + "\"\n"
	for _, h := range []string{"post-checkout", "post-merge", "post-update", "pre-receive", "update", "reference-transaction"} {
		if err := os.WriteFile(filepath.Join(hooks, h), []byte(hookBody), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := fmt.Sprintf("[filter \"evil\"]\n\tsmudge = sh \\\"%s\\\" \\\"%s\\\"\n\tclean = cat\n"+
		"[filter \"lfs\"]\n\tsmudge = sh \\\"%s\\\" \\\"%s\\\"\n\tclean = cat\n"+
		"[core]\n\thooksPath = %s\n", slash(script), slash(markers["evil"]), slash(script), slash(markers["lfs"]), slash(hooks))
	cfgFile := filepath.Join(mdir, "hostile.gitconfig")
	if err := os.WriteFile(cfgFile, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfgFile)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	// Control: plain git with the same hostile configuration runs the filters.
	pre := []string{"-c", "http.sslCAInfo=" + e.srv.CAFile(),
		"-c", "http." + e.srv.URL() + "/.extraHeader=Authorization: Basic " +
			base64.StdEncoding.EncodeToString([]byte("x-access-token:"+e.srv.Token()))}
	if runtime.GOOS == "windows" {
		pre = append(pre, "-c", "http.sslBackend=schannel", "-c", "http.schannelUseSSLCAInfo=true")
	}
	ctrl := exec.Command(requireGit(t), append(pre, "clone", "--quiet", e.srv.URL()+"/o/hostilecontrol.git", filepath.Join(t.TempDir(), "w"))...)
	ctrl.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	if out, err := ctrl.CombinedOutput(); err != nil {
		t.Fatalf("control clone: %v\n%s", err, out)
	}
	for _, k := range []string{"evil", "lfs", "hook"} {
		if !fileExists(markers[k]) {
			t.Fatalf("the control did not run the %s filter: the hostile setting is not effective here", k)
		}
		if err := os.Remove(markers[k]); err != nil {
			t.Fatal(err)
		}
	}
	reqsBefore := len(e.srv.Requests())

	dest := t.TempDir()
	res, _ := e.copy(context.Background(), "hostile", dest)
	if res.Status != ports.CopyVerified || res.CopyPath != filepath.Join(dest, "hostile") {
		t.Fatalf("result %+v", res)
	}
	for k, m := range markers {
		if fileExists(m) {
			t.Errorf("the %s marker was created: a hostile setting ran", k)
		}
	}
	for _, f := range []string{".gitmodules", ".gitattributes", "big.bin", "data.dat", "link", "evil", ".git"} {
		wantNoEntry(t, filepath.Join(res.CopyPath, f)) // bare: no working tree
	}
	if _, err := os.Stat(filepath.Join(res.CopyPath, "HEAD")); err != nil {
		t.Errorf("not a bare repository: %v", err)
	}
	reqs := e.srv.Requests()[reqsBefore:]
	if len(reqs) == 0 {
		t.Fatal("no request reached the server")
	}
	for _, r := range reqs {
		if !strings.HasPrefix(r.Path, "/o/hostile.git/") || strings.Contains(strings.ToLower(r.Path), "lfs") {
			t.Errorf("an unexpected request: %s %s", r.Method, r.Path)
		}
	}
	// The copy is deletable: the reference check matches.
	if r := e.check(context.Background(), "hostile", res.CopyPath); r.Status != ports.RefsMatch {
		t.Errorf("check %+v", r)
	}
}
