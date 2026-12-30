package main

import (
	"bytes"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// This source substitutes only healthy process output. Unavailable homes go
// through the production source and its opener, collector, decisions and judge.
type replacedGradeSource struct {
	workspace   *throwaway.Workspace
	offline     *offlineSource
	mode        plan.Mode
	replace     bool
	victim      string
	replacement string
	swapped     bool
	unavailable map[string]bool
}

func (s *replacedGradeSource) Controls() (observe.Controls, error) {
	if s.offline != nil {
		return s.offline.Controls()
	}
	return observe.Controls{KnownFastWithin: true, PrivateCopyUnchanged: true}, nil
}
func (s *replacedGradeSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	return s.Invoke(k, spec, observe.LiveInput{})
}
func (s *replacedGradeSource) Invoke(k observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	root, err := s.workspace.OpenHome(spec.HomePath)
	if spec.HomeUnavailable || err != nil {
		if root != nil {
			if err := root.Close(); err != nil {
				return observe.Run{}, err
			}
		}
		s.unavailable[spec.CheckID] = true
		if s.mode.IsLive() {
			return (&liveCommandSource{process: unconfined.Source{Workspace: s.workspace}}).Invoke(k, spec, in)
		}
		return s.offline.Observe(k, spec)
	}
	if err := root.Close(); err != nil {
		return observe.Run{}, err
	}
	output := []byte("value")
	if k["family"] == "discovery" {
		output = []byte("Commands:\n  first  first\n  last  last\n")
	}
	r := observe.Run{Stdout: output, StdoutSeen: int64(len(output))}
	r.Details.Stdout = offlineStream(output, false)
	r.Details.Stderr = offlineStream(nil, false)
	if s.mode.IsLive() {
		r.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}
		if k["kind"] == "server_start" || k["kind"] == "tool_call" {
			r.Live.MCP = &observe.MCPFacts{Kind: "result", Names: []string{"read"}, Content: output}
		}
	}
	if s.replace && !s.swapped && (k["step"] == "first" || k["kind"] == "tool_call" && liveObject(k["start"])["runbook"] == "livebook" && k["position"] == strictjson.Number("1")) {
		target := spec.HomePath
		if s.replacement == "parent" || s.replacement == "parent-directory" {
			target = filepath.Dir(target)
		}
		if strings.HasPrefix(s.replacement, "workspace") {
			target = filepath.Dir(filepath.Dir(target))
		}
		if err := os.Rename(target, target+"-original"); err != nil {
			return r, err
		}
		if s.replacement == "workspace-directory" {
			err = os.Mkdir(target, 0700)
		} else if strings.HasSuffix(s.replacement, "-directory") {
			err = os.MkdirAll(spec.HomePath, 0700)
		} else {
			err = os.Symlink(s.victim, target)
		}
		if err != nil {
			return r, err
		}
		s.swapped = true
	}
	return r, nil
}

func TestWholeGradeReusedHomeUnavailable(t *testing.T) {
	for _, transport := range []string{"cli", "mcp"} {
		t.Run(transport, func(t *testing.T) { wholeGradeReusedHome(t, transport) })
	}
}

func wholeGradeReusedHome(t *testing.T, transport string) {
	for _, mode := range []plan.Mode{plan.OfflineMode, plan.LiveMode, plan.ReplayMode} {
		if transport == "mcp" && mode == plan.OfflineMode {
			continue
		}
		for _, replacement := range []string{"home", "parent", "workspace", "workspace-directory", "home-directory", "parent-directory"} {
			t.Run(string(mode)+"/"+replacement, func(t *testing.T) {
				var baseline map[string]strictjson.Object
				for _, replace := range []bool{false, true} {
					dir := t.TempDir()
					t.Setenv("HOME", dir)
					raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
					if err != nil {
						t.Fatal(err)
					}
					sf, fault := subject.Parse(raw)
					if fault != nil {
						t.Fatal(fault)
					}
					sf["binary"], sf["seed"], sf["store"], sf["secret"], sf["bookkeeping"] = "subject", nil, nil, nil, plan.Array{}
					sf["subject_file_version"] = "1.5"
					homeTestValue[plan.Object](t, sf["facts"])["store_backed"] = false
					sf["commands"], sf["declared_count"] = plan.Array{reviewCommand("first", false), reviewCommand("last", false)}, strictjson.Number("2")
					sf["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{reviewStep("first", reviewCheck()), reviewStep("last", reviewCheck())}}}
					sf["runbooks"] = append(liveArray(sf["runbooks"]), plan.Object{"name": "offline-fresh", "steps": plan.Array{reviewStep("last", reviewCheck())}})
					live := liveObject(sf["live"])
					live["credentials"], live["config_paths"], live["mcp"], live["sync"] = plan.Array{}, plan.Array{}, "none", "none"
					live["commands"] = plan.Array{}
					for _, words := range []plan.Array{{"first"}, {"last"}} {
						live["commands"] = append(liveArray(live["commands"]), plan.Object{"words": words, "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": false, "network_down": "fails", "live_args": plan.Array{}, "fallback": plan.Array{}, "store_only_args": nil, "prints_source": false, "per_grade_arg": nil, "volatile": plan.Object{"request": plan.Array{}, "response": plan.Array{}, "output": plan.Array{}}, "links": plan.Array{}, "end_marker": nil})
					}
					steps := plan.Array{}
					for _, name := range []string{"first", "last"} {
						ch := reviewCheck()
						ch["expects_truncation"], ch["compares"] = false, nil
						steps = append(steps, plan.Object{"name": name, "call": plan.Object{"words": plan.Array{name}}, "budget_seconds": strictjson.Number("1"), "checks": plan.Array{ch}})
					}
					live["runbooks"] = plan.Array{plan.Object{"name": "livebook", "modes": plan.Array{"live", "replay"}, "steps": steps}}
					live["runbooks"] = append(liveArray(live["runbooks"]), plan.Object{"name": "live-fresh", "modes": plan.Array{"live", "replay"}, "steps": plan.Array{steps[1]}})
					if transport == "mcp" {
						tool := plan.Object{"name": "read", "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": false, "per_grade_arg": nil, "budget_seconds": strictjson.Number("1"), "arguments": plan.Object{}, "invalid_arguments": nil, "result_bound": nil, "volatile": plan.Object{"request": plan.Array{}, "response": plan.Array{}, "output": plan.Array{}}, "links": plan.Array{}, "end_marker": nil}
						live["mcp"] = plan.Object{"executable": nil, "args": plan.Array{}, "revision": "2026-07-28", "calls_per_start": plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "start_budget_seconds": strictjson.Number("1"), "tools": plan.Array{tool}, "output_budget": "none"}
						for _, value := range steps {
							liveObject(value)["call"] = plan.Object{"tool": "read", "arguments": plan.Object{}}
						}
					}

					file := filepath.Join(dir, "subject.json")
					if err := os.WriteFile(file, strictjson.Write(sf), 0600); err != nil {
						t.Fatal(err)
					}
					if err := testexecfile.WriteFile(filepath.Join(dir, "subject"), []byte("#!/bin/sh\nprintf value\n"), 0700); err != nil {
						t.Fatal(err)
					}
					victim := t.TempDir()
					if err := os.WriteFile(filepath.Join(victim, "kept"), []byte("synthetic victim"), 0751); err != nil {
						t.Fatal(err)
					}
					var source *replacedGradeSource
					var saved store.Record
					root := filepath.Join(dir, "store")
					d := grade.Dependencies{IDs: func() (int, int) { return 1000, 1000 }, ReadStoreRoot: func() (string, error) { return root, nil }, StoreRoot: func() (string, error) { return root, nil }, Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(dir, "runs")) }, Stderr: io.Discard, OfflineApproval: func(grade.Planned) error { return nil }, Judge: judge.Judge, Write: func(r store.Record) error { saved = r; return nil }, LiveGuard: func(subject.File) (grade.LiveHomeGuard, error) { return nil, nil }, LivePreflight: func(*throwaway.Workspace) (string, func() (bool, error), error) {
						return strings.Repeat("b", 64), func() (bool, error) { return false, nil }, nil
					}, ReadReplay: func(string, string, string) (*grade.ReplaySet, error) {
						return &grade.ReplaySet{Digest: strings.Repeat("c", 64), Facts: strictjson.Object{}, Served: func() []decide.ReplayInvocation { return []decide.ReplayInvocation{} }}, nil
					}}
					makeSource := func(p grade.Planned, w *throwaway.Workspace) error {
						source = &replacedGradeSource{workspace: w, mode: mode, replace: replace, victim: victim, replacement: replacement, unavailable: map[string]bool{}}
						if !mode.IsLive() {
							var e error
							source.offline, e = newOfflineSource(p, w)
							if source.offline != nil {
								source.offline.guardAccountHome = dir
							}
							return e
						}
						return nil
					}
					d.Source = func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
						e := makeSource(p, w)
						return source, func() error { return nil }, e
					}
					d.LiveSource = func(p grade.Planned, w *throwaway.Workspace, _ *record.Masker) (observe.LiveSource, func() error, error) {
						e := makeSource(p, w)
						return source, func() error { return nil }, e
					}
					d.Collect = func(p plan.Plan, s observe.Source) ([]collect.Check, error) {
						return collect.Collect(p, s, collect.Options{Workspace: source.workspace, RunDirectory: source.workspace.Path()})
					}
					options := grade.Options{Mode: mode, SubjectFile: file, Scope: []string{"conformance"}, ReplayFrom: strings.Repeat("c", 64)}
					if mode == plan.LiveMode {
						options.PlanOnly = true
						options.JSON = true
						var out bytes.Buffer
						code, e := grade.Run(options, d, &out)
						if e != nil || code != 6 {
							t.Fatalf("plan: %d %v %s", code, e, out.String())
						}
						v, ok := strictjson.Read(out.Bytes(), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
						if !ok {
							t.Fatal("plan JSON")
						}
						doc := liveObject(v)
						digest, e := plan.PlanDigest(doc)
						if e != nil {
							t.Fatal(e)
						}
						totals := liveObject(doc["totals"])
						options.PlanOnly = false
						options.Approve = fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
					}
					code, e := grade.Run(options, d, io.Discard)
					if e != nil || code == 70 || code == 2 {
						t.Fatalf("grade: %d %v", code, e)
					}
					remaining, cleanupErr := os.ReadDir(filepath.Join(dir, "runs"))
					if cleanupErr != nil || len(remaining) != 0 {
						t.Fatalf("run cleanup left %v: %v", remaining, cleanupErr)
					}
					evidence := map[string]strictjson.Object{}
					for _, v := range liveArray(liveObject(saved.JudgeInput)["evidence"]) {
						row := liveObject(v)
						evidence[liveString(row["check_id"])] = row
					}
					if !replace {
						baseline = evidence
						continue
					}
					wantUnavailable := 1
					if replacement == "home-directory" || replacement == "parent-directory" {
						wantUnavailable = 0
					}
					if strings.HasPrefix(replacement, "workspace") {
						wantUnavailable = 2
					}
					if !source.swapped || len(source.unavailable) != wantUnavailable {
						t.Fatalf("swap=%t unavailable=%v", source.swapped, source.unavailable)
					}
					if len(baseline) == 0 || len(baseline) != len(evidence) {
						t.Fatalf("check population changed: %d -> %d", len(baseline), len(evidence))
					}
					for id := range source.unavailable {
						if evidence[id] == nil {
							t.Fatalf("missing affected check %s", id)
						}
					}
					for id, before := range baseline {
						after, ok := evidence[id]
						if !ok {
							t.Fatalf("lost check %s", id)
						}
						if source.unavailable[id] {
							if after["outcome"] != "not_observed" || after["reason"] != "harness_fault" {
								t.Fatalf("check %s: %v", id, after)
							}
						} else if !reflect.DeepEqual(before, after) {
							t.Fatalf("unrelated check %s changed: %v -> %v", id, before, after)
						}
					}
					entries, e := os.ReadDir(victim)
					if e != nil || len(entries) != 1 || entries[0].Name() != "kept" {
						t.Fatalf("victim listing %v %v", entries, e)
					}
					info, e := os.Stat(filepath.Join(victim, "kept"))
					if e != nil || info.Mode().Perm() != 0751 {
						t.Fatal("victim mode changed")
					}
					data, e := os.ReadFile(filepath.Join(victim, "kept"))
					if e != nil || string(data) != "synthetic victim" {
						t.Fatal("victim bytes changed")
					}
				}
			})
		}
	}
}
