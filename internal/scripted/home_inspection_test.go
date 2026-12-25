//go:build scripted

package scripted

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func inspectionFixture(t *testing.T, change string) (plan.Plan, []byte) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "seed"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "seed", "data"), []byte("seed"), 0600); err != nil {
		t.Fatal(err)
	}
	sub := object{"subject_file_version": "1.3", "seed": "seed", "store": "data", "declared_count": number("2"), "runbooks": array{}, "commands": array{
		object{"words": array{"delete"}, "class": "destructive", "writes": true, "budget_seconds": number("2"), "refusal": object{"args": array{"item"}, "confirm": object{"args": array{"--yes"}, "position": "end"}, "text": "confirmation required", "env": object{}, "read_back": object{"words": array{"list"}, "args": array{}}}},
		object{"words": array{"list"}, "class": "safe", "writes": false, "budget_seconds": number("2")},
	}}
	p, err := plan.Build(plan.Input{Subject: sub, SubjectDirectory: dir, Seed: []plan.Entry{{Path: "data", Data: []byte("seed")}}, Scopes: []rulebook.Scope{"conformance", "destructive"}})
	if err != nil {
		t.Fatal(err)
	}
	kept := []plan.Check{}
	keys := []plan.Object{plan.DiscoveryKey(plan.Array{}), plan.DiscoveryKey(plan.Array{"delete"}), plan.DiscoveryKey(plan.Array{"list"})}
	for _, ch := range p.Checks {
		if ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == "refusal" {
			kept = append(kept, ch)
			if ch.Preimage["probe"] == "refusal" {
				keys = append(keys, ch.Keys...)
			}
		}
	}
	p.Checks = kept
	doc := decode(t, readFile(t, kit+"/examples/behaviour-01.json"))
	template := strictjson.Write(obj(arr(obj(arr(doc["invocations"])[0])["confined"])[0]))
	doc["behaviour_version"], doc["violating"] = "1.1", false
	invocations := array{}
	for _, key := range keys {
		role := textValue(obj(key["refusal"])["role"])
		out := "rows"
		code := number("0")
		if role == "" {
			out = "Usage: command"
			if reflect.DeepEqual(key["words"], array{"--help"}) {
				out = "Commands:\n  delete  remove items\n  list  list items\n"
			}
		}
		if role == "unconfirmed" {
			out = "confirmation required"
			code = "2"
		}
		if role == "flag" {
			out = "unknown flag"
			code = "2"
		}
		if role == "confirmed" {
			out = ""
		}
		if role == "read_refused" && change == "data" {
			out = "different rows"
		}
		runs := array{}
		for range 5 {
			run := decode(t, template)
			run["markers"] = object{"confinement": true, "could_not_start": false}
			run["end"] = object{"kind": "exit", "code": code}
			if role == "confirmed" {
				run["end"] = object{"kind": "signal", "signal": "SIGKILL", "by": "confinement"}
			}
			if role == "unconfirmed" && change == "unconfined" {
				run["markers"] = object{"confinement": false, "could_not_start": false}
				run["end"] = object{"kind": "exit", "code": number("65")}
			}
			if role == "unconfirmed" && change == "start" {
				run["markers"] = object{"confinement": true, "could_not_start": true}
			}
			for name, value := range map[string]string{"stdout": out, "stderr": ""} {
				run[name] = object{"bytes": number(fmt.Sprint(len(value))), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(value))), "cut": false, "head": value, "kept": base64.StdEncoding.EncodeToString([]byte(value))}
			}
			changes := array{}
			if role == "unconfirmed" && (change == "other" || change == "data") {
				path, kind := "log", "created"
				if change == "data" {
					path, kind = "data", "modified"
				}
				changes = append(changes, object{"path": path, "kind": "file", "change": kind, "sha256": digestOfOne})
			}
			var control any
			if role == "unconfirmed" || role == "confirmed" {
				control = true
			}
			run["home_changes"] = object{"changes": changes, "control_detected": control}
			run["planted"], run["printed_value"] = nil, nil
			run["decoys"] = array{}
			run["leak_scan"] = object{"bound_reached": false, "leaks": array{}}
			runs = append(runs, run)
		}
		invocations = append(invocations, object{"key": key, "unconfined": nil, "confined": runs})
	}
	doc["invocations"] = invocations
	return p, strictjson.Write(doc)
}

func collectInspectionFixture(t *testing.T, inspection, change string) (plan.Plan, []collect.Check) {
	t.Helper()
	p, b := inspectionFixture(t, change)
	h := decode(t, []byte(passing))
	if inspection != "" {
		h["home_inspection"] = inspection
	}
	source, err := Read(strictjson.Write(h), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := collect.Collect(p, source, collect.Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return p, checks
}

// QT4: home inspection is validated and scoped to the unconfirmed call.
func TestHomeInspectionShape(t *testing.T) {
	_, b := inspectionFixture(t, "")
	for _, value := range []any{nil, "unknown", true, number("1")} {
		h := decode(t, []byte(passing))
		h["home_inspection"] = value
		_, err := Read(strictjson.Write(h), b, nil)
		var rejected *Error
		if !errors.As(err, &rejected) || rejected.Code != 2 || rejected.Rule != "QT4" {
			t.Fatalf("value %v: %v", value, err)
		}
	}
	h := decode(t, []byte(passing))
	h["home_inspection"] = "not_finished"
	for field := range decode(t, []byte(passing)) {
		bad := decode(t, strictjson.Write(h))
		delete(bad, field)
		if _, err := Read(strictjson.Write(bad), b, nil); err == nil {
			t.Fatalf("missing %s accepted", field)
		}
	}
	h["unknown"] = true
	if _, err := Read(strictjson.Write(h), b, nil); err == nil {
		t.Fatal("unknown member accepted")
	}
}

// Keep a non-refusal run beside the unconfirmed call to prove the flag's boundary.
// QT4: home inspection is validated and scoped to the unconfirmed call.
func TestHomeInspectionOtherCheck(t *testing.T) {
	_, b := inspectionFixture(t, "")
	h := decode(t, []byte(passing))
	h["home_inspection"] = "not_finished"
	source, err := Read(strictjson.Write(h), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := source.Observe(plan.DiscoveryKey(plan.Array{}), observe.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Details.Home.Incomplete {
		t.Fatal("inspection flag changed discovery")
	}
}
