package github

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// h2Stub is a TLS server that offers h2 and http/1.1. It records, for every
// request, the protocol the client used.
type h2Stub struct {
	srv   *httptest.Server
	mu    sync.Mutex
	seen  []seenReq
	conns atomic.Int32
	drop  atomic.Bool // hijack and close after reading the request
}

type seenReq struct {
	protoMajor int
	alpn       string
	header     http.Header
}

func newH2Stub(t *testing.T) *h2Stub {
	t.Helper()
	s := &h2Stub{}
	s.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.seen = append(s.seen, seenReq{r.ProtoMajor, r.TLS.NegotiatedProtocol, r.Header.Clone()})
		s.mu.Unlock()
		if s.drop.Load() {
			if hj, ok := w.(http.Hijacker); ok {
				if c, _, err := hj.Hijack(); err == nil {
					_ = c.Close()
					return
				}
			}
			panic(http.ErrAbortHandler) // h2 cannot hijack: abort the stream
		}
		reply(w, 200, `{}`)
	}))
	s.srv.EnableHTTP2 = true
	s.srv.Config.ConnState = s.connState
	s.srv.Config.ErrorLog = log.New(io.Discard, "", 0) // an untrusted-certificate test logs handshake errors
	s.srv.StartTLS()
	t.Cleanup(s.srv.Close)
	return s
}

func (s *h2Stub) connState(_ net.Conn, st http.ConnState) {
	if st == http.StateNew {
		s.conns.Add(1)
	}
}

func (s *h2Stub) requests() []seenReq {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seenReq(nil), s.seen...)
}

// trust adds only the stub's certificate to the transport's RootCAs, as the
// plan prescribes: the TLSClientConfig that newTransport produced is kept.
func (s *h2Stub) trust(t *testing.T, tr *http.Transport) {
	t.Helper()
	if tr.TLSClientConfig == nil {
		t.Fatal("transport has no TLSClientConfig")
	}
	if tr.TLSClientConfig.RootCAs == nil {
		tr.TLSClientConfig.RootCAs = x509.NewCertPool()
	}
	tr.TLSClientConfig.RootCAs.AddCert(s.srv.Certificate())
}

// productionClient is newClient (the function New calls) pointed at the stub.
func (s *h2Stub) productionClient(t *testing.T) *Client {
	t.Helper()
	c := newClient(s.srv.URL, s.srv.URL, 5*time.Second)
	s.trust(t, c.http.Transport.(*allowlistTransport).base.(*http.Transport))
	return c
}

// gatewayMethods are all nine gateway methods (UC-04 AC-17, UC-05 AC-20): the
// five of GitHubGateway and the four of RepositoryGateway.
// TestGatewayMethodListIsComplete fails when the client gains a method that is
// not listed here.
func gatewayMethods() []struct {
	name string
	call func(*Client) error
} {
	ctx := context.Background()
	tok := ports.NewSecret("tok")
	return []struct {
		name string
		call func(*Client) error
	}{
		{"RequestDeviceCode", func(c *Client) error { _, err := c.RequestDeviceCode(ctx, []string{"repo"}); return err }},
		{"PollDeviceToken", func(c *Client) error {
			_, err := c.PollDeviceToken(ctx, ports.DeviceCode{DeviceCode: tok})
			return err
		}},
		{"RefreshToken", func(c *Client) error { _, err := c.RefreshToken(ctx, tok); return err }},
		{"GetUser", func(c *Client) error { _, err := c.GetUser(ctx, tok); return err }},
		{"ListOwnedRepositories", func(c *Client) error { _, err := c.ListOwnedRepositories(ctx, tok, ""); return err }},
		{"GetRepository", func(c *Client) error { _, err := c.GetRepository(ctx, tok, "octo-user", "alpha"); return err }},
		{"SetVisibility", func(c *Client) error {
			_, err := c.SetVisibility(ctx, tok, "octo-user", "alpha", "public")
			return err
		}},
		{"DeleteRepository", func(c *Client) error { _, err := c.DeleteRepository(ctx, tok, "octo-user", "alpha"); return err }},
		{"GetRepositoryByID", func(c *Client) error { _, err := c.GetRepositoryByID(ctx, tok, 101); return err }},
	}
}

// TestGatewayMethodListIsComplete is the guard of carry-forward C1: the list
// above must name every exported method of the client, which must be exactly
// the methods of the two gateway interfaces. A method added to either
// interface or to the client without a line in the list fails here.
func TestGatewayMethodListIsComplete(t *testing.T) {
	listed := map[string]bool{}
	for _, m := range gatewayMethods() {
		if listed[m.name] {
			t.Errorf("method %s listed twice", m.name)
		}
		listed[m.name] = true
	}
	iface := map[string]bool{}
	for _, it := range []reflect.Type{
		reflect.TypeOf((*ports.GitHubGateway)(nil)).Elem(),
		reflect.TypeOf((*ports.RepositoryGateway)(nil)).Elem(),
	} {
		for i := 0; i < it.NumMethod(); i++ {
			iface[it.Method(i).Name] = true
		}
	}
	client := map[string]bool{}
	ct := reflect.TypeOf(&Client{})
	for i := 0; i < ct.NumMethod(); i++ {
		client[ct.Method(i).Name] = true
	}
	if len(listed) != 9 || !maps.Equal(listed, iface) || !maps.Equal(listed, client) {
		t.Fatalf("listed %v\ninterfaces %v\nclient %v\nwant the same nine names", listed, iface, client)
	}
}

func TestTransportNegativeControlDefaultNegotiatesH2(t *testing.T) { // QA-P4-10
	s := newH2Stub(t)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	s.trust(t, tr)
	t.Cleanup(tr.CloseIdleConnections)
	resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Second}).Get(s.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	got := s.requests()
	if len(got) != 1 || got[0].protoMajor != 2 || got[0].alpn != "h2" {
		t.Fatalf("control: %+v, want one h2 request (the stub must offer h2 or the AC-17 test proves nothing)", got)
	}
}

func TestTransportIsHTTP1Only(t *testing.T) { // AC-17
	for _, m := range gatewayMethods() {
		t.Run(m.name, func(t *testing.T) {
			s := newH2Stub(t)
			_ = m.call(s.productionClient(t)) // the response content is irrelevant here
			got := s.requests()
			if len(got) != 1 {
				t.Fatalf("requests = %d, want 1", len(got))
			}
			if got[0].protoMajor != 1 || got[0].alpn == "h2" {
				t.Fatalf("ProtoMajor = %d, ALPN = %q, want HTTP/1 and not h2", got[0].protoMajor, got[0].alpn)
			}
			for _, h := range []string{"Idempotency-Key", "X-Idempotency-Key"} {
				if v := got[0].header.Values(h); len(v) != 0 {
					t.Errorf("header %s present", h)
				}
			}
		})
	}
}

func TestTransportDroppedConnectionSendsExactlyOneRequest(t *testing.T) { // AC-17
	for _, m := range gatewayMethods() {
		t.Run(m.name, func(t *testing.T) {
			s := newH2Stub(t)
			s.drop.Store(true)
			err := m.call(s.productionClient(t))
			var ne *ports.NetworkError
			if !errors.As(err, &ne) {
				t.Fatalf("error = %v, want *ports.NetworkError", err)
			}
			if n := len(s.requests()); n != 1 {
				t.Fatalf("requests = %d, want exactly 1 (the transport re-sent)", n)
			}
		})
	}
}

func TestTransportDoesNotReuseConnections(t *testing.T) { // AC-17
	for _, m := range gatewayMethods() {
		t.Run(m.name, func(t *testing.T) {
			s := newH2Stub(t)
			c := s.productionClient(t)
			_ = m.call(c)
			_ = m.call(c)
			if n := len(s.requests()); n != 2 {
				t.Fatalf("requests = %d, want 2", n)
			}
			if n := s.conns.Load(); n != 2 {
				t.Fatalf("connections = %d, want 2 (one per request)", n)
			}
		})
	}
}

// TestNewUsesTheRestrictedTransport asserts the five settings on New() itself,
// so a change that makes New diverge from newClient fails (AC-17).
func TestNewUsesTheRestrictedTransport(t *testing.T) {
	at, ok := New().http.Transport.(*allowlistTransport)
	if !ok {
		t.Fatalf("transport is %T", New().http.Transport)
	}
	tr, ok := at.base.(*http.Transport)
	if !ok {
		t.Fatalf("base is %T, want *http.Transport", at.base)
	}
	if tr.Protocols == nil || !tr.Protocols.HTTP1() || tr.Protocols.HTTP2() || tr.Protocols.UnencryptedHTTP2() {
		t.Errorf("Protocols = %v, want HTTP/1 only", tr.Protocols)
	}
	if tr.ForceAttemptHTTP2 {
		t.Error("ForceAttemptHTTP2 is set")
	}
	if tr.TLSNextProto == nil || len(tr.TLSNextProto) != 0 {
		t.Errorf("TLSNextProto = %v, want an empty non-nil map", tr.TLSNextProto)
	}
	if tr.TLSClientConfig == nil || len(tr.TLSClientConfig.NextProtos) != 1 || tr.TLSClientConfig.NextProtos[0] != "http/1.1" {
		t.Errorf("TLSClientConfig = %+v, want NextProtos [http/1.1]", tr.TLSClientConfig)
	}
	if !tr.DisableKeepAlives {
		t.Error("DisableKeepAlives is not set")
	}
	if tr.TLSClientConfig != nil && tr.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.Error("MinVersion below TLS 1.2")
	}
}
