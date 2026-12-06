//go:build !scripted

package main

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"strings"
	"testing"
)

func TestReleaseRefusesConfigSeam(t *testing.T) {
	var input, output bytes.Buffer
	config := &relaywire.Config{Mode: "live", Origin: "https://example.invalid", Prefix: "0123456789abcdef0123456789abcdef", Seams: json.RawMessage(`{"exchange-bound":"1"}`)}
	if err := relaywire.NewWriter(&input, 0).Write(config); err != nil {
		t.Fatal(err)
	}
	err := run(&input, &output)
	if err == nil || !strings.Contains(err.Error(), "release relay refuses seams") || output.Len() != 0 {
		t.Fatalf("seam refusal %v output %d", err, output.Len())
	}
}
