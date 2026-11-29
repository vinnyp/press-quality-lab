package grade

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestPR17BaselineBytes(t *testing.T) {
	// QE4, QE17: the real baseline reader enforces its practical byte bound.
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
			data := bytes.TrimSuffix(strictjson.Write(doc), []byte("\n"))
			size := limit
			if name == "Over" {
				size = limit + 1
			}
			root := filepath.Join(t.TempDir(), "store")
			dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(canonical))), "baselines")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			filename := strings.Repeat("0", 64) + ".json"
			if size <= limit {
				// Keep the closing brace at the tail so a lower read limit cannot parse a valid prefix.
				tail := append([]byte(nil), data[len(data)-1:]...)
				data = append(data[:len(data)-1], bytes.Repeat([]byte(" "), size-len(data))...)
				data = append(data, tail...)
				filename = fmt.Sprintf("%x.json", sha256.Sum256(data))
			}
			path := filepath.Join(dir, filename)
			if size <= limit {
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				// Size refusal precedes hashing or parsing; a sparse file needs no payload.
				f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				truncateErr := f.Truncate(int64(size))
				closeErr := f.Close()
				if truncateErr != nil || closeErr != nil {
					t.Fatal(truncateErr, closeErr)
				}
			}
			head, tail := data[:len(data)-1], data[len(data)-1:]
			if name == "Under" {
				// The stored fixture already contains its padding.
				head, tail = data, nil
			}
			d.Open = func(string) (io.ReadCloser, error) {
				padding := int64(size - len(head) - len(tail))
				return io.NopCloser(io.MultiReader(bytes.NewReader(head), io.LimitReader(baselineSpaces{}, padding), bytes.NewReader(tail))), nil
			}
			_, err = namedBaseline(path, d)
			if name == "Under" {
				if err != nil {
					t.Fatal("valid near-bound baseline refused", err)
				}
			} else {
				assertFailure(t, 2, err, 2, "QE4", "invalid named baseline")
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

func TestPR17NamedBaselineTrailingSpacesOver(t *testing.T) {
	// QE4: a complete valid document followed only by spaces still exceeds the byte bound.
	const limit = 2048*(64<<10) + (16 << 20)
	doc := strictjson.Write(baselineFixture(t))
	d := defaults(Dependencies{})
	d.Open = func(string) (io.ReadCloser, error) {
		return io.NopCloser(io.MultiReader(bytes.NewReader(doc), io.LimitReader(baselineSpaces{}, int64(limit+1-len(doc))))), nil
	}
	_, err := namedBaseline("baseline.json", d)
	assertFailure(t, 2, err, 2, "QE4", "invalid named baseline")
}

// baselineSpaces supplies padding without allocating or writing a large file.
type baselineSpaces struct{}

func (baselineSpaces) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}
