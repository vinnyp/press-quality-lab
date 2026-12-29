package grade

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func namedBaseline(path string, d Dependencies) (strictjson.Object, error) {
	data, err := readFileBound(path, d.Open, store.BaselineByteLimit)
	if err != nil {
		return nil, failure(2, "QE4", "named baseline unreadable")
	}
	doc, rule := store.ParseBaseline(data)
	if rule != "" {
		return nil, failure(2, rule, "invalid named baseline")
	}
	return doc, nil
}
func namedIDs(path string, d Dependencies) (strictjson.Array, error) {
	data, err := readFile(path, d.Open)
	if err != nil {
		return nil, failure(2, "QE4", "named id list unreadable")
	}
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64}, nil)
	ids, arrayOK := v.(strictjson.Array)
	if !ok || !arrayOK {
		return nil, failure(2, "QE4", "invalid named id list")
	}
	for _, v := range ids {
		if _, ok := v.(string); !ok {
			return nil, failure(2, "QE4", "invalid named id list")
		}
	}
	return ids, nil
}
func baselineValue(doc strictjson.Object) any {
	if doc == nil {
		return nil
	}
	return doc["baseline"]
}
func addPromptChecks(p *plan.Plan, required strictjson.Array) {
	for _, v := range required {
		check := subjectObject(v)
		p.Checks = append(p.Checks, plan.Check{ID: stringValue(check["id"]), Preimage: strictjson.Object{"scheme": "pql-steering-prompt-1", "prompt": check["record"]}, Required: check})
	}
}

func buildBaseline(old strictjson.Object, p plan.Plan, output strictjson.Object, path, digest string, now time.Time, result Result) (strictjson.Object, error) {
	timestamp := now.UTC().Truncate(time.Second)
	if old != nil {
		previous, err := time.Parse("2006-01-02T15:04:05Z", stringValue(old["created_at"]))
		if err != nil {
			return nil, err
		}
		next := previous.Add(time.Second)
		if timestamp.Before(next) {
			timestamp = next
		}
	}
	entries := subjectArray(subjectObject(subjectObject(output["anchor"])["baseline"])["entries"])
	preimages := strictjson.Object{}
	liveMode := result.Mode == "live" || result.Mode == "replay"
	preimageField := "preimages"
	if liveMode {
		preimageField = "live_preimages"
	}
	for _, v := range entries {
		id := stringValue(subjectObject(v)["check_id"])
		var pre strictjson.Object
		for _, check := range p.Checks {
			if check.ID == id {
				pre = check.Preimage
				break
			}
		}
		if pre == nil {
			pre = subjectObject(subjectObject(old[preimageField])[id])
		}
		hash, err := plan.CheckID(pre)
		if err != nil || hash != id {
			return nil, errors.New("anchor preimage missing or invalid")
		}
		preimages[id] = pre
	}
	doc := strictjson.Object{"baseline_version": "2.0", "spec_version": "2.0", "lane": "offline", "live_preimages": strictjson.Object{}, "rulebook_version": output["rulebook_version"], "subject_file_path": path, "subject_file_digest": digest, "created_at": timestamp.Format("2006-01-02T15:04:05Z"), "preimages": preimages, "baseline": subjectObject(output["anchor"])["baseline"]}
	if liveMode {
		lane := "live"
		if result.Mode == "replay" {
			if result.RecordingDigest == nil {
				return nil, errors.New("replay recording digest missing")
			}
			lane = "replay/" + *result.RecordingDigest
		}
		doc["lane"], doc["preimages"], doc["live_preimages"] = lane, strictjson.Object{}, preimages
	}
	measured := map[string]bool{}
	for _, v := range subjectArray(output["checks"]) {
		ch := subjectObject(v)
		switch ch["result"] {
		case "held_crediting", "held_non_crediting", "failed", "failed_expected":
			measured[stringValue(ch["id"])] = true
		}
	}
	standings := strictjson.Object{}
	for _, v := range entries {
		id := stringValue(subjectObject(v)["check_id"])
		if measured[id] {
			standings[id] = result.entryStanding()
		} else if old["baseline_version"] == "1.1" || old["baseline_version"] == "1.2" || old["baseline_version"] == "1.3" || old["baseline_version"] == "1.4" || old["baseline_version"] == "1.5" || old["baseline_version"] == "2.0" {
			standings[id] = subjectObject(old["standings"])[id]
		} else {
			standings[id] = "made_under_1_0"
		}
	}
	if liveMode {
		doc["standings"] = standings
	} else {
		var approved any
		if result.Rules.Name != nil {
			approved = *result.Rules.Name
		}
		doc["rules"] = strictjson.Object{"judge": result.Rules.Judge.Digest, "conformance": result.Rules.Conformance.Digest, "approved": approved}
	}
	if _, rule := store.ParseBaseline(strictjson.Write(doc)); rule != "" {
		return nil, fmt.Errorf("new baseline invalid: %s", rule)
	}
	return doc, nil
}

type missingID struct{ id, cause string }

func missingIDs(old strictjson.Object, p plan.Plan, s subject.File) []missingID {
	required := map[string]bool{}
	for _, c := range p.Checks {
		required[c.ID] = !c.Remote.LeftOut
	}
	var missing []missingID
	for _, v := range subjectArray(subjectObject(old["baseline"])["entries"]) {
		id := stringValue(subjectObject(v)["check_id"])
		if required[id] {
			continue
		}
		for _, check := range p.Checks {
			if check.ID == id && check.Remote.LeftOut {
				for _, reason := range check.Remote.Reasons {
					if reason.Statement == subject.Remote {
						missing = append(missing, missingID{id, "the command " + strings.TrimSpace(string(strictjson.Write(reason.Command))) + " is declared remote"})
						break
					}
				}
			}
		}
		if len(missing) > 0 && missing[len(missing)-1].id == id {
			continue
		}
		field := "preimages"
		if store.BaselineLane(old) != "offline" {
			field = "live_preimages"
		}
		missing = append(missing, missingID{id, missingCause(id, subjectObject(subjectObject(old[field])[id]), p, s)})
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].id < missing[j].id })
	return missing
}
func equalJSON(a, b any) bool { return reflect.DeepEqual(a, b) }
func missingCause(id string, pre strictjson.Object, p plan.Plan, s subject.File) string {
	hash, err := plan.CheckID(pre)
	if pre == nil || err != nil || hash != id {
		return "no preimage stored"
	}
	live := pre["scheme"] == "pql-check-id-live-1"
	generated := pre["probe"] != nil
	words := pre["words"]
	if live {
		generated = pre["family"] != nil
		words = subjectObject(pre["invocation"])["words"]
	}
	if generated && words != nil && len(subjectArray(words)) > 0 {
		found := false
		for _, v := range subjectArray(s["commands"]) {
			if equalJSON(subjectObject(v)["words"], words) {
				found = true
			}
		}
		if !found {
			return "the command is gone"
		}
	}
	var runbook strictjson.Object
	if !generated {
		books := subjectArray(s["runbooks"])
		if live {
			books = append(append(strictjson.Array{}, books...), subjectArray(subjectObject(s["live"])["runbooks"])...)
		}
		for _, v := range books {
			if subjectObject(v)["name"] == pre["runbook"] {
				runbook = subjectObject(v)
				break
			}
		}
		if runbook == nil {
			return "the runbook is gone"
		}
		found := false
		for _, v := range subjectArray(runbook["steps"]) {
			if subjectObject(v)["name"] == pre["step"] {
				found = true
			}
		}
		if !found {
			return "the step is gone"
		}
	}
	includes := func(dimension string) bool {
		known := false
		for _, name := range strings.Fields("availability execution graceful-failure robustness response-correctness determinism cli-mcp-parity provenance-honesty completeness-signaling output-conformance flag-conformance bounding discoverability error-message-quality token-economy side-effect-integrity idempotency destructive-guard pii-secret-hygiene steering tool-description-efficacy") {
			if dimension == name {
				known = true
				break
			}
		}
		if !known {
			return false
		}
		for _, scope := range p.Scopes {
			if rulebook.ScopeIncludes(scope, rulebook.Dimension(dimension)) {
				return true
			}
		}
		return false
	}
	if !includes(stringValue(pre["dimension"])) {
		return "not in this scope"
	}
	if runbook != nil && !includes("destructive-guard") {
		for _, v := range subjectArray(runbook["steps"]) {
			step := subjectObject(v)
			words := subjectArray(step["words"])
			if call := subjectObject(step["call"]); call != nil {
				if call["tool"] != nil {
					continue
				}
				words = subjectArray(call["words"])
			}
			command := plan.DeclaredCommand(s, words)
			if command["class"] == "destructive" {
				return "not in this scope"
			}
		}
	}
	for _, check := range p.Checks {
		current := check.Preimage
		same := false
		if live {
			same = pre["family"] == current["family"] && pre["probe"] == current["probe"] && equalJSON(subjectObject(pre["invocation"])["words"], subjectObject(current["invocation"])["words"]) && equalJSON(subjectObject(pre["invocation"])["tool"], subjectObject(current["invocation"])["tool"]) && equalJSON(pre["path"], current["path"]) && pre["runbook"] == current["runbook"] && pre["step"] == current["step"] && equalJSON(pre["index"], current["index"])
		} else if pre["probe"] != nil {
			same = pre["probe"] == current["probe"] && equalJSON(pre["words"], current["words"]) && equalJSON(pre["path"], current["path"])
		} else {
			same = current["probe"] == nil && pre["runbook"] == current["runbook"] && pre["step"] == current["step"] && equalJSON(pre["index"], current["index"])
		}
		if !same {
			continue
		}
		keys := []string{}
		for k, v := range pre {
			if !equalJSON(v, current[k]) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		return "changed: " + strings.Join(keys, ", ")
	}
	return "no check of this kind is placed now"
}
func durableStore(d Dependencies) (*store.Store, error) {
	root, err := d.StoreRoot()
	if err != nil {
		return nil, err
	}
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	return store.NewWithApprovalSweep(root, now(), d.approvalNonce)
}
func missingNotes(missing []missingID, path string) []string {
	notes := []string{}
	for _, m := range missing {
		notes = append(notes, m.id+": not in the new required set: "+m.cause)
	}
	if path != "" {
		notes = append(notes, "ids not in the new required set: "+path)
	}
	return notes
}
func writeMissingDiagnostic(w io.Writer, path string) error {
	_, err := fmt.Fprintln(w, Escape("ids not in the new required set: "+path))
	return err
}

// baselineStanding rolls up recorded standings without consulting the current host.
func baselineStanding(doc strictjson.Object) string {
	entries := subjectArray(subjectObject(doc["baseline"])["entries"])
	if len(entries) == 0 {
		return "no_entries"
	}
	allNamed, allNone := true, true
	for _, v := range entries {
		id := stringValue(subjectObject(v)["check_id"])
		e := subjectObject(subjectObject(doc["standings"])[id])
		if e["standing"] == "flagged" {
			return "flagged"
		}
		allNamed = allNamed && e["standing"] == "named"
		allNone = allNone && e["standing"] == "none"
	}
	if allNone {
		return "none"
	}
	if allNamed {
		return "named"
	}
	return "made_under_1_0"
}

// foreignBaseline is independent of the current build's approval status.
func foreignBaseline(doc strictjson.Object, current ruleset.Result) (string, error) {
	if store.BaselineLane(doc) != "offline" {
		return "", nil
	}
	if doc["baseline_version"] != "2.0" {
		return "baseline_confined", nil
	}
	rules := subjectObject(doc["rules"])
	accepted, err := ruleset.AcceptsBaseline(current, stringValue(rules["judge"]), stringValue(rules["conformance"]))
	if err != nil {
		return "", err
	}
	if !accepted {
		return "baseline_other_rules", nil
	}
	return "", nil
}

// foreignBaselineNote is the scorecard's line for an anchor that did not use one (QR22).
func foreignBaselineNote(reason string) string {
	if reason == "baseline_confined" {
		return "The baseline found for this anchor was not used: it was made under confinement."
	}
	return "The baseline found for this anchor was not used: it was made under rules this build does not accept."
}
