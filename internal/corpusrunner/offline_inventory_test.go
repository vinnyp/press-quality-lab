//go:build scripted || (darwin && macos_evidence)

package corpusrunner

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

func compareResult(c caseassembly.Case, want map[string]any, r result) error {
	caseassembly.SubstituteOfflineRules(&c, r.RuleFacts)
	var factsError error
	c, factsError = completeMachineFacts(c, r)
	if factsError != nil {
		return factsError
	}
	sealed := compareSealedResult(c, want, r)
	if c.Input.Mode != "offline" {
		return sealed
	}
	listing, err := caseassembly.ReadOfflineDifferences(kitpath.Resolve(".", "."))
	if err != nil {
		return err
	}
	index := -1
	for i, entry := range listing.Cases {
		if entry.ID == c.ID {
			index = i
			break
		}
	}
	if index < 0 && sealed != nil {
		return sealed
	}
	if index >= 0 && sealed == nil {
		return fmt.Errorf("listed offline case passed: %s", c.ID)
	}
	var report any
	if r.ReportExpected {
		lines := strings.Split(strings.TrimSpace(r.Stderr), "\n")
		decoder := json.NewDecoder(strings.NewReader(lines[len(lines)-1]))
		decoder.UseNumber()
		if err := decoder.Decode(&report); err != nil {
			return fmt.Errorf("report missing or invalid: %w", err)
		}
		var tail any
		if err := decoder.Decode(&tail); err != io.EOF {
			return fmt.Errorf("report missing or invalid: trailing JSON")
		}
	}
	expected, actual := caseassembly.OfflineComparisonDocuments(c, want, caseassembly.OfflineObservation{Served: r.Trace.Served, Exit: r.Exit, Rule: r.Rule, Record: r.Record, Baseline: r.Baseline, Report: report})
	if !r.ReportExpected {
		delete(expected, "report")
		delete(actual, "report")
		if index >= 0 {
			entry := listing.Cases[index]
			changes := []caseassembly.OfflineDifference{}
			for _, d := range entry.Differences {
				if !strings.HasPrefix(d.Member, "/report/") && d.Member != "/report" {
					changes = append(changes, d)
				}
			}
			entry.Differences = changes
			listing.Cases[index] = entry
		}
	}
	return caseassembly.CheckOfflineDifferences(listing, c.ID, caseassembly.OfflineDocumentDifferences(expected, actual))
}

func TestOfflineDifferenceInventory(t *testing.T) {
	if _, err := caseassembly.ReadOfflineDifferences(kitpath.Resolve(".", ".")); err != nil {
		t.Fatal(err)
	}
}

// Agreement still checks every rendered value, using the reviewed exit when
// a legacy case's verdict changed. It never takes that exit from the run.
func offlineAgreementCase(c caseassembly.Case) (caseassembly.Case, error) {
	if c.Input.Mode != "offline" {
		return c, nil
	}
	listing, err := caseassembly.ReadOfflineDifferences(kitpath.Resolve(".", "."))
	if err != nil {
		return c, err
	}
	expected := map[string]any{}
	for k, v := range c.Expect {
		expected[k] = v
	}
	c.Expect = expected
	for _, entry := range listing.Cases {
		if entry.ID != c.ID {
			continue
		}
		for _, d := range entry.Differences {
			if d.Member == "/exit_code" {
				c.Expect["exit_code"] = d.New
			}
			if d.Member == "/rule" {
				c.Expect["rule"] = d.New
			}
			if d.Member == "/record_present" {
				if d.New == true {
					c.Kind = "judge-checked"
				} else {
					c.Kind = "derivation-only"
				}
			}
		}
	}
	return c, nil
}

func offlineTraceCase(c caseassembly.Case, _ map[string]any) (caseassembly.Case, error) {
	if c.Input.Mode != "offline" {
		return c, nil
	}
	listing, err := caseassembly.ReadOfflineDifferences(kitpath.Resolve(".", "."))
	if err != nil {
		return c, err
	}
	for _, entry := range listing.Cases {
		if entry.ID == c.ID {
			for _, d := range entry.Differences {
				if d.Member == "/record_present" {
					if d.New == true {
						c.Kind = "judge-checked"
					} else {
						c.Kind = "derivation-only"
					}
				}
				if d.Member == "/additional_invocations" {
					c.Invocations = append(append([]any{}, c.Invocations...), list(d.New)...)
				}
			}
		}
	}
	return c, nil
}
