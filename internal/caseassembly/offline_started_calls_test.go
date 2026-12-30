//go:build scripted

package caseassembly

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func discoveryRecording(words []any, text string, exit int) any {
	return map[string]any{
		"key": map[string]any{"home": "empty", "words": words},
		"confined": []any{map[string]any{
			"end":    map[string]any{"kind": "exit", "code": exit},
			"stdout": map[string]any{"bytes": len(text), "kept": base64.StdEncoding.EncodeToString([]byte(text))},
			"stderr": map[string]any{"bytes": 0, "kept": ""},
		}},
	}
}

func discoveryCase() Case {
	c := Case{Kind: "judge-checked"}
	c.Input.Mode = "offline"
	return c
}

func TestOfflineDiscoveryCalls(t *testing.T) {
	// QD2: follow a nonzero help's names, deduplicate listed children and
	// exclude help/completion/hidden entries. A seed placeholder is irrelevant.
	behaviour := map[string]any{"invocations": []any{
		discoveryRecording([]any{"--help"}, "Commands:\n  zeta  listed\n  zeta  duplicate\n  alpha  listed\n  help  help\n  completion  completions\n  secret  (hidden) private\n", 2),
		discoveryRecording([]any{"zeta", "--help"}, "Usage: zeta\n", 0),
		discoveryRecording([]any{"alpha", "--help"}, "Usage: alpha\n", 0),
	}}
	want := []any{
		map[string]any{"words": []any{"--help"}, "offline_args": []any{}, "env": []any{}, "home": "empty", "runbook": nil, "step": nil, "computation": nil},
		map[string]any{"words": []any{"alpha", "--help"}, "offline_args": []any{}, "env": []any{}, "home": "empty", "runbook": nil, "step": nil, "computation": nil},
		map[string]any{"words": []any{"zeta", "--help"}, "offline_args": []any{}, "env": []any{}, "home": "empty", "runbook": nil, "step": nil, "computation": nil},
	}
	got, err := OfflineDiscoveryCalls(discoveryCase(), map[string]any{"seed": map[string]any{"placeholder": "Supply a seed."}}, behaviour)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
}

func TestOfflineDiscoveryNoCalls(t *testing.T) {
	for _, row := range []struct {
		name   string
		kind   string
		mode   string
		binary any
	}{
		{"derivation", "derivation-only", "offline", "bin/subject"},
		{"live", "judge-checked", "live", "bin/subject"},
		{"placeholder", "judge-checked", "offline", map[string]any{"placeholder": "Supply the binary."}},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := discoveryCase()
			c.Kind, c.Input.Mode = row.kind, row.mode
			got, err := OfflineDiscoveryCalls(c, map[string]any{"binary": row.binary}, nil)
			if err != nil || !reflect.DeepEqual(got, []any{}) {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}

func TestOfflineDiscoveryChildren(t *testing.T) {
	for _, heading := range []string{"Available Commands:", "Additional Commands:", "Widget Commands:", "COMMANDS:", "Commands:", "SUBCOMMANDS:"} {
		got := offlineDiscoveryChildren(heading + "\n  first, alias  description\n  second\t[hidden] private\n  third  HIDDEN private\n\n  outside  ignored\n")
		if !reflect.DeepEqual(got, []string{"first"}) {
			t.Fatalf("%q: %v", heading, got)
		}
	}
	if got := offlineDiscoveryChildren("Commands:\r\n  cr  ignored\n"); len(got) != 0 {
		t.Fatal("carriage return discarded", got)
	}
}

func TestOfflineDiscoveryMissingObservation(t *testing.T) {
	got, err := OfflineDiscoveryCalls(discoveryCase(), nil, nil)
	if got != nil || err == nil || err.Error() != "discovery recording lacks request: [--help]" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestOfflineDiscoveryDepthStopsSiblings(t *testing.T) {
	// QD2: the attempt to descend to word 65 stops the whole walk.
	runs := []any{discoveryRecording([]any{"--help"}, "Commands:\n  deep  branch\n  sibling  must not start\n", 0)}
	words := []any{}
	for depth := 1; depth <= 64; depth++ {
		words = append(words, "deep")
		runs = append(runs, discoveryRecording(append(slices.Clone(words), "--help"), "Commands:\n  deep  branch\n", 0))
	}
	got, err := OfflineDiscoveryCalls(discoveryCase(), nil, map[string]any{"invocations": runs})
	if err != nil || len(got) != 65 {
		t.Fatalf("got %d calls, %v", len(got), err)
	}
}

func TestOfflineDiscoveryRequestBound(t *testing.T) {
	var text strings.Builder
	text.WriteString("Commands:\n")
	runs := []any{}
	for n := 0; n < 4096; n++ {
		name := fmt.Sprintf("child%04d", n)
		fmt.Fprintf(&text, "  %s  child\n", name)
		runs = append(runs, discoveryRecording([]any{name, "--help"}, "leaf\n", 0))
	}
	runs = append(runs, discoveryRecording([]any{"--help"}, text.String(), 0))
	got, err := OfflineDiscoveryCalls(discoveryCase(), nil, map[string]any{"invocations": runs})
	if err != nil || len(got) != 4096 {
		t.Fatalf("got %d calls, %v", len(got), err)
	}
}
