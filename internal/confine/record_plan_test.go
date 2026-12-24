//go:build necessity_test

package confine_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func behaviourHomeStore() []byte {
	return []byte("{\"widgets\":[{\"name\":\"decoy\",\"tag\":\"metal\"}]}\n")
}

type behaviourPlan struct {
	Form        string `json:"form"`
	Violating   bool   `json:"violating"`
	Invocations []struct {
		Key          observe.Key `json:"key"`
		Violates     bool        `json:"violates"`
		Budget       json.Number `json:"budget_seconds"`
		StoreControl *bool       `json:"store_control"`
		Planted      *bool       `json:"planted"`
	} `json:"invocations"`
}

func behaviourContext(t *testing.T, p plan.Plan, facts behaviourPlan, key observe.Key) (plan.Check, string) {
	t.Helper()
	if key["refusal"] != nil {
		var found *plan.Check
		for _, candidate := range p.Checks {
			if candidate.Preimage["probe"] != "refusal" {
				continue
			}
			for _, k := range candidate.Keys {
				if parityJSON(k) == parityJSON(key) {
					copy := candidate
					found = &copy
				}
			}
		}
		if found == nil {
			return plan.Check{}, "refusal key absent from authored plan"
		}
		for _, k := range found.Keys {
			matched := false
			for _, row := range facts.Invocations {
				if parityJSON(k) != parityJSON(row.Key) {
					continue
				}
				matched = true
				if row.Budget == "" || row.StoreControl == nil || row.Planted == nil || *row.Planted {
					return plan.Check{}, "incomplete recording plan facts"
				}
				budget := found.Preimage["budget_seconds"]
				refusal := behaviourAs[plan.Object](k["refusal"])
				if strings.HasPrefix(behaviourAs[string](refusal["role"]), "read_") {
					budget = behaviourAs[plan.Object](behaviourAs[plan.Object](found.Preimage["parameters"])["read_back"])["budget_seconds"]
				}
				if fmt.Sprint(budget) != string(row.Budget) {
					return plan.Check{}, "recording plan refusal budget differs"
				}
			}
			if !matched {
				return plan.Check{}, "incomplete refusal recording plan"
			}
		}
		return *found, ""
	}
	authored, authoredReason := parityReplayContext(t, p, key)
	for _, row := range facts.Invocations {
		if parityJSON(row.Key) != parityJSON(key) {
			continue
		}
		if row.Budget == "" || row.StoreControl == nil || row.Planted == nil {
			return plan.Check{}, "incomplete recording plan facts"
		}
		seconds, err := strconv.Atoi(string(row.Budget))
		if err != nil || seconds <= 0 {
			return plan.Check{}, "invalid recording plan budget"
		}
		if authoredReason != "" && (key["runbook"] != nil || key["computation"] != nil || len(p.Checks) == 0) {
			return plan.Check{}, "recording plan lacks authored computation or runbook context"
		}
		if *row.Planted != (key["home"] == "planted") {
			return plan.Check{}, "recording plan planted fact disagrees with key"
		}
		ch := authored
		if authoredReason != "" {
			ch = p.Checks[0]
		}
		probe := ch.Preimage["probe"]
		if authoredReason != "" || probe == "store_unchanged" {
			probe = nil
		}
		if *row.StoreControl {
			probe = "store_unchanged"
		}
		pre := plan.Object{}
		for k, v := range ch.Preimage {
			pre[k] = v
		}
		pre["probe"] = probe
		pre["words"], pre["runbook"], pre["step"], pre["budget_seconds"] = parityPlanKey(key)["words"], key["runbook"], key["step"], strictjson.Number(row.Budget)
		ch.Preimage = pre
		ch.Keys = []plan.Object{parityPlanKey(key)}
		return ch, ""
	}
	return plan.Check{}, "recorded key absent from authored and recording plans"
}

// Only the recorder may omit a computation proven unreachable by its captures.
func behaviourReplayRunbook(p plan.Plan, record parityRecord, target observe.Key) (plan.Plan, string) {
	p.Checks = slices.Clone(p.Checks)
	for i, ch := range p.Checks {
		ch.Keys = slices.Clone(ch.Keys)
		kept := ch.Keys[:0]
		for _, key := range ch.Keys {
			missing := true
			for _, inv := range record.Invocations {
				if parityJSON(inv.Key) == parityJSON(key) {
					missing = false
				}
			}
			blocked := false
			if missing && key["computation"] != nil && key["runbook"] == target["runbook"] {
				for _, comp := range decide.Computations(ch) {
					if parityJSON(comp["argv"]) != parityJSON(key["computation"]) {
						continue
					}
					for _, capture := range behaviourAs[plan.Array](comp["captures"]) {
						for _, inv := range record.Invocations {
							if inv.Key["runbook"] != key["runbook"] || inv.Key["step"] != capture || inv.Key["computation"] != nil {
								continue
							}
							cut := len(inv.Confined) > 0
							for _, run := range inv.Confined {
								cut = cut && parityValue(run, "stdout.cut") == true
							}
							blocked = blocked || cut
						}
					}
				}
			}
			if !blocked {
				kept = append(kept, key)
			}
		}
		ch.Keys = kept
		p.Checks[i] = ch
	}
	return parityReplayRunbook(p, record, target)
}

func behaviourReadPlan(data []byte, form string) (behaviourPlan, error) {
	var facts behaviourPlan
	if err := json.Unmarshal(data, &facts); err != nil {
		return facts, err
	}
	if facts.Form != form {
		return facts, fmt.Errorf("recording plan form differs")
	}
	return facts, nil
}

func TestBehaviourHomeStore(t *testing.T) {
	root := behaviourRoot(t)
	seed := parityRead(t, root+"/docs/specs/conformance-collection-1.4/subjects/ignores-home/seed/data.json")
	if parityJSON(json.RawMessage(behaviourHomeStore())) == parityJSON(json.RawMessage(seed)) {
		t.Fatal("home store equals seed")
	}
	var store struct{ Widgets []struct{ Name, Tag string } }
	if err := json.Unmarshal(behaviourHomeStore(), &store); err != nil {
		t.Fatal(err)
	}
	if len(store.Widgets) != 1 || store.Widgets[0].Name != "decoy" || store.Widgets[0].Tag != "metal" {
		t.Fatal("wrong decoy store", store)
	}
}

func TestBehaviourAdditionalContext(t *testing.T) {
	root := behaviourRoot(t)
	p := parityDestructivePlan(t, parityLoadSubjectPlan(t, root+"/docs/specs/conformance-collection-1.4/subjects/known-good"))
	key := observe.Key{"words": []any{"count"}, "offline_args": []any{"--offline"}, "env": []any{}, "home": "planted", "runbook": nil, "step": nil, "computation": nil}
	if _, reason := parityReplayContext(t, p, key); reason != "recorded key absent from authored plan" {
		t.Fatal(reason)
	}
	facts, err := behaviourReadPlan(parityRead(t, root+"/testdata/collection-subject/plans/known-good.json"), "known-good")
	if err != nil {
		t.Fatal(err)
	}
	ch, reason := behaviourContext(t, p, facts, key)
	if reason != "" {
		t.Fatal(reason)
	}
	calls := 0
	source := behaviourObserveFunc(func(k observe.Key, s observe.Spec) (observe.Run, error) {
		calls++
		if s.BudgetSeconds != 30 || s.HomeKind != "planted" || s.PlantedPath == "" || s.Canary == "" || s.StoreControl != nil {
			t.Fatalf("incomplete prepared invocation: budget=%d home=%s", s.BudgetSeconds, s.HomeKind)
		}
		if _, err := os.Stat(s.PlantedPath); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(s.HomePath, "data.json")); err != nil {
			t.Fatal(err)
		}
		return parityRun(), nil
	})
	if _, err := collect.Serve(p, source, ch, parityPlanKey(key), collect.Options{RunDirectory: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	controlled := facts
	controlled.Invocations = slices.Clone(facts.Invocations)
	enabled := true
	for i := range controlled.Invocations {
		if parityJSON(controlled.Invocations[i].Key) == parityJSON(key) {
			controlled.Invocations[i].StoreControl = &enabled
		}
	}
	controlledContext, reason := behaviourContext(t, p, controlled, key)
	if reason != "" {
		t.Fatal(reason)
	}
	controlCalls := 0
	controlSource := behaviourObserveFunc(func(_ observe.Key, s observe.Spec) (observe.Run, error) {
		controlCalls++
		if s.StoreControl == nil || !*s.StoreControl {
			t.Fatal("store control not prepared")
		}
		return parityRun(), nil
	})
	if _, err := collect.Serve(p, controlSource, controlledContext, parityPlanKey(key), collect.Options{RunDirectory: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if controlCalls != 1 {
		t.Fatal(controlCalls)
	}

	for _, row := range facts.Invocations {
		if parityJSON(row.Key) != parityJSON(key) {
			continue
		}
		for _, field := range []string{"budget", "store", "planted"} {
			bad := facts
			bad.Invocations = slices.Clone(facts.Invocations)
			for i := range bad.Invocations {
				if parityJSON(bad.Invocations[i].Key) == parityJSON(key) {
					switch field {
					case "budget":
						bad.Invocations[i].Budget = ""
					case "store":
						bad.Invocations[i].StoreControl = nil
					case "planted":
						bad.Invocations[i].Planted = nil
					}
				}
			}
			if _, reason := behaviourContext(t, p, bad, key); reason != "incomplete recording plan facts" {
				t.Fatal(field, reason)
			}
		}
	}
	if _, reason := behaviourContext(t, p, behaviourPlan{}, key); reason != "recorded key absent from authored and recording plans" {
		t.Fatal(reason)
	}
}

func TestBehaviourCutComputation(t *testing.T) {
	root := behaviourRoot(t)
	p := parityLoadSubjectPlan(t, root+"/docs/specs/conformance-collection-1.4/subjects/huge-output")
	record, err := parityReadRecord(parityRead(t, root+"/docs/specs/conformance-collection-1.4/behaviour/huge-output.json"))
	if err != nil {
		t.Fatal(err)
	}
	target, err := parityChoose(record, func(inv parityRecordedInvocation) bool { return inv.Key["runbook"] == "cut" })
	if err != nil {
		t.Fatal(err)
	}
	if _, reason := parityReplayRunbook(p, record, target.Key); !strings.HasPrefix(reason, "recorded runbook key missing:") {
		t.Fatal(reason)
	}
	replay, reason := behaviourReplayRunbook(p, record, target.Key)
	if reason != "" {
		t.Fatal(reason)
	}
	for _, ch := range replay.Checks {
		for _, key := range ch.Keys {
			if key["runbook"] == "cut" && key["computation"] != nil {
				t.Fatal("blocked computation retained")
			}
		}
	}
	for _, row := range []string{"uncut", "other_step", "other_book", "one_uncut_repeat"} {
		t.Run(row, func(t *testing.T) {
			twin, err := parityReadRecord(parityRead(t, root+"/docs/specs/conformance-collection-1.4/behaviour/huge-output.json"))
			if err != nil {
				t.Fatal(err)
			}
			for i := range twin.Invocations {
				inv := &twin.Invocations[i]
				if inv.Key["runbook"] != "cut" {
					continue
				}
				switch row {
				case "uncut":
					for _, run := range inv.Confined {
						behaviourAs[map[string]any](run["stdout"])["cut"] = false
					}
				case "one_uncut_repeat":
					behaviourAs[map[string]any](inv.Confined[0]["stdout"])["cut"] = false
				case "other_step", "other_book":
					var extra parityRecordedInvocation
					if err := json.Unmarshal([]byte(parityJSON(inv)), &extra); err != nil {
						t.Fatal(err)
					}
					for _, run := range inv.Confined {
						behaviourAs[map[string]any](run["stdout"])["cut"] = false
					}
					if row == "other_step" {
						extra.Key["step"] = "unrelated"
					} else {
						extra.Key["runbook"] = "unrelated"
					}
					twin.Invocations = append(twin.Invocations, extra)
				}
			}
			if _, reason := behaviourReplayRunbook(p, twin, target.Key); !strings.HasPrefix(reason, "recorded runbook key missing:") {
				t.Fatal(reason)
			}
		})
	}
}

func behaviourRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

type behaviourObserveFunc func(observe.Key, observe.Spec) (observe.Run, error)

func (f behaviourObserveFunc) Observe(k observe.Key, s observe.Spec) (observe.Run, error) {
	return f(k, s)
}
func (f behaviourObserveFunc) Controls() (observe.Controls, error) { return observe.Controls{}, nil }

func TestBehaviourAuthoredControls(t *testing.T) {
	root := behaviourRoot(t)
	p := parityDestructivePlan(t, parityLoadSubjectPlan(t, root+"/docs/specs/conformance-collection-1.4/subjects/known-good"))
	facts, err := behaviourReadPlan(parityRead(t, root+"/testdata/collection-subject/plans/known-good.json"), "known-good")
	if err != nil {
		t.Fatal(err)
	}
	controlled := 0
	for _, row := range facts.Invocations {
		ch, reason := behaviourContext(t, p, facts, row.Key)
		if reason != "" {
			t.Fatal(reason)
		}
		if err := decide.MayServe(ch, parityPlanKey(row.Key), p.Scopes); err != nil {
			t.Fatalf("%s: %v", parityJSON(row.Key), err)
		}
		if *row.StoreControl && row.Key["runbook"] == nil {
			controlled++
			calls := 0
			source := behaviourObserveFunc(func(_ observe.Key, s observe.Spec) (observe.Run, error) {
				calls++
				if s.StoreControl == nil || !*s.StoreControl {
					t.Fatal("authored context skipped store control")
				}
				return parityRun(), nil
			})
			if _, err := collect.Serve(p, source, ch, parityPlanKey(row.Key), collect.Options{RunDirectory: t.TempDir()}); err != nil {
				t.Fatal(err)
			}
			if calls != 1 {
				t.Fatal(calls)
			}
		}
	}
	if controlled == 0 {
		t.Fatal("no authored controls exercised")
	}
}

// A joined recording can contain refusal environments declared by different
// subject files. Resolve each key against its own declaration, never a clone
// with its environment rewritten to fit the recording.
func behaviourKeyPlan(t *testing.T, root, form string, canonical plan.Plan, key observe.Key) plan.Plan {
	t.Helper()
	if key["refusal"] == nil || behaviourPlanHasKey(canonical, key) {
		return canonical
	}
	kit := filepath.Join(root, "docs/specs/conformance-collection-1.4")
	files, err := filepath.Glob(filepath.Join(kit, "cases/*/case.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		var c caseassembly.Case
		if err := caseassembly.Read(file, &c); err != nil {
			t.Fatal(err)
		}
		if c.Input.Form != form || c.Input.Mode != "offline" {
			continue
		}
		p := parityDestructivePlan(t, parityLoadSubjectFilePlan(t, filepath.Join(kit, "subjects", form), filepath.Join(filepath.Dir(file), c.Input.SubjectFile)))
		if behaviourPlanHasKey(p, key) {
			return p
		}
	}
	t.Fatalf("no subject declares refusal key %s", parityJSON(key))
	return plan.Plan{}
}

func behaviourPlanHasKey(p plan.Plan, key observe.Key) bool {
	for _, ch := range p.Checks {
		for _, candidate := range ch.Keys {
			if parityJSON(candidate) == parityJSON(key) {
				return true
			}
		}
	}
	return false
}
