package record

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestTargets(t *testing.T) {
	// QE8: ordered invocation and artifact targets, including E-1's no-run store.
	// QE9: mixed, offline and no-invocation tiers. QT2: overrides every tier.
	for _, row := range []struct {
		name, probe string
		keys        []Object
		path        any
		want        Array
		tier        string
	}{
		{"NoInvocation", "store_unchanged", nil, "data", Array{Object{"kind": "invocation", "id": "a", "tier": "live"}}, "live"},
		{"OfflineStore", "store_unchanged", []Object{{"offline_args": Array{"--offline"}}}, "data", Array{Object{"kind": "invocation", "id": "a", "tier": "offline"}, Object{"kind": "artifact", "id": "data", "tier": "offline"}}, "offline"},
		{"MixedSecret", "planted_secret", []Object{{"env": Array{"OFFLINE"}}, {}}, "token", Array{Object{"kind": "invocation", "id": "a#1", "tier": "offline"}, Object{"kind": "invocation", "id": "a#2", "tier": "live"}, Object{"kind": "artifact", "id": "token", "tier": "live"}}, "live"},
		{"Discovery", "discovery", []Object{{}, {}}, nil, Array{Object{"kind": "invocation", "id": "a#1", "tier": "live"}, Object{"kind": "invocation", "id": "a#2", "tier": "live"}}, "live"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{ID: "a", Required: Object{}, Preimage: Object{"probe": row.probe, "store": row.path, "parameters": Object{"path": row.path}}, Keys: row.keys}
			for _, scripted := range []bool{false, true} {
				doc, _, err := Build(Input{Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: map[string]Resolution{"a": {Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.NetworkUnverifiable}}}, Scripted: scripted})
				if err != nil {
					t.Fatal(err)
				}
				claimed := "live"
				if scripted {
					claimed = "scripted"
				}
				if doc["claimed_tier"] != claimed {
					t.Fatal("claimed tier", doc["claimed_tier"])
				}
				ev := assertType[Object](t, assertType[Array](t, doc["evidence"])[0])
				want := row.want
				tier := row.tier
				if scripted {
					tier = "scripted"
					want = Array{}
					for _, v := range row.want {
						o := assertType[Object](t, v)
						want = append(want, Object{"kind": o["kind"], "id": o["id"], "tier": "scripted"})
					}
				}
				if !reflect.DeepEqual(ev["targets"], want) || ev["tier"] != tier {
					t.Fatalf("%v", ev)
				}
			}
		})
	}
}

func TestBounds(t *testing.T) {
	// QE10: exact 4 MiB and 15 MiB boundaries, chosen digest and fault.
	value := strings.Repeat("x", (4<<20)-6) // string encoding + null = exactly 4 MiB.
	ev := Object{"expected": value, "observed": nil}
	doc := Object{"evidence": Array{ev}}
	if err := bound(doc, Array{ev}); err != nil || ev["expected"] != value {
		t.Fatal("exact value cap", err)
	}
	ev = Object{"expected": value + "x", "observed": nil}
	doc = Object{"evidence": Array{ev}}
	// Keeping expected would overflow once observed's digest is included.
	if err := bound(doc, Array{ev}); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`"` + value + `x"`)
	wantDigest := Object{"bytes": len(raw), "sha256": fmt.Sprintf("%x", sha256.Sum256(raw))}
	if !reflect.DeepEqual(ev["expected"], wantDigest) {
		t.Fatalf("digest %v", ev["expected"])
	}
	for _, extra := range []int{0, 1} {
		a := Object{"expected": strings.Repeat("a", 1000), "observed": strings.Repeat("b", 1000)}
		b := Object{"expected": strings.Repeat("c", 1000), "observed": strings.Repeat("d", 1000)}
		evidence := Array{a, b}
		d := Object{"evidence": evidence, "padding": ""}
		d["padding"] = strings.Repeat("p", (15<<20)-strictjson.Length(d)+extra)
		if err := bound(d, evidence); err != nil {
			t.Fatal(err)
		}
		if strictjson.Length(d) > 15<<20 {
			t.Fatal("record too large")
		}
		_, changed := b["expected"].(Object)
		if changed != (extra == 1) {
			t.Fatal("reverse pass boundary")
		}
		if extra == 1 {
			raw := []byte(`"` + strings.Repeat("c", 1000) + `"`)
			want := Object{"bytes": 1002, "sha256": fmt.Sprintf("%x", sha256.Sum256(raw))}
			if !reflect.DeepEqual(b["expected"], want) || b["observed"] != strings.Repeat("d", 1000) {
				t.Fatal("reverse digest order")
			}
		}
	}
	d := Object{"padding": strings.Repeat("p", 15<<20)}
	if err := bound(d, Array{}); err == nil {
		t.Fatal("unfittable accepted")
	} else if f, ok := err.(*Fault); !ok || f.Rule != "QE10" {
		t.Fatal(err)
	}
}

func TestAbsentResolution(t *testing.T) {
	// QE8: absent or empty resolutions cannot produce evidence.
	ch := plan.Check{ID: "a"}
	for _, r := range []map[string]Resolution{nil, {"a": {Result: decide.Result{}}}} {
		d, _, err := Build(Input{Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: r})
		if fault, ok := err.(*Fault); d != nil || !ok || fault.Rule != "QE8" {
			t.Fatalf("built unresolved evidence: %v", err)
		}
	}
}

func TestValueTotalBoundary(t *testing.T) {
	// QE10: replacing a value past the cap must still satisfy the total cap.
	e := Object{"expected": strings.Repeat("x", (4<<20)-5), "observed": nil}
	if err := bound(Object{"evidence": Array{e}}, Array{e}); err != nil {
		t.Fatal(err)
	}
	size := strictjson.Length(e["expected"]) - 1 + strictjson.Length(e["observed"]) - 1
	if size > 4<<20 {
		t.Fatalf("values occupy %d bytes; cap is %d", size, 4<<20)
	}
}

func TestFactsAndMarkers(t *testing.T) {
	// QS4: every fact passes through as given. QE11: markers pass through.
	for _, b := range []bool{false, true} {
		for _, bounding := range []string{"none", "declared"} {
			facts := Object{"read_only": b, "has_destructive_ops": b, "store_backed": b, "has_cli": b, "bounding": bounding}
			markers := Array{Object{"record": "example", "dimension": "execution"}}
			doc, _, err := Build(Input{SubjectFacts: facts, Markers: markers})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(doc["subject_facts"], facts) || !reflect.DeepEqual(doc["markers"], markers) {
				t.Fatal("changed subject declarations")
			}
		}
	}
}

func TestEvidenceFieldsAndOrder(t *testing.T) {
	// QE7: required entries are unchanged. QE8: every evidence field is carried.
	// QE10: the value cap follows check-id order, independent of plan order.
	p := plan.Plan{Checks: []plan.Check{{ID: "b", Required: Object{"id": "b"}}, {ID: "a", Required: Object{"id": "a"}}}}
	r := Resolution{Result: decide.Result{Outcome: "not_held"}, FailureKind: "predicate", TargetSize: 3, PreconditionObserved: true, Expected: "wanted", Observed: "actual"}
	doc, _, err := Build(Input{Plan: p, Results: map[string]Resolution{"a": r, "b": r}})
	if err != nil {
		t.Fatal(err)
	}
	want := Object{"check_id": "a", "outcome": "not_held", "reason": nil, "failure_kind": "predicate", "target_size": 3, "precondition_observed": true, "expected": "wanted", "observed": "actual", "targets": Array{Object{"kind": "invocation", "id": "a", "tier": "live"}}, "tier": "live", "evaluator": Object{"kind": "deterministic", "model": nil}}
	if !reflect.DeepEqual(assertType[Array](t, doc["evidence"])[0], want) || !reflect.DeepEqual(doc["required"], Array{Object{"id": "a"}, Object{"id": "b"}}) {
		t.Fatal("changed fields or order", doc)
	}
	if p.Checks[0].ID != "b" {
		t.Fatal("mutated caller's plan")
	}
}

func TestValuePrefixBoundary(t *testing.T) {
	// QE10: include suffix digests in the exact 4 MiB boundary; expected
	// precedes observed. The next byte forces both original values out.
	for _, extra := range []int{0, 1} {
		// A digest of this 1002-byte string is 90 serialized bytes.
		expected := strings.Repeat("x", (4<<20)-90-2+extra)
		observed := strings.Repeat("y", 1000)
		e := Object{"expected": expected, "observed": observed}
		if err := bound(Object{"evidence": Array{e}}, Array{e}); err != nil {
			t.Fatal(err)
		}
		raw := []byte(`"` + observed + `"`)
		want := Object{"bytes": 1002, "sha256": fmt.Sprintf("%x", sha256.Sum256(raw))}
		if !reflect.DeepEqual(e["observed"], want) {
			t.Fatal("observed digest", e["observed"])
		}
		if extra == 0 {
			if e["expected"] != expected || strictjson.Length(e["expected"])-1+strictjson.Length(e["observed"])-1 != 4<<20 {
				t.Fatal("longest prefix not kept at exact cap")
			}
		} else {
			raw = []byte(`"` + expected + `"`)
			want = Object{"bytes": len(raw), "sha256": fmt.Sprintf("%x", sha256.Sum256(raw))}
			if !reflect.DeepEqual(e["expected"], want) {
				t.Fatal("expected digest", e["expected"])
			}
		}
	}
}

func assertType[T any](t *testing.T, v any) T {
	t.Helper()
	x, ok := v.(T)
	if !ok {
		t.Fatalf("unexpected type %T", v)
	}
	return x
}

func TestBuildFault(t *testing.T) {
	// QE10: the public builder returns no partial record on an unfittable input.
	doc, _, err := Build(Input{Markers: Array{strings.Repeat("x", 15<<20)}})
	f, ok := err.(*Fault)
	if doc != nil || !ok || f.Rule != "QE10" {
		t.Fatalf("document returned: %t; fault: %v", doc != nil, err)
	}
}
