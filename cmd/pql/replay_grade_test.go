package main

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestReplayCommandFlags(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	saved := runGrade
	t.Cleanup(func() { runGrade = saved })
	for _, row := range []struct {
		name  string
		flags []string
		valid bool
	}{
		{"replay", []string{"--mode", "replay", "--replay-from", "set"}, true},
		{"scope", []string{"--mode", "replay", "--replay-from", "set", "--scope", "conformance+destructive"}, true},
		{"missing", []string{"--mode", "replay"}, false},
		{"empty", []string{"--mode", "replay", "--replay-from", ""}, false},
		{"offline", []string{"--replay-from", "set"}, false},
		{"live", []string{"--mode", "live", "--replay-from", "set"}, false},
		{"plan", []string{"--mode", "replay", "--replay-from", "set", "--plan-only=false"}, false},
		{"approve", []string{"--mode", "replay", "--replay-from", "set", "--approve", ""}, false},
		{"record", []string{"--mode", "replay", "--replay-from", "set", "--record-to", ""}, false},
		{"verifier", []string{"--mode", "replay", "--replay-from", "set", "--verifier", "real"}, false},
		{"host", []string{"--mode", "replay", "--replay-from", "set", "--host", "host"}, false},
		{"behaviour", []string{"--mode", "replay", "--replay-from", "set", "--behaviour", "record"}, false},
		{"bad-scope", []string{"--mode", "replay", "--replay-from", "set", "--scope", "destructive"}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			unknown := ""
			for _, flag := range []string{"verifier", "host", "behaviour"} {
				for _, arg := range row.flags {
					if arg == "--"+flag && newCollectionCommand("grade").Flags().Lookup(flag) == nil {
						unknown = flag
					}
				}
			}
			reached := false
			runGrade = func(o commandOptions) error {
				reached = true
				if o.Mode != "replay" || o.ReplayFrom != "set" {
					t.Fatal(o)
				}
				if len(o.Scope) == 0 || o.Scope[0] != "conformance" {
					t.Fatal(o.Scope)
				}
				return nil
			}
			var out, diag bytes.Buffer
			code := run(append([]string{"grade", "absent", "--json"}, row.flags...), strings.NewReader(""), &out, &diag)
			if unknown != "" {
				if code != 64 || reached || !strings.Contains(diag.String(), "unknown flag: --"+unknown) {
					t.Fatalf("%d %v %s", code, reached, diag.String())
				}
				return
			}
			if row.valid {
				if code != 0 || !reached {
					t.Fatalf("%d %s", code, diag.String())
				}
			} else if code != 2 || reached || !strings.Contains(diag.String(), `"refusal":{"cause":"mode_usage","rule":"QL1"}`) {
				t.Fatalf("%d %v %s", code, reached, diag.String())
			}
		})
	}
}

func TestReplayGradeSealedSet(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	path := replayGradeBinary(t)
	subPath, home := frontHookSubject(t)
	binary := formtest.BuildLive(t, "known_good")
	raw, err := os.ReadFile(subPath)
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	binaryBytes, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(filepath.Join(filepath.Dir(subPath), "subject"), binaryBytes, 0700); err != nil {
		t.Fatal(err)
	}
	s["binary"] = "subject"
	s["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"get"}, "class": "safe", "writes": false, "exit_codes": strictjson.Array{strictjson.Number("0")}, "byte_bound": strictjson.Number("65536"), "budget_seconds": strictjson.Number("30")}}
	s["declared_count"] = strictjson.Number("1")
	l := liveObject(s["live"])
	l["config_paths"] = strictjson.Array{}
	l["credentials"] = strictjson.Array{strictjson.Object{"env": "LIVE_SUBJECT_API_KEY", "location": strictjson.Object{"header": "X-API-Key", "scheme": nil}, "secret": true, "part_of": nil, "form": strictjson.Object{"prefix": "pql-synthetic-", "length": strictjson.Number("32"), "alphabet": "base64url"}}}
	l["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"get"}, "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": strictjson.Object{"min": strictjson.Number("1"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": true, "network_down": "fails", "fallback": strictjson.Array{}, "per_grade_arg": nil, "live_args": strictjson.Array{"a"}, "store_only_args": nil, "prints_source": false, "volatile": strictjson.Object{"request": strictjson.Array{}, "response": strictjson.Array{}, "output": strictjson.Array{}}, "links": strictjson.Array{}, "end_marker": nil}}
	if err := os.WriteFile(subPath, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	set, err := filepath.Abs(kitpath.Resolve(".", kitpath.Certified) + "/recordings/known-good-get")
	if err != nil {
		t.Fatal(err)
	}
	code, out, diag := frontProcess(t, path, "grade", subPath, "--mode", "replay", "--replay-from", set, "--seam", "account-home="+home, "--json")
	// Every built family completes; the recorded error arms still judge this subject.
	if code != 1 || bytes.Contains(diag, []byte("decision unavailable")) {
		t.Fatalf("%d %s\n%s", code, out, diag)
	}
	report := frontReport(t, diag)
	summary := liveObject(liveObject(report["live"])["summary"])
	if report["mode"] != "replay" || report["standing"] != "none" || report["refusal"] != nil || summary["plan"] != nil || summary["cost_report"] != nil || summary["complete"] != true {
		t.Fatal(report)
	}
	if summary["recording_digest"] != "c5611871f7dba0dce0732c04a4e36a518fafc2a8742ac09dd12a54a83f6f6f63" {
		t.Fatal(summary)
	}
	if !bytes.Contains(strictjson.Write(summary["exchanges"]), []byte(`"class":"answered","count":1`)) {
		t.Fatalf("no recorded answer: %s", strictjson.Write(summary))
	}
}

func TestReplayGradeIdentityRefusal(t *testing.T) {

	for _, row := range []struct {
		name                       string
		loopback, synthetic, https bool
	}{
		{"loopbackFact", false, true, false}, {"credentialFact", true, false, false}, {"https", false, false, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			path := replayGradeBinary(t)
			subjectPath, home := frontHookSubject(t)
			set := filepath.Join(t.TempDir(), "set")
			if err := os.CopyFS(set, os.DirFS(kitpath.Resolve(".", kitpath.Certified)+"/recordings/known-good-get")); err != nil {
				t.Fatal(err)
			}
			factsPath := filepath.Join(set, "facts.json")
			facts, err := os.ReadFile(factsPath)
			if err != nil {
				t.Fatal(err)
			}

			if !row.loopback {
				facts = bytes.Replace(facts, []byte(`"loopback_identity":true`), []byte(`"loopback_identity":false`), 1)
			}
			if !row.synthetic {
				facts = bytes.Replace(facts, []byte(`"synthetic_credentials":true`), []byte(`"synthetic_credentials":false`), 1)
			}
			if row.https {
				facts = bytes.ReplaceAll(facts, []byte("http://127.0.0.1:1"), []byte("https://upstream.invalid"))
				raw, err := os.ReadFile(subjectPath)
				if err != nil {
					t.Fatal(err)
				}
				s, e := subject.Parse(raw)
				if e != nil {
					t.Fatal(e)
				}
				liveObject(s["live"])["origin"] = "https://upstream.invalid"
				if err = os.WriteFile(subjectPath, strictjson.Write(s), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(factsPath, facts, 0600); err != nil {
				t.Fatal(err)
			}
			var entries []plan.Entry
			err = filepath.WalkDir(set, func(path string, entry os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if path == set || entry.Name() == "COMPLETE" {
					return nil
				}
				name, err := filepath.Rel(set, path)
				if err != nil {
					return err
				}
				item := plan.Entry{Path: filepath.ToSlash(name), Directory: entry.IsDir()}
				if !entry.IsDir() {
					item.Data, err = os.ReadFile(path)
					if err != nil {
						return err
					}
				}
				entries = append(entries, item)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			digest, err := plan.SeedDigest(entries)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(set, "COMPLETE"), []byte(digest+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			code, out, diag := frontProcess(t, path, "grade", subjectPath, "--mode", "replay", "--replay-from", set, "--seam", "account-home="+home, "--json")
			report := frontReport(t, diag)

			if row.https {
				if report["refusal"] != nil || report["live"] == nil {
					t.Fatalf("https refusal: %d %s %s", code, out, diag)
				}
				return
			}
			if code != 2 || len(out) != 0 || report["standing"] != "none" || report["live"] != nil || !bytes.Equal(bytes.TrimSpace(strictjson.Write(report["refusal"])), []byte(`{"cause":"identity_check","rule":"QL10"}`)) {
				t.Fatalf("%d %s %s", code, out, diag)
			}

		})
	}
}

func TestReplayPlaceholderBinaryNotRefused(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	path := replayGradeBinary(t)
	subjectPath, home := frontHookSubject(t)
	raw, err := os.ReadFile(subjectPath)
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	s["binary"] = strictjson.Object{"placeholder": "Supply the subject executable."}
	if err := os.WriteFile(subjectPath, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	set, err := filepath.Abs(kitpath.Resolve(".", kitpath.Certified) + "/recordings/known-good-get")
	if err != nil {
		t.Fatal(err)
	}
	code, out, diag := frontProcess(t, path, "grade", subjectPath, "--mode", "replay", "--replay-from", set, "--seam", "account-home="+home, "--json")
	report := frontReport(t, diag)
	summary := liveObject(liveObject(report["live"])["summary"])
	if code != 4 || bytes.Contains(diag, []byte("decision unavailable")) || len(out) == 0 || report["refusal"] != nil || summary["complete"] != true || summary["plan"] != nil || summary["cost_report"] != nil {
		t.Fatalf("%d %s %s", code, out, diag)
	}
}

func replayGradeBinary(t *testing.T) string {
	t.Helper()
	path := frontBinary(t, "scripted", false)
	CachedPackageBuild(t, "cmd/pql-relay", "scripted", filepath.Join(filepath.Dir(path), "pql-relay"))
	return path
}
