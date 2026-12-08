package plan

// MCPTool returns a declared tool by name.
func MCPTool(subject Object, name any) Object { return liveTool(subject, name) }

// MCPStartNeedsCredential selects QL21's union for a family or runbook start.
func MCPStartNeedsCredential(subject, start Object) bool {
	m := obj(obj(subject["live"])["mcp"])
	if start["runbook"] == nil {
		for _, v := range arr(m["tools"]) {
			if obj(v)["needs_credential"] == true {
				return true
			}
		}
		return false
	}
	books := append(append(Array{}, arr(subject["runbooks"])...), arr(obj(subject["live"])["runbooks"])...)
	for _, v := range books {
		b := obj(v)
		if b["name"] != start["runbook"] {
			continue
		}
		for _, sv := range arr(b["steps"]) {
			if liveTool(subject, obj(obj(sv)["call"])["tool"])["needs_credential"] == true {
				return true
			}
		}
	}
	return false
}
