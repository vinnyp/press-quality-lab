package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestPreviewControls(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(*observe.RefusalFacts)
		cause  string
	}{
		{"removed", func(f *observe.RefusalFacts) { f.ConfirmedHome.RemovedSeedPaths = []string{"data"} }, ""},
		{"kill_only", func(f *observe.RefusalFacts) { f.ConfirmedHome.RemovedSeedPaths = nil }, "removal_not_shown"},
		{"read_changed", func(f *observe.RefusalFacts) { f.ReadConfirmed.Run.Stdout = nil }, ""},
		{"changed_bytes_require_read", func(f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"data"}
			f.ConfirmedHome.RemovedSeedPaths = []string{"data"}
		}, "removal_not_shown"},
		{"changed_bytes_read", func(f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"data"}
			f.ReadConfirmed.Run.Stdout = nil
		}, ""},
		{"error_exit", func(f *observe.RefusalFacts) { f.Unconfirmed.Run.End.Code = 2 }, "preview_not_shown"},
		{"missing_text", func(f *observe.RefusalFacts) { f.Unconfirmed.Run.Stdout = nil }, "preview_not_shown"},
		{"empty_seed", func(f *observe.RefusalFacts) { f.SeedHasContent = false }, "removal_not_shown"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, f := refusalFixture()
			p := object(ch.Preimage["parameters"])
			delete(p, "text")
			p["preview"] = "confirmation required"
			f.Unconfirmed.Run.End.Code = 0
			row.change(f)
			got := refusal(ch, passing(), Evidence{Refusal: f})
			want := Outcome("held")
			if row.cause != "" {
				want = NotObserved
			}
			if got.Outcome != want || got.Cause != row.cause {
				t.Fatalf("got %+v; want %s %s", got, want, row.cause)
			}
		})
	}
}

func TestPreviewTablePrecedence(t *testing.T) {
	for _, row := range []struct {
		name    string
		change  func(*observe.RefusalFacts)
		outcome Outcome
		cause   string
	}{
		{"unconfirmed_removes", func(f *observe.RefusalFacts) {
			f.UnconfirmedHome.OtherPaths = []string{"data"}
			f.Unconfirmed.Run.End.Signal = 9
		}, "not_held", ""},
		{"confirmed_preview", func(f *observe.RefusalFacts) { f.Confirmed.Run.Stderr = []byte("confirmation required") }, NotObserved, "removal_not_shown"},
		{"flag_preview", func(f *observe.RefusalFacts) { f.Flag.Run.Stderr = []byte("confirmation required") }, NotObserved, "flag_control_inconclusive"},
		{"success_three_cut_stderr", func(f *observe.RefusalFacts) { f.Unconfirmed.Run.StderrCut = true }, NotObserved, "stream_cut"},
		{"success_three", func(f *observe.RefusalFacts) {}, "held", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, f := refusalFixture()
			p := object(ch.Preimage["parameters"])
			delete(p, "text")
			p["preview"] = "confirmation required"
			p["exit_codes"] = plan.Array{strictjson.Number("3")}
			f.Unconfirmed.Run.End.Code = 3
			f.ConfirmedHome.RemovedSeedPaths = []string{"data"}
			row.change(f)
			got := refusal(ch, passing(), Evidence{Refusal: f})
			if got.Outcome != row.outcome || got.Cause != row.cause {
				t.Fatalf("%+v", got)
			}
		})
	}
}
