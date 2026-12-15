package github

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// TestSetVisibilityDropAfterSendIsAmbiguous covers carry-forward C2: the
// connection is dropped after the PATCH was read. The adapter must report a
// NetworkError that is NOT "not sent" (the request may have taken effect), the
// stub must have seen exactly one PATCH, and nothing is sent afterwards.
func TestSetVisibilityDropAfterSendIsAmbiguous(t *testing.T) { // AC-17, AC-18
	s := newH2Stub(t)
	s.drop.Store(true)
	_, err := s.productionClient(t).SetVisibility(context.Background(), ports.NewSecret("tok"), "octo-user", "alpha", "public")
	var ne *ports.NetworkError
	if !errors.As(err, &ne) {
		t.Fatalf("error = %v, want *ports.NetworkError", err)
	}
	if ne.NotSent || ne.Step != ports.StepVisibilityChange {
		t.Fatalf("NetworkError = %+v, want Step %v and NotSent false (the request was sent)", *ne, ports.StepVisibilityChange)
	}
	reqs := s.requests()
	if len(reqs) != 1 || reqs[0].protoMajor != 1 {
		t.Fatalf("requests = %+v, want exactly one HTTP/1 request", reqs)
	}
}

// TestGetRepositoryDropIsNotSentFalse: the same for the read, whose NotSent is
// not used by the core but must not claim "never sent" either.
func TestGetRepositoryDropReportsNetworkError(t *testing.T) {
	s := newH2Stub(t)
	s.drop.Store(true)
	_, err := s.productionClient(t).GetRepository(context.Background(), ports.NewSecret("tok"), "octo-user", "alpha")
	var ne *ports.NetworkError
	if !errors.As(err, &ne) || ne.Step != ports.StepRepositoryRead || ne.NotSent {
		t.Fatalf("error = %v, want a *NetworkError for the repository read with NotSent false", err)
	}
	if n := len(s.requests()); n != 1 {
		t.Fatalf("requests = %d, want 1", n)
	}
}

// TestProductionClientRefusesWritesElsewhereBeforeAnyConnection covers C2/C4:
// a write method anywhere the patterns do not cover is refused by the
// allowlist before a connection exists.
//
// Requirement change, not a weakened test: until UC-05 the first row was
// DELETE /repos/octo-user/alpha. D-064 (spec S-13, plan §4.6) allows DELETE on
// exactly /repos/{owner}/{repo} and GET on /repositories/{id}; those forms are
// tested as allowed in allowlist_repos_test.go and through the stub in
// repository_delete_test.go. DELETE and every other method stay refused on
// every other path, including /repositories/{id}.
func TestProductionClientRefusesWritesElsewhereBeforeAnyConnection(t *testing.T) {
	s := newH2Stub(t)
	c := s.productionClient(t)
	for _, r := range []struct{ method, path string }{
		{"DELETE", "/repos/octo-user"},
		{"DELETE", "/repos/octo-user/alpha/"},
		{"DELETE", "/repos/octo-user/alpha/branches"},
		{"DELETE", "/repos/octo-user/.."},
		{"DELETE", "/repos/octo-user/alpha?x=1"},
		{"DELETE", "/user"},
		{"DELETE", "/graphql"},
		{"DELETE", "/repositories/101"},
		{"delete", "/repos/octo-user/alpha"},
		{"PATCH", "/repositories/101"},
		{"POST", "/repositories/101"},
		{"GET", "/repositories/0"},
		{"GET", "/repositories/0101"},
		{"GET", "/repositories/101/"},
		{"GET", "/repositories/-1"},
		{"PUT", "/repos/octo-user/alpha"},
		{"POST", "/repos/octo-user/alpha"},
		{"HEAD", "/repos/octo-user/alpha"},
		{"OPTIONS", "/repos/octo-user/alpha"},
		{"PATCH", "/user"},
		{"PATCH", "/repos/octo-user"},
		{"PATCH", "/repos/octo-user/alpha/"},
		{"PATCH", "/repos/octo-user/alpha/branches"},
		{"GET", "/repos/octo-user/alpha/contents"},
		{"PATCH", "/repos/octo-user/.."},
	} {
		req, err := http.NewRequest(r.method, s.srv.URL+r.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.http.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		if !errors.Is(err, errBlocked) {
			t.Errorf("%s %s: error = %v, want errBlocked", r.method, r.path, err)
		}
	}
	if n, k := len(s.requests()), s.conns.Load(); n != 0 || k != 0 {
		t.Fatalf("requests = %d, connections = %d, want none: a refused request reached the network", n, k)
	}
}

// goawayServer is a raw TLS server that offers h2 and http/1.1. On an h2
// HEADERS frame it answers GOAWAY (last stream 0) and closes, which makes
// Go's HTTP/2 client replay a replayable request on a new connection (QA
// control, validation-uc-04-slice-1 section 3.1). It counts request heads
// per protocol. It is a minimal frame loop, not a conformant server.
type goawayServer struct {
	ln     net.Listener
	cert   *x509.Certificate
	h2, h1 atomic.Int32
}

func newGoawayServer(t *testing.T) *goawayServer {
	t.Helper()
	seed := httptest.NewUnstartedServer(http.NotFoundHandler())
	seed.StartTLS() // only to borrow its test certificate
	cfg := &tls.Config{Certificates: seed.TLS.Certificates, NextProtos: []string{"h2", "http/1.1"}}
	cert := seed.Certificate()
	seed.Close()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	g := &goawayServer{ln: ln, cert: cert}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go g.serve(c)
		}
	}()
	return g
}

func (g *goawayServer) url() string { return "https://" + g.ln.Addr().String() }

func (g *goawayServer) serve(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	tc := c.(*tls.Conn)
	if tc.Handshake() != nil {
		return
	}
	if tc.ConnectionState().NegotiatedProtocol != "h2" {
		br := bufio.NewReader(c)
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			if line == "\r\n" {
				g.h1.Add(1)
				return // drop without answering
			}
		}
	}
	if _, err := io.ReadFull(c, make([]byte, len("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"))); err != nil {
		return
	}
	_, _ = c.Write([]byte{0, 0, 0, 4, 0, 0, 0, 0, 0}) // empty SETTINGS
	for {
		var h [9]byte
		if _, err := io.ReadFull(c, h[:]); err != nil {
			return
		}
		n := int(h[0])<<16 | int(h[1])<<8 | int(h[2])
		if _, err := io.CopyN(io.Discard, c, int64(n)); err != nil {
			return
		}
		if h[3] == 1 { // HEADERS
			g.h2.Add(1)
			goaway := []byte{0, 0, 8, 7, 0, 0, 0, 0, 0}
			goaway = binary.BigEndian.AppendUint32(goaway, 0) // last stream ID
			goaway = binary.BigEndian.AppendUint32(goaway, 0) // NO_ERROR
			_, _ = c.Write(goaway)
			// Keep the connection open briefly so the client reads the GOAWAY before
			// the close; closing at once can show the client a reset instead,
			// which it does not treat as "unprocessed" (a flaky control).
			time.Sleep(20 * time.Millisecond)
			return
		}
	}
}

// TestGoawayControlAndPatch is the GOAWAY control of QA-U1-1 for the PATCH:
// the control proves the server makes a default HTTP/2 client replay a PATCH
// whose body is rewindable (so "exactly one" below is meaningful), and the
// production client sends exactly one request, over HTTP/1.1.
func TestGoawayControlAndPatch(t *testing.T) {
	t.Run("control: default transport replays a rewindable PATCH", func(t *testing.T) {
		g := newGoawayServer(t)
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = &tls.Config{RootCAs: x509.NewCertPool()}
		tr.TLSClientConfig.RootCAs.AddCert(g.cert)
		t.Cleanup(tr.CloseIdleConnections)
		req, _ := http.NewRequest(http.MethodPatch, g.url()+"/repos/octo-user/alpha", bytes.NewReader([]byte(`{"visibility":"public"}`)))
		if req.GetBody == nil {
			t.Fatal("control request has no GetBody")
		}
		resp, err := (&http.Client{Transport: tr, Timeout: 500 * time.Millisecond}).Do(req) // replays are bounded by this
		if resp != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			t.Fatal("control: expected an error")
		}
		if n := g.h2.Load(); n < 2 {
			t.Fatalf("control: the default transport sent %d HTTP/2 request(s), want a replay (>= 2); the GOAWAY server does not prove anything", n)
		}
	})
	t.Run("production client sends one HTTP/1.1 request", func(t *testing.T) {
		g := newGoawayServer(t)
		c := newClient(g.url(), g.url(), 5*time.Second)
		tr := c.http.Transport.(*allowlistTransport).base.(*http.Transport)
		tr.TLSClientConfig.RootCAs = x509.NewCertPool()
		tr.TLSClientConfig.RootCAs.AddCert(g.cert)
		_, err := c.SetVisibility(context.Background(), ports.NewSecret("tok"), "octo-user", "alpha", "private")
		var ne *ports.NetworkError
		if !errors.As(err, &ne) || ne.NotSent {
			t.Fatalf("error = %v, want a *NetworkError with NotSent false", err)
		}
		if h2, h1 := g.h2.Load(), g.h1.Load(); h2 != 0 || h1 != 1 {
			t.Fatalf("requests: h2 = %d, http/1.1 = %d, want 0 and 1", h2, h1)
		}
	})
}

// TestSetVisibilityBodyIsNotRewindable covers C3: GetBody is nil (no replay
// path), the length is explicit (never chunked), nothing else is set.
func TestSetVisibilityBodyIsNotRewindable(t *testing.T) { // plan §4.5, D-4
	for _, target := range []string{"public", "private"} {
		t.Run(target, func(t *testing.T) {
			var got *http.Request
			var body []byte
			c := newClient("https://github.com", "https://api.github.com", time.Second)
			c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				got = r
				body, _ = io.ReadAll(r.Body)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`)), Header: http.Header{}, Request: r}, nil
			})
			if _, err := c.SetVisibility(context.Background(), ports.NewSecret("tok"), "o", "r", target); err != nil {
				t.Fatal(err)
			}
			if got.GetBody != nil {
				t.Error("GetBody is set: the body can be replayed")
			}
			want := `{"visibility":"` + target + `"}`
			if string(body) != want || got.ContentLength != int64(len(want)) {
				t.Errorf("body %q, ContentLength %d, want %q and %d", body, got.ContentLength, want, len(want))
			}
			if len(got.TransferEncoding) != 0 {
				t.Errorf("TransferEncoding = %v", got.TransferEncoding)
			}
			for _, h := range []string{"Idempotency-Key", "X-Idempotency-Key"} {
				if got.Header.Get(h) != "" {
					t.Errorf("header %s is set", h)
				}
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
