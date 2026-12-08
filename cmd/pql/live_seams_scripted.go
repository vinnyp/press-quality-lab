//go:build scripted

package main

import (
	"encoding/json"
	"fmt"
	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

func addLiveSeamFlag(cmd *cobra.Command, o *commandOptions) {
	cmd.Flags().StringArrayVar(&o.Seams, "seam", nil, "Live test seam name=value")
}
func parseLiveSeams(o commandOptions) (map[string]string, error) {
	m := map[string]string{}
	if len(o.Seams) > 0 && o.Mode != "live" && o.Mode != "replay" {
		return nil, fmt.Errorf("seams require live or replay")
	}
	for _, seam := range o.Seams {
		name, value, ok := strings.Cut(seam, "=")
		if !ok || value == "" {
			return nil, fmt.Errorf("invalid seam")
		}
		switch name {
		case "tls-root", "account-home":
		case "tls-verify-fail":
			if value != "true" {
				return nil, fmt.Errorf("invalid TLS seam")
			}
		case "known-fast":
			if value != "over" {
				return nil, fmt.Errorf("invalid known-fast seam")
			}
		case "relay-stop":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("invalid stop seam")
			}
		case "exchange-bound":
			n, err := strconv.ParseUint(value, 10, 32)
			if err != nil || n == 0 || n > 8<<20 {
				return nil, fmt.Errorf("invalid bound seam")
			}
		case "origin-map":
			origin, address, ok := strings.Cut(value, "=")
			u, err := url.Parse(origin)
			if !ok || err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
				return nil, fmt.Errorf("invalid origin seam")
			}
			ip, err := netip.ParseAddr(u.Hostname())
			if err != nil || !ip.IsLoopback() {
				return nil, fmt.Errorf("origin must be loopback")
			}
			// U12a's corpus runner substitutes the actual listener port; port zero cannot be dialed.
			target, err := netip.ParseAddrPort(address)
			if err != nil || !target.Addr().IsLoopback() || target.Port() == 0 {
				return nil, fmt.Errorf("target must be loopback")
			}
		default:
			return nil, fmt.Errorf("unknown seam")
		}
		m[name] = value
	}
	return m, nil
}
func validateLiveSeams(o commandOptions) error { _, err := parseLiveSeams(o); return err }
func liveAccountHome(o commandOptions) string {
	m, err := parseLiveSeams(o)
	if err != nil {
		return ""
	}
	return m["account-home"]
}

// configureLiveSeams leaves Origin untouched. Only the relay's transport receives
// the mapping; it can never enter a check preimage, plan digest or record origin.
func configureLiveSeams(o commandOptions, c *relaywire.Config) error {
	m, err := parseLiveSeams(o)
	if err != nil {
		return err
	}
	delete(m, "account-home")
	delete(m, "known-fast")
	if path := m["tls-root"]; path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		m["tls-root"] = string(b)
	}
	c.Seams, err = json.Marshal(m)
	return err
}

func liveKnownFastOver(o commandOptions) bool {
	m, err := parseLiveSeams(o)
	return err == nil && m["known-fast"] == "over"
}
