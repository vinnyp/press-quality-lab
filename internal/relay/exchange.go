package relay

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

func literalHTTP(u *url.URL) bool {
	return u.Scheme == "http" && u.Port() != "" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}
func sameOriginHost(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if u.Port() != "" {
			return u.Port()
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}
func (h *Handler) target(relative, query string) url.URL {
	target := *h.origin
	escaped := h.cfg.BasePath
	if relative != "" {
		escaped = strings.TrimSuffix(escaped, "/") + "/" + relative
	}
	decoded, err := url.PathUnescape(escaped)
	if err != nil {
		panic(http.ErrAbortHandler)
	}
	target.Path = decoded
	target.RawPath, target.RawQuery = escaped, query
	return target
}
func (h *Handler) rewriteResponse(e *Exchange, target *url.URL, segment string) {
	if e.Response.Status < 300 || e.Response.Status > 399 {
		return
	}
	e.OriginalLocation = e.Response.Headers.Get("Location")
	if e.OriginalLocation == "" {
		return
	}
	rewritten := h.rewrite(target, segment, e.OriginalLocation)
	if rewritten != e.OriginalLocation {
		e.RewrittenLocation = rewritten
		e.Response.Headers.Set("Location", rewritten)
	}
}
func (h *Handler) learnResponse(r *Response) {
	h.learnBody(r.Body)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, name := range h.cfg.ResponseHeaders {
		for _, v := range r.Headers.Values(name) {
			if v != "" {
				h.derived[v] = true
			}
		}
		if strings.EqualFold(name, "Set-Cookie") {
			for _, cookie := range (&http.Response{Header: r.Headers}).Cookies() {
				if cookie.Value != "" {
					h.derived[cookie.Value] = true
				}
			}
		}
	}
}
func (h *Handler) closeFailure(e *Exchange, ctx, subject, segment context.Context, err error) {
	e.Closed, e.Cause = "failed", "remote_failed"
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || isTimeout(err) || strings.Contains(err.Error(), "response headers exceeded"):
		e.Closed, e.Cause = "bound", "exchange_bound"
	case segment.Err() != nil:
		e.Closed = "cut_by_engine"
	case subject.Err() != nil:
		e.Closed = "abandoned"
	}
}
func transportCause(err error) string {
	// KTD5: the unwrapped cause is useful for TLS/dial attribution; URL errors
	// must never carry a query credential across the pipe.
	var u *url.Error
	if errors.As(err, &u) {
		return transportCause(u.Err)
	}
	return err.Error()
}
