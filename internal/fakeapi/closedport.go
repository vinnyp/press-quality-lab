package fakeapi

import (
	"errors"
	"io"
	"net"
	"testing"
)

// ClosedURL closes a loopback listener while retaining an established connection
// on its port until cleanup. This keeps ephemeral client allocation from reusing
// the port (and self-connecting), while new dials have no listener to answer them.
// A merely bound, never-listening socket drops SYNs on macOS rather than refusing.
func ClosedURL(t testing.TB) (string, error) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	t.Cleanup(func() { closeSocket(t, listener) })
	address := listener.Addr().String()
	client, err := net.Dial("tcp4", address)
	if err != nil {
		return "", err
	}
	t.Cleanup(func() { closeSocket(t, client) })
	accepted, err := listener.Accept()
	if err != nil {
		return "", err
	}
	t.Cleanup(func() { closeSocket(t, accepted) })
	if err := listener.Close(); err != nil {
		return "", err
	}
	return "http://" + address, nil
}

func closeSocket(t testing.TB, socket io.Closer) {
	t.Helper()
	if err := socket.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Errorf("close socket: %v", err)
	}
}
