package copier_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

var (
	oidA  = strings.Repeat("a", 40)
	oidB  = strings.Repeat("b", 40)
	oid64 = strings.Repeat("c", 64)
)

// AC-27, QA-P5-2: the grammar of a reference list, line by line.
func TestParseRefListGrammar(t *testing.T) {
	const tab, sp = '\t', ' '
	ok := func(name string, out string, sep byte, peeled bool, wantRefs int, wantLen int) {
		t.Run("ok "+name, func(t *testing.T) {
			refs, n, accepted := copier.ParseRefList([]byte(out), sep, peeled)
			if !accepted || len(refs) != wantRefs || n != wantLen {
				t.Errorf("accepted=%v refs=%v hashLen=%d", accepted, refs, n)
			}
		})
	}
	bad := func(name string, out string, sep byte, peeled bool) {
		t.Run("bad "+name, func(t *testing.T) {
			if refs, _, accepted := copier.ParseRefList([]byte(out), sep, peeled); accepted {
				t.Errorf("accepted %v", refs)
			}
		})
	}
	ok("empty output", "", tab, true, 0, 0)
	ok("one line with terminator", oidA+"\trefs/heads/main\n", tab, true, 1, 40)
	ok("one line without terminator", oidA+"\trefs/heads/main", tab, true, 1, 40)
	ok("two lines", oidA+"\trefs/heads/main\n"+oidB+"\trefs/tags/v1\n", tab, true, 2, 40)
	ok("space separator", oidA+" refs/heads/main\n", sp, false, 1, 40)
	ok("sha-256", oid64+"\trefs/heads/main\n", tab, true, 1, 64)
	ok("peeled skipped on ls-remote", oidA+"\trefs/tags/v1\n"+oidB+"\trefs/tags/v1^{}\n", tab, true, 1, 40)
	ok("CRLF", oidA+"\trefs/heads/main\r\n"+oidB+"\trefs/tags/v1\r\n", tab, true, 2, 40)
	ok("slashes and dots in names", oidA+"\trefs/heads/feature/x.y-z_1\n", tab, true, 1, 40)

	bad("empty line", "\n", tab, true)
	bad("blank line between", oidA+"\trefs/heads/a\n\n"+oidB+"\trefs/heads/b\n", tab, true)
	bad("two terminators", oidA+"\trefs/heads/a\n\n", tab, true)
	bad("tab on the for-each-ref side", oidA+"\trefs/heads/main\n", sp, false)
	bad("space on the ls-remote side", oidA+" refs/heads/main\n", tab, true)
	bad("upper-case hex", strings.ToUpper(oidA)+"\trefs/heads/main\n", tab, true)
	bad("non-hex", strings.Repeat("g", 40)+"\trefs/heads/main\n", tab, true)
	bad("short oid", strings.Repeat("a", 39)+"\trefs/heads/main\n", tab, true)
	bad("long oid", strings.Repeat("a", 41)+"\trefs/heads/main\n", tab, true)
	bad("60-character oid", strings.Repeat("a", 60)+"\trefs/heads/main\n", tab, true)
	bad("trailing space", oidA+"\trefs/heads/main \n", tab, true)
	bad("trailing tab", oidA+"\trefs/heads/main\t\n", tab, true)
	bad("leading space", " "+oidA+"\trefs/heads/main\n", tab, true)
	bad("space in the name", oidA+"\trefs/heads/a b\n", tab, true)
	bad("tab in the name", oidA+"\trefs/heads/a\tb\n", tab, true)
	bad("control character in the name", oidA+"\trefs/heads/a\x01b\n", tab, true)
	bad("NUL in the name", oidA+"\trefs/heads/a\x00b\n", tab, true)
	bad("DEL in the name", oidA+"\trefs/heads/a\x7fb\n", tab, true)
	bad("HEAD", oidA+"\tHEAD\n", tab, true)
	bad("other namespace", oidA+"\trefs/pull/1/head\n", tab, true)
	bad("notes", oidA+"\trefs/notes/commits\n", tab, true)
	bad("empty name", oidA+"\trefs/heads/\n", tab, true)
	bad("no name", oidA+"\t\n", tab, true)
	bad("no separator", oidA+"\n", tab, true)
	bad("garbage", "garbage\n", tab, true)
	bad("duplicate", oidA+"\trefs/heads/main\n"+oidB+"\trefs/heads/main\n", tab, true)
	bad("duplicate identical", oidA+"\trefs/heads/main\n"+oidA+"\trefs/heads/main\n", tab, true)
	bad("duplicate peeled", oidA+"\trefs/tags/v1^{}\n"+oidB+"\trefs/tags/v1^{}\n", tab, true)
	bad("mixed hash lengths", oidA+"\trefs/heads/a\n"+oid64+"\trefs/heads/b\n", tab, true)
	bad("peeled on the for-each-ref side", oidA+" refs/tags/v1^{}\n", sp, false)
	bad("peeled with a bad format", oidA+"\trefs/tags/ v1^{}\n", tab, true)
	bad("peeled line of another namespace", oidA+"\tHEAD^{}\n", tab, true)
}

// standinEnv is a copier whose git is a stand-in that prints scripted output:
// the cases real git does not produce (plan §9.8).
type standinEnv struct {
	c     *copier.Copier
	files string // the stand-in's folder
	dest  string
	name  string
}

func newStandinEnv(t *testing.T, ls, fe string, lsExit, feExit int) *standinEnv {
	t.Helper()
	redirectTemp(t)
	noProxy(t)
	dir := t.TempDir()
	files := map[string]string{
		"stdout-ls-remote":    ls,
		"stdout-for-each-ref": fe,
		"exit-ls-remote":      fmt.Sprint(lsExit),
		"exit-for-each-ref":   fmt.Sprint(feExit),
		"stdout-version":      "git version 2.54.0\n",
		"stdout-clone":        "",
		"exit-clone":          "0",
	}
	path := copier.MakeStandin(t, dir, "standin-git", files)
	c := copier.New(copier.Production())
	c.SetGit(path)
	return &standinEnv{c: c, files: dir, dest: t.TempDir(), name: "r"}
}

func (s *standinEnv) script(t *testing.T, name, content string) {
	t.Helper()
	mustWriteFile(t, filepath.Join(s.files, name), content)
}

func (s *standinEnv) snap() model.RepoSnapshot {
	return model.RepoSnapshot{ID: 1, Owner: "o", Name: s.name}
}

func (s *standinEnv) copy() ports.CopyResult {
	return s.c.Copy(context.Background(), ports.NewSecret(fakeToken), s.snap(), s.dest, nil)
}

// check makes the copy folder CheckReferences needs and runs it.
func (s *standinEnv) check(t *testing.T) ports.RefResult {
	t.Helper()
	p := filepath.Join(s.dest, s.name)
	if err := os.MkdirAll(p, 0o777); err != nil {
		t.Fatal(err)
	}
	return s.c.CheckReferences(context.Background(), ports.NewSecret(fakeToken), s.snap(), p)
}

// AC-27, QA-P5-2 cases (2)..(5), through Copy (step 6) and through
// CheckReferences: a malformed line, a duplicate refname, mixed hash lengths,
// a non-zero exit with complete-looking output, and the shapes that must still
// match. Never verified and never a match unless the lists are strictly equal.
func TestStrictReferenceLists(t *testing.T) {
	good := oidA + "\trefs/heads/main\n" + oidB + "\trefs/tags/v1\n"
	goodLocal := oidA + " refs/heads/main\n" + oidB + " refs/tags/v1\n"
	const unexpected = "unexpected reference list"
	type wantKind int
	const (
		match wantKind = iota
		unclassified
		differ
		network
		unauthorized
	)
	cases := []struct {
		name     string
		ls, fe   string
		lsX, feX int
		lsErr    string
		feErr    string
		want     wantKind
		contains string
	}{
		{name: "equal lists with peeled lines and CRLF", ls: oidA + "\trefs/heads/main\r\n" + oidB + "\trefs/tags/v1\r\n" + oidA + "\trefs/tags/v1^{}\r\n",
			fe: goodLocal, want: match},
		{name: "both empty", want: match},
		{name: "equal sha-256", ls: oid64 + "\trefs/heads/main\n", fe: oid64 + " refs/heads/main\n", want: match},
		{name: "malformed remote line", ls: good + "garbage\n", fe: goodLocal, want: unclassified, contains: unexpected},
		{name: "malformed local line", ls: good, fe: goodLocal + "garbage\n", want: unclassified, contains: unexpected},
		{name: "remote line with spaces instead of a tab", ls: oidA + " refs/heads/main\n" + oidB + " refs/tags/v1\n", fe: goodLocal, want: unclassified, contains: unexpected},
		{name: "local line with a tab", ls: good, fe: oidA + "\trefs/heads/main\n" + oidB + "\trefs/tags/v1\n", want: unclassified, contains: unexpected},
		{name: "duplicate remote refname", ls: good + oidA + "\trefs/heads/main\n", fe: goodLocal, want: unclassified, contains: unexpected},
		{name: "duplicate local refname", ls: good, fe: goodLocal + oidA + " refs/heads/main\n", want: unclassified, contains: unexpected},
		{name: "mixed hash lengths in the remote list", ls: oidA + "\trefs/heads/main\n" + oid64 + "\trefs/tags/v1\n", fe: goodLocal, want: unclassified, contains: unexpected},
		{name: "mixed hash lengths in the local list", ls: good, fe: oidA + " refs/heads/main\n" + oid64 + " refs/tags/v1\n", want: unclassified, contains: unexpected},
		{name: "lists of different hash lengths", ls: oidA + "\trefs/heads/main\n", fe: oid64 + " refs/heads/main\n", want: unclassified, contains: unexpected},
		{name: "upper-case hex", ls: strings.ToUpper(oidA) + "\trefs/heads/main\n", fe: strings.ToUpper(oidA) + " refs/heads/main\n", want: unclassified, contains: unexpected},
		{name: "HEAD line", ls: oidA + "\tHEAD\n" + good, fe: goodLocal, want: unclassified, contains: unexpected},
		{name: "peeled line on the local side", ls: good, fe: goodLocal + oidA + " refs/tags/v1^{}\n", want: unclassified, contains: unexpected},
		{name: "remote exit 128, equal-looking output", ls: good, fe: goodLocal, lsX: 128,
			lsErr: "fatal: unable to access 'u': Could not resolve host: x\n", want: network},
		{name: "remote exit 128 with 401 text", ls: good, fe: goodLocal, lsX: 128,
			lsErr: "fatal: could not read Username for 'u': terminal prompts disabled\n", want: unauthorized},
		{name: "remote exit 128, unknown text, empty output", ls: "", fe: "", lsX: 128, lsErr: "fatal: something else\n", want: unclassified},
		{name: "remote exit 1, no stderr, equal-looking output", ls: good, fe: goodLocal, lsX: 1, want: unclassified},
		{name: "local exit 128, equal-looking output", ls: good, fe: goodLocal, feX: 128, feErr: "fatal: bad object\n", want: unclassified},
		{name: "local exit 1 with nothing", ls: "", fe: "", feX: 1, want: unclassified},
		{name: "remote has an extra reference", ls: good + oidB + "\trefs/heads/new\n", fe: goodLocal, want: differ, contains: "refs/heads/new"},
		{name: "object differs", ls: oidB + "\trefs/heads/main\n", fe: oidA + " refs/heads/main\n", want: differ, contains: "refs/heads/main"},
		{name: "copy has an extra reference", ls: good, fe: goodLocal + oidA + " refs/tags/extra\n", want: differ, contains: "refs/tags/extra"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandinEnv(t, tc.ls, tc.fe, tc.lsX, tc.feX)
			s.script(t, "stderr-ls-remote", tc.lsErr)
			s.script(t, "stderr-for-each-ref", tc.feErr)
			wantCopy := map[wantKind]ports.CopyStatus{match: ports.CopyVerified, unclassified: ports.CopyUnclassified,
				differ: ports.CopyMismatch, network: ports.CopyNetworkError, unauthorized: ports.CopyUnauthorized}[tc.want]
			wantRef := map[wantKind]ports.RefStatus{match: ports.RefsMatch, unclassified: ports.RefsUnclassified,
				differ: ports.RefsDiffer, network: ports.RefsNetworkError, unauthorized: ports.RefsUnauthorized}[tc.want]

			res := s.copy()
			if res.Status != wantCopy {
				t.Fatalf("Copy: status %d, want %d (%+v)", res.Status, wantCopy, res)
			}
			if tc.contains != "" && !strings.Contains(res.Text.String(), tc.contains) {
				t.Errorf("Copy text %q lacks %q", res.Text.String(), tc.contains)
			}
			if tc.want == match {
				if res.CopyPath != filepath.Join(s.dest, "r") {
					t.Errorf("CopyPath %q", res.CopyPath)
				}
			} else {
				if res.CopyPath != "" {
					t.Errorf("a failed copy has a path: %+v", res)
				}
				wantNoEntry(t, filepath.Join(s.dest, "r"))
				if res.TempFolder != filepath.Join(s.dest, "r"+tempSuffix) {
					t.Errorf("TempFolder %q", res.TempFolder)
				}
			}

			s2 := newStandinEnv(t, tc.ls, tc.fe, tc.lsX, tc.feX)
			s2.script(t, "stderr-ls-remote", tc.lsErr)
			s2.script(t, "stderr-for-each-ref", tc.feErr)
			ref := s2.check(t)
			if ref.Status != wantRef {
				t.Fatalf("CheckReferences: status %d, want %d (%+v)", ref.Status, wantRef, ref)
			}
			if tc.contains != "" && !strings.Contains(ref.Text.String(), tc.contains) {
				t.Errorf("CheckReferences text %q lacks %q", ref.Text.String(), tc.contains)
			}
		})
	}
}

// QA-P5-2 (cap): a list over the cap is a failure, never a truncation, on the
// remote and on the local side, through Copy and CheckReferences.
func TestReferenceListOverTheCapFails(t *testing.T) {
	list := ""
	local := ""
	for i := 0; i < 20; i++ {
		list += fmt.Sprintf("%s\trefs/tags/t%02d\n", oidA, i)
		local += fmt.Sprintf("%s refs/tags/t%02d\n", oidA, i)
	}
	for _, side := range []string{"remote", "local"} {
		t.Run(side, func(t *testing.T) {
			ls, fe := list, local
			if side == "remote" {
				fe = "" // the local list is under the cap, the remote is not
			} else {
				ls = ""
			}
			for _, via := range []string{"Copy", "CheckReferences"} {
				s := newStandinEnv(t, ls, fe, 0, 0)
				s.c.SetRefCap(100)
				if via == "Copy" {
					res := s.copy()
					if res.Status != ports.CopyUnclassified || !strings.Contains(res.Text.String(), "reference list too large") || res.CopyPath != "" {
						t.Errorf("Copy: %+v", res)
					}
				} else {
					if err := os.MkdirAll(filepath.Join(s.dest, "r"), 0o777); err != nil {
						t.Fatal(err)
					}
					res := s.c.CheckReferences(context.Background(), ports.NewSecret(fakeToken), s.snap(), filepath.Join(s.dest, "r"))
					if res.Status != ports.RefsUnclassified || !strings.Contains(res.Text.String(), "reference list too large") {
						t.Errorf("CheckReferences: %+v", res)
					}
				}
			}
		})
	}
}

// AC-25 (scripted), AC-26 (unrecognized): failures of the clone itself, as
// scripted text. A full disk and a path length failure are local errors (the
// real texts are fixtures, plan §9.6); anything else fails closed. The
// temporary folder is reported in every case.
func TestScriptedCloneFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stderr string
		want   ports.CopyStatus
	}{
		{"full disk (scripted, not real stderr)", "error: unable to write file x/objects/pack/p: No space left on device\nfatal: fetch-pack: invalid index-pack output\n", ports.CopyLocalError},
		{"path too long during the clone (scripted)", "fatal: cannot create 'x': Filename too long\n", ports.CopyLocalError},
		{"unrecognized failure", "fatal: something unheard of\n", ports.CopyUnclassified},
		{"no stderr at all", "", ports.CopyUnclassified},
		{"server text that looks local", "remote: No space left on device\nremote: Filename too long\n", ports.CopyUnclassified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandinEnv(t, "", "", 0, 0)
			s.script(t, "exit-clone", "128")
			s.script(t, "stderr-clone", tc.stderr)
			res := s.copy()
			if res.Status != tc.want || res.TempFolder != filepath.Join(s.dest, "r"+tempSuffix) || res.CopyPath != "" {
				t.Fatalf("result %+v", res)
			}
			wantNoEntry(t, filepath.Join(s.dest, "r"))
		})
	}
}

// fakeToken is a fake credential sentinel, long enough that redacting it never
// touches ordinary words.
const fakeToken = "FAKE-SENTINEL-0123456789abcdef"

// §5.4, QA-P5-6 item 1: RepOps' own timeout is never "interrupted" and always
// fails closed: an ls-remote timeout is a network error, a for-each-ref
// timeout is unclassified; through Copy and through CheckReferences.
func TestOwnTimeoutsFailClosedWithTheirClass(t *testing.T) {
	good := oidA + "\trefs/heads/main\n"
	goodLocal := oidA + " refs/heads/main\n"
	for _, tc := range []struct {
		name string
		slow string // the command that sleeps
		copy ports.CopyStatus
		ref  ports.RefStatus
	}{
		{"ls-remote", "ls-remote", ports.CopyNetworkError, ports.RefsNetworkError},
		{"for-each-ref", "for-each-ref", ports.CopyUnclassified, ports.RefsUnclassified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, via := range []string{"Copy", "CheckReferences"} {
				s := newStandinEnv(t, good, goodLocal, 0, 0)
				s.script(t, "sleep-"+tc.slow, "20")
				s.c.SetListTimeouts(1500*time.Millisecond, 1500*time.Millisecond)
				if via == "Copy" {
					res := s.copy()
					if res.Status != tc.copy || res.CopyPath != "" || !strings.Contains(res.Text.String(), "timed out") {
						t.Errorf("Copy: %+v", res)
					}
				} else if ref := s.check(t); ref.Status != tc.ref || !strings.Contains(ref.Text.String(), "timed out") {
					t.Errorf("CheckReferences: %+v", ref)
				}
			}
		})
	}
}
