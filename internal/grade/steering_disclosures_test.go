package grade

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringDisclosuresWithoutJudge(t *testing.T) {
	id, err := steering.PromptID("find_listing")
	if err != nil {
		t.Fatal(err)
	}
	frozen := "frozen"
	section := strictjson.Object{"prompts": strictjson.Array{strictjson.Object{"name": "find_listing", "acceptable": strictjson.Array{"write_item"}}}}
	for _, tc := range []struct {
		name      string
		frozen    *string
		errors    int
		forwarded []string
		want      []string
	}{
		{"certain_P0", nil, 5, nil, []string{"p0_until_renamed"}},
		{"outside_forwarded", &frozen, 0, nil, []string{"acceptable_not_forwarded"}},
		{"acceptable_forwarded", &frozen, 0, []string{"write_item"}, []string{}},
		{"no_frozen", nil, 0, nil, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := steering.Pool{PoolKey: steering.PoolKey{CheckID: id, Condition: "current"}, DeclaredCount: 16}
			for i := 0; i < tc.errors; i++ {
				pool.Observations = append(pool.Observations, steering.Observation{Trial: steering.Trial{Tier: "scripted", ErroredRow: "model_service"}})
			}
			in := record.SteeringInput{Agent: "scripted", Tier: "scripted", FrozenAfter: tc.frozen, Prompts: []steering.Prompt{{Name: "find_listing", Condition: "current", Count: 16}}, Pools: []steering.Pool{pool}}
			got, err := SteeringDisclosures(in, strictjson.Object{}, section, append([]string{"echo_result"}, tc.forwarded...))
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("disclosures=%v want=%v error=%v", got, tc.want, err)
			}
		})
	}
}

func TestSteeringDisclosuresClaudeCodeVersions(t *testing.T) {
	id, err := steering.PromptID("find_listing")
	if err != nil {
		t.Fatal(err)
	}
	current, older := "current_version", "older_version"
	for _, tc := range []struct {
		name, condition, tier string
		version               *string
		other                 bool
	}{
		{"claimed_other_version", "current", "live", &older, true},
		{"earlier_pool_only", "earlier", "live", &older, false},
		{"matching_version", "current", "live", &current, false},
		{"nil_version", "current", "live", nil, false},
		{"unclaimed_other_version", "current", "scripted", &older, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := record.SteeringInput{Agent: "claude-code", Tier: "live", Prompts: []steering.Prompt{{Name: "find_listing", Condition: "current", Count: 16}}, Pools: []steering.Pool{{PoolKey: steering.PoolKey{CheckID: id, Condition: tc.condition}, DeclaredCount: 16, Observations: []steering.Observation{{Trial: steering.Trial{Tier: tc.tier}, Version: tc.version}}}}}
			if tc.condition == "earlier" {
				in.Pools = append(in.Pools, steering.Pool{PoolKey: steering.PoolKey{CheckID: id, Condition: "current"}, DeclaredCount: 16})
			}
			want := []string{"sampling_unknown", "cost_estimate", "data_to_model"}
			if tc.other {
				want = append(want, "claude_code_other")
			}
			got, err := SteeringDisclosures(in, strictjson.Object{"claude_code": strictjson.Object{"version": current}}, nil, nil)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("disclosures=%v want=%v error=%v", got, want, err)
			}
		})
	}
}
