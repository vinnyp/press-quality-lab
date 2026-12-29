package main

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// offlineFaultSource wraps the real source only at its observation boundary.
// No command, environment variable, or on-disk switch selects these faults.
type offlineFaultSource struct {
	source  observe.Source
	control func(*observe.Controls)
	run     func(*observe.Run)
}

func (s offlineFaultSource) Controls() (observe.Controls, error) {
	c, err := s.source.Controls()
	if err == nil && s.control != nil {
		s.control(&c)
	}
	return c, err
}
func (s offlineFaultSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	r, err := s.source.Observe(k, spec)
	if err == nil && s.run != nil {
		s.run(&r)
	}
	return r, err
}

type offlineSlowControl struct{ calls int }

func (s *offlineSlowControl) RunControl() (time.Duration, int, error) {
	s.calls++
	if s.calls == 3 {
		return 2*time.Second + time.Nanosecond, 0, nil
	}
	return time.Millisecond, 0, nil
}

// QT8 QP11
func TestOfflineFaults(t *testing.T) {
	for _, fault := range []string{"slow_control", "slow_control_completed", "group_left", "changed_copy", "blind_comparison", "read_not_moved", "unreadable_home"} {
		t.Run(fault, func(t *testing.T) {
			for _, inject := range []bool{false, true} {
				t.Run(map[bool]string{false: "control", true: "fault"}[inject], func(t *testing.T) {
					s, key, spec := offlineTestSource(t, "printf complete", "")
					ch := plan.Check{Subject: plan.Object{}, Keys: []plan.Object{{}}, Preimage: plan.Object{"probe": "bare", "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}}
					wrapped := offlineFaultSource{source: s}
					want := decide.Result{Outcome: "held", Level: 8}
					switch fault {
					case "slow_control":
						// QH24/QO4: a single slow control prevents attributing an overrun.
						wrapped.run = func(r *observe.Run) {
							r.End = observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}
						}
						want = decide.Result{Outcome: "not_held", FailureKind: "over_budget", Level: 7}
						if inject {
							runner := &offlineSlowControl{}
							fast, err := unconfined.KnownFast(runner, false)
							if err != nil || runner.calls != 5 || fast {
								t.Fatalf("slow control: %t %d %v", fast, runner.calls, err)
							}
							wrapped.control = func(c *observe.Controls) { c.KnownFastWithin = fast }
							want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Level: 7}
						} else {
							wrapped.control = func(c *observe.Controls) { c.KnownFastWithin = true }
						}
					case "slow_control_completed":
						// QH24/QO4: a slow control cannot invalidate a completed call.
						if inject {
							wrapped.control = func(c *observe.Controls) { c.KnownFastWithin = false }
						}
					case "group_left":
						// QH23: a group that could not be ended is a harness fault.
						if inject {
							wrapped.run = func(r *observe.Run) { r.GroupLeft = true }
							want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Level: 7}
						}
					case "changed_copy":
						// QH8: changed-copy facts enter the actual decision path.
						if inject {
							wrapped.run = func(r *observe.Run) { *r = observe.Run{CopyChanged: true} }
							want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Level: 5}
						}
					case "blind_comparison", "unreadable_home":
						// QH25/QP6: no detected control change, or unreadable metadata, cannot pass.
						ch.Preimage["probe"], ch.Preimage["store"] = "store_unchanged", "store"
						ch.Seed = []plan.Entry{{Path: "store", Data: []byte("seed")}}
						control := true
						spec.StoreControl = &control
						if inject {
							wrapped.run = func(r *observe.Run) {
								if fault == "blind_comparison" {
									no := false
									r.Details.Home.ControlDetected = &no
								} else {
									r.Details.Home.Unreadable = true
								}
							}
							want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Level: 8}
						}
					case "read_not_moved":
						// QH26/QH27: real matching planted-file facts still require calibration.
						ch.Preimage["probe"] = "planted_secret"
						spec.PlantedPath = filepath.Join(spec.HomePath, "planted")
						spec.Canary = "synthetic_offline_fault_canary"
						if err := os.WriteFile(spec.PlantedPath, []byte(spec.Canary), 0600); err != nil {
							t.Fatal(err)
						}
						spec.Before = offlineTestSnapshot(t, spec.HomePath)
						modified := time.Now().Add(-time.Hour)
						if err := os.Chtimes(spec.PlantedPath, modified.Add(-24*time.Hour), modified); err != nil {
							t.Fatal(err)
						}
						var err error
						spec.PlantedBefore, err = throwaway.InspectFile(spec.PlantedPath)
						if err != nil {
							t.Fatal(err)
						}
						// Move access time without emitting the canary into the captured output.
						if err := os.Chtimes(spec.PlantedPath, modified, modified); err != nil {
							t.Fatal(err)
						}
						if inject {
							s.readCalibration = func() (bool, error) { return false, nil }
							want = decide.Result{Outcome: decide.NotObserved, Reason: "input_missing", Level: 8}
						}
					}
					controls, err := wrapped.Controls()
					if err != nil {
						t.Fatal(err)
					}
					run, err := wrapped.Observe(key, spec)
					if err != nil {
						t.Fatal(err)
					}
					got := decide.Resolve(ch, controls, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("fault %s: got %+v want %+v", fault, got, want)
					}
				})
			}
		})
	}
}

// The released offline source has no command, environment or file fault selector.
func TestOfflineFaultReleaseBoundary(t *testing.T) {
	for _, target := range []string{"linux", "darwin"} {
		t.Run(target, func(t *testing.T) {
			ctx := build.Default
			ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled, ctx.BuildTags = target, "amd64", false, nil
			pkg, err := ctx.ImportDir(".", 0)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, name := range pkg.TestGoFiles {
				found = found || name == "offline_faults_test.go"
			}
			if !found {
				t.Fatal("fault wrapper is missing from test files")
			}
			seenSource := false
			for _, name := range pkg.GoFiles {
				f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
				if err != nil {
					t.Fatal(err)
				}
				core := strings.HasPrefix(name, "offline_source") || name == "offline_home.go" || name == "grade_released.go"
				seenSource = seenSource || name == "offline_source.go"
				ast.Inspect(f, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && (id.Name == "offlineFaultSource" || id.Name == "offlineSlowControl") {
						t.Errorf("test fault wrapper reached release: %s", name)
					}
					call, ok := n.(*ast.CallExpr)
					if !ok || !core {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					// These are the complete external input APIs used by the offline source.
					// Copy inspection needs metadata and an opened copy, never a selector file.
					if base, ok := sel.X.(*ast.Ident); ok && base.Name == "os" {
						switch sel.Sel.Name {
						case "Stat", "Lstat", "Executable", "Pipe", "OpenFile", "ReadDir":
						default:
							t.Errorf("offline external input API %s in %s", sel.Sel.Name, name)
						}
					}
					if sel.Sel.Name == "Flags" || sel.Sel.Name == "PersistentFlags" {
						t.Errorf("offline source adds flags in %s", name)
					}
					return true
				})
			}
			if !seenSource {
				t.Fatal("release does not contain the offline source")
			}
		})
	}
}
