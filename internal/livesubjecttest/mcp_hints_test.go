package livesubjecttest

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

func TestMCPHintForms(t *testing.T) {
	good := formtest.BuildLive(t, "known_good")
	for _, name := range []string{"right", "writer_reader", "not_destructive", "malformed", "twice", "breaks_off"} {
		t.Run(name, func(t *testing.T) {
			bin := formtest.BuildLive(t, "mcp_hints_"+name)
			for _, revision := range []string{"2026-07-28", "2025-11-25", "2025-06-18"} {
				t.Run("revision_"+strings.ReplaceAll(revision, "-", "_"), func(t *testing.T) {
					input := mcpOpen(revision) + rpc(2, "tools/list", mcpParams(revision, map[string]any{})) + rpc(3, "tools/list", mcpParams(revision, map[string]any{"cursor": "2"}))
					input += rpc(4, "tools/list", mcpParams(revision, map[string]any{"cursor": "bad"})) + rpc(5, "unknown", mcpParams(revision, map[string]any{}))
					for i, call := range []struct {
						name string
						args map[string]any
					}{
						{"list_items", map[string]any{}}, {"get_item", map[string]any{"id": "a"}}, {"search_items", map[string]any{"query": "a"}}, {"create_item", map[string]any{}},
						{"get_item", map[string]any{"id": 7}}, {"get_item", map[string]any{"id": "b"}}, {"unknown", map[string]any{}},
					} {
						input += mcpCall(revision, call.name, call.args, 6+i)
					}
					control := runMCPForm(t, good, input)
					successful(t, control)
					got := runMCPForm(t, bin, input)
					successful(t, got)
					base, responses := results(t, control.out), results(t, got.out)
					if len(base) != 12 || len(responses) != len(base) {
						t.Fatalf("response counts: %d %d", len(base), len(responses))
					}
					if !reflect.DeepEqual(got.requests, control.requests) {
						t.Fatal("upstream calls changed")
					}
					// Compare the complete wire responses; only the two listing results differ.
					for page := 1; page <= 2; page++ {
						r := result(t, base[page])
						tools, ok := r["tools"].([]any)
						if !ok {
							t.Fatal(r)
						}
						for _, raw := range tools {
							entry, ok := raw.(map[string]any)
							if !ok {
								t.Fatal(raw)
							}
							if entry["name"] == "create_item" {
								annotations := map[string]any{"readOnlyHint": false, "destructiveHint": true}
								switch name {
								case "writer_reader":
									annotations["readOnlyHint"] = true
								case "not_destructive":
									annotations["destructiveHint"] = false
								case "malformed":
									annotations["readOnlyHint"] = "true"
									annotations["destructiveHint"] = nil
								}
								entry["annotations"] = annotations
							} else {
								entry["annotations"] = map[string]any{"readOnlyHint": true}
							}
							if name == "malformed" {
								switch entry["name"] {
								case "list_items":
									entry["annotations"] = "broken"
								case "get_item":
									delete(entry, "annotations")
								}
							}
						}
						if page == 2 && name == "twice" {
							original, ok := tools[1].(map[string]any)
							if !ok {
								t.Fatal(tools)
							}
							duplicate := map[string]any{}
							for key, value := range original {
								duplicate[key] = value
							}
							duplicate["annotations"] = map[string]any{"readOnlyHint": true, "destructiveHint": true}
							r["tools"] = append(tools, duplicate)
						}
						if page == 2 && name == "breaks_off" {
							delete(base[page], "result")
							base[page]["error"] = map[string]any{"code": float64(-32603), "message": "listing failed"}
						}
					}
					if !reflect.DeepEqual(responses, base) {
						t.Fatalf("wire responses differ\ngot: %v\nwant: %v", responses, base)
					}
				})
			}
		})
	}
}
