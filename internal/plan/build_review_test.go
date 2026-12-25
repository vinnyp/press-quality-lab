package plan

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func reviewCheck(dim string) Object {
	return Object{"dimension": dim, "predicate": "stdout_json_equals", "path": nil, "expected": Object{"literal": Array{}}, "precondition": nil, "exit_codes": nil, "compares": nil, "expects_truncation": false}
}
func reviewStep(name string, call Object, checks ...Object) Object {
	a := Array{}
	for _, c := range checks {
		a = append(a, c)
	}
	return Object{"name": name, "call": call, "budget_seconds": number(30), "checks": a}
}
func reviewBook(name string, steps ...Object) Object {
	a := Array{}
	for _, st := range steps {
		a = append(a, st)
	}
	return Object{"name": name, "modes": Array{"live"}, "steps": a}
}
func authoredCheck(t *testing.T, p Plan, step string) Check {
	t.Helper()
	for _, ch := range p.Checks {
		if ch.Preimage["step"] == step {
			return ch
		}
	}
	t.Fatalf("missing authored step %s", step)
	return Check{}
}
func TestCanaryMinimumEntropy(t *testing.T) {
	// Adjacent lengths straddle 64 bits. Only base-16 can hit exactly 64;
	// base-64 jumps from 60 to 66, decimal from about 63.1 to 66.4.
	for _, row := range []struct {
		alphabet      string
		below, enough int
	}{{"hex-lower", 15, 16}, {"hex-upper", 15, 16}, {"digits", 19, 20}, {"alnum-lower", 12, 13}, {"alnum", 10, 11}, {"base64", 10, 11}, {"base64url", 10, 11}, {"printable", 10, 11}} {
		for _, ranged := range []bool{false, true} {
			for _, enough := range []bool{false, true} {
				name := row.alphabet
				if ranged {
					name += "Range"
				}
				if enough {
					name += "AtLeast64"
				} else {
					name += "Below64"
				}
				t.Run(name, func(t *testing.T) {
					n := row.below
					if enough {
						n = row.enough
					}
					length := any(number(n + 1))
					if ranged {
						length = Object{"min": number(n + 1), "max": number(n + 20)}
					}
					live := Object{"credentials": Array{Object{"secret": true, "form": Object{"prefix": "é", "length": length, "alphabet": row.alphabet}}}}
					if got := canaryPlaced(live); got != enough {
						t.Fatalf("placed=%v want %v", got, enough)
					}
				})
			}
		}
	}
}
func TestMCPPlaceholdersPlanNoRuns(t *testing.T) {
	ph := Object{"placeholder": "Supply declaration."}
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	l["mcp"] = ph
	p := mustLive(t, in)
	for _, probe := range []string{"start", "listing"} {
		ch := findLive(t, p, "mcp", probe, nil)
		if len(ch.Keys) != 0 {
			t.Fatal("placeholder starts server")
		}
	}
	doc, _ := statedFixture(t, p)
	if obj(doc["server_starts"])["count"] != number(0) {
		t.Fatal(doc["server_starts"])
	}
	in = liveFixture(t, "case-184")
	obj(obj(in.Subject["live"])["mcp"])["output_budget"] = ph
	p = mustLive(t, in)
	ch := findLive(t, p, "mcp", "forced_budget", nil)
	if len(ch.Keys) != 0 || ch.Preimage["invocation"] != nil {
		t.Fatal(ch)
	}
	liveDiff(t, "env", ch.Preimage["env"], Object{})
	liveDiff(t, "parameters", ch.Preimage["parameters"], Object{"output_budget": ph})
}
func TestDiscoveryCommandsUseCanonicalJSONOrder(t *testing.T) {
	in := liveFixture(t, "case-182")
	c := copyObject(obj(arr(in.Subject["commands"])[0]))
	d := copyObject(c)
	c["words"] = Array{"a"}
	d["words"] = Array{"a", "b"}
	in.Subject["commands"] = Array{c, d}
	p := mustLive(t, in)
	ch := findLive(t, p, "discovery", nil, nil)
	liveDiff(t, "command order", obj(ch.Preimage["parameters"])["commands"], Array{Array{"a", "b"}, Array{"a"}})
}
func TestMissingLiveEntryStillPlacesStoreComparison(t *testing.T) {
	in := liveFixture(t, "case-182")
	obj(arr(in.Subject["commands"])[0])["writes"] = true
	l := obj(in.Subject["live"])
	l["commands"] = arr(l["commands"])[1:]
	findLive(t, mustLive(t, in), "store_unchanged", nil, Array{"list"})
}
func TestOwnStepPinsExchangeReads(t *testing.T) {
	in := liveFixture(t, "case-182")
	l := obj(in.Subject["live"])
	pin := reviewCheck("flag-conformance")
	pin["predicate"] = "request_sequence"
	pin["expected"] = Object{"literal": Object{"requests": Array{Object{"method": "GET", "path": "items", "query": Array{}, "body": nil}}, "paging": Object{"kind": "cursor", "part": "/next", "param": "page", "step": nil, "limit": nil, "limit_arg": nil}}}
	comp := Object{"argv": Array{"/bin/echo"}, "budget_seconds": number(1), "declared_files": Array{}, "captures": Array{}, "reads": Array{"first"}}
	check := reviewCheck("response-correctness")
	check["expected"] = Object{"computation": comp}
	first := reviewStep("first", Object{"words": Array{"list"}}, pin, check)
	second := reviewStep("second", Object{"words": Array{"list"}}, pin, check)
	unpinned := reviewCheck("response-correctness")
	comp2 := copyObject(comp)
	comp2["reads"] = Array{"unpinned"}
	unpinned["expected"] = Object{"computation": comp2}
	l["runbooks"] = Array{reviewBook("reads", first, second, reviewStep("unpinned", Object{"words": Array{"list"}}, unpinned))}
	p := mustLive(t, in)
	examined := 0
	for _, ch := range p.Checks {
		if ch.Preimage["predicate"] != "stdout_json_equals" {
			continue
		}
		examined++
		if ch.Preimage["step"] == "unpinned" && ch.Required["crediting"] != false {
			t.Fatal("own unpinned reads credited")
		}
		if ch.Preimage["step"] == "first" && ch.Required["crediting"] != true {
			t.Fatal("own pinned reads lost credit")
		}
		if ch.Preimage["step"] == "second" && ch.Required["crediting"] != false {
			t.Fatal("other step pinned reads credited")
		}
	}
	if examined != 3 {
		t.Fatalf("examined=%d want 3", examined)
	}
}
func TestAuthoredLiveDeterminismUsesCallWords(t *testing.T) {
	in := liveFixture(t, "case-182")
	c := reviewCheck("determinism")
	c["compares"] = Object{"steps": Array{"first", "second"}}
	l := obj(in.Subject["live"])
	l["runbooks"] = Array{reviewBook("repeat", reviewStep("first", Object{"words": Array{"list"}}, c), reviewStep("second", Object{"words": Array{"list"}}, c))}
	p := mustLive(t, in)
	if authoredCheck(t, p, "first").Required["crediting"] != true {
		t.Fatal("same live call lost credit")
	}
	obj(obj(arr(obj(arr(l["runbooks"])[0])["steps"])[1])["call"])["words"] = Array{"get"}
	if authoredCheck(t, mustLive(t, in), "first").Required["crediting"] != false {
		t.Fatal("different calls credited")
	}
}
func TestToolCompletenessUsesToolMarker(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	tool := obj(arr(obj(l["mcp"])["tools"])[0])
	c := reviewCheck("completeness-signaling")
	c["expected"] = Object{"computation": Object{"argv": Array{"/bin/echo"}, "budget_seconds": number(1), "declared_files": Array{}, "captures": Array{}, "reads": Array{"tool"}}}
	l["runbooks"] = Array{reviewBook("tool", reviewStep("tool", Object{"tool": tool["name"], "arguments": Object{}}, c))}
	if authoredCheck(t, mustLive(t, in), "tool").Required["crediting"] != true {
		t.Fatal("tool marker ignored")
	}
	tool["end_marker"] = nil
	if authoredCheck(t, mustLive(t, in), "tool").Required["crediting"] != false {
		t.Fatal("absent marker credited")
	}
}
func TestIdempotencyMayCheckStoreFromReader(t *testing.T) {
	in := liveFixture(t, "case-182")
	l := obj(in.Subject["live"])
	writer := obj(arr(l["commands"])[4])
	writer["remote_safe"] = true
	writer["local_writes"] = true
	c := reviewCheck("idempotency")
	c["compares"] = Object{"steps": Array{"one", "two"}}
	c["expected"] = Object{"computation": Object{"argv": Array{"/bin/echo"}, "budget_seconds": number(1), "declared_files": Array{}, "captures": Array{}, "reads": Array{"one"}}}
	l["runbooks"] = Array{reviewBook("apply", reviewStep("one", Object{"words": Array{"create"}}, reviewCheck("execution")), reviewStep("two", Object{"words": Array{"create"}}, reviewCheck("execution")), reviewStep("reader", Object{"words": Array{"list"}}, c))}
	if authoredCheck(t, mustLive(t, in), "reader").Required["crediting"] != true {
		t.Fatal("store reader must credit repeated writer under credit table section 2")
	}
	declared := obj(arr(in.Subject["commands"])[4])
	declared["writes"] = false
	writer["local_writes"] = false
	if authoredCheck(t, mustLive(t, in), "reader").Required["crediting"] != false {
		t.Fatal("offline writes credited without live local writes")
	}
	declared["class"] = "destructive"
	writer["local_writes"] = true
	in.Scopes = []rulebook.Scope{"conformance", "destructive"}
	if authoredCheck(t, mustLive(t, in), "reader").Required["crediting"] != true {
		t.Fatal("destructive writer lost credit")
	}
	declared["class"] = "safe"
	declared["writes"] = true
	book := obj(arr(l["runbooks"])[0])
	steps := arr(book["steps"])
	book["steps"] = Array{steps[0], steps[2]}
	if authoredCheck(t, mustLive(t, in), "reader").Required["crediting"] != false {
		t.Fatal("single writer credited")
	}
}
func TestRunOnceTrimsRepeatedAuthoredWrites(t *testing.T) {
	in := liveFixture(t, "case-182")
	l := obj(in.Subject["live"])
	writer := obj(arr(l["commands"])[5])
	writer["remote_effect"] = "writes"
	writer["remote_safe"] = "once"
	call := Object{"words": Array{"sync"}}
	check := reviewCheck("execution")
	l["runbooks"] = Array{reviewBook("first", reviewStep("one", call, check), reviewStep("two", call, check)), reviewBook("second", reviewStep("before", Object{"words": Array{"list"}}, check), reviewStep("three", call, check), reviewStep("after", Object{"words": Array{"list"}}, check))}
	p := mustLive(t, in)
	for _, ch := range p.Checks {
		if ch.Preimage["step"] == "two" || ch.Preimage["step"] == "three" || ch.Preimage["step"] == "after" {
			t.Fatal("repeated write remains required")
		}
	}
	authoredCheck(t, p, "before")
	authoredCheck(t, p, "one")
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "sync" || ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store" {
			t.Fatal("sync retained after writer's runbook run")
		}
	}
	n := 0
	for _, o := range p.Omitted {
		if o.Cause == "run_once" {
			n++
		}
	}
	if n != 7 {
		t.Fatalf("omissions=%d want 7 (one retry pair, three steps, sync and store source label)", n)
	}
	doc, _ := statedFixture(t, p)
	e := obj(arr(doc["invocations"])[5])
	if e["invocations"] != number(1) || e["remote_write_runs"] != number(1) {
		t.Fatalf("run counts %v", e)
	}
}
func TestRunOnceToolDoesNotTakeFamilyPosition(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	m := obj(l["mcp"])
	tools := arr(m["tools"])
	writer := obj(tools[3])
	writer["remote_safe"] = "once"
	m["tools"] = Array{writer, tools[0]}
	l["runbooks"] = Array{reviewBook("writer", reviewStep("write", Object{"tool": writer["name"], "arguments": Object{}}, reviewCheck("execution")))}
	p := mustLive(t, in)
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "mcp" && ch.Preimage["probe"] == "call" && obj(ch.Preimage["invocation"])["tool"] == "list_items" {
			if ch.Keys[0]["position"] != number(1) {
				t.Fatalf("position=%v", ch.Keys)
			}
			return
		}
	}
	t.Fatal("no reader call")
}
func TestStatedSeedAndLiteralPayloads(t *testing.T) {
	in := liveFixture(t, "case-182")
	in.Subject["seed"] = Object{"placeholder": "Supply seed."}
	c := reviewCheck("response-correctness")
	c["expected"] = Object{"literal": Object{"argv": Array{"invented"}, "declared_files": Array{"absent"}}}
	obj(in.Subject["live"])["runbooks"] = Array{reviewBook("literal", reviewStep("read", Object{"words": Array{"list"}}, c))}
	doc, _ := statedFixture(t, mustLive(t, in))
	if obj(doc["digests"])["seed"] != nil {
		t.Fatal("placeholder became digest")
	}
	liveDiff(t, "computations", obj(doc["digests"])["computations"], Array{})
}
func TestStatedExactCostsAndServerMaximum(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	for _, v := range arr(l["commands"]) {
		obj(v)["cost_per_call"] = "0.02"
	}
	m := obj(l["mcp"])
	for _, v := range arr(m["tools"]) {
		obj(v)["cost_per_call"] = "0.125"
	}
	m["calls_per_start"] = Object{"min": number(1), "max": number(2)}
	doc, _ := statedFixture(t, mustLive(t, in))
	want := []string{"0.5", "0.16", "0", "0", "0", "0.44", "2.25", "0.375", "1.125", "0"}
	for i, v := range arr(doc["invocations"]) {
		e := obj(v)
		if e["max_cost"] != want[i] {
			t.Fatalf("entry %d cost=%v want %s", i, e["max_cost"], want[i])
		}
		if i >= 6 && e["calls_per_start"] != number(2) {
			t.Fatal("minimum used for server calls")
		}
	}
	liveDiff(t, "totals", doc["totals"], Object{"calls": number(93), "cost": "5.85", "unit": "synthetic"})
	liveDiff(t, "worst", doc["worst_case"], Object{"calls": number(65536), "cost": "8192"})
}
func TestStatedRefusesUnpricedAndUnknownRequests(t *testing.T) {
	for _, row := range []string{"cost", "calls", "name", "unknown", "offline"} {
		t.Run(row, func(t *testing.T) {
			in := liveFixture(t, "case-182")
			p := mustLive(t, in)
			if _, e := p.StatedPlan(StatedInput{Request: "grade"}); e != nil {
				t.Fatal(e)
			}
			request := "grade"
			ph := Object{"placeholder": "Fill declaration."}
			switch row {
			case "cost":
				obj(arr(obj(in.Subject["live"])["commands"])[0])["cost_per_call"] = ph
			case "calls":
				obj(arr(obj(in.Subject["live"])["commands"])[0])["calls"] = ph
			case "name":
				obj(arr(obj(in.Subject["live"])["credentials"])[0])["env"] = ph
			case "unknown":
				request = "unknown"
			case "offline":
				p.input.Mode = OfflineMode
			}
			_, e := p.StatedPlan(StatedInput{Request: request})
			f, ok := e.(*Fault)
			if !ok || f.Rule != "QL26" {
				t.Fatalf("refusal=%v", e)
			}
		})
	}
}
func TestApprovalComputationDigests(t *testing.T) {
	in := liveFixture(t, "case-184")
	c := reviewCheck("response-correctness")
	c["expected"] = Object{"computation": Object{"argv": Array{"computations/derive"}, "declared_files": Array{"fixtures/data"}, "captures": Array{}, "reads": Array{}, "budget_seconds": number(1)}}
	obj(in.Subject["live"])["runbooks"] = Array{reviewBook("derive", reviewStep("read", Object{"words": Array{"list"}}, c))}

	pre := reviewCheck("response-correctness")
	pre["precondition"] = Object{"computation": Object{"argv": Array{"computations/before"}, "declared_files": Array{"fixtures/before"}, "captures": Array{}, "reads": Array{}, "budget_seconds": number(1)}}
	obj(in.Subject["live"])["runbooks"] = append(arr(obj(in.Subject["live"])["runbooks"]), reviewBook("precondition", reviewStep("before", Object{"words": Array{"list"}}, pre)))
	off := reviewStep("offline", nil, reviewCheck("execution"))
	delete(off, "call")
	off["words"] = Array{"list"}
	obj(arr(off["checks"])[0])["expected"] = Object{"computation": Object{"argv": Array{"computations/offline"}, "declared_files": Array{"fixtures/offline"}, "captures": Array{}, "budget_seconds": number(1)}}
	in.Subject["runbooks"] = Array{Object{"name": "offline", "steps": Array{off}}}
	obj(in.Subject["live"])["modes"] = Array{Object{"runbook": "offline", "modes": Array{"live"}}}
	in.Files["computations/before"] = []byte("before")
	in.Files["fixtures/before"] = []byte("before data")
	in.Files["computations/offline"] = []byte("offline")
	in.Files["fixtures/offline"] = []byte("offline data")
	in.Files["computations/derive"] = []byte("program")
	in.Files["fixtures/data"] = []byte("data")
	p := mustLive(t, in)
	doc, e := p.StatedPlan(StatedInput{Request: "grade", MCPDigest: strings.Repeat("a", 64)})
	if e != nil {
		t.Fatal(e)
	}
	// Independent literal SHA-256 values for the fixture bytes.
	liveDiff(t, "program digest", obj(doc["digests"])["computations"], Array{"6db7d803e74f1ffa7d8f5adc0bf95b3e15bf4c8373fffadf546227cc6c6742cb", "1310ca2c8932dbd118668bd97442558a3e1f546b5e15c69699dfbd6024f548d8", "8e2c7ac508139a02af859de64a4743c1f3946837279332c35ec8f5ddf20654ae"})
	liveDiff(t, "file digest", obj(doc["digests"])["declared_files"], Array{"6c15ec05c94f6e7cc1d5d051adda406f4b89a93d57858feb80b4eb538c0a25f4", "3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7", "e1befdeca8cec5495106eee715637153cb12392b95f9c6bd513b040314685c1a"})
	if obj(doc["digests"])["mcp_executable"] != strings.Repeat("a", 64) {
		t.Fatal("MCP executable digest omitted")
	}
	delete(in.Files, "fixtures/data")
	_, _, e = p.approvalFiles()
	f, ok := e.(*Fault)
	if !ok || f.Rule != "QL26" {
		t.Fatalf("missing file=%v", e)
	}
}

func TestRunbookScopeAndFirstOmissionCause(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	// A runbook with no in-scope check must not start its MCP server.
	l["runbooks"] = Array{reviewBook("outside", reviewStep("tool", Object{"tool": "list_items", "arguments": Object{}}, reviewCheck("steering")))}
	p := mustLive(t, in)
	if len(p.Runbooks) != 0 {
		t.Fatal("outside book placed")
	}
	found := false
	for _, o := range p.Omitted {
		if o.Runbook == "outside" {
			found = true
			if o.Cause != "scope" {
				t.Fatal(o)
			}
		}
	}
	if !found {
		t.Fatal("scope omission missing")
	}
	doc, _ := statedFixture(t, p)
	if obj(doc["server_starts"])["count"] != number(4) {
		t.Fatal("outside book added server start")
	}
	// A mode omission is decided first, even if the book also uses a blocked writer.
	book := reviewBook("offline", reviewStep("writer", Object{"words": Array{"create"}}, reviewCheck("execution")))
	book["modes"] = Array{"replay"}
	l["runbooks"] = Array{book}
	p = mustLive(t, in)
	found = false
	for _, o := range p.Omitted {
		if o.Runbook == "offline" {
			found = true
			if o.Cause != "mode" {
				t.Fatalf("first cause overwritten: %v", o)
			}
		}
	}
	if !found {
		t.Fatal("mode omission missing")
	}
}
func TestToolStepDoesNotResolveBareCommandClass(t *testing.T) {
	// The tool skip is defence in depth: nil tool words cannot equal the
	// bare command's non-nil empty array under reflect.DeepEqual. Removing
	// only that skip has no failing mutant today.
	in := liveFixture(t, "case-184")
	in.Subject["commands"] = append(arr(in.Subject["commands"]), Object{"words": Array{}, "class": "destructive", "writes": true, "budget_seconds": number(30), "byte_bound": nil, "exit_codes": Array{number(0)}})
	l := obj(in.Subject["live"])
	l["runbooks"] = Array{reviewBook("tools", reviewStep("read", Object{"tool": "list_items", "arguments": Object{}}, reviewCheck("execution")))}
	p := mustLive(t, in)
	authoredCheck(t, p, "read")
	for _, o := range p.Omitted {
		if o.Runbook == "tools" {
			t.Fatal(o)
		}
	}
}
func TestDestructiveCommandOmissionNamesScope(t *testing.T) {
	in := liveFixture(t, "case-182")
	c := obj(arr(in.Subject["commands"])[1])
	c["class"] = "destructive"
	p := mustLive(t, in)
	found := false
	for _, o := range p.Omitted {
		if o.Family == "command" && same(o.Target, Object{"words": Array{"get"}}) {
			found = true
			if o.Cause != "scope" {
				t.Fatal(o)
			}
		}
	}
	if !found {
		t.Fatal("scope omission missing")
	}
}
func TestBasicBadKeyBudgetUsesFirstRunnableCommand(t *testing.T) {
	for _, row := range []string{"basic", "unfilledFirst", "bareFirst", "notBasic", "bearerPart", "wrongHeaderPart"} {
		t.Run(row, func(t *testing.T) {
			in := liveFixture(t, "case-182")
			l := obj(in.Subject["live"])
			secret := obj(arr(l["credentials"])[0])
			secret["location"] = Object{"header": "Authorization", "scheme": "Basic"}
			user := Object{"env": "SYNTHETIC_USER", "secret": false, "part_of": secret["env"], "form": nil, "location": Object{"header": "Authorization", "scheme": "Basic"}}
			l["credentials"] = Array{user, secret}
			if row == "notBasic" {
				secret["location"] = Object{"query": "key"}
				user["location"] = Object{"query": "user"}
			}
			if row == "bearerPart" {
				user["location"] = Object{"header": "Authorization", "scheme": "Bearer"}
			}
			if row == "wrongHeaderPart" {
				user["location"] = Object{"header": "X-User", "scheme": "Basic"}
			}
			if row == "unfilledFirst" {
				obj(arr(in.Subject["commands"])[0])["class"] = Object{"placeholder": "Supply class."}
			}
			if row == "bareFirst" {
				base := copyObject(obj(arr(in.Subject["commands"])[1]))
				base["words"] = Array{}
				in.Subject["commands"] = append(arr(in.Subject["commands"]), base)
				live := copyObject(obj(arr(l["commands"])[1]))
				live["words"] = Array{}
				l["commands"] = append(arr(l["commands"]), live)
			}
			doc, _ := statedFixture(t, mustLive(t, in))
			entries := arr(doc["invocations"])
			total := 0
			for _, v := range entries {
				total += intValue(obj(v)["bad_key_calls"])
			}
			want := 1
			if row == "notBasic" || row == "bearerPart" || row == "wrongHeaderPart" {
				want = 3
			}
			if total != want {
				t.Fatalf("bad-key total=%d want %d", total, want)
			}
			if row == "unfilledFirst" {
				if obj(entries[0])["invocations"] != number(0) || obj(entries[1])["bad_key_calls"] != number(1) {
					t.Fatal("unrunnable command consumed Basic budget")
				}
			}
			if row == "bareFirst" {
				if obj(entries[len(entries)-1])["bad_key_calls"] != number(1) {
					t.Fatal("file order consumed Basic budget before bare command")
				}
			}
		})
	}
}
func TestSyncPlaceholderZeroesStatedInvocations(t *testing.T) {
	for _, field := range []string{"class", "writes", "localWrites"} {
		t.Run(field, func(t *testing.T) {
			in := liveFixture(t, "case-182")
			l := obj(in.Subject["live"])
			obj(l["sync"])["enumeration"] = Object{"max_pages": number(3)}
			control, _ := statedFixture(t, mustLive(t, in))
			liveDiff(t, "runnable enumeration", control["enumerations"], Object{"count": number(2), "max_pages": number(6)})
			ph := Object{"placeholder": "Supply declaration."}
			if field == "localWrites" {
				obj(arr(l["commands"])[5])["local_writes"] = ph
			} else {
				obj(arr(in.Subject["commands"])[5])[field] = ph
			}
			doc, _ := statedFixture(t, mustLive(t, in))
			entry := obj(arr(doc["invocations"])[5])
			if entry["invocations"] != number(0) || entry["bad_key_calls"] != number(0) || entry["max_calls"] != number(0) || obj(doc["enumerations"])["count"] != number(0) {
				t.Fatal(entry)
			}
		})
	}
}
func TestCorpusDynamicKeyAllowances(t *testing.T) {
	in := liveFixture(t, "case-182")
	p := mustLive(t, in)
	for _, k := range []Object{ProbeKey("discovery", nil, Array{"new", "--help"}, 1), ProbeKey("sync", "search", Array{"search", "--query=observed"}, 1), ProbeKey("sync", "nonsense", Array{"search", "--query=synthetic"}, 1)} {
		if !corpusDynamicKey(in.Subject, p, k) {
			t.Fatalf("observation key refused: %v", k)
		}
		bad := copyObject(k)
		bad["occurrence"] = number(2)
		if corpusDynamicKey(in.Subject, p, bad) {
			t.Fatal("extra occurrence accepted")
		}
	}
	for _, k := range []Object{ProbeKey("discovery", nil, Array{"new"}, 1), ProbeKey("sync", "search", Array{"other", "--query=x"}, 1), ProbeKey("sync", "search", Array{"search", "--wrong=x"}, 1), ProbeKey("unrelated", nil, Array{}, 1)} {
		if corpusDynamicKey(in.Subject, p, k) {
			t.Fatalf("invented key accepted: %v", k)
		}
	}
	in = liveFixture(t, "case-489")
	p = mustLive(t, in)
	var found bool
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "error_path" && ch.Preimage["probe"] == "canary_bad_key" {
			found = true
			inv := obj(ch.Preimage["invocation"])
			w := append(append(Array{}, arr(inv["words"])...), arr(inv["args"])...)
			k := ProbeKey("error_path", "canary_bad_key", w, 1)
			if !corpusDynamicKey(in.Subject, p, k) {
				t.Fatal("hypothetical target refused")
			}
			k["words"] = Array{"invented"}
			if corpusDynamicKey(in.Subject, p, k) {
				t.Fatal("unplaced canary accepted wrong command")
			}
			break
		}
	}
	if !found {
		t.Fatal("no canary check")
	}
}

func TestDiscoveryCanonicalizationReturnsError(t *testing.T) {
	in := liveFixture(t, "case-182")
	obj(arr(in.Subject["commands"])[0])["words"] = Array{strictjson.Number("invalid")}
	if _, err := Build(in); err == nil || !strings.Contains(err.Error(), "discovery command canonicalization:") {
		t.Fatal("discovery error not returned", err)
	}
}

func TestRunOnceOwnerKeepsNamesSeparate(t *testing.T) {
	in := liveFixture(t, "case-182")
	live := obj(in.Subject["live"])
	writer := obj(arr(live["commands"])[5])
	writer["remote_effect"] = "writes"
	writer["remote_safe"] = "once"
	call := Object{"words": Array{"sync"}}
	live["runbooks"] = Array{reviewBook("a/b", reviewStep("c", call, reviewCheck("execution"))), reviewBook("a", reviewStep("before", Object{"words": Array{"list"}}, reviewCheck("execution")), reviewStep("b/c", call, reviewCheck("execution")))}
	p := mustLive(t, in)
	authoredCheck(t, p, "c")
	authoredCheck(t, p, "before")
	for _, ch := range p.Checks {
		if ch.Preimage["step"] == "b/c" {
			t.Fatal("different owner reused writer")
		}
	}
}

// QL12 and section 12: only offline-declared generated families are placed.
func TestCommandWithoutLiveEntry(t *testing.T) {
	for _, fixture := range []string{"case-352", "case-353", "case-354"} {
		t.Run(fixture, func(t *testing.T) {
			in := liveFixture(t, fixture)
			// Rename the missing declaration to prove placement follows content.
			for _, v := range arr(in.Subject["commands"]) {
				if same(obj(v)["words"], Array{"ghost"}) {
					obj(v)["words"] = Array{"undeclaredLive"}
				}
			}
			p := mustLive(t, in)
			counts := map[string]int{}
			for _, ch := range p.Checks {
				if !same(obj(ch.Preimage["invocation"])["words"], Array{"undeclaredLive"}) {
					continue
				}
				counts[text(ch.Preimage["family"])]++
			}
			want := map[string]int{"byte_bound": 1, "exit_codes": 1, "store_unchanged": 1}
			if !reflect.DeepEqual(counts, want) {
				t.Fatal(counts, want)
			}
		})
	}
}
