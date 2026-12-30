package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestOfflineSourceReplacedHome(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("released source refuses root")
	}
	for _, parent := range []bool{false, true} {
		t.Run(map[bool]string{false: "home", true: "parent"}[parent], func(t *testing.T) {
			victim := t.TempDir()
			if err := os.Mkdir(filepath.Join(victim, "home"), 0750); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(victim, "home", "kept")
			if !parent {
				target = filepath.Join(victim, "kept")
			}
			if err := os.WriteFile(target, []byte("synthetic victim"), 0751); err != nil {
				t.Fatal(err)
			}
			stamp := time.Unix(100000, 0)
			if err := os.Chtimes(target, stamp, stamp); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}
			facts, err := throwaway.InspectFile(target)
			if err != nil {
				t.Fatal(err)
			}
			path := "$HOME"
			if parent {
				path = "$(dirname \"$HOME\")"
			}
			script := "cd /; target=\"" + path + "\"; mv \"$target\" \"$target-original\"; ln -s '" + victim + "' \"$target\"; printf ran"
			source, key, spec := offlineTestSource(t, script, "")
			offlineTestControls(t, source)
			run := offlineTestRun(t, source, key, spec)
			if string(run.Stdout) != "ran" || !run.Details.Home.Unreadable {
				t.Fatalf("used home: %+v", run)
			}
			if err := source.workspace.Remove(); err != nil {
				t.Fatal(err)
			}
			after, err := os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}
			got, err := throwaway.InspectFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if before.Mode() != after.Mode() || !reflect.DeepEqual(facts, got) {
				t.Fatalf("victim changed: %v %v, %+v %+v", before.Mode(), after.Mode(), facts, got)
			}
			data, err := os.ReadFile(target)
			if err != nil || string(data) != "synthetic victim" {
				t.Fatalf("victim bytes: %q %v", data, err)
			}
		})
	}
}

func TestRawApprovalAnswers(t *testing.T) {
	for _, row := range []struct {
		input               string
		approved, interrupt bool
	}{
		{"yes\r", true, false}, {"no\r", false, false}, {"yes \r", false, false}, {" yes\r", false, false}, {"yess\r", false, false}, {"YES\r", false, false}, {"\x03", false, true}, {"yes\x03", false, true},
	} {
		t.Run(strings.ReplaceAll(row.input, "\r", "CR"), func(t *testing.T) {
			yes, err := liveYes(strings.NewReader(row.input))
			var fault *grade.Error
			interrupted := errors.As(err, &fault) && fault.Code == 70
			if yes != row.approved || interrupted != row.interrupt || !row.interrupt && err != nil {
				t.Fatalf("%q: %v %v", row.input, yes, err)
			}
		})
	}
}

func TestGradeReplacedHomeUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("released source refuses root")
	}
	for _, parent := range []bool{false, true} {
		t.Run(map[bool]string{false: "home", true: "parent"}[parent], func(t *testing.T) {
			victim := t.TempDir()
			if err := os.Mkdir(filepath.Join(victim, "home"), 0750); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(victim, "kept")
			if parent {
				target = filepath.Join(victim, "home", "kept")
			}
			if err := os.WriteFile(target, []byte("synthetic victim"), 0751); err != nil {
				t.Fatal(err)
			}
			stamp := time.Unix(100000, 0)
			if err := os.Chtimes(target, stamp, stamp); err != nil {
				t.Fatal(err)
			}
			facts, err := throwaway.InspectFile(target)
			if err != nil {
				t.Fatal(err)
			}
			path := "$HOME"
			if parent {
				path = "$(dirname \"$HOME\")"
			}
			script := "case \"$1\" in records) cd /; target=\"" + path + "\"; mv \"$target\" \"$target-original\"; ln -s '" + victim + "' \"$target\";; esac; printf value"
			source, _, _ := offlineTestSource(t, script, "")
			sub := reviewSubject(t)
			seed := filepath.Join(filepath.Dir(source.resolver.Subject.Executable), "seed")
			if err := os.Mkdir(seed, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(seed, "store"), []byte("synthetic store"), 0600); err != nil {
				t.Fatal(err)
			}
			sub["seed"] = "seed"
			sub["store"] = "store"
			homeTestValue[plan.Object](t, sub["facts"])["store_backed"] = true
			sub["commands"] = plan.Array{reviewCommand("records", false)}
			sub["declared_count"] = strictjson.Number("1")
			sub["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{reviewStep("records", reviewCheck())}}}
			code, saved, err := reviewOffline(t, source, sub, t.TempDir(), t.TempDir())
			if err != nil || code == 70 || code == 2 {
				t.Fatalf("grade: %d %v", code, err)
			}
			found := false
			for _, v := range homeTestValue[strictjson.Array](t, homeTestValue[strictjson.Object](t, saved.JudgeInput)["evidence"]) {
				e := homeTestValue[strictjson.Object](t, v)
				if e["outcome"] == "not_observed" && e["reason"] == "harness_fault" {
					found = true
				}
			}
			if !found {
				t.Fatalf("grade did not report unreadable home: %+v", saved.JudgeInput)
			}
			got, err := throwaway.InspectFile(target)
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}
			if facts != got || info.Mode().Perm() != 0751 {
				t.Fatalf("victim changed: %+v %+v %v", facts, got, info.Mode())
			}
			data, err := os.ReadFile(target)
			if err != nil || string(data) != "synthetic victim" {
				t.Fatalf("victim bytes: %q %v", data, err)
			}
		})
	}
}

func TestLiveReplayReusedHomeUnreadable(t *testing.T) {
	for _, replay := range []bool{false, true} {
		for _, parent := range []bool{false, true} {
			t.Run(fmt.Sprintf("replay=%t/parent=%t", replay, parent), func(t *testing.T) {
				w, err := throwaway.Create(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				home, err := w.LiveHome("")
				if err != nil {
					t.Fatal(err)
				}
				victim := t.TempDir()
				replaced := home
				if parent {
					replaced = filepath.Dir(home)
				}
				if err := os.Rename(replaced, replaced+"-original"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(victim, replaced); err != nil {
					t.Fatal(err)
				}
				source := &liveCommandSource{process: unconfined.Source{Workspace: w}}
				if replay {
					source.replay, err = recording.NewReplayer(&recording.ReplaySet{Facts: strictjson.Object{}}, nil)
					if err != nil {
						t.Fatal(err)
					}
				}
				got, err := source.Invoke(observe.Key{"words": plan.Array{"records"}}, observe.Spec{HomePath: home}, observe.LiveInput{})
				if err != nil || !got.HomeUnavailable || !got.Details.Home.Unreadable {
					t.Fatalf("unreadable reused home: %+v %v", got, err)
				}
				if err := w.Remove(); err != nil {
					t.Fatal(err)
				}
				entries, err := os.ReadDir(victim)
				if err != nil || len(entries) != 0 {
					t.Fatalf("victim changed: %v %v", entries, err)
				}
			})
		}
	}
}

func keyLeakTestHome(t *testing.T) (*throwaway.Workspace, string) {
	t.Helper()
	w, err := throwaway.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	return w, home
}
