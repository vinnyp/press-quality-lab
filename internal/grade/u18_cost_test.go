package grade

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func costRead(t *testing.T, path string) strictjson.Object {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	v, ok := strictjson.Read(b, strictjson.Bounds{Bytes: 32 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok {
		t.Fatal(path)
	}
	return subjectObject(v)
}
func TestU18CostCorpus(t *testing.T) {
	paths, e := filepath.Glob("../../docs/specs/conformance-collection-1.2/cases/*/case.json")
	if e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, path := range paths {
		fixture := costRead(t, path)
		expected := subjectObject(subjectObject(subjectObject(subjectObject(fixture["expect"])["report"])["live"])["summary"])["cost_report"]
		if expected == nil {
			continue
		}
		count++
		t.Run(fmt.Sprintf("case%d", count), func(t *testing.T) {
			dir := filepath.Dir(path)
			doc := costRead(t, filepath.Join(dir, "plan.json"))
			subj := costRead(t, filepath.Join(dir, "subject.json"))
			live := subjectObject(subj["live"])
			price := "0"
			for _, v := range subjectArray(live["commands"]) {
				c := subjectObject(v)
				if string(strictjson.Write(c["words"])) == string(strictjson.Write(subjectObject(live["sync"])["command"])) {
					price = stringValue(c["cost_per_call"])
				}
			}
			observations := []CallCount{}
			// The corpus supplies observed traffic as input and its complete cost report as oracle.
			for _, v := range subjectArray(subjectObject(expected)["calls"]) {
				r := subjectObject(v)
				n, err := strconv.ParseUint(fmt.Sprint(r["calls"]), 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				observations = append(observations, CallCount{subjectObject(r["target"]), n})
			}
			got := CostReport(doc, price, observations)
			if string(strictjson.Write(got)) != string(strictjson.Write(expected)) {
				t.Fatalf("%s\ngot %s\nwant %s", path, strictjson.Write(got), strictjson.Write(expected))
			}
		})
	}
	if count == 0 {
		t.Fatal("no cost corpus rows")
	}
}

func TestU18CostRules(t *testing.T) {
	doc := strictjson.Object{"invocations": strictjson.Array{
		strictjson.Object{"target": strictjson.Object{"words": strictjson.Array{"z"}}, "max_calls": strictjson.Number("1"), "cost_per_call": "0.125"},
		strictjson.Object{"target": strictjson.Object{"tool": "a"}, "max_calls": strictjson.Number("5"), "cost_per_call": "0.2"},
		strictjson.Object{"target": strictjson.Object{"words": strictjson.Array{"unused"}}, "max_calls": strictjson.Number("0"), "cost_per_call": "9"}}, "server_starts": strictjson.Object{"max_calls": strictjson.Number("1")}, "enumerations": strictjson.Object{"max_pages": strictjson.Number("4")}}
	observations := []CallCount{{strictjson.Object{"engine": "identity_check"}, 1}, {strictjson.Object{"engine": "enumeration"}, 2}, {strictjson.Object{"engine": "server_start"}, 3}, {strictjson.Object{"tool": "a"}, 1}, {strictjson.Object{"words": strictjson.Array{"z"}}, 2}}
	want := `{"bypass_counted":false,"calls":[{"calls":2,"cost":"0.25","target":{"words":["z"]}},{"calls":1,"cost":"0.2","target":{"tool":"a"}},{"calls":3,"cost":"0.6","target":{"engine":"server_start"}},{"calls":2,"cost":"0.6","target":{"engine":"enumeration"}},{"calls":1,"cost":"0","target":{"engine":"identity_check"}}],"overruns":[{"calls_over":1,"cost_over":"0.125","target":{"words":["z"]}},{"calls_over":2,"cost_over":"0.4","target":{"engine":"server_start"}}],"total_calls":9,"total_cost":"1.65"}`
	if got := string(strictjson.Write(CostReport(doc, "0.3", observations))); got != want+"\n" {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

func TestU18ServerStartHighestPrice(t *testing.T) {
	doc := strictjson.Object{"invocations": strictjson.Array{
		strictjson.Object{"target": strictjson.Object{"tool": "lower"}, "max_calls": strictjson.Number("0"), "cost_per_call": "1.2"},
		strictjson.Object{"target": strictjson.Object{"tool": "higher"}, "max_calls": strictjson.Number("0"), "cost_per_call": "9.125"},
	}, "server_starts": strictjson.Object{"max_calls": strictjson.Number("1")}}
	want := `{"bypass_counted":false,"calls":[{"calls":2,"cost":"18.25","target":{"engine":"server_start"}}],"overruns":[{"calls_over":1,"cost_over":"9.125","target":{"engine":"server_start"}}],"total_calls":2,"total_cost":"18.25"}`
	if got := string(strictjson.Write(CostReport(doc, "0", []CallCount{{Target: strictjson.Object{"engine": "server_start"}, Calls: 2}}))); got != want+"\n" {
		t.Fatalf("server price: %s", got)
	}
}
