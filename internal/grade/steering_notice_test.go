package grade

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringConfinementSentences(t *testing.T) {
	for _, row := range []struct {
		name, agent, want string
		scope             strictjson.Array
	}{
		{"SteeringScripted", "scripted", "This grade ran without confinement. The subject ran with your privileges, in a fresh home set by environment only.", strictjson.Array{"steering"}},
		{"SteeringLive", "claude-code", "This grade ran without confinement. The subject ran with your privileges, in a fresh home set by environment only. Claude Code also ran unconfined, with your Claude credential, once for each trial.", strictjson.Array{"steering"}},
		{"MixedScripted", "scripted", "This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only.", strictjson.Array{"conformance", "steering"}},
		{"MixedLive", "claude-code", "This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only. Claude Code also ran unconfined, with your Claude credential, once for each trial.", strictjson.Array{"conformance", "steering"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := Result{Mode: "live", SteeringRequested: true, statedPlan: strictjson.Object{"scope": row.scope, "steering": strictjson.Object{"agent": row.agent}}}
			got := r.standingNotes()
			if len(got) != 1 || got[0] != row.want {
				t.Fatalf("notes = %q, want %q", got, row.want)
			}
		})
	}
}
