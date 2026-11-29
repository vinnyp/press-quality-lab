package grade

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestPR17BaselineBytes(t *testing.T) {
	// QE4, QE17, QS11, QE10: baseline preimages may hold 2048 literals of 64 KiB, plus the 16 MiB envelope.
	const limit = 2048*(64<<10) + (16 << 20)
	for _, name := range []string{"Under", "Over"} {
		t.Run(name, func(t *testing.T) {
			// QE4, QE17: whitespace preserves every schema constraint while isolating the byte bound.
			o, d, _ := fixture(t)
			d = defaults(d)
			canonical, err := physicalSubjectPath(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			doc := baselineFixture(t)
			doc["subject_file_path"] = canonical
			data := strictjson.Write(doc)
			size := limit - 1
			if name == "Over" {
				size = limit + 1
			}
			// Keep the closing brace beyond the read limit: truncation must not turn
			// the input into a valid JSON prefix followed only by whitespace.
			tail := append([]byte(nil), data[len(data)-2:]...)
			data = append(data[:len(data)-2], bytes.Repeat([]byte(" "), size-len(data))...)
			data = append(data, tail...)
			path := filepath.Join(t.TempDir(), "baseline.json")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			_, err = namedBaseline(path, d)
			if name == "Under" {
				if err != nil {
					t.Fatal("valid near-bound baseline refused", err)
				}
			} else {
				assertFailure(t, 2, err, 2, "QE4", "invalid named baseline")
			}
			root := filepath.Join(t.TempDir(), "store")
			st, err := store.New(root)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := st.PrepareBaseline(canonical, data)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := prepared.Publish(); err != nil {
				t.Fatal(err)
			}
			_, err = store.ReadBaseline(root, canonical)
			if name == "Under" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != "invalid stored baseline: QE4" {
				t.Fatal(err)
			}
		})
	}
}
