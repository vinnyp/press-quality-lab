package confine

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// BuildDarwinSource consumes planning's canonical inputs after NewSource's gate.
func BuildDarwinSource(p grade.Planned, host grade.Host, w *throwaway.Workspace, launcher string) (observe.Source, error) {
	if err := canonicalExecutable(launcher); err != nil {
		return nil, err
	}
	if p.Binary.Path != "" {
		if err := canonicalExecutable(p.Binary.Path); err != nil {
			return nil, err
		}
	}
	var copies *Copies
	var err error
	if p.Binary.Path == "" {
		copies, err = NewLauncherCopies(w.Path(), launcher)
	} else {
		copies, err = NewCopies(w.Path(), launcher, p.Binary.Path)
	}
	if err != nil {
		return nil, err
	}
	copies.program.planned = p.Binary.Digest
	for name, c := range copies.programs {
		c.planned = p.Binary.Digest
		copies.programs[name] = c
	}
	recordCopies(w, copies)
	names := make([]string, 0, len(p.Executables))
	for name := range p.Executables {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		executable := p.Executables[name]
		if err := canonicalExecutable(executable.Path); err != nil {
			return nil, err
		}
		copy, err := makeCopy(w.Path(), executable.Path)
		if err != nil {
			return nil, err
		}
		copy.planned = executable.Digest
		copies.programs[executable.Path] = copy
		w.RecordPath(copy.path)
	}
	controls, err := NewCopies(w.Path(), launcher, launcher)
	if err != nil {
		return nil, err
	}
	recordCopies(w, controls)
	cp := PlanCopies(p, w.Path(), copies.program.path)
	if p.Binary.Path == "" {
		if err := os.WriteFile(cp.SubjectParameter, nil, 0600); err != nil {
			return nil, err
		}
		w.RecordPath(cp.SubjectParameter)
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(w.Path(), &stat); err != nil {
		return nil, err
	}
	var volume []byte
	for _, b := range stat.Mntonname {
		if b == 0 {
			break
		}
		volume = append(volume, byte(b))
	}
	base := func(computation bool, c *Copies) Invocation {
		l, b := c.CopyPaths()
		paths := AssembleParameters(p, computation, w.Path(), string(volume), w.Path(), l, b, copies.program.path, filepath.Join(w.Path(), "absent_planted"))
		return Invocation{Workspace: w, Directory: w.Path(), Paths: paths, Computation: computation, Budget: scaled("control_timeout", 10*time.Second)}
	}
	subject, computation := base(false, copies), base(true, copies)
	resolver := Resolver{Planned: p, Subject: subject, Computation: computation}
	arch := ""
	if host.Arch != nil {
		arch = *host.Arch
	}
	return &Source{callGuard: observe.OfflineCallGuard{Subject: p.Subject}, workspace: w, copies: copies, controlCopies: controls, subject: base(false, controls), computation: base(true, controls), resolve: resolver.Resolve, arch: arch, product: host.ProductVersion, build: host.Build, diagnostic: p.Diagnostic}, nil
}

func recordCopies(w *throwaway.Workspace, c *Copies) {
	w.RecordPath(c.launcher.path)
	if c.program.path != "" {
		w.RecordPath(c.program.path)
	}
}

// ProductionBuilder returns a value; only main arms the command dependencies.
func ProductionBuilder() grade.Builder { return BuildDarwinSource }
