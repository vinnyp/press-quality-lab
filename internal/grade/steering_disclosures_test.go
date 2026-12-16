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
		name   string
		frozen *string
		errors int
		want   []string
	}{
		{"certain_P0", nil, 5, []string{"p0_until_renamed"}},
		{"outside_forwarded", &frozen, 0, []string{"acceptable_not_forwarded"}},
		{"no_frozen", nil, 0, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := steering.Pool{PoolKey: steering.PoolKey{CheckID: id, Condition: "current"}, DeclaredCount: 16}
			for i := 0; i < tc.errors; i++ {
				pool.Observations = append(pool.Observations, steering.Observation{Trial: steering.Trial{Tier: "scripted", ErroredRow: "model_service"}})
			}
			in := record.SteeringInput{Agent: "scripted", Tier: "scripted", FrozenAfter: tc.frozen, Prompts: []steering.Prompt{{Name: "find_listing", Condition: "current", Count: 16}}, Pools: []steering.Pool{pool}}
			got, err := SteeringDisclosures(in, strictjson.Object{}, section, []string{"echo_result"})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("disclosures=%v want=%v error=%v", got, tc.want, err)
			}
		})
	}
}
