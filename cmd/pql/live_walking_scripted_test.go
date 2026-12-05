//go:build scripted

package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestLiveWalkingScorecard(t *testing.T) {
	testLiveWalkingScorecard(t, "known_good")
}

func TestLiveWalkingScorecardEchoBaseURL(t *testing.T) {
	testLiveWalkingScorecard(t, "echo_base_url")
}

func testLiveWalkingScorecard(t *testing.T, form string) {
	engine := walkingBinary(t)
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
		return liveObject(v)
	}
	caseDir := filepath.Join("../../", kitpath.Active, "cases/case-182")
	subject := read(filepath.Join(caseDir, "subject.json"))
	subject["binary"] = "live-subject"
	subjectPath := filepath.Join(dir, "subject.json")
	if err = os.WriteFile(subjectPath, strictjson.Write(subject), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	storeRoot := t.TempDir()
	realHome := os.Getenv("HOME")
	t.Setenv("HOME", storeRoot)
	t.Setenv("XDG_CONFIG_HOME", storeRoot)
	// The command's durable store uses XDG_STATE_HOME.
	t.Setenv("XDG_STATE_HOME", storeRoot)
	if err = os.MkdirAll(filepath.Join(storeRoot, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	account := t.TempDir()
	preimages := read(filepath.Join(caseDir, "preimages.json"))
	expected := liveObject(read(filepath.Join(caseDir, "case.json"))["expect"])
	expectedChecks := map[string]strictjson.Object{}
	for _, v := range liveArray(liveObject(expected["judge_output"])["checks"]) {
		c := liveObject(v)
		expectedChecks[liveString(c["id"])] = c
	}
	wantIDs := map[string]bool{}
	for id, v := range preimages {
		pre := liveObject(v)
		family := pre["family"]
		if family == "discovery" || family == "bare" || (family == "byte_bound" || family == "determinism") && reflect.DeepEqual(liveObject(pre["invocation"])["words"], strictjson.Array{"list"}) {
			wantIDs[id] = true
		}
	}
	if len(wantIDs) != 4 {
		t.Fatalf("skeleton IDs=%v", wantIDs)
	}
	var first []byte
	var requestCounts []int
	var setPaths []string
	recordPaths := map[string]string{}
	for repeat := range 2 {
		api := fakeapi.Start(t, cfg, false)
		recordPath := filepath.Join(t.TempDir(), "set")
		setPaths = append(setPaths, recordPath)
		args := []string{"grade", subjectPath, "--record-to", recordPath, "--mode", "live", "--json", "--seam", "account-home=" + account, "--seam", "origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(api.URL, "http://")}
		code, out, diagnostic := walkingProcess(t, engine, append(args, "--plan-only")...)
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
		doc = liveObject(v)
		parent, err := filepath.EvalSymlinks(filepath.Dir(recordPath))
		if err != nil {
			t.Fatal(err)
		}
		if doc["record_to"] != filepath.Join(parent, filepath.Base(recordPath)) {
			t.Fatal("recording location missing from approved plan")
		}
		planPath := filepath.Join(t.TempDir(), "stated-plan.json")
		if err := os.WriteFile(planPath, out, 0600); err != nil {
			t.Fatal(err)
		}
		digest, err := plan.PlanDigest(doc)
		if err != nil {
			t.Fatal(err)
		}
		totals := liveObject(doc["totals"])
		approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
		code, out, diagnostic = walkingProcess(t, engine, append(args, "--approve", approval)...)
		for _, stream := range [][]byte{out, diagnostic} {
			if bytes.Contains(stream, []byte(cfg.Credential.Key)) || bytes.Contains(stream, []byte("pql-synthetic-")) {
				t.Fatal("raw supplied credential in command stream")
			}
		}
		if code != 70 {
			t.Fatalf("grade %d %s %s", code, out, diagnostic)
		}
		// The typed unbuilt-family scaffold alone preserves completed skeleton
		// outcomes. Other non-relay ends must publish no judge record.
		if !bytes.Contains(diagnostic, []byte("QE16")) || !bytes.Contains(diagnostic, []byte("decision unavailable")) {
			t.Fatalf("missing typed fault: %s", diagnostic)
		}
		v, ok = strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
		if !ok {
			t.Fatalf("no scorecard: %s %s", out, diagnostic)
		}
		seen := map[string]bool{}
		for _, v := range liveArray(liveObject(v)["checks"]) {
			c := liveObject(v)
			id := liveString(c["id"])
			if wantIDs[id] {
				seen[id] = true
				if !reflect.DeepEqual(c, expectedChecks[id]) {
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
		for _, file := range []string{"facts.json", "outcomes.json"} {
			if _, err := os.Stat(filepath.Join(recordPath, file)); err != nil {
				t.Fatal(err)
			}
		}
		entries, err := os.ReadDir(filepath.Join(recordPath, "exchanges"))
		if err != nil || len(entries) == 0 {
			t.Fatal(entries, err)
		}
		if _, err := os.Stat(filepath.Join(recordPath, "COMPLETE")); !os.IsNotExist(err) {
			t.Fatal("scaffold fault kept COMPLETE", err)
		}
		t.Run("schemas", func(t *testing.T) {
			t.Setenv("HOME", realHome)
			fakeapi.ValidateRecordingSchema(t, "../../scripts/validate-engine-stated-plan.py", planPath)
			fakeapi.ValidateRecordingSchema(t, "../../scripts/check-recordings.py", recordPath)
		})
		// The identity probe is engine traffic and is excluded from exchanges.
		requests := api.API.Requests()
		if len(requests) < 2 {
			t.Fatalf("no subject requests: %v", requests)
		}
		requestCounts = append(requestCounts, len(requests)-1)
		api.Close()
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
			record := liveObject(doc)
			recordPaths[liveString(liveObject(record["live"])["grade_id"])] = path
			if record["mode"] != "live" || record["exit_code"] != strictjson.Number("70") || liveObject(liveObject(record["live"])["summary"])["complete"] != false {
				return fmt.Errorf("invalid live record envelope")
			}
			summary := liveObject(liveObject(record["live"])["summary"])
			wantExchanges := strictjson.Array{strictjson.Object{"class": "answered", "count": strictjson.Number(fmt.Sprint(requestCounts[0]))}}
			if !reflect.DeepEqual(summary["exchanges"], wantExchanges) {
				return fmt.Errorf("exchange summary %v want %v", summary["exchanges"], wantExchanges)
			}
			families := map[string]strictjson.Object{}
			for _, v := range liveArray(summary["families"]) {
				f := liveObject(v)
				families[liveString(f["family"])] = f
			}
			for _, family := range []string{"discovery", "bare", "byte_bound", "determinism"} {
				want := strictjson.Object{"family": family, "judged": strictjson.Number("1"), "not_measured": strictjson.Number("0")}
				if family == "byte_bound" {
					want["judged"] = strictjson.Number("5")
				}
				if family == "determinism" {
					want["judged"] = strictjson.Number("3")
				}
				if family == "bare" {
					want["judged"], want["not_measured"] = strictjson.Number("0"), strictjson.Number("1")
				}
				if !reflect.DeepEqual(families[family], want) {
					return fmt.Errorf("family %s summary %v want %v", family, families[family], want)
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
	if !reflect.DeepEqual(requestCounts, []int{requestCounts[0], requestCounts[0]}) {
		t.Fatalf("unequal API request counts: %v", requestCounts)
	}
	if len(judgeInputs) != 2 {
		t.Fatalf("stored judge inputs: %d", len(judgeInputs))
	}
	if form == "known_good" && !reflect.DeepEqual(judgeInputs[0], judgeInputs[1]) {
		t.Fatal("two runs did not store equal judge inputs")
	}

	for i, set := range setPaths {
		row := "Alias"
		if i == 1 {
			row = "Relative"
		}
		t.Run(row, func(t *testing.T) {
			facts := read(filepath.Join(set, "facts.json"))
			id := liveString(facts["grade_id"])
			recordPath, exists := recordPaths[id]
			if !exists || id == "" {
				t.Fatal("grade record not paired", id, recordPaths)
			}
			physical, err := filepath.EvalSymlinks(set)
			if err != nil {
				t.Fatal(err)
			}
			alias := filepath.Join(t.TempDir(), "alias")
			if err = os.Symlink(filepath.Dir(set), alias); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(alias, filepath.Base(set))
			if row == "Relative" {
				t.Chdir(alias)
				target = filepath.Base(set)
			}
			code, out, diagnostic := walkingProcess(t, engine, "delete-recording", target, "--with-live")
			if code != 0 {
				t.Fatalf("physical deletion %d %s %s", code, out, diagnostic)
			}
			if _, err = os.Stat(recordPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("physical grade record remains", err)
			}
			if _, err = os.Lstat(set); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("physical grade set remains", err)
			}
			parent, err := throwaway.RunParent()
			if err != nil {
				t.Fatal(err)
			}
			if err = recording.VisitStarted(parent, func(s recording.Started) (bool, error) {
				if s.Directory == physical {
					t.Error("physical grade registry remains", s)
				}
				return false, nil
			}, true); err != nil {
				t.Fatal(err)
			}
		})
	}

}

func liveObject(v any) strictjson.Object {
	m, ok := v.(strictjson.Object)
	if !ok {
		return nil
	}
	return m
}
func liveArray(v any) strictjson.Array {
	a, ok := v.(strictjson.Array)
	if !ok {
		return nil
	}
	return a
}
func liveString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}
func walkingBinary(t *testing.T) string {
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
func walkingProcess(t *testing.T, path string, args ...string) (int, []byte, []byte) {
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

// TestLiveWalkingRelayStop verifies publication after a real transport end;
// every check left undecided by QL42's earlier steps gets the relay-end cause.
func TestLiveWalkingRelayStop(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLive(t, "known_good")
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
	raw, err := os.ReadFile(filepath.Join("../../", kitpath.Active, "cases/case-182/subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok {
		t.Fatal("subject JSON")
	}
	subject := liveObject(v)
	subject["binary"] = "live-subject"
	path := filepath.Join(dir, "subject.json")
	if err = os.WriteFile(path, strictjson.Write(subject), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, cfg, false)
	defer api.Close()
	root := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, root)
	}
	if err = os.MkdirAll(filepath.Join(root, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	args := []string{"grade", path, "--mode", "live", "--json", "--seam", "account-home=" + t.TempDir(), "--seam", "origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(api.URL, "http://"), "--seam", "relay-stop=2"}
	code, out, diagnostic := walkingProcess(t, engine, append(args, "--plan-only")...)
	if code != 6 {
		t.Fatalf("plan %d %s %s", code, out, diagnostic)
	}
	v, ok = strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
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
	code, out, diagnostic = walkingProcess(t, engine, append(args, "--approve", approval)...)
	if code != 70 {
		t.Fatalf("grade %d %s %s", code, out, diagnostic)
	}
	v, ok = strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok || len(liveArray(liveObject(v)["checks"])) == 0 {
		t.Fatalf("missing judge output: %s %s", out, diagnostic)
	}
	for _, stream := range [][]byte{out, diagnostic} {
		if bytes.Contains(stream, []byte(cfg.Credential.Key)) || bytes.Contains(stream, []byte("pql-synthetic-")) {
			t.Fatal("raw credential in command stream")
		}
	}
	records := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(raw, []byte("judge_input")) {
			return nil
		}
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if !ok {
			return fmt.Errorf("record JSON")
		}
		record := liveObject(v)
		records++
		live := liveObject(record["live"])
		if record["exit_code"] != strictjson.Number("70") || liveObject(live["summary"])["complete"] != false {
			return fmt.Errorf("relay end envelope: %v", record)
		}
		causes := liveArray(live["causes"])
		if len(causes) == 0 {
			return fmt.Errorf("missing relay causes")
		}
		for _, value := range causes {
			c := liveObject(value)
			want := "relay_fault"
			// This check has no live command entry, so QL12 decides at step 4.
			if c["check_id"] == "b7dbe8f631053f31330965c4d969d1f7ccc83099d2579c1667b7c9e6ea963c64" {
				want = "placeholder_unfilled"
			}
			if c["cause"] != want {
				return fmt.Errorf("wrong undecided cause: %v", c)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if records != 1 {
		t.Fatalf("stored records=%d", records)
	}
}
