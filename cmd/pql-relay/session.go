package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

type session struct {
	mu          sync.Mutex
	waitingMu   sync.Mutex
	playbackIDs sync.Map
	writer      *relaywire.Writer
	waiting     map[string]chan *relaywire.Playback
	serial      uint64
	dropped     uint64
	ctx         context.Context
}

func (s *session) send(f relaywire.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writer.Write(f)
}
func (s *session) Exchange(e relay.Exchange) error { return s.exchange(e, false) }
func (s *session) exchange(e relay.Exchange, degraded bool) error {
	req, err := json.Marshal(e.Request)
	if err != nil {
		return err
	}
	response, err := json.Marshal(e.Response)
	if err != nil {
		return err
	}
	timing, err := json.Marshal(struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
		Own   int64 `json:"own"`
	}{int64(e.Start), int64(e.End), int64(e.Own)})
	if err != nil {
		return err
	}
	replayID := ""
	if id, ok := s.playbackIDs.Load(e.Response); ok {
		var valid bool
		replayID, valid = id.(string)
		if !valid {
			replayID = ""
		}
		if !degraded {
			defer s.playbackIDs.Delete(e.Response)
		}
	}
	attribution, err := json.Marshal(struct {
		ReplayMatch               string        `json:"replay_match,omitempty"`
		RawHeaders                []byte        `json:"raw_headers,omitempty"`
		Credentials               []relay.State `json:"credentials"`
		TransportCause            string        `json:"transport_cause"`
		Closed                    string        `json:"closed"`
		Cause                     string        `json:"cause"`
		RequestTruncated          bool          `json:"request_truncated"`
		MaskingUnconfirmed        bool          `json:"masking_unconfirmed"`
		RequestMaskingUnconfirmed bool          `json:"request_masking_unconfirmed"`
		OriginalLocation          string        `json:"original_location"`
		RewrittenLocation         string        `json:"rewritten_location"`
	}{replayID, e.RawHeaders, e.Credentials, e.TransportCause, e.Closed, e.Cause, e.RequestTruncated, e.MaskingUnconfirmed, e.RequestMaskingUnconfirmed, e.OriginalLocation, e.RewrittenLocation})
	if err != nil {
		return err
	}
	err = s.send(&relaywire.Exchange{Canary: e.Canary, Invocation: e.Invocation, Position: e.Ordinal, Class: e.Class, Request: req, Response: response, Timing: timing, Attribution: attribution})
	if errors.Is(err, relaywire.ErrFrameBound) && !degraded {
		e.Closed, e.Cause = "bound", "exchange_bound"
		e.RequestTruncated = true
		e.RawHeaders = nil
		e.Request = relay.Request{Method: e.Request.Method}
		e.OriginalLocation, e.RewrittenLocation, e.TransportCause = "", "", ""
		if e.Response != nil {
			e.Response.Body = nil
			e.Response.WireBody = nil
			e.Response.Headers = nil
		}
		return s.exchange(e, true)
	}
	return err
}
func (s *session) Refusal(r relay.Refusal) error { return s.refusal(r, false) }
func (s *session) refusal(r relay.Refusal, degraded bool) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	err = s.send(&relaywire.Refusal{Record: b})
	if errors.Is(err, relaywire.ErrFrameBound) && !degraded {
		r.RequestTruncated, r.HeadersTruncated, r.Truncated = true, true, true
		r.Request = relay.Request{Method: r.Request.Method}
		r.RawHeaders = nil
		return s.refusal(r, true)
	}
	return err
}
func (s *session) Interval(id string, n int64, open bool, offset time.Duration) error {
	if open {
		return s.send(&relaywire.ExchangeOpen{Invocation: id, Position: n, OffsetNanoseconds: int64(offset)})
	}
	return s.send(&relaywire.ExchangeClose{Invocation: id, Position: n, OffsetNanoseconds: int64(offset)})
}
func (s *session) Fault(id, cause string) error {
	return s.send(&relaywire.Fault{Invocation: id, Cause: cause})
}
func (s *session) Match(ctx context.Context, id string, r relay.Request, states []relay.State) (*relay.Response, error) {
	data, err := json.Marshal(struct {
		Request     relay.Request `json:"request"`
		Credentials []relay.State `json:"credentials"`
	}{r, states})
	if err != nil {
		return nil, err
	}
	s.waitingMu.Lock()
	s.serial++
	name := fmt.Sprint(s.serial)
	ch := make(chan *relaywire.Playback, 1)
	s.waiting[name] = ch
	s.waitingMu.Unlock()
	defer func() { s.waitingMu.Lock(); delete(s.waiting, name); s.waitingMu.Unlock() }()
	if err := s.send(&relaywire.Match{ID: name, Invocation: id, Request: data}); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	case frame := <-ch:
		if frame.Unmatched {
			return nil, nil
		}
		var response relay.Response
		if err := json.Unmarshal(frame.Response, &response); err != nil {
			return nil, err
		}
		response.WireBody = response.Body
		s.playbackIDs.Store(&response, name)
		return &response, nil
	}
}
func (s *session) playback(p *relaywire.Playback) error {
	s.waitingMu.Lock()
	defer s.waitingMu.Unlock()
	ch := s.waiting[p.ID]
	if ch == nil {
		s.dropped++
		return nil
	}
	select {
	case ch <- p:
		return nil
	default:
		s.dropped++
		return nil
	}
}

func (s *session) OwnInterval(id string, n int64, open bool, offset time.Duration) error {
	if open {
		return s.send(&relaywire.ExchangeOpen{Invocation: id, Position: n, Own: true, OffsetNanoseconds: int64(offset)})
	}
	return s.send(&relaywire.ExchangeClose{Invocation: id, Position: n, Own: true, OffsetNanoseconds: int64(offset)})
}

func (s *session) Call(id string) error { return s.send(&relaywire.Call{Invocation: id}) }
