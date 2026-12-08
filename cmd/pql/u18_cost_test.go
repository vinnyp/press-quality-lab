package main

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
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

func TestU18InvocationTargetForms(t *testing.T) {
	for _, invocation := range []any{strictjson.Object{"words": strictjson.Array{"list"}}, map[string]any{"words": strictjson.Array{"list"}}} {
		got := liveInvocationWords(nil, nil, observe.Spec{Preimage: map[string]any{"invocation": invocation}})
		if string(strictjson.Write(got)) != "[\"list\"]\n" {
			t.Fatalf("target lost for %T: %v", invocation, got)
		}
	}
}

func TestU18CostTargets(t *testing.T) {
	subject := plan.Object{"live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"read"}}, plan.Object{"words": plan.Array{"read", "one"}}}}}
	for _, row := range []struct {
		name   string
		window relaywire.Open
		key    strictjson.Object
		want   string
	}{
		{"Command", relaywire.Open{Command: `["read"]`}, nil, `{"words":["read"]}`},
		{"AuthoredArguments", relaywire.Open{Command: `["read","one","item"]`}, nil, `{"words":["read","one"]}`},
		{"Enumeration", relaywire.Open{Engine: true, Command: `["read"]`}, nil, `{"engine":"enumeration"}`},
		{"ServerStart", relaywire.Open{Server: "server"}, nil, `{"engine":"server_start"}`},
		{"Tool", relaywire.Open{Server: "server", Tool: true}, strictjson.Object{"tool": "lookup"}, `{"tool":"lookup"}`},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := string(strictjson.Write(liveCostTarget(row.window, row.key, subject))); got != row.want+"\n" {
				t.Fatalf("target %s want %s", got, row.want)
			}
		})
	}
}

func TestU18CostKeyDepth(t *testing.T) {
	data := []byte(`{"arguments":` + strings.Repeat(`{"nested":`, 100) + `null` + strings.Repeat(`}`, 100) + `,"tool":"lookup"}`)
	if key, err := liveCostKey(data); err != nil || key["tool"] != "lookup" {
		t.Fatalf("tool attribution lost: %v", key)
	}
}

func TestU18CostKeyNumbers(t *testing.T) {
	for _, value := range []string{"0", "1.25", "1e100"} {
		data := []byte(`{"arguments":{"quantity":` + value + `},"tool":"lookup"}`)
		if key, err := liveCostKey(data); err != nil || key["tool"] != "lookup" {
			t.Fatalf("numeric argument lost tool attribution: %v", key)
		}
	}
}

func TestU18CostKeyInvalid(t *testing.T) {
	if key, err := liveCostKey([]byte(`{"tool":"lookup"}`)); err != nil || key["tool"] != "lookup" {
		t.Fatal(key, err)
	}
	for _, data := range [][]byte{nil, []byte(`{`), []byte(`null`)} {
		if _, err := liveCostKey(data); err == nil {
			t.Fatalf("accepted invalid attribution: %q", data)
		}
	}
}
