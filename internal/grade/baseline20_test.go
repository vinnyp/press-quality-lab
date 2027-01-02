package grade

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func baseline20Fixture(t *testing.T) strictjson.Object {
	t.Helper()
	doc := baselineFixture(t)
	makeBaseline20(t, doc)
	return doc
}

func makeBaseline20(t *testing.T, doc strictjson.Object) {
	t.Helper()
	doc["baseline_version"], doc["spec_version"] = "2.0", "2.0"
	doc["lane"], doc["live_preimages"] = "offline", strictjson.Object{}
	delete(doc, "standings")
	rules, err := ruleset.Current()
	if err != nil {
		t.Fatal(err)
	}
	doc["rules"] = strictjson.Object{"judge": rules.Judge.Digest, "conformance": rules.Conformance.Digest, "approved": nil}
	if _, rule := store.ParseBaseline(strictjson.Write(doc)); rule != "" {
		t.Fatal(rule)
	}
}

// QR22: both named and lane-selected old baselines are refused before any
// question; an anchor sends null and clears both user bookkeeping lists.
func TestBaseline20Foreign(t *testing.T) {
	for _, selection := range []string{"named", "lane"} {
		for _, anchor := range []bool{false, true} {
			name := selection + "_grade"
			if anchor {
				name = selection + "_anchor"
			}
			t.Run(name, func(t *testing.T) {
				o, d, _ := fixture(t)
				doc := baselineFixture(t)
				if selection == "named" {
					path := filepath.Join(t.TempDir(), "baseline.json")
					if err := os.WriteFile(path, strictjson.Write(doc), 0600); err != nil {
						t.Fatal(err)
					}
					o.Baseline = path
				} else {
					root := filepath.Join(t.TempDir(), "store")
					canonical, err := physicalSubjectPath(o.SubjectFile)
					if err != nil {
						t.Fatal(err)
					}
					storeFixture(t, root, canonical, doc)
					d.ReadStoreRoot = func() (string, error) { return root, nil }
				}
				o.Anchor = anchor
				if anchor {
					list := filepath.Join(t.TempDir(), "edits.json")
					if err := os.WriteFile(list, []byte(`["old_edit"]`), 0600); err != nil {
						t.Fatal(err)
					}
					o.Retired, o.Accept = list, list
				}
				var result Result
				d.Result = &result
				called := false
				d.OfflineApproval = func(Planned) error { t.Fatal("approval before foreign decision"); return nil }
				d.Judge = func(data []byte) ([]byte, int) {
					called = true
					input, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
					if !ok {
						t.Fatal("input")
					}
					in := subjectObject(input)
					if in["baseline"] != nil || len(subjectArray(in["retired"])) != 0 || len(subjectArray(in["accepted_regressions"])) != 0 {
						t.Fatal("foreign carried", in)
					}
					return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X1"}`), 2
				}
				code, err := Run(o, d, io.Discard)
				if anchor {
					if !called || result.ForeignBaseline != "baseline_confined" {
						t.Fatal(code, err, result)
					}
				} else {
					assertFailure(t, code, err, 2, "QR22", "baseline_confined")
					if called || result.Refusal["cause"] != "baseline_confined" {
						t.Fatal(result)
					}
				}
			})
		}
	}
}

// QR22, QE22, QE23: an anchor says in the scorecard and the report why it used no baseline.
func TestBaseline20ForeignAnchorStated(t *testing.T) {
	old := baselineFixture(t)
	other := baseline20Fixture(t)
	subjectObject(other["rules"])["conformance"] = strings.Repeat("0", 64)
	for _, row := range []struct {
		name, reason, line string
		doc                strictjson.Object
	}{
		{"confined", "baseline_confined", "was not used: it was made under confinement.", old},
		{"other_rules", "baseline_other_rules", "was not used: it was made under rules this build does not accept.", other},
		{"own", "", "", baseline20Fixture(t)},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d, _ := fixture(t)
			o.Anchor, o.Baseline = true, filepath.Join(t.TempDir(), "baseline.json")
			if err := os.WriteFile(o.Baseline, strictjson.Write(row.doc), 0600); err != nil {
				t.Fatal(err)
			}
			var result Result
			d.Result = &result
			var card bytes.Buffer
			code, err := Run(o, d, &card)
			got := subjectObject(result.Report()["offline"])["foreign_baseline"]
			if row.reason == "" {
				if got != nil || strings.Contains(card.String(), "was not used") {
					t.Fatal("own baseline reported foreign", code, err, got)
				}
				return
			}
			if got != row.reason || !strings.Contains(card.String(), row.line) {
				t.Fatal("anchor does not say why", code, err, got, card.String())
			}
		})
	}
}

// QR22: equal digests count even when neither build has an approved name.
func TestBaseline20Rules(t *testing.T) {
	doc := baseline20Fixture(t)
	current, err := ruleset.Current()
	if err != nil {
		t.Fatal(err)
	}
	if cause, err := foreignBaseline(doc, current); err != nil || cause != "" {
		t.Fatal(cause, err)
	}
	subjectObject(doc["rules"])["judge"] = strings.Repeat("f", 64)
	if cause, err := foreignBaseline(doc, current); err != nil || cause != "baseline_other_rules" {
		t.Fatal(cause, err)
	}
}

// QR5, QR19, QR22: the written offline baseline round trips with provenance,
// retains no standings, and uses the new version strings.
func TestBaseline20Write(t *testing.T) {
	// QE17 QE1

	old := baseline20Fixture(t)
	rules, err := ruleset.Current()
	if err != nil {
		t.Fatal(err)
	}
	output := strictjson.Object{"rulebook_version": "1.1", "anchor": strictjson.Object{"baseline": old["baseline"]}, "checks": strictjson.Array{}}
	doc, err := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("a", 64), time.Now(), Result{Rules: &rules})
	if err != nil {
		t.Fatal(err)
	}
	if doc["baseline_version"] != "2.0" || doc["spec_version"] != "2.0" {
		t.Fatal(doc)
	}
	if _, present := doc["standings"]; present {
		t.Fatalf("offline baseline standings=%s", strictjson.Write(doc["standings"]))
	}
	if !strictjson.EqualJSON(doc["rules"], old["rules"]) {
		t.Fatal(doc["rules"])
	}
	if _, rule := store.ParseBaseline(strictjson.Write(doc)); rule != "" {
		t.Fatal(rule)
	}
}

// QE4, QO8: a stable id whose command was relabelled remote is missing even
// though it still occurs in the plan, and its cause names that command.
func TestBaseline20RemoteMissing(t *testing.T) {
	// QE4

	old := baseline20Fixture(t)
	entry := subjectObject(subjectArray(subjectObject(old["baseline"])["entries"])[0])
	id := stringValue(entry["check_id"])
	old["baseline"] = strictjson.Object{"entries": strictjson.Array{entry}}
	p := plan.Plan{Checks: []plan.Check{{ID: id, Remote: plan.CallMark{LeftOut: true, Reasons: []subject.CallStatement{{Statement: subject.Remote, Command: strictjson.Array{"delete"}}}}}}}
	got := missingIDs(old, p, nil)
	if len(got) != 1 || got[0].id != id || got[0].cause != `the command ["delete"] is declared remote` {
		t.Fatalf("remote baseline missing ids=%+v", got)
	}
	p.Checks[0].Remote = plan.CallMark{}
	if got := missingIDs(old, p, nil); len(got) != 0 {
		t.Fatal(got)
	}
}

func baseline20Result(t *testing.T) Result {
	t.Helper()
	rules, err := ruleset.Current()
	if err != nil {
		t.Fatal(err)
	}
	return Result{Rules: &rules}
}

// QL4 and E2: legacy live/replay formats remain comparable under judge 1.1.
// These tests enter through the named reader and pass only baseline.entries
// to the real judge; the stored rulebook version stays 1.0.
func TestBaseline20LegacyCompare(t *testing.T) {
	// QE1

	for _, mode := range []string{"live", "replay"} {
		for _, version := range []string{"1.2", "1.3", "1.4", "1.5", "2.0"} {
			t.Run(mode+"_"+strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
				read := func(name string) strictjson.Object {
					t.Helper()
					data, err := os.ReadFile("../../testdata/formats/baseline/1.2/live-" + name)
					if err != nil {
						t.Fatal(err)
					}
					v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
					if !ok {
						t.Fatal("fixture")
					}
					return subjectObject(v)
				}
				doc, input := read("baseline.json"), read("input.json")
				doc["baseline_version"], doc["spec_version"] = version, version
				if mode == "replay" {
					doc["lane"] = "replay/" + strings.Repeat("a", 64)
					for _, v := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
						subjectObject(v)["tier"] = "replay"
					}
					for _, v := range subjectObject(doc["standings"]) {
						subjectObject(v)["grade_id"], subjectObject(v)["recording_digest"] = nil, nil
					}
					for _, v := range subjectArray(input["evidence"]) {
						e := subjectObject(v)
						e["tier"] = "replay"
						for _, target := range subjectArray(e["targets"]) {
							subjectObject(target)["tier"] = "replay"
						}
					}
				}
				path := filepath.Join(t.TempDir(), "baseline.json")
				if err := os.WriteFile(path, strictjson.Write(doc), 0600); err != nil {
					t.Fatal(err)
				}
				chosen, err := namedBaseline(path, Dependencies{Open: func(path string) (io.ReadCloser, error) { return os.Open(path) }})
				if err != nil {
					t.Fatal(err)
				}
				input["baseline"] = baselineValue(chosen)
				output, code := judge.Judge(strictjson.Write(input))
				if code == 2 || code == 70 {
					t.Fatalf("%d %s", code, output)
				}
				v, ok := strictjson.Read(output, strictjson.Bounds{Bytes: len(output), Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
				if !ok {
					t.Fatal("output")
				}
				comparison := subjectObject(subjectObject(v)["comparison"])
				same := 0
				for _, v := range subjectArray(comparison["entries"]) {
					if subjectObject(v)["class"] == "same" {
						same++
					}
				}
				if same == 0 {
					t.Fatalf("legacy entries not compared: %s", strictjson.Write(comparison))
				}
			})
		}
	}
}

// QL4, E2: 1.0/1.1 files remain readable in every unconfined lane. Their
// live-tier entries reach the judge, which decides the replay tier difference.
func TestBaseline20ConfinedInLiveModes(t *testing.T) {
	for _, mode := range []string{"live", "replay", "steering"} {
		for _, version := range []string{"1.0", "1.1"} {
			t.Run(mode+"_"+strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
				doc := baselineFixture(t)
				doc["baseline_version"], doc["spec_version"] = version, version
				entries := subjectArray(subjectObject(doc["baseline"])["entries"])
				entry := subjectObject(entries[0])
				id := stringValue(entry["check_id"])
				doc["baseline"] = strictjson.Object{"entries": strictjson.Array{entry}}
				if version == "1.1" {
					doc["standings"] = strictjson.Object{id: "made_under_1_0"}
				}
				path := filepath.Join(t.TempDir(), "baseline.json")
				if err := os.WriteFile(path, strictjson.Write(doc), 0600); err != nil {
					t.Fatal(err)
				}
				chosen, err := namedBaseline(path, Dependencies{Open: func(path string) (io.ReadCloser, error) { return os.Open(path) }})
				if err != nil {
					t.Fatal(err)
				}
				tier := "live"
				if mode == "replay" {
					tier = "replay"
				}
				required := strictjson.Object{"id": id, "kind": "plain", "dimension": entry["dimension"], "record": nil, "crediting": true, "empty_satisfiable": false, "asserts_emptiness": false, "precondition": nil, "declared_count": nil, "condition": nil, "condition_a": nil}
				evidence := strictjson.Object{"check_id": id, "outcome": "held", "reason": nil, "failure_kind": nil, "target_size": nil, "precondition_observed": nil, "tier": tier, "expected": nil, "observed": nil, "targets": strictjson.Array{strictjson.Object{"kind": "invocation", "id": id, "tier": tier}}, "evaluator": strictjson.Object{"kind": "deterministic", "model": nil}}
				scopes := strictjson.Array{"conformance"}
				if mode == "steering" {
					scopes = append(scopes, "steering")
				}
				input := strictjson.Object{"request": "grade", "scope": scopes, "claimed_tier": "live", "subject_facts": strictjson.Object{"read_only": true, "has_destructive_ops": false, "store_backed": false, "has_cli": true, "bounding": "declared"}, "required": strictjson.Array{required}, "evidence": strictjson.Array{evidence}, "trials": strictjson.Array{}, "markers": strictjson.Array{}, "baseline": baselineValue(chosen), "retired": strictjson.Array{}, "accepted_regressions": strictjson.Array{}}
				output, code := judge.Judge(strictjson.Write(input))
				if code == 2 || code == 70 {
					t.Fatalf("%d %s", code, output)
				}
				v, ok := strictjson.Read(output, strictjson.Bounds{Bytes: len(output), Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
				if !ok {
					t.Fatal("output")
				}
				compared := subjectArray(subjectObject(subjectObject(v)["comparison"])["entries"])
				want := "E5"
				if mode == "replay" {
					want = "E2"
				}
				if len(compared) != 1 || subjectObject(compared[0])["rule"] != want {
					t.Fatalf("tier not left to judge: %s", output)
				}
			})
		}
	}
}

// QL4, E2: prompt entries from each steering-capable baseline format keep
// their condition, counts and comparable judge version.
func TestBaseline20LegacySteering(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/formats/steering-pool/1.2/case.json")
	if err != nil {
		t.Fatal(err)
	}
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: len(raw), Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("case")
	}
	expected := subjectObject(subjectObject(subjectArray(subjectObject(v)["steps"])[0])["expect"])
	for _, version := range []string{"1.2", "1.3", "1.4", "1.5", "2.0"} {
		t.Run("v"+strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
			input := subjectObject(expected["judge_input"])
			required := subjectObject(subjectArray(input["required"])[0])
			id := stringValue(required["id"])
			for _, trial := range subjectArray(input["trials"]) {
				subjectObject(trial)["tier"] = "live"
			}
			doc := baselineFixture(t)
			doc["baseline_version"], doc["spec_version"], doc["lane"] = version, version, "live"
			doc["preimages"] = strictjson.Object{}
			doc["live_preimages"] = strictjson.Object{id: strictjson.Object{"scheme": "pql-steering-prompt-1", "prompt": "find-listing"}}
			doc["standings"] = strictjson.Object{id: strictjson.Object{"standing": "none", "grade_id": strings.Repeat("b", 32), "recording_digest": nil}}
			doc["baseline"] = strictjson.Object{"entries": strictjson.Array{strictjson.Object{"check_id": id, "kind": "prompt", "dimension": "steering", "result": "held", "rulebook_version": "1.0", "tier": "live", "condition": required["condition"], "k": strictjson.Number("16"), "n": strictjson.Number("16")}}}
			chosen, rule := store.ParseBaseline(strictjson.Write(doc))
			if rule != "" {
				t.Fatal(rule)
			}
			request := strictjson.Object{"request": "grade", "scope": strictjson.Array{"steering"}, "claimed_tier": "live", "subject_facts": strictjson.Object{"read_only": true, "has_destructive_ops": false, "store_backed": false, "has_cli": true, "bounding": "declared"}, "required": input["required"], "evidence": strictjson.Array{}, "trials": input["trials"], "markers": strictjson.Array{}, "baseline": baselineValue(chosen), "retired": strictjson.Array{}, "accepted_regressions": strictjson.Array{}}
			output, code := judge.Judge(strictjson.Write(request))
			if code == 2 || code == 70 {
				t.Fatalf("%d %s", code, output)
			}
			value, ok := strictjson.Read(output, strictjson.Bounds{Bytes: len(output), Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("output")
			}
			compared := subjectArray(subjectObject(subjectObject(value)["comparison"])["entries"])
			if len(compared) != 1 || subjectObject(compared[0])["class"] != "same" {
				t.Fatalf("prompt not compared: %s", output)
			}
		})
	}
}

// QE4, QO8, N5: naming a left-out baseline id as retired lets the judge make
// the anchor; the engine never silently retires the entry.
func TestBaseline20RemoteRetired(t *testing.T) {
	raw, err := os.ReadFile("../../docs/specs/judge/cases/case-443/input.json")
	if err != nil {
		t.Fatal(err)
	}
	value, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: len(raw), Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("fixture")
	}
	input := subjectObject(value)
	required := strictjson.Object{}
	for key, value := range subjectObject(subjectArray(input["required"])[0]) {
		required[key] = value
	}
	const id = "remote_previous"
	required["id"], required["not_run"] = id, "remote"
	input["required"] = append(subjectArray(input["required"]), required)
	input["baseline"] = strictjson.Object{"entries": strictjson.Array{strictjson.Object{"check_id": id, "kind": "plain", "dimension": required["dimension"], "result": "held", "rulebook_version": "1.0", "tier": "live", "condition": nil, "k": nil, "n": nil}}}
	missing := missingIDs(strictjson.Object{"baseline": input["baseline"]}, plan.Plan{Checks: []plan.Check{{ID: id, Remote: plan.CallMark{LeftOut: true, Reasons: []subject.CallStatement{{Statement: subject.Remote, Command: strictjson.Array{"delete"}}}}}}}, nil)
	retired := strictjson.Array{}
	for _, entry := range missing {
		retired = append(retired, entry.id)
	}
	input["retired"] = retired
	output, code := judge.Judge(strictjson.Write(input))
	if code != 0 {
		t.Fatalf("anchor %d %s", code, output)
	}
	input["retired"] = strictjson.Array{}
	output, code = judge.Judge(strictjson.Write(input))
	if code != 5 || !strings.Contains(string(output), `"rule":"N5"`) {
		t.Fatalf("unretired anchor %d %s", code, output)
	}
}
