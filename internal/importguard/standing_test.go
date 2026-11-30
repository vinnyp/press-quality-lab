package importguard

import (
	"reflect"
	"testing"
)

func TestStandingDependencyBoundary(t *testing.T) {
	for _, name := range []string{"collect", "observe", "confine", "decide", "record"} {
		for _, transitive := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "/direct", true: "/transitive"}[transitive], func(t *testing.T) {
				p := listedPackage{ImportPath: module + "/internal/" + name}
				if transitive {
					p.Deps = []string{module + "/internal/standing"}
				} else {
					p.Imports = []string{module + "/internal/standing"}
				}
				want := []string{p.ImportPath + ": forbidden standing dependency " + module + "/internal/standing"}
				if got := dependencyProblems([]listedPackage{p}, "darwin"); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %v want %v", got, want)
				}
			})
		}
	}
	p := listedPackage{ImportPath: module + "/internal/grade", Imports: []string{module + "/internal/standing"}}
	if got := dependencyProblems([]listedPackage{p}, "darwin"); len(got) != 0 {
		t.Fatal(got)
	}
}
