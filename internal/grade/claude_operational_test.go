package grade

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestClaudePreflightOperationalFailure(t *testing.T) {
	for _, cause := range []string{"managed_policy_read_failed", "id_failed"} {
		t.Run(cause, func(t *testing.T) {
			o, d := claudeCredentialFixture(t)
			frontPlan(t, o, d)
			root, err := d.StoreRoot()
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadDir(filepath.Join(root, "approvals"))
			if err != nil {
				t.Fatal(err)
			}
			d.SteeringPreflight = func() (plan.Object, error) { return nil, errors.New(cause) }
			var out bytes.Buffer
			code, err := Run(o, d, &out)
			assertFailure(t, code, err, 70, "QE16", cause)
			after, e := os.ReadDir(filepath.Join(root, "approvals"))
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(before, after) || out.Len() != 0 || d.Result.statedPlan != nil || d.Result.Refusal != nil {
				t.Fatal("operational failure published plan, approval or refusal")
			}
		})
	}
}
