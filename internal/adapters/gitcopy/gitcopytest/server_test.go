package gitcopytest

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func requireGit(t testing.TB) string {
	t.Helper()
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git is missing from PATH: %v", err)
	}
	return g
}

func cleanEnv(t testing.TB) []string {
	t.Helper()
	home := t.TempDir()
	global := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(global, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(k), "GIT_") {
			continue
		}
		env = append(env, kv)
	}
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		env = append(env, k+"=")
	}
	return append(env, "NO_PROXY=127.0.0.1,localhost", "no_proxy=127.0.0.1,localhost", "HOME="+home, "USERPROFILE="+home,
		"GIT_CONFIG_GLOBAL="+global, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
}

func git(t testing.TB, dir string, extra []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(requireGit(t), args...)
	cmd.Dir = dir
	cmd.Env = append(cleanEnv(t), extra...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func mustGit(t testing.TB, dir string, args ...string) {
	t.Helper()
	if out, err := git(t, dir, nil, args...); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// randomBytes returns incompressible content, so the pack is not tiny.
func randomBytes(t testing.TB, n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

// seed creates <root>/alpha.git with one commit on main.
func seed(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	work := t.TempDir()
	mustGit(t, work, "init", "--quiet", "-b", "main")
	if err := os.WriteFile(filepath.Join(work, "a.txt"), randomBytes(t, 20000), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, work, "add", "a.txt")
	mustGit(t, work, "commit", "--quiet", "-m", "one")
	mustGit(t, root, "clone", "--quiet", "--bare", work, "alpha.git")
	return root
}

func start(t *testing.T, root string, opts ServerOptions) *Server {
	t.Helper()
	s, err := NewServer(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func (s *Server) client(t testing.TB) *http.Client {
	t.Helper()
	pem, err := os.ReadFile(s.CAFile())
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		t.Fatal("bad CA file")
	}
	return &http.Client{
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       30 * time.Second,
	}
}

func (s *Server) get(t testing.TB, path string, auth bool) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, s.URL()+path, nil)
	if auth {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+s.Token())))
	}
	resp, err := s.client(t).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

const refsPath = "/alpha.git/info/refs?service=git-upload-pack"

func TestNewRefusesProductionTrustSettings(t *testing.T) {
	for _, o := range []Options{{}, {ScopeBase: "https://127.0.0.1:1/"}, {CAFile: "ca.pem"}} {
		if c, err := New(o); err == nil || c != nil {
			t.Errorf("New(%+v) = %v, %v; want an error", o, c, err)
		}
	}
	c, err := New(Options{ScopeBase: "https://127.0.0.1:1/", CAFile: "ca.pem", LowSpeedTime: time.Second})
	if err != nil || c == nil {
		t.Fatalf("New with both = %v, %v", c, err)
	}
}

func TestServerCredentialAndFixedModes(t *testing.T) {
	root := seed(t)
	s := start(t, root, ServerOptions{Token: "FAKE-SENTINEL-test0001", Modes: map[string]Mode{
		"s401": {Status: 401}, "s403": {Status: 403}, "s404": {Status: 404}, "s500": {Status: 500},
		"s301": {Status: 301, Redirect: "/alpha.git/"},
	}})
	if s.Token() != "FAKE-SENTINEL-test0001" || !strings.HasPrefix(s.URL(), "https://127.0.0.1:") {
		t.Fatalf("token %q url %q", s.Token(), s.URL())
	}
	if r := s.get(t, refsPath, false); r.StatusCode != 401 || r.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("no credential: %d", r.StatusCode)
	}
	if r := s.get(t, refsPath, true); r.StatusCode != 200 {
		t.Errorf("credential: %d", r.StatusCode)
	}
	if r := s.get(t, "/missing.git/info/refs?service=git-upload-pack", true); r.StatusCode != 404 {
		t.Errorf("unknown repository: %d", r.StatusCode)
	}
	if r := s.get(t, "/s401.git/info/refs", true); r.StatusCode != 401 {
		t.Errorf("s401: %d", r.StatusCode)
	}
	r := s.get(t, "/s403.git/info/refs", true)
	body, _ := io.ReadAll(r.Body)
	if r.StatusCode != 403 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/plain") || !strings.Contains(string(body), "Permission denied") {
		t.Errorf("s403: %d %q %q", r.StatusCode, r.Header.Get("Content-Type"), body)
	}
	if r := s.get(t, "/s404.git/info/refs", true); r.StatusCode != 404 {
		t.Errorf("s404: %d", r.StatusCode)
	}
	if r := s.get(t, "/s500.git/info/refs", true); r.StatusCode != 500 {
		t.Errorf("s500: %d", r.StatusCode)
	}
	if r := s.get(t, "/s301.git/info/refs?service=git-upload-pack", true); r.StatusCode != 301 ||
		!strings.HasSuffix(r.Header.Get("Location"), "/alpha.git/info/refs?service=git-upload-pack") {
		t.Errorf("s301: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	// The log keeps header names, never values.
	for _, rq := range s.Requests() {
		for _, h := range rq.Headers {
			if strings.Contains(h, "x-access-token") || strings.Contains(h, "FAKE-SENTINEL") {
				t.Errorf("a header value in the log: %+v", rq)
			}
		}
	}
	reqs := s.Requests()
	if len(reqs) != 8 || reqs[0].AuthPresent || !reqs[1].AuthValid {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestCloseModeDropsTheConnection(t *testing.T) {
	s := start(t, seed(t), ServerOptions{Modes: map[string]Mode{"alpha": {Close: true}}})
	req, _ := http.NewRequest(http.MethodGet, s.URL()+refsPath, nil)
	if resp, err := s.client(t).Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("expected a connection error")
	}
}

// The middleware removes the credential before the backend runs (QA-P5-14):
// the environment of a server-side process holds no form of it.
func TestBackendNeverSeesTheCredential(t *testing.T) {
	s := start(t, seed(t), ServerOptions{Token: "FAKE-SENTINEL-test0002"})
	dir := t.TempDir()
	name := "standin-backend"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	self, _ := os.Executable()
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	s.backend = filepath.Join(dir, name)
	if err := os.WriteFile(s.backend, data, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := s.get(t, refsPath, true); r.StatusCode != 200 {
		t.Fatalf("status %d", r.StatusCode)
	}
	env, err := os.ReadFile(filepath.Join(dir, "env.txt"))
	if err != nil {
		t.Fatalf("the backend did not run: %v", err)
	}
	up := strings.ToUpper(string(env))
	for _, bad := range []string{"HTTP_AUTHORIZATION", "FAKE-SENTINEL", strings.ToUpper(base64.StdEncoding.EncodeToString([]byte("x-access-token:FAKE-SENTINEL-test0002")))} {
		if strings.Contains(up, bad) {
			t.Errorf("the backend environment holds %q", bad)
		}
	}
	if !strings.Contains(up, "GIT_PROJECT_ROOT=") {
		t.Error("the stand-in did not get the CGI environment")
	}
}

func TestBlockModeHoldsUntilReleasedOrClosed(t *testing.T) {
	for _, how := range []string{"release", "close"} {
		t.Run(how, func(t *testing.T) {
			release := make(chan struct{})
			held := make(chan struct{})
			var once sync.Once
			s, err := NewServer(seed(t), ServerOptions{Modes: map[string]Mode{
				"alpha": {Block: release, OnBlocked: func() { once.Do(func() { close(held) }) }}}})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			done := make(chan error, 1)
			go func() {
				req, _ := http.NewRequest(http.MethodPost, s.URL()+"/alpha.git/git-upload-pack", strings.NewReader("0000"))
				req.Header.Set("Content-Type", "application/x-git-upload-pack-request")
				req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+s.Token())))
				resp, err := s.client(t).Do(req)
				if err == nil {
					resp.Body.Close()
				}
				done <- err
			}()
			select {
			case <-held:
			case <-time.After(20 * time.Second):
				t.Fatal("the request was not held")
			}
			select {
			case <-done:
				t.Fatal("the request returned while it should be held")
			case <-time.After(300 * time.Millisecond):
			}
			start := time.Now()
			if how == "release" {
				close(release)
				<-done
			} else {
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
				<-done
				if err := s.Close(); err != nil {
					t.Fatalf("second Close: %v", err)
				}
			}
			if time.Since(start) > 10*time.Second {
				t.Errorf("took %s", time.Since(start))
			}
		})
	}
}

func TestMutateRunsBeforeTheNthRefsRequestOnly(t *testing.T) {
	var calls []int
	var mu sync.Mutex
	n := 0
	s := start(t, seed(t), ServerOptions{Modes: map[string]Mode{"alpha": {MutateAt: 2, Mutate: func() {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, n)
	}}}})
	for i := 1; i <= 3; i++ {
		mu.Lock()
		n = i
		mu.Unlock()
		s.get(t, refsPath, true)
		s.get(t, "/alpha.git/HEAD", true) // not counted
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 1 || calls[0] != 2 {
		t.Fatalf("Mutate ran at %v, want once, at the second refs request", calls)
	}
}

// cloneVia runs plain git against the server with the test CA.
func cloneVia(t *testing.T, s *Server, extraCfg ...string) (time.Duration, string, error) {
	t.Helper()
	args := []string{"-c", "http.sslCAInfo=" + s.CAFile()}
	if runtime.GOOS == "windows" {
		args = append(args, "-c", "http.sslBackend=schannel", "-c", "http.schannelUseSSLCAInfo=true")
	}
	args = append(args, "-c", "http."+s.URL()+"/.extraHeader=Authorization: Basic "+
		base64.StdEncoding.EncodeToString([]byte("x-access-token:"+s.Token())))
	for _, c := range extraCfg {
		args = append(args, "-c", c)
	}
	args = append(args, "clone", "--bare", "--quiet", "--", s.URL()+"/alpha.git", t.TempDir())
	start := time.Now()
	out, err := git(t, t.TempDir(), nil, args...)
	return time.Since(start), out, err
}

func TestThrottleAndQuietModesSlowTheResponse(t *testing.T) {
	root := seed(t)
	base := start(t, root, ServerOptions{})
	d0, out, err := cloneVia(t, base)
	if err != nil {
		t.Fatalf("baseline clone: %v\n%s", err, out)
	}
	slow := start(t, root, ServerOptions{Modes: map[string]Mode{"alpha": {ThrottleChunk: 1000, ThrottleDelay: 40 * time.Millisecond}}})
	d1, out, err := cloneVia(t, slow)
	if err != nil {
		t.Fatalf("throttled clone: %v\n%s", err, out)
	}
	// An absolute bound, not a comparison with a baseline that load can slow down:
	// the pack is about 20 KB in chunks of 1000 bytes with 40 ms after each.
	if d1 < 500*time.Millisecond {
		t.Errorf("throttled clone took %s, baseline %s", d1, d0)
	}
	quiet := start(t, root, ServerOptions{Modes: map[string]Mode{"alpha": {QuietBeforePack: 1500 * time.Millisecond}}})
	d2, out, err := cloneVia(t, quiet)
	if err != nil {
		t.Fatalf("quiet clone: %v\n%s", err, out)
	}
	if d2 < 1500*time.Millisecond {
		t.Errorf("quiet clone took %s", d2)
	}
}

// Step zero Z-5: a server that stops sending mid-pack is a stall that git's own
// low-speed abort ends with a curl 28 line.
func TestStallModeEndsWithGitsLowSpeedAbort(t *testing.T) {
	s := start(t, seed(t), ServerOptions{Modes: map[string]Mode{"alpha": {StallAfter: 300}}})
	d, out, err := cloneVia(t, s, "http.lowSpeedLimit=1", "http.lowSpeedTime=2")
	if err == nil {
		t.Fatalf("the clone of a stalled server succeeded")
	}
	if !strings.Contains(out, "Operation too slow") {
		t.Errorf("stderr = %q", out)
	}
	if d > 60*time.Second {
		t.Errorf("took %s", d)
	}
}

// The owner layout of the production URL shape, /<owner>/<name>.git/..., is
// served from <root>/<owner>/<name>.git, and the scripted modes are keyed by
// <name>; PackStatus fails the upload-pack POST only, after the reference
// advertisement was served (a failure in the middle of a clone).
func TestOwnerLayoutAndPackStatus(t *testing.T) {
	flat := seed(t)
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "o"), 0o777); err != nil {
		t.Fatal(err)
	}
	mustGit(t, filepath.Join(root, "o"), "clone", "--quiet", "--bare", filepath.Join(flat, "alpha.git"), "alpha.git")
	s := start(t, root, ServerOptions{Modes: map[string]Mode{
		"alpha": {PackStatus: 403}, "gone": {Status: 404}, "moved": {Status: 301},
	}})
	if r := s.get(t, "/o/alpha.git/info/refs?service=git-upload-pack", true); r.StatusCode != 200 {
		t.Fatalf("owner layout advertisement: %d", r.StatusCode)
	}
	if r := s.get(t, "/o/gone.git/info/refs?service=git-upload-pack", true); r.StatusCode != 404 {
		t.Errorf("mode keyed by the repository name: %d", r.StatusCode)
	}
	if r := s.get(t, "/o/moved.git/info/refs?service=git-upload-pack", true); r.StatusCode != 301 ||
		!strings.HasPrefix(r.Header.Get("Location"), "/o/alpha.git/") {
		t.Errorf("default redirect keeps the owner: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	req, _ := http.NewRequest(http.MethodPost, s.URL()+"/o/alpha.git/git-upload-pack", strings.NewReader("0000"))
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+s.Token())))
	resp, err := s.client(t).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 403 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") || !strings.Contains(string(body), "Permission denied") {
		t.Errorf("POST: %d %q", resp.StatusCode, body)
	}
}
