package record

import "sort"

// Interim builds the envelope's subject display fields and the judge's actions.
// It never decides a reason; every action is attached to the judge's own order.
func Interim(subject, output Object, masker *Masker, contexts ...ActionContext) (actions, offline, bookkeeping Array) {
	actions, offline, bookkeeping = Array{}, Array{}, Array{}
	table := NextActions()
	var context ActionContext
	if len(contexts) > 0 {
		context = contexts[0]
	}
	var liveTable map[string]LiveAction
	if context.LiveResults != nil {
		liveTable = LiveActions()
	}
	for _, v := range array(output["checks"]) {
		ch := object(v)
		reason, ok := ch["reason"].(string)
		if !ok {
			continue
		}
		if action, ok := table[reason]; ok || reason == "network_unverifiable" {
			if reason == "network_unverifiable" {
				cause := context.GateCause
				if cause != "" {
					action = GateActions()[string(cause)]
				} else if id, ok := ch["id"].(string); ok {
					cause = context.InvocationCauses[id]
					if cause != "" {
						action = InvocationActions()[string(cause)]
					}
				}
				if cause != "" {
					action = "Cause: " + string(cause) + ". " + action
				}
				if cause == "confined_kill" && context.Flagged {
					action += " This release is not named and the kill may be the release's own."
				}
			}
			if context.LiveResults != nil {
				if reason == "network_unverifiable" {
					action = ""
				}
				id := actionCheckID(ch["id"])
				if cell, exists := liveTable[context.LiveResults[id].Result.Cause]; exists {
					action = cell.Action
				}
			}
			entry := Object{"check_id": ch["id"], "dimension": nil, "reason": reason, "action": action, "cause": actionCause(context, actionCheckID(ch["id"]), reason)}
			if cause, probeText, ok := probeAction(subject, context, actionCheckID(ch["id"])); ok {
				entry["cause"] = cause
				entry["action"] = probeText
			}
			if context.LiveResults == nil {
				if cause, action, ok := rowAction(context, actionCheckID(ch["id"])); ok {
					entry["cause"], entry["action"] = cause, action
				}
			}
			if context.LiveResults == nil {
				if cause, text, ok := offlineAction(subject, context, actionCheckID(ch["id"]), masker); ok {
					if OfflineActions()[cause].Reason != reason {
						panic(&Fault{"QE24"})
					}
					entry["cause"], entry["action"] = cause, text
				}
			}
			if reason == "network_unverifiable" && entry["action"] == "" {
				panic(&Fault{"QE12"})
			}
			actions = append(actions, entry)
		}
	}
	if context.LiveResults != nil {
		sort.SliceStable(actions, func(i, j int) bool {
			left := actionCheckID(object(actions[i])["check_id"])
			right := actionCheckID(object(actions[j])["check_id"])
			return left < right
		})
	}
	for _, v := range array(output["dimensions"]) {
		dim := object(v)
		reason, ok := dim["reason"].(string)
		if !ok {
			continue
		}
		if reason == "placeholder_unfilled" || reason == "scope_not_requested" {
			actions = append(actions, Object{"check_id": nil, "dimension": dim["dimension"], "reason": reason, "action": table[reason]})
		}
	}
	for _, v := range array(subject["offline"]) {
		setting := object(v)
		names := make([]string, 0, len(object(setting["env"])))
		for name := range object(setting["env"]) {
			names = append(names, name)
		}
		sort.Strings(names)
		env := Array{}
		for _, name := range names {
			env = append(env, name)
		}
		offline = append(offline, Object{"applies_to": setting["applies_to"], "args": setting["args"], "env_names": env})
	}
	bookkeeping = append(bookkeeping, array(subject["bookkeeping"])...)
	for i, v := range offline {
		offline[i] = maskEngineValue(v, masker)
	}
	for i, v := range bookkeeping {
		bookkeeping[i] = maskEngineValue(v, masker)
	}
	return actions, offline, bookkeeping
}

func actionCheckID(v any) string {
	id, ok := v.(string)
	if !ok {
		return ""
	}
	return id
}

// actionCause is QE24's cause of one next action. The gate's cause is kept in
// the standing, so a check it decides has none here.
func actionCause(context ActionContext, id, reason string) any {
	if context.LiveResults != nil {
		if cause := context.LiveResults[id].Result.Cause; cause != "" {
			return cause
		}
		return nil
	}
	if cause := context.InvocationCauses[id]; reason == "network_unverifiable" && context.GateCause == "" && cause != "" {
		return string(cause)
	}
	return nil
}
