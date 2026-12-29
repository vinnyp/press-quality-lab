package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"reflect"
	"testing"
)

func assertLockedCollection(t *testing.T, ch Check, remove bool, family string) {
	t.Helper()
	want, cause := "not_observed", "home_not_inspected"
	if family == "store_unchanged" {
		cause = ""
	}
	if remove {
		want, cause = "not_held", ""
	}
	if string(ch.Result.Outcome) != want || ch.Result.Cause != cause {
		t.Fatalf("result %+v", ch.Result)
	}
	if !remove && family == "store_unchanged" && ch.Result.Reason != "harness_fault" {
		t.Fatal(ch.Result)
	}
	if remove && family == "refusal" && (ch.Result.Refusal == nil || !reflect.DeepEqual(ch.Result.Refusal.ChangedPaths, []string{"data"})) {
		t.Fatal(ch.Result)
	}
	if remove && family == "store_unchanged" && !reflect.DeepEqual(ch.Invocations[0].Run.Details.Home.Changes, []observe.HomeChange{{Path: "data", Kind: "file", Change: "removed"}}) {
		t.Fatal(ch.Invocations)
	}
}
