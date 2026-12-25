//go:build scripted

package main_test

import (
	"bytes"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"strings"
	"testing"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// QL59, LS34: a relay refusal from the live source hook, in the shape the relay
// start returns (a refusal joined with its cleanup error), is a QL29 refusal
// with exit 70 and the steering lines, not an engine fault.
func TestSteeringLiveRelayRefusalThroughGrade(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	for _, cause := range []string{"relay_bind", "copy_changed"} {
		t.Run(cause, func(t *testing.T) {
			f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
			defer pql.StubLiveSourceRefusal(cause)()
			args := append(append([]string{}, f.args...), "--steering-cap", "100")
			var out, diagnostic bytes.Buffer
			if code := pql.RunCommand(append(append([]string{}, args...), "--plan-only", "--json"), strings.NewReader(""), &out, &diagnostic); code != 6 {
				t.Fatalf("plan: %d %s", code, diagnostic.String())
			}
			doc := steeringJSON(t, out.Bytes())
			digest, err := plan.PlanDigest(doc)
			if err != nil {
				t.Fatal(err)
			}
			totals := liveObject(doc["totals"])
			approval := fmt.Sprintf("%s:%v:%v:%v", digest, totals["calls"], totals["cost"], doc["nonce"])
			out.Reset()
			diagnostic.Reset()
			code := pql.RunCommand(append(args, "--approve", approval), strings.NewReader(""), &out, &diagnostic)
			if code != 70 || !strings.Contains(diagnostic.String(), "rejected: QL29: "+cause+`\u{000a}`+cause+": synthetic relay detail") {
				t.Fatalf("not a QL29 %s refusal: %d %s", cause, code, diagnostic.String())
			}
			if !strings.Contains(out.String(), `"name":"find-listing"`) {
				t.Fatalf("no steering lines: %q", out.String())
			}
		})
	}
}
