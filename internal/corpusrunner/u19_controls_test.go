package corpusrunner

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestU19FixtureCredentials(t *testing.T) {
	t.Setenv("PQL_SUPPLIED", "ambient")
	declarations := []any{map[string]any{"env": "PQL_SUPPLIED", "secret": true}}
	got, err := fixtureCredentials(declarations, nil, map[string]any{"key": "pql-synthetic-supplied"})
	if err != nil || !reflect.DeepEqual(got, map[string]string{"PQL_SUPPLIED": "pql-synthetic-supplied"}) {
		t.Fatalf("fixture values: %v %v", got, err)
	}
	if _, err := fixtureCredentials(declarations, nil, map[string]any{}); err == nil {
		t.Fatal("missing fixture value used ambient value")
	}
	got, err = fixtureCredentials(declarations, []any{"PQL_SUPPLIED"}, map[string]any{})
	if err != nil || len(got) != 0 {
		t.Fatalf("unset: %v %v", got, err)
	}
}

func TestU19RecordedHeaderScan(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exchange.jsonl")
	supplied := "pql-synthetic-supplied"
	if err := os.WriteFile(path, []byte(`{"part":"exchange","request":{"headers":[["X-Supplied","pqlmasked00000001"]]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := scanCorpusFiles([]string{path}, []string{supplied, ""}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"part":"exchange","request":{"headers":[["X-Supplied","`+supplied+`"]]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := scanCorpusFiles([]string{path}, []string{supplied}); err == nil {
		t.Fatal("unmasked recorded header accepted")
	}
}

func TestU19NormalizedScan(t *testing.T) {
	for _, text := range []string{"abc\x1b[31mdef\tghijklmnop", "YWJj\r\nZGVmZ2hpamtsbW5vcA==", `\u0061\u0062\u0063\u0064\u0065\u0066\u0067\u0068\u0069\u006a\u006b\u006c\u006d\u006e\u006f\u0070`} {
		if !corpusContainsValue(text, "abcdefghijklmnop") {
			t.Fatal("encoded or normalized value missed")
		}
	}
	if corpusContainsValue("pqlmasked00000001", "") {
		t.Fatal("empty value scanned")
	}
}

func TestU19TwinSeams(t *testing.T) {
	seams := []any{}
	for _, name := range []string{"origin-map", "tls-root", "tls-verify-fail", "exchange-bound", "relay-stop", "account-home", "known-fast"} {
		seams = append(seams, map[string]any{"name": name, "value": name})
	}
	got := twinSeams(seams)
	want := []any{map[string]any{"name": "account-home", "value": "account-home"}, map[string]any{"name": "known-fast", "value": "known-fast"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("twin seams: %v", got)
	}
}

func TestU19CheckRunsCorpus(t *testing.T) {
	raw, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "PQL_LIVE_CORPUS=1") || !strings.Contains(string(raw), "-timeout=45m") {
		t.Fatal("check.sh must run the full live corpus with an explicit timeout")
	}
	for _, selection := range []string{"-run '^TestLiveReplayCorpus$/^case_[0-9]*[024]$'", "-run '^TestLiveReplayCorpus$/^case_[0-9]*[135]$'", "-run '^TestLiveReplayCorpus$/^case_[0-9]*[6789]$'", "-skip '^TestLiveReplayCorpus$'"} {
		if !strings.Contains(string(raw), selection) {
			t.Errorf("missing corpus shard selection: %s", selection)
		}
	}

}

func TestU19PlaceholderCredential(t *testing.T) {
	values, err := fixtureCredentials([]any{map[string]any{"env": map[string]any{"placeholder": "variable"}}}, nil, map[string]any{})
	if err != nil || len(values) != 0 {
		t.Fatal("placeholder prevented the engine's declarations refusal")
	}
}

// QT6: forward declared flags without completing or correcting invalid inputs.
func TestSteeringCorpusFlags(t *testing.T) {
	root := t.TempDir()
	source, subject, live := filepath.Join(root, "cases"), filepath.Join(root, "subject"), filepath.Join(root, "live")
	for _, row := range []struct {
		name  string
		input map[string]any
		want  []string
	}{
		{"none", map[string]any{}, nil},
		{"incomplete", map[string]any{"agent": "scripted", "agent_script": "subject.json"}, []string{"--agent", "scripted", "--agent-script", filepath.Join(source, "subject.json")}},
		{"invalid_agent", map[string]any{"agent": "other"}, []string{"--agent", "other"}},
		{"noncanonical_cap", map[string]any{"steering_cap": "1.0"}, []string{"--steering-cap", "1.0"}},
		{"empty_cap", map[string]any{"steering_cap": ""}, []string{"--steering-cap", ""}},
		{"trial_relative", map[string]any{"trial_store": "trials"}, []string{"--trial-store", filepath.Join(subject, "trials")}},
		{"live_root", map[string]any{"trial_store": "{LIVE_STORE_ROOT}"}, []string{"--trial-store", live}},
		{"live_descendant", map[string]any{"trial_store": "{LIVE_STORE_ROOT}/nested/trials"}, []string{"--trial-store", filepath.Join(live, "nested", "trials")}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := steeringCorpusArgs(row.input, source, subject, live); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("flags %v want %v", got, row.want)
			}
		})
	}
}
