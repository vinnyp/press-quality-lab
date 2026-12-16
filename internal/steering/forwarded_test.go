package steering

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestForwardedServedScopeAndEffects(t *testing.T) {
	tools, marked := strictjson.Array{}, strictjson.Array{}
	for _, name := range []string{"read", "writer", "destructive", "missing", "placeholder", "unmarked"} {
		var effect any = "none"
		if name == "writer" || name == "destructive" {
			effect = "writes"
		}
		if name == "placeholder" {
			effect = strictjson.Object{"placeholder": "unknown"}
		}
		tools = append(tools, strictjson.Object{"name": name, "remote_effect": effect})
		if name != "unmarked" {
			marked = append(marked, strictjson.Object{"tool": name, "destructive": name == "destructive"})
		}
	}
	subject := strictjson.Object{"live": strictjson.Object{"mcp": strictjson.Object{"tools": tools}}, "steering": strictjson.Object{"live_safe": marked}}
	for _, row := range []struct {
		name                string
		served, scope, want []string
	}{
		{"without_destructive", []string{"read", "writer", "destructive", "placeholder", "unmarked"}, []string{"steering"}, []string{"read", "writer"}},
		{"with_destructive", []string{"read", "writer", "destructive", "placeholder", "unmarked"}, []string{"steering", "destructive"}, []string{"destructive", "read", "writer"}},
		{"missing_becomes_served", []string{"missing"}, []string{"steering"}, []string{"missing"}},
		{"no_frozen_list", nil, []string{"steering", "destructive"}, []string{}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := Forwarded(row.served, subject, row.scope); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("forwarded = %v, want %v", got, row.want)
			}
		})
	}
}
