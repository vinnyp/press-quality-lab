package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type refusalReplacementSource struct {
	observe.Source
	role, victim string
	runs         map[string]observe.Run
	swapped      bool
}

func (s *refusalReplacementSource) Observe(key observe.Key, spec observe.Spec) (observe.Run, error) {
	if s.role == "unconfirmed_before" && !s.swapped && liveObject(key["refusal"])["role"] == "unconfirmed" {
		if err := os.Rename(spec.HomePath, spec.HomePath+"-original"); err != nil {
			return observe.Run{}, err
		}
		if err := os.Symlink(s.victim, spec.HomePath); err != nil {
			return observe.Run{}, err
		}
		s.swapped = true
	}
	run, err := s.Source.Observe(key, spec)
	if s.runs == nil {
		s.runs = map[string]observe.Run{}
	}
	if role := liveString(liveObject(key["refusal"])["role"]); role != "" {
		s.runs[role] = run
	}
	if err != nil {
		return run, err
	}
	if !s.swapped && liveObject(key["refusal"])["role"] == s.role {
		if err := os.Rename(spec.HomePath, spec.HomePath+"-original"); err != nil {
			return run, err
		}
		if err := os.Symlink(s.victim, spec.HomePath); err != nil {
			return run, err
		}
		s.swapped = true
	}
	return run, nil
}

func TestWholeGradeRefusalReplacedReadBackHome(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("released source refuses root")
	}
	for _, role := range []string{"unconfirmed", "confirmed", "read_last", "unconfirmed_before"} {
		t.Run(role, func(t *testing.T) {
			var baseline map[string]any
			for _, replace := range []bool{false, true} {
				script := "case \"$*\" in *--help*) printf 'Commands:\\n  run  run\\n  list  list\\n'; exit 0;; esac\ncase \"$1\" in list) cat \"$HOME/data\" 2>/dev/null; exit 0;; run) case \"$*\" in *--yes*) rm -f \"$HOME/data\"; exit 0;; *--*) exit 2;; esac; printf changed > \"$HOME/data\"; printf confirmation_required >&2; exit 2;; esac\nprintf value"
				source, _, _ := offlineTestSource(t, script, "")
				dir := filepath.Dir(source.resolver.Subject.Executable)
				if err := os.Mkdir(filepath.Join(dir, "seed"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "seed", "data"), []byte("synthetic seed"), 0600); err != nil {
					t.Fatal(err)
				}
				sub := reviewSubject(t)
				sub["seed"], sub["store"] = "seed", "data"
				homeTestValue[plan.Object](t, sub["facts"])["has_destructive_ops"] = true
				homeTestValue[plan.Object](t, sub["facts"])["store_backed"] = true
				command := reviewCommand("run", false)
				command["class"], command["writes"] = "destructive", true
				command["refusal"] = plan.Object{"args": plan.Array{}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirmation_required", "read_back": plan.Object{"words": plan.Array{"list"}, "args": plan.Array{}}}
				sub["commands"], sub["declared_count"], sub["runbooks"] = plan.Array{command, reviewCommand("list", false)}, strictjson.Number("2"), plan.Array{}
				victim := t.TempDir()
				if err := os.WriteFile(filepath.Join(victim, "kept"), []byte("victim"), 0751); err != nil {
					t.Fatal(err)
				}
				replacement := &refusalReplacementSource{role: role, victim: victim}
				wrap := func(s observe.Source) observe.Source {
					if !replace {
						return s
					}
					replacement.Source = s
					return replacement
				}
				own := ""
				outcome := ""
				reason := ""
				cause := ""
				code, saved, err := reviewOfflineUsing(t, source, sub, t.TempDir(), t.TempDir(), wrap, func(checks []collect.Check) {
					for _, ch := range checks {
						if ch.Plan.Preimage["probe"] == "refusal" {
							own = ch.Plan.ID
							outcome = string(ch.Result.Outcome)
							reason = string(ch.Result.Reason)
							cause = ch.Result.Cause
						}
					}
				})
				if err != nil || code == 70 || code == 2 {
					t.Fatalf("grade: %d %v", code, err)
				}
				evidence := map[string]any{}
				for _, v := range liveArray(liveObject(saved.JudgeInput)["evidence"]) {
					row := liveObject(v)
					evidence[liveString(row["check_id"])] = row
				}
				if !replace {
					baseline = evidence
					continue
				}
				readRole := map[string]string{"unconfirmed": "read_refused", "confirmed": "read_confirmed", "read_last": "read_repeat", "unconfirmed_before": "unconfirmed"}[role]
				if read, ok := replacement.runs[readRole]; !ok || !read.HomeUnavailable {
					t.Fatalf("check %s: %s did not retain the unavailable-home marker", own, readRole)
				}
				if !replacement.swapped || own == "" {
					t.Fatal("refusal call not reached")
				}
				// QP21 rows 4 and 9: unavailable read-backs cannot establish deletion.
				wantReason, wantCause := "precondition_unmet", "read_back_unusable"
				if role == "unconfirmed_before" {
					wantReason, wantCause = "harness_fault", "home_not_inspected"
				}
				if role == "confirmed" {
					wantReason, wantCause = "", ""
				} // row 4 already found the unconfirmed deletion.
				wantOutcome := "not_observed"
				if role == "confirmed" {
					wantOutcome = "not_held"
				}
				if outcome != wantOutcome || reason != wantReason || cause != wantCause {
					t.Fatalf("check %s: reason=%s cause=%s", own, reason, cause)
				}
				if len(baseline) == 0 || len(baseline) != len(evidence) {
					t.Fatalf("check population changed: %d -> %d", len(baseline), len(evidence))
				}
				if evidence[own] == nil {
					t.Fatalf("missing refusal check %s", own)
				}
				for id, before := range baseline {
					after, ok := evidence[id]
					if !ok {
						t.Fatalf("lost check %s", id)
					}
					if id != own && !reflect.DeepEqual(before, after) {
						t.Fatalf("unrelated check %s changed", id)
					}
				}
				entries, err := os.ReadDir(victim)
				if err != nil || len(entries) != 1 || entries[0].Name() != "kept" {
					t.Fatalf("victim listing %v %v", entries, err)
				}
				data, err := os.ReadFile(filepath.Join(victim, "kept"))
				if err != nil || string(data) != "victim" {
					t.Fatalf("victim bytes %q %v", data, err)
				}
				info, err := os.Stat(filepath.Join(victim, "kept"))
				if err != nil || info.Mode().Perm() != 0751 {
					t.Fatal("victim mode changed")
				}
			}
		})
	}
}
