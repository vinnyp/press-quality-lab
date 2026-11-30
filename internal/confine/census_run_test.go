package confine

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestCensusInvocation(t *testing.T) {
	for _, computation := range []bool{false, true} {
		base := Invocation{Executable: "/synthetic/computation", Computation: computation, Control: true, Fast: true, Env: []string{"KEY=value"}, Paths: Paths{Values: map[string]string{"HOME": "old", "PLANTED": "old"}, PlantedDirs: []string{"old"}, Declared: []string{"old"}, Seed: []string{"old"}}}
		inv := censusInvocation(base, "/census/home", "/census/absent", nil)
		if inv.Executable != "" || inv.Computation != computation || inv.Control || inv.Fast || len(inv.Env)+len(inv.Paths.PlantedDirs)+len(inv.Paths.Declared)+len(inv.Paths.Seed) != 0 || inv.Directory != "/census/home" || inv.Paths.Values["HOME"] != "/census/home" || inv.Paths.Values["PLANTED"] != "/census/absent" || inv.Budget != 10*time.Second {
			t.Fatalf("%+v", inv)
		}
		if base.Paths.Values["HOME"] != "old" {
			t.Fatal("mutated base profile")
		}
	}
}

func TestCensusProfile(t *testing.T) {
	catalog := CensusCatalog{Entries: []CensusEntry{{Operation: "asr-parser-enter"}, {Operation: "socket-option-get"}}}
	good := observe.Run{Markers: observe.Markers{Confinement: true}, Stdout: []byte("attempt_census\ncensus rc=0 errno=0\n")}
	for _, tc := range []struct {
		name   string
		change func(*observe.Run)
		want   CensusAnswer
	}{
		{"Allowed", func(*observe.Run) {}, CensusAllowed},
		{"ConfinementKill", func(r *observe.Run) { r.Stdout = []byte("attempt_census\n"); r.End.Signal = 9 }, CensusRefused},
		{"EngineKill", func(r *observe.Run) {
			r.Stdout = []byte("attempt_census\n")
			r.End.Signal = 9
			r.End.EngineKilled = true
		}, CensusError},
		{"MemoryKill", func(r *observe.Run) {
			r.Stdout = []byte("attempt_census\n")
			r.End.Signal = 9
			r.End.MemoryKilled = true
		}, CensusError},
		{"CopyChanged", func(r *observe.Run) { r.CopyChanged = true }, CensusError},
		{"CouldNotStart", func(r *observe.Run) { r.Markers.CouldNotStart = true }, CensusError},
		{"NoLauncherMarker", func(r *observe.Run) { r.Markers.Confinement = false }, CensusError},
		{"StdoutCut", func(r *observe.Run) { r.StdoutCut = true }, CensusError},
		{"StderrCut", func(r *observe.Run) { r.StderrCut = true }, CensusError},
		{"DrainCut", func(r *observe.Run) { r.OutputCutAfterExit = true }, CensusError},
		{"Dropped", func(r *observe.Run) { r.BytesDropped = true }, CensusError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			starts := 0
			answers, err := runCensusProfile(catalog, Invocation{}, func(inv Invocation) (observe.Run, error) {
				want := [][]string{{"__pql_census", "asr-parser-enter"}, {"__pql_census", "socket-option-get"}}
				if starts >= 2 || !reflect.DeepEqual(inv.Words, want[starts]) {
					t.Fatalf("start %d %+v", starts, inv)
				}
				starts++
				run := good
				tc.change(&run)
				return run, nil
			})
			if err != nil || starts != 2 || !reflect.DeepEqual(answers, []CensusAnswer{tc.want, tc.want}) {
				t.Fatalf("%v starts=%d err=%v", answers, starts, err)
			}
		})
	}
	fault := errors.New("synthetic start failure")
	answers, err := runCensusProfile(catalog, Invocation{}, func(Invocation) (observe.Run, error) { return observe.Run{}, fault })
	if !errors.Is(err, fault) || answers != nil {
		t.Fatalf("%v %v", answers, err)
	}
	answers, err = runCensusProfile(catalog, Invocation{}, func(Invocation) (observe.Run, error) {
		run := good
		run.End = observe.End{RunningAtBudget: true}
		return run, nil
	})
	if err == nil || err.Error() != "QH21: inconsistent invocation end" || answers != nil {
		t.Fatalf("%v %v", answers, err)
	}
}
