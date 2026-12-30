//go:build scripted

package corpusrunner

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU16aMixedRunbook(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	engine := corpusLiveBinary(t)
	binary := formtest.BuildLive(t, "known_good")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/live-subject/assets")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(filepath.Join(dir, "live-subject"), raw, 0700); err != nil {
		t.Fatal(err)
	}
	read := func(path string) strictjson.Object {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if !ok {
			t.Fatal("invalid JSON", path)
		}
		return walkingObject(v)
	}
	doc := read(filepath.Join("../../", kitpath.Current, "cases/case-306/subject.json"))
	doc["binary"] = "live-subject"
	check := func(dimension, predicate string, expected any) strictjson.Object {
		return strictjson.Object{"dimension": dimension, "predicate": predicate, "path": nil, "expected": expected, "precondition": nil, "exit_codes": nil, "expects_truncation": false, "compares": nil}
	}
	request := func() strictjson.Object {
		return check("flag-conformance", "request_equals", strictjson.Object{"literal": strictjson.Object{"position": 1, "method": "GET", "path": "widgets/a", "query": strictjson.Array{}, "body": nil}})
	}
	// The computation must see both steps' answered exchanges, in their feed.
	argv := strictjson.Array{"/usr/bin/awk", `/"status":200/ { n++ } END { print n - 2 }`}
	computed := check("response-correctness", "exit_code", strictjson.Object{"computation": strictjson.Object{"argv": argv, "budget_seconds": 5, "declared_files": strictjson.Array{}, "captures": strictjson.Array{}, "reads": strictjson.Array{"cli", "tool"}}})
	compared := check("output-conformance", "json_path_equals", strictjson.Object{"literal": "a"})
	compared["path"] = "/id"
	compared["compares"] = strictjson.Object{"steps": strictjson.Array{"cli", "tool"}}
	walkingObject(doc["live"])["runbooks"] = strictjson.Array{strictjson.Object{"name": "mixed", "modes": strictjson.Array{"live", "replay"}, "steps": strictjson.Array{
		strictjson.Object{"name": "cli", "call": strictjson.Object{"words": strictjson.Array{"get", "a"}}, "budget_seconds": 30, "checks": strictjson.Array{request()}},
		strictjson.Object{"name": "tool", "call": strictjson.Object{"tool": "get_item", "arguments": strictjson.Object{"id": "a"}}, "budget_seconds": 30, "checks": strictjson.Array{request(), computed, compared}},
	}}}
	subjectPath := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(subjectPath, strictjson.Write(doc), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	store := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, store)
	}
	if err := os.MkdirAll(filepath.Join(store, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	account := t.TempDir()
	api := fakeapi.Start(t, cfg, false)
	set := filepath.Join(t.TempDir(), "set")
	args := []string{"grade", subjectPath, "--mode", "live", "--record-to", set, "--json", "--seam", "account-home=" + account, "--seam", "origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(api.URL, "http://")}
	code, out, diagnostic := corpusLiveProcess(t, engine, append(args, "--plan-only")...)
	if code != 6 {
		t.Fatalf("plan %d %s %s", code, out, diagnostic)
	}
	stated, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok {
		t.Fatal("invalid plan")
	}
	p := walkingObject(stated)
	if got, ok := walkingObject(p["digests"])["computations"].(strictjson.Array); !ok || len(got) != 0 {
		t.Fatalf("system executable in approval: %v", got)
	}
	digest, err := plan.PlanDigest(p)
	if err != nil {
		t.Fatal(err)
	}
	totals := walkingObject(p["totals"])
	approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], p["nonce"])
	code, out, diagnostic = corpusLiveProcess(t, engine, append(args, "--approve", approval)...)
	if code != 4 {
		t.Fatalf("live %d %s %s", code, out, diagnostic)
	}
	api.Close()
	t.Setenv("LIVE_SUBJECT_API_KEY", "")
	code, out, diagnostic = corpusLiveProcess(t, engine, "grade", subjectPath, "--mode", "replay", "--replay-from", set, "--json", "--seam", "account-home="+account)
	if code != 4 {
		t.Fatalf("replay %d %s %s", code, out, diagnostic)
	}
	seenModes := map[string]bool{}
	err = filepath.WalkDir(store, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		r := read(path)
		input := walkingObject(r["judge_input"])
		if input == nil {
			return nil
		}
		dimensions := map[string]string{}
		for _, value := range walkingArray(input["required"]) {
			c := walkingObject(value)
			if c["record"] == "mixed" {
				dimensions[walkingString(c["id"])] = walkingString(c["dimension"])
			}
		}
		counts := map[string]int{}
		for _, value := range walkingArray(input["evidence"]) {
			e := walkingObject(value)
			invocations := walkingArray(walkingObject(e["observed"])["invocations"])
			if dimensions[walkingString(e["check_id"])] == "" {
				continue
			}
			dimension := dimensions[walkingString(e["check_id"])]
			counts[dimension]++
			if e["outcome"] != "held" {
				return fmt.Errorf("mixed %s: %s", r["mode"], strictjson.Write(e))
			}
			if dimension == "response-correctness" {
				found := false
				for _, value := range invocations {
					found = found || reflect.DeepEqual(walkingObject(value)["computation"], argv)
				}
				if !found || fmt.Sprint(e["expected"]) != "0" {
					return fmt.Errorf("missing in-place computation: %s", strictjson.Write(e))
				}
			}
			if dimension == "output-conformance" {
				n, ok := e["target_size"].(strictjson.Number)
				size, err := strconv.Atoi(string(n))
				if !ok || err != nil || size <= 0 {
					return fmt.Errorf("comparison target missing or empty")
				}
			}
		}
		if !reflect.DeepEqual(counts, map[string]int{"flag-conformance": 2, "response-correctness": 1, "output-conformance": 1}) {
			return fmt.Errorf("mixed checks: %v", counts)
		}
		seenModes[walkingString(r["mode"])] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(seenModes, map[string]bool{"live": true, "replay": true}) {
		t.Fatalf("records: %v", seenModes)
	}
}
