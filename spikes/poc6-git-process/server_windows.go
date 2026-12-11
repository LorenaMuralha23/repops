//go:build windows

package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// server is a loopback TLS git smart-HTTP server: net/http/cgi in front of
// git-http-backend. It requires the Basic header for the fake sentinel,
// deletes the Authorization header before the CGI call, and logs only
// whether the header was present and valid.
type server struct {
	srv      *httptest.Server
	root     string
	sentinel string
	caFile   string
	backend  string
	git      string
	hookExe  string
	hookDump string

	mu      sync.Mutex
	log     []string
	started chan string // a blocked upload-pack POST arrived
	quit    chan struct{}
}

type serverConfig struct {
	root, git, sentinel, caDir string
	selfSigned                 bool // use httptest's own certificate instead of CA + leaf
	hookExe                    string
}

func newServer(c serverConfig) (*server, error) {
	execPath, err := plainGit(c.git, "", nil, "--exec-path")
	if err != nil {
		return nil, err
	}
	backend := filepath.Join(filepath.FromSlash(execPath), "git-http-backend.exe")
	if _, err := os.Stat(backend); err != nil {
		return nil, fmt.Errorf("git-http-backend not found: %w", err)
	}
	s := &server{root: c.root, sentinel: c.sentinel, backend: backend, git: c.git,
		hookExe: c.hookExe, hookDump: filepath.Join(c.caDir, "hook-env.txt"), started: make(chan string, 16), quit: make(chan struct{})}
	s.srv = httptest.NewUnstartedServer(s)
	s.srv.Config.ErrorLog = log.New(io.Discard, "", 0) // TLS handshake noise of the untrusted-certificate cases
	var caPEM []byte
	if c.selfSigned {
		s.srv.StartTLS()
		caPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.srv.Certificate().Raw})
	} else {
		leaf, ca, err := makeCA()
		if err != nil {
			return nil, err
		}
		s.srv.TLS = &tls.Config{Certificates: []tls.Certificate{leaf}}
		s.srv.StartTLS()
		caPEM = ca
	}
	s.caFile = filepath.Join(c.caDir, fmt.Sprintf("ca-%v.pem", c.selfSigned))
	if err := os.WriteFile(s.caFile, caPEM, 0o600); err != nil {
		return nil, err
	}
	return s, nil
}

// makeCA builds a test CA and a leaf for 127.0.0.1 signed by it.
func makeCA() (tls.Certificate, []byte, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	now := time.Now()
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "poc6 test CA"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	caCert, _ := x509.ParseCertificate(caDER)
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

func (s *server) URL() string { return s.srv.URL }

// Close releases every held request first; a handler that holds a POST must
// also have read the request body, or net/http never notices the client is gone.
func (s *server) Close() {
	close(s.quit)
	s.srv.CloseClientConnections()
	s.srv.Close()
}

// hold waits until the client goes away or the server closes.
func (s *server) hold(r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	select {
	case <-r.Context().Done():
	case <-s.quit:
	}
}

func (s *server) logf(format string, a ...any) {
	s.mu.Lock()
	s.log = append(s.log, fmt.Sprintf(format, a...))
	s.mu.Unlock()
}

func (s *server) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.log...)
}

// cgiHandler returns a git-http-backend handler; cfg entries become
// command-scope config (protected config, so uploadpack.packObjectsHook is honored).
func (s *server) cgiHandler(cfg [][2]string, extraEnv ...string) *cgi.Handler {
	env := []string{"GIT_PROJECT_ROOT=" + s.root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + filepath.Join(s.root, "empty-global")}
	env = append(env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(cfg)))
	for i, c := range cfg {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, c[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, c[1]))
	}
	env = append(env, extraEnv...)
	return &cgi.Handler{
		Path:       s.backend,
		Root:       "/",
		Env:        env,
		InheritEnv: []string{"PATH", "SYSTEMROOT", "TEMP", "TMP"},
		Stderr:     io.Discard,
	}
}

// flushWriter flushes after every write, as a streaming server would; it
// hides ReadFrom so io.Copy in net/http/cgi calls Write.
type flushWriter struct{ w http.ResponseWriter }

func (f flushWriter) Header() http.Header { return f.w.Header() }
func (f flushWriter) WriteHeader(c int)   { f.w.WriteHeader(c) }
func (f flushWriter) Write(b []byte) (int, error) {
	n, err := f.w.Write(b)
	f.w.(http.Flusher).Flush()
	return n, err
}

// cutWriter passes the first n bytes, flushes, then either drops the
// connection (abort) or holds it open without sending anything (stall).
type cutWriter struct {
	w     http.ResponseWriter
	left  int
	abort bool
	done  <-chan struct{}
	s     *server
}

func (c *cutWriter) Header() http.Header  { return c.w.Header() }
func (c *cutWriter) WriteHeader(code int) { c.w.WriteHeader(code) }
func (c *cutWriter) Write(b []byte) (int, error) {
	if len(b) <= c.left {
		c.left -= len(b)
		n, err := c.w.Write(b)
		c.w.(http.Flusher).Flush()
		return n, err
	}
	_, _ = c.w.Write(b[:c.left])
	c.w.(http.Flusher).Flush()
	if c.abort {
		c.s.logf("  closemid: connection dropped after the first bytes")
		panic(http.ErrAbortHandler)
	}
	c.s.logf("  stall: holding the response")
	select {
	case <-c.done:
	case <-c.s.quit:
	}
	panic(http.ErrAbortHandler)
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := r.Header.Get("Authorization")
	ok := h != "" && h == "Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+s.sentinel))
	r.Header.Del("Authorization")
	path := strings.TrimPrefix(r.URL.Path, "/")
	repo, rest, _ := strings.Cut(path, "/")
	repo = strings.TrimSuffix(repo, ".git")
	s.logf("%s /%s query=%q authPresent=%v authOK=%v", r.Method, path, r.URL.RawQuery, h != "", ok)
	isPack := r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git-upload-pack")

	switch repo {
	case "s401":
		w.Header().Set("WWW-Authenticate", `Basic realm="poc6"`)
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	case "s403":
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, "Permission denied\n")
		return
	case "s404":
		http.Error(w, "Not Found", http.StatusNotFound)
		return
	case "s500":
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	case "s301":
		http.Redirect(w, r, "/alpha.git/"+rest+"?"+r.URL.RawQuery, http.StatusMovedPermanently)
		return
	case "closeinfo":
		hj, _ := w.(http.Hijacker)
		conn, _, err := hj.Hijack()
		if err == nil {
			conn.Close()
		}
		return
	}
	if !ok {
		w.Header().Set("WWW-Authenticate", `Basic realm="poc6"`)
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	}
	// Every other mode serves the on-disk repository "alpha".
	r.URL.Path = "/alpha.git/" + rest
	var out http.ResponseWriter = flushWriter{w}
	handler := s.cgiHandler(nil)
	switch repo {
	case "alpha":
	case "block":
		if isPack {
			select {
			case s.started <- repo:
			default:
			}
			s.hold(r) // held until the client goes away
			return
		}
	case "stall":
		if isPack {
			out = &cutWriter{w: w, left: 4096, done: r.Context().Done(), s: s}
		}
	case "stallinfo":
		if r.Method == http.MethodGet {
			s.logf("  stallinfo: holding info/refs before any byte")
			s.hold(r)
			return
		}
	case "closemid":
		if isPack {
			out = &cutWriter{w: w, left: 4096, abort: true, s: s}
		}
	case "quietnb":
		if isPack {
			s.logf("  quietnb: no byte for 25 s before the CGI call")
			body, _ := io.ReadAll(r.Body) // read first, so a client that goes away is noticed
			r.Body = io.NopCloser(bytes.NewReader(body))
			select {
			case <-time.After(25 * time.Second):
			case <-r.Context().Done():
				return
			case <-s.quit:
				return
			}
		}
	case "quietka", "quietkanf", "quietnoka":
		if isPack {
			cfg := [][2]string{{"uploadpack.packObjectsHook", filepath.ToSlash(s.hookExe)}}
			if repo == "quietnoka" {
				cfg = append(cfg, [2]string{"uploadpack.keepAlive", "0"})
			}
			handler = s.cgiHandler(cfg, "POC6_HOOK_SLEEP=25", "POC6_HOOK_GIT="+s.git, "POC6_HOOK_DUMP="+s.hookDump)
			if repo == "quietkanf" {
				out = w // no flush: net/http buffers the keepalive packets
			}
		}
	default:
		http.Error(w, "unknown repo", http.StatusNotFound)
		return
	}
	handler.ServeHTTP(out, r)
}
