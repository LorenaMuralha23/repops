package github

import (
	"crypto/tls"
	"net/http"
)

// newTransport returns the transport of the whole client (UC-04 plan §5,
// D-056 D-10): HTTP/1.1 only and no connection reuse, so the transport never
// re-sends a request on its own. Go's HTTP/2 transport can replay a request
// on a fresh connection after a GOAWAY, and HTTP/1.1 keep-alive can retry an
// idempotent request on a connection that died while idle; neither is
// possible with a new HTTP/1.1 connection per request.
//
// It clones http.DefaultTransport, so proxy settings and timeouts are kept.
// Each setting alone is defense in depth; the behavior is proven by the
// stub tests (AC-17).
//
// Trade-off: one TLS handshake per request, including every listing page.
func newTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Protocols = new(http.Protocols)
	t.Protocols.SetHTTP1(true)
	t.ForceAttemptHTTP2 = false
	t.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	t.DisableKeepAlives = true
	return t
}
