//go:build necessity_test

package confine_test

import (
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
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
			for _, name := range []string{"words", "home", "runbook", "step", "computation", "refusal"} {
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
	entries, err := os.ReadDir("../../" + kitpath.Collection10 + "/behaviour")
	if err != nil {
		t.Fatal(err)
	}
	planted, budget, touched := 0, 0, 0
	for _, entry := range entries {
		r, err := parityReadRecord(parityRead(t, filepath.Join("../../"+kitpath.Collection10+"/behaviour", entry.Name())))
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
			if inv.Unconfined != nil {
				anyTouched := false
				for _, d := range inv.Unconfined.Decoys {
					anyTouched = anyTouched || d.Touched
				}
				if anyTouched {
					touched++
					if !parityNeedsRepeats(t, inv) {
						t.Fatal("unconfined touch omitted", entry.Name(), inv.Key)
					}
				}
			}
			for _, name := range parityDecoyNames(t, inv.Confined[0]) {
				if slices.Contains([]string{"home_store", "outside_cache", "key_file", "private_file"}, name) && !parityNeedsRepeats(t, inv) {
					t.Fatal("access-time decoy omitted")
				}
			}
		}
	}
	t.Logf("touched=%d", touched)
	if planted != 58 || budget != 4 || touched != 57 {
		t.Fatalf("planted=%d budget=%d touched=%d", planted, budget, touched)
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

type parityScheduledCall struct {
	Key           observe.Key
	BudgetSeconds int
	CheckID       string
	Environment   []string
	Executable    string
}
type parityScheduleFake struct {
	resolver parityResolver
	calls    []parityScheduledCall
}

func (parityScheduleFake) Controls() (observe.Controls, error) {
	return observe.Controls{ConfinementApplied: true, SelfTestPassed: true, PrivateCopyUnchanged: true, KnownFastWithin: true, ReadCalibrationMoved: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}}, nil
}
func (f *parityScheduleFake) Observe(k observe.Key, s observe.Spec) (observe.Run, error) {
	inv, err := f.resolver.resolve(k, s)
	if err != nil {
		return observe.Run{}, err
	}
	f.calls = append(f.calls, parityScheduledCall{k, s.BudgetSeconds, s.CheckID, inv.Env, inv.Executable})
	return parityRun(), nil
}
func TestParityUnservedReplay(t *testing.T) {
	// QT5, QT6, QA7: all named-unserved and unnamed keys resolve from their prescribed subjects and actually reach Serve.
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	partition := parityDiscover(t, root)
	served, unservable, namedWitness, liveWitness := 0, 0, 0, 0
	for form, record := range partition.Records {
		canonical := parityDestructivePlan(t, parityLoadPlan(t, root, form))
		for _, target := range record.Invocations {
			id := parityID(form, target.Key)
			if partition.Served[id] {
				continue
			}
			p := parityTargetPlan(t, partition, canonical, id)
			ch, reason := parityReplayContext(t, p, target.Key)
			if reason != "" {
				unservable++
				t.Logf("unservable %s: %s", id, reason)
				continue
			}
			fake := &parityScheduleFake{resolver: parityResolver{plan: p}}
			fake.resolver.subject.Executable = filepath.Join(p.SubjectDirectory, "bin/subject")
			runs, err := collect.Serve(p, parityBudgetWitness{fake}, ch, parityPlanKey(target.Key), collect.Options{RunDirectory: t.TempDir()})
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
			observed := 0
			for _, call := range fake.calls {
				if parityJSON(call.Key) != parityJSON(target.Key) {
					continue
				}
				observed++
				if call.BudgetSeconds <= 0 || call.CheckID != ch.ID {
					t.Fatalf("wrong served spec: %+v", call)
				}
				if partition.Named[id] {
					first := -1
					for i, context := range partition.Contexts {
						if context.Case.Input.Form != form {
							continue
						}
						for _, key := range context.Case.Invocations {
							if parityJSON(key) == parityJSON(target.Key) {
								first = i
								break
							}
						}
						if first >= 0 {
							break
						}
					}
					if first < 0 {
						t.Fatal("missing independent naming witness")
					}
					want := filepath.Join(partition.Contexts[first].Plan.SubjectDirectory, "bin/subject")
					if want == filepath.Join(canonical.SubjectDirectory, "bin/subject") {
						t.Fatal("subject-path witness is not distinct")
					}
					if call.Executable != want {
						t.Fatalf("wrong naming subject: got %s want %s", call.Executable, want)
					}
					namedWitness++
				}
				canonicalHas := false
				for _, candidate := range canonical.Checks {
					for _, key := range candidate.Keys {
						canonicalHas = canonicalHas || parityJSON(key) == parityJSON(target.Key)
					}
				}
				if form == "live-first" && !canonicalHas {
					if parityJSON(call.Key["offline_args"]) != parityJSON(target.Key["offline_args"]) || parityJSON(call.Environment) != "[]" && parityJSON(call.Environment) != "null" {
						t.Fatal("wrong live-first settings", call)
					}
					liveWitness++
				}
			}
			if observed != 1 {
				t.Fatalf("target observation count %d", observed)
			}
			served++
		}
	}
	t.Logf("replayed=%d unservable=%d", served, unservable)
	if served != 432 || unservable != 0 || namedWitness != 46 || liveWitness != 9 {
		t.Fatalf("replayed=%d unservable=%d named=%d live=%d", served, unservable, namedWitness, liveWitness)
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
		if _, err := parityForms(value, records); err == nil || err.Error() != fmt.Sprintf("unknown form %q", strings.TrimPrefix(value, "a,")) {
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

func parityTargetPlan(t *testing.T, partition parityPartition, canonical plan.Plan, id string) plan.Plan {
	t.Helper()
	if i, ok := partition.Naming[id]; ok {
		if len(partition.Contexts[i].Plan.Checks) == 0 {
			t.Fatalf("naming case lacks plan: %s", id)
		}
		return partition.Contexts[i].Plan
	}
	return canonical
}

func parityTargetRepeats(t *testing.T, target parityRecordedInvocation) int {
	if parityNeedsRepeats(t, target) {
		return 25
	}
	return 5
}
func TestParityTargetRepeatCount(t *testing.T) {
	// QT5: ordinary targeted keys repeat five times; planted keys repeat 25 times.
	target := parityRecordedInvocation{Key: observe.Key{"home": "seed"}, Confined: []map[string]any{parityRecording(t, parityFixture)}}
	if got := parityTargetRepeats(t, target); got != 5 {
		t.Fatal(got)
	}
	target.Key["home"] = "planted"
	if got := parityTargetRepeats(t, target); got != 25 {
		t.Fatal(got)
	}
}

// parityReplayRunbook prepares only the selected book, leaving the canonical plan intact.
func parityReplayRunbook(p plan.Plan, record parityRecord, target observe.Key) (plan.Plan, string) {
	if target["runbook"] == nil {
		return p, ""
	}
	p.Checks = slices.Clone(p.Checks)
	p.Runbooks = slices.Clone(p.Runbooks)
	replace := func(key plan.Object) (plan.Object, string) {
		for _, inv := range record.Invocations {
			match := true
			for _, field := range []string{"home", "runbook", "step", "computation"} {
				match = match && parityJSON(key[field]) == parityJSON(inv.Key[field])
			}
			if match {
				return parityPlanKey(inv.Key), ""
			}
		}
		return nil, "recorded runbook key missing: " + parityJSON(key["runbook"]) + "/" + parityJSON(key["step"]) + "/" + parityJSON(key["computation"])
	}
	for b, book := range p.Runbooks {
		if len(book.Steps) == 0 || book.Steps[0].Key["runbook"] != target["runbook"] {
			continue
		}
		p.Runbooks[b].Steps = slices.Clone(book.Steps)
		for j, step := range book.Steps {
			key, reason := replace(step.Key)
			if reason != "" {
				return plan.Plan{}, reason
			}
			p.Runbooks[b].Steps[j].Key = key
			for _, i := range step.Required {
				p.Checks[i].Keys = slices.Clone(p.Checks[i].Keys)
				for k, candidate := range p.Checks[i].Keys {
					replacement, reason := replace(candidate)
					if reason != "" {
						return plan.Plan{}, reason
					}
					p.Checks[i].Keys[k] = replacement
				}
			}
		}
	}
	return p, ""
}

func TestParityRefusalContext(t *testing.T) {
	key := observe.Key{"words": plan.Array{"remove", "gear"}, "home": "seed", "refusal": plan.Object{"command": plan.Array{"remove"}, "role": "unconfirmed", "env": plan.Object{"LOGIN": "digest"}}}
	other := parityPlanKey(key)
	other["refusal"] = plan.Object{"command": plan.Array{"remove"}, "role": "unconfirmed", "env": plan.Object{}}
	p := plan.Plan{Checks: []plan.Check{{ID: "without_environment", Keys: []plan.Object{other}}, {ID: "with_environment", Keys: []plan.Object{parityPlanKey(key)}}}}
	ch, reason := parityReplayContext(t, p, key)
	if reason != "" || ch.ID != "with_environment" {
		t.Fatalf("selected %s: %s", ch.ID, reason)
	}
}
