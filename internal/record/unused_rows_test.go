package record

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

// QE25: an unused store description gives the first reason that holds.
func TestUnusedStoreReasons(t *testing.T) {
	for _, row := range []struct {
		name   string
		scope  []rulebook.Scope
		sync   any
		change func(Object, Object)
		want   string
	}{
		{"placeholder_before_exclusion", []rulebook.Scope{"conformance"}, "none", func(_ Object, c Object) {
			c["prints_source"] = Object{"placeholder": "declare source"}
			c["must_not_run"] = "unsafe"
		}, "placeholder"},
		{"exclusion_before_scope", []rulebook.Scope{"destructive"}, "none", func(_ Object, c Object) { c["must_not_run"] = "unsafe" }, "excluded"},
		{"sync_excluded", []rulebook.Scope{"conformance"}, Object{"command": Array{"read"}}, func(_ Object, c Object) { c["must_not_run"] = "unsafe" }, "excluded"},
		{"different_sync_excluded", []rulebook.Scope{"conformance"}, Object{"command": Array{"sync"}}, func(Object, Object) {}, "excluded"},
		{"scope_before_sync", []rulebook.Scope{"destructive"}, "none", func(Object, Object) {}, "out_of_scope"},
		{"no_sync", []rulebook.Scope{"conformance"}, "none", func(Object, Object) {}, "no_sync"},
		{"no_store_label", []rulebook.Scope{"conformance"}, Object{}, func(Object, Object) {}, "no_store_label"},
	} {
		t.Run(row.name, func(t *testing.T) {
			command := Object{"words": Array{"read"}, "class": "safe", "rows": Object{"store": Object{"format": "json", "pointer": ""}, "may_be_empty": nil}}
			liveCommand := Object{"words": Array{"read"}, "remote_effect": "none", "calls": Object{}, "prints_source": true, "network_down": "store"}
			row.change(command, liveCommand)
			sub := Object{"commands": Array{command}, "live": Object{"sync": row.sync, "commands": Array{liveCommand}}}
			if row.name == "different_sync_excluded" {
				sub["commands"] = append(array(sub["commands"]), Object{"words": Array{"sync"}, "class": "safe"})
				live := object(sub["live"])
				live["commands"] = append(array(live["commands"]), Object{"words": Array{"sync"}, "remote_effect": "none", "calls": Object{}, "must_not_run": "unsafe"})
			}
			got := listedRows(plan.Plan{Scopes: row.scope}, plan.LiveMode, sub, nil)
			unused := array(got["unused"])
			if len(unused) != 1 || object(unused[0])["reason"] != row.want {
				t.Fatal(got)
			}
		})
	}
}
