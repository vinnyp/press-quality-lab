package main

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// Which calls start, QO8: a required placeholder tail still starts its prefix,
// including steps whose (nonempty) check lists are outside the requested scope.
func TestPlaceholderPrefixCompleteGrade(t *testing.T) {
	for _, row := range []struct {
		name       string
		dimensions []string
	}{
		{"nonrequired", []string{"destructive-guard"}},
		{"required", []string{"execution"}},
		{"mixed", []string{"destructive-guard", "execution"}},
		{"first", nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			s, log := remoteStartSource(t, "leaf", 0, "Commands:\n  records  read\n  blocked  blocked\n")
			sub, rejection := subject.Parse([]byte(pipelineSubject))
			if rejection != nil {
				t.Fatal(rejection)
			}
			sub["binary"], sub["declared_count"] = "tool", strictjson.Number("2")
			ready := currentProbeCommand("records")
			blocked := currentProbeCommand("blocked")
			ready["writes"] = true
			for _, command := range []plan.Object{ready, blocked} {
				command["exit_codes"] = plan.Array{strictjson.Number("0")}
				command["byte_bound"] = strictjson.Number("4096")
			}
			blocked["writes"] = plan.Object{"placeholder": "Supply whether blocked changes its home so calls can be planned."}
			sub["commands"] = plan.Array{ready, blocked}
			steps := plan.Array{}
			want := []string{}
			for i, dim := range row.dimensions {
				name := []string{"prefix_one", "prefix_two"}[i]
				steps = append(steps, placeholderGradeStep(name, "records", dim))
				want = append(want, "records "+name)
			}
			steps = append(steps, placeholderGradeStep("blocked_step", "blocked", "execution"), placeholderGradeStep("later_step", "records", "execution"))
			sub["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": steps}}
			raw := strictjson.Write(sub)
			if _, rejection := subject.Parse(raw); rejection != nil {
				t.Fatal("invalid subject", rejection)
			}
			file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
			if err := os.WriteFile(file, raw, 0600); err != nil {
				t.Fatal(err)
			}
			var saved store.Record
			preimages := strictjson.Object{}
			var actual *offlineSource
			d := grade.Dependencies{
				OfflineApproval: func(grade.Planned) error { return nil }, IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard,
				ReadStoreRoot: func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil },
				Workspace:     func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "work")) },
				Source: func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
					source, err := newOfflineSource(p, w)
					actual = source
					return source, nil, err
				},
				Collect: func(p plan.Plan, source observe.Source) ([]collect.Check, error) {
					for _, ch := range p.Checks {
						preimages[ch.ID] = ch.Preimage
					}
					return collect.Collect(p, source, collect.Options{RunDirectory: actual.workspace.Path()})
				},
				Judge: judge.Judge, Write: func(r store.Record) error { saved = r; return nil },
			}
			code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}}, d, io.Discard)
			if err != nil || code != 4 || saved.JudgeInput == nil || saved.JudgeOutput == nil {
				t.Fatalf("grade code=%d err=%v record=%+v", code, err, saved)
			}
			rawLog, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, call := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
				if strings.Contains(call, "prefix_one") || strings.Contains(call, "prefix_two") || strings.Contains(call, "blocked_step") || strings.Contains(call, "later_step") {
					got = append(got, call)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("program received authored calls %q, want %q; all calls:\n%s", got, want, rawLog)
			}
			input := requireFixtureType[strictjson.Object](t, saved.JudgeInput)
			required := requireFixtureType[strictjson.Array](t, input["required"])

			found := map[string]string{}
			for _, v := range required {
				r := requireFixtureType[strictjson.Object](t, v)
				pre := requireFixtureType[strictjson.Object](t, preimages[requireFixtureType[string](t, r["id"])])
				if step, ok := pre["step"].(string); ok {
					found[step] = requireFixtureType[string](t, r["id"])
				}
			}
			for i, dim := range row.dimensions {
				name := []string{"prefix_one", "prefix_two"}[i]
				if (found[name] != "") != (dim == "execution") {
					t.Fatalf("required membership %s: %v", name, found)
				}
			}
			evidence := requireFixtureType[strictjson.Array](t, input["evidence"])
			tail := 0
			for _, v := range evidence {
				ev := requireFixtureType[strictjson.Object](t, v)
				id := ev["check_id"]
				if id == found["blocked_step"] || id == found["later_step"] {
					tail++
					if ev["outcome"] != "not_observed" || ev["reason"] != "placeholder_unfilled" {
						t.Fatal(ev)
					}
				}
			}
			if tail != 2 {
				t.Fatalf("tail evidence=%d, membership=%v", tail, found)
			}
			t.Logf("program received %d authored calls: %q", len(got), got)
		})
	}
}

func placeholderGradeStep(name, command, dimension string) plan.Object {
	return plan.Object{"name": name, "words": plan.Array{command, name}, "budget_seconds": strictjson.Number("2"), "checks": plan.Array{plan.Object{"dimension": dimension, "predicate": "stdout_equals", "path": nil, "precondition": nil, "exit_codes": nil, "expected": plan.Object{"literal": "value"}}}}
}
