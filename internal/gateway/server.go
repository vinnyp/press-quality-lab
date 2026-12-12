package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"sort"
	"sync"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ServerConfig supplies every trial policy and client-facing fixed text.
type ServerConfig struct {
	FrameBytes                                                      uint32
	ResultBytes                                                     int
	MaxResultSizeChars                                              int
	CallBound                                                       time.Duration
	Forwarded                                                       map[string]int
	RefusalText, SubjectGoneText, PastBoundText, ResultTooLargeText string
	SubjectFaultedText                                              string
	MethodNotFoundText, InvalidRequestText                          string
	ServerInfo                                                      json.RawMessage
	Masker                                                          *livemask.Masker
	Window                                                          func(string) mcp.Window
}

// Call outcomes recorded by the gateway.
const (
	OutcomeForwarded                  = "forwarded"
	OutcomeRefusedOutsideForwardedSet = "refused_outside_forwarded_set"
	OutcomeRefusedAtCap               = "refused_at_cap"
	OutcomePastBound                  = "past_bound"
	OutcomeSubjectGone                = "subject_gone"
	OutcomeSubjectFaulted             = "subject_faulted"
	OutcomeTooLarge                   = "too_large"
)

// CallRecord describes one arrival and its completed observations.
type CallRecord struct {
	Order                       uint64
	ConnectionID, Tool, Outcome string
	Arrived, Finished           time.Time
	SubjectExited               bool
}

type subject interface {
	List() ([]json.RawMessage, mcp.Answer, error)
	Call(string, json.RawMessage, mcp.Budget, mcp.Window) (mcp.Answer, error)
	Close() error
}

// Server owns one subject and a frozen, masked discovery snapshot.
// Serve is called once, after the helper's hello has been accepted.
type Server struct {
	config       ServerConfig
	subject      subject
	tools        json.RawMessage
	instructions json.RawMessage
	canonical    []byte
	counts       map[string]int
	mu           sync.Mutex
	journal      []CallRecord
}

// StartServer starts and lists the subject before a helper can be served.
func StartServer(options mcp.Options, config ServerConfig) (*Server, error) {
	c, opening, err := mcp.Start(options)
	if err != nil {
		if c != nil {
			err = errors.Join(err, c.Close())
		}
		return nil, err
	}
	s, err := prepareServer(c, opening, config)
	if err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return s, nil
}

func prepareServer(c subject, opening mcp.Answer, config ServerConfig) (*Server, error) {
	if config.FrameBytes == 0 || config.ResultBytes <= 0 || config.CallBound <= 0 || config.Masker == nil {
		return nil, errors.New("gateway server bounds and masker required")
	}
	for _, text := range []struct{ name, value string }{
		{"RefusalText", config.RefusalText},
		{"SubjectGoneText", config.SubjectGoneText},
		{"PastBoundText", config.PastBoundText},
		{"ResultTooLargeText", config.ResultTooLargeText},
		{"SubjectFaultedText", config.SubjectFaultedText},
		{"MethodNotFoundText", config.MethodNotFoundText},
		{"InvalidRequestText", config.InvalidRequestText},
	} {
		if text.value == "" {
			return nil, errors.New("gateway server requires " + text.name)
		}
	}
	if opening.Kind != "result" || opening.Faulted || opening.Cut {
		return nil, errors.New("gateway subject initialize failed")
	}
	tools, listing, err := c.List()
	if err != nil {
		return nil, err
	}
	if listing.Kind != "result" || listing.Faulted || listing.Cut {
		return nil, errors.New("gateway subject listing failed")
	}
	s := &Server{config: config, subject: c, counts: map[string]int{}}
	s.config.Forwarded = make(map[string]int, len(config.Forwarded))
	for k, v := range config.Forwarded {
		s.config.Forwarded[k] = v
	}
	var init map[string]json.RawMessage
	if err := json.Unmarshal(opening.Result, &init); err != nil {
		return nil, err
	}
	if raw, ok := init["instructions"]; ok {
		s.instructions, err = s.mask(raw)
		if err != nil {
			return nil, err
		}
	}
	normalized := make([]map[string]json.RawMessage, 0, len(tools))
	names := make(map[string]string, len(tools))
	meta, err := json.Marshal(map[string]int{"anthropic/maxResultSizeChars": config.MaxResultSizeChars})
	if err != nil {
		return nil, err
	}
	for _, raw := range tools {
		var tool map[string]json.RawMessage
		if err := json.Unmarshal(raw, &tool); err != nil {
			return nil, err
		}
		var name string
		if err := json.Unmarshal(tool["name"], &name); err != nil {
			return nil, err
		}
		kept := map[string]json.RawMessage{}
		for _, key := range []string{"name", "description", "inputSchema", "annotations"} {
			if value, ok := tool[key]; ok {
				kept[key], err = s.mask(value)
				if err != nil {
					return nil, err
				}
			}
		}
		kept["_meta"] = meta
		names[string(kept["name"])] = s.config.Masker.Live(name)
		normalized = append(normalized, kept)
	}
	s.tools, err = json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	listed, err := s.respond("setup", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		return nil, err
	}
	if len(listed) > int(config.FrameBytes) {
		return nil, errors.New("gateway tool list exceeds frame bound")
	}
	sort.SliceStable(normalized, func(i, j int) bool {
		return names[string(normalized[i]["name"])] < names[string(normalized[j]["name"])]
	})
	raw, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	value, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: len(raw), Depth: len(raw), NumberChars: len(raw), ExponentDigits: len(raw)}, nil)
	if !ok {
		return nil, errors.New("invalid served tool list")
	}
	s.canonical, err = jcs.Canonical(value)
	return s, err
}

// CanonicalTools returns the sorted RFC 8785 snapshot.
func (s *Server) CanonicalTools() []byte { return append([]byte(nil), s.canonical...) }

// Instructions returns masked subject instructions, if supplied.
func (s *Server) Instructions() json.RawMessage {
	return append(json.RawMessage(nil), s.instructions...)
}
func (s *Server) Close() error { return s.subject.Close() }
func (s *Server) CallJournal() []CallRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]CallRecord(nil), s.journal...)
}

// mask walks decoded strings, keys and numbers so JSON encoding cannot hide a value.
func (s *Server) mask(raw json.RawMessage) (json.RawMessage, error) {
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	var walk func(any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case string:
			return s.config.Masker.Live(x)
		case json.Number:
			if masked := s.config.Masker.Live(string(x)); masked != string(x) {
				return masked
			}
		case []any:
			for i := range x {
				x[i] = walk(x[i])
			}
		case map[string]any:
			out := make(map[string]any, len(x))
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				out[s.config.Masker.Live(k)] = walk(x[k])
			}
			return out
		}
		return v
	}
	return marshalServed(walk(v))
}

// marshalServed preserves markup bytes without the encoder's trailing newline.
func marshalServed(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// Serve consumes framed helper requests in arrival order and never sends requests.
func (s *Server) Serve(connectionID string, stream io.ReadWriter) error {
	for {
		raw, err := gatewaywire.ReadFrame(stream, s.config.FrameBytes)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		response, err := s.respond(connectionID, raw)
		if err != nil {
			return err
		}
		if response != nil {
			if err := gatewaywire.WriteFrame(stream, response, s.config.FrameBytes); err != nil {
				return err
			}
		}
	}
}

func (s *Server) respond(connectionID string, raw []byte) ([]byte, error) {
	var request struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	if request.ID == nil {
		return nil, nil
	}
	var id any
	decoder := json.NewDecoder(bytes.NewReader(request.ID))
	decoder.UseNumber()
	if err := decoder.Decode(&id); err != nil {
		return nil, err
	}
	validID := false
	switch value := id.(type) {
	case string:
		validID = true
	case json.Number:
		_, validID = new(big.Int).SetString(string(value), 10)
	}
	response := map[string]any{"jsonrpc": "2.0", "id": request.ID}
	if !validID || request.JSONRPC != "2.0" {
		response["error"] = map[string]any{"code": -32600, "message": s.config.InvalidRequestText}
		return marshalServed(response)
	}
	var callOrder uint64
	switch request.Method {
	case "initialize":
		result := map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": s.config.ServerInfo}
		if s.instructions != nil {
			result["instructions"] = s.instructions
		}
		response["result"] = result
	case "notifications/initialized", "ping":
		response["result"] = map[string]any{}
	case "tools/list":
		response["result"] = map[string]any{"tools": s.tools}
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		var fields map[string]json.RawMessage
		paramsErr := json.Unmarshal(request.Params, &fields)
		name := bytes.TrimSpace(fields["name"])
		arguments := bytes.TrimSpace(fields["arguments"])
		if err := json.Unmarshal(request.Params, &params); err != nil || paramsErr != nil || fields == nil || len(name) == 0 || name[0] != '"' || (arguments != nil && (len(arguments) == 0 || arguments[0] != '{')) {
			response["error"] = map[string]any{"code": -32602, "message": s.config.InvalidRequestText}
			break
		}
		if params.Arguments == nil {
			params.Arguments = json.RawMessage(`{}`)
		}
		result, rpcError, err := s.call(connectionID, params.Name, params.Arguments, &callOrder)
		if err != nil {
			return nil, err
		}
		if rpcError != nil {
			response["error"] = rpcError
		} else {
			response["result"] = result
		}
	default:
		response["error"] = map[string]any{"code": -32601, "message": s.config.MethodNotFoundText}
	}

	for _, key := range []string{"result", "error"} {
		if value, ok := response[key]; ok {
			raw, err := marshalServed(value)
			if err != nil {
				return nil, err
			}
			masked, err := s.mask(raw)
			if err != nil {
				return nil, err
			}
			response[key] = masked
		}
	}
	raw, err := marshalServed(response)
	if err != nil {
		return nil, err
	}
	if callOrder != 0 && len(raw) > int(s.config.FrameBytes) {
		result, _, err := toolError(s.config.ResultTooLargeText)
		if err != nil {
			return nil, err
		}
		result, err = s.mask(result)
		if err != nil {
			return nil, err
		}
		delete(response, "error")
		response["result"] = result
		s.mu.Lock()
		s.journal[callOrder-1].Outcome = OutcomeTooLarge
		s.mu.Unlock()
		return marshalServed(response)
	}
	return raw, nil
}

func toolError(text string) (json.RawMessage, json.RawMessage, error) {
	raw, err := json.Marshal(map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": text}}})
	return raw, nil, err
}

func (s *Server) call(connectionID, name string, arguments json.RawMessage, order *uint64) (result, rpcError json.RawMessage, err error) {
	record := CallRecord{ConnectionID: connectionID, Tool: s.config.Masker.Live(name), Arrived: time.Now()}
	s.mu.Lock()
	record.Order = uint64(len(s.journal)) + 1
	*order = record.Order
	s.journal = append(s.journal, record)
	s.mu.Unlock()
	defer func() { record.Finished = time.Now(); s.mu.Lock(); s.journal[record.Order-1] = record; s.mu.Unlock() }()
	cap, allowed := s.config.Forwarded[name]
	if !allowed {
		record.Outcome = OutcomeRefusedOutsideForwardedSet
		return toolError(s.config.RefusalText)
	}
	if s.counts[name] >= cap {
		record.Outcome = OutcomeRefusedAtCap
		return toolError(s.config.RefusalText)
	}
	s.counts[name]++
	record.Outcome = OutcomeForwarded
	var window mcp.Window
	if s.config.Window != nil {
		window = s.config.Window(name)
	}
	budget := func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Budget: s.config.CallBound, Deadline: s.config.CallBound, Ceiling: s.config.CallBound, Elapsed: elapsed, OverBudget: elapsed >= s.config.CallBound, AtCeiling: elapsed >= s.config.CallBound}, nil
	}
	answer, err := s.subject.Call(name, arguments, budget, window)
	record.SubjectExited = answer.Timeout || answer.Crashed || answer.ServerEnded
	var text string
	switch {
	case answer.Timeout:
		record.Outcome, text = OutcomePastBound, s.config.PastBoundText
	case answer.ServerEnded || answer.Crashed:
		record.Outcome, text = OutcomeSubjectGone, s.config.SubjectGoneText
	case answer.Cut || len(answer.Result)+len(answer.Error) > s.config.ResultBytes:
		record.Outcome, text = OutcomeTooLarge, s.config.ResultTooLargeText
	case answer.Faulted || (answer.Kind != "result" && answer.Kind != "error_result" && answer.Kind != "rpc_error"):
		record.Outcome, text = OutcomeSubjectFaulted, s.config.SubjectFaultedText
	}
	if err != nil {
		return nil, nil, err
	}
	if text != "" {
		return toolError(text)
	}
	if answer.Kind == "rpc_error" {
		return nil, answer.Error, nil
	}
	return answer.Result, nil, nil
}
