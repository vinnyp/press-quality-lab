package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestU18CommandSurface(t *testing.T) {
	savedGrade, savedAnchor := runGrade, runAnchor
	t.Cleanup(func() { runGrade, runAnchor = savedGrade, savedAnchor })
	for _, command := range []string{"grade", "anchor"} {
		t.Run(command, func(t *testing.T) {
			for _, mode := range []string{"offline", "live", "plan", "replay"} {
				t.Run(mode, func(t *testing.T) {
					base := []string{command, "absent", "--json", "--mode", mode}
					if mode == "plan" {
						base = []string{command, "absent", "--json", "--mode", "live", "--plan-only"}
					}
					if mode == "replay" {
						base = append(base, "--replay-from", "set")
					}
					called := false
					runGrade = func(commandOptions) error { called = true; return nil }
					runAnchor = runGrade
					check := func(t *testing.T, args []string, code int, rule, cause string) {
						t.Helper()
						called = false
						var out, diagnostic bytes.Buffer
						got := run(args, strings.NewReader(""), &out, &diagnostic)
						if got != code || called != (code == 0) {
							t.Fatalf("%v: code %d called %v: %s", args, got, called, diagnostic.String())
						}
						if code == 64 && rule == "" {
							if !strings.Contains(diagnostic.String(), cause) {
								t.Fatal(diagnostic.String())
							}
							return
						}
						if code != 0 && !strings.Contains(diagnostic.String(), fmt.Sprintf(`"refusal":{"cause":%q,"rule":%q}`, cause, rule)) {
							t.Fatal(diagnostic.String())
						}
					}
					check(t, base, 0, "", "")
					var flags [][]string
					if mode == "offline" {
						flags = [][]string{{"--plan-only"}, {"--approve", "value"}, {"--record-to", "set"}, {"--replay-from", "set"}, {"--seam", "known-fast=over"}}
					} else {
						flags = [][]string{{"--verifier", "scripted"}, {"--verifier", "unknown"}, {"--host", "host"}, {"--behaviour", "record"}, {"--named-list", "list"}, {"--scope", "destructive"}, {"--scope", "conformance,destructive"}}
						if mode == "replay" {
							flags = append(flags, []string{"--plan-only"}, []string{"--approve", "value"}, []string{"--record-to", "set"})
						} else {
							flags = append(flags, []string{"--replay-from", "set"})
						}
						if mode == "plan" {
							flags = append(flags, []string{"--approve", "value"})
							if command == "grade" {
								flags = append(flags, []string{"--baseline", "baseline"})
							} else {
								flags = append(flags, []string{"--retired", "retired"}, []string{"--accept", "accepted"})
							}
						}
					}
					for i, flag := range flags {
						t.Run(fmt.Sprintf("cell%d", i), func(t *testing.T) {
							if newCollectionCommand(command).Flags().Lookup(strings.TrimPrefix(flag[0], "--")) == nil {
								check(t, append(append([]string{}, base...), flag...), 64, "", "unknown flag: "+flag[0])
							} else {
								check(t, append(append([]string{}, base...), flag...), 2, "QL1", "mode_usage")
							}
						})
					}
				})
			}
			for _, row := range []struct {
				name, mode, cause string
				code              int
			}{{"unknown", "unknown", "unknown_mode", 64}, {"missing_set", "replay", "mode_usage", 2}} {
				t.Run(row.name, func(t *testing.T) {
					var out, diagnostic bytes.Buffer
					code := run([]string{command, "absent", "--json", "--mode", row.mode}, strings.NewReader(""), &out, &diagnostic)
					if code != row.code || !strings.Contains(diagnostic.String(), fmt.Sprintf(`"refusal":{"cause":%q,"rule":"QL1"}`, row.cause)) {
						t.Fatalf("code %d: %s", code, diagnostic.String())
					}
				})
			}
		})
	}
}
