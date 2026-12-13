//go:build steering_probe

package steeringprobe

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"time"
)

// Block retains tool calls and results in their original emission order.
type Block struct {
	Type      string          `json:"type"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
}
type Message struct {
	Model   string          `json:"model"`
	Content []Block         `json:"content"`
	Usage   json.RawMessage `json:"usage"`
}
type MCPServer struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Event keeps unrecognized keys alongside the fields the probe understands.
type Event struct {
	Type         string                     `json:"type"`
	Subtype      string                     `json:"subtype"`
	SessionID    string                     `json:"session_id"`
	Model        string                     `json:"model"`
	Tools        []string                   `json:"tools"`
	MCPServers   []MCPServer                `json:"mcp_servers"`
	Message      Message                    `json:"message"`
	IsError      bool                       `json:"is_error"`
	NumTurns     int                        `json:"num_turns"`
	TotalCostUSD json.Number                `json:"total_cost_usd"`
	Raw          map[string]json.RawMessage `json:"-"`
}

type ControlResponse struct {
	Raw json.RawMessage
	At  time.Time
}
type controlEnvelope struct {
	Response struct {
		Subtype   string          `json:"subtype"`
		RequestID string          `json:"request_id"`
		Response  json.RawMessage `json:"response"`
		Error     string          `json:"error"`
	} `json:"response"`
}

// Trial records stream defects as observations, including missing final results.
type Trial struct {
	Name, CredentialKind, ExpectedOutcome   string
	ConfiguredModel, MaxTurns, MaxBudgetUSD string
	Events                                  []Event
	ControlResponses                        []ControlResponse
	PromptAt                                time.Time
	RouteMarker                             string
	RouteStopped                            bool
	InvalidLines                            []string
	MissingResult                           bool
	InitBeforePrompt                        bool
	TimedOut                                bool
	RawStream                               string
	Stderr                                  string
	ReadError                               string
	ProcessError                            string
}

func (t *Trial) line(line string) bool {
	var raw map[string]json.RawMessage
	var e Event
	if err := json.Unmarshal([]byte(line), &raw); err != nil || raw == nil {
		t.InvalidLines = append(t.InvalidLines, line)
		return false
	}
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		t.InvalidLines = append(t.InvalidLines, line)
		return false
	}
	e.Raw = raw
	t.Events = append(t.Events, e)
	if e.Type == "result" {
		t.MissingResult = false
	}
	return e.Type == "system" && e.Subtype == "init"
}
func readStream(r io.Reader, init chan<- time.Time, controls chan<- ControlResponse, routeDone <-chan struct{}) Trial {
	t := Trial{MissingResult: true}
	reader := bufio.NewReader(r)
	var raw strings.Builder
	for {
		line, err := reader.ReadString('\n')
		raw.WriteString(line)
		if len(line) != 0 {
			var kind struct {
				Type string `json:"type"`
			}
			if json.Unmarshal([]byte(line), &kind) == nil && kind.Type == "control_response" {
				response := ControlResponse{Raw: json.RawMessage(strings.TrimSpace(line)), At: time.Now()}
				t.ControlResponses = append(t.ControlResponses, response)
				if controls != nil {
					select {
					case controls <- response:
					case <-routeDone:
					}
				}
			}
		}
		if len(line) != 0 && t.line(line) && init != nil {
			select {
			case init <- time.Now():
			default:
			}
		}
		if err != nil {
			if err != io.EOF {
				t.ReadError = err.Error()
			}
			t.RawStream = raw.String()
			return t
		}
	}
}

// Parse reads newline-delimited events without rejecting unknown fields.
func Parse(r io.Reader) Trial { return readStream(r, nil, nil, nil) }
