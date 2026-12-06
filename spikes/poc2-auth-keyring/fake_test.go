package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// pollStep is one scripted answer of the token endpoint during device polling.
type pollStep struct {
	errCode  string // "" means success
	interval int    // for slow_down
	token    string // access token on success
	refresh  string // refresh token on success ("" = none)
	expires  bool   // include expires_in / refresh_token_expires_in
}

type tokenInfo struct {
	login  string
	scopes string // X-OAuth-Scopes value
}

type request struct {
	method, host, path string
	form               map[string][]string
	auth               bool
}

// fakeGitHub fakes github.com (auth) and api.github.com (API) on two
// separate httptest servers.
type fakeGitHub struct {
	t        *testing.T
	auth     *httptest.Server
	api      *httptest.Server
	mu       sync.Mutex
	requests []request

	deviceExpiresIn int
	deviceInterval  int
	userCode        string
	deviceCode      string
	polls           []pollStep

	tokens map[string]tokenInfo // valid access tokens

	// refresh behavior
	refreshStatus int    // HTTP status for refresh responses
	refreshError  string // error code; "" = success
	refreshNewAT  string
	refreshNewRT  string
}

func randTok(prefix string) string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func newFake(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{
		t:               t,
		deviceExpiresIn: 900,
		deviceInterval:  5,
		userCode:        "ABCD-1234",
		deviceCode:      randTok("devcode_"),
		tokens:          map[string]tokenInfo{},
		refreshStatus:   200,
	}
	f.auth = httptest.NewServer(http.HandlerFunc(f.serveAuth))
	f.api = httptest.NewServer(http.HandlerFunc(f.serveAPI))
	t.Cleanup(func() { f.auth.Close(); f.api.Close() })
	return f
}

func (f *fakeGitHub) record(r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, request{
		method: r.Method, host: r.Host, path: r.URL.Path,
		form: r.PostForm, auth: r.Header.Get("Authorization") != "",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeGitHub) serveAuth(w http.ResponseWriter, r *http.Request) {
	f.record(r)
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	if _, ok := r.PostForm["client_secret"]; ok {
		f.t.Errorf("client_secret was sent to %s", r.URL.Path)
	}
	if r.PostForm.Get("client_id") != clientID {
		f.t.Errorf("unexpected client_id %q", r.PostForm.Get("client_id"))
	}
	switch r.URL.Path {
	case pathDeviceCode:
		writeJSON(w, 200, map[string]any{
			"device_code": f.deviceCode, "user_code": f.userCode,
			"verification_uri": "https://github.com/login/device",
			"expires_in":       f.deviceExpiresIn, "interval": f.deviceInterval,
		})
	case pathAccessToken:
		switch r.PostForm.Get("grant_type") {
		case grantDeviceCode:
			if r.PostForm.Get("device_code") != f.deviceCode {
				writeJSON(w, 200, map[string]any{"error": "incorrect_device_code"})
				return
			}
			f.mu.Lock()
			if len(f.polls) == 0 {
				f.mu.Unlock()
				writeJSON(w, 200, map[string]any{"error": "authorization_pending"})
				return
			}
			s := f.polls[0]
			if len(f.polls) > 1 || s.errCode == "" {
				f.polls = f.polls[1:]
			}
			f.mu.Unlock()
			switch {
			case s.errCode == "slow_down" && s.interval > 0:
				writeJSON(w, 200, map[string]any{"error": "slow_down", "interval": s.interval})
			case s.errCode != "":
				writeJSON(w, 200, map[string]any{"error": s.errCode, "error_description": "desc for " + s.errCode})
			default:
				resp := map[string]any{"access_token": s.token, "token_type": "bearer", "scope": "repo"}
				if s.refresh != "" {
					resp["refresh_token"] = s.refresh
				}
				if s.expires {
					resp["expires_in"] = 28800
					resp["refresh_token_expires_in"] = 15897600
				}
				writeJSON(w, 200, resp)
			}
		case grantRefreshToken:
			if f.refreshError != "" {
				writeJSON(w, f.refreshStatus, map[string]any{
					"error": f.refreshError, "error_description": "The client_id and/or client_secret passed are incorrect.",
					"error_uri": "https://docs.github.com/x",
				})
				return
			}
			writeJSON(w, f.refreshStatus, map[string]any{
				"access_token": f.refreshNewAT, "refresh_token": f.refreshNewRT,
				"expires_in": 28800, "refresh_token_expires_in": 15897600,
				"token_type": "bearer", "scope": "",
			})
		default:
			writeJSON(w, 200, map[string]any{"error": "unsupported_grant_type"})
		}
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeGitHub) serveAPI(w http.ResponseWriter, r *http.Request) {
	f.record(r)
	if r.Method != http.MethodGet {
		f.t.Errorf("non-GET API call reached the server: %s %s", r.Method, r.URL.Path)
		http.Error(w, "method", 405)
		return
	}
	if r.URL.Path != pathUser {
		http.NotFound(w, r)
		return
	}
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	f.mu.Lock()
	info, ok := f.tokens[tok]
	f.mu.Unlock()
	if !ok {
		writeJSON(w, 401, map[string]any{"message": "Bad credentials"})
		return
	}
	w.Header().Set("X-OAuth-Scopes", info.scopes)
	writeJSON(w, 200, map[string]any{"login": info.login, "id": 1})
}

func (f *fakeGitHub) countRequests(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if r.path == path {
			n++
		}
	}
	return n
}

// memStore is an in-memory Store; failSave simulates a missing keyring.
type memStore struct {
	c        *Credential
	failSave bool
	saves    int
}

func (m *memStore) Load() (Credential, error) {
	if m.c == nil {
		return Credential{}, ErrNotFound
	}
	return *m.c, nil
}
func (m *memStore) Save(c Credential) error {
	if m.failSave {
		return errNoKeyring
	}
	m.saves++
	m.c = &c
	return nil
}
func (m *memStore) Delete() error {
	if m.c == nil {
		return ErrNotFound
	}
	m.c = nil
	return nil
}

type stringErr string

func (e stringErr) Error() string { return string(e) }

const errNoKeyring = stringErr("The name org.freedesktop.secrets was not provided by any .service files (simulated)")

// fakeClock advances time instead of sleeping and records the waits.
type fakeClock struct {
	now   time.Time
	waits []time.Duration
}

func (c *fakeClock) clock() Clock {
	return Clock{
		Now: func() time.Time { return c.now },
		Sleep: func(_ context.Context, d time.Duration) error {
			c.waits = append(c.waits, d)
			c.now = c.now.Add(d)
			return nil
		},
	}
}

type harness struct {
	fake  *fakeGitHub
	store *memStore
	clk   *fakeClock
	out   bytes.Buffer
	err   bytes.Buffer
	app   *App
	// every secret value used in the test, checked against the output
	secrets []string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{fake: newFake(t), store: &memStore{}, clk: &fakeClock{now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}}
	gh, err := NewClient(h.fake.auth.URL, h.fake.api.URL, clientID)
	if err != nil {
		t.Fatal(err)
	}
	h.app = &App{GH: gh, Store: h.store, Clock: h.clk.clock(), Out: &h.out, Err: &h.err}
	h.secrets = append(h.secrets, h.fake.deviceCode)
	return h
}

// token registers a valid access token for login with scopes.
func (h *harness) token(login, scopes string) string {
	tok := randTok("gho_")
	h.fake.tokens[tok] = tokenInfo{login: login, scopes: scopes}
	h.secrets = append(h.secrets, tok)
	return tok
}

func (h *harness) refreshTok() string {
	rt := randTok("ghr_")
	h.secrets = append(h.secrets, rt)
	return rt
}

func (h *harness) storeCred(access, refresh string) {
	h.store.c = &Credential{
		Access: NewSecret(access), Refresh: NewSecret(refresh),
		TokenType: "bearer", Scope: "repo",
		HasExpiresIn: refresh != "", HasRefreshToken: refresh != "", HasRefreshExpiresIn: refresh != "",
		ExpiresIn: 28800, RefreshExpiresIn: 15897600, ObtainedAt: h.clk.now,
	}
}

func (h *harness) run(args ...string) int {
	return h.app.Run(context.Background(), args)
}

// assertNoSecrets fails if any secret value, or any token-shaped string, or
// any 8-char fragment of a secret appears in stdout or stderr. On failure it
// reports only which secret index leaked, never the value.
func (h *harness) assertNoSecrets(t *testing.T) {
	t.Helper()
	all := h.out.String() + h.err.String()
	for i, s := range h.secrets {
		if strings.Contains(all, s) {
			t.Errorf("secret #%d appears in output", i)
		}
		body := s[strings.Index(s, "_")+1:]
		for j := 0; j+8 <= len(body); j += 4 {
			if strings.Contains(all, body[j:j+8]) {
				t.Errorf("fragment of secret #%d appears in output", i)
				break
			}
		}
	}
	if tokenShape.MatchString(all) {
		t.Errorf("token-shaped string appears in output")
	}
}
