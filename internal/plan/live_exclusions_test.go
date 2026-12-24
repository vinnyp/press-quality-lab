package plan

import (
	"reflect"
	"testing"
)

func TestLiveHintPlacement(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		in := liveFixture(t, "case-184")
		in.Mode = mode
		p := mustLive(t, in)
		ch := findLive(t, p, "mcp", "hints", nil)
		if ch.Required["crediting"] != false || ch.Preimage["invocation"] != nil || ch.Preimage["budget_seconds"] != nil || len(obj(ch.Preimage["env"])) != 0 {
			t.Fatal(ch)
		}
		listing := findLive(t, p, "mcp", "listing", nil)
		if !reflect.DeepEqual(ch.Keys, listing.Keys) {
			t.Fatal("hints must target first listing")
		}
	}
}

// QE3: assertions below cover the rules named in the proof ledger.
func TestLiveExcludedCommand(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		in := liveFixture(t, "case-184")
		in.Mode = mode
		l := obj(in.Subject["live"])
		l["runbooks"] = Array{}
		in.Subject["runbooks"] = Array{}
		l["sync"] = "none"
		l["mcp"] = "none"
		c := obj(arr(l["commands"])[0])
		words := arr(c["words"])
		c["must_not_run"] = "requires input"
		delete(c, "calls")
		delete(c, "cost_per_call")
		p := mustLive(t, in)
		for _, ch := range p.Checks {
			if same(obj(ch.Preimage["invocation"])["words"], words) {
				t.Fatalf("excluded command placed: %v", ch.Preimage)
			}
		}
		// Reason changes do not change any check identity.
		c["must_not_run"] = "needs another input"
		q := mustLive(t, in)
		if !reflect.DeepEqual(p.Checks, q.Checks) {
			for i := range p.Checks {
				if p.Checks[i].ID != q.Checks[i].ID {
					t.Fatal("reason entered id")
				}
			}
		}
	}
}

// QE3: assertions below cover the rules named in the proof ledger.
func TestLiveExcludedToolAndGap(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		in := liveFixture(t, "case-184")
		in.Mode = mode
		l := obj(in.Subject["live"])
		l["commands"] = Array{}
		in.Subject["commands"] = Array{}
		l["sync"] = "none"
		l["runbooks"] = Array{}
		in.Subject["runbooks"] = Array{}
		m := obj(l["mcp"])
		tool := obj(arr(m["tools"])[0])
		m["tools"] = Array{tool}
		m["output_budget"] = "none"
		tool["remote_effect"] = "none"
		tool["remote_safe"] = nil
		tool["must_not_run"] = "requires input"
		tool["result_bound"] = number(100)
		tool["invalid_arguments"] = nil
		delete(tool, "calls")
		delete(tool, "arguments")
		delete(tool, "budget_seconds")
		delete(tool, "cost_per_call")
		p := mustLive(t, in)
		for _, ch := range p.Checks {
			if obj(ch.Preimage["invocation"])["tool"] != nil {
				t.Fatal("excluded tool placed")
			}
		}
		for _, dim := range []string{"execution", "bounding"} {
			found := 0
			for _, ch := range p.Checks {
				if ch.Preimage["family"] == "exclusion" && ch.Preimage["dimension"] == dim {
					found++
					if ch.Required["crediting"] != true || !same(ch.Preimage["parameters"], Object{"excluded": Array{Object{"tool": tool["name"]}}}) {
						t.Fatal(ch)
					}
				}
			}
			if found != 1 {
				t.Fatalf("%s gaps=%d", dim, found)
			}
		}
	}
}

// QE3: assertions below cover the rules named in the proof ledger.
func TestLiveExclusionRoutes(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		for _, word := range []string{"sync", "list", "search", "count"} {
			t.Run(string(mode)+"_"+word, func(t *testing.T) {
				in := liveFixture(t, "case-184")
				in.Mode = mode
				l := obj(in.Subject["live"])
				sync := obj(l["sync"])
				sync["enumeration"] = Object{"max_pages": number(2)}
				c := liveCommand(in.Subject, Array{word})
				c["must_not_run"] = "requires input"
				if word == "list" {
					c["network_down"] = "store"
				}
				p := mustLive(t, in)
				wantedRemoved := map[string]bool{}
				switch word {
				case "sync":
					for _, p := range []string{"run", "list", "search", "nonsense", "count", "completeness", "enumeration"} {
						wantedRemoved[p] = true
					}
				case "list":
					for _, p := range []string{"list", "completeness", "enumeration"} {
						wantedRemoved[p] = true
					}
				case "search":
					wantedRemoved["search"] = true
					wantedRemoved["nonsense"] = true
				case "count":
					wantedRemoved["count"] = true
				}
				actual := map[string]bool{}
				for _, ch := range p.Checks {
					if ch.Preimage["family"] == "sync" {
						actual[text(ch.Preimage["probe"])] = true
					}
					if word == "sync" && ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store" {
						t.Fatal("store source label retained")
					}
				}
				for _, probe := range []string{"run", "list", "search", "nonsense", "count", "completeness", "enumeration"} {
					if actual[probe] == wantedRemoved[probe] {
						t.Fatalf("sync %s retained=%v", probe, actual[probe])
					}
				}
				if len(p.Exclusions) != 1 || len(p.Exclusions[0].Checks) == 0 {
					t.Fatal("missing exclusion evidence")
				}
			})
		}
	}
}

func TestLiveExclusionCreditRemains(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	m := obj(l["mcp"])
	tool := obj(arr(m["tools"])[0])
	tool["must_not_run"] = "requires input"
	p := mustLive(t, in)
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "exclusion" {
			t.Fatalf("credit remains on %v", ch.Preimage["dimension"])
		}
	}
}

func TestLiveExclusionNeverCredited(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	c := obj(arr(l["commands"])[0])
	c["must_not_run"] = "requires input"
	ch := Check{Subject: in.Subject, Preimage: Object{"family": "determinism", "dimension": "determinism", "invocation": Object{"words": c["words"]}}, Required: Object{"crediting": false}}
	b := &liveBuilder{in: in, live: l, p: Plan{Checks: []Check{ch}}}
	b.applyExclusions(in)
	if len(b.p.Checks) != 0 || len(b.p.Exclusions) != 1 || len(b.p.Exclusions[0].Checks) != 1 {
		t.Fatal("noncrediting removal placed a gap", b.p)
	}
}

func TestLiveExclusionRunbook(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	l["sync"] = "none"
	tool := obj(arr(obj(l["mcp"])["tools"])[0])
	tool["must_not_run"] = "requires input"
	l["runbooks"] = Array{reviewBook("excluded_book", reviewStep("read", Object{"tool": tool["name"], "arguments": Object{}}, reviewCheck("execution"))), reviewBook("kept_book", reviewStep("read", Object{"words": Array{"get"}}, reviewCheck("execution")))}
	p := mustLive(t, in)
	if len(p.Runbooks) != 1 {
		t.Fatalf("runbooks=%d", len(p.Runbooks))
	}
	for _, ch := range p.Checks {
		if ch.Preimage["runbook"] == "excluded_book" {
			t.Fatal("excluded runbook check retained")
		}
	}
	for _, st := range p.Runbooks[0].Steps {
		for _, i := range st.Required {
			if p.Checks[i].Preimage["runbook"] != "kept_book" {
				t.Fatal("schedule index not remapped")
			}
		}
	}
	if !same(p.Exclusions[0].Runbooks, Array{"excluded_book"}) {
		t.Fatal(p.Exclusions[0])
	}
}

func TestLiveExcludedForcedBudgetPlan(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	m := obj(l["mcp"])
	tool := obj(arr(m["tools"])[0])
	tool["must_not_run"] = "requires input"
	tool["cost_per_call"] = "99"
	m["output_budget"] = Object{"tool": tool["name"], "arguments": Object{}, "setting": Object{"argument": "limit"}, "unit": "bytes", "items": nil, "budget_part": nil, "signal": Object{"contains": "cut"}}
	obj(l["sync"])["enumeration"] = Object{"max_pages": number(2)}
	liveCommand(in.Subject, Array{"list"})["must_not_run"] = "requires input"
	p := mustLive(t, in)
	for _, ch := range p.Checks {
		if ch.Preimage["probe"] == "forced_budget" {
			t.Fatal("excluded forced budget retained")
		}
	}
	doc, err := p.StatedPlan(StatedInput{Request: "grade"})
	if err != nil {
		t.Fatal(err)
	}
	if obj(doc["enumerations"])["count"] != number(0) || obj(doc["server_starts"])["count"] != number(1) {
		t.Fatal(doc["enumerations"], doc["server_starts"])
	}
	for _, v := range arr(doc["invocations"]) {
		row := obj(v)
		if obj(row["target"])["tool"] == tool["name"] {
			if row["invocations"] != number(0) || row["max_calls_per_invocation"] != number(0) || row["calls_per_start"] != number(0) || row["max_cost"] != "0" || row["cost_per_call"] != "0" {
				t.Fatal(row)
			}
		}
	}
	if obj(doc["worst_case"])["cost"] != "6488064" {
		t.Fatal("excluded declared price missing from highest price")
	}
}

func TestLiveExcludedToolPositions(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	m := obj(l["mcp"])
	first := obj(arr(m["tools"])[0])
	first["must_not_run"] = "requires input"
	p := mustLive(t, in)
	next := obj(arr(m["tools"])[1])
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "mcp" && ch.Preimage["probe"] == "call" && obj(ch.Preimage["invocation"])["tool"] == next["name"] {
			if ch.Keys[0]["position"] != number(1) {
				t.Fatalf("call position %v", ch.Keys[0])
			}
			return
		}
	}
	t.Fatal("remaining tool missing")
}
