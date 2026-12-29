//go:build scripted

package grade

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func acceptanceFixture(t *testing.T, name, form string) (Options, Dependencies, string) {
	t.Helper()
	const kit = "../../" + kitpath.Offline
	dir := filepath.Join(kit, "cases", name)
	var c caseassembly.Case
	if err := caseassembly.Read(filepath.Join(dir, "case.json"), &c); err != nil {
		t.Fatal(err)
	}
	layout := caseassembly.Assemble(t, kit, dir, c)
	recording, err := os.ReadFile(filepath.Join(kit, "behaviour", form+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if name == "case-069" && form == "known-good" {
		recording = passingKnownGood(t, filepath.Join(layout.Subject, c.Input.SubjectFile))
	}
	host := []byte(`{"system":{"kind":"macos","os_version":"X-test.1","os_build":"synthetic","arch":"arm64","binary_commit":"unknown"},"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"passed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`)
	root := filepath.Join(t.TempDir(), "store")
	deps := Dependencies{ReadStoreRoot: func() (string, error) { return root, nil }, StoreRoot: func() (string, error) { return root, nil }, IDs: func() (int, int) { return 1000, 1000 }, Now: func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }, Source: func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		s, e := scripted.Read(host, recording, &bytes.Buffer{})
		return s, func() error { return nil }, e
	}}
	return Options{SubjectFile: filepath.Join(layout.Subject, c.Input.SubjectFile), Scope: []string{"conformance"}}, deps, root
}
func editAcceptanceSubject(t *testing.T, path string, change func(strictjson.Object)) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("subject JSON")
	}
	doc := subjectObject(v)
	change(doc)
	if err := os.WriteFile(path, strictjson.Write(doc), 0600); err != nil {
		t.Fatal(err)
	}
}
func runAcceptance(t *testing.T, o Options, d Dependencies, want int) strictjson.Object {
	t.Helper()
	var saved store.Record
	write := d.Write
	d.Write = func(r store.Record) error {
		saved = r
		if write != nil {
			return write(r)
		}
		st, e := durableStore(d)
		if e != nil {
			return e
		}
		_, e = st.Write(r)
		return e
	}
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if code != want || err != nil {
		t.Fatalf("code=%d err=%v want=%d output=%s", code, err, want, out.String())
	}
	if saved.JudgeInput == nil {
		t.Fatal("no collected record")
	}
	output := subjectObject(saved.JudgeOutput)
	if o.Anchor && subjectObject(output["anchor"])["result"] == "anchored" {
		exportAcceptanceBaseline(t, o, d)
	}
	return output
}
func assertAnchorRule(t *testing.T, out strictjson.Object, rule, result string, ids strictjson.Array) {
	t.Helper()
	a := subjectObject(out["anchor"])
	if a["rule"] != rule || a["result"] != result || !reflect.DeepEqual(a["checks"], ids) {
		t.Fatalf("anchor=%v", a)
	}
}
func TestPR17AE19(t *testing.T) {
	// QE4, QE5, N2, N3, N4, N6, N7: the real judge reaches each refusal with every earlier guard satisfied.
	const failed = "9ab4dafa80f71c062c68dd354166a4bf3b30c07b49550b8279ca7a6e5a21eba9"
	for _, name := range []string{"Red", "NotMeasured", "Stale", "KnownDefect", "Accept"} {
		t.Run(name, func(t *testing.T) {
			o, d, root := acceptanceFixture(t, "case-069", "known-good")
			o.Anchor = true
			editAcceptanceSubject(t, o.SubjectFile, func(doc strictjson.Object) {
				if name == "NotMeasured" {
					subjectObject(doc["facts"])["bounding"] = strictjson.Object{"placeholder": "bound"}
				}
				if name == "Red" || name == "KnownDefect" || name == "Accept" {
					for _, v := range subjectArray(doc["runbooks"]) {
						book := subjectObject(v)
						if book["name"] == "read" {
							for _, w := range subjectArray(book["steps"]) {
								step := subjectObject(w)
								if step["name"] == "list by tag" {
									step["checks"] = append(subjectArray(step["checks"]), strictjson.Object{"dimension": "response-correctness", "predicate": "row_count", "path": "/widgets", "expected": strictjson.Object{"literal": strictjson.Number("999")}, "precondition": nil, "exit_codes": nil})
								}
							}
						}
					}
				}
				if name == "Stale" || name == "KnownDefect" || name == "Accept" {
					doc["markers"] = strictjson.Array{strictjson.Object{"record": "read", "dimension": "response-correctness"}}
				}
			})
			if name == "KnownDefect" || name == "Accept" {
				data, err := os.ReadFile("../../" + kitpath.Offline + "/cases/case-133/baseline.json")
				if err != nil {
					t.Fatal(err)
				}
				doc, rule := store.ParseBaseline(data)
				if rule != "" {
					t.Fatal(rule)
				}
				preimages := subjectObject(doc["preimages"])
				original := subjectObject(preimages["1fb8e6965810606292e22338f844141fa8097198462963047741ed3c61e54001"])
				pre := strictjson.Object{}
				for k, v := range original {
					pre[k] = v
				}
				pre["index"] = strictjson.Number("1")
				pre["dimension"] = "response-correctness"
				pre["predicate"] = "row_count"
				pre["path"] = "/widgets"
				pre["expected"] = strictjson.Object{"literal": strictjson.Number("999"), "precondition": nil}
				preimages[failed] = pre
				result := "held"
				if name == "KnownDefect" {
					result = "failed"
				}
				baseline := subjectObject(doc["baseline"])
				baseline["entries"] = append(subjectArray(baseline["entries"]), strictjson.Object{"check_id": failed, "kind": "plain", "dimension": "response-correctness", "result": result, "rulebook_version": "1.0", "tier": "offline", "condition": nil, "k": nil, "n": nil})
				canonical, err := physicalSubjectPath(o.SubjectFile)
				if err != nil {
					t.Fatal(err)
				}
				storeFixture(t, root, canonical, doc)
			}
			switch name {
			case "Red":
				assertAnchorRule(t, runAcceptance(t, o, d, 5), "N2", "refused", strictjson.Array{})
			case "NotMeasured":
				assertAnchorRule(t, runAcceptance(t, o, d, 5), "N3", "refused", strictjson.Array{})
			case "Stale":
				assertAnchorRule(t, runAcceptance(t, o, d, 5), "N4", "refused", strictjson.Array{})
			case "KnownDefect":
				assertAnchorRule(t, runAcceptance(t, o, d, 0), "N7", "anchored", strictjson.Array{})
			case "Accept":
				assertAnchorRule(t, runAcceptance(t, o, d, 5), "N6", "refused", strictjson.Array{failed})
				o.Accept = filepath.Join(t.TempDir(), "accept.json")
				if err := os.WriteFile(o.Accept, []byte(`["`+failed+`"]`), 0600); err != nil {
					t.Fatal(err)
				}
				assertAnchorRule(t, runAcceptance(t, o, d, 0), "N7", "anchored", strictjson.Array{})
			}
		})
	}
}
func TestPR17AE31(t *testing.T) {
	// QE4, N7, B3: old rulebook entries are not compared and a green run can re-anchor them.
	o, d, root := acceptanceFixture(t, "case-069", "known-good")
	data, err := os.ReadFile("../../" + kitpath.Offline + "/cases/case-133/baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, rule := store.ParseBaseline(data)
	if rule != "" {
		t.Fatal(rule)
	}
	realBaselineTiers(doc)
	subjectObject(doc["baseline"])["entries"] = subjectArray(subjectObject(doc["baseline"])["entries"])[:12]
	control := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(control, strictjson.Write(doc), 0600); err != nil {
		t.Fatal(err)
	}
	o.Baseline = control
	same := subjectObject(runAcceptance(t, o, d, 0)["comparison"])
	if same["result"] != "not_regressed" || len(subjectArray(same["entries"])) != 12 {
		t.Fatal("positive control", same)
	}
	for _, v := range subjectArray(same["entries"]) {
		entry := subjectObject(v)
		if entry["class"] != "same" || entry["rule"] != "E5" {
			t.Fatal("positive control", entry)
		}
	}
	o.Baseline = ""
	doc["rulebook_version"] = "0.9"
	for _, v := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
		subjectObject(v)["rulebook_version"] = "0.9"
	}
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	storeFixture(t, root, canonical, doc)
	out := runAcceptance(t, o, d, 4)
	comparison := subjectObject(out["comparison"])
	if comparison["next_action"] != "re_anchor" {
		t.Fatal(comparison)
	}
	for _, v := range subjectArray(comparison["entries"]) {
		if subjectObject(v)["class"] != "not_compared" || subjectObject(v)["rule"] != "E2" {
			t.Fatal(v)
		}
	}
	o.Anchor = true
	assertAnchorRule(t, runAcceptance(t, o, d, 0), "N7", "anchored", strictjson.Array{})
}

func TestPR17AE33Lifecycle(t *testing.T) {
	// QE4, QE5, N5, N7: a grade's list never retires ids automatically; an explicit user list permits the anchor.
	o, d, root := acceptanceFixture(t, "case-069", "known-good")
	data, err := os.ReadFile("../../" + kitpath.Offline + "/cases/case-133/baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, rule := store.ParseBaseline(data)
	if rule != "" {
		t.Fatal(rule)
	}
	realBaselineTiers(doc)
	extra := baselineFixture(t)
	baseline := subjectObject(doc["baseline"])
	baseline["entries"] = append(subjectArray(baseline["entries"])[:9], subjectArray(subjectObject(extra["baseline"])["entries"])...)
	for id, pre := range subjectObject(extra["preimages"]) {
		subjectObject(doc["preimages"])[id] = pre
	}
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	stored := storeFixture(t, root, canonical, doc)
	ids := strictjson.Array{"46c4884c4195f646969ad14aca889bb614643f7c5e7e88bdec87d1032c0344d7", "8d6d60f4ab78969c007363a17c0165fde56eba31845de5e6cbb2b7a01af39ee3", "bacb79da173d79dd7b736a8f8716b1e7eb9a2cbfa25d1427bb7f9a701036348e"}
	o.JSON = true
	var diagnostic bytes.Buffer
	d.Stderr = &diagnostic
	runAcceptance(t, o, d, 4)
	lists, err := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(stored)), "missing", "*.json"))
	if err != nil || len(lists) != 1 {
		t.Fatal(lists, err)
	}
	listed, err := os.ReadFile(lists[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(listed) != `["46c4884c4195f646969ad14aca889bb614643f7c5e7e88bdec87d1032c0344d7","8d6d60f4ab78969c007363a17c0165fde56eba31845de5e6cbb2b7a01af39ee3","bacb79da173d79dd7b736a8f8716b1e7eb9a2cbfa25d1427bb7f9a701036348e"]`+"\n" {
		t.Fatal(string(listed))
	}
	if diagnostic.String() != "ids not in the new required set: "+lists[0]+"\n" {
		t.Fatal(diagnostic.String())
	}
	o.Anchor = true
	assertAnchorRule(t, runAcceptance(t, o, d, 5), "N5", "refused", ids)
	o.Retired = lists[0]
	assertAnchorRule(t, runAcceptance(t, o, d, 0), "N7", "anchored", strictjson.Array{})
	latest, err := store.ReadBaseline(root, canonical)
	if err != nil {
		t.Fatal(err)
	}
	if len(subjectArray(subjectObject(latest["baseline"])["entries"])) != 41 {
		t.Fatal("retired entries retained")
	}
}

func TestPR17ListAbsence(t *testing.T) {
	// QE4, QE5: no missing-list file is written for an empty difference or a pre-check rejection.
	for _, reject := range []bool{false, true} {
		o, d, root := acceptanceFixture(t, "case-069", "known-good")
		if reject {
			o.Scope = []string{"unknown"}
			code, err := Run(o, d, &bytes.Buffer{})
			assertFailure(t, code, err, 2, "QE6", "X1: user caused pre-check rejection")
		} else {
			runAcceptance(t, o, d, 0)
		}
		canonical, err := physicalSubjectPath(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		paths, err := filepath.Glob(filepath.Join(root, "*", "missing"))
		if err != nil || len(paths) != 0 {
			t.Fatal(paths, err)
		}
		if reject {
			if _, err := store.ReadBaseline(root, canonical); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatal("rejection created store", err)
			}
		}
	}
}

func TestPR17AE16(t *testing.T) {
	// QE4: a twenty-four-check baseline and a twenty-one-check run name one regression and list three missing ids.
	o, d, root := acceptanceFixture(t, "case-069", "known-good")
	editAcceptanceSubject(t, o.SubjectFile, func(doc strictjson.Object) {
		for _, v := range subjectArray(doc["commands"]) {
			c := subjectObject(v)
			if reflect.DeepEqual(c["words"], strictjson.Array{"count"}) {
				c["writes"] = true
			}
			if len(subjectArray(c["words"])) > 0 {
				c["byte_bound"] = nil
				c["exit_codes"] = nil
			}
		}
		doc["runbooks"] = strictjson.Array{strictjson.Object{"name": "read", "steps": strictjson.Array{strictjson.Object{"name": "list by tag", "words": strictjson.Array{"list", "--json", "--tag", "brass"}, "budget_seconds": strictjson.Number("30"), "checks": strictjson.Array{strictjson.Object{"dimension": "response-correctness", "predicate": "row_count", "path": "/widgets", "expected": strictjson.Object{"literal": strictjson.Number("999")}, "precondition": nil, "exit_codes": nil}}}}}}
	})
	var saved store.Record
	preimages := strictjson.Object{}
	source := d.Source
	d.Source = func(p Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
		for _, ch := range p.Plan.Checks {
			preimages[ch.ID] = ch.Preimage
		}
		return source(p, w)
	}
	d.Write = func(r store.Record) error { saved = r; return nil }
	first := runAcceptance(t, o, d, 1)
	failedCount, heldCount := 0, 0
	for _, v := range subjectArray(first["checks"]) {
		switch subjectObject(v)["result"] {
		case "failed":
			failedCount++
		case "held_crediting", "held_non_crediting":
			heldCount++
		default:
			t.Fatal("unmeasured fixture check", v)
		}
	}
	if failedCount != 1 || heldCount != 20 {
		t.Fatal(failedCount, heldCount)
	}
	input := subjectObject(saved.JudgeInput)
	required := subjectArray(input["required"])
	if len(required) != 21 || len(subjectArray(input["evidence"])) != 21 {
		t.Fatal("fixture must measure exactly twenty-one checks", len(required), len(subjectArray(input["evidence"])))
	}
	doc := baselineFixture(t)
	extra := subjectArray(subjectObject(doc["baseline"])["entries"])
	entries := strictjson.Array{}
	for _, v := range required {
		check := subjectObject(v)
		// QE9: discovery and the bare binary have no offline setting;
		// every other invocation in this fixture applies --offline.
		tier := "offline"
		pre := subjectObject(preimages[stringValue(check["id"])])
		if pre["probe"] == "discovery" || reflect.DeepEqual(pre["words"], strictjson.Array{}) {
			tier = "live"
		}
		entries = append(entries, strictjson.Object{"check_id": check["id"], "kind": "plain", "dimension": check["dimension"], "result": "held", "rulebook_version": "1.0", "tier": tier, "condition": nil, "k": nil, "n": nil})
	}
	for id, pre := range subjectObject(doc["preimages"]) {
		preimages[id] = pre
	}
	doc["preimages"] = preimages
	subjectObject(doc["baseline"])["entries"] = append(entries, extra...)
	// Build a 1.4 baseline in the test: the published 1.0 example cannot
	// represent the added probe preimages.
	doc["baseline_version"], doc["spec_version"], doc["lane"] = "1.4", "1.4", "offline"
	doc["live_preimages"] = strictjson.Object{}
	standings := strictjson.Object{}
	for _, value := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
		standings[stringValue(subjectObject(value)["check_id"])] = strictjson.Object{"standing": "flagged", "os_version": nil, "os_build": nil, "arch": nil, "promotions": strictjson.Array{}}
	}
	doc["standings"] = standings
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	path := storeFixture(t, root, canonical, doc)
	var scorecard bytes.Buffer
	code, runErr := Run(o, d, &scorecard)
	if code != 1 || runErr != nil {
		t.Fatal(code, runErr, scorecard.String())
	}
	comparison := subjectObject(subjectObject(saved.JudgeOutput)["comparison"])
	if comparison["result"] != "regressed" || len(subjectArray(comparison["entries"])) != 24 {
		t.Fatal(comparison)
	}
	var missing, regressions strictjson.Array
	for _, v := range subjectArray(comparison["entries"]) {
		entry := subjectObject(v)
		switch entry["class"] {
		case "missing":
			missing = append(missing, entry["check_id"])
		case "regressed":
			regressions = append(regressions, entry["check_id"])
		}
	}
	want := strictjson.Array{"46c4884c4195f646969ad14aca889bb614643f7c5e7e88bdec87d1032c0344d7", "8d6d60f4ab78969c007363a17c0165fde56eba31845de5e6cbb2b7a01af39ee3", "bacb79da173d79dd7b736a8f8716b1e7eb9a2cbfa25d1427bb7f9a701036348e"}
	if !reflect.DeepEqual(missing, want) || !reflect.DeepEqual(regressions, strictjson.Array{"7a17150626e67c682f456d39090511d3aba49d601a3373fad71007966526d553"}) {
		t.Fatal(missing, regressions)
	}
	lists, err := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(path)), "missing", "*.json"))
	if err != nil || len(lists) != 1 {
		t.Fatal(lists, err)
	}
	last := -1
	for i, id := range want {
		causes := []string{"no check of this kind is placed now", "changed: parameters, seed", "changed: parameters, seed"}
		line := stringValue(id) + ": not in the new required set: " + causes[i] + "\n"
		at := strings.Index(scorecard.String(), line)
		if at <= last {
			t.Fatalf("missing or unordered line %q in %s", line, scorecard.String())
		}
		last = at
	}
	at := strings.Index(scorecard.String(), "ids not in the new required set: "+lists[0]+"\n")
	if at <= last || strings.Contains(scorecard.String(), "Missing") {
		t.Fatal(scorecard.String())
	}
	t.Run("MaskedCause", func(t *testing.T) {
		// QE4, QE18: assert the cause is present before checking that its declared value is masked.
		d.Masker = record.NewMasker(nil, []string{"parameters"})
		var masked bytes.Buffer
		code, err := Run(o, d, &masked)
		if code != 1 || err != nil {
			t.Fatal(code, err)
		}
		if !strings.Contains(masked.String(), "not in the new required set: changed: **********, seed\n") || strings.Contains(masked.String(), "changed: parameters") {
			t.Fatal(masked.String())
		}
	})
}

func TestPR17AnchorFaultOutput(t *testing.T) {
	// QE17, QE16, QE21, QE1: post-judge store and cleanup faults override exit zero, and publication state is reported.
	for _, stage := range []string{"Missing", "MissingAnchored", "Prepare", "Record", "Link", "Cleanup"} {
		t.Run(stage, func(t *testing.T) {
			// QE17, QE21: a failed durable operation prevents publication.
			o, d, root := acceptanceFixture(t, "case-069", "known-good")
			o.Anchor = true
			canonical, err := physicalSubjectPath(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			baseSource := d.Source
			var oldPath string
			if stage == "Missing" || stage == "MissingAnchored" {
				oldPath = storeFixture(t, root, canonical, baselineFixture(t))
				if stage == "MissingAnchored" {
					o.Retired = filepath.Join(t.TempDir(), "retired.json")
					if err := os.WriteFile(o.Retired, []byte(`["46c4884c4195f646969ad14aca889bb614643f7c5e7e88bdec87d1032c0344d7","8d6d60f4ab78969c007363a17c0165fde56eba31845de5e6cbb2b7a01af39ee3","bacb79da173d79dd7b736a8f8716b1e7eb9a2cbfa25d1427bb7f9a701036348e"]`), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if stage == "Prepare" || stage == "Missing" || stage == "MissingAnchored" {
				d.Source = func(p Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
					st, err := durableStore(d)
					if err != nil {
						return nil, nil, err
					}
					_, err = st.Write(store.Record{SubjectFilePath: canonical})
					if err != nil {
						return nil, nil, err
					}
					dirs, err := filepath.Glob(filepath.Join(root, "*"))
					if err != nil || len(dirs) != 1 {
						t.Fatal(dirs, err)
					}
					kind := "baselines"
					if stage == "Missing" || stage == "MissingAnchored" {
						if err := os.Remove(oldPath); err != nil {
							t.Fatal(err)
						}
						kind = "missing"
					}
					if err := os.Mkdir(filepath.Join(dirs[0], kind), 0755); err != nil {
						t.Fatal(err)
					}
					return baseSource(p, w)
				}
			}
			if stage == "Cleanup" {
				d.Source = func(p Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
					s, close, err := baseSource(p, w)
					return s, func() error { return errors.Join(close(), errors.New("injected cleanup")) }, err
				}
			}
			wrote := false
			var storedRecordPath string
			d.Write = func(r store.Record) error {
				wrote = true
				if r.Document()["record_version"] != kitpath.Version {
					t.Fatal("record version")
				}
				if stage == "Record" {
					return errors.Join(store.ErrNotStored, errors.New("injected record"))
				}
				st, err := durableStore(d)
				if err != nil {
					return err
				}
				path, err := st.Write(r)
				if err != nil {
					return err
				}
				storedRecordPath = path
				if stage == "Link" {
					files, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".baseline-*"))
					if err != nil || len(files) != 1 {
						t.Fatal(files, err)
					}
					data, err := os.ReadFile(files[0])
					if err != nil {
						t.Fatal(err)
					}
					dest := filepath.Join(filepath.Dir(path), "baselines", fmt.Sprintf("%x.json", sha256.Sum256(data)))
					if err := os.Mkdir(dest, 0700); err != nil {
						t.Fatal(err)
					}
				}
				return nil
			}
			var result Result
			d.Result = &result
			var out, diagnostic bytes.Buffer
			d.Stderr = &diagnostic
			code, err := Run(o, d, &out)
			wantHeadline := "pql anchor: anchored (exit 70); rows unproven: 4 of 4\n"
			if stage == "Missing" {
				wantHeadline = "pql anchor: refused (exit 70); rows unproven: 4 of 4\n"
			}
			if code != 70 || err == nil || !wrote || !strings.HasPrefix(out.String(), wantHeadline) {
				t.Fatal(code, err, wrote, out.String())
			}
			var classified *Error
			wantRule := "QE17"
			if stage == "Cleanup" {
				wantRule = "QE16"
			}
			if !errors.As(err, &classified) || classified.Rule != wantRule {
				t.Fatal("wrong fault", err)
			}
			if stage == "Missing" || stage == "MissingAnchored" || stage == "Prepare" || stage == "Record" {
				files, e := filepath.Glob(filepath.Join(root, "*", "baselines", "*.json"))
				if e != nil || len(files) != 0 {
					t.Fatal("published baseline", files, e)
				}
				got, e := store.ReadBaseline(root, canonical)
				// The deliberately invalid prepare directory is a read fault, never a baseline.
				if got != nil || (stage != "Prepare" && e != nil) {
					t.Fatal(got, e)
				}
				if strings.Contains(diagnostic.String(), "new baseline is in use") {
					t.Fatal(diagnostic.String())
				}
				if stage == "MissingAnchored" {
					temps, e := filepath.Glob(filepath.Join(root, "*", ".baseline-*"))
					if e != nil || len(temps) != 0 {
						t.Fatal("prepared baseline after list fault", temps, e)
					}
					stored, err := os.ReadFile(storedRecordPath)
					if err != nil || !bytes.Contains(stored, []byte(`"request":"anchor"`)) {
						t.Fatal("anchored record absent", err)
					}
					records, e := filepath.Glob(filepath.Join(root, "*", "*.json"))
					if e != nil || len(records) < 1 {
						t.Fatal("record absent", records, e)
					}
				}
			}
			switch stage {
			case "Missing", "MissingAnchored":
				if !strings.Contains(err.Error(), "missing id list was not stored") {
					t.Fatal(err)
				}
			case "Prepare":
				if !strings.Contains(err.Error(), "baseline was not prepared") {
					t.Fatal(err)
				}
			case "Record":
				if strings.Count(out.String(), "record was not stored") != 1 {
					t.Fatal(out.String())
				}
				if !strings.Contains(err.Error(), "record was not stored") {
					t.Fatal(err)
				}
			case "Link":
				if !strings.Contains(err.Error(), "baseline unpublished at") {
					t.Fatal(err)
				}
			case "Cleanup":
				if result.Report()["baseline_standing"] != "flagged" {
					t.Fatal(result.Report())
				}
				exportAcceptanceBaseline(t, o, d)
				if diagnostic.String() != "new baseline is in use\n" {
					t.Fatal(diagnostic.String())
				}
				if got, err := store.ReadBaseline(root, canonical); err != nil || got == nil {
					t.Fatal(got, err)
				}
			}
		})
	}
}

func TestPR17OutsideScopeList(t *testing.T) {
	// QE4, N7: an out-of-scope baseline id is listed and its preimage is carried into the next anchor.
	o, d, root := acceptanceFixture(t, "case-069", "known-good")
	doc := baselineFixture(t)
	entry := subjectObject(subjectArray(subjectObject(doc["baseline"])["entries"])[0])
	entry["dimension"] = "steering"
	subjectObject(doc["baseline"])["entries"] = strictjson.Array{entry}
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	path := storeFixture(t, root, canonical, doc)
	runAcceptance(t, o, d, 0)
	lists, err := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(path)), "missing", "*.json"))
	if err != nil || len(lists) != 1 {
		t.Fatal(lists, err)
	}
	data, err := os.ReadFile(lists[0])
	if err != nil || string(data) != `["8d6d60f4ab78969c007363a17c0165fde56eba31845de5e6cbb2b7a01af39ee3"]`+"\n" {
		t.Fatal(string(data), err)
	}
	o.Anchor = true
	assertAnchorRule(t, runAcceptance(t, o, d, 0), "N7", "anchored", strictjson.Array{})
	got, err := store.ReadBaseline(root, canonical)
	if err != nil {
		t.Fatal(err)
	}
	id := "8d6d60f4ab78969c007363a17c0165fde56eba31845de5e6cbb2b7a01af39ee3"
	if !reflect.DeepEqual(subjectObject(got["preimages"])[id], subjectObject(doc["preimages"])[id]) {
		t.Fatal("lost carried preimage")
	}
}

func TestPR17UserX11(t *testing.T) {
	// QE5, QE6, X11: the real judge rejects duplicate named entries and a user's retirement of a required id.
	for _, name := range []string{"DuplicateNamed", "RequiredRetired"} {
		t.Run(name, func(t *testing.T) {
			o, d, root := acceptanceFixture(t, "case-069", "known-good")
			doc := baselineFixture(t)
			if name == "DuplicateNamed" {
				b := subjectObject(doc["baseline"])
				entries := subjectArray(b["entries"])
				b["entries"] = append(entries, entries[0])
				o.Baseline = filepath.Join(t.TempDir(), "baseline.json")
				if err := os.WriteFile(o.Baseline, strictjson.Write(doc), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				o.Anchor = true
				data, err := os.ReadFile("../../" + kitpath.Offline + "/cases/case-133/baseline.json")
				if err != nil {
					t.Fatal(err)
				}
				doc, rule := store.ParseBaseline(data)
				if rule != "" {
					t.Fatal(rule)
				}
				canonical, err := physicalSubjectPath(o.SubjectFile)
				if err != nil {
					t.Fatal(err)
				}
				storeFixture(t, root, canonical, doc)
				o.Retired = filepath.Join(t.TempDir(), "retired.json")
				if err := os.WriteFile(o.Retired, []byte(`["11a725c1bb42d690e71b102310fb27b463d8b11b4eedae07d06296d3c12819ff"]`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
				t.Fatal("collection after rejection")
				return nil, nil, nil
			}
			code, err := Run(o, d, &bytes.Buffer{})
			assertFailure(t, code, err, 2, "QE6", "X11: user caused pre-check rejection")
		})
	}
}

func realBaselineTiers(doc strictjson.Object) {
	for _, v := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
		e := subjectObject(v)
		e["tier"] = "offline"
		switch e["check_id"] {
		case "21082e451dede045c904bb7767290427755b017233af5f3426ec023147b77c2b",
			"44ea66465768f919d9426977534957bf172835eda09ef1c0f63f4f202ceffb05",
			"7f5bed2ff16e3a8325191d14268cdd9a1388bf90ab63b368ee895a6a4cbf8ea1",
			"bfa633203a199ce46ea98fb6a9d49ed559ebe0bdf59087a841b014b043455d96",
			"f76d3dab8d69a4d3b36579175b6a388dfcd08da22946a8711d6e8708d3b2bbcc":
			e["tier"] = "live"
		}
	}
}

func exportAcceptanceBaseline(t *testing.T, o Options, d Dependencies) {
	t.Helper()
	export := os.Getenv("PQL_BASELINE_EXPORTS")
	if export == "" {
		return
	}
	root, err := d.ReadStoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := store.ReadBaseline(root, canonical)
	if err != nil || doc == nil {
		t.Fatal(doc, err)
	}
	path := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(canonical))), "baselines", fmt.Sprintf("%x.json", sha256.Sum256(strictjson.Write(doc))))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	name := strings.ReplaceAll(t.Name(), "/", "_") + ".json"
	if err := os.WriteFile(filepath.Join(export, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPR17RejectedFinalList(t *testing.T) {
	// QE15, QE4: a rejected collected record never creates a missing-id list.
	o, d, root := acceptanceFixture(t, "case-069", "known-good")
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	storeFixture(t, root, canonical, baselineFixture(t))
	calls := 0
	d.Judge = func(data []byte) ([]byte, int) {
		calls++
		if calls == 1 {
			return judge.Judge(data)
		}
		return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X11"}`), 2
	}
	code, err := Run(o, d, &bytes.Buffer{})
	assertFailure(t, code, err, 70, "X11", "judge rejected collected record")
	if calls != 2 {
		t.Fatal(calls)
	}
	lists, err := filepath.Glob(filepath.Join(root, "*", "missing"))
	if err != nil || len(lists) != 0 {
		t.Fatal(lists, err)
	}
}

func TestPR17InvalidAnchorBaseline(t *testing.T) {
	// QE17, QE21: a judge claiming anchored with an invalid baseline cannot publish it.
	o, d, root := acceptanceFixture(t, "case-069", "known-good")
	o.Anchor = true
	calls := 0
	d.Judge = func(data []byte) ([]byte, int) {
		calls++
		out, code := judge.Judge(data)
		if calls == 2 {
			v, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("judge JSON")
			}
			doc := subjectObject(v)
			if subjectObject(doc["anchor"])["result"] != "anchored" {
				t.Fatal("positive control", doc)
			}
			subjectObject(doc["anchor"])["baseline"] = strictjson.Object{"entries": strictjson.Array{}, "unexpected": true}
			out = strictjson.Write(doc)
		}
		return out, code
	}
	code, err := Run(o, d, &bytes.Buffer{})
	assertFailure(t, code, err, 70, "QE17", "baseline was not prepared: new baseline invalid: QE4")
	files, err := filepath.Glob(filepath.Join(root, "*", "baselines", "*.json"))
	if err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
