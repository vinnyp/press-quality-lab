package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func frontBinary(t *testing.T, tags string, relay bool) string {
	t.Helper()
	// Name and pin each runnable release target; never inherit cross-build keys.
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		t.Setenv("GOOS", "darwin")
		t.Setenv("GOARCH", "arm64")
	case "linux/amd64":
		t.Setenv("GOOS", "linux")
		t.Setenv("GOARCH", "amd64")
	default:
		t.Skip("process rows run on darwin/arm64 and linux/amd64")
	}
	t.Setenv("CGO_ENABLED", "0")
	dir := t.TempDir()
	p := filepath.Join(dir, "pql")
	suitebuild.Build(t, "cmd/pql", tags, p)
	if relay {
		suitebuild.Build(t, "cmd/pql-relay", tags, filepath.Join(dir, "pql-relay"))
	}
	return p
}
func frontProcess(t *testing.T, path string, args ...string) (int, []byte, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	var out, diagnostic bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &diagnostic
	err := cmd.Run()
	code := 0
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	return code, out.Bytes(), diagnostic.Bytes()
}
func TestReleaseLiveSeamFlags(t *testing.T) {
	path := frontBinary(t, "", false)
	for _, seam := range []string{"tls-root=root.pem", "tls-verify-fail=true", "exchange-bound=64", "relay-stop=1", "account-home=home", "known-fast=over", "origin-map=http://127.0.0.1:1=127.0.0.1:1234"} {
		for _, mode := range []string{"offline", "live", "replay"} {
			code, _, diagnostic := frontProcess(t, path, "grade", "absent", "--mode", mode, "--seam", seam, "--json")
			if code != 2 || !bytes.Contains(diagnostic, []byte(`"refusal":{"cause":"mode_usage","rule":"QL58"}`)) {
				t.Fatalf("%s %s: %d %s", mode, seam, code, diagnostic)
			}
		}
	}
}
func TestLiveFrontProcessCensus(t *testing.T) {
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
	marker := filepath.Join(dir, "subject-started")
	binary := filepath.Join(dir, "subject")
	// A started subject leaves a durable witness even between census samples.
	script := fmt.Sprintf("#!/bin/sh\nprintf started > '%s'\nif [ \"$1\" = census-control ]; then exec sleep 20; fi\n", marker)
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../" + kitpath.Active + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	s["binary"], s["seed"], s["store"], s["secret"], s["bookkeeping"] = "subject", nil, nil, nil, strictjson.Array{}
	l, ok := s["live"].(strictjson.Object)
	if !ok {
		t.Fatal("live fixture missing")
	}
	l["credentials"], l["config_paths"], l["commands"], l["mcp"], l["sync"], l["runbooks"] = strictjson.Array{}, strictjson.Array{}, strictjson.Array{}, "none", "none", strictjson.Array{}
	subjectPath := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(subjectPath, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	census := func() string {
		t.Helper()
		b, err := exec.Command("ps", "-axo", "pid=,ppid=,args=").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// A control proves the census can see this subject, through its process id.
	control := exec.Command(binary, "census-control")
	if err := control.Start(); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf("%d", control.Process.Pid)
	if !strings.Contains(census(), line) {
		t.Error("process census missed its live control")
	}
	if err := control.Process.Kill(); err != nil {
		t.Error(err)
	}
	if err := control.Wait(); err == nil {
		t.Fatal("killed control exited successfully")
	}
	if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	before := census()
	code, out, diagnostic := frontProcess(t, path, "grade", subjectPath, "--mode", "live", "--plan-only", "--json")
	if code != 6 {
		t.Fatalf("plan %d %s", code, diagnostic)
	}
	v, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	doc, obj := v.(strictjson.Object)
	if !ok || !obj {
		t.Fatal(string(out))
	}
	digest, err := plan.PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	totals, ok := doc["totals"].(strictjson.Object)
	if !ok {
		t.Fatal("plan totals missing")
	}
	approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
	for _, tail := range [][]string{nil, {"--approve", strings.Repeat("0", 64) + approval[64:]}, {"--approve", approval}} {
		args := append([]string{"grade", subjectPath, "--mode", "live", "--json"}, tail...)
		code, _, diagnostic = frontProcess(t, path, args...)
		cause := "approval_missing"
		want := 2
		if len(tail) > 0 {
			cause = "approval_mismatch"
		}
		if len(tail) > 0 && tail[1] == approval {
			cause = "U12a next slice"
			want = 70
		}
		if code != want || !bytes.Contains(diagnostic, []byte(cause)) {
			t.Fatalf("grade %d %s", code, diagnostic)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("subject started: %v", err)
		}
		after := census()
		if strings.Contains(after, binary) && !strings.Contains(before, binary) {
			t.Fatalf("subject appeared in process census: %s", after)
		}
	}
}
