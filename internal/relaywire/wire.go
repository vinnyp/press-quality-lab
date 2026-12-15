// Package relaywire defines the bounded pipe protocol between pql and pql-relay.
// Every request and response body inside an exchange or refusal frame uses
// padded standard base64, so its wire size never depends on JSON escaping.
package relaywire

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Overhead is the protocol allowance beyond the per-exchange body bound.
// Two 64 KiB header sections plus duplicated encoding and redirect fields
// require sixfold JSON escaping; leave space for fixed protocol metadata.
const Overhead uint32 = 3 * 1024 * 1024

// ErrFrameBound identifies an observation that must degrade to exchange_bound.
var ErrFrameBound = errors.New("relay frame exceeds bound")

// Bounds carries the exchange size and time limits and listener header limit.
type Bounds struct {
	ExchangeBytes       uint32 `json:"exchange_bytes"`
	ExchangeNanoseconds int64  `json:"exchange_nanoseconds"`
	MaxHeaderBytes      int    `json:"max_header_bytes"`
}

// Credential identifies a credential location and the values to recognise.
type Credential struct {
	PartOf      string   `json:"part_of,omitempty"`
	Secret      bool     `json:"secret,omitempty"`
	Prefix      string   `json:"prefix,omitempty"`
	Alphabet    string   `json:"alphabet,omitempty"`
	Env         string   `json:"env"`
	Scheme      string   `json:"scheme,omitempty"`
	Location    string   `json:"location"`
	Name        string   `json:"name"`
	Values      []string `json:"values"`
	BadValues   []string `json:"bad_values,omitempty"`
	ClosedValue string   `json:"closed_value,omitempty"`
}

// Frame is one typed protocol object.
type Frame interface{ wireType() string }

// Config is the config protocol frame.
type Config struct {
	Mode              string          `json:"mode"`
	Origin            string          `json:"origin"`
	BasePath          string          `json:"base_path"`
	Prefix            string          `json:"prefix"`
	Bounds            Bounds          `json:"bounds"`
	PacingNanoseconds int64           `json:"pacing_nanoseconds"`
	ResponseBodies    []string        `json:"response_bodies,omitempty"`
	ResponseHeaders   []string        `json:"response_headers,omitempty"`
	Credentials       []Credential    `json:"credentials"`
	Seams             json.RawMessage `json:"seams,omitempty"`
}

func (*Config) wireType() string { return "config" }

// Open is the open protocol frame.
type Open struct {
	Lifetime     bool `json:"lifetime,omitempty"`
	SteeringTool bool `json:"steering_tool,omitempty"`
	CallLimit    int  `json:"call_limit,omitempty"`
	// Acknowledge requests an engine-only readiness response after the window opens.
	Acknowledge string          `json:"acknowledge,omitempty"`
	Engine      bool            `json:"engine,omitempty"`
	Invocation  string          `json:"invocation"`
	Segment     string          `json:"segment"`
	Server      string          `json:"server,omitempty"`
	Given       bool            `json:"given,omitempty"`
	NotNeeded   bool            `json:"not_needed,omitempty"`
	Discovery   bool            `json:"discovery,omitempty"`
	Tool        bool            `json:"tool,omitempty"`
	Command     string          `json:"command,omitempty"`
	Window      string          `json:"window,omitempty"`
	Stimulus    json.RawMessage `json:"stimulus,omitempty"`
}

func (*Open) wireType() string { return "open" }

// Close is the close protocol frame.
type Close struct {
	Invocation string          `json:"invocation"`
	Segment    string          `json:"segment"`
	Window     string          `json:"window,omitempty"`
	Stimulus   json.RawMessage `json:"stimulus,omitempty"`
}

func (*Close) wireType() string { return "close" }

// Checkpoint closes the conformance observation interval without stopping the relay.
type Checkpoint struct{}

func (*Checkpoint) wireType() string { return "checkpoint" }

// CheckpointDone acknowledges that preceding requests have been handed over.
type CheckpointDone struct {
	DroppedPlaybacks  uint64 `json:"dropped_playbacks"`
	UnreadableHeaders uint64 `json:"unreadable_headers"`
}

func (*CheckpointDone) wireType() string { return "checkpoint_done" }

// EngineRequest is the engine_request protocol frame.
type EngineRequest struct {
	ID      string          `json:"id"`
	Request json.RawMessage `json:"request"`
}

func (*EngineRequest) wireType() string { return "engine_request" }

// Playback is the playback protocol frame.
type Playback struct {
	ID        string          `json:"id"`
	Response  json.RawMessage `json:"response,omitempty"`
	Unmatched bool            `json:"unmatched"`
}

func (*Playback) wireType() string { return "playback" }

// EngineResult acknowledges an engine request before the next control step.
type EngineResult struct {
	ID      string `json:"id"`
	Handled bool   `json:"handled"`
	Cause   string `json:"cause,omitempty"`
}

func (*EngineResult) wireType() string { return "engine_result" }

// Stop is the stop protocol frame.
type Stop struct{}

func (*Stop) wireType() string { return "stop" }

// Closed acknowledges the barrier after every observation of the window.
type Closed struct {
	Error      string `json:"error,omitempty"`
	Invocation string `json:"invocation"`
	Segment    string `json:"segment"`
	Window     string `json:"window,omitempty"`
}

func (*Closed) wireType() string { return "closed" }

// Final marks the end of the unmasked observation stream.
type Final struct {
	DroppedPlaybacks  uint64 `json:"dropped_playbacks"`
	UnreadableHeaders uint64 `json:"unreadable_headers"`
}

func (*Final) wireType() string { return "final" }

// Ready is the ready protocol frame.
type Ready struct {
	Port int `json:"port"`
}

func (*Ready) wireType() string { return "ready" }

// Call reports an upstream request at its start, before its response exists.
type Call struct {
	Invocation string `json:"invocation"`
}

func (*Call) wireType() string { return "call" }

// ExchangeOpen starts an upstream interval, or relay own time when Own is true.
type ExchangeOpen struct {
	Own               bool   `json:"own,omitempty"`
	Invocation        string `json:"invocation"`
	Position          int64  `json:"position"`
	OffsetNanoseconds int64  `json:"offset_nanoseconds"`
}

func (*ExchangeOpen) wireType() string { return "exchange_open" }

// ExchangeClose ends the matching upstream or relay own interval.
type ExchangeClose struct {
	Own               bool   `json:"own,omitempty"`
	Invocation        string `json:"invocation"`
	Position          int64  `json:"position"`
	OffsetNanoseconds int64  `json:"offset_nanoseconds"`
}

func (*ExchangeClose) wireType() string { return "exchange_close" }

// Exchange is the exchange protocol frame.
type Exchange struct {
	// CredentialSeen is parent-side evidence, never part of the pipe protocol.
	CredentialSeen bool            `json:"-"`
	Canary         bool            `json:"canary,omitempty"`
	Invocation     string          `json:"invocation"`
	Position       int64           `json:"position"`
	Class          string          `json:"class"`
	Attribution    json.RawMessage `json:"attribution"`
	Timing         json.RawMessage `json:"timing"`
	Request        json.RawMessage `json:"request"`
	Response       json.RawMessage `json:"response"`
}

func (*Exchange) wireType() string { return "exchange" }

// Refusal is the refusal protocol frame.
type Refusal struct {
	Record json.RawMessage `json:"record"`
}

func (*Refusal) wireType() string { return "refusal" }

// Match is the match protocol frame.
type Match struct {
	ID         string          `json:"id"`
	Invocation string          `json:"invocation"`
	Request    json.RawMessage `json:"request"`
}

func (*Match) wireType() string { return "match" }

// Fault is the fault protocol frame.
type Fault struct {
	Invocation string `json:"invocation,omitempty"`
	Cause      string `json:"cause"`
}

func (*Fault) wireType() string { return "fault" }

// Reader reads frames without reading ahead into the next frame.
type Reader struct {
	input io.Reader
	limit uint64
}

// EncodeBody encodes a body using padded standard base64.
func EncodeBody(body []byte) string { return base64.StdEncoding.EncodeToString(body) }

// DecodeBody decodes a padded standard base64 body.
func DecodeBody(body string) ([]byte, error) { return base64.StdEncoding.DecodeString(body) }

// FrameLimit allows two base64-encoded bodies plus protocol overhead.
func FrameLimit(exchangeBytes uint32) uint64 {
	// Compute EncodedLen in uint64 so even the uint32 maximum cannot overflow.
	encoded := ((uint64(exchangeBytes) + 2) / 3) * 4
	return 2*encoded + uint64(Overhead)
}

// NewReader bounds frames by FrameLimit(exchangeBytes).
func NewReader(input io.Reader, exchangeBytes uint32) *Reader {
	return &Reader{input: input, limit: FrameLimit(exchangeBytes)}
}

// Read returns io.EOF only when the pipe closes between frames.
func (r *Reader) Read() (Frame, error) {
	var header [4]byte
	if _, err := io.ReadFull(r.input, header[:]); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(header[:])
	if uint64(size) > r.limit {
		return nil, ErrFrameBound
	}
	body := make([]byte, int(size))
	if _, err := io.ReadFull(r.input, body); err != nil {
		return nil, fmt.Errorf("truncated relay frame: %w", err)
	}
	var tag struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(body, &tag); err != nil {
		return nil, fmt.Errorf("invalid relay object: %w", err)
	}
	var frame Frame
	switch tag.Type {
	case "checkpoint":
		frame = &Checkpoint{}
	case "checkpoint_done":
		frame = &CheckpointDone{}
	case "config":
		frame = &Config{}
	case "open":
		frame = &Open{}
	case "close":
		frame = &Close{}
	case "engine_request":
		frame = &EngineRequest{}
	case "playback":
		frame = &Playback{}
	case "engine_result":
		frame = &EngineResult{}
	case "stop":
		frame = &Stop{}
	case "closed":
		frame = &Closed{}
	case "final":
		frame = &Final{}
	case "ready":
		frame = &Ready{}
	case "call":
		frame = &Call{}
	case "exchange_open":
		frame = &ExchangeOpen{}
	case "exchange_close":
		frame = &ExchangeClose{}
	case "exchange":
		frame = &Exchange{}
	case "refusal":
		frame = &Refusal{}
	case "match":
		frame = &Match{}
	case "fault":
		frame = &Fault{}
	default:
		return nil, fmt.Errorf("unknown relay frame type %q", tag.Type)
	}
	if err := json.Unmarshal(body, frame); err != nil {
		return nil, fmt.Errorf("invalid relay frame: %w", err)
	}
	return frame, nil
}

// Writer writes complete length-prefixed objects. Callers serialize writes.
type Writer struct {
	output io.Writer
	limit  uint64
}

// NewWriter bounds frames by FrameLimit(exchangeBytes).
func NewWriter(output io.Writer, exchangeBytes uint32) *Writer {
	return &Writer{output: output, limit: FrameLimit(exchangeBytes)}
}

// Write encodes the frame's type, independent of its payload.
func (w *Writer) Write(frame Frame) error {
	if frame == nil {
		return errors.New("nil relay frame")
	}
	body, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	if string(body) == "null" {
		return errors.New("nil relay frame")
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil {
		return err
	}
	tag, err := json.Marshal(frame.wireType())
	if err != nil {
		return err
	}
	object["type"] = tag
	body, err = json.Marshal(object)
	if err != nil {
		return err
	}
	if uint64(len(body)) > w.limit || uint64(len(body)) > uint64(^uint32(0)) {
		return ErrFrameBound
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(body)))
	for _, data := range [][]byte{header[:], body} {
		n, err := w.output.Write(data)
		if err != nil {
			return err
		}
		if n != len(data) {
			return io.ErrShortWrite
		}
	}
	return nil
}
