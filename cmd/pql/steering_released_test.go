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

// QL1, QL59, QL60: a released build cannot state a plan for a steering scope.
func TestReleasedSteeringPlanRefusal(t *testing.T) {
	savedGrade, savedAnchor := runGrade, runAnchor
	t.Cleanup(func() { runGrade, runAnchor = savedGrade, savedAnchor })
	entered := false
	runGrade = func(commandOptions) error { entered = true; return nil }
	runAnchor = runGrade
	for _, command := range []string{"grade", "anchor"} {
		var out, diagnostic bytes.Buffer
		control := []string{command, "absent", "--mode", "live", "--plan-only", "--json", "--scope", "conformance"}
		entered = false
		if code := run(control, strings.NewReader(""), &out, &diagnostic); code != 0 || !entered {
			t.Fatalf("accepted plan control: %d %s", code, diagnostic.String())
		}
		for _, scope := range []string{"steering", "conformance+steering", "conformance+destructive+steering"} {
			t.Run(command+"_"+strings.ReplaceAll(scope, "+", "_"), func(t *testing.T) {
				entered = false
				var out, diagnostic bytes.Buffer
				args := append(append([]string{}, control[:len(control)-1]...), scope)
				code := run(args, strings.NewReader(""), &out, &diagnostic)
				if code != 2 || entered || out.Len() != 0 || !strings.Contains(diagnostic.String(), `"refusal":{"cause":"mode_usage","rule":"QL1"}`) || !strings.Contains(diagnostic.String(), `"steering":null`) {
					t.Fatalf("plan refusal: code=%d entered=%v out=%s diagnostic=%s", code, entered, out.String(), diagnostic.String())
				}
			})
		}
	}
}
