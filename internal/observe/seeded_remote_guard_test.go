package observe

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QO8: the source guard refuses a declared remote call without planner policy.
func TestRemoteSecondGuard(t *testing.T) {
	command := strictjson.Object{"words": strictjson.Array{"erase"}, "changes_remote": false}
	g := OfflineCallGuard{Subject: subject.File{"subject_file_version": "1.5", "commands": strictjson.Array{command}}}
	if err := g.Check(Key{}, Spec{}, strictjson.Array{"erase"}); err != nil {
		t.Fatalf("local twin refused: %v", err)
	}
	command["changes_remote"] = true
	if err := g.Check(Key{}, Spec{}, strictjson.Array{"erase"}); err == nil || !strings.Contains(err.Error(), "refused remote call") {
		t.Fatalf("remote guard accepted: %v", err)
	}
	// Discovery alone may ask the remote command for help.
	key := Key{"home": "empty", "offline_args": strictjson.Array{}, "env": strictjson.Array{}}
	if err := g.Check(key, Spec{Preimage: map[string]any{"probe": "discovery"}}, strictjson.Array{"erase", "--help"}); err != nil {
		t.Fatalf("discovery refused: %v", err)
	}
}
