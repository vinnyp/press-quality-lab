//go:build !scripted

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestU18ReleaseSeamRefusal(t *testing.T) {
	savedGrade, savedAnchor := runGrade, runAnchor
	t.Cleanup(func() { runGrade, runAnchor = savedGrade, savedAnchor })
	called := false
	runGrade = func(commandOptions) error { called = true; return nil }
	runAnchor = runGrade
	for _, command := range []string{"grade", "anchor"} {
		t.Run(command, func(t *testing.T) {
			for _, mode := range []string{"live", "replay"} {
				t.Run(mode, func(t *testing.T) {
					var out, diagnostic bytes.Buffer
					args := []string{command, "absent", "--mode", mode, "--json"}
					if mode == "replay" {
						args = append(args, "--replay-from", "set")
					}
					called = false
					if code := run(args, strings.NewReader(""), &out, &diagnostic); code != 0 || !called {
						t.Fatalf("parse control: code %d called %v: %s", code, called, diagnostic.String())
					}
					called = false
					out.Reset()
					diagnostic.Reset()
					code := run(append(args, "--seam", "known-fast=over"), strings.NewReader(""), &out, &diagnostic)
					if code != 2 || called || !strings.Contains(diagnostic.String(), `"refusal":{"cause":"mode_usage","rule":"QL58"}`) {
						t.Fatalf("code %d: %s", code, diagnostic.String())
					}
				})
			}
		})
	}
}

func TestReleaseClockSeamRefusal(t *testing.T) {
	saved := runGrade
	t.Cleanup(func() { runGrade = saved })
	called := false
	runGrade = func(commandOptions) error { called = true; return nil }
	var out, diagnostic bytes.Buffer
	args := []string{"grade", "absent", "--mode", "live", "--json"}
	if code := run(args, strings.NewReader(""), &out, &diagnostic); code != 0 || !called {
		t.Fatalf("control: %d %s", code, diagnostic.String())
	}
	called = false
	diagnostic.Reset()
	code := run(append(args, "--seam", "clock=2026-12-13T00:00:00Z"), strings.NewReader(""), &out, &diagnostic)
	if code != 2 || called || !strings.Contains(diagnostic.String(), `"rule":"QL58"`) {
		t.Fatalf("released clock seam: code=%d called=%v diagnostic=%s", code, called, diagnostic.String())
	}
}
