//go:build !scripted

package standing

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/named"
	"testing"
)

// QR6: this test checks the clause's behavior.
func TestReleasedSelection(t *testing.T) {
	if !bytes.Equal(ReleasedListBytes(), named.Bytes()) {
		t.Fatal("released build chose another list")
	}
}
