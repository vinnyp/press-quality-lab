//go:build scripted

package main

import (
	"crypto/tls"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func configureTransport(c *relaywire.Config, tr *http.Transport) (http.RoundTripper, error) {
	seams := seamValues(c)
	if seams["tls-verify-fail"] == "true" {
		tr.TLSClientConfig.VerifyConnection = func(tls.ConnectionState) error { return errors.New("forced TLS verification failure") }
	}
	value := seams["origin-map"]
	if value == "" {
		return tr, nil
	}
	origin, address, ok := strings.Cut(value, "=")
	if !ok || origin != c.Origin {
		return nil, errors.New("invalid origin map")
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("origin map requires loopback")
	}
	declared, err := url.Parse(origin)
	if err != nil || !net.ParseIP(declared.Hostname()).IsLoopback() {
		return nil, errors.New("origin map requires declared loopback")
	}
	return mappedTransport{tr: tr, declared: declared.Host, address: address}, nil
}

type mappedTransport struct {
	tr                *http.Transport
	declared, address string
}

func (m mappedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != m.declared {
		return nil, errors.New("origin map mismatch")
	}
	clone := r.Clone(r.Context())
	u := *r.URL
	u.Host = m.address
	clone.URL = &u
	return m.tr.RoundTrip(clone)
}
