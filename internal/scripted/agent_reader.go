//go:build scripted || necessity_test

package scripted

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

const agentScriptBytes = 4 << 20

// AgentScript is a validated steering script. ReadAgentScript is its reader.
type AgentScript struct {
	ScriptVersion string          `json:"script_version"`
	Model         string          `json:"model"`
	Sampling      json.RawMessage `json:"sampling"`
	Launches      []ScriptLaunch  `json:"launches"`
}
type ScriptLaunch struct {
	Prompt       string          `json:"prompt"`
	Launch       string          `json:"launch"`
	Session      *string         `json:"session"`
	ServedModels []string        `json:"served_models"`
	Messages     []ScriptMessage `json:"messages"`
	End          *string         `json:"end"`
	Cost         *string         `json:"cost"`
	Evidence     *string         `json:"evidence"`
}
type ScriptMessage struct {
	Model    *string      `json:"model"`
	Calls    []ScriptCall `json:"calls"`
	Rejected []int        `json:"rejected"`
	Unsent   []int        `json:"unsent"`
	Omitted  []int        `json:"omitted"`
	Refuses  *bool        `json:"refuses,omitempty"`
}
type ScriptCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ScriptError identifies the exact refused constraint, before a plan exists.
type ScriptError struct {
	Keyword  string
	Path     []any
	Semantic string
}

func (e *ScriptError) Error() string {
	return fmt.Sprintf("agent_script_unreadable: %s %s at %v", e.Keyword, e.Semantic, e.Path)
}
func scriptFault(keyword string, path []any) error {
	return &ScriptError{Keyword: keyword, Path: append([]any{}, path...)}
}
func semanticFault(name string) error { return &ScriptError{Semantic: name} }

// ReadAgentScript reads at most the specified file bound plus one byte.
func ReadAgentScript(r io.Reader) (*AgentScript, error) {
	b, err := io.ReadAll(io.LimitReader(r, agentScriptBytes+1))
	if err != nil {
		return nil, fmt.Errorf("agent_script_unreadable: %w", err)
	}
	if _, err = readAgentValue(b, "agent-script", len(b)); err != nil {
		return nil, err
	}
	var script AgentScript
	if err = json.Unmarshal(b, &script); err != nil {
		return nil, fmt.Errorf("agent_script_unreadable: %w", err)
	}
	return &script, nil
}
func readAgentValue(b []byte, kind string, size int) (any, error) {
	if size > agentScriptBytes {
		return nil, semanticFault("script_file_bytes")
	}
	value, ok := strictjson.Read(b, strictjson.Bounds{Bytes: agentScriptBytes, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		return nil, scriptFault("json", nil)
	}
	if err := validateAgentValue(value, kind, []any{}); err != nil {
		return nil, err
	}
	return value, nil
}
func childPath(p []any, k any) []any { r := append([]any{}, p...); return append(r, k) }
func scriptObject(v any, p []any, required, optional string) (object, error) {
	o, ok := v.(object)
	if !ok {
		return nil, scriptFault("type", p)
	}
	for k := range o {
		if !slices.Contains(strings.Fields(required+" "+optional), k) {
			return nil, scriptFault("additionalProperties", p)
		}
	}
	for _, k := range strings.Fields(required) {
		if _, ok := o[k]; !ok {
			return nil, scriptFault("required", p)
		}
	}
	return o, nil
}
func scriptArray(v any, p []any, min, max int) (array, error) {
	a, ok := v.(array)
	if !ok {
		return nil, scriptFault("type", p)
	}
	if len(a) < min {
		return nil, scriptFault("minItems", p)
	}
	if max >= 0 && len(a) > max {
		return nil, scriptFault("maxItems", p)
	}
	return a, nil
}

var scriptPatterns = map[string]*regexp.Regexp{
	"model":  regexp.MustCompile(`^[a-z0-9.-]{1,64}$`),
	"prompt": regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`),
	"name":   regexp.MustCompile(`^[A-Za-z0-9_./-]+$`),
	"cost":   regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]*[1-9])?$`),
}

func scriptString(v any, p []any, pattern string, nullable bool) error {
	if nullable && v == nil {
		return nil
	}
	s, ok := v.(string)
	if !ok {
		return scriptFault("type", p)
	}
	if pattern == "name" {
		if utf8.RuneCountInString(s) < 1 {
			return scriptFault("minLength", p)
		}
		if utf8.RuneCountInString(s) > 128 {
			return scriptFault("maxLength", p)
		}
	}
	if !scriptPatterns[pattern].MatchString(s) || strings.ContainsAny(s, "\r\n") {
		return scriptFault("pattern", p)
	}
	return nil
}
func scriptEnum(v any, p []any, nullable bool, values ...string) error {
	if nullable && v == nil {
		return nil
	}
	s, ok := v.(string)
	if ok {
		for _, x := range values {
			if s == x {
				return nil
			}
		}
	}
	return scriptFault("enum", p)
}
func validateAgentValue(v any, kind string, p []any) error {
	required := map[string]string{
		"agent-script":   "script_version model sampling launches",
		"script-launch":  "prompt launch session served_models messages end cost evidence",
		"script-message": "model calls rejected unsent omitted",
		"script-call":    "name arguments",
	}
	optional := ""
	if kind == "script-message" {
		optional = "refuses"
	}
	o, err := scriptObject(v, p, required[kind], optional)
	if err != nil {
		return err
	}
	field := func(k string) []any { return childPath(p, k) }
	switch kind {
	case "script-call":
		return scriptString(o["name"], field("name"), "name", false)
	case "agent-script":
		if o["script_version"] != "1.0" {
			return scriptFault("const", field("script_version"))
		}
		if err := scriptString(o["model"], field("model"), "model", false); err != nil {
			return err
		}
		if o["sampling"] != nil {
			if _, ok := o["sampling"].(object); !ok {
				return scriptFault("type", field("sampling"))
			}
		}
		launches, err := scriptArray(o["launches"], field("launches"), 1, 4096)
		if err != nil {
			return err
		}
		for i, l := range launches {
			if err := validateAgentValue(l, "script-launch", childPath(field("launches"), float64(i))); err != nil {
				return err
			}
		}
		if o["sampling"] != nil {
			b, err := jcs.Canonical(o["sampling"])
			if err != nil || len(b) > 256 {
				return semanticFault("sampling_canonical_bytes")
			}
		}
	case "script-launch":
		if err := scriptEnum(o["launch"], field("launch"), false, "ok", "exit", "no_hello", "reconnect"); err != nil {
			return err
		}
		if o["launch"] != "ok" {
			if o["session"] != nil {
				return scriptFault("type", field("session"))
			}
			if o["end"] != nil {
				return scriptFault("type", field("end"))
			}
		}
		if o["end"] == nil && o["evidence"] != nil {
			return scriptFault("type", field("evidence"))
		}
		if err := scriptString(o["prompt"], field("prompt"), "prompt", false); err != nil {
			return err
		}
		if err := scriptEnum(o["launch"], field("launch"), false, "ok", "exit", "no_hello", "reconnect"); err != nil {
			return err
		}
		if err := scriptEnum(o["session"], field("session"), true, "extra_server", "not_connected", "tool_mismatch", "tool_search", "deferred_tools", "extension"); err != nil {
			return err
		}
		models, err := scriptArray(o["served_models"], field("served_models"), 0, -1)
		if err != nil {
			return err
		}
		for i, m := range models {
			if err := scriptString(m, childPath(field("served_models"), float64(i)), "model", false); err != nil {
				return err
			}
		}
		messages, err := scriptArray(o["messages"], field("messages"), 0, 64)
		if err != nil {
			return err
		}
		for i, m := range messages {
			if err := validateAgentValue(m, "script-message", childPath(field("messages"), float64(i))); err != nil {
				return err
			}
		}
		if err := scriptEnum(o["end"], field("end"), true, "result", "turn_limit", "dollar_limit", "timeout", "no_result"); err != nil {
			return err
		}
		if err := scriptString(o["cost"], field("cost"), "cost", true); err != nil {
			return err
		}
		if err := scriptEnum(o["evidence"], field("evidence"), true, "model_service", "usage_limit", "transcript_truncated", "transcript_unclassified", "api_retry"); err != nil {
			return err
		}
		if o["launch"] != "ok" {
			if o["session"] != nil {
				return scriptFault("type", field("session"))
			}
			if len(messages) > 0 {
				return scriptFault("maxItems", field("messages"))
			}
			if o["end"] != nil {
				return scriptFault("type", field("end"))
			}
		}
		if o["session"] != nil {
			if len(messages) > 0 {
				return scriptFault("maxItems", field("messages"))
			}
			if o["end"] != nil {
				return scriptFault("type", field("end"))
			}
		}
		if o["end"] == nil && o["evidence"] != nil {
			return scriptFault("type", field("evidence"))
		}
		if o["launch"] == "ok" && o["session"] == nil && o["end"] == nil {
			return scriptFault("not", field("end"))
		}
	case "script-message":
		if err := scriptString(o["model"], field("model"), "model", true); err != nil {
			return err
		}
		calls, err := scriptArray(o["calls"], field("calls"), 0, 64)
		if err != nil {
			return err
		}
		for i, c := range calls {
			if err := validateAgentValue(c, "script-call", childPath(field("calls"), float64(i))); err != nil {
				return err
			}
		}
		lists := map[string][]int64{}
		for _, key := range []string{"rejected", "unsent", "omitted"} {
			a, err := scriptArray(o[key], field(key), 0, -1)
			if err != nil {
				return err
			}
			seen := map[int64]bool{}
			for i, v := range a {
				q := childPath(field(key), float64(i))
				n, ok := v.(number)
				if !ok || strings.ContainsAny(string(n), ".eE") {
					return scriptFault("type", q)
				}
				value, err := strconv.ParseInt(string(n), 10, 64)
				if err != nil || value > 9007199254740991 {
					return scriptFault("maximum", q)
				}
				if value < 0 {
					return scriptFault("minimum", q)
				}
				if seen[value] {
					return scriptFault("uniqueItems", field(key))
				}
				seen[value] = true
				lists[key] = append(lists[key], value)
			}
		}
		if v, exists := o["refuses"]; exists {
			if _, ok := v.(bool); !ok {
				return scriptFault("type", field("refuses"))
			}
		}
		seen := map[int64]string{}
		for _, key := range []string{"rejected", "unsent", "omitted"} {
			for i, value := range lists[key] {
				if i > 0 && value < lists[key][i-1] {
					return semanticFault(key + "_order")
				}
				if value >= int64(len(calls)) {
					return semanticFault(key + "_position")
				}
				if previous, exists := seen[value]; exists && previous != key {
					return semanticFault("call_positions_disjoint")
				}
				seen[value] = key
			}
		}
	}
	return nil
}

// ReadAgentScriptBytes validates a script already held in memory.
func ReadAgentScriptBytes(b []byte) (*AgentScript, error) {
	return ReadAgentScript(strings.NewReader(string(b)))
}
