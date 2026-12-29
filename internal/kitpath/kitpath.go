// Package kitpath names collection specification fixtures.
package kitpath

import (
	"os"
	"path/filepath"
)

// Certified keeps the certification code on this sealed folder until it is removed.
const Certified = "docs/specs/conformance-collection-1.5"
const CertifiedVersion = "1.5"

const Current = "docs/specs/conformance"

// Offline goes away when the offline cases move to the current folder.
const Offline = "docs/specs/conformance-collection-1.5"
const Steering = "docs/specs/steering"

// Kits lists active collection paths by family.
var Kits = []struct{ Family, Path string }{{"conformance", Current}, {"steering", Steering}}

const Version = "1.5"
const Collection14Dir = "docs/specs/conformance-collection-1.4"
const Steering12Dir = "docs/specs/steering-collection-1.2"
const Steering11Version = "1.1"
const Steering11Dir = "docs/specs/steering-collection-1.1"
const Collection13Dir = "docs/specs/conformance-collection-1.3"
const Steering10Version = "1.0"
const Steering10Dir = "docs/specs/steering-collection-1.0"
const Collection12Dir = "docs/specs/conformance-collection-1.2"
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
