//go:build necessity_test

package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestServeRefusalCheck(t *testing.T) {
	p := refusalFixture(t)
	var ch plan.Check
	for _, candidate := range p.Checks {
		if candidate.Preimage["probe"] == "refusal" {
			ch = candidate
		}
	}
	source := &refusalSource{}
	runs, err := Serve(p, source, ch, ch.Keys[4], Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 8 {
		t.Fatalf("served %d runs", len(runs))
	}
	want := []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"}
	for i, run := range runs {
		if refusalRole(run.Key) != want[i] {
			t.Fatal("wrong order")
		}
	}
	if source.homes[1] != source.homes[2] || source.homes[4] != source.homes[5] || source.homes[6] != source.homes[7] {
		t.Fatal("read-back home lost")
	}
	source = &refusalSource{absent: "unconfirmed"}
	_, err = Serve(p, source, ch, ch.Keys[0], Options{RunDirectory: t.TempDir()})
	if err == nil {
		t.Fatal("missing confinement accepted")
	}
	for _, key := range source.keys {
		if refusalRole(key) == "confirmed" || refusalRole(key) == "read_confirmed" {
			t.Fatal("confirmed call started after confinement failure")
		}
	}
}
