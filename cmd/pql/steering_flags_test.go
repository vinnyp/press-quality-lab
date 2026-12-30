package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// QL1, QL59, QL60: scope refusals happen before subject access and report their cause.
func TestSteeringScopeRefusals(t *testing.T) {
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

			for _, scope := range []string{"steering", "conformance+steering", "conformance+destructive+steering", "destructive+steering", "compare+steering"} {
				t.Run(command+"_"+mode+"_"+strings.ReplaceAll(scope, "+", "_"), func(t *testing.T) {
					entered = false
					var out, diagnostic bytes.Buffer
					args := []string{command, "absent", "--mode", mode, "--scope", scope, "--json"}
					if mode == "replay" {
						args = append(args, "--replay-from", "set")
					}
					code := run(args, strings.NewReader(""), &out, &diagnostic)
					var report map[string]any
					lines := strings.Split(strings.TrimSpace(diagnostic.String()), "\n")
					if err := json.Unmarshal([]byte(lines[len(lines)-1]), &report); err != nil {
						t.Fatal(err)
					}
					if mode == "live" && (scope == "steering" || scope == "conformance+steering" || scope == "conformance+destructive+steering") {
						if code != 0 || !entered || report["refusal"] != nil || out.Len() != 0 {
							t.Fatalf("accepted live scope: code=%d entered=%v report=%v", code, entered, report)
						}
						return
					}
					refusal, ok := report["refusal"].(map[string]any)
					if !ok {
						t.Fatalf("missing refusal: %v", report)
					}
					if entered || code != 2 || refusal["rule"] != "QL1" || refusal["cause"] != "mode_usage" || report["standing"] != map[bool]any{true: nil, false: "not_determined"}[mode == "offline"] || report["host"] != "not_determined" || report["live"] != nil || out.Len() != 0 {
						t.Fatalf("code=%d out=%s report=%v", code, out.String(), report)
					}
					_, present := report["steering"]
					if present != (mode == "live") || report["steering"] != nil {
						t.Fatalf("steering presence: %v", report)
					}
				})
			}
		}
	}
}
