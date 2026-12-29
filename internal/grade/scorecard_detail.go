package grade

import (
	"fmt"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
)

const directNetworkAction = "`pql` verifies TLS against the system's roots only and dials the origin directly, so live grading is not available behind a mandatory proxy, or an inspecting proxy whose root the operating system does not trust; grade from a network that reaches the origin directly."

// hintContradictionAction names QL66's two causes of a contradicted hint.
const hintContradictionAction = "A tool's hint says something else than the subject file. Correct the server's `readOnlyHint` or `destructiveHint`; or, if the tool only reads and the file declares it a writer to keep it from running, declare `must_not_run` instead."

// addScorecardDetails retains observations outside the stored document and
// judge input. It explains a decision already made by the predicate layer.
func addScorecardDetails(display record.EvidenceCopy, checks []collect.Check, masker *record.Masker) {
	for _, ch := range checks {
		if ch.Result.Outcome == "not_held" && ch.Result.FailureKind == "crashed" {
			value := display[ch.Plan.ID]
			for _, inv := range append(append([]observe.Invocation{}, ch.Captures...), ch.Invocations...) {
				if inv.Run.End.Signal != 0 && !inv.Run.End.EngineKilled {
					value.Scorecard = append(value.Scorecard, scorecardRunEnd(inv.Run))
				}
			}
			display[ch.Plan.ID] = value
		}
		if !ch.Plan.Mode.IsLive() {
			continue
		}
		detail := []string{}
		switch ch.Result.Cause {
		case "scan_bound":
			if ch.KeyLeak != nil {
				for _, line := range ch.KeyLeak.ScanDetails {
					detail = append(detail, "leak scan: "+line)
				}
			}
		case "remote_failed":
			for _, inv := range ch.Invocations {
				if inv.Run.Live == nil {
					continue
				}
				for _, x := range inv.Run.Live.Exchanges {
					if x.Class == "remote-failed" && x.Status == 0 && x.Closed == "failed" {
						if strings.HasPrefix(x.TransportCause, "dial ") || strings.HasPrefix(x.TransportCause, "x509:") || strings.HasPrefix(x.TransportCause, "tls:") || strings.HasPrefix(x.TransportCause, "remote error: tls:") {
							detail = append(detail, directNetworkAction)
						}
						if x.TransportCause != "" {
							detail = append(detail, "transport: "+x.TransportCause)
						}
						break
					}
				}
				if len(detail) > 0 {
					break
				}
			}
		case "sync_ended":
			runs := append(append([]observe.Invocation{}, ch.Captures...), ch.Invocations...)
			for _, inv := range runs {
				if inv.Key["family"] == "sync" && inv.Key["probe"] == "run" {
					detail = append(detail, "sync ended: "+scorecardRunEnd(inv.Run))
					break
				}
			}
		case "runs_not_comparable":
			if ch.Result.ComparisonDetail != "" {
				detail = append(detail, ch.Result.ComparisonDetail)
			}
			for i, inv := range ch.Invocations {
				detail = append(detail, fmt.Sprintf("run %d: %s", i+1, scorecardRunEnd(inv.Run)))
				answered := 0
				if inv.Run.Live != nil {
					for _, x := range inv.Run.Live.Exchanges {
						if x.Class == "answered" && len(x.ResponseBody) > 0 {
							answered++
						}
					}
				}
				detail = append(detail, fmt.Sprintf("run %d: answered exchanges with a body=%d", i+1, answered))
			}
		}
		if ch.Plan.Preimage["family"] == "mcp" && ch.Plan.Preimage["probe"] == "hints" && ch.Result.Outcome == "not_held" {
			detail = append(detail, "next action: "+hintContradictionAction)
		}
		value := display[ch.Plan.ID]
		for _, line := range detail {
			value.Scorecard = append(value.Scorecard, masker.Mask(line))
		}
		display[ch.Plan.ID] = value
	}
}

func scorecardRunEnd(r observe.Run) string {
	if r.CopyChanged {
		return "executable copy changed"
	}
	if r.Live != nil && r.Live.CouldNotStart {
		return "could not start"
	}
	if r.Live != nil && r.Live.Timing.AtCeiling {
		return "engine stopped the run at its ceiling"
	}
	if r.Live != nil && r.Live.Timing.OverBudget {
		return "engine stopped the run at its budget"
	}
	if r.End.SignalName != "" {
		return "signal " + r.End.SignalName
	}
	if r.End.Signal != 0 {
		return fmt.Sprintf("signal %d", r.End.Signal)
	}
	if r.End.EngineKilled {
		return "engine killed the run"
	}
	return fmt.Sprintf("exit code %d", r.End.Code)
}
