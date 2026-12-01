package grade

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestPR17ReadRootFault(t *testing.T) {
	// QE17: root resolution faults and missing read hooks never become an absent baseline.
	for _, name := range []string{"Error", "Nil"} {
		t.Run(name, func(t *testing.T) {
			// QE17: reject before asking the judge or writing a record.
			o, d, _ := fixture(t)
			cause := "store root unreadable"
			d.ReadStoreRoot = func() (string, error) { return "", errors.New("injected root") }
			if name == "Nil" {
				d.ReadStoreRoot = nil
				cause = "store read hook required"
			}
			d.Judge = func([]byte) ([]byte, int) { t.Fatal("judge called after root fault"); return nil, 0 }
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 70, "QE17", cause)
		})
	}
}

func TestPR17Clock(t *testing.T) {
	// QE1: a later clock wins and fixed-zone clocks are serialized in UTC.
	for _, name := range []string{"Later", "FixedZone"} {
		t.Run(name, func(t *testing.T) {
			// QE1: literal UTC expectations are independent of the production formatter.
			old := baselineFixture(t)
			old["created_at"] = "2026-11-29T12:00:00Z"
			output := strictjson.Object{"rulebook_version": "1.0", "anchor": strictjson.Object{"baseline": old["baseline"]}}
			now := time.Date(2026, 11, 29, 13, 0, 0, 0, time.UTC)
			if name == "FixedZone" {
				now = time.Date(2026, 11, 29, 18, 0, 0, 0, time.FixedZone("synthetic", 5*60*60))
			}
			got, err := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("0", 64), now, Result{Standing: Standing{Standing: "flagged"}})
			if err != nil || got["created_at"] != "2026-11-29T13:00:00Z" {
				t.Fatal(got, err)
			}
		})
	}
}

func TestPR17NamedSchemaRules(t *testing.T) {
	// E-59, QE2, QE4, QS5: patterns, enums and conditionals are checked through the named reader.
	type row struct {
		name, rule string
		set        func(strictjson.Object, bool)
	}
	pre := func(d strictjson.Object) strictjson.Object {
		for _, v := range subjectObject(d["preimages"]) {
			return subjectObject(v)
		}
		return nil
	}
	hash := strings.Repeat("a", 64)
	rows := []row{
		{"CreatedAt", "QE4", func(d strictjson.Object, bad bool) {
			d["created_at"] = "2026-11-29T12:00:00Z"
			if bad {
				d["created_at"] = "2026-11-29T12:00:00+00:00"
			}
		}},
		{"SubjectDigest", "QE4", func(d strictjson.Object, bad bool) {
			d["subject_file_digest"] = hash
			if bad {
				d["subject_file_digest"] = strings.Repeat("A", 64)
			}
		}},
		{"PreimageKey", "QE2", func(d strictjson.Object, bad bool) {
			p := pre(d)
			key := hash
			if bad {
				key = strings.Repeat("A", 64)
			}
			d["preimages"] = strictjson.Object{key: p}
		}},
	}
	rows = append(rows, row{"ExitCodesNull", "QE2", func(d strictjson.Object, bad bool) {
		p := pre(d)
		p["probe"] = "exit_codes"
		p["words"] = strictjson.Array{}
		p["parameters"] = strictjson.Object{"exit_codes": strictjson.Array{strictjson.Number("0")}}
		if bad {
			p["parameters"] = strictjson.Object{"exit_codes": nil}
		}
	}})
	for _, field := range []string{"kind", "dimension", "result", "tier"} {
		rows = append(rows, row{"Entry" + field, "QE4", func(d strictjson.Object, bad bool) {
			if bad {
				subjectObject(subjectArray(subjectObject(d["baseline"])["entries"])[0])[field] = "invalid"
			}
		}})
	}
	rows = append(rows, row{"Probe", "QE2", func(d strictjson.Object, bad bool) {
		p := pre(d)
		p["probe"] = "bare"
		p["parameters"] = strictjson.Object{"exit_codes": nil}
		if bad {
			p["probe"] = "invalid"
		}
	}})
	for _, field := range []string{"env", "earlier", "seed"} {
		rows = append(rows, row{"Hash" + field, "QE2", func(d strictjson.Object, bad bool) {
			v := hash
			if bad {
				v = strings.Repeat("A", 64)
			}
			p := pre(d)
			switch field {
			case "env":
				p[field] = strictjson.Object{"SYNTHETIC": v}
			case "earlier":
				p[field] = strictjson.Array{v}
			case "seed":
				p[field] = v
			}
		}})
	}
	rows = append(rows, row{"Scheme", "QE2", func(d strictjson.Object, bad bool) {
		if bad {
			pre(d)["scheme"] = "invalid"
		}
	}})
	for _, probe := range []string{"discovery", "bare", "byte_bound", "exit_codes", "planted_secret", "store_unchanged", "Authored"} {
		for _, nullWords := range []bool{false, true} {
			name := probe + "Words"
			if nullWords {
				name = probe + "NullWords"
			}
			rows = append(rows, row{name, "QE2", func(d strictjson.Object, bad bool) {
				p := pre(d)
				p["probe"] = probe
				p["words"] = strictjson.Array{}
				if nullWords {
					p["words"] = nil
				}
				var good any = strictjson.Object{}
				switch probe {
				case "discovery":
					good = strictjson.Object{"declared_count": strictjson.Number("0"), "commands": strictjson.Array{}}
				case "bare", "Authored":
					good = strictjson.Object{"exit_codes": nil}
					if probe == "Authored" {
						p["probe"] = nil
					}
				case "exit_codes":
					if !nullWords {
						good = strictjson.Object{"exit_codes": strictjson.Array{strictjson.Number("0")}}
					}
				case "byte_bound":
					if !nullWords {
						good = strictjson.Object{"bound": strictjson.Number("1")}
					}
				}
				p["parameters"] = good
				if bad {
					p["parameters"] = strictjson.Object{"bound": strictjson.Number("1")}
					if probe == "byte_bound" && !nullWords {
						p["parameters"] = strictjson.Object{}
					}
				}
			}})
		}
	}

	for _, field := range []string{"SecretHash", "CommandEnv", "ExpectedFiles", "SourceFiles", "SecretKind"} {
		rows = append(rows, row{field, "QE2", func(d strictjson.Object, bad bool) {
			p := pre(d)
			digest := hash
			if bad {
				digest = strings.Repeat("A", 64)
			}
			if field == "SecretHash" || field == "CommandEnv" || field == "SecretKind" {
				p["probe"] = "planted_secret"
				command := strictjson.Object{"words": strictjson.Array{}, "offline_args": strictjson.Array{}, "env": strictjson.Object{}, "budget_seconds": strictjson.Number("1")}
				parameters := strictjson.Object{"path": "synthetic", "kind": "credential", "text_sha256": hash, "commands": strictjson.Array{command}}
				if field == "SecretHash" {
					parameters["text_sha256"] = digest
				}
				if field == "CommandEnv" {
					command["env"] = strictjson.Object{"SYNTHETIC": digest}
				}
				if field == "SecretKind" && bad {
					parameters["kind"] = "invalid"
				}
				p["parameters"] = parameters
			} else {
				c := strictjson.Object{"argv": strictjson.Array{}, "budget_seconds": strictjson.Number("1"), "captures": strictjson.Array{}, "files": strictjson.Object{"synthetic": digest}}
				if field == "ExpectedFiles" {
					p["expected"] = strictjson.Object{"computation": c, "precondition": nil}
				} else {
					p["expected"] = strictjson.Object{"literal": nil, "precondition": strictjson.Object{"computation": c}}
				}
			}
		}})
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			// QE2, QE4, QS5: the same named input succeeds before exactly one schema constraint is broken.
			_, d, _ := fixture(t)
			d = defaults(d)
			path := filepath.Join(t.TempDir(), "baseline.json")
			doc := baselineFixture(t)
			r.set(doc, false)
			if err := os.WriteFile(path, strictjson.Write(doc), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := namedBaseline(path, d); err != nil {
				t.Fatal("valid twin", err)
			}
			r.set(doc, true)
			if err := os.WriteFile(path, strictjson.Write(doc), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := namedBaseline(path, d)
			assertFailure(t, 2, err, 2, r.rule, "invalid named baseline")
		})
	}
}
