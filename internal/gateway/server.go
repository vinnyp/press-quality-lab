package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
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

	// OnArrival runs once for each well-formed tools/call, with its name and
	// arguments as they arrived, before the call is journaled, counted or
	// forwarded. False withholds the call. Nil lets every call go ahead.
	// respond waits for it and does not hold mu.
	OnArrival func(string, json.RawMessage) bool
	// OnComplete runs once for each journaled call, a failed one included, with
	// a copy of its final entry. False keeps the response from the agent. Nil
	// returns every response. respond waits for it and does not hold mu.
	OnComplete func(CallRecord) bool
}

// WithheldError reports a call or response withheld by caller policy.
type WithheldError struct{}

func (*WithheldError) Error() string { return "gateway call withheld" }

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
	Arguments, Result, RPCError json.RawMessage
	Order                       uint64
	ConnectionID, Tool, Outcome string
	Arrived, Finished           time.Time
	SubjectExited               bool
	CredentialSeen              bool
}

type subject interface {
	List() ([]json.RawMessage, mcp.Answer, error)
	Call(string, json.RawMessage, mcp.Budget, mcp.Window) (mcp.Answer, error)
	Close() error
}

// Server owns one subject and a frozen, masked discovery snapshot.
// Serve calls must be serialized, after the helper's hello has been accepted.
type Server struct {
	config       ServerConfig
	subject      subject
	tools        json.RawMessage
	instructions json.RawMessage
	canonical    []byte
	counts       map[string]int
	declared     map[string]bool
	forwarded    int
	subjectGone  bool
	stopping     atomic.Bool
	mu           sync.Mutex
	journal      []CallRecord
	storedOutput [][]byte
}

// StartServer starts and lists the subject before a helper can be served.
func StartServer(options mcp.Options, config ServerConfig) (*Server, error) {
	if err := validateServerConfig(config); err != nil {
		return nil, err
	}
	c, opening, err := mcp.Start(steeringSubjectOptions(options))
	if err != nil {
		if c != nil {
			err = errors.Join(err, c.Close())
		}
		return nil, err
	}
	return prepareStartedServer(c, opening, config)
}

// steeringSubjectOptions makes the subject client read a call's reply up to
// 16 MiB, not QL48's 1 MiB, which steering 1.0 never applies to a reply
// (steering errata E-21).
func steeringSubjectOptions(options mcp.Options) mcp.Options {
	options.ToolReplyBound = mcp.ToolReplyBound
	return options
}

func prepareStartedServer(c subject, opening mcp.Answer, config ServerConfig) (*Server, error) {
	s, err := prepareServer(c, opening, config)
	if err == nil {
		return s, nil
	}
	closeErr := c.Close()
	if !mcp.IsEngineFailure(err) {
		return nil, &SubjectStartError{errors.Join(err, closeErr)}
	}
	return nil, errors.Join(err, closeErr)
}

func prepareServer(c subject, opening mcp.Answer, config ServerConfig) (*Server, error) {
	if err := validateServerConfig(config); err != nil {
		return nil, err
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
	if len(tools) > 128 {
		return nil, errors.New("gateway listing exceeds 128 tools")
	}
	s := &Server{storedOutput: [][]byte{opening.Stdout, listing.Stdout}, config: config, subject: c, counts: map[string]int{}}
	s.config.Forwarded = make(map[string]int, len(config.Forwarded))
	for k, v := range config.Forwarded {
		s.config.Forwarded[k] = v
	}
	var init map[string]json.RawMessage
	if err := json.Unmarshal(opening.Result, &init); err != nil {
		return nil, err
	}
	if raw, ok := init["instructions"]; ok {
		if len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '"' {
			return nil, errors.New("invalid instructions type")
		}
		s.instructions, err = s.mask(raw)
		if err != nil {
			return nil, err
		}
	}
	normalized := make([]map[string]json.RawMessage, 0, len(tools))
	names := make(map[string]bool, len(tools))
	s.declared = names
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
		if err := json.Unmarshal(tool["name"], &name); err != nil || !validToolName(name) {
			return nil, errors.New("invalid tool name")
		}
		if config.Masker.ContainsCredential(name) {
			return nil, errors.New("credential in tool name")
		}
		if names[name] {
			return nil, errors.New("duplicate tool name")
		}
		names[name] = true
		kept := map[string]json.RawMessage{}
		kept["name"], err = marshalServed(name)
		if err != nil {
			return nil, err
		}
		for _, key := range []string{"description", "inputSchema", "annotations"} {
			if value, ok := tool[key]; ok {
				kind := byte('{')
				if key == "description" {
					kind = '"'
				}
				if len(bytes.TrimSpace(value)) == 0 || bytes.TrimSpace(value)[0] != kind {
					return nil, errors.New("invalid " + key + " type")
				}
				if err := s.listingKeys(value); err != nil {
					return nil, err
				}
				kept[key], err = s.maskValues(value, nil, false)
				if err != nil {
					return nil, err
				}
			}
		}
		kept["_meta"] = meta
		normalized = append(normalized, kept)
	}
	sort.SliceStable(normalized, func(i, j int) bool {
		return string(normalized[i]["name"]) < string(normalized[j]["name"])
	})
	raw, err := marshalServed(normalized)
	if err != nil {
		return nil, err
	}

	value, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: len(raw), Depth: len(raw), NumberChars: len(raw), ExponentDigits: len(raw)}, nil)
	if !ok {
		return nil, errors.New("invalid served tool list")
	}
	s.canonical, err = jcs.Canonical(value)
	if err != nil {
		return nil, err
	}
	s.tools = append(json.RawMessage(nil), s.canonical...)
	listed, err := s.respond("setup", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		return nil, err
	}
	if len(listed) > int(config.FrameBytes) {
		return nil, errors.New("gateway tool list exceeds frame bound")
	}
	return s, nil
}

func validToolName(name string) bool {
	if len(name) < 1 || len(name) > 128 {
		return false
	}
	for i := range len(name) {
		c := name[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '/' || c == '-') {
			return false
		}
	}
	return true
}

// listingKeys refuses credentials in keys before the value masker can alter them.
func (s *Server) listingKeys(raw json.RawMessage) error {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	var walk func(any) error
	walk = func(value any) error {
		switch v := value.(type) {
		case map[string]any:
			for key, child := range v {
				if s.config.Masker.ContainsCredential(key) {
					return errors.New("credential in listing key")
				}
				if err := walk(child); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range v {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(value)
}

// CanonicalTools returns the sorted RFC 8785 snapshot.
func (s *Server) CanonicalTools() []byte { return append([]byte(nil), s.canonical...) }

// Instructions returns masked subject instructions, if supplied.
func (s *Server) Instructions() json.RawMessage {
	return append(json.RawMessage(nil), s.instructions...)
}
func (s *Server) Close() error { s.stopping.Store(true); return s.subject.Close() }
func (s *Server) CallJournal() []CallRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]CallRecord(nil), s.journal...)
}

// mask walks decoded strings, keys and numbers so JSON encoding cannot hide a value.
func (s *Server) mask(raw json.RawMessage) (json.RawMessage, error) {
	return s.maskObserved(raw, nil)
}

func (s *Server) maskObserved(raw json.RawMessage, seen *bool) (json.RawMessage, error) {
	return s.maskValues(raw, seen, true)
}

func (s *Server) maskValues(raw json.RawMessage, seen *bool, maskKeys bool) (json.RawMessage, error) {
	mask := func(value string) string {
		credential := seen != nil && s.config.Masker.ContainsCredential(value)
		masked := s.config.Masker.Live(value)
		if credential {
			*seen = true
		}
		return masked
	}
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
			return mask(x)
		case json.Number:
			if masked := mask(string(x)); masked != string(x) {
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
				key := k
				if maskKeys {
					key = mask(k)
				}
				out[key] = walk(x[k])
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

// RequestError distinguishes failure to serve a complete request from loss of
// the helper transport. Its cause may itself include a connection error from
// another component, such as the relay.
type RequestError struct{ Cause error }

func (e *RequestError) Error() string { return "serve gateway request: " + e.Cause.Error() }
func (e *RequestError) Unwrap() error { return e.Cause }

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
			return &RequestError{Cause: err}
		}
		if response != nil {
			if err := gatewaywire.WriteFrame(stream, response, s.config.FrameBytes); err != nil {
				return err
			}
		}
	}
}

func (s *Server) respond(connectionID string, raw []byte) (reply []byte, respondErr error) {
	var callOrder uint64
	defer func() {
		if callOrder == 0 || s.config.OnComplete == nil {
			return
		}
		s.mu.Lock()
		record := s.journal[callOrder-1]
		record.Arguments = append(json.RawMessage(nil), record.Arguments...)
		record.Result = append(json.RawMessage(nil), record.Result...)
		record.RPCError = append(json.RawMessage(nil), record.RPCError...)
		s.mu.Unlock()
		if !s.config.OnComplete(record) {
			reply = nil
			respondErr = errors.Join(respondErr, &WithheldError{})
		}
	}()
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
		validID = !strings.ContainsAny(string(value), ".eE")
	}
	response := map[string]any{"jsonrpc": "2.0", "id": request.ID}
	if !validID || request.JSONRPC != "2.0" {
		response["error"] = map[string]any{"code": -32600, "message": s.config.InvalidRequestText}
		return marshalServed(response)
	}
	switch request.Method {
	case "initialize":
		result := map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{"listChanged": false}}, "serverInfo": s.config.ServerInfo}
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
		if err := json.Unmarshal(request.Params, &params); err != nil || paramsErr != nil || fields == nil || len(name) == 0 || name[0] != '"' || !validToolName(params.Name) || (arguments != nil && (len(arguments) == 0 || arguments[0] != '{')) {
			response["error"] = map[string]any{"code": -32600, "message": s.config.InvalidRequestText}
			break
		}
		if s.config.OnArrival != nil && !s.config.OnArrival(params.Name, append(json.RawMessage(nil), params.Arguments...)) {
			return nil, &WithheldError{}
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

	credentialSeen := false
	for _, key := range []string{"result", "error"} {
		if request.Method == "tools/list" || request.Method == "initialize" {
			continue
		}
		if value, ok := response[key]; ok {
			raw, err := marshalServed(value)
			if err != nil {
				return nil, err
			}
			masked, err := s.maskObserved(raw, &credentialSeen)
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
		raw, err = marshalServed(response)
		if err != nil {
			return nil, err
		}
	}
	if callOrder != 0 {
		s.mu.Lock()
		s.journal[callOrder-1].CredentialSeen = (credentialSeen || s.journal[callOrder-1].CredentialSeen) && s.journal[callOrder-1].Outcome == OutcomeForwarded
		if value, ok := response["result"].(json.RawMessage); ok {
			s.journal[callOrder-1].Result = append(json.RawMessage(nil), value...)
		}
		if value, ok := response["error"].(json.RawMessage); ok {
			s.journal[callOrder-1].RPCError = append(json.RawMessage(nil), value...)
		}
		s.mu.Unlock()
	}
	return raw, nil
}

func toolError(text string) (json.RawMessage, json.RawMessage, error) {
	raw, err := json.Marshal(map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": text}}})
	return raw, nil, err
}

func (s *Server) call(connectionID, name string, arguments json.RawMessage, order *uint64) (result, rpcError json.RawMessage, err error) {
	var maskErr error
	record := CallRecord{ConnectionID: connectionID, Tool: s.config.Masker.Live(name), Arrived: time.Now()}
	s.mu.Lock()
	record.Order = uint64(len(s.journal)) + 1
	*order = record.Order
	s.journal = append(s.journal, record)
	s.mu.Unlock()
	defer func() {
		if *order == 0 {
			return
		}
		record.Finished = time.Now()
		s.mu.Lock()
		s.journal[record.Order-1] = record
		s.mu.Unlock()
	}()
	if !json.Valid(arguments) {
		return nil, nil, errors.New("invalid call arguments")
	}
	// Retain arguments until the trial lifetime closes and all relay credentials are known.
	record.Arguments = append(json.RawMessage(nil), arguments...)
	cap, allowed := s.config.Forwarded[name]
	if !allowed || !s.declared[name] {
		record.Outcome = OutcomeRefusedOutsideForwardedSet
		return toolError(s.config.RefusalText)
	}
	if s.counts[name] >= cap || s.forwarded >= 24 {
		record.Outcome = OutcomeRefusedAtCap
		return toolError(s.config.RefusalText)
	}
	if s.subjectGone {
		record.Outcome = OutcomeSubjectGone
		return toolError(s.config.SubjectGoneText)
	}
	s.counts[name]++
	s.forwarded++
	record.Outcome = OutcomeForwarded
	var window mcp.Window
	if s.config.Window != nil {
		window = s.config.Window(name)
	}
	budget := func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Budget: s.config.CallBound, Deadline: s.config.CallBound, Ceiling: s.config.CallBound, Elapsed: elapsed, OverBudget: elapsed >= s.config.CallBound, AtCeiling: elapsed >= s.config.CallBound}, nil
	}
	answer, err := s.subject.Call(name, arguments, budget, window)
	var withheld *WithheldError
	if errors.As(err, &withheld) {
		// The window withheld the call before the subject write. Undo provisional
		// state so neither caps nor journal order include a call never sent.
		s.counts[name]--
		s.forwarded--
		s.mu.Lock()
		s.journal = s.journal[:record.Order-1]
		s.mu.Unlock()
		*order = 0
		return nil, nil, err
	}
	s.storedOutput = append(s.storedOutput, answer.Stdout)
	// Explicit teardown supplies no subject answer to classify.
	if answer.Kind == "" && s.stopping.Load() {
		return nil, nil, errors.Join(&WithheldError{}, err)
	}
	if len(answer.MalformedError) > 0 {
		// Steering converts this error response; conformance retains its fault.
		answer.Kind, answer.Error, answer.Faulted = "rpc_error", answer.MalformedError, false
	}
	record.SubjectExited = answer.Timeout || answer.Crashed || answer.ServerEnded
	s.subjectGone = record.SubjectExited
	var text string
	switch {
	case answer.Timeout:
		record.Outcome, text = OutcomePastBound, s.config.PastBoundText
	case answer.ServerEnded || answer.Crashed:
		record.Outcome, text = OutcomeSubjectGone, s.config.SubjectGoneText
	case answer.Cut:
		// The reply line passed the 16 MiB read bound. Whether it was an error
		// response cannot be read, so it is too_large, which the decision code
		// counts as subject_faulted (never subject_error: no result or error is kept).
		record.Outcome, text = OutcomeTooLarge, s.config.ResultTooLargeText
	case err != nil && answer.Kind == "":
		return nil, nil, err
	case answer.Faulted || (answer.Kind != "result" && answer.Kind != "error_result" && answer.Kind != "rpc_error"):
		record.Outcome, text = OutcomeSubjectFaulted, s.config.SubjectFaultedText
	}
	if err != nil {
		// A complete subject answer survives a relay-window close failure.
		// Keep its masked evidence even though no response reaches the agent.
		if text == "" && (answer.Kind == "result" || answer.Kind == "error_result" || answer.Kind == "rpc_error") {
			if len(answer.Result) > 0 {
				record.Result, maskErr = s.maskObserved(answer.Result, &record.CredentialSeen)
			}
			if maskErr == nil && len(answer.Error) > 0 {
				record.RPCError, maskErr = s.maskObserved(answer.Error, &record.CredentialSeen)
			}
		}
		return nil, nil, errors.Join(err, maskErr)
	}
	if text != "" {
		return toolError(text)
	}
	var fields map[string]json.RawMessage
	if answer.Kind == "rpc_error" {
		record.RPCError, err = s.maskObserved(answer.Error, &record.CredentialSeen)
		if err != nil {
			return nil, nil, err
		}
		var rpc map[string]json.RawMessage
		var message string
		if json.Unmarshal(answer.Error, &rpc) != nil || len(bytes.TrimSpace(rpc["message"])) == 0 || bytes.TrimSpace(rpc["message"])[0] != '"' || json.Unmarshal(rpc["message"], &message) != nil {
			message = s.config.SubjectFaultedText
		}
		result, _, err = toolError(message)
		if err != nil {
			return nil, nil, err
		}
	} else {
		if json.Unmarshal(answer.Result, &fields) != nil || len(bytes.TrimSpace(fields["content"])) == 0 || bytes.TrimSpace(fields["content"])[0] != '[' {
			record.Outcome = OutcomeSubjectFaulted
			return toolError(s.config.SubjectFaultedText)
		}
		shaped := map[string]json.RawMessage{"content": fields["content"]}
		if value, ok := fields["isError"]; ok {
			shaped["isError"] = value
		}
		result, err = marshalServed(shaped)
		if err != nil {
			return nil, nil, err
		}
	}
	result, err = s.maskObserved(result, &record.CredentialSeen)
	if err != nil {
		return nil, nil, err
	}
	if err = json.Unmarshal(result, &fields); err != nil {
		return nil, nil, err
	}
	rawContent := fields["content"]
	value, ok := strictjson.Read(rawContent, strictjson.Bounds{Bytes: len(rawContent), Depth: len(rawContent), NumberChars: len(rawContent), ExponentDigits: len(rawContent)}, nil)
	if !ok {
		record.Outcome = OutcomeSubjectFaulted
		return toolError(s.config.SubjectFaultedText)
	}
	canonical, err := jcs.Canonical(value)
	if err != nil {
		record.Outcome = OutcomeSubjectFaulted
		return toolError(s.config.SubjectFaultedText)
	}
	if len(canonical) > s.config.ResultBytes {
		record.Outcome = OutcomeTooLarge
		return toolError(s.config.ResultTooLargeText)
	}
	return result, nil, nil
}

func validateServerConfig(config ServerConfig) error {
	if config.FrameBytes == 0 || config.ResultBytes <= 0 || config.CallBound <= 0 || config.Masker == nil {
		return errors.New("gateway server bounds and masker required")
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
			return errors.New("gateway server requires " + text.name)
		}
	}
	return nil
}
