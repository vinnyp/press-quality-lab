package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestStandingSentenceContract(t *testing.T) {
	b, err := os.ReadFile("../../" + kitpath.Offline + "/collection-contract.md")
	if err != nil {
		t.Fatal(err)
	}
	section := strings.Split(strings.Split(string(b), "- **QE22.")[1], "- **QE23.")[0]
	sentences := map[string]string{}
	for _, line := range strings.Split(section, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- **") {
			continue
		}
		key := string(line[4])
		parts := strings.Split(line, "`")
		if len(parts) > 2 {
			sentences[key] = parts[1]
		}
	}
	version, build, arch := "X-test.1", "TEST", "arm64"
	for _, status := range []string{"named", "flagged", ""} {
		for _, gate := range []string{"passed", "failed", "not_run"} {
			if status == "" && gate != "not_run" {
				continue
			}
			t.Run(status+"_"+gate, func(t *testing.T) {
				r := Result{Host: HostFromSystem(mapObject(version, build, arch)), Standing: Standing{Standing: status, BinaryCommit: "unknown", Promotions: []PromotionRef{{TestedCommit: "second", Build: "TEST", Arch: "arm64"}, {TestedCommit: "first"}, {TestedCommit: "second"}}}}
				if gate != "passed" {
					cause := "self_test_failed"
					if gate == "not_run" {
						cause = gate
					}
					r.Standing.Cause = &cause
				}
				keys := []string{}
				switch status {
				case "named":
					keys = append(keys, "N")
				case "flagged":
					keys = append(keys, "F")
				}
				if gate == "failed" {
					keys = append(keys, "G")
				} else if gate == "not_run" {
					keys = append(keys, "B")
				} else if status == "flagged" {
					keys = append(keys, "R")
				}
				want := []string{}
				for _, key := range keys {
					text := sentences[key]
					text = strings.NewReplacer("<os_version>", version, "<os_build>", build, "<arch>", arch, "<tested commits>", "second, first", "<binary_commit>", "an unknown commit", "<were or were not>", "were").Replace(text)
					want = append(want, text)
				}
				if got := r.standingNotes(); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %q want %q", got, want)
				}
			})
		}
	}
	r := Result{Standing: Standing{Standing: "flagged"}, BaselineStanding: "named", WithdrawalNote: []string{"bbb", "aaa"}}
	wantS := strings.ReplaceAll(sentences["S"], "<named, flagged, no entries, made under 1.0, standing not recorded, or none>", "named")
	wantW := strings.ReplaceAll(sentences["W"], "<evidence digests>", "bbb, aaa")
	notes := r.standingNotes()
	if !reflect.DeepEqual(notes[len(notes)-2:], []string{wantS, wantW}) {
		t.Fatal(notes)
	}
}

func mapObject(version, build, arch string) record.Object {
	return record.Object{"kind": "macos", "os_version": version, "os_build": build, "arch": arch, "binary_commit": "unknown"}
}

// QE12: this test checks the clause's behavior.
func TestInvocationCauseActions(t *testing.T) {
	for _, row := range []struct {
		name            string
		code            int
		marker, applied bool
		cause           string
	}{
		{"Rejected", 65, false, true, "invocation_rejected"},
		{"Nested", 71, false, true, "nested_sandbox"},
		{"Unapplied", 1, false, true, "not_applied"},
		{"Killed", 0, true, true, "confined_kill"},
	} {
		t.Run(row.name, func(t *testing.T) {
			controls := observe.Controls{ConfinementApplied: row.applied}
			if !row.applied {
				controls.SandboxExecExit = &row.code
			}
			checks := []collect.Check{{Plan: plan.Check{ID: "check"}, Result: decide.Result{Reason: "network_unverifiable", Level: 1}, Invocations: []observe.Invocation{{Run: observe.Run{End: observe.End{Code: row.code}, Markers: observe.Markers{Confinement: row.marker}}}}}}
			if row.cause == "confined_kill" {
				checks[0].Result.Level = 7
			}
			for _, status := range []string{"flagged", "named"} {
				context := actionContext(Result{Standing: Standing{Standing: status}}, checks, controls)
				if string(context.InvocationCauses["check"]) != row.cause {
					t.Fatal(context)
				}
				actions, _, _ := record.Interim(nil, record.Object{"checks": record.Array{record.Object{"id": "check", "reason": "network_unverifiable"}}}, record.NewMasker(nil, nil), context)
				action, ok := subjectObject(actions[0])["action"].(string)
				if !ok {
					t.Fatal("action is not a string")
				}
				want := "Cause: " + row.cause + ". " + record.InvocationActions()[row.cause]
				if status == "flagged" && row.cause == "confined_kill" {
					want += " This release is not named and the kill may be the release's own."
				}
				if action != want {
					t.Fatalf("got %q want %q", action, want)
				}
			}
		})
	}
}

func TestOfflineStatementsMaskedAndEscaped(t *testing.T) {
	// QE18/QE27: statements pass through the ordinary masking and escaping path.
	o, d, _ := fixture(t)
	d.Masker = record.NewMasker(nil, []string{"synthetic_value"})
	d.Host = func() (Host, error) { return HostFromSystem(mapObject("synthetic_value\x1b", "TEST", "arm64")), nil }
	d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		return statementHomeSource{refusingTestSource{}}, func() error { return nil }, nil
	}
	var out bytes.Buffer
	if code, err := Run(o, d, &out); err != nil || code == 70 {
		t.Fatal(code, err)
	}
	text := out.String()
	if !strings.Contains(text, `Compared in your real home: ***************\u{001b}.`) {
		t.Fatal("statement not masked and escaped", text)
	}
	if strings.Contains(text, "synthetic_value") || strings.Contains(text, "\x1b") {
		t.Fatal("unsafe statement", text)
	}
}

type statementHomeSource struct{ observe.Source }

func (statementHomeSource) OfflineHomeChanges() ([]string, OfflineHomeFacts, error) {
	return nil, OfflineHomeFacts{Compared: []string{"synthetic_value\x1b"}}, nil
}
