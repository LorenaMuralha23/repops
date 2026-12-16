package gitcopytest

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Mode scripts how the server answers requests for one repository path. The
// zero value serves the repository on disk normally (after the credential
// check). Modes exist only for tests; nothing outside a test binary or the
// manual harness constructs a Server (D-6, the import guard).
type Mode struct {
	// Status, if not zero, answers every request with that status instead of
	// serving the repository: 401 (with WWW-Authenticate), 403 (text/plain body
	// "Permission denied", the type git shows as "remote:" lines), 404, 500, or
	// 301 (a redirect to Redirect). The credential is not checked.
	Status int
	// Redirect is the repository path of a 301 answer, with a trailing slash;
	// the rest of the request path is kept. Empty means "/alpha.git/".
	Redirect string
	// PackStatus, if not zero, answers the upload-pack POST (and only it) with
	// that status after the reference advertisement was served normally: a
	// failure in the middle of a clone (403 gets the text/plain body).
	PackStatus int
	// Close drops the connection without any response.
	Close bool
	// ThrottleChunk and ThrottleDelay write the response of the pack request in
	// chunks of that many bytes with that delay after each, flushed. Keep the
	// rate above one byte per second, or the scenario becomes a stall.
	ThrottleChunk int
	ThrottleDelay time.Duration
	// StallAfter, if positive, stops sending the pack response after that many
	// bytes and holds the connection open until the client goes away.
	StallAfter int
	// QuietBeforePack sends no byte at all for that long before the pack
	// response (no keepalive packets: the worst case of the quiet-period
	// limitation).
	QuietBeforePack time.Duration
	// Block, if not nil, holds the pack request (after reading its body) until
	// the channel is closed, the client goes away or the server closes.
	// OnBlocked, if set, is called once the request is held.
	Block     <-chan struct{}
	OnBlocked func()
	// Mutate runs just before the MutateAt-th (1-based) GET of
	// info/refs?service=git-upload-pack of this repository is served. It
	// changes the repository on the server's disk with plain git, not through
	// the server. Only those requests are counted.
	MutateAt int
	Mutate   func()
}

// ServerOptions configures NewServer.
type ServerOptions struct {
	// Token is the fake credential the server requires. Empty: a random
	// "FAKE-SENTINEL-<hex>" value. Never a real token.
	Token string
	// Modes are the initial scripted modes, by repository name without ".git".
	Modes map[string]Mode
}

// Request is one request the server saw. The credential value is never kept,
// only whether the header was present and valid.
type Request struct {
	Method      string
	Path        string
	Query       string
	AuthPresent bool
	AuthValid   bool
	// Headers are the names (never the values) of the request headers, sorted.
	Headers []string
}

// Server is a loopback TLS git smart-HTTP server: net/http/cgi in front of
// git-http-backend, over the repositories below a root folder the caller
// gives. It requires "Authorization: Basic base64(x-access-token:<token>)",
// deletes that header before the CGI call (the backend must never see the
// token, QA-P5-14), and logs requests without credential values. It uses the
// standard library only and does not import "testing", so the manual harness
// can run outside go test.
type Server struct {
	srv     *httptest.Server
	root    string
	token   string
	caFile  string
	backend string
	workDir string

	mu       sync.Mutex
	modes    map[string]Mode
	log      []Request
	getCount map[string]int
	quit     chan struct{}
	closed   bool
}

// NewServer starts the server over root, the folder that holds <name>.git
// repositories. A missing git or git-http-backend is an error that names it.
func NewServer(root string, opts ServerOptions) (*Server, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("gitcopytest: git is missing: %w", err)
	}
	out, err := exec.Command(git, "--exec-path").Output()
	if err != nil {
		return nil, fmt.Errorf("gitcopytest: git --exec-path: %w", err)
	}
	backend := filepath.Join(filepath.FromSlash(strings.TrimSpace(string(out))), "git-http-backend")
	if runtime.GOOS == "windows" {
		backend += ".exe"
	}
	if _, err := os.Stat(backend); err != nil {
		return nil, fmt.Errorf("gitcopytest: git-http-backend is missing: %w", err)
	}
	token := opts.Token
	if token == "" {
		b := make([]byte, 18)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		token = "FAKE-SENTINEL-" + hex.EncodeToString(b)
	}
	work, err := os.MkdirTemp("", "repops-gitcopytest-")
	if err != nil {
		return nil, err
	}
	s := &Server{root: root, token: token, backend: backend, workDir: work,
		modes: map[string]Mode{}, getCount: map[string]int{}, quit: make(chan struct{})}
	for k, m := range opts.Modes {
		s.modes[k] = m
	}
	if err := os.WriteFile(filepath.Join(work, "empty-global"), nil, 0o600); err != nil {
		_ = os.RemoveAll(work)
		return nil, err
	}
	leaf, caPEM, err := makeCA()
	if err != nil {
		_ = os.RemoveAll(work)
		return nil, err
	}
	s.caFile = filepath.Join(work, "ca.pem")
	if err := os.WriteFile(s.caFile, caPEM, 0o600); err != nil {
		_ = os.RemoveAll(work)
		return nil, err
	}
	s.srv = httptest.NewUnstartedServer(s)
	s.srv.Config.ErrorLog = log.New(io.Discard, "", 0) // TLS handshake noise of the untrusted-certificate cases
	s.srv.TLS = &tls.Config{Certificates: []tls.Certificate{leaf}}
	s.srv.StartTLS()
	return s, nil
}

// URL is the base URL of the server, without a trailing slash.
func (s *Server) URL() string { return s.srv.URL }

// CAFile is the PEM file of the test CA that signed the server certificate.
func (s *Server) CAFile() string { return s.caFile }

// Token is the fake credential the server requires.
func (s *Server) Token() string { return s.token }

// Requests returns a copy of the request log.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.log...)
}

// SetMode replaces the scripted mode of one repository (name without ".git").
func (s *Server) SetMode(repo string, m Mode) {
	s.mu.Lock()
	s.modes[repo] = m
	s.mu.Unlock()
}

// Close releases every held request, stops the server and removes its own
// working folder (the CA file included). Safe to call more than once.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.quit)
	s.mu.Unlock()
	s.srv.CloseClientConnections()
	s.srv.Close()
	return os.RemoveAll(s.workDir)
}

func makeCA() (tls.Certificate, []byte, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	now := time.Now()
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "gitcopytest CA"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, DNSNames: []string{"localhost"},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leaf := tls.Certificate{Certificate: [][]byte{leafDER, caDER}, PrivateKey: leafKey}
	return leaf, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), nil
}

// out wraps the response so every write is flushed (a streaming server), in
// chunks with a delay when throttled, or cut after N bytes. It hides ReadFrom
// so net/http/cgi's io.Copy calls Write.
type out struct {
	w        http.ResponseWriter
	chunk    int
	delay    time.Duration
	left     int // bytes still allowed when cut is true
	cut      bool
	done     <-chan struct{}
	quit     <-chan struct{}
	flusher  http.Flusher
	throttle bool
}

func (o *out) Header() http.Header  { return o.w.Header() }
func (o *out) WriteHeader(code int) { o.w.WriteHeader(code) }

func (o *out) Write(b []byte) (int, error) {
	total := len(b)
	if o.cut {
		if len(b) <= o.left {
			o.left -= len(b)
		} else {
			if o.left > 0 {
				_, _ = o.w.Write(b[:o.left])
				o.flusher.Flush()
			}
			// Stall: hold the connection without sending anything.
			select {
			case <-o.done:
			case <-o.quit:
			}
			panic(http.ErrAbortHandler)
		}
	}
	if !o.throttle {
		n, err := o.w.Write(b)
		o.flusher.Flush()
		return n, err
	}
	for len(b) > 0 {
		n := o.chunk
		if n <= 0 || n > len(b) {
			n = len(b)
		}
		if _, err := o.w.Write(b[:n]); err != nil {
			return total - len(b), err
		}
		o.flusher.Flush()
		b = b[n:]
		select {
		case <-time.After(o.delay):
		case <-o.done:
			return total - len(b), errors.New("client went away")
		case <-o.quit:
			return total - len(b), errors.New("server closed")
		}
	}
	return total, nil
}

func (s *Server) cgiHandler() *cgi.Handler {
	return &cgi.Handler{
		Path: s.backend,
		Root: "/",
		Env: []string{"GIT_PROJECT_ROOT=" + s.root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=" + filepath.Join(s.workDir, "empty-global")},
		InheritEnv: []string{"PATH", "SYSTEMROOT", "TEMP", "TMP", "TMPDIR"},
		Stderr:     io.Discard,
	}
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := r.Header.Get("Authorization")
	valid := h != "" && h == "Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+s.token))
	// The backend must never see the credential: net/http/cgi would pass the
	// header on as HTTP_AUTHORIZATION.
	r.Header.Del("Authorization")
	// Two layouts: /<name>.git/... (flat) and /<owner>/<name>.git/... (the
	// production URL shape). The scripted modes are keyed by <name> in both.
	path := strings.TrimPrefix(r.URL.Path, "/")
	first, after, _ := strings.Cut(path, "/")
	repoDir, rest, prefix := first, after, ""
	if !strings.HasSuffix(first, ".git") {
		prefix = first + "/"
		repoDir, rest, _ = strings.Cut(after, "/")
	}
	repo := strings.TrimSuffix(repoDir, ".git")
	isPack := r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git-upload-pack")
	isRefs := r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/info/refs") &&
		r.URL.Query().Get("service") == "git-upload-pack"

	names := make([]string, 0, len(r.Header)+1)
	for k := range r.Header {
		names = append(names, k)
	}
	if h != "" {
		names = append(names, "Authorization")
	}
	sort.Strings(names)
	s.mu.Lock()
	s.log = append(s.log, Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery,
		AuthPresent: h != "", AuthValid: valid, Headers: names})
	m := s.modes[repo]
	count := 0
	if isRefs {
		s.getCount[repo]++
		count = s.getCount[repo]
	}
	s.mu.Unlock()

	switch {
	case m.Status == http.StatusUnauthorized:
		w.Header().Set("WWW-Authenticate", `Basic realm="gitcopytest"`)
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	case m.Status == http.StatusForbidden:
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "Permission denied\n")
		return
	case m.Status == http.StatusMovedPermanently:
		target := m.Redirect
		if target == "" {
			target = "/" + prefix + "alpha.git/"
		}
		http.Redirect(w, r, target+rest+"?"+r.URL.RawQuery, http.StatusMovedPermanently)
		return
	case m.Status != 0:
		http.Error(w, http.StatusText(m.Status), m.Status)
		return
	case m.Close:
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
			}
		}
		return
	}
	if !valid {
		w.Header().Set("WWW-Authenticate", `Basic realm="gitcopytest"`)
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	}
	if isRefs && m.MutateAt > 0 && count == m.MutateAt && m.Mutate != nil {
		m.Mutate()
	}
	flusher, _ := w.(http.Flusher)
	o := &out{w: w, flusher: flusher, done: r.Context().Done(), quit: s.quit}
	if isPack && m.PackStatus != 0 {
		_, _ = io.Copy(io.Discard, r.Body)
		if m.PackStatus == http.StatusForbidden {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "Permission denied\n")
			return
		}
		http.Error(w, http.StatusText(m.PackStatus), m.PackStatus)
		return
	}
	if isPack {
		if m.QuietBeforePack > 0 || m.Block != nil {
			// Read the body first, so a client that goes away is noticed.
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		if m.Block != nil {
			if m.OnBlocked != nil {
				m.OnBlocked()
			}
			select {
			case <-m.Block:
			case <-r.Context().Done():
				return
			case <-s.quit:
				return
			}
		}
		if m.QuietBeforePack > 0 {
			select {
			case <-time.After(m.QuietBeforePack):
			case <-r.Context().Done():
				return
			case <-s.quit:
				return
			}
		}
		if m.ThrottleDelay > 0 {
			o.throttle, o.chunk, o.delay = true, m.ThrottleChunk, m.ThrottleDelay
		}
		if m.StallAfter > 0 {
			o.cut, o.left = true, m.StallAfter
		}
	}
	s.cgiHandler().ServeHTTP(o, r)
}
