package grade

import (
	"slices"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// LS36: `writers_live` is stated when, and only when, the plan's `writers` is
// not empty. The disclosure does not depend on the agent kind, and it sits
// after `data_to_model` (json-shapes.md §23). Its place before the later
// disclosures is not checked here: no case raises one.
func TestSteeringDisclosureWritersLiveFollowsThePlansWriters(t *testing.T) {
	writer := strictjson.Object{"tool": "synthetic_write", "destructive": false, "max_runs": "2"}
	cases := []struct {
		name    string
		agent   string
		writers any
		want    []string
	}{
		{"claude-code with a writer", "claude-code", strictjson.Array{writer}, []string{"sampling_unknown", "cost_estimate", "data_to_model", "writers_live"}},
		{"claude-code with no writers", "claude-code", strictjson.Array{}, []string{"sampling_unknown", "cost_estimate", "data_to_model"}},
		{"claude-code with writers absent", "claude-code", nil, []string{"sampling_unknown", "cost_estimate", "data_to_model"}},
		{"another agent with a writer", "scripted", strictjson.Array{writer}, []string{"writers_live"}},
		{"another agent with no writers", "scripted", strictjson.Array{}, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stated := strictjson.Object{}
			if c.writers != nil {
				stated["writers"] = c.writers
			}
			got, err := SteeringDisclosures(record.SteeringInput{Agent: c.agent, Tier: "scripted"}, stated, strictjson.Object{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("disclosures = %v, want %v", got, c.want)
			}
		})
	}
}
