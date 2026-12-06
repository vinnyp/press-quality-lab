package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestSyncSampleReport(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			p := plan.Object{"records": plan.Object{"part": "/items/*", "key": "/id"}, "search": plan.Object{"field": "/name", "key": "/*", "query": plan.Object{"flag": "--query"}}}
			key := plan.ProbeKey("sync", "search", plan.Array{"search", "--query=sampled_value"}, 1)
			ch := collect.Check{Plan: plan.Check{Mode: mode, Preimage: plan.Object{"family": "sync", "probe": "search", "parameters": p}, Keys: []plan.Object{key}}, Invocations: []observe.Invocation{{Key: observe.Key(key), Run: observe.Run{Stdout: []byte(`[]`), StdoutSeen: 2}}}, Captures: []observe.Invocation{{Key: observe.Key(plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)), Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[{"id":"record_value","name":"sampled_value"},{"id":2,"name":"bad\u0000value"},{"id":true,"name":"ignored"}]}`)}}}}}}}
			ch.Result.Outcome = "held"
			r, err := checkResolution(ch, record.NewMasker(nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			observed := subjectObject(r.Observed)
			for _, field := range []string{"invocations", "sync"} {
				if observed[field] == nil {
					t.Fatal("missing", field)
				}
			}
			resolution, _, err := record.Build(record.Input{Mode: mode, Plan: plan.Plan{Checks: []plan.Check{ch.Plan}}, Results: map[string]record.Resolution{ch.Plan.ID: r}, Masker: record.NewMasker(nil, nil)})
			if err != nil {
				t.Fatal(err)
			}
			raw := strictjson.Write(resolution)
			if !bytes.Contains(raw, []byte(`"sync":`)) || !bytes.Contains(raw, []byte(`"invocations":`)) {
				t.Fatal("missing report metadata", string(raw))
			}
			if bytes.Contains(raw, []byte("sampled_value")) || bytes.Contains(raw, []byte("record_value")) || bytes.Contains(raw, []byte("bad")) {
				t.Fatal("raw value in resolution", string(raw))
			}
			sync := subjectObject(observed["sync"])
			sample := subjectObject(subjectArray(sync["sample"])[0])
			if sample["key_sha256"] != "67a697a31270ec2ba8b43fecc203ffab325dd82cc8eaedf8408203e029c58eb5" || sample["value_sha256"] != "4071a6bec6d7e4c404e508045b91a6c7d2ef898c1bf012bdb228d75e8e490558" {
				t.Fatal(sample)
			}

			if len(subjectArray(sync["sample"])) != 1 || len(subjectArray(sync["skipped"])) != 2 || len(subjectArray(sync["expected_keys"])) != 2 {
				t.Fatal(sync)
			}
		})
	}
}
