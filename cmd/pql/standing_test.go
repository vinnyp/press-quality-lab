package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"testing"
)

// QR16: code-checkable part of the rule.
func TestHistoricalStandingDecision(t *testing.T) {
	list, err := standing.Parse(selectedNamedList())
	if err != nil {
		t.Fatal(err)
	}
	compute := standingDecision(list)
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
		if count == 2 && (got.Promotions[0].EvidenceSHA256 != "53f6f4a0c54f1b589865f156f954b53c1f4b32a780fa52dee943d6a91feec5e4" || got.Promotions[1].EvidenceSHA256 != "3ffd0b9d5c4f26f5c911a1e86dc013a1f00a84dfa86bbb51da6c859958e18427") {
			t.Fatalf("promotion order: %+v", got.Promotions)
		}
	}
	h.Kind = "macos"
	h.OSVersion = nil
	if got := compute(h, c); got.Standing != "flagged" {
		t.Fatalf("unread version: %+v", got)
	}
	for _, arch := range []*string{nil, func() *string { x := "x86_64"; return &x }()} {
		h.Arch = arch
		if got := compute(h, c); got.Cause == nil || *got.Cause != "self_test_architecture" {
			t.Fatalf("arch cause: %+v", got)
		}
	}
	h.Arch = &arch
	rejected := 65
	c.ComputationVariant = observe.VariantResult{SandboxExecExit: &rejected}
	if got := compute(h, c); got.Cause == nil || *got.Cause != "profile_rejected" {
		t.Fatalf("rejected profile: %+v", got)
	}
}
