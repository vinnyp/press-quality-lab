//go:build scripted

package standing

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/standing/corpus"
	"testing"
)

func TestScriptedEmbeddedList(t *testing.T) {
	if !bytes.Equal(EmbeddedBytes(), corpusBytes(t)) || !bytes.Equal(corpus.Bytes(), corpusBytes(t)) {
		t.Fatal("QR15: scripted embedded list differs")
	}
	if _, e := Parse(corpus.Bytes()); e != nil {
		t.Fatal(e)
	}
}
