package grade

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type stdinPublicationSource struct{}

func (stdinPublicationSource) Controls() (observe.Controls, error) {
	return observe.Controls{SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, ConfinementApplied: true, SelfTestPassed: true, PrivateCopyUnchanged: true}, nil
}
func (stdinPublicationSource) Observe(key observe.Key, _ observe.Spec) (observe.Run, error) {
	text := "help\n"
	if key["stdin"] != nil {
		text = "declared-input"
	}
	return observe.Run{Stdout: []byte(text), StdoutSeen: int64(len(text)), Markers: observe.Markers{Confinement: true}}, nil
}

// QE18, QE25: no output of a grade shows a declared standard input.
func TestDeclaredStdinPublication(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		name := "Accepted"
		if rejected {
			name = "Rejected"
		}
		t.Run(name, func(t *testing.T) {
			o, d, result := frontFixture(t)
			o.Mode, o.PlanOnly, o.JSON = plan.OfflineMode, false, true
			data, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			sub, parseErr := subject.Parse(data)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			sub["subject_file_version"] = "1.5"
			for _, v := range subjectArray(sub["commands"]) {
				subjectObject(v)["changes_remote"] = false
			}
			sub["offline"] = strictjson.Array{strictjson.Object{"applies_to": strictjson.Array{strictjson.Array{}}, "args": strictjson.Array{}, "env": strictjson.Object{}, "stdin": "declared-input\n"}}
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(sub), 0600); err != nil {
				t.Fatal(err)
			}
			var saved store.Record
			d.Write = func(r store.Record) error { saved = r; return nil }
			d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
				return stdinPublicationSource{}, func() error { return nil }, nil
			}
			if rejected {
				calls := 0
				d.Judge = func(raw []byte) ([]byte, int) {
					calls++
					if calls > 1 {
						return judge.Judge([]byte(`{}`))
					}
					return judge.Judge(raw)
				}
			}
			var output bytes.Buffer
			code, err := Run(o, d, &output)
			if rejected {
				if code != 70 || err == nil || !saved.JudgeRejected {
					t.Fatalf("%d %v rejected=%v", code, err, saved.JudgeRejected)
				}
			} else if err != nil || saved.JudgeInput == nil {
				t.Fatalf("%d %v", code, err)
			}
			documents := []string{string(strictjson.Write(saved.Document())), string(strictjson.Write(result.Report())), output.String()}
			for i, doc := range documents {
				if i == 0 && !strings.Contains(doc, "**************") {
					t.Fatalf("masked output missing: %s", doc)
				}
				if i == 1 && !strings.Contains(doc, `"stdin":[{"bytes":15,"short_part":false,"words":[]}]`) {
					t.Fatal("report input list missing")
				}
				if strings.Contains(doc, "declared-input") {
					t.Fatalf("declared input leaked: %s", doc)
				}
			}
			raw := documents[0]
			if !strings.Contains(raw, `"bytes":15,"short_part":false,"words":[]`) || !strings.Contains(raw, `"bytes":14`) || !strings.Contains(raw, "d17eae38d35320d3587a9ebbde4cc323c15ffac5b7be96f57672684810c5cf0d") {
				t.Fatalf("facts changed or missing: %s", raw)
			}
			// Exercise the terminal rendering of the same masked, stored evidence.
			var terminal bytes.Buffer
			if err := scorecard.Render(&terminal, saved.Document(), nil, Escape, nil); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(terminal.String(), "standard input: bare binary: 15 bytes") || strings.Contains(terminal.String(), "declared-input") {
				t.Fatal(terminal.String())
			}
		})
	}
}
