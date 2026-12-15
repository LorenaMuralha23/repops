package copier_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
)

// AC-23 (NFR-01, BR-15, ADR-0006 item 3), on ls-remote and a plain clone: the
// server requires Authorization: Basic base64("x-access-token:" + sentinel).
// The clone succeeds (the token was used), and no form of the sentinel is in a
// file under the destination, in the isolation folders before their removal, in
// a git argument, in an output, in the server's log; the environment of each
// network process holds it only in the one scoped GIT_CONFIG_VALUE_n; local git
// processes carry none; remote.origin.url has no user information.
func TestSentinelNeverLeaks(t *testing.T) {
	e := newEnv(t, nil, 0, nil)
	token := e.srv.Token()

	var obs []copier.Observed
	var isoHits []string
	e.c.Observe(func(o copier.Observed) {
		obs = append(obs, o)
		// The isolation folder still exists here: scan it before it is removed.
		hits, scanned := scanDir(t, o.IsoDir, token)
		if scanned == 0 {
			t.Error("the isolation folder holds no file to scan")
		}
		isoHits = append(isoHits, hits...)
	})

	dest := t.TempDir()
	clone := e.run(context.Background(), "clone", "--bare", "--quiet", "--", e.repoURL("alpha"), dest)
	if clone.ExitCode != 0 || clone.LaunchErr != nil {
		t.Fatalf("clone: exit %d, launch %v, stderr %q", clone.ExitCode, clone.LaunchErr, clone.Stderr)
	}
	ls := e.run(context.Background(), "ls-remote", "--heads", "--tags", "--", e.repoURL("alpha"))
	if ls.ExitCode != 0 {
		t.Fatalf("ls-remote: %d %q", ls.ExitCode, ls.Stderr)
	}
	// A local command on the copy: no network, no token (the local half of the run).
	local := e.c.RunGit(context.Background(), copier.GitRun{
		Args: []string{"--git-dir=" + dest, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags"}, StdoutCap: 1 << 20})
	if local.ExitCode != 0 {
		t.Fatalf("for-each-ref: %d %q", local.ExitCode, local.Stderr)
	}

	// The token was used: every request carried a valid credential.
	reqs := e.srv.Requests()
	if len(reqs) == 0 {
		t.Fatal("no request reached the server")
	}
	for _, r := range reqs {
		if !r.AuthValid {
			t.Errorf("a request without a valid credential: %+v", r)
		}
		if _, found := containsForm([]byte(r.Method+" "+r.Path+"?"+r.Query), token); found {
			t.Errorf("the request log holds a form of the sentinel: %+v", r)
		}
	}
	// The clone is the copy that the reference lists compare equal.
	if got, want := refMap(t, string(local.Stdout), " "), refMap(t, string(ls.Stdout), "\t"); len(got) != len(want) || len(got) != 4 {
		t.Errorf("copy refs %v, remote refs %v", got, want)
	}

	// No file of the destination, including config, packed-refs, FETCH_HEAD, logs.
	hits, scanned := scanDir(t, dest, token)
	if scanned == 0 {
		t.Fatal("no file scanned in the destination")
	}
	if len(hits) != 0 {
		t.Errorf("destination files with a form of the sentinel: %v", hits)
	}
	cfg, err := os.ReadFile(filepath.Join(dest, "config"))
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(string(cfg))
	if strings.Contains(lower, "extraheader") || strings.Contains(lower, "authorization") {
		t.Errorf("the copy's config holds a header: %q", cfg)
	}
	for _, l := range strings.Split(string(cfg), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok && strings.TrimSpace(k) == "url" {
			if strings.Contains(strings.TrimSpace(v), "@") || strings.Contains(strings.TrimSpace(v), "x-access-token") {
				t.Errorf("remote.origin.url has user information: %q", v)
			}
			if got := strings.TrimSpace(v); got != e.repoURL("alpha") {
				t.Errorf("remote.origin.url = %q", got)
			}
		}
	}
	if len(isoHits) != 0 {
		t.Errorf("isolation folders with a form of the sentinel: %v", isoHits)
	}

	// Outputs.
	for name, b := range map[string][]byte{"clone stdout": clone.Stdout, "clone stderr": clone.Stderr,
		"ls-remote stdout": ls.Stdout, "ls-remote stderr": ls.Stderr, "local stdout": local.Stdout, "local stderr": local.Stderr} {
		if f, found := containsForm(b, token); found {
			t.Errorf("%s holds the form %q...", name, f[:8])
		}
	}

	// Arguments and environments.
	if len(obs) != 3 {
		t.Fatalf("observed %d runs, want 3", len(obs))
	}
	scopedKey := "http." + e.srv.URL() + "/.extraHeader"
	for i, o := range obs {
		for _, a := range o.Args {
			if f, found := containsForm([]byte(a), token); found {
				t.Errorf("run %d: an argument holds the form %q...: %q", i, f[:8], a)
			}
		}
		keyOf := map[string]string{} // GIT_CONFIG_VALUE_n -> the key it belongs to
		for _, kv := range o.Env {
			k, v, _ := strings.Cut(kv, "=")
			if n, ok := strings.CutPrefix(k, "GIT_CONFIG_VALUE_"); ok {
				for _, kv2 := range o.Env {
					if k2, v2, _ := strings.Cut(kv2, "="); k2 == "GIT_CONFIG_KEY_"+n {
						keyOf[k] = v2
					}
				}
			}
			if _, found := containsForm([]byte(v), token); found {
				if !o.Network || keyOf[k] != scopedKey {
					t.Errorf("run %d (network=%v): the sentinel is in %s (key %q)", i, o.Network, k, keyOf[k])
				}
			}
			if _, found := containsForm([]byte(k), token); found {
				t.Errorf("run %d: the sentinel is in a variable name", i)
			}
		}
		if o.Network {
			held := 0
			for k := range keyOf {
				if _, found := containsForm([]byte(envValue(o.Env, k)), token); found {
					held++
				}
			}
			if held != 1 {
				t.Errorf("run %d: the sentinel is in %d values, want exactly the scoped header", i, held)
			}
		}
	}
	if obs[2].Network {
		t.Error("for-each-ref must be a local command")
	}
}

func envValue(env []string, key string) string {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == key {
			return v
		}
	}
	return ""
}
