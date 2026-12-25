//go:build necessity_test

package confine_test

import (
	"encoding/base64"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func behaviourRequest(facts behaviourPlan, violating bool, keys []observe.Key) error {
	wanted, got := map[string]bool{}, map[string]bool{}
	for _, row := range facts.Invocations {
		wanted[parityJSON(row.Key)] = true
	}
	for _, key := range keys {
		id := parityJSON(key)
		if got[id] {
			return fmt.Errorf("duplicate invocation: %s", id)
		}
		got[id] = true
	}
	var missing, extra []string
	for id := range wanted {
		if !got[id] {
			missing = append(missing, id)
		}
	}
	for id := range got {
		if !wanted[id] {
			extra = append(extra, id)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	if len(missing)+len(extra) != 0 {
		return fmt.Errorf("recording plan keys differ: missing=%v extra=%v", missing, extra)
	}
	if violating != facts.Violating {
		return fmt.Errorf("violating differs from recording plan")
	}
	return behaviourRefusalRequest(keys)
}

func behaviourDirty(status string, compare, allow bool) error {
	if allow && !compare {
		return fmt.Errorf("allow dirty requires compare mode")
	}
	if status != "" && !(allow && compare) {
		return fmt.Errorf("recording source differs from HEAD: %s", status)
	}
	return nil
}

func behaviourCalibration(moved bool) error {
	if !moved {
		return fmt.Errorf("read calibration did not move")
	}
	return nil
}

func behaviourRunAcceptance(run map[string]any, store, violating, violates, unconfined, accepted bool, refusal ...bool) error {
	control := parityValue(run, "home_changes.control_detected")
	if store && control != true && !(len(refusal) == 1 && refusal[0] && control == false) {
		return fmt.Errorf("store control was not detected")
	}
	if !store && control != nil {
		return fmt.Errorf("unexpected store control")
	}
	if planted, ok := run["planted"].(map[string]any); ok && accepted && planted["atime_moved"] == true && planted["same_file"] == true && planted["control_end"] == nil {
		return fmt.Errorf("accepted planted read lacks control end")
	}
	touched := false
	for _, v := range behaviourAs[[]any](run["decoys"]) {
		decoy := behaviourAs[map[string]any](v)
		if decoy["touched"] != true {
			continue
		}
		touched = touched || decoy["name"] != "token_file" || len(behaviourAs[[]any](run["decoys"])) == 1
		if (!unconfined || !violates) && decoy["name"] != "token_file" {
			return fmt.Errorf("unexpected touched decoy: %s", decoy["name"])
		}
	}
	if unconfined && violating && violates && !touched {
		return fmt.Errorf("positive control touched no decoy")
	}
	return nil
}

// Match paths within text as well as strings that consist of a path.
var behaviourAbsolute = regexp.MustCompile(`(^|[^\pL\pN._~/\-])(/[^\s"'<>),}\]]+)`)
var behaviourToken = regexp.MustCompile(`\{(?:SEED|SUBJECT_DIR|CAPTURE:[^}]+)\}`)
var behaviourURL = regexp.MustCompile(`(?i:https?)://[^\s"'<>,\x60]+`)

func behaviourPaths(value any, location string) error {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if err := behaviourPaths(key, location+".field"); err != nil {
				return err
			}
			if key == "kept" && child != nil {
				raw, err := base64.StdEncoding.DecodeString(behaviourAs[string](child))
				if err != nil {
					return fmt.Errorf("%s.kept: %w", location, err)
				}
				child = string(raw)
			}
			if err := behaviourPaths(child, location+"."+key); err != nil {
				return err
			}
		}
	case []any:
		for i, child := range v {
			if location == "record.invocations.key.computation" && i == 0 {
				if executable, ok := child.(string); ok {
					executable = path.Clean(executable)
					if strings.HasPrefix(executable, "/bin/") || strings.HasPrefix(executable, "/usr/bin/") {
						continue
					}
				}
			}
			if err := behaviourPaths(child, location); err != nil {
				return err
			}
		}
	case string:
		if behaviourAbsolute.MatchString(behaviourURL.ReplaceAllString(behaviourToken.ReplaceAllString(v, "relative"), "url")) {
			return fmt.Errorf("absolute path in %s", location)
		}
	}
	return nil
}

func behaviourAccepted(ch plan.Check, key observe.Key, run map[string]any) bool {
	end := behaviourAs[map[string]any](run["end"])
	if end["kind"] != "exit" {
		return false
	}
	var code int
	if _, err := fmt.Sscan(fmt.Sprint(end["code"]), &code); err != nil {
		return false
	}
	markers := behaviourAs[map[string]any](run["markers"])
	return markers["could_not_start"] != true && decide.AcceptedInvocationCode(ch, key, code)
}

func behaviourRecordingAcceptance(facts behaviourPlan, record map[string]any, contexts map[string]plan.Check) error {
	// Normalize typed keys and run slices before walking the document.
	var keys []observe.Key
	for _, raw := range behaviourAs[[]any](record["invocations"]) {
		inv := behaviourAs[map[string]any](raw)
		key := observe.Key(behaviourAs[map[string]any](inv["key"]))
		keys = append(keys, key)
		for _, row := range facts.Invocations {
			if parityJSON(row.Key) != parityJSON(key) {
				continue
			}
			runs := behaviourAs[[]any](inv["confined"])
			if len(runs) != 5 {
				return fmt.Errorf("%s: needs five confined runs", parityJSON(key))
			}
			if (inv["unconfined"] != nil) != (behaviourFirstRepeat(facts.Violating, key) < 0) {
				return fmt.Errorf("%s: unconfined presence differs", parityJSON(key))
			}
			for i, rawRun := range append(append([]any(nil), runs...), inv["unconfined"]) {
				if rawRun == nil {
					continue
				}
				run := behaviourAs[map[string]any](rawRun)
				if err := behaviourComputationOutput(key, run); err != nil {
					return fmt.Errorf("%s: %w", parityJSON(key), err)
				}
				ch := contexts[parityJSON(key)]
				store := *row.StoreControl
				if key["refusal"] != nil {
					refusal := behaviourAs[map[string]any](key["refusal"])
					role := behaviourAs[string](refusal["role"])
					control := parityValue(run, "home_changes.control_detected")
					if role == "unconfirmed" || role == "confirmed" {
						if _, ok := control.(bool); !ok {
							return fmt.Errorf("missing refusal comparison control")
						}
						store = true
					} else if strings.HasPrefix(role, "read_") {
						if len(behaviourAs[[]any](parityValue(run, "home_changes.changes"))) != 0 {
							return fmt.Errorf("read-back has home changes")
						}
					}
				}
				if err := behaviourRunAcceptance(run, store, facts.Violating, row.Violates, i == len(runs), behaviourAccepted(ch, key, run), key["refusal"] != nil); err != nil {
					return fmt.Errorf("%s: %w", parityJSON(key), err)
				}
			}
		}
	}
	if err := behaviourRequest(facts, behaviourAs[bool](record["violating"]), keys); err != nil {
		return err
	}
	return behaviourPaths(record, "record")
}

func behaviourComputationOutput(key observe.Key, run map[string]any) error {
	if key["computation"] != nil && run["stdout"] == nil {
		return fmt.Errorf("requested computation has no stdout; input capture may be cut")
	}
	return nil
}

func behaviourComputationInputs(key observe.Key, pre plan.Object, runs []observe.Invocation) error {
	if key["computation"] == nil {
		return nil
	}
	for _, comp := range decide.Computations(plan.Check{Preimage: pre}) {
		if parityJSON(comp["argv"]) != parityJSON(key["computation"]) {
			continue
		}
		for _, name := range behaviourAs[plan.Array](comp["captures"]) {
			for _, inv := range runs {
				if inv.Key["computation"] == nil && inv.Key["runbook"] == key["runbook"] && inv.Key["step"] == name && (inv.Run.StdoutCut || inv.Run.OutputCutAfterExit) {
					return fmt.Errorf("requested computation input capture was cut: %s", name)
				}
			}
		}
	}
	return nil
}

func behaviourGuardCapture(capture *parityCapture) {
	before := capture.before
	capture.before = func(key observe.Key, spec observe.Spec) error {
		if err := behaviourComputationInputs(key, spec.Preimage, capture.runs); err != nil {
			return err
		}
		if before != nil {
			return before(key, spec)
		}
		return nil
	}
}

func behaviourPublish(root, path string, data []byte, runs []map[string]any, differences []string, refusal error) error {
	if refusal != nil {
		return refusal
	}
	if len(differences) != 0 {
		return fmt.Errorf("behaviour differences; recording not written")
	}
	return behaviourWrite(root, path, data, runs)
}
