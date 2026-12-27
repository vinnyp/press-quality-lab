package grade

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// ReplaySet contains only validated facts; cmd owns recording reads and transport.
type ReplaySet struct {
	// Served returns nil when collection is unavailable, and a non-nil empty
	// slice when collection is available but no invocation served a response.
	Served           func() []decide.ReplayInvocation
	Digest, Unusable string
	Facts            strictjson.Object
	Outcomes         map[string]strictjson.Object
}

func replayDigest(set *ReplaySet) any {
	if set != nil && set.Digest != "" {
		return set.Digest
	}
	return nil
}

func replayBaseline(chosen strictjson.Object, set *ReplaySet, lookup func(string) (bool, error)) error {
	lane := store.BaselineLane(chosen)
	if !strings.HasPrefix(lane, "replay/") {
		return nil
	}
	digest := ""
	if set != nil {
		digest = set.Digest
	}
	removed := false
	if lane != "replay/"+digest {
		if lookup == nil {
			return failure(70, "QE16", "replay set lookup hook required")
		}
		var err error
		removed, err = lookup(strings.TrimPrefix(lane, "replay/"))
		if err != nil {
			return err
		}
	}
	err := store.ValidateReplayBaseline(chosen, digest, removed)
	var refusal *store.BaselineRefusal
	if errors.As(err, &refusal) {
		return failure(2, refusal.Rule, refusal.Cause)
	}
	return err
}

func replayRecordedBinaries(set *ReplaySet, in snapshot) bool {
	var mcp any
	if in.MCPExecutable != nil {
		mcp = in.MCPExecutable.Digest
	}
	return set != nil && set.Facts != nil && set.Facts["binary_digest"] == in.Binary.Digest && set.Facts["mcp_executable_digest"] == mcp
}

func replayDivergence(checks []collect.Check, set *ReplaySet, in snapshot) {
	if set == nil {
		return
	}
	same := replayRecordedBinaries(set, in)
	for i := range checks {
		ch := &checks[i]
		live, exists := set.Outcomes[ch.Plan.ID]
		judged := func(v any) bool { return v == "held" || v == "not_held" }
		if same && exists && judged(string(ch.Result.Outcome)) && live["outcome"] != string(ch.Result.Outcome) {
			ch.Result = decide.Result{Rows: ch.Result.Rows, Outcome: decide.NotObserved, Reason: "input_missing", Cause: "replay_diverged", Level: 26}
		}
	}
}

func replayLive(set *ReplaySet) strictjson.Object {
	statements := strictjson.Array{
		"This grade ran without filesystem confinement; the home was set by environment only.",
		"Requests bypassing the base URL were neither prevented nor observed.",
		"The engine supplied only canaries.",
		"Replay cannot prove the API's current behaviour, authentication with the real key, real rate limits, the remote effect of writes, bypass traffic, timing, or the effect of request headers, which matching does not compare.",
		"Playback serves response headers without Content-Encoding and with a recomputed Content-Length; headers outside the kept and always-masked lists have the value pqlheader.",
		"Replay cannot see requests holding masked values other than values the engine placed. A recording's digest proves integrity, not origin; synthetic facts guard against accident, not intent.",
		"A masked response can change a value's type, sign, size or order, and can change sorting, filtering, comparisons and dates. A red check that depends on a masked response body is marked; a live grade settles it.",
		"In recording version 1, a mask-broken JSON response makes dependent checks not observed unless the recorded binaries had the same result live. Earlier calls of the same server start are excluded from that guard unless explicitly compared or read; their red results are marked.",
		"The guard does not cover JSON lines, JSON under another content type, or masks cutting escapes or quoted member names. Mask text supplied by the API counts as a version 1 mask. Response-header masks are neither guarded nor marked.",
	}
	if set.Facts != nil {
		mcp := set.Facts["mcp_executable_digest"]
		if mcp == nil {
			mcp = "none"
		}
		digest := replayDigest(set)
		if digest == nil {
			digest = "none"
		}
		statements = append(statements, fmt.Sprintf("Recording date: %v; digest: %v; binary digest: %v; MCP executable digest: %v.", set.Facts["date"], digest, set.Facts["binary_digest"], mcp))
	}
	if set.Unusable != "" {
		statements = append(statements, "Recording set unusable: "+set.Unusable+".")
	}
	if set.Digest == "" {
		statements = append(statements, "This set has no verified digest; no baseline is selected automatically and nothing is anchored.")
	}
	return strictjson.Object{"grade_id": nil, "approval": nil, "causes": strictjson.Array{}, "statements": statements, "summary": strictjson.Object{
		"plan": nil, "recording_digest": replayDigest(set), "complete": set.Unusable == "",
		"families": strictjson.Array{}, "behaviours": strictjson.Array{}, "exchanges": strictjson.Array{}, "refusals": strictjson.Array{},
		"authored": strictjson.Object{"judged": strictjson.Number("0"), "not_measured": strictjson.Number("0")}, "refusals_not_kept": strictjson.Number("0"), "cost_report": nil,
	}}
}

// replayFront shares the live preflight, private copies and real-home guard,
// without reading credentials, pricing a plan or consuming an approval.
func replayFront(d Dependencies, result *Result, w *throwaway.Workspace, in snapshot, set *ReplaySet, p plan.Plan, finish func([]collect.Check, observe.Controls) (int, error), run func(LiveHomeGuard, map[string]throwaway.LiveCopy) (int, error)) (int, error) {
	if d.LivePreflight == nil {
		return 70, failure(70, "QE16", "live relay preflight hook required")
	}
	_, changed, err := d.LivePreflight(w)
	if err != nil {
		return 70, err
	}
	copies := map[string]throwaway.LiveCopy{}
	if err := stageLiveInputs(w, in, copies); err != nil {
		return 70, err
	}
	if d.LiveGuard == nil {
		return 70, failure(70, "QE16", "live home guard hook required")
	}
	guard, err := d.LiveGuard(in.Subject)
	if err != nil {
		return 70, err
	}
	different, err := changed()
	if err != nil || different {
		return 70, failure(70, "QL29", "copy_changed")
	}

	if set.Unusable != "" {
		if _, err := io.WriteString(d.Stderr, Escape("Recording set unusable: "+set.Unusable+".")+"\n"); err != nil {
			return 70, err
		}
		result.Live = replayLive(set)
		checks := make([]collect.Check, 0, len(p.Checks))
		for _, ch := range p.Checks {
			if decide.IsExclusionGap(ch) {
				checks = append(checks, collect.Check{Plan: ch, Result: decide.Resolve(ch, observe.Controls{}, decide.Evidence{})})
				continue
			}
			checks = append(checks, collect.Check{Plan: ch, Result: decide.Result{Outcome: decide.NotObserved, Reason: "input_missing", Cause: "recording_unusable", Level: 3}})
		}
		if _, err := applyLiveHomeGuard(checks, guard, result.Live); err != nil {
			return 70, err
		}
		return finish(checks, observe.Controls{})
	}

	result.Live = replayLive(set)
	return run(guard, copies)
}
