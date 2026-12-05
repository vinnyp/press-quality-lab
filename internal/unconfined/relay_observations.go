package unconfined

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// frameFacts adapts only a private timing copy. It never mutates the frame
// handed to the raw sink, and applies budget updates before calling the sink.
func (c *RelayClient) frameFacts(frame relaywire.Frame) error {
	switch f := frame.(type) {
	case *relaywire.ExchangeOpen:
		if f == nil {
			return fmt.Errorf("nil relay interval")
		}
		return c.interval(f.Invocation, f.Position, f.Own, f.OffsetNanoseconds, true)
	case *relaywire.ExchangeClose:
		if f == nil {
			return fmt.Errorf("nil relay interval")
		}
		return c.interval(f.Invocation, f.Position, f.Own, f.OffsetNanoseconds, false)
	case *relaywire.Exchange:
		if f == nil {
			return fmt.Errorf("nil relay exchange")
		}
		copy := *f
		if err := c.exchangeTiming(&copy); err != nil {
			return err
		}
		return c.exchangeFacts(&copy)
	}
	return nil
}

func (c *RelayClient) exchangeTiming(f *relaywire.Exchange) error {
	var timing struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
		Own   int64 `json:"own"`
	}
	if err := json.Unmarshal(f.Timing, &timing); err != nil {
		return err
	}
	if timing.Start < 0 || timing.End < timing.Start || timing.Own < 0 {
		return fmt.Errorf("invalid exchange timing")
	}
	base := int64(c.ready.Sub(c.clock))
	if base < 0 || timing.End > int64(time.Duration(1<<63-1))-base {
		return fmt.Errorf("relay clock overflow")
	}
	timing.Start += base
	timing.End += base
	data, err := json.Marshal(timing)
	if err == nil {
		f.Timing = data
	}
	return err
}
func (c *RelayClient) exchangeFacts(f *relaywire.Exchange) error {
	var response struct {
		Headers map[string][]string `json:"headers"`
	}
	if err := json.Unmarshal(f.Response, &response); err != nil {
		return err
	}
	var timing struct {
		End int64 `json:"end"`
	}
	if err := json.Unmarshal(f.Timing, &timing); err != nil {
		return err
	}
	var retry string
	for name, values := range response.Headers {
		if strings.EqualFold(name, "Retry-After") && len(values) > 0 {
			retry = strings.TrimSpace(values[0])
			break
		}
	}
	var delay time.Duration
	if f.Class == "remote-failed" || f.Class == "injected" {
		if seconds, err := strconv.ParseUint(strings.TrimSpace(retry), 10, 64); err == nil {
			delay = time.Duration(min(seconds, 60)) * time.Second
		} else {
			for _, layout := range []string{time.RFC1123, "Monday, 02-Jan-06 15:04:05 MST", "Mon Jan _2 15:04:05 2006"} {
				if date, err := time.Parse(layout, retry); err == nil {
					delay = max(0, min(time.Minute, date.Sub(c.clock.Add(time.Duration(timing.End)))))
					break
				}
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	facts := c.facts[f.Invocation]
	d := Delay{Start: time.Duration(timing.End), Duration: delay}
	if f.Class == "answered" || f.Class == "remote-failed" || f.Class == "remote-refused" {
		facts.Calls++
		facts.RetryAfter = append(facts.RetryAfter, d)
	}
	if f.Class == "injected" && delay > 0 {
		facts.InjectedRetryAfter = &d
	}
	facts.RemoteFailed = facts.RemoteFailed || f.Class == "remote-failed"
	c.facts[f.Invocation] = facts
	return nil
}
