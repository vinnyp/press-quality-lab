//go:build scripted

package main_test

import (
	"bytes"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func currentQLRead(t *testing.T, data []byte) strictjson.Object {
	t.Helper()
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok || liveObject(v) == nil {
		t.Fatalf("invalid object: %s", data)
	}
	return liveObject(v)
}

func currentQLReport(t *testing.T, data []byte) strictjson.Object {
	t.Helper()
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		if bytes.HasPrefix(line, []byte(`{"`)) && bytes.Contains(line, []byte(`"report_version"`)) {
			return currentQLRead(t, line)
		}
	}
	t.Fatalf("missing report: %s", data)
	return nil
}

func currentQLFixture(t *testing.T) (string, string, strictjson.Object, string) {
	t.Helper()
	engine := walkingBinary(t)
	binary := formtest.BuildLive(t, "known_good")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/live-subject/assets")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err = testexecfile.WriteFile(filepath.Join(dir, "live-subject"), data, 0700); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile("../../" + kitpath.Current + "/cases/case-182/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	s := currentQLRead(t, data)
	s["subject_file_version"], s["binary"] = "1.5", "live-subject"
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, home)
	}
	if err = os.MkdirAll(filepath.Join(home, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	return engine, filepath.Join(dir, "subject.json"), s, home
}

// QL2 QL5 QL7 QL8 QL9 QL54 QL55 QL58 QL60: a current subject goes
// through actual live collection and replay; both outputs retain live-mode
// isolation, tier and report contracts while using the current rules.
func TestCurrentQLLiveReplay(t *testing.T) {
	engine, path, s, home := currentQLFixture(t)
	// Offline declarations must not omit or alter a live/replay check (QL8/QL9).
	for _, v := range liveArray(s["commands"]) {
		c := liveObject(v)
		c["changes_remote"] = true

		c["takes_arguments"] = true
	}
	s["config_paths"] = strictjson.Array{"unused-offline-config"}
	if err := os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, cfg, false)
	defer api.Close()
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	set := filepath.Join(t.TempDir(), "set")
	account := t.TempDir()
	args := []string{"grade", path, "--mode", "live", "--record-to", set, "--seam", "account-home=" + account, "--seam", "origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(api.URL, "http://")}
	code, out, diag := walkingProcess(t, engine, append(args, "--plan-only", "--json")...)
	if code != 6 {
		t.Fatalf("plan: %d %s %s", code, out, diag)
	}
	report := currentQLReport(t, diag)
	currentQLAssertReport(t, report, "live")
	p := currentQLRead(t, out)
	digest, err := plan.PlanDigest(p)
	if err != nil {
		t.Fatal(err)
	}
	totals := liveObject(p["totals"])
	approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], p["nonce"])
	code, out, diag = walkingProcess(t, engine, append(args, "--approve", approval, "--json")...)
	if code != 4 {
		t.Fatalf("live: %d %s %s", code, out, diag)
	}
	currentQLAssertReport(t, currentQLReport(t, diag), "live")

	if len(api.API.Requests()) < 2 {
		t.Fatal("live collected no subject traffic")
	}
	factsBytes, err := os.ReadFile(filepath.Join(set, "facts.json"))
	if err != nil {
		t.Fatal(err)
	}
	facts := currentQLRead(t, factsBytes)
	if facts["spec_version"] != "2.0" || facts["recording_version"] != "2" {
		t.Fatalf("current set format: %v", facts)
	}
	before := len(api.API.Requests())
	code, out, diag = walkingProcess(t, engine, "grade", path, "--mode", "replay", "--replay-from", set, "--json", "--seam", "account-home="+account)
	if code != 4 {
		t.Fatalf("replay: %d %s %s", code, out, diag)
	}
	currentQLAssertReport(t, currentQLReport(t, diag), "replay")
	code, out, diag = walkingProcess(t, engine, "grade", path, "--mode", "replay", "--replay-from", set, "--seam", "account-home="+account)
	if code != 4 {
		t.Fatalf("text replay: %d %s %s", code, out, diag)
	}
	currentQLAssertScorecard(t, out)
	after, err := os.ReadFile(filepath.Join(set, "facts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, factsBytes) || len(api.API.Requests()) != before {
		t.Fatal("replay changed facts or contacted upstream")
	}
	modes := map[string]int{}
	err = filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(data, []byte(`"judge_input"`)) {
			return nil
		}
		record := currentQLRead(t, data)
		mode := liveString(record["mode"])
		modes[mode]++
		if record["standing"] != "none" {
			t.Errorf("%s record standing: %v", mode, record["standing"])
		}
		input := liveObject(record["judge_input"])
		if input["claimed_tier"] != "live" {
			t.Errorf("%s claimed tier: %v", mode, input["claimed_tier"])
		}
		required := liveArray(input["required"])
		evidence := liveArray(input["evidence"])
		if len(required) != 42 || len(evidence) != 42 {
			t.Fatalf("%s no collected checks", mode)
		}
		targetCount := 0
		for _, v := range evidence {
			c := liveObject(v)
			if c["tier"] != mode {
				t.Errorf("%s evidence tier: %v", mode, c["tier"])
			}
			for _, target := range liveArray(c["targets"]) {
				targetCount++
				if liveObject(target)["tier"] != mode {
					t.Errorf("%s target tier: %v", mode, target)
				}
			}
		}
		if targetCount == 0 {
			t.Fatal("no evidence targets")
		}

		if len(liveArray(liveObject(record["live"])["statements"])) < 2 {
			t.Errorf("%s missing isolation statements", mode)
		}
		summary := liveObject(liveObject(record["live"])["summary"])
		if summary["complete"] != true || len(liveArray(summary["families"])) == 0 {
			t.Errorf("%s incomplete summary: %v", mode, summary)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(modes, map[string]int{"live": 1, "replay": 1}) {
		t.Fatalf("records: %v", modes)
	}
}

func currentQLAssertReport(t *testing.T, r strictjson.Object, mode string) {
	t.Helper()
	if r["report_version"] != "6" || r["mode"] != mode || r["standing"] != "none" || r["offline"] != nil {
		t.Fatalf("%s report envelope: %v", mode, r)
	}
	rules := liveObject(r["rules"])
	for key, want := range map[string]string{"judge": "1.1", "conformance": "2.0", "steering": "1.3"} {
		if liveObject(rules[key])["version"] != want {
			t.Fatalf("%s rules: %v", key, rules)
		}
	}
}
func currentQLAssertScorecard(t *testing.T, out []byte) {
	t.Helper()
	for _, sentence := range []string{"This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only.", "Judge rules digest:", "Conformance rules digest:", "Steering rules digest:", "These rules are not approved:"} {
		if !bytes.Contains(out, []byte(sentence)) {
			t.Fatalf("scorecard lacks %q: %s", sentence, out)
		}
	}
}

// QL9 QL59 LS3: a file without live is refused before any other row, with or
// without the steering scope.
func TestCurrentQLMissingLive(t *testing.T) {
	engine, path, s, _ := currentQLFixture(t)
	delete(s, "live")
	if err := os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"live", "replay", "steering"} {
		t.Run(name, func(t *testing.T) {
			mode := name
			if name == "steering" {
				mode = "live"
			}
			args := []string{"grade", path, "--mode", mode, "--json"}
			if name == "steering" {
				args = append(args, "--scope", "steering")
			}
			if mode == "live" {
				args = append(args, "--plan-only")
			} else {
				args = append(args, "--replay-from", filepath.Join(t.TempDir(), "absent"))
			}
			code, out, diag := walkingProcess(t, engine, args...)
			r := currentQLReport(t, diag)
			if code != 2 || len(out) != 0 || !reflect.DeepEqual(r["refusal"], strictjson.Object{"rule": "QL9", "cause": "live_declarations_missing"}) || r["live"] != nil {
				t.Fatalf("%s missing live: %d %s %s", mode, code, out, diag)
			}
		})
	}
}

// QL5 LS0 LS1: a current mixed run keeps the stored steering form at 1.0,
// while its conformance summary and recording exclude trial exchanges.
func TestCurrentQLMixedSummary(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{15}, 0, false)
	s := steeringRead(t, f.path)
	s["subject_file_version"] = "1.5"
	steeringWrite(t, f.path, s)
	for i, arg := range f.args {
		if arg == "--scope" {
			f.args[i+1] = "conformance+steering"
		}
	}
	script := steeringRead(t, f.script)
	liveObject(liveArray(liveObject(liveArray(liveObject(liveArray(script["launches"])[0])["messages"])[0])["calls"])[0])["name"] = "write_item"
	steeringWrite(t, f.script, script)
	set := filepath.Join(t.TempDir(), "set")
	f.args = append(f.args, "--record-to", set)
	code, out, report, _ := f.run(t, "5.78", true)
	currentQLAssertReport(t, report, "live")
	member := liveObject(report["steering"])
	if code == 70 || code == 2 || member["stop"] != "completed" || member["trials"] != strictjson.Number("1") {
		t.Fatalf("mixed: %d %s %s", code, out, strictjson.Write(report))
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil || len(launches) != 16 || launches[15].Observation == nil {
		t.Fatalf("no collected trial: %v %v", launches, err)
	}
	posts := 0
	for _, r := range f.api.Requests() {
		if r.Method == "POST" {
			posts++
		}
	}
	if posts != 1 {
		t.Fatalf("trial traffic: %d", posts)
	}
	summary := liveObject(liveObject(report["live"])["summary"])
	count := 0
	for _, v := range liveArray(summary["exchanges"]) {
		var n int
		if _, err := fmt.Sscan(fmt.Sprint(liveObject(v)["count"]), &n); err != nil {
			t.Fatal(err)
		}
		count += n
	}
	paths, err := filepath.Glob(filepath.Join(set, "exchanges", "*.jsonl"))
	if err != nil || len(paths) == 0 {
		t.Fatal("no conformance exchanges", err)
	}
	recorded := 0
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte(`"method":"POST"`)) {
			t.Fatal("trial exchange in conformance set")
		}
		recorded += len(bytes.Split(bytes.TrimSpace(raw), []byte{'\n'}))
	}
	if count == 0 || count != recorded {
		t.Fatalf("summary: %d recording: %d", count, recorded)
	}
	records := 0
	err = filepath.WalkDir(os.Getenv("HOME"), func(path string, d fs.DirEntry, err error) error {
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
		if !bytes.Contains(raw, []byte(`"judge_input"`)) {
			return nil
		}
		records++
		doc := currentQLRead(t, raw)
		steering := liveObject(doc["steering"])
		if steering["steering_version"] != "1.0" || len(liveArray(steering["trials"])) != 1 {
			t.Fatalf("stored steering form: %v", steering)
		}
		if !reflect.DeepEqual(liveObject(liveObject(doc["live"])["summary"])["exchanges"], summary["exchanges"]) {
			t.Fatal("stored conformance summary differs")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if records != 1 {
		t.Fatalf("stored mixed records: %d", records)
	}

}

// QL58: offline approval uses its own flag; the live approval is refused
// offline and the offline approval is refused in both relay modes.
func TestCurrentQLApprovalFlags(t *testing.T) {
	engine := walkingBinary(t)
	missing := filepath.Join(t.TempDir(), "absent.json")
	for _, row := range []struct{ mode, flag string }{{"live", "--approve-unconfined"}, {"replay", "--approve-unconfined"}, {"offline", "--approve"}} {
		t.Run(row.mode, func(t *testing.T) {
			args := []string{"grade", missing, "--mode", row.mode, "--json", row.flag}
			if row.flag == "--approve" {
				args = append(args, "unused")
			}
			code, out, diag := walkingProcess(t, engine, args...)
			r := currentQLReport(t, diag)
			if code != 2 || len(out) != 0 || !reflect.DeepEqual(r["refusal"], strictjson.Object{"rule": "QL1", "cause": "mode_usage"}) {
				t.Fatalf("flag mode: %d %s %s", code, out, diag)
			}
		})
	}
	code, out, diag := walkingProcess(t, engine, "grade", missing, "--mode", "offline", "--approve-unconfined", "--json")
	r := currentQLReport(t, diag)
	if code != 2 || len(out) != 0 || r["refusal"] != nil || !bytes.Contains(diag, []byte("subject file")) {
		t.Fatalf("offline approval flag not accepted: %d %s %s", code, out, diag)
	}
}
