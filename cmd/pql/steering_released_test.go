//go:build !scripted

package main

import (
	"bytes"
	"strings"
	"testing"
)

// QL58, QL59: released builds parse and classify each scripted flag in every mode.
func TestReleasedSteeringFlags(t *testing.T) {
	savedGrade, savedAnchor := runGrade, runAnchor
	t.Cleanup(func() { runGrade, runAnchor = savedGrade, savedAnchor })
	entered := false
	runGrade = func(commandOptions) error { entered = true; return nil }
	runAnchor = runGrade

	for _, command := range []string{"grade", "anchor"} {
		for _, mode := range []string{"offline", "live", "replay"} {
			var controlOut, controlDiagnostic bytes.Buffer
			control := []string{command, "absent", "--mode", mode, "--scope", "conformance", "--json"}
			if mode == "replay" {
				control = append(control, "--replay-from", "set")
			}
			entered = false
			if code := run(control, strings.NewReader(""), &controlOut, &controlDiagnostic); code != 0 || !entered {
				t.Fatalf("valid %s %s control: %d %s", command, mode, code, controlDiagnostic.String())
			}
			entered = false

			for _, flag := range []string{"agent", "agent-script", "trial-store"} {
				for _, scope := range []string{"conformance", "steering"} {
					t.Run(command+"_"+mode+"_"+strings.ReplaceAll(flag, "-", "_")+"_"+scope, func(t *testing.T) {
						var out, diag bytes.Buffer
						args := []string{command, "absent", "--mode", mode, "--scope", scope, "--" + flag, "scripted", "--json"}
						if mode == "replay" {
							args = append(args, "--replay-from", "set")
						}
						code := run(args, strings.NewReader(""), &out, &diag)
						rule := "QL58"
						if scope == "steering" && mode != "live" {
							rule = "QL1"
						}
						if entered || code != 2 || !strings.Contains(diag.String(), `"refusal":{"cause":"mode_usage","rule":"`+rule+`"}`) {
							t.Fatalf("code=%d %s", code, diag.String())
						}
					})
				}
			}
		}
	}
}

// DR6, DKD4: a released build states a plan for each live steering scope, and
// still refuses a scope the sealed specifications list.
func TestReleasedSteeringPlanScopes(t *testing.T) {
	savedGrade, savedAnchor := runGrade, runAnchor
	t.Cleanup(func() { runGrade, runAnchor = savedGrade, savedAnchor })
	entered := false
	runGrade = func(commandOptions) error { entered = true; return nil }
	runAnchor = runGrade
	for _, command := range []string{"grade", "anchor"} {
		for _, row := range []struct {
			scope  string
			accept bool
		}{
			{"steering", true}, {"conformance+steering", true}, {"conformance+destructive+steering", true},
			{"destructive+steering", false}, {"compare+steering", false}, {"compare", false},
		} {
			t.Run(command+"_"+strings.ReplaceAll(row.scope, "+", "_"), func(t *testing.T) {
				entered = false
				var out, diagnostic bytes.Buffer
				args := []string{command, "absent", "--mode", "live", "--plan-only", "--json", "--scope", row.scope}
				code := run(args, strings.NewReader(""), &out, &diagnostic)
				if row.accept {
					if code != 0 || !entered || strings.Contains(diagnostic.String(), `"cause":"mode_usage"`) {
						t.Fatalf("released plan refused: code=%d entered=%v %s", code, entered, diagnostic.String())
					}
					return
				}
				if code != 2 || entered || out.Len() != 0 || !strings.Contains(diagnostic.String(), `"refusal":{"cause":"mode_usage","rule":"QL1"}`) {
					t.Fatalf("plan refusal: code=%d entered=%v out=%s diagnostic=%s", code, entered, out.String(), diagnostic.String())
				}
			})
		}
	}
}
