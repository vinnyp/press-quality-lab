package unconfined

import (
	"bytes"
	"errors"
	"io"
	"os"
	"sync"
	"time"
)

// claudeReader is the sole reader of its pipe. Requests are barriers on that
// reading path, so a drain cannot split or reorder the normal line stream.
type claudeReader struct {
	finished      bool
	file          *os.File
	channel       string
	options       ClaudeOptions
	requests      chan chan struct{}
	done          chan struct{}
	mu            sync.Mutex
	deadline      time.Time
	pending, kept []byte
	err           error
}

func newClaudeReader(f *os.File, channel string, o ClaudeOptions) *claudeReader {
	return &claudeReader{file: f, channel: channel, options: o, requests: make(chan chan struct{}), done: make(chan struct{})}
}
func (r *claudeReader) end(deadline time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.finished {
		return nil
	}
	r.deadline = deadline
	return r.file.SetReadDeadline(deadline)
}
func (r *claudeReader) drain() error {
	ack := make(chan struct{})
	select {
	case r.requests <- ack:
	case <-r.done:
		return r.err
	}
	select {
	case <-ack:
		return nil
	case <-r.done:
		return r.err
	}
}
func (r *claudeReader) read(until time.Time) (int, error) {
	r.mu.Lock()
	if !r.deadline.IsZero() && r.deadline.Before(until) {
		until = r.deadline
	}
	err := r.file.SetReadDeadline(until)
	r.mu.Unlock()
	if err != nil {
		return 0, err
	}
	var buf [32 << 10]byte
	n, err := r.file.Read(buf[:])
	if n > 0 {
		r.consume(buf[:n])
	}
	return n, err
}
func (r *claudeReader) consume(data []byte) {
	if r.channel == "stderr" {
		n := min(len(data), r.options.StderrLimit-len(r.kept))
		r.kept = append(r.kept, data[:n]...)
	}
	r.pending = append(r.pending, data...)
	for {
		i := bytes.IndexByte(r.pending, '\n')
		if i < 0 {
			break
		}
		line := r.pending[:i+1]
		r.scan(line)
		if r.channel == "stdout" && r.options.Line != nil {
			r.options.Line(bytes.Clone(line), len(line))
		}
		r.pending = r.pending[i+1:]
	}
	// Keep the whole incomplete line: the supplied scanner may match an
	// arbitrarily long credential or a transformed spelling of one.
	if len(r.pending) > 0 {
		r.scan(r.pending)
	}
}
func (r *claudeReader) scan(data []byte) {
	if r.options.Scan != nil && r.options.Scan(data) && r.options.Found != nil {
		r.options.Found(r.channel)
	}
}
func (r *claudeReader) run() {
	defer close(r.done)
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.err = errors.Join(r.err, r.file.Close())
		r.finished = true
	}()
	for {
		var ack chan struct{}
		select {
		case ack = <-r.requests:
		default:
		}
		until := time.Now().Add(5 * time.Millisecond)
		if ack != nil {
			until = time.Now().Add(time.Millisecond)
		}
		drainEnd := time.Now().Add(10 * time.Millisecond)
		var err error
		for {
			_, err = r.read(until)
			if ack == nil || err != nil || time.Now().After(drainEnd) {
				break
			}
		}
		if ack != nil {
			close(ack)
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			r.mu.Lock()
			ended := !r.deadline.IsZero() && !time.Now().Before(r.deadline)
			r.mu.Unlock()
			if !ended {
				continue
			}
		} else if err == nil {
			continue
		} else if !errors.Is(err, io.EOF) {
			r.err = errors.Join(r.err, err)
		}
		if len(r.pending) > 0 {
			r.scan(r.pending)
			if r.channel == "stdout" && r.options.Line != nil {
				r.options.Line(bytes.Clone(r.pending), len(r.pending))
			}
		}
		return
	}
}
