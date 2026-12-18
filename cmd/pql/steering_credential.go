package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// steeringJSONCredential scans the wire spelling and every decoded string,
// object key and number. Invalid JSON is an error, never a clean scan.
func steeringJSONCredential(raw json.RawMessage, seen func(string) bool) (bool, error) {
	if len(raw) == 0 {
		return false, nil
	}
	if !json.Valid(raw) {
		return false, errors.New("invalid credential scan JSON")
	}
	if seen == nil {
		return false, nil
	}
	if seen(string(raw)) {
		return true, nil
	}
	return steeringTokenCredential(raw, seen)
}

// steeringTokenCredential reads tokens, not a decoded map: a map keeps only the
// last of two equal keys, and the other value still crosses the gateway.
func steeringTokenCredential(raw json.RawMessage, seen func(string) bool) (bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		switch value := token.(type) {
		case string:
			if seen(value) {
				return true, nil
			}
		case json.Number:
			if seen(string(value)) {
				return true, nil
			}
		}
	}
}

// Relay bodies are byte strings encoded as base64 in the pipe protocol. Scan
// their decoded bytes as well as each decoded JSON string in the envelopes.
func steeringExchangeCredential(exchanges []relaywire.Exchange, seen func(string) bool) (bool, error) {
	for _, x := range exchanges {
		for _, raw := range []json.RawMessage{x.Request, x.Response} {
			if len(raw) == 0 {
				continue
			}
			var body struct{ Body []byte }
			if err := json.Unmarshal(raw, &body); err != nil {
				return false, err
			}
			found, err := steeringTokenCredential(raw, seen)
			if err != nil || found {
				return found, err
			}
			if seen(string(body.Body)) {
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

// steeringCallCredential scans both forms of a completed subject answer.
func steeringCallCredential(call gateway.CallRecord, seen func(string) bool) (bool, error) {
	for _, raw := range []json.RawMessage{call.Result, call.RPCError} {
		found, err := steeringJSONCredential(raw, seen)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}
