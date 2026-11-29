package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
)

// Host holds the single host snapshot used for both collection and the record.
type Host struct{ OperatingSystem, ProductVersion, Build, Architecture string }

// Executable is a canonical executable pinned to the bytes planning read.
type Executable struct{ Path, Digest string }

// Planned carries resolved inputs across the planning/collection boundary.
// Empty paths represent absent inputs, including a placeholder binary.
type Planned struct {
	Plan          plan.Plan
	Subject       subject.File
	Binary        Executable
	SeedDirectory string
	Executables   map[string]Executable
	DeclaredFiles map[string]string
	Host          Host
	Launcher      string
	Diagnostic    io.Writer
}

// Builder is supplied as a value; nil leaves the real verifier unarmed.
type Builder func(Planned, Host, *throwaway.Workspace, string) (observe.Source, error)
