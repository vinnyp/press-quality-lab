package grade

import (
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func baselineFixture(t *testing.T) strictjson.Object {
	t.Helper()
	data, err := os.ReadFile("../../" + kitpath.Collection10 + "/examples/baseline-01.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, rule := store.ParseBaseline(data)
	if rule != "" {
		t.Fatal(rule)
	}
	return doc
}
func storeFixture(t *testing.T, root, subject string, doc strictjson.Object) string {
	t.Helper()
	doc["subject_file_path"] = subject
	data := strictjson.Write(doc)
	dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(subject))), "baselines")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256(data)))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestPR17Calendar(t *testing.T) {
	// QE17, QE4: stored dates must be real, while named dates need only the schema pattern.
	for _, stored := range []bool{false, true} {
		o, d, _ := fixture(t)
		root := filepath.Join(t.TempDir(), "store")
		doc := baseline20Fixture(t)
		doc["created_at"] = "2026-99-99T99:99:99Z"
		canonical, err := physicalSubjectPath(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		path := storeFixture(t, root, canonical, doc)
		d.ReadStoreRoot = func() (string, error) { return root, nil }
		if !stored {
			o.Baseline = path
		}
		d.StoreRoot = func() (string, error) { return root, nil }
		code, err := Run(o, d, io.Discard)
		if stored {
			assertFailure(t, code, err, 70, "QE17", "baseline created_at is not a UTC calendar time")
		} else if code == 70 || code == 2 || err != nil {
			t.Fatal(code, err)
		}
	}
}
func TestPR17X11Attribution(t *testing.T) {
	// QE6, X11: only a named baseline or a nonempty anchor retired list can be user-caused here.
	for _, name := range []string{"None", "Stored", "Named", "Retired", "EmptyRetired", "AcceptOnly"} {
		t.Run(name, func(t *testing.T) {
			o, d, _ := fixture(t)
			root := filepath.Join(t.TempDir(), "store")
			d.ReadStoreRoot = func() (string, error) { return root, nil }
			if name == "Stored" {
				canonical, err := physicalSubjectPath(o.SubjectFile)
				if err != nil {
					t.Fatal(err)
				}
				storeFixture(t, root, canonical, baseline20Fixture(t))
			}
			if name == "Named" {
				path := filepath.Join(t.TempDir(), "baseline.json")
				if err := os.WriteFile(path, strictjson.Write(baseline20Fixture(t)), 0600); err != nil {
					t.Fatal(err)
				}
				o.Baseline = path
			}
			if name == "Retired" || name == "EmptyRetired" || name == "AcceptOnly" {
				o.Anchor = true
				path := filepath.Join(t.TempDir(), "ids.json")
				if err := os.WriteFile(path, []byte(`["id"]`), 0600); err != nil {
					t.Fatal(err)
				}
				if name == "Retired" || name == "EmptyRetired" {
					if name == "EmptyRetired" {
						if err := os.WriteFile(path, []byte(`[]`), 0600); err != nil {
							t.Fatal(err)
						}
					}
					o.Retired = path
				} else {
					o.Accept = path
				}
			}
			d.Judge = func([]byte) ([]byte, int) {
				return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X11"}`), 2
			}
			code, err := Run(o, d, io.Discard)
			want, cause := 70, "engine"
			if name == "Named" || name == "Retired" {
				want, cause = 2, "user"
			}
			assertFailure(t, code, err, want, "QE6", "X11: "+cause+" caused pre-check rejection")
		})
	}
}
func TestPR17NamedFiles(t *testing.T) {
	// E-59, QE4: unusable named files are refused before any judge call or collection.
	for _, flag := range []string{"Baseline", "Retired", "Accept"} {
		for _, contents := range []string{"", "not JSON", "{}"} {
			o, d, _ := fixture(t)
			path := ""
			if contents != "" {
				path = filepath.Join(t.TempDir(), "input.json")
				if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
			}
			switch flag {
			case "Baseline":
				o.BaselineSet = true
				o.Baseline = path
			case "Retired":
				o.RetiredSet = true
				o.Retired = path
			case "Accept":
				o.AcceptSet = true
				o.Accept = path
			}
			calls := 0
			d.Judge = func([]byte) ([]byte, int) { calls++; return nil, 0 }
			code, err := Run(o, d, io.Discard)
			rule, cause := "QE4", "invalid named id list"
			if contents == "" {
				if flag == "Baseline" {
					cause = "named baseline unreadable"
				} else {
					cause = "named id list unreadable"
				}
			} else if flag == "Baseline" {
				cause = "invalid named baseline"

			}
			assertFailure(t, code, err, 2, rule, cause)
			if calls != 0 {
				t.Fatal("judge called on unusable input")
			}

		}
	}
}

func TestPR17StoredFaults(t *testing.T) {
	// QE17, X11: each corrupt-store row starts from a readable baseline and asserts its own cause.
	for _, row := range []struct {
		name, cause string
		change      func(strictjson.Object)
	}{
		{"Calendar", "baseline created_at is not a UTC calendar time", func(d strictjson.Object) { d["created_at"] = "2026-99-99T99:99:99Z" }},
		{"OtherPath", "baseline subject path differs", func(d strictjson.Object) { d["subject_file_path"] = "/synthetic/other.json" }},
		{"Schema", "invalid stored baseline: QE4", func(d strictjson.Object) { d["baseline_version"] = "wrong" }},
		{"Duplicate", "stored baseline violates X11", func(d strictjson.Object) {
			b := subjectObject(d["baseline"])
			e := subjectArray(b["entries"])
			b["entries"] = append(e, e[0])
		}},
		{"Condition", "stored baseline violates X11", func(d strictjson.Object) {
			subjectObject(subjectArray(subjectObject(d["baseline"])["entries"])[0])["condition"] = nil
		}},
		{"KNull", "stored baseline violates X11", func(d strictjson.Object) {
			subjectObject(subjectArray(subjectObject(d["baseline"])["entries"])[0])["k"] = nil
		}},
		{"NNull", "stored baseline violates X11", func(d strictjson.Object) {
			subjectObject(subjectArray(subjectObject(d["baseline"])["entries"])[0])["n"] = nil
		}},
		{"NZero", "stored baseline violates X11", func(d strictjson.Object) {
			e := subjectObject(subjectArray(subjectObject(d["baseline"])["entries"])[0])
			e["k"] = strictjson.Number("0")
			e["n"] = strictjson.Number("0")
		}},
		{"KAboveN", "stored baseline violates X11", func(d strictjson.Object) {
			subjectObject(subjectArray(subjectObject(d["baseline"])["entries"])[0])["k"] = strictjson.Number("3")
		}},
		{"Sum", "stored baseline violates X11", func(d strictjson.Object) {
			for _, v := range subjectArray(subjectObject(d["baseline"])["entries"]) {
				e := subjectObject(v)
				e["kind"] = "prompt"
				e["condition"] = "condition"
				e["k"] = strictjson.Number("1")
				e["n"] = strictjson.Number("9007199254740991")
			}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			// QE17: isolate this store guard from the valid control.
			o, d, _ := fixture(t)
			root := filepath.Join(t.TempDir(), "store")
			canonical, err := physicalSubjectPath(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			doc := baselineFixture(t)
			doc["subject_file_path"] = canonical
			first := subjectObject(subjectArray(subjectObject(doc["baseline"])["entries"])[0])
			first["kind"] = "prompt"
			first["condition"] = "condition"
			first["k"] = strictjson.Number("0")
			first["n"] = strictjson.Number("2")
			path := storeFixture(t, root, canonical, doc)
			if _, err := store.ReadBaseline(root, canonical); err != nil {
				t.Fatal("positive control", err)
			}
			row.change(doc)
			data := strictjson.Write(doc)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			// Preserve the deliberately changed subject_file_path for the path row.
			path = filepath.Join(filepath.Dir(path), fmt.Sprintf("%x.json", sha256.Sum256(data)))
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			d.ReadStoreRoot = func() (string, error) { return root, nil }
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 70, "QE17", row.cause)
		})
	}
}

func TestPR17Choice(t *testing.T) {
	// QE4: time takes precedence over hash, and equal times use the greatest hash.
	for _, sameTime := range []bool{false, true} {
		root := filepath.Join(t.TempDir(), "store")
		const subject = "/synthetic/subject.json"
		older := baselineFixture(t)
		older["created_at"] = "2026-11-20T09:00:00Z"
		newer := baselineFixture(t)
		newer["subject_file_path"] = subject
		newer["created_at"] = "2026-11-21T09:00:00Z"
		if sameTime {
			newer["created_at"] = older["created_at"]
		}
		oldPath := storeFixture(t, root, subject, older)
		var newPath string
		for n := 0; ; n++ {
			newer["subject_file_digest"] = fmt.Sprintf("%064x", n)
			data := strictjson.Write(newer)
			newPath = filepath.Join(filepath.Dir(oldPath), fmt.Sprintf("%x.json", sha256.Sum256(data)))
			if filepath.Base(newPath) < filepath.Base(oldPath) {
				if err := os.WriteFile(newPath, data, 0600); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
		got, err := store.ReadBaseline(root, subject)
		if err != nil {
			t.Fatal(err)
		}
		want := newer["subject_file_digest"]
		if sameTime {
			want = older["subject_file_digest"]
		}
		if got["subject_file_digest"] != want {
			t.Fatalf("equal_time=%v selected %v want %v", sameTime, got["subject_file_digest"], want)
		}
	}
}

func TestPR17JudgeInputs(t *testing.T) {
	// QE5, QE16: pre-check and final calls carry the same baseline and both user lists; refusal exits 5 after collection.
	o, d, saved := fixture(t)
	o.Anchor = true
	root := filepath.Join(t.TempDir(), "store")
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	doc := baseline20Fixture(t)
	storeFixture(t, root, canonical, doc)
	d.ReadStoreRoot = func() (string, error) { return root, nil }
	d.StoreRoot = func() (string, error) { return root, nil }
	for _, item := range []struct {
		path *string
		id   string
	}{{&o.Retired, "retired"}, {&o.Accept, "accepted"}} {
		*item.path = filepath.Join(t.TempDir(), "list.json")
		if err := os.WriteFile(*item.path, []byte(`["`+item.id+`"]`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	d.Judge = func(data []byte) ([]byte, int) {
		calls++
		v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
		if !ok {
			t.Fatal("invalid judge input")
		}
		in := subjectObject(v)
		if !reflect.DeepEqual(in["baseline"], doc["baseline"]) || !reflect.DeepEqual(in["retired"], strictjson.Array{"retired"}) || !reflect.DeepEqual(in["accepted_regressions"], strictjson.Array{"accepted"}) {
			t.Fatal("judge inputs lost", in)
		}
		return judge.Judge(data)
	}
	code, err := Run(o, d, io.Discard)
	if code != 5 || err != nil || calls != 2 || saved.JudgeInput == nil {
		t.Fatal(code, err, calls)
	}
}

func TestPR17ScriptedRefusal(t *testing.T) {
	// QT2, QE16: N1 refuses a scripted anchor only after collection, storing the decided record and returning 5.
	o, d, saved := fixture(t)
	o.Anchor = true
	o.Scripted = true
	code, err := Run(o, d, io.Discard)
	if code != 5 || err != nil || saved.JudgeInput == nil {
		t.Fatal(code, err)
	}
	output := subjectObject(saved.JudgeOutput)
	anchor := subjectObject(output["anchor"])
	if anchor["result"] != "refused" || anchor["rule"] != "N1" {
		t.Fatal(anchor)
	}
}
func TestPR17ExitCodes(t *testing.T) {
	// QE16: every judge verdict code is preserved, including the anchor refusal.
	for _, want := range []int{0, 1, 3, 4, 5} {
		o, d, saved := fixture(t)
		calls := 0
		d.Judge = func(input []byte) ([]byte, int) {
			calls++
			if calls == 1 {
				return judge.Judge(input)
			}
			return []byte(fmt.Sprintf(`{"exit_code":%d,"outcome":"verdict"}`, want)), want
		}
		code, err := Run(o, d, io.Discard)
		if err != nil || code != want || saved.ExitCode != want {
			t.Fatal(want, code, err, saved.ExitCode)
		}
	}
}

func TestPR17StoreFiles(t *testing.T) {
	// QE17: considered names are checked without following links or opening FIFOs; every row starts readable.
	for _, row := range []struct{ name, cause string }{
		{"Link", "baseline must be a regular file with mode 0600"},
		{"FIFO", "baseline must be a regular file with mode 0600"},
		{"Renamed", "baseline hash does not match filename"},
		{"FileMode", "baseline must be a regular file with mode 0600"},
		{"KeyMode", "store directory must have mode 0700 and not be a link"},
		{"RootLink", "store directory must have mode 0700 and not be a link"},
		{"KeyLink", "store directory must have mode 0700 and not be a link"},
		{"BaselinesLink", "store directory must have mode 0700 and not be a link"},
		{"DirectoryMode", "store directory must have mode 0700 and not be a link"},
	} {
		t.Run(row.name, func(t *testing.T) {
			// QE17: isolate this store guard from the valid control.
			o, d, _ := fixture(t)
			root := filepath.Join(t.TempDir(), "store")
			canonical, err := physicalSubjectPath(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			path := storeFixture(t, root, canonical, baselineFixture(t))
			if _, err := store.ReadBaseline(root, canonical); err != nil {
				t.Fatal("positive control", err)
			}
			switch row.name {
			case "Link":
				target := filepath.Join(t.TempDir(), "target.json")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			case "FIFO":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := syscall.Mkfifo(path, 0600); err != nil {
					t.Fatal(err)
				}
			case "Renamed":
				if err := os.Rename(path, filepath.Join(filepath.Dir(path), strings.Repeat("0", 64)+".json")); err != nil {
					t.Fatal(err)
				}
			case "FileMode":
				if err := os.Chmod(path, 0644); err != nil {
					t.Fatal(err)
				}
			case "RootLink", "KeyLink", "BaselinesLink":
				target := filepath.Dir(path)
				if row.name == "KeyLink" {
					target = filepath.Dir(target)
				}
				if row.name == "RootLink" {
					target = root
				}
				moved := target + "-moved"
				if err := os.Rename(target, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(moved, target); err != nil {
					t.Fatal(err)
				}
			case "KeyMode":
				if err := os.Chmod(filepath.Dir(filepath.Dir(path)), 0755); err != nil {
					t.Fatal(err)
				}
			case "DirectoryMode":
				if err := os.Chmod(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
			}
			d.ReadStoreRoot = func() (string, error) { return root, nil }
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 70, "QE17", row.cause)
		})
	}
}

func TestPR17DestructiveCause(t *testing.T) {
	// QE4, QA7: an authored check is outside scope when another step resolves to a destructive command with arguments.
	doc := baselineFixture(t)
	var pre strictjson.Object
	for _, v := range subjectObject(doc["preimages"]) {
		if subjectObject(v)["probe"] == "bare" {
			pre = subjectObject(v)
		}
	}
	pre["probe"] = nil
	pre["runbook"] = "book"
	pre["step"] = "first"
	pre["index"] = strictjson.Number("0")
	pre["dimension"] = "execution"
	pre["words"] = strictjson.Array{"read"}
	id, err := jcs.Digest(pre)
	if err != nil {
		t.Fatal(err)
	}
	sub := subject.File{"commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{}, "class": "safe"}, strictjson.Object{"words": strictjson.Array{"read"}, "class": "safe"}, strictjson.Object{"words": strictjson.Array{"remove"}, "class": "destructive"}}, "runbooks": strictjson.Array{strictjson.Object{"name": "book", "steps": strictjson.Array{strictjson.Object{"name": "first", "words": strictjson.Array{"read"}}, strictjson.Object{"name": "last", "words": strictjson.Array{"remove", "gear"}}}}}}
	p := plan.Plan{Scopes: []rulebook.Scope{rulebook.ConformanceScope}}
	if got := missingCause(id, pre, p, sub); got != "not in this scope" {
		t.Fatal(got)
	}
	p.Scopes = append(p.Scopes, rulebook.DestructiveScope)
	if got := missingCause(id, pre, p, sub); got != "no check of this kind is placed now" {
		t.Fatal("positive control", got)
	}
}

// QL4 and QL15: live runbooks resolve command words through call, and tool
// calls do not inherit the bare command's destructive class.
func TestLiveMissingDestructiveCause(t *testing.T) {
	pre := strictjson.Object{"scheme": "pql-check-id-live-1", "family": nil, "runbook": "book", "step": "first", "index": strictjson.Number("0"), "dimension": "execution"}
	id, err := plan.CheckID(pre)
	if err != nil {
		t.Fatal(err)
	}
	step := strictjson.Object{"name": "first", "call": strictjson.Object{"words": strictjson.Array{"remove", "gear"}}}
	sub := subject.File{"commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{"remove"}, "class": "destructive"}}, "live": strictjson.Object{"runbooks": strictjson.Array{strictjson.Object{"name": "book", "steps": strictjson.Array{step}}}}}
	p := plan.Plan{Scopes: []rulebook.Scope{rulebook.ConformanceScope}}
	old := strictjson.Object{"baseline_version": "1.2", "lane": "live", "live_preimages": strictjson.Object{id: pre}, "baseline": strictjson.Object{"entries": strictjson.Array{strictjson.Object{"check_id": id}}}}
	if got := missingIDs(old, p, sub); !reflect.DeepEqual(got, []missingID{{id, "not in this scope"}}) {
		t.Fatal(got)
	}
	p.Scopes = append(p.Scopes, rulebook.DestructiveScope)
	if got := missingCause(id, pre, p, sub); got != "no check of this kind is placed now" {
		t.Fatal("positive control", got)
	}
	p.Scopes = p.Scopes[:1]
	sub["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array(nil), "class": "destructive"}}
	step["call"] = strictjson.Object{"tool": "read"}
	if got := missingCause(id, pre, p, sub); got != "no check of this kind is placed now" {
		t.Fatal("tool treated as bare", got)
	}
}
