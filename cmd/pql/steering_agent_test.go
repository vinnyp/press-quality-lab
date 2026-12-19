package main

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
)

func TestLiveTranscriptPromptArrival(t *testing.T) {
	trial := steeringTrial{Observations: agent.Observations{Text: "request"}, Arrivals: []steeringArrival{
		{Channel: "stdout", Text: `{"type":"control_response"}`, Bytes: 28},
		{Channel: "stderr", Text: "launch diagnostic"},
		{Channel: "stdin", Text: "request"},
		{Channel: "stdout", Text: `{"type":"result"}`, Bytes: 18},
	}}
	lines, err := liveSteeringTranscript(1, trial)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 {
		t.Fatalf("lines=%d", len(lines))
	}
	for i, channel := range []string{"stdout", "stderr", "stdin", "stdout"} {
		if lines[i].Channel != channel || lines[i].Seq != uint64(i) {
			t.Fatalf("line %d: %+v", i, lines[i])
		}
	}
	if string(lines[2].Value) != `{"text":"request"}` {
		t.Fatalf("prompt=%s", lines[2].Value)
	}
}

func TestLiveTranscriptStreamBound(t *testing.T) {
	for _, first := range []uint64{67108864, 67108863} {
		trial := steeringTrial{Arrivals: []steeringArrival{
			{Channel: "stdin"},
			{Channel: "stdout", Text: `{}`, Bytes: first},
			{Channel: "stdout", Text: `[]`, Bytes: 2},
			{Channel: "stdout", Text: `0`, Bytes: 1},
			{Channel: "stderr", Text: "diagnostic"},
		}}
		lines, err := liveSteeringTranscript(1, trial)
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 3 || lines[1].Channel != "stdout" || string(lines[1].Value) != `{}` || lines[0].Channel != "stdin" || lines[2].Channel != "stderr" {
			t.Fatalf("kept lines: %+v", lines)
		}
		for i := range lines {
			if lines[i].Seq != uint64(i) {
				t.Fatal("sequence gap")
			}
		}
	}
	trial := steeringTrial{Arrivals: []steeringArrival{{Channel: "stdin"}, {Channel: "stdout", Text: "oversized", Bytes: 67108865}}}
	lines, err := liveSteeringTranscript(1, trial)
	if err != nil || len(lines) != 1 || lines[0].Channel != "stdin" {
		t.Fatalf("oversized line retained: %v %v", lines, err)
	}
}
