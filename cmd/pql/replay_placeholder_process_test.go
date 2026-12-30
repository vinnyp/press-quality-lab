package main

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReplayPlaceholderProcess(t *testing.T) {
	path := frontBinary(t, "scripted", true)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	if runtime.GOOS == "darwin" {
		if err := os.MkdirAll(filepath.Join(home, "Library", "Application Support"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if err := testexecfile.WriteFile(filepath.Join(dir, "subject"), []byte(fmt.Sprintf("#!/bin/sh\nprintf control > %q\nprintf 'control\\n'\n", filepath.Join(dir, "witness"))), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	sub, e := subject.Parse(data)
	if e != nil {
		t.Fatal(e)
	}
	sub["binary"], sub["seed"], sub["store"], sub["secret"] = "subject", nil, nil, nil
	l := liveObject(sub["live"])
	cs := liveArray(l["credentials"])
	liveObject(cs[0])["env"] = strictjson.Object{"placeholder": "Supply name"}
	commands := liveArray(l["commands"])
	l["commands"] = strictjson.Array{commands[0]}
	l["mcp"], l["sync"] = "none", "none"
	l["runbooks"] = strictjson.Array{}
	for _, v := range liveArray(l["commands"]) {
		c := liveObject(v)
		c["store_only_args"] = nil
		c["prints_source"] = false
	}
	sub["commands"] = strictjson.Array{liveArray(sub["commands"])[0]}
	sub["declared_count"] = strictjson.Number("1")
	subjectPath := filepath.Join(dir, "subject.json")
	if err = os.WriteFile(subjectPath, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	set, err := filepath.Abs(kitpath.Resolve(".", kitpath.Certified) + "/recordings/known-good-get")
	if err != nil {
		t.Fatal(err)
	}
	code, out, diagnostic := frontProcess(t, path, "grade", subjectPath, "--mode", "replay", "--replay-from", set, "--json", "--seam", "account-home="+home)
	// Placeholders leave the checks unobserved after collection completes.
	if code != 4 || strings.Contains(string(diagnostic), "decision unavailable") {
		t.Fatalf("code %d %s", code, diagnostic)
	}
	if !strings.Contains(string(out), "placeholder_unfilled") {
		t.Fatalf("missing dependency or process witness: %s", out)
	}
	witness, err := os.ReadFile(filepath.Join(dir, "witness"))
	if err != nil || string(witness) != "control" {
		t.Fatalf("process witness %q %v", witness, err)
	}
}
