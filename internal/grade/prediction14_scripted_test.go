//go:build scripted

package grade

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type argumentPrediction struct {
	Preimage                        map[string]any
	Keys                            []map[string]any
	Level                           int
	Outcome, Reason, Failure, Cause string
}

// argumentPredictions adds QP1's three checks per safe command, using QE2's
// preimage fields. It reads declarations and sealed runs, never the built plan.
func argumentPredictions(t *testing.T, subject, host, preimages, input map[string]any, old map[string]tracePrediction, recording []byte) map[string]argumentPrediction {
	t.Helper()
	out := map[string]argumentPrediction{}
	if traceObject(subject["facts"])["store_backed"] != true {
		return out
	}
	var common map[string]any
	for _, value := range preimages {
		common = traceObject(value)
		break
	}
	if common == nil {
		t.Fatal("no preimage for seed digest")
	}
	for _, value := range traceArray(subject["commands"]) {
		command := traceObject(value)
		if command["class"] != "safe" && traceObject(command["class"])["placeholder"] == nil {
			continue
		}
		words := traceArray(command["words"])
		args, env := []any{}, map[string]any{}
		for _, value := range traceArray(subject["offline"]) {
			setting := traceObject(value)
			for _, applies := range traceArray(setting["applies_to"]) {
				if !reflect.DeepEqual(applies, words) {
					continue
				}
				args = append(args, traceArray(setting["args"])...)
				for name, value := range traceObject(setting["env"]) {
					text, ok := value.(string)
					if !ok {
						t.Fatal("offline value is not text")
					}
					env[name] = fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
				}
			}
		}
		names := []any{}
		for name := range env {
			names = append(names, name)
		}
		sortAnyStrings(names)
		for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
			opt := probe
			if opt == "flag_named" {
				opt = "unknown_flag"
			}
			if traceObject(command["probe_opt_outs"])[opt] != nil {
				continue
			}
			dimension := map[string]string{"unknown_flag": "graceful-failure", "flag_named": "error-message-quality", "long_argument": "robustness"}[probe]
			parameters := map[string]any{"exit_codes": command["exit_codes"], "flag": "--pql-no-such-flag-7b3e"}
			arg := "--pql-no-such-flag-7b3e"
			if probe == "long_argument" {
				delete(parameters, "flag")
				parameters["length"] = 4096
				arg = strings.Repeat("a", 4096)
			}
			pre := map[string]any{"scheme": "pql-check-id-1", "probe": probe, "runbook": nil, "step": nil, "index": nil, "earlier": []any{}, "dimension": dimension, "predicate": nil, "path": nil, "words": words, "offline_args": args, "env": env, "budget_seconds": command["budget_seconds"], "seed": common["seed"], "store": subject["store"], "bookkeeping": common["bookkeeping"], "parameters": parameters, "expected": nil}
			// Canonicalization is shared infrastructure; the schema and field values
			// above are independently specified by QE2.
			parsed, ok := strictjson.Read(mustJSON(t, pre), strictjson.Bounds{Bytes: 1 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("prediction JSON")
			}
			id, err := jcs.Digest(parsed)
			if err != nil {
				t.Fatal(err)
			}
			ordinary := map[string]any{"words": words, "offline_args": args, "env": names, "home": "seed", "runbook": nil, "step": nil, "computation": nil}
			target := map[string]any{"words": append(slices.Clone(words), arg), "offline_args": args, "env": names, "home": "seed", "runbook": nil, "step": nil, "computation": nil}
			pred := argumentPrediction{Preimage: pre, Keys: []map[string]any{ordinary, target}}
			pred.Level, pred.Outcome, pred.Reason = 7, "held", ""
			notObserved := func(level int, reason string) { pred.Level, pred.Outcome, pred.Reason = level, "not_observed", reason }
			blocked := traceObject(host["confinement"])["applied"] != true || host["self_test"] != "passed"
			for _, variant := range traceObject(host["variants"]) {
				blocked = blocked || traceObject(variant)["applied"] != true
			}
			switch {
			case blocked:
				notObserved(1, "network_unverifiable")
			case traceObject(subject["binary"])["placeholder"] != nil || traceObject(subject["seed"])["placeholder"] != nil || traceObject(subject["store"])["placeholder"] != nil || traceObject(command["class"])["placeholder"] != nil || traceObject(command["writes"])["placeholder"] != nil:
				notObserved(2, "placeholder_unfilled")
			default:
				missing := false
				for oldID, prediction := range old {
					if traceObject(preimages[oldID])["probe"] != nil && prediction.Level == 3 {
						missing = true
					}
				}
				if missing {
					notObserved(3, "precondition_unmet")
				} else if host["private_copy"] == "changed" {
					notObserved(5, "harness_fault")
				} else {
					ordinaryRun := predictionRun(t, recording, ordinary)
					targetRun := predictionRun(t, recording, target)
					predictionArgumentEnd(t, &pred, host, command, probe, ordinaryRun, targetRun)
				}
			}
			// QS5's final override affects a held graceful-failure, error-message-quality
			// or robustness check when any applicability fact remains unstated.
			if pred.Outcome == "held" {
				dependency := false
				for _, key := range []string{"binary", "declared_count", "seed", "store", "secret"} {
					dependency = dependency || traceObject(subject[key])["placeholder"] != nil
				}
				for _, value := range traceObject(subject["facts"]) {
					dependency = dependency || traceObject(value)["placeholder"] != nil
				}
				// QD3: discovering an undeclared command leaves applicability
				// unstated, so QS5 overrides an otherwise held check.
				discoveryComplete := true
				for _, value := range traceArray(input["evidence"]) {
					e := traceObject(value)
					id, ok := e["check_id"].(string)
					if !ok {
						t.Fatal("missing evidence id")
					}
					if traceObject(preimages[id])["probe"] == "discovery" && e["reason"] == "precondition_unmet" {
						discoveryComplete = false
					}
				}
				for _, help := range independentHelpOrder(t, recording) {
					helpWords := traceArray(help["words"])
					if len(helpWords) <= 1 {
						continue
					}
					found := false
					for _, value := range traceArray(subject["commands"]) {
						found = found || reflect.DeepEqual(traceObject(value)["words"], helpWords[:len(helpWords)-1])
					}
					dependency = dependency || discoveryComplete && !found
				}
				for _, value := range traceArray(subject["commands"]) {
					c := traceObject(value)
					dependency = dependency || traceObject(c["class"])["placeholder"] != nil || traceObject(c["writes"])["placeholder"] != nil
				}
				if dependency {
					notObserved(pred.Level, "placeholder_unfilled")
				}
			}
			out[id] = pred
		}
	}
	return out
}

func predictionRun(t *testing.T, recording []byte, key map[string]any) map[string]any {
	t.Helper()
	var doc struct {
		Invocations []struct {
			Key      map[string]any
			Confined []map[string]any
		}
	}
	if err := json.Unmarshal(recording, &doc); err != nil {
		t.Fatal(err)
	}
	for _, invocation := range doc.Invocations {
		if reflect.DeepEqual(invocation.Key, key) && len(invocation.Confined) > 0 {
			return invocation.Confined[0]
		}
	}
	t.Fatal("prediction has no recorded run", key)
	return nil
}

func predictionArgumentEnd(t *testing.T, p *argumentPrediction, host, command map[string]any, probe string, ordinary, target map[string]any) {
	t.Helper()
	set := func(outcome, reason, failure, cause string) {
		p.Outcome, p.Reason, p.Failure, p.Cause = outcome, reason, failure, cause
	}
	cause := func(c string) {
		reason := "precondition_unmet"
		if c == "stream_cut" {
			reason = "harness_fault"
		}
		set("not_observed", reason, "", c)
	}
	for _, run := range []map[string]any{ordinary, target} {
		if traceObject(run["markers"])["confinement"] != true {
			p.Level = 1
			set("not_observed", "network_unverifiable", "", "")
			return
		}
	}
	success := func(code any) bool {
		codes := traceArray(command["exit_codes"])
		if codes == nil {
			return code == float64(0)
		}
		return slices.Contains(codes, code)
	}
	// QO2 to QO5 precede the probe table. The recorded forms below exercise
	// exit, unstarted, budget, confinement-kill and external-signal endings.
	end := func(run, key map[string]any) (string, string, string, string) {
		e := traceObject(run["end"])
		if traceObject(run["markers"])["could_not_start"] == true {
			return "not_observed", "could_not_start", "", ""
		}
		if e["kind"] == "exit" {
			return "", "", "", ""
		}
		by := e["by"]
		for _, value := range traceArray(host["kill_attribution"]) {
			attribution := traceObject(value)
			if reflect.DeepEqual(attribution["invocation"], key) {
				by = attribution["by"]
			}
		}
		if by == "budget" {
			if host["known_fast"] == "within" {
				return "not_held", "", "over_budget", ""
			}
			return "not_observed", "harness_fault", "", ""
		}
		if by == "engine" {
			return "not_observed", "harness_fault", "", ""
		}
		if by == "confinement" {
			return "not_observed", "network_unverifiable", "", "confined_kill"
		}
		return "not_held", "", "crashed", ""
	}
	outcome, reason, failure, c := end(ordinary, p.Keys[0])
	if outcome != "" && failure != "over_budget" && failure != "crashed" {
		set(outcome, reason, failure, c)
		return
	}
	if outcome != "" || !success(traceObject(ordinary["end"])["code"]) {
		cause("ordinary_run_failed")
		return
	}
	outcome, reason, failure, c = end(target, p.Keys[1])
	if outcome != "" {
		if probe == "flag_named" && failure == "over_budget" {
			cause("flag_check_not_held")
		} else {
			set(outcome, reason, failure, c)
		}
		return
	}
	code := traceObject(target["end"])["code"]
	if probe == "long_argument" {
		if code != float64(0) && traceObject(target["stderr"])["cut"] == true {
			cause("stream_cut")
		}
		return
	}
	if code == float64(0) {
		set("not_held", "", "wrong_exit", "")
	} else if success(code) {
		cause("rejection_is_success")
	} else if traceObject(target["stderr"])["cut"] == true {
		cause("stream_cut")
	}
	if probe == "flag_named" {
		if p.Outcome != "held" {
			cause("flag_check_not_held")
			return
		}
		named := false
		for _, stream := range []string{"stdout", "stderr"} {
			kept, ok := traceObject(target[stream])["kept"].(string)
			if !ok {
				t.Fatal("missing kept stream")
			}
			b, err := base64.StdEncoding.DecodeString(kept)
			if err != nil {
				t.Fatal(err)
			}
			named = named || strings.Contains(string(b), "pql-no-such-flag-7b3e")
		}
		if !named {
			if traceObject(target["stdout"])["cut"] == true {
				cause("stream_cut")
			} else {
				set("not_held", "", "predicate", "")
			}
		}
	}
}

func compareArgumentPrediction(t *testing.T, check collect.Check, want argumentPrediction) {
	t.Helper()
	got := check.Result
	if got.Level != want.Level || string(got.Outcome) != want.Outcome || string(got.Reason) != want.Reason || got.FailureKind != want.Failure || got.Cause != want.Cause {
		t.Errorf("argument check %s: got level=%d outcome=%s reason=%s failure=%s cause=%s; want level=%d outcome=%s reason=%s failure=%s cause=%s", check.Plan.ID, got.Level, got.Outcome, got.Reason, got.FailureKind, got.Cause, want.Level, want.Outcome, want.Reason, want.Failure, want.Cause)
	}
	if !reflect.DeepEqual(predictionPreimage(t, check.Plan.Preimage), normalizedJSON(t, want.Preimage)) {
		t.Errorf("argument preimage %s differs", check.Plan.ID)
	}
}

func argumentTrace(t *testing.T, subject, host map[string]any, added map[string]argumentPrediction) []map[string]any {
	t.Helper()
	out := []map[string]any{}
	seen := map[string]bool{}
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
		for _, value := range traceArray(subject["commands"]) {
			words := traceObject(value)["words"]
			for _, p := range added {
				if p.Preimage["probe"] != probe || !reflect.DeepEqual(p.Preimage["words"], words) {
					continue
				}
				if p.Level < 6 && !(p.Level == 1 && traceObject(host["confinement"])["applied"] == true && host["self_test"] == "passed") {
					continue
				}
				for _, key := range p.Keys {
					b, err := json.Marshal([]any{words, key})
					if err != nil {
						t.Fatal(err)
					}
					if !seen[string(b)] {
						out = append(out, key)
						seen[string(b)] = true
					}
				}
			}
		}
	}
	return out
}

func predictionPreimage(t *testing.T, value any) any {
	t.Helper()
	var decoded any
	if err := json.Unmarshal(strictjson.Write(value), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}
