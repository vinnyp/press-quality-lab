// Package recording holds exchange recordings and their content identities.
package recording

import (
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"os"
)

// Set identifies a recording directory.
type Set struct{ Root string }

// Digest identifies recorded bytes.
func Digest(data []byte) [32]byte { return sha256.Sum256(data) }

// Open returns the filesystem containing a set.
func (s Set) Open() fs.FS { return os.DirFS(s.Root) }

// Exchange preserves an exchange document for later decoding.
type Exchange struct{ Document json.RawMessage }
