package main

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"os"
	"path/filepath"
	"testing"
)

func U18ReleaseSubject(t *testing.T, origin string) string {
	t.Helper()
	path, _ := frontHookSubject(t)
	raw, err := os.ReadFile("../../docs/specs/conformance-collection-1.2/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	binary, err := os.ReadFile(formtest.BuildLive(t, "known_good"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(filepath.Dir(path), "subject"), binary, 0700); err != nil {
		t.Fatal(err)
	}
	s["binary"], s["seed"] = "subject", "seed"
	seedStore := filepath.Join(filepath.Dir(path), "seed", ".local", "share", "live-subject")
	if err = os.MkdirAll(seedStore, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(seedStore, "store.json"), []byte(`{"records":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	l := liveObject(s["live"])
	l["origin"] = origin
	commands := liveArray(s["commands"])
	bare := strictjson.Object{"words": strictjson.Array{}, "class": "safe", "writes": false, "exit_codes": strictjson.Array{strictjson.Number("0")}, "byte_bound": strictjson.Number("65536"), "budget_seconds": strictjson.Number("30")}
	s["commands"] = append(commands, bare)
	decls := liveArray(l["commands"])
	for _, v := range decls {
		d := liveObject(v)
		if d["remote_effect"] == "writes" {
			d["remote_safe"] = true
		}
	}
	bareDecl := strictjson.Object{}
	for k, v := range liveObject(decls[2]) {
		bareDecl[k] = v
	}
	bareDecl["words"], bareDecl["live_args"], bareDecl["store_only_args"] = strictjson.Array{}, strictjson.Array{}, nil
	l["commands"] = append(decls, bareDecl)
	s["declared_count"] = strictjson.Number("6")
	if err = os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func U18ReleaseApproval(t *testing.T, path string, args []string) string {
	t.Helper()
	code, out, diag := frontProcess(t, path, append(append([]string{}, args...), "--plan-only", "--json")...)
	if code != 6 {
		t.Fatalf("plan %d %s", code, diag)
	}
	v, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal(string(out))
	}
	doc := liveObject(v)
	digest, err := plan.PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	totals := liveObject(doc["totals"])
	return fmt.Sprintf("%s:%v:%v:%v", digest, totals["calls"], totals["cost"], doc["nonce"])
}
func U18ReleaseHeldChecks(t *testing.T, raw []byte) strictjson.Object {
	t.Helper()
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal(string(raw))
	}
	doc := liveObject(v)
	checks := liveArray(doc["checks"])
	if len(checks) == 0 {
		t.Fatal("no checks")
	}
	for _, v := range checks {
		c := liveObject(v)
		if c["result"] != "held_crediting" && c["result"] != "held_non_crediting" && c["result"] != "out_of_scope" {
			t.Errorf("check %v", c)
		}
	}
	return doc
}

func U18ReleaseBinary(t *testing.T, tags string) string { return frontBinary(t, tags, true) }
func U18ReleaseProcess(t *testing.T, path string, args ...string) (int, []byte, []byte) {
	return frontProcess(t, path, args...)
}
