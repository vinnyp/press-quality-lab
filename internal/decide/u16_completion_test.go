package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU16Determinism(t *testing.T) {
	for _, row := range []struct {
		name, first, second, pointer string
		outcome                      Outcome
		size                         int64
	}{
		{"escaped_base", `{"url":"http:\/\/one\/a"}`, `{"url":"http:\/\/two\/b"}`, "", "held", 20},
		{"whole_array", `[1]`, `[2]`, "/*", NotObserved, 0},
		{"one_field", `{"keep":1,"vary":[1]}`, `{"vary":[2],"keep":1}`, "/vary", "held", 10},
		{"minimum_size", `1`, `100`, "", "not_held", 1},
		{"exact_fallback", `9007199254740993`, `9007199254740992`, "", "not_held", 16},
		{"json_values", `{"n":1.0}`, ` {"n":1} `, "", "held", 7},
		{"literal_bytes", `first`, `second`, "", "not_held", 5},
		{"comma_member", `{"a,b":9007199254740993,"vary":1}`, `{"a,b":9007199254740993,"vary":2}`, "/vary", "held", 24},
		{"noncanonical_volatile", `{"keep":9007199254740993,"vary":1}`, `{"keep":9007199254740993,"vary":2}`, "/vary", "held", 25},
		{"surrogate_volatile", `{"keep":"\ud800","vary":1}`, `{"keep":"\ud800","vary":2}`, "/vary", "not_held", 26},
		{"noncanonical_whitespace", ` 9007199254740993 `, `9007199254740993`, "", "not_held", 16},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"family": "determinism"}}
			if row.pointer != "" {
				ch.Preimage["volatile"] = plan.Array{plan.Object{"output": plan.Array{plan.Object{"pointer": row.pointer}}}}
			}
			e := Evidence{}
			for i, raw := range []string{row.first, row.second} {
				e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Stdout: []byte(raw), Live: &observe.LiveFacts{BaseURL: []string{"http://one/a", "http://two/b"}[i], Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Class: "answered", Status: 200, ResponseBody: []byte(`{"n":1}`)}}}}})
			}
			got := liveDeterminism(ch, e)
			if got.Outcome != row.outcome || got.TargetSize == nil || *got.TargetSize != row.size {
				t.Fatalf("got %+v size %v", got, got.TargetSize)
			}
		})
	}
}

func TestU16SourceLabel(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		outcome   Outcome
	}{
		{"all_equal", `{"labels":[1,1.0]}`, "held"},
		{"one_wrong", `{"labels":[1,2]}`, "not_held"},
		{"missing", `{"labels":[]}`, "not_held"},
		{"repeated_member", `{"labels":[1],"labels":[1]}`, "not_held"},
		{"non_json", `label`, "not_held"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"family": "source_label", "probe": "remote", "parameters": plan.Object{"pointer": "/labels/*", "remote": strictjson.Number("1")}}}
			got := liveLevel8(ch, observe.Controls{}, Evidence{Invocations: []observe.Invocation{{Run: observe.Run{Stdout: []byte(row.raw)}}}})
			if got.Fault != nil || got.Outcome != row.outcome {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16StoreWholeHome(t *testing.T) {
	yes := true
	ch := plan.Check{Mode: plan.LiveMode, Keys: []plan.Object{{}}, Seed: []plan.Entry{{Path: "data", Data: []byte("seed")}}, Preimage: plan.Object{"store": "data", "bookkeeping": plan.Array{"cache/allowed"}}}
	for _, row := range []struct {
		name, path string
		outcome    Outcome
	}{{"unchanged", "", "held"}, {"cache", "cache/other", "not_held"}, {"credential_file", "supplied", "not_held"}, {"bookkeeping", "cache/allowed/log", "held"}} {
		t.Run(row.name, func(t *testing.T) {
			run := observe.Run{}
			run.Details.Home.ControlDetected = &yes
			if row.path != "" {
				run.Details.Home.Changes = append(run.Details.Home.Changes, observe.HomeChange{Path: row.path, Kind: "file", Change: "created"})
			}
			got := storeUnchanged(ch, Evidence{Invocations: []observe.Invocation{{Run: run}}})
			if got.Outcome != row.outcome {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16FailedSeed(t *testing.T) {
	for _, probe := range []string{"list", "search", "nonsense", "count", "completeness"} {
		t.Run(probe, func(t *testing.T) {
			ch, e := syncRunFixture(plan.LiveMode)
			ch.Preimage["probe"] = probe
			object(ch.Preimage["parameters"])["seed_records"] = plan.Object{"argv": plan.Array{"seed"}}
			e.Captures = append(e.Invocations, observe.Invocation{Key: observe.Key{"computation": plan.Array{"seed"}}, Run: observe.Run{End: observe.End{Code: 1}}})
			e.Invocations[0].Run.Stdout = []byte(`[]`)
			got := syncStoreResult(ch, e)
			if got.Outcome != NotObserved || got.Reason != "computation_failed" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16StoreSourceConditions(t *testing.T) {
	for _, row := range []struct {
		name                string
		syncCode, storeCode int
		cause               string
	}{
		{"success", 0, 0, ""}, {"sync_failed", 1, 0, "sync_ended"}, {"fallback_failed", 0, 1, "fallback_not_taken"}, {"sync_before_fallback", 1, 1, "sync_ended"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := syncRunFixture(plan.LiveMode)
			object(ch.Subject["live"])["sync"] = ch.Preimage["parameters"]
			e.Invocations[0].Run.End.Code = row.syncCode
			e.Captures = e.Invocations
			ch.Preimage = plan.Object{"family": "source_label", "probe": "store", "parameters": plan.Object{"pointer": "/source", "store": "store"}, "invocation": plan.Object{"words": plan.Array{"sync"}}, "earlier": plan.Array{}, "expected": nil}
			run := observe.Run{Stdout: []byte(`{"source":"store"}`), End: observe.End{Code: row.storeCode}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}
			e.Invocations = []observe.Invocation{{Run: run}}
			got := Resolve(ch, observe.Controls{}, e)
			if row.cause == "" {
				if got.Outcome != "held" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != NotObserved || got.Cause != row.cause {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16SeedDoesNotDecideRunOrEnumeration(t *testing.T) {
	ch, e := syncRunFixture(plan.LiveMode)
	p := object(ch.Preimage["parameters"])
	p["seed_records"] = plan.Object{"argv": plan.Array{"seed"}}
	failed := observe.Invocation{Key: observe.Key{"computation": plan.Array{"seed"}}, Run: observe.Run{End: observe.End{Code: 1}}}
	e.Captures = []observe.Invocation{failed}
	if got := syncRunResult(ch, e); got.Outcome != "held" {
		t.Fatalf("run %+v", got)
	}
	ch.Preimage["probe"] = "enumeration"
	p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
	p["list"] = plan.Object{"key": "/*"}
	p["enumeration"] = plan.Object{"paging": "unpaged", "max_pages": strictjson.Number("1")}
	e.Invocations = nil
	for _, when := range []string{"before", "after"} {
		e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key(plan.EnumerationKey(when, 1)), Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[{"id":1},{"id":2},{"id":3}]}`)}}}}})
	}
	e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Stdout: []byte(`[1,2,3]`)}})
	if got := syncEnumerationResult(ch, e); got.Outcome != "held" {
		t.Fatalf("enumeration %+v", got)
	}
}

func TestU16StoreSourceDeclaredSuccess(t *testing.T) {
	ch, e := syncRunFixture(plan.LiveMode)
	object(ch.Subject["live"])["sync"] = ch.Preimage["parameters"]
	e.Captures = e.Invocations
	ch.Preimage = plan.Object{"family": "source_label", "probe": "store", "parameters": plan.Object{"pointer": "/source", "store": "store"}, "invocation": plan.Object{"words": plan.Array{"read"}}, "earlier": plan.Array{}, "expected": nil}
	ch.Subject["commands"] = append(array(ch.Subject["commands"]), plan.Object{"words": plan.Array{"read"}, "exit_codes": plan.Array{strictjson.Number("7")}})
	object(ch.Subject["live"])["commands"] = append(array(object(ch.Subject["live"])["commands"]), plan.Object{"words": plan.Array{"read"}})
	e.Invocations = []observe.Invocation{{Run: observe.Run{Stdout: []byte(`{"source":"store"}`), End: observe.End{Code: 7}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}}}
	if got := Resolve(ch, observe.Controls{}, e); got.Outcome != "held" {
		t.Fatalf("got %+v", got)
	}
}

func TestU16ComparisonRemoval(t *testing.T) {
	for _, row := range []struct{ name, raw, pointer, want string }{
		{"first", ` [1,9007199254740993,2] `, "/0", ` [9007199254740993,2] `},
		{"middle", `[9007199254740993,1,2]`, "/1", `[9007199254740993,2]`},
		{"last", `[9007199254740993,1]`, "/1", `[9007199254740993]`},
		{"all", `[1,2]`, "/*", `[]`},
		{"nested", `{"rows":[{"a":9007199254740993,"b":1},{"a":9007199254740993,"b":2}]}`, "/rows/*/b", `{"rows":[{"a":9007199254740993},{"a":9007199254740993}]}`},
		{"escaped", `{"a/b":1,"a~b":9007199254740993}`, "/a~1b", `{"a~b":9007199254740993}`},
		{"unmatched", ` {"a":9007199254740993} `, "/missing", ` {"a":9007199254740993} `},
		{"surrogate_member_unmatched", `{"\ud800":9007199254740993}`, "/�", `{"\ud800":9007199254740993}`},
		{"root", `[9007199254740993]`, "", `null`},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, _ := comparisonBody([]byte(row.raw), plan.Array{plan.Object{"pointer": row.pointer}}, true)
			if string(got) != row.want {
				t.Fatalf("got %s want %s", got, row.want)
			}
		})
	}
}

func TestU16SourceWithoutSyncRun(t *testing.T) {
	ch, _ := syncRunFixture(plan.LiveMode)
	object(ch.Subject["live"])["sync"] = ch.Preimage["parameters"]
	ch.Preimage = plan.Object{"family": "source_label", "probe": "store"}
	got := sourceLabelSyncCondition(ch, Evidence{})
	if got.Outcome != NotObserved || got.Cause != "sync_ended" {
		t.Fatalf("got %+v", got)
	}
}
