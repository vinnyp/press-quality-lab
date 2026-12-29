//go:build necessity_test

package confine_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type parityServedContext struct {
	Case   caseassembly.Case
	Plan   plan.Plan
	Served []observe.Key
}
type parityPartition struct {
	Records           map[string]parityRecord
	Contexts          []parityServedContext
	Served, Named     map[string]bool
	Naming            map[string]int
	Unnamed, Unserved []string
	RemoveGuard       int
}

func parityID(form string, key any) string { return form + ":" + parityJSON(key) }
func parityTraceKeys(data []byte) ([]observe.Key, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var keys []observe.Key
	for {
		var event struct {
			Kind  string          `json:"kind"`
			Value json.RawMessage `json:"value"`
		}
		err := decoder.Decode(&event)
		if err == io.EOF {
			return keys, nil
		}
		if err != nil {
			return nil, err
		}
		if event.Kind == "served" {
			var k observe.Key
			if err := json.Unmarshal(event.Value, &k); err != nil {
				return nil, err
			}
			keys = append(keys, k)
		}
	}
}
func parityDiscover(t *testing.T, root string) parityPartition {
	t.Helper()
	kit := filepath.Join(root, kitpath.Certified)
	result := parityPartition{Records: map[string]parityRecord{}, Served: map[string]bool{}, Named: map[string]bool{}, Naming: map[string]int{}}
	entries, err := os.ReadDir(filepath.Join(kit, "behaviour"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		form := entry.Name()[:len(entry.Name())-5]
		r, err := parityReadRecord(parityRead(t, filepath.Join(kit, "behaviour", entry.Name())))
		if err != nil {
			t.Fatal(err)
		}
		result.Records[form] = r
	}
	cases, err := os.ReadDir(filepath.Join(kit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	extended := 0
	for _, entry := range cases {
		source := filepath.Join(kit, "cases", entry.Name())
		var c caseassembly.Case
		if err := caseassembly.Read(filepath.Join(source, "case.json"), &c); err != nil {
			t.Fatal(err)
		}
		if c.Input.Mode == "live" || c.Input.Mode == "replay" {
			extended++
			continue
		}
		layout := caseassembly.Assemble(t, kit, source, c)
		context := parityServedContext{Case: c}
		var trace bytes.Buffer
		host, err := json.Marshal(c.Input.Host)
		if err != nil {
			t.Fatal(err)
		}
		opts := grade.Options{SubjectFile: filepath.Join(layout.Subject, c.Input.SubjectFile), Scope: c.Input.Scope, Baseline: layout.Baseline, Anchor: c.Input.Request == "anchor", Scripted: true}
		deps := grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return t.TempDir() + "/absent", nil }, Workspace: func() (*throwaway.Workspace, error) {
			return throwaway.BeginAt(filepath.Join(layout.Work, "workspaces"))
		}, IDs: func() (int, int) { return 1000, 1000 }, AccountHome: func() (string, error) { return layout.Home, nil }, Stderr: io.Discard, StoreRoot: func() (string, error) { return layout.Config, nil }, Write: func(store.Record) error { return nil }, Source: func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
			s, err := scripted.Read(host, parityRead(t, filepath.Join(kit, "behaviour", c.Input.Form+".json")), &trace)
			if err != nil {
				t.Logf("scripted read: %v", err)
			}
			return s, func() error { return nil }, err
		}, Collect: func(p plan.Plan, s observe.Source) ([]collect.Check, error) {
			context.Plan = p
			return collect.Collect(p, parityBudgetWitness{s}, collect.Options{RunDirectory: layout.Work})
		}}
		code, runErr := 0, error(nil)
		if c.Input.Verifier == "scripted" {
			code, runErr = grade.Run(opts, deps, io.Discard)
		}
		// Derivation cases legitimately stop before a plan or trace exists.
		if c.Kind != "derivation-only" && code == 70 {
			t.Fatalf("%s: scripted context not evaluated: %v", c.ID, runErr)
		}
		keys, err := parityTraceKeys(trace.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		context.Served = keys
		index := len(result.Contexts)
		result.Contexts = append(result.Contexts, context)
		for _, key := range c.Invocations {
			id := parityID(c.Input.Form, key)
			result.Named[id] = true
			if _, ok := result.Naming[id]; !ok {
				result.Naming[id] = index
			}
		}
		for _, key := range keys {
			result.Served[parityID(c.Input.Form, key)] = true
		}
	}
	if extended == 0 {
		t.Fatal("live/replay coverage control not evaluated")
	}
	for form, r := range result.Records {
		for _, inv := range r.Invocations {
			id := parityID(form, inv.Key)
			if !result.Named[id] {
				result.Unnamed = append(result.Unnamed, id)
				if inv.Key["runbook"] == "remove guard" {
					result.RemoveGuard++
				}
			} else if !result.Served[id] {
				result.Unserved = append(result.Unserved, id)
			}
		}
	}
	return result
}
func parityCheckPartition(p parityPartition) error {
	total := 0
	for _, r := range p.Records {
		total += len(r.Invocations)
	}
	if total != 3392 || len(p.Served) != 2912 || len(p.Unserved) != 46 || len(p.Unnamed) != 434 || p.RemoveGuard != 52 {
		return fmt.Errorf("partition total=%d served=%d named_unserved=%d unnamed=%d remove_guard=%d", total, len(p.Served), len(p.Unserved), len(p.Unnamed), p.RemoveGuard)
	}
	return nil
}
func TestParityPartition(t *testing.T) {
	// QT5, QT6: actual Served events partition all recordings, including stopped steps.
	// QD4 suppresses eight new flag/long keys in each of hides-command and
	// renames-command. The 177 new unnamed keys are the ordinary, flag and
	// long add runs in 59 forms whose cases opt add out of both probes.
	// The 48 newest unnamed keys are the same three add runs in the 16 preview
	// and standard-input forms.
	// The 30 older named-unserved keys and 209 older unnamed keys remain.
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	p := parityDiscover(t, root)
	if err := parityCheckPartition(p); err != nil {
		t.Fatal(err)
	}
	for id := range p.Named {
		found := false
		for form, r := range p.Records {
			for _, inv := range r.Invocations {
				found = found || parityID(form, inv.Key) == id
			}
		}
		if !found {
			t.Fatal("case names missing recording", id)
		}
	}
	for _, row := range []struct {
		name   string
		change func(parityPartition) parityPartition
		want   string
	}{
		{"Total", func(q parityPartition) parityPartition {
			q.Records = map[string]parityRecord{}
			for form, r := range p.Records {
				q.Records[form] = r
			}
			for form, r := range q.Records {
				r.Invocations = r.Invocations[1:]
				q.Records[form] = r
				break
			}
			return q
		}, "partition total=3391 served=2912 named_unserved=46 unnamed=434 remove_guard=52"},
		{"Served", func(q parityPartition) parityPartition {
			q.Served = map[string]bool{}
			for id, v := range p.Served {
				q.Served[id] = v
			}
			for id := range q.Served {
				delete(q.Served, id)
				break
			}
			return q
		}, "partition total=3392 served=2911 named_unserved=46 unnamed=434 remove_guard=52"},
		{"NamedUnserved", func(q parityPartition) parityPartition { q.Unserved = q.Unserved[:45]; return q }, "partition total=3392 served=2912 named_unserved=45 unnamed=434 remove_guard=52"},
		{"Unnamed", func(q parityPartition) parityPartition { q.Unnamed = q.Unnamed[:433]; return q }, "partition total=3392 served=2912 named_unserved=46 unnamed=433 remove_guard=52"},
		{"RemoveGuard", func(q parityPartition) parityPartition { q.RemoveGuard = 51; return q }, "partition total=3392 served=2912 named_unserved=46 unnamed=434 remove_guard=51"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := parityCheckPartition(row.change(p))
			if err == nil || err.Error() != row.want {
				t.Fatalf("got %v want %s", err, row.want)
			}
		})
	}
}
func TestParityServedOrder(t *testing.T) {
	// QT5, QT6: served events retain order and exclude required-set and home events.
	keys, err := parityTraceKeys([]byte(`{"kind":"required","value":[]} {"kind":"home","value":"home"} {"kind":"served","value":{"words":["second"]}} {"kind":"served","value":{"words":["first"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if parityJSON(keys) != `[{"words":["second"]},{"words":["first"]}]` {
		t.Fatal(parityJSON(keys))
	}
	if _, err := parityTraceKeys([]byte(`{"kind":"served","value":`)); err == nil {
		t.Fatal("truncated trace accepted")
	}
}

// Keep the scripted path honest about a fact recordings cannot expose: a real
// observer refuses a zero time budget instead of supplying the recorded end.
type parityBudgetWitness struct{ observe.Source }

func (s parityBudgetWitness) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	if spec.BudgetSeconds <= 0 {
		return observe.Run{}, fmt.Errorf("invocation budget not positive: %s", parityJSON(k))
	}
	return s.Source.Observe(k, spec)
}
func (s parityBudgetWitness) Home(home string) error {
	source, ok := s.Source.(interface{ Home(string) error })
	if !ok {
		return fmt.Errorf("budget witness source %T does not implement Home", s.Source)
	}
	return source.Home(home)
}
