package relay

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sort"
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
func refusalClass(status int) string {
	if status == 431 {
		return "injected"
	}
	return ""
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
	header            []byte
	complete, counted bool
	handler           *Handler
}

func (c *headerConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.complete && !c.counted {
		for _, b := range p[:n] {
			c.header = append(c.header, b)
			if len(c.header) > 1<<20 {
				c.counted = true
				c.handler.mu.Lock()
				c.handler.unreadable++
				c.handler.mu.Unlock()
				return 0, errUnreadableHeader
			}
			if bytes.HasSuffix(c.header, []byte("\r\n\r\n")) {
				c.complete = true
				break
			}
		}
	}
	return n, err
}
func (c *headerConn) reset() { c.mu.Lock(); defer c.mu.Unlock(); c.header = nil; c.complete = false }
func rawHeader(r *http.Request) []byte {
	c, ok := r.Context().Value(headerKey{}).(*headerConn)
	if !ok {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return bytes.Clone(c.header)
}

var errUnreadableHeader = errors.New("request header exceeds one MiB")

func limitedHeader(raw []byte) []byte {
	if len(raw) > HeaderLimit {
		return raw[:HeaderLimit]
	}
	return raw
}
