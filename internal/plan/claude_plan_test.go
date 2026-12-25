package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/rulebook"
)

func TestClaudePlanNotices(t *testing.T) {
	root := "../../" + kitpath.Steering + "/cases/case-018"
	s := liveJSON(t, filepath.Join(root, "subject.json"))
	p, err := Build(Input{Mode: LiveMode, Subject: s, Scopes: []rulebook.Scope{rulebook.SteeringScope}})
	if err != nil {
		t.Fatal(err)
	}
	in := StatedInput{Request: "grade", Nonce: strings.Repeat("0", 32), Steering: SteeringPlanInput{Agent: "claude-code", Frozen: strings.Repeat("a", 64), Forwarded: []string{"create-listing"}}}
	// Use the subject's declared writer so the test exercises steering's notice.
	tools := arr(obj(obj(s["live"])["mcp"])["tools"])
	for _, value := range tools {
		tool := obj(value)
		if tool["remote_effect"] == "writes" {
			in.Steering.Forwarded = []string{text(tool["name"])}
			break
		}
	}
	doc, err := p.StatedPlan(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(arr(obj(doc["steering"])["writers"])) == 0 {
		t.Fatal("fixture has no writer")
	}
	want := Array{"stop_other_users", "remote_writes", "steering_trials_spend", "steering_data_to_model"}
	if !reflect.DeepEqual(doc["notices"], want) {
		t.Fatalf("notices = %v, want %v", doc["notices"], want)
	}
}
