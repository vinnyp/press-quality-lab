//go:build !scripted

package main

import (
	"crypto/x509"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"net/http"
)

func checkSeams(c *relaywire.Config) error {
	if len(c.Seams) != 0 {
		return errors.New("release relay refuses seams")
	}
	return nil
}
func seamRoots(*relaywire.Config) (*x509.CertPool, error) { return nil, nil }
func seamStop(*relaywire.Config, int) bool                { return false }

func configureTransport(_ *relaywire.Config, tr *http.Transport) (http.RoundTripper, error) {
	return tr, nil
}
