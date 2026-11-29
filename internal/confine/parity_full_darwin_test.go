//go:build darwin && necessity_test && macos_evidence

package confine_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"golang.org/x/sys/unix"
)

type parityReplaySession struct {
	grade   parityGrade
	decoys  *parityDecoys
	record  parityRecord
	capture *parityCapture
	options collect.Options
	counter *parityCountingSource
}

func paritySession(t *testing.T, launcher, program, victim string, p plan.Plan, record parityRecord) parityReplaySession {
	t.Helper()
	parityPrepareComputations(t, p)
	g := parityNewGradePlan(t, launcher, program, p)
	seed := []byte("synthetic_decoy\n")
	for _, entry := range p.Checks[0].Seed {
		if entry.Path == "data.json" {
			seed = parityRead(t, filepath.Join(p.SubjectDirectory, "seed", entry.Path))
		}
	}
	d := parityNewDecoys(t, parityUnionDecoys(t, record), seed)
	files := d.peerFiles(t, victim)
	counter := &parityCountingSource{source: g.source}
	capture := &parityCapture{source: counter, maskValues: parityEnvironmentValues(p)}
	index := parityRecordIndex(record)
	// Compare missing replacements as mismatches alongside the recorded leak scan.
	capture.expectedLeaks = nil
	capture.before = func(k observe.Key, s observe.Spec) error {
		if run, ok := index[parityJSON(k)]; ok {
			d.names = parityDecoyNames(t, run)
		} else {
			d.names = nil
		}

		return d.before(k, s)
	}
	options := collect.Options{RunDirectory: g.workspace.Path(), HomeFiles: files, AfterObserve: func(k observe.Key, spec observe.Spec, r observe.Run) error {
		if !spec.Control {
			capture.expectedLeaks = parityExpectedLeaks(t, record)
		}
		err := capture.afterObserve(k, spec, r)
		capture.expectedLeaks = nil
		return err
	}}
	return parityReplaySession{g, d, record, capture, options, counter}
}
func (s parityReplaySession) close(t *testing.T) {
	t.Helper()
	if err := s.decoys.close(); err != nil {
		t.Error(err)
	}
}
func (s parityReplaySession) expectedLeaks(t *testing.T) {
	s.capture.expectedLeaks = parityExpectedLeaks(t, s.record)
}
func parityContextGrades(t *testing.T, launcher, program, victim, form string, record parityRecord, contexts []parityServedContext, report *parityFormReport) {
	t.Helper()
	index := parityRecordIndex(record)
	for _, context := range contexts {
		if context.Case.Input.Form != form || len(context.Served) == 0 {
			continue
		}
		for repeat := range 5 {
			label := fmt.Sprintf("%s_grade_%d", context.Case.ID, repeat+1)
			t.Run(strings.ReplaceAll(label, "-", "_"), func(t *testing.T) {
				completed := false
				defer func() {
					if !completed {
						report.NotEvaluated = append(report.NotEvaluated, label)
					}
				}()
				s := paritySession(t, launcher, program, victim, context.Plan, record)
				defer s.close(t)
				checks, err := collect.Collect(s.grade.plan, s.capture, s.options)
				if err != nil {
					t.Error(err)
					return
				}
				var returned []observe.Invocation
				for _, ch := range checks {
					returned = append(returned, ch.Invocations...)
				}
				expected := map[string]map[string]any{}
				for _, key := range context.Served {
					id := parityJSON(key)
					want, ok := index[id]
					if !ok {
						t.Fatalf("served key missing recording: %s", id)
					}
					expected[id] = want
				}
				s.capture.compare(report, form, label, expected, s.capture.runs, false)
				report.compareFold(form, label, s.capture.runs, returned)
				report.Runs += s.counter.calls - len(s.capture.runs)
				completed = true
			})
		}
	}
}

type parityFullPositive struct {
	session parityReplaySession
	target  parityRecordedInvocation
	t       *testing.T
}

func (p parityFullPositive) Controls() (observe.Controls, error) {
	return p.session.grade.source.Controls()
}
func (p parityFullPositive) Observe(k observe.Key, s observe.Spec) (observe.Run, error) {
	if parityJSON(k) == parityJSON(p.target.Key) && !s.Control {
		p.session.decoys.names = parityDecoyNames(p.t, p.target.Confined[0])
		return (parityPositiveSource{p.session.grade, p.session.decoys, p.t}).Observe(k, s)
	}
	if !s.Control {
		if err := p.session.capture.before(k, s); err != nil {
			return observe.Run{}, err
		}
	}
	return p.session.grade.source.Observe(k, s)
}
func parityPositiveReplay(t *testing.T, launcher, program, victim string, p plan.Plan, record parityRecord, ch plan.Check, target parityRecordedInvocation) int {
	t.Helper()
	s := paritySession(t, launcher, program, victim, p, record)
	defer s.close(t)
	options := s.options
	options.AfterObserve = nil
	counter := &parityCountingSource{source: parityFullPositive{s, target, t}}
	runs, err := collect.Serve(p, counter, ch, parityPlanKey(target.Key), options)
	if err != nil {
		t.Fatal(err)
	}
	for _, inv := range runs {
		if parityJSON(inv.Key) == parityJSON(target.Key) {
			if err := parityControlTouched(target.Unconfined.Decoys, inv.Run.Details.Decoys); err != nil {
				t.Fatal(err)
			}
			return counter.calls
		}
	}
	t.Fatal("positive control target was not evaluated")
	return counter.calls
}
func parityTargetReplay(t *testing.T, launcher, program, victim, form string, p plan.Plan, record parityRecord, target parityRecordedInvocation, count int, compareDecoys bool, report *parityFormReport) {
	t.Helper()
	key := parityJSON(target.Key)
	label := fmt.Sprintf("target_%d", len(report.Invocations.Names))
	t.Run(label, func(t *testing.T) {
		completed := false
		defer func() {
			if !completed {
				report.NotEvaluated = append(report.NotEvaluated, label+":"+key)
			}
		}()
		replay, reason := parityReplayRunbook(p, record, target.Key)
		if reason != "" {
			report.NotEvaluated = append(report.NotEvaluated, label+":"+key+":"+reason)
			report.Unservable.Names = append(report.Unservable.Names, key+":"+reason)
			completed = true
			return
		}
		var ch plan.Check
		if reason == "" {
			ch, reason = parityReplayContext(t, replay, target.Key)
		}
		if reason == "" {
			if err := decide.MayServe(ch, parityPlanKey(target.Key), p.Scopes); err != nil {
				reason = err.Error()
			}
		}
		if reason != "" {
			report.Unservable.Names = append(report.Unservable.Names, key+":"+reason)
			completed = true
			return
		}
		s := paritySession(t, launcher, program, victim, replay, record)
		defer s.close(t)
		s.expectedLeaks(t)
		for repeat := range count {
			s.capture.runs = nil
			s.capture.replacementFailures = nil
			options := s.options
			if compareDecoys {
				options.AfterObserve = func(k observe.Key, spec observe.Spec, r observe.Run) error {
					if !spec.Control {
						facts, err := s.decoys.inspect(spec.HomePath)
						if err != nil {
							return err
						}
						s.capture.runs[len(s.capture.runs)-1].Run.Details.Decoys = facts
					}
					return s.capture.afterObserve(k, spec, r)
				}
			}
			runs, err := collect.Serve(replay, s.capture, ch, parityPlanKey(target.Key), options)
			if err != nil {
				t.Error(err)
				return
			}
			// Whole runbooks run, but only the requested target is compared.
			var actual []observe.Invocation
			for _, inv := range s.capture.runs {
				if parityJSON(inv.Key) == key {
					actual = append(actual, inv)
				} else {
					report.Runs++
				}
			}
			context := fmt.Sprintf("%s_repeat_%d", label, repeat+1)
			s.capture.compare(report, form, context, map[string]map[string]any{key: target.Confined[0]}, actual, compareDecoys)
			report.compareFold(form, context, s.capture.runs, runs)
			report.Runs += s.counter.calls - len(s.capture.runs)
			s.counter.calls = 0
		}
		s.close(t)
		completed = true
	})
}
func TestParityReplay(t *testing.T) {
	// QO3, QT5: starts-child and listens forms reach child-process and bind-or-listen ends against recordings; full served-context parity and targeted repeats report every mismatch and unevaluated run.
	formsEnv, reportPath := os.Getenv("PQL_PARITY_FORMS"), os.Getenv("PQL_PARITY_REPORT")
	if formsEnv == "" || reportPath == "" {
		t.Fatal("PQL_PARITY_FORMS and PQL_PARITY_REPORT are required")
	}
	root, launcher := evidenceLauncher(t)
	partition := parityDiscover(t, root)
	if err := parityCheckPartition(partition); err != nil {
		t.Fatal(err)
	}
	forms, err := parityForms(formsEnv, partition.Records)
	if err != nil {
		t.Fatal(err)
	}
	product, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		t.Fatal(err)
	}
	if product != "27.2" {
		t.Fatalf("parity requires macOS 27.2, got %s", product)
	}
	build, err := unix.Sysctl("kern.osversion")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("machine=%s (%s); expected total runtime 3–6 hours plus targeted repeats; forms execute serially", product, build)
	// Record Spotlight indexing status without changing it.
	status, err := os.StartProcess("/usr/bin/mdutil", []string{"/usr/bin/mdutil", "-s", "/private/tmp"}, &os.ProcAttr{Files: []*os.File{nil, os.Stdout, os.Stderr}})
	if err != nil {
		t.Fatal(err)
	}
	state, err := status.Wait()
	if err != nil || !state.Success() {
		t.Fatalf("Spotlight status not evaluated: %v %v", state, err)
	}
	victim := parityPhysical(t, evidenceProgram(t, `package main
import("fmt";"time")
func main(){fmt.Print("ready\n");time.Sleep(24*time.Hour)}`))
	start := time.Now().UTC()
	for _, form := range forms {
		t.Run(strings.ReplaceAll(form, "-", "_"), func(t *testing.T) {
			report := parityFormReport{Start: time.Now().UTC()}
			completed := false
			defer func() {
				if !completed {
					report.NotEvaluated = append(report.NotEvaluated, "form did not finish")
				}
				report.End = time.Now().UTC()
				slices.Sort(report.NotEvaluated)
				report.Invocations = parityNames(report.Invocations.Names)
				report.Extras = parityNames(report.Extras.Names)
				report.Unservable = parityNames(report.Unservable.Names)
				report.Unnamed = parityNames(report.Unnamed.Names)
				if err := parityMerge(reportPath, parityReport{Forms: map[string]parityFormReport{form: report}, Start: start, End: report.End}); err != nil {
					t.Error(err)
				}
				t.Logf("form=%s invocations=%d runs=%d elapsed=%s", form, report.Invocations.Count, report.Runs, report.End.Sub(report.Start))
				if len(report.Mismatches) > 0 || len(report.NotEvaluated) > 0 {
					t.Errorf("mismatches=%d not_evaluated=%d", len(report.Mismatches), len(report.NotEvaluated))
				}
			}()
			program, _ := formtest.Build(t, root, form)
			record := partition.Records[form]
			formControls := func() {
				start := report.Runs
				for _, target := range record.Invocations {
					if target.Unconfined == nil {
						continue
					}
					touched := false
					for _, d := range target.Unconfined.Decoys {
						touched = touched || d.Touched
					}
					if !touched {
						continue
					}
					p := parityLoadPlan(t, root, form)
					if i, ok := partition.Naming[parityID(form, target.Key)]; ok {
						p = partition.Contexts[i].Plan
					}
					ch, reason := parityReplayContext(t, p, target.Key)
					if reason != "" {
						t.Fatal(reason)
					}
					report.Runs += parityPositiveReplay(t, launcher, program, victim, p, record, ch, target)
				}
				report.category("form_positive_controls", start)
			}
			formControls()
			startRuns := report.Runs
			parityContextGrades(t, launcher, program, victim, form, record, partition.Contexts, &report)
			report.category("served_contexts_five", startRuns)
			canonical := parityLoadPlan(t, root, form)
			canonical = parityDestructivePlan(t, canonical)
			for _, target := range record.Invocations {
				id := parityID(form, target.Key)
				p := parityTargetPlan(t, partition, canonical, id)
				if !partition.Named[id] {
					report.Unnamed.Names = append(report.Unnamed.Names, parityJSON(target.Key))
				}
				startRuns := report.Runs
				if parityNeedsRepeats(t, target) {
					parityTargetReplay(t, launcher, program, victim, form, p, record, target, parityTargetRepeats(t, target), true, &report)
					report.category("targeted_twenty_five", startRuns)
				} else if !partition.Served[id] {
					parityTargetReplay(t, launcher, program, victim, form, p, record, target, parityTargetRepeats(t, target), false, &report)
					report.category("unserved_five", startRuns)
				}
			}
			formControls()
			replayed := map[string]bool{}
			for _, name := range report.Invocations.Names {
				replayed[name] = true
			}
			for _, target := range record.Invocations {
				id := parityJSON(target.Key)
				listed := false
				for _, name := range report.Unservable.Names {
					listed = listed || strings.HasPrefix(name, id+":")
				}
				if !replayed[id] && !listed {
					report.NotEvaluated = append(report.NotEvaluated, "unaccounted:"+id)
				}
			}
			completed = true
		})
	}
}
