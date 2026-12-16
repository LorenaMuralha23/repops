package copier_test

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
)

// D-036 safeguard 2, offline (UC-05 plan §11.3): the helper's logic with a stand-in
// git that answers like each class, never touching the network. It proves what the
// helper runs, with which token and what it reports; the real github.com answer
// stays unobserved until the owner approves the run.

func TestSafeguard2TokenShape(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		tok, err := copier.Safeguard2Token()
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`^gho_[A-Za-z0-9]{36}$`).MatchString(tok) || seen[tok] {
			t.Fatalf("token %q: wrong shape or repeated", tok)
		}
		seen[tok] = true
	}
}

func TestSafeguard2CommandLineIsOneReadOnlyLsRemote(t *testing.T) {
	c := copier.New(copier.Production())
	if got, want := copier.Safeguard2CommandLine(c, "acct", "fixture"),
		"git ls-remote --heads --tags -- https://github.com/acct/fixture.git"; got != want {
		t.Fatalf("command line %q, want %q", got, want)
	}
}

func TestSafeguard2ReportsOnlyTheClassAndTheGitVersion(t *testing.T) {
	for _, c := range []struct {
		name, stderr string
		exit         int
		want         string
	}{
		{"401", "fatal: could not read Username for 'https://github.com': terminal prompts disabled\n", 128, "credential rejected (401)"},
		{"403", "fatal: unable to access 'https://github.com/a/b.git/': The requested URL returned error: 403\n", 128, "remote forbidden (403)"},
		{"404", "remote: Repository not found.\nfatal: repository 'https://github.com/a/b.git/' not found\n", 128, "repository not found (404)"},
		{"network", "fatal: unable to access 'https://github.com/a/b.git/': Could not resolve host: github.com\n", 128, "network"},
		{"other", "something unexpected\n", 128, "unclassified"},
		{"public repository, no failure", "", 0, "no failure"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			git := copier.MakeStandin(t, dir, "standin-git", map[string]string{
				"stdout-version":   "git version 2.54.0.windows.1\n",
				"stdout-ls-remote": "", "stderr-ls-remote": c.stderr, "exit-ls-remote": strconv.Itoa(c.exit)})
			cp := checkerWith(t, git)
			token, _ := copier.Safeguard2Token()
			var argvs [][]string
			// Args[0] is the program.
			cp.Observe(func(o copier.Observed) { argvs = append(argvs, o.Args[1:]) })
			res, err := copier.RunSafeguard2(context.Background(), cp, "acct", "fixture", token)
			if err != nil {
				t.Fatal(err)
			}
			if res.Class != c.want || res.GitVersion != "git version 2.54.0.windows.1" {
				t.Fatalf("result %+v, want class %q", res, c.want)
			}
			// The network run is the one ls-remote, its arguments are the printed command line,
			// and no argument carries the token.
			var ls []string
			for _, a := range argvs {
				if len(a) > 0 && a[0] == "ls-remote" {
					ls = a
				}
				if strings.Contains(strings.Join(a, " "), token) {
					t.Fatalf("an argument holds the token: %v", a)
				}
			}
			if got := strings.Join(ls, " "); got != "ls-remote --heads --tags -- https://github.com/acct/fixture.git" {
				t.Fatalf("ls-remote ran as %q", got)
			}
			for _, a := range argvs {
				if len(a) > 0 && (a[0] == "clone" || a[0] == "fetch" || a[0] == "push") {
					t.Fatalf("a write-capable git command ran: %v", a)
				}
			}
		})
	}
}

func TestSafeguard2RefusesAnInvalidRepository(t *testing.T) {
	cp := copier.New(copier.Production())
	for _, p := range [][2]string{{"", "x"}, {"a/b", "x"}, {"a", ".."}, {"a", "x y"}, {"a", ""}} {
		if _, err := copier.RunSafeguard2(context.Background(), cp, p[0], p[1], "gho_x"); err == nil {
			t.Errorf("%q/%q was accepted", p[0], p[1])
		}
	}
}
