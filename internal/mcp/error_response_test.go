package mcp

import (
	"testing"
	"time"
)

func TestMalformedErrorObservation(t *testing.T) {
	for _, row := range []struct {
		name, prefix, body, kind string
		fault, retained          bool
	}{
		{"String", "", `{"code":-32000,"message":"ordinary"}`, "rpc_error", false, false},
		{"Number", "", `{"code":-32000,"message":42}`, "", true, true},
		{"Null", "", `{"code":-32000,"message":null}`, "", true, true},
		{"Missing", "", `{"code":-32000}`, "", true, true},
		{"EarlierFault", "noise\n", `{"code":-32000,"message":42}`, "", true, false},
		{"NonObject", "", `42`, "", true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			reply := row.prefix + `{"jsonrpc":"2.0","id":1,"error":` + row.body + `}`
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || a.Kind != row.kind || a.Faulted != row.fault || a.Crashed || a.Timeout {
				t.Fatalf("classification = %+v error = %v", a, err)
			}
			want := ""
			if row.retained {
				want = row.body
			}
			if string(a.MalformedError) != want {
				t.Fatalf("malformed error evidence = %s want %s", a.MalformedError, want)
			}
			if row.fault && (len(a.Result) != 0 || len(a.Error) != 0 || len(a.Message) != 0) {
				t.Fatalf("malformed error became an accepted reply: %+v", a)
			}
			if !row.fault && string(a.Error) != row.body {
				t.Fatalf("accepted error = %s want %s", a.Error, row.body)
			}
		})
	}
}
