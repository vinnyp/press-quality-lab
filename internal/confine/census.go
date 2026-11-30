package confine

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// CensusAnswer describes one policy query, never a check verdict.
type CensusAnswer string

const (
	CensusAllowed   CensusAnswer = "allowed"
	CensusRefused   CensusAnswer = "refused"
	CensusUnknown   CensusAnswer = "unknown"
	CensusError     CensusAnswer = "error"
	CensusUnreached CensusAnswer = "unreached"
)

// CensusResult retains the child's protocol observations and termination facts.
// OutputValid requires the entire stdout protocol and an empty stderr.
type CensusResult struct {
	MarkerSeen, ResultSeen, OutputValid bool
	RC, Errno                           int
	End                                 observe.End
	Attribution                         observe.Attribution
}

// ValidCensusOperation checks the hidden mode's byte-level name contract.
func ValidCensusOperation(name string) bool {
	if len(name) == 0 || len(name) > 128 || !utf8.ValidString(name) {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x20 || name[i] > 0x7e {
			return false
		}
	}
	return true
}

// ParseCensus records complete lines even when other bytes invalidate the output.
// Attribution is supplied by the engine's existing QH21 attribution path.
func ParseCensus(stdout, stderr []byte, end observe.End, attribution observe.Attribution) CensusResult {
	r := CensusResult{End: end, Attribution: attribution}
	lines := strings.Split(string(stdout), "\n")
	results := 0
	for _, line := range lines[:len(lines)-1] {
		if line == "attempt_census" {
			r.MarkerSeen = true
		}
		if !strings.HasPrefix(line, "census rc=") {
			continue
		}
		fields := strings.Split(strings.TrimPrefix(line, "census rc="), " errno=")
		if len(fields) != 2 {
			continue
		}
		rc, e1 := strconv.Atoi(fields[0])
		errno, e2 := strconv.Atoi(fields[1])
		if e1 != nil || e2 != nil || strconv.Itoa(rc) != fields[0] || strconv.Itoa(errno) != fields[1] {
			continue
		}
		results++
		r.ResultSeen = true
		r.RC, r.Errno = rc, errno
	}
	expected := "attempt_census\n"
	if results == 1 {
		expected += "census rc=" + strconv.Itoa(r.RC) + " errno=" + strconv.Itoa(r.Errno) + "\n"
	}
	r.OutputValid = len(stderr) == 0 && results <= 1 && string(stdout) == expected
	return r
}

// ClassifyCensus applies the ordered census rules to one child's raw answer.
// A nil unknownErrno means that the release's unknown signal is not established.
func ClassifyCensus(r CensusResult, unknownErrno *int) CensusAnswer {
	if !r.MarkerSeen {
		return CensusUnreached
	}
	if !r.OutputValid {
		return CensusError
	}
	killed := r.End.Signal != 0 || r.End.SignalName != ""
	if killed && r.Attribution == observe.ConfinementKill && !r.ResultSeen {
		return CensusRefused
	}
	if killed || r.End.Code != 0 || !r.ResultSeen {
		return CensusError
	}
	if r.RC == 0 {
		return CensusAllowed
	}
	if r.RC > 0 {
		return CensusRefused
	}
	if unknownErrno != nil && r.Errno == *unknownErrno {
		return CensusUnknown
	}
	return CensusError
}
