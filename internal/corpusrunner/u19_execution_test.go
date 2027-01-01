//go:build scripted

package corpusrunner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	enginestore "github.com/vinnyp/press-quality-lab/internal/store"
)

const liveKit = "../../" + kitpath.Current

// The full real-process corpus runs once in check.sh (KTD14).
func TestLiveReplayCorpus(t *testing.T) {
	if os.Getenv("PQL_LIVE_CORPUS") != "1" {
		t.Skip("full corpus runs in check.sh")
	}
	engine := corpusLiveBinary(t)
	entries, err := os.ReadDir(filepath.Join(liveKit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("empty live/replay corpus")
	}
	count := 0
	for _, entry := range entries {
		source := filepath.Join(liveKit, "cases", entry.Name())
		c := u19Read(t, filepath.Join(source, "case.json"))
		input := object(c["input"])
		mode := input["mode"]
		live := object(input["live"])
		if mode != "live" && mode != "replay" {
			continue
		}
		if mode == "replay" && live["recording"] == "twin" {
			continue
		}
		count++
		t.Run(strings.ReplaceAll(entry.Name(), "-", "_"), func(t *testing.T) {
			form := stringField(input["form"])
			binary := formtest.BuildLive(t, form)
			// BuildLive's directory belongs to this subtest. The suite builder caches
			// compilation, but no path owned by a finished subtest is retained.
			u19Case(t, engine, binary, source, "", "", nil)
		})
	}
	if count == 0 {
		t.Fatal("no live/replay cases evaluated")
	}
}

func u19Read(t testing.TB, path string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := caseassembly.Read(path, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}
func u19Hash(t testing.TB, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func u19Copy(t testing.TB, from, to string) {
	t.Helper()
	raw, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(to, raw, 0700); err != nil {
		t.Fatal(err)
	}
}

func u19Config(t testing.TB, live map[string]any) (fakeapi.Config, map[string]any) {
	t.Helper()
	path := filepath.Join("../../testdata/fake-api", stringField(live["fixture"])+".json")
	raw := u19Read(t, path)
	switches := u19Read(t, "../../testdata/fake-api/switches.json")
	for _, v := range list(live["switches"]) {
		sw := object(v)
		if name, ok := v.(string); ok {
			sw = object(switches[name])
			if sw == nil {
				t.Fatal("unknown API switch", name)
			}
		}
		for _, resource := range list(raw["resources"]) {
			r := object(resource)
			current := object(r["switches"])
			if current == nil {
				current = map[string]any{}
				r["switches"] = current
			}
			for key, value := range sw {
				current[key] = value
			}
		}
	}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var cfg fakeapi.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	// Load constructs issued fixture values as well as validating the input.
	cfgPath := filepath.Join(t.TempDir(), "fixture.json")
	if err := os.WriteFile(cfgPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = fakeapi.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	credential := object(raw["credential"])
	if cfg.Credential.Issued != nil {
		credential["key"] = cfg.Credential.Key
	}
	return cfg, credential
}

func u19Case(t *testing.T, engine, binary, source, set, account string, inherited []string) map[string]any {
	t.Helper()
	c := u19Read(t, filepath.Join(source, "case.json"))
	input := object(c["input"])
	live := object(input["live"])
	mode := stringField(input["mode"])
	cfg, credential := u19Config(t, live)
	root := t.TempDir()
	caseDir := filepath.Join(root, "cases", "current")
	if err := os.MkdirAll(caseDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(caseDir, os.DirFS("../../testdata/live-subject/assets")); err != nil {
		t.Fatal(err)
	}
	subjectPath := filepath.Join(caseDir, stringField(input["subject_file"]))
	u19Copy(t, filepath.Join(source, stringField(input["subject_file"])), subjectPath)
	u19Copy(t, binary, filepath.Join(caseDir, "bin", "subject"))
	// Copy declared assets from the fixture without rewriting subject bytes.
	files, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.IsDir() {
			if err := os.CopyFS(filepath.Join(caseDir, f.Name()), os.DirFS(filepath.Join(source, f.Name()))); err != nil {
				t.Fatal(err)
			}
		}
	}
	subject := u19Read(t, subjectPath)
	values, err := fixtureCredentials(list(object(subject["live"])["credentials"]), list(live["unset"]), credential)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list(object(subject["live"])["credentials"]) {
		if name := stringField(object(v)["env"]); name != "" {
			t.Setenv(name, "")
		}
	}
	for name, value := range values {
		t.Setenv(name, value)
		inherited = append(inherited, value)
	}
	store := t.TempDir()
	t.Setenv("HOME", store)
	t.Setenv("XDG_CONFIG_HOME", store)
	t.Setenv("XDG_STATE_HOME", store)
	t.Setenv("TMPDIR", t.TempDir())
	if err := os.MkdirAll(filepath.Join(store, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	if account == "" {
		account = t.TempDir()
	}
	args := []string{stringField(input["request"]), subjectPath, "--mode", mode, "--json", "--scope", strings.Join(u19Strings(list(input["scope"])), "+")}
	liveStore, err := enginestore.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	absoluteSource, err := filepath.Abs(source)
	if err != nil {
		t.Fatal(err)
	}
	args = append(args, steeringCorpusArgs(input, absoluteSource, caseDir, filepath.Join(liveStore, "steering"))...)
	if name, ok := input["baseline"].(string); ok {
		args = append(args, "--baseline", filepath.Join(source, name))
	}
	var api *fakeapi.Server
	if mode == "live" {
		api = fakeapi.Start(t, cfg, strings.HasPrefix(stringField(object(subject["live"])["origin"]), "https:"))
		defer api.Close()
	}
	seams := list(live["seams"])
	for _, v := range seams {
		s := object(v)
		name := stringField(s["name"])
		value := strings.ReplaceAll(stringField(s["value"]), "{ACCOUNT_HOME}", account)
		if name == "subject-lock" {
			st, err := enginestore.New(liveStore)
			if err != nil {
				t.Fatal(err)
			}
			lock, err := st.LockSubject(subjectPath)
			if err != nil {
				t.Fatal(err)
			}
			if value == "stale" {
				if err := lock.Close(); err != nil {
					t.Fatal(err)
				}
			}
			defer func() {
				if err := lock.Close(); err != nil {
					t.Error(err)
				}
			}()
			continue
		}
		if name == "origin-map" && api != nil {
			value = strings.ReplaceAll(value, "127.0.0.1:0", strings.TrimPrefix(strings.TrimPrefix(api.URL, "http://"), "https://"))
		}
		args = append(args, "--seam", name+"="+value)
	}
	// The account-home is retained even when a case has no explicit seam.
	hasAccount := false
	for _, v := range seams {
		hasAccount = hasAccount || object(v)["name"] == "account-home"
	}
	if !hasAccount {
		args = append(args, "--seam", "account-home="+account)
	}
	if api != nil && len(api.RootPEM) > 0 {
		ca := filepath.Join(t.TempDir(), "root.pem")
		if err := os.WriteFile(ca, api.RootPEM, 0600); err != nil {
			t.Fatal(err)
		}
		args = append(args, "--seam", "tls-root="+ca)
	}
	recordTo := ""
	if mode == "live" && live["replay_twin"] != nil {
		// os.MkdirTemp with an empty dir uses the system temporary directory,
		// independent of a checkout's inherited TMPDIR.
		parent, err := os.MkdirTemp(u19SystemTemp(), "pql-corpus-set-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(parent); err != nil {
				t.Error(err)
			}
		})
		recordTo = filepath.Join(parent, "set")
		set = recordTo
		args = append(args, "--record-to", recordTo)
	}
	if mode == "replay" {
		if live["recording"] != "twin" {
			set = filepath.Join("../../"+kitpath.Current, "recordings", stringField(live["recording"]))
		}
		args = append(args, "--replay-from", set)
	}
	var digest string
	var expectedPlan map[string]any
	if mode == "live" && live["plan"] != nil {
		code, out, diagnostic := u19Process(t, engine, u19PlanArgs(args)...)
		if code != 6 {
			t.Fatalf("plan exit %d: %s", code, diagnostic)
		}
		actual := u19Decode(t, out)
		expected := u19Read(t, filepath.Join(source, stringField(live["plan"])))
		expectedPlan = expected
		expected["nonce"] = actual["nonce"]
		expected["record_to"] = nil
		if recordTo != "" {
			resolved, err := filepath.EvalSymlinks(filepath.Dir(recordTo))
			if err != nil {
				t.Fatal(err)
			}
			expected["record_to"] = filepath.Join(resolved, filepath.Base(recordTo))
		}
		digests := object(expected["digests"])
		digests["binary"] = u19Hash(t, binary)
		digests["relay"] = u19Hash(t, filepath.Join(filepath.Dir(engine), "pql-relay"))
		if digests["mcp_executable"] != nil {
			digests["mcp_executable"] = u19Hash(t, filepath.Join(caseDir, stringField(object(object(subject["live"])["mcp"])["executable"])))
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("stated plan differs\ngot %s\nwant %s", spelling(actual), spelling(expected))
		}
		digest = u19PlanDigest(t, expected)
		if live["plan_only"] == true {
			u19Compare(t, c, nil, code, out, diagnostic, store, set, digest, inherited, resultRules(t, engine))
			return nil
		}
		approvalPlan := expected
		if live["approval"] == "unknown" {
			approvalPlan = clone(t, expected)
			approvalPlan["nonce"] = strings.Repeat("f", 32)
		}
		approvalDigest := u19PlanDigest(t, approvalPlan)
		if live["approval"] == "unknown" {
			digest = approvalDigest
		}
		if live["approval"] == "mismatch" {
			if approvalDigest[0] == '0' {
				approvalDigest = "1" + approvalDigest[1:]
			} else {
				approvalDigest = "0" + approvalDigest[1:]
			}
		}
		switch live["approval"] {
		case "digest", "mismatch", "unknown", "reused":
			totals := object(approvalPlan["totals"])
			args = append(args, "--approve", fmt.Sprintf("%s:%v:%v:%v", approvalDigest, totals["calls"], totals["cost"], approvalPlan["nonce"]))
		case "missing", "not_needed":
		default:
			t.Fatal("unknown approval")
		}
	}
	repeats := 1
	if mode == "replay" && live["recording"] != "twin" {
		repeats = 2
	}
	if live["approval"] == "reused" {
		repeats = 2
	}
	var first, record map[string]any
	for repeat := 0; repeat < repeats; repeat++ {
		code, out, diagnostic := u19Process(t, engine, args...)
		if mode == "live" && live["approval"] == "missing" && expectedPlan != nil {
			shown, err := u19MissingPlan(diagnostic, expectedPlan)
			if err != nil {
				t.Fatal(err)
			}
			digest = u19PlanDigest(t, shown)
		}
		received := append([]string(nil), inherited...)
		if api != nil {
			received = append(received, api.API.ReceivedValues()...)
		}
		var want map[string]any
		if c["kind"] == "judge-checked" {
			want = u19Read(t, filepath.Join(source, "input.json"))
		}
		if live["approval"] == "reused" && repeat == 0 {
			u19Scan(t, store, set, diagnostic, received)
			u19ClearRecords(t, store)
			continue
		}
		record = u19Compare(t, c, want, code, out, diagnostic, store, set, digest, received, resultRules(t, engine))
		if repeat == 0 {
			first = record
		} else if mode == "replay" {
			if err := u19ReplayEqual(first, record); err != nil {
				t.Fatal(err)
			}
		}
		u19ClearRecords(t, store)
	}
	if err := maskTagFault(list(c["covers"]), set); err != nil {
		t.Error(err)
	}
	if mode == "live" && live["replay_twin"] != nil {
		received := append(inherited, api.API.ReceivedValues()...)
		twinSource := filepath.Join(liveKit, "cases", stringField(live["replay_twin"]))
		twin := u19Read(t, filepath.Join(twinSource, "case.json"))
		wantSeams := twinSeams(seams)
		if !reflect.DeepEqual(list(object(object(twin["input"])["live"])["seams"]), wantSeams) {
			t.Fatal("twin seams differ")
		}
		t.Run("twin", func(t *testing.T) { u19Case(t, engine, binary, twinSource, set, account, received) })
	}
	return record
}
func u19SystemTemp() string {
	if runtime.GOOS == "darwin" {
		return "/tmp"
	}
	return "/tmp"
}
func u19Strings(a []any) []string {
	out := []string{}
	for _, v := range a {
		out = append(out, stringField(v))
	}
	return out
}
func u19Decode(t testing.TB, raw []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}
func u19PlanDigest(t testing.TB, plan map[string]any) string {
	t.Helper()
	cmd := exec.Command("python3", "-I", "-B", "-c", `import json,sys; sys.path.insert(0,"../../scripts"); import stated_plan; print(stated_plan.digest(json.load(sys.stdin)))`)
	cmd.Stdin = strings.NewReader(spelling(plan))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("independent plan digest: %v %s", err, out)
	}
	return strings.TrimSpace(string(out))
}
func u19Files(t testing.TB, root string) []string {
	t.Helper()
	paths := []string{}
	if root == "" {
		return paths
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !d.IsDir() {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}
func u19SetDigest(t testing.TB, set string) any {
	t.Helper()
	if set == "" {
		return nil
	}
	seal, err := os.ReadFile(filepath.Join(set, "COMPLETE"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	entries := [][3]any{}
	directories := map[string]bool{}
	for _, path := range u19Files(t, set) {
		name, err := filepath.Rel(set, path)
		if err != nil {
			t.Fatal(err)
		}
		if name == "COMPLETE" {
			continue
		}
		entries = append(entries, [3]any{filepath.ToSlash(name), "file", u19Hash(t, path)})
		for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
			directories[filepath.ToSlash(dir)] = true
		}
	}
	for dir := range directories {
		entries = append(entries, [3]any{dir, "directory", nil})
	}
	sort.Slice(entries, func(i, j int) bool { return corpusString(entries[i][0]) < corpusString(entries[j][0]) })
	raw, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	if string(seal) != digest+"\n" {
		return nil
	}
	return digest
}
func u19Scan(t testing.TB, store, set string, report []byte, values []string) {
	t.Helper()
	paths := append(u19Files(t, store), u19Files(t, set)...)
	if err := scanCorpusFiles(paths, values); err != nil {
		t.Fatal(err)
	}
	for _, value := range values {
		if corpusContainsValue(string(report), value) {
			t.Fatal("unmasked supplied value in report")
		}
	}
}
func u19Records(t testing.TB, store string) []string {
	t.Helper()
	out := []string{}
	for _, path := range u19Files(t, store) {
		if !strings.HasSuffix(path, ".json") {
			continue
		}
		var value any
		if err := caseassembly.Read(path, &value); err != nil {
			t.Fatal(err)
		}
		doc := object(value)
		if _, ok := doc["judge_input"]; ok {
			out = append(out, path)
		}
	}
	return out
}
func u19ClearRecords(t testing.TB, store string) {
	t.Helper()
	for _, path := range u19Records(t, store) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}
func u19Host(t testing.TB) map[string]any {
	t.Helper()
	host := map[string]any{"os_version": nil, "os_build": nil, "arch": nil}
	if runtime.GOOS != "darwin" {
		return host
	}
	for field, key := range map[string]string{"os_version": "kern.osproductversion", "os_build": "kern.osversion", "arch": "hw.machine"} {
		out, err := exec.Command("sysctl", "-n", key).Output()
		s := strings.TrimSuffix(string(out), "\n")
		if err == nil && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 32 {
			host[field] = s
		}
	}
	return host
}
func u19Compare(t *testing.T, c, want map[string]any, code int, out, diagnostic []byte, store, set, digest string, values []string, rules map[string]any) map[string]any {
	t.Helper()
	u19Scan(t, store, set, diagnostic, values)
	expected := clone(t, object(c["expect"]))
	reportWant := object(expected["report"])
	substituteResultRules(reportWant, rules)
	{
		if expected["host"] != "not_determined" {
			expected["host"] = u19Host(t)
		}
		if reportWant["host"] != "not_determined" {
			reportWant["host"] = u19Host(t)
		}
	}
	lines := bytes.Split(bytes.TrimSpace(diagnostic), []byte("\n"))
	report := u19Decode(t, lines[len(lines)-1])
	if expectedLive := object(reportWant["live"]); expectedLive != nil {
		actualLive := object(report["live"])
		if expectedLive["grade_id"] != nil {
			if set != "" {
				expectedLive["grade_id"] = u19Read(t, filepath.Join(set, "facts.json"))["grade_id"]
			} else {
				id := stringField(actualLive["grade_id"])
				if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) {
					t.Fatal("invalid grade id")
				}
				expectedLive["grade_id"] = id
			}
		}
		summary := object(expectedLive["summary"])
		if plan := object(summary["plan"]); plan != nil {
			plan["digest"] = digest
		}
		if summary["recording_digest"] != nil {
			summary["recording_digest"] = u19SetDigest(t, set)
		}
	}
	if fmt.Sprint(code) != fmt.Sprint(expected["exit_code"]) {
		t.Fatalf("exit differs: got %d want %v; %s", code, expected["exit_code"], diagnostic)
	}
	if !reflect.DeepEqual(report, reportWant) {
		t.Fatalf("report differs\ngot %s\nwant %s", spelling(report), spelling(reportWant))
	}
	liveExpect := object(c["live_expect"])
	if !reflect.DeepEqual(report["refusal"], liveExpect["refusal"]) {
		t.Fatal("refusal differs")
	}
	records := u19Records(t, store)
	if c["kind"] == "derivation-only" {
		if len(records) != 0 {
			t.Fatal("derivation stored record")
		}
		return nil
	}
	if len(records) != 1 {
		t.Fatalf("stored record count %d", len(records))
	}
	record := u19Read(t, records[0])
	if err := compareInput(object(record["judge_input"]), want); err != nil {
		t.Fatal(err)
	}
	if record["record_version"] != "2.0" || record["spec_version"] != "2.0" || !reflect.DeepEqual(record["rules"], rules) {
		t.Fatal("stored result identity differs")
	}
	for _, field := range []string{"judge_output", "host", "standing"} {
		if !reflect.DeepEqual(record[field], expected[field]) {
			t.Fatalf("stored %s differs", field)
		}
	}
	if !reflect.DeepEqual(u19Decode(t, out), expected["judge_output"]) {
		t.Fatal("stdout differs")
	}
	if !reflect.DeepEqual(object(record["live"])["summary"], object(report["live"])["summary"]) {
		t.Fatal("record summary differs from report")
	}
	if err := u19Causes(list(object(record["live"])["causes"]), list(liveExpect["causes"])); err != nil {
		t.Fatal(err)
	}
	if object(c["input"])["mode"] == "live" {
		calls := object(object(object(report["live"])["summary"])["cost_report"])
		count := 0
		for _, v := range list(calls["calls"]) {
			r := object(v)
			if object(r["target"])["engine"] == "identity_check" {
				continue
			}
			n, ok := r["calls"].(json.Number)
			if !ok {
				t.Fatal("invalid calls")
			}
			value, err := n.Int64()
			if err != nil {
				t.Fatal(err)
			}
			count += int(value)
		}
		if fmt.Sprint(count) != fmt.Sprint(liveExpect["observed_calls"]) {
			t.Fatalf("observed calls %d want %v", count, liveExpect["observed_calls"])
		}
	}
	if err := exportCopies(corpusExportDirectory(true), stringField(c["id"]), record, nil); err != nil {
		t.Fatal(err)
	}
	return record
}
func u19Causes(got, want []any) error {
	project := func(rows []any) (map[string]any, error) {
		out := map[string]any{}
		for _, v := range rows {
			r := object(v)
			id := stringField(r["check_id"])
			if _, ok := out[id]; ok {
				return nil, fmt.Errorf("duplicate caused check")
			}
			out[id] = r["cause"]
		}
		return out, nil
	}
	a, err := project(got)
	if err != nil {
		return err
	}
	b, err := project(want)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(a, b) {
		return fmt.Errorf("causes differ: got %v want %v", a, b)
	}
	return nil
}
func u19ReplayEqual(a, b map[string]any) error {
	if a == nil || b == nil {
		if a == nil && b == nil {
			return nil
		}
		return fmt.Errorf("repeated replay record presence differs")
	}
	if err := compareInput(object(a["judge_input"]), object(b["judge_input"])); err != nil {
		return err
	}
	if err := u19Causes(list(object(a["live"])["causes"]), list(object(b["live"])["causes"])); err != nil {
		return err
	}
	for _, field := range []string{"judge_output", "host", "standing"} {
		if !reflect.DeepEqual(a[field], b[field]) {
			return fmt.Errorf("repeated replay %s differs", field)
		}
	}
	return nil
}

func TestU19SetDigest(t *testing.T) {
	set := t.TempDir()
	if err := os.Mkdir(filepath.Join(set, "exchanges"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(set, "exchanges", "a.jsonl"), []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Independently computed SHA-256 of the canonical manifest, directory included.
	const want = "c07d88d4933716df7ebafbc1477da102f0d06fd16f02dce1349670b967034653"
	seal := filepath.Join(set, "COMPLETE")
	if err := os.WriteFile(seal, []byte(want+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := u19SetDigest(t, set); got != want {
		t.Fatalf("digest %v want %s", got, want)
	}
	if err := os.WriteFile(filepath.Join(set, "exchanges", "a.jsonl"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := u19SetDigest(t, set); got != nil {
		t.Fatal("changed set retained digest")
	}
}

func TestU19Causes(t *testing.T) {
	a := map[string]any{"check_id": "a", "cause": map[string]any{"cause": "bypass"}}
	b := map[string]any{"check_id": "b", "cause": map[string]any{"cause": "remote_failed"}}
	if err := u19Causes([]any{a, b}, []any{b, a}); err != nil {
		t.Fatal(err)
	}
	for _, rows := range [][]any{{a}, {a, a}, {a, map[string]any{"check_id": "b", "cause": a["cause"]}}} {
		if err := u19Causes(rows, []any{a, b}); err == nil {
			t.Fatal("changed cause set accepted")
		}
	}
}

func TestU19ReplayCauseOrder(t *testing.T) {
	input := u19Read(t, filepath.Join(liveKit, "cases", "case-183", "input.json"))
	a := map[string]any{"check_id": "a", "cause": "bypass"}
	b := map[string]any{"check_id": "b", "cause": "remote_failed"}
	first := map[string]any{"judge_input": input, "live": map[string]any{"causes": []any{a, b}}}
	second := map[string]any{"judge_input": input, "live": map[string]any{"causes": []any{b, a}}}
	if err := u19ReplayEqual(first, second); err != nil {
		t.Fatal(err)
	}
	object(second["live"])["causes"] = []any{a}
	if err := u19ReplayEqual(first, second); err == nil {
		t.Fatal("replay with a missing cause accepted")
	}
}

func u19PlanArgs(args []string) []string {
	out := make([]string, 0, len(args)+1)
	for i := 0; i < len(args); i++ {
		if args[i] == "--baseline" {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return append(out, "--plan-only")
}

func u19Process(t *testing.T, path string, args ...string) (int, []byte, []byte) {
	t.Helper()
	// A grade can run many separately budgeted 30-second timing invocations.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	err := cmd.Run()
	code := 0
	if err != nil {
		if ending, ok := err.(*exec.ExitError); ok {
			code = ending.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	return code, out.Bytes(), diagnostic.Bytes()
}

func TestU19RefusedReplayEqual(t *testing.T) {
	if err := u19ReplayEqual(nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := u19ReplayEqual(nil, map[string]any{}); err == nil {
		t.Fatal("replay changed record presence")
	}
}

func TestU19StoreArray(t *testing.T) {
	store := t.TempDir()
	if err := os.WriteFile(filepath.Join(store, "accepted.json"), []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := u19Records(t, store); len(got) != 0 {
		t.Fatal("non-record list treated as a record")
	}
}

func TestU19PlanFlags(t *testing.T) {
	got := u19PlanArgs([]string{"grade", "subject.json", "--baseline", "named.json", "--json"})
	want := []string{"grade", "subject.json", "--json", "--plan-only"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("plan-only received a grade-only baseline flag")
	}
}

// Read the plan the refused grade showed, independently of its report.
func u19MissingPlan(diagnostic []byte, expected map[string]any) (map[string]any, error) {
	var shown map[string]any
	for _, line := range bytes.Split(diagnostic, []byte("\n")) {
		var candidate map[string]any
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.UseNumber()
		if err := decoder.Decode(&candidate); err == nil && candidate["nonce"] != nil {
			shown = candidate
			break
		}
	}
	if shown == nil {
		return nil, fmt.Errorf("missing approval plan not shown")
	}
	nonce, ok := shown["nonce"].(string)
	if !ok || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(nonce) || nonce == expected["nonce"] {
		return nil, fmt.Errorf("missing approval plan has no fresh nonce")
	}
	want := make(map[string]any, len(expected))
	for name, value := range expected {
		want[name] = value
	}
	want["nonce"] = nonce
	if !reflect.DeepEqual(shown, want) {
		return nil, fmt.Errorf("missing approval stated plan differs")
	}
	return shown, nil
}

func TestU19MissingPlan(t *testing.T) {
	expected := map[string]any{"nonce": strings.Repeat("a", 32), "totals": map[string]any{"cost": "0"}}
	shown := map[string]any{"nonce": strings.Repeat("b", 32), "totals": map[string]any{"cost": "0"}}
	for _, row := range []string{"accepted", "missing", "same_nonce", "changed_plan"} {
		t.Run(row, func(t *testing.T) {
			actual := clone(t, shown)
			switch row {
			case "same_nonce":
				actual["nonce"] = expected["nonce"]
			case "changed_plan":
				object(actual["totals"])["cost"] = "1"
			}
			raw := []byte("Warning: synthetic subject\n" + spelling(actual) + "\nPlan digest: diagnostic\n")
			if row == "missing" {
				raw = nil
			}
			got, err := u19MissingPlan(raw, expected)
			if row == "accepted" {
				if err != nil || !reflect.DeepEqual(got, shown) {
					t.Fatal(got, err)
				}
			} else if err == nil {
				t.Fatal("invalid plan accepted")
			}
		})
	}
}
