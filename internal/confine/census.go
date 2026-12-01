package confine

import (
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

const CensusMode = "__pql_census"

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
// RC and Errno retain decimal spellings without a machine-integer bound.
type CensusResult struct {
	MarkerSeen, ResultSeen, OutputValid bool
	RC, Errno                           string
	End                                 observe.End
	Attribution                         observe.Attribution
}

// ValidCensusOperation checks the hidden mode's byte-level name contract.
func ValidCensusOperation(name string) bool {
	if len(name) == 0 || len(name) > 128 || !utf8.ValidString(name) {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x21 || name[i] > 0x7e {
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
		rc, errno := fields[0], fields[1]
		if !censusDecimal(rc, true) || !censusDecimal(errno, false) || (rc != "-1" && errno != "0") {
			continue
		}
		results++
		r.ResultSeen = true
		r.RC, r.Errno = rc, errno
	}
	expected := "attempt_census\n"
	if results == 1 {
		expected += "census rc=" + r.RC + " errno=" + r.Errno + "\n"
	}
	r.OutputValid = len(stderr) == 0 && results <= 1 && string(stdout) == expected
	return r
}

// ClassifyCensus applies the ordered census rules to one child's raw answer.
func ClassifyCensus(r CensusResult) CensusAnswer {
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
	if r.RC == "0" {
		return CensusAllowed
	}
	if r.RC != "" && r.RC[0] != '-' {
		return CensusRefused
	}
	if r.RC == "-1" && r.Errno == "22" {
		return CensusUnknown
	}
	return CensusError
}

// censusDecimal checks QH29's spelling without imposing a machine-integer bound.
func censusDecimal(text string, negative bool) bool {
	if negative && strings.HasPrefix(text, "-") {
		text = text[1:]
		if text == "0" {
			return false
		}
	}
	if text == "" || len(text) > 1 && text[0] == '0' {
		return false
	}
	for i := range len(text) {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}
