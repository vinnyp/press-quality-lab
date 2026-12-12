package gatewaywire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func literal(body string) []byte {
	b := make([]byte, 4+len(body))
	binary.BigEndian.PutUint32(b, uint32(len(body)))
	copy(b[4:], body)
	return b
}
func TestHelloStrict(t *testing.T) {
	good := `{"token":"synthetic","build_id":"build_a","version":1}`
	for _, row := range []struct {
		name, body string
		limit      uint32
		want       error
	}{
		{"valid", good, 1024, nil},
		{"unknown", `{"token":"synthetic","build_id":"build_a","version":1,"extra":0}`, 1024, ErrHello},
		{"missing", `{"token":"synthetic","version":1}`, 1024, ErrHello},
		{"trailing", good + ` {}`, 1024, ErrHello},
		{"oversized", good, uint32(len(good) - 1), ErrFrameBound},
		{"at_limit", good, uint32(len(good)), nil},
		{"duplicate", `{"token":"synthetic","token":"synthetic","build_id":"build_a","version":1}`, 1024, ErrHello},
		{"null", `{"token":null,"build_id":"build_a","version":1}`, 1024, ErrHello},
	} {
		t.Run(row.name, func(t *testing.T) {
			h, err := ReadHello(bytes.NewReader(literal(row.body)), row.limit)
			if !errors.Is(err, row.want) {
				t.Fatalf("want %v, got %v", row.want, err)
			}
			if row.want == nil && h != (Hello{"synthetic", "build_a", 1}) {
				t.Fatalf("hello %+v", h)
			}
		})
	}
	var out bytes.Buffer
	if err := WriteHello(&out, Hello{"synthetic", "build_a", 1}, 1024); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), literal(good)) {
		t.Fatalf("hello bytes %q", out.Bytes())
	}
}
func TestCopyFrames(t *testing.T) {
	body := " {\"jsonrpc\":\"2.0\", \"id\":1e0,\"method\":\"synthetic\"} \n"
	input := append(literal(body), literal(`{"result":null}`)...)
	var out bytes.Buffer
	if err := CopyFrames(&out, bytes.NewReader(input), 1024); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), input) {
		t.Fatalf("message bytes changed: %q", out.Bytes())
	}
	if err := CopyFrames(io.Discard, bytes.NewReader(input[:len(input)-1]), 1024); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated: %v", err)
	}
	if err := CopyFrames(io.Discard, bytes.NewReader(literal("payload")[:4]), 1024); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("missing payload: want unexpected EOF, got %v", err)
	}
	if err := WriteFrame(io.Discard, []byte("123"), 2); !errors.Is(err, ErrFrameBound) {
		t.Fatalf("write bound: %v", err)
	}
}
