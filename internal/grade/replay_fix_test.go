package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"strings"
	"testing"
)

func TestReplayUnusableRefusals(t *testing.T) {
	for _, fault := range []string{"home", "relay"} {
		t.Run(fault, func(t *testing.T) {
			o, d, _ := frontFixture(t)
			o.Mode, o.PlanOnly, o.ReplayFrom = plan.ReplayMode, false, "set"
			d.ReadReplay = func(string, string, string) (*ReplaySet, error) { return &ReplaySet{Unusable: "missing COMPLETE"}, nil }
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) {
				if fault == "home" {
					return nil, failure(70, "QL22", "real_home_unreadable")
				}
				return nil, nil
			}
			d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
				return strings.Repeat("b", 64), func() (bool, error) { return fault == "relay", nil }, nil
			}
			code, err := Run(o, d, io.Discard)
			if fault == "home" {
				assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
			} else {
				assertFailure(t, code, err, 70, "QL29", "copy_changed")
			}
		})
	}
}
func TestReplayDisclosure(t *testing.T) {
	live := replayLive(&ReplaySet{Facts: strictjson.Object{"date": "date", "binary_digest": "digest", "mcp_executable_digest": nil}})
	text := string(strictjson.Write(live["statements"]))
	for _, want := range []string{"neither prevented nor observed", "supplied only canaries", "MCP executable digest: none", "no verified digest; no baseline is selected automatically and nothing is anchored"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	if strings.Contains(text, "<nil>") {
		t.Fatal(text)
	}
}
func TestLiveDeclarationCanaryOrdinals(t *testing.T) {
	t.Setenv("SYNTH_ENV", "supplied")
	s := subject.File{"subject_file_version": "1.1", "binary": "synthetic", "live": strictjson.Object{"base_url": strictjson.Object{"env": "BASE"}, "origin": "https://upstream.invalid", "base_path": "/v1", "cost_unit": "synthetic", "credentials": strictjson.Array{strictjson.Object{"env": "SYNTH_ENV", "secret": true, "form": strictjson.Object{"prefix": "", "length": strictjson.Number("8"), "alphabet": "alnum-lower"}}}}}
	m := record.NewMasker(nil, nil)
	if _, err := liveDeclarations(Options{Mode: plan.LiveMode}, s, m); err != nil {
		t.Fatal(err)
	}
	m.Live().AddCredentials([]livemask.Credential{{Value: "supplied", Secret: true, Bad: []string{"rejected"}}})
	if got := m.Live().ReplayText("rejected"); got != "pqlmasked00000002" {
		t.Fatal(got)
	}
}
func TestReplayNoDigestBaseline(t *testing.T) {
	for _, row := range []struct {
		name, lane, cause string
		removed           bool
	}{
		{"offline", "offline", "", false}, {"live", "live", "", false}, {"present", "replay/" + strings.Repeat("a", 64), "baseline_other_set", false}, {"gone", "replay/" + strings.Repeat("a", 64), "baseline_set_gone", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := replayBaseline(strictjson.Object{"baseline_version": "1.2", "lane": row.lane}, &ReplaySet{Unusable: "missing COMPLETE"}, func(string) (bool, error) { return row.removed, nil })
			if row.cause == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				rule := "QL4"
				if row.removed {
					rule = "QL25"
				}
				assertFailure(t, 2, err, 2, rule, row.cause)
			}
		})
	}
}
