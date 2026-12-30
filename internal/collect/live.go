package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strconv"
)

// CollectLive uses the same discovery, probe and runbook sequence as offline
// collection, with per-invocation inputs and final exchange facts supplied by
// the live source. Sources retain ownership of process and relay lifetimes.
func CollectLive(p plan.Plan, source observe.LiveSource, options ...Options) ([]Check, error) {
	for _, ch := range p.Checks {
		if !ch.Mode.IsLive() {
			return nil, &plan.Fault{Rule: "QL7", Cause: "offline check in live collection"}
		}
	}
	return Collect(p, &liveSource{source: source}, options...)
}

type liveSource struct{ source observe.LiveSource }

func (s *liveSource) Controls() (observe.Controls, error) { return s.source.Controls() }
func (s *liveSource) BeforeHome() error {
	if guard, ok := s.source.(interface{ BeforeHome() error }); ok {
		return guard.BeforeHome()
	}
	return nil
}
func (s *liveSource) Observe(key observe.Key, spec observe.Spec) (observe.Run, error) {
	in := observe.LiveInput{Credentials: "none"}
	if spec.NeedsCredential {
		in.Credentials = "supplied"
	}
	if key["family"] == "error_path" {
		arm, ok := key["probe"].(string)
		if !ok {
			return observe.Run{}, &plan.Fault{Rule: "QL49", Cause: "error-path invocation lacks arm"}
		}
		in.Stimulus = arm
		switch in.Stimulus {
		case "key_unset":
			in.Credentials = "none"
		case "canary_bad_key", "closed_port":
			if spec.NeedsCredential {
				in.Credentials = "canary"
			}
		}
	}
	if key["family"] == "source_label" && key["probe"] == "store" {
		in.Stimulus = "closed_port"
		if spec.NeedsCredential {
			in.Credentials = "canary"
		}
	}
	if key["family"] == "discovery" {
		in.Credentials = "none"
		in.Stimulus = "refuse"
	}
	if key["computation"] != nil {
		in.Credentials = "none"
	}
	run, err := s.source.Invoke(key, spec, in)
	if err != nil {
		return observe.Run{}, err
	}
	if scanner, ok := s.source.(interface {
		CaptureKeyLeakInvocation(observe.Key, observe.Spec, observe.LiveInput, observe.Run)
	}); ok && key["kind"] != "enumeration" {
		scanner.CaptureKeyLeakInvocation(key, spec, in, run)
	}
	if !run.CopyChanged && !run.HomeUnavailable && run.Live == nil {
		return observe.Run{}, &plan.Fault{Rule: "QL8", Cause: "live source omitted final facts"}
	}
	return run, nil
}

func liveHome(ch plan.Check, key observe.Key) string {
	if key["computation"] != nil {
		return "scratch"
	}
	if key["runbook"] != nil {
		return "runbook"
	}
	if ch.Preimage["family"] == "discovery" {
		return "empty"
	}
	return "seed"
}

// QL43 orders decisions independently of serving. QS5 still leaves placeholder
// invocations unrun; QD4 and copy changes do not suppress a source observation.
func mayInvoke(ch plan.Check, c observe.Controls, e decide.Evidence) bool {
	r := decide.BeforeInvocationsWithEvidence(ch, c, e)
	if ch.Mode.IsLive() {
		return r.Level != 2
	}
	return r.Level == 0
}

func (s *liveSource) RecordingBound() bool {
	if bound, ok := s.source.(interface{ RecordingBound() bool }); ok {
		return bound.RecordingBound()
	}
	return false
}

// KeyLeakEvidence is read once, after every subject invocation and runbook.
func (s *liveSource) KeyLeakEvidence() (observe.KeyLeakFacts, error) {
	if source, ok := s.source.(interface {
		KeyLeakEvidence() (observe.KeyLeakFacts, error)
	}); ok {
		return source.KeyLeakEvidence()
	}
	return observe.KeyLeakFacts{}, nil
}

func (s *liveSource) CloseMCP() error {
	if c, ok := s.source.(interface{ CloseMCP() error }); ok {
		return c.CloseMCP()
	}
	return nil
}

// Tool-call keys name their server start and tool position, rather than a
// step. Recover the declared name for steps outside the requested scope.
func authoredToolStep(subject, key plan.Object) (string, string) {
	book := homeText(discoveryObject(key["start"])["runbook"])
	for _, value := range discoveryArray(discoveryObject(subject["live"])["runbooks"]) {
		declaration := discoveryObject(value)
		if declaration["name"] != book {
			continue
		}
		position := 0
		for _, value := range discoveryArray(declaration["steps"]) {
			step := discoveryObject(value)
			if discoveryObject(step["call"])["tool"] == nil {
				continue
			}
			position++
			if strictjson.EqualJSON(key["position"], strictjson.Number(strconv.Itoa(position))) {
				return book, homeText(step["name"])
			}
		}
	}
	panic("QA7: authored tool step missing from declaration")
}
