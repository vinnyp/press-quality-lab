package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestLiveModeFlags(t *testing.T) {
	saved := runGrade
	t.Cleanup(func() { runGrade = saved })
	for _, row := range []struct {
		name  string
		flags []string
		code  int
		mode  string
	}{
		{"default", nil, 0, "offline"},
		{"offline", []string{"--mode", "offline"}, 0, "offline"},
		{"live", []string{"--mode", "live", "--scope", "conformance+destructive"}, 0, "live"},
		{"unknown", []string{"--mode", "other"}, 64, ""},
		{"scope", []string{"--mode", "live", "--scope", "destructive"}, 2, ""},
		{"offline-plan", []string{"--plan-only"}, 2, ""},
		{"offline-approval", []string{"--approve", "approval"}, 2, ""},
		{"live-verifier", []string{"--mode", "live", "--verifier", "real"}, 2, ""},
		{"live-host", []string{"--mode", "live", "--host", "host"}, 2, ""},
		{"live-behaviour", []string{"--mode", "live", "--behaviour", "record"}, 2, ""},
		{"live-named-list", []string{"--mode", "live", "--named-list", "list"}, 2, ""},
		{"plan-approval", []string{"--mode", "live", "--plan-only", "--approve", "approval"}, 2, ""},
		{"replay-unimplemented", []string{"--mode", "replay"}, 2, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			reached := false
			runGrade = func(o commandOptions) error {
				reached = true
				if o.Mode != row.mode {
					t.Fatalf("mode %q; want %q", o.Mode, row.mode)
				}
				return nil
			}
			var out, diagnostic bytes.Buffer
			args := append([]string{"grade", "absent", "--json"}, row.flags...)
			code := run(args, strings.NewReader(""), &out, &diagnostic)
			if code != row.code || reached != (row.code == 0) {
				t.Fatalf("code %d reached %v: %s", code, reached, diagnostic.String())
			}
			if row.code != 0 {
				cause := "mode_usage"
				if row.code == 64 {
					cause = "unknown_mode"
				}
				if !strings.Contains(diagnostic.String(), `"refusal":{"cause":"`+cause+`","rule":"QL1"}`) {
					t.Fatal(diagnostic.String())
				}
			}
		})
	}
}
