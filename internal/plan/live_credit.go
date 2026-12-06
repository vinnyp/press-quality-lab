package plan

import "github.com/vinnyp/press-quality-lab/internal/strictjson"

func containsName(names Array, name any) bool {
	for _, v := range names {
		if v == name {
			return true
		}
	}
	return false
}

// A live command identity includes tool arguments, rather than the offline
// command declaration. Per-grade writer values have the same placeholder in ids.
func liveStepIdentity(subject, step Object) Object {
	if call := obj(step["call"]); call != nil {
		if call["tool"] != nil {
			return Object{"tool": call["tool"], "arguments": toolArguments(liveTool(subject, call["tool"]), call["arguments"])}
		}
		return call
	}
	return Object{"words": step["words"]}
}

func liveIdempotencyCredit(subject, book, check Object) bool {
	comp := obj(obj(check["expected"])["computation"])
	compared := arr(obj(check["compares"])["steps"])
	if comp == nil || len(compared) != 2 {
		return false
	}
	reads := arr(comp["reads"])
	if !containsName(reads, compared[0]) && !containsName(reads, compared[1]) {
		return false
	}
	var selected []Object
	for _, name := range compared {
		for _, v := range arr(book["steps"]) {
			st := obj(v)
			if st["name"] == name {
				selected = append(selected, liveStepIdentity(subject, st))
			}
		}
	}
	if len(selected) != 2 || !strictjson.EqualJSON(selected[0], selected[1]) {
		return false
	}
	call := selected[0]
	if call["tool"] != nil {
		return liveTool(subject, call["tool"])["local_writes"] == true
	}
	return liveCommand(subject, arr(call["words"]))["local_writes"] == true
}

func liveDeterminismCredit(subject, book, step, check Object) bool {
	withoutReads := func(expected Object) Object {
		out := copyObject(expected)
		if comp := obj(out["computation"]); comp != nil {
			comp = copyObject(comp)
			delete(comp, "reads")
			out["computation"] = comp
		}
		return out
	}
	for _, v := range arr(book["steps"]) {
		other := obj(v)
		if other["name"] == step["name"] || !strictjson.EqualJSON(liveStepIdentity(subject, other), liveStepIdentity(subject, step)) {
			continue
		}
		for _, v := range arr(other["checks"]) {
			c := obj(v)
			if c["dimension"] == "determinism" && c["predicate"] == check["predicate"] && same(c["path"], check["path"]) && same(withoutReads(obj(c["expected"])), withoutReads(obj(check["expected"]))) {
				return true
			}
		}
	}
	return false
}
