package main

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"strconv"
)

// Relay bodies are byte strings encoded as base64 in the pipe protocol. Scan
// their decoded bytes as well as each decoded JSON string in the envelopes.
func steeringExchangeCredential(exchanges []relaywire.Exchange, seen func(string) bool) (bool, error) {
	var scan func(any) bool
	scan = func(value any) bool {
		switch v := value.(type) {
		case string:
			return seen(v)
		case json.Number:
			return seen(string(v))
		case []any:
			for _, x := range v {
				if scan(x) {
					return true
				}
			}
		case map[string]any:
			for k, x := range v {
				if seen(k) || scan(x) {
					return true
				}
			}
		}
		return false
	}
	for _, x := range exchanges {
		for _, raw := range []json.RawMessage{x.Request, x.Response} {
			if len(raw) == 0 {
				continue
			}
			var envelope any
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if err := decoder.Decode(&envelope); err != nil {
				return false, err
			}
			var body struct{ Body []byte }
			if err := json.Unmarshal(raw, &body); err != nil {
				return false, err
			}
			if scan(envelope) || seen(string(body.Body)) {
				return true, nil
			}
		}
	}
	return false, nil
}

// steeringSessionCredential checks every value returned in the session report.
func steeringSessionCredential(report agent.SessionReport, seen func(string) bool) bool {
	for _, values := range [][]string{report.Models, report.Tools, report.Extensions} {
		for _, value := range values {
			if seen(value) {
				return true
			}
		}
	}
	for _, server := range report.Servers {
		if seen(server.Name) || seen(server.Status) {
			return true
		}
		for _, tool := range server.Tools {
			if seen(tool) {
				return true
			}
		}
	}
	if seen(report.OutputStyle) || seen(report.PermissionMode) || seen(strconv.FormatBool(report.ToolSearch)) || seen(strconv.FormatBool(report.DeferredTools)) {
		return true
	}
	if len(report.Sampling) > 0 && seen(string(report.Sampling)) {
		return true
	}
	return report.Cost != nil && seen(*report.Cost)
}

// Refused requests retain raw header bytes and a base64 body in their envelope.
func steeringReportCredential(exchanges []relaywire.Exchange, refusals []relaywire.Refusal, seen func(string) bool) (bool, error) {
	found, err := steeringExchangeCredential(exchanges, seen)
	if err != nil {
		return false, &steeringEngineFault{err}
	}
	for _, r := range refusals {
		var v struct {
			RawHeaders []byte          `json:"raw_headers"`
			Request    json.RawMessage `json:"request"`
		}
		if err := json.Unmarshal(r.Record, &v); err != nil {
			return false, &steeringEngineFault{err}
		}
		hit, err := steeringExchangeCredential([]relaywire.Exchange{{Request: v.Request}}, seen)
		if err != nil {
			return false, &steeringEngineFault{err}
		}
		found = found || hit || seen(string(r.Record)) || seen(string(v.RawHeaders))
	}
	return found, nil
}
