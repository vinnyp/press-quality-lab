package relay

import (
	"crypto/tls"
	"crypto/x509"
	"reflect"
	"testing"
	"time"
)

func TestTransport(t *testing.T) {
	roots := x509.NewCertPool()
	b := Bounds{Dial: time.Second, TLSHandshake: 2 * time.Second, ResponseHeader: 3 * time.Second, ReadHeader: 4 * time.Second, Idle: 5 * time.Second, MaxHeaderBytes: 4096}
	tr, err := NewTransport(b, roots)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.CloseIdleConnections()
	if tr.Proxy != nil || !tr.DisableCompression || tr.ForceAttemptHTTP2 || tr.TLSNextProto == nil || len(tr.TLSNextProto) != 0 {
		t.Fatal("transport policy changed")
	}
	c := tr.TLSClientConfig
	if c.MinVersion != tls.VersionTLS12 || c.RootCAs != roots {
		t.Fatal("TLS version or roots changed")
	}
	want := []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384, tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256, tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384, tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256}
	if !reflect.DeepEqual(c.CipherSuites, want) || !reflect.DeepEqual(c.CurvePreferences, []tls.CurveID{tls.X25519MLKEM768, tls.X25519, tls.CurveP256}) {
		t.Fatal("TLS algorithms changed")
	}
	if tr.MaxResponseHeaderBytes != 65536 || tr.DialContext == nil || tr.TLSHandshakeTimeout != 2*time.Second || tr.ResponseHeaderTimeout != 3*time.Second {
		t.Fatal("transport bounds changed")
	}
	server := NewServer(b, nil)
	if server.ReadHeaderTimeout != 4*time.Second || server.IdleTimeout != 5*time.Second || server.MaxHeaderBytes != 1<<20 {
		t.Fatal("server bounds changed")
	}
}
