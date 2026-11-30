package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestPR17NamedReader(t *testing.T) {
	// E-59, QE4, QE2, QS5: named files are bounded regular inputs, and invalid examples retain their own rule.
	for _, flag := range []string{"Baseline", "Retired", "Accept"} {
		for _, kind := range []string{"Valid", "Absent", "FIFO", "NonJSON", "Decimal"} {
			t.Run(flag+kind, func(t *testing.T) {
				o, d, _ := fixture(t)
				path := filepath.Join(t.TempDir(), "named.json")
				valid := []byte(`["id"]`)
				if flag == "Baseline" {
					valid = strictjson.Write(baselineFixture(t))
				}
				if err := os.WriteFile(path, valid, 0600); err != nil {
					t.Fatal(err)
				}
				deps := defaults(d)
				if flag == "Baseline" {
					if _, err := namedBaseline(path, deps); err != nil {
						t.Fatal("positive control", err)
					}
				} else {
					if _, err := namedIDs(path, deps); err != nil {
						t.Fatal("positive control", err)
					}
				}
				switch kind {
				case "Absent":
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				case "FIFO":
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
					if err := syscall.Mkfifo(path, 0600); err != nil {
						t.Fatal(err)
					}
				case "NonJSON":
					if err := os.WriteFile(path, []byte("not JSON"), 0600); err != nil {
						t.Fatal(err)
					}
				case "Decimal":
					data := []byte(`[1.0]`)
					if flag == "Baseline" {
						doc := baselineFixture(t)
						subjectObject(subjectArray(subjectObject(doc["baseline"])["entries"])[0])["k"] = strictjson.Number("1.0")
						data = strictjson.Write(doc)
					}
					if err := os.WriteFile(path, data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				if kind == "Valid" {
					return
				}
				switch flag {
				case "Baseline":
					o.Baseline = path
				case "Retired":
					o.Retired = path
				case "Accept":
					o.Accept = path
				}
				d.Judge = func([]byte) ([]byte, int) { t.Fatal("judge called"); return nil, 0 }
				code, err := Run(o, d, io.Discard)
				cause := "invalid named id list"
				if flag == "Baseline" {
					cause = "invalid named baseline"
				}
				if kind == "Absent" || kind == "FIFO" {
					cause = "named id list unreadable"
					if flag == "Baseline" {
						cause = "named baseline unreadable"
					}
				}
				assertFailure(t, code, err, 2, "QE4", cause)
			})
		}
	}
	for _, name := range []string{"baseline-QE2-01.json", "baseline-QS5-01.json", "baseline-QS5-02.json", "baseline-QS5-03.json", "baseline-QS5-04.json", "baseline-QS5-05.json", "baseline-QS5-06.json"} {
		t.Run(strings.NewReplacer("-", "_", ".", "_").Replace(name), func(t *testing.T) {
			o, d, _ := fixture(t)
			o.Baseline = filepath.Join("../../"+kitpath.Collection10+"/examples/invalid", name)
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, strings.Split(name, "-")[1], "invalid named baseline")
		})
	}
}
func TestPR17IgnoredStoreFiles(t *testing.T) {
	// QE17: leftover temporary names and non-hash names are ignored, including nonregular files.
	o, _, _ := fixture(t)
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "store")
	path := storeFixture(t, root, canonical, baselineFixture(t))
	for _, name := range []string{".baseline-leftover", "notes.json", strings.Repeat("A", 64) + ".json", strings.Repeat("a", 63) + ".json"} {
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), name), []byte("invalid"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(path)), ".baseline-leftover"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(filepath.Dir(path), "ignored_fifo"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := store.ReadBaseline(root, canonical)
	if err != nil || got == nil {
		t.Fatal(got, err)
	}
}
