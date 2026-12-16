//go:build scripted

package corpusrunner

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

const steeringClock = "2026-12-13T00:00:00Z"

// Production writers construct inputs only. Expectations are decoded separately
// by encoding/json and never come from these writers or the snapshot.
func steeringSeed(t *testing.T, source, path, root string, c map[string]any, subjectDigest string) {
	t.Helper()
	seed := object(c["seed"])
	if seed == nil {
		return
	}
	st, err := store.NewTrialStore(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	listing := u19Read(t, filepath.Join(source, "listing.json"))
	tools := []any{}
	for _, page := range list(listing["pages"]) {
		for _, v := range list(object(page)["tools"]) {
			original := object(v)
			tool := map[string]any{}
			for _, k := range []string{"name", "description", "inputSchema", "annotations"} {
				if x, ok := original[k]; ok {
					tool[k] = x
				}
			}
			tool["_meta"] = map[string]any{"anthropic/maxResultSizeChars": 65536}
			tools = append(tools, tool)
		}
	}
	slices.SortFunc(tools, func(a, b any) int {
		return strings.Compare(stringField(object(a)["name"]), stringField(object(b)["name"]))
	})
	served := map[string]any{"instructions": object(listing["initialize"])["instructions"], "tools": tools}
	raw, err := json.Marshal(served)
	if err != nil {
		t.Fatal(err)
	}
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: len(raw), Depth: 100, NumberChars: 1024, ExponentDigits: 8}, nil)
	if !ok {
		t.Fatal("invalid seeded listing")
	}
	digest, err := jcs.Digest(v)
	if err != nil {
		t.Fatal(err)
	}
	if seed["frozen"] == "current" {
		if err := st.WriteFrozen(path, store.FrozenList{Digest: digest, Recorded: steeringClock, Served: raw}); err != nil {
			t.Fatal(err)
		}
	}
	step := object(list(c["steps"])[0])
	readSubject := func(name string) subject.File {
		data, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatal(err)
		}
		value, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 100, NumberChars: 1024, ExponentDigits: 8}, nil)
		if !ok {
			t.Fatal("seed subject unreadable")
		}
		return subject.File(steeringInputObject(t, value))
	}
	s := readSubject(stringField(step["subject_file"]))
	script := map[string]any{}
	if name := stringField(step["script"]); name != "" {
		script = u19Read(t, filepath.Join(source, name))
	}
	zero := strings.Repeat("0", 64)
	sequence := store.PoolSequence{Next: 1, Pools: []store.PoolEntry{}}
	launch := uint64(1)
	indices := map[[2]string]uint64{}
	snapshot := func(s subject.File, script map[string]any) grade.SteeringSnapshot {
		// A separate empty store makes conditions independent of the pools being seeded.
		isolated, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := isolated.WriteFrozen(path, store.FrozenList{Digest: digest, Recorded: steeringClock, Served: raw}); err != nil {
			t.Fatal(err)
		}
		samplingRaw, err := json.Marshal(script["sampling"])
		if err != nil {
			t.Fatal(err)
		}
		sampling, ok := strictjson.Read(samplingRaw, strictjson.Bounds{Bytes: len(samplingRaw), Depth: 100, NumberChars: 1024, ExponentDigits: 8}, nil)
		if !ok {
			t.Fatal("invalid seed sampling")
		}
		snap, err := grade.ReadSteeringSnapshot(isolated, path, s, sampling, u19Strings(list(object(list(c["steps"])[0])["scope"])))
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	for _, value := range list(seed["pools"]) {
		pool := object(value)
		seedSubject, seedScript := s, script
		if edit := object(object(pool["condition"])["edit"]); edit != nil {
			if name := stringField(edit["subject_file"]); name != "" {
				seedSubject = readSubject(name)
			}
			if name := stringField(edit["script"]); name != "" {
				seedScript = u19Read(t, filepath.Join(source, name))
			}
		}
		snap := snapshot(seedSubject, seedScript)
		name := stringField(pool["prompt"])
		var condition string
		var count uint64
		for _, p := range snap.Prompts {
			if p.Name == name {
				condition = p.Condition
				count = uint64(p.Count)
			}
		}
		if condition == "" {
			t.Fatal("seed prompt absent", name)
		}
		id, err := jcs.Digest(strictjson.Object{"scheme": "pql-steering-prompt-1", "prompt": name})
		if err != nil {
			t.Fatal(err)
		}
		section := steeringInputObject(t, seedSubject["steering"])
		model := stringField(section["model"])
		pair := [2]string{id, condition}
		index := indices[pair]
		for _, value := range list(pool["trials"]) {
			group := object(value)
			var repeat int
			if _, err := fmt.Sscan(fmt.Sprint(group["repeat"]), &repeat); err != nil {
				t.Fatal(err)
			}
			for range repeat {
				agent, tier := "scripted", "scripted"
				var claude *store.ClaudeCodeCopy
				var version *string
				sampling, err := json.Marshal(seedScript["sampling"])
				if err != nil {
					t.Fatal(err)
				}
				if group["tier"] == "live" {
					agent = "claude-code"
					tier = "live"
					sampling = []byte("null")
					claude = &store.ClaudeCodeCopy{Path: "/synthetic/claude", Digest: zero}
					x := "2.1.346 (Claude Code)"
					version = &x
				}
				l := store.LaunchRecord{Launch: launch, SubjectFile: path, PlanDigest: zero, Prompt: name, CheckID: id, Condition: condition, DeclaredCount: count, Model: model, Sampling: sampling, SubjectDigest: subjectDigest, Index: index, WorstCase: steeringSeedWorstCase(t, model), Agent: agent, ClaudeCode: claude, Status: "launched"}
				if index == 0 {
					sequence.Pools = append(sequence.Pools, store.PoolEntry{CheckID: id, Condition: condition, Sequence: sequence.Next})
					sequence.Next++
				}
				var row *string
				if value, ok := group["errored_row"].(string); ok {
					row = &value
				}
				var cost *string
				charged := l.WorstCase
				if value, ok := group["cost"].(string); ok {
					cost = &value
					charged = value
				}
				build := "synthetic"
				observation := store.ObservationRecord{Launch: launch, Prompt: name, CheckID: id, Condition: condition, DeclaredCount: count, PlanModel: model, Index: index, Agent: agent, Started: steeringClock, Ended: steeringClock, Tier: tier, Outcome: stringField(group["outcome"]), ErroredRow: row, End: stringField(group["end"]), Calls: []store.TrialCall{}, Refusals: &store.TrialRefusals{}, Upstream: []store.TrialUpstream{}, Events: []store.TrialEvent{}, Models: []string{}, Sampling: sampling, ClaudeCodeVersion: version, SystemPrompt: "unknown", PQLBuild: &build, SubjectDigest: subjectDigest, CostReported: cost, CostCharged: charged}
				lines := []store.TranscriptLine{}
				if group["outcome"] == "held" {
					var tool string
					prompts := steeringInputArray(t, section["prompts"])
					for _, value := range prompts {
						p := steeringInputObject(t, value)
						if p["name"] == name {
							tool = stringField(steeringInputArray(t, p["acceptable"])[0])
						}
					}
					emptyDigest, err := jcs.Digest(strictjson.Object{})
					if err != nil {
						t.Fatal(err)
					}
					observation.Calls = []store.TrialCall{{Message: 0, Name: tool, ArgumentsSHA256: emptyDigest, Fate: "rejected"}}
					first := uint64(0)
					observation.FirstCall = &first
					data, err := json.Marshal(map[string]any{"calls": []any{map[string]any{"name": tool, "arguments": map[string]any{}}}})
					if err != nil {
						t.Fatal(err)
					}
					lines = append(lines, store.TranscriptLine{Seq: 0, Channel: "stdout", Value: data})
				}
				if err := st.WriteTrial(path, l, nil, store.PromptSent{Launch: launch, Index: index, Sent: steeringClock}, lines, observation); err != nil {
					t.Fatal(err)
				}
				launch++
				index++
				indices[pair] = index
			}
		}
	}
	if len(sequence.Pools) > 0 {
		if err := st.WritePools(path, sequence); err != nil {
			t.Fatal(err)
		}
	}
	snap := snapshot(s, script)
	for _, value := range list(seed["crash"]) {
		crash := object(value)
		name := stringField(crash["prompt"])
		var condition string
		var count uint64
		for _, p := range snap.Prompts {
			if p.Name == name {
				condition = p.Condition
				count = uint64(p.Count)
			}
		}
		id, err := jcs.Digest(strictjson.Object{"scheme": "pql-steering-prompt-1", "prompt": name})
		if err != nil {
			t.Fatal(err)
		}
		section := steeringInputObject(t, s["steering"])
		sampling, err := json.Marshal(script["sampling"])
		if err != nil {
			t.Fatal(err)
		}
		agent := "scripted"
		var claude *store.ClaudeCodeCopy
		if crash["pid_alive_start"] != nil {
			agent = "claude-code"
			sampling = []byte("null")
			claude = &store.ClaudeCodeCopy{Path: "/synthetic/claude", Digest: zero}
		}
		// Existing committed rows determine the next pool index, including mixed tiers.
		index := indices[[2]string{id, condition}]
		l := store.LaunchRecord{Launch: launch, SubjectFile: path, PlanDigest: zero, Prompt: name, CheckID: id, Condition: condition, DeclaredCount: count, Model: stringField(section["model"]), Sampling: sampling, SubjectDigest: subjectDigest, Index: index, WorstCase: steeringSeedWorstCase(t, stringField(section["model"])), Agent: agent, ClaudeCode: claude, Status: "launched"}
		if err := st.WriteLaunch(path, l); err != nil {
			t.Fatal(err)
		}
		after := stringField(crash["after"])
		if agent != "scripted" && after != "launch" {
			start := "synthetic-dead"
			if crash["pid_alive_start"] == "differs" {
				start = "synthetic-different"
			}
			if err := st.WriteProcess(path, launch, store.ProcessRecord{PGID: 1, Start: start}); err != nil {
				t.Fatal(err)
			}
		}
		if after == "sent" || after == "transcript" {
			found := false
			for _, p := range sequence.Pools {
				if p.CheckID == id && p.Condition == condition {
					found = true
				}
			}
			if !found {
				sequence.Pools = append(sequence.Pools, store.PoolEntry{CheckID: id, Condition: condition, Sequence: sequence.Next})
				sequence.Next++
			}
			if err := st.WritePools(path, sequence); err != nil {
				t.Fatal(err)
			}
			if err := st.WritePromptSent(path, store.PromptSent{Launch: launch, Index: index, Sent: steeringClock}); err != nil {
				t.Fatal(err)
			}
		}
		if after == "transcript" {
			if _, err := st.WriteTranscript(path, launch, []store.TranscriptLine{}); err != nil {
				t.Fatal(err)
			}
		}
		launch++
	}
}

func steeringInputObject(t testing.TB, value any) strictjson.Object {
	t.Helper()
	out, ok := value.(strictjson.Object)
	if !ok {
		t.Fatalf("input is not an object: %T", value)
	}
	return out
}
func steeringInputArray(t testing.TB, value any) strictjson.Array {
	t.Helper()
	out, ok := value.(strictjson.Array)
	if !ok {
		t.Fatalf("input is not an array: %T", value)
	}
	return out
}

func TestSteeringSeedInputs(t *testing.T) {
	for _, row := range []struct {
		id                         string
		committed, launches, files int
	}{
		{"case-018", 15, 15, 62},
		{"case-007", 2, 3, 12},
		{"case-077", 0, 1, 3},
	} {
		t.Run(row.id, func(t *testing.T) {
			source := filepath.Join(steeringKit, "cases", row.id)
			c := u19Read(t, filepath.Join(source, "case.json"))
			root := filepath.Join(t.TempDir(), "trials")
			path := filepath.Join(t.TempDir(), "subject.json")
			steeringSeed(t, source, path, root, c, strings.Repeat("a", 64))
			tree := steeringStore(t, root)
			if len(tree) != row.files {
				t.Fatalf("seed file count: got %d want %d", len(tree), row.files)
			}
			observations, launches := 0, 0
			for name, value := range tree {
				doc := object(value)
				if strings.HasSuffix(name, "/launch.json") {
					launches++
				}
				if strings.HasSuffix(name, "/observation.json") {
					observations++
					launch, err := strconv.Atoi(fmt.Sprint(doc["launch"]))
					if err != nil {
						t.Fatal(err)
					}
					if fmt.Sprint(doc["index"]) != strconv.Itoa(launch-1) {
						t.Fatalf("seed index: launch %d got %v want %d", launch, doc["index"], launch-1)
					}
					cost := "0.1"
					if row.id == "case-007" && launch == 2 {
						cost = "0.133333"
					}
					for key, want := range map[string]any{"subject_digest": strings.Repeat("a", 64), "recovered": false, "started": steeringClock, "ended": steeringClock, "cost_reported": cost, "cost_charged": cost, "outcome": "held", "end": "result", "tier": "scripted", "errored_row": nil} {
						if !reflect.DeepEqual(doc[key], want) {
							t.Fatalf("seed %s: got %v want %v", key, doc[key], want)
						}
					}
					if row.id == "case-018" && doc["condition"] != "34e347f4c01a717e0a91ac5acadba31893947e393354f9d9f6bedfbf0cffc4b0" {
						t.Fatal("seed condition differs", doc["condition"])
					}
					calls := list(doc["calls"])
					if len(calls) != 1 || object(calls[0])["name"] != "echo_result" || object(calls[0])["fate"] != "rejected" {
						t.Fatal("seed held-call witness differs", calls)
					}
				}
				if row.id == "case-077" && strings.HasSuffix(name, "/process.json") {
					if doc["pgid"] != json.Number("1") || doc["start"] != "synthetic-different" {
						t.Fatal("seed reused-process identity differs", doc)
					}
				}
			}
			if observations != row.committed || launches != row.launches {
				t.Fatalf("seed counts: got %d observations, %d launches; want %d, %d", observations, launches, row.committed, row.launches)
			}
			for name, value := range tree {
				if strings.HasSuffix(name, "/pools.json") {
					pools := object(value)
					if pools["next"] != json.Number("2") || len(list(pools["pools"])) != 1 {
						t.Fatal("seed pool sequence differs", pools)
					}
				}
			}
		})
	}
}

// steeringSeedWorstCase applies the maximal-turn formula to the engine's prices.
func steeringSeedWorstCase(t testing.TB, model string) string {
	t.Helper()
	price, err := plan.SteeringPrice(model)
	if err != nil {
		t.Fatal(err)
	}
	decimal := func(value any) *big.Rat {
		r, ok := new(big.Rat).SetString(fmt.Sprint(value))
		if !ok {
			t.Fatalf("invalid price decimal %v", value)
		}
		return r
	}
	highest := new(big.Rat)
	for _, key := range []string{"input", "cache_write_5m", "cache_write_1h", "cache_read"} {
		if r := decimal(price[key]); r.Cmp(highest) > 0 {
			highest = r
		}
	}
	turn := new(big.Rat).Mul(decimal(price["context_tokens"]), highest)
	turn.Add(turn, new(big.Rat).Mul(decimal(price["output_tokens"]), decimal(price["output"])))
	turn.Quo(turn, big.NewRat(1000000, 1))
	worst := turn.Add(turn, decimal(steering.Profile()["dollar_limit"]))
	for places := 0; ; places++ {
		text := worst.FloatString(places)
		if decimal(text).Cmp(worst) == 0 {
			return text
		}
	}
}
