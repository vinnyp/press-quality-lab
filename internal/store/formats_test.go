package store_test

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

const formatsRoot = "../../testdata/formats"

func formatBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(formatsRoot, path))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func formatObject(t *testing.T, b []byte) strictjson.Object {
	t.Helper()
	v, ok := strictjson.Read(b, strictjson.Bounds{Bytes: len(b), Depth: 128, NumberChars: 4096, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("invalid fixture JSON")
	}
	o, ok := v.(strictjson.Object)
	if !ok {
		t.Fatal("fixture is not an object")
	}
	return o
}
func formatVersions(t *testing.T, form string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(formatsRoot, form))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	// The independent inventory still names a removed directory.
	for _, line := range strings.Split(string(formatBytes(t, "README.md")), "\n") {
		cols := strings.Split(line, "`")
		if len(cols) != 7 {
			continue
		}
		parts := strings.Split(cols[1], "/")
		if len(parts) == 3 && parts[0] == form && (parts[2] == "sample.json" || parts[2] == "facts.json") {
			if _, err := os.Stat(filepath.Join(formatsRoot, form, parts[1], parts[2])); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// Every preserved byte is inventoried; extra, missing and modified files fail.
func TestFormatDigests(t *testing.T) {
	listed := map[string]bool{}
	for _, line := range strings.Split(string(formatBytes(t, "README.md")), "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cols := strings.Split(line, "`")
		if len(cols) != 7 {
			t.Fatalf("malformed inventory row: %s", line)
		}
		name, want := cols[1], cols[5]
		if listed[name] {
			t.Fatalf("duplicate %s", name)
		}
		listed[name] = true
		if got := fmt.Sprintf("%x", sha256.Sum256(formatBytes(t, name))); got != want {
			t.Errorf("%s digest %s, want %s", name, got, want)
		}
	}
	err := filepath.WalkDir(formatsRoot, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(formatsRoot, path)
		if err != nil {
			return err
		}
		if rel != "README.md" && !listed[filepath.ToSlash(rel)] {
			t.Errorf("file absent from inventory: %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) == 0 {
		t.Fatal("empty inventory")
	}
}

// QS1 and QE4: historical documents use the same reader as commands. Comparing
// every member also detects a reader silently dropping a version's additions.
func TestFormatReaders(t *testing.T) {
	for _, form := range []string{"subject", "baseline"} {
		for _, version := range formatVersions(t, form) {
			t.Run(form+"/"+version, func(t *testing.T) {
				raw := formatBytes(t, filepath.Join(form, version, "sample.json"))
				want := formatObject(t, raw)
				var got strictjson.Object
				if form == "subject" {
					v, err := subject.ParseWithFiles(raw, nil)
					if err != nil {
						t.Fatal(err)
					}
					got = strictjson.Object(v)
				} else {
					got = readFormatBaseline(t, raw, false)
				}
				if !strictjson.EqualJSON(got, want) {
					t.Fatal("reader changed or dropped fixture fields")
				}
				want["unknown_format_member"] = true
				bad := strictjson.Write(want)
				if form == "subject" {
					if _, err := subject.ParseWithFiles(bad, nil); err == nil {
						t.Fatal("accepted unknown member")
					}
				} else {
					readFormatBaseline(t, bad, true)
				}
			})
		}
	}
}
func readFormatBaseline(t *testing.T, raw []byte, reject bool) strictjson.Object {
	t.Helper()
	doc := formatObject(t, raw)
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	name, ok := doc["subject_file_path"].(string)
	if !ok {
		t.Fatal("missing subject path")
	}
	lane := store.BaselineLane(doc)
	dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(name))), "baselines")
	if lane != "offline" {
		dir = filepath.Join(dir, filepath.FromSlash(lane))
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256(raw))), raw, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := store.ReadBaselineLane(root, name, lane)
	if reject {
		if err == nil {
			t.Fatal("accepted forbidden baseline member")
		}
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("reader selected no baseline")
	}
	return got
}

func candidateVersions() []string {
	out := []string{"1", "2", "3"}
	for n := 9; n <= 30; n++ {
		out = append(out, fmt.Sprintf("%d.%d", n/10, n%10))
	}
	return out
}

// A wide version sweep compares production acceptance against folders, rather
// than letting an independently maintained version list conceal a new reader.
func TestFormatVersionCoverage(t *testing.T) {
	for _, form := range []string{"subject", "baseline"} {
		t.Run(form, func(t *testing.T) {
			samples := map[string][]byte{}
			for _, v := range formatVersions(t, form) {
				samples[v] = formatBytes(t, filepath.Join(form, v, "sample.json"))
			}
			for _, version := range candidateVersions() {
				accepted := false
				for _, raw := range samples {
					o := formatObject(t, raw)
					if form == "subject" {
						o["subject_file_version"] = version
						_, err := subject.ParseWithFiles(strictjson.Write(o), nil)
						accepted = accepted || err == nil
					} else {
						o["baseline_version"], o["spec_version"] = version, version
						_, rule := store.ParseBaseline(strictjson.Write(o))
						accepted = accepted || rule == ""
					}
				}
				_, exists := samples[version]
				if accepted != exists {
					t.Errorf("version %s: reader accepts=%v, sample exists=%v", version, accepted, exists)
				}
			}
		})
	}
}

func checkTrialFormat[T store.TrialFile](t *testing.T, form string) {
	t.Helper()
	raw := formatBytes(t, form+"/unversioned/sample.json")
	got, err := store.DecodeTrialFile[T](raw)
	if err != nil {
		t.Fatal(err)
	}
	readStoredTrialFormat(t, form, raw, false)
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	want := formatObject(t, raw)
	actual := formatObject(t, encoded)
	for k, v := range want {
		if !strictjson.EqualJSON(actual[k], v) {
			t.Errorf("%s lost field %s", form, k)
		}
	}
	want["unknown_format_member"] = true
	readStoredTrialFormat(t, form, strictjson.Write(want), true)
	if _, err := store.DecodeTrialFile[T](strictjson.Write(want)); err == nil {
		t.Fatal("accepted unknown member")
	}
}
func TestFormatStoredSteering(t *testing.T) {
	t.Run("launch_record", func(t *testing.T) { checkTrialFormat[store.LaunchRecord](t, "launch-record") })
	t.Run("process_record", func(t *testing.T) { checkTrialFormat[store.ProcessRecord](t, "process-record") })
	t.Run("prompt_sent", func(t *testing.T) { checkTrialFormat[store.PromptSent](t, "prompt-sent") })
	t.Run("observation_record", func(t *testing.T) { checkTrialFormat[store.ObservationRecord](t, "observation-record") })
	t.Run("transcript_line", func(t *testing.T) { checkTrialFormat[store.TranscriptLine](t, "transcript-line") })
	t.Run("transcript_reference", func(t *testing.T) { checkTrialFormat[store.TranscriptReference](t, "transcript-reference") })
	t.Run("deletion_tombstone", func(t *testing.T) { checkTrialFormat[store.DeletionTombstone](t, "deletion-tombstone") })
	t.Run("deletion_list", func(t *testing.T) { checkTrialFormat[store.DeletionList](t, "deletion-list") })
	t.Run("frozen_list", func(t *testing.T) { checkTrialFormat[store.FrozenList](t, "frozen-list") })
	t.Run("pool_sequence", func(t *testing.T) { checkTrialFormat[store.PoolSequence](t, "pool-sequence") })
	t.Run("pool_entry", func(t *testing.T) { checkTrialFormat[store.PoolEntry](t, "pool-entry") })
	t.Run("pool_counts", func(t *testing.T) { checkTrialFormat[store.PoolCounts](t, "pool-counts") })
	t.Run("earlier_pool", func(t *testing.T) { checkTrialFormat[store.EarlierPool](t, "earlier-pool") })
}

// Assemble the published examples without changing their JSON values. COMPLETE
// authenticates the test's directory layout, not an engine-generated recording.
func formatRecording(t *testing.T, version string, edit func(strictjson.Object)) *recording.ReplaySet {
	t.Helper()
	base := "recording/" + version + "/"
	facts := formatObject(t, formatBytes(t, base+"facts.json"))
	if edit != nil {
		edit(facts)
	}
	exchange := formatObject(t, formatBytes(t, base+"exchange.json"))
	key, err := jcs.Digest(exchange["key"])
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"facts.json": strictjson.Write(facts), "outcomes.json": formatBytes(t, base+"outcomes.json"), "exchanges/" + key + ".jsonl": strictjson.Write(exchange)}
	entries := []plan.Entry{{Path: "exchanges", Directory: true}}
	root := t.TempDir()
	for name, data := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, plan.Entry{Path: name, Data: data})
	}
	digest, err := plan.SeedDigest(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "COMPLETE"), []byte(digest+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	origin, ok := facts["origin"].(string)
	if !ok {
		t.Fatal("recording origin is not a string")
	}
	basePath, ok := facts["base_path"].(string)
	if !ok {
		t.Fatal("recording base path is not a string")
	}
	set, err := recording.ReadReplay(root, origin, basePath)
	if err != nil {
		t.Fatal(err)
	}
	return set
}
func TestFormatRecordings(t *testing.T) {
	for _, v := range formatVersions(t, "recording") {
		t.Run(v, func(t *testing.T) {
			got := formatRecording(t, v, nil)
			if got.Unusable != "" {
				t.Fatal(got.Unusable)
			}
			want := formatObject(t, formatBytes(t, "recording/"+v+"/facts.json"))
			if !reflect.DeepEqual(got.Facts, want) {
				t.Fatal("lost recording facts")
			}
			if len(got.Exchanges) != 1 {
				t.Fatal("lost exchange")
			}
			exchange := formatObject(t, formatBytes(t, "recording/"+v+"/exchange.json"))
			key, err := jcs.Digest(exchange["key"])
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Exchanges[key]) != 1 || !strictjson.EqualJSON(got.Exchanges[key][0], exchange) {
				t.Fatal("lost exchange fields, including masks")
			}
			if got := formatRecording(t, v, func(o strictjson.Object) { o["unknown_format_member"] = true }); got.Unusable == "" {
				t.Fatal("accepted unknown member")
			}
		})
	}
	for _, candidate := range candidateVersions() {
		accepted := false
		for _, v := range formatVersions(t, "recording") {
			got := formatRecording(t, v, func(o strictjson.Object) { o["recording_version"] = candidate })
			accepted = accepted || got.Unusable == ""
		}
		exists := false
		for _, v := range formatVersions(t, "recording") {
			exists = exists || v == candidate
		}
		if accepted != exists {
			t.Errorf("recording version %s: accepts=%v sample=%v", candidate, accepted, exists)
		}
	}
}

func readStoredTrialFormat(t *testing.T, form string, raw []byte, reject bool) {
	t.Helper()
	names := map[string]string{"launch-record": "1/launch.json", "process-record": "1/process.json", "prompt-sent": "1/sent.json", "observation-record": "1/observation.json", "transcript-line": "1/transcript.jsonl", "deletion-tombstone": "1/transcript.deleted.json", "frozen-list": "frozen.json", "pool-sequence": "pools.json"}
	name, exists := names[form]
	if !exists {
		return
	} // Components have only the shared decoder.
	root := t.TempDir()
	st, err := store.NewTrialStore(filepath.Join(root, "trials"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	const subjectPath = "/synthetic/subject.json"
	path := filepath.Join(root, "trials", fmt.Sprintf("%x", sha256.Sum256([]byte(subjectPath))), name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if form == "transcript-line" {
		raw = strictjson.Write(formatObject(t, raw))
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var got any
	switch form {
	case "launch-record":
		got, err = st.ReadLaunch(subjectPath, 1)
	case "process-record":
		got, err = st.ReadProcess(subjectPath, 1)
	case "prompt-sent":
		got, err = st.ReadPromptSent(subjectPath, 1)
	case "observation-record":
		got, err = st.ReadObservation(subjectPath, 1)
	case "transcript-line":
		var lines []store.TranscriptLine
		lines, err = st.ReadTranscript(subjectPath, 1)
		if err == nil {
			if len(lines) != 1 {
				t.Fatal("transcript line lost")
			}
			got = lines[0]
		}
	case "deletion-tombstone":
		got, err = st.ReadTombstone(subjectPath, 1)
	case "frozen-list":
		got, err = st.ReadFrozen(subjectPath, 0)
	case "pool-sequence":
		got, err = st.ReadPools(subjectPath)
	}
	if reject {
		if err == nil {
			t.Fatal("stored reader accepted unknown member")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	actual := formatObject(t, encoded)
	for k, v := range formatObject(t, raw) {
		if !strictjson.EqualJSON(actual[k], v) {
			t.Fatalf("stored %s lost %s", form, k)
		}
	}
}

// QR22: successful decoding does not authorize comparing an old offline grade.
func TestFormatOlderOfflineComparison(t *testing.T) {
	for _, v := range formatVersions(t, "baseline") {
		if v == "2.0" {
			continue
		}
		t.Run(v, func(t *testing.T) {
			root := t.TempDir()
			subjectPath := filepath.Join(root, "subject.json")
			raw := formatBytes(t, "subject/1.5/sample.json")
			doc := formatObject(t, raw)
			// No executable is launched. The input reader still verifies its files.
			if err := os.MkdirAll(filepath.Join(root, "bin"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "bin/widgets"), []byte("synthetic"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(root, "seed"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "seed/data.json"), []byte("[]"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(subjectPath, strictjson.Write(doc), 0600); err != nil {
				t.Fatal(err)
			}
			baselinePath := filepath.Join(root, "baseline.json")
			baselineFile := "sample.json"
			if v == "1.3" {
				baselineFile = "offline.json"
			}
			if err := os.WriteFile(baselinePath, formatBytes(t, "baseline/"+v+"/"+baselineFile), 0600); err != nil {
				t.Fatal(err)
			}
			var result grade.Result
			deps := grade.Dependencies{Result: &result, IDs: func() (int, int) { return 1000, 1000 }, Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(root, "workspaces")) }, OfflineApproval: func(grade.Planned) error { t.Fatal("foreign comparison reached approval"); return nil }, Write: func(store.Record) error { return nil }}
			code, err := grade.Run(grade.Options{SubjectFile: subjectPath, Scope: []string{"conformance"}, Baseline: baselinePath}, deps, io.Discard)
			var refusal *grade.Error
			if code != 2 || !errors.As(err, &refusal) || refusal.Rule != "QR22" || refusal.Cause != "baseline_confined" {
				t.Fatalf("code=%d err=%v", code, err)
			}
			if result.Refusal["cause"] != "baseline_confined" {
				t.Fatal(result.Refusal)
			}
		})
	}
}

func TestFormatRecordingCollectionVersions(t *testing.T) {
	versions := formatVersions(t, "recording-spec")
	samples := map[string]strictjson.Object{}
	for _, v := range versions {
		samples[v] = formatObject(t, formatBytes(t, "recording-spec/"+v+"/facts.json"))
	}
	for _, candidate := range candidateVersions() {
		accepted := false
		for _, rv := range formatVersions(t, "recording") {
			got := formatRecording(t, rv, func(o strictjson.Object) { o["spec_version"] = candidate })
			accepted = accepted || got.Unusable == ""
		}
		_, exists := samples[candidate]
		if accepted != exists {
			t.Errorf("collection %s: accepts=%v sample=%v", candidate, accepted, exists)
		}
	}
	for v, facts := range samples {
		t.Run(v, func(t *testing.T) {
			rv, ok := facts["recording_version"].(string)
			if !ok {
				t.Fatal("missing recording version")
			}
			got := formatRecording(t, rv, func(o strictjson.Object) {
				for k := range o {
					delete(o, k)
				}
				for k, value := range facts {
					o[k] = value
				}
			})
			if got.Unusable != "" {
				t.Fatal(got.Unusable)
			}
			if !strictjson.EqualJSON(got.Facts, facts) {
				t.Fatal("lost collection facts")
			}
			invalid := formatRecording(t, rv, func(o strictjson.Object) {
				for k := range o {
					delete(o, k)
				}
				for k, value := range facts {
					o[k] = value
				}
				o["unknown_format_member"] = true
			})
			if invalid.Unusable == "" {
				t.Fatal("accepted forbidden collection member")
			}
		})
	}
}
