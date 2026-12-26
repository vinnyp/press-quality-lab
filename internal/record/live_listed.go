package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strconv"
)

// LiveListed builds QE25's hints and exclusions, outside the judge input.
// Invocations are actual observations, including shared runs only once by key.
func LiveListed(p plan.Plan, runs []observe.Invocation) Object {
	listed := Object{"probes": nil, "refusals": nil, "rows": nil, "hints": nil, "exclusions": nil, "masks": nil, "stdin": nil}
	if len(p.Checks) == 0 || !p.Checks[0].Mode.IsLive() {
		return listed
	}
	if p.Checks[0].Mode == plan.ReplayMode {
		listed["masks"] = Object{"guarded": Array{}, "marked": Array{}}
	}
	sub := p.Checks[0].Subject
	live := object(sub["live"])
	mcp := object(live["mcp"])
	var hints *observe.MCPFacts
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "mcp" && ch.Preimage["probe"] == "hints" {
			for _, inv := range runs {
				// The start check keeps a copy of this run without its listing.
				if inv.Key["kind"] == "server_start" && inv.Key["family"] == "mcp" && inv.Key["occurrence"] == strictjson.Number("1") && inv.Run.Live != nil && inv.Run.Live.MCP != nil && inv.Run.Live.MCP.ListingObserved {
					hints = inv.Run.Live.MCP
					break
				}
			}
		}
	}
	if hints != nil {
		tools := Array{}
		writers, destructive := 0, 0
		for _, v := range array(mcp["tools"]) {
			decl := object(v)
			var first *observe.ToolHints
			contradicts := false
			for i := range hints.Hints {
				h := &hints.Hints[i]
				if h.Name != decl["name"] {
					continue
				}
				if first == nil {
					first = h
				}
				contradicts = contradicts || decide.HintContradicts(decl, *h)
			}
			if first == nil {
				continue
			}
			if decl["remote_effect"] == "writes" {
				writers++
			}
			if decl["destructive"] == true {
				destructive++
			}
			effect := decl["remote_effect"]
			if _, ok := effect.(Object); ok {
				effect = "placeholder"
			}
			tools = append(tools, Object{"tool": decl["name"], "remote_effect": effect, "destructive": decl["destructive"], "read_only_hint": first.ReadOnly, "destructive_hint": first.Destructive, "contradicts": contradicts})
		}
		listed["hints"] = Object{"writers_compared": listedNumber(writers), "destructive_compared": listedNumber(destructive), "tools": tools}
	}
	if listedScope(p, "steering") && !listedScope(p, "conformance") && !listedScope(p, "destructive") {
		return listed
	}
	entries := Array{}
	gaps := Array{}
	destructiveTools := Array{}
	for _, ex := range p.Exclusions {
		checks := Array{}
		for _, ch := range ex.Checks {
			checks = append(checks, Object{"family": ch.Preimage["family"], "probe": ch.Preimage["probe"], "dimension": ch.Preimage["dimension"]})
		}
		entries = append(entries, Object{"entry": ex.Entry, "reason": ex.Reason, "checks": checks, "runbooks": ex.Runbooks})
	}
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "exclusion" {
			gaps = append(gaps, ch.Preimage["dimension"])
		}
	}
	if !listedScope(p, "destructive") {
		for _, v := range array(mcp["tools"]) {
			decl := object(v)
			if decl["destructive"] == true {
				destructiveTools = append(destructiveTools, decl["name"])
			}
		}
	}
	ran := 0
	for _, v := range array(live["commands"]) {
		decl := object(v)
		seen := false
		for _, inv := range runs {
			if inv.Key["family"] == "discovery" || inv.Key["computation"] != nil || inv.Run.Live != nil && inv.Run.Live.CouldNotStart || inv.Run.CopyChanged {
				continue
			}
			if inv.Key["words"] != nil && strictjson.EqualJSON(plan.DeclaredCommand(sub, array(inv.Key["words"]))["words"], decl["words"]) {
				seen = true
			}
		}
		if seen {
			ran++
		}
	}
	for _, v := range array(mcp["tools"]) {
		decl := object(v)
		seen := false
		for _, inv := range runs {
			if inv.Key["kind"] == "tool_call" && inv.Key["tool"] == decl["name"] && !inv.Run.CopyChanged && inv.Run.Live != nil && !inv.Run.Live.CouldNotStart && (inv.Run.Live.MCP == nil || !inv.Run.Live.MCP.ServerEnded) {
				seen = true
			}
		}
		if seen {
			ran++
		}
	}
	listed["exclusions"] = Object{"declared": listedNumber(len(array(live["commands"])) + len(array(mcp["tools"]))), "ran": listedNumber(ran), "entries": entries, "gaps": gaps, "destructive_tools": destructiveTools}
	return listed
}
func listedNumber(n int) any { return strictjson.Number(strconv.Itoa(n)) }

// MaskListed applies the record's masking path before publication or display.
func MaskListed(v Object, m *Masker) Object { return object(maskEngineValue(v, m)) }
