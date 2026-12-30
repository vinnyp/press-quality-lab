package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QH25 and QP21: the subject itself destroys the home, with a directly
// seeded store so an inferred removal would falsely establish confirmation.
func TestClauseUnreadableHomeGrade(t *testing.T) {
	for _, role := range []string{"unconfirmed", "confirmed", "store"} {
		for _, replacement := range []string{"missing", "file", "link"} {
			t.Run(role+"/"+replacement, func(t *testing.T) {
				action := "mv \"$HOME\" \"$HOME-original\"; "
				switch replacement {
				case "file":
					action += "printf replacement > \"$HOME\"; "
				case "link":
					action += "ln -s \"$HOME-original\" \"$HOME\"; "
				}
				confirmed, unconfirmed, peek := "rm -f \"$HOME/data\"; ", "", ""
				switch role {
				case "confirmed":
					confirmed = action
				case "unconfirmed":
					unconfirmed = action
				case "store":
					peek = action
				}
				script := `case "$*" in *--help*) printf 'Commands:\n  run  run\n  peek  peek\n'; exit 0;; esac
case "$1" in
 run) case "$*" in *--yes*) ` + confirmed + `exit 0;; *--*) exit 2;; esac; ` + unconfirmed + `printf confirmation_required >&2; exit 2;;
 peek) case "$*" in *--*) exit 2;; esac; ` + peek + `printf value; exit 0;;
esac
printf value`
				s, _, _ := offlineTestSource(t, script, "")
				dir := filepath.Dir(s.resolver.Subject.Executable)
				if err := os.Mkdir(filepath.Join(dir, "seed"), 0700); err != nil {
					t.Fatal(err)
				}
				reviewWrite(t, filepath.Join(dir, "seed", "data"), "seeded data", 0600)
				sub := reviewSubject(t)
				sub["seed"], sub["store"] = "seed", "data"
				requireFixtureType[plan.Object](t, sub["facts"])["has_destructive_ops"] = true
				requireFixtureType[plan.Object](t, sub["facts"])["store_backed"] = true
				command := reviewCommand("run", false)
				command["class"], command["writes"] = "destructive", true
				command["refusal"] = plan.Object{"args": plan.Array{}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirmation_required"}
				sub["commands"], sub["declared_count"], sub["runbooks"] = plan.Array{command, reviewCommand("peek", false)}, strictjson.Number("2"), plan.Array{}
				found := false
				code, saved, err := reviewOffline(t, s, sub, t.TempDir(), t.TempDir(), func(checks []collect.Check) {
					for _, ch := range checks {
						probe := ch.Plan.Preimage["probe"]
						if role == "store" {
							if probe != "store_unchanged" {
								continue
							}
						} else if probe != "refusal" {
							continue
						}
						found = true
						observed := false
						for _, inv := range ch.Invocations {
							if role != "store" && liveObject(inv.Key["refusal"])["role"] != role {
								continue
							}
							observed = true
							if inv.Run.HomeUnavailable || !inv.Run.Details.Home.Unreadable {
								t.Errorf("subject did not run and make home unreadable: %+v", inv.Run)
							}
							wantCode := 0
							if role == "unconfirmed" {
								wantCode = 2
							}
							if inv.Run.End.Code != wantCode || inv.Run.End.Signal != 0 {
								t.Errorf("subject end: %+v", inv.Run.End)
							}
							for _, change := range inv.Run.Details.Home.Changes {
								if change.Change == "removed" {
									t.Errorf("unreadable home inferred removal: %+v", change)
								}
							}
						}
						if !observed {
							t.Error("target invocation was not observed")
						}
						if ch.Result.Outcome == "held" {
							t.Errorf("unreadable home held: %+v", ch.Result)
						}
						if role == "confirmed" && ch.Result.Refusal != nil && ch.Result.Refusal.ConfirmedRemovedSeed != nil && *ch.Result.Refusal.ConfirmedRemovedSeed {
							t.Error("unreadable home established confirmed removal")
						}
						if role == "store" && ch.Result.Reason != "harness_fault" {
							t.Errorf("store: %+v", ch.Result)
						}
					}
				})
				if err != nil || code == 70 || code == 2 || !found || saved.JudgeInput == nil {
					t.Fatalf("grade code=%d err=%v found=%v", code, err, found)
				}
			})
		}
	}
}

// The earlier step holds despite removing its home. Expected computations
// still run in their own scratch directory before home unavailability wins.
func TestClauseComputationAfterMissingHomeGrade(t *testing.T) {
	for _, exit := range []int{0, 1} {
		t.Run(fmt.Sprint(exit), func(t *testing.T) {
			s, _, _ := offlineTestSource(t, `case "$*" in "--help") printf 'Commands:\n  first  first\n  last  last\n'; exit 0;; *--help*) printf help; exit 0;; esac
case "$*" in "first --step") mv "$HOME" "$HOME-original";; "last --step") exit 99;; esac
printf value`, "")
			dir := filepath.Dir(s.resolver.Subject.Executable)
			log := filepath.Join(dir, "computed")
			reviewWrite(t, filepath.Join(dir, "compute"), "#!/bin/sh\nprintf computed > "+homeProofShellQuote(log)+"\nprintf '\"value\"'\nexit "+fmt.Sprint(exit)+"\n", 0700)
			sub := reviewSubject(t)
			a, b := reviewStep("first", reviewCheck()), reviewStep("last", reviewCheck())
			a["words"], b["words"] = plan.Array{"first", "--step"}, plan.Array{"last", "--step"}
			requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, b["checks"])[0])["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"compute"}, "budget_seconds": strictjson.Number("1"), "declared_files": plan.Array{}, "captures": plan.Array{}}}
			sub["commands"], sub["declared_count"], sub["runbooks"] = plan.Array{reviewCommand("first", false), reviewCommand("last", false)}, strictjson.Number("2"), plan.Array{plan.Object{"name": "book", "steps": plan.Array{a, b}}}
			seen := 0
			code, _, err := reviewOffline(t, s, sub, t.TempDir(), t.TempDir(), func(checks []collect.Check) {
				for _, ch := range checks {
					if ch.Plan.Preimage["probe"] != nil {
						continue
					}
					seen++
					if ch.Plan.Preimage["step"] == "first" {
						if ch.Result.Outcome != "held" {
							t.Errorf("first %+v", ch.Result)
						}
					} else {
						want := "harness_fault"
						if exit == 1 {
							want = "computation_failed"
						}
						if string(ch.Result.Reason) != want {
							t.Errorf("last %+v want %s", ch.Result, want)
						}
					}
				}
			})
			if err != nil || code == 70 || code == 2 || seen != 2 {
				t.Fatalf("grade %d %v seen=%d", code, err, seen)
			}
			if data, err := os.ReadFile(log); err != nil || string(data) != "computed" {
				t.Fatalf("computation not run: %q %v", data, err)
			}
		})
	}
}
