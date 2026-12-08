//go:build scripted

package main

import (
	"crypto/x509"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"strconv"
)

// The root is PEM bytes carried over the pipe; the relay never opens its path.
func seamValues(c *relaywire.Config) map[string]string {
	m := map[string]string{}
	if len(c.Seams) > 0 {
		if err := json.Unmarshal(c.Seams, &m); err != nil {
			return nil
		}
	}
	return m
}
func checkSeams(c *relaywire.Config) error {
	m := seamValues(c)
	if m == nil {
		return errors.New("invalid relay seams")
	}
	for name, value := range m {
		switch name {
		case "tls-root":
			if value == "" {
				return errors.New("empty relay root")
			}
		case "tls-verify-fail":
			if value != "true" {
				return errors.New("invalid TLS seam")
			}
		case "exchange-bound":
			n, err := strconv.ParseUint(value, 10, 32)
			if err != nil || n == 0 || n > 8<<20 {
				return errors.New("invalid exchange bound seam")
			}
			c.Bounds.ExchangeBytes = uint32(n)
		case "relay-stop":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return errors.New("invalid relay stop seam")
			}
		case "origin-map":
			if value == "" {
				return errors.New("empty origin map")
			}
		default:
			return errors.New("unknown relay seam")
		}
	}
	return nil
}
func seamRoots(c *relaywire.Config) (*x509.CertPool, error) {
	value := seamValues(c)["tls-root"]
	if value == "" {
		return nil, nil
	}
	p := x509.NewCertPool()
	if !p.AppendCertsFromPEM([]byte(value)) {
		return nil, errors.New("invalid relay root PEM")
	}
	return p, nil
}
func seamStop(c *relaywire.Config, n int) bool { return seamValues(c)["relay-stop"] == strconv.Itoa(n) }
