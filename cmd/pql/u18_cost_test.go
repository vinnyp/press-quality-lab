package main

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestU18CostBeforeRelay(t *testing.T) {
	s := &liveCommandSource{summary: strictjson.Object{"complete": false}}
	got := s.LiveSummary()
	v, exists := got["cost_report"]
	if !exists || v != nil {
		t.Fatalf("before relay cost: %v", got)
	}
}
