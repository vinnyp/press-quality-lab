package grade

import (
	"io"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QE2: declarations and presentation marks do not change any generated or
// authored identity. Both plans come from the parser and the normal planner.
func TestCurrentIdentityDeclarations(t *testing.T) {
	var original plan.Plan
	var originalPreimages []string
	for i, declaration := range []any{false, true, nil} {
		for _, arguments := range []any{nil, true} {
			s, fault := subject.Parse([]byte(localSubject))
			if fault != nil {
				t.Fatal(fault)
			}
			command := subjectObject(subjectArray(s["commands"])[0])
			if declaration == nil {
				delete(command, "changes_remote")
			} else {
				command["changes_remote"] = declaration
			}
			if arguments != nil {
				command["takes_arguments"] = arguments
			}
			s["runbooks"] = strictjson.Array{strictjson.Object{"name": "book", "steps": strictjson.Array{strictjson.Object{"name": "step", "words": strictjson.Array{}, "budget_seconds": strictjson.Number("10"), "checks": strictjson.Array{strictjson.Object{"dimension": "execution", "predicate": "exit_code", "path": nil, "precondition": nil, "exit_codes": nil, "expected": strictjson.Object{"literal": strictjson.Number("0")}}}}}}}
			s, fault = subject.Parse(strictjson.Write(s))
			if fault != nil {
				t.Fatal(fault)
			}
			p, err := plan.Build(plan.Input{Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 && arguments == nil {
				original = p
				for _, check := range p.Checks {
					originalPreimages = append(originalPreimages, string(strictjson.Write(check.Preimage)))
				}
			}
			if len(p.Checks) != len(original.Checks) || len(p.Checks) < 4 {
				t.Fatal("declaration changed population", len(p.Checks), len(original.Checks))
			}
			for n, check := range p.Checks {
				// JudgeRequired applies not_run and surface without changing the id.
				_ = plan.JudgeRequired(check)
				if check.ID != original.Checks[n].ID || string(strictjson.Write(check.Preimage)) != originalPreimages[n] {
					t.Fatalf("declaration %v arguments %v changed identity: %v", declaration, arguments, check.Preimage)
				}
			}
		}
	}
}

// QE3 QE8: a remote check stays in the pre-check and final required sets,
// without evidence or targets; an unstated check keeps its invocation target.
func TestCurrentFixedSetThroughCollection(t *testing.T) {
	for _, declaration := range []any{false, true, nil} {
		t.Run(map[any]string{false: "local", true: "remote", nil: "unstated"}[declaration], func(t *testing.T) {
			o, d, saved := fixture(t)
			s, fault := subject.Parse([]byte(localSubject))
			if fault != nil {
				t.Fatal(fault)
			}
			command := subjectObject(subjectArray(s["commands"])[0])
			if declaration == nil {
				delete(command, "changes_remote")
			} else {
				command["changes_remote"] = declaration
			}
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			expectedPlan, planErr := plan.Build(plan.Input{Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
			if planErr != nil {
				t.Fatal(planErr)
			}
			var required any
			calls := 0
			d.Judge = func(input []byte) ([]byte, int) {
				calls++
				value, ok := strictjson.Read(input, strictjson.Bounds{Bytes: 16 << 20, Depth: 64}, nil)
				if !ok {
					t.Fatal("invalid judge input")
				}
				doc := subjectObject(value)
				entries := subjectArray(doc["required"])
				if len(entries) != len(expectedPlan.Checks) {
					t.Fatalf("required set count=%d planned=%d", len(entries), len(expectedPlan.Checks))
				}
				sort.Slice(entries, func(i, j int) bool {
					return stringValue(subjectObject(entries[i])["id"]) < stringValue(subjectObject(entries[j])["id"])
				})
				if calls == 1 {
					required = doc["required"]
					if len(subjectArray(doc["evidence"])) != 0 {
						t.Fatal("pre-check has evidence")
					}
				} else if !reflect.DeepEqual(required, doc["required"]) {
					t.Fatal("collection changed the fixed required set")
				}
				return judge.Judge(input)
			}
			code, err := Run(o, d, io.Discard)
			if err != nil || code == 70 || calls != 2 {
				t.Fatalf("code %d error %v judge calls %d", code, err, calls)
			}
			input := subjectObject(saved.JudgeInput)
			evidence := map[string]strictjson.Object{}
			for _, v := range subjectArray(input["evidence"]) {
				e := subjectObject(v)
				evidence[stringValue(e["check_id"])] = e
			}
			remote, unstated := 0, 0
			for _, v := range subjectArray(required) {
				r := subjectObject(v)
				e := evidence[stringValue(r["id"])]
				if r["not_run"] == "remote" {
					remote++
					if e != nil {
						t.Fatal("remote evidence or targets", e)
					}
				} else {
					if e == nil || len(subjectArray(e["targets"])) == 0 {
						t.Fatal("missing evidence or target", r)
					}
					if e["reason"] == "input_missing" {
						unstated++
					}
				}
			}
			if declaration == true && remote == 0 || declaration == nil && unstated == 0 {
				t.Fatalf("missing expected check: remote %d unstated %d", remote, unstated)
			}
		})
	}
}

// QE1 QE23: the normal publication path writes the current independent format
// versions, without obsolete offline standing members.
func TestCurrentPublishedVersions(t *testing.T) {
	// QE17 QE23 QE1

	o, d, saved := fixture(t)
	var result Result
	d.Result = &result
	if code, err := Run(o, d, io.Discard); err != nil || code == 70 {
		t.Fatal(code, err)
	}
	doc := saved.Document()
	if doc["record_version"] != "2.0" || doc["spec_version"] != "2.0" || subjectObject(saved.JudgeOutput)["rulebook_version"] != "1.1" || result.Report()["report_version"] != "6" {
		t.Fatal("wrong published versions", doc, result.Report())
	}
	for _, key := range []string{"standing", "baseline_standing"} {
		if _, exists := doc[key]; exists {
			t.Fatal("obsolete offline record member", key)
		}
		if _, exists := result.Report()[key]; exists {
			t.Fatal("obsolete offline report member", key)
		}
	}
}

// QE25: an excluded refusal is still counted and declared, but has no observed
// signs. This goes through parsing, planning, collection and publication.
func TestCurrentRemoteRefusalListed(t *testing.T) {
	o, d, saved := fixture(t)
	o.Scope = []string{"conformance", "destructive"}
	s, fault := subject.Parse([]byte(localSubject))
	if fault != nil {
		t.Fatal(fault)
	}
	requireFixtureType[strictjson.Object](t, s["facts"])["has_destructive_ops"] = true
	s["commands"] = append(subjectArray(s["commands"]), strictjson.Object{"words": strictjson.Array{"erase"}, "changes_remote": true, "class": "destructive", "writes": true, "exit_codes": nil, "byte_bound": nil, "budget_seconds": strictjson.Number("10"), "refusal": strictjson.Object{"args": strictjson.Array{"record"}, "confirm": strictjson.Object{"args": strictjson.Array{"--yes"}, "position": "end"}, "text": "confirmation required"}})
	s["declared_count"] = strictjson.Number("1")
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	var result Result
	d.Result = &result
	if code, err := Run(o, d, io.Discard); err != nil || code == 70 || code == 2 {
		t.Fatal(code, err)
	}
	for surface, listed := range map[string]any{"record": saved.Document()["listed"], "report": result.Report()["listed"]} {
		refusals := subjectObject(subjectObject(listed)["refusals"])
		checks := subjectArray(refusals["checks"])
		if len(checks) != 1 || len(subjectArray(refusals["without"])) != 0 {
			t.Fatal(surface, "remote refusal missing", refusals)
		}
		row := subjectObject(checks[0])
		if row["text"] != "confirmation required" || !strictjson.EqualJSON(row["words"], strictjson.Array{"erase"}) || !strictjson.EqualJSON(row["args"], strictjson.Array{"record"}) {
			t.Fatal(surface, "declarations missing", row)
		}
		for _, field := range []string{"confirmed_removed_file", "read_back_differed", "store_bytes_changed"} {
			value, present := row[field]
			if !present || value != nil {
				t.Fatal(surface, "unmade run reported a sign", field, row)
			}
		}
		if _, present := row["confirmed_killed"]; present {
			t.Fatal(surface, "obsolete third sign", row)
		}
	}
}
