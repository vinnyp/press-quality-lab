package plan

import (
	"reflect"
	"testing"
)

func TestExcludedToolListedProbeOrder(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		in := liveFixture(t, "case-184")
		in.Mode = mode
		live := obj(in.Subject["live"])
		live["runbooks"], in.Subject["runbooks"] = Array{}, Array{}
		tool := obj(arr(obj(live["mcp"])["tools"])[0])
		tool["remote_effect"], tool["remote_safe"] = "none", nil
		tool["invalid_arguments"], tool["result_bound"] = Object{"invalid": true}, number(1024)
		tool["must_not_run"] = "requires input"
		p := mustLive(t, in)
		got := []string{}
		for _, ch := range p.Exclusions[0].Checks {
			got = append(got, text(ch.Preimage["probe"]))
		}
		want := []string{"call", "invalid", "recovers", "bounding", "forced_budget"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s probes=%v want %v", mode, got, want)
		}
	}
}

func TestExcludedDeclaredPriceStillBoundsCosts(t *testing.T) {
	for _, kind := range []string{"command", "tool"} {
		t.Run(kind, func(t *testing.T) {
			in := liveFixture(t, "case-184")
			live := obj(in.Subject["live"])
			live["runbooks"], in.Subject["runbooks"], live["sync"] = Array{}, Array{}, "none"
			for _, v := range arr(live["commands"]) {
				obj(v)["cost_per_call"] = "0"
			}
			m := obj(live["mcp"])
			for _, v := range arr(m["tools"]) {
				obj(v)["cost_per_call"] = "0"
			}
			m["calls_per_start"] = Object{"min": number(1), "max": number(2)}
			entry := obj(arr(live["commands"])[0])
			if kind == "tool" {
				entry = obj(arr(m["tools"])[0])
			}
			entry["remote_effect"], entry["remote_safe"], entry["must_not_run"], entry["cost_per_call"] = "none", nil, "requires input", "99"
			doc, _ := statedFixture(t, mustLive(t, in))
			for _, v := range arr(doc["invocations"]) {
				row := obj(v)
				if kind == "tool" && obj(row["target"])["tool"] == entry["name"] && row["calls_per_start"] != number(2) {
					t.Fatalf("excluded calls_per_start=%v want 2", row["calls_per_start"])
				}
			}
			if obj(doc["worst_case"])["cost"] != "6488064" {
				t.Fatalf("worst=%v", doc["worst_case"])
			}
			want := "0"
			if kind == "tool" {
				want = "198"
			}
			if obj(doc["totals"])["cost"] != want {
				t.Fatalf("totals=%v want cost %s", doc["totals"], want)
			}
			for _, v := range arr(doc["invocations"]) {
				row := obj(v)
				if same(obj(row["target"])["words"], entry["words"]) && kind == "command" || obj(row["target"])["tool"] == entry["name"] && kind == "tool" {
					if row["cost_per_call"] != "0" || row["max_cost"] != "0" || row["max_calls"] != number(0) {
						t.Fatal(row)
					}
				}
			}
		})
	}
}

func TestExcludedOptionalStatedFields(t *testing.T) {
	for _, kind := range []string{"command", "tool"} {
		for _, field := range []string{"calls", "cost_per_call", "arguments", "budget_seconds", "all"} {
			if kind == "command" && (field == "arguments" || field == "budget_seconds") {
				continue
			}
			t.Run(kind+"_"+field, func(t *testing.T) {
				in := liveFixture(t, "case-184")
				live := obj(in.Subject["live"])
				entry := obj(arr(live["commands"])[0])
				if kind == "tool" {
					entry = obj(arr(obj(live["mcp"])["tools"])[0])
				}
				entry["remote_effect"], entry["remote_safe"], entry["must_not_run"] = "none", nil, "requires input"
				fields := []string{field}
				if field == "all" {
					fields = []string{"calls", "cost_per_call"}
					if kind == "tool" {
						fields = append(fields, "arguments", "budget_seconds")
					}
				}
				for _, name := range fields {
					delete(entry, name)
				}
				for _, mode := range []Mode{LiveMode, ReplayMode} {
					in.Mode = mode
					p := mustLive(t, in)
					for _, ch := range p.Checks {
						inv := obj(ch.Preimage["invocation"])
						if kind == "tool" && inv["tool"] == entry["name"] || kind == "command" && same(inv["words"], entry["words"]) {
							t.Fatalf("excluded entry retained: %v", ch.Preimage)
						}
					}
					if mode == LiveMode {
						statedFixture(t, p)
					}
				}
			})
		}
	}
}
