package fakeapi

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"net"
	"net/http/httptest"
	"testing"
	"time"
)

type Server struct {
	*httptest.Server
	API      *API
	RootPool *x509.CertPool
	RootPEM  []byte
}

// Start uses an explicitly IPv4 loopback listener. Each TLS start has its own CA.
func Start(t testing.TB, c Config, useTLS bool) *Server {
	t.Helper()
	a, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewUnstartedServer(a)
	if err := h.Listener.Close(); err != nil {
		t.Fatal(err)
	}
	h.Listener = listener
	h.Config.ErrorLog = log.New(io.Discard, "", 0)
	s := &Server{Server: h, API: a}
	if useTLS {
		cert, pool, root, err := certificates()
		if err != nil {
			closeSocket(t, listener)
			t.Fatal(err)
		}
		s.RootPool, s.RootPEM = pool, root
		h.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
		h.StartTLS()
	} else {
		h.Start()
	}
	t.Cleanup(h.Close)
	return s
}
func certificates() (tls.Certificate, *x509.CertPool, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	now := time.Now()
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Synthetic test root"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: root.NotBefore, NotAfter: root.NotAfter, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, root, &leafKey.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	rootPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(rootPEM)
	return tls.Certificate{Certificate: [][]byte{leafDER, der}, PrivateKey: leafKey}, pool, rootPEM, nil
}
