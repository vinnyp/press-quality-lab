package confine

import (
	"fmt"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// CensusAcceptance records the catalog's policy expectation for one profile.
type CensusAcceptance struct {
	NamedByProfile bool
	Accepted       CensusAnswer
}

// CensusEntry is one operation in catalog order.
type CensusEntry struct {
	Operation            string
	Subject, Computation CensusAcceptance
}

// CensusCatalog is the validated QH29 inventory.
type CensusCatalog struct {
	Source  string
	Entries []CensusEntry
}

// LoadCensusCatalog reads the kit path through the suite-owned reader.
// Collection code does not acquire unconfined filesystem access.
func LoadCensusCatalog(path string, read func(string) ([]byte, error)) (CensusCatalog, error) {
	data, err := read(path)
	if err != nil {
		return CensusCatalog{}, err
	}
	return parseCensusCatalog(data)
}

func parseCensusCatalog(data []byte) (CensusCatalog, error) {
	bad := func() (CensusCatalog, error) { return CensusCatalog{}, fmt.Errorf("invalid census catalog") }
	value, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: len(data), NumberChars: len(data), ExponentDigits: len(data)}, nil)
	if !ok {
		return bad()
	}
	root, ok := value.(strictjson.Object)
	if !ok || len(root) != 3 || root["catalog_version"] != "1" {
		return bad()
	}
	source, ok := root["source"].(string)
	if !ok || len(source) < 1 || len(source) > 200 {
		return bad()
	}
	for i := 0; i < len(source); i++ {
		if source[i] < 0x20 || source[i] > 0x7e {
			return bad()
		}
	}
	entries, ok := root["entries"].(strictjson.Array)
	if !ok || len(entries) < 1 || len(entries) > 1024 {
		return bad()
	}
	catalog := CensusCatalog{Source: source}
	seen := map[string]bool{}
	for _, value := range entries {
		entry, ok := value.(strictjson.Object)
		if !ok || len(entry) != 3 {
			return bad()
		}
		name, ok := entry["operation"].(string)
		if !ok || !ValidCensusOperation(name) || seen[name] {
			return bad()
		}
		subject, ok := censusAcceptance(entry["subject"])
		if !ok {
			return bad()
		}
		computation, ok := censusAcceptance(entry["computation"])
		if !ok {
			return bad()
		}
		seen[name] = true
		catalog.Entries = append(catalog.Entries, CensusEntry{Operation: name, Subject: subject, Computation: computation})
	}
	return catalog, nil
}

func censusAcceptance(value any) (CensusAcceptance, bool) {
	object, ok := value.(strictjson.Object)
	if !ok || len(object) != 2 {
		return CensusAcceptance{}, false
	}
	named, ok := object["named_by_profile"].(bool)
	if !ok {
		return CensusAcceptance{}, false
	}
	answer, ok := object["accepted"].(string)
	if !ok || (answer != "allowed" && answer != "refused") {
		return CensusAcceptance{}, false
	}
	return CensusAcceptance{NamedByProfile: named, Accepted: CensusAnswer(answer)}, true
}

// CensusEntryAnswers retains both profile answers for one catalog operation.
type CensusEntryAnswers struct {
	Operation            string
	Subject, Computation CensusAnswer
}

// CensusSuiteResult is QH31's suite decision, never a grade verdict.
// Unknown names appear once each, in catalog order.
type CensusSuiteResult struct {
	Entries []CensusEntryAnswers
	Passed  bool
	Unknown []string
}

// EvaluateCensus requires exactly one pair of answers per catalog entry.
func EvaluateCensus(catalog CensusCatalog, answers []CensusEntryAnswers) (CensusSuiteResult, error) {
	result := CensusSuiteResult{Entries: answers, Passed: true, Unknown: []string{}}
	if len(catalog.Entries) == 0 || len(answers) != len(catalog.Entries) {
		return CensusSuiteResult{}, fmt.Errorf("census answer count differs from catalog")
	}
	for i, entry := range catalog.Entries {
		answer := answers[i]
		if answer.Operation != entry.Operation {
			return CensusSuiteResult{}, fmt.Errorf("census answer order differs from catalog")
		}
		if answer.Subject == CensusUnknown || answer.Computation == CensusUnknown {
			result.Unknown = append(result.Unknown, entry.Operation)
		}
		for _, pair := range [][2]CensusAnswer{{answer.Subject, entry.Subject.Accepted}, {answer.Computation, entry.Computation.Accepted}} {
			if (pair[0] != CensusAllowed && pair[0] != CensusRefused) || pair[0] != pair[1] {
				result.Passed = false
			}
		}
	}
	return result, nil
}
