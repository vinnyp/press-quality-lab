//go:build scripted

package corpusrunner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestLiveWalkingCorpus(t *testing.T) {
	for _, form := range []string{"known_good", "real_home"} {
		t.Run(form, func(t *testing.T) { liveWalkingCorpus(t, form) })
	}
}

func TestU16aAuthoredWalkingCorpus(t *testing.T) {
	for _, id := range []string{"case-294", "case-296", "case-298", "case-300", "case-302", "case-306", "case-384", "case-386", "case-529", "case-533", "case-647"} {
		t.Run(strings.ReplaceAll(id, "-", "_"), func(t *testing.T) { liveWalkingCase(t, "known_good", id) })
	}
}

func TestU16aMCPWalkingCorpus(t *testing.T) {
	liveWalkingCase(t, "known_good", "case-184")
}

func liveWalkingCorpus(t *testing.T, form string) {
	liveWalkingCase(t, form, "case-182")
}

func liveWalkingCase(t *testing.T, form, caseID string) {
	t.Setenv("TMPDIR", t.TempDir())
	engine := corpusLiveBinary(t)
	binary := formtest.BuildLive(t, form)
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/live-subject/assets")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "live-subject"), b, 0700); err != nil {
		t.Fatal(err)
	}
	read := func(name string) strictjson.Object {
		t.Helper()
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if !ok {
			t.Fatal(name)
		}
		return walkingObject(v)
	}
	caseDir := filepath.Join("../../", kitpath.Active, "cases", caseID)
	subjectDoc := read(filepath.Join(caseDir, "subject.json"))
	for _, computation := range subject.Computations(subject.File(subjectDoc)) {
		argv := walkingArray(computation["argv"])
		if len(argv) > 0 && filepath.IsAbs(walkingString(argv[0])) {
			t.Skip("QL21 requires approved digests for computation copies; QL26 excludes absolute executable digests; owner decision required")
		}
	}
	subjectDoc["binary"] = "live-subject"
	subjectPath := filepath.Join(dir, "subject.json")
	if err = os.WriteFile(subjectPath, strictjson.Write(subjectDoc), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	storeRoot := t.TempDir()
	t.Setenv("HOME", storeRoot)
	t.Setenv("XDG_CONFIG_HOME", storeRoot)
	// The command's durable store uses XDG_STATE_HOME.
	t.Setenv("XDG_STATE_HOME", storeRoot)
	if err = os.MkdirAll(filepath.Join(storeRoot, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	account := t.TempDir()
	preimages := read(filepath.Join(caseDir, "preimages.json"))
	expected := walkingObject(read(filepath.Join(caseDir, "case.json"))["expect"])
	wantCode := fmt.Sprint(expected["exit_code"])
	expectedChecks := map[string]strictjson.Object{}
	for _, v := range walkingArray(walkingObject(expected["judge_output"])["checks"]) {
		c := walkingObject(v)
		expectedChecks[walkingString(c["id"])] = c
	}
	wantIDs := map[string]bool{}
	for id := range preimages {
		wantIDs[id] = true
	}
	var first []byte
	for repeat := range 2 {
		api := fakeapi.Start(t, cfg, false)
		recordPath := filepath.Join(t.TempDir(), "set")
		args := []string{"grade", subjectPath, "--mode", "live", "--record-to", recordPath, "--json", "--seam", "account-home=" + account, "--seam", "origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(api.URL, "http://")}
		code, out, diagnostic := corpusLiveProcess(t, engine, append(args, "--plan-only")...)
		if code != 6 {
			t.Fatalf("plan %d %s %s", code, out, diagnostic)
		}
		var doc strictjson.Object
		if err = json.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		v, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
		if !ok {
			t.Fatal("plan")
		}
		doc = walkingObject(v)
		digest, err := plan.PlanDigest(doc)
		if err != nil {
			t.Fatal(err)
		}
		totals := walkingObject(doc["totals"])
		approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
		code, out, diagnostic = corpusLiveProcess(t, engine, append(args, "--approve", approval)...)
		if fmt.Sprint(code) != wantCode {
			t.Fatalf("grade %d %s %s", code, out, diagnostic)
		}
		if bytes.Contains(diagnostic, []byte("decision unavailable")) {
			t.Fatalf("generated family still stopped: %s", diagnostic)
		}
		v, ok = strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
		if !ok {
			t.Fatalf("no scorecard: %s %s", out, diagnostic)
		}
		seen := map[string]bool{}
		for _, v := range walkingArray(walkingObject(v)["checks"]) {
			c := walkingObject(v)
			id := walkingString(c["id"])
			if wantIDs[id] {
				seen[id] = true
				if form == "real_home" {
					if c["result"] != "unobserved" || c["reason"] != "precondition_unmet" {
						t.Fatalf("home guard did not decide check: %v", c)
					}
				} else if !reflect.DeepEqual(c, expectedChecks[id]) {
					t.Fatalf("check %s got %v want %v", id, c, expectedChecks[id])
				}
			}
		}
		if !reflect.DeepEqual(seen, wantIDs) {
			t.Fatalf("skeleton missing: %v", seen)
		}
		if repeat == 0 {
			first = append([]byte(nil), out...)
		} else if !bytes.Equal(first, out) {
			t.Fatalf("unequal judge records:\n%s\n%s", first, out)
		}
		api.Close()
		if repeat == 0 && form == "known_good" {
			t.Run("recorded_replay", func(t *testing.T) {
				twin := walkingString(walkingObject(walkingObject(read(filepath.Join(caseDir, "case.json"))["input"])["live"])["replay_twin"])
				want := walkingObject(walkingObject(read(filepath.Join("../../", kitpath.Active, "cases", twin, "case.json"))["expect"])["judge_output"])
				t.Setenv("LIVE_SUBJECT_API_KEY", "")
				code, out, diagnostic := corpusLiveProcess(t, engine, "grade", subjectPath, "--mode", "replay", "--replay-from", recordPath, "--json", "--seam", "account-home="+account)
				if fmt.Sprint(code) != wantCode {
					t.Fatalf("replay %d %s %s", code, out, diagnostic)
				}
				v, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
				if !ok || !reflect.DeepEqual(walkingObject(v)["checks"], want["checks"]) {
					t.Fatalf("replay checks differ: got %s want %s", out, strictjson.Write(want))
				}
			})
		}
		if form == "known_good" && caseID == "case-182" {
			assertWalkingRecordingParity(t, recordPath)
			if repeat == 0 {
				t.Run("replay", func(t *testing.T) { assertWalkingReplay(t, engine, subjectPath, account) })
			}
		}
	}
	found := false
	var judgeInputs []any
	if err := filepath.WalkDir(storeRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if bytes.Contains(raw, []byte("judge_input")) {
			found = true
			doc, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
			if !ok {
				return fmt.Errorf("invalid stored record")
			}
			record := walkingObject(doc)
			if record["mode"] == "replay" {
				return nil
			}
			if record["mode"] != "live" || fmt.Sprint(record["exit_code"]) != wantCode || walkingObject(walkingObject(record["live"])["summary"])["complete"] != true {
				return fmt.Errorf("invalid live record envelope")
			}
			if form == "real_home" {
				causes := walkingArray(walkingObject(record["live"])["causes"])
				evidence := walkingArray(walkingObject(record["judge_input"])["evidence"])
				wantCauses := strictjson.Array{}
				for _, v := range evidence {
					e := walkingObject(v)
					if e["outcome"] != "not_observed" || e["reason"] != "precondition_unmet" {
						return fmt.Errorf("home change did not decide every check")
					}
					wantCauses = append(wantCauses, strictjson.Object{"check_id": e["check_id"], "cause": "real_home_changed", "exchange": nil})
				}
				if !reflect.DeepEqual(causes, wantCauses) {
					return fmt.Errorf("home change cause list differs: %v", causes)
				}
				actions := walkingArray(record["next_actions"])
				count := 0
				for _, v := range actions {
					a := walkingObject(v)
					if a["check_id"] == nil {
						continue
					}
					count++
					if a["action"] != "Cause: real_home_changed. Paths relative to home: .local/share/live-subject/store.json. Stop every other user of the real subject during the grade, check that the subject finds its home, config and store only through HOME and the XDG variables, and grade again." {
						return fmt.Errorf("home change action lacks its relative path: %v", a)
					}
				}
				if count != len(evidence) {
					return fmt.Errorf("home actions do not cover every check")
				}
			}
			judgeInputs = append(judgeInputs, record["judge_input"])
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("grade record was not stored")
	}
	if form == "real_home" {
		if _, err := os.Stat(filepath.Join(account, ".local/share/live-subject/store.json")); err != nil {
			t.Fatal("subject did not exercise account-home seam:", err)
		}
	}
	if len(judgeInputs) != 2 || !reflect.DeepEqual(judgeInputs[0], judgeInputs[1]) {
		t.Fatal("two runs did not store equal judge inputs")
	}

}

func walkingObject(v any) strictjson.Object {
	m, ok := v.(strictjson.Object)
	if !ok {
		return nil
	}
	return m
}
func walkingArray(v any) strictjson.Array {
	a, ok := v.(strictjson.Array)
	if !ok {
		return nil
	}
	return a
}
func walkingString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}
func corpusLiveBinary(t *testing.T) string {
	t.Helper()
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
	path := filepath.Join(dir, "pql")
	suitebuild.Build(t, "cmd/pql", "scripted", path)
	suitebuild.Build(t, "cmd/pql-relay", "scripted", filepath.Join(dir, "pql-relay"))
	return path
}
func corpusLiveProcess(t *testing.T, path string, args ...string) (int, []byte, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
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
