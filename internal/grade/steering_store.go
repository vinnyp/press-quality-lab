package grade

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// SteeringSnapshot reads committed observations and the current discovery list.
// The caller holds the subject lock throughout planning and collection.
type SteeringSnapshot struct {
	Frozen     *store.FrozenList
	Prompts    []steering.Prompt
	Pools      []steering.Pool
	Forwarded  []string
	Sampling   any
	Framing    string
	NextLaunch uint64
}

func steeringStrings(v any) []string {
	out := []string{}
	a := subjectArray(v)
	for _, x := range a {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// ReadSteeringSnapshot computes conditions using the script's sampling value.
func ReadSteeringSnapshot(st *store.TrialStore, path string, s subject.File, sampling any, scope []string) (SteeringSnapshot, error) {
	out := SteeringSnapshot{Sampling: sampling, NextLaunch: 1}
	var err error
	out.Framing, err = steering.FramingDigest(steering.Texts(), steering.Profile())
	if err != nil {
		return out, err
	}
	f, err := st.ReadFrozen(path, 0)
	if err == nil {
		out.Frozen = &f
	} else if !errors.Is(err, os.ErrNotExist) {
		return out, err
	}
	section := subjectObject(s["steering"])
	if out.Frozen != nil {
		var served struct{ Tools []struct{ Name string } }
		if err = json.Unmarshal(f.Served, &served); err != nil {
			return out, err
		}
		names := []string{}
		for _, tool := range served.Tools {
			names = append(names, tool.Name)
		}
		out.Forwarded = steering.Forwarded(names, s, scope)
	}
	for _, v := range subjectArray(section["prompts"]) {
		p := subjectObject(v)
		count := 40
		if p["declared_count"] != nil {
			count, err = strconv.Atoi(fmt.Sprint(p["declared_count"]))
			if err != nil {
				return out, err
			}
		}
		prompt := steering.Prompt{Name: stringValue(p["name"]), Count: count}
		if out.Frozen != nil {
			prompt.Condition, err = (steering.Condition{Served: f.Digest, Forwarded: out.Forwarded, Model: stringValue(section["model"]), Sampling: sampling, Text: stringValue(p["text"]), Acceptable: steeringStrings(p["acceptable"]), Forbidden: steeringStrings(p["forbidden"]), Framing: out.Framing, DeclaredCount: count, Rulebook: "1.0", CollectorRevision: 1}).Digest()
			if err != nil {
				return out, err
			}
		}
		out.Prompts = append(out.Prompts, prompt)
	}
	sequence, err := st.ReadPools(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return out, err
	}
	for _, p := range sequence.Pools {
		out.Pools = append(out.Pools, steering.Pool{PoolKey: steering.PoolKey{CheckID: p.CheckID, Condition: p.Condition}, Sequence: int(p.Sequence)})
	}
	launches, err := st.Launches(path)
	if err != nil {
		return out, err
	}
	for _, l := range launches {
		out.NextLaunch = max(out.NextLaunch, l.Launch.Launch+1)
		o := l.Observation
		if o == nil {
			continue
		}
		index := -1
		for i, p := range out.Pools {
			if p.CheckID == o.CheckID && p.Condition == o.Condition {
				index = i
				break
			}
		}
		if index < 0 {
			return out, errors.New("observation has no pool sequence")
		}
		pool := &out.Pools[index]
		pool.DeclaredCount = int(o.DeclaredCount)
		pool.Observations = append(pool.Observations, SteeringObservation(*o, out.Framing))
	}
	return out, nil
}

// SteeringObservation adapts a committed store record without redeciding it.
func SteeringObservation(o store.ObservationRecord, framing string) steering.Observation {
	row := ""
	if o.ErroredRow != nil {
		row = *o.ErroredRow
	}
	var sampling any
	if len(o.Sampling) > 0 {
		sampling, _ = strictjson.Read(o.Sampling, strictjson.Bounds{Bytes: len(o.Sampling), Depth: 64, NumberChars: 128, ExponentDigits: 8}, nil)
	}
	cap := 0
	if o.Refusals != nil {
		cap = int(o.Refusals.Cap)
	}
	return steering.Observation{Trial: steering.Trial{Outcome: o.Outcome, End: o.End, ErroredRow: row, Tier: o.Tier}, Index: int(o.Index), Launch: int(o.Launch), PlanModel: o.PlanModel, Models: o.Models, Sampling: sampling, Framing: framing, SubjectDigest: o.SubjectDigest, CostCharged: o.CostCharged, Version: o.ClaudeCodeVersion, CapRefused: cap, Recovered: o.Recovered}
}

func (s SteeringSnapshot) planInput() (plan.SteeringPlanInput, error) {
	in := plan.SteeringPlanInput{Forwarded: s.Forwarded, Conditions: map[string]string{}, Pools: map[string][]steering.Trial{}}
	if s.Frozen != nil {
		in.Frozen = s.Frozen.Digest
	}
	for _, p := range s.Prompts {
		in.Conditions[p.Name] = p.Condition
		id, err := steering.PromptID(p.Name)
		if err != nil {
			return in, err
		}
		for _, pool := range s.Pools {
			if pool.CheckID == id && pool.Condition == p.Condition {
				for _, o := range pool.Observations {
					in.Pools[p.Name] = append(in.Pools[p.Name], o.Trial)
				}
			}
		}
	}
	return in, nil
}
