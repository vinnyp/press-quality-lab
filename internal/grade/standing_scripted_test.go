//go:build scripted

package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

const currentHost = `{"system":{"kind":"macos","os_version":"X-test.1","os_build":"synthetic","arch":"arm64","binary_commit":"1111111111111111111111111111111111111111"},"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"passed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`

// QR1: this test checks the clause's behavior.
func TestScriptedStanding(t *testing.T) {
	// QR3, QT4: injected standing results and host facts survive the pipeline; changing standing leaves judge input unchanged.
	recording, err := os.ReadFile("../../" + kitpath.Certified + "/behaviour/known-good.json")
	if err != nil {
		t.Fatal(err)
	}
	sourceCase := filepath.Join("../../", kitpath.Certified, "cases", "case-069")
	var oracleCase caseassembly.Case
	if err := caseassembly.Read(filepath.Join(sourceCase, "case.json"), &oracleCase); err != nil {
		t.Fatal(err)
	}
	_, expectedInput, err := caseassembly.OfflineOracle(kitpath.Resolve(".", "."), sourceCase, oracleCase)
	if err != nil {
		t.Fatal(err)
	}
	expectedEvidence := map[string]map[string]any{}
	for _, value := range requireFixtureType[[]any](t, expectedInput["evidence"]) {
		entry := requireFixtureType[map[string]any](t, value)
		expectedEvidence[requireFixtureType[string](t, entry["check_id"])] = entry
	}
	var namedInput strictjson.Object
	for _, row := range []struct {
		name, version, kind, arch, cause string
		unread                           bool
		variant                          string
	}{
		{name: "Named", version: "X-test.1", kind: "macos", arch: "arm64"},
		{name: "Patch", version: "X-test.1.1", kind: "macos", arch: "arm64"},
		{name: "Unread", kind: "macos", arch: "arm64", unread: true},
		{name: "Other", version: "X-test.1", kind: "other", arch: "arm64", cause: "not_macos"},
		{name: "Architecture", version: "X-test.1", kind: "macos", arch: "x86_64", cause: "self_test_architecture"},
		{name: "Computation65", version: "X-test.1", kind: "macos", arch: "arm64", variant: "computation", cause: "profile_rejected"},
		{name: "Subject65", version: "X-test.1", kind: "macos", arch: "arm64", variant: "subject", cause: "profile_rejected"},
	} {
		t.Run(row.name, func(t *testing.T) {
			raw, ok := strictjson.Read([]byte(currentHost), strictjson.Bounds{Bytes: 16384, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("host fixture JSON")
			}
			h := subjectObject(raw)
			sys := subjectObject(h["system"])
			sys["kind"], sys["os_version"], sys["arch"] = row.kind, row.version, row.arch
			if row.unread {
				sys["os_version"] = nil
			}
			if row.variant != "" {
				subjectObject(h["variants"])[row.variant] = strictjson.Object{"applied": false, "sandbox_exec_exit": strictjson.Number("65")}
			}
			source, err := scripted.Read11(strictjson.Write(h), recording, nil)
			if err != nil {
				t.Fatal(err)
			}
			o, d, _ := acceptanceFixture(t, "case-069", "known-good")
			var saved store.Record
			var result Result
			d.Result = &result
			d.Host = func() (Host, error) { return HostFromSystem(source.System()), nil }
			d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) { return source, nil, nil }
			d.Write = func(r store.Record) error { saved = r; return nil }
			wantStanding := "named"
			if row.name == "Patch" || row.unread || row.kind == "other" {
				wantStanding = "flagged"
			}
			called := false
			d.Standing = func() (func(Host, observe.Controls) Standing, error) {
				return func(h Host, c observe.Controls) Standing {
					called = true
					if h.Kind != row.kind || h.BinaryCommit != "1111111111111111111111111111111111111111" || c.SubjectVariant != h.SubjectVariant || c.ComputationVariant != h.ComputationVariant {
						t.Fatalf("standing inputs: %+v %+v", h, c)
					}
					var cause *string
					if row.cause != "" {
						value := row.cause
						cause = &value
					}
					return Standing{Standing: wantStanding, List: ListIdentity{FormatVersion: "1", SHA256: "ebde09fb34294bb664715dff7cdb82b86b22df77c977702e55b486033f293b09"}, BinaryCommit: h.BinaryCommit, Promotions: []PromotionRef{{EvidenceSHA256: "injected", TestedCommit: "retained", Build: "synthetic", Arch: "arm64"}}, Cause: cause}
				}, nil
			}
			code, err := Run(o, d, io.Discard)
			if err != nil || code == 70 || !called {
				t.Fatalf("%d %v standing called %t", code, err, called)
			}
			if result.Standing.Standing != wantStanding || result.Standing.BinaryCommit != "1111111111111111111111111111111111111111" || result.Standing.List != (ListIdentity{FormatVersion: "1", SHA256: "ebde09fb34294bb664715dff7cdb82b86b22df77c977702e55b486033f293b09"}) {
				t.Fatalf("standing %+v", result.Standing)
			}
			wantPromotions := []PromotionRef{{EvidenceSHA256: "injected", TestedCommit: "retained", Build: "synthetic", Arch: "arm64"}}
			if !reflect.DeepEqual(result.Standing.Promotions, wantPromotions) {
				t.Fatalf("promotions %+v", result.Standing.Promotions)
			}
			if row.cause == "" {
				if result.Standing.Cause != nil {
					t.Fatalf("cause %v", *result.Standing.Cause)
				}
			} else if result.Standing.Cause == nil || *result.Standing.Cause != row.cause {
				t.Fatalf("cause %+v want %s", result.Standing, row.cause)
			}
			if !strictjson.EqualJSON(saved.Host, strictjson.Object{"os_version": sys["os_version"], "os_build": sys["os_build"], "arch": sys["arch"]}) {
				t.Fatalf("host %v want %v", saved.Host, sys)
			}
			if row.name == "Named" {
				namedInput = subjectObject(saved.JudgeInput)
			}
			if row.name == "Patch" && !reflect.DeepEqual(saved.JudgeInput, namedInput) {
				t.Fatal("standing changed judge input")
			}
			if row.cause != "" {
				required := subjectArray(subjectObject(saved.JudgeInput)["required"])
				evidence := subjectArray(subjectObject(saved.JudgeInput)["evidence"])
				if len(required) == 0 || len(evidence) != len(required) {
					t.Fatalf("required/evidence counts %d/%d", len(required), len(evidence))
				}
				for _, value := range evidence {
					e := subjectObject(value)
					expected, ok := expectedEvidence[stringValue(e["check_id"])]
					if !ok || e["outcome"] != expected["outcome"] || e["reason"] != expected["reason"] {
						t.Fatalf("evidence %v; expected %v", e, expected)
					}
				}
			}
			if row.variant != "" && (result.Host.SubjectVariant.Applied && result.Host.ComputationVariant.Applied) {
				t.Fatal("lost recorded variant")
			}
		})
	}
}
