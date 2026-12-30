package decide

import (
	"reflect"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// MayServe independently checks the source command before a key is served.
func MayServe(ch plan.Check, key plan.Object, scopes []rulebook.Scope) error {
	if err := MayPlanServe(ch, key, scopes); err != nil {
		return err
	}
	if placeholderRunbook(ch, key["runbook"], scopes) {
		return &plan.Fault{Rule: "QS5", Cause: "placeholder runbook"}
	}
	if ch.Mode.IsLive() && key["computation"] != nil && (level2(ch, observe.Controls{}, Evidence{}).Level != 0 || liveCheckDependency(ch)) {
		return &plan.Fault{Rule: "QS5", Cause: "placeholder live computation"}
	}
	if exemptKey(ch, key) {
		return nil
	}
	cmd := servingCommand(ch, array(key["words"]))
	if placeholder(cmd["class"]) || placeholder(cmd["writes"]) {
		return &plan.Fault{Rule: "QS5", Cause: "placeholder invocation"}
	}
	if ch.Mode.IsLive() {
		serving := ch
		serving.Preimage = plan.Object{"family": ch.Preimage["family"], "probe": ch.Preimage["probe"], "invocation": plan.Object{"words": key["words"]}}
		if liveCheckDependency(serving) {
			return &plan.Fault{Rule: "QS5", Cause: "placeholder live invocation"}
		}
	}
	return nil
}

// MayPlanServe applies the launch brakes before any discovery runs.
// Placeholder candidates remain planned and are stopped by level 2 or MayServe.
func MayPlanServe(ch plan.Check, key plan.Object, scopes []rulebook.Scope) error {
	if key["refusal"] != nil {
		allowed := false
		for _, scope := range scopes {
			allowed = allowed || scope == "destructive"
		}
		if !allowed {
			return &plan.Fault{Rule: "QS6", Cause: "destructive invocation outside allowed runbook scope"}
		}
	}
	if ch.Mode.IsLive() && ch.Preimage["family"] != "discovery" && ch.Preimage["probe"] != "discovery" {
		live := object(ch.Subject["live"])
		entries := array(live["commands"])
		command := plan.DeclaredCommand(ch.Subject, array(key["words"]))
		if key["kind"] == "tool_call" {
			entries = array(object(live["mcp"])["tools"])
		}
		for _, value := range entries {
			entry := object(value)
			_, blocked := entry["must_not_run"]
			matches := key["words"] != nil && strictjson.EqualJSON(entry["words"], command["words"])
			if key["kind"] == "tool_call" {
				matches = entry["name"] == key["tool"]
			}
			if matches && key["kind"] == "tool_call" && entry["destructive"] == true {
				allowed := false
				for _, scope := range scopes {
					allowed = allowed || scope == "destructive"
				}
				if !allowed {
					return &plan.Fault{Rule: "QL12", Cause: "destructive tool outside allowed scope"}
				}
			}
			if blocked && matches {
				return &plan.Fault{Rule: "QL67", Cause: "excluded live invocation"}
			}
		}
	}

	if exemptKey(ch, key) {
		return nil
	}
	// collection-rules.md makes the bare binary the command of any invocation
	// no declared command prefixes. Null words are no invocation: only the
	// computation keys exempted above carry them, so any other is a corrupt plan.
	if key["words"] == nil {
		return &plan.Fault{Rule: "QS6", Cause: "null words outside a computation"}
	}
	if ch.Subject == nil {
		return &plan.Fault{Rule: "QS6", Cause: "missing subject"}
	}
	if _, ok := ch.Subject["commands"].(plan.Array); !ok {
		return &plan.Fault{Rule: "QS6", Cause: "invalid commands"}
	}
	if _, ok := ch.Subject["runbooks"].(plan.Array); !ok {
		return &plan.Fault{Rule: "QA7", Cause: "invalid runbooks"}
	}
	if key["runbook"] != nil {
		matches, words := 0, false
		books := append(plan.Array{}, array(ch.Subject["runbooks"])...)
		if ch.Mode.IsLive() {
			books = append(books, array(object(ch.Subject["live"])["runbooks"])...)
		}
		for _, v := range books {
			b := object(v)
			if b["name"] != key["runbook"] {
				continue
			}
			matches++
			for _, st := range array(b["steps"]) {
				w := object(st)["words"]
				if call := object(object(st)["call"]); call != nil {
					if ch.Mode.IsLive() && call["tool"] != nil {
						continue
					}
					w = call["words"]
				}
				if ch.Mode.IsLive() {
					command := plan.DeclaredCommand(ch.Subject, array(w))
					for _, entry := range array(object(ch.Subject["live"])["commands"]) {
						c := object(entry)
						if strictjson.EqualJSON(c["words"], command["words"]) {
							if flag, ok := object(c["per_grade_arg"])["flag"].(string); ok {
								w = append(append(plan.Array{}, array(w)...), flag+"={PER_GRADE}")
							}
						}
					}
				}
				words = words || reflect.DeepEqual(w, key["words"])
			}
		}
		if matches != 1 || !words {
			return &plan.Fault{Rule: "QA7", Cause: "unresolved runbook key"}
		}
	}
	destructive := servingCommand(ch, array(key["words"]))["class"] == "destructive"
	if key["runbook"] != nil {
		books := append(plan.Array{}, array(ch.Subject["runbooks"])...)
		if ch.Mode.IsLive() {
			books = append(books, array(object(ch.Subject["live"])["runbooks"])...)
		}
		for _, v := range books {
			book := object(v)
			if book["name"] != key["runbook"] {
				continue
			}
			for _, step := range array(book["steps"]) {
				w := object(step)["words"]
				if call := object(object(step)["call"]); call != nil {
					if ch.Mode.IsLive() && call["tool"] != nil {
						continue
					}
					w = call["words"]
				}
				destructive = destructive || servingCommand(ch, array(w))["class"] == "destructive"
			}
		}
	}
	if !destructive {
		return nil
	}
	if key["runbook"] != nil || ch.Mode.IsLive() || ch.Preimage["probe"] == "refusal" {
		for _, token := range scopes {
			if token == "destructive" {
				return nil
			}
		}
	}
	return &plan.Fault{Rule: "QS6", Cause: "destructive invocation outside allowed runbook scope"}
}

func exemptKey(ch plan.Check, key plan.Object) bool {
	if ch.Mode.IsLive() && key["kind"] == "enumeration" && ch.Preimage["family"] == "sync" && object(object(ch.Preimage["parameters"])["enumeration"]) != nil {
		return true
	}
	return ch.Mode.IsLive() && (key["kind"] == "server_start" || key["kind"] == "tool_call") || ch.Preimage["family"] == "discovery" || ch.Preimage["probe"] == "discovery" || key["computation"] != nil && key["words"] == nil && key["home"] == "scratch"
}

func servingCommand(ch plan.Check, words plan.Array) plan.Object {
	var selected plan.Object
	best := -1
	for _, v := range array(ch.Subject["commands"]) {
		cmd := object(v)
		prefix := array(cmd["words"])
		if len(prefix) > best && len(prefix) <= len(words) && reflect.DeepEqual(prefix, words[:len(prefix)]) {
			selected, best = cmd, len(prefix)
		}
	}
	return selected
}

// placeholderRunbook applies E-54 using raw scope tokens and source classes.
func placeholderRunbook(ch plan.Check, name any, scopes []rulebook.Scope) bool {
	if !ch.Mode.IsLive() {
		return offlinePlaceholderRunbook(ch, name, scopes)
	}
	if name == nil {
		return false
	}
	for _, scope := range scopes {
		if scope == "destructive" {
			return false
		}
	}
	books := append(strictjson.Array{}, array(ch.Subject["runbooks"])...)
	if ch.Mode.IsLive() {
		books = append(books, array(object(ch.Subject["live"])["runbooks"])...)
	}
	for _, v := range books {
		b := object(v)
		if b["name"] != name {
			continue
		}
		for _, st := range array(b["steps"]) {
			step := object(st)
			w := array(step["words"])
			if call := object(step["call"]); call != nil {
				if call["tool"] != nil {
					continue
				}
				w = array(call["words"])
			}
			if placeholder(servingCommand(ch, w)["class"]) {
				return true
			}
		}
	}
	return false
}

// offlinePlaceholderRunbook applies QO8 to every source step, including setup
// steps without checks. A class outside destructive blocks the whole book.
func offlinePlaceholderRunbook(ch plan.Check, name any, scopes []rulebook.Scope) bool {
	if name == nil {
		return false
	}
	destructive := false
	for _, scope := range scopes {
		destructive = destructive || scope == "destructive"
	}
	for _, value := range array(ch.Subject["runbooks"]) {
		book := object(value)
		if book["name"] != name {
			continue
		}
		blocked, reached := false, false
		for _, value := range array(book["steps"]) {
			step := object(value)
			command := servingCommand(ch, array(step["words"]))
			class := placeholder(command["class"])
			if class && !destructive {
				return true
			}
			if !reached {
				blocked = blocked || class || placeholder(command["writes"])
			}
			if step["name"] == ch.Preimage["step"] {
				reached = true
			}
		}
		return blocked
	}
	return false
}
