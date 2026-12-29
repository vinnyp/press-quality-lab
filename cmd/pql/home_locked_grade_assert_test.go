package main

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"testing"
)

func assertWholeLockedCheck(t *testing.T, ch collect.Check, remove bool, family string) {
	t.Helper()
	want := "not_observed"
	if remove {
		want = "not_held"
	}
	if string(ch.Result.Outcome) != want {
		t.Fatalf("%s result %+v", family, ch.Result)
	}
	if !remove && family == "refusal" && ch.Result.Cause != "home_not_inspected" {
		t.Fatal(ch.Result)
	}
	if !remove && family == "store_unchanged" && ch.Result.Reason != "harness_fault" {
		t.Fatal(ch.Result)
	}
	seen := false
	for _, inv := range ch.Invocations {
		seen = seen || inv.Run.Details.Home.Unreadable
	}
	if !seen {
		t.Fatalf("%s did not inspect locked home", family)
	}
}
