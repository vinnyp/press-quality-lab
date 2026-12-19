package steering

import (
	"bytes"
	"cmp"
	"encoding/json"
	"math/big"
	"slices"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/agent"
)

// StreamMaxBytes bounds the retained stream, including line endings (LS32).
const StreamMaxBytes = 67108864

// ServiceToolPrefix identifies tools served by the service MCP server.
const ServiceToolPrefix = "mcp__service__"

// Stream parses whole stdout lines without I/O. Usage limits, synthetic messages,
// error success results, malformed or oversized streams, unclassified results,
// permission modes and record bounds request an immediate stop unless already
// ended. Retries and no_result truncation are decided only by Finish. Journal
// comparison belongs to the caller. Construct with NewStream; calls are serial.
type Stream struct {
	served       map[string]bool
	messages     map[string]int
	contents     []streamContent
	ids          []string
	results      map[string]bool
	rows         map[string]bool
	retry        bool
	size         uint64
	dropped      bool
	frozen       bool
	observations agent.Observations
}

// streamContent retains blocks until a finished observation needs their encoding.
type streamContent struct {
	fields map[string]json.RawMessage
	blocks []json.RawMessage
	dirty  bool
}

// StreamLine holds additions from one completely parsed line. Stop is the first
// immediate row in LS30 order; Models contains one entry per new model message.
type StreamLine struct {
	Calls  []agent.Call
	Models []string
	Stop   string
	// End and Cost report the end first established by this line, if any.
	End  string
	Cost *string
}

// NewStream fixes the served tool names (without the MCP prefix).
func NewStream(served []string) *Stream {
	s := &Stream{served: make(map[string]bool), messages: make(map[string]int), results: make(map[string]bool), rows: make(map[string]bool)}
	for _, name := range served {
		s.served[name] = true
	}
	return s
}

// Line consumes a line without its ending, counting byteCount with the ending.
// Lines past the byte bound are ignored permanently. Calls are returned only
// after every block and every row on the line has been examined.
func (s *Stream) Line(line []byte, byteCount uint64) StreamLine {
	var added StreamLine
	ended := s.observations.End != ""
	immediate := make(map[string]bool)
	if s.dropped || s.frozen {
		return added
	}
	if byteCount > StreamMaxBytes-s.size {
		s.dropped = true
		immediate["transcript_truncated"] = true
	} else {
		s.size += byteCount
		var event map[string]json.RawMessage
		if json.Unmarshal(line, &event) != nil || event == nil {
			immediate["transcript_truncated"] = true
		} else {
			switch streamString(event["type"]) {
			case "assistant":
				s.assistant(event["message"], &added, immediate)
			case "user":
				s.user(event["message"], immediate)
			case "system":
				switch streamString(event["subtype"]) {
				case "api_retry":
					s.retry = true
				case "init":
					if mode, present := event["permissionMode"]; present && streamString(mode) != "default" {
						immediate["permission_mode"] = true
					}
				}
			case "rate_limit_event":
				var info struct {
					Status string `json:"status"`
				}
				if json.Unmarshal(event["rate_limit_info"], &info) == nil && info.Status == "rejected" {
					immediate["usage_limit"] = true
				}
			case "result":
				s.result(event, immediate)
			}
		}
	}
	for row := range immediate {
		s.rows[row] = true
	}
	if s.rows["usage_limit"] {
		delete(s.rows, "model_service")
		delete(immediate, "model_service")
	}
	for _, row := range trialRowOrder {
		if immediate[row] {
			added.Stop = row
			break
		}
	}
	if added.Stop != "" && s.observations.End == "" {
		s.observations.End = "harness_stop"
		s.observations.Cost = nil
	}
	if !ended && s.observations.End != "" {
		added.End = s.observations.End
		if s.observations.Cost != nil {
			value := *s.observations.Cost
			added.Cost = &value
		}
	}
	return added
}

// FixEnd freezes the stream at an externally established trial end.
func (s *Stream) FixEnd(end string) {
	if end == "" {
		return
	}
	s.frozen = true
	if s.observations.End == "" {
		s.observations.End = end
	}
}

func streamString(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return value
}

func streamModel(model string) string {
	if len(model) == 0 || len(model) > 64 {
		return "unrecognised"
	}
	for _, c := range model {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("._-:", c)) {
			return "unrecognised"
		}
	}
	return model
}

func (s *Stream) assistant(raw json.RawMessage, added *StreamLine, rows map[string]bool) {
	var message struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &message) != nil || bytes.Equal(raw, []byte("null")) {
		rows["transcript_truncated"] = true
		return
	}
	var content []json.RawMessage
	if len(message.Content) == 0 || message.Content[0] != '[' || json.Unmarshal(message.Content, &content) != nil {
		rows["transcript_truncated"] = true
		return
	}
	ordinal, exists := s.messages[message.ID]
	if !exists {
		ordinal = len(s.observations.Messages)
		s.messages[message.ID] = ordinal
		model := message.Model
		if model == "<synthetic>" {
			rows["model_service"] = true
		} else {
			model = streamModel(model)
		}
		if len(s.observations.Models) == 4096 {
			rows["record_bound"] = true
		} else {
			s.observations.Models = append(s.observations.Models, model)
			added.Models = append(added.Models, model)
		}
		s.observations.Messages = append(s.observations.Messages, agent.Message{Model: model, Value: raw})
		s.contents = append(s.contents, streamContent{blocks: content})
	} else {
		joined := &s.contents[ordinal]
		if joined.fields == nil {
			// Read the exact content key as the original merge did, even when
			// the struct decoder accepted a differently cased field name.
			var fields map[string]json.RawMessage
			var blocks []json.RawMessage
			if json.Unmarshal(s.observations.Messages[ordinal].Value, &fields) == nil && json.Unmarshal(fields["content"], &blocks) == nil {
				joined.fields = fields
				joined.blocks = blocks
			}
		}
		if joined.fields != nil {
			joined.blocks = append(joined.blocks, content...)
			joined.dirty = true
		}
	}
	for _, rawBlock := range content {
		var block struct {
			Type  string          `json:"type"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		}
		if json.Unmarshal(rawBlock, &block) != nil || block.Type != "tool_use" {
			continue
		}
		name, prefixed := strings.CutPrefix(block.Name, ServiceToolPrefix)
		if !prefixed {
			continue
		}
		if !s.served[name] {
			continue
		}
		if len(s.observations.Calls) == 4096 {
			rows["record_bound"] = true
			continue
		}
		call := agent.Call{Message: ordinal, Name: name, Arguments: block.Input}
		s.observations.Calls = append(s.observations.Calls, call)
		s.ids = append(s.ids, block.ID)
		call.Arguments = bytes.Clone(call.Arguments)
		added.Calls = append(added.Calls, call)
	}
}

func (s *Stream) user(raw json.RawMessage, rows map[string]bool) {
	if len(raw) == 0 {
		return
	}
	var message struct {
		Content json.RawMessage `json:"content"`
	}
	var content []struct {
		Type  string          `json:"type"`
		ID    string          `json:"tool_use_id"`
		Error json.RawMessage `json:"is_error"`
	}
	if json.Unmarshal(raw, &message) != nil || bytes.Equal(raw, []byte("null")) {
		rows["transcript_truncated"] = true
		return
	}
	if len(message.Content) == 0 || bytes.Equal(message.Content, []byte("null")) {
		return
	}
	if message.Content[0] != '[' || json.Unmarshal(message.Content, &content) != nil {
		rows["transcript_truncated"] = true
		return
	}
	for _, block := range content {
		if block.Type == "tool_result" {
			s.results[block.ID] = s.results[block.ID] || bytes.Equal(block.Error, []byte("true"))
		}
	}
}

func (s *Stream) result(event map[string]json.RawMessage, rows map[string]bool) {
	end := map[string]string{"success": "result", "error_max_turns": "turn_limit", "error_max_budget_usd": "dollar_limit"}[streamString(event["subtype"])]
	isError := bytes.Equal(event["is_error"], []byte("true"))

	valid := end != "" && (isError || bytes.Equal(event["is_error"], []byte("false")))
	var cost *string
	if raw, ok := event["total_cost_usd"]; ok && !bytes.Equal(raw, []byte("null")) {
		value, readable := streamCost(raw)
		if !readable {
			valid = false
		} else {
			cost = &value
		}
	}
	if raw, ok := event["permission_denials"]; ok {
		var denials []map[string]json.RawMessage
		if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &denials) != nil {
			valid = false
		} else {
			objects := true
			for _, denial := range denials {
				if denial == nil {
					objects = false
					valid = false
				}
			}
			for _, denial := range denials {
				if objects && strings.HasPrefix(streamString(denial["tool_name"]), ServiceToolPrefix) {
					rows["permission_mode"] = true
				}
			}
		}
	}
	if !valid {
		rows["transcript_unclassified"] = true
		return
	}
	if isError && end == "result" {
		rows["model_service"] = true
	}
	if s.observations.End == "" {
		s.observations.End = end
		s.observations.Cost = cost
	}
}

// Finish fixes an externally observed end when the stream has not already ended.
// It returns independent observations, including call-result evidence and rows
// in LS30 order. A no_result end adds transcript_truncated; retry never stops.
func (s *Stream) Finish(end string) agent.Observations {
	if s.observations.End == "" {
		s.observations.End = end
	}
	if s.observations.End == "no_result" {
		s.rows["transcript_truncated"] = true
	}
	if s.retry && !s.rows["usage_limit"] {
		s.rows["model_service"] = true
	}
	for i := range s.contents {
		joined := &s.contents[i]
		if !joined.dirty {
			continue
		}
		blocks, err := json.Marshal(joined.blocks)
		if err != nil {
			continue
		}
		joined.fields["content"] = blocks
		value, err := json.Marshal(joined.fields)
		if err != nil {
			continue
		}
		s.observations.Messages[i].Value = value
		joined.dirty = false
	}
	out := s.observations
	out.Calls = append([]agent.Call(nil), out.Calls...)
	for i := range out.Calls {
		rejected, exists := s.results[s.ids[i]]
		out.Calls[i].Rejected = rejected
		out.Calls[i].Unsent = !exists
		out.Calls[i].Arguments = bytes.Clone(out.Calls[i].Arguments)
	}
	// Pair result identities before sorting so their fates travel with each call.
	slices.SortStableFunc(out.Calls, func(a, b agent.Call) int { return cmp.Compare(a.Message, b.Message) })
	out.Messages = append([]agent.Message(nil), out.Messages...)
	for i := range out.Messages {
		out.Messages[i].Value = bytes.Clone(out.Messages[i].Value)
	}
	out.Models = append([]string(nil), out.Models...)
	if out.Cost != nil {
		value := *out.Cost
		out.Cost = &value
	}
	for _, row := range trialRowOrder {
		if s.rows[row] {
			out.Evidence = append(out.Evidence, row)
		}
	}
	return out
}

// streamCost normalizes the exact JSON decimal without a floating point roundtrip.
// The engine bounds the normalized form to 4096 digits; the specification sets no
// digit bound. Count the zero before a decimal point, and check the size before
// allocating exponent-expanded digits.
func streamCost(raw json.RawMessage) (string, bool) {
	var number json.Number
	if len(raw) == 0 || raw[0] == '"' || json.Unmarshal(raw, &number) != nil || number.String() == "" {
		return "", false
	}
	text := number.String()
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(text), "e")
	digits := strings.ReplaceAll(mantissa, ".", "")
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return "0", true
	}
	if negative {
		return "", false
	}
	places := 0
	if point := strings.IndexByte(mantissa, '.'); point >= 0 {
		places = len(mantissa) - point - 1
	}
	trailing := len(digits) - len(strings.TrimRight(digits, "0"))
	digits = strings.TrimRight(digits, "0")
	var shift big.Int
	if hasExponent {
		exponentDigits := strings.TrimLeft(strings.TrimLeft(exponent, "+-"), "0")
		if len(exponentDigits) > 6 {
			return "", false
		}
		if _, ok := shift.SetString(exponent, 10); !ok {
			return "", false
		}
	}
	shift.Add(&shift, big.NewInt(int64(trailing-places)))
	if !shift.IsInt64() {
		return "", false
	}
	power := shift.Int64()
	point := int64(len(digits)) + power
	count := int64(len(digits))
	if power >= 0 {
		count = point
	} else if point <= 0 {
		count = 1 - power
	}
	if count > 4096 {
		return "", false
	}
	if power >= 0 {
		return digits + strings.Repeat("0", int(power)), true
	}
	if point <= 0 {
		return "0." + strings.Repeat("0", int(-point)) + digits, true
	}
	return digits[:int(point)] + "." + digits[int(point):], true
}
