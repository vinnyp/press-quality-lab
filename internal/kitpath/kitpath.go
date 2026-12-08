// Package kitpath names collection specification fixtures.
package kitpath

import (
	"os"
	"path/filepath"
)

const Active = "docs/specs/conformance-collection-1.2"
const Version = "1.2"
const Collection11Version = "1.1"
const Collection11Dir = "docs/specs/conformance-collection-1.1"
const Collection10 = "docs/specs/conformance-collection-1.0"

// Resolve finds a repository-relative kit from a test working directory.
func Resolve(directory, kit string) string {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		panic(err)
	}
	directory = absolute
	for {
		if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
			return filepath.Join(directory, kit)
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			panic("kitpath: repository root not found")
		}
		absolute, err := filepath.Abs(parent)
		if err != nil {
			panic(err)
		}
		directory = absolute
	}
}
