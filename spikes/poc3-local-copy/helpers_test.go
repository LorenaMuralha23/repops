package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"io/fs"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func randTok(prefix string) string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func gitPath(t *testing.T) string {
	t.Helper()
	g, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	return g
}

// ---------- authenticated git smart-HTTP server (QA-A02, QA-A15) ----------

type seenReq struct {
	method, path string
	authPresent  bool
	authOK       bool
	evilHeader   bool
}

type gitServer struct {
	t         *testing.T
	srv       *httptest.Server
	root      string
	token     string
	cgi       *cgi.Handler
	mu        sync.Mutex
	reqs      []seenReq
	caFile    string
	reqAuth   bool
	basicOnly bool          // like github.com for git over HTTPS: Bearer is rejected
	redirect  string        // if set, every request is redirected there
	abortAt   int           // if >0, upload-pack responses are cut after this many bytes
	block     chan struct{} // if set, upload-pack POSTs wait until closed
	started   chan struct{} // signalled when a blocked upload-pack arrives
}

func newGitServer(t *testing.T, useTLS bool) *gitServer {
	t.Helper()
	git := gitPath(t)
	out, err := exec.Command(git, "--exec-path").Output()
	if err != nil {
		t.Fatalf("git --exec-path: %v", err)
	}
	backend := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend.exe")
	if _, err := os.Stat(backend); err != nil {
		backend = strings.TrimSuffix(backend, ".exe")
	}
	g := &gitServer{t: t, root: t.TempDir(), token: randTok("gho_"), reqAuth: true}
	g.cgi = &cgi.Handler{
		Path:       backend,
		Env:        []string{"GIT_PROJECT_ROOT=" + g.root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=poc3-test", "GIT_CONFIG_NOSYSTEM=1"},
		InheritEnv: []string{"PATH", "SYSTEMROOT", "TEMP", "TMP"},
		Stderr:     io.Discard,
	}
	if useTLS {
		g.srv = httptest.NewTLSServer(g)
		g.caFile = filepath.Join(t.TempDir(), "ca.pem")
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: g.srv.Certificate().Raw})
		if err := os.WriteFile(g.caFile, pemBytes, 0o600); err != nil {
			t.Fatal(err)
		}
	} else {
		g.srv = httptest.NewServer(g)
	}
	t.Cleanup(func() {
		if g.block != nil {
			select {
			case <-g.block:
			default:
				close(g.block)
			}
		}
		g.srv.Close()
	})
	return g
}

func (g *gitServer) URL() string { return g.srv.URL }

func (g *gitServer) authorized(r *http.Request) (present, ok bool) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return false, false
	}
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+g.token))
	if g.basicOnly {
		return true, h == basic
	}
	return true, h == "Bearer "+g.token || h == basic
}

type cutWriter struct {
	http.ResponseWriter
	left int
}

func (w *cutWriter) Write(b []byte) (int, error) {
	if len(b) > w.left {
		_, _ = w.ResponseWriter.Write(b[:w.left])
		if f, ok := w.ResponseWriter.(http.Flusher); ok {
			f.Flush()
		}
		panic(http.ErrAbortHandler) // drop the connection mid-transfer
	}
	w.left -= len(b)
	return w.ResponseWriter.Write(b)
}

func (g *gitServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	present, ok := g.authorized(r)
	g.mu.Lock()
	g.reqs = append(g.reqs, seenReq{method: r.Method, path: r.URL.Path, authPresent: present, authOK: ok,
		evilHeader: r.Header.Get("X-Evil") != ""})
	redirect, reqAuth, abortAt, block := g.redirect, g.reqAuth, g.abortAt, g.block
	g.mu.Unlock()
	if redirect != "" {
		http.Redirect(w, r, redirect+r.URL.RequestURI(), http.StatusFound)
		return
	}
	if reqAuth && !ok {
		w.Header().Set("WWW-Authenticate", `Basic realm="poc3"`)
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git-upload-pack") {
		if block != nil {
			select {
			case g.started <- struct{}{}:
			default:
			}
			select {
			case <-block:
			case <-r.Context().Done():
				return
			}
		}
		if abortAt > 0 {
			w = &cutWriter{ResponseWriter: w, left: abortAt}
		}
	}
	g.cgi.ServeHTTP(w, r)
}

func (g *gitServer) requests() []seenReq {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]seenReq(nil), g.reqs...)
}

// copier returns a Copier pointed at this server: header scoped to the
// server URL and the server certificate trusted (test-only options).
func (g *gitServer) copier(t *testing.T, tok string, auth string) *Copier {
	c := NewGitHubCopier(gitPath(t), cleanBaseEnv(), NewSecret(tok), auth)
	c.scopeBase = g.URL() + "/"
	c.caFile = g.caFile
	return c
}

// cleanBaseEnv is os.Environ without proxy variables, so local test traffic
// never goes to a proxy. (Production keeps them; tested separately.)
func cleanBaseEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY":
			continue
		}
		out = append(out, kv)
	}
	return out
}

// newBareRepo creates an empty bare repository at root/rel.
func newBareRepo(t *testing.T, c *Copier, root, rel string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := c.local(context.Background(), "", "init", "--quiet", "--bare", p); err != nil {
		t.Fatal(err)
	}
	return p
}

// seededRepo creates root/rel, pushes the fixture through the server (with
// the token) and adds a GitHub-like refs/pull/1/head.
func seededRepo(t *testing.T, g *gitServer, rel string) string {
	t.Helper()
	c := g.copier(t, g.token, "bearer")
	p := newBareRepo(t, c, g.root, rel)
	if err := c.Seed(context.Background(), g.URL()+"/"+rel); err != nil {
		t.Fatalf("seed: %v", err)
	}
	out, _, err := c.runGit(context.Background(), "", false, "--git-dir="+p, "rev-parse", "refs/heads/feature-b")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.local(context.Background(), "", "--git-dir="+p, "update-ref", "refs/pull/1/head", strings.TrimSpace(string(out))); err != nil {
		t.Fatal(err)
	}
	return p
}

// filesContaining walks root and returns files (relative) that contain any needle.
// It never returns the needle itself.
func filesContaining(t *testing.T, root string, needles []string) []string {
	t.Helper()
	var hits []string
	n := 0
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Errorf("read %s: %v", p, err)
			return nil
		}
		n++
		for _, s := range needles {
			if s != "" && bytes.Contains(b, []byte(s)) {
				rel, _ := filepath.Rel(root, p)
				hits = append(hits, rel)
				break
			}
		}
		return nil
	})
	if n == 0 {
		t.Errorf("no files scanned under %s", root)
	}
	return hits
}

func secretForms(tok string) []string {
	return tokenForms(NewSecret(tok))
}

// ---------- fake GitHub API (for the account guard) and in-memory store ----------

type fakeAPI struct {
	srv    *httptest.Server
	mu     sync.Mutex
	tokens map[string]string // token → login
	calls  int
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{tokens: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.calls++
		login, ok := f.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if !ok || r.URL.Path != "/user" {
			w.WriteHeader(401)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "Bad credentials"})
			return
		}
		w.Header().Set("X-OAuth-Scopes", "repo")
		_ = json.NewEncoder(w).Encode(map[string]string{"login": login})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

type memStore struct{ c *Credential }

func (m *memStore) Load() (Credential, error) {
	if m.c == nil {
		return Credential{}, ErrNotFound
	}
	return *m.c, nil
}
func (m *memStore) Save(c Credential) error { m.c = &c; return nil }
func (m *memStore) Delete() error {
	if m.c == nil {
		return ErrNotFound
	}
	m.c = nil
	return nil
}

type cliHarness struct {
	g        *gitServer
	api      *fakeAPI
	store    *memStore
	app      *App
	out, err bytes.Buffer
	gitRuns  int
	secrets  []string
}

func newCLI(t *testing.T, login string) *cliHarness {
	t.Helper()
	h := &cliHarness{g: newGitServer(t, true), api: newFakeAPI(t), store: &memStore{}}
	gh, err := NewClient("https://auth.invalid", h.api.srv.URL, clientID)
	if err != nil {
		t.Fatal(err)
	}
	h.api.tokens[h.g.token] = login
	h.store.c = &Credential{Access: NewSecret(h.g.token), ObtainedAt: time.Now()}
	h.secrets = secretForms(h.g.token)
	h.app = &App{GH: gh, Store: h.store, Clock: realClock(), Out: &h.out, Err: &h.err,
		Git: gitPath(t), BaseEnv: cleanBaseEnv(), remoteBase: h.g.URL() + "/"}
	h.app.tune = func(c *Copier) {
		c.scopeBase = h.g.URL() + "/"
		c.caFile = h.g.caFile
		c.onRun = func([]string, []string) { h.gitRuns++ }
	}
	return h
}

func (h *cliHarness) run(args ...string) int { return h.app.Run(context.Background(), args) }

func (h *cliHarness) assertNoSecrets(t *testing.T) {
	t.Helper()
	all := h.out.String() + h.err.String()
	for i, s := range h.secrets {
		if strings.Contains(all, s) {
			t.Errorf("secret form #%d appears in output", i)
		}
	}
	if tokenShape.MatchString(all) {
		t.Error("token-shaped string in output")
	}
}
