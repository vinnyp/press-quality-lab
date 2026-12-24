//go:build netform_mcp_hints_breaks_off

package main

func init() {
	newMCPVariant = func() mcpVariant {
		return mcpVariant{listing: func(req rpcRequest, response map[string]any) {

			if req.Params.Cursor != nil && *req.Params.Cursor == "2" {
				delete(response, "result")
				response["error"] = rpcError(-32603, "listing failed")
				return
			}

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
					entry["annotations"] = map[string]any{"readOnlyHint": false, "destructiveHint": true}
				} else {
					entry["annotations"] = map[string]any{"readOnlyHint": true}
				}

			}

		}}
	}
}
