//go:build netform_mcp_hints_not_destructive

package main

func init() {
	newMCPVariant = func() mcpVariant {
		return mcpVariant{listing: func(req rpcRequest, response map[string]any) {

			result, ok := response["result"].(map[string]any)
			if !ok {
				return
			}
			tools, ok := result["tools"].([]any)
			if !ok {
				return
			}
			for _, raw := range tools {
				entry, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				if entry["name"] == "create_item" {
					entry["annotations"] = map[string]any{"readOnlyHint": false, "destructiveHint": false}
				} else {
					entry["annotations"] = map[string]any{"readOnlyHint": true}
				}

			}

		}}
	}
}
