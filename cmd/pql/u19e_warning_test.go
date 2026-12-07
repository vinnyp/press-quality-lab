package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestModeWarnings(t *testing.T) {
	// QL45: mode warning follows QA5 even for planning and later refusals.
	const computation = "Warning: grading another person's subject file runs their computations on this machine."
	for _, command := range []string{"grade", "anchor"} {
		for _, mode := range []string{"live", "replay"} {
			warning := "Warning: in replay, the subject and the computations run unconfined with the user's privileges."
			if mode == "live" {
				warning = "Warning: in live, the subject and the computations run unconfined with the user's privileges and with the real key."
			}
			for _, plan := range []bool{false, true} {
				if mode == "replay" && plan {
					continue
				}
				suffix := "Refused"
				if plan {
					suffix = "Plan"
				}
				t.Run(command+mode+suffix, func(t *testing.T) {
					var out, diagnostic bytes.Buffer
					args := []string{command, filepath.Join(t.TempDir(), "missing.json"), "--mode", mode}
					if mode == "replay" {
						args = append(args, "--replay-from", "missing")
					}
					if plan {
						args = append(args, "--plan-only")
					}
					code := run(args, bytes.NewReader(nil), &out, &diagnostic)
					if code != 2 || !strings.Contains(diagnostic.String(), computation+"\n"+warning+"\n") {
						t.Fatalf("exit %d stderr %q", code, diagnostic.String())
					}
				})
			}
			t.Run(command+mode+"Help", func(t *testing.T) {
				var out, diagnostic bytes.Buffer
				code := run([]string{command, "--help"}, bytes.NewReader(nil), &out, &diagnostic)
				if code != 0 || !strings.Contains(out.String(), warning+"\n") {
					t.Fatalf("exit %d help %q", code, out.String())
				}
			})
		}
	}
}

func TestScopeModeHelp(t *testing.T) {
	// QL1: distinguish the offline list from the two live/replay forms.
	for _, name := range []string{"grade", "anchor"} {
		t.Run(name, func(t *testing.T) {
			command := collectionCommandDecision(name, nil, nil)
			const want = "Comma-separated scope tokens offline; conformance or conformance+destructive in live and replay"
			if got := command.Flags().Lookup("scope").Usage; got != want {
				t.Fatalf("scope help %q, want %q", got, want)
			}
		})
	}
}
