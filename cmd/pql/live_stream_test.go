package main

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// TestLiveDeclaredValuesReachCommandStreams exercises declaration registration
// through grade.Run and both outer command writers. The preflight witness runs
// after declarations, before a relay or subject can start; it never registers a
// value itself. This catches registration on a fresh, disconnected masker.
func TestLiveDeclaredValuesReachCommandStreams(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "subject")
	if err := testexecfile.WriteFile(binary, []byte("synthetic executable bytes"), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	s, parseErr := subject.Parse(raw)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	s["binary"], s["seed"], s["store"], s["secret"], s["bookkeeping"] = "subject", nil, nil, nil, strictjson.Array{}
	live, ok := s["live"].(strictjson.Object)
	if !ok {
		t.Fatal("missing live declarations")
	}
	// HTTPS permits a short supplied value; no network operation is performed.
	live["origin"] = "https://api.synthetic.example"
	live["commands"], live["config_paths"], live["mcp"], live["sync"], live["runbooks"] = strictjson.Array{}, strictjson.Array{}, "none", "none", strictjson.Array{}
	live["credentials"] = strictjson.Array{
		strictjson.Object{"env": "SYNTH_STREAM_SECRET", "location": strictjson.Object{"header": "X-Stream-Key", "scheme": nil}, "secret": true, "part_of": nil, "form": strictjson.Object{"prefix": "", "length": strictjson.Number("3"), "alphabet": "alnum"}},
		strictjson.Object{"env": "SYNTH_STREAM_PART", "location": strictjson.Object{"header": "X-Stream-User", "scheme": nil}, "secret": false, "part_of": "SYNTH_STREAM_SECRET", "form": nil},
	}
	live["env"] = strictjson.Object{"SYNTH_STREAM_ENV": "envEight", "SYNTH_STREAM_SHORT": "envSevn"}
	t.Setenv("SYNTH_STREAM_SECRET", "q7Z")
	t.Setenv("SYNTH_STREAM_PART", "part6X")
	path := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	witnessed := false
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		return grade.Dependencies{
			IDs:           func() (int, int) { return 1000, 1000 },
			ReadStoreRoot: func() (string, error) { return filepath.Join(dir, "absent-store"), nil },
			Workspace:     func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(dir, "runs")) },
			LivePreflight: func(*throwaway.Workspace) (string, func() (bool, error), error) {
				witnessed = true
				for _, w := range []io.Writer{o.Output, o.Diagnostic} {
					// A split inside each value also tests the installed writers' carry.
					for _, value := range []string{"q7Z", "part6X", "envEight", "envSevn"} {
						if _, err := io.WriteString(w, "witness="+value[:1]); err != nil {
							return "", nil, err
						}
						if _, err := io.WriteString(w, value[1:]+"\n"); err != nil {
							return "", nil, err
						}
					}
				}
				return "", nil, errors.New("stream witness complete")
			},
		}
	}
	var out, diagnostic bytes.Buffer
	code := run([]string{"grade", path, "--mode", "live"}, strings.NewReader(""), &out, &diagnostic)
	if code != 70 || !witnessed || !strings.Contains(diagnostic.String(), "stream witness complete") {
		t.Fatalf("did not reach stream witness: exit=%d reached=%v stdout=%q stderr=%q", code, witnessed, out.String(), diagnostic.String())
	}
	for name, text := range map[string]string{"stdout": out.String(), "stderr": diagnostic.String()} {
		for _, value := range []string{"q7Z", "part6X", "envEight"} {
			if strings.Contains(text, value) {
				t.Errorf("%s contains raw declared value", name)
			}
			want := fmt.Sprintf("witness=%s\n", strings.Repeat("*", len(value)))
			if !strings.Contains(text, want) {
				t.Errorf("%s missing masked witness %q: %q", name, want, text)
			}
		}
		if !strings.Contains(text, "witness=envSevn\n") {
			t.Errorf("%s missing seven-byte negative control: %q", name, text)
		}
	}
}

// The positive twin reaches the post-consumption boundary with the same nonce.
// Thus an unrelated approval, copy, or declaration guard cannot own this row.
func TestLiveUnresolvedHomeRefusesBeforeConsumption(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	s, parseErr := subject.Parse(raw)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	s["binary"], s["seed"], s["store"], s["secret"], s["bookkeeping"] = "subject", nil, nil, nil, strictjson.Array{}
	live, ok := s["live"].(strictjson.Object)
	if !ok {
		t.Fatal("case-190 subject has no live object")
	}
	live["credentials"], live["commands"], live["config_paths"], live["mcp"], live["sync"], live["runbooks"] = strictjson.Array{}, strictjson.Array{}, strictjson.Array{}, "none", "none", strictjson.Array{}
	path := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(filepath.Join(dir, "subject"), []byte("synthetic executable bytes"), 0700); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "store")
	d := grade.Dependencies{IDs: func() (int, int) { return 1000, 1000 }, ReadStoreRoot: func() (string, error) { return root, nil }, StoreRoot: func() (string, error) { return root, nil }, Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(dir, "runs")) }, Stderr: io.Discard}
	prepareLiveDependencies(commandOptions{Mode: "live"}, &d)
	// The production guard is retained; transport construction is the boundary.
	d.LiveSource = nil
	d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
		return strings.Repeat("b", 64), func() (bool, error) { return false, nil }, nil
	}
	o := grade.Options{Mode: plan.LiveMode, SubjectFile: path, Scope: []string{"conformance"}, PlanOnly: true, JSON: true}
	var output bytes.Buffer
	code, err := grade.Run(o, d, &output)
	if code != 6 || err != nil {
		t.Fatalf("plan: %d %v", code, err)
	}
	value, valid := strictjson.Read(output.Bytes(), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !valid {
		t.Fatal("invalid stated plan")
	}
	doc, ok := value.(strictjson.Object)
	if !ok {
		t.Fatal("stated plan is not an object")
	}
	digest, err := plan.PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	totals, totalsOK := doc["totals"].(strictjson.Object)
	nonce, nonceOK := doc["nonce"].(string)
	if !totalsOK || !nonceOK {
		t.Fatal("stated plan lacks totals or nonce")
	}
	o.PlanOnly = false
	o.Approve = fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], nonce)
	t.Setenv("HOME", "")
	code, err = grade.Run(o, d, io.Discard)
	var refusal *grade.Error
	if code != 70 || !errors.As(err, &refusal) || refusal.Rule != "QL22" || refusal.Cause != "real_home_unreadable" {
		t.Fatalf("unresolved home: %d %v", code, err)
	}
	pending := filepath.Join(root, "approvals", store.NonceDigest(nonce)+".pending")
	if _, err := os.Stat(pending); err != nil {
		t.Fatalf("pending approval lost: %v", err)
	}
	if _, err := os.Stat(strings.TrimSuffix(pending, ".pending") + ".consumed"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("consumed approval appeared: %v", err)
	}
	t.Setenv("HOME", home)
	code, err = grade.Run(o, d, io.Discard)
	if code != 70 || !errors.As(err, &refusal) || refusal.Rule != "QE16" || refusal.Cause != "live source hook required" {
		t.Fatalf("resolvable-home positive control: %d %v", code, err)
	}
	if _, err := os.Stat(pending); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("positive control did not consume: %v", err)
	}
}
