package main

import (
	"bytes"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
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
		{"offline-record-to", []string{"--mode", "offline", "--record-to", "x"}, 2, ""},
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
		{"offline-seam", []string{"--seam", "known-fast=over"}, 2, ""},
		{"scope-seam", []string{"--mode", "live", "--scope", "destructive", "--seam", "unknown=true"}, 2, ""},
		{"mode-flag-seam", []string{"--mode", "live", "--host", "host", "--seam", "unknown=true"}, 2, ""},
		{"plan-seam", []string{"--mode", "live", "--plan-only", "--approve", "x", "--seam", "unknown=true"}, 2, ""},
		{"replay-unimplemented", []string{"--mode", "replay"}, 2, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			unknown := ""
			for _, flag := range []string{"verifier", "host", "behaviour", "named-list"} {
				for _, arg := range row.flags {
					if arg == "--"+flag && newCollectionCommand("grade").Flags().Lookup(flag) == nil {
						unknown = flag
						row.code = 64
					}
				}
			}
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
			if unknown != "" {
				if !strings.Contains(diagnostic.String(), "unknown flag: --"+unknown) {
					t.Fatal(diagnostic.String())
				}
				return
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

func TestLiveYes(t *testing.T) {
	for _, row := range []struct {
		input string
		yes   bool
	}{
		{"yes\n", true}, {"yes", false}, {"yes \n", false}, {"yess", false}, {"no", false}, {"no\n", false}, {"y\n", false}, {"", false},
	} {
		yes, err := liveYes(strings.NewReader(row.input))
		if err != nil || yes != row.yes {
			t.Fatalf("%q: %v %v", row.input, yes, err)
		}
	}
}

func TestLivePreflightError(t *testing.T) {
	cause := errors.New("synthetic detail")
	for _, kind := range []string{"relay_unusable", "relay_bind", "copy_changed", "other"} {
		input := &unconfined.RelayRefusal{Cause: kind, Err: cause}
		got := livePreflightError(input)
		var classified *grade.Error
		if !errors.Is(got, cause) || errors.As(got, &classified) != (kind == "relay_unusable") {
			t.Fatalf("%s lost cause or misclassified: %v", kind, got)
		}
		if classified != nil && (classified.Code != 70 || classified.Rule != "QL29" || classified.Cause != "relay_unusable") {
			t.Fatal(classified)
		}
	}
	if livePreflightError(cause) != cause {
		t.Fatal("internal error was replaced")
	}
}

func TestLiveAnchorMode(t *testing.T) {
	saved := runAnchor
	t.Cleanup(func() { runAnchor = saved })
	called := false
	runAnchor = func(o commandOptions) error {
		called = true
		if o.Mode != "live" || !o.PlanOnly {
			t.Fatal(o)
		}
		return nil
	}
	var out, diagnostic bytes.Buffer
	code := run([]string{"anchor", "absent", "--mode", "live", "--plan-only"}, strings.NewReader(""), &out, &diagnostic)
	if code != 0 || !called {
		t.Fatalf("%d %v %s", code, called, diagnostic.String())
	}
}
