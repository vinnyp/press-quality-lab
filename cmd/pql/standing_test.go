package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"testing"
)

func TestStandingWiring(t *testing.T) {
	d := collectionDependencies(commandOptions{})
	compute, err := d.Standing()
	if err != nil {
		t.Fatal(err)
	}
	version, arch := "X-test.1", "arm64"
	c := observe.Controls{SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}}
	h := grade.Host{System: grade.System{Kind: "macos", OSVersion: &version, Arch: &arch, BinaryCommit: "synthetic"}}
	for _, row := range []struct{ version, kind, want, cause string }{
		{"X-test.1", "macos", expectedXStanding(), ""},
		{"X-test.1.1", "macos", "flagged", ""},
		{"X-test.1", "other", "flagged", "not_macos"},
	} {
		version = row.version
		h.Kind = row.kind
		got := compute(h, c)
		if got.Standing != row.want || got.List != expectedListIdentity() || got.BinaryCommit != "synthetic" {
			t.Fatalf("standing: %+v", got)
		}
		if row.cause == "" {
			if got.Cause != nil {
				t.Fatal(*got.Cause)
			}
		} else if got.Cause == nil || *got.Cause != row.cause {
			t.Fatalf("cause: %+v", got)
		}
		count := 0
		if row.want == "named" {
			count = 2
		}
		if len(got.Promotions) != count {
			t.Fatalf("promotions: %+v", got.Promotions)
		}
	}
	h.Kind = "macos"
	h.OSVersion = nil
	if got := compute(h, c); got.Standing != "flagged" {
		t.Fatalf("unread version: %+v", got)
	}
	rejected := 65
	c.ComputationVariant = observe.VariantResult{SandboxExecExit: &rejected}
	if got := compute(h, c); got.Cause == nil || *got.Cause != "profile_rejected" {
		t.Fatalf("rejected profile: %+v", got)
	}
}
