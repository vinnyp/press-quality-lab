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
	mu      sync.Mutex
	writer  *relaywire.Writer
	waiting map[string]chan *relaywire.Playback
	serial  uint64
	ctx     context.Context
}

func (s *session) send(f relaywire.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writer.Write(f)
}
func (s *session) Exchange(e relay.Exchange) error {
	req, err := json.Marshal(e.Request)
	if err != nil {
		return err
	}
	response, err := json.Marshal(e.Response)
	if err != nil {
		return err
	}
	timing, err := json.Marshal(struct{ Start, End int64 }{int64(e.Start), int64(e.End)})
	if err != nil {
		return err
	}
	attribution, err := json.Marshal(struct {
		Credentials        []relay.State `json:"credentials"`
		Closed             string        `json:"closed"`
		Cause              string        `json:"cause"`
		MaskingUnconfirmed bool          `json:"masking_unconfirmed"`
		OriginalLocation   string        `json:"original_location"`
		RewrittenLocation  string        `json:"rewritten_location"`
	}{e.Credentials, e.Closed, e.Cause, e.MaskingUnconfirmed, e.OriginalLocation, e.RewrittenLocation})
	if err != nil {
		return err
	}
	return s.send(&relaywire.Exchange{Invocation: e.Invocation, Position: e.Ordinal, Class: e.Class, Request: req, Response: response, Timing: timing, Attribution: attribution})
}
func (s *session) Refusal(r relay.Refusal) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return s.send(&relaywire.Refusal{Record: b})
}
func (s *session) Interval(id string, n int64, open bool, offset time.Duration) error {
	if open {
		return s.send(&relaywire.ExchangeOpen{Invocation: id, Position: n, OffsetNanoseconds: int64(offset)})
	}
	return s.send(&relaywire.ExchangeClose{Invocation: id, Position: n, OffsetNanoseconds: int64(offset)})
}
func (s *session) Fault(_, cause string) error { return s.send(&relaywire.Fault{Cause: cause}) }
func (s *session) Match(ctx context.Context, id string, r relay.Request, states []relay.State) (*relay.Response, error) {
	data, err := json.Marshal(struct {
		Request     relay.Request `json:"request"`
		Credentials []relay.State `json:"credentials"`
	}{r, states})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.serial++
	name := fmt.Sprint(s.serial)
	ch := make(chan *relaywire.Playback, 1)
	s.waiting[name] = ch
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.waiting, name); s.mu.Unlock() }()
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
		return &response, nil
	}
}
func (s *session) playback(p *relaywire.Playback) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := s.waiting[p.ID]
	if ch == nil {
		return errors.New("playback has no pending match")
	}
	select {
	case ch <- p:
		return nil
	default:
		return errors.New("duplicate playback")
	}
}
