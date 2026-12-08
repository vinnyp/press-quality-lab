package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// Hold the control body after the pipe writer finishes, before run can install
// the window. The controller releases it only once open waits for its reply.
type heldOpenReader struct {
	io.Reader
	held    chan struct{}
	release chan struct{}
}

func (r *heldOpenReader) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	if bytes.Contains(b[:n], []byte(`"type":"open"`)) {
		close(r.held)
		<-r.release
	}
	return n, err
}
func TestOpenWaitsForDelayedInstallation(t *testing.T) {
	held, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	p := startPipeInput(t, pipeConfig("http://127.0.0.1:1"), func(r io.Reader) io.Reader { return &heldOpenReader{r, held, release} })
	ready, ok := p.next(t).(*relaywire.Ready)
	if !ok {
		t.Fatal("ready")
	}
	waiting, returned := make(chan struct{}), make(chan struct{})
	p.waitingOpen = func() { close(waiting) }
	go func() { p.open(t, &relaywire.Open{Invocation: "one", Segment: "0123456789abcdef"}); close(returned) }()
	awaitValue(t, held)
	select {
	case <-returned:
		// The broken helper permits the HTTP request while installation is held.
	case <-waiting:
		unblock()
		awaitValue(t, returned)
	}
	response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/0123456789abcdef0123456789abcdef/0123456789abcdef/items", ready.Port))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(io.Discard, response.Body); err != nil {
		t.Error(err)
	}
	if err = response.Body.Close(); err != nil {
		t.Error(err)
	}
	if response.StatusCode != 503 {
		t.Fatalf("status %d before delayed window installation", response.StatusCode)
	}
}
