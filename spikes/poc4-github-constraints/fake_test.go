package main

// httptest fake of the GitHub OAuth endpoints and the REST calls PoC-4 uses.
// Behaviors marked "assumed" are what phase B must confirm on github.com.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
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

type tokInfo struct{ login, scopes string }

type fakeRepo struct {
	id                      int64
	name                    string
	private, archived, fork bool
}

type fakeGH struct {
	t        *testing.T
	auth     *httptest.Server
	api      *httptest.Server
	mu       sync.Mutex
	tokens   map[string]tokInfo
	repos    map[string]*fakeRepo // by current name
	byID     map[int64]*fakeRepo
	oldNames map[string]int64
	nextID   int64
	reqs     []string // "METHOD path"
	issued   []string // every token issued (for the leak assertion)

	// device flow
	deviceLogin string
	pendingScop string

	// knobs
	archivedStatus  int    // status for a non-archive PATCH on an archived repo (assumed 403)
	archivedMessage string // message for that refusal
	hangOnDelete    time.Duration
	failGetsAfter   bool // after a DELETE, every GET /repos and /repositories returns 500
	deleted         bool
	rateLimitRepos  bool
}

func newFake(t *testing.T) *fakeGH {
	f := &fakeGH{
		t: t, tokens: map[string]tokInfo{}, repos: map[string]*fakeRepo{}, byID: map[int64]*fakeRepo{},
		oldNames: map[string]int64{}, nextID: 1000, deviceLogin: expectedLogin,
		archivedStatus: 403, archivedMessage: "Repository was archived so is read-only.",
	}
	f.auth = httptest.NewServer(http.HandlerFunc(f.serveAuth))
	f.api = httptest.NewServer(http.HandlerFunc(f.serveAPI))
	t.Cleanup(func() { f.auth.Close(); f.api.Close() })
	return f
}

func (f *fakeGH) addRepo(name string, private bool) *fakeRepo {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	r := &fakeRepo{id: f.nextID, name: name, private: private}
	f.repos[name] = r
	f.byID[r.id] = r
	return r
}

func (f *fakeGH) token(login, scopes string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	tok := randTok("gho_")
	f.tokens[tok] = tokInfo{login, scopes}
	f.issued = append(f.issued, tok)
	return tok
}

func (f *fakeGH) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.reqs {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeGH) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reqs...)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-GitHub-Request-Id", "FAKE:0001")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeGH) serveAuth(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, "AUTH "+r.Method+" "+r.URL.Path)
	switch r.URL.Path {
	case pathDeviceCode:
		f.pendingScop = r.Form.Get("scope")
		writeJSON(w, 200, map[string]any{"device_code": randTok("dc_"), "user_code": "ABCD-1234",
			"verification_uri": "https://github.com/login/device", "expires_in": 900, "interval": 5})
	case pathAccessToken:
		tok := randTok("ghu_")
		f.tokens[tok] = tokInfo{f.deviceLogin, strings.ReplaceAll(f.pendingScop, " ", ", ")}
		f.issued = append(f.issued, tok)
		writeJSON(w, 200, map[string]any{"access_token": tok, "token_type": "bearer", "scope": f.pendingScop})
	default:
		writeJSON(w, 404, map[string]any{"error": "not_found"})
	}
}

func (f *fakeGH) repoJSON(r *fakeRepo) map[string]any {
	vis := "public"
	if r.private {
		vis = "private"
	}
	return map[string]any{"id": r.id, "name": r.name, "full_name": expectedLogin + "/" + r.name,
		"private": r.private, "visibility": vis, "archived": r.archived, "fork": r.fork,
		"owner": map[string]any{"login": expectedLogin}}
}

var repoPathRE = regexp.MustCompile(`^/repos/([^/]+)/([^/]+)$`)

func (f *fakeGH) serveAPI(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.reqs = append(f.reqs, r.Method+" "+r.URL.Path)
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	ti, okTok := f.tokens[tok]
	hang := time.Duration(0)
	defer func() {
		f.mu.Unlock()
		if hang > 0 {
			time.Sleep(hang)
		}
	}()
	if !okTok {
		writeJSON(w, 401, map[string]any{"message": "Bad credentials"})
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == pathUser {
		w.Header().Set("X-OAuth-Scopes", ti.scopes)
		writeJSON(w, 200, map[string]any{"login": ti.login})
		return
	}
	if f.rateLimitRepos {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "1900000000")
		writeJSON(w, 403, map[string]any{"message": "API rate limit exceeded for user."})
		return
	}
	if f.failGetsAfter && f.deleted && r.Method == http.MethodGet {
		writeJSON(w, 502, map[string]any{"message": "Server Error"})
		return
	}
	if id, ok := strings.CutPrefix(r.URL.Path, "/repositories/"); ok && r.Method == http.MethodGet {
		n, _ := strconv.ParseInt(id, 10, 64)
		if rp := f.byID[n]; rp != nil {
			writeJSON(w, 200, f.repoJSON(rp))
			return
		}
		writeJSON(w, 404, map[string]any{"message": "Not Found"})
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/user/repos" {
		var in struct {
			Name    string `json:"name"`
			Private bool   `json:"private"`
		}
		_ = json.Unmarshal(body, &in)
		f.nextID++
		rp := &fakeRepo{id: f.nextID, name: in.Name, private: in.Private}
		f.repos[in.Name], f.byID[rp.id] = rp, rp
		writeJSON(w, 201, f.repoJSON(rp))
		return
	}
	m := repoPathRE.FindStringSubmatch(r.URL.Path)
	if m == nil || m[1] != expectedLogin {
		writeJSON(w, 404, map[string]any{"message": "Not Found"})
		return
	}
	name := m[2]
	rp := f.repos[name]
	if rp == nil {
		if id, ok := f.oldNames[name]; ok && f.byID[id] != nil {
			// Assumed (ADR-0005): 301 for GET, 307 for other methods.
			loc := f.api.URL + "/repositories/" + strconv.FormatInt(id, 10)
			st := 307
			if r.Method == http.MethodGet {
				st = 301
			}
			w.Header().Set("Location", loc)
			writeJSON(w, st, map[string]any{"message": "Moved Permanently", "url": loc})
			return
		}
		writeJSON(w, 404, map[string]any{"message": "Not Found"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, f.repoJSON(rp))
	case http.MethodPatch:
		var in map[string]any
		_ = json.Unmarshal(body, &in)
		if _, isArchive := in["archived"]; rp.archived && !isArchive {
			writeJSON(w, f.archivedStatus, map[string]any{"message": f.archivedMessage,
				"documentation_url": "https://docs.github.com/rest/repos/repos#update-a-repository"})
			return
		}
		if v, ok := in["visibility"].(string); ok {
			rp.private = v == "private"
		}
		if v, ok := in["archived"].(bool); ok {
			rp.archived = v
		}
		if v, ok := in["name"].(string); ok {
			delete(f.repos, rp.name)
			f.oldNames[rp.name] = rp.id
			rp.name = v
			f.repos[v] = rp
		}
		writeJSON(w, 200, f.repoJSON(rp))
	case http.MethodDelete:
		delete(f.repos, rp.name)
		delete(f.byID, rp.id)
		f.deleted = true
		hang = f.hangOnDelete
		w.WriteHeader(204)
	default:
		writeJSON(w, 405, map[string]any{"message": "Method Not Allowed"})
	}
}

// ---------- store, clock, harness ----------

type memStore struct {
	mu    sync.Mutex
	cred  *Credential
	loads int
}

func (m *memStore) Load() (Credential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loads++
	if m.cred == nil {
		return Credential{}, ErrNotFound
	}
	return *m.cred, nil
}
func (m *memStore) Save(c Credential) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cred = &c
	return nil
}
func (m *memStore) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cred == nil {
		return ErrNotFound
	}
	m.cred = nil
	return nil
}

func fakeClock() Clock {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	return Clock{
		Now: func() time.Time { mu.Lock(); defer mu.Unlock(); return now },
		Sleep: func(_ context.Context, d time.Duration) error {
			mu.Lock()
			defer mu.Unlock()
			now = now.Add(d)
			return nil
		},
	}
}

type harness struct {
	t        *testing.T
	f        *fakeGH
	app      *App
	store    *memStore
	out, err bytes.Buffer
	all      bytes.Buffer // every run's output, for the leak assertion
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	f := newFake(t)
	gh, err := NewClient(f.auth.URL, f.api.URL, clientID)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, f: f, store: &memStore{}}
	h.app = &App{GH: gh, Store: h.store, Clock: fakeClock(), Out: &h.out, Err: &h.err}
	t.Cleanup(func() { h.assertNoSecrets() })
	return h
}

// login stores a token for login with scopes, as "login" would.
func (h *harness) login(login, scopes string) string {
	tok := h.f.token(login, scopes)
	h.store.cred = &Credential{Access: NewSecret(tok), Refresh: NewSecret(randTok("ghr_"))}
	h.f.issued = append(h.f.issued, h.store.cred.Refresh.Reveal())
	return tok
}

func (h *harness) run(args ...string) int {
	h.out.Reset()
	h.err.Reset()
	code := h.app.Run(context.Background(), args)
	h.all.WriteString(h.out.String() + h.err.String())
	return code
}

func (h *harness) output() string { return h.out.String() + h.err.String() }

func (h *harness) mustContain(subs ...string) {
	h.t.Helper()
	o := h.output()
	for _, s := range subs {
		if !strings.Contains(o, s) {
			h.t.Fatalf("output lacks %q:\n%s", s, o)
		}
	}
}

// assertNoSecrets: no issued token and no token-shaped string in any output
// produced by any run of the test (checked after every test).
func (h *harness) assertNoSecrets() {
	h.t.Helper()
	o := h.all.String()
	for _, tok := range h.f.issued {
		if strings.Contains(o, tok) {
			h.t.Errorf("a token appears in the output")
		}
	}
	if tokenShape.MatchString(o) {
		h.t.Errorf("a token-shaped string appears in the output")
	}
}

func (h *harness) dump() string {
	return fmt.Sprintf("requests: %v\noutput:\n%s", h.f.requests(), h.output())
}
