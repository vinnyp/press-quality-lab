package unconfined

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRelayCloseFault(t *testing.T) {
	c, sink := startStub(t, "closefault")
	if err := c.Open(relaywire.Open{Invocation: "one"}, RelayRefusalContext{Key: refusalKey}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := c.Close(ctx, relaywire.Close{Invocation: "one"})
	var fault *RelayInvocationFault
	if !errors.As(err, &fault) || fault.Invocation != "one" || fault.Cause != "***********" {
		t.Fatalf("barrier fault: %T %v", err, err)
	}
	if c.Err() != nil {
		t.Fatalf("invocation fault ended relay: %v", c.Err())
	}
	sink.mu.Lock()
	for _, f := range sink.raw {
		if _, ok := f.(*relaywire.Fault); ok {
			t.Error("awaited close also observed fault")
		}
	}
	sink.mu.Unlock()
	c.mu.Lock()
	running := c.running["one"]
	c.mu.Unlock()
	if running {
		t.Fatal("faulted invocation still running")
	}
}

func TestRelayFaultWatcher(t *testing.T) {
	c, _ := startStub(t, "good")
	err := c.Open(relaywire.Open{Invocation: "one", Stimulus: json.RawMessage(`"` + strings.Repeat("x", int(relaywire.FrameLimit(8))) + `"`)}, RelayRefusalContext{Key: refusalKey})
	var fault *RelayFault
	if !errors.As(err, &fault) || len(fault.Running) != 1 || fault.Running[0] != "one" {
		t.Fatalf("oversized open: %T %v", err, err)
	}
	select {
	case <-c.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("fault watcher did not end group")
	}
	requireGroupGone(t, c)
}

func TestRelayStopInputDeadline(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	fd := int(w.Fd())
	if err := syscall.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	block := make([]byte, 4096)
	for {
		_, err := syscall.Write(fd, block)
		if errors.Is(err, syscall.EAGAIN) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	c := &RelayClient{input: w, writer: relaywire.NewWriter(w, 8)}
	if err := c.stopInputMode(true); err != nil {
		t.Fatalf("abort write deadline: %v", err)
	}
}

type relayTimeoutCloseWriter struct {
	file     *os.File
	closeErr error
}

func (w *relayTimeoutCloseWriter) Write(_ []byte) (int, error) {
	w.closeErr = w.file.Close()
	return 0, os.ErrDeadlineExceeded
}
func TestRelayAbortPreservesCloseError(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	writer := &relayTimeoutCloseWriter{file: w}
	c := &RelayClient{input: w, writer: relaywire.NewWriter(writer, 8)}
	err = c.stopInputMode(true)
	if writer.closeErr != nil {
		t.Fatal(writer.closeErr)
	}
	if !errors.Is(err, os.ErrClosed) || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("joined close error lost: %v", err)
	}
}

func TestRelayGracefulStopFinishesWrite(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	fd := int(w.Fd())
	if err := syscall.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	for {
		_, err := syscall.Write(fd, make([]byte, 4096))
		if errors.Is(err, syscall.EAGAIN) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	deadlineSet := make(chan struct{})
	c := &RelayClient{input: w, writer: relaywire.NewWriter(w, 8), stopDeadlineSet: func() { close(deadlineSet) }}
	sent := make(chan error, 1)
	go func() { sent <- c.send(&relaywire.Open{Invocation: "one"}) }()
	deadline := time.Now().Add(time.Second)
	for c.writeMu.TryLock() {
		c.writeMu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("sender did not start")
		}
		time.Sleep(time.Millisecond)
	}
	drained := make(chan error, 1)
	go func() { <-deadlineSet; _, err := io.Copy(io.Discard, r); drained <- err }()
	stopErr := c.stopInput()
	if err := <-sent; err != nil {
		t.Errorf("graceful stop interrupted frame: %v", err)
	}
	if stopErr != nil {
		t.Error(stopErr)
	}
	if err := <-drained; err != nil {
		t.Error(err)
	}
}
