//go:build scripted

package main_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func steeringRead(t *testing.T, path string) strictjson.Object {
	t.Helper()
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return steeringJSON(t, raw)
}
func steeringJSON(t *testing.T, raw []byte) strictjson.Object {
	t.Helper()
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 8}, nil)
	if !ok {
		t.Fatalf("invalid JSON: %s", raw)
	}
	return liveObject(v)
}
func steeringWrite(t *testing.T, path string, v any) {
	t.Helper()
	if e := os.WriteFile(path, strictjson.Write(v), 0600); e != nil {
		t.Fatal(e)
	}
}

type steeringRunFixture struct {
	api                        *fakeapi.API
	engine, path, script, root string
	trials                     *store.TrialStore
	args                       []string
	expected                   strictjson.Object
}

func newSteeringRunFixture(t *testing.T, engine, binary string, counts []int, errorsFirst int, noCost bool, caseNames ...string) steeringRunFixture {
	t.Helper()
	dir := t.TempDir()
	if e := os.CopyFS(dir, os.DirFS("../../testdata/live-subject/assets")); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(binary)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(filepath.Join(dir, "bin"), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "bin", "subject"), raw, 0700); e != nil {
		t.Fatal(e)
	}
	caseDir := "../../docs/specs/steering-collection-1.0/cases/case-018"
	if len(caseNames) > 0 {
		caseDir = "../../docs/specs/steering-collection-1.0/cases/" + caseNames[0]
	}
	subjectName := "subject.json"
	if len(caseNames) > 1 {
		subjectName = caseNames[1]
	}
	s := steeringRead(t, filepath.Join(caseDir, subjectName))

	section := liveObject(s["steering"])
	original := liveObject(liveArray(section["prompts"])[0])
	prompts := strictjson.Array{}
	for i := range counts {
		p := strictjson.Object{}
		for k, v := range original {
			p[k] = v
		}
		if i > 0 {
			p["name"] = fmt.Sprintf("other_prompt_%d", i)
		}
		prompts = append(prompts, p)
	}
	section["prompts"] = prompts
	path := filepath.Join(dir, "subject.json")
	steeringWrite(t, path, s)
	path, e = filepath.EvalSymlinks(path)
	if e != nil {
		t.Fatal(e)
	}
	script := steeringRead(t, filepath.Join(caseDir, "script.json"))
	entry := liveObject(liveArray(script["launches"])[0])
	launches := strictjson.Array{}
	for i := range max(2, len(counts)) {
		v := strictjson.Object{}
		for k, x := range entry {
			v[k] = x
		}
		if len(counts) > 1 && i > 0 {
			v["prompt"] = liveObject(prompts[1])["name"]
		}
		if errorsFirst > 0 {
			v["evidence"] = "api_retry"
		}
		if noCost {
			v["cost"] = nil
		}
		launches = append(launches, v)
	}
	script["launches"] = launches
	// Preserve the case bytes for its canonical script digest.
	scriptPath := filepath.Join(dir, "script.json")
	if len(counts) == 1 && errorsFirst == 0 && !noCost {
		raw, e = os.ReadFile(filepath.Join(caseDir, "script.json"))
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(scriptPath, raw, 0600); e != nil {
			t.Fatal(e)
		}
	} else {
		steeringWrite(t, scriptPath, script)
	}
	cfg, e := fakeapi.Load("../../testdata/fake-api/default.json")
	if e != nil {
		t.Fatal(e)
	}
	api := fakeapi.Start(t, cfg, false)
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_STATE_HOME", home)
	if e = os.MkdirAll(filepath.Join(home, "Library", "Application Support"), 0700); e != nil {
		t.Fatal(e)
	}
	root := filepath.Join(t.TempDir(), "trials")
	trials, e := store.NewTrialStore(root, "", nil)
	if e != nil {
		t.Fatal(e)
	}
	listing := steeringRead(t, filepath.Join(caseDir, "listing.json"))
	tools := strictjson.Array{}
	for _, page := range liveArray(listing["pages"]) {
		for _, value := range liveArray(liveObject(page)["tools"]) {
			tool := liveObject(value)
			kept := strictjson.Object{}
			for _, k := range []string{"name", "description", "inputSchema", "annotations"} {
				if v, ok := tool[k]; ok {
					kept[k] = v
				}
			}
			kept["_meta"] = strictjson.Object{"anthropic/maxResultSizeChars": strictjson.Number("65536")}
			tools = append(tools, kept)
		}
	}
	slices.SortFunc(tools, func(a, b any) int {
		return strings.Compare(liveString(liveObject(a)["name"]), liveString(liveObject(b)["name"]))
	})
	served := strictjson.Object{"instructions": liveObject(listing["initialize"])["instructions"], "tools": tools}
	digest, e := jcs.Digest(served)
	if e != nil {
		t.Fatal(e)
	}
	if e = trials.WriteFrozen(path, store.FrozenList{Digest: digest, Recorded: "2026-12-13T00:00:00Z", Served: strictjson.Write(served)}); e != nil {
		t.Fatal(e)
	}
	snapshot, e := grade.ReadSteeringSnapshot(trials, path, subject.File(s), script["sampling"], []string{"steering"})
	if e != nil {
		t.Fatal(e)
	}
	expected := liveObject(liveArray(steeringRead(t, filepath.Join(caseDir, "case.json"))["steps"])[0])
	expected = liveObject(expected["expect"])
	if len(caseNames) == 0 && len(counts) == 1 && errorsFirst == 0 && !noCost {
		want := liveObject(liveArray(liveObject(liveObject(expected["plan"])["steering"])["prompts"])[0])["condition"]
		if snapshot.Prompts[0].Condition != want {
			t.Fatalf("condition got %s want %v framing=%s", snapshot.Prompts[0].Condition, want, snapshot.Framing)
		}
	}
	sequence := store.PoolSequence{Next: 1, Pools: []store.PoolEntry{}}
	launch := uint64(1)
	for i, count := range counts {
		prompt := snapshot.Prompts[i]
		id, e := steeringPromptID(prompt.Name)
		if e != nil {
			t.Fatal(e)
		}
		if count > 0 {
			sequence.Pools = append(sequence.Pools, store.PoolEntry{CheckID: id, Condition: prompt.Condition, Sequence: sequence.Next})
			sequence.Next++
		}
		for index := range count {
			cost := "0.1"
			model := liveString(section["model"])
			zero := strings.Repeat("0", 64)
			l := store.LaunchRecord{Launch: launch, SubjectFile: path, PlanDigest: zero, Prompt: prompt.Name, CheckID: id, Condition: prompt.Condition, DeclaredCount: 16, Model: model, Sampling: json.RawMessage("null"), SubjectDigest: zero, Index: uint64(index), WorstCase: "5.78", Agent: "scripted", Status: "launched"}
			var row *string
			end, outcome := "result", "held"
			if i == 0 && index < errorsFirst {
				r := "model_service"
				row = &r
				outcome = "not_held"
			}
			o := store.ObservationRecord{Launch: launch, Prompt: prompt.Name, CheckID: id, Condition: prompt.Condition, DeclaredCount: 16, PlanModel: model, Index: uint64(index), Agent: "scripted", Started: "2026-12-13T00:00:00Z", Ended: "2026-12-13T00:00:00Z", Tier: "scripted", Outcome: outcome, ErroredRow: row, End: end, Calls: []store.TrialCall{}, Refusals: &store.TrialRefusals{}, Upstream: []store.TrialUpstream{}, Events: []store.TrialEvent{}, Models: []string{model}, Sampling: json.RawMessage("null"), SystemPrompt: "unknown", SubjectDigest: zero, CostReported: &cost, CostCharged: cost}
			if e = trials.WriteTrial(path, l, nil, store.PromptSent{Launch: launch, Index: uint64(index), Sent: "2026-12-13T00:00:00Z"}, []store.TranscriptLine{{Channel: "stdout", Value: json.RawMessage(`{"calls":[{"name":"echo_result","arguments":{}}]}`)}}, o); e != nil {
				t.Fatal(e)
			}
			launch++
		}
	}
	if e = trials.WritePools(path, sequence); e != nil {
		t.Fatal(e)
	}
	return steeringRunFixture{api: api.API, engine: engine, path: path, script: scriptPath, root: root, trials: trials, expected: expected, args: []string{"grade", path, "--mode", "live", "--scope", "steering", "--agent", "scripted", "--agent-script", scriptPath, "--trial-store", root, "--seam", "account-home=" + t.TempDir(), "--seam", "origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(api.URL, "http://")}}
}

func steeringPromptID(name string) (string, error) {
	return jcs.Digest(strictjson.Object{"scheme": "pql-steering-prompt-1", "prompt": name})
}
func (f steeringRunFixture) approve(t *testing.T, cap string) ([]string, strictjson.Object) {
	t.Helper()
	args := append(append([]string{}, f.args...), "--steering-cap", cap)
	code, out, diag := walkingProcess(t, f.engine, append(args, "--plan-only", "--json")...)
	if code != 6 {
		t.Fatalf("plan: %d %s %s", code, out, diag)
	}
	doc := steeringJSON(t, out)
	digest, e := plan.PlanDigest(doc)
	if e != nil {
		t.Fatal(e)
	}
	totals := liveObject(doc["totals"])
	approval := fmt.Sprintf("%s:%v:%v:%v", digest, totals["calls"], totals["cost"], doc["nonce"])
	args = append(args, "--approve", approval)
	return args, doc
}

func (f steeringRunFixture) run(t *testing.T, cap string, jsonOutput bool) (int, []byte, strictjson.Object, strictjson.Object) {
	t.Helper()
	args, doc := f.approve(t, cap)
	if jsonOutput {
		args = append(args, "--json")
	}
	code, out, diag := walkingProcess(t, f.engine, args...)
	report := strictjson.Object{}
	if jsonOutput {
		for _, line := range bytes.Split(diag, []byte{'\n'}) {
			if bytes.HasPrefix(line, []byte(`{"`)) {
				v := steeringJSON(t, line)
				if v["report_version"] != nil {
					report = v
				}
			}
		}
	}
	if code == 70 {
		t.Logf("engine fault: %s", diag)
		for _, arg := range f.args {
			if arg == "trial-store-fault=scan" && !bytes.Contains(diag, []byte("masking unconfirmed: transcript.jsonl")) {
				t.Fatalf("wrong scan fault: %s", diag)
			}
			if arg == "trial-store-fault=transcript" && !bytes.Contains(diag, []byte("synthetic transcript publication fault")) {
				t.Fatalf("wrong publication fault: %s", diag)
			}
		}
	}
	return code, out, report, doc
}

func TestSteeringRunCase018(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	caseInput := steeringRead(t, "../../docs/specs/steering-collection-1.0/cases/case-018/case.json")
	seed := liveObject(liveArray(liveObject(caseInput["seed"])["pools"])[0])
	repeat := liveObject(liveArray(seed["trials"])[0])["repeat"]
	count, e := strconv.Atoi(fmt.Sprint(repeat))
	if e != nil || count != 15 {
		t.Fatalf("seed repeat %v", repeat)
	}
	f := newSteeringRunFixture(t, engine, binary, []int{count}, 0, false)
	raw, err := os.ReadFile("../../docs/specs/steering-collection-1.0/cases/case-018/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(f.path, raw, 0600); err != nil {
		t.Fatal(err)
	}

	code, out, report, doc := f.run(t, "5.78", true)
	if code != 0 {
		t.Fatalf("exit %d output %s report %s", code, out, strictjson.Write(report))
	}
	for _, v := range []struct {
		name      string
		got, want any
	}{{"judge_output", steeringJSON(t, out), f.expected["judge_output"]}, {"report", report["steering"], liveObject(f.expected["report"])["steering"]}, {"plan", doc["steering"], liveObject(f.expected["plan"])["steering"]}} {
		if !reflect.DeepEqual(v.got, v.want) {
			t.Fatalf("%s got %s want %s", v.name, strictjson.Write(v.got), strictjson.Write(v.want))
		}
	}
	launches, e := f.trials.Launches(f.path)
	if e != nil {
		t.Fatal(e)
	}
	if len(launches) != 16 || launches[15].Observation == nil || launches[15].Observation.Outcome != "held" {
		t.Fatalf("pool not filled: %+v", launches)
	}
	// A second invocation still performs discovery and prints the stop last.
	code, out, _, _ = f.run(t, "5.78", false)
	if code != 0 || !strings.HasSuffix(strings.TrimSpace(string(out)), "completed") {
		t.Fatalf("stop not last: %d %s", code, out)
	}
}

func TestSteeringRunStops(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	for _, row := range []struct {
		name, cap, stop, spent string
		counts                 []int
		errors                 int
		noCost                 bool
		trials                 int
	}{{"cap_before_second", "5.8", "cap_reached", "0.1", []int{14}, 0, false, 1}, {"worst_case_without_cost", "11", "cap_reached", "5.78", []int{14}, 0, true, 1}, {"errors_across_prompts", "100", "errored_in_a_row", "0.2", []int{4, 0}, 4, false, 2}} {
		t.Run(row.name, func(t *testing.T) {
			f := newSteeringRunFixture(t, engine, binary, row.counts, row.errors, row.noCost)
			code, out, report, _ := f.run(t, row.cap, true)
			if code != 4 || steeringJSON(t, out)["exit_code"] != strictjson.Number("4") {
				t.Fatalf("short pool exit: %d %s", code, out)
			}
			want := strictjson.Object{"stop": row.stop, "trials": strictjson.Number(fmt.Sprint(row.trials)), "launch_failures": strictjson.Number("0"), "errored": strictjson.Number("0"), "spent": row.spent, "complete": false}
			if row.errors > 0 {
				want["errored"] = strictjson.Number("2")
			}
			if !reflect.DeepEqual(report["steering"], want) {
				t.Fatalf("report got %s want %s", strictjson.Write(report), strictjson.Write(want))
			}
			launches, e := f.trials.Launches(f.path)
			if e != nil {
				t.Fatal(e)
			}
			seed := 0
			for _, n := range row.counts {
				seed += n
			}
			if len(launches) != seed+row.trials {
				t.Fatalf("launched past stop: %d", len(launches))
			}
		})
	}
}

func TestSteeringRunStoreFault(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	for _, fault := range []string{"scan", "transcript", "launch", "sent", "pools", "observation"} {
		t.Run(fault, func(t *testing.T) {
			seed := 15
			if fault == "pools" {
				seed = 0
			}
			f := newSteeringRunFixture(t, engine, binary, []int{seed}, 0, false)
			f.args = append(f.args, "--seam", "trial-store-fault="+fault)
			args, _ := f.approve(t, "5.78")
			code, out, diag := walkingProcess(t, f.engine, append(args, "--json")...)
			if code != 70 || len(out) != 0 {
				t.Fatalf("fault called judge: exit=%d output=%s", code, out)
			}
			launches, e := f.trials.Launches(f.path)
			if e != nil {
				t.Fatal(e)
			}
			if _, err := f.trials.ReadObservation(f.path, uint64(seed+1)); !os.IsNotExist(err) {
				t.Fatalf("faulted launch has observation record: %v", err)
			}
			wantLaunches := seed + 1
			if fault == "launch" {
				wantLaunches = seed
			}
			if len(launches) != wantLaunches || (fault != "launch" && (launches[seed].Observation != nil || (launches[seed].Sent != nil) != (fault != "sent" && fault != "pools"))) {
				t.Fatalf("commit published out of order: %+v", launches)
			}
			expectedFault := "synthetic " + fault + ".json publication fault"
			if fault == "scan" {
				expectedFault = "masking unconfirmed: transcript.jsonl"
			}
			if fault == "transcript" {
				expectedFault = "synthetic transcript publication fault"
			}
			if !bytes.Contains(diag, []byte(expectedFault)) {
				t.Fatalf("wrong store fault: %s", diag)
			}

			_, e = f.trials.ReadTranscript(f.path, uint64(seed+1))
			if fault == "scan" && !os.IsNotExist(e) {
				t.Fatalf("scan left transcript: %v", e)
			}
			if fault == "transcript" && e != nil {
				t.Fatalf("published transcript missing: %v", e)
			}
		})
	}
}

func TestSteeringRunRemainingStops(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	for _, row := range []struct {
		name, fixture, subject, stop string
		trials, failures, launches   int
	}{
		{"model_before", "case-066", "subject.json", "model_changed", 0, 0, 1},
		{"model_after", "case-042", "subject.json", "model_changed", 1, 0, 1},
		{"agent_exit", "case-060", "subject.json", "launch_failed", 0, 1, 1},

		{"vacuous", "case-214", "subject-2.json", "prompt_vacuous", 0, 0, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false, row.fixture, row.subject)
			raw, err := os.ReadFile(filepath.Join("../../docs/specs/steering-collection-1.0/cases", row.fixture, row.subject))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(f.path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			before, err := f.trials.ReadFrozen(f.path, 0)
			if err != nil {
				t.Fatal(err)
			}
			code, out, report, _ := f.run(t, "100", true)
			member := liveObject(report["steering"])
			if code != 4 || steeringJSON(t, out)["exit_code"] != strictjson.Number("4") || member["stop"] != row.stop || member["complete"] != false || member["trials"] != strictjson.Number(fmt.Sprint(row.trials)) || member["launch_failures"] != strictjson.Number(fmt.Sprint(row.failures)) {
				t.Fatalf("stop: exit=%d out=%s report=%s", code, out, strictjson.Write(report))
			}
			launches, err := f.trials.Launches(f.path)
			if err != nil {
				t.Fatal(err)
			}
			if len(launches) != row.launches {
				t.Fatalf("launches=%+v", launches)
			}
			after, err := f.trials.ReadFrozen(f.path, 0)
			if err != nil || after.Digest != before.Digest {
				t.Fatalf("frozen changed: %+v %v", after, err)
			}
			if row.stop == "launch_failed" && (launches[0].Launch.Status != "launch_failed" || launches[0].Launch.Row == nil || *launches[0].Launch.Row != "launch_agent") {
				t.Fatalf("launch failure record: %+v", launches[0])
			}
			if row.name == "model_before" && (launches[0].Launch.Status != "stopped" || launches[0].Launch.Stop == nil || *launches[0].Launch.Stop != "model_changed") {
				t.Fatalf("model stop record: %+v", launches[0])
			}
			if row.trials == 0 && len(launches) > 0 && (launches[0].Sent != nil || launches[0].Observation != nil) {
				t.Fatalf("pre-prompt stop kept trial: %+v", launches[0])
			}
			if row.trials > 0 {
				first := launches[0].Observation
				expectedPrompt := liveObject(liveArray(liveObject(f.expected["record_steering"])["prompts"])[0])
				expectedCondition := liveObject(liveArray(expectedPrompt["earlier"])[0])["condition"]
				if first == nil || first.Condition != expectedCondition || first.Index != 0 {
					t.Fatalf("served model did not get its own pool: %+v", launches[0])
				}
				code, _, report, _ = f.run(t, "100", true)
				launches, err = f.trials.Launches(f.path)
				if err != nil {
					t.Fatal(err)
				}
				if code != 4 || liveObject(report["steering"])["stop"] != "model_changed" || len(launches) != 2 || launches[1].Observation == nil || launches[1].Observation.Condition != first.Condition || launches[1].Observation.Index != 1 || launches[1].Launch.Index != 0 {
					t.Fatalf("served pool index: code=%d launches=%+v", code, launches)
				}
			}
		})
	}
}

func TestSteeringRunFreezesChangedList(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false, "case-010")
	// A different frozen list stands for the preceding condition; the served
	// subject and script remain the sealed case's files.
	old := store.FrozenList{Digest: strings.Repeat("a", 64), Recorded: "2026-12-13T00:00:00Z", Served: json.RawMessage(`{"instructions":null,"tools":[]}`)}
	if err := f.trials.WriteFrozen(f.path, old); err != nil {
		t.Fatal(err)
	}
	code, out, report, _ := f.run(t, "100", true)
	if code != 4 || steeringJSON(t, out)["exit_code"] != strictjson.Number("4") || !reflect.DeepEqual(report["steering"], liveObject(f.expected["report"])["steering"]) {
		t.Fatalf("changed list: %d %s %s", code, out, strictjson.Write(report))
	}
	frozen, err := f.trials.ReadFrozen(f.path, 0)
	if err != nil || frozen.Digest == old.Digest {
		t.Fatalf("new list not frozen: %+v %v", frozen, err)
	}
	archived, err := f.trials.ReadFrozen(f.path, 2)
	if err != nil || archived.Digest != old.Digest {
		t.Fatalf("old list not retained: %+v %v", archived, err)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil || len(launches) != 0 {
		t.Fatalf("changed list took index: %+v %v", launches, err)
	}
}

func TestSteeringRunDeclaredToolAbsent(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false, "case-010")
	s := steeringRead(t, f.path)
	tools := liveArray(liveObject(liveObject(s["live"])["mcp"])["tools"])
	extra := strictjson.Object{}
	for k, v := range liveObject(tools[0]) {
		extra[k] = v
	}
	extra["name"] = "absent_declared"
	liveObject(liveObject(s["live"])["mcp"])["tools"] = append(tools, extra)
	liveObject(liveArray(liveObject(s["steering"])["prompts"])[0])["acceptable"] = strictjson.Array{"absent_declared"}
	steeringWrite(t, f.path, s)
	code, out, report, _ := f.run(t, "100", true)
	member := liveObject(report["steering"])
	if code != 4 || steeringJSON(t, out)["exit_code"] != strictjson.Number("4") || member["stop"] != "prompt_tool_absent" || member["trials"] != strictjson.Number("0") || member["complete"] != false {
		t.Fatalf("absent declared tool: %d %s %s", code, out, strictjson.Write(report))
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil || len(launches) != 0 {
		t.Fatalf("absent tool took index: %+v %v", launches, err)
	}
}

func TestSteeringRunDiscoveryFailure(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	for _, frozen := range []bool{false, true} {
		name := "first_run"
		if frozen {
			name = "with_frozen"
		}
		t.Run(name, func(t *testing.T) {
			f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false, "case-010")
			if !frozen {
				f.root = filepath.Join(t.TempDir(), "empty_trials")
				var err error
				f.trials, err = store.NewTrialStore(f.root, "", nil)
				if err != nil {
					t.Fatal(err)
				}
				for i, arg := range f.args {
					if arg == "--trial-store" {
						f.args[i+1] = f.root
					}
				}
			}
			s := steeringRead(t, f.path)
			liveObject(liveObject(s["live"])["env"])["LIVE_SUBJECT_STEERING"] = `{"tool_count":2,"page_size":3,"fail_after_starts":1}`
			steeringWrite(t, f.path, s)
			code, out, report, _ := f.run(t, "100", true)
			want := 70
			if frozen {
				want = 4
			}
			member := liveObject(report["steering"])
			if code != want || member["stop"] != "launch_failed" || member["complete"] != false || member["trials"] != strictjson.Number("0") || member["launch_failures"] != strictjson.Number("1") {
				t.Fatalf("discovery failure: %d %s %s", code, out, strictjson.Write(report))
			}
			if !frozen && len(bytes.TrimSpace(out)) != 0 {
				t.Fatalf("first run called judge: %s", out)
			}
			if frozen && steeringJSON(t, out)["exit_code"] != strictjson.Number("4") {
				t.Fatalf("judge not called: %s", out)
			}
			launches, err := f.trials.Launches(f.path)
			if err != nil || len(launches) != 0 {
				t.Fatalf("discovery failure took index: %+v %v", launches, err)
			}
		})
	}
}

func TestSteeringRunInterrupt(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false, "case-070")
	args, _ := f.approve(t, "100")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.engine, append(args, "--json")...)
	var out, diag bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &diag
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	sent := false
	for ctx.Err() == nil {
		launches, err := f.trials.Launches(f.path)
		if err != nil {
			t.Fatal(err)
		}
		if len(launches) > 0 && launches[0].Sent != nil {
			sent = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	err := cmd.Wait()
	if !sent || ctx.Err() != nil || cmd.ProcessState.ExitCode() != 70 || out.Len() != 0 {
		t.Fatalf("interrupt: sent=%v err=%v exit=%d out=%s diag=%s", sent, err, cmd.ProcessState.ExitCode(), out.Bytes(), diag.Bytes())
	}
	var report strictjson.Object
	for _, line := range bytes.Split(diag.Bytes(), []byte{'\n'}) {
		if bytes.HasPrefix(line, []byte(`{"`)) {
			v := steeringJSON(t, line)
			if v["report_version"] != nil {
				report = v
			}
		}
	}
	want := strictjson.Object{"stop": "interrupt", "trials": strictjson.Number("1"), "launch_failures": strictjson.Number("0"), "errored": strictjson.Number("1"), "spent": "5.78", "complete": false}
	if !reflect.DeepEqual(report["steering"], want) {
		t.Fatalf("interrupt report: %s", strictjson.Write(report))
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 1 || launches[0].Observation == nil || launches[0].Observation.ErroredRow == nil || *launches[0].Observation.ErroredRow != "operator_interrupt" || launches[0].Observation.End != "interrupt" {
		t.Fatalf("interrupt store: %+v", launches)
	}
}

func TestSteeringLockedSubjectThroughGrade(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
	// The same subject states a plan when the lock is available.
	f.approve(t, "100")
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := st.LockSubject(f.path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Close(); err != nil {
			t.Error(err)
		}
	}()
	args := append(append([]string{}, f.args...), "--plan-only", "--json")
	code, out, diag := walkingProcess(t, engine, args...)
	if code != 70 || len(out) != 0 || !bytes.Contains(diag, []byte(`"refusal":{"cause":"subject_locked","rule":"QL65"}`)) {
		t.Fatalf("held lock: %d %s %s", code, out, diag)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil || len(launches) != 0 {
		t.Fatalf("locked subject launched: %+v %v", launches, err)
	}
}

func TestSteeringRunChangedListAtLaunch(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false, "case-016", "subject-2.json")
	before, err := f.trials.ReadFrozen(f.path, 0)
	if err != nil {
		t.Fatal(err)
	}
	code, out, report, _ := f.run(t, "100", true)
	member := liveObject(report["steering"])
	if code != 4 || steeringJSON(t, out)["exit_code"] != strictjson.Number("4") || member["stop"] != "condition_changed" || member["complete"] != false || member["trials"] != strictjson.Number("1") {
		t.Fatalf("changed at launch: %d %s %s", code, out, strictjson.Write(report))
	}
	after, err := f.trials.ReadFrozen(f.path, 0)
	if err != nil || before.Digest == after.Digest {
		t.Fatalf("launch did not freeze new list: %+v %v", after, err)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 2 || launches[0].Observation == nil || launches[1].Sent != nil || launches[1].Observation != nil || launches[1].Launch.Status != "stopped" {
		t.Fatalf("changed launch took index: %+v", launches)
	}
}

func TestSteeringRecordToScopeRefusalThroughGrade(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(parent, "recording")
	args := append(append([]string{}, f.args...), "--record-to", target, "--plan-only", "--json")
	code, out, diag := walkingProcess(t, engine, args...)
	if code != 2 || len(out) != 0 || !bytes.Contains(diag, []byte(`"refusal":{"cause":"mode_usage","rule":"QL58"}`)) {
		t.Fatalf("steering record-to: %d %s %s", code, out, diag)
	}
	// Change only scope: the mixed scope is allowed to state a recording plan.
	args = append(args, "--scope", "conformance+steering")
	code, out, diag = walkingProcess(t, engine, args...)
	if code != 6 || steeringJSON(t, out)["record_to"] != target {
		t.Fatalf("mixed record-to control: %d %s %s", code, out, diag)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("plan created recording: %v", err)
	}
}

func TestSteeringRunCase013(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false, "case-013")
	f.root = filepath.Join(t.TempDir(), "trials")
	var err error
	f.trials, err = store.NewTrialStore(f.root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, arg := range f.args {
		if arg == "--trial-store" {
			f.args[i+1] = f.root
		}
	}
	account := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, account)
	}
	if err := os.MkdirAll(filepath.Join(account, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	for i, arg := range f.args {
		if strings.HasPrefix(arg, "account-home=") {
			f.args[i] = "account-home=" + account
		}
	}
	steps := liveArray(steeringRead(t, "../../docs/specs/steering-collection-1.0/cases/case-013/case.json")["steps"])
	for _, value := range steps {
		step := liveObject(value)
		raw, err := os.ReadFile(filepath.Join("../../docs/specs/steering-collection-1.0/cases/case-013", liveString(step["subject_file"])))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(f.path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		code, out, report, _ := f.run(t, "100", true)
		expected := liveObject(step["expect"])
		if strictjson.Number(strconv.Itoa(code)) != expected["exit_code"] || !reflect.DeepEqual(report["steering"], liveObject(expected["report"])["steering"]) {
			t.Fatalf("case step %s: exit %d output %s report %s", step["subject_file"], code, out, strictjson.Write(report))
		}
		if !reflect.DeepEqual(steeringJSON(t, out), expected["judge_output"]) {
			t.Fatalf("first discovery judge output differs: %s", out)
		}
		found := false
		err = filepath.WalkDir(account, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(path, ".json") {
				return nil
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			var document map[string]json.RawMessage
			if json.Unmarshal(raw, &document) != nil || document["steering"] == nil || document["judge_input"] == nil {
				return nil
			}
			record := steeringJSON(t, raw)
			if !reflect.DeepEqual(liveObject(record["steering"])["stop"], liveObject(expected["record_steering"])["stop"]) {
				return nil
			}
			found = true
			return nil
		})
		if err != nil || !found {
			t.Fatalf("case stop record missing: %v", err)
		}
		launches, err := f.trials.Launches(f.path)
		if err != nil || len(launches) != 0 {
			t.Fatalf("unexpected trials: %+v %v", launches, err)
		}
	}
}

func loweredRelayProvenanceError() error {
	if os.Getenv("PQL_SUITE_PROVENANCE_DIR") != "" {
		return fmt.Errorf("lowered relay fixture cannot supply release evidence")
	}
	return nil
}

func TestLoweredRelayProvenance(t *testing.T) {
	t.Setenv("PQL_SUITE_PROVENANCE_DIR", "")
	if err := loweredRelayProvenanceError(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PQL_SUITE_PROVENANCE_DIR", t.TempDir())
	if err := loweredRelayProvenanceError(); err == nil || err.Error() != "lowered relay fixture cannot supply release evidence" {
		t.Fatalf("provenance build was not refused: %v", err)
	}
}

func TestSteeringRunRequestBound(t *testing.T) {
	if err := loweredRelayProvenanceError(); err != nil {
		t.Fatal(err)
	}
	engine := walkingBinary(t)
	// Lower only the relay's grade limit; every request still uses the real relay.
	source, err := filepath.Abs("../pql-relay/main.go")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	lowered := bytes.Replace(raw, []byte("relay.Config{Origin:"), []byte("relay.Config{RequestLimit: 2, Origin:"), 1)
	if bytes.Equal(raw, lowered) {
		t.Fatal("limit overlay did not apply")
	}
	dir := t.TempDir()
	replacement := filepath.Join(dir, "main.go")
	if err = os.WriteFile(replacement, lowered, 0600); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{source: replacement}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(overlay, data, 0600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-tags", "scripted", "-overlay", overlay, "-o", filepath.Join(filepath.Dir(engine), "pql-relay"), "../pql-relay")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("lowered relay: %v %s", err, out)
	}
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
	script := steeringRead(t, f.script)
	message := liveObject(liveArray(liveObject(liveArray(script["launches"])[0])["messages"])[0])
	call := liveObject(liveArray(message["calls"])[0])
	call["name"] = "write_item"
	// Identity and the first POST fill the limit; the next call crosses it.
	message["calls"] = strictjson.Array{call, call}
	steeringWrite(t, f.script, script)

	code, out, report, _ := f.run(t, "100", true)
	member := liveObject(report["steering"])
	if code != 4 || steeringJSON(t, out)["exit_code"] != strictjson.Number("4") || member["stop"] != "request_bound" || member["complete"] != false {
		t.Fatalf("request bound: exit=%d stop=%v complete=%v report=%s", code, member["stop"], member["complete"], strictjson.Write(report))
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil || len(launches) != 1 || launches[0].Observation == nil {
		t.Fatalf("request bound store: %+v %v", launches, err)
	}
	observation := launches[0].Observation
	if observation.ErroredRow == nil || *observation.ErroredRow != "request_bound" || observation.Outcome != "not_held" || observation.End != "harness_stop" {
		t.Fatalf("request bound observation: %+v", observation)
	}
	posts := 0
	for _, request := range f.api.Requests() {
		if request.Method == "POST" {
			posts++
		}
	}
	if posts != 1 {
		t.Fatalf("upstream requests past the bound: posts=%d want=1", posts)
	}
}

func TestSteeringRunMixedCases(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLive(t, "known_good")
	for _, name := range []string{"case_719", "case_720"} {
		t.Run(name, func(t *testing.T) {
			f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
			caseDir := "../../docs/specs/conformance-collection-1.3/cases/" + strings.ReplaceAll(name, "_", "-")
			meta := steeringRead(t, filepath.Join(caseDir, "case.json"))
			input := liveObject(meta["input"])
			raw, err := os.ReadFile(filepath.Join(caseDir, "subject.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(f.path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			raw, err = os.ReadFile(filepath.Join(caseDir, "agent.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(f.script, raw, 0600); err != nil {
				t.Fatal(err)
			}
			f.root = filepath.Join(t.TempDir(), "trials")
			f.trials, err = store.NewTrialStore(f.root, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			for i, arg := range f.args {
				if arg == "--scope" {
					f.args[i+1] = strings.Join(func() []string {
						var scopes []string
						for _, v := range liveArray(input["scope"]) {
							scopes = append(scopes, liveString(v))
						}
						return scopes
					}(), "+")
				}
				if arg == "--trial-store" {
					f.args[i+1] = f.root
				}
			}
			set := filepath.Join(t.TempDir(), "set")
			f.args = append(f.args, "--record-to", set)
			code, out, report, _ := f.run(t, "100", true)
			expected := liveObject(meta["expect"])
			if fmt.Sprint(code) != fmt.Sprint(expected["exit_code"]) || !reflect.DeepEqual(report["steering"], liveObject(expected["report"])["steering"]) {
				t.Fatalf("mixed case: %d %s %s", code, out, strictjson.Write(report))
			}
			if !reflect.DeepEqual(steeringJSON(t, out), expected["judge_output"]) {
				t.Fatalf("mixed judge output differs from sealed case: %s", out)
			}
			if liveObject(liveObject(report["live"])["summary"])["complete"] != true {
				t.Fatalf("conformance did not close: %s", strictjson.Write(report))
			}
			if _, err = os.Stat(filepath.Join(set, "COMPLETE")); err != nil {
				t.Fatal(err)
			}
			replayArgs := []string{"grade", f.path, "--mode", "replay", "--scope", "conformance", "--replay-from", set, "--json", "--seam", "account-home=" + t.TempDir()}
			if len(liveArray(input["scope"])) == 3 {
				replayArgs[5] = "conformance+destructive"
			}
			replayCode, replayOut, diag := walkingProcess(t, engine, replayArgs...)
			if replayCode == 70 || replayCode == 2 || len(replayOut) == 0 {
				t.Fatalf("replay twin: %d %s %s", replayCode, replayOut, diag)
			}
			if !reflect.DeepEqual(steeringJSON(t, replayOut)["scope"], liveArray(input["scope"])[:len(liveArray(input["scope"]))-1]) {
				t.Fatalf("replay scope: %s", replayOut)
			}
		})
	}
}

func TestSteeringMixedRecordingExcludesTrialTraffic(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{15}, 0, false)
	for i, arg := range f.args {
		if arg == "--scope" {
			f.args[i+1] = "conformance+steering"
		}
	}
	script := steeringRead(t, f.script)
	liveObject(liveArray(liveObject(liveArray(liveObject(liveArray(script["launches"])[0])["messages"])[0])["calls"])[0])["name"] = "write_item"
	steeringWrite(t, f.script, script)
	set := filepath.Join(t.TempDir(), "set")
	f.args = append(f.args, "--record-to", set)
	code, out, report, _ := f.run(t, "5.78", true)
	member := liveObject(report["steering"])
	if code == 70 || member["stop"] != "completed" || member["trials"] != strictjson.Number("1") {
		t.Fatalf("mixed trial: %d %s %s", code, out, strictjson.Write(report))
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil || len(launches) != 16 || launches[15].Observation == nil {
		t.Fatalf("trial traffic was not observed: %+v %v", launches, err)
	}
	posts := 0
	for _, request := range f.api.Requests() {
		if request.Method == "POST" {
			posts++
		}
	}
	if posts != 1 {
		t.Fatalf("trial did not reach upstream exactly once: posts=%d", posts)
	}
	summary := liveObject(liveObject(report["live"])["summary"])
	count := 0
	for _, value := range liveArray(summary["exchanges"]) {
		n, err := strconv.Atoi(fmt.Sprint(liveObject(value)["count"]))
		if err != nil {
			t.Fatal(err)
		}
		count += n
	}
	paths, err := filepath.Glob(filepath.Join(set, "exchanges", "*.jsonl"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no conformance exchanges: %v", err)
	}
	recorded := 0
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte(`"method":"POST"`)) {
			t.Fatal("trial exchange entered conformance recording")
		}
		recorded += len(bytes.Split(bytes.TrimSpace(raw), []byte{'\n'}))
	}
	if count == 0 || recorded != count {
		t.Fatalf("recording changed after checkpoint: recorded=%d conformance=%d", recorded, count)
	}
	if _, err := os.Stat(filepath.Join(set, "COMPLETE")); err != nil {
		t.Fatal(err)
	}
}

func TestSteeringClockStoredTimes(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{15}, 0, false)
	const fixed = "2026-12-13T00:00:00Z"
	f.args = append(f.args, "--seam", "clock="+fixed)
	code, out, _, _ := f.run(t, "5.78", true)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 16 || launches[15].Sent == nil || launches[15].Observation == nil {
		t.Fatalf("trial not written: %+v", launches)
	}
	got := launches[15]
	if got.Sent.Sent != fixed || got.Observation.Started != fixed || got.Observation.Ended != fixed {
		t.Fatalf("stored times: sent=%s started=%s ended=%s", got.Sent.Sent, got.Observation.Started, got.Observation.Ended)
	}
}

func TestSteeringPromptTimestampAfterLaunch(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{15}, 0, false)
	s := steeringRead(t, f.path)
	env := liveObject(liveObject(s["live"])["env"])
	config := steeringJSON(t, []byte(liveString(env["LIVE_SUBJECT_STEERING"])))
	config["start_delay_ms"] = strictjson.Number("1500")
	env["LIVE_SUBJECT_STEERING"] = string(strictjson.Write(config))
	steeringWrite(t, f.path, s)
	code, out, _, _ := f.run(t, "5.78", true)
	if code != 0 {
		t.Fatalf("exit=%d: %s", code, out)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 16 || launches[15].Sent == nil || launches[15].Observation == nil {
		t.Fatalf("trial not written: %+v", launches)
	}
	got := launches[15]
	namespace := fmt.Sprintf("%x", sha256.Sum256([]byte(f.path)))
	info, err := os.Stat(filepath.Join(f.root, namespace, "16", "launch.json"))
	if err != nil {
		t.Fatal(err)
	}
	sent, err := time.Parse(time.RFC3339, got.Sent.Sent)
	if err != nil {
		t.Fatal(err)
	}
	earliest := info.ModTime().Add(1500 * time.Millisecond).UTC().Truncate(time.Second)
	if sent.Before(earliest) || got.Observation.Started != got.Sent.Sent {
		t.Fatalf("prompt timestamp taken before launch finished: sent=%s started=%s earliest=%s", got.Sent.Sent, got.Observation.Started, earliest.Format(time.RFC3339))
	}
}

func TestSteeringLiveDescription(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	engine := walkingBinary(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := suitebuild.CompileTest(root, "cmd/pql", "scripted", engine, nil); err != nil {
		t.Fatal(err)
	}
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{16}, 0, false)
	f.args = append([]string{"-test.run=^TestSteeringDescriptionProcess$", "--"}, f.args...)
	script := steeringRead(t, f.script)
	script["sampling"] = nil
	steeringWrite(t, f.script, script)
	code, out, _, _ := f.run(t, "5.78", true)
	if code == 70 {
		t.Fatalf("run failed: %s", out)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 17 {
		t.Fatalf("live tier must ignore 16 scripted trials, got %d launches", len(launches))
	}
	for _, entry := range launches[16:] {
		if entry.Observation == nil {
			t.Fatalf("missing observation: %+v", entry)
		}
		o := entry.Observation
		if o.Tier != "live" || o.Agent != "claude-code" {
			t.Fatalf("live identity: %+v", o)
		}
		if o.ClaudeCodeVersion == nil || *o.ClaudeCodeVersion != "2.1.346 (Claude Code)" {
			t.Fatalf("stored version: %+v", o.ClaudeCodeVersion)
		}
		if entry.Launch.ClaudeCode == nil || entry.Launch.ClaudeCode.Path != "/synthetic/claude" || entry.Launch.ClaudeCode.Digest != strings.Repeat("a", 64) {
			t.Fatalf("stored copy: %+v", entry.Launch.ClaudeCode)
		}
		if string(entry.Launch.Sampling) != "null" || string(o.Sampling) != "null" {
			t.Fatalf("sampling launch=%s observation=%s", entry.Launch.Sampling, o.Sampling)
		}
		if o.Condition != "34e347f4c01a717e0a91ac5acadba31893947e393354f9d9f6bedfbf0cffc4b0" {
			t.Fatalf("null sampling condition: %s", o.Condition)
		}
	}
}
