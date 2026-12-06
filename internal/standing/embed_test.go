package standing

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/named"
)

// QR6: this test checks the clause's behavior.
// QR16: code-checkable part of the rule.
func TestReleasedList(t *testing.T) {
	disk, e := os.ReadFile(filepath.Join(kitpath.Resolve(".", ""), "named/list.jsonl"))
	if e != nil {
		t.Fatal(e)
	}
	l, e := Parse(named.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	if l.Identity().FormatVersion != "1" || l.Identity().SHA256 != fmt.Sprintf("%x", sha256.Sum256(disk)) {
		t.Fatal("released list identity differs")
	}
	if _, e := Parse(disk); e != nil {
		t.Fatal(e)
	}
}

// QR15: this test checks the clause's behavior.
func TestCorpusCopy(t *testing.T) {
	b, e := os.ReadFile("../scripted/corpus-list.jsonl")
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(b, corpusBytes(t)) {
		t.Fatal("QR15: corpus copy differs")
	}
	l, e := Parse(b)
	if e != nil {
		t.Fatal(e)
	}
	counts := map[string]int{}
	withdrawals := 0
	for _, e := range l.Entries() {
		if e.Kind == "promotion" {
			counts[e.Release]++
		} else {
			withdrawals++
		}
	}
	for release, n := range map[string]int{"C-test.1": 1, "X-test.1": 3, "V-test.1": 1, "Z-test.subject": 1, "Z-test.computation": 1, "W-test.1": 1, "Y-test.1": 1} {
		if counts[release] != n {
			t.Fatalf("%s: %d want %d", release, counts[release], n)
		}
	}
	if len(counts) != 7 || withdrawals != 2 {
		t.Fatalf("unexpected corpus entries: %v %d", counts, withdrawals)
	}
}
