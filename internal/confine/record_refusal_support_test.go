package confine_test

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func behaviourFirstRepeat(violating bool, key observe.Key) int {
	if violating && key["refusal"] == nil {
		return -1
	}
	return 0
}

func behaviourRefusalRequest(keys []observe.Key) error {
	groups := map[string]map[string]bool{}
	for _, key := range keys {
		if key["refusal"] == nil {
			continue
		}
		raw, err := json.Marshal(key["refusal"])
		if err != nil {
			return err
		}
		var refusal struct {
			Command []string          `json:"command"`
			Role    string            `json:"role"`
			Env     map[string]string `json:"env"`
		}
		if err := json.Unmarshal(raw, &refusal); err != nil {
			return err
		}
		group, err := json.Marshal([]any{refusal.Command, refusal.Env})
		if err != nil {
			return err
		}
		id := string(group)
		if groups[id] == nil {
			groups[id] = map[string]bool{}
		}
		if groups[id][refusal.Role] {
			return fmt.Errorf("duplicate refusal role: %s", refusal.Role)
		}
		groups[id][refusal.Role] = true
	}
	for _, roles := range groups {
		want := []string{"unconfirmed", "flag", "confirmed"}
		for role := range roles {
			if strings.HasPrefix(role, "read_") {
				want = append(want, "read_first", "read_refused", "read_confirmed", "read_last", "read_repeat")
				break
			}
		}
		if len(roles) != len(want) {
			return fmt.Errorf("incomplete refusal check")
		}
		for _, role := range want {
			if !roles[role] {
				return fmt.Errorf("missing refusal role: %s", role)
			}
		}
	}
	return nil
}

func behaviourNeedsKept(key observe.Key) bool {
	if key["refusal"] != nil {
		return true
	}
	data, err := json.Marshal(key["words"])
	if err != nil {
		panic(err)
	}
	var words []string
	if err := json.Unmarshal(data, &words); err != nil {
		panic(err)
	}
	for _, word := range words {
		if word == "--pql-no-such-flag-7b3e" || word == strings.Repeat("a", 4096) {
			return true
		}
	}
	return false
}

func behaviourProjectRun(key observe.Key, run observe.Run) map[string]any {
	keep := behaviourNeedsKept(key)
	if run.StdoutCut {
		run.Details.Stdout.Kept = keep
	}
	if run.StderrCut {
		run.Details.Stderr.Kept = keep
	}
	return observe.ProjectRun(run)
}

func behaviourVersion(invocations []any) string {
	for _, raw := range invocations {
		inv := behaviourAs[map[string]any](raw)
		key := behaviourAs[observe.Key](inv["key"])
		if key["refusal"] != nil {
			return "1.1"
		}
		if !behaviourNeedsKept(key) {
			continue
		}
		runs := append([]map[string]any(nil), behaviourAs[[]map[string]any](inv["confined"])...)
		if inv["unconfined"] != nil {
			runs = append(runs, behaviourAs[map[string]any](inv["unconfined"]))
		}
		for _, run := range runs {
			if parityValue(run, "stdout.cut") == true || parityValue(run, "stderr.cut") == true {
				return "1.1"
			}
		}
	}
	return "1.0"
}
