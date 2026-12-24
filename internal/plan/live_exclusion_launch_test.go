package plan

import (
	"fmt"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/rulebook"
)

func TestExclusionFullLaunchWords(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		for _, args := range []string{"live_args", "store_only_args"} {
			t.Run(string(mode)+args, func(t *testing.T) {
				in := liveFixture(t, "case-184")
				in.Mode = mode
				l := obj(in.Subject["live"])
				l["runbooks"] = Array{}
				in.Subject["runbooks"] = Array{}
				c := liveCommand(in.Subject, Array{"list"})
				c["calls"] = Object{"min": number(0), "max": number(1)}
				c["prints_source"] = true
				c["needs_credential"] = true
				c[args] = Array{"drain"}
				if args == "store_only_args" {
					obj(obj(l["sync"])["list"])[args] = Array{"drain"}
				}
				c["network_down"] = "store"
				child := copyObject(DeclaredCommand(in.Subject, Array{"list"}))
				child["words"] = Array{"list", "drain"}
				in.Subject["commands"] = append(arr(in.Subject["commands"]), child)
				decl := copyObject(c)
				decl["words"] = child["words"]
				decl["must_not_run"] = "requires input"
				decl["live_args"] = Array{}
				l["commands"] = append(arr(l["commands"]), decl)
				p := mustLive(t, in)
				if args == "live_args" {
					for _, family := range []string{"byte_bound", "exit_codes", "store_unchanged", "determinism", "source_label", "error_path"} {
						found := false
						for _, removed := range p.Exclusions[0].Checks {
							if removed.Preimage["family"] == family {
								found = true
							}
						}
						if !found {
							t.Fatalf("missing removed family %s", family)
						}
					}
				}
				for _, ch := range p.Checks {
					if ch.Preimage["family"] == "discovery" {
						continue
					}
					for _, k := range ch.Keys {
						if k["words"] != nil && same(DeclaredCommand(in.Subject, arr(k["words"]))["words"], child["words"]) {
							t.Fatalf("excluded launch: %v %v", ch.Preimage, k)
						}
					}
				}
				if len(p.Exclusions) != 1 || len(p.Exclusions[0].Checks) == 0 {
					t.Fatal("missing removals")
				}
			})
		}
	}
}

func TestExcludedBookCannotOwnOnceWriter(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		for _, toolWriter := range []bool{false, true} {
			for _, blockedTool := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s_writer_tool_%v_blocked_tool_%v", mode, toolWriter, blockedTool), func(t *testing.T) {
					in := liveFixture(t, "case-184")
					in.Mode = mode
					l := obj(in.Subject["live"])
					in.Subject["runbooks"] = Array{}
					blocked := liveCommand(in.Subject, Array{"get"})
					blockedCall := Object{"words": Array{"get"}}
					if blockedTool {
						blocked = obj(arr(obj(l["mcp"])["tools"])[0])
						blockedCall = Object{"tool": blocked["name"], "arguments": Object{}}
					}
					blocked["must_not_run"] = "requires input"
					writer := liveCommand(in.Subject, Array{"sync"})
					call := Object{"words": Array{"sync"}}
					if toolWriter {
						writer = obj(arr(obj(l["mcp"])["tools"])[1])
						call = Object{"tool": writer["name"], "arguments": Object{}}
					}
					writer["remote_effect"] = "writes"
					writer["remote_safe"] = "once"
					message := reviewCheck("error-message-quality")
					message["predicate"] = "stderr_contains"
					message["expected"] = Object{"literal": "input required"}
					first := reviewBook("excluded", reviewStep("write", call, reviewCheck("execution")), reviewStep("blocked", blockedCall, message))
					second := reviewBook("retained", reviewStep("write", call, reviewCheck("execution")))
					first["modes"] = Array{"live", "replay"}
					second["modes"] = Array{"live", "replay"}
					l["runbooks"] = Array{first, second}
					p := mustLive(t, in)
					if len(p.Runbooks) != 1 || p.Checks[p.Runbooks[0].Steps[0].Required[0]].Preimage["runbook"] != "retained" {
						t.Fatalf("retained writer missing: %v", p.Runbooks)
					}
					for _, ch := range p.Checks {
						for _, k := range ch.Keys {
							if k["runbook"] == "excluded" || obj(k["start"])["runbook"] == "excluded" {
								t.Fatal("orphaned writer", k)
							}
						}
					}
					if !same(p.Exclusions[0].Runbooks, Array{"excluded"}) {
						t.Fatal("missing book removal", p.Exclusions)
					}
					messageGap := false
					for _, ch := range p.Checks {
						messageGap = messageGap || ch.Preimage["family"] == "exclusion" && ch.Preimage["dimension"] == "error-message-quality"
					}
					if !messageGap {
						t.Fatal("missing error-message-quality gap")
					}
					doc, err := p.StatedPlan(StatedInput{Request: "grade"})
					if err != nil {
						t.Fatal(err)
					}
					wantStarts := 4
					if blockedTool {
						wantStarts = 1
					}
					if toolWriter {
						wantStarts++
					}
					if obj(doc["server_starts"])["count"] != number(wantStarts) {
						t.Fatal(doc)
					}
				})
			}
		}
	}
}

func TestDestructiveToolScopePlan(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		for _, allowed := range []bool{false, true} {
			in := liveFixture(t, "case-184")
			in.Mode = mode
			in.Scopes = []rulebook.Scope{"conformance"}
			if allowed {
				in.Scopes = append(in.Scopes, "destructive")
			}
			l := obj(in.Subject["live"])
			l["runbooks"] = Array{}
			in.Subject["runbooks"] = Array{}
			tool := obj(arr(obj(l["mcp"])["tools"])[1])
			tool["remote_effect"] = "writes"
			tool["remote_safe"] = true
			tool["destructive"] = true
			obj(obj(l["mcp"])["output_budget"])["tool"] = tool["name"]
			p := mustLive(t, in)
			if len(p.Exclusions) != 0 {
				t.Fatal("destructive removal became exclusion", p.Exclusions)
			}
			for _, ch := range p.Checks {
				if ch.Preimage["family"] == "exclusion" {
					t.Fatal("destructive removal placed gap")
				}
				if ch.Preimage["probe"] == "forced_budget" && !allowed {
					t.Fatal("destructive forced budget retained")
				}
			}
			doc, err := p.StatedPlan(StatedInput{Request: "grade"})
			if err != nil {
				t.Fatal(err)
			}
			starts := 1
			if allowed {
				starts = 4
			}
			if obj(doc["server_starts"])["count"] != number(starts) {
				t.Fatal(doc["server_starts"])
			}

			found := false
			for _, ch := range p.Checks {
				for _, k := range ch.Keys {
					if k["kind"] == "tool_call" && k["tool"] == tool["name"] {
						found = true
					}
				}
			}
			if found != allowed {
				t.Fatalf("tool scheduled=%v allowed=%v", found, allowed)
			}
		}
	}
}

func TestExclusionSyncLaunchWords(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		for _, role := range []string{"sync", "list", "search", "count"} {
			t.Run(string(mode)+"_"+role, func(t *testing.T) {
				in := liveFixture(t, "case-184")
				in.Mode = mode
				l := obj(in.Subject["live"])
				l["runbooks"] = Array{}
				in.Subject["runbooks"] = Array{}
				sync := obj(l["sync"])
				sync["enumeration"] = Object{"max_pages": number(2)}
				c := liveCommand(in.Subject, Array{role})
				child := copyObject(DeclaredCommand(in.Subject, Array{role}))
				child["words"] = Array{role, "drain"}
				in.Subject["commands"] = append(arr(in.Subject["commands"]), child)
				decl := copyObject(c)
				decl["words"] = child["words"]
				decl["remote_effect"] = "none"
				decl["remote_safe"] = nil
				decl["must_not_run"] = "requires input"
				l["commands"] = append(arr(l["commands"]), decl)
				if role == "sync" {
					c["live_args"] = Array{"drain"}
				} else {
					obj(sync[role])["store_only_args"] = Array{"drain"}
				}
				p := mustLive(t, in)
				probes := []string{role}
				switch role {
				case "sync":
					probes = []string{"run", "list", "search", "nonsense", "count", "completeness", "enumeration"}
				case "list":
					probes = []string{"list", "completeness", "enumeration"}
				case "search":
					probes = []string{"search", "nonsense"}
				}
				for _, probe := range probes {
					found := false
					for _, ch := range p.Exclusions[0].Checks {
						if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == probe {
							found = true
						}
					}
					if !found {
						t.Fatalf("missing removed sync/%s", probe)
					}
					for _, ch := range p.Checks {
						if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == probe {
							t.Fatalf("retained sync/%s", probe)
						}
					}
				}
				doc, err := p.StatedPlan(StatedInput{Request: "grade"})
				if err != nil {
					t.Fatal(err)
				}
				wantEnumerations := 2
				if role == "sync" || role == "list" {
					wantEnumerations = 0
				}
				if obj(doc["enumerations"])["count"] != number(wantEnumerations) {
					t.Fatal(doc["enumerations"])
				}
			})
		}
	}
}
