package relay

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// HeaderLimit includes the request/status line and the terminating empty line.
const HeaderLimit = 64 << 10

func headerSize(h http.Header) int {
	n := 2
	for k, vs := range h {
		for _, v := range vs {
			n += len(k) + len(v) + 4
		}
	}
	return n
}
func requestHeaderSize(r *http.Request) int {
	if raw := rawHeader(r); raw != nil {
		return len(raw)
	}
	return len(r.Method) + len(r.RequestURI) + len(r.Proto) + 4 + len("Host: \r\n") + len(r.Host) + headerSize(r.Header)
}
func responseHeaderSize(r *http.Response) int {
	status := r.Status
	if status == "" {
		status = fmt.Sprintf("%d %s", r.StatusCode, http.StatusText(r.StatusCode))
	}
	proto := r.Proto
	if proto == "" {
		proto = "HTTP/1.1"
	}
	return len(proto) + len(status) + 3 + headerSize(r.Header)
}
func boundedHeaders(h http.Header, limit int) http.Header {
	out := make(http.Header)
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range h[k] {
			remaining := limit - len(k) - 4
			if remaining <= 0 {
				return out
			}
			if len(v) > remaining {
				v = v[:remaining]
			}
			out.Add(k, v)
			limit -= len(k) + len(v) + 4
		}
	}
	return out
}

// UnreadableHeaders counts requests too large for the HTTP parser's 1 MiB cap.
func (h *Handler) UnreadableHeaders() uint64 { h.mu.Lock(); defer h.mu.Unlock(); return h.unreadable }

// HeaderListener preserves header bytes before net/http normalizes them and
// counts requests its parser cannot read within one MiB.
func (h *Handler) HeaderListener(listener net.Listener) net.Listener {
	return &headerListener{Listener: listener, handler: h}
}

type headerListener struct {
	net.Listener
	handler *Handler
}

func (l *headerListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &headerConn{Conn: c, handler: l.handler}, nil
}

type headerKey struct{}
type headerConn struct {
	net.Conn
	mu                sync.Mutex
	readMu            sync.Mutex
	nextHeader        []byte
	header            []byte
	complete, counted bool
	pending           []byte
	bodyRemaining     int64
	chunkLine         []byte
	chunkRemaining    int64
	chunkPhase        int
	handler           *Handler
}

// Never give net/http bytes beyond the current header or fixed-length body.
// Its buffered reader can otherwise consume a pipelined request before Idle.
func (c *headerConn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	c.mu.Lock()
	complete, remaining := c.complete, c.bodyRemaining
	c.mu.Unlock()
	if complete {
		if remaining > 0 && int64(len(p)) > remaining {
			p = p[:remaining]
		}
		if remaining <= 0 && len(p) > 1 {
			p = p[:1]
		}
		n, err := c.read(p)
		c.mu.Lock()
		if remaining > 0 {
			c.bodyRemaining -= int64(n)
		}
		if remaining < 0 {
			for _, b := range p[:n] {
				c.chunkByte(b)
			}
		}
		if remaining == 0 {
			if c.complete {
				c.nextHeader = append(c.nextHeader, p[:n]...)
			} else {
				c.header = append(c.header, p[:n]...)
			}
		}
		c.mu.Unlock()
		return n, err
	}
	// Read individual bytes from our buffered reader to stop exactly at the
	// header terminator without giving net/http any pipelined body bytes.
	n := 0
	for n < len(p) {
		var one [1]byte
		count, err := c.read(one[:])
		if count == 0 {
			return n, err
		}
		b := one[0]
		c.mu.Lock()
		c.header = append(c.header, b)
		// net/http ignores leading CR and LF between requests. They are not
		// part of this request's header section or its terminator.
		c.header = bytes.TrimLeft(c.header, "\r\n")
		if len(c.header) > 1<<20 {
			if !c.counted {
				c.counted = true
				c.handler.mu.Lock()
				c.handler.unreadable++
				c.handler.mu.Unlock()
			}
			c.mu.Unlock()
			return n, &net.OpError{Op: "read", Net: "tcp", Err: io.ErrUnexpectedEOF}
		}
		p[n] = b
		n++
		if bytes.HasSuffix(c.header, []byte("\n\r\n")) || bytes.HasSuffix(c.header, []byte("\n\n")) {
			c.complete = true
			c.mu.Unlock()
			return n, nil
		}
		c.mu.Unlock()
	}
	return n, nil
}
func (c *headerConn) read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, io.EOF
	}
	if len(c.pending) == 0 {
		var buf [4096]byte
		n, err := c.Conn.Read(buf[:])
		if n == 0 {
			return 0, err
		}
		c.pending = append(c.pending[:0], buf[:n]...)
	}
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}
func (c *headerConn) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.header = c.nextHeader
	c.nextHeader = nil
	c.complete = false
	c.bodyRemaining = 0
	c.chunkPhase = 0
	c.chunkLine = nil
	c.chunkRemaining = 0
}
func setHeaderBody(r *http.Request) {
	if c, ok := r.Context().Value(headerKey{}).(*headerConn); ok {
		c.mu.Lock()
		c.bodyRemaining = r.ContentLength
		c.mu.Unlock()
	}
}

// Track chunk boundaries only to stop read-ahead; net/http validates syntax.
func (c *headerConn) chunkByte(b byte) {
	if c.chunkPhase == 1 {
		c.chunkRemaining--
		if c.chunkRemaining == 0 {
			c.chunkPhase = 2
		}
		return
	}
	c.chunkLine = append(c.chunkLine, b)
	if b != '\n' {
		return
	}
	line := strings.TrimSpace(string(c.chunkLine))
	c.chunkLine = nil
	switch c.chunkPhase {
	case 0:
		size, _, _ := strings.Cut(line, ";")
		n, err := strconv.ParseInt(size, 16, 64)
		if err != nil {
			return
		}
		if n == 0 {
			c.chunkPhase = 3
		} else {
			c.chunkRemaining = n
			c.chunkPhase = 1
		}
	case 2:
		c.chunkPhase = 0
	case 3:
		if line == "" {
			c.bodyRemaining = 0
		}
	}
}
func rawHeader(r *http.Request) []byte {
	c, ok := r.Context().Value(headerKey{}).(*headerConn)
	if !ok {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return bytes.Clone(c.header)
}

func limitedHeader(raw []byte) []byte {
	if len(raw) > HeaderLimit {
		return raw[:HeaderLimit]
	}
	return raw
}
