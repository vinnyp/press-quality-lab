package scripted

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"testing"
)

func TestCorpusListCopy(t *testing.T) {
	want, err := os.ReadFile("../../" + kitpath.Certified + "/named/corpus-list.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(NamedListBytes(), want) {
		t.Fatal("QR15: corpus list copy differs")
	}
}
