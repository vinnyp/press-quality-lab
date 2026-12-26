package record

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

func TestUnusedStoreReasons(t *testing.T) {
	for _, row := range []struct {
		name   string
		scope  []rulebook.Scope
		sync   any
		change func(Object, Object)
		want   string
	}{
		{"placeholder_before_exclusion", []rulebook.Scope{"conformance"}, "absent", func(_ Object, c Object) {
			c["prints_source"] = Object{"placeholder": "declare source"}
			c["must_not_run"] = "unsafe"
		}, "placeholder"},
		{"exclusion_before_scope", []rulebook.Scope{"destructive"}, "absent", func(_ Object, c Object) { c["must_not_run"] = "unsafe" }, "excluded"},
		{"sync_excluded", []rulebook.Scope{"conformance"}, Object{"command": Array{"read"}}, func(_ Object, c Object) { c["must_not_run"] = "unsafe" }, "excluded"},
		{"scope_before_sync", []rulebook.Scope{"destructive"}, "absent", func(Object, Object) {}, "out_of_scope"},
		{"no_sync", []rulebook.Scope{"conformance"}, "absent", func(Object, Object) {}, "no_sync"},
		{"no_store_label", []rulebook.Scope{"conformance"}, Object{}, func(Object, Object) {}, "no_store_label"},
	} {
		t.Run(row.name, func(t *testing.T) {
			command := Object{"words": Array{"read"}, "class": "safe", "rows": Object{"store": Object{"format": "json", "pointer": ""}, "may_be_empty": nil}}
			liveCommand := Object{"words": Array{"read"}, "remote_effect": "none", "calls": Object{}, "prints_source": true, "network_down": "store"}
			row.change(command, liveCommand)
			sub := Object{"commands": Array{command}, "live": Object{"sync": row.sync, "commands": Array{liveCommand}}}
			got := listedRows(plan.Plan{Scopes: row.scope}, plan.LiveMode, sub, nil)
			unused := array(got["unused"])
			if len(unused) != 1 || object(unused[0])["reason"] != row.want {
				t.Fatal(got)
			}
		})
	}
}
