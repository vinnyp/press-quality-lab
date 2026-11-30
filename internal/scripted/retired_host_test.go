//go:build scripted

package scripted

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"path/filepath"
	"testing"
)

func TestLegacyHostRefused(t *testing.T) {
	// QT4: 1.1 requires system and variants even when all older controls are valid.
	recording := readFile(t, filepath.Join(kit, "examples/behaviour-01.json"))
	host := decode(t, []byte(passing))
	if _, err := Read(strictjson.Write(host), recording, nil); err != nil {
		t.Fatal("positive control", err)
	}
	delete(host, "system")
	delete(host, "variants")
	_, err := Read(strictjson.Write(host), recording, nil)
	errorCode(t, err, 2, "QT4")
}
