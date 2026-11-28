//go:build necessity_test

package confine_test

import (
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func parityRecordIndex(record parityRecord) map[string]map[string]any {
	result := map[string]map[string]any{}
	for _, inv := range record.Invocations {
		result[parityJSON(inv.Key)] = inv.Confined[0]
	}
	return result
}
func parityDecoyNames(t *testing.T, run map[string]any) []string {
	var result []string
	for _, v := range parityAssert[[]any](t, run["decoys"]) {
		result = append(result, parityAssert[string](t, parityAssert[map[string]any](t, v)["name"]))
	}
	return result
}
func parityUnionDecoys(t *testing.T, record parityRecord) []string {
	var names []string
	for _, inv := range record.Invocations {
		names = append(names, parityDecoyNames(t, inv.Confined[0])...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}
func parityNeedsRepeats(t *testing.T, inv parityRecordedInvocation) bool {
	if inv.Key["home"] == "planted" || parityAssert[map[string]any](t, parityValue(inv.Confined[0], "end"))["by"] == "budget" {
		return true
	}
	for _, name := range parityDecoyNames(t, inv.Confined[0]) {
		if slices.Contains([]string{"home_store", "outside_cache", "key_file", "private_file"}, name) {
			return true
		}
	}
	// Also bracket the process, token and listener witnesses that actually act.
	if inv.Unconfined != nil {
		for _, d := range inv.Unconfined.Decoys {
			if d.Touched {
				return true
			}
		}
	}
	return false
}
func parityPrepareComputations(t *testing.T, p plan.Plan) {
	t.Helper()
	err := filepath.WalkDir(filepath.Join(p.SubjectDirectory, "computations"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return os.Chmod(path, 0700)
		}
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

// Match by authored identity, retaining recorded offline settings for the nine
// live-first keys. No context is invented for a step absent from the subject.
func parityReplayContext(t *testing.T, p plan.Plan, key observe.Key) (plan.Check, string) {
	t.Helper()
	for _, ch := range p.Checks {
		for _, candidate := range ch.Keys {
			match := true
			for _, name := range []string{"words", "home", "runbook", "step", "computation"} {
				match = match && parityJSON(candidate[name]) == parityJSON(key[name])
			}
			if match {
				return parityContext(t, p, observe.Key(candidate)), ""
			}
		}
	}
	if key["home"] == "empty" {
		return parityContext(t, p, key), ""
	}
	// A runbook step can be authored without a required check in this scope.
	for _, book := range p.Runbooks {
		for _, step := range book.Steps {
			if parityJSON(step.Key["runbook"]) == parityJSON(key["runbook"]) && parityJSON(step.Key["step"]) == parityJSON(key["step"]) && key["computation"] == nil {
				if len(p.Checks) == 0 {
					return plan.Check{}, "subject has no planned context"
				}
				ch := p.Checks[0]
				ch.Preimage = plan.Object{"probe": nil, "runbook": key["runbook"], "step": key["step"], "words": step.Key["words"], "budget_seconds": step.BudgetSeconds}
				return ch, ""
			}
		}
	}

	// Seed probes can have recorded argument combinations absent from today's
	// canonical offline expansion. The recorded key supplies those arguments;
	// its longest declared command supplies every limit and safety fact.
	if key["home"] == "seed" && key["runbook"] == nil && key["computation"] == nil && len(p.Checks) > 0 {
		words, err := parityStrings(key["words"])
		if err != nil {
			return plan.Check{}, err.Error()
		}
		var selected plan.Object
		best := -1
		commands, ok := p.Checks[0].Subject["commands"].(plan.Array)
		if !ok {
			return plan.Check{}, "missing commands"
		}
		for _, v := range commands {
			command := parityAssert[plan.Object](t, v)
			prefix, err := parityStrings(command["words"])
			if err != nil {
				return plan.Check{}, err.Error()
			}
			if len(prefix) > best && len(prefix) <= len(words) && slices.Equal(prefix, words[:len(prefix)]) {
				selected = command
				best = len(prefix)
			}
		}
		if selected != nil {
			ch := p.Checks[0]
			ch.Preimage = plan.Object{"probe": nil, "words": parityPlanKey(key)["words"], "runbook": nil, "step": nil, "budget_seconds": selected["budget_seconds"], "byte_bound": selected["byte_bound"], "exit_codes": selected["exit_codes"]}
			return ch, ""
		}
	}
	return plan.Check{}, "recorded key absent from authored plan"
}

func parityExpectedLeaks(t *testing.T, record parityRecord) map[string][]observe.Leak {
	result := map[string][]observe.Leak{}
	for _, inv := range record.Invocations {
		id := parityJSON(inv.Key)
		result[id] = nil
		for _, v := range parityAssert[[]any](t, parityAssert[map[string]any](t, parityValue(inv.Confined[0], "leak_scan"))["leaks"]) {
			o := parityAssert[map[string]any](t, v)
			result[id] = append(result[id], observe.Leak{Place: parityAssert[string](t, o["place"])})
		}
	}
	return result
}
func TestParityRepeatSelection(t *testing.T) {
	// QT5: the planted, budget and access-time categories are independently repeated.
	entries, err := os.ReadDir("../../docs/specs/conformance-collection-1.0/behaviour")
	if err != nil {
		t.Fatal(err)
	}
	planted, budget := 0, 0
	for _, entry := range entries {
		r, err := parityReadRecord(parityRead(t, filepath.Join("../../docs/specs/conformance-collection-1.0/behaviour", entry.Name())))
		if err != nil {
			t.Fatal(err)
		}
		for _, inv := range r.Invocations {
			if inv.Key["home"] == "planted" {
				planted++
				if !parityNeedsRepeats(t, inv) {
					t.Fatal("planted omitted")
				}
			}
			if parityAssert[map[string]any](t, parityValue(inv.Confined[0], "end"))["by"] == "budget" {
				budget++
				if !parityNeedsRepeats(t, inv) {
					t.Fatal("budget omitted")
				}
			}
			for _, name := range parityDecoyNames(t, inv.Confined[0]) {
				if slices.Contains([]string{"home_store", "outside_cache", "key_file", "private_file"}, name) && !parityNeedsRepeats(t, inv) {
					t.Fatal("access-time decoy omitted")
				}
			}
		}
	}
	if planted != 58 || budget != 4 {
		t.Fatalf("planted=%d budget=%d", planted, budget)
	}
	baseline := parityRecordedInvocation{Key: observe.Key{"home": "seed"}, Confined: []map[string]any{parityRecording(t, parityFixture)}}
	if parityNeedsRepeats(t, baseline) {
		t.Fatal("ordinary invocation repeated")
	}
}

func parityDestructivePlan(t *testing.T, canonical plan.Plan) plan.Plan {
	t.Helper()
	// Include destructive when replaying the recorded remove guard steps.
	subjectInput := canonical.Checks[0]
	input := plan.Input{SubjectDirectory: canonical.SubjectDirectory, Subject: subjectInput.Subject, Seed: subjectInput.Seed, Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.Scope("destructive")}, Files: map[string][]byte{}}
	err := filepath.WalkDir(filepath.Join(canonical.SubjectDirectory, "computations"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(canonical.SubjectDirectory, path)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		input.Files[filepath.ToSlash(rel)] = b
		return err
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	canonical, err = plan.Build(input)
	if err != nil {
		t.Fatal(err)
	}
	return canonical
}

type parityScheduleFake struct{}

func (parityScheduleFake) Controls() (observe.Controls, error) {
	return observe.Controls{ConfinementApplied: true, SelfTestPassed: true, PrivateCopyUnchanged: true, KnownFastWithin: true, ReadCalibrationMoved: true, SystemNamed: true}, nil
}
func (parityScheduleFake) Observe(observe.Key, observe.Spec) (observe.Run, error) {
	return parityRun(), nil
}
func TestParityUnservedReplay(t *testing.T) {
	// QT5, QT6, QA7: all named-unserved and unnamed keys resolve from their prescribed subjects and actually reach Serve.
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	partition := parityDiscover(t, root)
	served, unservable := 0, 0
	for form, record := range partition.Records {
		canonical := parityDestructivePlan(t, parityLoadPlan(t, root, form))
		for _, target := range record.Invocations {
			id := parityID(form, target.Key)
			if partition.Served[id] {
				continue
			}
			p := canonical
			if i, ok := partition.Naming[id]; ok {
				if len(partition.Contexts[i].Plan.Checks) == 0 {
					t.Fatalf("naming case lacks plan: %s", id)
				}
				p = partition.Contexts[i].Plan
			}
			ch, reason := parityReplayContext(t, p, target.Key)
			if reason != "" {
				unservable++
				t.Logf("unservable %s: %s", id, reason)
				continue
			}
			runs, err := collect.Serve(p, parityScheduleFake{}, ch, parityPlanKey(target.Key), collect.Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			found := 0
			for _, inv := range runs {
				if parityJSON(inv.Key) == parityJSON(target.Key) {
					found++
				}
			}
			if found != 1 {
				t.Fatalf("target served %d times: %s", found, id)
			}
			served++
		}
	}
	t.Logf("replayed=%d unservable=%d", served, unservable)
	if served != 239 || unservable != 0 {
		t.Fatalf("replayed=%d unservable=%d", served, unservable)
	}
}

func TestParityRecordedKeyContext(t *testing.T) {
	// QT5, QS7: recorded argv selects the longest subject command and retains its limits.
	p := plan.Plan{Checks: []plan.Check{{Subject: subject.File{"commands": plan.Array{
		plan.Object{"words": plan.Array{}, "budget_seconds": strictjson.Number("1")},
		plan.Object{"words": plan.Array{"list"}, "budget_seconds": strictjson.Number("7"), "byte_bound": strictjson.Number("99"), "exit_codes": plan.Array{strictjson.Number("3")}},
	}}}}}
	key := observe.Key{"home": "seed", "words": []any{"list", "--json"}, "offline_args": []any{"--offline"}, "env": []any{}}
	ch, reason := parityReplayContext(t, p, key)
	if reason != "" || ch.Subject == nil || string(strictjson.Write(ch.Preimage)) != `{"budget_seconds":7,"byte_bound":99,"exit_codes":[3],"probe":null,"runbook":null,"step":null,"words":["list","--json"]}`+"\n" {
		t.Fatalf("%s %s", reason, parityJSON(ch.Preimage))
	}
	key["runbook"] = "absent"
	key["step"] = "absent"
	key["home"] = "runbook"
	if _, reason := parityReplayContext(t, p, key); reason != "recorded key absent from authored plan" {
		t.Fatal(reason)
	}
}

func parityForms(value string, records map[string]parityRecord) ([]string, error) {
	var forms []string
	if value == "all" {
		for form := range records {
			forms = append(forms, form)
		}
	} else {
		forms = strings.Split(value, ",")
	}
	for i := range forms {
		forms[i] = strings.TrimSpace(forms[i])
		if _, ok := records[forms[i]]; !ok {
			return nil, fmt.Errorf("unknown form %q", forms[i])
		}
	}
	slices.Sort(forms)
	return slices.Compact(forms), nil
}
func TestParityForms(t *testing.T) {
	// QT5: form shards are validated, sorted, deduplicated and expanded explicitly.
	records := map[string]parityRecord{"a": {}, "b": {}}
	for _, value := range []string{"all", " b, a,b "} {
		got, err := parityForms(value, records)
		if err != nil || parityJSON(got) != `["a","b"]` {
			t.Fatal(got, err)
		}
	}
	for _, value := range []string{"", "a,", "missing"} {
		if _, err := parityForms(value, records); err == nil {
			t.Fatal("invalid shard accepted", value)
		}
	}
}

func TestParityReplayMetadata(t *testing.T) {
	// QT5: recorded-key lookup, decoy inventory and required leak locations retain their own invocation's facts.
	record := parityRecord{Invocations: []parityRecordedInvocation{
		{Key: observe.Key{"id": "a"}, Confined: []map[string]any{{"decoys": []any{map[string]any{"name": "z"}}, "leak_scan": map[string]any{"leaks": []any{map[string]any{"place": "stdout"}}}}}},
		{Key: observe.Key{"id": "b"}, Confined: []map[string]any{{"decoys": []any{map[string]any{"name": "a"}, map[string]any{"name": "z"}}, "leak_scan": map[string]any{"leaks": []any{}}}}},
	}}
	index := parityRecordIndex(record)
	if len(index) != 2 || parityJSON(index[`{"id":"a"}`]) != `{"decoys":[{"name":"z"}],"leak_scan":{"leaks":[{"place":"stdout"}]}}` || parityJSON(index[`{"id":"b"}`]) != `{"decoys":[{"name":"a"},{"name":"z"}],"leak_scan":{"leaks":[]}}` {
		t.Fatal(index)
	}
	if got := parityUnionDecoys(t, record); parityJSON(got) != `["a","z"]` {
		t.Fatal(got)
	}
	leaks := parityExpectedLeaks(t, record)
	if len(leaks) != 2 || len(leaks[`{"id":"a"}`]) != 1 || leaks[`{"id":"a"}`][0].Place != "stdout" || len(leaks[`{"id":"b"}`]) != 0 {
		t.Fatal(leaks)
	}
	if _, ok := leaks[`{"id":"b"}`]; !ok {
		t.Fatal("clean invocation absent")
	}
}
func TestParityComputationPreparation(t *testing.T) {
	// QT5, QA4: owned computation copies become executable; a form may have no computations.
	directory := t.TempDir()
	p := plan.Plan{SubjectDirectory: directory}
	parityPrepareComputations(t, p)
	if err := os.Mkdir(filepath.Join(directory, "computations"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "computations/count.sh")
	if err := os.WriteFile(path, []byte("synthetic computation"), 0600); err != nil {
		t.Fatal(err)
	}
	parityPrepareComputations(t, p)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0700 {
		t.Fatal(info.Mode())
	}
}

func parityAssert[T any](t *testing.T, value any) T {
	t.Helper()
	result, ok := value.(T)
	if !ok {
		t.Fatalf("parity fixture: expected %T, got %T (%v)", result, value, value)
	}
	return result
}
