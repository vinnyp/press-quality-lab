package confine

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"path/filepath"
)

// ParameterTable supplies the fixed QH11 parameters for either profile.
// Arguments canonicalizes system aliases before rendering them.
func ParameterTable(computation bool, volume, home, launcher, binary, planted, subject, subjectCopy string) Paths {
	values := map[string]string{
		"ROOT": "/", "RUNTIME": "/System/Volumes/Preboot/Cryptexes", "VOLUME": volume,
		"HOME": home, "LAUNCHER": launcher, "BIN": binary,
		"LAUNCHER_PARENT": filepath.Dir(launcher), "BIN_PARENT": filepath.Dir(binary),
		"TRACE_DEVICE": "/dev/dtracehelper", "NULL_DEVICE": "/dev/null", "RANDOM_DEVICE": "/dev/urandom", "ZERO_DEVICE": "/dev/zero",
		"STDOUT_DEVICE": "/dev/fd/1", "STDERR_DEVICE": "/dev/fd/2",
		"ZONEFILE": "/usr/share/zoneinfo/UTC", "ZONE_RULES": "/usr/share/zoneinfo/posixrules",
		"SERVICES": "/private/etc/services", "PROTOCOLS": "/private/etc/protocols", "PLANTED": planted,
	}
	if computation {
		values["BIN_DIR"] = "/bin"
		values["USR_BIN_DIR"] = "/usr/bin"
		values["TTY_DEVICE"] = "/dev/tty"
		values["SUBJECT"] = subject
		values["SUBJECT_COPY"] = subjectCopy
	}
	return Paths{Values: values}
}

// CopyPlan is the pure copy/parameter request the Darwin builder consumes.
type CopyPlan struct{ SubjectSource, SubjectParameter, SubjectCopyParameter string }

func PlanCopies(p grade.Planned, controlWorkspace, subjectCopy string) CopyPlan {
	if p.Binary.Path == "" {
		standin := filepath.Join(controlWorkspace, "SUBJECT")
		return CopyPlan{SubjectParameter: standin, SubjectCopyParameter: standin}
	}
	return CopyPlan{SubjectSource: p.Binary.Path, SubjectParameter: p.Binary.Path, SubjectCopyParameter: subjectCopy}
}

// AssembleParameters pins QH17 to planning's binary and its actual copy.
func AssembleParameters(p grade.Planned, computation bool, controlWorkspace, volume, home, launcherCopy, binaryCopy, subjectCopy, planted string) Paths {
	copies := PlanCopies(p, controlWorkspace, subjectCopy)
	return ParameterTable(computation, volume, home, launcherCopy, binaryCopy, planted, copies.SubjectParameter, copies.SubjectCopyParameter)
}

// PlannedDigestMatches is QH8's comparison after a private copy is made.
func PlannedDigestMatches(planned, copied string) bool { return planned != "" && planned == copied }
