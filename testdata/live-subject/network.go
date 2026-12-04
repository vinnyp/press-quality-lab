package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// Check the address at the dial boundary, including followed redirects.
// No proxy or name resolution may turn a synthetic request into remote traffic.
func loopbackDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("loopback dial required")
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	return d.DialContext(ctx, network, address)
}

var loopbackTransport = &http.Transport{DialContext: loopbackDial}
