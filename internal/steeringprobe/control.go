//go:build steering_probe

package steeringprobe

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

const probeServerName = "service"

type statusServer struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Tools  []struct {
		Name string `json:"name"`
	} `json:"tools"`
}

func connectedServer(response ControlResponse, name string) *statusServer {
	var envelope controlEnvelope
	if json.Unmarshal(response.Raw, &envelope) != nil || envelope.Response.Subtype != "success" {
		return nil
	}
	var status struct {
		Servers []statusServer `json:"mcpServers"`
	}
	if json.Unmarshal(envelope.Response.Response, &status) != nil {
		return nil
	}
	for _, server := range status.Servers {
		if server.Name == name && server.Status == "connected" {
			return &server
		}
	}
	return nil
}

func sessionCheck(t Trial) Check {
	if t.RouteMarker == "" {
		return observation("session_before_prompt", false, "")
	}
	ids := []string{}
	statuses := []string{}
	connected := false
	for _, response := range t.ControlResponses {
		var envelope controlEnvelope
		if json.Unmarshal(response.Raw, &envelope) != nil || !strings.HasPrefix(envelope.Response.RequestID, "pql-"+t.RouteMarker+"-") {
			continue
		}
		ids = append(ids, envelope.Response.RequestID)
		var status struct {
			Servers []statusServer `json:"mcpServers"`
		}
		if json.Unmarshal(envelope.Response.Response, &status) == nil {
			for _, server := range status.Servers {
				if server.Name == probeServerName {
					statuses = append(statuses, envelope.Response.RequestID+":"+server.Status)
				}
			}
		}
		connected = connected || (connectedServer(response, probeServerName) != nil && !t.PromptAt.IsZero() && response.At.Before(t.PromptAt))
	}
	status := "not connected before prompt"
	if connected {
		status = "connected before prompt"
	}
	return observation("session_before_prompt", connected, fmt.Sprintf("requests=%q server=%s status=%s observations=%q prompt_sent=%t route_stopped=%t", ids, probeServerName, status, statuses, !t.PromptAt.IsZero(), t.RouteStopped))
}

func fullToolsCheck(t Trial, canonical []string) Check {
	if t.RouteMarker == "" || len(canonical) == 0 {
		return observation("gateway_full_tools_no_deferred", false, "")
	}
	var server *statusServer
	type contextUsage struct {
		Categories []struct {
			Name   string `json:"name"`
			Tokens *int   `json:"tokens"`
		} `json:"categories"`
		ToolSearch struct {
			Enabled *bool  `json:"enabled"`
			Mode    string `json:"mode"`
			Reason  string `json:"reason"`
		} `json:"toolSearch"`
		MCPTools []struct {
			Name       string `json:"name"`
			ServerName string `json:"serverName"`
			Tokens     *int   `json:"tokens"`
			IsLoaded   bool   `json:"isLoaded"`
		} `json:"mcpTools"`
	}
	var usage contextUsage
	usageID, statusID := "", ""
	for _, response := range t.ControlResponses {
		if t.PromptAt.IsZero() || !response.At.Before(t.PromptAt) {
			continue
		}
		var envelope controlEnvelope
		if json.Unmarshal(response.Raw, &envelope) != nil || envelope.Response.Subtype != "success" || !strings.HasPrefix(envelope.Response.RequestID, "pql-"+t.RouteMarker+"-") {
			continue
		}
		if found := connectedServer(response, probeServerName); found != nil {
			server, statusID = found, envelope.Response.RequestID
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(envelope.Response.Response, &fields) == nil && fields["toolSearch"] != nil {
			var next contextUsage
			if json.Unmarshal(envelope.Response.Response, &next) == nil {
				usage = next
				usageID = envelope.Response.RequestID
			}
		}
	}
	if server == nil || usageID == "" {
		return observation("gateway_full_tools_no_deferred", false, "")
	}
	expected, seen, loaded := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, name := range canonical {
		expected[name] = true
	}
	for _, tool := range server.Tools {
		seen[tool.Name] = true
	}
	var categoryTokens *int
	for _, category := range usage.Categories {
		if category.Name == "MCP tools" {
			categoryTokens = category.Tokens
		}
	}
	if categoryTokens == nil {
		return observation("gateway_full_tools_no_deferred", false, "")
	}
	sum := new(big.Int)
	loadedTrue, loadedFalse := 0, 0
	prefix := "mcp__" + probeServerName + "__"
	for _, tool := range usage.MCPTools {
		if tool.ServerName == probeServerName && strings.HasPrefix(tool.Name, prefix) {
			if tool.Tokens == nil {
				return observation("gateway_full_tools_no_deferred", false, "")
			}
			sum.Add(sum, big.NewInt(int64(*tool.Tokens)))
			if tool.IsLoaded {
				loadedTrue++
			} else {
				loadedFalse++
			}
			loaded[strings.TrimPrefix(tool.Name, prefix)] = true
		}
	}
	equal := func(a, b map[string]bool) bool {
		if len(a) != len(b) {
			return false
		}
		for name := range a {
			if !b[name] {
				return false
			}
		}
		return true
	}
	held := *categoryTokens > 0 && new(big.Int).Lsh(big.NewInt(int64(*categoryTokens)), 1).Cmp(sum) >= 0 && equal(expected, seen) && equal(expected, loaded) && usage.ToolSearch.Enabled != nil && !*usage.ToolSearch.Enabled
	return observation("gateway_full_tools_no_deferred", held, fmt.Sprintf("mcp_status=%s context_usage=%s canonical=%d status_tools=%d context_tools=%d category_tokens=%d summed_tokens=%d isLoaded_true=%d isLoaded_false=%d toolSearch enabled=%v mode=%s reason=%s", statusID, usageID, len(expected), len(seen), len(loaded), *categoryTokens, sum, loadedTrue, loadedFalse, usage.ToolSearch.Enabled != nil && *usage.ToolSearch.Enabled, usage.ToolSearch.Mode, usage.ToolSearch.Reason))
}
