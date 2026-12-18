// Package gateway owns the parent-side helper listener and launch handshake.
package gateway

import (
	"crypto/subtle"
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

	// OnReconnect reports a second helper of this trial before its socket is
	// closed. The listener still owns the socket and waits for the callback.
	// Nil reports nothing.
	OnReconnect func(net.Conn)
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

// Listen creates a private per-run directory beneath parent (empty uses /tmp to fit Unix socket limits).
func Listen(parent string, config Config) (*Listener, error) {
	if config.Token == "" {
		return nil, errors.New("gateway token required")
	}
	if config.AcceptTimeout <= 0 || config.HelloTimeout <= 0 || config.FrameBytes == 0 {
		return nil, errors.New("gateway bounds must be positive")
	}
	if parent == "" {
		parent = "/tmp"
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

// Accept waits for one connection and hello within the acceptance bound.
// Refused connections are closed; a stale trial never changes the current trial.
func (l *Listener) Accept() (net.Conn, error) {
	return l.accept(time.Now().Add(l.config.AcceptTimeout))
}

// AcceptUntil refuses bad hellos until the single step deadline. A zero deadline
// keeps accepting for the remaining trial. Refusals are diagnostic only.
func (l *Listener) AcceptUntil(deadline time.Time, refused func(error)) (net.Conn, error) {
	for {
		c, err := l.accept(deadline)
		if err == nil {
			return c, nil
		}
		var launch *LaunchError
		if !errors.As(err, &launch) || launch.Step == "accept" {
			return nil, err
		}
		if refused != nil {
			refused(err)
		}
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			return nil, err
		}
	}
}

func (l *Listener) accept(deadline time.Time) (net.Conn, error) {
	if err := l.listener.SetDeadline(deadline); err != nil {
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
	helloDeadline := time.Now().Add(l.config.HelloTimeout)
	if !deadline.IsZero() && deadline.Before(helloDeadline) {
		helloDeadline = deadline
	}
	if err := c.SetReadDeadline(helloDeadline); err != nil {
		return refuse("hello", err)
	}
	h, err := gatewaywire.ReadHello(c, l.config.FrameBytes)
	if err != nil {
		return refuse("hello", err)
	}
	if subtle.ConstantTimeCompare([]byte(h.Token), []byte(l.config.Token)) != 1 {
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
		if l.config.OnReconnect != nil {
			l.config.OnReconnect(c)
		}
		if err := c.Close(); err != nil {
			return nil, errors.Join(&HarnessError{}, err)
		}
		return nil, &HarnessError{}
	}
	l.connected = true
	finish("connected")
	return c, nil
}
