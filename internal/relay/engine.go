package relay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

// Identity makes QL10's credential-free request directly through this transport.
// Plain HTTP accepts only a literal loopback origin, never a resolving hostname.
func (h *Handler) Identity(ctx context.Context, id string) error {
	if !literalHTTP(h.origin) {
		return errors.New("identity requires a literal loopback HTTP origin")
	}
	ctx, cancel := context.WithTimeout(ctx, h.cfg.Whole)
	defer cancel()
	h.mu.Lock()
	h.calls++
	over := h.calls > h.cfg.RequestLimit
	h.mu.Unlock()
	if over {
		return errors.Join(errors.New("recording_bound"), h.sink.Fault(id, "recording_bound"))
	}
	start := time.Since(h.epoch)
	opened := false
	e := Exchange{Invocation: id, Ordinal: 1, Start: start, Closed: "completed", Class: "remote-failed", Request: Request{Method: "GET", Target: "/.well-known/pql-fake-api-identity", Headers: make(http.Header)}}
	defer func() {
		e.End = time.Since(h.epoch)
		if !opened {
			h.report(h.sink.Interval(id, 1, true, e.End))
		}
		h.report(h.sink.Exchange(e))
		h.report(h.sink.Interval(id, 1, false, e.End))
	}()
	if err := h.paceExchange(ctx, &e); err != nil {
		h.closeFailure(&e, ctx, ctx, ctx, err)
		return err
	}
	if err := h.sink.Interval(id, 1, true, time.Since(h.epoch)); err != nil {
		h.finishUpstream()
		return err
	}
	opened = true
	released := false
	defer func() {
		if !released {
			h.finishUpstream()
		}
	}()
	u := *h.origin
	u.Path = "/.well-known/pql-fake-api-identity"
	r, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return errors.New("cannot build identity request")
	}
	response, err := h.transport.RoundTrip(r)
	if err != nil {
		e.TransportCause = transportCause(err)
		h.closeFailure(&e, ctx, ctx, ctx, err)
		return errors.New("fake API identity request failed")
	}
	defer func() { h.report(response.Body.Close()) }()
	if responseHeaderSize(response) > HeaderLimit {
		e.Closed, e.Cause = "bound", "exchange_bound"
		return errors.New("fake API identity header bound")
	}
	b, cut, err := readLimited(ctx, response.Body, h.cfg.BodyLimit)
	h.finishUpstream()
	released = true
	e.Response = &Response{Status: response.StatusCode, Headers: response.Header.Clone(), Body: b, WireBody: b, BodyBytes: int64(len(b))}
	e.Class = Classify(ClassInput{Status: response.StatusCode})
	if cut || err != nil {
		e.Closed = "bound"
		e.Cause = "exchange_bound"
		e.Response.Body = nil
		e.Response.WireBody = nil
		return errors.New("fake API identity body bound")
	}
	if response.StatusCode != 200 || !bytes.Equal(b, []byte("pql-fake-api-identity-1")) {
		return errors.New("fake API identity mismatch")
	}
	h.mu.Lock()
	h.identified = true
	h.mu.Unlock()
	return h.Err()
}

// EngineRequest runs an enumeration through the same vetting and observation path.
// The caller opens its engine segment first and closes it at the normal barrier.
func (h *Handler) EngineRequest(ctx context.Context, seg string, r Request) error {
	return h.EngineRequestStarted(ctx, seg, r, nil)
}

// EngineRequestStarted signals admission before a control-pipe Close can overtake it.
func (h *Handler) EngineRequestStarted(ctx context.Context, seg string, r Request, started func()) (result error) {
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				result = errors.New("engine exchange aborted")
			} else {
				panic(p)
			}
		}
	}()
	target := "http://" + h.cfg.Address + "/" + h.cfg.Prefix + "/" + seg + "/" + r.Target
	req, err := http.NewRequestWithContext(ctx, r.Method, target, bytes.NewReader(r.Body))
	if err != nil {
		if started != nil {
			started()
		}
		return errors.New("invalid engine request")
	}
	req.RequestURI = req.URL.RequestURI()
	req.URL.Scheme, req.URL.Host = "", ""
	req.Header = r.Headers.Clone()
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	h.serveHTTP(discardResponse{header: make(http.Header)}, req, started)
	return h.Err()
}

type discardResponse struct{ header http.Header }

func (w discardResponse) Header() http.Header       { return w.header }
func (discardResponse) WriteHeader(int)             {}
func (discardResponse) Write(p []byte) (int, error) { return io.Discard.Write(p) }
