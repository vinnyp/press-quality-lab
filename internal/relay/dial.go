package relay

import (
	"context"
	"errors"
	"net"
	"syscall"
	"time"
)

var loopbackOnly = scriptedLoopback

func controlledDialer(b Bounds) *net.Dialer {
	return &net.Dialer{Timeout: b.Dial, Control: func(_, address string, _ syscall.RawConn) error {
		if !loopbackOnly {
			return nil
		}
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return errors.New("relay test dial requires loopback")
		}
		return nil
	}}
}

type idleConn struct {
	net.Conn
	idle time.Duration
}

func (c *idleConn) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(c.idle)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}
func dialWithIdle(b Bounds) func(context.Context, string, string) (net.Conn, error) {
	d := controlledDialer(b)
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		c, err := d.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		if b.Idle > 0 {
			return &idleConn{Conn: c, idle: b.Idle}, nil
		}
		return c, nil
	}
}

func isTimeout(err error) bool {
	var timeout net.Error
	return errors.As(err, &timeout) && timeout.Timeout()
}
