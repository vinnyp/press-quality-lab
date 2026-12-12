// Package gateway owns the parent-side helper listener and launch handshake.
package gateway

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
)

// Config supplies identity and independent bounds; the caller owns policy.
type Config struct {
	Token, BuildID              string
	Version, FrameBytes         uint32
	AcceptTimeout, HelloTimeout time.Duration
}

// LaunchError identifies the launch step or identity field that failed.
type LaunchError struct {
	Step string
	Err  error
}

func (e *LaunchError) Error() string { return "gateway launch " + e.Step + ": " + e.Err.Error() }
func (e *LaunchError) Unwrap() error { return e.Err }

// HarnessError reports a helper restarting after its trial already connected.
type HarnessError struct{}

func (*HarnessError) Error() string { return "gateway helper reconnected" }

// Connection records acceptance order and the handshake outcome, never the token.
type Connection struct {
	Order        uint64
	ConnectionID string
	Outcome      string
}

// Listener serializes Accept calls. Journal may be read concurrently.
// The caller owns returned connections and must close them.
type Listener struct {
	listener  *net.UnixListener
	directory string
	config    Config
	mu        sync.Mutex
	journal   []Connection
	connected bool
}

// Listen creates a private per-run directory beneath parent (empty uses the OS default).
func Listen(parent string, config Config) (*Listener, error) {
	if config.Token == "" {
		return nil, errors.New("gateway token required")
	}
	if config.AcceptTimeout <= 0 || config.HelloTimeout <= 0 || config.FrameBytes == 0 {
		return nil, errors.New("gateway bounds must be positive")
	}
	dir, err := os.MkdirTemp(parent, "pql-gateway-")
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, errors.Join(err, os.Remove(dir))
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "helper.sock"), Net: "unix"})
	if err != nil {
		return nil, errors.Join(err, os.Remove(dir))
	}
	return &Listener{listener: l, directory: dir, config: config}, nil
}
func (l *Listener) Path() string      { return l.listener.Addr().String() }
func (l *Listener) Directory() string { return l.directory }

// Close removes only the listener and its own directory; accepted sockets belong to the caller.
func (l *Listener) Close() error { return errors.Join(l.listener.Close(), os.Remove(l.directory)) }

// Journal returns a snapshot in arrival order.
func (l *Listener) Journal() []Connection {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Connection(nil), l.journal...)
}

// Accept waits separately for connection arrival and hello. Refused connections
// are closed; a stale trial never changes whether the current trial connected.
func (l *Listener) Accept() (net.Conn, error) {
	if err := l.listener.SetDeadline(time.Now().Add(l.config.AcceptTimeout)); err != nil {
		return nil, &LaunchError{"accept", err}
	}
	c, err := l.listener.AcceptUnix()
	if err != nil {
		return nil, &LaunchError{"accept", err}
	}
	l.mu.Lock()
	order := uint64(len(l.journal)) + 1
	l.journal = append(l.journal, Connection{order, fmt.Sprintf("connection_%d", order), "pending"})
	l.mu.Unlock()
	finish := func(outcome string) { l.mu.Lock(); l.journal[order-1].Outcome = outcome; l.mu.Unlock() }
	refuse := func(step string, err error) (net.Conn, error) {
		finish("refused_" + step)
		return nil, &LaunchError{step, errors.Join(err, c.Close())}
	}
	if err := c.SetReadDeadline(time.Now().Add(l.config.HelloTimeout)); err != nil {
		return refuse("hello", err)
	}
	h, err := gatewaywire.ReadHello(c, l.config.FrameBytes)
	if err != nil {
		return refuse("hello", err)
	}
	if h.Token != l.config.Token {
		return refuse("token", errors.New("trial token mismatch"))
	}
	if h.BuildID != l.config.BuildID {
		return refuse("build", errors.New("helper build mismatch"))
	}
	if h.Version != l.config.Version {
		return refuse("version", errors.New("helper protocol mismatch"))
	}
	if err := c.SetReadDeadline(time.Time{}); err != nil {
		return refuse("hello", err)
	}
	if l.connected {
		finish("reconnect")
		if err := c.Close(); err != nil {
			return nil, errors.Join(&HarnessError{}, err)
		}
		return nil, &HarnessError{}
	}
	l.connected = true
	finish("connected")
	return c, nil
}
