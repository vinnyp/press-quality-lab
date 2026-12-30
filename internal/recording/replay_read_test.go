package recording

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"syscall"
	"testing"
)

var replayFixture = kitpath.Resolve(".", kitpath.Certified) + "/recordings/known-good-get"

const replayOrigin = "http://127.0.0.1:1"

func copyReplayFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir(replayFixture, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(replayFixture, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(root, rel), 0700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(root, rel), data, 0600)
	})
	if err != nil {
		t.Fatal(err)
	}
	assertReplayUsable(t, root)
	return root
}
func assertReplayUsable(t *testing.T, root string) *ReplaySet {
	t.Helper()
	set, err := ReadReplay(root, replayOrigin, "/api")
	if err != nil || set.Unusable != "" || len(set.Digest) != 64 {
		t.Fatalf("passing fixture: %#v %v", set, err)
	}
	return set
}
func editReplayJSON(t *testing.T, root, name string, edit func(map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc)
	data, err = json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err = os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

// This independent digest spelling follows QE2's manifest, without calling the
// production writer or SeedDigest on the expected side.
func completeReplayFixture(t *testing.T, root string) {
	t.Helper()
	manifest := [][]any{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." || rel == "COMPLETE" {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			manifest = append(manifest, []any{rel, "directory", nil})
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		manifest = append(manifest, []any{rel, "file", hex.EncodeToString(sum[:])})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(manifest, func(i, j int) bool {
		return replayTestValue[string](t, manifest[i][0]) < replayTestValue[string](t, manifest[j][0])
	})
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if err = os.WriteFile(filepath.Join(root, "COMPLETE"), []byte(hex.EncodeToString(sum[:])+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
}
func replayExchangeFile(t *testing.T, root string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "exchanges", "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	return "exchanges/" + filepath.Base(files[0])
}

func TestReplayReadSyntheticSets(t *testing.T) {
	base := kitpath.Resolve(".", kitpath.Certified) + "/recordings"
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "definitions" {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			root := filepath.Join(base, e.Name())
			facts, err := os.ReadFile(filepath.Join(root, "facts.json"))
			if err != nil {
				t.Fatal(err)
			}
			var f struct {
				Origin   string `json:"origin"`
				BasePath string `json:"base_path"`
			}
			if err = json.Unmarshal(facts, &f); err != nil {
				t.Fatal(err)
			}
			set, err := ReadReplay(root, f.Origin, f.BasePath)
			if err != nil || set.Unusable != "" {
				t.Fatalf("synthetic set unusable: %#v %v", set, err)
			}
		})
		count++
	}
	if count < 4 {
		t.Fatal("synthetic sets were not inspected")
	}
}

func TestReplayReadUnusable(t *testing.T) {
	rows := []struct {
		name, want string
		change     func(*testing.T, string)
	}{
		{"specification", "schema: facts.json", func(t *testing.T, r string) {
			editReplayJSON(t, r, "facts.json", func(d map[string]any) { d["spec_version"] = "1.1" })
			completeReplayFixture(t, r)
		}},
		// Without COMPLETE, masking is unconfirmed as well as the digest.
		{"noComplete", "missing or malformed COMPLETE", func(t *testing.T, r string) {
			if err := os.Remove(filepath.Join(r, "COMPLETE")); err != nil {
				t.Fatal(err)
			}
		}},
		{"digest", "digest mismatch", func(t *testing.T, r string) {
			editReplayJSON(t, r, "facts.json", func(d map[string]any) { d["date"] = "2026-12-03T12:00:00Z" })
		}},
		{"link", "link or non-regular", func(t *testing.T, r string) {
			if err := os.Rename(filepath.Join(r, "outcomes.json"), filepath.Join(r, "saved")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("saved", filepath.Join(r, "outcomes.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"fifo", "link or non-regular", func(t *testing.T, r string) {
			if err := os.Remove(filepath.Join(r, "outcomes.json")); err != nil {
				t.Fatal(err)
			}
			if err := syscall.Mkfifo(filepath.Join(r, "outcomes.json"), 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{"unlisted", "unlisted recording name", func(t *testing.T, r string) {
			if err := os.WriteFile(filepath.Join(r, "extra"), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{"origin", "upstream differs", func(t *testing.T, r string) {
			editReplayJSON(t, r, "facts.json", func(d map[string]any) { d["origin"] = "http://127.0.0.1:2" })
			completeReplayFixture(t, r)
		}},
		{"base-path", "upstream differs", func(t *testing.T, r string) {
			editReplayJSON(t, r, "facts.json", func(d map[string]any) { d["base_path"] = "/other" })
			completeReplayFixture(t, r)
		}},
		{"schema", "schema: facts.json", func(t *testing.T, r string) {
			editReplayJSON(t, r, "facts.json", func(d map[string]any) { d["extra"] = true })
			completeReplayFixture(t, r)
		}},
		{"missing-outcomes", "missing outcomes.json", func(t *testing.T, r string) {
			if err := os.Remove(filepath.Join(r, "outcomes.json")); err != nil {
				t.Fatal(err)
			}
			completeReplayFixture(t, r)
		}},
		{"outcome-duplicate", "duplicate check outcome", func(t *testing.T, r string) {
			editReplayJSON(t, r, "outcomes.json", func(d map[string]any) { a := replayTestValue[[]any](t, d["outcomes"]); d["outcomes"] = append(a, a[0]) })
			completeReplayFixture(t, r)
		}},
		{"writer-duplicate", "duplicate writer invocation", func(t *testing.T, r string) {
			editReplayJSON(t, r, "facts.json", func(d map[string]any) {
				a := map[string]any{"invocation": map[string]any{"words": []string{"write"}}, "value": "pql-00000000000000000000000000000000"}
				d["per_grade"] = []any{a, a}
			})
			completeReplayFixture(t, r)
		}},
		{"credential-duplicate", "duplicate credential state", func(t *testing.T, r string) {
			editReplayJSON(t, r, replayExchangeFile(t, r), func(d map[string]any) {
				a := replayTestValue[[]any](t, d["credentials"])
				d["credentials"] = append(a, a[0])
			})
			completeReplayFixture(t, r)
		}},
		{"key-file", "key digest differs", func(t *testing.T, r string) {
			name := replayExchangeFile(t, r)
			editReplayJSON(t, r, name, func(d map[string]any) { replayTestValue[map[string]any](t, d["key"])["occurrence"] = 2 })
			completeReplayFixture(t, r)
		}},
		{"unmatched", "class or body contradicts", func(t *testing.T, r string) {
			editReplayJSON(t, r, replayExchangeFile(t, r), func(d map[string]any) { d["class"] = "unmatched" })
			completeReplayFixture(t, r)
		}},
		{"class", "class or body contradicts", func(t *testing.T, r string) {
			editReplayJSON(t, r, replayExchangeFile(t, r), func(d map[string]any) { d["class"] = "remote-failed" })
			completeReplayFixture(t, r)
		}},
		{"no-response", "class or body contradicts", func(t *testing.T, r string) {
			editReplayJSON(t, r, replayExchangeFile(t, r), func(d map[string]any) { d["response"] = nil })
			completeReplayFixture(t, r)
		}},
		{"encoding", "class or body contradicts", func(t *testing.T, r string) {
			editReplayJSON(t, r, replayExchangeFile(t, r), func(d map[string]any) { replayTestValue[map[string]any](t, d["response"])["body_encoding"] = nil })
			completeReplayFixture(t, r)
		}},
		{"interval", "interval contradicts", func(t *testing.T, r string) {
			editReplayJSON(t, r, replayExchangeFile(t, r), func(d map[string]any) { replayTestValue[map[string]any](t, d["interval"])["start_ms"] = 2 })
			completeReplayFixture(t, r)
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			root := copyReplayFixture(t)
			row.change(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil || set == nil || !strings.Contains(set.Unusable, row.want) {
				t.Fatalf("want %q; got %#v %v", row.want, set, err)
			}
		})
	}
}

func TestReplayReadBoundsAndUnreadable(t *testing.T) {
	root := copyReplayFixture(t)
	old := setLimit
	t.Cleanup(func() { setLimit = old })
	setLimit = 100
	set, err := ReadReplay(root, replayOrigin, "/api")
	if err != nil || !strings.Contains(set.Unusable, "bound") {
		t.Fatalf("bound: %#v %v", set, err)
	}
	setLimit = old
	link := filepath.Join(t.TempDir(), "set")
	if err = os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadReplay(link, replayOrigin, "/api"); err == nil {
		t.Fatal("linked set read")
	}
	if _, err = ReadReplay(filepath.Join(root, "missing"), replayOrigin, "/api"); err == nil {
		t.Fatal("missing set read")
	}
	if _, err = ReadReplay(filepath.Join(root, "facts.json"), replayOrigin, "/api"); err == nil {
		t.Fatal("regular-file set read")
	}
}

func TestReplaySchemaSource(t *testing.T) {
	data, err := os.ReadFile(kitpath.Resolve(".", kitpath.Current) + "/schema/recording-set.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err = json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(replaySchemaText), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatal("compiled schema differs from specification")
	}
}

func replayTestValue[T any](t *testing.T, value any) T {
	t.Helper()
	result, ok := value.(T)
	if !ok {
		t.Fatalf("unexpected fixture type %T", value)
	}
	return result
}

func TestReplayReadClassAndOrdering(t *testing.T) {
	for _, row := range []struct {
		name, class string
		status      int
		bound       bool
		want        string
	}{
		{"answered503", "answered", 503, false, "class or body contradicts"},
		{"answered429", "answered", 429, false, "class or body contradicts"},
		{"refused200", "remote-refused", 200, false, "class or body contradicts"},
		{"foreign200", "foreign", 200, false, "class or body contradicts"},
		{"boundBody", "answered", 200, true, "recording schema:"},
		{"failed503", "remote-failed", 503, false, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := copyReplayFixture(t)
			editReplayJSON(t, root, replayExchangeFile(t, root), func(d map[string]any) {
				d["class"] = row.class
				replayTestValue[map[string]any](t, d["response"])["status"] = row.status
				if row.bound {
					d["closed"] = "bound"
				}
			})
			completeReplayFixture(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil || set == nil {
				t.Fatal(set, err)
			}
			if row.want == "" {
				if set.Unusable != "" {
					t.Fatal(set.Unusable)
				}
			} else if !strings.Contains(set.Unusable, row.want) {
				t.Fatal(set.Unusable)
			}
		})
	}
	for _, name := range []string{"positions", "starts", "ordered"} {
		t.Run(name, func(t *testing.T) {
			root := copyReplayFixture(t)
			file := replayExchangeFile(t, root)
			editReplayJSON(t, root, file, func(d map[string]any) {
				i := replayTestValue[map[string]any](t, d["interval"])
				i["start_ms"] = 10
				i["end_ms"] = 20
			})
			first, err := os.ReadFile(filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}
			editReplayJSON(t, root, file, func(d map[string]any) {
				d["position"] = 2
				if name == "positions" {
					d["position"] = 1
				}
				if name == "starts" {
					replayTestValue[map[string]any](t, d["interval"])["start_ms"] = 9
				}
			})
			second, err := os.ReadFile(filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(root, file), append(first, second...), 0600); err != nil {
				t.Fatal(err)
			}
			completeReplayFixture(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"positions": "positions out of order", "starts": "starts out of order", "ordered": ""}[name]
			if want == "" {
				if set.Unusable != "" {
					t.Fatal(set.Unusable)
				}
			} else if !strings.Contains(set.Unusable, want) {
				t.Fatal(set.Unusable)
			}
		})
	}
}

func TestReplayReadRefusalLineBound(t *testing.T) {
	var data []byte
	// Find a refusal by its content, rather than assuming which example holds it.
	paths, err := filepath.Glob(kitpath.Resolve(".", kitpath.Current) + "/examples/recording-set-*.json")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, path := range paths {
		data, err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var d map[string]any
		if err = json.Unmarshal(data, &d); err != nil {
			t.Fatal(err)
		}
		if d["part"] == "refusal" {
			data, err = json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no refusal example")
	}
	for _, count := range []int{1000, 1001} {
		t.Run(map[int]string{1000: "limit", 1001: "over"}[count], func(t *testing.T) {
			root := copyReplayFixture(t)
			if err := os.WriteFile(filepath.Join(root, "refusals.jsonl"), []byte(strings.Repeat(string(data)+"\n", count)), 0600); err != nil {
				t.Fatal(err)
			}
			completeReplayFixture(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil {
				t.Fatal(err)
			}
			if count == 1000 {
				if set.Unusable != "" {
					t.Fatal(set.Unusable)
				}
			} else if set.Unusable != "refusal bound" {
				t.Fatal(set.Unusable)
			}
		})
	}
}

func TestReplayReadsWriterSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "set")
	writer, err := Create(path, true, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})

	names := []string{"facts.json", replayExchangeFile(t, replayFixture), "outcomes.json"}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(replayFixture, name))
		if err != nil {
			t.Fatal(err)
		}
		scan := NoTraffic
		if strings.HasPrefix(name, "exchanges/") {
			scan = Confirmed(data, func() bool { return false })
		}
		if err = writer.Write(name, data, scan); err != nil {
			t.Fatal(err)
		}
	}
	digest, err := writer.Complete()
	if err != nil {
		t.Fatal(err)
	}
	set := assertReplayUsable(t, path)
	if digest != "c5611871f7dba0dce0732c04a4e36a518fafc2a8742ac09dd12a54a83f6f6f63" || set.Digest != digest || len(set.Exchanges) != 1 || len(set.Outcomes) == 0 {
		t.Fatal(set, digest)
	}
}
