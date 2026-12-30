package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncOutputReading(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		want      int
	}{
		{"valid", `[1,2,3]`, 3},
		{"duplicate_member", `{"items":[1,2,3],"items":[1,2,3]}`, 0},
		{"deep_output", strings.Repeat("[", 65) + `1` + strings.Repeat("]", 65), 0},
		{"long_number", `[` + strings.Repeat("1", 33) + `]`, 0},
		{"long_exponent", `[1e10000]`, 0},
		{"surrogate_value", `[1,2,"\ud800"]`, 0},
		{"surrogate_member", `{"good":[1,2],"\ud800":0}`, 0},
		{"null_ignored", `[null,1,1]`, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			pointer := "/*"
			if row.name == "duplicate_member" {
				pointer = "/items/*"
			}
			got := syncOutputKeys(observe.Run{Stdout: []byte(row.raw)}, pointer)
			if len(got) != row.want {
				t.Fatalf("keys %v want size %d", got, row.want)
			}
		})
	}
}

func TestSyncSearchTruncationOrder(t *testing.T) {
	ch, e := syncRunFixture(plan.LiveMode)
	p := object(ch.Preimage["parameters"])
	p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
	p["search"] = plan.Object{"field": "/name", "key": "/keys/*", "truncation": plan.Object{"pointer": "/cut", "value": true}}
	e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":1,"name":"a"},{"id":2,"name":"b"},{"id":3,"name":"c"}]}`)
	e.Captures = e.Invocations
	sample, ok := SyncSearchSample(ch, e)
	if !ok || len(sample) != 3 {
		t.Fatal(sample, ok)
	}
	ch.Preimage["probe"] = "search"
	e.Invocations = nil
	for range sample {
		e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Stdout: []byte(`{"keys":[],"cut":false}`)}})
	}
	e.Invocations[1].Run.Stdout = []byte(`{"keys":[],"cut":true}`)
	got := syncStoreResult(ch, e)
	if got.Outcome != NotObserved || got.Cause != "listing_truncated" {
		t.Fatalf("got %+v", got)
	}
	for i := range sample {
		for _, supplied := range []string{"1", "2", "3"} {
			if syncDigest([]byte(supplied)) == sample[i].KeyDigest {
				e.Invocations[i].Run.Stdout = []byte(`{"keys":[` + supplied + `],"cut":true}`)
			}
		}
	}
	got = syncStoreResult(ch, e)
	if got.Outcome != "held" {
		t.Fatal(got)
	}
	e.Invocations[0].Run.Stdout = []byte(`{"keys":[],"cut":false}`)
	got = syncStoreResult(ch, e)
	if got.Outcome != "not_held" || got.FailureKind != "predicate" {
		t.Fatal(got)
	}
}

func TestSyncSeedFailureScope(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, probe := range []string{"run", "enumeration", "list", "search", "nonsense", "count", "completeness"} {
				t.Run(probe, func(t *testing.T) {
					ch, e := syncRunFixture(mode)
					ch.Preimage["probe"] = probe
					object(ch.Preimage["parameters"])["seed_records"] = plan.Object{"argv": plan.Array{"compute"}}
					// A failed computation affects only the record checks.
					e.Captures = []observe.Invocation{{Key: observe.Key{"computation": plan.Array{"compute"}}, Run: observe.Run{CopyChanged: true}}}
					got := level6(ch, observe.Controls{}, e)
					if probe == "run" || probe == "enumeration" {
						if got.Level != 0 {
							t.Fatal(got)
						}
					} else if got.Reason != "computation_failed" {
						t.Fatal(got)
					}
				})
			}
		})
	}
}

func TestSyncValueEdges(t *testing.T) {
	for _, row := range []struct{ name, raw, pointer, want string }{
		{"inexact_number", `{"k":9007199254740993}`, "/k", `9007199254740993`},
		{"lone_surrogate", `{"k":"\ud800"}`, "/k", `"\ud800"`},
		{"escaped_lone_surrogate", `{"k":"\uD800"}`, "/k", `"\uD800"`},
		{"surrogate_pair", `{"k":"\ud83d\ude00"}`, "/k", `"😀"`},
		{"ordinary_replacement", `{"k":"�"}`, "/k", `"�"`},
	} {
		t.Run(row.name, func(t *testing.T) {
			values := syncParts([]byte(row.raw), row.pointer)
			if len(values) != 1 || string(syncCanonical(values[0])) != row.want {
				t.Fatalf("parts %#v want %s", values, row.want)
			}
		})
	}
}

func TestSyncOutputOccurrences(t *testing.T) {
	got := syncOutputKeys(observe.Run{Stdout: []byte(`{"groups":[[1,1],[null,2],[3]]}`)}, "/groups/*/*")
	if len(got) != 3 || got["1"] != 2 || got["2"] != 1 || got["3"] != 1 {
		t.Fatal(got)
	}
}

func TestSyncCutStreams(t *testing.T) {
	for _, probe := range []string{"list", "search", "nonsense", "count", "completeness", "enumeration"} {
		t.Run(probe, func(t *testing.T) {
			ch, e := syncRunFixture(plan.LiveMode)
			ch.Preimage["probe"] = probe
			p := object(ch.Preimage["parameters"])
			p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
			p["list"] = plan.Object{"key": "/*"}
			e.Captures = e.Invocations
			e.Invocations = []observe.Invocation{{Run: observe.Run{Stdout: []byte(`[1,2,3]`), StdoutCut: true}}}
			var got Result
			if probe == "enumeration" {
				got = syncEnumerationResult(ch, e)
			} else {
				got = syncStoreResult(ch, e)
			}
			if got.Reason != "harness_fault" {
				t.Fatalf("cut stream got %+v", got)
			}
		})
	}
}

func TestSyncRecordKeyEdges(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, row := range []struct{ name, body, key, output, outcome string }{
				{"scalar_types", `{"items":[{"id":1},{"id":2},{"id":3},{"id":null},{"id":true},{"id":[]},{"id":{}}]}`, "/id", `[1,2,3]`, "held"},
				{"wildcard_single", `{"items":[{"id":[1]},{"id":[2]},{"id":[3]},{"id":[4,5]},{"id":[]}]}`, "/id/*", `[1,2,3]`, "held"},
				{"number_string_differ", `{"items":[{"id":1},{"id":2},{"id":3}]}`, "/id", `["1",2,3]`, "not_held"},
				{"inexact_equal", `{"items":[{"id":9007199254740993},{"id":2},{"id":3}]}`, "/id", `[9007199254740993,2,3]`, "held"},
				{"inexact_differ", `{"items":[{"id":9007199254740993},{"id":2},{"id":3}]}`, "/id", `[9007199254740992,2,3]`, "not_held"},
				{"surrogate_equal", `{"items":[{"id":"\ud800"},{"id":2},{"id":3}]}`, "/id", `["\ud800",2,3]`, "not_held"},
				{"surrogate_spelling_differs", `{"items":[{"id":"\ud800"},{"id":2},{"id":3}]}`, "/id", `["\uD800",2,3]`, "not_held"},
				{"duplicate_output_occurrence", `{"items":[{"id":1},{"id":2},{"id":3}]}`, "/id", `[1,1,2,3]`, "not_held"},
			} {
				t.Run(row.name, func(t *testing.T) {
					ch, e := syncRunFixture(mode)
					p := object(ch.Preimage["parameters"])
					p["records"] = plan.Object{"part": "/items/*", "key": row.key}
					p["list"] = plan.Object{"words": plan.Array{"list"}, "key": "/*"}
					e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(row.body)
					e.Captures = e.Invocations
					ch.Preimage["probe"] = "list"
					e.Invocations = []observe.Invocation{{Key: observe.Key(plan.ProbeKey("sync", "list", plan.Array{"list"}, 1)), Run: observe.Run{Stdout: []byte(row.output), Live: &observe.LiveFacts{Timing: e.Captures[0].Run.Live.Timing}}}}
					got := Resolve(ch, observe.Controls{}, e)
					if got.Fault != nil || string(got.Outcome) != row.outcome {
						t.Fatal(got)
					}
				})
			}
		})
	}
}

func TestSyncBodyReading(t *testing.T) {
	for _, row := range []struct {
		name, raw, pointer string
		want               bool
	}{
		{"nested_duplicate", `{"items":[{"id":1,"id":2}]}`, "/items/*/id", false},
		{"trailing_value", `{"id":1} {}`, "/id", false},
		{"depth_limit", strings.Repeat("[", 512) + `1` + strings.Repeat("]", 512), strings.Repeat("/0", 512), true},
		{"depth_exceeded", strings.Repeat("[", 513) + `1` + strings.Repeat("]", 513), strings.Repeat("/0", 513), false},
		{"body_number", `{"id":` + strings.Repeat("1", 1100) + `}`, "/id", true},
		{"surrogate_member_duplicates", `{"\ud800":1,"\uD800":2}`, "/*", false},
		{"surrogate_member_distinct", `{"\ud800":1,"�":2}`, "/*", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := syncParts([]byte(row.raw), row.pointer)
			if (len(got) > 0) != row.want {
				t.Fatalf("names %d want present %v", len(got), row.want)
			}
		})
	}
}

func TestSyncReportQueryBindings(t *testing.T) {
	for _, row := range []struct {
		name  string
		words plan.Array
	}{
		{"flag", plan.Array{"search", "--query=--supplied=value"}},
		{"short_flag", plan.Array{"search", "-q=--supplied=value"}},
		{"positional", plan.Array{"search", "--", "--supplied=value"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			key := observe.Key(plan.ProbeKey("sync", "search", row.words, 1))
			reported := SyncReportKey(key)
			words := array(reported["words"])
			digest := "d1d0e9f8fd1a3b223eafc7cdd1b7c63685bb522824c0df9cc3139e165aa51987"
			prefix := "sha256:"
			if row.name == "short_flag" {
				prefix = "-q=sha256:"
			}
			if row.name == "flag" {
				prefix = "--query=sha256:"
			}
			if words[len(words)-1] != prefix+digest {
				t.Fatal(words)
			}
			if array(key["words"])[len(row.words)-1] != row.words[len(row.words)-1] {
				t.Fatal("mutated execution key")
			}
		})
	}
}

func TestSyncSampleCauseNames(t *testing.T) {
	key := observe.Key(plan.ProbeKey("sync", "search", plan.Array{"search", "--query=sampled_value"}, 1))
	got := exchangeName(key, observe.Exchange{Method: "GET", Position: 2, Ordinal: 1})
	if !strings.Contains(got, `"key":"sha256:`) || strings.Contains(got, "sampled_value") {
		t.Fatal(got)
	}
	if !strings.Contains(got, `"method":"GET"`) || !strings.Contains(got, `"position":2`) || !strings.Contains(got, `"ordinal":1`) {
		t.Fatal(got)
	}
}

func TestSyncSeedCopyScope(t *testing.T) {
	for _, probe := range []string{"run", "enumeration", "list", "search", "nonsense", "count", "completeness"} {
		t.Run(probe, func(t *testing.T) {
			ch, e := syncRunFixture(plan.LiveMode)
			ch.Preimage["probe"] = probe
			object(ch.Preimage["parameters"])["seed_records"] = plan.Object{"argv": plan.Array{"compute"}}
			e.Captures = []observe.Invocation{{Key: observe.Key{"computation": plan.Array{"compute"}}, Run: observe.Run{CopyChanged: true}}}
			got := liveLevel5(ch, observe.Controls{}, e)
			if probe == "run" || probe == "enumeration" {
				if got.Level != 0 {
					t.Fatal(got)
				}
			} else if got.Reason != "harness_fault" || got.Level != 5 {
				t.Fatal(got)
			}
		})
	}
}

func TestSyncCorpusDecisionBoundary(t *testing.T) {
	paths, err := formtest.CaseFiles(".")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, path := range paths {
		path = filepath.Join(filepath.Dir(path), "preimages.json")
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		value, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
		if !ok {
			t.Fatal("preimage document", path)
		}
		for _, v := range object(value) {
			pre := object(v)
			if pre["family"] != "sync" {
				continue
			}
			for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
				if fault := LiveDecisionFault(plan.Check{Mode: mode, Preimage: pre}); fault != nil {
					t.Fatal(path, fault)
				}
				checked++
			}
		}
	}
	if checked == 0 {
		t.Fatal("no sync preimages checked")
	}
	t.Logf("checked %d live and replay sync preimages", checked)
}

func TestSyncCutStreamScope(t *testing.T) {
	for _, row := range []struct {
		name, probe string
		truncation  any
		cut         bool
		want        Reason
	}{
		{"list_stderr_needed", "list", plan.Object{"stream": "stderr", "contains": "capped"}, true, "harness_fault"},
		{"list_stderr_unused", "list", nil, true, ""},
		{"list_uncut", "list", plan.Object{"stream": "stderr", "contains": "capped"}, false, ""},
		{"count_stderr_unused", "count", plan.Object{"stream": "stderr", "contains": "capped"}, true, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, _ := syncRunFixture(plan.LiveMode)
			ch.Preimage["probe"] = row.probe
			object(ch.Preimage["parameters"])["list"] = plan.Object{"truncation": row.truncation}
			got := syncRecordCut(ch, Evidence{Invocations: []observe.Invocation{{Run: observe.Run{StderrCut: row.cut}}}})
			if got.Reason != row.want {
				t.Fatal(got)
			}
		})
	}
}

func TestSyncPageReport(t *testing.T) {
	ch, e := syncRunFixture(plan.LiveMode)
	p := object(ch.Preimage["parameters"])
	p["requests"] = "not_pinned"
	p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
	xs := []observe.Exchange{
		{Position: 1, Ordinal: 1, Class: "answered", Status: 301},
		{Position: 1, Ordinal: 2, Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[]}`)},
		{Position: 2, Ordinal: 1, Class: "answered", Status: 200, ResponseBody: []byte(`{"other":[]}`)},
		{Position: 3, Ordinal: 1, Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[{"id":1}]}`)},
	}
	e.Invocations[0].Run.Live.Exchanges = xs
	if report := SyncReport(ch, e); report["pages"] != 2 {
		t.Fatal(report)
	}
	ch.Preimage["probe"] = "list"
	e.Captures = e.Invocations
	e.Invocations = nil
	if report := SyncReport(ch, e); report["pages"] != 2 {
		t.Fatal(report)
	}
}
