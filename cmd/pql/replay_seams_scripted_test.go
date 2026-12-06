//go:build scripted

package main

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReplayIgnoresExchangeBoundSeam(t *testing.T) {
	cfg, _, _, err := buildReplayConfig(commandOptions{Mode: "replay", Seams: []string{"exchange-bound=1"}}, grade.Planned{Subject: replayConfigSubject()}, record.NewMasker(nil, nil), &recording.ReplaySet{Facts: strictjson.Object{"synthetic": strictjson.Object{"loopback_identity": true, "synthetic_credentials": true}}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bounds.ExchangeBytes != 8<<20 {
		t.Fatalf("replay request bound=%d", cfg.Bounds.ExchangeBytes)
	}
	seams, ok := strictjson.Read(cfg.Seams, strictjson.Bounds{Bytes: 1024, Depth: 8, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("seam configuration")
	}
	object, ok := seams.(strictjson.Object)
	if !ok {
		t.Fatal("seam object")
	}
	if _, exists := object["exchange-bound"]; exists {
		t.Fatal("replay forwarded bound seam")
	}
}
