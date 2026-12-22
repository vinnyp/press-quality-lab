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
	buffer        [32 << 10]byte
	line          []byte
	lineBytes     int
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
	n, err := r.file.Read(r.buffer[:])
	if n > 0 {
		r.consume(r.buffer[:n])
	}
	return n, err
}
func (r *claudeReader) consume(data []byte) {
	if r.options.Chunk != nil {
		r.options.Chunk(r.channel, bytes.Clone(data))
	}
	if r.channel == "stderr" {
		n := min(len(data), r.options.StderrLimit-len(r.kept))
		r.kept = append(r.kept, data[:n]...)
	}
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		n := len(data)
		if i >= 0 {
			n = i + 1
		}
		part := data[:n]
		if r.channel == "stdout" {
			r.line = append(r.line, part[:min(len(part), r.options.LineLimit-len(r.line))]...)
		}
		r.lineBytes += n
		// A complete retained line is scanned whole. Otherwise only the new
		// bytes and the bounded suffix of the previous read are needed.
		if i >= 0 && r.channel == "stdout" && r.lineBytes == len(r.line) {
			r.scan(r.line)
		} else if i >= 0 && r.lineBytes == n {
			r.scan(part)
		} else {
			window := make([]byte, 0, len(r.pending)+n)
			window = append(window, r.pending...)
			window = append(window, part...)
			r.scan(window)
		}
		if i >= 0 {
			r.deliver()
		} else {
			if r.channel == "stdout" && r.options.Partial != nil {
				r.options.Partial(r.lineBytes)
			}
			if r.pending == nil {
				r.pending = make([]byte, 0, r.options.ScanOverlap)
			}
			if n >= r.options.ScanOverlap {
				r.pending = append(r.pending[:0], part[n-r.options.ScanOverlap:]...)
			} else {
				keep := min(len(r.pending), r.options.ScanOverlap-n)
				copy(r.pending, r.pending[len(r.pending)-keep:])
				r.pending = append(r.pending[:keep], part...)
			}
		}
		data = data[n:]
	}
}

func (r *claudeReader) deliver() {
	if r.channel == "stdout" && r.options.Line != nil {
		r.options.Line(bytes.Clone(r.line), r.lineBytes)
	}
	r.line = r.line[:0]
	r.pending = r.pending[:0]
	r.lineBytes = 0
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
		bound := r.options.PartialEnding
		if bound <= 0 {
			bound = 10 * time.Millisecond
		}
		drainEnd := time.Now().Add(bound)
		var err error
		for {
			_, err = r.read(until)
			if ack == nil || !time.Now().Before(drainEnd) {
				break
			}
			if errors.Is(err, os.ErrDeadlineExceeded) && r.channel == "stdout" && r.lineBytes > 0 {
				// A call can arrive between two writes of the same line.
				// Give its ending a short fixed bound before forwarding.
				until = minTime(drainEnd, time.Now().Add(time.Millisecond))
				continue
			}
			if err != nil {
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
			// A post-reap drain deadline means an escaped child held the pipe;
			// that is Claude Code behaviour, not an engine reader fault.
		} else if err == nil {
			continue
		} else if !errors.Is(err, io.EOF) {
			r.err = errors.Join(r.err, err)
		}
		if r.lineBytes > 0 {
			r.deliver()
		}
		return
	}
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
