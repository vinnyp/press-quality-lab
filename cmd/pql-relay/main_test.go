package main

import (
	"io"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestConfigReadyAndEOF(t *testing.T) {
	input, parent := io.Pipe()
	output, child := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- run(input, child) }()
	defer func() {
		if err := parent.Close(); err != nil {
			t.Error(err)
		}
		if err := output.Close(); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
		if err := input.Close(); err != nil {
			t.Error(err)
		}
		if err := child.Close(); err != nil {
			t.Error(err)
		}
	}()
	config := &relaywire.Config{Mode: "live", Origin: "https://example.invalid", Bounds: relaywire.Bounds{ExchangeBytes: 1024, ExchangeNanoseconds: 1000000000, MaxHeaderBytes: 4096}}
	if err := relaywire.NewWriter(parent, 0).Write(config); err != nil {
		t.Fatal(err)
	}
	frame, err := relaywire.NewReader(output, 1024).Read()
	if err != nil {
		t.Fatal(err)
	}
	ready, ok := frame.(*relaywire.Ready)
	if !ok || ready.Port < 1 || ready.Port > 65535 {
		t.Fatalf("invalid ready: %#v", frame)
	}
}
