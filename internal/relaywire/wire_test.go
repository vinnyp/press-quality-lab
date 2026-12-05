package relaywire

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestFrames(t *testing.T) {
	for _, row := range []struct {
		frame   Frame
		literal string
	}{
		{&Config{Mode: "live", Origin: "https://example.invalid", BasePath: "/v1", Prefix: "synthetic", Bounds: Bounds{ExchangeBytes: 1024}}, `{"type":"config","mode":"live","origin":"https://example.invalid","base_path":"/v1","prefix":"synthetic","bounds":{"exchange_bytes":1024,"exchange_nanoseconds":0,"max_header_bytes":0},"pacing_nanoseconds":0,"credentials":null}`},
		{&Open{Invocation: "i", Segment: "s"}, `{"type":"open","invocation":"i","segment":"s"}`},
		{&Close{Invocation: "i", Segment: "s"}, `{"type":"close","invocation":"i","segment":"s"}`},
		{&EngineRequest{ID: "e", Request: json.RawMessage(`{}`)}, `{"type":"engine_request","id":"e","request":{}}`},
		{&Playback{ID: "m", Unmatched: true}, `{"type":"playback","id":"m","unmatched":true}`},
		{&Closed{Invocation: "i", Segment: "s"}, `{"type":"closed","invocation":"i","segment":"s"}`},
		{&Final{}, `{"type":"final","dropped_playbacks":0,"unreadable_headers":0}`},
		{&EngineResult{ID: "i", Handled: true}, `{"type":"engine_result","id":"i","handled":true}`},
		{&Stop{}, `{"type":"stop"}`},
		{&Ready{Port: 1234}, `{"type":"ready","port":1234}`},
		{&ExchangeOpen{Invocation: "i", Position: 2, OffsetNanoseconds: 3}, `{"type":"exchange_open","invocation":"i","position":2,"offset_nanoseconds":3}`},
		{&ExchangeClose{Invocation: "i", Position: 2, OffsetNanoseconds: 3}, `{"type":"exchange_close","invocation":"i","position":2,"offset_nanoseconds":3}`},
		{&Exchange{Invocation: "i", Position: 2, Class: "answered"}, `{"type":"exchange","invocation":"i","position":2,"class":"answered","attribution":null,"timing":null,"request":null,"response":null}`},
		{&Refusal{Record: json.RawMessage(`{"cause":"path"}`)}, `{"type":"refusal","record":{"cause":"path"}}`},
		{&Match{ID: "m", Invocation: "i", Request: json.RawMessage(`{}`)}, `{"type":"match","id":"m","invocation":"i","request":{}}`},
		{&Fault{Cause: "synthetic"}, `{"type":"fault","cause":"synthetic"}`},
	} {
		t.Run(row.literal, func(t *testing.T) {
			var out bytes.Buffer
			if err := NewWriter(&out, 1024).Write(row.frame); err != nil {
				t.Fatal(err)
			}
			encoded := out.Bytes()
			if binary.BigEndian.Uint32(encoded[:4]) != uint32(len(encoded)-4) {
				t.Fatal("wrong length prefix")
			}
			var gotJSON, wantJSON any
			if err := json.Unmarshal(encoded[4:], &gotJSON); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(row.literal), &wantJSON); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotJSON, wantJSON) {
				t.Fatalf("got %s want %s", encoded[4:], row.literal)
			}
			got, err := NewReader(&out, 1024).Read()
			if err != nil {
				t.Fatal(err)
			}
			// JSON null is represented by RawMessage("null") after decoding.
			normalized, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			original, err := json.Marshal(row.frame)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(normalized, original) {
				t.Fatalf("round trip: %s want %s", normalized, original)
			}
		})
	}
}

func wire(body string) []byte {
	b := make([]byte, 4+len(body))
	binary.BigEndian.PutUint32(b, uint32(len(body)))
	copy(b[4:], body)
	return b
}

func TestFrameErrors(t *testing.T) {
	valid := wire(`{"type":"ready","port":1234}`)
	if _, err := NewReader(bytes.NewReader(valid), 0).Read(); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name  string
		data  []byte
		cause string
	}{
		{"unknown", wire(`{"type":"future","port":1234}`), "unknown relay frame type"},
		{"truncated body", valid[:len(valid)-1], "truncated relay frame"},
		{"malformed", wire(`{"type":`), "invalid relay object"},
		{"array", wire(`[]`), "invalid relay object"},
		{"null", wire(`null`), "unknown relay frame type"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if _, err := NewReader(bytes.NewReader(row.data), 0).Read(); err == nil || !strings.Contains(err.Error(), row.cause) {
				t.Fatalf("got %v want %s", err, row.cause)
			}
		})
	}
	if _, err := NewReader(bytes.NewReader(valid[:3]), 0).Read(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err := NewReader(bytes.NewReader(nil), 0).Read(); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	// A valid object at exactly the limit is accepted by both sides.
	frame := &Fault{Cause: strings.Repeat("x", 3145701)}
	var out bytes.Buffer
	if err := NewWriter(&out, 0).Write(frame); err != nil {
		t.Fatal(err)
	}
	if len(out.Bytes()) != 3145732 {
		t.Fatalf("boundary size %d", out.Len())
	}
	if _, err := NewReader(bytes.NewReader(out.Bytes()), 0).Read(); err != nil {
		t.Fatal(err)
	}
	frame.Cause += "x"
	if err := NewWriter(io.Discard, 0).Write(frame); err == nil || err.Error() != "relay frame exceeds bound" {
		t.Fatalf("writer: %v", err)
	}
	over := wire(`{"cause":"` + strings.Repeat("x", 3145702) + `","type":"fault"}`)
	if _, err := NewReader(bytes.NewReader(over), 0).Read(); err == nil || err.Error() != "relay frame exceeds bound" {
		t.Fatalf("reader: %v", err)
	}
}

func TestFrameLimit(t *testing.T) {
	for _, row := range []struct {
		body uint32
		want uint64
	}{
		{0, 3145728},
		{1, 3145736},
		{8 * 1024 * 1024, 25515352},
		{^uint32(0), 11456391848},
	} {
		if got := FrameLimit(row.body); got != row.want {
			t.Errorf("FrameLimit(%d) = %d, want %d", row.body, got, row.want)
		}
	}
}

func TestBodyEncoding(t *testing.T) {
	body := []byte{0, 1, 34, 255}
	if got := EncodeBody(body); got != "AAEi/w==" {
		t.Fatalf("encoded body %q", got)
	}
	got, err := DecodeBody("AAEi/w==")
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("decoded body %x, error %v", got, err)
	}
	if _, err := DecodeBody("AAEi/w"); err == nil {
		t.Fatal("accepted missing padding")
	}
}

func TestExchangeBodyRoundTrip(t *testing.T) {
	const exchangeBytes = 64 * 1024
	for _, name := range []string{"random", "escape-heavy"} {
		t.Run(name, func(t *testing.T) {
			request, response := make([]byte, exchangeBytes), make([]byte, exchangeBytes)
			for _, body := range [][]byte{request, response} {
				if name == "random" {
					if _, err := rand.Read(body); err != nil {
						t.Fatal(err)
					}
				} else {
					pattern := []byte{'"', 0, 1, '\n', '\r', '\t', 31}
					for i := range body {
						body[i] = pattern[i%len(pattern)]
					}
				}
			}
			message := func(body []byte) json.RawMessage {
				encoded, err := json.Marshal(struct {
					Headers map[string][]string `json:"headers"`
					Body    string              `json:"body"`
				}{map[string][]string{"Content-Type": {"application/octet-stream"}, "X-Request-Id": {"synthetic"}}, EncodeBody(body)})
				if err != nil {
					t.Fatal(err)
				}
				return encoded
			}
			frame := &Exchange{Invocation: "synthetic", Position: 1, Class: "answered",
				Attribution: json.RawMessage(`{"segment":"s"}`), Timing: json.RawMessage(`{"duration_nanoseconds":1000}`),
				Request: message(request), Response: message(response)}
			var out bytes.Buffer
			if err := NewWriter(&out, exchangeBytes).Write(frame); err != nil {
				t.Fatal(err)
			}
			got, err := NewReader(&out, exchangeBytes).Read()
			if err != nil {
				t.Fatal(err)
			}
			exchange, ok := got.(*Exchange)
			if !ok || !reflect.DeepEqual(exchange, frame) {
				t.Fatal("exchange changed during round trip")
			}
			for i, raw := range []json.RawMessage{exchange.Request, exchange.Response} {
				var payload struct {
					Body string `json:"body"`
				}
				if err := json.Unmarshal(raw, &payload); err != nil {
					t.Fatal(err)
				}
				decoded, err := DecodeBody(payload.Body)
				if err != nil || !bytes.Equal(decoded, [][]byte{request, response}[i]) {
					t.Fatalf("body %d changed: %v", i, err)
				}
			}
		})
	}
}

func TestFrameLimitBoundary(t *testing.T) {
	const exchangeBytes = 1
	// A fault object has 27 bytes besides its unescaped cause string.
	const limit = 3145736
	if FrameLimit(exchangeBytes) != limit {
		t.Fatal("unexpected frame limit")
	}
	frame := &Fault{Cause: strings.Repeat("x", limit-27)}
	var out bytes.Buffer
	if err := NewWriter(&out, exchangeBytes).Write(frame); err != nil {
		t.Fatal(err)
	}
	if out.Len() != limit+4 {
		t.Fatalf("wire size %d", out.Len())
	}
	if _, err := NewReader(bytes.NewReader(out.Bytes()), exchangeBytes).Read(); err != nil {
		t.Fatal(err)
	}
	frame.Cause += "x"
	if err := NewWriter(io.Discard, exchangeBytes).Write(frame); err == nil || err.Error() != "relay frame exceeds bound" {
		t.Fatalf("writer: %v", err)
	}
	over := wire(`{"cause":"` + frame.Cause + `","type":"fault"}`)
	if len(over) != limit+5 {
		t.Fatalf("oversized wire size %d", len(over))
	}
	if _, err := NewReader(bytes.NewReader(over), exchangeBytes).Read(); err == nil || err.Error() != "relay frame exceeds bound" {
		t.Fatalf("reader: %v", err)
	}
}
