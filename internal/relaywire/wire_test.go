package relaywire

import (
	"bytes"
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
	frame := &Fault{Cause: strings.Repeat("x", 65509)}
	var out bytes.Buffer
	if err := NewWriter(&out, 0).Write(frame); err != nil {
		t.Fatal(err)
	}
	if len(out.Bytes()) != 65540 {
		t.Fatalf("boundary size %d", out.Len())
	}
	if _, err := NewReader(bytes.NewReader(out.Bytes()), 0).Read(); err != nil {
		t.Fatal(err)
	}
	frame.Cause += "x"
	if err := NewWriter(io.Discard, 0).Write(frame); err == nil || err.Error() != "relay frame exceeds bound" {
		t.Fatalf("writer: %v", err)
	}
	over := wire(`{"cause":"` + strings.Repeat("x", 65510) + `","type":"fault"}`)
	if _, err := NewReader(bytes.NewReader(over), 0).Read(); err == nil || err.Error() != "relay frame exceeds bound" {
		t.Fatalf("reader: %v", err)
	}
}
