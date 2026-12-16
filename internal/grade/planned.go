package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
)

// Host holds the single host snapshot used for both collection and the record.
type Host struct {
	System
	// Launcher inputs retain their string form; unread facts become empty strings.
	OperatingSystem, ProductVersion, Build, Architecture string
	SubjectVariant, ComputationVariant                   observe.VariantResult
}

// System is the nullable QR1 snapshot; scripted runs supply it verbatim.
type System struct {
	Kind                     string
	OSVersion, OSBuild, Arch *string
	BinaryCommit             string
}

// Executable is a canonical executable pinned to the bytes planning read.
type Executable struct{ Path, Digest string }

// Planned carries resolved inputs across the planning/collection boundary.
// Empty paths represent absent inputs, including a placeholder binary.
type Planned struct {
	// SteeringScript contains the bytes covered by the stated plan.
	SteeringScript []byte
	StatedPlan     strictjson.Object
	RecordTo       string
	// LiveBindings and LiveBinary are validated before approval consumption.
	SubjectFileDigest string
	MCPExecutable     *Executable
	LiveBindings      map[string]string
	LiveCopies        map[string]throwaway.LiveCopy
	LiveBinary        throwaway.LiveCopy
	LiveMCP           throwaway.LiveCopy
	Plan              plan.Plan
	Subject           subject.File
	Binary            Executable
	SeedDirectory     string
	SubjectDirectory  string
	Executables       map[string]Executable
	DeclaredFiles     map[string]string
	Host              Host
	Launcher          string
	Diagnostic        io.Writer
}

// Builder is supplied as a value; nil leaves the real verifier unarmed.
type Builder func(Planned, Host, *throwaway.Workspace, string) (observe.Source, error)
