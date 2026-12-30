package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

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
	CachedPackageBuild(t, "cmd/pql", tags, p)
	if relay {
		CachedPackageBuild(t, "cmd/pql-relay", tags, filepath.Join(dir, "pql-relay"))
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
			rule := "QL58"
			if mode == "offline" {
				rule = "QL1"
			}
			if code != 2 || !bytes.Contains(diagnostic, []byte(`"refusal":{"cause":"mode_usage","rule":"`+rule+`"}`)) {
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
	if err := testexecfile.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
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
	// QL27: anchors use the same pre-process approval barrier as grades.
	anchorCode, _, anchorDiagnostic := frontProcess(t, path, "anchor", subjectPath, "--mode", "live", "--plan-only", "--json")
	if anchorCode != 6 {
		t.Fatalf("anchor plan %d %s", anchorCode, anchorDiagnostic)
	}
	for _, tail := range [][]string{nil, {"--approve", approval}} {
		args := append([]string{"anchor", subjectPath, "--mode", "live", "--json"}, tail...)
		anchorCode, _, anchorDiagnostic = frontProcess(t, path, args...)
		cause := "approval_missing"
		if len(tail) > 0 {
			cause = "approval_mismatch"
		}
		report := frontReport(t, anchorDiagnostic)
		if anchorCode != 2 || !reflect.DeepEqual(report["refusal"], strictjson.Object{"rule": "QL27", "cause": cause}) {
			t.Fatalf("anchor refusal %d %s", anchorCode, anchorDiagnostic)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("anchor started subject: %v", err)
		}
		if strings.Contains(census(), binary) && !strings.Contains(before, binary) {
			t.Fatal("anchor subject appeared in census")
		}
	}
	parts := strings.Split(approval, ":")
	for i, tail := range [][]string{nil, {"--approve", ""}, {"--approve", strings.Repeat("0", 64) + approval[64:]},
		{"--approve", parts[0] + ":999:" + parts[2] + ":" + parts[3]},
		{"--approve", parts[0] + ":" + parts[1] + ":999:" + parts[3]},
		{"--approve", approval}, {"--approve", approval}} {
		args := append([]string{"grade", subjectPath, "--mode", "live", "--json"}, tail...)
		code, _, diagnostic = frontProcess(t, path, args...)
		cause := "approval_missing"
		want := 2
		if len(tail) > 0 {
			cause = "approval_mismatch"
		}
		if i == 5 {
			cause = "identity_check"
			want = 2
		}
		if i == 6 {
			cause = "nonce_consumed"
		}
		rule := "QL27"
		if i == 5 {
			rule = "QL10"
		}
		report := frontReport(t, diagnostic)
		if code != want || !reflect.DeepEqual(report["refusal"], strictjson.Object{"rule": rule, "cause": cause}) {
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

func frontHookSubject(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	// Linux runners set XDG_CONFIG_HOME, which os.UserConfigDir, and so the
	// store root, prefers over HOME.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if err := os.Mkdir(filepath.Join(home, ".config"), 0700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		if err := os.MkdirAll(filepath.Join(home, "Library", "Application Support"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if err := testexecfile.WriteFile(filepath.Join(dir, "subject"), []byte("#!/bin/sh\nprintf observed\n"), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	s["binary"], s["seed"], s["store"], s["secret"], s["bookkeeping"] = "subject", nil, nil, nil, strictjson.Array{}
	l, isLive := s["live"].(strictjson.Object)
	if !isLive {
		t.Fatal("missing live fixture")
	}
	l["credentials"], l["config_paths"], l["commands"], l["mcp"], l["sync"], l["runbooks"] = strictjson.Array{}, strictjson.Array{"config"}, strictjson.Array{}, "none", "none", strictjson.Array{}
	path := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	return path, home
}

func frontReport(t *testing.T, diagnostic []byte) strictjson.Object {
	t.Helper()
	lines := bytes.Split(bytes.TrimSpace(diagnostic), []byte("\n"))
	v, ok := strictjson.Read(lines[len(lines)-1], strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	report, obj := v.(strictjson.Object)
	if !ok || !obj {
		t.Fatalf("no report: %s", diagnostic)
	}
	return report
}

func TestLiveFrontRealHooks(t *testing.T) {
	t.Run("missing-relay", func(t *testing.T) {
		path := frontBinary(t, "scripted", false)
		subjectPath, _ := frontHookSubject(t)
		code, _, diagnostic := frontProcess(t, path, "grade", subjectPath, "--mode", "live", "--json")
		report := frontReport(t, diagnostic)
		if code != 70 || !reflect.DeepEqual(report["refusal"], strictjson.Object{"rule": "QL29", "cause": "relay_unusable"}) || report["live"] != nil || report["standing"] != "none" {
			t.Fatalf("%d %s", code, diagnostic)
		}
	})
	t.Run("unreadable-home", func(t *testing.T) {
		path := frontBinary(t, "scripted", true)
		subjectPath, home := frontHookSubject(t)
		account := t.TempDir()
		config := filepath.Join(account, "config")
		if err := os.Mkdir(config, 0700); err != nil {
			t.Fatal(err)
		}
		args := []string{"grade", subjectPath, "--mode", "live", "--json", "--seam", "account-home=" + account}
		code, out, diagnostic := frontProcess(t, path, append(args, "--plan-only")...)
		if code != 6 {
			t.Fatalf("%d %s", code, diagnostic)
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
		totals, hasTotals := doc["totals"].(strictjson.Object)
		if !hasTotals {
			t.Fatal("missing plan totals")
		}
		approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
		var pending string
		err = filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasSuffix(entry.Name(), ".pending") {
				if pending != "" {
					t.Fatal("extra pending approval")
				}
				pending = path
			}
			return nil
		})
		if err != nil || pending == "" {
			t.Fatalf("pending missing: %q %v", pending, err)
		}
		if err := os.Chmod(config, 0000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(config, 0700); err != nil {
				t.Error(err)
			}
		})
		code, _, diagnostic = frontProcess(t, path, append(args, "--approve", approval)...)
		report := frontReport(t, diagnostic)
		if code != 70 || !reflect.DeepEqual(report["refusal"], strictjson.Object{"rule": "QL22", "cause": "real_home_unreadable"}) {
			t.Fatalf("%d %s", code, diagnostic)
		}
		if _, err := os.Stat(pending); err != nil {
			t.Fatal("refusal consumed approval", err)
		}
		if err := os.Chmod(config, 0700); err != nil {
			t.Fatal(err)
		}
		code, _, diagnostic = frontProcess(t, path, append(args, "--approve", approval)...)
		if code != 2 || !bytes.Contains(diagnostic, []byte("identity_check")) {
			t.Fatalf("readable twin: %d %s", code, diagnostic)
		}
		if _, err := os.Stat(pending); !os.IsNotExist(err) {
			t.Fatal("twin did not consume", err)
		}
	})
}

func TestRecordingLocationNonce(t *testing.T) {
	engine := frontBinary(t, "scripted", true)
	for _, kind := range []string{"empty", "nonempty", "symlink", "git", "missing-parent", "unwritable"} {
		t.Run(kind, func(t *testing.T) {
			subjectPath, home := frontHookSubject(t)
			raw, err := os.ReadFile(subjectPath)
			if err != nil {
				t.Fatal(err)
			}
			s, e := subject.Parse(raw)
			if e != nil {
				t.Fatal(e)
			}
			liveObject(s["live"])["origin"] = "https://api.example"
			if err = os.WriteFile(subjectPath, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			parent := t.TempDir()
			target := filepath.Join(parent, "set")
			args := []string{"grade", subjectPath, "--mode", "live", "--json", "--record-to", target, "--seam", "account-home=" + t.TempDir()}
			code, out, diag := frontProcess(t, engine, append(args, "--plan-only")...)
			if code != 6 {
				t.Fatalf("plan %d %s", code, diag)
			}
			v, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
			if !ok {
				t.Fatal("plan JSON")
			}
			doc := liveObject(v)
			digest, err := plan.PlanDigest(doc)
			if err != nil {
				t.Fatal(err)
			}
			totals := liveObject(doc["totals"])
			approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
			var pending string
			if err = filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if strings.HasSuffix(path, ".pending") {
					pending = path
				}
				return nil
			}); err != nil || pending == "" {
				t.Fatal("pending", err)
			}
			before, err := os.ReadFile(pending)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "empty", "nonempty":
				if err = os.Mkdir(target, 0700); err != nil {
					t.Fatal(err)
				}
				if kind == "nonempty" {
					if err = os.WriteFile(filepath.Join(target, "foreign"), []byte("foreign"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			case "symlink":
				if err = os.Symlink("absent", target); err != nil {
					t.Fatal(err)
				}
			case "git":
				if err = os.WriteFile(filepath.Join(parent, ".git"), []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
			case "missing-parent":
				if err = os.Remove(parent); err != nil {
					t.Fatal(err)
				}
			case "unwritable":
				if err = os.Chmod(parent, 0500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(parent, 0700); err != nil {
						t.Error(err)
					}
				})
			}
			code, _, diag = frontProcess(t, engine, append(args, "--approve", approval)...)
			report := frontReport(t, diag)
			if code != 2 || !reflect.DeepEqual(report["refusal"], strictjson.Object{"rule": "QL24", "cause": "recording_location"}) {
				t.Fatalf("refusal %d %s", code, diag)
			}
			after, err := os.ReadFile(pending)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("nonce consumed or rewritten", err)
			}
		})
	}
}
