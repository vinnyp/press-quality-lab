package main

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestU19TimingAdapters(t *testing.T) {
	for _, name := range []string{"Unextended", "Extended"} {
		t.Run(name, func(t *testing.T) {
			want := name == "Extended"
			timing := unconfined.Timing{Budget: time.Second, Deadline: time.Second, Ceiling: time.Second, Extended: want}
			r, err := liveRun(unconfined.Result{Timing: timing})
			if err != nil || r.Live == nil || r.Live.Timing.Extended != want {
				t.Fatalf("CLI %+v err %v", r, err)
			}
			m := mcpObserved(mcp.Answer{Timing: mcp.Timing(timing)})
			if m.Live == nil || m.Live.Timing.Extended != want {
				t.Fatalf("MCP %+v", m)
			}
		})
	}
}
