package ruleset

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/vinnyp/press-quality-lab/docs/specs"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func cleanInfo(commit string) debug.BuildInfo {
	return debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: commit}, {Key: "vcs.modified", Value: "false"}}}
}

func copyRules(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	err := fs.WalkDir(specs.Files(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(specs.Files(), path)
		if err != nil {
			return err
		}
		files[path] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func approvedBytes(t *testing.T, result Result, names ...string) []byte {
	t.Helper()
	rows := []any{}
	for _, name := range names {
		rows = append(rows, map[string]any{"name": name, "judge": result.Judge, "conformance": result.Conformance, "steering": result.Steering})
	}
	data, err := json.Marshal(map[string]any{"approved": rows})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func answer(t *testing.T, files fs.FS, list []byte, info debug.BuildInfo) Result {
	t.Helper()
	got, err := describe(files, list, info)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// QR4 QR19 QR20
func TestApproval(t *testing.T) {
	files := copyRules(t)
	info := cleanInfo(strings.Repeat("a", 40))
	draft := answer(t, files, []byte(`{"approved":[]}`), info)
	if draft.Name != nil || draft.Reason == nil || *draft.Reason != "no_match" || draft.Commit != strings.Repeat("a", 40) {
		t.Fatalf("draft: %+v", draft)
	}
	list := approvedBytes(t, draft, "rules-1")
	for _, row := range []struct {
		name     string
		mutate   func(fstest.MapFS)
		approved bool
	}{
		{"unchanged", func(fstest.MapFS) {}, true},
		{"rule", func(f fstest.MapFS) {
			f["judge/rulebook.md"].Data = append([]byte("changed\n"), f["judge/rulebook.md"].Data...)
		}, false},
		{"schema", func(f fstest.MapFS) {
			f["judge/schema/judge-input.schema.json"] = &fstest.MapFile{Data: []byte(`{"changed":true}`)}
		}, false},
		{"case", func(f fstest.MapFS) { f["judge/cases/new.json"] = &fstest.MapFile{Data: []byte(`{}`)} }, true},
		{"changes", func(f fstest.MapFS) { f["judge/CHANGES.md"] = &fstest.MapFile{Data: []byte("new changes")} }, true},
		{"case_index", func(f fstest.MapFS) { f["judge/CASES.md"] = &fstest.MapFile{Data: []byte("new cases")} }, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			modified := copyRules(t)
			row.mutate(modified)
			got := answer(t, modified, list, info)
			if row.approved {
				if got.Name == nil || *got.Name != "rules-1" || got.Reason != nil {
					t.Fatalf("approval: %+v", got)
				}
				if got.Judge != draft.Judge || got.Conformance != draft.Conformance || got.Steering != draft.Steering {
					t.Fatal("non-rule changed digest")
				}
			} else if got.Name != nil || got.Reason == nil || *got.Reason != "no_match" {
				t.Fatalf("changed rules: %+v", got)
			}
		})
	}
	t.Run("engine_only", func(t *testing.T) {
		got := answer(t, files, list, cleanInfo(strings.Repeat("b", 40)))
		if got.Name == nil || *got.Name != "rules-1" || got.Commit != strings.Repeat("b", 40) || got.Reason != nil {
			t.Fatalf("engine fix: %+v", got)
		}
	})
	t.Run("modified", func(t *testing.T) {
		dirty := info
		dirty.Settings = append([]debug.BuildSetting(nil), info.Settings...)
		dirty.Settings[1].Value = "true"
		got := answer(t, files, list, dirty)
		if got.Commit != "unknown" || got.Name != nil || got.Reason == nil || *got.Reason != "unknown_commit" {
			t.Fatalf("dirty: %+v", got)
		}
	})
	t.Run("no_vcs", func(t *testing.T) {
		got := answer(t, files, list, debug.BuildInfo{})
		if got.Commit != "unknown" || got.Name != nil || got.Reason == nil || *got.Reason != "unknown_commit" {
			t.Fatalf("no vcs: %+v", got)
		}
	})
	t.Run("last_match", func(t *testing.T) {
		got := answer(t, files, approvedBytes(t, draft, "rules-1", "rules-2"), info)
		if got.Name == nil || *got.Name != "rules-2" || got.Reason != nil {
			t.Fatalf("last match: %+v", got)
		}
	})
}

// QR4
func TestBinaryCommit(t *testing.T) {
	for _, revision := range []string{strings.Repeat("a", 39), strings.Repeat("a", 41), strings.Repeat("A", 40), strings.Repeat("g", 40), strings.Repeat("a", 40) + "\n"} {
		if got := BinaryCommit(cleanInfo(revision)); got != "unknown" {
			t.Errorf("revision %q: %s", revision, got)
		}
	}
	for _, settings := range [][]debug.BuildSetting{nil, {{Key: "vcs.revision", Value: strings.Repeat("a", 40)}}, {{Key: "vcs.modified", Value: "false"}}} {
		if got := BinaryCommit(debug.BuildInfo{Settings: settings}); got != "unknown" {
			t.Errorf("settings: %s", got)
		}
	}
}

// QR20
func TestInvalidList(t *testing.T) {
	files := copyRules(t)
	info := cleanInfo(strings.Repeat("a", 40))
	valid := answer(t, files, []byte(`{"approved":[]}`), info)
	list := approvedBytes(t, valid, "rules-1")
	if _, err := readList(list); err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{
		"not_json": "{", "null": "null", "array": "[]", "missing": "{}", "null_list": `{"approved":null}`,
		"unknown_root": `{"approved":[],"other":true}`, "duplicate_member": `{"approved":[],"approved":[]}`,
		"repeated_name": string(approvedBytes(t, valid, "rules-1", "rules-1")),
		"name":          strings.Replace(string(list), "rules-1", "rules-0", 1),
		"version":       strings.Replace(string(list), `"1.1"`, `"01.1"`, 1),
		"digest":        strings.Replace(string(list), valid.Judge.Digest, strings.Repeat("A", 64), 1),
		"unknown_entry": strings.Replace(string(list), `"name":`, `"other":true,"name":`, 1),
		"unknown_spec":  strings.Replace(string(list), `"digest":`, `"other":true,"digest":`, 1),
		"missing_spec":  strings.Replace(string(list), `"judge":`, `"other":`, 1),
		"null_spec":     strings.Replace(string(list), `"judge":{`, `"judge":null,"other":{`, 1),
	}
	for name, data := range rows {
		t.Run(name, func(t *testing.T) {
			_, err := describe(files, []byte(data), debug.BuildInfo{})
			if err == nil || !strings.Contains(err.Error(), "invalid approved list") {
				t.Fatalf("invalid list must fault before unknown commit: %v", err)
			}
		})
	}
	many := []string{}
	for i := 1; i <= 1025; i++ {
		var one map[string]any
		if err := json.Unmarshal(list, &one); err != nil {
			t.Fatal(err)
		}
		row := requireFixtureType[map[string]any](t, requireFixtureType[[]any](t, one["approved"])[0])
		row["name"] = "rules-" + strings.Repeat("1", i)
		b, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		many = append(many, string(b))
	}
	if _, err := readList([]byte(`{"approved":[` + strings.Join(many, ",") + `]}`)); err == nil {
		t.Fatal("accepted 1025 entries")
	}
}

// QR19
func TestVersionsAndPythonDigest(t *testing.T) {
	got, err := Describe(cleanInfo(strings.Repeat("a", 40)))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ path, label, version string }{
		{"judge/rulebook.md", "Rulebook", JudgeVersion}, {"conformance/collection-rules.md", "Specification", ConformanceVersion}, {"steering/steering-rules.md", "Specification", SteeringVersion},
	} {
		data, err := fs.ReadFile(specs.Files(), row.path)
		if err != nil {
			t.Fatal(err)
		}
		match := regexp.MustCompile(`\*\*` + row.label + ` version:\*\* ` + "`([^`]+)`").FindSubmatch(data)
		if len(match) != 2 || string(match[1]) != row.version {
			t.Fatalf("version mismatch: %s %s", row.path, row.version)
		}
	}
	python := schemaPython(t)
	cmd := exec.Command(python[0], append(python[1:len(python):len(python)], "../../scripts/check-approved.py", "--digests")...)
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Python digest: %v: %s", err, data)
	}
	var identities map[string]Specification
	if err := json.Unmarshal(data, &identities); err != nil {
		t.Fatal(err)
	}
	want := map[string]Specification{"judge": got.Judge, "conformance": got.Conformance, "steering": got.Steering}
	if !reflect.DeepEqual(identities, want) {
		t.Fatalf("independent Python digest differs: got %v want %v", identities, want)
	}
}

// schemaPython is a Python with jsonschema. The gate's jobs have none, so the
// test is skipped there; check.sh runs it with the requirement set.
func schemaPython(t *testing.T) []string {
	t.Helper()
	for _, command := range [][]string{
		{"python3", "-I", "-B"},
		{"uv", "run", "--offline", "--with", "jsonschema==4.23.0", "python", "-I", "-B"},
	} {
		probe := append(command[1:len(command):len(command)], "-c", "import jsonschema")
		if exec.Command(command[0], probe...).Run() == nil {
			return command
		}
	}
	if os.Getenv("PQL_REQUIRE_RECORDING_SCHEMA") == "1" {
		t.Fatal("schema validation required: no Python with jsonschema")
	}
	t.Skip("no Python with jsonschema, directly or in uv's offline cache")
	return nil
}

// QR20 QR21: the list approves by digest, and an approved version's rules
// never change.
func TestApprovalLifecycle(t *testing.T) {
	// QE1

	python := schemaPython(t)
	out, err := exec.Command("sh", "-c", `set -eu; p=$(mktemp -d "${TMPDIR:-/tmp}/pql-ruleset.XXXXXX"); test -n "$p"; printf "%s" "$p"`).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	dir := string(out)
	if !filepath.IsAbs(dir) || dir == "" {
		t.Fatal("scratch repository path is not absolute")
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	files := copyRules(t)
	for name, f := range files {
		path := filepath.Join(dir, "docs/specs", name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, f.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Synthetic", "-c", "user.email=synthetic@users.noreply.github.com"}, args...)...)
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, data)
		}
		return strings.TrimSpace(string(data))
	}
	commit := func() { t.Helper(); git("add", "."); git("commit", "--quiet", "-m", "test: synthetic rules lifecycle") }
	check := func(want string) {
		t.Helper()
		cmd := exec.Command(python[0], append(python[1:len(python):len(python)], "../../scripts/check-approved.py", "--root", dir)...)
		data, err := cmd.CombinedOutput()
		if err != nil || strings.TrimSpace(string(data)) != want {
			t.Fatalf("checker: %v: %s", err, data)
		}
	}
	git("init", "--quiet")
	commit()
	initial := git("rev-parse", "HEAD")
	draft := answer(t, files, files["approved.json"].Data, cleanInfo(initial))
	if draft.Name != nil || draft.Reason == nil || *draft.Reason != "no_match" {
		t.Fatalf("draft: %+v", draft)
	}
	check("nothing approved yet")
	git("tag", "rules-1")
	tagged := answer(t, files, files["approved.json"].Data, cleanInfo(initial))
	if tagged.Name != nil || tagged.Reason == nil || *tagged.Reason != "no_match" {
		t.Fatalf("tag itself must remain draft: %+v", tagged)
	}
	check("nothing approved yet")
	list := approvedBytes(t, draft, "rules-1")
	if err := os.WriteFile(filepath.Join(dir, "docs/specs/approved.json"), list, 0600); err != nil {
		t.Fatal(err)
	}
	commit()
	approvedCommit := git("rev-parse", "HEAD")
	approved := answer(t, files, list, cleanInfo(approvedCommit))
	if approved.Name == nil || *approved.Name != "rules-1" || approved.Commit != approvedCommit || approved.Reason != nil {
		t.Fatalf("approved entry: %+v", approved)
	}
	check("checked 1 approved set(s)")
	if err := os.WriteFile(filepath.Join(dir, "engine.txt"), []byte("engine fix\n"), 0600); err != nil {
		t.Fatal(err)
	}
	commit()
	engineCommit := git("rev-parse", "HEAD")
	fixed := answer(t, files, list, cleanInfo(engineCommit))
	if fixed.Name == nil || *fixed.Name != "rules-1" || fixed.Reason != nil || fixed.Commit != engineCommit || engineCommit == approvedCommit {
		t.Fatalf("engine fix: %+v", fixed)
	}
	check("checked 1 approved set(s)")
	for _, row := range []struct{ folder, file, version string }{
		{"judge", "rulebook.md", JudgeVersion},
		{"conformance", "collection-rules.md", ConformanceVersion},
		{"steering", "steering-rules.md", SteeringVersion},
	} {
		path := filepath.Join(dir, "docs/specs", row.folder, row.file)
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		write := func(text string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
		}
		write(string(original) + "\nA correction.\n")
		data, err := exec.Command(python[0], append(python[1:len(python):len(python)], "../../scripts/check-approved.py", "--root", dir)...).CombinedOutput()
		if want := row.folder + ": changed rules reuse an approved version " + row.version; err == nil || !strings.Contains(string(data), want) {
			t.Fatalf("changed rules of an approved version accepted: %v: %s", err, data)
		}
		write(strings.Replace(string(original), "version:** `"+row.version+"`", "version:** `99.0`", 1) + "\nA correction.\n")
		check("checked 1 approved set(s)")
		write(string(original))
	}
	// An approval that is edited to follow changed rules no longer matches its tag.
	var listing struct {
		Approved []map[string]any `json:"approved"`
	}
	if err := json.Unmarshal(list, &listing); err != nil {
		t.Fatal(err)
	}
	requireFixtureType[map[string]any](t, listing.Approved[0]["judge"])["digest"] = strings.Repeat("a", 64)
	changed, err := json.Marshal(listing)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs/specs/approved.json"), changed, 0600); err != nil {
		t.Fatal(err)
	}
	data, err := exec.Command(python[0], append(python[1:len(python):len(python)], "../../scripts/check-approved.py", "--root", dir)...).CombinedOutput()
	if err == nil || !strings.Contains(string(data), "rules-1: judge version or digest differs from tag's tree") {
		t.Fatalf("edited approval accepted: %v: %s", err, data)
	}
}

// QR20: the actual dirty executable must reject an otherwise matching
// approval. No subject is started; rules are reported before the missing file.
func TestDirtyExecutableApproval(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command("sh", "-c", `set -eu
scratch_dir=$(mktemp -d "${TMPDIR:-/tmp}/pql-dirty-approval.XXXXXX")
[ -n "$scratch_dir" ]
printf '%s' "$scratch_dir"`).Output()
	if err != nil || len(raw) == 0 || !filepath.IsAbs(string(raw)) {
		t.Fatalf("scratch path: %q: %v", raw, err)
	}
	scratch := string(raw)
	t.Cleanup(func() {
		if err := os.RemoveAll(scratch); err != nil {
			t.Error(err)
		}
	})
	clone := filepath.Join(scratch, "repo")
	if out, err := exec.Command("git", "clone", "--quiet", "--no-hardlinks", "--", root, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone: %s: %v", out, err)
	}
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", clone, "-c", "user.name=Synthetic", "-c", "user.email=synthetic@users.noreply.github.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git: %s: %v", out, err)
		}
	}
	identity, err := Describe(cleanInfo(strings.Repeat("a", 40)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "docs/specs/approved.json"), approvedBytes(t, identity, "rules-1"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "docs/specs/approved.json")
	git("commit", "--quiet", "-m", "test: synthetic matching approval")

	for _, dirty := range []bool{false, true} {
		if dirty {
			if err := os.WriteFile(filepath.Join(clone, "dirty-marker"), []byte("uncommitted\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		binary := filepath.Join(scratch, "pql")
		t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
		suitebuild.BuildAt(t, clone, "cmd/pql", "", binary, nil)
		info, err := buildinfo.ReadFile(binary)
		if err != nil {
			t.Fatal(err)
		}
		modified := ""
		for _, setting := range info.Settings {
			if setting.Key == "vcs.modified" {
				modified = setting.Value
			}
		}
		if modified != fmt.Sprint(dirty) {
			t.Fatalf("fixture modified=%s want %t", modified, dirty)
		}
		cmd := exec.Command(binary, "grade", filepath.Join(scratch, "absent.json"), "--json")
		for _, entry := range os.Environ() {
			key, _, _ := strings.Cut(entry, "=")
			if key != "HOME" && key != "XDG_CONFIG_HOME" && key != "TMPDIR" {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		cmd.Env = append(cmd.Env, "HOME="+scratch, "XDG_CONFIG_HOME="+scratch, "TMPDIR="+scratch)
		var diagnostic bytes.Buffer
		cmd.Stderr = &diagnostic
		output, runErr := cmd.Output()
		if runErr == nil {
			t.Fatal("missing subject unexpectedly accepted")
		}
		if len(output) != 0 {
			t.Fatalf("unexpected stdout: %s", output)
		}
		lines := strings.Split(strings.TrimSpace(diagnostic.String()), "\n")
		output = []byte(lines[len(lines)-1])
		var report struct {
			Rules map[string]any `json:"rules"`
		}
		if err := json.Unmarshal(output, &report); err != nil {
			t.Fatalf("report: %s: %s: %v", output, &diagnostic, err)
		}
		if report.Rules == nil {
			t.Fatalf("rules missing: %s", output)
		}
		approved, present := report.Rules["approved"]
		if !present {
			t.Fatal("approval field missing")
		}
		if !dirty {
			if approved != "rules-1" || report.Rules["reason"] != nil || report.Rules["commit"] == "unknown" {
				t.Fatalf("clean matching approval: %v", report.Rules)
			}
		} else {
			if approved != nil {
				t.Fatalf("dirty executable approved: got %v want null", approved)
			}
			if report.Rules["commit"] != "unknown" || report.Rules["reason"] != "unknown_commit" {
				t.Fatalf("dirty identity: %v", report.Rules)
			}
		}
	}
}
