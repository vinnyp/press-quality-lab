package plan

import (
	"reflect"
	"testing"
)

// QE7: offline not_run and surface marks are omitted in other modes.
func TestJudgeRequiredMarks(t *testing.T) {
	for _, row := range []struct {
		name            string
		words           Array
		commands        Array
		probe           any
		mode            Mode
		remote, surface bool
	}{
		{name: "discovery", probe: "discovery", surface: true},
		{name: "undeclared bare", words: Array{}, surface: true},
		{name: "undeclared bare arguments", words: Array{"--version"}, surface: true},
		{name: "declared bare", words: Array{}, commands: Array{Object{"words": Array{}}}},
		{name: "local command", words: Array{"read"}, commands: Array{Object{"words": Array{"read"}}}},
		{name: "flag help", words: Array{"read", "--help"}, commands: Array{Object{"words": Array{"read"}}}, surface: true},
		{name: "short help", words: Array{"read", "-h"}, commands: Array{Object{"words": Array{"read"}}}, surface: true},
		{name: "first help", words: Array{"help", "read"}, surface: true},
		{name: "after command help", words: Array{"read", "help"}, commands: Array{Object{"words": Array{"read"}}}, surface: true},
		{name: "argument help", words: Array{"read", "42", "help"}, commands: Array{Object{"words": Array{"read"}}}},
		{name: "remote", words: Array{"read"}, commands: Array{Object{"words": Array{"read"}}}, remote: true},
		{name: "no calls"},
		{name: "live", probe: "discovery", mode: LiveMode, remote: true},
		{name: "replay", probe: "discovery", mode: ReplayMode, remote: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := Check{Mode: row.mode, Subject: Object{"commands": row.commands}, Required: Object{"id": "id", "kind": "plain"}, Preimage: Object{"probe": row.probe}, Remote: CallMark{LeftOut: row.remote}}
			if row.words != nil {
				ch.Keys = []Object{{"words": row.words, "offline_args": Array{"--help"}}}
			}
			original := Object{"id": "id", "kind": "plain"}
			expected := Object{"id": "id", "kind": "plain"}
			if row.surface {
				expected["surface"] = true
			}
			if row.remote && !row.mode.IsLive() {
				expected["not_run"] = "remote"
			}
			got := JudgeRequired(ch)
			if !reflect.DeepEqual(got, expected) || !reflect.DeepEqual(ch.Required, original) {
				t.Fatalf("got %v want %v original %v", got, expected, ch.Required)
			}
		})
	}
}

// QE7: marks apply only to plain offline checks.
func TestOnlyPlainOfflineChecksGetMarks(t *testing.T) {
	for _, kind := range []string{"prompt", "comparison"} {
		ch := Check{Required: Object{"kind": kind}, Preimage: Object{"probe": "discovery"}, Remote: CallMark{LeftOut: true}}
		if got := JudgeRequired(ch); !reflect.DeepEqual(got, ch.Required) {
			t.Fatal(got)
		}
	}
}

// QE7: ordinary controls and computations do not make a check surface.
func TestSurfaceJudgedCallsOnly(t *testing.T) {
	ch := Check{Subject: Object{"commands": Array{Object{"words": Array{"read"}}}}, Required: Object{"kind": "plain"}, Preimage: Object{"probe": "unknown_flag"}, Keys: []Object{{"words": Array{"read"}}, {"words": Array{"read", "--help"}}}}
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
		ch.Preimage["probe"] = probe
		if JudgeRequired(ch)["surface"] != true {
			t.Fatal(probe, "control counted as judged call")
		}
	}
	ch.Preimage["probe"] = "planted_secret"
	if _, ok := JudgeRequired(ch)["surface"]; ok {
		t.Fatal("mixed surface and ordinary calls marked surface")
	}
	ch.Keys = []Object{{"computation": Array{"helper"}}}
	if _, ok := JudgeRequired(ch)["surface"]; ok {
		t.Fatal("computation marked surface")
	}
}

// QE7: confirmation and read-back calls are controls, not judged calls.
func TestRefusalSurfaceIgnoresControls(t *testing.T) {
	ch := Check{Subject: Object{"commands": Array{Object{"words": Array{"erase"}}}}, Required: Object{"kind": "plain"}, Preimage: Object{"probe": "refusal"}, Keys: []Object{
		{"words": Array{"erase", "--help"}, "refusal": Object{"role": "unconfirmed"}},
		{"words": Array{"erase", "--yes"}, "refusal": Object{"role": "confirmed"}},
		{"words": Array{"read"}, "refusal": Object{"role": "read_back"}},
	}}
	if JudgeRequired(ch)["surface"] != true {
		t.Fatal("refusal controls counted as judged calls")
	}
}
