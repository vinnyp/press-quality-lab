// Package relay provides the bounded upstream transport for live exchanges.
package relay

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Bounds holds the exchange and listener timeouts and header limit.
type Bounds struct {
	Dial, TLSHandshake, ResponseHeader, ReadHeader, Idle time.Duration
	MaxHeaderBytes                                       int
}

// NewTransport constructs a direct HTTP/1.1 transport. A nil pool loads system roots.
func NewTransport(b Bounds, roots *x509.CertPool) (*http.Transport, error) {
	if roots == nil {
		var err error
		roots, err = x509.SystemCertPool()
		if err != nil {
			return nil, err
		}
	}
	b.MaxHeaderBytes = HeaderLimit
	return &http.Transport{
		MaxResponseHeaderBytes: int64(b.MaxHeaderBytes),
		Proxy:                  nil, DisableCompression: true,
		DialContext:         dialWithIdle(b),
		TLSHandshakeTimeout: b.TLSHandshake, ResponseHeaderTimeout: b.ResponseHeader,
		ForceAttemptHTTP2: false, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{},
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12, RootCAs: roots,
			CipherSuites: []uint16{
				tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
				tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
				tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
				tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
			},
			CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.X25519, tls.CurveP256},
		},
	}, nil
}

// NewServer constructs a listener server with explicit bounds.
func NewServer(b Bounds, handler http.Handler) *http.Server {
	b.MaxHeaderBytes = 1 << 20
	return &http.Server{ConnContext: func(ctx context.Context, c net.Conn) context.Context {
		if c, ok := c.(*headerConn); ok {
			return context.WithValue(ctx, headerKey{}, c)
		}
		return ctx
	}, ConnState: func(c net.Conn, state http.ConnState) {
		if c, ok := c.(*headerConn); ok && state == http.StateIdle {
			c.reset()
		}
	}, Handler: handler, ReadHeaderTimeout: b.ReadHeader, IdleTimeout: b.Idle, MaxHeaderBytes: b.MaxHeaderBytes}
}

// GzipReader opens a gzip-coded exchange body.
func GzipReader(r io.Reader) (*gzip.Reader, error) { return gzip.NewReader(r) }

// UpstreamURL builds an upstream target from already vetted fields.
func UpstreamURL(scheme, host, path string) url.URL {
	return url.URL{Scheme: scheme, Host: host, Path: path}
}
