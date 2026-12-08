package plan

import "testing"

// QL52 and the 2026 12 05 crediting and effective marker rows.
func TestU16SyncCredit(t *testing.T) {
	for _, row := range []struct {
		name                               string
		marker, enumeration, commandMarker bool
		complete                           bool
	}{
		{"neither", false, false, false, false}, {"enumeration_only", false, true, false, true}, {"enumeration_and_marker", true, true, false, true},
		{"sync_marker", true, false, false, true}, {"command_marker", false, false, true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			in := liveFixture(t, "case-190")
			live := obj(in.Subject["live"])
			s := obj(live["sync"])
			marker := Object{"pointer": "/done", "value": true}
			s["end_marker"] = nil
			if row.marker {
				s["end_marker"] = marker
			}
			c := liveCommand(in.Subject, arr(s["command"]))
			c["remote_safe"] = true
			c["end_marker"] = nil
			if row.commandMarker {
				c["end_marker"] = marker
			}
			s["enumeration"] = nil
			if row.enumeration {
				s["enumeration"] = Object{"request": Object{"method": "GET", "path": "items", "query": Array{}, "body": nil}, "paging": "unpaged", "end_marker": nil, "max_pages": number(1), "seed_has_no_cursor": true}
			}
			p := mustLive(t, in)
			if got := findLive(t, p, "sync", "completeness", nil).Required["crediting"]; got != row.complete {
				t.Fatalf("completeness credit %v want %v", got, row.complete)
			}
			if row.enumeration && findLive(t, p, "sync", "enumeration", nil).Required["crediting"] != true {
				t.Fatal("enumeration must credit")
			}
		})
	}
}
